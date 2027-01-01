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
export PYMGRID_MAX_CORES=1 PYMGRID_MAX_MEMORY_MIB=128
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
# Exercise the real CLI against the isolated CI controller.
(
  demo=$(mktemp -d)
  trap 'rm -rf "$demo"' EXIT
  cp mermaid-diagram.png "$demo/one.png"
  cp mermaid-diagram.png "$demo/two.png"
  ./bin/pymgrid submit --width 640 --height 480 "$demo"
  [[ $(query "SELECT count(*) FROM tasks t JOIN jobs j ON j.id=t.job_id WHERE j.target_width=640 AND j.target_height=480 AND t.status='queued'") == 2 ]]
)
await_count 3
[[ $(query "SELECT count(*) FROM workers WHERE name IN ('ci-1','ci-2','ci-3') AND cpu_cores=1 AND memory_bytes BETWEEN 1 AND 134217728") == 3 ]]
id=$(query "SELECT id FROM workers WHERE name='ci-1'")
kill "${pids[0]}"
wait "${pids[0]}"
await_count 2
[[ $(query "SELECT status FROM workers WHERE id='$id'") == offline ]]
./bin/worker run ci-1 &
pids[0]=$!
await_count 3
[[ $(query "SELECT count(*) FROM workers WHERE name IN ('ci-1','ci-2','ci-3') AND cpu_cores=1 AND memory_bytes BETWEEN 1 AND 134217728") == 3 ]]
[[ $(query "SELECT id FROM workers WHERE name='ci-1'") == "$id" ]]
