package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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
	ill   atomic.Bool // answers something else than JSON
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
		fmt.Fprintf(w, `{"page":%s,"total_pages":9,"results":[%s]}`, page, strings.Join(films, ","))
	}))
	t.Cleanup(f.Close)
	lib := &services{}
	run := cinemaRun(t, f, t.TempDir(), lib)
	setKey(t, run, goodToken)
	return run, f, lib
}

func cinemaRun(t *testing.T, f *cinemaTMDB, data string, lib *services) *running {
	t.Helper()
	ext := tmdb{newClient: func() *client {
		c := newClient()
		c.api, c.images = f.URL, f.URL
		return c
	}}
	run, err := ext.Start(extension.Env{Data: data, Log: log.New(io.Discard, "", 0), Services: lib, Catalog: &catalog{}})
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
	if it := in.Items[1]; !it.InLibrary || it.Href != "/x/films/fiche/a" || it.Title != "Mon titre" || in.Items[2].ID != "tmdb:1003" {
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
	// Same country: nothing changes, the lists stay.
	if send(url.Values{"revision": {"0"}, "region": {"FR"}}) != http.StatusSeeOther || len(lists(run)) != 3 || regionRevision(t, run) != "0" {
		t.Fatal("same country")
	}
	if send(url.Values{"revision": {"0"}, "region": {"BE"}}) != http.StatusSeeOther {
		t.Fatal("refused")
	}
	if len(lists(run)) != 0 {
		t.Fatal("lists of the former country")
	}
	if _, err := os.Stat(filepath.Join(run.env.Data, listsFile)); !os.IsNotExist(err) {
		t.Fatal("file of the former country", err)
	}
	if send(url.Values{"revision": {"0"}, "region": {"CH"}}) != http.StatusConflict {
		t.Fatal("stale form accepted")
	}
	_, body, _ := do(t, run, "GET", "/", nil)
	if !strings.Contains(body, `<option value="BE" selected>Belgique</option>`) || strings.Count(body, " selected>") != 1 {
		t.Fatal(body)
	}
	if key, _ := run.current(); key == nil {
		t.Fatal("key lost")
	}
	if _, _, h := do(t, run, "POST", "/region", url.Values{"revision": {"1"}, "region": {"CH"}}); h.Get("Location") != "./?etat=region" {
		t.Fatal(h)
	}
	_, rev := run.current()
	if err := run.writeKey(rev, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, h := do(t, run, "POST", "/region", url.Values{"revision": {"2"}, "region": {"BE"}}); h.Get("Location") != "./?etat=region-sans-cle" {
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
