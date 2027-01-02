package lecteur

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mosaune/internal/extension"
)

func TestServesThePlayer(t *testing.T) {
	m := New().Manifest()
	if m.ID != "lecteur" || !slices.Equal(m.Provides, []string{extension.VideoPlayer, extension.VideoQueue}) || len(m.Needs) != 0 {
		t.Fatal(m)
	}
	run, err := New().Start(extension.Env{})
	if err != nil {
		t.Fatal(err)
	}
	for path, kind := range map[string]string{"/lecteur.js": "text/javascript", "/lecteur.css": "text/css", "/file.js": "text/javascript", "/enchainement.js": "text/javascript", "/enchainement.css": "text/css"} {
		w := httptest.NewRecorder()
		run.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), kind) {
			t.Fatal(path, w.Code, w.Header())
		}
		// The browser's own control bar is never asked for.
		if path == "/lecteur.js" && (strings.Contains(w.Body.String(), "<video controls") || strings.Contains(w.Body.String(), ".controls = true") || !strings.Contains(w.Body.String(), "data-mosaune-lire")) {
			t.Fatal("lecteur.js")
		}
	}
	w := httptest.NewRecorder()
	run.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/lecteur.js", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal(w.Code)
	}
	if run.Sections() != nil {
		t.Fatal("the player adds no section")
	}
}
