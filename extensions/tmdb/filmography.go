package tmdb

import (
	"context"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"time"

	"mosaune/internal/extension"
)

// maxPersonFilms bounds the films kept for a person, each counted once
// whatever the number of roles: a saved page stays under 150 KiB. Beyond it,
// the films of the library are kept first, then the best known.
const maxPersonFilms = 600

// firstFilms is the number of lines shown before « Afficher davantage ».
const firstFilms = 20

// PersonCredit is a film a person took part in, with everything they did in
// it. TMDB gives one credit for each role and each job.
type PersonCredit struct {
	ID         int      `json:"id"`
	Title      string   `json:"title"`
	Original   string   `json:"original,omitempty"` // when it differs from Title
	Released   string   `json:"date,omitempty"`     // "2001-12-19", "" when unknown
	Poster     string   `json:"poster,omitempty"`
	Cast       bool     `json:"cast,omitempty"`
	Characters []string `json:"characters,omitempty"`
	Jobs       []string `json:"jobs,omitempty"` // among the groups of crewJobs

	popularity float64 // only to choose the films kept
}

// roles are the characters and jobs, as the credits of the library say them.
func (c PersonCredit) roles() []string {
	var out []string
	if c.Cast {
		if out = append(out, c.Characters...); len(out) == 0 {
			out = append(out, castRole)
		}
	}
	return append(out, c.Jobs...)
}

const castRole = "Interprétation"

// roleGroups are the kinds of participation, in the order of the filter.
var roleGroups = []string{castRole, "Réalisation", "Scénario", "Production"}

// gatherFilms groups the credits of a person by film.
func gatherFilms(cast, crew []PersonFilm) []PersonCredit {
	var out []PersonCredit
	at := map[int]int{}
	film := func(f PersonFilm) *PersonCredit {
		title := strings.TrimSpace(f.Title)
		if f.ID <= 0 || f.ID > maxTMDBID || title == "" {
			return nil
		}
		i, ok := at[f.ID]
		if !ok {
			i = len(out)
			at[f.ID] = i
			c := PersonCredit{ID: f.ID, Title: title}
			if o := strings.TrimSpace(f.OriginalTitle); o != title {
				c.Original = o
			}
			out = append(out, c)
		}
		c := &out[i]
		if c.Released == "" {
			c.Released = releaseDate(f.ReleaseDate)
		}
		if c.Poster == "" {
			c.Poster = imagePath(f.PosterPath)
		}
		c.popularity = max(c.popularity, f.Popularity)
		return c
	}
	for _, f := range cast {
		if c := film(f); c != nil {
			c.Cast = true
			if role := strings.TrimSpace(f.Character); role != "" && !contains(c.Characters, role) {
				c.Characters = append(c.Characters, role)
			}
		}
	}
	for _, f := range crew {
		job := crewJobs[f.Job]
		if job == "" {
			continue
		}
		if c := film(f); c != nil && !contains(c.Jobs, job) {
			c.Jobs = append(c.Jobs, job)
		}
	}
	return out
}

// releaseDate keeps a complete and possible date.
func releaseDate(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Year() < 1870 || t.Year() > 2200 {
		return ""
	}
	return s
}

// limitFilms keeps at most limit films, those of the library first, then the
// best known. FilmsTotal says how many there were.
func (p *Person) limitFilms(limit int, owned func(id int) bool) {
	p.FilmsTotal = len(p.Films)
	if len(p.Films) <= limit {
		return
	}
	sort.SliceStable(p.Films, func(i, j int) bool {
		a, b := p.Films[i], p.Films[j]
		if x, y := owned(a.ID), owned(b.ID); x != y {
			return x
		}
		return a.popularity > b.popularity
	})
	p.Films = append([]PersonCredit(nil), p.Films[:limit]...)
}

// formerFilms gives a page saved before format 3 the films of the current
// one. Its lists were cut at 40 films each: the real number is not known.
func (p *Person) formerFilms() {
	const cut = 40
	p.Films = gatherFilms(p.Credits.Cast, p.Credits.Crew)
	p.FilmsTotal = len(p.Films)
	if len(p.Credits.Cast) >= cut || len(p.Credits.Crew) >= cut {
		p.FilmsTotal = unknownTotal
	}
	p.Credits.Cast, p.Credits.Crew = nil, nil
}

const unknownTotal = -1

// place finds the films of p that are in the library: confirmed matches,
// then a single film of the same title and year.
func (p *Person) place(byID map[int]extension.Entry, loose []extension.Entry) map[int]extension.Entry {
	films := make([]tmdbFilm, len(p.Films))
	for i, f := range p.Films {
		films[i] = tmdbFilm{ID: f.ID, Title: f.Title, Original: f.Original, Year: yearOf(f.Released)}
	}
	return placeAll(byID, loose, films)
}

// addCredits completes the films of the library with what TMDB says of p:
// the saved details of a film keep only the first names of its cast. Only
// confirmed matches count, as for the details.
func (l *personInLibrary) addCredits(p *Person, byID map[int]extension.Entry) {
	known := map[int]bool{}
	for _, f := range l.Films {
		known[f.TMDB] = true
	}
	added := false
	for _, f := range p.Films {
		if e, ok := byID[f.ID]; ok && !known[f.ID] {
			l.Films = append(l.Films, libraryFilm{TMDB: f.ID, Entry: e, Roles: f.roles(), Cast: f.Cast})
			added = true
		}
	}
	if added {
		l.sort()
	}
}

// filmography is the chronological list of a person's page. Sorting and
// filtering are done in the page (fiche.js).
type filmography struct {
	Films []filmLine
	Roles []roleCount // for the filter; nil when there is only one kind
	// Mixed: some films are in the library and others are not.
	Mixed bool
	// Limit: TMDB knows Total films, only the best known are listed; Partial:
	// some may be missing, the number is not known.
	Total   int
	Limit   bool
	Partial bool
}

type roleCount struct {
	Name  string
	Count int
}

type filmLine struct {
	ID         int
	Title      string
	Href       string // the film's page in the library, "" when it is not there
	Image      string
	Tint       int
	Date       string // "2001-12-19", "2001", or "" when unknown: the order
	Year       string
	Repeated   bool   // same year as the line above
	Upcoming   string // "À venir · 14 avril 2027"
	Characters []string
	Jobs       []string
	Groups     string // "Interprétation|Réalisation"
	Hidden     bool   // after the first lines
}

// filmographyOf lists the films TMDB gives for p with those of the library,
// the most recent first. What the user chose for a film of the library, its
// title, year and poster, goes before what TMDB says.
func (r *running) filmographyOf(ctx context.Context, p *Person, lib []libraryFilm, byID map[int]extension.Entry, loose []extension.Entry) *filmography {
	placed := p.place(byID, loose)
	today := r.env.Zone.Now().Format(time.DateOnly)
	o := &filmography{Total: p.FilmsTotal, Limit: p.FilmsTotal > len(p.Films), Partial: p.FilmsTotal == unknownTotal}
	count := map[string]int{}
	add := func(l filmLine, date string, e *extension.Entry, roles []string, cast bool) {
		if e != nil {
			l.Title, l.Href, l.Tint = e.Title, e.Href, teinte(e.ID)
			if image := r.Image(ctx, *e); image != "" {
				l.Image = image
			}
			if year := strconv.Itoa(e.Year); e.Year != 0 && !strings.HasPrefix(date, year) {
				date = year
			} else if e.Year == 0 && e.YearChosen {
				date = ""
			}
		}
		if l.Date = date; date != "" {
			l.Year = date[:4]
		}
		if e == nil && date > today {
			l.Upcoming = "À venir · " + frenchDate(date)
		}
		l.Characters, l.Jobs = splitRoles(roles, cast)
		var groups []string
		for _, g := range roleGroups {
			if (g == castRole && cast) || contains(l.Jobs, g) {
				groups = append(groups, g)
				count[g]++
			}
		}
		l.Groups = strings.Join(groups, "|")
		o.Films = append(o.Films, l)
	}
	listed := map[string]bool{}
	present := 0
	for _, f := range p.Films {
		l := filmLine{ID: f.ID, Title: f.Title, Tint: f.ID % 6}
		if file := strings.TrimPrefix(f.Poster, "/"); file != "" {
			l.Image = prefix + "affiche/w92/" + file
		}
		var in *extension.Entry
		if e, ok := placed[f.ID]; ok {
			in = &e
			listed[e.Ref] = true
			present++
		}
		add(l, f.Released, in, f.roles(), f.Cast)
	}
	// A film of the library TMDB does not list for this person, or left out
	// of a page saved earlier.
	for _, f := range lib {
		if !listed[f.Entry.Ref] {
			present++
			add(filmLine{ID: f.TMDB}, releaseDate(r.credits.released(f.TMDB)), &f.Entry, f.Roles, f.Cast)
		}
	}
	o.Mixed = present > 0 && present < len(o.Films)
	if len(count) > 1 {
		for _, g := range roleGroups {
			if count[g] > 0 {
				o.Roles = append(o.Roles, roleCount{g, count[g]})
			}
		}
	}
	sort.SliceStable(o.Films, func(i, j int) bool {
		a, b := o.Films[i], o.Films[j]
		if a.Date != b.Date {
			return a.Date > b.Date // "" last
		}
		return extension.Fold(a.Title) < extension.Fold(b.Title)
	})
	for i := range o.Films {
		o.Films[i].Repeated = i > 0 && o.Films[i].Year == o.Films[i-1].Year
		o.Films[i].Hidden = i >= firstFilms
	}
	return o
}

// splitRoles sets the characters played apart from the jobs. A part played
// without a known character is told by castRole, among the jobs.
func splitRoles(roles []string, cast bool) (characters, jobs []string) {
	for _, role := range roles {
		if cast && role != castRole && !isJobGroup(role) {
			characters = append(characters, role)
		} else {
			jobs = append(jobs, role)
		}
	}
	return characters, jobs
}

// peopleState changes when the people of the library may have: another film
// matched or gone, other credits read, another page for them. The changes of
// the user are not part of it: each publishes by itself.
func (r *running) peopleState(byID map[int]extension.Entry) uint64 {
	h := fnv.New64a()
	h.Write([]byte(r.personPages()))
	state := h.Sum64() + r.credits.version()*0x9e3779b97f4a7c15
	for id := range byID {
		x := uint64(id) * 0xbf58476d1ce4e5b9 // in any order: added, once mixed
		x ^= x >> 31
		state += x * 0x94d049bb133111eb
	}
	return state
}
