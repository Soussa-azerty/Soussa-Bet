package ratelimit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
)

var r0 = time.Date(2026, 10, 17, 17, 1, 0, 0, time.UTC) // 1 minute into a 15-minute window

func withRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	mr := miniredis.RunT(t)
	c := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = c.Close() })
	UseRedis(c)
	t.Cleanup(func() { UseRedis(nil) })
	return mr
}

// pgFake is a DBTX that counts Hit calls, so a test can see when Allow fell back to PostgreSQL.
type pgFake struct{ hits int32 }

func (f *pgFake) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (f *pgFake) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unused")
}
func (f *pgFake) QueryRow(context.Context, string, ...any) pgx.Row {
	f.hits++
	return fakeRow(f.hits)
}

type fakeRow int32

func (r fakeRow) Scan(dest ...any) error { *(dest[0].(*int32)) = int32(r); return nil }

func TestRedisAllowUpToLimit(t *testing.T) {
	withRedis(t)
	ctx, pg := context.Background(), &pgFake{}
	for i := 1; i <= 5; i++ {
		if ok, _, err := allow(ctx, pg, "login:m:abc", 5, 15*time.Minute, r0); !ok || err != nil {
			t.Fatalf("attempt %d: ok=%v err=%v; want allowed", i, ok, err)
		}
	}
	ok, retry, err := allow(ctx, pg, "login:m:abc", 5, 15*time.Minute, r0)
	if ok || err != nil || retry != 14*time.Minute {
		t.Fatalf("6th attempt: ok=%v retry=%v err=%v; want refused, retry in 14m", ok, retry, err)
	}
	if ok, _, _ := allow(ctx, pg, "login:m:other", 5, 15*time.Minute, r0); !ok {
		t.Fatal("another key shares the count")
	}
	if pg.hits != 0 {
		t.Fatalf("PostgreSQL counted %d hits while Redis was up, want 0", pg.hits)
	}
}

func TestRedisWindowRollsOverAndExpires(t *testing.T) {
	mr := withRedis(t)
	ctx, pg := context.Background(), &pgFake{}
	for range 6 {
		_, _, _ = allow(ctx, pg, "reset:m:abc", 5, 15*time.Minute, r0)
	}
	if ok, _, _ := allow(ctx, pg, "reset:m:abc", 5, 15*time.Minute, r0.Add(13*time.Minute)); ok {
		t.Fatal("same window: allowed, want refused")
	}
	if ok, _, _ := allow(ctx, pg, "reset:m:abc", 5, 15*time.Minute, r0.Add(14*time.Minute)); !ok {
		t.Fatal("next window: refused, want a fresh count")
	}
	for _, k := range mr.Keys() {
		if ttl := mr.TTL(k); ttl <= 0 || ttl > 16*time.Minute {
			t.Errorf("key %s TTL = %v, want the window plus a minute at most", k, ttl)
		}
	}
}

// Redis down: the limit still holds, counted in PostgreSQL (never fail open on sign-in).
func TestRedisDownFallsBackToPostgres(t *testing.T) {
	mr := withRedis(t)
	mr.Close()
	ctx, pg := context.Background(), &pgFake{}
	for i := 1; i <= 3; i++ {
		if ok, _, err := allow(ctx, pg, "totp:a:1", 3, 15*time.Minute, r0); !ok || err != nil {
			t.Fatalf("attempt %d: ok=%v err=%v; want allowed via PostgreSQL", i, ok, err)
		}
	}
	if ok, _, _ := allow(ctx, pg, "totp:a:1", 3, 15*time.Minute, r0); ok {
		t.Fatal("4th attempt allowed, want PostgreSQL's count to refuse it")
	}
	if pg.hits != 4 {
		t.Fatalf("PostgreSQL hits = %d, want 4", pg.hits)
	}
}

func TestNoRedisUsesPostgres(t *testing.T) {
	ctx, pg := context.Background(), &pgFake{}
	if ok, _, err := allow(ctx, pg, "otp:ip:1.2.3.4", 1, time.Hour, r0); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if pg.hits != 1 {
		t.Fatalf("PostgreSQL hits = %d, want 1", pg.hits)
	}
}
