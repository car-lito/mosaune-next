package extension

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

type nav []NavEntry

func (nav) Provider(string) (string, bool)                 { return "", false }
func (n nav) Navigation() []NavEntry                       { return n }
func (nav) Library(string) []Entry                         { return nil }
func (nav) Entry(string) (Entry, bool)                     { return Entry{}, false }
func (nav) Image(context.Context, string) string           { return "" }
func (nav) Facts(context.Context, string) map[string]Facts { return nil }
func (nav) Suggest(context.Context, string, int) []Result  { return nil }
func (nav) Lists(context.Context, string) []List           { return nil }
func (nav) CommitEntry(string, string, func() error) error { return ErrEntryChanged }
func (nav) Sources() []Source {
	return []Source{{ID: "tmdb", Name: "TMDB", Kinds: []string{KindFilm}}, {ID: "paroles", Name: "Paroles", Kinds: []string{"musique"}}, {ID: "muet", Name: "Muet"}}
}

var entries = nav{
	{Title: "Films", Href: "/x/films/", Icon: "films", Lists: KindFilm},
	{Title: "Films récents", Href: "/x/films/recents", Icon: "films"},
	{Title: "TMDB", Href: "/x/tmdb/", Icon: "reglages", Kind: SectionSettings},
}

var page = Page("essai", nil, `{{template "debut" .}}<h1>Essai</h1>{{template "fin" .}}`)

func render(t *testing.T, target string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := page.Execute(&buf, NewShell(httptest.NewRequest("GET", target, nil), entries, "Essai <b>")); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestShellMarksTheCurrentSection(t *testing.T) {
	body := render(t, "/x/films/fiche/abc")
	for _, want := range []string{
		`<title>Essai &lt;b&gt;</title>`,
		`<a href="/x/films/" data-icone="films" aria-current="page">Films</a>`,
		`<a href="/x/films/recents" data-icone="films">Films récents</a>`,
		`<a href="/" data-icone="accueil">Accueil</a>`,
		`<p class="mosaune-barre-groupe">Réglages</p>`,
		`<a href="/x/tmdb/" data-icone="reglages">TMDB</a>`,
		`<main id="contenu" class="mosaune-contenu"><h1>Essai</h1>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	// The longest matching address wins.
	body = render(t, "/x/films/recents")
	if !strings.Contains(body, `<a href="/x/films/recents" data-icone="films" aria-current="page">`) || strings.Contains(body, `<a href="/x/films/" data-icone="films" aria-current="page">`) {
		t.Fatal(body)
	}
	body = render(t, "/")
	if !strings.Contains(body, `<a href="/" data-icone="accueil" aria-current="page">Accueil</a>`) || strings.Count(body, `aria-current`) != 1 {
		t.Fatal(body)
	}
}

// The kernel strips /x/<id> before calling an extension: the shell reads
// the address the browser asked for.
func TestShellUsesTheRequestedAddress(t *testing.T) {
	req := httptest.NewRequest("GET", "/x/tmdb/", nil)
	req.URL.Path = "/"
	var buf bytes.Buffer
	if err := page.Execute(&buf, NewShell(req, entries, "TMDB")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `<a href="/x/tmdb/" data-icone="reglages" aria-current="page">TMDB</a>`) || strings.Contains(buf.String(), `data-icone="accueil" aria-current`) {
		t.Fatal(buf.String())
	}
}

func TestShellWithoutServices(t *testing.T) {
	var buf bytes.Buffer
	if err := page.Execute(&buf, NewShell(nil, nil, "Seul", "/x/lecteur/lecteur.js")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `<script type="module" src="/x/lecteur/lecteur.js"></script>`) || strings.Contains(buf.String(), "Réglages") {
		t.Fatal(buf.String())
	}
}

// A section that shows another kind (Films: Acteurs) offers it after the
// kinds the sections list, checked in its own pages and elsewhere, and
// unchecked in another section.
func TestShellSearchAlsoKinds(t *testing.T) {
	withActors := nav{
		{Title: "Films", Href: "/x/films/", Icon: "films", Lists: KindFilm, Also: []Listed{{Kind: KindActor, Title: "Acteurs"}}},
		{Title: "Musique", Href: "/x/musique/", Icon: "musique", Lists: "musique"},
	}
	show := func(target string) string {
		var buf bytes.Buffer
		if err := page.Execute(&buf, NewShell(httptest.NewRequest("GET", target, nil), withActors, "Essai")); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	films := show("/x/films/personne/501")
	if !strings.Contains(films, `value="film" checked>Films</label>`) || !strings.Contains(films, `value="musique">Musique</label>`) || !strings.Contains(films, `value="acteur" checked>Acteurs</label>`) {
		t.Fatal(films)
	}
	if strings.Index(films, `value="musique"`) > strings.Index(films, `value="acteur"`) {
		t.Fatal("other kinds come after the sections", films)
	}
	if b := show("/x/musique/"); !strings.Contains(b, `value="acteur">Acteurs</label>`) {
		t.Fatal(b)
	}
	if b := show("/"); !strings.Contains(b, `value="acteur" checked>Acteurs</label>`) {
		t.Fatal(b)
	}
}

// The search panel of the shell: opened by a button of the side bar (also
// when it is reduced), it starts from the kind listed by the section of the
// page, and offers the online sources.
func TestShellSearchPanel(t *testing.T) {
	body := render(t, "/x/films/fiche/abc")
	for _, want := range []string{
		`<button type="button" class="mosaune-recherche-bouton" data-icone="recherche" popovertarget="mosaune-recherche"`,
		`<div id="mosaune-recherche" class="mosaune-recherche" popover aria-label="Recherche">`,
		`<form class="mosaune-recherche-forme" role="search" method="get" action="/recherche">`,
		`<input type="hidden" name="filtres" value="1">`,
		`placeholder="Rechercher dans Films"`,
		`popovertarget="mosaune-recherche-menu"`,
		`<label class="mosaune-menu-choix"><input type="checkbox" name="type" value="film" checked>Films</label>`,
		// From a section, only the sources of its kind are checked; a source
		// that does not say its kinds is not.
		`<label class="mosaune-menu-choix"><input type="checkbox" name="source" value="tmdb" checked>TMDB</label>`,
		`<label class="mosaune-menu-choix"><input type="checkbox" name="source" value="paroles">Paroles</label>`,
		`<label class="mosaune-menu-choix"><input type="checkbox" name="source" value="muet">Muet</label>`,
		`<script type="module" src="/noyau/recherche.js"></script>`,
		`<script type="module" src="/noyau/notifications.js"></script>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	// Elsewhere, no scope: every kind and every source checked.
	for _, p := range []string{"/x/films/recents", "/", "/x/tmdb/"} {
		if body := render(t, p); !strings.Contains(body, `placeholder="Rechercher"`) || !strings.Contains(body, `value="film" checked>`) || !strings.Contains(body, `value="tmdb" checked>`) || !strings.Contains(body, `value="muet" checked>`) {
			t.Fatal(p, body)
		}
	}
	// In Musique, TMDB stays unchecked.
	musique := append(nav{{Title: "Musique", Href: "/x/musique/", Icon: "musique", Lists: "musique"}}, entries...)
	var mb bytes.Buffer
	if err := page.Execute(&mb, NewShell(httptest.NewRequest("GET", "/x/musique/album/1", nil), musique, "Album")); err != nil {
		t.Fatal(err)
	}
	if b := mb.String(); !strings.Contains(b, `value="tmdb">TMDB`) || !strings.Contains(b, `value="paroles" checked>Paroles`) || !strings.Contains(b, `value="muet">Muet`) {
		t.Fatal(b)
	}
	// On the search page: the search shown.
	s := NewShell(httptest.NewRequest("GET", "/recherche?q=x", nil), entries, "Recherche")
	s.Search = &SearchState{Query: `Le "Mépris"`, From: "1960", Kinds: map[string]bool{}, Sources: map[string]bool{"tmdb": true}}
	var buf bytes.Buffer
	if err := page.Execute(&buf, s); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`value="Le &#34;Mépris&#34;"`,
		`<input type="checkbox" name="type" value="film">Films`,
		`<input type="checkbox" name="source" value="tmdb" checked>TMDB`,
		`name="de" value="1960"`,
	} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("missing %s in\n%s", want, buf.String())
		}
	}
}
func TestFold(t *testing.T) {
	for in, want := range map[string]string{"Le Mépris": "le mepris", "  Tom & Jerry!": "tom jerry", "L’Été": "l ete", "2049": "2049", "!!": "", "Fast & Furious X": "fast furious x"} {
		if got := Fold(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
