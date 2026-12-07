//go:build integration

package safer_test

import (
	"net/http"
	"testing"

	"soussabet/backend/internal/authtest"
)

// TestSaferAnswersMatchContract (plan Task 7.8): every safer-gambling route answers as openapi.yaml says, refusals
// included.
func TestSaferAnswersMatchContract(t *testing.T) {
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	w := newWorld(t)
	b := w.browser()
	c := func(method, path string, r authtest.Reply) { t.Helper(); authtest.Check(t, doc, method, path, r) }
	c("GET", "/me/safer-gambling", b.Do(http.MethodGet, "/api/me/safer-gambling", nil, ""))
	c("PUT", "/me/safer-gambling/loss-limit", put(b, "loss-limit", map[string]any{"period": "week", "amountMillimes": 50_000}))
	c("PUT", "/me/safer-gambling/loss-limit", put(b, "loss-limit", map[string]any{"period": "week", "amountMillimes": nil})) // a removal, pending
	c("PUT", "/me/safer-gambling/loss-limit", put(b, "loss-limit", map[string]any{"period": "year", "amountMillimes": 1}))
	c("PUT", "/me/safer-gambling/reality-check", put(b, "reality-check", map[string]any{"minutes": 60}))
	c("PUT", "/me/safer-gambling/reality-check", put(b, "reality-check", map[string]any{"minutes": 5}))
	c("POST", "/me/safer-gambling/break", b.Do(http.MethodPost, "/api/me/safer-gambling/break", map[string]any{"length": "24h"}, ""))
	c("POST", "/me/safer-gambling/break", b.Do(http.MethodPost, "/api/me/safer-gambling/break", map[string]any{"length": "1h"}, ""))
	c("POST", "/me/safer-gambling/self-exclusion", b.Do(http.MethodPost, "/api/me/safer-gambling/self-exclusion", map[string]any{"months": 6}, ""))
	c("POST", "/me/safer-gambling/self-exclusion", b.Do(http.MethodPost, "/api/me/safer-gambling/self-exclusion", map[string]any{"months": 2}, ""))
	w.stake(20_000)
	c("GET", "/me/session-summary", b.Do(http.MethodGet, "/api/me/session-summary", nil, ""))
}
