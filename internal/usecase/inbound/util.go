package inbound

import (
	"context"
	"fmt"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// applyDeal handles a Salesforce deal change (the Closed-won flow, docs/reference.md, F1):
//
//  1. find the organization through the deal's account link; an unknown account goes to review
//  2. lock the organization so its changes apply one at a time
//  3. find or mint the canonical deal id
//  4. drop the change if its source version is not newer (replay or out of order)
//  5. save the deal, then let the domain re-derive the lifecycle and queue the follow-up work
//  6. if the deal moved from another organization (EC-63), re-derive that one too
func (processor *Usecase) applyDeal(ctx context.Context, tx domain.SyncTx, item domain.InboxItem) error {
	change := item.Change
	organizationID, found, err := tx.LookupLink(ctx, change.OrganizationRef)
	if err != nil {
		return err
	}
	if !found {
		reviewCase := domain.ReviewCase{Kind: "unknown_organization",
			Detail: fmt.Sprintf("%s %s %s won't sync until linked", change.OrganizationRef.System, change.OrganizationRef.ObjectType, change.OrganizationRef.ExternalID)}
		if err := tx.OpenReview(ctx, reviewCase); err != nil {
			return err
		}
		return tx.FinishInbox(ctx, item.ID, domain.InboxNeedsReview, detailUnknownParent)
	}
	state, err := tx.LockOrganization(ctx, organizationID)
	if err != nil {
		return err
	}
	dealID, err := processor.dealIDFor(ctx, tx, change.Source)
	if err != nil {
		return err
	}
	existing, exists, err := tx.GetDeal(ctx, dealID)
	if err != nil {
		return err
	}
	if exists && change.SourceVersion <= existing.SourceVersion {
		if err := tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: organizationID, Action: domain.AuditSkippedStale, Field: "deal.outcome",
			System: change.Source.System, Result: "skipped", CorrelationID: item.CorrelationID(),
			Detail: fmt.Sprintf("deal %s version %d is not newer than %d", dealID, change.SourceVersion, existing.SourceVersion)}); err != nil {
			return err
		}
		return tx.FinishInbox(ctx, item.ID, domain.InboxSkipped, detailStale)
	}

	now := processor.clock.Now()
	deal := *change.Deal
	deal.ID, deal.OrganizationID, deal.Version, deal.UpdatedAt = dealID, organizationID, existing.Deal.Version+1, now
	if err := tx.SaveDeal(ctx, domain.DealState{Deal: deal, SourceVersion: change.SourceVersion}); err != nil {
		return err
	}
	if err := tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: organizationID, Action: domain.AuditDealChanged, Field: "deal.outcome",
		Before: string(existing.Deal.Outcome), After: string(deal.Outcome), System: change.Source.System, Result: "applied",
		CorrelationID: item.CorrelationID(), Detail: fmt.Sprintf("deal %s stage %s", dealID, deal.Stage)}); err != nil {
		return err
	}
	if deal.Outcome == canonical.OutcomeWon && existing.Deal.Outcome != canonical.OutcomeWon {
		event := domain.DealWonEvent(deal, item.CorrelationID(), now)
		if _, err := tx.EnqueueOutbox(ctx, eventItem(event)); err != nil {
			return err
		}
	}
	if err := processor.rederive(ctx, tx, item, &state, dealID); err != nil {
		return err
	}
	// Re-parenting can deadlock with a worker locking the same two organizations in the opposite
	// order; Postgres then aborts one transaction, which is retried after its lease.
	if exists && existing.Deal.OrganizationID != "" && existing.Deal.OrganizationID != organizationID {
		previousState, err := tx.LockOrganization(ctx, existing.Deal.OrganizationID)
		if err != nil {
			return err
		}
		if err := processor.rederive(ctx, tx, item, &previousState, dealID); err != nil {
			return err
		}
	}
	return tx.FinishInbox(ctx, item.ID, domain.InboxApplied, "")
}

// applyMarketingLifecycle handles a lifecycle value reported by HubSpot. The domain decides
// (stale, echo, no change, accept, conflict); this function records the decision and, whenever
// HubSpot now disagrees with the canonical stage, queues a corrective write so the tools converge.
func (processor *Usecase) applyMarketingLifecycle(ctx context.Context, tx domain.SyncTx, item domain.InboxItem) error {
	change := item.Change
	organizationID, found, err := tx.LookupLink(ctx, change.Source)
	if err != nil {
		return err
	}
	if !found {
		return tx.FinishInbox(ctx, item.ID, domain.InboxSkipped, detailNotLinked)
	}
	if change.UnknownValue != "" {
		if err := tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: organizationID, Action: domain.AuditUnknownValue, Field: domain.FieldLifecycleStage,
			After: change.UnknownValue, System: change.Source.System, Result: "skipped", CorrelationID: item.CorrelationID(),
			Detail: "no canonical mapping; lifecycle unchanged, mapping request needed"}); err != nil {
			return err
		}
		return tx.FinishInbox(ctx, item.ID, domain.InboxSkipped, "unknown vendor value "+change.UnknownValue)
	}
	state, err := tx.LockOrganization(ctx, organizationID)
	if err != nil {
		return err
	}
	fieldState, _, err := tx.GetFieldState(ctx, organizationID, domain.FieldLifecycleStage, change.Source.System)
	if err != nil {
		return err
	}
	fieldState.EntityID, fieldState.Field, fieldState.System = organizationID, domain.FieldLifecycleStage, change.Source.System

	decision := fieldState.JudgeMarketingLifecycle(change.LifecycleStage, change.SourceVersion, state.Organization.Lifecycle.Stage)
	audit := domain.AuditEntry{CanonicalID: organizationID, Field: domain.FieldLifecycleStage, Before: string(state.Organization.Lifecycle.Stage),
		After: string(change.LifecycleStage), System: change.Source.System, CorrelationID: item.CorrelationID()}
	audit.Action, audit.Result, audit.RuleID = auditFor(decision)
	if decision == domain.DecisionConflict {
		audit.Detail = "HubSpot may set lifecycle only up to marketing_qualified; the canonical stage is re-asserted"
		fieldState.ConflictCount++
	}
	if err := tx.AppendAudit(ctx, audit); err != nil {
		return err
	}
	if decision == domain.DecisionStale {
		return tx.FinishInbox(ctx, item.ID, domain.InboxSkipped, detailStale)
	}
	fieldState.Observe(string(change.LifecycleStage), change.SourceVersion)
	if decision == domain.DecisionAccept {
		state.MarketingStage = change.LifecycleStage
		if err := processor.rederive(ctx, tx, item, &state, "marketing:"+change.Source.ExternalID); err != nil {
			return err
		}
	}
	if err := tx.SaveFieldState(ctx, fieldState); err != nil {
		return err
	}
	if state.Organization.Lifecycle.Stage != change.LifecycleStage && decision != domain.DecisionEcho {
		reassert := domain.OutboxItem{Kind: domain.OutboxSetLifecycle, CanonicalID: organizationID, TargetSystem: change.Source.System,
			Stage: state.Organization.Lifecycle.Stage, Lane: domain.LaneLifecycle, CorrelationID: item.CorrelationID(),
			IdempotencyKey: domain.ReassertKey(organizationID, change.Source.System, change.SourceVersion)}
		if _, err := tx.EnqueueOutbox(ctx, reassert); err != nil {
			return err
		}
	}
	status := domain.InboxApplied
	if decision == domain.DecisionEcho || decision == domain.DecisionNoChange {
		status = domain.InboxSkipped
	}
	return tx.FinishInbox(ctx, item.ID, status, string(decision))
}

// rederive asks the domain for the organization's stage (LC-ORG-01). If it changed, it saves the
// organization, audits it, and queues one lifecycle write per target system plus a
// CustomerLifecycleChanged event, all in the caller's transaction.
func (processor *Usecase) rederive(ctx context.Context, tx domain.SyncTx, item domain.InboxItem, state *domain.OrganizationState, evidence string) error {
	outcomes, err := tx.DealOutcomes(ctx, state.Organization.ID)
	if err != nil {
		return err
	}
	decision := state.DeriveStage(outcomes)
	now := processor.clock.Now()
	previous, changed := state.ApplyLifecycle(decision, evidence, now)
	organization := state.Organization
	if !changed {
		return tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: organization.ID, Action: domain.AuditLifecycleSame, Field: domain.FieldLifecycleStage,
			Before: string(previous), After: string(previous), RuleID: decision.RuleID, Result: "unchanged", CorrelationID: item.CorrelationID()})
	}
	if err := tx.SaveOrganization(ctx, *state); err != nil {
		return err
	}
	if err := tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: organization.ID, Action: domain.AuditLifecycleChanged, Field: domain.FieldLifecycleStage,
		Before: string(previous), After: string(decision.Stage), RuleID: decision.RuleID, Result: "applied", CorrelationID: item.CorrelationID(),
		Detail: fmt.Sprintf("reason %s, evidence %s", decision.Reason, evidence)}); err != nil {
		return err
	}
	for _, target := range processor.targets {
		write := domain.OutboxItem{Kind: domain.OutboxSetLifecycle, CanonicalID: organization.ID, TargetSystem: target, Stage: decision.Stage,
			Lane: domain.LaneLifecycle, CorrelationID: item.CorrelationID(), IdempotencyKey: domain.LifecycleWriteKey(organization.ID, target, organization.Version)}
		if _, err := tx.EnqueueOutbox(ctx, write); err != nil {
			return err
		}
	}
	_, err = tx.EnqueueOutbox(ctx, eventItem(state.LifecycleChangedEvent(previous, item.CorrelationID(), now)))
	return err
}

// dealIDFor returns the canonical deal id linked to a vendor deal, minting and linking a new one
// on first sight.
func (processor *Usecase) dealIDFor(ctx context.Context, tx domain.SyncTx, source domain.RecordRef) (string, error) {
	dealID, found, err := tx.LookupLink(ctx, source)
	if err != nil || found {
		return dealID, err
	}
	dealID = canonical.NewID("deal")
	return dealID, tx.SaveLink(ctx, dealID, source, "rule:first_seen")
}

// auditFor maps an ownership decision to its audit action, result and rule id.
func auditFor(decision domain.OwnershipDecision) (domain.AuditAction, string, string) {
	switch decision {
	case domain.DecisionStale:
		return domain.AuditSkippedStale, "skipped", ""
	case domain.DecisionEcho:
		return domain.AuditSkippedEcho, "skipped", ""
	case domain.DecisionNoChange:
		return domain.AuditSkippedNoChange, "skipped", ""
	case domain.DecisionAccept:
		return domain.AuditMarketingSignal, "applied", ""
	default:
		return domain.AuditConflict, "conflict", domain.RuleMarketingGuard
	}
}

// eventItem wraps an event as an outbox item keyed by subject and version.
func eventItem(event canonical.Event) domain.OutboxItem {
	return domain.OutboxItem{Kind: domain.OutboxPublishEvent, CanonicalID: event.Subject.ID, Event: &event, Lane: domain.LaneLifecycle,
		IdempotencyKey: domain.EventKey(event), CorrelationID: event.CorrelationID}
}
