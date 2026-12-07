// Package idem makes money endpoints safe to retry (spec §8.1): the first request with an Idempotency-Key runs, a
// repeat with the same request gets the stored answer, a repeat with a different one is refused.
package idem

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"uuid"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/httpx"
)

var (
	ErrMismatch   = errors.New("idem: this key was used for a different request")
	ErrInProgress = errors.New("idem: the first request with this key hasn't finished")
)

// Do runs fn once per (actor, key), inside tx: the transaction that also moves the money, so the stored answer and
// the money change commit or roll back together. A second call with the key waits for the first to finish and gets
// its answer. When fn fails (an error, or a 5xx answer) nothing is kept and the key can be retried; fn must return
// an error for anything that must not commit.
func Do(ctx context.Context, tx pgx.Tx, actorID int64, key uuid.UUID, requestHash [32]byte,
	fn func() (status int, body []byte, err error)) (int, []byte, error) {
	q := New(tx)
	claimed, err := q.Claim(ctx, ClaimParams{ActorID: actorID, Key: key, RequestHash: requestHash[:]})
	if err != nil {
		return 0, nil, fmt.Errorf("idem: claim: %w", err)
	}
	if claimed == 0 {
		row, readErr := q.Stored(ctx, StoredParams{ActorID: actorID, Key: key})
		if readErr != nil {
			return 0, nil, fmt.Errorf("idem: read: %w", readErr)
		}
		if !bytes.Equal(row.RequestHash, requestHash[:]) {
			return 0, nil, ErrMismatch
		}
		if row.ResponseStatus == nil {
			return 0, nil, ErrInProgress // only the claiming transaction itself can see an unanswered key
		}
		return int(*row.ResponseStatus), row.ResponseBody, nil
	}

	status, body, err := fn()
	if err != nil {
		return 0, nil, err
	}
	if status < 100 || status > 599 {
		return 0, nil, fmt.Errorf("idem: status %d is not an HTTP status", status)
	}
	if status >= 500 {
		if err := q.Release(ctx, ReleaseParams{ActorID: actorID, Key: key}); err != nil {
			return 0, nil, fmt.Errorf("idem: release: %w", err)
		}
		return status, body, nil
	}
	stored := int32(status) //nolint:gosec // checked to be 100–599 above
	if err := q.Store(ctx, StoreParams{ActorID: actorID, Key: key, ResponseStatus: &stored, ResponseBody: body}); err != nil {
		return 0, nil, fmt.Errorf("idem: store: %w", err)
	}
	return status, body, nil
}

// Answered is the stored answer to the first request with (actor, key), read without claiming the key, so a handler
// that waits before its transaction (the in-play delay) answers a retry at once. ok is false while there is none.
func Answered(ctx context.Context, q DBTX, actorID int64, key uuid.UUID, requestHash [32]byte) (status int, body []byte, ok bool, err error) {
	row, err := New(q).Stored(ctx, StoredParams{ActorID: actorID, Key: key})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, nil, false, nil
	case err != nil:
		return 0, nil, false, fmt.Errorf("idem: read: %w", err)
	case !bytes.Equal(row.RequestHash, requestHash[:]):
		return 0, nil, false, ErrMismatch
	case row.ResponseStatus == nil:
		return 0, nil, false, nil
	}
	return int(*row.ResponseStatus), row.ResponseBody, true, nil
}

// WriteError answers ErrMismatch and ErrInProgress with their problem bodies (spec §8.2). It returns false, writing
// nothing, for any other error.
func WriteError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ErrMismatch):
		httpx.WriteProblem(w, http.StatusUnprocessableEntity, "IDEMPOTENCY_MISMATCH",
			"This Idempotency-Key was already used for a different request.", nil)
	case errors.Is(err, ErrInProgress):
		httpx.WriteProblem(w, http.StatusConflict, "IN_PROGRESS", "The first request with this Idempotency-Key is still running.", nil)
	default:
		return false
	}
	return true
}
