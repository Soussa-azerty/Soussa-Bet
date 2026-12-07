// Package contract is the suite every casino.Aggregator must pass, the fake and each real adapter alike (spec §12):
// the catalog is well formed, games launch for real and in demo, signed wallet callbacks verify and anything else is
// refused, and RTP changes either apply or say they're unsupported.
package contract

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/money"
)

// Harness is one aggregator under test. Deliver is the wallet callback the aggregator sends for c, signed at signedAt
// (a real adapter's harness signs with the sandbox's test secret, as the aggregator documents). Now is its clock.
type Harness struct {
	Aggregator casino.Aggregator
	Deliver    func(c casino.Callback, signedAt time.Time) *http.Request
	Now        func() time.Time
}

// RunAggregatorContract runs the suite against aggregators from newHarness, a fresh one per case.
func RunAggregatorContract(t *testing.T, newHarness func(t *testing.T) Harness) {
	t.Run("the catalog is well formed", func(t *testing.T) {
		games, err := newHarness(t).Aggregator.Catalog(context.Background())
		if err != nil || len(games) == 0 {
			t.Fatalf("Catalog = %d games, %v; want some", len(games), err)
		}
		slugs, ids := map[string]bool{}, map[string]bool{}
		for _, g := range games {
			if g.ID == "" || g.Slug == "" || g.Title == "" || g.Provider == "" || ids[g.ID] || slugs[g.Slug] {
				t.Errorf("game %+v: needs a unique ID and slug, a title and a provider", g)
			}
			ids[g.ID], slugs[g.Slug] = true, true
			if !slices.Contains(casino.Kinds, g.Kind) {
				t.Errorf("game %s: kind %q isn't one of %v", g.Slug, g.Kind, casino.Kinds)
			}
			if !slices.Contains([]string{"", "hot", "new", "jackpot"}, g.Badge) {
				t.Errorf("game %s: badge %q isn't hot, new, jackpot or none", g.Slug, g.Badge)
			}
			if !slices.Contains(g.RTPVariants, g.RTPBP) || slices.ContainsFunc(g.RTPVariants, func(v int) bool { return v <= 0 || v > 10_000 }) {
				t.Errorf("game %s: RTP %d isn't one of its certified variants %v (basis points)", g.Slug, g.RTPBP, g.RTPVariants)
			}
			if g.Kind == casino.KindLive && (g.MinMillimes <= 0 || g.MaxMillimes <= g.MinMillimes) {
				t.Errorf("live table %s: limits %d–%d", g.Slug, g.MinMillimes, g.MaxMillimes)
			}
		}
	})
	t.Run("a game launches for real and in demo", func(t *testing.T) {
		h := newHarness(t)
		g := firstGame(t, h)
		for _, in := range []casino.LaunchRequest{
			{Token: "launch-token-1", GameID: g.ID, Mode: casino.ModeReal, Language: "fr", ReturnURL: "/games/" + g.Slug},
			{GameID: g.ID, Mode: casino.ModeDemo, Language: "ar", ReturnURL: "/games/" + g.Slug},
		} {
			if url, err := h.Aggregator.Launch(context.Background(), in); err != nil || url == "" {
				t.Errorf("Launch %s = %q, %v; want a URL", in.Mode, url, err)
			}
		}
	})
	t.Run("RTP variants apply or are unsupported", func(t *testing.T) {
		h := newHarness(t)
		g := firstGame(t, h)
		err := h.Aggregator.SetRTP(context.Background(), g.ID, g.RTPVariants[0])
		if err != nil && !errors.Is(err, casino.ErrUnsupported) {
			t.Errorf("SetRTP(%s, %d) = %v; want nil or ErrUnsupported", g.ID, g.RTPVariants[0], err)
		}
	})
	t.Run("a signed callback reads back every field", func(t *testing.T) {
		h := newHarness(t)
		for _, c := range callbacks(h) {
			got, err := parse(h, h.Deliver(c, h.Now()))
			if err != nil {
				t.Fatalf("%s: %v", c.Op, err)
			}
			if got != c {
				t.Errorf("%s: read %+v, want %+v", c.Op, got, c)
			}
		}
	})
	t.Run("a changed body is refused", func(t *testing.T) {
		h := newHarness(t)
		r := h.Deliver(callback(h, casino.OpDebit, 5_000), h.Now())
		body := mustBody(t, r)
		tampered := bytes.Replace(body, []byte("5000"), []byte("9000"), 1)
		if bytes.Equal(tampered, body) {
			t.Fatal("the callback's body doesn't carry the amount as 5000; the tamper changed nothing")
		}
		if _, err := h.Aggregator.ParseCallback(r, tampered); !errors.Is(err, casino.ErrBadSignature) {
			t.Errorf("a tampered body: err = %v, want ErrBadSignature", err)
		}
	})
	t.Run("a callback signed more than 60 s away is refused", func(t *testing.T) {
		h := newHarness(t)
		for _, skew := range []time.Duration{-61 * time.Second, 61 * time.Second} {
			if _, err := parse(h, h.Deliver(callback(h, casino.OpDebit, 5_000), h.Now().Add(skew))); !errors.Is(err, casino.ErrBadSignature) {
				t.Errorf("signed %v from now: err = %v, want ErrBadSignature", skew, err)
			}
		}
		if _, err := parse(h, h.Deliver(callback(h, casino.OpDebit, 5_000), h.Now().Add(-59*time.Second))); err != nil {
			t.Errorf("signed 59 s ago: %v, want accepted", err)
		}
	})
	t.Run("amounts round-trip in whole millimes", func(t *testing.T) {
		h := newHarness(t)
		for _, amount := range []money.Millimes{1, 999, 12_345, 1_000_000_001} {
			got, err := parse(h, h.Deliver(callback(h, casino.OpCredit, amount), h.Now()))
			if err != nil || got.Amount != amount {
				t.Errorf("amount %d read as %d (%v)", amount, got.Amount, err)
			}
		}
	})
}

func firstGame(t *testing.T, h Harness) casino.Game {
	t.Helper()
	games, err := h.Aggregator.Catalog(context.Background())
	if err != nil || len(games) == 0 {
		t.Fatalf("Catalog = %d games, %v", len(games), err)
	}
	return games[0]
}

func callback(h Harness, op string, amount money.Millimes) casino.Callback {
	return casino.Callback{Op: op, Token: "session-41", TxnID: "txn-" + op, RoundID: "round-41", GameID: "game-41",
		Amount: amount, At: h.Now().Add(-time.Second).UTC().Truncate(time.Second)}
}

// callbacks is one of each operation, with the fields that operation carries.
func callbacks(h Harness) []casino.Callback {
	at := h.Now().Add(-time.Second).UTC().Truncate(time.Second)
	credit := callback(h, casino.OpCredit, 24_690)
	credit.CashedOutCenti, credit.CrashedCenti = 185, 240
	rollback := callback(h, casino.OpRollback, 0)
	rollback.RefTxnID = "txn-debit"
	return []casino.Callback{
		{Op: casino.OpAuthenticate, Token: "launch-41", GameID: "game-41", At: at},
		{Op: casino.OpBalance, Token: "session-41", GameID: "game-41", At: at},
		callback(h, casino.OpDebit, 12_345),
		credit,
		rollback,
	}
}

func parse(h Harness, r *http.Request) (casino.Callback, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return casino.Callback{}, err
	}
	return h.Aggregator.ParseCallback(r, body)
}

// mustBody reads r's body and puts it back, so r can still be parsed.
func mustBody(t *testing.T, r *http.Request) []byte {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	return b
}
