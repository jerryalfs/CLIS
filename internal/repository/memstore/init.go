// Package memstore implements domain.SyncStore in memory. It exists for unit tests and for running
// the service with no Docker. It mirrors the Postgres semantics that matter: unique dedupe and
// idempotency keys, leases, and all-or-nothing transactions (rollback restores a snapshot).
// It is not durable: a restart loses everything, which is exactly why production uses Postgres.
package memstore

import (
	"sync"
	"time"
)

// Store is the in-memory implementation. One mutex serializes everything, which also gives
// transactions isolation for free; fine for tests and demos, not for throughput.
type Store struct {
	mutex sync.Mutex
	now   func() time.Time
	data  *tables
}

// New builds an empty store. now is injected so tests control leases and retry times.
func New(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{now: now, data: newTables()}
}
