package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/tomiwaaluko/aegis/internal/breaker"
	"github.com/tomiwaaluko/aegis/internal/limiter"
	"github.com/tomiwaaluko/aegis/internal/metrics"
	"github.com/tomiwaaluko/aegis/internal/proxy"
)

func main() {
	addr := flag.String("addr", ":8080", "proxy listen address")
	metricsAddr := flag.String("metrics-addr", ":9090", "metrics listen address")
	backendURL := flag.String("backend", "http://localhost:8081", "backend base URL")
	mode := flag.String("mode", "aegis", "aegis | passthrough")
	flag.Parse()

	reg := prometheus.NewRegistry()
	m := metrics.NewProm(reg)

	var handler http.Handler
	switch *mode {
	case "passthrough":
		h, err := proxy.NewPassthrough(*backendURL)
		if err != nil {
			log.Fatalf("passthrough: %v", err)
		}
		handler = h
	default:
		adm := limiter.NewAdmission(limiter.New(limiter.DefaultConfig()))
		br := breaker.New(breaker.Config{FailureThreshold: 5, Cooldown: 2 * time.Second})
		p, err := proxy.New(*backendURL, adm, br, m)
		if err != nil {
			log.Fatalf("proxy: %v", err)
		}
		handler = p
	}

	go func() {
		mux := http.NewServeMux()
		mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
		log.Printf("metrics on %s", *metricsAddr)
		log.Fatal(http.ListenAndServe(*metricsAddr, mux))
	}()

	log.Printf("aegis (mode=%s) listening on %s -> %s", *mode, *addr, *backendURL)
	log.Fatal(http.ListenAndServe(*addr, handler))
}
