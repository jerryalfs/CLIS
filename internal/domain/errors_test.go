package domain

import (
	"fmt"
	"testing"
)

// TestIsPermanent checks which failures go straight to the dead letter queue and which are retried.
func TestIsPermanent(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		expected bool
	}{
		{"burst rate limit is retried (EC-14)", ErrRateLimited, false},
		{"5xx is retried (EC-17)", ErrUnavailable, false},
		{"timeout is retried because writes are idempotent (EC-13)", ErrTimeout, false},
		{"daily limit pauses, it is not permanent (EC-15, EC-16)", ErrDailyLimit, false},
		{"validation error is permanent (EC-18)", ErrInvalid, true},
		{"auth error is permanent (EC-19)", ErrAuth, true},
		{"wrapped error keeps its class", fmt.Errorf("hubspot: %w", ErrInvalid), true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if actual := IsPermanent(testCase.err); actual != testCase.expected {
				t.Fatalf("expected %v, got %v", testCase.expected, actual)
			}
		})
	}
}
