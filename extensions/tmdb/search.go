package tmdb

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

// TMDB in the kernel's search: an online source (extension.Searcher), and
// the posters of the films of the library (extension.Illustrator).

// prefix is where the kernel mounts this extension (/x/<id>/).
const prefix = "/x/tmdb/"

const (
	searchTTL     = 10 * time.Minute
	maxSearchKeep = 200
)

// searchCache keeps the answers of TMDB for the words typed a little while:
// the panel asks again as the user types and erases.
type searchCache struct {
	mu      sync.Mutex
	entries map[string]searchEntry
}

type searchEntry struct {
	at      time.Time
	keyRev  int // revision of the key the answer was obtained with
	results []searchResult
}

// get returns an answer obtained with the key of revision keyRev.
func (c *searchCache) get(key string, keyRev int, now time.Time) ([]searchResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || e.keyRev != keyRev || now.Sub(e.at) > searchTTL {
		return nil, false
	}
	return e.results, true
}

func (c *searchCache) put(key string, keyRev int, results []searchResult, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil || len(c.entries) >= maxSearchKeep {
		c.entries = map[string]searchEntry{}
	}
	c.entries[key] = searchEntry{at: now, keyRev: keyRev, results: results}
}

// clear forgets everything (change of key).
func (c *searchCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = nil
}

// SearchName implements extension.Searcher.
func (r *running) SearchName() string { return "TMDB" }

// SearchKinds implements extension.KindSearcher: TMDB finds films and
// actors, and is checked in the search of the Films section.
func (r *running) SearchKinds() []string {
	return []string{extension.KindFilm, extension.KindActor}
}

// Search implements extension.Searcher: the films TMDB finds for the words
// typed, those of the library leading to their page.
func (r *running) Search(ctx context.Context, text string, limit int) ([]extension.Result, error) {
	return r.SearchOf(ctx, text, []string{extension.KindFilm}, limit)
}

// SearchOf implements extension.FilteredSearcher: the films and the actors
// TMDB finds for the words typed, as the filters ask, in TMDB's order. A
// film of the library leads to its page; a person leads to the page of
// persons, the address the cast rows and the index use, by TMDB identifier:
// two people of the same name stay two results. The kernel shows an actor
// of the index once, among the library.
func (r *running) SearchOf(ctx context.Context, text string, kinds []string, limit int) ([]extension.Result, error) {
	text, ok := cleanQuery(text)
	if !ok || limit <= 0 {
		return nil, nil
	}
	var films, actors bool
	for _, k := range kinds {
		films = films || k == extension.KindFilm
		actors = actors || k == extension.KindActor
	}
	if !films && !actors {
		return nil, nil
	}
	s := r.session()
	if s.key == nil {
		return nil, errNoKey
	}
	cacheKey := extension.Fold(text)
	switch {
	case films && actors:
		cacheKey = "multi\x00" + cacheKey
	case actors:
		cacheKey = "person\x00" + cacheKey
	}
	now := time.Now()
	found, ok := r.searches.get(cacheKey, s.rev, now)
	if !ok {
		c, done := s.bind(ctx)
		defer done()
		var err error
		found, err = r.client.find(c, *s.key, text, films, actors)
		if err != nil {
			if s.ctx.Err() != nil && ctx.Err() == nil {
				err = errKeyChanged
			}
			return nil, err
		}
		// Kept, and used, only if the key is still the one of the call.
		if !r.keyHeld(s.rev, func() { r.searches.put(cacheKey, s.rev, found, now) }) {
			return nil, errKeyChanged
		}
	}
	pages, _ := r.env.Services.Provider(extension.FilmPages)
	people := r.personPages()
	valid := found[:0:0]
	list := make([]tmdbFilm, 0, len(found))
	for _, f := range found {
		if f.ID <= 0 || f.ID > maxTMDBID {
			continue
		}
		if f.MediaType == mediaPerson {
			if actors && strings.TrimSpace(f.Name) != "" {
				valid = append(valid, f)
			}
			continue
		}
		if !films || strings.TrimSpace(f.Title) == "" {
			continue
		}
		valid = append(valid, f)
		list = append(list, tmdbFilm{ID: f.ID, Title: f.Title, Original: f.OriginalTitle, Year: yearOf(f.ReleaseDate)})
	}
	// Placed over the whole answer, not only the results kept: a homonym
	// beyond the limit still makes a match by title and year ambiguous.
	byID, loose := r.library()
	placed := placeAll(byID, loose, list)
	var out []extension.Result
	for _, f := range valid {
		if f.MediaType == mediaPerson {
			// The name and portrait the user chose go first.
			sp := r.showPerson(f.ID, f.Name, f.ProfilePath)
			res := extension.Result{Title: sp.Name, Kind: extension.KindActor}
			if file := strings.TrimPrefix(imagePath(sp.Portrait), "/"); file != "" {
				res.Image = prefix + "affiche/w185/" + file
			}
			if people != "" {
				res.Href = people + strconv.Itoa(f.ID)
			} else {
				res.Href, res.External = "https://www.themoviedb.org/person/"+strconv.Itoa(f.ID), true
			}
			out = append(out, res)
			if len(out) == limit {
				break
			}
			continue
		}
		year := yearOf(f.ReleaseDate)
		res := extension.Result{Title: f.Title, Kind: extension.KindFilm}
		res.Year, _ = strconv.Atoi(year)
		if file := strings.TrimPrefix(imagePath(f.PosterPath), "/"); file != "" {
			res.Image = prefix + "affiche/w342/" + file
		}
		e, in := placed[f.ID]
		switch {
		case in:
			res.Href, res.InLibrary = e.Href, true
		case pages != "":
			res.Href = pages + "externe/" + strconv.Itoa(f.ID)
		default:
			res.Href, res.External = "https://www.themoviedb.org/movie/"+strconv.Itoa(f.ID), true
		}
		out = append(out, res)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// Image implements extension.Illustrator: the poster chosen for a film of
// the library, or TMDB's own, once the film is matched.
func (r *running) Image(ctx context.Context, e extension.Entry) string {
	if ctx.Err() != nil {
		return ""
	}
	if e.Kind == extension.KindActor && strings.HasPrefix(e.Ref, "tmdb/") {
		return r.portrait(e)
	}
	if e.Kind != extension.KindFilm {
		return ""
	}
	r.fmu.RLock()
	st, ok := r.films[e.Ref]
	r.fmu.RUnlock()
	if !ok || st.ID <= 0 || !st.valid(e, time.Now()) {
		return ""
	}
	file := st.Poster
	if file == "" {
		file = st.Art
	}
	if file = strings.TrimPrefix(imagePath(file), "/"); file == "" {
		return ""
	}
	return prefix + "affiche/w342/" + file
}

// Backdrop implements extension.BackdropIllustrator, from the details kept:
// nothing is asked to TMDB.
func (r *running) Backdrop(ctx context.Context, e extension.Entry) string {
	if ctx.Err() != nil || e.Kind != extension.KindFilm {
		return ""
	}
	r.fmu.RLock()
	st, ok := r.films[e.Ref]
	r.fmu.RUnlock()
	if !ok || st.ID <= 0 || !st.valid(e, time.Now()) {
		return ""
	}
	kept, ok := r.readCache(detailsName(st.ID))
	if !ok {
		return ""
	}
	file := kept.Details.BackdropPath
	if st.Backdrop != "" && offers(kept.Details, "fond", st.Backdrop) {
		file = st.Backdrop
	}
	if file = strings.TrimPrefix(imagePath(file), "/"); file == "" {
		return ""
	}
	return prefix + "affiche/w780/" + file
}

// setArt keeps TMDB's own poster of a matched film, without changing its
// revision: it is not a choice of the user. Written only for the same TMDB
// film, and with the key the details came from (keyRev, -1: saved data).
func (r *running) setArt(ref string, id int, art string, keyRev int) {
	art = imagePath(art)
	r.keyHeld(keyRev, func() {
		r.fmu.Lock()
		defer r.fmu.Unlock()
		st, ok := r.films[ref]
		if !ok || st.ID != id || st.Art == art {
			return
		}
		st.Art = art
		r.films[ref] = st
		r.dirty = true
		r.flush()
	})
}
