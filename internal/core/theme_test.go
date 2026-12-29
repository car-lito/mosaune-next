package core

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// Every theme is imported, named, and only sets tokens: the layout stays in
// theme.css, so a theme can never break a page.
func TestThemesOnlySetTokens(t *testing.T) {
	main, err := fs.ReadFile(webFiles, "theme.css")
	if err != nil {
		t.Fatal(err)
	}
	themes := Themes()
	if len(themes) < 2 || themes[0].ID != DefaultTheme {
		t.Fatal("default theme first", themes)
	}
	declaration := regexp.MustCompile(`^\s+([a-z-]+)\s*:`)
	for _, th := range themes {
		if th.Name == th.ID {
			t.Errorf("%s: no « Thème : » name", th.ID)
		}
		if !strings.Contains(string(main), `@import url("themes/`+th.ID+`.css") layer(mosaune-themes);`) {
			t.Errorf("%s: not imported by theme.css", th.ID)
		}
		raw, _ := fs.ReadFile(webFiles, "themes/"+th.ID+".css")
		for i, line := range strings.Split(string(raw), "\n") {
			if m := declaration.FindStringSubmatch(line); m != nil && !strings.HasPrefix(m[1], "--") {
				t.Errorf("%s:%d sets %s, not a token", th.ID, i+1, m[1])
			}
		}
		selector := `:root[data-mosaune-theme="` + th.ID + `"]`
		if !strings.Contains(string(raw), selector) {
			t.Errorf("%s: missing %s", th.ID, selector)
		}
	}
	imports := regexp.MustCompile(`@import url\("themes/([a-z-]+)\.css"\)`).FindAllStringSubmatch(string(main), -1)
	if len(imports) != len(themes) {
		t.Errorf("theme.css imports %d themes, the image has %d", len(imports), len(themes))
	}
}

// The icons named by the tokens exist and are served as images, with the
// scripts and the themes, under the same strict headers.
func TestThemeFilesAreServed(t *testing.T) {
	h := (&Server{}).Handler()
	main, _ := fs.ReadFile(webFiles, "theme.css")
	icons := regexp.MustCompile(`url\("(icones/[a-z-]+\.svg)"\)`).FindAllStringSubmatch(string(main), -1)
	if len(icons) < 7 {
		t.Fatal("icons", icons)
	}
	for _, m := range icons {
		w := get(t, h, "/noyau/"+m[1])
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(w.Body.String(), "<svg") {
			t.Errorf("%s: %d %q", m[1], w.Code, w.Header().Get("Content-Type"))
		}
	}
	for path, ctype := range map[string]string{
		"/noyau/apparence.js":       "text/javascript; charset=utf-8",
		"/noyau/themes/sapin.css":   "text/css; charset=utf-8",
		"/noyau/theme.css":          "text/css; charset=utf-8",
		"/noyau/themes/inconnu.css": "",
	} {
		w := get(t, h, path)
		if ctype == "" {
			if w.Code != 404 {
				t.Errorf("%s: %d", path, w.Code)
			}
			continue
		}
		if w.Code != 200 || w.Header().Get("Content-Type") != ctype || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("%s: %d %q", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

// The settings offer the themes only through the script: without it, the
// buttons would do nothing.
func TestSettingsOfferThemes(t *testing.T) {
	body := get(t, (&Server{}).Handler(), "/parametres/apparence").Body.String()
	for _, want := range []string{
		`<section id="apparence" class="mosaune-panneau" aria-label="Apparence" data-defaut="terre" hidden>`,
		`data-mosaune-theme-choix="sapin"`,
		`data-mosaune-mode-choix="sombre"`,
		`<script src="/noyau/apparence.js"></script>`,
		`<a href="/parametres" data-icone="reglages" aria-current="page">Paramètres</a>`,
		// The side bar button works only with apparence.js, which shows it.
		`<button type="button" class="mosaune-barre-bascule" data-icone="barre-reduire" data-mosaune-barre-bascule data-mosaune-garder aria-label="Réduire la barre latérale" title="Réduire la barre latérale" hidden></button>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if strings.Contains(body, "style=") || strings.Contains(body, "<style") {
		t.Fatal("inline style")
	}
}
