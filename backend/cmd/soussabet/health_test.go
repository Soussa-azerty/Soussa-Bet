package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

// `soussabet health <url>` is the container health check (the distroless image has no shell or curl).
func TestHealthReady(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	if code := run([]string{"health", srv.URL + "/readyz"}, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}
}

func TestHealthNotReady(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	if code := run([]string{"health", srv.URL}, &out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1 on 503", code)
	}
}

func TestHealthUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	var out, errOut bytes.Buffer
	if code := run([]string{"health", srv.URL}, &out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1 when nothing listens", code)
	}
}
