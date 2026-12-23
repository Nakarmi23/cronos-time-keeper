.PHONY: run build test fmt vet lint vulncheck demo dev-reset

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

# dev-reset throws away everything that isn't real data: the Development
# build's config file and database (with any SQLite sidecar files) and the
# gitignored .sandbox/ folder. It succeeds whether or not those files exist,
# and never touches the Release build's config.toml or cronos.db. See
# docs/adr/0002 for how the Development build's files are located.
dev-reset:
	@cfg="$$XDG_CONFIG_HOME"; case "$$cfg" in /*) ;; *) cfg="$$HOME/.config" ;; esac; \
	data="$$XDG_DATA_HOME"; case "$$data" in /*) ;; *) data="$$HOME/.local/share" ;; esac; \
	rm -f "$$cfg/cronos/config-dev.toml" \
	      "$$data/cronos/cronos-dev.db" \
	      "$$data/cronos/cronos-dev.db-wal" \
	      "$$data/cronos/cronos-dev.db-shm" \
	      "$$data/cronos/cronos-dev.db-journal"; \
	rm -rf .sandbox; \
	echo "development config, database and .sandbox/ removed"
