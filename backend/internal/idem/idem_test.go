//go:build integration

package idem_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/idem"
)

// actors creates an owner and one super admin to act with.
func actors(t *testing.T, pool *pgxpool.Pool) (owner, sa int64) {
	t.Helper()
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		o, err := accounts.Create(context.Background(), tx, accounts.CreateInput{Role: accounts.Owner, DisplayName: "Owner"})
		if err != nil {
			return err
		}
		s, err := accounts.Create(context.Background(), tx, accounts.CreateInput{ParentID: o.ID, Role: accounts.SuperAdmin, DisplayName: "Tunis North", CreatedBy: o.ID})
		owner, sa = o.ID, s.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return owner, sa
}

type result struct {
	status int
	body   string
	err    error
}

// do runs idem.Do in its own transaction, as a money handler would; fn's error rolls the transaction back.
func do(pool *pgxpool.Pool, actor int64, key uuid.UUID, body string, fn func() (int, []byte, error)) result {
	var r result
	r.err = db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		status, b, err := idem.Do(context.Background(), tx, actor, key, sha256.Sum256([]byte(body)), fn)
		r.status, r.body = status, string(b)
		return err
	})
	return r
}

// counting returns an fn that counts its runs and answers 201 with a body that differs on each run.
func counting(runs *atomic.Int32) func() (int, []byte, error) {
	return func() (int, []byte, error) {
		n := runs.Add(1)
		return http.StatusCreated, []byte(`{"ref":"TX-` + strconv.Itoa(int(n)) + `","amountMillimes":1000}`), nil
	}
}

func TestReplayReturnsStoredResponse(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	owner, _ := actors(t, pool)
	key := uuid.New()
	var runs atomic.Int32
	first := do(pool, owner, key, `{"amount":1000}`, counting(&runs))
	second := do(pool, owner, key, `{"amount":1000}`, counting(&runs))
	if first.err != nil || second.err != nil {
		t.Fatalf("errors: %v, %v", first.err, second.err)
	}
	if runs.Load() != 1 {
		t.Fatalf("fn ran %d times, want 1", runs.Load())
	}
	if second.status != http.StatusCreated || second.body != first.body {
		t.Fatalf("replay = %d %q, want %d %q", second.status, second.body, first.status, first.body)
	}
}

func TestDifferentBodySameKey(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	owner, _ := actors(t, pool)
	key := uuid.New()
	var runs atomic.Int32
	do(pool, owner, key, `{"amount":1000}`, counting(&runs))
	r := do(pool, owner, key, `{"amount":9000}`, counting(&runs))
	if !errors.Is(r.err, idem.ErrMismatch) || runs.Load() != 1 {
		t.Fatalf("second body: err = %v after %d runs, want ErrMismatch after 1", r.err, runs.Load())
	}
	rec := httptest.NewRecorder()
	if !idem.WriteError(rec, r.err) || rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"IDEMPOTENCY_MISMATCH"`) {
		t.Fatalf("problem = %d %s, want 422 IDEMPOTENCY_MISMATCH", rec.Code, rec.Body)
	}
}

func TestConcurrentSameKey(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	owner, _ := actors(t, pool)
	key := uuid.New()
	var runs atomic.Int32
	slow := func() (int, []byte, error) {
		time.Sleep(300 * time.Millisecond) // the other call arrives while this one holds the key
		return counting(&runs)()
	}
	var wg sync.WaitGroup
	results := make([]result, 2)
	for i := range results {
		wg.Go(func() { results[i] = do(pool, owner, key, `{"amount":1000}`, slow) })
	}
	wg.Wait()
	if runs.Load() != 1 {
		t.Fatalf("fn ran %d times, want 1", runs.Load())
	}
	for _, r := range results {
		replayed := r.err == nil && r.status == http.StatusCreated
		if !replayed && !errors.Is(r.err, idem.ErrInProgress) {
			t.Fatalf("result %+v: want the stored answer or ErrInProgress", r)
		}
	}
	if results[0].err == nil && results[1].err == nil && results[0].body != results[1].body {
		t.Fatalf("bodies differ: %q vs %q", results[0].body, results[1].body)
	}
}

func TestInProgressWithinOneTransaction(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	owner, _ := actors(t, pool)
	key, hash := uuid.New(), sha256.Sum256([]byte(`{}`))
	nestedRan := false
	err := db.WithTx(context.Background(), pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, _, err := idem.Do(context.Background(), tx, owner, key, hash, func() (int, []byte, error) {
			_, _, inner := idem.Do(context.Background(), tx, owner, key, hash, func() (int, []byte, error) {
				nestedRan = true
				return 0, nil, nil
			})
			return 0, nil, inner
		})
		return err
	})
	if !errors.Is(err, idem.ErrInProgress) || nestedRan {
		t.Fatalf("nested same key: err = %v (nested ran: %v), want ErrInProgress", err, nestedRan)
	}
	rec := httptest.NewRecorder()
	if !idem.WriteError(rec, err) || rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"IN_PROGRESS"`) {
		t.Fatalf("problem = %d %s, want 409 IN_PROGRESS", rec.Code, rec.Body)
	}
	if idem.WriteError(httptest.NewRecorder(), errors.New("other")) {
		t.Fatal("WriteError claimed an unrelated error")
	}
}

func TestFailedOperationNotStored(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	owner, _ := actors(t, pool)
	var runs atomic.Int32
	for _, fail := range []func() (int, []byte, error){
		func() (int, []byte, error) { runs.Add(1); return 0, nil, errors.New("database went away") },
		func() (int, []byte, error) {
			runs.Add(1)
			return http.StatusServiceUnavailable, []byte(`{"code":"PROVIDER_UNAVAILABLE"}`), nil
		},
	} {
		key := uuid.New()
		do(pool, owner, key, `{}`, fail)
		if r := do(pool, owner, key, `{}`, counting(&runs)); r.err != nil || r.status != http.StatusCreated {
			t.Fatalf("retry after a failure: %+v, want 201", r)
		}
	}
	if runs.Load() != 4 {
		t.Fatalf("fn ran %d times, want 4 (each failure, then each retry)", runs.Load())
	}
}

func TestKeyScopedPerActor(t *testing.T) {
	pool := dbtest.AsApp(t, dbtest.New(t))
	owner, sa := actors(t, pool)
	key := uuid.New()
	var runs atomic.Int32
	do(pool, owner, key, `{}`, counting(&runs))
	if r := do(pool, sa, key, `{}`, counting(&runs)); r.err != nil || runs.Load() != 2 {
		t.Fatalf("another actor's same key: %+v after %d runs, want its own run", r, runs.Load())
	}
}
