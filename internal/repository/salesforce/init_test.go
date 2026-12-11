package salesforce

import "testing"

// TestNewIndexesStages: metadata is looked up by label.
func TestNewIndexesStages(t *testing.T) {
	adapter := New(DefaultStageMetadata())
	if metadata, found := adapter.stages["Signed"]; !found || !metadata.IsWon {
		t.Fatal("renamed won stage must be indexed")
	}
}
