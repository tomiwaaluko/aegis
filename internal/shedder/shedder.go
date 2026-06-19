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
// begins shedding. Lower-value tiers shed earlier, protecting critical traffic.
var sheddingThreshold = map[Tier]float64{
	Low:        0.50,
	BestEffort: 0.70,
	High:       0.90,
	Critical:   1.00,
}

// ShouldShed reports whether a request of the given tier should be shed at the
// current utilization.
func ShouldShed(tier Tier, utilization float64) bool {
	return utilization >= sheddingThreshold[tier]
}
