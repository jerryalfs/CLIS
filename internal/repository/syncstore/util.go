package syncstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// bounded narrows the caller's deadline to the configured per-statement timeout.
func bounded(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, timeout)
}

// nullTime maps a zero time to SQL NULL so COALESCE can use the database clock.
func nullTime(value time.Time) sql.NullTime {
	return sql.NullTime{Time: value, Valid: !value.IsZero()}
}

// loadOrganization reads (and optionally row-locks) one organization.
func loadOrganization(ctx context.Context, db querier, statement, canonicalID string) (domain.OrganizationState, error) {
	var body []byte
	var marketingStage string
	err := db.QueryRowContext(ctx, statement, canonicalID).Scan(&body, &marketingStage)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OrganizationState{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.OrganizationState{}, err
	}
	state := domain.OrganizationState{MarketingStage: canonical.LifecycleStage(marketingStage)}
	return state, json.Unmarshal(body, &state.Organization)
}

// linkOf finds a canonical record's link in one system.
func linkOf(ctx context.Context, db querier, canonicalID string, system domain.SystemName) (domain.RecordRef, bool, error) {
	ref := domain.RecordRef{System: system}
	err := db.QueryRowContext(ctx, sqlLinkOf, canonicalID, string(system)).Scan(&ref.ObjectType, &ref.ExternalID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RecordRef{}, false, nil
	}
	return ref, err == nil, err
}

// fieldState reads one field's sync state; a missing row is an empty state.
func fieldState(ctx context.Context, db querier, entityID, field string, system domain.SystemName) (domain.FieldState, bool, error) {
	state := domain.FieldState{EntityID: entityID, Field: field, System: system}
	err := db.QueryRowContext(ctx, sqlGetFieldState, entityID, field, string(system)).
		Scan(&state.LastSeenVersion, &state.LastSeenValue, &state.LastWrittenValue, &state.ConflictCount)
	if errors.Is(err, sql.ErrNoRows) {
		return state, false, nil
	}
	return state, err == nil, err
}

// countByStatus runs a "status, count" query into a map.
func countByStatus(ctx context.Context, db querier, statement string) (map[string]int, error) {
	rows, err := db.QueryContext(ctx, statement)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		counts[status] = count
	}
	return counts, rows.Err()
}

// scanOutbox reads claimed outbox rows and restores lane-then-id order, because Postgres does
// not guarantee the order of UPDATE ... RETURNING rows.
func scanOutbox(rows *sql.Rows) ([]domain.OutboxItem, error) {
	defer rows.Close()
	var items []domain.OutboxItem
	for rows.Next() {
		var item domain.OutboxItem
		var kind, targetSystem string
		var payload []byte
		if err := rows.Scan(&item.ID, &kind, &item.CanonicalID, &targetSystem, &payload, &item.IdempotencyKey, &item.Lane, &item.Attempts, &item.CorrelationID); err != nil {
			return nil, err
		}
		var decoded outboxPayload
		if err := json.Unmarshal(payload, &decoded); err != nil {
			return nil, err
		}
		item.Kind, item.TargetSystem, item.Stage, item.Event = domain.OutboxKind(kind), domain.SystemName(targetSystem), decoded.Stage, decoded.Event
		item.Status = domain.OutboxProcessing
		items = append(items, item)
	}
	sort.Slice(items, func(left, right int) bool {
		if items[left].Lane != items[right].Lane {
			return items[left].Lane < items[right].Lane
		}
		return items[left].ID < items[right].ID
	})
	return items, rows.Err()
}
