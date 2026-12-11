package salesforce

import "github.com/jery/cils/internal/domain/canonical"

// defaultStageMap maps Salesforce default stage labels to canonical stages. Several labels
// collapse into one canonical stage on purpose (lossy, DESIGN 3).
var defaultStageMap = map[string]canonical.DealStage{
	"Prospecting": canonical.DealDiscovery, "Qualification": canonical.DealQualification,
	"Needs Analysis": canonical.DealQualification, "Value Proposition": canonical.DealSolution,
	"Id. Decision Makers": canonical.DealSolution, "Perception Analysis": canonical.DealSolution,
	"Proposal/Price Quote": canonical.DealProposal, "Negotiation/Review": canonical.DealNegotiation,
	"Closed Won": canonical.DealClosedWon, "Closed Lost": canonical.DealClosedLost,
}

// MapDealStage returns the canonical stage, the outcome, and whether the label was known.
// The outcome always comes from the IsClosed/IsWon flags, so a renamed or custom stage still
// produces the right outcome; only the stage label may be "unclassified" (EC-48, EC-49).
func MapDealStage(metadata StageMetadata) (canonical.DealStage, canonical.DealOutcome, bool) {
	outcome := canonical.OutcomeOpen
	if metadata.IsClosed && metadata.IsWon {
		outcome = canonical.OutcomeWon
	} else if metadata.IsClosed {
		outcome = canonical.OutcomeLost
	}
	if stage, known := defaultStageMap[metadata.Label]; known {
		return stage, outcome, true
	}
	switch outcome {
	case canonical.OutcomeWon:
		return canonical.DealClosedWon, outcome, false
	case canonical.OutcomeLost:
		return canonical.DealClosedLost, outcome, false
	}
	return canonical.DealUnclassified, outcome, false
}
