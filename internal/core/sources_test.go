package core

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// probe is an extension whose search and image are given by the test.
type probe struct {
	id     string
	search func(ctx context.Context, text string) ([]extension.Result, error)
	image  func(ctx context.Context, e extension.Entry) string
	items  []extension.Item
}

func (p probe) Manifest() extension.Manifest {
	return extension.Manifest{ID: p.id, Name: "Sonde " + p.id}
}

func (p probe) Start(env extension.Env) (extension.Running, error) {
	env.Catalog.Publish(p.items)
	switch {
	case p.search != nil && p.image != nil:
		return both{probeRun(p)}, nil
	case p.search != nil:
		return searchOnly{probeRun(p)}, nil
	case p.image != nil:
		return imageOnly{probeRun(p)}, nil
	}
	return probeRun(p), nil
}

type probeRun probe

func (probeRun) ServeHTTP(http.ResponseWriter, *http.Request) {}
func (probeRun) Sections() []extension.Section                { return nil }
func (probeRun) Close() error                                 { return nil }

type searchOnly struct{ probeRun }

func (s searchOnly) SearchName() string { return "Source " + s.id }
func (s searchOnly) Search(ctx context.Context, text string, limit int) ([]extension.Result, error) {
	return s.search(ctx, text)
}

type imageOnly struct{ probeRun }

func (s imageOnly) Image(ctx context.Context, e extension.Entry) string { return s.image(ctx, e) }

type both struct{ probeRun }

func (s both) SearchName() string { return "Source " + s.id }
func (s both) Search(ctx context.Context, text string, limit int) ([]extension.Result, error) {
	return s.search(ctx, text)
}
func (s both) Image(ctx context.Context, e extension.Entry) string { return s.image(ctx, e) }

func result(title string) []extension.Result {
	return []extension.Result{{Title: title, Kind: extension.KindFilm, Href: "/x/" + title}}
}

func open(t *testing.T, exts ...extension.Extension) *Extensions {
	t.Helper()
	e := OpenExtensions(t.TempDir(), nil, exts)
	for _, x := range exts {
		if err := e.Install(x.Manifest().ID, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(e.Close)
	return e
}

// Two sources answer at the same time: each result stays in its own slot.
// A source that ignores the end of its time is left behind at the deadline,
// and its late success is not kept. (Run under go test -race in the CI.)
func TestSearchSourcesConcurrent(t *testing.T) {
	release := make(chan struct{})
	var late atomic.Bool
	exts := open(t,
		probe{id: "un", search: func(context.Context, string) ([]extension.Result, error) { return result("un"), nil }},
		probe{id: "deux", search: func(context.Context, string) ([]extension.Result, error) { return result("deux"), nil }},
		probe{id: "lente", search: func(ctx context.Context, _ string) ([]extension.Result, error) {
			<-release // ignores ctx
			late.Store(true)
			return result("trop-tard"), nil
		}},
	)
	for range 20 {
		started := time.Now()
		res := exts.searchSources(context.Background(), map[string]bool{"un": true, "deux": true, "lente": true}, "x", 5, 30*time.Millisecond)
		if time.Since(started) > 2*time.Second {
			t.Fatal("waited for the slow source")
		}
		if len(res) != 3 || res[0].Source.ID != "un" || res[0].Results[0].Title != "un" || res[1].Results[0].Title != "deux" {
			t.Fatalf("%+v", res)
		}
		if res[2].Problem != "pas de réponse à temps" || res[2].Results != nil {
			t.Fatalf("%+v", res[2])
		}
	}
	close(release)
	// A source answering successfully after its time is not kept either.
	var calls atomic.Int32
	exts2 := open(t, probe{id: "tardive", search: func(ctx context.Context, _ string) ([]extension.Result, error) {
		calls.Add(1)
		<-ctx.Done()
		return result("apres"), nil
	}})
	res := exts2.searchSources(context.Background(), map[string]bool{"tardive": true}, "x", 5, 20*time.Millisecond)
	if len(res) != 1 || res[0].Results != nil || res[0].Problem == "" || calls.Load() != 1 {
		t.Fatalf("%+v", res)
	}
}

// Removing an extension that takes no part in a search does not wait for
// it; removing the source itself waits for its call before deleting its
// data.
func TestSearchHoldsOnlyItsSources(t *testing.T) {
	inCall := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	exts := open(t,
		probe{id: "source", search: func(ctx context.Context, _ string) ([]extension.Result, error) {
			once.Do(func() { close(inCall) })
			<-release
			return nil, nil
		}},
		probe{id: "autre"},
	)
	go exts.searchSources(context.Background(), map[string]bool{"source": true}, "x", 5, 10*time.Millisecond)
	<-inCall
	done := make(chan error)
	go func() { done <- exts.Remove("autre") }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the removal of another extension waited for the search")
	}
	go func() { done <- exts.Remove("source") }()
	select {
	case <-done:
		t.Fatal("the source was removed during its call")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// Illustrators are asked in turn until one has an image; the context of the
// request reaches them.
func TestImageAsksEachIllustrator(t *testing.T) {
	var sawCtx atomic.Bool
	type key struct{}
	exts := open(t,
		probe{id: "rayon", items: films(extension.Item{ID: "a", Title: "Film"})},
		probe{id: "premier", image: func(context.Context, extension.Entry) string { return "" }},
		probe{id: "second", image: func(ctx context.Context, e extension.Entry) string {
			sawCtx.Store(ctx.Value(key{}) == "ici")
			return "/x/second/" + e.ID + ".jpg"
		}},
	)
	ctx := context.WithValue(context.Background(), key{}, "ici")
	if img := exts.Image(ctx, "rayon/a"); img != "/x/second/a.jpg" || !sawCtx.Load() {
		t.Fatal(img, sawCtx.Load())
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if img := exts.Image(cancelled, "rayon/a"); img != "" {
		t.Fatal(img)
	}
}

// An illustrator is held only during its own call: removing one not being
// asked does not wait, removing the one being asked waits for its answer.
func TestImageHoldsOnlyTheIllustratorAsked(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var secondCalled atomic.Bool
	exts := open(t,
		probe{id: "rayon", items: films(extension.Item{ID: "a", Title: "Orbite"})},
		probe{id: "premier", image: func(context.Context, extension.Entry) string {
			close(started)
			<-release
			return "/affiche"
		}},
		probe{id: "second", image: func(context.Context, extension.Entry) string { secondCalled.Store(true); return "/autre" }},
	)
	got := make(chan string, 1)
	go func() { got <- exts.Image(context.Background(), "rayon/a") }()
	<-started
	done := make(chan error, 1)
	go func() { done <- exts.Remove("second") }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("the removal of an illustrator not asked waited for the first one")
	}
	go func() { done <- exts.Remove("premier") }()
	select {
	case <-done:
		t.Fatal("the illustrator was removed during its call")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if img := <-got; img != "" {
		t.Fatal("answer kept from an illustrator removed during its call:", img)
	}
	if secondCalled.Load() {
		t.Fatal("removed illustrator asked")
	}
}

// The version of an entry stays while the entry stays in the index, even if
// republished; an entry that leaves and comes back identical, including by
// a reinstallation, gets another one.
func TestEntryVersionFollowsPresence(t *testing.T) {
	var kept extension.Catalog
	item := extension.Item{ID: "a", Title: "Orbite"}
	exts := open(t, shelf{id: "rayon", items: films(item), kept: &kept})
	first, _ := exts.Entry("rayon/a")
	kept.Publish(films(item, extension.Item{ID: "b", Title: "Autre"}))
	if e, _ := exts.Entry("rayon/a"); e.Version != first.Version {
		t.Fatal("version changed by an identical republication")
	}
	kept.Publish(films(extension.Item{ID: "b", Title: "Autre"}))
	kept.Publish(films(item))
	back, _ := exts.Entry("rayon/a")
	if back.Version == first.Version {
		t.Fatal("same version after leaving the index")
	}
	if err := exts.CommitEntry(first.Ref, first.Version, func() error { t.Fatal("old version committed"); return nil }); err != extension.ErrEntryChanged {
		t.Fatal(err)
	}
	if err := exts.CommitEntry(back.Ref, back.Version, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}

// Removing and reinstalling the extension makes the entries new as well;
// an entry read afterwards is committed.
func TestEntryAcrossInstallations(t *testing.T) {
	exts := open(t, probe{id: "films", items: []extension.Item{{ID: "a", Kind: "film", Title: "Orbite"}}})
	first, _ := exts.Entry("films/a")
	if err := exts.Remove("films"); err != nil {
		t.Fatal(err)
	}
	if err := exts.Install("films", time.Now()); err != nil {
		t.Fatal(err)
	}
	called := false
	if err := exts.CommitEntry(first.Ref, first.Version, func() error { called = true; return nil }); err != extension.ErrEntryChanged || called {
		t.Fatal("old version accepted after removal and reinstallation", err)
	}
	fresh, ok := exts.Entry("films/a")
	if !ok || fresh.Version == first.Version {
		t.Fatal(fresh, ok)
	}
	if err := exts.CommitEntry(fresh.Ref, fresh.Version, func() error { called = true; return nil }); err != nil || !called {
		t.Fatal(err, called)
	}
}

// An entry is committed only at the version read, and the index waits for
// the commit.
func TestCommitEntry(t *testing.T) {
	var kept extension.Catalog
	exts := open(t, shelf{id: "rayon", items: films(extension.Item{ID: "a", Title: "Film"}), kept: &kept})
	e, _ := exts.Entry("rayon/a")
	entered, release := make(chan struct{}), make(chan struct{})
	committed := make(chan error)
	go func() {
		committed <- exts.CommitEntry(e.Ref, e.Version, func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	published := make(chan struct{})
	go func() {
		kept.Publish(films(extension.Item{ID: "a", Title: "Autre"}))
		close(published)
	}()
	select {
	case <-published:
		t.Fatal("the index changed during the commit")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-committed; err != nil {
		t.Fatal(err)
	}
	<-published
	if err := exts.CommitEntry(e.Ref, e.Version, func() error { return nil }); err != extension.ErrEntryChanged {
		t.Fatal(err)
	}
	if e2, _ := exts.Entry("rayon/a"); e2.Version == e.Version {
		t.Fatal("same version after a change")
	}
}
