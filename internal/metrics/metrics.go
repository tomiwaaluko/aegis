package metrics

import (
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Prom implements proxy.Metrics backed by Prometheus.
type Prom struct {
	admitted *prometheus.CounterVec
	shed     *prometheus.CounterVec
	rejected *prometheus.CounterVec
	breaker  *prometheus.CounterVec
	latency  *prometheus.HistogramVec
	limit    prometheus.Gauge
	inflight prometheus.Gauge
}

func NewProm(reg prometheus.Registerer) *Prom {
	f := promauto.With(reg)
	return &Prom{
		admitted: f.NewCounterVec(prometheus.CounterOpts{Name: "aegis_admitted_total", Help: "Requests admitted."}, []string{"tier"}),
		shed:     f.NewCounterVec(prometheus.CounterOpts{Name: "aegis_shed_total", Help: "Requests shed by priority."}, []string{"tier"}),
		rejected: f.NewCounterVec(prometheus.CounterOpts{Name: "aegis_rejected_total", Help: "Requests rejected by admission control."}, []string{"tier"}),
		breaker:  f.NewCounterVec(prometheus.CounterOpts{Name: "aegis_breaker_open_total", Help: "Requests blocked by an open breaker."}, []string{"tier"}),
		latency:  f.NewHistogramVec(prometheus.HistogramOpts{Name: "aegis_request_seconds", Help: "Forwarded request latency.", Buckets: prometheus.DefBuckets}, []string{"tier", "code"}),
		limit:    f.NewGauge(prometheus.GaugeOpts{Name: "aegis_limit", Help: "Current adaptive concurrency limit."}),
		inflight: f.NewGauge(prometheus.GaugeOpts{Name: "aegis_inflight", Help: "Current in-flight admitted requests."}),
	}
}

func (p *Prom) Admitted(t string)    { p.admitted.WithLabelValues(t).Inc() }
func (p *Prom) Shed(t string)        { p.shed.WithLabelValues(t).Inc() }
func (p *Prom) Rejected(t string)    { p.rejected.WithLabelValues(t).Inc() }
func (p *Prom) BreakerOpen(t string) { p.breaker.WithLabelValues(t).Inc() }
func (p *Prom) SetLimit(n int)       { p.limit.Set(float64(n)) }
func (p *Prom) SetInflight(n int)    { p.inflight.Set(float64(n)) }
func (p *Prom) Observe(t string, code int, sec float64) {
	p.latency.WithLabelValues(t, strconv.Itoa(code)).Observe(sec)
}

// Compile-time assertion that *Prom satisfies proxy.Metrics.
var _ interface {
	Admitted(string)
	Shed(string)
	Rejected(string)
	BreakerOpen(string)
	Observe(string, int, float64)
	SetLimit(int)
	SetInflight(int)
} = (*Prom)(nil)
