package intake

import "testing"

// TestNew keeps the decoders.
func TestNew(t *testing.T) {
	if New(nil, nil).decoders != nil {
		t.Fatal("nil decoders must stay nil")
	}
}
