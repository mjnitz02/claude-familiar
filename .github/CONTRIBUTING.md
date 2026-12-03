# Contributing

claude-familiar is a personal, single-maintainer project, built for fun and for one
person's Claude Code setup. It's open source in case someone else wants a familiar too, but
it isn't trying to become a general-purpose product. So:

- **Bug reports and ideas are welcome** via [issues](https://github.com/mjnitz02/claude-familiar/issues).
- **PRs may be declined** if they don't fit, even when they're well made. Open an issue
  first for anything non-trivial.
- **It stays small.** A Go server on the standard library, one Swift file, one HTML page,
  two shell scripts. A change that adds a dependency, a build step or a framework needs a
  very good reason.

## Development

Everything runs through [Task](https://taskfile.dev) (`Taskfile.yml`); `task` alone lists
the targets. You need Go and the Xcode Command Line Tools; golangci-lint runs through
`go run` at a pinned version, so there is nothing else to install.

```sh
task check   # what CI runs, plus the panel type-check
```

Tune expressions at the top of `sidecar/main.go`. The tests replay a real hook capture
(`sidecar/testdata/session.jsonl`): add to it from a real session rather than writing
payloads by hand, because the real shape is usually not the one you'd guess. Never commit a
raw capture: it holds prompts and tool output. `.gitignore` keeps `*.jsonl` out apart from
`sidecar/testdata/`.

To try a change in a real session, see "Development" in the [README](../README.md).

## License

By contributing, you agree your contributions are licensed under the
[MIT License](../LICENSE).
