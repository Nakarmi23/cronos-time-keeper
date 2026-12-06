# Ralph loop config for cronos-time-keeper. See docs/agents/ralph.md.
RALPH_TEMPLATE=ralph-go:v1
RALPH_HOSTS="proxy.golang.org:443,sum.golang.org:443,storage.googleapis.com:443"

ralph_check() {
  u="$(gofmt -l .)"
  [ -z "$u" ] || { echo "gofmt needed:"; echo "$u"; return 1; }
  go vet ./... && golangci-lint run ./... && go test ./...
}
