package loadgen

import (
	"testing"
	"time"
)

func TestPercentiles(t *testing.T) {
	lat := make([]time.Duration, 1000)
	for i := 0; i < 1000; i++ {
		lat[i] = time.Duration(i+1) * time.Millisecond // 1ms..1000ms
	}
	p50, p99, p999 := Percentiles(lat)
	if p50 != 500*time.Millisecond {
		t.Fatalf("p50 = %v, want 500ms", p50)
	}
	if p99 != 990*time.Millisecond {
		t.Fatalf("p99 = %v, want 990ms", p99)
	}
	if p999 != 999*time.Millisecond {
		t.Fatalf("p999 = %v, want 999ms", p999)
	}
}

func TestPercentilesEmpty(t *testing.T) {
	p50, p99, p999 := Percentiles(nil)
	if p50 != 0 || p99 != 0 || p999 != 0 {
		t.Fatalf("empty percentiles must be zero, got %v %v %v", p50, p99, p999)
	}
}

func TestSummarizePerTierSuccess(t *testing.T) {
	lat := make([]time.Duration, 10)
	for i := range lat {
		lat[i] = time.Millisecond
	}
	byTier := map[string]int{"critical": 8, "low": 2}
	tierSuccess := map[string]int{"critical": 8, "low": 1}
	s := summarize(lat, 1, byTier, tierSuccess)
	if s.ByTierSuccess["critical"] != 1.0 {
		t.Fatalf("critical success = %v, want 1.0", s.ByTierSuccess["critical"])
	}
	if s.ByTierSuccess["low"] != 0.5 {
		t.Fatalf("low success = %v, want 0.5", s.ByTierSuccess["low"])
	}
}
