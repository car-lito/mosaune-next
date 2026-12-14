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

// The boxes left unchecked are not asked; with years, a source is asked for
// enough results to find those of the years (#16); notes reach the panel.
func TestSearchScopeAndYears(t *testing.T) {
	var calls, limit atomic.Int32
	dir := t.TempDir()
	ext := countingShelf{shelf{id: "rayon", items: shelfItems}, &calls, &limit}
	h := newServer(t, dir, ext)
	post(t, h, "/extensions/rayon/install", nil)
	h = newServer(t, dir, ext)
	type answer struct {
		results
		Notes []string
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
	fromSource := func(out answer) []hit {
		var hs []hit
		for _, it := range out.Items {
			if it.Source == "Compteur" {
				hs = append(hs, it)
			}
		}
		return hs
	}

	// The source left unchecked is not asked.
	out := read("filtres=1&q=mepris&type=film")
	if calls.Load() != 0 || len(fromSource(out)) != 0 || len(out.Items) != 2 {
		t.Fatal(calls.Load(), out)
	}

	// Without years: the first results, in the order of the source, after
	// the library.
	out = read("q=mepris")
	if src := fromSource(out); calls.Load() != 1 || len(src) != maxLive || src[0].Title != "Récent 0" || out.Items[2].Title != "Récent 0" {
		t.Fatal(calls.Load(), out)
	}

	// With years: the old film, beyond the first results, is found.
	out = read("q=mepris&de=1950&a=1970")
	if src := fromSource(out); limit.Load() != maxFromSource || len(src) != 1 || src[0].Title != "Ancien" || out.More {
		t.Fatal(limit.Load(), out)
	}
	out = read("q=mepris&de=2001")
	if src := fromSource(out); len(src) != maxLive || !out.More {
		t.Fatal(out)
	}

	// Values ignored are said in the answer of the panel.
	out = read("q=mepris&de=12&source=autre")
	if strings.Join(out.Notes, "|") != "Source de recherche inconnue : ignorée.|Année de début invalide (quatre chiffres, de 1870 à 2200) : ignorée." {
		t.Fatal(out.Notes)
	}

	// The page shows the same.
	body := get(t, h, "/recherche?q=mepris&de=1950&a=1970").Body.String()
	if !strings.Contains(body, `<span class="mosaune-carte-titre">Ancien</span><span class="mosaune-carte-annee">1960</span><span class="mosaune-carte-annee">Compteur</span>`) || !strings.Contains(body, `href="/x/rayon/externe/99"`) || strings.Contains(body, "Récent") {
		t.Fatal(body)
	}
}
