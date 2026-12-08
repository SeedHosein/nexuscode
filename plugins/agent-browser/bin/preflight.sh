#!/bin/sh
# agent-browser plugin preflight (install/remove lifecycle hook).
# Purely informational: hooks are non-fatal, so the plugin still installs on
# machines where the browser layer gets set up later.
MODE="${1:-install}"

if [ "$MODE" = "--remove" ] || [ "$MODE" = "remove" ]; then
    echo "agent-browser plugin removed. The plugin directory left no trace;"
    echo "the CLI's own state (browser binaries, sessions) lives in ~/.agent-browser"
    echo "and ~/.cache/agent-browser if present — delete those manually if unwanted."
    exit 0
fi

say() { echo "[agent-browser] $1"; }

if ! command -v node >/dev/null 2>&1; then
    say "Node.js was not found on PATH. The plugin tool needs it (Node 20+)."
    say "Install Node.js, or drive the CLI through the bash tool: npx -y agent-browser@latest <command>"
else
    say "node $(node --version 2>/dev/null || echo '?') found."
fi

if command -v agent-browser >/dev/null 2>&1; then
    say "agent-browser CLI found on PATH: $(command -v agent-browser)"
else
    say "agent-browser CLI not globally installed; the plugin tool falls back to npx (npm needed)."
    say "Optional: npm install -g agent-browser  (then 'agent-browser install' pre-fetches the browser)"
fi

say "First browser command downloads Chrome for Testing automatically (or run: agent-browser install)."
say "Diagnostics: agent-browser doctor   |   Guide: agent-browser skills get core"
exit 0
