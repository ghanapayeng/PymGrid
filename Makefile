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
