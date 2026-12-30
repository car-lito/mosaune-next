package films

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"mosaune/internal/extension"
)

// Catégories: the library by genre, period, person, country and studio. Each
// category opens Bibliothèque with its filter, so that both always count the
// same films: a category is a choice of a dimension (library.go).

// Ways to show the categories of a section.
const (
	asTiles  = "tuiles"    // a few posters
	asChips  = "puces"     // the name only
	asPeople = "personnes" // portraits
)

type section struct {
	Name, Title string // Name is that of the dimension
	All, Search string
	Shape       string
	recent      bool // the latest first, instead of the most present
	first       int  // shown on the first page; 0: all
}

var sections = []section{
	{Name: "genre", Title: "Genres", Shape: asTiles},
	{Name: "decennie", Title: "Décennies", Shape: asTiles, recent: true},
	{Name: "annee", Title: "Années", Shape: asChips, recent: true},
	{Name: "acteur", Title: "Acteurs", All: "Tous les acteurs", Search: "Chercher un acteur", Shape: asPeople, first: 20},
	{Name: "realisateur", Title: "Réalisateurs", All: "Tous les réalisateurs", Search: "Chercher un réalisateur", Shape: asPeople, first: 20},
	{Name: "pays", Title: "Pays", All: "Tous les pays", Search: "Chercher un pays", Shape: asTiles, first: 8},
	{Name: "studio", Title: "Studios", All: "Tous les studios", Search: "Chercher un studio", Shape: asTiles, first: 8},
}

func dimensionOf(name string) dimension {
	for _, d := range dimensions {
		if d.Name == name {
			return d
		}
	}
	panic("no dimension " + name)
}

// group is one category. films are places in the library, the best known
// first, only as many as its posters may need.
type group struct {
	id, name, sort string
	count          int
	films          []int
}

const maxCandidates = 24

// groupBy finds the categories of a dimension. order gives the films, the
// best known first; nil when no poster is wanted.
func groupBy(all []entry, d dimension, order []int) []*group {
	found := map[string]*group{}
	var out []*group
	for n := range all {
		i := n
		if order != nil {
			i = order[n]
		}
		values := d.values(all[i])
		for j, v := range values {
			if v.ID == "" || v.Name == "" || has(values[:j], v.ID) {
				continue
			}
			g := found[v.ID]
			if g == nil {
				g = &group{id: v.ID, name: v.Name, sort: v.SortBy()}
				found[v.ID] = g
				out = append(out, g)
			}
			g.count++
			if order != nil && len(g.films) < maxCandidates {
				g.films = append(g.films, i)
			}
		}
	}
	return out
}

// sortGroups puts the latest or the most present first, or follows the
// names. Two of the same rank always come in the same order.
func sortGroups(list []*group, recent, byName bool) {
	if recent {
		sort.Slice(list, func(i, j int) bool { return list[i].id > list[j].id })
		return
	}
	keys := make(map[*group]string, len(list))
	for _, g := range list {
		keys[g] = extension.Fold(g.sort)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if !byName && a.count != b.count {
			return a.count > b.count
		}
		if keys[a] != keys[b] {
			return keys[a] < keys[b]
		}
		return a.id < b.id
	})
}

// bestKnown orders the films by their number of votes.
func bestKnown(all []entry) []int {
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return all[order[i]].Facts.Votes > all[order[j]].Facts.Votes })
	return order
}

// poster is one of those of a tile, a plain colour without an image.
type poster struct {
	Image string
	Tint  int
}

const tilePosters = 3

// illustrator chooses the posters of the tiles of a page, those of the lists
// of films: nothing more is fetched for them. A film serves twice only when
// a category has no other.
type illustrator struct {
	r      *running
	all    []entry
	images map[int]string
	used   map[int]bool
}

func (l *illustrator) image(ctx context.Context, i int) string {
	img, ok := l.images[i]
	if !ok && l.r.env.Services != nil {
		img = l.r.env.Services.Image(ctx, extID+"/"+l.all[i].ID)
		l.images[i] = img
	}
	return img
}

func (l *illustrator) posters(ctx context.Context, films []int) []poster {
	var out []poster
	taken := map[int]bool{}
	take := func(ok func(i int) bool) {
		for _, i := range films {
			if len(out) == tilePosters {
				return
			}
			if !taken[i] && ok(i) {
				taken[i], l.used[i] = true, true
				out = append(out, poster{l.image(ctx, i), teinte(l.all[i].ID)})
			}
		}
	}
	take(func(i int) bool { return !l.used[i] && l.image(ctx, i) != "" })
	take(func(i int) bool { return l.image(ctx, i) != "" })
	if len(out) == 0 {
		take(func(int) bool { return true })
	}
	return out
}

// tile is a category as a page shows it.
type tile struct {
	Name, Href, Count string
	Number            int
	Posters           []poster
	Portrait, Initial string
}

type sectionView struct {
	section
	Tiles []tile
	Total int
	More  string // address of all of them, "" when they are all here
}

func (r *running) tiles(ctx context.Context, s section, list []*group, l *illustrator) []tile {
	out := make([]tile, len(list))
	var portraits map[string]string
	if s.Shape == asPeople && r.env.Services != nil {
		ids := make([]string, len(list))
		for i, g := range list {
			ids[i] = g.id
		}
		portraits = r.env.Services.Portraits(ctx, ids)
	}
	for i, g := range list {
		out[i] = tile{Name: g.name, Number: g.count, Count: plural(g.count, "film", "films"),
			Href: "bibliotheque?" + url.Values{s.Name: {g.id}}.Encode()}
		switch s.Shape {
		case asTiles:
			out[i].Posters = l.posters(ctx, g.films)
		case asPeople:
			if out[i].Portrait = portraits[g.id]; out[i].Portrait == "" {
				out[i].Initial = initials(g.name)
			}
		}
	}
	return out
}

func initials(name string) string {
	words := strings.Fields(name)
	if len(words) > 2 {
		words = []string{words[0], words[len(words)-1]}
	}
	out := ""
	for _, w := range words {
		c, _ := utf8.DecodeRuneInString(w)
		out += strings.ToUpper(string(c))
	}
	return out
}

// withCategories: the tab Catégories comes with the first film of which
// something is known.
func withCategories(all []entry) bool {
	for _, e := range all {
		for _, s := range sections {
			if len(dimensionOf(s.Name).values(e)) > 0 {
				return true
			}
		}
	}
	return false
}

// categoriesView is the page of all the sections, or of one (Only).
type categoriesView struct {
	Shell    extension.Shell
	Tabs     []extension.Tab
	Problem  string
	Sections []sectionView

	Only            *sectionView
	Query           string
	Sorts           []extension.Tab
	Sort            string
	Count           string
	Next            string
	Before, Ranking string
}

func (r *running) categories(w http.ResponseWriter, req *http.Request) {
	ctx, q := req.Context(), req.URL.Query()
	all := r.entries(ctx)
	r.mu.RLock()
	data := categoriesView{Problem: r.problem}
	r.mu.RUnlock()
	data.Tabs = tabs("Catégories", r.withCollections(all), true)
	l := &illustrator{r: r, all: all, images: map[int]string{}, used: map[int]bool{}}
	order := bestKnown(all)
	title := "Catégories"
	for _, s := range sections {
		if s.first > 0 && s.Name == q.Get("par") {
			title = s.Title
			r.oneSection(ctx, &data, s, q, l, order)
			break
		}
	}
	if data.Only == nil {
		for _, s := range sections {
			films := order
			if s.Shape != asTiles {
				films = nil
			}
			list := groupBy(all, dimensionOf(s.Name), films)
			if len(list) == 0 {
				continue
			}
			sortGroups(list, s.recent, false)
			v := sectionView{section: s, Total: len(list)}
			if s.first > 0 && len(list) > s.first {
				list, v.More = list[:s.first], "categories?par="+s.Name
			}
			v.Tiles = r.tiles(ctx, s, list, l)
			data.Sections = append(data.Sections, v)
		}
	}
	data.Shell = extension.NewShell(req, r.env.Services, title+" · Films")
	if data.Only != nil {
		data.Shell.View = "films/categories/" + data.Only.Name
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = categoriesTemplate.Execute(w, data)
}

// oneSection fills the page of a section with all its categories, sent by
// 120 as the films of the library are.
func (r *running) oneSection(ctx context.Context, data *categoriesView, s section, q url.Values, l *illustrator, order []int) {
	const byName = "nom"
	if s.Shape != asTiles {
		order = nil
	}
	list := groupBy(l.all, dimensionOf(s.Name), order)
	total := len(list)
	data.Query = cleanQuery(q.Get("q"))
	if words := strings.Fields(extension.Fold(data.Query)); len(words) > 0 {
		kept := list[:0]
	next:
		for _, g := range list {
			name := extension.Fold(g.name)
			for _, w := range words {
				if !strings.Contains(name, w) {
					continue next
				}
			}
			kept = append(kept, g)
		}
		list = kept
	}
	if q.Get("tri") == byName {
		data.Sort = byName
	}
	sortGroups(list, false, data.Sort == byName)

	address := func(by string, until int) string {
		v := url.Values{"par": {s.Name}}
		if by != "" {
			v.Set("tri", by)
		}
		if data.Query != "" {
			v.Set("q", data.Query)
		}
		if until > 0 {
			v.Set("jusqua", strconv.Itoa(until))
		}
		return "categories?" + v.Encode()
	}
	data.Sorts = []extension.Tab{
		{Title: "Les plus présents", Href: address("", 0), Current: data.Sort == ""},
		{Title: "De A à Z", Href: address(byName, 0), Current: data.Sort == byName}}
	asked, _ := strconv.Atoi(q.Get("jusqua"))
	until := min(max(asked, pageSize), len(list))
	from, _ := strconv.Atoi(q.Get("depuis"))
	from = min(max(from, 0), until)
	data.Before, data.Ranking = ranking(from, until, func(i int) string {
		// All that a card says: one already sent is replaced when it changed.
		return list[i].id + "\x00" + list[i].name + "\x00" + strconv.Itoa(list[i].count)
	})
	if until < len(list) {
		data.Next = address(data.Sort, until+pageSize)
	}
	data.Count = strconv.Itoa(len(list))
	if len(list) != total {
		data.Count += " sur " + strconv.Itoa(total)
	}
	data.Only = &sectionView{section: s, Total: total, Tiles: r.tiles(ctx, s, list[from:until], l)}
}

var categoriesTemplate = extension.Page("categories", funcs, `
{{- define "categorie-tuiles"}}
{{- range .Tiles}}
<li><a class="mosaune-categorie" href="{{.Href}}"><span class="mosaune-categorie-texte"><span class="mosaune-categorie-nom">{{.Name}}</span> <span class="mosaune-categorie-nombre">{{.Count}}</span></span><span class="mosaune-categorie-affiches" aria-hidden="true">{{range .Posters}}<span class="mosaune-jaquette" data-teinte="{{.Tint}}">{{with .Image}}<img src="{{.}}" alt="" loading="lazy" decoding="async">{{end}}</span>{{end}}</span></a></li>
{{- end}}
{{- end}}
{{- define "categorie-personnes"}}
{{- range .Tiles}}
<li class="mosaune-personne"><a class="mosaune-personne-lien" href="{{.Href}}"><span class="mosaune-portrait" aria-hidden="true">{{if .Portrait}}<img src="{{.Portrait}}" alt="" width="185" height="278" loading="lazy" decoding="async">{{else}}{{.Initial}}{{end}}</span><span class="mosaune-personne-nom">{{.Name}}</span> <span class="mosaune-personne-role">{{.Count}}</span></a></li>
{{- end}}
{{- end}}`+cardTemplate+`
{{- template "debut" .Shell}}
{{- template "tete" .}}
{{- with .Only}}
<p class="mosaune-fil"><a href="categories" data-icone="retour">Catégories</a></p>
<div class="mosaune-section-tete">
<h2 id="titre-{{.Name}}">{{.Title}} <small id="nombre" class="mosaune-discret" role="status" data-mosaune-suivi>{{$.Count}}</small></h2>
<nav id="ordre" class="mosaune-actions" aria-label="Ordre">
{{- range $.Sorts}}<a class="mosaune-bouton" href="{{.Href}}"{{if .Current}} aria-current="true"{{end}}>{{.Title}}</a>{{end -}}
</nav>
</div>
<form id="chercher" method="get" action="categories" class="mosaune-champs-ligne" role="search">
<input type="hidden" name="par" value="{{.Name}}">
{{- with $.Sort}}<input type="hidden" name="tri" value="{{.}}">{{end}}
<p><label for="q">{{.Search}}</label>
<input type="search" id="q" name="q" value="{{$.Query}}" maxlength="200" autocomplete="off"></p>
<p class="mosaune-champs-bouton"><button type="submit" class="mosaune-bouton">Chercher</button></p>
</form>
{{- if .Tiles}}
<ul id="categories" class="{{if eq .Shape "personnes"}}mosaune-personnes{{else}}mosaune-categories{{end}}" aria-labelledby="titre-{{.Name}}" data-mosaune-avant="{{$.Before}}" data-mosaune-classement="{{$.Ranking}}">
{{- if eq .Shape "personnes"}}{{template "categorie-personnes" .}}{{else}}{{template "categorie-tuiles" .}}{{end}}
</ul>
{{- with $.Next}}
<p class="mosaune-suite" data-mosaune-suite="categories"><a class="mosaune-bouton" href="{{.}}">Afficher la suite</a></p>
{{- end}}
{{- else}}
<p class="mosaune-panneau">{{if $.Query}}Rien ne correspond à « {{$.Query}} ».{{else}}Rien n’est encore connu ici.{{end}}</p>
{{- end}}
{{- else}}
{{- range .Sections}}
<section class="mosaune-section" aria-labelledby="titre-{{.Name}}">
{{- if .More}}
<div class="mosaune-section-tete"><h2 id="titre-{{.Name}}">{{.Title}}</h2><a class="mosaune-bouton" id="tous-{{.Name}}" href="{{.More}}">{{.All}} ({{.Total}})</a></div>
{{- else}}
<h2 id="titre-{{.Name}}">{{.Title}}</h2>
{{- end}}
{{- if eq .Shape "personnes"}}
<ul id="categories-{{.Name}}" class="mosaune-rangee">{{template "categorie-personnes" .}}
</ul>
{{- else if eq .Shape "puces"}}
<ul id="categories-{{.Name}}" class="mosaune-puces">
{{- range .Tiles}}
<li><a class="mosaune-puce" href="{{.Href}}"><span>{{.Name}} <small class="mosaune-discret" aria-hidden="true">{{.Number}}</small><span class="mosaune-invisible"> : {{.Count}}</span></span></a></li>
{{- end}}
</ul>
{{- else}}
<ul id="categories-{{.Name}}" class="mosaune-categories">{{template "categorie-tuiles" .}}
</ul>
{{- end}}
</section>
{{- else}}
<p class="mosaune-panneau">Aucune catégorie pour l’instant : elles viennent de l’année du dossier de chaque film et de sa fiche.</p>
{{- end}}
{{- end}}
{{- template "fin" .Shell}}`)
