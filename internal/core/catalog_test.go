package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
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
		{query{Text: "mepris", Order: orderRelevance}, "c,a"},                   // starts with the words first, then sorted
		{query{Text: "le mépris", Order: orderRelevance}, "a"},                  // every word must be found
		{query{Text: "MÉP", Order: orderRelevance}, "c,a"},                      // start of a word, any case or accent
		{query{Text: "furious", Order: orderRelevance}, "b"},                    // other titles count
		{query{Text: "fur", Order: orderRelevance}, "e,b"},                      // title first
		{query{Text: "pris", Order: orderRelevance}, ""},                        // not inside a word
		{query{Order: orderTitle}, "b,e,a,c,d"},                                 // everything
		{query{From: 1990, To: 2010, Order: orderTitle}, "e,c"},                 // years, unknown left out
		{query{From: 2000, Order: orderRecent}, "b,c"},                          // most recent first
		{query{Order: orderOldest}, "a,e,c,b,d"},                                // unknown year last
		{query{Kinds: map[string]bool{"musique": true}, Order: orderTitle}, ""}, // kind
		{query{Text: "fast", Kinds: map[string]bool{extension.KindFilm: true}, Order: orderRelevance}, "b"},
	} {
		if got := searchIn(t, c.q); got != c.want {
			t.Errorf("%+v: %q, want %q", c.q, got, c.want)
		}
	}
}

// shelfRun as an online source and an illustrator, for the search tests.
type onlineShelf struct{ shelf }

func (s onlineShelf) Start(env extension.Env) (extension.Running, error) {
	env.Catalog.Publish(s.items)
	return onlineRun{shelfRun(s.shelf)}, nil
}

type onlineRun struct{ shelfRun }

func (onlineRun) SearchName() string { return "En ligne" }
func (onlineRun) Search(ctx context.Context, text string, limit int) ([]extension.Result, error) {
	if text == "panne" {
		return nil, errors.New("source en panne")
	}
	if text == "lent" {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if text == "fast x" {
		return []extension.Result{
			// The film of the library, under the source's own title.
			{Title: "Fast & Furious X", Year: 2023, Kind: extension.KindFilm, Href: "/x/rayon/fiche/b", InLibrary: true, Image: "/x/rayon/autre.jpg"},
			// Another film with the same title as the one of the library.
			{Title: "Fast X", Year: 1977, Kind: extension.KindFilm, Href: "/x/rayon/externe/77"},
			{Title: "Fast X", Year: 1977, Kind: extension.KindFilm, Href: "/x/rayon/externe/77"},
			// Said in the library, but not in the index.
			{Title: "Prétendu", Kind: extension.KindFilm, Href: "/x/rayon/fiche/zz", InLibrary: true},
			// In the library, found under another title only by the source.
			{Title: "Contempt", Year: 1963, Kind: extension.KindFilm, Href: "/x/rayon/fiche/a"},
		}, nil
	}
	return []extension.Result{
		{Title: "Fast X", Year: 2023, Kind: extension.KindFilm, Href: "/x/rayon/fiche/b", InLibrary: true, Image: "/x/rayon/a.jpg"},
		{Title: "Ailleurs", Year: 1999, Kind: extension.KindFilm, Href: "/x/rayon/externe/9"},
		{Title: "Site", Year: 2001, Kind: extension.KindFilm, Href: "https://exemple.org/9", External: true},
		{Title: "Mauvais lien", Kind: extension.KindFilm, Href: "https://exemple.org/9"},
		{Title: "Mauvaise image", Kind: extension.KindFilm, Href: "/x/rayon/externe/8", Image: "https://exemple.org/a.jpg"},
		{Title: "", Href: "/x"},
	}, nil
}
func (onlineRun) Image(_ context.Context, e extension.Entry) string {
	if e.ID == "a" {
		return "/x/rayon/affiche/a.jpg"
	}
	if e.ID == "c" {
		return "//exemple.org/a.jpg"
	}
	return ""
}

func searchServer(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	ext := onlineShelf{shelf{id: "rayon", items: shelfItems}}
	h := newServer(t, dir, ext)
	post(t, h, "/extensions/rayon/install", nil)
	return newServer(t, dir, ext)
}

func TestSearchJSON(t *testing.T) {
	h := searchServer(t)
	var out struct {
		results
		Nowhere bool
		All     string
	}
	read := func(q string) string {
		t.Helper()
		w := get(t, h, "/api/recherche?"+q)
		out.results, out.Nowhere, out.All = results{}, false, ""
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Items == nil {
			t.Fatal(w.Code, w.Body.String())
		}
		var lines []string
		for _, it := range out.Items {
			l := it.Title
			if it.InLibrary {
				l += "✓"
			}
			lines = append(lines, l)
		}
		return strings.Join(lines, "|")
	}
	// One list: the library first, then the source. The film the source
	// finds in the library is shown once, as the library's; bad addresses
	// and images of other sites are left out.
	if got := read("q=m%C3%A9pris"); got != "Mépris de classe✓|Le Mépris✓|Fast X✓|Ailleurs|Site|Mauvaise image" || !strings.HasPrefix(out.All, "/recherche?") {
		t.Fatal(got, out.All)
	}
	if it := out.Items[1]; it.Image != "/x/rayon/affiche/a.jpg" || it.Source != "" || out.Items[0].Image != "" {
		t.Fatalf("%+v", out.Items)
	}
	if it := out.Items[3]; it.Source != "En ligne" || it.Href != "/x/rayon/externe/9" || out.Items[5].Image != "" {
		t.Fatalf("%+v", out.Items)
	}
	// The boxes left unchecked are not searched.
	if got := read("filtres=1&q=fast&source=rayon"); got != "Fast X✓|Ailleurs|Site|Mauvaise image" {
		t.Fatal(got)
	}
	if got := read("filtres=1&q=fast&type=film"); got != "Fast X✓" {
		t.Fatal(got)
	}
	if got := read("filtres=1&q=fast"); got != "" || !out.Nowhere {
		t.Fatal(got, out.Nowhere)
	}
	// Years also filter the source.
	if got := read("q=fast&de=2020"); got != "Fast X✓" {
		t.Fatal(got)
	}
	if got := read("q=panne"); got != "" || len(out.Problems) != 1 || out.Problems[0] != (problem{"En ligne", "source en panne"}) {
		t.Fatal(got, out.Problems)
	}
	// No words: nothing searched.
	if got := read("q="); got != "" {
		t.Fatal(got)
	}
}

// A result of a source is the film of the library when its address is the
// page of that film, whatever its title: it is shown once, with the title
// and image of the library. Two films with the same title stay two lines; a
// result said in the library but not in the index gets no check.
func TestSearchMergesSourceIntoLibrary(t *testing.T) {
	h := searchServer(t)
	w := get(t, h, "/api/recherche?q=fast+x")
	var out results
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	type line struct {
		Title, Href, Image, Source string
		Year                       int
		In                         bool
	}
	var got []line
	for _, it := range out.Items {
		got = append(got, line{it.Title, it.Href, it.Image, it.Source, it.Year, it.InLibrary})
	}
	want := []line{
		{"Fast X", "/x/rayon/fiche/b", "", "", 2023, true},
		{"Le Mépris", "/x/rayon/fiche/a", "/x/rayon/affiche/a.jpg", "", 1963, true},
		{"Fast X", "/x/rayon/externe/77", "", "En ligne", 1977, false},
		{"Prétendu", "/x/rayon/fiche/zz", "", "En ligne", 0, false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	// With years, a film of the library found by the source is filtered by
	// its own year.
	w = get(t, h, "/api/recherche?q=fast+x&de=2000")
	out = results{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if len(out.Items) != 1 || out.Items[0].Href != "/x/rayon/fiche/b" {
		t.Fatalf("%+v", out.Items)
	}
	// The page shows the same single list, with the check near the title.
	body := get(t, h, "/recherche?q=fast+x").Body.String()
	if strings.Count(body, `href="/x/rayon/fiche/b"`) != 1 || strings.Count(body, `class="mosaune-present"`) != 2 ||
		strings.Contains(body, "Fast &amp; Furious X") || strings.Contains(body, "resultats-bibliotheque") || strings.Contains(body, "Sur En ligne") || strings.Contains(body, "Pas dans la bibliothèque") {
		t.Fatal(body)
	}
}

func TestSearchPage(t *testing.T) {
	h := searchServer(t)
	w := get(t, h, "/recherche")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Tapez un titre") || strings.Contains(w.Body.String(), `id="resultats"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	body := get(t, h, "/recherche?filtres=1&q=m%C3%A9pris&type=film&source=rayon&de=1950&a=2000&tri=titre").Body.String()
	for _, want := range []string{
		`<h1>Recherche : « mépris »</h1>`,
		`Dans : Films · En ligne · 1950 – 2000 · tri : titre`,
		`<li><a class="mosaune-carte" href="/x/rayon/fiche/a"><span class="mosaune-jaquette" data-teinte="`,
		`<img src="/x/rayon/affiche/a.jpg" alt="" loading="lazy"></span><span class="mosaune-carte-titre">Le Mépris <span class="mosaune-present" data-icone="present" role="img" aria-label="Dans la bibliothèque" title="Dans la bibliothèque"></span></span><span class="mosaune-carte-annee">1963</span></a></li>`,
		// The years filter the source.
		`<li><a class="mosaune-carte" href="/x/rayon/externe/9"><span class="mosaune-jaquette" data-teinte="`,
		`<span class="mosaune-carte-titre">Ailleurs</span><span class="mosaune-carte-annee">1999</span><span class="mosaune-carte-annee">En ligne</span></a></li>`,
		// The panel shows the search.
		`<input type="checkbox" name="type" value="film" checked>Films`,
		`name="q" value="mépris"`,
		`name="de" value="1950"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	body = get(t, h, "/recherche?q=fast").Body.String()
	for _, want := range []string{
		`<li><a class="mosaune-carte" href="/x/rayon/fiche/b">`,
		`<li><a class="mosaune-carte" href="https://exemple.org/9" target="_blank" rel="noopener noreferrer">`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if strings.Contains(body, "bibliothèque</span>") || strings.Count(body, `href="/x/rayon/fiche/b"`) != 1 {
		t.Fatal(body)
	}
	// Values that cannot be used are ignored, and said so in a notification.
	body = get(t, h, "/recherche?q=fast&de=12&tri=hasard&type=musique&source=autre").Body.String()
	for _, want := range []string{`data-mosaune-notification="info">Année de début invalide`, "Tri inconnu", "ne liste ce type", "Source de recherche inconnue", "Fast X"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if body = get(t, h, "/recherche?q="+strings.Repeat("a", 201)).Body.String(); !strings.Contains(body, "trop long") {
		t.Fatal(body)
	}
	if body = get(t, h, "/recherche?q=panne").Body.String(); !strings.Contains(body, "En ligne : recherche impossible (source en panne).") {
		t.Fatal(body)
	}
}

// A source that does not answer in time is given up, and said so.
func TestSearchSourceTimeout(t *testing.T) {
	exts := OpenExtensions(t.TempDir(), nil, []extension.Extension{onlineShelf{shelf{id: "rayon", items: shelfItems}}})
	if err := exts.Install("rayon", time.Now()); err != nil {
		t.Fatal(err)
	}
	res := exts.searchSources(context.Background(), map[string]bool{"rayon": true}, "lent", 5, 20*time.Millisecond)
	if len(res) != 1 || res[0].Problem != "pas de réponse à temps" {
		t.Fatal(res)
	}
	if src := exts.Sources(); len(src) != 1 || src[0].Name != "En ligne" {
		t.Fatal(src)
	}
	exts.Close()
}

// A sort title orders the item by title, without changing its title nor
// what the search finds; one that cannot be used is dropped.
func TestCatalogSortTitle(t *testing.T) {
	c := newCatalog()
	(&publisher{c: c, ext: "source"}).Publish([]extension.Item{
		{ID: "p1", Kind: extension.KindActor, Title: "Vin Diesel", SortTitle: "Diesel, Vin", Page: "/x/films/personne/1"},
		{ID: "p2", Kind: extension.KindActor, Title: "Charlize Theron", Page: "/x/films/personne/2"},
		{ID: "p3", Kind: extension.KindActor, Title: "Alex Martin", SortTitle: "Martin\x00", Page: "/x/films/personne/3"},
		{ID: "p4", Kind: extension.KindActor, Title: "Bea Zed", SortTitle: "  ", Page: "/x/films/personne/4"},
	})
	var order []string
	for _, e := range c.search(query{Order: orderTitle}) {
		order = append(order, e.ID+"="+e.Title+"/"+e.SortTitle)
	}
	if got := strings.Join(order, " "); got != "p3=Alex Martin/ p4=Bea Zed/ p2=Charlize Theron/ p1=Vin Diesel/Diesel, Vin" {
		t.Fatal(got)
	}
	// Found by its title, not by its sort title alone.
	if got := searchIn2(c, "vin"); got != "p1" {
		t.Fatal(got)
	}
	// The version follows the sort title.
	before, _ := c.entry("source/p1")
	(&publisher{c: c, ext: "source"}).Publish([]extension.Item{{ID: "p1", Kind: extension.KindActor, Title: "Vin Diesel", Page: "/x/films/personne/1"}})
	after, _ := c.entry("source/p1")
	if before.Version == after.Version {
		t.Fatal("same version without the sort title")
	}
}

func searchIn2(c *catalog, text string) string {
	var out []string
	for _, e := range c.search(query{Text: text, Order: orderRelevance}) {
		out = append(out, e.ID)
	}
	return strings.Join(out, ",")
}
