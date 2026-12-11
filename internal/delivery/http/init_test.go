package http

import (
	"io"
	"log/slog"
	"testing"
	"time"
)

// TestNewKeepsTimeout: the request timeout from config is what every request gets.
func TestNewKeepsTimeout(t *testing.T) {
	delivery := New(&fakeIntake{}, fakeQuery{}, nil, 3*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if delivery.requestTimeout != 3*time.Second {
		t.Fatal("request timeout not kept")
	}
}
