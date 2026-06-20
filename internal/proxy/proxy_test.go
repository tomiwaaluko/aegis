package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tomiwaaluko/aegis/internal/breaker"
	"github.com/tomiwaaluko/aegis/internal/limiter"
)

func newProxy(t *testing.T, backendURL string, initialLimit int) *Proxy {
	t.Helper()
	cfg := limiter.DefaultConfig()
	cfg.InitialLimit = initialLimit
	cfg.MaxLimit = initialLimit
	a := limiter.NewAdmission(limiter.New(cfg))
	b := breaker.New(breaker.Config{FailureThreshold: 100, Cooldown: time.Second})
	p, err := New(backendURL, a, b, NopMetrics{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestForwardsHappyPath(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer backend.Close()

	p := newProxy(t, backend.URL, 10)
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/segment/1", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("happy path got %d %q", rec.Code, rec.Body.String())
	}
}

func TestShedsLowTierUnderLoad(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	// Limit 4; pre-acquire 2 slots so utilization = 0.5 -> Low tier sheds.
	p := newProxy(t, backend.URL, 4)
	r1, _ := p.admission.TryAcquire()
	r2, _ := p.admission.TryAcquire()
	defer r1()
	defer r2()

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/heartbeat", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("low tier at 0.5 utilization got %d, want 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatalf("shed response must set Retry-After")
	}
}

func TestRejectsWhenBreakerOpen(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	cfg := limiter.DefaultConfig()
	a := limiter.NewAdmission(limiter.New(cfg))
	b := breaker.New(breaker.Config{FailureThreshold: 1, Cooldown: time.Hour})
	b.Failure() // trip open
	p, _ := New(backend.URL, a, b, NopMetrics{})

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/segment/1", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("open breaker got %d, want 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatalf("open-breaker response must set Retry-After")
	}
}

func TestPassthroughForwards(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("pt"))
	}))
	defer backend.Close()

	h, err := NewPassthrough(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/segment/1", nil))
	if rec.Body.String() != "pt" {
		t.Fatalf("passthrough body = %q, want pt", rec.Body.String())
	}
}
