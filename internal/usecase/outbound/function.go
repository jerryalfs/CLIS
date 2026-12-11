package outbound

import (
	"context"
	"errors"

	"github.com/jery/cils/internal/domain"
)

// DispatchBatch claims up to batchSize due items and dispatches each. It returns how many were
// claimed. One item's failure never stops the others; bookkeeping errors are joined and returned
// so the worker can log them (the affected items are retried when their lease expires).
func (dispatcher *Usecase) DispatchBatch(ctx context.Context) (int, error) {
	items, err := dispatcher.store.ClaimOutbox(ctx, dispatcher.outboxLease, dispatcher.batchSize)
	if err != nil {
		return 0, err
	}
	var bookkeepingErrors []error
	for _, item := range items {
		var err error
		switch item.Kind {
		case domain.OutboxSetLifecycle:
			err = dispatcher.writeLifecycle(ctx, item)
		case domain.OutboxPublishEvent:
			err = dispatcher.publishEvent(ctx, item)
		default:
			err = dispatcher.record(ctx, item, domain.OutboxStep{Status: domain.OutboxDead, Action: domain.AuditDeadLettered, Detail: "unknown outbox kind"})
		}
		bookkeepingErrors = append(bookkeepingErrors, err)
	}
	return len(items), errors.Join(bookkeepingErrors...)
}
