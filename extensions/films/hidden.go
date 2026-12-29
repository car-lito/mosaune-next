package films

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"mosaune/internal/extension"
)

// What the user decided of the automatic collections: all of them off, or
// some hidden. It is kept here and not by the source, so that removing the
// source, its key or its cache loses nothing. A collection stays hidden
// whatever happens to its films, until the user shows it again.
const autoFile = "collections-auto.json"

type hiddenCollection struct {
	Name     string `json:"name"` // for the list of the hidden ones, without the source
	Revision int    `json:"revision"`
}

type savedAuto struct {
	Format   int                         `json:"format"`
	Enabled  *bool                       `json:"enabled"`
	Revision int                         `json:"revision"` // of enabled
	Hidden   map[string]hiddenCollection `json:"hidden"`
	// Revisions of those shown again: a form older than that is refused.
	Removed map[string]int `json:"removed,omitempty"`
}

// collectionRef is the form of a collection named by its source.
var collectionRef = regexp.MustCompile(`^[a-z0-9-]{1,40}:[A-Za-z0-9_-]{1,40}$`)

// autoChoices has its own lock, never held while calling the kernel: the
// kernel asks CollectionWanted at any moment.
type autoChoices struct {
	mu sync.RWMutex
	// saved is replaced, never changed in place.
	saved savedAuto
	// broken: the file cannot be read. It is kept as it is, and automatic
	// collections are suspended: one that was hidden must not come back.
	broken bool
}

func parseAuto(raw []byte) (savedAuto, error) {
	var s savedAuto
	bad := errors.New(autoFile + " illisible")
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 || s.Enabled == nil || s.Revision < 0 {
		return savedAuto{}, bad
	}
	for id, h := range s.Hidden {
		if !collectionRef.MatchString(id) || h.Revision < 1 {
			return savedAuto{}, bad
		}
	}
	for id, n := range s.Removed {
		if !collectionRef.MatchString(id) || n < 1 {
			return savedAuto{}, bad
		}
	}
	return s, nil
}

func (r *running) loadAuto() {
	on := true
	r.auto.saved = savedAuto{Format: 1, Enabled: &on}
	raw, err := os.ReadFile(filepath.Join(r.env.Data, autoFile))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil {
		var s savedAuto
		if s, err = parseAuto(raw); err == nil {
			r.auto.saved = s
			return
		}
	}
	r.auto.broken = true
	r.env.Log.Printf("collections automatiques suspendues : %v", err)
}

// choices returns the choices as they are now; ok is false when they could
// not be read.
func (a *autoChoices) choices() (savedAuto, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.saved, !a.broken
}

func (s savedAuto) wants(id string) bool {
	_, hidden := s.Hidden[id]
	return *s.Enabled && !hidden
}

func (s savedAuto) revisionOf(id string) int {
	if h, ok := s.Hidden[id]; ok {
		return h.Revision
	}
	return s.Removed[id]
}

// CollectionWanted implements extension.CollectionOwner.
func (r *running) CollectionWanted(kind, id string) bool {
	s, ok := r.auto.choices()
	return ok && kind == extension.KindFilm && s.wants(id)
}

var (
	errAutoOld    = errors.New("Ce choix a changé depuis l’affichage de cette page. Rechargez-la et recommencez.")
	errAutoBroken = errors.New("Le fichier " + autoFile + " est illisible. Il est gardé tel quel et les collections automatiques sont suspendues : une collection masquée pourrait sinon réapparaître. Réparez-le ou retirez-le du volume, puis redémarrez Mosaune.")
)

// writeAuto changes the choices: change gets a copy and refuses with an
// error. The revision is checked there, under the lock that covers the
// write.
func (r *running) writeAuto(change func(*savedAuto) error) error {
	r.auto.mu.Lock()
	defer r.auto.mu.Unlock()
	if r.auto.broken {
		return errAutoBroken
	}
	was := r.auto.saved
	next := savedAuto{Format: 1, Enabled: was.Enabled, Revision: was.Revision, Hidden: map[string]hiddenCollection{}, Removed: map[string]int{}}
	for k, v := range was.Hidden {
		next.Hidden[k] = v
	}
	for k, v := range was.Removed {
		next.Removed[k] = v
	}
	if err := change(&next); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(r.env.Data, autoFile, raw); err != nil {
		return err
	}
	r.auto.saved = next
	return nil
}

func (r *running) setAuto(revision int, on bool) error {
	return r.writeAuto(func(s *savedAuto) error {
		if s.Revision != revision || *s.Enabled == on {
			return errAutoOld
		}
		s.Enabled, s.Revision = &on, revision+1
		return nil
	})
}

// hideCollection hides id. switched is the revision of the switch when the
// request was read: turned off since, even if on again, it is refused.
func (r *running) hideCollection(id, name string, revision, switched int) error {
	return r.writeAuto(func(s *savedAuto) error {
		if _, hidden := s.Hidden[id]; hidden || !*s.Enabled || s.Revision != switched || s.revisionOf(id) != revision {
			return errAutoOld
		}
		delete(s.Removed, id)
		s.Hidden[id] = hiddenCollection{Name: name, Revision: revision + 1}
		return nil
	})
}

func (r *running) showCollection(id string, revision int) error {
	return r.writeAuto(func(s *savedAuto) error {
		if _, hidden := s.Hidden[id]; !hidden || s.revisionOf(id) != revision {
			return errAutoOld
		}
		delete(s.Hidden, id)
		s.Removed[id] = revision + 1
		return nil
	})
}
