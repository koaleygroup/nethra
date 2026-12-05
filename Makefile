BIN_DIR := bin
DIST_DIR := dist
VERSION ?= dev
GOOS ?= linux
GOARCH ?= amd64
LDFLAGS := -X github.com/koaleygroup/nethra/internal/version.Version=$(VERSION)
STAGING := $(DIST_DIR)/nethra-$(GOOS)-$(GOARCH)-$(VERSION)
ZIP := $(DIST_DIR)/nethra-$(GOOS)-$(GOARCH)-$(VERSION).zip

.PHONY: build test race vet fmt docs docs-serve dist clean

build:
	mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/nethra ./cmd/nethra

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

docs:
	python3 -m pip install -q -r requirements-docs.txt
	mkdocs build --strict

docs-serve:
	python3 -m pip install -q -r requirements-docs.txt
	mkdocs serve

# Linux package used by CI. Builds a static binary and zips packaging docs/config samples.
dist:
	mkdir -p $(STAGING)/configs/docker
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" -o $(STAGING)/nethra ./cmd/nethra
	cp packaging/README.md $(STAGING)/README.md
	cp LICENSE .env.example $(STAGING)/
	cp configs/config.example.yaml $(STAGING)/configs/
	cp configs/docker/hub.yaml configs/docker/agent.yaml $(STAGING)/configs/docker/
	cd $(DIST_DIR) && zip -r $(notdir $(ZIP)) $(notdir $(STAGING))

clean:
	rm -rf $(BIN_DIR) $(DIST_DIR) site
