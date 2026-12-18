package logger

import (
	"io"
	"log"
	"testing"
)

func TestLoggerTraceEnabled(t *testing.T) {
	check := func(name string, l Interface, want bool) {
		t.Helper()
		te, ok := l.(TraceEnabler)
		if !ok {
			t.Fatalf("%s does not implement TraceEnabler", name)
		}
		if got := te.TraceEnabled(); got != want {
			t.Errorf("%s: TraceEnabled() = %v, want %v", name, got, want)
		}
	}

	check("Discard", Discard, false)
	check("Default", Default, true)
	check("Default.LogMode(Silent)", Default.LogMode(Silent), false)
	check("Default.LogMode(Error)", Default.LogMode(Error), true)
	check("Default.LogMode(Warn)", Default.LogMode(Warn), true)
	check("Default.LogMode(Info)", Default.LogMode(Info), true)
	check("New(zero Config)", New(log.New(io.Discard, "", 0), Config{}), false)
	check("New(Silent)", New(log.New(io.Discard, "", 0), Config{LogLevel: Silent}), false)
	check("New(Error)", New(log.New(io.Discard, "", 0), Config{LogLevel: Error}), true)
	check("Recorder.New()", Recorder.New(), true)

	discardRecorder := &traceRecorder{Interface: Discard}
	check("traceRecorder(Discard)", discardRecorder, true)
}
