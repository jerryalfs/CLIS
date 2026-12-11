package domain

import "time"

// RetryPolicy bounds retries of outbound work. Values come from config (retry.* in
// config/development.json); app builds it once.
type RetryPolicy struct {
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	MaxAttempts int
}

// Delay is "full jitter" exponential backoff: the ceiling doubles per attempt up to MaxDelay, and
// jitterFraction (0..1, injected so tests are deterministic) spreads retries so many workers
// hitting the same rate limit do not all come back at the same moment.
func (policy RetryPolicy) Delay(attempt int, jitterFraction func() float64) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	ceiling := policy.BaseDelay
	for step := 1; step < attempt && ceiling < policy.MaxDelay; step++ {
		ceiling *= 2
	}
	if ceiling > policy.MaxDelay {
		ceiling = policy.MaxDelay
	}
	return time.Duration(float64(ceiling) * jitterFraction())
}

// Exhausted reports whether no attempts are left.
func (policy RetryPolicy) Exhausted(attemptsMade int) bool { return attemptsMade >= policy.MaxAttempts }
