// Package accounts is the account tree: owner → super admins → admins (counters) → players (spec §4). Queries
// take the actor's account ID; out-of-subtree accounts look the same as missing ones.
package accounts

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var (
	ErrWrongParentRole = errors.New("accounts: an account is created by the level directly above it")
	ErrParentInactive  = errors.New("accounts: the parent account is paused or closed")
	ErrNotFound        = errors.New("accounts: not found")
)

// Account is one node of the tree. Ancestors run from the owner down to the parent.
type Account struct {
	ID          int64
	PublicID    string
	Role        Role
	ParentID    *int64
	Ancestors   []int64
	DisplayName string
	Status      string
}

// CreateInput: ParentID and CreatedBy are 0 only for the owner. PublicID is for the demo seed, which recreates
// the designs' IDs; leave it empty to take the role's next number.
type CreateInput struct {
	ParentID    int64
	Role        Role
	DisplayName string
	CreatedBy   int64
	PublicID    string
}

// Create adds an account under its parent, with the wallets its role needs (and a player its players row), in tx.
func Create(ctx context.Context, tx pgx.Tx, in CreateInput) (Account, error) {
	q := New(tx)
	var parent *int64
	var ancestors []int64
	if in.Role == Owner {
		if in.ParentID != 0 {
			return Account{}, ErrWrongParentRole
		}
	} else {
		want, ok := parentRole[in.Role]
		if !ok {
			return Account{}, fmt.Errorf("%w: unknown role %q", ErrWrongParentRole, in.Role)
		}
		p, err := q.ParentForCreate(ctx, in.ParentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return Account{}, fmt.Errorf("%w: no parent %d", ErrWrongParentRole, in.ParentID)
		}
		if err != nil {
			return Account{}, fmt.Errorf("accounts: read parent: %w", err)
		}
		if p.Role != want {
			return Account{}, ErrWrongParentRole
		}
		if p.Status != "active" {
			return Account{}, ErrParentInactive
		}
		parent = &in.ParentID
		ancestors = append(p.Ancestors, in.ParentID)
	}

	id := in.PublicID
	switch {
	case id != "":
	case in.Role == Owner:
		id = "OWNER"
	default:
		n, err := q.NextPublicNumber(ctx, publicSeq[in.Role])
		if err != nil {
			return Account{}, fmt.Errorf("accounts: public ID: %w", err)
		}
		id = publicID(in.Role, n)
	}

	var createdBy *int64
	if in.CreatedBy != 0 {
		createdBy = &in.CreatedBy
	}
	if ancestors == nil {
		ancestors = []int64{} // NOT NULL column: an empty array, not NULL
	}
	row, err := q.InsertAccount(ctx, InsertAccountParams{
		PublicID: id, Role: in.Role, ParentID: parent, Ancestors: ancestors,
		DisplayName: in.DisplayName, CreatedBy: createdBy,
	})
	if err != nil {
		return Account{}, fmt.Errorf("accounts: insert: %w", err)
	}
	if err := q.InsertWallets(ctx, InsertWalletsParams{AccountID: row.ID, Kinds: walletKinds[in.Role]}); err != nil {
		return Account{}, fmt.Errorf("accounts: wallets: %w", err)
	}
	if in.Role == Player {
		if err := q.InsertPlayer(ctx, row.ID); err != nil {
			return Account{}, fmt.Errorf("accounts: players row: %w", err)
		}
	}
	return Account(row), nil
}

// Get returns one account (no scoping: callers check InSubtree first).
func Get(ctx context.Context, q DBTX, id int64) (Account, error) {
	row, err := New(q).GetAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("accounts: get: %w", err)
	}
	return Account(row), nil
}

// InSubtree reports whether target is actorID's own account or one below it.
func InSubtree(ctx context.Context, q DBTX, actorID, targetID int64) (bool, error) {
	ok, err := New(q).InSubtree(ctx, InSubtreeParams{TargetID: targetID, ActorID: actorID})
	if err != nil {
		return false, fmt.Errorf("accounts: subtree: %w", err)
	}
	return ok, nil
}
