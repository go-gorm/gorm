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

func TestSlogLoggerTraceEnabled(t *testing.T) {
	base := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))

	cases := []struct {
		name string
		l    Interface
		want bool
	}{
		{"zero", NewSlogLogger(base, Config{}), false},
		{"silent", NewSlogLogger(base, Config{LogLevel: Silent}), false},
		{"error", NewSlogLogger(base, Config{LogLevel: Error}), true},
		{"warn", NewSlogLogger(base, Config{LogLevel: Warn}), true},
		{"info", NewSlogLogger(base, Config{LogLevel: Info}), true},
		{"LogMode(Silent)", NewSlogLogger(base, Config{LogLevel: Info}).LogMode(Silent), false},
		{"LogMode(Info)", NewSlogLogger(base, Config{LogLevel: Silent}).LogMode(Info), true},
	}

	for _, tc := range cases {
		te, ok := tc.l.(TraceEnabler)
		if !ok {
			t.Fatalf("%s: does not implement TraceEnabler", tc.name)
		}
		if got := te.TraceEnabled(); got != tc.want {
			t.Errorf("%s: TraceEnabled() = %v, want %v", tc.name, got, tc.want)
		}
	}
}
