#!/usr/bin/env bash
# Run only against the disposable CI PostgreSQL service after migrations.
set -eu
PYMGRID_API_TOKEN=$(openssl rand -hex 32)
export PYMGRID_API_TOKEN
./bin/controller serve &
controller=$!
pids=()
cleanup() {
  kill "$controller" "${pids[@]}" 2>/dev/null || true
  wait || true
}
trap cleanup EXIT
curl --retry 10 --retry-connrefused --retry-delay 1 -fsS http://127.0.0.1:8080/ready
for i in 1 2 3; do
  ./bin/worker run "ci-$i" &
  pids+=("$!")
done
query() { psql -XAt -v ON_ERROR_STOP=1 -c "$1"; }
await_count() {
  for _ in {1..35}; do
    if [[ $(query "SELECT count(*) FROM workers WHERE name IN ('ci-1','ci-2','ci-3') AND status='online'") == "$1" ]]; then return 0; fi
    sleep 1
  done
  echo "Expected $1 online workers" >&2
  exit 1
}
await_count 3
id=$(query "SELECT id FROM workers WHERE name='ci-1'")
kill "${pids[0]}"
wait "${pids[0]}"
await_count 2
[[ $(query "SELECT status FROM workers WHERE id='$id'") == offline ]]
./bin/worker run ci-1 &
pids[0]=$!
await_count 3
[[ $(query "SELECT id FROM workers WHERE name='ci-1'") == "$id" ]]
