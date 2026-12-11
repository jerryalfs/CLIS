package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

// countingInbound reports work for the first n calls and checks each call has a deadline.
type countingInbound struct {
	remaining   atomic.Int32
	calls       atomic.Int32
	noDeadline  atomic.Bool
	failOnFirst bool
}

func (fake *countingInbound) ProcessNext(ctx context.Context) (bool, error) {
	call := fake.calls.Add(1)
	if _, ok := ctx.Deadline(); !ok {
		fake.noDeadline.Store(true)
	}
	if fake.failOnFirst && call == 1 {
		return true, errors.New("transient")
	}
	return fake.remaining.Add(-1) >= 0, nil
}

type countingOutbound struct{ calls atomic.Int32 }

func (fake *countingOutbound) DispatchBatch(ctx context.Context) (int, error) {
	fake.calls.Add(1)
	return 0, nil
}

// TestRun: the worker drains, keeps going after an error, gives each job a deadline, and stops
// when the process context is cancelled.
func TestRun(t *testing.T) {
	testCases := []struct {
		name         string
		items        int32
		failOnFirst  bool
		minimumCalls int32
	}{
		{"drains all items", 3, false, 4},
		{"keeps going after an error", 2, true, 3},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			inbound := &countingInbound{failOnFirst: testCase.failOnFirst}
			inbound.remaining.Store(testCase.items)
			outbound := &countingOutbound{}
			worker := New(inbound, outbound, 10*time.Millisecond, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
			ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
			defer cancel()
			worker.Run(ctx)
			if inbound.calls.Load() < testCase.minimumCalls || outbound.calls.Load() == 0 {
				t.Fatalf("inbound calls %d, outbound calls %d", inbound.calls.Load(), outbound.calls.Load())
			}
			if inbound.noDeadline.Load() {
				t.Fatal("a job ran without a deadline")
			}
		})
	}
}
