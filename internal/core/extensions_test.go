package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"mosaune/internal/extension"
)

// fake is a minimal extension: the kernel tests must not depend on Films.
type fake struct {
	id       string
	fail     bool
	started  *int
	closed   *int
	sawMedia *fs.FS
	provides []string
	needs    []string
}

func (f fake) Manifest() extension.Manifest {
	return extension.Manifest{ID: f.id, Name: "Essai " + f.id, Summary: "Extension d’essai.", Provides: f.provides, Needs: f.needs}
}

func (f fake) Start(env extension.Env) (extension.Running, error) {
	if f.fail {
		return nil, errors.New("échec voulu")
	}
	if f.started != nil {
		*f.started++
	}
	if f.sawMedia != nil {
		*f.sawMedia = env.Media
	}
	if err := os.WriteFile(filepath.Join(env.Data, "état"), []byte("x"), 0o600); err != nil {
		return nil, err
	}
	return fakeRun(f), nil
}

type fakeRun fake

func (r fakeRun) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	_, _ = w.Write([]byte(r.id + " " + req.Method + " " + req.URL.Path))
}
func (r fakeRun) Sections() []extension.Section {
	return []extension.Section{{Title: "Rubrique " + r.id, Path: "liste"}}
}
func (r fakeRun) Close() error {
	if r.closed != nil {
		*r.closed++
	}
	return nil
}

func newServer(t *testing.T, dir string, exts ...extension.Extension) http.Handler {
	t.Helper()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	s := &Server{
		Build:      BuildInfo{Version: "0.2.0"},
		Volume:     OpenInstance(dir, "0.2.0", now),
		Extensions: OpenExtensions(dir, fstest.MapFS{}, exts),
		Started:    now,
		Now:        func() time.Time { return now },
	}
	return s.Handler()
}

func post(t *testing.T, h http.Handler, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// The milestone 2 path with a stand-in extension: empty kernel, install,
// section shown and pages served, restart keeps it, removal then restart
// leaves a working kernel and no data of the extension.
func TestInstallRemoveAndRestart(t *testing.T) {
	dir := t.TempDir()
	started, closed := 0, 0
	ext := fake{id: "essai", started: &started, closed: &closed}

	h := newServer(t, dir, ext)
	body := homeAndList(t, h)
	if !strings.Contains(body, "Aucune extension installée") || strings.Contains(body, `id="sections"`) || !strings.Contains(body, `action="/extensions/essai/install"`) {
		t.Fatal("empty kernel", body)
	}
	if w := get(t, h, "/x/essai/liste"); w.Code != 404 {
		t.Fatal("not installed yet", w.Code)
	}

	w := post(t, h, "/extensions/essai/install", map[string]string{"Origin": "http://example.com", "Sec-Fetch-Site": "same-origin"})
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/parametres/extensions" || started != 1 {
		t.Fatal("install", w.Code, w.Body.String(), started)
	}
	body = homeAndList(t, h)
	if !strings.Contains(body, `<a class="mosaune-tuile" href="/x/essai/liste" data-icone="">Rubrique essai</a>`) || strings.Contains(body, "Aucune extension installée") || !strings.Contains(body, `action="/extensions/essai/remove"`) {
		t.Fatal("section", body)
	}
	if w = get(t, h, "/x/essai/liste"); w.Code != 200 || w.Body.String() != "essai GET /liste" {
		t.Fatal("dispatch", w.Code, w.Body.String())
	}
	if w = post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusSeeOther || started != 1 {
		t.Fatal("second install must change nothing", w.Code, started)
	}

	// Restart: the installed list is read back and the extension restarted.
	h = newServer(t, dir, ext)
	if started != 2 || !strings.Contains(homeAndList(t, h), "Rubrique essai") {
		t.Fatal("restart", started)
	}

	if w = post(t, h, "/extensions/essai/remove", nil); w.Code != http.StatusSeeOther || closed != 1 {
		t.Fatal("remove", w.Code, w.Body.String(), closed)
	}
	if w = get(t, h, "/x/essai/liste"); w.Code != 404 {
		t.Fatal("calls must stop after removal", w.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "extensions", "essai")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("extension data left", err)
	}

	// Restart after removal: plain kernel page, nothing started.
	h = newServer(t, dir, ext)
	if w = get(t, h, "/"); w.Code != 200 || !strings.Contains(homeAndList(t, h), "Aucune extension installée") || started != 2 {
		t.Fatal("kernel after removal", w.Code, started)
	}
	var list installedList
	raw, _ := os.ReadFile(filepath.Join(dir, extensionsFile))
	if json.Unmarshal(raw, &list) != nil || list.Format != 1 || len(list.Installed) != 0 {
		t.Fatal("installed list", string(raw))
	}
}

func TestCrossSiteChangesAreRefused(t *testing.T) {
	dir := t.TempDir()
	h := newServer(t, dir, fake{id: "essai"})
	for _, headers := range []map[string]string{
		{"Origin": "http://autre.example"},
		{"Origin": "null"},
		{"Origin": "null", "Sec-Fetch-Site": "same-origin"},
		{"Origin": "http://example.com", "Sec-Fetch-Site": "cross-site"},
		{"Sec-Fetch-Site": "cross-site"},
		{"Sec-Fetch-Site": "same-site"},
	} {
		if w := post(t, h, "/extensions/essai/install", headers); w.Code != http.StatusForbidden {
			t.Fatal(headers, w.Code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, extensionsFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("refused request changed the volume")
	}
	if w := post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	// The same rule protects the extensions' own forms.
	if w := post(t, h, "/x/essai/liste", map[string]string{"Sec-Fetch-Site": "cross-site"}); w.Code != http.StatusForbidden {
		t.Fatal("extension form", w.Code)
	}
	if w := post(t, h, "/x/essai/liste", map[string]string{"Sec-Fetch-Site": "same-origin"}); w.Code != 200 {
		t.Fatal("extension form", w.Code)
	}
}

func TestUnknownAndFailingExtensions(t *testing.T) {
	dir := t.TempDir()
	h := newServer(t, dir, fake{id: "essai"}, fake{id: "casse", fail: true})
	for _, path := range []string{"/extensions/inconnue/install", "/extensions/inconnue/remove", "/extensions/..%2f/install"} {
		if w := post(t, h, path, nil); w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	if w := post(t, h, "/extensions/casse/install", nil); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "échec voulu") {
		t.Fatal("failing start", w.Code, w.Body.String())
	}
	if body := homeAndList(t, h); !strings.Contains(body, "Démarrage impossible : échec voulu") {
		t.Fatal("problem shown", body)
	}
	// It can still be removed.
	if w := post(t, h, "/extensions/casse/remove", nil); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}

	// An extension recorded by another image but missing here is kept and
	// reported; the kernel page still opens.
	raw := `{"format":1,"installed":[{"id":"essai","installed":"2026-12-11T12:00:00Z"},{"id":"series","installed":"2026-12-11T12:00:00Z"}]}`
	if err := os.WriteFile(filepath.Join(dir, extensionsFile), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	h = newServer(t, dir, fake{id: "essai"})
	body := homeAndList(t, h)
	if !strings.Contains(body, "absente de cette version") || !strings.Contains(body, "Rubrique essai") {
		t.Fatal("missing extension", body)
	}
	if w := post(t, h, "/extensions/essai/remove", nil); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, extensionsFile)); !strings.Contains(string(got), `"series"`) {
		t.Fatal("missing extension dropped from the list", string(got))
	}
}

func TestUnreadableListIsNeverOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, extensionsFile)
	if err := os.WriteFile(path, []byte("{cassé"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newServer(t, dir, fake{id: "essai"})
	if body := homeAndList(t, h); !strings.Contains(body, "extensions.json du volume est illisible") {
		t.Fatal(body)
	}
	if w := post(t, h, "/extensions/essai/install", nil); w.Code != http.StatusConflict {
		t.Fatal(w.Code)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "{cassé" {
		t.Fatal("overwritten")
	}
	var api struct {
		Problem    string           `json:"problem"`
		Extensions []ExtensionState `json:"extensions"`
	}
	if w := get(t, h, "/api/extensions"); json.Unmarshal(w.Body.Bytes(), &api) != nil || api.Problem == "" || len(api.Extensions) != 1 || api.Extensions[0].Installed {
		t.Fatal("api", w.Body.String())
	}
}

func TestExtensionsReceiveMediaReadOnly(t *testing.T) {
	var seen fs.FS
	dir := t.TempDir()
	media := fstest.MapFS{"a.mp4": {}}
	e := OpenExtensions(dir, media, []extension.Extension{fake{id: "essai", sawMedia: &seen}})
	if err := e.Install("essai", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, ok := seen.(fstest.MapFS); !ok {
		t.Fatalf("media given: %T", seen)
	}
	// fs.FS has no write method: an extension cannot write through it.
	if _, ok := seen.(interface {
		Create(string) (*os.File, error)
	}); ok {
		t.Fatal("media writable")
	}
}

// Films needs a player: installing it brings one, the player cannot leave
// while needed, and leaves with Films unless it was installed on purpose.
func TestCapabilities(t *testing.T) {
	dir := t.TempDir()
	user := fake{id: "films", needs: []string{extension.VideoPlayer}}
	player := fake{id: "lecteur", provides: []string{extension.VideoPlayer}}
	h := newServer(t, dir, user, player)
	installed := func() map[string]bool {
		var list installedList
		raw, _ := os.ReadFile(filepath.Join(dir, extensionsFile))
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, e := range list.Installed {
			out[e.ID] = e.Auto
		}
		return out
	}

	if w := post(t, h, "/extensions/films/install", nil); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := installed(); len(got) != 2 || got["films"] || !got["lecteur"] {
		t.Fatal("player installed with Films, marked automatic:", got)
	}
	body := homeAndList(t, h)
	if !strings.Contains(body, "Utilisée par Essai films : installée avec, elle partira en même temps.") || strings.Contains(body, `action="/extensions/lecteur/remove"`) {
		t.Fatal("player shown as removable", body)
	}
	if w := post(t, h, "/extensions/lecteur/remove", nil); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "retirez d’abord Essai films") {
		t.Fatal("player removed while needed", w.Code, w.Body.String())
	}
	if w := get(t, h, "/x/lecteur/x"); w.Code != 200 {
		t.Fatal("player stopped", w.Code)
	}

	// Removing Films takes the automatic player with it.
	if w := post(t, h, "/extensions/films/remove", nil); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := installed(); len(got) != 0 {
		t.Fatal("left installed:", got)
	}
	if w := get(t, h, "/x/lecteur/x"); w.Code != 404 {
		t.Fatal("player still served", w.Code)
	}
	if !strings.Contains(homeAndList(t, h), "Aucune extension installée") {
		t.Fatal("kernel alone")
	}
	if _, err := os.Stat(filepath.Join(dir, "extensions", "lecteur")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("player data left", err)
	}

	// Installed on purpose, it stays; Films brings no second one.
	if w := post(t, h, "/extensions/lecteur/install", nil); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	post(t, h, "/extensions/films/install", nil)
	post(t, h, "/extensions/films/remove", nil)
	if got := installed(); len(got) != 1 || got["lecteur"] {
		t.Fatal("player installed on purpose must stay:", got)
	}
	// Installing explicitly a player brought automatically keeps it too.
	post(t, h, "/extensions/lecteur/remove", nil)
	post(t, h, "/extensions/films/install", nil)
	post(t, h, "/extensions/lecteur/install", nil)
	post(t, h, "/extensions/films/remove", nil)
	if got := installed(); len(got) != 1 || got["lecteur"] {
		t.Fatal("explicit install of an automatic player:", got)
	}
}

// An instance where 0.2.x installed Films gets the player at the first
// start of a version that has one; a complete list is not rewritten.
func TestStartCompletesNeeds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, extensionsFile)
	old := `{"format":1,"installed":[{"id":"films","installed":"2026-12-11T12:00:00Z"}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	exts := []extension.Extension{fake{id: "films", needs: []string{extension.VideoPlayer}}, fake{id: "lecteur", provides: []string{extension.VideoPlayer}}}
	e := OpenExtensions(dir, nil, exts)
	if p, ok := e.Provider(extension.VideoPlayer); !ok || p != "/x/lecteur/" {
		t.Fatal("player not started", p, ok)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"id": "lecteur"`) || !strings.Contains(string(raw), `"auto": true`) {
		t.Fatal(string(raw))
	}
	info, _ := os.Stat(path)
	e.Close()
	e = OpenExtensions(dir, nil, exts)
	defer e.Close()
	if again, _ := os.Stat(path); !again.ModTime().Equal(info.ModTime()) {
		t.Fatal("complete list rewritten")
	}
}

func TestProviderLookup(t *testing.T) {
	e := OpenExtensions(t.TempDir(), nil, []extension.Extension{
		fake{id: "films", needs: []string{extension.VideoPlayer}},
		fake{id: "lecteur", provides: []string{extension.VideoPlayer}},
	})
	if _, ok := e.Provider(extension.VideoPlayer); ok {
		t.Fatal("provider before install")
	}
	if err := e.Install("films", time.Now()); err != nil {
		t.Fatal(err)
	}
	if p, ok := e.Provider(extension.VideoPlayer); !ok || p != "/x/lecteur/" {
		t.Fatal(p, ok)
	}
	if _, ok := e.Provider("autre"); ok {
		t.Fatal("unknown capability")
	}
	// No provider in the image: Films cannot be installed.
	e = OpenExtensions(t.TempDir(), nil, []extension.Extension{fake{id: "films", needs: []string{extension.VideoPlayer}}})
	if err := e.Install("films", time.Now()); err == nil || !strings.Contains(err.Error(), "aucune extension de cette version ne fournit") {
		t.Fatal(err)
	}
	if e.States()[0].Installed {
		t.Fatal("installed without its player")
	}
}

// The shared page files are served under the same strict policy.
func TestKernelWebFiles(t *testing.T) {
	h := newServer(t, t.TempDir())
	for path, kind := range map[string]string{"/noyau/mosaune.js": "text/javascript", "/noyau/theme.css": "text/css"} {
		w := get(t, h, path)
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), kind) || w.Body.Len() == 0 {
			t.Fatal(path, w.Code, w.Header())
		}
		csp := w.Header().Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'none'", "script-src 'self'", "media-src 'self'", "frame-ancestors 'none'"} {
			if !strings.Contains(csp, want) {
				t.Fatal(csp)
			}
		}
		if strings.Contains(csp, "unsafe") {
			t.Fatal(csp)
		}
	}
	if w := get(t, h, "/noyau/absent.js"); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

// slow stands for an extension whose reindex is suspended until the test
// releases it, then writes its index whatever happened meanwhile: the worst
// case, an extension that ignores cancellation.
type slow struct {
	starts    *int
	entered   chan struct{}
	release   chan struct{}
	cancelled chan struct{} // closed when the suspended request sees its cancellation
}

func newSlow() slow {
	return slow{starts: new(int), entered: make(chan struct{}), release: make(chan struct{}), cancelled: make(chan struct{})}
}

func (s slow) Manifest() extension.Manifest {
	return extension.Manifest{ID: "lent", Name: "Lent"}
}

func (s slow) Start(env extension.Env) (extension.Running, error) {
	*s.starts++
	run := &slowRun{slow: s, data: env.Data, gen: *s.starts}
	return run, run.write("démarrage")
}

type slowRun struct {
	slow
	data string
	gen  int
}

func (r *slowRun) write(what string) error {
	return os.WriteFile(filepath.Join(r.data, "index.json"), []byte(fmt.Sprintf("installation %d : %s", r.gen, what)), 0o600)
}

func (r *slowRun) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.entered <- struct{}{}
	select {
	case <-req.Context().Done():
		close(r.cancelled)
		<-r.release
	case <-r.release:
	}
	_ = r.write("réindexation")
}
func (r *slowRun) Sections() []extension.Section { return nil }
func (r *slowRun) Close() error                  { return nil }

// Issue #4: a reindex still in progress when the extension is removed must
// not write into the folder of a new installation. The removal waits for
// it before deleting the data, a reinstallation meanwhile is refused, and
// the other extensions keep answering.
func TestRemovalWaitsForRequestsInProgress(t *testing.T) {
	dir := t.TempDir()
	ext := newSlow()
	e := OpenExtensions(dir, nil, []extension.Extension{ext, fake{id: "autre"}})
	for _, id := range []string{"lent", "autre"} {
		if err := e.Install(id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	mux.Handle("/x/{id}/", e)
	serve := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}

	reindexDone := make(chan struct{})
	go func() { serve(http.MethodPost, "/x/lent/reindex"); close(reindexDone) }()
	<-ext.entered // the reindex is now suspended

	removeDone := make(chan error, 1)
	go func() { removeDone <- e.Remove("lent") }()
	for e.States()[0].Installed { // until the removal is recorded
		runtime.Gosched()
	}

	// While the old reindex is suspended:
	if err := e.Install("lent", time.Now()); !errors.Is(err, ErrRemovalInProgress) {
		close(ext.release)
		<-reindexDone
		raw, _ := os.ReadFile(filepath.Join(dir, "extensions", "lent", "index.json"))
		t.Fatalf("reinstall accepted during the removal (%v); index of the new installation: %q", err, raw)
	}
	removeAgain := e.Remove("lent")
	other := serve(http.MethodGet, "/x/autre/liste")
	gone := serve(http.MethodGet, "/x/lent/")
	if !errors.Is(removeAgain, ErrRemovalInProgress) {
		t.Fatal("second removal during the removal:", removeAgain)
	}
	if other.Code != 200 || gone.Code != 404 {
		t.Fatal("other extension blocked or removed one still served", other.Code, gone.Code)
	}
	<-ext.cancelled // the removal cancels the request in progress
	select {
	case err := <-removeDone:
		t.Fatal("removal ended before the request in progress", err)
	default:
	}
	close(ext.release)
	<-reindexDone
	if err := <-removeDone; err != nil {
		t.Fatal("remove", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "extensions", "lent")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("data of the removed installation left", err)
	}

	// Installed again afterwards: only the new index exists.
	if err := e.Install("lent", time.Now()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "extensions", "lent", "index.json"))
	if err != nil || string(raw) != "installation 2 : démarrage" {
		t.Fatalf("index after reinstall: %q %v", raw, err)
	}
	e.Close()
}

// Kernel shutdown also cancels and awaits the requests in progress.
func TestCloseWaitsForRequestsInProgress(t *testing.T) {
	ext := newSlow()
	e := OpenExtensions(t.TempDir(), nil, []extension.Extension{ext})
	if err := e.Install("lent", time.Now()); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/x/{id}/", e)
	go mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x/lent/", nil))
	<-ext.entered
	closed := make(chan struct{})
	go func() { e.Close(); close(closed) }()
	<-ext.cancelled
	select {
	case <-closed:
		t.Fatal("Close returned before the request ended")
	default:
	}
	close(ext.release)
	<-closed
}

func TestReadOnlyFromMountinfo(t *testing.T) {
	table := `22 1 0:21 / / rw,relatime - overlay overlay rw
30 22 8:1 /srv/data /data rw,relatime - ext4 /dev/sda1 rw
31 22 8:1 /srv/films /media ro,relatime - ext4 /dev/sda1 rw
32 31 8:1 /srv/x /media/sous\040dossier rw,relatime - ext4 /dev/sda1 rw
33 22 8:1 /srv/y /mediatheque rw - ext4 /dev/sda1 rw
34 22 8:1 /srv/z /pile rw - ext4 /dev/sda1 rw
35 22 8:1 /srv/z /pile ro - ext4 /dev/sda1 rw
`
	for path, want := range map[string]bool{
		"/media":                     true,
		"/media/Film (2026)":         true,
		"/media/sous dossier/a":      false,
		"/mediatheque":               false,
		"/data":                      false,
		"/pile":                      true, // stacked: the last mount wins
		"/ailleurs":                  false,
		"/media/sous dossierbis/a.x": true,
	} {
		ro, found := readOnlyFromMountinfo(table, path)
		if !found || ro != want {
			t.Errorf("%s: ro=%v found=%v, want %v", path, ro, found, want)
		}
	}
	if _, found := readOnlyFromMountinfo("", "/media"); found {
		t.Fatal("empty table")
	}
}

func TestOpenMedia(t *testing.T) {
	dir := t.TempDir()
	if st := OpenMedia(""); st.FS != nil || st.Problem == "" {
		t.Fatal(st)
	}
	if st := OpenMedia(filepath.Join(dir, "absent")); st.FS != nil || !strings.Contains(st.Problem, "indisponible") || strings.Contains(st.Problem, dir) {
		t.Fatal(st)
	}
	st := OpenMedia(dir)
	defer st.Close()
	if st.FS == nil || (st.ReadOnly != "oui" && st.ReadOnly != "non" && st.ReadOnly != "inconnu") {
		t.Fatal(st)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatal("OpenMedia wrote to the media folder")
	}
}

// homeAndList is the home page followed by the list of the extensions.
func homeAndList(t *testing.T, h http.Handler) string {
	t.Helper()
	return get(t, h, "/").Body.String() + get(t, h, "/parametres/extensions").Body.String()
}
