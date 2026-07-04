# HANDOFF.md

Cross-tool continuity log. Append-at-top: prepend a new dated entry before
ending a session, before switching between Claude Code and Codex, and at the
close of finishing-a-development-branch. Cover: what changed, why, open
questions, and the next concrete step.

---

## 2026-07-04 — README verification + project close-out

**What changed.**
- Ran the stack locally (Docker + native), reproduced `./scripts/ab.sh` cleanly
  after stopping Docker (95.4% → 69.9% errors; 4.6% → 56.3% critical segments).
- Added `docs/screenshots/` (Grafana load-test + `ab.sh` terminal output) and a
  **Verification** section to the README with clearer run instructions.
- Ignored `/summary.json`; removed stray `public/` screenshot duplicate.
- Rewrote git history to drop `Co-Authored-By: Claude` trailers from all commits.

**Why.** The MVP is complete and now has committed, reproducible proof in the
README. Authorship on the branch should reflect the user only.

**Open questions.**
- Task 12 (OpenTelemetry) remains the documented optional cut — mark "won't do"
  in the plan if closing the project formally.

**Next concrete step.** Push `main` (force-with-lease required after history
rewrite) or open a PR if preferred.

---

## 2026-06-21 — `go test -race` blocked by Smart App Control

**What changed.**
- Diagnosed `go test ./... -race` failing on `loadgen`/`shedder` with
  "An Application Control policy has blocked this file". Root cause is Windows 11
  Smart App Control (`VerifiedAndReputablePolicyState = 0x1`) blocking freshly
  built, unsigned `*.test.exe` binaries — not a code/test bug. The same source
  passes race-clean inside a Linux container.
- Added `scripts/test.sh` to run the suite in a `golang` container (SAC does not
  apply there); verified `loadgen` and `shedder` pass.
- Logged the issue in `ISSUES.md`.

**Why.** Native `-race` runs are unreliable on this machine until SAC is disabled;
the container runner gives a deterministic green path without weakening the OS.

**Open questions.**
- Whether the user wants to disable Smart App Control (one-way, system-wide) to
  restore native `go test -race`, or keep using the container runner.
- `GOTMPDIR` is set to `C:\Users\gokug\.go-build-tmp` (process scope only); it is
  an ineffective leftover workaround for this and can be unset.

**Next concrete step.** Run `bash scripts/test.sh` for race-sensitive runs. If
native runs are desired, disable SAC via Windows Security.

---

## 2026-06-21 — Status reconciliation + process logs

**What changed.**
- Audited the repo against the 13-task plan. Confirmed Tasks 1–11 and Task 13
  are complete: all packages and binaries build, `go vet ./...` is clean, and
  `go test ./...` passes (race-clean on `limiter`, `breaker`, `proxy`). The
  docker-compose stack, `scripts/ab.sh`, README with real numbers, and CI all
  exist.
- Corrected the stale `AGENTS.md` "Project status" section — it still claimed
  the repo was pre-implementation with no Go code written.
- Created `ISSUES.md`, reconstructed from the commit history (the fix commits
  for the limiter clamp test, breaker `setNow` mutex, proxy double-`WriteHeader`,
  loadgen percentile/context bugs, and the Task 10 overload-dynamics refactor).
- Created this `HANDOFF.md`.

**Why.** The functional deliverable (the proxy + the A/B benchmark) was finished,
but the repo's own conventions (HANDOFF.md, ISSUES.md) and its status doc had
not been maintained, so a fresh agent or reader would have been misled.

**Open questions.**
- Task 12 (OpenTelemetry tracing) is intentionally cut — it's the plan's
  documented MVP cut line. Decide whether to implement it or formally close the
  plan with Task 12 marked "won't do."
- The benchmark numbers in the README came from an earlier `scripts/ab.sh` run;
  no `bench-results.txt` is committed. Consider committing a captured run for
  provenance.

**Next concrete step.** Decide on Task 12 (implement vs. close as won't-do). If
closing the branch, follow finishing-a-development-branch.
