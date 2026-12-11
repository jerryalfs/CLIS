package hubspot

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

const objectTypeCompany = "company"

// System names HubSpot in the identity cross-reference.
func (adapter *Adapter) System() domain.SystemName { return domain.SystemHubSpot }

// FindOrganizationsByDomain searches companies by normalized domain. Several results are
// returned as they are; the identity usecase decides that is ambiguous (EC-24).
func (adapter *Adapter) FindOrganizationsByDomain(ctx context.Context, primaryDomain string) ([]domain.RecordRef, error) {
	ctx, cancel := context.WithTimeout(ctx, adapter.callTimeout)
	defer cancel()
	companies, err := adapter.api.SearchByDomain(ctx, primaryDomain)
	if err != nil {
		return nil, classify("search companies", err)
	}
	refs := make([]domain.RecordRef, 0, len(companies))
	for _, company := range companies {
		refs = append(refs, companyRef(company.ID))
	}
	return refs, nil
}

// UpsertOrganization creates or updates a company keyed by our canonical id (cils_id), so a
// retry after a lost response finds the company the first attempt created (EC-13).
func (adapter *Adapter) UpsertOrganization(ctx context.Context, organization canonical.Organization) (domain.RecordRef, error) {
	ctx, cancel := context.WithTimeout(ctx, adapter.callTimeout)
	defer cancel()
	company, err := adapter.api.UpsertByCilsID(ctx, organization.ID, organization.DisplayName, organization.PrimaryDomain)
	if err != nil {
		return domain.RecordRef{}, classify("upsert company", err)
	}
	return companyRef(company.ID), nil
}

// SetLifecycleStage writes lifecyclestage. HubSpot only moves it forward, so when the target is
// lower than the current value (a regression, or correcting a manual edit) the adapter clears
// the value first and then sets it: two calls (DESIGN LC-REGRESS-01). Writing the value the
// company already has is a no-op call, which keeps retries harmless.
func (adapter *Adapter) SetLifecycleStage(ctx context.Context, ref domain.RecordRef, stage canonical.LifecycleStage) error {
	rawStage, err := LifecycleStageToHubSpot(stage)
	if err != nil {
		return fmt.Errorf("%w: %v", domain.ErrInvalid, err)
	}
	readCtx, cancelRead := context.WithTimeout(ctx, adapter.callTimeout)
	current, err := adapter.api.Get(readCtx, ref.ExternalID)
	cancelRead()
	if err != nil {
		return classify("read company", err)
	}
	if hubspotRank(rawStage) < hubspotRank(current.LifecycleStage) {
		clearCtx, cancelClear := context.WithTimeout(ctx, adapter.callTimeout)
		err = adapter.api.UpdateLifecycle(clearCtx, ref.ExternalID, "")
		cancelClear()
		if err != nil {
			return classify("clear lifecyclestage", err)
		}
	}
	writeCtx, cancelWrite := context.WithTimeout(ctx, adapter.callTimeout)
	defer cancelWrite()
	return classify("set lifecyclestage", adapter.api.UpdateLifecycle(writeCtx, ref.ExternalID, rawStage))
}

// DecodeChanges turns a webhook batch into canonical changes. Only company lifecyclestage
// changes matter to this slice; other events are ignored. The dedupe key is the tuple
// portal, subscription, event, object, occurred-at, because HubSpot's eventId alone is not
// guaranteed unique. An unmapped lifecycle value travels as UnknownValue (EC-48).
func (adapter *Adapter) DecodeChanges(ctx context.Context, rawPayload []byte) ([]domain.Change, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var events []WebhookEvent
	if err := json.Unmarshal(rawPayload, &events); err != nil {
		return nil, fmt.Errorf("%w: hubspot webhook body: %v", domain.ErrInvalid, err)
	}
	var changes []domain.Change
	for _, event := range events {
		if event.SubscriptionType != "company.propertyChange" || event.PropertyName != "lifecyclestage" {
			continue
		}
		change := domain.Change{
			Kind:          domain.ChangeMarketingLifecycle,
			DedupeKey:     fmt.Sprintf("hubspot:%d:%d:%d:%d:%d", event.PortalID, event.SubscriptionID, event.EventID, event.ObjectID, event.OccurredAt),
			Source:        companyRef(strconv.FormatInt(event.ObjectID, 10)),
			SourceVersion: event.OccurredAt,
			OccurredAt:    time.UnixMilli(event.OccurredAt).UTC(),
		}
		stage, err := MapLifecycleStage(event.PropertyValue)
		if err != nil {
			change.UnknownValue = event.PropertyValue
		} else {
			change.LifecycleStage = stage
		}
		changes = append(changes, change)
	}
	return changes, nil
}

// companyRef wraps a HubSpot company id as an opaque record reference.
func companyRef(companyID string) domain.RecordRef {
	return domain.RecordRef{System: domain.SystemHubSpot, ObjectType: objectTypeCompany, ExternalID: companyID}
}
