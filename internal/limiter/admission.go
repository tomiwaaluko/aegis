package limiter

import (
	"sync"
	"time"
)

// Admission gates concurrent requests using a Gradient limiter. Safe for
// concurrent use.
type Admission struct {
	mu       sync.Mutex
	lim      *Gradient
	inflight int
}

func NewAdmission(g *Gradient) *Admission { return &Admission{lim: g} }

func (a *Admission) Inflight() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.inflight
}

func (a *Admission) Limit() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lim.Limit()
}

// Utilization returns inflight / limit. Returns 1 when the limit is non-positive.
func (a *Admission) Utilization() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	lim := a.lim.Limit()
	if lim <= 0 {
		return 1
	}
	return float64(a.inflight) / float64(lim)
}

// TryAcquire admits a request when inflight < limit. On success it returns a
// release func (call exactly once) and true; otherwise nil and false.
func (a *Admission) TryAcquire() (release func(), ok bool) {
	a.mu.Lock()
	if a.inflight >= a.lim.Limit() {
		a.mu.Unlock()
		return nil, false
	}
	a.inflight++
	a.mu.Unlock()

	start := time.Now()
	var once sync.Once
	return func() {
		once.Do(func() {
			rtt := time.Since(start)
			a.mu.Lock()
			a.lim.Update(rtt, a.inflight)
			a.inflight--
			a.mu.Unlock()
		})
	}, true
}
