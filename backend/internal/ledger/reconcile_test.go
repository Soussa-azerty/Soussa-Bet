//go:build integration

package ledger_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/tunis"
)

// postings runs a day of ordinary business down the tree and returns the player's cash wallet.
func postings(t *testing.T, pool *pgxpool.Pool, n net) (cash int64) {
	t.Helper()
	mint, house := wallet(t, pool, 0, "mint"), wallet(t, pool, 0, "house")
	reserve, sa, float := wallet(t, pool, n.owner.ID, "reserve"), wallet(t, pool, n.sa1.ID, "balance"), wallet(t, pool, n.admin.ID, "balance")
	cash = wallet(t, pool, n.player.ID, "cash")
	for _, p := range []ledger.Posting{
		move(mint, reserve, 1_000_000), move(reserve, sa, 500_000), move(sa, float, 200_000),
		move(float, cash, 20_000), move(cash, house, 5_000),
	} {
		if _, err := post(pool, p); err != nil {
			t.Fatal(err)
		}
	}
	return cash
}

// backdate moves a transaction and its entries and scopes to at (as the superuser: the app can't).
func backdate(t *testing.T, super *pgxpool.Pool, txn int64, at time.Time) {
	t.Helper()
	for _, sql := range []string{
		`UPDATE ledger_txns SET created_at = $2 WHERE id = $1`,
		`UPDATE ledger_entries SET created_at = $2 WHERE txn_id = $1`,
		`UPDATE ledger_txn_scopes SET created_at = $2 WHERE txn_id = $1`,
	} {
		if _, err := super.Exec(context.Background(), sql, txn, at); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
}

func lastRun(t *testing.T, pool *pgxpool.Pool) (day string, clean bool) {
	t.Helper()
	err := pool.QueryRow(context.Background(), `SELECT business_date::text, clean FROM reconciliation_runs ORDER BY id DESC LIMIT 1`).Scan(&day, &clean)
	if err != nil {
		t.Fatalf("reconciliation run: %v", err)
	}
	return day, clean
}

func TestReconcileCleanAfterPostings(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	postings(t, pool, newNet(t, pool))
	today := tunis.DayOf(time.Now())
	rep, err := ledger.Reconcile(context.Background(), pool, today)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Clean || len(rep.WalletMismatches)+len(rep.TxnImbalances)+len(rep.DayBreaks) != 0 {
		t.Fatalf("report = %+v, want clean", rep)
	}
	if day, clean := lastRun(t, pool); day != today.String() || !clean {
		t.Fatalf("recorded run %s clean=%v, want %s clean", day, clean, today)
	}
}

func TestReconcileDetectsTamper(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	cash := postings(t, pool, newNet(t, pool))
	ctx := context.Background()
	if _, err := super.Exec(ctx, `UPDATE wallets SET balance = balance + 1 WHERE id = $1`, cash); err != nil {
		t.Fatal(err)
	}
	var txn int64
	if err := super.QueryRow(ctx, `UPDATE ledger_entries SET amount = amount + 7
		WHERE id = (SELECT max(id) FROM ledger_entries WHERE wallet_id = $1) RETURNING txn_id`,
		wallet(t, pool, 0, "house")).Scan(&txn); err != nil {
		t.Fatal(err)
	}

	rep, err := ledger.Reconcile(ctx, pool, tunis.DayOf(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	foundWallet := false
	for _, m := range rep.WalletMismatches {
		foundWallet = foundWallet || (m.WalletID == cash && m.Balance-m.Entries == 1)
	}
	if !foundWallet || rep.Clean {
		t.Fatalf("report = %+v, want cash wallet %d off by 1", rep, cash)
	}
	if len(rep.TxnImbalances) != 1 || rep.TxnImbalances[0].TxnID != txn || rep.TxnImbalances[0].Sum != 7 {
		t.Fatalf("txn imbalances = %+v, want txn %d off by 7", rep.TxnImbalances, txn)
	}
	if _, clean := lastRun(t, pool); clean {
		t.Fatal("recorded run is clean")
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatal(err)
	}
	var counted int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if sum, ok := m.Data.(metricdata.Sum[int64]); ok && m.Name == "ledger.reconcile.mismatches" {
				for _, dp := range sum.DataPoints {
					counted += dp.Value
				}
			}
		}
	}
	if want := int64(len(rep.WalletMismatches) + len(rep.TxnImbalances) + len(rep.DayBreaks)); counted != want || want < 3 {
		t.Fatalf("ledger.reconcile.mismatches = %d, want %d (≥ 3)", counted, want)
	}
}

// TestDailyOpeningPlusMovesEqualsClosing: per wallet and Tunis day, the balance before the day plus the day's moves
// is the day's last balance. 00:00 in Tunis is 23:00 UTC the day before; that entry belongs to the Tunis day.
func TestDailyOpeningPlusMovesEqualsClosing(t *testing.T) {
	super := dbtest.New(t)
	pool := dbtest.AsApp(t, super)
	n := newNet(t, pool)
	mint, house, cash := wallet(t, pool, 0, "mint"), wallet(t, pool, 0, "house"), wallet(t, pool, n.player.ID, "cash")
	today := tunis.DayOf(time.Now())
	start, _ := tunis.Bounds(today)

	a, err := post(pool, move(mint, cash, 10_000))
	if err != nil {
		t.Fatal(err)
	}
	backdate(t, super, a.ID, start.Add(-time.Hour)) // yesterday in Tunis
	b, err := post(pool, move(mint, cash, 5_000))
	if err != nil {
		t.Fatal(err)
	}
	backdate(t, super, b.ID, start) // the first instant of today in Tunis, still yesterday in UTC
	if _, err = post(pool, move(cash, house, 2_000)); err != nil {
		t.Fatal(err)
	}

	for _, d := range []tunis.Day{tunis.DayOf(start.Add(-time.Hour)), today} {
		if rep, rerr := ledger.Reconcile(context.Background(), pool, d); rerr != nil || !rep.Clean {
			t.Fatalf("day %s: %+v, %v; want clean", d, rep, rerr)
		}
	}

	// Break today's closing balance: the report shows the Tunis day's opening and moves (B counted today).
	if _, err = super.Exec(context.Background(), `UPDATE ledger_entries SET balance_after = balance_after + 1
		WHERE id = (SELECT max(id) FROM ledger_entries WHERE wallet_id = $1)`, cash); err != nil {
		t.Fatal(err)
	}
	rep, err := ledger.Reconcile(context.Background(), pool, today)
	if err != nil {
		t.Fatal(err)
	}
	want := ledger.DayBreak{WalletID: cash, Opening: 10_000, Moves: 3_000, Closing: 13_001}
	if len(rep.DayBreaks) != 1 || rep.DayBreaks[0] != want || rep.Clean {
		t.Fatalf("day breaks = %+v, want [%+v]", rep.DayBreaks, want)
	}
}
