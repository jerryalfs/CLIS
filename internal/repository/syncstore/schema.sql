-- CILS sync state. Applied at start-up; every statement is idempotent (IF NOT EXISTS).
-- Uniqueness constraints carry the idempotency guarantees:
--   inbox.dedupe_key        the same vendor delivery is stored once           (EC-01)
--   outbox.idempotency_key  the same write or event is queued once
--   identity_link PK        a vendor record belongs to exactly one identity   (EC-33)

CREATE TABLE IF NOT EXISTS inbox (
    id            BIGSERIAL PRIMARY KEY,
    dedupe_key    TEXT        NOT NULL UNIQUE,
    source_system TEXT        NOT NULL,
    change        JSONB       NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'received',
    attempts      INT         NOT NULL DEFAULT 0,
    lease_until   TIMESTAMPTZ,
    last_error    TEXT,
    received_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS inbox_claim_idx ON inbox (status, id);

CREATE TABLE IF NOT EXISTS identity_link (
    system       TEXT        NOT NULL,
    object_type  TEXT        NOT NULL,
    external_id  TEXT        NOT NULL,
    canonical_id TEXT        NOT NULL,
    linked_by    TEXT        NOT NULL,
    linked_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (system, object_type, external_id)
);
CREATE INDEX IF NOT EXISTS identity_link_canonical_idx ON identity_link (canonical_id);

CREATE TABLE IF NOT EXISTS organization (
    id              TEXT PRIMARY KEY,
    primary_domain  TEXT,
    marketing_stage TEXT        NOT NULL DEFAULT '',
    body            JSONB       NOT NULL,
    version         BIGINT      NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS deal (
    id              TEXT PRIMARY KEY,
    organization_id TEXT        NOT NULL,
    source_version  BIGINT      NOT NULL,
    body            JSONB       NOT NULL,
    version         BIGINT      NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS deal_organization_idx ON deal (organization_id);

CREATE TABLE IF NOT EXISTS field_state (
    entity_id          TEXT   NOT NULL,
    field              TEXT   NOT NULL,
    system             TEXT   NOT NULL,
    last_seen_version  BIGINT NOT NULL DEFAULT 0,
    last_seen_value    TEXT   NOT NULL DEFAULT '',
    last_written_value TEXT   NOT NULL DEFAULT '',
    conflict_count     INT    NOT NULL DEFAULT 0,
    PRIMARY KEY (entity_id, field, system)
);

CREATE TABLE IF NOT EXISTS audit_log (
    id             BIGSERIAL PRIMARY KEY,
    canonical_id   TEXT        NOT NULL,
    at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    action         TEXT        NOT NULL,
    field          TEXT        NOT NULL DEFAULT '',
    before_value   TEXT        NOT NULL DEFAULT '',
    after_value    TEXT        NOT NULL DEFAULT '',
    rule_id        TEXT        NOT NULL DEFAULT '',
    system         TEXT        NOT NULL DEFAULT '',
    result         TEXT        NOT NULL DEFAULT '',
    correlation_id TEXT        NOT NULL DEFAULT '',
    detail         TEXT        NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS audit_log_canonical_idx ON audit_log (canonical_id, id);

CREATE TABLE IF NOT EXISTS outbox (
    id              BIGSERIAL PRIMARY KEY,
    kind            TEXT        NOT NULL,
    canonical_id    TEXT        NOT NULL,
    target_system   TEXT        NOT NULL DEFAULT '',
    payload         JSONB       NOT NULL,
    idempotency_key TEXT        NOT NULL UNIQUE,
    lane            INT         NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending',
    attempts        INT         NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    lease_until     TIMESTAMPTZ,
    last_error      TEXT,
    correlation_id  TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    done_at         TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS outbox_claim_idx ON outbox (status, lane, next_attempt_at, id);

CREATE TABLE IF NOT EXISTS review_case (
    id           BIGSERIAL PRIMARY KEY,
    canonical_id TEXT        NOT NULL DEFAULT '',
    kind         TEXT        NOT NULL,
    detail       TEXT        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'open',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
