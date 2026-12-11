package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
	"github.com/jery/cils/internal/repository/memstore"
	"github.com/jery/cils/internal/usecase/usecasetest"
)

// TestResolveMarketingOrganization covers every branch of the matching rule.
func TestResolveMarketingOrganization(t *testing.T) {
	acme := canonical.Organization{ID: "org_acme", PrimaryDomain: "acmelogistics.com"}
	testCases := []struct {
		name            string
		organization    canonical.Organization
		companies       []usecasetest.FakeCompany
		existingLinks   map[string]string // external id -> canonical id
		failures        []error
		expectedOutcome domain.MatchOutcome
		expectedErr     error
		expectedCount   int
	}{
		{"existing link wins", acme, []usecasetest.FakeCompany{{ID: "1", Domain: "other.com"}}, map[string]string{"1": "org_acme"}, nil, domain.MatchLinked, nil, 1},
		{"one domain match is linked", acme, []usecasetest.FakeCompany{{ID: "1", Domain: "acmelogistics.com"}}, nil, nil, domain.MatchByDomain, nil, 1},
		{"no match creates one", acme, nil, nil, nil, domain.MatchCreate, nil, 1},
		{"two matches are ambiguous (EC-24)", acme, []usecasetest.FakeCompany{{ID: "1", Domain: "acmelogistics.com"}, {ID: "2", Domain: "acmelogistics.com"}}, nil, nil, domain.MatchAmbiguous, nil, 2},
		{"no domain is never guessed (EC-26)", canonical.Organization{ID: "org_x"}, nil, nil, nil, domain.MatchNoKey, nil, 0},
		{"record owned by another organization (EC-33)", acme, []usecasetest.FakeCompany{{ID: "1", Domain: "acmelogistics.com"}}, map[string]string{"1": "org_other"}, nil, domain.MatchLinkConflict, nil, 1},
		{"vendor error is returned for retry", acme, nil, nil, []error{domain.ErrRateLimited}, "", domain.ErrRateLimited, 0},
		{"create timeout after commit is returned, retry will find it (EC-13)", acme, nil, nil, []error{nil, domain.ErrTimeout}, "", domain.ErrTimeout, 1},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			store := memstore.New(nil)
			for externalID, canonicalID := range testCase.existingLinks {
				_ = store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
					return tx.SaveLink(ctx, canonicalID, usecasetest.Ref(externalID), "seed")
				})
			}
			marketing := usecasetest.NewFakeMarketing(testCase.companies...)
			marketing.Failures = testCase.failures
			resolution, err := New(store, marketing).ResolveMarketingOrganization(context.Background(), testCase.organization, "test")
			if !errors.Is(err, testCase.expectedErr) || resolution.Outcome != testCase.expectedOutcome {
				t.Fatalf("expected (%q, %v), got (%q, %v)", testCase.expectedOutcome, testCase.expectedErr, resolution.Outcome, err)
			}
			if len(marketing.Companies) != testCase.expectedCount {
				t.Fatalf("expected %d companies, got %d", testCase.expectedCount, len(marketing.Companies))
			}
		})
	}
}
