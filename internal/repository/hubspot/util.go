package hubspot

import (
	"context"
	"errors"
	"fmt"

	"github.com/jery/cils/internal/domain"
)

// classify turns a HubSpot error into a canonical error class (DESIGN 6), so no usecase ever
// sees a status code. A context deadline is a timeout with unknown outcome: the request may
// have reached HubSpot.
func classify(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("hubspot %s: %w: %v", operation, domain.ErrTimeout, err)
	}
	var apiError *APIError
	if !errors.As(err, &apiError) {
		return fmt.Errorf("hubspot %s: %w: %v", operation, domain.ErrUnavailable, err)
	}
	class := domain.ErrUnavailable
	switch {
	case apiError.TimedOut:
		class = domain.ErrTimeout
	case apiError.Status == 429 && apiError.PolicyName == "DAILY":
		class = domain.ErrDailyLimit
	case apiError.Status == 429:
		class = domain.ErrRateLimited
	case apiError.Status == 401 || apiError.Status == 403:
		class = domain.ErrAuth
	case apiError.Status == 404:
		class = domain.ErrNotFound
	case apiError.Status == 409:
		class = domain.ErrDuplicate
	case apiError.Status >= 400 && apiError.Status < 500:
		class = domain.ErrInvalid
	}
	return fmt.Errorf("hubspot %s: %w: %s", operation, class, apiError.Message)
}
