package films

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"mosaune/internal/extension"
)

func named(pairs ...string) (out []extension.Named) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, extension.Named{ID: pairs[i], Name: pairs[i+1]})
	}
	return out
}

var categoryLink = regexp.MustCompile(`href="(categories\?(?:genre|decennie|annee|pays)=[^"]*)"`)

func cardsOf(page string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`class="mosaune-carte" href="fiche/([0-9a-f]+)"`).FindAllStringSubmatch(page, -1) {
		out = append(out, m[1])
	}
	return out
}

// Every category opens a page with as many films as it says, the very ones
// of the library with the same filter, without its controls.
func TestCategoriesMatchLibrary(t *testing.T) {
	media := manyFilms(t, 60, true)
	i := 0
	for ref, f := range testFacts {
		f.Countries = named("FR", "France", "US", "États-Unis", "FR", "France")[:1+i%3]
		f.Studios = named(fmt.Sprint("faux:", i%30), fmt.Sprint("Studio & Cie ", i%30))
		// Told twice: one film.
		f.Genres = append(f.Genres, f.Genres[0])
		testFacts[ref] = f
		i++
	}
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	_, page := get(t, run, "/categories")
	contains(t, page, `<a href="categories" aria-current="page">Catégories</a>`)
	var titles []string
	for _, m := range regexp.MustCompile(`<h2 id="titre-[a-z]+">([^<]*)</h2>`).FindAllStringSubmatch(page, -1) {
		titles = append(titles, m[1])
	}
	if got := strings.Join(titles, " "); got != "Genres Décennies Années Pays" {
		t.Error(got)
	}
	for _, p := range []string{"/categories", "/categories?par=pays"} {
		_, page := get(t, run, p)
		links := 0
		for _, part := range strings.Split(page, "<li")[1:] {
			m := categoryLink.FindStringSubmatch(part)
			if m == nil {
				continue
			}
			links++
			to := html.UnescapeString(m[1])
			_, films := get(t, run, "/"+to)
			count := regexp.MustCompile(`data-mosaune-suivi>(\d+) film`).FindStringSubmatch(films)[1]
			if !regexp.MustCompile(`[> ]` + count + ` films?</span>`).MatchString(part) {
				t.Fatal(p, to, count, part)
			}
			_, library := get(t, run, "/bibliotheque?"+strings.TrimPrefix(to, "categories?"))
			if a, b := cardsOf(films), cardsOf(library); fmt.Sprint(a) != fmt.Sprint(b) || fmt.Sprint(len(a)) != count {
				t.Fatal(to, len(a), len(b), count)
			}
			contains(t, films, `<a href="categories" data-icone="retour">Catégories</a>`, `<a href="categories" aria-current="page">`)
			for _, no := range []string{"<select", "mosaune-modes", "mosaune-filtres", "mosaune-puce", `id="ordre"`} {
				if strings.Contains(films, no) {
					t.Fatal("controls of the library", to, no)
				}
			}
		}
		if links < 2 {
			t.Fatal(p, links)
		}
	}
	// The library keeps every filter; people and studios are only there.
	_, page = get(t, run, "/bibliotheque?pays=US&studio=faux:3")
	contains(t, page, `Pays : États-Unis</a>`, `Studio : Studio &amp; Cie 3</a>`)
	_, page = get(t, run, "/bibliotheque")
	contains(t, page, `id="filtre-acteur"`, `id="filtre-realisateur"`, `id="filtre-studio"`)
	_, page = get(t, run, "/bibliotheque?pays=ZZ&studio=faux:999")
	contains(t, page, `Pays : absent de la bibliothèque</a>`, `Studio : absent de la bibliothèque</a>`)
	for _, p := range []string{"/categories?acteur=1001", "/categories?studio=faux:3", "/categories?par=acteur", "/categories?par=studio", "/categories?genre=", "/categories?genre=" + strings.Repeat("a", maxFilterValue+1)} {
		if code, page := get(t, run, p); code != 200 || !strings.Contains(page, `id="titre-genre"`) {
			t.Error("not all the categories", p, code)
		}
	}
}

// quiet fails when a page asks a source for more than the facts and the
// posters it holds.
type quiet struct {
	player
	t *testing.T
}

func (q quiet) Suggest(context.Context, string, int) []extension.Result {
	q.t.Error("Suggest")
	return nil
}
func (q quiet) Lists(context.Context, string) []extension.List {
	q.t.Error("Lists")
	return nil
}
func (q quiet) Portraits(context.Context, []string) map[string]string {
	q.t.Error("Portraits")
	return nil
}
func (q quiet) Collection(context.Context, string, string) (extension.Collection, bool) {
	q.t.Error("Collection")
	return extension.Collection{}, false
}
func (q quiet) Collections(context.Context, string, []string) map[string]extension.Collection {
	q.t.Error("Collections")
	return nil
}

func TestCategoriesAskNothingMore(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 60, true), Services: quiet{t: t}})
	for _, p := range []string{"/categories", "/categories?par=pays", "/categories?decennie=1980", "/categories?genre=Drame"} {
		if code, _ := get(t, run, p); code != 200 {
			t.Error(p, code)
		}
	}
}

func TestCategoryPage(t *testing.T) {
	media := manyFilms(t, 400, true)
	for ref, f := range testFacts {
		f.Genres = []string{"Action & <b>Cie</b>"}
		testFacts[ref] = f
	}
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	address := "/categories?genre=" + url.QueryEscape("Action & <b>Cie</b>")
	mark := func(page, name string) string {
		return regexp.MustCompile(name + `="([^"]*)"`).FindStringSubmatch(page)[1]
	}
	_, page := get(t, run, address)
	contains(t, page, "<title>Action &amp; &lt;b&gt;Cie&lt;/b&gt; · Films", `Action &amp; &lt;b&gt;Cie&lt;/b&gt; <small id="nombre"`, ">400 films</small>", `data-taille="normale"`, "&amp;jusqua=240")
	// Followed to the end: nothing twice, nothing missing.
	list := cardsOf(page)
	for len(list) < 400 {
		_, next := get(t, run, fmt.Sprintf("%s&jusqua=%d&depuis=%d", address, len(list)+pageSize, len(list)))
		if mark(next, "data-mosaune-avant") != mark(page, "data-mosaune-classement") {
			t.Fatal("ranking", len(list))
		}
		list, page = append(list, cardsOf(next)...), next
	}
	seen := map[string]bool{}
	for _, id := range list {
		seen[id] = true
	}
	if len(seen) != 400 || len(list) != 400 || strings.Contains(page, "Afficher la suite") {
		t.Fatal(len(seen), len(list))
	}
	// Returning to a page that had been continued: all of it at once.
	if _, page = get(t, run, address+"&jusqua=360"); len(cardsOf(page)) != 360 {
		t.Fatal(len(cardsOf(page)))
	}
	// The size of the posters is that of the library, always a grid; its sort
	// is not followed.
	for kept, want := range map[string]string{"note.croissant.grande": "grande", "titre.decroissant.petite": "petite", "titre.croissant.liste": "normale", "x": "normale"} {
		req := httptest.NewRequest("GET", address, nil)
		req.AddCookie(&http.Cookie{Name: displayCookie, Value: kept})
		w := httptest.NewRecorder()
		run.ServeHTTP(w, req)
		contains(t, w.Body.String(), `data-taille="`+want+`"`)
		if got := cardsOf(w.Body.String()); fmt.Sprint(got) != fmt.Sprint(list[:pageSize]) {
			t.Error("another order", kept)
		}
	}
	// A category that has no film any more.
	code, page := get(t, run, "/categories?pays=ZZ")
	contains(t, page, "Catégorie <small", ">0 film</small>", "Aucun film de la bibliothèque dans cette catégorie")
	if code != 200 {
		t.Error(code)
	}
}

func TestCategoriesWithoutSource(t *testing.T) {
	run, _ := start(t, extension.Env{Media: fstest.MapFS{"Alpha (2001)/f.mp4": {Data: []byte("x")}, "Bravo (1987)/f.mp4": {Data: []byte("x")}, "Sans année/f.mp4": {Data: []byte("x")}}})
	_, page := get(t, run, "/categories")
	contains(t, page, "Années 2000", "Années 1980", `href="categories?annee=1987"`)
	for _, s := range []string{"genre", "pays"} {
		if strings.Contains(page, "titre-"+s) {
			t.Error("empty section", s)
		}
	}
	code, page := get(t, run, "/categories?par=pays")
	if code != 200 || !strings.Contains(page, "Rien n’est encore connu ici") {
		t.Error(code)
	}
	// Nothing at all: no tab, and a page that says why.
	run, _ = start(t, extension.Env{Media: fstest.MapFS{"Sans année/f.mp4": {Data: []byte("x")}}})
	_, page = get(t, run, "/")
	if strings.Contains(page, `href="categories"`) {
		t.Error("tab without content")
	}
	_, page = get(t, run, "/categories")
	contains(t, page, "Aucune catégorie pour l’instant")
}

// countriesOf gives as many countries as there are actors in manyFilms.
func countriesOf(t testing.TB) {
	t.Helper()
	for ref, f := range testFacts {
		f.Countries = nil
		for _, a := range f.Actors {
			f.Countries = append(f.Countries, extension.Named{ID: a.ID, Name: strings.Replace(a.Name, "Acteur", "Pays", 1)})
		}
		testFacts[ref] = f
	}
}

func TestCategoryPages(t *testing.T) {
	media := manyFilms(t, 400, true)
	countriesOf(t)
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	tiles := func(page string) []string {
		var out []string
		for _, m := range regexp.MustCompile(`mosaune-categorie-nom">([^<]*)<`).FindAllStringSubmatch(page, -1) {
			out = append(out, m[1])
		}
		return out
	}
	mark := func(page, name string) string {
		return regexp.MustCompile(name + `="([^"]*)"`).FindStringSubmatch(page)[1]
	}
	_, page := get(t, run, "/categories")
	contains(t, page, `href="categories?par=pays">Tous les pays (400)</a>`)
	_, first := get(t, run, "/categories?par=pays&tri=nom")
	list := tiles(first)
	if len(list) != pageSize || list[0] != "Pays 0" {
		t.Fatal(len(list), list[0])
	}
	// Followed to the end, nothing twice and nothing missing.
	for len(list) < 400 {
		_, next := get(t, run, fmt.Sprintf("/categories?par=pays&tri=nom&jusqua=%d&depuis=%d", len(list)+pageSize, len(list)))
		if mark(next, "data-mosaune-avant") != mark(first, "data-mosaune-classement") {
			t.Fatal("ranking", len(list))
		}
		list, first = append(list, tiles(next)...), next
	}
	seen := map[string]bool{}
	for _, n := range list {
		seen[n] = true
	}
	if len(seen) != 400 || len(list) != 400 || strings.Contains(first, "Afficher la suite") {
		t.Fatal(len(seen), len(list))
	}
	_, page = get(t, run, "/categories?par=pays&q="+url.QueryEscape("  39 PÄYS "))
	if got := tiles(page); len(got) != 14 {
		t.Fatal(got)
	}
	contains(t, page, "14 sur 400", `value="39 PÄYS"`)
	_, page = get(t, run, "/categories?par=pays&q="+url.QueryEscape(`<b>"`+"zz"))
	contains(t, page, "Rien ne correspond à « &lt;b&gt;&#34;zz »")
	// A section that is all on the first page, or unknown, has no page.
	for _, p := range []string{"genre", "collection", "x"} {
		if _, page := get(t, run, "/categories?par="+p); !strings.Contains(page, `id="titre-genre"`) {
			t.Error(p)
		}
	}
}

// The posters are those of the best known films, and a film illustrates a
// single category as long as there are others.
func TestCategoryPosters(t *testing.T) {
	var all []entry
	for i := range 12 {
		all = append(all, entry{shown: shown{Film: Film{ID: fmt.Sprintf("%016x", i)}}, Facts: extension.Facts{Votes: i, Genres: []string{"Un", "Deux"}}})
	}
	l := &illustrator{r: &running{}, all: all, images: map[int]string{}, used: map[int]bool{}}
	for i := range all {
		l.images[i] = fmt.Sprint(i)
	}
	l.images[11] = "" // not known to the source
	got := ""
	for _, g := range groupBy(all, dimensionOf("genre"), bestKnown(all)) {
		for _, p := range l.posters(context.Background(), g.films) {
			got += p.Image + " "
		}
		got += "| "
	}
	if got != "10 9 8 | 7 6 5 | " {
		t.Fatal(got)
	}
	if p := l.posters(context.Background(), []int{11, 10}); len(p) != 1 || p[0].Image != "10" {
		t.Fatal(p)
	}
	if p := l.posters(context.Background(), []int{11}); len(p) != 1 || p[0].Image != "" {
		t.Fatal(p)
	}
}

// A card already shown is sent again when what it says changed, even at the
// same place; nothing is when nothing did.
func TestCategoryRankingFollowsCards(t *testing.T) {
	media := manyFilms(t, 200, true)
	countriesOf(t)
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	marks := func() (string, string) {
		_, page := get(t, run, "/categories?par=pays&tri=nom")
		_, next := get(t, run, "/categories?par=pays&tri=nom&jusqua=240&depuis=120")
		return regexp.MustCompile(`data-mosaune-classement="([^"]*)"`).FindStringSubmatch(page)[1], regexp.MustCompile(`data-mosaune-avant="([^"]*)"`).FindStringSubmatch(next)[1]
	}
	shown, before := marks()
	if shown != before {
		t.Fatal("changed on its own")
	}
	// One film less for some, all at the same place.
	for ref, f := range testFacts {
		if f.Countries[0].Name == "Pays 0" {
			f.Countries = f.Countries[1:]
			testFacts[ref] = f
			break
		}
	}
	if _, before = marks(); before == shown {
		t.Fatal("count changed")
	}
	shown = before
	for _, f := range testFacts {
		for i := range f.Countries {
			if f.Countries[i].Name == "Pays 0" {
				f.Countries[i].Name = "Pays 0 bis"
			}
		}
	}
	if _, before = marks(); before == shown {
		t.Fatal("name changed")
	}
}

// The name chosen for the order decides in the filters; the name shown stays.
func TestCategorySortName(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 30, true), Services: player{}})
	for _, f := range testFacts {
		for _, list := range [][]extension.Named{f.Actors, f.Directors} {
			for i, p := range list {
				if p.Name == "Acteur 7" || p.Name == "Réal 3" {
					list[i].SortName = "Élan"
				} else {
					list[i].SortName = "Zut " + p.Name
				}
			}
		}
	}
	for par, name := range map[string]string{"acteur": "Acteur 7", "realisateur": "Réal 3"} {
		for _, filter := range []string{"", "?annee=1960&" + par + "=" + map[string]string{"acteur": "1007", "realisateur": "9003"}[par]} { // the second: chosen, with no film left
			_, page := get(t, run, "/bibliotheque"+filter)
			list := page[strings.Index(page, `id="filtre-`+par):]
			list = list[:strings.Index(list, "</select>")]
			names := regexp.MustCompile(`>([^<]*) \(\d+\)</option>`).FindAllStringSubmatch(list, -1)
			if names[0][1] != name {
				t.Error("filter", par, filter, names[0][1])
			}
		}
	}
}

func BenchmarkCategories(b *testing.B) {
	run, _ := start(b, extension.Env{Media: manyFilms(b, 3000, true), Services: player{}})
	for _, p := range []string{"/categories", "/categories?genre=Drame", "/bibliotheque"} {
		b.Run(p, func(b *testing.B) {
			for b.Loop() {
				get(b, run, p)
			}
		})
	}
}
