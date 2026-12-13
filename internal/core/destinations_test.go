package core

import (
	"context"
	"strings"
	"testing"

	"mosaune/internal/extension"
)

func TestLocalPath(t *testing.T) {
	good := map[string]string{
		"/x/films/fiche/a":               "/x/films/fiche/a",
		"/x/tmdb/affiche/w185/a.jpg":     "/x/tmdb/affiche/w185/a.jpg",
		"/x/films/externe/42":            "/x/films/externe/42",
		"/x/films/":                      "/x/films/",
		"/recherche?q=un+deux&type=film": "/recherche?q=un+deux&type=film",
		"/x/films/l%C3%A9a":              "/x/films/l%C3%A9a",
		"/x/films/léa":                   "/x/films/l%C3%A9a",
	}
	for in, want := range good {
		if got, ok := localPath(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{
		"", "x/films", "//exemple.org/a", "/\\exemple.org/a", "/\t/exemple.org", "/\n/exemple.org",
		"https://exemple.org/a", "javascript:alert(1)", "/x/../admin", "/x/./a", "/x/%2e%2e/admin",
		"/a b", "/a\"b", "/a<b", "/a'b", "/a`b", "/a#frag", "/a b", "/a\x7fb", "/" + strings.Repeat("a", 2100),
		"/a?b=%zz", string([]byte{'/', 0xff}),
	} {
		if got, ok := localPath(in); ok {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

func TestExternalURL(t *testing.T) {
	for _, in := range []string{"https://www.themoviedb.org/movie/42", "https://exemple.org:8443/a?b=c#d"} {
		if got, ok := externalURL(in); !ok || got != in {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{
		"http://exemple.org/", "https://", "https:///a", "https://user@exemple.org/", "https://exemple/",
		"https://exe_mple.org/", "https://-a.org/", "https://exemple.org:abc/", "https://exemple.org/a b",
		"https://exemple.org/\x00", "https:exemple.org", "javascript://exemple.org/%0aalert(1)", "//exemple.org/",
		"https://exemple.org\\@autre.org/", "https://" + strings.Repeat("a", 64) + ".org/",
	} {
		if got, ok := externalURL(in); ok {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

// A result with a refused address or title is left out; a refused image
// only leaves its image out; ordinary links and thumbnails are kept.
func TestKeepResultsChecks(t *testing.T) {
	in := []extension.Result{
		{Title: " Ordinaire ", Href: "/x/films/externe/1", Image: "/x/tmdb/affiche/w185/a.jpg", Year: 2001, Kind: extension.KindFilm},
		{Title: "Site", Href: "https://www.themoviedb.org/movie/2", External: true, InLibrary: true},
		{Title: "Image refusée", Href: "/x/films/externe/3", Image: "//exemple.org/a.jpg"},
		{Title: "Lien refusé", Href: "/\\exemple.org"},
		{Title: "Externe non marqué", Href: "https://exemple.org/"},
		{Title: "Externe en http", Href: "http://exemple.org/", External: true},
		{Title: "Ligne\nnouvelle", Href: "/x/a"},
		{Title: strings.Repeat("t", 301), Href: "/x/a"},
		{Title: "  ", Href: "/x/a"},
		{Title: "Année", Href: "/x/b", Year: 123456, Kind: "Pas Valide"},
	}
	out := keepResults(in, 10)
	if len(out) != 4 {
		t.Fatalf("%+v", out)
	}
	if out[0].Title != "Ordinaire" || out[0].Image != "/x/tmdb/affiche/w185/a.jpg" || out[0].Year != 2001 {
		t.Fatalf("%+v", out[0])
	}
	if out[1].Href != "https://www.themoviedb.org/movie/2" || out[1].InLibrary {
		t.Fatalf("%+v", out[1])
	}
	if out[2].Title != "Image refusée" || out[2].Image != "" {
		t.Fatalf("%+v", out[2])
	}
	if out[3].Year != 0 || out[3].Kind != "" {
		t.Fatalf("%+v", out[3])
	}
	if got := keepResults(in, 1); len(got) != 1 {
		t.Fatal(got)
	}
}

// An illustration refused by the kernel is not shown: the next illustrator
// is asked.
func TestImageRefusedPath(t *testing.T) {
	exts := open(t,
		probe{id: "rayon", items: films(extension.Item{ID: "a", Title: "Film"})},
		probe{id: "premier", image: func(context.Context, extension.Entry) string { return "/\t/exemple.org/a.jpg" }},
		probe{id: "second", image: func(context.Context, extension.Entry) string { return "/x/second/a b.jpg" }},
		probe{id: "troisieme", image: func(context.Context, extension.Entry) string { return "/x/troisieme/léa.jpg" }},
	)
	if img := exts.Image(context.Background(), "rayon/a"); img != "/x/troisieme/l%C3%A9a.jpg" {
		t.Fatal(img)
	}
}
