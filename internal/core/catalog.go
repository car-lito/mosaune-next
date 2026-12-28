package core

import (
	"crypto/rand"
	"encoding/hex"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"mosaune/internal/extension"
)

// catalog is the kernel's index of what the server holds. Each running
// extension publishes its items through its own publisher; removing the
// extension closes the publisher and takes its items out, so that a late
// call from a stopping extension changes nothing.
//
// It has its own lock, never held while calling an extension: Publish may
// be called from Start, while the extensions lock is held.
type catalog struct {
	mu     sync.RWMutex
	byExt  map[string][]indexed
	byRef  map[string]indexed
	byHref map[string]extension.Entry   // the page of each item
	byKind map[string][]extension.Entry // sorted by title
	all    []indexed                    // sorted by title
	boot   string                       // random, chosen at the start of the process
	seq    uint64                       // presences given so far
}

// indexed is an entry with the folded forms the search compares.
type indexed struct {
	extension.Entry
	title    string   // folded title
	words    []string // folded words of the title and of the other titles
	sort     string   // sort key of the title
	content  string   // sum of the fields of the item
	presence string   // kept while the item stays in the index
}

func newCatalog() *catalog {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	return &catalog{byExt: map[string][]indexed{}, byRef: map[string]indexed{}, byKind: map[string][]extension.Entry{},
		boot: hex.EncodeToString(b[:]) + "-"}
}

// publisher is the Catalog given to one start of one extension.
type publisher struct {
	c      *catalog
	ext    string
	closed bool // under c.mu
}

const maxItemTitle = 300

func (p *publisher) Publish(items []extension.Item) {
	list := make([]indexed, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		it.Title = strings.TrimSpace(it.Title)
		// A sort title that cannot be used is dropped: the item is sorted by
		// its title.
		if it.SortTitle = strings.TrimSpace(it.SortTitle); !utf8.ValidString(it.SortTitle) || utf8.RuneCountInString(it.SortTitle) > maxItemTitle || !cleanText(it.SortTitle) {
			it.SortTitle = ""
		}
		if !extension.ValidItemID(it.ID) || !extension.ValidKind(it.Kind) || seen[it.ID] ||
			it.Title == "" || !utf8.ValidString(it.Title) || utf8.RuneCountInString(it.Title) > maxItemTitle ||
			strings.Contains(it.Path, "//") || strings.Contains(it.Path, "..") || strings.Contains(it.Page, "//") {
			continue
		}
		page := sectionHref(p.ext, it.Path)
		if it.Page != "" {
			page, it.Path = it.Page, ""
		}
		href, ok := localPath(page)
		if !ok || !cleanText(it.Title) {
			continue
		}
		seen[it.ID] = true
		it.Other = append([]string(nil), it.Other...)
		e := indexed{Entry: extension.Entry{Item: it, Ref: p.ext + "/" + it.ID, Href: href}, content: itemVersion(it)}
		e.title = extension.Fold(it.Title)
		e.sort = sortKey(it.Title)
		if it.SortTitle != "" {
			e.sort = sortKey(it.SortTitle)
		}
		words := strings.Fields(e.title)
		for _, o := range it.Other {
			if utf8.RuneCountInString(o) <= maxItemTitle {
				words = append(words, strings.Fields(extension.Fold(o))...)
			}
		}
		e.words = words
		list = append(list, e)
	}
	p.c.mu.Lock()
	defer p.c.mu.Unlock()
	if p.closed {
		return
	}
	for i := range list {
		list[i].presence = p.c.presenceOf(list[i].Ref)
		list[i].Version = list[i].presence + "." + list[i].content
	}
	p.c.byExt[p.ext] = list
	p.c.rebuild()
}

// presenceOf is called with the write lock held, before rebuild: an item
// still in the index keeps its presence; one that appears, or comes back
// after leaving the index (republished without it, its extension removed or
// reinstalled), gets a new one. The start of the process is part of it, so
// that a version read before a restart is never taken for a later one.
func (c *catalog) presenceOf(ref string) string {
	if old, ok := c.byRef[ref]; ok {
		return old.presence
	}
	c.seq++
	return c.boot + strconv.FormatUint(c.seq, 36)
}

// itemVersion sums up what an item says: it changes with any of its fields.
func itemVersion(it extension.Item) string {
	h := fnv.New64a()
	for _, part := range append([]string{it.ID, it.Kind, it.Title, strconv.Itoa(it.Year), strconv.FormatBool(it.YearChosen), it.Path, it.Page, it.SortTitle}, it.Other...) {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

// commit runs f while the item is still at version, under the read lock:
// no publication nor removal can change the index until f returns.
func (c *catalog) commit(ref, version string, f func() error) error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.byRef[ref]
	if !ok || e.Version != version {
		return extension.ErrEntryChanged
	}
	return f()
}

// withdraw closes a publisher and removes its items.
func (c *catalog) withdraw(p *publisher) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p.closed = true
	delete(c.byExt, p.ext)
	c.rebuild()
}

// rebuild is called with the write lock held. The slices it replaces may
// still be read by callers of Library: they are never changed in place.
func (c *catalog) rebuild() {
	var all []indexed
	for _, list := range c.byExt {
		all = append(all, list...)
	}
	sort.SliceStable(all, func(i, j int) bool { return before(all[i], all[j]) })
	byRef := make(map[string]indexed, len(all))
	byHref := make(map[string]extension.Entry, len(all))
	byKind := map[string][]extension.Entry{}
	for _, e := range all {
		byRef[e.Ref] = e
		if _, taken := byHref[e.Href]; !taken {
			byHref[e.Href] = e.Entry
		}
		byKind[e.Kind] = append(byKind[e.Kind], e.Entry)
	}
	c.all, c.byRef, c.byHref, c.byKind = all, byRef, byHref, byKind
}

func before(a, b indexed) bool {
	if a.sort != b.sort {
		return a.sort < b.sort
	}
	if a.Year != b.Year {
		return a.Year < b.Year
	}
	return a.Ref < b.Ref
}

// Leading articles ignored by the order: "Le Mépris" comes at M.
var articles = []string{"le ", "la ", "les ", "l ", "un ", "une ", "des ", "the ", "a ", "an "}

func sortKey(title string) string {
	key := extension.Fold(title)
	for _, a := range articles {
		if rest, ok := strings.CutPrefix(key, a); ok && rest != "" {
			return rest
		}
	}
	return key
}

func (c *catalog) library(kind string) []extension.Entry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.byKind[kind]
}

func (c *catalog) entry(ref string) (extension.Entry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.byRef[ref]
	return e.Entry, ok
}

// at returns the item whose page is href (a normalized local path).
func (c *catalog) at(href string) (extension.Entry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.byHref[href]
	return e, ok
}

// query is a search: words typed and filters.
type query struct {
	Text     string
	Kinds    map[string]bool // kinds searched; nil for every kind
	From, To int             // years, 0 for no bound
	Order    string          // orderRelevance, orderTitle, orderRecent, orderOldest
}

const (
	orderRelevance = "pertinence"
	orderTitle     = "titre"
	orderRecent    = "recent"
	orderOldest    = "ancien"
)

// search returns the matching entries. Every word typed must start a word
// of the title or of another title of the item. Relevance puts the exact
// title first, then titles starting with the words typed.
func (c *catalog) search(q query) []extension.Entry {
	words := strings.Fields(extension.Fold(q.Text))
	full := strings.Join(words, " ")
	c.mu.RLock()
	defer c.mu.RUnlock()
	type hit struct {
		e     indexed
		score int
	}
	var hits []hit
	for _, e := range c.all {
		if q.Kinds != nil && !q.Kinds[e.Kind] {
			continue
		}
		if (q.From != 0 || q.To != 0) && e.Year == 0 {
			continue
		}
		if (q.From != 0 && e.Year < q.From) || (q.To != 0 && e.Year > q.To) {
			continue
		}
		if !matches(e.words, words) {
			continue
		}
		score := 2
		switch {
		case full == "":
		case e.title == full:
			score = 0
		case strings.HasPrefix(e.title, full):
			score = 1
		}
		hits = append(hits, hit{e, score})
	}
	order := q.Order
	if order == orderRelevance && full == "" {
		order = orderTitle
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		switch order {
		case orderRelevance:
			if a.score != b.score {
				return a.score < b.score
			}
		case orderRecent, orderOldest:
			if a.e.Year != b.e.Year {
				// Unknown years last in both orders.
				if a.e.Year == 0 || b.e.Year == 0 {
					return b.e.Year == 0
				}
				return (a.e.Year > b.e.Year) == (order == orderRecent)
			}
		}
		return before(a.e, b.e)
	})
	out := make([]extension.Entry, len(hits))
	for i, h := range hits {
		out[i] = h.e.Entry
	}
	return out
}

func matches(have, want []string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			if strings.HasPrefix(h, w) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
