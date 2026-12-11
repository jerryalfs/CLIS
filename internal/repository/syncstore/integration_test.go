//go:build integration

package syncstore

// Integration tests against a real Postgres: the guarantees here come from the database itself
// (unique keys, row locks, SKIP LOCKED, transactions), so they cannot be proven with fakes.
//
//	docker compose up -d
//	go get github.com/jackc/pgx/v5
//	CILS_TEST_POSTGRES_DSN=postgres://cils:cils@localhost:5432/cils?sslmode=disable \
//	  go test -tags "postgres integration" -count=1 ./internal/repository/syncstore/

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
	"github.com/jery/cils/internal/usecase/identity"
	"github.com/jery/cils/internal/usecase/inbound"
	"github.com/jery/cils/internal/usecase/outbound"
	"github.com/jery/cils/internal/usecase/usecasetest"
)

// openTestStore connects, applies the schema and empties every table.
func openTestStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("CILS_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set CILS_TEST_POSTGRES_DSN to run Postgres integration tests")
	}
	if !driverRegistered() {
		t.Skip("build with -tags postgres to compile the pgx driver in")
	}
	ctx := context.Background()
	db, err := Open(ctx, dsn, 20, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := New(db, 2*time.Second, 5*time.Second)
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `TRUNCATE inbox, identity_link, organization, deal, field_state, audit_log, outbox, review_case RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return store
}

// TestIntegrationConcurrentDuplicateDelivery: 20 simultaneous deliveries of one event store one row.
func TestIntegrationConcurrentDuplicateDelivery(t *testing.T) {
	store := openTestStore(t)
	var waitGroup sync.WaitGroup
	var mutex sync.Mutex
	inserted := 0
	for range 20 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			ok, err := store.InsertInbox(context.Background(), domain.InboxItem{DedupeKey: "salesforce:evt-1", System: domain.SystemSalesforce})
			if err != nil {
				t.Error(err)
			}
			if ok {
				mutex.Lock()
				inserted++
				mutex.Unlock()
			}
		}()
	}
	waitGroup.Wait()
	if inserted != 1 {
		t.Fatalf("expected exactly one insert, got %d", inserted)
	}
}

// TestIntegrationParallelClaimsAreDistinct: 10 workers claiming 10 items never get the same one.
func TestIntegrationParallelClaimsAreDistinct(t *testing.T) {
	store := openTestStore(t)
	for index := range 10 {
		_, _ = store.InsertInbox(context.Background(), domain.InboxItem{DedupeKey: "k" + string(rune('a'+index)), System: domain.SystemSalesforce})
	}
	var waitGroup sync.WaitGroup
	var mutex sync.Mutex
	seen := map[int64]bool{}
	for range 10 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			item, found, err := store.ClaimInbox(context.Background(), time.Minute)
			if err != nil || !found {
				t.Errorf("claim: %v %v", found, err)
				return
			}
			mutex.Lock()
			defer mutex.Unlock()
			if seen[item.ID] {
				t.Errorf("item %d claimed twice", item.ID)
			}
			seen[item.ID] = true
		}()
	}
	waitGroup.Wait()
}

// TestIntegrationCrashRecovery: an item whose worker died is reclaimed after its lease.
func TestIntegrationCrashRecovery(t *testing.T) {
	store := openTestStore(t)
	_, _ = store.InsertInbox(context.Background(), domain.InboxItem{DedupeKey: "k1", System: domain.SystemSalesforce})
	if _, found, _ := store.ClaimInbox(context.Background(), time.Second); !found {
		t.Fatal("first claim failed")
	}
	if _, found, _ := store.ClaimInbox(context.Background(), time.Second); found {
		t.Fatal("leased item claimed twice")
	}
	time.Sleep(1200 * time.Millisecond)
	item, found, err := store.ClaimInbox(context.Background(), time.Second)
	if err != nil || !found || item.Attempts != 2 {
		t.Fatalf("expected reclaim with attempts 2, got %+v %v %v", item, found, err)
	}
}

// TestIntegrationRollback: a failed transaction leaves nothing behind.
func TestIntegrationRollback(t *testing.T) {
	store := openTestStore(t)
	failure := errors.New("boom")
	err := store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
		if err := tx.SaveOrganization(ctx, domain.OrganizationState{Organization: canonical.Organization{ID: "org_x"}}); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("expected failure, got %v", err)
	}
	if _, err := store.GetOrganization(context.Background(), "org_x"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected rollback, got %v", err)
	}
}

// TestIntegrationClosedWonIsIdempotent: the full Closed-won flow on Postgres. The same change
// delivered under two keys (CDC plus a replay) produces one HubSpot write and two events.
func TestIntegrationClosedWonIsIdempotent(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	account := domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "account", ExternalID: "001A"}
	if err := store.WithinTx(ctx, func(ctx context.Context, tx domain.SyncTx) error {
		if err := tx.SaveOrganization(ctx, domain.OrganizationState{Organization: canonical.Organization{ID: "org_acme", PrimaryDomain: "acmelogistics.com",
			Lifecycle: canonical.LifecycleState{Stage: canonical.StageOpportunity}, Version: 1}}); err != nil {
			return err
		}
		return tx.SaveLink(ctx, "org_acme", account, "seed")
	}); err != nil {
		t.Fatal(err)
	}
	for _, dedupeKey := range []string{"salesforce:evt-1", "reconciler:evt-1"} {
		change := domain.Change{Kind: domain.ChangeDeal, DedupeKey: dedupeKey, SourceVersion: 10, OrganizationRef: account,
			Source: domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "opportunity", ExternalID: "006A"},
			Deal:   &canonical.Deal{Stage: canonical.DealClosedWon, Outcome: canonical.OutcomeWon}}
		if _, err := store.InsertInbox(ctx, domain.InboxItem{DedupeKey: dedupeKey, System: domain.SystemSalesforce, Change: change}); err != nil {
			t.Fatal(err)
		}
	}
	clock := usecasetest.NewClock()
	processor := inbound.New(store, clock, time.Minute, 3, []domain.SystemName{domain.SystemHubSpot})
	for {
		processed, err := processor.ProcessNext(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !processed {
			break
		}
	}
	marketing := usecasetest.NewFakeMarketing(usecasetest.FakeCompany{ID: "9001", Domain: "acmelogistics.com"})
	dispatcher := outbound.New(store, identity.New(store, marketing), marketing, publisherFunc(func(context.Context, canonical.Event) error { return nil }),
		clock, domain.RetryPolicy{BaseDelay: time.Millisecond, MaxDelay: time.Second, MaxAttempts: 3}, func() float64 { return 1 }, time.Minute, 10)
	if _, err := dispatcher.DispatchBatch(ctx); err != nil {
		t.Fatal(err)
	}
	health, err := store.Health(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if health.Inbox["applied"] != 1 || health.Inbox["skipped"] != 1 || health.Outbox["done"] != 3 || marketing.WriteCalls != 1 {
		t.Fatalf("expected 1 applied, 1 skipped, 3 done, 1 write; got %+v, writes %d", health, marketing.WriteCalls)
	}
	if marketing.Stage("9001") != canonical.StageCustomer {
		t.Fatal("HubSpot company not customer")
	}
}

// publisherFunc adapts a function to domain.EventPublisher.
type publisherFunc func(context.Context, canonical.Event) error

func (publish publisherFunc) Publish(ctx context.Context, event canonical.Event) error {
	return publish(ctx, event)
}
