package inbound

import (
	"context"
	"testing"
	"time"

	"github.com/jery/cils/internal/repository/memstore"
	"github.com/jery/cils/internal/usecase/usecasetest"
)

// TestEmptyInbox: nothing to do is not an error.
func TestEmptyInbox(t *testing.T) {
	processor := New(memstore.New(nil), usecasetest.NewClock(), time.Minute, 3, nil)
	processed, err := processor.ProcessNext(context.Background())
	if processed || err != nil {
		t.Fatalf("expected idle, got %v %v", processed, err)
	}
}
