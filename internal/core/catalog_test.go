package core

import (
	"context"
	"encoding/json"
	"errors"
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
		Library *group
		Sources []group
		All     string
	}
	read := func(q string) {
		t.Helper()
		w := get(t, h, "/api/recherche?"+q)
		out.Library, out.Sources, out.All = nil, nil, ""
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	read("q=m%C3%A9pris")
	if out.Library == nil || out.Library.Total != 2 || out.Library.Items[1].Title != "Le Mépris" || out.Library.Items[1].Image != "/x/rayon/affiche/a.jpg" || out.Library.Items[0].Image != "" {
		t.Fatalf("%+v", out.Library)
	}
	if len(out.Sources) != 1 || out.Sources[0].Name != "En ligne" || !strings.HasPrefix(out.All, "/recherche?") {
		t.Fatalf("%+v %s", out.Sources, out.All)
	}
	var titles []string
	for _, it := range out.Sources[0].Items {
		titles = append(titles, it.Title)
	}
	// Bad addresses and images of other sites are left out.
	if got := strings.Join(titles, "|"); got != "Fast X|Ailleurs|Site|Mauvaise image" || out.Sources[0].Items[3].Image != "" || !out.Sources[0].Items[0].InLibrary {
		t.Fatal(got, out.Sources[0].Items)
	}
	// The boxes left unchecked are not searched.
	read("filtres=1&q=fast&source=rayon")
	if out.Library != nil || len(out.Sources) != 1 {
		t.Fatalf("%+v %+v", out.Library, out.Sources)
	}
	read("filtres=1&q=fast&type=film")
	if out.Library == nil || len(out.Sources) != 0 {
		t.Fatalf("%+v %+v", out.Library, out.Sources)
	}
	// Years also filter the source.
	read("q=fast&de=2020")
	if len(out.Sources[0].Items) != 1 || out.Sources[0].Items[0].Title != "Fast X" {
		t.Fatal(out.Sources[0].Items)
	}
	read("q=panne")
	if out.Sources[0].Problem != "source en panne" {
		t.Fatal(out.Sources)
	}
	// No words: nothing searched.
	read("q=")
	if out.Library != nil || len(out.Sources) != 0 {
		t.Fatal(out)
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
		`<h2 id="resultats-bibliotheque">Bibliothèque <span class="mosaune-discret">1</span></h2>`,
		`<li><a class="mosaune-carte" href="/x/rayon/fiche/a"><span class="mosaune-jaquette" data-teinte="`,
		`<img src="/x/rayon/affiche/a.jpg" alt="" loading="lazy"></span><span class="mosaune-carte-titre">Le Mépris</span><span class="mosaune-carte-annee">1963</span></a></li>`,
		`<h2 id="resultats-rayon">Sur En ligne <span class="mosaune-discret">1</span></h2>`, // the years filter the source
		`<a class="mosaune-carte" href="/x/rayon/externe/9">`,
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
		`<li class="mosaune-suggestion" data-present><a class="mosaune-carte" href="/x/rayon/fiche/b">`,
		`<li class="mosaune-suggestion" data-absent><a class="mosaune-carte" href="https://exemple.org/9" target="_blank" rel="noopener noreferrer">`,
		`Pas dans la bibliothèque`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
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
	if body = get(t, h, "/recherche?q=panne").Body.String(); !strings.Contains(body, "Recherche impossible : source en panne") {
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
