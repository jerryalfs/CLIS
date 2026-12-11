package salesforce

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// TestDecodeChanges uses the recorded fixture and edge-case payloads.
func TestDecodeChanges(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "salesforce_opportunity_closed_won.json"))
	if err != nil {
		t.Fatal(err)
	}
	event := func(stage string) []byte {
		return []byte(`{"ChangeEventHeader":{"entityName":"Opportunity","changeType":"UPDATE","recordIds":["006A"],"commitNumber":7},"EventUuid":"u1","StageName":"` + stage + `","AccountId":"001A"}`)
	}
	testCases := []struct {
		name            string
		payload         []byte
		expectedCount   int
		expectedOutcome canonical.DealOutcome
		expectedStage   canonical.DealStage
		expectedErr     error
	}{
		{"fixture closed won", fixture, 1, canonical.OutcomeWon, canonical.DealClosedWon, nil},
		{"renamed won stage via flags (EC-49)", event("Signed"), 1, canonical.OutcomeWon, canonical.DealClosedWon, nil},
		{"label missing from cache stays open and unclassified (EC-48)", event("Verbal Commitment"), 1, canonical.OutcomeOpen, canonical.DealUnclassified, nil},
		{"gap event rejected (EC-10)", []byte(`{"ChangeEventHeader":{"entityName":"Opportunity","changeType":"GAP_UPDATE","recordIds":["006A"]},"EventUuid":"u2"}`), 0, "", "", domain.ErrInvalid},
		{"missing EventUuid rejected", []byte(`{"ChangeEventHeader":{"recordIds":["006A"]},"StageName":"Closed Won"}`), 0, "", "", domain.ErrInvalid},
		{"other object ignored", []byte(`{"ChangeEventHeader":{"entityName":"Account","changeType":"UPDATE","recordIds":["001A"]},"EventUuid":"u3"}`), 0, "", "", nil},
		{"malformed body", []byte(`{`), 0, "", "", domain.ErrInvalid},
	}
	adapter := New(DefaultStageMetadata())
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			changes, err := adapter.DecodeChanges(context.Background(), testCase.payload)
			if !errors.Is(err, testCase.expectedErr) || len(changes) != testCase.expectedCount {
				t.Fatalf("expected %d and %v, got %d and %v", testCase.expectedCount, testCase.expectedErr, len(changes), err)
			}
			if testCase.expectedCount == 1 {
				change := changes[0]
				if change.Deal.Outcome != testCase.expectedOutcome || change.Deal.Stage != testCase.expectedStage || change.OrganizationRef.System != domain.SystemSalesforce || change.DedupeKey == "" {
					t.Fatalf("unexpected change %+v / %+v", change, change.Deal)
				}
			}
		})
	}
}
