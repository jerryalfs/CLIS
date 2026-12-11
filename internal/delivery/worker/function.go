package worker

import (
	"context"
	"sync"
)

// Run starts the inbox loop and the outbox loop and blocks until ctx is cancelled. Both loops
// stop at their next tick; in-flight work is cut by its own job deadline at worst, which is safe:
// unfinished items keep their lease and are picked up again.
func (worker *Worker) Run(ctx context.Context) {
	var waitGroup sync.WaitGroup
	for name, drain := range map[string]func(context.Context){"inbox": worker.drainInbox, "outbox": worker.drainOutbox} {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			worker.loop(ctx, name, drain)
		}()
	}
	waitGroup.Wait()
}

// drainInbox processes items one by one, each with its own deadline, until the inbox is empty.
func (worker *Worker) drainInbox(ctx context.Context) {
	for range maxItemsPerTick {
		jobCtx, cancel := context.WithTimeout(ctx, worker.jobTimeout)
		processed, err := worker.inbound.ProcessNext(jobCtx)
		cancel()
		if err != nil {
			worker.logger.ErrorContext(ctx, "inbox item failed; it will be retried after its lease", "error", err)
		}
		if !processed || ctx.Err() != nil {
			return
		}
	}
}

// drainOutbox dispatches batches, each with its own deadline, until nothing is due.
func (worker *Worker) drainOutbox(ctx context.Context) {
	for range maxItemsPerTick {
		jobCtx, cancel := context.WithTimeout(ctx, worker.jobTimeout)
		claimed, err := worker.outbound.DispatchBatch(jobCtx)
		cancel()
		if err != nil {
			worker.logger.ErrorContext(ctx, "outbox batch had errors", "error", err)
		}
		if claimed == 0 || ctx.Err() != nil {
			return
		}
	}
}
