# PymGrid

**Ubuntu installer** · [Intel/AMD 64-bit](https://github.com/ghanapayeng/PymGrid/releases/download/v0.2.0/pymgrid_0.2.0_amd64.deb) · [ARM64](https://github.com/ghanapayeng/PymGrid/releases/download/v0.2.0/pymgrid_0.2.0_arm64.deb)

From the download directory run `sudo apt install ./pymgrid_0.2.0_$(dpkg --print-architecture).deb`. Launch with `pymgrid` or the Applications menu. Remove with `sudo apt remove pymgrid`.

**[Download PymGrid Desktop](https://github.com/ghanapayeng/PymGrid/releases/latest)** · [Installation guide](docs/desktop.md) · [MIT license](LICENSE)

Resize JPEG and PNG batches locally on Ubuntu, Windows and macOS. The native desktop app opens its own window and bundles its runtime. No browser or local web server is required. Save numbered PNGs as a ZIP, or submit to the local cluster described below. No Docker installation is required for local processing.

PymGrid is a distributed image-processing prototype for one laptop. The first
demo will split 100 images across three workers, stop one worker midway and
check that every input has exactly one output with the requested dimensions.
The report will show elapsed time, task assignments and retries.

![PymGrid architecture](mermaid-diagram.png)

## Hosted downloads and API

[Download page](https://pymgrid-api.onrender.com/) · [API configuration](https://pymgrid-api.onrender.com/health)

Render serves the website and cloud intake API separately from the local controller.
The health endpoint reports which settings are present. It does not test provider access.
Desktop cluster mode still requires the local controller and its token.
Cloud intake has no processing worker yet.

Configure these variables in the hosting dashboard. Keep secrets out of Git and desktop builds.

| Service | Environment variables |
| --- | --- |
| Supabase Auth | `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY` |
| Neon PostgreSQL | `DATABASE_URL` |
| Upstash Redis | `UPSTASH_REDIS_REST_URL`, `UPSTASH_REDIS_REST_TOKEN` |
| Supabase Storage | `SUPABASE_STORAGE_BUCKET` (private bucket, see below) |
| Cloudflare R2 (alternative if the Supabase bucket is unset) | `R2_ACCOUNT_ID`, `R2_BUCKET`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY` |

For Supabase Storage, create a private `pymgrid-inputs` bucket for JPEG and PNG
files up to 8 MB. Limit INSERT and SELECT to authenticated non-anonymous
users whose UUID is the first folder in the object path. The API forwards
the caller's Supabase session. Never use a service role key here.

## Implementation through Day 20

| Day | Scope |
| --- | --- |
| 1 | Define the architecture and worker failure test |
| 2 | Create Go entry points for the controller, worker and CLI |
| 3 | Run PostgreSQL, Redis and MinIO locally with Docker Compose |
| 4 | Connect the Go controller to PostgreSQL and migrate workers, jobs, tasks and attempts |
| 5 | Add controller health, PostgreSQL readiness and authenticated status endpoints |
| 6 | Register three local gRPC workers and detect missed heartbeats |
| 7 | Report CPU and memory on each heartbeat and cap each worker’s contribution |
| 8 | Submit a local image folder and queue one task per image |
| 9 | Schedule by capacity into per-worker Redis Streams |
| 10 | Dispatch to registered workers and track active attempts |
| 11 | Run a PNG or JPEG resize in a restricted Docker container |
| 12 | Store PNG outputs in MinIO and check digests, dimensions and task IDs |
| 13 | Report live progress, assignments, retries and elapsed time |
| 14 | Expire lost attempts and reassign unfinished work |
| 15 | Test duplicate, late and missing results |
| 16 | Stop a worker during a 100-image batch |
| 17 | Automate recovery and record per-attempt history |
| 18 | Repeat from a clean PostgreSQL setup |
| 19 | Monitor live workers and jobs at /dashboard |
| 20 | [Measured results and open issues](docs/recovery.md) |


[Follow the 20-day build log](https://github.com/ghanapayeng/ghanapayeng/blob/main/PymGrid.md).

## Day 5 execution guide

Run `make test` at the repository root. Choose one database for the
controller. The two databases have independent data.

| Database | Prepare | Start the controller |
| --- | --- | --- |
| Docker on port 5433 | `make up && make test-db` | `make serve` |
| Ubuntu on port 5432 | `make local-db` | `make serve-local` |

Leave the controller running. In another terminal at the repository root,
run `make check-api`. This checks all three GET routes on
`http://127.0.0.1:8080` and expects HTTP 401 for a missing token.

| Route | Expected response |
| --- | --- |
| `/health` | HTTP 200 if the process is responding |
| `/ready` | HTTP 200 if PostgreSQL and the pipeline schema are available, otherwise 503 |
| `/api/v1/status` | HTTP 200 with worker, job, task and attempt totals when authenticated |

The controller needs a working database connection at startup. The Make
targets generate a private, Git-ignored `.env.api-token` on first start.
Use `Authorization: Bearer <token>` for the status endpoint. Keep the token
private. To rotate it, stop the controller, remove only `.env.api-token`
and restart. The server binds to loopback only. For a separate PostgreSQL
role, configure the PG variables described below and set PYMGRID_API_TOKEN
before running `./bin/controller serve` directly.

Stop the controller with Ctrl+C. Use `make down` to stop the Docker stack.

## Connect to an existing local PostgreSQL database

With Go 1.23+, GNU Make and Bash installed, run this from the repository
root in a terminal, outside psql. Docker is optional for this path.

```sh
make local-db
```

This builds the controller, prompts privately for the local postgres user's
password and connects to the existing pymgrid database at 127.0.0.1:5432.
It applies migrations 001 and 002 and checks the four tables. The password lasts only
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
a missed heartbeat. The controller stores each worker’s capped offer in PostgreSQL.

## Day 6 · Three workers on one laptop

Run each command group in a separate terminal in the project root.
Restart any Day 5 controller first. Go downloads gRPC dependencies on the first build.

1. Start the Docker services and controller with `make start-controller`.
2. Run `make workers` to launch three processes. Keep this terminal open.
3. Run `make worker-status` twice, at least five seconds apart. Look for three
   online rows with advancing timestamps. `make check-api` counts all registered
   workers, including offline ones.

Stop the group with Ctrl+C. After 20–25 seconds check `make worker-status`
again. The controller marks workers offline after 15 seconds without a
heartbeat, checking every five seconds. Restarting the group reuses each UUID.
To stop just one, use three separate terminals instead of the group and run
`make worker NAME=worker-1`, changing the number in each terminal. Avoid
duplicate names because a name represents one persistent local identity.

The controller listens on 127.0.0.1:50051 for gRPC and 127.0.0.1:8080 for HTTP.
Workers retry transient errors every five seconds. They share the private
Day 5 token and use plaintext loopback transport for this trusted laptop demo.
Do not expose these ports to other machines. The generated Go bindings are
included. To regenerate with protoc, protoc-gen-go and protoc-gen-go-grpc, run
`protoc --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. internal/rpc/workers.proto`.

## Day 7 · Worker capacity

Run `make start-controller` to start Docker PostgreSQL, migrate and launch the controller. Leave it running. In a second terminal run `make workers`, then in a third run
`make worker-status` to see CPU cores and MiB per worker. Each Linux worker
defaults to **1 logical CPU and 512 MiB**. To change the limits at startup, use

```bash
PYMGRID_MAX_CORES=2 PYMGRID_MAX_MEMORY_MIB=256 make worker NAME=worker-1
```

Both settings accept positive integers. On registration and every five seconds,
the worker sends logical CPU availability (bounded by GOMAXPROCS), Linux
MemAvailable and both limits in gRPC metadata. The controller stores the
smaller value for each resource. Missing reports and zero available memory
produce blank capacity fields. Expired workers lose their offers.

These limits cap advertised capacity only. CPU counts do not measure idle
time. Workers on one laptop share physical resources, so choose limits that
fit the host in aggregate. Each resize container also has a fixed 1 CPU and 512 MiB limit.

## Day 8 · Submit an image folder

From the repository root, restart the controller with `make start-controller`.
In another terminal, run the following with your own image directory.

```bash
./bin/pymgrid submit --width 800 --height 600 "$HOME/Pictures"
make job-status
```

The CLI recursively copies JPEG and PNG files into the ignored directory
`.pymgrid/inputs`. Keep these copies until the job finishes. Submissions use
`PYMGRID_API_TOKEN` or the local `.env.api-token` and send a manifest to
`POST /api/v1/jobs`. Each submission creates a new job. Check job status before
retrying a timeout. Workers can be offline during submission.

The CLI ignores symlinks, unrelated extensions and .pymgrid directories.
A corrupt supported image rejects the batch. Limits are 10,000 images,
2 MiB of manifest JSON, 40 megapixels per input or output and 16,384 pixels per side.
Target dimensions default to 800 × 600. Inputs stay on this laptop.

## Days 9–15 · Run the image pipeline

Use Linux, Docker Compose, Go 1.23+ and curl with AWS SigV4 support. The
controller and workers share the checkout and Docker daemon. Stop older
controller and worker processes first. **Existing queued jobs will run**
when eligible workers connect. Keep their staged inputs in place.

1. Run `make start-controller` and leave it running. This builds the scratch
   image, starts PostgreSQL, Redis and MinIO, migrates the schema and enables dispatch.
2. Run `make workers` in another terminal. For individual processes use
   `make worker NAME=worker-1` with different names.
3. Run `make job-status` to find an existing ID or submit a new folder as above.
4. Replace JOB_UUID with the full ID and run `./bin/pymgrid status --watch JOB_UUID`.
5. After success run `./bin/pymgrid verify JOB_UUID`. This lists MinIO objects,
   checks one key per task and reads each PNG to check input ID metadata and dimensions.
   The console at http://127.0.0.1:9001 uses the local MinIO credentials.
   Outputs use `pymgrid-results/<job UUID>/<task UUID>.png`.

The controller calls redis-cli inside Compose. PostgreSQL leases one task
per online worker with at least 1 core and 512 MiB. Each stream retains
the latest attempt ID. Polls check this ID against PostgreSQL, so stale
messages cannot claim a new assignment. Failed work gets up to three
attempts total. A 15-second heartbeat gap or a two-minute lease timeout
expires the attempt. The CLI reports elapsed time since submission.

The Go resizer reads stdin, uses nearest-neighbour scaling and emits a
source digest plus a PNG. It runs without networking, capabilities or
host mounts. Output dimensions are limited to 40 megapixels. The controller
validates the source digest and PNG before storing it and checking readback.
Completion is serialized during storage. A storage or database interruption
can leave an uncommitted object. Retries reuse the same key. This is a
trusted single-host prototype. The authenticated API and Docker access
are intended for local use. A verification request has a 30-second budget.

The legacy `make serve` and `make serve-local` targets leave the pipeline
disabled. Use `make start-controller` for processing. Run `make test` for Go
checks. The CI workflow also uses a disposable Compose database for
`tests/recovery.sql` and `tests/pipeline.sh`. The latter simulates worker loss,
runs a live replacement worker, replays obsolete results and audits MinIO.

## Days 16–20 · Recovery and dashboard

[Reproduction guide, measured results and limitations](docs/recovery.md)

With `make start-controller` running, open http://127.0.0.1:8080/dashboard.
Enter the local token from `.env.api-token` on that page. Keep it private.
The browser keeps it in memory until disconnect or refresh. Start workers with
`make workers`. The view polls every two seconds for current capacity, heartbeat
age, active attempts and the latest 20 jobs. Select a job ID to copy it for
`./bin/pymgrid verify JOB_UUID`. The dashboard is read-only.
