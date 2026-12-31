VERSION ?=
DOWNLOADS_URL ?= https://github.com/vincentsch/sitechorus-cli/releases/download/
DIST ?= dist
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
LDFLAGS = -s -w -X github.com/vincentsch/sitechorus-cli/internal/version.Version=$(VERSION) -X github.com/vincentsch/sitechorus-cli/internal/version.Commit=$(COMMIT)

.PHONY: build build-all release-check release-version notices notices-check test race lint docs docs-check conformance e2e evals sync-openapi clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/sitechorus$(shell go env GOEXE) ./cmd/sitechorus

# Build and pack every release platform into $(DIST): github/ gets the
# archives and SHA256SUMS, website/cli/ gets install.sh and manifest.json.
# Nothing is uploaded.
build-all:
	@if [ -z "$(VERSION)" ]; then echo "Set VERSION, for example make build-all VERSION=0.2.0." >&2; exit 1; fi
	@$(MAKE) --no-print-directory notices-check
	go run ./cmd/package-release -version "$(VERSION)" -downloads-url "$(DOWNLOADS_URL)" -dist "$(DIST)" -ldflags "$(LDFLAGS)"

# Rehearse a release with a local server: build it, install, update, go back
# and refuse wrong checksums. Uploads nothing.
release-check:
	bash scripts/test-release.sh

# Whether this commit can be released as VERSION: the changelog names it as
# the newest version, with its date, and its tag is free. Changes nothing.
release-version:
	@if [ -z "$(VERSION)" ]; then echo "Set VERSION, for example make release-version VERSION=0.2.0." >&2; exit 1; fi
	go run ./cmd/check-release -version "$(VERSION)"

# Write THIRD_PARTY_NOTICES.md, the licenses of everything compiled into
# sitechorus, after a dependency changed.
notices:
	go test ./internal/release -run '^TestThirdPartyNotices$$' -count=1 -update

notices-check:
	go test ./internal/release -run '^TestThirdPartyNotices$$' -count=1 -strict

test:
	go test ./...

race:
	go test -race ./...

lint:
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; exit 1; }
	go vet ./...
	GOOS=windows go vet ./...

# Regenerate the command reference and the help goldens after changing
# commands or flags.
docs:
	go run ./cmd/generate-command-docs
	go test ./internal/cli -run '^TestHelpGoldens$$' -count=1 -update

docs-check:
	go run ./cmd/generate-command-docs --check
	go test ./internal/cli -run '^TestHelpGoldens$$' -count=1

conformance:
	bash scripts/conformance.sh

# End-to-end check against a disposable lab site from the plugin checkout
# (SITECHORUS_PLUGIN_DIR, default ../sitechorus). Not part of test or CI.
e2e:
	bash scripts/e2e-lab.sh

# A round of agent evals: fresh coding agents on lab sites, with every model
# setting from the run file RUN (see evals/run.example.yaml). Not part of
# test or CI.
evals:
	@if [ -z "$(RUN)" ]; then echo "Set RUN to a run file, for example make evals RUN=evals/reports/run.yaml." >&2; exit 1; fi
	go run ./cmd/agent-evals run --run "$(RUN)" $(foreach t,$(TASK),--task $(t))

# Refresh the copies of the plugin's OpenAPI document (for the fake site) and
# its ability table (for the MCP tool test) from a plugin checkout
# (SITECHORUS_PLUGIN_DIR, default ../sitechorus).
sync-openapi:
	bash scripts/sync-openapi.sh

clean:
	rm -f bin/sitechorus bin/sitechorus.exe
	rm -rf dist
