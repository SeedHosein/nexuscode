#!/bin/sh
set -eu
umask 077
[ "$(uname -s)-$(uname -m)" = Linux-x86_64 ] || { echo 'Requires Linux amd64' >&2; exit 1; }
mkdir .runtime
gzip -dc linux-amd64.gz > .runtime/agent-terminal
chmod 700 .runtime/agent-terminal
printf '%s\n' '{"action":"quit"}' | .runtime/agent-terminal | grep -q '"quit":true'
