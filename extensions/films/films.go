// Package films is the Films extension: its section, the classement rules,
// the indexing of film files and their detail pages. The kernel knows none
// of these rules; it only installs, starts and removes this package.
//
// The video player and the online details (TMDB) are separate extensions,
// found through their capabilities.
package films

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"html/template"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

const indexFile = "index.json"

type films struct{ limits Limits }

// New returns the Films extension.
func New() extension.Extension { return films{limits: defaultLimits} }

func (films) Manifest() extension.Manifest {
	return extension.Manifest{
		ID:      "films",
		Name:    "Films",
		Summary: "Rubrique Films : classement, indexation des fichiers vidéo du dossier médias, fiches et lecture.",
		// The player is a separate extension, shared with Séries.
		Needs: []string{extension.VideoPlayer},
	}
}

type savedIndex struct {
	Format  int       `json:"format"`
	Scanned time.Time `json:"scanned"`
	Films   []Film    `json:"films"`
}

type running struct {
	env    extension.Env
	limits Limits
	mux    *http.ServeMux

	mu      sync.RWMutex
	films   []Film
	byID    map[string]int
	scanned time.Time
	problem string
}

func (f films) Start(env extension.Env) (extension.Running, error) {
	r := &running{env: env, limits: f.limits, mux: http.NewServeMux()}
	r.mux.HandleFunc("GET /{$}", r.list)
	r.mux.HandleFunc("GET /fiche/{id}", r.detail)
	r.mux.HandleFunc("GET /fichier/{id}", r.file)
	r.mux.HandleFunc("POST /reindex", r.reindex)
	r.index(context.Background())
	return r, nil
}

// index scans the media folder. When it cannot, the last saved index is
// shown with the reason, never an empty list presented as a result. When
// ctx is cancelled (the extension is being removed), it stops without
// writing anything and returns false.
func (r *running) index(ctx context.Context) bool {
	var found []Film
	var problem string
	now := time.Now().UTC()
	if r.env.Media == nil {
		problem = "Aucun dossier médias n’est disponible."
	} else {
		var err error
		found, err = Scan(ctx, r.env.Media, r.limits)
		switch {
		case ctx.Err() != nil:
			return false
		case errors.Is(err, ErrLimit):
			problem = fmt.Sprintf("Exploration arrêtée (%v) : seuls les %d premiers films sont listés.", err, len(found))
		case err != nil:
			problem = "Le dossier médias n’a pas pu être lu."
			found = nil
		}
	}
	if found == nil && problem != "" {
		if saved, ok := r.load(); ok {
			r.set(saved.Films, saved.Scanned, problem+" Dernier index enregistré affiché.")
			return true
		}
		r.set(nil, time.Time{}, problem)
		return true
	}
	if ctx.Err() != nil {
		return false
	}
	if err := r.save(savedIndex{Format: 1, Scanned: now, Films: found}); err != nil {
		r.env.Log.Printf("index : %v", err)
		if problem == "" {
			problem = "L’index n’a pas pu être enregistré dans le volume."
		}
	}
	r.set(found, now, problem)
	return true
}

func (r *running) set(list []Film, scanned time.Time, problem string) {
	byID := make(map[string]int, len(list))
	for i, f := range list {
		byID[f.ID] = i
	}
	r.mu.Lock()
	r.films, r.byID, r.scanned, r.problem = list, byID, scanned, problem
	r.mu.Unlock()
}

func (r *running) load() (savedIndex, bool) {
	var saved savedIndex
	raw, err := os.ReadFile(filepath.Join(r.env.Data, indexFile))
	if err != nil || json.Unmarshal(raw, &saved) != nil || saved.Format != 1 {
		return savedIndex{}, false
	}
	Sort(saved.Films)
	return saved, true
}

func (r *running) save(saved savedIndex) error {
	if saved.Films == nil {
		saved.Films = []Film{}
	}
	raw, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(r.env.Data, ".index-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(r.env.Data, indexFile))
}

func (r *running) Sections() []extension.Section {
	return []extension.Section{{Title: "Films", Path: "", Icon: "films"}}
}

func (r *running) ServeHTTP(w http.ResponseWriter, req *http.Request) { r.mux.ServeHTTP(w, req) }

func (r *running) Close() error { return nil }

func (r *running) reindex(w http.ResponseWriter, req *http.Request) {
	if !r.index(req.Context()) {
		http.Error(w, "Réindexation interrompue.", http.StatusServiceUnavailable)
		return
	}
	// Relative to the page, whatever prefix the kernel mounts us under.
	w.Header().Set("Location", "./")
	w.WriteHeader(http.StatusSeeOther)
}

func (r *running) list(w http.ResponseWriter, req *http.Request) {
	r.mu.RLock()
	data := struct {
		Shell   extension.Shell
		Films   []Film
		Scanned string
		Problem string
	}{extension.NewShell(req, r.env.Services, "Films"), r.films, formatTime(r.scanned), r.problem}
	r.mu.RUnlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = listTemplate.Execute(w, data)
}

func (r *running) detail(w http.ResponseWriter, req *http.Request) {
	r.mu.RLock()
	i, ok := r.byID[req.PathValue("id")]
	var film Film
	if ok {
		film = r.films[i]
	}
	r.mu.RUnlock()
	if !ok {
		http.NotFound(w, req)
		return
	}
	data := struct {
		Shell    extension.Shell
		Film     Film
		Size     string
		Modified string
		Player   string // prefix of the video player, "" without one
		Details  string // prefix of the online details source, "" without one
		Type     string
	}{Film: film, Size: formatSize(film.Size), Modified: formatTime(film.Modified), Type: mimeType(film.Path)}
	if r.env.Services != nil {
		if p, ok := r.env.Services.Provider(extension.VideoPlayer); ok {
			data.Player = p
		}
		if p, ok := r.env.Services.Provider(extension.FilmDetails); ok {
			data.Details = p
		}
	}
	var scripts []string
	if data.Player != "" {
		scripts = append(scripts, data.Player+"lecteur.js")
	}
	if data.Details != "" {
		scripts = append(scripts, data.Details+"fiche.js")
	}
	data.Shell = extension.NewShell(req, r.env.Services, film.Title, scripts...)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = detailTemplate.Execute(w, data)
}

// file serves a film for the player, with HTTP ranges so that the browser
// can move through it. Only files of the index are served, read-only.
func (r *running) file(w http.ResponseWriter, req *http.Request) {
	r.mu.RLock()
	i, ok := r.byID[req.PathValue("id")]
	var film Film
	if ok {
		film = r.films[i]
	}
	r.mu.RUnlock()
	if !ok || r.env.Media == nil {
		http.NotFound(w, req)
		return
	}
	f, err := r.env.Media.Open(film.Path)
	if err != nil {
		http.NotFound(w, req)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, req)
		return
	}
	content, ok := f.(io.ReadSeeker)
	if !ok {
		http.Error(w, "Ce fichier ne peut pas être lu par plages.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", mimeType(film.Path))
	// Keeps the file's own name if the user saves it.
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": path.Base(film.Path)}))
	extension.ServeMedia(w, req, info.ModTime(), content)
}

// mimeType is the declared type of a video file. The browser still decides
// from the content whether it can play it.
func mimeType(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".mov":
		return "video/quicktime"
	case ".avi":
		return "video/x-msvideo"
	case ".ts", ".m2ts":
		return "video/mp2t"
	case ".mpg", ".mpeg":
		return "video/mpeg"
	}
	return "application/octet-stream"
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04:05 MST")
}

func formatSize(n int64) string {
	units := []string{"o", "Kio", "Mio", "Gio", "Tio"}
	v, u := float64(n), 0
	for v >= 1024 && u < len(units)-1 {
		v /= 1024
		u++
	}
	if u == 0 {
		return fmt.Sprintf("%d o", n)
	}
	return fmt.Sprintf("%.1f %s", v, units[u])
}

// teinte picks one of the theme's six jacket tints for a film, always the
// same for the same film.
func teinte(id string) int {
	h := fnv.New32a()
	h.Write([]byte(id))
	return int(h.Sum32() % 6)
}

var funcs = template.FuncMap{"teinte": teinte}

// The pages use the kernel's shell and theme classes (docs/themes.md). Links
// to Films' own pages are relative so they work under any prefix.
var listTemplate = extension.Page("list", funcs, `
{{- template "debut" .Shell}}
<header class="mosaune-entete">
<div>
<h1>Films</h1>
{{- if .Films}}
<p id="count" class="mosaune-discret">{{len .Films}} film(s){{with .Scanned}}, index du {{.}}{{end}}.</p>
{{- else}}
<p id="count" class="mosaune-discret">Aucun film trouvé{{with .Scanned}} (index du {{.}}){{end}}.</p>
{{- end}}
</div>
<form method="post" action="reindex"><button type="submit" class="mosaune-bouton">Réindexer</button></form>
</header>
{{- with .Problem}}
<p class="mosaune-alerte mosaune-bloc"><strong>Problème :</strong> {{.}}</p>
{{- end}}
{{- if .Films}}
<ul id="films" class="mosaune-grille">
{{- range .Films}}
<li><a class="mosaune-carte" href="fiche/{{.ID}}"><span class="mosaune-jaquette" data-teinte="{{teinte .ID}}" aria-hidden="true">{{.Title}}</span><span class="mosaune-carte-titre">{{.Title}}</span>{{if .Year}}<span class="mosaune-carte-annee">{{.Year}}</span>{{end}}</a></li>
{{- end}}
</ul>
{{- else}}
<p class="mosaune-panneau">Rangez chaque film dans un dossier « Titre (Année) » du dossier médias, puis réindexez.</p>
{{- end}}
{{- template "fin" .Shell}}`)

// The poster and the round button both start the film.
var detailTemplate = extension.Page("detail", funcs, `
{{- define "source"}}data-src="../fichier/{{.Film.ID}}" data-titre="{{.Film.Title}}{{with .Film.Year}} ({{.}}){{end}}" data-type="{{.Type}}"{{end}}
{{- template "debut" .Shell}}
<article class="mosaune-fiche">
<div class="mosaune-fiche-fond" data-mosaune-fiche-fond aria-hidden="true"></div>
<p class="mosaune-fil"><a href="../" data-icone="retour">Films</a></p>
{{- if .Player}}
<button type="button" class="mosaune-fiche-affiche" data-mosaune-lire {{template "source" .}} aria-label="Lire {{.Film.Title}}">
<span class="mosaune-jaquette" data-teinte="{{teinte .Film.ID}}" data-mosaune-fiche-affiche><span aria-hidden="true">{{.Film.Title}}</span></span>
<span class="mosaune-affiche-lecture" aria-hidden="true"><span class="mosaune-rond-lecture" data-icone="lecture"></span></span>
</button>
{{- else}}
<div class="mosaune-fiche-affiche">
<span class="mosaune-jaquette" data-teinte="{{teinte .Film.ID}}" data-mosaune-fiche-affiche><span aria-hidden="true">{{.Film.Title}}</span></span>
</div>
{{- end}}
<div class="mosaune-fiche-corps">
<h1 id="title" data-mosaune-fiche-titre>{{.Film.Title}}</h1>
<p class="mosaune-fiche-sous-titre" data-mosaune-fiche-sous-titre></p>
<ul class="mosaune-fiche-meta" data-mosaune-fiche-meta>
{{- if .Film.Year}}<li>{{.Film.Year}}</li>{{end}}
</ul>
<div class="mosaune-actions">
{{- if .Player}}
<button type="button" id="lire" class="mosaune-rond-lecture" data-icone="lecture" data-mosaune-lire {{template "source" .}} aria-label="Lire" title="Lire"></button>
{{- else}}
<p class="mosaune-discret">Aucun lecteur vidéo n’est installé.</p>
{{- end}}
</div>
{{- if .Details}}
<div id="fiche-en-ligne" data-mosaune-fiche-film data-titre="{{.Film.Title}}" data-annee="{{.Film.Year}}" aria-live="polite"></div>
{{- end}}
<details class="mosaune-details">
<summary>Fichier</summary>
<dl class="mosaune-infos">
<dt>Année</dt><dd id="year">{{if .Film.Year}}{{.Film.Year}}{{else}}inconnue{{end}}</dd>
<dt>Fichier</dt><dd><code id="path">{{.Film.Path}}</code></dd>
<dt>Taille</dt><dd>{{.Size}}</dd>
<dt>Modifié le</dt><dd>{{.Modified}}</dd>
</dl>
</details>
</div>
</article>
{{- template "fin" .Shell}}`)
