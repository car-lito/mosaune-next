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
