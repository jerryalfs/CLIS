package hubspot

import (
	"fmt"

	"github.com/jery/cils/internal/domain/canonical"
)

// lifecycleToCanonical maps HubSpot's internal lifecyclestage values to canonical stages.
// "evangelist" becomes the neutral "advocate" (DESIGN 3).
var lifecycleToCanonical = map[string]canonical.LifecycleStage{
	"subscriber": canonical.StageSubscriber, "lead": canonical.StageLead,
	"marketingqualifiedlead": canonical.StageMarketingQualified, "salesqualifiedlead": canonical.StageSalesQualified,
	"opportunity": canonical.StageOpportunity, "customer": canonical.StageCustomer,
	"evangelist": canonical.StageAdvocate, "other": canonical.StageOther,
}

// MapLifecycleStage maps a HubSpot value to canonical. A custom stage (HubSpot stores those as
// numeric ids) returns ErrUnknownEnum: the caller keeps the raw value and changes nothing (EC-48).
func MapLifecycleStage(raw string) (canonical.LifecycleStage, error) {
	if stage, known := lifecycleToCanonical[raw]; known {
		return stage, nil
	}
	return canonical.StageUnspecified, fmt.Errorf("%w: hubspot lifecyclestage %q", canonical.ErrUnknownEnum, raw)
}

// LifecycleStageToHubSpot is the reverse mapping, used when writing.
func LifecycleStageToHubSpot(stage canonical.LifecycleStage) (string, error) {
	for raw, mapped := range lifecycleToCanonical {
		if mapped == stage {
			return raw, nil
		}
	}
	return "", fmt.Errorf("%w: canonical stage %q", canonical.ErrUnknownEnum, stage)
}

// hubspotRank orders HubSpot values the way HubSpot enforces "forward only". Unknown (custom)
// values rank 0, so they never block a write.
func hubspotRank(raw string) int {
	stage, err := MapLifecycleStage(raw)
	if err != nil {
		return 0
	}
	return stage.Rank()
}
