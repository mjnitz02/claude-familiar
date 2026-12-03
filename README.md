<p align="center">
  <img src="assets/banner.jpg" alt="Claude Familiar" width="800">
</p>

<p align="center">
  <a href="https://github.com/mjnitz02/claude-familiar/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/mjnitz02/claude-familiar/ci.yml?branch=main&label=tests" alt="Tests"></a>
  <a href="https://github.com/mjnitz02/claude-familiar/actions/workflows/codeql.yml"><img src="https://img.shields.io/github/actions/workflow/status/mjnitz02/claude-familiar/codeql.yml?branch=main&label=codeql" alt="CodeQL"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/mjnitz02/claude-familiar" alt="License"></a>
  <img src="https://img.shields.io/badge/macOS-only-555?logo=apple" alt="macOS only">
  <img src="https://img.shields.io/badge/go-1.27%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.27+">
  <img src="https://img.shields.io/badge/Claude%20Code-2.1.335%2B-D97757" alt="Claude Code 2.1.335+">
</p>

A small floating Claude that sits beside your terminal and reacts to what a
[Claude Code](https://docs.claude.com/en/docs/claude-code) session is doing: curious while it
reads, nervous while the tests run, pleased when they pass, and waving for attention when a
permission prompt or a question is waiting on you.

It's just for fun. There's no voice, no chat and nothing in the cloud: a few hooks, a small Go
server on `127.0.0.1`, and a transparent window.

## What it does

- **Opt in per session.** Plugin hooks fire in every session, but the avatar only reacts to
  the sessions you attach with `/familiar:avatar`. Run ten sessions, attach the one you care
  about, or attach several.
- **Shows you who's waiting.** A session blocked on you (a permission prompt, a question, a
  plan to approve) outranks one that is working, and gets a badge with its project name. That
  makes it easy to see from another window when a turn has finished.
- **28 expressions × 3 outfits × 6 variations**, in two avatars (female and male). It picks a
  random variation each time, so the same face doesn't repeat every time it comes back.
- **Stays out of the way.** Drag to move it. Clicks on the transparent area go through to the
  window underneath. Right-click to change Avatar, Outfit and Size (S / M / L) or close it.
  It remembers all of them.
- **Costs nothing when it's off.** With no server running, each hook is one `curl` to a closed
  port that exits at once.

## Quick start

**Needs:** macOS, [Go](https://go.dev/dl/) 1.27+ (an older Go fetches the right toolchain
by itself), the Xcode Command Line Tools for `swiftc` (`xcode-select --install`), and Claude
Code 2.1.335 or later.

```sh
claude plugin install familiar --marketplace mjnitz02/claude-familiar
```

Restart Claude Code, then in the session you want her in:

```
/familiar:avatar        # attach this session (starts the server and window if needed)
/familiar:avatar off    # detach it
```

The first start builds the server and the window from source into `~/.cache/claude-sidecar/`,
which takes a few seconds. Later starts are instant. The server shuts itself down when its
last session detaches, ends, or its `claude` process goes away, and the window closes with it.

**Updating:** `claude plugin update familiar@familiar`, then restart. Every commit to `main`
is a release, and the next start rebuilds from the new source.

## What she reacts to

| The session is… | Face |
|---|---|
| reading, searching, or running a command that only reads | curiosity |
| editing or writing files | optimism |
| running tests, lint or a build | nervousness, then approval if they pass |
| committing, pushing, opening a PR | excitement |
| starting a subagent | excitement |
| waiting on a permission prompt | nervousness, plus a badge |
| asking you a question, or idle and waiting for input | caring, plus a badge |
| presenting a plan | pride, plus a badge |
| hitting failed tool calls | confusion, then annoyance after three in a row |
| interrupted with Esc | surprise |
| finishing a turn | pride if it edited something, relief if it fought through failures, joy otherwise |
| dying on an API error | sadness |

A few words in your prompt get a quick reaction too ("thanks", "lol", "sorry", "nice",
"ugh"). The whole mapping is the top of [`sidecar/main.go`](sidecar/main.go), meant to be
tuned.

## How it works

```
Claude Code hook ─▶ sidecar/hook.sh ─▶ POST /hook ─▶ Go server ─▶ SSE /events ─▶ page.html
                                                        ▲                          │
                          /familiar:avatar ─▶ /attach ──┘          panel.swift (floating window)
```

- [`hooks/hooks.json`](hooks/hooks.json) sends each event to
  [`sidecar/hook.sh`](sidecar/hook.sh): one `curl` with a 0.5s cap that always exits 0.
- [`sidecar/main.go`](sidecar/main.go) (stdlib only) keeps a small state per attached session
  (idle, working, waiting), picks the face to show, and pushes it to the page over
  Server-Sent Events. Events from sessions that aren't attached are dropped.
- [`sidecar/page.html`](sidecar/page.html) crossfades between images.
  [`sidecar/panel.swift`](sidecar/panel.swift) is a borderless `NSPanel` around a `WKWebView`.
- `/familiar:avatar` runs [`bin/familiar`](bin/familiar) → [`sidecar/avatar.sh`](sidecar/avatar.sh)
  through the Bash tool, the only place that has the session's `CLAUDE_CODE_SESSION_ID`.

The images are WebP in `sidecar/assets/set_<avatar>/<outfit>/<expression>/`. Add a
`set_<name>` folder with the same layout and it shows up under Avatar.
`sidecar/assets/reference/` holds the neutral base image of each avatar and outfit, which every
expression was generated from. The avatar doesn't show them.

### Settings

| Variable | Default | |
|---|---|---|
| `CLAUDE_SIDECAR_PORT` | `7777` | port for the server, the hooks and the window |
| `CLAUDE_SIDECAR_PANEL` | `1` | `0` skips the window; open `http://127.0.0.1:7777/` in a browser instead |

Set them in the environment Claude Code starts from, so the hooks and the Bash tool both see
them.

## Privacy

Everything stays on your machine. The server listens on `127.0.0.1` only. From each hook
payload it decodes only the session id, the tool name, a Bash command, a notification message
and your prompt (for the quick reactions). It uses them to pick a face and keeps none of
them; the project name on a badge comes from the folder name. Hook payloads are only written to disk if you start it
with `-capture <file>`, which is a debugging flag.

## Development

Everything runs through [Task](https://taskfile.dev); `task` alone lists the targets.

```sh
task check   # gofmt, go vet, golangci-lint, go test -race, and a type-check of panel.swift
```

To work on a checkout, `task install` loads it as the plugin (a symlink at
`~/.claude/skills/familiar`), so edits are live after a restart. Uninstall the marketplace
copy first, or every event arrives twice. `task validate` runs `claude plugin validate`.

The images were made with Qwen-Image on a local GPU, using a separate tool
(character-expression-generator, not public yet). `sidecar/build-assets.mjs` turns its PNGs
into the WebP files here.

See [CONTRIBUTING](.github/CONTRIBUTING.md) before opening a PR.

## License

MIT. See [`LICENSE`](LICENSE).

Not affiliated with or endorsed by Anthropic. "Claude" is Anthropic's trademark; this is a fan
project.
