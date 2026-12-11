package config

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// UnmarshalJSON parses "2s"-style strings into a Duration.
func (duration *Duration) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return fmt.Errorf("duration must be a string like \"2s\": %w", err)
	}
	parsed, err := time.ParseDuration(text)
	if err != nil {
		return err
	}
	duration.Duration = parsed
	return nil
}

// applyEnvOverrides lets deployment-specific values replace file values.
func applyEnvOverrides(loaded *Config) {
	if driver := os.Getenv("CILS_STORE_DRIVER"); driver != "" {
		loaded.Store.Driver = driver
	}
	if dsn := os.Getenv("CILS_POSTGRES_DSN"); dsn != "" {
		loaded.Store.PostgresDSN = dsn
	}
	if address := os.Getenv("CILS_HTTP_ADDR"); address != "" {
		loaded.HTTP.Addr = address
	}
}
