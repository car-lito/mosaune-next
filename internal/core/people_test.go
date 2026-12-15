package core

import (
	"encoding/json"
	"net/http"
	"strings"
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
