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

func (c cached) fresh(now time.Time) bool {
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
	if json.Unmarshal(raw, &c) != nil || c.Format != 1 || (c.Found && c.Details == nil) {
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
		saved = cached{Format: 1, Fetched: now.UTC(), Found: true, Details: &d}
	case errors.Is(err, errNotFound):
		saved = cached{Format: 1, Fetched: now.UTC()}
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

// view is what the fragment shows.
type view struct {
	Message  string
	Settings bool // link to the settings page
	Note     string
	Prefix   string

	ID            int
	Title         string
	OriginalTitle string
	Released      string
	Runtime       string
	Genres        string
	Directors     string
	Cast          []string
	Rating        string
	Overview      string
	Poster        string
}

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
		v.Released = t.Format("02/01/2006")
	}
	if d.Runtime > 0 {
		v.Runtime = fmt.Sprintf("%d h %02d", d.Runtime/60, d.Runtime%60)
	}
	var genres, directors []string
	for _, g := range d.Genres {
		genres = append(genres, g.Name)
	}
	for _, p := range d.Credits.Crew {
		directors = append(directors, p.Name)
	}
	v.Genres = strings.Join(genres, ", ")
	v.Directors = strings.Join(directors, ", ")
	for _, p := range d.Credits.Cast {
		if p.Character != "" {
			v.Cast = append(v.Cast, p.Name+" ("+p.Character+")")
		} else {
			v.Cast = append(v.Cast, p.Name)
		}
	}
	if d.VoteCount > 0 {
		v.Rating = strings.Replace(fmt.Sprintf("%.1f / 10 (%d votes)", d.VoteAverage, d.VoteCount), ".", ",", 1)
	}
	if file := strings.TrimPrefix(d.PosterPath, "/"); file != "" {
		v.Poster = "affiche/w342/" + file
	}
	return v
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

var fragmentTemplate = template.Must(template.New("fragment").Funcs(template.FuncMap{
	"attribution": func() template.HTML { return attribution },
}).Parse(`<h2>Fiche TMDB</h2>
{{- if .Message}}
<p class="tmdb-message">{{.Message}}{{if .Settings}} <a href="{{.Prefix}}">Réglages TMDB</a>{{end}}</p>
{{- else}}
{{- with .Note}}
<p class="tmdb-message">{{.}}</p>
{{- end}}
{{- with .Poster}}
<img class="tmdb-affiche" src="{{$.Prefix}}{{.}}" alt="Affiche de {{$.Title}}" width="185" data-mosaune-affiche>
{{- end}}
{{- with .Overview}}
<p id="tmdb-resume">{{.}}</p>
{{- end}}
<dl class="tmdb-fiche mosaune-infos">
<dt>Titre</dt><dd id="tmdb-titre">{{.Title}}</dd>
{{- with .OriginalTitle}}<dt>Titre original</dt><dd>{{.}}</dd>{{end}}
{{- with .Released}}<dt>Sortie</dt><dd>{{.}}</dd>{{end}}
{{- with .Runtime}}<dt>Durée</dt><dd>{{.}}</dd>{{end}}
{{- with .Genres}}<dt>Genres</dt><dd>{{.}}</dd>{{end}}
{{- with .Directors}}<dt>Réalisation</dt><dd>{{.}}</dd>{{end}}
{{- with .Cast}}<dt>Avec</dt><dd>{{range $i, $p := .}}{{if $i}}, {{end}}{{$p}}{{end}}</dd>{{end}}
{{- with .Rating}}<dt>Note TMDB</dt><dd>{{.}}</dd>{{end}}
</dl>
<p><a href="https://www.themoviedb.org/movie/{{.ID}}" rel="noreferrer">Voir sur TMDB</a></p>
{{- end}}
{{attribution}}
`))
