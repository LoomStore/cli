GO ?= go
BIN_DIR ?= bin
INSTALL_DIR ?= $(HOME)/.local/bin
RELEASE_REPO ?= LoomStore/cli
BUILD_NUMBER ?= $(shell git rev-list --count HEAD 2>/dev/null || printf 0)
BUILD_FLAGS := -trimpath -buildvcs=false -mod=readonly
BUILD_ENV := GOENV=off GOWORK=off GOFLAGS= GOTOOLCHAIN=local GOEXPERIMENT= CGO_ENABLED=0
COMMON_LDFLAGS := -s -w -X main.buildNumber=$(BUILD_NUMBER)
LOCAL_FLAGS := -ldflags="$(COMMON_LDFLAGS)"
PROD_FLAGS := -ldflags="$(COMMON_LDFLAGS) -X main.defaultEnv=prod -X main.releaseRepo=$(RELEASE_REPO)"

.PHONY: all help build build-test build-prod build-arm64 build-amd64 release release-test release-prod install smoke test vet fmt fmt-check check

all: build-test

help:
	@printf '%s\n' 'make build-test    Build bin/loomstore with the local API by default' \
		'make build-prod    Build bin/loomstore-prod with the public API by default' \
		'make release-test  Build both macOS test binaries under bin/test/' \
		'make release-prod Build both macOS production binaries under bin/prod/' \
		'make install      Install loomstore and loom into ~/.local/bin' \
		'make smoke        Smoke-test all commands against the local API' \
		'make check        Check formatting, vet, and run tests'

build: build-test

build-test:
	$(BUILD_ENV) $(GO) build $(BUILD_FLAGS) $(LOCAL_FLAGS) -o "$(BIN_DIR)/loomstore" ./src

build-prod:
	$(BUILD_ENV) $(GO) build $(BUILD_FLAGS) $(PROD_FLAGS) -o "$(BIN_DIR)/loomstore-prod" ./src

build-arm64:
	$(BUILD_ENV) GOOS=darwin GOARCH=arm64 GOARM64=v8.0 $(GO) build $(BUILD_FLAGS) $(LOCAL_FLAGS) -o "$(BIN_DIR)/loomstore-darwin-arm64" ./src

build-amd64:
	$(BUILD_ENV) GOOS=darwin GOARCH=amd64 GOAMD64=v1 $(GO) build $(BUILD_FLAGS) $(LOCAL_FLAGS) -o "$(BIN_DIR)/loomstore-darwin-amd64" ./src

release: release-prod

release-test:
	$(MAKE) BIN_DIR="$(BIN_DIR)/test" build-arm64 build-amd64
	cd "$(BIN_DIR)/test" && shasum -a 256 loomstore-darwin-arm64 loomstore-darwin-amd64 > checksums.txt

release-prod:
	$(BUILD_ENV) GOOS=darwin GOARCH=arm64 GOARM64=v8.0 $(GO) build $(BUILD_FLAGS) $(PROD_FLAGS) -o "$(BIN_DIR)/prod/loomstore-darwin-arm64" ./src
	$(BUILD_ENV) GOOS=darwin GOARCH=amd64 GOAMD64=v1 $(GO) build $(BUILD_FLAGS) $(PROD_FLAGS) -o "$(BIN_DIR)/prod/loomstore-darwin-amd64" ./src
	cd "$(BIN_DIR)/prod" && shasum -a 256 loomstore-darwin-arm64 loomstore-darwin-amd64 > checksums.txt

install: build-prod
	"$(BIN_DIR)/loomstore-prod" install --bin-dir "$(INSTALL_DIR)" </dev/null

smoke: build-test
	@set -eu; tmp="$$(mktemp -d)"; trap 'rm -rf "$$tmp"' EXIT; \
		"$(BIN_DIR)/loomstore" search --env local weather </dev/null; \
		"$(BIN_DIR)/loomstore" download --env local --output-dir "$$tmp" weather </dev/null; \
		unzip -tq "$$tmp/weather-source.zip"; \
		"$(BIN_DIR)/loomstore" outdated --env local weather=0.1 hide-news-tab=0.1 </dev/null

test:
	$(BUILD_ENV) $(GO) test ./...

vet:
	$(BUILD_ENV) $(GO) vet ./...

fmt:
	gofmt -w src internal

fmt-check:
	@files="$$(gofmt -l src internal)" && test -z "$$files" || { printf '%s\n' "$$files"; exit 1; }

check: fmt-check vet test
