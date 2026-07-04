#!/usr/bin/env bash
set -euo pipefail

# Why this exists:
# On Windows 11 with Smart App Control enabled, `go test` (especially `-race`)
# compiles fresh, unsigned `*.test.exe` binaries that SAC blocks with
# "An Application Control policy has blocked this file" before they can run.
# SAC's verdict is signature/cloud-reputation based, not path based, so moving
# GOTMPDIR does not help. Running the suite inside a Linux container sidesteps
# SAC entirely while testing the exact same source.
#
# Usage:
#   scripts/test.sh                 # runs: go test ./... -race
#   scripts/test.sh ./internal/... -v
#   GO_IMAGE=golang:1.22 scripts/test.sh
#
# Native `go test` still works for any package whose result is cached or whose
# binary SAC happens to trust; this script is the reliable fallback.

IMAGE="${GO_IMAGE:-golang:1.23}"

# Default to the full race suite when no args are given.
if [[ "$#" -eq 0 ]]; then
  set -- ./... -race
fi

# Clear GOTMPDIR inside the container so Go uses its own default temp dir.
exec docker run --rm \
  -v "$(pwd):/app" -w /app \
  -e GOTMPDIR= -e GOFLAGS= \
  "$IMAGE" go test "$@"
