package films

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// How the page of an automatic collection is shown. It is not in
// collections-auto.json: an earlier version, which rewrites that file whole,
// would drop it. Losing or not reading it hides nothing, so the collections
// stay whatever happens to it.
const displayFile = "collections-affichage.json"

// savedDisplay: Shared are the choices common to everyone. Those of an
// account would go beside them, over them.
type savedDisplay struct {
	Format int                          `json:"format"`
	Shared map[string]collectionDisplay `json:"shared"` // by qualified ID, "tmdb:123"
}

// collectionDisplay has one field for each choice, with its own revision.
type collectionDisplay struct {
	Absent absentDisplay `json:"absent"`
}

type absentDisplay struct {
	Hidden   bool `json:"hidden"`
	Revision int  `json:"revision"`
}

type displayChoices struct {
	mu     sync.RWMutex
	saved  savedDisplay // replaced, never changed in place
	broken bool         // the file cannot be read: kept as it is
}

var errDisplayBroken = errors.New("Le fichier " + displayFile + " est illisible. Il est gardé tel quel et tous les films des collections sont montrés. Réparez-le ou retirez-le du volume, puis redémarrez Mosaune.")

func parseDisplay(raw []byte) (savedDisplay, error) {
	var s savedDisplay
	bad := errors.New(displayFile + " illisible")
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 || s.Shared == nil {
		return savedDisplay{}, bad
	}
	for id, c := range s.Shared {
		if !collectionRef.MatchString(id) || c.Absent.Revision < 1 {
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

// absents returns the choice for a collection; ok is false when the choices
// could not be read.
func (d *displayChoices) absents(ref string) (choice absentDisplay, ok bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.saved.Shared[ref].Absent, !d.broken
}

// hideAbsents keeps the choice for a collection. One already made is not
// written again, from however old a page. The collection must still be shown:
// r.auto stays locked until the write is over (always after r.display).
func (r *running) hideAbsents(ref string, hidden bool, revision int) error {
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
	was := r.display.saved.Shared[ref]
	if was.Absent.Hidden == hidden {
		return nil
	}
	if was.Absent.Revision != revision {
		return errAutoOld
	}
	next := savedDisplay{Format: 1, Shared: make(map[string]collectionDisplay, len(r.display.saved.Shared)+1)}
	for k, v := range r.display.saved.Shared {
		next.Shared[k] = v
	}
	was.Absent = absentDisplay{Hidden: hidden, Revision: revision + 1}
	next.Shared[ref] = was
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
