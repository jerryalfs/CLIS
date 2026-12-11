package outbound

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
	"github.com/jery/cils/internal/repository/eventlog"
	"github.com/jery/cils/internal/repository/memstore"
	"github.com/jery/cils/internal/usecase/identity"
	"github.com/jery/cils/internal/usecase/usecasetest"
)

// TestDispatchBatch runs one queued lifecycle write against a marketing system with scripted
// failures, advancing the clock between rounds so retries become due.
func TestDispatchBatch(t *testing.T) {
	acme := usecasetest.FakeCompany{ID: "9001", Domain: "acmelogistics.com", Stage: canonical.StageOpportunity}
	twinA := usecasetest.FakeCompany{ID: "9101", Domain: "acmelogistics.com"}
	testCases := []struct {
		name            string
		companies       []usecasetest.FakeCompany
		failures        []error
		rounds          int
		expectedStatus  domain.OutboxStatus
		expectedStage   canonical.LifecycleStage
		expectedCompany string
		expectedAudit   domain.AuditAction
		expectedReviews int
	}{
		{"happy path writes customer", []usecasetest.FakeCompany{acme}, nil, 1, domain.OutboxDone, canonical.StageCustomer, "9001", domain.AuditWritten, 0},
		{"429 twice then success (EC-14)", []usecasetest.FakeCompany{acme}, []error{nil, domain.ErrRateLimited, domain.ErrRateLimited}, 4, domain.OutboxDone, canonical.StageCustomer, "9001", domain.AuditRetryScheduled, 0},
		{"5xx until attempts run out is dead lettered (EC-17)", []usecasetest.FakeCompany{acme}, []error{nil, domain.ErrUnavailable, domain.ErrUnavailable, domain.ErrUnavailable}, 5, domain.OutboxDead, canonical.StageOpportunity, "9001", domain.AuditDeadLettered, 0},
		{"validation error is dead lettered at once (EC-18)", []usecasetest.FakeCompany{acme}, []error{nil, domain.ErrInvalid}, 1, domain.OutboxDead, canonical.StageOpportunity, "9001", domain.AuditDeadLettered, 0},
		{"daily limit pauses without giving up (EC-15)", []usecasetest.FakeCompany{acme}, []error{nil, domain.ErrDailyLimit}, 1, domain.OutboxPending, canonical.StageOpportunity, "9001", domain.AuditPausedDailyLimit, 0},
		{"two companies share the domain: review, no write (EC-24)", []usecasetest.FakeCompany{acme, twinA}, nil, 1, domain.OutboxNeedsReview, canonical.StageOpportunity, "9001", domain.AuditNeedsReview, 1},
		{"no company yet: created once even when the create times out (EC-13)", nil, []error{nil, domain.ErrTimeout}, 3, domain.OutboxDone, canonical.StageCustomer, "501", domain.AuditWritten, 0},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			clock := usecasetest.NewClock()
			store := memstore.New(clock.Now)
			marketing := usecasetest.NewFakeMarketing(testCase.companies...)
			marketing.Failures = testCase.failures
			_ = store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
				_ = tx.SaveOrganization(ctx, domain.OrganizationState{Organization: canonical.Organization{ID: "org_acme", PrimaryDomain: "acmelogistics.com",
					Lifecycle: canonical.LifecycleState{Stage: canonical.StageCustomer}}})
				_, err := tx.EnqueueOutbox(ctx, domain.OutboxItem{Kind: domain.OutboxSetLifecycle, CanonicalID: "org_acme", TargetSystem: domain.SystemHubSpot,
					Stage: canonical.StageCustomer, Lane: domain.LaneLifecycle, IdempotencyKey: "k1"})
				return err
			})
			policy := domain.RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Minute, MaxAttempts: 3}
			publisher := eventlog.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
			dispatcher := New(store, identity.New(store, marketing), marketing, publisher, clock, policy, func() float64 { return 1 }, time.Minute, 10)
			for range testCase.rounds {
				if _, err := dispatcher.DispatchBatch(context.Background()); err != nil {
					t.Fatal(err)
				}
				clock.Advance(2 * time.Minute)
			}
			item := store.OutboxItems()[0]
			if item.Status != testCase.expectedStatus {
				t.Fatalf("expected status %q, got %q (%s)", testCase.expectedStatus, item.Status, item.LastError)
			}
			if company, found := marketing.Companies[testCase.expectedCompany]; !found || company.Stage != testCase.expectedStage {
				t.Fatalf("expected company %s at %q, companies %+v", testCase.expectedCompany, testCase.expectedStage, marketing.Companies)
			}
			history, _ := store.History(context.Background(), "org_acme")
			found := false
			for _, entry := range history {
				found = found || entry.Action == testCase.expectedAudit
			}
			if !found {
				t.Fatalf("audit has no %q: %+v", testCase.expectedAudit, history)
			}
			if health, _ := store.Health(context.Background()); health.OpenReviews != testCase.expectedReviews {
				t.Fatalf("expected %d reviews, got %d", testCase.expectedReviews, health.OpenReviews)
			}
		})
	}
}

// TestPublishEvent: events are published once and marked done.
func TestPublishEvent(t *testing.T) {
	clock := usecasetest.NewClock()
	store := memstore.New(clock.Now)
	event := canonical.Event{EventID: "evt_1", EventType: canonical.EventDealWon, Subject: canonical.EventSubject{ID: "deal_1"}}
	_ = store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
		_, err := tx.EnqueueOutbox(ctx, domain.OutboxItem{Kind: domain.OutboxPublishEvent, CanonicalID: "deal_1", Event: &event, IdempotencyKey: "e1"})
		return err
	})
	publisher := eventlog.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	dispatcher := New(store, nil, nil, publisher, clock, domain.RetryPolicy{MaxAttempts: 3}, func() float64 { return 1 }, time.Minute, 10)
	if count, err := dispatcher.DispatchBatch(context.Background()); count != 1 || err != nil {
		t.Fatalf("got %d %v", count, err)
	}
	if len(publisher.Published()) != 1 || store.OutboxItems()[0].Status != domain.OutboxDone {
		t.Fatal("event not published or not marked done")
	}
}
