// Package config loads the environment's settings, including every timeout. Timeouts live
// here, not in code, so each environment tunes them without a release.
package config

import (
	"encoding/json"
	"fmt"
	"os"
)

// Load reads a JSON config file, applies environment overrides and validates the result.
// Environment overrides exist so Docker Compose can point the same file at its own database:
// CILS_STORE_DRIVER, CILS_POSTGRES_DSN, CILS_HTTP_ADDR.
func Load(path string) (Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	var loaded Config
	if err := json.Unmarshal(content, &loaded); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	applyEnvOverrides(&loaded)
	if err := loaded.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return loaded, nil
}
