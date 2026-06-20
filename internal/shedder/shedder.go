package shedder

import (
	"net/http"
	"strings"
)

type Tier int

const (
	Critical   Tier = iota // video segment delivery
	High                   // playback start / manifest
	BestEffort             // recommendations
	Low                    // heartbeat / analytics / everything else
)

func (t Tier) String() string {
	switch t {
	case Critical:
		return "critical"
	case High:
		return "high"
	case BestEffort:
		return "best-effort"
	case Low:
		return "low"
	default:
		return "unknown"
	}
}

// Classify maps a request to a priority tier by URL path prefix.
func Classify(r *http.Request) Tier {
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/segment"):
		return Critical
	case strings.HasPrefix(p, "/manifest"):
		return High
	case strings.HasPrefix(p, "/recommendations"):
		return BestEffort
	default:
		return Low
	}
}

// sheddingThreshold is the utilization (inflight/limit) at or above which a tier
// begins shedding. Lower-value tiers shed earlier so their dropped load frees
// admission slots for critical traffic. Critical is set above the reachable
// utilization range (admission already caps inflight at the limit, so
// utilization tops out near 1.0) and is therefore never proactively shed — it
// is the protected tier.
var sheddingThreshold = map[Tier]float64{
	Low:        0.40,
	BestEffort: 0.55,
	High:       0.75,
	Critical:   2.00,
}

// ShouldShed reports whether a request of the given tier should be shed at the
// current utilization.
func ShouldShed(tier Tier, utilization float64) bool {
	return utilization >= sheddingThreshold[tier]
}
