# Aegis — Adaptive Reliability Proxy for Live-Event Streaming

Aegis is a single-node Go reverse proxy that keeps a live-event streaming backend
alive under a thundering-herd surge — the failure mode that took down Netflix's
Tyson–Paul fight — using **adaptive concurrency limiting**, **priority-aware load
shedding**, and **per-downstream circuit breaking**.

## Headline result

Under a thundering-herd spike against a 10-capacity backend the unprotected
backend collapses (95% errors, ~5 s median latency). Aegis delivers **11× more
critical video segments** (56.0% vs 4.9%) by shedding low-priority traffic first;
served requests stay fast (~1.8 ms p50) while excess load is rejected instantly
with backpressure (429/503).

| metric                     | baseline (unprotected) | Aegis    |
|----------------------------|------------------------|----------|
| error rate                 | 95.1 %                 | 70.0 %   |
| p50 latency                | 5000 ms                | 1.8 ms   |
| p99 latency                | 5200 ms                | 1674 ms  |
| critical-segment delivery  | 4.9 %                  | 56.0 %   |
| low-priority delivery      | 4.9 %                  | 3.1 %    |

Reproduce: `./scripts/ab.sh` (stop any running Docker stack first — see [Run it](#run-it)).

**Reading these numbers:** Aegis's low p50 (1.8 ms) includes fast backpressure rejections (HTTP 429/503 returned immediately without touching the backend), not only successful responses — so the latency figure reflects "rejected quickly" as much as "served fast." The most meaningful win is the **per-tier delivery**: critical-segment delivery of 56.0% vs the baseline's 4.9% (≈11×), achieved while the unprotected backend collapsed entirely (95% errors, ~5 s median). The correct read is that Aegis keeps served requests fast while shedding excess load instantly, rather than that every request completes 2800× faster.

## How it works

Request path:

```
classify tier → priority shed → circuit breaker → adaptive admission → forward
```

Measured round-trip time feeds back into a gradient limiter (inspired by
Netflix's `concurrency-limits`) that infers the backend's safe concurrency in
real time. An optional `-max-concurrency` flag caps the inferred limit near the
backend's known capacity.

The **circuit breaker** trips only after a configurable number of **consecutive**
downstream 5xx failures — any success resets the failure count — so it guards
against sustained backend outages rather than tripping on isolated errors.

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

## Verification

### Load test — Grafana dashboard

During a thundering-herd spike (`loadgen` at 1500 RPS against a 10-capacity
backend), the **Aegis — Reliability Under Load** dashboard shows the protection
layer doing its job:

![Grafana dashboard during load test](docs/screenshots/grafana-load-test.png)

- **Adaptive limit vs inflight** — the limiter holds concurrency near the
  backend's safe capacity (~8) while inflight tracks the surge.
- **Shed / rejected by tier** — low and best-effort traffic is shed first
  (highest bars); high-tier shedding is next; critical rejections stay lowest,
  confirming priority-aware load shedding under pressure.

Reproduce the dashboard:

```bash
docker compose -f deploy/docker-compose.yml up --build
# Grafana: http://localhost:3000
go run ./cmd/loadgen -target http://localhost:8080 \
  -warm-rps 80 -spike-rps 1500 -degrade-at 0 -out summary.json
```

### A/B benchmark

Run the end-to-end passthrough vs. Aegis comparison (stop Docker first so
`:8080` / `:9090` are free):

```bash
docker compose -f deploy/docker-compose.yml down
./scripts/ab.sh
```

Clean run on 2026-07-04 — matches the headline table above:

![A/B benchmark output from scripts/ab.sh](docs/screenshots/ab-benchmark.png)

| metric | baseline | Aegis |
|--------|----------|-------|
| error rate | 95.4% | 69.9% |
| p50 latency | 5002.7 ms | 1.9 ms |
| p99 latency | 5136.4 ms | 1286.0 ms |
| critical-segment delivery | 4.6% | 56.3% |
| low-priority delivery | 4.5% | 3.0% |

The unprotected backend collapses (~95% errors, ~5 s median); Aegis rejects
excess load instantly (1.9 ms p50 includes fast 429/503 backpressure) and
delivers **12× more critical segments** (56.3% vs 4.6%).

## Run it

Pick **one** mode — Docker **or** native `go run`, not both at once (they
contend for `:8080` and `:9090`).

**Docker (Grafana + Prometheus included):**

```bash
docker compose -f deploy/docker-compose.yml up --build
# Grafana: http://localhost:3000  (dashboard: "Aegis — Reliability Under Load")
```

**Native (three terminals):**

```bash
# terminal 1
go run ./cmd/backend -addr :8081 -capacity 10 -base-delay 20ms -fail-rate 0

# terminal 2
go run ./cmd/aegis -addr :8080 -metrics-addr :9090 \
  -backend http://localhost:8081 -mode aegis -max-concurrency 12

# terminal 3 — smoke test (PowerShell: use curl.exe, not curl)
curl.exe -i http://localhost:8080/segment/1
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
