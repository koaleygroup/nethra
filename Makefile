BIN_DIR := bin
DIST_DIR := dist
VERSION ?= dev
GOOS ?= linux
GOARCH ?= amd64
LDFLAGS := -X github.com/koaleygroup/nethra/internal/version.Version=$(VERSION)
STAGING := $(DIST_DIR)/nethra-$(GOOS)-$(GOARCH)-$(VERSION)
ZIP := $(DIST_DIR)/nethra-$(GOOS)-$(GOARCH)-$(VERSION).zip

.PHONY: build test race vet fmt dist clean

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

# Linux package used by CI. Builds static binaries and zips docs/config samples.
dist:
	mkdir -p $(STAGING)/configs/docker
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" -o $(STAGING)/nethrad ./cmd/nethrad
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" -o $(STAGING)/nethra-agent ./cmd/nethra-agent
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" -o $(STAGING)/nethra ./cmd/nethra
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" -o $(STAGING)/nethra-hub ./cmd/nethra-hub
	cp README.md LICENSE .env.example $(STAGING)/
	cp configs/config.example.yaml $(STAGING)/configs/
	cp configs/docker/hub.yaml configs/docker/agent.yaml $(STAGING)/configs/docker/
	cd $(DIST_DIR) && zip -r $(notdir $(ZIP)) $(notdir $(STAGING))

clean:
	rm -rf $(BIN_DIR) $(DIST_DIR)
