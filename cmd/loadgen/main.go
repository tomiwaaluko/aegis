package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"time"

	"github.com/tomiwaaluko/aegis/internal/loadgen"
)

func main() {
	target := flag.String("target", "http://localhost:8080", "proxy base URL")
	admin := flag.String("admin", "http://localhost:8081/admin/degrade", "backend degrade admin URL")
	warmRPS := flag.Int("warm-rps", 50, "warmup RPS")
	spikeRPS := flag.Int("spike-rps", 500, "main-event spike RPS")
	out := flag.String("out", "summary.json", "output JSON path")
	degradeAt := flag.Duration("degrade-at", 8*time.Second, "inject backend fault at this offset (0 disables)")
	flag.Parse()

	cfg := loadgen.Config{
		Target:    *target,
		AdminURL:  *admin,
		DegradeAt: *degradeAt,
		Phases: []loadgen.Phase{
			{RPS: *warmRPS, Duration: 5 * time.Second},   // calm undercard
			{RPS: *spikeRPS, Duration: 10 * time.Second}, // main-event spike
			{RPS: *warmRPS, Duration: 5 * time.Second},   // cooldown
		},
	}

	summary, err := loadgen.Run(context.Background(), cfg)
	if err != nil {
		log.Fatalf("loadgen: %v", err)
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatalf("create %s: %v", *out, err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(summary); err != nil {
		log.Fatalf("encode: %v", err)
	}
	log.Printf("wrote %s: total=%d errRate=%.3f p99=%.1fms", *out, summary.Total, summary.ErrorRate, summary.P99ms)
}
