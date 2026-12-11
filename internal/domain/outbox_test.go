package domain

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// TestNextStep covers every branch of the retry decision (DESIGN 6, EC-14 to EC-19).
func TestNextStep(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	policy := RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Minute, MaxAttempts: 3}
	fullJitter := func() float64 { return 1 }
	testCases := []struct {
		name           string
		attempts       int
		cause          error
		expectedStatus OutboxStatus
		expectedAction AuditAction
		expectedWait   time.Duration
	}{
		{"429 on first attempt retries after base delay (EC-14)", 1, ErrRateLimited, OutboxPending, AuditRetryScheduled, time.Second},
		{"5xx on second attempt waits twice as long", 2, fmt.Errorf("hubspot: %w", ErrUnavailable), OutboxPending, AuditRetryScheduled, 2 * time.Second},
		{"attempts exhausted is dead letter (EC-17)", 3, ErrUnavailable, OutboxDead, AuditDeadLettered, 0},
		{"validation error is dead letter at once (EC-18)", 1, ErrInvalid, OutboxDead, AuditDeadLettered, 0},
		{"auth error is dead letter, no retry storm (EC-19)", 1, ErrAuth, OutboxDead, AuditDeadLettered, 0},
		{"daily limit pauses without a cap (EC-15)", 9, ErrDailyLimit, OutboxPending, AuditPausedDailyLimit, time.Minute},
		{"unknown store error is temporary", 1, errors.New("connection reset"), OutboxPending, AuditRetryScheduled, time.Second},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			step := OutboxItem{Attempts: testCase.attempts}.NextStep(testCase.cause, policy, fullJitter, now)
			if step.Status != testCase.expectedStatus || step.Action != testCase.expectedAction {
				t.Fatalf("expected (%q, %q), got %+v", testCase.expectedStatus, testCase.expectedAction, step)
			}
			if testCase.expectedWait > 0 && !step.NextAttemptAt.Equal(now.Add(testCase.expectedWait)) {
				t.Fatalf("expected retry at +%v, got %v", testCase.expectedWait, step.NextAttemptAt.Sub(now))
			}
		})
	}
}
