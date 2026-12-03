# Security Policy

## Supported versions

This is a personal open-source project. Only the latest commit on `main`
receives security fixes.

## Reporting a vulnerability

Please **do not open a public issue** for security problems.

Report privately via GitHub's
[private vulnerability reporting](https://github.com/mjnitz02/claude-familiar/security/advisories/new),
which notifies the maintainer directly and keeps the report confidential until
a fix ships.

Expect an initial response within roughly a week. As a single-maintainer
project there is no formal SLA, but reports are taken seriously and credited
in the advisory unless you'd rather stay anonymous.

## Scope

In scope: this repository's source, its GitHub Actions workflows, and the
hooks, skill and `bin/` script it installs into Claude Code. The hooks run in
every Claude Code session on the machine, so anything that lets a hook do more
than forward its payload to `127.0.0.1`, or lets the server be reached from
off the machine without `-addr` asking for it, is a vulnerability.

Out of scope: issues that need an already compromised local machine, and
anything reachable only after you start the server with `-addr` on a
non-loopback address yourself.
