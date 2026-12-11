package canonical

import "testing"

// TestLifecycleRankIsStrictlyIncreasing guards the funnel order the lifecycle rules depend on.
func TestLifecycleRankIsStrictlyIncreasing(t *testing.T) {
	ordered := []LifecycleStage{StageSubscriber, StageLead, StageMarketingQualified, StageSalesQualified, StageOpportunity, StageCustomer, StageAdvocate}
	for index := 1; index < len(ordered); index++ {
		if ordered[index].Rank() <= ordered[index-1].Rank() {
			t.Fatalf("%q must rank above %q", ordered[index], ordered[index-1])
		}
	}
}
