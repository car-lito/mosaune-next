package tmdb

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"mosaune/internal/extension"
)

// The summary of the details already saved: what the lists of Films need
// (dates, ratings, genres, people, suggestions), kept in memory and in one
// file, so that neither the opening of a page nor a restart reads thousands
// of details files. It holds nothing of its own: without it, or when a
// details file is more recent, everything comes back from the details.
const (
	summaryFile = "resume-films.json"
	// summaryFormat 2 adds the themes, countries, studios and identifiers of
	// the details of format 6. A summary of format 1 is still shown, but
	// counts none of its films as current: they are all renewed.
	summaryFormat    = 2
	oldSummaryFormat = 1
)

// filmFacts is what the lists use of the details of one film.
type filmFacts struct {
	Released   string   `json:"released,omitempty"`
	Minutes    int      `json:"minutes,omitempty"`
	Rating     float64  `json:"rating,omitempty"`
	Votes      int      `json:"votes,omitempty"`
	Genres     []string `json:"genres,omitempty"`
	Themes     []string `json:"themes,omitempty"`
	Collection string   `json:"collection,omitempty"`
	// CollectionID is TMDB's identifier.
	CollectionID int     `json:"collection_id,omitempty"`
	Countries    []named `json:"countries,omitempty"`
	Studios      []named `json:"studios,omitempty"`
	Suggested    []int   `json:"suggested,omitempty"` // TMDB films, the closest first
}

type savedSummary struct {
	Format int       `json:"format"`
	Saved  time.Time `json:"saved"`
	// Films by TMDB identifier.
	Films map[int]summaryFilm `json:"films"`
	// Suggestions are the films named in Films.Suggested, each once.
	Suggestions map[int]Suggestion `json:"suggestions"`
}

type summaryFilm struct {
	filmFacts
	Fetched time.Time `json:"fetched"`
	Current bool      `json:"current,omitempty"` // details of the current format
	Credits []credit  `json:"credits"`
}

func factsOf(d *Details) filmFacts {
	f := filmFacts{Released: d.ReleaseDate, Minutes: d.Runtime, Rating: d.VoteAverage, Votes: d.VoteCount}
	for _, g := range d.Genres {
		if n := strings.TrimSpace(g.Name); n != "" {
			f.Genres = append(f.Genres, n)
		}
	}
	f.Themes = themesOf(d.Genres, d.Keywords.List)
	if d.Collection != nil {
		f.Collection, f.CollectionID = strings.TrimSpace(d.Collection.Name), d.Collection.ID
	}
	for _, c := range d.Countries {
		if c.Code != "" {
			f.Countries = append(f.Countries, c)
		}
	}
	for _, s := range d.Companies {
		if s.ID > 0 {
			f.Studios = append(f.Studios, s)
		}
	}
	for _, s := range d.Recommendations.Results {
		f.Suggested = append(f.Suggested, s.ID)
	}
	return f
}

// Themes (extension.Facts) of TMDB's genres, by identifier or, in the details
// saved before 0.15.2, by their name in the language asked.
var (
	genreThemes = map[int]string{
		12: extension.ThemeAdventure, 14: extension.ThemeFantasy, 27: extension.ThemeHorror,
		35: extension.ThemeComedy, 10749: extension.ThemeRomance, 10751: extension.ThemeFamily,
	}
	genreNames = map[string]string{
		"Aventure": extension.ThemeAdventure, "Fantastique": extension.ThemeFantasy, "Horreur": extension.ThemeHorror,
		"Comédie": extension.ThemeComedy, "Romance": extension.ThemeRomance, "Familial": extension.ThemeFamily,
	}
	// Keywords have one name, in English, whatever the language asked.
	keywordThemes = map[string]string{
		"christmas": extension.ThemeChristmas, "christmas eve": extension.ThemeChristmas,
		"christmas spirit": extension.ThemeChristmas, "santa claus": extension.ThemeChristmas,
	}
)

func themesOf(genres, keywords []named) []string {
	var out []string
	add := func(t string) {
		if t != "" && !contains(out, t) {
			out = append(out, t)
		}
	}
	for _, g := range genres {
		if g.ID != 0 {
			add(genreThemes[g.ID])
		} else {
			add(genreNames[strings.TrimSpace(g.Name)])
		}
	}
	for _, k := range keywords {
		add(keywordThemes[strings.ToLower(strings.TrimSpace(k.Name))])
	}
	return out
}

// loadSummary fills the store from the summary, if there is a readable one,
// and returns when it was written.
func (r *running) loadSummary() time.Time {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, summaryFile))
	if err != nil {
		return time.Time{}
	}
	var s savedSummary
	if json.Unmarshal(raw, &s) != nil || (s.Format != summaryFormat && s.Format != oldSummaryFormat) {
		return time.Time{} // rebuilt from the details
	}
	old := s.Format == oldSummaryFormat
	c := &r.credits
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	for id, f := range s.Films {
		for i := range f.Credits {
			f.Credits[i].Film, f.Credits[i].Fetched = id, f.Fetched
		}
		if old {
			var genres []named
			for _, g := range f.Genres {
				genres = append(genres, named{Name: g})
			}
			f.Themes, f.Current = themesOf(genres, nil), false
		}
		c.films[id], c.facts[id], c.fetched[id] = f.Credits, f.filmFacts, f.Fetched
		if f.Current {
			c.checked[id] = true
		}
	}
	for id, sg := range s.Suggestions {
		sg.ID = id
		c.suggested[id] = sg
	}
	return s.Saved
}

// forgetOlder drops from the store the films whose details file was written
// after the summary (by a version that does not keep one, or just before a
// stop): they are read again when needed.
func (r *running) forgetOlder(saved time.Time) {
	if saved.IsZero() {
		return
	}
	entries, err := os.ReadDir(filepath.Join(r.env.Data, detailsDir))
	if err != nil {
		return
	}
	// File systems round their times.
	limit := saved.Add(-2 * time.Second)
	for _, e := range entries {
		id, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(e.Name(), "m"), ".json"))
		if err != nil {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().After(limit) {
			r.credits.forget(id)
		}
	}
}

// saveSummary writes the store if it changed since the last time.
func (r *running) saveSummary() {
	c := &r.credits
	c.mu.Lock()
	if !c.dirty {
		c.mu.Unlock()
		return
	}
	c.dirty = false
	s := savedSummary{Format: summaryFormat, Saved: time.Now().UTC(), Films: make(map[int]summaryFilm, len(c.films)), Suggestions: map[int]Suggestion{}}
	for id, list := range c.films {
		f := c.facts[id]
		s.Films[id] = summaryFilm{filmFacts: f, Fetched: c.fetched[id], Current: c.checked[id], Credits: list}
		for _, sid := range f.Suggested {
			if sg, ok := c.suggested[sid]; ok {
				s.Suggestions[sid] = sg
			}
		}
	}
	// The lists are replaced, never changed in place: they can be written
	// without the lock.
	c.mu.Unlock()
	raw, err := json.Marshal(s)
	if err == nil {
		err = writeFile(r.env.Data, summaryFile, raw)
	}
	if err != nil {
		r.env.Log.Printf("résumé des fiches : %v", err)
		c.mu.Lock()
		c.dirty = true
		c.mu.Unlock()
	}
}

// matched lists the films of the library with a confirmed match, two files
// of the same film included.
func (r *running) matched() []matchedFilm {
	entries := r.env.Services.Library(extension.KindFilm)
	now := time.Now()
	out := make([]matchedFilm, 0, len(entries))
	r.fmu.RLock()
	defer r.fmu.RUnlock()
	for _, e := range entries {
		if st, ok := r.films[e.Ref]; ok && st.ID > 0 && st.valid(e, now) {
			out = append(out, matchedFilm{e.Ref, st.ID})
		}
	}
	return out
}

type matchedFilm struct {
	ref string
	id  int
}

// Facts implements extension.Informer, from memory only: a film whose
// details were not read yet is left out until the background pass.
func (r *running) Facts(ctx context.Context, kind string) map[string]extension.Facts {
	if kind != extension.KindFilm {
		return nil
	}
	list := r.matched()
	out := make(map[string]extension.Facts, len(list))
	// Taken first, without asking for the names meanwhile: a change of a
	// person locks the names, then the credits. The lists are replaced, never
	// changed in place.
	type known struct {
		facts   filmFacts
		credits []credit
		ok      bool
	}
	read := make([]known, len(list))
	r.credits.mu.RLock()
	for i, m := range list {
		f, ok := r.credits.facts[m.id]
		read[i] = known{f, r.credits.films[m.id], ok}
	}
	r.credits.mu.RUnlock()
	// One name for a person credited under several: the rule of the index
	// (identity), then the choice of the user.
	latest := map[int]credit{}
	for i := range read {
		for _, c := range read[i].credits {
			if o, ok := latest[c.Person]; !ok || c.newer(o) {
				latest[c.Person] = c
			}
		}
	}
	names := make(map[int]string, len(latest))
	name := func(c credit) extension.Named {
		n, ok := names[c.Person]
		if !ok {
			n = r.showPerson(c.Person, latest[c.Person].Name, "").Name
			names[c.Person] = n
		}
		return extension.Named{ID: strconv.Itoa(c.Person), Name: n}
	}
	for i, m := range list {
		if ctx.Err() != nil {
			return nil
		}
		if !read[i].ok {
			continue
		}
		f := read[i].facts
		facts := extension.Facts{ID: qualify(m.id), Released: f.Released, Minutes: f.Minutes, Rating: f.Rating, Votes: f.Votes, Genres: f.Genres, Themes: f.Themes, Collection: f.Collection}
		if f.CollectionID > 0 {
			facts.CollectionID = qualify(f.CollectionID)
		}
		for _, c := range f.Countries {
			facts.Countries = append(facts.Countries, extension.Named{ID: c.Code, Name: c.Name})
		}
		for _, s := range f.Studios {
			facts.Studios = append(facts.Studios, extension.Named{ID: qualify(s.ID), Name: s.Name})
		}
		for _, c := range read[i].credits {
			switch {
			case c.Cast:
				facts.Actors = append(facts.Actors, name(c))
			case c.Role == crewJobs["Director"]:
				facts.Directors = append(facts.Directors, name(c))
			}
		}
		out[m.ref] = facts
	}
	return out
}

// qualify writes a TMDB identifier as the contract asks: named by its source.
func qualify(id int) string { return "tmdb:" + strconv.Itoa(id) }

// ownedTitles are the folded titles of the films of the library without a
// confirmed match: a TMDB film of the same title, whatever its year, is not
// said missing.
func ownedTitles(loose []extension.Entry) map[string]bool {
	titles := map[string]bool{}
	for _, e := range loose {
		titles[extension.Fold(e.Title)] = true
		for _, o := range e.Other {
			titles[extension.Fold(o)] = true
		}
	}
	return titles
}

func (s Suggestion) in(titles map[string]bool) bool {
	return len(titles) > 0 && (titles[extension.Fold(s.Title)] || titles[extension.Fold(s.OriginalTitle)])
}

// outside is a film not in the library as other extensions receive it: its
// page is the one of pages (FilmPages), or TMDB's site without.
func (s Suggestion) outside(pages string) extension.Result {
	res := extension.Result{ID: qualify(s.ID), Title: s.Title, Kind: extension.KindFilm, Released: s.ReleaseDate}
	res.Year, _ = strconv.Atoi(yearOf(s.ReleaseDate))
	if file := strings.TrimPrefix(imagePath(s.PosterPath), "/"); file != "" {
		res.Image = prefix + "affiche/w342/" + file
	}
	if pages != "" {
		res.Href = pages + "externe/" + strconv.Itoa(s.ID)
	} else {
		res.Href, res.External = "https://www.themoviedb.org/movie/"+strconv.Itoa(s.ID), true
	}
	return res
}

// Suggest implements extension.Informer: the films TMDB suggests most often,
// and highest, next to those of the library, without the ones it has. A film
// of the library not matched yet is recognised by its title, whatever its
// year: nothing owned is said missing.
func (r *running) Suggest(ctx context.Context, kind string, limit int) []extension.Result {
	if kind != extension.KindFilm || limit <= 0 {
		return nil
	}
	list := r.matched()
	owned := make(map[int]bool, len(list))
	for _, m := range list {
		owned[m.id] = true
	}
	_, loose := r.library()
	titles := ownedTitles(loose)
	pages, _ := r.env.Services.Provider(extension.FilmPages)

	r.credits.mu.RLock()
	defer r.credits.mu.RUnlock()
	score := map[int]int{}
	seen := map[int]bool{}
	for _, m := range list {
		if seen[m.id] {
			continue
		}
		seen[m.id] = true
		for i, id := range r.credits.facts[m.id].Suggested {
			if !owned[id] {
				score[id] += maxSuggestions + 1 - i
			}
		}
	}
	ids := make([]int, 0, len(score))
	for id := range score {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if score[ids[i]] != score[ids[j]] {
			return score[ids[i]] > score[ids[j]]
		}
		return ids[i] < ids[j]
	})
	var out []extension.Result
	for _, id := range ids {
		if ctx.Err() != nil || len(out) == limit {
			break
		}
		s, ok := r.credits.suggested[id]
		if !ok || s.in(titles) {
			continue
		}
		out = append(out, s.outside(pages))
	}
	return out
}
