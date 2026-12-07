//go:build integration

package player_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// codes is the cash-out code service on the world's database (the counter's routes have their own tests).
func (w *world) codes() *cashout.Codes {
	return &cashout.Codes{Keys: w.keys, SMS: w.outbox, Now: time.Now}
}

// requestCode puts amount of Yassine's cash behind a waiting cash-out code and returns its reference.
func (w *world) requestCode(amount money.Millimes) string {
	w.t.Helper()
	var ref string
	w.tx(func(tx pgx.Tx) error {
		c, _, err := w.codes().Request(context.Background(), tx, w.yassine.ID, amount, "fr")
		ref = c.Ref
		return err
	})
	return ref
}

// topUp gives Yassine cash from the mint, as a top-up (TP-).
func (w *world) topUp(amount money.Millimes) string {
	return w.post(ledger.KindTopUp, ledger.PrefixTP, w.wallet(0, "mint"), w.wallet(w.yassine.ID, "cash"), amount, nil)
}

func movements(t *testing.T, b *authtest.Browser, query string) []map[string]any {
	t.Helper()
	r := b.Do(http.MethodGet, "/api/wallet/movements"+query, nil, "")
	if r.Status != http.StatusOK {
		t.Fatalf("movements%s: %d %s", query, r.Status, r.Raw)
	}
	var out []map[string]any
	for _, m := range r.Body["rows"].([]any) {
		out = append(out, m.(map[string]any))
	}
	return out
}

func refs(rows []map[string]any) string {
	var s []string
	for _, r := range rows {
		s = append(s, fmt.Sprint(r["ref"]))
	}
	return strings.Join(s, " ")
}

// TestWithdrawableExcludesHoldAndDebt (plan Task 7.6): cash on hold behind a code isn't withdrawable, and nothing
// is while money is owed.
func TestWithdrawableExcludesHoldAndDebt(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.80")
	w.topUp(100_000)
	ref := w.requestCode(30_000)
	r := y.Do(http.MethodGet, "/api/wallet", nil, "")
	code, _ := r.Body["code"].(map[string]any)
	if r.Status != http.StatusOK || r.Body["cashMillimes"] != 70_000.0 || r.Body["holdMillimes"] != 30_000.0 || r.Body["bonusMillimes"] != 0.0 ||
		r.Body["debtMillimes"] != 0.0 || r.Body["withdrawableMillimes"] != 70_000.0 || code == nil || code["ref"] != ref || code["amountMillimes"] != 30_000.0 {
		t.Fatalf("wallet: %d %s", r.Status, r.Raw)
	}
	if _, ok := code["code"]; ok {
		t.Errorf("the wallet shows the code's digits: %v", code)
	}
	// A result corrected after the fact: 20 TND owed.
	w.post(ledger.Kind("resettlement"), ledger.PrefixBT, w.wallet(w.yassine.ID, "debt"), w.wallet(0, "house"), 20_000, nil)
	if r := y.Do(http.MethodGet, "/api/wallet", nil, ""); r.Body["debtMillimes"] != 20_000.0 || r.Body["withdrawableMillimes"] != 0.0 || r.Body["cashMillimes"] != 70_000.0 {
		t.Errorf("with a debt: %s, want 20 TND owed and nothing withdrawable", r.Raw)
	}
	if r := w.as(w.ariana, "196.203.1.81").Do(http.MethodGet, "/api/wallet", nil, ""); r.Status != http.StatusForbidden {
		t.Errorf("staff: %d, want 403", r.Status)
	}
}

// TestMovementsTypes: the history shows top-ups (TP-), deposits (DP-), withdrawals (WD-, at the counter or online),
// cash-out codes (CC-, with where they stand) and cashback (CB-), newest first; never stakes, wins or a code's own
// payout and release.
func TestMovementsTypes(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.82")
	cash, float := w.wallet(w.yassine.ID, "cash"), w.wallet(w.ariana.ID, "balance")
	w.post(ledger.KindTransfer, ledger.PrefixTX, w.wallet(0, "mint"), float, 1_000_000, nil)
	tp := w.topUp(500_000)
	dp := w.post(ledger.Kind("deposit"), ledger.PrefixDP, w.wallet(0, "gateway"), cash, 50_000, nil)
	wdCounter := w.post(ledger.KindWithdrawal, ledger.PrefixWD, cash, float, 40_000, map[string]any{"channel": "counter"})
	wdOnline := w.post(ledger.KindWithdrawal, ledger.PrefixWD, cash, w.wallet(0, "gateway"), 30_000, map[string]any{"channel": "online"})
	cancelled := w.requestCode(20_000)
	w.tx(func(tx pgx.Tx) error {
		_, _, err := w.codes().Cancel(context.Background(), tx, w.yassine.ID, cancelled)
		return err
	})
	waiting := w.requestCode(10_000)
	cb := w.post(ledger.Kind("cashback"), ledger.PrefixCB, w.wallet(0, "promotions"), cash, 1_234, nil)
	w.post(ledger.KindStake, ledger.PrefixBT, cash, w.wallet(0, "house"), 5_000, nil)
	w.post(ledger.KindWin, ledger.PrefixBT, w.wallet(0, "house"), cash, 7_000, nil)

	all := movements(t, y, "")
	want := map[string]struct {
		kind, status string
		amount       float64
	}{
		tp: {"cashTopUp", "completed", 500_000}, dp: {"deposit", "completed", 50_000}, wdCounter: {"cashOut", "completed", -40_000},
		wdOnline: {"withdrawal", "completed", -30_000}, cancelled: {"cashOut", "cancelled", 0}, waiting: {"cashOut", "waiting", -10_000},
		cb: {"cashback", "paid", 1_234},
	}
	if len(all) != len(want) || all[0]["ref"] != cb || all[len(all)-1]["ref"] != tp {
		t.Fatalf("all = %s, want the 7 money movements, newest first", refs(all))
	}
	for _, m := range all {
		x, ok := want[fmt.Sprint(m["ref"])]
		if !ok || m["kind"] != x.kind || m["status"] != x.status || m["amountMillimes"] != x.amount || m["at"] == nil {
			t.Errorf("row %v, want %+v", m, x)
		}
	}
	for query, refsWanted := range map[string]string{
		"?type=cash": tp, "?type=deposits": dp, "?type=cashback": cb, "?type=withdrawals": strings.Join([]string{waiting, cancelled, wdOnline, wdCounter}, " "),
	} {
		if got := refs(movements(t, y, query)); got != refsWanted {
			t.Errorf("%s = %s, want %s", query, got, refsWanted)
		}
	}
	if r := y.Do(http.MethodGet, "/api/wallet/movements?type=bets", nil, ""); r.Status != http.StatusBadRequest || fields(r)["type"] == nil {
		t.Errorf("an unknown type: %d %s, want 400 on type", r.Status, r.Raw)
	}
	// Someone else's history is out of reach: Amira sees only her own.
	amira := w.signedUp()
	if rows := movements(t, amira, ""); len(rows) != 0 {
		t.Errorf("Amira sees %s", refs(rows))
	}
}

// TestMovementsShowMoneyReceived (2026-11-28 §1b): money the owner or a super admin sends the player (a transfer, TX-,
// into their cash) shows in their history as received, under "all" only.
func TestMovementsShowMoneyReceived(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.83")
	tx := w.post(ledger.KindTransfer, ledger.PrefixTX, w.wallet(0, "mint"), w.wallet(w.yassine.ID, "cash"), 25_000, nil)
	all := movements(t, y, "")
	if len(all) != 1 || all[0]["ref"] != tx || all[0]["kind"] != "received" || all[0]["status"] != "completed" || all[0]["amountMillimes"] != float64(25_000) {
		t.Fatalf("all = %v, want the transfer as received, +25000", all)
	}
	if got := refs(movements(t, y, "?type=cash")); got != "" {
		t.Errorf("?type=cash = %s, want only counter top-ups", got)
	}
}

// TestMovementsShowOnlineWithdrawals (Task 9.4): an online withdrawal shows once, as its request, with its payment's
// status: pending while the provider has it, completed once paid out, failed (0.000, the hold came back) when it
// failed; its payout and release movements don't show.
func TestMovementsShowOnlineWithdrawals(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.82")
	cash, hold, gateway := w.wallet(w.yassine.ID, "cash"), w.wallet(w.yassine.ID, "hold"), w.wallet(0, "gateway")
	w.topUp(500_000)
	online := func(amount money.Millimes, status string, settle func() string) string {
		ref := w.post(ledger.KindWithdrawal, ledger.PrefixWD, cash, hold, amount, map[string]any{"channel": "online"})
		var closedBy string
		if settle != nil {
			closedBy = settle()
		}
		w.tx(func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `INSERT INTO payments (ref, player_id, direction, method, provider, amount, status, hold_txn_id, settle_txn_id)
				VALUES ($1, $2, 'withdrawal', 'bank', 'fake', $3, $4, (SELECT id FROM ledger_txns WHERE ref = $1), (SELECT id FROM ledger_txns WHERE ref = $5))`,
				ref, w.yassine.ID, amount, status, closedBy)
			return err
		})
		return ref
	}
	pending := online(10_000, "pending", nil)
	paid := online(20_000, "succeeded", func() string { return w.post(ledger.KindWithdrawalPaid, ledger.PrefixWD, hold, gateway, 20_000, nil) })
	failed := online(30_000, "failed", func() string { return w.post(ledger.KindWithdrawalRelease, ledger.PrefixWD, hold, cash, 30_000, nil) })

	rows := movements(t, y, "?type=withdrawals")
	if got, want := refs(rows), strings.Join([]string{failed, paid, pending}, " "); got != want {
		t.Fatalf("withdrawals = %s, want %s (no payout or release rows)", got, want)
	}
	want := map[string]struct {
		status string
		amount float64
	}{pending: {"pending", -10_000}, paid: {"completed", -20_000}, failed: {"failed", 0}}
	for _, m := range rows {
		x := want[fmt.Sprint(m["ref"])]
		if m["kind"] != "withdrawal" || m["status"] != x.status || m["amountMillimes"] != x.amount {
			t.Errorf("row %v, want withdrawal %+v", m, x)
		}
	}
}

// notPaid writes a skipped cashback day for the player, as the daily job does (plan Task 8.3), and returns its ref.
func (w *world) notPaid(playerID int64, day string) string {
	w.t.Helper()
	var ref string
	if err := w.pool.QueryRow(context.Background(), `INSERT INTO cashback_results (player_id, business_date, net_loss, amount, status, ref)
		VALUES ($1, $2, 12345, 0, 'skipped_withdrawal', 'CB-' || nextval('ref_cb')) RETURNING ref`, playerID, day).Scan(&ref); err != nil {
		w.t.Fatal(err)
	}
	return ref
}

// TestMovementsShowNotPaidCashback (plan Task 8.3, spec §5.9): a day skipped for a withdrawal within 24 hours is
// in the history as cashback "Not paid", 0.000 TND, with its own CB- reference, among the other rows by time; it
// counts as cashback (not a withdrawal) and nobody else sees it.
func TestMovementsShowNotPaidCashback(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.83")
	tp := w.topUp(100_000)
	skipped := w.notPaid(w.yassine.ID, "2026-10-17")
	cb := w.post(ledger.KindCashback, ledger.PrefixCB, w.wallet(0, "promotions"), w.wallet(w.yassine.ID, "cash"), 1_234, nil)

	all := movements(t, y, "")
	if refs(all) != strings.Join([]string{cb, skipped, tp}, " ") {
		t.Fatalf("all = %s, want %s %s %s (newest first)", refs(all), cb, skipped, tp)
	}
	if m := all[1]; m["kind"] != "cashback" || m["status"] != "notPaid" || m["amountMillimes"] != 0.0 || m["at"] == nil {
		t.Errorf("the skipped day: %v, want cashback, notPaid, 0", m)
	}
	if got := refs(movements(t, y, "?type=cashback")); got != cb+" "+skipped {
		t.Errorf("?type=cashback = %s, want %s %s", got, cb, skipped)
	}
	if got := refs(movements(t, y, "?type=withdrawals")); got != "" {
		t.Errorf("?type=withdrawals = %s, want none", got)
	}
	page := movements(t, y, "?limit=2")
	if refs(page) != cb+" "+skipped {
		t.Fatalf("first page = %s", refs(page))
	}
	r := y.Do(http.MethodGet, "/api/wallet/movements?limit=2", nil, "")
	cursor, _ := r.Body["nextCursor"].(string)
	if got := refs(movements(t, y, "?limit=2&cursor="+cursor)); got != tp {
		t.Errorf("after the cursor: %s, want %s", got, tp)
	}
	csv := y.Do(http.MethodGet, "/api/wallet/statement.csv", nil, "")
	if !strings.Contains(csv.Raw, `"cashback","`+skipped+`","notPaid","0.000"`) {
		t.Errorf("statement has no Not paid line for %s: %s", skipped, csv.Raw)
	}
	if rows := movements(t, w.signedUp(), ""); len(rows) != 0 {
		t.Errorf("Amira sees %s", refs(rows))
	}
}

// TestMovementsTunisPeriods: from and to are Tunis days, both included; pages go on with the cursor.
func TestMovementsTunisPeriods(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.83")
	today := tunis.DayOf(time.Now())
	start, _ := tunis.Bounds(today)
	late := w.topUp(10_000)
	w.moveTo(late, start.Add(30*time.Minute)) // 00:30 in Tunis today, still yesterday in UTC
	early := w.topUp(20_000)
	w.moveTo(early, start.Add(-30*time.Minute)) // 23:30 yesterday in Tunis
	yesterday := tunis.DayOf(start.Add(-time.Hour))
	if got := refs(movements(t, y, "?from="+today.String()+"&to="+today.String())); got != late {
		t.Errorf("today = %s, want %s", got, late)
	}
	if got := refs(movements(t, y, "?from="+yesterday.String()+"&to="+yesterday.String())); got != early {
		t.Errorf("yesterday = %s, want %s", got, early)
	}
	for _, bad := range []string{"?from=2026-13-01", "?from=" + today.String() + "&to=" + yesterday.String(), "?cursor=nope", "?limit=500"} {
		if r := y.Do(http.MethodGet, "/api/wallet/movements"+bad, nil, ""); r.Status != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, r.Status)
		}
	}
	r := y.Do(http.MethodGet, "/api/wallet/movements?limit=1", nil, "")
	next, _ := r.Body["nextCursor"].(string)
	if rows, _ := r.Body["rows"].([]any); len(rows) != 1 || rows[0].(map[string]any)["ref"] != late || next == "" {
		t.Fatalf("page 1: %s", r.Raw)
	}
	if got := refs(movements(t, y, "?limit=1&cursor="+next)); got != early {
		t.Errorf("page 2 = %s, want %s", got, early)
	}
}

// TestStatementCSV: the same rows as a download, with the ledger export's rules (UTF-8 BOM, CRLF, every cell quoted);
// amounts stay numbers, minus sign included.
func TestStatementCSV(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.84")
	tp := w.topUp(1_250_500)
	wd := w.post(ledger.KindWithdrawal, ledger.PrefixWD, w.wallet(w.yassine.ID, "cash"), w.wallet(0, "gateway"), 200_000, map[string]any{"channel": "online"})
	r := y.Do(http.MethodGet, "/api/wallet/statement.csv", nil, "")
	lines := strings.Split(r.Raw, "\r\n") // CRLF between lines, none after the last
	if r.Status != http.StatusOK || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/csv") || len(lines) != 3 {
		t.Fatalf("statement: %d %s, %d lines %q", r.Status, r.Header.Get("Content-Type"), len(lines), lines)
	}
	if lines[0] != string(rune(0xFEFF))+`"When (Tunis)","Type","Ref","Status","Amount (TND)"` {
		t.Errorf("header = %q", lines[0])
	}
	if !strings.HasSuffix(lines[1], `"withdrawal","`+wd+`","completed","-200.000"`) || !strings.HasSuffix(lines[2], `"cashTopUp","`+tp+`","completed","1250.500"`) {
		t.Errorf("rows = %q", lines[1:])
	}
}

// TestWalletShowsMonthlyPayouts (spec 2026-12-05 § C): the wallet says what the player has won this Tunis month, of
// the monthly maximum, and when the count starts again.
func TestWalletShowsMonthlyPayouts(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.80")
	now := time.Now()
	if _, err := w.super.Exec(context.Background(), `INSERT INTO monthly_payouts (player_id, month, paid) VALUES ($1, $2, 62500000)`,
		w.yassine.ID, maxwin.Month(now)); err != nil {
		t.Fatal(err)
	}
	r := y.Do(http.MethodGet, "/api/wallet", nil, "")
	m, _ := r.Body["monthly"].(map[string]any)
	_, next := tunis.MonthOf(now)
	if r.Status != http.StatusOK || m == nil || m["paidMillimes"] != 62_500_000.0 || m["capMillimes"] != 100_000_000.0 || m["resetsAt"] != next.Format(time.RFC3339) {
		t.Errorf("wallet: %d %s, want monthly 62500000 of 100000000, resetting at %s", r.Status, r.Raw, next.Format(time.RFC3339))
	}
}
