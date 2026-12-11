package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"mosaune/internal/extension"
)

// extensionsFile records which extensions are installed on this instance.
// Versions 0.1.x ignore it, so a rollback to them leaves it untouched.
const extensionsFile = "extensions.json"

type installedList struct {
	Format    int              `json:"format"`
	Installed []installedEntry `json:"installed"`
}

type installedEntry struct {
	ID        string    `json:"id"`
	Installed time.Time `json:"installed"`
}

// Extensions installs, starts, serves and removes the extensions built into
// this image. All changes go through one lock, so an install and a removal
// never interleave, and a removed extension receives no new request.
type Extensions struct {
	dataDir   string
	media     fs.FS
	available map[string]extension.Extension
	order     []string

	mu        sync.RWMutex
	installed []installedEntry
	running   map[string]extension.Running
	problems  map[string]string
	// fileProblem is set when extensions.json cannot be read: the file is
	// then never rewritten, and install and removal are refused.
	fileProblem string
}

// ExtensionState is one line of the home page and of /api/extensions.
type ExtensionState struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Summary   string              `json:"summary,omitempty"`
	Available bool                `json:"available"`
	Installed bool                `json:"installed"`
	Running   bool                `json:"running"`
	Problem   string              `json:"problem,omitempty"`
	Sections  []extension.Section `json:"sections,omitempty"`
}

// OpenExtensions reads the installed list and starts every installed
// extension. A failure is shown on the page, never hidden; the kernel page
// opens in every case.
func OpenExtensions(dataDir string, media fs.FS, available []extension.Extension) *Extensions {
	e := &Extensions{
		dataDir:   dataDir,
		media:     media,
		available: map[string]extension.Extension{},
		running:   map[string]extension.Running{},
		problems:  map[string]string{},
	}
	for _, ext := range available {
		id := ext.Manifest().ID
		if !extension.ValidID(id) || e.available[id] != nil {
			panic("extension: identifiant invalide ou en double : " + id)
		}
		e.available[id] = ext
		e.order = append(e.order, id)
	}

	raw, err := os.ReadFile(filepath.Join(dataDir, extensionsFile))
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		e.fileProblem = fmt.Sprintf("La liste des extensions installées ne peut pas être lue (%s).", describe(err))
	default:
		var list installedList
		if json.Unmarshal(raw, &list) != nil || list.Format != 1 {
			e.fileProblem = "Le fichier extensions.json du volume est illisible ; il n’a pas été modifié."
			break
		}
		for _, entry := range list.Installed {
			if extension.ValidID(entry.ID) && !e.isInstalled(entry.ID) {
				e.installed = append(e.installed, entry)
			}
		}
	}

	for _, entry := range e.installed {
		ext := e.available[entry.ID]
		if ext == nil {
			// Kept in the list: a later image that has it starts it again.
			e.problems[entry.ID] = "Installée sur cette instance, mais absente de cette version de Mosaune."
			continue
		}
		if err := e.start(ext); err != nil {
			e.problems[entry.ID] = "Démarrage impossible : " + err.Error()
		}
	}
	return e
}

func (e *Extensions) isInstalled(id string) bool {
	for _, entry := range e.installed {
		if entry.ID == id {
			return true
		}
	}
	return false
}

func (e *Extensions) dataFor(id string) string {
	return filepath.Join(e.dataDir, "extensions", id)
}

// start is called with the lock held (or before the value is shared).
func (e *Extensions) start(ext extension.Extension) error {
	id := ext.Manifest().ID
	dir := e.dataFor(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("dossier de l’extension : %s", describe(err))
	}
	run, err := ext.Start(extension.Env{
		Data:  dir,
		Media: e.media,
		Log:   log.New(log.Writer(), id+" : ", log.Flags()),
	})
	if err != nil {
		return err
	}
	e.running[id] = run
	delete(e.problems, id)
	return nil
}

// ErrUnknownExtension is returned for an identifier this image does not have.
var ErrUnknownExtension = errors.New("extension inconnue")

// Install activates an extension built into this image and records it.
func (e *Extensions) Install(id string, now time.Time) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	ext := e.available[id]
	if ext == nil {
		return ErrUnknownExtension
	}
	if e.fileProblem != "" {
		return errors.New(e.fileProblem)
	}
	if e.isInstalled(id) {
		return nil
	}
	next := append(append([]installedEntry(nil), e.installed...), installedEntry{ID: id, Installed: now.UTC()})
	if err := e.save(next); err != nil {
		return err
	}
	e.installed = next
	if err := e.start(ext); err != nil {
		e.problems[id] = "Démarrage impossible : " + err.Error()
		return err
	}
	return nil
}

// Remove stops an extension, forgets it and deletes its private data. Its
// pages answer 404 from the moment the lock is taken.
func (e *Extensions) Remove(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !extension.ValidID(id) {
		return ErrUnknownExtension
	}
	if e.fileProblem != "" {
		return errors.New(e.fileProblem)
	}
	if !e.isInstalled(id) {
		if e.available[id] == nil {
			return ErrUnknownExtension
		}
		return nil
	}
	var next []installedEntry
	for _, entry := range e.installed {
		if entry.ID != id {
			next = append(next, entry)
		}
	}
	if err := e.save(next); err != nil {
		return err
	}
	e.installed = next
	if run := e.running[id]; run != nil {
		delete(e.running, id)
		if err := run.Close(); err != nil {
			log.Printf("%s : arrêt : %v", id, err)
		}
	}
	delete(e.problems, id)
	if err := os.RemoveAll(e.dataFor(id)); err != nil {
		return fmt.Errorf("extension retirée, mais ses données n’ont pas pu être effacées (%s)", describe(err))
	}
	return nil
}

func (e *Extensions) save(list []installedEntry) error {
	if list == nil {
		list = []installedEntry{}
	}
	if err := writeAtomically(e.dataDir, filepath.Join(e.dataDir, extensionsFile), installedList{Format: 1, Installed: list}); err != nil {
		return fmt.Errorf("le volume de données n’accepte pas l’écriture (%s)", describe(err))
	}
	return nil
}

// States lists the extensions of this image, then those installed but
// missing from it.
func (e *Extensions) States() []ExtensionState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var out []ExtensionState
	for _, id := range e.order {
		m := e.available[id].Manifest()
		st := ExtensionState{ID: id, Name: m.Name, Summary: m.Summary, Available: true, Installed: e.isInstalled(id), Problem: e.problems[id]}
		if run := e.running[id]; run != nil {
			st.Running = true
			st.Sections = run.Sections()
		}
		out = append(out, st)
	}
	var missing []string
	for _, entry := range e.installed {
		if e.available[entry.ID] == nil {
			missing = append(missing, entry.ID)
		}
	}
	sort.Strings(missing)
	for _, id := range missing {
		out = append(out, ExtensionState{ID: id, Name: id, Installed: true, Problem: e.problems[id]})
	}
	return out
}

// FileProblem reports an unreadable installed list.
func (e *Extensions) FileProblem() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.fileProblem
}

// ServeHTTP dispatches /x/<id>/... to a running extension.
func (e *Extensions) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	e.mu.RLock()
	run := e.running[id]
	e.mu.RUnlock()
	if run == nil {
		http.NotFound(w, r)
		return
	}
	// The kernel refuses, for every extension, a change posted from another
	// site; extensions do not each have to remember it.
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
		http.Error(w, "Demande refusée : elle ne vient pas de cette page.", http.StatusForbidden)
		return
	}
	http.StripPrefix("/x/"+id, run).ServeHTTP(w, r)
}

// Close stops every running extension (kernel shutdown).
func (e *Extensions) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, run := range e.running {
		if err := run.Close(); err != nil {
			log.Printf("%s : arrêt : %v", id, err)
		}
		delete(e.running, id)
	}
}

// sectionHref builds the home page link of a section.
func sectionHref(id, path string) string {
	return "/x/" + id + "/" + strings.TrimPrefix(path, "/")
}
