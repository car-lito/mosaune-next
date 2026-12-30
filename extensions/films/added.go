package films

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"time"
)

// When each film was first seen by Mosaune. This is neither the date of the
// file (a film copied yesterday may carry a date of ten years ago) nor the
// release date. Kept apart from the index, which is rewritten at each scan:
// a disk not mounted for a day, or a return to an older version, loses
// nothing.
const addedFile = "ajouts.json"

type savedAdded struct {
	Format int                  `json:"format"`
	Films  map[string]addedFilm `json:"films"`
	// Before is the state of the last scan the collections could rely on, when
	// it is not Films: the scans since then were not whole.
	Before map[string]addedFilm `json:"before,omitzero"`
	// Seen are the films met since Before, which are not in it.
	Seen map[string]firstSeen `json:"seen,omitzero"`
}

// firstSeen is when a film was met first. A scan that was not whole may have
// taken it for another one, From, moved: it has its date until a whole scan
// tells.
type firstSeen struct {
	At   time.Time `json:"at"`
	From string    `json:"from,omitempty"`
}

type addedFilm struct {
	// Added is zero for a film already there when Mosaune began to keep this
	// date (0.15.0): it is unknown, not invented.
	Added    time.Time `json:"added"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func (r *running) loadAdded() (map[string]addedFilm, bool, error) {
	s, ok, err := r.readAdded()
	return s.Films, ok, err
}

func (r *running) readAdded() (s savedAdded, ok bool, err error) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, addedFile))
	if errors.Is(err, os.ErrNotExist) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 {
		return savedAdded{}, false, errors.New(addedFile + " illisible")
	}
	if s.Films == nil {
		s.Films = map[string]addedFilm{}
	}
	return s, true, nil
}

// known gives the films already dated. The caller holds r.scan.
func (r *running) known() map[string]addedFilm {
	r.mu.RLock()
	old := r.added
	r.mu.RUnlock()
	if old == nil && !r.addedBroken {
		// Films of the index written before these dates existed: unknown.
		old = map[string]addedFilm{}
		if saved, ok := r.load(); ok {
			for _, f := range saved.Films {
				old[f.ID] = addedFilm{Size: f.Size, Modified: f.Modified}
			}
		}
	}
	return old
}

// baseline is the state a move is told from: that of the last whole scan the
// collections followed. Taken before the new index is written.
func (r *running) baseline() map[string]addedFilm {
	if r.before != nil {
		return r.before
	}
	return r.known()
}

// mark is what a file keeps when it is moved or renamed.
type mark struct {
	size int64
	mod  int64
}

func markOf(size int64, modified time.Time) mark { return mark{size, modified.UnixNano()} }

// movedFilms gives the films certainly moved between two states, by their
// old identifier: a single one gone and a single one arrived have this size
// and date. An empty file, or one without a date, says too little.
func movedFilms(before map[string]addedFilm, found []Film) map[string]string {
	here := make(map[string]bool, len(found))
	for _, f := range found {
		here[f.ID] = true
	}
	gone := map[mark][]string{}
	for id, a := range before {
		if !here[id] && a.Size > 0 && !a.Modified.IsZero() {
			m := markOf(a.Size, a.Modified)
			gone[m] = append(gone[m], id)
		}
	}
	arrived := map[mark][]string{}
	for _, f := range found {
		if _, ok := before[f.ID]; !ok {
			m := markOf(f.Size, f.Modified)
			arrived[m] = append(arrived[m], f.ID)
		}
	}
	moved := map[string]string{}
	for m, was := range gone {
		if to := arrived[m]; len(was) == 1 && len(to) == 1 {
			moved[was[0]] = to[0]
		}
	}
	return moved
}

// followed notes that the collections rely on the last scan, or that they
// still rely on an earlier state.
func (r *running) followed(whole bool, base map[string]addedFilm, moved map[string]string, found []Film) {
	if r.addedBroken {
		return
	}
	same := maps.EqualFunc(base, r.added, func(a, b addedFilm) bool { return a.Size == b.Size && a.Modified.Equal(b.Modified) })
	if !whole {
		if r.before == nil && !same {
			r.before, r.addedUnsaved = base, true
		}
		return
	}
	// The dates are told again from the state before. Without scans that were
	// not whole in between, those just given are right.
	seen := r.seen
	r.seen = nil
	if r.before == nil {
		return
	}
	next := maps.Clone(r.added)
	here := make(map[string]bool, len(found))
	for _, f := range found {
		here[f.ID] = true
	}
	for id, s := range seen {
		a, ok := next[id]
		switch {
		case !ok:
		case !here[id] && s.From != "":
			delete(next, id) // perhaps never a film of its own
		default:
			// Taken for a film met since then too, and gone: it is that one.
			for range seen {
				was, ok := seen[s.From]
				if !ok || here[s.From] {
					break
				}
				s = was
			}
			a.Added = s.At
			next[id] = a
		}
	}
	for id, was := range base {
		to := moved[id]
		if to != "" {
			delete(next, id)
		} else {
			// Known again, should it come back or be found elsewhere.
			to = id
		}
		a, ok := next[to]
		if !ok {
			a = was
		}
		a.Added = was.Added
		next[to] = a
	}
	r.before, r.addedUnsaved = nil, true
	r.mu.Lock()
	r.added = next
	r.mu.Unlock()
}

// dateFilms completes the dates after a scan; saveAdded writes them, once
// the collections followed the films moved, so that an interruption loses
// none. The caller holds r.scan, not r.mu.
func (r *running) dateFilms(found []Film, now time.Time) {
	if r.addedBroken {
		return // kept as it is, never written over
	}
	old, base := r.known(), r.baseline()
	seen := maps.Clone(r.seen)
	if seen == nil {
		seen = map[string]firstSeen{}
	}
	next := make(map[string]addedFilm, len(old)+len(found))
	for id, a := range old {
		next[id] = a
	}
	here := make(map[string]bool, len(found))
	for _, f := range found {
		here[f.ID] = true
	}
	// A file moved or renamed has another identifier but is not a new film:
	// it keeps its date, when a single film gone and a single new one have this
	// size and date.
	gone := map[mark][]string{}
	for id, a := range next {
		if !here[id] {
			m := markOf(a.Size, a.Modified)
			gone[m] = append(gone[m], id)
		}
	}
	// Two new files alike could each be the one moved: none takes the date.
	arrived := map[mark]int{}
	for _, f := range found {
		_, ok := next[f.ID]
		if _, back := base[f.ID]; !ok && !back {
			arrived[markOf(f.Size, f.Modified)]++
		}
	}
	changed := r.added == nil
	for _, f := range found {
		a, ok := next[f.ID]
		if ok && a.Size == f.Size && a.Modified.Equal(f.Modified) {
			continue
		}
		if was, back := base[f.ID]; !ok && back {
			a.Added = was.Added // taken for moved, and not
		} else if !ok {
			s, again := seen[f.ID]
			if !again {
				s.At = now
			}
			a.Added = s.At
			m := markOf(f.Size, f.Modified)
			if ids := gone[m]; len(ids) == 1 && arrived[m] == 1 {
				a.Added = next[ids[0]].Added
				if !again {
					s.From = ids[0]
				}
				delete(next, ids[0])
			}
			seen[f.ID] = s
		}
		a.Size, a.Modified = f.Size, f.Modified
		next[f.ID] = a
		changed = true
	}
	if !changed {
		return
	}
	// The dates of films gone are kept (a disk may come back), within the
	// size of a library.
	if len(next) > 2*r.limits.MaxFilms {
		for id := range next {
			if !here[id] {
				delete(next, id)
			}
		}
	}
	r.mu.Lock()
	r.added = next
	r.mu.Unlock()
	if len(seen) > 2*r.limits.MaxFilms {
		maps.DeleteFunc(seen, func(id string, _ firstSeen) bool { return !here[id] })
	}
	r.seen, r.addedUnsaved = seen, true
}

// saveAdded writes the dates if they are not yet. The caller holds r.scan.
func (r *running) saveAdded() {
	if r.addedBroken || !r.addedUnsaved {
		return
	}
	r.mu.RLock()
	next := r.added
	r.mu.RUnlock()
	s := savedAdded{Format: 1, Films: next, Before: r.before}
	if r.before != nil {
		s.Seen = r.seen
	}
	raw, err := json.Marshal(s)
	if err == nil {
		err = writeFile(r.env.Data, addedFile, raw)
	}
	r.addedUnsaved = err != nil // tried again at the next scan, even without a new film
	if err != nil {
		r.env.Log.Printf("dates d’ajout : %v", err)
	}
}
