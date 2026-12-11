package query

import "testing"

// TestNew keeps the store.
func TestNew(t *testing.T) {
	if New(nil) == nil {
		t.Fatal("constructor returned nil")
	}
}
