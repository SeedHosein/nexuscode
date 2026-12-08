#!/bin/sh
# nexuscode plugin tool trampoline: exec the Node implementation with the
# same argv. The core runs `<bin> --nexus-tool`; the extra flag is ignored
# by the Node side, which reads the JSON payload from stdin.
command -v node >/dev/null 2>&1 || {
    echo '{"ok":false,"error":"Node.js is required by the agent-browser plugin (install Node 20+ or run the CLI via the bash tool: npx -y agent-browser@latest ...)"}' >&2
    exit 127
}
exec node "$(dirname "$0")/browser-tool.js" "$@"
