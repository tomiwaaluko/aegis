package shedder

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func req(path string) *http.Request { return httptest.NewRequest(http.MethodGet, path, nil) }

func TestClassify(t *testing.T) {
	cases := map[string]Tier{
		"/segment/9":       Critical,
		"/manifest":        High,
		"/recommendations": BestEffort,
		"/heartbeat":       Low,
		"/anything-else":   Low,
	}
	for path, want := range cases {
		if got := Classify(req(path)); got != want {
			t.Fatalf("Classify(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestTierString(t *testing.T) {
	if Critical.String() != "critical" || BestEffort.String() != "best-effort" {
		t.Fatalf("tier strings wrong: %q %q", Critical.String(), BestEffort.String())
	}
}

func TestShouldShed(t *testing.T) {
	// Low sheds at >=0.40, BestEffort >=0.55, High >=0.75; Critical is the
	// protected tier and is never shed across the reachable utilization range.
	if !ShouldShed(Low, 0.40) {
		t.Fatalf("Low should shed at 0.40")
	}
	if ShouldShed(Low, 0.39) {
		t.Fatalf("Low should not shed at 0.39")
	}
	if !ShouldShed(High, 0.75) {
		t.Fatalf("High should shed at 0.75")
	}
	if ShouldShed(High, 0.74) {
		t.Fatalf("High should not shed at 0.74")
	}
	if ShouldShed(Critical, 1.0) {
		t.Fatalf("Critical (protected tier) should not shed even at full utilization")
	}
}
