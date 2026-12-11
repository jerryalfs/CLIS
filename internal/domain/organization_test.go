package domain

import (
	"testing"
	"time"

	"github.com/jery/cils/internal/domain/canonical"
)

// TestDeriveStage covers LC-ORG-01 including EC-45 and regression (LC-REGRESS-01).
func TestDeriveStage(t *testing.T) {
	won, open, lost := canonical.OutcomeWon, canonical.OutcomeOpen, canonical.OutcomeLost
	testCases := []struct {
		name           string
		marketingStage canonical.LifecycleStage
		outcomes       []canonical.DealOutcome
		expectedStage  canonical.LifecycleStage
		expectedReason canonical.LifecycleReasonCode
	}{
		{"won lost and open together is customer (EC-45)", "", []canonical.DealOutcome{lost, open, won}, canonical.StageCustomer, canonical.ReasonDealWon},
		{"only open deal is opportunity", "", []canonical.DealOutcome{open}, canonical.StageOpportunity, canonical.ReasonDealOpened},
		{"won beats marketing other", canonical.StageOther, []canonical.DealOutcome{won}, canonical.StageCustomer, canonical.ReasonDealWon},
		{"all lost falls back to marketing stage (regression)", canonical.StageMarketingQualified, []canonical.DealOutcome{lost}, canonical.StageMarketingQualified, canonical.ReasonDealsAllLost},
		{"no deals uses marketing stage", canonical.StageLead, nil, canonical.StageLead, canonical.ReasonMarketingSignal},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			decision := OrganizationState{MarketingStage: testCase.marketingStage}.DeriveStage(testCase.outcomes)
			if decision.Stage != testCase.expectedStage || decision.Reason != testCase.expectedReason || decision.RuleID != RuleOrganizationStage {
				t.Fatalf("expected (%q, %q), got %+v", testCase.expectedStage, testCase.expectedReason, decision)
			}
		})
	}
}

// TestApplyLifecycle: a change bumps the version once; the same decision again is a no-op.
func TestApplyLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	testCases := []struct {
		name            string
		start           canonical.LifecycleStage
		decision        LifecycleDecision
		expectedChanged bool
		expectedVersion int64
	}{
		{"new stage applies", canonical.StageOpportunity, LifecycleDecision{Stage: canonical.StageCustomer, Reason: canonical.ReasonDealWon, RuleID: RuleOrganizationStage}, true, 2},
		{"same stage is a no-op", canonical.StageCustomer, LifecycleDecision{Stage: canonical.StageCustomer}, false, 1},
		{"unspecified stage never overwrites", canonical.StageLead, LifecycleDecision{}, false, 1},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			state := OrganizationState{Organization: canonical.Organization{ID: "org_a", Version: 1, Lifecycle: canonical.LifecycleState{Stage: testCase.start}}}
			previous, changed := state.ApplyLifecycle(testCase.decision, "deal_1", now)
			if changed != testCase.expectedChanged || previous != testCase.start || state.Organization.Version != testCase.expectedVersion {
				t.Fatalf("changed %v previous %q version %d", changed, previous, state.Organization.Version)
			}
			if changed && (state.Organization.Lifecycle.Reason.EvidenceRef != "deal_1" || !state.Organization.UpdatedAt.Equal(now)) {
				t.Fatalf("reason or time not recorded: %+v", state.Organization)
			}
		})
	}
}

// TestEventsAndKeys: events carry the version as sequence; keys differ per version.
func TestEventsAndKeys(t *testing.T) {
	state := OrganizationState{Organization: canonical.Organization{ID: "org_a", Version: 7, Lifecycle: canonical.LifecycleState{Stage: canonical.StageCustomer}}}
	event := state.LifecycleChangedEvent(canonical.StageOpportunity, "inbox:1", time.Now())
	if event.EventType != canonical.EventCustomerLifecycleChanged || event.Sequence != 7 || event.Subject.ID != "org_a" {
		t.Fatalf("unexpected event %+v", event)
	}
	if EventKey(event) != "event:CustomerLifecycleChanged:org_a:v7" || LifecycleWriteKey("org_a", SystemHubSpot, 7) == LifecycleWriteKey("org_a", SystemHubSpot, 8) {
		t.Fatal("keys must be stable per version and differ across versions")
	}
	won := DealWonEvent(canonical.Deal{ID: "deal_1", Version: 2, OrganizationID: "org_a"}, "inbox:1", time.Now())
	if won.EventType != canonical.EventDealWon || won.Sequence != 2 {
		t.Fatalf("unexpected deal event %+v", won)
	}
}
