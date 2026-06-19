package loadgen

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"time"
)

type Phase struct {
	RPS      int
	Duration time.Duration
}

type Config struct {
	Target    string        // base URL of the proxy under test
	Phases    []Phase       // traffic shape, run in order
	DegradeAt time.Duration // when to POST AdminURL?on=true; 0 disables
	AdminURL  string        // e.g. http://localhost:8081/admin/degrade
}

type Summary struct {
	Total         int                `json:"total"`
	Errors        int                `json:"errors"`
	ErrorRate     float64            `json:"error_rate"`
	P50ms         float64            `json:"p50_ms"`
	P99ms         float64            `json:"p99_ms"`
	P999ms        float64            `json:"p999_ms"`
	ByTier        map[string]int     `json:"by_tier"`         // request count per tier
	ByTierSuccess map[string]float64 `json:"by_tier_success"` // fraction of 2xx/3xx per tier
}

// pathMix is the request blend, roughly modeling live-event traffic.
var pathMix = []struct {
	path string
	tier string
}{
	{"/segment/1", "critical"},
	{"/segment/2", "critical"},
	{"/segment/3", "critical"},
	{"/manifest", "high"},
	{"/recommendations", "best-effort"},
	{"/heartbeat", "low"},
}

// Percentiles returns p50/p99/p999 of the latencies. Input is not mutated.
func Percentiles(latencies []time.Duration) (p50, p99, p999 time.Duration) {
	if len(latencies) == 0 {
		return 0, 0, 0
	}
	s := make([]time.Duration, len(latencies))
	copy(s, latencies)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	pick := func(q float64) time.Duration {
		idx := int(q*float64(len(s))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(s) {
			idx = len(s) - 1
		}
		return s[idx]
	}
	return pick(0.50), pick(0.99), pick(0.999)
}

// Run executes the load profile against cfg.Target and returns a Summary.
func Run(ctx context.Context, cfg Config) (Summary, error) {
	client := &http.Client{Timeout: 5 * time.Second}

	var (
		mu          sync.Mutex
		latencies   []time.Duration
		errors      int
		byTier      = map[string]int{}
		tierSuccess = map[string]int{}
		wg          sync.WaitGroup
	)

	if cfg.DegradeAt > 0 && cfg.AdminURL != "" {
		go func() {
			select {
			case <-ctx.Done():
			case <-time.After(cfg.DegradeAt):
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.AdminURL+"?on=true", nil)
				if err == nil {
					_, _ = client.Do(req)
				}
			}
		}()
	}

	fire := func(path, tier string) {
		defer wg.Done()
		start := time.Now()
		resp, err := client.Get(cfg.Target + path)
		elapsed := time.Since(start)
		mu.Lock()
		defer mu.Unlock()
		latencies = append(latencies, elapsed)
		byTier[tier]++
		if err != nil || resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
			errors++
		}
		// A request counts as a success for its tier only on a 2xx/3xx response.
		// Shed (429/503) and backend failures (5xx) are not successes — this is
		// how the A/B report shows that critical traffic stays served while low
		// tiers are dropped under load.
		if err == nil && resp.StatusCode < 400 {
			tierSuccess[tier]++
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
	}

	mixIdx := 0
	for _, ph := range cfg.Phases {
		if ph.RPS <= 0 {
			continue
		}
		interval := time.Second / time.Duration(ph.RPS)
		ticker := time.NewTicker(interval)
		deadline := time.After(ph.Duration)
	phaseLoop:
		for {
			select {
			case <-ctx.Done():
				ticker.Stop()
				wg.Wait()
				return summarize(latencies, errors, byTier, tierSuccess), ctx.Err()
			case <-deadline:
				ticker.Stop()
				break phaseLoop
			case <-ticker.C:
				m := pathMix[mixIdx%len(pathMix)]
				mixIdx++
				wg.Add(1)
				go fire(m.path, m.tier)
			}
		}
	}
	wg.Wait()
	return summarize(latencies, errors, byTier, tierSuccess), nil
}

func summarize(latencies []time.Duration, errors int, byTier, tierSuccess map[string]int) Summary {
	p50, p99, p999 := Percentiles(latencies)
	total := len(latencies)
	rate := 0.0
	if total > 0 {
		rate = float64(errors) / float64(total)
	}
	byTierSuccess := map[string]float64{}
	for tier, n := range byTier {
		if n > 0 {
			byTierSuccess[tier] = float64(tierSuccess[tier]) / float64(n)
		}
	}
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	return Summary{
		Total:         total,
		Errors:        errors,
		ErrorRate:     rate,
		P50ms:         ms(p50),
		P99ms:         ms(p99),
		P999ms:        ms(p999),
		ByTier:        byTier,
		ByTierSuccess: byTierSuccess,
	}
}
