# PymGrid

PymGrid is a distributed image-processing prototype for one laptop. The first
demo will split 100 images across three workers, stop one worker midway and
check that every input has exactly one output with the requested dimensions.
The report will show elapsed time, task assignments and retries.

![PymGrid architecture](mermaid-diagram.png)

## Progress through Day 3

| Day | Scope |
| --- | --- |
| 1 | Define the architecture and worker failure test |
| 2 | Create Go entry points for the controller, worker and CLI |
| 3 | Run PostgreSQL, Redis and MinIO locally with Docker Compose |

The commands currently support help and version flags. Job submission,
scheduling, worker recovery and image processing are planned.
[Follow the 20-day build log](https://github.com/ghanapayeng/ghanapayeng/blob/main/PymGrid.md).

## Run locally

Use Go 1.23 or later, GNU Make, OpenSSL, curl and Docker with Compose v2.20+
on Linux, macOS or WSL. Start Docker first.

```sh
make test
./bin/controller --help
./bin/worker --version
./bin/pymgrid --help
make up
```

`make test` builds all three commands, runs Go vet and unit tests, then
checks each binary. `make up` generates random passwords in a private,
ignored `.env` on first use. It starts the services and checks them.
Run `make smoke` to repeat the checks or `docker compose ps` to inspect status.

| Service | Local address | Check |
| --- | --- | --- |
| PostgreSQL | 127.0.0.1:5432 | Authenticated SELECT 1 in database pymgrid |
| Redis | 127.0.0.1:6379 | PING returns PONG |
| MinIO | 127.0.0.1:9000 | HTTP readiness endpoint |
| MinIO console | http://127.0.0.1:9001 | Sign in as pymgrid with MINIO_ROOT_PASSWORD |

PostgreSQL uses user `pymgrid` and `POSTGRES_PASSWORD`. Keep the original
`.env` with your volumes. Changing it alone does not rotate an initialized
database password. Redis has no password. Use this stack only on a trusted
development machine. All published ports bind to loopback. The MinIO image
is built locally from a pinned GitHub release with a SHA-256 check.

Run `make down` to stop the stack while keeping the named data volumes.

## Planned data flow

The CLI submits a folder to the controller. The controller records jobs and
attempts in PostgreSQL, queues tasks in Redis Streams and dispatches them
to workers over gRPC. Workers read inputs and write results through MinIO.
The controller verifies the outputs and reassigns unfinished tasks after
a missed heartbeat. Database migrations are next on the roadmap.
