package tmdb

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// What the user changed on people: the name shown, the name used to sort,
// the portrait chosen among those TMDB offers. Kept apart from the cache of
// TMDB, so that a refresh never loses it, and keyed by TMDB identifier, the
// identity of the person everywhere (page, cast rows, index, search). Each
// choice goes before what TMDB says, wherever the person is shown.
const peopleCustomFile = "personnes-personnalisees.json"

const maxPersonName = 200

// personCustom is what the user changed on one person. Each field holds only
// what the user chose: "" means TMDB's own (Name, Portrait) or sorted by
// the name shown (SortName), so that a name TMDB corrects later is followed
// as long as the user did not choose another. A person with nothing chosen
// has no entry.
type personCustom struct {
	Name     string `json:"name,omitempty"`
	SortName string `json:"sortName,omitempty"`
	Portrait string `json:"portrait,omitempty"`
	// Revision counts the changes of this person, so that a form shown
	// before another change is refused instead of overwriting it.
	Revision int `json:"revision"`
}

type savedPeopleCustom struct {
	Format int                     `json:"format"`
	People map[string]personCustom `json:"people"`
	// Revisions of the people whose changes were removed: a form shown
	// before the removal still carries the old revision.
	Removed map[string]int `json:"removed,omitempty"`
}

// peopleCustom holds the changes in memory; every change is written before
// it is kept.
type peopleCustom struct {
	mu    sync.RWMutex
	saved savedPeopleCustom
	dir   string
	// problem: the file could not be read; nothing is written over it.
	problem error
}

func openPeopleCustom(dir string) *peopleCustom {
	c := &peopleCustom{dir: dir, saved: savedPeopleCustom{Format: 1, People: map[string]personCustom{}, Removed: map[string]int{}}}
	raw, err := os.ReadFile(filepath.Join(dir, peopleCustomFile))
	if errors.Is(err, os.ErrNotExist) {
		return c
	}
	var s savedPeopleCustom
	if err != nil || json.Unmarshal(raw, &s) != nil || s.Format != 1 {
		c.problem = errors.New(peopleCustomFile + " illisible")
		return c
	}
	if s.People == nil {
		s.People = map[string]personCustom{}
	}
	if s.Removed == nil {
		s.Removed = map[string]int{}
	}
	c.saved = s
	return c
}

// get returns the changes of a person and their revision.
func (c *peopleCustom) get(id int) (personCustom, int, bool) {
	if c == nil {
		return personCustom{}, 0, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	key := strconv.Itoa(id)
	p, ok := c.saved.People[key]
	if ok {
		return p, p.Revision, true
	}
	return personCustom{}, c.saved.Removed[key], false
}

// all copies the changes, by TMDB identifier.
func (c *peopleCustom) all() map[int]personCustom {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[int]personCustom, len(c.saved.People))
	for k, p := range c.saved.People {
		if id, err := strconv.Atoi(k); err == nil {
			out[id] = p
		}
	}
	return out
}

var (
	errEmptyName = errors.New("nom vide")
	errPortrait  = errors.New("portrait non proposé")
	// errUnknown: nothing known here names this person (no film of the
	// library, no page saved); nothing is written for it.
	errUnknown = errors.New("personne inconnue")
)

// change applies f to the changes of a person shown at revision, writes the
// file, then keeps the result. The revision is checked and f runs under the
// lock: two forms shown at the same revision cannot both succeed. remove
// drops the changes (back to TMDB), keeping the revision.
func (c *peopleCustom) change(id, revision int, remove bool, f func(*personCustom) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.problem != nil {
		return c.problem
	}
	key := strconv.Itoa(id)
	cur, had := c.saved.People[key]
	rev := c.saved.Removed[key]
	if had {
		rev = cur.Revision
	}
	if rev != revision {
		return errStale
	}
	next := savedPeopleCustom{Format: 1, People: make(map[string]personCustom, len(c.saved.People)+1), Removed: make(map[string]int, len(c.saved.Removed)+1)}
	for k, v := range c.saved.People {
		next.People[k] = v
	}
	for k, v := range c.saved.Removed {
		next.Removed[k] = v
	}
	if remove {
		if !had {
			return nil
		}
		delete(next.People, key)
		next.Removed[key] = rev + 1
	} else {
		p := cur
		if err := f(&p); err != nil {
			return err
		}
		if p.Name == "" && p.SortName == "" && p.Portrait == "" {
			// Back to all of TMDB's: no entry, the revision kept.
			delete(next.People, key)
			next.Removed[key] = rev + 1
		} else {
			p.Revision = rev + 1
			next.People[key] = p
			delete(next.Removed, key)
		}
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(c.dir, peopleCustomFile, raw); err != nil {
		return err
	}
	c.saved = next
	return nil
}

// cleanName checks a name typed in the edit window: trimmed, valid, without
// control characters, at most maxPersonName characters.
func cleanName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxPersonName {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return s, true
}

// shownPerson is a person as shown, with the user's changes over TMDB's.
type shownPerson struct {
	Name, SortName, Portrait string
	Custom                   bool
	TMDBName                 string // the name TMDB gives, when changed
}

// showPerson applies the changes of the user to the name and portrait known
// from TMDB.
func (r *running) showPerson(id int, name, portrait string) shownPerson {
	out := shownPerson{Name: name, Portrait: portrait}
	if c, _, ok := r.custom.get(id); ok {
		// Only what the user chose; the rest stays TMDB's.
		out.Custom = true
		if c.Name != "" && c.Name != name {
			out.TMDBName = name
			out.Name = c.Name
		}
		out.SortName = c.SortName
		if c.Portrait != "" {
			out.Portrait = c.Portrait
		}
	}
	return out
}

// ——— Formulaires de la fenêtre Modifier d'une personne ———

// backToPerson sends the browser to the person's page in Films, with a fixed
// state that Films shows.
func (r *running) backToPerson(w http.ResponseWriter, req *http.Request, id int, state string, err error) {
	if errors.Is(err, errUnknown) {
		http.Error(w, "Personne inconnue.", http.StatusNotFound)
		return
	}
	switch {
	case errors.Is(err, errStale):
		state = "probleme=conflit"
	case errors.Is(err, errEmptyName):
		state = "probleme=nom"
	case errors.Is(err, errPortrait):
		state = "probleme=portrait"
	case err != nil:
		r.env.Log.Printf("personnalisation : %v", err)
		state = "probleme=echec"
	}
	pages := r.personPages()
	if pages == "" {
		http.Error(w, "Aucune page de personnes n’est installée.", http.StatusNotFound)
		return
	}
	w.Header().Set("Location", pages+strconv.Itoa(id)+"?"+state)
	w.WriteHeader(http.StatusSeeOther)
}

// readPersonForm reads the fields common to the forms of a person: its TMDB
// identifier and the revision of its changes when the form was shown.
func readPersonForm(values map[string]string) (id, revision int, ok bool) {
	id, err := strconv.Atoi(values["reference"])
	if err != nil || id <= 0 || id > maxTMDBID {
		return 0, 0, false
	}
	revision, err = strconv.Atoi(values["revision"])
	if err != nil || revision < 0 {
		return 0, 0, false
	}
	return id, revision, true
}

// customizePerson saves the name shown and the name for sorting (POST
// personnes/modifier). An empty name is refused, never taken as a removal.
// The form also sends the name it was filled with (nom-initial): a name left
// as shown is not a choice, whatever TMDB says since, and what was chosen
// before stays. A name typed is the user's, except the one TMDB gives, which
// is TMDB's again. An empty sort name, or the name shown, means: sorted by the
// name shown. The portrait chosen is kept.
func (r *running) customizePerson(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "reference", "revision", "nom", "nom-initial", "tri")
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	id, revision, ok := readPersonForm(values)
	name, nameOK := cleanName(values["nom"])
	sortName, sortOK := cleanName(values["tri"])
	if !ok || !nameOK || !sortOK {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	err := errEmptyName
	if name != "" {
		err = r.custom.change(id, revision, false, func(p *personCustom) error {
			// Read under the lock of the change, from what is known here
			// only: no call to TMDB.
			tmdb := r.tmdbName(id)
			if tmdb == "" {
				return errUnknown
			}
			if name != strings.TrimSpace(values["nom-initial"]) {
				p.Name = ""
				if name != tmdb {
					p.Name = name
				}
			}
			p.SortName = ""
			if sortName != name {
				p.SortName = sortName
			}
			return nil
		})
	}
	if err == nil {
		r.publishPeople()
	}
	r.backToPerson(w, req, id, "etat=enregistre", err)
}

// choosePortrait saves the portrait (POST personnes/portrait): image the
// name of a portrait TMDB offers for this person, as saved with its page, or
// "defaut" for TMDB's own. The name and sort name stay as they were: a
// portrait chosen alone never fixes TMDB's name. No call to TMDB.
func (r *running) choosePortrait(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "reference", "revision", "image")
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	id, revision, ok := readPersonForm(values)
	image := values["image"]
	if !ok || (image != "defaut" && imagePath(image) == "") {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	err := r.custom.change(id, revision, false, func(p *personCustom) error {
		if r.tmdbName(id) == "" {
			return errUnknown
		}
		file := ""
		if image != "defaut" {
			// Read under the lock of the change: the choice is checked
			// against the portraits saved at the time of the write.
			saved, ok := r.readPerson(id)
			if !ok || !offersPortrait(saved.Person, image) {
				return errPortrait
			}
			file = image
		}
		p.Portrait = file
		return nil
	})
	if err == nil {
		r.publishPeople()
	}
	r.backToPerson(w, req, id, "etat=enregistre", err)
}

// restorePerson removes the changes of a person (POST personnes/retablir).
func (r *running) restorePerson(w http.ResponseWriter, req *http.Request) {
	values, ok := form(w, req, "reference", "revision")
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	id, revision, ok := readPersonForm(values)
	if !ok {
		http.Error(w, "Formulaire incomplet ou inattendu.", http.StatusBadRequest)
		return
	}
	err := r.custom.change(id, revision, true, nil)
	if err == nil {
		r.publishPeople()
	}
	r.backToPerson(w, req, id, "etat=retabli", err)
}

func offersPortrait(p *Person, file string) bool {
	if p == nil {
		return false
	}
	if p.ProfilePath == file {
		return true
	}
	for _, im := range p.Images.Profiles {
		if im.FilePath == file {
			return true
		}
	}
	return false
}

// tmdbName is the name TMDB gives a person, chosen as for their page: the
// films of the library, then the other credits read, then the saved page;
// "" when unknown.
func (r *running) tmdbName(id int) string {
	if p := r.people()[id]; p != nil {
		return p.Name
	}
	if n, _ := r.knownPerson(id); n != "" {
		return n
	}
	if saved, ok := r.readPerson(id); ok {
		return strings.TrimSpace(saved.Person.Name)
	}
	return ""
}

// Leading words that are not part of a biography. TMDB gives the French
// biography of some people with "Web recherché" glued to the first word
// (Vin Diesel, seen in December 2026). Only these words, at the very start
// and standing apart from what follows, are removed; the rest of the text
// is kept as TMDB gives it.
var biographyNoise = []string{"Web recherché", "Web recherche"}

func cleanBiography(s string) string {
	s = strings.TrimSpace(s)
	for _, noise := range biographyNoise {
		rest, ok := strings.CutPrefix(s, noise)
		if !ok {
			continue
		}
		first, _ := utf8.DecodeRuneInString(rest)
		// "Web recherchéNé…", "Web recherché : Né…", but not a word that
		// goes on ("Web recherchées…").
		if rest == "" || unicode.IsUpper(first) || unicode.IsSpace(first) || unicode.IsPunct(first) {
			return strings.TrimLeft(rest, " \t\r\n:.-–—")
		}
	}
	return s
}
