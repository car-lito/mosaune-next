package tmdb

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var cardForm = regexp.MustCompile(`<li class="mosaune-suggestion"><a class="mosaune-carte" href="([^"]*)">.*?mosaune-carte-titre">([^<]*)(<span class="mosaune-present")?`)

// cards are the cards of « Films connus »: "title|address", "✓" for those
// marked as in the library.
func cards(body string) []string {
	above, _, _ := strings.Cut(body, "data-tmdb-filmographie")
	var out []string
	for _, m := range cardForm.FindAllStringSubmatch(above, -1) {
		mark := ""
		if m[3] != "" {
			mark = "✓"
		}
		out = append(out, strings.TrimSpace(m[2])+mark+"|"+m[1])
	}
	return out
}

func TestAsThemselves(t *testing.T) {
	for c, want := range map[string]bool{
		"Self": true, "Self - Host": true, "Self (archive footage)": true, "Himself": true, "Lui-même": true, "Lui-même – invité": true, "elle-même": true,
		"": false, "Selfridge": false, "Himself / Jack": false, "Le juge": false,
	} {
		if asThemselves(c) != want {
			t.Error(c)
		}
	}
}

// Released, in the main job, then by votes; a film only as themselves last.
func TestRankKnown(t *testing.T) {
	act := func(id int, date, character string, votes int, popularity float64) PersonFilm {
		return PersonFilm{ID: id, Title: fmt.Sprint(id), ReleaseDate: date, Character: character, Votes: votes, Popularity: popularity}
	}
	rank := func(department string, cast, crew []PersonFilm) string {
		p := Person{Department: department, Films: gatherFilms(cast, crew)}
		p.rankKnown("2026-01-01", func(f PersonCredit) string { return f.Released })
		return fmt.Sprint(p.Known)
	}
	cast := []PersonFilm{
		act(1, "2001-01-01", "Hugo", 50, 90), act(2, "2002-01-01", "Paul", 900, 1), act(3, "2003-01-01", "Self", 9000, 99),
		act(4, "2030-01-01", "Vey", 8000, 99), act(5, "", "Vey", 1, 1), act(6, "2006-01-01", "Self - Host", 10, 1), act(7, "2007-01-01", "", 40, 1),
	}
	crew := []PersonFilm{
		{ID: 6, Title: "6", ReleaseDate: "2006-01-01", Job: "Director", Votes: 10}, {ID: 8, Title: "8", ReleaseDate: "2008-01-01", Job: "Director", Votes: 5000},
		{ID: 1, Title: "1", ReleaseDate: "2001-01-01", Job: "Producer", Votes: 50},
	}
	for department, want := range map[string]string{
		"Acting":    "[2 1 7 8 6 4 5 3]",
		"Directing": "[8 6 2 1 7 4 5 3]",
		"Sound":     "[8 2 1 7 6 4 5 3]",
		"":          "[8 2 1 7 6 4 5 3]",
	} {
		if got := rank(department, cast, crew); got != want {
			t.Error(department, got, want)
		}
	}
	// Without votes, the popularity decides.
	if got := rank("Acting", []PersonFilm{act(1, "2001-01-01", "A", 0, 2), act(2, "2001-01-01", "A", 0, 7)}, nil); got != "[2 1]" {
		t.Error(got)
	}
	if got := rank("Acting", nil, nil); got != "[]" {
		t.Error(got)
	}
}

// The films of the library first, however many, then the best known up to
// 20 cards, none twice.
func TestKnownCards(t *testing.T) {
	for _, c := range []struct{ owned, outside, total int }{{0, 40, 20}, {5, 40, 20}, {5, 3, 8}, {19, 40, 20}, {20, 40, 20}, {27, 40, 27}} {
		run, p, _ := startPeople(t)
		lib := run.env.Services.(*services)
		var credits []string
		add := func(id int, title string, votes int) {
			credits = append(credits, fmt.Sprintf(`{"id":%d,"title":%q,"release_date":"1990-01-01","character":"Rôle","vote_count":%d}`, id, title, votes))
		}
		// Those of the library are the best known and the least known in turn.
		for i := range c.owned {
			ref := fmt.Sprintf("k%02d", i)
			lib.add(ref, "Possede "+ref, 1990)
			run.fmu.Lock()
			run.films["films/"+ref] = filmState{ID: 7000 + i, Title: "Possede " + ref, Year: 1990, Checked: time.Now()}
			run.fmu.Unlock()
			add(7000+i, "Sur TMDB", i%2*10000)
		}
		for i := range c.outside {
			add(8000+i, fmt.Sprintf("Dehors %02d", i), 5000-i)
		}
		p.persons = map[string]string{"/3/person/880": `{"id":880,"name":"Test","known_for_department":"Acting","movie_credits":{"cast":[` + strings.Join(credits, ",") + `],"crew":[]}}`}
		for range 2 { // from TMDB, then from the saved page
			_, body := personPage(t, run, "reference=880")
			got := cards(body)
			if len(got) != c.total {
				t.Fatal(c, len(got), got)
			}
			for i, k := range got {
				want := fmt.Sprintf("Possede k%02d✓|/x/films/fiche/k%02d", i, i)
				if i >= c.owned {
					want = fmt.Sprintf("Dehors %02d|/x/films/externe/%d", i-c.owned, 8000+i-c.owned)
				}
				if k != want {
					t.Fatal(c, i, k, want)
				}
			}
			if n := strings.Count(body, "films dans la bibliothèque"); c.owned > 1 && (n != 1 || !strings.Contains(body, fmt.Sprintf("%d films dans la bibliothèque", c.owned))) {
				t.Fatal(c, n)
			}
			if strings.Contains(body, "Dans la bibliothèque</") {
				t.Fatal("mention repeated")
			}
		}
	}
}

// A film of the library known only by its title and year is marked the same
// in the cards and in the list; with a homonym among the credits, neither
// takes its place.
func TestKnownHomonyms(t *testing.T) {
	const twin = `{"id":8001,"title":"Jumeaux","release_date":"2011-02-01","vote_count":90,"character":"A"}`
	for _, c := range []struct{ credits, card string }{
		{twin, "Jumeaux✓|/x/films/fiche/d"},
		{twin + `,{"id":8002,"title":"Jumeaux","release_date":"2011-09-01","vote_count":80,"character":"B"}`, "Jumeaux|/x/films/externe/8001 Jumeaux|/x/films/externe/8002"},
	} {
		run, p, _ := startPeople(t)
		run.env.Services.(*services).add("d", "Jumeaux", 2011)
		p.persons = map[string]string{"/3/person/888": `{"id":888,"name":"Test","movie_credits":{"cast":[` + c.credits + `],"crew":[]}}`}
		_, body := personPage(t, run, "reference=888&en-ligne=1")
		if got := strings.Join(cards(body), " "); got != c.card {
			t.Fatal(got)
		}
		if marks := strings.Count(body, "mosaune-present"); marks != 2 && strings.Contains(c.card, "✓") || marks != 0 && !strings.Contains(c.card, "✓") {
			t.Fatal(marks)
		}
	}
}

// A page saved before the best known films is asked again once, when it is
// opened; it stays as it is while TMDB cannot answer.
func TestKnownRenewed(t *testing.T) {
	run, p, _ := startPeople(t)
	file := filepath.Join(run.env.Data, peopleDir, personName(502))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	former := `{"format":3,"fetched":"` + nowJSON() + `","person":{"id":502,"name":"Alex Martin","biography":"Ancienne.","images":{"profiles":[]},"mosaune_films":[{"id":999,"title":"Hors bibliothèque","date":"2010-01-01","cast":true}],"mosaune_films_total":1}}`
	if err := os.WriteFile(file, []byte(former), 0o600); err != nil {
		t.Fatal(err)
	}
	p.down.Store(true)
	_, body := personPage(t, run, "reference=502&en-ligne=1")
	has(t, body, "Ancienne.", "mise à jour impossible", "Hors bibliothèque", "/x/films/fiche/b")
	if got := cards(body); len(got) != 2 || !strings.Contains(got[0]+got[1], "✓") {
		t.Fatal(got)
	}
	if raw, _ := os.ReadFile(file); string(raw) != former {
		t.Fatal("saved page changed")
	}
	p.down.Store(false)
	before := p.calls.Load()
	for range 3 {
		_, body = personPage(t, run, "reference=502&en-ligne=1")
	}
	if n := p.calls.Load() - before; n != 1 {
		t.Fatal("calls", n)
	}
	if got := strings.Join(cards(body), " "); !strings.Contains(got, " Hors bibliothèque|/x/films/externe/999") {
		t.Fatal(got)
	}
	var c struct {
		Person struct {
			Known []int `json:"mosaune_known"`
		}
	}
	if raw, _ := os.ReadFile(file); json.Unmarshal(raw, &c) != nil || len(c.Person.Known) != 2 {
		t.Fatal(c)
	}
}

// An answer without both lists of credits says nothing of the films: the
// saved page stays, byte for byte. Two empty lists are an answer.
func TestPersonIncompleteCredits(t *testing.T) {
	for _, c := range []struct {
		credits string
		valid   bool
	}{
		{"", false}, {`,"movie_credits":null`, false}, {`,"movie_credits":{}`, false}, {`,"movie_credits":{"success":false,"status_code":34}`, false},
		{`,"movie_credits":{"cast":[]}`, false}, {`,"movie_credits":{"cast":null,"crew":[]}`, false}, {`,"movie_credits":{"cast":[],"crew":null}`, false},
		{`,"movie_credits":{"cast":[],"crew":[]}`, true},
	} {
		run, p, _ := startPeople(t)
		file := filepath.Join(run.env.Data, peopleDir, personName(888))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		// Of the current form, and too old.
		former := `{"format":3,"fetched":"2020-01-01T00:00:00Z","person":{"id":888,"name":"Test","biography":"Ancienne.","images":{"profiles":[]},"mosaune_films":[{"id":999,"title":"Dehors","date":"2010-01-01","cast":true}],"mosaune_films_total":1,"mosaune_known":[999]}}`
		if err := os.WriteFile(file, []byte(former), 0o600); err != nil {
			t.Fatal(err)
		}
		p.persons = map[string]string{
			"/3/person/888": `{"id":888,"name":"Test","biography":"Nouvelle."` + c.credits + `}`,
			"/3/person/889": `{"id":889,"name":"Test"` + c.credits + `}`,
		}
		_, body := personPage(t, run, "reference=888&en-ligne=1")
		raw, _ := os.ReadFile(file)
		if kept := string(raw) == former && strings.Contains(body, "Dehors") && strings.Contains(body, "mise à jour impossible"); kept == c.valid {
			t.Error(c.credits, "former page kept:", kept)
		}
		// Never seen before: nothing is saved, and the page says why.
		_, body = personPage(t, run, "reference=889&en-ligne=1")
		if _, err := os.Stat(filepath.Join(run.env.Data, peopleDir, personName(889))); (err == nil) != c.valid || strings.Contains(body, "Réponse TMDB incomplète") == c.valid {
			t.Error(c.credits, err, body)
		}
	}
}

// Without a confirmed match, a film of the library is recognised by its
// title and a year known on both sides; an unknown year still makes a
// homonym doubtful.
func TestPersonYearsKnown(t *testing.T) {
	const undated = `,{"id":8002,"title":"Jumeaux","character":"B"}`
	for _, c := range []struct {
		name        string
		year, other int // of the files; other: -1 without a second one
		date, more  string
		confirmed   bool
		want        bool
	}{
		{"same", 2011, -1, "2011-02-01", "", false, true},
		{"other year", 2012, -1, "2011-02-01", "", false, false},
		{"file unknown", 0, -1, "2011-02-01", "", false, false},
		{"TMDB unknown", 2011, -1, "", "", false, false},
		{"both unknown", 0, -1, "", "", false, false},
		{"undated homonym on TMDB", 2011, -1, "2011-02-01", undated, false, false},
		{"undated homonym file", 2011, 0, "2011-02-01", "", false, false},
		{"confirmed, unknown", 0, -1, "", "", true, true},
		{"confirmed, other year", 1950, -1, "2011-02-01", undated, true, true},
	} {
		run, p, _ := startPeople(t)
		lib := run.env.Services.(*services)
		lib.add("d", "Jumeaux", c.year)
		if c.other >= 0 {
			lib.add("e", "Jumeaux", c.other)
		}
		if c.confirmed {
			run.fmu.Lock()
			run.films["films/d"] = filmState{ID: 8001, Title: "Jumeaux", Year: c.year, Checked: time.Now(), Manual: true}
			run.fmu.Unlock()
		}
		p.persons = map[string]string{"/3/person/888": `{"id":888,"name":"Test","movie_credits":{"cast":[{"id":8001,"title":"Jumeaux","character":"A","release_date":"` + c.date + `"}` + c.more + `],"crew":[]}}`}
		for range 2 {
			_, body := personPage(t, run, "reference=888&en-ligne=1")
			card, line := strings.Contains(strings.Join(cards(body), " "), "✓|/x/films/fiche/d"), strings.Contains(strings.Join(lines(body), " "), "/fiche/d")
			if card != c.want || line != c.want || strings.Contains(body, "1 film dans la bibliothèque") != c.want {
				t.Error(c.name, card, line)
			}
		}
	}
}

// The date of the saved details ranks a film the credits leave undated, and
// the best roles are chosen before the longest lists are cut.
func TestRankBeforeCut(t *testing.T) {
	run, p, _ := startPeople(t)
	lib := run.env.Services.(*services)
	lib.mu.Lock()
	lib.entries = lib.entries[1:] // film 101 is no longer in the library
	lib.mu.Unlock()
	var cast []string
	for i := range 700 {
		cast = append(cast, fmt.Sprintf(`{"id":%d,"title":"Archive %d","character":"Self","vote_count":100,"release_date":"2000-01-01"}`, 2000+i, i))
	}
	cast = append(cast, `{"id":101,"title":"Premier","character":"Le juge","vote_count":9}`, `{"id":801,"title":"Futur","character":"Anne","release_date":"2099-01-01","vote_count":50}`,
		`{"id":102,"title":"Second","character":"Lui-même","release_date":"2002-01-01"}`)
	p.persons = map[string]string{"/3/person/888": `{"id":888,"name":"Test","known_for_department":"Acting","movie_credits":{"cast":[` + strings.Join(cast, ",") + `],"crew":[]}}`}
	for range 2 {
		_, body := personPage(t, run, "reference=888")
		got := cards(body)
		if len(got) != knownFilms || got[0] != "Second✓|/x/films/fiche/b" || got[1] != "Premier|/x/films/externe/101" || got[2] != "Futur|/x/films/externe/801" || len(lines(body)) != maxPersonFilms {
			t.Fatal(len(got), got[:3], len(lines(body)))
		}
	}
}
