# Shared by the install hook and JSON tool. Never inherit host cache paths.
set -eu
umask 077
DIR=$(CDPATH= cd "$(dirname "$0")/.." && pwd)
RT=$DIR/.runtime
export HOME="$RT/home" USERPROFILE="$RT/home" TMPDIR="$RT/tmp" TMP="$RT/tmp" TEMP="$RT/tmp"
export XDG_CACHE_HOME="$HOME/.cache" XDG_CONFIG_HOME="$HOME/.config" XDG_DATA_HOME="$HOME/.local/share"
export XDG_RUNTIME_DIR="$RT/sock" AGENT_BROWSER_SOCKET_DIR="$RT/sock"
export npm_config_cache="$RT/npm-cache" NPM_CONFIG_CACHE="$RT/npm-cache"
export NODE_COMPILE_CACHE="$RT/node-cache"
unset AGENT_BROWSER_HOME AGENT_BROWSER_STATE_DIR AGENT_BROWSER_EXECUTABLE_PATH AGENT_BROWSER_PROFILE
if [ -x "$RT/node/bin/node" ]; then export PATH="$RT/node/bin:$PATH"; fi
