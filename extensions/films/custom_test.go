package films

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"mosaune/internal/extension"
)

func post(t *testing.T, h http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func idOf(t *testing.T, media fstest.MapFS, title string) string {
	t.Helper()
	list, _ := Scan(context.Background(), media, defaultLimits)
	for _, f := range list {
		if f.Title == title {
			return f.ID
		}
	}
	t.Fatal("no film", title)
	return ""
}

// A change is shown, sorted, kept across a restart and a reindex, and
// refused when the page was shown before another change.
func TestCustomize(t *testing.T) {
	media := sampleMedia()
	id := idOf(t, media, "film") // "Zorro/film.webm": the folder gives no year
	run, data := start(t, extension.Env{Media: media})

	w := post(t, run, "/fiche/"+id+"/modifier", url.Values{"revision": {"0"}, "titre": {"  Zorro  "}, "tri": {""}, "annee": {"1998"}})
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "../"+id+"?etat=modifie" {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
	_, body := get(t, run, "/fiche/"+id+"?etat=modifie")
	for _, want := range []string{
		`<h1 id="title" data-mosaune-fiche-titre>Zorro</h1>`,
		`Modifications enregistrées.`,
		`<dt>Dossier</dt><dd>film</dd>`,
		`name="revision" value="1"`,
		`value="1998"`,
		`action="` + id + `/retablir"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	// The list shows and sorts the new title: Zorro is now last.
	_, list := get(t, run, "/")
	if !strings.Contains(list, `<span class="mosaune-carte-titre">Zorro</span><span class="mosaune-carte-annee">1998</span></a></li>`+"\n</ul>") {
		t.Fatal(list)
	}
	// A sort title moves it back to the top.
	w = post(t, run, "/fiche/"+id+"/modifier", url.Values{"revision": {"1"}, "titre": {"Zorro"}, "tri": {"Aaa"}, "annee": {""}})
	if w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, list = get(t, run, "/"); !strings.Contains(list, `<ul id="films" class="mosaune-grille">`+"\n"+`<li><a class="mosaune-carte" href="fiche/`+id+`">`) {
		t.Fatal(list)
	}

	// The form shown before the second change is refused, not applied.
	w = post(t, run, "/fiche/"+id+"/modifier", url.Values{"revision": {"1"}, "titre": {"Ancien"}, "tri": {""}, "annee": {""}})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "modifié depuis") || !strings.Contains(w.Body.String(), `href="../../"`) {
		t.Fatal(w.Code, w.Body.String())
	}

	// Kept across a restart and a reindex.
	run2, _ := start(t, extension.Env{Media: media, Data: data})
	post(t, run2, "/reindex", nil)
	if _, body := get(t, run2, "/fiche/"+id); !strings.Contains(body, `data-mosaune-fiche-titre>Zorro</h1>`) || !strings.Contains(body, `<dd id="year">inconnue</dd>`) {
		t.Fatal(body)
	}

	// Restoring needs the current revision too, then removes the change.
	if w := post(t, run2, "/fiche/"+id+"/retablir", url.Values{"revision": {"1"}}); w.Code != http.StatusConflict {
		t.Fatal(w.Code)
	}
	if w := post(t, run2, "/fiche/"+id+"/retablir", url.Values{"revision": {"2"}}); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	_, body = get(t, run2, "/fiche/"+id)
	if !strings.Contains(body, `data-mosaune-fiche-titre>film</h1>`) || strings.Contains(body, "retablir") || !strings.Contains(body, `name="revision" value="3"`) {
		t.Fatal(body)
	}
	// A form of before the removal stays refused.
	if w := post(t, run2, "/fiche/"+id+"/modifier", url.Values{"revision": {"2"}, "titre": {"X"}, "tri": {""}, "annee": {""}}); w.Code != http.StatusConflict {
		t.Fatal(w.Code)
	}
}

func TestCustomizeRefusesBadForms(t *testing.T) {
	media := sampleMedia()
	id := idOf(t, media, "Film d'essai")
	run, data := start(t, extension.Env{Media: media})
	ok := url.Values{"revision": {"0"}, "titre": {"Titre"}, "tri": {""}, "annee": {"2026"}}
	with := func(k, v string) url.Values {
		f := url.Values{}
		for a, b := range ok {
			f[a] = b
		}
		f.Set(k, v)
		return f
	}
	for name, form := range map[string]url.Values{
		"empty title":   with("titre", "   "),
		"long title":    with("titre", strings.Repeat("a", 201)),
		"control":       with("titre", "a\x00b"),
		"bad year":      with("annee", "98"),
		"far year":      with("annee", "3000"),
		"bad revision":  with("revision", "x"),
		"unknown field": with("cle", "x"),
		"missing field": {"revision": {"0"}, "titre": {"T"}, "annee": {""}},
		"twice":         {"revision": {"0"}, "titre": {"T", "U"}, "tri": {""}, "annee": {""}},
	} {
		w := post(t, run, "/fiche/"+id+"/modifier", form)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `role="alert"`) {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := post(t, run, "/fiche/inconnu/modifier", ok); w.Code != http.StatusNotFound {
		t.Fatal("unknown film", w.Code)
	}
	if _, err := os.Stat(filepath.Join(data, customFile)); !os.IsNotExist(err) {
		t.Fatal("a refused form wrote", err)
	}
	// Nothing written into the media.
	if _, ok := media[customFile]; ok {
		t.Fatal("media written")
	}
}

// The library answers which suggested films it has, by title or original
// title, accents and punctuation aside, with the year when both know it.
func TestPresent(t *testing.T) {
	media := sampleMedia()
	run, _ := start(t, extension.Env{Media: media})
	q := url.Values{}
	add := func(title, original, year string) {
		q.Add("titre", title)
		q.Add("original", original)
		q.Add("annee", year)
	}
	add("Le Mépris", "", "1963")         // 0: same title
	add("Contempt", "le mepris", "1963") // 1: original title, folded
	add("Le Mépris", "", "1964")         // 2: other year
	add("Blade Runner 2049", "", "")     // 3: no year asked
	add("Inconnu", "", "2000")           // 4
	add("Zorro", "", "1998")             // 5: the folder has no year
	code, body := get(t, run, "/presents?"+q.Encode())
	if code != 200 {
		t.Fatal(code, body)
	}
	var out struct {
		Films []struct {
			Index int
			Href  string
		}
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err, body)
	}
	got := map[int]string{}
	for _, f := range out.Films {
		got[f.Index] = f.Href
	}
	mepris := "fiche/" + idOf(t, media, "Le Mépris")
	if len(got) != 3 || got[0] != mepris || got[1] != mepris || got[3] != "fiche/"+idOf(t, media, "Blade Runner 2049") {
		t.Fatal(body)
	}
	for _, bad := range []string{
		"",
		"titre=a&annee=1",
		"titre=a&original=b&annee=x",
		"titre=a&original=b&annee=1&autre=1",
		"titre=" + url.QueryEscape(strings.Repeat("a", 201)) + "&original=&annee=",
		strings.Repeat("titre=a&original=&annee=&", 25),
	} {
		if code, _ := get(t, run, "/presents?"+bad); code != http.StatusBadRequest {
			t.Errorf("%q: %d", bad, code)
		}
	}
}

func TestMatchKey(t *testing.T) {
	for in, want := range map[string]string{"Le Mépris": "le mepris", "  Tom & Jerry!": "tom jerry", "L’Été": "l ete", "2049": "2049", "!!": ""} {
		if got := matchKey(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
