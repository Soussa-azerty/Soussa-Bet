package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"soussabet/backend/internal/config"
)

func testConfig(trust bool) config.Config {
	var cfg config.Config
	cfg.TrustCloudflare = trust
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "example.tn", "office.example.tn", "hooks.example.tn"
	return cfg
}

func say(s string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, s)
	})
}

func do(h http.Handler, method, host, path string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, body)
	r.Host = host
	r.RemoteAddr = "10.0.0.5:4321"
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func problemCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var p struct{ Code string }
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %q is not a problem: %v", w.Body.String(), err)
	}
	return p.Code
}

func TestClientIPIgnoresXForwardedFor(t *testing.T) {
	ip := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, ClientIP(r).String()) })
	headers := map[string]string{"CF-Connecting-IP": "41.226.10.77", "X-Forwarded-For": "1.2.3.4"}

	trusted := newHandler(testConfig(true), slog.New(slog.DiscardHandler), ip, nil, nil)
	if got := do(trusted, "GET", "example.tn", "/api/x", nil, headers).Body.String(); got != "41.226.10.77" {
		t.Errorf("trusted: client IP = %q, want 41.226.10.77", got)
	}
	untrusted := newHandler(testConfig(false), slog.New(slog.DiscardHandler), ip, nil, nil)
	if got := do(untrusted, "GET", "example.tn", "/api/x", nil, headers).Body.String(); got != "10.0.0.5" {
		t.Errorf("untrusted: client IP = %q, want the connection address 10.0.0.5", got)
	}
}

func TestHostRouting(t *testing.T) {
	h := newHandler(testConfig(false), slog.New(slog.DiscardHandler), say("player"), say("office"), say("hooks"))

	if got := do(h, "GET", "office.example.tn", "/api/office/x", nil, nil).Body.String(); got != "office" {
		t.Errorf("office host: got %q, want the office handler", got)
	}
	if got := do(h, "GET", "example.tn:443", "/api/session", nil, nil).Body.String(); got != "player" {
		t.Errorf("player host with port: got %q, want the player handler", got)
	}
	if got := do(h, "POST", "hooks.example.tn", "/hooks/casino/x", nil, nil).Body.String(); got != "hooks" {
		t.Errorf("hooks host: got %q, want the hooks handler", got)
	}
	for _, c := range []struct{ host, path string }{
		{"example.tn", "/api/office/x"},
		{"example.tn", "/hooks/casino/x"},
		{"office.example.tn", "/hooks/casino/x"},
		{"hooks.example.tn", "/api/session"},
	} {
		w := do(h, "GET", c.host, c.path, nil, nil)
		if w.Code != http.StatusNotFound || problemCode(t, w) != "NOT_FOUND" {
			t.Errorf("%s%s: status %d %q, want 404 NOT_FOUND", c.host, c.path, w.Code, w.Body.String())
		}
	}
	if w := do(h, "GET", "evil.example", "/api/session", nil, nil); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("unknown host: status %d, want 421", w.Code)
	}
}

func TestPanicReturnsProblem(t *testing.T) {
	var logs bytes.Buffer
	boom := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom: secret detail") })
	h := newHandler(testConfig(false), slog.New(slog.NewJSONHandler(&logs, nil)), boom, nil, nil)

	w := do(h, "GET", "example.tn", "/api/x", nil, nil)
	if w.Code != http.StatusInternalServerError || problemCode(t, w) != "INTERNAL" {
		t.Fatalf("status %d %q, want 500 INTERNAL", w.Code, w.Body.String())
	}
	if body := w.Body.String(); strings.Contains(body, "boom") || strings.Contains(body, "goroutine") {
		t.Errorf("body leaks the panic: %s", body)
	}
	id := w.Header().Get("X-Request-ID")
	if id == "" || !strings.Contains(logs.String(), id) || !strings.Contains(logs.String(), "boom") {
		t.Errorf("log %q should record the panic with request ID %q", logs.String(), id)
	}
}

func TestBodyLimit(t *testing.T) {
	h := newHandler(testConfig(false), slog.New(slog.DiscardHandler), say("ok"), nil, nil)
	if w := do(h, "POST", "example.tn", "/api/x", bytes.NewReader(make([]byte, 1<<20+1)), nil); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("1 MB + 1 byte: status %d, want 413", w.Code)
	}
	if w := do(h, "POST", "example.tn", "/api/x", bytes.NewReader(make([]byte, 1<<20)), nil); w.Code != http.StatusOK {
		t.Errorf("exactly 1 MB: status %d, want 200", w.Code)
	}
}

func TestTimeouts(t *testing.T) {
	s := NewServer(testConfig(false), say("p"), say("o"), say("h"))
	if s.ReadHeaderTimeout != 5*time.Second || s.ReadTimeout != 15*time.Second || s.WriteTimeout != 30*time.Second ||
		s.IdleTimeout != 120*time.Second || s.MaxHeaderBytes != 16<<10 {
		t.Errorf("timeouts = %v/%v/%v/%v max header %d", s.ReadHeaderTimeout, s.ReadTimeout, s.WriteTimeout, s.IdleTimeout, s.MaxHeaderBytes)
	}
}

func TestHealthAndReadiness(t *testing.T) {
	ok := newHandler(testConfig(false), slog.New(slog.DiscardHandler), say("p"), nil, nil)
	// Container health checks call localhost:8080, so these answer on any host.
	if w := do(ok, "GET", "localhost:8080", "/healthz", nil, nil); w.Code != http.StatusOK {
		t.Errorf("/healthz: status %d, want 200", w.Code)
	}
	if w := do(ok, "GET", "localhost:8080", "/readyz", nil, nil); w.Code != http.StatusOK {
		t.Errorf("/readyz with no checks: status %d, want 200", w.Code)
	}
	failing := newHandler(testConfig(false), slog.New(slog.DiscardHandler), say("p"), nil, nil,
		func(context.Context) error { return errors.New("db down") })
	w := do(failing, "GET", "localhost:8080", "/readyz", nil, nil)
	if w.Code != http.StatusServiceUnavailable || problemCode(t, w) != "NOT_READY" || strings.Contains(w.Body.String(), "db down") {
		t.Errorf("/readyz failing: status %d %q, want 503 NOT_READY without internals", w.Code, w.Body.String())
	}
}

func TestAPIAnswersAreNotStored(t *testing.T) {
	h := newHandler(testConfig(false), slog.New(slog.DiscardHandler), say("player"), nil, nil)
	if got := do(h, "GET", "example.tn", "/api/wallet", nil, nil).Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control %q, want no-store by default", got)
	}
}
