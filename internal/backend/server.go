package backend

import (
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"sync/atomic"
	"time"
)

// Config tunes how the demo backend saturates and fails under load.
type Config struct {
	Capacity  int           // concurrency served at base latency; beyond it, latency grows super-linearly (overload)
	BaseDelay time.Duration // simulated work per request at or below capacity
	FailRate  float64       // fraction of requests that error while degraded (0..1)
}

// Server is a live-stream control-plane stand-in whose latency collapses under
// overload (a thundering herd), so an unprotected caller melts down while a
// concurrency-limited one stays healthy.
type Server struct {
	cfg      Config
	inflight atomic.Int64
	degraded atomic.Bool
	mux      *http.ServeMux
}

// New builds a Server. Capacity < 1 is treated as 1.
func New(cfg Config) *Server {
	if cfg.Capacity < 1 {
		cfg.Capacity = 1
	}
	s := &Server{cfg: cfg, mux: http.NewServeMux()}
	s.mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	s.mux.HandleFunc("POST /admin/degrade", s.handleDegrade)
	s.mux.HandleFunc("/segment/", s.work)
	s.mux.HandleFunc("/manifest", s.work)
	s.mux.HandleFunc("/recommendations", s.work)
	s.mux.HandleFunc("/heartbeat", s.work)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func (s *Server) handleDegrade(w http.ResponseWriter, r *http.Request) {
	s.degraded.Store(r.URL.Query().Get("on") == "true")
	w.WriteHeader(http.StatusOK)
}

// work models a congestion-collapsing service: at or below capacity it runs at
// base latency, but past capacity latency grows with the square of the load
// factor (queue/thrash runaway), so an unprotected backend melts down under a
// thundering herd. When degraded, it also fails a fraction of requests.
func (s *Server) work(w http.ResponseWriter, r *http.Request) {
	n := s.inflight.Add(1)
	defer s.inflight.Add(-1)

	load := float64(n) / float64(s.cfg.Capacity)
	delay := s.cfg.BaseDelay
	if load > 1 {
		delay = time.Duration(float64(s.cfg.BaseDelay) * load * load)
	}
	if s.degraded.Load() {
		delay += s.cfg.BaseDelay * 3
		if rand.Float64() < s.cfg.FailRate {
			time.Sleep(delay)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"ok":false,"error":"dependency"}`))
			return
		}
	}
	time.Sleep(delay)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "path": r.URL.Path})
}
