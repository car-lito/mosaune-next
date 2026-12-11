package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func call(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errs)
	return code, out.String() + errs.String()
}

// Exit codes drive the workflow: only a clear answer lets publication go on.
func TestRequireExitCodes(t *testing.T) {
	status := 404
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"token":"t"}`))
			return
		}
		w.WriteHeader(status)
		if status == 404 {
			_, _ = w.Write([]byte(`{"errors":[{"code":"MANIFEST_UNKNOWN"}]}`))
		}
	}))
	defer srv.Close()
	t.Setenv("REGISTRY_BASE", srv.URL)
	if code, _ := call(t, "", "require-absent", "car-lito/mosaune-next", "0.1.1"); code != 0 {
		t.Fatal("absent tag refused")
	}
	if code, _ := call(t, "", "require-present", "car-lito/mosaune-next", "0.1.0"); code != 1 {
		t.Fatal("absent previous accepted")
	}
	status = 200
	if code, _ := call(t, "", "require-absent", "car-lito/mosaune-next", "0.1.1"); code != 1 {
		t.Fatal("existing tag accepted")
	}
	status = 503
	for _, cmd := range []string{"require-absent", "require-present"} {
		if code, out := call(t, "", cmd, "car-lito/mosaune-next", "0.1.1"); code != 1 || !strings.Contains(out, "indéterminé") {
			t.Fatal(cmd, "outage accepted", out)
		}
	}
}

func TestPreviousCommand(t *testing.T) {
	if code, out := call(t, "v0.1.0\nv0.1.1\n", "previous", "0.1.1"); code != 0 || strings.TrimSpace(out) != "0.1.0" {
		t.Fatal(code, out)
	}
	if code, out := call(t, "v0.1.0\n", "previous", "0.1.0"); code != 0 || strings.TrimSpace(out) != "" {
		t.Fatal("first version", code, out)
	}
}

func TestCheckPageCommand(t *testing.T) {
	page := `<strong id="version">0.1.0</strong> avec la version <span id="created-with">0.1.0</span> version <span id="previous-version">0.1.0</span>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(page)) }))
	defer srv.Close()
	if code, out := call(t, "", "check-page", srv.URL, "0.1.0", "0.1.0", "0.1.0"); code != 0 {
		t.Fatal(out)
	}
	if code, _ := call(t, "", "check-page", srv.URL, "0.1.0", "0.1.0", "0.1.1"); code != 1 {
		t.Fatal("wrong previous start accepted")
	}
	if code, _ := call(t, "", "check-page", srv.URL, "0.1.0", "0.1.0"); code != 1 {
		t.Fatal("first start expected, previous accepted")
	}
}
