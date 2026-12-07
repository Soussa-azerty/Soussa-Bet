//go:build integration

package settlement_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// listenBets LISTENs on realtime's channel; the function it returns gives the bet events sent since, as
// "<topic> <data>".
func listenBets(t *testing.T, pool *pgxpool.Pool) func() []string {
	t.Helper()
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Release)
	if _, err = conn.Exec(ctx, `LISTEN realtime`); err != nil {
		t.Fatal(err)
	}
	return func() []string {
		var got []string
		for {
			wait, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
			n, err := conn.Conn().WaitForNotification(wait)
			cancel()
			if err != nil {
				return got
			}
			var e struct {
				T, E string
				D    json.RawMessage
			}
			if err := json.Unmarshal([]byte(n.Payload), &e); err != nil {
				t.Fatalf("payload %s: %v", n.Payload, err)
			}
			if e.E == "bet" {
				got = append(got, e.T+" "+string(e.D))
			}
		}
	}
}

// Settling a bet tells its player's streams (realtime's "bet" event on bets:<player>); a result that changes nothing
// tells nobody.
func TestSettlementSendsBetEvents(t *testing.T) {
	w := newWorld(t)
	ref := w.bet(w.yassine, 10_000, pick{"m1/1", 172})
	events := listenBets(t, w.pool)
	w.apply(result("m1", 1, "1"))
	topic := "bets:" + strconv.FormatInt(w.yassine.ID, 10)
	if got := events(); len(got) != 1 || got[0] != topic+` {"ref":"`+ref+`","status":"won"}` {
		t.Errorf("events %q, want the bet won on %s", got, topic)
	}
	w.apply(result("m1", 1, "1"))
	if got := events(); len(got) != 0 {
		t.Errorf("a repeated result sent %q", got)
	}
}
