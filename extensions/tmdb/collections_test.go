package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaune/internal/extension"
)

const saga12 = `{"id":12,"name":"Saga d'essai","original_name":"Test Saga","overview":"Une description.","poster_path":"/saga.jpg","backdrop_path":"/saga-fond.jpg",
"parts":[{"id":42,"title":"Film d'essai","release_date":"2026-03-04","poster_path":"/affiche.jpg","media_type":"movie"},
{"id":43,"name":"Suite d'essai","original_name":"Test Sequel","release_date":"2028-01-01","poster_path":null},
{"id":50,"title":"Ma suite","release_date":""},
{"id":42,"title":"Film d'essai"},
{"id":60,"title":"Une série","media_type":"tv"}]}`

func sagaRun(t *testing.T, data string, lib *services, sagas map[string]string) (*running, *fakeTMDB) {
	t.Helper()
	f := newFake(t)
	f.sagas = sagas
	run := start(t, f, data, lib)
	setTestKey(t, run, goodV3)
	run.resolvePass(context.Background())
	run.prefetchPass(context.Background())
	return run, f
}

func setTestKey(t *testing.T, run *running, key string) {
	t.Helper()
	k, err := ParseKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := run.writeKey(run.session().rev, &k); err != nil {
		t.Fatal(err)
	}
}

func oneSaga(run *running) (extension.Collection, bool) {
	return run.Collection(context.Background(), extension.KindFilm, "tmdb:12")
}

func TestSagas(t *testing.T) {
	data, lib := t.TempDir(), &services{}
	lib.add("a", "Film d'essai", 2026)
	run, f := sagaRun(t, data, lib, map[string]string{"12": saga12})
	if _, ok := oneSaga(run); ok || f.collections.Load() != 0 {
		t.Fatal("the page waited for TMDB")
	}
	for range 3 {
		run.sagasPass(context.Background(), false)
	}
	if n := f.collections.Load(); n != 1 {
		t.Fatalf("%d calls", n)
	}
	lib.add("z", "Ma suite", 2028) // not matched yet
	c, ok := oneSaga(run)
	if !ok || c.Title != "Saga d'essai" || c.Overview != "Une description." || c.Image != "/x/tmdb/affiche/w342/saga.jpg" || c.Backdrop != "/x/tmdb/affiche/w780/saga-fond.jpg" || !c.Complete || len(c.Items) != 3 {
		t.Fatalf("%+v", c)
	}
	if a := c.Items[0]; a.ID != "tmdb:42" || a.Local != "/x/films/fiche/a" || a.Href != "/x/films/externe/42" || a.Unsure {
		t.Fatalf("%+v", a)
	}
	if b := c.Items[1]; b.Title != "Suite d'essai" || b.Released != "2028-01-01" || b.Local != "" || b.Unsure {
		t.Fatalf("%+v", b)
	}
	if d := c.Items[2]; d.Released != "" || d.Local != "" || !d.Unsure {
		t.Fatalf("%+v", d)
	}
	if s := run.Collections(context.Background(), extension.KindFilm, []string{"tmdb:12", "tmdb:012", "autre:12", "tmdb:0"}); len(s) != 1 || s["tmdb:12"].Overview != "" {
		t.Fatalf("%+v", s)
	}
	// Kept on the disk: nothing is asked again after a restart, nor without
	// a key.
	_ = run.Close()
	again := start(t, f, data, lib)
	again.sagasPass(context.Background(), false)
	if c, ok := oneSaga(again); !ok || c.Overview == "" || f.collections.Load() != 1 {
		t.Fatalf("%+v %d", c, f.collections.Load())
	}
}

// Never a call for a saga that is hidden, turned off or without a key; it
// comes back at once with what was kept.
func TestSagasNotWanted(t *testing.T) {
	ctx, lib := context.Background(), &services{}
	lib.add("a", "Film d'essai", 2026)
	run, f := sagaRun(t, t.TempDir(), lib, map[string]string{"12": saga12})
	for _, id := range []string{"tmdb:12", "*"} {
		lib.hide(id, true)
		oneSaga(run)
		run.sagasPass(ctx, false)
		run.sagasPass(ctx, true)
		if _, body, _ := do(t, run, "GET", "/films/fiche?element=films/a", nil); strings.Contains(body, "Saga d") {
			t.Fatal("named on the page of the film", body)
		}
		lib.hide(id, false)
	}
	if n := f.collections.Load(); n != 0 {
		t.Fatalf("%d calls", n)
	}
	run.sagasPass(ctx, false)
	_, body, _ := do(t, run, "GET", "/films/fiche?element=films/a", nil)
	has(t, body, `Collection : <a href="/x/films/collections/auto/tmdb:12">Saga d&#39;essai</a>`)
	// Old, but hidden: not asked. Shown again: there at once, then renewed.
	old := func() {
		run.sagas.mu.Lock()
		g := run.sagas.known[12]
		g.Fetched = time.Now().Add(-foundTTL)
		run.sagas.known[12] = g
		run.sagas.mu.Unlock()
	}
	old()
	lib.hide("tmdb:12", true)
	run.sagasPass(ctx, false)
	if n := f.collections.Load(); n != 1 {
		t.Fatalf("%d calls", n)
	}
	lib.hide("tmdb:12", false)
	if _, ok := oneSaga(run); !ok {
		t.Fatal("forgotten")
	}
	run.sagasPass(ctx, false)
	if n := f.collections.Load(); n != 2 {
		t.Fatalf("%d calls", n)
	}
}

// Hidden between two calls of one pass: the next one is not made.
func TestSagaHiddenDuringPass(t *testing.T) {
	lib := &services{}
	lib.add("a", "Film d'essai", 2026)
	lib.add("b", "Ma suite", 2028)
	run, f := sagaRun(t, t.TempDir(), lib, map[string]string{"12": saga12, "13": strings.Replace(saga12, `"id":12`, `"id":13`, 1)})
	run.credits.mu.Lock()
	facts := run.credits.facts[43]
	facts.CollectionID, facts.Collection = 13, "Autre saga"
	run.credits.facts[43] = facts
	run.credits.mu.Unlock()
	f.mu.Lock()
	f.hold, f.seen = make(chan struct{}), make(chan struct{})
	hold, seen := f.hold, f.seen
	f.mu.Unlock()
	done := make(chan struct{})
	go func() { run.sagasPass(context.Background(), false); close(done) }()
	<-seen
	f.mu.Lock()
	f.hold = nil
	f.mu.Unlock()
	lib.hide("*", true)
	close(hold)
	<-done
	if n := f.collections.Load(); n != 1 {
		t.Fatalf("%d calls", n)
	}
	// The answer already asked is kept.
	if _, ok := oneSaga(run); !ok {
		t.Fatal("answer lost")
	}
}

// Hidden while the call waits for its turn: nothing is sent, nothing is lost
// and nothing is put off.
func TestSagaHiddenInQueue(t *testing.T) {
	for _, id := range []string{"tmdb:12", "*"} {
		t.Run(id, func(t *testing.T) {
			data, lib := t.TempDir(), &services{}
			lib.add("a", "Film d'essai", 2026)
			run, f := sagaRun(t, data, lib, map[string]string{"12": saga12})
			run.sagasPass(context.Background(), false)
			if f.collections.Load() != 1 {
				t.Fatal("not asked")
			}
			file := filepath.Join(data, sagasDir, sagaName(12))
			before, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			run.sagas.mu.Lock()
			g := run.sagas.known[12]
			g.Fetched = time.Now().Add(-foundTTL)
			run.sagas.known[12] = g
			run.sagas.mu.Unlock()

			turn := time.Now().Add(700 * time.Millisecond)
			run.client.mu.Lock()
			run.client.last = turn
			run.client.mu.Unlock()
			done := make(chan struct{})
			go func() { run.sagasPass(context.Background(), false); close(done) }()
			for queued := false; !queued; time.Sleep(time.Millisecond) {
				run.client.mu.Lock()
				queued = run.client.last.After(turn)
				run.client.mu.Unlock()
				if time.Now().After(turn) {
					t.Fatal("not queued")
				}
			}
			lib.hide(id, true)
			<-done
			if n := f.collections.Load(); n != 1 {
				t.Fatalf("%d calls", n)
			}
			after, _ := os.ReadFile(file)
			if string(after) != string(before) || run.sagas.failures != 0 || len(run.sagas.failed)+len(run.sagas.later) != 0 || !run.sagas.next.IsZero() {
				t.Fatal("counted as a failure")
			}
			lib.hide(id, false)
			if _, ok := oneSaga(run); !ok {
				t.Fatal("forgotten")
			}
			run.sagasPass(context.Background(), false)
			if n := f.collections.Load(); n != 2 {
				t.Fatalf("%d calls once shown again", n)
			}
		})
	}
}

// A file searched without result keeps its place in doubt, and is still
// matched to nothing.
func TestSagaUnsureAfterEmptySearch(t *testing.T) {
	lib := &services{}
	lib.add("a", "Film d'essai", 2026)
	run, f := sagaRun(t, t.TempDir(), lib, map[string]string{"12": strings.ReplaceAll(saga12, "2028-01-01", "2020-01-01")})
	run.sagasPass(context.Background(), false)
	lib.add("z", "Suite d'essai", 2020)
	for _, when := range []string{"before", "after"} {
		c, ok := oneSaga(run)
		if !ok || !c.Items[1].Unsure || c.Items[1].InLibrary || c.Items[1].Local != "" {
			t.Fatalf("%s the search: %+v", when, c.Items)
		}
		n := f.searches.Load()
		run.resolvePass(context.Background())
		if when == "before" && f.searches.Load() == n {
			t.Fatal("not searched")
		}
	}
	// Elsewhere it stays apart, as before.
	byID, loose := run.library()
	if len(byID) != 1 || len(loose) != 0 {
		t.Fatal(byID, loose)
	}
}

func TestSagaKeyChangedMeanwhile(t *testing.T) {
	data, lib := t.TempDir(), &services{}
	lib.add("a", "Film d'essai", 2026)
	run, f := sagaRun(t, data, lib, map[string]string{"12": saga12})
	f.mu.Lock()
	f.hold, f.seen = make(chan struct{}), make(chan struct{})
	hold, seen := f.hold, f.seen
	f.mu.Unlock()
	done := make(chan struct{})
	go func() { run.sagasPass(context.Background(), false); close(done) }()
	<-seen
	f.mu.Lock()
	f.hold = nil
	f.mu.Unlock()
	setTestKey(t, run, goodToken)
	close(hold)
	<-done
	if _, err := os.Stat(filepath.Join(data, sagasDir, sagaName(12))); err == nil {
		t.Fatal("an answer to the old key was kept")
	}
	run.sagasPass(context.Background(), false)
	if _, ok := oneSaga(run); !ok || f.collections.Load() != 2 {
		t.Fatal("not asked with the new key")
	}
}

func TestSagaAnswers(t *testing.T) {
	long := make([]string, maxSagaFilms+5)
	for i := range long {
		long[i] = fmt.Sprintf(`{"id":%d,"title":"Film %d"}`, i+1, i)
	}
	for name, c := range map[string]struct {
		body     string
		known    bool // shown
		films    int
		complete bool
		again    bool // asked again by the next pass
	}{
		"panne":        {body: ""},
		"vide":         {body: `{}`},
		"nul":          {body: `null`},
		"sans films":   {body: `{"id":12,"name":"S","parts":[]}`},
		"films nuls":   {body: `{"id":12,"name":"S","parts":null}`},
		"autre saga":   {body: strings.Replace(saga12, `"id":12`, `"id":14`, 1)},
		"sans titre":   {body: `{"id":12,"name":null,"parts":[{"id":1,"title":"A"}]}`},
		"champs nuls":  {body: `{"id":12,"name":"","original_name":"S","overview":null,"poster_path":null,"backdrop_path":"/../x.jpg","parts":[{"id":1,"title":null,"original_title":"A","release_date":null},{"id":2,"title":"B","release_date":"2026-02-30"}]}`, known: true, films: 2, complete: true},
		"un film faux": {body: `{"id":12,"name":"S","parts":[{"id":1,"title":"A"},{"id":0,"title":"B"},{"id":3}]}`, known: true, films: 1},
		"trop":         {body: `{"id":12,"name":"S","parts":[` + strings.Join(long, ",") + `]}`, known: true, films: maxSagaFilms},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lib := &services{}
			lib.add("a", "Film d'essai", 2026)
			run, f := sagaRun(t, t.TempDir(), lib, map[string]string{"12": c.body})
			calls := f.collections.Load()
			run.sagasPass(context.Background(), false)
			run.sagasPass(context.Background(), false)
			if n := f.collections.Load() - calls; n < 1 || n > 3 { // the client may try a failure again
				t.Fatalf("%d calls", n)
			}
			g, ok := oneSaga(run)
			if ok != c.known || len(g.Items) != c.films || g.Complete != c.complete || g.Backdrop != "" {
				t.Fatalf("%v %+v", ok, g)
			}
			for _, it := range g.Items {
				if it.Released != "" {
					t.Fatalf("%+v", it)
				}
			}
		})
	}
	// Unknown to TMDB: kept too, not asked at each pass.
	lib := &services{}
	lib.add("a", "Film d'essai", 2026)
	run, f := sagaRun(t, t.TempDir(), lib, nil)
	run.sagasPass(context.Background(), false)
	run.sagasPass(context.Background(), false)
	if _, ok := oneSaga(run); ok || f.collections.Load() != 1 {
		t.Fatal(ok, f.collections.Load())
	}
	// The film keeps its collection from its details.
	if x := run.Facts(context.Background(), extension.KindFilm)["films/a"]; x.CollectionID != "tmdb:12" || x.Collection != "Saga d'essai" {
		t.Fatalf("%+v", x)
	}
}

// A file that cannot be trusted is as one not there.
func TestSagaFiles(t *testing.T) {
	good := savedSaga{Format: sagaFormat, Fetched: time.Now(), ID: 12, Title: "S", Complete: true, Films: []Suggestion{{ID: 42, Title: "A"}}}
	write := func(change func(*savedSaga)) string {
		g := good
		g.Films = append([]Suggestion(nil), good.Films...)
		change(&g)
		raw, _ := json.Marshal(g)
		return string(raw)
	}
	for name, c := range map[string]struct {
		raw string
		ok  bool
	}{
		"bon":      {write(func(*savedSaga) {}), true},
		"coupe":    {`{"format":1,"id":12,`, false},
		"format":   {write(func(g *savedSaga) { g.Format = 2 }), false},
		"autre":    {write(func(g *savedSaga) { g.ID = 13 }), false},
		"sans nom": {write(func(g *savedSaga) { g.Title = " " }), false},
		"image":    {write(func(g *savedSaga) { g.Poster, g.Films[0].PosterPath = "/../cle.json", "/../cle.json" }), true},
	} {
		data := t.TempDir()
		if err := os.MkdirAll(filepath.Join(data, sagasDir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data, sagasDir, "c12.json"), []byte(c.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		run := start(t, newFake(t), data, &services{})
		g, ok := oneSaga(run)
		if ok != c.ok || g.Image != "" || (ok && g.Items[0].Image != "") {
			t.Fatalf("%s: %v %+v", name, ok, g)
		}
	}
}

// One call for each saga of the library, then none.
func TestSagasOneCallEach(t *testing.T) {
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	const n = 40
	lib, sagas := &services{}, map[string]string{}
	run := start(t, newFake(t), t.TempDir(), lib)
	f := newFake(t)
	run.client.api = f.URL
	setTestKey(t, run, goodV3)
	now := time.Now()
	for i := 1; i <= n; i++ {
		for k := range 2 { // two films of each
			ref := fmt.Sprintf("f%d-%d", i, k)
			lib.add(ref, ref, 2000)
			run.fmu.Lock()
			run.films["films/"+ref] = filmState{ID: i*10 + k, Title: ref, Year: 2000, Checked: now}
			run.fmu.Unlock()
			run.credits.mu.Lock()
			if run.credits.facts == nil {
				run.credits.facts = map[int]filmFacts{}
			}
			run.credits.facts[i*10+k] = filmFacts{Collection: "Saga", CollectionID: i}
			run.credits.mu.Unlock()
		}
		sagas[fmt.Sprint(i)] = fmt.Sprintf(`{"id":%d,"name":"Saga %d","parts":[{"id":%d,"title":"A"}]}`, i, i, i*10)
	}
	f.mu.Lock()
	f.sagas = sagas
	f.mu.Unlock()
	// The one whose page was opened goes first.
	run.Collection(context.Background(), extension.KindFilm, "tmdb:33")
	run.sagasPass(context.Background(), true)
	if _, ok := run.Collection(context.Background(), extension.KindFilm, "tmdb:33"); !ok || f.collections.Load() != 1 {
		t.Fatal("the saga opened did not go first", f.collections.Load())
	}
	for range 3 {
		run.sagasPass(context.Background(), false)
	}
	if c := f.collections.Load(); c != n {
		t.Fatalf("%d calls for %d sagas", c, n)
	}
}
