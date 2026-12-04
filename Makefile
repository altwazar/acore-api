GO       := go
BIN      := bin/api
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -X main.version=$(VERSION)

.PHONY: run build fmt vet lint test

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
