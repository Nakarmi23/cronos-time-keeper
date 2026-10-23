.PHONY: run build test fmt vet

run:
	go run ./cmd/cronos

build:
	go build -o bin/cronos ./cmd/cronos

test:
	go test ./...

fmt:
	gofmt -w .

vet:
	go vet ./...
