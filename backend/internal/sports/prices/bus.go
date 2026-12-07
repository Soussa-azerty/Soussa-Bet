// Package prices carries the sports price book from the ingestion worker to every API instance (spec §6.4): the
// bus of price changes (PostgreSQL LISTEN/NOTIFY; NATS if the load test asks for it) and each instance's cache.
package prices

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/money"
)

// PriceChange is one change on the bus, in our ids: an outcome's new price, or, with Outcome 0, its market's new
// status. Versions only go up; a price with a version the cache already has or passed is stale.
type PriceChange struct {
	Event   int64           `json:"e"`
	Market  int64           `json:"m"`
	Outcome int64           `json:"o,omitempty"`
	Odds    money.OddsCenti `json:"p,omitempty"`
	Version int64           `json:"v,omitempty"`
	Status  string          `json:"s,omitempty"` // open or suspended
}

// Bus carries price changes from the one ingestion worker to every API instance. Publish with no changes is a
// keepalive: it tells subscribers the worker is alive.
type Bus interface {
	Publish(ctx context.Context, changes []PriceChange) error
	// Subscribe follows the bus from now on. The channel closes when the subscription is lost: subscribe again,
	// then reload the snapshot.
	Subscribe(ctx context.Context) (<-chan []PriceChange, error)
}

// maxPayload: PostgreSQL refuses a NOTIFY payload of 8000 bytes or more.
const maxPayload = 7999

// PG is the Bus on PostgreSQL's NOTIFY channel "prices".
type PG struct{ Pool *pgxpool.Pool }

// Publish sends changes as JSON arrays, as many as their size needs, in order.
func (b *PG) Publish(ctx context.Context, changes []PriceChange) error {
	q := New(b.Pool)
	for _, p := range chunks(changes) {
		if err := q.Notify(ctx, p); err != nil {
			return fmt.Errorf("prices: notify: %w", err)
		}
	}
	return nil
}

// chunks encodes changes as JSON arrays of at most maxPayload bytes; no changes is one empty array.
func chunks(changes []PriceChange) []string {
	var out []string
	buf := []byte{'['}
	for _, c := range changes {
		js, _ := json.Marshal(c) // integers and a string: it can't fail
		if len(buf) > 1 && len(buf)+1+len(js)+1 > maxPayload {
			out = append(out, string(append(buf, ']')))
			buf = []byte{'['}
		}
		if len(buf) > 1 {
			buf = append(buf, ',')
		}
		buf = append(buf, js...)
	}
	return append(out, string(append(buf, ']')))
}

// Subscribe LISTENs on a connection of its own, taken out of the pool for as long as the subscription lasts.
func (b *PG) Subscribe(ctx context.Context) (<-chan []PriceChange, error) {
	pooled, err := b.Pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("prices: connection: %w", err)
	}
	conn := pooled.Hijack() // LISTEN belongs to the session: it never goes back to the pool
	if err := New(conn).Listen(ctx); err != nil {
		_ = conn.Close(context.Background())
		return nil, fmt.Errorf("prices: listen: %w", err)
	}
	out := make(chan []PriceChange)
	go func() {
		defer close(out)
		defer func() { _ = conn.Close(context.Background()) }()
		for {
			note, err := conn.WaitForNotification(ctx)
			if err != nil {
				return
			}
			var changes []PriceChange
			if err := json.Unmarshal([]byte(note.Payload), &changes); err != nil {
				return // not a batch of ours: the subscriber starts over from the snapshot
			}
			select {
			case out <- changes:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}
