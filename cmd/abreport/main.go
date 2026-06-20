package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/tomiwaaluko/aegis/internal/loadgen"
)

func load(path string) loadgen.Summary {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read %s: %v", path, err)
	}
	var s loadgen.Summary
	if err := json.Unmarshal(b, &s); err != nil {
		log.Fatalf("parse %s: %v", path, err)
	}
	return s
}

func main() {
	if len(os.Args) != 3 {
		log.Fatalf("usage: abreport <baseline.json> <aegis.json>")
	}
	base := load(os.Args[1])
	aegis := load(os.Args[2])

	fmt.Printf("%-14s %14s %14s\n", "metric", "baseline", "aegis")
	fmt.Printf("%-14s %14d %14d\n", "total", base.Total, aegis.Total)
	fmt.Printf("%-14s %13.1f%% %13.1f%%\n", "error_rate", base.ErrorRate*100, aegis.ErrorRate*100)
	fmt.Printf("%-14s %12.1fms %12.1fms\n", "p50", base.P50ms, aegis.P50ms)
	fmt.Printf("%-14s %12.1fms %12.1fms\n", "p99", base.P99ms, aegis.P99ms)
	fmt.Printf("%-14s %12.1fms %12.1fms\n", "p999", base.P999ms, aegis.P999ms)
	// Per-tier delivery — the headline: critical (segment) traffic stays served
	// under Aegis while a low tier is shed; baseline collapses across the board.
	fmt.Printf("%-14s %13.1f%% %13.1f%%\n", "segment_ok", base.ByTierSuccess["critical"]*100, aegis.ByTierSuccess["critical"]*100)
	fmt.Printf("%-14s %13.1f%% %13.1f%%\n", "manifest_ok", base.ByTierSuccess["high"]*100, aegis.ByTierSuccess["high"]*100)
	fmt.Printf("%-14s %13.1f%% %13.1f%%\n", "low_ok", base.ByTierSuccess["low"]*100, aegis.ByTierSuccess["low"]*100)
}
