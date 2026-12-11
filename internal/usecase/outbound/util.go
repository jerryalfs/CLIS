package outbound

import (
	"context"
	"fmt"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// writeLifecycle pushes an organization's lifecycle stage to the marketing system.
//
// It writes the organization's CURRENT stage, not the stage captured when the item was queued:
// several queued writes all converge on the latest truth, and an old item can never roll the tool
// back. The write is idempotent, so retries and duplicates are harmless.
func (dispatcher *Usecase) writeLifecycle(ctx context.Context, item domain.OutboxItem) error {
	state, err := dispatcher.store.GetOrganization(ctx, item.CanonicalID)
	if err != nil {
		return dispatcher.fail(ctx, item, err)
	}
	resolution, err := dispatcher.identity.ResolveMarketingOrganization(ctx, state.Organization, item.CorrelationID)
	if err != nil {
		return dispatcher.fail(ctx, item, err)
	}
	if !resolution.Usable() {
		return dispatcher.parkForReview(ctx, item, state.Organization, resolution)
	}
	stage := state.Organization.Lifecycle.Stage
	if err := dispatcher.marketing.SetLifecycleStage(ctx, resolution.Ref, stage); err != nil {
		return dispatcher.fail(ctx, item, err)
	}
	recordCtx, cancel := detached(ctx)
	defer cancel()
	return dispatcher.store.WithinTx(recordCtx, func(ctx context.Context, tx domain.SyncTx) error {
		fieldState, _, err := tx.GetFieldState(ctx, item.CanonicalID, domain.FieldLifecycleStage, resolution.Ref.System)
		if err != nil {
			return err
		}
		fieldState.EntityID, fieldState.Field, fieldState.System = item.CanonicalID, domain.FieldLifecycleStage, resolution.Ref.System
		fieldState.LastWrittenValue = string(stage)
		if err := tx.SaveFieldState(ctx, fieldState); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: item.CanonicalID, Action: domain.AuditWritten, Field: domain.FieldLifecycleStage,
			After: string(stage), System: resolution.Ref.System, Result: "done", CorrelationID: item.CorrelationID,
			Detail: fmt.Sprintf("attempt %d, %s %s (%s)", item.Attempts, resolution.Ref.ObjectType, resolution.Ref.ExternalID, resolution.Outcome)}); err != nil {
			return err
		}
		return tx.CompleteOutbox(ctx, domain.OutboxCompletion{ID: item.ID, Status: domain.OutboxDone})
	})
}

// publishEvent hands one event to the publisher. Delivery is at-least-once by design.
func (dispatcher *Usecase) publishEvent(ctx context.Context, item domain.OutboxItem) error {
	if item.Event == nil {
		return dispatcher.record(ctx, item, domain.OutboxStep{Status: domain.OutboxDead, Action: domain.AuditDeadLettered, Detail: "event item without event"})
	}
	if err := dispatcher.publisher.Publish(ctx, *item.Event); err != nil {
		return dispatcher.fail(ctx, item, err)
	}
	return dispatcher.record(ctx, item, domain.OutboxStep{Status: domain.OutboxDone, Action: domain.AuditEventPublished, Detail: item.Event.EventType})
}

// fail asks the domain what a failed attempt means, then records it.
func (dispatcher *Usecase) fail(ctx context.Context, item domain.OutboxItem, cause error) error {
	return dispatcher.record(ctx, item, item.NextStep(cause, dispatcher.policy, dispatcher.jitter, dispatcher.clock.Now()))
}

// parkForReview opens a review case instead of guessing (EC-24, EC-26, EC-33).
func (dispatcher *Usecase) parkForReview(ctx context.Context, item domain.OutboxItem, organization canonical.Organization, resolution domain.MatchResolution) error {
	recordCtx, cancel := detached(ctx)
	defer cancel()
	detail := fmt.Sprintf("%s: %d candidate records for domain %q", resolution.Outcome, resolution.Candidates, organization.PrimaryDomain)
	return dispatcher.store.WithinTx(recordCtx, func(ctx context.Context, tx domain.SyncTx) error {
		if err := tx.OpenReview(ctx, domain.ReviewCase{CanonicalID: organization.ID, Kind: string(resolution.Outcome), Detail: detail}); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: organization.ID, Action: domain.AuditNeedsReview, System: item.TargetSystem,
			Result: "needs_review", CorrelationID: item.CorrelationID, Detail: detail}); err != nil {
			return err
		}
		return tx.CompleteOutbox(ctx, domain.OutboxCompletion{ID: item.ID, Status: domain.OutboxNeedsReview, LastError: detail})
	})
}

// record writes how an item ended: audit line plus outbox status, in one transaction.
func (dispatcher *Usecase) record(ctx context.Context, item domain.OutboxItem, step domain.OutboxStep) error {
	recordCtx, cancel := detached(ctx)
	defer cancel()
	return dispatcher.store.WithinTx(recordCtx, func(ctx context.Context, tx domain.SyncTx) error {
		if err := tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: item.CanonicalID, Action: step.Action, System: item.TargetSystem,
			Result: string(step.Status), CorrelationID: item.CorrelationID, Detail: step.Detail}); err != nil {
			return err
		}
		lastError := ""
		if step.Status != domain.OutboxDone {
			lastError = step.Detail
		}
		return tx.CompleteOutbox(ctx, domain.OutboxCompletion{ID: item.ID, Status: step.Status, NextAttemptAt: step.NextAttemptAt, LastError: lastError})
	})
}

// detached returns a context that keeps the caller's values (trace ids) but not its deadline or
// cancellation, bounded by recordTimeout. Reason: when a vendor call fails because the job
// deadline expired, we still must record WHY, or the item would sit "processing" until its lease
// ends with no explanation in its history.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
}
