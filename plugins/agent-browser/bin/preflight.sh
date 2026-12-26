#!/bin/sh
set -eu
# Core removes the plugin directory. Never uninstall host packages.
case ${1:-install} in remove|--remove) exit 0 ;; esac
. "$(dirname "$0")/runtime.sh"
mkdir -p "$HOME" "$TMPDIR" "$RT/ab" "$RT/sock"
cd "$RT"
rm -f ready

if ! node -e 'process.exit(+process.versions.node.split(".")[0] >= 22 ? 0 : 1)' 2>/dev/null || ! command -v npm >/dev/null; then
    if [ "$(uname -s)-$(uname -m)" != Linux-x86_64 ]; then
        echo 'agent-browser requires Node.js 22+ and npm on this platform' >&2
        exit 1
    fi
    archive=node-v22.22.0-linux-x64.tar.xz
    sha=9aa8e9d2298ab68c600bd6fb86a6c13bce11a4eca1ba9b39d79fa021755d7c37
    stage=$(mktemp -d "$TMPDIR/node.XXXXXX")
    trap 'rm -rf "$stage"' EXIT
    (
        cd "$stage"
        curl -qfsSL --proto '=https' --max-time 180 "https://nodejs.org/dist/v22.22.0/$archive" -o "$archive"
        printf '%s  %s\n' "$sha" "$archive" | sha256sum -c -
        tar -xJf "$archive"
    )
    mv "$stage/node-v22.22.0-linux-x64" "$RT/node"
    export PATH="$RT/node/bin:$PATH"
fi

npm install --global=false --prefix "$RT/ab" --cache "$RT/npm-cache" --no-fund --no-audit --no-update-notifier agent-browser@0.45.1
cli="$RT/ab/node_modules/.bin/agent-browser"
"$cli" install
# Verify a real local executable, not just a partially downloaded directory.
for chrome in "$HOME"/.agent-browser/browsers/chrome-*/chrome \
              "$HOME"/.agent-browser/browsers/chrome-*/chrome.exe \
              "$HOME"/.agent-browser/browsers/chrome-*/*.app/Contents/MacOS/'Google Chrome for Testing'; do
    if [ -x "$chrome" ]; then
        "$chrome" --version
        printf '%s\n' "${chrome#"$RT/"}" > ready
        exit 0
    fi
done
echo 'agent-browser: Chrome executable missing after install' >&2
exit 1
