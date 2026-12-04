BIN_DIR := bin
VERSION ?= dev
LDFLAGS := -X github.com/koaleygroup/nethra/internal/version.Version=$(VERSION)

.PHONY: build test race vet fmt

build:
	mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/nethrad ./cmd/nethrad
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/nethra-agent ./cmd/nethra-agent
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/nethra ./cmd/nethra
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/nethra-hub ./cmd/nethra-hub

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .
