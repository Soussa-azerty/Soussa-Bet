//go:build integration

package reports_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

// play posts a stake (player → house), a win or a jackpot prize (house → player) with its product's meta, as the
// casino, sports and jackpot code do.
func (w *world) play(kind ledger.Kind, player int64, amount int64, meta map[string]any) string {
	w.t.Helper()
	from, to := w.wallet(player, "cash"), w.wallet(0, "house")
	if kind != ledger.KindStake {
		from, to = to, from
	}
	var ref string
	err := db.WithTx(context.Background(), w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		txn, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: ledger.PrefixGR, Meta: meta,
			Legs: []ledger.Leg{{WalletID: from, Amount: money.Millimes(-amount)}, {WalletID: to, Amount: money.Millimes(amount)}}})
		ref = txn.Ref
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return ref
}

// addGame puts a game in the catalog (the report names a game by its title).
func (w *world) addGame(slug, title string) {
	w.t.Helper()
	if _, err := w.super.Exec(context.Background(), `INSERT INTO games (provider, provider_game_id, slug, title, studio, kind, rtp_variants, rtp_bp, synced_at)
		VALUES ('fake', 'fake-' || $1, $1, $2, 'S', 'slots', '{9600}', 9600, now())`, slug, title); err != nil {
		w.t.Fatal(err)
	}
}

func casinoMeta(game, round string) map[string]any {
	return map[string]any{"product": "casino", "game": game, "round": round}
}

// sumsOf reads a report object's amounts as "stakes/wins/ggr/rounds".
func sumsOf(v any) string {
	m, _ := v.(map[string]any)
	n := func(k string) int64 { f, _ := m[k].(float64); return int64(f) }
	return fmt.Sprintf("%d/%d/%d/%d", n("stakesMillimes"), n("winsMillimes"), n("ggrMillimes"), n("rounds"))
}

// listBy keys a report's list by one field (product, or "product:game:title").
func listBy(v any, key func(map[string]any) string) map[string]string {
	out := map[string]string{}
	list, _ := v.([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		out[key(m)] = sumsOf(m)
	}
	return out
}

func byProduct(v any) map[string]string {
	return listBy(v, func(m map[string]any) string { p, _ := m["product"].(string); return p })
}

// TestGamingByProductAndGame (casino extras, piece 6): the gaming report splits the period's play by product and by
// game (two debits of one casino round are one round; a jackpot prize is its own product, with no game), within the
// actor's subtree, and the products add up to the totals.
func TestGamingByProductAndGame(t *testing.T) {
	w := newWorld(t)
	w.addGame("bulldog-bonanza", "Bulldog Bonanza")
	w.topUp(w.p1, 100_000)
	w.topUp(w.p3, 100_000)
	w.play(ledger.KindStake, w.p1.ID, 10_000, casinoMeta("bulldog-bonanza", "r-1"))
	w.play(ledger.KindStake, w.p1.ID, 2_000, casinoMeta("bulldog-bonanza", "r-1"))
	w.play(ledger.KindWin, w.p1.ID, 4_000, casinoMeta("bulldog-bonanza", "r-1"))
	w.play(ledger.KindStake, w.p1.ID, 5_000, map[string]any{"product": "liveCasino", "game": "blackjack-vip", "round": "r-2"})
	w.play(ledger.KindStake, w.p3.ID, 3_000, map[string]any{"product": "sports"})
	w.play(ledger.KindJackpotWin, w.p1.ID, 1_000, map[string]any{"product": "jackpot", "tier": "minor"})
	w.aggregate()

	r := w.as(w.owner).Do(http.MethodGet, "/api/office/reports/gaming", nil, "")
	products := byProduct(r.Body["products"])
	want := map[string]string{"sports": "3000/0/3000/1", "casino": "12000/4000/8000/1", "liveCasino": "5000/0/5000/1", "jackpot": "0/1000/-1000/0"}
	for k, v := range want {
		if products[k] != v {
			t.Errorf("product %s: %s, want %s (%s)", k, products[k], v, r.Raw)
		}
	}
	if sumsOf(totals(r)) != "20000/5000/15000/0" {
		t.Errorf("totals %s, want 20000/5000/15000", sumsOf(totals(r)))
	}
	games := listBy(r.Body["games"], func(m map[string]any) string { return fmt.Sprint(m["product"], ":", m["game"], ":", m["title"]) })
	if len(games) != 2 || games["casino:bulldog-bonanza:Bulldog Bonanza"] != "12000/4000/8000/1" || games["liveCasino:blackjack-vip:blackjack-vip"] != "5000/0/5000/1" {
		t.Errorf("games %v", games)
	}
	// SA-02's region holds only the sports bet.
	if p := byProduct(w.as(w.sa2).Do(http.MethodGet, "/api/office/reports/gaming", nil, "").Body["products"]); p["sports"] != "3000/0/3000/1" || p["casino"] != "0/0/0/0" {
		t.Errorf("SA-02's products %v", p)
	}
}

// TestGamesBackfilledFromTheWholeLedger: the first run fills report_daily_games from the ledger's first day, past the
// daily report's 31-day catch-up; a rerun leaves the same sums.
func TestGamesBackfilledFromTheWholeLedger(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.p1, 100_000)
	old := w.play(ledger.KindStake, w.p1.ID, 7_000, casinoMeta("bulldog-bonanza", "r-old"))
	// Last month's 1st, 28 days back or more: the oldest day that always has a ledger partition (db.Migrate).
	thisMonth, _ := tunis.MonthOf(time.Now())
	then, _ := tunis.MonthOf(time.Date(thisMonth.Year, thisMonth.Month, 0, 12, 0, 0, 0, time.UTC))
	start, _ := tunis.Bounds(then)
	w.moveTo(old, start.Add(10*time.Hour))
	w.aggregate()
	w.aggregate()
	r := w.as(w.owner).Do(http.MethodGet, fmt.Sprintf("/api/office/reports/gaming?from=%s&to=%s", then, then), nil, "")
	if p := byProduct(r.Body["products"]); p["casino"] != "7000/0/7000/1" {
		t.Errorf("%s: %v (%s)", then, p, r.Raw)
	}
}

// TestGamingSeries: the trend is dense, a point per Tunis day up to 92 days and per month past that.
func TestGamingSeries(t *testing.T) {
	w := newWorld(t)
	w.topUp(w.p1, 100_000)
	w.play(ledger.KindStake, w.p1.ID, 6_000, casinoMeta("bulldog-bonanza", "r-1"))
	w.aggregate()
	today := tunis.DayOf(time.Now())
	type series struct {
		Unit   string `json:"unit"`
		Points []struct {
			Date           string `json:"date"`
			StakesMillimes int64  `json:"stakesMillimes"`
		} `json:"points"`
	}
	read := func(from tunis.Day) series {
		r := w.as(w.owner).Do(http.MethodGet, fmt.Sprintf("/api/office/reports/gaming?from=%s&to=%s", from, today), nil, "")
		var s series
		raw, _ := json.Marshal(r.Body["series"])
		_ = json.Unmarshal(raw, &s)
		return s
	}
	days := read(day(today, -13))
	if days.Unit != "day" || len(days.Points) != 14 || days.Points[13].Date != today.String() || days.Points[13].StakesMillimes != 6_000 || days.Points[0].StakesMillimes != 0 {
		t.Errorf("14 days: %+v", days)
	}
	months := read(day(today, -120))
	if months.Unit != "month" || len(months.Points) < 4 || len(months.Points) > 6 {
		t.Fatalf("120 days: %+v", months)
	}
	if last := months.Points[len(months.Points)-1]; last.Date != today.String()[:7] || last.StakesMillimes != 6_000 {
		t.Errorf("this month: %+v", last)
	}
}

// TestGameReport: one game's totals, its days and the accounts directly below, within the actor's subtree; 404 for a
// slug no game has.
func TestGameReport(t *testing.T) {
	w := newWorld(t)
	w.addGame("bulldog-bonanza", "Bulldog Bonanza")
	w.topUp(w.p1, 100_000)
	w.topUp(w.p2, 100_000)
	w.play(ledger.KindStake, w.p1.ID, 10_000, casinoMeta("bulldog-bonanza", "r-1"))
	w.play(ledger.KindWin, w.p1.ID, 15_000, casinoMeta("bulldog-bonanza", "r-1"))
	w.play(ledger.KindStake, w.p2.ID, 4_000, casinoMeta("bulldog-bonanza", "r-2"))
	w.play(ledger.KindStake, w.p2.ID, 9_000, casinoMeta("crash-kennel", "r-3"))
	w.aggregate()
	r := w.as(w.owner).Do(http.MethodGet, "/api/office/reports/games/bulldog-bonanza", nil, "")
	if r.Status != http.StatusOK || r.Body["title"] != "Bulldog Bonanza" || sumsOf(r.Body["totals"]) != "14000/15000/-1000/2" {
		t.Fatalf("owner: %d %s", r.Status, r.Raw)
	}
	if rows := rowsByID(r); sumsOf(rows[w.sa1.PublicID]) != "14000/15000/-1000/2" || sumsOf(rows[w.sa2.PublicID]) != "0/0/0/0" {
		t.Errorf("by super admin: %s", r.Raw)
	}
	if d, _ := r.Body["days"].([]any); len(d) != 1 {
		t.Errorf("days: %s", r.Raw)
	}
	if c := w.as(w.admin1).Do(http.MethodGet, "/api/office/reports/games/bulldog-bonanza", nil, ""); sumsOf(rowsByID(c)[w.p2.PublicID]) != "4000/0/4000/1" {
		t.Errorf("by player for the counter: %s", c.Raw)
	}
	if n := w.as(w.owner).Do(http.MethodGet, "/api/office/reports/games/no-such-game", nil, ""); n.Status != http.StatusNotFound {
		t.Errorf("unknown game: %d %s", n.Status, n.Raw)
	}
}
