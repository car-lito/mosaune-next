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

// of returns the lists to show, from those the source holds now.
func (d *dayLists) of(day int, now time.Time, current []extension.List) map[string]extension.List {
	d.mu.Lock()
	defer d.mu.Unlock()
	next := map[string]extension.List{}
	for _, l := range current {
		kept, ok := d.lists[l.ID]
		if !ok || d.day != day || kept.Generation != l.Generation || tooOld(kept, now) {
			// Another day, region or account: what was kept is dropped.
			next[l.ID] = l
			continue
		}
		// Whether a film is in the library is always the answer of now.
		fresh := make(map[string]extension.Result, len(l.Items))
		for _, it := range l.Items {
			fresh[it.ID] = it
		}
		items := make([]extension.Result, len(kept.Items))
		for i, it := range kept.Items {
			if f, ok := fresh[it.ID]; ok && it.ID != "" {
				it = f
			}
			items[i] = it
		}
		kept.Items = items
		next[l.ID] = kept
	}
	// A list the source no longer has (key removed, source removed) goes too.
	d.day, d.lists = day, next
	out := make(map[string]extension.List, len(next))
	for id, l := range next {
		if !tooOld(l, now) {
			out[id] = l
		}
	}
	return out
}

// outsideRows are made before the others, each empty or of one row: the page
// knows then how much room is left.
type outsideRows struct{ cinema, upcoming, popular, suggested []row }

func (h *home) findOutside() (o outsideRows) {
	if h.r.env.Services == nil || len(h.all) == 0 {
		return o
	}
	f := finder{h: h, once: map[string]bool{}}
	lists := h.r.day.of(h.day, h.now, h.r.env.Services.Lists(h.ctx, extension.KindFilm))
	today := h.now.Format(time.DateOnly)
	since := h.now.AddDate(0, 0, -inCinemasDays).Format(time.DateOnly)
	o.cinema = f.row("cinema", "Au cinéma", lists[extension.ListInCinemas].Items, func(it extension.Result) bool {
		return it.Released >= since && it.Released <= today
	}, false)
	o.upcoming = f.row("prochainement", "Prochainement", lists[extension.ListUpcoming].Items, func(it extension.Result) bool {
		return it.Released > today
	}, true)
	o.suggested = f.suggested()
	if f.rows < maxOutsideRows {
		o.popular = f.row("populaires", "Populaires en ce moment", lists[extension.ListPopular].Items, nil, false)
	}
	return o
}

type finder struct {
	h     *home
	byRef map[string]int // places in h.all, by ID of the source
	byID  map[string]int // and by ID of the film
	once  map[string]bool
	rows  int // rows with films outside the library
}

// local finds the film of the library an item is.
func (f *finder) local(it extension.Result) (entry, bool) {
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
		return f.h.all[i], true
	}
	if id, ok := strings.CutPrefix(it.Href, "/x/"+extID+"/fiche/"); ok && it.InLibrary {
		if i, ok := f.byID[id]; ok {
			return f.h.all[i], true
		}
	}
	return entry{}, false
}

func (f *finder) absent(it extension.Result) card {
	return card{Title: it.Title, Href: it.Href, Image: it.Image, Year: it.Year, Tint: teinte(it.Href), Absent: true}
}

// row makes the row of a list: the films of the library first, then the
// others, or all of them by date.
func (f *finder) row(id, title string, items []extension.Result, keep func(extension.Result) bool, byDate bool) []row {
	type found struct {
		it    extension.Result
		local bool
		e     entry
	}
	var list []found
	here := map[string]bool{}
	for _, it := range items {
		if keep != nil && !keep(it) {
			continue
		}
		e, local := f.local(it)
		switch {
		case local && here[e.ID], !local && (it.InLibrary || it.External || f.once[it.Href]):
			continue
		case local:
			here[e.ID] = true
		}
		list = append(list, found{it, local, e})
	}
	if byDate {
		sort.SliceStable(list, func(i, j int) bool { return list[i].it.Released < list[j].it.Released })
	} else {
		sort.SliceStable(list, func(i, j int) bool { return list[i].local && !list[j].local })
	}
	if len(list) < minCinema {
		return nil
	}
	line := row{ID: id, Title: title}
	outside := false
	for _, l := range list[:min(len(list), maxRow)] {
		var c card
		if l.local {
			c = f.h.r.cards(f.h.ctx, []entry{l.e})[0]
			line.films = append(line.films, l.e)
		} else {
			c, outside = f.absent(l.it), true
			f.once[l.it.Href] = true
		}
		if byDate {
			c.Date = dayName(l.it.Released)
		}
		line.Cards = append(line.Cards, c)
	}
	if outside {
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
		if _, local := f.local(it); local || it.External || f.once[it.Href] || len(line.Cards) == maxRow {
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
