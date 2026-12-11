package domain

import (
	"fmt"
	"time"

	"github.com/jery/cils/internal/domain/canonical"
)

// RuleOrganizationStage is LC-ORG-01, written to the audit trail with every derived stage.
const RuleOrganizationStage = "LC-ORG-01"

// OrganizationState is the canonical organization plus rule inputs that are not part of the
// published model (the highest stage Marketing has signalled).
type OrganizationState struct {
	Organization   canonical.Organization
	MarketingStage canonical.LifecycleStage
}

// LifecycleDecision is a derived stage plus why.
type LifecycleDecision struct {
	Stage  canonical.LifecycleStage
	Reason canonical.LifecycleReasonCode
	RuleID string
}

// DeriveStage applies LC-ORG-01 (DESIGN 2): the highest of
//
//	customer      if any deal is won
//	opportunity   if any deal is open
//	the stage Marketing signalled, otherwise
//
// Sales facts always beat marketing signals, so a won deal makes even an "other" organization a
// customer. Because the stage is recomputed from facts every time, it also goes down when the
// facts disappear (a won deal re-opened): that is LC-REGRESS-01. Pure: no I/O.
func (state OrganizationState) DeriveStage(dealOutcomes []canonical.DealOutcome) LifecycleDecision {
	hasOpenDeal, hasLostDeal := false, false
	for _, outcome := range dealOutcomes {
		switch outcome {
		case canonical.OutcomeWon:
			return LifecycleDecision{Stage: canonical.StageCustomer, Reason: canonical.ReasonDealWon, RuleID: RuleOrganizationStage}
		case canonical.OutcomeOpen:
			hasOpenDeal = true
		case canonical.OutcomeLost:
			hasLostDeal = true
		}
	}
	if hasOpenDeal {
		return LifecycleDecision{Stage: canonical.StageOpportunity, Reason: canonical.ReasonDealOpened, RuleID: RuleOrganizationStage}
	}
	reason := canonical.ReasonMarketingSignal
	if hasLostDeal {
		reason = canonical.ReasonDealsAllLost
	}
	return LifecycleDecision{Stage: state.MarketingStage, Reason: reason, RuleID: RuleOrganizationStage}
}

// ApplyLifecycle sets a derived stage. It returns the previous stage and whether anything
// changed; an unchanged or unspecified stage is a no-op, so applying the same decision twice
// is harmless. A change bumps the version, which every outbox key and event sequence uses.
func (state *OrganizationState) ApplyLifecycle(decision LifecycleDecision, evidence string, now time.Time) (canonical.LifecycleStage, bool) {
	organization := &state.Organization
	previous := organization.Lifecycle.Stage
	if decision.Stage == previous || decision.Stage == canonical.StageUnspecified {
		return previous, false
	}
	organization.Lifecycle = canonical.LifecycleState{Stage: decision.Stage, ChangedAt: now,
		Reason: canonical.LifecycleReason{Code: decision.Reason, RuleID: decision.RuleID, EvidenceRef: evidence}}
	organization.Version++
	organization.UpdatedAt = now
	return previous, true
}

// LifecycleChangedEvent builds the CustomerLifecycleChanged event for the current state.
// Sequence is the organization version, so consumers can drop anything they already processed.
func (state OrganizationState) LifecycleChangedEvent(previous canonical.LifecycleStage, correlationID string, now time.Time) canonical.Event {
	organization := state.Organization
	return newEvent(canonical.EventCustomerLifecycleChanged, "organization", organization.ID, organization.Version, correlationID, now,
		map[string]any{"previous_stage": previous, "new_stage": organization.Lifecycle.Stage, "reason": organization.Lifecycle.Reason})
}

// DealWonEvent builds the DealWon event for a deal that just became won.
func DealWonEvent(deal canonical.Deal, correlationID string, now time.Time) canonical.Event {
	return newEvent(canonical.EventDealWon, "deal", deal.ID, deal.Version, correlationID, now,
		map[string]any{"organization_id": deal.OrganizationID, "deal_stage": deal.Stage})
}

// Outbox idempotency keys. Each includes the version that produced the work, so reprocessing
// the same change can never queue the same write or event twice.

// LifecycleWriteKey identifies "write this organization's stage to target at this version".
func LifecycleWriteKey(organizationID string, target SystemName, version int64) string {
	return fmt.Sprintf("set_lifecycle:%s:%s:v%d", organizationID, target, version)
}

// ReassertKey identifies "correct target after its change at sourceVersion".
func ReassertKey(organizationID string, target SystemName, sourceVersion int64) string {
	return fmt.Sprintf("reassert:%s:%s:%d", organizationID, target, sourceVersion)
}

// EventKey identifies one event for one subject version.
func EventKey(event canonical.Event) string {
	return fmt.Sprintf("event:%s:%s:v%d", event.EventType, event.Subject.ID, event.Sequence)
}

// newEvent builds a canonical event envelope.
func newEvent(eventType, subjectType, subjectID string, sequence int64, correlationID string, now time.Time, data map[string]any) canonical.Event {
	return canonical.Event{EventID: canonical.NewID("evt"), EventType: eventType, SchemaVersion: canonical.SchemaVersion, OccurredAt: now,
		Subject: canonical.EventSubject{Type: subjectType, ID: subjectID}, Sequence: sequence, CorrelationID: correlationID, Data: data}
}
