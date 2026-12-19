package callbacks_test

import (
	"context"
	"database/sql"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/utils/tests"
)

type mockTxPool struct {
	gorm.ConnPool
	tx            *mockTx
	beginCount    int
	commitCount   int
	rollbackCount int
}

func (m *mockTxPool) BeginTx(ctx context.Context, opts *sql.TxOptions) (gorm.ConnPool, error) {
	m.beginCount++
	m.tx = &mockTx{pool: m}
	return m.tx, nil
}

type mockTx struct {
	gorm.ConnPool
	pool *mockTxPool
}

func (t *mockTx) Commit() error {
	t.pool.commitCount++
	return nil
}

func (t *mockTx) Rollback() error {
	t.pool.rollbackCount++
	return nil
}

func newMockTxDB(t *testing.T) (*gorm.DB, *mockTxPool) {
	t.Helper()
	pool := &mockTxPool{}
	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{
		ConnPool: pool,
	})
	if err != nil {
		t.Fatalf("failed to open gorm db: %v", err)
	}
	return db, pool
}

func TestDefaultTransactionRollbackOnCallbackPanic(t *testing.T) {
	type item struct {
		ID uint
	}

	t.Run("panic before commit rolls back and restores ConnPool", func(t *testing.T) {
		db, pool := newMockTxDB(t)
		if err := db.Callback().Create().Replace("gorm:create", func(tx *gorm.DB) {
			panic("boom")
		}); err != nil {
			t.Fatalf("failed to replace create callback: %v", err)
		}

		var createDB *gorm.DB
		var recovered any
		func() {
			defer func() {
				recovered = recover()
			}()
			createDB = db.Session(&gorm.Session{})
			createDB.Create(&item{})
		}()

		if recovered != "boom" {
			t.Fatalf("expected panic %q, got %v", "boom", recovered)
		}
		if pool.beginCount != 1 {
			t.Fatalf("expected 1 begin, got %d", pool.beginCount)
		}
		if pool.rollbackCount != 1 {
			t.Fatalf("expected 1 rollback, got %d", pool.rollbackCount)
		}
		if pool.commitCount != 0 {
			t.Fatalf("expected 0 commits, got %d", pool.commitCount)
		}
		if createDB.Statement.ConnPool != pool {
			t.Fatalf("expected Statement.ConnPool to be restored to root pool")
		}
	})

	t.Run("panic after commit does not roll back committed transaction", func(t *testing.T) {
		db, pool := newMockTxDB(t)
		if err := db.Callback().Create().Replace("gorm:create", func(tx *gorm.DB) {}); err != nil {
			t.Fatalf("failed to replace create callback: %v", err)
		}
		if err := db.Callback().Create().After("gorm:commit_or_rollback_transaction").Register("test:panic_after_commit", func(tx *gorm.DB) {
			panic("after commit")
		}); err != nil {
			t.Fatalf("failed to register after-commit callback: %v", err)
		}

		var recovered any
		func() {
			defer func() {
				recovered = recover()
			}()
			db.Create(&item{})
		}()

		if recovered != "after commit" {
			t.Fatalf("expected panic %q, got %v", "after commit", recovered)
		}
		if pool.beginCount != 1 {
			t.Fatalf("expected 1 begin, got %d", pool.beginCount)
		}
		if pool.commitCount != 1 {
			t.Fatalf("expected 1 commit, got %d", pool.commitCount)
		}
		if pool.rollbackCount != 0 {
			t.Fatalf("expected 0 rollbacks after commit, got %d", pool.rollbackCount)
		}
	})

	t.Run("normal create commits once and restores ConnPool", func(t *testing.T) {
		db, pool := newMockTxDB(t)
		if err := db.Callback().Create().Replace("gorm:create", func(tx *gorm.DB) {}); err != nil {
			t.Fatalf("failed to replace create callback: %v", err)
		}

		tx := db.Create(&item{})
		if tx.Error != nil {
			t.Fatalf("unexpected error: %v", tx.Error)
		}
		if pool.beginCount != 1 || pool.commitCount != 1 || pool.rollbackCount != 0 {
			t.Fatalf("unexpected counts: begin=%d commit=%d rollback=%d", pool.beginCount, pool.commitCount, pool.rollbackCount)
		}
		if tx.Statement.ConnPool != pool {
			t.Fatalf("expected Statement.ConnPool to be restored to root pool")
		}
	})
}
