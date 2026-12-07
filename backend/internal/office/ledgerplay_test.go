//go:build integration

package office_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
)

// TestLedgerKeepsToItsChips (M12 review): the ledger with no filter lists the design's chips (TX, TP, DP, WD, CC, CB,
// RQ, PW, SI) only, as the contract's type says: a player's bets (BT-), game rounds (GR-) and bonus money (BN-) in the
// actor's scope aren't the ledger's, and listing them broke the page (the frontend refuses a type it doesn't know).
func TestLedgerKeepsToItsChips(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 3_000_000)
	ctx := context.Background()
	if err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		pw, err := ledger.PlayerWalletsOf(ctx, tx, w.player.ID)
		if err != nil {
			return err
		}
		var house, promotions int64
		if err = tx.QueryRow(ctx, `SELECT (SELECT id FROM wallets WHERE kind = 'house'), (SELECT id FROM wallets WHERE kind = 'promotions')`).Scan(&house, &promotions); err != nil {
			return err
		}
		for _, p := range []struct {
			kind   ledger.Kind
			prefix string
			from   int64
		}{{ledger.KindBonusGrant, ledger.PrefixBN, promotions}, {ledger.KindWin, ledger.PrefixBT, house}, {ledger.KindWin, ledger.PrefixGR, house}} {
			if _, err = ledger.Post(ctx, tx, ledger.Posting{Kind: p.kind, Prefix: p.prefix, Meta: map[string]any{"product": "sports"},
				Legs: []ledger.Leg{{WalletID: p.from, Amount: -1_000}, {WalletID: pw.Bonus, Amount: 1_000}}}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	for _, who := range []string{"owner", "counter"} {
		b := w.as(w.owner)
		if who == "counter" {
			b = w.as(w.admin)
		}
		r := get(b, "/api/office/ledger")
		authtest.Check(t, doc, http.MethodGet, "/office/ledger", r)
		for _, ref := range refs(r) {
			if p := ref[:3]; p == "BT-" || p == "GR-" || p == "BN-" {
				t.Errorf("the %s's ledger lists %s", who, ref)
			}
		}
	}
}
