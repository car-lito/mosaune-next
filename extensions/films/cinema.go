package films

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

// The rows that may hold films outside the library: the lists of the source
// (extension.Lister) and its suggestions. The films of the server go first,
// the others are marked; one of them appears once on the page.

const (
	minCinema      = 6
	maxOutsideRows = 3  // rows with films outside the library
	askSuggested   = 60 // suggestions drawn from, each day
	inCinemasDays  = 60 // a film released longer ago is no longer said in cinemas
)

// listAges: a list older than this is not shown.
var listAges = map[string]time.Duration{
	extension.ListInCinemas: 7 * 24 * time.Hour,
	extension.ListUpcoming:  7 * 24 * time.Hour,
	extension.ListPopular:   14 * 24 * time.Hour,
}

func tooOld(l extension.List, now time.Time) bool { return now.Sub(l.Fetched) > listAges[l.ID] }

// dayLists keeps the lists of the first visit of the day, so that a list
// renewed meanwhile moves nothing. A restart may take newer ones.
type dayLists struct {
	mu    sync.Mutex
	day   int
	lists map[string]extension.List
}

// listed is an item of a list to show. stale: it left the list of the source
// since the first visit, so that what it says of the library is of then.
type listed struct {
	extension.Result
	stale bool
}

// of returns the lists to show, from those the source holds now.
func (d *dayLists) of(day int, now time.Time, current []extension.List) map[string][]listed {
	d.mu.Lock()
	defer d.mu.Unlock()
	next, out := map[string]extension.List{}, map[string][]listed{}
	for _, l := range current {
		kept, ok := d.lists[l.ID]
		if !ok || d.day != day || kept.Generation != l.Generation || tooOld(kept, now) {
			// Another day, region or account: what was kept is dropped.
			next[l.ID] = l
			if !tooOld(l, now) {
				for _, it := range l.Items {
					out[l.ID] = append(out[l.ID], listed{it, false})
				}
			}
			continue
		}
		next[l.ID] = kept
		// Whether a film is in the library is always the answer of now.
		fresh := make(map[string]extension.Result, len(l.Items))
		for _, it := range l.Items {
			fresh[it.ID] = it
		}
		for _, it := range kept.Items {
			f, ok := fresh[it.ID]
			switch {
			case ok && it.ID != "":
				out[l.ID] = append(out[l.ID], listed{f, false})
			case !l.Fetched.Equal(kept.Fetched):
				out[l.ID] = append(out[l.ID], listed{it, true})
			default:
				// The same list, without it: the source holds it back, a film of
				// this title being in the library without a match yet.
			}
		}
	}
	// A list the source no longer has (key removed, source removed) goes too.
	d.day, d.lists = day, next
	return out
}

// outsideRows are made together, each empty or of one row, once the rows
// above them are known: the page knows then how much room is left.
type outsideRows struct{ cinema, upcoming, popular, suggested []row }

func (h *home) findOutside() (o outsideRows) {
	if h.r.env.Services == nil || len(h.all) == 0 {
		return o
	}
	f := finder{h: h, once: map[string]bool{}}
	lists := h.r.day.of(h.day, h.now, h.r.env.Services.Lists(h.ctx, extension.KindFilm))
	today := h.now.Format(time.DateOnly)
	since := h.now.AddDate(0, 0, -inCinemasDays).Format(time.DateOnly)
	o.cinema = f.row("cinema", "Au cinéma", lists[extension.ListInCinemas], func(it extension.Result) bool {
		return it.Released >= since && it.Released <= today
	}, false)
	o.upcoming = f.row("prochainement", "Prochainement", lists[extension.ListUpcoming], func(it extension.Result) bool {
		return it.Released > today
	}, true)
	o.suggested = f.suggested()
	if f.rows < maxOutsideRows {
		o.popular = f.row("populaires", "Populaires en ce moment", lists[extension.ListPopular], nil, false)
	}
	return o
}

type finder struct {
	h     *home
	byRef map[string]int  // places in h.all, by ID of the source
	byID  map[string]int  // and by ID of the film
	loose map[string]bool // folded titles of the films without an ID
	once  map[string]bool
	rows  int // rows with films outside the library
}

// Where an item of a list is.
type place int

const (
	outside place = iota
	inLibrary
	unsure // neither a link to a film nor the word missing would be certain
	lost   // in a collection of the user, its file is not found
)

// local finds the film of the library an item is. The identifiers the films
// have now decide; the address the source gives counts only when they do not
// contradict it, and only while it is the answer of now.
func (f *finder) local(it listed) (entry, place) {
	if f.byID == nil {
		f.byID, f.byRef = make(map[string]int, len(f.h.all)), make(map[string]int, len(f.h.all))
		for i, e := range f.h.all {
			f.byID[e.ID] = i
			if _, taken := f.byRef[e.Facts.ID]; e.Facts.ID != "" && !taken {
				f.byRef[e.Facts.ID] = i
			}
		}
	}
	if i, ok := f.byRef[it.ID]; ok {
		return f.h.all[i], inLibrary
	}
	address := it.Local
	if address == "" && it.InLibrary {
		address = it.Href
	}
	if address == "" {
		if it.External || (it.stale && f.untold(it.Title)) {
			return entry{}, unsure
		}
		return entry{}, outside
	}
	id, _ := strings.CutPrefix(address, "/x/"+extID+"/fiche/")
	i, ok := f.byID[id]
	if !ok {
		return entry{}, unsure
	}
	e := f.h.all[i]
	switch {
	case e.Facts.ID != "" && it.ID != "":
		// That film is another one now: shown outside if the item has a page
		// of its own.
		if it.Local != "" && !it.External {
			return entry{}, outside
		}
		return entry{}, unsure
	case it.stale:
		return entry{}, unsure
	}
	return e, inLibrary
}

// untold: a film the source says nothing of has this title.
func (f *finder) untold(title string) bool {
	if f.loose == nil {
		f.loose = map[string]bool{}
		for _, e := range f.h.all {
			if e.Facts.ID == "" {
				f.loose[extension.Fold(e.Title)] = true
			}
		}
	}
	return f.loose[extension.Fold(title)]
}

func (f *finder) absent(it extension.Result) card {
	return card{Title: it.Title, Href: it.Href, Image: it.Image, Year: it.Year, Tint: teinte(it.Href), Absent: true}
}

// row makes the row of a list: the films of the library first, then the
// others, or all of them by date. It brings something: at most half of it is
// films shown above, and the others of those are left out.
func (f *finder) row(id, title string, items []listed, keep func(extension.Result) bool, byDate bool) []row {
	type found struct {
		it    extension.Result
		local bool
		e     entry
	}
	var list []found
	here := map[string]bool{} // films, and pages of the others
	fresh := 0
	for _, it := range items {
		if keep != nil && !keep(it.Result) {
			continue
		}
		e, where := f.local(it)
		key := e.ID
		if where == outside {
			key = it.Href
		}
		if where == unsure || here[key] || (where == outside && f.once[key]) {
			continue
		}
		here[key] = true
		if where == outside || !f.h.seen[e.ID] {
			fresh++
		}
		list = append(list, found{it.Result, where == inLibrary, e})
	}
	if byDate {
		sort.SliceStable(list, func(i, j int) bool { return list[i].it.Released < list[j].it.Released })
	} else {
		sort.SliceStable(list, func(i, j int) bool { return list[i].local && !list[j].local })
	}
	again := min(fresh, maxRow/2)
	list = slices.DeleteFunc(list, func(l found) bool {
		if !l.local || !f.h.seen[l.e.ID] {
			return false
		}
		again--
		return again < 0
	})
	if len(list) < minCinema {
		return nil
	}
	line := row{ID: id, Title: title}
	missing := false
	for _, l := range list[:min(len(list), maxRow)] {
		var c card
		if l.local {
			c = f.h.r.cards(f.h.ctx, []entry{l.e})[0]
			line.films = append(line.films, l.e)
		} else {
			c, missing = f.absent(l.it), true
			f.once[l.it.Href] = true
		}
		if byDate {
			c.Date = dayName(l.it.Released)
		}
		line.Cards = append(line.Cards, c)
	}
	if missing {
		f.rows++
	}
	return []row{line}
}

// suggested: films the source associates with the library; others each day
// among the closest.
func (f *finder) suggested() []row {
	found := slices.Clone(f.h.r.env.Services.Suggest(f.h.ctx, extension.KindFilm, askSuggested))
	line := row{ID: "suggestions", Title: "À découvrir, hors de votre bibliothèque"}
	shuffled(line.ID, f.h.day, len(found), func(i, j int) { found[i], found[j] = found[j], found[i] })
	for _, it := range found {
		if _, where := f.local(listed{it, false}); where != outside || f.once[it.Href] || len(line.Cards) == maxRow {
			continue
		}
		line.Cards = append(line.Cards, f.absent(it))
	}
	if len(line.Cards) < minRow {
		return nil
	}
	for _, c := range line.Cards {
		f.once[c.Href] = true
	}
	f.rows++
	return []row{line}
}

var months = [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}

// dayName writes a release date: "4 mars", "1er avril".
func dayName(date string) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return ""
	}
	if t.Day() == 1 {
		return "1er " + months[t.Month()-1]
	}
	return fmt.Sprintf("%d %s", t.Day(), months[t.Month()-1])
}
