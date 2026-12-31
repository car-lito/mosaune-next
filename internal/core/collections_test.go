package core

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// owner owns the films, and hides one collection; collector knows some.
type owner struct{ shelf }
type ownerRun struct{ shelfRun }

func (s owner) Start(env extension.Env) (extension.Running, error) {
	run, err := s.shelf.Start(env)
	if err != nil {
		return nil, err
	}
	return ownerRun{run.(shelfRun)}, nil
}

func (ownerRun) CollectionWanted(kind, id string) bool {
	return kind == extension.KindFilm && id != "source:2"
}

func (ownerRun) CollectionTitle(kind, id string) string {
	if id == "source:1" {
		return " Titre\nchoisi "
	}
	return ""
}

func (collectorRun) CollectionPictures(_ context.Context, _, id string) (extension.CollectionPictures, error) {
	if id == "source:3" {
		return extension.CollectionPictures{}, errors.New("panne")
	}
	p := func(name, image string) extension.CollectionPicture {
		return extension.CollectionPicture{Name: name, Image: image, Label: "L\n1"}
	}
	return extension.CollectionPictures{Posters: []extension.CollectionPicture{p("a", "/x/source/a.jpg"), p("a", "/x/source/b.jpg"), p("", "/x/source/c.jpg"), p("d", "https://ailleurs.test/d.jpg"), p("e\n", "/x/source/e.jpg"), p(strings.Repeat("f", 101), "/x/source/f.jpg")}, Note: "Une\nnote"}, nil
}

func (collectorRun) CollectionPicture(_, id, name string, wide bool) string {
	if wide {
		return "//ailleurs.test/" + name
	}
	return "/x/source/" + name
}

type collector struct {
	shelf
	during func() // while the source answers
}
type collectorRun struct {
	shelfRun
	during func()
}

func (s collector) Start(extension.Env) (extension.Running, error) {
	return collectorRun{shelfRun(s.shelf), s.during}, nil
}

var here = "/x/films/" + shelfItems[0].Path

func (r collectorRun) saga() extension.Collection {
	return extension.Collection{Title: " Saga\n", Overview: "Un.\n\n\u2028Deux.", Image: "https://ailleurs.test/a.jpg", Backdrop: "/x/source/fond.jpg", Complete: true,
		Items: []extension.CollectionItem{
			{Result: extension.Result{ID: "source:1", Title: "Là", Kind: extension.KindFilm, Href: "/x/films/externe/1", Local: here}, Unsure: true},
			{Result: extension.Result{ID: "autre:2", Title: "Absent", Kind: extension.KindFilm, Href: "/x/films/externe/2", InLibrary: true, Released: "2026-02-30"}},
			{Result: extension.Result{ID: "source:3", Title: "Parti", Kind: extension.KindFilm, Href: "/x/films/externe/3", Local: "/x/films/parti"}, Unsure: true},
		}}
}

func (r collectorRun) Collections(_ context.Context, _ string, ids []string) map[string]extension.Collection {
	if r.during != nil {
		r.during()
	}
	out := map[string]extension.Collection{"source:99": r.saga()} // not asked
	for _, id := range ids {
		if !strings.HasPrefix(id, "source:") {
			panic("asked for the collection of another source: " + id)
		}
		c := r.saga()
		if id == "source:3" {
			c.Title = "\n"
		}
		out[id] = c
	}
	return out
}

func (r collectorRun) Collection(_ context.Context, _, id string) (extension.Collection, bool) {
	c := r.saga()
	c.Items = append(c.Items, extension.CollectionItem{Result: extension.Result{Title: "Ailleurs", Kind: extension.KindFilm, Href: "javascript:alert(1)"}})
	return c, id == "source:1"
}

func TestCollections(t *testing.T) {
	ctx := context.Background()
	var e *Extensions
	// The source asks the owner while it answers, as its background pass does.
	src := collector{shelf{id: "source"}, func() { e.CollectionWanted(extension.KindFilm, "source:1") }}
	e = OpenExtensions(t.TempDir(), nil, []extension.Extension{owner{shelf{id: "films", items: shelfItems}}, src})
	defer e.Close()
	if e.CollectionWanted(extension.KindFilm, "source:1") {
		t.Fatal("wanted without an owner")
	}
	for _, id := range []string{"films", "source"} {
		if err := e.Install(id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if !e.CollectionWanted(extension.KindFilm, "source:1") || e.CollectionWanted(extension.KindFilm, "source:2") || e.CollectionWanted("musique", "source:1") {
		t.Fatal("the owner decides")
	}
	got := e.Collections(ctx, extension.KindFilm, []string{"source:1", "source:3", "autre:1", "1"})
	c, ok := got["source:1"]
	if len(got) != 1 || !ok || c.Title != "Saga" || c.Overview != "" || c.Backdrop != "" || c.Image != "" || !c.Complete || len(c.Items) != 3 {
		t.Fatalf("%+v", got)
	}
	if a := c.Items[0]; !a.InLibrary || a.Local != here || a.Unsure {
		t.Fatalf("%+v", a)
	}
	if b := c.Items[1]; b.ID != "" || b.InLibrary || b.Released != "" {
		t.Fatalf("%+v", b)
	}
	if d := c.Items[2]; d.InLibrary || d.Local != "" || !d.Unsure {
		t.Fatalf("%+v", d)
	}
	// An item refused: no total can be said.
	if c, ok = e.Collection(ctx, extension.KindFilm, "source:1"); !ok || c.Overview != "Un.\nDeux." || c.Backdrop != "/x/source/fond.jpg" || c.Complete || len(c.Items) != 3 {
		t.Fatalf("%+v %v", c, ok)
	}
	for _, id := range []string{"source:4", "autre:1", ""} {
		if _, ok := e.Collection(ctx, extension.KindFilm, id); ok {
			t.Fatal(id)
		}
	}
	if got["source:1"].Source != "Rayon source" {
		t.Fatalf("source %q", got["source:1"].Source)
	}
	if s := e.CollectionTitle(extension.KindFilm, "source:1"); s != "Titre choisi" || e.CollectionTitle(extension.KindFilm, "source:2") != "" {
		t.Fatal(s)
	}
	p, err := e.CollectionPictures(ctx, extension.KindFilm, "source:1")
	if err != nil || len(p.Posters) != 1 || p.Posters[0] != (extension.CollectionPicture{Name: "a", Image: "/x/source/a.jpg", Label: "L 1"}) || p.Note != "Une note" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := e.CollectionPictures(ctx, extension.KindFilm, "source:3"); err == nil || err.Error() != "panne" {
		t.Fatal(err)
	}
	if _, err := e.CollectionPictures(ctx, extension.KindFilm, "autre:1"); err != extension.ErrNoPictures {
		t.Fatal(err)
	}
	if a, b, c := e.CollectionPicture(extension.KindFilm, "source:1", "z.jpg", false), e.CollectionPicture(extension.KindFilm, "source:1", "z.jpg", true), e.CollectionPicture(extension.KindFilm, "autre:1", "z.jpg", false); a != "/x/source/z.jpg" || b != "" || c != "" {
		t.Fatal(a, b, c)
	}
	if err := e.Remove("films"); err != nil {
		t.Fatal(err)
	}
	if e.CollectionWanted(extension.KindFilm, "source:1") {
		t.Fatal("wanted by a removed owner")
	}
	if err := e.Remove("source"); err != nil {
		t.Fatal(err)
	}
	if len(e.Collections(ctx, extension.KindFilm, []string{"source:1"})) != 0 {
		t.Fatal("collections of a removed source")
	}
	if _, err := e.CollectionPictures(ctx, extension.KindFilm, "source:1"); err != extension.ErrNoPictures || e.CollectionPicture(extension.KindFilm, "source:1", "z.jpg", false) != "" || e.CollectionTitle(extension.KindFilm, "source:1") != "" {
		t.Fatal("pictures or title of removed extensions", err)
	}
}

// Removing the source or the owner while the source asks the owner: neither
// waits for the other for ever.
func TestCollectionsRemovedMeanwhile(t *testing.T) {
	for _, first := range []string{"films", "source"} {
		inside, release := make(chan struct{}), make(chan struct{})
		var e *Extensions
		src := collector{shelf{id: "source"}, func() {
			close(inside)
			<-release
			e.CollectionWanted(extension.KindFilm, "source:1")
		}}
		e = OpenExtensions(t.TempDir(), nil, []extension.Extension{owner{shelf{id: "films", items: shelfItems}}, src})
		for _, id := range []string{"films", "source"} {
			if err := e.Install(id, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		done := make(chan struct{}, 2)
		go func() {
			e.Collections(context.Background(), extension.KindFilm, []string{"source:1"})
			done <- struct{}{}
		}()
		<-inside
		go func() {
			_ = e.Remove(first)
			done <- struct{}{}
		}()
		time.Sleep(20 * time.Millisecond) // the removal has begun
		close(release)
		for range 2 {
			select {
			case <-done:
			case <-time.After(20 * time.Second):
				t.Fatal("blocked while removing ", first)
			}
		}
		e.Close()
	}
}
