VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PLATFORMS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64

.PHONY: build test eval lint binaries install-dev

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o dist/customs ./cmd/customs

test:
	go test ./...

eval:
	go test ./internal/detect -run TestEval -count=1 -v | grep -E "corpus=|FAIL|PASS|FP |FN "

lint:
	go vet ./...
	test -z "$$(gofmt -l .)"

# Prebuilt binaries committed under bin/ (docs/distribution.md#binaries-in-the-repo).
binaries:
	@for p in $(PLATFORMS); do \
	  os=$${p%/*}; arch=$${p#*/}; \
	  echo "building bin/customs-$$os-$$arch"; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o bin/customs-$$os-$$arch ./cmd/customs || exit 1; \
	done

install-dev:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/customs-$$(go env GOOS)-$$(go env GOARCH) ./cmd/customs
