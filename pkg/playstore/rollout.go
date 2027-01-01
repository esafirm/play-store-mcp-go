package playstore

import (
	"fmt"
	"strings"
)

// CheckRollout returns the fraction of users a release goes to, above 0 and up to 1. An invalid value
// is an error, never a full rollout. Production, including form factors such as wear:production, has
// no default: reaching every user must be asked for.
func CheckRollout(track string, rollout *float64) (float64, error) {
	if rollout == nil {
		if track == "production" || strings.HasSuffix(track, ":production") {
			return 0, fmt.Errorf("set the rollout: a %s release needs to say how many users get it", track)
		}
		return 1, nil
	}
	if !(*rollout > 0 && *rollout <= 1) {
		return 0, fmt.Errorf("the rollout must be above 0%% and at most 100%%, got %g%%", *rollout*100)
	}
	return *rollout, nil
}
