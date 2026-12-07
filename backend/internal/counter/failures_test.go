//go:build integration

package counter_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/db/dbtest"
)

// TestEveryFailureIsReported: whichever query of a counter route fails mid-way (a lost connection, a timeout), the
// route answers 500 and no money is half moved. Each route runs with its 1st, 2nd, … query failing until it runs
// clean; the routes then run in order on the state the clean runs leave.
func TestEveryFailureIsReported(t *testing.T) {
	w, _ := desk(t, 200_000)
	ctx := context.Background()
	pool, fault := dbtest.Faulty(t, w.pool)
	srv := w.serve(pool, pool)
	staff, player := w.on(srv, w.admin), w.on(srv, w.yassine)
	wallets := func() string {
		var s string
		if err := w.pool.QueryRow(ctx, `SELECT string_agg(id || ':' || balance, ',' ORDER BY id) FROM wallets`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	keys := 0
	key := func() string { keys++; return fmt.Sprintf("6f1c2a52-6c0e-4a52-9a6f-%012d", keys) }
	var ref, plain string
	steps := []struct {
		name string
		run  func(arm func()) authtest.Reply // arm just before the request under test
	}{
		{"dashboard", func(arm func()) authtest.Reply {
			arm()
			return staff.Do(http.MethodGet, "/api/office/counter", nil, "")
		}},
		{"search", func(arm func()) authtest.Reply {
			arm()
			return staff.Do(http.MethodGet, "/api/office/counter/players?q=20123456", nil, "")
		}},
		{"player", func(arm func()) authtest.Reply {
			arm()
			return staff.Do(http.MethodGet, "/api/office/counter/players/"+w.yassine.PublicID, nil, "")
		}},
		{"top up", func(arm func()) authtest.Reply {
			arm()
			return staff.Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 10_000), key())
		}},
		{"cash out", func(arm func()) authtest.Reply {
			arm()
			return cashOut(staff, w.yassine.PublicID, 20_000, key())
		}},
		{"request a code", func(arm func()) authtest.Reply {
			arm()
			r := requestCode(player, 30_000, key())
			ref, _ = r.Body["ref"].(string)
			plain, _ = r.Body["code"].(string)
			return r
		}},
		{"current code", func(arm func()) authtest.Reply {
			arm()
			return player.Do(http.MethodGet, "/api/cash-out-codes/current", nil, "")
		}},
		{"resend", func(arm func()) authtest.Reply {
			w.clock.pastCooldown()
			arm()
			r := player.Do(http.MethodPost, "/api/cash-out-codes/"+ref+"/resend", nil, "")
			if fresh, ok := r.Body["code"].(string); ok {
				plain = fresh
			}
			return r
		}},
		{"check", func(arm func()) authtest.Reply {
			arm()
			return staff.Do(http.MethodPost, "/api/office/counter/codes/check", map[string]any{"code": plain}, "")
		}},
		{"pay", func(arm func()) authtest.Reply {
			arm()
			return staff.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": plain}, key())
		}},
		{"request another", func(arm func()) authtest.Reply {
			arm()
			r := requestCode(player, 10_000, key())
			ref, _ = r.Body["ref"].(string)
			return r
		}},
		{"cancel", func(arm func()) authtest.Reply {
			arm()
			return player.Do(http.MethodDelete, "/api/cash-out-codes/"+ref, nil, key())
		}},
	}
	for _, s := range steps {
		for n := 1; ; n++ {
			before := wallets()
			r := s.run(func() { fault.FailAt(n) })
			fired := fault.Fired()
			fault.FailAt(0)
			if !fired {
				if r.Status >= 300 {
					t.Fatalf("%s with no failing query: %d %s", s.name, r.Status, r.Raw)
				}
				break
			}
			if r.Status != http.StatusInternalServerError || r.Code() != "INTERNAL" {
				t.Fatalf("%s: query %d failed, answer %d %s; want 500 INTERNAL", s.name, n, r.Status, r.Raw)
			}
			if wallets() != before {
				t.Fatalf("%s: query %d failed and money moved", s.name, n)
			}
		}
	}
}
