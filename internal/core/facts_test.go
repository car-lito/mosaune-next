package core

import (
	"context"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// informed is a details source: what it says of items it does not own is
// checked by the kernel.
type informed struct{ shelf }

func (s informed) Start(env extension.Env) (extension.Running, error) {
	return informedRun{shelfRun(s.shelf)}, nil
}

type informedRun struct{ shelfRun }

func (informedRun) Facts(_ context.Context, kind string) map[string]extension.Facts {
	return map[string]extension.Facts{
		"films/" + shelfItems[0].ID: {ID: "tmdb:9", Minutes: 90},
		"films/inconnu":             {Minutes: 1},
	}
}

func (informedRun) Suggest(context.Context, string, int) []extension.Result {
	return []extension.Result{
		{Title: "Présent", Kind: extension.KindFilm, Href: "/x/films/" + shelfItems[0].Path},
		{Title: "Ailleurs", Kind: extension.KindFilm, Href: "https://exemple.test/"},
		{Title: "Autre type", Kind: "musique", Href: "/x/films/externe/2"},
		{ID: "source:1", Title: "Absent", Kind: extension.KindFilm, Href: "/x/films/externe/1", InLibrary: true, Released: "2026-02-30"},
		{Title: "De trop", Kind: extension.KindFilm, Href: "/x/films/externe/3"},
	}
}

func (informedRun) Lists(context.Context, string) []extension.List {
	return []extension.List{
		{ID: "a venir", Items: []extension.Result{{Title: "Nom refusé", Kind: extension.KindFilm, Href: "/x/films/externe/1"}}},
		{ID: extension.ListUpcoming, Region: "fr", Generation: "3", Items: []extension.Result{
			{ID: "source:1", Title: "Présent", Kind: extension.KindFilm, Href: "/x/films/" + shelfItems[0].Path, Released: "2026-02-28"},
			{ID: "autre:2", Title: "Faux présent", Kind: extension.KindFilm, Href: "/x/films/externe/2", InLibrary: true},
			{Title: "Ailleurs", Kind: extension.KindFilm, Href: "javascript:alert(1)"},
			{ID: "source:4", Title: "Là", Kind: extension.KindFilm, Href: "/x/films/externe/4", Local: "/x/films/" + shelfItems[0].Path},
			{ID: "source:5", Title: "Parti", Kind: extension.KindFilm, Href: "/x/films/externe/5", Local: "/x/films/disparu", InLibrary: true},
			{Title: "Autre type", Kind: "musique", Href: "/x/films/externe/3"},
		}},
		{ID: extension.ListUpcoming, Region: "FR"},
	}
}

// foreign names things with the identifiers of another source.
type foreign struct{ shelf }
type foreignRun struct{ informedRun }

var foreignFacts = extension.Facts{ID: "tmdb:9", CollectionID: "tmdb:10", Collection: "Saga",
	Countries: []extension.Named{{ID: "FR", Name: "France"}},
	Studios:   []extension.Named{{ID: "tmdb:11", Name: "Premier"}, {ID: "source:12", Name: "Second"}, {ID: "13", Name: "Troisième"}},
	Actors:    []extension.Named{{ID: "/x/films/personne/1", Name: "Alex"}}}

func (s foreign) Start(extension.Env) (extension.Running, error) {
	return foreignRun{informedRun{shelfRun(s.shelf)}}, nil
}

func (foreignRun) Facts(context.Context, string) map[string]extension.Facts {
	return map[string]extension.Facts{"films/" + shelfItems[0].ID: foreignFacts}
}

func TestFactsQualified(t *testing.T) {
	e := OpenExtensions(t.TempDir(), nil, []extension.Extension{shelf{id: "films", items: shelfItems}, foreign{shelf{id: "source"}}})
	defer e.Close()
	for _, id := range []string{"films", "source"} {
		if err := e.Install(id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		f := e.Facts(context.Background(), extension.KindFilm)["films/"+shelfItems[0].ID]
		if f.ID != "" || f.CollectionID != "" || f.Collection != "Saga" || f.Countries[0].ID != "FR" || f.Actors[0].ID != "/x/films/personne/1" {
			t.Fatalf("%+v", f)
		}
		if len(f.Studios) != 3 || f.Studios[0] != (extension.Named{Name: "Premier"}) || f.Studios[1].ID != "source:12" || f.Studios[2] != (extension.Named{Name: "Troisième"}) {
			t.Fatalf("%+v", f.Studios)
		}
	}
	if foreignFacts.Studios[0].ID != "tmdb:11" || foreignFacts.Studios[2].ID != "13" {
		t.Fatal("the memory of the source is changed")
	}
}

func TestLists(t *testing.T) {
	ctx := context.Background()
	e := OpenExtensions(t.TempDir(), nil, []extension.Extension{shelf{id: "films", items: shelfItems}, informed{shelf{id: "source"}}})
	defer e.Close()
	for _, id := range []string{"films", "source"} {
		if err := e.Install(id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	got := e.Lists(ctx, extension.KindFilm)
	if len(got) != 1 || got[0].Region != "" || got[0].Generation != "source:3" || len(got[0].Items) != 4 {
		t.Fatalf("%+v", got)
	}
	a, b := got[0].Items[0], got[0].Items[1]
	if a.ID != "source:1" || !a.InLibrary || a.Released != "2026-02-28" || b.ID != "" || b.InLibrary {
		t.Fatalf("%+v", got[0].Items)
	}
	if c, d := got[0].Items[2], got[0].Items[3]; !c.InLibrary || c.Local != "/x/films/"+shelfItems[0].Path || c.Href != "/x/films/externe/4" || d.InLibrary || d.Local != "" {
		t.Fatalf("%+v", got[0].Items)
	}
	if err := e.Remove("source"); err != nil {
		t.Fatal(err)
	}
	if len(e.Lists(ctx, extension.KindFilm)) != 0 {
		t.Fatal("lists of a removed source")
	}
}

func TestFactsAndSuggestions(t *testing.T) {
	ctx := context.Background()
	e := OpenExtensions(t.TempDir(), nil, []extension.Extension{shelf{id: "films", items: shelfItems}, informed{shelf{id: "source"}}})
	defer e.Close()
	now := time.Now()
	if err := e.Install("films", now); err != nil {
		t.Fatal(err)
	}
	if len(e.Facts(ctx, extension.KindFilm)) != 0 || len(e.Suggest(ctx, extension.KindFilm, 5)) != 0 {
		t.Fatal("facts without a source")
	}
	if err := e.Install("source", now); err != nil {
		t.Fatal(err)
	}
	facts := e.Facts(ctx, extension.KindFilm)
	if len(facts) != 1 || facts["films/"+shelfItems[0].ID].Minutes != 90 || facts["films/"+shelfItems[0].ID].ID != "" {
		t.Fatalf("%+v", facts)
	}
	if got := e.Facts(ctx, "musique"); len(got) != 0 {
		t.Fatal("facts of another kind", got)
	}
	got := e.Suggest(ctx, extension.KindFilm, 5)
	if len(got) != 2 || got[0].Title != "Absent" || got[0].InLibrary || got[0].ID != "source:1" || got[0].Released != "" || got[1].Title != "De trop" {
		t.Fatalf("%+v", got)
	}
	if err := e.Remove("source"); err != nil {
		t.Fatal(err)
	}
	if len(e.Facts(ctx, extension.KindFilm)) != 0 {
		t.Fatal("facts of a removed source")
	}
}
