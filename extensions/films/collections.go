package films

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"mosaune/internal/extension"
)

// Collections: the sagas of the films of the library, as the details source
// knows them (extension.Collector). The pages never wait for it: before it
// answered, a collection has a title and the films of the library only.

// collection is what the pages show, whatever made it. Kind tells it apart
// from those the user makes (manual.go).
type collection struct {
	Ref, Kind        string
	Title, SortTitle string
	Overview         string
	Image, Backdrop  string
	Members          []member
	Total            int // films released, 0 when not known

	// Of an automatic one: the source, whether it answered, and its texts
	// under those of the user.
	Source string
	Known  bool
	Theirs struct{ Title, Overview string }
}

const kindAuto = "auto"

// member is a film of a collection.
type member struct {
	where    place
	film     entry            // inLibrary only
	item     extension.Result // the others
	date     string           // for the order: a day, a year or ""
	upcoming bool             // not in the library, and released later
}

func (c collection) owned() int {
	n := 0
	for _, m := range c.Members {
		if m.where == inLibrary {
			n++
		}
	}
	return n
}

func plural(n int, one, many string) string {
	if n < 2 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Count is « 4 films sur 6 », or « 4 films » without a total.
func (c collection) Count() string {
	s := plural(c.owned(), "film", "films")
	if c.Total > 0 {
		s += fmt.Sprintf(" sur %d", c.Total)
	}
	return s
}

// groupCollections gives the films of each collection, by ID.
func groupCollections(all []entry) map[string][]entry {
	out := map[string][]entry{}
	for _, e := range all {
		if id := e.Facts.CollectionID; id != "" {
			out[id] = append(out[id], e)
		}
	}
	return out
}

// makeAuto builds a collection from what the source says (known) and the
// films of the library it gives to it (mine). f finds the films of the
// library; the user's titles, years and posters are kept.
func makeAuto(f *finder, ref string, c extension.Collection, known bool, mine []entry, today string) collection {
	out := collection{Ref: ref, Kind: kindAuto, Title: c.Title, Overview: c.Overview, Image: c.Image, Backdrop: c.Backdrop, Source: c.Source, Known: known}
	if !known && len(mine) > 0 {
		out.Title = mine[0].Facts.Collection
		if mine[0].sagaName != "" {
			out.Title = mine[0].sagaName // the user has another title for it
		}
	}
	out.customize(collectionDisplay{})
	here := map[string]bool{} // films by ID, and by ID of the source: two files count once
	add := func(e entry) {
		if here[e.ID] || (e.Facts.ID != "" && here[e.Facts.ID]) {
			return
		}
		here[e.ID], here[e.Facts.ID] = true, e.Facts.ID != ""
		out.Members = append(out.Members, member{where: inLibrary, film: e, date: e.released()})
	}
	for _, it := range c.Items {
		e, where := f.local(listed{it.Result, false})
		if where == inLibrary {
			add(e)
			continue
		}
		if it.ID != "" && here[it.ID] {
			continue
		}
		here[it.ID] = it.ID != ""
		if where == outside && it.Unsure {
			where = unsure
		}
		m := member{where: where, item: it.Result, date: it.Released}
		if m.date == "" && it.Year > 0 {
			m.date = strconv.Itoa(it.Year)
		}
		// A year alone says "later" only from the next one.
		m.upcoming = m.date != "" && m.date > today[:len(m.date)]
		out.Members = append(out.Members, m)
	}
	// Those the source does not list, though their details name it.
	for _, e := range mine {
		add(e)
	}
	sortByDate(out.Members)
	if known && c.Complete {
		for _, m := range out.Members {
			if m.where == inLibrary || (m.date != "" && !m.upcoming) {
				out.Total++
			}
		}
	}
	return out
}

func (r *running) today() string { return r.env.Zone.Now().Format(time.DateOnly) }

// autoCollections builds those of the library, by title. all is given by
// entries: the hidden ones are not in it.
func (r *running) autoCollections(ctx context.Context, all []entry) []collection {
	groups := groupCollections(all)
	if len(groups) == 0 || r.env.Services == nil {
		return nil
	}
	ids := make([]string, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	known := r.env.Services.Collections(ctx, extension.KindFilm, ids)
	f, today := &finder{h: &home{all: all}}, r.today()
	shared, _ := r.display.all()
	out := make([]collection, len(ids))
	keys := make(map[string]string, len(ids))
	for i, id := range ids {
		c, ok := known[id]
		out[i] = makeAuto(f, id, c, ok, groups[id], today)
		out[i].customize(shared[id])
		keys[id] = SortKey(out[i].SortTitle)
	}
	sort.SliceStable(out, func(i, j int) bool { return keys[out[i].Ref] < keys[out[j].Ref] })
	return out
}

// picture is the image the source gives to the collection, or that of its first film here.
func (r *running) picture(ctx context.Context, c collection) string {
	if c.Image != "" || r.env.Services == nil {
		return c.Image
	}
	for _, m := range c.Members {
		if m.where == inLibrary {
			if img := r.env.Services.Image(ctx, extID+"/"+m.film.ID); img != "" {
				return img
			}
		}
	}
	return ""
}

// ——— Onglet Collections ———

// origins are the choices of the filter of the tab.
const (
	originAuto   = "automatiques"
	originManual = "manuelles"
)

type collectionGroup struct {
	ID, Title string
	Cards     []card
}

// titled is a card with its place among the others.
type titled struct {
	key  string
	card card
}

func (r *running) collections(w http.ResponseWriter, req *http.Request) {
	ctx, q := req.Context(), req.URL.Query()
	origin := q.Get("origine")
	if origin != originAuto && origin != originManual {
		origin = ""
	}
	all := r.entries(ctx)
	mine, broken := r.manual.count()
	groups := []collectionGroup{{ID: "sagas", Title: "Vos sagas"}, {ID: "seuls", Title: "Un seul film"}}
	// Both come by title: they are merged as they are.
	var first []titled
	shared, _ := r.display.all()
	if origin != originManual {
		for _, c := range r.autoCollections(ctx, all) {
			img := r.posterOf(ctx, c, shared[c.Ref])
			k := card{Title: c.Title, Href: "collections/auto/" + c.Ref, Image: img.Image, Fallback: img.Fallback, Date: c.Count(), Tint: teinte(c.Ref)}
			if c.owned() < 2 {
				groups[1].Cards = append(groups[1].Cards, k)
				continue
			}
			first = append(first, titled{SortKey(c.SortTitle), k})
		}
	}
	if origin != originAuto && mine > 0 {
		groups[0].Title = "Vos collections"
		films := byID(all)
		for _, c := range r.manual.list() {
			here := 0
			for _, m := range c.Films {
				if films[m.ID] != nil {
					here++
				}
			}
			k := card{Title: c.Title, Href: "collections/" + c.ID, Image: r.manualPoster(ctx, c.ID, c.savedCollection, films), Date: plural(here, "film", "films"), Tint: teinte(c.ID)}
			first = append(first, titled{c.sortKey(), k})
		}
		sort.SliceStable(first, func(i, j int) bool { return first[i].key < first[j].key })
	}
	for _, c := range first {
		groups[0].Cards = append(groups[0].Cards, c.card)
	}
	shown := groups[:0]
	for _, g := range groups {
		if g.Cards != nil {
			shown = append(shown, g)
		}
	}
	choices, ok := r.auto.choices()
	data := struct {
		Shell            extension.Shell
		Tabs             []extension.Tab
		Problem, Message string
		Refusal          string // of a creation
		Groups           []collectionGroup
		Off              bool
		Origin, NewID    string
		Filters          []extension.Tab // of the origin, once there is a collection of the user
	}{Origin: origin, NewID: newID(), Shell: extension.NewShell(req, r.env.Services, "Collections · Films"), Tabs: tabs("Collections", true, withCategories(all)), Groups: shown, Off: !*choices.Enabled}
	if mine+broken > 0 || origin != "" {
		data.Filters = []extension.Tab{{Title: "Toutes", Href: "collections", Current: origin == ""},
			{Title: "Automatiques", Href: "collections?origine=" + originAuto, Current: origin == originAuto},
			{Title: "Manuelles", Href: "collections?origine=" + originManual, Current: origin == originManual}}
	}
	if !ok && origin != originManual {
		data.Problem = errAutoBroken.Error()
	}
	if broken > 0 {
		data.Problem = strings.TrimSpace(data.Problem + " " + plural(broken, "de vos collections est illisible : son fichier est gardé tel quel dans le volume.", "de vos collections sont illisibles : leurs fichiers sont gardés tels quels dans le volume."))
	}
	switch q.Get("etat") {
	case "masquee":
		data.Message = "Collection masquée. Vous pouvez l’afficher de nouveau dans Paramètres › Films."
	case "supprimee":
		data.Message = "Collection supprimée. Vos films n’ont pas été touchés."
	}
	if err := createProblems[q.Get("probleme")]; err != nil {
		data.Refusal = err.Error()
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = collectionsTemplate.Execute(w, data)
}

// ——— Page d’une collection ———

// states of the page of a collection that is not shown.
const (
	stateOff     = "desactivees"
	stateHidden  = "masquee"
	stateBroken  = "illisible"
	stateUnknown = "inconnue"
)

// collectionView is the page of a collection, whatever made it.
type collectionView struct {
	Shell            extension.Shell
	Message, Problem string
	Up               string // from the page to the section
	Ref, State       string
	Revision, Tint   int
	Manual           bool
	C                collection
	Image, Fallback  string // the poster (shownPicture)
	Behind           string // Fallback of the backdrop
	Edit             *autoEdit
	Queue            string // address of its queue, "" without one
	Facts            []string
	Heading          string
	Cards            []card
	Absents          *absentsView // nil without an absent film
}

// absentsView is the command for the absent films of a collection.
type absentsView struct {
	Count, Revision int
	Hidden          bool
	Broken          string
}

func (r *running) autoCollection(w http.ResponseWriter, req *http.Request) {
	message := ""
	switch req.URL.Query().Get("etat") {
	case "affichee":
		message = "Collection affichée de nouveau."
	case "textes", "affiche", "fond":
		message = "Modifications enregistrées."
	}
	r.renderAuto(w, req, http.StatusOK, message, "")
}

func (r *running) renderAuto(w http.ResponseWriter, req *http.Request, code int, message, problem string) {
	ref := req.PathValue("ref")
	if !collectionRef.MatchString(ref) {
		http.NotFound(w, req)
		return
	}
	data := collectionView{Message: message, Problem: problem, Up: "../../", Ref: ref, Tint: teinte(ref), Heading: "Dans l’ordre de sortie"}
	// Also shown at the address of its forms, after a refusal.
	if req.Method == http.MethodPost {
		data.Up = "../../../"
	}
	var scripts []string
	choices, ok := r.auto.choices()
	data.Revision = choices.revisionOf(ref)
	hidden, isHidden := choices.Hidden[ref]
	shared, readable := r.display.all()
	custom := shared[ref]
	switch {
	case !ok:
		data.State = stateBroken
	case isHidden:
		data.State, data.C.Title = stateHidden, hidden.Name
		data.C.customize(custom)
	case !*choices.Enabled:
		data.State = stateOff
	default:
		c, found := r.findAuto(req.Context(), ref)
		if !found {
			data.State = stateUnknown
			if code == http.StatusOK {
				code = http.StatusNotFound
			}
			break
		}
		poster, backdrop := r.posterOf(req.Context(), c, custom), r.backdropOf(req.Context(), c, custom)
		data.C, data.Image, data.Fallback = c, poster.Image, poster.Fallback
		data.C.Backdrop, data.Behind = backdrop.Image, backdrop.Fallback
		data.Edit = r.autoEditView(req, c, custom, poster, backdrop, problem)
		if !readable {
			data.Edit.Problem = errDisplayBroken.Error()
		}
		data.Facts = c.facts()
		if here, absents := c.withoutAbsents(); absents > 0 {
			data.Absents = &absentsView{Count: absents, Revision: custom.Absent.revision(), Hidden: custom.Absent.hidden()}
			if !readable {
				data.Absents.Broken = errDisplayBroken.Error()
			}
			if data.Absents.Hidden {
				c.Members = here
			}
		}
		data.Cards = r.memberCards(req.Context(), c, data.Up)
		var player string
		if data.Queue, player = r.queueAddress(c, data.Up); player != "" {
			scripts = append(scripts, player)
		}
	}
	title := data.C.Title
	if title == "" {
		title = "Collection"
	}
	data.Shell = extension.NewShell(req, r.env.Services, title+" · Films", scripts...)
	if data.State == "" {
		// Hiding the absent films changes the page in place.
		data.Shell.View = "films/collections/auto/" + ref
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = collectionTemplate.Execute(w, data)
}

// findAuto builds one collection, false when neither the source nor the
// films of the library know it.
func (r *running) findAuto(ctx context.Context, ref string) (collection, bool) {
	if r.env.Services == nil {
		return collection{}, false
	}
	c, known := r.env.Services.Collection(ctx, extension.KindFilm, ref)
	return r.buildAuto(r.entries(ctx), ref, c, known)
}

// buildAuto is findAuto once the source has answered.
func (r *running) buildAuto(all []entry, ref string, c extension.Collection, known bool) (collection, bool) {
	mine := groupCollections(all)[ref]
	if !known && len(mine) == 0 {
		return collection{}, false
	}
	out := makeAuto(&finder{h: &home{all: all}}, ref, c, known, mine, r.today())
	shared, _ := r.display.all()
	out.customize(shared[ref])
	return out, true
}

// facts are the short line under the title.
func (c collection) facts() []string {
	out := []string{c.Count()}
	first, last := 0, 0
	upcoming, unsures, gone := 0, 0, 0
	for _, m := range c.Members {
		if m.where == unsure {
			unsures++
		}
		if m.where == lost {
			gone++
		}
		if m.upcoming {
			upcoming++
			continue
		}
		if y := yearOf(m.date); y > 0 {
			// Those of a collection of the user come in any order.
			if first == 0 || y < first {
				first = y
			}
			last = max(last, y)
		}
	}
	switch {
	case first == 0:
	case first == last:
		out = append(out, strconv.Itoa(first))
	default:
		out = append(out, fmt.Sprintf("%d – %d", first, last))
	}
	if upcoming > 0 {
		out = append(out, plural(upcoming, "film à venir", "films à venir"))
	}
	if unsures > 0 {
		out = append(out, plural(unsures, "film à vérifier", "films à vérifier"))
	}
	if gone > 0 {
		out = append(out, plural(gone, "film introuvable", "films introuvables"))
	}
	return out
}

// fullDay writes a date with its year, « 4 mars 2027 », or the year alone.
func fullDay(date string) string {
	if d := dayName(date); d != "" {
		return d + " " + date[:4]
	}
	return date
}

func (r *running) memberCards(ctx context.Context, c collection, up string) []card {
	out := make([]card, 0, len(c.Members))
	for _, m := range c.Members {
		if m.where == inLibrary {
			k := r.cards(ctx, []entry{m.film})[0]
			k.Href = up + k.Href
			if c.Kind == kindAuto { // the others are all from the library
				k.State, k.Present = "Bibliothèque", true
			}
			out = append(out, k)
			continue
		}
		k := card{Title: m.item.Title, Href: m.item.Href, Image: m.item.Image, Year: m.item.Year, Tint: teinte(m.item.Href), Dim: true}
		switch {
		case m.where == lost:
			k.Href, k.Tint, k.State = up+"collections/"+c.Ref+"/retrouver?film="+m.item.ID, teinte(m.item.ID), "Introuvable"
			k.Hint = "Le fichier de ce film n’est plus à sa place. Sa place dans la collection est gardée."
		case m.where == unsure:
			k.State, k.Dim = "À vérifier", false
			k.Hint = "Un film de la bibliothèque porte ce titre, mais n’est pas encore associé à cette fiche."
		case m.upcoming:
			k.Date, k.State = fullDay(m.date), "À venir"
		case m.absent():
			k.State = "Absent"
		default:
			k.Date = "Date inconnue"
		}
		out = append(out, k)
	}
	return out
}

// revisionField reads a revision sent by a form.
func revisionField(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0
}

// autoCode is the status of a refusal; an error that is not one of ours is
// logged and said without its details.
func (r *running) autoCode(err error) (int, string) {
	switch {
	case errors.Is(err, errAutoOld), errors.Is(err, errAutoBroken), errors.Is(err, errDisplayBroken), errors.Is(err, errManualFilm), errors.Is(err, errPictureGone):
		return http.StatusConflict, err.Error()
	case errors.Is(err, errPictureBig):
		return http.StatusRequestEntityTooLarge, err.Error()
	case errors.Is(err, errForm), errors.Is(err, errManualTitle), errors.Is(err, errManualSort), errors.Is(err, errAutoOverview),
		errors.Is(err, errPictureChoice), errors.Is(err, errPictureType), errors.Is(err, errPictureSize):
		return http.StatusBadRequest, err.Error()
	}
	r.env.Log.Printf("collections automatiques : %v", err)
	return http.StatusInternalServerError, "Le choix n’a pas pu être enregistré dans le volume."
}

// hideAuto hides a collection (POST collections/auto/{ref}/masquer). Its
// name is that of the server, never one sent by the form.
func (r *running) hideAuto(w http.ResponseWriter, req *http.Request) {
	ref := req.PathValue("ref")
	if !collectionRef.MatchString(ref) {
		http.NotFound(w, req)
		return
	}
	values, ok := fields(w, req, "revision")
	revision, number := revisionField(values["revision"])
	if !ok || !number {
		r.renderAuto(w, req, http.StatusBadRequest, "", errForm.Error())
		return
	}
	var err error
	if choices, readable := r.auto.choices(); !readable {
		err = errAutoBroken
	} else if !choices.wants(ref) {
		err = errAutoOld
	} else if c, found := r.findAuto(req.Context(), ref); !found {
		r.renderAuto(w, req, http.StatusNotFound, "", "")
		return
	} else {
		err = r.hideCollection(ref, c.Theirs.Title, revision, choices.Revision)
	}
	if err != nil {
		code, text := r.autoCode(err)
		r.renderAuto(w, req, code, "", text)
		return
	}
	seeOther(w, "../../../collections?etat=masquee")
}

// showAuto shows it again, from its own page.
func (r *running) showAuto(w http.ResponseWriter, req *http.Request) {
	ref := req.PathValue("ref")
	if !collectionRef.MatchString(ref) {
		http.NotFound(w, req)
		return
	}
	values, ok := fields(w, req, "revision")
	revision, number := revisionField(values["revision"])
	err := errForm
	if ok && number {
		err = r.showCollection(ref, revision)
	}
	if err != nil {
		code, text := r.autoCode(err)
		r.renderAuto(w, req, code, "", text)
		return
	}
	seeOther(w, "../"+ref+"?etat=affichee")
}

func seeOther(w http.ResponseWriter, to string) {
	w.Header().Set("Location", to)
	w.WriteHeader(http.StatusSeeOther)
}

// ——— Paramètres › Films ———

type hiddenRow struct {
	Ref, Name, Count string
	Image, Fallback  string
	Revision, Tint   int
}

var settingsMessages = map[string]string{
	"activees":    "Collections automatiques activées.",
	"desactivees": "Collections automatiques désactivées. Vos choix sont gardés.",
	"affichee":    "Collection affichée de nouveau.",
}

func (r *running) settings(w http.ResponseWriter, req *http.Request) {
	r.renderSettings(w, req, http.StatusOK, settingsMessages[req.URL.Query().Get("etat")], "")
}

func (r *running) renderSettings(w http.ResponseWriter, req *http.Request, code int, message, problem string) {
	choices, readable := r.auto.choices()
	data := struct {
		Shell            extension.Shell
		Message, Problem string
		Broken           string
		Display          string // why the choices of display cannot be read
		On               bool
		Revision         int
		Hidden           []hiddenRow
		Base             string // address of the settings, from the page
	}{Message: message, Problem: problem, On: *choices.Enabled, Revision: choices.Revision, Base: "reglages"}
	if req.Method == http.MethodPost {
		data.Base = "../reglages"
	}
	if !readable {
		data.Broken, data.Problem = errAutoBroken.Error(), ""
	} else {
		data.Hidden = r.hiddenRows(req.Context(), choices)
	}
	if _, ok := r.display.all(); !ok {
		data.Display = errDisplayBroken.Error()
	}
	data.Shell = extension.NewShell(req, r.env.Services, "Films · Paramètres")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = settingsTemplate.Execute(w, data)
}

// hiddenRows lists the hidden collections by name, with their films here.
func (r *running) hiddenRows(ctx context.Context, s savedAuto) []hiddenRow {
	if len(s.Hidden) == 0 {
		return nil
	}
	ids := make([]string, 0, len(s.Hidden))
	films := make(map[string]map[string]bool, len(s.Hidden))
	first := map[string]string{}
	shared, _ := r.display.all()
	name := func(id string) string {
		if own := shared[id].Texts.own().Title; own != "" {
			return own
		}
		return s.Hidden[id].Name
	}
	for id := range s.Hidden {
		ids = append(ids, id)
		films[id] = map[string]bool{}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := SortKey(name(ids[i])), SortKey(name(ids[j]))
		if a != b {
			return a < b
		}
		return ids[i] < ids[j]
	})
	var known map[string]extension.Collection
	if r.env.Services != nil {
		known = r.env.Services.Collections(ctx, extension.KindFilm, ids)
		for _, e := range r.entries(ctx) {
			set := films[e.saga]
			if set == nil {
				continue
			}
			if first[e.saga] == "" {
				first[e.saga] = e.ID
			}
			film := e.Facts.ID // two files of a film count once
			if film == "" {
				film = e.ID
			}
			set[film] = true
		}
	}
	out := make([]hiddenRow, len(ids))
	for i, id := range ids {
		h := s.Hidden[id]
		row := hiddenRow{Ref: id, Name: name(id), Image: known[id].Image, Revision: h.Revision, Tint: teinte(id), Count: "Aucun film dans la bibliothèque"}
		if n := len(films[id]); n > 0 {
			row.Count = plural(n, "film", "films") + " dans la bibliothèque"
			if row.Image == "" {
				row.Image = r.env.Services.Image(ctx, extID+"/"+first[id])
			}
		}
		if img, _ := r.chosenPicture(ctx, id, shared[id], false); img != "" && img != row.Image {
			row.Image, row.Fallback = img, row.Image
		}
		if row.Name == "" {
			row.Name = id
		}
		out[i] = row
	}
	return out
}

// switchAuto turns the automatic collections on or off (POST
// reglages/collections). The state wanted is written in the form: a form
// sent twice cannot turn it back.
func (r *running) switchAuto(w http.ResponseWriter, req *http.Request) {
	values, ok := fields(w, req, "revision", "etat")
	revision, number := revisionField(values["revision"])
	on := values["etat"] == "activees"
	err := errForm
	if ok && number && (on || values["etat"] == "desactivees") {
		err = r.setAuto(revision, on)
	}
	r.afterSettings(w, req, err, values["etat"])
}

// showHidden shows a collection again, from the list (POST
// reglages/afficher).
func (r *running) showHidden(w http.ResponseWriter, req *http.Request) {
	values, ok := fields(w, req, "revision", "collection")
	revision, number := revisionField(values["revision"])
	err := errForm
	if ok && number && collectionRef.MatchString(values["collection"]) {
		err = r.showCollection(values["collection"], revision)
	}
	r.afterSettings(w, req, err, "affichee")
}

func (r *running) afterSettings(w http.ResponseWriter, req *http.Request, err error, state string) {
	if err != nil {
		code, text := r.autoCode(err)
		r.renderSettings(w, req, code, "", text)
		return
	}
	seeOther(w, "../reglages?etat="+state)
}

const noticeTemplate = `{{define "avis"}}
{{- with .Message}}
<p id="message" class="mosaune-alerte mosaune-bloc" role="status" data-mosaune-notification="info" data-mosaune-retirer="etat">{{.}}</p>
{{- end}}
{{- with .Problem}}
<p id="probleme" class="mosaune-alerte mosaune-bloc" role="alert" data-mosaune-notification="erreur" data-mosaune-retirer="probleme"><strong>Problème :</strong> {{.}}</p>
{{- end}}
{{- end}}`

var collectionsTemplate = extension.Page("collections", funcs, cardTemplate+`
{{- template "debut" .Shell}}
{{- template "tete" .}}
{{- with .Message}}
<p id="message" class="mosaune-alerte mosaune-bloc" role="status" data-mosaune-notification="info" data-mosaune-retirer="etat">{{.}}</p>
{{- end}}
{{- with .Refusal}}
<p id="probleme" class="mosaune-alerte mosaune-bloc" role="alert" data-mosaune-notification="erreur" data-mosaune-retirer="probleme"><strong>Problème :</strong> {{.}}</p>
{{- end}}
<div class="mosaune-section-tete">
{{- if .Filters}}
<nav id="origines" class="mosaune-actions" aria-label="Collections montrées">
{{- range .Filters}}<a class="mosaune-bouton" href="{{.Href}}"{{if .Current}} aria-current="true"{{end}}>{{.Title}}</a>{{end -}}
</nav>
{{- end}}
<button type="button" id="nouvelle" class="mosaune-bouton{{if not .Groups}} mosaune-bouton-principal{{end}}" data-icone="ajouter" popovertarget="nouvelle-collection">Nouvelle collection</button>
</div>
<div id="nouvelle-collection" class="mosaune-fenetre" popover aria-labelledby="nouvelle-collection-titre">
<div class="mosaune-fenetre-tete">
<h2 id="nouvelle-collection-titre">Nouvelle collection</h2>
<button type="button" class="mosaune-fermer" data-icone="fermer" popovertarget="nouvelle-collection" popovertargetaction="hide" aria-label="Fermer"></button>
</div>
<form method="post" action="collections/creer" class="mosaune-formulaire">
<input type="hidden" name="id" value="{{.NewID}}">
<input type="hidden" name="film" value="">
<p><label for="nouvelle-titre">Titre</label>
<input type="text" id="nouvelle-titre" name="titre" required maxlength="200" autocomplete="off" autofocus></p>
<p class="mosaune-fenetre-pied"><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Créer</button></p>
</form>
</div>
{{- range .Groups}}
<section class="mosaune-section" aria-labelledby="titre-{{.ID}}">
<h2 id="titre-{{.ID}}">{{.Title}} <small class="mosaune-discret">{{len .Cards}}</small></h2>
<ul id="collections-{{.ID}}" class="mosaune-grille">
{{- range .Cards}}
<li>{{template "carte" .}}</li>
{{- end}}
</ul>
</section>
{{- else}}
{{- if .Problem}}
{{- else if eq .Origin "manuelles"}}
<p class="mosaune-panneau">Vous n’avez pas encore créé de collection.</p>
{{- else if .Off}}
<p class="mosaune-panneau">Les collections automatiques sont désactivées ; vous pouvez créer les vôtres. <a href="reglages">Ouvrir Paramètres › Films</a></p>
{{- else}}
<p class="mosaune-panneau">Aucune collection à afficher. Celles que vous avez masquées sont dans <a href="reglages">Paramètres › Films</a>.</p>
{{- end}}
{{- end}}
{{- template "fin" .Shell}}`)

var collectionTemplate = extension.Page("collection", funcs, cardTemplate+noticeTemplate+otherTemplate+autoEditTemplate+`
{{- template "debut" .Shell}}
{{- if .State}}
<p class="mosaune-fil"><a href="{{.Up}}collections" data-icone="retour">Collections</a></p>
<header class="mosaune-entete"><h1 id="title">{{with .C.Title}}{{.}}{{else}}Collection{{end}}</h1></header>
{{- template "avis" .}}
<div class="mosaune-panneau" id="collection-etat" data-etat="{{.State}}">
{{- if eq .State "masquee"}}
<p>Cette collection est masquée. Elle le reste, même si vous ajoutez d’autres films de la saga.</p>
<form method="post" action="{{.Up}}collections/auto/{{.Ref}}/afficher">
<input type="hidden" name="revision" value="{{.Revision}}">
<p><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Afficher de nouveau</button></p>
</form>
{{- else if eq .State "desactivees"}}
<p>Les collections automatiques sont désactivées. <a href="{{.Up}}reglages">Ouvrir Paramètres › Films</a></p>
{{- else if eq .State "illisible"}}
<p>Les collections automatiques sont suspendues : vos choix n’ont pas pu être lus. <a href="{{.Up}}reglages">Ouvrir Paramètres › Films</a></p>
{{- else if eq .State "supprimee"}}
<p>Cette collection n’existe pas, ou a été supprimée.</p>
{{- else if eq .State "fichier"}}
<p>Le fichier de cette collection est illisible. Il est gardé tel quel dans le volume.</p>
{{- else}}
<p>Cette collection n’est pas connue, ou aucun de ses films n’est dans la bibliothèque.</p>
{{- end}}
</div>
{{- else}}
<article class="mosaune-fiche">
<div class="mosaune-fiche-fond" aria-hidden="true">{{with .C.Backdrop}}<img src="{{.}}" alt=""{{with $.Behind}} data-mosaune-repli="{{.}}"{{end}}>{{end}}</div>
<p class="mosaune-fil"><a href="{{.Up}}collections" data-icone="retour" data-mosaune-retour>Collections</a></p>
{{- with .Message}}
<p id="message" class="mosaune-alerte mosaune-fiche-avis" role="status" data-mosaune-notification="info" data-mosaune-retirer="etat">{{.}}</p>
{{- end}}
{{- with .Problem}}
<p id="probleme" class="mosaune-alerte mosaune-fiche-avis" role="alert" data-mosaune-notification="erreur" data-mosaune-retirer="probleme"><strong>Problème :</strong> {{.}}</p>
{{- end}}
<div class="mosaune-fiche-affiche">
<span class="mosaune-jaquette" data-teinte="{{.Tint}}" aria-hidden="true">{{if .Image}}<img src="{{.Image}}" alt="" width="342" height="513"{{with .Fallback}} data-mosaune-repli="{{.}}"{{end}}>{{else}}{{.C.Title}}{{end}}</span>
</div>
<div class="mosaune-fiche-corps">
<h1 id="title">{{.C.Title}}</h1>
<ul class="mosaune-fiche-meta" id="collection-comptes">{{range .Facts}}<li>{{.}}</li>{{end}}</ul>
{{- with .C.Overview}}
<p id="collection-description" class="mosaune-resume mosaune-texte-libre">{{.}}</p>
{{- end}}
<div class="mosaune-actions">
{{- with .Queue}}
<button type="button" id="tout-lire" class="mosaune-bouton mosaune-bouton-principal" data-icone="lecture" data-mosaune-file="{{.}}">Tout lire</button>
{{- end}}
{{- if .Manual}}
<a class="mosaune-bouton" id="modifier-collection" href="{{.Ref}}/modifier" data-icone="modifier">Modifier</a>
{{- else}}
<button type="button" class="mosaune-rond-action" data-icone="modifier" popovertarget="modifier" aria-label="Modifier la collection" title="Modifier"></button>
{{- end}}
</div>
</div>
</article>
<section class="mosaune-section mosaune-fiche-suite" aria-labelledby="titre-films">
{{- if .Absents}}
<div class="mosaune-section-tete">
<h2 id="titre-films">{{.Heading}}</h2>
{{- with .Absents}}
{{- if .Broken}}
<small id="absents-illisible" class="mosaune-discret">{{.Broken}}</small>
{{- else}}
<form id="absents" method="post" action="{{$.Up}}collections/auto/{{$.Ref}}/absents">
<input type="hidden" name="revision" value="{{.Revision}}">
<input type="hidden" name="etat" value="{{if .Hidden}}visibles{{else}}masques{{end}}">
<button type="submit" class="mosaune-bouton">{{if .Hidden}}Afficher{{else}}Masquer{{end}} les absents ({{.Count}})</button>
</form>
{{- end}}
{{- end}}
</div>
{{- if not .Cards}}
<p id="tous-masques" class="mosaune-panneau">Aucun film de cette collection n’est dans la bibliothèque. Les films absents sont masqués.</p>
{{- end}}
{{- else if .Cards}}
<h2 id="titre-films">{{.Heading}}</h2>
{{- else}}
<h2 id="titre-films">Films</h2>
<p class="mosaune-panneau">Aucun film pour l’instant. <a href="{{.Ref}}/ajouter">Ajouter des films</a></p>
{{- end}}
<ul id="collection-films" class="mosaune-grille">
{{- range .Cards}}
<li class="mosaune-suggestion"{{if .Present}} data-present{{else if .Dim}} data-absent{{end}}>{{template "carte" .}}</li>
{{- end}}
</ul>
</section>
{{- if not .Manual}}
{{- template "modifier-auto" .}}
{{- end}}
{{- end}}
{{- template "fin" .Shell}}`)

var settingsTemplate = extension.Page("reglages", funcs, noticeTemplate+`
{{- template "debut" .Shell}}
<header class="mosaune-entete"><h1>Films</h1></header>
{{- template "avis" .}}
{{- with .Broken}}
<p id="illisible" class="mosaune-alerte mosaune-bloc" role="alert"><strong>Problème :</strong> {{.}}</p>
{{- end}}
{{- with .Display}}
<p id="affichage-illisible" class="mosaune-alerte mosaune-bloc" role="alert"><strong>Problème :</strong> {{.}}</p>
{{- end}}
<section class="mosaune-panneau mosaune-bloc" aria-labelledby="auto-titre">
<div class="mosaune-reglage">
<div>
<h2 id="auto-titre">Collections automatiques</h2>
<p id="auto-aide" class="mosaune-discret">Réunit les films d’une même saga d’après leurs fiches. Désactivé, plus aucune demande n’est faite pour les collections ; vos choix sont gardés.</p>
</div>
{{- if .Broken}}
<p class="mosaune-discret">Suspendues</p>
{{- else}}
<form method="post" action="{{.Base}}/collections">
<input type="hidden" name="revision" value="{{.Revision}}">
<input type="hidden" name="etat" value="{{if .On}}desactivees{{else}}activees{{end}}">
<button type="submit" id="auto" class="mosaune-interrupteur" role="switch" aria-checked="{{.On}}" aria-labelledby="auto-titre" aria-describedby="auto-aide"></button>
</form>
{{- end}}
</div>
</section>
{{- if not .Broken}}
<section class="mosaune-panneau mosaune-bloc" aria-labelledby="masquees-titre">
<h2 id="masquees-titre">Collections masquées</h2>
{{- if .Hidden}}
<p class="mosaune-discret">Elles restent masquées, même si vous ajoutez d’autres films de la saga.</p>
<ul id="masquees" class="mosaune-liste">
{{- range .Hidden}}
<li>
<div class="mosaune-ligne-affiche"><span class="mosaune-jaquette" data-teinte="{{.Tint}}" aria-hidden="true">{{if .Image}}<img src="{{.Image}}" alt="" loading="lazy"{{with .Fallback}} data-mosaune-repli="{{.}}"{{end}}>{{end}}</span>
<span><strong>{{.Name}}</strong><small class="mosaune-discret">{{.Count}}</small></span></div>
<form method="post" action="{{$.Base}}/afficher">
<input type="hidden" name="revision" value="{{.Revision}}">
<input type="hidden" name="collection" value="{{.Ref}}">
<button type="submit" class="mosaune-bouton">Afficher de nouveau<span class="mosaune-invisible"> {{.Name}}</span></button>
</form>
</li>
{{- end}}
</ul>
{{- else}}
<p id="aucune-masquee" class="mosaune-discret">Aucune. Une collection se masque depuis sa page, avec le bouton Modifier.</p>
{{- end}}
</section>
{{- end}}
{{- template "fin" .Shell}}`)
