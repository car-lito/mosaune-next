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
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

const (
	indexFile = "index.json"
	extID     = "films"
)

type films struct{ limits Limits }

// New returns the Films extension.
func New() extension.Extension { return films{limits: defaultLimits} }

func (films) Manifest() extension.Manifest {
	return extension.Manifest{
		ID:      extID,
		Name:    "Films",
		Summary: "Rubrique Films : classement, indexation des fichiers vidéo du dossier médias, fiches et lecture.",
		// The player is a separate extension, shared with Séries.
		Needs: []string{extension.VideoPlayer},
		// Pages of films not in the library, of people and of collections,
		// filled by the details source.
		Provides: []string{extension.FilmPages, extension.PersonPages, extension.CollectionPages},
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
	films   []Film // as indexed, sorted by folder title
	byID    map[string]int
	custom  savedCustom
	shown   []shown              // films with the user's changes, in the order of the list
	keys    []string             // sort keys of shown
	added   map[string]addedFilm // replaced, never changed in place; nil before the first scan
	scanned time.Time
	problem string

	day     dayLists       // lists of the source shown today (cinema.go)
	auto    autoChoices    // automatic collections off or hidden (hidden.go)
	display displayChoices // their absent films (collection_display.go)

	scan         sync.Mutex           // one scan at a time
	addedBroken  bool                 // ajouts.json unreadable: kept as it is
	addedUnsaved bool                 // ajouts.json is still to be written; held with scan
	seen         map[string]firstSeen // as before
	before       map[string]addedFilm // see savedAdded; nil: as added; held with scan

	manual   manualStore // collections of the user (manual.go)
	decoding sync.Mutex  // one picture at a time (pictures.go)
}

func (f films) Start(env extension.Env) (extension.Running, error) {
	r := &running{env: env, limits: f.limits, mux: http.NewServeMux()}
	custom, err := r.loadCustom()
	if err != nil {
		return nil, err
	}
	r.custom = custom
	added, _, err := r.readAdded()
	if err != nil {
		// The films stay available, without these dates.
		r.addedBroken = true
		env.Log.Printf("dates d’ajout : %v", err)
	}
	r.added, r.before, r.seen = added.Films, added.Before, added.Seen
	r.loadAuto()
	r.loadDisplay()
	r.sweepAutoPictures()
	r.loadManual()
	r.mux.HandleFunc("GET /{$}", r.discover)
	r.mux.HandleFunc("GET /bibliotheque", r.library)
	r.mux.HandleFunc("GET /fiche/{id}", r.detail)
	r.mux.HandleFunc("POST /fiche/{id}/modifier", r.customize)
	r.mux.HandleFunc("POST /fiche/{id}/retablir", r.restore)
	// A form refused is shown at its own address: reloading it goes back to
	// the film.
	back := func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Location", "../"+url.PathEscape(req.PathValue("id")))
		w.WriteHeader(http.StatusSeeOther)
	}
	r.mux.HandleFunc("GET /fiche/{id}/modifier", back)
	r.mux.HandleFunc("GET /fiche/{id}/retablir", back)
	r.mux.HandleFunc("GET /fiche/{id}/collections", back)
	r.mux.HandleFunc("GET /fichier/{id}", r.file)
	r.mux.HandleFunc("GET /externe/{ref}", r.external)
	r.mux.HandleFunc("GET /personne/{ref}", r.person)
	r.mux.HandleFunc("POST /reindex", r.reindex)
	r.mux.HandleFunc("GET /categories", r.categories)
	r.mux.HandleFunc("GET /collections", r.collections)
	r.mux.HandleFunc("GET /collections/{id}", r.manualPage)
	r.mux.HandleFunc("GET /collections/{id}/{action}", r.manualForm)
	r.mux.HandleFunc("POST /collections/{id}/{action}", r.manualAction)
	r.mux.HandleFunc("GET /collections/{id}/{action}/{name}", r.servePicture)
	r.mux.HandleFunc("POST /collections/creer", r.newManual)
	r.mux.HandleFunc("GET /collections/creer", func(w http.ResponseWriter, _ *http.Request) { seeOther(w, "../collections") })
	r.mux.HandleFunc("POST /fiche/{id}/collections", r.filmInManual)
	r.mux.HandleFunc("GET /collections/auto/{ref}", r.autoCollection)
	r.mux.HandleFunc("GET /collections/auto/{ref}/file", r.autoQueue)
	r.mux.HandleFunc("POST /collections/auto/{ref}/masquer", r.hideAuto)
	r.mux.HandleFunc("POST /collections/auto/{ref}/afficher", r.showAuto)
	r.mux.HandleFunc("POST /collections/auto/{ref}/absents", r.setAbsents)
	r.mux.HandleFunc("POST /collections/auto/{ref}/{action}", r.customAuto)
	r.mux.HandleFunc("GET /collections/auto/{ref}/image/{name}", r.serveAutoPicture)
	r.mux.HandleFunc("GET /collections/auto/{ref}/images/{kind}", r.autoPictures)
	r.mux.HandleFunc("GET /reglages", r.settings)
	r.mux.HandleFunc("POST /reglages/collections", r.switchAuto)
	r.mux.HandleFunc("POST /reglages/afficher", r.showHidden)
	up := func(w http.ResponseWriter, req *http.Request) {
		seeOther(w, "../"+url.PathEscape(req.PathValue("ref")))
	}
	r.mux.HandleFunc("GET /collections/auto/{ref}/masquer", up)
	r.mux.HandleFunc("GET /collections/auto/{ref}/afficher", up)
	for _, form := range []string{"absents", "textes", "textes-origine", "affiche", "fond"} {
		r.mux.HandleFunc("GET /collections/auto/{ref}/"+form, up)
	}
	toSettings := func(w http.ResponseWriter, _ *http.Request) { seeOther(w, "../reglages") }
	r.mux.HandleFunc("GET /reglages/collections", toSettings)
	r.mux.HandleFunc("GET /reglages/afficher", toSettings)
	r.index(context.Background())
	return r, nil
}

// index scans the media folder. When it cannot, the last saved index is
// shown with the reason, never an empty list presented as a result. When
// ctx is cancelled (the extension is being removed), it stops without
// writing anything and returns false.
func (r *running) index(ctx context.Context) bool {
	r.scan.Lock()
	defer r.scan.Unlock()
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
	// Before the index: it tells which films were there already.
	base := r.baseline()
	r.dateFilms(found, now)
	if err := r.save(savedIndex{Format: 1, Scanned: now, Films: found}); err != nil {
		r.env.Log.Printf("index : %v", err)
		if problem == "" {
			problem = "L’index n’a pas pu être enregistré dans le volume."
		}
	}
	r.settle(found, base, now, problem)
	return true
}

// settle puts a new index in place, then follows the films moved since the
// state base. The caller holds r.scan.
func (r *running) settle(found []Film, base map[string]addedFilm, now time.Time, problem string) {
	r.set(found, now, problem)
	// After the new index is in place: a film added meanwhile under its old
	// identifier is followed too. When the scan is not whole, a film missing
	// from it may still be where it was: the collections wait for one that is.
	var moved map[string]string
	if problem == "" {
		moved = movedFilms(base, found)
	}
	r.manual.writing.Lock()
	err := r.relink(moved)
	r.manual.writing.Unlock()
	if e := r.followDisplay(moved); e != nil && (err == nil || errors.Is(err, errManualLater)) {
		err = e // found again from the same state at the next scan
	}
	if err != nil {
		r.env.Log.Printf("collections : films déplacés à suivre plus tard : %v", err)
	}
	r.followed(problem == "" && (err == nil || errors.Is(err, errManualLater)), base, moved, found)
	r.saveAdded()
}

func (r *running) set(list []Film, scanned time.Time, problem string) {
	byID := make(map[string]int, len(list))
	for i, f := range list {
		byID[f.ID] = i
	}
	r.mu.Lock()
	r.films, r.byID, r.scanned, r.problem = list, byID, scanned, problem
	r.refresh()
	r.mu.Unlock()
}

// refresh rebuilds the list as shown and publishes it in the kernel's
// index. The caller holds the write lock, so that publications keep the
// order of the changes.
func (r *running) refresh() {
	out := make([]shown, len(r.films))
	items := make([]extension.Item, len(r.films))
	for i, f := range r.films {
		c, ok := r.custom.Films[f.ID]
		out[i] = apply(f, c, ok)
		items[i] = extension.Item{ID: f.ID, Kind: extension.KindFilm, Title: out[i].Title, Year: out[i].Year, YearChosen: out[i].Custom, Path: "fiche/" + f.ID}
		if out[i].SortTitle != out[i].Title {
			items[i].SortTitle = out[i].SortTitle
		}
		if out[i].Custom && out[i].Folder.Title != out[i].Title {
			items[i].Other = []string{out[i].Folder.Title}
		}
	}
	sortShown(out)
	keys := make([]string, len(out))
	for i := range out {
		keys[i] = SortKey(out[i].SortTitle)
	}
	r.shown, r.keys = out, keys
	if r.env.Catalog != nil {
		r.env.Catalog.Publish(items)
	}
}

// film returns a film as shown, with the revision of its changes.
func (r *running) film(id string) (shown, int, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	i, ok := r.byID[id]
	if !ok {
		return shown{}, 0, false
	}
	f := r.films[i]
	c, has := r.custom.Films[id]
	return apply(f, c, has), r.custom.revision(id), true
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
	return writeFile(r.env.Data, indexFile, raw)
}

// writeFile replaces a file of the data folder in one step.
func writeFile(dir, name string, raw []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+"-*.tmp")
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
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

func (r *running) Sections() []extension.Section {
	// The actors are published by the details source; their pages are here.
	return []extension.Section{{Title: "Films", Path: "", Icon: "films", Lists: extension.KindFilm,
		Also: []extension.Listed{{Kind: extension.KindActor, Title: "Acteurs"}}},
		{Title: "Films", Path: "reglages", Icon: "reglages", Kind: extension.SectionSettings}}
}

func (r *running) ServeHTTP(w http.ResponseWriter, req *http.Request) { r.mux.ServeHTTP(w, req) }

func (r *running) Close() error { return nil }

func (r *running) reindex(w http.ResponseWriter, req *http.Request) {
	if !r.index(req.Context()) {
		http.Error(w, "Réindexation interrompue.", http.StatusServiceUnavailable)
		return
	}
	// Relative to the page, whatever prefix the kernel mounts us under.
	w.Header().Set("Location", "bibliotheque")
	w.WriteHeader(http.StatusSeeOther)
}

// Fixed messages after a change: nothing typed by the user is echoed. The
// provider of details sends the browser back with enregistre, or with a
// problem (extension.FilmDetails).
var (
	detailMessages = map[string]string{
		"modifie":    "Modifications enregistrées.",
		"retabli":    "Informations du dossier rétablies.",
		"enregistre": "Choix enregistré.",

		"collection-creee":   "Collection créée avec ce film.",
		"collection-ajout":   "Film ajouté à la collection.",
		"collection-retrait": "Film retiré de la collection.",
	}
	detailProblems = map[string]string{
		"conflit": "Ce choix a changé depuis l’affichage de cette page. Rechargez-la et recommencez.",
		"echec":   "Le choix n’a pas pu être enregistré.",
	}
)

var (
	personMessages = map[string]string{
		"enregistre": "Modifications enregistrées.",
		"retabli":    "Informations d’origine rétablies.",
	}
	personProblems = map[string]string{
		"conflit":  "Cette personne a changé depuis l’affichage de cette page. Rechargez-la et recommencez.",
		"echec":    "La modification n’a pas pu être enregistrée.",
		"nom":      "Le nom affiché ne peut pas être vide : rien n’a été modifié.",
		"portrait": "Ce portrait n’est plus proposé : rien n’a été modifié.",
	}
)

func (r *running) detail(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	r.renderDetail(w, req, req.PathValue("id"), http.StatusOK, detailMessages[q.Get("etat")], detailProblems[q.Get("probleme")])
}

// detailProblem shows the page of a film again with the reason of a refusal.
func (r *running) detailProblem(w http.ResponseWriter, req *http.Request, id string, code int, err error) {
	r.renderDetail(w, req, id, code, "", err.Error())
}

func (r *running) renderDetail(w http.ResponseWriter, req *http.Request, id string, code int, message, problem string) {
	film, revision, ok := r.film(id)
	if !ok {
		http.NotFound(w, req)
		return
	}
	data := struct {
		Shell    extension.Shell
		Film     shown
		Revision int
		Message  string
		Problem  string
		Base     string // address of the film's page, for forms shown at another address
		Size     string
		Modified string
		Player   string // prefix of the video player, "" without one
		Details  string // prefix of the online details source, "" without one
		Type     string
		Ref      string       // the film in the kernel's index
		In, Out  []filmChoice // the user's collections with this film, and the others
		NewID    string       // of a collection to make
	}{NewID: newID(), Ref: extID + "/" + id, Film: film, Revision: revision, Message: message, Problem: problem, Size: formatSize(film.Size), Modified: r.formatTime(film.Modified), Type: mimeType(film.Path)}
	// The page is also shown at the address of its forms (…/modifier):
	// its links are written from the film's own address.
	if strings.HasSuffix(req.URL.Path, "/modifier") || strings.HasSuffix(req.URL.Path, "/retablir") || strings.HasSuffix(req.URL.Path, "/collections") {
		data.Base = "../"
	}
	data.In, data.Out = r.filmChoices(id)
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
	data.Shell.Waits = data.Details != ""
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = detailTemplate.Execute(w, data)
}

// externalRef is the form of a film identifier of the details source.
var externalRef = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// external shows a film that is not in the library, as the details source
// knows it (GET externe/{ref}): suggested films lead there. The source fills
// the page and says when the film is in the library after all.
func (r *running) external(w http.ResponseWriter, req *http.Request) {
	ref := req.PathValue("ref")
	if !externalRef.MatchString(ref) {
		http.NotFound(w, req)
		return
	}
	data := struct {
		Shell   extension.Shell
		Ref     string
		Tint    int
		Details string
	}{Ref: ref, Tint: teinte(ref)}
	var scripts []string
	if r.env.Services != nil {
		if p, ok := r.env.Services.Provider(extension.FilmDetails); ok {
			data.Details = p
			scripts = append(scripts, p+"fiche.js")
		}
	}
	data.Shell = extension.NewShell(req, r.env.Services, "Film", scripts...)
	data.Shell.Waits = data.Details != ""
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if data.Details == "" {
		w.WriteHeader(http.StatusNotFound)
	}
	_ = externalTemplate.Execute(w, data)
}

// person shows a person known to the details source (GET personne/{ref}),
// whatever leads there: the cast of a film, or the search. The source fills
// the page: the films of the library first, from what it already knows,
// then what it finds online.
func (r *running) person(w http.ResponseWriter, req *http.Request) {
	ref := req.PathValue("ref")
	if !externalRef.MatchString(ref) {
		http.NotFound(w, req)
		return
	}
	// Fixed messages after the edit window of the source: nothing typed is
	// echoed.
	q := req.URL.Query()
	data := struct {
		Shell            extension.Shell
		Ref              string
		Tint             int
		Details          string
		Message, Problem string
	}{Ref: ref, Tint: teinte("personne/" + ref), Message: personMessages[q.Get("etat")], Problem: personProblems[q.Get("probleme")]}
	var scripts []string
	if r.env.Services != nil {
		if p, ok := r.env.Services.Provider(extension.FilmDetails); ok {
			data.Details = p
			scripts = append(scripts, p+"fiche.js")
		}
	}
	data.Shell = extension.NewShell(req, r.env.Services, "Personne", scripts...)
	data.Shell.Waits = data.Details != ""
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if data.Details == "" {
		w.WriteHeader(http.StatusNotFound)
	}
	_ = personTemplate.Execute(w, data)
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

func (r *running) formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return r.env.Zone.Format(t)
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

// The poster and the round button both start the film. Addresses start
// from .Base, the folder of the film pages, because the page is also shown
// at the address of its forms after a refusal.
var detailTemplate = extension.Page("detail", funcs, `
{{- define "source"}}data-src="{{.Base}}../fichier/{{.Film.ID}}" data-titre="{{.Film.Title}}{{with .Film.Year}} ({{.}}){{end}}" data-type="{{.Type}}"{{end}}
{{- template "debut" .Shell}}
<article class="mosaune-fiche">
<div class="mosaune-fiche-fond" data-mosaune-fiche-fond aria-hidden="true"></div>
<p class="mosaune-fil"><a href="{{.Base}}../" data-icone="retour" data-mosaune-retour>Films</a></p>
{{- with .Message}}
<p id="message" class="mosaune-alerte mosaune-fiche-avis" role="status" data-mosaune-notification="info" data-mosaune-retirer="etat">{{.}}</p>
{{- end}}
{{- with .Problem}}
<p id="probleme" class="mosaune-alerte mosaune-fiche-avis" role="alert" data-mosaune-notification="erreur" data-mosaune-retirer="probleme"><strong>Problème :</strong> {{.}}</p>
{{- end}}
<div class="mosaune-fiche-cote">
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
{{- /* Sous l'affiche, hors de la colonne du texte : un titre ou un
       sous-titre de la source, même long, ne déplace pas les commandes. */}}
<div class="mosaune-actions">
{{- if .Player}}
<button type="button" id="lire" class="mosaune-rond-lecture" data-icone="lecture" data-mosaune-lire {{template "source" .}} aria-label="Lire" title="Lire"></button>
{{- else}}
<p class="mosaune-discret">Aucun lecteur vidéo n’est installé.</p>
{{- end}}
<button type="button" class="mosaune-rond-action" data-icone="modifier" popovertarget="modifier" aria-label="Modifier les informations" title="Modifier"></button>
<button type="button" class="mosaune-rond-action" data-icone="ajouter" popovertarget="mes-collections" aria-label="Ajouter à une collection" title="Ajouter à une collection"></button>
</div>
</div>
<div class="mosaune-fiche-corps">
<h1 id="title" data-mosaune-fiche-titre{{if .Film.Custom}} data-mosaune-personnalise{{end}}>{{.Film.Title}}</h1>
<p class="mosaune-fiche-sous-titre" data-mosaune-fiche-sous-titre></p>
<ul class="mosaune-fiche-meta" data-mosaune-fiche-meta>
{{- if .Film.Custom}}<li data-mosaune-fait="annee" data-mosaune-personnalise{{if not .Film.Year}} hidden{{end}}>{{with .Film.Year}}{{.}}{{end}}</li>
{{- else if .Film.Year}}<li data-mosaune-fait="annee">{{.Film.Year}}</li>{{end}}
</ul>
{{- if .Details}}
<div id="fiche-en-ligne" data-mosaune-preparer data-mosaune-fiche-film data-element="{{.Ref}}" data-externe="{{.Base}}../externe/" aria-live="polite"></div>
{{- end}}
{{- with .In}}
<p id="dans-collections" class="mosaune-source">{{if eq (len .) 1}}Dans votre collection{{else}}Dans vos collections{{end}} : {{range $i, $c := .}}{{if $i}}, {{end}}<a href="{{$.Base}}../collections/{{.ID}}">{{.Title}}</a>{{end}}</p>
{{- end}}
</div>
</article>
<div class="mosaune-fiche-suite" data-mosaune-fiche-suite></div>
<div id="mes-collections" class="mosaune-fenetre" popover aria-labelledby="mes-collections-titre">
<div class="mosaune-fenetre-tete">
<h2 id="mes-collections-titre">Vos collections</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="mes-collections" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
{{- if or .In .Out}}
<form method="post" action="{{.Base}}{{.Film.ID}}/collections">
<ul id="choix-collections" class="mosaune-liste mosaune-liste-courte">
{{- range .In}}
<li><span><strong>{{.Title}}</strong> <small class="mosaune-discret">{{.Count}}</small></span><button type="submit" name="choix" value="retirer:{{.ID}}:{{.Revision}}">Retirer<span class="mosaune-invisible"> de {{.Title}}</span></button></li>
{{- end}}
{{- range .Out}}
<li><span><strong>{{.Title}}</strong> <small class="mosaune-discret">{{.Count}}</small></span><button type="submit" name="choix" value="ajouter:{{.ID}}:{{.Revision}}">Ajouter<span class="mosaune-invisible"> à {{.Title}}</span></button></li>
{{- end}}
</ul>
</form>
{{- end}}
<form method="post" action="{{.Base}}../collections/creer" class="mosaune-formulaire">
<input type="hidden" name="id" value="{{.NewID}}">
<input type="hidden" name="film" value="{{.Film.ID}}">
<p><label for="nouvelle-titre">Nouvelle collection avec ce film</label>
<input type="text" id="nouvelle-titre" name="titre" required maxlength="200" autocomplete="off" placeholder="Titre"></p>
<p class="mosaune-fenetre-pied"><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Créer</button></p>
</form>
</div>
<div id="modifier" class="mosaune-fenetre mosaune-fenetre-large" popover aria-labelledby="modifier-titre">
<div class="mosaune-fenetre-tete">
<h2 id="modifier-titre" data-icone="modifier">Modifier {{.Film.Title}}</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="modifier" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
<div class="mosaune-onglets">
<section class="mosaune-onglet" id="onglet-general" data-nom-onglet="Général">
<h3 class="mosaune-onglet-titre">Général</h3>
<form method="post" action="{{.Base}}{{.Film.ID}}/modifier" class="mosaune-formulaire">
<input type="hidden" name="revision" value="{{.Revision}}">
<p><label for="modifier-titre-champ">Titre</label>
<input type="text" id="modifier-titre-champ" name="titre" value="{{.Film.Title}}" required maxlength="200" autocomplete="off"></p>
<p><label for="modifier-tri">Titre pour le tri</label>
<input type="text" id="modifier-tri" name="tri" value="{{if ne .Film.SortTitle .Film.Title}}{{.Film.SortTitle}}{{end}}" maxlength="200" autocomplete="off" placeholder="Comme le titre" aria-describedby="modifier-tri-aide">
<small id="modifier-tri-aide" class="mosaune-discret">Vide : le film est classé à son titre.</small></p>
<p><label for="modifier-annee">Année</label>
<input type="text" id="modifier-annee" name="annee" value="{{with .Film.Year}}{{.}}{{end}}" inputmode="numeric" pattern="[0-9]{4}" maxlength="4" size="6" autocomplete="off" aria-describedby="modifier-annee-aide">
<small id="modifier-annee-aide" class="mosaune-discret">Vide : année inconnue.</small></p>
<p class="mosaune-discret">Lu dans le dossier : {{.Film.Folder.Title}}{{with .Film.Folder.Year}} ({{.}}){{end}}.{{if .Details}} Tant qu’aucune correspondance n’est choisie, la fiche en ligne est cherchée avec le titre et l’année ci-dessus.{{end}}</p>
<p class="mosaune-fenetre-pied"><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Enregistrer</button></p>
</form>
{{- if .Film.Custom}}
<form method="post" action="{{.Base}}{{.Film.ID}}/retablir">
<input type="hidden" name="revision" value="{{.Revision}}">
<p><button type="submit" class="mosaune-bouton">Revenir aux informations du dossier</button></p>
</form>
{{- end}}
</section>
<div class="mosaune-onglets-place" data-mosaune-fiche-onglets></div>
<section class="mosaune-onglet" id="onglet-info" data-nom-onglet="Info">
<h3 class="mosaune-onglet-titre">Info</h3>
<dl class="mosaune-infos">
{{- if .Film.Custom}}
<dt>Dossier</dt><dd>{{.Film.Folder.Title}}{{with .Film.Folder.Year}} ({{.}}){{end}}</dd>
{{- end}}
<dt>Année</dt><dd id="year">{{if .Film.Year}}{{.Film.Year}}{{else}}inconnue{{end}}</dd>
<dt>Fichier</dt><dd><code id="path">{{.Film.Path}}</code></dd>
<dt>Type</dt><dd>{{.Type}}</dd>
<dt>Taille</dt><dd>{{.Size}}</dd>
<dt>Modifié le</dt><dd>{{.Modified}}</dd>
</dl>
<p class="mosaune-discret">Le fichier n’est jamais modifié : les changements sont gardés par Mosaune.</p>
</section>
</div>
</div>{{- template "fin" .Shell}}`)

// A film not in the library: the same page without file, player or edit
// window. Its links are relative to externe/.
var externalTemplate = extension.Page("external", funcs, `
{{- template "debut" .Shell}}
<article class="mosaune-fiche">
<div class="mosaune-fiche-fond" data-mosaune-fiche-fond aria-hidden="true"></div>
<p class="mosaune-fil"><a href="../" data-icone="retour" data-mosaune-retour>Films</a></p>
<div class="mosaune-fiche-affiche">
<span class="mosaune-jaquette" data-teinte="{{.Tint}}" data-mosaune-fiche-affiche></span>
</div>
<div class="mosaune-fiche-corps">
<h1 id="title" data-mosaune-fiche-titre>Film</h1>
<p class="mosaune-fiche-sous-titre" data-mosaune-fiche-sous-titre></p>
<ul class="mosaune-fiche-meta" data-mosaune-fiche-meta></ul>
{{- if .Details}}
<div id="fiche-en-ligne" data-mosaune-preparer data-mosaune-fiche-film data-reference="{{.Ref}}" data-externe="./" aria-live="polite"></div>
{{- else}}
<p class="mosaune-panneau">Aucune source de fiches n’est installée : ce film ne peut pas être affiché.</p>
{{- end}}
</div>
</article>
<div class="mosaune-fiche-suite" data-mosaune-fiche-suite></div>
{{- template "fin" .Shell}}`)

// A person: portrait, name, then the films of the library with the role
// played, all given by the details source. Links are relative to personne/.
var personTemplate = extension.Page("person", funcs, `
{{- template "debut" .Shell}}
<article class="mosaune-fiche mosaune-fiche-personne">
<p class="mosaune-fil"><a href="../" data-icone="retour" data-mosaune-retour>Films</a></p>
{{- with .Message}}
<p id="message" class="mosaune-alerte mosaune-fiche-avis" role="status" data-mosaune-notification="info" data-mosaune-retirer="etat">{{.}}</p>
{{- end}}
{{- with .Problem}}
<p id="probleme" class="mosaune-alerte mosaune-fiche-avis" role="alert" data-mosaune-notification="erreur" data-mosaune-retirer="probleme"><strong>Problème :</strong> {{.}}</p>
{{- end}}
<div class="mosaune-fiche-affiche">
<span class="mosaune-jaquette" data-teinte="{{.Tint}}" data-mosaune-fiche-affiche></span>
{{- if .Details}}
<button type="button" class="mosaune-rond-action mosaune-affiche-modifier" data-icone="modifier" popovertarget="modifier" aria-label="Modifier la personne" title="Modifier" data-mosaune-fiche-modifier hidden></button>
{{- end}}
</div>
<div class="mosaune-fiche-corps">
<h1 id="title" data-mosaune-fiche-titre>Personne</h1>
<p class="mosaune-fiche-sous-titre" data-mosaune-fiche-sous-titre></p>
<ul class="mosaune-fiche-meta" data-mosaune-fiche-meta></ul>
{{- if .Details}}
<div id="fiche-en-ligne" data-mosaune-preparer data-mosaune-fiche-personne data-reference="{{.Ref}}" aria-live="polite"></div>
{{- else}}
<p class="mosaune-panneau">Aucune source de fiches n’est installée : cette personne ne peut pas être affichée.</p>
{{- end}}
</div>
</article>
<div class="mosaune-fiche-suite" data-mosaune-fiche-suite></div>
{{- if .Details}}
<div id="modifier" class="mosaune-fenetre mosaune-fenetre-large" popover aria-labelledby="modifier-titre">
<div class="mosaune-fenetre-tete">
<h2 id="modifier-titre" data-icone="modifier">Modifier la personne</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="modifier" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
<div class="mosaune-onglets">
<div class="mosaune-onglets-place" data-mosaune-fiche-onglets></div>
</div>
</div>
{{- end}}
{{- template "fin" .Shell}}`)
