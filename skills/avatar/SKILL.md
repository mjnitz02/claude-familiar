---
name: avatar
description: Attach this Claude Code session to the floating Claude avatar, or detach it. Only the user starts it.
argument-hint: "[on|off]"
disable-model-invocation: true
---

Run this with the Bash tool, exactly as written, and nothing else:

```sh
familiar $ARGUMENTS
```

With no argument it means `on`. It must go through the Bash tool, not a script of your own:
it identifies this session from `CLAUDE_CODE_SESSION_ID` and `CLAUDE_PID`, which only the
Bash tool's shell has.

Then reply with its last line of output and nothing more. If it failed, quote the error and
the log file it names; do not try to fix it unless the user asks.
