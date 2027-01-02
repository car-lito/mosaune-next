package extension

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

// The names are those read by lecteur/web/file.js.
func TestWriteQueue(t *testing.T) {
	w := httptest.NewRecorder()
	err := WriteQueue(w, Queue{Title: "Soirées", Items: []QueueItem{{Source: "/x/films/fichier/a", Type: "video/mp4", Title: "Un", Image: "/x/tmdb/a.jpg"}, {Source: "/x/films/fichier/b", Title: "Deux"}}})
	want := `{"titre":"Soirées","elements":[{"src":"/x/films/fichier/a","type":"video/mp4","titre":"Un","image":"/x/tmdb/a.jpg"},{"src":"/x/films/fichier/b","titre":"Deux"}]}`
	if err != nil || w.Code != 200 || strings.TrimSpace(w.Body.String()) != want || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Fatal(err, w.Code, w.Header(), w.Body.String())
	}
	w = httptest.NewRecorder()
	if err := WriteQueue(w, Queue{Title: "Vide"}); err != nil || strings.TrimSpace(w.Body.String()) != `{"titre":"Vide","elements":[]}` {
		t.Fatal(err, w.Body.String())
	}
	full := make([]QueueItem, MaxQueue+1)
	for i := range full {
		full[i].Source = "/a"
	}
	if err := WriteQueue(httptest.NewRecorder(), Queue{Items: full[1:]}); err != nil {
		t.Fatal(err)
	}
	for name, items := range map[string][]QueueItem{
		"too long":   full,
		"no source":  {{Title: "x"}},
		"elsewhere":  {{Source: "https://exemple.test/a"}},
		"other host": {{Source: "//exemple.test/a"}},
		"backslash":  {{Source: `/\exemple.test/a`}},
		"image":      {{Source: "/a", Image: "https://exemple.test/a.jpg"}},
	} {
		w := httptest.NewRecorder()
		if err := WriteQueue(w, Queue{Items: items}); !errors.Is(err, ErrQueue) || w.Code != 500 || strings.Contains(w.Body.String(), "elements") {
			t.Error(name, err, w.Code, w.Body.String())
		}
	}
}
