package domain

import "errors"

// Error classes for sync work. Adapters translate every vendor failure (HTTP status, vendor
// error code) into one of these, so usecases and rules never see a status code (DESIGN 6).
// They are internal to CILS, so they live here and not in the published canonical model.
var (
	ErrRateLimited = errors.New("rate limited")
	ErrDailyLimit  = errors.New("daily api limit reached")
	ErrUnavailable = errors.New("vendor unavailable")
	ErrTimeout     = errors.New("timeout, outcome unknown")
	ErrInvalid     = errors.New("invalid request")
	ErrNotFound    = errors.New("not found")
	ErrDuplicate   = errors.New("duplicate identity")
	ErrAuth        = errors.New("authentication failed")
)

// IsPermanent lists the error classes that no retry can fix. Everything else is retried with
// backoff, except ErrDailyLimit, which pauses until the vendor allowance resets.
func IsPermanent(err error) bool {
	return errors.Is(err, ErrInvalid) || errors.Is(err, ErrAuth) ||
		errors.Is(err, ErrNotFound) || errors.Is(err, ErrDuplicate)
}
