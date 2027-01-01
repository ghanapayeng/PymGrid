# Recovery experiment

## Docker recovery results · 1 January 2027

Two independent GitHub Actions runners each completed two 100-image jobs.
Each trial started three workers and killed one holding an active assignment
after at least 40 successful tasks. All four jobs completed with **100 verified
objects, one expired attempt, one successful retry and zero failed tasks**.
The audit checked unique task keys, input IDs and 160 × 120 PNG dimensions.

| Workflow | Trial | Job elapsed | Live / interrupted / survivor outputs | Attempt history |
| --- | ---: | ---: | --- | --- |
| [13](https://github.com/ghanapayeng/PymGrid/actions/runs/53147596253) | 1 | 135.321 s | 43 / 14 / 43 | [Artifact](https://github.com/ghanapayeng/PymGrid/actions/runs/53147596253/artifacts/18404649855) |
| 13 | 2 | 136.229 s | 43 / 13 / 44 | Same archive |
| [14](https://github.com/ghanapayeng/PymGrid/actions/runs/53147755426) | 1 | 152.279 s | 42 / 14 / 44 | [Artifact](https://github.com/ghanapayeng/PymGrid/actions/runs/53147755426/artifacts/18404174503) |
| 14 | 2 | 107.222 s | 44 / 14 / 42 | Same archive |

Elapsed time is the PostgreSQL job finish time minus creation time. It includes
scheduling, container launches, recovery and object readback. It excludes
setup and the separate final audit. Each runner used a fresh Compose stack
with three local worker processes, Redis Streams, PostgreSQL and MinIO.
The trials used identical synthetic input sets. Artifact links are subject to
GitHub retention limits.

## Results from two clean local runs

Both runs produced 100 distinct PNGs for 100 distinct inputs. Each run
killed worker w2 after it had resized its next image but before it could
commit that result. The other workers remained available. The scheduler
expired exactly one attempt and w1 completed its retry.

| Run | Kill time | Batch elapsed | Outputs by w1 / w2 / w3 | Interrupted input | Expired after | Retry time |
| --- | ---: | ---: | --- | --- | ---: | ---: |
| 1 | 0.247 s | 15.427 s | 43 / 15 / 42 | 59.png | 15.175 s | 0.015 s |
| 2 | 0.266 s | 15.425 s | 43 / 15 / 42 | 49.png | 15.148 s | 0.018 s |

Timing starts after creating the job and launching the three processes and
ends after the final database completion. It excludes setup and the final
file audit. Each run used 101 attempts. Input colours encode the image index.
The audit checked the unique source mapping, pixel identity and 160 × 120
dimensions. The 15-second heartbeat timeout dominated these small batches.

These measurements cover the Go resizer and real PostgreSQL 18 scheduling
functions on Linux with temporary databases. The three local Python worker
processes use pipes and local storage. They do not measure Docker throughput,
gRPC, Redis Streams, MinIO or network latency.

## Reproduce the local experiment

Use a non-root Linux user with Go 1.23+, Python 3, Pillow, PostgreSQL server
binaries and pg_config on PATH. Each invocation builds the resizer, initializes
an empty PostgreSQL data directory, applies both migrations, generates 100
320 × 240 inputs and removes its temporary files on exit.

```sh
git clone https://github.com/ghanapayeng/PymGrid.git
cd PymGrid
go mod download
go test ./...
python3 tests/native_recovery.py
python3 tests/native_recovery.py
```

## Exercise the full stack

Use a fresh clone with a separate Compose project, Docker Compose v2.20+,
Bash, Python 3, GNU Make, curl with SigV4, OpenSSL and free ports 5433,
6380, 8080, 9000, 9001 and 50051. Stop any other local controller first.
Use a unique project name for each trial to avoid reusing previous volumes.

```bash
export COMPOSE_PROJECT_NAME=pymgridtrial$(date +%s)
make up
make test-db
make resize-image
bash tests/pipeline.sh
make down
```

The test creates its own token, launches the controller, checks a two-image
retry and rejects obsolete results. It then submits two 100-image jobs.
After at least 40 successes it stops a worker holding an active attempt.
It requires successful work by all three workers, reassignment to a survivor,
100 verified MinIO objects and valid output metadata and dimensions.
The two attempts reports are pipe-delimited with input, attempt, worker,
status, start and finish time. CI uploads them as the recovery-history artifact.
Use the [checks page](https://github.com/ghanapayeng/PymGrid/actions) for
the full-stack outcome. The local measurements above are independent.

## Open issues

- Workers require one trusted host, shared staged files and Docker access.
- One lease per worker and serialized output commits limit throughput.
- A failure between object upload and database commit can leave an
  uncommitted object. Audit completed jobs before consuming results.
- Verification currently has a 30-second request budget. Large jobs can
  require pagination of the work across requests.
- The experiment uses synthetic, solid-colour images. Test real workloads
  before estimating performance on another machine.
