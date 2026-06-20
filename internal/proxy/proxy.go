package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/tomiwaaluko/aegis/internal/breaker"
	"github.com/tomiwaaluko/aegis/internal/limiter"
	"github.com/tomiwaaluko/aegis/internal/shedder"
)

// Metrics is the observability hook set. NopMetrics provides a zero-cost default.
type Metrics interface {
	Admitted(tier string)
	Shed(tier string)
	Rejected(tier string)
	BreakerOpen(tier string)
	Observe(tier string, statusCode int, seconds float64)
	SetLimit(limit int)
	SetInflight(n int)
}

// NopMetrics is a no-op Metrics implementation.
type NopMetrics struct{}

func (NopMetrics) Admitted(string)              {}
func (NopMetrics) Shed(string)                  {}
func (NopMetrics) Rejected(string)              {}
func (NopMetrics) BreakerOpen(string)           {}
func (NopMetrics) Observe(string, int, float64) {}
func (NopMetrics) SetLimit(int)                 {}
func (NopMetrics) SetInflight(int)              {}

// Proxy is the Aegis reliability proxy.
type Proxy struct {
	admission *limiter.Admission
	breaker   *breaker.Breaker
	rp        *httputil.ReverseProxy
	metrics   Metrics
}

func New(backendURL string, a *limiter.Admission, b *breaker.Breaker, m Metrics) (*Proxy, error) {
	u, err := url.Parse(backendURL)
	if err != nil {
		return nil, err
	}
	return &Proxy{admission: a, breaker: b, rp: httputil.NewSingleHostReverseProxy(u), metrics: m}, nil
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tier := shedder.Classify(r)
	name := tier.String()

	// 1. Priority load shedding.
	if shedder.ShouldShed(tier, p.admission.Utilization()) {
		p.metrics.Shed(name)
		writeBackpressure(w, http.StatusServiceUnavailable)
		return
	}

	// 2. Circuit breaker.
	if !p.breaker.Allow() {
		p.metrics.BreakerOpen(name)
		writeBackpressure(w, http.StatusServiceUnavailable)
		return
	}

	// 3. Adaptive admission control.
	release, ok := p.admission.TryAcquire()
	if !ok {
		p.metrics.Rejected(name)
		writeBackpressure(w, http.StatusTooManyRequests)
		return
	}
	defer release()

	p.metrics.Admitted(name)
	p.metrics.SetLimit(p.admission.Limit())
	p.metrics.SetInflight(p.admission.Inflight())

	// 4. Forward and record outcome.
	sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	start := time.Now()
	p.rp.ServeHTTP(sw, r)
	p.metrics.Observe(name, sw.status, time.Since(start).Seconds())
	if sw.status >= 500 {
		p.breaker.Failure()
	} else {
		p.breaker.Success()
	}
}

func writeBackpressure(w http.ResponseWriter, code int) {
	w.Header().Set("Retry-After", "1")
	w.WriteHeader(code)
	_, _ = w.Write([]byte("aegis: backpressure\n"))
}

// statusWriter assumes it owns the response: it captures the first WriteHeader status; later WriteHeader calls are ignored.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusWriter) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status = code
		s.wroteHeader = true
		s.ResponseWriter.WriteHeader(code)
	}
}
