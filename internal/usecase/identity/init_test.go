package identity

import "testing"

// TestNew keeps its dependencies.
func TestNew(t *testing.T) {
	if New(nil, nil) == nil {
		t.Fatal("constructor returned nil")
	}
}
