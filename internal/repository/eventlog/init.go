// Package eventlog implements domain.EventPublisher by writing events to the structured log and
// keeping them in memory. It stands in for the event bus (Kafka in production).
package eventlog

import (
	"log/slog"
	"sync"

	"github.com/jery/cils/internal/domain/canonical"
)

// Publisher logs and remembers published events.
type Publisher struct {
	logger    *slog.Logger
	mutex     sync.Mutex
	published []canonical.Event
}

// New builds a publisher that logs through logger.
func New(logger *slog.Logger) *Publisher {
	return &Publisher{logger: logger}
}
