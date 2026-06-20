package breaker

import (
	"testing"
	"time"
)

func TestOpensAfterThreshold(t *testing.T) {
	b := New(Config{FailureThreshold: 3, Cooldown: time.Second})
	for i := 0; i < 3; i++ {
		b.Failure()
	}
	if b.Allow() {
		t.Fatalf("breaker should be open after 3 failures")
	}
	if b.State() != Open {
		t.Fatalf("state = %v, want open", b.State())
	}
}

func TestHalfOpenAfterCooldown(t *testing.T) {
	b := New(Config{FailureThreshold: 1, Cooldown: time.Second})
	now := time.Now()
	b.setNow(func() time.Time { return now })
	b.Failure() // trips open
	if b.Allow() {
		t.Fatalf("should be open immediately after trip")
	}
	now = now.Add(2 * time.Second) // advance past cooldown
	if !b.Allow() {
		t.Fatalf("should allow a probe once half-open")
	}
	if b.State() != HalfOpen {
		t.Fatalf("state = %v, want half-open", b.State())
	}
}

func TestHalfOpenSuccessCloses(t *testing.T) {
	b := New(Config{FailureThreshold: 1, Cooldown: time.Second})
	now := time.Now()
	b.setNow(func() time.Time { return now })
	b.Failure()
	now = now.Add(2 * time.Second)
	_ = b.Allow() // transitions to half-open
	b.Success()
	if b.State() != Closed {
		t.Fatalf("state = %v, want closed after half-open success", b.State())
	}
}

func TestHalfOpenFailureReopens(t *testing.T) {
	b := New(Config{FailureThreshold: 1, Cooldown: time.Second})
	now := time.Now()
	b.setNow(func() time.Time { return now })
	b.Failure()
	now = now.Add(2 * time.Second)
	_ = b.Allow() // half-open
	b.Failure()
	if b.Allow() {
		t.Fatalf("half-open failure should re-open the breaker")
	}
}
