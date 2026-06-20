package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestCountersIncrement(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewProm(reg)
	m.Admitted("critical")
	m.Admitted("critical")
	m.Shed("low")

	if got := testutil.ToFloat64(m.admitted.WithLabelValues("critical")); got != 2 {
		t.Fatalf("admitted{critical} = %v, want 2", got)
	}
	if got := testutil.ToFloat64(m.shed.WithLabelValues("low")); got != 1 {
		t.Fatalf("shed{low} = %v, want 1", got)
	}
}

func TestGaugesSet(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewProm(reg)
	m.SetLimit(37)
	m.SetInflight(12)
	if got := testutil.ToFloat64(m.limit); got != 37 {
		t.Fatalf("limit = %v, want 37", got)
	}
	if got := testutil.ToFloat64(m.inflight); got != 12 {
		t.Fatalf("inflight = %v, want 12", got)
	}
}
