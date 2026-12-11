package intake

import (
	"context"
	"fmt"

	"github.com/jery/cils/internal/domain"
)

// Accept decodes one delivery and stores every change in the inbox, counting duplicates.
// If storing fails part-way, the error makes the handler answer 5xx so the vendor redelivers;
// the changes already stored are then recognized as duplicates, so nothing is applied twice.
func (intake *Usecase) Accept(ctx context.Context, system domain.SystemName, rawPayload []byte) (domain.IntakeResult, error) {
	decoder, found := intake.decoders[system]
	if !found {
		return domain.IntakeResult{}, fmt.Errorf("%w: unknown system %q", domain.ErrInvalid, system)
	}
	changes, err := decoder.DecodeChanges(ctx, rawPayload)
	if err != nil {
		return domain.IntakeResult{}, err
	}
	if len(changes) > maxChangesPerDelivery {
		return domain.IntakeResult{}, fmt.Errorf("%w: %d changes in one delivery, limit %d", domain.ErrInvalid, len(changes), maxChangesPerDelivery)
	}
	var result domain.IntakeResult
	for _, change := range changes {
		inserted, err := intake.store.InsertInbox(ctx, domain.InboxItem{DedupeKey: change.DedupeKey, System: system, Change: change})
		if err != nil {
			return result, fmt.Errorf("store change %s: %w", change.DedupeKey, err)
		}
		if inserted {
			result.Accepted++
		} else {
			result.Duplicates++
		}
	}
	return result, nil
}
