package extension

import (
	"context"
	"errors"
)

// Collections group items of the library that belong together: a saga of
// films. A source knows some of them (Collector); the extension owning the
// items decides which are shown and how (CollectionOwner). A collection is
// named by its ID, qualified by the source ("tmdb:123"), never by its title.

// Collector may be implemented by a details source that knows collections.
// Both methods answer from what the source already holds on this server:
// they never wait for the network, and stop when ctx ends. The source may
// take a collection asked here as one to obtain soon, if it is wanted.
type Collector interface {
	// Collections gives those of ids it knows, by ID, without Overview nor
	// Backdrop.
	Collections(ctx context.Context, kind string, ids []string) map[string]Collection
	// Collection gives one with everything, for its own page.
	Collection(ctx context.Context, kind, id string) (Collection, bool)
}

// Collection is what a source says of a collection.
type Collection struct {
	Title    string
	Overview string
	Image    string // path of an image served by this server, "" without
	Backdrop string // likewise
	// Source is the name of the source, set by the kernel.
	Source string
	// Complete: Items are all the items of the collection the source knows
	// of. False when some were left out: they cannot be counted.
	Complete bool
	// Items with ID and Released when known. Local is set for the items of
	// the library with a confirmed match only. Unsure says that an item of
	// the library has this title but is not matched yet: it can be said
	// neither present nor missing.
	Items []CollectionItem
}

// CollectionItem is an item of a collection.
type CollectionItem struct {
	Result
	Unsure bool
}

// CollectionIllustrator may be implemented by a Collector that offers other
// pictures of its collections, for the user to choose from.
type CollectionIllustrator interface {
	// CollectionPictures lists those offered. It may wait for the network:
	// it is asked only when the user opens the choice.
	CollectionPictures(ctx context.Context, kind, id string) (CollectionPictures, error)
	// CollectionPicture gives the path of a picture by its Name, "" for a
	// name the source could not have given. It answers at once, from memory,
	// also for a picture that is no longer offered.
	CollectionPicture(kind, id, name string, wide bool) string
}

// CollectionPictures are the pictures offered for a collection, the
// preferred first.
type CollectionPictures struct {
	Posters, Backdrops []CollectionPicture
	Note               string // said with them: an old list, for instance
}

// CollectionPicture is one of them. Its Name is what the owner keeps of the
// choice; Image is the path of a small version, Label says it in words.
type CollectionPicture struct{ Name, Image, Label string }

// ErrNoPictures: no running source offers pictures for the collection.
var ErrNoPictures = errors.New("Aucune source ne propose d’image pour cette collection.")

// CollectionOwner may be implemented by the extension owning the items of a
// kind: it alone knows the collections the user hid or turned off.
type CollectionOwner interface {
	// CollectionWanted reports whether the collection is of use. It answers
	// at once, from memory, and must not call Services.
	CollectionWanted(kind, id string) bool
}

// CollectionNamer may be implemented by a CollectionOwner whose user can give
// a collection another title.
type CollectionNamer interface {
	// CollectionTitle is that title, "" without one. It answers at once, from
	// memory, and must not call Services.
	CollectionTitle(kind, id string) string
}

// CollectionPages is the capability of showing a collection of the details
// source at <prefix>collections/auto/<ID>, for one that is wanted
// (Services.CollectionWanted). Films provides it.
const CollectionPages = "pages-collection"
