package extension

import "context"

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
	Released   string  // "2001-12-19", or "" when unknown
	Minutes    int     // running time
	Rating     float64 // out of 10
	Votes      int     // number of votes behind Rating
	Genres     []string
	Collection string // the saga it belongs to
	Directors  []Named
	Actors     []Named // the most important first
}

// Named is a person as the source identifies them: ID is the reference of
// their page (PersonPages), so that two people of the same name stay two.
type Named struct{ ID, Name string }
