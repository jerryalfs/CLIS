package domain

import "github.com/jery/cils/internal/domain/canonical"

// RuleMarketingGuard is LC-GUARD-01: HubSpot may set lifecycle only up to marketing_qualified.
const RuleMarketingGuard = "LC-GUARD-01"

// FieldLifecycleStage is the field name used in field state, audit and explain.
const FieldLifecycleStage = "lifecycle_stage"

// FieldState tracks one field in one system: what CILS last saw there (stale detection) and
// what CILS last wrote there (echo detection), plus how often a non-owner edit was reverted.
type FieldState struct {
	EntityID         string
	Field            string
	System           SystemName
	LastSeenVersion  int64
	LastSeenValue    string
	LastWrittenValue string
	ConflictCount    int
}

// OwnershipDecision is the outcome of the conflict rule for one field change.
type OwnershipDecision string

const (
	DecisionAccept   OwnershipDecision = "accept"
	DecisionStale    OwnershipDecision = "stale"
	DecisionEcho     OwnershipDecision = "echo"
	DecisionNoChange OwnershipDecision = "no_change"
	DecisionConflict OwnershipDecision = "conflict"
)

// JudgeMarketingLifecycle applies the conflict rule (DESIGN 2) to a lifecycle value reported by
// the marketing system, in this order:
//
//  1. stale     the source version is not newer than one already seen (replay, out of order)
//  2. echo      the value is what CILS itself last wrote there (our own write coming back)
//  3. no_change the value already equals the canonical stage
//  4. accept    a marketing-owned stage (up to marketing_qualified, or "other")
//  5. conflict  anything higher: only Salesforce deals may set those (LC-GUARD-01)
//
// Echo is checked before no_change so the audit trail names our own writes. Pure: no I/O.
func (state FieldState) JudgeMarketingLifecycle(incoming canonical.LifecycleStage, sourceVersion int64, canonicalStage canonical.LifecycleStage) OwnershipDecision {
	switch {
	case sourceVersion <= state.LastSeenVersion:
		return DecisionStale
	case state.LastWrittenValue != "" && string(incoming) == state.LastWrittenValue:
		return DecisionEcho
	case incoming == canonicalStage:
		return DecisionNoChange
	case incoming == canonical.StageOther,
		incoming.Rank() > 0 && incoming.Rank() <= canonical.StageMarketingQualified.Rank():
		return DecisionAccept
	default:
		return DecisionConflict
	}
}

// Observe records what the tool reported, so the next older report is recognized as stale.
func (state *FieldState) Observe(value string, sourceVersion int64) {
	state.LastSeenValue, state.LastSeenVersion = value, sourceVersion
}
