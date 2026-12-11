package syncstore

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestSchemaIsEmbedded: the schema ships inside the binary and declares the idempotency keys.
func TestSchemaIsEmbedded(t *testing.T) {
	for _, required := range []string{"dedupe_key    TEXT        NOT NULL UNIQUE", "idempotency_key TEXT        NOT NULL UNIQUE", "PRIMARY KEY (system, object_type, external_id)"} {
		if !strings.Contains(schemaSQL, required) {
			t.Fatalf("schema lacks %q", required)
		}
	}
}

// TestOpenWithoutDriverExplainsTheFix: building without the postgres tag gives an actionable error.
func TestOpenWithoutDriverExplainsTheFix(t *testing.T) {
	if driverRegistered() {
		t.Skip("pgx driver is compiled in")
	}
	_, err := Open(context.Background(), "postgres://localhost/none", 1, time.Second)
	if err == nil || !strings.Contains(err.Error(), "-tags postgres") {
		t.Fatalf("expected a build-tag hint, got %v", err)
	}
}

// TestNewKeepsTimeouts: the configured timeouts are what every statement uses.
func TestNewKeepsTimeouts(t *testing.T) {
	store := New(nil, time.Second, 2*time.Second)
	if store.queryTimeout != time.Second || store.txTimeout != 2*time.Second {
		t.Fatal("timeouts not kept")
	}
}
