package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
	"github.com/jery/cils/internal/repository/hubspot"
	"github.com/jery/cils/internal/repository/memstore"
	"github.com/jery/cils/internal/repository/syncstore"
)

// buildStore picks the store from config.store.driver. Postgres: connect within tx_timeout,
// then apply the schema.
func (application *App) buildStore(ctx context.Context) (domain.SyncStore, error) {
	storeConfig := application.config.Store
	if storeConfig.Driver == "memory" {
		return memstore.New(time.Now), nil
	}
	db, err := syncstore.Open(ctx, storeConfig.PostgresDSN, storeConfig.MaxOpenConns, storeConfig.TxTimeout.Duration)
	if err != nil {
		return nil, err
	}
	application.closers = append(application.closers, db.Close)
	store := syncstore.New(db, storeConfig.QueryTimeout.Duration, storeConfig.TxTimeout.Duration)
	if err := store.Migrate(ctx); err != nil {
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return store, nil
}

// seedOrganization is one invented organization for the demo. No real customer data.
// hubspotCompanyID is set when the initial load already linked the HubSpot company.
type seedOrganization struct {
	id, name, domain, salesforceAccountID, hubspotCompanyID string
}

// developmentOrganizations cover the demo scenarios:
//   - Acme: already linked to its HubSpot company by the initial load (happy path, conflicts)
//   - Twin Brands: two HubSpot companies share the domain, so the match is ambiguous (review)
//   - Nova Retail: no HubSpot company yet, so one is created on the first write
var developmentOrganizations = []seedOrganization{
	{"org_acme", "Acme Logistics", "acmelogistics.com", "001xx000003Acme1", "9001"},
	{"org_twin", "Twin Brands", "twinbrands.com", "001xx000003Twin1", ""},
	{"org_nova", "Nova Retail", "novaretail.com", "001xx000003Nova1", ""},
}

// seedDevelopmentData stands in for the initial load (docs/reference.md, F5): canonical organizations already
// linked to their Salesforce accounts (and, for Acme, its HubSpot company), plus the fake
// HubSpot's existing companies. It skips any
// organization that already exists, so restarting against Postgres is safe.
func seedDevelopmentData(ctx context.Context, store domain.SyncStore, hubspotAPI *hubspot.FakeAPI) error {
	hubspotAPI.Seed(hubspot.Company{ID: "9001", Name: "Acme Logistics", Domain: "www.AcmeLogistics.com", LifecycleStage: "opportunity"})
	hubspotAPI.Seed(hubspot.Company{ID: "9101", Name: "Twin Brands Asia", Domain: "twinbrands.com", LifecycleStage: "opportunity"})
	hubspotAPI.Seed(hubspot.Company{ID: "9102", Name: "Twin Brands EU", Domain: "https://www.twinbrands.com/eu", LifecycleStage: "lead"})
	for _, seed := range developmentOrganizations {
		if _, err := store.GetOrganization(ctx, seed.id); err == nil {
			continue
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		err := store.WithinTx(ctx, func(ctx context.Context, tx domain.SyncTx) error {
			organization := canonical.Organization{ID: seed.id, DisplayName: seed.name, PrimaryDomain: seed.domain, Status: "active", Version: 1,
				Lifecycle: canonical.LifecycleState{Stage: canonical.StageOpportunity, ChangedAt: time.Now(), Reason: canonical.LifecycleReason{Code: canonical.ReasonSeeded, RuleID: "seed"}}}
			if err := tx.SaveOrganization(ctx, domain.OrganizationState{Organization: organization, MarketingStage: canonical.StageMarketingQualified}); err != nil {
				return err
			}
			account := domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "account", ExternalID: seed.salesforceAccountID}
			if err := tx.SaveLink(ctx, seed.id, account, "seed:initial_load"); err != nil {
				return err
			}
			if seed.hubspotCompanyID != "" {
				company := domain.RecordRef{System: domain.SystemHubSpot, ObjectType: "company", ExternalID: seed.hubspotCompanyID}
				if err := tx.SaveLink(ctx, seed.id, company, "seed:initial_load"); err != nil {
					return err
				}
			}
			return tx.AppendAudit(ctx, domain.AuditEntry{CanonicalID: seed.id, Action: domain.AuditSeeded, Result: "applied",
				Detail: "initial load: linked to Salesforce account " + seed.salesforceAccountID})
		})
		if err != nil {
			return err
		}
	}
	return nil
}
