package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"mosaune/internal/extension"
)

// What TMDB knows of each film of the library, by its Ref in the kernel's
// index: the TMDB film it matches, and the images the user chose.
const filmsFile = "films.json"

// filmState is kept per film of the library.
type filmState struct {
	// ID is the TMDB film; 0 when none was found.
	ID int `json:"id"`
	// Title and Year were searched to find ID (automatic match): a film
	// whose title or year changes is searched again.
	Title   string    `json:"title,omitempty"`
	Year    int       `json:"year,omitempty"`
	Checked time.Time `json:"checked"`
	// Manual: chosen by the user, never searched again.
	Manual bool `json:"manual,omitempty"`
	// Images chosen by the user among those TMDB offers for ID; "" leaves
	// TMDB's own choice (for the logo: none).
	Poster   string `json:"poster,omitempty"`
	Backdrop string `json:"backdrop,omitempty"`
	Logo     string `json:"logo,omitempty"`
	// Art is TMDB's own poster of ID, shown in the lists and the search.
	Art string `json:"art,omitempty"`
	// Revision counts the changes, so that a form shown before another
	// change is refused instead of overwriting it.
	Revision int `json:"revision"`
}

// valid reports whether the match still applies to the film as indexed.
func (s filmState) valid(e extension.Entry, now time.Time) bool {
	if s.Manual {
		return true
	}
	if s.Checked.IsZero() || s.Title != e.Title || s.Year != e.Year {
		return false
	}
	return s.ID > 0 || now.Sub(s.Checked) < missingTTL
}

type savedFilms struct {
	Format int                  `json:"format"`
	Films  map[string]filmState `json:"films"`
}

func (r *running) loadFilms() (map[string]filmState, error) {
	raw, err := os.ReadFile(filepath.Join(r.env.Data, filmsFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]filmState{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s savedFilms
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 {
		return nil, errors.New(filmsFile + " illisible")
	}
	if s.Films == nil {
		s.Films = map[string]filmState{}
	}
	return s.Films, nil
}

// saveFilms writes the states; the caller holds fmu for writing.
func (r *running) saveFilms() error {
	raw, err := json.Marshal(savedFilms{Format: 1, Films: r.films})
	if err != nil {
		return err
	}
	return writeFile(r.env.Data, filmsFile, raw)
}

func (r *running) state(ref string) (filmState, bool) {
	r.fmu.RLock()
	defer r.fmu.RUnlock()
	s, ok := r.films[ref]
	return s, ok
}

var errNoKey = errors.New("Aucune clé TMDB n’est enregistrée.")

// link returns the match of a film of the library, searching TMDB when it
// has none or no longer applies. The match found is written only if, at that
// moment, the key is still the one used, the film is still as it was read
// in the index, and its state has not changed meanwhile.
func (r *running) link(ctx context.Context, e extension.Entry) (filmState, error) {
	st, _ := r.state(e.Ref)
	if st.valid(e, time.Now()) {
		return st, nil
	}
	s := r.session()
	if s.key == nil {
		return st, errNoKey
	}
	c, done := s.bind(ctx)
	defer done()
	found, err := r.client.match(c, *s.key, e.Title, e.Year)
	if errors.Is(err, errNotFound) {
		found, err = searchResult{}, nil
	}
	if err != nil {
		if s.ctx.Err() != nil && ctx.Err() == nil {
			err = errKeyChanged
		}
		return st, err
	}
	next, ok := r.setAuto(e, st.Revision, s.rev, found, true)
	if !ok {
		// Changed meanwhile: what is current now is shown.
		cur, _ := r.state(e.Ref)
		if !cur.valid(e, time.Now()) {
			return cur, errKeyChanged
		}
		return cur, nil
	}
	return next, nil
}

var errKeyChanged = errors.New("la clé TMDB a changé pendant la recherche ; rechargez la page")

// setAuto records an automatic match found with the key of revision keyRev
// for the entry e, from the state revision seen. Nothing is written if the
// key changed, if e changed or left the index, or if the state changed
// meanwhile (the user chose a film): false. write false leaves the file to
// the caller (resolver).
func (r *running) setAuto(e extension.Entry, seen, keyRev int, found searchResult, write bool) (filmState, bool) {
	var next filmState
	applied := false
	err := r.env.Services.CommitEntry(e.Ref, e.Version, func() error {
		r.keyHeld(keyRev, func() {
			r.fmu.Lock()
			defer r.fmu.Unlock()
			cur := r.films[e.Ref]
			if cur.Revision != seen || cur.Manual {
				return
			}
			next = filmState{ID: found.ID, Title: e.Title, Year: e.Year, Checked: time.Now().UTC(), Revision: cur.Revision + 1, Art: imagePath(found.PosterPath)}
			if found.ID == cur.ID {
				// Same film: the chosen images still apply.
				next.Poster, next.Backdrop, next.Logo = cur.Poster, cur.Backdrop, cur.Logo
			}
			r.films[e.Ref] = next
			r.dirty = true
			if write {
				r.flush()
			}
			applied = true
		})
		return nil
	})
	return next, err == nil && applied
}

// flush writes the states if they changed; the caller holds fmu.
func (r *running) flush() {
	if !r.dirty {
		return
	}
	if err := r.saveFilms(); err != nil {
		r.env.Log.Printf("correspondances : %v", err)
		return
	}
	r.dirty = false
}

// ——— Recherche des correspondances en arrière-plan ———

// resolve finds, a little at a time, the TMDB film of every film of the
// library, so that the suggestions know which films are there without
// waiting for each page to be opened. It stops when ctx is cancelled.
func (r *running) resolve(ctx context.Context, every time.Duration) {
	defer r.wg.Done()
	// What is already on the server first, soon; TMDB a little later.
	t := time.NewTimer(time.Second)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return
	case <-t.C:
	}
	r.forgetOlder(r.summarySaved)
	r.publishPeople()
	r.saveSummary()
	t.Reset(9 * time.Second)
	failures := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-r.wake:
			// Another key or region: what failed before may work now.
			failures = 0
		case <-r.soon:
			// The pass to come keeps its time.
			r.sagasPass(ctx, false)
			continue
		}
		r.failed.Store(false)
		// The actors known from the saved details, even without a key.
		r.publishPeople()
		pause := r.resolvePass(ctx)
		// A few calls a day: before the details, which can take long.
		r.listsPass(ctx, r.env.Zone.Now())
		if pause == 0 && !r.failed.Load() && ctx.Err() == nil {
			pause = r.prefetchPass(ctx)
		}
		r.publishPeople()
		r.saveSummary()
		if pause == 0 && !r.failed.Load() && ctx.Err() == nil {
			r.sagasPass(ctx, false) // the details say which sagas there are
		}
		if r.failed.Load() {
			failures++
		} else {
			failures = 0
		}
		t.Reset(max(pause, retryAfter(every, failures, maxRetry)))
	}
}

// maxRetry is the longest wait between two passes while TMDB is down.
const maxRetry = 30 * time.Minute

// retryAfter is the wait before asking again after that many failures in a
// row: first, then twice as long each time, up to most.
func retryAfter(first time.Duration, failures int, most time.Duration) time.Duration {
	wait := first
	for range failures - 1 {
		if wait *= 2; wait >= most {
			return max(first, most)
		}
	}
	return wait
}

// poke makes the background work start again now.
func (r *running) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// resolveGap spaces the searches of the background matching (shorter in
// the tests).
var resolveGap = 400 * time.Millisecond

// resolvePass searches the films without a valid match and returns how long
// to wait before the next pass. It works with the key current at its start:
// a change of key cancels the call in progress and ends the pass, and
// nothing found with the old key is written.
func (r *running) resolvePass(ctx context.Context) time.Duration {
	s := r.session()
	if s.key == nil {
		return 0
	}
	c, done := s.bind(ctx)
	defer done()
	defer func() {
		r.fmu.Lock()
		r.flush()
		r.fmu.Unlock()
	}()
	n := 0
	for _, e := range r.env.Services.Library(extension.KindFilm) {
		if c.Err() != nil {
			return 0
		}
		st, _ := r.state(e.Ref)
		if st.valid(e, time.Now()) {
			continue
		}
		r.attend(ctx)
		found, err := r.client.match(c, *s.key, e.Title, e.Year)
		switch {
		case c.Err() != nil:
			return 0
		case errors.Is(err, errNotFound):
			found = searchResult{}
		case errors.Is(err, errBusy):
			r.failed.Store(true)
			return time.Minute
		case err != nil:
			// Refused key, network: tried again at a later pass.
			r.failed.Store(true)
			return 0
		}
		if _, ok := r.setAuto(e, st.Revision, s.rev, found, false); !ok && s.ctx.Err() != nil {
			return 0
		}
		// Slowly: the pages being viewed keep most of TMDB's allowance.
		select {
		case <-c.Done():
			return 0
		case <-time.After(resolveGap):
		}
		if n++; n%25 == 0 {
			r.fmu.Lock()
			r.flush()
			r.fmu.Unlock()
		}
	}
	return 0
}

// prefetchPass runs prefetch with the key current at its start, like
// resolvePass.
func (r *running) prefetchPass(ctx context.Context) time.Duration {
	s := r.session()
	if s.key == nil {
		return 0
	}
	c, done := s.bind(ctx)
	defer done()
	return r.prefetch(c)
}

// prefetch saves the details of the matched films that have none yet, or
// only in a former format: the actors, themes and sagas of the library are
// then known without opening each film. It stops at the first failure, tried
// again at a later pass; a film TMDB no longer has is only skipped.
func (r *running) prefetch(c context.Context) time.Duration {
	byID, _ := r.library()
	ids := make([]int, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		if r.credits.current(id) {
			continue
		}
		if saved, ok := r.readCache(detailsName(id)); ok && saved.Format == cacheFormat {
			r.credits.remember(saved.Details)
			r.credits.markCurrent(id)
			continue
		}
		r.attend(c)
		d, note, _, err := r.fetchDetails(c, id, true)
		switch {
		case c.Err() != nil:
			return 0
		case errors.Is(err, errNotFound):
			r.credits.markCurrent(id)
			continue
		case errors.Is(err, errBusy):
			r.failed.Store(true)
			return time.Minute
		case err != nil || note != "":
			r.failed.Store(true)
			return 0
		}
		r.credits.remember(d)
		r.credits.markCurrent(id)
		select {
		case <-c.Done():
			return 0
		case <-time.After(resolveGap):
		}
	}
	return 0
}

// ——— Bibliothèque : quels films TMDB y sont ———

// library maps TMDB films to the films of the library that match them. The
// films whose match is not known yet are returned apart: they are compared
// by title and year, so that no film is said absent only because it was not
// searched yet.
func (r *running) library() (map[int]extension.Entry, []extension.Entry) {
	byID, loose, _ := r.libraryAll()
	return byID, loose
}

// libraryAll also returns the films searched without result. They match no
// TMDB film and are never compared to lead to one; a collection only says
// that they may be one of its films.
func (r *running) libraryAll() (byID map[int]extension.Entry, loose, unfound []extension.Entry) {
	byID = map[int]extension.Entry{}
	now := time.Now()
	entries := r.env.Services.Library(extension.KindFilm)
	r.fmu.RLock()
	defer r.fmu.RUnlock()
	for _, e := range entries {
		st, ok := r.films[e.Ref]
		switch {
		case ok && st.valid(e, now):
			if st.ID <= 0 {
				unfound = append(unfound, e)
			} else if _, taken := byID[st.ID]; !taken {
				byID[st.ID] = e
			}
		default:
			loose = append(loose, e)
		}
	}
	return byID, loose, unfound
}

// looseIndex finds the films not matched yet by their folded titles. Folding
// a title costs more than comparing it: made once for a whole answer, the
// index is used for every TMDB film of it, then dropped.
type looseIndex struct {
	films []extension.Entry
	named map[string][]int // places in films, each once and in order
}

func newLooseIndex(loose []extension.Entry) looseIndex {
	x := looseIndex{films: loose, named: make(map[string][]int, len(loose))}
	for i, e := range loose {
		x.add(e.Title, i)
		for _, n := range e.Other {
			x.add(n, i)
		}
	}
	return x
}

func (x looseIndex) add(name string, i int) {
	k := extension.Fold(name)
	if at := x.named[k]; len(at) == 0 || at[len(at)-1] != i {
		x.named[k] = append(at, i)
	}
}

// find compares a TMDB film with the films not matched yet, by title and
// year. Only a single candidate counts: with two files of the same title and
// year, the TMDB film leads to neither until a match is confirmed.
func (x looseIndex) find(title, original, year string) (extension.Entry, bool) {
	if len(x.films) == 0 {
		return extension.Entry{}, false
	}
	y, _ := strconv.Atoi(year)
	found := -1
	for _, k := range []string{extension.Fold(title), extension.Fold(original)} {
		if k == "" {
			continue // a title without letters nor digits says nothing
		}
		for _, i := range x.named[k] {
			if at := x.films[i].Year; i == found || (y != 0 && at != 0 && at != y) {
				continue
			}
			if found >= 0 {
				return extension.Entry{}, false
			}
			found = i
		}
	}
	if found < 0 {
		return extension.Entry{}, false
	}
	return x.films[found], true
}

// has: a film not matched yet has this title, whatever its year.
func (x looseIndex) has(title, original string) bool {
	if len(x.films) == 0 {
		return false
	}
	if len(x.named[extension.Fold(title)]) > 0 {
		return true
	}
	k := extension.Fold(original)
	return k != "" && len(x.named[k]) > 0
}

// tmdbFilm is a TMDB film of a list (search answer, suggestions) to place
// in the library.
type tmdbFilm struct {
	ID                    int
	Title, Original, Year string
}

// placeAll finds the film of the library each TMDB film of one list leads
// to: its confirmed match, or else the single film matched by title and year
// — and only if no other TMDB film of the list matches that file the same
// way. Two TMDB films of the same title and year thus stay distinct, each
// with its own page, until the match of the file is confirmed.
func placeAll(byID map[int]extension.Entry, loose []extension.Entry, films []tmdbFilm) map[int]extension.Entry {
	return placeIn(byID, newLooseIndex(loose), films)
}

// placeIn is placeAll for several lists of the same moment.
func placeIn(byID map[int]extension.Entry, loose looseIndex, films []tmdbFilm) map[int]extension.Entry {
	out := map[int]extension.Entry{}
	guess := map[int]extension.Entry{}
	claims := map[string]int{}
	for _, f := range films {
		if e, ok := byID[f.ID]; ok {
			out[f.ID] = e
			continue
		}
		if _, seen := guess[f.ID]; seen {
			continue
		}
		if e, ok := loose.find(f.Title, f.Original, f.Year); ok {
			guess[f.ID] = e
			claims[e.Ref]++
		}
	}
	for id, e := range guess {
		if claims[e.Ref] == 1 {
			out[id] = e
		}
	}
	return out
}

// ——— Formulaires de la fenêtre Modifier ———

var (
	errStale  = errors.New("modifié depuis l’affichage")
	errGone   = errors.New("film absent de l’index")
	errChoice = errors.New("choix impossible")
)

// back sends the browser to the film's page, with a fixed state that Films
// shows (extension.FilmDetails).
func back(w http.ResponseWriter, e extension.Entry, err error) {
	state := "etat=enregistre"
	switch {
	case errors.Is(err, errStale):
		state = "probleme=conflit"
	case err != nil:
		state = "probleme=echec"
	}
	w.Header().Set("Location", e.Href+"?"+state)
	w.WriteHeader(http.StatusSeeOther)
}

// readElement reads the fields common to the forms of a film: its Ref, which
// must be in the index, the version of that entry when the form was shown
// and the revision of its state. stale: the film changed in the index since
// (reindexed, renamed…).
func (r *running) readElement(values map[string]string) (e extension.Entry, revision int, stale, ok bool) {
	e, ok = r.env.Services.Entry(values["element"])
	if !ok || e.Kind != extension.KindFilm || values["version"] == "" {
		return extension.Entry{}, 0, false, false
	}
	revision, err := strconv.Atoi(values["revision"])
	if err != nil || revision < 0 {
		return extension.Entry{}, 0, false, false
	}
	return e, revision, e.Version != values["version"], true
}

// chooseImage saves an image choice (POST films/choix): type affiche, fond
// or logo; image the name of an image TMDB offers for the matched film, or
// "defaut" for TMDB's own choice (no logo).
func (r *running) chooseImage(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "element", "version", "revision", "type", "image")
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	e, revision, stale, ok := r.readElement(values)
	kind, image := values["type"], values["image"]
	if !ok || (kind != "affiche" && kind != "fond" && kind != "logo") || (image != "defaut" && imagePath(image) == "") {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	if stale {
		back(w, e, errStale)
		return
	}
	// Saved data only: no call to TMDB, no key involved (-1).
	err := r.writeState(e, revision, -1, func(st *filmState) error {
		if st.ID <= 0 || !st.valid(e, time.Now()) {
			return errStale
		}
		file := ""
		if image != "defaut" {
			saved, ok := r.readCache(detailsName(st.ID))
			if !ok || !offers(saved.Details, kind, image) {
				return errChoice
			}
			file = image
		}
		switch kind {
		case "affiche":
			st.Poster = file
		case "fond":
			st.Backdrop = file
		default:
			st.Logo = file
		}
		return nil
	})
	back(w, e, err)
}

// offers reports whether TMDB offers this image of this kind for the film.
func offers(d *Details, kind, file string) bool {
	list := d.Images.Posters
	switch kind {
	case "fond":
		list = d.Images.Backdrops
	case "logo":
		list = d.Images.Logos
	}
	for _, im := range list {
		if im.FilePath == file {
			return true
		}
	}
	return false
}

// rematch sets the TMDB film of a film of the library (POST
// films/correspondance): id a TMDB identifier, or "auto" to go back to the
// search by title and year.
func (r *running) rematch(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "element", "version", "revision", "id")
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	e, revision, stale, ok := r.readElement(values)
	id := 0
	if ok && values["id"] != "auto" {
		n, err := strconv.Atoi(values["id"])
		if err != nil || n <= 0 || n > maxTMDBID {
			ok = false
		}
		id = n
	}
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	if stale {
		back(w, e, errStale)
		return
	}
	art, keyRev := "", -1
	if id > 0 {
		// The film must exist: its details are fetched now (no lock held),
		// and kept. If they come from TMDB, the choice is written only with
		// the same key.
		d, _, rev, err := r.load(req.Context(), id)
		if err != nil {
			if req.Context().Err() != nil {
				return
			}
			r.env.Log.Printf("correspondance %d : %v", id, err)
			back(w, e, errChoice)
			return
		}
		art, keyRev = d.PosterPath, rev
	}
	err := r.writeState(e, revision, keyRev, func(st *filmState) error {
		if id == 0 {
			if !st.Manual {
				return errStale
			}
			// Searched again from the title and year at the next view.
			*st = filmState{Revision: st.Revision}
			return nil
		}
		changed := st.ID != id
		st.ID, st.Manual, st.Title, st.Year, st.Checked, st.Art = id, true, "", 0, time.Now().UTC(), imagePath(art)
		if changed {
			st.Poster, st.Backdrop, st.Logo = "", "", ""
		}
		return nil
	})
	if err == nil {
		// The actors follow the film chosen.
		r.publishPeople()
	}
	back(w, e, err)
}

const maxTMDBID = 1 << 30

// writeState changes the state of a film. Everything that decided the change
// is checked again until it is written: the entry e of the index (its
// version, through CommitEntry, which keeps the index from changing during
// the write), the key the data were obtained with (keyRev, -1 for saved
// data), and the revision the form was shown with. No network call happens
// meanwhile.
func (r *running) writeState(e extension.Entry, revision, keyRev int, change func(*filmState) error) error {
	err := r.env.Services.CommitEntry(e.Ref, e.Version, func() error {
		var err error
		if !r.keyHeld(keyRev, func() { err = r.applyState(e.Ref, revision, change) }) {
			return errStale
		}
		return err
	})
	if errors.Is(err, extension.ErrEntryChanged) {
		return errStale
	}
	return err
}

// applyState is the write itself, under the locks of writeState.
func (r *running) applyState(ref string, revision int, change func(*filmState) error) error {
	r.fmu.Lock()
	defer r.fmu.Unlock()
	cur := r.films[ref]
	if cur.Revision != revision {
		return errStale
	}
	next := cur
	if err := change(&next); err != nil {
		return err
	}
	next.Revision = revision + 1
	r.films[ref] = next
	if err := r.saveFilms(); err != nil {
		r.films[ref] = cur
		r.env.Log.Printf("choix : %v", err)
		return err
	}
	// Everything is written, the resolver's pending matches too.
	r.dirty = false
	return nil
}

// cleanQuery checks a title typed in the edit window.
func cleanQuery(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxTitle
}
