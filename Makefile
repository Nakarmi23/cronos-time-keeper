.PHONY: run build test fmt vet

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null)
LDFLAGS := -X main.version=$(VERSION)

run:
	go run -ldflags "$(LDFLAGS)" ./cmd/cronos

build:
	go build -ldflags "$(LDFLAGS)" -o bin/cronos ./cmd/cronos

test:
	go test ./...

fmt:
	gofmt -w .

vet:
	go vet ./...
