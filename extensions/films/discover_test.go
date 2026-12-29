package films

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"mosaune/internal/extension"
)

// manyFilms makes a synthetic library: n films of 1960 to 2025, and, with
// facts, what a source would say of them.
func manyFilms(t testing.TB, n int, facts bool) fstest.MapFS {
	t.Helper()
	media := fstest.MapFS{}
	testFacts, testSuggested = map[string]extension.Facts{}, nil
	t.Cleanup(func() { testFacts, testSuggested = nil, nil })
	genres := []string{"Action", "Comédie", "Drame", "Science-Fiction", "Western"}
	for i := range n {
		year := 1960 + i%66
		p := fmt.Sprintf("Essai %05d (%d)/film.mp4", i, year)
		media[p] = &fstest.MapFile{Data: []byte("x"), ModTime: time.Date(2020, 1, 1, 0, i, 0, 0, time.UTC)}
		if !facts {
			continue
		}
		f := extension.Facts{Released: fmt.Sprintf("%d-06-15", year), Minutes: 80 + i%90, Rating: float64(40+i%55) / 10, Votes: 100, Genres: []string{genres[i%5], genres[(i/5)%5]}}
		for a := range 12 {
			id := (i*7 + a*13) % max(n, 20)
			f.Actors = append(f.Actors, extension.Named{ID: fmt.Sprint(1000 + id), Name: fmt.Sprintf("Acteur %d", id)})
		}
		f.Directors = []extension.Named{{ID: fmt.Sprint(9000 + i%max(n/6, 1)), Name: fmt.Sprintf("Réal %d", i%max(n/6, 1))}}
		if i%10 == 0 {
			f.Collection = fmt.Sprintf("Saga %d", i/30)
		}
		testFacts["films/"+idFor(p)] = f
	}
	return media
}

func rowsOf(t testing.TB, run extension.Running) []row {
	t.Helper()
	r := run.(*running)
	return r.homeRows(context.Background(), r.entries(context.Background()), time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
}

func ids(rows []row) string {
	var out []string
	for _, l := range rows {
		out = append(out, l.ID)
	}
	return strings.Join(out, " ")
}

// Three films give one row, whatever the source knows of them.
func TestDiscoverSmallLibrary(t *testing.T) {
	for _, facts := range []bool{false, true} {
		run, _ := start(t, extension.Env{Media: manyFilms(t, 3, facts), Services: player{}})
		if got := rowsOf(t, run); ids(got) != "ajouts" || len(got[0].Cards) != 3 {
			t.Fatal(facts, ids(got))
		}
	}
	run, _ := start(t, extension.Env{Media: fstest.MapFS{}, Services: player{}})
	if _, body := get(t, run, "/"); !strings.Contains(body, "Aucun film trouvé") || !strings.Contains(body, `action="reindex"`) || strings.Contains(body, "mosaune-rangee") {
		t.Fatal(body)
	}
}

func TestDiscoverRows(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 400, true), Services: player{}})
	for i := range 6 {
		testSuggested = append(testSuggested, extension.Result{Title: fmt.Sprint("Absent ", i), Kind: extension.KindFilm, Href: fmt.Sprint("/x/films/externe/", i)})
	}
	rows := rowsOf(t, run)
	if got := ids(rows); got != "ajouts sorties notes decennie realisateur courte classiques hasard suggestions" {
		t.Fatal(got)
	}
	// No row is mostly made of films shown above.
	seen := map[string]bool{}
	for i, l := range rows {
		if len(l.Cards) > maxRow {
			t.Fatal(l.ID, len(l.Cards))
		}
		fresh := 0
		for _, c := range l.Cards {
			if !seen[c.Href] {
				fresh++
			}
			seen[c.Href] = true
		}
		if i > 0 && fresh*2 < len(l.Cards) {
			t.Fatalf("row %s repeats the ones above: %d new of %d", l.ID, fresh, len(l.Cards))
		}
	}
	for _, e := range rows[1].films {
		if e.Year < 2024 {
			t.Fatal("not recent", e.Title, e.Year)
		}
	}
	for i, e := range rows[2].films {
		if e.Facts.Rating < goodRating || (i > 0 && e.Facts.Rating > rows[2].films[i-1].Facts.Rating) {
			t.Fatal("ratings", i, e.Facts.Rating)
		}
	}
	if !rows[len(rows)-1].Cards[0].Absent {
		t.Fatal("a suggestion is not in the library")
	}
	// The same page all day long.
	if again := rowsOf(t, run); content(again) != content(rows) {
		t.Fatal("rows change at each view")
	}
	_, body := get(t, run, "/")
	for _, want := range []string{`<li><a href="./" aria-current="page">Découvrir</a></li>`, `<li><a href="bibliotheque">Bibliothèque</a></li>`, `<li class="mosaune-suggestion" data-absent>`, `id="rangee-ajouts"`, `<h2 id="titre-notes">Les mieux notés</h2>`} {
		if !strings.Contains(body, want) {
			t.Fatal("missing", want)
		}
	}
	// Without a source, the rows made from the files alone.
	run, _ = start(t, extension.Env{Media: manyFilms(t, 400, false), Services: player{}})
	if got := ids(rowsOf(t, run)); got != "ajouts sorties decennie hasard" {
		t.Fatal(got)
	}
}

func titlesOf(body string) []string {
	var out []string
	for _, part := range strings.Split(body, `<span class="mosaune-carte-titre">`)[1:] {
		title, _, _ := strings.Cut(part, "</span>")
		out = append(out, title)
	}
	return out
}

func TestLibrarySortsAndFilters(t *testing.T) {
	media := fstest.MapFS{}
	id := func(name string, mod int) string {
		p := name + "/" + name + ".mp4"
		media[p] = &fstest.MapFile{Data: []byte("x"), ModTime: time.Date(2020, 1, mod, 0, 0, 0, 0, time.UTC)}
		return "films/" + idFor(p)
	}
	alex1, alex2 := extension.Named{ID: "501", Name: "Alex Martin"}, extension.Named{ID: "502", Name: "Alex Martin"}
	a, b, c := id("Le Zèbre (1999)", 3), id("Amorce (2001)", 1), id("Sans année", 2)
	id("Inconnu (1980)", 4)
	testFacts = map[string]extension.Facts{
		a: {Released: "1999-05-01", Minutes: 90, Rating: 6, Votes: 10, Genres: []string{"Drame"}, Actors: []extension.Named{alex1, alex1}},
		b: {Released: "2001-02-01", Minutes: 120, Rating: 9, Votes: 10, Genres: []string{"Drame", "Action"}, Actors: []extension.Named{alex2}, Collection: "Saga"},
		c: {Released: "2001-01-01", Minutes: 60, Rating: 10, Votes: 0, Genres: []string{"Action"}},
	}
	t.Cleanup(func() { testFacts = nil })
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	for query, want := range map[string]string{
		"":                               "Amorce|Inconnu|Sans année|Le Zèbre",
		"tri=titre&ordre=decroissant":    "Le Zèbre|Sans année|Inconnu|Amorce",
		"tri=ajout":                      "Inconnu|Le Zèbre|Sans année|Amorce", // same scan: the files decide
		"tri=sortie":                     "Amorce|Sans année|Le Zèbre|Inconnu",
		"tri=sortie&ordre=croissant":     "Inconnu|Le Zèbre|Sans année|Amorce",
		"tri=note":                       "Amorce|Le Zèbre|Inconnu|Sans année", // unknown last
		"tri=note&ordre=croissant":       "Le Zèbre|Amorce|Inconnu|Sans année",
		"tri=duree":                      "Sans année|Le Zèbre|Amorce|Inconnu",
		"genre=Drame":                    "Amorce|Le Zèbre",
		"genre=Drame&decennie=1990":      "Le Zèbre",
		"annee=2001":                     "Amorce|Sans année",
		"acteur=501":                     "Le Zèbre", // homonyms stay apart
		"acteur=502":                     "Amorce",
		"collection=Saga&genre=Action":   "Amorce",
		"genre=Drame&annee=1980":         "",
		"tri=nimporte&ordre=x&taille=<b": "Amorce|Inconnu|Sans année|Le Zèbre",
	} {
		code, body := get(t, run, "/bibliotheque?"+query)
		if got := strings.Join(titlesOf(body), "|"); code != 200 || got != want {
			t.Errorf("%s: %d %s\nwant %s", query, code, got, want)
		}
	}
	_, body := get(t, run, "/bibliotheque?genre=Drame&tri=note")
	for _, want := range []string{
		`2 film(s) <span class="mosaune-discret">sur 4</span>`,
		`<option value="Drame" data-nombre="2" selected>Drame (2)</option>`,
		`<option value="Action" data-nombre="2">Action (2)</option>`,    // what choosing it instead would give
		`<option value="1990" data-nombre="1">Années 1990 (1)</option>`, // with the genre
		`<option value="501" data-nombre="1">Alex Martin (1)</option>`,
		`<details class="mosaune-filtres-choix" open>`,
		`Genre : Drame</a>`,
		`href="bibliotheque?ordre=decroissant&amp;taille=normale&amp;tri=note" data-mosaune-forme="filtres" data-mosaune-regle="`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(body, `value="1980"`) {
		t.Error("a decade without result is offered")
	}
}

// The display chosen in the form is kept in this browser; a link followed
// from a row is not a choice.
func TestDisplayKept(t *testing.T) {
	run, _ := start(t, extension.Env{Media: sampleMedia()})
	ask := func(target string, cookies ...*http.Cookie) *http.Response {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		run.ServeHTTP(w, req)
		return w.Result()
	}
	if res := ask("/bibliotheque?tri=ajout"); len(res.Cookies()) != 0 {
		t.Fatal(res.Cookies())
	}
	res := ask("/bibliotheque?garder=1&tri-affiche=titre&ordre=croissant&tri=sortie&taille=grande&genre=&annee=2001")
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "bibliotheque?annee=2001&ordre=decroissant&taille=grande&tri=sortie" || len(res.Cookies()) != 1 {
		t.Fatal(res.StatusCode, res.Header)
	}
	kept := res.Cookies()[0]
	if !kept.HttpOnly || kept.SameSite != http.SameSiteStrictMode || kept.Path != "/x/films/" {
		t.Fatal(kept)
	}
	var b strings.Builder
	_ = ask("/bibliotheque", kept).Write(&b)
	if !strings.Contains(b.String(), `<option value="sortie" selected>`) || !strings.Contains(b.String(), `data-taille="grande"`) {
		t.Fatal(b.String())
	}
	b.Reset()
	_ = ask("/bibliotheque", &http.Cookie{Name: displayCookie, Value: "x.y.<b>"}).Write(&b)
	if !strings.Contains(b.String(), `<option value="titre" selected>`) || strings.Contains(b.String(), "<b>") {
		t.Fatal("bad cookie", b.String())
	}
}

func TestLibraryBySteps(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 300, false)})
	_, first := get(t, run, "/bibliotheque")
	if n := len(titlesOf(first)); n != pageSize || !strings.Contains(first, "300 film(s)") || !strings.Contains(first, "&amp;jusqua=240") {
		t.Fatal(n)
	}
	_, next := get(t, run, "/bibliotheque?jusqua=240&depuis=120")
	if got := titlesOf(next); len(got) != 120 || got[0] != "Essai 00120" || !strings.Contains(next, "&amp;jusqua=360") {
		t.Fatal(len(got), got[0])
	}
	_, all := get(t, run, "/bibliotheque?jusqua=99999&depuis=-4")
	if n := len(titlesOf(all)); n != 300 || strings.Contains(all, "data-mosaune-suite") {
		t.Fatal(n)
	}
}

// The date of addition is that of the first scan which saw the film, not
// that of the file; it survives a move, a disk away for a while and an
// index rewritten by an older version.
func TestAddedDates(t *testing.T) {
	media := sampleMedia()
	dir := t.TempDir()
	r := &running{env: extension.Env{Media: media, Data: dir}, limits: defaultLimits}
	day := func(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }
	scan := func(n int) {
		t.Helper()
		found, err := Scan(context.Background(), media, defaultLimits)
		if err != nil {
			t.Fatal(err)
		}
		r.noteAdded(found, day(n))
		if err := r.save(savedIndex{Format: 1, Films: found}); err != nil {
			t.Fatal(err)
		}
	}
	at := func(p string) time.Time { t.Helper(); return r.added[idFor(p)].Added }

	// Upgrade: the films of the former index have no known date.
	found, _ := Scan(context.Background(), media, defaultLimits)
	if err := r.save(savedIndex{Format: 1, Films: found}); err != nil {
		t.Fatal(err)
	}
	media["Neuf (2020)/f.mp4"] = &fstest.MapFile{Data: make([]byte, 99), ModTime: day(1).AddDate(-9, 0, 0)}
	scan(2)
	if !at("Zorro/film.webm").IsZero() || !at("Neuf (2020)/f.mp4").Equal(day(2)) {
		t.Fatal(r.added)
	}
	// Moved: the same film, not a new one.
	media["Rangé/Neuf (2020).mp4"] = media["Neuf (2020)/f.mp4"]
	delete(media, "Neuf (2020)/f.mp4")
	scan(5)
	if !at("Rangé/Neuf (2020).mp4").Equal(day(2)) {
		t.Fatal(at("Rangé/Neuf (2020).mp4"))
	}
	// The disk is away, then back; read again from the volume.
	full := fstest.MapFS{}
	for k, v := range media {
		full[k] = v
		delete(media, k)
	}
	scan(6)
	for k, v := range full {
		media[k] = v
	}
	added, ok, err := r.loadAdded()
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	r.added = added
	scan(7)
	if !at("Rangé/Neuf (2020).mp4").Equal(day(2)) || !at("Zorro/film.webm").IsZero() {
		t.Fatal(r.added)
	}

	// An unreadable file is kept as it is, and the films stay shown.
	if err := os.WriteFile(filepath.Join(dir, addedFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	run, _ := start(t, extension.Env{Media: media, Data: dir})
	if _, body := get(t, run, "/bibliotheque"); !strings.Contains(body, "7 film(s)") {
		t.Fatal(body)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, addedFile)); string(raw) != "{" {
		t.Fatal("written over")
	}
}

// The titles and sort titles the user chose order the library, and a year
// chosen is never contradicted by the source.
func TestLibraryKeepsChoices(t *testing.T) {
	e := entry{shown: shown{Film: Film{Year: 1999}, Custom: true}, Facts: extension.Facts{Released: "2005-01-01"}}
	if e.released() != "1999" {
		t.Fatal(e.released())
	}
	e.Year = 0
	if e.released() != "" {
		t.Fatal("a year left unknown was filled", e.released())
	}
}

func BenchmarkLargeLibrary(b *testing.B) {
	run, err := New().Start(extension.Env{Media: manyFilms(b, 5000, true), Data: b.TempDir(), Services: player{}})
	if err != nil {
		b.Fatal(err)
	}
	for name, target := range map[string]string{"decouvrir": "/", "bibliotheque": "/bibliotheque?tri=note", "filtree": "/bibliotheque?genre=Drame&acteur=1007"} {
		b.Run(name, func(b *testing.B) {
			for range b.N {
				w := httptest.NewRecorder()
				run.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
			}
		})
	}
}

// A date is taken from a film gone only by the one film that can be it,
// whatever the order of the scan.
func TestAddedMoveUnsure(t *testing.T) {
	before := time.Unix(7000, 0).UTC()
	now := before.Add(time.Hour)
	film := func(id string) Film { return Film{ID: id, Size: 10, Modified: before} }
	for _, c := range []struct {
		gone, found []string
		moved       bool
	}{
		{[]string{"old"}, []string{"a"}, true},
		{[]string{"old"}, []string{"a", "b"}, false},
		{[]string{"old"}, []string{"b", "a"}, false},
		{[]string{"old", "older"}, []string{"a"}, false},
	} {
		r := &running{env: extension.Env{Data: t.TempDir(), Log: log.Default()}, limits: defaultLimits, added: map[string]addedFilm{}}
		for _, id := range c.gone {
			r.added[id] = addedFilm{Added: before, Size: 10, Modified: before}
		}
		var found []Film
		want := now
		if c.moved {
			want = before
		}
		for _, id := range c.found {
			found = append(found, film(id))
		}
		moved := movedFilms(r.baseline(), found)
		r.noteAdded(found, now)
		if (len(moved) == 1 && moved["old"] == "a") != c.moved {
			t.Errorf("%v -> %v: moved %v", c.gone, c.found, moved)
		}
		got, _, err := r.loadAdded()
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range c.found {
			if !got[id].Added.Equal(want) {
				t.Errorf("%v -> %v: %s %v", c.gone, c.found, id, got[id].Added)
			}
		}
		if _, kept := got["old"]; kept == c.moved {
			t.Errorf("%v -> %v: old kept %v", c.gone, c.found, kept)
		}
	}
}

// noteAdded dates the films of a scan that no collection has to follow.
func (r *running) noteAdded(found []Film, now time.Time) {
	r.dateFilms(found, now)
	r.saveAdded()
}

// A failed write is tried again at the next scan, with the first dates, even
// if no film changed; once written, nothing is written again.
func TestAddedWriteRetried(t *testing.T) {
	r := &running{env: extension.Env{Data: t.TempDir(), Log: log.New(io.Discard, "", 0)}, limits: defaultLimits}
	now := time.Unix(7000, 0).UTC()
	found := []Film{{ID: "a", Size: 10, Modified: now}}
	name := filepath.Join(r.env.Data, addedFile)
	if err := os.Mkdir(name, 0o700); err != nil {
		t.Fatal(err)
	}
	r.noteAdded(found, now)
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	r.noteAdded(found, now.Add(time.Hour))
	if got, ok, err := r.loadAdded(); !ok || err != nil || !got["a"].Added.Equal(now) {
		t.Fatal(got, ok, err)
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	r.noteAdded(found, now.Add(2*time.Hour))
	if _, ok, _ := r.loadAdded(); ok {
		t.Fatal("written without a change")
	}
}

// Dates of addition unknown: last in both orders, by file between them. The
// row of the most recent files follows the files only.
func TestAddedUnknownOrder(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC) }
	make := func(id string, added, file int) (e entry) {
		e.ID, e.Modified = id, day(file)
		if added > 0 {
			e.Added = day(added)
		}
		return e
	}
	all := []entry{make("u1", 0, 9), make("k1", 10, 1), make("u2", 0, 8), make("k2", 11, 2)}
	order := func(list []entry) string {
		var out []string
		for _, e := range list {
			out = append(out, e.ID)
		}
		return strings.Join(out, " ")
	}
	for _, c := range [][3]string{
		{sortAdded, ascending, "k1 k2 u2 u1"}, {sortAdded, descending, "k2 k1 u1 u2"},
		{sortFile, ascending, "k1 k2 u2 u1"}, {sortFile, descending, "u1 u2 k2 k1"},
	} {
		list := append([]entry(nil), all...)
		sortEntries(list, c[0], c[1])
		if got := order(list); got != c[2] {
			t.Errorf("%s %s: %s", c[0], c[1], got)
		}
	}
	h := home{all: all, size: 8}
	if l := h.added()[0]; l.Title != "Fichiers les plus récents" || order(l.films) != "u1 u2 k2 k1" {
		t.Fatal(l.Title, order(l.films))
	}
}

// Two steps follow each other when the first one says the same ranking as
// the second one's start; a film moved among those shown breaks it, one moved
// further does not.
func TestLibraryRanking(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 300, false), Data: t.TempDir()})
	attr := func(target, name string) string {
		_, body := get(t, run, target)
		_, rest, ok := strings.Cut(body, name+"=\"")
		if !ok {
			t.Fatal("no " + name)
		}
		v, _, _ := strings.Cut(rest, "\"")
		return v
	}
	const next = "/bibliotheque?jusqua=240&depuis=120"
	first := attr("/bibliotheque", "data-mosaune-classement")
	if attr(next, "data-mosaune-avant") != first {
		t.Fatal("steps do not follow")
	}
	rename := func(i int, title string) {
		id := idFor(fmt.Sprintf("Essai %05d (%d)/film.mp4", i, 1960+i%66))
		if w := post(t, run, "/fiche/"+id+"/modifier", url.Values{"revision": {"0"}, "titre": {title}, "tri": {title}, "annee": {"2001"}}); w.Code != http.StatusSeeOther {
			t.Fatal(w.Code)
		}
	}
	rename(180, "Zzz")
	if attr(next, "data-mosaune-avant") != first {
		t.Fatal("a change further down is not one for the films shown")
	}
	rename(181, "Aaa")
	if attr(next, "data-mosaune-avant") == first {
		t.Fatal("change not seen")
	}
	if attr("/bibliotheque?jusqua=240", "data-mosaune-classement") != attr(next, "data-mosaune-classement") {
		t.Fatal("ranking depends on the start")
	}
}

// The list: one line for each film with what is known of it, kept as the
// other ways to show the films; a cookie of 0.15.0 still counts.
func TestLibraryAsList(t *testing.T) {
	media := fstest.MapFS{}
	id := func(name string) string {
		p := name + "/" + name + ".mp4"
		media[p] = &fstest.MapFile{Data: []byte("x")}
		return "films/" + idFor(p)
	}
	testFacts = map[string]extension.Facts{
		id("Amorce (2001)"): {Released: "2001-02-01", Minutes: 125, Rating: 7.25, Votes: 10, Genres: []string{"Drame", "Action", "Comédie", "Western"}},
		id("Bref (2002)"):   {Minutes: 45, Rating: 9, Votes: 0},
	}
	id("Inconnu (1980)")
	t.Cleanup(func() { testFacts = nil })
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	_, body := get(t, run, "/bibliotheque?taille=liste")
	for _, want := range []string{
		`data-taille="liste"`,
		`<span class="mosaune-carte-duree">2 h 05</span><span class="mosaune-carte-genres">Drame, Action, Comédie</span>`,
		`<span class="mosaune-carte-duree">45 min</span></a>`, // no vote: no rating
		`<span class="mosaune-carte-annee">1980</span></a>`,
		`<a id="mode-liste" href="bibliotheque?ordre=croissant&amp;taille=liste&amp;tri=titre&amp;garder=1" data-mosaune-forme="filtres" data-mosaune-regle="taille=liste" data-mosaune-disposition="films" data-taille="liste" data-icone="liste" data-mosaune-infobulle="Liste" aria-current="true">`,
		`<input type="hidden" name="taille" value="liste">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Count(body, "mosaune-carte-note") != 1 || strings.Count(body, `aria-current="true"`) != 1 {
		t.Error(body)
	}
	// The same elements in a grid: only the layout changes, in the theme.
	if _, grid := get(t, run, "/bibliotheque?taille=grande"); !strings.Contains(grid, "mosaune-carte-duree") {
		t.Error("no details in a grid")
	}
	for value, want := range map[string]string{"note.croissant.grande": "grande", "titre.croissant.liste": "liste", "titre.croissant.x": "normale"} {
		req := httptest.NewRequest(http.MethodGet, "/bibliotheque", nil)
		req.AddCookie(&http.Cookie{Name: displayCookie, Value: value})
		w := httptest.NewRecorder()
		run.ServeHTTP(w, req)
		if !strings.Contains(w.Body.String(), `data-taille="`+want+`"`) {
			t.Error(value)
		}
	}
}
