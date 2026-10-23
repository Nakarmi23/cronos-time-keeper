# CLAUDE.md

Guidance for Claude Code when working in this repository.

## Project

Cronos Time Keeper — a terminal UI (TUI) app written in Go using
[Bubble Tea v2](https://github.com/charmbracelet/bubbletea) (`charm.land/bubbletea/v2`)
and [Lip Gloss v2](https://github.com/charmbracelet/lipgloss) (`charm.land/lipgloss/v2`).

## Layout

- `cmd/cronos/` — entrypoint (`main.go`), wires up and runs the Bubble Tea program.
- `internal/ui/` — Bubble Tea models, views, and Lip Gloss styles.

## Commands

- `make run` — run the app
- `make build` — build to `bin/cronos`
- `make test` — run tests
- `make fmt` / `make vet` — format and vet

## Rules

- **Git commits:** never add Claude as a co-author. Do not include any
  `Co-Authored-By: Claude ...` trailer (or similar AI attribution) in commit
  messages or PR descriptions.
- **Product.md:** always keep `Product.md` up to date. Whenever a change adds,
  removes, or alters a feature, screen, keybinding, or the project's direction,
  update `Product.md` in the same change. It is a high-level product overview,
  not technical documentation.
- Run `gofmt` and `go vet ./...` before committing.
