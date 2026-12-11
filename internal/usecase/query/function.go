package query

import (
	"context"
	"fmt"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// GetOrganization returns the canonical organization.
func (reader *Usecase) GetOrganization(ctx context.Context, canonicalID string) (canonical.Organization, error) {
	state, err := reader.store.GetOrganization(ctx, canonicalID)
	return state.Organization, err
}

// History returns a record's audit trail, oldest first.
func (reader *Usecase) History(ctx context.Context, canonicalID string) ([]domain.AuditEntry, error) {
	if _, err := reader.store.GetOrganization(ctx, canonicalID); err != nil {
		return nil, err
	}
	return reader.store.History(ctx, canonicalID)
}

// Health returns queue counts.
func (reader *Usecase) Health(ctx context.Context) (domain.HealthCounts, error) {
	return reader.store.Health(ctx)
}

// Explain gathers the four facts behind "why is this field different in that system?" and lets
// the domain phrase the answer.
func (reader *Usecase) Explain(ctx context.Context, canonicalID, field string, system domain.SystemName) (domain.Explanation, error) {
	ownerRule, supported := domain.OwnerRuleFor(field)
	if !supported {
		return domain.Explanation{}, fmt.Errorf("%w: field %q is not explainable in this slice", domain.ErrInvalid, field)
	}
	state, err := reader.store.GetOrganization(ctx, canonicalID)
	if err != nil {
		return domain.Explanation{}, err
	}
	fieldState, _, err := reader.store.FieldState(ctx, canonicalID, field, system)
	if err != nil {
		return domain.Explanation{}, err
	}
	explanation := domain.Explanation{CanonicalID: canonicalID, Field: field, System: string(system), OwnerRule: ownerRule,
		CanonicalValue: string(state.Organization.Lifecycle.Stage), LastWrittenValue: fieldState.LastWrittenValue,
		LastSeenValue: fieldState.LastSeenValue, ConflictCount: fieldState.ConflictCount}
	explanation.Summary = explanation.Summarize()
	return explanation, nil
}
