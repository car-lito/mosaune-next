package core

import (
	"embed"
	"encoding/json"
	"errors"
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
	mux.HandleFunc("GET "+extension.SettingsPath, s.generalPage)
	mux.HandleFunc("GET "+appearancePath, s.appearancePage)
	mux.HandleFunc("GET "+extensionsPath, s.extensionsPage)
	mux.HandleFunc("GET "+extension.SearchPath, s.searchPage)
	mux.HandleFunc("GET /api/recherche", s.searchJSON)
	mux.HandleFunc("GET /api/version", s.versionJSON)
	mux.HandleFunc("GET /api/extensions", s.extensionsJSON)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("POST /extensions/{id}/install", s.change(s.install))
	mux.HandleFunc("POST /extensions/{id}/remove", s.change(s.remove))
	mux.HandleFunc("POST /extensions/{id}/erase", s.change(s.erase))
	// A refusal is shown at the address of the form: reloading it goes back to
	// the list.
	mux.HandleFunc("GET /extensions/{id}/{action}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, extensionsPath, http.StatusSeeOther) })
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

// Theme is a theme offered in the settings. Its file web/themes/<id>.css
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

// errForm is returned for a form this version does not send.
var errForm = errors.New("rien n’a été changé : ce formulaire n’est pas celui de cette version de Mosaune")

func (s *Server) install(_ http.ResponseWriter, r *http.Request) error {
	return s.Extensions.Install(r.PathValue("id"), s.now())
}

// remove keeps the data unless the box says otherwise: absent means keep.
func (s *Server) remove(w http.ResponseWriter, r *http.Request) error {
	form, ok := removalForm(w, r, "confirmation", "donnees")
	data, chosen := form["donnees"]
	if !ok || chosen && data != "effacer" {
		return errForm
	}
	return s.Extensions.RemoveConfirmed(r.PathValue("id"), form["confirmation"], chosen)
}

func (s *Server) erase(w http.ResponseWriter, r *http.Request) error {
	form, ok := removalForm(w, r, "confirmation")
	if !ok {
		return errForm
	}
	return s.Extensions.EraseKept(r.PathValue("id"), form["confirmation"])
}

func (s *Server) change(do func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "Demande refusée : elle ne vient pas de cette page.", http.StatusForbidden)
			return
		}
		if s.Extensions == nil {
			http.NotFound(w, r)
			return
		}
		switch err := do(w, r); {
		case errors.Is(err, ErrUnknownExtension):
			http.NotFound(w, r)
		case err != nil:
			log.Printf("%s : %v", r.PathValue("id"), err)
			code := http.StatusConflict
			if errors.Is(err, errForm) {
				code = http.StatusBadRequest
			}
			// The list as it is now, with confirmations up to date.
			s.showExtensions(w, r, code, err.Error())
		default:
			http.Redirect(w, r, extensionsPath, http.StatusSeeOther)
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

// The home page. Its look comes only from the theme (docs/themes.md). The ids
// are read by the release checks and the tests; they must stay.
var pageTemplate = extension.Page("page", nil, `
{{- template "debut" .Shell}}
<header class="mosaune-entete">
<h1>Bienvenue</h1>
<p class="mosaune-discret">Mosaune <strong id="version">{{.Build.Version}}</strong></p>
</header>
{{- range .Problems}}
<p class="mosaune-alerte mosaune-bloc"><strong>Problème :</strong> {{.Text}} <a href="{{.Href}}">Voir dans les paramètres</a></p>
{{- end}}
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
<p>Installez une rubrique, par exemple Films, dans la liste des extensions. Elle apparaîtra dans la barre de gauche.</p>
<p><a class="mosaune-bouton mosaune-bouton-principal" href="/parametres/extensions">Choisir une extension</a></p>
</section>
{{- end}}
{{- template "fin" .Shell}}`)

// A homeProblem is told on the home page, with the settings page that
// explains it.
type homeProblem struct{ Text, Href string }

func (s *Server) problems() []homeProblem {
	var out []homeProblem
	add := func(text, href string) {
		if text != "" {
			out = append(out, homeProblem{text, href})
		}
	}
	if s.Volume.Instance == nil {
		add(s.Volume.Problem, extension.SettingsPath)
	}
	add(s.ZoneProblem, extension.SettingsPath)
	add(s.Media.Problem, extension.SettingsPath)
	if s.Extensions != nil {
		add(s.Extensions.FileProblem(), extensionsPath)
		for _, st := range s.Extensions.States() {
			if st.Problem != "" {
				add(st.Name+" : "+st.Problem, extensionsPath)
			}
		}
	}
	return out
}

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Shell    extension.Shell
		Build    BuildInfo
		Problems []homeProblem
	}{s.shell(r, "Mosaune "+s.Build.Version), s.Build, s.problems()}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTemplate.Execute(w, data)
}
