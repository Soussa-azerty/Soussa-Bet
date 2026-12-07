package wallet

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
)

// Demo play (0015, spec 2026-11-28 §2): a demo session's wallet calls move only the player's play money for the
// Tunis day of the call (demo_wallets) and remember each transaction ID in demo_wallet_txns, with the real wallet's
// replay rules. They never post to the ledger, open game rounds, write casino_wallet_txns, or ask safer gambling or
// promos: nothing real moves, so nothing real is limited or counted.

var errDemoShort = httpx.Problem{Status: http.StatusConflict, Code: "INSUFFICIENT_FUNDS", Message: "Not enough play money for this stake.",
	Details: map[string]any{"wallet": "demo"}}

// demoBalance is the player's play money today.
func (s *Service) demoBalance(ctx context.Context, db casino.DBTX, player int64) (answer, error) {
	b, err := casino.New(db).DemoBalance(ctx, casino.DemoBalanceParams{PlayerID: player, Day: casino.Today(s.Now()), Daily: int64(casino.DemoDaily)})
	return answer{BalanceMillimes: money.Millimes(b)}, err
}

// moveDemo adds delta to the player's play money today; ok is false when a stake is more than the balance.
func (s *Service) moveDemo(ctx context.Context, q *Queries, player int64, delta money.Millimes) (balance int64, ok bool, err error) {
	day := pgtype.Date{Time: casino.Today(s.Now()), Valid: true}
	if err = q.OpenDemoWallet(ctx, OpenDemoWalletParams{PlayerID: player, Day: day, Daily: int64(casino.DemoDaily)}); err != nil {
		return 0, false, err
	}
	balance, err = q.MoveDemo(ctx, MoveDemoParams{Delta: int64(delta), PlayerID: player, Day: day})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return balance, err == nil, err
}

// demoStored is the call's transaction ID as already stored for demo play, if it is.
func (s *Service) demoStored(ctx context.Context, q *Queries, txnID string) (DemoStoredTxnRow, bool, error) {
	row, err := q.DemoStoredTxn(ctx, DemoStoredTxnParams{Provider: s.Provider, TxnID: txnID})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

// demoReplay answers the call from its stored demo row, by the real wallet's rules, when its ID is stored (done).
func (s *Service) demoReplay(ctx context.Context, q *Queries, c casino.Callback, player int64) (answer, bool, error) {
	d, found, err := s.demoStored(ctx, q, c.TxnID)
	if err != nil || !found {
		return answer{}, false, err
	}
	a, err := replayed(StoredTxnRow{Type: d.Type, Tombstone: d.Tombstone, PlayerID: d.PlayerID, RoundID: d.RoundID, Amount: d.Amount,
		RefTxnID: d.RefTxnID, BalanceAfter: d.BalanceAfter}, c, player)
	return a, true, err
}

// demoDebit takes a stake from the play money, once per transaction ID; refused past the play money and after the
// session's 12 hours, as a real stake is.
func (s *Service) demoDebit(ctx context.Context, tx pgx.Tx, c casino.Callback, sess SessionRow) (answer, error) {
	q := New(tx)
	if a, done, err := s.demoReplay(ctx, q, c, sess.PlayerID); done || err != nil {
		return a, err
	}
	// A rollback that came first with no session left its tombstone with the real wallet's (debit or demo, it
	// couldn't tell).
	real, found, err := s.stored(ctx, q, c.TxnID)
	switch {
	case err != nil:
		return answer{}, err
	case found && real.Tombstone:
		return answer{}, conflict("TXN_CANCELLED")
	case s.Now().Sub(sess.AuthenticatedAt) > sessionTTL:
		return answer{}, errToken
	}
	b, ok, err := s.moveDemo(ctx, q, sess.PlayerID, -c.Amount)
	switch {
	case err != nil:
		return answer{}, err
	case !ok:
		return answer{}, errDemoShort
	}
	return s.demoRecord(ctx, tx, c, sess.PlayerID, c.RoundID, &b)
}

// demoCredit pays a win into the play money, once per transaction ID, for a round the player has a stake in that
// wasn't given back; a credit of 0 closes a lost round.
func (s *Service) demoCredit(ctx context.Context, tx pgx.Tx, c casino.Callback, player int64) (answer, error) {
	q := New(tx)
	if a, done, err := s.demoReplay(ctx, q, c, player); done || err != nil {
		return a, err
	}
	round, err := q.DemoRound(ctx, DemoRoundParams{Provider: s.Provider, RoundID: &c.RoundID, PlayerID: player})
	if err != nil {
		return answer{}, err
	}
	if round.Stakes == 0 {
		return answer{}, errRound
	}
	var after *int64
	if c.Amount > 0 {
		b, _, err := s.moveDemo(ctx, q, player, c.Amount) // a win always fits
		if err != nil {
			return answer{}, err
		}
		after = &b
	}
	return s.demoRecord(ctx, tx, c, player, c.RoundID, after)
}

// demoRollback gives a demo stake back once, into today's play money. A stake not seen yet gets a tombstone so it's
// refused when it comes; a stake in a round already settled isn't given back. player is 0 when unknown (no session
// and the stake is a tombstone).
func (s *Service) demoRollback(ctx context.Context, tx pgx.Tx, c casino.Callback, player int64) (answer, error) {
	q := New(tx)
	c.Amount = 0 // a rollback's amount is what it gave back
	if a, done, err := s.demoReplay(ctx, q, c, player); done || err != nil {
		return a, err
	}
	debit, found, err := s.demoStored(ctx, q, c.RefTxnID)
	switch {
	case err != nil:
		return answer{}, err
	case !found: // the rollback came first
		if err = q.InsertDemoTxn(ctx, InsertDemoTxnParams{Provider: s.Provider, TxnID: c.RefTxnID, Type: casino.OpDebit, Tombstone: true}); err != nil {
			return answer{}, err
		}
		return s.demoRecord(ctx, tx, c, player, "", nil)
	case debit.Tombstone:
		return s.demoRecord(ctx, tx, c, player, "", nil)
	case debit.Type != casino.OpDebit || *debit.PlayerID != player:
		return answer{}, conflict("TXN_MISMATCH")
	}
	done, err := q.DemoRolledBack(ctx, DemoRolledBackParams{Provider: s.Provider, DebitTxnID: &c.RefTxnID})
	if err != nil {
		return answer{}, err
	}
	if done { // another rollback gave this stake back
		return s.demoRecord(ctx, tx, c, player, "", nil)
	}
	round, err := q.DemoRound(ctx, DemoRoundParams{Provider: s.Provider, RoundID: debit.RoundID, PlayerID: player})
	if err != nil {
		return answer{}, err
	}
	if round.Credits > 0 {
		return answer{}, conflict("ROUND_SETTLED")
	}
	b, _, err := s.moveDemo(ctx, q, player, money.Millimes(debit.Amount))
	if err != nil {
		return answer{}, err
	}
	c.Amount = money.Millimes(debit.Amount)
	return s.demoRecord(ctx, tx, c, player, "", &b)
}

// demoRecord stores the call with its answer: the play money after it (after, or today's when nothing moved), when
// the player is known.
func (s *Service) demoRecord(ctx context.Context, tx pgx.Tx, c casino.Callback, player int64, round string, after *int64) (answer, error) {
	in := InsertDemoTxnParams{Provider: s.Provider, TxnID: c.TxnID, Type: c.Op, Amount: int64(c.Amount), BalanceAfter: after}
	if c.Op == casino.OpRollback {
		in.RefTxnID = &c.RefTxnID
	}
	if round != "" {
		in.RoundID = &round
	}
	if player != 0 {
		in.PlayerID = &player
		if after == nil {
			a, err := s.demoBalance(ctx, tx, player)
			if err != nil {
				return answer{}, err
			}
			b := int64(a.BalanceMillimes)
			in.BalanceAfter = &b
		}
	}
	var a answer
	if in.BalanceAfter != nil {
		a.BalanceMillimes = money.Millimes(*in.BalanceAfter)
	}
	return a, New(tx).InsertDemoTxn(ctx, in)
}
