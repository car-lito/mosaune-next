package release

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaune/internal/core"
)

// kernelPage renders the real kernel page for a volume that went through the
// given versions, in order, so the checks read what the image serves.
func kernelPage(t *testing.T, versions ...string) string {
	t.Helper()
	dir := t.TempDir()
	var volume core.VolumeState
	for i, v := range versions {
		volume = core.OpenInstance(dir, v, time.Date(2026, 12, 11, 12, 18, 7+i, 0, time.UTC))
	}
	s := &core.Server{Build: core.BuildInfo{Version: versions[len(versions)-1]}, Volume: volume, Started: time.Now()}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/parametres", nil))
	return w.Body.String()
}

func TestPageChecksFollowTheTransitions(t *testing.T) {
	steps := []struct {
		versions                   []string
		version, created, previous string
	}{
		{[]string{"0.1.0"}, "0.1.0", "0.1.0", ""},
		{[]string{"0.1.0", "0.1.1"}, "0.1.1", "0.1.0", "0.1.0"},
		{[]string{"0.1.0", "0.1.1", "0.1.0"}, "0.1.0", "0.1.0", "0.1.1"},
	}
	for _, step := range steps {
		state, err := ReadPage(kernelPage(t, step.versions...))
		if err != nil {
			t.Fatal(step.versions, err)
		}
		if err = state.Expect(step.version, step.created, step.previous); err != nil {
			t.Fatal(step.versions, err)
		}
	}
}

// #2: the creation line says "version 0.1.0"; a wrong previous start must
// still fail.
func TestOnlyThePreviousStartIsWrong(t *testing.T) {
	// Rollback 0.1.1 → 0.1.0 expected "previous 0.1.1"; this volume shows 0.1.0.
	page := kernelPage(t, "0.1.0", "0.1.0")
	if !strings.Contains(page, "version <span id=\"created-with\">0.1.0</span>") {
		t.Fatal("fixture")
	}
	state, err := ReadPage(page)
	if err != nil {
		t.Fatal(err)
	}
	if err = state.Expect("0.1.0", "0.1.0", "0.1.1"); err == nil || !strings.Contains(err.Error(), "démarrage précédent") {
		t.Fatal("wrong previous start accepted", err)
	}
	// Expected previous 0.1.0, page says first start while "0.1.0" appears elsewhere.
	state, _ = ReadPage(kernelPage(t, "0.1.0"))
	if err = state.Expect("0.1.0", "0.1.0", "0.1.0"); err == nil {
		t.Fatal("first start accepted as previous 0.1.0")
	}
	// Wrong creation version alone.
	state, _ = ReadPage(kernelPage(t, "0.1.1", "0.1.0"))
	if err = state.Expect("0.1.0", "0.1.0", "0.1.1"); err == nil || !strings.Contains(err.Error(), "créée") {
		t.Fatal("wrong creation version accepted", err)
	}
}

// Pages served by the published 0.1.0 image (testdata, captured from that
// build): no volume markers, read line by line. Updates from and rollbacks
// to 0.1.0 depend on it.
func TestPage010(t *testing.T) {
	read := func(name string) PageState {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		state, err := ReadPage(string(raw))
		if err != nil {
			t.Fatal(name, err)
		}
		return state
	}
	first := read("page-0.1.0-first.html")
	if err := first.Expect("0.1.0", "0.1.0", ""); err != nil {
		t.Fatal(err)
	}
	again := read("page-0.1.0-after-0.1.0.html")
	if err := again.Expect("0.1.0", "0.1.0", "0.1.0"); err != nil {
		t.Fatal(err)
	}
	// Rollback expects "previous 0.1.1"; the creation line still says
	// "version 0.1.0" and must not satisfy it.
	if err := again.Expect("0.1.0", "0.1.0", "0.1.1"); err == nil || !strings.Contains(err.Error(), "démarrage précédent") {
		t.Fatal("wrong previous start accepted on a 0.1.0 page", err)
	}
	if err := first.Expect("0.1.0", "0.1.0", "0.1.0"); err == nil {
		t.Fatal("first start accepted as previous 0.1.0 on a 0.1.0 page")
	}
	if err := again.Expect("0.1.0", "0.1.1", "0.1.0"); err == nil {
		t.Fatal("wrong creation version accepted on a 0.1.0 page")
	}
	// A 0.1.0 page with a volume problem has neither line.
	if _, err := ReadPage(`<strong id="version">0.1.0</strong><p><strong>Problème :</strong> x</p>`); err == nil {
		t.Fatal("0.1.0 page without volume lines accepted")
	}
}

func TestPageWithoutClearValuesIsRefused(t *testing.T) {
	for name, page := range map[string]string{
		"no volume":   `<strong id="version">0.1.0</strong>`,
		"no version":  `<span id="created-with">0.1.0</span><span id="first-start">x</span>`,
		"both starts": `<strong id="version">0.1.0</strong><span id="created-with">0.1.0</span><span id="first-start">x</span><span id="previous-version">0.1.0</span>`,
		"neither":     `<strong id="version">0.1.0</strong><span id="created-with">0.1.0</span>`,
		"twice":       `<strong id="version">0.1.0</strong><strong id="version">0.1.1</strong><span id="created-with">0.1.0</span><span id="first-start">x</span>`,
	} {
		if _, err := ReadPage(page); err == nil {
			t.Fatal(name, "accepted")
		}
	}
}

func TestRegistryAnswers(t *testing.T) {
	cases := []struct {
		name          string
		token, status int
		body          string
		want          TagState
		indeterminate bool
	}{
		{"present", 200, 200, `{}`, TagPresent, false},
		{"absent", 200, 404, `{"errors":[{"code":"MANIFEST_UNKNOWN"}]}`, TagAbsent, false},
		{"unknown repository", 200, 404, `{"errors":[{"code":"NAME_UNKNOWN"}]}`, TagAbsent, false},
		{"404 without code", 200, 404, `not found`, 0, true},
		{"404 other code", 200, 404, `{"errors":[{"code":"DENIED"}]}`, 0, true},
		{"denied", 200, 403, `{"errors":[{"code":"DENIED"}]}`, 0, true},
		{"unauthorized", 200, 401, `{}`, 0, true},
		{"outage", 200, 503, ``, 0, true},
		{"token refused", 403, 200, `{}`, 0, true},
		{"token outage", 500, 200, `{}`, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/token":
					if r.URL.Query().Get("scope") != "repository:car-lito/mosaune-next:pull" {
						t.Error("scope", r.URL.RawQuery)
					}
					w.WriteHeader(c.token)
					_, _ = w.Write([]byte(`{"token":"jeton-essai"}`))
				case r.URL.Path == "/v2/car-lito/mosaune-next/manifests/0.1.1":
					if r.Header.Get("Authorization") != "Bearer jeton-essai" {
						t.Error("token not sent")
					}
					w.WriteHeader(c.status)
					_, _ = w.Write([]byte(c.body))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			reg := Registry{Base: srv.URL, Client: srv.Client()}
			state, err := reg.State(context.Background(), "car-lito/mosaune-next", "0.1.1")
			if c.indeterminate {
				if err == nil {
					t.Fatal("indeterminate answer read as", state)
				}
				return
			}
			if err != nil || state != c.want {
				t.Fatal(state, err)
			}
		})
	}
	// Registry unreachable.
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	if _, err := (Registry{Base: srv.URL, Client: http.DefaultClient}).State(context.Background(), "car-lito/mosaune-next", "0.1.1"); err == nil {
		t.Fatal("unreachable registry accepted")
	}
}

func TestPrevious(t *testing.T) {
	tags := []string{"v0.1.0", "v0.1.1", "v0.1.10", "essai", "v0.1", "0.1.5", "v01.2.3", ""}
	cases := map[string]string{"0.1.11": "0.1.10", "0.2.0": "0.1.10"}
	for current, want := range cases {
		if got, err := Previous(current, tags); err != nil || got != want {
			t.Fatal(current, got, err)
		}
	}
	if got, err := Previous("0.1.0", []string{"v0.1.0"}); err != nil || got != "" {
		t.Fatal("first version", got, err)
	}
	if _, err := Previous("0.1.2", tags); err == nil {
		t.Fatal("version below an existing tag accepted")
	}
	if _, err := Previous("v0.1.2", nil); err == nil {
		t.Fatal("invalid version accepted")
	}
}
