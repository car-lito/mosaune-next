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
	Title string
	Year  int    // 0 when unknown
	Kind  string // KindFilm…
	// Href is an address of this server (a path starting with /) or, when
	// External, an https address of another site, opened in a new tab.
	Href     string
	External bool
	// Image is the path of an image served by this server, "" without.
	Image string
	// InLibrary: the library has it, and Href leads to its page there.
	InLibrary bool
}

// Illustrator gives the image of items of the index: a details source knows
// the posters of the films of the library.
type Illustrator interface {
	// Image returns the path of an image served by this server, or "". It
	// should answer from what it already knows, and stop when ctx ends.
	Image(ctx context.Context, e Entry) string
}

// Source is a Searcher as the search filters list it.
type Source struct {
	ID   string // identifier of the extension
	Name string
}

// FilmPages is the capability of showing any film of the details source,
// in the library or not, at <prefix>externe/<identifier of the source>.
// Films provides it; a details source links there the films it suggests or
// finds that are not in the library.
const FilmPages = "pages-film"
