package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/jery/cils/internal/domain/canonical"
)

// OutboxKind is the kind of pending work.
type OutboxKind string

const (
	OutboxSetLifecycle OutboxKind = "set_lifecycle"
	OutboxPublishEvent OutboxKind = "publish_event"
)

// OutboxStatus is where a pending write or event ended.
type OutboxStatus string

const (
	OutboxPending     OutboxStatus = "pending"
	OutboxProcessing  OutboxStatus = "processing"
	OutboxDone        OutboxStatus = "done"
	OutboxDead        OutboxStatus = "dead"
	OutboxNeedsReview OutboxStatus = "needs_review"
)

// Lanes order work so bulk jobs never delay a won deal (DESIGN 6).
const (
	LaneConsent   = 0
	LaneLifecycle = 1
	LaneProfile   = 2
	LaneBulk      = 3
)

// OutboxItem is one pending vendor write or event. IdempotencyKey is unique in the store.
type OutboxItem struct {
	ID             int64
	Kind           OutboxKind
	CanonicalID    string
	TargetSystem   SystemName
	Stage          canonical.LifecycleStage
	Event          *canonical.Event
	IdempotencyKey string
	Lane           int
	Status         OutboxStatus
	Attempts       int
	NextAttemptAt  time.Time
	LastError      string
	CorrelationID  string
}

// OutboxCompletion records how one claimed outbox item ended.
type OutboxCompletion struct {
	ID            int64
	Status        OutboxStatus
	NextAttemptAt time.Time
	LastError     string
}

// OutboxStep is what to do with an item after a failed attempt.
type OutboxStep struct {
	Status        OutboxStatus
	Action        AuditAction
	Detail        string
	NextAttemptAt time.Time
}

// NextStep decides what a failed attempt means (DESIGN 6). Pure: the caller records the step.
//
//	daily limit          pending, retry after MaxDelay, no attempt cap (it resets; giving up loses work)
//	permanent error      dead letter now: invalid data, auth, not found, duplicate identity
//	attempts exhausted   dead letter, alert-worthy
//	anything else        pending, retry after exponential backoff with full jitter
//
// Errors outside the canonical classes (a store error, say) count as temporary.
func (item OutboxItem) NextStep(cause error, policy RetryPolicy, jitter func() float64, now time.Time) OutboxStep {
	switch {
	case errors.Is(cause, ErrDailyLimit):
		return OutboxStep{Status: OutboxPending, Action: AuditPausedDailyLimit, Detail: cause.Error(), NextAttemptAt: now.Add(policy.MaxDelay)}
	case IsPermanent(cause) || policy.Exhausted(item.Attempts):
		return OutboxStep{Status: OutboxDead, Action: AuditDeadLettered, Detail: fmt.Sprintf("after %d attempts: %v", item.Attempts, cause)}
	default:
		wait := policy.Delay(item.Attempts, jitter)
		return OutboxStep{Status: OutboxPending, Action: AuditRetryScheduled, NextAttemptAt: now.Add(wait),
			Detail: fmt.Sprintf("attempt %d of %d failed (%v); next try in %v", item.Attempts, policy.MaxAttempts, cause, wait)}
	}
}
