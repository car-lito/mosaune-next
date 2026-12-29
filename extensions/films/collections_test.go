package films

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"mosaune/internal/extension"
)

func sagaItem(id, title, released, local string, unsure bool) extension.CollectionItem {
	r := extension.Result{ID: "tmdb:" + id, Title: title, Kind: extension.KindFilm, Released: released, Href: "/x/films/externe/" + id, Local: local, InLibrary: local != ""}
	r.Year = yearOf(released)
	return extension.CollectionItem{Result: r, Unsure: unsure}
}

// sagaMedia: three films of the saga 1 (one of them twice), one of the saga
// 2, which has the same name, and one alone.
func sagaMedia(t *testing.T) (fstest.MapFS, map[string]string) {
	t.Helper()
	media, ids := fstest.MapFS{}, map[string]string{}
	for _, n := range []string{"Premier (2001)", "Premier bis (2001)", "Second (2005)", "Hors liste (2009)", "Seul (2010)", "Ailleurs (2011)", "Peut-être (2012)"} {
		media[n+"/f.mp4"] = &fstest.MapFile{Data: []byte("x")}
	}
	list, err := Scan(t.Context(), media, defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range list {
		ids[f.Title] = f.ID
	}
	in := func(id, saga, name, released string) extension.Facts {
		return extension.Facts{ID: "tmdb:" + id, CollectionID: saga, Collection: name, Released: released}
	}
	testFacts = map[string]extension.Facts{
		"films/" + ids["Premier"]:     in("101", "tmdb:1", "La Saga", "2001-05-01"),
		"films/" + ids["Premier bis"]: in("101", "tmdb:1", "La Saga", "2001-05-01"),
		"films/" + ids["Second"]:      in("102", "tmdb:1", "La Saga", "2005-05-01"),
		"films/" + ids["Hors liste"]:  in("109", "tmdb:1", "La Saga", "2009-05-01"),
		"films/" + ids["Seul"]:        in("201", "tmdb:2", "La Saga", "2010-05-01"),
		"films/" + ids["Ailleurs"]:    {ID: "tmdb:301"},
	}
	testCollections = map[string]extension.Collection{"tmdb:1": {Title: "La Saga : Intégrale", Overview: "Une <b>description</b>.", Image: "/x/tmdb/affiche/w342/s.jpg", Backdrop: "/x/tmdb/affiche/w780/f.jpg", Complete: true,
		Items: []extension.CollectionItem{
			sagaItem("106", "Sans date", "", "", false),
			sagaItem("105", "Futur", "2190-04-01", "", false),
			sagaItem("102", "Second", "2005-05-01", "/x/films/fiche/"+ids["Second"], false),
			sagaItem("104", "Peut-être", "2012-01-01", "", true),
			sagaItem("103", "Manquant", "2003-01-01", "", false),
			sagaItem("101", "Premier", "2001-05-01", "/x/films/fiche/"+ids["Premier"], false),
		}}}
	t.Cleanup(func() { testFacts, testCollections = nil, nil })
	return media, ids
}

func submit(t *testing.T, run extension.Running, path string, form url.Values) (int, string, string) {
	t.Helper()
	w := post(t, run, path, form)
	return w.Code, w.Body.String(), w.Header().Get("Location")
}

func contains(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Fatalf("missing %s in\n%s", w, body)
		}
	}
}

func lacks(t *testing.T, body string, unwanted ...string) {
	t.Helper()
	for _, w := range unwanted {
		if strings.Contains(body, w) {
			t.Fatalf("unwanted %s in\n%s", w, body)
		}
	}
}

func between(body, from, to string) string {
	_, rest, _ := strings.Cut(body, from)
	out, _, _ := strings.Cut(rest, to)
	return out
}

func TestCollectionPages(t *testing.T) {
	media, ids := sagaMedia(t)
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	_, body := get(t, run, "/collections")
	// Two files of one film count once; the film not listed is added; to
	// come and without a date are not in the total.
	contains(t, body, `<li><a href="collections" aria-current="page">Collections</a></li>`,
		`Vos sagas <small class="mosaune-discret">1</small>`, `Un seul film <small class="mosaune-discret">1</small>`,
		`href="collections/auto/tmdb:1"`, `<img src="/x/tmdb/affiche/w342/s.jpg"`, `>La Saga : Intégrale</span><span class="mosaune-carte-annee">3 films sur 5</span>`,
		`href="collections/auto/tmdb:2"`, `>La Saga</span><span class="mosaune-carte-annee">1 film</span>`)
	for _, p := range []string{"/", "/bibliotheque"} {
		_, body := get(t, run, p)
		contains(t, body, `<li><a href="collections">Collections</a></li>`)
	}

	code, body := get(t, run, "/collections/auto/tmdb:1")
	if code != 200 {
		t.Fatal(code)
	}
	contains(t, body, `<li>3 films sur 5</li><li>2001 – 2012</li><li>1 film à venir</li><li>1 film à vérifier</li>`, `Une &lt;b&gt;description&lt;/b&gt;.`,
		`<img src="/x/tmdb/affiche/w780/f.jpg" alt="">`, `href="../../bibliotheque?collection=tmdb%3A1"`)
	list := between(body, `<ul id="collection-films"`, `</ul>`)
	at := -1
	for _, want := range []string{
		`<li class="mosaune-suggestion" data-present><a class="mosaune-carte" href="../../fiche/` + ids["Premier"] + `">`,
		`<li class="mosaune-suggestion" data-absent><a class="mosaune-carte" href="/x/films/externe/103">`,
		`href="../../fiche/` + ids["Second"], `href="../../fiche/` + ids["Hors liste"],
		`<li class="mosaune-suggestion"><a class="mosaune-carte" href="/x/films/externe/104">`,
		`href="/x/films/externe/105"`, `>1er avril 2190</span><span class="mosaune-suggestion-etat">À venir</span>`,
		`href="/x/films/externe/106"`, `>Date inconnue</span></a>`,
	} {
		i := strings.Index(list, want)
		if i <= at {
			t.Fatalf("%s at %d after %d in\n%s", want, i, at, list)
		}
		at = i
	}
	if strings.Count(list, "Absent") != 1 || strings.Count(list, "<li") != 7 {
		t.Fatal(list)
	}
	// Without an answer of the source: what the films say, and no total.
	_, body = get(t, run, "/collections/auto/tmdb:2")
	contains(t, body, `<li>1 film</li><li>2010</li>`)
	lacks(t, body, "Absent", " sur ")
	for path, want := range map[string]int{"/collections/auto/tmdb:3": 404, "/collections/auto/seul": 404, "/collections/auto/tmdb:3/masquer": 303} {
		if code, body := get(t, run, path); code != want || strings.Contains(body, "Masquer cette") {
			t.Fatal(path, code)
		}
	}
}

// The user's title, year and so order go before those of the source.
func TestCollectionKeepsCustom(t *testing.T) {
	media, ids := sagaMedia(t)
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	if code, body, _ := submit(t, run, "/fiche/"+ids["Second"]+"/modifier", url.Values{"revision": {"0"}, "titre": {"Mon second"}, "tri": {""}, "annee": {"1999"}}); code != 303 {
		t.Fatal(body)
	}
	_, body := get(t, run, "/collections/auto/tmdb:1")
	list := between(body, `<ul id="collection-films"`, `</ul>`)
	if a, b := strings.Index(list, "Mon second"), strings.Index(list, ids["Premier"]); a < 0 || a > b {
		t.Fatal(list)
	}
	contains(t, body, "<li>1999 – 2012</li>")
}

func TestCollectionFilter(t *testing.T) {
	media, ids := sagaMedia(t)
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	_, body := get(t, run, "/bibliotheque?collection=tmdb:2")
	contains(t, body, `<option value="tmdb:1" data-nombre="4">La Saga (4)</option>`, `<option value="tmdb:2" data-nombre="1" selected>La Saga (1)</option>`, "Collection : La Saga", ids["Seul"])
	if list := between(body, `<ul id="films"`, `</ul>`); strings.Count(list, "<li>") != 1 {
		t.Fatal(list)
	}
	// An address of an earlier version, by name.
	_, body = get(t, run, "/bibliotheque?collection=La+Saga")
	contains(t, body, `selected>La Saga (`)
	lacks(t, body, `value="La Saga"`)
}

func TestHiddenCollections(t *testing.T) {
	media, ids := sagaMedia(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	wanted := func(r extension.Running, id string) bool {
		return r.(extension.CollectionOwner).CollectionWanted(extension.KindFilm, id)
	}
	if !wanted(run, "tmdb:1") || !wanted(run, "tmdb:9") || run.(extension.CollectionOwner).CollectionWanted("musique", "tmdb:1") {
		t.Fatal("wanted")
	}
	hide := "/collections/auto/tmdb:1/masquer"
	for _, form := range []url.Values{{}, {"revision": {"x"}}, {"revision": {"-1"}}, {"revision": {"0"}, "nom": {"Autre"}}} {
		if code, body, _ := submit(t, run, hide, form); code != 400 || !strings.Contains(body, errForm.Error()) || !strings.Contains(body, `href="../../../fiche/`) {
			t.Fatal(form, code)
		}
	}
	if code, _, _ := submit(t, run, hide, url.Values{"revision": {"3"}}); code != 409 {
		t.Fatal(code)
	}
	if code, _, _ := submit(t, run, "/collections/auto/tmdb:77/masquer", url.Values{"revision": {"0"}}); code != 404 {
		t.Fatal(code)
	}
	if _, err := os.Stat(filepath.Join(data, autoFile)); err == nil {
		t.Fatal("a refusal wrote the choices")
	}
	if code, _, to := submit(t, run, hide, url.Values{"revision": {"0"}}); code != 303 || to != "../../../collections?etat=masquee" {
		t.Fatal(code, to)
	}
	if code, _, _ := submit(t, run, hide, url.Values{"revision": {"0"}}); code != 409 { // sent twice
		t.Fatal(code)
	}
	gone := func(run extension.Running) {
		t.Helper()
		if wanted(run, "tmdb:1") || !wanted(run, "tmdb:2") {
			t.Fatal("wanted")
		}
		_, body := get(t, run, "/collections")
		lacks(t, body, "tmdb:1")
		_, body = get(t, run, "/bibliotheque")
		lacks(t, body, "tmdb:1")
		_, body = get(t, run, "/bibliotheque?collection=tmdb:1")
		contains(t, body, "masquée ou inconnue")
		code, body := get(t, run, "/collections/auto/tmdb:1")
		contains(t, body, `data-etat="masquee"`, `action="../../collections/auto/tmdb:1/afficher"`, `<input type="hidden" name="revision" value="1">`, "La Saga : Intégrale")
		if code != 200 {
			t.Fatal(code)
		}
	}
	gone(run)
	_, body := get(t, run, "/reglages")
	contains(t, body, "<strong>La Saga : Intégrale</strong><small class=\"mosaune-discret\">3 films dans la bibliothèque</small>", `action="reglages/afficher"`, `aria-checked="true"`)

	// After a restart, a new scan, more films, then none at all.
	run, _ = start(t, extension.Env{Media: media, Data: data, Services: player{}})
	gone(run)
	media["Encore (2015)/f.mp4"] = &fstest.MapFile{Data: []byte("x")}
	list, _ := Scan(t.Context(), media, defaultLimits)
	for _, f := range list {
		if f.Title == "Encore" {
			testFacts["films/"+f.ID] = extension.Facts{ID: "tmdb:110", CollectionID: "tmdb:1", Collection: "La Saga"}
		}
	}
	submit(t, run, "/reindex", url.Values{})
	gone(run)
	_, body = get(t, run, "/reglages")
	contains(t, body, "4 films dans la bibliothèque")
	facts := testFacts
	testFacts = nil
	testCollections = nil
	_, body = get(t, run, "/reglages")
	contains(t, body, "Aucun film dans la bibliothèque", "La Saga : Intégrale")
	testFacts = facts
	gone(run)

	// Shown again, from the settings.
	for _, form := range []url.Values{{"revision": {"1"}}, {"revision": {"1"}, "collection": {"../x"}}} {
		if code, body, _ := submit(t, run, "/reglages/afficher", form); code != 400 || !strings.Contains(body, `action="../reglages/afficher"`) {
			t.Fatal(code, body)
		}
	}
	if code, _, _ := submit(t, run, "/reglages/afficher", url.Values{"revision": {"0"}, "collection": {"tmdb:1"}}); code != 409 {
		t.Fatal(code)
	}
	if code, _, to := submit(t, run, "/reglages/afficher", url.Values{"revision": {"1"}, "collection": {"tmdb:1"}}); code != 303 || to != "../reglages?etat=affichee" {
		t.Fatal(code, to)
	}
	_, body = get(t, run, "/collections/auto/tmdb:1")
	contains(t, body, ids["Premier"], `<input type="hidden" name="revision" value="2">`)
	// A form older than that is refused; its own page shows it too.
	if code, _, _ := submit(t, run, hide, url.Values{"revision": {"0"}}); code != 409 {
		t.Fatal(code)
	}
	if code, _, _ := submit(t, run, hide, url.Values{"revision": {"2"}}); code != 303 {
		t.Fatal(code)
	}
	if code, _, to := submit(t, run, "/collections/auto/tmdb:1/afficher", url.Values{"revision": {"3"}}); code != 303 || to != "../tmdb:1?etat=affichee" {
		t.Fatal(code, to)
	}
}

func TestCollectionsOff(t *testing.T) {
	media, _ := sagaMedia(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	if code, _, _ := submit(t, run, "/collections/auto/tmdb:2/masquer", url.Values{"revision": {"0"}}); code != 303 {
		t.Fatal(code)
	}
	for _, form := range []url.Values{{"revision": {"0"}}, {"revision": {"0"}, "etat": {""}}, {"revision": {"0"}, "etat": {"oui"}}} {
		if code, _, _ := submit(t, run, "/reglages/collections", form); code != 400 {
			t.Fatal(form, code)
		}
	}
	off := url.Values{"revision": {"0"}, "etat": {"desactivees"}}
	if code, _, to := submit(t, run, "/reglages/collections", off); code != 303 || to != "../reglages?etat=desactivees" {
		t.Fatal(code, to)
	}
	if code, _, _ := submit(t, run, "/reglages/collections", off); code != 409 {
		t.Fatal(code)
	}
	run, _ = start(t, extension.Env{Media: media, Data: data, Services: player{}})
	if run.(extension.CollectionOwner).CollectionWanted(extension.KindFilm, "tmdb:1") {
		t.Fatal("wanted")
	}
	for _, p := range []string{"/", "/bibliotheque"} {
		_, body := get(t, run, p)
		contains(t, body, `href="collections"`) // the user's
		lacks(t, body, "La Saga")
	}
	_, body := get(t, run, "/collections/auto/tmdb:1")
	contains(t, body, `data-etat="desactivees"`)
	_, body = get(t, run, "/reglages")
	contains(t, body, `aria-checked="false"`, `name="etat" value="activees"`, "La Saga") // the choices stay
	if code, _, _ := submit(t, run, "/reglages/collections", url.Values{"revision": {"1"}, "etat": {"activees"}}); code != 303 {
		t.Fatal(code)
	}
	_, body = get(t, run, "/collections")
	contains(t, body, "tmdb:1")
	lacks(t, body, "tmdb:2")
}

// slowCollection holds the first reading of a collection until next is closed.
type slowCollection struct {
	player
	once          *sync.Once
	entered, next chan struct{}
}

func (s slowCollection) Collection(ctx context.Context, kind, id string) (extension.Collection, bool) {
	s.once.Do(func() {
		close(s.entered)
		<-s.next
	})
	return s.player.Collection(ctx, kind, id)
}

// Turned off, or off then on again, while a collection is being hidden: the
// request is refused and the choices stay as they are.
func TestHidingWhileSwitched(t *testing.T) {
	for _, states := range [][]string{{"desactivees"}, {"desactivees", "activees"}} {
		media, _ := sagaMedia(t)
		svc := slowCollection{player{}, new(sync.Once), make(chan struct{}), make(chan struct{})}
		run, data := start(t, extension.Env{Media: media, Services: svc})
		done := make(chan int, 1)
		go func() {
			code, _, _ := submit(t, run, "/collections/auto/tmdb:1/masquer", url.Values{"revision": {"0"}})
			done <- code
		}()
		<-svc.entered
		for i, state := range states {
			if code, _, _ := submit(t, run, "/reglages/collections", url.Values{"revision": {strconv.Itoa(i)}, "etat": {state}}); code != 303 {
				t.Fatal(state, code)
			}
		}
		before, _ := os.ReadFile(filepath.Join(data, autoFile))
		close(svc.next)
		code := <-done
		after, _ := os.ReadFile(filepath.Join(data, autoFile))
		if code != 409 || string(after) != string(before) {
			t.Fatal(states, code, string(after))
		}
	}
}

// A file that cannot be read is never written over, and hides everything:
// what was hidden must not come back.
func TestCollectionChoicesUnreadable(t *testing.T) {
	media, _ := sagaMedia(t)
	for _, raw := range []string{"", "{", "null", `{"format":2,"enabled":true}`, `{"format":1}`, `{"format":1,"enabled":null}`, `{"format":1,"enabled":true,"hidden":{"x":{"name":"X","revision":1}}}`, `{"format":1,"enabled":true,"hidden":{"tmdb:1":null}}`} {
		data := t.TempDir()
		file := filepath.Join(data, autoFile)
		if err := os.WriteFile(file, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		run, _ := start(t, extension.Env{Media: media, Data: data, Services: player{}})
		if run.(extension.CollectionOwner).CollectionWanted(extension.KindFilm, "tmdb:1") {
			t.Fatal(raw)
		}
		_, body := get(t, run, "/collections")
		contains(t, body, "est illisible")
		lacks(t, body, "La Saga")
		_, body = get(t, run, "/reglages")
		contains(t, body, `id="illisible"`)
		lacks(t, body, "mosaune-interrupteur\"")
		_, body = get(t, run, "/collections/auto/tmdb:1")
		contains(t, body, `data-etat="illisible"`)
		for path, form := range map[string]url.Values{"/reglages/collections": {"revision": {"0"}, "etat": {"desactivees"}}, "/reglages/afficher": {"revision": {"0"}, "collection": {"tmdb:1"}}, "/collections/auto/tmdb:1/masquer": {"revision": {"0"}}, "/collections/auto/tmdb:1/afficher": {"revision": {"0"}}} {
			if code, _, _ := submit(t, run, path, form); code != 409 {
				t.Fatal(path, code)
			}
		}
		if now, err := os.ReadFile(file); err != nil || string(now) != raw {
			t.Fatalf("%q written over by %q", raw, now)
		}
	}
}
