# Local CI parity for github.com/eshu-hq/eshu-parser.
GO ?= go
GOLANGCI_LINT_VERSION ?= v2.13.0

export CGO_ENABLED := 1
export CGO_CFLAGS := -O2 -g -std=gnu17

.PHONY: build test race vet lint tidy-check file-cap dir-cap boundary pre-push

build:
	$(GO) build ./...

test:
	$(GO) test -count=1 ./...

race:
	$(GO) test -race -count=1 ./...

vet:
	$(GO) vet ./...

lint:
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...
	@tmp=$$(mktemp); trap 'rm -f "$$tmp"' EXIT; \
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) fmt --diff ./... > "$$tmp" || true; \
	if [ -s "$$tmp" ]; then cat "$$tmp"; exit 1; fi

tidy-check:
	$(GO) mod tidy -diff
	git diff --exit-code -- go.mod go.sum

file-cap:
	@over=$$(find . -name '*.go' -not -path './vendor/*' -not -path './testdata/*' -exec wc -l {} + | awk '$$1 > 500 && $$2 != "total" {print}'); \
	if [ -n "$$over" ]; then echo "$$over"; echo "FAIL: .go files over 500 lines"; exit 1; fi

dir-cap:
	@over=$$(find . -name '*.go' -not -name '*_test.go' -not -path './vendor/*' -not -path './testdata/*' -exec dirname {} \; | sort | uniq -c | awk '$$1 > 40 {print}'); \
	if [ -n "$$over" ]; then echo "$$over"; echo "FAIL: directories over 40 non-test .go files"; exit 1; fi

boundary:
	$(GO) test -count=1 -run 'TestNoCoreModuleImports|TestDirectoryCap40NonTestGoFiles|TestFileCap500Lines' .

pre-push: vet lint tidy-check file-cap dir-cap boundary build test
