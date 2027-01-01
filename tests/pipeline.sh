#!/usr/bin/env bash
# Disposable Compose CI stack only. Simulate one lost assignment, then use a live worker.
set -euo pipefail
export PGHOST=127.0.0.1 PGPORT=5433 PGUSER=pymgrid PGDATABASE=pymgrid PYMGRID_PIPELINE=1
PGPASSWORD=$(docker compose exec -T postgres printenv POSTGRES_PASSWORD)
MINIO_ROOT_PASSWORD=$(docker compose exec -T minio printenv MINIO_ROOT_PASSWORD)
PYMGRID_API_TOKEN=$(openssl rand -hex 32)
export PGPASSWORD MINIO_ROOT_PASSWORD PYMGRID_API_TOKEN
query(){ docker compose exec -T postgres psql -XAtq -U pymgrid -d pymgrid -v ON_ERROR_STOP=1 -c "$1"; }
folder=$(mktemp -d)
pids=()
cleanup(){
 for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
 wait || true
 rm -rf "$folder"
}
trap cleanup EXIT
./bin/controller serve &
pids+=("$!")
curl --retry 15 --retry-connrefused --retry-delay 1 -fsS http://127.0.0.1:8080/ready
cp mermaid-diagram.png "$folder/a.png"
cp mermaid-diagram.png "$folder/b.png"
job=$(./bin/pymgrid submit --width 80 --height 60 "$folder" | awk '{print $3}')
[[ $job =~ ^[a-f0-9-]{36}$ ]]
lost=$(query "INSERT INTO workers(name,status,last_heartbeat_at,cpu_cores,memory_bytes) VALUES ('lost','online',now(),1,536870912) RETURNING id")
for i in {1..15}; do
  attempt=$(query "SELECT id FROM attempts WHERE worker_id='$lost' AND status='running'")
  [[ -n $attempt ]] && break
  sleep 1
done
[[ -n $attempt ]]
query "UPDATE workers SET last_heartbeat_at=now()-interval '1 minute' WHERE id='$lost'"
./bin/worker run live &
pids+=("$!")
timeout 100 ./bin/pymgrid status --watch "$job"
[[ $(query "SELECT count(DISTINCT output_key) FROM tasks WHERE job_id='$job' AND status='succeeded'") == 2 ]]
[[ $(query "SELECT status FROM attempts WHERE id='$attempt'") == expired ]]
for pair in "$lost:$attempt" "$(query "SELECT worker_id||':'||id FROM attempts WHERE status='succeeded' LIMIT 1")"; do
  code=$(curl -sS -o /dev/null -w '%{http_code}' -X POST -H "Authorization: Bearer $PYMGRID_API_TOKEN" "http://127.0.0.1:8080/api/v1/pipeline?worker=${pair%:*}&attempt=${pair#*:}")
  [[ $code == 409 ]]
done
./bin/pymgrid verify "$job" | grep "Verified 2 PNG"

# Run two 100-image trials on this disposable stack. Reuse the live worker.
python3 - "$folder" <<'PY'
from pathlib import Path
import sys,struct,zlib
def chunk(kind, data):
    return struct.pack(">I",len(data))+kind+data+struct.pack(">I",zlib.crc32(kind+data))
folder=Path(sys.argv[1])
for f in folder.glob("*.png"):
    f.unlink()
for i in range(100):
    raw=(b"\0"+bytes([i,90,180])*320)*240
    (folder/f"{i}.png").write_bytes(b"\x89PNG\r\n\x1a\n"+chunk(b"IHDR",struct.pack(">IIBBBBB",320,240,8,2,0,0,0))+chunk(b"IDAT",zlib.compress(raw))+chunk(b"IEND",b""))
PY
./bin/worker run survivor &
pids+=("$!")
for trial in 1 2; do
  victim="interrupted-$trial"
  ./bin/worker run "$victim" &
  pid=$!
  pids+=("$pid")
  for i in {1..30}; do
    [[ $(query "SELECT count(*) FROM workers WHERE status='online' AND name IN ('live','survivor','$victim')") == 3 ]] && break
    sleep 1
  done
  job=$(./bin/pymgrid submit --width 160 --height 120 "$folder" | awk '{print $3}')
  [[ $job =~ ^[a-f0-9-]{36}$ ]]
  deadline=$((SECONDS+240))
  until [[ $(query "SELECT count(*) FROM tasks WHERE job_id='$job' AND status='succeeded'") -ge 40 ]]; do
    ((SECONDS < deadline)) || exit 1
    sleep 2
  done
  # Freeze the process before checking its lease to avoid a completion race.
  while true; do
    ((SECONDS < deadline)) || exit 1
    kill -STOP "$pid"
    lost_task=$(query "SELECT t.id FROM tasks t JOIN attempts a ON t.id=a.task_id JOIN workers w ON a.worker_id=w.id WHERE t.job_id='$job' AND a.status='running' AND w.name='$victim'")
    [[ -n $lost_task ]] && break
    kill -CONT "$pid"
    sleep 1
  done
  kill -KILL "$pid"
  wait "$pid" || true
  unset 'pids[-1]'
  timeout 300 ./bin/pymgrid status --watch "$job"
  ./bin/pymgrid verify "$job" | grep 'Verified 100 PNG'
  [[ $(query "SELECT count(DISTINCT worker_id) FROM attempts a JOIN tasks t ON a.task_id=t.id WHERE job_id='$job' AND a.status='succeeded'") == 3 ]]
  [[ $(query "SELECT count(*) FROM attempts WHERE task_id='$lost_task' AND status='expired'") == 1 ]]
  [[ $(query "SELECT count(*) FROM attempts a JOIN workers w ON w.id=a.worker_id WHERE task_id='$lost_task' AND a.status='succeeded' AND w.name!='$victim'") == 1 ]]
  query "SELECT j.id,j.finished_at-j.created_at AS elapsed,w.name,a.status,count(*) FROM attempts a JOIN tasks t ON t.id=a.task_id JOIN jobs j ON j.id=t.job_id JOIN workers w ON w.id=a.worker_id WHERE j.id='$job' GROUP BY j.id,w.name,a.status"
  query "SELECT t.input_key,a.attempt_no,w.name,a.status,a.started_at,a.finished_at FROM attempts a JOIN tasks t ON t.id=a.task_id JOIN workers w ON w.id=a.worker_id WHERE t.job_id='$job' ORDER BY t.input_key,a.attempt_no" >"attempts-$trial.txt"
done
