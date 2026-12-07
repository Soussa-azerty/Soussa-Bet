//go:build integration

package cashback_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/cashback"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

func (w *world) job(pool *pgxpool.Pool, now time.Time, batch int32) *cashback.Job {
	return &cashback.Job{Pool: pool, Now: func() time.Time { return now }, Batch: batch}
}

func (w *world) run(j *cashback.Job) {
	w.t.Helper()
	if err := j.Run(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

type result struct {
	Status string
	Amount money.Millimes
	Ref    string
	Txns   int // CB- cashback transactions on the player's wallets for the day's result
}

// results are the day's results by player, with how many cashback transactions each player got in all.
func (w *world) results(d tunis.Day) map[int64]result {
	w.t.Helper()
	rows, err := w.super.Query(context.Background(), `SELECT r.player_id, r.status, r.amount, r.ref,
			(SELECT count(*) FROM ledger_txns t JOIN ledger_txn_scopes s ON s.txn_id = t.id
			 WHERE t.kind = 'cashback' AND s.ancestor_account_id = r.player_id)
		FROM cashback_results r WHERE r.business_date = $1`, d.String())
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	out := map[int64]result{}
	for rows.Next() {
		var id int64
		var r result
		if err := rows.Scan(&id, &r.Status, &r.Amount, &r.Ref, &r.Txns); err != nil {
			w.t.Fatal(err)
		}
		out[id] = r
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out
}

func (w *world) runStatus(d tunis.Day) string {
	w.t.Helper()
	var s string
	if err := w.super.QueryRow(context.Background(), `SELECT coalesce((SELECT status FROM cashback_runs WHERE business_date = $1), '')`, d.String()).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

func (w *world) balance(wallet int64) money.Millimes {
	w.t.Helper()
	var b money.Millimes
	if err := w.super.QueryRow(context.Background(), `SELECT balance FROM wallets WHERE id = $1`, wallet).Scan(&b); err != nil {
		w.t.Fatal(err)
	}
	return b
}

// loser is a player who lost amount on sports during d.
func (w *world) loser(name string, d tunis.Day, amount money.Millimes) (accounts.Account, ledger.PlayerWallets) {
	p, pw := w.player(name)
	start, _ := tunis.Bounds(d)
	w.stake(pw, "sports", amount, start.Add(10*time.Hour))
	return p, pw
}

func payoutOf(t *testing.T, d tunis.Day) time.Time {
	t.Helper()
	at, err := cashback.PayoutAt(d, "09:00")
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func dayBefore(d tunis.Day) tunis.Day {
	start, _ := tunis.Bounds(d)
	return tunis.DayOf(start.Add(-time.Hour))
}

// TestJobPaysOncePerPlayerDay: each losing player gets one CB- payment for the day, into their cash; the run closes
// and a second run is a no-op.
func TestJobPaysOncePerPlayerDay(t *testing.T) {
	w := newWorld(t)
	w.setCashback(1000, "09:00", allProducts...)
	d := pastDay()
	yassine, yw := w.loser("Yassine", d, 10_000)
	ines, iw := w.loser("Ines", d, 12_345)
	winner, ww := w.player("Mehdi")
	start, _ := tunis.Bounds(d)
	w.stake(ww, "casino", 5_000, start.Add(time.Hour))
	w.win(ww, "casino", 9_000, start.Add(2*time.Hour))
	cashY, cashI := w.balance(yw.Cash), w.balance(iw.Cash)
	promos := w.balance(w.promos)

	job := w.job(w.pool, payoutOf(t, d).Add(time.Minute), 500)
	w.run(job)
	w.run(job)

	got := w.results(d)
	if len(got) != 2 || got[yassine.ID].Status != cashback.StatusPaid || got[yassine.ID].Amount != 1_000 ||
		got[ines.ID].Amount != 1_234 || got[yassine.ID].Txns != 1 || got[ines.ID].Txns != 1 {
		t.Fatalf("results = %+v; want Yassine paid 1.000 and Ines 1.234, one CB- each, none for %d", got, winner.ID)
	}
	if w.balance(yw.Cash)-cashY != 1_000 || w.balance(iw.Cash)-cashI != 1_234 || promos-w.balance(w.promos) != 2_234 {
		t.Errorf("cash moved %d and %d, promotions paid %d; want 1 000, 1 234 and 2 234",
			w.balance(yw.Cash)-cashY, w.balance(iw.Cash)-cashI, promos-w.balance(w.promos))
	}
	if s := w.runStatus(d); s != "done" {
		t.Errorf("run for %v is %q; want done", d, s)
	}
}

// TestJobWritesNotPaidRow: a withdrawal in the 24 hours before the payout leaves a skipped row with its own CB-
// reference, 0.000 TND and no money moved.
func TestJobWritesNotPaidRow(t *testing.T) {
	w := newWorld(t)
	w.setCashback(1000, "09:00", allProducts...)
	d := pastDay()
	p, pw := w.loser("Yassine", d, 10_000)
	w.moveTo(w.withdraw("cash-out code request", pw), payoutOf(t, d).Add(-time.Hour))
	cash := w.balance(pw.Cash)

	w.run(w.job(w.pool, payoutOf(t, d).Add(time.Minute), 500))
	r := w.results(d)[p.ID]
	if r.Status != cashback.StatusSkipped || r.Amount != 0 || r.Txns != 0 || len(r.Ref) < 4 || r.Ref[:3] != "CB-" {
		t.Fatalf("result = %+v; want skipped_withdrawal, 0, a CB- ref and no transaction", r)
	}
	if w.balance(pw.Cash) != cash {
		t.Errorf("cash moved by %d; want 0", w.balance(pw.Cash)-cash)
	}
}

// TestPaymentRepaysDebtFirst (spec §5.12): cashback is a credit like any other; owed debt is repaid first.
func TestPaymentRepaysDebtFirst(t *testing.T) {
	w := newWorld(t)
	w.setCashback(1000, "09:00", allProducts...)
	d := pastDay()
	_, pw := w.loser("Yassine", d, 10_000)
	w.post(ledger.KindTopUp, ledger.PrefixTP, nil, pw.Debt, w.mint, 300) // owes 0.300
	cash := w.balance(pw.Cash)

	w.run(w.job(w.pool, payoutOf(t, d).Add(time.Minute), 500))
	if w.balance(pw.Debt) != 0 || w.balance(pw.Cash)-cash != 700 {
		t.Fatalf("debt %d, cash +%d; want debt repaid (0) and cash +700", w.balance(pw.Debt), w.balance(pw.Cash)-cash)
	}
}

// TestJobResumesAfterCrash: the database goes away at every possible point of the run in turn; each failure is
// reported, nothing is half written (no result without its payment, no payment twice), and the next run finishes
// the day.
func TestJobResumesAfterCrash(t *testing.T) {
	w := newWorld(t)
	w.setCashback(1000, "09:00", allProducts...)
	d := pastDay()
	var players []ledger.PlayerWallets
	for _, name := range []string{"Yassine", "Ines", "Mehdi", "Sana", "Karim"} {
		_, pw := w.loser(name, d, 10_000)
		players = append(players, pw)
	}
	faulty, fault := dbtest.Faulty(t, w.pool)
	job := w.job(faulty, payoutOf(t, d).Add(time.Minute), 2)
	partial := false
	for n := 1; ; n++ {
		fault.FailAt(n)
		err := job.Run(context.Background())
		if !fault.Fired() {
			if err != nil {
				t.Fatalf("run with no fault: %v", err)
			}
			break
		}
		if err == nil {
			t.Fatalf("fault at query %d: the run reported no error", n)
		}
		got := w.results(d)
		for id, r := range got {
			if r.Txns != 1 {
				t.Fatalf("fault at query %d: player %d has %d payments for its result; want 1", n, id, r.Txns)
			}
		}
		partial = partial || (len(got) > 0 && len(got) < len(players))
	}
	got := w.results(d)
	if len(got) != len(players) || w.runStatus(d) != "done" || !partial {
		t.Fatalf("after the faults: %d results, run %q, a partly paid day seen: %v; want 5, done, true", len(got), w.runStatus(d), partial)
	}
	for _, pw := range players {
		if b := w.balance(pw.Cash); b != 1_000_000-10_000+1_000 {
			t.Errorf("cash %d; want 991 000 (paid once)", b)
		}
	}
}

// TestJobCatchesUpMissedDays: days after the last run are paid in order when the worker comes back; the day
// already run isn't paid again.
func TestJobCatchesUpMissedDays(t *testing.T) {
	w := newWorld(t)
	w.setCashback(1000, "09:00", allProducts...)
	d2 := pastDay()
	d1 := dayBefore(d2)
	d0 := dayBefore(d1)
	p, pw := w.loser("Yassine", d0, 10_000)
	for _, d := range []tunis.Day{d1, d2} {
		start, _ := tunis.Bounds(d)
		w.stake(pw, "sports", 20_000, start.Add(10*time.Hour))
	}
	if _, err := w.super.Exec(context.Background(), `INSERT INTO cashback_runs (business_date, rate_bp, payout_at, products, status, finished_at)
		VALUES ($1, 1000, $2, '{sports}', 'done', $2)`, d0.String(), payoutOf(t, d0)); err != nil {
		t.Fatal(err)
	}

	w.run(w.job(w.pool, payoutOf(t, d2).Add(time.Minute), 500))
	if r := w.results(d0)[p.ID]; r.Status != "" {
		t.Errorf("day %v (already run): %+v; want no result", d0, r)
	}
	for _, d := range []tunis.Day{d1, d2} {
		if r := w.results(d)[p.ID]; r.Status != cashback.StatusPaid || r.Amount != 2_000 || w.runStatus(d) != "done" {
			t.Errorf("day %v: %+v, run %q; want paid 2.000 and done", d, r, w.runStatus(d))
		}
	}
}

// TestJobFirstRunOnlyLatestDay: with no run yet, only the latest due day is paid, not every day since launch.
func TestJobFirstRunOnlyLatestDay(t *testing.T) {
	w := newWorld(t)
	w.setCashback(1000, "09:00", allProducts...)
	d2 := pastDay()
	d1 := dayBefore(d2)
	p, pw := w.loser("Yassine", d1, 10_000)
	start, _ := tunis.Bounds(d2)
	w.stake(pw, "sports", 10_000, start.Add(10*time.Hour))

	w.run(w.job(w.pool, payoutOf(t, d2).Add(time.Minute), 500))
	if r := w.results(d1)[p.ID]; r.Status != "" || w.runStatus(d1) != "" {
		t.Errorf("day %v before the first run: %+v, run %q; want nothing", d1, r, w.runStatus(d1))
	}
	if r := w.results(d2)[p.ID]; r.Status != cashback.StatusPaid {
		t.Errorf("day %v: %+v; want paid", d2, r)
	}
}

// TestJobWaitsForPayoutTime: before D+1 at the payout time, day D isn't touched; with no rate or time set (the
// [X]% and [TIME] placeholders), nothing runs at all.
func TestJobWaitsForPayoutTime(t *testing.T) {
	w := newWorld(t)
	d := pastDay()
	p, _ := w.loser("Yassine", d, 10_000)

	w.run(w.job(w.pool, payoutOf(t, d).Add(time.Hour), 500))
	if w.runStatus(d) != "" || w.runStatus(dayBefore(d)) != "" {
		t.Fatalf("settings unset: runs %q, %q; want none", w.runStatus(d), w.runStatus(dayBefore(d)))
	}
	w.setCashback(1000, "09:00", allProducts...)
	w.run(w.job(w.pool, payoutOf(t, d).Add(-time.Minute), 500))
	if r := w.results(d)[p.ID]; r.Status != "" || w.runStatus(d) != "" {
		t.Fatalf("a minute before the payout: %+v, run %q; want nothing for %v", r, w.runStatus(d), d)
	}
	w.run(w.job(w.pool, payoutOf(t, d), 500))
	if r := w.results(d)[p.ID]; r.Status != cashback.StatusPaid {
		t.Fatalf("at the payout time: %+v; want paid", r)
	}
}

// TestRunKeepsItsTerms: a run resumed after the owner changed the settings pays the whole day with the terms it
// opened with.
func TestRunKeepsItsTerms(t *testing.T) {
	w := newWorld(t)
	d := pastDay()
	p, _ := w.loser("Yassine", d, 10_000)
	if _, err := w.super.Exec(context.Background(), `INSERT INTO cashback_runs (business_date, rate_bp, payout_at, products)
		VALUES ($1, 1000, $2, '{sports}')`, d.String(), payoutOf(t, d)); err != nil {
		t.Fatal(err)
	}
	w.setCashback(2000, "11:00", "casino")

	w.run(w.job(w.pool, payoutOf(t, d).Add(3*time.Hour), 500))
	if r := w.results(d)[p.ID]; r.Status != cashback.StatusPaid || r.Amount != 1_000 || w.runStatus(d) != "done" {
		t.Fatalf("%+v, run %q; want paid 1.000 (10 %% of the sports loss, the run's terms) and done", r, w.runStatus(d))
	}
}

// TestJobLeaderLocked: if two workers run the job at once (a leader that lost its lock and the one that took it),
// every player is still paid once.
func TestJobLeaderLocked(t *testing.T) {
	w := newWorld(t)
	w.setCashback(1000, "09:00", allProducts...)
	d := pastDay()
	for _, name := range []string{"Yassine", "Ines", "Mehdi", "Sana", "Karim", "Leila", "Omar", "Rim", "Aziz", "Hela", "Nabil", "Salma"} {
		w.loser(name, d, 10_000)
	}
	now := payoutOf(t, d).Add(time.Minute)
	other, _ := dbtest.Faulty(t, w.pool) // the second worker's own pool, with no fault
	pools := []*pgxpool.Pool{w.pool, other}
	for _, p := range pools { // both connected before they start, so the runs overlap
		if err := p.Ping(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = w.job(pools[i], now, 2).Run(context.Background())
		}()
	}
	close(start)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("runs: %v, %v; want both to succeed", errs[0], errs[1])
	}
	got := w.results(d)
	for id, r := range got {
		if r.Txns != 1 {
			t.Errorf("player %d: %d payments; want 1", id, r.Txns)
		}
	}
	if len(got) != 12 {
		t.Errorf("%d results; want 12", len(got))
	}
}
