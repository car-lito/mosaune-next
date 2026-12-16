package core

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"mosaune/internal/extension"
)

// The search reads the kernel's index and asks the online sources
// (extension.Searcher). Its parameters are those of the search panel of the
// shell, all optional:
//
//	q        words of the title (at most 200 characters)
//	type     kinds of the library searched, repeated (film…)
//	source   online sources searched, repeated (identifier of the extension)
//	de, a    years, from and to, included
//	tri      pertinence (default with words), titre, recent, ancien: the
//	         order of the library; each source keeps its own order
//	filtres  set by the panel ("1"): the boxes are read as they are, a type
//	         or source missing is not searched. Without it (an address
//	         typed or linked), a missing type or source means every one.
//
// GET /recherche shows the page; GET /api/recherche answers the panel while
// the user types. A value that cannot be used is ignored and said so.

const (
	maxQuery      = 200
	maxResults    = 500
	maxLive       = 8
	maxFromSource = 40
	sourceWait    = 5 * time.Second
	minYear       = 1870
	maxYear       = 2200
)

// searchRequest is a search as read from the address.
type searchRequest struct {
	query
	Sources map[string]bool
	Notes   []string
}

// hit is one result, of the library or of a source.
type hit struct {
	Title     string `json:"title"`
	Year      int    `json:"year,omitempty"`
	Kind      string `json:"kind"`
	KindTitle string `json:"kindTitle,omitempty"`
	Href      string `json:"href"`
	Image     string `json:"image,omitempty"`
	External  bool   `json:"external,omitempty"`
	InLibrary bool   `json:"inLibrary,omitempty"`
	// Source names the source of a result not in the library.
	Source string `json:"source,omitempty"`
	Tint   int    `json:"tint"`
}

// results is one list: the items of the library first, then the results of
// the sources that are not in the library, each item once.
type results struct {
	Items []hit `json:"items"`
	// More: some results were left out to keep the list short.
	More     bool      `json:"more,omitempty"`
	Problems []problem `json:"problems,omitempty"`
}

// problem is a source that could not answer.
type problem struct {
	Source  string `json:"source"`
	Problem string `json:"problem"`
}

var orderNames = map[string]string{
	orderRelevance: "pertinence",
	orderTitle:     "titre",
	orderRecent:    "plus récents d’abord",
	orderOldest:    "plus anciens d’abord",
}

// kindTitles names the kinds of the library after the sections listing
// them.
func kindTitles(nav []extension.NavEntry) map[string]string {
	out := map[string]string{}
	for _, e := range nav {
		if e.Lists != "" && e.Kind == extension.SectionMain && out[e.Lists] == "" {
			out[e.Lists] = e.Title
		}
	}
	// The other kinds a section shows (Films: the actors) come after, so that
	// a section listing a kind keeps its name for it.
	for _, e := range nav {
		for _, a := range e.Also {
			if e.Kind == extension.SectionMain && out[a.Kind] == "" {
				out[a.Kind] = a.Title
			}
		}
	}
	return out
}

// readSearch reads the parameters, with a note for each value ignored.
func readSearch(p url.Values, kinds map[string]string, sources []extension.Source) searchRequest {
	r := searchRequest{query: query{Order: orderRelevance}}
	note := func(s string) {
		for _, n := range r.Notes {
			if n == s {
				return
			}
		}
		r.Notes = append(r.Notes, s)
	}
	if t := strings.TrimSpace(p.Get("q")); t != "" {
		if !utf8.ValidString(t) || utf8.RuneCountInString(t) > maxQuery {
			note("Texte de recherche trop long : ignoré.")
		} else {
			r.Text = t
		}
	}
	explicit := p.Has("filtres")
	r.Kinds = map[string]bool{}
	for _, k := range p["type"] {
		if kinds[k] == "" {
			note("Aucune rubrique installée ne liste ce type d’élément : filtre ignoré.")
			continue
		}
		r.Kinds[k] = true
	}
	if len(r.Kinds) == 0 && !explicit {
		for k := range kinds {
			r.Kinds[k] = true
		}
	}
	known := map[string]bool{}
	for _, s := range sources {
		known[s.ID] = true
	}
	r.Sources = map[string]bool{}
	for _, s := range p["source"] {
		if !known[s] {
			note("Source de recherche inconnue : ignorée.")
			continue
		}
		r.Sources[s] = true
	}
	if len(p["source"]) == 0 && !explicit {
		r.Sources = known
	}
	year := func(name, label string) int {
		v := strings.TrimSpace(p.Get(name))
		if v == "" {
			return 0
		}
		y, err := strconv.Atoi(v)
		if err != nil || len(v) != 4 || y < minYear || y > maxYear {
			note(label + " invalide (quatre chiffres, de 1870 à 2200) : ignorée.")
			return 0
		}
		return y
	}
	r.From = year("de", "Année de début")
	r.To = year("a", "Année de fin")
	if r.From != 0 && r.To != 0 && r.From > r.To {
		r.From, r.To = r.To, r.From
	}
	if o := p.Get("tri"); o != "" {
		if orderNames[o] != "" {
			r.Order = o
		} else {
			note("Tri inconnu : ignoré.")
		}
	}
	return r
}

// href is the address of the search page for r.
func (r searchRequest) href() string {
	v := url.Values{"filtres": {"1"}}
	if r.Text != "" {
		v.Set("q", r.Text)
	}
	for k := range r.Kinds {
		v.Add("type", k)
	}
	for s := range r.Sources {
		v.Add("source", s)
	}
	if r.From != 0 {
		v.Set("de", strconv.Itoa(r.From))
	}
	if r.To != 0 {
		v.Set("a", strconv.Itoa(r.To))
	}
	if r.Order != orderRelevance {
		v.Set("tri", r.Order)
	}
	return extension.SearchPath + "?" + v.Encode()
}

func (r searchRequest) yearOK(y int) bool {
	if r.From == 0 && r.To == 0 {
		return true
	}
	return y != 0 && (r.From == 0 || y >= r.From) && (r.To == 0 || y <= r.To)
}

// run searches the library and the sources, and makes one list of them. The
// sources need words.
//
// The items of the library come first: those the words match, in the order
// chosen, then those the sources found under another title. A result of a
// source whose address is the page of an item of the index is that item: it
// is shown once, with the title, year and image of the library (the title
// chosen by the user, not the source's). Any other result of a source is
// shown after, in the order of its source, once per address: two different
// films with the same title stay two lines.
func (s *Server) run(ctx context.Context, r searchRequest, kinds map[string]string, libraryMax, sourceMax int) results {
	out := results{Items: []hit{}}
	if s.Extensions == nil {
		return out
	}
	seen := map[string]bool{} // addresses already listed
	addEntry := func(e extension.Entry) {
		seen[e.Href] = true
		h := hit{Title: e.Title, Year: e.Year, Kind: e.Kind, Href: e.Href, InLibrary: true, Tint: tint(e.ID), Image: s.Extensions.Image(ctx, e.Ref)}
		if len(r.Kinds) > 1 {
			h.KindTitle = kinds[e.Kind]
		}
		out.Items = append(out.Items, h)
	}
	if len(r.Kinds) > 0 {
		found := s.Extensions.search(r.query)
		if len(found) > libraryMax {
			found, out.More = found[:libraryMax], true
		}
		for _, e := range found {
			addEntry(e)
		}
	}
	if r.Text == "" || len(r.Sources) == 0 {
		return out
	}
	// A source knows nothing of the years: with years, it is asked for its
	// first maxFromSource results, filtered here, then cut to sourceMax.
	// Its results keep its own order; the order chosen sorts the library.
	ask := sourceMax
	if r.From != 0 || r.To != 0 {
		ask = max(sourceMax, maxFromSource)
	}
	var others []hit
	for _, res := range s.Extensions.searchSourcesOf(ctx, r.Sources, r.Kinds, r.Text, ask, sourceWait) {
		if res.Problem != "" {
			out.Problems = append(out.Problems, problem{Source: res.Source.Name, Problem: res.Problem})
		}
		shown := 0
		for _, x := range res.Results {
			if !x.External {
				if e, ok := s.Extensions.catalog.at(x.Href); ok {
					// Filtered by its own year, as the library is.
					if !seen[e.Href] && r.yearOK(e.Year) {
						addEntry(e)
					}
					continue
				}
			}
			if seen[x.Href] || !r.yearOK(x.Year) {
				continue
			}
			if shown == sourceMax {
				out.More = true
				continue
			}
			seen[x.Href] = true
			shown++
			h := hit{Title: x.Title, Year: x.Year, Kind: x.Kind, Href: x.Href, Image: x.Image, External: x.External, Source: res.Source.Name, Tint: tint(x.Title)}
			if len(r.Kinds) > 1 {
				h.KindTitle = kinds[x.Kind] // as for the library
			}
			others = append(others, h)
		}
	}
	out.Items = append(out.Items, others...)
	return out
}

func (s *Server) services() extension.Services {
	if s.Extensions == nil {
		return nil
	}
	return s.Extensions
}

func (s *Server) context(r *http.Request) (map[string]string, []extension.Source) {
	if s.Extensions == nil {
		return nil, nil
	}
	return kindTitles(s.Extensions.Navigation()), s.Extensions.Sources()
}

// searchJSON answers the panel while the user types. With etape=bibliotheque
// it answers from the library only, at once, and says whether the sources
// are still to be asked (Later): the panel shows the library, then asks
// again without etape for the whole list, so that a slow or absent source
// never holds the library back.
func (s *Server) searchJSON(w http.ResponseWriter, req *http.Request) {
	kinds, sources := s.context(req)
	r := readSearch(req.URL.Query(), kinds, sources)
	out := struct {
		results
		// Nowhere: no box of the filter is checked.
		Nowhere bool     `json:"nowhere,omitempty"`
		All     string   `json:"all"`
		Notes   []string `json:"notes,omitempty"`
		// Later: the sources were left for a second request.
		Later bool `json:"later,omitempty"`
	}{results: results{Items: []hit{}}, Nowhere: len(r.Kinds) == 0 && len(r.Sources) == 0, All: r.href(), Notes: r.Notes}
	if r.Text != "" {
		if req.URL.Query().Get("etape") == "bibliotheque" && len(r.Sources) > 0 {
			out.Later = true
			r.Sources = nil
		}
		out.results = s.run(req.Context(), r, kinds, maxLive, maxLive)
	}
	if req.Context().Err() != nil {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) searchPage(w http.ResponseWriter, req *http.Request) {
	kinds, sources := s.context(req)
	r := readSearch(req.URL.Query(), kinds, sources)
	asked := r.Text != "" || r.From != 0 || r.To != 0 || req.URL.Query().Has("type")
	var found results
	if asked {
		found = s.run(req.Context(), r, kinds, maxResults, maxFromSource)
	}
	if req.Context().Err() != nil {
		return
	}
	shell := extension.NewShell(req, s.services(), "Recherche")
	state := &extension.SearchState{Query: r.Text, Kinds: r.Kinds, Sources: r.Sources}
	if r.From != 0 {
		state.From = strconv.Itoa(r.From)
	}
	if r.To != 0 {
		state.To = strconv.Itoa(r.To)
	}
	shell.Search = state

	// Where the search looked, in the order of the panel.
	var where []string
	for _, c := range shell.SearchKinds() {
		if c.Checked {
			where = append(where, c.Title)
		}
	}
	for _, c := range shell.SearchSources() {
		if c.Checked {
			where = append(where, c.Title)
		}
	}
	switch {
	case state.From != "" && state.To != "" && state.From == state.To:
		where = append(where, "année "+state.From)
	case state.From != "" && state.To != "":
		where = append(where, state.From+" – "+state.To)
	case state.From != "":
		where = append(where, "depuis "+state.From)
	case state.To != "":
		where = append(where, "jusqu’à "+state.To)
	}
	if r.Order != orderRelevance {
		where = append(where, "tri : "+orderNames[r.Order])
	}
	data := struct {
		Shell   extension.Shell
		Text    string
		Asked   bool
		Where   string
		Results results
		Notes   []string
	}{Shell: shell, Text: r.Text, Asked: asked, Where: strings.Join(where, " · "), Results: found, Notes: r.Notes}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = searchTemplate.Execute(w, data)
}

// tint picks one of the theme's six jacket tints, the same as the section's
// own pages for the same item.
func tint(id string) int {
	h := fnv.New32a()
	h.Write([]byte(id))
	return int(h.Sum32() % 6)
}

var searchTemplate = extension.Page("search", template.FuncMap{}, `
{{- define "carte"}}<a class="mosaune-carte" href="{{.Href}}"{{if .External}} target="_blank" rel="noopener noreferrer"{{end}}><span class="mosaune-jaquette" data-teinte="{{.Tint}}">{{if .Image}}<img src="{{.Image}}" alt="" loading="lazy">{{else}}<span aria-hidden="true">{{.Title}}</span>{{end}}</span><span class="mosaune-carte-titre">{{.Title}}{{if .InLibrary}} {{template "present"}}{{end}}</span>{{if .Year}}<span class="mosaune-carte-annee">{{.Year}}</span>{{end}}{{with .KindTitle}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}{{with .Source}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}</a>{{end}}
{{- define "present"}}<span class="mosaune-present" data-icone="present" role="img" aria-label="Dans la bibliothèque" title="Dans la bibliothèque"></span>{{end}}
{{- template "debut" .Shell}}
<header class="mosaune-entete">
<div>
<h1>Recherche{{with .Text}} : « {{.}} »{{end}}</h1>
<p id="nombre" class="mosaune-discret">
{{- if .Asked}}Dans : {{.Where}}{{else}}Tapez un titre dans la recherche (bouton « Rechercher » de la barre, ou touche /).{{end}}</p>
</div>
<button type="button" class="mosaune-bouton" data-icone="recherche" popovertarget="mosaune-recherche">{{if .Asked}}Modifier la recherche{{else}}Rechercher{{end}}</button>
</header>
{{- range .Notes}}
<p class="mosaune-alerte mosaune-bloc" role="status" data-mosaune-notification="info">{{.}}</p>
{{- end}}
{{- if .Asked}}
{{- with .Results}}
{{- range .Problems}}
<p class="mosaune-discret">{{.Source}} : recherche impossible ({{.Problem}}).</p>
{{- end}}
{{- if .Items}}
{{- if .More}}
<p class="mosaune-discret">{{len .Items}} premiers résultats affichés.</p>
{{- end}}
<ul id="resultats" class="mosaune-grille">
{{- range .Items}}
<li>{{template "carte" .}}</li>
{{- end}}
</ul>
{{- else}}
<p class="mosaune-discret">Aucun résultat.</p>
{{- end}}
{{- end}}
{{- end}}
{{- template "fin" .Shell}}`)
