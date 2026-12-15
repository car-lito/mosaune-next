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
	Person int
	Name   string
	Photo  string // TMDB image name, "" without
	Role   string // the character played, or the group of the job (Réalisation…)
	Cast   bool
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
}

func (s *creditStore) current(film int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.checked[film]
}

func (s *creditStore) markCurrent(film int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checked == nil {
		s.checked = map[int]bool{}
	}
	s.checked[film] = true
}

// remember keeps the credits of d. People without identifier (details of the
// former format) are left out.
func (s *creditStore) remember(d *Details) {
	if d == nil || d.ID <= 0 {
		return
	}
	list := []credit{}
	for _, p := range d.Credits.Cast {
		if p.ID > 0 && strings.TrimSpace(p.Name) != "" {
			list = append(list, credit{Person: p.ID, Name: p.Name, Photo: p.ProfilePath, Role: strings.TrimSpace(p.Character), Cast: true})
		}
	}
	for _, p := range d.Credits.Crew {
		if g := crewJobs[p.Job]; p.ID > 0 && g != "" && strings.TrimSpace(p.Name) != "" {
			list = append(list, credit{Person: p.ID, Name: p.Name, Photo: p.ProfilePath, Role: g})
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.films == nil {
		s.films = map[int][]credit{}
	}
	s.films[d.ID] = list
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
	for film, e := range byID {
		for _, c := range r.creditsOf(film) {
			p := out[c.Person]
			if p == nil {
				p = &personInLibrary{Name: c.Name}
				out[c.Person] = p
			}
			if p.Photo == "" {
				p.Photo = c.Photo
			}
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
	for _, p := range out {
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
			items = append(items, extension.Item{ID: "p" + strconv.Itoa(id), Kind: extension.KindActor, Title: p.Name, Page: pages + strconv.Itoa(id)})
			if p.Photo != "" {
				portraits[id] = p.Photo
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
)

type cachedPerson struct {
	Format  int       `json:"format"`
	Fetched time.Time `json:"fetched"`
	Person  *Person   `json:"person"`
}

func personName(id int) string { return "p" + strconv.Itoa(id) + ".json" }

func (r *running) readPerson(id int) (cachedPerson, bool) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, peopleDir, personName(id)))
	if err != nil {
		return cachedPerson{}, false
	}
	var c cachedPerson
	if json.Unmarshal(raw, &c) != nil || c.Format != 1 || c.Person == nil || c.Person.ID != id {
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
	if ok && now.Sub(saved.Fetched) < personTTL {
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
		if raw, jerr := json.Marshal(cachedPerson{Format: 1, Fetched: now.UTC(), Person: &fetched}); jerr == nil {
			accepted = r.saveCache(s.rev, peopleDir, personName(id), raw)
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
		return saved.Person, "Fiche enregistrée le " + saved.Fetched.Local().Format("02/01/2006") + " ; mise à jour impossible : " + err.Error(), nil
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

	// The part asked to TMDB: shown with the rest when already saved,
	// else asked by fiche.js at Later, or shown alone (Online).
	Later  string
	Online bool
	TMDB   *onlineView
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

// personFilm is a film of the library in a person's page.
type personFilm struct {
	Title, Year, Href, Image, Roles string
	Tint                            int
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
			pf := personFilm{Title: f.Entry.Title, Href: f.Entry.Href, Roles: strings.Join(f.Roles, " · "), Tint: teinte(f.Entry.ID)}
			if f.Entry.Year != 0 {
				pf.Year = strconv.Itoa(f.Entry.Year)
			}
			pf.Image = r.Image(ctx, f.Entry)
			v.Library = append(v.Library, pf)
			for _, role := range f.Roles {
				job := role
				if f.Cast && !isJobGroup(role) {
					job = "Interprétation"
				}
				if !contains(jobs, job) {
					jobs = append(jobs, job)
				}
			}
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
	if (saved && time.Since(c.Fetched) < personTTL) || v.Online || v.Name == "" {
		p, note, err := r.loadPerson(ctx, id)
		if ctx.Err() != nil {
			return
		}
		v.TMDB = r.online(p, note, err, v.Library)
		if p != nil {
			if v.Name == "" {
				v.Name = p.Name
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
	// The index follows what was just read.
	r.publishPeople()
	r.personFragment(w, http.StatusOK, v)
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
	for _, list := range r.credits.films {
		for _, c := range list {
			if c.Person == id {
				if photo == "" {
					photo = c.Photo
				}
				name = c.Name
				if photo != "" {
					return name, photo
				}
			}
		}
	}
	return name, photo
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
	o := &onlineView{Note: note, Biography: strings.TrimSpace(p.Biography), Place: strings.TrimSpace(p.Birthplace)}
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

// The fragment fills the slots of Films' person page, like the film
// fragment (extension.FilmDetails). The part from TMDB ("tmdb") is the last
// block of the page: when it comes after the rest, nothing above it moves.
var personTemplate = template.Must(template.New("person").Funcs(fragmentFuncs).Parse(`
{{- define "tmdb"}}
{{- with .TMDB}}
{{- if .Message}}
<p class="mosaune-discret tmdb-message">{{.Message}}</p>
{{- else}}
{{- with .Note}}
<p class="mosaune-discret tmdb-message">{{.}}</p>
{{- end}}
{{- if or .Born .Place .Biography}}
<section class="mosaune-section" aria-labelledby="tmdb-biographie">
<h2 id="tmdb-biographie">Biographie</h2>
{{- if or .Born .Place}}
<p class="mosaune-discret">Naissance : {{with .Born}}{{.}}{{end}}{{if and .Born .Place}}, {{end}}{{.Place}}{{with .Died}}. Décès : {{.}}{{end}}.</p>
{{- end}}
{{- with .Biography}}
<p class="mosaune-resume">{{.}}</p>
{{- end}}
</section>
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
{{- if .Message}}
<p class="mosaune-discret tmdb-message">{{.Message}}{{if .Settings}} <a href="{{.Prefix}}">Réglages TMDB</a>{{end}}</p>
{{attribution}}
{{- else}}
{{- with .Portrait}}
<div data-mosaune-place="affiche"><img src="{{$.Prefix}}affiche/h632/{{trimSlash .}}" alt="Portrait de {{$.Name}}" width="342" height="513"></div>
{{- end}}
<div data-mosaune-place="titre">{{.Name}}</div>
{{- with .Jobs}}
<div data-mosaune-place="sous-titre">{{.}}</div>
{{- end}}
<ul data-mosaune-place="meta">
{{- if .Library}}<li>{{len .Library}} film{{if gt (len .Library) 1}}s{{end}} dans la bibliothèque</li>{{end}}
</ul>
<div data-mosaune-place="suite">
<section class="mosaune-section" aria-labelledby="personne-bibliotheque">
<h2 id="personne-bibliotheque">Dans la bibliothèque</h2>
{{- if .Library}}
<ul id="personne-films" class="mosaune-grille">
{{- range .Library}}
<li><a class="mosaune-carte" href="{{.Href}}"><span class="mosaune-jaquette" data-teinte="{{.Tint}}">{{if .Image}}<img src="{{.Image}}" alt="" loading="lazy">{{else}}<span aria-hidden="true">{{.Title}}</span>{{end}}</span><span class="mosaune-carte-titre">{{.Title}}</span>{{with .Year}}<span class="mosaune-carte-annee">{{.}}</span>{{end}}<span class="mosaune-carte-role">{{.Roles}}</span></a></li>
{{- end}}
</ul>
{{- else}}
<p class="mosaune-discret">Aucun film de la bibliothèque avec cette personne n’est encore connu.</p>
{{- end}}
</section>
{{- if .Later}}
<div data-tmdb-personne-suite data-adresse="{{.Prefix}}{{.Later}}"><span class="mosaune-attente" data-mosaune-attente role="status"><span class="mosaune-invisible">Chargement des informations TMDB…</span></span></div>
{{- else}}
{{- template "tmdb" .}}
{{- end}}
</div>
{{- end}}
`))
