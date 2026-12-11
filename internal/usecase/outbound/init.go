// Package outbound drains the outbox: lifecycle writes to the marketing system and event
// publication. It orchestrates; what a failure means (retry, pause, dead letter) is decided by
// the pure domain rule OutboxItem.NextStep, and every ending is written to the audit trail.
package outbound

import (
	"time"

	"github.com/jery/cils/internal/domain"
)

// Usecase dispatches outbox items. It implements domain.OutboundUsecase.
type Usecase struct {
	store       domain.SyncStore
	identity    domain.IdentityUsecase
	marketing   domain.MarketingSystem
	publisher   domain.EventPublisher
	clock       domain.Clock
	policy      domain.RetryPolicy
	jitter      func() float64
	outboxLease time.Duration
	batchSize   int
}

// New builds the dispatcher. policy, outboxLease and batchSize come from config; jitter returns a
// value in [0,1) (math/rand in production, a constant in tests).
func New(store domain.SyncStore, identity domain.IdentityUsecase, marketing domain.MarketingSystem, publisher domain.EventPublisher,
	clock domain.Clock, policy domain.RetryPolicy, jitter func() float64, outboxLease time.Duration, batchSize int) *Usecase {
	return &Usecase{store: store, identity: identity, marketing: marketing, publisher: publisher, clock: clock,
		policy: policy, jitter: jitter, outboxLease: outboxLease, batchSize: batchSize}
}
