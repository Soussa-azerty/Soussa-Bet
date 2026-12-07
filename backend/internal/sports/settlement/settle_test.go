//go:build integration

package settlement_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/safer"
	"soussabet/backend/internal/sports/feed"
	"soussabet/backend/internal/sports/settlement"
)

// world: players Yassine and Nour under one counter; live events e1 and e2 with 1x2 markets m1 and m2 (outcomes 1, X
// and 2), as the feed names them.
type world struct {
	t             *testing.T
	super, pool   *pgxpool.Pool
	yassine, nour accounts.Account
	outcomes      map[string]int64 // "m1/1" → outcomes.id
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	w := &world{t: t, super: dbtest.New(t), outcomes: map[string]int64{}}
	w.pool = dbtest.AsApp(t, w.super)
	err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		mk := func(dst *accounts.Account, parent accounts.Account, role accounts.Role, name string) {
			if err == nil {
				*dst, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
			}
		}
		var owner, sa, admin accounts.Account
		mk(&owner, accounts.Account{}, accounts.Owner, "Owner")
		mk(&sa, owner, accounts.SuperAdmin, "Tunis North")
		mk(&admin, sa, accounts.Admin, "Ariana Soghra")
		mk(&w.yassine, admin, accounts.Player, "Yassine Mansouri")
		mk(&w.nour, admin, accounts.Player, "Nour Ben Salah")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.exec(`INSERT INTO sports (key) VALUES ('football')`)
	comp := w.count(`INSERT INTO competitions (provider, provider_id, sport, name) VALUES ('fake', 'tn-l1', 'football', 'Ligue 1') RETURNING id`)
	for _, e := range []string{"1", "2"} {
		event := w.count(`INSERT INTO events (provider, provider_id, competition_id, home, away, start_time, status, score_home, score_away)
			VALUES ('fake', 'e'||$1::text, $2, 'Home', 'Away', now(), 'live', 0, 0) RETURNING id`, e, comp)
		market := w.count(`INSERT INTO markets (provider, provider_id, event_id, type, status) VALUES ('fake', 'm'||$1::text, $2, '1x2', 'open') RETURNING id`, e, event)
		for _, o := range []string{"1", "X", "2"} {
			w.outcomes["m"+e+"/"+o] = w.count(`INSERT INTO outcomes (market_id, provider_id, name) VALUES ($1, $2, $2) RETURNING id`, market, o)
		}
	}
	return w
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.super.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) count(sql string, args ...any) int64 {
	w.t.Helper()
	var n int64
	if err := w.super.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) walletID(account int64, kind string) int64 {
	w.t.Helper()
	return w.count(`SELECT id FROM wallets WHERE kind = $2 AND account_id IS NOT DISTINCT FROM nullif($1, 0)`, account, kind)
}

func (w *world) balance(account int64, kind string) int64 {
	w.t.Helper()
	return w.count(`SELECT balance FROM wallets WHERE id = $1`, w.walletID(account, kind))
}

// move posts amount from one wallet to another (kind transfer), to set a scene.
func (w *world) move(from, to int64, amount money.Millimes) {
	w.t.Helper()
	if err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
}

type pick struct {
	outcome string // "m1/1"
	odds    money.OddsCenti
}

// bet places a bet as package betting does (stake cash → house, the bet and its legs) and returns its ref; the money
// comes from the mint first.
func (w *world) bet(p accounts.Account, stake money.Millimes, picks ...pick) string {
	w.t.Helper()
	w.move(w.walletID(0, "mint"), w.walletID(p.ID, "cash"), stake)
	ctx := context.Background()
	odds := make([]money.OddsCenti, len(picks))
	for i, pk := range picks {
		odds[i] = pk.odds
	}
	ret, err := money.Return(stake, odds)
	if err != nil {
		w.t.Fatal(err)
	}
	mode := "single"
	if len(picks) > 1 {
		mode = "multiple"
	}
	var ref string
	if err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindStake, Prefix: ledger.PrefixBT, Meta: map[string]any{"product": "sports"},
			Legs: []ledger.Leg{{WalletID: w.walletID(p.ID, "cash"), Amount: -stake}, {WalletID: w.walletID(0, "house"), Amount: stake}}})
		if err != nil {
			return err
		}
		var id int64
		if err = tx.QueryRow(ctx, `INSERT INTO bets (ref, player_id, mode, stake, potential_return, stake_txn_id) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			txn.Ref, p.ID, mode, stake, ret, txn.ID).Scan(&id); err != nil {
			return err
		}
		for _, pk := range picks {
			if _, err = tx.Exec(ctx, `INSERT INTO bet_legs (bet_id, outcome_id, odds_centi, price_version) VALUES ($1, $2, $3, 1)`,
				id, w.outcomes[pk.outcome], pk.odds); err != nil {
				return err
			}
		}
		ref = txn.Ref
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return ref
}

// result is market's result at version: the outcome named won, every other one lost ("" voids them all).
func result(market string, version int64, won string) feed.Result {
	r := feed.Result{MarketID: market, Version: version, Outcomes: map[string]feed.Outcome{}}
	for _, o := range []string{"1", "X", "2"} {
		switch {
		case won == "":
			r.Outcomes[o] = feed.Void
		case o == won:
			r.Outcomes[o] = feed.Won
		default:
			r.Outcomes[o] = feed.Lost
		}
	}
	return r
}

func (w *world) apply(r feed.Result) {
	w.t.Helper()
	if err := settlement.Apply(context.Background(), w.pool, "fake", r); err != nil {
		w.t.Fatal(err)
	}
}

// settled is the bet's status and what it has paid.
func (w *world) settled(ref string) (status string, paid int64) {
	w.t.Helper()
	var settledAt *time.Time
	if err := w.super.QueryRow(context.Background(), `SELECT status, paid, settled_at FROM bets WHERE ref = $1`, ref).Scan(&status, &paid, &settledAt); err != nil {
		w.t.Fatal(err)
	}
	if (status == "open") != (settledAt == nil) {
		w.t.Errorf("bet %s: status %s with settled_at %v", ref, status, settledAt)
	}
	return status, paid
}

func (w *world) wantBet(ref, status string, paid int64) {
	w.t.Helper()
	if s, p := w.settled(ref); s != status || p != paid {
		w.t.Errorf("bet %s: %s paid %d, want %s paid %d", ref, s, p, status, paid)
	}
}

func (w *world) wantWallets(p accounts.Account, cash, debt int64) {
	w.t.Helper()
	if c, d := w.balance(p.ID, "cash"), w.balance(p.ID, "debt"); c != cash || d != debt {
		w.t.Errorf("cash %d, debt %d, want %d and %d", c, d, cash, debt)
	}
}

// payouts are the settlement postings (kind win) for the bet: each one's player side, sports and the bet's ref in meta.
func (w *world) payouts(ref string) []int64 {
	w.t.Helper()
	rows, err := w.super.Query(context.Background(), `SELECT sum(e.amount) FILTER (WHERE wl.account_id IS NOT NULL)
		FROM ledger_txns t JOIN ledger_entries e ON e.txn_id = t.id JOIN wallets wl ON wl.id = e.wallet_id
		WHERE t.kind = 'win' AND t.meta ->> 'bet' = $1 AND t.meta ->> 'product' = 'sports' AND t.ref LIKE 'BT-%'
		GROUP BY t.id ORDER BY t.id`, ref)
	if err != nil {
		w.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		w.t.Fatal(err)
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE kind = 'win' AND meta ->> 'bet' = $1`, ref); n != int64(len(out)) {
		w.t.Errorf("%d postings for bet %s, %d of them sports under a BT- ref", n, ref, len(out))
	}
	return out
}

func TestSingleWon(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	w.apply(result("m1", 1, "1"))
	w.wantBet(ref, "won", 17_200)
	w.wantWallets(w.yassine, 17_200, 0)
	if got := w.payouts(ref); len(got) != 1 || got[0] != 17_200 {
		t.Errorf("payouts %v, want one of 17.200", got)
	}
	if h := w.balance(0, "house"); h != 10_000-17_200 {
		t.Errorf("house %d, want −7.200", h)
	}
	if n := w.count(`SELECT count(*) FROM outcomes WHERE result = 'won'`); n != 1 {
		t.Errorf("%d outcomes won, want 1", n)
	}
}

func TestSingleLost(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	other := w.bet(w.yassine, 10_000, pick{"m2/1", 172}) // another market: not touched
	w.apply(result("m1", 1, "X"))
	w.wantBet(ref, "lost", 0)
	w.wantBet(other, "open", 0)
	w.wantWallets(w.yassine, 0, 0)
	if got := w.payouts(ref); len(got) != 0 {
		t.Errorf("payouts %v for a lost bet", got)
	}
}

func TestVoidLegDropsToOne(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 20_000, pick{"m1/1", 145}, pick{"m2/1", 172})
	w.apply(result("m1", 1, "1"))
	w.wantBet(ref, "open", 0) // m2 has no result yet
	w.apply(result("m2", 1, ""))
	w.wantBet(ref, "won", 29_000) // ⌊20.000 × 1.45 × 1.00⌋
	w.wantWallets(w.yassine, 29_000, 0)
}

func TestAllVoidRefundsStake(t *testing.T) {
	w := newWorld(t)
	multi := w.bet(w.yassine, 20_000, pick{"m1/1", 145}, pick{"m2/1", 172})
	single := w.bet(w.nour, 5_000, pick{"m1/X", 390})
	w.apply(result("m1", 1, ""))
	w.apply(result("m2", 1, ""))
	w.wantBet(multi, "void", 20_000)
	w.wantBet(single, "void", 5_000)
	w.wantWallets(w.yassine, 20_000, 0)
	w.wantWallets(w.nour, 5_000, 0)
}

func TestSettleTwiceNoDoubleCredit(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	r := result("m1", 1, "1")
	w.apply(r)
	w.apply(r) // the feed repeats it (a snapshot after a reconnect)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if err := settlement.Apply(context.Background(), w.pool, "fake", r); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	w.wantBet(ref, "won", 17_200)
	w.wantWallets(w.yassine, 17_200, 0)
	if n := w.count(`SELECT count(*) FROM settlement_events`); n != 1 || len(w.payouts(ref)) != 1 {
		t.Errorf("%d results recorded, payouts %v, want one of each", n, w.payouts(ref))
	}
	// A result for a market we don't have changes nothing.
	w.apply(result("m9", 1, "1"))
}

// Review Focus #5: a correction after the player withdrew the winnings books a debt, never negative cash; withdrawals
// are refused until it's repaid, and the next credit repays it first.
func TestResettlementAfterWithdrawalBooksDebt(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 20_000, pick{"m1/1", 145}, pick{"m2/1", 172})
	w.apply(result("m1", 1, "1"))
	w.apply(result("m2", 1, "1"))
	w.wantBet(ref, "won", 49_880)
	w.move(w.walletID(w.yassine.ID, "cash"), w.walletID(0, "mint"), 49_880) // the player withdraws everything
	w.apply(result("m2", 2, "2"))                                           // the feed corrects m2: the bet lost
	w.wantBet(ref, "lost", 0)
	w.wantWallets(w.yassine, 0, -49_880)
	ctx := context.Background()
	err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return cashout.CheckWithdrawable(ctx, tx, w.yassine.ID, 1, cashout.ChannelOnline)
	})
	var p httpx.Problem
	if !errors.As(err, &p) || p.Code != "DEBT_OUTSTANDING" {
		t.Errorf("a withdrawal with the debt: %v, want DEBT_OUTSTANDING", err)
	}
	// Corrected back: the win repays the debt first.
	w.apply(result("m2", 3, "1"))
	w.wantBet(ref, "won", 49_880)
	w.wantWallets(w.yassine, 0, 0)
	if got := w.payouts(ref); len(got) != 3 || got[0] != 49_880 || got[1] != -49_880 || got[2] != 49_880 {
		t.Errorf("payouts %v, want +49.880, −49.880, +49.880", got)
	}
}

func TestPartialReversalTakesCashThenDebt(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	w.apply(result("m1", 1, "1"))
	w.move(w.walletID(w.yassine.ID, "cash"), w.walletID(0, "mint"), 12_000) // 5.200 left
	w.apply(result("m1", 2, "X"))
	w.wantBet(ref, "lost", 0)
	w.wantWallets(w.yassine, 0, -12_000)
}

func TestCorrectionLostToWonCredits(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	w.apply(result("m1", 1, "X"))
	w.wantBet(ref, "lost", 0)
	w.apply(result("m1", 2, "1"))
	w.wantBet(ref, "won", 17_200)
	w.wantWallets(w.yassine, 17_200, 0)
	w.apply(result("m1", 3, "")) // corrected to void: the stake back, the rest taken
	w.wantBet(ref, "void", 10_000)
	w.wantWallets(w.yassine, 10_000, 0)
}

func TestOlderVersionIgnored(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	w.apply(result("m1", 2, "1"))
	w.apply(result("m1", 1, "X")) // late, and older than what's applied
	w.wantBet(ref, "won", 17_200)
	w.wantWallets(w.yassine, 17_200, 0)
	if v, n := w.count(`SELECT settled_version FROM markets WHERE provider_id = 'm1'`), w.count(`SELECT count(*) FROM settlement_events`); v != 2 || n != 1 {
		t.Errorf("settled_version %d, %d results recorded, want 2 and 1", v, n)
	}
	if n := w.count(`SELECT count(*) FROM outcomes WHERE result = 'won' AND id = $1`, w.outcomes["m1/1"]); n != 1 {
		t.Error("the older result overwrote the outcome")
	}
}

// A cashed-out bet has been paid its cash-out value; later results don't pay it again (Task 11.7).
func TestCashedOutBetsLeftAlone(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	w.exec(`UPDATE bets SET status = 'cashed_out', paid = 9_000, settled_at = now() WHERE ref = $1`, ref)
	w.apply(result("m1", 1, "1"))
	w.wantBet(ref, "cashed_out", 9_000)
	if got := w.payouts(ref); len(got) != 0 {
		t.Errorf("payouts %v for a cashed-out bet", got)
	}
}

// Settlement takes its market, then every player it pays (in id order), before any wallet: it can't deadlock with a
// bet or a casino call holding one of those players and waiting for the house wallet.
func TestSettlementLocksTheMarketThenPlayers(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	nour := w.bet(w.nour, 10_000, pick{"m1/1", 172})
	ctx := context.Background()
	hold, err := w.super.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	last := max(w.yassine.ID, w.nour.ID) // the second player it takes: the first is already locked by then
	if _, err = hold.Exec(ctx, `SELECT 1 FROM players WHERE account_id = $1 FOR UPDATE`, last); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- settlement.Apply(ctx, w.pool, "fake", result("m1", 1, "1")) }()
	deadline := time.Now().Add(3 * time.Second)
	for w.count(`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("settlement never waited for the player's lock")
		}
		time.Sleep(20 * time.Millisecond)
	}
	probe := func(sql string, args ...any) error {
		tx, err := w.super.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, sql, args...)
		return err
	}
	wallets := []int64{w.walletID(0, "house"), w.walletID(w.yassine.ID, "cash"), w.walletID(w.yassine.ID, "debt"), w.walletID(w.nour.ID, "cash")}
	if err := probe(`SELECT 1 FROM wallets WHERE id = ANY ($1) FOR UPDATE NOWAIT`, wallets); err != nil {
		t.Errorf("settlement waiting for a player already holds a wallet: %v", err)
	}
	if err := probe(`SELECT 1 FROM markets WHERE provider_id = 'm1' FOR SHARE NOWAIT`); err == nil {
		t.Error("settlement waiting for a player doesn't hold its market")
	}
	_ = hold.Rollback(ctx)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	w.wantBet(ref, "won", 17_200)
	w.wantBet(nour, "won", 17_200)
}

// Every query a settlement makes can fail (the database going away): the failure is reported and nothing is half
// written, so the next try (ingestion retries) settles it whole.
func TestEveryFailureIsReported(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	w.bet(w.nour, 20_000, pick{"m1/1", 145}, pick{"m2/1", 172})
	w.apply(result("m2", 1, "1"))
	pool, fault := dbtest.Faulty(t, w.pool)
	books := func() string {
		var s string
		if err := w.super.QueryRow(ctx, `SELECT (SELECT string_agg(id || ':' || balance, ',' ORDER BY id) FROM wallets)
			|| '|' || (SELECT string_agg(status || '/' || paid, ',' ORDER BY id) FROM bets)
			|| '|' || (SELECT count(*) FROM settlement_events) || '|' || (SELECT count(*) FROM ledger_txns)
			|| '|' || (SELECT string_agg(coalesce(result, '-'), ',' ORDER BY id) FROM outcomes)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, st := range []struct {
		name string
		r    feed.Result
	}{
		{"both win", result("m1", 1, "1")},
		{"corrected after a withdrawal", result("m1", 2, "X")},
	} {
		if st.r.Version == 2 { // Yassine has taken most of the win out: the reversal books a debt
			w.move(w.walletID(w.yassine.ID, "cash"), w.walletID(0, "mint"), 15_000)
		}
		for n := 1; ; n++ {
			before := books()
			fault.FailAt(n)
			err := settlement.Apply(ctx, pool, "fake", st.r)
			if !fault.Fired() {
				fault.FailAt(0)
				if err != nil {
					t.Fatalf("%s: %v", st.name, err)
				}
				break
			}
			fault.FailAt(0)
			if err == nil {
				t.Errorf("%s with query %d failing: no error", st.name, n)
			}
			if after := books(); after != before {
				t.Errorf("%s with query %d failing changed the books:\n%s\n%s", st.name, n, before, after)
			}
		}
	}
	w.wantWallets(w.yassine, 0, -15_000) // 2.200 of cash, the rest of 17.200 as debt
	w.wantWallets(w.nour, 0, 0)
}

// A reversal booked as debt still takes the win back: the loss limit counts the player's real loss (staked 20.000,
// won nothing after the correction), not the win the player withdrew.
func TestReversalBookedAsDebtCountsTowardTheLossLimit(t *testing.T) {
	w := newWorld(t)
	w.exec(`INSERT INTO safer_settings (player_id, loss_limit_period, loss_limit) VALUES ($1, 'day', 20000)`, w.yassine.ID)
	w.bet(w.yassine, 20_000, pick{"m1/1", 145}, pick{"m2/1", 172})
	w.apply(result("m1", 1, "1"))
	w.apply(result("m2", 1, "1"))
	w.move(w.walletID(w.yassine.ID, "cash"), w.walletID(0, "mint"), 49_880)
	w.apply(result("m2", 2, "2"))
	ctx := context.Background()
	err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return safer.CheckAt(ctx, tx, w.yassine.ID, safer.Bet, 1, time.Now())
	})
	var p httpx.Problem
	if !errors.As(err, &p) || p.Code != "LIMIT_REACHED" {
		t.Errorf("a bet with the day's 20.000 lost: %v, want LIMIT_REACHED (LOSS_LIMIT)", err)
	}
}
