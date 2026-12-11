package identity

import (
	"context"

	"github.com/jery/cils/internal/domain"
)

// saveLink stores the new link and its audit line in one transaction, so the record history
// always explains why two records are considered the same.
func (resolver *Usecase) saveLink(ctx context.Context, canonicalID string, resolution domain.MatchResolution, correlationID string) error {
	return resolver.store.WithinTx(ctx, func(ctx context.Context, tx domain.SyncTx) error {
		if err := tx.SaveLink(ctx, canonicalID, resolution.Ref, "rule:"+string(resolution.Outcome)); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, domain.AuditEntry{
			CanonicalID: canonicalID, Action: domain.AuditIdentityLinked, System: resolution.Ref.System,
			Result: string(resolution.Outcome), CorrelationID: correlationID,
			Detail: "linked to " + resolution.Ref.ObjectType + " " + resolution.Ref.ExternalID,
		})
	})
}
