package films

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"mosaune/internal/extension"
)

const (
	c1 = "00000000000000c1"
	c2 = "00000000000000c2"
)

// fourFilms gives a library of four films, by title.
func fourFilms(t *testing.T) (fstest.MapFS, map[string]string) {
	t.Helper()
	media, ids := fstest.MapFS{}, map[string]string{}
	for i, n := range []string{"Alpha (2003)", "Bravo (2001)", "Charlie (2002)", "Delta (2004)"} {
		media[n+"/f.mp4"] = &fstest.MapFile{Data: []byte(strings.Repeat("x", i+1)), ModTime: time.Unix(int64(1000+i), 0)}
	}
	list, err := Scan(t.Context(), media, defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range list {
		ids[f.Title] = f.ID
	}
	return media, ids
}

// asJSON submits as ordonner.js does.
func asJSON(t *testing.T, run extension.Running, path string, form url.Values) (int, map[string]any) {
	t.Helper()
	w := postWith(t, run, path, form, http.Header{"Accept": {"application/json"}})
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	return w.Code, got
}

func manualOrder(run extension.Running, id string) string {
	c, _ := run.(*running).manual.get(id)
	if c == nil {
		return "gone"
	}
	var out []string
	for _, m := range c.Films {
		out = append(out, m.Title)
	}
	return strings.Join(out, ",")
}

func revisionOf(run extension.Running, id string) string {
	c, _ := run.(*running).manual.get(id)
	return strconv.Itoa(c.Revision)
}

// making gives a collection with these films.
func making(t *testing.T, run extension.Running, id, title string, films ...string) {
	t.Helper()
	r := run.(*running)
	if err := r.createManual(id, title, ""); err != nil {
		t.Fatal(err)
	}
	if len(films) > 0 {
		if _, err := r.addFilms(id, 1, films); err != nil {
			t.Fatal(err)
		}
	}
}

// Without any source: made, changed, ordered, read again after a restart,
// and deleted, the films staying where they are.
func TestManualCollection(t *testing.T) {
	media, ids := fourFilms(t)
	run, data := start(t, extension.Env{Media: media})
	at := "/collections/" + c1
	code, _, to := submit(t, run, "/collections/creer", url.Values{"id": {c1}, "titre": {"  Le   soir "}, "film": {""}})
	if code != http.StatusSeeOther || !strings.HasSuffix(to, c1+"/modifier?etat=creee") {
		t.Fatal(code, to)
	}
	// Sent twice: one collection only.
	if _, _, to := submit(t, run, "/collections/creer", url.Values{"id": {c1}, "titre": {"  Le   soir "}, "film": {""}}); !strings.HasSuffix(to, "etat=creee") {
		t.Fatal(to)
	}
	if n, _ := run.(*running).manual.count(); n != 1 {
		t.Fatal(n)
	}
	code, _, to = submit(t, run, at+"/ajouter", url.Values{"revision": {"1"}, "q": {"a"}, "film": {ids["Alpha"], ids["Bravo"], ids["Charlie"]}})
	if code != http.StatusSeeOther || !strings.Contains(to, "q=a") || manualOrder(run, c1) != "Alpha,Bravo,Charlie" {
		t.Fatal(code, to, manualOrder(run, c1))
	}
	if code, got := asJSON(t, run, at+"/deplacer", url.Values{"revision": {"2"}, "deplacer": {ids["Charlie"] + ":0"}}); code != 200 || got["revision"] != 3.0 || manualOrder(run, c1) != "Charlie,Alpha,Bravo" {
		t.Fatal(code, got, manualOrder(run, c1))
	}
	// By date, then back: the order chosen is still there.
	submit(t, run, at+"/ordre", url.Values{"revision": {"3"}, "ordre": {"date"}})
	_, body := get(t, run, at)
	contains(t, body, "Dans l’ordre de sortie")
	if got := strings.Join(titlesOf(body), ","); got != "Bravo,Charlie,Alpha" {
		t.Fatal(got)
	}
	submit(t, run, at+"/ordre", url.Values{"revision": {"4"}, "ordre": {"choisi"}})
	_, body = get(t, run, at)
	contains(t, body, "Dans votre ordre", "2001 – 2003", "../bibliotheque?collection="+manualKind+"%3A"+c1)
	if got := strings.Join(titlesOf(body), ","); got != "Charlie,Alpha,Bravo" {
		t.Fatal(got)
	}
	text := "Une ligne.\r\nEt <b>l’autre</b>."
	if _, _, to := submit(t, run, at+"/modifier", url.Values{"revision": {"5"}, "titre": {"Mes soirs"}, "tri": {"Soirs"}, "description": {text}}); !strings.HasSuffix(to, "etat=enregistree") {
		t.Fatal(to)
	}
	submit(t, run, at+"/retirer", url.Values{"revision": {"6"}, "retirer": {ids["Alpha"]}})

	again, _ := start(t, extension.Env{Data: data, Media: media})
	_, body = get(t, again, at)
	contains(t, body, "Mes soirs", "Une ligne.\nEt &lt;b&gt;l’autre&lt;/b&gt;.")
	if manualOrder(again, c1) != "Charlie,Bravo" {
		t.Fatal(manualOrder(again, c1))
	}
	_, body = get(t, again, "/collections")
	contains(t, body, "Ma collection", "2 films", `id="origines"`)
	_, body = get(t, again, "/bibliotheque?collection="+manualKind+":"+c1)
	contains(t, body, "Collection : Mes soirs")
	if got := strings.Join(titlesOf(body), ","); got != "Bravo,Charlie" {
		t.Fatal(got)
	}
	if _, _, to := submit(t, again, at+"/supprimer", url.Values{"revision": {"7"}}); !strings.HasSuffix(to, "../../collections?etat=supprimee") {
		t.Fatal(to)
	}
	if code, _ := get(t, again, at); code != http.StatusNotFound {
		t.Fatal(code)
	}
	if left, _ := os.ReadDir(filepath.Join(data, manualDir)); len(left) != 0 {
		t.Fatal(left)
	}
	if len(media) != 4 || len(again.(*running).films) != 4 {
		t.Fatal("films changed")
	}
}

// Refusals change nothing and say why: a page out of date, a film gone,
// fields that are not those of the form, texts too long.
func TestManualRefusals(t *testing.T) {
	media, ids := fourFilms(t)
	run, data := start(t, extension.Env{Media: media})
	making(t, run, c1, "Une", ids["Alpha"], ids["Bravo"])
	at := "/collections/" + c1
	before, _ := os.ReadFile(filepath.Join(data, manualDir, c1+".json"))
	for _, c := range []struct {
		action string
		form   url.Values
		code   int
		says   string
	}{
		{"modifier", url.Values{"revision": {"1"}, "titre": {"Autre"}, "tri": {""}, "description": {"Saisie gardée"}}, 409, "Saisie gardée"},
		{"modifier", url.Values{"revision": {"2"}, "titre": {" "}, "tri": {""}, "description": {"Saisie gardée"}}, 400, errManualTitle.Error()},
		{"modifier", url.Values{"revision": {"2"}, "titre": {"T"}, "tri": {""}, "description": {strings.Repeat("é", maxOverview+1)}}, 400, errManualOverview.Error()},
		{"modifier", url.Values{"revision": {"2"}, "titre": {"T"}, "tri": {""}}, 400, errForm.Error()},
		{"modifier", url.Values{"revision": {"2"}, "titre": {"T"}, "tri": {""}, "description": {""}, "films": {"x"}}, 400, errForm.Error()},
		{"deplacer", url.Values{"revision": {"1"}, "deplacer": {ids["Alpha"] + ":1"}}, 409, errManualOld.Error()},
		{"deplacer", url.Values{"revision": {"2"}, "deplacer": {ids["Alpha"] + ":2"}}, 409, errManualOld.Error()},
		{"deplacer", url.Values{"revision": {"2"}, "deplacer": {ids["Alpha"] + ":-1"}}, 400, errForm.Error()},
		{"retirer", url.Values{"revision": {"2"}, "retirer": {ids["Delta"]}}, 409, errManualOld.Error()},
		{"ajouter", url.Values{"revision": {"2"}, "q": {""}}, 400, errNoPick.Error()},
		{"ajouter", url.Values{"revision": {"2"}, "film": {ids["Delta"], "ffffffffffffffff"}}, 409, errManualFilm.Error()},
		{"retrouver", url.Values{"revision": {"2"}, "film": {ids["Alpha"]}, "par": {ids["Delta"]}}, 409, errManualFound.Error()},
		{"ordre", url.Values{"revision": {"2"}, "ordre": {"autre"}}, 400, errForm.Error()},
		{"affiche", url.Values{"revision": {"2"}, "image": {"film:" + ids["Delta"]}}, 409, errManualFilm.Error()},
		{"affiche", url.Values{"revision": {"2"}, "image": {"https://exemple.test/a.jpg"}}, 400, errForm.Error()},
		{"supprimer", url.Values{"revision": {"1"}}, 409, errManualOld.Error()},
	} {
		code, body, _ := submit(t, run, at+"/"+c.action, c.form)
		if code != c.code || !strings.Contains(body, c.says) {
			t.Errorf("%s %v: %d, no %q", c.action, c.form, code, c.says)
		}
	}
	if code, got := asJSON(t, run, at+"/retirer", url.Values{"revision": {"1"}, "retirer": {ids["Alpha"]}}); code != 409 || got["probleme"] != errManualOld.Error() {
		t.Fatal(code, got)
	}
	if after, _ := os.ReadFile(filepath.Join(data, manualDir, c1+".json")); string(after) != string(before) {
		t.Fatalf("changed:\n%s", after)
	}
	for why, form := range map[string]url.Values{"titre": {"id": {c2}, "titre": {""}, "film": {""}}, "film": {"id": {c2}, "titre": {"T"}, "film": {"ffffffffffffffff"}}, "formulaire": {"id": {"../../x"}, "titre": {"T"}, "film": {""}}, "conflit": {"id": {c1}, "titre": {"Autre"}, "film": {""}}} {
		if _, _, to := submit(t, run, "/collections/creer", form); !strings.HasSuffix(to, "?probleme="+why) {
			t.Errorf("%s: %s", why, to)
		}
	}
	_, body := get(t, run, "/collections?probleme=titre")
	contains(t, body, errManualTitle.Error())
	for _, path := range []string{"/collections/" + c2, "/collections/" + c2 + "/modifier", "/collections/x", at + "/autre", at + "/image/x.jpg"} {
		if code, _ := get(t, run, path); code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code, _, _ := submit(t, run, "/collections/"+c2+"/supprimer", url.Values{"revision": {"1"}}); code != http.StatusNotFound {
		t.Error(code)
	}
}

// Beyond the limits, a refusal; nothing is cut.
func TestManualLimits(t *testing.T) {
	media, ids := fourFilms(t)
	run, _ := start(t, extension.Env{Media: media})
	r := run.(*running)
	full := &savedCollection{Format: 1, Title: "Pleine", Revision: 1}
	for i := 0; i < maxManualFilms-1; i++ {
		full.Films = append(full.Films, savedMember{ID: fmt.Sprintf("%016x", i+1), Title: "F"})
	}
	r.manual.set(c1, full)
	if _, err := r.addFilms(c1, 1, []string{ids["Alpha"], ids["Bravo"]}); !errors.Is(err, errManualFull) {
		t.Fatal(err)
	}
	if c, _ := r.manual.get(c1); len(c.Films) != maxManualFilms-1 {
		t.Fatal(len(c.Films))
	}
	if _, err := r.addFilms(c1, 1, []string{ids["Alpha"]}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < maxManual; i++ {
		r.manual.set(fmt.Sprintf("%016x", 1<<40+i), &savedCollection{Format: 1, Title: "C", Revision: 1})
	}
	if err := r.createManual(c2, "Une de trop", ""); !errors.Is(err, errManualMany) {
		t.Fatal(err)
	}
}

// A file that cannot be read is said, kept as it is, and the others work.
func TestManualUnreadable(t *testing.T) {
	media, ids := fourFilms(t)
	data := t.TempDir()
	dir := filepath.Join(data, manualDir)
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	good, _ := json.Marshal(savedCollection{Format: 1, Title: "Bonne", Films: []savedMember{{ID: ids["Alpha"], Title: "Alpha"}}, Revision: 4})
	files := map[string]string{
		c1 + ".json":                       string(good),
		c2 + ".json":                       `{"format":1,"title":"Cass`,
		"00000000000000c3.json":            `{"format":2,"title":"Future","revision":1}`,
		"00000000000000c4.json":            `{"format":1,"title":"T","revision":1,"poster":{"file":"../../index.json"}}`,
		".essai.tmp":                       "reste",
		"images/" + c2 + "-" + c2 + ".jpg": "gardée avec sa collection",
		"images/" + c1 + "-" + c2 + ".jpg": "restée d’un envoi interrompu",
	}
	for name, v := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run, _ := start(t, extension.Env{Data: data, Media: media})
	_, body := get(t, run, "/collections")
	contains(t, body, "Bonne", "3 de vos collections sont illisibles")
	if code, body := get(t, run, "/collections/"+c2); code != http.StatusConflict || !strings.Contains(body, "gardé tel quel") {
		t.Fatal(code, body)
	}
	if code, _, _ := submit(t, run, "/collections/"+c2+"/supprimer", url.Values{"revision": {"1"}}); code != http.StatusConflict {
		t.Fatal(code)
	}
	if err := run.(*running).createManual(c2, "Neuve", ""); !errors.Is(err, errManualBroken) {
		t.Fatal(err)
	}
	for name, v := range files {
		got, err := os.ReadFile(filepath.Join(dir, name))
		swept := name == ".essai.tmp" || strings.HasPrefix(name, "images/"+c1)
		if swept != (err != nil) || (!swept && string(got) != v) {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

// A file moved is followed only when nothing else could be it; otherwise the
// film keeps its place, said not found, and the user says which one it is.
func TestManualFollowsMoves(t *testing.T) {
	film := func(id, title string, size int64, at int64) Film {
		return Film{ID: id, Title: title, Size: size, Modified: time.Unix(at, 0)}
	}
	const a, b, x, y = "00000000000000aa", "00000000000000bb", "0000000000000011", "0000000000000022"
	for name, c := range map[string]struct {
		before, after []Film
		problem       string
		want          string
	}{
		"moved":          {[]Film{film(a, "A", 5, 9), film(b, "B", 6, 9)}, []Film{film(x, "A2", 5, 9), film(b, "B", 6, 9)}, "", x + "," + b},
		"another size":   {[]Film{film(a, "A", 5, 9), film(b, "B", 6, 9)}, []Film{film(x, "A", 7, 9), film(b, "B", 6, 9)}, "", a + "," + b},
		"two could be":   {[]Film{film(a, "A", 5, 9), film(b, "B", 6, 9)}, []Film{film(x, "A", 5, 9), film(y, "A", 5, 9), film(b, "B", 6, 9)}, "", a + "," + b},
		"two are gone":   {[]Film{film(a, "A", 5, 9), film(b, "B", 5, 9)}, []Film{film(x, "A", 5, 9)}, "", a + "," + b},
		"empty file":     {[]Film{film(a, "A", 0, 9), film(b, "B", 6, 9)}, []Film{film(x, "A", 0, 9), film(b, "B", 6, 9)}, "", a + "," + b},
		"scan not whole": {[]Film{film(a, "A", 5, 9), film(b, "B", 6, 9)}, []Film{film(x, "A2", 5, 9), film(b, "B", 6, 9)}, "partiel", a + "," + b},
	} {
		t.Run(name, func(t *testing.T) {
			r := &running{env: extension.Env{Data: t.TempDir(), Log: log.Default()}, limits: defaultLimits, added: map[string]addedFilm{}}
			r.loadManual()
			scan(r, c.before, "")
			if err := r.createManual(c1, "C", a); err != nil {
				t.Fatal(err)
			}
			if _, err := r.addFilms(c1, 1, []string{b}); err != nil {
				t.Fatal(err)
			}
			scan(r, c.after, c.problem)
			if got := membersOf(r); got != c.want {
				t.Fatal(got)
			}
			if c.problem != "" {
				// The next whole scan decides: followed, or back in place.
				scan(r, c.after, "")
				if got := membersOf(r); got != x+","+b {
					t.Fatal("not followed later", got)
				}
			}
		})
	}
	t.Run("back after a partial scan", func(t *testing.T) {
		r := &running{env: extension.Env{Data: t.TempDir(), Log: log.Default()}, limits: defaultLimits, added: map[string]addedFilm{}}
		r.loadManual()
		scan(r, []Film{film(a, "A", 5, 9)}, "")
		_ = r.createManual(c1, "C", a)
		scan(r, []Film{film(x, "Copie", 5, 9)}, "partiel")
		scan(r, []Film{film(a, "A", 5, 9), film(x, "Copie", 5, 9)}, "")
		if got := membersOf(r); got != a {
			t.Fatal(got)
		}
	})
	t.Run("write refused, then done", func(t *testing.T) {
		r := &running{env: extension.Env{Data: t.TempDir(), Log: log.New(io.Discard, "", 0)}, limits: defaultLimits, added: map[string]addedFilm{}}
		r.loadManual()
		scan(r, []Film{film(a, "A", 5, 9)}, "")
		_ = r.createManual(c1, "C", a)
		file := filepath.Join(r.env.Data, manualDir, c1+".json")
		raw, _ := os.ReadFile(file)
		_ = os.Remove(file)
		_ = os.Mkdir(file, 0o700)
		_ = os.WriteFile(filepath.Join(file, "x"), nil, 0o600)
		scan(r, []Film{film(x, "A", 5, 9)}, "")
		if got := membersOf(r); got != a {
			t.Fatal(got)
		}
		if on, _, _ := r.loadAdded(); len(on) != 1 || on[a].Size != 5 {
			t.Fatal("dates written before the collections followed", on)
		}
		_ = os.RemoveAll(file)
		_ = os.WriteFile(file, raw, 0o600)
		scan(r, []Film{film(x, "A", 5, 9)}, "")
		if on, _, _ := r.loadAdded(); membersOf(r) != x || on[x].Size != 5 {
			t.Fatal(membersOf(r), on)
		}
	})
}

// scan does what index does once the media folder was read.
func scan(r *running, found []Film, problem string) {
	r.scan.Lock()
	defer r.scan.Unlock()
	r.settle(found, r.noteAdded(found, time.Unix(50, 0)), time.Unix(50, 0), problem)
}

func membersOf(r *running) string {
	c, _ := r.manual.get(c1)
	var out []string
	for _, m := range c.Films {
		out = append(out, m.ID)
	}
	return strings.Join(out, ",")
}

// A film not found keeps its place and is found again by hand, everywhere.
func TestManualFilmFoundAgain(t *testing.T) {
	media, ids := fourFilms(t)
	run, _ := start(t, extension.Env{Media: media})
	making(t, run, c1, "Une", ids["Alpha"], ids["Bravo"], ids["Charlie"])
	making(t, run, c2, "Deux", ids["Bravo"])
	// Renamed and converted: neither its name nor its size says it is the same.
	delete(media, "Bravo (2001)/f.mp4")
	media["Nouveau/Bravo (2001).mkv"] = &fstest.MapFile{Data: []byte("tout autre"), ModTime: time.Unix(9, 0)}
	post(t, run, "/reindex", nil)
	_, body := get(t, run, "/collections/"+c1)
	contains(t, body, "1 film introuvable", "Introuvable", c1+"/retrouver?film="+ids["Bravo"])
	if got := strings.Join(titlesOf(body), ","); got != "Alpha,Bravo,Charlie" {
		t.Fatal(got)
	}
	_, body = get(t, run, "/collections/"+c1+"/retrouver?film="+ids["Bravo"])
	by := between(body, `name="par" value="`, `"`)
	if !filmID.MatchString(by) || by == ids["Bravo"] {
		t.Fatal(body)
	}
	if _, _, to := submit(t, run, "/collections/"+c1+"/retrouver", url.Values{"revision": {"2"}, "film": {ids["Bravo"]}, "par": {by}}); !strings.HasSuffix(to, "etat=retrouve") {
		t.Fatal(to)
	}
	for id, place := range map[string]int{c1: 1, c2: 0} {
		if c, _ := run.(*running).manual.get(id); c.place(by) != place || c.place(ids["Bravo"]) >= 0 {
			t.Fatal(id, c.Films)
		}
	}
}

// The user's collections do not depend on the switch of the automatic ones,
// and both are shown together by title.
func TestManualBesideAutomatic(t *testing.T) {
	media, ids := sagaMedia(t)
	run, _ := start(t, extension.Env{Media: media, Services: player{}})
	making(t, run, c1, "Mes films", ids["Premier"], ids["Seul"])
	making(t, run, c2, "Avant tout", ids["Second"])
	_, body := get(t, run, "/collections")
	contains(t, body, "Vos collections", "Un seul film")
	if got := strings.Join(titlesOf(between(body, `id="collections-sagas"`, "</ul>")), ","); got != "Avant tout,Mes films,La Saga : Intégrale" && got != "Avant tout,La Saga : Intégrale,Mes films" {
		t.Fatal(got)
	}
	_, body = get(t, run, "/collections?origine=manuelles")
	contains(t, body, "Mes films", "Avant tout")
	lacks(t, body, "La Saga")
	_, body = get(t, run, "/collections?origine=automatiques")
	contains(t, body, "La Saga")
	lacks(t, body, "Mes films")
	// A film is in its saga and in a collection of the user: both filter it.
	_, body = get(t, run, "/bibliotheque?collection=tmdb:1&collection="+manualKind+":"+c1)
	contains(t, body, "Premier")
	submit(t, run, "/reglages/collections", url.Values{"revision": {"0"}, "etat": {"desactivees"}})
	_, body = get(t, run, "/collections")
	contains(t, body, "Mes films", "Avant tout", `<a href="collections" aria-current="page">Collections</a>`)
	lacks(t, body, "La Saga")
	if code, _ := get(t, run, "/collections/"+c1); code != 200 {
		t.Fatal(code)
	}
	if code, body, _ := submit(t, run, "/collections/"+c1+"/modifier", url.Values{"revision": {"2"}, "titre": {"T"}, "tri": {""}, "description": {""}}); code != 303 {
		t.Fatal(code, body)
	}
}

// From the page of a film: added, removed, or in a new collection.
func TestManualFromFilm(t *testing.T) {
	media, ids := fourFilms(t)
	run, _ := start(t, extension.Env{Media: media})
	making(t, run, c1, "Une", ids["Bravo"])
	page := "/fiche/" + ids["Alpha"]
	_, body := get(t, run, page)
	contains(t, body, `value="ajouter:`+c1+`:2"`, `name="film" value="`+ids["Alpha"]+`"`)
	lacks(t, body, `id="dans-collections"`)
	if _, _, to := submit(t, run, page+"/collections", url.Values{"choix": {"ajouter:" + c1 + ":2"}}); !strings.HasSuffix(to, "?etat=collection-ajout") {
		t.Fatal(to)
	}
	_, body = get(t, run, page)
	contains(t, body, `value="retirer:`+c1+`:3"`, `<a href="../collections/`+c1+`">Une</a>`)
	if code, body, _ := submit(t, run, page+"/collections", url.Values{"choix": {"retirer:" + c1 + ":2"}}); code != http.StatusConflict || !strings.Contains(body, errManualOld.Error()) || !strings.Contains(body, `<a href="../../collections/`+c1+`">`) {
		t.Fatal(code, body)
	}
	if _, _, to := submit(t, run, page+"/collections", url.Values{"choix": {"retirer:" + c1 + ":3"}}); !strings.HasSuffix(to, "?etat=collection-retrait") || manualOrder(run, c1) != "Bravo" {
		t.Fatal(to, manualOrder(run, c1))
	}
	if _, _, to := submit(t, run, "/collections/creer", url.Values{"id": {c2}, "titre": {"Deux"}, "film": {ids["Alpha"]}}); !strings.HasSuffix(to, ids["Alpha"]+"?etat=collection-creee") || manualOrder(run, c2) != "Alpha" {
		t.Fatal(to, manualOrder(run, c2))
	}
}

// Of changes made at once from the same page, one is done and the others are
// refused; those of other collections go on.
func TestManualAtOnce(t *testing.T) {
	media, ids := fourFilms(t)
	run, data := start(t, extension.Env{Media: media})
	making(t, run, c1, "Une", ids["Alpha"], ids["Bravo"], ids["Charlie"])
	r := run.(*running)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for i := range 8 {
		wg.Go(func() {
			_, err := r.moveFilm(c1, 2, ids["Alpha"], 1+i%2)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				done++
			} else if !errors.Is(err, errManualOld) {
				t.Error(err)
			}
		})
		wg.Go(func() { get(t, run, "/collections"); get(t, run, "/bibliotheque") })
		wg.Go(func() {
			if err := r.createManual(fmt.Sprintf("%016x", i+1), "N", ids["Delta"]); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if done != 1 || revisionOf(run, c1) != "3" {
		t.Fatal(done, revisionOf(run, c1))
	}
	raw, _ := os.ReadFile(filepath.Join(data, manualDir, c1+".json"))
	on, ok := parseManual(c1, raw)
	if now, _ := r.manual.get(c1); !ok || on.Revision != 3 || on.Films[0] != now.Films[0] {
		t.Fatal(string(raw))
	}
}
