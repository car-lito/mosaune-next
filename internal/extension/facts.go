package extension

import (
	"context"
	"time"
)

// Informer may be implemented by a details source: what it knows of the
// items of the library, so that the extension owning them can sort, filter
// and group them. The owner keeps every rule (which rows, which order); the
// source only gives facts. The kernel checks the Running value.
//
// Both methods answer from what the source already holds on this server:
// they never ask the network, and stop when ctx ends.
type Informer interface {
	// Facts gives what the source knows of its items of this kind, by Ref.
	// An item it does not know is left out.
	Facts(ctx context.Context, kind string) map[string]Facts
	// Suggest lists at most limit things the source associates with the
	// library as a whole and that the library does not have, the closest
	// first.
	Suggest(ctx context.Context, kind string, limit int) []Result
}

// Facts is what a source says of one item. A field it does not know is left
// empty: the pages then do without it.
type Facts struct {
	// ID is the item as the source identifies it, qualified by the source
	// ("tmdb:42"): it finds the item among those of a List. Never read as an
	// address nor taken apart by another extension.
	ID         string
	Released   string  // "2001-12-19", or "" when unknown
	Minutes    int     // running time
	Rating     float64 // out of 10
	Votes      int     // number of votes behind Rating
	Genres     []string
	Themes     []string // among the Theme constants
	Collection string   // the saga it belongs to
	// CollectionID and the ID of Studios are qualified like ID; the ID of
	// Countries is their ISO 3166-1 code ("FR").
	CollectionID string
	Countries    []Named
	Studios      []Named
	Directors    []Named
	Actors       []Named // the most important first
}

// Themes are the common terms a source translates its own genres and keywords
// into, whatever its language and its identifiers: a rule written with them
// works with any source.
const (
	ThemeChristmas = "noel"
	ThemeHorror    = "horreur"
	ThemeFantasy   = "fantastique"
	ThemeRomance   = "romance"
	ThemeComedy    = "comedie"
	ThemeAdventure = "aventure"
	ThemeFamily    = "familial"
)

// Lister may be implemented by a source that keeps lists of items of the
// outside world, such as the films now in cinemas. The extension owning the
// items decides what to show of them, and when.
type Lister interface {
	// Lists gives the lists the source already holds. It never asks the
	// network, and stops when ctx ends.
	Lists(ctx context.Context, kind string) []List
}

// List is one list kept by a source.
type List struct {
	ID string // among the List constants
	// Region is the country the list is about ("FR"), "" without.
	Region string
	// Generation changes when a list shown before must be dropped at once
	// (another region, another account), not when it is only renewed.
	Generation string
	Fetched    time.Time // when the source obtained it
	// Items in the order of the source, with ID and Released when known.
	// The kernel checks InLibrary against its index.
	Items []Result
}

// Lists of films.
const (
	ListInCinemas = "a-l-affiche"
	ListUpcoming  = "a-venir"
	ListPopular   = "populaires"
)

// Named is a person as the source identifies them: ID is the reference of
// their page (PersonPages), so that two people of the same name stay two.
//
// SortName, when set, is the name an order by name uses (the family name
// first, chosen by the user); "" orders by Name.
type Named struct{ ID, Name, SortName string }

// SortBy is the name an order by name uses.
func (n Named) SortBy() string {
	if n.SortName != "" {
		return n.SortName
	}
	return n.Name
}
