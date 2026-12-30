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
	"unicode/utf8"

	"mosaune/internal/extension"
)

// extensionsFile records which extensions are installed on this instance.
// Versions 0.1.x ignore it, so a rollback to them leaves it untouched.
const extensionsFile = "extensions.json"

// Format is 1, or 2 while something is pending (removal.go).
type installedList struct {
	Format    int              `json:"format"`
	Installed []installedEntry `json:"installed"`
	Pending   []pendingRemoval `json:"pending,omitempty"`
}

type installedEntry struct {
	ID        string    `json:"id"`
	Installed time.Time `json:"installed"`
	// Auto marks an extension installed only because another one needed
	// it. It is removed with the last extension that needs it.
	Auto bool `json:"auto,omitempty"`
	// Secrets it declares, for an image that no longer has it.
	Secrets []extension.Secret `json:"secrets,omitempty"`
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
	// retiring holds the extensions being removed or erased: their requests
	// are finishing, or their files are being deleted. They cannot be
	// installed again until then.
	retiring map[string]bool
	// pending: what is left to delete of extensions already removed.
	pending []pendingRemoval
	// boot and serial identify an installation (see confirmation).
	boot     string
	serial   map[string]uint64
	problems map[string]string
	// fileProblem is set when extensions.json cannot be read: the file is
	// then never rewritten, and install and removal are refused.
	fileProblem string

	// catalog is the index of what the server holds, written by the
	// running extensions.
	catalog *catalog
	zone    extension.Zone // given to every extension
}

// ExtensionState is one line of the settings page and of /api/extensions.
type ExtensionState struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Summary   string              `json:"summary,omitempty"`
	Available bool                `json:"available"`
	Installed bool                `json:"installed"`
	Running   bool                `json:"running"`
	Problem   string              `json:"problem,omitempty"`
	Sections  []extension.Section `json:"sections,omitempty"`
	// Provides and Needs: the capabilities of its manifest, with their
	// versions ("fiche-film@2").
	Provides []string `json:"provides,omitempty"`
	Needs    []string `json:"needs,omitempty"`
	// Auto: installed only because another extension needs it.
	Auto bool `json:"auto,omitempty"`
	// UsedBy names the installed extensions that need this one; it cannot
	// be removed before them.
	UsedBy []string `json:"usedBy,omitempty"`
	// Leaving names the extensions installed only for this one, that would
	// leave with it; Secrets, what would be deleted in any case.
	Leaving []string `json:"-"`
	Secrets []string `json:"-"`
	// Kept: not installed, but its data are still there (StatesWithKept).
	Kept bool `json:"-"`
	// Confirmation identifies what the confirmation of its removal, or of
	// the deletion of its kept data, shows.
	Confirmation string `json:"-"`
}

// OpenExtensions reads the installed list and starts every installed
// extension. A failure is shown on the page, never hidden; the kernel page
// opens in every case.
func OpenExtensions(dataDir string, media fs.FS, available []extension.Extension) *Extensions {
	return OpenExtensionsIn(extension.Zone{}, dataDir, media, available)
}

// OpenExtensionsIn is OpenExtensions on a server in the time zone given.
func OpenExtensionsIn(zone extension.Zone, dataDir string, media fs.FS, available []extension.Extension) *Extensions {
	e := &Extensions{
		zone:      zone,
		dataDir:   dataDir,
		media:     media,
		available: map[string]extension.Extension{},
		running:   map[string]*instance{},
		retiring:  map[string]bool{},
		problems:  map[string]string{},
		boot:      newBoot(),
		serial:    map[string]uint64{},
		catalog:   newCatalog(),
	}
	for _, ext := range available {
		m := ext.Manifest()
		id := m.ID
		if !extension.ValidID(id) || e.available[id] != nil {
			panic("extension: identifiant invalide ou en double : " + id)
		}
		for _, c := range append(append([]string(nil), m.Provides...), m.Needs...) {
			if !extension.ValidCapability(c) {
				panic("extension " + id + " : capacité invalide : " + c)
			}
		}
		for _, s := range m.Secrets {
			if !s.Valid() {
				panic("extension " + id + " : secret invalide : " + s.File)
			}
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
		if json.Unmarshal(raw, &list) != nil || list.Format != 1 && list.Format != 2 {
			e.fileProblem = "Le fichier extensions.json du volume est illisible ; il n’a pas été modifié."
			break
		}
		for _, entry := range list.Installed {
			if extension.ValidID(entry.ID) && !e.isInstalled(entry.ID) {
				e.installed = append(e.installed, entry)
			}
		}
		for _, p := range list.Pending {
			if extension.ValidID(p.ID) && !e.isInstalled(p.ID) {
				e.pending = append(withoutPending(e.pending, p.ID), p)
			}
		}
		if e.recordSecrets() {
			if err := e.save(e.installed, e.pending); err != nil {
				log.Printf("extensions.json : %v", err)
			}
		}
		e.settleAll()
	}

	e.completeNeeds(time.Now())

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

// completeNeeds installs, at startup, the providers that installed
// extensions need but lack: Films installed by 0.2.x gets its player when
// the instance moves to a version that has one. Nothing is written when
// nothing is missing, or when the list could not be read.
func (e *Extensions) completeNeeds(now time.Time) {
	if e.fileProblem != "" {
		return
	}
	var added []installedEntry
	planned := map[string]bool{}
	for _, entry := range e.installed {
		if e.available[entry.ID] == nil {
			continue
		}
		plan, err := e.plan(entry.ID, planned)
		if err != nil {
			e.problems[entry.ID] = err.Error()
			continue
		}
		for _, p := range plan {
			if !e.isInstalled(p) {
				added = append(added, e.entry(p, now, true))
			}
		}
	}
	if added == nil {
		return
	}
	next := append(append([]installedEntry(nil), e.installed...), added...)
	ids := make([]string, len(added))
	for i, a := range added {
		ids[i] = a.ID
	}
	pending, err := e.settleBefore(ids)
	if err == nil {
		err = e.save(next, pending)
	}
	if err != nil {
		for _, a := range added {
			e.problems[a.ID] = "Nécessaire à une extension installée, mais " + err.Error() + "."
		}
		return
	}
	e.installed, e.pending = next, pending
}

// entry is a new installation of an extension of this image.
func (e *Extensions) entry(id string, now time.Time, auto bool) installedEntry {
	return installedEntry{ID: id, Installed: now.UTC(), Auto: auto, Secrets: e.available[id].Manifest().Secrets}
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
	pub := &publisher{c: e.catalog, ext: id}
	run, err := ext.Start(extension.Env{
		Zone:     e.zone,
		Data:     dir,
		Media:    e.media,
		Log:      log.New(log.Writer(), id+" : ", log.Flags()),
		Services: e,
		Catalog:  pub,
	})
	if err != nil {
		e.catalog.withdraw(pub)
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.running[id] = &instance{run: run, ctx: ctx, cancel: cancel, pub: pub}
	delete(e.problems, id)
	return nil
}

// instance is one start of an extension and the requests it is serving.
type instance struct {
	run      extension.Running
	ctx      context.Context // cancelled when this start is stopped
	cancel   context.CancelFunc
	requests sync.WaitGroup
	pub      *publisher // its items in the index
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

// Install activates an extension built into this image and records it,
// with a provider for each capability it needs when none is installed. Data
// kept from an earlier installation are found again.
func (e *Extensions) Install(id string, now time.Time) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.available[id] == nil {
		return ErrUnknownExtension
	}
	if e.fileProblem != "" {
		return errors.New(e.fileProblem)
	}
	if e.retiring[id] {
		// Its folder still belongs to the previous installation.
		return ErrRemovalInProgress
	}
	next := append([]installedEntry(nil), e.installed...)
	for i, entry := range next {
		if entry.ID == id {
			if !entry.Auto {
				return nil
			}
			// Asked for explicitly now: it stays when its users go.
			next[i].Auto = false
			if err := e.save(next, e.pending); err != nil {
				return err
			}
			e.installed = next
			return nil
		}
	}
	plan, err := e.plan(id, map[string]bool{})
	if err != nil {
		return err
	}
	for _, p := range plan {
		next = append(next, e.entry(p, now, p != id))
	}
	// What an interrupted removal left to delete goes first: neither a half
	// deleted folder nor an old secret comes back.
	pending, err := e.settleBefore(plan)
	if err != nil {
		return err
	}
	if err := e.save(next, pending); err != nil {
		return err
	}
	e.installed, e.pending = next, pending
	for _, p := range plan {
		e.serial[p]++
		delete(e.problems, p)
	}
	var first error
	for _, p := range plan {
		if err := e.start(e.available[p]); err != nil {
			e.problems[p] = "Démarrage impossible : " + err.Error()
			if first == nil {
				first = fmt.Errorf("%s : %w", e.available[p].Manifest().Name, err)
			}
		}
	}
	return first
}

// plan lists, dependencies first, what installing id adds. Called with the
// lock held.
func (e *Extensions) plan(id string, seen map[string]bool) ([]string, error) {
	if seen[id] {
		return nil, nil
	}
	seen[id] = true
	var out []string
	for _, c := range e.available[id].Manifest().Needs {
		if e.providerOf(c, seen) != "" {
			continue
		}
		p := ""
		for _, cand := range e.order {
			if cand != id && !e.retiring[cand] && provides(e.available[cand], c) {
				p = cand
				break
			}
		}
		if p == "" {
			return nil, fmt.Errorf("aucune extension de cette version ne fournit « %s », nécessaire à %s", c, e.available[id].Manifest().Name)
		}
		sub, err := e.plan(p, seen)
		if err != nil {
			return nil, err
		}
		out = append(out, sub...)
	}
	return append(out, id), nil
}

// providerOf returns an installed (or planned) extension providing c.
func (e *Extensions) providerOf(c string, planned map[string]bool) string {
	for _, id := range e.order {
		if (e.isInstalled(id) || planned[id]) && provides(e.available[id], c) {
			return id
		}
	}
	return ""
}

func provides(ext extension.Extension, c string) bool {
	for _, p := range ext.Manifest().Provides {
		if p == c {
			return true
		}
	}
	return false
}

// usedBy names the installed extensions, other than those in leaving, that
// need a capability only id provides among the installed ones that stay.
// Called with the lock held.
func (e *Extensions) usedBy(id string, leaving map[string]bool) []string {
	var users []string
	for _, entry := range e.installed {
		user := e.available[entry.ID]
		if user == nil || entry.ID == id || leaving[entry.ID] {
			continue
		}
		for _, c := range user.Manifest().Needs {
			if !provides(e.available[id], c) {
				continue
			}
			other := false
			for _, o := range e.installed {
				if o.ID != id && !leaving[o.ID] && e.available[o.ID] != nil && provides(e.available[o.ID], c) {
					other = true
				}
			}
			if !other {
				users = append(users, user.Manifest().Name)
				break
			}
		}
	}
	return users
}

// Provider implements extension.Services. It must not be called from Start.
func (e *Extensions) Provider(capability string) (string, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, id := range e.order {
		if e.running[id] != nil && provides(e.available[id], capability) {
			return "/x/" + id + "/", true
		}
	}
	return "", false
}

// leavingWith is id and the extensions that leave with it: those installed
// only for others, once nobody needs them. Called with the lock held.
func (e *Extensions) leavingWith(id string) map[string]bool {
	leaving := map[string]bool{id: true}
	for changed := true; changed; {
		changed = false
		for _, entry := range e.installed {
			if entry.Auto && !leaving[entry.ID] && e.available[entry.ID] != nil && !e.retiring[entry.ID] && e.usedBy(entry.ID, leaving) == nil {
				leaving[entry.ID] = true
				changed = true
			}
		}
	}
	return leaving
}

func (e *Extensions) save(list []installedEntry, pending []pendingRemoval) error {
	if list == nil {
		list = []installedEntry{}
	}
	format := 1
	if len(pending) > 0 {
		format = 2
	}
	if err := writeAtomically(e.dataDir, filepath.Join(e.dataDir, extensionsFile), installedList{Format: format, Installed: list, Pending: pending}); err != nil {
		return fmt.Errorf("le volume de données n’accepte pas l’écriture (%s)", describe(err))
	}
	return nil
}

// States lists the extensions of this image, then those installed but
// missing from it.
func (e *Extensions) States() []ExtensionState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.states()
}

func (e *Extensions) states() []ExtensionState {
	var out []ExtensionState
	for _, id := range e.order {
		m := e.available[id].Manifest()
		st := ExtensionState{ID: id, Name: m.Name, Summary: m.Summary, Available: true, Installed: e.isInstalled(id), Problem: e.problems[id],
			Provides: m.Provides, Needs: m.Needs}
		for _, entry := range e.installed {
			if entry.ID == id {
				st.Auto = entry.Auto
				st.UsedBy = e.usedBy(id, nil)
				e.describeRemoval(&st)
			}
		}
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
		st := ExtensionState{ID: id, Name: id, Installed: true, Problem: e.problems[id]}
		e.describeRemoval(&st)
		out = append(out, st)
	}
	return out
}

// Navigation implements extension.Services: the sections of the running
// extensions, in the order of this image.
func (e *Extensions) Navigation() []extension.NavEntry {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var out []extension.NavEntry
	for _, id := range e.order {
		in := e.running[id]
		if in == nil {
			continue
		}
		for _, sec := range in.run.Sections() {
			out = append(out, extension.NavEntry{Title: sec.Title, Href: sectionHref(id, sec.Path), Icon: sec.Icon, Kind: sec.Kind, Scope: sec.Scope, Lists: sec.Lists, Also: alsoListed(sec)})
		}
	}
	return out
}

// maxAlso bounds the other kinds a section may list.
const maxAlso = 8

// alsoListed keeps the other kinds of a section of the library that are
// valid, with a title that can be shown, without repeats nor its own kind.
func alsoListed(sec extension.Section) []extension.Listed {
	if sec.Kind != extension.SectionMain || sec.Lists == "" {
		return nil
	}
	var out []extension.Listed
	seen := map[string]bool{sec.Lists: true}
	for _, a := range sec.Also {
		if len(out) == maxAlso {
			break
		}
		title := strings.TrimSpace(a.Title)
		if !extension.ValidKind(a.Kind) || seen[a.Kind] || title == "" || !cleanText(title) || utf8.RuneCountInString(title) > maxSourceName {
			continue
		}
		seen[a.Kind] = true
		out = append(out, extension.Listed{Kind: a.Kind, Title: title})
	}
	return out
}

// Library implements extension.Services.
func (e *Extensions) Library(kind string) []extension.Entry { return e.catalog.library(kind) }

// Entry implements extension.Services.
func (e *Extensions) Entry(ref string) (extension.Entry, bool) { return e.catalog.entry(ref) }

// held is a running extension taken for a call outside HTTP: its removal
// waits for release, and ctx is cancelled if it is removed meanwhile.
type held struct {
	id  string
	run extension.Running
	ctx context.Context
	in  *instance
	end func()
}

func (h held) release() { h.end() }

// hold takes, among the running extensions and in the order of this image,
// only those that want reports: the removal of any other one never waits for
// this call. Each one taken must be released once, when its call is over.
func (e *Extensions) hold(ctx context.Context, want func(extension.Running) bool) []held {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var out []held
	for _, id := range e.order {
		in := e.running[id]
		if in == nil || !want(in.run) {
			continue
		}
		out = append(out, take(ctx, id, in))
	}
	return out
}

// holdOne takes one extension if it is still running and wanted.
func (e *Extensions) holdOne(ctx context.Context, id string, want func(extension.Running) bool) (held, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	in := e.running[id]
	if in == nil || !want(in.run) {
		return held{}, false
	}
	return take(ctx, id, in), true
}

// wanted lists, in the order of this image, the running extensions that
// want reports, without taking them.
func (e *Extensions) wanted(want func(extension.Running) bool) []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var out []string
	for _, id := range e.order {
		if in := e.running[id]; in != nil && want(in.run) {
			out = append(out, id)
		}
	}
	return out
}

// take is called with e.mu held.
func take(ctx context.Context, id string, in *instance) held {
	in.requests.Add(1)
	c, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(in.ctx, cancel)
	var once sync.Once
	return held{id: id, run: in.run, ctx: c, in: in, end: func() {
		once.Do(func() {
			stop()
			cancel()
			in.requests.Done()
		})
	}}
}

func isIllustrator(r extension.Running) bool { _, ok := r.(extension.Illustrator); return ok }
func isBackdrop(r extension.Running) bool {
	_, ok := r.(extension.BackdropIllustrator)
	return ok
}
func isPortraitist(r extension.Running) bool { _, ok := r.(extension.Portraitist); return ok }
func isSearcher(r extension.Running) bool    { _, ok := r.(extension.Searcher); return ok }
func isInformer(r extension.Running) bool    { _, ok := r.(extension.Informer); return ok }
func isLister(r extension.Running) bool      { _, ok := r.(extension.Lister); return ok }

// CommitEntry implements extension.Services.
func (e *Extensions) CommitEntry(ref, version string, commit func() error) error {
	return e.catalog.commit(ref, version, commit)
}

// Image implements extension.Services: the first image an Illustrator gives
// for the item, asking them in turn until one has one. Each one is taken just
// before its call and released when it returns: removing an illustrator not
// being asked never waits, and one removed between two turns is skipped.
func (e *Extensions) Image(ctx context.Context, ref string) string {
	return e.illustration(ctx, ref, isIllustrator, func(ctx context.Context, r extension.Running, it extension.Entry) string {
		return r.(extension.Illustrator).Image(ctx, it)
	})
}

// Backdrop implements extension.Services, as Image does.
func (e *Extensions) Backdrop(ctx context.Context, ref string) string {
	return e.illustration(ctx, ref, isBackdrop, func(ctx context.Context, r extension.Running, it extension.Entry) string {
		return r.(extension.BackdropIllustrator).Backdrop(ctx, it)
	})
}

// Portraits implements extension.Services: only the people asked, with an
// image of this server. When two sources know a person, the first of the
// image answers.
func (e *Extensions) Portraits(ctx context.Context, people []string) map[string]string {
	out := map[string]string{}
	for _, id := range e.wanted(isPortraitist) {
		h, ok := e.holdOne(ctx, id, isPortraitist)
		if !ok {
			continue
		}
		found := h.run.(extension.Portraitist).Portraits(h.ctx, people)
		gone := h.ctx.Err() != nil
		h.release()
		if gone {
			continue
		}
		for _, p := range people {
			if out[p] != "" {
				continue
			}
			if img, ok := localPath(found[p]); ok {
				out[p] = img
			}
		}
	}
	return out
}

func (e *Extensions) illustration(ctx context.Context, ref string, able func(extension.Running) bool, ask func(context.Context, extension.Running, extension.Entry) string) string {
	entry, ok := e.catalog.entry(ref)
	if !ok {
		return ""
	}
	for _, id := range e.wanted(able) {
		if ctx.Err() != nil {
			return ""
		}
		h, ok := e.holdOne(ctx, id, able)
		if !ok {
			continue
		}
		img, valid := localPath(ask(h.ctx, h.run, entry))
		valid = valid && h.ctx.Err() == nil
		h.release()
		if valid {
			return img
		}
	}
	return ""
}

// Facts implements extension.Services. Only items of the index are kept; when
// two sources know the same item, the first of the image answers for it.
func (e *Extensions) Facts(ctx context.Context, kind string) map[string]extension.Facts {
	out := map[string]extension.Facts{}
	for _, id := range e.wanted(isInformer) {
		h, ok := e.holdOne(ctx, id, isInformer)
		if !ok {
			continue
		}
		found := h.run.(extension.Informer).Facts(h.ctx, kind)
		gone := h.ctx.Err() != nil
		h.release()
		if gone {
			continue
		}
		for ref, f := range found {
			if _, seen := out[ref]; seen {
				continue
			}
			if it, ok := e.catalog.entry(ref); ok && it.Kind == kind {
				out[ref] = qualifiedFacts(id, f)
			}
		}
	}
	return out
}

// Suggest implements extension.Services. A result leading to an item of the
// index is not a suggestion: it is left out.
func (e *Extensions) Suggest(ctx context.Context, kind string, limit int) []extension.Result {
	var out []extension.Result
	for _, id := range e.wanted(isInformer) {
		h, ok := e.holdOne(ctx, id, isInformer)
		if !ok {
			continue
		}
		found := h.run.(extension.Informer).Suggest(h.ctx, kind, limit)
		gone := h.ctx.Err() != nil
		h.release()
		if gone {
			continue
		}
		for _, r := range keepResults(ofKinds(found, []string{kind}), limit) {
			if _, in := e.catalog.at(r.Href); in || len(out) >= limit {
				continue
			}
			r.InLibrary, r.Local, r.ID = false, "", qualified(id, r.ID)
			out = append(out, r)
		}
	}
	return out
}

// Bounds of what a Lister gives.
const (
	maxLists     = 8
	maxListItems = 60
)

// Lists implements extension.Services. When two sources have the same list,
// the first of the image gives it.
func (e *Extensions) Lists(ctx context.Context, kind string) []extension.List {
	var out []extension.List
	seen := map[string]bool{}
	for _, id := range e.wanted(isLister) {
		h, ok := e.holdOne(ctx, id, isLister)
		if !ok {
			continue
		}
		found := h.run.(extension.Lister).Lists(h.ctx, kind)
		gone := h.ctx.Err() != nil
		h.release()
		if gone {
			continue
		}
		for _, l := range found[:min(len(found), maxLists)] {
			if !extension.ValidKind(l.ID) || seen[l.ID] {
				continue
			}
			seen[l.ID] = true
			if !validRegion(l.Region) {
				l.Region = ""
			}
			// The same words of two sources are not the same generation.
			l.Generation = id + ":" + l.Generation
			l.Items = keepResults(ofKinds(l.Items, []string{kind}), maxListItems)
			for i := range l.Items {
				it := &l.Items[i]
				it.ID = qualified(id, it.ID)
				_, it.InLibrary = e.catalog.at(it.Href)
				if _, in := e.catalog.at(it.Local); in {
					it.InLibrary = true
				} else {
					it.Local = ""
				}
			}
			out = append(out, l)
		}
	}
	return out
}

func validRegion(s string) bool {
	return len(s) == 2 && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z'
}

// qualified returns the identifier a source gives if it is qualified by it
// ("tmdb:42"), "" otherwise: two sources never name the same thing by chance.
func qualified(source, id string) string {
	if rest, ok := strings.CutPrefix(id, source+":"); !ok || rest == "" || len(id) > 100 || !cleanText(id) {
		return ""
	}
	return id
}

// qualifiedFacts keeps, of the identifiers of the item, its collection and its
// studios, those qualified by the source. The codes of the countries (ISO)
// and the people (addresses of their pages) are not. What the source gave
// may be its own memory: nothing of it is changed in place.
func qualifiedFacts(source string, f extension.Facts) extension.Facts {
	f.ID, f.CollectionID = qualified(source, f.ID), qualified(source, f.CollectionID)
	if len(f.Studios) > 0 {
		studios := make([]extension.Named, len(f.Studios))
		for i, s := range f.Studios {
			studios[i] = extension.Named{ID: qualified(source, s.ID), Name: s.Name}
		}
		f.Studios = studios
	}
	return f
}

// Sources implements extension.Services. The names are asked without the
// lock, each extension held meanwhile.
func (e *Extensions) Sources() []extension.Source {
	list := e.hold(context.Background(), isSearcher)
	out := make([]extension.Source, 0, len(list))
	for _, h := range list {
		out = append(out, extension.Source{ID: h.id, Name: sourceName(h), Kinds: sourceKinds(h)})
		h.release()
	}
	return out
}

// maxSourceKinds bounds the kinds a source may claim.
const maxSourceKinds = 16

// sourceKinds are the kinds a Searcher says it finds: valid, without
// repeats, at most maxSourceKinds.
func sourceKinds(h held) []string {
	ks, ok := h.run.(extension.KindSearcher)
	if !ok {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, k := range ks.SearchKinds() {
		if len(out) == maxSourceKinds {
			break
		}
		if extension.ValidKind(k) && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// sourceName is the name a Searcher gives, made safe to show (cleanLabel);
// its identifier when empty.
func sourceName(h held) string {
	return cleanLabel(h.run.(extension.Searcher).SearchName(), maxSourceName, h.id)
}

// sourceResults are the results of one Searcher.
type sourceResults struct {
	Source  extension.Source
	Results []extension.Result
	Problem string
}

// searchSources asks the chosen Searchers at the same time. It returns when
// all have answered or when wait is over, whichever comes first: a source
// late or answering after its time is reported as such and its answer
// ignored. A late call still holds its extension until it returns, so that
// a removal waits for it before deleting the data.
func (e *Extensions) searchSources(ctx context.Context, ids map[string]bool, text string, limit int, wait time.Duration) []sourceResults {
	return e.searchSourcesOf(ctx, ids, nil, text, limit, wait)
}

// searchSourcesOf is searchSources for the kinds checked in the filters: a
// FilteredSearcher is asked only for those it finds, and its results of
// another kind are dropped. kinds nil: every source is called with Search.
func (e *Extensions) searchSourcesOf(ctx context.Context, ids, kinds map[string]bool, text string, limit int, wait time.Duration) []sourceResults {
	list := e.hold(ctx, isSearcher)
	// Every slot is made before any call starts, and each call writes only
	// to the slot it is given, through its channel.
	type answer struct {
		i   int
		res sourceResults
	}
	var calls []held
	var out []sourceResults
	for _, h := range list {
		if !ids[h.id] {
			h.release()
			continue
		}
		calls = append(calls, h)
		out = append(out, sourceResults{Source: extension.Source{ID: h.id, Name: sourceName(h)}, Problem: "pas de réponse à temps"})
	}
	answers := make(chan answer, len(calls))
	deadline, stop := context.WithTimeout(ctx, wait)
	defer stop()
	for i, h := range calls {
		src := out[i].Source
		// The kinds asked of a FilteredSearcher, in the order it gives them.
		var asked []string
		if _, ok := h.run.(extension.FilteredSearcher); ok && kinds != nil {
			for _, k := range sourceKinds(h) {
				if kinds[k] {
					asked = append(asked, k)
				}
			}
		}
		go func(i int, h held, src extension.Source, asked []string) {
			defer h.release()
			c, cancel := context.WithCancel(h.ctx)
			defer cancel()
			stopOnDeadline := context.AfterFunc(deadline, cancel)
			defer stopOnDeadline()
			var found []extension.Result
			var err error
			if len(asked) > 0 {
				found, err = h.run.(extension.FilteredSearcher).SearchOf(c, text, asked, limit)
				found = ofKinds(found, asked)
			} else {
				found, err = h.run.(extension.Searcher).Search(c, text, limit)
			}
			res := sourceResults{Source: src}
			switch {
			case c.Err() != nil:
				// Too late, or cancelled: whatever came back is not kept.
				res.Problem = "pas de réponse à temps"
			case err != nil:
				res.Problem = cleanLabel(err.Error(), maxSourceProblem, "erreur de la source")
			default:
				res.Results = keepResults(found, limit)
			}
			answers <- answer{i, res}
		}(i, h, src, asked)
	}
	for range calls {
		select {
		case a := <-answers:
			out[a.i] = a.res
		case <-deadline.Done():
			return out
		}
	}
	return out
}

// ofKinds keeps the results of the kinds asked.
func ofKinds(found []extension.Result, kinds []string) []extension.Result {
	var out []extension.Result
	for _, r := range found {
		for _, k := range kinds {
			if r.Kind == k {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// keepResults keeps, normalized, at most limit of the results that
// checkResult accepts.
func keepResults(found []extension.Result, limit int) []extension.Result {
	kept := []extension.Result{}
	for _, r := range found {
		r, ok := checkResult(r)
		if !ok {
			continue
		}
		kept = append(kept, r)
		if len(kept) == limit {
			break
		}
	}
	return kept
}

// search lists the items of the index matching q.
func (e *Extensions) search(q query) []extension.Entry { return e.catalog.search(q) }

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
	for _, in := range stopping {
		e.catalog.withdraw(in.pub)
	}
	e.mu.Unlock()
	for id, in := range stopping {
		in.stop(id)
	}
}

// sectionHref builds the home page link of a section.
func sectionHref(id, path string) string {
	return "/x/" + id + "/" + strings.TrimPrefix(path, "/")
}
