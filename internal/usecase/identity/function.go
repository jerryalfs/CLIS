package identity

import (
	"context"
	"errors"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// ResolveMarketingOrganization returns the marketing-system record for an organization:
//
//  1. an existing cross-reference link wins (identity is sticky once decided)
//  2. no domain: no automatic match (EC-26), a steward decides
//  3. search by normalized domain, then domain.ClassifyCandidates decides: create, link, or
//     ambiguous (EC-24); creating is an upsert by our id, so retries cannot duplicate (EC-13)
//  4. a found record already linked to another organization is a conflict for a steward (EC-33)
//
// Vendor errors are returned unchanged (already canonical classes) for the caller to retry.
func (resolver *Usecase) ResolveMarketingOrganization(ctx context.Context, organization canonical.Organization, correlationID string) (domain.MatchResolution, error) {
	system := resolver.marketing.System()
	ref, found, err := resolver.store.LinkOf(ctx, organization.ID, system)
	if err != nil {
		return domain.MatchResolution{}, err
	}
	if found {
		return domain.MatchResolution{Ref: ref, Outcome: domain.MatchLinked}, nil
	}
	if organization.PrimaryDomain == "" {
		return domain.MatchResolution{Outcome: domain.MatchNoKey}, nil
	}
	candidates, err := resolver.marketing.FindOrganizationsByDomain(ctx, organization.PrimaryDomain)
	if err != nil {
		return domain.MatchResolution{}, err
	}
	resolution := domain.MatchResolution{Candidates: len(candidates), Outcome: domain.ClassifyCandidates(len(candidates))}
	switch resolution.Outcome {
	case domain.MatchCreate:
		if resolution.Ref, err = resolver.marketing.UpsertOrganization(ctx, organization); err != nil {
			return domain.MatchResolution{}, err
		}
	case domain.MatchByDomain:
		resolution.Ref = candidates[0]
	default:
		return resolution, nil
	}
	if err := resolver.saveLink(ctx, organization.ID, resolution, correlationID); err != nil {
		if errors.Is(err, domain.ErrDuplicate) {
			return domain.MatchResolution{Outcome: domain.MatchLinkConflict, Candidates: resolution.Candidates}, nil
		}
		return domain.MatchResolution{}, err
	}
	return resolution, nil
}
