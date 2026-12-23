# Cronos replaces itself from GitHub releases

When the terminal UI opens, Cronos checks GitHub for a newer stable release
(at most once a day, silently on failure) and offers to Update. On a yes it
downloads the release archive for its OS and CPU, verifies it against the
release's `checksums.txt`, replaces its own binary and starts again.
`cronos update` does the same on demand. This applies to every build that
knows its version, including `go install` builds, which are replaced by the
release binary; versionless source builds never check. Development builds
never Update whatever their version; see
[ADR 0004](0004-development-builds-keep-their-own-data.md).

Users installed Cronos from a script, an archive or `go install`, and there
is no package manager to lean on, so without this most copies would stay on
whatever version they were first installed at.

## Considered Options

- **Notify only**: show "v0.4.0 is available" and leave installing to the
  user. Safer, but a terminal tool's users rarely act on it, and it means
  documenting a different upgrade step per install method.
- **Update `go install` builds with `go install`**: needs a Go toolchain at
  update time and rebuilds what the release already ships.
- **Package managers (Homebrew, Scoop)**: none are set up; they would replace
  this for their users if added later.

## Consequences

- The check is on by default; `check_for_updates = false` turns it off. The
  last check time, any skipped version and the last version opened are kept
  in the SQLite database, not in config or a loose state file.
- A binary in a folder Cronos can't write to is never replaced; the user is
  told to run `cronos update` with the needed rights.
- Release assets, their names and `checksums.txt` become a contract with
  every installed copy: changing the GoReleaser archive layout can break
  Updates for versions already in the field.
