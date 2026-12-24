package films

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaune/internal/extension"
)

func at(day string) time.Time {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return t.Add(12 * time.Hour)
}

func rowsAt(t testing.TB, run extension.Running, now time.Time) []row {
	t.Helper()
	r := run.(*running)
	return r.homeRows(context.Background(), r.entries(context.Background()), now)
}

func find(rows []row, id string) *row {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

func content(rows []row) string {
	var b strings.Builder
	for _, l := range rows {
		fmt.Fprintln(&b, l.ID, l.Title)
		for _, c := range l.Cards {
			fmt.Fprintln(&b, " ", c.Href, c.Absent)
		}
	}
	return b.String()
}

// themed gives themes to the films of manyFilms: every one of them to a share
// of the library.
func themed() {
	all := []string{extension.ThemeChristmas, extension.ThemeHorror, extension.ThemeFantasy, extension.ThemeAdventure, extension.ThemeFamily}
	i := 0
	var refs []string
	for ref := range testFacts {
		refs = append(refs, ref)
	}
	slices.Sort(refs)
	for _, ref := range refs {
		f := testFacts[ref]
		f.Themes = []string{all[i%5]}
		if i%7 == 0 {
			f.Themes = []string{extension.ThemeRomance, extension.ThemeComedy}
		} else if i%11 == 0 {
			f.Themes = []string{extension.ThemeRomance}
		}
		f.ID = fmt.Sprint("faux:", i)
		testFacts[ref] = f
		i++
	}
}

// listOf makes a list: outside films first, then the given ones.
func listOf(id, generation string, fetched time.Time, first time.Time, step int, items ...extension.Result) extension.List {
	l := extension.List{ID: id, Region: "FR", Generation: generation, Fetched: fetched}
	for i := range 24 {
		l.Items = append(l.Items, extension.Result{ID: fmt.Sprintf("faux:%s-%d", id, i), Title: fmt.Sprint(id, " ", i), Kind: extension.KindFilm,
			Released: first.AddDate(0, 0, i*step).Format(time.DateOnly), Href: fmt.Sprintf("/x/films/externe/%s-%d", id, i)})
	}
	l.Items = append(l.Items, items...)
	return l
}

func cinemaLists(now time.Time, generation string) []extension.List {
	return []extension.List{
		listOf(extension.ListInCinemas, generation, now, now, -1),
		listOf(extension.ListUpcoming, generation, now, now.AddDate(0, 0, 50), -1),
		listOf(extension.ListPopular, generation, now, now, -30),
	}
}

func suggestions(n int) (out []extension.Result) {
	for i := range n {
		out = append(out, extension.Result{ID: fmt.Sprint("faux:s", i), Title: fmt.Sprint("Absent ", i), Kind: extension.KindFilm, Href: fmt.Sprint("/x/films/externe/s", i)})
	}
	return out
}

func TestSeasons(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 400, true), Services: player{}})
	themed()
	for day, want := range map[string]string{
		"2026-11-30": "", "2026-12-01": "noel", "2026-12-19": "noel", "2026-12-20": "noel fetes", "2026-12-31": "noel fetes",
		"2027-01-01": "fetes", "2027-01-04": "fetes", "2027-01-05": "",
		"2027-02-06": "", "2027-02-07": "saint-valentin", "2027-02-15": "saint-valentin", "2027-02-16": "",
		"2027-06-20": "", "2027-06-21": "ete", "2027-08-31": "ete", "2027-09-01": "",
		"2027-10-14": "", "2027-10-15": "halloween", "2027-11-02": "halloween", "2027-11-03": "",
	} {
		rows := rowsAt(t, run, at(day))
		var got []string
		for i, l := range rows {
			if id, ok := strings.CutPrefix(l.ID, "saison-"); ok {
				got = append(got, id)
				if i == 0 || i > 2 {
					t.Error(day, "place of the season", i)
				}
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, want %q", day, got, want)
		}
		if len(rows) > maxRows {
			t.Errorf("%s: %d rows", day, len(rows))
		}
	}
	// What belongs to each, and horror before fantasy.
	last := 0
	for _, e := range find(rowsAt(t, run, at("2026-10-31")), "saison-halloween").films {
		rank := 1
		if e.about(extension.ThemeFantasy) {
			rank = 2
		} else if !e.about(extension.ThemeHorror) {
			t.Fatal(e.Title, e.Facts.Themes)
		}
		if rank < last {
			t.Fatal("fantasy before horror")
		}
		last = rank
	}
	for _, e := range find(rowsAt(t, run, at("2027-02-14")), "saison-saint-valentin").films {
		if !e.about(extension.ThemeRomance) || !e.about(extension.ThemeComedy) {
			t.Fatal(e.Title, e.Facts.Themes)
		}
	}
	for _, e := range find(rowsAt(t, run, at("2027-07-14")), "saison-ete").films {
		if e.Facts.Rating < goodRating {
			t.Fatal(e.Title, e.Facts.Rating)
		}
	}
}

// Without films of the season, nothing takes its place.
func TestSeasonWithoutFilms(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 400, true), Services: player{}})
	if got := ids(rowsAt(t, run, at("2026-12-25"))); strings.Contains(got, "saison") {
		t.Fatal(got)
	}
}

func TestPeriod(t *testing.T) {
	_, monday := period(at("2026-12-28"))
	for day, want := range map[string]int{"2026-12-27": -1, "2026-12-28": 0, "2027-01-03": 0, "2027-01-04": 1} {
		if _, w := period(at(day)); w-monday != want {
			t.Error(day, w-monday)
		}
	}
	names := []string{"a", "b", "c", "d"}
	seen := map[string]bool{}
	for p := range len(names) {
		seen[turn("x", p, slices.Clone(names))[0]] = true
	}
	if len(seen) != len(names) {
		t.Fatal("one comes back before the others", seen)
	}
}

// The same page all day; another one the next day; an actor for the week, and
// another the week after.
func TestDiscoverRenewed(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 400, true), Services: player{}})
	themed()
	day := at("2026-11-16") // a Monday
	testLists, testSuggested = cinemaLists(day, "1"), suggestions(60)
	t.Cleanup(func() { testLists = nil })
	first := content(rowsAt(t, run, day))
	if first != content(rowsAt(t, run, day.Add(11*time.Hour))) {
		t.Fatal("changes during the day")
	}
	if first == content(rowsAt(t, run, day.AddDate(0, 0, 1))) {
		t.Fatal("same page the next day")
	}
	if suggested := find(rowsAt(t, run, day), "suggestions"); fmt.Sprint(suggested.Cards) == fmt.Sprint(find(rowsAt(t, run, day.AddDate(0, 0, 1)), "suggestions").Cards) {
		t.Fatal("same suggestions the next day")
	}
	people := func(from time.Time) map[string]bool {
		out := map[string]bool{}
		for i := range 7 {
			for _, id := range []string{"acteur", "decennie", "realisateur"} {
				if l := find(rowsAt(t, run, from.AddDate(0, 0, i)), id); l != nil {
					out[l.Title] = true
				}
			}
		}
		return out
	}
	this, next := people(day), people(day.AddDate(0, 0, 7))
	if len(this) != 3 || len(next) != 3 {
		t.Fatal("not one of each in a week", this, next)
	}
	for title := range next {
		if this[title] {
			t.Fatal("same two weeks in a row", title)
		}
	}
}

// A large library with everything at once: at most ten rows, three with films
// outside the library, each of those once.
func TestDiscoverBounds(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 400, true), Services: player{}})
	themed()
	t.Cleanup(func() { testLists = nil })
	for i := range 74 {
		now := at("2026-06-01").AddDate(0, 0, 5*i)
		testLists, testSuggested = cinemaLists(now, fmt.Sprint(i)), suggestions(60)
		// The same outside film in the four.
		same := testLists[0].Items[3]
		testLists[2].Items[0], testSuggested[0] = same, same
		rows := rowsAt(t, run, now)
		outside, once := 0, map[string]bool{}
		for _, l := range rows {
			has := false
			for _, c := range l.Cards {
				if c.Absent {
					if once[c.Href] {
						t.Fatal(now, "twice on the page", c.Href)
					}
					once[c.Href], has = true, true
				}
			}
			if has {
				outside++
			}
		}
		if len(rows) > maxRows || outside != maxOutsideRows || find(rows, "suggestions") == nil || find(rows, "populaires") != nil {
			t.Fatal(now, outside, ids(rows))
		}
	}
}

// Two films: the page still has something to say every day, with the source.
func TestDiscoverTwoFilms(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 2, true), Services: player{}})
	themed()
	now := at("2026-12-23")
	testLists, testSuggested = cinemaLists(now, "1"), suggestions(24)
	t.Cleanup(func() { testLists = nil })
	rows := rowsAt(t, run, now)
	if got := ids(rows); got != "ajouts cinema prochainement suggestions" || len(rows[0].Cards) != 2 {
		t.Fatal(got)
	}
	// No suggestion yet: the popular films take the place.
	testSuggested = nil
	if got := ids(rowsAt(t, run, now)); got != "ajouts cinema prochainement populaires" {
		t.Fatal(got)
	}
	testLists = nil
	if got := ids(rowsAt(t, run, now)); got != "ajouts" {
		t.Fatal("without a source", got)
	}
}

func TestCinemaRows(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 30, true), Services: player{}})
	themed()
	t.Cleanup(func() { testLists = nil })
	now := at("2026-11-20")
	r := run.(*running)
	mine := r.entries(context.Background())
	// Not matched yet: only the source knows it, by its title.
	was := testFacts["films/"+mine[7].ID]
	t.Cleanup(func() { testFacts["films/"+mine[7].ID] = was })
	unmatched := was
	unmatched.ID = ""
	testFacts["films/"+mine[7].ID] = unmatched
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	result := func(id, href, date string, in bool) extension.Result {
		return extension.Result{ID: id, Title: "Reçu", Kind: extension.KindFilm, Href: href, Released: date, InLibrary: in}
	}
	testLists = []extension.List{
		listOf(extension.ListInCinemas, "1", now, now, -1,
			result(mine[4].Facts.ID, "/x/films/externe/x", day(-3), false), // known by its identifier
			result("faux:n", "/x/films/fiche/"+mine[7].ID, day(-3), true),  // by its page
			result("faux:n2", "/x/films/fiche/"+mine[7].ID, day(-3), true), // the same again
			result("faux:n3", "/x/films/fiche/disparu", day(-3), true),     // gone meanwhile
			result("faux:n4", "https://exemple.test/", day(-3), false),     // kept: checked by the kernel
			result("faux:n5", "/x/films/externe/demain", day(1), false),    // not out yet
			result("faux:n6", "/x/films/externe/ancien", day(-90), false)), // no longer there
		listOf(extension.ListUpcoming, "1", now, now.AddDate(0, 0, 20), -1), // dates in reverse, down to the past
	}
	rows := rowsAt(t, run, now)
	c := find(rows, "cinema")
	if len(c.Cards) != maxRow || c.Cards[0].Title != mine[4].Title || c.Cards[0].Absent || c.Cards[1].Href != "fiche/"+mine[7].ID || !c.Cards[2].Absent {
		t.Fatalf("%+v", c.Cards)
	}
	for _, card := range c.Cards {
		if strings.HasSuffix(card.Href, "demain") || strings.HasSuffix(card.Href, "ancien") || strings.HasSuffix(card.Href, "disparu") {
			t.Fatal(card)
		}
	}
	up := find(rows, "prochainement")
	if len(up.Cards) != 20 || up.Cards[0].Date != "21 novembre" || up.Cards[10].Date != "1er décembre" {
		t.Fatalf("%d %+v", len(up.Cards), up.Cards)
	}
	// Too few films: no row.
	testLists[0].Items = testLists[0].Items[:minCinema-1]
	testLists[0].Generation = "2"
	if find(rowsAt(t, run, now), "cinema") != nil {
		t.Fatal("a row of five films")
	}
}

// The lists of the first visit of the day stay; another region or key, the
// next day, or an end of the source replace them at once.
func TestListsOfTheDay(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 30, true), Services: player{}})
	themed()
	t.Cleanup(func() { testLists = nil })
	now := at("2026-11-20")
	titles := func(when time.Time) string {
		l := find(rowsAt(t, run, when), "cinema")
		if l == nil {
			return ""
		}
		return fmt.Sprint(l.Cards)
	}
	give := func(generation, name string, fetched time.Time) {
		l := listOf(extension.ListInCinemas, generation, fetched, now, -1)
		for i := range l.Items {
			l.Items[i].ID += name
			l.Items[i].Href += name
		}
		testLists = []extension.List{l}
	}
	give("1.FR", "a", now)
	first := titles(now)
	give("1.FR", "b", now.Add(time.Hour))
	if titles(now.Add(2*time.Hour)) != first {
		t.Fatal("a renewal moves the page")
	}
	// A film of the list added to the library meanwhile is seen at once.
	mine := run.(*running).entries(context.Background())[3]
	f := testFacts["films/"+mine.ID]
	was := f
	f.ID = "faux:a-l-affiche-5a"
	testFacts["films/"+mine.ID] = f
	if c := find(rowsAt(t, run, now), "cinema").Cards[0]; c.Absent || c.Title != mine.Title {
		t.Fatalf("%+v", c)
	}
	testFacts["films/"+mine.ID] = was
	give("2.BE", "c", now)
	belgium := titles(now)
	if belgium == first || !strings.Contains(belgium, "c") {
		t.Fatal("the lists of the former region stay")
	}
	testLists = nil
	if titles(now) != "" {
		t.Fatal("the lists of a key removed stay")
	}
	give("2.BE", "d", now)
	if again := titles(now); again == belgium || again == "" {
		t.Fatal("what was dropped comes back")
	}
	give("2.BE", "e", now.AddDate(0, 0, 1))
	if before := titles(now); titles(now.AddDate(0, 0, 1)) == before {
		t.Fatal("same lists the next day")
	}
	// Too old to be true; a newer one replaces it at once.
	give("3", "f", now.AddDate(0, 0, -8))
	if titles(now) != "" {
		t.Fatal("a list of eight days")
	}
	give("3", "g", now)
	if titles(now) == "" {
		t.Fatal("renewed list not shown")
	}
}

// What the day keeps is the choice of the films, never the file one of them
// was: the match of now decides.
func TestListsOfTheDayReassigned(t *testing.T) {
	run, _ := start(t, extension.Env{Media: manyFilms(t, 30, true), Services: player{}})
	themed()
	t.Cleanup(func() { testLists = nil })
	now := at("2026-11-20")
	mine := run.(*running).entries(context.Background())
	ref := func(i int) string { return "films/" + mine[i].ID }
	give := func(fetched time.Time, items ...extension.Result) {
		l := listOf(extension.ListInCinemas, "1.FR", fetched, now, -1)
		l.Items = append(slices.Clone(items), l.Items...)
		testLists = []extension.List{l}
	}
	item := func(id, name, local string) extension.Result {
		return extension.Result{ID: id, Title: "Reçu " + name, Kind: extension.KindFilm, Href: "/x/films/externe/" + name, Local: local, InLibrary: local != "", Released: "2026-11-19"}
	}
	page := func(i int) string { return "/x/films/fiche/" + mine[i].ID }
	look := func(when time.Time) map[string]card {
		out := map[string]card{}
		for _, c := range find(rowsAt(t, run, when), "cinema").Cards {
			out[c.Href] = c
		}
		return out
	}
	change := func(i int, id string) {
		was := testFacts[ref(i)]
		t.Cleanup(func() { testFacts[ref(i)] = was })
		f := was
		f.ID = id
		testFacts[ref(i)] = f
	}
	change(5, "") // guessed by its title
	first := []extension.Result{item(mine[3].Facts.ID, "a", page(3)), item(mine[4].Facts.ID, "b", page(4)), item("faux:c", "c", page(5)), item("faux:d", "d", "")}
	first[3].Title = mine[6].Title
	give(now, first...)
	got := look(now)
	for _, i := range []int{3, 4, 5} {
		if c, ok := got["fiche/"+mine[i].ID]; !ok || c.Absent || c.Title != mine[i].Title {
			t.Fatal(i, got)
		}
	}
	if !got["/x/films/externe/d"].Absent {
		t.Fatal(got)
	}
	// The four left the list renewed; the file of a is another film now, and
	// one of the title of d came without a match yet.
	change(3, "faux:99999")
	change(6, "")
	give(now.Add(time.Hour))
	got = look(now.Add(time.Hour))
	if _, wrong := got["fiche/"+mine[3].ID]; wrong || !got["/x/films/externe/a"].Absent || got["/x/films/externe/a"].Title != "Reçu a" {
		t.Fatal("file of another film", got)
	}
	if c, ok := got["fiche/"+mine[4].ID]; !ok || c.Absent {
		t.Fatal("confirmed match lost", got)
	}
	for _, href := range []string{"fiche/" + mine[5].ID, "/x/films/externe/c", "/x/films/externe/d"} {
		if _, ok := got[href]; ok {
			t.Fatal("neither the link nor the absence is certain", href)
		}
	}
	// Matched to another file: the new one.
	change(7, mine[3].Facts.ID)
	if c, ok := look(now.Add(time.Hour))["fiche/"+mine[7].ID]; !ok || c.Absent {
		t.Fatal("new match not followed")
	}
	// Even an answer of now does not go against a confirmed match.
	give(now.Add(time.Hour), first[0])
	change(7, "faux:7")
	if _, wrong := look(now.Add(time.Hour))["fiche/"+mine[3].ID]; wrong {
		t.Fatal("contradicted by the match")
	}
}

// A row of the cinema repeating the rows above is not made, and brings at
// least as many other films as it repeats.
func TestCinemaRepeats(t *testing.T) {
	now := at("2026-11-20")
	t.Cleanup(func() { testLists = nil })
	for _, c := range []struct {
		library, outside int
		cards, missing   int // of the row, 0 without
	}{
		{6, 0, 0, 0}, {6, 2, 0, 0}, {6, 3, 6, 3}, {6, 24, 20, 14}, {2, 24, 20, 18}, {2, 3, 0, 0}, {2, 4, 6, 4},
	} {
		run, _ := start(t, extension.Env{Media: manyFilms(t, c.library, true), Services: player{}})
		themed()
		for _, id := range []string{extension.ListInCinemas, extension.ListPopular} {
			l := listOf(id, "1", now, now, -1)
			l.Items = l.Items[:c.outside]
			for _, e := range run.(*running).entries(context.Background()) {
				l.Items = append(l.Items, extension.Result{ID: e.Facts.ID, Title: "x", Kind: extension.KindFilm, Href: "/x/films/externe/" + e.ID, Local: "/x/films/fiche/" + e.ID, InLibrary: true, Released: "2026-11-16"})
			}
			testLists = []extension.List{l}
			name := map[string]string{extension.ListInCinemas: "cinema", extension.ListPopular: "populaires"}[id]
			cards, missing := 0, 0
			if line := find(rowsAt(t, run, now), name); line != nil {
				cards = len(line.Cards)
				for _, one := range line.Cards {
					if one.Absent {
						missing++
					}
				}
			}
			if cards != c.cards || missing != c.missing {
				t.Errorf("%s %+v: %d films, %d outside", name, c, cards, missing)
			}
		}
	}
}

func BenchmarkDiscoverEnriched(b *testing.B) {
	for _, n := range []int{2, 30, 5000} {
		run, err := New().Start(extension.Env{Media: manyFilms(b, n, true), Data: b.TempDir(), Services: player{}})
		if err != nil {
			b.Fatal(err)
		}
		themed()
		now := at("2026-12-25")
		testLists, testSuggested = cinemaLists(now, "1"), suggestions(60)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for range b.N {
				rowsAt(b, run, now)
			}
		})
		testLists = nil
	}
}
