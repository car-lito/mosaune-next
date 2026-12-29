package extension

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"
)

// Shell is the frame shared by every page of Mosaune: the side bar with the
// installed sections, the theme and the kernel scripts. A page template
// starts with {{template "debut" .Shell}} and ends with {{template "fin"
// .Shell}}; see Page. Its look comes only from the theme tokens and the
// mosaune-* classes documented in docs/themes.md.
type Shell struct {
	Title   string     // content of <title>
	Nav     []NavEntry // from Services.Navigation
	Scripts []string   // module scripts the page needs (player, details…)
	// Waits: the page is shown only once complete. Each element waiting for
	// a source carries data-mosaune-preparer, removed by the script that fills
	// it, whatever the outcome; until then the kernel shows its loading
	// screen, for ten seconds at most (docs/themes.md).
	Waits bool
	// View names a page whose address only changes the settings (sort,
	// filters): going from one to the other keeps every element they share.
	// "" for the other pages.
	View string
	path string // address of the page, to mark the current entry

	// Search is set by the kernel's search page only: the search shown,
	// kept in the search panel. Elsewhere the panel starts from the scope of
	// the page.
	Search *SearchState

	sources []Source
}

// Tab is a page of a section, in the line of links under its title: each has
// its own address. {{template "pages" .Tabs}} shows them (see Page).
type Tab struct {
	Title, Href string
	Current     bool
}

// SearchState is a search as the panel shows it.
type SearchState struct {
	Query    string
	From, To string
	Kinds    map[string]bool // kinds of the library searched
	Sources  map[string]bool // online sources searched
}

// SearchPath is the address of the kernel's search page.
const SearchPath = "/recherche"

// SettingsPath is the address of the kernel's settings. Every section of the
// kind SectionSettings is shown there, at its own address.
const SettingsPath = "/parametres"

// The kernel's own settings, before and after those of the extensions.
var (
	firstSettings = []NavEntry{
		{Title: "Général", Href: SettingsPath, Kind: SectionSettings},
		{Title: "Apparence", Href: SettingsPath + "/apparence", Kind: SectionSettings, Scope: ScopeBrowser},
	}
	lastSettings = []NavEntry{{Title: "Extensions", Href: SettingsPath + "/extensions", Kind: SectionSettings}}
)

// Scope is the kind of item a search from this page looks for, with the
// title of the section that lists it, and the other kinds it shows.
type Scope struct {
	Kind, Title string
	Also        []Listed
}

// has tells whether a search from the page looks for this kind.
func (sc Scope) has(kind string) bool {
	if sc.Kind == kind {
		return true
	}
	for _, a := range sc.Also {
		if a.Kind == kind {
			return true
		}
	}
	return false
}

// Scope returns the kinds shown by the section holding the page: a search
// started there looks only for them. Nil elsewhere.
func (s Shell) Scope() *Scope {
	if s.path == SearchPath {
		return nil
	}
	for _, it := range s.Main() {
		if it.Current && it.Lists != "" {
			return &Scope{Kind: it.Lists, Title: it.Title, Also: it.Also}
		}
	}
	return nil
}

// Choice is a box of the search filters.
type Choice struct {
	Value, Title string
	Checked      bool
}

// SearchKinds lists the kinds of the library the filters offer: those the
// sections list, checked as the search shown, or as the scope of the page.
func (s Shell) SearchKinds() []Choice {
	scope := s.Scope()
	seen := map[string]bool{}
	var out []Choice
	add := func(kind, title string) {
		if seen[kind] {
			return
		}
		seen[kind] = true
		c := Choice{Value: kind, Title: title, Checked: true}
		switch {
		case s.Search != nil:
			c.Checked = s.Search.Kinds[kind]
		case scope != nil:
			c.Checked = scope.has(kind)
		}
		out = append(out, c)
	}
	for _, e := range s.Nav {
		if e.Lists != "" && e.Kind == SectionMain {
			add(e.Lists, e.Title)
		}
	}
	// The other kinds the sections show (Films: Acteurs), after those they
	// list.
	for _, e := range s.Nav {
		if e.Lists != "" && e.Kind == SectionMain {
			for _, a := range e.Also {
				add(a.Kind, a.Title)
			}
		}
	}
	return out
}

// SearchSources lists the online sources the filters offer. A search started
// from a section checks the sources that find items of its kind
// (KindSearcher): TMDB in Films, none in Musique while no source says it
// finds music. Elsewhere every source is checked; on the search page, those
// of the search shown.
func (s Shell) SearchSources() []Choice {
	scope := s.Scope()
	var out []Choice
	for _, src := range s.sources {
		c := Choice{Value: src.ID, Title: src.Name, Checked: scope == nil || src.Covers(scope.Kind)}
		if s.Search != nil {
			c.Checked = s.Search.Sources[src.ID]
		}
		out = append(out, c)
	}
	return out
}

// Query is the text of the search shown, "" elsewhere.
func (s Shell) Query() string {
	if s.Search == nil {
		return ""
	}
	return s.Search.Query
}

// FromYear and ToYear are the year filters of the search shown.
func (s Shell) FromYear() string {
	if s.Search == nil {
		return ""
	}
	return s.Search.From
}

func (s Shell) ToYear() string {
	if s.Search == nil {
		return ""
	}
	return s.Search.To
}

// Build identifies the running build in the pages; set by the kernel.
var Build string

// Build is that of the kernel, for the templates.
func (Shell) Build() string { return Build }

// NewShell prepares the frame of a page answering req.
func NewShell(req *http.Request, services Services, title string, scripts ...string) Shell {
	s := Shell{Title: title, Scripts: scripts}
	if services != nil {
		s.Nav = services.Navigation()
		s.sources = services.Sources()
	}
	if req != nil {
		// The kernel removes /x/<id> from URL.Path before calling the
		// extension; RequestURI keeps the address the browser asked for.
		s.path = req.URL.Path
		if u, err := url.ParseRequestURI(req.RequestURI); err == nil && req.RequestURI != "" {
			s.path = u.Path
		}
	}
	return s
}

// Home reports whether the page is the home page.
func (s Shell) Home() bool { return s.path == "/" }

// Main lists the library sections.
func (s Shell) Main() []NavItem { return s.items(SectionMain) }

// Settings lists the settings pages: the kernel's, and between them those of
// the running extensions.
func (s Shell) Settings() []NavItem {
	own := func(list []NavEntry) (out []NavItem) {
		for _, e := range list {
			out = append(out, NavItem{NavEntry: e, Current: s.path == e.Href})
		}
		return out
	}
	return append(append(own(firstSettings), s.items(SectionSettings)...), own(lastSettings)...)
}

// InSettings reports whether the page is a settings page: the shell then
// draws the list of all of them beside it.
func (s Shell) InSettings() bool {
	for _, it := range s.Settings() {
		if it.Current {
			return true
		}
	}
	return false
}

// OfBrowser: these settings are kept by this browser only.
func (it NavItem) OfBrowser() bool { return it.Scope == ScopeBrowser }

// NavItem is an entry of the side bar, marked when it holds the page.
type NavItem struct {
	NavEntry
	Current bool
}

func (s Shell) items(kind string) []NavItem {
	best := ""
	for _, e := range s.Nav {
		if strings.HasPrefix(s.path, e.Href) && len(e.Href) > len(best) {
			best = e.Href
		}
	}
	var out []NavItem
	for _, e := range s.Nav {
		if e.Kind == kind {
			out = append(out, NavItem{NavEntry: e, Current: best != "" && e.Href == best})
		}
	}
	return out
}

// Page parses a page template that can use the shell's "debut" and "fin",
// and "attente": the kernel's waiting mark, given what is awaited as text
// for screen readers ({{template "attente" "Chargement de la fiche…"}}).
// The extension that owns the page puts it where content will come; it
// holds one line there, shows only after a short delay, and is removed by
// whatever fills the place (marked data-mosaune-attente). See docs/themes.md.
func Page(name string, funcs template.FuncMap, text string) *template.Template {
	t := template.Must(shell.Clone())
	return template.Must(t.New(name).Funcs(funcs).Parse(text))
}

var shell = template.Must(template.New("shell").Parse(`
{{- define "attente" -}}
<span class="mosaune-attente" data-mosaune-attente role="status"><span class="mosaune-invisible">{{.}}</span></span>
{{- end}}
{{- define "pages" -}}
<nav class="mosaune-pages" data-mosaune-pages aria-label="Pages de la rubrique"><ul>
{{- range .}}
<li><a href="{{.Href}}"{{if .Current}} aria-current="page"{{end}}>{{.Title}}</a></li>
{{- end}}
</ul></nav>
{{- end}}
{{- define "debut" -}}
<!doctype html>
<html lang="fr" data-mosaune-version="{{.Build}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<link rel="stylesheet" href="/noyau/theme.css">
<script src="/noyau/apparence.js"></script>
<script type="module" src="/noyau/mosaune.js"></script>
<script type="module" src="/noyau/interface.js"></script>
<script type="module" src="/noyau/notifications.js"></script>
<script type="module" src="/noyau/recherche.js"></script>
{{- range .Scripts}}
<script type="module" src="{{.}}"></script>
{{- end}}
</head>
<body class="mosaune">
<a class="mosaune-evitement" href="#contenu">Aller au contenu</a>
<nav class="mosaune-barre" aria-label="Navigation principale">
<a class="mosaune-logo" href="/"><span class="mosaune-logo-marque" aria-hidden="true"></span>Mosaune</a>
<button type="button" class="mosaune-barre-bascule" data-icone="barre-reduire" data-mosaune-barre-bascule data-mosaune-garder aria-label="Réduire la barre latérale" title="Réduire la barre latérale" hidden></button>
<ul class="mosaune-barre-liens">
<li><button type="button" class="mosaune-recherche-bouton" data-icone="recherche" popovertarget="mosaune-recherche" aria-keyshortcuts="/ Control+K" title="Rechercher (/ ou Ctrl+K)">Rechercher<kbd aria-hidden="true">/</kbd></button></li>
<li><a href="/" data-icone="accueil"{{if .Home}} aria-current="page"{{end}}>Accueil</a></li>
{{- range .Main}}
<li><a href="{{.Href}}" data-icone="{{.Icon}}"{{if .Current}} aria-current="page"{{end}}>{{.Title}}</a></li>
{{- end}}
</ul>
<ul class="mosaune-barre-liens mosaune-barre-parametres">
<li><a href="/parametres" data-icone="reglages"{{if .InSettings}} aria-current="page"{{end}}>Paramètres</a></li>
</ul>
</nav>
<div id="mosaune-recherche" class="mosaune-recherche" popover aria-label="Recherche">
<form class="mosaune-recherche-forme" role="search" method="get" action="/recherche">
<input type="hidden" name="filtres" value="1">
<label class="mosaune-recherche-champ" data-icone="recherche"><span class="mosaune-invisible">Rechercher</span><input type="search" name="q" value="{{.Query}}" placeholder="{{with .Scope}}Rechercher dans {{.Title}}{{else}}Rechercher{{end}}" maxlength="200" autocomplete="off" spellcheck="false" enterkeyhint="search" role="combobox" aria-expanded="false" aria-controls="mosaune-recherche-resultats" aria-autocomplete="list"></label>
<button type="button" class="mosaune-recherche-filtre" data-icone="filtre" popovertarget="mosaune-recherche-menu" aria-label="Filtres de la recherche" title="Filtres"></button>
<div id="mosaune-recherche-menu" class="mosaune-menu" popover>
<p class="mosaune-menu-titre">Rechercher dans</p>
{{- with .SearchKinds}}
<fieldset class="mosaune-menu-groupe"><legend>Bibliothèque</legend>
{{- range .}}
<label class="mosaune-menu-choix"><input type="checkbox" name="type" value="{{.Value}}"{{if .Checked}} checked{{end}}>{{.Title}}</label>
{{- end}}
</fieldset>
{{- end}}
{{- with .SearchSources}}
<fieldset class="mosaune-menu-groupe"><legend>En ligne</legend>
{{- range .}}
<label class="mosaune-menu-choix"><input type="checkbox" name="source" value="{{.Value}}"{{if .Checked}} checked{{end}}>{{.Title}}</label>
{{- end}}
</fieldset>
{{- end}}
<fieldset class="mosaune-menu-groupe mosaune-menu-annees"><legend>Années</legend>
<label><span class="mosaune-invisible">De l’année</span><input type="text" name="de" value="{{.FromYear}}" placeholder="De" inputmode="numeric" pattern="[0-9]{4}" maxlength="4" autocomplete="off"></label>
<span aria-hidden="true">–</span>
<label><span class="mosaune-invisible">À l’année</span><input type="text" name="a" value="{{.ToYear}}" placeholder="À" inputmode="numeric" pattern="[0-9]{4}" maxlength="4" autocomplete="off"></label>
</fieldset>
</div>
</form>
<div id="mosaune-recherche-resultats" class="mosaune-recherche-resultats" data-mosaune-garder role="listbox" aria-label="Résultats de la recherche"></div>
</div><main id="contenu" class="mosaune-contenu"{{with .View}} data-mosaune-vue="{{.}}"{{end}}{{if .Waits}} data-mosaune-preparation{{end}}>
{{- if .InSettings}}
<div class="mosaune-parametres">
<p class="mosaune-parametres-titre">Paramètres</p>
<nav class="mosaune-parametres-menu" aria-label="Rubriques des paramètres" data-mosaune-commun="parametres"><ul>
{{- range .Settings}}
<li><a href="{{.Href}}"{{if .Current}} aria-current="page"{{end}}>{{.Title}}{{if .OfBrowser}} <small>ce navigateur</small>{{end}}</a></li>
{{- end}}
</ul></nav>
<div class="mosaune-parametres-page">
{{- end}}
{{- end}}
{{- define "fin"}}
{{- if .InSettings}}
</div>
</div>
{{- end}}
</main>
</body>
</html>
{{end}}`))
