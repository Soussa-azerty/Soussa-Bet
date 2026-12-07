// Package ledger is the double-entry ledger (spec §5.3): every money movement is one transaction whose entries
// sum to zero, wallets keep running balances that never break their floor, and every level above a touched
// account can see the movement.
package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/money"
)

// Leg is one side of a posting: + credits the wallet, − debits it.
type Leg struct {
	WalletID int64
	Amount   money.Millimes
}

// Posting is one money movement. InitiatorID is 0 for system jobs. Ref, when set, is a reference of Prefix's made
// before the movement (an online deposit's DP-); otherwise Post draws the next one.
type Posting struct {
	Kind        Kind
	Prefix      string
	Ref         string
	InitiatorID int64
	Meta        map[string]any
	Legs        []Leg
}

// Txn is the written transaction.
type Txn struct {
	ID        int64
	Ref       string
	CreatedAt time.Time
}

var (
	ErrUnbalanced     = errors.New("ledger: a posting needs two or more legs that sum to zero")
	ErrEmptyLeg       = errors.New("ledger: a leg moves nothing")
	ErrWalletNotFound = errors.New("ledger: wallet not found")
)

// InsufficientFundsError: the posting would take the wallet below its floor. Nothing was written.
type InsufficientFundsError struct {
	WalletID int64
	Kind     string
}

func (e InsufficientFundsError) Error() string {
	return fmt.Sprintf("ledger: insufficient funds in %s wallet %d", e.Kind, e.WalletID)
}

// Post writes p in tx: it locks the wallets in id order, refuses a leg that would break a floor, then writes the
// transaction, its entries (with balance_after), the new balances and the visibility scopes.
func Post(ctx context.Context, tx pgx.Tx, p Posting) (Txn, error) {
	if len(p.Legs) < 2 {
		return Txn{}, ErrUnbalanced
	}
	var sum int64
	ids := make([]int64, len(p.Legs))
	for i, l := range p.Legs {
		if l.Amount == 0 {
			return Txn{}, ErrEmptyLeg
		}
		var ok bool
		if sum, ok = add(sum, int64(l.Amount)); !ok {
			return Txn{}, ErrUnbalanced
		}
		ids[i] = l.WalletID
	}
	if sum != 0 {
		return Txn{}, ErrUnbalanced
	}
	seq, ok := refSeq[p.Prefix]
	if !ok {
		return Txn{}, fmt.Errorf("ledger: unknown reference prefix %q", p.Prefix)
	}

	q := New(tx)
	locked, err := q.LockWallets(ctx, ids)
	if err != nil {
		return Txn{}, fmt.Errorf("ledger: lock wallets: %w", err)
	}
	wallets := make(map[int64]Wallet, len(locked))
	for _, w := range locked {
		wallets[w.ID] = w
	}
	// A wallet may appear in several legs: each leg's balance_after follows the one before it.
	after := make([]int64, len(p.Legs))
	for i, l := range p.Legs {
		w, ok := wallets[l.WalletID]
		if !ok {
			return Txn{}, fmt.Errorf("%w: %d", ErrWalletNotFound, l.WalletID)
		}
		if w.Balance, ok = add(w.Balance, int64(l.Amount)); !ok {
			return Txn{}, fmt.Errorf("ledger: wallet %d: %w", w.ID, money.ErrOverflow)
		}
		if w.Floor != nil && w.Balance < *w.Floor {
			return Txn{}, InsufficientFundsError{WalletID: w.ID, Kind: w.Kind}
		}
		wallets[w.ID] = w
		after[i] = w.Balance
	}

	ref := p.Ref
	if ref == "" {
		n, refErr := q.NextRef(ctx, seq)
		if refErr != nil {
			return Txn{}, fmt.Errorf("ledger: reference: %w", refErr)
		}
		ref = p.Prefix + strconv.FormatInt(n, 10)
	} else if !strings.HasPrefix(ref, p.Prefix) {
		return Txn{}, fmt.Errorf("ledger: reference %q isn't a %s reference", ref, p.Prefix)
	}
	meta, err := json.Marshal(p.Meta)
	if err != nil {
		return Txn{}, fmt.Errorf("ledger: meta: %w", err)
	}
	if p.Meta == nil {
		meta = []byte("{}")
	}
	var initiator *int64
	if p.InitiatorID != 0 {
		initiator = &p.InitiatorID
	}
	txn, err := q.InsertTxn(ctx, InsertTxnParams{Ref: ref, Kind: string(p.Kind), InitiatorID: initiator, Meta: meta})
	if err != nil {
		return Txn{}, fmt.Errorf("ledger: insert transaction: %w", err)
	}

	amounts := make([]int64, len(p.Legs))
	for i, l := range p.Legs {
		amounts[i] = int64(l.Amount)
	}
	if err := q.InsertEntries(ctx, InsertEntriesParams{TxnID: txn.ID, CreatedAt: txn.CreatedAt,
		WalletIds: ids, Amounts: amounts, BalancesAfter: after}); err != nil {
		return Txn{}, fmt.Errorf("ledger: insert entries: %w", err)
	}
	var walletIDs, balances, accountIDs, players []int64
	for id, w := range wallets {
		walletIDs, balances = append(walletIDs, id), append(balances, w.Balance)
		if w.AccountID != nil {
			accountIDs = append(accountIDs, *w.AccountID)
		}
		if w.Kind == "cash" || w.Kind == "bonus" || w.Kind == "hold" || w.Kind == "debt" {
			players = append(players, *w.AccountID)
		}
	}
	if err := q.SetBalances(ctx, SetBalancesParams{Ids: walletIDs, Balances: balances}); err != nil {
		return Txn{}, fmt.Errorf("ledger: balances: %w", err)
	}
	if len(accountIDs) > 0 {
		if err := q.InsertScopes(ctx, InsertScopesParams{CreatedAt: txn.CreatedAt, TxnID: txn.ID, AccountIds: accountIDs}); err != nil {
			return Txn{}, fmt.Errorf("ledger: scopes: %w", err)
		}
	}
	// shortcut: transactions that NOTIFY commit one at a time (PostgreSQL's notify queue lock, held through each commit's
	// flush, with the player's and wallets' row locks still held), so every posting that moves a player's wallet now
	// does; move wallet events to NATS (spec §6.4) if the load test shows postings queueing there.
	if len(players) > 0 {
		if err := q.NotifyWallets(ctx, players); err != nil {
			return Txn{}, fmt.Errorf("ledger: wallet events: %w", err)
		}
	}
	return Txn{ID: txn.ID, Ref: ref, CreatedAt: txn.CreatedAt}, nil
}

// add is a + b, and false when that overflows int64 (a wrapped sum could pass as zero).
func add(a, b int64) (int64, bool) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, false
	}
	return a + b, true
}
