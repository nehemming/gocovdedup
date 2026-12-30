GO                 ?= go
GOLANGCI_VERSION   := v2.14.0
VULN_VERSION       := v1.11.0
GORELEASER_VERSION := v2.20.7
# This is built first, because it can check the code for other systems only if it runs on this one.
GOLANGCI           := bin/golangci-lint-$(GOLANGCI_VERSION)
GORELEASER         := $(GO) run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION)
GOVULNCHECK        := $(GO) run golang.org/x/vuln/cmd/govulncheck@$(VULN_VERSION)
MIN_COVERAGE       := 100
FUZZTIME           ?= 15s
BENCHTIME          ?= 1s
COVER              := bin/cover
# What signs programs for macOS. The name changes with the script, so that new versions are downloaded.
export TOOLS       := $(CURDIR)/bin/tools-$(shell cksum < installer/tools.sh | cut -d ' ' -f 1)

.DEFAULT_GOAL := help

.PHONY: help
help: ## List the targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-z0-9-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: check
check: deps-check fmt-check build-platforms release-check lint cover test-race fuzz vuln ## Run everything CI runs, except what needs a snapshot

.PHONY: deps-check
deps-check: ## Fail if go.mod is not tidy or there is a dependency
	$(GO) mod tidy -diff
	@found="$$($(GO) list -m -f '{{if not .Main}}{{.}}{{end}}' all)" || exit 1; if [ -n "$$found" ]; then \
		echo "there should be no dependencies, found:"; echo "$$found"; exit 1; fi

.PHONY: build
build: ## Build bin/gocovdedup for this computer
	$(GO) build -trimpath -o bin/ .

.PHONY: install
install: ## Install gocovdedup in GOPATH/bin
	$(GO) install -trimpath .

.PHONY: fmt
fmt: ## Format the code
	gofmt -w *.go testdata

.PHONY: fmt-check
fmt-check: ## Fail if any file is not formatted
	@files="$$(gofmt -l *.go testdata)" || exit 1; if [ -n "$$files" ]; then \
		echo "not formatted, run 'make fmt':"; echo "$$files"; exit 1; fi

.PHONY: build-platforms
build-platforms: ## Compile the code and tests for every supported platform
	@set -e; for os in darwin linux windows; do for arch in amd64 arm64; do \
		echo "$$os/$$arch"; GOOS=$$os GOARCH=$$arch $(GO) vet ./...; done; done

$(GOLANGCI):
	GOBIN='$(CURDIR)/bin' $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
	mv bin/golangci-lint '$@'

.PHONY: lint
lint: $(GOLANGCI) ## Run golangci-lint
	$(GOLANGCI) run ./...

.PHONY: test
test: ## Run the tests
	$(GO) test ./...

.PHONY: test-race
test-race: ## Run the tests with the race detector
	$(GO) test -race ./...

# The tests cannot run main itself, so this runs the finished program too, and lets it merge both.
.PHONY: cover
cover: ## Run the tests and the program, and fail if coverage drops below MIN_COVERAGE
	rm -rf $(COVER) && mkdir -p $(COVER)/data
	$(GO) test -coverprofile=$(COVER)/tests.out ./...
	$(GO) build -cover -o $(COVER)/ .
	GOCOVERDIR=$(COVER)/data $(COVER)/gocovdedup --version
	$(GO) tool covdata textfmt -i=$(COVER)/data -o=$(COVER)/program.out
	$(GO) run . -o coverage.out $(COVER)/tests.out $(COVER)/program.out
	$(GO) tool cover -func=coverage.out >$(COVER)/report.txt
	@awk '/^total:/ {sub("%", "", $$3); total = $$3} \
		END {if (total == "") {print "there is no total"; exit 1}; print "coverage: " total "%"; \
		if (total + 0 < $(MIN_COVERAGE)) {print "below the minimum of $(MIN_COVERAGE)%"; exit 1}}' $(COVER)/report.txt

.PHONY: bench
bench: ## Run the benchmarks, each for BENCHTIME
	$(GO) test -run '^$$' -bench . -benchtime $(BENCHTIME) .

.PHONY: fuzz
fuzz: ## Run each fuzz test for FUZZTIME
	@set -e; for name in FuzzMerge FuzzIgnore; do \
		$(GO) test -run '^$$' -fuzz "^$$name\$$" -fuzztime $(FUZZTIME) .; done

.PHONY: vuln
vuln: ## Scan for known vulnerabilities, test code included
	$(GOVULNCHECK) -test ./...

$(TOOLS):
	sh installer/tools.sh '$@'

.PHONY: release-check
release-check: ## Check the GoReleaser configuration
	$(GORELEASER) check

.PHONY: snapshot
snapshot: $(TOOLS) ## Build all of a release in dist, without publishing
	$(GORELEASER) release --snapshot --clean

.PHONY: next-msi
next-msi: ## Make a second Windows installer from "make snapshot", with the same version, to test replacing the first
	mkdir -p dist/next/program
	cp dist/windows_windows_amd64_v1/gocovdedup.exe dist/next/program
	version=$$(jq -r '.tag | ltrimstr("v") | split("-")[0]' dist/metadata.json) && \
		sh installer/build-msi.sh '$(CURDIR)/dist/next/program/gocovdedup.exe' amd64 "$$version" true

.PHONY: test-deb
test-deb: ## Install, use and remove the package from "make snapshot" in Ubuntu and Debian
	@set -e; for image in ubuntu:22.04 debian:12; do echo "$$image"; \
		docker run --rm --volume "$(CURDIR)/dist/gocovdedup-linux-$$($(GO) env GOARCH).deb:/gocovdedup.deb:ro" \
			--volume "$(CURDIR)/testdata:/testdata:ro" "$$image" sh -ec ' \
			dpkg -i /gocovdedup.deb >/dev/null; gocovdedup --version; \
			gocovdedup /testdata/go1.27.out | cmp - /testdata/go1.27.out; \
			dpkg -r gocovdedup >/dev/null; test ! -e /usr/bin/gocovdedup'; done

.PHONY: release
release: $(TOOLS) ## Build a tagged version, and upload it as a draft. Only the release workflow runs this
	$(GORELEASER) release --clean
