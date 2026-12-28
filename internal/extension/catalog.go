package extension

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

// The kernel keeps an index of what the server holds: the search reads it,
// and so do the extensions that need to know what is in the library (a
// details source marking the suggested films already there). Each extension
// publishes its own items; they leave the index when it is removed.

// Kinds of items. A section declares the kind it lists (Section.Lists): a
// search started from its pages is limited to that kind.
const KindFilm = "film"

// KindActor is a person who plays in a film of the library. A details
// source publishes them; their page is given by PersonPages.
const KindActor = "acteur"

// Item is one thing of the library, as an extension publishes it.
type Item struct {
	ID    string // stable within the extension: letters, digits, _ and -, at most 64
	Kind  string // KindFilm…
	Title string // as shown
	// SortTitle, when set, is the title the order by title uses (a person
	// sorted by family name, a film without its number…); "" sorts by Title.
	SortTitle string
	Year      int // 0 when unknown
	// YearChosen: Year was set by the user, even to 0 (unknown); a source of
	// details does not put its own in its place.
	YearChosen bool
	// Other titles the search also finds, for example the title read from
	// the folder when the user changed it.
	Other []string
	// Path of the item's page, relative to /x/<id>/.
	Path string
	// Page, when set, is the address of the item's page on this server
	// (starting with /) when another extension shows it: a person found by
	// the details source has its page in Films (PersonPages). Path is then
	// ignored.
	Page string
}

// Entry is an item of the index with its full addresses.
type Entry struct {
	Item
	Ref  string // "<extension>/<item id>": stable as long as both stay
	Href string // "/x/<extension>/<path>"
	// Version changes whenever the item changes (title, year, other
	// titles, page), and when it comes back after leaving the index (even
	// identical, after a reinstallation or a restart); it stays while the
	// item stays. A write decided from an entry checks it with
	// Services.CommitEntry.
	Version string
}

// ErrEntryChanged is returned by Services.CommitEntry when the item changed
// or left the index since it was read.
var ErrEntryChanged = errors.New("élément de l’index modifié ou retiré")

// Catalog is the part of the index an extension writes.
type Catalog interface {
	// Publish replaces every item of the calling extension. Items with an
	// invalid identifier or kind, without title, or repeated, are left out.
	// Once the extension is removed, calls change nothing.
	Publish(items []Item)
}

var itemID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidItemID reports whether id can identify an item.
func ValidItemID(id string) bool { return itemID.MatchString(id) }

// Accented Latin letters folded for comparisons, without an extra
// dependency.
var unaccent = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a", "å", "a", "æ", "ae",
	"ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ì", "i", "ñ", "n",
	"ô", "o", "ö", "o", "ó", "o", "ò", "o", "õ", "o", "ø", "o", "œ", "oe",
	"ù", "u", "û", "u", "ü", "u", "ú", "u", "ÿ", "y", "ß", "ss",
)

// Fold is the form under which titles are compared: no case, no accents,
// letters and digits only, words separated by one space: "Fast & Furious"
// folds to "fast furious".
func Fold(s string) string {
	s = unaccent.Replace(strings.ToLower(s))
	var b strings.Builder
	space := false
	for _, c := range s {
		switch {
		case unicode.IsLetter(c) || unicode.IsDigit(c):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(c)
			space = false
		default:
			space = true
		}
	}
	return b.String()
}
