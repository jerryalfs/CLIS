// Package intake accepts vendor deliveries: decode to canonical changes, then store each in the
// inbox. Nothing is processed here. The vendor is acknowledged only after the inbox commit, so
// a crash never loses a change, and the unique dedupe key makes redelivery harmless (EC-01).
package intake

import "github.com/jery/cils/internal/domain"

// Usecase accepts deliveries from the systems it has decoders for.
type Usecase struct {
	store    domain.SyncStore
	decoders map[domain.SystemName]domain.ChangeDecoder
}

// New builds the usecase with one decoder per connected system.
func New(store domain.SyncStore, decoders map[domain.SystemName]domain.ChangeDecoder) *Usecase {
	return &Usecase{store: store, decoders: decoders}
}
