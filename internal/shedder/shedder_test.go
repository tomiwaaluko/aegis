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
	// Low sheds at >=0.50, BestEffort >=0.70, High >=0.90, Critical >=1.00.
	if !ShouldShed(Low, 0.50) {
		t.Fatalf("Low should shed at 0.50")
	}
	if ShouldShed(Low, 0.49) {
		t.Fatalf("Low should not shed at 0.49")
	}
	if ShouldShed(Critical, 0.99) {
		t.Fatalf("Critical should not shed at 0.99")
	}
	if !ShouldShed(Critical, 1.0) {
		t.Fatalf("Critical should shed at full saturation")
	}
}
