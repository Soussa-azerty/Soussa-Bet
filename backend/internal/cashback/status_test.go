//go:build integration

package cashback_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/cashback"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/tunis"
)

func (w *world) estimate(playerID int64, now time.Time) cashback.Status {
	w.t.Helper()
	s, err := cashback.Estimate(context.Background(), w.pool, playerID, now)
	if err != nil {
		w.t.Fatal(err)
	}
	return s
}

// TestStatusEstimate (plan Task 8.4): what a withdrawal made now would cost. After today's payout time it's today's
// net loss × rate, paid tomorrow at the payout time; before it, yesterday's, paid today. A withdrawal already in the
// window has cancelled it (nothing left to lose); with no rate or time set there is no cashback at all.
func TestStatusEstimate(t *testing.T) {
	w := newWorld(t)
	d := pastDay()
	start, _ := tunis.Bounds(d)
	p, pw := w.player("Yassine")
	w.stake(pw, "sports", 12_345, start.Add(10*time.Hour))  // d at 10:00
	w.stake(pw, "sports", 50_000, start.Add(-14*time.Hour)) // the day before, 10:00

	if s := w.estimate(p.ID, start.Add(15*time.Hour)); s.PendingEstimate != 0 || s.PayoutAt != nil || s.WithdrawalCancels {
		t.Fatalf("settings unset: %+v; want nothing", s)
	}
	w.setCashback(1000, "09:00", allProducts...)
	afternoon := start.Add(15 * time.Hour)
	if s := w.estimate(p.ID, afternoon); s.PendingEstimate != 1_234 || s.PayoutAt == nil || !s.PayoutAt.Equal(payoutOf(t, d)) || !s.WithdrawalCancels {
		t.Errorf("d at 15:00: %+v; want 1.234 (today's 12.345 at 10 %%) paid %v, and a withdrawal cancels it", s, payoutOf(t, d))
	}
	morning := start.Add(8 * time.Hour)
	if s := w.estimate(p.ID, morning); s.PendingEstimate != 5_000 || s.PayoutAt == nil || !s.PayoutAt.Equal(payoutOf(t, dayBefore(d))) || !s.WithdrawalCancels {
		t.Errorf("d at 08:00: %+v; want 5.000 (yesterday's 50 TND) paid today at 09:00, and a withdrawal cancels it", s)
	}
	q, _ := w.player("Ines") // no loss yet: nothing pending, but a withdrawal now still cancels whatever she loses later
	if s := w.estimate(q.ID, afternoon); s.PendingEstimate != 0 || !s.WithdrawalCancels || s.PayoutAt == nil {
		t.Errorf("no loss yet: %+v; want 0 pending and a withdrawal still cancels", s)
	}

	w.moveTo(w.withdraw("cash-out code request", pw), start.Add(12*time.Hour)) // d at 12:00
	if s := w.estimate(p.ID, afternoon); s.PendingEstimate != 0 || s.WithdrawalCancels || s.PayoutAt == nil {
		t.Errorf("after a code request at 12:00: %+v; want 0 and nothing more to cancel", s)
	}
}

// TestStatusRoute: GET /api/cashback/status is the signed-in player's own status, as openapi.yaml says (payoutAt
// null while the settings are unset); staff get 403.
func TestStatusRoute(t *testing.T) {
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	w := newWorld(t)
	p, pw := w.player("Yassine")
	now := time.Now()
	w.stake(pw, "sports", 12_345, now)
	mux := http.NewServeMux()
	(&cashback.Service{Pool: w.pool, Now: func() time.Time { return now }}).Routes(mux)
	api := (&auth.Service{Pool: w.pool, Keys: crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1}), PlayerHost: "localhost"}).Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	srv := httptest.NewServer(httpx.NewServer(cfg, api, api, http.NotFoundHandler()).Handler)
	t.Cleanup(srv.Close)

	b := authtest.SignIn(t, w.pool, srv.URL, "localhost", p.ID, "196.203.1.90")
	unset := b.Do(http.MethodGet, "/api/cashback/status", nil, "")
	authtest.Check(t, doc, "GET", "/cashback/status", unset)
	if unset.Body["payoutAt"] != nil || unset.Body["pendingEstimateMillimes"] != 0.0 || unset.Body["withdrawalCancels"] != false {
		t.Errorf("settings unset: %s; want payoutAt null, 0, false", unset.Raw)
	}
	w.setCashback(1000, "00:00", allProducts...) // paid at midnight: whatever the hour, the estimate is today's
	want := w.estimate(p.ID, now)
	r := b.Do(http.MethodGet, "/api/cashback/status", nil, "")
	authtest.Check(t, doc, "GET", "/cashback/status", r)
	at, _ := r.Body["payoutAt"].(string)
	if r.Status != http.StatusOK || fmt.Sprint(r.Body["pendingEstimateMillimes"]) != fmt.Sprint(int64(want.PendingEstimate)) || want.PendingEstimate == 0 ||
		r.Body["withdrawalCancels"] != true || want.PayoutAt == nil || at != want.PayoutAt.UTC().Format(time.RFC3339) {
		t.Fatalf("status: %d %s; want %+v", r.Status, r.Raw, want)
	}
	staff := authtest.SignIn(t, w.pool, srv.URL, "office.localhost", w.counter.ID, "196.203.1.91").Do(http.MethodGet, "/api/cashback/status", nil, "")
	authtest.Check(t, doc, "GET", "/cashback/status", staff)
	if r := staff; r.Status != http.StatusForbidden {
		t.Errorf("staff: %d, want 403", r.Status)
	}
}

// TestStatusWhenCashbackOff (M8 review): with the rate at 0 or no product enabled the owner has switched cashback
// off; a withdrawal cancels nothing, so the pages warn about nothing.
func TestStatusWhenCashbackOff(t *testing.T) {
	w := newWorld(t)
	p, pw := w.player("Yassine")
	now := time.Now()
	w.stake(pw, "sports", 12_345, now)
	for name, set := range map[string]func(){
		"rate 0":      func() { w.setCashback(0, "00:00", allProducts...) },
		"no products": func() { w.setCashback(1000, "00:00") },
	} {
		set()
		if s := w.estimate(p.ID, now); s.PendingEstimate != 0 || s.WithdrawalCancels || s.PayoutAt != nil {
			t.Errorf("%s: %+v; want nothing pending, nothing to cancel, no payout", name, s)
		}
	}
}
