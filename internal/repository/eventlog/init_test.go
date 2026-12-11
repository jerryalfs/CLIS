package eventlog

import (
	"io"
	"log/slog"
	"testing"
)

// TestNewStartsEmpty: nothing is published before the first call.
func TestNewStartsEmpty(t *testing.T) {
	if len(New(slog.New(slog.NewTextHandler(io.Discard, nil))).Published()) != 0 {
		t.Fatal("new publisher must be empty")
	}
}
