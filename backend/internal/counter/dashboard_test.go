//go:build integration

package counter_test

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/settings"
)

// TestDashboardOwnCounterOnly (plan Task 6.2): a counter sees its own float, desk moves and waiting codes, never
// another counter's; other roles can't open it.
func TestDashboardOwnCounterOnly(t *testing.T) {
	w := newWorld(t)
	w.fund(w.admin, 500_000)
	w.fund(w.admin2, 300_000)
	mine := w.topUp(w.admin, w.yassine, 160_000)
	w.topUp(w.admin, w.nour, 100_000)
	theirs := w.topUp(w.admin2, w.ines, 80_000)
	code := w.waitingCode(w.nour, w.admin, 50_000, "h1")
	other := w.waitingCode(w.ines, w.admin2, 30_000, "h2")

	r := w.as(w.admin).Do(http.MethodGet, "/api/office/counter", nil, "")
	if r.Status != http.StatusOK {
		t.Fatalf("dashboard: %d %s", r.Status, r.Raw)
	}
	if got := num(r.Body["floatMillimes"]); got != 240_000 {
		t.Fatalf("float = %d, want 240000", got)
	}
	latest := list(r, "latest")
	if len(latest) != 2 || latest[1]["ref"] != mine.Ref || latest[1]["kind"] != "topUp" || num(latest[1]["amountMillimes"]) != 160_000 ||
		latest[1]["playerId"] != w.yassine.PublicID || latest[1]["playerName"] != "Yassine Mansouri" {
		t.Fatalf("latest = %v, want this counter's two top-ups, newest first", latest)
	}
	for _, row := range latest {
		if row["ref"] == theirs.Ref {
			t.Fatalf("latest shows 0143's top-up: %v", latest)
		}
	}
	waiting := list(r, "waitingCodes")
	if len(waiting) != 1 || waiting[0]["ref"] != code || num(waiting[0]["amountMillimes"]) != 50_000 || waiting[0]["playerId"] != w.nour.PublicID {
		t.Fatalf("waitingCodes = %v, want only Nour's %s (not %s)", waiting, code, other)
	}
	if _, has := waiting[0]["code"]; has {
		t.Fatalf("a waiting code shows its digits: %v", waiting[0])
	}
	if r := w.as(w.sa).Do(http.MethodGet, "/api/office/counter", nil, ""); r.Status != http.StatusForbidden {
		t.Fatalf("super admin on the counter: %d, want 403", r.Status)
	}
}

// TestPlayerSearchOwnPlayersOnly (plan Task 6.2): the search finds the counter's own players by name, ID or mobile,
// shows the mobile masked, and another counter's player is neither listed nor opened by ID (404).
func TestPlayerSearchOwnPlayersOnly(t *testing.T) {
	w := newWorld(t)
	w.setMobile(w.yassine, "+216 20 123 456")
	w.setMobile(w.ines, "+216 22 456 781")
	w.fund(w.admin, 500_000)
	w.topUp(w.admin, w.yassine, 125_000)
	b := w.as(w.admin)

	ids := func(path string) []string {
		t.Helper()
		r := b.Do(http.MethodGet, path, nil, "")
		if r.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", path, r.Status, r.Raw)
		}
		var out []string
		for _, p := range list(r, "players") {
			out = append(out, p["id"].(string))
		}
		return out
	}
	if got := ids("/api/office/counter/players"); len(got) != 2 {
		t.Fatalf("all players = %v, want Yassine and Nour only", got)
	}
	for q, want := range map[string]int{"Ines": 0, "yass": 1, "20123456": 1, "22456781": 0, w.ines.PublicID: 0, w.yassine.PublicID: 1} {
		if got := ids("/api/office/counter/players?q=" + q); len(got) != want {
			t.Fatalf("q=%s → %v, want %d players", q, got, want)
		}
	}
	r := b.Do(http.MethodGet, "/api/office/counter/players?q=yass", nil, "")
	p := list(r, "players")[0]
	if p["maskedMobile"] != "+216 •• ••• 456" || num(p["cashMillimes"]) != 125_000 || p["name"] != "Yassine Mansouri" {
		t.Fatalf("player = %v, want the masked mobile and 125000 cash", p)
	}
	if r := b.Do(http.MethodGet, "/api/office/counter/players/"+w.ines.PublicID, nil, ""); r.Status != http.StatusNotFound || r.Code() != "NOT_FOUND" {
		t.Fatalf("another counter's player by ID: %d %s, want 404", r.Status, r.Raw)
	}
	if r := b.Do(http.MethodGet, "/api/office/counter/players/"+w.yassine.PublicID, nil, ""); r.Status != http.StatusOK || num(r.Body["cashMillimes"]) != 125_000 {
		t.Fatalf("own player by ID: %d %s", r.Status, r.Raw)
	}
}

// TestInDrawerEqualsTakenMinusPaid (plan Task 6.2): the drawer shows today's cash taken and paid, in drawer is the
// difference, and a payout beyond it is refused.
func TestInDrawerEqualsTakenMinusPaid(t *testing.T) {
	w := newWorld(t)
	w.fund(w.admin, 500_000)
	w.topUp(w.admin, w.yassine, 160_000)
	w.topUp(w.admin, w.nour, 80_000)
	ctx := context.Background()
	w.tx(func(tx pgx.Tx) error { return cashout.AddPaid(ctx, tx, w.admin.ID, time.Now(), 96_000) })
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error { return cashout.AddPaid(ctx, tx, w.admin.ID, time.Now(), 200_000) })
	if !errors.Is(err, cashout.ErrDrawerShort) {
		t.Fatalf("paying 200000 from 144000 in drawer: err = %v, want ErrDrawerShort", err)
	}
	r := w.as(w.admin).Do(http.MethodGet, "/api/office/counter", nil, "")
	d, _ := r.Body["drawer"].(map[string]any)
	if num(d["takenMillimes"]) != 240_000 || num(d["paidMillimes"]) != 96_000 || num(d["inDrawerMillimes"]) != 144_000 {
		t.Fatalf("drawer = %v (%d %s), want taken 240000, paid 96000, in drawer 144000", d, r.Status, r.Raw)
	}
}

// TestCounterPlayerShowsCashback (plan Task 8.4): one player's page carries what a cash-out now would cost them in
// cashback, so staff can tell them before paying out (the counter's cash-out warning).
func TestCounterPlayerShowsCashback(t *testing.T) {
	w := newWorld(t)
	rate, at := 1000, "00:00" // paid at midnight: whatever the hour, the estimate is today's losses
	w.tx(func(tx pgx.Tx) error {
		s, err := settings.Get(context.Background(), tx)
		if err != nil {
			return err
		}
		s.Cashback = settings.Cashback{RateBP: &rate, PayoutAt: &at, Products: []string{"sports"}}
		_, err = settings.Update(context.Background(), tx, w.owner.ID, netip.MustParseAddr("196.203.1.14"), s)
		return err
	})
	w.fund(w.admin, 100_000)
	w.topUp(w.admin, w.yassine, 50_000)
	var house int64
	if err := w.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = 'house'`).Scan(&house); err != nil {
		t.Fatal(err)
	}
	w.tx(func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindStake, Prefix: ledger.PrefixBT, Meta: map[string]any{"product": "sports"},
			Legs: []ledger.Leg{{WalletID: w.wallet(w.yassine.ID, "cash"), Amount: -12_345}, {WalletID: house, Amount: 12_345}}})
		return err
	})
	r := w.as(w.admin).Do(http.MethodGet, "/api/office/counter/players/"+w.yassine.PublicID, nil, "")
	cb, _ := r.Body["cashback"].(map[string]any)
	if r.Status != http.StatusOK || cb == nil || num(cb["pendingEstimateMillimes"]) != 1_234 || cb["withdrawalCancels"] != true || cb["payoutAt"] == nil {
		t.Fatalf("player: %d %s, want cashback 1.234 pending that a cash-out cancels", r.Status, r.Raw)
	}
}
