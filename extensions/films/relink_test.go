package films

import (
	"errors"
	"io"
	"log"
	"maps"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaune/internal/extension"
)

const (
	filmA = "00000000000000aa"
	filmX = "0000000000000011"
	filmY = "0000000000000022"
)

func fileOf(id string, size, at int64) Film {
	return Film{ID: id, Title: "F" + id[14:], Size: size, Modified: time.Unix(at, 0)}
}

// bare is the extension without its pages, on a folder that may be read again.
func bare(t *testing.T, data string) *running {
	t.Helper()
	r := &running{env: extension.Env{Data: data, Log: log.New(io.Discard, "", 0)}, limits: defaultLimits}
	added, _, err := r.readAdded()
	if err != nil {
		t.Fatal(err)
	}
	r.added, r.before, r.seen = added.Films, added.Before, added.Seen
	r.loadManual()
	return r
}

func refs(t *testing.T, r *running, id string) string {
	t.Helper()
	c, _ := r.manual.get(id)
	if c == nil {
		return "none"
	}
	var out []string
	for _, m := range c.Films {
		out = append(out, m.ID[14:])
	}
	return strings.Join(out, ",")
}

// block makes the writes of a collection fail, until the function returned
// is called.
func block(t *testing.T, r *running, name string) (unblock func()) {
	t.Helper()
	path := filepath.Join(r.env.Data, manualDir, name)
	aside := filepath.Join(r.env.Data, "aside-"+name)
	had := os.Rename(path, aside) == nil
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if had {
			if err := os.Rename(aside, path); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// What a scan that was not whole suggested decides nothing: the next whole
// one is compared with the state before, even after a restart.
func TestMoveDecidedByWholeScan(t *testing.T) {
	was := fileOf(filmA, 5, 9)
	for name, c := range map[string]struct {
		whole []Film
		want  string
	}{
		"still the only one": {[]Film{fileOf(filmX, 5, 9)}, "11"},
		"two could be":       {[]Film{fileOf(filmX, 5, 9), fileOf(filmY, 5, 9)}, "aa"},
		"another file":       {[]Film{fileOf(filmX, 25, 19)}, "aa"},
		"gone":               {nil, "aa"},
		"moved once more":    {[]Film{fileOf(filmY, 5, 9)}, "22"},
		"back":               {[]Film{was, fileOf(filmX, 5, 9)}, "aa"},
	} {
		for _, restart := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				r := bare(t, t.TempDir())
				scan(r, []Film{was}, "")
				if err := r.createManual(c1, "C", filmA); err != nil {
					t.Fatal(err)
				}
				scan(r, []Film{fileOf(filmX, 5, 9)}, "partiel")
				if got := refs(t, r, c1); got != "aa" {
					t.Fatal("decided by a partial scan", got)
				}
				if restart {
					r = bare(t, r.env.Data)
				}
				scan(r, c.whole, "")
				if got := refs(t, r, c1); got != c.want {
					t.Fatal(got)
				}
				if r.before != nil {
					t.Fatal("still waiting")
				}
				if name == "another file" {
					// The film is still known: found later, it is followed.
					scan(r, append(c.whole, fileOf(filmY, 5, 9)), "")
					if got := refs(t, r, c1); got != "22" {
						t.Fatal("no longer known", got)
					}
				}
			})
		}
	}
}

// A replacement written in part is finished: at the next change, scan or
// start, with what the other collections became, and once only.
func TestReplacementFinished(t *testing.T) {
	begin := func(t *testing.T) (*running, func()) {
		r := bare(t, t.TempDir())
		scan(r, []Film{fileOf(filmA, 5, 9), fileOf("00000000000000bb", 6, 9)}, "")
		for _, id := range []string{c1, c2} {
			if err := r.createManual(id, "C", filmA); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := r.addFilms(c2, 1, []string{"00000000000000bb"}); err != nil {
			t.Fatal(err)
		}
		scan(r, []Film{fileOf(filmX, 77, 33), fileOf("00000000000000bb", 6, 9)}, "")
		unblock := block(t, r, c2+".json")
		if err := r.replaceFilm(c1, 1, filmA, filmX); !errors.Is(err, errManualLater) {
			t.Fatal(err)
		}
		if refs(t, r, c1) != "11" || refs(t, r, c2) != "aa,bb" {
			t.Fatal(refs(t, r, c1), refs(t, r, c2))
		}
		return r, unblock
	}
	check := func(t *testing.T, r *running, want string) {
		t.Helper()
		again := bare(t, r.env.Data)
		for _, r := range []*running{r, again} {
			if refs(t, r, c1) != "11" || refs(t, r, c2) != want {
				t.Fatal(refs(t, r, c1), refs(t, r, c2))
			}
		}
		if _, err := os.Stat(filepath.Join(r.env.Data, manualDir, relinkFile)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("still to be done", err)
		}
	}
	t.Run("start", func(t *testing.T) {
		r, unblock := begin(t)
		unblock()
		check(t, bare(t, r.env.Data), "11,bb")
	})
	t.Run("scan", func(t *testing.T) {
		r, unblock := begin(t)
		unblock()
		scan(r, r.films, "partiel")
		check(t, r, "11,bb")
	})
	t.Run("next change", func(t *testing.T) {
		r, unblock := begin(t)
		// Nothing gets ahead of it: neither this collection, still refused…
		if _, err := r.removeFilm(c2, 2, filmA); !errors.Is(err, errManualPending) {
			t.Fatal(err)
		}
		// …nor a page shown before it was finished; the others go on.
		if _, err := r.writeManual(c1, 2, func(c *savedCollection) error { c.Title = "Autre"; return nil }); err != nil {
			t.Fatal(err)
		}
		unblock()
		if _, err := r.removeFilm(c2, 2, filmA); !errors.Is(err, errManualOld) {
			t.Fatal(err)
		}
		if _, err := r.removeFilm(c2, 3, "00000000000000bb"); err != nil {
			t.Fatal(err)
		}
		check(t, r, "11")
		if c, _ := r.manual.get(c1); c.Title != "Autre" {
			t.Fatal("a change of the user was lost")
		}
	})
	t.Run("once only", func(t *testing.T) {
		r, unblock := begin(t)
		name := filepath.Join(r.env.Data, manualDir, relinkFile)
		todo, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		unblock()
		scan(r, append(r.films, fileOf(filmA, 5, 9)), "")
		// The old file is back, and put again in the collection. An
		// interruption had left what was already done.
		if _, err := r.addFilms(c2, 3, []string{filmA}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, todo, 0o600); err != nil {
			t.Fatal(err)
		}
		check(t, bare(t, r.env.Data), "11,bb,aa")
	})
	t.Run("deleted meanwhile", func(t *testing.T) {
		r, unblock := begin(t)
		unblock()
		_ = os.Remove(filepath.Join(r.env.Data, manualDir, c2+".json"))
		check(t, bare(t, r.env.Data), "none")
	})
	t.Run("chosen twice", func(t *testing.T) {
		r, unblock := begin(t)
		// The film chosen moves before the end.
		scan(r, []Film{fileOf(filmY, 77, 33), fileOf("00000000000000bb", 6, 9)}, "")
		if refs(t, r, c1) != "22" || refs(t, r, c2) != "aa,bb" {
			t.Fatal(refs(t, r, c1), refs(t, r, c2))
		}
		unblock()
		if again := bare(t, r.env.Data); refs(t, again, c1) != "22" || refs(t, again, c2) != "22,bb" {
			t.Fatal(refs(t, again, c1), refs(t, again, c2))
		}
	})
	t.Run("not written down", func(t *testing.T) {
		r := bare(t, t.TempDir())
		scan(r, []Film{fileOf(filmA, 5, 9)}, "")
		_ = r.createManual(c1, "C", filmA)
		unblock := block(t, r, relinkFile)
		scan(r, []Film{fileOf(filmX, 5, 9)}, "")
		if got := refs(t, r, c1); got != "aa" {
			t.Fatal(got)
		}
		if err := r.replaceFilm(c1, 1, filmA, filmX); err == nil || errors.Is(err, errManualLater) || refs(t, r, c1) != "aa" {
			t.Fatal(err, refs(t, r, c1))
		}
		unblock()
		r = bare(t, r.env.Data)
		scan(r, []Film{fileOf(filmX, 5, 9)}, "")
		if got := refs(t, r, c1); got != "11" {
			t.Fatal("not followed later", got)
		}
	})
	t.Run("unreadable", func(t *testing.T) {
		r, unblock := begin(t)
		unblock()
		name := filepath.Join(r.env.Data, manualDir, relinkFile)
		if err := os.WriteFile(name, []byte(`{"format":1,"coll`), 0o600); err != nil {
			t.Fatal(err)
		}
		again := bare(t, r.env.Data)
		if raw, err := os.ReadFile(name + ".illisible"); err != nil || len(raw) == 0 || refs(t, again, c2) != "aa,bb" {
			t.Fatal(err, refs(t, again, c2))
		}
	})
}

// Texts changed by another page are never written over by accident: a field
// left alone follows them, one changed on both sides asks.
func TestManualTextsChangedElsewhere(t *testing.T) {
	media, _ := fourFilms(t)
	run, _ := start(t, extension.Env{Media: media})
	making(t, run, c1, "Titre", idOf(t, media, "Alpha"))
	at := "/collections/" + c1 + "/modifier"
	form := func(revision, title, sorted, text string) url.Values {
		return url.Values{"revision": {revision}, "titre": {title}, "tri": {sorted}, "description": {text}, "titre-vu": {"Titre"}, "tri-vu": {""}, "description-vu": {""}}
	}
	_, body := get(t, run, at)
	contains(t, body, `name="titre-vu" value="Titre"`, `name="tri-vu" value=""`)
	if _, _, to := submit(t, run, at, form("2", "Titre d’ailleurs", "Ailleurs", "Ligne 1\r\nLigne 2")); !strings.HasSuffix(to, "etat=enregistree") {
		t.Fatal(to)
	}
	code, body, _ := submit(t, run, at, form("2", "Mon titre", "", ""))
	if code != 409 {
		t.Fatal(code)
	}
	contains(t, body, `name="titre" value="Mon titre"`, `name="titre-vu" value="Titre d’ailleurs"`, "Enregistré entre-temps :", `name="tri" value="Ailleurs"`, "Ligne 1\nLigne 2</textarea>", `name="revision" value="3"`)
	if n := strings.Count(body, "Enregistré entre-temps :"); n != 1 {
		t.Fatal(n, body)
	}
	c, _ := run.(*running).manual.get(c1)
	if c.Title != "Titre d’ailleurs" || c.SortTitle != "Ailleurs" || c.Revision != 3 {
		t.Fatal(c)
	}
	// Without what was seen, every difference asks.
	old := form("2", "Titre", "", "")
	for _, n := range []string{"titre-vu", "tri-vu", "description-vu"} {
		old.Del(n)
	}
	_, body, _ = submit(t, run, at, old)
	if n := strings.Count(body, "Enregistré entre-temps :"); n != 3 {
		t.Fatal(n)
	}
	// Part of them only: not a form of ours.
	old.Set("titre-vu", "Titre")
	if code, _, _ := submit(t, run, at, old); code != 400 {
		t.Fatal(code)
	}
}

// A film moved twice is followed to its last place by a collection that
// could be neither written nor read meanwhile, and the others it has too.
func TestMovedTwiceWhileUnreadable(t *testing.T) {
	const filmB, filmZ = "00000000000000bb", "0000000000000033"
	for _, restarts := range []int{0, 1, 2} {
		r := bare(t, t.TempDir())
		scan(r, []Film{fileOf(filmA, 5, 9), fileOf(filmB, 6, 9)}, "")
		for _, id := range []string{c1, c2} {
			if err := r.createManual(id, "C", filmA); err != nil {
				t.Fatal(err)
			}
			if _, err := r.addFilms(id, 1, []string{filmB}); err != nil {
				t.Fatal(err)
			}
		}
		unblock := block(t, r, c2+".json")
		scan(r, []Film{fileOf(filmX, 5, 9), fileOf(filmB, 6, 9)}, "")
		if restarts > 0 {
			r = bare(t, r.env.Data)
		}
		scan(r, []Film{fileOf(filmY, 5, 9), fileOf(filmZ, 6, 9)}, "")
		if restarts > 1 {
			r = bare(t, r.env.Data)
			scan(r, r.films, "")
			scan(r, []Film{fileOf(filmY, 5, 9), fileOf(filmZ, 6, 9)}, "")
		}
		unblock()
		r = bare(t, r.env.Data)
		if a, b := refs(t, r, c1), refs(t, r, c2); a != "22,33" || b != "22,33" || len(r.manual.pending) != 0 {
			t.Error(restarts, a, b, r.manual.pending)
		}
	}
}

// The dates suppose a move sooner than the collections do; the next whole
// scan gives them back when it was not one.
func TestDatesToldAgain(t *testing.T) {
	a, x, y := fileOf(filmA, 5, 9), fileOf(filmX, 5, 9), fileOf(filmY, 5, 9)
	for name, c := range map[string]struct {
		partial [][]Film // at 200, 210…
		whole   []Film   // at 300
		want    map[string]int64
	}{
		"moved":              {[][]Film{{x}}, []Film{x}, map[string]int64{filmX: 100}},
		"a copy":             {[][]Film{{x}}, []Film{a, x}, map[string]int64{filmA: 100, filmX: 200}},
		"copy already told":  {[][]Film{{x}, {a, x}}, []Film{a, x}, map[string]int64{filmA: 100, filmX: 200}},
		"back alone":         {[][]Film{{x}}, []Film{a}, map[string]int64{filmA: 100}},
		"two could be":       {[][]Film{{x}}, []Film{x, y}, map[string]int64{filmA: 100, filmX: 200, filmY: 300}},
		"moved twice":        {[][]Film{{x}, {y}}, []Film{y}, map[string]int64{filmY: 100}},
		"copy itself moved":  {[][]Film{{x}, {y}}, []Film{a, y}, map[string]int64{filmA: 100, filmY: 200}},
		"copy moved by then": {[][]Film{{x}}, []Film{a, y}, map[string]int64{filmA: 100, filmY: 200}},
		"original back":      {[][]Film{{x}, {a}}, []Film{a, x}, map[string]int64{filmA: 100, filmX: 200}},
		"in turn":            {[][]Film{{x}, {a}, {x}, {a}}, []Film{a, x}, map[string]int64{filmA: 100, filmX: 200}},
		"three in turn":      {[][]Film{{x}, {y}, {a}}, []Film{a, x, y}, map[string]int64{filmA: 100, filmX: 200, filmY: 210}},
		"three, one gone":    {[][]Film{{x}, {y}, {x}}, []Film{a, x}, map[string]int64{filmA: 100, filmX: 200}},
		"original kept":      {[][]Film{{x}, {a}}, []Film{a}, map[string]int64{filmA: 100}},
		"moved after all":    {[][]Film{{x}, {a}}, []Film{x}, map[string]int64{filmX: 100}},
		"new, not certain":   {[][]Film{{a, fileOf(filmX, 7, 7)}, {a, fileOf(filmY, 7, 7)}}, []Film{a, fileOf(filmY, 7, 7)}, map[string]int64{filmA: 100, filmY: 200}},
	} {
		for _, restart := range []bool{false, true} {
			r := bare(t, t.TempDir())
			again := func() {
				if restart {
					r = bare(t, r.env.Data)
				}
			}
			scanAt(r, 100, []Film{a}, "")
			for i, found := range c.partial {
				again()
				scanAt(r, 200+int64(i)*10, found, "partiel")
			}
			again()
			scanAt(r, 300, c.whole, "")
			r = bare(t, r.env.Data)
			got := map[string]int64{}
			for id, f := range r.added {
				got[id] = f.Added.Unix()
			}
			if r.before != nil || len(r.seen) > 0 {
				t.Error(name, "still in doubt")
			}
			if !maps.Equal(got, c.want) {
				t.Error(name, restart, got)
			}
		}
	}
}

// Only what was written down is said recorded. The rest is refused, with
// what was typed.
func TestRefusedWhilePending(t *testing.T) {
	media, ids := fourFilms(t)
	run, _ := start(t, extension.Env{Media: media})
	r := run.(*running)
	const c3 = "00000000000000c3"
	for _, id := range []string{c1, c2, c3} {
		making(t, run, id, "Titre", ids["Bravo"])
	}
	delete(media, "Bravo (2001)/f.mp4")
	post(t, run, "/reindex", nil)
	unblock := block(t, r, c2+".json")
	replace := func(id, revision, by string) (int, string, string) {
		return submit(t, run, "/collections/"+id+"/retrouver", url.Values{"revision": {revision}, "film": {ids["Bravo"]}, "par": {ids[by]}})
	}
	code, body, _ := replace(c1, "2", "Alpha")
	if code != 500 || !strings.Contains(body, "Votre choix est enregistré") {
		t.Fatal(code, body)
	}
	refused := func(code int, body string) {
		t.Helper()
		if code != 409 || strings.Contains(body, "Votre choix est enregistré") || !strings.Contains(body, "votre demande n’est pas enregistrée") {
			t.Fatal(code, body)
		}
	}
	code, body, _ = replace(c2, "2", "Delta")
	refused(code, body)
	code, body, _ = submit(t, run, "/collections/"+c2+"/modifier", url.Values{"revision": {"2"}, "titre": {"Nouveau"}, "tri": {"Tri"}, "description": {"Texte"}, "titre-vu": {"Titre"}, "tri-vu": {""}, "description-vu": {""}})
	refused(code, body)
	contains(t, body, `value="Nouveau"`, `value="Tri"`, "Texte</textarea>", `name="revision" value="2"`)
	// Neither is it deleted: what waits would be lost with it.
	code, body, _ = submit(t, run, "/collections/"+c2+"/supprimer", url.Values{"revision": {"2"}})
	refused(code, body)
	if c, _ := r.manual.get(c2); c == nil || len(r.manual.pending) != 1 {
		t.Fatal(c, r.manual.pending)
	}
	unblock()
	after := bare(t, r.env.Data)
	for _, id := range []string{c1, c2, c3} {
		if c, _ := after.manual.get(id); c.Title != "Titre" || c.Films[0].ID != ids["Alpha"] {
			t.Error(id, c)
		}
	}
}

func TestManualFormUnreadable(t *testing.T) {
	media, _ := fourFilms(t)
	run, _ := start(t, extension.Env{Media: media})
	making(t, run, c1, "Titre", idOf(t, media, "Alpha"))
	for _, more := range []string{"&autre=%", "&%zz=1", "&a;b=1", "&autre=1", "&titre=Encore", "&description-vu=" + strings.Repeat("x", 70<<10)} {
		req := httptest.NewRequest("POST", "/collections/"+c1+"/modifier", strings.NewReader("revision=2&titre=Autre&tri=&description="+more))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		run.ServeHTTP(w, req)
		if c, _ := run.(*running).manual.get(c1); w.Code != 400 || c.Title != "Titre" || c.Revision != 2 {
			t.Errorf("%.20s: %d %v", more, w.Code, c)
		}
	}
}
