package tmdb

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaune/internal/extension"
)

func TestCleanBiography(t *testing.T) {
	for in, want := range map[string]string{
		"Web recherchéNé le 18 juillet 1967 à New York.": "Né le 18 juillet 1967 à New York.",
		"Web recherché : Né à Paris.":                    "Né à Paris.",
		"  Web recherché\n\nNé à Lyon.":                  "Né à Lyon.",
		"Web recherche Née à Lille.":                     "Née à Lille.",
		"Web recherché":                                  "",
		// Legitimate text is kept as TMDB gives it.
		"Web recherchées par le public, ses vidéos…": "Web recherchées par le public, ses vidéos…",
		"Né le 26 juillet 1967. Web recherché.":      "Né le 26 juillet 1967. Web recherché.",
		"Jason Statham, né le 26 juillet 1967.":      "Jason Statham, né le 26 juillet 1967.",
		"":                                           "",
	} {
		if got := cleanBiography(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// restartPeople stops run and starts the extension again on the same data,
// as after a restart of the server.
func restartPeople(t *testing.T, old *running, cat *catalog) *running {
	t.Helper()
	_ = old.Close()
	api := old.client.api
	ext := tmdb{newClient: func() *client {
		c := newClient()
		c.api, c.images = api, api
		return c
	}}
	run, err := ext.Start(extension.Env{Data: old.env.Data, Log: log.New(io.Discard, "", 0), Services: old.env.Services, Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	r := run.(*running)
	r.publishPeople()
	return r
}

func actor(cat *catalog, id string) (extension.Item, bool) {
	for _, it := range cat.get() {
		if it.ID == id {
			return it, true
		}
	}
	return extension.Item{}, false
}

// The edit window of a person: name, sort name and portrait, kept apart from
// TMDB, first everywhere the person is shown, after a refresh and a restart;
// the same checks as for the films (explicit fields, no implicit removal,
// revision checked at the write).
func TestPersonCustomization(t *testing.T) {
	run, p, cat := startPeople(t)
	// TMDB's page of 502 is saved, with the portraits it offers.
	personPage(t, run, "reference=502&en-ligne=1")
	_, page := personPage(t, run, "reference=502")
	has(t, page, `action="/x/tmdb/personnes/modifier"`, `name="revision" value="0"`, `name="nom" value="Alex Martin"`,
		`value="/alex-deux-b.jpg"`, `value="defaut" checked`, `data-tmdb-personne-cible="biographie"`)
	if strings.Contains(page, "hors.jpg") {
		t.Fatal("portrait with an invalid path offered", page)
	}

	form := func(fields ...string) url.Values {
		v := url.Values{}
		for i := 0; i+1 < len(fields); i += 2 {
			v.Set(fields[i], fields[i+1])
		}
		return v
	}
	// Refused before anything is read: an unknown or missing field.
	if code, _ := post(t, run, "/personnes/modifier", form("reference", "502", "revision", "0", "nom-initial", "Alex Martin", "nom", "X", "tri", "", "titre", "Y")); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	if code, _ := post(t, run, "/personnes/modifier", form("reference", "502", "revision", "0", "nom-initial", "Alex Martin", "nom", "X")); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	if code, _ := post(t, run, "/personnes/modifier", form("reference", "abc", "revision", "0", "nom-initial", "Alex Martin", "nom", "X", "tri", "")); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	// An empty name is not a removal: nothing is written.
	if code, at := post(t, run, "/personnes/modifier", form("reference", "502", "revision", "0", "nom-initial", "Alex Martin", "nom", "  ", "tri", "")); code != http.StatusSeeOther || at != "/x/films/personne/502?probleme=nom" {
		t.Fatal(code, at)
	}
	if _, rev, ok := run.custom.get(502); ok || rev != 0 {
		t.Fatal("empty name written")
	}

	// Name and sort name.
	if code, at := post(t, run, "/personnes/modifier", form("reference", "502", "revision", "0", "nom-initial", "Alex Martin", "nom", "Alex Martin II", "tri", "Martin, Alex")); code != http.StatusSeeOther || at != "/x/films/personne/502?etat=enregistre" {
		t.Fatal(code, at)
	}
	// A form shown before that change is refused.
	if _, at := post(t, run, "/personnes/modifier", form("reference", "502", "revision", "0", "nom-initial", "Alex Martin", "nom", "Autre", "tri", "")); at != "/x/films/personne/502?probleme=conflit" {
		t.Fatal(at)
	}

	check := func(run *running, name, sortName, portrait string) {
		t.Helper()
		_, page := personPage(t, run, "reference=502")
		has(t, page, `<div data-mosaune-place="titre">`+name+`</div>`, `name="tri" value="`+sortName+`"`)
		if portrait != "" {
			has(t, page, "affiche/h632/"+portrait)
		}
		if name != "Alex Martin" {
			has(t, page, "Sur TMDB : Alex Martin")
		}
		// The cast row of the film, the index, the search.
		film := element(t, run, "films/b")
		has(t, film, name)
		if portrait != "" {
			has(t, film, "affiche/w185/"+portrait)
		}
		it, ok := actor(cat, "p502")
		if !ok || it.Title != name || it.SortTitle != sortName {
			t.Fatalf("%+v", it)
		}
		if name != "Alex Martin" && (len(it.Other) != 1 || it.Other[0] != "Alex Martin") {
			t.Fatalf("TMDB's name no longer found: %+v", it)
		}
		if portrait != "" {
			if img := run.Image(context.Background(), extension.Entry{Item: extension.Item{ID: "p502", Kind: extension.KindActor}, Ref: "tmdb/p502"}); img != "/x/tmdb/affiche/w185/"+portrait {
				t.Fatal(img)
			}
		}
		found, err := run.SearchOf(context.Background(), "Alex", []string{extension.KindActor}, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range found {
			if r.Href == "/x/films/personne/502" && r.Title != name {
				t.Fatal("search", r)
			}
		}
		// The homonym is untouched.
		if it, _ := actor(cat, "p501"); it.Title != "Alex Martin" || it.SortTitle != "" {
			t.Fatalf("homonym changed: %+v", it)
		}
		if strings.Contains(element(t, run, "films/a"), name) && name != "Alex Martin" {
			t.Fatal("homonym renamed in its film")
		}
	}
	check(run, "Alex Martin II", "Martin, Alex", "")

	// A portrait TMDB offers; one it does not is refused.
	if _, at := post(t, run, "/personnes/portrait", form("reference", "502", "revision", "1", "image", "/pas-propose.jpg")); at != "/x/films/personne/502?probleme=portrait" {
		t.Fatal(at)
	}
	if code, _ := post(t, run, "/personnes/portrait", form("reference", "502", "revision", "1", "image", "../hors.jpg")); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	if _, at := post(t, run, "/personnes/portrait", form("reference", "502", "revision", "1", "image", "/alex-deux-b.jpg")); at != "/x/films/personne/502?etat=enregistre" {
		t.Fatal(at)
	}
	check(run, "Alex Martin II", "Martin, Alex", "alex-deux-b.jpg")

	// TMDB's page refreshed: the choices stay first.
	saved, _ := run.readPerson(502)
	saved.Fetched = time.Now().Add(-30 * 24 * time.Hour)
	raw, _ := json.Marshal(saved)
	if err := os.WriteFile(filepath.Join(run.env.Data, peopleDir, personName(502)), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	before := p.calls.Load()
	personPage(t, run, "reference=502&en-ligne=1")
	if p.calls.Load() == before {
		t.Fatal("not refreshed")
	}
	check(run, "Alex Martin II", "Martin, Alex", "alex-deux-b.jpg")

	// After a restart.
	run = restartPeople(t, run, cat)
	check(run, "Alex Martin II", "Martin, Alex", "alex-deux-b.jpg")

	// Back to TMDB: the revision goes on.
	if _, at := post(t, run, "/personnes/retablir", form("reference", "502", "revision", "2")); at != "/x/films/personne/502?etat=retabli" {
		t.Fatal(at)
	}
	check(run, "Alex Martin", "", "alex-deux.jpg")
	if _, at := post(t, run, "/personnes/modifier", form("reference", "502", "revision", "2", "nom-initial", "Alex Martin", "nom", "Ancien", "tri", "")); at != "/x/films/personne/502?probleme=conflit" {
		t.Fatal(at)
	}
	_, page = personPage(t, run, "reference=502")
	has(t, page, `name="revision" value="3"`)
	if strings.Contains(page, "personnes/retablir") {
		t.Fatal("nothing to restore", page)
	}
	run = restartPeople(t, run, cat)
	if _, rev, ok := run.custom.get(502); ok || rev != 3 {
		t.Fatal(ok, rev)
	}
}

// An unreadable file of changes is never written over.
func TestPersonCustomizationUnreadable(t *testing.T) {
	run, _, cat := startPeople(t)
	file := filepath.Join(run.env.Data, peopleCustomFile)
	if err := os.WriteFile(file, []byte("{pas du json"), 0o600); err != nil {
		t.Fatal(err)
	}
	run = restartPeople(t, run, cat)
	if _, at := post(t, run, "/personnes/modifier", url.Values{"reference": {"502"}, "revision": {"0"}, "nom-initial": {"Alex Martin"}, "nom": {"X"}, "tri": {""}}); at != "/x/films/personne/502?probleme=echec" {
		t.Fatal(at)
	}
	if raw, _ := os.ReadFile(file); string(raw) != "{pas du json" {
		t.Fatal("written over", string(raw))
	}
	// The people are still shown, without changes.
	if it, ok := actor(cat, "p502"); !ok || it.Title != "Alex Martin" {
		t.Fatal(it)
	}
}

// The page of a person: the characters apart from the jobs, the biography
// beside the portrait, without the leading noise of TMDB.
func TestPersonPageLayout(t *testing.T) {
	run, _, _ := startPeople(t)
	_, page := personPage(t, run, "reference=501")
	has(t, page, `<span class="mosaune-carte-personnage">Le juge</span>`)
	if strings.Contains(page, "mosaune-carte-fonctions") {
		t.Fatal("an actor with a character has no job here", page)
	}
	// Acting without a known character, and a job: both are jobs.
	_, page = personPage(t, run, "reference=700")
	has(t, page, `<ul class="mosaune-carte-fonctions"><li>Interprétation</li></ul>`)
	_, page = personPage(t, run, "reference=600")
	has(t, page, `<ul class="mosaune-carte-fonctions"><li>Réalisation</li></ul>`)
	if strings.Contains(page, "mosaune-carte-personnage") {
		t.Fatal(page)
	}
	// The biography arrives with the part of TMDB, to its place.
	_, online := personPage(t, run, "reference=502&en-ligne=1")
	has(t, online, `<div data-tmdb-personne-place="biographie"><p class="mosaune-discret">Naissance : 1er mars 1970, Lyon.</p><p>Biographie d&#39;essai.</p></div>`)
	// Saved: shown at once, beside the portrait.
	_, page = personPage(t, run, "reference=502")
	has(t, page, `<div id="personne-biographie" class="mosaune-biographie mosaune-repliable" data-tmdb-personne-cible="biographie"><p class="mosaune-discret">Naissance`)
	// Without biography the place stays empty, so that it takes no room.
	_, page = personPage(t, run, "reference=501")
	has(t, page, `data-tmdb-personne-cible="biographie"></div>`)
}

// Only what the user chose is kept: a portrait or a sort name chosen alone
// never fixes the name TMDB gives, which TMDB may still correct; the name
// TMDB gives, typed back, is TMDB's again.
func TestPersonCustomizationInherits(t *testing.T) {
	run, _, cat := startPeople(t)
	personPage(t, run, "reference=502&en-ligne=1")
	if _, at := post(t, run, "/personnes/portrait", url.Values{"reference": {"502"}, "revision": {"0"}, "image": {"/alex-deux-b.jpg"}}); at != "/x/films/personne/502?etat=enregistre" {
		t.Fatal(at)
	}
	if c, _, _ := run.custom.get(502); c.Name != "" || c.SortName != "" || c.Portrait != "/alex-deux-b.jpg" {
		t.Fatalf("portrait alone: %+v", c)
	}
	if sp := run.showPerson(502, "Alex Martin Nouveau", "/alex-deux.jpg"); sp.Name != "Alex Martin Nouveau" || sp.TMDBName != "" || sp.Portrait != "/alex-deux-b.jpg" {
		t.Fatalf("TMDB corrects the name: %+v", sp)
	}
	// The sort name alone, the name shown left as TMDB gives it.
	if _, at := post(t, run, "/personnes/modifier", url.Values{"reference": {"502"}, "revision": {"1"}, "nom-initial": {"Alex Martin"}, "nom": {"Alex Martin"}, "tri": {"Martin, Alex"}}); at != "/x/films/personne/502?etat=enregistre" {
		t.Fatal(at)
	}
	if c, _, _ := run.custom.get(502); c.Name != "" || c.SortName != "Martin, Alex" || c.Portrait != "/alex-deux-b.jpg" {
		t.Fatalf("sort name alone: %+v", c)
	}
	if sp := run.showPerson(502, "Alex Martin Nouveau", ""); sp.Name != "Alex Martin Nouveau" || sp.SortName != "Martin, Alex" {
		t.Fatalf("TMDB corrects the name: %+v", sp)
	}
	if it, ok := actor(cat, "p502"); !ok || it.Title != "Alex Martin" || it.SortTitle != "Martin, Alex" || len(it.Other) != 0 {
		t.Fatalf("index: %+v", it)
	}
	// Back to TMDB's portrait and to the sort by name: nothing chosen is
	// left, no entry, the revision kept.
	post(t, run, "/personnes/portrait", url.Values{"reference": {"502"}, "revision": {"2"}, "image": {"defaut"}})
	post(t, run, "/personnes/modifier", url.Values{"reference": {"502"}, "revision": {"3"}, "nom-initial": {"Alex Martin"}, "nom": {"Alex Martin"}, "tri": {""}})
	if _, rev, ok := run.custom.get(502); ok || rev != 4 {
		t.Fatalf("still customized: %v, revision %d", ok, rev)
	}
	if _, at := post(t, run, "/personnes/modifier", url.Values{"reference": {"502"}, "revision": {"3"}, "nom-initial": {"Alex Martin"}, "nom": {"Ancien"}, "tri": {""}}); at != "/x/films/personne/502?probleme=conflit" {
		t.Fatal("old form accepted:", at)
	}
}

// The groups of the Étiquettes tab show the name chosen, like the subtitle.
func TestPersonCustomizationCrewTags(t *testing.T) {
	run, _, _ := startPeople(t)
	if _, at := post(t, run, "/personnes/modifier", url.Values{"reference": {"600"}, "revision": {"0"}, "nom-initial": {"Camille Réal"}, "nom": {"Camille Alias"}, "tri": {""}}); at != "/x/films/personne/600?etat=enregistre" {
		t.Fatal(at)
	}
	body := element(t, run, "films/a")
	if !strings.Contains(body, "Camille Alias") || strings.Contains(body, "Camille Réal") {
		t.Fatal("TMDB's name still shown")
	}
}

// Nothing is written for a person that nothing known here names (no film of
// the library, no page saved), and TMDB is not asked.
func TestPersonCustomizationUnknown(t *testing.T) {
	run, fake, _ := startPeople(t)
	before := fake.calls.Load()
	if code, _ := post(t, run, "/personnes/modifier", url.Values{"reference": {"1234567"}, "revision": {"0"}, "nom-initial": {"Alex Martin"}, "nom": {"Nom local"}, "tri": {""}}); code != http.StatusNotFound {
		t.Fatal("modifier:", code)
	}
	if code, _ := post(t, run, "/personnes/portrait", url.Values{"reference": {"1234567"}, "revision": {"0"}, "image": {"defaut"}}); code != http.StatusNotFound {
		t.Fatal("portrait:", code)
	}
	if _, _, ok := run.custom.get(1234567); ok {
		t.Fatal("unknown person saved")
	}
	if _, err := os.Stat(filepath.Join(run.env.Data, peopleCustomFile)); !os.IsNotExist(err) {
		t.Fatal("file written", err)
	}
	if fake.calls.Load() != before {
		t.Fatal("TMDB asked")
	}
}

// creditsAt keeps the credits of a film as TMDB gave them at that time, with
// another name for Alex Martin.
func creditsAt(t *testing.T, run *running, film, name string, at time.Time) {
	t.Helper()
	var d Details
	if err := json.Unmarshal([]byte(strings.ReplaceAll(film, "Alex Martin", name)), &d); err != nil {
		t.Fatal(err)
	}
	d.fetched = at
	run.credits.remember(&d)
}

// A name left as the form showed it is not a choice, even when TMDB corrects
// it between the page and the save; a name chosen before stays.
func TestPersonCustomizationNameUntouched(t *testing.T) {
	run, _, cat := startPeople(t)
	_, page := personPage(t, run, "reference=501")
	has(t, page, `name="nom-initial" value="Alex Martin"`, `name="nom" value="Alex Martin"`)
	creditsAt(t, run, peopleFilm101, "Alexandre Martin", time.Now().Add(time.Hour))
	save := func(revision, initial, name, sort string) personCustom {
		t.Helper()
		if _, at := post(t, run, "/personnes/modifier", url.Values{"reference": {"501"}, "revision": {revision}, "nom-initial": {initial}, "nom": {name}, "tri": {sort}}); at != "/x/films/personne/501?etat=enregistre" {
			t.Fatal(at)
		}
		c, _, _ := run.custom.get(501)
		return c
	}
	if c := save("0", "Alex Martin", "Alex Martin", "Martin, A."); c.Name != "" || c.SortName != "Martin, A." {
		t.Fatalf("name left as shown: %+v", c)
	}
	if it, _ := actor(cat, "p501"); it.Title != "Alexandre Martin" || it.SortTitle != "Martin, A." {
		t.Fatalf("index: %+v", it)
	}
	if c := save("1", "Alexandre Martin", "Alias", ""); c.Name != "Alias" {
		t.Fatalf("name chosen: %+v", c)
	}
	if c := save("2", "Alias", "Alias", "Tri"); c.Name != "Alias" || c.SortName != "Tri" {
		t.Fatalf("sort alone lost the name chosen: %+v", c)
	}
	if c := save("3", "Alias", "Alexandre Martin", "Tri"); c.Name != "" || c.SortName != "Tri" {
		t.Fatalf("TMDB's name typed back: %+v", c)
	}
	// Without the name first shown, the form cannot tell a choice.
	if code, _ := post(t, run, "/personnes/modifier", url.Values{"reference": {"501"}, "revision": {"4"}, "nom": {"X"}, "tri": {""}}); code != http.StatusBadRequest {
		t.Fatal("nom-initial missing:", code)
	}
}

// Films whose saved credits disagree: the name TMDB gave last, everywhere
// and after a restart; at the same time, the smallest film identifier.
func TestPersonNameFromNewestCredits(t *testing.T) {
	run, _, cat := startPeople(t)
	check := func(want string) {
		t.Helper()
		for i := 0; i < 50; i++ { // the order of a map changes
			known, _ := run.knownPerson(502)
			if p := run.people()[502]; p.Name != want || known != want || run.tmdbName(502) != want {
				t.Fatalf("want %q: library %q, credits %q, form %q", want, p.Name, known, run.tmdbName(502))
			}
		}
		_, page := personPage(t, run, "reference=502")
		has(t, page, `name="nom" value="`+want+`"`)
		if it, _ := actor(cat, "p502"); it.Title != want {
			t.Fatalf("index: %+v", it)
		}
	}
	now := time.Now().UTC().Round(0)
	creditsAt(t, run, peopleFilm102, "Alex Martin", now)
	creditsAt(t, run, peopleFilm103, "Alexandre Martin", now.Add(time.Hour))
	check("Alexandre Martin")
	creditsAt(t, run, peopleFilm102, "Alex Martin", now.Add(2*time.Hour))
	check("Alex Martin")
	creditsAt(t, run, peopleFilm103, "Alexandre Martin", now.Add(2*time.Hour))
	check("Alex Martin")

	// After a restart, the dates come from the saved details.
	var d Details
	if err := json.Unmarshal([]byte(strings.ReplaceAll(peopleFilm103, "Alex Martin", "Alexandre Martin")), &d); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(cached{Format: cacheFormat, Fetched: now.Add(time.Hour), Details: &d})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(run.env.Data, detailsDir), detailsName(103), raw); err != nil {
		t.Fatal(err)
	}
	run = restartPeople(t, run, cat)
	check("Alexandre Martin")
}
