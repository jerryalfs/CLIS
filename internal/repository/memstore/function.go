package memstore

import (
	"context"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// InsertInbox stores a change unless its dedupe key was seen before (EC-01).
func (store *Store) InsertInbox(ctx context.Context, item domain.InboxItem) (bool, error) {
	if err := alive(ctx); err != nil {
		return false, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if store.data.inboxKeys[item.DedupeKey] {
		return false, nil
	}
	item.ID = store.data.newID()
	item.Status = domain.InboxReceived
	store.data.inboxKeys[item.DedupeKey] = true
	store.data.inbox = append(store.data.inbox, &leasedInbox{item: item})
	return true, nil
}

// ClaimInbox leases the oldest change that is new, or whose previous lease expired (a crashed
// worker's item is picked up again; idempotency makes the redo safe).
func (store *Store) ClaimInbox(ctx context.Context, lease time.Duration) (domain.InboxItem, bool, error) {
	if err := alive(ctx); err != nil {
		return domain.InboxItem{}, false, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	now := store.now()
	for _, row := range store.data.inbox {
		expired := row.item.Status == domain.InboxProcessing && row.leaseUntil.Before(now)
		if row.item.Status == domain.InboxReceived || expired {
			row.item.Status = domain.InboxProcessing
			row.item.Attempts++
			row.leaseUntil = now.Add(lease)
			return row.item, true, nil
		}
	}
	return domain.InboxItem{}, false, nil
}

// ClaimOutbox leases due items, lowest lane first, then oldest first.
func (store *Store) ClaimOutbox(ctx context.Context, lease time.Duration, limit int) ([]domain.OutboxItem, error) {
	if err := alive(ctx); err != nil {
		return nil, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	now := store.now()
	var claimed []domain.OutboxItem
	for lane := domain.LaneConsent; lane <= domain.LaneBulk && len(claimed) < limit; lane++ {
		for _, row := range store.data.outbox {
			if len(claimed) >= limit {
				break
			}
			due := row.item.Status == domain.OutboxPending && !row.item.NextAttemptAt.After(now)
			expired := row.item.Status == domain.OutboxProcessing && row.leaseUntil.Before(now)
			if row.item.Lane == lane && (due || expired) {
				row.item.Status = domain.OutboxProcessing
				row.item.Attempts++
				row.leaseUntil = now.Add(lease)
				claimed = append(claimed, row.item)
			}
		}
	}
	return claimed, nil
}

// WithinTx runs fn under the store lock against the live tables, and restores a snapshot if fn
// fails, so a transaction is all-or-nothing like in Postgres.
func (store *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx domain.SyncTx) error) error {
	if err := alive(ctx); err != nil {
		return err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	snapshot := store.data.clone()
	if err := fn(ctx, &txStore{store: store}); err != nil {
		store.data = snapshot
		return err
	}
	return nil
}

// GetOrganization reads one organization outside a transaction.
func (store *Store) GetOrganization(ctx context.Context, canonicalID string) (domain.OrganizationState, error) {
	if err := alive(ctx); err != nil {
		return domain.OrganizationState{}, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	state, found := store.data.organizations[canonicalID]
	if !found {
		return domain.OrganizationState{}, domain.ErrNotFound
	}
	return state, nil
}

// LinkOf finds a canonical record's link in one system.
func (store *Store) LinkOf(ctx context.Context, canonicalID string, system domain.SystemName) (domain.RecordRef, bool, error) {
	if err := alive(ctx); err != nil {
		return domain.RecordRef{}, false, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	ref, found := store.data.linkOf(canonicalID, system)
	return ref, found, nil
}

// History returns one record's audit entries in the order they were written.
func (store *Store) History(ctx context.Context, canonicalID string) ([]domain.AuditEntry, error) {
	if err := alive(ctx); err != nil {
		return nil, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	var story []domain.AuditEntry
	for _, entry := range store.data.audit {
		if entry.CanonicalID == canonicalID {
			story = append(story, entry)
		}
	}
	return story, nil
}

// FieldState reads one field's sync state.
func (store *Store) FieldState(ctx context.Context, entityID, field string, system domain.SystemName) (domain.FieldState, bool, error) {
	if err := alive(ctx); err != nil {
		return domain.FieldState{}, false, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	state, found := store.data.fields[fieldKey{entityID, field, system}]
	return state, found, nil
}

// Health counts inbox and outbox rows by status and open review cases.
func (store *Store) Health(ctx context.Context) (domain.HealthCounts, error) {
	if err := alive(ctx); err != nil {
		return domain.HealthCounts{}, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	counts := domain.HealthCounts{Inbox: map[string]int{}, Outbox: map[string]int{}}
	for _, row := range store.data.inbox {
		counts.Inbox[string(row.item.Status)]++
	}
	for _, row := range store.data.outbox {
		counts.Outbox[string(row.item.Status)]++
	}
	for _, reviewCase := range store.data.reviews {
		if reviewCase.Status == "open" {
			counts.OpenReviews++
		}
	}
	return counts, nil
}

// ---- transaction methods (the caller already holds the store lock) ----

func (tx *txStore) LookupLink(ctx context.Context, ref domain.RecordRef) (string, bool, error) {
	canonicalID, found := tx.store.data.links[ref]
	return canonicalID, found, alive(ctx)
}

// SaveLink refuses to move a record to a different canonical id: that is an identity conflict
// for a steward, never a silent overwrite (EC-33).
func (tx *txStore) SaveLink(ctx context.Context, canonicalID string, ref domain.RecordRef, linkedBy string) error {
	if existing, found := tx.store.data.links[ref]; found && existing != canonicalID {
		return domain.ErrDuplicate
	}
	tx.store.data.links[ref] = canonicalID
	return alive(ctx)
}

func (tx *txStore) LockOrganization(ctx context.Context, canonicalID string) (domain.OrganizationState, error) {
	state, found := tx.store.data.organizations[canonicalID]
	if !found {
		return domain.OrganizationState{}, domain.ErrNotFound
	}
	return state, alive(ctx)
}

func (tx *txStore) SaveOrganization(ctx context.Context, state domain.OrganizationState) error {
	tx.store.data.organizations[state.Organization.ID] = state
	return alive(ctx)
}

func (tx *txStore) GetDeal(ctx context.Context, dealID string) (domain.DealState, bool, error) {
	state, found := tx.store.data.deals[dealID]
	return state, found, alive(ctx)
}

func (tx *txStore) SaveDeal(ctx context.Context, state domain.DealState) error {
	tx.store.data.deals[state.Deal.ID] = state
	return alive(ctx)
}

func (tx *txStore) DealOutcomes(ctx context.Context, organizationID string) ([]canonical.DealOutcome, error) {
	var outcomes []canonical.DealOutcome
	for _, state := range tx.store.data.deals {
		if state.Deal.OrganizationID == organizationID {
			outcomes = append(outcomes, state.Deal.Outcome)
		}
	}
	return outcomes, alive(ctx)
}

func (tx *txStore) GetFieldState(ctx context.Context, entityID, field string, system domain.SystemName) (domain.FieldState, bool, error) {
	state, found := tx.store.data.fields[fieldKey{entityID, field, system}]
	return state, found, alive(ctx)
}

func (tx *txStore) SaveFieldState(ctx context.Context, state domain.FieldState) error {
	tx.store.data.fields[fieldKey{state.EntityID, state.Field, state.System}] = state
	return alive(ctx)
}

func (tx *txStore) AppendAudit(ctx context.Context, entry domain.AuditEntry) error {
	entry.ID = tx.store.data.newID()
	if entry.At.IsZero() {
		entry.At = tx.store.now()
	}
	tx.store.data.audit = append(tx.store.data.audit, entry)
	return alive(ctx)
}

// EnqueueOutbox ignores a second item with the same idempotency key, so reprocessing a change
// can never queue the same write twice.
func (tx *txStore) EnqueueOutbox(ctx context.Context, item domain.OutboxItem) (bool, error) {
	if tx.store.data.outboxKeys[item.IdempotencyKey] {
		return false, alive(ctx)
	}
	item.ID = tx.store.data.newID()
	item.Status = domain.OutboxPending
	if item.NextAttemptAt.IsZero() {
		item.NextAttemptAt = tx.store.now()
	}
	tx.store.data.outboxKeys[item.IdempotencyKey] = true
	tx.store.data.outbox = append(tx.store.data.outbox, &leasedOutbox{item: item})
	return true, alive(ctx)
}

func (tx *txStore) OpenReview(ctx context.Context, reviewCase domain.ReviewCase) error {
	reviewCase.ID = tx.store.data.newID()
	reviewCase.Status = "open"
	reviewCase.CreatedAt = tx.store.now()
	tx.store.data.reviews = append(tx.store.data.reviews, reviewCase)
	return alive(ctx)
}

func (tx *txStore) FinishInbox(ctx context.Context, inboxID int64, status domain.InboxStatus, detail string) error {
	for _, row := range tx.store.data.inbox {
		if row.item.ID == inboxID {
			row.item.Status = status
			return alive(ctx)
		}
	}
	return domain.ErrNotFound
}

func (tx *txStore) CompleteOutbox(ctx context.Context, completion domain.OutboxCompletion) error {
	for _, row := range tx.store.data.outbox {
		if row.item.ID == completion.ID {
			row.item.Status = completion.Status
			row.item.LastError = completion.LastError
			if !completion.NextAttemptAt.IsZero() {
				row.item.NextAttemptAt = completion.NextAttemptAt
			}
			return alive(ctx)
		}
	}
	return domain.ErrNotFound
}

// OutboxItems lists the outbox for tests and the dev console.
func (store *Store) OutboxItems() []domain.OutboxItem {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	items := make([]domain.OutboxItem, 0, len(store.data.outbox))
	for _, row := range store.data.outbox {
		items = append(items, row.item)
	}
	return items
}
