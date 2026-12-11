package domain

import (
	"context"

	"github.com/jery/cils/internal/domain/canonical"
)

// This file lists EVERY usecase capability the delivery layer may call. Implementations live in
// internal/usecase/* and orchestrate only: load, call the pure domain rules, save, queue work.
// Business rules live in this package; parsing lives at the edges (delivery and adapters).

// IntakeUsecase stores vendor deliveries in the inbox. The vendor is acknowledged only after
// the inbox commit, so a crash never loses a change.
type IntakeUsecase interface {
	Accept(ctx context.Context, system SystemName, rawPayload []byte) (IntakeResult, error)
}

// InboundUsecase applies one stored change per call, in one transaction.
type InboundUsecase interface {
	ProcessNext(ctx context.Context) (processed bool, err error)
}

// OutboundUsecase dispatches one batch of due outbox items per call.
type OutboundUsecase interface {
	DispatchBatch(ctx context.Context) (claimed int, err error)
}

// IdentityUsecase resolves a canonical organization to its record in the marketing system.
type IdentityUsecase interface {
	ResolveMarketingOrganization(ctx context.Context, organization canonical.Organization, correlationID string) (MatchResolution, error)
}

// QueryUsecase serves reads for consumers and operators from the PBC's own store, never from
// the vendors, which protects their shared API allowances.
type QueryUsecase interface {
	GetOrganization(ctx context.Context, canonicalID string) (canonical.Organization, error)
	History(ctx context.Context, canonicalID string) ([]AuditEntry, error)
	Explain(ctx context.Context, canonicalID, field string, system SystemName) (Explanation, error)
	Health(ctx context.Context) (HealthCounts, error)
}
