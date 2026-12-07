//go:build integration

package maxwin_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
)

// TestMaxwin (spec 2026-12-05 § C): a player's month counts up to Cap and no further, a take-back lowers it but never
// below 0, the next Tunis month starts again from 0, and at Cap real-money play is paused until the 1st.
func TestMaxwin(t *testing.T) {
	super := dbtest.New(t)
	app := dbtest.AsApp(t, super)
	ctx := context.Background()
	var player int64
	if err := super.QueryRow(ctx, `INSERT INTO accounts (public_id, role, display_name) VALUES ('OWNER', 'owner', 'Owner') RETURNING id`).Scan(&player); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	left := func(at time.Time) money.Millimes {
		t.Helper()
		l, err := maxwin.Left(ctx, app, player, at)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	pay := func(amount money.Millimes) money.Millimes {
		t.Helper()
		p, err := maxwin.Pay(ctx, app, player, amount, now)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	if got := maxwin.Month(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)); !got.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Month = %v, want 2027-01-01", got)
	}
	if got := left(now); got != maxwin.Cap || maxwin.Cap != 100_000_000 {
		t.Fatalf("Left = %d, Cap = %d, want 100000000 both", got, maxwin.Cap)
	}
	for i, want := range []money.Millimes{40_000_000, 40_000_000, 20_000_000} {
		if got := pay(40_000_000); got != want {
			t.Errorf("Pay #%d = %d, want %d", i+1, got, want)
		}
	}
	if got := left(now); got != 0 {
		t.Errorf("Left at the cap = %d, want 0", got)
	}
	if got := pay(1); got != 0 {
		t.Errorf("Pay at the cap = %d, want 0", got)
	}

	p, ok := errors.AsType[httpx.Problem](maxwin.Paused(ctx, app, player, now))
	details, _ := p.Details.(map[string]any)
	until, _ := details["until"].(time.Time)
	if !ok || p.Status != http.StatusConflict || p.Code != "MONTHLY_MAX_REACHED" || !until.Equal(time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)) {
		t.Errorf("Paused = %+v, want 409 MONTHLY_MAX_REACHED until 2026-12-31T23:00Z", p)
	}
	january := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	if got := left(january); got != maxwin.Cap {
		t.Errorf("Left in January = %d, want the cap", got)
	}
	if err := maxwin.Paused(ctx, app, player, january); err != nil {
		t.Errorf("Paused in January = %v, want nil", err)
	}

	if err := maxwin.Unpay(ctx, app, player, maxwin.Month(now), 50_000_000); err != nil {
		t.Fatal(err)
	}
	if got := left(now); got != 50_000_000 {
		t.Errorf("Left after a take-back = %d, want 50000000", got)
	}
	if err := maxwin.Unpay(ctx, app, player, maxwin.Month(now), 999_999_999); err != nil {
		t.Fatal(err)
	}
	if got := left(now); got != maxwin.Cap {
		t.Errorf("Left after taking back more than counted = %d, want the cap", got)
	}

	p, ok = errors.AsType[httpx.Problem](maxwin.Over(7))
	if !ok || p.Status != http.StatusConflict || p.Code != "MAX_WINNINGS" || p.Details.(map[string]any)["leftMillimes"] != money.Millimes(7) {
		t.Errorf("Over(7) = %+v, want 409 MAX_WINNINGS leftMillimes 7", p)
	}
}
