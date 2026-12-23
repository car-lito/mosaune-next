package films

import (
	"slices"
	"sort"
	"time"

	"mosaune/internal/extension"
)

// The rows of a moment of the year, a line each. from and to are the first
// and last days, month × 100 + day, on this server; a season may pass over
// the new year. rank tells which films belong to it: 0 does not, 1 goes
// first.
type season struct {
	ID, Title string
	from, to  int
	rank      func(e entry) int
}

const maxSeasons = 2 // at the same time

var seasons = []season{
	{"noel", "Films de Noël", 1201, 1231, themes(extension.ThemeChristmas)},
	{"halloween", "Frissons d’Halloween", 1015, 1102, themes(extension.ThemeHorror, extension.ThemeFantasy)},
	{"saint-valentin", "Comédies romantiques", 207, 215, func(e entry) int {
		if e.about(extension.ThemeRomance) && e.about(extension.ThemeComedy) {
			return 1
		}
		return 0
	}},
	{"ete", "Grandes aventures de l’été", 621, 831, func(e entry) int {
		if e.about(extension.ThemeAdventure) && e.Facts.Rating >= goodRating && e.Facts.Votes >= goodVotes {
			return 1
		}
		return 0
	}},
	{"fetes", "En famille", 1220, 104, themes(extension.ThemeFamily)},
}

func (e entry) about(theme string) bool { return slices.Contains(e.Facts.Themes, theme) }

// themes ranks a film by the first of the themes it has.
func themes(list ...string) func(entry) int {
	return func(e entry) int {
		for i, t := range list {
			if e.about(t) {
				return i + 1
			}
		}
		return 0
	}
}

func (s season) on(now time.Time) bool {
	d := int(now.Month())*100 + now.Day()
	if s.from <= s.to {
		return s.from <= d && d <= s.to
	}
	return d >= s.from || d <= s.to
}

func (h *home) season() []row {
	var out []row
	taken := map[string]bool{} // by the season above, not marked as seen yet
	for _, s := range seasons {
		if len(out) == maxSeasons || !s.on(h.now) {
			continue
		}
		list := h.filter(func(e entry) bool { return s.rank(e) > 0 })
		h.shuffle(s.ID, h.day, list)
		shown := func(e entry) bool { return h.seen[e.ID] || taken[e.ID] }
		sort.SliceStable(list, func(i, j int) bool {
			if a, b := s.rank(list[i]), s.rank(list[j]); a != b {
				return a < b
			}
			return !shown(list[i]) && shown(list[j])
		})
		list = h.top(list)
		if !h.worth(list, false) {
			continue
		}
		for _, e := range list {
			taken[e.ID] = true
		}
		out = append(out, row{ID: "saison-" + s.ID, Title: s.Title, films: list})
	}
	return out
}
