package core

import (
	"html/template"
	"net/http"
	"strings"

	"mosaune/internal/extension"
)

// The kernel's own settings pages. The shell draws the list of all the
// settings around them, those of the extensions included (Shell.Settings).
// The ids are read by the release checks and the tests; they must stay.

const (
	appearancePath = extension.SettingsPath + "/apparence"
	extensionsPath = extension.SettingsPath + "/extensions"
)

func (s *Server) shell(r *http.Request, title string) extension.Shell {
	var services extension.Services
	if s.Extensions != nil {
		services = s.Extensions
	}
	return extension.NewShell(r, services, title)
}

func (s *Server) generalPage(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Shell       extension.Shell
		Build       BuildInfo
		Volume      VolumeState
		Media       MediaState
		Started     string
		Zone        extension.Zone
		ZoneProblem string
	}{s.shell(r, "Général"), s.Build, s.Volume, s.Media, s.Zone.Format(s.Started), s.Zone, s.ZoneProblem}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = generalTemplate.Execute(w, data)
}

func (s *Server) appearancePage(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Shell        extension.Shell
		Themes       []Theme
		DefaultTheme string
	}{s.shell(r, "Apparence"), Themes(), DefaultTheme}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = appearanceTemplate.Execute(w, data)
}

func (s *Server) extensionsPage(w http.ResponseWriter, r *http.Request) {
	s.showExtensions(w, r, http.StatusOK, "")
}

// showExtensions also answers a change that failed, at the address of its
// form: it is drawn as the page of the extensions.
func (s *Server) showExtensions(w http.ResponseWriter, r *http.Request, code int, failure string) {
	r = r.Clone(r.Context())
	r.URL.Path, r.URL.RawPath, r.RequestURI = extensionsPath, "", extensionsPath
	if failure != "" && !strings.HasSuffix(failure, ".") {
		failure += "."
	}
	data := struct {
		Shell      extension.Shell
		Failure    string
		Problem    string
		Extensions []ExtensionState
		Installed  bool
	}{Shell: s.shell(r, "Extensions"), Failure: failure}
	if s.Extensions != nil {
		data.Extensions = s.Extensions.StatesWithKept()
		data.Problem = s.Extensions.FileProblem()
		for _, st := range data.Extensions {
			data.Installed = data.Installed || st.Installed
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = extensionsTemplate.Execute(w, data)
}

var generalTemplate = extension.Page("general", nil, `
{{- template "debut" .Shell}}
<header class="mosaune-entete"><h1>Général</h1></header>
<section class="mosaune-panneau" aria-labelledby="titre-instance">
<h2 id="titre-instance">Instance</h2>
<dl class="mosaune-infos">
<dt>Version</dt><dd><strong id="version">{{.Build.Version}}</strong></dd>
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
{{- template "fin" .Shell}}`)

var appearanceTemplate = extension.Page("appearance", nil, `
{{- template "debut" .Shell}}
<header class="mosaune-entete"><h1>Apparence</h1></header>
<noscript><p class="mosaune-panneau">Le choix de l’apparence demande JavaScript.</p></noscript>
<section id="apparence" class="mosaune-panneau" aria-label="Apparence" data-defaut="{{.DefaultTheme}}" hidden>
<p class="mosaune-discret">Choix propre à ce navigateur.</p>
<h2 id="titre-theme">Thème</h2>
<div class="mosaune-choix" role="group" aria-labelledby="titre-theme">
{{- range .Themes}}
<button type="button" class="mosaune-bouton" data-mosaune-theme-choix="{{.ID}}" aria-pressed="false"><span class="mosaune-pastille" data-mosaune-theme-apercu="{{.ID}}" aria-hidden="true"></span>{{.Name}}</button>
{{- end}}
</div>
<h2 id="titre-mode">Clair ou sombre</h2>
<div class="mosaune-choix" role="group" aria-labelledby="titre-mode">
<button type="button" class="mosaune-bouton" data-mosaune-mode-choix="" aria-pressed="false">Comme l’appareil</button>
<button type="button" class="mosaune-bouton" data-mosaune-mode-choix="clair" aria-pressed="false">Clair</button>
<button type="button" class="mosaune-bouton" data-mosaune-mode-choix="sombre" aria-pressed="false">Sombre</button>
</div>
</section>
{{- template "fin" .Shell}}`)

var extensionsTemplate = extension.Page("extensions", template.FuncMap{"join": func(s []string) string { return strings.Join(s, ", ") }}, `
{{- template "debut" .Shell}}
<header class="mosaune-entete"><h1>Extensions</h1></header>
{{- with .Failure}}
<p id="echec" class="mosaune-alerte mosaune-bloc" role="alert"><strong>Échec :</strong> {{.}}</p>
{{- end}}
<section class="mosaune-panneau" aria-label="Extensions">
{{- with .Problem}}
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
{{- if .Kept}}<br><span class="kept mosaune-discret">Données conservées{{if .Available}} : l’installer les retrouve{{else}}. Cette version de Mosaune n’a pas cette extension{{end}}.</span>{{end}}
{{- with .Problem}}<br><strong>Problème :</strong> {{.}}{{end}}
{{- if .UsedBy}}
<br><span class="used-by mosaune-discret">Utilisée par {{join .UsedBy}}{{if .Auto}} : installée avec, elle partira en même temps{{else}} : retirer d’abord {{join .UsedBy}}{{end}}.</span>
{{- end}}</div>
{{- if .UsedBy}}
{{- else if .Installed}}
<button type="button" class="mosaune-bouton" popovertarget="retirer-{{.ID}}">Retirer…</button>
<div id="retirer-{{.ID}}" class="mosaune-fenetre" popover role="dialog" aria-labelledby="retirer-{{.ID}}-titre">
<div class="mosaune-fenetre-tete">
<h2 id="retirer-{{.ID}}-titre">Retirer {{.Name}} ?</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="retirer-{{.ID}}" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
<p>Ses pages disparaissent. Ses données restent dans Mosaune : l’installer de nouveau retrouve ses réglages et personnalisations.</p>
{{- with .Leaving}}
<p>Partent aussi, car rien d’autre ne les utilise : <strong>{{join .}}</strong>. Leurs données sont conservées.</p>
{{- end}}
{{- with .Secrets}}
<p>Effacé dans tous les cas : <strong>{{join .}}</strong>. À saisir de nouveau après une réinstallation.</p>
{{- else}}{{if not .Available}}
<p>Cette version de Mosaune n’a pas cette extension. Si elle gardait une clé ou un mot de passe, il reste avec ses données, sauf si vous les effacez.</p>
{{- end}}{{end}}
<p>Vos fichiers médias ne sont pas touchés.</p>
<form method="post" action="/extensions/{{.ID}}/remove" autocomplete="off" data-mosaune-vierge>
<input type="hidden" name="confirmation" value="{{.Confirmation}}">
<p><label class="mosaune-case"><input type="checkbox" name="donnees" value="effacer" disabled><span>Effacer aussi ses données<br><small class="mosaune-discret">Réglages, personnalisations et caches de {{.Name}}. C’est définitif.</small></span></label></p>
<div class="mosaune-fenetre-pied">
<button type="submit" class="mosaune-bouton mosaune-bouton-principal">Retirer</button>
<button type="button" class="mosaune-bouton" popovertarget="retirer-{{.ID}}" popovertargetaction="hide">Annuler</button>
</div>
</form>
</div>
{{- else}}
<div class="mosaune-choix">
{{- if .Available}}
<form method="post" action="/extensions/{{.ID}}/install">
<button type="submit" class="mosaune-bouton mosaune-bouton-principal">Installer</button>
</form>
{{- end}}
{{- if .Kept}}
<button type="button" class="mosaune-bouton" popovertarget="effacer-{{.ID}}">Effacer ses données…</button>
{{- end}}
</div>
{{- if .Kept}}
<div id="effacer-{{.ID}}" class="mosaune-fenetre" popover role="dialog" aria-labelledby="effacer-{{.ID}}-titre">
<div class="mosaune-fenetre-tete">
<h2 id="effacer-{{.ID}}-titre">Effacer les données de {{.Name}} ?</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="effacer-{{.ID}}" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
<p>Réglages, personnalisations et caches conservés après son retrait. C’est définitif.</p>
<p>Vos fichiers médias ne sont pas touchés.</p>
<form method="post" action="/extensions/{{.ID}}/erase" class="mosaune-fenetre-pied">
<input type="hidden" name="confirmation" value="{{.Confirmation}}">
<button type="submit" class="mosaune-bouton mosaune-bouton-principal">Effacer</button>
<button type="button" class="mosaune-bouton" popovertarget="effacer-{{.ID}}" popovertargetaction="hide">Annuler</button>
</form>
</div>
{{- end}}
{{- end}}
</li>
{{- end}}
</ul>
{{- end}}
</section>
{{- template "fin" .Shell}}`)
