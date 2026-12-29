package core

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"mosaune/internal/extension"
)

// Removing an extension keeps its data unless their deletion is asked for;
// its secrets are always deleted. Both are recorded in extensions.json with
// the removal itself (pendingRemoval), before anything is deleted: whatever
// interrupts the work, the next start or the next installation finishes it.
// An extension is never both installed and pending in that file.
//
// Every removal is confirmed against what the page showed (confirmation).

// pendingRemoval is what is left to delete of an extension already removed.
type pendingRemoval struct {
	ID string `json:"id"`
	// Erase: the whole data folder, otherwise only the secrets.
	Erase   bool     `json:"erase,omitempty"`
	Secrets []string `json:"secrets,omitempty"`
}

var (
	// ErrStillNeeded is returned when removing an extension others need.
	ErrStillNeeded = errors.New("extension encore utilisée")

	// ErrStaleConfirmation is returned when the extensions concerned are no
	// longer those the confirmation showed. Nothing was changed.
	ErrStaleConfirmation = errors.New("rien n’a été retiré ni effacé : les extensions ont changé depuis l’affichage de cette confirmation. Vérifiez la liste et confirmez de nouveau")

	errLinkedFolder = errors.New("rien n’a été retiré ni effacé : le dossier de données de cette extension est un lien vers un autre emplacement. Effacez-le vous-même, ou gardez ses données")
)

// removeAll is replaced by the tests to fail as a disk does.
var removeAll = os.RemoveAll

func newBoot() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails (crypto/rand)
	return hex.EncodeToString(b)
}

// confirmation identifies what a confirmation shows: this very installation
// of each extension concerned. serial changes with every installation,
// removal and deletion, so the same extension installed again gives another
// one; boot makes those of an earlier start of the server invalid. It
// protects from a page out of date, not from an attacker (sameOrigin does).
// Called with the lock held.
func (e *Extensions) confirmation(action string, ids map[string]bool) string {
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, fmt.Sprintf("%s#%d", id, e.serial[id]))
	}
	sort.Strings(list)
	sum := sha256.Sum256([]byte(e.boot + "|" + action + "|" + strings.Join(list, "|")))
	return hex.EncodeToString(sum[:16])
}

// Remove stops an extension and forgets it, as RemoveConfirmed, without a
// confirmation to check. Its data stay.
func (e *Extensions) Remove(id string) error { return e.remove(id, nil, false) }

// RemoveConfirmed stops an extension and forgets it, if the confirmation is
// still the one of its ExtensionState. Its pages answer 404 from the moment
// it is forgotten. Its requests still in progress are cancelled and awaited
// before anything is deleted, without holding the lock, so the other
// extensions keep working meanwhile.
//
// The extensions installed only for it and needed by no other one leave with
// it. The data stay for a later installation; erase deletes those of the
// extension named, never those of the ones leaving with it. The secrets of
// all of them are deleted (extension.Secret).
func (e *Extensions) RemoveConfirmed(id, confirmation string, erase bool) error {
	return e.remove(id, &confirmation, erase)
}

func (e *Extensions) remove(id string, confirmation *string, erase bool) error {
	leaving, err := e.detach(id, confirmation, erase)
	if err != nil {
		return err
	}
	for _, l := range leaving {
		if l.in != nil {
			l.in.stop(l.id)
		}
	}
	return e.finish(leaving)
}

type leavingExtension struct {
	id string
	in *instance // nil if it was not running
}

// detach records the removal and takes the extensions out of service. The
// caller then owns the returned instances and must call finish once they are
// stopped. Nothing to do returns nil.
func (e *Extensions) detach(id string, confirmation *string, erase bool) ([]leavingExtension, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !extension.ValidID(id) {
		return nil, ErrUnknownExtension
	}
	if e.fileProblem != "" {
		return nil, errors.New(e.fileProblem)
	}
	if e.retiring[id] {
		return nil, ErrRemovalInProgress
	}
	if !e.isInstalled(id) {
		if e.available[id] == nil && e.serial[id] == 0 {
			return nil, ErrUnknownExtension
		}
		if confirmation != nil {
			return nil, ErrStaleConfirmation
		}
		return nil, nil
	}
	if e.available[id] != nil {
		if users := e.usedBy(id, map[string]bool{id: true}); users != nil {
			return nil, fmt.Errorf("%w : %s sert à %s ; retirez d’abord %s", ErrStillNeeded, e.available[id].Manifest().Name, strings.Join(users, ", "), strings.Join(users, ", "))
		}
	}
	leaving := e.leavingWith(id)
	if confirmation != nil && *confirmation != e.confirmation("retirer", leaving) {
		return nil, ErrStaleConfirmation
	}
	if erase && e.linked(id) {
		return nil, errLinkedFolder
	}
	var next []installedEntry
	var out []leavingExtension
	pending := slices.Clone(e.pending)
	for _, entry := range e.installed {
		if !leaving[entry.ID] {
			next = append(next, entry)
			continue
		}
		out = append(out, leavingExtension{id: entry.ID})
		p := pendingRemoval{ID: entry.ID, Erase: erase && entry.ID == id}
		for _, s := range e.secretsOf(entry) {
			p.Secrets = append(p.Secrets, s.File)
		}
		if p.Erase || p.Secrets != nil {
			pending = append(pending, p)
		}
	}
	if err := e.save(next, pending); err != nil {
		return nil, err
	}
	e.installed, e.pending = next, pending
	for i := range out {
		out[i].in = e.running[out[i].id]
		if out[i].in != nil {
			// Its items leave the index now, with its pages.
			e.catalog.withdraw(out[i].in.pub)
		}
		delete(e.running, out[i].id)
		delete(e.problems, out[i].id)
		e.retiring[out[i].id] = true
		e.serial[out[i].id]++
	}
	return out, nil
}

// EraseKept deletes the data kept from an extension that is not installed,
// if the confirmation is still the one of its ExtensionState.
func (e *Extensions) EraseKept(id, confirmation string) error {
	e.mu.Lock()
	err := func() error {
		if !extension.ValidID(id) {
			return ErrUnknownExtension
		}
		if e.fileProblem != "" {
			// What is installed is unknown: nothing can be called left over.
			return errors.New(e.fileProblem)
		}
		if e.retiring[id] {
			return ErrRemovalInProgress
		}
		if e.isInstalled(id) || confirmation != e.confirmation("effacer", map[string]bool{id: true}) {
			return ErrStaleConfirmation
		}
		if e.linked(id) {
			return errLinkedFolder
		}
		pending := append(withoutPending(e.pending, id), pendingRemoval{ID: id, Erase: true})
		if err := e.save(e.installed, pending); err != nil {
			return err
		}
		e.pending = pending
		e.retiring[id] = true
		e.serial[id]++
		return nil
	}()
	e.mu.Unlock()
	if err != nil {
		return err
	}
	return e.finish([]leavingExtension{{id: id}})
}

// finish deletes what is pending for the extensions given, marked retiring
// and stopped, then lets them be installed again.
func (e *Extensions) finish(gone []leavingExtension) error {
	e.mu.RLock()
	todo := slices.Clone(e.pending)
	e.mu.RUnlock()
	failed := map[string]error{}
	for _, l := range gone {
		if i := slices.IndexFunc(todo, func(p pendingRemoval) bool { return p.ID == l.id }); i >= 0 {
			if err := e.settle(todo[i]); err != nil {
				failed[l.id] = err
				continue
			}
		}
		// An extension that kept nothing leaves no empty folder. This one
		// fails, as it should, on a folder that holds something.
		if !e.linked(l.id) {
			_ = os.Remove(e.dataFor(l.id))
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	pending := e.pending
	var problems []string
	for _, l := range gone {
		delete(e.retiring, l.id)
		if err := failed[l.id]; err != nil {
			e.problems[l.id] = err.Error()
			problems = append(problems, e.name(l.id)+" : "+err.Error())
			continue
		}
		delete(e.problems, l.id)
		pending = withoutPending(pending, l.id)
	}
	e.forget(pending)
	if problems != nil {
		return errors.New(strings.Join(problems, " "))
	}
	return nil
}

// settle deletes what p names. It can be repeated: what is already gone is
// not an error.
func (e *Extensions) settle(p pendingRemoval) error {
	dir := e.dataFor(p.ID)
	if p.Erase {
		// Links found inside are deleted, never followed.
		if err := removeAll(dir); err != nil {
			return fmt.Errorf("l’effacement de ses données n’est pas terminé (%s). Il reprendra au prochain démarrage ; vous pouvez aussi le relancer.", describe(err))
		}
		return nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	for _, f := range entries {
		for _, s := range p.Secrets {
			// The file, and a copy left by an interrupted write.
			if f.Name() == s || strings.HasPrefix(f.Name(), "."+s+"-") && strings.HasSuffix(f.Name(), ".tmp") {
				if rmErr := os.Remove(filepath.Join(dir, f.Name())); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
					err = rmErr
				}
			}
		}
	}
	if err != nil {
		return fmt.Errorf("sa clé ou son mot de passe n’a pas pu être effacé (%s) et se trouve encore dans le volume. Un nouvel essai aura lieu au prochain démarrage ; vous pouvez aussi effacer ses données.", describe(err))
	}
	return nil
}

// settleBefore finishes what is pending for extensions about to be installed
// and returns the list without them. Called with the lock held.
func (e *Extensions) settleBefore(ids []string) ([]pendingRemoval, error) {
	pending := e.pending
	for _, p := range e.pending {
		if !slices.Contains(ids, p.ID) {
			continue
		}
		if err := e.settle(p); err != nil {
			return nil, fmt.Errorf("%s ne peut pas être installée : %w", e.name(p.ID), err)
		}
		pending = withoutPending(pending, p.ID)
	}
	return pending, nil
}

// settleAll finishes, at startup, the removals that were interrupted.
func (e *Extensions) settleAll() {
	pending := e.pending
	for _, p := range e.pending {
		if err := e.settle(p); err != nil {
			e.problems[p.ID] = err.Error()
			continue
		}
		pending = withoutPending(pending, p.ID)
	}
	e.forget(pending)
}

// forget records that removals are finished. Failing to is harmless: they
// are done again at the next start, and an installation writes the list
// without them.
func (e *Extensions) forget(pending []pendingRemoval) {
	if len(pending) == len(e.pending) {
		return
	}
	e.pending = pending
	if err := e.save(e.installed, pending); err != nil {
		log.Printf("extensions.json : %v", err)
	}
}

func withoutPending(list []pendingRemoval, id string) []pendingRemoval {
	var out []pendingRemoval
	for _, p := range list {
		if p.ID != id {
			out = append(out, p)
		}
	}
	return out
}

// linked reports whether the data folder is a link put there by the owner:
// deleting it would delete the link and leave the data.
func (e *Extensions) linked(id string) bool {
	info, err := os.Lstat(e.dataFor(id))
	return err == nil && !info.IsDir()
}

func (e *Extensions) name(id string) string {
	if ext := e.available[id]; ext != nil {
		return ext.Manifest().Name
	}
	return id
}

// secretsOf lists the secrets of an installed extension: those of its
// manifest or, when this image does not have it, those recorded when it was
// last started.
func (e *Extensions) secretsOf(entry installedEntry) []extension.Secret {
	if ext := e.available[entry.ID]; ext != nil {
		return ext.Manifest().Secrets
	}
	var out []extension.Secret
	for _, s := range entry.Secrets {
		if s.Valid() {
			out = append(out, s)
		}
	}
	return out
}

// recordSecrets keeps, in the list, the secrets each extension declares, for
// an image that no longer has it. It reports a change.
func (e *Extensions) recordSecrets() bool {
	changed := false
	for i, entry := range e.installed {
		if ext := e.available[entry.ID]; ext != nil && !slices.Equal(entry.Secrets, ext.Manifest().Secrets) {
			e.installed[i].Secrets = ext.Manifest().Secrets
			changed = true
		}
	}
	return changed
}

// describeRemoval completes the state of an installed extension with what
// its confirmation shows. Called with the lock held.
func (e *Extensions) describeRemoval(st *ExtensionState) {
	leaving := e.leavingWith(st.ID)
	st.Confirmation = e.confirmation("retirer", leaving)
	for _, id := range e.order {
		if id != st.ID && leaving[id] {
			st.Leaving = append(st.Leaving, e.name(id))
		}
	}
	for _, entry := range e.installed {
		if leaving[entry.ID] {
			for _, s := range e.secretsOf(entry) {
				st.Secrets = append(st.Secrets, s.Name)
			}
		}
	}
}

// StatesWithKept is States with the data kept from extensions that are not
// installed, those this image does not have included. It reads the names in
// one folder, never the size of the data.
func (e *Extensions) StatesWithKept() []ExtensionState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := e.states()
	if e.fileProblem != "" {
		return out // What is installed is unknown.
	}
	entries, err := os.ReadDir(filepath.Join(e.dataDir, "extensions"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("données des extensions : %s", describe(err))
	}
	for _, f := range entries {
		id := f.Name()
		if !extension.ValidID(id) || e.isInstalled(id) || e.retiring[id] || !f.IsDir() && f.Type()&fs.ModeSymlink == 0 {
			continue
		}
		i := slices.IndexFunc(out, func(st ExtensionState) bool { return st.ID == id })
		if i < 0 {
			out = append(out, ExtensionState{ID: id, Name: id, Problem: e.problems[id]})
			i = len(out) - 1
		}
		out[i].Kept = true
		out[i].Confirmation = e.confirmation("effacer", map[string]bool{id: true})
	}
	return out
}

// removalForm reads the form of a confirmation: only the fields expected,
// each at most once.
func removalForm(w http.ResponseWriter, r *http.Request, fields ...string) (map[string]string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		return nil, false
	}
	out := map[string]string{}
	for name, values := range r.PostForm {
		if !slices.Contains(fields, name) || len(values) != 1 {
			return nil, false
		}
		out[name] = values[0]
	}
	return out, true
}
