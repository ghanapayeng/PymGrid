#!/usr/bin/env bash
set -eu
PYMGRID_API_TOKEN=$(cat .env.api-token)
export PYMGRID_API_TOKEN
pids=()
cleanup() {
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  wait || true
}
trap cleanup EXIT
trap 'exit 0' INT TERM
for i in 1 2 3; do
  ./bin/worker run "worker-$i" &
  pids+=("$!")
  echo "worker-$i PID $!"
done
wait -n
