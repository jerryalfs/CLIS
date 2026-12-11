package worker

import (
	"io"
	"log/slog"
	"testing"
	"time"
)

// TestNewKeepsTimeouts: job timeout and poll interval come from config.
func TestNewKeepsTimeouts(t *testing.T) {
	worker := New(nil, nil, time.Second, 6*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if worker.pollInterval != time.Second || worker.jobTimeout != 6*time.Second {
		t.Fatal("timeouts not kept")
	}
}
