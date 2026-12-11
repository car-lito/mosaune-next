package core

import (
	"context"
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
	running   map[string]*instance
	// retiring holds the extensions being removed: their requests are
	// finishing and their data folder is not yet deleted. They cannot be
	// installed again until then.
	retiring map[string]bool
	problems map[string]string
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
		running:   map[string]*instance{},
		retiring:  map[string]bool{},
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
	ctx, cancel := context.WithCancel(context.Background())
	e.running[id] = &instance{run: run, ctx: ctx, cancel: cancel}
	delete(e.problems, id)
	return nil
}

// instance is one start of an extension and the requests it is serving.
type instance struct {
	run      extension.Running
	ctx      context.Context // cancelled when this start is stopped
	cancel   context.CancelFunc
	requests sync.WaitGroup
}

// stop is called by whoever removed the instance from Extensions.running,
// without the lock: it cancels the requests in progress, waits for them and
// closes the extension. Afterwards nothing of this start writes any more.
func (in *instance) stop(id string) {
	in.cancel()
	in.requests.Wait()
	if err := in.run.Close(); err != nil {
		log.Printf("%s : arrêt : %v", id, err)
	}
}

// ErrUnknownExtension is returned for an identifier this image does not have.
var ErrUnknownExtension = errors.New("extension inconnue")

// ErrRemovalInProgress is returned while an extension is being removed.
var ErrRemovalInProgress = errors.New("le retrait de cette extension est en cours ; réessayez dans un instant")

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
	if e.retiring[id] {
		// Its folder still belongs to the previous installation.
		return ErrRemovalInProgress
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
// pages answer 404 from the moment it is forgotten. Its requests still in
// progress are cancelled and awaited before its data is deleted, without
// holding the lock, so the other extensions keep working meanwhile.
func (e *Extensions) Remove(id string) error {
	in, removed, err := e.detach(id)
	if err != nil || !removed {
		return err
	}
	if in != nil {
		in.stop(id)
	}
	err = os.RemoveAll(e.dataFor(id))
	e.mu.Lock()
	delete(e.retiring, id)
	e.mu.Unlock()
	if err != nil {
		return fmt.Errorf("extension retirée, mais ses données n’ont pas pu être effacées (%s)", describe(err))
	}
	return nil
}

// detach records the removal and takes the extension out of service. When
// removed is true the caller owns the returned instance (nil if it was not
// running) and must clear the retiring mark once the data is deleted.
func (e *Extensions) detach(id string) (in *instance, removed bool, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !extension.ValidID(id) {
		return nil, false, ErrUnknownExtension
	}
	if e.fileProblem != "" {
		return nil, false, errors.New(e.fileProblem)
	}
	if e.retiring[id] {
		return nil, false, ErrRemovalInProgress
	}
	if !e.isInstalled(id) {
		if e.available[id] == nil {
			return nil, false, ErrUnknownExtension
		}
		return nil, false, nil
	}
	var next []installedEntry
	for _, entry := range e.installed {
		if entry.ID != id {
			next = append(next, entry)
		}
	}
	if err := e.save(next); err != nil {
		return nil, false, err
	}
	e.installed = next
	in = e.running[id]
	delete(e.running, id)
	delete(e.problems, id)
	e.retiring[id] = true
	return in, true, nil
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
		if in := e.running[id]; in != nil {
			st.Running = true
			st.Sections = in.run.Sections()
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
	in := e.running[id]
	if in != nil {
		// Counted under the lock: whoever takes the instance out of service
		// afterwards waits for this request.
		in.requests.Add(1)
	}
	e.mu.RUnlock()
	if in == nil {
		http.NotFound(w, r)
		return
	}
	defer in.requests.Done()
	// The kernel refuses, for every extension, a change posted from another
	// site; extensions do not each have to remember it.
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
		http.Error(w, "Demande refusée : elle ne vient pas de cette page.", http.StatusForbidden)
		return
	}
	// The request is cancelled if the extension is removed meanwhile.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(in.ctx, cancel)()
	http.StripPrefix("/x/"+id, in.run).ServeHTTP(w, r.WithContext(ctx))
}

// Close stops every running extension (kernel shutdown), after their
// requests in progress.
func (e *Extensions) Close() {
	e.mu.Lock()
	stopping := e.running
	e.running = map[string]*instance{}
	e.mu.Unlock()
	for id, in := range stopping {
		in.stop(id)
	}
}

// sectionHref builds the home page link of a section.
func sectionHref(id, path string) string {
	return "/x/" + id + "/" + strings.TrimPrefix(path, "/")
}
