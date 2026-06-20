package limiter

import (
	"testing"
	"time"
)

func TestGrowsWhenHealthy(t *testing.T) {
	g := New(DefaultConfig()) // InitialLimit 10, QueueSize 4, Smoothing 0.5
	g.Update(10*time.Millisecond, 8)
	if got := g.Limit(); got != 12 {
		t.Fatalf("limit after healthy sample = %d, want 12", got)
	}
}

func TestShrinksWhenLatencyInflates(t *testing.T) {
	g := New(DefaultConfig())
	g.Update(10*time.Millisecond, 8) // establishes minRTT=10ms, limit -> 12
	g.Update(40*time.Millisecond, 12) // gradient floored to 0.5 -> limit shrinks
	if got := g.Limit(); got != 11 {
		t.Fatalf("limit after inflated sample = %d, want 11", got)
	}
}

func TestClampsToMaxLimit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxLimit = 12
	g := New(cfg)
	for i := 0; i < 100; i++ {
		g.Update(10*time.Millisecond, g.Limit())
	}
	if got := g.Limit(); got != 12 {
		t.Fatalf("limit = %d, want clamped to 12", got)
	}
}

func TestClampsToMinLimit(t *testing.T) {
	// Under a floored gradient (0.5) the limit naturally converges to
	// QueueSize/(1-floor) = 4/0.5 = 8, so set MinLimit above that floor to
	// actually exercise the clamp.
	cfg := DefaultConfig()
	cfg.MinLimit = 12
	cfg.InitialLimit = 12
	g := New(cfg)
	g.Update(10*time.Millisecond, 8) // establish minRTT = 10ms
	for i := 0; i < 100; i++ {
		g.Update(10*time.Second, 1) // sustained high latency would converge toward 8
	}
	if got := g.Limit(); got != 12 {
		t.Fatalf("limit = %d, want clamped to MinLimit 12", got)
	}
}
