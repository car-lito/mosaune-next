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
	path    string     // address of the page, to mark the current entry

	// Set by the kernel's search page only: the text searched, its kind
	// filter and the other filters, kept when the user types a new text.
	Query string
	Kind  string
	Keep  []Field
}

// Field is a hidden field of a form.
type Field struct{ Name, Value string }

// SearchPath is the address of the kernel's search page.
const SearchPath = "/recherche"

// Scope is the kind of item a search from this page looks for, with the
// title of the section that lists it.
type Scope struct{ Kind, Title string }

// Scope returns the search scope of the page: the kind listed by the
// section holding the page, or the filter of the search shown. A page of no
// such section searches everything (nil).
func (s Shell) Scope() *Scope {
	if s.path == SearchPath {
		if s.Kind == "" {
			return nil
		}
		for _, e := range s.Nav {
			if e.Lists == s.Kind {
				return &Scope{Kind: e.Lists, Title: e.Title}
			}
		}
		return &Scope{Kind: s.Kind, Title: s.Kind}
	}
	for _, it := range s.Main() {
		if it.Current && it.Lists != "" {
			return &Scope{Kind: it.Lists, Title: it.Title}
		}
	}
	return nil
}

// NewShell prepares the frame of a page answering req.
func NewShell(req *http.Request, services Services, title string, scripts ...string) Shell {
	s := Shell{Title: title, Scripts: scripts}
	if services != nil {
		s.Nav = services.Navigation()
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

// Main lists the library sections, Settings the settings pages.
func (s Shell) Main() []NavItem     { return s.items(SectionMain) }
func (s Shell) Settings() []NavItem { return s.items(SectionSettings) }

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

// Page parses a page template that can use the shell's "debut" and "fin".
func Page(name string, funcs template.FuncMap, text string) *template.Template {
	t := template.Must(shell.Clone())
	return template.Must(t.New(name).Funcs(funcs).Parse(text))
}

var shell = template.Must(template.New("shell").Parse(`
{{- define "debut" -}}
<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<link rel="stylesheet" href="/noyau/theme.css">
<script src="/noyau/apparence.js"></script>
<script type="module" src="/noyau/mosaune.js"></script>
<script type="module" src="/noyau/interface.js"></script>
{{- range .Scripts}}
<script type="module" src="{{.}}"></script>
{{- end}}
</head>
<body class="mosaune">
<a class="mosaune-evitement" href="#contenu">Aller au contenu</a>
<nav class="mosaune-barre" aria-label="Navigation principale">
<a class="mosaune-logo" href="/"><span class="mosaune-logo-marque" aria-hidden="true"></span>Mosaune</a>
<button type="button" class="mosaune-barre-bascule" data-icone="barre-reduire" data-mosaune-barre-bascule aria-label="Réduire la barre latérale" title="Réduire la barre latérale" hidden></button>
<form class="mosaune-recherche" role="search" method="get" action="/recherche">
{{- with .Scope}}
<input type="hidden" name="type" value="{{.Kind}}">
{{- end}}
{{- range .Keep}}
<input type="hidden" name="{{.Name}}" value="{{.Value}}">
{{- end}}
<label class="mosaune-recherche-champ" data-icone="recherche"><span class="mosaune-invisible">Rechercher{{with .Scope}} dans {{.Title}}{{end}}</span><input type="search" name="q" value="{{.Query}}" placeholder="{{with .Scope}}Rechercher dans {{.Title}}{{else}}Rechercher{{end}}" maxlength="200" autocomplete="off" enterkeyhint="search"></label>
</form>
<a class="mosaune-recherche-lien" href="/recherche" data-icone="recherche" aria-label="Rechercher" title="Rechercher"></a>
<ul class="mosaune-barre-liens">
<li><a href="/" data-icone="accueil"{{if .Home}} aria-current="page"{{end}}>Accueil</a></li>
{{- range .Main}}
<li><a href="{{.Href}}" data-icone="{{.Icon}}"{{if .Current}} aria-current="page"{{end}}>{{.Title}}</a></li>
{{- end}}
</ul>
{{- with .Settings}}
<p class="mosaune-barre-groupe">Réglages</p>
<ul class="mosaune-barre-liens">
{{- range .}}
<li><a href="{{.Href}}" data-icone="{{.Icon}}"{{if .Current}} aria-current="page"{{end}}>{{.Title}}</a></li>
{{- end}}
</ul>
{{- end}}
</nav>
<main id="contenu" class="mosaune-contenu">
{{- end}}
{{- define "fin"}}
</main>
</body>
</html>
{{end}}`))
