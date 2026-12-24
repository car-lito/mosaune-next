package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

// The films in cinemas, coming soon and popular, asked of TMDB once a day in
// the background and kept in one file. The pages only read what is kept.

const (
	listsFile = "listes.json"
	listTTL   = 24 * time.Hour
	listPages = 2
	pageFilms = 20  // films TMDB puts on a page, the last one excepted
	maxPages  = 500 // TMDB counts no further: the totals can then disagree
	inCinemas = 45  // days since the release
	upcoming  = 60  // days until the release
	// After a failure, the next attempt waits longer each time.
	listRetry    = 5 * time.Minute
	maxListRetry = 6 * time.Hour
)

var listIDs = []string{extension.ListInCinemas, extension.ListUpcoming, extension.ListPopular}

type savedLists struct {
	Format int `json:"format"`
	// Region and KeyRevision the lists were asked with: with others, they
	// are not read.
	Region      string              `json:"region"`
	KeyRevision int                 `json:"key_revision"`
	Lists       map[string]filmList `json:"lists"`
}

type filmList struct {
	Fetched time.Time    `json:"fetched"`
	Films   []Suggestion `json:"films"`
}

// listStore holds the lists; they are replaced, never changed in place. Its
// lock is taken after running.mu, which protects the key and the region they
// belong to.
type listStore struct {
	mu       sync.RWMutex
	lists    map[string]filmList
	failures int
	next     time.Time // no attempt before
}

// loadLists reads the lists kept, at the start.
func (r *running) loadLists() {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, listsFile))
	if err != nil {
		return
	}
	var s savedLists
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 || r.saved.Key == nil ||
		s.Region != r.options.Region || s.KeyRevision != r.saved.Revision {
		return // asked again
	}
	r.lists.lists = map[string]filmList{}
	for _, id := range listIDs {
		if l, ok := s.Lists[id]; ok {
			l.Films = cleanFilms(l.Films)
			if id != extension.ListPopular {
				l.Films = datedFilms(l.Films)
			}
			r.lists.lists[id] = l
		}
	}
}

// dropLists forgets the lists: the key or the region changed. The caller
// holds r.mu for writing.
func (r *running) dropLists() {
	r.lists.mu.Lock()
	r.lists.lists, r.lists.failures, r.lists.next = nil, 0, time.Time{}
	r.lists.mu.Unlock()
	if err := os.Remove(filepath.Join(r.env.Data, listsFile)); err != nil && !os.IsNotExist(err) {
		r.env.Log.Printf("listes : %v", err) // refused at the next start all the same
	}
}

// listsHeld runs f while the key and the region are still those of the
// revisions given: an answer asked with others is dropped.
func (r *running) listsHeld(keyRev, regionRev int, f func()) bool {
	held := false
	r.keyHeld(keyRev, func() {
		if held = r.options.Revision == regionRev; held {
			f()
		}
	})
	return held
}

// due: missing, a day old, or dated in the future by a clock set back since.
func (s *listStore) due(id string, now time.Time) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if now.Before(s.next) {
		return false
	}
	l, ok := s.lists[id]
	return !ok || now.Sub(l.Fetched) >= listTTL || l.Fetched.After(now.Add(clockMargin))
}

// listsPass renews the lists that need it: at most listPages calls each. The
// first failure ends it and puts the next attempt off.
func (r *running) listsPass(ctx context.Context, now time.Time) {
	s := r.session()
	region, regionRev := r.region()
	if s.key == nil {
		return
	}
	c, done := s.bind(ctx)
	defer done()
	asked := false
	for _, id := range listIDs {
		if !r.lists.due(id, now) {
			continue
		}
		asked = true
		films, err := r.client.list(c, *s.key, id, region, now)
		if c.Err() != nil {
			return
		}
		if err != nil {
			r.listsHeld(s.rev, regionRev, func() {
				r.lists.mu.Lock()
				defer r.lists.mu.Unlock()
				r.lists.failures++
				r.lists.next = now.Add(retryAfter(listRetry, r.lists.failures, maxListRetry))
			})
			return
		}
		answered()
		if !r.listsHeld(s.rev, regionRev, func() { r.keepList(id, region, s.rev, filmList{Fetched: now.UTC(), Films: films}) }) {
			return
		}
		select {
		case <-c.Done():
			return
		case <-time.After(resolveGap):
		}
	}
	if asked {
		r.listsHeld(s.rev, regionRev, func() {
			r.lists.mu.Lock()
			defer r.lists.mu.Unlock()
			r.lists.failures = 0
		})
	}
}

// keepList keeps a list in memory, then in the file; called by listsHeld, and
// by one goroutine only.
func (r *running) keepList(id, region string, keyRev int, l filmList) {
	next := map[string]filmList{id: l}
	r.lists.mu.Lock()
	for k, v := range r.lists.lists {
		if k != id {
			next[k] = v
		}
	}
	r.lists.lists = next
	r.lists.mu.Unlock()
	raw, err := json.Marshal(savedLists{Format: 1, Region: region, KeyRevision: keyRev, Lists: next})
	if err == nil {
		err = writeFile(r.env.Data, listsFile, raw)
	}
	if err != nil {
		r.env.Log.Printf("listes : %v", err)
	}
}

// Lists implements extension.Lister, from memory only.
func (r *running) Lists(ctx context.Context, kind string) []extension.List {
	if kind != extension.KindFilm {
		return nil
	}
	r.mu.RLock()
	region := r.options.Region
	generation := fmt.Sprintf("%d.%d.%s", r.saved.Revision, r.options.Revision, region)
	r.lists.mu.RLock()
	kept := r.lists.lists
	r.lists.mu.RUnlock()
	r.mu.RUnlock()
	if len(kept) == 0 {
		return nil
	}
	byID, films := r.library()
	loose := newLooseIndex(films)
	pages, _ := r.env.Services.Provider(extension.FilmPages)
	var out []extension.List
	for _, id := range listIDs {
		l, ok := kept[id]
		if !ok || ctx.Err() != nil {
			continue
		}
		list := extension.List{ID: id, Region: region, Generation: generation, Fetched: l.Fetched}
		if id == extension.ListPopular {
			list.Region = ""
		}
		films := make([]tmdbFilm, len(l.Films))
		for i, f := range l.Films {
			films[i] = tmdbFilm{ID: f.ID, Title: f.Title, Original: f.OriginalTitle, Year: yearOf(f.ReleaseDate)}
		}
		placed := placeIn(byID, loose, films)
		for _, f := range l.Films {
			res := f.outside(pages)
			if e, ok := placed[f.ID]; ok {
				res.Local, res.InLibrary = e.Href, true
			} else if loose.has(f.Title, f.OriginalTitle) {
				continue // perhaps there, not matched yet: not said missing
			}
			list.Items = append(list.Items, res)
		}
		out = append(out, list)
	}
	return out
}

// list asks TMDB for one list, at the date now.
func (c *client) list(ctx context.Context, key Key, id, region string, now time.Time) ([]Suggestion, error) {
	endpoint, from, to := "/3/movie/popular", "", ""
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	switch id {
	case extension.ListInCinemas:
		endpoint, from, to = "/3/discover/movie", day(-inCinemas), day(0)
	case extension.ListUpcoming:
		endpoint, from, to = "/3/discover/movie", day(1), day(upcoming)
	}
	var out []Suggestion
	total := 0
	for page := 1; page <= listPages; page++ {
		params := url.Values{"language": {language}, "page": {fmt.Sprint(page)}}
		if from != "" {
			params.Set("region", region)
			// In cinemas, widely (3) or not (2): the date given is that of the
			// first type written.
			params.Set("with_release_type", "3|2")
			params.Set("release_date.gte", from)
			params.Set("release_date.lte", to)
			params.Set("sort_by", "popularity.desc")
			params.Set("include_adult", "false")
		}
		var found listAnswer
		if err := c.get(ctx, key, endpoint, params, &found); err != nil {
			return nil, err
		}
		// Popular films exist everywhere; a small country may have no release.
		if !found.valid(page, total, from != "") {
			return nil, errIncomplete
		}
		total = *found.Total
		for _, f := range *found.Results {
			// Without a date known for the region, TMDB can give another one.
			if from == "" || (f.ReleaseDate >= from && f.ReleaseDate <= to) {
				out = append(out, f)
			}
		}
		if page >= *found.Pages {
			break
		}
	}
	out = cleanFilms(out)
	if from != "" {
		out = datedFilms(out)
	}
	return out, nil
}

// datedFilms keeps the films whose release date is a day that exists: a page
// is accepted with a few bad ones, never shown with them.
func datedFilms(list []Suggestion) []Suggestion {
	out := []Suggestion{}
	for _, f := range list {
		if isDay(f.ReleaseDate) {
			out = append(out, f)
		}
	}
	return out
}

func isDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// listAnswer is one page of a list. The fields are pointers: an answer that
// lacks one is not an empty list, and must not replace the one kept.
type listAnswer struct {
	Page    *int          `json:"page"`
	Results *[]Suggestion `json:"results"`
	Pages   *int          `json:"total_pages"`
	Total   *int          `json:"total_results"`
}

var errIncomplete = errors.New("Réponse TMDB incomplète.")

// valid: the page asked, whose films and totals agree. before is the total the
// page before announced. dated: the films need a release date, and the list
// can have no film at all, if it says so itself.
func (a listAnswer) valid(page, before int, dated bool) bool {
	if a.Page == nil || a.Results == nil || a.Pages == nil || a.Total == nil || *a.Page != page {
		return false
	}
	n := len(*a.Results)
	if n == 0 {
		return dated && page == 1 && *a.Total == 0 && *a.Pages >= 0 && *a.Pages <= 1
	}
	if *a.Total < n || *a.Pages < page || *a.Pages < maxPages && *a.Pages != (*a.Total+pageFilms-1)/pageFilms {
		return false
	}
	usable := 0
	for _, f := range cleanFilms(*a.Results) {
		// A date out of the period is a good answer, sorted out later.
		if !dated || isDay(f.ReleaseDate) {
			usable++
		}
	}
	// One film in five can be missing or unusable, so that a single bad one
	// does not block the list; a short page has to be whole.
	expected := min(pageFilms, max(*a.Total, before)-pageFilms*(page-1))
	return usable > 0 && 5*usable >= 4*expected
}

// cleanFilms keeps the films that can be shown, each once.
func cleanFilms(list []Suggestion) []Suggestion {
	out := []Suggestion{}
	seen := map[int]bool{}
	for _, f := range list {
		f.Title = strings.TrimSpace(f.Title)
		if f.ID <= 0 || f.ID > maxTMDBID || f.Title == "" || seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		f.PosterPath = imagePath(f.PosterPath)
		out = append(out, f)
	}
	return out
}
