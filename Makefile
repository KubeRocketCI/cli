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

# The version is in the file name: a new version installs a new binary.
GOLANGCI_LINT_VERSION ?= v2.15.0
GORELEASER_VERSION ?= v2.10.2
OAPICODEGEN_VERSION ?= v2.9.0
GITCHGLOG_VERSION ?= v0.15.4
GOLANGCI_LINT := $(BIN_DIR)/golangci-lint-$(GOLANGCI_LINT_VERSION)
GORELEASER := $(BIN_DIR)/goreleaser-$(GORELEASER_VERSION)
OAPICODEGEN := $(BIN_DIR)/oapi-codegen-$(OAPICODEGEN_VERSION)
GITCHGLOG := $(BIN_DIR)/git-chglog-$(GITCHGLOG_VERSION)

# Cross-platform builds
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

# PORTAL_API_VERSION: the krci-portal commit SHA or release tag of the contract document.
# SPEC is a byte copy of that document.
PORTAL_API_VERSION ?= 721c854012f52c33c356c7b183d391e6049960a1
PORTAL_SPEC_URL := https://raw.githubusercontent.com/KubeRocketCI/krci-portal/$(PORTAL_API_VERSION)/packages/trpc/api/openapi.json
SPEC := internal/portal/openapi/spec.json
GENERATED_CLIENT_DIR := internal/portal/restapi

.PHONY: build test e2e lint lint-fix clean generate verify-spec changelog tools tools-key golangci-lint oapi-codegen goreleaser git-chglog

generate: $(OAPICODEGEN) ## Copy the Portal contract document at PORTAL_API_VERSION and generate the client
	@tmp=$$(mktemp) && trap 'rm -f "$$tmp"' EXIT && \
		curl -fsSL --retry 3 --retry-all-errors -o "$$tmp" $(PORTAL_SPEC_URL) && \
		jq -e .openapi "$$tmp" > /dev/null && \
		cp "$$tmp" $(SPEC)
	$(OAPICODEGEN) --config=internal/portal/openapi/config.yaml $(SPEC)

verify-spec: $(OAPICODEGEN) ## Fail if the spec copy or the generated client differs from PORTAL_API_VERSION
	@tmp=$$(mktemp) && trap 'rm -f "$$tmp"' EXIT && \
		curl -fsSL --retry 3 --retry-all-errors -o "$$tmp" $(PORTAL_SPEC_URL) && \
		if ! cmp -s "$$tmp" $(SPEC); then \
			echo "$(SPEC) is not a byte copy of the Portal document at $(PORTAL_API_VERSION). Run 'make generate'."; \
			exit 1; \
		fi
	$(OAPICODEGEN) --config=internal/portal/openapi/config.yaml $(SPEC)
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

# FILTER: offline, auth, portal, portal-write or a row ID; empty runs all rows except portal-write.
GROUP ?= all
FILTER ?=
e2e: build ## Run the e2e tables (GROUP=<group|all> FILTER=<env|ROW_ID>)
	go run ./e2e/run $(GROUP) $(FILTER)

lint: $(GOLANGCI_LINT) ## Run golangci-lint
	$(GOLANGCI_LINT) run

lint-fix: $(GOLANGCI_LINT) ## Run golangci-lint with auto-fix
	$(GOLANGCI_LINT) run --fix

clean: ## Remove build artifacts
	rm -rf $(DIST_DIR) $(BIN_DIR) coverage.out coverage.html

# NEXT_RELEASE_TAG: version of the coming tag, no v prefix. Commits after the last tag go under it.
changelog: $(GITCHGLOG) ## Write CHANGELOG.md from the git history (NEXT_RELEASE_TAG=X.Y.Z before a release)
ifneq ($(NEXT_RELEASE_TAG),)
	$(GITCHGLOG) --next-tag v$(NEXT_RELEASE_TAG) -o CHANGELOG.md
else
	$(GITCHGLOG) -o CHANGELOG.md
endif

release-snapshot: $(GORELEASER) ## Build snapshot release locally
	$(GORELEASER) release --snapshot --clean

release-test: $(GORELEASER) ## Validate GoReleaser configuration
	$(GORELEASER) check

ci: lint test build ## Run full CI pipeline locally

# Tool installation
$(BIN_DIR):
	mkdir -p $(BIN_DIR)

$(GOLANGCI_LINT): | $(BIN_DIR)
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	mv $(BIN_DIR)/golangci-lint $@

$(GORELEASER): | $(BIN_DIR)
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION)
	mv $(BIN_DIR)/goreleaser $@

$(OAPICODEGEN): | $(BIN_DIR)
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(OAPICODEGEN_VERSION)
	mv $(BIN_DIR)/oapi-codegen $@

$(GITCHGLOG): | $(BIN_DIR)
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/git-chglog/git-chglog/cmd/git-chglog@$(GITCHGLOG_VERSION)
	mv $(BIN_DIR)/git-chglog $@

golangci-lint: $(GOLANGCI_LINT) ## Install golangci-lint

oapi-codegen: $(OAPICODEGEN) ## Install oapi-codegen

goreleaser: $(GORELEASER) ## Install goreleaser

git-chglog: $(GITCHGLOG) ## Install git-chglog

tools: golangci-lint oapi-codegen goreleaser git-chglog ## Install all development tools

# golangci-lint refuses to run when built with a Go version below the go directive of go.mod.
TOOL_VERSION_golangci-lint = $(GOLANGCI_LINT_VERSION)-go$(GO_VERSION)
TOOL_VERSION_oapi-codegen = $(OAPICODEGEN_VERSION)
TOOL_VERSION_goreleaser = $(GORELEASER_VERSION)
TOOL_VERSION_git-chglog = $(GITCHGLOG_VERSION)

tools-key: ## Print <tool>-<version> of each target in TOOLS, joined by '-' (CI cache key)
	@echo $(foreach tool,$(or $(TOOLS),$(error TOOLS is required)),$(tool)-$(or $(TOOL_VERSION_$(tool)),$(error no version for tool $(tool)))) | tr ' ' '-'
