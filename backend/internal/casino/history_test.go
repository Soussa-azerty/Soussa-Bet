//go:build integration

package casino_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/casino/casinotest"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// play is a player's authenticated session on a game.
type play struct {
	w      *casinotest.World
	token  string
	gameID string
}

func sitAt(w *casinotest.World, p accounts.Account, slug string) play {
	w.T.Helper()
	token := w.Launch(w.As(p), slug)
	if r := w.Hook(casino.Callback{Op: casino.OpAuthenticate, Token: token, GameID: "fake-" + slug}); r.Status != http.StatusOK {
		w.T.Fatalf("authenticate %s: %d %s", slug, r.Status, r.Raw)
	}
	return play{w: w, token: token, gameID: "fake-" + slug}
}

// round plays a whole round: its debit, then its credit (more can add the crash multipliers).
func (p play) round(id string, stake, win money.Millimes, more ...func(*casino.Callback)) {
	p.w.T.Helper()
	if r := p.w.Hook(casino.Callback{Op: casino.OpDebit, Token: p.token, TxnID: id + "-d", RoundID: id, GameID: p.gameID, Amount: stake}); r.Status != http.StatusOK {
		p.w.T.Fatalf("debit %s: %d %s", id, r.Status, r.Raw)
	}
	c := casino.Callback{Op: casino.OpCredit, Token: p.token, TxnID: id + "-c", RoundID: id, GameID: p.gameID, Amount: win}
	for _, m := range more {
		m(&c)
	}
	if r := p.w.Hook(c); r.Status != http.StatusOK {
		p.w.T.Fatalf("credit %s: %d %s", id, r.Status, r.Raw)
	}
}

func fund(w *casinotest.World, p accounts.Account, amount money.Millimes) {
	w.T.Helper()
	err := db.WithTx(context.Background(), w.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var mint, cash int64
		if err := tx.QueryRow(context.Background(), `SELECT (SELECT id FROM wallets WHERE kind = 'mint'),
			(SELECT id FROM wallets WHERE account_id = $1 AND kind = 'cash')`, p.ID).Scan(&mint, &cash); err != nil {
			return err
		}
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: ledger.KindTopUp, Prefix: ledger.PrefixTP,
			Legs: []ledger.Leg{{WalletID: mint, Amount: -amount}, {WalletID: cash, Amount: amount}}})
		return err
	})
	if err != nil {
		w.T.Fatal(err)
	}
}

func rounds(t *testing.T, b *authtest.Browser, q url.Values) authtest.Reply {
	t.Helper()
	r := b.Do(http.MethodGet, "/api/me/game-rounds?"+q.Encode(), nil, "")
	if r.Status != http.StatusOK {
		t.Fatalf("GET /api/me/game-rounds?%s: %d %s", q.Encode(), r.Status, r.Raw)
	}
	return r
}

func roundIDs(r authtest.Reply) []string {
	items, _ := r.Body["items"].([]any)
	var out []string
	for _, it := range items {
		m, _ := it.(map[string]any)
		s, _ := m["round"].(string)
		out = append(out, s)
	}
	return out
}

// tunisToday is the Tunis day of the world's clock, as the API's from and to take it.
func tunisToday(w *casinotest.World) string {
	return w.Clock.Now().In(time.FixedZone("Tunis", 3600)).Format(time.DateOnly)
}

// TestRoundsLeaveOutKindsNotOffered (Session 22): a round of a kind the casino no longer offers (virtuals, dropped in
// M10; kept by a database from before) isn't listed, counted or totalled, so the history only answers kinds it knows.
func TestRoundsLeaveOutKindsNotOffered(t *testing.T) {
	w := casinotest.NewWorld(t)
	fund(w, w.Yassine, 50_000)
	sitAt(w, w.Yassine, "bulldog-bonanza").round("s-1", 2_000, 0)
	// casinotest can't stop at migration 10, so this database is put in the state 0011 leaves an older one in: its
	// virtual game kept (disabled) under a NOT VALID CHECK that no longer takes 'virtual'.
	w.Exec(`ALTER TABLE games DROP CONSTRAINT games_kind_check`)
	w.Exec(`INSERT INTO games (provider, provider_game_id, slug, title, studio, kind, rtp_variants, rtp_bp, synced_at, enabled)
		VALUES ('fake', 'old-v', 'old-v', 'Old Virtual', '[Provider]', 'virtual', '{9600}', 9600, now(), false)`)
	w.Exec(`ALTER TABLE games ADD CONSTRAINT games_kind_check CHECK (kind IN ('slots', 'crash', 'table', 'jackpot', 'live')) NOT VALID`)
	w.Exec(`INSERT INTO game_rounds (provider, round_id, player_id, game_id, stake, win, status, created_at)
		SELECT 'fake', 'v-1', $1, id, 1000, 0, 'settled', $2 FROM games WHERE slug = 'old-v'`, w.Yassine.ID, w.Clock.Now())
	r := w.As(w.Yassine).Do(http.MethodGet, "/api/me/game-rounds", nil, "")
	items, _ := r.Body["items"].([]any)
	counts, _ := r.Body["counts"].(map[string]any)
	totals, _ := r.Body["totals"].(map[string]any)
	if r.Status != http.StatusOK || len(items) != 1 || counts["virtual"] != nil || casinotest.Num(totals["stakeMillimes"]) != 2_000 {
		t.Errorf("GET /api/me/game-rounds: %d %s, want only the slots round", r.Status, r.Raw)
	}
}

// TestRoundsListTunisPeriods (plan Task 10.7): a player's rounds, newest first, by Tunis day (23:30 UTC is already the
// next day in Tunis) and by kind, with the period's totals and its count per kind, paged; never another player's.
func TestRoundsListTunisPeriods(t *testing.T) {
	w := casinotest.NewWorld(t)
	fund(w, w.Yassine, 100_000)
	fund(w, w.Nour, 100_000)
	at := func(utc string) {
		when, _ := time.Parse(time.RFC3339, utc)
		w.Clock.Add(when.Sub(w.Clock.Now()))
	}
	at("2026-11-22T22:30:00Z") // 23:30 on the 22nd in Tunis
	slots := sitAt(w, w.Yassine, "bulldog-bonanza")
	slots.round("s-1", 2_000, 0)
	at("2026-11-22T23:30:00Z") // 00:30 on the 23rd in Tunis
	slots.round("s-2", 2_000, 6_400)
	at("2026-11-22T23:31:00Z")
	sitAt(w, w.Yassine, "crash-kennel").round("c-1", 5_000, 0)
	at("2026-11-22T23:32:00Z")
	sitAt(w, w.Yassine, "mega-bone").round("j-1", 1_000, 0)
	sitAt(w, w.Nour, "bulldog-bonanza").round("n-1", 3_000, 0)

	yassine := w.As(w.Yassine)
	r := rounds(t, yassine, url.Values{"from": {"2026-11-23"}, "to": {"2026-11-23"}})
	if got := roundIDs(r); !slices.Equal(got, []string{"j-1", "c-1", "s-2"}) {
		t.Errorf("the 23rd: %v, want j-1, c-1, s-2 (newest first, not Nour's)", got)
	}
	totals, _ := r.Body["totals"].(map[string]any)
	if casinotest.Num(totals["stakeMillimes"]) != 8_000 || casinotest.Num(totals["winMillimes"]) != 6_400 || casinotest.Num(totals["rounds"]) != 3 {
		t.Errorf("the 23rd's totals: %v, want 8000 staked, 6400 won, 3 rounds", totals)
	}
	counts, _ := r.Body["counts"].(map[string]any)
	if casinotest.Num(counts["slots"]) != 1 || casinotest.Num(counts["crash"]) != 1 || casinotest.Num(counts["jackpot"]) != 1 || counts["live"] != nil {
		t.Errorf("the 23rd's counts by kind: %v", counts)
	}
	if got := roundIDs(rounds(t, yassine, url.Values{"from": {"2026-11-22"}, "to": {"2026-11-22"}})); !slices.Equal(got, []string{"s-1"}) {
		t.Errorf("the 22nd: %v, want s-1", got)
	}
	both := url.Values{"from": {"2026-11-22"}, "to": {"2026-11-23"}, "type": {"slots", "jackpot"}}
	r = rounds(t, yassine, both)
	if got := roundIDs(r); !slices.Equal(got, []string{"j-1", "s-2", "s-1"}) {
		t.Errorf("slots and jackpots over both days: %v", got)
	}
	if totals, _ := r.Body["totals"].(map[string]any); casinotest.Num(totals["rounds"]) != 3 {
		t.Errorf("the filtered totals: %v, want 3 rounds", totals)
	}
	var paged []string
	q := url.Values{"from": {"2026-11-22"}, "to": {"2026-11-23"}, "limit": {"2"}}
	for range 5 {
		r := rounds(t, yassine, q)
		paged = append(paged, roundIDs(r)...)
		next, _ := r.Body["nextCursor"].(string)
		if next == "" {
			break
		}
		q.Set("cursor", next)
	}
	if !slices.Equal(paged, []string{"j-1", "c-1", "s-2", "s-1"}) {
		t.Errorf("paged by 2: %v", paged)
	}
	for _, bad := range []string{"type=bingo", "type=virtual", "from=2026-11-23&to=2026-11-01", "from=yesterday", "limit=0", "cursor=x"} {
		if r := yassine.Do(http.MethodGet, "/api/me/game-rounds?"+bad, nil, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("%s: %d %s, want 400 VALIDATION", bad, r.Status, r.Raw)
		}
	}
	if r := w.Anon().Do(http.MethodGet, "/api/me/game-rounds", nil, ""); r.Status != http.StatusUnauthorized {
		t.Errorf("a visitor: %d, want 401", r.Status)
	}
}

// TestRoundTotalsMatchLedger (plan Task 10.7): what the history says was staked and won is what the ledger moved for
// the player's games, rollbacks included.
func TestRoundTotalsMatchLedger(t *testing.T) {
	w := casinotest.NewWorld(t)
	fund(w, w.Yassine, 100_000)
	s := sitAt(w, w.Yassine, "bulldog-bonanza")
	s.round("r-1", 4_000, 10_000)
	s.round("r-2", 6_000, 0)
	if r := w.Hook(casino.Callback{Op: casino.OpDebit, Token: s.token, TxnID: "r-3-d", RoundID: "r-3", GameID: s.gameID, Amount: 5_000}); r.Status != http.StatusOK {
		t.Fatal(r.Raw)
	}
	if r := w.Hook(casino.Callback{Op: casino.OpRollback, Token: s.token, TxnID: "r-3-x", RefTxnID: "r-3-d", GameID: s.gameID}); r.Status != http.StatusOK {
		t.Fatal(r.Raw)
	}
	today := tunisToday(w)
	r := rounds(t, w.As(w.Yassine), url.Values{"from": {today}, "to": {today}})
	totals, _ := r.Body["totals"].(map[string]any)
	stake, win := casinotest.Num(totals["stakeMillimes"]), casinotest.Num(totals["winMillimes"])
	var net int64
	if err := w.Pool.QueryRow(context.Background(), `SELECT coalesce(sum(e.amount), 0)::bigint FROM ledger_entries e
		JOIN ledger_txns t ON t.id = e.txn_id JOIN wallets wl ON wl.id = e.wallet_id
		WHERE wl.account_id = $1 AND t.ref LIKE 'GR-%'`, w.Yassine.ID).Scan(&net); err != nil {
		t.Fatal(err)
	}
	if stake != 10_000 || win != 10_000 || win-stake != net {
		t.Errorf("history: staked %d, won %d; ledger net %d; want 10000, 10000 and a net of 0 (the rolled-back stake isn't counted)", stake, win, net)
	}
	if n := len(roundIDs(r)); n != 3 {
		t.Errorf("%d rounds listed, want 3 (the cancelled one too, at 0)", n)
	}
}

// TestCrashRoundShowsMultiplier (plan Task 10.7): a crash round shows the multiplier the player cashed out at, or the
// one it crashed at, when the aggregator sends them; other rounds show none.
func TestCrashRoundShowsMultiplier(t *testing.T) {
	w := casinotest.NewWorld(t)
	fund(w, w.Yassine, 100_000)
	crash := sitAt(w, w.Yassine, "crash-kennel")
	crash.round("c-1", 5_000, 9_250, func(c *casino.Callback) { c.CashedOutCenti = 185 })
	crash.round("c-2", 5_000, 0, func(c *casino.Callback) { c.CrashedCenti = 112 })
	sitAt(w, w.Yassine, "bulldog-bonanza").round("s-1", 2_000, 0)
	today := tunisToday(w)
	r := rounds(t, w.As(w.Yassine), url.Values{"from": {today}, "to": {today}})
	byID := map[string]map[string]any{}
	items, _ := r.Body["items"].([]any)
	for _, it := range items {
		m, _ := it.(map[string]any)
		id, _ := m["round"].(string)
		byID[id] = m
	}
	if c := byID["c-1"]; c["cashedOutAt"] != "1.85" || c["crashedAt"] != nil || c["kind"] != "crash" || c["game"] != "Crash Kennel" ||
		c["slug"] != "crash-kennel" || casinotest.Num(c["stakeMillimes"]) != 5_000 || casinotest.Num(c["winMillimes"]) != 9_250 {
		t.Errorf("a cashed-out crash round: %v", c)
	}
	if c := byID["c-2"]; c["crashedAt"] != "1.12" || c["cashedOutAt"] != nil {
		t.Errorf("a crashed round: %v", c)
	}
	if s := byID["s-1"]; s["crashedAt"] != nil || s["cashedOutAt"] != nil || s["at"] == nil {
		t.Errorf("a slots round: %v", s)
	}
}
