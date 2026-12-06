# Ralph loop

The maintainer works some of this repo's issues with the Ralph loop, an agent
loop that builds each `ready-for-agent` Ticket in its own Docker sandbox and
opens a pull request for it. The loop's PRs are reviewed and merged like any
other PR; the loop never merges anything itself.

The loop is a separate tool, `ralph`. Its README defines the vocabulary used
here (Spec, Ticket, Free Ticket, Claim, Hand-off, Run, Worker, Stack), the full
workflow, and setup.

## In this repo

- `.ralph/config.sh`: the sandbox template (Go and `golangci-lint`), the hosts
  a sandbox may reach (the Go module proxy), and the checks a Ticket must pass
  before its PR opens: `gofmt`, `go vet`, `golangci-lint`, `go test`.
- `.ralph/prompt.md`: rules this repo adds to every agent prompt.
- `.ralph/state/`: logs, plans and pid files of Runs; not committed.

Run `ralph run`, `ralph free`, `ralph pick`, `ralph restack` or `ralph clean`
from anywhere in the repo.

## What contributors should know

- Only issues the maintainer wrote are ever given to an agent. An issue you
  open is never fed to the loop, even if it gets the `ready-for-agent` label;
  the maintainer opens their own Ticket from it instead.
- The loop's comments end with a hidden `<!-- ralph:... -->` marker, and its
  PRs carry a **Decisions** section explaining the choices the agent made.
- `agent:in-progress` on an issue means the loop is working on it. To take a
  Ticket over, the maintainer assigns it to someone.
