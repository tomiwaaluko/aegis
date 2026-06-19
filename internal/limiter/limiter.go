package limiter

import (
	"math"
	"time"
)

// Config controls the gradient limiter's behavior.
type Config struct {
	MinLimit      int
	MaxLimit      int
	InitialLimit  int
	QueueSize     float64 // additive headroom each update
	Smoothing     float64 // 0..1; how fast the limit moves toward the new estimate
	GradientFloor float64 // lower clamp on the gradient, e.g. 0.5
}

// DefaultConfig returns tuned defaults used across the project.
func DefaultConfig() Config {
	return Config{
		MinLimit:      1,
		MaxLimit:      200,
		InitialLimit:  10,
		QueueSize:     4,
		Smoothing:     0.5,
		GradientFloor: 0.5,
	}
}

// Gradient is an adaptive concurrency limiter inspired by Netflix's
// concurrency-limits gradient algorithm. It is NOT safe for concurrent use;
// the Admission gate serializes all access.
type Gradient struct {
	cfg    Config
	limit  float64
	minRTT time.Duration
}

func New(cfg Config) *Gradient {
	return &Gradient{cfg: cfg, limit: float64(cfg.InitialLimit)}
}

// Limit returns the current concurrency limit as an integer.
func (g *Gradient) Limit() int { return int(g.limit) }

// Update folds one completed-request sample into the limit. sampleRTT is the
// observed round-trip time; inflight is the in-flight count when it completed.
func (g *Gradient) Update(sampleRTT time.Duration, inflight int) {
	if sampleRTT <= 0 {
		return
	}
	if g.minRTT == 0 || sampleRTT < g.minRTT {
		g.minRTT = sampleRTT
	}
	gradient := float64(g.minRTT) / float64(sampleRTT)
	if gradient < g.cfg.GradientFloor {
		gradient = g.cfg.GradientFloor
	}
	if gradient > 1 {
		gradient = 1
	}
	newLimit := g.limit*gradient + g.cfg.QueueSize
	g.limit += g.cfg.Smoothing * (newLimit - g.limit)
	g.limit = math.Max(float64(g.cfg.MinLimit), math.Min(float64(g.cfg.MaxLimit), g.limit))
}
