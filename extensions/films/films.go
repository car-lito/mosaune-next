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
	return []extension.Section{{Title: "Films", Path: ""}}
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

func (r *running) list(w http.ResponseWriter, _ *http.Request) {
	r.mu.RLock()
	data := struct {
		Films   []Film
		Scanned string
		Problem string
	}{r.films, formatTime(r.scanned), r.problem}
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

// Raw pages, like the kernel's: no style until the theme exists. Links are
// relative so the pages work under any prefix the kernel chooses.
var listTemplate = template.Must(template.New("list").Parse(`<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Films</title>
<link rel="stylesheet" href="/noyau/theme.css">
<script type="module" src="/noyau/mosaune.js"></script>
</head>
<body>
<p><a href="../../">Accueil</a></p>
<h1>Films</h1>
{{- with .Problem}}
<p><strong>Problème :</strong> {{.}}</p>
{{- end}}
{{- if .Films}}
<p id="count">{{len .Films}} film(s){{with .Scanned}}, index du {{.}}{{end}}.</p>
<ul id="films">
{{- range .Films}}
<li><a href="fiche/{{.ID}}">{{.Title}}</a>{{if .Year}} ({{.Year}}){{end}}</li>
{{- end}}
</ul>
{{- else}}
<p id="count">Aucun film trouvé{{with .Scanned}} (index du {{.}}){{end}}.</p>
{{- end}}
<form method="post" action="reindex"><button type="submit">Réindexer</button></form>
</body>
</html>
`))

var detailTemplate = template.Must(template.New("detail").Parse(`<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Film.Title}}</title>
<link rel="stylesheet" href="/noyau/theme.css">
<script type="module" src="/noyau/mosaune.js"></script>
{{- with .Player}}
<script type="module" src="{{.}}lecteur.js"></script>
{{- end}}
{{- with .Details}}
<script type="module" src="{{.}}fiche.js"></script>
{{- end}}
</head>
<body>
<p><a href="../../../">Accueil</a> · <a href="../">Films</a></p>
<h1 id="title">{{.Film.Title}}</h1>
{{- if .Player}}
<p><button type="button" id="lire" data-mosaune-lire data-src="../fichier/{{.Film.ID}}" data-titre="{{.Film.Title}}{{with .Film.Year}} ({{.}}){{end}}" data-type="{{.Type}}">Lire</button></p>
{{- else}}
<p>Aucun lecteur vidéo n’est installé.</p>
{{- end}}
<dl>
<dt>Année</dt><dd id="year">{{if .Film.Year}}{{.Film.Year}}{{else}}inconnue{{end}}</dd>
<dt>Fichier</dt><dd><code id="path">{{.Film.Path}}</code></dd>
<dt>Taille</dt><dd>{{.Size}}</dd>
<dt>Modifié le</dt><dd>{{.Modified}}</dd>
</dl>
{{- if .Details}}
<section id="fiche-en-ligne" data-mosaune-fiche-film data-titre="{{.Film.Title}}" data-annee="{{.Film.Year}}" aria-live="polite"></section>
{{- end}}
</body>
</html>
`))
