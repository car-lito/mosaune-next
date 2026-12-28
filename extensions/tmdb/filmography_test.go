package tmdb

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mosaune/internal/extension"
)

// lines are the lines of the filmography of a page: "date|title|address".
var lineForm = regexp.MustCompile(`<li data-date="([^"]*)"[^>]*><a class="mosaune-chronologie-ligne" href="([^"]*)".*?<span class="mosaune-chronologie-titre">([^<]*)`)

func lines(body string) []string {
	var out []string
	for _, m := range lineForm.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1]+"|"+m[3]+"|"+m[2])
	}
	return out
}

func TestGatherFilms(t *testing.T) {
	films := gatherFilms([]PersonFilm{
		{ID: 1, Title: " Un ", OriginalTitle: "One", ReleaseDate: "2001-02-31", Character: "Le juge"},
		{ID: 1, Title: "Un", ReleaseDate: "2001-02-03", Character: " Son frère ", PosterPath: "/un.jpg", Popularity: 3},
		{ID: 1, Title: "Un", Character: "Le juge"},
		{ID: 2, Title: "Deux", ReleaseDate: "0001-01-01"},
		{ID: 0, Title: "Sans identifiant"}, {ID: 3, Title: " "}, {ID: maxTMDBID + 1, Title: "Trop grand"},
	}, []PersonFilm{
		{ID: 1, Title: "Un", Job: "Screenplay"}, {ID: 1, Title: "Un", Job: "Writer"}, {ID: 1, Title: "Un", Job: "Director"},
		{ID: 4, Title: "Quatre", Job: "Producer", ReleaseDate: "2004", PosterPath: "/../cle.json"}, {ID: 5, Title: "Cinq", Job: "Editor"},
	})
	got := fmt.Sprintf("%+v", films)
	want := fmt.Sprintf("%+v", []PersonCredit{
		{ID: 1, Title: "Un", Original: "One", Released: "2001-02-03", Poster: "/un.jpg", Cast: true, Characters: []string{"Le juge", "Son frère"}, Jobs: []string{"Scénario", "Réalisation"}, popularity: 3},
		{ID: 2, Title: "Deux", Cast: true},
		{ID: 4, Title: "Quatre", Jobs: []string{"Production"}},
	})
	if got != want {
		t.Fatalf("\n%s\n%s", got, want)
	}
}

// career is what TMDB says of a person with n films, the last the best
// known, each also produced (so that it has twice n credits). Film 1 is one
// of the library where the person is beyond the first names of the cast.
func career(id, n int) string {
	var cast, crew []string
	for i := range n {
		film, title, date := 10000+i, fmt.Sprintf("Film %d", i), fmt.Sprintf("%d-%02d-10", 1900+i%120, 1+i%12)
		if i == 0 {
			film, title, date = 101, "Premier", "2001-01-01"
		}
		cast = append(cast, fmt.Sprintf(`{"id":%d,"title":%q,"release_date":%q,"character":"Rôle %d","popularity":%d}`, film, title, date, i, i))
		crew = append(crew, fmt.Sprintf(`{"id":%d,"title":%q,"release_date":%q,"job":"Producer","popularity":%d}`, film, title, date, i))
	}
	return fmt.Sprintf(`{"id":%d,"name":"Sacha Longue","movie_credits":{"cast":[%s],"crew":[%s]}}`, id, strings.Join(cast, ","), strings.Join(crew, ","))
}

func TestLongFilmography(t *testing.T) {
	run, p, _ := startPeople(t)
	p.persons = map[string]string{"/3/person/800": career(800, 600), "/3/person/801": career(801, 900)}

	for id, n := range map[int]int{800: 600, 801: 900} {
		before := p.calls.Load()
		_, body := personPage(t, run, fmt.Sprint("reference=", id))
		if p.calls.Load() != before+1 {
			t.Fatal("calls for one person", p.calls.Load()-before)
		}
		got := lines(body)
		if len(got) != maxPersonFilms || strings.Count(body, ` hidden><a class="mosaune-chronologie-ligne"`) != maxPersonFilms-firstFilms {
			t.Fatal(id, len(got))
		}
		seen := map[string]bool{}
		for i, l := range got {
			if seen[l] || (i > 0 && l[:10] > got[i-1][:10]) {
				t.Fatal("repeated or out of order", l)
			}
			seen[l] = true
		}
		// The film of the library stays although it is the least known, at
		// its own address, and the page counts it.
		if !seen["2001-01-01|Premier|/x/films/fiche/a"] {
			t.Fatal("film of the library left out", id)
		}
		has(t, body, "1 film dans la bibliothèque", `<ul id="personne-films" class="mosaune-rangee mosaune-rangee-affiches">`, `<option value="Production" data-nombre="600">`, "data-tmdb-presents")
		if limited := strings.Contains(body, "Les 600 films les plus connus sur 900"); limited != (n > maxPersonFilms) {
			t.Fatal(id, "limit said", limited)
		}
		info, err := os.Stat(filepath.Join(run.env.Data, peopleDir, personName(id)))
		if err != nil || info.Size() > 150<<10 {
			t.Fatal(info.Size(), err)
		}
		// Shown again, another time: nothing asked.
		before = p.calls.Load()
		personPage(t, run, fmt.Sprint("reference=", id))
		if p.calls.Load() != before {
			t.Fatal("asked again")
		}
	}
}

// A person beyond the first names of the cast of an owned film, met first in
// another one: the part of TMDB completes the films of the library above.
func TestFilmographyBeyondCast(t *testing.T) {
	run, p, _ := startPeople(t)
	p.persons = map[string]string{"/3/person/700": `{"id":700,"name":"Dana Roche","movie_credits":{
"cast":[{"id":101,"title":"Premier","release_date":"2001-01-01","character":""},{"id":103,"title":"Troisième","release_date":"2003-01-01","character":"Une passante"},
{"id":900,"title":"Demain","release_date":"2199-04-01","character":"Vey"},{"id":901,"title":"Un jour","release_date":""}],
"crew":[{"id":103,"title":"Troisième","release_date":"2003-01-01","job":"Director"}]}}`}
	_, first := personPage(t, run, "reference=700")
	has(t, first, "1 film dans la bibliothèque", "data-tmdb-personne-suite", `data-tmdb-personne-cible="bibliotheque"`)
	_, online := personPage(t, run, "reference=700&en-ligne=1")
	has(t, online, `<div data-tmdb-personne-place="compte">2 films dans la bibliothèque</div>`, `<div data-tmdb-personne-place="fonctions">Interprétation · Réalisation</div>`, "Une passante", "À venir · 1er avril 2199", "Date inconnue")
	if got := strings.Join(lines(online), "\n"); got != `2199-04-01|Demain|/x/films/externe/900
2003-01-01|Troisième|/x/films/fiche/c
2001-01-01|Premier|/x/films/fiche/a
|Un jour|/x/films/externe/901` {
		t.Fatal(got)
	}
	_, saved := personPage(t, run, "reference=700")
	has(t, saved, "2 films dans la bibliothèque", "Interprétation · Réalisation")

	// The homonyms keep their own films.
	_, other := personPage(t, run, "reference=502&en-ligne=1")
	if strings.Contains(other, "/x/films/fiche/a") {
		t.Fatal(other)
	}
}

// The title and the year the user chose go before TMDB's.
func TestFilmographyCustomYear(t *testing.T) {
	run, _, _ := startPeople(t)
	lib := run.env.Services.(*services)
	change := func(ref string, f func(*extension.Entry)) {
		lib.mu.Lock()
		defer lib.mu.Unlock()
		for i := range lib.entries {
			if lib.entries[i].Ref == ref {
				f(&lib.entries[i])
				st := run.films[ref]
				st.Title, st.Year = lib.entries[i].Title, lib.entries[i].Year
				run.films[ref] = st
			}
		}
	}
	show := func() string {
		_, body := personPage(t, run, "reference=502&en-ligne=1")
		return strings.Join(lines(body), "\n")
	}
	const outside = "2010-01-01|Hors bibliothèque|/x/films/externe/999\n"
	// Film c is not among the credits TMDB gives: its saved details say when.
	if got := show(); got != outside+"2003-01-01|Troisième|/x/films/fiche/c\n2002-01-01|Second|/x/films/fiche/b" {
		t.Fatal(got)
	}
	change("films/b", func(e *extension.Entry) { e.Title, e.Year, e.YearChosen = "Mon second", 2015, true })
	if got := show(); got != "2015|Mon second|/x/films/fiche/b\n"+outside+"2003-01-01|Troisième|/x/films/fiche/c" {
		t.Fatal(got)
	}
	// Left empty by the user: unknown. Empty because the folder has none:
	// TMDB's date.
	change("films/b", func(e *extension.Entry) { e.Year = 0 })
	change("films/c", func(e *extension.Entry) { e.Year = 0 })
	if got := show(); got != outside+"2003-01-01|Troisième|/x/films/fiche/c\n|Mon second|/x/films/fiche/b" {
		t.Fatal(got)
	}
}

// The pages saved before format 3 are shown while TMDB cannot answer, with
// the films of the library their lists had lost, then replaced.
func TestFilmographyFormerCaches(t *testing.T) {
	run, p, _ := startPeople(t)
	var cast []string
	for i := range 40 {
		cast = append(cast, fmt.Sprintf(`{"id":%d,"title":"Ancien %d","original_title":"Ancien %d","release_date":"1980-01-01","poster_path":"","character":"Rôle","popularity":1}`, 5000+i, i, i))
	}
	for _, format := range []int{1, 2} {
		raw := fmt.Sprintf(`{"format":%d,"fetched":%s,"person":{"id":502,"name":"Alex Martin","biography":"Ancienne.","movie_credits":{"cast":[%s],"crew":[{"id":5000,"title":"Ancien 0","job":"Director","release_date":"1980-01-01"}]},"images":{"profiles":null}}}`, format, `"`+nowJSON()+`"`, strings.Join(cast, ","))
		if err := os.MkdirAll(filepath.Join(run.env.Data, peopleDir), 0o700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(run.env.Data, peopleDir, personName(502))
		if err := os.WriteFile(file, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		p.down.Store(true)
		_, body := personPage(t, run, "reference=502&en-ligne=1")
		if got := lines(body); len(got) != 42 {
			t.Fatal(format, len(got))
		}
		has(t, body, "Ancienne.", "/x/films/fiche/b", "/x/films/fiche/c", "mise à jour impossible", "Filmographie incomplète", `data-fonctions="Interprétation|Réalisation"`)
		p.down.Store(false)
		_, body = personPage(t, run, "reference=502&en-ligne=1")
		if strings.Contains(body, "Ancien") {
			t.Fatal("former page kept", body)
		}
		var c struct {
			Format int
			Person map[string]json.RawMessage
		}
		raw2, _ := os.ReadFile(file)
		if json.Unmarshal(raw2, &c) != nil || c.Format != personFormat || c.Person["movie_credits"] != nil || c.Person["mosaune_films"] == nil {
			t.Fatal(string(raw2))
		}
	}
}

// The page of a person publishes the actors again only when they may have
// changed, and a new match reaches the index at once.
func TestIndexFollowsPeople(t *testing.T) {
	run, _, cat := startPeople(t)
	personPage(t, run, "reference=502")
	run.pub.mu.Lock()
	run.pub.last = "marque" // any publication replaces it
	run.pub.mu.Unlock()
	marked := func() bool {
		run.pub.mu.Lock()
		defer run.pub.mu.Unlock()
		return run.pub.last == "marque"
	}
	if personPage(t, run, "reference=501"); !marked() {
		t.Fatal("published for nothing")
	}
	// A film leaves the library.
	lib := run.env.Services.(*services)
	lib.mu.Lock()
	lib.entries = lib.entries[1:]
	lib.mu.Unlock()
	if personPage(t, run, "reference=502"); marked() {
		t.Fatal("the library changed, not the index")
	}
	for _, it := range cat.get() {
		if it.ID == "p501" {
			t.Fatal("actor of a film gone", cat.get())
		}
	}
	// Another match, chosen by hand: film b is now film 101.
	e, _ := lib.Entry("films/b")
	st, _ := run.state("films/b")
	code, _, head := do(t, run, "POST", "/films/correspondance", map[string][]string{"element": {"films/b"}, "version": {e.Version}, "revision": {fmt.Sprint(st.Revision)}, "id": {"101"}})
	if code != http.StatusSeeOther || strings.Contains(head.Get("Location"), "probleme") {
		t.Fatal(code, head)
	}
	found := map[string]bool{}
	for _, it := range cat.get() {
		found[it.ID] = true
	}
	if !found["p501"] || !found["p502"] {
		t.Fatal(cat.get())
	}
	_, body := personPage(t, run, "reference=501")
	has(t, body, "/x/films/fiche/b")
	// One person or everyone: the same films.
	byID, _ := run.library()
	for id, p := range run.people() {
		one := run.gather(byID, id)
		if len(one) != 1 || fmt.Sprint(one[id].Films) != fmt.Sprint(p.Films) || one[id].Name != p.Name {
			t.Fatal(id, one[id], p)
		}
	}
}
