package hubspot

import (
	"errors"
	"testing"

	"github.com/jery/cils/internal/domain/canonical"
)

// TestMapLifecycleStage: lossy rename and unknown custom stage.
func TestMapLifecycleStage(t *testing.T) {
	testCases := []struct {
		name        string
		raw         string
		expected    canonical.LifecycleStage
		expectedErr error
	}{
		{"customer", "customer", canonical.StageCustomer, nil},
		{"evangelist becomes neutral advocate", "evangelist", canonical.StageAdvocate, nil},
		{"custom numeric stage is unknown (EC-48)", "1234567", canonical.StageUnspecified, canonical.ErrUnknownEnum},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual, err := MapLifecycleStage(testCase.raw)
			if !errors.Is(err, testCase.expectedErr) || actual != testCase.expected {
				t.Fatalf("expected (%q, %v), got (%q, %v)", testCase.expected, testCase.expectedErr, actual, err)
			}
		})
	}
}

// TestLifecycleStageRoundTrip: every canonical stage maps to HubSpot and back unchanged.
func TestLifecycleStageRoundTrip(t *testing.T) {
	for _, stage := range []canonical.LifecycleStage{canonical.StageSubscriber, canonical.StageLead, canonical.StageMarketingQualified, canonical.StageSalesQualified, canonical.StageOpportunity, canonical.StageCustomer, canonical.StageAdvocate, canonical.StageOther} {
		raw, err := LifecycleStageToHubSpot(stage)
		if err != nil {
			t.Fatal(err)
		}
		if back, err := MapLifecycleStage(raw); err != nil || back != stage {
			t.Fatalf("round trip %q -> %q -> %q", stage, raw, back)
		}
	}
}
