// Package inbound applies stored vendor changes to canonical state. It only orchestrates: for
// each inbox item, inside ONE transaction, it loads what it needs, asks the domain rules what to
// do, and saves state, audit, outbox items and the inbox status. Either all of that commits or
// none of it, which is what makes "no silent loss" and "no double apply" hold together.
package inbound

import (
	"time"

	"github.com/jery/cils/internal/domain"
)

// Usecase processes the inbox. It implements domain.InboundUsecase.
type Usecase struct {
	store       domain.SyncStore
	clock       domain.Clock
	inboxLease  time.Duration
	maxAttempts int
	// targets are the systems that receive lifecycle writes (HubSpot today; billing later).
	targets []domain.SystemName
}

// New builds the processor. inboxLease and maxAttempts come from config (worker.inbox_lease,
// retry.max_attempts).
func New(store domain.SyncStore, clock domain.Clock, inboxLease time.Duration, maxAttempts int, targets []domain.SystemName) *Usecase {
	return &Usecase{store: store, clock: clock, inboxLease: inboxLease, maxAttempts: maxAttempts, targets: targets}
}
