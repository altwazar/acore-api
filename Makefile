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

.PHONY: run build fmt vet lint test testdb testdb-logs testdb-down testdb-reset seed test-integration

run:
	$(GO) run ./cmd/api

build:
	@mkdir -p bin
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/api

fmt:
	gofmt -w .

vet:
	$(GO) vet ./...

lint: vet
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "gofmt нужны правки:"; echo "$$out"; exit 1; fi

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

# Loads testdata/seed/*.sql into the test database. Seeds appear as soon as there are
# tables to fill, see scripts/seed.sh.
seed:
	@DB_CONTAINER_NAME=$(DB_CONTAINER_NAME) DB_PORT=$(DB_TEST_PORT) ./scripts/seed.sh

test-integration:
	@test -n "$(TEST_DB_HOST)" || { echo "нужен testdb: make testdb"; exit 1; }
	@TEST_DB_HOST=$(TEST_DB_HOST) TEST_DB_PORT=$(DB_TEST_PORT) TEST_DB_USER=$(TEST_DB_USER) \
	TEST_DB_PASSWORD=$(TEST_DB_PASSWORD) \
	$(GO) test -count=1 -run 'Integration' ./...
