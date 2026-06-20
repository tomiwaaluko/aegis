# Aegis — Adaptive Reliability Proxy for Live-Event Streaming

Aegis is a single-node Go reverse proxy that keeps a live-event streaming backend
alive under a thundering-herd surge — the failure mode that took down Netflix's
Tyson–Paul fight — using **adaptive concurrency limiting**, **priority-aware load
shedding**, and **per-downstream circuit breaking**.

## Headline result

Under a thundering-herd spike against a 10-capacity backend the unprotected
backend collapses (95% errors, ~5 s median latency). Aegis holds median latency
at **~1.8 ms** (~2800× better) and delivers **11× more critical video segments**
by shedding low-priority traffic first.

| metric                     | baseline (unprotected) | Aegis    |
|----------------------------|------------------------|----------|
| error rate                 | 95.1 %                 | 70.0 %   |
| p50 latency                | 5000 ms                | 1.8 ms   |
| p99 latency                | 5200 ms                | 1674 ms  |
| critical-segment delivery  | 4.9 %                  | 56.0 %   |
| low-priority delivery      | 4.9 %                  | 3.1 %    |

Reproduce: `./scripts/ab.sh`

## How it works

Request path:

```
classify tier → priority shed → circuit breaker → adaptive admission → forward
```

Measured round-trip time feeds back into a gradient limiter (inspired by
Netflix's `concurrency-limits`) that infers the backend's safe concurrency in
real time. An optional `-max-concurrency` flag caps the inferred limit near the
backend's known capacity.

**Tiers (highest priority first):**

| tier         | paths              | shedding policy                    |
|--------------|--------------------|------------------------------------|
| `critical`   | `/segment/...`     | never proactively shed             |
| `high`       | `/manifest/...`    | shed when queue is heavily loaded  |
| `best-effort`| `/recommend/...`   | shed earlier                       |
| `low`        | `/heartbeat`       | shed first; freed slots go to critical |

Lower tiers shed earlier so their dropped load frees admission slots for critical
traffic.

### Architecture

```mermaid
flowchart LR
    Client -->|HTTP| Classify["Tier Classify\n(shedder)"]
    Classify -->|tier| Shed["Priority Shed\n(shedder)"]
    Shed -->|pass| CB["Circuit Breaker\n(breaker)"]
    CB -->|allow| Admit["Adaptive Admission\n(limiter)"]
    Admit -->|acquire| Backend["Upstream Backend"]
    Backend -->|RTT| Gradient["Gradient Limiter\nfeedback loop"]
    Gradient --> Admit
    Shed -->|drop| R1["503 Shed"]
    CB -->|open| R2["503 Open"]
    Admit -->|full| R3["503 Overload"]
```

## Run it

```bash
docker compose -f deploy/docker-compose.yml up --build
# Grafana: http://localhost:3000  (dashboard: "Aegis — Reliability Under Load")
```

## Layout

```
cmd/
  aegis/      reverse proxy binary
  backend/    simulated streaming backend (capacity, delay, fault injection)
  loadgen/    load generator (warm-up ramp + thundering-herd spike)
  abreport/   A/B report from JSON result files
internal/
  limiter/    gradient adaptive limiter + admission gate
  breaker/    per-downstream circuit breaker
  shedder/    tier classification + priority shedding policy
  proxy/      middleware chain (classify → shed → break → admit → forward)
  metrics/    Prometheus instrumentation
  backend/    backend test helpers
  loadgen/    load generator library
scripts/
  ab.sh       end-to-end A/B benchmark (builds, runs both scenarios, reports)
deploy/
  docker-compose.yml   Aegis + backend + Prometheus + Grafana
```

## Tests

```bash
go test ./...
```

All packages pass cleanly. Race detection is enabled in CI (`go test ./... -race`).
