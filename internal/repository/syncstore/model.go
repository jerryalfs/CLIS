package syncstore

import (
	"context"
	"database/sql"
	"time"

	"github.com/jery/cils/internal/domain/canonical"
)

// querier is satisfied by *sql.DB and *sql.Tx, so each statement is written once and used both
// inside and outside transactions.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// txStore is the domain.SyncTx view of one open transaction.
type txStore struct {
	tx           *sql.Tx
	queryTimeout time.Duration
}

// outboxPayload is what the outbox payload JSONB column holds.
type outboxPayload struct {
	Stage canonical.LifecycleStage `json:"stage,omitempty"`
	Event *canonical.Event         `json:"event,omitempty"`
}

// SQL statements. Kept as named constants so a check script can PREPARE every one of them
// against a real Postgres (see scripts/sql_check.sh).
const (
	sqlInsertInbox = `INSERT INTO inbox (dedupe_key, source_system, change) VALUES ($1, $2, $3)
ON CONFLICT (dedupe_key) DO NOTHING`

	// Claim the oldest new item, or one whose lease expired (its worker died). SKIP LOCKED makes
	// parallel workers take different rows instead of waiting on each other.
	sqlClaimInbox = `UPDATE inbox SET status = 'processing', attempts = attempts + 1,
    lease_until = now() + make_interval(secs => $1)
WHERE id = (
    SELECT id FROM inbox
    WHERE status = 'received' OR (status = 'processing' AND lease_until < now())
    ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING id, dedupe_key, source_system, change, attempts`

	sqlClaimOutbox = `UPDATE outbox SET status = 'processing', attempts = attempts + 1,
    lease_until = now() + make_interval(secs => $1)
WHERE id IN (
    SELECT id FROM outbox
    WHERE (status = 'pending' AND next_attempt_at <= now())
       OR (status = 'processing' AND lease_until < now())
    ORDER BY lane, id LIMIT $2 FOR UPDATE SKIP LOCKED)
RETURNING id, kind, canonical_id, target_system, payload, idempotency_key, lane, attempts, correlation_id`

	sqlGetOrganization  = `SELECT body, marketing_stage FROM organization WHERE id = $1`
	sqlLockOrganization = `SELECT body, marketing_stage FROM organization WHERE id = $1 FOR UPDATE`
	sqlSaveOrganization = `INSERT INTO organization (id, primary_domain, marketing_stage, body, version, updated_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (id) DO UPDATE SET primary_domain = EXCLUDED.primary_domain, marketing_stage = EXCLUDED.marketing_stage,
    body = EXCLUDED.body, version = EXCLUDED.version, updated_at = now()`

	sqlGetDeal  = `SELECT body, source_version FROM deal WHERE id = $1`
	sqlSaveDeal = `INSERT INTO deal (id, organization_id, source_version, body, version, updated_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (id) DO UPDATE SET organization_id = EXCLUDED.organization_id, source_version = EXCLUDED.source_version,
    body = EXCLUDED.body, version = EXCLUDED.version, updated_at = now()`
	sqlDealOutcomes = `SELECT body->>'outcome' FROM deal WHERE organization_id = $1`

	sqlLookupLink = `SELECT canonical_id FROM identity_link WHERE system = $1 AND object_type = $2 AND external_id = $3`
	sqlLinkOf     = `SELECT object_type, external_id FROM identity_link WHERE canonical_id = $1 AND system = $2
ORDER BY linked_at, external_id LIMIT 1`
	sqlSaveLink = `INSERT INTO identity_link (system, object_type, external_id, canonical_id, linked_by)
VALUES ($1, $2, $3, $4, $5) ON CONFLICT (system, object_type, external_id) DO NOTHING`

	sqlGetFieldState = `SELECT last_seen_version, last_seen_value, last_written_value, conflict_count
FROM field_state WHERE entity_id = $1 AND field = $2 AND system = $3`
	sqlSaveFieldState = `INSERT INTO field_state (entity_id, field, system, last_seen_version, last_seen_value, last_written_value, conflict_count)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (entity_id, field, system) DO UPDATE SET last_seen_version = EXCLUDED.last_seen_version,
    last_seen_value = EXCLUDED.last_seen_value, last_written_value = EXCLUDED.last_written_value,
    conflict_count = EXCLUDED.conflict_count`

	sqlAppendAudit = `INSERT INTO audit_log (canonical_id, at, action, field, before_value, after_value, rule_id, system, result, correlation_id, detail)
VALUES ($1, COALESCE($2, now()), $3, $4, $5, $6, $7, $8, $9, $10, $11)`
	sqlHistory = `SELECT id, canonical_id, at, action, field, before_value, after_value, rule_id, system, result, correlation_id, detail
FROM audit_log WHERE canonical_id = $1 ORDER BY id`

	sqlEnqueueOutbox = `INSERT INTO outbox (kind, canonical_id, target_system, payload, idempotency_key, lane, next_attempt_at, correlation_id)
VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7, now()), $8) ON CONFLICT (idempotency_key) DO NOTHING`
	sqlCompleteOutbox = `UPDATE outbox SET status = $2::text, next_attempt_at = COALESCE($3, next_attempt_at),
    last_error = NULLIF($4, ''), lease_until = NULL,
    done_at = CASE WHEN $2::text = 'done' THEN now() ELSE done_at END
WHERE id = $1`

	sqlOpenReview  = `INSERT INTO review_case (canonical_id, kind, detail) VALUES ($1, $2, $3)`
	sqlFinishInbox = `UPDATE inbox SET status = $2, last_error = NULLIF($3, ''), lease_until = NULL, processed_at = now() WHERE id = $1`

	sqlInboxCounts  = `SELECT status, count(*) FROM inbox GROUP BY status`
	sqlOutboxCounts = `SELECT status, count(*) FROM outbox GROUP BY status`
	sqlOpenReviews  = `SELECT count(*) FROM review_case WHERE status = 'open'`
)
