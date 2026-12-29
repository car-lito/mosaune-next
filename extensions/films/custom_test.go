package films

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"mosaune/internal/extension"
)

func post(t *testing.T, h http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	return postWith(t, h, path, form, http.Header{})
}

func postWith(t *testing.T, h http.Handler, path string, form url.Values, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header = header
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func idOf(t *testing.T, media fstest.MapFS, title string) string {
	t.Helper()
	list, _ := Scan(context.Background(), media, defaultLimits)
	for _, f := range list {
		if f.Title == title {
			return f.ID
		}
	}
	t.Fatal("no film", title)
	return ""
}

// A change is shown, sorted, kept across a restart and a reindex, and
// refused when the page was shown before another change.
func TestCustomize(t *testing.T) {
	media := sampleMedia()
	id := idOf(t, media, "film") // "Zorro/film.webm": the folder gives no year
	run, data := start(t, extension.Env{Media: media})

	w := post(t, run, "/fiche/"+id+"/modifier", url.Values{"revision": {"0"}, "titre": {"  Zorro  "}, "tri": {""}, "annee": {"1998"}})
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "../"+id+"?etat=modifie" {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
	_, body := get(t, run, "/fiche/"+id+"?etat=modifie")
	for _, want := range []string{
		// Marked as chosen: the details of a source do not replace them (#17).
		`<h1 id="title" data-mosaune-fiche-titre data-mosaune-personnalise>Zorro</h1>`,
		`<li data-mosaune-fait="annee" data-mosaune-personnalise>1998</li>`,
		`Modifications enregistrées.`,
		`<dt>Dossier</dt><dd>film</dd>`,
		`name="revision" value="1"`,
		`value="1998"`,
		`action="` + id + `/retablir"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	// The list shows and sorts the new title: Zorro is now last.
	_, list := get(t, run, "/bibliotheque")
	if !strings.Contains(list, `<span class="mosaune-carte-titre">Zorro</span><span class="mosaune-carte-annee">1998</span></a></li>`+"\n</ul>") {
		t.Fatal(list)
	}
	// A sort title moves it back to the top.
	w = post(t, run, "/fiche/"+id+"/modifier", url.Values{"revision": {"1"}, "titre": {"Zorro"}, "tri": {"Aaa"}, "annee": {""}})
	if w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, list = get(t, run, "/bibliotheque"); titlesOf(list)[0] != "Zorro" {
		t.Fatal(list)
	}

	// The form shown before the second change is refused, not applied.
	w = post(t, run, "/fiche/"+id+"/modifier", url.Values{"revision": {"1"}, "titre": {"Ancien"}, "tri": {""}, "annee": {""}})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "modifié depuis") || !strings.Contains(w.Body.String(), `href="../../" data-icone="retour" data-mosaune-retour`) {
		t.Fatal(w.Code, w.Body.String())
	}

	// Kept across a restart and a reindex.
	run2, _ := start(t, extension.Env{Media: media, Data: data})
	post(t, run2, "/reindex", nil)
	// The year left empty stays unknown, also over the source's.
	if _, body := get(t, run2, "/fiche/"+id); !strings.Contains(body, `data-mosaune-personnalise>Zorro</h1>`) || !strings.Contains(body, `<dd id="year">inconnue</dd>`) || !strings.Contains(body, `<li data-mosaune-fait="annee" data-mosaune-personnalise hidden></li>`) {
		t.Fatal(body)
	}

	// Restoring needs the current revision too, then removes the change.
	if w := post(t, run2, "/fiche/"+id+"/retablir", url.Values{"revision": {"1"}}); w.Code != http.StatusConflict {
		t.Fatal(w.Code)
	}
	if w := post(t, run2, "/fiche/"+id+"/retablir", url.Values{"revision": {"2"}}); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	_, body = get(t, run2, "/fiche/"+id)
	if !strings.Contains(body, `data-mosaune-fiche-titre>film</h1>`) || strings.Contains(body, "data-mosaune-personnalise") || strings.Contains(body, "retablir") || !strings.Contains(body, `name="revision" value="3"`) {
		t.Fatal(body)
	}
	// A form of before the removal stays refused.
	if w := post(t, run2, "/fiche/"+id+"/modifier", url.Values{"revision": {"2"}, "titre": {"X"}, "tri": {""}, "annee": {""}}); w.Code != http.StatusConflict {
		t.Fatal(w.Code)
	}
}

func TestCustomizeRefusesBadForms(t *testing.T) {
	media := sampleMedia()
	id := idOf(t, media, "Film d'essai")
	run, data := start(t, extension.Env{Media: media})
	ok := url.Values{"revision": {"0"}, "titre": {"Titre"}, "tri": {""}, "annee": {"2026"}}
	with := func(k, v string) url.Values {
		f := url.Values{}
		for a, b := range ok {
			f[a] = b
		}
		f.Set(k, v)
		return f
	}
	for name, form := range map[string]url.Values{
		"empty title":   with("titre", "   "),
		"long title":    with("titre", strings.Repeat("a", 201)),
		"control":       with("titre", "a\x00b"),
		"bad year":      with("annee", "98"),
		"far year":      with("annee", "3000"),
		"bad revision":  with("revision", "x"),
		"unknown field": with("cle", "x"),
		"missing field": {"revision": {"0"}, "titre": {"T"}, "annee": {""}},
		"twice":         {"revision": {"0"}, "titre": {"T", "U"}, "tri": {""}, "annee": {""}},
	} {
		w := post(t, run, "/fiche/"+id+"/modifier", form)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `role="alert"`) {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := post(t, run, "/fiche/inconnu/modifier", ok); w.Code != http.StatusNotFound {
		t.Fatal("unknown film", w.Code)
	}
	if _, err := os.Stat(filepath.Join(data, customFile)); !os.IsNotExist(err) {
		t.Fatal("a refused form wrote", err)
	}
	// Nothing written into the media.
	if _, ok := media[customFile]; ok {
		t.Fatal("media written")
	}
}

// catalog records what Films publishes in the kernel's index.
type catalog struct {
	mu    sync.Mutex
	items []extension.Item
	calls int
}

func (c *catalog) Publish(items []extension.Item) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = items
	c.calls++
}

func (c *catalog) find(id string) (extension.Item, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, it := range c.items {
		if it.ID == id {
			return it, true
		}
	}
	return extension.Item{}, false
}

// Films publishes its films in the kernel's index, as shown: a change of
// title is searched under both titles.
func TestPublishesIndex(t *testing.T) {
	media := sampleMedia()
	cat := &catalog{}
	run, _ := start(t, extension.Env{Media: media, Catalog: cat})
	id := idOf(t, media, "Le Mépris")
	it, ok := cat.find(id)
	if !ok || it.Kind != extension.KindFilm || it.Title != "Le Mépris" || it.Year != 1963 || it.Path != "fiche/"+id || it.Other != nil {
		t.Fatal(it, ok)
	}
	if !extension.ValidItemID(it.ID) {
		t.Fatal("identifier", it.ID)
	}
	if w := post(t, run, "/fiche/"+id+"/modifier", url.Values{"revision": {"0"}, "titre": {"Contempt"}, "tri": {""}, "annee": {"1963"}}); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	it, _ = cat.find(id)
	if it.Title != "Contempt" || len(it.Other) != 1 || it.Other[0] != "Le Mépris" {
		t.Fatal(it)
	}
	if sections := run.(interface{ Sections() []extension.Section }).Sections(); sections[0].Lists != extension.KindFilm {
		t.Fatal(sections)
	}
}

// A film not in the library has its page, filled by the details source.
func TestExternalPage(t *testing.T) {
	run, _ := start(t, extension.Env{Media: sampleMedia(), Services: player{"/x/lecteur/", "/x/tmdb/"}})
	code, body := get(t, run, "/externe/603")
	for _, want := range []string{
		`<script type="module" src="/x/tmdb/fiche.js"></script>`,
		`<div id="fiche-en-ligne" data-mosaune-preparer data-mosaune-fiche-film data-reference="603" data-externe="./" aria-live="polite"></div>`,
		`<a href="../" data-icone="retour" data-mosaune-retour>Films</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if code != 200 || strings.Contains(body, "data-mosaune-lire") || strings.Contains(body, `id="modifier"`) {
		t.Fatal(code, body)
	}
	for _, p := range []string{"/externe/a%2Fb", "/externe/a.b", "/externe/" + strings.Repeat("1", 41)} {
		if code, _ := get(t, run, p); code != 404 {
			t.Fatal(p, code)
		}
	}
	run, _ = start(t, extension.Env{Media: sampleMedia(), Services: player{}})
	if code, body := get(t, run, "/externe/603"); code != 404 || !strings.Contains(body, "Aucune source de fiches") {
		t.Fatal(code, body)
	}
}

// The page of a person, at the address the details source links from the
// cast and from the index of actors; filled by its fiche.js.
func TestPersonPage(t *testing.T) {
	run, _ := start(t, extension.Env{Media: sampleMedia(), Services: player{"/x/lecteur/", "/x/tmdb/"}})
	code, body := get(t, run, "/personne/502")
	for _, want := range []string{
		`<script type="module" src="/x/tmdb/fiche.js"></script>`,
		`<div id="fiche-en-ligne" data-mosaune-preparer data-mosaune-fiche-personne data-reference="502" aria-live="polite"></div>`,
		`data-mosaune-preparation>`,
		`<a href="../" data-icone="retour" data-mosaune-retour>Films</a>`,
		`<div class="mosaune-fiche-suite" data-mosaune-fiche-suite></div>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if code != 200 || strings.Contains(body, "data-mosaune-lire") || strings.Contains(body, "data-mosaune-fiche-film") {
		t.Fatal(code, body)
	}
	// The edit window, filled by the source; its button stays hidden until
	// then.
	for _, want := range []string{
		`popovertarget="modifier" aria-label="Modifier la personne" title="Modifier" data-mosaune-fiche-modifier hidden>`,
		`<div id="modifier" class="mosaune-fenetre mosaune-fenetre-large" popover aria-labelledby="modifier-titre">`,
		`<div class="mosaune-onglets-place" data-mosaune-fiche-onglets></div>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	// Fixed messages after the window; nothing else is echoed.
	if _, body := get(t, run, "/personne/502?etat=enregistre"); !strings.Contains(body, "Modifications enregistrées.") {
		t.Fatal(body)
	}
	if _, body := get(t, run, "/personne/502?probleme=nom"); !strings.Contains(body, "Le nom affiché ne peut pas être vide") {
		t.Fatal(body)
	}
	if _, body := get(t, run, "/personne/502?etat=%3Cb%3E&probleme=x"); strings.Contains(body, "mosaune-alerte") {
		t.Fatal(body)
	}
	for _, p := range []string{"/personne/a%2Fb", "/personne/a.b", "/personne/" + strings.Repeat("1", 41)} {
		if code, _ := get(t, run, p); code != 404 {
			t.Fatal(p, code)
		}
	}
	run, _ = start(t, extension.Env{Media: sampleMedia(), Services: player{}})
	if code, body := get(t, run, "/personne/502"); code != 404 || !strings.Contains(body, "Aucune source de fiches") {
		t.Fatal(code, body)
	}
	// The section offers the actors in the search.
	if s := run.Sections(); len(s) != 2 || len(s[0].Also) != 1 || s[0].Also[0] != (extension.Listed{Kind: extension.KindActor, Title: "Acteurs"}) {
		t.Fatal(s)
	}
}

// The list shows the posters given by the details source; messages after a
// change become notifications.
func TestPostersAndNotifications(t *testing.T) {
	media := sampleMedia()
	id := idOf(t, media, "Le Mépris")
	posterFilm = id
	t.Cleanup(func() { posterFilm = "" })
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	_, list := get(t, run, "/bibliotheque")
	if !strings.Contains(list, `href="fiche/`+id+`"><span class="mosaune-jaquette" data-teinte="`) || !strings.Contains(list, `aria-hidden="true"><img src="/x/tmdb/affiche/w342/a.jpg" alt="" loading="lazy" decoding="async"></span>`) || strings.Count(list, "<img") != 1 {
		t.Fatal(list)
	}
	_, body := get(t, run, "/fiche/"+id+"?etat=enregistre")
	if !strings.Contains(body, `data-mosaune-notification="info" data-mosaune-retirer="etat">Choix enregistré.</p>`) || !strings.Contains(body, `<div class="mosaune-fiche-suite" data-mosaune-fiche-suite></div>`) {
		t.Fatal(body)
	}
	_, body = get(t, run, "/fiche/"+id+"?probleme=conflit")
	if !strings.Contains(body, `data-mosaune-notification="erreur" data-mosaune-retirer="probleme">`) {
		t.Fatal(body)
	}
	if m := New().Manifest(); len(m.Provides) != 3 || m.Provides[0] != extension.FilmPages || m.Provides[1] != extension.PersonPages || m.Provides[2] != extension.CollectionPages {
		t.Fatal(m)
	}
}
