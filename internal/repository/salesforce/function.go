package salesforce

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// DecodeChanges turns one Opportunity CDC event into a canonical deal change.
//   - dedupe key: EventUuid (replay ids are not unique across org migrations)
//   - source version: commitNumber, monotonic within the org, so stale changes are detectable
//   - gap events carry no field values; production re-reads the record, the slice rejects them
//   - a label missing from the stage cache is kept raw in extensions and treated as open
func (adapter *Adapter) DecodeChanges(ctx context.Context, rawPayload []byte) ([]domain.Change, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var event OpportunityChangeEvent
	if err := json.Unmarshal(rawPayload, &event); err != nil {
		return nil, fmt.Errorf("%w: salesforce change event: %v", domain.ErrInvalid, err)
	}
	header := event.Header
	switch {
	case event.EventUUID == "" || len(header.RecordIDs) == 0:
		return nil, fmt.Errorf("%w: change event without EventUuid or record id", domain.ErrInvalid)
	case strings.HasPrefix(header.ChangeType, "GAP_"):
		return nil, fmt.Errorf("%w: gap event %s needs a re-read (not built in the slice)", domain.ErrInvalid, header.ChangeType)
	case header.EntityName != "Opportunity" || event.StageName == "":
		return nil, nil
	}
	deal := canonical.Deal{Name: event.Name}
	metadata, known := adapter.stages[event.StageName]
	if !known {
		metadata = StageMetadata{Label: event.StageName}
	}
	stage, outcome, labelKnown := MapDealStage(metadata)
	deal.Stage, deal.Outcome = stage, outcome
	if !labelKnown {
		deal.Extensions = canonical.Extensions{"salesforce": {"stage_name": event.StageName}}
	}
	if event.Amount != nil {
		// Two minor units assumed; a currency-exponent table is a production follow-up.
		deal.Amount = &canonical.Money{MinorUnits: int64(math.Round(*event.Amount * 100)), Currency: event.CurrencyIsoCode}
	}
	return []domain.Change{{
		Kind:            domain.ChangeDeal,
		DedupeKey:       "salesforce:" + event.EventUUID,
		Source:          domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "opportunity", ExternalID: header.RecordIDs[0]},
		SourceVersion:   header.CommitNumber,
		OccurredAt:      time.UnixMilli(header.CommitStampMs).UTC(),
		OrganizationRef: domain.RecordRef{System: domain.SystemSalesforce, ObjectType: "account", ExternalID: event.AccountID},
		Deal:            &deal,
	}}, nil
}
