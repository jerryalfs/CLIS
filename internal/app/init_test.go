package app

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/jery/cils/internal/config"
)

// testConfig loads the shipped development config with the memory store and fast timings.
func testConfig(t *testing.T) config.Config {
	t.Helper()
	t.Setenv("CILS_STORE_DRIVER", "memory")
	loaded, err := config.Load(filepath.Join("..", "..", "config", "development.json"))
	if err != nil {
		t.Fatal(err)
	}
	loaded.HubSpot.FakeLatency.Duration = 0
	loaded.Worker.PollInterval.Duration = 5_000_000 // 5ms
	loaded.Retry.BaseDelay.Duration = 1_000_000     // 1ms
	loaded.Retry.MaxDelay.Duration = 20_000_000     // 20ms
	return loaded
}

// TestNewWiresAndSeeds: the app builds from config and seeds development data idempotently.
func TestNewWiresAndSeeds(t *testing.T) {
	application, err := New(context.Background(), testConfig(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if application.Handler == nil || application.Worker == nil || len(application.HubSpot.Companies()) != 3 {
		t.Fatal("app not fully wired or not seeded")
	}
	if err := application.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestNewFailsWithoutDatabase: postgres driver without a reachable database fails fast and clearly.
func TestNewFailsWithoutDatabase(t *testing.T) {
	cfg := testConfig(t)
	cfg.Store.Driver = "postgres"
	cfg.Store.PostgresDSN = "postgres://nobody@127.0.0.1:1/none"
	if _, err := New(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
		t.Fatal("expected an error without a database")
	}
}
