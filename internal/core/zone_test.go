package core

import (
	"strings"
	"testing"
	"time"

	"mosaune/internal/extension"
)

// The home page shows its times in the zone, and says when it is unknown.
func TestHomeZone(t *testing.T) {
	zone, err := extension.ParseZone("Europe/Brussels")
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 7, 1, 22, 30, 0, 0, time.UTC)
	body := get(t, (&Server{Zone: zone, Started: started}).Handler(), "/").Body.String()
	for _, want := range []string{`<dd id="zone">Europe/Brussels</dd>`, "2026-07-02 00:30:00 CEST"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if strings.Contains(body, `id="zone-problem"`) {
		t.Fatal("problem")
	}
	body = get(t, (&Server{Started: started, ZoneProblem: "inconnu"}).Handler(), "/").Body.String()
	if !strings.Contains(body, `id="zone-problem"`) || !strings.Contains(body, `<dd id="zone">UTC</dd>`) || !strings.Contains(body, "2026-07-01 22:30:00 UTC") {
		t.Fatal(body)
	}
}

// Reloading the answer to a form of the home page goes home.
func TestFormAddressReloaded(t *testing.T) {
	w := get(t, (&Server{}).Handler(), "/extensions/films/installer")
	if w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatal(w.Code, w.Header())
	}
}
