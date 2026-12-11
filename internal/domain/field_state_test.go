package domain

import (
	"testing"

	"github.com/jery/cils/internal/domain/canonical"
)

// TestJudgeMarketingLifecycle covers stale (EC-02, EC-03), echo (EC-04), owner-wins conflict
// (EC-38, EC-43) and accepted marketing signals.
func TestJudgeMarketingLifecycle(t *testing.T) {
	testCases := []struct {
		name           string
		state          FieldState
		incoming       canonical.LifecycleStage
		sourceVersion  int64
		canonicalStage canonical.LifecycleStage
		expected       OwnershipDecision
	}{
		{"older version is stale", FieldState{LastSeenVersion: 9}, canonical.StageLead, 5, canonical.StageLead, DecisionStale},
		{"same version replayed is stale", FieldState{LastSeenVersion: 9}, canonical.StageLead, 9, canonical.StageLead, DecisionStale},
		{"our own write coming back is echo", FieldState{LastWrittenValue: "customer"}, canonical.StageCustomer, 10, canonical.StageCustomer, DecisionEcho},
		{"equal to canonical is no change", FieldState{}, canonical.StageOpportunity, 10, canonical.StageOpportunity, DecisionNoChange},
		{"marketing qualified is marketing-owned", FieldState{}, canonical.StageMarketingQualified, 10, canonical.StageLead, DecisionAccept},
		{"other is marketing-owned", FieldState{}, canonical.StageOther, 10, canonical.StageLead, DecisionAccept},
		{"manual customer without won deal is conflict (EC-43)", FieldState{}, canonical.StageCustomer, 10, canonical.StageOpportunity, DecisionConflict},
		{"sales qualified from HubSpot is conflict", FieldState{}, canonical.StageSalesQualified, 10, canonical.StageLead, DecisionConflict},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if actual := testCase.state.JudgeMarketingLifecycle(testCase.incoming, testCase.sourceVersion, testCase.canonicalStage); actual != testCase.expected {
				t.Fatalf("expected %q, got %q", testCase.expected, actual)
			}
		})
	}
}

// TestObserve: after observing version 12, version 12 and below are stale.
func TestObserve(t *testing.T) {
	var state FieldState
	state.Observe("lead", 12)
	if state.LastSeenValue != "lead" || state.JudgeMarketingLifecycle(canonical.StageLead, 12, "") != DecisionStale {
		t.Fatalf("observe did not record: %+v", state)
	}
}
