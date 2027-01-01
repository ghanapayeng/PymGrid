.PHONY: build test init up smoke down

build:
	mkdir -p bin
	go build -o bin/ ./cmd/...

test: build
	go vet ./...
	go test ./...
	@for cmd in controller worker pymgrid; do \
		./bin/$$cmd --version || exit 1; \
	done

init: .env

.env:
	@umask 077; set -eC; \
	pg=$$(openssl rand -hex 24); minio=$$(openssl rand -hex 24); \
	printf 'POSTGRES_PASSWORD=%s\nMINIO_ROOT_PASSWORD=%s\n' "$$pg" "$$minio" > .env

up: init
	docker compose up -d --wait --wait-timeout 120
	$(MAKE) smoke

smoke:
	docker compose exec -T postgres sh -ec 'PGPASSWORD="$$POSTGRES_PASSWORD" psql -h 127.0.0.1 -U pymgrid -d pymgrid -c "SELECT 1"'
	docker compose exec -T redis redis-cli ping | grep -x PONG
	curl -fsS --retry 15 --retry-delay 2 --retry-connrefused --max-time 5 http://127.0.0.1:9000/minio/health/ready

down:
	docker compose down

.PHONY: local-db test-db

local-db: build
	@bash -ec 'read -rsp "Local PostgreSQL password: " PGPASSWORD; echo; export PGPASSWORD PGHOST=127.0.0.1 PGPORT=5432 PGDATABASE=pymgrid PGUSER=postgres; ./bin/controller migrate; ./bin/controller db-check'

test-db: build
	@set -eu; export PGHOST=127.0.0.1 PGPORT=5433 PGDATABASE=pymgrid PGUSER=pymgrid; \
	PGPASSWORD=$$(docker compose exec -T postgres printenv POSTGRES_PASSWORD); export PGPASSWORD; \
	./bin/controller migrate; ./bin/controller migrate; ./bin/controller db-check
	docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U pymgrid -d pymgrid < tests/schema.sql

.PHONY: serve serve-local check-api

.env.api-token:
	@umask 077; set -eC; token=$$(openssl rand -hex 32); printf '%s\n' "$$token" > "$@"

serve: build .env.api-token
	@set -eu; export PGHOST=127.0.0.1 PGPORT=5433 PGDATABASE=pymgrid PGUSER=pymgrid; \
	PGPASSWORD=$$(docker compose exec -T postgres printenv POSTGRES_PASSWORD); export PGPASSWORD; \
	PYMGRID_API_TOKEN=$$(cat .env.api-token); export PYMGRID_API_TOKEN; \
	exec ./bin/controller serve

serve-local: build .env.api-token
	@bash -ec 'read -rsp "Local PostgreSQL password: " PGPASSWORD; echo; export PGPASSWORD PGHOST=127.0.0.1 PGPORT=5432 PGDATABASE=pymgrid PGUSER=postgres; export PYMGRID_API_TOKEN="$$(cat .env.api-token)"; exec ./bin/controller serve'

check-api:
	@set -eu; base=http://127.0.0.1:8080; \
	curl -fsS --max-time 5 "$$base/health"; \
	curl -fsS --max-time 5 "$$base/ready"; \
	code=$$(curl -sS --max-time 5 -o /dev/null -w '%{http_code}' "$$base/api/v1/status"); \
	echo "Without token: HTTP $$code (expected 401)"; test "$$code" = 401; \
	token=$$(cat .env.api-token); \
	printf 'Authorization: Bearer %s\n' "$$token" | curl -fsS --max-time 5 -H @- "$$base/api/v1/status"

.PHONY: worker workers worker-status

worker workers: export PYMGRID_PIPELINE=1
worker: build
	@test -n "$(NAME)" || { echo "Usage: make worker NAME=worker-1"; exit 1; }
	@export PYMGRID_API_TOKEN="$$(cat .env.api-token)"; exec ./bin/worker run "$(NAME)"

workers: build
	@bash scripts/workers.sh

worker-status:
	docker compose exec -T postgres psql -X -U pymgrid -d pymgrid -c 'SELECT name,id,status,cpu_cores,memory_bytes/1048576 AS memory_mib,last_heartbeat_at FROM workers ORDER BY name'

.PHONY: start-controller
start-controller: init build resize-image .env.api-token
	docker compose up -d --wait --wait-timeout 120 postgres redis minio
	curl -fsS --retry 20 --retry-connrefused --retry-delay 1 http://127.0.0.1:9000/minio/health/ready
	@set -eu; export PGHOST=127.0.0.1 PGPORT=5433 PGDATABASE=pymgrid PGUSER=pymgrid; \
	PGPASSWORD=$$(docker compose exec -T postgres printenv POSTGRES_PASSWORD); export PGPASSWORD; \
	MINIO_ROOT_PASSWORD=$$(docker compose exec -T minio printenv MINIO_ROOT_PASSWORD); export MINIO_ROOT_PASSWORD PYMGRID_PIPELINE=1; \
	./bin/controller migrate; ./bin/controller db-check; \
	PYMGRID_API_TOKEN=$$(cat .env.api-token); export PYMGRID_API_TOKEN; \
	exec ./bin/controller serve

.PHONY: job-status
job-status:
	docker compose exec -T postgres psql -X -U pymgrid -d pymgrid -c 'SELECT j.id,j.status,j.target_width,j.target_height,count(t.id) AS tasks FROM jobs j LEFT JOIN tasks t ON t.job_id=j.id GROUP BY j.id ORDER BY j.created_at DESC LIMIT 10'

.PHONY: resize-image
resize-image:
	mkdir -p bin/sandbox
	CGO_ENABLED=0 GOOS=linux go build -o bin/sandbox/resize ./cmd/resize
	docker build -f docker/resize.Dockerfile -t pymgrid-resize:local bin/sandbox
