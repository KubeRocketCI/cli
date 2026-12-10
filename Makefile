BINARY := krci
MODULE := github.com/KubeRocketCI/cli

# Build-time variables
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "v0.0.0-dev")
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

GO_BUILD_FLAGS ?= -trimpath
GO_LDFLAGS = -s -w \
	-X main.version=$(VERSION) \
	-X main.commit=$(COMMIT) \
	-X main.date=$(DATE)

# Directories
DIST_DIR := dist
BIN_DIR := bin

# Go toolchain for every recipe, from go.mod; GOTOOLCHAIN in the environment overrides it.
# golangci-lint loads the standard library of this toolchain and must be built with it.
GO_VERSION := $(shell sed -n 's/^go //p' go.mod)
export GOTOOLCHAIN ?= go$(GO_VERSION)

# Tools - pinned versions
GOLANGCI_LINT_VERSION ?= v2.15.0
GORELEASER_VERSION ?= v2.10.2
OAPICODEGEN_VERSION ?= v2.4.1

# Cross-platform builds
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

# PORTAL_API_VERSION: the krci-portal commit SHA or release tag of the contract document.
# SPEC is a byte copy of that document.
PORTAL_API_VERSION ?= 7feda13ebed7ceb8cbab6af93a2289167728e234
PORTAL_SPEC_URL := https://raw.githubusercontent.com/KubeRocketCI/krci-portal/$(PORTAL_API_VERSION)/packages/trpc/api/openapi.json
SPEC := internal/portal/openapi/spec.json
GENERATED_CLIENT_DIR := internal/portal/restapi

.PHONY: build test lint lint-fix clean generate verify-spec

generate: $(BIN_DIR)/oapi-codegen ## Copy the Portal contract document at PORTAL_API_VERSION and generate the client
	@tmp=$$(mktemp) && trap 'rm -f "$$tmp"' EXIT && \
		curl -fsSL --retry 3 --retry-all-errors -o "$$tmp" $(PORTAL_SPEC_URL) && \
		jq -e .openapi "$$tmp" > /dev/null && \
		cp "$$tmp" $(SPEC)
	$(BIN_DIR)/oapi-codegen --config=internal/portal/openapi/config.yaml $(SPEC)

verify-spec: $(BIN_DIR)/oapi-codegen ## Fail if the spec copy or the generated client differs from PORTAL_API_VERSION
	@tmp=$$(mktemp) && trap 'rm -f "$$tmp"' EXIT && \
		curl -fsSL --retry 3 --retry-all-errors -o "$$tmp" $(PORTAL_SPEC_URL) && \
		if ! cmp -s "$$tmp" $(SPEC); then \
			echo "$(SPEC) is not a byte copy of the Portal document at $(PORTAL_API_VERSION). Run 'make generate'."; \
			exit 1; \
		fi
	$(BIN_DIR)/oapi-codegen --config=internal/portal/openapi/config.yaml $(SPEC)
	@changes="$$(git diff --name-only -- $(GENERATED_CLIENT_DIR); \
		git ls-files --others --exclude-standard -- $(GENERATED_CLIENT_DIR))"; \
		if [ -n "$$changes" ]; then \
			echo "$(GENERATED_CLIENT_DIR) is not the generator output of $(SPEC). Run 'make generate' and commit the result."; \
			echo "$$changes"; \
			exit 1; \
		fi

build: ## Build the CLI binary
	@mkdir -p $(DIST_DIR)
	go build $(GO_BUILD_FLAGS) -ldflags "$(GO_LDFLAGS)" -o $(DIST_DIR)/$(BINARY) ./cmd/krci

build-all: ## Build for all platforms
	@for platform in $(PLATFORMS); do \
		echo "Building for $$platform..."; \
		os=$$(echo $$platform | cut -d'/' -f1); \
		arch=$$(echo $$platform | cut -d'/' -f2); \
		output="$(DIST_DIR)/$(BINARY)-$$os-$$arch"; \
		if [ "$$os" = "windows" ]; then output="$$output.exe"; fi; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build $(GO_BUILD_FLAGS) -ldflags "$(GO_LDFLAGS)" -o $$output ./cmd/krci; \
	done

test: ## Run tests with race detector and coverage
	go test -race -count=1 -cover -coverprofile=coverage.out ./...

test-coverage: test ## Run tests and show coverage report
	go tool cover -html=coverage.out -o coverage.html

lint: $(BIN_DIR)/golangci-lint ## Run golangci-lint
	$(BIN_DIR)/golangci-lint run

lint-fix: $(BIN_DIR)/golangci-lint ## Run golangci-lint with auto-fix
	$(BIN_DIR)/golangci-lint run --fix

clean: ## Remove build artifacts
	rm -rf $(DIST_DIR) $(BIN_DIR) coverage.out coverage.html

release-snapshot: ## Build snapshot release locally
	goreleaser release --snapshot --clean

release-test: ## Validate GoReleaser configuration
	goreleaser check

ci: lint test build ## Run full CI pipeline locally

# Tool installation
$(BIN_DIR):
	mkdir -p $(BIN_DIR)

$(BIN_DIR)/golangci-lint: | $(BIN_DIR)
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

$(BIN_DIR)/goreleaser: | $(BIN_DIR)
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION)

$(BIN_DIR)/oapi-codegen: | $(BIN_DIR)
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(OAPICODEGEN_VERSION)

tools: $(BIN_DIR)/golangci-lint $(BIN_DIR)/goreleaser $(BIN_DIR)/oapi-codegen ## Install all development tools
