package tmdb

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// The facts of the lists come from the details already saved, with the names
// the user chose, and from the summary after a restart: neither a call to
// TMDB nor the details files are needed.
func TestFactsAndSuggestions(t *testing.T) {
	run, p, cat := startPeople(t)
	run.publishPeople()
	calls := p.calls.Load()
	ctx := context.Background()
	facts := run.Facts(ctx, extension.KindFilm)
	b, ok := facts["films/b"]
	if !ok || b.Released == "" || len(b.Actors) == 0 {
		t.Fatalf("%+v", facts)
	}
	if run.Facts(ctx, extension.KindActor) != nil {
		t.Fatal("facts of actors")
	}
	if _, at := post(t, run, "/personnes/modifier", url.Values{"reference": {"502"}, "revision": {"0"}, "nom-initial": {"Alex Martin"}, "nom": {"Alex M."}, "tri": {""}}); at != "/x/films/personne/502?etat=enregistre" {
		t.Fatal(at)
	}
	named := func(r *running) string {
		for _, a := range r.Facts(ctx, extension.KindFilm)["films/b"].Actors {
			if a.ID == "502" {
				return a.Name
			}
		}
		return ""
	}
	if named(run) != "Alex M." {
		t.Fatal(named(run))
	}

	// A film suggested next to several films, one of the library, and one
	// whose title a film not matched yet has.
	d := Details{ID: 101, Title: "Premier", fetched: time.Now()}
	d.Recommendations.Results = []Suggestion{{ID: 102, Title: "Second"}, {ID: 7001, Title: "Ailleurs", ReleaseDate: "2003-01-01", PosterPath: "/ailleurs.jpg"}, {ID: 7002, Title: "Déjà là"}}
	run.credits.remember(&d)
	run.env.Services.(*services).add("z", "Deja la", 1990)
	got := run.Suggest(ctx, extension.KindFilm, 10)
	if len(got) != 1 || got[0].Href != "/x/films/externe/7001" || got[0].Image != "/x/tmdb/affiche/w342/ailleurs.jpg" || got[0].Year != 2003 || got[0].InLibrary {
		t.Fatalf("%+v", got)
	}
	if p.calls.Load() != calls {
		t.Fatal("TMDB asked")
	}

	// Restart: the summary is enough, even without the details files.
	run.saveSummary()
	if err := os.Rename(filepath.Join(run.env.Data, detailsDir), filepath.Join(run.env.Data, "ailleurs")); err != nil {
		t.Fatal(err)
	}
	next := restartPeople(t, run, cat)
	if named(next) != "Alex M." || len(next.Suggest(ctx, extension.KindFilm, 10)) != 1 || len(next.people()) != len(run.people()) {
		t.Fatalf("%+v", next.Facts(ctx, extension.KindFilm))
	}
}

// Details written after the summary (an older version was used meanwhile)
// go before it; an unreadable summary is only rebuilt.
func TestSummaryFollowsDetails(t *testing.T) {
	run, _, cat := startPeople(t)
	run.publishPeople()
	run.saveSummary()
	saved, ok := run.readCache(detailsName(102))
	if !ok {
		t.Fatal("no details")
	}
	saved.Details.Runtime = 777
	raw, _ := json.Marshal(saved)
	name := filepath.Join(run.env.Data, detailsDir, detailsName(102))
	if err := os.WriteFile(name, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(name, later, later); err != nil {
		t.Fatal(err)
	}
	next := restartPeople(t, run, cat)
	if m := next.Facts(context.Background(), extension.KindFilm)["films/b"].Minutes; m == 777 {
		t.Fatal("not from the summary")
	}
	next.forgetOlder(next.summarySaved)
	next.publishPeople()
	if m := next.Facts(context.Background(), extension.KindFilm)["films/b"].Minutes; m != 777 {
		t.Fatal(m)
	}
	if err := os.WriteFile(filepath.Join(run.env.Data, summaryFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	last := restartPeople(t, next, cat)
	last.publishPeople()
	if m := last.Facts(context.Background(), extension.KindFilm)["films/b"].Minutes; m != 777 {
		t.Fatal("not rebuilt", m)
	}
}
