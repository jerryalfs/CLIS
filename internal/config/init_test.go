package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLoadDevelopmentConfig loads the real file shipped with the repo and an env override.
func TestLoadDevelopmentConfig(t *testing.T) {
	t.Setenv("CILS_STORE_DRIVER", "memory")
	loaded, err := Load(filepath.Join("..", "..", "config", "development.json"))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Store.Driver != "memory" || loaded.HubSpot.CallTimeout.Duration != 2*time.Second {
		t.Fatalf("unexpected config %+v", loaded)
	}
}

// TestLoadErrors covers a missing file, bad JSON and a bad duration.
func TestLoadErrors(t *testing.T) {
	directory := t.TempDir()
	badJSON := filepath.Join(directory, "bad.json")
	_ = os.WriteFile(badJSON, []byte("{"), 0o600)
	badDuration := filepath.Join(directory, "duration.json")
	_ = os.WriteFile(badDuration, []byte(`{"http":{"request_timeout":"soon"}}`), 0o600)
	for _, path := range []string{filepath.Join(directory, "missing.json"), badJSON, badDuration} {
		if _, err := Load(path); err == nil {
			t.Fatalf("expected error for %s", path)
		}
	}
}
