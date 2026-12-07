//go:build integration

package cashout_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/settings"
)

// system is a system wallet's ID (mint, house).
func (n net) system(t *testing.T, kind string) int64 {
	t.Helper()
	var id int64
	if err := n.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = $1`, kind).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (n net) wallet(t *testing.T, account int64, kind string) int64 {
	t.Helper()
	var id int64
	if err := n.pool.QueryRow(context.Background(), `SELECT id FROM wallets WHERE account_id = $1 AND kind = $2`, account, kind).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (n net) post(t *testing.T, kind ledger.Kind, prefix string, from, to int64, amount money.Millimes, meta map[string]any) ledger.Txn {
	t.Helper()
	var txn ledger.Txn
	n.tx(t, func(tx pgx.Tx) error {
		var err error
		txn, err = ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: prefix, Meta: meta,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		return err
	})
	return txn
}

// check runs CheckWithdrawable in its own transaction.
func (n net) check(t *testing.T, amount money.Millimes, channel string) error {
	t.Helper()
	return pgx.BeginFunc(context.Background(), n.pool, func(tx pgx.Tx) error {
		return cashout.CheckWithdrawable(context.Background(), tx, n.player.ID, amount, channel)
	})
}

func refusal(t *testing.T, err error, code string) map[string]any {
	t.Helper()
	var p httpx.Problem
	if !errors.As(err, &p) || p.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
	// As a client reads it: the JSON, numbers kept as text.
	raw, _ := json.Marshal(p.Details)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var d map[string]any
	_ = dec.Decode(&d)
	return d
}

// TestCheckWithdrawable (plan Task 6.4): what a player may take out — the cash they have, nothing while they owe
// (Review Focus #5) or past the verification deadline, and within the owner's daily cash-out limit.
func TestCheckWithdrawable(t *testing.T) {
	n := newNet(t)
	cash := n.wallet(t, n.player.ID, "cash")
	n.post(t, "win", ledger.PrefixBT, n.system(t, "house"), cash, 200_000, nil)

	if err := n.check(t, 200_000, cashout.ChannelCounter); err != nil {
		t.Fatalf("all the cash, no limit set: %v", err)
	}
	if d := refusal(t, n.check(t, 200_001, cashout.ChannelCounter), "INSUFFICIENT_FUNDS"); d["wallet"] != n.player.PublicID {
		t.Fatalf("details = %v, want the player's ID", d)
	}

	// The owner's daily limit counts today's counter cash-outs and codes still waiting or paid.
	limit := money.Millimes(100_000)
	n.tx(t, func(tx pgx.Tx) error {
		s, err := settings.Get(context.Background(), tx)
		if err != nil {
			return err
		}
		s.Counters.DailyCashOutLimit = &limit
		_, err = settings.Update(context.Background(), tx, n.counter.ID, netip.Addr{}, s)
		return err
	})
	n.post(t, "withdrawal", ledger.PrefixWD, cash, n.wallet(t, n.counter.ID, "balance"), 60_000, map[string]any{"channel": "counter"})
	n.code(t, 30_000, "waiting")
	n.code(t, 50_000, "cancelled") // its money came back: it doesn't count
	if err := n.check(t, 10_000, cashout.ChannelCounter); err != nil {
		t.Fatalf("60000 + 30000 + 10000 within 100000: %v", err)
	}
	if d := refusal(t, n.check(t, 10_001, cashout.ChannelCode), "LIMIT_REACHED"); d["limit"] != "DAILY_CASHOUT" {
		t.Fatalf("details = %v, want DAILY_CASHOUT", d)
	}
	if err := n.check(t, 20_000, cashout.ChannelOnline); err != nil {
		t.Fatalf("an online withdrawal isn't under the counter limit: %v", err)
	}

	// A debt blocks every withdrawal until it's repaid (spec §5.12).
	n.post(t, "resettlement", ledger.PrefixBT, n.wallet(t, n.player.ID, "debt"), n.system(t, "house"), 30_000, nil)
	if d := refusal(t, n.check(t, 1_000, cashout.ChannelCounter), "DEBT_OUTSTANDING"); d["debtMillimes"] != json.Number("30000") {
		t.Fatalf("details = %v, want debtMillimes 30000", d)
	}
}

// code writes a cash-out code of amount in status, made today, its money on hold while it waits.
func (n net) code(t *testing.T, amount money.Millimes, status string) {
	t.Helper()
	hold := n.post(t, "code_request", ledger.PrefixCC, n.wallet(t, n.player.ID, "cash"), n.wallet(t, n.player.ID, "hold"), amount, nil)
	var closedAt *time.Time
	if status != "waiting" {
		now := time.Now()
		closedAt = &now
	}
	if _, err := n.pool.Exec(context.Background(), `INSERT INTO cashout_codes (ref, player_id, counter_id, code_hmac, amount, status, expires_at, hold_txn_id, closed_at)
		VALUES ($1, $2, $3, $4, $5, $6, now() + interval '1 day', $7, $8)`, hold.Ref, n.player.ID, n.counter.ID, []byte(hold.Ref), amount, status, hold.ID, closedAt); err != nil {
		t.Fatal(err)
	}
}
