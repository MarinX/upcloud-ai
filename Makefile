# Makefile for upcloud-ai.
# Targets so far: build, test, test-live, lint, govulncheck, snapshot, release-check. More (record, eval) will be added.

GO ?= go

# Version stamped into the binary; override with `make build VERSION=v0.2.0`.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BIN := bin/upcloud-ai
LDFLAGS := -X github.com/marinx/upcloud-ai/internal/app.version=$(VERSION)

.PHONY: build test test-live lint govulncheck snapshot release-check

# Static binary (no cgo) without local paths in it.
build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/upcloud-ai

# Unit tests with the race detector. No network.
test:
	$(GO) test -race -cover ./...

# Read-only calls against the real UpCloud API. Needs UPCLOUD_TOKEN or `upctl account login --with-token`.
# -count=1 so a cached pass is never reported as a live result.
test-live:
	UPCLOUD_AI_LIVE=1 $(GO) test -count=1 -run '^TestLive' -v ./internal/upc/ ./internal/app/

# Lint with the installed golangci-lint (v2); config in .golangci.yml.
lint:
	golangci-lint run ./...

# Known-vulnerability scan. govulncheck is pinned as a tool in go.mod.
govulncheck:
	$(GO) tool govulncheck ./...

# Local release build into dist/ with the installed GoReleaser. Publishes nothing.
snapshot:
	goreleaser release --snapshot --clean

# Validate .goreleaser.yaml.
release-check:
	goreleaser check
