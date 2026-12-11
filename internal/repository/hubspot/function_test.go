package hubspot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

func newSeededAdapter(stage string) (*Adapter, *FakeAPI) {
	api := NewFakeAPI(0)
	api.Seed(Company{ID: "9001", Name: "Acme Logistics", Domain: "www.AcmeLogistics.com", LifecycleStage: stage})
	return New(api, time.Second), api
}

// TestSetLifecycleStage covers forward writes, two-step regression and error classes.
func TestSetLifecycleStage(t *testing.T) {
	testCases := []struct {
		name          string
		currentStage  string
		target        canonical.LifecycleStage
		failures      []string
		expectedErr   error
		expectedStage string
	}{
		{"forward move", "opportunity", canonical.StageCustomer, nil, nil, "customer"},
		{"same value is harmless", "customer", canonical.StageCustomer, nil, nil, "customer"},
		{"backward move clears then sets", "customer", canonical.StageOpportunity, nil, nil, "opportunity"},
		{"burst 429 is rate limited (EC-14)", "opportunity", canonical.StageCustomer, []string{"rate_limited"}, domain.ErrRateLimited, "opportunity"},
		{"daily 429 is daily limit (EC-15)", "opportunity", canonical.StageCustomer, []string{"daily_limit"}, domain.ErrDailyLimit, "opportunity"},
		{"502 is unavailable (EC-17)", "opportunity", canonical.StageCustomer, []string{"server_error"}, domain.ErrUnavailable, "opportunity"},
		{"401 is auth (EC-19)", "opportunity", canonical.StageCustomer, []string{"unauthorized"}, domain.ErrAuth, "opportunity"},
		{"unspecified stage is invalid", "opportunity", canonical.StageUnspecified, nil, domain.ErrInvalid, "opportunity"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			adapter, api := newSeededAdapter(testCase.currentStage)
			_ = api.ScriptFailures(testCase.failures)
			err := adapter.SetLifecycleStage(context.Background(), companyRef("9001"), testCase.target)
			if !errors.Is(err, testCase.expectedErr) {
				t.Fatalf("expected %v, got %v", testCase.expectedErr, err)
			}
			if stage := api.Companies()[0].LifecycleStage; stage != testCase.expectedStage {
				t.Fatalf("expected stage %q, got %q", testCase.expectedStage, stage)
			}
		})
	}
}

// TestFakeRejectsBackwardWithoutClear proves the fake behaves like HubSpot.
func TestFakeRejectsBackwardWithoutClear(t *testing.T) {
	_, api := newSeededAdapter("customer")
	if err := api.UpdateLifecycle(context.Background(), "9001", "lead"); err == nil {
		t.Fatal("backward move without clear must fail")
	}
}

// TestUpsertTimeoutAfterCommit: the write lands, the caller sees a timeout, the retry does not
// duplicate (EC-13).
func TestUpsertTimeoutAfterCommit(t *testing.T) {
	adapter, api := newSeededAdapter("opportunity")
	_ = api.ScriptFailures([]string{"timeout_after_commit"})
	organization := canonical.Organization{ID: "org_nova", DisplayName: "Nova Retail", PrimaryDomain: "novaretail.com"}
	if _, err := adapter.UpsertOrganization(context.Background(), organization); !errors.Is(err, domain.ErrTimeout) {
		t.Fatalf("expected timeout, got %v", err)
	}
	if _, err := adapter.UpsertOrganization(context.Background(), organization); err != nil {
		t.Fatal(err)
	}
	if count := len(api.Companies()); count != 2 {
		t.Fatalf("expected seeded + one created company, got %d", count)
	}
}

// TestCallTimeoutFromConfig: a slow vendor hits the configured call timeout, classified as
// timeout with unknown outcome.
func TestCallTimeoutFromConfig(t *testing.T) {
	api := NewFakeAPI(200 * time.Millisecond)
	adapter := New(api, 20*time.Millisecond)
	if _, err := adapter.FindOrganizationsByDomain(context.Background(), "acmelogistics.com"); !errors.Is(err, domain.ErrTimeout) {
		t.Fatalf("expected timeout, got %v", err)
	}
}

// TestFindOrganizationsByDomain: normalization on both sides; two matches are returned as is.
func TestFindOrganizationsByDomain(t *testing.T) {
	adapter, api := newSeededAdapter("lead")
	api.Seed(Company{ID: "9101", Domain: "twinbrands.com"})
	api.Seed(Company{ID: "9102", Domain: "https://www.twinbrands.com/eu"})
	testCases := []struct {
		domain   string
		expected int
	}{{"acmelogistics.com", 1}, {"twinbrands.com", 2}, {"nobody.com", 0}}
	for _, testCase := range testCases {
		refs, err := adapter.FindOrganizationsByDomain(context.Background(), testCase.domain)
		if err != nil || len(refs) != testCase.expected {
			t.Fatalf("%s: expected %d, got %d (%v)", testCase.domain, testCase.expected, len(refs), err)
		}
	}
}

// TestDecodeChanges uses the shared fixture plus an unknown custom stage (EC-48).
func TestDecodeChanges(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "hubspot_webhook_company_change.json"))
	if err != nil {
		t.Fatal(err)
	}
	testCases := []struct {
		name          string
		payload       []byte
		expectedCount int
		expectedStage canonical.LifecycleStage
		expectedRaw   string
		expectedErr   error
	}{
		{"fixture lifecycle change", fixture, 1, canonical.StageCustomer, "", nil},
		{"custom stage kept raw", []byte(`[{"eventId":1,"subscriptionType":"company.propertyChange","objectId":9001,"occurredAt":5,"propertyName":"lifecyclestage","propertyValue":"1234567"}]`), 1, "", "1234567", nil},
		{"other properties ignored", []byte(`[{"eventId":1,"subscriptionType":"company.propertyChange","objectId":9001,"propertyName":"industry","propertyValue":"x"}]`), 0, "", "", nil},
		{"malformed body", []byte(`{`), 0, "", "", domain.ErrInvalid},
	}
	adapter, _ := newSeededAdapter("lead")
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			changes, err := adapter.DecodeChanges(context.Background(), testCase.payload)
			if !errors.Is(err, testCase.expectedErr) || len(changes) != testCase.expectedCount {
				t.Fatalf("expected %d changes and %v, got %d and %v", testCase.expectedCount, testCase.expectedErr, len(changes), err)
			}
			if testCase.expectedCount == 1 {
				change := changes[0]
				if change.LifecycleStage != testCase.expectedStage || change.UnknownValue != testCase.expectedRaw || change.Source.System != domain.SystemHubSpot || change.DedupeKey == "" {
					t.Fatalf("unexpected change %+v", change)
				}
			}
		})
	}
}
