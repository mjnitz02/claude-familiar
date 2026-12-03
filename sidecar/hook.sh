#!/bin/sh
# Forward one Claude Code hook's stdin JSON to the sidecar.
# Usage (in a hook command): hook.sh <HookEventName>
# When the sidecar is not running, curl gets "connection refused" at once and this
# exits 0, so the hooks cost nothing with the avatar off.
# The payload's cwd follows the shell's `cd`, so name the project from CLAUDE_PROJECT_DIR.
curl -s -o /dev/null --max-time 0.5 -H 'Content-Type: application/json' \
  --url-query "event=$1" --url-query "project=$(basename "${CLAUDE_PROJECT_DIR:-$PWD}")" \
  --data-binary @- "http://127.0.0.1:${CLAUDE_SIDECAR_PORT:-7777}/hook" || true
exit 0
