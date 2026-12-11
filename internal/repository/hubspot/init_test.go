package hubspot

import (
	"testing"
	"time"
)

// TestNew keeps the configured call timeout.
func TestNew(t *testing.T) {
	if adapter := New(NewFakeAPI(0), 3*time.Second); adapter.callTimeout != 3*time.Second {
		t.Fatal("call timeout not kept")
	}
	if err := NewFakeAPI(0).ScriptFailures([]string{"bogus"}); err == nil {
		t.Fatal("unknown failure kind must be rejected")
	}
}
