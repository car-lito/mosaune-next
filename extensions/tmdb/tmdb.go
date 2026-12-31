// Package tmdb is the TMDB extension: it enriches the detail page of a film
// with the details found on TMDB, with the owner's own key. Films works
// without it; removing it always deletes the key (Manifest.Secrets).
//
// This product uses the TMDB API but is not endorsed or certified by TMDB.
package tmdb

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mosaune/internal/extension"
)

const keyFile = "cle.json"

// tmdb-logo.svg is the approved TMDB logo "Alt short (blue)", unchanged, from
// https://www.themoviedb.org/about/logos-attribution, for the credits only.
//
//go:embed web/fiche.js web/tmdb-logo.svg
var embedded embed.FS

var webFiles, _ = fs.Sub(embedded, "web")

type tmdb struct {
	newClient func() *client
	// resolveEvery spaces the passes that match the films of the library
	// with TMDB in the background; 0 turns them off (tests).
	resolveEvery time.Duration
}

// New returns the TMDB extension.
func New() extension.Extension { return tmdb{newClient: newClient, resolveEvery: 3 * time.Minute} }

func (tmdb) Manifest() extension.Manifest {
	return extension.Manifest{
		ID:       "tmdb",
		Name:     "TMDB",
		Summary:  "Fiches de films complétées par TMDB (résumé, affiche, distribution, films suggérés), avec votre propre clé. Les films restent consultables sans elle.",
		Provides: []string{extension.FilmDetails},
		Secrets:  []extension.Secret{{File: keyFile, Name: "clé TMDB"}},
	}
}

// savedKey is the content of cle.json. Revision changes with every change of
// the key, so that a form or a lookup started before it is not applied after.
type savedKey struct {
	Format   int  `json:"format"`
	Revision int  `json:"revision"`
	Key      *Key `json:"key,omitempty"`
}

type running struct {
	env    extension.Env
	client *client
	mux    *http.ServeMux

	// mu protects the key and the files written for it: a lookup saves its
	// result only if the key it used is still the current one.
	mu      sync.RWMutex
	saved   savedKey
	keyCtx  context.Context // cancelled when the key changes (session.go)
	keyStop context.CancelFunc
	options savedOptions // also under mu (options.go)
	broken  bool         // reglages.json unreadable: kept as it is

	lists listStore   // lists of films in cinemas (lists.go)
	sagas sagaStore   // sagas of the library (collections.go)
	asks  pictureAsks // for the pictures of a saga (collection_pictures.go)

	// failed: the pass in progress could not have what it asked of TMDB.
	failed atomic.Bool
	wake   chan struct{}
	soon   chan struct{} // a saga shown is not known yet

	// fmu protects the state of the films of the library (films.json).
	fmu   sync.RWMutex
	films map[string]filmState
	dirty bool // changes not written yet

	searches searchCache

	// credits read so far, and the actors published in the index (people.go).
	credits creditStore
	pub     publisher
	// custom: what the user changed on people (custom.go).
	custom *peopleCustom
	// summarySaved: when the summary read at the start was written.
	summarySaved time.Time
	cacheMu      sync.Mutex // the check of saveNewer and its write

	// formBase is added to the revision of the key in the forms. Drawn at
	// each start, it makes those of an earlier start, and so of an earlier
	// installation whose revisions were the same, out of date.
	formBase int

	stop context.CancelFunc
	wg   sync.WaitGroup
}

func (t tmdb) Start(env extension.Env) (extension.Running, error) {
	r := &running{env: env, client: t.newClient(), mux: http.NewServeMux(), wake: make(chan struct{}, 1), soon: make(chan struct{}, 1)}
	saved, err := r.loadKey()
	if err != nil {
		return nil, err
	}
	r.saved = saved
	r.formBase = int(1<<40 + rand.Int64N(1<<52))
	r.newKeySession()
	r.loadOptions()
	r.loadLists()
	if r.films, err = r.loadFilms(); err != nil {
		return nil, err
	}
	r.summarySaved = r.loadSummary()
	// An unreadable file is kept as it is: shown without changes, never
	// written over.
	r.custom = openPeopleCustom(env.Data)
	if r.custom.problem != nil {
		env.Log.Printf("personnalisation des personnes : %v", r.custom.problem)
	}
	r.mux.HandleFunc("GET /{$}", r.settings)
	r.mux.HandleFunc("POST /cle", r.setKey)
	r.mux.HandleFunc("POST /cle/retirer", r.removeKey)
	r.mux.HandleFunc("POST /region", r.setRegion)
	r.mux.HandleFunc("POST /mots-cles", r.checkKeywords)
	// The answer to a form is shown at its address: reloading it goes back to
	// the settings.
	for _, form := range []string{"cle", "cle/retirer", "region", "mots-cles"} {
		up := "./" + strings.Repeat("../", strings.Count(form, "/"))
		r.mux.HandleFunc("GET /"+form, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", up)
			w.WriteHeader(http.StatusSeeOther)
		})
	}
	r.mux.HandleFunc("GET /films/fiche", r.filmDetails)
	r.mux.HandleFunc("GET /films/correspondances", r.candidates)
	r.mux.HandleFunc("POST /films/correspondance", r.rematch)
	r.mux.HandleFunc("POST /films/choix", r.chooseImage)
	r.mux.HandleFunc("GET /personnes/fiche", r.personDetails)
	r.mux.HandleFunc("POST /personnes/modifier", r.customizePerson)
	r.mux.HandleFunc("POST /personnes/portrait", r.choosePortrait)
	r.mux.HandleFunc("POST /personnes/retablir", r.restorePerson)
	r.mux.HandleFunc("GET /affiche/{size}/{file}", r.poster)
	r.mux.Handle("GET /fiche.js", extension.StaticFiles(webFiles))
	r.mux.Handle("GET /tmdb-logo.svg", extension.StaticFiles(webFiles))
	ctx, stop := context.WithCancel(context.Background())
	r.stop = stop
	if t.resolveEvery > 0 {
		r.wg.Add(1)
		go r.resolve(ctx, t.resolveEvery)
	}
	return r, nil
}

func (r *running) ServeHTTP(w http.ResponseWriter, req *http.Request) { r.mux.ServeHTTP(w, req) }

func (r *running) Sections() []extension.Section {
	return []extension.Section{{Title: "TMDB", Path: "", Icon: "reglages", Kind: extension.SectionSettings}}
}

// Close stops the background matching and waits for it; the calls made
// for requests are cancelled and awaited by the kernel before Close.
func (r *running) Close() error {
	r.stop()
	r.mu.Lock()
	r.keyStop()
	r.mu.Unlock()
	r.wg.Wait()
	r.fmu.Lock()
	r.flush()
	r.fmu.Unlock()
	return nil
}

func (r *running) loadKey() (savedKey, error) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, keyFile))
	if errors.Is(err, os.ErrNotExist) {
		return savedKey{Format: 1}, nil
	}
	if err != nil {
		return savedKey{}, err
	}
	var s savedKey
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 {
		return savedKey{}, errors.New("cle.json illisible")
	}
	return s, nil
}

// current returns the key and its revision.
func (r *running) current() (*Key, int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.saved.Key, r.saved.Revision
}

// writeKey replaces the key if the revision is still the one the form was
// shown with. The caller holds no lock.
func (r *running) writeKey(revision int, key *Key) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saved.Revision != revision {
		return errChanged
	}
	next := savedKey{Format: 1, Revision: revision + 1, Key: key}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := writeFile(r.env.Data, keyFile, raw); err != nil {
		return err
	}
	// The details saved with another key stay valid: they do not depend on
	// it. The calls still running with the old key are cancelled, and their
	// results are not written (revision, checked by keyHeld).
	r.saved = next
	r.newKeySession()
	r.searches.clear()
	r.dropLists()
	r.sagas.retry()
	r.poke()
	return nil
}

var errChanged = errors.New("La clé a changé depuis l’affichage de cette page. Rechargez-la et recommencez.")

// writeFile replaces a file of the data folder in one step, readable by
// this process only.
func writeFile(dir, name string, raw []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = tmp.Chmod(0o600); err == nil {
		if _, err = tmp.Write(raw); err == nil {
			err = tmp.Sync()
		}
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// ——— Réglages ———

type settingsPage struct {
	Shell    extension.Shell
	HasKey   bool
	Kind     string
	Revision int
	Message  string
	Problem  string
	Regions  []regionOption
	// RegionRevision is the one of the region, apart from the key.
	RegionRevision int
	Prefix         string // forms and links are absolute: an error page is shown at the address of the form
}

func (r *running) settings(w http.ResponseWriter, req *http.Request) {
	r.render(w, req, http.StatusOK, messages[req.URL.Query().Get("etat")], "")
}

// Fixed messages after a change: nothing typed by the user is echoed.
var messages = map[string]string{
	"enregistree":     "Clé vérifiée par TMDB et enregistrée.",
	"retiree":         "Clé retirée. Les fiches déjà enregistrées restent affichées.",
	"region":          "Pays enregistré. Les sorties au cinéma arrivent dans quelques instants.",
	"mots-cles":       "TMDB envoie bien les mots-clés avec les fiches : les films de Noël sont reconnus.",
	"region-sans-cle": "Pays enregistré. Les sorties au cinéma demandent aussi une clé TMDB.",
}

func (r *running) render(w http.ResponseWriter, req *http.Request, code int, message, problem string) {
	key, revision := r.current()
	revision += r.formBase
	page := settingsPage{Shell: extension.NewShell(req, r.env.Services, "TMDB"), HasKey: key != nil, Revision: revision, Message: message, Problem: problem}
	_, page.RegionRevision = r.region()
	page.Regions = r.regionOptions()
	page.Prefix, _ = r.env.Services.Provider(extension.FilmDetails)
	if key != nil {
		page.Kind = map[string]string{"v3": "clé API", "v4": "jeton d’accès en lecture"}[key.Kind]
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = settingsTemplate.Execute(w, page)
}

// form reads a small form and refuses any field it does not expect.
func form(w http.ResponseWriter, req *http.Request, fields ...string) (map[string]string, bool) {
	req.Body = http.MaxBytesReader(w, req.Body, 16<<10)
	if req.ParseForm() != nil {
		return nil, false
	}
	allowed := map[string]bool{}
	for _, f := range fields {
		allowed[f] = true
	}
	out := map[string]string{}
	for name, values := range req.PostForm {
		if !allowed[name] || len(values) != 1 {
			return nil, false
		}
		out[name] = values[0]
	}
	for _, f := range fields {
		if _, ok := out[f]; !ok {
			return nil, false
		}
	}
	if len(req.URL.RawQuery) > 0 {
		return nil, false
	}
	return out, true
}

func (r *running) setKey(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "revision", "cle")
	if !ok {
		r.render(w, req, http.StatusBadRequest, "", "Formulaire incomplet ou inattendu.")
		return
	}
	revision, err := strconv.Atoi(values["revision"])
	if err != nil {
		r.render(w, req, http.StatusBadRequest, "", "Formulaire incomplet ou inattendu.")
		return
	}
	key, err := ParseKey(values["cle"])
	if err != nil {
		r.render(w, req, http.StatusBadRequest, "", err.Error())
		return
	}
	// Checked before the call, then again when writing.
	revision -= r.formBase
	if _, current := r.current(); current != revision {
		r.render(w, req, http.StatusConflict, "", errChanged.Error())
		return
	}
	if err := r.client.check(req.Context(), key); err != nil {
		if req.Context().Err() != nil {
			return
		}
		msg := err.Error()
		if !errors.Is(err, errRefused) {
			msg = "Vérification impossible, clé non enregistrée : " + msg
		}
		r.render(w, req, http.StatusBadGateway, "", msg)
		return
	}
	if err := r.writeKey(revision, &key); err != nil {
		r.fail(w, req, err)
		return
	}
	w.Header().Set("Location", "./?etat=enregistree")
	w.WriteHeader(http.StatusSeeOther)
}

func (r *running) removeKey(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "revision")
	if !ok {
		r.render(w, req, http.StatusBadRequest, "", "Formulaire incomplet ou inattendu.")
		return
	}
	revision, err := strconv.Atoi(values["revision"])
	if err != nil {
		r.render(w, req, http.StatusBadRequest, "", "Formulaire incomplet ou inattendu.")
		return
	}
	if key, _ := r.current(); key == nil {
		r.render(w, req, http.StatusConflict, "", "Aucune clé n’est enregistrée.")
		return
	}
	if err := r.writeKey(revision-r.formBase, nil); err != nil {
		r.fail(w, req, err)
		return
	}
	w.Header().Set("Location", "../?etat=retiree")
	w.WriteHeader(http.StatusSeeOther)
}

func (r *running) fail(w http.ResponseWriter, req *http.Request, err error) {
	if errors.Is(err, errChanged) {
		r.render(w, req, http.StatusConflict, "", err.Error())
		return
	}
	r.env.Log.Printf("clé : %v", err)
	r.render(w, req, http.StatusInternalServerError, "", "La clé n’a pas pu être enregistrée dans le volume.")
}

const attribution = `<p class="mosaune-discret"><small>Données et images : <a href="https://www.themoviedb.org/" target="_blank" rel="noopener noreferrer">TMDB</a>. This product uses the TMDB API but is not endorsed or certified by TMDB. Ce produit utilise l’API de TMDB sans être approuvé ni certifié par TMDB.</small></p>`

var settingsTemplate = extension.Page("settings", template.FuncMap{
	"attribution": func() template.HTML { return attribution },
}, `
{{- template "debut" .Shell}}
<header class="mosaune-entete"><h1>TMDB</h1></header>
{{- with .Message}}
<p id="message" class="mosaune-alerte mosaune-bloc" role="status" data-mosaune-notification="info" data-mosaune-retirer="etat">{{.}}</p>
{{- end}}
{{- with .Problem}}
<p id="probleme" class="mosaune-alerte mosaune-bloc" role="alert" data-mosaune-notification="erreur"><strong>Problème :</strong> {{.}}</p>
{{- end}}
<div class="mosaune-colonnes">
<section class="mosaune-panneau">
<p id="etat-cle">Clé enregistrée : {{if .HasKey}}<strong>oui</strong> ({{.Kind}}){{else}}<strong>non</strong>{{end}}.</p>
<form method="post" action="{{.Prefix}}cle">
<input type="hidden" name="revision" value="{{.Revision}}">
<p><label for="cle">{{if .HasKey}}Remplacer la clé{{else}}Clé TMDB{{end}}</label><br>
<input type="password" id="cle" name="cle" autocomplete="off" spellcheck="false" required size="40"></p>
<p><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Vérifier et enregistrer</button></p>
</form>
{{- if .HasKey}}
<form method="post" action="{{.Prefix}}cle/retirer">
<input type="hidden" name="revision" value="{{.Revision}}">
<p><button type="submit" class="mosaune-bouton">Retirer la clé</button></p>
</form>
<form method="post" action="{{.Prefix}}mots-cles">
<input type="hidden" name="revision" value="{{.Revision}}">
<p><button type="submit" class="mosaune-bouton">Vérifier les mots-clés</button><br>
<small class="mosaune-discret">Demande une fiche connue à TMDB avec la clé enregistrée. Rien n’est modifié.</small></p>
</form>
{{- end}}
<form method="post" action="{{.Prefix}}region">
<input type="hidden" name="revision" value="{{.RegionRevision}}">
<p><label for="region">Pays des sorties au cinéma</label><br>
<select id="region" name="region" data-mosaune-deroulant>
{{- range .Regions}}<option value="{{.Code}}"{{if .Selected}} selected{{end}}>{{.Name}}</option>{{end -}}
</select><br>
<small class="mosaune-discret">« Automatique » suit le fuseau horaire du serveur (variable TZ). Un pays choisi ici passe toujours avant.</small></p>
<p><button type="submit" class="mosaune-bouton">Enregistrer le pays</button></p>
</form>
</section>
<section>
<p>TMDB complète la fiche de chaque film : résumé, affiche, genres, réalisation, distribution. Il faut une clé personnelle, gratuite, créée dans les réglages d’un compte TMDB (« API »). Mosaune accepte la clé API ou le jeton d’accès en lecture.</p>
<p>Avec une clé, Mosaune cherche peu à peu, en arrière-plan, la fiche TMDB de chaque film de la bibliothèque : les films suggérés savent ainsi lesquels sont déjà là. Une fois par jour, il demande aussi les films au cinéma, les prochaines sorties du pays choisi et les films populaires, pour la page Découvrir. Chaque saga de la bibliothèque est demandée une fois par mois, sauf si elle est masquée ou si les collections automatiques sont désactivées dans Paramètres › Films.</p>
<p>La clé reste dans le volume de Mosaune et n’est jamais réaffichée. Retirer l’extension l’efface toujours, même si ses autres données sont conservées. Seuls api.themoviedb.org et image.tmdb.org sont appelés.</p>
<p>La clé gratuite de TMDB n’autorise qu’un usage non commercial, avec mention de TMDB comme source. Un usage commercial demande une licence auprès de TMDB.</p>
</section>
</div>
<section id="credits" class="mosaune-section" aria-labelledby="credits-titre">
<h2 id="credits-titre">Crédits</h2>
<p><a class="mosaune-credits-logo" href="https://www.themoviedb.org/" target="_blank" rel="noopener noreferrer"><img src="{{.Prefix}}tmdb-logo.svg" alt="The Movie Database (TMDB)" width="137" height="18"></a></p>
<p lang="en">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
<p>Ce produit utilise l’API de TMDB sans être approuvé ni certifié par TMDB. Données et images des fiches : The Movie Database (TMDB).</p>
</section>
{{- template "fin" .Shell}}`)
