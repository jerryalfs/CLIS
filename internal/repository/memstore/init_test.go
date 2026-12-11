package memstore

import (
	"context"
	"testing"
)

// TestNewIsEmpty: a fresh store has nothing queued.
func TestNewIsEmpty(t *testing.T) {
	health, err := New(nil).Health(context.Background())
	if err != nil || len(health.Inbox) != 0 || len(health.Outbox) != 0 || health.OpenReviews != 0 {
		t.Fatalf("unexpected health %+v %v", health, err)
	}
}
