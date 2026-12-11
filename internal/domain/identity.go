package domain

// MatchOutcome says how a canonical record was resolved to a record in another system.
type MatchOutcome string

const (
	MatchLinked       MatchOutcome = "already_linked"
	MatchByDomain     MatchOutcome = "matched_by_domain"
	MatchCreate       MatchOutcome = "created"
	MatchAmbiguous    MatchOutcome = "ambiguous"
	MatchNoKey        MatchOutcome = "no_match_key"
	MatchLinkConflict MatchOutcome = "link_conflict"
)

// MatchResolution is the result. Ref is set only when Usable() is true.
type MatchResolution struct {
	Ref        RecordRef
	Outcome    MatchOutcome
	Candidates int
}

// Usable reports whether the caller may write to Ref, or must hand the case to a steward.
func (resolution MatchResolution) Usable() bool {
	return resolution.Outcome == MatchLinked || resolution.Outcome == MatchByDomain || resolution.Outcome == MatchCreate
}

// ClassifyCandidates is the deterministic matching rule for a domain search (DESIGN 3):
// no candidate means create one, exactly one means link it, more than one means a human
// decides (EC-24). CILS never picks one of several candidates by itself. Pure: no I/O.
func ClassifyCandidates(candidateCount int) MatchOutcome {
	switch {
	case candidateCount == 0:
		return MatchCreate
	case candidateCount == 1:
		return MatchByDomain
	default:
		return MatchAmbiguous
	}
}
