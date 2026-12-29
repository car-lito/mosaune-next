package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestPageShowsTheRunningVersion(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	s := &Server{Build: BuildInfo{Version: "0.1.0", Commit: "abc1234", Built: "2026-12-11T08:00:00Z"}, Volume: OpenInstance(dir, "0.1.0", now), Started: now}
	h := s.Handler()

	w := get(t, h, "/")
	body := w.Body.String()
	if !strings.Contains(body, "Pour commencer") || !strings.Contains(body, `href="/parametres/extensions"`) {
		t.Fatal("empty kernel", body)
	}
	body += get(t, h, "/parametres").Body.String() + get(t, h, "/parametres/extensions").Body.String()
	if w.Code != 200 || !strings.Contains(body, `<strong id="version">0.1.0</strong>`) || !strings.Contains(body, "abc1234") {
		t.Fatal("page", w.Code, body)
	}
	if !strings.Contains(body, "premier démarrage") || !strings.Contains(body, "Aucune extension installée") {
		t.Fatal("page content", body)
	}
	// Issue #5: no-referrer makes browsers post our own forms with
	// "Origin: null", which the origin check refuses.
	if w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") || w.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatal("headers", w.Header())
	}
	if strings.Contains(body, "<style") || strings.Contains(body, "style=") {
		t.Fatal("the raw page must not fix a visual style")
	}

	w = get(t, h, "/api/version")
	var info BuildInfo
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &info) != nil || info != s.Build {
		t.Fatal("api", w.Code, w.Body.String())
	}
	if w = get(t, h, "/healthz"); w.Code != 200 {
		t.Fatal("health", w.Code)
	}
	for _, path := range []string{"/films", "/api", "/index.html"} {
		if w = get(t, h, path); w.Code != 404 {
			t.Fatal("unknown route", path, w.Code)
		}
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal("POST /", w.Code)
	}
}

func TestPageEscapesBuildValues(t *testing.T) {
	s := &Server{Build: BuildInfo{Version: `<script>x</script>`}, Volume: VolumeState{Problem: "<b>"}}
	body := get(t, s.Handler(), "/").Body.String() + get(t, s.Handler(), "/parametres").Body.String()
	if strings.Contains(body, "<script>") || strings.Contains(body, "<b>") {
		t.Fatal("unescaped value", body)
	}
}

// Update A → B, then rollback B → A, on the same volume: each start reads the
// record left by the other version.
func TestInstanceSurvivesUpdateAndRollback(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	steps := []struct{ running, previous string }{{"0.1.0", ""}, {"0.1.1", "0.1.0"}, {"0.1.0", "0.1.1"}}
	for i, step := range steps {
		v := OpenInstance(dir, step.running, t0.Add(time.Duration(i)*time.Hour))
		if v.Problem != "" || v.Instance == nil {
			t.Fatal(step, v.Problem)
		}
		in := v.Instance
		if in.CreatedWith != "0.1.0" || !in.Created.Equal(t0) || in.PreviousVersion != step.previous || in.CurrentVersion != step.running {
			t.Fatalf("step %d: %+v", i, in)
		}
	}
	// A newer version may add fields: an older one still reads the record.
	raw, _ := os.ReadFile(filepath.Join(dir, instanceFile))
	var fields map[string]any
	_ = json.Unmarshal(raw, &fields)
	fields["added_later"] = "x"
	raw, _ = json.Marshal(fields)
	if err := os.WriteFile(filepath.Join(dir, instanceFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if v := OpenInstance(dir, "0.1.0", t0.Add(5*time.Hour)); v.Problem != "" || v.Instance.PreviousVersion != "0.1.0" {
		t.Fatal("unknown field", v.Problem)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".instance-*")); len(left) != 0 {
		t.Fatal("temporary file left", left)
	}
}

func TestInstanceProblemsAreReported(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, instanceFile)
	if err := os.WriteFile(path, []byte("{pas du json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v := OpenInstance(dir, "0.1.0", time.Now()); v.Instance != nil || !strings.Contains(v.Problem, "illisible") {
		t.Fatal("corrupt record", v)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "{pas du json" {
		t.Fatal("corrupt record overwritten")
	}
	if v := OpenInstance(filepath.Join(dir, "absent"), "0.1.0", time.Now()); v.Instance != nil || v.Problem == "" || strings.Contains(v.Problem, dir) {
		t.Fatal("missing folder", v)
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		locked := t.TempDir()
		if err := os.Chmod(locked, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		if v := OpenInstance(locked, "0.1.0", time.Now()); v.Instance != nil || !strings.Contains(v.Problem, "permission refusée") {
			t.Fatal("read-only volume", v)
		}
	}
}
