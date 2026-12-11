package domain

import (
	"context"
	"time"

	"github.com/jery/cils/internal/domain/canonical"
)

// This file lists EVERY storage and vendor capability a usecase may call. Implementations live
// in internal/repository/* and import only this package; internal/app checks at compile time
// that each one satisfies its interface.
//
// Context rule: every method takes the caller's context. Deadlines are created in the delivery
// layer (HTTP request timeout, worker job timeout); implementations only narrow them with their
// own configured timeout (store query, store transaction, vendor call), never replace them.

// Clock returns the current time; injected so tests control backoff and leases.
type Clock interface {
	Now() time.Time
}

// ChangeDecoder translates one raw vendor delivery into canonical changes (anti-corruption
// layer). Raw vendor payloads never travel further than the adapter that implements this.
type ChangeDecoder interface {
	DecodeChanges(ctx context.Context, rawPayload []byte) ([]Change, error)
}

// SyncStore is the PBC's own state (Postgres in production, memory for tests and demos).
// Writes that must stay consistent go through WithinTx.
type SyncStore interface {
	// ---- inbox: every vendor change is stored before it is processed ----

	// InsertInbox stores a change unless its dedupe key exists; inserted=false means duplicate.
	InsertInbox(ctx context.Context, item InboxItem) (inserted bool, err error)
	// ClaimInbox leases the oldest unprocessed change, skipping rows another worker holds.
	ClaimInbox(ctx context.Context, lease time.Duration) (InboxItem, bool, error)

	// ---- outbox: every pending vendor write and event ----

	// ClaimOutbox leases due items in lane order, skipping rows another worker holds.
	ClaimOutbox(ctx context.Context, lease time.Duration, limit int) ([]OutboxItem, error)

	// ---- transactions ----

	// WithinTx runs work in one transaction: all its writes commit together or not at all.
	WithinTx(ctx context.Context, work func(ctx context.Context, tx SyncTx) error) error

	// ---- reads (no lock) ----

	GetOrganization(ctx context.Context, canonicalID string) (OrganizationState, error)
	// LinkOf returns the record a canonical id is linked to in one system; the adapter that
	// created the link chose its object type, so callers never name vendor objects.
	LinkOf(ctx context.Context, canonicalID string, system SystemName) (RecordRef, bool, error)
	History(ctx context.Context, canonicalID string) ([]AuditEntry, error)
	FieldState(ctx context.Context, entityID, field string, system SystemName) (FieldState, bool, error)
	Health(ctx context.Context) (HealthCounts, error)
}

// SyncTx is what one transaction can do, grouped by aggregate.
type SyncTx interface {
	// ---- identity links (cross-reference) ----

	LookupLink(ctx context.Context, ref RecordRef) (canonicalID string, found bool, err error)
	// SaveLink returns ErrDuplicate if the record is already linked to another id.
	SaveLink(ctx context.Context, canonicalID string, ref RecordRef, linkedBy string) error

	// ---- organizations ----

	// LockOrganization reads an organization and holds its row lock until commit, so changes
	// to one organization are applied one at a time.
	LockOrganization(ctx context.Context, canonicalID string) (OrganizationState, error)
	SaveOrganization(ctx context.Context, state OrganizationState) error

	// ---- deals ----

	GetDeal(ctx context.Context, dealID string) (DealState, bool, error)
	SaveDeal(ctx context.Context, state DealState) error
	DealOutcomes(ctx context.Context, organizationID string) ([]canonical.DealOutcome, error)

	// ---- field state (stale and echo detection) ----

	GetFieldState(ctx context.Context, entityID, field string, system SystemName) (FieldState, bool, error)
	SaveFieldState(ctx context.Context, state FieldState) error

	// ---- audit, outbox, review, inbox status ----

	AppendAudit(ctx context.Context, entry AuditEntry) error
	// EnqueueOutbox ignores an item whose idempotency key exists; enqueued=false means it did.
	EnqueueOutbox(ctx context.Context, item OutboxItem) (enqueued bool, err error)
	CompleteOutbox(ctx context.Context, completion OutboxCompletion) error
	OpenReview(ctx context.Context, reviewCase ReviewCase) error
	FinishInbox(ctx context.Context, inboxID int64, status InboxStatus, detail string) error
}

// MarketingSystem is what usecases need from the marketing tool (HubSpot today). A second tool
// would implement the same interface; no usecase would change.
type MarketingSystem interface {
	// System names the tool, used to find its records in the identity cross-reference.
	System() SystemName
	FindOrganizationsByDomain(ctx context.Context, domain string) ([]RecordRef, error)
	// UpsertOrganization creates or updates by our canonical id, so a retry after a timeout
	// updates the record the first attempt created instead of duplicating it (EC-13).
	UpsertOrganization(ctx context.Context, organization canonical.Organization) (RecordRef, error)
	SetLifecycleStage(ctx context.Context, ref RecordRef, stage canonical.LifecycleStage) error
}

// EventPublisher delivers canonical events to the event bus (a log publisher in the slice).
type EventPublisher interface {
	Publish(ctx context.Context, event canonical.Event) error
}
