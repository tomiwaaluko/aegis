# ISSUES.md

Issue log: bugs, failing tests, and unexpected blockers resolved during
implementation. Newest entries at the bottom of each task group. Each entry
records the problem, the root cause, and the fix applied.

> Note: this log was reconstructed on 2026-06-21 from the commit history; the
> entries below were not captured live as the conventions intend. Going forward,
> append an entry as part of closing out the task in which the issue was found.

## Task 1/4 — Backend admin + breaker timing

- **`/admin/degrade` accepted any method and returned the wrong content-type.**
  - *Problem:* the fault-injection endpoint responded to GET and emitted a
    mismatched error content-type.
  - *Root cause:* missing method guard and an unset `Content-Type` on the error
    path.
  - *Fix:* restricted the endpoint to POST and corrected the error content-type.
    (commit `db3a9b9`)

- **`breaker.setNow` read/written without holding the mutex.**
  - *Problem:* the injectable clock seam was touched outside the lock, a data
    race under `-race` with concurrent callers.
  - *Root cause:* `setNow` mutated breaker state without taking the breaker mutex.
  - *Fix:* guarded `setNow` with the breaker mutex. (commit `a902850`)

## Task 2 — Adaptive concurrency limiter

- **`MinLimit` clamp test asserted the wrong convergence target.**
  - *Problem:* the test expected the limit to converge to 1 under sustained
    latency inflation.
  - *Root cause:* with the configured `MinLimit`, AIMD shrink clamps at 8, not 1;
    the assertion misread the floor.
  - *Fix:* corrected the expected value to 8. (commit `63e9b0f`)

## Task 6 — Proxy middleware chain

- **`statusWriter` could call `WriteHeader` twice.**
  - *Problem:* on certain rejection/forward paths the response status was written
    twice, producing a superfluous-`WriteHeader` warning and an unreliable
    recorded status code.
  - *Root cause:* the wrapper did not track whether the header had already been
    written.
  - *Fix:* guarded `statusWriter` against double `WriteHeader`; also added an
    assertion that the breaker rejection path sets `Retry-After`. (commit `393a047`)

## Task 9 — Load & chaos harness

- **Percentile index formula was off.**
  - *Problem:* the latency-percentile index could land out of range / pick the
    wrong sample.
  - *Root cause:* the index computation was not floor-based and clamped.
  - *Fix:* switched to a floor-based, clamped percentile index. (commit `dd268f3`)

- **Fault-injection POST ignored context cancellation.**
  - *Problem:* the loadgen admin POST did not respect the run context, so it
    could outlive cancellation / shutdown.
  - *Root cause:* the request was built without the cancellable context.
  - *Fix:* made the fault-injection POST context-aware. (commit `8e6b045`)

## Task 10 — A/B integration

- **The demo told the wrong story: the unprotected baseline never collapsed.**
  - *Problem:* with the original backend model, an unprotected baseline degraded
    gracefully instead of melting down, so Aegis's concurrency limiting looked
    like plain throttling rather than collapse prevention.
  - *Root cause:* the backend modeled overload as a graceful semaphore queue
    rather than congestion collapse (super-linear latency growth past capacity).
  - *Fix:* re-modeled backend overload as congestion collapse; made `critical`
    the genuinely protected tier (never proactively shed) and shed lower tiers
    earlier to free admission slots for it; added `-max-concurrency` to cap the
    adaptive limit near the backend's known capacity. (commit `63c4d3c`)

## Environment — `go test` blocked by Windows Smart App Control

- **`go test ./... -race` fails with "An Application Control policy has blocked
  this file" on some packages (e.g. `loadgen`, `shedder`).**
  - *Problem:* `fork/exec ...\loadgen.test.exe: An Application Control policy has
    blocked this file`, intermittently per package — cached/trusted packages pass
    while freshly compiled ones fail.
  - *Root cause:* Windows 11 Smart App Control is enabled
    (`HKLM\SYSTEM\CurrentControlSet\Control\CI\Policy` →
    `VerifiedAndReputablePolicyState = 0x1`). Each `go test` run, especially with
    `-race`, builds a brand-new unsigned `*.test.exe`; SAC blocks executables that
    are neither signed nor cloud-reputable, and its verdict is per-binary, hence
    the intermittency. It is signature/reputation based, not path based, so the
    `GOTMPDIR=C:\Users\gokug\.go-build-tmp` workaround does not help. Not a code
    or test bug — the same source passes cleanly inside a Linux container.
  - *Fix:* added `scripts/test.sh`, which runs the suite inside a `golang`
    container where SAC does not apply (verified: `loadgen` and `shedder` pass
    race-clean). The permanent native fix is to disable Smart App Control
    (Windows Security → App & browser control → Smart App Control → Off), but that
    is a one-way, system-wide change left to the user's discretion.
