GO       := go
BIN      := bin/api
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -X main.version=$(VERSION)

# Test database in podman (scripts/testdb.sh). The same name and port are used by
# integration tests and by the local .env, so make run talks to the same container.
DB_CONTAINER_NAME := acore-api-testdb
DB_TEST_PORT      := 3307
TEST_DB_HOST      := 127.0.0.1
TEST_DB_USER      := acore
TEST_DB_PASSWORD  := acore

# CI database: a MySQL 8.4 service container reached over TCP, no podman and no volume.
# These are ?= so an exported environment wins - CI_DB_ROOT_PASSWORD is always given that
# way, a password never lives in this file. The acore/acore pair is the fixture of
# testdata/init/01-schemas.sql, the same SELECT-only user the local testdb creates.
CI_DB_HOST      ?= 127.0.0.1
CI_DB_PORT      ?= 3306
CI_DB_ROOT_USER ?= root
CI_DB_USER      ?= acore
CI_DB_PASSWORD  ?= acore
CI_API_URL      ?= http://127.0.0.1:8080

.PHONY: run build fmt vet lint test testdb testdb-logs testdb-down testdb-reset seed seed-gen \
	dump-schema schema test-integration verify-schema sqlc ci-db ci-integration ci-smoke

# Regenerates db/gen from db/queries and the db/schema subset for sqlc (sqlc.yaml).
# The generator is a dev dependency fetched on demand, go.mod stays clean.
sqlc:
	./scripts/gen-sqlc-schema.sh
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate

run:
	$(GO) run ./cmd/api

build:
	@mkdir -p bin
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/api

fmt:
	gofmt -w .

vet:
	$(GO) vet ./...

# go mod tidy -diff is a gate, not a fix: a direct import hidden as // indirect is a
# dependency bookkeeping error, and it reappears every time a package is added without
# tidying (jwt and limiter both did).
lint: vet
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "gofmt wants changes:"; echo "$$out"; exit 1; fi
	@tidy=$$(go mod tidy -diff); \
	if [ -n "$$tidy" ]; then echo "go.mod is not tidy, run go mod tidy:"; echo "$$tidy"; exit 1; fi

test:
	$(GO) test ./...

# Starts the test database (or reuses it if it already answers), then waits until MySQL
# is ready. Safe to call more than once.
testdb:
	@DB_CONTAINER_NAME=$(DB_CONTAINER_NAME) DB_PORT=$(DB_TEST_PORT) ./scripts/testdb.sh start

testdb-logs:
	@podman logs --tail=120 $(DB_CONTAINER_NAME)

testdb-down:
	@DB_CONTAINER_NAME=$(DB_CONTAINER_NAME) ./scripts/testdb.sh stop

# Removes the container and its volume, so the next start re-runs testdata/init.
testdb-reset:
	@DB_CONTAINER_NAME=$(DB_CONTAINER_NAME) DB_PORT=$(DB_TEST_PORT) ./scripts/testdb.sh reset

# Loads testdata/seed/*.sql into the test database. Fixtures of the endpoint data, see
# scripts/seed.sh and testdata/seed/README.md.
seed:
	@DB_CONTAINER_NAME=$(DB_CONTAINER_NAME) DB_PORT=$(DB_TEST_PORT) ./scripts/seed.sh

# Regenerates the fixtures from the research database. Needs RESEARCH_DB_HOST/USER/PASSWORD
# of the research login (SELECT only); the row set itself is the committed manifest.
seed-gen:
	./scripts/make-seed.sh

# Structure of the test database: production snapshot -> db/schema -> testdb.
# dump-schema needs RESEARCH_DB_HOST/USER/PASSWORD of the research login (SELECT only);
# schema then normalizes the dumps into db/schema, verify-schema compares both sides.
dump-schema:
	./scripts/dump-schema.sh

schema:
	./scripts/prep-schema.sh

verify-schema:
	@DB_CONTAINER_NAME=$(DB_CONTAINER_NAME) DB_ROOT_PASSWORD=$(TEST_DB_PASSWORD) ./scripts/verify-schema.sh

# TEST_DB_HOST is defined above unconditionally, so the gate has to check the container
# itself: integration tests only make sense while acore-api-testdb is running.
test-integration:
	@test -n "$$(podman ps -q --filter name=^$(DB_CONTAINER_NAME)$$ --filter status=running)" \
		|| { echo "a running testdb is required: make testdb"; exit 1; }
	@TEST_DB_HOST=$(TEST_DB_HOST) TEST_DB_PORT=$(DB_TEST_PORT) TEST_DB_USER=$(TEST_DB_USER) \
	TEST_DB_PASSWORD=$(TEST_DB_PASSWORD) \
	$(GO) test -count=1 -run 'Integration' ./...

# CI targets (.github/workflows/ci.yml): the podman-free equivalents of make seed and
# make test-integration. They talk to a MySQL over TCP, so they are also useful against any
# other database you point them at. ci-integration adds -race, which is how the CI runs the
# code; locally make test stays the fast one.
ci-db:
	@CI_DB_HOST=$(CI_DB_HOST) CI_DB_PORT=$(CI_DB_PORT) CI_DB_ROOT_USER=$(CI_DB_ROOT_USER) \
	CI_DB_ROOT_PASSWORD="$(CI_DB_ROOT_PASSWORD)" ./scripts/ci-load-db.sh

ci-integration:
	@TEST_DB_HOST=$(CI_DB_HOST) TEST_DB_PORT=$(CI_DB_PORT) TEST_DB_USER=$(CI_DB_USER) \
	TEST_DB_PASSWORD=$(CI_DB_PASSWORD) $(GO) test -count=1 -race -run 'Integration' ./...

# Smoke check of the contract against an already running API (make run, or the binary the CI
# job started). examples/curl.sh stays the tool that prints the answers for a human.
ci-smoke:
	@./scripts/ci-smoke.sh $(CI_API_URL)
