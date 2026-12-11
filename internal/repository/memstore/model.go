package memstore

import (
	"time"

	"github.com/jery/cils/internal/domain"
)

// fieldKey identifies one field state row.
type fieldKey struct {
	entityID string
	field    string
	system   domain.SystemName
}

// leasedInbox and leasedOutbox add the lease deadline the usecase types do not carry.
type leasedInbox struct {
	item       domain.InboxItem
	leaseUntil time.Time
}

type leasedOutbox struct {
	item       domain.OutboxItem
	leaseUntil time.Time
}

// tables is the whole state; cloned at the start of each transaction for rollback.
type tables struct {
	nextID        int64
	inbox         []*leasedInbox
	inboxKeys     map[string]bool
	links         map[domain.RecordRef]string
	organizations map[string]domain.OrganizationState
	deals         map[string]domain.DealState
	fields        map[fieldKey]domain.FieldState
	audit         []domain.AuditEntry
	outbox        []*leasedOutbox
	outboxKeys    map[string]bool
	reviews       []domain.ReviewCase
}

// txStore is the domain.SyncTx view of a transaction in progress.
type txStore struct {
	store *Store
}
