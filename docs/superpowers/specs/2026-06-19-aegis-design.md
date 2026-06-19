# Aegis — Adaptive Reliability Proxy for Live-Event Streaming

> Design spec · 2026-06-19 · Author: Tomiwa Aluko
> Target audience for this artifact: Netflix-style big-tech SWE recruiters and interviewers.

---

## 1. Purpose & Positioning

Aegis is a reverse proxy written in Go that keeps a live-event streaming backend
alive under a thundering-herd traffic surge — the exact failure mode that took
down Netflix's Tyson–Paul fight in November 2024. It does this by adaptively
inferring the backend's safe concurrency in real time, shedding low-priority
traffic first, and circuit-breaking failing dependencies.

**Why this project, for this goal:** The candidate's existing portfolio is strong
on AI product work but has zero from-scratch systems / distributed-systems work —
the single biggest gap for Netflix-tier SWE roles. Aegis directly closes that gap
with a focused, benchmarkable systems primitive built in Go (the language Netflix,
Uber, and Google backends actually run), themed around a real, public Netflix
scaling failure.

### Headline claim (the artifact's reason for existing)

> "Under a 5× main-event traffic surge, Aegis held p99 latency at ~240ms and kept
> video-segment delivery at 99.7%, while an unprotected backend collapsed to
> multi-second latency and 60% errors — by shedding only the lowest-priority ~18%
> of requests."

(Exact numbers are produced by the benchmark harness in Phase 5; the values above
are illustrative targets, not promises. The deliverable is the reproducible
benchmark that yields whatever the real numbers are.)

---

## 2. Scope

**In scope:** A single-node reverse proxy with adaptive concurrency limiting,
priority-aware load shedding, and per-downstream circuit breaking; a tunable demo
backend themed as a live-stream control plane; a load + chaos harness; an
observability stack (Prometheus + Grafana + OpenTelemetry); and an A/B comparison
mode that produces the hero benchmark graph.

**Out of scope:** Multi-node / horizontally-scaled proxy clustering, TLS
termination, real video transport, authentication, and any production CDN concern.
These are explicitly excluded to keep the project focused and finishable in the
3–4 month window. The narrative is "a correct, well-benchmarked single-node
reliability layer," not "a production CDN."

---

## 3. Architecture

```
                          ┌──────────────────────── AEGIS PROXY (Go) ────────────────────────┐
                          │                                                                    │
  Live-event clients      │   ┌──────────┐   ┌──────────┐   ┌──────────┐   ┌──────────────┐   │     ┌─────────────────────┐
  (load + chaos harness) ─┼──▶│ Admission│──▶│ Priority │──▶│   Load   │──▶│   Circuit    │───┼────▶│  Demo Backend (Go)  │
   baseline → 5× surge    │   │ Control  │   │ Classifier│  │ Shedder  │   │   Breaker    │   │     │  "live-stream API"  │
   + injected faults      │   │(adaptive │   │ (tiers)  │   │ (drop    │   │ (per-        │   │     │  /manifest /segment │
                          │   │ conc.    │   │          │   │ low tier │   │  downstream) │◀──┼─────│  /heartbeat /recs   │
                          │   │ limiter) │   │          │   │ first)   │   │              │   │ RTT │  tunable capacity   │
                          │   └────┬─────┘   └──────────┘   └──────────┘   └──────────────┘   │     └─────────────────────┘
                          │        │ feeds measured RTT back into limiter                      │
                          │        └────────────────────────────────────────────────────────  │
                          └────────────────────────────┬───────────────────────────────────────┘
                                                        │ metrics + traces
                                                        ▼
                                       ┌─────────────────────────────────┐
                                       │  Prometheus + Grafana + OTel     │
                                       │  (the live "money-shot" demo)    │
                                       └─────────────────────────────────┘
```

Request flow: client → admission control → priority classification → shed decision
→ circuit breaker → backend → response → measured RTT fed back into the limiter.

---

## 4. Components

### 4.1 Proxy Core
A Go reverse proxy built on `net/http` and the standard library. Every request
passes through a middleware chain: admission → priority → shed → circuit-break →
forward. Design constraint: the hot path must be lock-minimal and allocation-light
so the proxy never becomes the bottleneck it exists to prevent.

### 4.2 Adaptive Concurrency Limiter (the heart)
Instead of a hardcoded rate limit, the limiter infers the backend's safe in-flight
concurrency in real time using a gradient algorithm in the spirit of Netflix's
`concurrency-limits` library and Little's Law. It tracks request RTT, compares a
short-window latency sample against the long-window minimum RTT (the gradient), and
adjusts the in-flight limit AIMD-style: grow while healthy, shrink when latency
inflates — clamping down *before* the backend collapses. This is the component
interviewers will probe hardest and the one no framework provides off the shelf.

### 4.3 Priority-Aware Load Shedder
Classifies each request into a tier matching the streaming theme:
- `segment` — video chunk delivery — **critical**
- `manifest` — playback start — **high**
- `recommendations` — **best-effort**
- `heartbeat` / analytics — **low**

When demand exceeds the adaptive limit, the shedder rejects the lowest tier first
with `429`/`503 + Retry-After`, preserving the core viewing experience under load.

### 4.4 Circuit Breaker
Per-downstream breaker with closed / open / half-open states (mini-Hystrix). Trips
on error-rate or latency threshold and fast-fails rather than piling load onto a
dying dependency. Half-open probes ease it closed during recovery.

### 4.5 Demo Backend
A small Go service themed as a live-stream control plane exposing `/manifest`,
`/segment`, `/heartbeat`, and `/recommendations`. It has tunable capacity
(a semaphore plus simulated work and a deliberately fragile fake dependency) so it
can be made to saturate and collapse on command — giving the benchmarks an honest,
controllable subject.

### 4.6 Load & Chaos Harness
A Go traffic generator producing a realistic live-event shape (calm undercard →
main-event spike → flash crowds) and injecting faults (dependency latency spike,
partial outage). It drives every benchmark and makes the numbers reproducible.

---

## 5. Observability & the A/B "Money Shot"

A first-class component, because it is what reviewers actually see.

- **Metrics (Prometheus):** requests admitted / shed / queued per tier, the current
  adaptive limit, in-flight count, p50/p99/p999 latency, error rate, and
  circuit-breaker state transitions.
- **Tracing (OpenTelemetry):** per-request spans showing *why* a request was shed or
  fast-failed.
- **Grafana dashboard:** the live demo. The hero panel overlays the current adaptive
  limit against p99 latency during the surge — you watch the limiter clamp and hold.
- **A/B comparison mode (killer artifact):** one command runs the identical surge
  against (a) a baseline (no protection / naive static rate limit) and (b) Aegis,
  emitting a single side-by-side graph: baseline goes vertical, Aegis stays flat.
  This graph anchors the README and the launch post.

---

## 6. Failure Handling

| Scenario | Aegis behavior |
|---|---|
| Backend latency climbs | Limiter shrinks the in-flight limit before collapse; excess sheds gracefully |
| Backend dependency dies | Circuit breaker opens, fast-fails with `503 + Retry-After`, stops the pile-up |
| True overload (5× capacity) | Shed lowest tier first; `segment`/`manifest` traffic protected |
| Aegis itself under pressure | Lock-minimal hot path, bounded queues, no unbounded goroutine growth — the proxy must degrade gracefully too |
| Recovery after surge | Half-open breaker probes ease back to closed; limiter re-expands as RTT normalizes |

The governing discipline — *the protection layer must not become the new
bottleneck* — is the senior-level point the project is built to demonstrate.

---

## 7. Testing Strategy

- **Unit:** deterministic limiter tests — feed a synthetic RTT sequence, assert the
  limit grows/shrinks as expected. The correctness backbone.
- **Property test:** the invariant that in-flight requests never exceed the computed
  limit must always hold.
- **Integration:** spin up backend + proxy via Docker Compose, drive a scripted
  surge, assert p99 stays under threshold and shed-rate matches the tier policy.
- **Benchmark / load tests:** the reproducible surge runs that produce the headline
  numbers, committed as scripts so anyone (an interviewer included) can rerun them.

---

## 8. Tech Stack

Go (proxy, backend, load generator) · Prometheus + Grafana · OpenTelemetry ·
Docker Compose to launch the whole stack with one command. Deliberately no web
framework — plain `net/http` plus standard-library concurrency is the stronger
signal for this audience.

---

## 9. Roadmap (3–4 months)

| Phase | Weeks | Deliverable |
|---|---|---|
| 1. Skeleton | 1–2 | Proxy passthrough + demo backend with tunable capacity + `docker compose up` |
| 2. The heart | 3–5 | Adaptive concurrency limiter (gradient algorithm) + unit/property tests |
| 3. Shedding + breaker | 6–7 | Priority tiers, load shedder, circuit breaker |
| 4. Harness + observability | 8–9 | Live-event load shapes, fault injection, Prometheus/Grafana, OTel traces |
| 5. The money shot | 10–11 | A/B comparison mode + hero dashboard + reproducible benchmark scripts |
| 6. Polish & story | 12–14 | README with architecture diagram + benchmark graphs, ~1,500-word design blog post, 90-sec demo video, Show HN / LinkedIn launch |
| Float | reserve | The inevitable thing that breaks |

**MVP cut (if time compresses):** drop the circuit breaker (4.4) and OTel tracing
first; the adaptive limiter + priority shedding + the A/B graph alone still clear
the bar.

---

## 10. Definition of Done

1. `docker compose up` launches proxy + backend + harness + Grafana in one command.
2. The A/B comparison mode produces the hero graph from a single reproducible script.
3. README leads with the architecture diagram and real benchmark numbers.
4. Unit + property + integration tests pass in CI (GitHub Actions).
5. A ~1,500-word design blog post and a 90-second demo video exist and are linked.
6. The repo is public with a single measurable claim, a URL, and the author's name.
