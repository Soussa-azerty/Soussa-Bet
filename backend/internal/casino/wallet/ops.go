package wallet

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/promos"
	"soussabet/backend/internal/safer"
)

// sessionTTL: a game session takes stakes for this long after its launch authenticated; its rounds' wins and
// rollbacks are applied whenever they come.
const sessionTTL = 12 * time.Hour

var (
	errInsufficient = httpx.Problem{Status: http.StatusConflict, Code: "INSUFFICIENT_FUNDS", Message: "Not enough money for this stake.",
		Details: map[string]any{"wallet": "cash"}}
	errRound = httpx.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "This round isn't the player's.",
		Details: map[string]any{"reason": "ROUND_NOT_FOUND"}}
)

func conflict(reason string) httpx.Problem {
	return httpx.Problem{Status: http.StatusConflict, Code: "CONFLICT", Message: "This transaction can't be applied.",
		Details: map[string]any{"reason": reason}}
}

// apply runs one verified wallet call; a refusal is an httpx.Problem and changes nothing. A token that names no
// session (errNoSession inside) answers errToken.
func (s *Service) apply(ctx context.Context, c casino.Callback) (answer, error) {
	a, err := s.applyOp(ctx, c)
	if errors.Is(err, errNoSession) {
		return a, errToken
	}
	return a, err
}

func (s *Service) applyOp(ctx context.Context, c casino.Callback) (answer, error) {
	switch c.Op {
	case casino.OpAuthenticate:
		return s.authenticate(ctx, c)
	case casino.OpBalance:
		return s.balance(ctx, c)
	case casino.OpDebit:
		return s.inTx(ctx, func(tx pgx.Tx) (answer, error) { return s.debit(ctx, tx, c) })
	case casino.OpCredit:
		return s.inTx(ctx, func(tx pgx.Tx) (answer, error) { return s.credit(ctx, tx, c) })
	default:
		return s.inTx(ctx, func(tx pgx.Tx) (answer, error) { return s.rollback(ctx, tx, c) })
	}
}

// inTx runs fn in a transaction. A transaction ID stored by a concurrent call between our read and our insert (only
// a rollback without a known player races so: every other call holds the player's lock) fails the insert; the run
// again finds it stored. Demo play's own table (demo.go) races the same way.
func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx) (answer, error)) (answer, error) {
	var out answer
	run := func() error {
		return db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			var err error
			out, err = fn(tx)
			return err
		})
	}
	err := run()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && (pgErr.TableName == "casino_wallet_txns" || pgErr.TableName == "demo_wallet_txns") {
		err = run()
	}
	return out, err
}

func (s *Service) session(ctx context.Context, q *Queries, c casino.Callback) (SessionRow, error) {
	hash := sha256.Sum256([]byte(c.Token))
	sess, err := q.Session(ctx, SessionParams{TokenHash: hash[:], Provider: s.Provider, GameID: c.GameID})
	if errors.Is(err, pgx.ErrNoRows) {
		return sess, errNoSession
	}
	return sess, err
}

// balanceOf is the answer's balance: cash and bonus.
func balanceOf(ctx context.Context, q *Queries, player int64) (answer, int64, error) {
	b, err := q.Playable(ctx, player)
	return answer{BalanceMillimes: money.Millimes(b)}, b, err
}

func (s *Service) balance(ctx context.Context, c casino.Callback) (answer, error) {
	q := New(s.Pool)
	sess, err := s.session(ctx, q, c)
	if err != nil {
		return answer{}, err
	}
	if sess.Demo {
		return s.demoBalance(ctx, s.Pool, sess.PlayerID)
	}
	a, _, err := balanceOf(ctx, q, sess.PlayerID)
	return a, err
}

// replayed answers a transaction ID already stored: the stored answer when it's the same call, a conflict when it
// isn't (another type, player, amount or round), and a refusal for a debit its rollback already cancelled.
func replayed(stored StoredTxnRow, c casino.Callback, player int64) (answer, error) {
	switch {
	case stored.Tombstone:
		return answer{}, conflict("TXN_CANCELLED")
	case stored.Type != c.Op || (c.Op == casino.OpRollback && *stored.RefTxnID != c.RefTxnID) ||
		(c.Op != casino.OpRollback && (*stored.PlayerID != player || money.Millimes(stored.Amount) != c.Amount || *stored.RoundID != c.RoundID)):
		return answer{}, conflict("TXN_MISMATCH")
	}
	var b int64
	if stored.BalanceAfter != nil {
		b = *stored.BalanceAfter
	}
	return answer{BalanceMillimes: money.Millimes(b)}, nil
}

// replay answers the call from its stored row when its transaction ID is already stored (done).
func (s *Service) replay(ctx context.Context, q *Queries, c casino.Callback, player int64) (answer, bool, error) {
	prior, ok, err := s.stored(ctx, q, c.TxnID)
	if err != nil || !ok {
		return answer{}, false, err
	}
	a, err := replayed(prior, c, player)
	return a, true, err
}

// stored is the call's transaction ID as already stored, if it is.
func (s *Service) stored(ctx context.Context, q *Queries, txnID string) (StoredTxnRow, bool, error) {
	row, err := q.StoredTxn(ctx, StoredTxnParams{Provider: s.Provider, TxnID: txnID})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

// product is what cashback and the reports count a game under.
func product(kind string) string {
	if kind == casino.KindLive {
		return "liveCasino"
	}
	return "casino"
}

func (s *Service) meta(slug, kind, round, txn string) map[string]any {
	return map[string]any{"product": product(kind), "provider": s.Provider, "game": slug, "round": round, "txn": txn}
}

// debit takes a stake (spec §5.13): cash, then bonus, to the house, once per transaction ID; refused on a break,
// excluded, past the loss limit or out of money, and after the game session's 12 hours.
func (s *Service) debit(ctx context.Context, tx pgx.Tx, c casino.Callback) (answer, error) {
	q, now := New(tx), s.Now()
	sess, err := s.session(ctx, q, c)
	if err != nil {
		return answer{}, err
	}
	if err = q.LockPlayer(ctx, sess.PlayerID); err != nil {
		return answer{}, err
	}
	if sess.Demo {
		return s.demoDebit(ctx, tx, c, sess)
	}
	// A debit taken in time and retried later still gets its stored answer; only a new one needs the session's hours.
	if a, done, replayErr := s.replay(ctx, q, c, sess.PlayerID); done || replayErr != nil {
		return a, replayErr
	}
	if now.Sub(sess.AuthenticatedAt) > sessionTTL {
		return answer{}, errToken
	}
	pw, err := ledger.PlayerWalletsOf(ctx, tx, sess.PlayerID)
	if err != nil {
		return answer{}, err
	}
	legs, err := ledger.StakeLegs(ctx, tx, pw, c.Amount)
	if _, short := errors.AsType[ledger.InsufficientFundsError](err); short {
		return answer{}, errInsufficient
	}
	if err != nil {
		return answer{}, err
	}
	// After the lock: a concurrent stake has committed, so the loss counts it.
	if err = safer.CheckAt(ctx, tx, sess.PlayerID, safer.CasinoDebit, c.Amount, now); err != nil {
		return answer{}, err
	}
	house, err := q.HouseWallet(ctx)
	if err != nil {
		return answer{}, err
	}
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindStake, Prefix: ledger.PrefixGR,
		Meta: s.meta(sess.Slug, sess.Kind, c.RoundID, c.TxnID), Legs: append(legs, ledger.Leg{WalletID: house, Amount: c.Amount})})
	if err != nil {
		return answer{}, err
	}
	if err = promos.CountStake(ctx, tx, sess.PlayerID, txn.ID, c.Amount); err != nil {
		return answer{}, err
	}
	if err := q.AddStake(ctx, AddStakeParams{Provider: s.Provider, RoundID: c.RoundID, PlayerID: sess.PlayerID, GameID: sess.GameID,
		Amount: int64(c.Amount), Now: now}); err != nil {
		return answer{}, err
	}
	// After the stake: the answer's balance holds a prize it won, and a retry answers the same (replay above).
	if err := s.jackpot(ctx, tx, sess.PlayerID, sess.GameID, now); err != nil {
		return answer{}, err
	}
	return s.record(ctx, q, c, sess.PlayerID, c.RoundID, &txn.ID)
}

// credit pays a win into one of the player's rounds, once per transaction ID, split by what the round's stakes took
// from cash (debt first, then cash) and from bonus (promos.PaybackLegs); a credit of 0 closes a lost round. A round
// the player has no stake in (or one rolled back) is refused.
func (s *Service) credit(ctx context.Context, tx pgx.Tx, c casino.Callback) (answer, error) {
	q, now := New(tx), s.Now()
	sess, err := s.session(ctx, q, c)
	if err != nil {
		return answer{}, err
	}
	if err = q.LockPlayer(ctx, sess.PlayerID); err != nil {
		return answer{}, err
	}
	if sess.Demo {
		return s.demoCredit(ctx, tx, c, sess.PlayerID)
	}
	if a, done, replayErr := s.replay(ctx, q, c, sess.PlayerID); done || replayErr != nil {
		return a, replayErr
	}
	round, err := q.LockRound(ctx, LockRoundParams{Provider: s.Provider, RoundID: c.RoundID, PlayerID: sess.PlayerID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (round.Status == "cancelled" || round.GameID != sess.GameID)) {
		return answer{}, errRound
	}
	if err != nil {
		return answer{}, err
	}
	var paid *int64
	// A win pays at most what's left of the month's maximum winnings; the round keeps the rest as unpaid and the
	// aggregator still hears success (spec 2026-12-05 § C).
	var won money.Millimes
	if c.Amount > 0 {
		if won, err = maxwin.Pay(ctx, tx, sess.PlayerID, c.Amount, now); err != nil {
			return answer{}, err
		}
	}
	if won > 0 {
		pw, err := ledger.PlayerWalletsOf(ctx, tx, sess.PlayerID)
		if err != nil {
			return answer{}, err
		}
		stakes, err := q.RoundStakes(ctx, RoundStakesParams{Provider: s.Provider, RoundID: &c.RoundID, PlayerID: sess.PlayerID})
		if err != nil {
			return answer{}, err
		}
		legs, err := promos.PaybackLegs(ctx, tx, sess.PlayerID, pw, stakes, 0, won)
		if err != nil {
			return answer{}, err
		}
		house, err := q.HouseWallet(ctx)
		if err != nil {
			return answer{}, err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindWin, Prefix: ledger.PrefixGR,
			Meta: s.meta(round.Slug, round.Kind, c.RoundID, c.TxnID), Legs: append(legs, ledger.Leg{WalletID: house, Amount: -won})})
		if err != nil {
			return answer{}, err
		}
		paid = &txn.ID
	}
	if err := q.AddWin(ctx, AddWinParams{Amount: int64(won), Unpaid: int64(c.Amount - won), Now: now, ID: round.ID,
		CashedOutCenti: centi(c.CashedOutCenti), CrashedCenti: centi(c.CrashedCenti)}); err != nil {
		return answer{}, err
	}
	return s.record(ctx, q, c, sess.PlayerID, c.RoundID, paid)
}

// rollback gives a debit back once, to the wallets it came from, cash debt first (kind win, so the loss and cashback
// net it out); a demo session's, or a demo stake's when there's no session, goes to demoRollback. A debit not seen yet gets a tombstone so it's refused when it comes; a debit in a round already
// settled isn't given back (the player would keep the stake and the win).
func (s *Service) rollback(ctx context.Context, tx pgx.Tx, c casino.Callback) (answer, error) {
	q, now := New(tx), s.Now()
	var player int64 // the token's player, when the token still names a session
	sess, err := s.session(ctx, q, c)
	switch {
	case err == nil:
		player = sess.PlayerID
		if err = q.LockPlayer(ctx, player); err != nil {
			return answer{}, err
		}
		if sess.Demo {
			return s.demoRollback(ctx, tx, c, player)
		}
	case !errors.Is(err, errNoSession):
		return answer{}, err
	default: // no session: a demo stake is given back in play money
		d, found, lookErr := s.demoStored(ctx, q, c.RefTxnID)
		if lookErr != nil {
			return answer{}, lookErr
		}
		if found {
			if !d.Tombstone {
				player = *d.PlayerID
				if err = q.LockPlayer(ctx, player); err != nil {
					return answer{}, err
				}
			}
			return s.demoRollback(ctx, tx, c, player)
		}
	}
	if a, done, replayErr := s.replay(ctx, q, c, player); done || replayErr != nil {
		return a, replayErr
	}
	debit, found, err := s.stored(ctx, q, c.RefTxnID)
	switch {
	case err != nil:
		return answer{}, err
	case !found: // the rollback came first
		if err = q.InsertTxn(ctx, InsertTxnParams{Provider: s.Provider, TxnID: c.RefTxnID, Type: casino.OpDebit, Tombstone: true}); err != nil {
			return answer{}, err
		}
		return s.record(ctx, q, c, player, "", nil)
	case debit.Tombstone:
		return s.record(ctx, q, c, player, "", nil)
	case debit.Type != casino.OpDebit || (player != 0 && *debit.PlayerID != player):
		return answer{}, conflict("TXN_MISMATCH")
	}
	if player == 0 {
		player = *debit.PlayerID
		if err = q.LockPlayer(ctx, player); err != nil {
			return answer{}, err
		}
	}
	done, err := q.RolledBack(ctx, RolledBackParams{Provider: s.Provider, DebitTxnID: &c.RefTxnID})
	if err != nil {
		return answer{}, err
	}
	if done { // another rollback gave this debit back
		return s.record(ctx, q, c, player, "", nil)
	}
	round, err := q.LockRound(ctx, LockRoundParams{Provider: s.Provider, RoundID: *debit.RoundID, PlayerID: player})
	if err != nil {
		return answer{}, err
	}
	if round.Status == "settled" {
		return answer{}, conflict("ROUND_SETTLED")
	}
	// Each part back where it came from (cash debt first), and the stake no longer counts toward a bonus's wagering.
	pw, err := ledger.PlayerWalletsOf(ctx, tx, player)
	if err != nil {
		return answer{}, err
	}
	legs, err := promos.PaybackLegs(ctx, tx, player, pw, []int64{*debit.LedgerTxnID}, 0, money.Millimes(debit.Amount))
	if err != nil {
		return answer{}, err
	}
	house, err := q.HouseWallet(ctx)
	if err != nil {
		return answer{}, err
	}
	txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindWin, Prefix: ledger.PrefixGR,
		Meta: s.meta(round.Slug, round.Kind, *debit.RoundID, c.TxnID), Legs: append(legs, ledger.Leg{WalletID: house, Amount: -money.Millimes(debit.Amount)})})
	if err != nil {
		return answer{}, err
	}
	if err = promos.Uncount(ctx, tx, *debit.LedgerTxnID); err != nil {
		return answer{}, err
	}
	if err := q.TakeBackStake(ctx, TakeBackStakeParams{Amount: debit.Amount, Now: now, ID: round.ID}); err != nil {
		return answer{}, err
	}
	c.Amount = money.Millimes(debit.Amount)
	return s.record(ctx, q, c, player, "", &txn.ID)
}

// record stores the call with its answer (the player's balance after it, when the player is known) and returns it.
func (s *Service) record(ctx context.Context, q *Queries, c casino.Callback, player int64, round string, txn *int64) (answer, error) {
	in := InsertTxnParams{Provider: s.Provider, TxnID: c.TxnID, Type: c.Op, Amount: int64(c.Amount), LedgerTxnID: txn}
	if c.Op == casino.OpRollback {
		in.RefTxnID = &c.RefTxnID
		if txn == nil {
			in.Amount = 0
		}
	}
	if round != "" {
		in.RoundID = &round
	}
	var a answer
	if player != 0 {
		var b int64
		var err error
		if a, b, err = balanceOf(ctx, q, player); err != nil {
			return answer{}, err
		}
		in.PlayerID, in.BalanceAfter = &player, &b
	}
	return a, q.InsertTxn(ctx, in)
}

// centi is a crash multiplier as the round keeps it: none when the aggregator didn't send one.
func centi(v int) *int32 {
	if v <= 0 {
		return nil
	}
	c := int32(min(v, 1<<31-1)) //nolint:gosec // clamped
	return &c
}
