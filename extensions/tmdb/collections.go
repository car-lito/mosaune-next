package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

// The sagas of the films of the library: one call of TMDB for each, made in
// the background, then one file each for a month. The pages only read what
// is kept (extension.Collector). A saga is asked only while its owner wants
// it (Services.CollectionWanted): never a hidden one.

const (
	sagasDir     = "collections"
	sagaFormat   = 1
	maxSagaFilms = 200
	badSagaRetry = 24 * time.Hour // after an answer TMDB gave incomplete
	maxAsked     = 100            // pages opened of sagas not known: any address counts
)

// savedSaga is the file of a saga.
type savedSaga struct {
	Format  int       `json:"format"`
	Fetched time.Time `json:"fetched"`
	ID      int       `json:"id"`
	// Missing: TMDB does not know it any more; nothing else is set.
	Missing  bool   `json:"missing,omitempty"`
	Title    string `json:"title,omitempty"`
	Overview string `json:"overview,omitempty"`
	Poster   string `json:"poster,omitempty"`
	Backdrop string `json:"backdrop,omitempty"`
	// Complete: no film of the answer was left out.
	Complete bool         `json:"complete,omitempty"`
	Films    []Suggestion `json:"films,omitempty"`
}

// check makes a saga read from TMDB or from its file safe to use, false when
// it says nothing.
func (s *savedSaga) check(id int) bool {
	if s.ID != id || id <= 0 || id > maxTMDBID {
		return false
	}
	if s.Missing {
		*s = savedSaga{Format: s.Format, Fetched: s.Fetched, ID: id, Missing: true}
		return true
	}
	s.Title, s.Overview = strings.TrimSpace(s.Title), strings.TrimSpace(s.Overview)
	s.Poster, s.Backdrop = imagePath(s.Poster), imagePath(s.Backdrop)
	read := s.Films
	s.Films = nil
	seen := map[int]bool{}
	for _, f := range read {
		f.Title, f.OriginalTitle = strings.TrimSpace(f.Title), strings.TrimSpace(f.OriginalTitle)
		if f.ID <= 0 || f.ID > maxTMDBID || f.Title == "" || len(s.Films) == maxSagaFilms {
			s.Complete = false
			continue
		}
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		f.ReleaseDate, f.PosterPath = releaseDate(f.ReleaseDate), imagePath(f.PosterPath)
		s.Films = append(s.Films, f)
	}
	return s.Title != "" && len(s.Films) > 0
}

// sagaStore keeps the sagas in memory, without their overview and backdrop.
type sagaStore struct {
	once sync.Once
	mu   sync.RWMutex
	// known by TMDB identifier; replaced, never changed in place.
	known map[int]savedSaga
	// of gives the saga of a film, for the details that do not say it.
	of map[int]int
	// asked: the page of the saga was opened before it was known.
	asked map[int]bool
	// later: an answer was incomplete, not asked again before.
	later map[int]time.Time
	// failed counts the failures of each since the last success, so that one
	// that always fails does not keep the others waiting.
	failed   map[int]int
	failures int
	next     time.Time // no attempt before
}

func (s *sagaStore) put(g savedSaga) {
	g.Overview, g.Backdrop = "", ""
	for _, f := range s.known[g.ID].Films {
		if s.of[f.ID] == g.ID {
			delete(s.of, f.ID)
		}
	}
	s.known[g.ID] = g
	for _, f := range g.Films {
		s.of[f.ID] = g.ID
	}
}

// due: unknown, a month old, or dated in the future by a clock set back.
func (s *sagaStore) due(id int, now time.Time) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if now.Before(s.next) || now.Before(s.later[id]) {
		return false
	}
	g, ok := s.known[id]
	return !ok || now.Sub(g.Fetched) >= foundTTL || g.Fetched.After(now.Add(clockMargin))
}

// retry forgets the failures: the key changed.
func (s *sagaStore) retry() {
	s.mu.Lock()
	s.later, s.failed, s.failures, s.next = nil, nil, 0, time.Time{}
	s.mu.Unlock()
}

func (s *sagaStore) isAsked(id int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.asked[id]
}

func sagaName(id int) string { return "c" + strconv.Itoa(id) + ".json" }

func (r *running) readSaga(id int) (savedSaga, bool) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, sagasDir, sagaName(id)))
	var s savedSaga
	if err != nil || len(raw) > maxJSON || json.Unmarshal(raw, &s) != nil || s.Format != sagaFormat || !s.check(id) {
		return savedSaga{}, false
	}
	return s, true
}

// loadSagas reads the files once, when a saga is first of use. A file that
// cannot be read is as one not there: asked again.
func (r *running) loadSagas() {
	r.sagas.once.Do(func() {
		entries, err := os.ReadDir(filepath.Join(r.env.Data, sagasDir))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			r.env.Log.Printf("collections : %v", err)
		}
		known := make([]savedSaga, 0, len(entries))
		for _, e := range entries {
			id, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(e.Name(), "c"), ".json"))
			if err != nil || e.Name() != sagaName(id) {
				continue
			}
			if g, ok := r.readSaga(id); ok {
				known = append(known, g)
			}
		}
		r.sagas.mu.Lock()
		defer r.sagas.mu.Unlock()
		r.sagas.known, r.sagas.of = map[int]savedSaga{}, map[int]int{}
		for _, g := range known {
			r.sagas.put(g)
		}
	})
}

// sagaOf is the saga of a film and its name: what its details say, or else
// the saga that lists it. The name kept with the saga goes first, so that
// all its films give the same.
func (r *running) sagaOf(film int, f filmFacts) (int, string) {
	r.sagas.mu.RLock()
	defer r.sagas.mu.RUnlock()
	id, name := f.CollectionID, f.Collection
	if id == 0 && name == "" {
		id = r.sagas.of[film]
	}
	if g, ok := r.sagas.known[id]; ok && g.Title != "" {
		name = g.Title
	}
	return id, name
}

// librarySagas lists the sagas of the films of the library, those whose page
// was opened first.
func (r *running) librarySagas() []int {
	list := r.matched()
	facts := make([]filmFacts, len(list))
	r.credits.mu.RLock()
	for i, m := range list {
		facts[i] = r.credits.facts[m.id]
	}
	r.credits.mu.RUnlock()
	seen := map[int]bool{}
	var out []int
	for i, m := range list {
		if id, _ := r.sagaOf(m.id, facts[i]); id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	r.sagas.mu.RLock()
	defer r.sagas.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if x, y := r.sagas.asked[a], r.sagas.asked[b]; x != y {
			return x
		}
		if x, y := r.sagas.failed[a], r.sagas.failed[b]; x != y {
			return x < y
		}
		return a < b
	})
	return out
}

// sagasPass asks TMDB for the sagas of the library that need it, or only for
// those whose page was opened. Whether a saga is wanted is checked before
// each call, and again once its turn has come. The first failure ends it and puts the next attempt off.
func (r *running) sagasPass(ctx context.Context, onlyAsked bool) {
	s := r.session()
	if s.key == nil {
		return
	}
	r.loadSagas()
	c, done := s.bind(ctx)
	defer done()
	wanted := func(id int) bool { return r.env.Services.CollectionWanted(extension.KindFilm, qualify(id)) }
	succeeded := false
	for _, id := range r.librarySagas() {
		if c.Err() != nil {
			return
		}
		if onlyAsked && !r.sagas.isAsked(id) || !wanted(id) {
			continue
		}
		if !r.sagas.due(id, time.Now()) {
			continue
		}
		g, err := r.client.saga(c, *s.key, id, func() bool { return wanted(id) })
		if c.Err() != nil {
			return
		}
		if errors.Is(err, errUnwanted) {
			continue // hidden meanwhile: neither a failure nor an answer
		}
		now := time.Now()
		if errors.Is(err, errNotFound) {
			g, err = savedSaga{ID: id, Missing: true}, nil
		}
		if err != nil {
			incomplete := errors.Is(err, errIncomplete)
			r.keyHeld(s.rev, func() {
				r.sagas.mu.Lock()
				defer r.sagas.mu.Unlock()
				delete(r.sagas.asked, id)
				if incomplete {
					if r.sagas.later == nil {
						r.sagas.later = map[int]time.Time{}
					}
					r.sagas.later[id] = now.Add(badSagaRetry)
					return
				}
				if r.sagas.failed == nil {
					r.sagas.failed = map[int]int{}
				}
				r.sagas.failed[id]++
				r.sagas.failures++
				r.sagas.next = now.Add(retryAfter(listRetry, r.sagas.failures, maxListRetry))
			})
			if !incomplete {
				return
			}
		} else {
			answered()
			g.Format, g.Fetched = sagaFormat, now.UTC()
			raw, jerr := json.Marshal(g)
			if jerr != nil || !r.keyHeld(s.rev, func() {
				r.writeCache(sagasDir, sagaName(id), raw)
				r.sagas.mu.Lock()
				defer r.sagas.mu.Unlock()
				r.sagas.put(g)
				delete(r.sagas.asked, id)
				delete(r.sagas.failed, id)
			}) {
				return
			}
			succeeded = true
		}
		select {
		case <-c.Done():
			return
		case <-time.After(resolveGap):
		}
	}
	if succeeded {
		r.sagas.mu.Lock()
		r.sagas.failures = 0
		r.sagas.mu.Unlock()
	}
}

// attend asks at once, between two calls of a long pass, for the sagas whose
// page was opened.
func (r *running) attend(ctx context.Context) {
	select {
	case <-r.soon:
		r.sagasPass(ctx, true)
	default:
	}
}

func (r *running) sagasSoon() {
	select {
	case r.soon <- struct{}{}:
	default:
	}
}

// sagaID reads an identifier written by qualify.
func sagaID(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "tmdb:"))
	if err != nil || n <= 0 || n > maxTMDBID || qualify(n) != id {
		return 0
	}
	return n
}

// Collections implements extension.Collector, from memory only.
func (r *running) Collections(ctx context.Context, kind string, ids []string) map[string]extension.Collection {
	if kind != extension.KindFilm {
		return nil
	}
	r.loadSagas()
	show := r.sagaViewer()
	out := make(map[string]extension.Collection, len(ids))
	due, now := false, time.Now()
	for _, id := range ids {
		if ctx.Err() != nil {
			return nil
		}
		n := sagaID(id)
		if n == 0 {
			continue
		}
		due = due || r.sagas.due(n, now)
		r.sagas.mu.RLock()
		g, ok := r.sagas.known[n]
		r.sagas.mu.RUnlock()
		if ok && !g.Missing {
			out[id] = show(g)
		}
	}
	if due {
		r.sagasSoon()
	}
	return out
}

// Collection implements extension.Collector.
func (r *running) Collection(ctx context.Context, kind, id string) (extension.Collection, bool) {
	n := sagaID(id)
	if kind != extension.KindFilm || n == 0 {
		return extension.Collection{}, false
	}
	r.loadSagas()
	r.sagas.mu.Lock()
	g, ok := r.sagas.known[n]
	if !ok && len(r.sagas.asked) < maxAsked {
		if r.sagas.asked == nil {
			r.sagas.asked = map[int]bool{}
		}
		r.sagas.asked[n] = true
	}
	r.sagas.mu.Unlock()
	if r.sagas.due(n, time.Now()) {
		r.sagasSoon()
	}
	if !ok || g.Missing || ctx.Err() != nil {
		return extension.Collection{}, false
	}
	if whole, ok := r.readSaga(n); ok && !whole.Missing {
		g.Overview, g.Backdrop = whole.Overview, whole.Backdrop
	}
	return r.sagaViewer()(g), true
}

// sagaViewer gives sagas as the contract asks, with one reading of the
// library for all of them. Only a confirmed match leads to a film; a title
// alone makes it uncertain, also after a search that found nothing: the file is
// there, and nothing says which film it is.
func (r *running) sagaViewer() func(savedSaga) extension.Collection {
	byID, loose, unfound := r.libraryAll()
	titles := newLooseIndex(append(loose, unfound...))
	pages, _ := r.env.Services.Provider(extension.FilmPages)
	return func(g savedSaga) extension.Collection {
		c := extension.Collection{Title: g.Title, Overview: g.Overview, Complete: g.Complete, Items: make([]extension.CollectionItem, 0, len(g.Films))}
		if file := strings.TrimPrefix(g.Poster, "/"); file != "" {
			c.Image = prefix + "affiche/w342/" + file
		}
		if file := strings.TrimPrefix(g.Backdrop, "/"); file != "" {
			c.Backdrop = prefix + "affiche/w780/" + file
		}
		for _, f := range g.Films {
			it := extension.CollectionItem{Result: f.outside(pages)}
			if e, ok := byID[f.ID]; ok {
				it.Local, it.InLibrary = e.Href, true
			} else {
				it.Unsure = titles.has(f.Title, f.OriginalTitle)
			}
			c.Items = append(c.Items, it)
		}
		return c
	}
}

// saga asks TMDB for a saga. The fields that make it usable are checked: an
// answer without them does not replace what is kept.
func (c *client) saga(ctx context.Context, key Key, id int, wanted func() bool) (savedSaga, error) {
	var a struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		Original string `json:"original_name"`
		Overview string `json:"overview"`
		Poster   string `json:"poster_path"`
		Backdrop string `json:"backdrop_path"`
		Parts    []struct {
			Suggestion
			Name         string `json:"name"`
			OriginalName string `json:"original_name"`
			MediaType    string `json:"media_type"`
		} `json:"parts"`
	}
	if err := c.getIf(ctx, key, "/3/collection/"+strconv.Itoa(id), url.Values{"language": {language}}, &a, wanted); err != nil {
		return savedSaga{}, err
	}
	g := savedSaga{ID: a.ID, Title: a.Name, Overview: a.Overview, Poster: a.Poster, Backdrop: a.Backdrop, Complete: true}
	if strings.TrimSpace(g.Title) == "" {
		g.Title = a.Original
	}
	for _, p := range a.Parts {
		if p.MediaType != "" && p.MediaType != mediaFilm {
			continue
		}
		f := p.Suggestion
		if strings.TrimSpace(f.Title) == "" {
			f.Title = p.Name
		}
		if f.OriginalTitle == "" {
			f.OriginalTitle = p.OriginalName
		}
		if strings.TrimSpace(f.Title) == "" {
			f.Title = f.OriginalTitle
		}
		g.Films = append(g.Films, f)
	}
	if !g.check(id) {
		return savedSaga{}, errIncomplete
	}
	return g, nil
}
