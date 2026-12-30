package films

import (
	"context"
	"net/http"
	"time"

	"mosaune/internal/extension"
)

// Découvrir: rows of films chosen by the rules of this file, of cinema.go
// (films in cinemas and outside the library), seasons.go and rediscover.go.
// A kind of row is a line of rowKinds: its place there is the default order,
// and its name is what the choices of the user will be kept under (0.17.0).
// Nothing here knows what the user has watched or likes, and no title says so.
type rowKind struct {
	ID    string
	build func(h *home) []row
}

var rowKinds = []rowKind{
	{"ajouts", (*home).added},
	{"saison", (*home).season},
	{"cinema", (*home).cinema},
	{"sorties", (*home).released},
	{"notes", (*home).rated},
	{"redecouverte", (*home).rediscover},
	{"prochainement", func(h *home) []row { return h.outside.upcoming }},
	{"populaires", func(h *home) []row { return h.outside.popular }},
	{"hasard", (*home).random},
	{"suggestions", func(h *home) []row { return h.outside.suggested }},
}

type row struct {
	ID, Title string
	Cards     []card
	films     []entry
}

const (
	maxRows     = 10
	maxRow      = 20
	smallRow    = 8 // a library up to this size is shown whole in its first row
	minRow      = 4 // films a row needs, the first one excepted
	recentYears = 2
	goodRating  = 7
	goodVotes   = 50
)

// home is one view of Découvrir. seen counts the films already in a row
// above, so that the rows do not repeat each other.
type home struct {
	r       *running
	ctx     context.Context
	now     time.Time
	day     int     // days, and weeks from Monday, since a fixed date
	week    int     // (period.go)
	all     []entry // in the order of the titles
	size    int
	seen    map[string]bool
	rows    int // rows made so far
	outside outsideRows
}

func (r *running) homeRows(ctx context.Context, all []entry, now time.Time) []row {
	h := &home{r: r, ctx: ctx, now: now, all: all, size: rowSize(len(all)), seen: map[string]bool{}}
	h.day, h.week = period(now)
	var out []row
	for _, k := range rowKinds {
		for _, line := range k.build(h) {
			if line.Cards != nil {
				// Checked against the rows above it when it was made; others
				// were added since.
				if !h.worthCards(line) {
					continue
				}
			} else {
				if !h.worth(line.films, len(out) == 0) {
					continue
				}
				line.Cards = r.cards(ctx, line.films)
			}
			if len(out) == maxRows {
				return out
			}
			for _, e := range line.films {
				h.seen[e.ID] = true
			}
			out = append(out, line)
			h.rows = len(out)
		}
	}
	return out
}

// rowSize follows the library: long rows over a small one would all show
// the same films.
func rowSize(n int) int {
	if n <= smallRow {
		return smallRow
	}
	return min(max(n/3, smallRow), maxRow)
}

// worth: a row brings enough films, at least half of them not seen above.
func (h *home) worth(list []entry, first bool) bool {
	if first {
		return len(list) > 0
	}
	if len(list) < minRow {
		return false
	}
	fresh := 0
	for _, e := range list {
		if !h.seen[e.ID] {
			fresh++
		}
	}
	return fresh*2 >= len(list)
}

// worthCards is worth for a row that may hold films outside the library, all
// of them new to the page.
func (h *home) worthCards(line row) bool {
	fresh := len(line.Cards) - len(line.films)
	for _, e := range line.films {
		if !h.seen[e.ID] {
			fresh++
		}
	}
	return fresh*2 >= len(line.Cards)
}

func (h *home) top(list []entry) []entry { return list[:min(len(list), h.size)] }

// fresh takes the films not seen above first, for the rows whose order has
// no meaning.
func (h *home) fresh(list []entry) []entry {
	var first, then []entry
	for _, e := range list {
		if h.seen[e.ID] {
			then = append(then, e)
		} else {
			first = append(first, e)
		}
	}
	return h.top(append(first, then...))
}

func (h *home) filter(keep func(entry) bool) []entry {
	var out []entry
	for _, e := range h.all {
		if keep(e) {
			out = append(out, e)
		}
	}
	return out
}

func (h *home) added() []row {
	list := h.filter(func(e entry) bool { return !e.Added.IsZero() })
	title, by := "Ajoutés récemment", sortAdded
	if len(list) < min(minRow, len(h.all)) {
		// Films already there when the dates began to be kept: only their
		// files are dated; the title says so, and the order follows it.
		list, title, by = append([]entry(nil), h.all...), "Fichiers les plus récents", sortFile
	}
	sortEntries(list, by, descending)
	return []row{{ID: "ajouts", Title: title, films: h.top(list)}}
}

func (h *home) cinema() []row {
	h.outside = h.findOutside()
	return h.outside.cinema
}

func (h *home) released() []row {
	today := h.now.Format(time.DateOnly)
	list := h.filter(func(e entry) bool {
		d := e.released()
		return e.Year >= h.now.Year()-recentYears && d <= today
	})
	sortEntries(list, sortReleased, descending)
	return []row{{ID: "sorties", Title: "Sortis récemment", films: h.top(list)}}
}

func (h *home) rated() []row {
	list := h.filter(func(e entry) bool { return e.Facts.Rating >= goodRating && e.Facts.Votes >= goodVotes })
	sortEntries(list, sortRating, descending)
	return []row{{ID: "notes", Title: "Les mieux notés", films: h.top(list)}}
}

func (h *home) random() []row {
	if h.rows+1+len(h.outside.suggested) > maxRows {
		return nil // the films outside the library say more
	}
	list := append([]entry(nil), h.all...)
	h.shuffle("hasard", h.day, list)
	return []row{{ID: "hasard", Title: "Au hasard aujourd’hui", films: h.fresh(list)}}
}

func (r *running) discover(w http.ResponseWriter, req *http.Request) {
	all := r.entries(req.Context())
	r.mu.RLock()
	problem := r.problem
	r.mu.RUnlock()
	data := struct {
		Shell   extension.Shell
		Tabs    []extension.Tab
		Problem string
		Total   int
		Rows    []row
	}{extension.NewShell(req, r.env.Services, "Films"), tabs("Découvrir", r.withCollections(all), withCategories(all)), problem, len(all), r.homeRows(req.Context(), all, r.env.Zone.Now())}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = discoverTemplate.Execute(w, data)
}
