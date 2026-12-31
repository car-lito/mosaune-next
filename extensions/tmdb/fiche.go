package tmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"mosaune/internal/extension"
)

const (
	foundTTL   = 30 * 24 * time.Hour
	missingTTL = 24 * time.Hour
	maxTitle   = 200
	maxCached  = 10000 // files per cache folder
	detailsDir = "fiches"
	postersDir = "affiches"
)

// cached is a saved answer of TMDB for one film.
type cached struct {
	Format  int       `json:"format"`
	Fetched time.Time `json:"fetched"`
	Details *Details  `json:"details"`
}

// cacheFormat 4 keeps the details by TMDB identifier, with the images and
// the tags of the edit window; 5 adds the TMDB identifier of each person of
// the credits; 6 adds the keywords, the codes of the countries and the
// identifiers of the genres, studios and collection. A file of format 4 or 5
// is still shown at once while fresh, and replaced in the background
// (prefetch), so that the opening of a page already seen never waits for
// TMDB. The files of the older formats, kept by title, are no longer read.
const (
	cacheFormat    = 6
	oldCacheFormat = 4 // the oldest still read
)

func (c cached) fresh(now time.Time) bool {
	return now.Sub(c.Fetched) < foundTTL
}

func detailsName(id int) string { return "m" + strconv.Itoa(id) + ".json" }

func (r *running) readCache(name string) (cached, bool) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, detailsDir, name))
	if err != nil {
		return cached{}, false
	}
	var c cached
	if json.Unmarshal(raw, &c) != nil || c.Format < oldCacheFormat || c.Format > cacheFormat || c.Details == nil {
		return cached{}, false
	}
	c.Details.fetched = c.Fetched
	return c, true
}

// saveCache keeps an answer obtained with the key of this revision, unless
// the key has changed or been removed since: a lookup started before the
// change is not applied after it. The check holds until the file is written.
// It returns false when the key has changed: the answer must not be shown
// either. A full cache or a write error still lets it be shown.
func (r *running) saveCache(revision int, dir, name string, raw []byte) bool {
	return r.keyHeld(revision, func() { r.writeCache(dir, name, raw) })
}

// saveNewer is saveCache for an answer asked at the time at, unless the file
// already holds a later one (read by kept): of two requests made together,
// the slowest does not bring the older answer back.
func (r *running) saveNewer(revision int, dir, name string, raw []byte, at time.Time, kept func() time.Time) bool {
	return r.keyHeld(revision, func() {
		r.cacheMu.Lock()
		defer r.cacheMu.Unlock()
		if !olderThan(at, kept()) {
			r.writeCache(dir, name, raw)
		}
	})
}

func (r *running) writeCache(dir, name string, raw []byte) {
	folder := filepath.Join(r.env.Data, dir)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		r.env.Log.Printf("cache : %v", err)
		return
	}
	if _, err := os.Stat(filepath.Join(folder, name)); errors.Is(err, os.ErrNotExist) {
		if entries, err := os.ReadDir(folder); err == nil && len(entries) >= maxCached {
			return // full: shown this time, not kept
		}
	}
	if err := writeFile(folder, name, raw); err != nil {
		r.env.Log.Printf("cache : %v", err)
	}
}

// load returns the details of a TMDB film, from the cache while fresh. An
// older answer is still returned, with a note, when TMDB cannot be asked.
// keyRev is the revision of the key the details were fetched with, -1 when
// they come from the volume: a write that depends on them checks it.
// The credits of the details returned are remembered for the pages of
// people (people.go).
func (r *running) load(ctx context.Context, id int) (d *Details, note string, keyRev int, err error) {
	d, note, keyRev, err = r.fetchDetails(ctx, id, false)
	if err == nil {
		r.credits.remember(d)
	}
	return d, note, keyRev, err
}

// fetchDetails is load; force asks TMDB even when the saved details are
// fresh (format of the cache replaced in the background).
func (r *running) fetchDetails(ctx context.Context, id int, force bool) (d *Details, note string, keyRev int, err error) {
	name := detailsName(id)
	saved, ok := r.readCache(name)
	now := time.Now()
	if ok && saved.fresh(now) && !force {
		return saved.Details, "", -1, nil
	}
	s := r.session()
	if s.key == nil {
		if ok {
			return saved.Details, "", -1, nil
		}
		return nil, "", -1, errNoKey
	}
	c, done := s.bind(ctx)
	defer done()
	fetched, err := r.client.details(c, *s.key, id)
	if err == nil {
		answered()
		// A successful answer is accepted, kept and shown only if the key
		// is still the one of the call; otherwise it is dropped like a
		// failed one, and the details saved before stay shown.
		accepted := false
		fetched.fetched = now.UTC().Round(0)
		if raw, jerr := json.Marshal(cached{Format: cacheFormat, Fetched: now.UTC(), Details: &fetched}); jerr == nil {
			accepted = r.saveNewer(s.rev, detailsDir, name, raw, now, func() time.Time {
				c, _ := r.readCache(name)
				return c.Fetched
			})
		} else {
			accepted = r.keyHeld(s.rev, func() {})
		}
		if accepted {
			return &fetched, "", s.rev, nil
		}
		err = errKeyChanged
	}
	if ctx.Err() != nil {
		return nil, "", -1, ctx.Err()
	}
	if s.ctx.Err() != nil {
		err = errKeyChanged
	}
	if ok && !errors.Is(err, errNotFound) {
		return saved.Details, "Fiche enregistrée le " + r.env.Zone.In(saved.Fetched).Format("02/01/2006") + " ; mise à jour impossible : " + err.Error(), -1, nil
	}
	return nil, "", -1, err
}

// externalBase is the form of the address given for films not in the
// library: a page of an extension, ending with /.
var externalBase = regexp.MustCompile(`^/x/[a-z][a-z0-9-]{0,31}/([A-Za-z0-9_-]+/)*$`)

// filmDetails answers fiche.js with an HTML fragment (GET films/fiche) for
// a film of the library (element: its Ref in the kernel's index) or for any
// TMDB film (reference: its TMDB identifier).
func (r *running) filmDetails(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	externe := q.Get("externe")
	if externe != "" && !externalBase.MatchString(externe) {
		r.fragment(w, http.StatusBadRequest, view{Message: "Adresse invalide."})
		return
	}
	var v view
	switch {
	case q.Has("element"):
		v = r.elementView(req.Context(), q.Get("element"))
	case q.Has("reference"):
		id, err := strconv.Atoi(q.Get("reference"))
		if err != nil || id <= 0 || id > maxTMDBID {
			r.fragment(w, http.StatusNotFound, view{Message: "Film inconnu."})
			return
		}
		v = r.referenceView(req.Context(), id)
	default:
		r.fragment(w, http.StatusBadRequest, view{Message: "Film non précisé."})
		return
	}
	if req.Context().Err() != nil {
		return
	}
	v.Externe = externe
	r.fragment(w, http.StatusOK, v)
}

// elementView is the view of a film of the library.
func (r *running) elementView(ctx context.Context, ref string) view {
	e, ok := r.env.Services.Entry(ref)
	if !ok || e.Kind != extension.KindFilm {
		return view{Message: "Ce film n’est pas dans l’index de la bibliothèque."}
	}
	key, _ := r.current()
	v := view{Element: e.Ref, Version: e.Version, HasKey: key != nil, SearchTitle: e.Title}
	if e.Year != 0 {
		v.SearchYear = strconv.Itoa(e.Year)
	}
	st, err := r.link(ctx, e)
	v.Revision, v.Manual = st.Revision, st.Manual
	if errors.Is(err, errNoKey) && st.ID > 0 {
		// The film was matched before the key was removed: its saved
		// details are still shown.
		err = nil
	}
	switch {
	case errors.Is(err, errNoKey):
		v.Message, v.Settings = err.Error(), true
		return v
	case err != nil:
		v.Message, v.Settings = "Recherche TMDB impossible : "+err.Error(), errors.Is(err, errRefused)
		return v
	case st.ID == 0:
		v.Message = "Aucun film correspondant trouvé sur TMDB (titre et année). Choisissez-le dans Modifier, onglet Correspondance."
		return v
	}
	d, note, keyRev, err := r.load(ctx, st.ID)
	if err != nil {
		v.Message, v.Settings = "Fiche TMDB indisponible : "+err.Error(), errors.Is(err, errRefused) || errors.Is(err, errNoKey)
		return v
	}
	v.Note = note
	r.setArt(e.Ref, st.ID, d.PosterPath, keyRev)
	r.fill(&v, d, st)
	// The actors of this film join the index, if they were not there yet.
	r.publishPeople()
	return v
}

// referenceView is the view of any TMDB film, said to be in the library or
// not.
func (r *running) referenceView(ctx context.Context, id int) view {
	d, note, _, err := r.load(ctx, id)
	if err != nil {
		v := view{Message: "Fiche TMDB indisponible : " + err.Error(), Settings: errors.Is(err, errRefused) || errors.Is(err, errNoKey)}
		if errors.Is(err, errNotFound) {
			v.Message = "Ce film n’existe pas sur TMDB."
		}
		return v
	}
	v := view{Reference: true, Note: note}
	r.fill(&v, d, filmState{ID: id})
	// Only a confirmed match (automatic or chosen) leads to the file: a page
	// alone cannot tell two TMDB films of the same title and year apart, and
	// both would open the same file. A file of that title not matched yet is
	// only mentioned.
	byID, loose := r.library()
	if e, ok := byID[id]; ok {
		v.Library = &e
	} else if _, ok := newLooseIndex(loose).find(d.Title, d.OriginalTitle, v.Year); ok {
		v.Unmatched = true
	}
	return v
}

// view is what the fragment shows. Image addresses are relative to the
// extension's prefix.
type view struct {
	Message  string
	Settings bool // link to the settings page
	Note     string
	Prefix   string
	Externe  string // page of the films not in the library, "" for TMDB's site
	// Personnes is the address of the pages of people (PersonPages), to
	// which their TMDB identifier is added; "" without: no link.
	Personnes string

	// Element: a film of the library, with its edit tabs. Reference: any
	// TMDB film; Library is set when a film of the library is matched to
	// it, Unmatched when one of the same title and year is not matched yet.
	Element     string
	Version     string // of the entry, sent back by the forms
	Reference   bool
	Library     *extension.Entry
	Unmatched   bool
	Revision    int
	Manual      bool
	HasKey      bool
	SearchTitle string
	SearchYear  string

	ID            int
	Title         string
	OriginalTitle string
	Year          string
	Runtime       string
	Genres        string
	Directors     []person
	Cast          []person
	Rating        string // "6,1"
	RatingLabel   string // "6,1 sur 10 (274 votes)"
	Overview      string
	Poster        string
	Backdrop      string
	Logo          string
	Suggestions   []suggested
	Tags          []tagGroup
	// Collection of a film of the library, with the address of its page.
	Collection, CollectionHref string
	ImageTabs                  []imageTab
}

// person is one entry of the cast row, or a director. ID is the TMDB
// person, 0 when unknown (details saved before 0.13.0): no link then.
type person struct {
	ID                          int
	Name, Role, Photo, Initials string
}

// suggested is one entry of the suggested films row.
type suggested struct {
	ID                    int
	Title, Original, Year string
	Poster                string
	Tint                  int // jacket tint of the theme when there is no poster
	Present               bool
	Href                  string // the film's page in the library, else Externe+ID
}

// tagGroup is a line of the Étiquettes tab.
type tagGroup struct {
	Name   string
	Values []string
}

// imageTab is a tab of images to choose from.
type imageTab struct {
	Kind, Name, DefaultLabel string
	Default                  bool // TMDB's own choice (no logo) is selected
	Items                    []imageChoice
	Wide                     bool
}

type imageChoice struct {
	File, Thumb, Label string
	Selected           bool
}

const maxGenres = 3

// fill sets the view from the details, with the images chosen in st.
func (r *running) fill(v *view, d *Details, st filmState) {
	v.ID, v.Title, v.Overview = d.ID, d.Title, d.Overview
	if d.OriginalTitle != d.Title {
		v.OriginalTitle = d.OriginalTitle
	}
	v.Year = yearOf(d.ReleaseDate)
	switch {
	case d.Runtime >= 60:
		v.Runtime = fmt.Sprintf("%d h %02d", d.Runtime/60, d.Runtime%60)
	case d.Runtime > 0:
		v.Runtime = fmt.Sprintf("%d min", d.Runtime)
	}
	var genres []string
	groups := map[string][]string{}
	var all []string
	for _, g := range d.Genres {
		all = append(all, g.Name)
		if len(genres) < maxGenres {
			genres = append(genres, g.Name)
		}
	}
	for _, p := range d.Credits.Crew {
		g := crewJobs[p.Job]
		if p.Job == "Director" {
			// The name the user chose for this person, if any.
			v.Directors = append(v.Directors, person{ID: p.ID, Name: r.showPerson(p.ID, p.Name, "").Name})
		}
		// Groups of the Étiquettes tab too.
		if name := r.showPerson(p.ID, p.Name, "").Name; g != "" && !contains(groups[g], name) {
			groups[g] = append(groups[g], name)
		}
	}
	v.Genres = strings.Join(genres, ", ")
	add := func(name string, values []string) {
		if len(values) > 0 {
			v.Tags = append(v.Tags, tagGroup{Name: name, Values: values})
		}
	}
	add("Genres", all)
	add("Réalisation", groups["Réalisation"])
	add("Scénario", groups["Scénario"])
	add("Production", groups["Production"])
	add("Pays", countries(d.Countries))
	add("Studios", names(d.Companies))
	// A collection hidden, or turned off, is named nowhere.
	if c := d.Collection; c != nil && c.ID > 0 && r.env.Services.CollectionWanted(extension.KindFilm, qualify(c.ID)) {
		_, name := r.sagaOf(d.ID, factsOf(d))
		if own := r.env.Services.CollectionTitle(extension.KindFilm, qualify(c.ID)); own != "" {
			name = own
		}
		if name != "" {
			add("Collection", []string{name})
			if pages, ok := r.env.Services.Provider(extension.CollectionPages); ok && v.Element != "" {
				v.Collection, v.CollectionHref = name, pages+"collections/auto/"+qualify(c.ID)
			}
		}
	}
	for _, p := range d.Credits.Cast {
		// The name and portrait the user chose for this person go first.
		sp := r.showPerson(p.ID, p.Name, p.ProfilePath)
		pp := person{ID: p.ID, Name: sp.Name, Role: p.Character, Initials: initials(sp.Name)}
		if file := strings.TrimPrefix(imagePath(sp.Portrait), "/"); file != "" {
			pp.Photo = "affiche/w185/" + file
		}
		v.Cast = append(v.Cast, pp)
	}
	if d.VoteCount > 0 {
		v.Rating = strings.Replace(fmt.Sprintf("%.1f", d.VoteAverage), ".", ",", 1)
		v.RatingLabel = fmt.Sprintf("%s sur 10 (%d votes)", v.Rating, d.VoteCount)
	}
	poster, backdrop := d.PosterPath, d.BackdropPath
	if st.Poster != "" && offers(d, "affiche", st.Poster) {
		poster = st.Poster
	}
	if st.Backdrop != "" && offers(d, "fond", st.Backdrop) {
		backdrop = st.Backdrop
	}
	if file := strings.TrimPrefix(poster, "/"); file != "" {
		v.Poster = "affiche/w342/" + file
	}
	if file := strings.TrimPrefix(backdrop, "/"); file != "" {
		v.Backdrop = "affiche/w780/" + file
	}
	if st.Logo != "" && offers(d, "logo", st.Logo) {
		v.Logo = "affiche/w500/" + strings.TrimPrefix(st.Logo, "/")
	}
	if v.Element != "" {
		v.ImageTabs = []imageTab{
			tab("affiche", "Affiche", "Celle de TMDB", "w185", d.Images.Posters, st.Poster, false),
			tab("fond", "Fond d’écran", "Celui de TMDB", "w300", d.Images.Backdrops, st.Backdrop, true),
			tab("logo", "Logo", "Aucun : le titre en texte", "w300", d.Images.Logos, st.Logo, true),
		}
	}
	byID, loose := r.library()
	films := make([]tmdbFilm, 0, len(d.Recommendations.Results))
	for _, s := range d.Recommendations.Results {
		films = append(films, tmdbFilm{ID: s.ID, Title: s.Title, Original: s.OriginalTitle, Year: yearOf(s.ReleaseDate)})
	}
	placed := placeAll(byID, loose, films)
	var present, absent []suggested
	for _, s := range d.Recommendations.Results {
		sv := suggested{ID: s.ID, Title: s.Title, Tint: s.ID % 6, Year: yearOf(s.ReleaseDate)}
		if s.OriginalTitle != s.Title {
			sv.Original = s.OriginalTitle
		}
		if file := strings.TrimPrefix(s.PosterPath, "/"); file != "" {
			sv.Poster = "affiche/w342/" + file
		}
		if e, ok := placed[s.ID]; ok {
			sv.Present, sv.Href = true, e.Href
			present = append(present, sv)
		} else {
			absent = append(absent, sv)
		}
	}
	v.Suggestions = append(present, absent...)
}

func tab(kind, name, defaultLabel, size string, list []Image, chosen string, wide bool) imageTab {
	t := imageTab{Kind: kind, Name: name, DefaultLabel: defaultLabel, Default: chosen == "", Wide: wide}
	for i, im := range list {
		label := fmt.Sprintf("%s %d", name, i+1)
		if im.Language != "" {
			label += " (" + im.Language + ")"
		}
		t.Items = append(t.Items, imageChoice{
			File:     im.FilePath,
			Thumb:    "affiche/" + size + "/" + strings.TrimPrefix(im.FilePath, "/"),
			Label:    label,
			Selected: im.FilePath == chosen,
		})
	}
	return t
}

func yearOf(date string) string {
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return strconv.Itoa(t.Year())
	}
	return ""
}

func names(list []named) []string {
	var out []string
	for _, n := range list {
		if n.Name != "" && !contains(out, n.Name) {
			out = append(out, n.Name)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// initials stands in for a missing photo: first letters of the first and
// last words of a name.
func initials(name string) string {
	words := strings.Fields(name)
	if len(words) == 0 {
		return ""
	}
	first := func(s string) string {
		r, _ := utf8.DecodeRuneInString(s)
		return strings.ToUpper(string(r))
	}
	if len(words) == 1 {
		return first(words[0])
	}
	return first(words[0]) + first(words[len(words)-1])
}

func (r *running) fragment(w http.ResponseWriter, code int, v view) {
	// Addresses in the fragment are absolute: it is shown inside the page of
	// another extension.
	v.Prefix, _ = r.env.Services.Provider(extension.FilmDetails)
	v.Personnes = r.personPages()
	var buf bytes.Buffer
	if err := fragmentTemplate.Execute(&buf, v); err != nil {
		http.Error(w, "Fiche TMDB illisible.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(buf.Bytes())
}

// candidates answers the search of the Correspondance tab (GET
// films/correspondances) with the TMDB films found, each with a form to
// choose it.
func (r *running) candidates(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	e, ok := r.env.Services.Entry(q.Get("element"))
	title, okTitle := cleanQuery(q.Get("titre"))
	year := 0
	if a := strings.TrimSpace(q.Get("annee")); a != "" {
		y, err := strconv.Atoi(a)
		if err != nil || len(a) != 4 || y < 1870 || y > 2200 {
			okTitle = false
		}
		year = y
	}
	if !ok || e.Kind != extension.KindFilm || !okTitle {
		r.results(w, http.StatusBadRequest, resultsView{Message: "Titre ou année invalide."})
		return
	}
	s := r.session()
	if s.key == nil {
		r.results(w, http.StatusOK, resultsView{Message: errNoKey.Error()})
		return
	}
	// The revision and the entry are taken before the call: a choice made
	// meanwhile makes these buttons stale, not current.
	st, _ := r.state(e.Ref)
	c, done := s.bind(req.Context())
	defer done()
	found, err := r.client.search(c, *s.key, title, year)
	if req.Context().Err() != nil {
		return
	}
	// A successful answer is shown only if the key is still the one of
	// the call.
	if err == nil {
		answered()
	}
	if err == nil && !r.keyHeld(s.rev, func() {}) {
		err = errKeyChanged
	}
	if err != nil {
		if s.ctx.Err() != nil {
			err = errKeyChanged
		}
		r.results(w, http.StatusOK, resultsView{Message: "Recherche TMDB impossible : " + err.Error()})
		return
	}
	v := resultsView{Element: e.Ref, Version: e.Version, Revision: st.Revision}
	for _, f := range found {
		if f.ID <= 0 || f.ID > maxTMDBID || strings.TrimSpace(f.Title) == "" {
			continue
		}
		c := candidate{ID: f.ID, Title: f.Title, Year: yearOf(f.ReleaseDate), Current: f.ID == st.ID}
		if f.OriginalTitle != f.Title {
			c.Original = f.OriginalTitle
		}
		if file := strings.TrimPrefix(imagePath(f.PosterPath), "/"); file != "" {
			c.Poster = "affiche/w185/" + file
		}
		v.Results = append(v.Results, c)
		if len(v.Results) == 12 {
			break
		}
	}
	if len(v.Results) == 0 {
		v.Message = "Aucun film trouvé sur TMDB pour cette recherche."
	}
	r.results(w, http.StatusOK, v)
}

type resultsView struct {
	Message  string
	Prefix   string
	Element  string
	Version  string
	Revision int
	Results  []candidate
}

type candidate struct {
	ID                    int
	Title, Original, Year string
	Poster                string
	Current               bool
}

func (r *running) results(w http.ResponseWriter, code int, v resultsView) {
	v.Prefix, _ = r.env.Services.Provider(extension.FilmDetails)
	var buf bytes.Buffer
	if err := resultsTemplate.Execute(&buf, v); err != nil {
		http.Error(w, "Résultats illisibles.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(buf.Bytes())
}

// poster serves a poster from the cache, or downloads it once. Images come
// through Mosaune: the pages accept no image from another site.
func (r *running) poster(w http.ResponseWriter, req *http.Request) {
	size, file := req.PathValue("size"), req.PathValue("file")
	if !posterSizes[size] || !posterFile.MatchString(file) {
		http.NotFound(w, req)
		return
	}
	name := size + "-" + file
	raw, err := os.ReadFile(filepath.Join(r.env.Data, postersDir, name))
	ctype := ""
	if err == nil {
		ctype = http.DetectContentType(raw)
	} else {
		raw, ctype, err = r.client.poster(req.Context(), size, file)
		if req.Context().Err() != nil {
			return
		}
		if errors.Is(err, errNotFound) {
			http.NotFound(w, req)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		r.saveCache(-1, postersDir, name, raw)
	}
	if ctype != "image/jpeg" && ctype != "image/png" {
		http.Error(w, "Image illisible.", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", ctype)
	// A poster never changes under its name.
	w.Header().Set("Cache-Control", "private, max-age=604800, immutable")
	_, _ = w.Write(raw)
}

// The fragment fills the film page's slots (extension.FilmDetails): each
// element marked data-mosaune-place gives its children to the matching
// [data-mosaune-fiche-…] slot of the page; the rest stays where it is put.
var fragmentTemplate = template.Must(template.New("fragment").Funcs(fragmentFuncs).Parse(`
{{- define "nom"}}{{if and .Person.ID .Pages}}<a href="{{.Pages}}{{.Person.ID}}">{{.Person.Name}}</a>{{else}}{{.Person.Name}}{{end}}{{end}}
{{- define "onglets"}}
<div data-mosaune-place="onglets">
{{- with .Tags}}
<section class="mosaune-onglet" id="onglet-etiquettes" data-nom-onglet="Étiquettes">
<h3 class="mosaune-onglet-titre">Étiquettes</h3>
<dl class="mosaune-etiquettes">
{{- range .}}
<dt>{{.Name}}</dt><dd><ul>{{range .Values}}<li>{{.}}</li>{{end}}</ul></dd>
{{- end}}
</dl>
<p class="mosaune-discret">Lues sur TMDB. Elles ne se modifient pas encore dans Mosaune.</p>
</section>
{{- end}}
{{- range .ImageTabs}}
<section class="mosaune-onglet" id="onglet-{{.Kind}}" data-nom-onglet="{{.Name}}">
<h3 class="mosaune-onglet-titre">{{.Name}}</h3>
{{- if .Items}}
<form method="post" action="{{$.Prefix}}films/choix" class="mosaune-formulaire">
<input type="hidden" name="element" value="{{$.Element}}">
<input type="hidden" name="version" value="{{$.Version}}">
<input type="hidden" name="revision" value="{{$.Revision}}">
<input type="hidden" name="type" value="{{.Kind}}">
<div class="mosaune-images{{if .Wide}} mosaune-images-larges{{end}}" role="radiogroup" aria-label="{{.Name}}">
<label class="mosaune-image-choix mosaune-image-defaut"><input type="radio" name="image" value="defaut"{{if .Default}} checked{{end}}><span>{{.DefaultLabel}}</span></label>
{{- range .Items}}
<label class="mosaune-image-choix"><input type="radio" name="image" value="{{.File}}"{{if .Selected}} checked{{end}}><img src="{{$.Prefix}}{{.Thumb}}" alt="{{.Label}}" loading="lazy"></label>
{{- end}}
</div>
<p class="mosaune-fenetre-pied"><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Enregistrer</button></p>
</form>
{{- else}}
<p class="mosaune-discret">TMDB ne propose aucune image de ce type pour ce film.</p>
{{- end}}
</section>
{{- end}}
<section class="mosaune-onglet" id="onglet-correspondance" data-nom-onglet="Correspondance">
<h3 class="mosaune-onglet-titre">Correspondance</h3>
<p>{{if .ID}}Fiche TMDB : <strong>{{.Title}}</strong>{{with .Year}} ({{.}}){{end}}, {{if .Manual}}choisie à la main{{else}}trouvée avec le titre et l’année du film{{end}}.{{else}}Aucune fiche TMDB n’est associée à ce film.{{end}}</p>
{{- if .HasKey}}
<form method="get" action="{{.Prefix}}films/correspondances" class="mosaune-formulaire" data-tmdb-recherche data-mosaune-script>
<input type="hidden" name="element" value="{{.Element}}">
<div class="mosaune-champs-ligne">
<p><label for="tmdb-titre">Titre</label>
<input type="text" id="tmdb-titre" name="titre" value="{{.SearchTitle}}" required maxlength="200" autocomplete="off"></p>
<p><label for="tmdb-annee">Année</label>
<input type="text" id="tmdb-annee" name="annee" value="{{.SearchYear}}" inputmode="numeric" pattern="[0-9]{4}" maxlength="4" size="6" autocomplete="off"></p>
<p class="mosaune-champs-bouton"><button type="submit" class="mosaune-bouton" data-icone="recherche">Chercher</button></p>
</div>
</form>
<div data-tmdb-resultats aria-live="polite"></div>
{{- else}}
<p class="mosaune-discret">Une clé TMDB est nécessaire pour chercher. <a href="{{.Prefix}}">Réglages TMDB</a></p>
{{- end}}
{{- if .Manual}}
<form method="post" action="{{.Prefix}}films/correspondance">
<input type="hidden" name="element" value="{{.Element}}">
<input type="hidden" name="version" value="{{.Version}}">
<input type="hidden" name="revision" value="{{.Revision}}">
<input type="hidden" name="id" value="auto">
<p><button type="submit" class="mosaune-bouton">Revenir à la recherche automatique</button></p>
</form>
{{- end}}
</section>
</div>
{{- end}}
{{- if .Message}}
<p class="mosaune-discret tmdb-message">{{.Message}}{{if .Settings}} <a href="{{.Prefix}}">Réglages TMDB</a>{{end}}</p>
{{- if .Element}}{{template "onglets" .}}{{end}}
{{- else}}
{{- with .Note}}
<p class="mosaune-discret tmdb-message">{{.}}</p>
{{- end}}
{{- with .Backdrop}}
<div data-mosaune-place="fond"><img src="{{$.Prefix}}{{.}}" alt=""></div>
{{- end}}
{{- with .Poster}}
<div data-mosaune-place="affiche"><img src="{{$.Prefix}}{{.}}" alt="Affiche de {{$.Title}}" width="342" height="513"></div>
{{- end}}
<div data-mosaune-place="titre">{{if .Logo}}<img class="mosaune-fiche-logo" src="{{.Prefix}}{{.Logo}}" alt="{{.Title}}">{{else}}{{.Title}}{{end}}</div>
{{- if or .Directors .OriginalTitle}}
<div data-mosaune-place="sous-titre">{{with .Directors}}Réalisé par {{range $i, $p := .}}{{if $i}}, {{end}}{{template "nom" (lien $p $.Personnes)}}{{end}}{{end}}{{if and .Directors .OriginalTitle}} · {{end}}{{with .OriginalTitle}}<span lang="">{{.}}</span>{{end}}</div>
{{- end}}
<ul data-mosaune-place="meta">
{{- with .Year}}<li data-mosaune-fait="annee">{{.}}</li>{{end}}
{{- with .Runtime}}<li>{{.}}</li>{{end}}
{{- with .Genres}}<li>{{.}}</li>{{end}}
{{- with .Rating}}<li><span class="mosaune-note" data-icone="note" title="Note des membres de TMDB : {{$.RatingLabel}}">{{.}}<span class="mosaune-note-source"><span class="mosaune-invisible">sur 10, note </span>TMDB</span></span></li>{{end}}
</ul>
{{- if .Reference}}
{{- if .Library}}
<p class="mosaune-bibliotheque" data-icone="present" data-present><span>Dans la bibliothèque : <a href="{{.Library.Href}}">ouvrir sa fiche</a></span></p>
{{- else if .Unmatched}}
<p class="mosaune-bibliotheque" data-absent>Un film de la bibliothèque porte ce titre, mais n’est pas encore associé à cette fiche.</p>
{{- else}}
<p class="mosaune-bibliotheque" data-absent>Pas dans la bibliothèque.</p>
{{- end}}
{{- end}}
{{- with .CollectionHref}}
<p id="tmdb-collection" class="mosaune-bibliotheque" data-icone="films"><span>Collection : <a href="{{.}}">{{$.Collection}}</a></span></p>
{{- end}}
{{- with .Overview}}
<p id="tmdb-resume" class="mosaune-resume">{{.}}</p>
{{- end}}
<div data-mosaune-place="suite">
{{- with .Cast}}
<section class="mosaune-section" aria-labelledby="tmdb-distribution">
<h2 id="tmdb-distribution">Distribution</h2>
<ul class="mosaune-rangee">
{{- range .}}
<li class="mosaune-personne">{{if and .ID $.Personnes}}<a class="mosaune-personne-lien" href="{{$.Personnes}}{{.ID}}">{{end}}<span class="mosaune-portrait">{{if .Photo}}<img src="{{$.Prefix}}{{.Photo}}" alt="" width="185" height="278" loading="lazy">{{else}}<span aria-hidden="true">{{.Initials}}</span>{{end}}</span><span class="mosaune-personne-nom">{{.Name}}</span>{{with .Role}}<span class="mosaune-personne-role">{{.}}</span>{{end}}{{if and .ID $.Personnes}}</a>{{end}}</li>
{{- end}}
</ul>
</section>
{{- end}}
{{- with .Suggestions}}
<section class="mosaune-section" aria-labelledby="tmdb-suggestions">
<h2 id="tmdb-suggestions">Films suggérés</h2>
<ul class="mosaune-rangee mosaune-rangee-affiches">
{{- range .}}
<li class="mosaune-suggestion"{{if .Present}} data-present{{else}} data-absent{{end}}><a class="mosaune-carte" {{if .Present}}href="{{.Href}}"{{else if $.Externe}}href="{{$.Externe}}{{.ID}}"{{else}}href="https://www.themoviedb.org/movie/{{.ID}}" target="_blank" rel="noopener noreferrer"{{end}}><span class="mosaune-jaquette" data-teinte="{{.Tint}}">{{if .Poster}}<img src="{{$.Prefix}}{{.Poster}}" alt="" width="342" height="513" loading="lazy">{{else}}<span aria-hidden="true">{{.Title}}</span>{{end}}</span><span class="mosaune-carte-titre">{{.Title}}</span>{{with .Year}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}<span class="mosaune-suggestion-etat"{{if .Present}} data-icone="present"{{end}}>{{if .Present}}Dans la bibliothèque{{else}}Pas dans la bibliothèque{{end}}</span></a></li>
{{- end}}
</ul>
</section>
{{- end}}
<p class="mosaune-source"><a href="https://www.themoviedb.org/movie/{{.ID}}" target="_blank" rel="noopener noreferrer" data-icone="lien">Voir sur TMDB</a></p>
{{attribution}}
</div>
{{- if .Element}}{{template "onglets" .}}{{end}}
{{- end}}
{{- if .Message}}{{attribution}}{{end}}
`))

// One line per film found, each with its own form: the choice is posted
// with the revision of the film's state when the search was made.
var resultsTemplate = template.Must(template.New("results").Parse(`
{{- with .Message}}
<p class="mosaune-discret">{{.}}</p>
{{- end}}
{{- with .Results}}
<ul class="mosaune-liste mosaune-candidats">
{{- range .}}
<li><span class="mosaune-candidat"><span class="mosaune-candidat-affiche">{{if .Poster}}<img src="{{$.Prefix}}{{.Poster}}" alt="" width="92" height="138" loading="lazy">{{end}}</span><span><strong>{{.Title}}</strong>{{with .Year}} ({{.}}){{end}}{{with .Original}}<br><span class="mosaune-discret">{{.}}</span>{{end}}</span></span>
{{- if .Current}}
<span class="mosaune-discret">Actuelle</span>
{{- else}}
<form method="post" action="{{$.Prefix}}films/correspondance">
<input type="hidden" name="element" value="{{$.Element}}">
<input type="hidden" name="version" value="{{$.Version}}">
<input type="hidden" name="revision" value="{{$.Revision}}">
<input type="hidden" name="id" value="{{.ID}}">
<button type="submit" class="mosaune-bouton">Choisir</button>
</form>
{{- end}}
</li>
{{- end}}
</ul>
{{- end}}
`))
