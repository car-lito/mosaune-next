package films

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"mosaune/internal/extension"
)

func sectionOf(name string) section {
	for _, s := range sections {
		if s.Name == name {
			return s
		}
	}
	panic(name)
}

func named(pairs ...string) (out []extension.Named) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, extension.Named{ID: pairs[i], Name: pairs[i+1]})
	}
	return out
}

var categoryLink = regexp.MustCompile(`href="(bibliotheque\?[^"]*)"`)

// Every category opens the library on as many films as it says, whatever the
// section: both count with the same rules.
func TestCategoriesMatchLibrary(t *testing.T) {
	media := manyFilms(t, 60, true)
	i := 0
	for ref, f := range testFacts {
		f.Countries = named("FR", "France", "US", "États-Unis")[:1+i%2]
		f.Studios = named(fmt.Sprint("faux:", i%30), fmt.Sprint("Studio & Cie ", i%30), "faux:0", "Studio & Cie 0")
		// Credited twice: one film.
		f.Directors = append(f.Directors, f.Directors[0])
		testFacts[ref] = f
		i++
	}
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	_, page := get(t, run, "/categories")
	contains(t, page, `<a href="categories" aria-current="page">Catégories</a>`)
	for _, s := range sections {
		if !strings.Contains(page, `id="titre-`+s.Name+`">`+s.Title+`</h2>`) {
			t.Error("no section", s.Name)
		}
	}
	for _, p := range []string{"/categories", "/categories?par=acteur", "/categories?par=realisateur", "/categories?par=pays", "/categories?par=studio"} {
		_, page := get(t, run, p)
		links := 0
		for _, part := range strings.Split(page, "<li")[1:] {
			m := categoryLink.FindStringSubmatch(part)
			if m == nil || strings.Contains(part, `href="bibliotheque"`) {
				continue
			}
			links++
			_, films := get(t, run, "/"+html.UnescapeString(m[1]))
			count := regexp.MustCompile(`data-mosaune-suivi>(\d+) film`).FindStringSubmatch(films)[1]
			if !regexp.MustCompile(`[> ]` + count + ` films?</span>`).MatchString(part) {
				t.Fatal(p, m[1], count, part)
			}
		}
		if links < 2 {
			t.Fatal(p, links)
		}
	}
	// The filters added to the library say their names.
	_, page = get(t, run, "/bibliotheque?pays=US&studio=faux:3")
	contains(t, page, `Pays : États-Unis</a>`, `Studio : Studio &amp; Cie 3</a>`)
	_, page = get(t, run, "/bibliotheque?pays=ZZ&studio=faux:999")
	contains(t, page, `Pays : absent de la bibliothèque</a>`, `Studio : absent de la bibliothèque</a>`)
}

func TestCategoriesWithoutSource(t *testing.T) {
	run, _ := start(t, extension.Env{Media: fstest.MapFS{"Alpha (2001)/f.mp4": {Data: []byte("x")}, "Bravo (1987)/f.mp4": {Data: []byte("x")}, "Sans année/f.mp4": {Data: []byte("x")}}})
	_, page := get(t, run, "/categories")
	contains(t, page, "Années 2000", "Années 1980", `href="bibliotheque?annee=1987"`)
	for _, s := range []string{"genre", "acteur", "pays"} {
		if strings.Contains(page, "titre-"+s) {
			t.Error("empty section", s)
		}
	}
	code, page := get(t, run, "/categories?par=acteur")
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

func TestCategoryPages(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 400, true), Services: player{}})
	tiles := func(page string) []string {
		var out []string
		for _, m := range regexp.MustCompile(`mosaune-personne-nom">([^<]*)<`).FindAllStringSubmatch(page, -1) {
			out = append(out, m[1])
		}
		return out
	}
	mark := func(page, name string) string {
		return regexp.MustCompile(name + `="([^"]*)"`).FindStringSubmatch(page)[1]
	}
	_, page := get(t, run, "/categories")
	contains(t, page, `href="categories?par=acteur">Tous les acteurs (400)</a>`)
	_, first := get(t, run, "/categories?par=acteur&tri=nom")
	list := tiles(first)
	if len(list) != pageSize || list[0] != "Acteur 0" {
		t.Fatal(len(list), list[0])
	}
	// Followed to the end, nothing twice and nothing missing.
	for len(list) < 400 {
		_, next := get(t, run, fmt.Sprintf("/categories?par=acteur&tri=nom&jusqua=%d&depuis=%d", len(list)+pageSize, len(list)))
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
	_, page = get(t, run, "/categories?par=acteur&q="+url.QueryEscape("  39 ACTEUR "))
	if got := tiles(page); len(got) != 14 {
		t.Fatal(got)
	}
	contains(t, page, "14 sur 400", `value="39 ACTEUR"`)
	_, page = get(t, run, "/categories?par=acteur&q="+url.QueryEscape(`<b>"`+"zz"))
	contains(t, page, "Rien ne correspond à « &lt;b&gt;&#34;zz »")
	// A section that is all on the first page, or unknown, has no page.
	for _, p := range []string{"genre", "collection", "x"} {
		if _, page := get(t, run, "/categories?par="+p); !strings.Contains(page, `id="titre-genre"`) {
			t.Error(p)
		}
	}
	// Portraits where there are, initials elsewhere.
	_, page = get(t, run, "/categories?par=acteur&q=Acteur+12")
	contains(t, page, `<img src="/x/tmdb/affiche/w185/1012.jpg"`)
	_, page = get(t, run, "/categories?par=acteur&q=Acteur+13")
	contains(t, page, `>A1</span>`)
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
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	marks := func() (string, string) {
		_, page := get(t, run, "/categories?par=acteur&tri=nom")
		_, next := get(t, run, "/categories?par=acteur&tri=nom&jusqua=240&depuis=120")
		return regexp.MustCompile(`data-mosaune-classement="([^"]*)"`).FindStringSubmatch(page)[1], regexp.MustCompile(`data-mosaune-avant="([^"]*)"`).FindStringSubmatch(next)[1]
	}
	shown, before := marks()
	if shown != before {
		t.Fatal("changed on its own")
	}
	// One film less for some, all at the same place.
	for ref, f := range testFacts {
		if f.Actors[0].Name == "Acteur 0" {
			f.Actors = f.Actors[1:]
			testFacts[ref] = f
			break
		}
	}
	if _, before = marks(); before == shown {
		t.Fatal("count changed")
	}
	shown = before
	for _, f := range testFacts {
		for i := range f.Actors {
			if f.Actors[i].Name == "Acteur 0" {
				f.Actors[i].Name = "Acteur 0 bis"
			}
		}
	}
	if _, before = marks(); before == shown {
		t.Fatal("name changed")
	}
}

// The name chosen for the order decides, in the pages and in the filters; the
// name shown stays.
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
		_, page := get(t, run, "/categories?par="+par+"&tri=nom")
		if first := regexp.MustCompile(`mosaune-personne-nom">([^<]*)<`).FindStringSubmatch(page)[1]; first != name || strings.Contains(page, "Élan") {
			t.Error(par, first)
		}
		for _, filter := range []string{"", "?annee=1960&" + par + "=" + map[string]string{"acteur": "1007", "realisateur": "9003"}[par]} { // the second: chosen, with no film left
			_, page = get(t, run, "/bibliotheque"+filter)
			list := page[strings.Index(page, `id="filtre-`+par):]
			list = list[:strings.Index(list, "</select>")]
			names := regexp.MustCompile(`>([^<]*) \(\d+\)</option>`).FindAllStringSubmatch(list, -1)
			if names[0][1] != name {
				t.Error("filter", par, filter, names[0][1])
			}
		}
	}
}

func TestInitials(t *testing.T) {
	for in, want := range map[string]string{"Élodie du Pont": "ÉP", "Cher": "C", "": "", "a b": "AB"} {
		if got := initials(in); got != want {
			t.Error(in, got)
		}
	}
}

func BenchmarkCategories(b *testing.B) {
	run, _ := start(b, extension.Env{Media: manyFilms(b, 3000, true), Services: player{}})
	for _, p := range []string{"/categories", "/categories?par=acteur", "/bibliotheque"} {
		b.Run(p, func(b *testing.B) {
			for b.Loop() {
				get(b, run, p)
			}
		})
	}
}
