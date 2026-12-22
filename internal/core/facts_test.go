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
		"films/" + shelfItems[0].ID: {Minutes: 90},
		"films/inconnu":             {Minutes: 1},
	}
}

func (informedRun) Suggest(context.Context, string, int) []extension.Result {
	return []extension.Result{
		{Title: "Présent", Kind: extension.KindFilm, Href: "/x/films/" + shelfItems[0].Path},
		{Title: "Ailleurs", Kind: extension.KindFilm, Href: "https://exemple.test/"},
		{Title: "Autre type", Kind: "musique", Href: "/x/films/externe/2"},
		{Title: "Absent", Kind: extension.KindFilm, Href: "/x/films/externe/1", InLibrary: true},
		{Title: "De trop", Kind: extension.KindFilm, Href: "/x/films/externe/3"},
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
	if len(facts) != 1 || facts["films/"+shelfItems[0].ID].Minutes != 90 {
		t.Fatalf("%+v", facts)
	}
	if got := e.Facts(ctx, "musique"); len(got) != 0 {
		t.Fatal("facts of another kind", got)
	}
	got := e.Suggest(ctx, extension.KindFilm, 5)
	if len(got) != 2 || got[0].Title != "Absent" || got[0].InLibrary || got[1].Title != "De trop" {
		t.Fatalf("%+v", got)
	}
	if err := e.Remove("source"); err != nil {
		t.Fatal(err)
	}
	if len(e.Facts(ctx, extension.KindFilm)) != 0 {
		t.Fatal("facts of a removed source")
	}
}
