package core

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"mosaune/internal/extension"
)

// countingShelf is a shelf and an online source that counts its calls and
// keeps the limit it was given.
type countingShelf struct {
	shelf
	calls, limit *atomic.Int32
}

func (s countingShelf) Start(env extension.Env) (extension.Running, error) {
	env.Catalog.Publish(s.items)
	return countingRun{shelfRun(s.shelf), s.calls, s.limit}, nil
}

type countingRun struct {
	shelfRun
	calls, limit *atomic.Int32
}

func (countingRun) SearchName() string { return "Compteur" }
func (r countingRun) Search(_ context.Context, text string, limit int) ([]extension.Result, error) {
	r.calls.Add(1)
	r.limit.Store(int32(limit))
	var out []extension.Result
	// Eleven recent films, then an old one: the one asked by the years.
	for i := range 11 {
		out = append(out, extension.Result{Title: "Récent " + strconv.Itoa(i), Year: 2000 + i, Kind: extension.KindFilm, Href: "/x/rayon/externe/" + strconv.Itoa(i)})
	}
	out = append(out, extension.Result{Title: "Ancien", Year: 1960, Kind: extension.KindFilm, Href: "/x/rayon/externe/99"})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// #16: the panel of a section asks no source; with years, a source is asked
// for enough results to find those of the years; notes reach the panel.
func TestSearchScopeAndYears(t *testing.T) {
	var calls, limit atomic.Int32
	dir := t.TempDir()
	ext := countingShelf{shelf{id: "rayon", items: shelfItems}, &calls, &limit}
	h := newServer(t, dir, ext)
	post(t, h, "/extensions/rayon/install", nil)
	h = newServer(t, dir, ext)
	type answer struct {
		Library *group
		Sources []group
		Notes   []string
	}
	read := func(q string) answer {
		t.Helper()
		w := get(t, h, "/api/recherche?"+q)
		var out answer
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return out
	}

	// What the panel of a section sends: its type, no source.
	out := read("filtres=1&q=mepris&type=film")
	if calls.Load() != 0 || len(out.Sources) != 0 || out.Library == nil {
		t.Fatal(calls.Load(), out)
	}

	// Without years: the first results, in the order of the source.
	out = read("q=mepris")
	if calls.Load() != 1 || len(out.Sources) != 1 || len(out.Sources[0].Items) != maxLive || out.Sources[0].Items[0].Title != "Récent 0" {
		t.Fatal(calls.Load(), out.Sources)
	}

	// With years: the old film, beyond the first results, is found.
	out = read("q=mepris&de=1950&a=1970")
	if limit.Load() != maxFromSource || len(out.Sources[0].Items) != 1 || out.Sources[0].Items[0].Title != "Ancien" || out.Sources[0].Total != 1 {
		t.Fatal(limit.Load(), out.Sources)
	}
	out = read("q=mepris&de=2001")
	if len(out.Sources[0].Items) != maxLive || out.Sources[0].Total != 10 {
		t.Fatal(out.Sources)
	}

	// Values ignored are said in the answer of the panel.
	out = read("q=mepris&de=12&source=autre")
	if strings.Join(out.Notes, "|") != "Source de recherche inconnue : ignorée.|Année de début invalide (quatre chiffres, de 1870 à 2200) : ignorée." {
		t.Fatal(out.Notes)
	}

	// The page shows the same.
	body := get(t, h, "/recherche?q=mepris&de=1950&a=1970").Body.String()
	if !strings.Contains(body, `<h2 id="resultats-rayon">Sur Compteur <span class="mosaune-discret">1</span></h2>`) || !strings.Contains(body, `href="/x/rayon/externe/99"`) {
		t.Fatal(body)
	}
}
