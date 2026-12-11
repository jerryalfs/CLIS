package canonical

import (
	"errors"
	"testing"
)

// TestParseLifecycleStage covers known, unranked and unknown values.
func TestParseLifecycleStage(t *testing.T) {
	testCases := []struct {
		name         string
		raw          string
		expected     LifecycleStage
		expectedRank int
		expectedErr  error
	}{
		{"subscriber is rank 1", "subscriber", StageSubscriber, 1, nil},
		{"customer is rank 6", "customer", StageCustomer, 6, nil},
		{"other is valid but unranked", "other", StageOther, 0, nil},
		{"unknown value is rejected (EC-48)", "churned", StageUnspecified, 0, ErrUnknownEnum},
		{"empty value is rejected", "", StageUnspecified, 0, ErrUnknownEnum},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual, err := ParseLifecycleStage(testCase.raw)
			if !errors.Is(err, testCase.expectedErr) || actual != testCase.expected || actual.Rank() != testCase.expectedRank {
				t.Fatalf("expected (%q, %d, %v), got (%q, %d, %v)", testCase.expected, testCase.expectedRank, testCase.expectedErr, actual, actual.Rank(), err)
			}
		})
	}
}
