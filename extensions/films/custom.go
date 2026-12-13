package films

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Changes the user made to films, kept apart from the index: a new scan
// never loses them. A film keeps them as long as its identifier stays the
// same (same file in the media folder).
const customFile = "personnalisation.json"

const maxCustomTitle = 200

// Custom is what the user changed on one film. Each field is shown instead
// of the value read from the folder name.
type Custom struct {
	Title string `json:"title"`
	// SortTitle "" means: sorted like Title (declared, not a removal).
	SortTitle string `json:"sortTitle,omitempty"`
	// Year 0 means: no year, even if the folder gives one.
	Year int `json:"year"`
	// Revision counts the changes of this film, so that a form shown before
	// another change is refused instead of overwriting it.
	Revision int `json:"revision"`
}

type savedCustom struct {
	Format int               `json:"format"`
	Films  map[string]Custom `json:"films"`
	// Revisions of the films whose changes were removed: a form shown before
	// the removal still carries the old revision.
	Removed map[string]int `json:"removed,omitempty"`
}

func (r *running) loadCustom() (savedCustom, error) {
	empty := savedCustom{Format: 1, Films: map[string]Custom{}, Removed: map[string]int{}}
	raw, err := os.ReadFile(filepath.Join(r.env.Data, customFile))
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return savedCustom{}, err
	}
	var s savedCustom
	if json.Unmarshal(raw, &s) != nil || s.Format != 1 {
		return savedCustom{}, errors.New(customFile + " illisible")
	}
	if s.Films == nil {
		s.Films = map[string]Custom{}
	}
	if s.Removed == nil {
		s.Removed = map[string]int{}
	}
	return s, nil
}

// revision of a film's changes, also after they were removed.
func (s savedCustom) revision(id string) int {
	if c, ok := s.Films[id]; ok {
		return c.Revision
	}
	return s.Removed[id]
}

// shown is a film as the pages show it, with the user's changes.
type shown struct {
	Film
	Folder    Film // as read from the folder
	SortTitle string
	Custom    bool
}

func apply(f Film, c Custom, ok bool) shown {
	s := shown{Film: f, Folder: f, SortTitle: f.Title}
	if ok {
		s.Title, s.Year, s.Custom = c.Title, c.Year, true
		s.SortTitle = c.Title
		if c.SortTitle != "" {
			s.SortTitle = c.SortTitle
		}
	}
	return s
}

// sortShown orders films with the same rule as Sort, on their sort title.
func sortShown(list []shown) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := SortKey(list[i].SortTitle), SortKey(list[j].SortTitle)
		if a != b {
			return a < b
		}
		if list[i].Year != list[j].Year {
			return list[i].Year < list[j].Year
		}
		return list[i].Path < list[j].Path
	})
}

// fields reads a small form and refuses any field it does not expect.
func fields(w http.ResponseWriter, req *http.Request, names ...string) (map[string]string, bool) {
	req.Body = http.MaxBytesReader(w, req.Body, 16<<10)
	if req.ParseForm() != nil || req.URL.RawQuery != "" {
		return nil, false
	}
	allowed := map[string]bool{}
	for _, n := range names {
		allowed[n] = true
	}
	out := map[string]string{}
	for name, values := range req.PostForm {
		if !allowed[name] || len(values) != 1 {
			return nil, false
		}
		out[name] = values[0]
	}
	for _, n := range names {
		if _, ok := out[n]; !ok {
			return nil, false
		}
	}
	return out, true
}

var (
	errForm        = errors.New("Formulaire incomplet ou inattendu.")
	errCustomTitle = errors.New("Le titre ne peut pas être vide, ni dépasser 200 caractères.")
	errCustomSort  = errors.New("Le titre pour le tri ne peut pas dépasser 200 caractères.")
	errCustomYear  = errors.New("L’année doit avoir quatre chiffres (de 1870 à 2200), ou rester vide si elle est inconnue.")
	errCustomOld   = errors.New("Ce film a été modifié depuis l’affichage de cette page. Rechargez-la et recommencez.")
	errCustomGone  = errors.New("Ce film n’est plus dans l’index.")
)

func cleanTitle(s string, required bool) (string, bool) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxCustomTitle || (required && s == "") {
		return "", false
	}
	for _, c := range s {
		if unicode.IsControl(c) {
			return "", false
		}
	}
	return s, true
}

// customize saves the changes of one film (POST fiche/{id}/modifier).
func (r *running) customize(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	values, ok := fields(w, req, "revision", "titre", "tri", "annee")
	if !ok {
		r.detailProblem(w, req, id, http.StatusBadRequest, errForm)
		return
	}
	revision, err := strconv.Atoi(values["revision"])
	if err != nil || revision < 0 {
		r.detailProblem(w, req, id, http.StatusBadRequest, errForm)
		return
	}
	title, ok := cleanTitle(values["titre"], true)
	if !ok {
		r.detailProblem(w, req, id, http.StatusBadRequest, errCustomTitle)
		return
	}
	sortTitle, ok := cleanTitle(values["tri"], false)
	if !ok {
		r.detailProblem(w, req, id, http.StatusBadRequest, errCustomSort)
		return
	}
	if sortTitle == title {
		sortTitle = ""
	}
	year := 0
	if a := strings.TrimSpace(values["annee"]); a != "" {
		y, err := strconv.Atoi(a)
		if err != nil || len(a) != 4 || y < 1870 || y > 2200 {
			r.detailProblem(w, req, id, http.StatusBadRequest, errCustomYear)
			return
		}
		year = y
	}
	err = r.writeCustom(id, revision, &Custom{Title: title, SortTitle: sortTitle, Year: year})
	r.afterCustom(w, req, id, err, "modifie")
}

// restore removes the changes of one film (POST fiche/{id}/retablir).
func (r *running) restore(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	values, ok := fields(w, req, "revision")
	if !ok {
		r.detailProblem(w, req, id, http.StatusBadRequest, errForm)
		return
	}
	revision, err := strconv.Atoi(values["revision"])
	if err != nil || revision < 0 {
		r.detailProblem(w, req, id, http.StatusBadRequest, errForm)
		return
	}
	err = r.writeCustom(id, revision, nil)
	r.afterCustom(w, req, id, err, "retabli")
}

func (r *running) afterCustom(w http.ResponseWriter, req *http.Request, id string, err error, state string) {
	switch {
	case err == nil:
		w.Header().Set("Location", "../"+id+"?etat="+state)
		w.WriteHeader(http.StatusSeeOther)
	case errors.Is(err, errCustomOld):
		r.detailProblem(w, req, id, http.StatusConflict, err)
	case errors.Is(err, errCustomGone):
		http.NotFound(w, req)
	default:
		r.env.Log.Printf("personnalisation : %v", err)
		r.detailProblem(w, req, id, http.StatusInternalServerError, errors.New("Les modifications n’ont pas pu être enregistrées dans le volume."))
	}
}

// writeCustom replaces (or removes, with nil) the changes of a film. The
// film must still be indexed and the revision must be the one the form was
// shown with; both are checked under the lock that covers the write.
func (r *running) writeCustom(id string, revision int, c *Custom) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[id]; !ok {
		return errCustomGone
	}
	if r.custom.revision(id) != revision {
		return errCustomOld
	}
	if c == nil {
		if _, ok := r.custom.Films[id]; !ok {
			return errCustomOld
		}
	}
	next := savedCustom{Format: 1, Films: map[string]Custom{}, Removed: map[string]int{}}
	for k, v := range r.custom.Films {
		next.Films[k] = v
	}
	for k, v := range r.custom.Removed {
		next.Removed[k] = v
	}
	if c == nil {
		delete(next.Films, id)
		next.Removed[id] = revision + 1
	} else {
		c.Revision = revision + 1
		next.Films[id] = *c
		delete(next.Removed, id)
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(r.env.Data, customFile, raw); err != nil {
		return err
	}
	r.custom = next
	r.refresh()
	return nil
}

// ——— Films de la bibliothèque parmi des suggestions ———

const maxAsked = 24

// present answers which films of a list are in the library (GET presents).
// The list comes as repeated titre, original and annee parameters, in the
// same order; the answer gives, for each film found, its position in the
// list and the address of its page, relative to this extension.
func (r *running) present(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	titles, originals, years := q["titre"], q["original"], q["annee"]
	if len(titles) == 0 || len(titles) > maxAsked || len(originals) != len(titles) || len(years) != len(titles) || len(q) != 3 {
		http.Error(w, "Liste invalide.", http.StatusBadRequest)
		return
	}
	type asked struct {
		keys [2]string
		year int
	}
	list := make([]asked, len(titles))
	for i := range titles {
		y := 0
		if years[i] != "" {
			n, err := strconv.Atoi(years[i])
			if err != nil || n < 0 || n > 2200 {
				http.Error(w, "Année invalide.", http.StatusBadRequest)
				return
			}
			y = n
		}
		if utf8.RuneCountInString(titles[i]) > maxCustomTitle || utf8.RuneCountInString(originals[i]) > maxCustomTitle {
			http.Error(w, "Titre trop long.", http.StatusBadRequest)
			return
		}
		list[i] = asked{keys: [2]string{matchKey(titles[i]), matchKey(originals[i])}, year: y}
	}
	type found struct {
		Index int    `json:"index"`
		Href  string `json:"href"`
	}
	out := struct {
		Films []found `json:"films"`
	}{Films: []found{}}
	r.mu.RLock()
	for i, a := range list {
		for _, f := range r.shown {
			if a.year != 0 && f.Year != 0 && f.Year != a.year {
				continue
			}
			if sameFilm(a.keys, matchKey(f.Title)) || (f.Custom && sameFilm(a.keys, matchKey(f.Folder.Title))) {
				out.Films = append(out.Films, found{Index: i, Href: "fiche/" + f.ID})
				break
			}
		}
	}
	r.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

func sameFilm(keys [2]string, k string) bool {
	return k != "" && (k == keys[0] || k == keys[1])
}

// matchKey compares titles without case, accents or punctuation.
func matchKey(s string) string {
	s = unaccent.Replace(strings.ToLower(s))
	var b strings.Builder
	space := false
	for _, c := range s {
		switch {
		case unicode.IsLetter(c) || unicode.IsDigit(c):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(c)
			space = false
		default:
			space = true
		}
	}
	return b.String()
}
