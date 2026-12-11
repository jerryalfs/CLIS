package worker

import (
	"context"
	"time"
)

// loop runs drain immediately and then every pollInterval until ctx is cancelled.
func (worker *Worker) loop(ctx context.Context, name string, drain func(context.Context)) {
	ticker := time.NewTicker(worker.pollInterval)
	defer ticker.Stop()
	worker.logger.InfoContext(ctx, "worker loop started", "loop", name)
	for {
		drain(ctx)
		select {
		case <-ctx.Done():
			worker.logger.InfoContext(ctx, "worker loop stopped", "loop", name)
			return
		case <-ticker.C:
		}
	}
}
