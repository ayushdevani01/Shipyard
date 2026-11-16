#!/bin/sh
# Entrypoint: Lambda snapshots the VM after this process reports ready.
set -eu
OC="$(find /opt/shipyard/opencode/node_modules/@opencode/cli/bin -maxdepth 1 -type f -name 'opencode*' | head -n 1)"
[ -n "$OC" ] || { echo "OpenCode binary not found" >&2; exit 1; }
chmod +x "$OC" 2>/dev/null || true
export SHIPYARD_OPENCODE_BIN="$OC"
exec /opt/shipyard/bin/shipyard-daemon --work-dir /workspace
