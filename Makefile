SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c

GO          ?= go
GOBIN       ?= $(shell $(GO) env GOPATH)/bin
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
DIST        := dist
TARGETS     := darwin/arm64 linux/amd64 linux/arm64

STATICCHECK_VERSION := 2026.2.2
GOVULNCHECK_VERSION := v1.9.0
# MCPB packs the Claude Desktop extension (build-only dev tool, DECISIONS.md D-016).
MCPB                := npx -y @anthropic-ai/mcpb@2.1.2

.PHONY: all tools generate icons lint test test-race test-integration build verify-static mcpb plugin coverage-doc clean

all: lint test

tools: ## Install pinned dev tools into GOBIN
	$(GO) install honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION)
	$(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	@command -v golangci-lint >/dev/null || { echo "golangci-lint v2 not found (brew install golangci-lint)"; exit 1; }

# Operation tags whose schemas are generated. Extend this list phase by phase.
GEN_TAGS    := Projects,Resources,Documents,Blocks,Properties,Search,Tags,Assets,Features,Timelines,Calendars,Templates,Boards,Members,Invites,Chat

generate: ## Regenerate lk/internal/gen from docs/legendkeeper/openapi.json
	$(GO) run ./internal/cmd/lkgen -spec docs/legendkeeper/openapi.json -tags $(GEN_TAGS) -out lk/internal/gen/types.go

FA_VERSION ?= 6.7.2

icons: ## Regenerate internal/fontawesome/icons.tsv from Font Awesome Free's metadata
	@d="$$(mktemp -d)"; trap 'rm -rf "$$d"' EXIT; \
	for f in icon-families.json categories.yml; do \
		curl -sSfL -o "$$d/$$f" "https://cdn.jsdelivr.net/npm/@fortawesome/fontawesome-free@$(FA_VERSION)/metadata/$$f" || exit 1; \
	done; \
	shasum -a 256 "$$d"/*; \
	$(GO) run ./internal/cmd/faicons -version $(FA_VERSION) -families "$$d/icon-families.json" -categories "$$d/categories.yml" -out internal/fontawesome/icons.tsv

lint: ## gofmt, go vet, staticcheck, golangci-lint, govulncheck
	@out="$$(gofmt -l $$(git ls-files -co --exclude-standard '*.go'))"; \
	  if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...
	$(GO) vet -tags integration ./...
	$(GOBIN)/staticcheck ./...
	$(GOBIN)/staticcheck -tags integration ./...
	golangci-lint run ./...
	golangci-lint run --build-tags integration ./...
	$(GOBIN)/govulncheck ./...

test: ## Unit tests, cgo disabled
	CGO_ENABLED=0 $(GO) test -count=1 ./...

test-race: ## Unit tests with the race detector (needs cgo; tests only, never ship)
	CGO_ENABLED=1 $(GO) test -race -count=1 ./...

test-integration: ## Integration tests against the sandbox project
	@: "$${LK_SANDBOX_API_KEY:?LK_SANDBOX_API_KEY must be set}"
	@: "$${LK_SANDBOX_PROJECT_NAME:?LK_SANDBOX_PROJECT_NAME must be set}"
	CGO_ENABLED=0 $(GO) test -tags integration -count=1 -p 1 $(ARGS) ./...

build: ## Cross-compile lk-mcp for every target into dist/
	@mkdir -p $(DIST)
	@for t in $(TARGETS); do \
	  os=$${t%/*}; arch=$${t#*/}; \
	  out="$(DIST)/lk-mcp-$$os-$$arch"; \
	  echo "build $$out"; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath \
	    -ldflags "-s -w -X main.version=$(VERSION)" -o "$$out" ./cmd/lk-mcp; \
	done

verify-static: ## Check every binary in dist/ is cgo-free (and static on Linux)
	./scripts/verify-static.sh $(DIST)

mcpb: ## Pack the Claude Desktop extension (Apple Silicon) into dist/
	@mkdir -p $(DIST)
	@stage="$(DIST)/mcpb-stage"; rm -rf "$$stage"; mkdir -p "$$stage/server"; \
	  cp plugin/mcpb/manifest.json plugin/mcpb/icon.png "$$stage/"; \
	  CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build -trimpath \
	    -ldflags "-s -w -X main.version=$(VERSION)" -o "$$stage/server/lk-mcp" ./cmd/lk-mcp; \
	  $(MCPB) validate "$$stage/manifest.json"; \
	  $(MCPB) pack "$$stage" "$(DIST)/lk-mcp-darwin-arm64.mcpb"; \
	  rm -rf "$$stage"; \
	  $(MCPB) info "$(DIST)/lk-mcp-darwin-arm64.mcpb"

coverage-doc: ## Regenerate docs/API_COVERAGE.md from internal/mcpserver/coverage.go
	CGO_ENABLED=0 $(GO) test ./internal/mcpserver -run X_COV -update-coverage

plugin: ## Zip the skills plugin into dist/
	@mkdir -p $(DIST)
	@rm -f "$(DIST)/legendkeeper-plugin.zip"
	cd plugin && zip -qr "../$(DIST)/legendkeeper-plugin.zip" .claude-plugin skills README.md icon.png -x '*.DS_Store'
	@unzip -l "$(DIST)/legendkeeper-plugin.zip"

clean:
	rm -rf $(DIST)
