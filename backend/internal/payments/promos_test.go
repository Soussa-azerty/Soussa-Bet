//go:build integration

package payments_test

import (
	"context"
	"net/http"
	"net/netip"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/payments"
	"soussabet/backend/internal/settings"
)

// bonusTerms switches the offers on (0021 turned them off) and sets the welcome and RELOAD50 terms: 100 % up to 50.000
// and 50 % up to 20.000, staked twice.
func (w *world) bonusTerms() {
	w.t.Helper()
	if _, err := w.super.Exec(context.Background(), `UPDATE promotions SET enabled = true`); err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.super.Exec(context.Background(), `INSERT INTO promotions (key, area, kind, code, rank) VALUES ('reload', 'casino', 'code', 'RELOAD50', 9)`); err != nil {
		w.t.Fatal(err)
	}
	w.tx(func(tx pgx.Tx) error {
		s, err := settings.Get(context.Background(), tx)
		if err != nil {
			return err
		}
		s.Promos.Terms = map[string]settings.BonusTerms{
			"welcome": {MatchBP: 10_000, MaxMillimes: 50_000, WageringX: 2},
			"reload":  {MatchBP: 5_000, MaxMillimes: 20_000, WageringX: 2},
		}
		_, err = settings.Update(context.Background(), tx, w.owner.ID, netip.MustParseAddr("196.203.1.14"), s)
		return err
	})
}

// credited opens a deposit for amount (with a bonus code, if any) and has the fake report it paid.
func (w *world) credited(amount money.Millimes, code string) string {
	w.t.Helper()
	body := map[string]any{"method": "card", "amountMillimes": amount}
	if code != "" {
		body["bonusCode"] = code
	}
	r := w.as(w.yassine).Do(http.MethodPost, "/api/deposits", body, key())
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated {
		w.t.Fatalf("deposit %d with %q: %d %s", amount, code, r.Status, r.Raw)
	}
	if h := w.hook(event("evt-"+ref, ref, payments.DepositSucceeded, amount)); h.Status != http.StatusOK {
		w.t.Fatalf("webhook for %s: %d %s", ref, h.Status, h.Raw)
	}
	return ref
}

// TestWelcomeOfferOnFirstOnlineDeposit (spec §5.11, the user's ruling): the welcome offer chosen at sign-up is
// granted with the player's first credited online deposit, once however often its webhook comes; a counter top-up
// before it doesn't count, and a later deposit grants nothing.
func TestWelcomeOfferOnFirstOnlineDeposit(t *testing.T) {
	w := newWorld(t)
	w.bonusTerms()
	if _, err := w.super.Exec(context.Background(), `UPDATE players SET welcome_offer = 'sports' WHERE account_id = $1`, w.yassine.ID); err != nil {
		t.Fatal(err)
	}
	w.topUp(w.yassine, 5_000)
	ref := w.credited(30_000, "")
	w.hook(event("evt-again", ref, payments.DepositSucceeded, 30_000))
	if c, b := w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "bonus"); c != 35_000 || b != 30_000 {
		t.Fatalf("after the first online deposit: cash %d, bonus %d; want 35 000 and 30 000", c, b)
	}
	if _, err := w.super.Exec(context.Background(), `UPDATE bonus_grants SET status = 'converted', closed_at = now()`); err != nil {
		t.Fatal(err)
	}
	w.credited(30_000, "")
	if n := w.count(`SELECT count(*) FROM bonus_grants`); n != 1 || w.balance(w.yassine.ID, "bonus") != 30_000 {
		t.Errorf("after a second deposit: %d grants, bonus %d; want the one welcome grant", n, w.balance(w.yassine.ID, "bonus"))
	}
}

// TestDepositBonusCode (spec §5.11): a bonus code is checked when the deposit starts (an unknown or used code is a
// field error, nothing is opened) and applied when the deposit is credited; a code already used by then credits the
// cash alone.
func TestDepositBonusCode(t *testing.T) {
	w := newWorld(t)
	w.bonusTerms()
	y := w.as(w.yassine)
	if r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 30_000, "bonusCode": "NOPE"}, key()); r.Status != http.StatusBadRequest || field(r, "bonusCode") == "" {
		t.Fatalf("an unknown code: %d %s, want 400 on bonusCode", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM payments`); n != 0 {
		t.Fatalf("payments after a refused code = %d, want 0", n)
	}
	// Two deposits start with the code; the first credited takes it, the second credits cash only.
	open := func() string {
		r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 30_000, "bonusCode": " reload50"}, key())
		if r.Status != http.StatusCreated {
			t.Fatalf("a deposit with the code: %d %s", r.Status, r.Raw)
		}
		return r.Body["ref"].(string)
	}
	first, second := open(), open()
	if n := w.count(`SELECT count(*) FROM payments p JOIN promotions o ON o.id = p.promotion_id WHERE o.key = 'reload'`); n != 2 {
		t.Fatalf("deposits carrying the code = %d, want 2", n)
	}
	for _, ref := range []string{first, second} {
		w.hook(event("evt-"+ref, ref, payments.DepositSucceeded, 30_000))
	}
	if c, b := w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "bonus"); c != 60_000 || b != 15_000 {
		t.Fatalf("both credited: cash %d, bonus %d; want 60 000 and 15 000 (the code once)", c, b)
	}
	if r := y.Do(http.MethodPost, "/api/deposits", map[string]any{"method": "card", "amountMillimes": 30_000, "bonusCode": "RELOAD50"}, key()); r.Status != http.StatusBadRequest || field(r, "bonusCode") == "" {
		t.Errorf("the used code again: %d %s, want 400 on bonusCode", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE kind = $1`, string(ledger.KindBonusGrant)); n != 1 {
		t.Errorf("grant movements = %d, want 1", n)
	}
}
