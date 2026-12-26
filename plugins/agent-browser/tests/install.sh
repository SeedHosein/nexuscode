#!/bin/sh
# Linux amd64 integration test. Requires network and a disposable TMPDIR.
set -eu
work=$(mktemp -d "${TMPDIR:?}/ab.XXXXXX")
trap 'rm -rf "$work"' EXIT
export HOME="$work/home" TMPDIR="$work/tmp"
mkdir "$HOME" "$TMPDIR" "$work/plugin" "$work/tools"
cp -R "$(dirname "$0")/../bin" "$work/plugin/"
cd "$work/plugin"
for tool in dirname mkdir touch curl tar xz sha256sum uname mktemp mv rm env sh; do
    ln -s "$(command -v "$tool")" "$work/tools/$tool"
done
# No Node on PATH: a corrupt archive must fail, not defer setup.
printf '#!/bin/sh\ntouch node-v22.22.0-linux-x64.tar.xz\n' > "$work/tools/badcurl"
chmod +x "$work/tools/badcurl"
mv "$work/tools/curl" "$work/tools/realcurl"
ln -s badcurl "$work/tools/curl"
if PATH="$work/tools" sh bin/preflight.sh install; then exit 1; fi
mv "$work/tools/realcurl" "$work/tools/curl"
PATH="$work/tools" sh bin/preflight.sh install
test -x .runtime/node/bin/node
test -x .runtime/ab/node_modules/.bin/agent-browser
test -x .runtime/home/.agent-browser/browsers/chrome-*/chrome
call() { printf '{"args":{"cmd":"%s"}}\n' "$1" | sh bin/browser-tool.sh | grep '"ok":true'; }
call 'open about:blank'
call close
mv .runtime/node "$work/external"
export PATH="$work/external/bin:$PATH"
sh bin/preflight.sh remove
rm -rf .runtime
sh bin/preflight.sh install
test ! -e .runtime/node
call 'open about:blank'
call close
sh bin/preflight.sh remove
printf '#!/bin/sh\nexit 42\n' > "$work/tools/npm"
chmod +x "$work/tools/npm"
if PATH="$work/tools:$PATH" sh bin/preflight.sh install; then exit 1; fi
test ! -e .runtime/ready
if call 'open about:blank'; then exit 1; fi
test -x "$work/external/bin/node"
test -x "$work/external/bin/npm"
test -z "$(ls -A "$HOME")"
