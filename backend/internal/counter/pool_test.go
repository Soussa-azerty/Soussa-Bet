//go:build integration

package counter_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/authtest"
)

// TestOneConnectionIsEnough: no route asks the pool for a second connection while its transaction holds one (with
// every connection held that way, the api would hang). Writes that must outlive the request's transaction (code
// attempts, the brute-force count) go through the side pool.
func TestOneConnectionIsEnough(t *testing.T) {
	w, _ := desk(t, 200_000)
	cfg := w.pool.Config()
	cfg.MaxConns = 1
	one, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(one.Close)
	srv := w.serve(one, w.pool)
	staff, player := w.on(srv, w.admin), w.on(srv, w.yassine)
	within := func(name string, do func() authtest.Reply) authtest.Reply {
		t.Helper()
		done := make(chan authtest.Reply, 1)
		go func() { done <- do() }()
		select {
		case r := <-done:
			return r
		case <-time.After(10 * time.Second):
			t.Fatalf("%s hung on a one-connection pool", name)
			return authtest.Reply{}
		}
	}
	if r := within("cash out", func() authtest.Reply { return cashOut(staff, w.yassine.PublicID, 20_000, key1) }); r.Status != http.StatusCreated {
		t.Fatalf("cash out: %d %s", r.Status, r.Raw)
	}
	code := requestCode(player, 30_000, key2)
	ref, plain := code.Body["ref"].(string), code.Body["code"].(string)
	if r := within("wrong-code pay", func() authtest.Reply {
		return staff.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": "00000O"}, "6f1c2a52-6c0e-4a52-9a6f-0d7c1b9e1a05")
	}); r.Status != http.StatusBadRequest || r.Code() != "CODE_INVALID" {
		t.Fatalf("wrong-code pay: %d %s", r.Status, r.Raw)
	}
	if r := within("pay", func() authtest.Reply {
		return staff.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": plain}, "6f1c2a52-6c0e-4a52-9a6f-0d7c1b9e1a06")
	}); r.Status != http.StatusCreated {
		t.Fatalf("pay: %d %s", r.Status, r.Raw)
	}
}
