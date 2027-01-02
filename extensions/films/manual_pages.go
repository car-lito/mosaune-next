package films

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"mosaune/internal/extension"
)

// The pages of the user's collections (manual.go): the same page as a saga
// to look at one, and those that change it.

const kindManual = "manuelle"

func byID(all []entry) map[string]*entry {
	out := make(map[string]*entry, len(all))
	for i := range all {
		out[all[i].ID] = &all[i]
	}
	return out
}

// makeManual builds a collection with the films as they are now. One whose
// file is not found keeps its place.
func makeManual(id string, c *savedCollection, films map[string]*entry) collection {
	out := collection{Ref: id, Kind: kindManual, Title: c.Title, SortTitle: c.Title, Overview: c.Overview, Members: make([]member, len(c.Films))}
	if c.SortTitle != "" {
		out.SortTitle = c.SortTitle
	}
	for i, f := range c.Films {
		if e := films[f.ID]; e != nil {
			out.Members[i] = member{where: inLibrary, film: *e, date: e.released()}
			continue
		}
		m := member{where: lost, item: extension.Result{ID: f.ID, Title: f.Title, Year: f.Year, Kind: extension.KindFilm}}
		if f.Year > 0 {
			m.date = strconv.Itoa(f.Year)
		}
		out.Members[i] = m
	}
	if c.ByDate {
		sortByDate(out.Members)
	}
	return out
}

func sortByDate(list []member) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i].date, list[j].date
		if (a == "") != (b == "") {
			return a != ""
		}
		return a < b
	})
}

func pictureAddress(id, file string) string {
	return "/x/" + extID + "/collections/" + id + "/image/" + file
}

// manualPoster is the picture chosen, or that of the first film which has
// one. A choice whose film is not found stays, and comes back with it.
func (r *running) manualPoster(ctx context.Context, id string, c *savedCollection, films map[string]*entry) string {
	if c.Poster.File != "" {
		return pictureAddress(id, c.Poster.File)
	}
	if r.env.Services == nil {
		return ""
	}
	if f := c.Poster.Film; f != "" && films[f] != nil {
		if img := r.env.Services.Image(ctx, extID+"/"+f); img != "" {
			return img
		}
	}
	for _, m := range c.Films {
		if films[m.ID] != nil {
			if img := r.env.Services.Image(ctx, extID+"/"+m.ID); img != "" {
				return img
			}
		}
	}
	return ""
}

// manualBackdrop is asked for one collection at a time, and tries a few
// films only: the source reads each from the disk.
func (r *running) manualBackdrop(ctx context.Context, id string, c *savedCollection, films map[string]*entry) string {
	if c.Backdrop.File != "" {
		return pictureAddress(id, c.Backdrop.File)
	}
	if r.env.Services == nil {
		return ""
	}
	try := []string{c.Backdrop.Film}
	for _, m := range c.Films {
		if len(try) > 3 {
			break
		}
		if films[m.ID] != nil {
			try = append(try, m.ID)
		}
	}
	for _, f := range try {
		if f != "" && films[f] != nil {
			if img := r.env.Services.Backdrop(ctx, extID+"/"+f); img != "" {
				return img
			}
		}
	}
	return ""
}

// ——— Voir ———

var manualMessages = map[string]string{
	"enregistree": "Modifications enregistrées.",
	"creee":       "Collection créée.",
	"ordre":       "Ordre enregistré.",
	"retire":      "Film retiré de la collection.",
	"ajoutes":     "Films ajoutés à la collection.",
	"retrouve":    "Film retrouvé : il a repris sa place.",
	"image":       "Image enregistrée.",
}

func (r *running) manualPage(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	c, broken := r.manual.get(id)
	if c == nil {
		r.manualMissing(w, req, broken, "../")
		return
	}
	films := byID(r.entries(req.Context()))
	model := makeManual(id, c, films)
	data := collectionView{Message: manualMessages[req.URL.Query().Get("etat")], Up: "../", Ref: id, Tint: teinte(id), C: model, Manual: true,
		Image: r.manualPoster(req.Context(), id, c, films), Facts: model.facts(), Cards: r.memberCards(req.Context(), model, "../"), Heading: "Dans votre ordre"}
	data.C.Backdrop = r.manualBackdrop(req.Context(), id, c, films)
	if c.ByDate {
		data.Heading = "Dans l’ordre de sortie"
	}
	var scripts []string
	var player string
	if data.Queue, player = r.queueAddress(model, data.Up); player != "" {
		scripts = append(scripts, player)
	}
	data.Shell = extension.NewShell(req, r.env.Services, c.Title+" · Films", scripts...)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = collectionTemplate.Execute(w, data)
}

// manualMissing says why there is no such collection to show.
func (r *running) manualMissing(w http.ResponseWriter, req *http.Request, broken bool, up string) {
	data := collectionView{Up: up, State: "supprimee", Manual: true}
	code := http.StatusNotFound
	if broken {
		data.State, code = "fichier", http.StatusConflict
	}
	data.Shell = extension.NewShell(req, r.env.Services, "Collection · Films")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = collectionTemplate.Execute(w, data)
}

// ——— Créer ———

// Refusals of a creation are shown on the tab, by name: the page of the form
// may be that of a film.
var createProblems = map[string]error{"titre": errManualTitle, "limite": errManualMany, "film": errManualFilm, "formulaire": errForm, "conflit": errManualOld,
	"echec": errors.New("La collection n’a pas pu être enregistrée dans le volume.")}

func (r *running) newManual(w http.ResponseWriter, req *http.Request) {
	refuse := func(why string) { seeOther(w, "../collections?probleme="+why) }
	values, ok := fields(w, req, "id", "film", "titre")
	if !ok || !manualID.MatchString(values["id"]) || (values["film"] != "" && !filmID.MatchString(values["film"])) {
		refuse("formulaire")
		return
	}
	title, ok := cleanTitle(values["titre"], true)
	if !ok {
		refuse("titre")
		return
	}
	err := r.createManual(values["id"], title, values["film"])
	switch {
	case errors.Is(err, errManualMany):
		refuse("limite")
	case errors.Is(err, errManualFilm):
		refuse("film")
	case errors.Is(err, errManualOld), errors.Is(err, errManualBroken):
		refuse("conflit")
	case err != nil:
		r.env.Log.Printf("collection : %v", err)
		refuse("echec")
	case values["film"] != "":
		seeOther(w, "../fiche/"+values["film"]+"?etat=collection-creee")
	default:
		seeOther(w, values["id"]+"/modifier?etat=creee")
	}
}

// ——— Modifier ———

type orderRow struct {
	ID, Title, Image string
	Year, Tint       int
	Before, After    int // places the buttons ask for
	First, Last      bool
	Lost             bool
}

// pick is a film offered, to add, to put in place of another or for its
// picture.
type pick struct {
	ID, Title, Image string
	Year, Tint       int
	In, Checked      bool
}

// textField is a text of the form. Seen is what was saved when the form was
// shown: sent back with it, it tells what the user changed.
type textField struct {
	Value, Seen string
	Other       string // what is saved now, when both were changed
	Clash       bool
}

// typed is what a refused form had. When now, what is saved, is not what the
// user saw, a field they left alone follows it; one changed on both sides
// keeps what they typed and shows the other text. Saving again then is a
// choice, never an accident.
func typed(form url.Values, name, now string) textField {
	mine := form.Get(name)
	out := textField{Value: mine, Seen: now}
	seen, told := form[name+seenSuffix]
	switch {
	case plainText(mine) == now || (told && plainText(seen[0]) == now):
	case told && plainText(seen[0]) == plainText(mine) && form.Get(name+againSuffix) == "":
		out.Value = now
	default:
		out.Clash, out.Other = true, now
	}
	return out
}

const (
	seenSuffix = "-vu"
	// Set to 1 by brouillon.js on a text typed before another was saved: the
	// user chose it, even when it is the one they had seen.
	againSuffix = "-repris"
)

func plainText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

type manualView struct {
	Shell            extension.Shell
	Message, Problem string
	Page             string // modifier, ajouter, retrouver, affiche, fond
	Saved            bool   // the texts sent have just been saved
	ID               string
	Revision         int
	Title            string // as kept
	Form             struct{ Title, SortTitle, Overview textField }
	ByDate           bool
	Image            string
	Tint             int
	Rows             []orderRow

	Query         string
	Searched      bool
	Picks         []pick
	Kept          []pick // checked before another search
	More          bool
	Old           savedMember
	Wide          bool   // the pictures are backdrops
	Own           string // picture sent, in use
	Auto          bool
	Previous, Nxt string
}

const (
	offered       = 60  // films of a search
	maxPicked     = 200 // films checked over several searches
	postersOnPage = 48
	// Each backdrop is read from the disk by the source.
	backdropsOnPage = 18
)

func (r *running) manualForm(w http.ResponseWriter, req *http.Request) {
	switch req.PathValue("action") {
	case "file":
		r.manualQueue(w, req)
	case "modifier", "ajouter", "retrouver", "affiche", "fond":
		r.renderManual(w, req, req.PathValue("action"), http.StatusOK, nil)
	case "ordre", "deplacer", "retirer", "supprimer":
		seeOther(w, "modifier")
	case "affiche-fichier", "fond-fichier":
		seeOther(w, strings.TrimSuffix(req.PathValue("action"), "-fichier"))
	default:
		http.NotFound(w, req)
	}
}

// renderManual shows one of the pages that change a collection, after a
// refusal too: every form has an address of the same depth.
func (r *running) renderManual(w http.ResponseWriter, req *http.Request, page string, code int, problem error) {
	ctx, id := req.Context(), req.PathValue("id")
	c, broken := r.manual.get(id)
	if c == nil {
		r.manualMissing(w, req, broken, "../../")
		return
	}
	q := req.URL.Query()
	if req.Method == http.MethodPost {
		q = req.PostForm
	}
	v := manualView{Page: page, ID: id, Revision: c.Revision, Title: c.Title, ByDate: c.ByDate, Tint: teinte(id)}
	if problem != nil {
		v.Problem = problem.Error()
	} else {
		v.Message = manualMessages[q.Get("etat")]
		v.Saved = q.Get("etat") == "enregistree"
	}
	all := r.entries(ctx)
	films := byID(all)
	title := "Modifier · " + c.Title
	switch page {
	case "ajouter":
		title = "Ajouter des films · " + c.Title
		v.Query = cleanQuery(q.Get("q"))
		var found []entry
		if v.Searched = v.Query != ""; v.Searched {
			found = searchFilms(all, v.Query)
		} else {
			for _, e := range all {
				if c.place(e.ID) < 0 {
					found = append(found, e)
				}
			}
			sortEntries(found, sortAdded, descending)
			found = found[:min(len(found), 24)]
		}
		v.More = len(found) > offered
		found = found[:min(len(found), offered)]
		// What was checked stays, from one search to the next.
		checked := map[string]bool{}
		for _, f := range q["film"] {
			if films[f] == nil || c.place(f) >= 0 || checked[f] {
				continue
			}
			if len(checked) == maxPicked {
				v.Problem = errManyPicked.Error()
				break
			}
			checked[f] = true
		}
		shown := map[string]bool{}
		for _, e := range found {
			shown[e.ID] = true
		}
		var kept []entry
		for _, f := range q["film"] {
			if checked[f] && !shown[f] {
				shown[f] = true
				kept = append(kept, *films[f])
			}
		}
		v.Kept = r.picks(ctx, kept, func(p *pick) { p.Checked = true })
		v.Picks = r.picks(ctx, found, func(p *pick) { p.In, p.Checked = c.place(p.ID) >= 0, checked[p.ID] })
	case "retrouver":
		i := c.place(q.Get("film"))
		if i < 0 || films[q.Get("film")] != nil {
			if problem != nil {
				r.renderManual(w, req, "modifier", code, problem)
				return
			}
			seeOther(w, "modifier")
			return
		}
		title = "Retrouver un film · " + c.Title
		v.Old, v.Query = c.Films[i], cleanQuery(q.Get("q"))
		var found []entry
		if v.Searched = v.Query != ""; v.Searched {
			found = searchFilms(all, v.Query)
		} else {
			name := extension.Fold(v.Old.Title)
			for _, e := range all {
				if name != "" && (extension.Fold(e.Title) == name || extension.Fold(e.Folder.Title) == name) {
					found = append(found, e)
				}
			}
		}
		v.More = len(found) > offered
		v.Picks = r.picks(ctx, found[:min(len(found), offered)], func(p *pick) { p.In = c.place(p.ID) >= 0 })
	case "affiche", "fond":
		title = "Affiche · " + c.Title
		chosen, size, ask := c.Poster, postersOnPage, extension.Services.Image
		if v.Wide = page == "fond"; v.Wide {
			title = "Fond · " + c.Title
			chosen, size, ask = c.Backdrop, backdropsOnPage, extension.Services.Backdrop
		}
		if chosen.File != "" {
			v.Own = pictureAddress(id, chosen.File)
		}
		v.Auto = chosen == savedPicture{}
		here := make([]entry, 0, len(c.Films))
		for _, m := range c.Films {
			if e := films[m.ID]; e != nil {
				here = append(here, *e)
			}
		}
		from, _ := strconv.Atoi(q.Get("depuis"))
		from = min(max(from, 0), len(here))
		until := min(from+size, len(here))
		if from > 0 {
			v.Previous = page + "?depuis=" + strconv.Itoa(max(0, from-size))
		}
		if until < len(here) {
			v.Nxt = page + "?depuis=" + strconv.Itoa(until)
		}
		if r.env.Services != nil {
			for _, e := range here[from:until] {
				if img := ask(r.env.Services, ctx, extID+"/"+e.ID); img != "" {
					v.Picks = append(v.Picks, pick{ID: e.ID, Title: e.Title, Year: e.Year, Image: img, Checked: chosen.Film == e.ID})
				}
			}
		}
	default:
		v.Form.Title = textField{Value: c.Title, Seen: c.Title}
		v.Form.SortTitle = textField{Value: c.SortTitle, Seen: c.SortTitle}
		v.Form.Overview = textField{Value: c.Overview, Seen: c.Overview}
		if problem != nil && req.PathValue("action") == "modifier" && len(req.PostForm["titre"]) == 1 {
			// What was typed is not lost by a refusal.
			v.Form.Title, v.Form.SortTitle, v.Form.Overview = typed(q, "titre", c.Title), typed(q, "tri", c.SortTitle), typed(q, "description", c.Overview)
			if problem == errManualOld {
				v.Problem = "Cette collection a changé entre-temps : rien n’a encore été enregistré. Votre saisie est gardée. Vérifiez-la, puis enregistrez."
			}
		}
		v.Image = r.manualPoster(ctx, id, c, films)
		model := makeManual(id, c, films)
		v.Rows = make([]orderRow, len(model.Members))
		for i, m := range model.Members {
			row := orderRow{ID: m.item.ID, Title: m.item.Title, Year: m.item.Year, Before: i - 1, After: i + 1, First: i == 0, Last: i == len(model.Members)-1, Lost: m.where == lost}
			if m.where == inLibrary {
				row.ID, row.Title, row.Year = m.film.ID, m.film.Title, m.film.Year
				if r.env.Services != nil {
					row.Image = r.env.Services.Image(ctx, extID+"/"+row.ID)
				}
			}
			row.Tint = teinte(row.ID)
			v.Rows[i] = row
		}
	}
	v.Shell = extension.NewShell(req, r.env.Services, title)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = manualTemplate.Execute(w, v)
}

func (r *running) picks(ctx context.Context, list []entry, more func(*pick)) []pick {
	out := make([]pick, len(list))
	for i, e := range list {
		out[i] = pick{ID: e.ID, Title: e.Title, Year: e.Year, Tint: teinte(e.ID)}
		if r.env.Services != nil {
			out[i].Image = r.env.Services.Image(ctx, extID+"/"+e.ID)
		}
		more(&out[i])
	}
	return out
}

func cleanQuery(s string) string {
	if s = strings.TrimSpace(s); len(s) > maxFilterValue {
		return ""
	}
	return s
}

// searchFilms finds the films whose title, or that of their folder, has
// every word of text, in the order of the titles.
func searchFilms(all []entry, text string) []entry {
	var words []string
	for _, w := range strings.Fields(text) {
		if k := extension.Fold(w); k != "" {
			words = append(words, k)
		}
	}
	var out []entry
	if len(words) == 0 {
		return nil
	}
next:
	for _, e := range all {
		name := extension.Fold(e.Title) + " " + extension.Fold(e.Folder.Title) + " " + strconv.Itoa(e.Year)
		for _, w := range words {
			if !strings.Contains(name, w) {
				continue next
			}
		}
		out = append(out, e)
	}
	return out
}

// manualCode is the status of a refusal; an error that is not one of ours is
// logged and said without its details.
func (r *running) manualCode(err error) (int, error) {
	for _, known := range []error{errManualOld, errManualBroken, errManualFull, errManualFilm, errManualFound, errManualPending} {
		if errors.Is(err, known) {
			return http.StatusConflict, known
		}
	}
	for _, known := range []error{errForm, errNoPick, errManyPicked, errManualTitle, errManualSort, errManualOverview, errPictureNone, errPictureType, errPictureSize} {
		if errors.Is(err, known) {
			return http.StatusBadRequest, known
		}
	}
	if errors.Is(err, errManualLater) {
		return http.StatusInternalServerError, errManualLater // logged already
	}
	if errors.Is(err, errPictureBig) {
		return http.StatusRequestEntityTooLarge, errPictureBig
	}
	r.env.Log.Printf("collection : %v", err)
	return http.StatusInternalServerError, errors.New("La modification n’a pas pu être enregistrée dans le volume.")
}

func (r *running) manualAction(w http.ResponseWriter, req *http.Request) {
	id, action := req.PathValue("id"), req.PathValue("action")
	if !manualID.MatchString(id) {
		http.NotFound(w, req)
		return
	}
	page, to, revision, err := "modifier", "modifier", 0, error(nil)
	switch action {
	case "modifier":
		to, err = "modifier?etat=enregistree", r.editManual(w, req, id)
	case "ordre":
		var v map[string]string
		var rev int
		if v, rev, err = r.revised(w, req, "ordre"); err == nil {
			if v["ordre"] != "date" && v["ordre"] != "choisi" {
				err = errForm
				break
			}
			_, err = r.writeManual(id, rev, func(c *savedCollection) error { c.ByDate = v["ordre"] == "date"; return nil })
		}
	case "deplacer":
		var v map[string]string
		var rev int
		if v, rev, err = r.revised(w, req, "deplacer"); err == nil {
			film, place, _ := strings.Cut(v["deplacer"], ":")
			at, number := revisionField(place)
			if !filmID.MatchString(film) || !number {
				err = errForm
				break
			}
			to = "modifier?etat=ordre"
			revision, err = r.moveFilm(id, rev, film, at)
		}
	case "retirer":
		var v map[string]string
		var rev int
		if v, rev, err = r.revised(w, req, "retirer"); err == nil {
			if !filmID.MatchString(v["retirer"]) {
				err = errForm
				break
			}
			to = "modifier?etat=retire"
			revision, err = r.removeFilm(id, rev, v["retirer"])
		}
	case "ajouter":
		page = "ajouter"
		to, err = r.addPicked(w, req, id)
	case "retrouver":
		page, to = "retrouver", "modifier?etat=retrouve"
		var v map[string]string
		var rev int
		if v, rev, err = r.revised(w, req, "film", "par"); err == nil {
			if !filmID.MatchString(v["film"]) || !filmID.MatchString(v["par"]) {
				err = errForm
				break
			}
			err = r.replaceFilm(id, rev, v["film"], v["par"])
		}
	case "affiche", "fond":
		page, to = action, action+"?etat=image"
		err = r.choosePicture(w, req, id, action == "fond")
	case "affiche-fichier", "fond-fichier":
		page = strings.TrimSuffix(action, "-fichier")
		to = page + "?etat=image"
		err = r.receivePicture(req, id, page == "fond")
	case "supprimer":
		var rev int
		if _, rev, err = r.revised(w, req); err == nil {
			to, err = "../../collections?etat=supprimee", r.deleteManual(id, rev)
		}
	default:
		http.NotFound(w, req)
		return
	}
	light := req.Header.Get("Accept") == "application/json" // ordonner.js
	if err != nil {
		if errors.Is(err, errManualGone) && !light {
			r.manualMissing(w, req, false, "../../")
			return
		}
		code, said := http.StatusNotFound, errManualGone
		if !errors.Is(err, errManualGone) {
			code, said = r.manualCode(err)
		}
		if light {
			answer(w, code, map[string]any{"probleme": said.Error()})
			return
		}
		r.renderManual(w, req, page, code, said)
		return
	}
	if light && revision > 0 {
		answer(w, http.StatusOK, map[string]any{"revision": revision})
		return
	}
	seeOther(w, to)
}

func answer(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// revised reads a small form with the revision it was shown for.
func (r *running) revised(w http.ResponseWriter, req *http.Request, names ...string) (map[string]string, int, error) {
	v, ok := fields(w, req, append(names, "revision")...)
	revision, number := revisionField(v["revision"])
	if !ok || !number {
		return nil, 0, errForm
	}
	return v, revision, nil
}

func (r *running) editManual(w http.ResponseWriter, req *http.Request, id string) error {
	names := []string{"revision", "titre", "tri", "description"}
	req.Body = http.MaxBytesReader(w, req.Body, 64<<10)
	if req.ParseForm() != nil {
		return errForm // said once only: a second reading would not see it
	}
	for _, suffix := range []string{seenSuffix, againSuffix} {
		if req.PostForm.Has("titre" + suffix) {
			names = append(names, "titre"+suffix, "tri"+suffix, "description"+suffix)
		}
	}
	v, ok := fieldsWithin(w, req, 64<<10, names...)
	revision, number := revisionField(v["revision"])
	if !ok || !number {
		return errForm
	}
	for _, name := range []string{"titre", "tri", "description"} {
		if again := v[name+againSuffix]; again != "" && again != "1" {
			return errForm
		}
	}
	title, ok := cleanTitle(v["titre"], true)
	if !ok {
		return errManualTitle
	}
	sorted, ok := cleanTitle(v["tri"], false)
	if !ok {
		return errManualSort
	}
	overview, ok := cleanText(v["description"], maxOverview)
	if !ok {
		return errManualOverview
	}
	if sorted == title {
		sorted = ""
	}
	_, err := r.writeManual(id, revision, func(c *savedCollection) error {
		// Texts typed before other pages were seen (brouillon.js) come with
		// the revision of now: what the user had in front of them decides.
		for _, t := range []struct{ name, now, next string }{{"titre", c.Title, title}, {"tri", c.SortTitle, sorted}, {"description", c.Overview, overview}} {
			if seen, told := v[t.name+seenSuffix]; told && t.now != t.next && plainText(seen) != t.now {
				return errManualOld
			}
		}
		c.Title, c.SortTitle, c.Overview = title, sorted, overview
		return nil
	})
	return err
}

// addPicked adds the films checked (POST collections/{id}/ajouter): film may
// be there several times. It returns the same search, to go on, or the page of
// the collection (puis=terminer).
func (r *running) addPicked(w http.ResponseWriter, req *http.Request, id string) (string, error) {
	req.Body = http.MaxBytesReader(w, req.Body, 16<<10) // maxPicked fits
	if req.ParseForm() != nil || req.URL.RawQuery != "" {
		return "", errForm
	}
	form := req.PostForm
	for name, values := range form {
		if (name != "film" && name != "revision" && name != "q" && name != "puis") || (name != "film" && len(values) != 1) {
			return "", errForm
		}
	}
	revision, number := revisionField(form.Get("revision"))
	films := form["film"]
	then := form.Get("puis")
	if !number || (form.Has("puis") && then != "terminer") {
		return "", errForm
	}
	if len(films) > maxPicked {
		return "", errManyPicked
	}
	if len(films) == 0 && then != "" {
		return "modifier", nil
	}
	if len(films) == 0 {
		return "", errNoPick
	}
	for _, f := range films {
		if !filmID.MatchString(f) {
			return "", errForm
		}
	}
	if _, err := r.addFilms(id, revision, films); err != nil {
		return "", err
	}
	if then != "" {
		return "modifier?etat=ajoutes", nil
	}
	back := url.Values{"etat": {"ajoutes"}}
	if q := cleanQuery(form.Get("q")); q != "" {
		back.Set("q", q)
	}
	return "ajouter?" + back.Encode(), nil
}

// choosePicture takes that of a film of the collection, or none (POST
// collections/{id}/affiche or fond). A picture sent before is then removed.
func (r *running) choosePicture(w http.ResponseWriter, req *http.Request, id string, wide bool) error {
	v, revision, err := r.revised(w, req, "image")
	if err != nil {
		return err
	}
	var p savedPicture
	if film, ok := strings.CutPrefix(v["image"], "film:"); ok && filmID.MatchString(film) {
		p.Film = film
	} else if v["image"] != "auto" && v["image"] != "envoyee" {
		return errForm
	}
	_, err = r.writeManual(id, revision, func(c *savedCollection) error {
		at := &c.Poster
		if wide {
			at = &c.Backdrop
		}
		if v["image"] == "envoyee" {
			if at.File == "" {
				return errManualOld
			}
			return nil // the picture sent, already in use, stays
		}
		if p.Film != "" {
			if _, ok := r.member(p.Film); !ok || c.place(p.Film) < 0 {
				return errManualFilm
			}
		}
		*at = p
		return nil
	})
	return err
}

// receivePicture reads a picture sent (POST collections/{id}/affiche-fichier
// or fond-fichier), checks it and uses it. The file of the user is only
// read; a refusal leaves nothing behind.
func (r *running) receivePicture(req *http.Request, id string, wide bool) error {
	sent, err := readPicture(req, false)
	if err != nil {
		return err
	}
	revision := sent.revision
	// Before the work: a page out of date is refused at once, and again when
	// writing.
	r.manual.writing.Lock()
	_, err = r.manual.held(id, revision)
	r.manual.writing.Unlock()
	if err != nil {
		return err
	}
	kind := posterKind
	if wide {
		kind = backdropKind
	}
	name, err := r.keepPicture(picturesDir, id, sent.raw, kind)
	if err != nil {
		return err
	}
	_, err = r.writeManual(id, revision, func(c *savedCollection) error {
		if wide {
			c.Backdrop = savedPicture{File: name}
		} else {
			c.Poster = savedPicture{File: name}
		}
		return nil
	})
	if err != nil {
		if c, _ := r.manual.get(id); c == nil || (c.Poster.File != name && c.Backdrop.File != name) {
			r.dropPicture(picturesDir, name)
		}
	}
	return err
}

// pictureForm is a form with a picture sent, or, when it offers others too,
// the one checked.
type pictureForm struct {
	revision int
	choice   string
	raw      []byte
}

func readPicture(req *http.Request, offers bool) (pictureForm, error) {
	sent := pictureForm{revision: -1}
	chosen, refused := false, pictureForm{}
	// What is too much is read and dropped, within reason: a browser that
	// is still sending would show no answer.
	defer func() { _, _ = io.Copy(io.Discard, io.LimitReader(req.Body, 10*maxPicture)) }()
	form, err := req.MultipartReader()
	if err != nil || req.URL.RawQuery != "" {
		return refused, errForm
	}
	for {
		part, err := form.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return refused, errForm
		}
		switch {
		case part.FormName() == "revision" && sent.revision < 0:
			b, err := readPart(part, 20)
			n, ok := revisionField(string(b))
			if err != nil || !ok {
				return refused, errForm
			}
			sent.revision = n
		case part.FormName() == "image" && offers && !chosen:
			b, err := readPart(part, 200)
			if err != nil {
				return refused, errForm
			}
			chosen, sent.choice = true, string(b)
		case part.FormName() == "fichier" && sent.raw == nil:
			b, err := readPart(part, maxPicture)
			if err != nil {
				return refused, err
			}
			sent.raw = b
		default:
			return refused, errForm
		}
	}
	switch {
	case sent.revision < 0 || (sent.raw == nil && !offers):
		return refused, errForm
	case len(sent.raw) == 0 && !offers:
		return refused, errPictureNone
	}
	return sent, nil
}

func readPart(p *multipart.Part, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(p, limit+1))
	if err != nil {
		return nil, errForm
	}
	if int64(len(b)) > limit {
		return nil, errPictureBig
	}
	return b, nil
}

// ——— Depuis la fiche d’un film ———

type filmChoice struct {
	ID, Title, Count string
	Revision         int
}

// filmChoices lists the collections with a film, and the others.
func (r *running) filmChoices(film string) (in, out []filmChoice) {
	for _, c := range r.manual.list() {
		k := filmChoice{ID: c.ID, Title: c.Title, Count: plural(len(c.Films), "film", "films"), Revision: c.Revision}
		if c.place(film) >= 0 {
			in = append(in, k)
		} else {
			out = append(out, k)
		}
	}
	return in, out
}

// filmInManual adds a film to a collection or takes it out (POST
// fiche/{id}/collections). The button says which, with the revision of the
// collection it was shown for.
func (r *running) filmInManual(w http.ResponseWriter, req *http.Request) {
	film := req.PathValue("id")
	if _, _, ok := r.film(film); !ok {
		http.NotFound(w, req)
		return
	}
	values, ok := fields(w, req, "choix")
	what := strings.Split(values["choix"], ":")
	if !ok || len(what) != 3 || !manualID.MatchString(what[1]) || (what[0] != "ajouter" && what[0] != "retirer") {
		r.detailProblem(w, req, film, http.StatusBadRequest, errForm)
		return
	}
	revision, number := revisionField(what[2])
	if !number {
		r.detailProblem(w, req, film, http.StatusBadRequest, errForm)
		return
	}
	state, err := "collection-ajout", error(nil)
	if what[0] == "ajouter" {
		_, err = r.addFilms(what[1], revision, []string{film})
	} else {
		state = "collection-retrait"
		_, err = r.removeFilm(what[1], revision, film)
	}
	if errors.Is(err, errManualGone) {
		r.detailProblem(w, req, film, http.StatusConflict, err)
		return
	}
	if err != nil {
		code, said := r.manualCode(err)
		r.detailProblem(w, req, film, code, said)
		return
	}
	seeOther(w, "../"+film+"?etat="+state)
}

var (
	errNoPick     = errors.New("Cochez au moins un film à ajouter.")
	errManyPicked = errors.New("200 films au plus à la fois : ajoutez d’abord ceux qui sont cochés.")
)

// otherTemplate shows, under a field, the text saved meanwhile.
const otherTemplate = `
{{- define "autre"}}{{if .Clash}}<small class="mosaune-autre-texte"><strong>Enregistré entre-temps :</strong> <span class="mosaune-texte-libre">{{if .Other}}{{.Other}}{{else}}(vide){{end}}</span><br>Enregistrer le remplacera par votre texte.</small>{{end}}{{end}}`

var manualTemplate = extension.Page("collection-modifier", funcs, noticeTemplate+otherTemplate+`
{{- define "vignette"}}<span class="mosaune-jaquette" data-teinte="{{.Tint}}" aria-hidden="true">{{with .Image}}<img src="{{.}}" alt="" loading="lazy" decoding="async">{{end}}</span>{{end}}
{{- define "chercher"}}
<form method="get" action="{{.Page}}" class="mosaune-champs-ligne" role="search">
{{- if eq .Page "retrouver"}}<input type="hidden" name="film" value="{{.Old.ID}}">{{end}}
{{- template "champ-chercher" .}}
</form>
{{- end}}
{{- define "champ-chercher"}}
<p><label for="q">Chercher dans la bibliothèque</label>
<input type="search" id="q" name="q" value="{{.Query}}" maxlength="200" autocomplete="off"></p>
<p class="mosaune-champs-bouton"><button type="submit" class="mosaune-bouton">Chercher</button></p>
{{- end}}
{{- define "a-cocher"}}
<li><label class="mosaune-case"><input type="checkbox" name="film" value="{{.ID}}"{{if .In}} disabled{{else if .Checked}} checked{{end}}><span class="mosaune-ligne-affiche">{{template "vignette" .}}<span><strong>{{.Title}}</strong>{{with .Year}} <span class="mosaune-discret">{{.}}</span>{{end}}{{if .In}}<small class="mosaune-discret">Déjà dans la collection</small>{{end}}</span></span></label></li>
{{- end}}
{{- template "debut" .Shell}}
{{- if eq .Page "modifier"}}
<p class="mosaune-fil"><a href="../{{.ID}}" data-icone="retour">{{.Title}}</a></p>
<header class="mosaune-entete"><h1>Modifier la collection</h1></header>
{{- template "avis" .}}
<div class="mosaune-edition">
<div class="mosaune-edition-image">
<span class="mosaune-jaquette" data-teinte="{{.Tint}}" aria-hidden="true">{{if .Image}}<img src="{{.Image}}" alt="" width="342" height="513">{{else}}{{.Title}}{{end}}</span>
<div class="mosaune-actions"><a class="mosaune-bouton" href="affiche">Affiche</a><a class="mosaune-bouton" href="fond">Fond</a></div>
<p class="mosaune-discret"><small>Une image choisie est enregistrée aussitôt.</small></p>
</div>
<form id="textes" method="post" action="modifier" class="mosaune-formulaire" autocomplete="off" data-mosaune-brouillon="films/{{.ID}}"{{if .Saved}} data-mosaune-enregistre{{end}}>
<input type="hidden" name="revision" value="{{.Revision}}" data-mosaune-revision="ordre">
<p><label for="titre">Titre</label>
<input type="text" id="titre" name="titre" value="{{.Form.Title.Value}}" required maxlength="200" autocomplete="off">{{template "autre" .Form.Title}}</p>
<p><label for="tri">Titre pour le tri</label>
<input type="text" id="tri" name="tri" value="{{.Form.SortTitle.Value}}" maxlength="200" autocomplete="off" placeholder="Comme le titre" aria-describedby="tri-aide">
<small id="tri-aide" class="mosaune-discret">Vide : la collection est classée à son titre.</small>{{template "autre" .Form.SortTitle}}</p>
<p><label for="description">Description</label>
<textarea id="description" name="description" rows="4" maxlength="2000">
{{.Form.Overview.Value}}</textarea>{{template "autre" .Form.Overview}}</p>
<input type="hidden" name="titre-vu" value="{{.Form.Title.Seen}}">
<input type="hidden" name="tri-vu" value="{{.Form.SortTitle.Seen}}">
<input type="hidden" name="description-vu" value="{{.Form.Overview.Seen}}">
<input type="hidden" name="titre-repris" value="">
<input type="hidden" name="tri-repris" value="">
<input type="hidden" name="description-repris" value="">
<noscript><p class="mosaune-discret">Enregistrez vos textes avant d’ouvrir une autre page.</p></noscript>
<div class="mosaune-barre-saisie">
<p role="status"><span data-mosaune-si="propre" hidden>Textes enregistrés</span><span data-mosaune-si="modifie" hidden><strong>Textes pas encore enregistrés</strong></span><span data-mosaune-si="rendu" hidden>Modifications annulées</span><small data-mosaune-fragile hidden>Ce navigateur ne peut plus garder vos textes : enregistrez avant de recharger ou de fermer la page.</small></p>
<button type="submit" class="mosaune-bouton mosaune-bouton-principal">Enregistrer</button>
<span data-mosaune-si="modifie" hidden><button type="button" class="mosaune-bouton" data-mosaune-annuler>Annuler</button></span>
<span data-mosaune-si="rendu" hidden><button type="button" class="mosaune-bouton" data-mosaune-retablir>Rétablir</button></span>
</div>
</form>
</div>
<section class="mosaune-section" aria-labelledby="titre-films">
<div class="mosaune-section-tete">
<h2 id="titre-films">Films</h2>
<form method="post" action="ordre" class="mosaune-actions">
<input type="hidden" name="revision" value="{{.Revision}}" data-mosaune-revision="ordre">
<button type="submit" class="mosaune-bouton" name="ordre" value="choisi" aria-pressed="{{not .ByDate}}">Mon ordre</button>
<button type="submit" class="mosaune-bouton" name="ordre" value="date" aria-pressed="{{.ByDate}}">Par date de sortie</button>
</form>
<a class="mosaune-bouton" href="ajouter" data-icone="ajouter">Ajouter des films</a>
</div>
<p class="mosaune-discret">Les films ajoutés, retirés ou déplacés sont enregistrés aussitôt.</p>
{{- if and .ByDate .Rows}}
<p class="mosaune-discret">Votre ordre est gardé : « Mon ordre » le retrouve.</p>
{{- end}}
<form id="ordre" method="post" action="deplacer"><input type="hidden" name="revision" value="{{.Revision}}" data-mosaune-revision="ordre"></form>
<ol id="films-ordre" class="mosaune-ordre" data-mosaune-ordonner="ordre">
{{- range $i, $f := .Rows}}<li data-mosaune-cle="{{.ID}}" data-mosaune-nom="{{.Title}}"{{if .Lost}} data-perdu{{end}}>
{{- if not $.ByDate}}<button type="button" class="mosaune-poignee" data-mosaune-poignee hidden aria-label="Déplacer {{.Title}}" title="Faire glisser, ou flèches du clavier"></button>{{end}}
{{- template "vignette" .}}
<span class="mosaune-ordre-nom"><strong>{{.Title}}</strong>{{with .Year}} <span class="mosaune-discret">{{.}}</span>{{end}}
{{- if .Lost}}<small class="mosaune-discret">Introuvable : sa place est gardée. <a href="retrouver?film={{.ID}}">Retrouver ce film</a></small>{{end}}</span>
<span class="mosaune-ordre-commandes">
{{- if not $.ByDate}}<button type="submit" form="ordre" name="deplacer" value="{{.ID}}:{{.Before}}" data-mosaune-pas="-1" aria-label="Monter {{.Title}}"{{if .First}} disabled{{end}}>↑</button>
<button type="submit" form="ordre" name="deplacer" value="{{.ID}}:{{.After}}" data-mosaune-pas="1" aria-label="Descendre {{.Title}}"{{if .Last}} disabled{{end}}>↓</button>
{{end}}<button type="submit" form="ordre" formaction="retirer" name="retirer" value="{{.ID}}" data-mosaune-oter>Retirer<span class="mosaune-invisible"> {{.Title}}</span></button></span></li>
{{- end}}</ol>
<p class="mosaune-ordre-vide mosaune-panneau">Aucun film pour l’instant. <a href="ajouter">Ajouter des films</a></p>
</section>
<p><button type="button" class="mosaune-bouton" popovertarget="supprimer">Supprimer la collection</button></p>
<div id="supprimer" class="mosaune-fenetre" popover aria-labelledby="supprimer-titre">
<div class="mosaune-fenetre-tete">
<h2 id="supprimer-titre">Supprimer « {{.Title}} » ?</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="supprimer" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
<form method="post" action="supprimer">
<input type="hidden" name="revision" value="{{.Revision}}" data-mosaune-revision="ordre">
<p>« {{.Title}} », son ordre et ses images envoyées sont effacés définitivement. Vos films et leurs fichiers ne sont pas touchés.</p>
<p class="mosaune-fenetre-pied"><button type="button" class="mosaune-bouton" popovertarget="supprimer" popovertargetaction="hide">Annuler</button><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Supprimer</button></p>
</form>
</div>
{{- else}}
<p class="mosaune-fil"><a href="modifier" data-icone="retour">Modifier « {{.Title}} »</a></p>
{{- end}}
{{- if eq .Page "ajouter"}}
<header class="mosaune-entete"><h1>Ajouter des films</h1></header>
{{- template "avis" .}}
<form id="ajout" method="post" action="ajouter">
<input type="hidden" name="revision" value="{{.Revision}}">
<div class="mosaune-champs-ligne" role="search">
<p><label for="q">Chercher dans la bibliothèque</label>
<input type="search" id="q" name="q" value="{{.Query}}" maxlength="200" autocomplete="off"></p>
<p class="mosaune-champs-bouton"><button type="submit" class="mosaune-bouton" formmethod="get">Chercher</button></p>
</div>
{{- if .Kept}}
<h2>Déjà cochés</h2>
<ul id="films-coches" class="mosaune-liste mosaune-liste-choix">
{{- range .Kept}}{{template "a-cocher" .}}{{end}}
</ul>
{{- end}}
{{- if .Picks}}
<h2>{{if .Searched}}Résultats{{else}}Derniers ajouts à la bibliothèque{{end}}</h2>
<ul id="films-proposes" class="mosaune-liste mosaune-liste-choix">
{{- range .Picks}}{{template "a-cocher" .}}{{end}}
</ul>
{{- if .More}}
<p class="mosaune-discret">Seuls les 60 premiers sont proposés : précisez la recherche.</p>
{{- end}}
{{- else}}
<p class="mosaune-panneau">{{if .Searched}}Aucun film de la bibliothèque ne porte ce titre.{{else}}Tous les films de la bibliothèque sont déjà dans cette collection.{{end}}</p>
{{- end}}
<p class="mosaune-actions mosaune-pied-fixe"><button type="submit" class="mosaune-bouton mosaune-bouton-principal"{{if not (or .Picks .Kept)}} hidden{{end}}>Ajouter les films cochés</button><a class="mosaune-bouton" href="modifier" data-mosaune-valider="ajout-terminer">Terminé</a><button type="submit" id="ajout-terminer" name="puis" value="terminer" hidden>Ajouter et terminer</button><noscript><button type="submit" class="mosaune-bouton" name="puis" value="terminer">Ajouter et terminer</button></noscript></p>
</form>
{{- else if eq .Page "retrouver"}}
<header class="mosaune-entete"><h1>Retrouver « {{.Old.Title}} »{{with .Old.Year}} ({{.}}){{end}}</h1></header>
{{- template "avis" .}}
<p>Son fichier n’est plus à sa place : il a été déplacé, renommé ou retiré, ou son disque est absent. Choisissez le même film dans la bibliothèque : il reprendra sa place, dans toutes vos collections.</p>
{{- template "chercher" .}}
{{- if .Picks}}
<form method="post" action="retrouver">
<input type="hidden" name="revision" value="{{.Revision}}">
<input type="hidden" name="film" value="{{.Old.ID}}">
<ul id="films-proposes" class="mosaune-liste">
{{- range .Picks}}
<li><span class="mosaune-ligne-affiche">{{template "vignette" .}}<span><strong>{{.Title}}</strong>{{with .Year}} <span class="mosaune-discret">{{.}}</span>{{end}}{{if .In}}<small class="mosaune-discret">Déjà dans la collection</small>{{end}}</span></span><button type="submit" name="par" value="{{.ID}}">C’est ce film<span class="mosaune-invisible"> : {{.Title}}</span></button></li>
{{- end}}
</ul>
</form>
{{- if .More}}
<p class="mosaune-discret">Seuls les 60 premiers sont proposés : précisez la recherche.</p>
{{- end}}
{{- else}}
<p class="mosaune-panneau">{{if .Searched}}Aucun film de la bibliothèque ne porte ce titre.{{else}}Aucun film de la bibliothèque ne porte le même titre. Cherchez-le sous un autre.{{end}}</p>
{{- end}}
{{- else if ne .Page "modifier"}}
<header class="mosaune-entete"><h1>{{if .Wide}}Fond{{else}}Affiche{{end}} de la collection</h1></header>
{{- template "avis" .}}
<form id="choix-image" method="post" action="{{.Page}}" class="mosaune-bloc">
<input type="hidden" name="revision" value="{{.Revision}}">
<h2>Image d’un film</h2>
<div class="mosaune-images{{if .Wide}} mosaune-images-larges{{end}}">
<label class="mosaune-image-choix"><input type="radio" name="image" value="auto" required{{if .Auto}} checked{{end}}><span class="mosaune-image-defaut">{{if .Wide}}Automatique : un des premiers films{{else}}Automatique : le premier film{{end}}</span></label>
{{- with .Own}}
<label class="mosaune-image-choix"><input type="radio" name="image" value="envoyee" checked><img src="{{.}}" alt="Votre image"></label>
{{- end}}
{{- range .Picks}}
<label class="mosaune-image-choix"><input type="radio" name="image" value="film:{{.ID}}"{{if .Checked}} checked{{end}}><img src="{{.Image}}" alt="{{.Title}}" loading="lazy"></label>
{{- end}}
</div>
{{- if or .Previous .Nxt}}
<p class="mosaune-actions">{{with .Previous}}<a class="mosaune-bouton" href="{{.}}">Films précédents</a>{{end}}{{with .Nxt}}<a class="mosaune-bouton" href="{{.}}">Films suivants</a>{{end}}</p>
{{- end}}
{{- if .Own}}
<p class="mosaune-discret">En choisir une autre efface l’image que vous avez envoyée.</p>
{{- end}}
<p><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Utiliser cette image</button></p>
</form>
<form id="envoi-image" method="post" action="{{.Page}}-fichier" enctype="multipart/form-data" class="mosaune-panneau mosaune-formulaire">
<h2>Votre image</h2>
<input type="hidden" name="revision" value="{{.Revision}}">
<p><label for="fichier">Fichier JPEG ou PNG</label>
<input type="file" id="fichier" name="fichier" accept="image/jpeg,image/png" required aria-describedby="fichier-aide" data-mosaune-apercu="apercu" data-mosaune-octets="10485760">
<small id="fichier-aide" class="mosaune-discret">10 Mio au plus. Mosaune en garde une copie réduite ; votre fichier n’est pas modifié.</small></p>
<p><button type="submit" class="mosaune-bouton">Envoyer et utiliser</button></p>
<div id="apercu" class="mosaune-apercu{{if .Wide}} mosaune-apercu-large{{end}}" hidden><canvas hidden role="img" aria-label="Aperçu de l’image choisie"></canvas><p class="mosaune-discret" role="status" data-mosaune-apercu-texte></p></div>
</form>
{{- end}}
{{- template "fin" .Shell}}`)
