package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// note is an event on its way from the transaction that made it to every instance's hub, as PostgreSQL's
// "realtime" NOTIFY channel carries it (it stays under NOTIFY's 8000 bytes: these events are small).
type note struct {
	Topic string          `json:"t"`
	Event string          `json:"e"`
	Data  json.RawMessage `json:"d"`
}

// Notify sends e to topic's streams on every API instance once db's transaction commits, and never if it rolls back:
// a player's stream may be on another instance than the request that changed their bets (Relay delivers it there).
func Notify(ctx context.Context, db DBTX, topic string, e Event) error {
	data, err := json.Marshal(e.Data)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(note{Topic: topic, Event: e.Name, Data: data})
	if err != nil {
		return err
	}
	return New(db).Notify(ctx, []string{string(payload)})
}

// Relay publishes what Notify sends (and ledger's wallet events) into this instance's Hub.
type Relay struct {
	Pool  *pgxpool.Pool
	Hub   *Hub
	Log   *slog.Logger  // nil: slog's default
	Retry time.Duration // the wait before listening again after losing the connection
}

// Run relays until ctx ends, then returns its error. Events sent while it has no connection are lost; the streams it
// feeds end every 15 minutes, and the browser reloads what it shows when it reconnects.
func (r *Relay) Run(ctx context.Context) error {
	log := r.Log
	if log == nil {
		log = slog.Default()
	}
	for {
		err := r.follow(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Warn("realtime relay: listening again", "error", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.Retry):
		}
	}
}

// follow LISTENs on a connection of its own, taken out of the pool for as long as it lasts.
func (r *Relay) follow(ctx context.Context) error {
	pooled, err := r.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("connection: %w", err)
	}
	conn := pooled.Hijack() // LISTEN belongs to the session: it never goes back to the pool
	defer func() { _ = conn.Close(context.Background()) }()
	if err := New(conn).Listen(ctx); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var msg note
		if err := json.Unmarshal([]byte(n.Payload), &msg); err != nil {
			continue // not one of ours
		}
		_ = r.Hub.Publish(msg.Topic, Event{Name: msg.Event, Data: msg.Data}) // raw JSON: it can't fail
	}
}
