package tmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"hash/fnv"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

// The people of the films: their page, shown by Films (PersonPages) and
// filled here, and the actors of the library published in the kernel's
// index for the search. Everything about the library comes from the details
// already saved: no call to TMDB is needed to list the films of a person
// that are in the library.

// credit is one person in the credits of one film.
type credit struct {
	Person int    `json:"id"`
	Name   string `json:"name"`
	Photo  string `json:"photo,omitempty"` // TMDB image name, "" without
	Role   string `json:"role,omitempty"`  // the character played, or the group of the job (Réalisation…)
	Cast   bool   `json:"cast,omitempty"`

	// Where it was read: the film, and when TMDB gave its details.
	Film    int       `json:"-"`
	Fetched time.Time `json:"-"`
}

// newer orders the credits of one person when they disagree on the name or
// the portrait: what TMDB gave last goes first; at the same time, the
// smallest film identifier. Never the order of a map.
func (c credit) newer(o credit) bool {
	if !c.Fetched.Equal(o.Fetched) {
		return c.Fetched.After(o.Fetched)
	}
	return c.Film < o.Film
}

// identity is the name and portrait TMDB gives a person, from the newest of
// the credits added.
type identity struct {
	name, photo credit
}

func (i *identity) add(c credit) {
	if i.name.Person == 0 || c.newer(i.name) {
		i.name = c
	}
	if c.Photo != "" && (i.photo.Person == 0 || c.newer(i.photo)) {
		i.photo = c
	}
}

// creditStore keeps in memory the credits of the films whose details were
// read, by TMDB film. A film read without credits keeps an empty list: the
// cache is not read again for it.
type creditStore struct {
	mu    sync.RWMutex
	films map[int][]credit
	// checked: films whose saved details are of the current format, so that
	// the background pass does not read them again.
	checked map[int]bool

	// What the lists show of the same films, and the films suggested next to
	// them (summary.go). dirty: changed since the summary was written.
	facts     map[int]filmFacts
	fetched   map[int]time.Time
	suggested map[int]Suggestion
	dirty     bool
	// live: films remembered since the start, from TMDB or from their saved
	// details; the others come from the summary.
	live map[int]bool
}

// init is called with the write lock held.
func (s *creditStore) init() {
	if s.films == nil {
		s.films, s.checked = map[int][]credit{}, map[int]bool{}
		s.facts, s.fetched, s.suggested = map[int]filmFacts{}, map[int]time.Time{}, map[int]Suggestion{}
		s.live = map[int]bool{}
	}
}

// forget drops a film known from the summary only, read again from its
// details when needed. One remembered since is already as recent as them, and
// dropping it would let an older answer, still on its way, take its place.
func (s *creditStore) forget(film int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.films[film]; ok && !s.live[film] {
		delete(s.films, film)
		delete(s.checked, film)
		delete(s.facts, film)
		delete(s.fetched, film)
		s.dirty = true
	}
}

func (s *creditStore) current(film int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.checked[film]
}

func (s *creditStore) markCurrent(film int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	if !s.checked[film] {
		s.checked[film], s.dirty = true, true
	}
}

// remember keeps the credits of d. People without identifier (details of the
// former format) are left out. An answer older than the one known, read or
// asked before it and arriving after, changes nothing.
func (s *creditStore) remember(d *Details) {
	if d == nil || d.ID <= 0 {
		return
	}
	list := []credit{}
	for _, p := range d.Credits.Cast {
		if p.ID > 0 && strings.TrimSpace(p.Name) != "" {
			list = append(list, credit{Person: p.ID, Name: strings.TrimSpace(p.Name), Photo: p.ProfilePath, Role: strings.TrimSpace(p.Character), Cast: true, Film: d.ID, Fetched: d.fetched})
		}
	}
	for _, p := range d.Credits.Crew {
		if g := crewJobs[p.Job]; p.ID > 0 && g != "" && strings.TrimSpace(p.Name) != "" {
			list = append(list, credit{Person: p.ID, Name: strings.TrimSpace(p.Name), Photo: p.ProfilePath, Role: g, Film: d.ID, Fetched: d.fetched})
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	if olderThan(d.fetched, s.fetched[d.ID]) {
		return
	}
	s.live[d.ID] = true
	// The same answer of TMDB, seen again at each view of the film.
	if at, ok := s.fetched[d.ID]; !ok || at.IsZero() || !at.Equal(d.fetched) {
		s.dirty = true
	}
	s.films[d.ID], s.facts[d.ID], s.fetched[d.ID] = list, factsOf(d), d.fetched
	for _, sg := range d.Recommendations.Results {
		s.suggested[sg.ID] = sg
	}
}

const clockMargin = 5 * time.Minute

// olderThan: an answer given at a does not replace one given at known. A date
// well ahead of the clock (set back since) proves nothing: it would keep
// every answer out until then.
func olderThan(a, known time.Time) bool {
	return known.After(a) && !known.After(time.Now().Add(clockMargin))
}

func (s *creditStore) get(film int) ([]credit, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list, ok := s.films[film]
	return list, ok
}

// creditsOf returns the credits of a TMDB film, from memory or else from the
// saved details, never from TMDB.
func (r *running) creditsOf(film int) []credit {
	if list, ok := r.credits.get(film); ok {
		return list
	}
	saved, ok := r.readCache(detailsName(film))
	if !ok {
		return nil
	}
	r.credits.remember(saved.Details)
	list, _ := r.credits.get(film)
	return list
}

// libraryFilm is a film of the library a person took part in.
type libraryFilm struct {
	Entry extension.Entry
	Roles []string
	Cast  bool
}

// personInLibrary is what the library tells of a person.
type personInLibrary struct {
	Name, Photo string
	Films       []libraryFilm
	Acts        bool // plays in at least one film of the library
}

// people gathers, from the films of the library with a confirmed match, the
// people of their credits. A film matched only by title and year is left
// out, as everywhere a page could otherwise be given to the wrong film.
func (r *running) people() map[int]*personInLibrary {
	byID, _ := r.library()
	out := map[int]*personInLibrary{}
	who := map[int]*identity{}
	for film, e := range byID {
		for _, c := range r.creditsOf(film) {
			p := out[c.Person]
			if p == nil {
				p = &personInLibrary{}
				out[c.Person], who[c.Person] = p, &identity{}
			}
			who[c.Person].add(c)
			var f *libraryFilm
			for i := range p.Films {
				if p.Films[i].Entry.Ref == e.Ref {
					f = &p.Films[i]
				}
			}
			if f == nil {
				p.Films = append(p.Films, libraryFilm{Entry: e})
				f = &p.Films[len(p.Films)-1]
			}
			role := c.Role
			if c.Cast {
				f.Cast, p.Acts = true, true
				if role == "" {
					role = "Interprétation"
				}
			}
			if !contains(f.Roles, role) {
				f.Roles = append(f.Roles, role)
			}
		}
	}
	for id, p := range out {
		p.Name, p.Photo = who[id].name.Name, who[id].photo.Photo
		sort.SliceStable(p.Films, func(i, j int) bool {
			a, b := p.Films[i].Entry, p.Films[j].Entry
			if a.Year != b.Year {
				return a.Year > b.Year
			}
			return a.Title < b.Title
		})
	}
	return out
}

// personPages is the address of the pages of people, "" without a provider.
func (r *running) personPages() string {
	p, ok := r.env.Services.Provider(extension.PersonPages)
	if !ok {
		return ""
	}
	return p + "personne/"
}

// publisher keeps what was last published, so that an unchanged list is not
// published again.
type publisher struct {
	mu        sync.Mutex
	last      string
	portraits map[int]string // portrait of each actor published
}

// publishPeople puts in the kernel's index the actors of the films of the
// library, each leading to their page. A person credited only behind the
// camera keeps a page, reached from the films, but is not an actor. Called
// one at a time, so that a list computed earlier never replaces a later one.
func (r *running) publishPeople() {
	if r.env.Catalog == nil {
		return
	}
	r.pub.mu.Lock()
	defer r.pub.mu.Unlock()
	pages := r.personPages()
	var items []extension.Item
	portraits := map[int]string{}
	if pages != "" {
		for id, p := range r.people() {
			if !p.Acts {
				continue
			}
			// The user's changes go first: name, sort name, portrait. The
			// name TMDB gives is still found by the search.
			sp := r.showPerson(id, p.Name, p.Photo)
			it := extension.Item{ID: "p" + strconv.Itoa(id), Kind: extension.KindActor, Title: sp.Name, SortTitle: sp.SortName, Page: pages + strconv.Itoa(id)}
			if sp.TMDBName != "" {
				it.Other = []string{sp.TMDBName}
			}
			items = append(items, it)
			if sp.Portrait != "" {
				portraits[id] = sp.Portrait
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	raw, _ := json.Marshal(items)
	r.pub.portraits = portraits
	if string(raw) == r.pub.last {
		return
	}
	r.pub.last = string(raw)
	r.env.Catalog.Publish(items)
}

// portrait is the image of an actor of the index (Illustrator).
func (r *running) portrait(e extension.Entry) string {
	id, err := strconv.Atoi(strings.TrimPrefix(e.ID, "p"))
	if err != nil || !strings.HasPrefix(e.ID, "p") {
		return ""
	}
	r.pub.mu.Lock()
	file := r.pub.portraits[id]
	r.pub.mu.Unlock()
	if file = strings.TrimPrefix(imagePath(file), "/"); file == "" {
		return ""
	}
	return prefix + "affiche/w185/" + file
}

// ——— Fiche d'une personne ———

const (
	peopleDir = "personnes"
	personTTL = 7 * 24 * time.Hour
	// personFormat 2 keeps the portraits TMDB offers (0.14.0); a page of
	// format 1 is still shown, and asked again as soon as TMDB can be.
	personFormat = 2
)

type cachedPerson struct {
	Format  int       `json:"format"`
	Fetched time.Time `json:"fetched"`
	Person  *Person   `json:"person"`
}

// fresh: of the current format, and recent.
func (c cachedPerson) fresh(now time.Time) bool {
	return c.Format == personFormat && now.Sub(c.Fetched) < personTTL
}

func personName(id int) string { return "p" + strconv.Itoa(id) + ".json" }

func (r *running) readPerson(id int) (cachedPerson, bool) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, peopleDir, personName(id)))
	if err != nil {
		return cachedPerson{}, false
	}
	var c cachedPerson
	if json.Unmarshal(raw, &c) != nil || (c.Format != 1 && c.Format != personFormat) || c.Person == nil || c.Person.ID != id {
		return cachedPerson{}, false
	}
	return c, true
}

// loadPerson returns what TMDB says of a person, from the cache while fresh;
// an older answer, with a note, when TMDB cannot be asked. Same rules as
// load for the key.
func (r *running) loadPerson(ctx context.Context, id int) (*Person, string, error) {
	saved, ok := r.readPerson(id)
	now := time.Now()
	if ok && saved.fresh(now) {
		return saved.Person, "", nil
	}
	s := r.session()
	if s.key == nil {
		if ok {
			return saved.Person, "", nil
		}
		return nil, "", errNoKey
	}
	c, done := s.bind(ctx)
	defer done()
	fetched, err := r.client.person(c, *s.key, id)
	if err == nil {
		answered()
		accepted := false
		if raw, jerr := json.Marshal(cachedPerson{Format: personFormat, Fetched: now.UTC(), Person: &fetched}); jerr == nil {
			accepted = r.saveNewer(s.rev, peopleDir, personName(id), raw, now, func() time.Time {
				c, _ := r.readPerson(id)
				return c.Fetched
			})
		} else {
			accepted = r.keyHeld(s.rev, func() {})
		}
		if accepted {
			return &fetched, "", nil
		}
		err = errKeyChanged
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if s.ctx.Err() != nil {
		err = errKeyChanged
	}
	if ok && !errors.Is(err, errNotFound) {
		return saved.Person, "Fiche enregistrée le " + r.env.Zone.In(saved.Fetched).Format("02/01/2006") + " ; mise à jour impossible : " + err.Error(), nil
	}
	return nil, "", err
}

// personView is the fragment of a person's page.
type personView struct {
	Message  string
	Settings bool
	Prefix   string
	Films    string // pages of the films not in the library, "" for TMDB's site

	ID       int
	Name     string
	Portrait string
	Jobs     string // "Interprétation · Réalisation"
	Library  []personFilm

	// The edit window: the changes of the user (Custom, the name TMDB
	// gives when changed, the sort name), their revision, and the portraits
	// offered (Portraits nil: the page of TMDB is not saved yet).
	Custom    bool
	TMDBName  string
	SortName  string
	Revision  int
	Portraits *portraitChoice

	// The part asked to TMDB: shown with the rest when already saved,
	// else asked by fiche.js at Later, or shown alone (Online).
	Later  string
	Online bool
	TMDB   *onlineView
}

// portraitChoice is the tab of the portraits TMDB offers for a person.
type portraitChoice struct {
	Default bool // TMDB's own portrait is shown
	Items   []portraitItem
}

type portraitItem struct {
	File, Thumb string
	Selected    bool
}

// onlineView is what TMDB alone knows of a person.
type onlineView struct {
	Message   string
	Note      string
	Born      string
	Died      string
	Place     string
	Biography string
	Others    []suggested // films of TMDB, those of the library first
}

// personFilm is a film of the library in a person's page: the characters
// played, and the jobs (Réalisation, Production…) apart, so that the page
// shows them differently. Acts without a known character: "Interprétation"
// among the jobs.
type personFilm struct {
	Title, Year, Href, Image string
	Characters               []string
	Jobs                     []string
	Tint                     int
}

// personDetails answers fiche.js for the page of a person (GET
// personnes/fiche?reference=<TMDB identifier>): the films of the library
// at once, from the saved details; with en-ligne=1, what TMDB says.
func (r *running) personDetails(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	id, err := strconv.Atoi(q.Get("reference"))
	if err != nil || id <= 0 || id > maxTMDBID {
		r.personFragment(w, http.StatusNotFound, personView{Message: "Personne inconnue."})
		return
	}
	ctx := req.Context()
	everyone := r.people()
	v := personView{ID: id}
	if p := everyone[id]; p != nil {
		v.Name, v.Portrait = p.Name, p.Photo
		var jobs []string
		for _, f := range p.Films {
			pf := personFilm{Title: f.Entry.Title, Href: f.Entry.Href, Tint: teinte(f.Entry.ID)}
			if f.Entry.Year != 0 {
				pf.Year = strconv.Itoa(f.Entry.Year)
			}
			pf.Image = r.Image(ctx, f.Entry)
			for _, role := range f.Roles {
				job := role
				if f.Cast && !isJobGroup(role) {
					job = "Interprétation"
					if role != "Interprétation" {
						pf.Characters = append(pf.Characters, role)
					} else {
						pf.Jobs = append(pf.Jobs, role)
					}
				} else {
					pf.Jobs = append(pf.Jobs, role)
				}
				if !contains(jobs, job) {
					jobs = append(jobs, job)
				}
			}
			v.Library = append(v.Library, pf)
		}
		v.Jobs = strings.Join(jobs, " · ")
	} else if n, photo := r.knownPerson(id); n != "" {
		// Met in a film outside the library.
		v.Name, v.Portrait = n, photo
	}
	if q.Get("en-ligne") == "1" {
		v.Online = true
	}
	// What TMDB says is asked now only when it is already saved, when it is
	// asked alone, or when nothing else names the person; otherwise the page
	// asks it next, without waiting for it to show the films of the library.
	c, saved := r.readPerson(id)
	var tmdbPerson *Person
	if saved {
		tmdbPerson = c.Person
	}
	if (saved && c.fresh(time.Now())) || v.Online || v.Name == "" {
		p, note, err := r.loadPerson(ctx, id)
		if ctx.Err() != nil {
			return
		}
		v.TMDB = r.online(p, note, err, v.Library)
		if p != nil {
			tmdbPerson = p
			if v.Name == "" {
				v.Name = strings.TrimSpace(p.Name)
			}
			if v.Portrait == "" {
				v.Portrait = p.ProfilePath
			}
		}
		if v.Name == "" {
			v.Message = v.TMDB.Message
			v.Settings = errors.Is(err, errRefused) || errors.Is(err, errNoKey)
		}
	} else {
		v.Later = "personnes/fiche?reference=" + strconv.Itoa(id) + "&en-ligne=1"
	}
	// The user's changes go before TMDB's name and portrait.
	custom, revision, _ := r.custom.get(id)
	sp := r.showPerson(id, v.Name, v.Portrait)
	v.Name, v.Portrait, v.Custom, v.TMDBName, v.SortName, v.Revision = sp.Name, sp.Portrait, sp.Custom, sp.TMDBName, sp.SortName, revision
	if tmdbPerson != nil {
		v.Portraits = portraitsOf(tmdbPerson, custom.Portrait)
	}
	// The index follows what was just read.
	r.publishPeople()
	r.personFragment(w, http.StatusOK, v)
}

// portraitsOf lists the portraits TMDB offers for p, TMDB's own first, the
// one chosen marked.
func portraitsOf(p *Person, chosen string) *portraitChoice {
	out := &portraitChoice{Default: chosen == ""}
	seen := map[string]bool{}
	add := func(file string) {
		if file = imagePath(file); file == "" || seen[file] {
			return
		}
		seen[file] = true
		out.Items = append(out.Items, portraitItem{File: file, Thumb: "affiche/w185/" + strings.TrimPrefix(file, "/"), Selected: file == chosen})
	}
	for _, im := range p.Images.Profiles {
		add(im.FilePath)
	}
	return out
}

func isJobGroup(role string) bool {
	for _, g := range crewJobs {
		if g == role {
			return true
		}
	}
	return false
}

// knownPerson finds a person in the credits read so far, of any film.
func (r *running) knownPerson(id int) (name, photo string) {
	r.credits.mu.RLock()
	defer r.credits.mu.RUnlock()
	var who identity
	for _, list := range r.credits.films {
		for _, c := range list {
			if c.Person == id {
				who.add(c)
			}
		}
	}
	return who.name.Name, who.photo.Photo
}

// online is the part of the page that comes from TMDB: its films, those of
// the library not listed above first.
func (r *running) online(p *Person, note string, err error, listed []personFilm) *onlineView {
	if err != nil {
		msg := "Informations TMDB indisponibles : " + err.Error()
		switch {
		case errors.Is(err, errNotFound):
			msg = "Cette personne n’existe pas sur TMDB."
		case errors.Is(err, errNoKey):
			msg = errNoKey.Error()
		}
		return &onlineView{Message: msg}
	}
	o := &onlineView{Note: note, Biography: cleanBiography(p.Biography), Place: strings.TrimSpace(p.Birthplace)}
	o.Born, o.Died = frenchDate(p.Birthday), frenchDate(p.Deathday)
	shown := map[string]bool{}
	for _, f := range listed {
		shown[f.Href] = true
	}
	var all []PersonFilm
	seen := map[int]bool{}
	for _, f := range append(append([]PersonFilm{}, p.Credits.Cast...), p.Credits.Crew...) {
		if !seen[f.ID] {
			seen[f.ID] = true
			all = append(all, f)
		}
	}
	films := make([]tmdbFilm, 0, len(all))
	for _, f := range all {
		films = append(films, tmdbFilm{ID: f.ID, Title: f.Title, Original: f.OriginalTitle, Year: yearOf(f.ReleaseDate)})
	}
	byID, loose := r.library()
	placed := placeAll(byID, loose, films)
	var present, absent []suggested
	for _, f := range all {
		sv := suggested{ID: f.ID, Title: f.Title, Tint: f.ID % 6, Year: yearOf(f.ReleaseDate)}
		if file := strings.TrimPrefix(f.PosterPath, "/"); file != "" {
			sv.Poster = "affiche/w342/" + file
		}
		if e, ok := placed[f.ID]; ok {
			if shown[e.Href] {
				continue
			}
			sv.Present, sv.Href = true, e.Href
			present = append(present, sv)
		} else {
			absent = append(absent, sv)
		}
	}
	o.Others = append(present, absent...)
	return o
}

var frenchMonths = []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}

func frenchDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	day := strconv.Itoa(t.Day())
	if t.Day() == 1 {
		day = "1er"
	}
	return day + " " + frenchMonths[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

func (r *running) personFragment(w http.ResponseWriter, code int, v personView) {
	v.Prefix, _ = r.env.Services.Provider(extension.FilmDetails)
	if pages, ok := r.env.Services.Provider(extension.FilmPages); ok {
		v.Films = pages + "externe/"
	}
	t := personTemplate
	if v.Online {
		t = personTemplate.Lookup("tmdb")
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, v); err != nil {
		http.Error(w, "Fiche TMDB illisible.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(buf.Bytes())
}

// teinte is the jacket tint Films gives the same film.
func teinte(id string) int {
	h := fnv.New32a()
	h.Write([]byte(id))
	return int(h.Sum32() % 6)
}

var fragmentFuncs = template.FuncMap{
	"attribution": func() template.HTML { return attribution },
	"trimSlash":   func(s string) string { return strings.TrimPrefix(s, "/") },
	// lien gives the template "nom" a person and the address of the pages
	// of people.
	"lien": func(p person, pages string) struct {
		Person person
		Pages  string
	} {
		return struct {
			Person person
			Pages  string
		}{p, pages}
	},
}

// personTemplate is the fragment of a person's page. The biography goes to
// the right of the portrait ([data-tmdb-personne-cible="biographie"], kept
// within the portrait's height by the kernel's mosaune-repliable); the edit
// window gets its tabs (place "onglets"); the films of the library and the
// rest of TMDB go below. When TMDB's part comes later, its pieces marked
// data-tmdb-personne-place go to the matching places (fiche.js).
var personTemplate = template.Must(template.New("person").Funcs(fragmentFuncs).Parse(`
{{- define "tmdb-bio"}}{{with .TMDB}}{{if and (not .Message) (or .Born .Place)}}<p class="mosaune-discret">Naissance : {{with .Born}}{{.}}{{end}}{{if and .Born .Place}}, {{end}}{{.Place}}{{with .Died}}. Décès : {{.}}{{end}}.</p>{{end}}{{if not .Message}}{{with .Biography}}<p>{{.}}</p>{{end}}{{end}}{{end}}{{end}}
{{- define "portraits"}}
{{- with .Portraits}}
<form method="post" action="{{$.Prefix}}personnes/portrait" class="mosaune-formulaire">
<input type="hidden" name="reference" value="{{$.ID}}">
<input type="hidden" name="revision" value="{{$.Revision}}">
<div class="mosaune-images" role="radiogroup" aria-label="Portrait">
<label class="mosaune-image-choix mosaune-image-defaut"><input type="radio" name="image" value="defaut"{{if .Default}} checked{{end}}><span>Celui de TMDB</span></label>
{{- range .Items}}
<label class="mosaune-image-choix"><input type="radio" name="image" value="{{.File}}"{{if .Selected}} checked{{end}}><img src="{{$.Prefix}}{{.Thumb}}" alt="Portrait proposé par TMDB" loading="lazy"></label>
{{- end}}
</div>
{{- if not .Items}}
<p class="mosaune-discret">TMDB ne propose pas d’autre portrait pour cette personne.</p>
{{- end}}
<p class="mosaune-fenetre-pied"><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Enregistrer</button></p>
</form>
{{- else}}
<p class="mosaune-discret">Les portraits proposés par TMDB s’afficheront une fois sa fiche chargée.</p>
{{- end}}
{{- end}}
{{- define "tmdb-reste"}}
{{- with .TMDB}}
{{- if .Message}}
<p class="mosaune-discret tmdb-message">{{.Message}}</p>
{{- else}}
{{- with .Note}}
<p class="mosaune-discret tmdb-message">{{.}}</p>
{{- end}}
{{- with .Others}}
<section class="mosaune-section" aria-labelledby="tmdb-filmographie">
<h2 id="tmdb-filmographie">Filmographie sur TMDB</h2>
<ul class="mosaune-rangee mosaune-rangee-affiches">
{{- range .}}
<li class="mosaune-suggestion"{{if .Present}} data-present{{else}} data-absent{{end}}><a class="mosaune-carte" {{if .Present}}href="{{.Href}}"{{else if $.Films}}href="{{$.Films}}{{.ID}}"{{else}}href="https://www.themoviedb.org/movie/{{.ID}}" target="_blank" rel="noopener noreferrer"{{end}}><span class="mosaune-jaquette" data-teinte="{{.Tint}}">{{if .Poster}}<img src="{{$.Prefix}}{{.Poster}}" alt="" width="342" height="513" loading="lazy">{{else}}<span aria-hidden="true">{{.Title}}</span>{{end}}</span><span class="mosaune-carte-titre">{{.Title}}</span>{{with .Year}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}<span class="mosaune-suggestion-etat"{{if .Present}} data-icone="present"{{end}}>{{if .Present}}Dans la bibliothèque{{else}}Pas dans la bibliothèque{{end}}</span></a></li>
{{- end}}
</ul>
</section>
{{- end}}
{{- end}}
{{- end}}
<p class="mosaune-source"><a href="https://www.themoviedb.org/person/{{.ID}}" target="_blank" rel="noopener noreferrer" data-icone="lien">Voir sur TMDB</a></p>
{{attribution}}
{{- end}}
{{- define "tmdb"}}
<div data-tmdb-personne-place="biographie">{{template "tmdb-bio" .}}</div>
<div data-tmdb-personne-place="portraits">{{template "portraits" .}}</div>
{{- template "tmdb-reste" .}}
{{- end}}
{{- if .Message}}
<p class="mosaune-discret tmdb-message">{{.Message}}{{if .Settings}} <a href="{{.Prefix}}">Réglages TMDB</a>{{end}}</p>
{{attribution}}
{{- else}}
{{- with .Portrait}}
<div data-mosaune-place="affiche"><img src="{{$.Prefix}}affiche/h632/{{trimSlash .}}" alt="Portrait de {{$.Name}}" width="342" height="513"></div>
{{- end}}
<div data-mosaune-place="titre">{{.Name}}</div>
{{- if or .Jobs .TMDBName}}
<div data-mosaune-place="sous-titre">{{.Jobs}}{{if and .Jobs .TMDBName}} · {{end}}{{with .TMDBName}}<span class="mosaune-fiche-provenance">Sur TMDB : {{.}}</span>{{end}}</div>
{{- end}}
<ul data-mosaune-place="meta">
{{- if .Library}}<li>{{len .Library}} film{{if gt (len .Library) 1}}s{{end}} dans la bibliothèque</li>{{end}}
</ul>
<div id="personne-biographie" class="mosaune-biographie mosaune-repliable" data-tmdb-personne-cible="biographie">{{if not .Later}}{{template "tmdb-bio" .}}{{end}}</div>
<div data-mosaune-place="onglets">
<section class="mosaune-onglet" id="onglet-personne" data-nom-onglet="Général">
<h3 class="mosaune-onglet-titre">Général</h3>
<form method="post" action="{{.Prefix}}personnes/modifier" class="mosaune-formulaire">
<input type="hidden" name="reference" value="{{.ID}}">
<input type="hidden" name="revision" value="{{.Revision}}">
<input type="hidden" name="nom-initial" value="{{.Name}}">
<p><label for="personne-nom">Nom affiché</label>
<input type="text" id="personne-nom" name="nom" value="{{.Name}}" required maxlength="200" autocomplete="off"></p>
<p><label for="personne-tri">Nom pour le tri</label>
<input type="text" id="personne-tri" name="tri" value="{{.SortName}}" maxlength="200" autocomplete="off" placeholder="Comme le nom" aria-describedby="personne-tri-aide">
<small id="personne-tri-aide" class="mosaune-discret">Par exemple « Diesel, Vin ». Vide : classé à son nom.</small></p>
<p class="mosaune-discret">Sur TMDB : {{if .TMDBName}}{{.TMDBName}}{{else}}{{.Name}}{{end}}. Vos choix passent avant ceux de TMDB, partout où la personne apparaît.</p>
<p class="mosaune-fenetre-pied"><button type="submit" class="mosaune-bouton mosaune-bouton-principal">Enregistrer</button></p>
</form>
{{- if .Custom}}
<form method="post" action="{{.Prefix}}personnes/retablir">
<input type="hidden" name="reference" value="{{.ID}}">
<input type="hidden" name="revision" value="{{.Revision}}">
<p><button type="submit" class="mosaune-bouton">Revenir aux informations de TMDB</button></p>
</form>
{{- end}}
</section>
<section class="mosaune-onglet" id="onglet-portrait" data-nom-onglet="Portrait">
<h3 class="mosaune-onglet-titre">Portrait</h3>
<div data-tmdb-personne-cible="portraits">{{if not .Later}}{{template "portraits" .}}{{else}}<p class="mosaune-discret">Les portraits proposés par TMDB s’afficheront une fois sa fiche chargée.</p>{{end}}</div>
</section>
</div>
<div data-mosaune-place="suite">
<section class="mosaune-section" aria-labelledby="personne-bibliotheque">
<h2 id="personne-bibliotheque">Dans la bibliothèque</h2>
{{- if .Library}}
<ul id="personne-films" class="mosaune-grille">
{{- range .Library}}
<li><a class="mosaune-carte" href="{{.Href}}"><span class="mosaune-jaquette" data-teinte="{{.Tint}}">{{if .Image}}<img src="{{.Image}}" alt="" loading="lazy">{{else}}<span aria-hidden="true">{{.Title}}</span>{{end}}</span><span class="mosaune-carte-sous"><span class="mosaune-carte-titre">{{.Title}}</span>{{with .Year}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}</span>
{{- range .Characters}}<span class="mosaune-invisible">Personnage : </span><span class="mosaune-carte-personnage">{{.}}</span>{{end}}
{{- with .Jobs}}<span class="mosaune-invisible">Fonctions : </span><ul class="mosaune-carte-fonctions">{{range .}}<li>{{.}}</li>{{end}}</ul>{{end}}</a></li>
{{- end}}
</ul>
{{- else}}
<p class="mosaune-discret">Aucun film de la bibliothèque avec cette personne n’est encore connu.</p>
{{- end}}
</section>
{{- if .Later}}
<div data-tmdb-personne-suite data-adresse="{{.Prefix}}{{.Later}}"><span class="mosaune-attente" data-mosaune-attente role="status"><span class="mosaune-invisible">Chargement des informations TMDB…</span></span></div>
{{- else}}
{{- template "tmdb-reste" .}}
{{- end}}
</div>
{{- end}}
`))
