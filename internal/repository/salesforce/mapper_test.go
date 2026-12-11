package salesforce

import (
	"testing"

	"github.com/jery/cils/internal/domain/canonical"
)

// TestMapDealStage covers lossy collapse, renamed won stage and unknown stage.
func TestMapDealStage(t *testing.T) {
	testCases := []struct {
		name            string
		metadata        StageMetadata
		expectedStage   canonical.DealStage
		expectedOutcome canonical.DealOutcome
		expectedKnown   bool
	}{
		{"standard closed won", StageMetadata{"Closed Won", true, true}, canonical.DealClosedWon, canonical.OutcomeWon, true},
		{"standard closed lost", StageMetadata{"Closed Lost", true, false}, canonical.DealClosedLost, canonical.OutcomeLost, true},
		{"lossy: Needs Analysis collapses to qualification", StageMetadata{"Needs Analysis", false, false}, canonical.DealQualification, canonical.OutcomeOpen, true},
		{"renamed won stage still wins (EC-49)", StageMetadata{"Signed", true, true}, canonical.DealClosedWon, canonical.OutcomeWon, false},
		{"custom lost stage still loses", StageMetadata{"No Budget", true, false}, canonical.DealClosedLost, canonical.OutcomeLost, false},
		{"unknown open stage is unclassified (EC-48)", StageMetadata{"Verbal Commitment", false, false}, canonical.DealUnclassified, canonical.OutcomeOpen, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			stage, outcome, known := MapDealStage(testCase.metadata)
			if stage != testCase.expectedStage || outcome != testCase.expectedOutcome || known != testCase.expectedKnown {
				t.Fatalf("expected (%q, %q, %v), got (%q, %q, %v)", testCase.expectedStage, testCase.expectedOutcome, testCase.expectedKnown, stage, outcome, known)
			}
		})
	}
}
