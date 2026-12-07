//go:build integration

package wallet_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
	"soussabet/backend/internal/casino/fake"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// table is a player's authenticated game session on one game.
type table struct {
	w      *casinotest.World
	token  string
	gameID string
}

// sit launches slug for real as p and authenticates the launch, as the aggregator does when the game loads.
func sit(w *casinotest.World, p accounts.Account, slug string) table {
	w.T.Helper()
	token := w.Launch(w.As(p), slug)
	if r := w.Hook(casino.Callback{Op: casino.OpAuthenticate, Token: token, GameID: "fake-" + slug}); r.Status != http.StatusOK {
		w.T.Fatalf("authenticate %s: %d %s", slug, r.Status, r.Raw)
	}
	return table{w: w, token: token, gameID: "fake-" + slug}
}

func (s table) debit(txn, round string, amount money.Millimes) casinotest.HookReply {
	return s.w.Hook(casino.Callback{Op: casino.OpDebit, Token: s.token, TxnID: txn, RoundID: round, GameID: s.gameID, Amount: amount})
}

func (s table) credit(txn, round string, amount money.Millimes) casinotest.HookReply {
	return s.w.Hook(casino.Callback{Op: casino.OpCredit, Token: s.token, TxnID: txn, RoundID: round, GameID: s.gameID, Amount: amount})
}

func (s table) rollback(txn, debit string) casinotest.HookReply {
	return s.w.Hook(casino.Callback{Op: casino.OpRollback, Token: s.token, TxnID: txn, RefTxnID: debit, GameID: s.gameID})
}

// post moves amount from one wallet to another (kind transfer), to set a scene.
func post(w *casinotest.World, from, to int64, amount money.Millimes) {
	w.T.Helper()
	if err := db.WithTx(context.Background(), w.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		return err
	}); err != nil {
		w.T.Fatal(err)
	}
}

func walletID(w *casinotest.World, account int64, kind string) int64 {
	w.T.Helper()
	var id int64
	if err := w.Pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = $2 AND account_id IS NOT DISTINCT FROM nullif($1, 0)`,
		account, kind).Scan(&id); err != nil {
		w.T.Fatal(err)
	}
	return id
}

func balance(w *casinotest.World, account int64, kind string) int64 {
	w.T.Helper()
	var b int64
	if err := w.Pool.QueryRow(context.Background(), `SELECT balance FROM wallets WHERE id = $1`, walletID(w, account, kind)).Scan(&b); err != nil {
		w.T.Fatal(err)
	}
	return b
}

// give puts amount in the player's wallet of kind (cash or bonus), from the mint.
func give(w *casinotest.World, p accounts.Account, kind string, amount money.Millimes) {
	post(w, walletID(w, 0, "mint"), walletID(w, p.ID, kind), amount)
}

func want(t *testing.T, what string, r casinotest.HookReply, status int, code string) {
	t.Helper()
	if r.Status != status || (code != "" && r.Code() != code) {
		t.Errorf("%s: %d %s, want %d %s", what, r.Status, r.Raw, status, code)
	}
}

func wantBalance(t *testing.T, what string, r casinotest.HookReply, balance int64) {
	t.Helper()
	if r.Status != http.StatusOK || casinotest.Num(r.Body["balanceMillimes"]) != balance {
		t.Errorf("%s: %d %s, want 200 with balance %d", what, r.Status, r.Raw, balance)
	}
}

// TestDuplicateDebitAppliedOnce is Review Focus #2: a debit the aggregator sends again (a retry) takes the stake once
// and answers what it answered the first time; the same ID with other content is refused.
func TestDuplicateDebitAppliedOnce(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "the debit", s.debit("d-1", "r-1", 10_000), 90_000)
	give(w, w.Yassine, "cash", 5_000) // the balance moves on; the replay still answers the first answer
	wantBalance(t, "the same debit again", s.debit("d-1", "r-1", 10_000), 90_000)
	if b := balance(w, w.Yassine.ID, "cash"); b != 95_000 {
		t.Errorf("cash %d after a debit sent twice, want 95000 (taken once)", b)
	}
	if n := w.Count(`SELECT count(*) FROM ledger_txns WHERE kind = 'stake'`); n != 1 {
		t.Errorf("%d stakes posted, want 1", n)
	}
	want(t, "the same ID with another amount", s.debit("d-1", "r-1", 20_000), http.StatusConflict, "CONFLICT")
	want(t, "the same ID as a credit", s.credit("d-1", "r-1", 20_000), http.StatusConflict, "CONFLICT")
	other := sit(w, w.Nour, "bulldog-bonanza")
	want(t, "another player's debit under the same ID", other.debit("d-1", "r-1", 10_000), http.StatusConflict, "CONFLICT")
}

// TestRollbackBeforeDebitRefusesLateDebit is Review Focus #2: a rollback that arrives before its debit is kept, so the
// debit arriving late is refused and takes nothing.
func TestRollbackBeforeDebitRefusesLateDebit(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a rollback of a debit not seen yet", s.rollback("rb-1", "d-9"), 100_000)
	r := s.debit("d-9", "r-9", 10_000)
	want(t, "the late debit", r, http.StatusConflict, "CONFLICT")
	if d, _ := r.Body["details"].(map[string]any); d["reason"] != "TXN_CANCELLED" {
		t.Errorf("the late debit's reason: %s, want TXN_CANCELLED", r.Raw)
	}
	if b := balance(w, w.Yassine.ID, "cash"); b != 100_000 {
		t.Errorf("cash %d, want 100000 untouched", b)
	}
	wantBalance(t, "the rollback again", s.rollback("rb-1", "d-9"), 100_000)
	if n := w.Count(`SELECT count(*) FROM ledger_txns`); n != 1 { // the scene's own top-up
		t.Errorf("%d ledger transactions, want only the top-up", n)
	}
}

// TestRollbackTwiceOnce: a debit is given back once, whether the aggregator repeats the rollback or sends another;
// the round is cancelled and the give-back counts for the same product.
func TestRollbackTwiceOnce(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 5_000)
	grantBonus(w, w.Yassine, 20_000, 1_000_000) // bonus comes with a grant
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a debit from cash and bonus", s.debit("d-1", "r-1", 10_000), 15_000)
	wantBalance(t, "its rollback", s.rollback("rb-1", "d-1"), 25_000)
	wantBalance(t, "the rollback again", s.rollback("rb-1", "d-1"), 25_000)
	wantBalance(t, "another rollback of the same debit", s.rollback("rb-2", "d-1"), 25_000)
	if c, b := balance(w, w.Yassine.ID, "cash"), balance(w, w.Yassine.ID, "bonus"); c != 5_000 || b != 20_000 {
		t.Errorf("after the rollback: cash %d, bonus %d; want each back where it came from (5000, 20000)", c, b)
	}
	if n := w.Count(`SELECT count(*) FROM ledger_txns WHERE kind = 'win' AND meta->>'product' = 'casino' AND ref LIKE 'GR-%'`); n != 1 {
		t.Errorf("%d give-backs posted (kind win, product casino), want 1", n)
	}
	if n := w.Count(`SELECT count(*) FROM game_rounds WHERE round_id = 'r-1' AND status = 'cancelled' AND stake = 0`); n != 1 {
		t.Error("the round isn't cancelled with no stake")
	}
	give(w, w.Yassine, "cash", 10_000)
	s.debit("d-2", "r-2", 10_000)
	s.credit("c-2", "r-2", 0)
	r := s.rollback("rb-3", "d-2")
	want(t, "a rollback of a settled round's debit", r, http.StatusConflict, "CONFLICT")
	if c := balance(w, w.Yassine.ID, "cash"); c != 5_000 {
		t.Errorf("cash %d after a refused rollback, want 5000", c)
	}
}

// TestCreditIdempotent: a credit pays once however often it comes, into a round the player has; a credit for a round
// the player never staked in is refused; a credit of 0 closes a lost round.
func TestCreditIdempotent(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "crash-kennel")
	s.debit("d-1", "r-1", 10_000)
	wantBalance(t, "the credit", s.credit("c-1", "r-1", 25_000), 115_000)
	wantBalance(t, "the credit again", s.credit("c-1", "r-1", 25_000), 115_000)
	if b := balance(w, w.Yassine.ID, "cash"); b != 115_000 {
		t.Errorf("cash %d, want 115000 (paid once)", b)
	}
	want(t, "a credit for an unknown round", s.credit("c-9", "r-9", 5_000), http.StatusNotFound, "NOT_FOUND")
	nour := sit(w, w.Nour, "crash-kennel")
	want(t, "a credit into another player's round", nour.credit("c-8", "r-1", 5_000), http.StatusNotFound, "NOT_FOUND")
	elsewhere := sit(w, w.Yassine, "mega-bone")
	want(t, "a credit into the round of another game", elsewhere.credit("c-7", "r-1", 5_000), http.StatusNotFound, "NOT_FOUND")
	s.debit("d-2", "r-2", 5_000)
	wantBalance(t, "a credit of 0", s.credit("c-2", "r-2", 0), 110_000)
	if n := w.Count(`SELECT count(*) FROM game_rounds WHERE status = 'settled' AND ((round_id = 'r-1' AND stake = 10000 AND win = 25000)
		OR (round_id = 'r-2' AND stake = 5000 AND win = 0))`); n != 2 {
		t.Error("the rounds don't hold their stakes and wins")
	}
	if n := w.Count(`SELECT count(*) FROM ledger_txns WHERE kind = 'win'`); n != 1 {
		t.Errorf("%d wins posted, want 1 (a credit of 0 moves nothing)", n)
	}
	wantBalance(t, "the balance", w.Hook(casino.Callback{Op: casino.OpBalance, Token: s.token, GameID: s.gameID}), 110_000)
}

// TestCasinoCreditRepaysDebtFirst: a win repays what the player owes before it reaches their cash (spec §5.12).
func TestCasinoCreditRepaysDebtFirst(t *testing.T) {
	w := casinotest.NewWorld(t)
	post(w, walletID(w, w.Yassine.ID, "debt"), walletID(w, 0, "house"), 5_000) // Yassine owes 5.000
	give(w, w.Yassine, "cash", 10_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	s.debit("d-1", "r-1", 10_000)
	wantBalance(t, "a win of 8.000", s.credit("c-1", "r-1", 8_000), 3_000)
	if c, d := balance(w, w.Yassine.ID, "cash"), balance(w, w.Yassine.ID, "debt"); c != 3_000 || d != 0 {
		t.Errorf("cash %d, debt %d; want 3000, 0", c, d)
	}
}

// TestDebitUsesCashThenBonus: a stake takes cash first, then bonus, and is refused when both fall short.
func TestDebitUsesCashThenBonus(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 5_000)
	give(w, w.Yassine, "bonus", 20_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a debit of 10.000", s.debit("d-1", "r-1", 10_000), 15_000)
	if c, b := balance(w, w.Yassine.ID, "cash"), balance(w, w.Yassine.ID, "bonus"); c != 0 || b != 15_000 {
		t.Errorf("cash %d, bonus %d; want 0, 15000", c, b)
	}
	r := s.debit("d-2", "r-2", 15_001)
	want(t, "a debit past cash and bonus", r, http.StatusConflict, "INSUFFICIENT_FUNDS")
	if d, _ := r.Body["details"].(map[string]any); d["wallet"] != "cash" {
		t.Errorf("details: %s, want wallet cash", r.Raw)
	}
	if n := w.Count(`SELECT count(*) FROM casino_wallet_txns WHERE provider_txn_id = 'd-2'`); n != 0 {
		t.Error("a refused debit was stored: a retry after a top-up would be refused for ever")
	}
}

// TestDebitRefusedOnLossLimit: a debit past the loss limit, on a break begun after the launch, or after the game
// session ended, is refused; credits for the open round are still paid.
func TestDebitRefusedOnLossLimit(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	w.Exec(`INSERT INTO safer_settings (player_id, loss_limit_period, loss_limit) VALUES ($1, 'day', 20000)`, w.Yassine.ID)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a debit within the limit", s.debit("d-1", "r-1", 15_000), 85_000)
	r := s.debit("d-2", "r-2", 10_000)
	want(t, "a debit past the limit", r, http.StatusConflict, "LIMIT_REACHED")
	if d, _ := r.Body["details"].(map[string]any); d["limit"] != "LOSS_LIMIT" || casinotest.Num(d["remainingMillimes"]) != 5_000 {
		t.Errorf("details: %s, want LOSS_LIMIT with 5000 left", r.Raw)
	}
	w.Exec(`UPDATE safer_settings SET break_until = $2 WHERE player_id = $1`, w.Yassine.ID, w.Clock.Now().Add(24*time.Hour))
	want(t, "a debit on a break begun after the launch", s.debit("d-3", "r-3", 1_000), http.StatusForbidden, "ON_BREAK")
	wantBalance(t, "a win for the round played before the break", s.credit("c-1", "r-1", 2_000), 87_000)

	n := sit(w, w.Nour, "bulldog-bonanza")
	give(w, w.Nour, "cash", 50_000)
	n.debit("d-4", "r-4", 1_000)
	w.Clock.Add(12*time.Hour + time.Second)
	want(t, "a debit after the session's 12 hours", n.debit("d-5", "r-5", 1_000), http.StatusUnauthorized, "UNAUTHENTICATED")
	wantBalance(t, "a debit taken in time, retried after the 12 hours", n.debit("d-4", "r-4", 1_000), 49_000)
	wantBalance(t, "a win for a round begun before", n.credit("c-4", "r-4", 3_000), 52_000)
	other := table{w: w, token: n.token, gameID: "fake-mega-bone"}
	want(t, "a debit on another game", other.debit("d-6", "r-6", 1_000), http.StatusUnauthorized, "UNAUTHENTICATED")
	never := table{w: w, token: w.Launch(w.As(w.Nour), "mega-bone"), gameID: "fake-mega-bone"}
	want(t, "a debit with a token never authenticated", never.debit("d-7", "r-7", 1_000), http.StatusUnauthorized, "UNAUTHENTICATED")
}

// TestProductsForCashback: every casino stake, win and give-back says its product (cashback counts only enabled
// products): live tables are liveCasino, the rest casino.
func TestProductsForCashback(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 500_000)
	for slug, product := range map[string]string{"bulldog-bonanza": "casino", "blackjack-vip": "liveCasino"} {
		s := sit(w, w.Yassine, slug)
		s.debit("d-"+slug, "r-"+slug, 60_000)
		s.credit("c-"+slug, "r-"+slug, 1_000)
		s.debit("d2-"+slug, "r2-"+slug, 60_000)
		s.rollback("rb-"+slug, "d2-"+slug)
		if n := w.Count(`SELECT count(*) FROM ledger_txns WHERE meta->>'product' = $1 AND meta->>'provider' = 'fake' AND meta->>'game' = $2`, product, slug); n != 4 {
			t.Errorf("%s: %d postings say product %s, want 4", slug, n, product)
		}
	}
}

// TestBadSignature401: a callback whose signature doesn't verify moves nothing.
func TestBadSignature401(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	agg := w.Agg // the wallet verifies with agg's key; the world now signs with another
	w.Agg = &fake.Fake{Secret: []byte("not-the-aggregator-key-32-bytes!"), Now: w.Clock.Now}
	r := s.debit("d-1", "r-1", 10_000)
	w.Agg = agg
	want(t, "a debit signed with another key", r, http.StatusUnauthorized, "UNAUTHENTICATED")
	if b := balance(w, w.Yassine.ID, "cash"); b != 100_000 {
		t.Errorf("cash %d, want 100000", b)
	}
	want(t, "a debit to another aggregator's path", w.Hook(casino.Callback{Op: casino.OpDebit}), http.StatusBadRequest, "VALIDATION")
}

// TestStaleTimestamp401: a callback signed more than 60 s ago (a replay) moves nothing.
func TestStaleTimestamp401(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	w.Agg.Now = func() time.Time { return w.Clock.Now().Add(61 * time.Second) } // the wallet's clock is the fake's
	r := s.debit("d-1", "r-1", 10_000)
	want(t, "a debit signed 61 s ago", r, http.StatusUnauthorized, "UNAUTHENTICATED")
	if b := balance(w, w.Yassine.ID, "cash"); b != 100_000 {
		t.Errorf("cash %d, want 100000", b)
	}
}

// TestConcurrentDebitsSamePlayer is Review Focus #1: 20 debits of 10.000 at once on 100.000 — exactly 10 succeed and
// the balance ends at 0, never below.
func TestConcurrentDebitsSamePlayer(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	statuses := make([]int, 20)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() { statuses[i] = s.debit(fmt.Sprintf("d-%d", i), fmt.Sprintf("r-%d", i), 10_000).Status })
	}
	wg.Wait()
	ok, short := 0, 0
	for _, st := range statuses {
		switch st {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			short++
		}
	}
	if ok != 10 || short != 10 || balance(w, w.Yassine.ID, "cash") != 0 {
		t.Errorf("%d succeeded, %d refused, cash %d; want 10, 10, 0", ok, short, balance(w, w.Yassine.ID, "cash"))
	}
}

// TestMixedCallsNoDeadlock: debits, credits and rollbacks for one player at once (autoplay sends the next round's debit
// while the last one's credit is still coming) all answer, none waiting on a deadlock, and the books add up. The lock
// order that rules a deadlock out is TestWalletCallsLockThePlayerFirst's: here the timing rarely lines up to show one.
func TestMixedCallsNoDeadlock(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 1_000_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	var mu sync.Mutex
	var slow []string
	call := func(what string, f func() casinotest.HookReply) {
		start := time.Now()
		r := f()
		if took := time.Since(start); r.Status != http.StatusOK || took >= time.Second {
			mu.Lock()
			slow = append(slow, fmt.Sprintf("%s: %d in %v", what, r.Status, took))
			mu.Unlock()
		}
	}
	// Open the pool's connections first: a new one takes about a second on Docker Desktop, like a deadlock.
	var warm sync.WaitGroup
	for range 3 {
		warm.Go(func() { w.Hook(casino.Callback{Op: casino.OpBalance, Token: s.token, GameID: s.gameID}) })
	}
	warm.Wait()
	// A few calls at a time, so waiting for the player's turn stays well under the second a deadlock costs
	// (deadlock_timeout); forty rounds of it, so a debit lands between a credit's or a rollback's locks.
	for i := range 40 {
		var wg sync.WaitGroup
		wg.Go(func() {
			call("debit", func() casinotest.HookReply { return s.debit(fmt.Sprintf("a-%d", i), fmt.Sprintf("ra-%d", i), 1_000) })
			call("credit", func() casinotest.HookReply { return s.credit(fmt.Sprintf("ac-%d", i), fmt.Sprintf("ra-%d", i), 500) })
		})
		wg.Go(func() {
			call("debit", func() casinotest.HookReply { return s.debit(fmt.Sprintf("b-%d", i), fmt.Sprintf("rb-%d", i), 1_000) })
			call("rollback", func() casinotest.HookReply { return s.rollback(fmt.Sprintf("bx-%d", i), fmt.Sprintf("b-%d", i)) })
		})
		wg.Wait()
	}
	if len(slow) > 0 {
		t.Errorf("calls that failed or took a second or more (a deadlock): %v", slow)
	}
	if b := balance(w, w.Yassine.ID, "cash"); b != 1_000_000-40*500 {
		t.Errorf("cash %d, want %d", b, 1_000_000-40*500)
	}
}

// TestWalletLatencyBudget: single debits answer within the p99 budget of 100 ms (spec §5.13), measured end to end
// through the hooks host.
func TestWalletLatencyBudget(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 1_000_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	took := make([]time.Duration, 200)
	for i := range took {
		start := time.Now()
		if r := s.debit(fmt.Sprintf("d-%d", i), fmt.Sprintf("r-%d", i), 1_000); r.Status != http.StatusOK {
			t.Fatalf("debit %d: %d %s", i, r.Status, r.Raw)
		}
		took[i] = time.Since(start)
	}
	slices.Sort(took)
	if p99 := took[len(took)*99/100-1]; p99 >= 100*time.Millisecond {
		t.Errorf("p99 %v, want under 100 ms", p99)
	}
}

// TestWalletCallsLockThePlayerFirst: a debit, a credit and a rollback for one player each wait for the player's lock
// before they lock any wallet. A debit locks cash and bonus before the house, a credit or a rollback the house before
// cash; without the player's lock first, two of them for the same player can deadlock.
func TestWalletCallsLockThePlayerFirst(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	s.debit("d-0", "r-0", 1_000)
	s.debit("d-2", "r-2", 1_000)
	ctx := context.Background()
	hold, err := w.Super.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err = hold.Exec(ctx, `SELECT 1 FROM players WHERE account_id = $1 FOR UPDATE`, w.Yassine.ID); err != nil {
		t.Fatal(err)
	}
	replies := make([]casinotest.HookReply, 3)
	var wg sync.WaitGroup
	wg.Go(func() { replies[0] = s.debit("d-1", "r-1", 1_000) })
	wg.Go(func() { replies[1] = s.credit("c-0", "r-0", 2_000) })
	wg.Go(func() { replies[2] = s.rollback("rb-2", "d-2") })
	deadline := time.Now().Add(3 * time.Second) // under the pool's 5 s statement_timeout, which would end their wait
	for {
		var waiting int
		if err = w.Super.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d calls wait for the player's lock, want all 3", waiting)
		}
		time.Sleep(20 * time.Millisecond)
	}
	wallets := []int64{walletID(w, 0, "house"), walletID(w, w.Yassine.ID, "cash"), walletID(w, w.Yassine.ID, "bonus"), walletID(w, w.Yassine.ID, "debt")}
	probe, err := w.Super.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := probe.Exec(ctx, `SELECT 1 FROM wallets WHERE id = ANY ($1) FOR UPDATE NOWAIT`, wallets); err != nil {
		t.Errorf("a call waiting for the player's lock already holds a wallet: %v", err)
	}
	_ = probe.Rollback(ctx)
	_ = hold.Rollback(ctx)
	wg.Wait()
	for i, r := range replies {
		if r.Status != http.StatusOK {
			t.Errorf("call %d after the lock: %d %s", i, r.Status, r.Raw)
		}
	}
}

// TestDevGamePage: outside production the fake aggregator's game page (where a launch sends the player) plays rounds
// through the wallet: it authenticates the launch, shows the balance, and a round won or lost moves the money; a
// demo launch plays the same page on the play money.
func TestDevGamePage(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	yassine := w.As(w.Yassine)
	r := yassine.Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", map[string]any{"mode": "real", "language": "en"}, "")
	page, _ := r.Body["url"].(string)
	got := yassine.Do(http.MethodGet, page, nil, "")
	if got.Status != http.StatusOK || !strings.Contains(got.Raw, "Bulldog Bonanza") || !strings.Contains(got.Raw, "10.000") {
		t.Fatalf("GET %s: %d %s", page, got.Status, got.Raw)
	}
	if got := yassine.Do(http.MethodGet, page, nil, ""); got.Status != http.StatusOK || !strings.Contains(got.Raw, "10.000") {
		t.Errorf("the page again (authenticated already): %d %s", got.Status, got.Raw)
	}
	parsed, _ := url.Parse(page)
	token := parsed.Query().Get("token")
	play := func(outcome string) int {
		query := url.Values{"token": {token}, "outcome": {outcome}}
		req, _ := http.NewRequest(http.MethodPost, w.Srv.URL+"/api/dev/games/fake-bulldog-bonanza?"+query.Encode(), nil)
		req.Host = "localhost"
		req.Header.Set("Origin", "http://localhost")
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(req) //nolint:gosec // the test's own server
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if st := play("win"); st != http.StatusSeeOther || balance(w, w.Yassine.ID, "cash") != 11_000 {
		t.Errorf("a round won: %d, cash %d; want 303, 11000", st, balance(w, w.Yassine.ID, "cash"))
	}
	if st := play("lose"); st != http.StatusSeeOther || balance(w, w.Yassine.ID, "cash") != 10_000 {
		t.Errorf("a round lost: %d, cash %d; want 303, 10000", st, balance(w, w.Yassine.ID, "cash"))
	}
	if st := play("cheat"); st != http.StatusBadRequest {
		t.Errorf("an unknown outcome: %d, want 400", st)
	}
	if n := w.Count(`SELECT count(*) FROM game_rounds WHERE status = 'settled' AND player_id = $1`, w.Yassine.ID); n != 2 {
		t.Errorf("%d rounds settled, want 2", n)
	}
	// A demo launch is real mode at the fake: its page plays on the play money, and the cash doesn't move.
	r = yassine.Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", map[string]any{"mode": "demo", "language": "en"}, "")
	page, _ = r.Body["url"].(string)
	if got := yassine.Do(http.MethodGet, page, nil, ""); got.Status != http.StatusOK || !strings.Contains(got.Raw, "100.000") || !strings.Contains(got.Raw, "and win") {
		t.Errorf("the demo page: %d %s, want the play money and the buttons", got.Status, got.Raw)
	}
	parsed, _ = url.Parse(page)
	token = parsed.Query().Get("token")
	if st := play("win"); st != http.StatusSeeOther || balance(w, w.Yassine.ID, "cash") != 10_000 {
		t.Errorf("a demo round won: %d, cash %d; want 303, cash unchanged at 10000", st, balance(w, w.Yassine.ID, "cash"))
	}
	if got := yassine.Do(http.MethodGet, page, nil, ""); !strings.Contains(got.Raw, "101.000") {
		t.Errorf("the demo page after a win: %s, want 101.000", got.Raw)
	}
	if expired := w.Anon().Do(http.MethodGet, "/api/dev/games/fake-bulldog-bonanza?mode=real&token=never-issued", nil, ""); expired.Status != http.StatusUnauthorized {
		t.Errorf("a token that names no session: %d, want 401", expired.Status)
	}
}

// TestRollbackWithoutSession: a rollback whose token names no session (the aggregator's session gone, or a token it
// mixed up) still cancels: a debit not seen yet is refused when it comes, a known debit is given back to its player.
func TestRollbackWithoutSession(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	lost := table{w: w, token: "no-such-session", gameID: s.gameID}
	wantBalance(t, "a rollback first, no session", lost.rollback("rb-1", "d-1"), 0)
	want(t, "its debit after", s.debit("d-1", "r-1", 10_000), http.StatusConflict, "CONFLICT")
	wantBalance(t, "a debit", s.debit("d-2", "r-2", 10_000), 90_000)
	wantBalance(t, "its rollback, no session", lost.rollback("rb-2", "d-2"), 100_000)
	if b := balance(w, w.Yassine.ID, "cash"); b != 100_000 {
		t.Errorf("cash %d, want 100000", b)
	}
}
