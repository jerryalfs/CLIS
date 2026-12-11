package config

import (
	"testing"
	"time"
)

func validConfig() Config {
	second := func(count int) Duration { return Duration{time.Duration(count) * time.Second} }
	return Config{
		HTTP:    HTTPConfig{RequestTimeout: second(3)},
		Store:   StoreConfig{Driver: "memory", QueryTimeout: second(1), TxTimeout: second(2)},
		HubSpot: VendorConfig{CallTimeout: second(2)},
		Worker:  WorkerConfig{JobTimeout: second(6), InboxLease: second(30), OutboxLease: second(30), OutboxBatchSize: 10},
		Retry:   RetryConfig{MaxAttempts: 5},
	}
}

// TestValidate checks the "deadlines shrink inward" rules one by one.
func TestValidate(t *testing.T) {
	testCases := []struct {
		name    string
		mutate  func(*Config)
		wantErr bool
	}{
		{"valid config", func(*Config) {}, false},
		{"unknown driver", func(loaded *Config) { loaded.Store.Driver = "mysql" }, true},
		{"postgres without dsn", func(loaded *Config) { loaded.Store.Driver = "postgres" }, true},
		{"request shorter than query", func(loaded *Config) { loaded.HTTP.RequestTimeout = Duration{500 * time.Millisecond} }, true},
		{"job shorter than vendor call", func(loaded *Config) { loaded.Worker.JobTimeout = Duration{time.Second} }, true},
		{"lease shorter than job", func(loaded *Config) { loaded.Worker.InboxLease = Duration{time.Second} }, true},
		{"zero attempts", func(loaded *Config) { loaded.Retry.MaxAttempts = 0 }, true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			candidate := validConfig()
			testCase.mutate(&candidate)
			if err := candidate.Validate(); (err != nil) != testCase.wantErr {
				t.Fatalf("wantErr %v, got %v", testCase.wantErr, err)
			}
		})
	}
}
