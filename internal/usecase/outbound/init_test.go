package outbound

import (
	"context"
	"github.com/jery/cils/internal/domain"
	"testing"
	"time"

	"github.com/jery/cils/internal/repository/memstore"
	"github.com/jery/cils/internal/usecase/usecasetest"
)

// TestEmptyOutbox: nothing due is not an error.
func TestEmptyOutbox(t *testing.T) {
	dispatcher := New(memstore.New(nil), nil, nil, nil, usecasetest.NewClock(), domain.RetryPolicy{}, nil, time.Minute, 10)
	if count, err := dispatcher.DispatchBatch(context.Background()); count != 0 || err != nil {
		t.Fatalf("expected idle, got %d %v", count, err)
	}
}
