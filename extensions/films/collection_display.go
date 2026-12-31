package films

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// How the page of an automatic collection is shown. It is not in
// collections-auto.json: an earlier version, which rewrites that file whole,
// would drop it. Losing or not reading it hides nothing: the collections are
// then shown as their source gives them.
const displayFile = "collections-affichage.json"

// savedDisplay: Shared are the choices common to everyone. Those of an
// account would go beside them, over them.
type savedDisplay struct {
	Format int                          `json:"format"`
	Shared map[string]collectionDisplay `json:"shared"` // by qualified ID, "tmdb:123"
}

// collectionDisplay has one block for each choice, with its own revision; nil
// for one never made. The blocks are replaced, never changed in place.
type collectionDisplay struct {
	Absent   *absentDisplay `json:"absent,omitempty"`
	Texts    *autoTexts     `json:"texts,omitempty"`
	Poster   *autoPicture   `json:"poster,omitempty"`
	Backdrop *autoPicture   `json:"backdrop,omitempty"`
}

type absentDisplay struct {
	Hidden   *bool `json:"hidden"` // never nil once read
	Revision int   `json:"revision"`
}

func (a *absentDisplay) hidden() bool { return a != nil && *a.Hidden }
func (a *absentDisplay) revision() int {
	if a == nil {
		return 0
	}
	return a.Revision
}

type displayChoices struct {
	mu     sync.RWMutex
	saved  savedDisplay // replaced, never changed in place
	broken bool         // the file cannot be read: kept as it is
}

var errDisplayBroken = errors.New("Le fichier " + displayFile + " est illisible. Il est gardé tel quel ; les collections automatiques sont montrées sans vos modifications, avec tous leurs films. Réparez-le ou retirez-le du volume, puis redémarrez Mosaune.")

func parseDisplay(raw []byte) (savedDisplay, error) {
	var s savedDisplay
	bad := errors.New(displayFile + " illisible")
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 || s.Shared == nil {
		return savedDisplay{}, bad
	}
	for id, c := range s.Shared {
		if !collectionRef.MatchString(id) || c == (collectionDisplay{}) {
			return savedDisplay{}, bad
		}
		if a := c.Absent; a != nil && (a.Hidden == nil || a.Revision < 1) {
			return savedDisplay{}, bad
		}
		if !c.Texts.valid() || !c.Poster.valid(id) || !c.Backdrop.valid(id) {
			return savedDisplay{}, bad
		}
	}
	return s, nil
}

func (r *running) loadDisplay() {
	r.display.saved = savedDisplay{Format: 1}
	raw, err := os.ReadFile(filepath.Join(r.env.Data, displayFile))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil {
		var s savedDisplay
		if s, err = parseDisplay(raw); err == nil {
			r.display.saved = s
			return
		}
	}
	r.display.broken = true
	r.env.Log.Printf("affichage des collections : %v", err)
}

// all returns the choices by collection, to be read only; ok is false when
// they could not be read.
func (d *displayChoices) all() (shared map[string]collectionDisplay, ok bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.saved.Shared, !d.broken
}

// writeDisplay changes the choices of a collection: change gets a copy, says
// whether there is something to write, or refuses with an error. The revision
// is checked there, under the lock that covers the write. The collection must
// still be shown: r.auto stays locked until then (always after r.display).
func (r *running) writeDisplay(ref string, change func(*collectionDisplay) (bool, error)) error {
	r.display.mu.Lock()
	defer r.display.mu.Unlock()
	r.auto.mu.RLock()
	defer r.auto.mu.RUnlock()
	switch {
	case r.auto.broken:
		return errAutoBroken
	case r.display.broken:
		return errDisplayBroken
	case !r.auto.saved.wants(ref):
		return errAutoOld
	}
	c := r.display.saved.Shared[ref]
	if changed, err := change(&c); err != nil || !changed {
		return err
	}
	shared := maps.Clone(r.display.saved.Shared)
	if shared == nil {
		shared = map[string]collectionDisplay{}
	}
	shared[ref] = c
	return r.saveDisplay(shared)
}

// saveDisplay writes all the choices; the caller holds r.display.
func (r *running) saveDisplay(shared map[string]collectionDisplay) error {
	next := savedDisplay{Format: 1, Shared: shared}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(r.env.Data, displayFile, raw); err != nil {
		return err
	}
	r.display.saved = next
	return nil
}

// hideAbsents keeps the choice for a collection. One already made is not
// written again, from however old a page.
func (r *running) hideAbsents(ref string, hidden bool, revision int) error {
	return r.writeDisplay(ref, func(c *collectionDisplay) (bool, error) {
		switch {
		case c.Absent.hidden() == hidden:
			return false, nil
		case c.Absent.revision() != revision:
			return false, errAutoOld
		}
		c.Absent = &absentDisplay{Hidden: &hidden, Revision: revision + 1}
		return true, nil
	})
}

// absent is a film released and surely not in the library: neither to come,
// nor without a date, nor to be checked.
func (m member) absent() bool {
	return m.where == outside && !m.upcoming && m.date != ""
}

// withoutAbsents gives the members but the absent ones, and how many these
// are. c keeps them all, for its counts.
func (c collection) withoutAbsents() ([]member, int) {
	out := make([]member, 0, len(c.Members))
	for _, m := range c.Members {
		if !m.absent() {
			out = append(out, m)
		}
	}
	return out, len(c.Members) - len(out)
}

// The states a form asks for.
const (
	absentsHidden = "masques"
	absentsShown  = "visibles"
)

// setAbsents hides or shows the absent films of a collection (POST
// collections/auto/{ref}/absents).
func (r *running) setAbsents(w http.ResponseWriter, req *http.Request) {
	ref := req.PathValue("ref")
	if !collectionRef.MatchString(ref) {
		http.NotFound(w, req)
		return
	}
	values, ok := fields(w, req, "revision", "etat")
	revision, number := revisionField(values["revision"])
	state := values["etat"]
	if !ok || !number || (state != absentsHidden && state != absentsShown) {
		r.renderAuto(w, req, http.StatusBadRequest, "", errForm.Error())
		return
	}
	// Nothing is kept for a collection nobody knows.
	if choices, readable := r.auto.choices(); readable && choices.wants(ref) {
		if _, found := r.findAuto(req.Context(), ref); !found {
			r.renderAuto(w, req, http.StatusNotFound, "", "")
			return
		}
	}
	if err := r.hideAbsents(ref, state == absentsHidden, revision); err != nil {
		code, text := r.autoCode(err)
		r.renderAuto(w, req, code, "", text)
		return
	}
	seeOther(w, "../"+ref)
}
