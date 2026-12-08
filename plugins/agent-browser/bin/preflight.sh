#!/bin/sh
# agent-browser plugin lifecycle hook (install/remove).
#
# install: provisions the ISOLATED runtime inside the plugin directory —
#   vendors the agent-browser CLI under <plugin>/.runtime/ab and starts the
#   Chrome for Testing download in the background under <plugin>/.runtime/home.
#   Hooks are non-fatal, so the plugin still installs offline; the first tool
#   call then retries the setup automatically.
# remove: the nexuscode core deletes the whole plugin directory, which IS the
#   isolated runtime — CLI, browser binaries, caches and state all disappear
#   with it. Nothing was written outside .runtime while the plugin was used.
MODE="${1:-install}"

DIR="$(cd "$(dirname "$0")/.." && pwd)"
say() { echo "[agent-browser] $1"; }

if [ "$MODE" = "--remove" ] || [ "$MODE" = "remove" ]; then
    say "removed — the isolated runtime inside the plugin directory (vendored"
    say "CLI, Chrome for Testing, caches) was deleted with it; nothing remains"
    say "outside <plugin>/.runtime."
    exit 0
fi

if ! command -v node >/dev/null 2>&1; then
    say "Node.js was not found on PATH — the browser tool needs it (Node 20+)."
    say "Install Node.js; the tool will then provision everything automatically."
    exit 0
fi

say "provisioning the isolated runtime (node $(node --version 2>/dev/null || echo '?'))…"
node "$DIR/bin/browser-tool.js" --bootstrap || say "setup deferred to the first browser command (it retries automatically)."
exit 0
