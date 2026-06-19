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
	Capacity  int           // max concurrent requests before others queue on the semaphore
	BaseDelay time.Duration // simulated work per request
	FailRate  float64       // fraction of requests that error while degraded (0..1)
}

// Server is a live-stream control-plane stand-in with tunable capacity.
type Server struct {
	cfg      Config
	sem      chan struct{}
	degraded atomic.Bool
	mux      *http.ServeMux
}

// New builds a Server. Capacity < 1 is treated as 1.
func New(cfg Config) *Server {
	if cfg.Capacity < 1 {
		cfg.Capacity = 1
	}
	s := &Server{cfg: cfg, sem: make(chan struct{}, cfg.Capacity), mux: http.NewServeMux()}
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

// work blocks on the capacity semaphore (so latency balloons under load), then
// simulates work and, when degraded, fails at FailRate.
func (s *Server) work(w http.ResponseWriter, r *http.Request) {
	s.sem <- struct{}{}
	defer func() { <-s.sem }()

	delay := s.cfg.BaseDelay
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
