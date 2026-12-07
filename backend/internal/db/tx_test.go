//go:build integration

package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
)

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func rows(t *testing.T, pool *pgxpool.Pool) []int {
	t.Helper()
	got, err := pgx.CollectRows(must(pool.Query(context.Background(), "SELECT n FROM t ORDER BY n")), pgx.RowTo[int])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func must(r pgx.Rows, err error) pgx.Rows {
	if err != nil {
		panic(err)
	}
	return r
}

func TestWithTxRetriesSerializationFailure(t *testing.T) {
	pool := dbtest.New(t)
	mustExec(t, pool, "CREATE TABLE t (n int)")
	ctx := context.Background()
	calls := 0
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		calls++
		if _, err := tx.Exec(ctx, "INSERT INTO t VALUES ($1)", calls); err != nil {
			return err
		}
		if calls < 3 {
			return &pgconn.PgError{Code: "40001"} // serialization_failure
		}
		return nil
	})
	if err != nil {
		t.Fatalf("err = %v, want nil after retries", err)
	}
	if calls != 3 {
		t.Errorf("fn called %d times, want 3", calls)
	}
	if got := rows(t, pool); len(got) != 1 || got[0] != 3 {
		t.Errorf("rows = %v, want only the committed third attempt [3]", got)
	}
}

func TestWithTxGivesUpAfterThreeRetries(t *testing.T) {
	pool := dbtest.New(t)
	calls := 0
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(pgx.Tx) error {
		calls++
		return &pgconn.PgError{Code: "40P01"} // deadlock_detected
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "40P01" {
		t.Fatalf("err = %v, want the deadlock error", err)
	}
	if calls != 4 {
		t.Errorf("fn called %d times, want 4 (1 try + 3 retries)", calls)
	}
}

func TestWithTxRollsBackOnError(t *testing.T) {
	pool := dbtest.New(t)
	mustExec(t, pool, "CREATE TABLE t (n int)")
	ctx := context.Background()
	boom := errors.New("boom")
	calls := 0
	err := db.WithTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		calls++
		if _, err := tx.Exec(ctx, "INSERT INTO t VALUES (1)"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if calls != 1 {
		t.Errorf("fn called %d times, want 1 (other errors aren't retried)", calls)
	}
	if got := rows(t, pool); len(got) != 0 {
		t.Errorf("rows = %v, want none (rolled back)", got)
	}
}
