package tmdb

import (
	"hash/fnv"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"mosaune/internal/extension"
)

// maxPersonFilms bounds the films kept for a person, each counted once
// whatever the number of roles: about 120 KiB for a saved page of synthetic
// films (an estimate, not a limit). Beyond it, the films of the library are
// kept first, then the best known.
const maxPersonFilms = 600

// firstFilms is the number of lines shown before « Afficher davantage ».
const firstFilms = 30

// knownFilms is the number of cards of « Films connus »: more only when the
// library has more films of the person. As many are saved: a film of the
// library takes the place of at most one of them.
const knownFilms = 20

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

	// Only to rank the films when TMDB answers: not saved.
	votes      int
	popularity float64
}

func (c PersonCredit) part() participation {
	return participation{Cast: c.Cast, Characters: slices.Clone(c.Characters), Jobs: slices.Clone(c.Jobs)}
}

// participation is what a person did in a film: the characters played (Cast
// without any: a part whose name is not known) and the jobs.
type participation struct {
	Cast       bool
	Characters []string
	Jobs       []string // among roleGroups, without castRole
}

// add merges o, each character and job once.
func (p *participation) add(o participation) {
	p.Cast = p.Cast || o.Cast
	for _, c := range o.Characters {
		p.Characters = addCharacter(p.Characters, c)
	}
	for _, j := range o.Jobs {
		if !contains(p.Jobs, j) {
			p.Jobs = append(p.Jobs, j)
		}
	}
}

// addCharacter adds a character once, whatever its capitals: the first
// spelling stays.
func addCharacter(list []string, name string) []string {
	if name == "" || slices.ContainsFunc(list, func(k string) bool { return strings.EqualFold(k, name) }) {
		return list
	}
	return append(list, name)
}

// groups are the kinds of participation, in the order of roleGroups.
func (p participation) groups() []string {
	var out []string
	for _, g := range roleGroups {
		if (g == castRole && p.Cast) || (g != castRole && contains(p.Jobs, g)) {
			out = append(out, g)
		}
	}
	return out
}

// shown sets the characters apart from the jobs. A part without a known
// character is told by castRole, among the jobs.
func (p participation) shown() (characters, jobs []string) {
	jobs = p.groups()
	if p.Cast && len(p.Characters) > 0 {
		return p.Characters, jobs[1:]
	}
	return nil, jobs
}

// checkFilms checks the films read from a saved page, which may have been
// damaged or changed: what gatherFilms and limitFilms would not have written
// is dropped or left unknown.
func (p *Person) checkFilms() {
	read := p.Films
	p.Films = nil
	at := map[int]int{}
	for _, f := range read {
		clean := participation{Cast: f.Cast}
		for _, c := range f.Characters {
			if c = strings.TrimSpace(c); c != "" && f.Cast {
				clean.add(participation{Characters: []string{c}})
			}
		}
		for _, j := range f.Jobs {
			if j != castRole && contains(roleGroups, j) {
				clean.add(participation{Jobs: []string{j}})
			}
		}
		f.Title = strings.TrimSpace(f.Title)
		if f.ID <= 0 || f.ID > maxTMDBID || f.Title == "" || len(clean.groups()) == 0 {
			continue
		}
		if i, ok := at[f.ID]; ok {
			clean.add(p.Films[i].part())
			p.Films[i].Cast, p.Films[i].Characters, p.Films[i].Jobs = clean.Cast, clean.Characters, clean.Jobs
			continue
		}
		if len(p.Films) == maxPersonFilms {
			break
		}
		f.Released, f.Poster = releaseDate(f.Released), imagePath(f.Poster)
		f.Cast, f.Characters, f.Jobs = clean.Cast, clean.Characters, clean.Jobs
		at[f.ID] = len(p.Films)
		p.Films = append(p.Films, f)
	}
	known := p.Known
	if p.Known = nil; known != nil {
		p.Known = []int{}
	}
	for _, id := range known {
		if _, ok := at[id]; ok && len(p.Known) < knownFilms && !slices.Contains(p.Known, id) {
			p.Known = append(p.Known, id)
		}
	}
	// The number of films written is told by FilmsTotal: fewer read, or an
	// impossible number, and the list is not known to be complete.
	if written := min(p.FilmsTotal, maxPersonFilms); written != len(p.Films) {
		p.FilmsTotal = unknownTotal
	}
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
		c.votes, c.popularity = max(c.votes, f.Votes), max(c.popularity, f.Popularity)
		return c
	}
	for _, f := range cast {
		if c := film(f); c != nil {
			c.Cast = true
			c.Characters = addCharacter(c.Characters, strings.TrimSpace(f.Character))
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

// limitFilms keeps at most limit films: those of the library first, then
// those of Known, chosen before (rankKnown), then the best known. FilmsTotal says how many there were.
func (p *Person) limitFilms(limit int, owned func(id int) bool) {
	p.FilmsTotal = len(p.Films)
	if len(p.Films) <= limit {
		return
	}
	class := func(id int) int {
		switch {
		case owned(id):
			return 0
		case slices.Contains(p.Known, id):
			return 1
		}
		return 2
	}
	sort.SliceStable(p.Films, func(i, j int) bool {
		a, b := p.Films[i], p.Films[j]
		if x, y := class(a.ID), class(b.ID); x != y {
			return x < y
		}
		return better(a, b)
	})
	p.Films = append([]PersonCredit(nil), p.Films[:limit]...)
	p.Known = slices.DeleteFunc(p.Known, func(id int) bool {
		return !slices.ContainsFunc(p.Films, func(f PersonCredit) bool { return f.ID == id })
	})
}

// better: a is better known than b. The votes say it over the years, the
// popularity only over the last days: it decides without votes.
func better(a, b PersonCredit) bool {
	if a.votes != b.votes {
		return a.votes > b.votes
	}
	return a.popularity > b.popularity
}

// departments gives the group of what TMDB says a person is known for. The
// other departments (music, editing…) have no group: no film goes first.
var departments = map[string]string{"Acting": castRole, "Directing": "Réalisation", "Writing": "Scénario", "Production": "Production"}

// rankKnown chooses the films the person is best known for: those released
// before the others, in their main job before the others, then the best
// known. A film where they only appear as themselves comes last. release is
// the date shown for a film (releaseOf).
func (p *Person) rankKnown(today string, release func(PersonCredit) string) {
	main := departments[p.Department]
	class := func(f PersonCredit) int {
		part := f.part()
		if part.Cast && len(part.Characters) > 0 && !slices.ContainsFunc(part.Characters, func(c string) bool { return !asThemselves(c) }) {
			part.Cast = false
		}
		groups := part.groups()
		if len(groups) == 0 {
			return 3
		}
		switch released := release(f); {
		case released == "" || released > today:
			return 2
		case main != "" && !contains(groups, main):
			return 1
		}
		return 0
	}
	// Once for each film: a date may be read from a saved file.
	classes := make(map[int]int, len(p.Films))
	for _, f := range p.Films {
		classes[f.ID] = class(f)
	}
	films := slices.Clone(p.Films)
	sort.SliceStable(films, func(i, j int) bool {
		if x, y := classes[films[i].ID], classes[films[j].ID]; x != y {
			return x < y
		}
		return better(films[i], films[j])
	})
	p.Known = make([]int, 0, knownFilms)
	for _, f := range films[:min(len(films), knownFilms)] {
		p.Known = append(p.Known, f.ID)
	}
}

// asThemselves: the character is the person (« Self - Host », « Lui-même
// (archives) »), not a role whose name begins the same way.
func asThemselves(character string) bool {
	c := strings.ToLower(strings.ReplaceAll(character, "’", "'"))
	for _, self := range []string{"self", "himself", "herself", "themselves", "themself", "lui-même", "elle-même", "soi-même", "eux-mêmes", "elles-mêmes"} {
		if rest, ok := strings.CutPrefix(c, self); ok {
			rest = strings.TrimSpace(rest)
			return rest == "" || strings.ContainsAny(rest[:1], "(-,:[") || strings.HasPrefix(rest, "–")
		}
	}
	return false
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

// complete: every film TMDB knows for p is listed.
func (p *Person) complete() bool { return p.FilmsTotal == len(p.Films) }

// releaseOf is the date of a film: the one of the credits, or else the one
// of its saved details; "" when neither knows it. Never asked to TMDB.
func (r *running) releaseOf(f PersonCredit) string {
	if f.Released != "" {
		return f.Released
	}
	released := r.credits.released(f.ID)
	if released == "" {
		if saved, ok := r.readCache(detailsName(f.ID)); ok && saved.Details != nil {
			released = saved.Details.ReleaseDate
		}
	}
	return releaseDate(released)
}

// place finds the films of p that are in the library: confirmed matches,
// then a single film of the same title, whose year both sides know. A year
// missing on either side still counts against the single match (placeAll),
// never for it: a title alone gives no page. In an incomplete list, a
// film may look single only because its homonym was left out: there, only
// the confirmed matches count.
func (r *running) place(p *Person, byID map[int]extension.Entry, loose []extension.Entry) map[int]extension.Entry {
	if !p.complete() {
		loose = nil
	}
	films := make([]tmdbFilm, len(p.Films))
	for i, f := range p.Films {
		films[i] = tmdbFilm{ID: f.ID, Title: f.Title, Original: f.Original, Year: yearOf(r.releaseOf(f))}
	}
	placed := placeAll(byID, loose, films)
	for _, f := range films {
		if e, ok := placed[f.ID]; ok && (e.Year == 0 || strconv.Itoa(e.Year) != f.Year) {
			if _, confirmed := byID[f.ID]; !confirmed {
				delete(placed, f.ID)
			}
		}
	}
	return placed
}

// addCredits completes the films of the library with what TMDB says of p:
// the saved details of a film keep only the first names of its cast, so that
// a film may be missing, or a role of a film already there. placed: the films
// of p in the library (place), the same as in the filmography.
func (l *personInLibrary) addCredits(p *Person, placed map[int]extension.Entry) {
	at := map[int]int{}
	for i, f := range l.Films {
		at[f.TMDB] = i
	}
	added := false
	for _, f := range p.Films {
		e, ok := placed[f.ID]
		if !ok {
			continue
		}
		if i, known := at[f.ID]; known {
			l.Films[i].add(f.part())
			continue
		}
		l.Films = append(l.Films, libraryFilm{TMDB: f.ID, Entry: e, participation: f.part()})
		added = true
	}
	if added {
		l.sort()
	}
}

// filmography is the chronological list of a person's page. Sorting and
// filtering are done in the page (fiche.js).
type filmography struct {
	Years []filmYear
	Count int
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

// filmYear groups the films of a year, "" for those without a date.
type filmYear struct {
	Year   string
	Films  []filmLine
	Hidden bool // none of its films is among the first lines
}

type filmLine struct {
	ID         int
	Title      string
	Href       string // the film's page in the library, "" when it is not there
	Date       string // "2001-12-19", "2001", or "" when unknown: the order
	Upcoming   string // "À venir · 14 avril 2027"
	Characters []string
	Jobs       []string
	Groups     string // "Interprétation|Réalisation"
	Hidden     bool   // after the first lines
}

// filmographyOf lists the films TMDB gives for p with those of the library,
// the most recent first. What the user chose for a film of the library, its
// title and year, goes before what TMDB says.
func (r *running) filmographyOf(p *Person, lib []libraryFilm, placed map[int]extension.Entry) *filmography {
	today := r.env.Zone.Now().Format(time.DateOnly)
	o := &filmography{Total: p.FilmsTotal, Limit: p.FilmsTotal > len(p.Films), Partial: p.FilmsTotal == unknownTotal}
	count := map[string]int{}
	var films []filmLine
	add := func(l filmLine, date string, e *extension.Entry, part participation) {
		if e != nil {
			l.Title, l.Href = e.Title, e.Href
			if year := strconv.Itoa(e.Year); e.Year != 0 && !strings.HasPrefix(date, year) {
				date = year
			} else if e.Year == 0 && e.YearChosen {
				date = ""
			}
		}
		l.Date = date
		if e == nil && date > today {
			l.Upcoming = "À venir · " + frenchDate(date)
		}
		l.Characters, l.Jobs = part.shown()
		groups := part.groups()
		for _, g := range groups {
			count[g]++
		}
		l.Groups = strings.Join(groups, "|")
		films = append(films, l)
	}
	listed := map[string]bool{}
	// The same roles as in the films of the library above.
	local := map[int]participation{}
	for _, f := range lib {
		local[f.TMDB] = f.participation
	}
	present := 0
	for _, f := range p.Films {
		l := filmLine{ID: f.ID, Title: f.Title}
		var in *extension.Entry
		if e, ok := placed[f.ID]; ok {
			in = &e
			listed[e.Ref] = true
			present++
		}
		part := f.part()
		part.add(local[f.ID])
		add(l, r.releaseOf(f), in, part)
	}
	// A film of the library TMDB does not list for this person, or left out
	// of a page saved earlier.
	for _, f := range lib {
		if !listed[f.Entry.Ref] {
			present++
			add(filmLine{ID: f.TMDB}, r.releaseOf(PersonCredit{ID: f.TMDB}), &f.Entry, f.participation)
		}
	}
	o.Count = len(films)
	o.Mixed = present > 0 && present < len(films)
	if len(count) > 1 {
		for _, g := range roleGroups {
			if count[g] > 0 {
				o.Roles = append(o.Roles, roleCount{g, count[g]})
			}
		}
	}
	sort.SliceStable(films, func(i, j int) bool {
		a, b := films[i], films[j]
		if a.Date != b.Date {
			return a.Date > b.Date // "" last
		}
		return extension.Fold(a.Title) < extension.Fold(b.Title)
	})
	for i, l := range films {
		l.Hidden = i >= firstFilms
		year := l.Date[:min(len(l.Date), 4)]
		if n := len(o.Years); n == 0 || o.Years[n-1].Year != year {
			o.Years = append(o.Years, filmYear{Year: year, Hidden: l.Hidden})
		}
		y := &o.Years[len(o.Years)-1]
		y.Films = append(y.Films, l)
	}
	return o
}

// knownCards completes the cards of the library, n of them, with the films p
// is best known for that are not in it.
func (r *running) knownCards(p *Person, placed map[int]extension.Entry, n int) []personFilm {
	at := make(map[int]PersonCredit, len(p.Films))
	for _, f := range p.Films {
		at[f.ID] = f
	}
	today := r.env.Zone.Now().Format(time.DateOnly)
	var out []personFilm
	for _, id := range p.Known {
		if n+len(out) >= knownFilms {
			break
		}
		if _, ok := placed[id]; ok {
			continue
		}
		f := at[id]
		c := personFilm{ID: id, Title: f.Title, Tint: id % 6}
		if released := r.releaseOf(f); released != "" {
			c.Year, c.Upcoming = released[:4], released > today
		}
		if file := strings.TrimPrefix(f.Poster, "/"); file != "" {
			c.Image = prefix + "affiche/w342/" + file
		}
		c.Characters, c.Jobs = f.part().shown()
		out = append(out, c)
	}
	return out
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
