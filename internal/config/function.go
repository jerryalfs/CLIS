package config

import (
	"errors"
	"fmt"
)

// Validate checks that deadlines shrink inward. A caller's deadline must outlive the calls it
// makes, otherwise the outer context always expires first and the inner timeout never applies:
//
//	worker job  >  store transaction  and  >  one vendor call
//	HTTP request  >  store query
//
// Leases must outlive a job, or a second worker could pick up an item still being processed.
func (loaded Config) Validate() error {
	var problems []error
	require := func(condition bool, message string, arguments ...any) {
		if !condition {
			problems = append(problems, fmt.Errorf(message, arguments...))
		}
	}
	require(loaded.Store.Driver == "postgres" || loaded.Store.Driver == "memory", "store.driver must be postgres or memory, got %q", loaded.Store.Driver)
	require(loaded.Store.Driver != "postgres" || loaded.Store.PostgresDSN != "", "store.postgres_dsn is required for the postgres driver")
	require(loaded.HTTP.RequestTimeout.Duration > loaded.Store.QueryTimeout.Duration, "http.request_timeout must exceed store.query_timeout")
	require(loaded.Worker.JobTimeout.Duration > loaded.Store.TxTimeout.Duration, "worker.job_timeout must exceed store.tx_timeout")
	require(loaded.Worker.JobTimeout.Duration > loaded.HubSpot.CallTimeout.Duration, "worker.job_timeout must exceed hubspot.call_timeout")
	require(loaded.Worker.InboxLease.Duration > loaded.Worker.JobTimeout.Duration, "worker.inbox_lease must exceed worker.job_timeout")
	require(loaded.Worker.OutboxLease.Duration > loaded.Worker.JobTimeout.Duration, "worker.outbox_lease must exceed worker.job_timeout")
	require(loaded.Store.QueryTimeout.Duration > 0 && loaded.HubSpot.CallTimeout.Duration > 0, "store.query_timeout and hubspot.call_timeout must be positive")
	require(loaded.Retry.MaxAttempts > 0 && loaded.Worker.OutboxBatchSize > 0, "retry.max_attempts and worker.outbox_batch_size must be positive")
	return errors.Join(problems...)
}
