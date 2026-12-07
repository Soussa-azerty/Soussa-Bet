//go:build integration

package reports_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/reports"
	"soussabet/backend/internal/tunis"
)

// world: owner → SA-01 → counter 1 → players p1, p2; owner → SA-02 → counter 2 → player p3.
type world struct {
	t               *testing.T
	pool, super     *pgxpool.Pool
	srv             *httptest.Server
	owner, sa1, sa2 accounts.Account
	admin1, admin2  accounts.Account
	p1, p2, p3      accounts.Account
}

func newWorld(t *testing.T) *world {
	t.Helper()
	super := dbtest.New(t)
	w := &world{t: t, super: super, pool: dbtest.AsApp(t, super)}
	ctx := context.Background()
	err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		mk := func(parent accounts.Account, role accounts.Role, name string) accounts.Account {
			a, err := accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
		w.owner = mk(accounts.Account{}, accounts.Owner, "Owner")
		w.sa1, w.sa2 = mk(w.owner, accounts.SuperAdmin, "Tunis North"), mk(w.owner, accounts.SuperAdmin, "Sahel")
		w.admin1, w.admin2 = mk(w.sa1, accounts.Admin, "Ariana Soghra"), mk(w.sa2, accounts.Admin, "Sousse Centre")
		w.p1, w.p2, w.p3 = mk(w.admin1, accounts.Player, "Yassine"), mk(w.admin1, accounts.Player, "Ines"), mk(w.admin2, accounts.Player, "Mehdi")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&reports.Service{Pool: w.pool}).Routes(mux)
	api := (&auth.Service{Pool: w.pool, Keys: crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1}), PlayerHost: "localhost"}).Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	w.srv = httptest.NewServer(httpx.NewServer(cfg, api, api, http.NotFoundHandler()).Handler)
	t.Cleanup(w.srv.Close)
	return w
}

func (w *world) wallet(account int64, kind string) int64 {
	w.t.Helper()
	var id int64
	if err := w.super.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = $2 AND account_id IS NOT DISTINCT FROM nullif($1, 0)`, account, kind).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// post writes one two-leg transaction as the app and returns its reference.
func (w *world) post(kind ledger.Kind, prefix string, from, to int64, amount int64) string {
	w.t.Helper()
	var ref string
	err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		txn, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: prefix,
			Legs: []ledger.Leg{{WalletID: from, Amount: money.Millimes(-amount)}, {WalletID: to, Amount: money.Millimes(amount)}}})
		ref = txn.Ref
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return ref
}

// topUp credits a player's cash from the mint (the report reads only the player's side).
func (w *world) topUp(p accounts.Account, amount int64) string {
	return w.post(ledger.KindTopUp, ledger.PrefixTP, w.wallet(0, "mint"), w.wallet(p.ID, "cash"), amount)
}

// moveTo puts a transaction at another instant (as the superuser: the ledger is append-only for the app).
func (w *world) moveTo(ref string, at time.Time) {
	w.t.Helper()
	ctx := context.Background()
	for _, sql := range []string{
		`UPDATE ledger_entries SET created_at = $2 WHERE txn_id = (SELECT id FROM ledger_txns WHERE ref = $1)`,
		`UPDATE ledger_txn_scopes SET created_at = $2 WHERE txn_id = (SELECT id FROM ledger_txns WHERE ref = $1)`,
		`UPDATE ledger_txns SET created_at = $2 WHERE ref = $1`,
	} {
		if _, err := w.super.Exec(ctx, sql, ref, at); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *world) aggregate() {
	w.t.Helper()
	if err := reports.AggregateHour(context.Background(), w.pool, time.Now()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) as(a accounts.Account) *authtest.Browser {
	return authtest.SignIn(w.t, w.pool, w.srv.URL, "office.localhost", a.ID, "196.203.1.14")
}

// day is the Tunis day delta days from d.
func day(d tunis.Day, delta int) tunis.Day {
	start, _ := tunis.Bounds(d)
	return tunis.DayOf(start.Add(time.Duration(delta)*24*time.Hour + 12*time.Hour))
}

// rowsByID is a report's rows keyed by account ID.
func rowsByID(r authtest.Reply) map[string]map[string]any {
	out := map[string]map[string]any{}
	list, _ := r.Body["rows"].([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		id, _ := m["id"].(string)
		out[id] = m
	}
	return out
}

func totals(r authtest.Reply) map[string]any { m, _ := r.Body["totals"].(map[string]any); return m }

func TestAggregatesEqualRawSums(t *testing.T) {
	w := newWorld(t)
	noonYesterday, _ := tunis.At(day(tunis.DayOf(time.Now()), -1), "12:00")
	rng := rand.New(rand.NewPCG(7, 11)) //nolint:gosec // a seeded, repeatable test mix, not a secret
	for i := range 40 {
		p := []accounts.Account{w.p1, w.p2, w.p3}[rng.IntN(3)]
		ref := w.topUp(p, int64(1+rng.IntN(500_000)))
		if i%2 == 0 {
			w.moveTo(ref, noonYesterday.Add(time.Duration(rng.IntN(3600))*time.Second))
		}
	}
	w.aggregate()
	// The raw side groups by the database's own Africa/Tunis calendar, independent of the Go code.
	var mismatches, rows int
	err := w.super.QueryRow(context.Background(), `
		WITH raw AS (
			SELECT wl.account_id, (e.created_at AT TIME ZONE 'Africa/Tunis')::date AS d, sum(e.amount) AS top_ups
			FROM ledger_entries e JOIN ledger_txns t ON t.id = e.txn_id JOIN wallets wl ON wl.id = e.wallet_id
			JOIN accounts a ON a.id = wl.account_id AND a.role = 'player'
			WHERE t.kind = 'top_up' GROUP BY 1, 2)
		SELECT count(*) FILTER (WHERE raw.top_ups IS DISTINCT FROM r.top_ups OR r.players_active <> 1 OR r.stakes <> 0 OR r.ggr <> 0),
		       count(*)
		FROM raw FULL JOIN report_daily r ON r.account_id = raw.account_id AND r.business_date = raw.d`).Scan(&mismatches, &rows)
	if err != nil || mismatches != 0 || rows < 4 {
		t.Fatalf("%d of %d report_daily rows differ from the ledger (%v)", mismatches, rows, err)
	}
}

// TestCashbackInReports (plan Task 8.3): the daily cashback counts on the day it's paid, the whole credit, including
// what repaid a debt first.
func TestCashbackInReports(t *testing.T) {
	w := newWorld(t)
	debt, cash, promos := w.wallet(w.p1.ID, "debt"), w.wallet(w.p1.ID, "cash"), w.wallet(0, "promotions")
	w.post(ledger.KindTopUp, ledger.PrefixTP, debt, w.wallet(0, "mint"), 300) // p1 owes 0.300
	err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindCashback, Prefix: ledger.PrefixCB,
			Legs: []ledger.Leg{{WalletID: promos, Amount: -1_234}, {WalletID: debt, Amount: 300}, {WalletID: cash, Amount: 934}}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.post(ledger.KindCashback, ledger.PrefixCB, promos, w.wallet(w.p3.ID, "cash"), 500)
	w.aggregate()
	if got := totals(w.as(w.owner).Do(http.MethodGet, "/api/office/reports/gaming", nil, ""))["cashbackMillimes"]; got != float64(1_734) {
		t.Fatalf("cashback today = %v; want 1734 (1.234 to p1, 0.300 of it repaying the debt, and 0.500 to p3)", got)
	}
}

// TestDepositsInReports (Task 9.3): an online deposit counts on the day it's credited, debt repaid included; the
// gateway's side (a system wallet) counts for no one.
func TestDepositsInReports(t *testing.T) {
	w := newWorld(t)
	debt, cash, gateway := w.wallet(w.p1.ID, "debt"), w.wallet(w.p1.ID, "cash"), w.wallet(0, "gateway")
	w.post(ledger.KindTopUp, ledger.PrefixTP, debt, w.wallet(0, "mint"), 300) // p1 owes 0.300
	err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindDeposit, Prefix: ledger.PrefixDP,
			Legs: []ledger.Leg{{WalletID: gateway, Amount: -10_000}, {WalletID: debt, Amount: 300}, {WalletID: cash, Amount: 9_700}}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.topUp(w.p3, 5_000) // a top-up isn't a deposit
	w.aggregate()
	if got := totals(w.as(w.owner).Do(http.MethodGet, "/api/office/reports/gaming", nil, ""))["depositsMillimes"]; got != float64(10_000) {
		t.Fatalf("deposits today = %v; want 10000 (0.300 of it repaying the debt)", got)
	}
}

// TestOnlineWithdrawalsInReports (Task 9.4): an online withdrawal counts on the day it's paid out, not when it's
// asked for, never when it fails, and never as a cash-out at a desk.
func TestOnlineWithdrawalsInReports(t *testing.T) {
	w := newWorld(t)
	online := func(p accounts.Account, paid bool) {
		cash, hold := w.wallet(p.ID, "cash"), w.wallet(p.ID, "hold")
		err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindWithdrawal, Prefix: ledger.PrefixWD,
				Meta: map[string]any{"channel": "online"}, Legs: []ledger.Leg{{WalletID: cash, Amount: -40_000}, {WalletID: hold, Amount: 40_000}}})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if paid {
			w.post(ledger.KindWithdrawalPaid, ledger.PrefixWD, hold, w.wallet(0, "gateway"), 40_000)
		} else {
			w.post(ledger.KindWithdrawalRelease, ledger.PrefixWD, hold, cash, 40_000)
		}
	}
	w.topUp(w.p1, 100_000)
	w.topUp(w.p3, 100_000)
	online(w.p1, true)
	online(w.p3, false)
	w.aggregate()
	got := totals(w.as(w.owner).Do(http.MethodGet, "/api/office/reports/gaming", nil, ""))
	if got["withdrawalsMillimes"] != float64(40_000) || got["cashOutsMillimes"] != float64(0) {
		t.Fatalf("withdrawals %v, cash-outs %v; want 40000 (p1's, paid out) and 0", got["withdrawalsMillimes"], got["cashOutsMillimes"])
	}
}

func TestReportPeriodTunis(t *testing.T) {
	w := newWorld(t)
	yesterday := day(tunis.DayOf(time.Now()), -1)
	twoAgo := day(yesterday, -1)
	// Tunis is UTC+1: 23:30 UTC on the day before yesterday is 00:30 yesterday in Tunis.
	start, _ := tunis.Bounds(yesterday)
	at := start.Add(30 * time.Minute)
	if at.UTC().Format("15:04") != "23:30" || at.UTC().Format(time.DateOnly) != twoAgo.String() {
		t.Fatalf("set-up: %s", at.UTC())
	}
	w.moveTo(w.topUp(w.p1, 75_000), at)
	w.aggregate()
	var got time.Time
	if err := w.super.QueryRow(context.Background(), `SELECT business_date FROM report_daily WHERE account_id = $1`, w.p1.ID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got.Format(time.DateOnly) != yesterday.String() {
		t.Fatalf("activity at %s lands on %s, want %s (Tunis)", at.UTC().Format(time.RFC3339), got.Format(time.DateOnly), yesterday)
	}
	owner := w.as(w.owner)
	if r := owner.Do(http.MethodGet, "/api/office/reports/gaming?from="+yesterday.String()+"&to="+yesterday.String(), nil, ""); totals(r)["topUpsMillimes"] != float64(75_000) {
		t.Fatalf("yesterday's report: %s", r.Raw)
	}
	if r := owner.Do(http.MethodGet, "/api/office/reports/gaming?from="+twoAgo.String()+"&to="+twoAgo.String(), nil, ""); r.Status != http.StatusOK || totals(r)["topUpsMillimes"] != float64(0) {
		t.Fatalf("the UTC date's report: %s", r.Raw)
	}
}

func TestReportsScopedToSubtree(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.p1, 100_000)
	w.topUp(w.p2, 20_000)
	w.topUp(w.p3, 3_000)
	w.post(ledger.KindReserveAddition, ledger.PrefixTX, w.wallet(0, "mint"), w.wallet(w.owner.ID, "reserve"), 9_000_000)
	w.post(ledger.KindTransfer, ledger.PrefixTX, w.wallet(w.owner.ID, "reserve"), w.wallet(w.sa1.ID, "balance"), 4_000_000)
	w.post(ledger.KindTakeBack, ledger.PrefixTX, w.wallet(w.sa1.ID, "balance"), w.wallet(w.owner.ID, "reserve"), 1_000_000)
	w.aggregate()

	gaming := func(a accounts.Account) authtest.Reply {
		r := w.as(a).Do(http.MethodGet, "/api/office/reports/gaming", nil, "")
		if r.Status != http.StatusOK {
			t.Fatalf("%s gaming: %d %s", a.PublicID, r.Status, r.Raw)
		}
		return r
	}
	if rows := rowsByID(gaming(w.owner)); len(rows) != 2 || rows[w.sa1.PublicID]["topUpsMillimes"] != float64(120_000) || rows[w.sa2.PublicID]["topUpsMillimes"] != float64(3_000) {
		t.Fatalf("owner's gaming rows %v", rows)
	}
	if rows := rowsByID(gaming(w.sa1)); len(rows) != 1 || rows[w.admin1.PublicID]["topUpsMillimes"] != float64(120_000) || rows[w.admin1.PublicID]["playersActive"] != float64(2) {
		t.Fatalf("SA-01's gaming rows %v", rows)
	}
	if rows := rowsByID(gaming(w.admin1)); len(rows) != 2 || rows[w.p1.PublicID]["topUpsMillimes"] != float64(100_000) {
		t.Fatalf("counter's gaming rows %v", rows)
	}
	ov := w.as(w.sa1).Do(http.MethodGet, "/api/office/overview", nil, "")
	today, _ := ov.Body["today"].(map[string]any)
	if ov.Status != http.StatusOK || today["topUpsMillimes"] != float64(120_000) || ov.Body["balanceMillimes"] != float64(3_000_000) || ov.Body["players"] != float64(2) || ov.Body["admins"] != float64(1) {
		t.Fatalf("SA-01's overview: %d %s", ov.Status, ov.Raw)
	}
	// Where the money below each level sits now: SA-01's counters hold nothing, its players 120.000 TND.
	if h, _ := ov.Body["holdings"].(map[string]any); h["superAdminsMillimes"] != float64(0) || h["adminsMillimes"] != float64(0) || h["playersMillimes"] != float64(120_000) {
		t.Fatalf("SA-01's holdings: %s", ov.Raw)
	}
	own := w.as(w.owner).Do(http.MethodGet, "/api/office/overview", nil, "")
	if h, _ := own.Body["holdings"].(map[string]any); h["superAdminsMillimes"] != float64(3_000_000) || h["playersMillimes"] != float64(123_000) || own.Body["balanceMillimes"] != float64(6_000_000) {
		t.Fatalf("owner's holdings: %s", own.Raw)
	}
	tr := rowsByID(w.as(w.owner).Do(http.MethodGet, "/api/office/reports/transfers", nil, ""))
	if tr[w.sa1.PublicID]["sentMillimes"] != float64(4_000_000) || tr[w.sa1.PublicID]["takenBackMillimes"] != float64(1_000_000) || tr[w.sa2.PublicID]["sentMillimes"] != float64(0) {
		t.Fatalf("owner's transfers report %v", tr)
	}
	if r := w.as(w.sa1).Do(http.MethodGet, "/api/office/reports/transfers", nil, ""); len(rowsByID(r)) != 1 {
		t.Fatalf("SA-01's transfers report: %s", r.Raw)
	}
	if r := w.as(w.admin1).Do(http.MethodGet, "/api/office/reports/counter-games", nil, ""); r.Status != http.StatusOK {
		t.Fatalf("counter-games: %d %s", r.Status, r.Raw)
	}
	if r := w.as(w.owner).Do(http.MethodGet, "/api/office/reports/games/aviator", nil, ""); r.Status != http.StatusNotFound {
		t.Fatalf("a game report before games exist: %d, want 404", r.Status)
	}
	if r := w.as(w.p1).Do(http.MethodGet, "/api/office/reports/gaming", nil, ""); r.Status == http.StatusOK {
		t.Fatal("a player read the gaming report")
	}
}

func TestRerunIsIdempotent(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.p1, 10_000)
	w.aggregate()
	snapshot := func() string {
		var s string
		if err := w.super.QueryRow(context.Background(), `SELECT coalesce(string_agg(format('%s/%s/%s/%s', account_id, business_date, top_ups, players_active), ',' ORDER BY account_id, business_date), '') FROM report_daily`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := snapshot()
	w.aggregate()
	if again := snapshot(); again != first {
		t.Fatalf("rerun changed report_daily: %s → %s", first, again)
	}
	w.topUp(w.p1, 5_000) // a late entry for the same day
	w.aggregate()
	if after := snapshot(); after != fmt.Sprintf("%d/%s/15000/1", w.p1.ID, tunis.DayOf(time.Now())) {
		t.Fatalf("after a late top-up: %s", after)
	}
}

// TestCounterReportsScoped (plan Task 6.6): a counter's transfers and games reports cover its own float and
// players only — cash received from above, taken back, topped up, and paid out at the desk (counter cash-outs and
// codes) — and report_daily now sums the cash-outs.
func TestCounterReportsScoped(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	postMeta := func(kind ledger.Kind, prefix string, from, to int64, amount int64, meta map[string]any) {
		t.Helper()
		if err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			_, err := ledger.Post(ctx, tx, ledger.Posting{Kind: kind, Prefix: prefix, Meta: meta,
				Legs: []ledger.Leg{{WalletID: from, Amount: money.Millimes(-amount)}, {WalletID: to, Amount: money.Millimes(amount)}}})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	float1, float2 := w.wallet(w.admin1.ID, "balance"), w.wallet(w.admin2.ID, "balance")
	w.post(ledger.KindTransfer, ledger.PrefixTX, w.wallet(0, "mint"), float1, 500_000)
	w.post(ledger.KindTransfer, ledger.PrefixTX, w.wallet(0, "mint"), float2, 300_000)
	w.post(ledger.KindTopUp, ledger.PrefixTP, float1, w.wallet(w.p1.ID, "cash"), 100_000)
	w.post(ledger.KindTopUp, ledger.PrefixTP, float1, w.wallet(w.p2.ID, "cash"), 50_000)
	postMeta(ledger.KindWithdrawal, ledger.PrefixWD, w.wallet(w.p1.ID, "cash"), float1, 30_000, map[string]any{"channel": "counter"})
	w.post(ledger.KindCodeRequest, ledger.PrefixCC, w.wallet(w.p2.ID, "cash"), w.wallet(w.p2.ID, "hold"), 20_000)
	w.post(ledger.KindCodePayout, ledger.PrefixCC, w.wallet(w.p2.ID, "hold"), float1, 20_000)
	w.post(ledger.KindTopUp, ledger.PrefixTP, float2, w.wallet(w.p3.ID, "cash"), 70_000)
	w.post(ledger.KindTakeBack, ledger.PrefixTX, float2, w.wallet(w.sa2.ID, "balance"), 40_000)
	w.aggregate()

	for _, c := range []struct {
		admin                                 accounts.Account
		received, takenBack, topUps, cashOuts int64
	}{
		{w.admin1, 500_000, 0, 150_000, 50_000},
		{w.admin2, 300_000, 40_000, 70_000, 0},
	} {
		r := w.as(c.admin).Do(http.MethodGet, "/api/office/reports/transfers", nil, "")
		got, _ := r.Body["counter"].(map[string]any)
		if r.Status != http.StatusOK || got["receivedMillimes"] != float64(c.received) || got["takenBackMillimes"] != float64(c.takenBack) ||
			got["topUpsMillimes"] != float64(c.topUps) || got["cashOutsMillimes"] != float64(c.cashOuts) {
			t.Fatalf("%s transfers: %d %s, want received %d, taken back %d, top-ups %d, cash-outs %d", c.admin.PublicID, r.Status, r.Raw,
				c.received, c.takenBack, c.topUps, c.cashOuts)
		}
		g := w.as(c.admin).Do(http.MethodGet, "/api/office/reports/counter-games", nil, "")
		days, _ := g.Body["days"].([]any)
		today, _ := days[0].(map[string]any)
		if g.Status != http.StatusOK || len(days) != 1 || today["topUpsMillimes"] != float64(c.topUps) || today["cashOutsMillimes"] != float64(c.cashOuts) {
			t.Fatalf("%s counter games: %d %s, want today's top-ups %d and cash-outs %d", c.admin.PublicID, g.Status, g.Raw, c.topUps, c.cashOuts)
		}
	}
	if r := w.as(w.owner).Do(http.MethodGet, "/api/office/reports/gaming", nil, ""); totals(r)["cashOutsMillimes"] != float64(50_000) {
		t.Fatalf("network cash-outs: %s, want 50000", r.Raw)
	}
}

// TestStakesAndWinsInReports (Task 10.7): casino rounds (and, from M11, bets) count in the reports on the day they're
// played: stakes from cash or bonus, wins to cash or repaying debt, and the GGR they leave.
func TestStakesAndWinsInReports(t *testing.T) {
	w := newWorld(t)
	house := w.wallet(0, "house")
	w.topUp(w.p1, 50_000)
	w.post(ledger.KindTransfer, ledger.PrefixTX, house, w.wallet(w.p1.ID, "bonus"), 5_000)
	w.post(ledger.KindStake, ledger.PrefixGR, w.wallet(w.p1.ID, "cash"), house, 10_000)
	w.post(ledger.KindStake, ledger.PrefixGR, w.wallet(w.p1.ID, "bonus"), house, 2_000)
	w.post(ledger.KindWin, ledger.PrefixGR, house, w.wallet(w.p1.ID, "cash"), 4_000)
	w.post(ledger.KindTopUp, ledger.PrefixTP, w.wallet(w.p3.ID, "debt"), w.wallet(0, "mint"), 1_000) // p3 owes 1.000
	w.post(ledger.KindWin, ledger.PrefixGR, house, w.wallet(w.p3.ID, "debt"), 1_000)
	// A jackpot prize is a house payout (casino extras, piece 3): it counts in wins and lowers the profit.
	w.post(ledger.KindJackpotWin, ledger.PrefixGR, house, w.wallet(w.p1.ID, "cash"), 3_000)
	w.aggregate()
	got := totals(w.as(w.owner).Do(http.MethodGet, "/api/office/reports/gaming", nil, ""))
	if got["stakesMillimes"] != float64(12_000) || got["winsMillimes"] != float64(8_000) || got["ggrMillimes"] != float64(4_000) {
		t.Fatalf("stakes %v, wins %v, GGR %v; want 12000, 8000, 4000", got["stakesMillimes"], got["winsMillimes"], got["ggrMillimes"])
	}
}
