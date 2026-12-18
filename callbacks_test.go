package gorm_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type hotPathUser struct {
	ID   uint
	Name string
}

// customEnablerLogger implements both logger.Interface and logger.TraceEnabler.
type customEnablerLogger struct {
	enabled    bool
	traceCount int64
	lastBegin  time.Time
	lastCtxErr error
	lastSQL    string
}

func (l *customEnablerLogger) LogMode(level logger.LogLevel) logger.Interface {
	return &customEnablerLogger{
		enabled: level > logger.Silent,
	}
}

func (l *customEnablerLogger) Info(context.Context, string, ...interface{})  {}
func (l *customEnablerLogger) Warn(context.Context, string, ...interface{})  {}
func (l *customEnablerLogger) Error(context.Context, string, ...interface{}) {}

func (l *customEnablerLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	atomic.AddInt64(&l.traceCount, 1)
	l.lastBegin = begin
	if ctx != nil {
		l.lastCtxErr = ctx.Err()
	}
	l.lastSQL, _ = fc()
}

func (l *customEnablerLogger) TraceEnabled() bool {
	return l.enabled
}

// legacyLogger implements only logger.Interface (NOT logger.TraceEnabler).
type legacyLogger struct {
	traceCount int64
	lastCtxErr error
}

func (l *legacyLogger) LogMode(logger.LogLevel) logger.Interface      { return l }
func (l *legacyLogger) Info(context.Context, string, ...interface{})  {}
func (l *legacyLogger) Warn(context.Context, string, ...interface{})  {}
func (l *legacyLogger) Error(context.Context, string, ...interface{}) {}
func (l *legacyLogger) Trace(ctx context.Context, _ time.Time, _ func() (string, int64), _ error) {
	atomic.AddInt64(&l.traceCount, 1)
	if ctx != nil {
		l.lastCtxErr = ctx.Err()
	}
}

func openHotPathDB(t testing.TB, cfg *gorm.Config) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), cfg)
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}
	if err := db.AutoMigrate(&hotPathUser{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	return db
}

func TestSilentLoggerSkipsTrace(t *testing.T) {
	t.Run("TraceEnabler disabled skips Trace across operations", func(t *testing.T) {
		cl := &customEnablerLogger{enabled: false}
		db := openHotPathDB(t, &gorm.Config{Logger: cl})
		atomic.StoreInt64(&cl.traceCount, 0)

		u := hotPathUser{Name: "silent-test"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatalf("create failed: %v", err)
		}

		var got hotPathUser
		if err := db.First(&got, u.ID).Error; err != nil {
			t.Fatalf("first failed: %v", err)
		}

		if err := db.Model(&got).Update("name", "updated").Error; err != nil {
			t.Fatalf("update failed: %v", err)
		}

		var scanned string
		if err := db.Model(&hotPathUser{}).Select("name").Where("id = ?", u.ID).Scan(&scanned).Error; err != nil {
			t.Fatalf("scan failed: %v", err)
		}
		if scanned != "updated" {
			t.Fatalf("expected scanned name %q, got %q", "updated", scanned)
		}

		if err := db.Delete(&got).Error; err != nil {
			t.Fatalf("delete failed: %v", err)
		}

		if c := atomic.LoadInt64(&cl.traceCount); c != 0 {
			t.Fatalf("expected 0 Trace calls when TraceEnabled() is false, got %d", c)
		}
	})

	t.Run("TraceEnabler enabled invokes Trace with valid begin time", func(t *testing.T) {
		cl := &customEnablerLogger{enabled: true}
		db := openHotPathDB(t, &gorm.Config{Logger: cl})
		atomic.StoreInt64(&cl.traceCount, 0)

		var count int64
		if err := db.Model(&hotPathUser{}).Count(&count).Error; err != nil {
			t.Fatalf("count failed: %v", err)
		}
		if atomic.LoadInt64(&cl.traceCount) != 1 {
			t.Fatalf("expected 1 Trace call, got %d", atomic.LoadInt64(&cl.traceCount))
		}
		if cl.lastBegin.IsZero() {
			t.Fatalf("expected non-zero begin time")
		}
		if cl.lastSQL == "" {
			t.Fatalf("expected non-empty SQL")
		}
	})

	t.Run("Debug re-enables tracing on silent logger", func(t *testing.T) {
		cl := &customEnablerLogger{enabled: false}
		db := openHotPathDB(t, &gorm.Config{Logger: cl})
		atomic.StoreInt64(&cl.traceCount, 0)

		debugDB := db.Debug()
		var count int64
		if err := debugDB.Model(&hotPathUser{}).Count(&count).Error; err != nil {
			t.Fatalf("count failed: %v", err)
		}
		if atomic.LoadInt64(&debugDB.Logger.(*customEnablerLogger).traceCount) != 1 {
			t.Fatalf("expected Trace to be called on db.Debug()")
		}
		if atomic.LoadInt64(&cl.traceCount) != 0 {
			t.Fatalf("expected base silent logger not to be traced, got %d", atomic.LoadInt64(&cl.traceCount))
		}
	})

	t.Run("Legacy logger without TraceEnabler still receives Trace calls", func(t *testing.T) {
		ll := &legacyLogger{}
		db := openHotPathDB(t, &gorm.Config{Logger: ll})
		atomic.StoreInt64(&ll.traceCount, 0)

		var count int64
		if err := db.Model(&hotPathUser{}).Count(&count).Error; err != nil {
			t.Fatalf("count failed: %v", err)
		}
		if atomic.LoadInt64(&ll.traceCount) != 1 {
			t.Fatalf("expected legacy logger to receive Trace call, got %d", atomic.LoadInt64(&ll.traceCount))
		}
	})

	t.Run("Callback enabling logger mid-Execute still passes valid begin time", func(t *testing.T) {
		silentLogger := &customEnablerLogger{enabled: false}
		enabledLogger := &customEnablerLogger{enabled: true}
		db := openHotPathDB(t, &gorm.Config{Logger: silentLogger})

		if err := db.Callback().Query().Before("gorm:query").Register("test:enable_logger", func(tx *gorm.DB) {
			tx.Logger = enabledLogger
		}); err != nil {
			t.Fatalf("register callback failed: %v", err)
		}

		var users []hotPathUser
		if err := db.Find(&users).Error; err != nil {
			t.Fatalf("find failed: %v", err)
		}
		if atomic.LoadInt64(&enabledLogger.traceCount) != 1 {
			t.Fatalf("expected 1 Trace call, got %d", atomic.LoadInt64(&enabledLogger.traceCount))
		}
		if enabledLogger.lastBegin.IsZero() {
			t.Fatalf("expected non-zero begin time even when logger enabled mid-Execute")
		}
	})
}

func TestDefaultContextTimeoutCleanup(t *testing.T) {
	t.Run("Cancels derived timeout context and restores original context after Execute", func(t *testing.T) {
		ll := &legacyLogger{}
		db := openHotPathDB(t, &gorm.Config{
			Logger:                ll,
			DefaultContextTimeout: time.Hour,
		})

		var capturedCtx context.Context
		if err := db.Callback().Query().Before("gorm:query").Register("test:capture_ctx", func(tx *gorm.DB) {
			capturedCtx = tx.Statement.Context
			if _, ok := capturedCtx.Deadline(); !ok {
				t.Errorf("expected context deadline to be set during query")
			}
			if capturedCtx.Err() != nil {
				t.Errorf("expected context to be active during query, got %v", capturedCtx.Err())
			}
		}); err != nil {
			t.Fatalf("register callback failed: %v", err)
		}

		u := hotPathUser{Name: "timeout-cleanup"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatalf("create failed: %v", err)
		}

		var got hotPathUser
		tx := db.Where("id = ?", u.ID).First(&got)
		if tx.Error != nil {
			t.Fatalf("first failed: %v", tx.Error)
		}
		if capturedCtx == nil {
			t.Fatalf("expected callback to capture query context")
		}
		if !errors.Is(capturedCtx.Err(), context.Canceled) {
			t.Fatalf("expected derived timeout context to be canceled after Execute, got %v", capturedCtx.Err())
		}
		if ll.lastCtxErr != nil {
			t.Fatalf("expected context to still be active during Logger.Trace, got %v", ll.lastCtxErr)
		}
		if tx.Statement.Context.Err() != nil {
			t.Fatalf("expected original context to be restored on Statement, got %v", tx.Statement.Context.Err())
		}

		// Reusing tx (clone == 0) should still succeed without inheriting a canceled context.
		var got2 hotPathUser
		if err := tx.First(&got2).Error; err != nil {
			t.Fatalf("reused tx query failed: %v", err)
		}
		if got2.ID != u.ID {
			t.Fatalf("expected reused tx to find id %d, got %d", u.ID, got2.ID)
		}
	})

	t.Run("Scan cleans up derived timeout context", func(t *testing.T) {
		db := openHotPathDB(t, &gorm.Config{
			Logger:                logger.Discard,
			DefaultContextTimeout: time.Hour,
		})

		u := hotPathUser{Name: "scan-timeout"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatalf("create failed: %v", err)
		}

		var capturedCtx context.Context
		if err := db.Callback().Row().Before("gorm:row").Register("test:capture_row_ctx", func(tx *gorm.DB) {
			capturedCtx = tx.Statement.Context
		}); err != nil {
			t.Fatalf("register callback failed: %v", err)
		}

		var name string
		if err := db.Model(&hotPathUser{}).Select("name").Where("id = ?", u.ID).Scan(&name).Error; err != nil {
			t.Fatalf("scan failed: %v", err)
		}
		if name != "scan-timeout" {
			t.Fatalf("expected %q, got %q", "scan-timeout", name)
		}
		if capturedCtx == nil {
			t.Fatalf("expected row callback to capture context")
		}
		if !errors.Is(capturedCtx.Err(), context.Canceled) {
			t.Fatalf("expected Scan to cancel its derived timeout context, got %v", capturedCtx.Err())
		}
	})

	t.Run("Row and Rows remain readable with DefaultContextTimeout", func(t *testing.T) {
		db := openHotPathDB(t, &gorm.Config{
			Logger:                logger.Discard,
			DefaultContextTimeout: time.Hour,
		})

		u := hotPathUser{Name: "rows-timeout"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatalf("create failed: %v", err)
		}

		var name string
		if err := db.Model(&hotPathUser{}).Select("name").Where("id = ?", u.ID).Row().Scan(&name); err != nil {
			t.Fatalf("Row().Scan() failed: %v", err)
		}
		if name != "rows-timeout" {
			t.Fatalf("expected %q, got %q", "rows-timeout", name)
		}

		rows, err := db.Model(&hotPathUser{}).Select("name").Where("id = ?", u.ID).Rows()
		if err != nil {
			t.Fatalf("Rows() failed: %v", err)
		}
		defer rows.Close()

		if !rows.Next() {
			t.Fatalf("expected at least one row, err=%v", rows.Err())
		}
		var rowName string
		if err := rows.Scan(&rowName); err != nil {
			t.Fatalf("rows.Scan() failed: %v", err)
		}
		if rowName != "rows-timeout" {
			t.Fatalf("expected %q, got %q", "rows-timeout", rowName)
		}
	})

	t.Run("Caller context with existing deadline is not canceled", func(t *testing.T) {
		db := openHotPathDB(t, &gorm.Config{
			Logger:                logger.Discard,
			DefaultContextTimeout: time.Hour,
		})

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		var count int64
		if err := db.WithContext(ctx).Model(&hotPathUser{}).Count(&count).Error; err != nil {
			t.Fatalf("count failed: %v", err)
		}
		if ctx.Err() != nil {
			t.Fatalf("caller context should not be canceled by Execute, got %v", ctx.Err())
		}
	})
}

func BenchmarkExecuteSilentLogger(b *testing.B) {
	db := openHotPathDB(b, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	u := hotPathUser{Name: "bench"}
	if err := db.Create(&u).Error; err != nil {
		b.Fatalf("create failed: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var dst hotPathUser
		if err := db.First(&dst, u.ID).Error; err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkExecuteDryRunSilentLogger(b *testing.B) {
	db := openHotPathDB(b, &gorm.Config{
		DryRun: true,
		Logger: logger.Default.LogMode(logger.Silent),
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var dst hotPathUser
		if err := db.Where("id = ?", 1).First(&dst).Error; err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkExecuteDryRunWarnLogger(b *testing.B) {
	db := openHotPathDB(b, &gorm.Config{
		DryRun: true,
		Logger: logger.Default.LogMode(logger.Warn),
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var dst hotPathUser
		if err := db.Where("id = ?", 1).First(&dst).Error; err != nil {
			b.Fatal(err)
		}
	}
}
