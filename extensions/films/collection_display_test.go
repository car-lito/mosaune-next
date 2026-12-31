package films

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"mosaune/internal/extension"
)

const absentsPath = "/collections/auto/tmdb:1/absents"

func absentsForm(revision, state string) url.Values {
	return url.Values{"revision": {revision}, "etat": {state}}
}

func sagaList(t *testing.T, run extension.Running) (page, list string) {
	t.Helper()
	_, page = get(t, run, "/collections/auto/tmdb:1")
	return page, between(page, `<ul id="collection-films"`, `</ul>`)
}

func TestAbsentsHidden(t *testing.T) {
	media, ids := sagaMedia(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	facts := `<li>3 films sur 5</li><li>2001 – 2012</li><li>1 film à venir</li><li>1 film à vérifier</li>`
	shown := func(run extension.Running, revision string) {
		t.Helper()
		page, list := sagaList(t, run)
		contains(t, page, facts, `action="../../collections/auto/tmdb:1/absents"`, `name="revision" value="`+revision+`"`, `value="masques"`, ">Masquer les absents (1)</button>")
		contains(t, list, "/externe/103", "Absent")
	}
	hidden := func(run extension.Running, revision string) {
		t.Helper()
		page, list := sagaList(t, run)
		contains(t, page, facts, `name="revision" value="`+revision+`"`, `value="visibles"`, ">Afficher les absents (1)</button>")
		// To be checked, to come, without a date: still there.
		contains(t, list, "/externe/104", "/externe/105", "/externe/106", ids["Premier"], ids["Second"], ids["Hors liste"])
		lacks(t, page, "/externe/103", "Manquant")
	}
	shown(run, "0")
	for _, form := range []url.Values{{}, {"revision": {"0"}}, {"etat": {"masques"}}, absentsForm("", "masques"), absentsForm("-1", "masques"), absentsForm("0", ""), absentsForm("0", "oui"), {"revision": {"0"}, "etat": {"masques"}, "nom": {"x"}}} {
		if code, _, _ := submit(t, run, absentsPath, form); code != 400 {
			t.Fatal(form, code)
		}
	}
	for path, want := range map[string]int{absentsPath: 409, "/collections/auto/tmdb:77/absents": 404, "/collections/auto/seul/absents": 404} {
		if code, _, _ := submit(t, run, path, absentsForm("4", "masques")); code != want {
			t.Fatal(path, code)
		}
	}
	if _, err := os.Stat(filepath.Join(data, displayFile)); err == nil {
		t.Fatal("a refusal wrote the choices")
	}
	if code, _, to := submit(t, run, absentsPath, absentsForm("0", "masques")); code != 303 || to != "../tmdb:1" {
		t.Fatal(code, to)
	}
	hidden(run, "1")
	// Sent twice: nothing more is written.
	if code, _, _ := submit(t, run, absentsPath, absentsForm("0", "masques")); code != 303 {
		t.Fatal(code)
	}
	hidden(run, "1")
	run, _ = start(t, extension.Env{Media: media, Data: data, Services: player{}})
	hidden(run, "1")

	// The saga hidden, then shown again: the choice stays, and is not that.
	hide := "/collections/auto/tmdb:1/masquer"
	if code, _, _ := submit(t, run, hide, url.Values{"revision": {"0"}}); code != 303 {
		t.Fatal(code)
	}
	if code, _, _ := submit(t, run, absentsPath, absentsForm("1", "visibles")); code != 409 {
		t.Fatal(code)
	}
	if code, _, _ := submit(t, run, "/collections/auto/tmdb:1/afficher", url.Values{"revision": {"1"}}); code != 303 {
		t.Fatal(code)
	}
	hidden(run, "1")

	// The source removed, then back.
	facts0, collections0 := testFacts, testCollections
	testFacts, testCollections = nil, nil
	run, _ = start(t, extension.Env{Media: media, Data: data, Services: player{}})
	if code, _ := get(t, run, "/collections/auto/tmdb:1"); code != 404 {
		t.Fatal(code)
	}
	testFacts, testCollections = facts0, collections0
	run, _ = start(t, extension.Env{Media: media, Data: data, Services: player{}})
	hidden(run, "1")

	// The absent film arrives: it is shown, there is no command any more, and
	// the choice is kept for the next one.
	media["Manquant (2003)/f.mp4"] = &fstest.MapFile{Data: []byte("x")}
	list, _ := Scan(t.Context(), media, defaultLimits)
	for _, f := range list {
		if f.Title == "Manquant" {
			testFacts["films/"+f.ID] = extension.Facts{ID: "tmdb:103", CollectionID: "tmdb:1", Collection: "La Saga", Released: "2003-01-01"}
			testCollections["tmdb:1"].Items[4] = sagaItem("103", "Manquant", "2003-01-01", "/x/films/fiche/"+f.ID, false)
		}
	}
	submit(t, run, "/reindex", url.Values{})
	page, films := sagaList(t, run)
	contains(t, films, "Manquant")
	contains(t, page, "4 films sur 5")
	lacks(t, page, "les absents (", "mosaune-section-tete")
	testCollections["tmdb:1"].Items[4] = sagaItem("107", "Manquant", "2003-01-01", "", false)
	testCollections["tmdb:1"].Items[0] = sagaItem("106", "Sans date", "2004-01-01", "", false)
	page, films = sagaList(t, run)
	contains(t, page, "Afficher les absents (")
	lacks(t, films, "/externe/106")

	if code, _, _ := submit(t, run, absentsPath, absentsForm("0", "visibles")); code != 409 { // an old page
		t.Fatal(code)
	}
	if code, _, _ := submit(t, run, absentsPath, absentsForm("1", "visibles")); code != 303 {
		t.Fatal(code)
	}
	_, films = sagaList(t, run)
	contains(t, films, "/externe/106")
	if code, _, _ := submit(t, run, absentsPath, absentsForm("1", "masques")); code != 409 {
		t.Fatal(code)
	}
}

// Nothing in the library: a sentence says why the page is empty.
func TestAbsentsAllHidden(t *testing.T) {
	media, _ := sagaMedia(t)
	testCollections["tmdb:5"] = extension.Collection{Title: "Lointaine", Complete: true, Items: []extension.CollectionItem{sagaItem("501", "Un", "2001-01-01", "", false), sagaItem("502", "Deux", "2002-01-01", "", false)}}
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	path := "/collections/auto/tmdb:5"
	if code, _, _ := submit(t, run, path+"/absents", absentsForm("0", "masques")); code != 303 {
		t.Fatal(code)
	}
	_, page := get(t, run, path)
	contains(t, page, `id="tous-masques"`, "Afficher les absents (2)")
	lacks(t, page, "/externe/50", "Ajouter des films")
	if code, _, _ := submit(t, run, path+"/absents", absentsForm("1", "visibles")); code != 303 {
		t.Fatal(code)
	}
	_, page = get(t, run, path)
	contains(t, page, "/externe/501", "/externe/502")
	lacks(t, page, "tous-masques")
}

// The same revision sent by many for different collections and states: each
// choice is kept once, none is lost.
func TestAbsentsAtOnce(t *testing.T) {
	media, _ := sagaMedia(t)
	run, data := start(t, extension.Env{Media: media, Services: player{}})
	var wg sync.WaitGroup
	for _, ref := range []string{"tmdb:1", "tmdb:2"} {
		for range 8 {
			wg.Go(func() {
				// The saga 2 may be hidden by then.
				if code := post(t, run, "/collections/auto/"+ref+"/absents", absentsForm("0", "masques")).Code; code != 303 && ref == "tmdb:1" {
					t.Error(ref, code)
				}
			})
		}
	}
	wg.Go(func() { post(t, run, "/collections/auto/tmdb:2/masquer", url.Values{"revision": {"0"}}) })
	wg.Wait()
	raw, _ := os.ReadFile(filepath.Join(data, displayFile))
	s, err := parseDisplay(raw)
	if err != nil || !s.Shared["tmdb:1"].Absent.hidden() || s.Shared["tmdb:1"].Absent.revision() != 1 {
		t.Fatal(err, string(raw))
	}
	for range 8 {
		wg.Go(func() {
			if code := post(t, run, absentsPath, absentsForm("1", "visibles")).Code; code != 303 {
				t.Error(code)
			}
		})
	}
	wg.Wait()
	page, _ := sagaList(t, run)
	contains(t, page, `name="revision" value="2"`, "Masquer les absents (1)")
}

// Choices of display that cannot be read hide no collection and no film.
func TestAbsentsUnreadable(t *testing.T) {
	media, _ := sagaMedia(t)
	for _, raw := range []string{"", "{", "null", `{"format":2,"shared":{}}`, `{"format":1}`, `{"format":1,"shared":{"x":{"absent":{"hidden":true,"revision":1}}}}`, `{"format":1,"shared":{"tmdb:1":{"absent":{"hidden":true,"revision":0}}}}`} {
		data := t.TempDir()
		file := filepath.Join(data, displayFile)
		if err := os.WriteFile(file, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		run, _ := start(t, extension.Env{Media: media, Data: data, Services: player{}})
		if !run.(extension.CollectionOwner).CollectionWanted(extension.KindFilm, "tmdb:1") {
			t.Fatal(raw)
		}
		_, page := get(t, run, "/collections")
		contains(t, page, "tmdb:1", "tmdb:2")
		page, list := sagaList(t, run)
		contains(t, page, `id="absents-illisible"`)
		contains(t, list, "/externe/103")
		lacks(t, page, "les absents (")
		_, page = get(t, run, "/reglages")
		contains(t, page, `id="affichage-illisible"`, `id="auto"`)
		if code, _, _ := submit(t, run, absentsPath, absentsForm("0", "masques")); code != 409 {
			t.Fatal(code)
		}
		// The other choices are still made.
		if code, _, _ := submit(t, run, "/collections/auto/tmdb:1/masquer", url.Values{"revision": {"0"}}); code != 303 {
			t.Fatal(code)
		}
		if now, err := os.ReadFile(file); err != nil || string(now) != raw {
			t.Fatalf("%q written over by %q", raw, now)
		}
	}
	// And the reverse: the hidden collections cannot be read.
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, autoFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	run, _ := start(t, extension.Env{Media: media, Data: data, Services: player{}})
	if code, body, _ := submit(t, run, absentsPath, absentsForm("0", "masques")); code != 409 || !strings.Contains(body, "illisible") {
		t.Fatal(code)
	}
}
