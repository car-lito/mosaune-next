package core

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// shelf is an extension that publishes a few items in the index, and keeps
// its Catalog to publish again later.
type shelf struct {
	id    string
	items []extension.Item
	kept  *extension.Catalog
}

func (s shelf) Manifest() extension.Manifest {
	return extension.Manifest{ID: s.id, Name: "Rayon " + s.id}
}

func (s shelf) Start(env extension.Env) (extension.Running, error) {
	env.Catalog.Publish(s.items)
	if s.kept != nil {
		*s.kept = env.Catalog
	}
	return shelfRun(s), nil
}

type shelfRun shelf

func (r shelfRun) ServeHTTP(w http.ResponseWriter, _ *http.Request) {}
func (r shelfRun) Sections() []extension.Section {
	return []extension.Section{{Title: "Films", Icon: "films", Lists: extension.KindFilm}}
}
func (r shelfRun) Close() error { return nil }

func films(items ...extension.Item) []extension.Item {
	for i := range items {
		items[i].Kind = extension.KindFilm
		if items[i].Path == "" {
			items[i].Path = "fiche/" + items[i].ID
		}
	}
	return items
}

var shelfItems = films(
	extension.Item{ID: "a", Title: "Le Mépris", Year: 1963},
	extension.Item{ID: "b", Title: "Fast X", Year: 2023, Other: []string{"Fast & Furious 10"}},
	extension.Item{ID: "c", Title: "Mépris de classe", Year: 2001},
	extension.Item{ID: "d", Title: "Sans année"},
	extension.Item{ID: "e", Title: "Furieux", Year: 1990},
	// Left out: bad identifier, no title, repeated identifier, bad path.
	extension.Item{ID: "../x", Title: "Mauvais"},
	extension.Item{ID: "f", Title: "  "},
	extension.Item{ID: "a", Title: "Doublon"},
	extension.Item{ID: "g", Title: "Chemin", Path: "fiche/../../x"},
)

func TestCatalogPublishAndWithdraw(t *testing.T) {
	var kept extension.Catalog
	exts := OpenExtensions(t.TempDir(), nil, []extension.Extension{shelf{id: "rayon", items: shelfItems, kept: &kept}})
	if err := exts.Install("rayon", time.Now()); err != nil {
		t.Fatal(err)
	}
	list := exts.Library(extension.KindFilm)
	var titles []string
	for _, e := range list {
		titles = append(titles, e.Title)
	}
	// Sorted by title, the article aside.
	if got := strings.Join(titles, "|"); got != "Fast X|Furieux|Le Mépris|Mépris de classe|Sans année" {
		t.Fatal(got)
	}
	e, ok := exts.Entry("rayon/b")
	if !ok || e.Href != "/x/rayon/fiche/b" || e.Ref != "rayon/b" {
		t.Fatal(e, ok)
	}
	if _, ok := exts.Entry("rayon/g"); ok {
		t.Fatal("bad path kept")
	}
	// Publishing again replaces everything.
	kept.Publish(films(extension.Item{ID: "z", Title: "Seul"}))
	if list := exts.Library(extension.KindFilm); len(list) != 1 || list[0].Ref != "rayon/z" {
		t.Fatal(list)
	}
	// Removed: its items leave the index, and a late call changes nothing.
	if err := exts.Remove("rayon"); err != nil {
		t.Fatal(err)
	}
	kept.Publish(shelfItems)
	if list := exts.Library(extension.KindFilm); len(list) != 0 {
		t.Fatal("items after removal", list)
	}
	exts.Close()
}

func searchIn(t *testing.T, q query) string {
	t.Helper()
	c := newCatalog()
	(&publisher{c: c, ext: "rayon"}).Publish(shelfItems)
	var out []string
	for _, e := range c.search(q) {
		out = append(out, e.ID)
	}
	return strings.Join(out, ",")
}

func TestCatalogSearch(t *testing.T) {
	for _, c := range []struct {
		q    query
		want string
	}{
		{query{Text: "mepris", Order: orderRelevance}, "c,a"},   // starts with the words first, then sorted
		{query{Text: "le mépris", Order: orderRelevance}, "a"},  // every word must be found
		{query{Text: "MÉP", Order: orderRelevance}, "c,a"},      // start of a word, any case or accent
		{query{Text: "furious", Order: orderRelevance}, "b"},    // other titles count
		{query{Text: "fur", Order: orderRelevance}, "e,b"},      // title first
		{query{Text: "pris", Order: orderRelevance}, ""},        // not inside a word
		{query{Order: orderTitle}, "b,e,a,c,d"},                 // everything
		{query{From: 1990, To: 2010, Order: orderTitle}, "e,c"}, // years, unknown left out
		{query{From: 2000, Order: orderRecent}, "b,c"},          // most recent first
		{query{Order: orderOldest}, "a,e,c,b,d"},                // unknown year last
		{query{Kind: "musique", Order: orderTitle}, ""},         // kind
		{query{Text: "fast", Kind: extension.KindFilm, Order: orderRelevance}, "b"},
	} {
		if got := searchIn(t, c.q); got != c.want {
			t.Errorf("%+v: %q, want %q", c.q, got, c.want)
		}
	}
}

func TestSearchPage(t *testing.T) {
	dir := t.TempDir()
	h := newServer(t, dir, shelf{id: "rayon", items: shelfItems})
	post(t, h, "/extensions/rayon/install", nil)
	h = newServer(t, dir, shelf{id: "rayon", items: shelfItems})

	w := get(t, h, "/recherche")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Tapez un titre") || strings.Contains(w.Body.String(), `id="resultats"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	body := get(t, h, "/recherche?q=m%C3%A9pris&type=film&de=1950&a=2000&tri=titre").Body.String()
	for _, want := range []string{
		`1 résultat(s) pour « mépris »`,
		`<li><a class="mosaune-carte" href="/x/rayon/fiche/a"><span class="mosaune-jaquette" data-teinte="`,
		`<span class="mosaune-carte-titre">Le Mépris</span><span class="mosaune-carte-annee">1963</span></a></li>`,
		// Active filters, each removable alone.
		`<a class="mosaune-filtre" href="/recherche?a=2000&amp;de=1950&amp;q=m%C3%A9pris&amp;tri=titre" title="Retirer ce filtre">Films`,
		`<a class="mosaune-filtre" href="/recherche?q=m%C3%A9pris&amp;tri=titre&amp;type=film" title="Retirer ce filtre">1950 – 2000`,
		`>Tri : titre<`,
		`popovertarget="filtres">Filtre</button>`,
		`<option value="film" selected>Films</option>`,
		`<input type="hidden" name="q" value="mépris">`,
		`id="filtre-de" name="de" value="1950"`,
		`<option value="titre" selected>Titre</option>`,
		// The side bar keeps the text and the filters.
		`<input type="hidden" name="type" value="film">`,
		`<input type="hidden" name="de" value="1950">`,
		`placeholder="Rechercher dans Films"`,
		`name="q" value="mépris"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	// Values that cannot be used are ignored, and said so.
	body = get(t, h, "/recherche?q=fast&de=12&tri=hasard&type=musique").Body.String()
	for _, want := range []string{"Année de début invalide", "Tri inconnu", "Aucune rubrique installée ne liste ce type", "1 résultat(s)", "Fast X"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if body = get(t, h, "/recherche?q=introuvable").Body.String(); !strings.Contains(body, "Aucun résultat pour « introuvable »") {
		t.Fatal(body)
	}
	if body = get(t, h, "/recherche?q="+strings.Repeat("a", 201)).Body.String(); !strings.Contains(body, "trop long") {
		t.Fatal(body)
	}
}
