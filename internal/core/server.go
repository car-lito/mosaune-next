package core

import (
	"encoding/json"
	"html/template"
	"net/http"
	"time"
)

// Server serves the milestone 1 page: no extension, no media, no account.
type Server struct {
	Build   BuildInfo
	Volume  VolumeState
	Started time.Time
}

// Handler returns the kernel's routes. Anything else is 404.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /api/version", s.versionJSON)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	return secure(mux)
}

// secure adds the headers every response needs. no-store matters here: after
// an update, reloading the page must show the new version, not a cached one.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) versionJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(s.Build)
}

// The page is deliberately raw HTML without styles: the visual direction will
// come from the Figma mock-ups and the theme tokens, not from this screen.
var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Mosaune {{.Build.Version}}</title>
</head>
<body>
<h1>Mosaune</h1>
<p>Version : <strong id="version">{{.Build.Version}}</strong></p>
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
<h2>Extensions</h2>
<p>Aucune extension installée.</p>
<p><a href="/api/version">/api/version</a></p>
</body>
</html>
`))

func (s *Server) page(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTemplate.Execute(w, struct {
		Build   BuildInfo
		Volume  VolumeState
		Started string
	}{s.Build, s.Volume, s.Started.UTC().Format("2006-01-02 15:04:05 MST")})
}
