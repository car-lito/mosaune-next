package tmdb

import (
	"context"
	"maps"
	"testing"
)

func TestCountries(t *testing.T) {
	if len(countryNames) < 240 {
		t.Fatal(len(countryNames))
	}
	for code, name := range countryNames {
		if len(code) != 2 || code[0] < 'A' || code[1] > 'Z' || len(name) < 4 {
			t.Error(code, name)
		}
	}
	for _, c := range []struct {
		in   named
		want string
	}{{named{Code: "US", Name: "United States of America"}, "États-Unis"}, {named{Code: "QQ", Name: "Ailleurs"}, "Ailleurs"}, {named{Name: "France"}, "France"}} {
		if got := country(c.in); got != c.want {
			t.Error(c.in, got)
		}
	}
}

// The latest portrait known, or the one the user chose; nobody else's.
func TestPortraitsOfPeople(t *testing.T) {
	r := &running{}
	r.credits.films = map[int][]credit{
		1: {{Person: 5, Name: "A", Photo: "/ancien.jpg", Cast: true}, {Person: 6, Name: "B"}},
		2: {{Person: 5, Name: "A", Photo: "/ancien.jpg"}, {Person: 7, Name: "C", Photo: "/c.jpg"}},
	}
	r.custom = openPeopleCustom(t.TempDir())
	r.custom.saved.People["6"] = personCustom{Portrait: "/choisi.jpg"}
	got := r.Portraits(context.Background(), []string{"5", "6", "8", "x", "-1", ""})
	if !maps.Equal(got, map[string]string{"5": "/x/tmdb/affiche/w185/ancien.jpg", "6": "/x/tmdb/affiche/w185/choisi.jpg"}) {
		t.Fatal(got)
	}
}
