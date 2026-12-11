// Package query serves reads for consumers and operators: canonical organizations, record
// history, health, and the "why is this field different in that tool?" explanation. Reads come
// from the PBC's own store, never from the vendors, which protects their API allowances.
package query

import "github.com/jery/cils/internal/domain"

// Usecase answers read requests. It implements domain.QueryUsecase.
type Usecase struct {
	store domain.SyncStore
}

// New builds the usecase.
func New(store domain.SyncStore) *Usecase { return &Usecase{store: store} }
