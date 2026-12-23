package films

import (
	"encoding/json"
	"errors"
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
}

type addedFilm struct {
	// Added is zero for a film already there when Mosaune began to keep this
	// date (0.15.0): it is unknown, not invented.
	Added    time.Time `json:"added"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func (r *running) loadAdded() (map[string]addedFilm, bool, error) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, addedFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var s savedAdded
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 {
		return nil, false, errors.New(addedFile + " illisible")
	}
	if s.Films == nil {
		s.Films = map[string]addedFilm{}
	}
	return s.Films, true, nil
}

// noteAdded completes the dates after a scan, and writes them if they
// changed. The caller holds r.scan, not r.mu.
func (r *running) noteAdded(found []Film, now time.Time) {
	if r.addedBroken {
		return // kept as it is, never written over
	}
	r.mu.RLock()
	old := r.added
	r.mu.RUnlock()
	next := make(map[string]addedFilm, len(old)+len(found))
	for id, a := range old {
		next[id] = a
	}
	first := time.Time{}
	if old == nil {
		// Films of the index written before these dates existed: unknown.
		if saved, ok := r.load(); ok {
			for _, f := range saved.Films {
				next[f.ID] = addedFilm{Added: first, Size: f.Size, Modified: f.Modified}
			}
		}
	}
	here := make(map[string]bool, len(found))
	for _, f := range found {
		here[f.ID] = true
	}
	// A file moved or renamed has another identifier but is not a new film:
	// it keeps its date, when a single film gone and a single new one have this
	// size and date.
	type mark struct {
		size int64
		mod  int64
	}
	gone := map[mark][]string{}
	for id, a := range next {
		if !here[id] {
			m := mark{a.Size, a.Modified.UnixNano()}
			gone[m] = append(gone[m], id)
		}
	}
	// Two new files alike could each be the one moved: none takes the date.
	arrived := map[mark]int{}
	for _, f := range found {
		if _, ok := next[f.ID]; !ok {
			arrived[mark{f.Size, f.Modified.UnixNano()}]++
		}
	}
	changed := old == nil || r.addedUnsaved
	for _, f := range found {
		a, ok := next[f.ID]
		if ok && a.Size == f.Size && a.Modified.Equal(f.Modified) {
			continue
		}
		if !ok {
			a.Added = now
			m := mark{f.Size, f.Modified.UnixNano()}
			if ids := gone[m]; len(ids) == 1 && arrived[m] == 1 {
				a.Added = next[ids[0]].Added
				delete(next, ids[0])
			}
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
	raw, err := json.Marshal(savedAdded{Format: 1, Films: next})
	if err == nil {
		err = writeFile(r.env.Data, addedFile, raw)
	}
	r.addedUnsaved = err != nil // tried again at the next scan, even without a new film
	if err != nil {
		r.env.Log.Printf("dates d’ajout : %v", err)
	}
	r.mu.Lock()
	r.added = next
	r.mu.Unlock()
}
