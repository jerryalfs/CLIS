package eventlog

import (
	"context"

	"github.com/jery/cils/internal/domain/canonical"
)

// Publish logs one event. Delivery is at-least-once: the outbox may call this again for the same
// event after a crash, so consumers de-duplicate by event_id and sequence (DESIGN 4).
func (publisher *Publisher) Publish(ctx context.Context, event canonical.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	publisher.mutex.Lock()
	publisher.published = append(publisher.published, event)
	publisher.mutex.Unlock()
	publisher.logger.InfoContext(ctx, "event published", "event_type", event.EventType, "event_id", event.EventID,
		"subject", event.Subject.ID, "sequence", event.Sequence, "correlation_id", event.CorrelationID)
	return nil
}

// Published returns a copy of every event published so far (tests and dev console).
func (publisher *Publisher) Published() []canonical.Event {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	return append([]canonical.Event(nil), publisher.published...)
}
