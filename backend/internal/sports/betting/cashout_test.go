//go:build integration

package betting_test

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/sports/feed"
	"soussabet/backend/internal/sports/settlement"
)

type myBet struct {
	Ref, Mode, Status       string
	StakeMillimes           int64
	PotentialReturnMillimes int64
	PaidMillimes            int64
	CashOutMillimes         *int64
	SettledAt               *time.Time
	Selections              []struct {
		OutcomeID, OddsCenti, PriceVersion int64
		Name, Result                       string
		Market                             struct {
			ID               int64
			Type, Specifiers string
		}
		Event struct {
			ID                        int64
			Sport, Home, Away, Status string
		}
	}
}

// myBets is GET /api/bets?<query>, checked against the contract: the bets and the next page's cursor.
func myBets(t *testing.T, b *authtest.Browser, doc *openapi3.T, query string) ([]myBet, string) {
	t.Helper()
	r := b.Do("GET", "/api/bets"+query, nil, "")
	want(t, "GET /api/bets"+query, r, 200, "")
	authtest.Check(t, doc, "GET", "/bets", r)
	var out struct {
		Bets       []myBet
		NextCursor string
	}
	if err := json.Unmarshal([]byte(r.Raw), &out); err != nil {
		t.Fatal(err)
	}
	return out.Bets, out.NextCursor
}

func place(t *testing.T, b *authtest.Browser, s slip) string {
	t.Helper()
	r := b.Do("POST", "/api/bets", s, key())
	want(t, "the bet", r, 201, "")
	return bets(t, r)[0].Ref
}

func cashOut(b *authtest.Browser, ref string, expected int64, k string) authtest.Reply {
	return b.Do("POST", "/api/bets/"+ref+"/cash-out", map[string]int64{"expectedMillimes": expected}, k)
}

func (w *world) margin(bp int) { w.betting(settings.Betting{CashOutMarginBP: &bp}) }

func (w *world) betStatus(ref string) (status string, paid int64) {
	w.t.Helper()
	if err := w.super.QueryRow(context.Background(), `SELECT status, paid FROM bets WHERE ref = $1`, ref).Scan(&status, &paid); err != nil {
		w.t.Fatal(err)
	}
	return status, paid
}

func TestCashOutValueChanged409(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	w.margin(500)
	b := w.as(w.yassine)
	doc := authtest.Contract(t, "../../../api/openapi.yaml")
	ref := place(t, b, multiple(20_000, pick{w.f2Home, 172, 1}, pick{w.f3Home, 250, 1}))

	list, _ := myBets(t, b, doc, "?status=open")
	if len(list) != 1 || list[0].CashOutMillimes == nil || *list[0].CashOutMillimes != 19_000 {
		t.Fatalf("open bets %+v, want the double offering 19.000 (20.000 less 5%%)", list)
	}
	// f2 home shortens: 20000 × 172·250 ÷ 160·250 × 9500 ÷ 10000 = 20425.
	w.prices.set(w.f2Home, 160, 2, true)
	r := cashOut(b, ref, 19_000, key())
	want(t, "the value the player saw has moved", r, 409, "PRICE_CHANGED")
	authtest.Check(t, doc, "POST", "/bets/{ref}/cash-out", r)
	var moved struct {
		Details struct{ CashOutMillimes int64 }
	}
	if err := json.Unmarshal([]byte(r.Raw), &moved); err != nil || moved.Details.CashOutMillimes != 20_425 {
		t.Errorf("details.cashOutMillimes from %s, want 20.425", r.Raw)
	}
	if s, _ := w.betStatus(ref); s != "open" || w.balance(w.yassine.ID, "cash") != 80_000 {
		t.Errorf("bet %s, cash %d after a refused cash-out, want open and 80.000", s, w.balance(w.yassine.ID, "cash"))
	}
	if list, _ = myBets(t, b, doc, "?status=open"); *list[0].CashOutMillimes != 20_425 {
		t.Errorf("the list offers %d, want the new 20.425", *list[0].CashOutMillimes)
	}
	r = cashOut(b, ref, 20_425, key())
	want(t, "the new value", r, 200, "")
	authtest.Check(t, doc, "POST", "/bets/{ref}/cash-out", r)
}

func TestCashOutUnavailableWhenSuspended(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	doc := authtest.Contract(t, "../../../api/openapi.yaml")
	ref := place(t, b, single(10_000, pick{w.f2Home, 172, 1}))
	offer := func(what string, wantOffer bool) {
		t.Helper()
		list, _ := myBets(t, b, doc, "?status=open")
		for _, bet := range list {
			if bet.Ref == ref && (bet.CashOutMillimes != nil) != wantOffer {
				t.Errorf("%s: cash-out offered %v, want %v", what, bet.CashOutMillimes != nil, wantOffer)
			}
		}
	}
	offer("an open market, no margin set (fair value)", true)

	w.prices.set(w.f2Home, 172, 1, false) // the feed suspended it: this instance's cache says so
	offer("suspended (cache)", false)
	want(t, "suspended (cache)", cashOut(b, ref, 10_000, key()), 409, "MARKET_SUSPENDED")

	w.prices.set(w.f2Home, 172, 1, true)
	w.exec(`UPDATE markets SET status = 'suspended' WHERE id = $1`, w.f2Market) // stored before this cache heard
	offer("suspended (database)", false)
	want(t, "suspended (database)", cashOut(b, ref, 10_000, key()), 409, "MARKET_SUSPENDED")
	w.exec(`UPDATE markets SET status = 'open' WHERE id = $1`, w.f2Market)

	// A live leg waits the in-play delay (unset: 5 s), then is checked again.
	live := place(t, b, single(10_000, pick{w.f1Home, 145, 1}))
	var waited []time.Duration
	during := func() { w.prices.set(w.f1Home, 145, 1, false) }
	w.svc.Wait = func(_ context.Context, d time.Duration) error { waited = append(waited, d); during(); return nil }
	want(t, "suspended during the delay", cashOut(b, live, 10_000, key()), 409, "MARKET_SUSPENDED")
	if len(waited) != 1 || waited[0] != 5*time.Second {
		t.Errorf("waited %v, want 5s once", waited)
	}
	waited, during = nil, func() {}
	w.exec(`UPDATE events SET status = 'finished', score_home = 0, score_away = 0 WHERE id = (SELECT event_id FROM markets WHERE id = $1)`, w.f2Market)
	want(t, "a finished event", cashOut(b, ref, 10_000, key()), 409, "MARKET_SUSPENDED")
	if len(waited) != 0 {
		t.Errorf("a pre-match bet waited %v", waited)
	}
	if c := w.balance(w.yassine.ID, "cash"); c != 80_000 {
		t.Errorf("cash %d, want 80.000 (nothing cashed out)", c)
	}
}

func TestCashOutOnce(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	ref := place(t, b, single(10_000, pick{w.f2Home, 172, 1}))

	k := key()
	first := cashOut(b, ref, 10_000, k)
	want(t, "the cash-out", first, 200, "")
	again := cashOut(b, ref, 10_000, k)
	if again.Status != 200 || again.Raw != first.Raw {
		t.Errorf("retry: %d %s, want the first answer %s", again.Status, again.Raw, first.Raw)
	}
	if s, paid := w.betStatus(ref); s != "cashed_out" || paid != 10_000 || w.balance(w.yassine.ID, "cash") != 100_000 {
		t.Errorf("bet %s paid %d, cash %d, want cashed_out, 10.000 and 100.000", s, paid, w.balance(w.yassine.ID, "cash"))
	}
	if n := w.count(`SELECT count(*) FROM bets WHERE ref = $1 AND settled_at IS NOT NULL`, ref); n != 1 {
		t.Error("a cashed-out bet has no settled_at")
	}
	if n := w.count(`SELECT count(*) FROM ledger_txns WHERE kind = 'win' AND meta->>'product' = 'sports' AND meta->>'bet' = $1`, ref); n != 1 {
		t.Errorf("%d sports win postings for the bet, want 1", n)
	}
	want(t, "cashed out again (another key)", cashOut(b, ref, 10_000, key()), 409, "BET_SETTLED")

	// The market's result comes later: settlement leaves the bet alone.
	if err := settlement.Apply(context.Background(), w.pool, "fake", feed.Result{MarketID: "f2/1x2",
		Outcomes: map[string]feed.Outcome{"1": feed.Won}, Version: 1}); err != nil {
		t.Fatal(err)
	}
	if s, paid := w.betStatus(ref); s != "cashed_out" || paid != 10_000 || w.balance(w.yassine.ID, "cash") != 100_000 {
		t.Errorf("after the result: bet %s paid %d, cash %d, want it untouched", s, paid, w.balance(w.yassine.ID, "cash"))
	}

	// Two cash-outs at once: one is paid.
	ref = place(t, b, single(10_000, pick{w.f3Home, 250, 1}))
	replies := make([]authtest.Reply, 2)
	var wg sync.WaitGroup
	for i := range replies {
		wg.Go(func() { replies[i] = cashOut(b, ref, 10_000, key()) })
	}
	wg.Wait()
	if _, paid := w.betStatus(ref); paid != 10_000 || w.balance(w.yassine.ID, "cash") != 100_000 {
		t.Errorf("two cash-outs at once paid %d, cash %d, want 10.000 once", paid, w.balance(w.yassine.ID, "cash"))
	}
	for _, r := range replies {
		if r.Status != 200 && r.Code() != "BET_SETTLED" {
			t.Errorf("a copy: %d %s", r.Status, r.Raw)
		}
	}

	// Another player's bet isn't there for them.
	var other accounts.Account
	if err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		other, err = accounts.Create(context.Background(), tx, accounts.CreateInput{ParentID: *w.yassine.ParentID,
			Role: accounts.Player, DisplayName: "Amira Ben Salah", CreatedBy: *w.yassine.ParentID})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	mine := place(t, b, single(10_000, pick{w.f3Home, 250, 1}))
	want(t, "someone else's bet", cashOut(w.as(other), mine, 10_000, key()), 404, "NOT_FOUND")
}

func TestMyBetsOpenAndSettled(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 1_000_000)
	b := w.as(w.yassine)
	doc := authtest.Contract(t, "../../../api/openapi.yaml")
	lost := place(t, b, single(10_000, pick{w.f2Home, 172, 1}))
	open := place(t, b, multiple(10_000, pick{w.f1Home, 145, 1}, pick{w.f3Home, 250, 1}))
	if err := settlement.Apply(context.Background(), w.pool, "fake", feed.Result{MarketID: "f2/1x2",
		Outcomes: map[string]feed.Outcome{"1": feed.Lost}, Version: 1}); err != nil {
		t.Fatal(err)
	}

	list, next := myBets(t, b, doc, "?status=open")
	if len(list) != 1 || list[0].Ref != open || next != "" {
		t.Fatalf("open bets %+v (next %q), want only %s", list, next, open)
	}
	got := list[0]
	if got.Mode != "multiple" || got.Status != "open" || got.PotentialReturnMillimes != 36_250 || len(got.Selections) != 2 {
		t.Errorf("the open multiple: %+v", got)
	}
	leg := got.Selections[0]
	if leg.OutcomeID != w.f1Home || leg.OddsCenti != 145 || leg.Name != "1" || leg.Market.Type != "1x2" ||
		leg.Event.Sport != "football" || leg.Event.Home != "Home" || leg.Event.Status != "live" || leg.Result != "" {
		t.Errorf("its first leg: %+v", leg)
	}

	list, _ = myBets(t, b, doc, "?status=settled")
	if len(list) != 1 || list[0].Ref != lost || list[0].Status != "lost" || list[0].PaidMillimes != 0 ||
		list[0].SettledAt == nil || list[0].CashOutMillimes != nil || list[0].Selections[0].Result != "lost" {
		t.Errorf("settled bets %+v, want %s lost", list, lost)
	}
	if list, _ = myBets(t, b, doc, ""); len(list) != 2 || list[0].Ref != open {
		t.Errorf("all bets %+v, want both, newest first", list)
	}
	want(t, "an unknown status", b.Do("GET", "/api/bets?status=won", nil, ""), 400, "VALIDATION")

	// Pages of 20, newest first.
	for range 20 {
		place(t, b, single(1_000, pick{w.f3Home, 250, 1}))
	}
	first, next := myBets(t, b, doc, "")
	if len(first) != 20 || next == "" {
		t.Fatalf("first page: %d bets, next %q", len(first), next)
	}
	rest, last := myBets(t, b, doc, "?cursor="+next)
	if len(rest) != 2 || last != "" || rest[1].Ref != lost {
		t.Errorf("second page: %d bets, next %q, want the 2 oldest", len(rest), last)
	}
	want(t, "a bad cursor", b.Do("GET", "/api/bets?cursor=x", nil, ""), 400, "VALIDATION")
}

// A cash-out takes its bet's markets, then the player's row, then the bet, before any wallet: the order bets and
// settlement keep, so neither can deadlock with it.
func TestCashOutLocksMarketsThenThePlayer(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	ref := place(t, b, single(10_000, pick{w.f2Home, 172, 1}))
	ctx := context.Background()
	hold, err := w.super.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err = hold.Exec(ctx, `SELECT 1 FROM players WHERE account_id = $1 FOR UPDATE`, w.yassine.ID); err != nil {
		t.Fatal(err)
	}
	var reply authtest.Reply
	var wg sync.WaitGroup
	wg.Go(func() { reply = cashOut(b, ref, 10_000, key()) })
	deadline := time.Now().Add(3 * time.Second) // under the pool's 5 s statement_timeout
	for w.count(`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("the cash-out never waited for the player's lock")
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
	wallets := []int64{w.walletID(0, "house"), w.walletID(w.yassine.ID, "cash"), w.walletID(w.yassine.ID, "debt")}
	if err := probe(`SELECT 1 FROM wallets WHERE id = ANY ($1) FOR UPDATE NOWAIT`, wallets); err != nil {
		t.Errorf("a cash-out waiting for the player's lock already holds a wallet: %v", err)
	}
	if err := probe(`SELECT 1 FROM bets WHERE ref = $1 FOR UPDATE NOWAIT`, ref); err != nil {
		t.Errorf("a cash-out waiting for the player's lock already holds the bet: %v", err)
	}
	if err := probe(`SELECT 1 FROM markets WHERE id = $1 FOR UPDATE NOWAIT`, w.f2Market); err == nil {
		t.Error("a cash-out waiting for the player's lock doesn't hold its bet's market")
	}
	_ = hold.Rollback(ctx)
	wg.Wait()
	want(t, "the cash-out once the lock is free", reply, 200, "")
}

// Placing and cashing out a bet tell the player's streams (realtime's "bet" event on bets:<player>) once committed.
func TestBetEventsSent(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	ctx := context.Background()
	conn, err := w.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err = conn.Exec(ctx, `LISTEN realtime`); err != nil {
		t.Fatal(err)
	}
	ref := place(t, b, single(10_000, pick{w.f2Home, 172, 1}))
	want(t, "the cash-out", cashOut(b, ref, 10_000, key()), 200, "")
	want(t, "a refused one", cashOut(b, ref, 10_000, key()), 409, "BET_SETTLED")
	var got []string
	for {
		wait, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		n, err := conn.Conn().WaitForNotification(wait)
		cancel()
		if err != nil {
			break
		}
		var e struct {
			T, E string
			D    json.RawMessage
		}
		if err := json.Unmarshal([]byte(n.Payload), &e); err != nil {
			t.Fatal(err)
		}
		if e.E == "bet" {
			got = append(got, e.T+" "+string(e.D))
		}
	}
	topic := "bets:" + strconv.FormatInt(w.yassine.ID, 10)
	wantEvents := []string{topic + ` {"ref":"` + ref + `","status":"open"}`, topic + ` {"ref":"` + ref + `","status":"cashed_out"}`}
	if len(got) != 2 || got[0] != wantEvents[0] || got[1] != wantEvents[1] {
		t.Errorf("bet events %q, want %q", got, wantEvents)
	}
}
