package tmdb

import (
	"encoding/json"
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
	images   atomic.Int32
	// hold, when set, blocks searches until it is closed.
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
	switch r.URL.Path {
	case "/3/authentication":
		_, _ = w.Write([]byte(`{"success":true}`))
	case "/3/search/movie":
		f.searches.Add(1)
		f.mu.Lock()
		hold, seen := f.hold, f.seen
		f.mu.Unlock()
		if hold != nil {
			close(seen)
			<-hold
		}
		if q.Get("language") != "fr-FR" {
			http.Error(w, "langue", 400)
			return
		}
		switch q.Get("query") {
		case "Film d'essai":
			_, _ = w.Write([]byte(`{"results":[{"id":7,"title":"Autre","release_date":"2025-05-01"},{"id":42,"title":"Film d'essai","release_date":"2026-03-04"}]}`))
		case "Panne":
			http.Error(w, "panne", http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte(`{"results":[]}`))
		}
	case "/3/movie/42":
		if q.Get("append_to_response") != "credits,recommendations,similar" {
			http.Error(w, "credits", 400)
			return
		}
		_, _ = w.Write([]byte(`{"id":42,"title":"Film d'essai","original_title":"Test Film","release_date":"2026-03-04","runtime":112,
"overview":"Un résumé <script>alert(1)</script>","poster_path":"/affiche.jpg","backdrop_path":"/fond.jpg","vote_average":7.44,"vote_count":120,
"genres":[{"name":"Drame"},{"name":"Comédie"}],
"credits":{"cast":[{"name":"Actrice Un","character":"Rôle","profile_path":"/portrait.jpg"},{"name":"Acteur Deux","character":"","profile_path":"/../cle.json"}],
"crew":[{"name":"Réalisatrice","job":"Director"},{"name":"Monteur","job":"Editor"}]},
"recommendations":{"results":[{"id":43,"title":"Suite d'essai","original_title":"Test Sequel","release_date":"2028-01-01","poster_path":"/suite.jpg"},
{"id":42,"title":"Film d'essai"},{"id":44,"title":"Sans affiche","original_title":"Sans affiche","poster_path":"/../cle.json"}]},
"similar":{"results":[{"id":45,"title":"Similaire"}]}}`))
	default:
		http.NotFound(w, r)
	}
}

type services struct{}

func (services) Provider(c string) (string, bool) {
	if c == extension.FilmDetails {
		return "/x/tmdb/", true
	}
	return "", false
}

func (services) Navigation() []extension.NavEntry { return nil }

func start(t *testing.T, f *fakeTMDB, data string) *running {
	t.Helper()
	ext := tmdb{newClient: func() *client {
		c := newClient()
		c.api, c.images = f.URL, f.URL
		return c
	}}
	run, err := ext.Start(extension.Env{Data: data, Log: log.New(io.Discard, "", 0), Services: services{}})
	if err != nil {
		t.Fatal(err)
	}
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
	run = start(t, f, data)
	rev = currentRevision(t, run)
	if rev != "1" {
		t.Fatal(rev)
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

func details(t *testing.T, run *running, title, year string) (int, string) {
	t.Helper()
	q := url.Values{"titre": {title}}
	if year != "" {
		q.Set("annee", year)
	}
	code, body, h := do(t, run, "GET", "/films/fiche?"+q.Encode(), nil)
	if !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Fatal(h)
	}
	return code, body
}

func TestFilmDetails(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	run := start(t, f, data)

	// Without a key: a message and the way to the settings, no call.
	if code, body := details(t, run, "Film d'essai", "2026"); code != 200 || !strings.Contains(body, "Aucune clé TMDB") || !strings.Contains(body, `<a href="/x/tmdb/">Réglages TMDB</a>`) {
		t.Fatal(code, body)
	}
	if f.searches.Load() != 0 {
		t.Fatal("TMDB called without a key")
	}

	setKey(t, run, goodV3)
	code, body := details(t, run, "Film d'essai", "2026")
	for _, want := range []string{
		`<div data-mosaune-place="titre">Film d&#39;essai</div>`,
		`<div data-mosaune-place="sous-titre">Réalisé par Réalisatrice · <span lang="">Test Film</span></div>`,
		`<ul data-mosaune-place="meta"><li>2026</li><li>1 h 52</li><li>Drame, Comédie</li><li><span class="mosaune-note" data-icone="note" title="Note des membres de TMDB : 7,4 sur 10 (120 votes)">7,4<span class="mosaune-note-source"><span class="mosaune-invisible">sur 10, note </span>TMDB</span></span></li>`,
		// Suggestions: the film itself and a bad image name are left out;
		// they open TMDB in a new tab until the library says otherwise.
		`<li class="mosaune-suggestion" data-titre="Suite d&#39;essai" data-original="Test Sequel" data-annee="2028"><a class="mosaune-carte" href="https://www.themoviedb.org/movie/43" target="_blank" rel="noopener noreferrer"><span class="mosaune-jaquette" data-teinte="1"><img src="/x/tmdb/affiche/w342/suite.jpg" alt="" width="342" height="513" loading="lazy"></span>`,
		`<li class="mosaune-suggestion" data-titre="Sans affiche" data-original="" data-annee=""><a class="mosaune-carte" href="https://www.themoviedb.org/movie/44" target="_blank" rel="noopener noreferrer"><span class="mosaune-jaquette" data-teinte="2"><span aria-hidden="true">Sans affiche</span></span>`,
		`<p id="tmdb-resume" class="mosaune-resume">Un résumé &lt;script&gt;alert(1)&lt;/script&gt;</p>`,
		`<div data-mosaune-place="affiche"><img src="/x/tmdb/affiche/w342/affiche.jpg" alt="Affiche de Film d&#39;essai" width="342" height="513"></div>`,
		`<div data-mosaune-place="fond"><img src="/x/tmdb/affiche/w780/fond.jpg" alt=""></div>`,
		`<span class="mosaune-portrait"><img src="/x/tmdb/affiche/w185/portrait.jpg" alt="" width="185" height="278" loading="lazy"></span><span class="mosaune-personne-nom">Actrice Un</span><span class="mosaune-personne-role">Rôle</span>`,
		`<span class="mosaune-portrait"><span aria-hidden="true">AD</span></span><span class="mosaune-personne-nom">Acteur Deux</span></li>`,
		`<a href="https://www.themoviedb.org/movie/42" target="_blank" rel="noopener noreferrer" data-icone="lien">`,
		`not endorsed or certified by TMDB`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if code != 200 || strings.Contains(body, "Monteur") || strings.Contains(body, "<script>") || strings.Contains(body, "cle.json") || strings.Contains(body, "Similaire") || strings.Count(body, `class="mosaune-suggestion"`) != 2 {
		t.Fatal(code, body)
	}

	// The answer is kept: the second visit calls nothing.
	_, again := details(t, run, "Film d'essai", "2026")
	if again != body || f.searches.Load() != 1 {
		t.Fatal("not cached", f.searches.Load())
	}
	// A year that differs is not a match; "not found" is kept too.
	if _, body := details(t, run, "Film d'essai", "2019"); !strings.Contains(body, "Aucun film correspondant") {
		t.Fatal(body)
	}
	details(t, run, "Film d'essai", "2019")
	if f.searches.Load() != 2 {
		t.Fatal("not-found not cached", f.searches.Load())
	}
	// An error is shown, never kept.
	for range 2 {
		if _, body := details(t, run, "Panne", ""); !strings.Contains(body, "Fiche TMDB indisponible : TMDB a répondu 500.") {
			t.Fatal(body)
		}
	}
	if f.searches.Load() != 4 {
		t.Fatal("error cached", f.searches.Load())
	}
	for _, q := range []string{"titre=", "titre=x&annee=12", "titre=x&annee=abc", "titre=" + strings.Repeat("a", 201)} {
		if code, _, _ := do(t, run, "GET", "/films/fiche?"+q, nil); code != 400 {
			t.Fatal(q, code)
		}
	}

	// Removing the key keeps what was saved, and calls nothing new.
	code, _, _ = do(t, run, "POST", "/cle/retirer", url.Values{"revision": {currentRevision(t, run)}})
	if code != 303 {
		t.Fatal(code)
	}
	if _, body := details(t, run, "Film d'essai", "2026"); !strings.Contains(body, "Test Film") {
		t.Fatal(body)
	}
	if _, body := details(t, run, "Autre film", ""); !strings.Contains(body, "Aucune clé TMDB") || f.searches.Load() != 4 {
		t.Fatal(body)
	}
}

// A lookup started with a key that is removed meanwhile is not saved.
func TestLookupAfterKeyRemovalIsNotSaved(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	run := start(t, f, data)
	setKey(t, run, goodToken)

	f.mu.Lock()
	f.hold, f.seen = make(chan struct{}), make(chan struct{})
	hold, seen := f.hold, f.seen
	f.mu.Unlock()
	done := make(chan string)
	go func() {
		_, body, _ := do(t, run, "GET", "/films/fiche?titre=Film+d%27essai&annee=2026", nil)
		done <- body
	}()
	<-seen
	if code, _, _ := do(t, run, "POST", "/cle/retirer", url.Values{"revision": {currentRevision(t, run)}}); code != 303 {
		t.Fatal(code)
	}
	close(hold)
	<-done
	if entries, _ := os.ReadDir(filepath.Join(data, detailsDir)); len(entries) != 0 {
		t.Fatal("saved after the key was removed", entries)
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
	run := start(t, f, t.TempDir())
	setKey(t, run, goodV3)
	f.Close()
	_, body := details(t, run, "Film d'essai", "2026")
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

// An answer saved before cast photos existed is shown without a key, and
// looked up again once a key allows it.
func TestOldCacheFormat(t *testing.T) {
	f := newFake(t)
	data := t.TempDir()
	run := start(t, f, data)
	old := `{"format":1,"fetched":"2026-01-01T00:00:00Z","found":true,"details":{"id":42,"title":"Ancienne fiche","credits":{"cast":[{"name":"Actrice Un"}]}}}`
	if err := os.MkdirAll(filepath.Join(data, detailsDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, detailsDir, cacheName("Film d'essai", 2026)), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, body := details(t, run, "Film d'essai", "2026"); !strings.Contains(body, "Ancienne fiche") || f.searches.Load() != 0 {
		t.Fatal(f.searches.Load(), body)
	}
	setKey(t, run, goodV3)
	if _, body := details(t, run, "Film d'essai", "2026"); !strings.Contains(body, "portrait.jpg") || f.searches.Load() != 1 {
		t.Fatal(f.searches.Load(), body)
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
