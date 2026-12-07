//go:build integration

package prices_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/sports/prices"
)

// TestNotifyChunking (plan Task 11.3): a batch too big for one NOTIFY goes as several payloads, each under
// PostgreSQL's 8000-byte limit, and a subscriber gets every change, in order.
func TestNotifyChunking(t *testing.T) {
	super := dbtest.New(t)
	bus := &prices.PG{Pool: dbtest.AsApp(t, super)}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	raw, err := super.Acquire(ctx) // sees each payload as PostgreSQL sends it
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Release()
	if _, err = raw.Exec(ctx, "LISTEN prices"); err != nil {
		t.Fatal(err)
	}
	sub, err := bus.Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var sent []prices.PriceChange
	for i := int64(0); i < 500; i++ {
		c := prices.PriceChange{Event: 9_000_000_000 + i, Market: 9_100_000_000 + i, Outcome: 9_200_000_000 + i, Odds: money.OddsCenti(100_000), Version: 1_732_480_000_000_000 + i}
		if i%50 == 0 {
			c = prices.PriceChange{Event: 9_000_000_000 + i, Market: 9_100_000_000 + i, Status: "suspended"}
		}
		sent = append(sent, c)
	}
	if err = bus.Publish(ctx, sent); err != nil {
		t.Fatal(err)
	}

	payloads, n := 0, 0
	for n < len(sent) {
		note, err := raw.Conn().WaitForNotification(ctx)
		if err != nil {
			t.Fatalf("after %d changes in %d payloads: %v", n, payloads, err)
		}
		if len(note.Payload) >= 8000 {
			t.Errorf("payload %d is %d bytes", payloads+1, len(note.Payload))
		}
		var part []prices.PriceChange
		if err := json.Unmarshal([]byte(note.Payload), &part); err != nil {
			t.Fatal(err)
		}
		payloads, n = payloads+1, n+len(part)
	}
	if payloads < 2 {
		t.Errorf("500 changes went in %d payload(s), want several", payloads)
	}
	var got []prices.PriceChange
	for len(got) < len(sent) {
		select {
		case part, ok := <-sub:
			if !ok {
				t.Fatalf("the subscription closed after %d changes", len(got))
			}
			got = append(got, part...)
		case <-ctx.Done():
			t.Fatalf("got %d of %d changes", len(got), len(sent))
		}
	}
	if !reflect.DeepEqual(got, sent) {
		t.Error("the subscriber's changes differ from those published")
	}
}

// TestBusKeepalive: Publish with no changes still reaches subscribers (as an empty batch), so an API instance can
// tell a quiet price book from a dead worker.
func TestBusKeepalive(t *testing.T) {
	bus := &prices.PG{Pool: dbtest.AsApp(t, dbtest.New(t))}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sub, err := bus.Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := bus.Publish(ctx, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case part := <-sub:
		if len(part) != 0 {
			t.Errorf("keepalive carried %d changes", len(part))
		}
	case <-ctx.Done():
		t.Fatal("no keepalive arrived")
	}
}
