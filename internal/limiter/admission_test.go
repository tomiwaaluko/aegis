package limiter

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRejectsWhenAtLimit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.InitialLimit = 2
	cfg.MaxLimit = 2
	a := NewAdmission(New(cfg))

	r1, ok1 := a.TryAcquire()
	r2, ok2 := a.TryAcquire()
	_, ok3 := a.TryAcquire()
	if !ok1 || !ok2 {
		t.Fatalf("first two acquires should succeed, got %v %v", ok1, ok2)
	}
	if ok3 {
		t.Fatalf("third acquire should be rejected at limit 2")
	}
	r1()
	r2()
}

func TestUtilization(t *testing.T) {
	cfg := DefaultConfig()
	cfg.InitialLimit = 4
	cfg.MaxLimit = 4
	a := NewAdmission(New(cfg))
	r, _ := a.TryAcquire()
	if got := a.Utilization(); got != 0.25 {
		t.Fatalf("utilization = %v, want 0.25", got)
	}
	r()
}

func TestNeverExceedsMaxLimit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxLimit = 20
	a := NewAdmission(New(cfg))

	var current, max int64
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 500; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, ok := a.TryAcquire()
			if !ok {
				return
			}
			cur := atomic.AddInt64(&current, 1)
			mu.Lock()
			if cur > max {
				max = cur
			}
			mu.Unlock()
			time.Sleep(time.Millisecond)
			atomic.AddInt64(&current, -1)
			release()
		}()
	}
	wg.Wait()
	if max > int64(cfg.MaxLimit) {
		t.Fatalf("max concurrent admitted = %d, exceeds MaxLimit %d", max, cfg.MaxLimit)
	}
}
