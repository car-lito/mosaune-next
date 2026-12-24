package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// cinemaTMDB is a TMDB with lists: 25 films a page, named after the region
// and the period asked.
type cinemaTMDB struct {
	*httptest.Server
	calls atomic.Int32
	down  atomic.Bool
	ill   atomic.Bool                              // answers something else than JSON
	says  atomic.Pointer[func(page string) string] // answers this, "" for the usual
	mu    sync.Mutex
	asked []url.Values
}

func startCinema(t *testing.T) (*running, *cinemaTMDB, *services) {
	t.Helper()
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	f := &cinemaTMDB{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path == "/3/authentication" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		f.calls.Add(1)
		switch {
		case f.down.Load():
			http.Error(w, "indisponible", http.StatusServiceUnavailable)
			return
		case f.ill.Load():
			_, _ = w.Write([]byte("<html>"))
			return
		}
		if say := f.says.Load(); say != nil {
			if answer := (*say)(q.Get("page")); answer != "" {
				_, _ = w.Write([]byte(answer))
				return
			}
		}
		f.mu.Lock()
		f.asked = append(f.asked, q)
		f.mu.Unlock()
		first, base := q.Get("release_date.gte"), 1000
		switch {
		case r.URL.Path == "/3/movie/popular":
			first, base = "2020-01-01", 3000
		case r.URL.Path != "/3/discover/movie":
			http.NotFound(w, r)
			return
		case q.Get("release_date.lte") > time.Now().AddDate(0, 0, 1).Format(time.DateOnly):
			base = 2000
		}
		page := q.Get("page")
		if page == "2" {
			base += 20
		}
		var films []string
		for i := range 25 { // the second page repeats five films of the first
			films = append(films, fmt.Sprintf(`{"id":%d,"title":"Film %s %d","release_date":"%s","poster_path":"/a%d.jpg"}`, base+i, q.Get("region"), base+i, first, i))
		}
		films = append(films, `{"id":0,"title":"Sans identifiant"}`, `{"id":5000,"title":"Hors période","release_date":"1990-01-01"}`)
		fmt.Fprintf(w, `{"page":%s,"total_pages":9,"total_results":180,"results":[%s]}`, page, strings.Join(films, ","))
	}))
	t.Cleanup(f.Close)
	lib := &services{}
	run := cinemaRun(t, f, t.TempDir(), lib)
	setKey(t, run, goodToken)
	return run, f, lib
}

func cinemaRun(t *testing.T, f *cinemaTMDB, data string, lib *services) *running {
	t.Helper()
	return zoneRun(t, f, data, lib, "UTC")
}

func zoneRun(t *testing.T, f *cinemaTMDB, data string, lib *services, name string) *running {
	t.Helper()
	zone, err := extension.ParseZone(name)
	if err != nil {
		t.Fatal(err)
	}
	ext := tmdb{newClient: func() *client {
		c := newClient()
		c.api, c.images = f.URL, f.URL
		return c
	}}
	run, err := ext.Start(extension.Env{Data: data, Log: log.New(io.Discard, "", 0), Services: lib, Catalog: &catalog{}, Zone: zone})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	return run.(*running)
}

func lists(run *running) map[string]extension.List {
	out := map[string]extension.List{}
	for _, l := range run.Lists(context.Background(), extension.KindFilm) {
		out[l.ID] = l
	}
	return out
}

func TestLists(t *testing.T) {
	run, f, lib := startCinema(t)
	ctx, now := context.Background(), time.Now()
	if len(lists(run)) != 0 || run.Lists(ctx, extension.KindActor) != nil {
		t.Fatal("lists never asked")
	}
	run.listsPass(ctx, now)
	if n := f.calls.Load(); n != 6 {
		t.Fatal("calls", n)
	}
	q := f.asked[0]
	if q.Get("region") != "FR" || q.Get("with_release_type") != "3|2" || q.Get("release_date.gte") != now.AddDate(0, 0, -45).Format(time.DateOnly) || q.Get("release_date.lte") != now.Format(time.DateOnly) || q.Get("include_adult") != "false" {
		t.Fatal(q)
	}
	got := lists(run)
	in := got[extension.ListInCinemas]
	if len(got) != 3 || len(in.Items) != 45 || in.Region != "FR" || in.Items[0].ID != "tmdb:1000" || in.Items[0].Href != "/x/films/externe/1000" || in.Items[0].Image != "/x/tmdb/affiche/w342/a0.jpg" || in.Items[0].Released == "" {
		t.Fatalf("%d %+v", len(in.Items), in)
	}
	if p := got[extension.ListPopular]; p.Region != "" || len(p.Items) != 46 {
		t.Fatal(p.Region, len(p.Items)) // no period: the film of 1990 stays
	}

	// A film of the library leads to its page; one whose title a film not
	// matched yet has is not said missing.
	lib.add("a", "Mon titre", 2026)
	lib.add("b", "Film FR 1002", 1980)
	run.films["films/a"] = filmState{ID: 1001, Manual: true}
	in = lists(run)[extension.ListInCinemas]
	if it := in.Items[1]; !it.InLibrary || it.Local != "/x/films/fiche/a" || it.Href != "/x/films/externe/1001" || it.Title != "Film FR 1001" || in.Items[2].ID != "tmdb:1003" {
		t.Fatalf("%+v", in.Items[:3])
	}

	// Kept for a day, by a restart too; a clock set back does not freeze them.
	run.listsPass(ctx, now.Add(23*time.Hour))
	if f.calls.Load() != 6 {
		t.Fatal("asked again")
	}
	_ = run.Close()
	next := cinemaRun(t, f, run.env.Data, lib)
	if len(lists(next)) != 3 || f.calls.Load() != 6 {
		t.Fatal("not kept")
	}
	next.listsPass(ctx, now.Add(25*time.Hour))
	if f.calls.Load() != 12 {
		t.Fatal(f.calls.Load())
	}
	next.listsPass(ctx, now)
	if f.calls.Load() != 18 {
		t.Fatal("dated in the future", f.calls.Load())
	}

	// An unreadable file is only made again.
	_ = next.Close()
	if err := os.WriteFile(filepath.Join(run.env.Data, listsFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	last := cinemaRun(t, f, run.env.Data, lib)
	if len(lists(last)) != 0 {
		t.Fatal("read")
	}
	last.listsPass(ctx, now)
	if len(lists(last)) != 3 {
		t.Fatal("not made again")
	}
}

// While TMDB is down, the lists kept stay, and the attempts get rarer: a pass
// every three minutes for a day makes few calls.
func TestListsWhileDown(t *testing.T) {
	run, f, _ := startCinema(t)
	ctx, now := context.Background(), time.Now()
	run.listsPass(ctx, now)
	for _, broken := range []*atomic.Bool{&f.down, &f.ill} {
		now = now.Add(25 * time.Hour)
		broken.Store(true)
		before := f.calls.Load()
		for i := range 24 * 20 {
			run.listsPass(ctx, now.Add(time.Duration(i)*3*time.Minute))
		}
		if n := f.calls.Load() - before; n < 5 || n > 11 {
			t.Fatal("calls in a day", n)
		}
		if len(lists(run)) != 3 {
			t.Fatal("lists lost")
		}
		broken.Store(false)
		now = now.Add(31 * time.Hour)
		run.listsPass(ctx, now)
		if run.lists.failures != 0 || !lists(run)[extension.ListPopular].Fetched.Equal(now.UTC()) {
			t.Fatal("not renewed", run.lists.failures)
		}
	}
	for i, want := range []time.Duration{3, 3, 6, 12, 24, 30, 30} {
		if got := retryAfter(3*time.Minute, i, maxRetry); got != want*time.Minute {
			t.Error(i, got)
		}
	}
}

// An answer that is JSON but not a whole list is a failure: what is kept
// stays, in memory and in the file, and the next attempt waits.
func TestListsIncomplete(t *testing.T) {
	film := `{"id":9,"title":"Neuf","release_date":"` + time.Now().Format(time.DateOnly) + `"}`
	for name, answer := range map[string]string{
		"object":         `{}`,
		"null":           `null`,
		"null results":   `{"page":1,"results":null,"total_pages":1,"total_results":0}`,
		"no results":     `{"page":1,"total_pages":1,"total_results":0}`,
		"no page":        `{"results":[],"total_pages":1,"total_results":0}`,
		"no pages":       `{"page":1,"results":[` + film + `],"total_results":1}`,
		"no total":       `{"page":1,"results":[],"total_pages":1}`,
		"other page":     `{"page":3,"results":[` + film + `],"total_pages":3,"total_results":41}`,
		"total not zero": `{"page":1,"results":[],"total_pages":2,"total_results":40}`,
		"total too low":  `{"page":1,"results":[` + film + `],"total_pages":1,"total_results":0}`,
		"empty films":    `{"page":1,"results":[{},{}],"total_pages":1,"total_results":2}`,
		"no date":        `{"page":1,"results":[{"id":9,"title":"Neuf"}],"total_pages":1,"total_results":1}`,
		"not a date":     `{"page":1,"results":[{"id":9,"title":"Neuf","release_date":"2026"}],"total_pages":1,"total_results":1}`,
		"mostly undated": `{"page":1,"results":[` + film + `,{"id":10,"title":"A"},{"id":11,"title":"B"}],"total_pages":1,"total_results":3}`,
		"one of 45":      `{"page":1,"results":[` + film + `],"total_pages":1,"total_results":45}`,
		"one of 45, 3 p": `{"page":1,"results":[` + film + `],"total_pages":3,"total_results":45}`,
		"one of 20":      `{"page":1,"results":[` + film + `],"total_pages":1,"total_results":20}`,
		"same film":      `{"page":1,"results":[` + film + `,` + film + `],"total_pages":1,"total_results":2}`,
		"too many pages": `{"page":1,"results":[` + film + `],"total_pages":2,"total_results":1}`,
		"error":          `{"success":false,"status_code":11}`,
	} {
		t.Run(name, func(t *testing.T) {
			run, f, lib := startCinema(t)
			ctx, now := context.Background(), time.Now()
			run.listsPass(ctx, now)
			before := fmt.Sprint(lists(run))
			file, _ := os.ReadFile(filepath.Join(run.env.Data, listsFile))
			say := func(string) string { return answer }
			f.says.Store(&say)
			later := now.Add(25 * time.Hour)
			calls := f.calls.Load()
			run.listsPass(ctx, later)
			run.listsPass(ctx, later.Add(time.Minute))
			if f.calls.Load() != calls+1 || run.lists.failures != 1 {
				t.Fatal("calls", f.calls.Load()-calls, "failures", run.lists.failures)
			}
			if again, _ := os.ReadFile(filepath.Join(run.env.Data, listsFile)); fmt.Sprint(lists(run)) != before || string(again) != string(file) {
				t.Fatal("replaced")
			}
			_ = run.Close()
			if next := cinemaRun(t, f, run.env.Data, lib); fmt.Sprint(lists(next)) != before {
				t.Fatal("lost after a restart")
			}
		})
	}
	// The second page counts as much as the first, and agrees with it.
	for _, answer := range []string{
		`{"page":2,"results":[],"total_pages":9,"total_results":180}`,
		`{"page":2,"results":[` + film + `],"total_pages":9,"total_results":180}`,
		`{"page":2,"results":[` + film + `],"total_pages":2,"total_results":21}`,
	} {
		run, f, _ := startCinema(t)
		say := func(page string) string {
			if page == "2" {
				return answer
			}
			return ""
		}
		f.says.Store(&say)
		run.listsPass(context.Background(), time.Now())
		if len(lists(run)) != 0 || run.lists.failures != 1 {
			t.Fatal("half a list kept", answer)
		}
	}
}

// The films of a page accepted in spite of a bad one: the bad one is left out,
// also from a list kept by 0.15.2.
func TestListsBadDates(t *testing.T) {
	run, f, lib := startCinema(t)
	say := func(string) string {
		var out []string
		for i := 1; i <= 6; i++ {
			out = append(out, fmt.Sprintf(`{"id":%d,"title":"F","release_date":"2026-03-0%d"}`, i, i))
		}
		out = append(out, `{"id":7,"title":"G","release_date":"2026-02-31"}`)
		return `{"page":1,"total_pages":1,"total_results":7,"results":[` + strings.Join(out, ",") + `]}`
	}
	f.says.Store(&say)
	got, err := run.client.list(context.Background(), *run.session().key, extension.ListUpcoming, "FR", time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC))
	if err != nil || len(got) != 6 {
		t.Fatal(len(got), err)
	}
	kept := filmList{Fetched: time.Now().UTC(), Films: append(got, Suggestion{ID: 7, Title: "G", ReleaseDate: "2026-02-31"})}
	run.keepList(extension.ListUpcoming, "FR", run.saved.Revision, kept)
	_ = run.Close()
	if next := cinemaRun(t, f, run.env.Data, lib); len(next.lists.lists[extension.ListUpcoming].Films) != 6 {
		t.Fatal(next.lists.lists)
	}
}

// Good answers, even short, imperfect or out of the period.
func TestListsAccepted(t *testing.T) {
	now := time.Now()
	today := now.Format(time.DateOnly)
	films := func(first, n int, date string) string {
		var out []string
		for i := range n {
			out = append(out, fmt.Sprintf(`{"id":%d,"title":"F","release_date":"%s"}`, first+i, date))
		}
		return strings.Join(out, ",")
	}
	page := func(n, pages, total int, films string) string {
		return fmt.Sprintf(`{"page":%d,"total_pages":%d,"total_results":%d,"results":[%s]}`, n, pages, total, films)
	}
	for name, c := range map[string]struct {
		pages [2]string
		want  int
	}{
		"one film":         {[2]string{page(1, 1, 1, films(1, 1, today))}, 1},
		"out of period":    {[2]string{page(1, 1, 2, films(1, 2, "1990-01-01"))}, 0},
		"some out":         {[2]string{page(1, 1, 3, films(1, 1, today)+","+films(2, 2, "1990-01-01"))}, 1},
		"one undated":      {[2]string{page(1, 1, 20, films(1, 19, today)+","+films(20, 1, ""))}, 19},
		"nineteen of them": {[2]string{page(1, 1, 20, films(1, 19, today))}, 19},
		"short last page":  {[2]string{page(1, 2, 21, films(1, 20, today)), page(2, 2, 21, films(21, 1, today))}, 21},
		"beyond the count": {[2]string{page(1, 500, 90000, films(1, 20, today)), page(2, 500, 90000, films(21, 20, today))}, 40},
	} {
		t.Run(name, func(t *testing.T) {
			run, f, _ := startCinema(t)
			say := func(p string) string {
				if p == "2" {
					return c.pages[1]
				}
				return c.pages[0]
			}
			f.says.Store(&say)
			got, err := run.client.list(context.Background(), *run.session().key, extension.ListInCinemas, "FR", now)
			if err != nil || len(got) != c.want {
				t.Fatal(len(got), err)
			}
		})
	}
}

// A list that says itself it is empty replaces the former one; the popular
// films never are.
func TestListsReallyEmpty(t *testing.T) {
	run, f, _ := startCinema(t)
	ctx, now := context.Background(), time.Now()
	run.listsPass(ctx, now)
	say := func(string) string { return `{"page":1,"results":[],"total_pages":1,"total_results":0}` }
	f.says.Store(&say)
	run.listsPass(ctx, now.Add(25*time.Hour))
	got := lists(run)
	if len(got[extension.ListInCinemas].Items) != 0 || len(got[extension.ListUpcoming].Items) != 0 || len(got[extension.ListPopular].Items) == 0 || run.lists.failures != 1 {
		t.Fatalf("%+v", got)
	}
}

// looseByScan is the comparison the index replaced: it says what is right.
func looseByScan(loose []extension.Entry, title, original, year string) (extension.Entry, bool) {
	keys := []string{extension.Fold(title), extension.Fold(original)}
	y, _ := strconv.Atoi(year)
	var found []extension.Entry
	for _, e := range loose {
		if y != 0 && e.Year != 0 && e.Year != y {
			continue
		}
		for _, n := range append([]string{e.Title}, e.Other...) {
			if k := extension.Fold(n); k != "" && (k == keys[0] || k == keys[1]) {
				found = append(found, e)
				break
			}
		}
	}
	if len(found) != 1 {
		return extension.Entry{}, false
	}
	return found[0], true
}

func TestLooseIndex(t *testing.T) {
	names := []string{"Le Phare", "le phare !", "Été", "ete", "Alien", "Aliens", "…", "", "1917"}
	years := []int{0, 2000, 2001}
	random := rand.New(rand.NewPCG(1, 2))
	name := func() string { return names[random.IntN(len(names))] }
	one := 0
	for range 20000 {
		var loose []extension.Entry
		for i := range random.IntN(5) {
			e := extension.Entry{Ref: fmt.Sprint(i)}
			e.Title, e.Year = name(), years[random.IntN(3)]
			for range random.IntN(3) {
				e.Other = append(e.Other, name())
			}
			loose = append(loose, e)
		}
		title, original, year := name(), name(), []string{"", "2000", "2001"}[random.IntN(3)]
		want, ok := looseByScan(loose, title, original, year)
		got, same := newLooseIndex(loose).find(title, original, year)
		if ok != same || got.Ref != want.Ref {
			t.Fatalf("%+v %q %q %q: %v %v", loose, title, original, year, got.Ref, want.Ref)
		}
		if ok {
			one++
		}
	}
	if one < 1000 {
		t.Fatal("nothing compared", one)
	}
	// A title without letters hides only itself, never every film whose
	// original title is unknown.
	x := newLooseIndex([]extension.Entry{{Item: extension.Item{Title: "…"}}})
	if !x.has("!!!", "") || x.has("Alien", "") {
		t.Fatal("title without letters")
	}
}

func BenchmarkLists(b *testing.B) {
	lib := &services{}
	for i := range 5000 {
		lib.add(fmt.Sprint(i), fmt.Sprintf("Une aventure en trois actes %d", i), 2020)
	}
	var films []tmdbFilm
	for i := range 135 {
		films = append(films, tmdbFilm{ID: i + 1, Title: fmt.Sprintf("Film inconnu numéro %d", i), Original: "Unknown film", Year: "2020"})
	}
	loose := lib.Library(extension.KindFilm)
	b.Run("index", func(b *testing.B) {
		for range b.N {
			placeAll(nil, loose, films)
		}
	})
	b.Run("scan", func(b *testing.B) {
		for range b.N {
			for _, f := range films {
				looseByScan(loose, f.Title, f.Original, f.Year)
			}
		}
	})
}

// The check of the keywords uses the key saved, asks one film, writes
// nothing and never says the key.
func TestKeywordsCheck(t *testing.T) {
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	var answer atomic.Value
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/3/authentication" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		calls.Add(1)
		if r.URL.Path != "/3/movie/771" || !strings.Contains(r.URL.Query().Get("append_to_response"), "keywords") {
			t.Error(r.URL.Path)
		}
		_, _ = w.Write([]byte(answer.Load().(string)))
	}))
	defer srv.Close()
	var logged strings.Builder
	run := cinemaRun(t, &cinemaTMDB{Server: srv}, t.TempDir(), &services{})
	run.env.Log = log.New(&logged, "", 0)
	send := func(form url.Values) (int, string, http.Header) { return do(t, run, "POST", "/mots-cles", form) }
	if code, _, _ := send(url.Values{"revision": {"0"}}); code != http.StatusConflict {
		t.Fatal("without a key", code)
	}
	if _, body, _ := do(t, run, "GET", "/", nil); strings.Contains(body, "mots-cles\"") {
		t.Fatal("offered without a key")
	}
	setKey(t, run, goodV3)
	rev := currentRevision(t, run)
	files := func() string {
		list, _ := os.ReadDir(run.env.Data)
		return fmt.Sprint(list)
	}
	before := files()
	for _, form := range []url.Values{{}, {"revision": {"x"}}, {"revision": {rev}, "cle": {"x"}}} {
		if code, _, _ := send(form); code != http.StatusBadRequest {
			t.Error(form, code)
		}
	}
	if code, _, _ := send(url.Values{"revision": {"0"}}); code != http.StatusConflict || calls.Load() != 0 {
		t.Fatal("stale page", code)
	}
	for body, want := range map[string]string{
		`{"id":771,"title":"x","keywords":{"keywords":[{"id":1,"name":"christmas"}]}}`: "",
		`{"id":771,"title":"x"}`: "sans aucun mot-clé",
		`{"id":771,"title":"x","keywords":{"keywords":[{"id":1,"name":"boat"}]}}`: "aucun de ceux",
		`{}`: "inattendue",
	} {
		answer.Store(body)
		code, page, h := send(url.Values{"revision": {rev}})
		if strings.Contains(page, goodV3) {
			t.Fatal("key shown")
		}
		if want == "" {
			if code != http.StatusSeeOther || h.Get("Location") != "./?etat=mots-cles" {
				t.Fatal(code, h)
			}
		} else if code != http.StatusBadGateway || !strings.Contains(page, want) {
			t.Fatal(want, code)
		}
	}
	srv.Close()
	if code, page, _ := send(url.Values{"revision": {rev}}); code != http.StatusBadGateway || strings.Contains(page, goodV3) {
		t.Fatal("down", code)
	}
	if files() != before || strings.Contains(logged.String(), goodV3) {
		t.Fatal("written or logged", files())
	}
}

// The matching and the details wait longer too, and nothing is asked of the
// details when the matching already failed.
func TestPassFailure(t *testing.T) {
	run, p, _ := startPeople(t)
	run.env.Services.(*services).add("d", "Nouveau", 2020)
	p.down.Store(true)
	run.failed.Store(false)
	run.resolvePass(context.Background())
	if !run.failed.Load() {
		t.Fatal("matching")
	}
	run.failed.Store(false)
	run.credits = creditStore{}
	if err := os.RemoveAll(filepath.Join(run.env.Data, detailsDir)); err != nil {
		t.Fatal(err)
	}
	run.prefetchPass(context.Background())
	if !run.failed.Load() {
		t.Fatal("details")
	}
}

func regionRevision(t *testing.T, run *running) string {
	t.Helper()
	_, rev := run.region()
	return fmt.Sprint(rev)
}

func TestRegionForm(t *testing.T) {
	run, _, _ := startCinema(t)
	run.listsPass(context.Background(), time.Now())
	send := func(form url.Values) int {
		code, _, _ := do(t, run, "POST", "/region", form)
		return code
	}
	for name, form := range map[string]url.Values{
		"empty":   {"revision": {"0"}, "region": {""}},
		"unknown": {"revision": {"0"}, "region": {"XX"}},
		"lower":   {"revision": {"0"}, "region": {"be"}},
		"missing": {"revision": {"0"}},
		"more":    {"revision": {"0"}, "region": {"BE"}, "cle": {"x"}},
		"twice":   {"revision": {"0"}, "region": {"BE", "CH"}},
		"number":  {"revision": {"x"}, "region": {"BE"}},
	} {
		if code := send(form); code != http.StatusBadRequest {
			t.Error(name, code)
		}
	}
	// Same choice: nothing changes. Same country, now chosen: the lists stay.
	if send(url.Values{"revision": {"0"}, "region": {"auto"}}) != http.StatusSeeOther || len(lists(run)) != 3 || regionRevision(t, run) != "0" {
		t.Fatal("same choice")
	}
	if send(url.Values{"revision": {"0"}, "region": {"FR"}}) != http.StatusSeeOther || len(lists(run)) != 3 || regionRevision(t, run) != "1" {
		t.Fatal("same country")
	}
	if send(url.Values{"revision": {"1"}, "region": {"BE"}}) != http.StatusSeeOther {
		t.Fatal("refused")
	}
	if len(lists(run)) != 0 {
		t.Fatal("lists of the former country")
	}
	if _, err := os.Stat(filepath.Join(run.env.Data, listsFile)); !os.IsNotExist(err) {
		t.Fatal("file of the former country", err)
	}
	if send(url.Values{"revision": {"1"}, "region": {"CH"}}) != http.StatusConflict {
		t.Fatal("stale form accepted")
	}
	_, body, _ := do(t, run, "GET", "/", nil)
	if !strings.Contains(body, `<option value="BE" selected>Belgique</option>`) || strings.Count(body, " selected>") != 1 {
		t.Fatal(body)
	}
	if key, _ := run.current(); key == nil {
		t.Fatal("key lost")
	}
	if _, _, h := do(t, run, "POST", "/region", url.Values{"revision": {"2"}, "region": {"CH"}}); h.Get("Location") != "./?etat=region" {
		t.Fatal(h)
	}
	_, rev := run.current()
	if err := run.writeKey(rev, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, h := do(t, run, "POST", "/region", url.Values{"revision": {"3"}, "region": {"BE"}}); h.Get("Location") != "./?etat=region-sans-cle" {
		t.Fatal(h)
	}
	_ = run.Close()
	// An unreadable file is never written over.
	name := filepath.Join(run.env.Data, optionsFile)
	if err := os.WriteFile(name, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	next := cinemaRun(t, &cinemaTMDB{Server: httptest.NewServer(http.NotFoundHandler())}, run.env.Data, &services{})
	if region, _ := next.region(); region != "FR" {
		t.Fatal(region)
	}
	if code, _, _ := do(t, next, "POST", "/region", url.Values{"revision": {"0"}, "region": {"CH"}}); code != http.StatusConflict {
		t.Fatal(code)
	}
	if raw, _ := os.ReadFile(name); string(raw) != "{" {
		t.Fatal("written over")
	}
}

// A country or a key changed between the answer of TMDB and its writing: the
// answer is dropped, from the memory and the file, and asked again.
// The country follows the time zone until one is chosen; the choice stays
// after a restart, in another time zone too, until "automatique".
func TestRegionOfZone(t *testing.T) {
	first, f, lib := startCinema(t)
	data := first.env.Data
	_ = first.Close()
	start := func(zone, want string, auto bool) *running {
		t.Helper()
		run := zoneRun(t, f, data, lib, zone)
		if region, _ := run.region(); region != want || run.options.Automatic != auto {
			t.Fatalf("%s: %+v, want %s %v", zone, run.options, want, auto)
		}
		return run
	}
	for zone, want := range map[string]string{"Europe/Brussels": "BE", "Europe/Paris": "FR", "Europe/Zurich": "CH", "America/Montreal": "CA", "UTC": "FR", "CET": "FR", "Europe/Monaco": "FR"} {
		_ = start(zone, want, true).Close()
	}
	run := start("Europe/Brussels", "BE", true)
	run.listsPass(context.Background(), time.Now())
	if got := lists(run)[extension.ListInCinemas]; got.Region != "BE" || len(got.Items) == 0 {
		t.Fatal(got.Region, len(got.Items))
	}
	if _, body, _ := do(t, run, "GET", "/", nil); !strings.Contains(body, `<option value="auto" selected>Automatique : Belgique, d’après le fuseau horaire</option>`) {
		t.Fatal(body)
	}
	_ = run.Close()
	// Another zone: the lists of the former country are not read.
	if run = start("Europe/Zurich", "CH", true); len(lists(run)) != 0 {
		t.Fatal("lists of the former zone")
	}
	if err := run.writeRegion(0, "CA"); err != nil {
		t.Fatal(err)
	}
	_ = run.Close()
	run = start("Europe/Brussels", "CA", false)
	if err := run.writeRegion(1, automatic); err != nil {
		t.Fatal(err)
	}
	_ = run.Close()
	// The version before reads a country it knows.
	if raw, _ := os.ReadFile(filepath.Join(data, optionsFile)); !strings.Contains(string(raw), `"region":"BE"`) {
		t.Fatal(string(raw))
	}
	_ = start("Europe/Brussels", "BE", true).Close()
	_ = start("Europe/Paris", "FR", true).Close()
	// The choice made with 0.15.2 stays.
	if err := os.WriteFile(filepath.Join(data, optionsFile), []byte(`{"format":1,"revision":4,"region":"BE"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = start("Europe/Paris", "BE", false).Close()
}

func TestListsAnswerStale(t *testing.T) {
	for name, change := range map[string]func(*testing.T, *running){
		"region": func(t *testing.T, run *running) {
			_, rev := run.region()
			if err := run.writeRegion(rev, "BE"); err != nil {
				t.Fatal(err)
			}
		},
		"key": func(t *testing.T, run *running) {
			_, rev := run.current()
			if err := run.writeKey(rev, &Key{Kind: "v3", Value: goodV3}); err != nil {
				t.Fatal(err)
			}
		},
		"key removed": func(t *testing.T, run *running) {
			_, rev := run.current()
			if err := run.writeKey(rev, nil); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			run, f, _ := startCinema(t)
			run.listsPass(context.Background(), time.Now())
			old := lists(run)[extension.ListInCinemas].Generation
			later := time.Now().Add(25 * time.Hour)
			afterAnswer = func() { afterAnswer = nil; change(t, run) }
			t.Cleanup(func() { afterAnswer = nil })
			run.listsPass(context.Background(), later)
			if got := lists(run); len(got) != 0 {
				t.Fatal("kept", len(got))
			}
			if _, err := os.Stat(filepath.Join(run.env.Data, listsFile)); !os.IsNotExist(err) {
				t.Fatal("written", err)
			}
			select {
			case <-run.wake:
			default:
				t.Fatal("the background work is not told")
			}
			before := f.calls.Load()
			run.listsPass(context.Background(), later)
			got := lists(run)
			if name == "key removed" {
				if len(got) != 0 || f.calls.Load() != before {
					t.Fatal("asked without a key")
				}
				return
			}
			if len(got) != 3 || got[extension.ListInCinemas].Generation == old {
				t.Fatal("not asked again", len(got))
			}
			if name == "region" && !strings.Contains(got[extension.ListInCinemas].Items[0].Title, "BE") {
				t.Fatal(got[extension.ListInCinemas].Items[0])
			}
		})
	}
}

func TestThemes(t *testing.T) {
	var d Details
	if err := json.Unmarshal([]byte(`{"id":7,"genres":[{"id":35,"name":"Autre langue"},{"id":27,"name":"Horreur"},{"id":18,"name":"Drame"}],
"keywords":{"keywords":[{"id":1,"name":"Christmas"},{"id":2,"name":"santa claus"},{"id":3,"name":"mall"}]},
"production_countries":[{"iso_3166_1":"FR","name":"France"}],"production_companies":[{"id":9,"name":"Studio"}],"belongs_to_collection":{"id":12,"name":"Saga"}}`), &d); err != nil {
		t.Fatal(err)
	}
	f := factsOf(&d)
	if !slices.Equal(f.Themes, []string{extension.ThemeComedy, extension.ThemeHorror, extension.ThemeChristmas}) || f.CollectionID != 12 || f.Countries[0].Code != "FR" || f.Studios[0].ID != 9 {
		t.Fatalf("%+v", f)
	}
	// Without keywords in the answer: only the genres.
	if got := themesOf([]named{{Name: "Comédie"}, {Name: "Romance"}}, nil); !slices.Equal(got, []string{extension.ThemeComedy, extension.ThemeRomance}) {
		t.Fatal(got)
	}
}

// The details and the summary of 0.15.1 (formats 5 and 1) are shown at once,
// then every film is renewed, once, with its keywords.
func TestFormerFormats(t *testing.T) {
	run, p, cat := startPeople(t)
	run.saveSummary()
	_ = run.Close()
	for _, id := range []int{101, 102, 103} {
		name := filepath.Join(run.env.Data, detailsDir, detailsName(id))
		saved, ok := run.readCache(detailsName(id))
		if !ok {
			t.Fatal(id)
		}
		saved.Format = 5
		saved.Details.Genres = []named{{Name: "Aventure"}}
		raw, _ := json.Marshal(saved)
		if err := os.WriteFile(name, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	name := filepath.Join(run.env.Data, summaryFile)
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	_ = json.Unmarshal(raw, &s)
	s["format"] = 1
	for _, f := range s["films"].(map[string]any) {
		f.(map[string]any)["genres"] = []string{"Aventure"}
	}
	raw, _ = json.Marshal(s)
	if err := os.WriteFile(name, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	before := p.calls.Load()
	next := restartPeople(t, run, cat)
	facts := next.Facts(context.Background(), extension.KindFilm)
	if len(facts) != 3 || !slices.Equal(facts["films/a"].Themes, []string{extension.ThemeAdventure}) || facts["films/a"].ID != "tmdb:101" || len(facts["films/a"].Actors) == 0 {
		t.Fatalf("%+v", facts)
	}
	has(t, element(t, next, "films/b"), "Alex Martin")
	if p.calls.Load() != before {
		t.Fatal("a page waits for TMDB")
	}
	// TMDB down: the former ones stay.
	p.down.Store(true)
	next.prefetchPass(context.Background())
	if len(next.Facts(context.Background(), extension.KindFilm)) != 3 {
		t.Fatal("lost")
	}
	p.down.Store(false)
	before = p.calls.Load()
	next.prefetchPass(context.Background())
	if n := p.calls.Load() - before; n != 3 {
		t.Fatal("renewed", n)
	}
	for _, id := range []int{101, 102, 103} {
		if saved, ok := next.readCache(detailsName(id)); !ok || saved.Format != cacheFormat {
			t.Fatal(id, saved.Format)
		}
	}
	if got := next.Facts(context.Background(), extension.KindFilm)["films/a"].Themes; len(got) != 0 {
		t.Fatal("not the renewed facts", got)
	}
	next.saveSummary()
	last := restartPeople(t, next, cat)
	last.prefetchPass(context.Background())
	if n := p.calls.Load() - before; n != 3 {
		t.Fatal("renewed again", n)
	}
}

// A film TMDB no longer has does not hold back the ones after it.
func TestPrefetchSkipsMissing(t *testing.T) {
	run, p, _ := startPeople(t)
	run.env.Services.(*services).add("z", "Retiré", 2000)
	run.films["films/z"] = filmState{ID: 50, Manual: true}
	run.credits = creditStore{}
	if err := os.RemoveAll(filepath.Join(run.env.Data, detailsDir)); err != nil {
		t.Fatal(err)
	}
	run.failed.Store(false)
	run.prefetchPass(context.Background())
	if run.failed.Load() || len(run.Facts(context.Background(), extension.KindFilm)) != 3 {
		t.Fatal("held back")
	}
	before := p.calls.Load()
	run.prefetchPass(context.Background())
	if p.calls.Load() != before {
		t.Fatal("asked again")
	}
}
