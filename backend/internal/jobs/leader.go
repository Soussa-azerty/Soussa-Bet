// Package jobs runs the worker's background jobs: one leader at a time across the VMs, each job at its Tunis
// wall-clock time.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrLostLock: the leader's lock session ended (a dead connection or a killed backend) while its jobs ran.
var ErrLostLock = errors.New("jobs: lost the leader lock")

// pingEvery is how often the leader checks that the session holding its lock is still alive; lockIdle is how long
// that session may go without a query before the server ends it, freeing the lock (variables for the tests).
var (
	pingEvery = 2 * time.Second
	lockIdle  = 15 * time.Second
)

// Leader waits for the session advisory lock lockKey, then runs run until it returns or ctx ends. The lock sits on
// a connection of its own, taken out of the pool. If that session dies, run's context is cancelled and Leader
// returns ErrLostLock; another instance may take the lock before run has stopped, so jobs must be safe to repeat.
func Leader(ctx context.Context, pool *pgxpool.Pool, lockKey int64, run func(context.Context) error) error {
	pooled, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("jobs: connection: %w", err)
	}
	conn := pooled.Hijack() // the session holds the lock: it never goes back to the pool
	defer func() { _ = conn.Close(context.Background()) }()
	if limitErr := New(conn).SetIdleLimit(ctx, strconv.FormatInt(lockIdle.Milliseconds(), 10)); limitErr != nil {
		return fmt.Errorf("jobs: idle limit: %w", limitErr)
	}
	if lockErr := New(conn).AdvisoryLock(ctx, lockKey); lockErr != nil {
		if ctx.Err() != nil {
			return nil // shutting down while waiting for the lock
		}
		return fmt.Errorf("jobs: lock: %w", lockErr)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	lost, watching := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watching)
		tick := time.NewTicker(pingEvery)
		defer tick.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-tick.C:
				// A ping on a dead network would hang for minutes: past pingEvery it counts as lost.
				pingCtx, stop := context.WithTimeout(runCtx, pingEvery)
				pingErr := conn.Ping(pingCtx)
				stop()
				if pingErr != nil && runCtx.Err() == nil {
					close(lost)
					cancel()
					return
				}
			}
		}
	}()
	err = run(runCtx)
	cancel()
	<-watching // the watcher is done with conn before it closes
	select {
	case <-lost:
		return ErrLostLock
	default:
		return err
	}
}
