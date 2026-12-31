package films

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"mosaune/internal/extension"
)

// What the user changes on an automatic collection: its texts, its poster
// and its backdrop. Only what they changed is kept (collections-affichage.json);
// the rest goes on following the source. Nothing here is lost when the
// collection is hidden, when the source changes its mind, or when it is
// removed.

// autoPicturesDir is not collections/images: the versions before 0.17 remove
// from there, when they start, the pictures of no manual collection.
const autoPicturesDir = "collections-auto/images"

const maxAutoOverview = 5000 // characters, like those of a source

// autoTexts: "" and nil follow the source. An Overview "" is the choice of
// having none.
type autoTexts struct {
	Title     string  `json:"title,omitempty"`
	SortTitle string  `json:"sortTitle,omitempty"` // "": sorted like the title
	Overview  *string `json:"overview,omitempty"`
	Revision  int     `json:"revision"`
}

func (t *autoTexts) valid() bool {
	if t == nil {
		return true
	}
	title, ok := cleanTitle(t.Title, false)
	sorted, okSort := cleanTitle(t.SortTitle, false)
	if t.Overview != nil {
		text, okText := cleanText(*t.Overview, maxAutoOverview)
		ok = ok && okText && text == *t.Overview
	}
	return ok && okSort && title == t.Title && sorted == t.SortTitle && t.Revision > 0
}

// own is what the user changed, nothing without a choice.
func (t *autoTexts) own() autoTexts {
	if t == nil {
		return autoTexts{}
	}
	return *t
}

// autoPicture is a picture chosen: that of a film, a file sent by the user or
// one offered by the source, by its name. None of them: automatic, it follows
// the source.
type autoPicture struct {
	Film     string `json:"film,omitempty"`
	File     string `json:"file,omitempty"`
	Offered  string `json:"offered,omitempty"`
	Revision int    `json:"revision"`
}

func (p *autoPicture) valid(ref string) bool {
	if p == nil {
		return true
	}
	set := 0
	for _, s := range []string{p.Film, p.File, p.Offered} {
		if s != "" {
			set++
		}
	}
	return set < 2 && p.Revision > 0 && (p.Film == "" || filmID.MatchString(p.Film)) &&
		(p.File == "" || ownPicture(pictureOwner(ref), p.File)) && len(p.Offered) <= 100
}

// own is the choice without its revision.
func (p *autoPicture) own() autoPicture {
	if p == nil {
		return autoPicture{}
	}
	return autoPicture{Film: p.Film, File: p.File, Offered: p.Offered}
}

// choice is the value of the radio button of this picture.
func (p autoPicture) choice() string {
	switch {
	case p.File != "":
		return ""
	case p.Film != "":
		return "film:" + p.Film
	case p.Offered != "":
		return "source:" + p.Offered
	}
	return "auto"
}

func (p *autoPicture) revision() int {
	if p == nil {
		return 0
	}
	return p.Revision
}

// picture is the choice for the poster, or the backdrop.
func (d *collectionDisplay) picture(wide bool) **autoPicture {
	if wide {
		return &d.Backdrop
	}
	return &d.Poster
}

// pictureOwner is the beginning of the names of the files of a collection:
// its reference has characters a file name cannot have everywhere.
func pictureOwner(ref string) string {
	sum := sha256.Sum256([]byte(ref))
	return hex.EncodeToString(sum[:8])
}

// customize puts the texts of the user on a collection; those of the source
// are kept beside.
func (c *collection) customize(d collectionDisplay) {
	c.Theirs.Title, c.Theirs.Overview = c.Title, c.Overview
	own := d.Texts.own()
	if own.Title != "" {
		c.Title = own.Title
	}
	c.SortTitle = c.Title
	if own.SortTitle != "" {
		c.SortTitle = own.SortTitle
	}
	if own.Overview != nil {
		c.Overview = *own.Overview
	}
}

// CollectionTitle implements extension.CollectionNamer.
func (r *running) CollectionTitle(kind, id string) string {
	if kind != extension.KindFilm {
		return ""
	}
	shared, _ := r.display.all()
	return shared[id].Texts.own().Title
}

func autoPictureAddress(ref, file string) string {
	return "/x/" + extID + "/collections/auto/" + ref + "/image/" + file
}

// chosenPicture is the address of the picture chosen. missing: there is a
// choice, which cannot be shown now; it is kept.
func (r *running) chosenPicture(ctx context.Context, ref string, d collectionDisplay, wide bool) (img string, missing bool) {
	p := (*d.picture(wide)).own()
	switch {
	case p == autoPicture{}:
		return "", false
	case p.File != "":
		img = autoPictureAddress(ref, p.File)
	case r.env.Services == nil:
	case p.Offered != "":
		img = r.env.Services.CollectionPicture(extension.KindFilm, ref, p.Offered, wide)
	default:
		if _, _, here := r.film(p.Film); here {
			if wide {
				img = r.env.Services.Backdrop(ctx, extID+"/"+p.Film)
			} else {
				img = r.env.Services.Image(ctx, extID+"/"+p.Film)
			}
		}
	}
	return img, img == ""
}

// shownPicture is a picture as the pages show it. Fallback takes its place
// when the browser cannot have it.
type shownPicture struct {
	Image, Fallback string
	Missing         bool
}

func (r *running) posterOf(ctx context.Context, c collection, d collectionDisplay) shownPicture {
	img, missing := r.chosenPicture(ctx, c.Ref, d, false)
	auto := r.picture(ctx, c)
	if img == "" || img == auto {
		return shownPicture{Image: auto, Missing: missing}
	}
	return shownPicture{Image: img, Fallback: auto}
}

func (r *running) backdropOf(ctx context.Context, c collection, d collectionDisplay) shownPicture {
	img, missing := r.chosenPicture(ctx, c.Ref, d, true)
	if img == "" || img == c.Backdrop {
		return shownPicture{Image: c.Backdrop, Missing: missing}
	}
	return shownPicture{Image: img, Fallback: c.Backdrop}
}

// followDisplay gives the films moved their new identifier in the choices. A
// page shown before is then out of date.
func (r *running) followDisplay(moved map[string]string) error {
	if len(moved) == 0 {
		return nil
	}
	r.display.mu.Lock()
	defer r.display.mu.Unlock()
	if r.display.broken {
		return nil
	}
	shared, changed := make(map[string]collectionDisplay, len(r.display.saved.Shared)), false
	for ref, d := range r.display.saved.Shared {
		for _, at := range []**autoPicture{&d.Poster, &d.Backdrop} {
			if p := *at; p != nil && moved[p.Film] != "" {
				*at, changed = &autoPicture{Film: moved[p.Film], Revision: p.Revision + 1}, true
			}
		}
		shared[ref] = d
	}
	if !changed {
		return nil
	}
	return r.saveDisplay(shared)
}

// sweepAutoPictures removes what an interruption left. Nothing is removed
// when the choices cannot be read: they may name any of these pictures.
func (r *running) sweepAutoPictures() {
	shared, ok := r.display.all()
	if !ok {
		return
	}
	used := map[string]bool{}
	for _, d := range shared {
		used[d.Poster.own().File], used[d.Backdrop.own().File] = true, true
	}
	r.sweepFolder(autoPicturesDir, func(name string) bool { return used[name] })
}

// ——— Formulaires ———

var (
	errAutoOverview  = errors.New("La description ne peut pas dépasser 5 000 caractères.")
	errPictureChoice = errors.New("Choisissez une image.")
	errPictureGone   = errors.New("Cette image n’est plus proposée. Rouvrez le choix et recommencez.")
)

// Fields of the texts, as the form names them.
var textNames = []string{"titre", "tri", "description"}

// autoText reads the form of the texts.
func autoText(w http.ResponseWriter, req *http.Request) (map[string]string, int, error) {
	names := []string{"revision"}
	for _, n := range textNames {
		names = append(names, n, n+seenSuffix, n+againSuffix)
	}
	v, ok := fieldsWithin(w, req, 256<<10, names...)
	revision, number := revisionField(v["revision"])
	if !ok || !number {
		return nil, 0, errForm
	}
	for _, n := range textNames {
		if again := v[n+againSuffix]; again != "" && again != "1" {
			return nil, 0, errForm
		}
	}
	return v, revision, nil
}

// editAuto keeps the texts the user changed (POST collections/auto/{ref}/textes).
// One left as it was shown stays as it is kept: following the source, even if
// the source has changed it since. A title or a description given back the text
// of the source follows it again; an empty description, or a title for
// sorting, is always a choice.
func (r *running) editAuto(c collection, v map[string]string, revision int) error {
	title, okTitle := cleanTitle(v["titre"], true)
	sorted, okSort := cleanTitle(v["tri"], false)
	overview, okText := cleanText(v["description"], maxAutoOverview)
	untouched := func(name string) bool {
		return v[name+againSuffix] == "" && plainText(v[name]) == plainText(v[name+seenSuffix])
	}
	switch {
	case !okTitle:
		return errManualTitle
	case !okSort:
		return errManualSort
	case !okText && !untouched("description"):
		return errAutoOverview
	}
	return r.writeDisplay(c.Ref, func(d *collectionDisplay) (bool, error) {
		was := d.Texts.own()
		next := was
		// What is shown now, over what the source says.
		now := c
		now.Title, now.Overview = c.Theirs.Title, c.Theirs.Overview
		now.customize(*d)
		if !untouched("titre") {
			next.Title = title
			if title == c.Theirs.Title {
				next.Title = ""
			}
		}
		if !untouched("tri") {
			next.SortTitle = sorted
		}
		if !untouched("description") {
			next.Overview = &overview
			// Without its answer, nothing says what the source has. Emptied, it
			// stays so, even if the source has none for now.
			if c.Known && overview != "" && overview == c.Theirs.Overview {
				next.Overview = nil
			}
		}
		if sameTexts(was, next) {
			return false, nil
		}
		if was.Revision != revision {
			return false, errAutoOld
		}
		for _, t := range []struct{ name, now, next string }{{"titre", now.Title, title}, {"tri", was.SortTitle, sorted}, {"description", now.Overview, overview}} {
			if !untouched(t.name) && t.now != t.next && plainText(v[t.name+seenSuffix]) != plainText(t.now) {
				return false, errAutoOld
			}
		}
		next.Revision = revision + 1
		d.Texts = &next
		return true, nil
	})
}

func sameTexts(a, b autoTexts) bool {
	if a.Title != b.Title || a.SortTitle != b.SortTitle || (a.Overview == nil) != (b.Overview == nil) {
		return false
	}
	return a.Overview == nil || *a.Overview == *b.Overview
}

// restoreAuto gives the texts of the source back (POST
// collections/auto/{ref}/textes-origine).
func (r *running) restoreAuto(ref string, revision int) error {
	return r.writeDisplay(ref, func(d *collectionDisplay) (bool, error) {
		was := d.Texts.own()
		switch {
		case sameTexts(was, autoTexts{}):
			return false, nil
		case was.Revision != revision:
			return false, errAutoOld
		}
		d.Texts = &autoTexts{Revision: revision + 1}
		return true, nil
	})
}

// setAutoPicture keeps a choice. The file it replaces is removed once the new
// choice is written.
func (r *running) setAutoPicture(ref string, wide bool, p autoPicture, revision int) error {
	old := ""
	err := r.writeDisplay(ref, func(d *collectionDisplay) (bool, error) {
		at := d.picture(wide)
		switch {
		case (*at).own() == p:
			return false, nil
		case (*at).revision() != revision:
			return false, errAutoOld
		}
		if p.Film != "" {
			if _, _, here := r.film(p.Film); !here {
				return false, errManualFilm
			}
		}
		old = (*at).own().File
		next := p
		next.Revision = revision + 1
		*at = &next
		return true, nil
	})
	if err == nil && old != "" {
		r.dropPicture(autoPicturesDir, old)
	}
	return err
}

// pictureAuto reads the choice of a picture (POST collections/auto/{ref}/affiche
// or fond): a file, or else one of the pictures offered. The file of the user
// is only read; a refusal leaves nothing behind.
func (r *running) pictureAuto(req *http.Request, c collection, sent pictureForm, wide bool) error {
	if len(sent.raw) > 0 {
		// Before the work: a page out of date is refused at once, and again
		// when writing.
		shared, ok := r.display.all()
		d := shared[c.Ref]
		if !ok {
			return errDisplayBroken
		}
		if (*d.picture(wide)).revision() != sent.revision {
			return errAutoOld
		}
		kind := posterKind
		if wide {
			kind = backdropKind
		}
		name, err := r.keepPicture(autoPicturesDir, pictureOwner(c.Ref), sent.raw, kind)
		if err != nil {
			return err
		}
		if err = r.setAutoPicture(c.Ref, wide, autoPicture{File: name}, sent.revision); err != nil {
			r.dropPicture(autoPicturesDir, name)
		}
		return err
	}
	var p autoPicture
	if film, ok := strings.CutPrefix(sent.choice, "film:"); ok {
		if !filmID.MatchString(film) {
			return errForm
		}
		if c.film(film) == nil {
			return errManualFilm
		}
		p.Film = film
	} else if name, ok := strings.CutPrefix(sent.choice, "source:"); ok {
		shared, _ := r.display.all()
		d := shared[c.Ref]
		p.Offered = name
		// Checked against what the source offers, unless it is the one in use.
		if (*d.picture(wide)).own() != p {
			found, err := r.env.Services.CollectionPictures(req.Context(), extension.KindFilm, c.Ref)
			list := found.Posters
			if wide {
				list = found.Backdrops
			}
			offered := false
			for _, o := range list {
				offered = offered || o.Name == name
			}
			if err != nil || !offered {
				return errPictureGone
			}
		}
	} else if sent.choice == "" {
		return errPictureChoice
	} else if sent.choice != "auto" {
		return errForm
	}
	return r.setAutoPicture(c.Ref, wide, p, sent.revision)
}

func (c collection) film(id string) *entry {
	for i := range c.Members {
		if m := &c.Members[i]; m.where == inLibrary && m.film.ID == id {
			return &m.film
		}
	}
	return nil
}

// customAuto answers the forms of the window Modifier.
func (r *running) customAuto(w http.ResponseWriter, req *http.Request) {
	ref, action := req.PathValue("ref"), req.PathValue("action")
	if !collectionRef.MatchString(ref) {
		http.NotFound(w, req)
		return
	}
	// The form is read first: a browser still sending would show no answer.
	var texts map[string]string
	var revision int
	var sent pictureForm
	var err error
	to := "image"
	switch action {
	case "textes":
		to = "textes"
		texts, revision, err = autoText(w, req)
	case "textes-origine":
		to = "textes"
		_, revision, err = r.revised(w, req)
	case "affiche", "fond":
		to = action
		sent, err = readPicture(req, true)
	default:
		http.NotFound(w, req)
		return
	}
	if err == nil {
		if choices, readable := r.auto.choices(); !readable {
			err = errAutoBroken
		} else if !choices.wants(ref) {
			err = errAutoOld
		} else if c, found := r.findAuto(req.Context(), ref); !found {
			r.renderAuto(w, req, http.StatusNotFound, "", "")
			return
		} else {
			switch action {
			case "textes":
				err = r.editAuto(c, texts, revision)
			case "textes-origine":
				err = r.restoreAuto(ref, revision)
			default:
				err = r.pictureAuto(req, c, sent, action == "fond")
			}
		}
	}
	if err != nil {
		code, text := r.autoCode(err)
		if action == "textes" && errors.Is(err, errAutoOld) {
			text = "Cette collection a changé entre-temps : rien n’a encore été enregistré. Votre saisie est gardée. Vérifiez-la, puis enregistrez."
		}
		// The window then asks to confirm, over the picture now in place.
		if (action == "affiche" || action == "fond") && errors.Is(err, errAutoOld) {
			req = req.WithContext(context.WithValue(req.Context(), pictureClash{}, action))
		}
		r.renderAuto(w, req, code, "", text)
		return
	}
	seeOther(w, "../"+ref+"?etat="+to)
}

// serveAutoPicture serves a picture sent for a collection (GET
// collections/auto/{ref}/image/{name}).
func (r *running) serveAutoPicture(w http.ResponseWriter, req *http.Request) {
	ref, name := req.PathValue("ref"), req.PathValue("name")
	shared, _ := r.display.all()
	d := shared[ref]
	if name == "" || !ownPicture(pictureOwner(ref), name) || (d.Poster.own().File != name && d.Backdrop.own().File != name) {
		http.NotFound(w, req)
		return
	}
	r.sendPicture(w, req, autoPicturesDir, name)
}

// ——— Fenêtre Modifier ———

// autoEdit is the window Modifier of an automatic collection.
type autoEdit struct {
	Source   string // "TMDB", "" while unknown
	Problem  string // the choices cannot be read
	Form     struct{ Title, SortTitle, Overview textField }
	Own      struct{ Title, Overview, Any bool }
	Theirs   struct{ Title, Overview string }
	Revision int
	Saved    bool
	Pictures []pictureEdit
}

// pictureClash is the key, in the context of a refused form, of the kind of
// picture changed meanwhile.
type pictureClash struct{}

// pictureEdit is the tab of a picture.
type pictureEdit struct {
	Kind, Name string // affiche, fond
	Wide       bool
	Revision   int
	Choice     string // as the form sends it, "" for a file of the user
	Clash      bool   // refused: changed since the page was shown
	Now        shownPicture
	Auto       bool
	Saved      bool
	Choices    *pictureChoices // nil: asked when the tab is opened
}

// pictureChoices are the pictures to choose from.
type pictureChoices struct {
	Kind, Source  string
	Wide          bool
	Auto          pick // follows the source
	Offered       []pick
	Films         []pick
	Note, Problem string
	More          bool // films left out
}

// autoEditView prepares the window. The pictures to choose from are not in
// it, unless asked: neither the source nor the disk is read for them.
func (r *running) autoEditView(req *http.Request, c collection, d collectionDisplay, poster, backdrop shownPicture, problem string) *autoEdit {
	own, q := d.Texts.own(), req.URL.Query()
	v := &autoEdit{Source: c.Source, Theirs: c.Theirs, Revision: own.Revision, Saved: q.Get("etat") == "textes"}
	v.Own.Title, v.Own.Overview = own.Title != "", own.Overview != nil
	v.Own.Any = !sameTexts(own, autoTexts{})
	form := url.Values(nil)
	if problem != "" && req.PathValue("action") == "textes" && len(req.PostForm["titre"]) == 1 {
		form = req.PostForm // what was typed is not lost by a refusal
	}
	for _, f := range []struct {
		at        *textField
		name, now string
	}{{&v.Form.Title, "titre", c.Title}, {&v.Form.SortTitle, "tri", own.SortTitle}, {&v.Form.Overview, "description", c.Overview}} {
		*f.at = textField{Value: f.now, Seen: f.now}
		if form != nil {
			*f.at = typed(form, f.name, f.now)
		}
	}
	for _, p := range []pictureEdit{{Kind: "affiche", Name: "Affiche", Now: poster}, {Kind: "fond", Name: "Fond", Wide: true, Now: backdrop}} {
		at := *d.picture(p.Wide)
		p.Revision, p.Auto, p.Saved = at.revision(), at.own() == autoPicture{}, q.Get("etat") == p.Kind
		p.Choice, p.Clash = at.own().choice(), req.Context().Value(pictureClash{}) == p.Kind
		if req.Method == http.MethodGet && q.Has("images") {
			p.Choices = r.pictureChoices(req.Context(), c, d, p.Wide)
		}
		v.Pictures = append(v.Pictures, p)
	}
	return v
}

func (r *running) pictureChoices(ctx context.Context, c collection, d collectionDisplay, wide bool) *pictureChoices {
	now := (*d.picture(wide)).own()
	v := &pictureChoices{Kind: "affiche", Source: c.Source, Wide: wide, Auto: pick{Checked: now == autoPicture{}}}
	limit, ask := postersOnPage, extension.Services.Image
	if wide {
		v.Kind, v.Auto.Image = "fond", c.Backdrop
		limit, ask = backdropsOnPage, extension.Services.Backdrop
	} else {
		v.Auto.Image = r.picture(ctx, c)
	}
	found, err := r.env.Services.CollectionPictures(ctx, extension.KindFilm, c.Ref)
	list := found.Posters
	if wide {
		list = found.Backdrops
	}
	v.Note = found.Note
	if err != nil {
		v.Problem = err.Error()
	}
	for _, o := range list {
		v.Offered = append(v.Offered, pick{ID: o.Name, Title: o.Label, Image: o.Image, Checked: now.Offered == o.Name})
	}
	asked := 0
	for _, m := range c.Members {
		if m.where != inLibrary {
			continue
		}
		if asked++; asked > limit {
			v.More = true
			break
		}
		if img := ask(r.env.Services, ctx, extID+"/"+m.film.ID); img != "" {
			v.Films = append(v.Films, pick{ID: m.film.ID, Title: m.film.Title, Image: img, Checked: now.Film == m.film.ID})
		}
	}
	return v
}

// autoPictures gives the pictures to choose from (GET
// collections/auto/{ref}/images/{kind}): a part of the page, asked by the
// window when the tab is opened.
func (r *running) autoPictures(w http.ResponseWriter, req *http.Request) {
	ref, kind := req.PathValue("ref"), req.PathValue("kind")
	choices, ok := r.auto.choices()
	if (kind != "affiche" && kind != "fond") || !collectionRef.MatchString(ref) || !ok || !choices.wants(ref) {
		http.NotFound(w, req)
		return
	}
	c, found := r.findAuto(req.Context(), ref)
	if !found {
		http.NotFound(w, req)
		return
	}
	shared, _ := r.display.all()
	v := r.pictureChoices(req.Context(), c, shared[ref], kind == "fond")
	if req.Context().Err() != nil {
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = collectionTemplate.ExecuteTemplate(w, "images", v)
}

const autoEditTemplate = `
{{- define "images"}}
<h4>{{if .Wide}}Proposés{{else}}Proposées{{end}}{{with .Source}} par {{.}}{{end}}</h4>
{{- with .Note}}
<p class="mosaune-discret">{{.}}</p>
{{- end}}
<div class="mosaune-images{{if .Wide}} mosaune-images-larges{{end}}">
<label class="mosaune-image-choix"><input type="radio" name="image" value="auto"{{if .Auto.Checked}} checked{{end}}>{{with .Auto.Image}}<img src="{{.}}" alt="">{{end}}<span class="{{if .Auto.Image}}mosaune-image-legende{{else}}mosaune-image-defaut{{end}}">Automatique{{with .Source}} ({{.}}){{end}}</span></label>
{{- range .Offered}}
<label class="mosaune-image-choix"><input type="radio" name="image" value="source:{{.ID}}"{{if .Checked}} checked{{end}}><img src="{{.Image}}" alt="{{.Title}}" loading="lazy"></label>
{{- end}}
</div>
<p class="mosaune-discret">« Automatique » suit les changements de {{with .Source}}{{.}}{{else}}la source{{end}}. Une image choisie, elle, reste.</p>
{{- with .Problem}}
<p class="mosaune-discret" data-images-probleme>Autres images indisponibles : {{.}}</p>
{{- end}}
{{- if .Films}}
<h4>{{if .Wide}}Fonds{{else}}Affiches{{end}} de vos films</h4>
<div class="mosaune-images{{if .Wide}} mosaune-images-larges{{end}}">
{{- range .Films}}
<label class="mosaune-image-choix"><input type="radio" name="image" value="film:{{.ID}}"{{if .Checked}} checked{{end}}><img src="{{.Image}}" alt="{{.Title}}" loading="lazy"></label>
{{- end}}
</div>
{{- if .More}}
<p class="mosaune-discret">Seuls les premiers films sont proposés.</p>
{{- end}}
{{- end}}
{{- end}}
{{- define "modifier-auto"}}
<div id="modifier" class="mosaune-fenetre mosaune-fenetre-large" popover aria-labelledby="modifier-titre">
<div class="mosaune-fenetre-tete">
<h2 id="modifier-titre" data-icone="modifier">Modifier {{.C.Title}}</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="modifier" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
<div class="mosaune-onglets">
{{- $at := printf "%scollections/auto/%s" .Up .Ref}}
{{- with .Edit}}
{{- $e := .}}
<section class="mosaune-onglet" id="onglet-general" data-nom-onglet="Général">
<h3 class="mosaune-onglet-titre">Général</h3>
{{- if .Problem}}
<p class="mosaune-alerte" role="alert">{{.Problem}}</p>
{{- else}}
<form id="textes" method="post" action="{{$at}}/textes" class="mosaune-formulaire" autocomplete="off" data-mosaune-brouillon="films/auto/{{$.Ref}}"{{if .Saved}} data-mosaune-enregistre{{end}}>
<input type="hidden" name="revision" value="{{.Revision}}">
<p><label for="titre">Titre</label>
<input type="text" id="titre" name="titre" value="{{.Form.Title.Value}}" required maxlength="200" autocomplete="off">
{{- if .Own.Title}}<small class="mosaune-discret">{{with .Source}}Sur {{.}}{{else}}À l’origine{{end}} : {{.Theirs.Title}}</small>{{end}}{{template "autre" .Form.Title}}</p>
<p><label for="tri">Titre pour le tri</label>
<input type="text" id="tri" name="tri" value="{{.Form.SortTitle.Value}}" maxlength="200" autocomplete="off" placeholder="Comme le titre" aria-describedby="tri-aide">
<small id="tri-aide" class="mosaune-discret">Vide : la collection est classée à son titre.</small>{{template "autre" .Form.SortTitle}}</p>
<p><label for="description">Description</label>
<textarea id="description" name="description" rows="5" maxlength="5000" aria-describedby="description-aide">
{{.Form.Overview.Value}}</textarea>
<small id="description-aide" class="mosaune-discret">{{if not .Own.Overview}}Elle suit {{with .Source}}{{.}}{{else}}la source{{end}} tant que vous ne la changez pas.{{else if .Form.Overview.Seen}}Votre description.{{else}}Vous avez choisi de ne montrer aucune description.{{end}}</small>{{template "autre" .Form.Overview}}</p>
<input type="hidden" name="titre-vu" value="{{.Form.Title.Seen}}">
<input type="hidden" name="tri-vu" value="{{.Form.SortTitle.Seen}}">
<input type="hidden" name="description-vu" value="{{.Form.Overview.Seen}}">
<input type="hidden" name="titre-repris" value="">
<input type="hidden" name="tri-repris" value="">
<input type="hidden" name="description-repris" value="">
<div class="mosaune-fenetre-pied">
<p role="status"><span data-mosaune-si="propre" hidden>Textes enregistrés</span><span data-mosaune-si="modifie" hidden><strong>Textes pas encore enregistrés</strong></span><span data-mosaune-si="rendu" hidden>Modifications annulées</span><small data-mosaune-fragile hidden>Ce navigateur ne peut plus garder vos textes : enregistrez avant de recharger ou de fermer la page.</small></p>
<span data-mosaune-si="modifie" hidden><button type="button" class="mosaune-bouton" data-mosaune-annuler>Annuler</button></span>
<span data-mosaune-si="rendu" hidden><button type="button" class="mosaune-bouton" data-mosaune-retablir>Rétablir</button></span>
<button type="submit" id="enregistrer-textes" class="mosaune-bouton mosaune-bouton-principal">Enregistrer</button>
</div>
</form>
{{- if .Own.Any}}
<form id="textes-origine" method="post" action="{{$at}}/textes-origine">
<input type="hidden" name="revision" value="{{.Revision}}">
<p><button type="submit" class="mosaune-bouton">Revenir aux textes {{with .Source}}de {{.}}{{else}}d’origine{{end}}</button></p>
</form>
{{- end}}
{{- end}}
</section>
{{- range .Pictures}}
<section class="mosaune-onglet" id="onglet-{{.Kind}}" data-nom-onglet="{{.Name}}">
<h3 class="mosaune-onglet-titre">{{.Name}}</h3>
{{- if $e.Problem}}
<p class="mosaune-alerte" role="alert">{{$e.Problem}}</p>
{{- else}}
<form id="choix-{{.Kind}}" method="post" action="{{$at}}/{{.Kind}}" enctype="multipart/form-data" class="mosaune-formulaire" autocomplete="off" data-mosaune-choix-image="{{.Choice}}" data-mosaune-revision="{{.Revision}}"{{if .Saved}} data-mosaune-enregistre{{end}}{{if .Clash}} data-mosaune-conflit{{end}}>
<input type="hidden" name="revision" value="{{.Revision}}">
<p class="mosaune-alerte" role="alert" data-mosaune-si-conflit hidden>{{if .Wide}}Un autre fond a été enregistré{{else}}Une autre affiche a été enregistrée{{end}} entre-temps : c’est maintenant l’image « {{if .Wide}}Actuel{{else}}Actuelle{{end}} ». Rien n’a été remplacé. Votre choix est gardé.</p>
<div class="mosaune-comparer{{if .Wide}} mosaune-comparer-large{{end}}">
<figure><span class="mosaune-jaquette" data-teinte="{{$.Tint}}">{{if .Now.Image}}<img src="{{.Now.Image}}" alt="{{.Name}} de {{$.C.Title}}"{{with .Now.Fallback}} data-mosaune-repli="{{.}}"{{end}}>{{else}}Aucune image{{end}}</span>
<figcaption class="mosaune-discret">{{if .Wide}}Actuel{{else}}Actuelle{{end}}{{if .Auto}} · automatique{{end}}</figcaption></figure>
<figure id="apercu-{{.Kind}}" hidden><span class="mosaune-jaquette"><img alt="" hidden data-mosaune-apercu-image><canvas hidden role="img" aria-label="Aperçu de l’image choisie"></canvas></span>
<figcaption role="status" data-mosaune-apercu-texte></figcaption></figure>
</div>
<p class="mosaune-discret mosaune-si-repli"{{if .Now.Missing}} data-montre{{end}}>L’image choisie n’est pas disponible pour le moment : l’image automatique la remplace. Votre choix est gardé.</p>
<p><label for="fichier-{{.Kind}}">Image de l’appareil</label>
<input type="file" id="fichier-{{.Kind}}" name="fichier" accept="image/jpeg,image/png" aria-describedby="fichier-{{.Kind}}-aide" data-mosaune-apercu="apercu-{{.Kind}}" data-mosaune-octets="10485760">
<small id="fichier-{{.Kind}}-aide" class="mosaune-discret">JPEG ou PNG, 10 Mio au plus. Mosaune en garde une copie réduite.<noscript> Elle passe avant une image cochée.</noscript></small></p>
{{- if .Choices}}
<div id="images-{{.Kind}}">{{template "images" .Choices}}</div>
{{- else}}
<div id="images-{{.Kind}}" data-mosaune-contenu="{{$at}}/images/{{.Kind}}"><p class="mosaune-discret" role="status" data-mosaune-attente>Chargement des images…</p><noscript><p><a href="{{$at}}?images=1">Charger les images proposées</a>, puis rouvrir Modifier.</p></noscript></div>
{{- end}}
<div class="mosaune-fenetre-pied"><button type="button" class="mosaune-bouton" data-mosaune-abandonner hidden>Garder l’image actuelle</button><button type="submit" id="utiliser-{{.Kind}}" class="mosaune-bouton mosaune-bouton-principal" data-mosaune-remplacer="Remplacer {{if .Wide}}le fond actuel{{else}}l’affiche actuelle{{end}}">Utiliser cette image</button></div>
</form>
{{- end}}
</section>
{{- end}}
{{- end}}
<section class="mosaune-onglet" id="onglet-visibilite" data-nom-onglet="Visibilité">
<h3 class="mosaune-onglet-titre">Visibilité</h3>
<form id="masquer" method="post" action="{{$at}}/masquer">
<input type="hidden" name="revision" value="{{.Revision}}">
<p>Masquée, elle disparaît de l’onglet Collections, des filtres et des fiches de ses films. Elle le reste, même si vous ajoutez d’autres films de la saga. Vos modifications sont gardées. Paramètres › Films permet de l’afficher de nouveau.</p>
<p class="mosaune-fenetre-pied"><button type="submit" class="mosaune-bouton">Masquer cette collection</button></p>
</form>
</section>
</div>
</div>
{{- end}}`
