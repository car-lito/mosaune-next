package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"mosaune/internal/extension"
)

// filmsWithActors is a section of films that shows the actors too, as
// Films does.
type filmsWithActors struct{ shelf }

func (s filmsWithActors) Start(env extension.Env) (extension.Running, error) {
	env.Catalog.Publish(s.items)
	return actorsRun{shelfRun(s.shelf)}, nil
}

type actorsRun struct{ shelfRun }

func (actorsRun) Sections() []extension.Section {
	return []extension.Section{{Title: "Films", Icon: "films", Lists: extension.KindFilm, Also: []extension.Listed{
		{Kind: extension.KindActor, Title: "Acteurs"},
		{Kind: extension.KindFilm, Title: "Doublon"}, // its own kind: ignored
		{Kind: "Mauvais type", Title: "X"},
		{Kind: "vide", Title: " "},
	}}}
}

// Items of the index whose page is shown by another extension:
// two actors of the same name stay two results, each at its own address,
// found with the Acteurs filter and only with it.
func TestActorsInTheIndex(t *testing.T) {
	dir := t.TempDir()
	films := filmsWithActors{shelf{id: "films", items: shelfItems}}
	people := shelf{id: "source", items: []extension.Item{
		{ID: "p501", Kind: extension.KindActor, Title: "Alex Martin", Page: "/x/films/personne/501"},
		{ID: "p502", Kind: extension.KindActor, Title: "Alex Martin", Page: "/x/films/personne/502"},
		// Left out: pages that are not addresses of this server.
		{ID: "p1", Kind: extension.KindActor, Title: "Ailleurs", Page: "https://exemple.test/p"},
		{ID: "p2", Kind: extension.KindActor, Title: "Double barre", Page: "//exemple.test/p"},
		{ID: "p3", Kind: extension.KindActor, Title: "Remontée", Page: "/x/films/../noyau"},
		{ID: "p4", Kind: extension.KindActor, Title: "Interne", Page: "/x/films//personne/4"},
	}}
	h := newServer(t, dir, films, people)
	post(t, h, "/extensions/films/install", nil)
	post(t, h, "/extensions/source/install", nil)
	h = newServer(t, dir, films, people)

	read := func(q string) results {
		t.Helper()
		w := get(t, h, "/api/recherche?"+q)
		var out results
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return out
	}
	out := read("filtres=1&type=acteur&q=alex")
	if len(out.Items) != 2 || out.Items[0].Href != "/x/films/personne/501" || out.Items[1].Href != "/x/films/personne/502" {
		t.Fatal(out.Items)
	}
	for _, it := range out.Items {
		if it.Title != "Alex Martin" || it.Kind != extension.KindActor || !it.InLibrary {
			t.Fatal(it)
		}
	}
	// Films only: no actor.
	if out := read("filtres=1&type=film&q=alex"); len(out.Items) != 0 {
		t.Fatal(out.Items)
	}
	// Everything: the actors, named after the filter.
	out = read("q=alex")
	if len(out.Items) != 2 || out.Items[0].KindTitle != "Acteurs" {
		t.Fatal(out.Items)
	}
	// The pages refused are not in the index.
	for _, q := range []string{"ailleurs", "double", "remontee", "interne"} {
		if out := read("q=" + q); len(out.Items) != 0 {
			t.Fatal(q, out.Items)
		}
	}
	// The search page offers the filter once, with its title.
	body := get(t, h, "/recherche?q=alex").Body.String()
	if strings.Count(body, `name="type" value="acteur"`) != 1 || !strings.Contains(body, `value="acteur" checked>Acteurs</label>`) || strings.Contains(body, "Doublon") || strings.Contains(body, "Mauvais") {
		t.Fatal(body)
	}
}

// actorSource is a simulated online source of films and actors, as TMDB:
// it publishes the actors of the library and finds others online.
type actorSource struct {
	items []extension.Item
	mu    *sync.Mutex
	asked *[]string // kinds of each call, "" for Search
	down  *atomic.Bool
}

func (s actorSource) Manifest() extension.Manifest {
	return extension.Manifest{ID: "enligne", Name: "En ligne"}
}

func (s actorSource) Start(env extension.Env) (extension.Running, error) {
	env.Catalog.Publish(s.items)
	return actorSourceRun{s}, nil
}

type actorSourceRun struct{ actorSource }

func (actorSourceRun) ServeHTTP(http.ResponseWriter, *http.Request) {}
func (actorSourceRun) Sections() []extension.Section                { return nil }
func (actorSourceRun) Close() error                                 { return nil }
func (actorSourceRun) SearchName() string                           { return "En ligne" }
func (actorSourceRun) SearchKinds() []string {
	return []string{extension.KindFilm, extension.KindActor}
}

func (s actorSourceRun) Search(ctx context.Context, text string, limit int) ([]extension.Result, error) {
	return s.find("", text)
}

func (s actorSourceRun) SearchOf(ctx context.Context, text string, kinds []string, limit int) ([]extension.Result, error) {
	return s.find(strings.Join(kinds, ","), text)
}

func (s actorSourceRun) find(kinds, text string) ([]extension.Result, error) {
	s.mu.Lock()
	*s.asked = append(*s.asked, kinds)
	s.mu.Unlock()
	if s.down.Load() {
		return nil, errors.New("indisponible")
	}
	// In the order of the source: an actor of the library comes second, a
	// film is mixed in, and a third Alex Martin is only online.
	return []extension.Result{
		{Title: "Alex Martin", Kind: extension.KindActor, Href: "/x/films/personne/503"},
		{Title: "Alex Martin", Kind: extension.KindActor, Href: "/x/films/personne/501"},
		{Title: "Alex et moi", Kind: extension.KindFilm, Href: "/x/films/externe/999"},
		{Title: "Alex Martin", Kind: extension.KindActor, Href: "/x/films/personne/503"},
	}, nil
}

// The Acteurs filter shows the actors of the library first, then those the
// online source finds, each once, homonyms apart; the library comes at once
// when asked alone, and stays when the source is down.
func TestActorsFromTheSource(t *testing.T) {
	dir := t.TempDir()
	films := filmsWithActors{shelf{id: "films", items: shelfItems}}
	var asked []string
	src := actorSource{mu: &sync.Mutex{}, asked: &asked, down: &atomic.Bool{}, items: []extension.Item{
		{ID: "p501", Kind: extension.KindActor, Title: "Alex Martin", Page: "/x/films/personne/501"},
		{ID: "p502", Kind: extension.KindActor, Title: "Alex Martin", Page: "/x/films/personne/502"},
	}}
	h := newServer(t, dir, films, src)
	post(t, h, "/extensions/films/install", nil)
	post(t, h, "/extensions/enligne/install", nil)
	h = newServer(t, dir, films, src)

	type answer struct {
		results
		Later bool `json:"later"`
	}
	read := func(q string) answer {
		t.Helper()
		w := get(t, h, "/api/recherche?"+q)
		var out answer
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return out
	}
	hrefs := func(items []hit) string {
		var s []string
		for _, it := range items {
			s = append(s, it.Href)
		}
		return strings.Join(s, " ")
	}
	lastAsked := func() string {
		src.mu.Lock()
		defer src.mu.Unlock()
		if len(asked) == 0 {
			return "aucun"
		}
		return asked[len(asked)-1]
	}

	out := read("filtres=1&type=acteur&source=enligne&q=alex")
	if got := hrefs(out.Items); got != "/x/films/personne/501 /x/films/personne/502 /x/films/personne/503" {
		t.Fatal(got)
	}
	if !out.Items[0].InLibrary || !out.Items[1].InLibrary || out.Items[2].InLibrary || out.Items[2].Source != "En ligne" || out.Items[2].Title != "Alex Martin" {
		t.Fatal(out.Items)
	}
	if lastAsked() != "acteur" {
		t.Fatal("kinds asked", asked)
	}

	// Films and actors: the source is asked for both, in its order.
	out = read("filtres=1&type=film&type=acteur&source=enligne&q=alex")
	if lastAsked() != "film,acteur" || hrefs(out.Items) != "/x/films/personne/501 /x/films/personne/502 /x/films/personne/503 /x/films/externe/999" {
		t.Fatal(asked, hrefs(out.Items))
	}
	// No kind of the source checked: its plain search.
	read("filtres=1&source=enligne&q=alex")
	if lastAsked() != "" {
		t.Fatal(asked)
	}

	// The library alone, without calling the source; the panel asks again.
	calls := len(asked)
	out = read("filtres=1&type=acteur&source=enligne&q=alex&etape=bibliotheque")
	if !out.Later || hrefs(out.Items) != "/x/films/personne/501 /x/films/personne/502" || len(asked) != calls {
		t.Fatal(out.Later, hrefs(out.Items), len(asked)-calls)
	}
	// Without a source checked, nothing is left for later.
	if out := read("filtres=1&type=acteur&q=alex&etape=bibliotheque"); out.Later || len(out.Items) != 2 {
		t.Fatal(out)
	}

	// The source down: the library stays, the problem is said.
	src.down.Store(true)
	out = read("filtres=1&type=acteur&source=enligne&q=alex")
	if hrefs(out.Items) != "/x/films/personne/501 /x/films/personne/502" || len(out.Problems) != 1 || out.Problems[0].Source != "En ligne" {
		t.Fatal(out)
	}
	body := get(t, h, "/recherche?filtres=1&type=acteur&source=enligne&q=alex").Body.String()
	if !strings.Contains(body, `href="/x/films/personne/501"`) || !strings.Contains(body, "En ligne : recherche impossible") {
		t.Fatal(body)
	}
}
