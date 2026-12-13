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
	results []searchResult
}

func (c *searchCache) get(key string, now time.Time) ([]searchResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || now.Sub(e.at) > searchTTL {
		return nil, false
	}
	return e.results, true
}

func (c *searchCache) put(key string, results []searchResult, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil || len(c.entries) >= maxSearchKeep {
		c.entries = map[string]searchEntry{}
	}
	c.entries[key] = searchEntry{at: now, results: results}
}

// SearchName implements extension.Searcher.
func (r *running) SearchName() string { return "TMDB" }

// Search implements extension.Searcher: the films TMDB finds for the words
// typed, those of the library leading to their page.
func (r *running) Search(ctx context.Context, text string, limit int) ([]extension.Result, error) {
	text, ok := cleanQuery(text)
	if !ok || limit <= 0 {
		return nil, nil
	}
	key, _ := r.current()
	if key == nil {
		return nil, errNoKey
	}
	cacheKey := extension.Fold(text)
	now := time.Now()
	found, ok := r.searches.get(cacheKey, now)
	if !ok {
		var err error
		found, err = r.client.search(ctx, *key, text, 0)
		if err != nil {
			return nil, err
		}
		r.searches.put(cacheKey, found, now)
	}
	pages, _ := r.env.Services.Provider(extension.FilmPages)
	byID, loose := r.library()
	var out []extension.Result
	for _, f := range found {
		if f.ID <= 0 || f.ID > maxTMDBID || strings.TrimSpace(f.Title) == "" {
			continue
		}
		year := yearOf(f.ReleaseDate)
		res := extension.Result{Title: f.Title, Kind: extension.KindFilm}
		res.Year, _ = strconv.Atoi(year)
		if file := strings.TrimPrefix(imagePath(f.PosterPath), "/"); file != "" {
			res.Image = prefix + "affiche/w342/" + file
		}
		e, in := byID[f.ID]
		if !in {
			e, in = findLoose(loose, f.Title, f.OriginalTitle, year)
		}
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
func (r *running) Image(e extension.Entry) string {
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

// setArt keeps TMDB's own poster of a matched film, without changing its
// revision: it is not a choice of the user.
func (r *running) setArt(ref string, id int, art string) {
	art = imagePath(art)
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
}
