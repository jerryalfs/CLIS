package syncstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// Migrate applies schema.sql. Every statement is IF NOT EXISTS, so running it on each start-up
// is safe; a migration tool is a production follow-up.
func (store *Store) Migrate(ctx context.Context) error {
	ctx, cancel := bounded(ctx, store.txTimeout)
	defer cancel()
	_, err := store.db.ExecContext(ctx, schemaSQL)
	return err
}

// InsertInbox stores a change unless its dedupe key exists. The UNIQUE constraint decides, so
// two concurrent deliveries of the same event cannot both insert (EC-01, EC-09).
func (store *Store) InsertInbox(ctx context.Context, item domain.InboxItem) (bool, error) {
	ctx, cancel := bounded(ctx, store.queryTimeout)
	defer cancel()
	change, err := json.Marshal(item.Change)
	if err != nil {
		return false, err
	}
	result, err := store.db.ExecContext(ctx, sqlInsertInbox, item.DedupeKey, string(item.System), change)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected == 1, err
}

// ClaimInbox leases one item (see sqlClaimInbox).
func (store *Store) ClaimInbox(ctx context.Context, lease time.Duration) (domain.InboxItem, bool, error) {
	ctx, cancel := bounded(ctx, store.queryTimeout)
	defer cancel()
	var item domain.InboxItem
	var system string
	var change []byte
	err := store.db.QueryRowContext(ctx, sqlClaimInbox, lease.Seconds()).Scan(&item.ID, &item.DedupeKey, &system, &change, &item.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.InboxItem{}, false, nil
	}
	if err != nil {
		return domain.InboxItem{}, false, err
	}
	item.System, item.Status = domain.SystemName(system), domain.InboxProcessing
	return item, true, json.Unmarshal(change, &item.Change)
}

// ClaimOutbox leases up to limit due items (see sqlClaimOutbox).
func (store *Store) ClaimOutbox(ctx context.Context, lease time.Duration, limit int) ([]domain.OutboxItem, error) {
	ctx, cancel := bounded(ctx, store.queryTimeout)
	defer cancel()
	rows, err := store.db.QueryContext(ctx, sqlClaimOutbox, lease.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	return scanOutbox(rows)
}

// WithinTx runs fn in one database transaction bounded by txTimeout. Any error, or a panic,
// rolls everything back; only a nil return commits.
func (store *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx domain.SyncTx) error) (err error) {
	ctx, cancel := bounded(ctx, store.txTimeout)
	defer cancel()
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = tx.Rollback()
			panic(recovered)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = fn(ctx, &txStore{tx: tx, queryTimeout: store.queryTimeout}); err != nil {
		return err
	}
	return tx.Commit()
}

// GetOrganization reads one organization without locking.
func (store *Store) GetOrganization(ctx context.Context, canonicalID string) (domain.OrganizationState, error) {
	ctx, cancel := bounded(ctx, store.queryTimeout)
	defer cancel()
	return loadOrganization(ctx, store.db, sqlGetOrganization, canonicalID)
}

// LinkOf finds a canonical record's link in one system.
func (store *Store) LinkOf(ctx context.Context, canonicalID string, system domain.SystemName) (domain.RecordRef, bool, error) {
	ctx, cancel := bounded(ctx, store.queryTimeout)
	defer cancel()
	return linkOf(ctx, store.db, canonicalID, system)
}

// History returns one record's audit trail in write order.
func (store *Store) History(ctx context.Context, canonicalID string) ([]domain.AuditEntry, error) {
	ctx, cancel := bounded(ctx, store.queryTimeout)
	defer cancel()
	rows, err := store.db.QueryContext(ctx, sqlHistory, canonicalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var story []domain.AuditEntry
	for rows.Next() {
		var entry domain.AuditEntry
		var action, system string
		if err := rows.Scan(&entry.ID, &entry.CanonicalID, &entry.At, &action, &entry.Field, &entry.Before, &entry.After,
			&entry.RuleID, &system, &entry.Result, &entry.CorrelationID, &entry.Detail); err != nil {
			return nil, err
		}
		entry.Action, entry.System = domain.AuditAction(action), domain.SystemName(system)
		story = append(story, entry)
	}
	return story, rows.Err()
}

// FieldState reads one field's sync state.
func (store *Store) FieldState(ctx context.Context, entityID, field string, system domain.SystemName) (domain.FieldState, bool, error) {
	ctx, cancel := bounded(ctx, store.queryTimeout)
	defer cancel()
	return fieldState(ctx, store.db, entityID, field, system)
}

// Health counts queue rows by status.
func (store *Store) Health(ctx context.Context) (domain.HealthCounts, error) {
	ctx, cancel := bounded(ctx, store.queryTimeout)
	defer cancel()
	inbox, err := countByStatus(ctx, store.db, sqlInboxCounts)
	if err != nil {
		return domain.HealthCounts{}, err
	}
	outbox, err := countByStatus(ctx, store.db, sqlOutboxCounts)
	if err != nil {
		return domain.HealthCounts{}, err
	}
	counts := domain.HealthCounts{Inbox: inbox, Outbox: outbox}
	return counts, store.db.QueryRowContext(ctx, sqlOpenReviews).Scan(&counts.OpenReviews)
}

// ---- transaction methods ----

func (tx *txStore) LookupLink(ctx context.Context, ref domain.RecordRef) (string, bool, error) {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	var canonicalID string
	err := tx.tx.QueryRowContext(ctx, sqlLookupLink, string(ref.System), ref.ObjectType, ref.ExternalID).Scan(&canonicalID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return canonicalID, err == nil, err
}

// SaveLink inserts the link, or confirms it already points to the same id. If another
// transaction linked the same record concurrently, Postgres makes this insert wait for it, then
// DO NOTHING; the follow-up read sees the committed owner, so a conflict is always detected.
func (tx *txStore) SaveLink(ctx context.Context, canonicalID string, ref domain.RecordRef, linkedBy string) error {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	result, err := tx.tx.ExecContext(ctx, sqlSaveLink, string(ref.System), ref.ObjectType, ref.ExternalID, canonicalID, linkedBy)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 1 {
		return err
	}
	var owner string
	if err := tx.tx.QueryRowContext(ctx, sqlLookupLink, string(ref.System), ref.ObjectType, ref.ExternalID).Scan(&owner); err != nil {
		return err
	}
	if owner != canonicalID {
		return domain.ErrDuplicate
	}
	return nil
}

// LockOrganization reads with FOR UPDATE: the row stays locked until commit, so two workers
// cannot apply changes to one organization at the same time (DESIGN 6).
func (tx *txStore) LockOrganization(ctx context.Context, canonicalID string) (domain.OrganizationState, error) {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	return loadOrganization(ctx, tx.tx, sqlLockOrganization, canonicalID)
}

func (tx *txStore) SaveOrganization(ctx context.Context, state domain.OrganizationState) error {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	body, err := json.Marshal(state.Organization)
	if err != nil {
		return err
	}
	organization := state.Organization
	_, err = tx.tx.ExecContext(ctx, sqlSaveOrganization, organization.ID, organization.PrimaryDomain, string(state.MarketingStage), body, organization.Version)
	return err
}

func (tx *txStore) GetDeal(ctx context.Context, dealID string) (domain.DealState, bool, error) {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	var body []byte
	var state domain.DealState
	err := tx.tx.QueryRowContext(ctx, sqlGetDeal, dealID).Scan(&body, &state.SourceVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DealState{}, false, nil
	}
	if err != nil {
		return domain.DealState{}, false, err
	}
	return state, true, json.Unmarshal(body, &state.Deal)
}

func (tx *txStore) SaveDeal(ctx context.Context, state domain.DealState) error {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	body, err := json.Marshal(state.Deal)
	if err != nil {
		return err
	}
	_, err = tx.tx.ExecContext(ctx, sqlSaveDeal, state.Deal.ID, state.Deal.OrganizationID, state.SourceVersion, body, state.Deal.Version)
	return err
}

func (tx *txStore) DealOutcomes(ctx context.Context, organizationID string) ([]canonical.DealOutcome, error) {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	rows, err := tx.tx.QueryContext(ctx, sqlDealOutcomes, organizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var outcomes []canonical.DealOutcome
	for rows.Next() {
		var outcome string
		if err := rows.Scan(&outcome); err != nil {
			return nil, err
		}
		outcomes = append(outcomes, canonical.DealOutcome(outcome))
	}
	return outcomes, rows.Err()
}

func (tx *txStore) GetFieldState(ctx context.Context, entityID, field string, system domain.SystemName) (domain.FieldState, bool, error) {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	return fieldState(ctx, tx.tx, entityID, field, system)
}

func (tx *txStore) SaveFieldState(ctx context.Context, state domain.FieldState) error {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	_, err := tx.tx.ExecContext(ctx, sqlSaveFieldState, state.EntityID, state.Field, string(state.System),
		state.LastSeenVersion, state.LastSeenValue, state.LastWrittenValue, state.ConflictCount)
	return err
}

func (tx *txStore) AppendAudit(ctx context.Context, entry domain.AuditEntry) error {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	_, err := tx.tx.ExecContext(ctx, sqlAppendAudit, entry.CanonicalID, nullTime(entry.At), string(entry.Action), entry.Field,
		entry.Before, entry.After, entry.RuleID, string(entry.System), entry.Result, entry.CorrelationID, entry.Detail)
	return err
}

// EnqueueOutbox relies on the UNIQUE idempotency_key: a second identical item is a no-op.
func (tx *txStore) EnqueueOutbox(ctx context.Context, item domain.OutboxItem) (bool, error) {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	payload, err := json.Marshal(outboxPayload{Stage: item.Stage, Event: item.Event})
	if err != nil {
		return false, err
	}
	result, err := tx.tx.ExecContext(ctx, sqlEnqueueOutbox, string(item.Kind), item.CanonicalID, string(item.TargetSystem), payload,
		item.IdempotencyKey, item.Lane, nullTime(item.NextAttemptAt), item.CorrelationID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected == 1, err
}

func (tx *txStore) OpenReview(ctx context.Context, reviewCase domain.ReviewCase) error {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	_, err := tx.tx.ExecContext(ctx, sqlOpenReview, reviewCase.CanonicalID, reviewCase.Kind, reviewCase.Detail)
	return err
}

func (tx *txStore) FinishInbox(ctx context.Context, inboxID int64, status domain.InboxStatus, detail string) error {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	_, err := tx.tx.ExecContext(ctx, sqlFinishInbox, inboxID, string(status), detail)
	return err
}

func (tx *txStore) CompleteOutbox(ctx context.Context, completion domain.OutboxCompletion) error {
	ctx, cancel := bounded(ctx, tx.queryTimeout)
	defer cancel()
	_, err := tx.tx.ExecContext(ctx, sqlCompleteOutbox, completion.ID, string(completion.Status), nullTime(completion.NextAttemptAt), completion.LastError)
	return err
}
