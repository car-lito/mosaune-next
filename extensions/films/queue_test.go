package films

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"mosaune/internal/extension"
)

var queueButton = regexp.MustCompile(`<button type="button" id="tout-lire" [^>]* data-mosaune-file="([^"]+)">Tout lire</button>`)

// queueOn gives the address of the queue on a page, as the browser reads it,
// "" without the button.
func queueOn(t *testing.T, run extension.Running, page string) string {
	t.Helper()
	code, body := get(t, run, page)
	m := queueButton.FindStringSubmatch(body)
	if code != http.StatusOK || strings.Contains(body, "data-mosaune-file") != (m != nil) {
		t.Fatal(code, body)
	}
	if m == nil {
		lacks(t, body, "lecteur.js")
		return ""
	}
	contains(t, body, `src="/x/lecteur/lecteur.js"`)
	base, _ := url.Parse(page)
	to, err := base.Parse(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return to.String()
}

func queueAt(t *testing.T, run extension.Running, address string) (title, films string) {
	t.Helper()
	code, body := get(t, run, address)
	var q struct {
		Titre    string
		Elements []struct{ Src, Type, Titre, Image string }
	}
	if err := json.Unmarshal([]byte(body), &q); code != http.StatusOK || err != nil || q.Elements == nil {
		t.Fatal(code, body)
	}
	var out []string
	for _, e := range q.Elements {
		if code, _ := get(t, run, strings.TrimPrefix(e.Src, "/x/films")); code != http.StatusOK || e.Type != "video/mp4" {
			t.Fatal(code, e)
		}
		out = append(out, e.Titre)
	}
	return q.Titre, strings.Join(out, ",")
}

func TestManualQueue(t *testing.T) {
	media, ids := fourFilms(t)
	posterFilm = ids["Bravo"]
	t.Cleanup(func() { posterFilm = "" })
	run, data := start(t, extension.Env{Media: media, Services: player{prefix: "/x/lecteur/"}})
	page := "/collections/" + c1
	making(t, run, c1, "Le <soir>")
	if at := queueOn(t, run, page); at != "" {
		t.Fatal("without a film", at)
	}
	if _, err := run.(*running).addFilms(c1, 1, []string{ids["Delta"], ids["Bravo"], ids["Alpha"]}); err != nil {
		t.Fatal(err)
	}
	old := queueOn(t, run, page)
	if title, films := queueAt(t, run, old); title != "Le <soir>" || films != "Delta (2004),Bravo (2001),Alpha (2003)" {
		t.Fatal(title, films)
	}
	if _, body := get(t, run, old); strings.Count(body, `"image":"/x/tmdb/affiche/w342/a.jpg"`) != 1 {
		t.Fatal(body)
	}
	if queueOn(t, run, page) != old {
		t.Fatal("another address for the same list")
	}

	// Changed since the page was shown: the click gets it as it is now, and
	// the page a new address.
	change := func(path string, form url.Values) {
		t.Helper()
		form.Set("revision", revisionOf(run, c1))
		if code, body, _ := submit(t, run, page+path, form); code != http.StatusSeeOther {
			t.Fatal(code, body)
		}
	}
	change("/deplacer", url.Values{"deplacer": {ids["Alpha"] + ":0"}})
	if _, films := queueAt(t, run, old); films != "Alpha (2003),Delta (2004),Bravo (2001)" {
		t.Fatal(films)
	}
	moved := queueOn(t, run, page)
	if moved == old {
		t.Fatal("same address for another order")
	}
	change("/ordre", url.Values{"ordre": {"date"}})
	if _, films := queueAt(t, run, old); films != "Bravo (2001),Alpha (2003),Delta (2004)" {
		t.Fatal(films)
	}
	change("/retirer", url.Values{"retirer": {ids["Bravo"]}})
	if _, films := queueAt(t, run, old); films != "Alpha (2003),Delta (2004)" {
		t.Fatal(films)
	}

	// A film whose file is gone keeps its place on the page only.
	other, _ := start2(t, data, media, "Alpha")
	if _, films := queueAt(t, other, queueOn(t, other, page)); films != "Delta (2004)" {
		t.Fatal(films)
	}
	// None left: no button; a page shown before gets an empty list.
	other, _ = start2(t, data, media, "Alpha", "Delta")
	if at := queueOn(t, other, page); at != "" {
		t.Fatal(at)
	}
	if _, films := queueAt(t, other, old); films != "" {
		t.Fatal(films)
	}

	change("/supprimer", url.Values{})
	for _, p := range []string{old, page + "/file", "/collections/auto/file", "/collections/" + c1 + "0/file"} {
		if code, _ := get(t, run, p); code != http.StatusNotFound {
			t.Error(p, code)
		}
	}
}

// start2 starts again on the same data, without the files of some films.
func start2(t *testing.T, data string, media fstest.MapFS, without ...string) (extension.Running, string) {
	t.Helper()
	left := fstest.MapFS{}
	for name, f := range media {
		gone := false
		for _, w := range without {
			gone = gone || strings.HasPrefix(name, w)
		}
		if !gone {
			left[name] = f
		}
	}
	return start(t, extension.Env{Media: left, Data: data, Services: player{prefix: "/x/lecteur/"}})
}

// singleOnly is a player that knows nothing of queues.
type singleOnly struct{ player }

func (singleOnly) Provider(c string) (string, bool) {
	return "/x/lecteur/", c == extension.VideoPlayer
}

// heldOnly fails when the source is asked for more than what it holds on the
// collections named.
type heldOnly struct {
	quiet
	asked *int
}

func (h heldOnly) Collections(ctx context.Context, kind string, ids []string) map[string]extension.Collection {
	*h.asked += len(ids)
	return h.player.Collections(ctx, kind, ids)
}

func TestAutoQueue(t *testing.T) {
	media, _ := sagaMedia(t)
	run, _ := start(t, extension.Env{Media: media, Services: player{prefix: "/x/lecteur/"}})
	r := run.(*running)
	const page = "/collections/auto/tmdb:1"
	at := queueOn(t, run, page)
	// In the order of the page: neither the absent, nor to come, nor to be
	// checked though its file is there, and two files of a film once.
	const want = "Premier (2001),Second (2005),Hors liste (2009)"
	title, films := queueAt(t, run, at)
	if title != "La Saga : Intégrale" || films != want {
		t.Fatal(title, films)
	}
	if code, body, _ := submit(t, run, page+"/absents", absentsForm("0", absentsHidden)); code != http.StatusSeeOther {
		t.Fatal(code, body)
	}
	if queueOn(t, run, page) != at {
		t.Fatal("hiding the absent films changed the list")
	}

	// The click asks the source for nothing but what it holds.
	asked := 0
	shown := r.env.Services
	r.env.Services = heldOnly{quiet{player{prefix: "/x/lecteur/"}, t}, &asked}
	if _, films := queueAt(t, run, at); films != want || asked != 1 {
		t.Fatal(films, asked)
	}
	r.env.Services = shown

	// The button needs a player of queues, and a film.
	for _, s := range []extension.Services{player{}, singleOnly{}} {
		r.env.Services = s
		if at := queueOn(t, run, page); at != "" {
			t.Fatalf("%T %s", s, at)
		}
	}
	r.env.Services = shown
	testCollections["tmdb:9"] = extension.Collection{Title: "Absente", Items: []extension.CollectionItem{sagaItem("901", "Nulle part", "2003-01-01", "", false)}}
	if at := queueOn(t, run, "/collections/auto/tmdb:9"); at != "" {
		t.Fatal(at)
	}

	// Not known by the source yet: the films that name it.
	delete(testCollections, "tmdb:1")
	if _, films := queueAt(t, run, queueOn(t, run, page)); films != want {
		t.Fatal(films)
	}

	// Hidden, turned off or never known since the page was shown.
	choices, _ := r.auto.choices()
	if err := r.hideCollection("tmdb:1", "", 0, choices.Revision); err != nil {
		t.Fatal(err)
	}
	refused := func(why, p string) {
		t.Helper()
		if code, _ := get(t, run, p); code != http.StatusNotFound {
			t.Error(why, code)
		}
	}
	refused("hidden", at)
	if at := queueOn(t, run, page); at != "" {
		t.Fatal(at)
	}
	refused("unknown", "/collections/auto/tmdb:77/file")
	refused("not a name", "/collections/auto/a%20b/file")
	choices, _ = r.auto.choices()
	if err := r.setAuto(choices.Revision, false); err != nil {
		t.Fatal(err)
	}
	refused("off", "/collections/auto/tmdb:2/file")
}
