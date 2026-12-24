package core

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"mosaune/internal/extension"
)

// Server serves the kernel page, the extension controls and the pages of
// running extensions. The test instance has no accounts yet: whoever reaches
// the port may install or remove an extension.
type Server struct {
	Build      BuildInfo
	Volume     VolumeState
	Media      MediaState
	Extensions *Extensions // nil: no extension support (tests of the page alone)
	Started    time.Time
	Now        func() time.Time
	Zone       extension.Zone // of the times shown
	// ZoneProblem says why the time zone asked is not used, "" otherwise.
	ZoneProblem string
}

// Handler returns the kernel's routes. Anything else is 404.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET "+extension.SearchPath, s.searchPage)
	mux.HandleFunc("GET /api/recherche", s.searchJSON)
	mux.HandleFunc("GET /api/version", s.versionJSON)
	mux.HandleFunc("GET /api/extensions", s.extensionsJSON)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("POST /extensions/{id}/install", s.change(true))
	mux.HandleFunc("POST /extensions/{id}/remove", s.change(false))
	// A refusal is shown at the address of the form: reloading it goes home.
	mux.HandleFunc("GET /extensions/{id}/{action}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusSeeOther) })
	mux.Handle("GET /noyau/", http.StripPrefix("/noyau/", extension.StaticFiles(webFiles)))
	if s.Extensions != nil {
		mux.Handle("/x/{id}/", s.Extensions)
	}
	return secure(mux)
}

// webFiles are the kernel's shared page files: the theme and its tokens, the
// themes to choose from, the icons, the navigation that keeps the player
// alive between pages and the choice of appearance.
//
//go:embed web
var embedded embed.FS

var webFiles, _ = fs.Sub(embedded, "web")

// Theme is a theme offered on the home page. Its file web/themes/<id>.css
// starts with "/* Thème : <name> */" and only sets tokens.
type Theme struct {
	ID   string
	Name string
}

// DefaultTheme applies when the browser has chosen none.
const DefaultTheme = "terre"

var themeName = regexp.MustCompile(`^/\* Thème : ([^*\n]+?) \*/`)

// Themes lists the themes of this image, the default one first.
func Themes() []Theme {
	entries, _ := fs.ReadDir(webFiles, "themes")
	var out []Theme
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".css")
		if !ok {
			continue
		}
		raw, _ := fs.ReadFile(webFiles, "themes/"+e.Name())
		name := id
		if m := themeName.FindSubmatch(raw); m != nil {
			name = string(m[1])
		}
		t := Theme{ID: id, Name: name}
		if id == DefaultTheme {
			out = append([]Theme{t}, out...)
		} else {
			out = append(out, t)
		}
	}
	return out
}

// secure adds the headers every response needs. no-store matters here: after
// an update, reloading the page must show the new version, not a cached one.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		// Scripts, styles and media come only from Mosaune itself, never
		// inline: a name read from the media folder cannot become code.
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; media-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		// same-origin, not no-referrer: with no-referrer, browsers send
		// "Origin: null" with our own forms, which sameOrigin must refuse.
		// Other sites still receive no referrer.
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// sameOrigin refuses a form posted from another site. Browsers send
// Sec-Fetch-Site or Origin; a request with neither (curl, tests) comes from
// no page at all. An opaque origin ("null") is refused like a foreign one.
func sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host {
			return false
		}
	}
	return true
}

func (s *Server) change(install bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "Demande refusée : elle ne vient pas de cette page.", http.StatusForbidden)
			return
		}
		if s.Extensions == nil {
			http.NotFound(w, r)
			return
		}
		id := r.PathValue("id")
		var err error
		if install {
			err = s.Extensions.Install(id, s.now())
		} else {
			err = s.Extensions.Remove(id)
		}
		switch {
		case errors.Is(err, ErrUnknownExtension):
			http.NotFound(w, r)
		case err != nil:
			log.Printf("%s : %v", id, err)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusConflict)
			_ = errorTemplate.Execute(w, err.Error())
		default:
			http.Redirect(w, r, "/", http.StatusSeeOther)
		}
	}
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) versionJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(s.Build)
}

func (s *Server) extensionsJSON(w http.ResponseWriter, _ *http.Request) {
	out := struct {
		Contract   int              `json:"contract"`
		Problem    string           `json:"problem,omitempty"`
		Extensions []ExtensionState `json:"extensions"`
	}{Contract: extension.Contract, Extensions: []ExtensionState{}}
	if s.Extensions != nil {
		out.Problem = s.Extensions.FileProblem()
		if states := s.Extensions.States(); states != nil {
			out.Extensions = states
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

var errorTemplate = template.Must(template.New("error").Parse(`<!doctype html>
<html lang="fr">
<head><meta charset="utf-8"><title>Mosaune : échec</title></head>
<body>
<p><strong>Échec :</strong> {{.}}</p>
<p><a href="/">Retour</a></p>
</body>
</html>
`))

// The home page. Its look comes only from the theme (docs/themes.md). The ids
// are read by the release checks and the tests; they must stay.
var pageTemplate = extension.Page("page", template.FuncMap{"join": func(s []string) string { return strings.Join(s, ", ") }}, `
{{- template "debut" .Shell}}
<header class="mosaune-entete">
<h1>Bienvenue</h1>
<p class="mosaune-discret">Mosaune <strong id="version">{{.Build.Version}}</strong></p>
</header>
{{- with .Shell.Main}}
<section class="mosaune-bloc" aria-labelledby="titre-rubriques">
<h2 id="titre-rubriques">Rubriques</h2>
<ul id="sections" class="mosaune-tuiles">
{{- range .}}
<li><a class="mosaune-tuile" href="{{.Href}}" data-icone="{{.Icon}}">{{.Title}}</a></li>
{{- end}}
</ul>
</section>
{{- else}}
<section class="mosaune-bloc mosaune-panneau">
<h2>Pour commencer</h2>
<p>Installez une rubrique, par exemple Films, dans la liste des extensions ci-dessous. Elle apparaîtra dans la barre de gauche.</p>
</section>
{{- end}}
<section id="apparence" class="mosaune-bloc" aria-labelledby="titre-apparence" data-defaut="{{.DefaultTheme}}" hidden>
<h2 id="titre-apparence">Apparence</h2>
<p class="mosaune-discret">Choix propre à ce navigateur.</p>
<div class="mosaune-choix" role="group" aria-label="Thème">
{{- range .Themes}}
<button type="button" class="mosaune-bouton" data-mosaune-theme-choix="{{.ID}}" aria-pressed="false"><span class="mosaune-pastille" data-mosaune-theme-apercu="{{.ID}}" aria-hidden="true"></span>{{.Name}}</button>
{{- end}}
</div>
<div class="mosaune-choix" role="group" aria-label="Clair ou sombre">
<button type="button" class="mosaune-bouton" data-mosaune-mode-choix="" aria-pressed="false">Comme l’appareil</button>
<button type="button" class="mosaune-bouton" data-mosaune-mode-choix="clair" aria-pressed="false">Clair</button>
<button type="button" class="mosaune-bouton" data-mosaune-mode-choix="sombre" aria-pressed="false">Sombre</button>
</div>
</section>
<div class="mosaune-colonnes">
<section class="mosaune-bloc mosaune-panneau" aria-labelledby="titre-extensions">
<h2 id="titre-extensions">Extensions</h2>
{{- with .ExtensionsProblem}}
<p class="mosaune-alerte"><strong>Problème :</strong> {{.}}</p>
{{- end}}
{{- if not .Installed}}
<p>Aucune extension installée.</p>
{{- end}}
{{- if .Extensions}}
<ul id="extensions" class="mosaune-liste">
{{- range .Extensions}}
<li id="extension-{{.ID}}"><div><strong>{{.Name}}</strong>
{{- if .Installed}} : <span class="state">installée</span>{{else}} : <span class="state">non installée</span>{{end}}
{{- with .Summary}}<br><span class="mosaune-discret">{{.}}</span>{{end}}
{{- with .Problem}}<br><strong>Problème :</strong> {{.}}{{end}}
{{- if .UsedBy}}
<br><span class="used-by mosaune-discret">Utilisée par {{join .UsedBy}}{{if .Auto}} : installée avec, elle partira en même temps{{else}} : retirer d’abord {{join .UsedBy}}{{end}}.</span>
{{- end}}</div>
{{- if not .UsedBy}}
<form method="post" action="/extensions/{{.ID}}/{{if .Installed}}remove{{else}}install{{end}}">
<button type="submit" class="mosaune-bouton{{if not .Installed}} mosaune-bouton-principal{{end}}">{{if .Installed}}Retirer{{else}}Installer{{end}}</button>
</form>
{{- end}}
</li>
{{- end}}
</ul>
{{- end}}
</section>
<section class="mosaune-bloc mosaune-panneau" aria-labelledby="titre-instance">
<h2 id="titre-instance">Instance</h2>
<dl class="mosaune-infos">
{{- if .Build.Commit}}
<dt>Révision</dt><dd><code>{{.Build.Commit}}</code></dd>
{{- end}}
{{- if .Build.Built}}
<dt>Construite le</dt><dd>{{.Build.Built}}</dd>
{{- end}}
<dt>Démarrée le</dt><dd>{{.Started}}</dd>
<dt>Fuseau horaire</dt><dd id="zone">{{if .ZoneProblem}}UTC{{else}}{{with .Zone.Name}}{{.}}{{else}}celui du système{{end}}{{end}}</dd>
{{- with .Volume.Instance}}
<dt>Instance créée le</dt><dd>{{$.Zone.Format .Created}} avec la version <span id="created-with">{{.CreatedWith}}</span></dd>
<dt>Démarrage précédent</dt><dd>{{if .PreviousVersion}}version <span id="previous-version">{{.PreviousVersion}}</span>{{else}}<span id="first-start">aucun : premier démarrage de cette instance</span>{{end}}</dd>
{{- end}}
<dt>Dossier médias</dt><dd id="media">{{if .Media.FS}}disponible{{else}}absent{{end}}</dd>
<dt>Monté en lecture seule</dt><dd id="media-read-only">{{.Media.ReadOnly}}</dd>
</dl>
{{- if not .Volume.Instance}}
<p class="mosaune-alerte"><strong>Problème :</strong> {{.Volume.Problem}}</p>
{{- end}}
{{- with .ZoneProblem}}
<p class="mosaune-alerte" id="zone-problem"><strong>Attention :</strong> {{.}}</p>
{{- end}}
{{- with .Media.Problem}}
<p class="mosaune-alerte"><strong>Attention :</strong> {{.}}</p>
{{- end}}
<p class="mosaune-discret"><a href="/api/version">/api/version</a> · <a href="/api/extensions">/api/extensions</a></p>
</section>
</div>
{{- template "fin" .Shell}}`)

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	var services extension.Services
	if s.Extensions != nil {
		services = s.Extensions
	}
	data := struct {
		Shell             extension.Shell
		Build             BuildInfo
		Volume            VolumeState
		Media             MediaState
		Started           string
		Themes            []Theme
		DefaultTheme      string
		Extensions        []ExtensionState
		ExtensionsProblem string
		Installed         bool
		Zone              extension.Zone
		ZoneProblem       string
	}{Zone: s.Zone, ZoneProblem: s.ZoneProblem, Shell: extension.NewShell(r, services, "Mosaune "+s.Build.Version), Build: s.Build, Volume: s.Volume, Media: s.Media, Themes: Themes(), DefaultTheme: DefaultTheme,
		Started: s.Zone.Format(s.Started)}
	if s.Extensions != nil {
		data.Extensions = s.Extensions.States()
		data.ExtensionsProblem = s.Extensions.FileProblem()
		for _, st := range data.Extensions {
			data.Installed = data.Installed || st.Installed
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTemplate.Execute(w, data)
}
