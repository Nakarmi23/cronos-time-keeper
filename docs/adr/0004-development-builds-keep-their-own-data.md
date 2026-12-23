# Development builds keep their own data, decided when the binary is built

Every build made from the repo used the same config file and database as an
installed Release build. Debugging left test Clients, Projects and Entries in
real data, and unreleased migrations ran against the real database, leaving it
at a schema version the latest release couldn't open.

Cronos now tells a **Development build** from a **Release build** when the
binary is built, and nothing at run time (no environment variable, config key
or flag) can change which kind a binary is:

- **Development build:** made by `make run` or `make build`, which mark it
  through linker flags (`-X main.buildMarker=development`), or any build with
  no version at all, such as `go run`. `make build VERSION=…` is still a
  Development build.
- **Release build:** every other build, including GitHub releases, `go install`
  and a plain `go build` in a git checkout, which Go stamps with a version.

The entrypoint works out the build type once and passes it where it is
needed. A Development build keeps `config-dev.toml` and `cronos-dev.db` in the
same directories a Release build uses under ADR 0002's platform rules. On
Windows it never falls back to the old `.config` / `.local\share` locations,
so it can never pick up a Release build's file there. Both files start empty
or from defaults; a Development build never reads, copies or opens the
Release build's files.

## Considered Options

- **Infer the build type from the version alone** (a `git describe`
  prerelease means Development): `go install` of an untagged commit records a
  pseudo-version, so those users would silently move to an empty database.
- **Development as the default, with releases marked instead:** every
  `go install` user would move to an empty database, since `go install` can't
  set linker flags.
- **A config key:** circular, since the build type decides which config file
  is read.
- **An environment variable as the switch:** easy to forget in a new shell,
  and one forgotten shell is enough to taint real data.
- **An environment variable that forces Release:** lets a Development build
  open real data, which is the one thing this rules out.
- **A one-way `CRONOS_DEV=1`**, which could only make a build *more*
  Development (for example a plain `go build` from the repo): harmless, but
  not needed yet. Left for later.

## Consequences

- A plain `go build` or `go install` run from the repo makes a Release build
  that uses the real data. The README tells developers to use `make`.
- Development data is throwaway. Its schema can run ahead of, or differ from,
  any release's.
- Moving existing files to the development names is a one-time manual step,
  not app behaviour.
- A Development build never Updates and never shows Release Notes, so the
  binary being worked on is never replaced and a Release build's Update state
  is never disturbed. See [ADR 0003](0003-update-from-github-releases.md).
