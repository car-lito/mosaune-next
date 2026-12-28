package tmdb

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// Two people named alike (Alex Martin, 501 and 502), each in other films
// of the library, and a director who never acts (600). All synthetic.
const (
	peopleFilm101 = `{"id":101,"title":"Premier","release_date":"2001-01-01","credits":{
"cast":[{"id":501,"name":"Alex Martin","character":"Le juge","profile_path":"/alex-un.jpg"},{"id":700,"name":"Dana Roche","character":""}],
"crew":[{"id":600,"name":"Camille Réal","job":"Director"}]}}`
	peopleFilm102 = `{"id":102,"title":"Second","release_date":"2002-01-01","credits":{
"cast":[{"id":502,"name":"Alex Martin","character":"Le pilote","profile_path":"/alex-deux.jpg"}],"crew":[]}}`
	peopleFilm103 = `{"id":103,"title":"Troisième","release_date":"2003-01-01","credits":{
"cast":[{"id":502,"name":"Alex Martin","character":"Le témoin"}],"crew":[]}}`
	person502 = `{"id":502,"name":"Alex Martin","biography":"Biographie d'essai.","birthday":"1970-03-01","place_of_birth":"Lyon","profile_path":"/alex-deux.jpg",
"movie_credits":{"cast":[{"id":102,"title":"Second","release_date":"2002-01-01","character":"Le pilote","popularity":5},
{"id":999,"title":"Hors bibliothèque","release_date":"2010-01-01","character":"Lui-même","popularity":9}],"crew":[]},
"images":{"profiles":[{"file_path":"/alex-deux.jpg"},{"file_path":"/alex-deux-b.jpg"},{"file_path":"../hors.jpg"}]}}`
)

// What TMDB finds for "Alex": the two actors of the library, a third Alex
// Martin known only online, and a director, who is no actor of the filter.
// Its multi search mixes in a film and a series.
const (
	peopleFound = `{"results":[
{"id":503,"name":"Alex Martin","known_for_department":"Acting","profile_path":"/alex-trois.jpg"},
{"id":501,"name":"Alex Martin","known_for_department":"Acting","profile_path":"/alex-un.jpg"},
{"id":601,"name":"Alex Réal","known_for_department":"Directing"},
{"id":502,"name":"Alex Martin","known_for_department":"Acting"},
{"id":0,"name":"Sans identifiant","known_for_department":"Acting"},
{"id":504,"name":" ","known_for_department":"Acting"}]}`
	multiFound = `{"results":[
{"media_type":"person","id":503,"name":"Alex Martin","known_for_department":"Acting"},
{"media_type":"movie","id":101,"title":"Premier","release_date":"2001-01-01"},
{"media_type":"tv","id":77,"name":"Alex, la série"},
{"media_type":"movie","id":998,"title":"Alex et moi","release_date":"2020-05-01","poster_path":"/alex-film.jpg"},
{"media_type":"person","id":601,"name":"Alex Réal","known_for_department":"Directing"}]}`
)

type peopleTMDB struct {
	down     atomic.Bool // TMDB momentarily unavailable
	calls    atomic.Int32
	searches atomic.Int32
	mu       sync.Mutex
	searched map[string]string
	persons  map[string]string // answers by path, besides person502
}

func newPeopleFake(t *testing.T) (*fakeTMDB, *peopleTMDB) {
	p := &peopleTMDB{searched: map[string]string{
		"Premier":   `{"results":[{"id":101,"title":"Premier","release_date":"2001-01-01"}]}`,
		"Second":    `{"results":[{"id":102,"title":"Second","release_date":"2002-01-01"}]}`,
		"Troisième": `{"results":[{"id":103,"title":"Troisième","release_date":"2003-01-01"}]}`,
	}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+goodToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/3/authentication" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		p.calls.Add(1)
		if p.down.Load() {
			http.Error(w, "indisponible", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/3/search/movie":
			p.mu.Lock()
			body := p.searched[r.URL.Query().Get("query")]
			p.mu.Unlock()
			if body == "" {
				body = `{"results":[]}`
			}
			_, _ = w.Write([]byte(body))
		case "/3/search/person":
			p.searches.Add(1)
			_, _ = w.Write([]byte(peopleFound))
		case "/3/search/multi":
			p.searches.Add(1)
			_, _ = w.Write([]byte(multiFound))
		case "/3/movie/101":
			_, _ = w.Write([]byte(peopleFilm101))
		case "/3/movie/102":
			_, _ = w.Write([]byte(peopleFilm102))
		case "/3/movie/103":
			_, _ = w.Write([]byte(peopleFilm103))
		case "/3/person/502":
			if r.URL.Query().Get("append_to_response") != "movie_credits,images" {
				http.Error(w, "paramètres", 400)
				return
			}
			_, _ = w.Write([]byte(person502))
		default:
			p.mu.Lock()
			body := p.persons[r.URL.Path]
			p.mu.Unlock()
			if body == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(body))
		}
	}))
	t.Cleanup(srv.Close)
	return &fakeTMDB{Server: srv}, p
}

// catalog keeps what the extension publishes in the kernel's index.
type catalog struct {
	mu    sync.Mutex
	items []extension.Item
	calls int
}

func (c *catalog) Publish(items []extension.Item) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items, c.calls = append([]extension.Item(nil), items...), c.calls+1
}

func (c *catalog) get() []extension.Item {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.items
}

// startPeople starts the extension with the three films matched and their
// details saved, as after the background passes.
func startPeople(t *testing.T) (*running, *peopleTMDB, *catalog) {
	t.Helper()
	gap := resolveGap
	resolveGap = 0
	t.Cleanup(func() { resolveGap = gap })
	f, p := newPeopleFake(t)
	lib := &services{}
	lib.add("a", "Premier", 2001)
	lib.add("b", "Second", 2002)
	lib.add("c", "Troisième", 2003)
	cat := &catalog{}
	ext := tmdb{newClient: func() *client {
		c := newClient()
		c.api, c.images = f.URL, f.URL
		return c
	}}
	run, err := ext.Start(extension.Env{Data: t.TempDir(), Log: log.New(io.Discard, "", 0), Services: lib, Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	r := run.(*running)
	setKey(t, r, goodToken)
	r.resolvePass(context.Background())
	if d := r.prefetchPass(context.Background()); d != 0 {
		t.Fatal("prefetch stopped", d)
	}
	r.publishPeople()
	return r, p, cat
}

func personPage(t *testing.T, run *running, query string) (int, string) {
	t.Helper()
	code, body, _ := do(t, run, "GET", "/personnes/fiche?"+query, nil)
	return code, body
}

func TestPeopleHomonyms(t *testing.T) {
	run, _, cat := startPeople(t)

	// Two actors of the same name: two entries of the index, each leading
	// to its own page. The director who never acts is not an actor.
	items := cat.get()
	pages := map[string]string{}
	for _, it := range items {
		if it.Kind != extension.KindActor || it.Path != "" {
			t.Fatal(it)
		}
		pages[it.ID] = it.Title + " " + it.Page
	}
	want := map[string]string{
		"p501": "Alex Martin /x/films/personne/501",
		"p502": "Alex Martin /x/films/personne/502",
		"p700": "Dana Roche /x/films/personne/700",
	}
	if len(pages) != len(want) {
		t.Fatal(pages)
	}
	for id, v := range want {
		if pages[id] != v {
			t.Fatal(id, pages)
		}
	}

	// The cast and the direction of a film lead to the same addresses.
	body := element(t, run, "films/a")
	has(t, body, `href="/x/films/personne/501"`, `Réalisé par <a href="/x/films/personne/600">Camille Réal</a>`)
	if strings.Contains(body, "/personne/502") {
		t.Fatal("homonym linked from the wrong film", body)
	}

	// Each page lists only its own films of the library, with the role.
	_, one := personPage(t, run, "reference=501")
	has(t, one, `<div data-mosaune-place="titre">Alex Martin</div>`, `href="/x/films/fiche/a"`, "Le juge", "1 film dans la bibliothèque", "affiche/h632/alex-un.jpg")
	if strings.Contains(one, "/x/films/fiche/b") || strings.Contains(one, "Le pilote") {
		t.Fatal("page of 501 shows 502's films", one)
	}
	_, two := personPage(t, run, "reference=502")
	has(t, two, `href="/x/films/fiche/b"`, "Le pilote", `href="/x/films/fiche/c"`, "Le témoin", "2 films dans la bibliothèque")
	if strings.Contains(two, "/x/films/fiche/a") || strings.Contains(two, "Le juge") {
		t.Fatal("page of 502 shows 501's films", two)
	}
	// Most recent first.
	if strings.Index(two, "fiche/c") > strings.Index(two, "fiche/b") {
		t.Fatal("order", two)
	}

	// A director keeps a page, with the job, without being an actor.
	_, dir := personPage(t, run, "reference=600")
	has(t, dir, "Camille Réal", `href="/x/films/fiche/a"`, "Réalisation")
	if strings.Contains(dir, "Interprétation") {
		t.Fatal(dir)
	}

	// The search shows each actor with their own portrait.
	img := run.Image(context.Background(), extension.Entry{Item: extension.Item{ID: "p502", Kind: extension.KindActor}, Ref: "tmdb/p502"})
	if img != "/x/tmdb/affiche/w185/alex-deux.jpg" {
		t.Fatal(img)
	}
	if img := run.Image(context.Background(), extension.Entry{Item: extension.Item{ID: "p700", Kind: extension.KindActor}, Ref: "tmdb/p700"}); img != "" {
		t.Fatal("portrait without photo", img)
	}

	// Unknown or invalid references.
	if code, _ := personPage(t, run, "reference=abc"); code != http.StatusNotFound {
		t.Fatal(code)
	}
}

func TestPeopleWhileTMDBIsDown(t *testing.T) {
	run, p, _ := startPeople(t)
	p.down.Store(true)
	before := p.calls.Load()

	// The films of the library come from the saved details, without asking
	// TMDB: the rest is asked by the page afterwards.
	code, body := personPage(t, run, "reference=502")
	if code != http.StatusOK || p.calls.Load() != before {
		t.Fatal(code, p.calls.Load()-before)
	}
	has(t, body, "Le pilote", "Le témoin", `data-tmdb-personne-suite data-adresse="/x/tmdb/personnes/fiche?reference=502&amp;en-ligne=1"`, "data-mosaune-attente")

	// That part says TMDB is unavailable; nothing is kept.
	_, online := personPage(t, run, "reference=502&en-ligne=1")
	has(t, online, "Informations TMDB indisponibles", "Voir sur TMDB")
	if strings.Contains(online, "data-mosaune-place") {
		t.Fatal("the online part replaces the page", online)
	}

	// The film pages, already saved, still link the people.
	has(t, element(t, run, "films/b"), `href="/x/films/personne/502"`)

	// Back online: biography and every film, those of the library leading to
	// their own page, the others to their page in Films.
	p.down.Store(false)
	_, online = personPage(t, run, "reference=502&en-ligne=1")
	has(t, online, "Biographie d&#39;essai.", "Naissance : 1er mars 1970, Lyon", `href="/x/films/externe/999"`, `href="/x/films/fiche/b"`)
	if strings.Contains(online, `href="/x/films/externe/102"`) {
		t.Fatal("film of the library not recognised", online)
	}
	// Saved: the next page shows it at once, and keeps it if TMDB falls.
	p.down.Store(true)
	_, body = personPage(t, run, "reference=502")
	has(t, body, "Biographie d&#39;essai.", "Le pilote")
	if strings.Contains(body, "data-tmdb-personne-suite") {
		t.Fatal(body)
	}

	// A person known by no saved film and TMDB down: a message, no page.
	_, none := personPage(t, run, "reference=4242")
	has(t, none, "Informations TMDB indisponibles")
}

// The Acteurs filter asks TMDB for people: actors only, each at the address
// of the cast rows and the index, homonyms apart; films and actors together
// come from one multi search, series left out.
func TestPeopleSearch(t *testing.T) {
	run, p, _ := startPeople(t)
	ctx := context.Background()
	hrefs := func(found []extension.Result) string {
		var s []string
		for _, r := range found {
			s = append(s, r.Kind+" "+r.Href)
		}
		return strings.Join(s, ", ")
	}

	if strings.Join(run.SearchKinds(), ",") != "film,acteur" {
		t.Fatal(run.SearchKinds())
	}
	found, err := run.SearchOf(ctx, "Alex", []string{extension.KindActor}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := hrefs(found); got != "acteur /x/films/personne/503, acteur /x/films/personne/501, acteur /x/films/personne/502" {
		t.Fatal(got)
	}
	for _, r := range found {
		if r.Title != "Alex Martin" || r.External || r.Year != 0 {
			t.Fatal(r)
		}
	}
	if found[0].Image != "/x/tmdb/affiche/w185/alex-trois.jpg" || found[2].Image != "" {
		t.Fatal(found)
	}
	// The limit, and the answer kept a little while.
	searches := p.searches.Load()
	if found, _ := run.SearchOf(ctx, "alex", []string{extension.KindActor}, 1); len(found) != 1 || p.searches.Load() != searches {
		t.Fatal(found, p.searches.Load()-searches)
	}

	// Films and actors: the film of the library leads to its page.
	found, err = run.SearchOf(ctx, "Alex", []string{extension.KindFilm, extension.KindActor}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := hrefs(found); got != "acteur /x/films/personne/503, film /x/films/fiche/a, film /x/films/externe/998" {
		t.Fatal(got)
	}
	if !found[1].InLibrary || found[2].Year != 2020 || found[2].Image != "/x/tmdb/affiche/w342/alex-film.jpg" {
		t.Fatal(found)
	}

	// Another kind: nothing asked.
	searches = p.searches.Load()
	if found, err := run.SearchOf(ctx, "Alex", []string{"musique"}, 10); found != nil || err != nil || p.searches.Load() != searches {
		t.Fatal(found, err)
	}

	// TMDB down: an error, for the kernel to show next to the library.
	p.down.Store(true)
	if _, err := run.SearchOf(ctx, "Alexandre", []string{extension.KindActor}, 10); err == nil {
		t.Fatal("no error while TMDB is down")
	}
}

func nowJSON() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// writeTestFile replaces a saved details file.
func writeTestFile(t *testing.T, run *running, name, raw string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(run.env.Data, detailsDir, name), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Details saved by 0.12.0 have no identifiers of people: shown at once,
// without links, then replaced in the background.
func TestPeopleFormerCache(t *testing.T) {
	run, p, cat := startPeople(t)
	raw := `{"format":4,"fetched":"` + nowJSON() + `","details":{"id":102,"title":"Second","release_date":"2002-01-01","credits":{"cast":[{"name":"Alex Martin","character":"Le pilote"}]}}}`
	writeTestFile(t, run, detailsName(102), raw)
	run.credits = creditStore{}
	before := p.calls.Load()
	body := element(t, run, "films/b")
	if p.calls.Load() != before {
		t.Fatal("asked TMDB for a fresh page")
	}
	has(t, body, "Alex Martin")
	if strings.Contains(body, "/personne/") {
		t.Fatal("link without identifier", body)
	}
	run.prefetchPass(context.Background())
	run.publishPeople()
	if p.calls.Load() == before {
		t.Fatal("former format not replaced")
	}
	has(t, element(t, run, "films/b"), `href="/x/films/personne/502"`)
	found := false
	for _, it := range cat.get() {
		found = found || it.ID == "p502"
	}
	if !found {
		t.Fatal(cat.get())
	}
}
