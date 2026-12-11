package domain

import (
	"testing"
	"time"
)

func TestRetryDelay(t *testing.T) {
	policy := RetryPolicy{BaseDelay: 100 * time.Millisecond, MaxDelay: time.Second, MaxAttempts: 5}
	fullJitter := func() float64 { return 1 }
	testCases := []struct {
		name     string
		policy   RetryPolicy
		attempt  int
		jitter   func() float64
		expected time.Duration
	}{
		{"first attempt waits base", policy, 1, fullJitter, 100 * time.Millisecond},
		{"third attempt doubles twice", policy, 3, fullJitter, 400 * time.Millisecond},
		{"large attempt is capped", policy, 10, fullJitter, time.Second},
		{"jitter scales the delay", policy, 2, func() float64 { return 0.5 }, 100 * time.Millisecond},
		{"attempt below one is treated as one", policy, 0, fullJitter, 100 * time.Millisecond},
		{"zero policy gives zero delay", RetryPolicy{}, 3, fullJitter, 0},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if actual := testCase.policy.Delay(testCase.attempt, testCase.jitter); actual != testCase.expected {
				t.Fatalf("expected %v, got %v", testCase.expected, actual)
			}
		})
	}
	if !policy.Exhausted(5) || policy.Exhausted(4) {
		t.Fatal("exhausted boundary wrong")
	}
}
