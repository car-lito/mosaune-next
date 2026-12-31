package tmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"hash/fnv"
	"html/template"
	"io"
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
	// changes counts the changes of films, for peopleState.
	changes uint64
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
		s.changes++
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
		s.changes++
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

func (s *creditStore) version() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.changes
}

func (s *creditStore) released(film int) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.facts[film].Released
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
	TMDB  int
	Entry extension.Entry
	participation
}

// personInLibrary is what the library tells of a person.
type personInLibrary struct {
	Name, Photo string
	Films       []libraryFilm
	Acts        bool // plays in at least one film of the library
}

// sort puts the most recent films first.
func (p *personInLibrary) sort() {
	sort.SliceStable(p.Films, func(i, j int) bool {
		a, b := p.Films[i].Entry, p.Films[j].Entry
		if a.Year != b.Year {
			return a.Year > b.Year
		}
		return a.Title < b.Title
	})
}

// people gathers, from the films of the library with a confirmed match, the
// people of their credits. A film matched only by title and year is left
// out, as everywhere a page could otherwise be given to the wrong film.
func (r *running) people() map[int]*personInLibrary {
	byID, _ := r.library()
	return r.gather(byID, 0)
}

// gather is people for one person, or everyone with 0: the page of a person
// does not pay for the thousands of others.
func (r *running) gather(byID map[int]extension.Entry, only int) map[int]*personInLibrary {
	out := map[int]*personInLibrary{}
	who := map[int]*identity{}
	for film, e := range byID {
		for _, c := range r.creditsOf(film) {
			if only != 0 && c.Person != only {
				continue
			}
			p := out[c.Person]
			if p == nil {
				p = &personInLibrary{}
				out[c.Person], who[c.Person] = p, &identity{}
			}
			who[c.Person].add(c)
			// The credits of a film follow each other.
			if n := len(p.Films); n == 0 || p.Films[n-1].TMDB != film {
				p.Films = append(p.Films, libraryFilm{TMDB: film, Entry: e})
			}
			f := &p.Films[len(p.Films)-1]
			switch {
			case !c.Cast:
				f.add(participation{Jobs: []string{c.Role}})
			case c.Role == "":
				f.Cast, p.Acts = true, true
			default:
				f.add(participation{Cast: true, Characters: []string{c.Role}})
				p.Acts = true
			}
		}
	}
	for id, p := range out {
		p.Name, p.Photo = who[id].name.Name, who[id].photo.Photo
		p.sort()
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
	state     uint64         // peopleState of what was published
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
	byID, _ := r.library()
	// Read before the credits: a change meanwhile is published again.
	r.pub.state = r.peopleState(byID)
	var items []extension.Item
	portraits := map[int]string{}
	if pages != "" {
		for id, p := range r.gather(byID, 0) {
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

// followPeople publishes the actors again only if the library or the credits
// changed since the last time.
func (r *running) followPeople(byID map[int]extension.Entry) {
	r.pub.mu.Lock()
	same := r.pub.state == r.peopleState(byID)
	r.pub.mu.Unlock()
	if !same {
		r.publishPeople()
	}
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
	// personFormat 2 keeps the portraits TMDB offers (0.14.0); 3 keeps every
	// film once with all the roles (0.16.0). A page of a former format is
	// still shown, and asked again as soon as TMDB can be.
	personFormat = 3
)

type cachedPerson struct {
	Format  int       `json:"format"`
	Fetched time.Time `json:"fetched"`
	Person  *Person   `json:"person"`
}

// fresh: of the current format, with the best known films, and recent.
func (c cachedPerson) fresh(now time.Time) bool {
	return c.Format == personFormat && c.Person.Known != nil && now.Sub(c.Fetched) < personTTL
}

func personName(id int) string { return "p" + strconv.Itoa(id) + ".json" }

func (r *running) readPerson(id int) (cachedPerson, bool) {
	file, err := os.Open(filepath.Join(r.env.Data, peopleDir, personName(id)))
	if err != nil {
		return cachedPerson{}, false
	}
	defer file.Close()
	// Never larger than the answer it comes from.
	raw, err := io.ReadAll(io.LimitReader(file, maxJSON+1))
	if err != nil || len(raw) > maxJSON {
		return cachedPerson{}, false
	}
	var c cachedPerson
	if json.Unmarshal(raw, &c) != nil || c.Format < 1 || c.Format > personFormat || c.Person == nil || c.Person.ID != id {
		return cachedPerson{}, false
	}
	if c.Format < 3 {
		c.Person.formerFilms()
	} else {
		c.Person.checkFilms()
	}
	c.Person.ProfilePath = imagePath(c.Person.ProfilePath)
	return c, true
}

// loadPerson returns what TMDB says of a person, from the cache while fresh;
// an older answer, with a note, when TMDB cannot be asked. Same rules as
// load for the key.
func (r *running) loadPerson(ctx context.Context, id int) (*Person, string, error) {
	saved, ok := r.readPerson(id)
	return r.loadPersonFrom(ctx, id, saved, ok)
}

// loadPersonFrom is loadPerson with the saved page already read; ok: there is
// one.
func (r *running) loadPersonFrom(ctx context.Context, id int, saved cachedPerson, ok bool) (*Person, string, error) {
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
		fetched.rankKnown(r.env.Zone.In(now).Format(time.DateOnly), r.releaseOf)
		if len(fetched.Films) > maxPersonFilms {
			byID, loose := r.library()
			owned := r.place(&fetched, byID, loose)
			fetched.limitFilms(maxPersonFilms, func(id int) bool { _, ok := owned[id]; return ok })
		}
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
	Known    []personFilm // outside the library, after it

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
	Films     *filmography
}

// personFilm is a card of « Films connus » in a person's page, of the
// library (Href) or not: the characters
// played, and the jobs (Réalisation, Production…) apart, so that the page
// shows them differently. Acts without a known character: "Interprétation"
// among the jobs.
type personFilm struct {
	ID                       int // on TMDB, outside the library
	Title, Year, Href, Image string
	Upcoming                 bool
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
	byID, loose := r.library()
	v := personView{ID: id}
	inLibrary := r.gather(byID, id)[id]
	if inLibrary != nil {
		v.Name, v.Portrait = inLibrary.Name, inLibrary.Photo
	} else {
		inLibrary = &personInLibrary{}
		// Perhaps met in a film outside the library.
		v.Name, v.Portrait = r.knownPerson(id)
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
		p, note, err := r.loadPersonFrom(ctx, id, c, saved)
		if ctx.Err() != nil {
			return
		}
		if !saved || !c.fresh(time.Now()) {
			// The library may have changed while TMDB answered.
			byID, loose = r.library()
			if inLibrary = r.gather(byID, id)[id]; inLibrary == nil {
				inLibrary = &personInLibrary{}
			}
		}
		v.TMDB = r.online(p, note, err)
		if p != nil {
			tmdbPerson = p
			placed := r.place(p, byID, loose)
			inLibrary.addCredits(p, placed)
			v.TMDB.Films = r.filmographyOf(p, inLibrary.Films, placed)
			v.Known = r.knownCards(p, placed, len(inLibrary.Films))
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
	v.Library, v.Jobs = r.libraryFilms(ctx, inLibrary.Films)
	// The user's changes go before TMDB's name and portrait.
	custom, revision, _ := r.custom.get(id)
	sp := r.showPerson(id, v.Name, v.Portrait)
	v.Name, v.Portrait, v.Custom, v.TMDBName, v.SortName, v.Revision = sp.Name, sp.Portrait, sp.Custom, sp.TMDBName, sp.SortName, revision
	if tmdbPerson != nil {
		v.Portraits = portraitsOf(tmdbPerson, custom.Portrait)
	}
	// The index follows what was just read.
	r.followPeople(byID)
	r.personFragment(w, http.StatusOK, v)
}

// libraryFilms are the films of the library as the page shows them, and the
// kinds of participation in them.
func (r *running) libraryFilms(ctx context.Context, films []libraryFilm) ([]personFilm, string) {
	var out []personFilm
	var all participation
	for _, f := range films {
		pf := personFilm{Title: f.Entry.Title, Href: f.Entry.Href, Tint: teinte(f.Entry.ID), Image: r.Image(ctx, f.Entry)}
		if f.Entry.Year != 0 {
			pf.Year = strconv.Itoa(f.Entry.Year)
		}
		pf.Characters, pf.Jobs = f.shown()
		all.add(participation{Cast: f.Cast, Jobs: f.Jobs})
		out = append(out, pf)
	}
	return out, strings.Join(all.groups(), " · ")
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

// Portraits implements extension.Portraitist, from the credits read so far:
// one pass over them, however many people are asked.
func (r *running) Portraits(ctx context.Context, people []string) map[string]string {
	who := make(map[int]*identity, len(people))
	for _, p := range people {
		if id, err := strconv.Atoi(p); err == nil && id > 0 {
			who[id] = &identity{}
		}
	}
	if len(who) == 0 || ctx.Err() != nil {
		return nil
	}
	r.credits.mu.RLock()
	for _, list := range r.credits.films {
		for _, c := range list {
			if w := who[c.Person]; w != nil {
				w.add(c)
			}
		}
	}
	r.credits.mu.RUnlock()
	out := make(map[string]string, len(who))
	for id, w := range who {
		if file := strings.TrimPrefix(imagePath(r.showPerson(id, "", w.photo.Photo).Portrait), "/"); file != "" {
			out[strconv.Itoa(id)] = prefix + "affiche/w185/" + file
		}
	}
	return out
}

// online is the part of the page that comes from TMDB, without the films.
func (r *running) online(p *Person, note string, err error) *onlineView {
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
{{- with .Films}}{{if .Count}}
<section class="mosaune-section" aria-labelledby="tmdb-filmographie" data-tmdb-filmographie>
<div class="mosaune-chronologie-tete">
<h2 id="tmdb-filmographie">Filmographie <small class="mosaune-chronologie-compte" role="status" data-tmdb-compte>{{.Count}} film{{if gt .Count 1}}s{{end}}</small></h2>
{{- if gt .Count 1}}
<div class="mosaune-chronologie-commandes">
<button type="button" class="mosaune-bouton" data-tmdb-tri title="Inverser l’ordre"><span aria-hidden="true">↓</span> <span>Plus récents</span></button>
{{- if or .Roles .Mixed}}
<button type="button" class="mosaune-bouton" data-tmdb-filtrer data-icone="filtre" aria-expanded="false" aria-controls="tmdb-filtres">Filtrer</button>
{{- end}}
</div>
{{- if or .Roles .Mixed}}
<div class="mosaune-chronologie-filtres" id="tmdb-filtres" role="group" aria-label="Filtres de la filmographie" hidden>
{{- if .Roles}}
<select data-mosaune-deroulant data-tmdb-fonction aria-label="Participation">
<option value="">Toutes les participations</option>
{{- range .Roles}}
<option value="{{.Name}}" data-nombre="{{.Count}}">{{.Name}} ({{.Count}})</option>
{{- end}}
</select>
{{- end}}
{{- if .Mixed}}
<button type="button" class="mosaune-bouton" data-tmdb-presents data-icone="present" aria-pressed="false">Dans ma bibliothèque</button>
{{- end}}
</div>
{{- end}}
{{- end}}
</div>
<ul class="mosaune-chronologie">
{{- range .Years}}
<li{{if .Hidden}} hidden{{end}}><span class="mosaune-chronologie-annee">{{if .Year}}{{.Year}}{{else}}<span aria-hidden="true">—</span><span class="mosaune-invisible">Date inconnue</span>{{end}}</span><ul>
{{- range $l := .Films}}
<li data-date="{{.Date}}" data-fonctions="{{.Groups}}"{{if .Href}} data-present{{end}}{{if .Hidden}} hidden{{end}}><a class="mosaune-chronologie-ligne" {{if .Href}}href="{{.Href}}"{{else if $.Films}}href="{{$.Films}}{{.ID}}"{{else}}href="https://www.themoviedb.org/movie/{{.ID}}" target="_blank" rel="noopener noreferrer"{{end}}><span class="mosaune-chronologie-titre">{{.Title}}{{if .Href}}{{template "coche"}}{{end}}</span> <span class="mosaune-chronologie-role">{{range $i, $c := .Characters}}{{if $i}} / {{end}}{{$c}}{{end}}{{range $i, $j := .Jobs}}{{if or $i $l.Characters}} · {{end}}{{$j}}{{end}}{{with .Upcoming}} · {{.}}{{end}}</span></a></li>
{{- end}}
</ul></li>
{{- end}}
</ul>
<p class="mosaune-discret" data-tmdb-aucun hidden>Aucun film avec ces réglages.</p>
<p class="mosaune-suite" data-tmdb-plus{{if le .Count 30}} hidden{{end}}><button type="button" class="mosaune-bouton">Afficher davantage</button></p>
{{- if .Limit}}
<p class="mosaune-discret">Les {{.Count}} films les plus connus sur {{.Total}}, ceux de la bibliothèque d’abord.</p>
{{- else if .Partial}}
<p class="mosaune-discret">Filmographie incomplète, complétée à la prochaine réponse de TMDB.</p>
{{- end}}
</section>
{{- end}}{{- end}}
{{- end}}
{{- end}}
<p class="mosaune-source"><a href="https://www.themoviedb.org/person/{{.ID}}" target="_blank" rel="noopener noreferrer" data-icone="lien">Voir sur TMDB</a></p>
{{attribution}}
{{- end}}
{{- define "fonctions"}}{{.Jobs}}{{if and .Jobs .TMDBName}} · {{end}}{{end}}
{{- define "compte"}}{{with .Library}}{{len .}} film{{if gt (len .) 1}}s{{end}} dans la bibliothèque{{end}}{{end}}
{{- define "coche"}} <span class="mosaune-present" data-icone="present" role="img" aria-label="Dans la bibliothèque" title="Dans la bibliothèque"></span>{{end}}
{{- define "carte"}}<span class="mosaune-jaquette" data-teinte="{{.Tint}}">{{if .Image}}<img src="{{.Image}}" alt="" loading="lazy">{{else}}<span aria-hidden="true">{{.Title}}</span>{{end}}</span><span class="mosaune-carte-sous"><span class="mosaune-carte-titre">{{.Title}}{{if .Href}}{{template "coche"}}{{end}}</span>{{with .Year}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}</span>
{{- range .Characters}}<span class="mosaune-invisible">Personnage : </span><span class="mosaune-carte-personnage">{{.}}</span>{{end}}
{{- with .Jobs}}<span class="mosaune-invisible">Fonctions : </span><ul class="mosaune-carte-fonctions">{{range .}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{- if .Upcoming}}<span class="mosaune-suggestion-etat">À venir</span>{{end}}{{end}}
{{- define "bibliotheque"}}
{{- if or .Library .Known}}
<ul id="personne-films" class="mosaune-rangee mosaune-rangee-affiches">
{{- range .Library}}
<li class="mosaune-suggestion"><a class="mosaune-carte" href="{{.Href}}">{{template "carte" .}}</a></li>
{{- end}}
{{- range .Known}}
<li class="mosaune-suggestion"><a class="mosaune-carte" {{if $.Films}}href="{{$.Films}}{{.ID}}"{{else}}href="https://www.themoviedb.org/movie/{{.ID}}" target="_blank" rel="noopener noreferrer"{{end}}>{{template "carte" .}}</a></li>
{{- end}}
</ul>
{{- else}}
<p class="mosaune-discret">Aucun film de la bibliothèque avec cette personne n’est encore connu.</p>
{{- end}}
{{- end}}
{{- define "tmdb"}}
<div data-tmdb-personne-place="biographie">{{template "tmdb-bio" .}}</div>
<div data-tmdb-personne-place="portraits">{{template "portraits" .}}</div>
{{- if not .TMDB.Message}}
<div data-tmdb-personne-place="fonctions">{{template "fonctions" .}}</div>
<div data-tmdb-personne-place="compte">{{template "compte" .}}</div>
<div data-tmdb-personne-place="bibliotheque">{{template "bibliotheque" .}}</div>
{{- end}}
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
{{- if or .Jobs .TMDBName .Later}}
<div data-mosaune-place="sous-titre"><span data-tmdb-personne-cible="fonctions">{{template "fonctions" .}}</span>{{with .TMDBName}}<span class="mosaune-fiche-provenance">Sur TMDB : {{.}}</span>{{end}}</div>
{{- end}}
<ul data-mosaune-place="meta">
{{- if or .Library .Later}}<li data-tmdb-personne-cible="compte"{{if not .Library}} hidden{{end}}>{{template "compte" .}}</li>{{end}}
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
<h2 id="personne-bibliotheque">Films connus</h2>
<div data-tmdb-personne-cible="bibliotheque">{{template "bibliotheque" .}}</div>
</section>
{{- if .Later}}
<div data-tmdb-personne-suite data-adresse="{{.Prefix}}{{.Later}}"><span class="mosaune-attente" data-mosaune-attente role="status"><span class="mosaune-invisible">Chargement des informations TMDB…</span></span></div>
{{- else}}
{{- template "tmdb-reste" .}}
{{- end}}
</div>
{{- end}}
`))
