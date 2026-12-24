package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
		}
	}))
	defer ok.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(ok.URL, "http://"))
	if healthcheck("0.0.0.0:"+port) != 0 {
		t.Fatal("healthy server reported down")
	}
	ok.Close()
	if healthcheck("0.0.0.0:"+port) != 1 {
		t.Fatal("stopped server reported up")
	}
	if healthcheck("sans-port") != 1 {
		t.Fatal("invalid address accepted")
	}
}

func TestVersionFlag(t *testing.T) {
	if run([]string{"-version"}) != 0 || run([]string{"-inconnu"}) != 2 {
		t.Fatal("flags")
	}
}

func TestTimeZone(t *testing.T) {
	if z, problem := timeZone("Europe/Brussels"); problem != "" || z.Country() != "BE" {
		t.Error(z, problem)
	}
	if z, problem := timeZone(""); problem != "" || z.Country() != "" {
		t.Error(z, problem)
	}
	z, problem := timeZone("Europe/Bruxelles")
	if problem == "" || z.Format(time.Unix(0, 0)) != "1970-01-01 00:00:00 UTC" {
		t.Error(z, problem)
	}
}
