// Package domain is the centre of CILS. Every other layer imports it and nothing else:
//
//	delivery/*   -> domain   (calls usecases through domain/usecase.go)
//	usecase/*    -> domain   (calls storage and vendors through domain/repository.go)
//	repository/* -> domain   (implements domain/repository.go)
//	app          -> all      (the only place concrete types meet)
//
// What lives here:
//   - canonical/      the published, versioned business model (no vendor words, no plumbing)
//   - sync.go         internal sync records: inbox, outbox, audit, field state, review cases
//   - organization.go, field_state.go, outbox.go, identity.go, explanation.go
//     the business rules, as PURE methods: no context, no I/O, no repository calls, time passed
//     in. That keeps every rule testable with plain table tests and keeps usecases thin.
//   - repository.go   every storage and vendor capability the usecases may call
//   - usecase.go      every usecase capability the delivery layer may call
//
// House-style exception, on purpose: this package uses one file per concept instead of
// init/function/model/util, because it is vocabulary; splitting a concept's struct and methods
// across two files would make each concept harder to read.
package domain
