package core

import (
	"strings"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// Général shows its times in the zone, and says when it is unknown.
func TestHomeZone(t *testing.T) {
	zone, err := extension.ParseZone("Europe/Brussels")
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 7, 1, 22, 30, 0, 0, time.UTC)
	body := get(t, (&Server{Zone: zone, Started: started}).Handler(), "/parametres").Body.String()
	for _, want := range []string{`<dd id="zone">Europe/Brussels</dd>`, "2026-07-02 00:30:00 CEST"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if strings.Contains(body, `id="zone-problem"`) {
		t.Fatal("problem")
	}
	home := (&Server{Started: started, ZoneProblem: "inconnu"}).Handler()
	if b := get(t, home, "/").Body.String(); !strings.Contains(b, `inconnu <a href="/parametres">`) {
		t.Fatal("not told on the home page", b)
	}
	body = get(t, (&Server{Started: started, ZoneProblem: "inconnu"}).Handler(), "/parametres").Body.String()
	if !strings.Contains(body, `id="zone-problem"`) || !strings.Contains(body, `<dd id="zone">UTC</dd>`) || !strings.Contains(body, "2026-07-01 22:30:00 UTC") {
		t.Fatal(body)
	}
}

// Reloading the answer to a form of the extensions goes back to their list.
func TestFormAddressReloaded(t *testing.T) {
	w := get(t, (&Server{}).Handler(), "/extensions/films/installer")
	if w.Code != 303 || w.Header().Get("Location") != "/parametres/extensions" {
		t.Fatal(w.Code, w.Header())
	}
}
