package extension

import "context"

// What a running extension may add to the kernel's search, besides the items
// it publishes in the index. The kernel checks, on the Running value, which
// of these interfaces it implements.

// Searcher searches outside the library: an online source such as TMDB. Its
// results appear in the search under its name, and the search filters can
// leave it out.
type Searcher interface {
	// SearchName is shown in the search ("TMDB").
	SearchName() string
	// Search returns at most limit results for the words typed. ctx carries
	// the time allowed: the kernel stops waiting when it ends and ignores a
	// later answer, so Search should stop then too. An error is shown in
	// place of results.
	Search(ctx context.Context, text string, limit int) ([]Result, error)
}

// Result is one result of a Searcher.
type Result struct {
	// ID identifies the thing for its source, qualified by it ("tmdb:42"),
	// "" when it does not say. Of a Suggest or a List, the kernel drops an ID
	// qualified otherwise.
	ID       string
	Title    string
	Year     int    // 0 when unknown
	Released string // "2026-03-04", "" when unknown
	Kind     string // KindFilm…
	// Href is an address of this server (a path starting with /) or, when
	// External, an https address of another site, opened in a new tab.
	Href     string
	External bool
	// Image is the path of an image served by this server, "" without.
	Image string
	// InLibrary: the library has it, and Href leads to its page there. The
	// kernel checks it against its index: a result whose Href is the page of
	// an item of the index is shown once, as that item (its title, its
	// image), among the items of the library; any other result is shown as
	// not in the library, whatever InLibrary says.
	InLibrary bool
	// Local, in a List only: the page of the item of the library it is now.
	// The other fields stay those of the thing itself, so that it can still
	// be shown when it is no longer that item. The kernel drops an address
	// that is not the page of an item of its index.
	Local string
}

// KindSearcher may be implemented by a Searcher: the kinds of items its
// results are (KindFilm…). A search started from a section checks, among the
// sources, those of the kind the section lists, and only them; a Searcher
// that does not say is checked only outside the sections.
type KindSearcher interface {
	SearchKinds() []string
}

// FilteredSearcher may be implemented by a KindSearcher finding items of
// several kinds (TMDB: films and actors): the kernel then asks it only for
// the kinds checked in the filters, among those it says it finds. Search is
// still called when none of them is checked.
type FilteredSearcher interface {
	// SearchOf is Search restricted to kinds, never empty. The kernel drops
	// the results of another kind.
	SearchOf(ctx context.Context, text string, kinds []string, limit int) ([]Result, error)
}

// Illustrator gives the image of items of the index: a details source knows
// the posters of the films of the library.
type Illustrator interface {
	// Image returns the path of an image served by this server, or "". It
	// should answer from what it already knows, and stop when ctx ends.
	Image(ctx context.Context, e Entry) string
}

// BackdropIllustrator is an Illustrator that also gives a wide picture of an
// item, to put behind a page. It may read it from the disk: it is asked for a
// few items at a time, never for a whole list.
type BackdropIllustrator interface {
	Backdrop(ctx context.Context, e Entry) string
}

// Portraitist gives the portraits of the people named in Facts, by Named.ID.
// It answers from what it already knows, many at a time.
type Portraitist interface {
	// Portraits returns paths of images served by this server; a person
	// without one is left out.
	Portraits(ctx context.Context, people []string) map[string]string
}

// Source is a Searcher as the search filters list it.
type Source struct {
	ID   string // identifier of the extension
	Name string
	// Kinds are the kinds of its results (KindSearcher), valid and without
	// repeats; nil when it does not say.
	Kinds []string
}

// Covers tells whether the source says it finds items of this kind.
func (s Source) Covers(kind string) bool {
	for _, k := range s.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// FilmPages is the capability of showing any film of the details source,
// in the library or not, at <prefix>externe/<identifier of the source>.
// Films provides it; a details source links there the films it suggests or
// finds that are not in the library.
const FilmPages = "pages-film"

// PersonPages is the capability of showing a person known to the details
// source (actor, director…), at <prefix>personne/<identifier of the
// source>. Films provides it; the source fills the page through fiche.js
// (element data-mosaune-fiche-personne, with data-reference) and links there
// the people of its cast rows and the actors it publishes in the index, so
// that a person has one address whatever leads to it.
const PersonPages = "pages-personne"
