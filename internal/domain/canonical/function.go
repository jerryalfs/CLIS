package canonical

import (
	"fmt"
)

// Rank orders stages for "highest wins" rules. 0 means outside the ranking (unspecified, other).
func (stage LifecycleStage) Rank() int { return lifecycleRank[stage] }

// ParseLifecycleStage validates a wire value. Unknown values return ErrUnknownEnum so callers
// keep the raw value aside and never guess a lifecycle change (EC-48).
func ParseLifecycleStage(raw string) (LifecycleStage, error) {
	candidate := LifecycleStage(raw)
	if _, ranked := lifecycleRank[candidate]; ranked || candidate == StageOther {
		return candidate, nil
	}
	return StageUnspecified, fmt.Errorf("%w: lifecycle stage %q", ErrUnknownEnum, raw)
}
