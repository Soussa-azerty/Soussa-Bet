//go:build integration

package wallet_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/tunis"
)

// sitDemo launches slug in demo as p (a launch token marked demo, real mode at the aggregator) and authenticates it.
func sitDemo(w *casinotest.World, p accounts.Account, slug string) table {
	w.T.Helper()
	r := w.As(p).Do(http.MethodPost, "/api/games/"+slug+"/launch", map[string]any{"mode": "demo", "language": "fr"}, "")
	u, _ := r.Body["url"].(string)
	parsed, err := url.Parse(u)
	token := ""
	if err == nil {
		token = parsed.Query().Get("token")
	}
	if r.Status != http.StatusOK || token == "" {
		w.T.Fatalf("demo launch %s: %d %s", slug, r.Status, r.Raw)
	}
	if a := w.Hook(casino.Callback{Op: casino.OpAuthenticate, Token: token, GameID: "fake-" + slug}); a.Status != http.StatusOK {
		w.T.Fatalf("authenticate %s: %d %s", slug, a.Status, a.Raw)
	}
	return table{w: w, token: token, gameID: "fake-" + slug}
}

func (s table) balanceCall() casinotest.HookReply {
	return s.w.Hook(casino.Callback{Op: casino.OpBalance, Token: s.token, GameID: s.gameID})
}

// playMoney is p's play money today, as GET /api/me/demo-balance answers it.
func playMoney(t *testing.T, w *casinotest.World, p accounts.Account) int64 {
	t.Helper()
	r := w.As(p).Do(http.MethodGet, "/api/me/demo-balance", nil, "")
	if r.Status != http.StatusOK {
		t.Fatalf("demo balance: %d %s", r.Status, r.Raw)
	}
	return casinotest.Num(r.Body["balanceMillimes"])
}

// TestDemoAuthenticatesOnPlayMoney: the aggregator's first read of a demo session is the play money, not cash + bonus.
func TestDemoAuthenticatesOnPlayMoney(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 50_000)
	r := w.As(w.Yassine).Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", map[string]any{"mode": "demo", "language": "en"}, "")
	u, _ := r.Body["url"].(string)
	parsed, _ := url.Parse(u)
	a := w.Hook(casino.Callback{Op: casino.OpAuthenticate, Token: parsed.Query().Get("token"), GameID: "fake-bulldog-bonanza"})
	if a.Status != http.StatusOK || a.Body["player"] != w.Yassine.PublicID || casinotest.Num(a.Body["balanceMillimes"]) != 100_000 {
		t.Errorf("authenticate a demo launch: %d %s, want the player with 100000", a.Status, a.Raw)
	}
	s := table{w: w, token: parsed.Query().Get("token"), gameID: "fake-bulldog-bonanza"}
	wantBalance(t, "the balance call", s.balanceCall(), 100_000)
}

// TestDemoNeverTouchesRealMoney is the spec's Anti-goal: demo debits, credits and rollbacks (a loss too) move play
// money only: no ledger posting, no game round, no casino wallet transaction, no bonus wagering, no game history.
func TestDemoNeverTouchesRealMoney(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 50_000)
	grantBonus(w, w.Yassine, 20_000, 100_000)
	txns, entries := w.Count(`SELECT count(*) FROM ledger_txns`), w.Count(`SELECT count(*) FROM ledger_entries`)
	s := sitDemo(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a demo stake", s.debit("d-1", "r-1", 10_000), 90_000)
	wantBalance(t, "a demo win", s.credit("c-1", "r-1", 25_000), 115_000)
	wantBalance(t, "a second stake", s.debit("d-2", "r-2", 5_000), 110_000)
	wantBalance(t, "its rollback", s.rollback("rb-2", "d-2"), 115_000)
	wantBalance(t, "a lost round's stake", s.debit("d-3", "r-3", 1_000), 114_000)
	wantBalance(t, "its loss", s.credit("c-3", "r-3", 0), 114_000)
	for what, n := range map[string]int{
		"ledger transactions": w.Count(`SELECT count(*) FROM ledger_txns`) - txns, "ledger entries": w.Count(`SELECT count(*) FROM ledger_entries`) - entries,
		"game rounds": w.Count(`SELECT count(*) FROM game_rounds`), "casino wallet transactions": w.Count(`SELECT count(*) FROM casino_wallet_txns`),
		"bonus wagering rows": w.Count(`SELECT count(*) FROM bonus_wagering`),
	} {
		if n != 0 {
			t.Errorf("demo play made %d %s, want 0", n, what)
		}
	}
	if c, b := balance(w, w.Yassine.ID, "cash"), balance(w, w.Yassine.ID, "bonus"); c != 50_000 || b != 20_000 {
		t.Errorf("cash %d, bonus %d after demo play; want 50000, 20000", c, b)
	}
	if r := w.As(w.Yassine).Do(http.MethodGet, "/api/me/game-rounds", nil, ""); r.Status != http.StatusOK || len(r.Body["items"].([]any)) != 0 {
		t.Errorf("game history after demo play: %d %s, want no rounds", r.Status, r.Raw)
	}
	if b := playMoney(t, w, w.Yassine); b != 114_000 {
		t.Errorf("play money %d, want 114000", b)
	}
}

// TestDemoDebitPastPlayMoneyRefused: a stake of the whole play money is taken; one millime more is INSUFFICIENT_FUNDS
// and nothing is stored or moved.
func TestDemoDebitPastPlayMoneyRefused(t *testing.T) {
	w := casinotest.NewWorld(t)
	s := sitDemo(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a stake of all the play money", s.debit("d-1", "r-1", 100_000), 0)
	r := s.debit("d-2", "r-2", 1)
	want(t, "one millime more", r, http.StatusConflict, "INSUFFICIENT_FUNDS")
	if d, _ := r.Body["details"].(map[string]any); d["wallet"] != "demo" {
		t.Errorf("details: %s, want wallet demo", r.Raw)
	}
	if n := w.Count(`SELECT count(*) FROM demo_wallet_txns WHERE provider_txn_id = 'd-2'`); n != 0 {
		t.Errorf("a refused stake was stored (%d rows)", n)
	}
	if b := playMoney(t, w, w.Yassine); b != 0 {
		t.Errorf("play money %d after the refusal, want 0", b)
	}
}

// TestDemoBalancePerPlayerAndDay: play money is one balance per player and Tunis day across every game (0014's time
// was per game), another player's is their own, and the next day starts at 100 TND again.
func TestDemoBalancePerPlayerAndDay(t *testing.T) {
	w := casinotest.NewWorld(t)
	slots, crash := sitDemo(w, w.Yassine, "bulldog-bonanza"), sitDemo(w, w.Yassine, "crash-kennel")
	wantBalance(t, "a stake on one game", slots.debit("d-1", "r-1", 30_000), 70_000)
	wantBalance(t, "the other game's balance", crash.balanceCall(), 70_000)
	if b := playMoney(t, w, w.Yassine); b != 70_000 {
		t.Errorf("GET /api/me/demo-balance: %d, want 70000", b)
	}
	wantBalance(t, "another player", sitDemo(w, w.Nour, "bulldog-bonanza").balanceCall(), 100_000)
	w.Clock.Add(24 * time.Hour)
	wantBalance(t, "the next day", sitDemo(w, w.Yassine, "bulldog-bonanza").balanceCall(), 100_000)
	if b := playMoney(t, w, w.Yassine); b != 100_000 {
		t.Errorf("GET /api/me/demo-balance the next day: %d, want 100000", b)
	}
}

// TestDemoRoundAcrossMidnight: a round staked before Tunis midnight and won after it pays into the new day's play
// money; the stake retried after midnight answers what it answered and moves nothing.
func TestDemoRoundAcrossMidnight(t *testing.T) {
	w := casinotest.NewWorld(t)
	_, midnight := tunis.Bounds(tunis.DayOf(w.Clock.Now()))
	w.Clock.Add(midnight.Add(-10 * time.Second).Sub(w.Clock.Now()))
	s := sitDemo(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a stake at 23:59:50", s.debit("d-1", "r-1", 40_000), 60_000)
	w.Clock.Add(20 * time.Second)
	wantBalance(t, "its win after midnight", s.credit("c-1", "r-1", 10_000), 110_000)
	wantBalance(t, "the stake retried after midnight", s.debit("d-1", "r-1", 40_000), 60_000)
	if b := playMoney(t, w, w.Yassine); b != 110_000 {
		t.Errorf("the new day's play money %d, want 110000", b)
	}
}

// TestDemoRetriesAnswerStored: each demo call sent again answers its stored balance and moves nothing; the same ID
// with other content is refused.
func TestDemoRetriesAnswerStored(t *testing.T) {
	w := casinotest.NewWorld(t)
	s := sitDemo(w, w.Yassine, "bulldog-bonanza")
	calls := []struct {
		what    string
		call    func() casinotest.HookReply
		balance int64
	}{
		{"a stake", func() casinotest.HookReply { return s.debit("d-1", "r-1", 10_000) }, 90_000},
		{"a win", func() casinotest.HookReply { return s.credit("c-1", "r-1", 5_000) }, 95_000},
		{"another stake", func() casinotest.HookReply { return s.debit("d-2", "r-2", 10_000) }, 85_000},
		{"its rollback", func() casinotest.HookReply { return s.rollback("rb-2", "d-2") }, 95_000},
	}
	for _, c := range calls {
		wantBalance(t, c.what, c.call(), c.balance)
	}
	for _, c := range calls {
		wantBalance(t, c.what+" again", c.call(), c.balance)
	}
	if b := playMoney(t, w, w.Yassine); b != 95_000 {
		t.Errorf("play money %d after the retries, want 95000", b)
	}
	for what, r := range map[string]casinotest.HookReply{
		"a stake's ID with another amount": s.debit("d-1", "r-1", 20_000),
		"a win's ID as a stake":            s.debit("c-1", "r-1", 5_000),
		"a stake's ID as a win":            s.credit("d-1", "r-1", 10_000),
	} {
		want(t, what, r, http.StatusConflict, "CONFLICT")
		if d, _ := r.Body["details"].(map[string]any); d["reason"] != "TXN_MISMATCH" {
			t.Errorf("%s: %s, want TXN_MISMATCH", what, r.Raw)
		}
	}
}

// TestDemoRollbackRules: as the real wallet's: a rollback before its stake refuses the stake when it comes, a settled
// round's stake isn't given back, a win needs a stake in its round, and a stake is given back once.
func TestDemoRollbackRules(t *testing.T) {
	w := casinotest.NewWorld(t)
	s := sitDemo(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a rollback before its stake", s.rollback("rb-1", "d-1"), 100_000)
	r := s.debit("d-1", "r-1", 10_000)
	if d, _ := r.Body["details"].(map[string]any); r.Status != http.StatusConflict || d["reason"] != "TXN_CANCELLED" {
		t.Errorf("the stake after its rollback: %d %s, want 409 TXN_CANCELLED", r.Status, r.Raw)
	}
	s.debit("d-2", "r-2", 10_000)
	s.credit("c-2", "r-2", 0)
	r = s.rollback("rb-2", "d-2")
	if d, _ := r.Body["details"].(map[string]any); r.Status != http.StatusConflict || d["reason"] != "ROUND_SETTLED" {
		t.Errorf("a settled round's rollback: %d %s, want 409 ROUND_SETTLED", r.Status, r.Raw)
	}
	r = s.credit("c-9", "r-9", 5_000)
	if d, _ := r.Body["details"].(map[string]any); r.Status != http.StatusNotFound || d["reason"] != "ROUND_NOT_FOUND" {
		t.Errorf("a win with no stake: %d %s, want 404 ROUND_NOT_FOUND", r.Status, r.Raw)
	}
	wantBalance(t, "a stake", s.debit("d-3", "r-3", 7_000), 83_000)
	wantBalance(t, "its rollback", s.rollback("rb-3", "d-3"), 90_000)
	wantBalance(t, "another rollback of it", s.rollback("rb-3b", "d-3"), 90_000)
	r = s.credit("c-3", "r-3", 1_000)
	if r.Status != http.StatusNotFound {
		t.Errorf("a win in a round whose stake was given back: %d %s, want 404", r.Status, r.Raw)
	}
}

// TestDemoRollbackWithoutSession: a rollback whose token names no session still finds a demo stake and gives it back
// in play money only; one that comes before an unknown stake is kept (in the real table, as it can't be told apart),
// and the demo stake arriving late is refused.
func TestDemoRollbackWithoutSession(t *testing.T) {
	w := casinotest.NewWorld(t)
	s := sitDemo(w, w.Yassine, "bulldog-bonanza")
	lost := table{w: w, token: "no-such-session", gameID: s.gameID}
	wantBalance(t, "a demo stake", s.debit("d-1", "r-1", 10_000), 90_000)
	wantBalance(t, "its rollback, no session", lost.rollback("rb-1", "d-1"), 100_000)
	wantBalance(t, "that rollback again", lost.rollback("rb-1", "d-1"), 100_000)
	if n := w.Count(`SELECT count(*) FROM casino_wallet_txns`); n != 0 {
		t.Errorf("a demo stake's rollback wrote %d casino wallet transactions", n)
	}
	lost.rollback("rb-2", "d-2")
	r := s.debit("d-2", "r-2", 10_000)
	if d, _ := r.Body["details"].(map[string]any); r.Status != http.StatusConflict || d["reason"] != "TXN_CANCELLED" {
		t.Errorf("a demo stake after its rollback (no session): %d %s, want 409 TXN_CANCELLED", r.Status, r.Raw)
	}
	if b := playMoney(t, w, w.Yassine); b != 100_000 {
		t.Errorf("play money %d, want 100000", b)
	}
}

// TestDemoIgnoresSaferGambling: a break, a self-exclusion or a reached loss limit doesn't stop demo play, and demo
// stakes don't count toward the loss limit.
func TestDemoIgnoresSaferGambling(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 100_000)
	w.Exec(`INSERT INTO safer_settings (player_id, loss_limit_period, loss_limit) VALUES ($1, 'day', 20000)`, w.Yassine.ID)
	wantBalance(t, "a demo stake past the loss limit", sitDemo(w, w.Yassine, "bulldog-bonanza").debit("d-1", "r-1", 50_000), 50_000)
	wantBalance(t, "a real stake within the limit after it", sit(w, w.Yassine, "bulldog-bonanza").debit("d-2", "r-2", 15_000), 85_000)

	n := sitDemo(w, w.Nour, "bulldog-bonanza")
	w.Exec(`INSERT INTO safer_settings (player_id, break_until) VALUES ($1, $2)`, w.Nour.ID, w.Clock.Now().Add(7*24*time.Hour))
	wantBalance(t, "a demo stake on a break", n.debit("d-3", "r-3", 1_000), 99_000)
	w.Exec(`UPDATE safer_settings SET excluded_until = $2 WHERE player_id = $1`, w.Nour.ID, w.Clock.Now().Add(30*24*time.Hour))
	wantBalance(t, "a demo stake while self-excluded", n.debit("d-4", "r-4", 1_000), 98_000)
}

// TestPausedLetsDemoPlay (spec 2026-12-05 § C): at this month's maximum winnings a real-money launch is refused until
// the 1st, while demo play still launches and plays.
func TestPausedLetsDemoPlay(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 50_000)
	w.Exec(`INSERT INTO monthly_payouts (player_id, month, paid) VALUES ($1, $2, $3)`, w.Yassine.ID, maxwin.Month(w.Clock.Now()), int64(maxwin.Cap))
	r := w.As(w.Yassine).Do(http.MethodPost, "/api/games/bulldog-bonanza/launch", map[string]any{"mode": "real", "language": "en"}, "")
	if r.Status != http.StatusConflict || r.Body["code"] != "MONTHLY_MAX_REACHED" {
		t.Errorf("a real launch at the monthly maximum: %d %s, want 409 MONTHLY_MAX_REACHED", r.Status, r.Raw)
	}
	s := sitDemo(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a demo stake at the monthly maximum", s.debit("d-1", "r-1", 10_000), 90_000)
}
