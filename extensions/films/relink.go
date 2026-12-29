package films

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
)

// A film that takes the place of another does so in every collection, each a
// file of its own. What is to be done is written first: after an error or an
// interruption, it is finished at the next occasion, and once only.
const relinkFile = "reprise.json" // beside the collections

type savedRelinks struct {
	Format      int               `json:"format"`
	Collections map[string]relink `json:"collections"`
}

// relink is still to be done in one collection. Nothing else changes that
// collection before: at another revision, it was done.
type relink struct {
	Revision int               `json:"revision"`
	Moved    map[string]string `json:"moved"` // identifiers, from the old to the new
}

// errManualLater: decided and written down, but not done everywhere yet.
var errManualLater = errors.New("Votre choix est enregistré, mais une de vos collections n’a pas pu être écrite dans le volume. Mosaune terminera dès que possible.")

// errManualPending refuses what would come before an earlier replacement, not
// finished yet. Unlike errManualLater, nothing is kept of what was asked.
var errManualPending = errors.New("Un film remplacé plus tôt n’a pas encore pu l’être dans toutes vos collections : votre demande n’est pas enregistrée. Réessayez dans un moment. Si cela continue, vérifiez l’espace libre et les droits du volume.")

// loadRelinks reads what an earlier run left, and finishes it.
func (r *running) loadRelinks() {
	s := &r.manual
	s.pending = nil
	name := filepath.Join(r.env.Data, manualDir, relinkFile)
	raw, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var saved savedRelinks
	ok := err == nil && json.Unmarshal(raw, &saved) == nil && saved.Format == 1
	for _, p := range saved.Collections {
		for old, now := range p.Moved {
			ok = ok && filmID.MatchString(old) && filmID.MatchString(now)
		}
	}
	if !ok {
		// Put aside, not lost: the films it names stay said not found.
		r.env.Log.Printf("collections : %s illisible, mis de côté", relinkFile)
		_ = os.Rename(name, name+".illisible")
		return
	}
	s.pending = saved.Collections
	if err := r.finishRelinks(); err != nil {
		r.env.Log.Printf("collections : remplacement à terminer : %v", err)
	}
}

// saveRelinks writes what is to be done, or removes the file when nothing is.
func (r *running) saveRelinks(pending map[string]relink) error {
	dir := filepath.Join(r.env.Data, manualDir)
	if len(pending) == 0 {
		if err := os.Remove(filepath.Join(dir, relinkFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	raw, err := json.Marshal(savedRelinks{Format: 1, Collections: pending})
	if err != nil {
		return err
	}
	return writeFile(dir, relinkFile, raw)
}

// relink puts films in the place of others, by identifier, everywhere. The
// caller holds writing. With errManualLater, the change is certain but not
// finished; with another error, nothing changed.
func (r *running) relink(moved map[string]string) error {
	s := &r.manual
	late := r.finishRelinks()
	pending := maps.Clone(s.pending)
	if pending == nil {
		pending = map[string]relink{}
	}
	added := false
	// after is what still waits, followed by the new change.
	after := func(was relink, revision int) relink {
		p := relink{Revision: revision, Moved: map[string]string{}}
		for old, now := range was.Moved {
			if to := moved[now]; to != "" {
				now, added = to, true
			}
			p.Moved[old] = now
		}
		return p
	}
	for id, was := range pending {
		if _, broken := s.get(id); !broken {
			continue
		}
		// It cannot be read for now: any of these films may be in it.
		p := after(was, was.Revision)
		for old, now := range moved {
			if p.Moved[old] == "" {
				p.Moved[old], added = now, true
			}
		}
		pending[id] = p
	}
	for _, c := range s.list() {
		was, waiting := pending[c.ID]
		p := after(was, c.Revision)
		take := func(id string) {
			if to := moved[id]; to != "" && p.Moved[id] == "" {
				p.Moved[id], added = to, true
			}
		}
		take(c.Poster.Film)
		take(c.Backdrop.Film)
		for _, m := range c.Films {
			take(m.ID)
		}
		if waiting || len(p.Moved) > 0 {
			pending[c.ID] = p
		}
	}
	if !added {
		return late
	}
	if err := r.saveRelinks(pending); err != nil {
		return err
	}
	s.pending = pending
	return r.finishRelinks()
}

// finishRelinks does what is still to be done. The caller holds writing, or
// is alone. Collections that cannot be read wait without being an error.
func (r *running) finishRelinks() error {
	s := &r.manual
	if len(s.pending) == 0 {
		return nil
	}
	var failed error
	left := map[string]relink{}
	for id, p := range s.pending {
		c, broken := s.get(id)
		if broken {
			left[id] = p
			continue
		}
		if c == nil || c.Revision != p.Revision {
			continue // deleted, or done just before an interruption
		}
		if err := r.saveManual(id, r.relinked(c, p.Moved)); err != nil {
			r.env.Log.Printf("collection %s : %v", id, err)
			left[id], failed = p, errManualLater
		}
	}
	if len(left) < len(s.pending) {
		// Should this write fail, the revisions say what was done.
		if err := r.saveRelinks(left); err != nil {
			r.env.Log.Printf("collections : %v", err)
		}
	}
	s.pending = left
	return failed
}

// relinked is the collection with the new films in the place of the old. A
// film already there keeps one place only.
func (r *running) relinked(was *savedCollection, moved map[string]string) *savedCollection {
	c := was.next()
	seen := make(map[string]bool, len(c.Films))
	kept := c.Films[:0]
	for _, m := range c.Films {
		if to := moved[m.ID]; to != "" {
			if now, ok := r.member(to); ok {
				m = now
			} else {
				m.ID = to
			}
		}
		if !seen[m.ID] {
			seen[m.ID] = true
			kept = append(kept, m)
		}
	}
	c.Films = kept
	for _, p := range []*savedPicture{&c.Poster, &c.Backdrop} {
		if to := moved[p.Film]; to != "" {
			p.Film = to
		}
	}
	return c
}
