package films

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"mosaune/internal/extension"
)

// Synthetic media: names only, no real catalogue.
func sampleMedia() fstest.MapFS {
	mod := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	file := func(n int) *fstest.MapFile { return &fstest.MapFile{Data: make([]byte, n), ModTime: mod} }
	return fstest.MapFS{
		"Film d'essai (2026).mp4":             file(10),
		"Le Mépris (1963).mkv":                file(20),
		"Blade.Runner.2049.2017.1080p.mkv":    file(30),
		"Zorro/film.webm":                     file(5),
		"Autre Titre (2001)/video.mp4":        file(5),
		"Autre Titre (2001)/sample.mp4":       file(1),
		"notes.txt":                           file(1),
		".cache/caché (2020).mp4":             file(1),
		"@eaDir/vignette (2020).mp4":          file(1),
		"Courts/Été (2019)/Été (2019).MOV":    file(7),
		"Courts/Un Avion - bande-annonce.mp4": file(1),
	}
}

func titles(list []Film) []string {
	var out []string
	for _, f := range list {
		out = append(out, f.Title)
	}
	return out
}

func TestScanIndexesAndSortsFilms(t *testing.T) {
	list, err := Scan(context.Background(), sampleMedia(), defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	want := "Autre Titre|Blade Runner 2049|Été|film|Film d'essai|Le Mépris"
	if got := strings.Join(titles(list), "|"); got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
	byTitle := map[string]Film{}
	for _, f := range list {
		byTitle[f.Title] = f
	}
	cases := map[string]int{"Autre Titre": 2001, "Blade Runner 2049": 2017, "Été": 2019, "Film d'essai": 2026, "Le Mépris": 1963, "film": 0}
	for title, year := range cases {
		if byTitle[title].Year != year {
			t.Errorf("%s: year %d, want %d", title, byTitle[title].Year, year)
		}
	}
	if f := byTitle["Autre Titre"]; f.Path != "Autre Titre (2001)/video.mp4" || f.Size != 5 || len(f.ID) != 16 {
		t.Fatalf("%+v", f)
	}
}

func TestSortKey(t *testing.T) {
	for in, want := range map[string]string{"Le Mépris": "mepris", "L'Âge d'or": "age d'or", "The Thing": "thing", "Les": "les", "Été": "ete"} {
		if got := SortKey(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestScanLimits(t *testing.T) {
	list, err := Scan(context.Background(), sampleMedia(), Limits{MaxEntries: 1000, MaxDepth: 12, MaxFilms: 2})
	if err != ErrLimit || len(list) != 2 {
		t.Fatal(err, len(list))
	}
	list, err = Scan(context.Background(), sampleMedia(), Limits{MaxEntries: 1000, MaxDepth: 1, MaxFilms: 100})
	if err != nil || strings.Contains(strings.Join(titles(list), "|"), "Été") {
		t.Fatal("depth", err, titles(list))
	}
}

func start(t testing.TB, media extension.Env) (extension.Running, string) {
	t.Helper()
	if media.Data == "" {
		media.Data = t.TempDir()
	}
	media.Log = log.New(io.Discard, "", 0)
	run, err := New().Start(media)
	if err != nil {
		t.Fatal(err)
	}
	return run, media.Data
}

func get(t testing.TB, h http.Handler, path string) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w.Code, w.Body.String()
}

func TestPages(t *testing.T) {
	run, data := start(t, extension.Env{Media: sampleMedia()})
	if s := run.Sections(); len(s) != 2 || s[0].Title != "Films" || s[1].Path != "reglages" || s[1].Kind != extension.SectionSettings {
		t.Fatal(s)
	}
	code, body := get(t, run, "/bibliotheque")
	if code != 200 || !strings.Contains(body, "6 film(s)") || !strings.Contains(body, `<span class="mosaune-carte-titre">Film d&#39;essai</span><span class="mosaune-carte-annee">2026</span>`) {
		t.Fatal(code, body)
	}
	// Only the theme's tokens, never a style of its own.
	if strings.Contains(body, "<style") || strings.Contains(body, "style=") || !strings.Contains(body, `href="/noyau/theme.css"`) {
		t.Fatal("raw page must not fix a style")
	}
	list, _ := Scan(context.Background(), sampleMedia(), defaultLimits)
	code, body = get(t, run, "/fiche/"+list[0].ID)
	if code != 200 || !strings.Contains(body, `<h1 id="title" data-mosaune-fiche-titre>Autre Titre</h1>`) || !strings.Contains(body, "Autre Titre (2001)/video.mp4") {
		t.Fatal(code, body)
	}
	if code, _ = get(t, run, "/fiche/inconnu"); code != 404 {
		t.Fatal(code)
	}
	if _, err := os.Stat(filepath.Join(data, indexFile)); err != nil {
		t.Fatal("index not saved", err)
	}
	w := httptest.NewRecorder()
	run.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/reindex", nil))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "bibliotheque" {
		t.Fatal(w.Code, w.Header())
	}
}

// Without media, the last saved index is shown with the reason; with
// neither, the page says so instead of an empty result.
func TestMissingMedia(t *testing.T) {
	_, data := start(t, extension.Env{Media: sampleMedia()})
	run, _ := start(t, extension.Env{Data: data})
	if _, body := get(t, run, "/bibliotheque"); !strings.Contains(body, "Aucun dossier médias") || !strings.Contains(body, "Dernier index") || !strings.Contains(body, "6 film(s)") {
		t.Fatal(body)
	}
	run, _ = start(t, extension.Env{})
	if _, body := get(t, run, "/bibliotheque"); !strings.Contains(body, "Aucun dossier médias") || !strings.Contains(body, "Aucun film trouvé") {
		t.Fatal(body)
	}
}

// The media folder is only read: a scan of a real folder leaves it as it was.
func TestScanDoesNotWriteMedia(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Essai (2026)"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Essai (2026)", "essai.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	run, _ := start(t, extension.Env{Media: os.DirFS(dir)})
	if _, body := get(t, run, "/bibliotheque"); !strings.Contains(body, `<span class="mosaune-carte-titre">Essai</span><span class="mosaune-carte-annee">2026</span>`) {
		t.Fatal(body)
	}
	if after := snapshot(t, dir); after != before {
		t.Fatalf("media changed:\n%s\n%s", before, after)
	}
}

type player struct{ prefix, details string }

func (p player) Provider(c string) (string, bool) {
	switch c {
	case extension.VideoPlayer, extension.VideoQueue:
		return p.prefix, p.prefix != ""
	case extension.FilmDetails:
		return p.details, p.details != ""
	}
	return "", false
}

func (player) Navigation() []extension.NavEntry {
	return []extension.NavEntry{{Title: "Films", Href: "/x/films/", Icon: "films", Lists: extension.KindFilm}}
}

func (player) Library(string) []extension.Entry     { return nil }
func (player) Entry(string) (extension.Entry, bool) { return extension.Entry{}, false }
func (player) Sources() []extension.Source          { return nil }

// Image gives a poster to one film only.
func (player) CommitEntry(string, string, func() error) error { return extension.ErrEntryChanged }

// facts and suggested stand for a details source.
func (p player) Facts(context.Context, string) map[string]extension.Facts { return testFacts }
func (p player) Suggest(context.Context, string, int) []extension.Result  { return testSuggested }
func (p player) Lists(context.Context, string) []extension.List           { return testLists }

func (p player) Collections(_ context.Context, _ string, ids []string) map[string]extension.Collection {
	out := map[string]extension.Collection{}
	for _, id := range ids {
		if c, ok := testCollections[id]; ok {
			c.Overview, c.Backdrop = "", ""
			out[id] = c
		}
	}
	return out
}
func (p player) Collection(_ context.Context, _, id string) (extension.Collection, bool) {
	c, ok := testCollections[id]
	return c, ok
}
func (player) CollectionWanted(string, string) bool  { panic("asked by a source only") }
func (player) CollectionTitle(string, string) string { panic("asked by a source only") }

func (player) CollectionPictures(_ context.Context, _, id string) (extension.CollectionPictures, error) {
	testPictureCalls.Add(1)
	p, ok := testPictures[id]
	if !ok {
		return p, extension.ErrNoPictures
	}
	return p, nil
}
func (player) CollectionPicture(_, id, name string, wide bool) string {
	if _, ok := testPictures[id]; !ok {
		return ""
	}
	if wide {
		return "/x/tmdb/affiche/w780/" + name
	}
	return "/x/tmdb/affiche/w342/" + name
}

var (
	testCollections  map[string]extension.Collection
	testPictures     map[string]extension.CollectionPictures
	testPictureCalls atomic.Int64
	testLists        []extension.List
	testFacts        map[string]extension.Facts
	testSuggested    []extension.Result
)

// Portraits: a person has one when their number is even.
func (player) Portraits(_ context.Context, people []string) map[string]string {
	out := map[string]string{}
	for _, p := range people {
		if p != "" && (p[len(p)-1]-'0')%2 == 0 {
			out[p] = "/x/tmdb/affiche/w185/" + p + ".jpg"
		}
	}
	return out
}

func (player) Backdrop(_ context.Context, ref string) string {
	if ref == "" {
		return ""
	}
	return "/x/tmdb/affiche/fond/" + ref
}
func (player) Image(_ context.Context, ref string) string {
	if strings.HasSuffix(ref, "/"+posterFilm) {
		return "/x/tmdb/affiche/w342/a.jpg"
	}
	return ""
}

var posterFilm string

// The online details appear only with a provider; the local page is the
// same with or without it.
func TestOnlineDetails(t *testing.T) {
	media := fstest.MapFS{"Tom & Jerry (2024)/f.mp4": {Data: []byte("x")}}
	list, _ := Scan(context.Background(), media, defaultLimits)
	id := list[0].ID

	run, _ := start(t, extension.Env{Media: media, Services: player{prefix: "/x/lecteur/"}})
	if _, body := get(t, run, "/fiche/"+id); strings.Contains(body, "data-mosaune-fiche-film") || strings.Contains(body, "fiche.js") || strings.Contains(body, "data-mosaune-prepar") {
		t.Fatal("online details without a provider", body)
	}
	run, _ = start(t, extension.Env{Media: media, Services: player{"/x/lecteur/", "/x/tmdb/"}})
	_, body := get(t, run, "/fiche/"+id)
	for _, want := range []string{
		`<script type="module" src="/x/tmdb/fiche.js"></script>`,
		// The kernel's waiting mark holds the line of the subtitle.
		`<main id="contenu" class="mosaune-contenu" data-mosaune-preparation>`, `data-mosaune-preparer data-mosaune-fiche-film`,
		`<div id="fiche-en-ligne" data-mosaune-preparer data-mosaune-fiche-film data-element="films/` + id + `" data-externe="../externe/" aria-live="polite"></div>`,
		`<div class="mosaune-onglets-place" data-mosaune-fiche-onglets></div>`,
		`<section class="mosaune-onglet" id="onglet-info" data-nom-onglet="Info">`,
		`<dd id="year">2024</dd>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
}

// The detail page offers Lire only with a player; the file is served with
// ranges, from the index only.
func TestPlayback(t *testing.T) {
	media := fstest.MapFS{"Essai (2026)/Essai (2026).mp4": {Data: []byte("0123456789abcdef"), ModTime: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}}
	list, _ := Scan(context.Background(), media, defaultLimits)
	id := list[0].ID

	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	if _, body := get(t, run, "/fiche/"+id); strings.Contains(body, "data-mosaune-lire") || !strings.Contains(body, "Aucun lecteur vidéo") {
		t.Fatal("Lire without a player", body)
	}

	run, _ = start(t, extension.Env{Media: media, Services: player{prefix: "/x/lecteur/"}})
	_, body := get(t, run, "/fiche/"+id)
	for _, want := range []string{
		`<script type="module" src="/x/lecteur/lecteur.js"></script>`,
		`<script type="module" src="/noyau/mosaune.js"></script>`,
		`id="lire" class="mosaune-rond-lecture" data-icone="lecture" data-mosaune-lire data-src="../fichier/` + id + `" data-titre="Essai (2026)" data-type="video/mp4" aria-label="Lire" title="Lire"></button>`,
		`<button type="button" class="mosaune-fiche-affiche" data-mosaune-lire data-src="../fichier/` + id + `" data-titre="Essai (2026)" data-type="video/mp4" aria-label="Lire Essai">`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}

	r := httptest.NewRequest(http.MethodGet, "/fichier/"+id, nil)
	r.Header.Set("Range", "bytes=4-7")
	w := httptest.NewRecorder()
	run.ServeHTTP(w, r)
	if w.Code != http.StatusPartialContent || w.Body.String() != "4567" || w.Header().Get("Content-Type") != "video/mp4" || w.Header().Get("Content-Range") != "bytes 4-7/16" {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
	if code, body := get(t, run, "/fichier/"+id); code != 200 || body != "0123456789abcdef" {
		t.Fatal(code, body)
	}
	for _, p := range []string{"/fichier/inconnu", "/fichier/..%2f..%2fetc%2fpasswd", "/fichier/"} {
		if code, _ := get(t, run, p); code != 404 {
			t.Fatal(p, code)
		}
	}
	// A file gone since indexing answers 404, not an error page.
	delete(media, "Essai (2026)/Essai (2026).mp4")
	if code, _ := get(t, run, "/fichier/"+id); code != 404 {
		t.Fatal("removed file", code)
	}
}

// A reindex whose request is cancelled (the kernel is removing Films) stops
// without writing its index nor changing what the page shows.
func TestCancelledReindexWritesNothing(t *testing.T) {
	run, data := start(t, extension.Env{Media: sampleMedia()})
	if err := os.Remove(filepath.Join(data, indexFile)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := httptest.NewRecorder()
	run.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/reindex", nil).WithContext(ctx))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal(w.Code)
	}
	if _, err := os.Stat(filepath.Join(data, indexFile)); !os.IsNotExist(err) {
		t.Fatal("cancelled reindex wrote its index", err)
	}
	if entries, _ := os.ReadDir(data); len(entries) != 1 || entries[0].Name() != addedFile {
		t.Fatal("cancelled reindex left files", entries)
	}
	if _, body := get(t, run, "/bibliotheque"); !strings.Contains(body, "6 film(s)") {
		t.Fatal(body)
	}
	if _, err := Scan(ctx, sampleMedia(), defaultLimits); err != context.Canceled {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString(p + " " + info.ModTime().String() + "\n")
		return nil
	})
	return b.String()
}
