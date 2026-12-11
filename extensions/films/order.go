package films

import (
	"sort"
	"strings"
)

// Leading articles ignored by the sort: "Le Mépris" is sorted at M.
var articles = []string{"le ", "la ", "les ", "l'", "l’", "un ", "une ", "des ", "the ", "a ", "an "}

// Accented Latin letters folded for the sort, without an extra dependency.
var unaccent = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a", "å", "a", "æ", "ae",
	"ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ì", "i", "ñ", "n",
	"ô", "o", "ö", "o", "ó", "o", "ò", "o", "õ", "o", "ø", "o", "œ", "oe",
	"ù", "u", "û", "u", "ü", "u", "ú", "u", "ÿ", "y", "ß", "ss",
)

// SortKey is the classement rule: case, accents and a leading article do not
// count.
func SortKey(title string) string {
	key := unaccent.Replace(strings.ToLower(strings.TrimSpace(title)))
	for _, a := range articles {
		if rest, ok := strings.CutPrefix(key, a); ok && rest != "" {
			return rest
		}
	}
	return key
}

// Sort orders films by title, then year, then path.
func Sort(films []Film) {
	sort.SliceStable(films, func(i, j int) bool {
		a, b := SortKey(films[i].Title), SortKey(films[j].Title)
		if a != b {
			return a < b
		}
		if films[i].Year != films[j].Year {
			return films[i].Year < films[j].Year
		}
		return films[i].Path < films[j].Path
	})
}
