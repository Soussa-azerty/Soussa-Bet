//go:build integration

package betting_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/sports/betting"
)

type quote struct {
	odds    money.OddsCenti
	version int64
	open    bool
}

// quotes stands in for prices.Cache.
type quotes struct {
	mu sync.Mutex
	m  map[int64]quote
}

func (q *quotes) Get(outcome int64) (money.OddsCenti, int64, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	p := q.m[outcome]
	return p.odds, p.version, p.open
}

func (q *quotes) set(outcome int64, odds money.OddsCenti, version int64, open bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.m[outcome] = quote{odds, version, open}
}

// world: a player (Yassine) under one counter; f1 is live (1x2 home 1.45, draw 3.90, away 7.25; over 2.5 at
// 2.10), f2 and f3 not started (home 1.72 and 2.50). Every price is version 1 and open.
type world struct {
	t                *testing.T
	super, pool      *pgxpool.Pool
	owner, yassine   accounts.Account
	prices           *quotes
	svc              *betting.Service
	srv              *httptest.Server
	f1Market         int64
	f1Home, f1Draw   int64
	f1Over, f2Home   int64
	f3Home, f2Market int64
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	w := &world{t: t, super: dbtest.New(t), prices: &quotes{m: map[int64]quote{}}}
	w.pool = dbtest.AsApp(t, w.super)
	err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		mk := func(dst *accounts.Account, parent accounts.Account, role accounts.Role, name string) {
			if err == nil {
				*dst, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: role, DisplayName: name, CreatedBy: parent.ID})
			}
		}
		var sa, admin accounts.Account
		mk(&w.owner, accounts.Account{}, accounts.Owner, "Owner")
		mk(&sa, w.owner, accounts.SuperAdmin, "Tunis North")
		mk(&admin, sa, accounts.Admin, "Ariana Soghra")
		mk(&w.yassine, admin, accounts.Player, "Yassine Mansouri")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := w.super.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	w.exec(`INSERT INTO sports (key) VALUES ('football')`)
	comp := id(`INSERT INTO competitions (provider, provider_id, sport, name) VALUES ('fake', 'tn-l1', 'football', 'Ligue 1') RETURNING id`)
	event := func(pid, status string) int64 {
		var score any
		start := time.Now()
		if status != "not_started" {
			score = 0
		} else {
			start = start.Add(time.Hour) // not kicked off yet: past its start time, a pre-match event takes no bets
		}
		return id(`INSERT INTO events (provider, provider_id, competition_id, home, away, start_time, status, score_home, score_away)
			VALUES ('fake', $1, $2, 'Home', 'Away', $5, $3, $4, $4) RETURNING id`, pid, comp, status, score, start)
	}
	market := func(event int64, pid string) int64 {
		return id(`INSERT INTO markets (provider, provider_id, event_id, type, status) VALUES ('fake', $1, $2, '1x2', 'open') RETURNING id`, pid, event)
	}
	outcome := func(market int64, pid string, odds money.OddsCenti) int64 {
		o := id(`INSERT INTO outcomes (market_id, provider_id, name) VALUES ($1, $2, $2) RETURNING id`, market, pid)
		w.prices.set(o, odds, 1, true)
		return o
	}
	f1, f2, f3 := event("f1", "live"), event("f2", "not_started"), event("f3", "not_started")
	w.f1Market = market(f1, "f1/1x2")
	w.f1Home, w.f1Draw = outcome(w.f1Market, "1", 145), outcome(w.f1Market, "X", 390)
	outcome(w.f1Market, "2", 725)
	w.f1Over = outcome(market(f1, "f1/total"), "over", 210)
	w.f2Market = market(f2, "f2/1x2")
	w.f2Home = outcome(w.f2Market, "1", 172)
	w.f3Home = outcome(market(f3, "f3/1x2"), "1", 250)

	w.svc = &betting.Service{Pool: w.pool, Prices: w.prices, Now: time.Now,
		Wait: func(context.Context, time.Duration) error { return nil }}
	auth := &auth.Service{Pool: w.pool, PlayerHost: "localhost"}
	mux := http.NewServeMux()
	w.svc.Routes(mux)
	api := auth.Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	w.srv = httptest.NewServer(httpx.NewServer(cfg, api, api, http.NewServeMux()).Handler)
	t.Cleanup(w.srv.Close)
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

// betting sets the owner's betting settings.
func (w *world) betting(b settings.Betting) {
	w.t.Helper()
	ctx := context.Background()
	if err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		s, err := settings.Get(ctx, tx)
		if err != nil {
			return err
		}
		s.Betting = b
		_, err = settings.Update(ctx, tx, w.owner.ID, netip.MustParseAddr("196.203.1.14"), s)
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) walletID(account int64, kind string) int64 {
	w.t.Helper()
	return w.count(`SELECT id FROM wallets WHERE kind = $2 AND account_id IS NOT DISTINCT FROM nullif($1, 0)`, account, kind)
}

func (w *world) balance(account int64, kind string) int64 {
	w.t.Helper()
	return w.count(`SELECT balance FROM wallets WHERE id = $1`, w.walletID(account, kind))
}

// give puts amount in the player's wallet of kind (cash or bonus), from the mint.
func (w *world) give(p accounts.Account, kind string, amount money.Millimes) {
	w.t.Helper()
	from, to := w.walletID(0, "mint"), w.walletID(p.ID, kind)
	if err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindTransfer, Prefix: ledger.PrefixTX,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) as(p accounts.Account) *authtest.Browser {
	return authtest.SignIn(w.t, w.pool, w.srv.URL, "localhost", p.ID, "196.203.1.14")
}

type pick struct {
	OutcomeID    int64           `json:"outcomeId"`
	OddsCenti    money.OddsCenti `json:"oddsCenti"`
	PriceVersion int64           `json:"priceVersion"`
}

type slip struct {
	Mode             string         `json:"mode"`
	StakeMillimes    money.Millimes `json:"stakeMillimes"`
	AcceptHigherOdds bool           `json:"acceptHigherOdds"`
	Selections       []pick         `json:"selections"`
}

func single(stake money.Millimes, picks ...pick) slip {
	return slip{Mode: "singles", StakeMillimes: stake, Selections: picks}
}

func multiple(stake money.Millimes, picks ...pick) slip {
	return slip{Mode: "multiple", StakeMillimes: stake, Selections: picks}
}

func key() string { return uuid.New().String() }

func want(t *testing.T, what string, r authtest.Reply, status int, code string) {
	t.Helper()
	if r.Status != status || (code != "" && r.Code() != code) {
		t.Fatalf("%s: %d %s, want %d %s", what, r.Status, r.Raw, status, code)
	}
}

type placed struct {
	Ref, Mode, Status       string
	StakeMillimes           int64
	PotentialReturnMillimes int64
}

// bets are the bets an answer placed; prices, the new prices a PRICE_CHANGED gives.
func bets(t *testing.T, r authtest.Reply) []placed {
	t.Helper()
	var out struct{ Bets []placed }
	if err := json.Unmarshal([]byte(r.Raw), &out); err != nil {
		t.Fatal(err)
	}
	return out.Bets
}

func prices(t *testing.T, r authtest.Reply) []pick {
	t.Helper()
	var out struct{ Details struct{ Prices []pick } }
	if err := json.Unmarshal([]byte(r.Raw), &out); err != nil {
		t.Fatal(err)
	}
	return out.Details.Prices
}

// noStake: nothing was taken and no bet stored.
func (w *world) noStake(t *testing.T, cash int64) {
	t.Helper()
	if got := w.balance(w.yassine.ID, "cash"); got != cash {
		t.Errorf("cash %d, want %d (no stake taken)", got, cash)
	}
	if n := w.count(`SELECT count(*) FROM bets`); n != 0 {
		t.Errorf("%d bets stored, want 0", n)
	}
}

func TestPriceChangedRejected(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	doc := authtest.Contract(t, "../../../api/openapi.yaml")

	w.prices.set(w.f2Home, 160, 2, true) // down from 1.72
	r := b.Do("POST", "/api/bets", single(10_000, pick{w.f2Home, 172, 1}), key())
	want(t, "a lower price", r, 409, "PRICE_CHANGED")
	authtest.Check(t, doc, "POST", "/bets", r)
	if got := prices(t, r); len(got) != 1 || got[0] != (pick{w.f2Home, 160, 2}) {
		t.Errorf("details.prices = %v, want f2 home's new price, 1.60 v2", got)
	}
	w.prices.set(w.f2Home, 180, 3, true) // up, but the player didn't accept higher odds
	want(t, "a higher price, not accepted", b.Do("POST", "/api/bets", single(10_000, pick{w.f2Home, 172, 1}), key()), 409, "PRICE_CHANGED")
	w.noStake(t, 100_000)

	// The same odds at a newer version (ingestion republishes after a reconnect) are what the player saw.
	w.prices.set(w.f2Home, 172, 4, true)
	want(t, "the same odds, a newer version", b.Do("POST", "/api/bets", single(10_000, pick{w.f2Home, 172, 1}), key()), 201, "")
	if v := w.count(`SELECT price_version FROM bet_legs`); v != 4 {
		t.Errorf("leg stored at version %d, want the current 4", v)
	}
}

func TestHigherOddsAcceptedWhenAllowed(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	w.prices.set(w.f2Home, 180, 2, true)
	s := single(10_000, pick{w.f2Home, 172, 1})
	s.AcceptHigherOdds = true
	r := w.as(w.yassine).Do("POST", "/api/bets", s, key())
	want(t, "higher odds accepted", r, 201, "")
	if got := bets(t, r); len(got) != 1 || got[0].PotentialReturnMillimes != 18_000 {
		t.Errorf("bets = %v, want one returning 18.000 at 1.80", got)
	}
	if n := w.count(`SELECT count(*) FROM bet_legs WHERE odds_centi = 180 AND price_version = 2`); n != 1 {
		t.Errorf("%d legs at 1.80 v2, want 1", n)
	}
	// Lower odds are refused even when higher ones are accepted.
	w.prices.set(w.f2Home, 150, 3, true)
	want(t, "lower odds", w.as(w.yassine).Do("POST", "/api/bets", s, key()), 409, "PRICE_CHANGED")
}

func TestSuspendedDuringLiveDelay(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	delay := 7
	w.betting(settings.Betting{LiveDelaySeconds: &delay})
	var waited []time.Duration
	during := func() {}
	w.svc.Wait = func(_ context.Context, d time.Duration) error { waited = append(waited, d); during(); return nil }

	// Not live: no wait.
	want(t, "a pre-match bet", b.Do("POST", "/api/bets", single(1_000, pick{w.f2Home, 172, 1}), key()), 201, "")
	if len(waited) != 0 {
		t.Fatalf("a pre-match bet waited %v", waited)
	}
	cash := w.balance(w.yassine.ID, "cash")
	w.exec(`DELETE FROM bet_legs; DELETE FROM bets`) // the scenes below count no bets

	// The feed suspends the market during the delay: the price cache says so.
	during = func() { w.prices.set(w.f1Home, 145, 1, false) }
	want(t, "suspended during the delay (cache)", b.Do("POST", "/api/bets", single(10_000, pick{w.f1Home, 145, 1}), key()), 409, "MARKET_SUSPENDED")
	if len(waited) != 1 || waited[0] != 7*time.Second {
		t.Errorf("waited %v, want 7s once", waited)
	}
	w.noStake(t, cash)

	// The database has it suspended while this instance's cache hasn't heard yet.
	w.prices.set(w.f1Home, 145, 1, true)
	during = func() { w.exec(`UPDATE markets SET status = 'suspended' WHERE id = $1`, w.f1Market) }
	want(t, "suspended during the delay (database)", b.Do("POST", "/api/bets", single(10_000, pick{w.f1Home, 145, 1}), key()), 409, "MARKET_SUSPENDED")
	w.noStake(t, cash)

	// The price moves during the delay.
	w.exec(`UPDATE markets SET status = 'open' WHERE id = $1`, w.f1Market)
	during = func() { w.prices.set(w.f1Home, 130, 2, true) }
	want(t, "price moved during the delay", b.Do("POST", "/api/bets", single(10_000, pick{w.f1Home, 145, 1}), key()), 409, "PRICE_CHANGED")
	w.noStake(t, cash)

	// A client gone during the delay places nothing.
	during = func() {}
	w.prices.set(w.f1Home, 145, 1, true)
	w.svc.Wait = func(context.Context, time.Duration) error { return context.Canceled }
	if r := b.Do("POST", "/api/bets", single(10_000, pick{w.f1Home, 145, 1}), key()); r.Status == 201 {
		t.Errorf("placed after the wait failed: %s", r.Raw)
	}
	w.noStake(t, cash)

	// A settled market and a finished event take no bets either.
	w.exec(`UPDATE markets SET settled_version = 1 WHERE id = $1`, w.f2Market)
	want(t, "a settled market", b.Do("POST", "/api/bets", single(1_000, pick{w.f2Home, 172, 1}), key()), 409, "MARKET_SUSPENDED")
	w.exec(`UPDATE events SET status = 'finished' WHERE id = (SELECT event_id FROM markets WHERE id = $1)`, w.f1Market)
	want(t, "a finished event", b.Do("POST", "/api/bets", single(1_000, pick{w.f1Draw, 390, 1}), key()), 409, "MARKET_SUSPENDED")
	w.noStake(t, cash)
}

// TestKickedOffPreMatchSuspended (S6 review): an event past its start time that the feed hasn't put in play (a feed
// outage across kick-off: ingestion's silence suspends live events only) takes no bets at its pre-match prices, and
// its bets are offered no cash-out at them.
func TestKickedOffPreMatchSuspended(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	doc := authtest.Contract(t, "../../../api/openapi.yaml")
	ref := place(t, b, single(10_000, pick{w.f2Home, 172, 1}))
	w.exec(`UPDATE events SET start_time = now() - interval '1 minute' WHERE id = (SELECT event_id FROM markets WHERE id = $1)`, w.f2Market)

	r := b.Do("POST", "/api/bets", single(1_000, pick{w.f2Home, 172, 1}), key())
	want(t, "a pre-match bet after kick-off", r, 409, "MARKET_SUSPENDED")
	authtest.Check(t, doc, "POST", "/bets", r)
	want(t, "a multiple with a leg after kick-off", b.Do("POST", "/api/bets", multiple(1_000, pick{w.f2Home, 172, 1}, pick{w.f3Home, 250, 1}), key()), 409, "MARKET_SUSPENDED")
	list, _ := myBets(t, b, doc, "?status=open")
	if len(list) != 1 || list[0].CashOutMillimes != nil {
		t.Errorf("open bets %+v, want the one bet with no cash-out offered", list)
	}
	want(t, "a cash-out after kick-off", cashOut(b, ref, 10_000, key()), 409, "MARKET_SUSPENDED")
	if c := w.balance(w.yassine.ID, "cash"); c != 90_000 {
		t.Errorf("cash %d, want 90.000 (only the first stake taken, nothing cashed out)", c)
	}
	// Once the feed puts it in play, it takes bets again (after the in-play delay).
	w.exec(`UPDATE events SET status = 'live', score_home = 0, score_away = 0 WHERE id = (SELECT event_id FROM markets WHERE id = $1)`, w.f2Market)
	want(t, "the same event in play", b.Do("POST", "/api/bets", single(1_000, pick{w.f2Home, 172, 1}), key()), 201, "")
}

func TestMultipleSameEventRejected(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	r := b.Do("POST", "/api/bets", multiple(10_000, pick{w.f1Home, 145, 1}, pick{w.f1Over, 210, 1}), key())
	want(t, "two picks of one event in a multiple", r, 400, "VALIDATION")
	w.noStake(t, 100_000)
	r = b.Do("POST", "/api/bets", multiple(10_000, pick{w.f1Home, 145, 1}, pick{w.f2Home, 172, 1}), key())
	want(t, "a multiple of two events", r, 201, "")
	// ⌊10.000 × 1.45 × 1.72⌋ = 24.940
	if got := bets(t, r); len(got) != 1 || got[0].PotentialReturnMillimes != 24_940 || got[0].Mode != "multiple" {
		t.Errorf("bets = %v, want one multiple returning 24.940", got)
	}
	many := make([]pick, 21)
	for i := range many {
		many[i] = pick{int64(i + 1), 172, 1}
	}
	for what, s := range map[string]slip{
		"no selection":       single(10_000),
		"no stake":           single(0, pick{w.f2Home, 172, 1}),
		"one outcome twice":  single(10_000, pick{w.f2Home, 172, 1}, pick{w.f2Home, 172, 1}),
		"an unknown mode":    {Mode: "system", StakeMillimes: 10_000, Selections: []pick{{w.f2Home, 172, 1}}},
		"an unknown outcome": single(10_000, pick{999_999, 172, 1}),
		"21 selections":      single(1_000, many...),
	} {
		want(t, what, b.Do("POST", "/api/bets", s, key()), 400, "VALIDATION")
	}
}

func TestPayoutCapped(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 1_000_000)
	b := w.as(w.yassine)
	maxStake, maxPayout := money.Millimes(100_000), money.Millimes(200_000)
	w.betting(settings.Betting{MaxStake: &maxStake, MaxPayout: &maxPayout})
	doc := authtest.Contract(t, "../../../api/openapi.yaml")
	// ⌊100.000 × 2.50⌋ = 250.000 > 200.000
	r := b.Do("POST", "/api/bets", single(100_000, pick{w.f3Home, 250, 1}), key())
	want(t, "over max payout", r, 409, "LIMIT_REACHED")
	authtest.Check(t, doc, "POST", "/bets", r)
	if l := r.Body["details"].(map[string]any)["limit"]; l != "MAX_PAYOUT" {
		t.Errorf("limit %v, want MAX_PAYOUT", l)
	}
	r = b.Do("POST", "/api/bets", single(100_001, pick{w.f2Home, 172, 1}), key())
	want(t, "over max stake", r, 409, "LIMIT_REACHED")
	if l := r.Body["details"].(map[string]any)["limit"]; l != "MAX_STAKE" {
		t.Errorf("limit %v, want MAX_STAKE", l)
	}
	w.noStake(t, 1_000_000)
	// 80.000 × 2.50 = 200.000: at the cap is allowed.
	want(t, "at max payout", b.Do("POST", "/api/bets", single(80_000, pick{w.f3Home, 250, 1}), key()), 201, "")
}

func TestSinglesStakePerSelection(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	doc := authtest.Contract(t, "../../../api/openapi.yaml")
	r := w.as(w.yassine).Do("POST", "/api/bets", single(10_000, pick{w.f2Home, 172, 1}, pick{w.f3Home, 250, 1}), key())
	want(t, "two singles", r, 201, "")
	authtest.Check(t, doc, "POST", "/bets", r)
	got := bets(t, r)
	if len(got) != 2 || got[0].StakeMillimes != 10_000 || got[1].StakeMillimes != 10_000 ||
		got[0].PotentialReturnMillimes != 17_200 || got[1].PotentialReturnMillimes != 25_000 ||
		got[0].Mode != "single" || got[0].Status != "open" {
		t.Fatalf("bets = %v, want two singles of 10.000 returning 17.200 and 25.000", got)
	}
	if got[0].Ref == got[1].Ref {
		t.Errorf("both bets have ref %v", got[0].Ref)
	}
	if c := w.balance(w.yassine.ID, "cash"); c != 80_000 {
		t.Errorf("cash %d, want 80.000 (10.000 per selection)", c)
	}
	// Each bet's stake is its own ledger transaction, under the bet's ref, by the player, counted as sports.
	if n := w.count(`SELECT count(*) FROM bets b JOIN ledger_txns t ON t.id = b.stake_txn_id
		WHERE t.ref = b.ref AND t.kind = 'stake' AND t.meta ->> 'product' = 'sports' AND b.ref LIKE 'BT-%' AND t.initiator_id = b.player_id`); n != 2 {
		t.Errorf("%d bets with a sports stake under their own BT- ref, want 2", n)
	}
	if h := w.balance(0, "house"); h != 20_000 {
		t.Errorf("house %d, want 20.000", h)
	}
}

func TestStakeCashThenBonus(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 5_000)
	w.give(w.yassine, "bonus", 10_000)
	b := w.as(w.yassine)
	want(t, "a stake over the cash", b.Do("POST", "/api/bets", single(8_000, pick{w.f2Home, 172, 1}), key()), 201, "")
	if c, bo := w.balance(w.yassine.ID, "cash"), w.balance(w.yassine.ID, "bonus"); c != 0 || bo != 7_000 {
		t.Errorf("cash %d, bonus %d, want 0 and 7.000", c, bo)
	}
	want(t, "more than cash and bonus", b.Do("POST", "/api/bets", single(7_001, pick{w.f2Home, 172, 1}), key()), 409, "INSUFFICIENT_FUNDS")
	// Two singles that together need more than there is: neither is placed.
	want(t, "singles beyond the money", b.Do("POST", "/api/bets", single(4_000, pick{w.f2Home, 172, 1}, pick{w.f3Home, 250, 1}), key()), 409, "INSUFFICIENT_FUNDS")
	if n, bo := w.count(`SELECT count(*) FROM bets`), w.balance(w.yassine.ID, "bonus"); n != 1 || bo != 7_000 {
		t.Errorf("%d bets, bonus %d, want 1 and 7.000", n, bo)
	}
}

// Review Focus #1: bets at the same instant never overdraw, and exactly the affordable ones are placed.
func TestConcurrentBetsNeverOverdraw(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 50_000)
	b := w.as(w.yassine)
	replies := make([]authtest.Reply, 10)
	var wg sync.WaitGroup
	for i := range replies {
		wg.Go(func() { replies[i] = b.Do("POST", "/api/bets", single(10_000, pick{w.f2Home, 172, 1}), key()) })
	}
	wg.Wait()
	placed := 0
	for _, r := range replies {
		switch {
		case r.Status == 201:
			placed++
		case r.Status != 409 || r.Code() != "INSUFFICIENT_FUNDS":
			t.Errorf("unexpected answer %d %s", r.Status, r.Raw)
		}
	}
	if c, n := w.balance(w.yassine.ID, "cash"), w.count(`SELECT count(*) FROM bets`); placed != 5 || c != 0 || n != 5 {
		t.Errorf("%d placed (%d stored), cash %d, want 5 and 0", placed, n, c)
	}
}

func TestBetIdempotent(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
	k, s := key(), single(10_000, pick{w.f2Home, 172, 1})
	first := b.Do("POST", "/api/bets", s, k)
	want(t, "the bet", first, 201, "")
	// The market suspends; the player's retry (the first answer was lost) still gets the bet it placed.
	w.prices.set(w.f2Home, 172, 1, false)
	again := b.Do("POST", "/api/bets", s, k)
	if again.Status != 201 || again.Raw != first.Raw {
		t.Errorf("retry: %d %s, want the first answer %s", again.Status, again.Raw, first.Raw)
	}
	if n, c := w.count(`SELECT count(*) FROM bets`), w.balance(w.yassine.ID, "cash"); n != 1 || c != 90_000 {
		t.Errorf("%d bets, cash %d, want 1 and 90.000", n, c)
	}
	want(t, "the key with another slip", b.Do("POST", "/api/bets", single(20_000, pick{w.f2Home, 172, 1}), k), 422, "IDEMPOTENCY_MISMATCH")
	want(t, "no key", b.Do("POST", "/api/bets", s, ""), 400, "IDEMPOTENCY_KEY_REQUIRED")

	// Two copies at once: one bet.
	w.prices.set(w.f2Home, 172, 1, true)
	k = key()
	var wg sync.WaitGroup
	replies := make([]authtest.Reply, 2)
	for i := range replies {
		wg.Go(func() { replies[i] = b.Do("POST", "/api/bets", s, k) })
	}
	wg.Wait()
	for _, r := range replies {
		if r.Status != 201 && (r.Status != 409 || r.Code() != "IN_PROGRESS") {
			t.Errorf("a copy: %d %s", r.Status, r.Raw)
		}
	}
	if n := w.count(`SELECT count(*) FROM bets`); n != 2 {
		t.Errorf("%d bets after two copies of one, want 2 in all", n)
	}
}

func TestOnBreakRefused(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	w.exec(`INSERT INTO safer_settings (player_id, break_until) VALUES ($1, now() + interval '1 day')`, w.yassine.ID)
	want(t, "on a break", w.as(w.yassine).Do("POST", "/api/bets", single(10_000, pick{w.f2Home, 172, 1}), key()), 403, "ON_BREAK")
	w.noStake(t, 100_000)
	anon := authtest.Anonymous(t, w.srv.URL, "localhost", "196.203.1.15")
	want(t, "signed out", anon.Do("POST", "/api/bets", single(10_000, pick{w.f2Home, 172, 1}), key()), 401, "")
}

// A bet takes its markets, then the player's row, before any wallet: a bet and a casino call or a settlement for one
// player can't deadlock, and a settlement can't fan out past a bet still being placed on its market.
func TestBetLocksMarketsThenThePlayer(t *testing.T) {
	w := newWorld(t)
	w.give(w.yassine, "cash", 100_000)
	b := w.as(w.yassine)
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
	wg.Go(func() { reply = b.Do("POST", "/api/bets", single(10_000, pick{w.f2Home, 172, 1}), key()) })
	deadline := time.Now().Add(3 * time.Second) // under the pool's 5 s statement_timeout
	for w.count(`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("the bet never waited for the player's lock")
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
	wallets := []int64{w.walletID(0, "house"), w.walletID(w.yassine.ID, "cash"), w.walletID(w.yassine.ID, "bonus")}
	if err := probe(`SELECT 1 FROM wallets WHERE id = ANY ($1) FOR UPDATE NOWAIT`, wallets); err != nil {
		t.Errorf("a bet waiting for the player's lock already holds a wallet: %v", err)
	}
	if err := probe(`SELECT 1 FROM markets WHERE id = $1 FOR UPDATE NOWAIT`, w.f2Market); err == nil {
		t.Error("a bet waiting for the player's lock doesn't hold its market")
	}
	_ = hold.Rollback(ctx)
	wg.Wait()
	want(t, "the bet once the lock is free", reply, 201, "")
}
