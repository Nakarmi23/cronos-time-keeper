# Security Policy

## Supported versions

Cronos is in early development. Only the latest release gets security
fixes.

## Reporting a vulnerability

Please don't report security problems in public issues, discussions or
pull requests.

Report them privately through GitHub instead: open the
[Security tab](https://github.com/Nakarmi23/cronos-time-keeper/security)
and choose **Report a vulnerability**. Include what you found, how to
reproduce it, and what an attacker could do with it.

You can expect a first reply within a week. Once a fix is ready, it is
released and the report is published as a security advisory, crediting
you unless you'd rather stay anonymous.

## Scope

Cronos is a local, single-user tool: it has no server, account or network
access, and keeps its data in a SQLite file and a config file in your home
directory. Useful reports include, for example:

- a crafted database or config file that makes Cronos crash, hang, or run
  code
- Cronos creating its files with permissions that let other users on the
  machine read them
- a vulnerable dependency that Cronos actually uses in a way that matters

Problems that need someone to already control your user account or your
files are out of scope.
