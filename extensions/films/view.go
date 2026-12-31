package films

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"mosaune/internal/extension"
)

// entry is a film with everything the lists sort and filter by: the user's
// changes first, then the folder, then what a details source knows.
type entry struct {
	shown
	Added time.Time // zero when unknown (addedFilm)
	// Facts name no collection the user hid; saga keeps its ID.
	Facts extension.Facts
	saga  string
	// What the source calls it, for old addresses, and what orders it.
	sagaName, sagaSort string
	mine               []extension.Named // collections of the user, for the filter only
	key                string            // sort key of the title
}

// entries is the library in the order of the titles. The facts are asked
// without the lock; without a source, every film simply has none.
func (r *running) entries(ctx context.Context) []entry {
	r.mu.RLock()
	list, keys, added := r.shown, r.keys, r.added
	r.mu.RUnlock()
	var facts map[string]extension.Facts
	if r.env.Services != nil {
		facts = r.env.Services.Facts(ctx, extension.KindFilm)
	}
	choices, readable := r.auto.choices()
	shared, _ := r.display.all()
	out := make([]entry, len(list))
	for i, f := range list {
		e := entry{shown: f, Added: added[f.ID].Added, Facts: facts[extID+"/"+f.ID], key: keys[i]}
		e.saga = e.Facts.CollectionID
		if !readable || !choices.wants(e.saga) {
			e.Facts.Collection, e.Facts.CollectionID = "", ""
		} else if t := shared[e.saga].Texts; t != nil && e.saga != "" {
			e.sagaName, e.sagaSort = e.Facts.Collection, t.SortTitle
			if t.Title != "" {
				e.Facts.Collection = t.Title
			}
		}
		if e.Year == 0 && !e.Custom {
			// The source knows the year the folder does not give.
			e.Year = yearOf(e.Facts.Released)
		}
		out[i] = e
	}
	return out
}

func yearOf(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, err := strconv.Atoi(date[:4])
	if err != nil || y < 1870 || y > 2200 {
		return 0
	}
	return y
}

// released is the release date for the sorts, "" when unknown. The source's
// day counts only within the year shown: a year chosen by the user, or read
// from the folder, is never contradicted.
func (e entry) released() string {
	if e.Year == 0 {
		return ""
	}
	if yearOf(e.Facts.Released) == e.Year {
		return e.Facts.Released
	}
	return strconv.Itoa(e.Year)
}

// rated: without votes, a rating says nothing.
func (e entry) rated() bool { return e.Facts.Votes > 0 && e.Facts.Rating > 0 }

// Sorts of the library.
const (
	sortTitle    = "titre"
	sortAdded    = "ajout"
	sortFile     = "fichier"
	sortReleased = "sortie"
	sortRating   = "note"
	sortLength   = "duree"
)

const (
	ascending  = "croissant"
	descending = "decroissant"
)

// sortOption is a sort offered, with the order that comes naturally.
type sortOption struct{ Value, Title, Order string }

var sorts = []sortOption{
	{sortTitle, "Titre", ascending},
	{sortAdded, "Date d’ajout", descending},
	{sortFile, "Date du fichier", descending},
	{sortReleased, "Date de sortie", descending},
	{sortRating, "Note", descending},
	{sortLength, "Durée", ascending},
}

func naturalOrder(by string) string {
	for _, s := range sorts {
		if s.Value == by {
			return s.Order
		}
	}
	return ascending
}

// sortEntries orders list, given in the order of the titles, which decides
// between equals. A film whose value is unknown comes last in both orders;
// without a date of addition, the films are ordered by their files.
func sortEntries(list []entry, by, order string) {
	down := order == descending
	compare := func(a, b entry) (int, bool, bool) { // a against b, a known, b known
		switch by {
		case sortAdded:
			// Films added together, or before the dates were kept: the date of
			// the file decides, but is never shown as an addition.
			c := a.Added.Compare(b.Added)
			if c == 0 {
				c = a.Modified.Compare(b.Modified)
			}
			return c, !a.Added.IsZero(), !b.Added.IsZero()
		case sortFile:
			return a.Modified.Compare(b.Modified), true, true
		case sortReleased:
			x, y := a.released(), b.released()
			return strings.Compare(x, y), x != "", y != ""
		case sortRating:
			c := 0
			if a.Facts.Rating != b.Facts.Rating {
				c = 1
				if a.Facts.Rating < b.Facts.Rating {
					c = -1
				}
			}
			return c, a.rated(), b.rated()
		case sortLength:
			return a.Facts.Minutes - b.Facts.Minutes, a.Facts.Minutes > 0, b.Facts.Minutes > 0
		}
		return strings.Compare(a.key, b.key), true, true
	}
	sort.SliceStable(list, func(i, j int) bool {
		c, x, y := compare(list[i], list[j])
		if x != y {
			return x
		}
		if c == 0 || (!x && by != sortAdded) {
			return false
		}
		return (c < 0) != down
	})
}

// card is a film as a grid or a row shows it.
type card struct {
	Title, Href, Image string
	Fallback           string // shown when Image cannot be
	Year               int
	Date               string // shown in place of the year: a release to come
	Tint               int
	Absent             bool // not in the library

	// On the page of a collection.
	State, Hint  string
	Present, Dim bool

	// Only in a list (details), "" when unknown.
	Length, Genres, Rating string
}

// details adds what a line of the list has room for.
func (c *card) details(e entry) {
	if m := e.Facts.Minutes; m >= 60 {
		c.Length = fmt.Sprintf("%d h %02d", m/60, m%60)
	} else if m > 0 {
		c.Length = fmt.Sprintf("%d min", m)
	}
	c.Genres = strings.Join(e.Facts.Genres[:min(len(e.Facts.Genres), 3)], ", ")
	if e.rated() {
		c.Rating = strings.Replace(strconv.FormatFloat(e.Facts.Rating, 'f', 1, 64), ".", ",", 1)
	}
}

// cards gives the films their posters, asked only for those shown.
func (r *running) cards(ctx context.Context, list []entry) []card {
	out := make([]card, len(list))
	for i, e := range list {
		out[i] = card{Title: e.Title, Href: "fiche/" + e.ID, Year: e.Year, Tint: teinte(e.ID)}
		if r.env.Services != nil {
			out[i].Image = r.env.Services.Image(ctx, extID+"/"+e.ID)
		}
	}
	return out
}

// withCollections: the tab Collections comes with the first film, since the
// user can then make one.
func (r *running) withCollections(all []entry) bool {
	readable, broken := r.manual.count()
	return len(all)+readable+broken > 0
}

// tabs are the pages of the section, each with its address, and there only
// with its content (docs/films.md).
func tabs(current string, collections, categories bool) []extension.Tab {
	list := []extension.Tab{{Title: "Découvrir", Href: "./"}, {Title: "Bibliothèque", Href: "bibliotheque"}}
	if collections {
		list = append(list, extension.Tab{Title: "Collections", Href: "collections"})
	}
	if categories {
		list = append(list, extension.Tab{Title: "Catégories", Href: "categories"})
	}
	for i := range list {
		list[i].Current = list[i].Title == current
	}
	return list
}
