package backend

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestServer() *Server {
	return New(Config{Capacity: 4, BaseDelay: time.Millisecond, FailRate: 0})
}

func TestHealthz(t *testing.T) {
	srv := newTestServer()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", rec.Code)
	}
}

func TestSegmentReturnsJSON(t *testing.T) {
	srv := newTestServer()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/segment/42", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("segment status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q, want application/json", ct)
	}
}

func TestDegradeRaisesErrorRate(t *testing.T) {
	srv := New(Config{Capacity: 8, BaseDelay: time.Millisecond, FailRate: 1.0})
	// Turn on degraded mode.
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/admin/degrade?on=true", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("degrade toggle status = %d, want 200", rec.Code)
	}
	// With FailRate 1.0 and degraded on, segment must fail.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/segment/1", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("degraded segment status = %d, want 500", rec.Code)
	}
}
