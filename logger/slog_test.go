//go:build go1.21

package logger

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestSlogLogger(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := slog.NewTextHandler(buf, &slog.HandlerOptions{AddSource: true})
	logger := NewSlogLogger(slog.New(handler), Config{LogLevel: Info})

	logger.Trace(context.Background(), time.Now(), func() (string, int64) {
		return "select count(*) from users", 0
	}, nil)

	if strings.Contains(buf.String(), "gorm/logger/slog.go") {
		t.Error("Found internal slog.go reference in caller frame. Expected only test file references.")
	}

	if !strings.Contains(buf.String(), "gorm/logger/slog_test.go") {
		t.Error("Missing expected test file reference. 'gorm/logger/slog_test.go' should appear in caller frames.")
	}
}

func TestSlogLoggerSlowQueryLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := NewSlogLogger(slog.New(slog.NewTextHandler(&buf, nil)), Config{
		LogLevel:      Error,
		SlowThreshold: time.Second,
	})
	begin := time.Now().Add(-2 * time.Second)
	query := func() (string, int64) { return "SELECT 1", 1 }

	logger.Trace(context.Background(), begin, query, nil)
	if buf.Len() != 0 {
		t.Errorf("unexpected slow query log at Error level: %s", buf.String())
	}

	buf.Reset()
	logger.LogMode(Warn).Trace(context.Background(), begin, query, nil)
	if !strings.Contains(buf.String(), "level=WARN") {
		t.Errorf("expected a slow query warning at Warn level, got %q", buf.String())
	}
}
