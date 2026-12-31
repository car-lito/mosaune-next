package tmdb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// Synthetic credentials, valid only for the fake TMDB below.
const (
	goodToken = "eyJhbGciOiJIUzI1NiJ9.ZmF1c3NlLWNsZS1kZS10ZXN0.c2lnbmF0dXJlLWZhdXNzZQ"
	badToken  = "eyJhbGciOiJIUzI1NiJ9.bWF1dmFpc2UtY2xlLWRlLXRlc3Q.c2lnbmF0dXJlLWZhdXNzZQ"
	goodV3    = "0123456789abcdef0123456789abcdef"
)

var jpeg = []byte("\xff\xd8\xff\xe0fausse-affiche")

// fakeTMDB answers like TMDB for a few synthetic films.
type fakeTMDB struct {
	*httptest.Server
	searches atomic.Int32
	movies   atomic.Int32
	// Calls made with each credential (key checks aside).
	byV3, byToken atomic.Int32
	images        atomic.Int32
	collections   atomic.Int32
	pictures      atomic.Int32 // lists of the pictures of a saga
	// sagas are the answers to /3/collection/<id>; "" for a failure.
	sagas map[string]string
	// hold, when set, blocks the next call until it is closed.
	mu   sync.Mutex
	hold chan struct{}
	seen chan struct{}
}

func newFake(t *testing.T) *fakeTMDB {
	f := &fakeTMDB{}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

const film42 = `{"id":42,"title":"Film d'essai","original_title":"Test Film","release_date":"2026-03-04","runtime":112,
"overview":"Un résumé <script>alert(1)</script>","poster_path":"/affiche.jpg","backdrop_path":"/fond.jpg","vote_average":7.44,"vote_count":120,
"genres":[{"name":"Drame"},{"name":"Comédie"},{"name":"Policier"},{"name":"Histoire"}],
"production_countries":[{"name":"France"}],"production_companies":[{"name":"Studio fictif"}],"belongs_to_collection":{"id":12,"name":"Saga d'essai"},
"credits":{"cast":[{"name":"Actrice Un","character":"Rôle","profile_path":"/portrait.jpg"},{"name":"Acteur Deux","character":"","profile_path":"/../cle.json"}],
"crew":[{"name":"Réalisatrice","job":"Director"},{"name":"Monteur","job":"Editor"},{"name":"Scénariste","job":"Screenplay"},{"name":"Productrice","job":"Producer"}]},
"recommendations":{"results":[{"id":44,"title":"Sans affiche","original_title":"Sans affiche","poster_path":"/../cle.json"},
{"id":42,"title":"Film d'essai"},{"id":43,"title":"Suite d'essai","original_title":"Test Sequel","release_date":"2028-01-01","poster_path":"/suite.jpg"},
{"id":46,"title":"Homonyme","release_date":"2001-01-01"}]},
"similar":{"results":[{"id":45,"title":"Similaire"}]},
"images":{"posters":[{"file_path":"/affiche.jpg","iso_639_1":"fr"},{"file_path":"/affiche-2.jpg","iso_639_1":"en"},{"file_path":"/x.svg"}],
"backdrops":[{"file_path":"/fond.jpg"},{"file_path":"/fond-2.jpg"}],"logos":[{"file_path":"/logo.png","iso_639_1":"fr"},{"file_path":"/logo.svg"}]}}`

const film43 = `{"id":43,"title":"Suite d'essai","original_title":"Test Sequel","release_date":"2028-01-01","poster_path":"/suite.jpg"}`

func (f *fakeTMDB) serve(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/t/p/") {
		f.images.Add(1)
		switch r.URL.Path {
		case "/t/p/w342/affiche.jpg":
			_, _ = w.Write(jpeg)
		case "/t/p/w342/pas-une-image.jpg":
			_, _ = w.Write([]byte("<html>"))
		default:
			http.NotFound(w, r)
		}
		return
	}
	auth := r.Header.Get("Authorization") == "Bearer "+goodToken || r.URL.Query().Get("api_key") == goodV3
	if !auth {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false}`))
		return
	}
	q := r.URL.Query()
	if r.URL.Path != "/3/authentication" {
		if q.Get("api_key") == goodV3 {
			f.byV3.Add(1)
		} else {
			f.byToken.Add(1)
		}
		f.mu.Lock()
		hold, seen := f.hold, f.seen
		f.mu.Unlock()
		if hold != nil {
			close(seen)
			<-hold
		}
	}
	if q.Get("language") != "fr-FR" && r.URL.Path != "/3/authentication" {
		http.Error(w, "langue", 400)
		return
	}
	switch r.URL.Path {
	case "/3/authentication":
		_, _ = w.Write([]byte(`{"success":true}`))
	case "/3/search/movie":
		f.searches.Add(1)
		switch q.Get("query") {
		case "Film d'essai":
			_, _ = w.Write([]byte(`{"results":[{"id":7,"title":"Autre","release_date":"2025-05-01"},{"id":42,"title":"Film d'essai","release_date":"2026-03-04","poster_path":"/affiche.jpg"}]}`))
		case "Ma suite":
			_, _ = w.Write([]byte(`{"results":[{"id":43,"title":"Suite d'essai","release_date":"2028-01-01"}]}`))
		case "essai":
			_, _ = w.Write([]byte(`{"results":[{"id":42,"title":"Film d'essai","original_title":"Test Film","release_date":"2026-03-04","poster_path":"/affiche.jpg"},{"id":43,"title":"Suite d'essai","release_date":"2028-01-01","poster_path":"/../x.jpg"},{"id":0,"title":"Sans identifiant"}]}`))
		case "Panne":
			http.Error(w, "panne", http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte(`{"results":[]}`))
		}
	case "/3/movie/42", "/3/movie/43":
		f.movies.Add(1)
		if q.Get("append_to_response") != "credits,recommendations,similar,images,keywords" || q.Get("include_image_language") != "fr,en,null" {
			http.Error(w, "paramètres", 400)
			return
		}
		if r.URL.Path == "/3/movie/42" {
			_, _ = w.Write([]byte(film42))
		} else {
			_, _ = w.Write([]byte(film43))
		}
	default:
		if id, ok := strings.CutPrefix(r.URL.Path, "/3/collection/"); ok {
			if strings.HasSuffix(id, "/images") {
				f.pictures.Add(1)
				if q.Get("include_image_language") != "fr,en,null" {
					http.Error(w, "paramètres", 400)
					return
				}
			} else {
				f.collections.Add(1)
			}
			f.mu.Lock()
			body, known := f.sagas[id]
			f.mu.Unlock()
			switch {
			case !known:
				http.NotFound(w, r)
			case body == "":
				http.Error(w, "panne", http.StatusInternalServerError)
			default:
				_, _ = w.Write([]byte(body))
			}
			return
		}
		http.NotFound(w, r)
	}
}

// services stands for the kernel: the details provider and a small index.
type services struct {
	mu      sync.Mutex
	entries []extension.Entry
	hidden  map[string]bool // collections not wanted; "*" for all
}

func (*services) Provider(c string) (string, bool) {
	switch c {
	case extension.FilmDetails:
		return "/x/tmdb/", true
	case extension.FilmPages, extension.PersonPages, extension.CollectionPages:
		return "/x/films/", true
	}
	return "", false
}

func (*services) Navigation() []extension.NavEntry                         { return nil }
func (*services) Portraits(context.Context, []string) map[string]string    { return nil }
func (*services) Backdrop(context.Context, string) string                  { return "" }
func (*services) Image(context.Context, string) string                     { return "" }
func (*services) Facts(context.Context, string) map[string]extension.Facts { return nil }
func (*services) Lists(context.Context, string) []extension.List           { return nil }
func (*services) Suggest(context.Context, string, int) []extension.Result  { return nil }

func (*services) Collections(context.Context, string, []string) map[string]extension.Collection {
	return nil
}
func (*services) Collection(context.Context, string, string) (extension.Collection, bool) {
	return extension.Collection{}, false
}
func (*services) CollectionPictures(context.Context, string, string) (extension.CollectionPictures, error) {
	return extension.CollectionPictures{}, extension.ErrNoPictures
}
func (*services) CollectionPicture(string, string, string, bool) string { return "" }

// CollectionTitle: the user gave another title to the saga 77 only.
func (s *services) CollectionTitle(_, id string) string {
	if id == "tmdb:77" {
		return "Titre choisi"
	}
	return ""
}
func (s *services) CollectionWanted(kind, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return kind == extension.KindFilm && !s.hidden["*"] && !s.hidden[id]
}
func (s *services) hide(id string, hidden bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hidden == nil {
		s.hidden = map[string]bool{}
	}
	s.hidden[id] = hidden
}

// CommitEntry runs commit while the entry is at version, the index locked.
func (s *services) CommitEntry(ref, version string, commit func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		if e.Ref == ref && e.Version == version {
			return commit()
		}
	}
	return extension.ErrEntryChanged
}

// ver is the version of an entry now.
func (s *services) ver(ref string) string {
	e, _ := s.Entry(ref)
	return e.Version
}
func (*services) Sources() []extension.Source { return nil }

func (s *services) Library(kind string) []extension.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []extension.Entry
	for _, e := range s.entries {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func (s *services) Entry(ref string) (extension.Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		if e.Ref == ref {
			return e, true
		}
	}
	return extension.Entry{}, false
}

// add puts a film in the index, or replaces it.
func (s *services) add(id, title string, year int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := extension.Entry{Item: extension.Item{ID: id, Kind: extension.KindFilm, Title: title, Year: year, Path: "fiche/" + id}, Ref: "films/" + id, Href: "/x/films/fiche/" + id, Version: fmt.Sprintf("%s|%d", title, year)}
	for i := range s.entries {
		if s.entries[i].Ref == e.Ref {
			s.entries[i] = e
			return
		}
	}
	s.entries = append(s.entries, e)
}

func (s *services) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.entries {
		if s.entries[i].Ref == "films/"+id {
			s.entries = append(s.entries[:i], s.entries[i+1:]...)
			return
		}
	}
}

func library() *services {
	s := &services{}
	s.add("a", "Film d'essai", 2026)
	s.add("b", "Ma suite", 2028)
	return s
}

func start(t *testing.T, f *fakeTMDB, data string, svc ...*services) *running {
	t.Helper()
	ext := tmdb{newClient: func() *client {
		c := newClient()
		c.api, c.images = f.URL, f.URL
		return c
	}}
	s := &services{}
	if len(svc) > 0 {
		s = svc[0]
	}
	run, err := ext.Start(extension.Env{Data: data, Log: log.New(io.Discard, "", 0), Services: s})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	return run.(*running)
}

func do(t *testing.T, run *running, method, target string, form url.Values) (int, string, http.Header) {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(method, target, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	w := httptest.NewRecorder()
	run.ServeHTTP(w, r)
	return w.Code, w.Body.String(), w.Header()
}

var revision = regexp.MustCompile(`name="revision" value="(\d+)"`)

func currentRevision(t *testing.T, run *running) string {
	t.Helper()
	_, body, _ := do(t, run, "GET", "/", nil)
	m := revision.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no revision in", body)
	}
	return m[1]
}

func TestParseKey(t *testing.T) {
	for in, kind := range map[string]string{
		goodV3:                          "v3",
		"  " + goodV3 + "\n":            "v3",
		goodToken:                       "v4",
		"":                              "",
		"   ":                           "",
		"abc":                           "",
		goodV3 + "0":                    "",
		"eyJ espace.dans.le-jeton-xxxx": "",
		strings.Repeat("a", 39):         "",
	} {
		k, err := ParseKey(in)
		if k.Kind != kind || (kind == "") != (err != nil) {
			t.Errorf("%q: %+v %v", in, k, err)
		}
		if kind != "" && k.Value != strings.TrimSpace(in) {
			t.Errorf("%q changed to %q", in, k.Value)
		}
	}
}

// #18: the credits of the extension show the approved TMDB logo, served by
// Mosaune from the image, with the notice asked by TMDB; without a key and
// without any call outside.
func TestCredits(t *testing.T) {
	f := newFake(t)
	run := start(t, f, t.TempDir())
	_, body, _ := do(t, run, "GET", "/", nil)
	has(t, body,
		`<section id="credits" class="mosaune-section" aria-labelledby="credits-titre">`,
		`<a class="mosaune-credits-logo" href="https://www.themoviedb.org/" target="_blank" rel="noopener noreferrer"><img src="/x/tmdb/tmdb-logo.svg" alt="The Movie Database (TMDB)" width="137" height="18"></a>`,
		`<p lang="en">This product uses the TMDB API but is not endorsed or certified by TMDB.</p>`,
		`usage non commercial`,
	)
	code, logo, h := do(t, run, "GET", "/tmdb-logo.svg", nil)
	sum := sha256.Sum256([]byte(logo))
	// The file of TMDB, unchanged: its name there carries this sum.
	if code != 200 || h.Get("Content-Type") != "image/svg+xml" || hex.EncodeToString(sum[:]) != "8e7b30f73a4020692ccca9c88bafe5dcb6f8a62a4c6bc55cd9ba82bb2cd95f6c" {
		t.Fatal(code, h, hex.EncodeToString(sum[:]))
	}
	if strings.Contains(logo, "<script") || strings.Contains(logo, "http://www.w3.org/1999/xlink\" xlink:href") {
		t.Fatal("logo with script or link")
	}
	if n := f.searches.Load() + f.movies.Load() + f.byV3.Load() + f.byToken.Load() + f.images.Load(); n != 0 {
		t.Fatal("called TMDB:", n)
	}
}

// The key form: explicit fields only, an empty field removes nothing, a key
// refused by TMDB is not saved, the revision guards against stale pages, and
// the key is never shown again.
func TestKeyForm(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	run := start(t, f, data)

	code, body, _ := do(t, run, "GET", "/", nil)
	if code != 200 || !strings.Contains(body, "Clé enregistrée : <strong>non</strong>") || strings.Contains(body, "Retirer la clé") {
		t.Fatal(code, body)
	}
	if !strings.Contains(body, "not endorsed or certified by TMDB") {
		t.Fatal("attribution missing")
	}
	rev := currentRevision(t, run)

	cases := []struct {
		name string
		form url.Values
		code int
		want string
	}{
		{"vide", url.Values{"revision": {rev}, "cle": {"  "}}, 400, "un champ vide ne retire pas"},
		{"forme", url.Values{"revision": {rev}, "cle": {"pas une clé"}}, 400, "n’a pas la forme"},
		{"champ inconnu", url.Values{"revision": {rev}, "cle": {goodToken}, "autre": {"x"}}, 400, "inattendu"},
		{"champ manquant", url.Values{"cle": {goodToken}}, 400, "inattendu"},
		{"doublon", url.Values{"revision": {rev}, "cle": {goodToken, goodToken}}, 400, "inattendu"},
		{"refusée", url.Values{"revision": {rev}, "cle": {badToken}}, 502, "TMDB refuse cette clé"},
		{"révision", url.Values{"revision": {"99"}, "cle": {goodToken}}, 409, "a changé"},
	}
	for _, c := range cases {
		code, body, _ := do(t, run, "POST", "/cle", c.form)
		if code != c.code || !strings.Contains(body, c.want) || !strings.Contains(body, "<strong>non</strong>") {
			t.Fatalf("%s: %d\n%s", c.name, code, body)
		}
		if strings.Contains(body, goodToken) || strings.Contains(body, badToken) {
			t.Fatalf("%s: key shown in the page", c.name)
		}
	}
	if _, err := os.Stat(filepath.Join(data, keyFile)); !os.IsNotExist(err) {
		t.Fatal("a refused key was written", err)
	}
	// A query string is not a way to pass fields.
	if code, _, _ := do(t, run, "POST", "/cle?cle="+goodToken, url.Values{"revision": {rev}, "cle": {goodToken}}); code != 400 {
		t.Fatal("query accepted", code)
	}

	code, _, h := do(t, run, "POST", "/cle", url.Values{"revision": {rev}, "cle": {"  " + goodToken + " "}})
	if code != 303 || h.Get("Location") != "./?etat=enregistree" {
		t.Fatal(code, h)
	}
	code, body, _ = do(t, run, "GET", "/?etat=enregistree", nil)
	if !strings.Contains(body, "<strong>oui</strong> (jeton d’accès en lecture)") || !strings.Contains(body, "Clé vérifiée par TMDB et enregistrée.") || strings.Contains(body, goodToken) {
		t.Fatal(body)
	}
	raw, _ := os.ReadFile(filepath.Join(data, keyFile))
	var saved savedKey
	if json.Unmarshal(raw, &saved) != nil || saved.Key == nil || saved.Key.Value != goodToken || saved.Revision != 1 {
		t.Fatalf("saved %s", raw)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(filepath.Join(data, keyFile)); info.Mode().Perm() != 0o600 {
			t.Fatal("permissions", info.Mode())
		}
	}

	// The page shown before the change is stale for every form.
	code, body, _ = do(t, run, "POST", "/cle/retirer", url.Values{"revision": {rev}})
	if code != 409 {
		t.Fatal("stale removal", code)
	}
	// Shown at /x/tmdb/cle/retirer: its forms must not depend on that address.
	for _, want := range []string{`action="/x/tmdb/cle"`, `action="/x/tmdb/cle/retirer"`, `<a href="/" data-icone="accueil">Accueil</a>`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	// A restart reads the saved key.
	old := currentRevision(t, run)
	run = start(t, f, data)
	if rev = currentRevision(t, run); rev == old {
		t.Fatal("the forms of an earlier start still hold", rev)
	}
	code, _, h = do(t, run, "POST", "/cle/retirer", url.Values{"revision": {rev}})
	if code != 303 || h.Get("Location") != "../?etat=retiree" {
		t.Fatal(code, h)
	}
	_, body, _ = do(t, run, "GET", "/?etat=retiree", nil)
	if !strings.Contains(body, "<strong>non</strong>") || !strings.Contains(body, "Clé retirée") {
		t.Fatal(body)
	}
	if code, _, _ := do(t, run, "POST", "/cle/retirer", url.Values{"revision": {"2"}}); code != 409 {
		t.Fatal("removal without key", code)
	}
}

func setKey(t *testing.T, run *running, key string) {
	t.Helper()
	code, body, _ := do(t, run, "POST", "/cle", url.Values{"revision": {currentRevision(t, run)}, "cle": {key}})
	if code != 303 {
		t.Fatal(code, body)
	}
}

func fiche(t *testing.T, run *running, query string) (int, string) {
	t.Helper()
	code, body, h := do(t, run, "GET", "/films/fiche?"+query, nil)
	if !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Fatal(h)
	}
	return code, body
}

const externe = "&externe=%2Fx%2Ffilms%2Fexterne%2F"

// element asks the details of a film of the library, as its page does.
func element(t *testing.T, run *running, ref string) string {
	t.Helper()
	code, body := fiche(t, run, "element="+url.QueryEscape(ref)+externe)
	if code != 200 {
		t.Fatal(code, body)
	}
	return body
}

func has(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
}

func TestFilmDetails(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	lib := library()
	run := start(t, f, data, lib)

	// Without a key: a message and the way to the settings, no call. The
	// Correspondance tab is there, and says why it cannot search.
	has(t, element(t, run, "films/a"), "Aucune clé TMDB", `<a href="/x/tmdb/">Réglages TMDB</a>`, `data-nom-onglet="Correspondance"`, "Une clé TMDB est nécessaire pour chercher.")
	if f.searches.Load() != 0 {
		t.Fatal("TMDB called without a key")
	}

	setKey(t, run, goodV3)
	// "Ma suite" is matched first: TMDB knows it as "Suite d'essai".
	has(t, element(t, run, "films/b"), `<div data-mosaune-place="titre">Suite d&#39;essai</div>`)
	body := element(t, run, "films/a")
	has(t, body,
		`<div data-mosaune-place="titre">Film d&#39;essai</div>`,
		`<div data-mosaune-place="sous-titre">Réalisé par Réalisatrice · <span lang="">Test Film</span></div>`,
		`<ul data-mosaune-place="meta"><li data-mosaune-fait="annee">2026</li><li>1 h 52</li><li>Drame, Comédie, Policier</li><li><span class="mosaune-note" data-icone="note" title="Note des membres de TMDB : 7,4 sur 10 (120 votes)">7,4<span class="mosaune-note-source"><span class="mosaune-invisible">sur 10, note </span>TMDB</span></span></li>`,
		// In the library by its TMDB identifier, whatever its title: first,
		// with its page.
		`<li class="mosaune-suggestion" data-present><a class="mosaune-carte" href="/x/films/fiche/b"><span class="mosaune-jaquette" data-teinte="1"><img src="/x/tmdb/affiche/w342/suite.jpg" alt="" width="342" height="513" loading="lazy"></span><span class="mosaune-carte-titre">Suite d&#39;essai</span><span class="mosaune-carte-annee">2028</span><span class="mosaune-suggestion-etat" data-icone="present">Dans la bibliothèque</span></a></li>`,
		// Not in the library: the page of Mosaune for films not there. A bad
		// image name is left out.
		`<li class="mosaune-suggestion" data-absent><a class="mosaune-carte" href="/x/films/externe/44"><span class="mosaune-jaquette" data-teinte="2"><span aria-hidden="true">Sans affiche</span></span><span class="mosaune-carte-titre">Sans affiche</span><span class="mosaune-suggestion-etat">Pas dans la bibliothèque</span></a></li>`,
		`<p id="tmdb-resume" class="mosaune-resume">Un résumé &lt;script&gt;alert(1)&lt;/script&gt;</p>`,
		`<div data-mosaune-place="affiche"><img src="/x/tmdb/affiche/w342/affiche.jpg" alt="Affiche de Film d&#39;essai" width="342" height="513"></div>`,
		`<div data-mosaune-place="fond"><img src="/x/tmdb/affiche/w780/fond.jpg" alt=""></div>`,
		`<span class="mosaune-portrait"><img src="/x/tmdb/affiche/w185/portrait.jpg" alt="" width="185" height="278" loading="lazy"></span><span class="mosaune-personne-nom">Actrice Un</span><span class="mosaune-personne-role">Rôle</span>`,
		`<span class="mosaune-portrait"><span aria-hidden="true">AD</span></span><span class="mosaune-personne-nom">Acteur Deux</span></li>`,
		`<a href="https://www.themoviedb.org/movie/42" target="_blank" rel="noopener noreferrer" data-icone="lien">`,
		`not endorsed or certified by TMDB`,
		// The tabs of the edit window.
		`<div data-mosaune-place="onglets">`,
		`<dt>Genres</dt><dd><ul><li>Drame</li><li>Comédie</li><li>Policier</li><li>Histoire</li></ul></dd>`,
		`<dt>Scénario</dt><dd><ul><li>Scénariste</li></ul></dd>`,
		`<dt>Production</dt><dd><ul><li>Productrice</li></ul></dd>`,
		`<dt>Pays</dt><dd><ul><li>France</li></ul></dd>`,
		`<dt>Collection</dt><dd><ul><li>Saga d&#39;essai</li></ul></dd>`,
		`<input type="radio" name="image" value="defaut" checked><span>Celle de TMDB</span>`,
		`<input type="radio" name="image" value="/affiche-2.jpg"><img src="/x/tmdb/affiche/w185/affiche-2.jpg" alt="Affiche 2 (en)" loading="lazy">`,
		`<input type="radio" name="image" value="/fond-2.jpg"><img src="/x/tmdb/affiche/w300/fond-2.jpg"`,
		`<input type="radio" name="image" value="/logo.png"><img src="/x/tmdb/affiche/w300/logo.png" alt="Logo 1 (fr)" loading="lazy">`,
		`trouvée avec le titre et l’année du film`,
		`name="titre" value="Film d&#39;essai"`,
		`name="annee" value="2026"`,
		`data-tmdb-recherche data-mosaune-script`,
		// A plain name: an attribute starting with "on" would be escaped
		// as a script.
		`<section class="mosaune-onglet" id="onglet-fond" data-nom-onglet="Fond d’écran">`,
	)
	if strings.Index(body, "fiche/b") > strings.Index(body, "externe/44") {
		t.Fatal("films of the library not first")
	}
	for _, not := range []string{"Monteur", "<script>", "cle.json", "Similaire", ".svg", "href=\"/x/films/externe/42\""} {
		if strings.Contains(body, not) {
			t.Fatalf("%s in\n%s", not, body)
		}
	}
	// 2001 is not the year of the film of the library: absent.
	if strings.Count(body, `class="mosaune-suggestion"`) != 3 || !strings.Contains(body, `href="/x/films/externe/46"`) {
		t.Fatal(body)
	}

	// The match and the answer are kept: the second visit calls nothing.
	if again := element(t, run, "films/a"); again != body || f.searches.Load() != 2 || f.movies.Load() != 2 {
		t.Fatal("not cached", f.searches.Load(), f.movies.Load())
	}
	// Without the address of the pages of films not in the library, those
	// open TMDB in a new tab.
	_, body = fiche(t, run, "element=films%2Fa")
	has(t, body, `href="https://www.themoviedb.org/movie/44" target="_blank" rel="noopener noreferrer"`)

	// A film whose year changes is searched again; a year that differs is
	// not a match, and "not found" is kept.
	lib.add("a", "Film d'essai", 2019)
	has(t, element(t, run, "films/a"), "Aucun film correspondant", `data-nom-onglet="Correspondance"`)
	element(t, run, "films/a")
	if f.searches.Load() != 3 {
		t.Fatal("not-found not kept", f.searches.Load())
	}
	// An error is shown, never kept.
	lib.add("p", "Panne", 0)
	for range 2 {
		has(t, element(t, run, "films/p"), "Recherche TMDB impossible : TMDB a répondu 500.")
	}
	if f.searches.Load() != 5 {
		t.Fatal("error kept", f.searches.Load())
	}
	has(t, element(t, run, "films/inconnu"), "pas dans l’index")
	for q, want := range map[string]int{
		"":              400,
		"reference=abc": 404,
		"reference=0":   404,
		"element=films%2Fa&externe=https%3A%2F%2Fexemple.org%2F": 400,
		"element=films%2Fa&externe=%2Fx%2Ffilms%2F..%2F":         400,
		"element=films%2Fa&externe=%2F%2Fexemple.org%2F":         400,
	} {
		if code, _ := fiche(t, run, q); code != want {
			t.Fatal(q, code)
		}
	}

	// Removing the key keeps what was saved, and calls nothing new.
	if code, _, _ := do(t, run, "POST", "/cle/retirer", url.Values{"revision": {currentRevision(t, run)}}); code != 303 {
		t.Fatal(code)
	}
	has(t, element(t, run, "films/b"), "Suite d&#39;essai")
	if f.searches.Load() != 5 || f.movies.Load() != 2 {
		t.Fatal("called without a key", f.searches.Load(), f.movies.Load())
	}
}

// A film that is not in the library has its page too, which says when the
// library has it after all.
func TestReference(t *testing.T) {
	f := newFake(t)
	lib := library()
	run := start(t, f, t.TempDir(), lib)
	setKey(t, run, goodV3)
	element(t, run, "films/b")

	code, body := fiche(t, run, "reference=43"+externe)
	has(t, body, `<p class="mosaune-bibliotheque" data-icone="present" data-present><span>Dans la bibliothèque : <a href="/x/films/fiche/b">ouvrir sa fiche</a></span></p>`, `<div data-mosaune-place="titre">Suite d&#39;essai</div>`)
	if code != 200 || strings.Contains(body, "data-onglet") {
		t.Fatal(code, body)
	}
	// Not matched yet: a file of that title is mentioned, without a link
	// (#19: a homonym on TMDB would open the same file).
	_, body = fiche(t, run, "reference=42"+externe)
	has(t, body, `<p class="mosaune-bibliotheque" data-absent>Un film de la bibliothèque porte ce titre, mais n’est pas encore associé à cette fiche.</p>`)
	if strings.Contains(body, `href="/x/films/fiche/a"`) {
		t.Fatal(body)
	}
	// Matched by the automatic choice: the link.
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	run.resolvePass(context.Background())
	_, body = fiche(t, run, "reference=42"+externe)
	has(t, body, `<a href="/x/films/fiche/a">ouvrir sa fiche</a>`)
	lib.remove("a")
	_, body = fiche(t, run, "reference=42"+externe)
	has(t, body, `<p class="mosaune-bibliotheque" data-absent>Pas dans la bibliothèque.</p>`)
	_, body = fiche(t, run, "reference=99")
	has(t, body, "Ce film n’existe pas sur TMDB.")
}

func revisionOf(t *testing.T, body string) string {
	t.Helper()
	m := revision.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no revision in", body)
	}
	return m[1]
}

func post(t *testing.T, run *running, target string, form url.Values) (int, string) {
	t.Helper()
	code, body, h := do(t, run, "POST", target, form)
	if code == 303 {
		return code, h.Get("Location")
	}
	return code, body
}

// Images chosen in the edit window: only those TMDB offers for the matched
// film, with the revision the form was shown with.
func TestChooseImage(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	lib := library()
	run := start(t, f, data, lib)
	setKey(t, run, goodV3)
	rev := revisionOf(t, element(t, run, "films/a"))
	form := func(rev, kind, image string) url.Values {
		return url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "type": {kind}, "image": {image}}
	}

	if code, loc := post(t, run, "/films/choix", form(rev, "affiche", "/affiche-2.jpg")); code != 303 || loc != "/x/films/fiche/a?etat=enregistre" {
		t.Fatal(code, loc)
	}
	has(t, element(t, run, "films/a"), `<div data-mosaune-place="affiche"><img src="/x/tmdb/affiche/w342/affiche-2.jpg"`, `value="/affiche-2.jpg" checked>`)
	// The page shown before is stale.
	if _, loc := post(t, run, "/films/choix", form(rev, "fond", "/fond-2.jpg")); loc != "/x/films/fiche/a?probleme=conflit" {
		t.Fatal(loc)
	}
	rev = revisionOf(t, element(t, run, "films/a"))
	if _, loc := post(t, run, "/films/choix", form(rev, "logo", "/logo.png")); loc != "/x/films/fiche/a?etat=enregistre" {
		t.Fatal(loc)
	}
	body := element(t, run, "films/a")
	has(t, body, `<div data-mosaune-place="titre"><img class="mosaune-fiche-logo" src="/x/tmdb/affiche/w500/logo.png" alt="Film d&#39;essai"></div>`)
	rev = revisionOf(t, body)
	// An image TMDB does not offer for this film changes nothing.
	if _, loc := post(t, run, "/films/choix", form(rev, "fond", "/autre.jpg")); loc != "/x/films/fiche/a?probleme=echec" {
		t.Fatal(loc)
	}
	if _, loc := post(t, run, "/films/choix", form(rev, "affiche", "defaut")); loc != "/x/films/fiche/a?etat=enregistre" {
		t.Fatal(loc)
	}
	has(t, element(t, run, "films/a"), `<img src="/x/tmdb/affiche/w342/affiche.jpg"`, `value="defaut" checked><span>Celle de TMDB</span>`)

	for name, v := range map[string]url.Values{
		"type":     form(rev, "jaquette", "/affiche.jpg"),
		"chemin":   form(rev, "affiche", "../cle.json"),
		"vide":     form(rev, "affiche", ""),
		"révision": form("x", "affiche", "defaut"),
		"inconnu":  {"element": {"films/zz"}, "revision": {"0"}, "type": {"affiche"}, "image": {"defaut"}},
		"champ":    {"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "type": {"affiche"}, "image": {"defaut"}, "autre": {"x"}},
		"manquant": {"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "type": {"affiche"}},
		"doublon":  {"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev, rev}, "type": {"affiche"}, "image": {"defaut"}},
	} {
		if code, _ := post(t, run, "/films/choix", v); code != 400 {
			t.Fatal(name, code)
		}
	}
	if code, _ := post(t, run, "/films/choix?image=defaut", form(rev, "affiche", "defaut")); code != 400 {
		t.Fatal("query accepted", code)
	}
	// Kept across a restart.
	run = start(t, f, data, lib)
	has(t, element(t, run, "films/a"), `class="mosaune-fiche-logo"`)
	// A film that left the index cannot be changed.
	lib.remove("a")
	if code, _ := post(t, run, "/films/choix", form(rev, "affiche", "defaut")); code != 400 {
		t.Fatal(code)
	}
}

// The Correspondance tab: TMDB's results, each with its form; a film chosen
// by hand is never searched again, until the user goes back to the search.
func TestRematch(t *testing.T) {
	f := newFake(t)
	lib := library()
	run := start(t, f, t.TempDir(), lib)
	setKey(t, run, goodV3)
	rev := revisionOf(t, element(t, run, "films/a"))

	code, body, _ := do(t, run, "GET", "/films/correspondances?element=films%2Fa&titre=essai", nil)
	has(t, body,
		`<img src="/x/tmdb/affiche/w185/affiche.jpg" alt="" width="92" height="138" loading="lazy"></span><span><strong>Film d&#39;essai</strong> (2026)<br><span class="mosaune-discret">Test Film</span></span></span>
<span class="mosaune-discret">Actuelle</span>`,
		`<input type="hidden" name="revision" value="`+rev+`">
<input type="hidden" name="id" value="43">`,
		`<span class="mosaune-candidat-affiche"></span><span><strong>Suite d&#39;essai</strong> (2028)</span>`,
	)
	if code != 200 || strings.Contains(body, "Sans identifiant") || strings.Contains(body, "x.jpg") {
		t.Fatal(code, body)
	}
	for _, q := range []string{"element=films%2Fa&titre=", "element=films%2Fa&titre=essai&annee=12", "element=films%2Fzz&titre=essai"} {
		if code, _, _ := do(t, run, "GET", "/films/correspondances?"+q, nil); code != 400 {
			t.Fatal(q, code)
		}
	}

	// A chosen poster goes with the film it was chosen for.
	if _, loc := post(t, run, "/films/choix", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "type": {"affiche"}, "image": {"/affiche-2.jpg"}}); !strings.HasSuffix(loc, "etat=enregistre") {
		t.Fatal(loc)
	}
	rev = revisionOf(t, element(t, run, "films/a"))
	if _, loc := post(t, run, "/films/correspondance", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "id": {"43"}}); loc != "/x/films/fiche/a?etat=enregistre" {
		t.Fatal(loc)
	}
	searches := f.searches.Load()
	lib.add("a", "Titre changé", 2026)
	body = element(t, run, "films/a")
	has(t, body, `<div data-mosaune-place="titre">Suite d&#39;essai</div>`, "choisie à la main", "Revenir à la recherche automatique", `<img src="/x/tmdb/affiche/w342/suite.jpg"`)
	if f.searches.Load() != searches {
		t.Fatal("searched again")
	}
	rev = revisionOf(t, body)
	for _, id := range []string{"abc", "0", "-3", "4294967296"} {
		if code, _ := post(t, run, "/films/correspondance", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "id": {id}}); code != 400 {
			t.Fatal(id, code)
		}
	}
	// A film TMDB does not have is refused.
	if _, loc := post(t, run, "/films/correspondance", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "id": {"99"}}); loc != "/x/films/fiche/a?probleme=echec" {
		t.Fatal(loc)
	}
	if _, loc := post(t, run, "/films/correspondance", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "id": {"auto"}}); loc != "/x/films/fiche/a?etat=enregistre" {
		t.Fatal(loc)
	}
	lib.add("a", "Film d'essai", 2026)
	has(t, element(t, run, "films/a"), `<div data-mosaune-place="titre">Film d&#39;essai</div>`, "trouvée avec le titre")
	// Going back to the search once more is stale: nothing chosen by hand.
	if _, loc := post(t, run, "/films/correspondance", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "id": {"auto"}}); loc != "/x/films/fiche/a?probleme=conflit" {
		t.Fatal(loc)
	}
}

// The background matching finds the TMDB film of every film of the library,
// once, so that suggestions know the library without each page being seen.
func TestResolvePass(t *testing.T) {
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	f := newFake(t)
	data := t.TempDir()
	lib := library()
	lib.add("c", "Inconnu", 2000)
	run := start(t, f, data, lib)
	run.resolvePass(context.Background())
	if f.searches.Load() != 0 {
		t.Fatal("searched without a key")
	}
	setKey(t, run, goodV3)
	run.resolvePass(context.Background())
	run.resolvePass(context.Background())
	if f.searches.Load() != 3 || f.movies.Load() != 0 {
		t.Fatal(f.searches.Load(), f.movies.Load())
	}
	for ref, id := range map[string]int{"films/a": 42, "films/b": 43, "films/c": 0} {
		if st, ok := run.state(ref); !ok || st.ID != id {
			t.Fatal(ref, st)
		}
	}
	raw, err := os.ReadFile(filepath.Join(data, filmsFile))
	var saved savedFilms
	if err != nil || json.Unmarshal(raw, &saved) != nil || len(saved.Films) != 3 {
		t.Fatal(err, string(raw))
	}
	// A cancelled pass stops at once.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lib.add("d", "Film d'essai", 2026)
	run.resolvePass(ctx)
	if f.searches.Load() != 3 {
		t.Fatal("cancelled pass searched")
	}
}

// A lookup started with a key that is removed meanwhile is not saved.
func TestLookupAfterKeyRemovalIsNotSaved(t *testing.T) {
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	f := newFake(t)
	data := t.TempDir()
	run := start(t, f, data, library())
	setKey(t, run, goodToken)
	run.resolvePass(context.Background())

	f.mu.Lock()
	f.hold, f.seen = make(chan struct{}), make(chan struct{})
	hold, seen := f.hold, f.seen
	f.mu.Unlock()
	done := make(chan string)
	go func() {
		_, body, _ := do(t, run, "GET", "/films/fiche?element=films%2Fa", nil)
		done <- body
	}()
	<-seen
	f.mu.Lock()
	f.hold = nil
	f.mu.Unlock()
	if code, _, _ := do(t, run, "POST", "/cle/retirer", url.Values{"revision": {currentRevision(t, run)}}); code != 303 {
		t.Fatal(code)
	}
	close(hold)
	<-done
	if entries, _ := os.ReadDir(filepath.Join(data, detailsDir)); len(entries) != 0 {
		t.Fatal("saved after the key was removed", entries)
	}
}

func TestFindLoose(t *testing.T) {
	loose := []extension.Entry{
		{Item: extension.Item{Title: "Mon titre", Year: 2020, Other: []string{"Fast X"}}, Ref: "films/1"},
		{Item: extension.Item{Title: "Sans année"}, Ref: "films/2"},
	}
	for _, c := range []struct {
		title, original, year string
		ref                   string
	}{
		{"Fast & Furious X", "Fast X", "2020", "films/1"},
		{"FAST X", "", "", "films/1"},
		{"Fast X", "", "2023", ""},
		{"Sans annee", "", "1999", "films/2"},
		{"", "", "", ""},
	} {
		e, ok := newLooseIndex(loose).find(c.title, c.original, c.year)
		if ok != (c.ref != "") || e.Ref != c.ref {
			t.Errorf("%+v: %v %v", c, e.Ref, ok)
		}
	}
	// Two files of the same title and year: neither.
	twins := []extension.Entry{
		{Item: extension.Item{Title: "Jumeau", Year: 2001}, Ref: "films/1"},
		{Item: extension.Item{Title: "Jumeau", Year: 2001}, Ref: "films/2"},
	}
	if e, ok := newLooseIndex(twins).find("Jumeau", "", "2001"); ok {
		t.Fatal(e.Ref)
	}
}

func TestPlaceAll(t *testing.T) {
	a := extension.Entry{Item: extension.Item{Title: "Seul", Year: 2001}, Ref: "films/a", Href: "/a"}
	b := extension.Entry{Item: extension.Item{Title: "Double", Year: 2002}, Ref: "films/b", Href: "/b"}
	c := extension.Entry{Item: extension.Item{Title: "Confirmé", Year: 2003}, Ref: "films/c", Href: "/c"}
	got := placeAll(map[int]extension.Entry{7: c}, []extension.Entry{a, b}, []tmdbFilm{
		{ID: 1, Title: "Seul", Year: "2001"},
		{ID: 1, Title: "Seul", Year: "2001"}, // the same film twice: still one
		{ID: 2, Title: "Double", Year: "2002"},
		{ID: 3, Title: "Double", Year: "2002"},
		{ID: 7, Title: "Confirmé", Year: "2003"},
		{ID: 8, Title: "Confirmé", Year: "2003"},
	})
	if len(got) != 2 || got[1].Ref != "films/a" || got[7].Ref != "films/c" {
		t.Fatalf("%+v", got)
	}
}

func TestPoster(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	run := start(t, f, data)
	for range 2 {
		code, body, h := do(t, run, "GET", "/affiche/w342/affiche.jpg", nil)
		if code != 200 || body != string(jpeg) || h.Get("Content-Type") != "image/jpeg" || !strings.Contains(h.Get("Cache-Control"), "max-age") {
			t.Fatal(code, h)
		}
	}
	if f.images.Load() != 1 {
		t.Fatal("poster not cached", f.images.Load())
	}
	for _, p := range []string{"/affiche/w9999/affiche.jpg", "/affiche/w342/..%2fcle.json", "/affiche/w342/x.gif", "/affiche/w342/absente.jpg"} {
		if code, _, _ := do(t, run, "GET", p, nil); code != 404 {
			t.Fatal(p, code)
		}
	}
	if code, _, _ := do(t, run, "GET", "/affiche/w342/pas-une-image.jpg", nil); code != 502 {
		t.Fatal("not an image", code)
	}
	if _, err := os.Stat(filepath.Join(data, postersDir, "w342-pas-une-image.jpg")); !os.IsNotExist(err) {
		t.Fatal("non-image kept")
	}
}

// A network failure never shows the key, even a v3 key sent in the address.
func TestErrorsHideKey(t *testing.T) {
	f := newFake(t)
	run := start(t, f, t.TempDir(), library())
	setKey(t, run, goodV3)
	f.Close()
	body := element(t, run, "films/a")
	if !strings.Contains(body, "TMDB ne répond pas.") || strings.Contains(body, goodV3) || strings.Contains(body, "127.0.0.1") {
		t.Fatal(body)
	}
}
func TestManifestAndScript(t *testing.T) {
	m := New().Manifest()
	if m.ID != "tmdb" || len(m.Provides) != 1 || m.Provides[0] != extension.FilmDetails || len(m.Needs) != 0 {
		t.Fatal(m)
	}
	run := start(t, newFake(t), t.TempDir())
	code, body, h := do(t, run, "GET", "/fiche.js", nil)
	if code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/javascript") || !strings.Contains(body, "data-mosaune-fiche-film") || strings.Contains(body, "innerHTML") {
		t.Fatal(code, h)
	}
}

func TestInitials(t *testing.T) {
	for name, want := range map[string]string{"Paul Walker": "PW", "Philip G. Atwell": "PA", "Cher": "C", "élodie bouchez": "ÉB", "  ": ""} {
		if got := initials(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

// Without recommendations, the similar films are suggested; the film itself
// and entries without a title are left out, and at most maxSuggestions kept.
func TestSuggestionsFallBackToSimilar(t *testing.T) {
	var d Details
	d.ID = 1
	d.Similar = &struct {
		Results []Suggestion `json:"results"`
	}{}
	for i := 0; i < 20; i++ {
		d.Similar.Results = append(d.Similar.Results, Suggestion{ID: i, Title: "Film", PosterPath: "/a.jpg"})
	}
	trim(&d)
	got := d.Recommendations.Results
	if d.Similar != nil || len(got) != maxSuggestions || got[0].ID != 2 {
		t.Fatal(d.Similar, len(got), got[0])
	}
}

// TMDB as an online source of the search, and the posters of the library.
func TestSearchAndImages(t *testing.T) {
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	f := newFake(t)
	lib := library()
	run := start(t, f, t.TempDir(), lib)
	if _, err := run.Search(context.Background(), "essai", 5); err == nil || !strings.Contains(err.Error(), "Aucune clé") {
		t.Fatal(err)
	}
	setKey(t, run, goodV3)
	// Not matched yet: no poster.
	if img := run.Image(context.Background(), entry(t, lib, "films/a")); img != "" {
		t.Fatal(img)
	}
	run.resolvePass(context.Background())
	if img := run.Image(context.Background(), entry(t, lib, "films/a")); img != "/x/tmdb/affiche/w342/affiche.jpg" {
		t.Fatal(img)
	}
	// A poster chosen in the edit window wins.
	rev := revisionOf(t, element(t, run, "films/a"))
	post(t, run, "/films/choix", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "type": {"affiche"}, "image": {"/affiche-2.jpg"}})
	if img := run.Image(context.Background(), entry(t, lib, "films/a")); img != "/x/tmdb/affiche/w342/affiche-2.jpg" {
		t.Fatal(img)
	}
	// The same for the wide picture, from the details kept.
	if img := run.Backdrop(context.Background(), entry(t, lib, "films/a")); img != "/x/tmdb/affiche/w780/fond.jpg" {
		t.Fatal(img)
	}
	rev = revisionOf(t, element(t, run, "films/a"))
	post(t, run, "/films/choix", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "type": {"fond"}, "image": {"/fond-2.jpg"}})
	if img := run.Backdrop(context.Background(), entry(t, lib, "films/a")); img != "/x/tmdb/affiche/w780/fond-2.jpg" {
		t.Fatal(img)
	}
	// Its title changed: the match is stale, no poster until found again.
	lib.add("a", "Autre titre", 2026)
	if img := run.Backdrop(context.Background(), entry(t, lib, "films/a")); img != "" {
		t.Fatal(img)
	}
	if img := run.Image(context.Background(), entry(t, lib, "films/a")); img != "" {
		t.Fatal(img)
	}
	lib.add("a", "Film d'essai", 2026)

	searches := f.searches.Load()
	res, err := run.Search(context.Background(), "essai", 5)
	if err != nil || len(res) != 2 {
		t.Fatal(res, err)
	}
	if r := res[0]; r.Title != "Film d'essai" || r.Year != 2026 || !r.InLibrary || r.Href != "/x/films/fiche/a" || r.Image != "/x/tmdb/affiche/w342/affiche.jpg" {
		t.Fatalf("%+v", r)
	}
	// "Ma suite" is Suite d'essai on TMDB: in the library by its identifier.
	if r := res[1]; !r.InLibrary || r.Href != "/x/films/fiche/b" || r.Image != "" {
		t.Fatalf("%+v", r)
	}
	// Not in the library: the page of Films for films not there.
	lib.remove("b")
	res, _ = run.Search(context.Background(), "essai", 5)
	if r := res[1]; r.InLibrary || r.Href != "/x/films/externe/43" || r.External {
		t.Fatalf("%+v", r)
	}
	lib.add("b", "Ma suite", 2028)
	// The same words again: no new call to TMDB.
	if _, err := run.Search(context.Background(), " ESSAI ", 1); err != nil || f.searches.Load() != searches+1 {
		t.Fatal(err, f.searches.Load(), searches)
	}
	// Checked in the search of the Films section, not elsewhere.
	if run.SearchName() != "TMDB" || strings.Join(run.SearchKinds(), ",") != "film,acteur" {
		t.Fatal(run.SearchName(), run.SearchKinds())
	}
	// The rows of the details go below the poster, in the "suite" slot.
	has(t, element(t, run, "films/a"), `<div data-mosaune-place="suite">`)
}

// Two TMDB films of the same title and year, one file of that title not
// matched yet: neither is taken for the file, each keeps its own page. Once
// the match of the file is confirmed, that one leads to it.
func TestSearchHomonyms(t *testing.T) {
	lib := &services{}
	lib.add("a", "Film homonyme", 2023)
	run := start(t, newFake(t), t.TempDir(), lib)
	setKey(t, run, goodV3)
	records := []searchResult{
		{ID: 101, Title: "Film homonyme", ReleaseDate: "2023-02-01"},
		{ID: 202, Title: "Film homonyme", ReleaseDate: "2023-12-01"},
	}
	run.searches.put("homonyme", run.session().rev, records, time.Now())
	items, err := run.Search(context.Background(), "homonyme", 8)
	if err != nil || len(items) != 2 {
		t.Fatal(err, items)
	}
	if items[0].Href == items[1].Href || items[0].InLibrary || items[1].InLibrary {
		t.Fatalf("%+v", items)
	}
	// The homonym beyond the limit still makes the title ambiguous.
	if items, _ := run.Search(context.Background(), "homonyme", 1); len(items) != 1 || items[0].InLibrary {
		t.Fatalf("%+v", items)
	}
	run.fmu.Lock()
	run.films["films/a"] = filmState{ID: 101, Manual: true}
	run.fmu.Unlock()
	items, _ = run.Search(context.Background(), "homonyme", 8)
	if len(items) != 2 || !items[0].InLibrary || items[0].Href != entry(t, lib, "films/a").Href || items[1].InLibrary || items[1].Href == items[0].Href {
		t.Fatalf("%+v", items)
	}
}

// #19, the pages: two TMDB films of the same title and year, one file of
// that title. Before the match, neither page links to the file; once the
// automatic choice matched it to the first, only that page does.
func TestReferenceHomonyms(t *testing.T) {
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	f := newFake(t)
	films := []searchResult{
		{ID: 101, Title: "Film homonyme", ReleaseDate: "2023-02-01"},
		{ID: 202, Title: "Film homonyme", ReleaseDate: "2023-12-01"},
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/3/search/movie":
			json.NewEncoder(w).Encode(map[string]any{"results": films})
		case "/3/movie/101":
			json.NewEncoder(w).Encode(films[0])
		case "/3/movie/202":
			json.NewEncoder(w).Encode(films[1])
		default:
			f.serve(w, req)
		}
	}))
	t.Cleanup(upstream.Close)
	lib := &services{}
	lib.add("a", "Film homonyme", 2023)
	run := start(t, f, t.TempDir(), lib)
	run.client.api = upstream.URL
	setKey(t, run, goodV3)
	link := `href="` + entry(t, lib, "films/a").Href + `"`
	for _, id := range []string{"101", "202"} {
		code, body := fiche(t, run, "reference="+id)
		if code != 200 || !strings.Contains(body, "pas encore associé") || strings.Contains(body, link) {
			t.Fatalf("before the match, %s: %d %s", id, code, body)
		}
	}
	run.resolvePass(context.Background())
	if _, body := fiche(t, run, "reference=101"); !strings.Contains(body, link) {
		t.Fatal("after the match, 101:", body)
	}
	if _, body := fiche(t, run, "reference=202"); strings.Contains(body, link) || strings.Contains(body, "pas encore associé") {
		t.Fatal("after the match, 202:", body)
	}
	hits, err := run.Search(context.Background(), "homonyme", 8)
	if err != nil || len(hits) != 2 || !hits[0].InLibrary || hits[1].InLibrary {
		t.Fatal(err, hits)
	}
}

func entry(t *testing.T, lib *services, ref string) extension.Entry {
	t.Helper()
	e, ok := lib.Entry(ref)
	if !ok {
		t.Fatal("no entry", ref)
	}
	return e
}

// holdNext makes the next call to the fake TMDB wait; it returns when that
// call has arrived, and a function that lets it go.
func holdNext(t *testing.T, f *fakeTMDB, start func()) (release func()) {
	t.Helper()
	f.mu.Lock()
	f.hold, f.seen = make(chan struct{}), make(chan struct{})
	hold, seen := f.hold, f.seen
	f.mu.Unlock()
	start()
	select {
	case <-seen:
	case <-time.After(5 * time.Second):
		t.Fatal("the call did not arrive")
	}
	f.mu.Lock()
	f.hold = nil
	f.mu.Unlock()
	var once sync.Once
	release = func() { once.Do(func() { close(hold) }) }
	t.Cleanup(release)
	return release
}

func savedStates(t *testing.T, data string) map[string]filmState {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(data, filmsFile))
	if os.IsNotExist(err) {
		return map[string]filmState{}
	}
	var s savedFilms
	if err != nil || json.Unmarshal(raw, &s) != nil {
		t.Fatal(err, string(raw))
	}
	return s.Films
}

// #10: a key replaced during a background pass stops the pass at once; no
// further call uses the old key, and what it was finding is not written,
// neither in memory nor on disk, nor after a restart.
func TestKeyReplacedDuringPass(t *testing.T) {
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	f := newFake(t)
	data := t.TempDir()
	lib := library()
	run := start(t, f, data, lib)
	setKey(t, run, goodV3)

	done := make(chan struct{})
	release := holdNext(t, f, func() {
		go func() {
			run.resolvePass(context.Background())
			close(done)
		}()
	})
	setKey(t, run, goodToken)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the pass went on after the change of key")
	}
	v3 := f.byV3.Load()
	release()
	time.Sleep(50 * time.Millisecond)
	if f.byV3.Load() != v3 || v3 != 1 {
		t.Fatal("old key used again", f.byV3.Load())
	}
	for _, ref := range []string{"films/a", "films/b"} {
		if st, ok := run.state(ref); ok {
			t.Fatal("written with the old key", ref, st)
		}
	}
	if len(savedStates(t, data)) != 0 {
		t.Fatal(savedStates(t, data))
	}
	run = start(t, f, data, lib)
	if _, ok := run.state("films/a"); ok {
		t.Fatal("after restart")
	}
	// The new key works, and only it is used.
	run.resolvePass(context.Background())
	if st, _ := run.state("films/a"); st.ID != 42 || f.byV3.Load() != v3 {
		t.Fatal(st, f.byV3.Load())
	}
}

// #10: a key removed while a page asks for its film: the answer of the old
// key is not applied, and the page says so.
func TestKeyRemovedDuringLookup(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	lib := library()
	run := start(t, f, data, lib)
	setKey(t, run, goodToken)
	page := make(chan string)
	release := holdNext(t, f, func() {
		go func() {
			_, body := fiche(t, run, "element=films%2Fa")
			page <- body
		}()
	})
	if code, _, _ := do(t, run, "POST", "/cle/retirer", url.Values{"revision": {currentRevision(t, run)}}); code != 303 {
		t.Fatal(code)
	}
	release()
	body := <-page
	if strings.Contains(body, `data-mosaune-place="titre"`) || !strings.Contains(body, "clé TMDB a changé") {
		t.Fatal(body)
	}
	if _, ok := run.state("films/a"); ok || len(savedStates(t, data)) != 0 {
		t.Fatal("applied after removal")
	}
	if entries, _ := os.ReadDir(filepath.Join(data, detailsDir)); len(entries) != 0 {
		t.Fatal(entries)
	}
}

// #10: a successful answer of TMDB whose key changes just after it arrives
// is dropped: the page shows neither its fiche nor its choices, and keeps
// nothing. A fiche saved before the change is still shown, after a restart
// too.
func TestAnswerStaleOnArrival(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	lib := library()
	run := start(t, f, data, lib)
	setKey(t, run, goodV3)
	t.Cleanup(func() { afterAnswer = nil })
	changeOnAnswer := func(key string) {
		var once sync.Once
		afterAnswer = func() { once.Do(func() { setKey(t, run, key) }) }
	}
	saved := filepath.Join(data, detailsDir, detailsName(43))

	// Nothing saved yet.
	changeOnAnswer(goodToken)
	_, body := fiche(t, run, "reference=43")
	if strings.Contains(body, `data-mosaune-place="titre"`) || !strings.Contains(body, "clé TMDB a changé") {
		t.Fatal(body)
	}
	if _, err := os.Stat(saved); !os.IsNotExist(err) {
		t.Fatal("answer of the old key kept", err)
	}

	// Saved with the key of the time, then due for an update.
	afterAnswer = nil
	fiche(t, run, "reference=43")
	raw, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	var c cached
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	c.Fetched = time.Now().Add(-2 * foundTTL).UTC()
	old, _ := json.Marshal(c)
	if err := os.WriteFile(saved, old, 0o600); err != nil {
		t.Fatal(err)
	}
	changeOnAnswer(goodV3)
	_, body = fiche(t, run, "reference=43")
	has(t, body, `<div data-mosaune-place="titre">Suite d&#39;essai</div>`, "mise à jour impossible : la clé TMDB a changé")
	if now, _ := os.ReadFile(saved); string(now) != string(old) {
		t.Fatal("saved fiche replaced by the answer of the old key")
	}

	// The choices of the Correspondance tab.
	changeOnAnswer(goodToken)
	_, body, _ = do(t, run, "GET", "/films/correspondances?element=films%2Fa&titre=essai", nil)
	if strings.Contains(body, `name="id"`) || !strings.Contains(body, "clé TMDB a changé") {
		t.Fatal(body)
	}

	// Without a key, after a restart, the saved fiche is still shown.
	afterAnswer = nil
	if code, _, _ := do(t, run, "POST", "/cle/retirer", url.Values{"revision": {currentRevision(t, run)}}); code != 303 {
		t.Fatal(code)
	}
	run = start(t, f, data, lib)
	_, body = fiche(t, run, "reference=43")
	has(t, body, `<div data-mosaune-place="titre">Suite d&#39;essai</div>`)
}

// #10: the answers kept for the search belong to their key: after a change,
// the same words call TMDB again with the new key, and an answer arriving
// after the change is neither returned nor kept.
func TestSearchCacheFollowsKey(t *testing.T) {
	f := newFake(t)
	run := start(t, f, t.TempDir(), library())
	setKey(t, run, goodV3)
	if _, err := run.Search(context.Background(), "essai", 5); err != nil {
		t.Fatal(err)
	}
	setKey(t, run, goodToken)
	if _, err := run.Search(context.Background(), "essai", 5); err != nil || f.byToken.Load() != 1 {
		t.Fatal(err, f.byToken.Load())
	}
	// In flight during a change.
	errs := make(chan error)
	release := holdNext(t, f, func() {
		go func() {
			_, err := run.Search(context.Background(), "autre essai", 5)
			errs <- err
		}()
	})
	setKey(t, run, goodV3)
	release()
	if err := <-errs; err == nil {
		t.Fatal("answer of the old key returned")
	}
	before := f.byV3.Load()
	run.Search(context.Background(), "autre essai", 5)
	if f.byV3.Load() != before+1 {
		t.Fatal("answer of the old key kept")
	}
}

// #11: a match chosen by hand while the film changes in the index (renamed,
// reindexed) is refused; nothing is written.
func TestRematchWhileEntryChanges(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	lib := library()
	run := start(t, f, data, lib)
	setKey(t, run, goodV3)
	body := element(t, run, "films/a")
	rev := revisionOf(t, body)
	ver := lib.ver("films/a")
	loc := make(chan string)
	release := holdNext(t, f, func() {
		go func() {
			_, l := post(t, run, "/films/correspondance", url.Values{"element": {"films/a"}, "version": {ver}, "revision": {rev}, "id": {"43"}})
			loc <- l
		}()
	})
	lib.add("a", "Film d'essai renommé", 2026)
	release()
	if l := <-loc; l != "/x/films/fiche/a?probleme=conflit" {
		t.Fatal(l)
	}
	st, _ := run.state("films/a")
	if st.Manual || st.ID == 43 || savedStates(t, data)["films/a"].Manual {
		t.Fatal(st)
	}
	run = start(t, f, data, lib)
	if st, _ := run.state("films/a"); st.Manual {
		t.Fatal("after restart", st)
	}
	// A form shown before a change of the film is stale too.
	if _, l := post(t, run, "/films/choix", url.Values{"element": {"films/a"}, "version": {ver}, "revision": {rev}, "type": {"affiche"}, "image": {"defaut"}}); l != "/x/films/fiche/a?probleme=conflit" {
		t.Fatal(l)
	}
}

// #11: an automatic match found for a film that changed meanwhile is not
// written for its new title.
func TestAutoMatchWhileEntryChanges(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	lib := library()
	run := start(t, f, data, lib)
	setKey(t, run, goodV3)
	page := make(chan string)
	release := holdNext(t, f, func() {
		go func() {
			_, body := fiche(t, run, "element=films%2Fa")
			page <- body
		}()
	})
	lib.add("a", "Autre film", 1990)
	release()
	<-page
	if st, ok := run.state("films/a"); ok && (st.ID == 42 || st.Title == "Film d'essai") {
		t.Fatal("match written for the old entry", st)
	}
	if s := savedStates(t, data)["films/a"]; s.ID == 42 {
		t.Fatal(s)
	}
}

// #11: the buttons of a search started before another choice carry the
// revision of before, and are refused.
func TestCandidatesRevisionTakenBefore(t *testing.T) {
	f := newFake(t)
	lib := library()
	run := start(t, f, t.TempDir(), lib)
	setKey(t, run, goodV3)
	rev := revisionOf(t, element(t, run, "films/a"))
	results := make(chan string)
	release := holdNext(t, f, func() {
		go func() {
			_, body, _ := do(t, run, "GET", "/films/correspondances?element=films%2Fa&titre=essai", nil)
			results <- body
		}()
	})
	if _, l := post(t, run, "/films/choix", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "type": {"affiche"}, "image": {"/affiche-2.jpg"}}); !strings.HasSuffix(l, "etat=enregistre") {
		t.Fatal(l)
	}
	release()
	body := <-results
	if revisionOf(t, body) != rev {
		t.Fatal("revision taken after the call", body)
	}
	if _, l := post(t, run, "/films/correspondance", url.Values{"element": {"films/a"}, "version": {lib.ver("films/a")}, "revision": {rev}, "id": {"43"}}); l != "/x/films/fiche/a?probleme=conflit" {
		t.Fatal(l)
	}
	if st, _ := run.state("films/a"); st.Manual || st.Poster != "/affiche-2.jpg" {
		t.Fatal(st)
	}
}

// Removed and installed again, the extension has lost its key file only
// (Manifest.Secrets). The revisions start again, but no form shown before is
// accepted: neither the one of the first key, nor its removal, nor the check,
// even within the same second.
func TestKeyAfterReinstallation(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	if s := New().Manifest().Secrets; len(s) != 1 || s[0].File != keyFile || !s[0].Valid() {
		t.Fatal(s)
	}
	save := func(run *running, rev string) int {
		code, _, _ := do(t, run, "POST", "/cle", url.Values{"revision": {rev}, "cle": {goodToken}})
		return code
	}
	reinstall := func(run *running) *running {
		t.Helper()
		if err := run.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(data, keyFile)); err != nil {
			t.Fatal(err)
		}
		return start(t, f, data)
	}
	run := start(t, f, data)
	blank := currentRevision(t, run)
	if code := save(run, blank); code != 303 {
		t.Fatal(code)
	}
	held := currentRevision(t, run)
	run = reinstall(run)
	for _, old := range []string{blank, held, "0", "1"} {
		if code := save(run, old); code != 409 {
			t.Fatal("key saved by an old form", old, code)
		}
	}
	if code := save(run, currentRevision(t, run)); code != 303 {
		t.Fatal(code)
	}
	for _, old := range []string{blank, held, "0", "1"} {
		for _, path := range []string{"/cle/retirer", "/mots-cles"} {
			if code, _, _ := do(t, run, "POST", path, url.Values{"revision": {old}}); code != 409 {
				t.Fatal("old form accepted", path, old, code)
			}
		}
	}
	if key, _ := run.current(); key == nil {
		t.Fatal("new key lost")
	}
	// A key saved by an earlier version keeps its file and its revision.
	run = reinstall(run)
	if err := run.Close(); err != nil {
		t.Fatal(err)
	}
	raw := `{"format":1,"revision":7,"key":{"kind":"v4","value":"` + goodToken + `"}}`
	if err := os.WriteFile(filepath.Join(data, keyFile), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	run = start(t, f, data)
	if key, rev := run.current(); key == nil || rev != 7 {
		t.Fatal(rev)
	}
	if now, _ := os.ReadFile(filepath.Join(data, keyFile)); string(now) != raw {
		t.Fatal("rewritten")
	}
}
