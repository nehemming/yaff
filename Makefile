# yaff is a library: "build" means everything compiles, there is no binary.

GO               ?= go
GOLANGCI_VERSION := v2.14.0
VULN_VERSION     := v1.11.0
GOLANGCI         := $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
GOVULNCHECK      := $(GO) run golang.org/x/vuln/cmd/govulncheck@$(VULN_VERSION)
MIN_COVERAGE     := 99
FUZZTIME         ?= 15s
BENCHTIME        ?= 1s

.DEFAULT_GOAL := help

.PHONY: help
help: ## List the targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-z0-9-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: check
check: deps-check fmt-check build-platforms lint cover test-race bench-smoke fuzz vuln ## Run everything CI runs

.PHONY: deps-check
deps-check: ## Fail if go.mod is not tidy or has gained a dependency
	$(GO) mod tidy -diff
	@deps="$$($(GO) list -m all | tail -n +2)"; if [ -n "$$deps" ]; then \
		echo "yaff must have no dependencies, found:"; echo "$$deps"; exit 1; fi

.PHONY: fmt
fmt: ## Format the code
	gofmt -w .

.PHONY: fmt-check
fmt-check: ## Fail if any file is not formatted
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then \
		echo "not formatted, run 'make fmt':"; echo "$$files"; exit 1; fi

.PHONY: build-platforms
build-platforms: ## Compile the code and tests for every kind of supported platform
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) vet ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) vet ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=386 $(GO) vet ./...
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) vet ./...
	@# FreeBSD stands for the platforms that use terminal_other.go.
	CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 $(GO) vet ./...

.PHONY: lint
lint: ## Run golangci-lint
	$(GOLANGCI) run ./...

.PHONY: test
test: ## Run the tests
	$(GO) test ./...

.PHONY: test-race
test-race: ## Run the tests with the race detector
	$(GO) test -race ./...

.PHONY: cover
cover: ## Run the tests and fail if coverage drops below MIN_COVERAGE percent
	$(GO) test -coverprofile=coverage.out ./...
	@$(GO) tool cover -func=coverage.out | awk '/^total:/ {sub("%", "", $$3); print "coverage: " $$3 "%"; \
		if ($$3 + 0 < $(MIN_COVERAGE)) {print "below the minimum of $(MIN_COVERAGE)%"; exit 1}}'

.PHONY: fuzz
fuzz: ## Run each fuzz test for FUZZTIME
	@set -e; for name in $$($(GO) test -list '^Fuzz' . | grep '^Fuzz'); do \
		$(GO) test -run '^$$' -fuzz "^$$name\$$" -fuzztime $(FUZZTIME) .; done

.PHONY: bench
bench: ## Run the benchmarks
	$(GO) test -run '^$$' -bench . -benchtime $(BENCHTIME) .

.PHONY: bench-smoke
bench-smoke: ## Run each benchmark once, to check that it still works
	$(GO) test -run '^$$' -bench . -benchtime 1x .

.PHONY: vuln
vuln: ## Scan for known vulnerabilities, test code included
	$(GOVULNCHECK) -test ./...
