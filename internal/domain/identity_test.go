package domain

import "testing"

// TestClassifyCandidates: the deterministic matching rule never picks among several (EC-24).
func TestClassifyCandidates(t *testing.T) {
	for candidates, expected := range map[int]MatchOutcome{0: MatchCreate, 1: MatchByDomain, 2: MatchAmbiguous, 7: MatchAmbiguous} {
		if actual := ClassifyCandidates(candidates); actual != expected {
			t.Fatalf("%d candidates: expected %q, got %q", candidates, expected, actual)
		}
	}
}

// TestUsable: only resolved outcomes allow a write.
func TestUsable(t *testing.T) {
	for outcome, expected := range map[MatchOutcome]bool{MatchLinked: true, MatchByDomain: true, MatchCreate: true, MatchAmbiguous: false, MatchNoKey: false, MatchLinkConflict: false} {
		if (MatchResolution{Outcome: outcome}).Usable() != expected {
			t.Fatalf("%s usable should be %v", outcome, expected)
		}
	}
}
