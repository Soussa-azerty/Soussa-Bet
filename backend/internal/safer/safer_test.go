//go:build integration

package safer_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/safer"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

// world: Yassine, a player with 1 000 TND of cash, and the safer-gambling routes.
type world struct {
	t           *testing.T
	pool        *pgxpool.Pool
	srv         *httptest.Server
	yassine     accounts.Account
	cash, house int64
	later       atomic.Int64 // how far the service's clock runs ahead (a time.Duration)
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, pool: dbtest.AsApp(t, dbtest.New(t))}
	ctx := context.Background()
	w.tx(func(tx pgx.Tx) error {
		owner, err := accounts.Create(ctx, tx, accounts.CreateInput{Role: accounts.Owner, DisplayName: "Owner"})
		if err != nil {
			return err
		}
		sa, err := accounts.Create(ctx, tx, accounts.CreateInput{ParentID: owner.ID, Role: accounts.SuperAdmin, DisplayName: "Tunis North", CreatedBy: owner.ID})
		if err != nil {
			return err
		}
		counter, err := accounts.Create(ctx, tx, accounts.CreateInput{ParentID: sa.ID, Role: accounts.Admin, DisplayName: "Ariana Soghra", CreatedBy: sa.ID})
		if err != nil {
			return err
		}
		w.yassine, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: counter.ID, Role: accounts.Player, DisplayName: "Yassine Mansouri", CreatedBy: counter.ID})
		return err
	})
	pw, err := ledger.PlayerWalletsOf(ctx, w.pool, w.yassine.ID)
	if err != nil {
		t.Fatal(err)
	}
	w.cash = pw.Cash
	var mint int64
	if err := w.pool.QueryRow(ctx, `SELECT (SELECT id FROM wallets WHERE kind = 'mint'), (SELECT id FROM wallets WHERE kind = 'house')`).Scan(&mint, &w.house); err != nil {
		t.Fatal(err)
	}
	w.move(ledger.KindTopUp, ledger.PrefixTP, mint, w.cash, 1_000_000)

	keys := crypto.DevKeyring(crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1})
	a := &auth.Service{Pool: w.pool, Keys: keys, Codes: &otp.Codes{Keys: keys, Now: time.Now}, SMS: notify.Outbox{Keys: keys}, Turnstile: auth.Turnstile{Dev: true}}
	mux := http.NewServeMux()
	(&safer.Service{Pool: w.pool, Now: func() time.Time { return time.Now().Add(time.Duration(w.later.Load())) }}).Routes(mux)
	api := a.Handler(mux)
	cfg := config.Config{Env: "dev", TrustCloudflare: true}
	cfg.Hosts.Player, cfg.Hosts.Office, cfg.Hosts.Hooks = "localhost", "office.localhost", "hooks.localhost"
	w.srv = httptest.NewServer(httpx.NewServer(cfg, api, api, http.NotFoundHandler()).Handler)
	t.Cleanup(w.srv.Close)
	return w
}

func (w *world) tx(fn func(pgx.Tx) error) {
	w.t.Helper()
	if err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, fn); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) move(kind ledger.Kind, prefix string, from, to int64, amount money.Millimes) {
	w.t.Helper()
	w.tx(func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: prefix,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		return err
	})
}

func (w *world) stake(amount money.Millimes) {
	w.move(ledger.KindStake, ledger.PrefixBT, w.cash, w.house, amount)
}
func (w *world) win(amount money.Millimes) {
	w.move(ledger.KindWin, ledger.PrefixBT, w.house, w.cash, amount)
}

func (w *world) browser() *authtest.Browser {
	return authtest.SignIn(w.t, w.pool, w.srv.URL, "localhost", w.yassine.ID, "196.203.1.70")
}

// check asks safer.CheckAt about Yassine: the refusal's code ("" when allowed) and its details.
func (w *world) check(action safer.Action, amount money.Millimes, at time.Time) (string, map[string]any) {
	w.t.Helper()
	var err error
	w.tx(func(tx pgx.Tx) error {
		err = safer.CheckAt(context.Background(), tx, w.yassine.ID, action, amount, at)
		return nil
	})
	if err == nil {
		return "", nil
	}
	var p httpx.Problem
	if !errors.As(err, &p) {
		w.t.Fatalf("check: %v", err)
	}
	raw, _ := json.Marshal(p.Details)
	var d map[string]any
	_ = json.Unmarshal(raw, &d)
	return p.Code, d
}

func put(b *authtest.Browser, path string, body any) authtest.Reply {
	return b.Do(http.MethodPut, "/api/me/safer-gambling/"+path, body, "")
}

func limitOf(r authtest.Reply) (string, float64) {
	l, _ := r.Body["lossLimit"].(map[string]any)
	if l == nil {
		return "", 0
	}
	p, _ := l["period"].(string)
	n, _ := l["amountMillimes"].(float64)
	return p, n
}

func near(t *testing.T, name string, got any, want time.Time) {
	t.Helper()
	s, _ := got.(string)
	at, err := time.Parse(time.RFC3339, s)
	if err != nil || at.Sub(want).Abs() > 5*time.Second {
		t.Errorf("%s = %v, want about %s", name, got, want.UTC().Format(time.RFC3339))
	}
}

// TestLowerLimitNow (plan Task 7.5): a first limit, or a stricter one, applies at once.
func TestLowerLimitNow(t *testing.T) {
	w := newWorld(t)
	b := w.browser()
	for _, c := range []struct {
		body   map[string]any
		period string
		amount float64
	}{
		{map[string]any{"period": "week", "amountMillimes": 100_000}, "week", 100_000},
		{map[string]any{"period": "week", "amountMillimes": 50_000}, "week", 50_000},
		{map[string]any{"period": "month", "amountMillimes": 50_000}, "month", 50_000}, // the same over longer: stricter
	} {
		r := put(b, "loss-limit", c.body)
		if p, n := limitOf(r); r.Status != http.StatusOK || p != c.period || n != c.amount || r.Body["pending"] != nil {
			t.Errorf("PUT %v: %d %s, want %s %v now", c.body, r.Status, r.Raw, c.period, c.amount)
		}
	}
	for _, bad := range []map[string]any{{"period": "year", "amountMillimes": 1000}, {"period": "day", "amountMillimes": 0}, {"period": "day", "amountMillimes": -5}} {
		if r := put(b, "loss-limit", bad); r.Status != http.StatusBadRequest {
			t.Errorf("PUT %v: %d, want 400", bad, r.Status)
		}
	}
}

// TestRaiseLimitAfter24h: raising, loosening or removing a limit waits 24 hours; until then the old one holds.
func TestRaiseLimitAfter24h(t *testing.T) {
	w := newWorld(t)
	b := w.browser()
	put(b, "loss-limit", map[string]any{"period": "day", "amountMillimes": 50_000})
	r := put(b, "loss-limit", map[string]any{"period": "day", "amountMillimes": 80_000})
	pending, _ := r.Body["pending"].(map[string]any)
	if p, n := limitOf(r); r.Status != http.StatusOK || p != "day" || n != 50_000 || pending == nil || pending["amountMillimes"] != 80_000.0 {
		t.Fatalf("raise: %d %s, want 50 TND in force and 80 TND pending", r.Status, r.Raw)
	}
	near(t, "pending from", pending["from"], time.Now().Add(24*time.Hour))
	if code, d := w.check(safer.Bet, 60_000, time.Now()); code != "LIMIT_REACHED" || d["limit"] != "LOSS_LIMIT" {
		t.Errorf("a 60 TND stake now: %q %v, want LIMIT_REACHED LOSS_LIMIT", code, d)
	}
	if code, _ := w.check(safer.Bet, 60_000, time.Now().Add(25*time.Hour)); code != "" {
		t.Errorf("a 60 TND stake after 24 h: %q, want allowed", code)
	}
	w.later.Store(int64(25 * time.Hour))
	if got := b.Do(http.MethodGet, "/api/me/safer-gambling", nil, ""); func() bool { p, n := limitOf(got); return p != "day" || n != 80_000 || got.Body["pending"] != nil }() {
		t.Errorf("after 24 h: %s, want 80 TND in force", got.Raw)
	}
	// Removing waits too, and a lower limit meanwhile cancels the wait.
	r = put(b, "loss-limit", map[string]any{"period": "day", "amountMillimes": nil})
	if p, n := limitOf(r); p != "day" || n != 80_000 || r.Body["pending"] == nil {
		t.Errorf("remove: %s, want 80 TND in force, removal pending", r.Raw)
	}
	r = put(b, "loss-limit", map[string]any{"period": "day", "amountMillimes": 20_000})
	if p, n := limitOf(r); p != "day" || n != 20_000 || r.Body["pending"] != nil {
		t.Errorf("lower after remove: %s, want 20 TND now and nothing pending", r.Raw)
	}
}

// TestBreakBlocksBetButNotWithdraw: during a break, betting, playing, depositing and opting in are refused with the
// end date; withdrawing still works. A break can't be shortened.
func TestBreakBlocksBetButNotWithdraw(t *testing.T) {
	w := newWorld(t)
	b := w.browser()
	if r := b.Do(http.MethodPost, "/api/me/safer-gambling/break", map[string]any{"length": "1h"}, ""); r.Status != http.StatusBadRequest {
		t.Errorf("a 1-hour break: %d, want 400", r.Status)
	}
	r := b.Do(http.MethodPost, "/api/me/safer-gambling/break", map[string]any{"length": "7d"}, "")
	if r.Status != http.StatusOK {
		t.Fatalf("break: %d %s", r.Status, r.Raw)
	}
	near(t, "breakUntil", r.Body["breakUntil"], time.Now().Add(7*24*time.Hour))
	for _, a := range []safer.Action{safer.Bet, safer.CasinoDebit, safer.Deposit, safer.PromoOptIn} {
		if code, d := w.check(a, 1_000, time.Now()); code != "ON_BREAK" || d["until"] == nil {
			t.Errorf("%s during a break: %q %v, want ON_BREAK with until", a, code, d)
		}
	}
	w.tx(func(tx pgx.Tx) error {
		if err := cashout.CheckWithdrawable(context.Background(), tx, w.yassine.ID, 10_000, cashout.ChannelOnline); err != nil {
			t.Errorf("withdraw during a break: %v, want allowed", err)
		}
		return nil
	})
	r = b.Do(http.MethodPost, "/api/me/safer-gambling/break", map[string]any{"length": "24h"}, "")
	near(t, "breakUntil after a shorter one", r.Body["breakUntil"], time.Now().Add(7*24*time.Hour))
	if code, _ := w.check(safer.Bet, 1_000, time.Now().Add(8*24*time.Hour)); code != "" {
		t.Errorf("after the break: %q, want allowed", code)
	}
}

// TestSelfExclusionMinimum6Months: 6 months or more.
func TestSelfExclusionMinimum6Months(t *testing.T) {
	w := newWorld(t)
	b := w.browser()
	if r := b.Do(http.MethodPost, "/api/me/safer-gambling/self-exclusion", map[string]any{"months": 5}, ""); r.Status != http.StatusBadRequest {
		t.Errorf("5 months: %d %s, want 400", r.Status, r.Raw)
	}
	r := b.Do(http.MethodPost, "/api/me/safer-gambling/self-exclusion", map[string]any{"months": 6}, "")
	if r.Status != http.StatusOK {
		t.Fatalf("6 months: %d %s", r.Status, r.Raw)
	}
	near(t, "excludedUntil", r.Body["excludedUntil"], time.Now().AddDate(0, 6, 0))
	if code, d := w.check(safer.Bet, 1_000, time.Now()); code != "SELF_EXCLUDED" || d["until"] == nil {
		t.Errorf("a bet while excluded: %q %v", code, d)
	}
}

// TestSelfExclusionIrreversible: an exclusion can be made longer, never shorter.
func TestSelfExclusionIrreversible(t *testing.T) {
	w := newWorld(t)
	b := w.browser()
	b.Do(http.MethodPost, "/api/me/safer-gambling/self-exclusion", map[string]any{"months": 12}, "")
	if r := b.Do(http.MethodPost, "/api/me/safer-gambling/self-exclusion", map[string]any{"months": 6}, ""); r.Status != http.StatusBadRequest {
		t.Errorf("shortening to 6 months: %d %s, want 400", r.Status, r.Raw)
	}
	r := b.Do(http.MethodPost, "/api/me/safer-gambling/self-exclusion", map[string]any{"months": 24}, "")
	if r.Status != http.StatusOK {
		t.Fatalf("lengthening: %d %s", r.Status, r.Raw)
	}
	near(t, "excludedUntil", r.Body["excludedUntil"], time.Now().AddDate(0, 24, 0))
}

// TestLossLimitCountsNetLosses: stakes − wins in the current period (Tunis calendar); top-ups don't count, and a
// stake that would go past the limit is refused.
func TestLossLimitCountsNetLosses(t *testing.T) {
	w := newWorld(t)
	b := w.browser()
	put(b, "loss-limit", map[string]any{"period": "day", "amountMillimes": 30_000})
	w.stake(20_000)
	w.win(5_000)
	w.stake(10_000)
	if r := b.Do(http.MethodGet, "/api/me/safer-gambling", nil, ""); r.Body["lossThisPeriodMillimes"] != 25_000.0 {
		t.Errorf("loss this period: %s, want 25 TND", r.Raw)
	}
	if code, d := w.check(safer.Bet, 6_000, time.Now()); code != "LIMIT_REACHED" || d["limit"] != "LOSS_LIMIT" {
		t.Errorf("6 TND more: %q %v, want LIMIT_REACHED LOSS_LIMIT", code, d)
	}
	if code, _ := w.check(safer.CasinoDebit, 5_000, time.Now()); code != "" {
		t.Errorf("5 TND more: %q, want allowed (exactly the limit)", code)
	}
	if code, _ := w.check(safer.Deposit, 900_000, time.Now()); code != "" {
		t.Errorf("a deposit: %q, want allowed (no deposit limits)", code)
	}
	_, tomorrow := safer.Period(time.Now(), "day")
	if code, _ := w.check(safer.Bet, 6_000, tomorrow.Add(time.Minute)); code != "" {
		t.Errorf("tomorrow: %q, want allowed (today's losses don't count)", code)
	}
}

// TestPeriodsAreTunisCalendar: days, weeks (from Monday) and months begin at midnight in Tunis.
func TestPeriodsAreTunisCalendar(t *testing.T) {
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	for _, c := range []struct {
		now, period, start, end string
	}{
		{"2026-11-08T23:30:00Z", "day", "2026-11-08T23:00:00Z", "2026-11-09T23:00:00Z"}, // 00:30 on Monday 9 November in Tunis
		{"2026-11-08T23:30:00Z", "week", "2026-11-08T23:00:00Z", "2026-11-15T23:00:00Z"},
		{"2026-11-08T22:30:00Z", "week", "2026-11-01T23:00:00Z", "2026-11-08T23:00:00Z"}, // still Sunday in Tunis
		{"2026-11-08T23:30:00Z", "month", "2026-10-31T23:00:00Z", "2026-11-30T23:00:00Z"},
		{"2026-11-30T23:30:00Z", "month", "2026-11-30T23:00:00Z", "2026-12-31T23:00:00Z"}, // already 1 December
	} {
		start, end := safer.Period(at(c.now), c.period)
		if !start.Equal(at(c.start)) || !end.Equal(at(c.end)) {
			t.Errorf("%s %s = [%s, %s), want [%s, %s)", c.period, c.now, start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339), c.start, c.end)
		}
	}
}

// TestNoDepositLimitExists: removed on purpose (spec §5.10): no route, no field, no setting.
func TestNoDepositLimitExists(t *testing.T) {
	w := newWorld(t)
	b := w.browser()
	for _, path := range []string{"deposit-limit", "deposit"} {
		if r := put(b, path, map[string]any{"period": "day", "amountMillimes": 1000}); r.Status != http.StatusNotFound && r.Status != http.StatusMethodNotAllowed {
			t.Errorf("PUT %s: %d, want no such route", path, r.Status)
		}
	}
	r := b.Do(http.MethodGet, "/api/me/safer-gambling", nil, "")
	raw, _ := json.Marshal(settings.Defaults())
	if r.Status != http.StatusOK || strings.Contains(strings.ToLower(r.Raw), "deposit") || strings.Contains(strings.ToLower(string(raw)), "deposit") {
		t.Errorf("a deposit limit shows: %d %s / settings %s", r.Status, r.Raw, raw)
	}
}

// TestSessionSummary: the reality check's figures since this sign-in: when it began and the net result of play.
func TestSessionSummary(t *testing.T) {
	w := newWorld(t)
	b := w.browser()
	w.stake(20_000)
	w.win(5_000)
	r := b.Do(http.MethodGet, "/api/me/session-summary", nil, "")
	if r.Status != http.StatusOK || r.Body["netMillimes"] != -15_000.0 {
		t.Fatalf("summary: %d %s, want net −15 TND", r.Status, r.Raw)
	}
	near(t, "signedInAt", r.Body["signedInAt"], time.Now())
}

// TestCheckPausesAtMonthlyMax (spec 2026-12-05 § C): at this month's maximum winnings, real-money bets and casino play
// are refused until the 1st in Tunis; deposits and promotion opt-ins are not.
func TestCheckPausesAtMonthlyMax(t *testing.T) {
	w := newWorld(t)
	now := time.Now()
	if _, err := w.pool.Exec(context.Background(), `INSERT INTO monthly_payouts (player_id, month, paid) VALUES ($1, $2, $3)`,
		w.yassine.ID, maxwin.Month(now), int64(maxwin.Cap)); err != nil {
		t.Fatal(err)
	}
	_, until := tunis.MonthOf(now)
	for _, a := range []safer.Action{safer.Bet, safer.CasinoDebit} {
		if code, d := w.check(a, 1_000, now); code != "MONTHLY_MAX_REACHED" || d["until"] != until.Format(time.RFC3339) {
			t.Errorf("%s at the monthly maximum: %q %v, want MONTHLY_MAX_REACHED until %s", a, code, d, until.Format(time.RFC3339))
		}
	}
	for _, a := range []safer.Action{safer.Deposit, safer.PromoOptIn} {
		if code, _ := w.check(a, 1_000, now); code != "" {
			t.Errorf("%s at the monthly maximum: %q, want allowed", a, code)
		}
	}
}
