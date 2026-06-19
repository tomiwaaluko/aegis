package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/tomiwaaluko/aegis/internal/backend"
)

func main() {
	addr := flag.String("addr", ":8081", "listen address")
	capacity := flag.Int("capacity", 50, "max concurrent requests before queueing")
	baseDelay := flag.Duration("base-delay", 20*time.Millisecond, "simulated work per request")
	failRate := flag.Float64("fail-rate", 0.5, "error fraction while degraded")
	flag.Parse()

	srv := backend.New(backend.Config{Capacity: *capacity, BaseDelay: *baseDelay, FailRate: *failRate})
	log.Printf("backend listening on %s (capacity=%d)", *addr, *capacity)
	log.Fatal(http.ListenAndServe(*addr, srv))
}
