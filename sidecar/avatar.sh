#!/bin/sh
# Attach this Claude Code session to the avatar, starting the server if needed:
#   sidecar/avatar.sh [on] [server flags...]    e.g. on -capture /tmp/hooks.jsonl
#   sidecar/avatar.sh off
# Run it through Claude's Bash tool: it needs CLAUDE_CODE_SESSION_ID and CLAUDE_PID,
# which only a Claude Code session sets. Server flags apply only when this starts it.
# `on` also opens the floating window (panel.swift) if it isn't open; running `on`
# again reopens a closed one.
set -eu

port=${CLAUDE_SIDECAR_PORT:-7777}
base=http://127.0.0.1:$port
here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
cache=${XDG_CACHE_HOME:-$HOME/.cache}/claude-sidecar
sid=${CLAUDE_CODE_SESSION_ID:?not inside a Claude Code session}

cmd=${1:-on}
[ $# -gt 0 ] && shift
case $cmd in
off)
  curl -s -o /dev/null --max-time 1 -X POST --url-query "session=$sid" "$base/detach" || true
  echo "avatar: detached this session"
  exit 0 ;;
on) ;;
*) echo "usage: avatar.sh [on [server flags...]|off]" >&2; exit 2 ;;
esac

if ! curl -s -o /dev/null --max-time 0.5 "$base/manifest"; then
  mkdir -p "$cache"
  # Dev mode: rebuild every start. Go's build cache makes an unchanged build instant.
  (cd "$here" && go build -o "$cache/sidecar" .)
  cd "$root"
  nohup "$cache/sidecar" -addr "127.0.0.1:$port" "$@" >>"$cache/sidecar.log" 2>&1 </dev/null &
  i=0
  until curl -s -o /dev/null --max-time 0.5 "$base/manifest"; do
    i=$((i + 1))
    [ $i -ge 20 ] && { echo "avatar: server did not start; see $cache/sidecar.log" >&2; exit 1; }
    sleep 0.25
  done
fi

curl -s -f -o /dev/null --max-time 1 -X POST \
  --url-query "session=$sid" --url-query "pid=${CLAUDE_PID:-0}" "$base/attach"
echo "avatar: attached this session — $base/"

# The floating window. CLAUDE_SIDECAR_PANEL=0 skips it (browser or iPad only).
[ "${CLAUDE_SIDECAR_PANEL:-1}" = 0 ] && exit 0
panel=$cache/panel
if [ ! -x "$panel" ] || [ "$here/panel.swift" -nt "$panel" ]; then
  swiftc -O -swift-version 5 "$here/panel.swift" -o "$panel"
fi
if ! pgrep -qf "^$panel " ; then
  server_pid=$(lsof -tiTCP:"$port" -sTCP:LISTEN | head -1)
  nohup "$panel" "$base/" "$server_pid" >>"$cache/panel.log" 2>&1 </dev/null &
fi
