package memstore

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// TestInsertInboxDeduplicates covers EC-01, including concurrent delivery (EC-09).
func TestInsertInboxDeduplicates(t *testing.T) {
	store := New(nil)
	var waitGroup sync.WaitGroup
	var insertedCount int
	var countMutex sync.Mutex
	for range 20 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			inserted, _ := store.InsertInbox(context.Background(), domain.InboxItem{DedupeKey: "salesforce:evt-1"})
			if inserted {
				countMutex.Lock()
				insertedCount++
				countMutex.Unlock()
			}
		}()
	}
	waitGroup.Wait()
	if insertedCount != 1 {
		t.Fatalf("expected exactly one insert, got %d", insertedCount)
	}
}

// TestClaimInboxLease: a claimed item is invisible until its lease expires (crash recovery).
func TestClaimInboxLease(t *testing.T) {
	clock := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	store := New(func() time.Time { return clock })
	_, _ = store.InsertInbox(context.Background(), domain.InboxItem{DedupeKey: "k1"})
	first, found, _ := store.ClaimInbox(context.Background(), time.Minute)
	if !found || first.Attempts != 1 {
		t.Fatalf("first claim: %+v %v", first, found)
	}
	if _, found, _ := store.ClaimInbox(context.Background(), time.Minute); found {
		t.Fatal("leased item must not be claimed twice")
	}
	clock = clock.Add(2 * time.Minute)
	second, found, _ := store.ClaimInbox(context.Background(), time.Minute)
	if !found || second.Attempts != 2 {
		t.Fatalf("expired lease must be reclaimed: %+v %v", second, found)
	}
}

// TestWithinTxRollsBack: a failing transaction leaves no trace (all-or-nothing).
func TestWithinTxRollsBack(t *testing.T) {
	store := New(nil)
	failure := errors.New("boom")
	err := store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
		_ = tx.SaveOrganization(ctx, domain.OrganizationState{Organization: canonical.Organization{ID: "org_a"}})
		_, _ = tx.EnqueueOutbox(ctx, domain.OutboxItem{IdempotencyKey: "k"})
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("expected failure, got %v", err)
	}
	if _, err := store.GetOrganization(context.Background(), "org_a"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("organization must be rolled back")
	}
	if len(store.OutboxItems()) != 0 {
		t.Fatal("outbox must be rolled back")
	}
}

// TestTxSaveLinkAndOutboxKeys covers link conflicts (EC-33) and outbox idempotency keys.
func TestTxSaveLinkAndOutboxKeys(t *testing.T) {
	store := New(nil)
	ref := domain.RecordRef{System: domain.SystemHubSpot, ObjectType: "company", ExternalID: "9001"}
	testCases := []struct {
		name        string
		run         func(ctx context.Context, tx domain.SyncTx) error
		expectedErr error
	}{
		{"first link", func(ctx context.Context, tx domain.SyncTx) error { return tx.SaveLink(ctx, "org_a", ref, "rule") }, nil},
		{"same link again", func(ctx context.Context, tx domain.SyncTx) error { return tx.SaveLink(ctx, "org_a", ref, "rule") }, nil},
		{"record owned by another id", func(ctx context.Context, tx domain.SyncTx) error { return tx.SaveLink(ctx, "org_b", ref, "rule") }, domain.ErrDuplicate},
		{"duplicate outbox key is ignored", func(ctx context.Context, tx domain.SyncTx) error {
			first, _ := tx.EnqueueOutbox(ctx, domain.OutboxItem{IdempotencyKey: "k"})
			second, _ := tx.EnqueueOutbox(ctx, domain.OutboxItem{IdempotencyKey: "k"})
			if !first || second {
				return errors.New("outbox key not enforced")
			}
			return nil
		}, nil},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if err := store.WithinTx(context.Background(), testCase.run); !errors.Is(err, testCase.expectedErr) {
				t.Fatalf("expected %v, got %v", testCase.expectedErr, err)
			}
		})
	}
}

// TestClaimOutboxOrder: lifecycle lane before bulk lane, and not before next_attempt_at.
func TestClaimOutboxOrder(t *testing.T) {
	clock := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	store := New(func() time.Time { return clock })
	_ = store.WithinTx(context.Background(), func(ctx context.Context, tx domain.SyncTx) error {
		_, _ = tx.EnqueueOutbox(ctx, domain.OutboxItem{IdempotencyKey: "bulk", Lane: domain.LaneBulk})
		_, _ = tx.EnqueueOutbox(ctx, domain.OutboxItem{IdempotencyKey: "later", Lane: domain.LaneLifecycle, NextAttemptAt: clock.Add(time.Hour)})
		_, _ = tx.EnqueueOutbox(ctx, domain.OutboxItem{IdempotencyKey: "life", Lane: domain.LaneLifecycle})
		return nil
	})
	claimed, _ := store.ClaimOutbox(context.Background(), time.Minute, 10)
	if len(claimed) != 2 || claimed[0].IdempotencyKey != "life" || claimed[1].IdempotencyKey != "bulk" {
		t.Fatalf("unexpected claim order: %+v", claimed)
	}
}

// TestDeadlineIsHonoured: an expired context fails fast, like a database call would.
func TestDeadlineIsHonoured(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New(nil).InsertInbox(ctx, domain.InboxItem{DedupeKey: "k"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled, got %v", err)
	}
}
