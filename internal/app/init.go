// Package app wires every dependency in one place: the house convention of one central init.
// It is the only package that knows concrete types; every other package sees domain interfaces.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"

	"github.com/jery/cils/internal/config"
	deliveryhttp "github.com/jery/cils/internal/delivery/http"
	"github.com/jery/cils/internal/delivery/worker"
	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/repository/eventlog"
	"github.com/jery/cils/internal/repository/hubspot"
	"github.com/jery/cils/internal/repository/memstore"
	"github.com/jery/cils/internal/repository/salesforce"
	"github.com/jery/cils/internal/repository/syncstore"
	"github.com/jery/cils/internal/usecase/identity"
	"github.com/jery/cils/internal/usecase/inbound"
	"github.com/jery/cils/internal/usecase/intake"
	"github.com/jery/cils/internal/usecase/outbound"
	"github.com/jery/cils/internal/usecase/query"
)

// Compile-time proof that every implementation satisfies the domain contract it serves.
var (
	_ domain.SyncStore        = (*memstore.Store)(nil)
	_ domain.SyncStore        = (*syncstore.Store)(nil)
	_ domain.MarketingSystem  = (*hubspot.Adapter)(nil)
	_ domain.ChangeDecoder    = (*hubspot.Adapter)(nil)
	_ domain.ChangeDecoder    = (*salesforce.Adapter)(nil)
	_ domain.EventPublisher   = (*eventlog.Publisher)(nil)
	_ domain.IntakeUsecase    = (*intake.Usecase)(nil)
	_ domain.InboundUsecase   = (*inbound.Usecase)(nil)
	_ domain.OutboundUsecase  = (*outbound.Usecase)(nil)
	_ domain.IdentityUsecase  = (*identity.Usecase)(nil)
	_ domain.QueryUsecase     = (*query.Usecase)(nil)
	_ deliveryhttp.DevConsole = (*hubspot.FakeAPI)(nil)
)

// New builds the whole service from config. Every timeout handed to a constructor below comes
// from cfg, so tuning an environment never needs a code change.
func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*App, error) {
	application := &App{config: cfg, logger: logger}
	store, err := application.buildStore(ctx)
	if err != nil {
		return nil, err
	}
	application.HubSpot = hubspot.NewFakeAPI(cfg.HubSpot.FakeLatency.Duration)
	application.Events = eventlog.New(logger)
	hubspotAdapter := hubspot.New(application.HubSpot, cfg.HubSpot.CallTimeout.Duration)
	salesforceAdapter := salesforce.New(salesforce.DefaultStageMetadata())

	identityUsecase := identity.New(store, hubspotAdapter)
	intakeUsecase := intake.New(store, map[domain.SystemName]domain.ChangeDecoder{
		domain.SystemSalesforce: salesforceAdapter, domain.SystemHubSpot: hubspotAdapter,
	})
	inboundUsecase := inbound.New(store, realClock{}, cfg.Worker.InboxLease.Duration, cfg.Retry.MaxAttempts, []domain.SystemName{domain.SystemHubSpot})
	policy := domain.RetryPolicy{BaseDelay: cfg.Retry.BaseDelay.Duration, MaxDelay: cfg.Retry.MaxDelay.Duration, MaxAttempts: cfg.Retry.MaxAttempts}
	outboundUsecase := outbound.New(store, identityUsecase, hubspotAdapter, application.Events, realClock{}, policy, rand.Float64,
		cfg.Worker.OutboxLease.Duration, cfg.Worker.OutboxBatchSize)
	queryUsecase := query.New(store)

	var devConsole deliveryhttp.DevConsole
	if cfg.Env == "development" {
		devConsole = application.HubSpot
		if err := seedDevelopmentData(ctx, store, application.HubSpot); err != nil {
			return nil, fmt.Errorf("seed development data: %w", err)
		}
	}
	application.Handler = deliveryhttp.New(intakeUsecase, queryUsecase, devConsole, cfg.HTTP.RequestTimeout.Duration, logger)
	application.Worker = worker.New(inboundUsecase, outboundUsecase, cfg.Worker.PollInterval.Duration, cfg.Worker.JobTimeout.Duration, logger)
	return application, nil
}
