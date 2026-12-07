//go:build integration

package wallet_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"soussabet/backend/internal/casino/casinotest"
	"soussabet/backend/internal/money"
)

// dropTier adds a tier of the week that started at start, due at dropAt.
func dropTier(w *casinotest.World, tier string, amount money.Millimes, start, dropAt time.Time) {
	w.T.Helper()
	w.Exec(`INSERT INTO jackpot_drops (tier, amount, starts_at, ends_at, drop_at, set_by) VALUES ($1, $2, $3, $4, $5, $6)`,
		tier, int64(amount), start, start.Add(7*24*time.Hour), dropAt, w.Owner.ID)
}

// due adds a tier of the running week whose drop moment passed ago before now.
func due(w *casinotest.World, tier string, amount money.Millimes, ago time.Duration) {
	w.T.Helper()
	dropTier(w, tier, amount, w.Clock.Now().Add(-24*time.Hour), w.Clock.Now().Add(-ago))
}

func jackpotWins(w *casinotest.World) int {
	return w.Count(`SELECT count(*) FROM ledger_txns WHERE kind = 'jackpot_win'`)
}

// TestJackpotPaidOnAStake (casino extras, piece 3): the first real stake at or after a tier's drop moment wins it,
// paid to the winner's cash in the stake's own transaction, with a notification and a live event. The ledger entry
// names the jackpot product and no game, and the prize is not a game round's win.
func TestJackpotPaidOnAStake(t *testing.T) {
	w := casinotest.NewWorld(t)
	ctx := context.Background()
	listen, err := w.Super.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer listen.Release()
	if _, err = listen.Exec(ctx, `LISTEN realtime`); err != nil {
		t.Fatal(err)
	}
	give(w, w.Yassine, "cash", 10_000)
	due(w, "minor", 50_000, time.Hour)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "the winning stake's answer holds the prize", s.debit("d-1", "r-1", 1_000), 59_000)
	if c := balance(w, w.Yassine.ID, "cash"); c != 59_000 {
		t.Errorf("cash %d, want 59000", c)
	}
	var by int64
	var game, meta string
	var linked bool
	if err = w.Pool.QueryRow(ctx, `SELECT d.won_by, g.slug, t.meta::text, d.ledger_txn_id = t.id FROM jackpot_drops d
		JOIN games g ON g.id = d.game_id JOIN ledger_txns t ON t.id = d.ledger_txn_id`).Scan(&by, &game, &meta, &linked); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(meta), &m)
	if by != w.Yassine.ID || game != "bulldog-bonanza" || !linked || m["product"] != "jackpot" || m["tier"] != "minor" || m["game"] != nil || strings.Contains(meta, "drop_at") {
		t.Errorf("the drop: won_by %d, game %s, meta %s", by, game, meta)
	}
	var topic, template, data string
	if err = w.Pool.QueryRow(ctx, `SELECT topic, template, data::text FROM notifications WHERE player_id = $1`, w.Yassine.ID).Scan(&topic, &template, &data); err != nil {
		t.Fatal(err)
	}
	if topic != "money" || template != "jackpot_won" || data != `{"tier": "minor", "amountMillimes": 50000}` {
		t.Errorf("notification %s %s %s", topic, template, data)
	}
	if n := w.Count(`SELECT count(*) FROM game_rounds WHERE stake = 1000 AND win = 0`); n != 1 {
		t.Errorf("the stake's round counts the prize as a game win (%d plain rounds)", n)
	}
	// The live event the celebration listens for, on the winner's own topic.
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		n, err := listen.Conn().WaitForNotification(deadline)
		if err != nil {
			t.Fatalf("no live jackpot event: %v", err)
		}
		if strings.Contains(n.Payload, `"e":"notification"`) {
			if !strings.Contains(n.Payload, `"t":"notifications:`) || !strings.Contains(n.Payload, `"type":"jackpot"`) || !strings.Contains(n.Payload, `"amountMillimes":50000`) {
				t.Errorf("live event %s", n.Payload)
			}
			break
		}
	}
}

// TestJackpotWaitsForItsDrop: a stake before the drop moment wins nothing; the first one after it does.
func TestJackpotWaitsForItsDrop(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	dropTier(w, "major", 30_000, w.Clock.Now().Add(-time.Hour), w.Clock.Now().Add(time.Hour))
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "before the drop", s.debit("d-1", "r-1", 1_000), 9_000)
	w.Clock.Add(2 * time.Hour)
	wantBalance(t, "after it", s.debit("d-2", "r-2", 1_000), 38_000)
}

// TestJackpotPaysCashAfterDebt: a stake from bonus still wins cash; a player in debt repays it first, as every credit.
func TestJackpotPaysCashAfterDebt(t *testing.T) {
	w := casinotest.NewWorld(t)
	grantBonus(w, w.Yassine, 5_000, 100_000)
	post(w, walletID(w, w.Yassine.ID, "debt"), walletID(w, 0, "house"), 3_000)
	due(w, "minor", 10_000, time.Hour)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a bonus stake wins cash", s.debit("d-1", "r-1", 1_000), 11_000)
	if c, b, d := balance(w, w.Yassine.ID, "cash"), balance(w, w.Yassine.ID, "bonus"), balance(w, w.Yassine.ID, "debt"); c != 7_000 || b != 4_000 || d != 0 {
		t.Errorf("cash %d, bonus %d, debt %d; want 7000, 4000, 0", c, b, d)
	}
}

// TestOneStakeOneJackpotTier: with both tiers due, a stake wins the earlier one only and the next stake the other.
func TestOneStakeOneJackpotTier(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	due(w, "major", 40_000, time.Hour)
	due(w, "minor", 20_000, 2*time.Hour)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "the earlier drop first", s.debit("d-1", "r-1", 1_000), 29_000)
	wantBalance(t, "the other next", s.debit("d-2", "r-2", 1_000), 68_000)
	wantBalance(t, "then nothing", s.debit("d-3", "r-3", 1_000), 67_000)
}

// TestRetriedDebitPaysJackpotOnce: the aggregator's retry answers the stored balance and pays nothing again.
func TestRetriedDebitPaysJackpotOnce(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	due(w, "minor", 5_000, time.Hour)
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "the stake", s.debit("d-1", "r-1", 1_000), 14_000)
	wantBalance(t, "its retry", s.debit("d-1", "r-1", 1_000), 14_000)
	if n := jackpotWins(w); n != 1 {
		t.Errorf("%d jackpot payments, want 1", n)
	}
}

// TestDemoNeverWinsJackpot: a demo stake leaves a due tier unwon (spec Anti-goal).
func TestDemoNeverWinsJackpot(t *testing.T) {
	w := casinotest.NewWorld(t)
	due(w, "minor", 5_000, time.Hour)
	s := sitDemo(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a demo stake", s.debit("d-1", "r-1", 1_000), 99_000)
	if n := w.Count(`SELECT count(*) FROM jackpot_drops WHERE won_at IS NULL`); n != 1 || jackpotWins(w) != 0 {
		t.Errorf("a demo stake won the jackpot (%d unwon, %d payments)", n, jackpotWins(w))
	}
}

// TestUnwonJackpotStaysDue: a tier nobody played for by the week's end goes to the next stake, whatever the week.
func TestUnwonJackpotStaysDue(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	start := w.Clock.Now().Add(-10 * 24 * time.Hour)
	dropTier(w, "major", 25_000, start, start.Add(time.Hour))
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "a leftover tier", s.debit("d-1", "r-1", 1_000), 34_000)
}

// TestConcurrentStakesOneJackpot: two players staking at once win one due tier exactly once.
func TestConcurrentStakesOneJackpot(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	give(w, w.Nour, "cash", 10_000)
	due(w, "minor", 50_000, time.Hour)
	tables := []table{sit(w, w.Yassine, "bulldog-bonanza"), sit(w, w.Nour, "bulldog-bonanza")}
	var wg sync.WaitGroup
	for i, s := range tables {
		wg.Go(func() {
			if r := s.debit([]string{"d-y", "d-n"}[i], []string{"r-y", "r-n"}[i], 1_000); r.Status != 200 {
				t.Errorf("stake %d: %d %s", i, r.Status, r.Raw)
			}
		})
	}
	wg.Wait()
	total := balance(w, w.Yassine.ID, "cash") + balance(w, w.Nour.ID, "cash")
	if jackpotWins(w) != 1 || total != 68_000 {
		t.Errorf("%d payments, cash together %d; want 1 and 68000", jackpotWins(w), total)
	}
}

// round adds a round of Nour's on Bulldog Bonanza with the stake and status given, started at at.
func round(w *casinotest.World, id string, stake int64, status string, at time.Time) {
	w.T.Helper()
	w.Exec(`INSERT INTO game_rounds (provider, round_id, player_id, game_id, stake, win, status, created_at, updated_at)
		VALUES ('fake', $1, $2, (SELECT id FROM games WHERE slug = 'bulldog-bonanza'), $3, 0, $4, $5, $5)`, id, w.Nour.ID, stake, status, at)
}

func paid(w *casinotest.World) int64 {
	w.T.Helper()
	var p int64
	if err := w.Pool.QueryRow(context.Background(), `SELECT paid FROM jackpot_drops WHERE won_at IS NOT NULL`).Scan(&p); err != nil {
		w.T.Fatal(err)
	}
	return p
}

// TestJackpotGrowsWithStakes (player site refresh, piece B): the tier pays its starting amount plus its share of the
// real-money stakes in its week, the winning stake included; cancelled rounds and rounds before the week don't count.
func TestJackpotGrowsWithStakes(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	due(w, "minor", 50_000, time.Hour)
	w.Exec(`UPDATE jackpot_drops SET stake_share_ppm = 2500`)
	now := w.Clock.Now()
	round(w, "n-1", 400_000, "settled", now.Add(-2*time.Hour))
	round(w, "n-2", 900_000, "cancelled", now.Add(-2*time.Hour))
	round(w, "n-3", 800_000, "settled", now.Add(-48*time.Hour)) // before the week
	s := sit(w, w.Yassine, "bulldog-bonanza")
	// (400 000 + 1 000) × 0.25 % = 1 002.5, floored: 51 002 paid.
	wantBalance(t, "the grown prize", s.debit("d-1", "r-1", 1_000), 10_000-1_000+51_002)
	if p := paid(w); p != 51_002 {
		t.Errorf("paid %d, want 51002", p)
	}
	var data string
	if err := w.Pool.QueryRow(context.Background(), `SELECT data::text FROM notifications WHERE player_id = $1`, w.Yassine.ID).Scan(&data); err != nil {
		t.Fatal(err)
	}
	if data != `{"tier": "minor", "amountMillimes": 51002}` {
		t.Errorf("notification %s", data)
	}
}

// TestLeftoverJackpotStopsGrowingAtItsWeekEnd: a tier unwon when its week ended keeps the share of its own week's
// stakes only.
func TestLeftoverJackpotStopsGrowingAtItsWeekEnd(t *testing.T) {
	w := casinotest.NewWorld(t)
	give(w, w.Yassine, "cash", 10_000)
	now := w.Clock.Now()
	start := now.Add(-9 * 24 * time.Hour) // ended two days ago
	dropTier(w, "minor", 50_000, start, start.Add(time.Hour))
	w.Exec(`UPDATE jackpot_drops SET stake_share_ppm = 10000`)
	round(w, "n-1", 100_000, "settled", start.Add(2*time.Hour))
	round(w, "n-2", 500_000, "settled", now.Add(-time.Hour)) // after its week
	s := sit(w, w.Yassine, "bulldog-bonanza")
	wantBalance(t, "the leftover prize", s.debit("d-1", "r-1", 1_000), 10_000-1_000+51_000)
	if p := paid(w); p != 51_000 {
		t.Errorf("paid %d, want 51000", p)
	}
}
