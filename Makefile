.PHONY: run build test fmt vet lint vulncheck demo

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null)
# make run and make build mark the binary as a Development build, which
# keeps its own config file and database. See docs/adr/0004.
LDFLAGS := -X main.version=$(VERSION) -X main.buildMarker=development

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

# lint needs golangci-lint: https://golangci-lint.run/welcome/install/
lint:
	golangci-lint run ./...

# vulncheck reports known vulnerabilities in code Cronos calls.
vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# demo records the README's TUI and CLI demos in docs/demo/. Needs vhs:
# https://github.com/charmbracelet/vhs
demo: build
	vhs docs/demo/tui.tape
	vhs docs/demo/cli.tape
