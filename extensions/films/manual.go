package films

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"mosaune/internal/extension"
)

// The collections the user makes. Each is a file of its own, so that a
// change writes that one only and a file that cannot be read keeps the
// others working. They need no source, and the switch of the automatic
// collections does not concern them.
const (
	manualDir = "collections"

	maxManual      = 500  // collections
	maxManualFilms = 1000 // films in one
	maxOverview    = 2000 // characters
	maxManualFile  = 4 << 20

	// manualKind qualifies their identifiers where those of the sources are
	// used too: the filter of the library.
	manualKind = "manuelle"
)

var (
	manualID   = regexp.MustCompile(`^[0-9a-f]{16}$`)
	filmID     = manualID
	manualFile = regexp.MustCompile(`^[0-9a-f]{16}\.json$`)
)

type savedCollection struct {
	Format    int    `json:"format"`
	Title     string `json:"title"`
	SortTitle string `json:"sortTitle,omitempty"` // "": sorted like Title
	Overview  string `json:"overview,omitempty"`
	// ByDate shows the films in the order of their release. Films keeps the
	// order chosen by the user in both cases.
	ByDate   bool          `json:"byDate"`
	Films    []savedMember `json:"films"`
	Poster   savedPicture  `json:"poster"`
	Backdrop savedPicture  `json:"backdrop"`
	Revision int           `json:"revision"`
}

// savedMember is a film by its identifier. Title and Year are those it had
// when it was added: they name it when its file cannot be found.
type savedMember struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
}

// savedPicture is the picture of a film, or a file sent by the user
// (pictures.go). Neither: that of the first film which has one.
type savedPicture struct {
	Film string `json:"film,omitempty"`
	File string `json:"file,omitempty"`
}

func (c *savedCollection) sortKey() string {
	if c.SortTitle != "" {
		return SortKey(c.SortTitle)
	}
	return SortKey(c.Title)
}

func (c *savedCollection) place(film string) int {
	for i, m := range c.Films {
		if m.ID == film {
			return i
		}
	}
	return -1
}

type manualStore struct {
	writing sync.Mutex // one change at a time, held while the disk writes
	mu      sync.RWMutex
	// all is replaced with its collections, which are never changed in place.
	all map[string]*savedCollection
	// broken files are kept as they are and never written over.
	broken map[string]bool
	byFilm map[string][]extension.Named // made when asked, dropped by a change
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:]) // never fails
	return hex.EncodeToString(b[:])
}

func parseManual(id string, raw []byte) (*savedCollection, bool) {
	var c savedCollection
	if json.Unmarshal(raw, &c) != nil || c.Format != 1 || c.Revision < 1 || len(c.Films) > maxManualFilms {
		return nil, false
	}
	title, ok := cleanTitle(c.Title, true)
	if !ok || title != c.Title {
		return nil, false
	}
	seen := make(map[string]bool, len(c.Films))
	for _, m := range c.Films {
		if !filmID.MatchString(m.ID) || seen[m.ID] {
			return nil, false
		}
		seen[m.ID] = true
	}
	for _, p := range []savedPicture{c.Poster, c.Backdrop} {
		if (p.Film != "" && !filmID.MatchString(p.Film)) || (p.File != "" && !ownPicture(id, p.File)) || (p.Film != "" && p.File != "") {
			return nil, false
		}
	}
	return &c, true
}

// loadManual reads the collections once, at start.
func (r *running) loadManual() {
	s := &r.manual
	s.all, s.broken = map[string]*savedCollection{}, map[string]bool{}
	dir := filepath.Join(r.env.Data, manualDir)
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.env.Log.Printf("collections : %v", err)
	}
	same := map[string]string{} // a film of many collections keeps one name in memory
	one := func(v string) string {
		if k, ok := same[v]; ok {
			return k
		}
		same[v] = v
		return v
	}
	for _, f := range files {
		name := f.Name()
		if strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp") {
			_ = os.Remove(filepath.Join(dir, name)) // a write interrupted
			continue
		}
		if !manualFile.MatchString(name) {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		var c *savedCollection
		ok := false
		if info, err := f.Info(); err == nil && info.Mode().IsRegular() && info.Size() <= maxManualFile {
			if raw, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
				c, ok = parseManual(id, raw)
			}
		}
		if !ok {
			s.broken[id] = true
			r.env.Log.Printf("collection %s illisible : fichier gardé tel quel", id)
			continue
		}
		for i, m := range c.Films {
			c.Films[i].ID, c.Films[i].Title = one(m.ID), one(m.Title)
		}
		s.all[id] = c
	}
	r.sweepPictures()
}

func (s *manualStore) get(id string) (c *savedCollection, broken bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.all[id], s.broken[id]
}

func (s *manualStore) count() (readable, broken int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.all), len(s.broken)
}

type namedCollectionFile struct {
	ID string
	*savedCollection
}

// list gives them by title.
func (s *manualStore) list() []namedCollectionFile {
	s.mu.RLock()
	out := make([]namedCollectionFile, 0, len(s.all))
	for id, c := range s.all {
		out = append(out, namedCollectionFile{id, c})
	}
	s.mu.RUnlock()
	keys := make(map[string]string, len(out))
	for _, c := range out {
		keys[c.ID] = c.sortKey()
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := keys[out[i].ID], keys[out[j].ID]; a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// filmCollections gives the collections of each film, for the filter of the
// library. The map is shared: it is read only.
func (s *manualStore) filmCollections() map[string][]extension.Named {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byFilm == nil {
		s.byFilm = map[string][]extension.Named{}
		for id, c := range s.all {
			n := extension.Named{ID: manualKind + ":" + id, Name: c.Title}
			for _, m := range c.Films {
				s.byFilm[m.ID] = append(s.byFilm[m.ID], n)
			}
		}
	}
	return s.byFilm
}

func (s *manualStore) set(id string, c *savedCollection) {
	s.mu.Lock()
	if c == nil {
		delete(s.all, id)
	} else {
		s.all[id] = c
	}
	s.byFilm = nil
	s.mu.Unlock()
}

var (
	errManualGone     = errors.New("Cette collection n’existe plus.")
	errManualOld      = errors.New("Cette collection a changé depuis l’affichage de cette page. Rechargez-la et recommencez.")
	errManualBroken   = errors.New("Le fichier de cette collection est illisible. Il est gardé tel quel dans le volume.")
	errManualTitle    = errors.New("Le titre ne peut pas être vide, ni dépasser 200 caractères.")
	errManualSort     = errors.New("Le titre pour le tri ne peut pas dépasser 200 caractères.")
	errManualOverview = errors.New("La description ne peut pas dépasser 2 000 caractères.")
	errManualMany     = errors.New("La limite de 500 collections est atteinte. Supprimez-en une pour en créer une autre.")
	errManualFull     = errors.New("Une collection ne peut pas dépasser 1 000 films : aucun n’a été ajouté.")
	errManualFilm     = errors.New("Ce film n’est plus dans la bibliothèque : rien n’a été modifié.")
	errManualFound    = errors.New("Ce film n’est plus introuvable, ou n’est plus dans la collection. Rechargez la page.")
)

func cleanText(s string, limit int) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit {
		return "", false
	}
	for _, c := range s {
		if unicode.IsControl(c) && c != '\n' {
			return "", false
		}
	}
	return s, true
}

// member names a film of the library as it is now.
func (r *running) member(id string) (savedMember, bool) {
	f, _, ok := r.film(id)
	return savedMember{ID: id, Title: f.Title, Year: f.Year}, ok
}

func (r *running) saveManual(id string, c *savedCollection) error {
	raw, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	dir := filepath.Join(r.env.Data, manualDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := writeFile(dir, id+".json", raw); err != nil {
		return err
	}
	r.manual.set(id, c)
	return nil
}

// createManual makes a collection, with a first film or none. The page gives
// its identifier: a form sent twice makes only one.
func (r *running) createManual(id, title, film string) error {
	s := &r.manual
	s.writing.Lock()
	defer s.writing.Unlock()
	c := &savedCollection{Format: 1, Title: title, Films: []savedMember{}, Revision: 1}
	if film != "" {
		m, ok := r.member(film)
		if !ok {
			return errManualFilm
		}
		c.Films = append(c.Films, m)
	}
	was, broken := s.get(id)
	if broken {
		return errManualBroken
	}
	if was != nil {
		if was.Revision == 1 && was.Title == title && len(was.Films) == len(c.Films) && (film == "" || was.Films[0].ID == film) {
			return nil
		}
		return errManualOld
	}
	if n, bad := s.count(); n+bad >= maxManual {
		return errManualMany
	}
	return r.saveManual(id, c)
}

// held returns the collection a form was shown for. The caller holds
// writing until its write is done.
func (s *manualStore) held(id string, revision int) (*savedCollection, error) {
	c, broken := s.get(id)
	switch {
	case broken:
		return nil, errManualBroken
	case c == nil:
		return nil, errManualGone
	case c.Revision != revision:
		return nil, errManualOld
	}
	return c, nil
}

func (c *savedCollection) next() *savedCollection {
	n := *c
	n.Films = append(make([]savedMember, 0, len(c.Films)+1), c.Films...)
	n.Revision++
	return &n
}

// writeManual changes one collection; change gets a copy and refuses with an
// error. It returns the new revision. Files of pictures no longer used are
// removed once the collection is written.
func (r *running) writeManual(id string, revision int, change func(*savedCollection) error) (int, error) {
	s := &r.manual
	s.writing.Lock()
	defer s.writing.Unlock()
	was, err := s.held(id, revision)
	if err != nil {
		return 0, err
	}
	c := was.next()
	if err := change(c); err != nil {
		return 0, err
	}
	if err := r.saveManual(id, c); err != nil {
		return 0, err
	}
	for _, old := range []string{was.Poster.File, was.Backdrop.File} {
		if old != "" && old != c.Poster.File && old != c.Backdrop.File {
			r.dropPicture(old)
		}
	}
	return c.Revision, nil
}

func (r *running) deleteManual(id string, revision int) error {
	s := &r.manual
	s.writing.Lock()
	defer s.writing.Unlock()
	c, err := s.held(id, revision)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(r.env.Data, manualDir, id+".json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.set(id, nil)
	for _, p := range []string{c.Poster.File, c.Backdrop.File} {
		if p != "" {
			r.dropPicture(p)
		}
	}
	return nil
}

// addFilms puts films at the end, in the order given. One already there
// keeps its place.
func (r *running) addFilms(id string, revision int, films []string) (int, error) {
	return r.writeManual(id, revision, func(c *savedCollection) error {
		for _, f := range films {
			m, ok := r.member(f)
			if !ok {
				return errManualFilm
			}
			if c.place(f) < 0 {
				c.Films = append(c.Films, m)
			}
		}
		if len(c.Films) > maxManualFilms {
			return errManualFull
		}
		return nil
	})
}

func (r *running) removeFilm(id string, revision int, film string) (int, error) {
	return r.writeManual(id, revision, func(c *savedCollection) error {
		i := c.place(film)
		if i < 0 {
			return errManualOld
		}
		c.Films = append(c.Films[:i], c.Films[i+1:]...)
		return nil
	})
}

// moveFilm gives a film the place to, counted from 0, in the user's order.
func (r *running) moveFilm(id string, revision int, film string, to int) (int, error) {
	return r.writeManual(id, revision, func(c *savedCollection) error {
		i := c.place(film)
		if i < 0 || to < 0 || to >= len(c.Films) {
			return errManualOld
		}
		m := c.Films[i]
		if i < to {
			copy(c.Films[i:to], c.Films[i+1:to+1])
		} else {
			copy(c.Films[to+1:i+1], c.Films[to:i])
		}
		c.Films[to] = m
		return nil
	})
}

// replaceFilm puts a film of the library in the place of one that cannot be
// found: the user says it is the same. It is then so in every collection.
func (r *running) replaceFilm(id string, revision int, old, by string) error {
	s := &r.manual
	s.writing.Lock()
	defer s.writing.Unlock()
	c, err := s.held(id, revision)
	if err != nil {
		return err
	}
	if _, here := r.member(old); here || c.place(old) < 0 {
		return errManualFound
	}
	if _, ok := r.member(by); !ok {
		return errManualFilm
	}
	return r.relink(map[string]string{old: by})
}

// relink follows films whose file moved, from their old identifier to the
// new one. The caller holds writing. Done twice, it changes nothing more.
func (r *running) relink(moved map[string]string) error {
	if len(moved) == 0 {
		return nil
	}
	var failed error
	for _, was := range r.manual.list() {
		touched := moved[was.Poster.Film] != "" || moved[was.Backdrop.Film] != ""
		for _, m := range was.Films {
			touched = touched || moved[m.ID] != ""
		}
		if !touched {
			continue
		}
		c := was.next()
		seen := make(map[string]bool, len(c.Films))
		kept := c.Films[:0]
		for _, m := range c.Films {
			if to := moved[m.ID]; to != "" {
				if now, ok := r.member(to); ok {
					m = now
				} else {
					m.ID = to
				}
			}
			if !seen[m.ID] {
				seen[m.ID] = true
				kept = append(kept, m)
			}
		}
		c.Films = kept
		for _, p := range []*savedPicture{&c.Poster, &c.Backdrop} {
			if to := moved[p.Film]; to != "" {
				p.Film = to
			}
		}
		if err := r.saveManual(was.ID, c); err != nil {
			failed = err
		}
	}
	return failed
}
