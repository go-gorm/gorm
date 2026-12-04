package gorm_test

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// openContextTimeoutDB opens an in-memory SQLite DB whose per-operation
// context timeout is long: a leaked timer would outlive the test process.
func openContextTimeoutDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{DefaultContextTimeout: time.Hour})
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}
	return db
}

// TestDefaultContextTimeoutReleasesContext pins that the timeout context GORM
// creates for an operation is canceled when the operation returns, instead of
// holding its timer for the whole timeout, and that the caller's context is
// restored on the statement afterwards.
func TestDefaultContextTimeoutReleasesContext(t *testing.T) {
	db := openContextTimeoutDB(t)

	var operationContext context.Context
	if err := db.Callback().Raw().After("gorm:raw").Register("test:capture_timeout_context", func(tx *gorm.DB) {
		operationContext = tx.Statement.Context
	}); err != nil {
		t.Fatalf("register callback failed: %v", err)
	}

	result := db.Exec("SELECT 1")
	if result.Error != nil {
		t.Fatalf("exec failed: %v", result.Error)
	}
	if operationContext == nil {
		t.Fatal("the raw callback did not capture the per-operation context")
	}

	select {
	case <-operationContext.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the operation context still has not been canceled; its timer is leaked until the timeout expires")
	}
	if _, ok := result.Statement.Context.Deadline(); ok {
		t.Fatal("the per-operation deadline is still attached to the statement; a reused chained DB would skip its own timeout")
	}
}

// TestDefaultContextTimeoutTransactionReuse pins that canceling the timeout
// context does not break a second operation on the same transaction.
func TestDefaultContextTimeoutTransactionReuse(t *testing.T) {
	db := openContextTimeoutDB(t)

	tx := db.Begin()
	if tx.Error != nil {
		t.Fatalf("begin failed: %v", tx.Error)
	}
	for i := 0; i < 3; i++ {
		var one int
		if err := tx.Raw("SELECT 1").Scan(&one).Error; err != nil {
			t.Fatalf("operation %d failed: %v", i, err)
		}
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatalf("commit failed: %v", err)
	}
}

// TestDefaultContextTimeoutKeepsLazyRowsReadable pins that the timer is not
// released while the caller still reads the rows Execute handed back.
func TestDefaultContextTimeoutKeepsLazyRowsReadable(t *testing.T) {
	db := openContextTimeoutDB(t)

	rows, err := db.Raw("SELECT 1").Rows()
	if err != nil {
		t.Fatalf("rows failed: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows failed: %v", err)
		}
	}()
	for rows.Next() {
		var one int
		if err := rows.Scan(&one); err != nil {
			t.Fatalf("scan failed: %v", err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows iteration failed: %v", err)
	}
}

type contextTimeoutItem struct {
	ID   uint
	Name string
}

// TestDefaultContextTimeoutChainedReuse pins that restoring the caller's
// context after Execute keeps a chained *gorm.DB reusable: the first call
// must not leave its per-operation deadline on the shared statement, or the
// next call skips creating a fresh timeout and queries with a canceled one.
func TestDefaultContextTimeoutChainedReuse(t *testing.T) {
	db := openContextTimeoutDB(t)

	if err := db.AutoMigrate(&contextTimeoutItem{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	if err := db.Create(&contextTimeoutItem{Name: "first"}).Error; err != nil {
		t.Fatalf("create failed: %v", err)
	}

	q := db.Model(&contextTimeoutItem{}).Where("name <> ?", "")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		t.Fatalf("Count on the chained DB failed: %v", err)
	}
	if total != 1 {
		t.Fatalf("Count = %d, want 1", total)
	}
	var page []contextTimeoutItem
	if err := q.Offset(0).Limit(1).Find(&page).Error; err != nil {
		t.Fatalf("second call on the same chained DB failed: %v", err)
	}
	if len(page) != 1 {
		t.Fatalf("Find returned %d rows, want 1", len(page))
	}

	tx := db.Where("name <> ?", "")
	var all []contextTimeoutItem
	if err := tx.Find(&all).Error; err != nil {
		t.Fatalf("Find on the chained DB failed: %v", err)
	}
	var first contextTimeoutItem
	if err := tx.First(&first).Error; err != nil {
		t.Fatalf("second call on the same chained DB failed: %v", err)
	}
}
