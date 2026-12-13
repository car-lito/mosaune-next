package core

import (
	"hash/fnv"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"mosaune/internal/extension"
)

// The search page (GET /recherche) looks through the kernel's index. Its
// parameters are those of a GET form, all optional:
//
//	q     words of the title (at most 200 characters)
//	type  kind of item (film…); set by the side bar from the section shown
//	de, a years, from and to, included
//	tri   pertinence (default with words), titre (default without), recent, ancien
//
// A value that cannot be used is ignored and said so, never guessed.

const (
	maxQuery   = 200
	maxResults = 500
	minYear    = 1870
	maxYear    = 2200
)

// chip is an active filter, with the address of the search without it.
type chip struct {
	Label  string
	Remove string
}

// kindChoice is an entry of the kind filter.
type kindChoice struct {
	Kind, Title string
	Selected    bool
}

type searchResult struct {
	extension.Entry
	Tint  int
	Label string // kind, shown when the search covers several
}

func (s *Server) searchPage(w http.ResponseWriter, r *http.Request) {
	var services extension.Services
	if s.Extensions != nil {
		services = s.Extensions
	}
	params := r.URL.Query()
	q, notes := readQuery(params)

	var nav []extension.NavEntry
	if services != nil {
		nav = services.Navigation()
	}
	titles := map[string]string{}
	var kinds []kindChoice
	for _, e := range nav {
		if e.Lists != "" && e.Kind == extension.SectionMain && titles[e.Lists] == "" {
			titles[e.Lists] = e.Title
			kinds = append(kinds, kindChoice{Kind: e.Lists, Title: e.Title, Selected: e.Lists == q.Kind})
		}
	}
	if q.Kind != "" && titles[q.Kind] == "" {
		notes = append(notes, "Aucune rubrique installée ne liste ce type d’élément : filtre de type ignoré.")
		q.Kind = ""
	}

	asked := q.Text != "" || q.Kind != "" || q.From != 0 || q.To != 0
	var results []searchResult
	total := 0
	if asked && s.Extensions != nil {
		found := s.Extensions.search(q)
		total = len(found)
		if len(found) > maxResults {
			found = found[:maxResults]
		}
		for _, e := range found {
			res := searchResult{Entry: e, Tint: tint(e.ID)}
			if q.Kind == "" {
				res.Label = titles[e.Kind]
			}
			results = append(results, res)
		}
	}

	shell := extension.NewShell(r, services, "Recherche")
	shell.Query, shell.Kind = q.Text, q.Kind
	shell.Keep = keep(q, "q", "type")

	data := struct {
		Shell     extension.Shell
		Query     query
		Asked     bool
		Total     int
		Shown     int
		Results   []searchResult
		Chips     []chip
		Notes     []string
		Kinds     []kindChoice
		From, To  string
		Order     string
		ClearHref string
	}{Shell: shell, Query: q, Asked: asked, Total: total, Shown: len(results), Results: results, Notes: notes, Kinds: kinds, Order: q.Order}
	if q.From != 0 {
		data.From = strconv.Itoa(q.From)
	}
	if q.To != 0 {
		data.To = strconv.Itoa(q.To)
	}
	data.ClearHref = searchHref(query{Text: q.Text, Order: orderRelevance})
	if q.Kind != "" {
		without := q
		without.Kind = ""
		data.Chips = append(data.Chips, chip{Label: titles[q.Kind], Remove: searchHref(without)})
	}
	if q.From != 0 || q.To != 0 {
		without := q
		without.From, without.To = 0, 0
		label := ""
		switch {
		case q.From != 0 && q.To != 0 && q.From == q.To:
			label = "Année " + data.From
		case q.From != 0 && q.To != 0:
			label = data.From + " – " + data.To
		case q.From != 0:
			label = "Depuis " + data.From
		default:
			label = "Jusqu’à " + data.To
		}
		data.Chips = append(data.Chips, chip{Label: label, Remove: searchHref(without)})
	}
	if q.Order != orderRelevance {
		without := q
		without.Order = orderRelevance
		data.Chips = append(data.Chips, chip{Label: "Tri : " + orderNames[q.Order], Remove: searchHref(without)})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = searchTemplate.Execute(w, data)
}

var orderNames = map[string]string{
	orderRelevance: "pertinence",
	orderTitle:     "titre",
	orderRecent:    "plus récents d’abord",
	orderOldest:    "plus anciens d’abord",
}

// readQuery reads the parameters of the search, with a note for each value
// ignored.
func readQuery(p url.Values) (query, []string) {
	q := query{Order: orderRelevance}
	var notes []string
	if t := strings.TrimSpace(p.Get("q")); t != "" {
		if !utf8.ValidString(t) || utf8.RuneCountInString(t) > maxQuery {
			notes = append(notes, "Texte de recherche trop long : ignoré.")
		} else {
			q.Text = t
		}
	}
	if k := p.Get("type"); k != "" {
		if extension.ValidCapability(k) {
			q.Kind = k
		} else {
			notes = append(notes, "Type d’élément invalide : ignoré.")
		}
	}
	year := func(name, label string) int {
		v := strings.TrimSpace(p.Get(name))
		if v == "" {
			return 0
		}
		y, err := strconv.Atoi(v)
		if err != nil || len(v) != 4 || y < minYear || y > maxYear {
			notes = append(notes, label+" invalide (quatre chiffres, de 1870 à 2200) : ignorée.")
			return 0
		}
		return y
	}
	q.From = year("de", "Année de début")
	q.To = year("a", "Année de fin")
	if q.From != 0 && q.To != 0 && q.From > q.To {
		q.From, q.To = q.To, q.From
	}
	if o := p.Get("tri"); o != "" {
		if orderNames[o] != "" {
			q.Order = o
		} else {
			notes = append(notes, "Tri inconnu : ignoré.")
		}
	}
	return q, notes
}

// searchHref is the address of a search.
func searchHref(q query) string {
	v := url.Values{}
	for _, f := range keep(q) {
		v.Set(f.Name, f.Value)
	}
	if len(v) == 0 {
		return extension.SearchPath
	}
	return extension.SearchPath + "?" + v.Encode()
}

// keep lists the parameters of q as fields, except those named.
func keep(q query, except ...string) []extension.Field {
	skip := map[string]bool{}
	for _, e := range except {
		skip[e] = true
	}
	var out []extension.Field
	add := func(name, value string) {
		if value != "" && !skip[name] {
			out = append(out, extension.Field{Name: name, Value: value})
		}
	}
	add("q", q.Text)
	add("type", q.Kind)
	if q.From != 0 {
		add("de", strconv.Itoa(q.From))
	}
	if q.To != 0 {
		add("a", strconv.Itoa(q.To))
	}
	if q.Order != orderRelevance {
		add("tri", q.Order)
	}
	return out
}

// tint picks one of the theme's six jacket tints, the same as the section's
// own pages for the same item.
func tint(id string) int {
	h := fnv.New32a()
	h.Write([]byte(id))
	return int(h.Sum32() % 6)
}

var searchTemplate = extension.Page("search", template.FuncMap{}, `
{{- template "debut" .Shell}}
<header class="mosaune-entete">
<div>
<h1>Recherche</h1>
<p id="nombre" class="mosaune-discret">
{{- if not .Asked}}Tapez un titre dans le champ de recherche, ou choisissez un filtre.
{{- else if .Total}}{{.Total}} résultat(s){{with .Query.Text}} pour « {{.}} »{{end}}{{if lt .Shown .Total}}, {{.Shown}} premiers affichés{{end}}.
{{- else}}Aucun résultat{{with .Query.Text}} pour « {{.}} »{{end}}.{{end}}</p>
</div>
</header>
<div class="mosaune-filtres" role="group" aria-label="Filtres">
{{- range .Chips}}
<a class="mosaune-filtre" href="{{.Remove}}" title="Retirer ce filtre">{{.Label}}<span class="mosaune-filtre-retirer" data-icone="fermer"><span class="mosaune-invisible">(retirer ce filtre)</span></span></a>
{{- end}}
<button type="button" class="mosaune-filtre mosaune-filtre-ajout" data-icone="ajouter" popovertarget="filtres">Filtre</button>
</div>
{{- with .Notes}}
<div class="mosaune-alerte mosaune-bloc" role="status">{{range .}}<p>{{.}}</p>{{end}}</div>
{{- end}}
{{- if .Results}}
<ul id="resultats" class="mosaune-grille">
{{- range .Results}}
<li><a class="mosaune-carte" href="{{.Href}}"><span class="mosaune-jaquette" data-teinte="{{.Tint}}" aria-hidden="true">{{.Title}}</span><span class="mosaune-carte-titre">{{.Title}}</span>{{if .Year}}<span class="mosaune-carte-annee">{{.Year}}</span>{{end}}{{with .Label}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}</a></li>
{{- end}}
</ul>
{{- end}}
<div id="filtres" class="mosaune-fenetre" popover aria-labelledby="filtres-titre">
<div class="mosaune-fenetre-tete">
<h2 id="filtres-titre">Filtres</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="filtres" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
<form method="get" action="/recherche" class="mosaune-formulaire">
{{- with .Query.Text}}
<input type="hidden" name="q" value="{{.}}">
{{- end}}
<p><label for="filtre-type">Type</label>
<select id="filtre-type" name="type">
<option value="">Tout</option>
{{- range .Kinds}}
<option value="{{.Kind}}"{{if .Selected}} selected{{end}}>{{.Title}}</option>
{{- end}}
</select></p>
<fieldset class="mosaune-champs-ligne">
<legend>Année</legend>
<p><label for="filtre-de">De</label>
<input type="text" id="filtre-de" name="de" value="{{.From}}" inputmode="numeric" pattern="[0-9]{4}" maxlength="4" size="6" autocomplete="off"></p>
<p><label for="filtre-a">À</label>
<input type="text" id="filtre-a" name="a" value="{{.To}}" inputmode="numeric" pattern="[0-9]{4}" maxlength="4" size="6" autocomplete="off"></p>
</fieldset>
<p><label for="filtre-tri">Tri</label>
<select id="filtre-tri" name="tri">
<option value="pertinence"{{if eq .Order "pertinence"}} selected{{end}}>Pertinence</option>
<option value="titre"{{if eq .Order "titre"}} selected{{end}}>Titre</option>
<option value="recent"{{if eq .Order "recent"}} selected{{end}}>Plus récents d’abord</option>
<option value="ancien"{{if eq .Order "ancien"}} selected{{end}}>Plus anciens d’abord</option>
</select></p>
<p class="mosaune-fenetre-pied"><a class="mosaune-bouton" href="{{.ClearHref}}">Effacer les filtres</a> <button type="submit" class="mosaune-bouton mosaune-bouton-principal">Appliquer</button></p>
</form>
</div>
{{- template "fin" .Shell}}`)
