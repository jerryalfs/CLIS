// Package salesforce is the Salesforce adapter: it decodes Change Data Capture events into
// canonical changes (domain.ChangeDecoder). Raw Salesforce payloads never leave this package.
// The slice reads recorded CDC fixtures instead of a live Pub/Sub stream.
package salesforce

// Adapter decodes Salesforce changes. stages is the cached OpportunityStage metadata; production
// refreshes it hourly and whenever an unknown label appears.
type Adapter struct {
	stages map[string]StageMetadata
}

// New builds the adapter from the org's stage metadata.
func New(stageMetadata []StageMetadata) *Adapter {
	byLabel := make(map[string]StageMetadata, len(stageMetadata))
	for _, metadata := range stageMetadata {
		byLabel[metadata.Label] = metadata
	}
	return &Adapter{stages: byLabel}
}

// DefaultStageMetadata is Salesforce's out-of-the-box stage list plus "Signed", a renamed won
// stage, so the demo shows that outcome comes from the flags, not the label (EC-49).
func DefaultStageMetadata() []StageMetadata {
	return []StageMetadata{
		{"Prospecting", false, false}, {"Qualification", false, false}, {"Needs Analysis", false, false},
		{"Value Proposition", false, false}, {"Id. Decision Makers", false, false}, {"Perception Analysis", false, false},
		{"Proposal/Price Quote", false, false}, {"Negotiation/Review", false, false},
		{"Closed Won", true, true}, {"Closed Lost", true, false}, {"Signed", true, true},
	}
}
