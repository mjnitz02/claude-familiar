# Claude sidecar — checklist

A floating Claude avatar whose expression follows a Claude Code session. Personal and just for
fun; no voice. Kept deliberately small: varie-claude-avatar (Electron, ~5k lines) is the example
of what not to grow into.

**Run it:** `/familiar:avatar` with the plugin installed (`task install` links this checkout),
or ask Claude to run `sidecar/avatar.sh on` (it needs the session's env), and `off` to stop.
Only sessions that ran `on` move the avatar. Everything stops when the last one detaches.

## Done

- [x] Expression images: `set1`, 3 outfits x 28 expressions x 6 variations (504), approved 2026-11-30
- [x] Explored varie-claude-avatar; kept only the idea of a floating avatar the session spawns
- [x] Server in Go (stdlib only): hooks → `POST /hook` → SSE → page (`sidecar/main.go`)
- [x] Page: transparent, crossfades to a random variation, per-session "waiting" badges (`page.html`)
- [x] Hooks: one curl each, a no-op when the server is down (`hook.sh`, `.claude/settings.local.json`)
- [x] Opt-in per session: attach/detach, other sessions ignored, detach on SessionEnd or dead PID,
      server exits when empty (`avatar.sh`)
- [x] Floating window: Swift NSPanel + WKWebView, drag to move, right-click Close, position
      remembered, quits with the server (`panel.swift`)
- [x] Display images: `sidecar/assets/set_female/<outfit>/<expression>/seedN.webp` (504, 47MB, down
      from 564MB of PNGs) plus `assets/reference/` (the neutral bases, female and male: not
      served, kept on purpose as the originals to sanity-check against). Made by
      `sidecar/build-assets.mjs`, which imports `toExportWebp` (`cleanPixels` + WebP q90, full
      896x1184) from character-expression-generator. Full size so Large stays sharp on Retina.
      Raw PNGs live in ~/workspaces/claude-familiar-corpus/images.
- [x] Right-click menu: Outfit (from the manifest) and Size (S 240 / M 320 / L 448, resizes
      from the bottom-right corner); both remembered. Replaces `CLAUDE_SIDECAR_WIDTH`.
- [x] Event → expression model replacing the first-guess `react()`: session phases, timed
      flashes (confusion → annoyance on failure streaks, surprise on Esc, pride/relief/joy on
      Stop by how the turn went), prompt-word flashes, and a dwell so tool bursts don't flicker
- [x] Click-through on the transparent area: the page posts a 56x74 alpha mask of the current
      image, and the panel toggles `ignoresMouseEvents` as the cursor moves over it

## Next

- [x] Male avatar: right-click Avatar → Female/Male (2026-12-03). The server reads every
      `sidecar/assets/set_<name>/` (`-assets`, was `-images`); `set_1` was renamed `set_female`.
      `set_male` is finished and in `sidecar/assets` (same 3 outfits x 28 x 6, 504, 33MB), with
      newer nervousness/disgust eye wording than set_female (Matt: fine that they differ).

- [ ] Check the new mapping in live use (`react()` and the tables above it in `main.go`). Model:
      each session is idle / working (face from its last tool) / waiting; display priority is
      waiting > a timed flash > the most recently active working session > neutral; the page
      holds each face at least 1.2s. Tests replay a real capture (`sidecar/testdata`).
  - First live run 2026-12-03: a 40-minute claude-memory session (issue #29 / PR #30) in auto
    mode, captured to `~/.cache/claude-sidecar/live-2026-12-03.jsonl` (138 events). Matt: she
    responded well, and was useful for seeing from another session when a turn finished.
  - Not seen in a real payload yet: `is_interrupt: true`, `PermissionDenied`, `StopFailure`,
    `ExitPlanMode`. `UserPromptSubmit.prompt` is seen (two "Thanks" fired gratitude).
  - Bash was ~50 of 56 tool calls and wasn't in `toolFaces`, so she sat on `curiosity` nearly the
    whole time. **Changed 2026-12-03, check in live use:** Bash gets a face from its command
    (`bashFaces`: commit/push/PR excitement, tests/lint/build nervousness then an approval flash
    when they pass, heredoc/`sed -i` writes optimism, everything else curiosity). On that capture:
    33 curiosity, 16 optimism, 7 nervousness + 7 approval. The page also swaps in another
    variation of the same face when an event arrives after 8s on it, and never repeats a face's
    last image when it comes back to it.
  - `SubagentStop` fired 6 times with no `SubagentStart` and an empty `agent_type`: Claude Code's
    own background agents (the next-prompt suggestion ~1s after Stop, a recap ~2 min after idle),
    not Agent-tool subagents. Real subagents already show via `PreToolUse Agent`. **Dropped** the
    `SubagentStart/Stop` hooks (2026-12-03, both repos). `Pre/PostCompact` still haven't fired.
  - Fixed: a prompt queued mid-turn no longer resets the turn's `edits`/`failures`.
- [ ] Check with real events, not just my test decoys:
  - [ ] a second real `claude` session attached at the same time
  - [ ] a real permission prompt, and the badge clearing once it's answered (the 2026-12-03 run
        was auto mode, so none fired)
  - [x] a real idle `Notification`: `message` "Claude is waiting for your input",
        `notification_type: "idle_prompt"`, 60s after Stop. It sets the caring face + badge.
  - [ ] a real `AskUserQuestion`

## Later / maybe

- [ ] iPad over the LAN (`-addr 0.0.0.0:7777`), not tried yet
- [x] Use it from other repos: the plugin's hooks run in every session (2026-12-03)

## When it becomes a real repo / plugin

- [x] `.gitignore` (raw `images/`, hook captures, local settings), `Taskfile.yml` (`task check` =
      lint + test + panel type-check), `.github/` in the eight-repo shape: CI `test`/`lint`/
      `secrets` (+ `panel` on macOS, main only, not required), CodeQL go/javascript-typescript/
      actions, Dependabot gomod + actions with automerge. 2026-12-03, `task check` and actionlint
      pass locally; nothing has run on GitHub yet.
- [ ] On creating the GitHub repo: the `main` ruleset (required: `test`, `lint`, `secrets`,
      `Analyze go`, `Analyze javascript-typescript`, `Analyze actions`, `CodeQL`), CodeQL
      default setup off, private vulnerability reporting on. Read meta/repo-automation first.
- [x] README, LICENSE (MIT), `.github/` SECURITY, CONTRIBUTING, PR + issue templates; banner
      and icon in `assets/`, made from the avatar images (2026-12-03)
- [x] Removed the image generation scripts (`generate.py`, `sheet.py`, `viewer.py`,
      `server.sh`, `prompts*.txt`) on 2026-12-03: character-expression-generator took that work over. They're in the
      `Initial version` commit if ever needed. `build-assets.mjs` stays: it's how its PNGs
      become `sidecar/assets`.

- [x] Packaged like claude-hybrid-memory (2026-12-03): plugin `familiar`, marketplace in
      `.claude-plugin/`, `hooks/hooks.json` (same 13 events), `bin/familiar` (on the Bash
      tool's PATH, execs `avatar.sh`), skill `/familiar:avatar [on|off]` with
      `disable-model-invocation`. `sidecar/plugin_test.go` checks the files agree.
      Verified end to end: `claude -p --plugin-dir . "/familiar:avatar"` attached, and the
      plugin's SessionEnd hook detached it and stopped the server.
- [x] Go binary and panel ship as source, built on first `on` into `~/.cache/claude-sidecar`
      (needs Go + Xcode CLT; `avatar.sh` says which is missing). No binaries in git, no
      release workflow. Revisit if a machine without Go needs it.
- [x] Skill's `` !`cmd` `` shell: sidestepped. The skill has Claude run `familiar` through the
      Bash tool, which is known to have `CLAUDE_CODE_SESSION_ID` and `CLAUDE_PID`.
- [x] Commit only `sidecar/assets`, never the raw PNGs
- [ ] Once installed here: remove `.claude/settings.local.json` in this repo and in
      claude-memory, or events arrive twice (claude-memory's still points at the old
      `claude-personality` path, which no longer exists)

## Dropped

- 2x upscale: the 896px-wide source is already more than a 320pt panel needs
