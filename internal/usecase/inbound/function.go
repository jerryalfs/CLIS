package inbound

import (
	"context"
	"fmt"

	"github.com/jery/cils/internal/domain"
)

// ProcessNext claims one inbox item and applies it. It returns false when the inbox is empty.
//
// On a processing error the transaction rolls back and the item stays leased; when the lease
// expires another worker retries it. Retrying is safe because applying is idempotent (version
// checks, unique outbox keys). An item that keeps failing is marked failed after maxAttempts, so
// one poison message cannot block the queue forever (EC-07).
func (processor *Usecase) ProcessNext(ctx context.Context) (bool, error) {
	item, found, err := processor.store.ClaimInbox(ctx, processor.inboxLease)
	if err != nil || !found {
		return false, err
	}
	if item.Attempts > processor.maxAttempts {
		return true, processor.store.WithinTx(ctx, func(ctx context.Context, tx domain.SyncTx) error {
			return tx.FinishInbox(ctx, item.ID, domain.InboxFailed, detailPoison)
		})
	}
	err = processor.store.WithinTx(ctx, func(ctx context.Context, tx domain.SyncTx) error {
		switch item.Change.Kind {
		case domain.ChangeDeal:
			return processor.applyDeal(ctx, tx, item)
		case domain.ChangeMarketingLifecycle:
			return processor.applyMarketingLifecycle(ctx, tx, item)
		default:
			return tx.FinishInbox(ctx, item.ID, domain.InboxSkipped, detailUnsupportedKind)
		}
	})
	if err != nil {
		return true, fmt.Errorf("inbox item %d: %w", item.ID, err)
	}
	return true, nil
}
