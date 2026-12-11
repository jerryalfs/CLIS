package config

import "time"

// Duration is a time.Duration written as "2s" or "200ms" in JSON.
type Duration struct{ time.Duration }

// Config is the whole service configuration. Every timeout an outbound call uses is here.
type Config struct {
	Env     string       `json:"env"`
	HTTP    HTTPConfig   `json:"http"`
	Store   StoreConfig  `json:"store"`
	HubSpot VendorConfig `json:"hubspot"`
	Worker  WorkerConfig `json:"worker"`
	Retry   RetryConfig  `json:"retry"`
}

// HTTPConfig: RequestTimeout is the deadline the handler puts on every request context; every
// usecase and repository call underneath inherits it.
type HTTPConfig struct {
	Addr              string   `json:"addr"`
	ReadHeaderTimeout Duration `json:"read_header_timeout"`
	RequestTimeout    Duration `json:"request_timeout"`
	ShutdownTimeout   Duration `json:"shutdown_timeout"`
}

// StoreConfig: QueryTimeout bounds one repository call; TxTimeout bounds one whole transaction.
// Driver is "postgres" (real) or "memory" (zero-setup runs and tests).
type StoreConfig struct {
	Driver       string   `json:"driver"`
	PostgresDSN  string   `json:"postgres_dsn"`
	QueryTimeout Duration `json:"query_timeout"`
	TxTimeout    Duration `json:"tx_timeout"`
	MaxOpenConns int      `json:"max_open_conns"`
}

// VendorConfig: CallTimeout bounds one vendor API call. FakeLatency makes the fake vendor slow,
// so timeouts can be shown locally.
type VendorConfig struct {
	CallTimeout Duration `json:"call_timeout"`
	FakeLatency Duration `json:"fake_latency"`
}

// WorkerConfig: JobTimeout is the deadline the worker puts on each processing job; it must be
// longer than any single call underneath it.
type WorkerConfig struct {
	PollInterval    Duration `json:"poll_interval"`
	JobTimeout      Duration `json:"job_timeout"`
	InboxLease      Duration `json:"inbox_lease"`
	OutboxLease     Duration `json:"outbox_lease"`
	OutboxBatchSize int      `json:"outbox_batch_size"`
}

// RetryConfig bounds vendor retries (DESIGN 6).
type RetryConfig struct {
	BaseDelay   Duration `json:"base_delay"`
	MaxDelay    Duration `json:"max_delay"`
	MaxAttempts int      `json:"max_attempts"`
}
