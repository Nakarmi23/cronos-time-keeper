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
- `make lint` — golangci-lint, configured in `.golangci.yml`

## Rules

- **Git commits:** never add Claude as a co-author. Do not include any
  `Co-Authored-By: Claude ...` trailer (or similar AI attribution) in commit
  messages or PR descriptions.
- **Atomic commits:** each commit contains one logical change that builds and
  passes on its own. Split unrelated changes (e.g. a refactor and a feature)
  into separate commits.
- **Conventional Commits:** commit messages follow
  [Conventional Commits](https://www.conventionalcommits.org/):
  `<type>(<optional scope>): <description>`, e.g. `feat(ui): add timer view`.
  Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`,
  `ci`, `chore`, `revert`. Use `!` or a `BREAKING CHANGE:` footer for breaking
  changes.
- **PRODUCT.md:** update `PRODUCT.md` yourself as you implement changes,
  without waiting to be asked. Whenever a change adds, removes, or alters a
  feature, screen, keybinding, or the project's direction, edit `PRODUCT.md`
  (status, features table, keybindings) in the same commit as the code. It is
  a high-level product overview, not technical documentation.
- **README.md:** the README is the user-facing reference for commands,
  TUI controls (keybindings, mouse, `:` commands) and settings. Whenever a
  change adds, removes, or alters a command, flag, key, or setting, update
  the matching README section in the same commit, alongside `PRODUCT.md`.
- Run `gofmt`, `go vet ./...` and `golangci-lint run ./...` before committing.
- **Branch naming:** `<type>/<ticket-number>-<ticket-title>[-<meta-details>]`,
  all lowercase kebab-case.
  - `<type>` is a Conventional Commits type (`feat`, `fix`, `docs`,
    `refactor`, `chore`, …) matching the ticket's main change.
  - `<ticket-number>` is the GitHub issue number, without `#`.
  - `<ticket-title>` is the issue title in kebab-case; shorten it if long,
    but keep it recognizable.
  - `<meta-details>` is optional extra context (e.g. `wip`, `spike`, `v2`).
  - Examples: `feat/2-cobra-root-sqlite-bootstrap`,
    `fix/14-timer-pause-drift-hotfix`.
- **Branching for tickets:** every ticket gets its own branch. Never commit
  ticket work directly to `main`. Pick the base from the ticket's
  dependencies (its "blocked by" issues, see `docs/agents/issue-tracker.md`):
  - **No unmerged dependencies** (none at all, or all already merged): branch
    from an up-to-date `main` (`git fetch` and branch from `origin/main`).
  - **Exactly one unmerged dependency:** branch from that dependency's branch,
    and open the PR against that branch so its diff shows only this ticket.
    Once the dependency merges, rebase onto `main` and retarget the PR to
    `main`.
  - **Several unmerged dependencies:** branch from an up-to-date `main`, then
    `git merge` each unmerged dependency branch into it. Open the PR against
    `main`, and list the dependency PRs in its description, noting that they
    must merge first.
  - If a dependency branch changes later, bring those changes in (rebase onto
    it in the single-dependency case, merge it again otherwise).
  - If a dependency has no branch yet, stop and ask; don't start the ticket.

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues for `Nakarmi23/cronos-time-keeper`, managed with the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `CONTEXT.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Ralph loop

The external `ralph` tool works `ready-for-agent` issues unattended in Docker
sandboxes, one PR per Ticket, stacking PRs on their blockers. This repo's
settings are in `.ralph/` (`config.sh` holds the checks a Ticket must pass);
see `docs/agents/ralph.md`.
