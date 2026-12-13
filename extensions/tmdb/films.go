package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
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
// has none or no longer applies.
func (r *running) link(ctx context.Context, e extension.Entry) (filmState, error) {
	st, _ := r.state(e.Ref)
	if st.valid(e, time.Now()) {
		return st, nil
	}
	key, _ := r.current()
	if key == nil {
		return st, errNoKey
	}
	found, err := r.client.match(ctx, *key, e.Title, e.Year)
	if errors.Is(err, errNotFound) {
		found, err = searchResult{}, nil
	}
	if err != nil {
		return st, err
	}
	next, _ := r.setAuto(e, st.Revision, found, true)
	return next, nil
}

// setAuto records an automatic match found from the revision seen, unless
// the state changed meanwhile (the user chose one): the current state is
// then returned. write false leaves the file to the caller (resolver).
func (r *running) setAuto(e extension.Entry, seen int, found searchResult, write bool) (filmState, bool) {
	r.fmu.Lock()
	defer r.fmu.Unlock()
	cur := r.films[e.Ref]
	if cur.Revision != seen || cur.Manual {
		return cur, false
	}
	id := found.ID
	next := filmState{ID: id, Title: e.Title, Year: e.Year, Checked: time.Now().UTC(), Revision: cur.Revision + 1, Art: imagePath(found.PosterPath)}
	if id == cur.ID {
		// Same film: the chosen images still apply.
		next.Poster, next.Backdrop, next.Logo = cur.Poster, cur.Backdrop, cur.Logo
	}
	r.films[e.Ref] = next
	r.dirty = true
	if write {
		r.flush()
	}
	return next, true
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
	t := time.NewTimer(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		pause := r.resolvePass(ctx)
		if pause < every {
			pause = every
		}
		t.Reset(pause)
	}
}

// resolveGap spaces the searches of the background matching (shorter in
// the tests).
var resolveGap = 400 * time.Millisecond

// resolvePass searches the films without a valid match and returns how long
// to wait before the next pass.
func (r *running) resolvePass(ctx context.Context) time.Duration {
	key, _ := r.current()
	if key == nil {
		return 0
	}
	defer func() {
		r.fmu.Lock()
		r.flush()
		r.fmu.Unlock()
	}()
	done := 0
	for _, e := range r.env.Services.Library(extension.KindFilm) {
		if ctx.Err() != nil {
			return 0
		}
		st, _ := r.state(e.Ref)
		if st.valid(e, time.Now()) {
			continue
		}
		found, err := r.client.match(ctx, *key, e.Title, e.Year)
		switch {
		case errors.Is(err, errNotFound):
			found = searchResult{}
		case errors.Is(err, errBusy):
			return time.Minute
		case err != nil:
			// Refused key, network: tried again at the next pass.
			return 0
		}
		r.setAuto(e, st.Revision, found, false)
		// Slowly: the pages being viewed keep most of TMDB's allowance.
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(resolveGap):
		}
		if done++; done%25 == 0 {
			r.fmu.Lock()
			r.flush()
			r.fmu.Unlock()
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
	byID := map[int]extension.Entry{}
	var loose []extension.Entry
	now := time.Now()
	entries := r.env.Services.Library(extension.KindFilm)
	r.fmu.RLock()
	defer r.fmu.RUnlock()
	for _, e := range entries {
		st, ok := r.films[e.Ref]
		switch {
		case ok && st.valid(e, now):
			if _, taken := byID[st.ID]; st.ID > 0 && !taken {
				byID[st.ID] = e
			}
		default:
			loose = append(loose, e)
		}
	}
	return byID, loose
}

// findLoose compares a TMDB film with the films not matched yet.
func findLoose(loose []extension.Entry, title, original, year string) (extension.Entry, bool) {
	keys := []string{extension.Fold(title), extension.Fold(original)}
	y, _ := strconv.Atoi(year)
	for _, e := range loose {
		if y != 0 && e.Year != 0 && e.Year != y {
			continue
		}
		names := append([]string{e.Title}, e.Other...)
		for _, n := range names {
			k := extension.Fold(n)
			if k != "" && (k == keys[0] || k == keys[1]) {
				return e, true
			}
		}
	}
	return extension.Entry{}, false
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
// must be in the index, and the revision the form was shown with.
func (r *running) readElement(values map[string]string) (extension.Entry, int, bool) {
	e, ok := r.env.Services.Entry(values["element"])
	if !ok || e.Kind != extension.KindFilm {
		return extension.Entry{}, 0, false
	}
	revision, err := strconv.Atoi(values["revision"])
	if err != nil || revision < 0 {
		return extension.Entry{}, 0, false
	}
	return e, revision, true
}

// choose saves an image choice (POST films/choix): type affiche, fond or
// logo; image the name of an image TMDB offers for the matched film, or
// "defaut" for TMDB's own choice (no logo).
func (r *running) chooseImage(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "element", "revision", "type", "image")
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	e, revision, ok := r.readElement(values)
	kind, image := values["type"], values["image"]
	if !ok || (kind != "affiche" && kind != "fond" && kind != "logo") || (image != "defaut" && imagePath(image) == "") {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	err := r.writeState(e, revision, func(st *filmState) error {
		if st.ID <= 0 {
			return errChoice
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
	values, ok := form(w, req, "element", "revision", "id")
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	e, revision, ok := r.readElement(values)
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
	art := ""
	if id > 0 {
		// The film must exist: its details are fetched now, and kept.
		d, _, err := r.load(req.Context(), id)
		if err == nil {
			art = d.PosterPath
		}
		if err != nil {
			if req.Context().Err() != nil {
				return
			}
			r.env.Log.Printf("correspondance %d : %v", id, err)
			back(w, e, errChoice)
			return
		}
	}
	err := r.writeState(e, revision, func(st *filmState) error {
		if id == 0 {
			if !st.Manual {
				return errStale
			}
			// Searched again from the title and year at the next view.
			*st = filmState{}
			return nil
		}
		changed := st.ID != id
		st.ID, st.Manual, st.Title, st.Year, st.Checked, st.Art = id, true, "", 0, time.Now().UTC(), art
		if changed {
			st.Poster, st.Backdrop, st.Logo = "", "", ""
		}
		return nil
	})
	back(w, e, err)
}

const maxTMDBID = 1 << 30

// writeState changes the state of a film if its revision is still the one
// the form was shown with and the film is still in the index; both are
// checked under the lock that covers the write.
func (r *running) writeState(e extension.Entry, revision int, change func(*filmState) error) error {
	r.fmu.Lock()
	defer r.fmu.Unlock()
	if _, ok := r.env.Services.Entry(e.Ref); !ok {
		return errGone
	}
	cur := r.films[e.Ref]
	if cur.Revision != revision {
		return errStale
	}
	next := cur
	if err := change(&next); err != nil {
		return err
	}
	next.Revision = revision + 1
	r.films[e.Ref] = next
	if err := r.saveFilms(); err != nil {
		r.films[e.Ref] = cur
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
