package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mosaune/internal/extension"
)

const saga12Pictures = `{"id":12,"posters":[{"file_path":"/en.jpg","iso_639_1":"en"},{"file_path":"/muet.jpg","iso_639_1":null},{"file_path":"/fr.jpg","iso_639_1":"fr"},{"file_path":"/../cle.json"},{"file_path":"/fr2.jpg","iso_639_1":"fr"}],
"backdrops":[{"file_path":"/fond-fr.jpg","iso_639_1":"fr"},{"file_path":"/fond.jpg","iso_639_1":null}]}`

func picturesRun(t *testing.T) (*running, *fakeTMDB, *services, string) {
	t.Helper()
	data, lib := t.TempDir(), &services{}
	lib.add("a", "Film d'essai", 2026)
	run, f := sagaRun(t, data, lib, map[string]string{"12": saga12, "12/images": saga12Pictures})
	run.sagasPass(context.Background(), false)
	return run, f, lib, data
}

func names12(p extension.CollectionPictures) string {
	var out []string
	for _, l := range [][]extension.CollectionPicture{p.Posters, p.Backdrops} {
		for _, x := range l {
			out = append(out, x.Name)
		}
		out = append(out, "|")
	}
	return strings.Join(out, " ")
}

func ask12(run *running) (extension.CollectionPictures, error) {
	return run.CollectionPictures(context.Background(), extension.KindFilm, "tmdb:12")
}

func TestSagaPictures(t *testing.T) {
	run, f, lib, data := picturesRun(t)
	// The pages never ask for them.
	oneSaga(run)
	run.Collections(context.Background(), extension.KindFilm, []string{"tmdb:12"})
	run.CollectionPicture(extension.KindFilm, "tmdb:12", "fr.jpg", false)
	if n := f.pictures.Load(); n != 0 {
		t.Fatalf("%d calls", n)
	}
	p, err := ask12(run)
	if err != nil || names12(p) != "fr.jpg fr2.jpg muet.jpg en.jpg | fond.jpg fond-fr.jpg |" || p.Note != "" {
		t.Fatal(names12(p), err)
	}
	if a, b := p.Posters[0], p.Backdrops[0]; a.Image != "/x/tmdb/affiche/w185/fr.jpg" || a.Label != "Affiche 1 (fr)" || b.Image != "/x/tmdb/affiche/w300/fond.jpg" || b.Label != "Fond 1" {
		t.Fatalf("%+v %+v", a, b)
	}
	// Kept: also after a restart, without a key.
	_ = run.Close()
	run = start(t, f, data, lib)
	if p, err = ask12(run); err != nil || len(p.Posters) != 4 || f.pictures.Load() != 1 {
		t.Fatal(err, f.pictures.Load())
	}
	for _, id := range []string{"tmdb:012", "autre:12", "tmdb:0", ""} {
		if _, err := run.CollectionPictures(context.Background(), extension.KindFilm, id); err != extension.ErrNoPictures {
			t.Fatal(id, err)
		}
	}
	for name, want := range map[string]string{"x.jpg": "/x/tmdb/affiche/w780/x.jpg", "../cle.json": "", "x.svg": "", "": ""} {
		if got := run.CollectionPicture(extension.KindFilm, "tmdb:12", name, true); got != want {
			t.Fatal(name, got)
		}
	}

	// A month old: asked again; without an answer, the old list, said so.
	name := filepath.Join(data, sagaPicturesDir, sagaName(12))
	raw, _ := os.ReadFile(name)
	at, _, _ := strings.Cut(strings.SplitN(string(raw), `"fetched":"`, 2)[1], `"`)
	old := strings.Replace(string(raw), at, time.Now().Add(-foundTTL).UTC().Format(time.RFC3339), 1)
	age := func() { _ = os.WriteFile(name, []byte(old), 0o600) }
	age()
	f.mu.Lock()
	f.sagas["12/images"] = ""
	f.mu.Unlock()
	if p, err = ask12(run); err != nil || len(p.Posters) != 4 || !strings.Contains(p.Note, "mise à jour impossible") || f.pictures.Load() != 2 {
		t.Fatal(err, p.Note, f.pictures.Load())
	}
	f.mu.Lock()
	f.sagas["12/images"] = `{"id":12,"posters":[{"file_path":"/neuve.jpg"}],"backdrops":[]}`
	f.mu.Unlock()
	if p, err = ask12(run); err != nil || names12(p) != "neuve.jpg | |" || p.Note != "" {
		t.Fatal(names12(p), p.Note, err)
	}
	// Without a key: an old list, or the reason.
	age()
	if err := run.writeKey(run.session().rev, nil); err != nil {
		t.Fatal(err)
	}
	if p, err = ask12(run); err != nil || p.Note == "" {
		t.Fatal(err)
	}
	_ = os.WriteFile(name, []byte("{"), 0o600)
	if _, err = ask12(run); err != errNoKey {
		t.Fatal(err)
	}
}

// An answer without its two lists replaces nothing; two empty lists do.
func TestSagaPicturesIncomplete(t *testing.T) {
	run, f, _, data := picturesRun(t)
	name := filepath.Join(data, sagaPicturesDir, sagaName(12))
	answer := func(body string) {
		f.mu.Lock()
		f.sagas["12/images"] = body
		f.mu.Unlock()
	}
	answer(`{"id":12}`)
	if _, err := ask12(run); err != errIncomplete {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); err == nil {
		t.Fatal("kept")
	}
	answer(saga12Pictures)
	if p, err := ask12(run); err != nil || len(p.Posters) != 4 {
		t.Fatal(err)
	}
	s, _ := run.readPictures(12)
	s.Fetched = time.Now().Add(-foundTTL - time.Hour)
	old, _ := json.Marshal(s)
	if err := os.WriteFile(name, old, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"id":12}`, `{"id":12,"posters":null,"backdrops":null}`, `{"id":12,"posters":[]}`, `{"id":12,"posters":null,"backdrops":[]}`, `{"id":13,"posters":[],"backdrops":[]}`} {
		answer(body)
		p, err := ask12(run)
		now, _ := os.ReadFile(name)
		if err != nil || len(p.Posters) != 4 || len(p.Backdrops) != 2 || !strings.Contains(p.Note, "mise à jour impossible") || string(now) != string(old) {
			t.Fatal(body, names12(p), p.Note, err)
		}
	}
	answer(`{"id":12,"posters":[],"backdrops":[]}`)
	if p, err := ask12(run); err != nil || names12(p) != "| |" || p.Note != "" {
		t.Fatal(names12(p), p.Note, err)
	}
	calls := f.pictures.Load()
	if _, err := ask12(run); err != nil || f.pictures.Load() != calls {
		t.Fatal("asked again", err)
	}
}

// French posters are kept whatever comes before them.
func TestSagaPicturesLimit(t *testing.T) {
	run, f, _, _ := picturesRun(t)
	var list []string
	for i := range 60 {
		list = append(list, fmt.Sprintf(`{"file_path":"/en%d.jpg","iso_639_1":"en"}`, i))
	}
	list = append(list, `{"file_path":"/fr.jpg","iso_639_1":"fr"}`)
	f.mu.Lock()
	f.sagas["12/images"] = `{"id":12,"posters":[` + strings.Join(list, ",") + `],"backdrops":[]}`
	f.mu.Unlock()
	if p, err := ask12(run); err != nil || len(p.Posters) != maxImages || p.Posters[0].Name != "fr.jpg" || p.Posters[1].Name != "en0.jpg" {
		t.Fatal(names12(p), err)
	}
}

// holdPictures makes the next call wait.
func holdPictures(f *fakeTMDB) (hold, seen chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hold, f.seen = make(chan struct{}), make(chan struct{})
	return f.hold, f.seen
}

func (f *fakeTMDB) goOn(hold chan struct{}) {
	f.mu.Lock()
	f.hold = nil
	f.mu.Unlock()
	close(hold)
}

// Both tabs, opened quickly and left: one call, whose answer is kept.
func TestSagaPicturesOnce(t *testing.T) {
	run, f, _, _ := picturesRun(t)
	hold, seen := holdPictures(f)
	ctx, leave := context.WithCancel(context.Background())
	left := make(chan error)
	go func() { _, err := run.CollectionPictures(ctx, extension.KindFilm, "tmdb:12"); left <- err }()
	<-seen
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if p, err := ask12(run); err != nil || len(p.Posters) != 4 {
				t.Error(err)
			}
		})
	}
	leave()
	if err := <-left; err != context.Canceled {
		t.Fatal(err)
	}
	f.goOn(hold)
	wg.Wait()
	for range 8 {
		wg.Go(func() { _, _ = ask12(run) })
	}
	wg.Wait()
	if n := f.pictures.Load(); n != 1 {
		t.Fatalf("%d calls", n)
	}
}

// The key removed while TMDB answers: nothing is kept. Hidden: not asked.
func TestSagaPicturesGivenUp(t *testing.T) {
	run, f, lib, data := picturesRun(t)
	lib.hide("tmdb:12", true)
	if _, err := ask12(run); err == nil || f.pictures.Load() != 0 {
		t.Fatal(err, f.pictures.Load())
	}
	lib.hide("tmdb:12", false)
	hold, seen := holdPictures(f)
	done := make(chan error)
	go func() { _, err := ask12(run); done <- err }()
	<-seen
	if err := run.writeKey(run.session().rev, nil); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != errKeyChanged {
		t.Fatal(err)
	}
	f.goOn(hold)
	if _, err := os.Stat(filepath.Join(data, sagaPicturesDir, sagaName(12))); err == nil {
		t.Fatal("kept")
	}
	// Closed during a call: it does not wait for TMDB.
	setTestKey(t, run, goodV3)
	hold, seen = holdPictures(f)
	go func() { _, err := ask12(run); done <- err }()
	<-seen
	_ = run.Close()
	if err := <-done; err == nil {
		t.Fatal("answered")
	}
	f.goOn(hold)
}

// The title of the user is that of the page of a film too.
func TestSagaTitleOfUser(t *testing.T) {
	lib := &services{}
	lib.add("a", "Film d'essai", 2026)
	run, _ := sagaRun(t, t.TempDir(), lib, nil)
	d, _, _, err := run.load(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	c := *d
	coll := *d.Collection
	coll.ID, c.Collection = 77, &coll
	v := view{Element: "films/a"}
	run.fill(&v, &c, filmState{ID: 42})
	if v.Collection != "Titre choisi" || !strings.HasSuffix(v.CollectionHref, "tmdb:77") {
		t.Fatal(v.Collection, v.CollectionHref)
	}
}
