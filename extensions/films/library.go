package films

import (
	"hash/fnv"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"mosaune/internal/extension"
)

// Bibliothèque: every film of the server, sorted and filtered by the address
// of the page. The display (sort, order, size) is also kept in a cookie of
// this browser, until accounts exist; the filters are not.

const (
	pageSize      = 120 // films sent at once; the next ones as one scrolls
	displayCookie = "mosaune-films-affichage"
	maxPeople     = 150 // actors, directors or studios offered in a list
)

// sizeOption is a way to show the films; asList is one line for each, with
// its details.
type sizeOption struct{ Value, Title, Icon, Href string }

const (
	asList      = "liste"
	defaultSize = "normale"
)

var sizes = []sizeOption{
	{Value: "petite", Title: "Petites affiches", Icon: "grille-petite"},
	{Value: defaultSize, Title: "Moyennes affiches", Icon: "grille-moyenne"},
	{Value: "grande", Title: "Grandes affiches", Icon: "grille-grande"},
	{Value: asList, Title: "Liste", Icon: "liste"},
}

type display struct{ Sort, Order, Size string }

func (d *display) valid() {
	ok := false
	for _, s := range sorts {
		ok = ok || s.Value == d.Sort
	}
	if !ok {
		d.Sort, d.Order = sortTitle, ascending
	}
	if d.Order != ascending && d.Order != descending {
		d.Order = naturalOrder(d.Sort)
	}
	for _, s := range sizes {
		if s.Value == d.Size {
			return
		}
	}
	d.Size = defaultSize
}

// readDisplay: what the address asks goes before what was kept.
func readDisplay(req *http.Request) (d display) {
	if c, err := req.Cookie(displayCookie); err == nil {
		if p := strings.Split(c.Value, "."); len(p) == 3 {
			d = display{p[0], p[1], p[2]}
		}
	}
	d.valid()
	q := req.URL.Query()
	if v := q.Get("tri"); v != "" {
		d.Sort, d.Order = v, ""
	}
	if v := q.Get("ordre"); v != "" {
		d.Order = v
	}
	// Another sort chosen in the form: its natural order.
	// The order chosen just after the sort, before the page followed, stays.
	if was := q.Get("tri-affiche"); was != "" && was != d.Sort && q.Get("ordre-choisi") == "" {
		d.Order = ""
	}
	if v := q.Get("taille"); v != "" {
		d.Size = v
	}
	d.valid()
	return d
}

// A dimension is one way to filter. values gives, for a film, the keys it
// answers to with their titles.
type dimension struct {
	Name, Title, All string
	values           func(entry) []extension.Named
	less             func(a, b option) bool // nil: by title
	limit            int
}

func plain(names ...string) []extension.Named {
	out := make([]extension.Named, len(names))
	for i, n := range names {
		out[i] = extension.Named{ID: n, Name: n}
	}
	return out
}

func recentFirst(a, b option) bool { return a.Value > b.Value }

var dimensions = []dimension{
	{Name: "genre", Title: "Genre", All: "Tous", values: func(e entry) []extension.Named { return plain(e.Facts.Genres...) }},
	{Name: "decennie", Title: "Décennie", All: "Toutes", less: recentFirst, values: func(e entry) []extension.Named {
		if e.Year == 0 {
			return nil
		}
		d := strconv.Itoa(e.Year / 10 * 10)
		return []extension.Named{{ID: d, Name: "Années " + d}}
	}},
	{Name: "annee", Title: "Année", All: "Toutes", less: recentFirst, values: func(e entry) []extension.Named {
		if e.Year == 0 {
			return nil
		}
		return plain(strconv.Itoa(e.Year))
	}},
	{Name: "acteur", Title: "Acteur", All: "Tous", limit: maxPeople, values: func(e entry) []extension.Named { return e.Facts.Actors }},
	{Name: "realisateur", Title: "Réalisateur", All: "Tous", limit: maxPeople, values: func(e entry) []extension.Named { return e.Facts.Directors }},
	{Name: "pays", Title: "Pays", All: "Tous", values: func(e entry) []extension.Named { return e.Facts.Countries }},
	{Name: "studio", Title: "Studio", All: "Tous", limit: maxPeople, values: func(e entry) []extension.Named { return e.Facts.Studios }},
	{Name: "collection", Title: "Collection", All: "Toutes", values: func(e entry) []extension.Named {
		if e.Facts.Collection == "" {
			return e.mine
		}
		// By identifier: two sagas may have the same name.
		saga := extension.Named{ID: e.Facts.CollectionID, Name: e.Facts.Collection, SortName: e.sagaSort}
		if saga.ID == "" {
			saga.ID = saga.Name
		}
		if len(e.mine) == 0 {
			return []extension.Named{saga}
		}
		return append([]extension.Named{saga}, e.mine...)
	}},
}

type option struct {
	Value, Title string
	Count        int
	Selected     bool
	sort         string // name to order by
}

// filterView is a list of choices as the page shows it.
type filterView struct {
	Name, Title, All string
	Options          []option
	More             bool // only the most present are offered
}

// chip is a filter in use, with the address without it.
type chip struct{ Filter, Title, Name, Href string }

const maxFilterValue = 200

func readFilters(q url.Values) map[string]string {
	out := map[string]string{}
	for _, d := range dimensions {
		if v := strings.TrimSpace(q.Get(d.Name)); v != "" && len(v) <= maxFilterValue {
			out[d.Name] = v
		}
	}
	return out
}

func has(values []extension.Named, want string) bool {
	for _, v := range values {
		if v.ID == want {
			return true
		}
	}
	return false
}

// applyFilters keeps the films answering to every filter, and counts for
// each dimension what its other choices would give with the other filters.
func applyFilters(all []entry, filters map[string]string) ([]entry, []filterView) {
	counts := make([]map[string]*option, len(dimensions))
	for i := range counts {
		counts[i] = map[string]*option{}
	}
	var kept []entry
	values := make([][]extension.Named, len(dimensions))
	for _, e := range all {
		missed, last := 0, -1
		for i, d := range dimensions {
			values[i] = d.values(e)
			if want := filters[d.Name]; want != "" && !has(values[i], want) {
				missed++
				last = i
			}
		}
		if missed == 0 {
			kept = append(kept, e)
		}
		if missed > 1 {
			continue
		}
		for i := range dimensions {
			if missed == 1 && i != last {
				continue
			}
			for j, v := range values[i] {
				if has(values[i][:j], v.ID) {
					continue // credited twice
				}
				o := counts[i][v.ID]
				if o == nil {
					o = &option{Value: v.ID, Title: v.Name, sort: v.SortBy()}
					counts[i][v.ID] = o
				}
				o.Count++
			}
		}
	}
	var views []filterView
	for i, d := range dimensions {
		v := filterView{Name: d.Name, Title: d.Title, All: d.All}
		want := filters[d.Name]
		for _, o := range counts[i] {
			o.Selected = o.Value == want
			v.Options = append(v.Options, *o)
		}
		if want != "" && counts[i][want] == nil {
			v.Options = append(v.Options, option{Value: want, Title: valueName(all, d, want), Selected: true, sort: sortNameOf(all, d, want)})
		}
		if len(v.Options) == 0 {
			continue // nothing known: no empty list
		}
		if d.limit > 0 && len(v.Options) > d.limit {
			sort.Slice(v.Options, func(a, b int) bool {
				x, y := v.Options[a], v.Options[b]
				if x.Selected != y.Selected {
					return x.Selected
				}
				if x.Count != y.Count {
					return x.Count > y.Count
				}
				return x.Value < y.Value
			})
			v.Options, v.More = v.Options[:d.limit], true
		}
		less := d.less
		if less == nil {
			less = func(a, b option) bool {
				x, y := extension.Fold(a.sort), extension.Fold(b.sort)
				if x != y {
					return x < y
				}
				return a.Value < b.Value
			}
		}
		sort.Slice(v.Options, func(a, b int) bool { return less(v.Options[a], v.Options[b]) })
		views = append(views, v)
	}
	return kept, views
}

// sortNameOf is the name to order that value by.
func sortNameOf(all []entry, d dimension, want string) string {
	for _, e := range all {
		for _, v := range d.values(e) {
			if v.ID == want {
				return v.SortBy()
			}
		}
	}
	return valueName(all, d, want)
}

// valueName finds the title of a value none of the films kept has.
func valueName(all []entry, d dimension, want string) string {
	for _, e := range all {
		for _, v := range d.values(e) {
			if v.ID == want {
				return v.Name
			}
		}
	}
	if d.Name == "collection" && collectionRef.MatchString(want) {
		return "masquée ou inconnue"
	}
	switch d.Name {
	case "acteur", "realisateur":
		return "personne absente de la bibliothèque"
	case "pays", "studio":
		return "absent de la bibliothèque"
	}
	return want
}

// namedCollection understands the addresses kept from the versions that
// filtered by the name of the collection.
func namedCollection(all []entry, filters map[string]string) {
	want := filters["collection"]
	if want == "" {
		return
	}
	if strings.HasPrefix(want, manualKind+":") {
		return
	}
	found := ""
	for _, e := range all {
		if e.Facts.CollectionID == want {
			return
		}
		if found == "" && (e.Facts.Collection == want || e.sagaName == want) {
			found = e.Facts.CollectionID
		}
	}
	if found != "" {
		filters["collection"] = found
	}
}

func address(filters map[string]string, d display) string {
	q := url.Values{"tri": {d.Sort}, "ordre": {d.Order}, "taille": {d.Size}}
	for k, v := range filters {
		q.Set(k, v)
	}
	return "bibliotheque?" + q.Encode()
}

// rankings sums up the identifiers of the first from films, in order, and of
// the first until ones.
func rankings(list []entry, from, until int) (string, string) {
	return ranking(from, until, func(i int) string { return list[i].ID })
}

func ranking(from, until int, id func(int) string) (string, string) {
	h := fnv.New64a()
	before := ""
	for i := 0; ; i++ {
		if i == from {
			before = strconv.FormatUint(h.Sum64(), 36)
		}
		if i == until {
			return before, strconv.FormatUint(h.Sum64(), 36)
		}
		_, _ = io.WriteString(h, id(i)+"\n")
	}
}

// portion says which of the n elements of a list are sent: up to jusqua, from
// depuis when the page asks for the next ones only.
func portion(q url.Values, n int) (from, until int) {
	asked, _ := strconv.Atoi(q.Get("jusqua"))
	until = min(max(asked, pageSize), n)
	from, _ = strconv.Atoi(q.Get("depuis"))
	return min(max(from, 0), until), until
}

func (r *running) library(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	shows, filters := readDisplay(req), readFilters(q)
	if q.Get("garder") == "1" {
		// Chosen here, not merely followed from a link: kept, then shown at a
		// clean address.
		http.SetCookie(w, &http.Cookie{Name: displayCookie, Value: shows.Sort + "." + shows.Order + "." + shows.Size,
			Path: "/x/" + extID + "/", MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		to := address(filters, shows)
		if n, _ := strconv.Atoi(q.Get("jusqua")); n > pageSize {
			to += "&jusqua=" + strconv.Itoa(n) // another layout of the films already sent
		}
		w.Header().Set("Location", to)
		w.WriteHeader(http.StatusSeeOther)
		return
	}
	all := r.entries(req.Context())
	mine := r.manual.filmCollections()
	for i := range all {
		all[i].mine = mine[all[i].ID]
	}
	namedCollection(all, filters)
	kept, views := applyFilters(all, filters)
	sortEntries(kept, shows.Sort, shows.Order)

	asked, _ := strconv.Atoi(q.Get("jusqua"))
	from, until := portion(q, len(kept))

	// The order of the films before from, and up to until: the page asking for
	// the next ones sees whether the ranking changed since (interface.js).
	before, after := rankings(kept, from, until)

	r.mu.RLock()
	scanned, problem := r.formatTime(r.scanned), r.problem
	r.mu.RUnlock()
	data := struct {
		Shell    extension.Shell
		Tabs     []extension.Tab
		Scanned  string
		Problem  string
		Total    int
		Count    int
		Display  display
		Sorts    []sortOption
		Sizes    []sizeOption
		Filters  []filterView
		Chips    []chip
		Reset    string
		Address  string // the page as shown, whatever its own address leaves to the cookie
		Reverse  string
		Reversed bool // the order shown is the descending one
		Cards    []card
		Next     string // address with more films, "" at the end
		Before   string // ranking of the films already shown, when only the next ones are sent
		Ranking  string // ranking up to the last film sent
	}{
		Shell: extension.NewShell(req, r.env.Services, "Bibliothèque · Films"), Tabs: tabs("Bibliothèque", r.withCollections(all), withCategories(all)),
		Scanned: scanned, Problem: problem, Total: len(all), Count: len(kept),
		Display: shows, Sorts: sorts, Filters: views, Reversed: shows.Order == descending,
		Reset: address(nil, shows), Cards: r.cards(req.Context(), kept[from:until]),
		Before: before, Ranking: after,
	}
	data.Shell.View = "films/bibliotheque"
	data.Address = address(filters, shows)
	if asked > pageSize {
		data.Address += "&jusqua=" + strconv.Itoa(asked)
	}
	// Always there, shown by the list only: choosing another size changes
	// nothing but the layout.
	for i, e := range kept[from:until] {
		data.Cards[i].details(e)
	}
	for _, s := range sizes {
		other := shows
		other.Size = s.Value
		s.Href = address(filters, other) + "&garder=1"
		if until > pageSize {
			s.Href += "&jusqua=" + strconv.Itoa(until)
		}
		data.Sizes = append(data.Sizes, s)
	}
	back := shows
	back.Order = descending
	if data.Reversed {
		back.Order = ascending
	}
	data.Reverse = address(filters, back) + "&garder=1"
	for _, d := range dimensions {
		want := filters[d.Name]
		if want == "" {
			continue
		}
		rest := map[string]string{}
		for k, v := range filters {
			if k != d.Name {
				rest[k] = v
			}
		}
		data.Chips = append(data.Chips, chip{Filter: d.Name, Title: d.Title, Name: valueName(all, d, want), Href: address(rest, shows)})
	}
	if until < len(kept) {
		data.Next = address(filters, shows) + "&jusqua=" + strconv.Itoa(until+pageSize)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = libraryTemplate.Execute(w, data)
}
