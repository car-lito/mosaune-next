package films

import (
	"context"
	"math/rand/v2"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"mosaune/internal/extension"
)

// Découvrir: rows of films chosen by the rules of this file. A kind of row is
// a line of rowKinds: its place there is the default order, and its name is
// what the choices of the user will be kept under (0.17.0).
type rowKind struct {
	ID    string
	build func(h *home) []row
}

var rowKinds = []rowKind{
	{"ajouts", (*home).added},
	{"sorties", (*home).released},
	{"notes", (*home).rated},
	{"realisateur", (*home).director},
	{"genres", (*home).genres},
	{"acteur", (*home).actor},
	{"hasard", (*home).random},
	{"suggestions", (*home).suggested},
}

type row struct {
	ID, Title string
	More      string // page showing all of it, "" without one
	Cards     []card
	films     []entry
}

const (
	maxRow      = 20
	smallRow    = 8 // a library up to this size is shown whole in its first row
	minRow      = 4 // films a row needs, the first one excepted
	genreRows   = 3
	recentYears = 2
	goodRating  = 7
	goodVotes   = 50
)

// home is one view of Découvrir. seen counts the films already in a row
// above, so that the rows do not repeat each other.
type home struct {
	r    *running
	ctx  context.Context
	now  time.Time
	all  []entry // in the order of the titles
	size int
	seen map[string]bool
	rand *rand.Rand
}

func (r *running) homeRows(ctx context.Context, all []entry, now time.Time) []row {
	// The choices that vary do so once a day: coming back from a film finds
	// the same page.
	y, m, d := now.Date()
	h := &home{r: r, ctx: ctx, now: now, all: all, size: rowSize(len(all)), seen: map[string]bool{},
		rand: rand.New(rand.NewPCG(uint64(y)<<16|uint64(m)<<8|uint64(d), 15))}
	var out []row
	for _, k := range rowKinds {
		for _, line := range k.build(h) {
			// A row already made of cards (suggestions) was checked by its rule.
			if line.Cards == nil {
				if !h.worth(line.films, len(out) == 0) {
					continue
				}
				for _, e := range line.films {
					h.seen[e.ID] = true
				}
				line.Cards = r.cards(ctx, line.films)
			}
			out = append(out, line)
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

// worthFresh is worth(h.fresh(list)), without making the row: asked for
// every person of the library.
func (h *home) worthFresh(list []int) bool {
	if len(list) < minRow {
		return false
	}
	fresh := 0
	for _, i := range list {
		if !h.seen[h.all[i].ID] {
			fresh++
		}
	}
	n := min(len(list), h.size)
	return min(fresh, n)*2 >= n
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
	return []row{{ID: "ajouts", Title: title, More: "bibliotheque?tri=" + by, films: h.top(list)}}
}

func (h *home) released() []row {
	today := h.now.Format(time.DateOnly)
	list := h.filter(func(e entry) bool {
		d := e.released()
		return e.Year >= h.now.Year()-recentYears && d <= today
	})
	sortEntries(list, sortReleased, descending)
	return []row{{ID: "sorties", Title: "Sortis récemment", More: "bibliotheque?tri=" + sortReleased, films: h.top(list)}}
}

func (h *home) rated() []row {
	list := h.filter(func(e entry) bool { return e.Facts.Rating >= goodRating && e.Facts.Votes >= goodVotes })
	sortEntries(list, sortRating, descending)
	return []row{{ID: "notes", Title: "Les mieux notés", More: "bibliotheque?tri=" + sortRating, films: h.top(list)}}
}

func (h *home) random() []row {
	list := append([]entry(nil), h.all...)
	h.rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	return []row{{ID: "hasard", Title: "Au hasard aujourd’hui", films: h.fresh(list)}}
}

// genres: a few genres among those with enough films, others each day.
func (h *home) genres() []row {
	by := map[string][]entry{}
	for _, e := range h.all {
		for _, g := range e.Facts.Genres {
			by[g] = append(by[g], e)
		}
	}
	var names []string
	for g, list := range by {
		if len(list) >= minRow {
			names = append(names, g)
		}
	}
	sort.Strings(names)
	h.rand.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	var out []row
	// Those kept here pass worth: the films they show are counted as seen.
	taken := map[string]bool{}
	for _, g := range names {
		if len(out) == genreRows {
			break
		}
		list := by[g]
		h.rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		var first, then []entry
		for _, e := range list {
			if h.seen[e.ID] || taken[e.ID] {
				then = append(then, e)
			} else {
				first = append(first, e)
			}
		}
		if len(first) < minRow {
			continue
		}
		picked := h.top(append(first, then[:min(len(then), len(first))]...))
		for _, e := range picked {
			taken[e.ID] = true
		}
		out = append(out, row{ID: "genre-" + strconv.Itoa(len(out)+1), Title: g, More: "bibliotheque?genre=" + url.QueryEscape(g), films: picked})
	}
	return out
}

func (h *home) actor() []row {
	return h.person("acteur", "Avec ", func(e *entry) []extension.Named { return e.Facts.Actors })
}

func (h *home) director() []row {
	return h.person("realisateur", "Réalisé par ", func(e *entry) []extension.Named { return e.Facts.Directors })
}

// person picks, for the day, someone with enough films to make a row.
func (h *home) person(id, title string, of func(*entry) []extension.Named) []row {
	by := map[string][]int{} // places in h.all
	names := map[string]string{}
	for i := range h.all {
		for _, p := range of(&h.all[i]) {
			if list := by[p.ID]; len(list) > 0 && list[len(list)-1] == i {
				continue // credited twice for the same film
			}
			by[p.ID] = append(by[p.ID], i)
			names[p.ID] = p.Name
		}
	}
	var ids []string
	for p, list := range by {
		if h.worthFresh(list) {
			ids = append(ids, p)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	p := ids[h.rand.IntN(len(ids))]
	list := make([]entry, 0, len(by[p]))
	for _, i := range by[p] {
		list = append(list, h.all[i])
	}
	return []row{{ID: id, Title: title + names[p], More: "bibliotheque?" + id + "=" + url.QueryEscape(p), films: h.fresh(list)}}
}

// suggested: films the source associates with the library, shown as absent.
func (h *home) suggested() []row {
	if h.r.env.Services == nil || len(h.all) == 0 {
		return nil
	}
	found := h.r.env.Services.Suggest(h.ctx, extension.KindFilm, maxRow)
	if len(found) < minRow {
		return nil
	}
	line := row{ID: "suggestions", Title: "À découvrir, hors de votre bibliothèque"}
	for _, f := range found {
		if f.External {
			continue
		}
		line.Cards = append(line.Cards, card{Title: f.Title, Href: f.Href, Image: f.Image, Year: f.Year, Tint: teinte(f.Href), Absent: true})
	}
	if len(line.Cards) < minRow {
		return nil
	}
	return []row{line}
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
	}{extension.NewShell(req, r.env.Services, "Films"), tabs("Découvrir"), problem, len(all), r.homeRows(req.Context(), all, time.Now())}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = discoverTemplate.Execute(w, data)
}
