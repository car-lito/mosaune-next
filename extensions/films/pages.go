package films

import "mosaune/internal/extension"

// The two pages of the section. Their links are relative, so that they work
// under any prefix. A card is the same in a grid and in a row.
const cardTemplate = `{{define "carte"}}<a class="mosaune-carte" href="{{.Href}}"><span class="mosaune-jaquette" data-teinte="{{.Tint}}" aria-hidden="true">{{if .Image}}<img src="{{.Image}}" alt="" loading="lazy" decoding="async"{{with .Fallback}} data-mosaune-repli="{{.}}"{{end}}>{{else}}{{.Title}}{{end}}</span><span class="mosaune-carte-titre">{{.Title}}</span>{{if .Date}}<span class="mosaune-carte-annee">{{.Date}}</span>{{else if .Year}}<span class="mosaune-carte-annee">{{.Year}}</span>{{end}}{{if .Absent}}<span class="mosaune-invisible"> (hors de la bibliothèque)</span>{{end}}{{with .State}}<span class="mosaune-suggestion-etat"{{if $.Present}} data-icone="present"{{end}}{{with $.Hint}} title="{{.}}"{{end}}>{{.}}</span>{{end}}{{template "details" .}}</a>{{end}}
{{- define "details"}}{{if .Length}}<span class="mosaune-carte-duree">{{.Length}}</span>{{end}}{{if .Genres}}<span class="mosaune-carte-genres">{{.Genres}}</span>{{end}}{{if .Rating}}<span class="mosaune-carte-note" data-icone="note"><span class="mosaune-invisible">Note : </span>{{.Rating}}<span class="mosaune-invisible"> sur 10</span></span>{{end}}{{end}}
{{- define "tete"}}
<header class="mosaune-entete" data-mosaune-commun="films">
<h1>Films</h1>
{{template "pages" .Tabs}}
</header>
{{- with .Problem}}
<p class="mosaune-alerte mosaune-bloc"><strong>Problème :</strong> {{.}}</p>
{{- end}}
{{- end}}
{{- define "vide"}}
<div class="mosaune-panneau">
<p>Rangez chaque film dans un dossier « Titre (Année) » du dossier médias, puis réindexez.</p>
<form method="post" action="reindex"><button type="submit" class="mosaune-bouton">Réindexer</button></form>
</div>
{{- end}}`

var discoverTemplate = extension.Page("discover", funcs, cardTemplate+`
{{- template "debut" .Shell}}
{{- template "tete" .}}
{{- range .Rows}}
<section class="mosaune-section" aria-labelledby="titre-{{.ID}}">
<h2 id="titre-{{.ID}}">{{.Title}}</h2>
<ul id="rangee-{{.ID}}" class="mosaune-rangee mosaune-rangee-affiches">
{{- range .Cards}}
<li class="mosaune-suggestion"{{if .Absent}} data-absent{{end}}>{{template "carte" .}}</li>
{{- end}}
</ul>
</section>
{{- else}}
<p id="count" class="mosaune-discret">Aucun film trouvé.</p>
{{- template "vide"}}
{{- end}}
{{- template "fin" .Shell}}`)

var libraryTemplate = extension.Page("library", funcs, cardTemplate+`
{{- template "debut" .Shell}}
{{- template "tete" .}}
{{- if .Total}}
<form id="filtres" method="get" action="bibliotheque" class="mosaune-filtres" data-mosaune-auto data-mosaune-adresse="{{.Address}}" autocomplete="off" aria-label="Affichage et filtres">
<input type="hidden" name="garder" value="1">
<input type="hidden" name="tri-affiche" value="{{.Display.Sort}}">
<input type="hidden" name="ordre" value="{{.Display.Order}}">
<input type="hidden" name="taille" value="{{.Display.Size}}">
<div class="mosaune-filtres-ligne">
<p id="count" role="status" data-mosaune-suivi>{{.Count}} film(s){{if ne .Count .Total}} <span class="mosaune-discret">sur {{.Total}}</span>{{end}}</p>
<label><span>Trier par</span> <select name="tri" data-mosaune-deroulant>
{{- range .Sorts}}<option value="{{.Value}}"{{if eq .Value $.Display.Sort}} selected{{end}}>{{.Title}}</option>{{end -}}
</select></label>
<a class="mosaune-bouton" id="ordre" href="{{.Reverse}}" data-mosaune-forme="filtres" data-mosaune-regle="ordre={{if .Reversed}}croissant{{else}}decroissant{{end}}&amp;ordre-choisi=1" data-mosaune-tant-que="tri">{{if .Reversed}}<span aria-hidden="true">↓</span> Décroissant{{else}}<span aria-hidden="true">↑</span> Croissant{{end}}<span class="mosaune-invisible"> : inverser l’ordre</span></a>
<div class="mosaune-modes" role="group" aria-label="Affichage">
{{- range .Sizes}}<a id="mode-{{.Value}}" href="{{.Href}}" data-mosaune-forme="filtres" data-mosaune-regle="taille={{.Value}}" data-mosaune-disposition="films" data-taille="{{.Value}}" data-icone="{{.Icon}}" data-mosaune-infobulle="{{.Title}}"{{if eq .Value $.Display.Size}} aria-current="true"{{end}}><span class="mosaune-invisible">{{.Title}}</span></a>{{end -}}
</div>
</div>
{{- if .Filters}}
<details class="mosaune-filtres-choix"{{if .Chips}} open{{end}}>
<summary data-icone="filtre">Filtres{{with .Chips}} ({{len .}}){{end}}</summary>
<div class="mosaune-filtres-champs">
{{- range .Filters}}
<label><span>{{.Title}}</span> <select name="{{.Name}}" id="filtre-{{.Name}}" data-mosaune-deroulant data-mosaune-suivi><option value="">{{.All}}</option>
{{- if .More}}<optgroup label="Les plus présents">{{end}}
{{- range .Options}}<option value="{{.Value}}" data-nombre="{{.Count}}"{{if .Selected}} selected{{end}}>{{.Title}} ({{.Count}})</option>{{end}}
{{- if .More}}</optgroup>{{end -}}
</select></label>
{{- end}}
</div>
</details>
{{- end}}
<noscript><button type="submit" class="mosaune-bouton">Appliquer</button></noscript>
</form>
{{- if .Chips}}
<ul class="mosaune-puces" aria-label="Filtres actifs">
{{- range .Chips}}
<li><a class="mosaune-puce" id="puce-{{.Filter}}" data-icone="fermer" href="{{.Href}}" data-mosaune-forme="filtres" data-mosaune-regle="{{.Filter}}="><span class="mosaune-invisible">Retirer le filtre </span>{{.Title}} : {{.Name}}</a></li>
{{- end}}
<li><a id="reinitialiser" href="{{.Reset}}" data-mosaune-forme="filtres" data-mosaune-regle="{{range $i, $f := .Filters}}{{if $i}}&amp;{{end}}{{$f.Name}}={{end}}">Réinitialiser les filtres</a></li>
</ul>
{{- end}}
{{- if .Cards}}
<ul id="films" class="mosaune-grille" data-taille="{{.Display.Size}}" data-mosaune-avant="{{.Before}}" data-mosaune-classement="{{.Ranking}}">
{{- range .Cards}}
<li>{{template "carte" .}}</li>
{{- end}}
</ul>
{{- with .Next}}
<p class="mosaune-suite" data-mosaune-suite="films"><a class="mosaune-bouton" href="{{.}}">Afficher la suite</a></p>
{{- end}}
{{- else}}
<p class="mosaune-panneau">Aucun film ne répond à ces filtres.</p>
{{- end}}
<div class="mosaune-pied-liste">
<p class="mosaune-discret">{{with .Scanned}}Index du {{.}}.{{end}}</p>
<form method="post" action="reindex"><button type="submit" class="mosaune-bouton">Réindexer</button></form>
</div>
{{- else}}
<p id="count" class="mosaune-discret">Aucun film trouvé{{with .Scanned}} (index du {{.}}){{end}}.</p>
{{- template "vide"}}
{{- end}}
{{- template "fin" .Shell}}`)
