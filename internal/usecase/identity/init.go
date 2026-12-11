// Package identity finds, or creates, the record that represents a canonical organization in the
// marketing system. It orchestrates the vendor search; the matching rule itself is the pure
// domain.ClassifyCandidates (existing link first, then exact normalized domain, never a guess).
package identity

import "github.com/jery/cils/internal/domain"

// Usecase resolves identities against one marketing system. It implements domain.IdentityUsecase.
type Usecase struct {
	store     domain.SyncStore
	marketing domain.MarketingSystem
}

// New builds the usecase.
func New(store domain.SyncStore, marketing domain.MarketingSystem) *Usecase {
	return &Usecase{store: store, marketing: marketing}
}
