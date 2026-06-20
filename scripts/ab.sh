#!/usr/bin/env bash
set -euo pipefail

# Build everything.
go build -o bin/backend   ./cmd/backend
go build -o bin/aegis     ./cmd/aegis
go build -o bin/loadgen   ./cmd/loadgen
go build -o bin/abreport  ./cmd/abreport

# Let any on-access antivirus scan of the freshly-built binaries settle before
# we execute them (newly written .exe files can be briefly locked on Windows).
sleep 5

# wait_until_up polls a URL until it responds or times out (~15s).
wait_until_up() {
  local url="$1"
  for _ in $(seq 1 30); do
    if curl -s -o /dev/null "$url"; then return 0; fi
    sleep 0.5
  done
  echo "timed out waiting for $url" >&2
  return 1
}

run_scenario() {
  local mode="$1" out="$2"
  ./bin/backend -addr :8081 -capacity 10 -base-delay 20ms -fail-rate 0 &
  local backend_pid=$!
  ./bin/aegis -addr :8080 -metrics-addr :9090 -backend http://localhost:8081 -mode "$mode" -max-concurrency 12 &
  local aegis_pid=$!

  # Ensure both processes are actually serving before driving load.
  wait_until_up http://localhost:8081/healthz
  wait_until_up http://localhost:8080/heartbeat

  # Pure-overload money shot: a thundering-herd spike, no injected backend fault
  # (-degrade-at 0 disables it), so the story is purely about admission control
  # and priority shedding under load.
  ./bin/loadgen -target http://localhost:8080 -admin http://localhost:8081/admin/degrade \
    -warm-rps 80 -spike-rps 1500 -degrade-at 0 -out "$out"

  kill "$aegis_pid" "$backend_pid" 2>/dev/null || true
  wait "$aegis_pid" "$backend_pid" 2>/dev/null || true
  sleep 1
}

run_scenario passthrough baseline.json
run_scenario aegis       aegis.json

./bin/abreport baseline.json aegis.json
