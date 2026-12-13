package tmdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"mosaune/internal/extension"
)

const (
	foundTTL   = 30 * 24 * time.Hour
	missingTTL = 24 * time.Hour
	maxTitle   = 200
	maxCached  = 10000 // files per cache folder
	detailsDir = "fiches"
	postersDir = "affiches"
)

// cached is a saved answer, found or not.
type cached struct {
	Format  int       `json:"format"`
	Fetched time.Time `json:"fetched"`
	Found   bool      `json:"found"`
	Details *Details  `json:"details,omitempty"`
}

// cacheFormat 2 adds the backdrop and the cast photos, 3 the suggested
// films. An older answer is still shown, but looked up again when a key
// allows it.
const cacheFormat = 3

func (c cached) fresh(now time.Time) bool {
	if c.Format < cacheFormat {
		return false
	}
	ttl := missingTTL
	if c.Found {
		ttl = foundTTL
	}
	return now.Sub(c.Fetched) < ttl
}

func cacheName(title string, year int) string {
	h := sha256.Sum256([]byte(strings.ToLower(title) + "\x00" + strconv.Itoa(year)))
	return hex.EncodeToString(h[:12]) + ".json"
}

func (r *running) readCache(name string) (cached, bool) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, detailsDir, name))
	if err != nil {
		return cached{}, false
	}
	var c cached
	if json.Unmarshal(raw, &c) != nil || c.Format < 1 || c.Format > cacheFormat || (c.Found && c.Details == nil) {
		return cached{}, false
	}
	return c, true
}

// saveCache keeps an answer obtained with the key of this revision, unless
// the key has changed or been removed since: a lookup started before the
// change is not applied after it. The check holds until the file is written.
func (r *running) saveCache(revision int, dir, name string, raw []byte) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if revision >= 0 && r.saved.Revision != revision {
		return
	}
	folder := filepath.Join(r.env.Data, dir)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		r.env.Log.Printf("cache : %v", err)
		return
	}
	if _, err := os.Stat(filepath.Join(folder, name)); errors.Is(err, os.ErrNotExist) {
		if entries, err := os.ReadDir(folder); err == nil && len(entries) >= maxCached {
			return // full: shown this time, not kept
		}
	}
	if err := writeFile(folder, name, raw); err != nil {
		r.env.Log.Printf("cache : %v", err)
	}
}

// filmDetails answers fiche.js with an HTML fragment for one film.
func (r *running) filmDetails(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	title := strings.TrimSpace(q.Get("titre"))
	year := 0
	if a := q.Get("annee"); a != "" && a != "0" {
		y, err := strconv.Atoi(a)
		if err != nil || y < 1870 || y > 2200 {
			r.fragment(w, http.StatusBadRequest, view{Message: "Année invalide."})
			return
		}
		year = y
	}
	if title == "" || utf8.RuneCountInString(title) > maxTitle || !utf8.ValidString(title) {
		r.fragment(w, http.StatusBadRequest, view{Message: "Titre invalide."})
		return
	}
	name := cacheName(title, year)
	saved, ok := r.readCache(name)
	now := time.Now()
	if ok && saved.fresh(now) {
		r.fragment(w, http.StatusOK, r.view(saved))
		return
	}
	key, revision := r.current()
	if key == nil {
		if ok {
			r.fragment(w, http.StatusOK, r.view(saved))
			return
		}
		r.fragment(w, http.StatusOK, view{Message: "Aucune clé TMDB n’est enregistrée.", Settings: true})
		return
	}
	d, err := r.client.find(req.Context(), *key, title, year)
	if req.Context().Err() != nil {
		return
	}
	switch {
	case err == nil:
		saved = cached{Format: cacheFormat, Fetched: now.UTC(), Found: true, Details: &d}
	case errors.Is(err, errNotFound):
		saved = cached{Format: cacheFormat, Fetched: now.UTC()}
	default:
		v := view{Message: "Fiche TMDB indisponible : " + err.Error(), Settings: errors.Is(err, errRefused)}
		if ok {
			// An older answer is better than nothing; say that it is.
			v = r.view(saved)
			v.Note = "Fiche enregistrée le " + saved.Fetched.Local().Format("02/01/2006") + " ; mise à jour impossible : " + err.Error()
		}
		r.fragment(w, http.StatusOK, v)
		return
	}
	if raw, err := json.Marshal(saved); err == nil {
		r.saveCache(revision, detailsDir, name, raw)
	}
	r.fragment(w, http.StatusOK, r.view(saved))
}

// view is what the fragment shows. Image addresses are relative to the
// extension's prefix.
type view struct {
	Message  string
	Settings bool // link to the settings page
	Note     string
	Prefix   string

	ID            int
	Title         string
	OriginalTitle string
	Year          string
	Runtime       string
	Genres        string
	Directors     string
	Cast          []person
	Rating        string // "6,1"
	RatingLabel   string // "6,1 sur 10 (274 votes)"
	Overview      string
	Poster        string
	Backdrop      string
	Suggestions   []suggested
}

// person is one entry of the cast row.
type person struct {
	Name, Role, Photo, Initials string
}

// suggested is one entry of the suggested films row.
type suggested struct {
	ID                    int
	Title, Original, Year string
	Poster                string
	Tint                  int // jacket tint of the theme when there is no poster
}

const maxGenres = 3

func (r *running) view(c cached) view {
	if !c.Found {
		return view{Message: "Aucun film correspondant trouvé sur TMDB (titre et année du dossier)."}
	}
	d := c.Details
	v := view{ID: d.ID, Title: d.Title, Overview: d.Overview}
	if d.OriginalTitle != d.Title {
		v.OriginalTitle = d.OriginalTitle
	}
	if t, err := time.Parse("2006-01-02", d.ReleaseDate); err == nil {
		v.Year = strconv.Itoa(t.Year())
	}
	switch {
	case d.Runtime >= 60:
		v.Runtime = fmt.Sprintf("%d h %02d", d.Runtime/60, d.Runtime%60)
	case d.Runtime > 0:
		v.Runtime = fmt.Sprintf("%d min", d.Runtime)
	}
	var genres, directors []string
	for _, g := range d.Genres {
		if len(genres) < maxGenres {
			genres = append(genres, g.Name)
		}
	}
	for _, p := range d.Credits.Crew {
		directors = append(directors, p.Name)
	}
	v.Genres = strings.Join(genres, ", ")
	v.Directors = strings.Join(directors, ", ")
	for _, p := range d.Credits.Cast {
		pp := person{Name: p.Name, Role: p.Character, Initials: initials(p.Name)}
		if file := strings.TrimPrefix(p.ProfilePath, "/"); file != "" {
			pp.Photo = "affiche/w185/" + file
		}
		v.Cast = append(v.Cast, pp)
	}
	if d.VoteCount > 0 {
		v.Rating = strings.Replace(fmt.Sprintf("%.1f", d.VoteAverage), ".", ",", 1)
		v.RatingLabel = fmt.Sprintf("%s sur 10 (%d votes)", v.Rating, d.VoteCount)
	}
	if file := strings.TrimPrefix(d.PosterPath, "/"); file != "" {
		v.Poster = "affiche/w342/" + file
	}
	if file := strings.TrimPrefix(d.BackdropPath, "/"); file != "" {
		v.Backdrop = "affiche/w780/" + file
	}
	for _, s := range d.Recommendations.Results {
		sv := suggested{ID: s.ID, Title: s.Title, Tint: s.ID % 6}
		if s.OriginalTitle != s.Title {
			sv.Original = s.OriginalTitle
		}
		if t, err := time.Parse("2006-01-02", s.ReleaseDate); err == nil {
			sv.Year = strconv.Itoa(t.Year())
		}
		if file := strings.TrimPrefix(s.PosterPath, "/"); file != "" {
			sv.Poster = "affiche/w342/" + file
		}
		v.Suggestions = append(v.Suggestions, sv)
	}
	return v
}

// initials stands in for a missing photo: first letters of the first and
// last words of a name.
func initials(name string) string {
	words := strings.Fields(name)
	if len(words) == 0 {
		return ""
	}
	first := func(s string) string {
		r, _ := utf8.DecodeRuneInString(s)
		return strings.ToUpper(string(r))
	}
	if len(words) == 1 {
		return first(words[0])
	}
	return first(words[0]) + first(words[len(words)-1])
}

func (r *running) fragment(w http.ResponseWriter, code int, v view) {
	// Addresses in the fragment are absolute: it is shown inside the page of
	// another extension.
	v.Prefix, _ = r.env.Services.Provider(extension.FilmDetails)
	var buf bytes.Buffer
	if err := fragmentTemplate.Execute(&buf, v); err != nil {
		http.Error(w, "Fiche TMDB illisible.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(buf.Bytes())
}

// poster serves a poster from the cache, or downloads it once. Images come
// through Mosaune: the pages accept no image from another site.
func (r *running) poster(w http.ResponseWriter, req *http.Request) {
	size, file := req.PathValue("size"), req.PathValue("file")
	if !posterSizes[size] || !posterFile.MatchString(file) {
		http.NotFound(w, req)
		return
	}
	name := size + "-" + file
	raw, err := os.ReadFile(filepath.Join(r.env.Data, postersDir, name))
	ctype := ""
	if err == nil {
		ctype = http.DetectContentType(raw)
	} else {
		raw, ctype, err = r.client.poster(req.Context(), size, file)
		if req.Context().Err() != nil {
			return
		}
		if errors.Is(err, errNotFound) {
			http.NotFound(w, req)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		r.saveCache(-1, postersDir, name, raw)
	}
	if ctype != "image/jpeg" && ctype != "image/png" {
		http.Error(w, "Image illisible.", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", ctype)
	// A poster never changes under its name.
	w.Header().Set("Cache-Control", "private, max-age=604800, immutable")
	_, _ = w.Write(raw)
}

// The fragment fills the film page's slots (extension.FilmDetails): each
// element marked data-mosaune-place gives its children to the matching
// [data-mosaune-fiche-…] slot of the page; the rest stays where it is put.
var fragmentTemplate = template.Must(template.New("fragment").Funcs(template.FuncMap{
	"attribution": func() template.HTML { return attribution },
}).Parse(`
{{- if .Message}}
<p class="mosaune-discret tmdb-message">{{.Message}}{{if .Settings}} <a href="{{.Prefix}}">Réglages TMDB</a>{{end}}</p>
{{- else}}
{{- with .Note}}
<p class="mosaune-discret tmdb-message">{{.}}</p>
{{- end}}
{{- with .Backdrop}}
<div data-mosaune-place="fond"><img src="{{$.Prefix}}{{.}}" alt=""></div>
{{- end}}
{{- with .Poster}}
<div data-mosaune-place="affiche"><img src="{{$.Prefix}}{{.}}" alt="Affiche de {{$.Title}}" width="342" height="513"></div>
{{- end}}
<div data-mosaune-place="titre">{{.Title}}</div>
{{- if or .Directors .OriginalTitle}}
<div data-mosaune-place="sous-titre">{{with .Directors}}Réalisé par {{.}}{{end}}{{if and .Directors .OriginalTitle}} · {{end}}{{with .OriginalTitle}}<span lang="">{{.}}</span>{{end}}</div>
{{- end}}
<ul data-mosaune-place="meta">
{{- with .Year}}<li>{{.}}</li>{{end}}
{{- with .Runtime}}<li>{{.}}</li>{{end}}
{{- with .Genres}}<li>{{.}}</li>{{end}}
{{- with .Rating}}<li><span class="mosaune-note" data-icone="note" title="Note des membres de TMDB : {{$.RatingLabel}}">{{.}}<span class="mosaune-note-source"><span class="mosaune-invisible">sur 10, note </span>TMDB</span></span></li>{{end}}
</ul>
{{- with .Overview}}
<p id="tmdb-resume" class="mosaune-resume">{{.}}</p>
{{- end}}
{{- with .Cast}}
<section class="mosaune-section" aria-labelledby="tmdb-distribution">
<h2 id="tmdb-distribution">Distribution</h2>
<ul class="mosaune-rangee">
{{- range .}}
<li class="mosaune-personne"><span class="mosaune-portrait">{{if .Photo}}<img src="{{$.Prefix}}{{.Photo}}" alt="" width="185" height="278" loading="lazy">{{else}}<span aria-hidden="true">{{.Initials}}</span>{{end}}</span><span class="mosaune-personne-nom">{{.Name}}</span>{{with .Role}}<span class="mosaune-personne-role">{{.}}</span>{{end}}</li>
{{- end}}
</ul>
</section>
{{- end}}
{{- with .Suggestions}}
<section class="mosaune-section" aria-labelledby="tmdb-suggestions">
<h2 id="tmdb-suggestions">Films suggérés</h2>
<ul class="mosaune-rangee mosaune-rangee-affiches" data-mosaune-suggestions>
{{- range .}}
<li class="mosaune-suggestion" data-titre="{{.Title}}" data-original="{{.Original}}" data-annee="{{.Year}}"><a class="mosaune-carte" href="https://www.themoviedb.org/movie/{{.ID}}" target="_blank" rel="noopener noreferrer"><span class="mosaune-jaquette" data-teinte="{{.Tint}}">{{if .Poster}}<img src="{{$.Prefix}}{{.Poster}}" alt="" width="342" height="513" loading="lazy">{{else}}<span aria-hidden="true">{{.Title}}</span>{{end}}</span><span class="mosaune-carte-titre">{{.Title}}</span>{{with .Year}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}<span class="mosaune-suggestion-etat" data-mosaune-etat></span></a></li>
{{- end}}
</ul>
</section>
{{- end}}
<p class="mosaune-source"><a href="https://www.themoviedb.org/movie/{{.ID}}" target="_blank" rel="noopener noreferrer" data-icone="lien">Voir sur TMDB</a></p>
{{- end}}
{{attribution}}
`))
