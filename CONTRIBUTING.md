# Contributing to Cronos

Thanks for wanting to help. Bug reports, ideas and pull requests are all
welcome. By taking part you agree to follow the
[Code of Conduct](CODE_OF_CONDUCT.md).

## Before you start

- **Bugs and small fixes:** open a pull request straight away, or an issue
  first if you'd like to talk it through.
- **New features or big changes:** please
  [open an issue](https://github.com/Nakarmi23/cronos-time-keeper/issues/new/choose)
  first, so we can agree on the approach before you spend time on it.
  Cronos is meant to stay a single-user, local tool: multiple users, sync
  and remote storage are out of scope.
- **Security problems:** don't open an issue. See [SECURITY.md](SECURITY.md).

## Setting up

You need [Go](https://go.dev/dl/) 1.26 or later. Cronos is pure Go (no
cgo), so nothing else is needed.

```sh
git clone https://github.com/Nakarmi23/cronos-time-keeper.git
cd cronos-time-keeper
make run      # run the app
make build    # build to bin/cronos
make test     # run the tests
make fmt      # gofmt
make vet      # go vet
make lint     # golangci-lint (install it first: https://golangci-lint.run/welcome/install/)
make vulncheck  # govulncheck: known vulnerabilities in code Cronos calls
make demo     # record the demo GIFs in docs/demo/ again (needs vhs)
```

`make run` and `make build` make a **Development build**, and so does any
build with no version (such as `go run ./cmd/cronos`). A Development build
keeps its own `config-dev.toml` and `cronos-dev.db`, so working on Cronos
never touches your real data. They sit beside a Release build's files:

- **Linux and macOS:** the config file in `$XDG_CONFIG_HOME/cronos/`, else
  `~/.config/cronos/`; the database in `$XDG_DATA_HOME/cronos/`, else
  `~/.local/share/cronos/`. XDG variables count only when absolute.
- **Windows:** the config file in `%AppData%\cronos\`, the database in
  `%LocalAppData%\cronos\`.

Build with `make`, not a plain `go build` or `go install` from the repo:
those make a Release build, which uses your real `config.toml` and
`cronos.db`. The rules live in `internal/paths`; see
[ADR 0004](docs/adr/0004-development-builds-keep-their-own-data.md).

## Finding your way around

```
cmd/cronos/        entrypoint
internal/build/    which kind of build a binary is (Release or Development)
internal/cli/      Cobra commands
internal/config/   config file loading and defaults
internal/paths/    where the config file and database live on each platform
internal/service/  domain logic and SQLite storage
internal/ui/       Bubble Tea models, views and styles
internal/testdb/   migrated test databases, for tests only
docs/adr/          architecture decision records
```

- [`PRODUCT.md`](PRODUCT.md) describes every feature, command and
  keybinding.
- [`CONTEXT.md`](CONTEXT.md) defines the domain terms (Client, Project,
  Rate, Entry and so on). Please use them as written, in code and in text.
- [`docs/adr/`](docs/adr) records the main design decisions.
- `CLAUDE.md` and `docs/agents/` are instructions for AI coding agents. You
  don't need to read them, but they follow the same rules as this guide.

The TUI and the CLI are thin layers over `internal/service`. A new
capability usually goes in the service first, then gets a command and a
key.

## Making a change

1. **Branch** from an up-to-date `main`, named
   `<type>/<issue-number>-<short-title>`, e.g. `fix/42-timer-pause-drift`.
   Leave out the issue number if there is no issue.
2. **Write tests.** Every package has tests that run the real thing: CLI
   tests run commands in-process, and UI tests press keys and read the
   screen. Add tests in the same style for what you change.
3. **Update `PRODUCT.md`** in the same commit when you add, remove or
   change a feature, command or keybinding.
4. **Check your work:**

   ```sh
   make fmt && make vet && make lint && make test
   ```

## Commits

- Follow [Conventional Commits](https://www.conventionalcommits.org/):
  `<type>(<optional scope>): <description>`, e.g.
  `feat(ui): add timer view`. Types: `feat`, `fix`, `docs`, `style`,
  `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`.
- Keep each commit to one logical change that builds and passes the tests
  on its own. Split a refactor and a feature into separate commits.

## Pull requests

- Fill in the pull request template: what changed, and how you know it
  works.
- The **Checks** workflow must pass: gofmt, `go vet`, golangci-lint, a tidy
  `go.mod`, a macOS compile check, and the tests on Linux and Windows. It runs only when
  a pull request changes code (Go files, modules, lint, release or install
  config); docs-only pull requests skip it. Within it, each job runs only
  when the change needs it: Go and module changes run lint and tests,
  GoReleaser or module changes run the release build, and install script
  changes run the install scripts. A new push to a pull request cancels
  its run still in progress.
- The **Vulncheck** workflow runs
  [govulncheck](https://go.dev/doc/security/vuln/) on pull requests that
  change Go code or modules, and weekly on `main`. If it flags a dependency, update it; if it flags
  the standard library, bump the Go version in `go.mod`.
- Pull requests are merged with **rebase**, so each of your commits lands
  on `main` as you wrote it.

## Releases

Releases are automated with
[release-please](https://github.com/googleapis/release-please) and
[GoReleaser](https://goreleaser.com/), so your commit types decide what
goes out:

- `feat`, `fix`, `perf`, `revert` and `build` commits are listed in
  `CHANGELOG.md` and cut a release. `docs`, `style`, `refactor`, `test`,
  `ci` and `chore` commits don't.
- Cronos is pre-1.0: a `fix` bumps the patch version, and a `feat` or a
  breaking change bumps the minor version.
- After each push to `main` that changes code, release-please updates an open **Release PR**
  with the next version and changelog. Merging it tags the release, and
  GoReleaser attaches binaries for macOS, Linux and Windows.
- The **Release build** check runs a GoReleaser snapshot build on every pull
  request that changes code, so a broken release config is caught before it ships.

## License

By contributing, you agree that your contributions are licensed under the
[MIT License](LICENSE).
