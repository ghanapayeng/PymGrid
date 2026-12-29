# PymGrid

PymGrid is a distributed image-processing prototype for one laptop. The first
demo will split 100 images across three workers, stop one worker midway and
check that every input has exactly one output with the requested dimensions.
The report will show elapsed time, task assignments and retries.

![PymGrid architecture](mermaid-diagram.png)

## Progress through Day 4

| Day | Scope |
| --- | --- |
| 1 | Define the architecture and worker failure test |
| 2 | Create Go entry points for the controller, worker and CLI |
| 3 | Run PostgreSQL, Redis and MinIO locally with Docker Compose |
| 4 | Connect the Go controller to PostgreSQL and migrate workers, jobs, tasks and attempts |

Job submission,
scheduling, worker recovery and image processing are planned.
[Follow the 20-day build log](https://github.com/ghanapayeng/ghanapayeng/blob/main/PymGrid.md).

## Connect to an existing local PostgreSQL database

With Go 1.23+, GNU Make and Bash installed, run this from the repository
root in a terminal, outside psql. Docker is optional for this path.

```sh
make local-db
```

This builds the controller, prompts privately for the local postgres user's
password and connects to the existing pymgrid database at 127.0.0.1:5432.
It applies migration 001 and checks the four tables. The password lasts only
for the command. The Docker .env is separate. Use this administrative login
only for local setup.

For another role or database, use the PostgreSQL environment variables
PGHOST, PGPORT, PGUSER, PGDATABASE and PGSSLMODE with the built controller.
Use a protected ~/.pgpass file for password authentication.
Local TCP defaults to disabled SSL. Set PGSSLMODE explicitly for remote hosts.

```sh
./bin/controller migrate
./bin/controller db-check
```

The migration takes a transaction lock and records the version in
public.pymgrid_migrations. Running it again preserves existing data.
Each input has one task per job. Attempts track assignments and retries.
Only one running or successful attempt is allowed per task.

If Go is unavailable, apply the same SQL through Ubuntu's local socket
and check the controller separately once Go is installed.

```sh
sudo -u postgres psql -X -v ON_ERROR_STOP=1 -d pymgrid < internal/database/001_initial.sql
```

## Run the Docker development stack

Use Go 1.23 or later, GNU Make, OpenSSL, curl and Docker with Compose v2.20+
on Linux, macOS or WSL. Start Docker first.

```sh
make test
./bin/controller --help
./bin/worker --version
./bin/pymgrid --help
make up
make test-db
```

`make test` builds all three commands, runs Go vet and unit tests, then
checks each binary. `make up` generates random passwords in a private,
ignored `.env` on first use. It starts the services and checks them.
`make test-db` migrates Docker PostgreSQL twice and checks constraints with rolled-back test data.
Run `make smoke` to repeat the checks or `docker compose ps` to inspect status.

| Service | Local address | Check |
| --- | --- | --- |
| PostgreSQL | 127.0.0.1:5433 | Authenticated SELECT 1 in database pymgrid |
| Redis | 127.0.0.1:6380 | PING returns PONG |
| MinIO | 127.0.0.1:9000 | HTTP readiness endpoint |
| MinIO console | http://127.0.0.1:9001 | Sign in as pymgrid with MINIO_ROOT_PASSWORD |

Redis uses port 6380 on the host and `redis:6379` inside Compose.
If 6380 is busy, add `PYMGRID_REDIS_PORT=6381` to the existing `.env`
and rerun `make up`. Keep the same setting for host-side Redis clients.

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
a missed heartbeat. The controller health endpoint and authentication are next.
