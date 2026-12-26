#!/bin/sh
host_tmp=${TMPDIR:-/tmp}
. "$(dirname "$0")/runtime.sh"
if [ ! -s "$RT/ready" ] || ! read -r chrome < "$RT/ready" || [ ! -x "$RT/$chrome" ] || ! command -v node >/dev/null; then
    echo '{"ok":false,"error":"Incomplete agent-browser runtime; reinstall the plugin"}'
    exit 1
fi
# Chrome adds ~50 bytes to TMPDIR for its Unix singleton socket.
if [ "${#TMPDIR}" -gt 55 ]; then export TMPDIR="$host_tmp"; fi
export AGENT_BROWSER_EXECUTABLE_PATH="$RT/$chrome"
exec node "$DIR/bin/browser-tool.js" "$@"
