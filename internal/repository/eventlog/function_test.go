package eventlog

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jery/cils/internal/domain/canonical"
)

// TestPublish keeps events and refuses an expired context.
func TestPublish(t *testing.T) {
	publisher := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := publisher.Publish(context.Background(), canonical.Event{EventID: "evt_1"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := publisher.Publish(ctx, canonical.Event{EventID: "evt_2"}); err == nil {
		t.Fatal("expired context must fail")
	}
	if events := publisher.Published(); len(events) != 1 || events[0].EventID != "evt_1" {
		t.Fatalf("unexpected events %+v", events)
	}
}
