//go:build integration

package cashout_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/settings"
)

// TestEveryFailureIsReported: whichever query fails mid-way (a lost connection, a timeout), every operation reports
// it and no money is half moved. Each step runs with its 1st, 2nd, … query failing until it runs clean.
func TestEveryFailureIsReported(t *testing.T) {
	d := newDesk(t)
	ctx := context.Background()
	d.tx(t, func(tx pgx.Tx) error { return cashout.AddTaken(ctx, tx, d.counter.ID, time.Now(), 500_000) })
	wallets := func() string {
		var s string
		if err := d.pool.QueryRow(ctx, `SELECT string_agg(id || ':' || balance, ',' ORDER BY id) FROM wallets`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	inTx := func(p *pgxpool.Pool, fn func(pgx.Tx) error) error { return pgx.BeginFunc(ctx, p, fn) }
	expected := func(err error, code string) error { // the refusal a step expects when nothing fails
		var p httpx.Problem
		if errors.As(err, &p) && p.Code == code {
			return nil
		}
		return err
	}
	var code cashout.Code
	var plain string
	request := func(p *pgxpool.Pool) error {
		return inTx(p, func(tx pgx.Tx) error {
			var err error
			code, plain, err = d.codes.Request(ctx, tx, d.player.ID, 50_000, "en")
			return err
		})
	}
	limit := money.Millimes(1_000_000)
	// whole: after a failure, the step moved all of its money or none (the expiry closes each code on its own).
	whole := func() bool {
		var st string
		if err := d.pool.QueryRow(ctx, `SELECT status FROM cashout_codes WHERE ref = $1`, code.Ref).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return (st == "expired") == (d.balance(t, "hold") == 0)
	}
	steps := []struct {
		name string
		run  func(*pgxpool.Pool) error
	}{
		{"request", request},
		{"current", func(p *pgxpool.Pool) error { _, err := d.codes.Current(ctx, p, d.player.ID); return err }},
		{"check", func(p *pgxpool.Pool) error {
			_, err := d.codes.Check(ctx, p, d.counter.ID, 1, staffIP, plain)
			return err
		}},
		{"wrong check", func(p *pgxpool.Pool) error {
			_, err := d.codes.Check(ctx, p, d.counter.ID, 2, staffIP, "00000O") // O, not 0: never a real code
			return expected(err, "CODE_INVALID")
		}},
		{"resend", func(p *pgxpool.Pool) error {
			d.clock.add(61 * time.Second)
			return inTx(p, func(tx pgx.Tx) error {
				_, fresh, err := d.codes.Resend(ctx, tx, d.player.ID, code.Ref, "en")
				if err == nil {
					plain = fresh
				}
				return err
			})
		}},
		{"pay", func(p *pgxpool.Pool) error {
			return inTx(p, func(tx pgx.Tx) error {
				_, _, err := d.codes.Pay(ctx, tx, p, d.counter.ID, 3, staffIP, code.Ref, plain)
				return err
			})
		}},
		{"request again", request},
		{"cancel", func(p *pgxpool.Pool) error {
			return inTx(p, func(tx pgx.Tx) error { _, _, err := d.codes.Cancel(ctx, tx, d.player.ID, code.Ref); return err })
		}},
		{"request to expire", request},
		{"expire", func(p *pgxpool.Pool) error {
			_, err := cashout.Expire(ctx, p, d.clock.Now().Add(25*time.Hour))
			return err
		}},
		{"set a daily limit", func(*pgxpool.Pool) error {
			d.setCounters(t, func(c *settings.Counters) { c.DailyCashOutLimit = &limit })
			return nil
		}},
		{"check withdrawable", func(p *pgxpool.Pool) error {
			return inTx(p, func(tx pgx.Tx) error {
				return cashout.CheckWithdrawable(ctx, tx, d.player.ID, 10_000, cashout.ChannelCounter)
			})
		}},
		{"pay from the drawer", func(p *pgxpool.Pool) error {
			return inTx(p, func(tx pgx.Tx) error { return cashout.AddPaid(ctx, tx, d.counter.ID, time.Now(), 1_000) })
		}},
		{"drawer", func(p *pgxpool.Pool) error {
			dr, err := cashout.DrawerOn(ctx, p, d.counter.ID, time.Now())
			if err == nil && dr.InDrawer() != dr.Taken-dr.Paid {
				t.Fatalf("in drawer %d, want taken − paid", dr.InDrawer())
			}
			return err
		}},
	}
	batch := map[string]bool{"expire": true} // commits item by item: a failure may follow committed items
	p, f := dbtest.Faulty(t, d.pool)
	for _, s := range steps {
		for n := 1; ; n++ {
			before := wallets()
			f.FailAt(n)
			err := s.run(p)
			fired := f.Fired()
			f.FailAt(0)
			if !fired {
				if err != nil {
					t.Fatalf("%s with no failing query: %v", s.name, err)
				}
				break
			}
			if err == nil {
				t.Fatalf("%s: query %d failed, yet it reported success", s.name, n)
			}
			if batch[s.name] && !whole() || !batch[s.name] && wallets() != before {
				t.Fatalf("%s: query %d failed and money moved", s.name, n)
			}
		}
	}
}
