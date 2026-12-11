package domain

import "fmt"

// Explanation answers "why is this field different in that system?" (the brief's
// observability hook) from four facts: owner rule, canonical value, last written, last seen.
type Explanation struct {
	CanonicalID      string `json:"canonical_id"`
	Field            string `json:"field"`
	System           string `json:"system"`
	OwnerRule        string `json:"owner_rule"`
	CanonicalValue   string `json:"canonical_value"`
	LastWrittenValue string `json:"last_written_value"`
	LastSeenValue    string `json:"last_seen_value"`
	ConflictCount    int    `json:"conflict_count"`
	Summary          string `json:"summary"`
}

// ownerRules explains, in business words, who owns each explainable field.
var ownerRules = map[string]string{
	FieldLifecycleStage: "Derived by CILS (rule LC-ORG-01). HubSpot may set it up to marketing_qualified; higher stages come only from Salesforce deals.",
}

// systemDisplayNames gives business-facing names for summaries.
var systemDisplayNames = map[string]string{"hubspot": "HubSpot", "salesforce": "Salesforce"}

// OwnerRuleFor returns the owner rule of a field, and false for fields that are not explainable.
func OwnerRuleFor(field string) (string, bool) {
	rule, found := ownerRules[field]
	return rule, found
}

// Summarize turns the facts into one plain sentence for Sales Ops and Marketing Ops. Order
// matters: what the tool last showed explains a difference better than what CILS last wrote.
//
//	tool showed a higher stage than allowed  -> a non-owner edit was reverted (LC-GUARD-01)
//	tool showed a different, allowed stage   -> accepted as a signal, deal facts outrank it
//	CILS last wrote the current stage        -> in sync
//	CILS never wrote it                      -> pending, retrying or parked: see history
//	CILS wrote an older stage                -> newer update queued or retrying
func (explanation Explanation) Summarize() string {
	system := systemDisplayNames[explanation.System]
	if system == "" {
		system = explanation.System
	}
	canonicalValue, seen := explanation.CanonicalValue, explanation.LastSeenValue
	switch {
	case seen != "" && seen != canonicalValue && explanation.ConflictCount > 0:
		return fmt.Sprintf("Someone set %s to %q in %s, but only Salesforce deals may move it that high. CILS kept %q and wrote it back (%d conflict(s) so far).",
			explanation.Field, seen, system, canonicalValue, explanation.ConflictCount)
	case seen != "" && seen != canonicalValue:
		return fmt.Sprintf("%s reported %q, which CILS accepts as a marketing signal, but deal facts outrank it: the stage stays %q and CILS wrote it back to %s.",
			system, seen, canonicalValue, system)
	case explanation.LastWrittenValue == canonicalValue:
		return fmt.Sprintf("%s matches: CILS last wrote %q, which is the current stage.", system, canonicalValue)
	case explanation.LastWrittenValue == "":
		return fmt.Sprintf("CILS has not written %s to %s yet; the current stage is %q. Check the history for a pending, retried or parked write.", explanation.Field, system, canonicalValue)
	default:
		return fmt.Sprintf("The stage changed to %q after CILS last wrote %q to %s; the update is queued or retrying. See the history for its status.", canonicalValue, explanation.LastWrittenValue, system)
	}
}
