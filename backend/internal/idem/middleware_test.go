package idem_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"soussabet/backend/internal/idem"
)

func TestRequireNeedsKey(t *testing.T) {
	h := idem.Require(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("handler reached") }))
	for _, key := range []string{"", "not-a-uuid"} {
		r := httptest.NewRequest(http.MethodPost, "/api/office/transfers", strings.NewReader(`{}`))
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"IDEMPOTENCY_KEY_REQUIRED"`) {
			t.Errorf("key %q: %d %s, want 400 IDEMPOTENCY_KEY_REQUIRED", key, rec.Code, rec.Body)
		}
	}
}

func TestRequireTooLargeBody(t *testing.T) {
	h := idem.Require(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("handler reached") }))
	r := httptest.NewRequest(http.MethodPost, "/api/deposits", strings.NewReader(strings.Repeat("x", 100)))
	r.Header.Set("Idempotency-Key", "0b9e2a3c-6f0d-4c1e-9a55-2f3d1c7e8b10")
	rec := httptest.NewRecorder()
	r.Body = http.MaxBytesReader(rec, r.Body, 10) // what httpx does for every request
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("%d %s, want 413", rec.Code, rec.Body)
	}
}

// TestRequireHashesMethodPathBody: the handler gets the key, a hash that changes with method, path or body, and
// the body still readable.
func TestRequireHashesMethodPathBody(t *testing.T) {
	type seen struct {
		req  idem.Request
		body string
	}
	var got seen
	h := idem.Require(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		req, ok := idem.FromContext(r.Context())
		if !ok {
			t.Fatal("no idempotency request in the context")
		}
		b, _ := io.ReadAll(r.Body)
		got = seen{req, string(b)}
	}))
	call := func(method, path, body string) seen {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Idempotency-Key", "0b9e2a3c-6f0d-4c1e-9a55-2f3d1c7e8b10")
		h.ServeHTTP(httptest.NewRecorder(), r)
		return got
	}
	base := call(http.MethodPost, "/api/withdrawals", `{"amountMillimes":5000}`)
	if base.body != `{"amountMillimes":5000}` || base.req.Key.String() != "0b9e2a3c-6f0d-4c1e-9a55-2f3d1c7e8b10" {
		t.Fatalf("handler saw %+v", base)
	}
	if again := call(http.MethodPost, "/api/withdrawals", `{"amountMillimes":5000}`); again.req.Hash != base.req.Hash {
		t.Fatal("same request, different hash")
	}
	for _, c := range [][3]string{
		{http.MethodPost, "/api/withdrawals", `{"amountMillimes":5001}`},
		{http.MethodPost, "/api/deposits", `{"amountMillimes":5000}`},
		{http.MethodPut, "/api/withdrawals", `{"amountMillimes":5000}`},
	} {
		if other := call(c[0], c[1], c[2]); other.req.Hash == base.req.Hash {
			t.Errorf("%v hashes like the base request", c)
		}
	}
}
