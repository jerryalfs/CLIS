package inbound

import (
	"context"
	"testing"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
	"github.com/jery/cils/internal/repository/memstore"
	"github.com/jery/cils/internal/usecase/usecasetest"
)

var (
	accountRef = domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "account", ExternalID: "001A"}
	dealRef    = domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "opportunity", ExternalID: "006A"}
	companyRef = usecasetest.Ref("9001")
)

// dealChange builds a Salesforce deal change with a given outcome and source version.
func dealChange(dedupeKey string, outcome canonical.DealOutcome, version int64, account domain.RecordRef) domain.Change {
	return domain.Change{Kind: domain.ChangeDeal, DedupeKey: dedupeKey, Source: dealRef, SourceVersion: version, OrganizationRef: account,
		Deal: &canonical.Deal{Stage: canonical.DealClosedWon, Outcome: outcome}}
}

// marketingChange builds a HubSpot lifecycle change.
func marketingChange(dedupeKey string, stage canonical.LifecycleStage, raw string, version int64, company domain.RecordRef) domain.Change {
	return domain.Change{Kind: domain.ChangeMarketingLifecycle, DedupeKey: dedupeKey, Source: company, SourceVersion: version, LifecycleStage: stage, UnknownValue: raw}
}

// movedChange is the same opportunity reported under another account (re-parented).
func movedChange(dedupeKey string, version int64) domain.Change {
	change := dealChange(dedupeKey, canonical.OutcomeWon, version, domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "account", ExternalID: "001B"})
	return change
}

// seed stores org_acme at a starting stage, linked to Salesforce account 001A and HubSpot 9001,
// optionally with the last value CILS wrote to HubSpot (for echo detection).
func seed(t *testing.T, store *memstore.Store, stage canonical.LifecycleStage, lastWritten string) {
	t.Helper()
	err := store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
		_ = tx.SaveOrganization(ctx, domain.OrganizationState{Organization: canonical.Organization{ID: "org_acme", PrimaryDomain: "acmelogistics.com",
			Lifecycle: canonical.LifecycleState{Stage: stage}, Version: 1}, MarketingStage: canonical.StageLead})
		_ = tx.SaveLink(ctx, "org_acme", accountRef, "seed")
		_ = tx.SaveOrganization(ctx, domain.OrganizationState{Organization: canonical.Organization{ID: "org_beta", Lifecycle: canonical.LifecycleState{Stage: canonical.StageLead}, Version: 1}, MarketingStage: canonical.StageLead})
		_ = tx.SaveLink(ctx, "org_beta", domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "account", ExternalID: "001B"}, "seed")
		_ = tx.SaveLink(ctx, "org_acme", companyRef, "seed")
		return tx.SaveFieldState(ctx, domain.FieldState{EntityID: "org_acme", Field: domain.FieldLifecycleStage, System: domain.SystemHubSpot, LastWrittenValue: lastWritten})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestProcessNext drives real changes through the processor and checks state, queues and audit.
func TestProcessNext(t *testing.T) {
	unknownAccount := domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "account", ExternalID: "001UNKNOWN"}
	testCases := []struct {
		name             string
		startStage       canonical.LifecycleStage
		lastWritten      string
		maxAttempts      int
		changes          []domain.Change
		expectedStage    canonical.LifecycleStage
		expectedOutbox   map[domain.OutboxKind]int
		expectedInbox    map[string]int
		expectedReviews  int
		expectedAuditHas domain.AuditAction
	}{
		{
			name: "happy path: won deal makes customer, queues HubSpot write and two events", startStage: canonical.StageOpportunity, maxAttempts: 3,
			changes:       []domain.Change{dealChange("sf:1", canonical.OutcomeWon, 10, accountRef)},
			expectedStage: canonical.StageCustomer, expectedOutbox: map[domain.OutboxKind]int{domain.OutboxSetLifecycle: 1, domain.OutboxPublishEvent: 2},
			expectedInbox: map[string]int{"applied": 1}, expectedAuditHas: domain.AuditLifecycleChanged,
		},
		{
			name: "replay with a new key but same version is not applied twice", startStage: canonical.StageOpportunity, maxAttempts: 3,
			changes:       []domain.Change{dealChange("sf:1", canonical.OutcomeWon, 10, accountRef), dealChange("reconciler:1", canonical.OutcomeWon, 10, accountRef)},
			expectedStage: canonical.StageCustomer, expectedOutbox: map[domain.OutboxKind]int{domain.OutboxSetLifecycle: 1, domain.OutboxPublishEvent: 2},
			expectedInbox: map[string]int{"applied": 1, "skipped": 1}, expectedAuditHas: domain.AuditSkippedStale,
		},
		{
			name: "older change arriving late is ignored (EC-03)", startStage: canonical.StageOpportunity, maxAttempts: 3,
			changes:       []domain.Change{dealChange("sf:2", canonical.OutcomeWon, 20, accountRef), dealChange("sf:1", canonical.OutcomeOpen, 10, accountRef)},
			expectedStage: canonical.StageCustomer, expectedOutbox: map[domain.OutboxKind]int{domain.OutboxSetLifecycle: 1, domain.OutboxPublishEvent: 2},
			expectedInbox: map[string]int{"applied": 1, "skipped": 1}, expectedAuditHas: domain.AuditSkippedStale,
		},
		{
			name: "deal on an unknown account goes to review, nothing written (EC-36)", startStage: canonical.StageOpportunity, maxAttempts: 3,
			changes:       []domain.Change{dealChange("sf:3", canonical.OutcomeWon, 10, unknownAccount)},
			expectedStage: canonical.StageOpportunity, expectedOutbox: map[domain.OutboxKind]int{},
			expectedInbox: map[string]int{"needs_review": 1}, expectedReviews: 1,
		},
		{
			name: "manual customer in HubSpot without a won deal is a conflict, re-asserted (EC-43)", startStage: canonical.StageOpportunity, maxAttempts: 3,
			changes:       []domain.Change{marketingChange("hs:1", canonical.StageCustomer, "", 100, companyRef)},
			expectedStage: canonical.StageOpportunity, expectedOutbox: map[domain.OutboxKind]int{domain.OutboxSetLifecycle: 1},
			expectedInbox: map[string]int{"applied": 1}, expectedAuditHas: domain.AuditConflict,
		},
		{
			name: "marketing-qualified from HubSpot is accepted and propagated", startStage: canonical.StageLead, maxAttempts: 3,
			changes:       []domain.Change{marketingChange("hs:2", canonical.StageMarketingQualified, "", 100, companyRef)},
			expectedStage: canonical.StageMarketingQualified, expectedOutbox: map[domain.OutboxKind]int{domain.OutboxSetLifecycle: 1, domain.OutboxPublishEvent: 1},
			expectedInbox: map[string]int{"applied": 1}, expectedAuditHas: domain.AuditMarketingSignal,
		},
		{
			name: "our own write coming back is skipped as echo (EC-04)", startStage: canonical.StageCustomer, lastWritten: "customer", maxAttempts: 3,
			changes:       []domain.Change{marketingChange("hs:3", canonical.StageCustomer, "", 100, companyRef)},
			expectedStage: canonical.StageCustomer, expectedOutbox: map[domain.OutboxKind]int{},
			expectedInbox: map[string]int{"skipped": 1}, expectedAuditHas: domain.AuditSkippedEcho,
		},
		{
			name: "unknown HubSpot stage changes nothing (EC-48)", startStage: canonical.StageOpportunity, maxAttempts: 3,
			changes:       []domain.Change{marketingChange("hs:4", "", "1234567", 100, companyRef)},
			expectedStage: canonical.StageOpportunity, expectedOutbox: map[domain.OutboxKind]int{},
			expectedInbox: map[string]int{"skipped": 1}, expectedAuditHas: domain.AuditUnknownValue,
		},
		{
			name: "change for an unlinked HubSpot company is skipped", startStage: canonical.StageOpportunity, maxAttempts: 3,
			changes:       []domain.Change{marketingChange("hs:5", canonical.StageLead, "", 100, usecasetest.Ref("7777"))},
			expectedStage: canonical.StageOpportunity, expectedOutbox: map[domain.OutboxKind]int{},
			expectedInbox: map[string]int{"skipped": 1},
		},
		{
			name: "deal moved to another account: old organization is recomputed (EC-63)", startStage: canonical.StageOpportunity, maxAttempts: 3,
			changes:       []domain.Change{dealChange("sf:1", canonical.OutcomeWon, 10, accountRef), movedChange("sf:2", 20)},
			expectedStage: canonical.StageLead, expectedOutbox: map[domain.OutboxKind]int{domain.OutboxSetLifecycle: 3, domain.OutboxPublishEvent: 4},
			expectedInbox: map[string]int{"applied": 2}, expectedAuditHas: domain.AuditLifecycleChanged,
		},
		{
			name: "poison message is failed after max attempts (EC-07)", startStage: canonical.StageOpportunity, maxAttempts: 0,
			changes:       []domain.Change{dealChange("sf:9", canonical.OutcomeWon, 10, accountRef)},
			expectedStage: canonical.StageOpportunity, expectedOutbox: map[domain.OutboxKind]int{},
			expectedInbox: map[string]int{"failed": 1},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			clock := usecasetest.NewClock()
			store := memstore.New(clock.Now)
			seed(t, store, testCase.startStage, testCase.lastWritten)
			for _, change := range testCase.changes {
				if _, err := store.InsertInbox(context.Background(), domain.InboxItem{DedupeKey: change.DedupeKey, System: change.Source.System, Change: change}); err != nil {
					t.Fatal(err)
				}
			}
			processor := New(store, clock, time.Minute, testCase.maxAttempts, []domain.SystemName{domain.SystemHubSpot})
			for {
				processed, err := processor.ProcessNext(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				if !processed {
					break
				}
			}
			state, _ := store.GetOrganization(context.Background(), "org_acme")
			if state.Organization.Lifecycle.Stage != testCase.expectedStage {
				t.Fatalf("expected stage %q, got %q", testCase.expectedStage, state.Organization.Lifecycle.Stage)
			}
			outboxByKind := map[domain.OutboxKind]int{}
			for _, item := range store.OutboxItems() {
				outboxByKind[item.Kind]++
			}
			if len(outboxByKind) != len(testCase.expectedOutbox) {
				t.Fatalf("expected outbox %v, got %v", testCase.expectedOutbox, outboxByKind)
			}
			for kind, count := range testCase.expectedOutbox {
				if outboxByKind[kind] != count {
					t.Fatalf("expected outbox %v, got %v", testCase.expectedOutbox, outboxByKind)
				}
			}
			health, _ := store.Health(context.Background())
			for status, count := range testCase.expectedInbox {
				if health.Inbox[status] != count {
					t.Fatalf("expected inbox %v, got %v", testCase.expectedInbox, health.Inbox)
				}
			}
			if health.OpenReviews != testCase.expectedReviews {
				t.Fatalf("expected %d reviews, got %d", testCase.expectedReviews, health.OpenReviews)
			}
			if testCase.expectedAuditHas != "" {
				history, _ := store.History(context.Background(), "org_acme")
				found := false
				for _, entry := range history {
					found = found || entry.Action == testCase.expectedAuditHas
				}
				if !found {
					t.Fatalf("audit has no %q: %+v", testCase.expectedAuditHas, history)
				}
			}
		})
	}
}
