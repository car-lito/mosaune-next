package extension

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
)

type nav []NavEntry

func (nav) Provider(string) (string, bool) { return "", false }
func (n nav) Navigation() []NavEntry       { return n }

var entries = nav{
	{Title: "Films", Href: "/x/films/", Icon: "films"},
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
