# AGENTS.md

This file provides guidance to Codex, Cursor, and Claude Code (claude.ai/code) when working with code in this repository.

## Project status

This repo is **implemented and passing**. Tasks 1–11 and Task 13 of the plan are complete: all
library packages and binaries exist, `go build ./...` / `go vet ./...` are clean, and
`go test ./...` passes (race-clean on the concurrency-critical packages). The docker-compose
stack, the `scripts/ab.sh` A/B benchmark, the README with real numbers, and CI are all in
place. **Task 12 (OpenTelemetry tracing) is intentionally cut** — the plan marks it as the
documented MVP cut line, optional, and safe to skip.

The two source-of-truth documents remain authoritative for *why* the code is shaped the way it
is and for any future changes:

- `docs/superpowers/specs/2026-06-19-aegis-design.md` — the design spec (what & why).
- `docs/superpowers/plans/2026-06-19-aegis.md` — the implementation plan (the authoritative
  build order, exact interfaces, full code, and tests for every task). When spec and plan
  disagree, **the plan wins** (e.g. middleware order — see below).

New work should continue to follow the plan's discipline: strictly TDD (write the failing
test, run it red, implement, run it green, commit), one logical change at a time.

## What Aegis is

Aegis is a single-node reverse proxy in Go that keeps a live-event streaming backend alive
under a thundering-herd traffic surge. It does this with three primitives: an **adaptive
concurrency limiter** (the heart), **priority-aware load shedding**, and **per-downstream
circuit breaking** — proven by a reproducible A/B benchmark (unprotected passthrough vs. full
Aegis). The deliverable's reason for existing is the benchmark graph, not a production CDN.

## Architecture

Three small binaries plus pure, independently-tested library packages:

- `cmd/aegis` — the proxy (`-mode aegis|passthrough`, `-backend`, `-addr`, `-metrics-addr`).
- `cmd/backend` — demo live-stream backend with tunable capacity (saturates/fails on command).
- `cmd/loadgen` — load + chaos harness (live-event traffic shapes + fault injection).
- `cmd/abreport` — reads two loadgen JSON summaries and prints the A/B table.
- `internal/limiter` — `Gradient` adaptive limiter + concurrency-safe `Admission` gate.
- `internal/breaker` — circuit breaker (closed/open/half-open).
- `internal/shedder` — tier classifier + utilization-based shed decision.
- `internal/proxy` — middleware chain + reverse proxy + `Metrics` interface; `passthrough.go` is the A/B baseline.
- `internal/metrics` — Prometheus implementation of `proxy.Metrics`.
- `internal/backend`, `internal/loadgen` — logic behind the matching `cmd/` binaries.
- `deploy/` — `docker-compose.yml`, Prometheus config, Grafana provisioning + dashboard.

**Request flow (middleware order the proxy actually implements):**
`classify tier → shed → breaker → admission (TryAcquire) → forward → record outcome`.
The measured RTT from each completed request is fed back into the adaptive limiter (via the
`Admission` release func), which grows the in-flight limit while healthy and shrinks it
AIMD-style when latency inflates — clamping down *before* the backend collapses.

The governing discipline, and the senior-level point the project exists to prove: **the
protection layer must never become the new bottleneck.** Keep the hot path lock-minimal and
allocation-light; use bounded queues; no unbounded goroutine growth.

## Hard constraints (do not violate)

- **Module path:** `github.com/tomiwaaluko/aegis` — every import path assumes this verbatim.
- **Go 1.22+** (uses `math/rand/v2` and `atomic.Bool`).
- **No web framework.** HTTP is `net/http` + `net/http/httputil` only. Do **not** add
  Gin/Echo/Fiber — plain stdlib is a deliberate signal for the target audience.
- **Library packages (`limiter`, `breaker`, `shedder`) are pure and deterministic:** no I/O,
  unit-testable with injected clocks/inputs. No `time.Now()` in branchable logic without an
  injection seam (see `breaker.setNow`).
- **Concurrency safety:** `Admission` and `Breaker` are called from many goroutines and MUST be
  concurrency-safe. The bare `Gradient` limiter is NOT concurrency-safe and is only ever
  touched while holding the `Admission` mutex.
- **Tier names are exact strings** (used as metric labels and asserted in tests):
  `critical`, `high`, `best-effort`, `low`.
- **Backpressure responses:** shed/breaker rejections return `503` with `Retry-After: 1`;
  admission-limit rejections return `429` with `Retry-After: 1`.
- **Out of scope** (keep it finishable): multi-node clustering, TLS termination, real video
  transport, auth, CDN concerns.

## Commands

```bash
# First-time module bootstrap (Task 1 of the plan)
go mod init github.com/tomiwaaluko/aegis && go mod edit -go=1.22

# Build / vet everything
go build ./...
go vet ./...

# Test
go test ./...                              # all packages
go test ./internal/limiter/ -v            # one package
go test ./internal/limiter/ -race -v      # with the race detector (use for Admission/Breaker)
go test ./internal/breaker/ -run TestOpensAfterThreshold -v   # a single test

# Run the stack locally (manual smoke)
go run ./cmd/backend                       # backend on :8081
go run ./cmd/aegis                         # proxy on :8080, metrics on :9090
curl -i localhost:8080/segment/1           # -> 200
curl -s localhost:9090/metrics | grep aegis_admitted_total

# Full stack + the A/B "money shot"
docker compose -f deploy/docker-compose.yml up
scripts/ab.sh                              # orchestrates the A/B benchmark run
```

## Conventions

- **Commits:** Conventional Commits (`feat:`, `test:`, `chore:`, `docs:`). The plan commits at
  the end of every task.
- **Worktrees:** feature work happens in git worktrees under `.worktrees/` (gitignored). The
  Aegis work currently lives on the `aegis` branch / worktree; `master` holds only the spec.

## Cross-tool continuity (HANDOFF.md)
Maintain HANDOFF.md as an append-at-top log. Before ending a session, before
switching between Claude Code and Codex, and at the close of
finishing-a-development-branch, prepend a dated entry covering: what changed,
why, open questions, and the next concrete step. Do this proactively, don't
wait to be asked.

## Issue log (ISSUES.md)
Whenever a bug, failing test, or unexpected blocker gets resolved during
implementation, append an entry to ISSUES.md: the problem, the root cause,
and the fix applied. Anchor this to systematic-debugging and to
subagent-driven-development's per-task review, write the entry as part of
closing out the task, not as an afterthought.