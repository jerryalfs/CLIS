package hubspot

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/jery/cils/internal/domain/canonical"
)

// FakeAPI behaves like the parts of HubSpot this slice uses, including its awkward parts:
//   - lifecyclestage only moves forward; a backward write is rejected unless cleared first
//   - companies created through the API are NOT de-duplicated by domain (real HubSpot behaviour)
//   - the custom property cils_id is unique; upsert by it updates instead of duplicating
//   - scripted failures: 429 burst, 429 daily, 5xx, 401, and timeout-after-commit
//   - every call waits a configurable latency and honours the caller's deadline
type FakeAPI struct {
	mutex     sync.Mutex
	companies map[string]*Company
	nextID    int
	failures  []FailureKind
	latency   time.Duration
	calls     int
}

// NewFakeAPI builds an empty fake with the given per-call latency (config hubspot.fake_latency).
func NewFakeAPI(latency time.Duration) *FakeAPI {
	return &FakeAPI{companies: map[string]*Company{}, nextID: 9000, latency: latency}
}

// Seed stores a company as it would already exist in the portal.
func (api *FakeAPI) Seed(company Company) {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	stored := company
	api.companies[company.ID] = &stored
}

// ScriptFailures makes the next calls fail in order (dev console and tests).
func (api *FakeAPI) ScriptFailures(kinds []string) error {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	for _, kind := range kinds {
		switch FailureKind(kind) {
		case FailureRateLimited, FailureDailyLimit, FailureServerError, FailureTimeoutAfterCommit, FailureUnauthorized:
			api.failures = append(api.failures, FailureKind(kind))
		default:
			return fmt.Errorf("unknown failure kind %q", kind)
		}
	}
	return nil
}

// Companies returns a sorted copy of every company (dev console and tests).
func (api *FakeAPI) Companies() []Company {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	result := make([]Company, 0, len(api.companies))
	for _, company := range api.companies {
		result = append(result, *company)
	}
	sort.Slice(result, func(left, right int) bool { return result[left].ID < result[right].ID })
	return result
}

// Snapshot returns every company as a JSON-ready value, for the development console.
func (api *FakeAPI) Snapshot() any { return api.Companies() }

// Calls counts API calls, so tests can prove retries happened.
func (api *FakeAPI) Calls() int {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	return api.calls
}

// SearchByDomain finds companies whose domain normalizes to the given domain.
func (api *FakeAPI) SearchByDomain(ctx context.Context, primaryDomain string) ([]Company, error) {
	if err := api.begin(ctx, false); err != nil {
		return nil, err
	}
	api.mutex.Lock()
	defer api.mutex.Unlock()
	var matches []Company
	for _, company := range api.companies {
		if canonical.NormalizeDomain(company.Domain) == primaryDomain {
			matches = append(matches, *company)
		}
	}
	sort.Slice(matches, func(left, right int) bool { return matches[left].ID < matches[right].ID })
	return matches, nil
}

// Get reads one company.
func (api *FakeAPI) Get(ctx context.Context, companyID string) (Company, error) {
	if err := api.begin(ctx, false); err != nil {
		return Company{}, err
	}
	api.mutex.Lock()
	defer api.mutex.Unlock()
	company, found := api.companies[companyID]
	if !found {
		return Company{}, &APIError{Status: 404, Message: "company not found"}
	}
	return *company, nil
}

// UpsertByCilsID updates the company carrying cilsID, or creates one. A scripted
// timeout_after_commit stores the write and then reports a timeout, like a lost response.
func (api *FakeAPI) UpsertByCilsID(ctx context.Context, cilsID, name, primaryDomain string) (Company, error) {
	failure := api.takeFailure()
	if err := api.beginWith(ctx, failure, true); err != nil {
		return Company{}, err
	}
	api.mutex.Lock()
	defer api.mutex.Unlock()
	for _, company := range api.companies {
		if company.CilsID == cilsID {
			company.Name, company.Domain = name, primaryDomain
			return *company, api.afterCommit(failure)
		}
	}
	// Skip ids already taken by seeded companies, like a real id sequence would never collide.
	for api.nextID++; api.companies[strconv.Itoa(api.nextID)] != nil; api.nextID++ {
	}
	created := &Company{ID: strconv.Itoa(api.nextID), Name: name, Domain: primaryDomain, CilsID: cilsID}
	api.companies[created.ID] = created
	return *created, api.afterCommit(failure)
}

// UpdateLifecycle sets lifecyclestage. Like HubSpot, it rejects a backward move unless the value
// is first cleared (set to ""), which is why the adapter writes regressions in two steps.
func (api *FakeAPI) UpdateLifecycle(ctx context.Context, companyID, rawStage string) error {
	failure := api.takeFailure()
	if err := api.beginWith(ctx, failure, true); err != nil {
		return err
	}
	api.mutex.Lock()
	defer api.mutex.Unlock()
	company, found := api.companies[companyID]
	if !found {
		return &APIError{Status: 404, Message: "company not found"}
	}
	if rawStage != "" && hubspotRank(rawStage) < hubspotRank(company.LifecycleStage) {
		return &APIError{Status: 400, Message: fmt.Sprintf("lifecyclestage can only move forward (%s to %s)", company.LifecycleStage, rawStage)}
	}
	company.LifecycleStage = rawStage
	return api.afterCommit(failure)
}

// begin starts a read call: count it, wait the latency, apply a scripted failure.
func (api *FakeAPI) begin(ctx context.Context, isWrite bool) error {
	return api.beginWith(ctx, api.takeFailure(), isWrite)
}

// beginWith waits the latency (or until the caller's deadline) and returns the scripted failure
// if it fails before the work is done. timeout_after_commit is applied after the work instead.
func (api *FakeAPI) beginWith(ctx context.Context, failure FailureKind, isWrite bool) error {
	api.mutex.Lock()
	api.calls++
	api.mutex.Unlock()
	select {
	case <-time.After(api.latency):
	case <-ctx.Done():
		return ctx.Err()
	}
	switch failure {
	case FailureRateLimited:
		return &APIError{Status: 429, PolicyName: "TEN_SECONDLY_ROLLING", Message: "burst limit"}
	case FailureDailyLimit:
		return &APIError{Status: 429, PolicyName: "DAILY", Message: "daily limit"}
	case FailureServerError:
		return &APIError{Status: 502, Message: "bad gateway"}
	case FailureUnauthorized:
		return &APIError{Status: 401, Message: "token revoked"}
	case FailureTimeoutAfterCommit:
		if !isWrite {
			return &APIError{Status: 504, TimedOut: true, Message: "timeout"}
		}
	}
	return nil
}

// afterCommit reports a lost response for timeout_after_commit; the write already happened.
func (api *FakeAPI) afterCommit(failure FailureKind) error {
	if failure == FailureTimeoutAfterCommit {
		return &APIError{Status: 504, TimedOut: true, Message: "timeout after commit"}
	}
	return nil
}

// takeFailure pops the next scripted failure, if any.
func (api *FakeAPI) takeFailure() FailureKind {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	if len(api.failures) == 0 {
		return ""
	}
	next := api.failures[0]
	api.failures = api.failures[1:]
	return next
}
