package films

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"mosaune/internal/extension"
)

const sagaPath = "/collections/auto/tmdb:1"

// textsForm is the form as the page shows it, with what is typed over it.
func textsForm(t *testing.T, run extension.Running, typed map[string]string) url.Values {
	t.Helper()
	_, page := get(t, run, sagaPath)
	form := between(page, `<form id="textes"`, `</form>`)
	v := url.Values{"revision": {between(form, `name="revision" value="`, `"`)}}
	for _, n := range textNames {
		seen := unescape(between(form, `name="`+n+`-vu" value="`, `"`))
		v[n], v[n+"-vu"], v[n+"-repris"] = []string{seen}, []string{seen}, []string{""}
	}
	for n, s := range typed {
		v.Set(n, s)
	}
	return v
}

func unescape(s string) string {
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&#34;", `"`, "&#39;", "'", "&#10;", "\n", "&amp;", "&").Replace(s)
}

func saveTexts(t *testing.T, run extension.Running, want int, typed map[string]string) string {
	t.Helper()
	code, body, to := submit(t, run, sagaPath+"/textes", textsForm(t, run, typed))
	if code != want || (want == 303 && to != "../tmdb:1?etat=textes") {
		t.Fatalf("%d %s for %v\n%s", code, to, typed, between(body, `role="alert"`, "</p>"))
	}
	return body
}

// sendImage sends the form of a picture: a choice, a file, or both.
func sendImage(t *testing.T, run extension.Running, kind, revision, choice string, file []byte, extra ...string) (int, string) {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	_ = m.WriteField("revision", revision)
	if choice != "" {
		_ = m.WriteField("image", choice)
	}
	for _, x := range extra {
		_ = m.WriteField(x, "x")
	}
	w, _ := m.CreateFormFile("fichier", "a.png")
	_, _ = w.Write(file)
	_ = m.Close()
	req := httptest.NewRequest("POST", sagaPath+"/"+kind, &b)
	req.Header.Set("Content-Type", m.FormDataContentType())
	rec := httptest.NewRecorder()
	run.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func mustImage(t *testing.T, run extension.Running, kind, revision, choice string, file []byte) {
	t.Helper()
	if code, body := sendImage(t, run, kind, revision, choice, file); code != 303 {
		t.Fatalf("%s %s %q: %d %s", kind, revision, choice, code, between(body, `role="alert"`, "</p>"))
	}
}

func offerPictures(t *testing.T) {
	t.Helper()
	o := func(n string) extension.CollectionPicture {
		return extension.CollectionPicture{Name: n, Image: "/x/tmdb/affiche/w185/" + n, Label: "Image " + n}
	}
	testPictures = map[string]extension.CollectionPictures{"tmdb:1": {Posters: []extension.CollectionPicture{o("p1.jpg"), o("p2.jpg")}, Backdrops: []extension.CollectionPicture{o("b1.jpg")}, Note: "Une note."}}
	testPictureCalls.Store(0)
	t.Cleanup(func() { testPictures = nil })
}

func display1(t *testing.T, data string) collectionDisplay {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(data, displayFile))
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseDisplay(raw)
	if err != nil {
		t.Fatal(err, string(raw))
	}
	return s.Shared["tmdb:1"]
}

// Only what the user changed is kept; the rest follows the source.
func TestAutoTexts(t *testing.T) {
	media, ids := sagaMedia(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	source := func(title, overview string) {
		c := testCollections["tmdb:1"]
		c.Title, c.Overview, c.Source = title, overview, "TMDB"
		testCollections["tmdb:1"] = c
	}
	source("La Saga", "Une description.")
	page := func() string { _, p := get(t, run, sagaPath); return p }
	contains(t, page(), "Elle suit TMDB")
	lacks(t, page(), "Sur TMDB :", "textes-origine")

	saveTexts(t, run, 303, nil) // nothing changed: nothing written
	if _, err := os.Stat(filepath.Join(data, displayFile)); err == nil {
		t.Fatal("written without a change")
	}
	saveTexts(t, run, 303, map[string]string{"titre": "  Zèbres  ", "tri": "Aaa"})
	contains(t, page(), `<h1 id="title">Zèbres</h1>`, "Sur TMDB : La Saga", "Elle suit TMDB", "Une description.")
	if d := display1(t, data); d.Texts.Title != "Zèbres" || d.Texts.SortTitle != "Aaa" || d.Texts.Overview != nil || d.Texts.Revision != 1 {
		t.Fatalf("%+v", d.Texts)
	}
	// The source changes both: the choice stays, the other text follows.
	source("La Saga (nouveau nom)", "Une autre.")
	contains(t, page(), `<h1 id="title">Zèbres</h1>`, "Sur TMDB : La Saga (nouveau nom)", "Une autre.")
	// Everywhere: tab with its order, library, settings.
	_, body := get(t, run, "/collections")
	contains(t, body, ">Zèbres</span>")
	_, body = get(t, run, "/bibliotheque?collection=tmdb:1")
	contains(t, body, "Collection : Zèbres")
	for _, old := range []string{"La Saga", "Zèbres"} { // addresses by name
		_, body = get(t, run, "/bibliotheque?collection="+url.QueryEscape(old))
		contains(t, body, ids["Premier"])
	}
	if title := run.(extension.CollectionNamer).CollectionTitle(extension.KindFilm, "tmdb:1"); title != "Zèbres" {
		t.Fatal(title)
	}

	// An empty description is a choice, kept whatever the source says.
	saveTexts(t, run, 303, map[string]string{"description": ""})
	source("La Saga", "Encore une autre.")
	lacks(t, page(), `id="collection-description"`)
	contains(t, page(), "ne montrer aucune description")
	if d := display1(t, data); d.Texts.Overview == nil || *d.Texts.Overview != "" {
		t.Fatalf("%+v", d.Texts)
	}
	// The text of the source typed again: it is followed again.
	saveTexts(t, run, 303, map[string]string{"description": "Encore une autre."})
	source("La Saga", "La dernière.")
	contains(t, page(), "La dernière.", "Elle suit TMDB")

	// Hidden, then shown; the source removed, then back; restarted.
	submit(t, run, sagaPath+"/masquer", url.Values{"revision": {"0"}})
	_, body = get(t, run, "/reglages")
	contains(t, body, "<strong>Zèbres</strong>")
	contains(t, page(), `<h1 id="title">Zèbres</h1>`)
	if code, _, _ := submit(t, run, sagaPath+"/textes", url.Values{"revision": {"3"}, "titre": {"X"}, "tri": {""}, "description": {""}, "titre-vu": {""}, "tri-vu": {""}, "description-vu": {""}, "titre-repris": {""}, "tri-repris": {""}, "description-repris": {""}}); code != 409 {
		t.Fatal(code)
	}
	submit(t, run, sagaPath+"/afficher", url.Values{"revision": {"1"}})
	facts, collections := testFacts, testCollections
	testFacts, testCollections = nil, nil
	run, _ = start(t, extension.Env{Media: media, Data: data, Services: player{}})
	testFacts, testCollections = facts, collections
	contains(t, page(), `<h1 id="title">Zèbres</h1>`)

	code, _, to := submit(t, run, sagaPath+"/textes-origine", url.Values{"revision": {"1"}})
	if code != 409 {
		t.Fatal(code)
	}
	rev := fmt.Sprint(display1(t, data).Texts.Revision)
	if code, _, to = submit(t, run, sagaPath+"/textes-origine", url.Values{"revision": {rev}}); code != 303 || to != "../tmdb:1?etat=textes" {
		t.Fatal(code, to)
	}
	contains(t, page(), `<h1 id="title">La Saga</h1>`, "La dernière.")
	lacks(t, page(), "textes-origine")
	// A page from before is refused, even back to the first state.
	if code, _, _ = submit(t, run, sagaPath+"/textes", url.Values{"revision": {"0"}, "titre": {"X"}, "tri": {""}, "description": {""}, "titre-vu": {"La Saga"}, "tri-vu": {""}, "description-vu": {""}, "titre-repris": {""}, "tri-repris": {""}, "description-repris": {""}}); code != 409 {
		t.Fatal(code)
	}
}

func TestAutoTextsRefused(t *testing.T) {
	media, _ := sagaMedia(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	for _, typed := range []map[string]string{{"titre": " "}, {"titre": strings.Repeat("a", 201)}, {"tri": strings.Repeat("a", 201)}, {"description": strings.Repeat("a", 5001)}, {"titre-repris": "2"}, {"autre": "x"}, {"revision": "x"}} {
		saveTexts(t, run, 400, typed)
	}
	short := textsForm(t, run, nil)
	short.Del("tri-vu")
	if code, _, _ := submit(t, run, sagaPath+"/textes", short); code != 400 {
		t.Fatal(code)
	}
	if _, err := os.Stat(filepath.Join(data, displayFile)); err == nil {
		t.Fatal("a refusal wrote")
	}
	// Two pages open: the second keeps what was typed and shows the other.
	mine := textsForm(t, run, map[string]string{"titre": "Le mien", "description": "Ma description"})
	saveTexts(t, run, 303, map[string]string{"titre": "Le leur"})
	code, body, _ := submit(t, run, sagaPath+"/textes", mine)
	if code != 409 {
		t.Fatal(code)
	}
	contains(t, body, `value="Le mien"`, "Ma description</textarea>", "Enregistré entre-temps", "Le leur", "Votre saisie est gardée", `name="revision" value="1"`)
	// Typed before the source changed: also shown, never written unseen.
	form := textsForm(t, run, map[string]string{"description": "À moi"})
	c := testCollections["tmdb:1"]
	c.Overview = "Changée par la source."
	testCollections["tmdb:1"] = c
	if code, body, _ = submit(t, run, sagaPath+"/textes", form); code != 409 {
		t.Fatal(code)
	}
	contains(t, body, "Changée par la source.", "À moi")
	saveTexts(t, run, 303, map[string]string{"description": "À moi"})
	// Taken back by a draft (repris): the text of the first page is a choice.
	form = textsForm(t, run, map[string]string{"titre": "Vu", "titre-vu": "Vu", "titre-repris": "1"})
	if code, _, _ = submit(t, run, sagaPath+"/textes", form); code != 409 {
		t.Fatal(code)
	}
}

// Without an answer of the source, an empty description stays a choice.
func TestAutoTextsUnknownSource(t *testing.T) {
	media, _ := sagaMedia(t)
	delete(testCollections, "tmdb:1")
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	saveTexts(t, run, 303, map[string]string{"description": "Un texte"})
	saveTexts(t, run, 303, map[string]string{"description": ""})
	if d := display1(t, data); d.Texts.Overview == nil {
		t.Fatal("the choice is lost")
	}
}

// The source has the same text as the user, or none: what the user chose stays.
func TestAutoTextsStayChosen(t *testing.T) {
	media, _ := sagaMedia(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	source := func(title, overview string) {
		c := testCollections["tmdb:1"]
		c.Title, c.Overview = title, overview
		testCollections["tmdb:1"] = c
	}
	source("La Saga", "")
	saveTexts(t, run, 303, map[string]string{"description": "Mon résumé", "tri": "Alpha"})
	saveTexts(t, run, 303, map[string]string{"description": ""})
	source("Alpha", "Une nouvelle description")
	_, page := get(t, run, sagaPath)
	lacks(t, page, "Une nouvelle description")
	contains(t, page, "ne montrer aucune description")
	// Each of the other texts saved alone.
	saveTexts(t, run, 303, map[string]string{"description": "Seulement ce texte"})
	saveTexts(t, run, 303, map[string]string{"titre": "Bêta"})
	saveTexts(t, run, 303, map[string]string{"titre": "Alpha"}) // that of the source again
	if d := display1(t, data).Texts; d.SortTitle != "Alpha" || d.Title != "" || d.Overview == nil {
		t.Fatalf("%+v", d)
	}
	source("Gamma", "")
	if d := display1(t, data).Texts; d.SortTitle != "Alpha" {
		t.Fatalf("%+v", d)
	}
	saveTexts(t, run, 303, map[string]string{"tri": ""}) // emptied: sorted like the title
	if d := display1(t, data).Texts; d.SortTitle != "" {
		t.Fatalf("%+v", d)
	}
}

// Without the answer of the source, its title is the one it gave to the films.
func TestAutoTitleOfSource(t *testing.T) {
	media, _ := sagaMedia(t)
	delete(testCollections, "tmdb:1")
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	_, page := get(t, run, sagaPath)
	theirs := between(page, "<h1 id=\"title\">", "</h1>")
	saveTexts(t, run, 303, map[string]string{"titre": "Mon titre"})
	_, page = get(t, run, sagaPath)
	contains(t, page, "À l’origine : "+theirs)
	lacks(t, page, "À l’origine : Mon titre")
	submit(t, run, sagaPath+"/masquer", url.Values{"revision": {"0"}})
	raw, _ := os.ReadFile(filepath.Join(data, "collections-auto.json"))
	contains(t, string(raw), theirs)
	lacks(t, string(raw), "Mon titre")
}

// A picture changed meanwhile: the page of the refusal says so in its own tab
// only, with the revision to confirm.
func TestAutoPictureClash(t *testing.T) {
	media, _ := sagaMedia(t)
	offerPictures(t)
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	for kind, choice := range map[string]string{"affiche": "source:p1.jpg", "fond": "source:b1.jpg"} {
		mustImage(t, run, kind, "0", "", asPNG(t, halves(90, 120, true)))
		_, page := get(t, run, sagaPath)
		lacks(t, page, "data-mosaune-conflit")
		contains(t, page, `data-mosaune-choix-image="" data-mosaune-revision="1"`)
		for _, file := range [][]byte{nil, asPNG(t, halves(80, 120, false))} {
			code, page := sendImage(t, run, kind, "0", choice, file)
			form := between(page, `<form id="choix-`+kind+`"`, ">")
			if code != 409 || !strings.Contains(form, `data-mosaune-revision="1" data-mosaune-conflit`) || strings.Count(page, "data-mosaune-conflit") != 1 {
				t.Fatal(kind, code, form)
			}
		}
		mustImage(t, run, kind, "1", choice, nil)
		_, page = get(t, run, sagaPath)
		contains(t, page, `data-mosaune-choix-image="`+choice+`" data-mosaune-revision="2"`)
		mustImage(t, run, kind, "2", "auto", nil)
	}
	if _, page := sendImage(t, run, "affiche", "3", "source:inconnue.jpg", nil); strings.Contains(page, "data-mosaune-conflit") {
		t.Fatal("not a clash")
	}
}

func TestAutoPictures(t *testing.T) {
	media, ids := sagaMedia(t)
	offerPictures(t)
	posterFilm = ids["Second"]
	t.Cleanup(func() { posterFilm = "" })
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	cover := func() string {
		_, p := get(t, run, sagaPath)
		return between(p, `<div class="mosaune-fiche-affiche">`, `</div>`)
	}
	behind := func() string {
		_, p := get(t, run, sagaPath)
		return between(p, `<div class="mosaune-fiche-fond"`, `</div>`)
	}
	contains(t, cover(), "w342/s.jpg")
	lacks(t, cover(), "data-mosaune-repli")
	get(t, run, "/collections")
	get(t, run, "/reglages")
	if n := testPictureCalls.Load(); n != 0 {
		t.Fatalf("%d lists asked by the pages", n)
	}
	_, list := get(t, run, sagaPath+"/images/affiche")
	contains(t, list, `value="auto" checked><img src="/x/tmdb/affiche/w342/s.jpg"`, "Automatique", `value="source:p2.jpg"`, `value="film:`+ids["Second"]+`"`, "Une note.")
	_, list = get(t, run, sagaPath+"/images/fond")
	contains(t, list, `value="auto" checked><img src="/x/tmdb/affiche/w780/f.jpg"`, `value="source:b1.jpg"`, `value="film:`+ids["Premier"]+`"`)
	lacks(t, list, "p1.jpg")
	for path, want := range map[string]int{"/images/logo": 404, "/image/x.jpg": 404, "/affiche": 303, "/textes": 303, "/textes-origine": 303} {
		if code, _ := get(t, run, sagaPath+path); code != want {
			t.Fatal(path, code)
		}
	}

	// Offered by the source.
	for _, bad := range []struct {
		revision, choice string
		want             int
	}{{"0", "", 400}, {"0", "envoyee", 400}, {"0", "film:x", 400}, {"0", "film:0000000000000000", 409}, {"0", "film:" + ids["Ailleurs"], 409}, {"0", "source:inconnue.jpg", 409}, {"3", "source:p1.jpg", 409}, {"x", "auto", 400}} {
		if code, _ := sendImage(t, run, "affiche", bad.revision, bad.choice, nil); code != bad.want {
			t.Fatal(bad, code)
		}
	}
	if code, _ := sendImage(t, run, "affiche", "0", "auto", nil, "nom"); code != 400 {
		t.Fatal(code)
	}
	mustImage(t, run, "affiche", "0", "source:p1.jpg", nil)
	contains(t, cover(), `w342/p1.jpg`, `data-mosaune-repli="/x/tmdb/affiche/w342/s.jpg"`)
	mustImage(t, run, "affiche", "0", "source:p1.jpg", nil) // the same: nothing to do
	_, body := get(t, run, "/collections")
	contains(t, body, `w342/p1.jpg`)
	// It is a choice: the source changing its own does nothing, nor no longer
	// offering it.
	c := testCollections["tmdb:1"]
	c.Image = "/x/tmdb/affiche/w342/nouvelle.jpg"
	testCollections["tmdb:1"] = c
	offered := testPictures["tmdb:1"]
	testPictures["tmdb:1"] = extension.CollectionPictures{}
	contains(t, cover(), `w342/p1.jpg`)
	mustImage(t, run, "affiche", "1", "auto", nil)
	contains(t, cover(), `w342/nouvelle.jpg`) // automatic: it follows
	testPictures["tmdb:1"] = offered

	// A film.
	mustImage(t, run, "affiche", "2", "film:"+ids["Second"], nil)
	contains(t, cover(), `w342/a.jpg`)
	mustImage(t, run, "fond", "0", "film:"+ids["Premier"], nil)
	contains(t, behind(), "/x/tmdb/affiche/fond/films/"+ids["Premier"])
	// Gone: the automatic one, said so, and the choice is kept.
	posterFilm = ""
	contains(t, cover(), `w342/nouvelle.jpg`)
	_, page := get(t, run, sagaPath)
	contains(t, page, "mosaune-si-repli\" data-montre")
	if d := display1(t, data); d.Poster.Film != ids["Second"] {
		t.Fatalf("%+v", d.Poster)
	}
	posterFilm = ids["Second"]
	contains(t, cover(), `w342/a.jpg`)

	// A file: a file goes before a choice.
	mustImage(t, run, "affiche", "3", "auto", asPNG(t, halves(90, 120, true)))
	file := display1(t, data).Poster.File
	contains(t, cover(), "/x/films"+sagaPath+"/image/"+file)
	rec := httptest.NewRecorder()
	run.ServeHTTP(rec, httptest.NewRequest("GET", sagaPath+"/image/"+file, nil))
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/") {
		t.Fatal(rec.Code)
	}
	if code, _ := get(t, run, "/collections/auto/tmdb:2/image/"+file); code != 404 {
		t.Fatal(code)
	}
	folder := filepath.Join(data, filepath.FromSlash(autoPicturesDir))
	files := func() int { f, _ := os.ReadDir(folder); return len(f) }
	for _, bad := range [][]byte{[]byte("texte"), hugePNG(20000, 20000)} {
		if code, _ := sendImage(t, run, "affiche", "4", "", bad); code != 400 {
			t.Fatal(code)
		}
	}
	if code, _ := sendImage(t, run, "affiche", "3", "", asPNG(t, halves(9, 12, true))); code != 409 || files() != 1 {
		t.Fatal(code, files())
	}
	mustImage(t, run, "affiche", "4", "", asPNG(t, halves(80, 120, false)))
	if now := display1(t, data).Poster.File; now == file || files() != 1 {
		t.Fatal("the picture replaced stays", files())
	}

	// Restarted: what an interruption left goes, what is used stays.
	stray := filepath.Join(folder, pictureOwner("tmdb:1")+"-0123456789abcdef.jpg")
	_ = os.WriteFile(stray, []byte("x"), 0o600)
	run, _ = start(t, extension.Env{Media: media, Data: data, Services: player{}})
	if files() != 1 {
		t.Fatal(files())
	}
	mustImage(t, run, "affiche", "5", "auto", nil)
	if files() != 0 {
		t.Fatal("picture left")
	}
	// The source removed: the choice stays.
	if d := display1(t, data); d.Backdrop.Film != ids["Premier"] || d.Poster.own() != (autoPicture{}) || d.Poster.Revision != 6 {
		t.Fatalf("%+v %+v", d.Poster, d.Backdrop)
	}
}

// Each choice has its revision; none loses another, also all at once.
func TestAutoChoicesTogether(t *testing.T) {
	media, _ := sagaMedia(t)
	offerPictures(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	texts := textsForm(t, run, map[string]string{"titre": "À moi"})
	picture := asPNG(t, halves(90, 120, true))
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { post(t, run, sagaPath+"/textes", texts) })
		wg.Go(func() { post(t, run, absentsPath, absentsForm("0", "masques")) })
		wg.Go(func() { sendImage(t, run, "affiche", "0", "", picture) })
		wg.Go(func() { sendImage(t, run, "fond", "0", "source:b1.jpg", nil) })
		wg.Go(func() { get(t, run, sagaPath) })
	}
	wg.Wait()
	d := display1(t, data)
	if d.Texts.own().Title != "À moi" || d.Texts.Revision != 1 || !d.Absent.hidden() || d.Absent.Revision != 1 || d.Poster.own().File == "" || d.Poster.Revision != 1 || d.Backdrop.own().Offered != "b1.jpg" || d.Backdrop.Revision != 1 {
		raw, _ := json.Marshal(d)
		t.Fatal(string(raw))
	}
	if f, _ := os.ReadDir(filepath.Join(data, filepath.FromSlash(autoPicturesDir))); len(f) != 1 {
		t.Fatalf("%d pictures", len(f))
	}
}

// Unreadable choices: the source is shown, no picture is removed, nothing is
// written over.
func TestAutoCustomUnreadable(t *testing.T) {
	media, _ := sagaMedia(t)
	file := pictureOwner("tmdb:1") + "-0123456789abcdef.jpg"
	for _, block := range []string{
		`"absent":{"revision":2}`, `"absent":{"hidden":null,"revision":2}`, `"absent":null`, ``,
		`"texts":{"title":" a","revision":1}`, `"texts":{"title":"a"}`, `"texts":{"overview":3,"revision":1}`,
		`"poster":{"film":"x","revision":1}`, `"poster":{"file":"../../cle.json","revision":1}`, `"poster":{"file":"0000000000000000-0123456789abcdef.jpg","revision":1}`,
		`"poster":{"file":"` + file + `","offered":"a.jpg","revision":1}`, `"backdrop":{"offered":"a.jpg"}`,
	} {
		data := t.TempDir()
		folder := filepath.Join(data, filepath.FromSlash(autoPicturesDir))
		_ = os.MkdirAll(folder, 0o700)
		_ = os.WriteFile(filepath.Join(folder, file), []byte("x"), 0o600)
		raw := `{"format":1,"shared":{"tmdb:1":{` + block + `}}}`
		_ = os.WriteFile(filepath.Join(data, displayFile), []byte(raw), 0o600)
		run, _ := start(t, extension.Env{Media: media, Data: data, Services: player{}})
		_, page := get(t, run, sagaPath)
		contains(t, page, "La Saga : Intégrale", "est illisible", `id="masquer"`)
		lacks(t, page, `id="textes"`, `id="choix-affiche"`)
		if code, _ := sendImage(t, run, "affiche", "1", "auto", nil); code != 409 && code != 303 {
			t.Fatal(block, code)
		}
		if code, _ := sendImage(t, run, "affiche", "0", "", asPNG(t, halves(9, 12, true))); code != 409 {
			t.Fatal(block, code)
		}
		if f, _ := os.ReadDir(folder); len(f) != 1 {
			t.Fatal(block, "picture removed or left")
		}
		if now, _ := os.ReadFile(filepath.Join(data, displayFile)); string(now) != raw {
			t.Fatal(block, string(now))
		}
	}
	// A cover alone, without a choice for the absent films, is readable.
	data := t.TempDir()
	_ = os.WriteFile(filepath.Join(data, displayFile), []byte(`{"format":1,"shared":{"tmdb:1":{"poster":{"offered":"p1.jpg","revision":1}}}}`), 0o600)
	run, _ := start(t, extension.Env{Media: media, Data: data, Services: player{}})
	_, page := get(t, run, sagaPath)
	contains(t, page, `id="textes"`, "Masquer les absents (1)")
}

// A film moved keeps its place in the choices.
func TestAutoPictureFollowsFilm(t *testing.T) {
	media, ids := sagaMedia(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	mustImage(t, run, "fond", "0", "film:"+ids["Second"], nil)
	r := run.(*running)
	if err := r.followDisplay(map[string]string{ids["Second"]: ids["Premier"], "autre": "x"}); err != nil {
		t.Fatal(err)
	}
	if d := display1(t, data); d.Backdrop.Film != ids["Premier"] || d.Backdrop.Revision != 2 {
		t.Fatalf("%+v", d.Backdrop)
	}
	before := maps.Clone(r.display.saved.Shared)
	name := filepath.Join(data, displayFile)
	_ = os.Rename(name, name+".x")
	_ = os.MkdirAll(filepath.Join(name, "x"), 0o700)
	if err := r.followDisplay(map[string]string{ids["Premier"]: ids["Second"]}); err == nil || !maps.Equal(before, r.display.saved.Shared) {
		t.Fatal("changed without being written", err)
	}
}
