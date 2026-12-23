package films

import (
	"strconv"

	"mosaune/internal/extension"
)

// Rediscovery: a few rows of the library, among more kinds than are shown.
// The kinds change every day; what a kind shows, every day or every week.

const (
	minRediscover = 2
	maxRediscover = 4
	shortest      = 40 // minutes: below, a short film rather than a film
	shortEvening  = 95
	classicAge    = 25 // years
)

var rediscoverKinds = []func(h *home) (row, bool){
	(*home).genre, (*home).actor, (*home).decade, (*home).director, (*home).short, (*home).classics,
}

func (h *home) rediscover() []row {
	// The rows below keep their place.
	below := len(h.outside.upcoming) + len(h.outside.popular) + len(h.outside.suggested)
	if len(h.all) >= minRow {
		below++
	}
	want := min(max(maxRows-h.rows-below, minRediscover), maxRediscover)
	var out []row
	before := h.seen
	h.seen = map[string]bool{}
	for id := range before {
		h.seen[id] = true
	}
	n := len(rediscoverKinds)
	for i := 0; i < n && len(out) < want; i++ {
		line, ok := rediscoverKinds[(h.day*minRediscover+i)%n](h)
		if !ok || !h.worth(line.films, false) {
			continue
		}
		for _, e := range line.films {
			h.seen[e.ID] = true
		}
		out = append(out, line)
	}
	h.seen = before // marked again as the rows are taken
	return out
}

// group picks, for a period, one of the groups with enough films; the next
// one when most of its films are shown above.
func (h *home) group(name string, period int, of func(*entry) []extension.Named) (string, []entry, bool) {
	by := map[string][]int{} // places in h.all
	names := map[string]string{}
	for i := range h.all {
		for _, g := range of(&h.all[i]) {
			if list := by[g.ID]; len(list) > 0 && list[len(list)-1] == i {
				continue // named twice for the same film
			}
			by[g.ID] = append(by[g.ID], i)
			names[g.ID] = g.Name
		}
	}
	var ids []string
	for g, list := range by {
		if len(list) >= minRow {
			ids = append(ids, g)
		}
	}
	for _, g := range turn(name, period, ids) {
		if !h.worthFresh(by[g]) {
			continue
		}
		list := make([]entry, 0, len(by[g]))
		for _, i := range by[g] {
			list = append(list, h.all[i])
		}
		h.shuffle(name, period, list)
		return names[g], h.fresh(list), true
	}
	return "", nil, false
}

// worthFresh is worth(h.fresh(list)), without making the row: asked for
// many people of the library.
func (h *home) worthFresh(list []int) bool {
	fresh := 0
	for _, i := range list {
		if !h.seen[h.all[i].ID] {
			fresh++
		}
	}
	n := min(len(list), h.size)
	return n >= minRow && min(fresh, n)*2 >= n
}

func (h *home) genre() (row, bool) {
	name, list, ok := h.group("genre", h.day, func(e *entry) []extension.Named { return plain(e.Facts.Genres...) })
	return row{ID: "genre", Title: name, films: list}, ok
}

func (h *home) actor() (row, bool) {
	name, list, ok := h.group("acteur", h.week, func(e *entry) []extension.Named { return e.Facts.Actors })
	return row{ID: "acteur", Title: "Avec " + name, films: list}, ok
}

func (h *home) director() (row, bool) {
	name, list, ok := h.group("realisateur", h.week, func(e *entry) []extension.Named { return e.Facts.Directors })
	return row{ID: "realisateur", Title: "Réalisé par " + name, films: list}, ok
}

func (h *home) decade() (row, bool) {
	name, list, ok := h.group("decennie", h.week, func(e *entry) []extension.Named {
		if e.Year == 0 {
			return nil
		}
		return plain(strconv.Itoa(e.Year / 10 * 10))
	})
	return row{ID: "decennie", Title: "Années " + name, films: list}, ok
}

func (h *home) short() (row, bool) {
	list := h.filter(func(e entry) bool { return e.Facts.Minutes >= shortest && e.Facts.Minutes <= shortEvening })
	h.shuffle("courte", h.day, list)
	return row{ID: "courte", Title: "Pour une soirée courte", films: h.fresh(list)}, true
}

// classics draws each week among the best rated ones, shown best first.
func (h *home) classics() (row, bool) {
	list := h.filter(func(e entry) bool {
		return e.Year > 0 && e.Year <= h.now.Year()-classicAge && e.rated() && e.Facts.Votes >= goodVotes
	})
	sortEntries(list, sortRating, descending)
	list = list[:min(len(list), 3*h.size)]
	h.shuffle("classiques", h.week, list)
	list = h.fresh(list)
	sortEntries(list, sortRating, descending)
	return row{ID: "classiques", Title: "Les classiques de la bibliothèque", films: list}, true
}
