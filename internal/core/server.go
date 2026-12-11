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
}

// Handler returns the kernel's routes. Anything else is 404.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /api/version", s.versionJSON)
	mux.HandleFunc("GET /api/extensions", s.extensionsJSON)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("POST /extensions/{id}/install", s.change(true))
	mux.HandleFunc("POST /extensions/{id}/remove", s.change(false))
	mux.Handle("GET /noyau/", http.StripPrefix("/noyau/", extension.StaticFiles(webFiles)))
	if s.Extensions != nil {
		mux.Handle("/x/{id}/", s.Extensions)
	}
	return secure(mux)
}

// webFiles are the kernel's shared page files: the theme tokens and the
// navigation that keeps the player alive between pages.
//
//go:embed web/mosaune.js web/theme.css
var embedded embed.FS

var webFiles, _ = fs.Sub(embedded, "web")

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
	}{Contract: 1, Extensions: []ExtensionState{}}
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

// The page is deliberately raw HTML without styles: the visual direction will
// come from the Figma mock-ups and the theme tokens, not from this screen.
// The ids are read by the release checks; they must stay.
var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{"href": sectionHref, "join": func(s []string) string { return strings.Join(s, ", ") }}).Parse(`<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Mosaune {{.Build.Version}}</title>
<link rel="stylesheet" href="/noyau/theme.css">
<script type="module" src="/noyau/mosaune.js"></script>
</head>
<body>
<h1>Mosaune</h1>
<p>Version : <strong id="version">{{.Build.Version}}</strong></p>
{{- with .Sections}}
<nav id="sections" aria-label="Rubriques">
<ul>
{{- range .}}
<li><a href="{{href .ID .Path}}">{{.Title}}</a></li>
{{- end}}
</ul>
</nav>
{{- end}}
<dl>
{{- if .Build.Commit}}
<dt>Révision</dt><dd><code>{{.Build.Commit}}</code></dd>
{{- end}}
{{- if .Build.Built}}
<dt>Construite le</dt><dd>{{.Build.Built}}</dd>
{{- end}}
<dt>Démarrée le</dt><dd>{{.Started}}</dd>
</dl>
<h2>Données</h2>
{{- with .Volume.Instance}}
<dl>
<dt>Instance créée le</dt><dd>{{.Created.Format "2006-01-02 15:04:05 MST"}} avec la version <span id="created-with">{{.CreatedWith}}</span></dd>
<dt>Démarrage précédent</dt><dd>{{if .PreviousVersion}}version <span id="previous-version">{{.PreviousVersion}}</span>{{else}}<span id="first-start">aucun : premier démarrage de cette instance</span>{{end}}</dd>
</dl>
{{- else}}
<p><strong>Problème :</strong> {{.Volume.Problem}}</p>
{{- end}}
<h2>Médias</h2>
<dl>
<dt>Dossier médias</dt><dd id="media">{{if .Media.FS}}disponible{{else}}absent{{end}}</dd>
<dt>Monté en lecture seule</dt><dd id="media-read-only">{{.Media.ReadOnly}}</dd>
</dl>
{{- with .Media.Problem}}
<p><strong>Attention :</strong> {{.}}</p>
{{- end}}
<h2>Extensions</h2>
{{- with .ExtensionsProblem}}
<p><strong>Problème :</strong> {{.}}</p>
{{- end}}
{{- if not .Installed}}
<p>Aucune extension installée.</p>
{{- end}}
{{- if .Extensions}}
<ul id="extensions">
{{- range .Extensions}}
<li id="extension-{{.ID}}"><strong>{{.Name}}</strong>
{{- if .Installed}} : <span class="state">installée</span>{{else}} : <span class="state">non installée</span>{{end}}
{{- with .Summary}}<br>{{.}}{{end}}
{{- with .Problem}}<br><strong>Problème :</strong> {{.}}{{end}}
{{- if .UsedBy}}
<br><span class="used-by">Utilisée par {{join .UsedBy}}{{if .Auto}} : installée avec, elle partira en même temps{{else}} : retirer d’abord {{join .UsedBy}}{{end}}.</span>
{{- else}}
<form method="post" action="/extensions/{{.ID}}/{{if .Installed}}remove{{else}}install{{end}}">
<button type="submit">{{if .Installed}}Retirer{{else}}Installer{{end}}</button>
</form>
{{- end}}
</li>
{{- end}}
</ul>
{{- end}}
<p><a href="/api/version">/api/version</a> · <a href="/api/extensions">/api/extensions</a></p>
</body>
</html>
`))

type pageSection struct {
	ID    string
	Title string
	Path  string
}

func (s *Server) page(w http.ResponseWriter, _ *http.Request) {
	data := struct {
		Build             BuildInfo
		Volume            VolumeState
		Media             MediaState
		Started           string
		Sections          []pageSection
		Extensions        []ExtensionState
		ExtensionsProblem string
		Installed         bool
	}{Build: s.Build, Volume: s.Volume, Media: s.Media, Started: s.Started.UTC().Format("2006-01-02 15:04:05 MST")}
	if s.Extensions != nil {
		data.Extensions = s.Extensions.States()
		data.ExtensionsProblem = s.Extensions.FileProblem()
		for _, st := range data.Extensions {
			data.Installed = data.Installed || st.Installed
			for _, sec := range st.Sections {
				data.Sections = append(data.Sections, pageSection{ID: st.ID, Title: sec.Title, Path: sec.Path})
			}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTemplate.Execute(w, data)
}
