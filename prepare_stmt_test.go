package gorm_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type gatedPreparePool struct {
	*sql.DB
	started chan struct{}
	release chan struct{}
	calls   int32
}

func (p *gatedPreparePool) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	if query == "SELECT 1" && atomic.AddInt32(&p.calls, 1) == 1 {
		close(p.started)
		select {
		case <-p.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return p.DB.PrepareContext(ctx, query)
}

// Signal when a second caller starts waiting for a pending statement.
type prepareWaitContext struct {
	context.Context
	once    sync.Once
	waiting chan struct{}
}

func (c *prepareWaitContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

func newGatedPreparePool(t *testing.T) *gatedPreparePool {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return &gatedPreparePool{DB: conn, started: make(chan struct{}), release: make(chan struct{})}
}

func checkPrepareResult(t *testing.T, done <-chan error, want error) {
	t.Helper()
	select {
	case err := <-done:
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("statement blocked by an in-flight prepare")
	}
}

func TestPreparedStmtWait(t *testing.T) {
	for _, tt := range []struct {
		name                      string
		cancelOwner, cancelWaiter bool
		wantCalls                 int32
	}{
		{name: "share result", wantCalls: 1},
		{name: "cancel waiter", cancelWaiter: true, wantCalls: 1},
		{name: "cancel owner", cancelOwner: true, wantCalls: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool := newGatedPreparePool(t)
			stmts := gorm.NewPreparedStmtDB(pool, 10, time.Hour)
			defer stmts.Close()

			exec := func(ctx context.Context, query string) <-chan error {
				done := make(chan error, 1)
				go func() {
					_, err := stmts.ExecContext(ctx, query)
					done <- err
				}()
				return done
			}
			ownerCtx, stopOwner := context.WithCancel(context.Background())
			defer stopOwner()
			owner := exec(ownerCtx, "SELECT 1")
			select {
			case <-pool.started:
			case <-time.After(2 * time.Second):
				t.Fatal("owner did not start preparation")
			}
			ctx, stopWaiter := context.WithCancel(context.Background())
			defer stopWaiter()
			waitCtx := &prepareWaitContext{Context: ctx, waiting: make(chan struct{})}
			waiter := exec(waitCtx, "SELECT 1")
			select {
			case <-waitCtx.waiting:
			case <-time.After(2 * time.Second):
				t.Fatal("waiter did not observe its context")
			}

			// A miss on another key needs the write lock before the owner finishes.
			checkPrepareResult(t, exec(context.Background(), "SELECT 2"), nil)
			switch {
			case tt.cancelOwner:
				stopOwner()
				checkPrepareResult(t, owner, context.Canceled)
				checkPrepareResult(t, waiter, context.Canceled)
			case tt.cancelWaiter:
				stopWaiter()
				checkPrepareResult(t, waiter, context.Canceled)
				close(pool.release)
				checkPrepareResult(t, owner, nil)
			default:
				close(pool.release)
				checkPrepareResult(t, owner, nil)
				checkPrepareResult(t, waiter, nil)
			}

			// Only a failed prepare should force another round trip.
			checkPrepareResult(t, exec(context.Background(), "SELECT 1"), nil)
			if got := atomic.LoadInt32(&pool.calls); got != tt.wantCalls {
				t.Fatalf("prepared SELECT 1 %d times, want %d", got, tt.wantCalls)
			}
		})
	}
}

func TestPreparedStmtNilCacheEntry(t *testing.T) {
	pool := newGatedPreparePool(t)
	close(pool.release)
	stmts := gorm.NewPreparedStmtDB(pool, 10, time.Hour)
	defer stmts.Close()

	stmts.Stmts.Set("SELECT 1", nil)

	if _, err := stmts.ExecContext(context.Background(), "SELECT 1"); err != nil {
		t.Fatalf("nil cache entry should be replaced, got %v", err)
	}
	if got := atomic.LoadInt32(&pool.calls); got != 1 {
		t.Fatalf("prepared SELECT 1 %d times, want 1", got)
	}

	if _, err := stmts.ExecContext(context.Background(), "SELECT 1"); err != nil {
		t.Fatalf("cached statement should be reused, got %v", err)
	}
	if got := atomic.LoadInt32(&pool.calls); got != 1 {
		t.Fatalf("prepared SELECT 1 %d times after reuse, want 1", got)
	}
}

func TestPreparedStmtNilStore(t *testing.T) {
	pool := newGatedPreparePool(t)
	stmts := &gorm.PreparedStmtDB{ConnPool: pool, Mux: &sync.RWMutex{}}

	_, err := stmts.ExecContext(context.Background(), "SELECT 1")
	if !errors.Is(err, gorm.ErrInvalidDB) {
		t.Fatalf("got %v, want %v", err, gorm.ErrInvalidDB)
	}
}
