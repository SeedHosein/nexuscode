#!/bin/sh
# nexuscode web+GUI installer
#
# Downloads and runs the base installer (install.sh), then registers the
# web and GUI surfaces with `nexuscode installui web gui`.
#
# Env overrides (passed through to the base installer):
#   NEXUSCODE_VERSION, NEXUSCODE_INSTALL_DIR, NEXUSCODE_REPO,
#   NEXUSCODE_INSTALL_BASE   where install.sh is fetched from
set -eu

REPO="${NEXUSCODE_REPO:-SeedHosein/nexuscode}"
BASE="${NEXUSCODE_INSTALL_BASE:-https://raw.githubusercontent.com/$REPO/main}"
UI_KINDS="web gui"

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  C_OK="\033[1;32m"; C_ERR="\033[1;31m"; C_0="\033[0m"
else
  C_OK=""; C_ERR=""; C_0=""
fi
info() { printf "${C_OK}==>${C_0} %s\n" "$1"; }
fail() { printf "${C_ERR}error:${C_0} %s\n" "$1" >&2; exit 1; }

# prerequisite: a downloader for the base installer (install.sh re-checks
# everything else itself)
DOWNLOADER=""
if command -v curl >/dev/null 2>&1; then DOWNLOADER="curl"
elif command -v wget >/dev/null 2>&1; then DOWNLOADER="wget"
else
  fail "curl or wget is required to download the base installer and was not found.
       Install one (e.g. 'sudo apt-get install curl') and re-run,
       or run the base install manually first:
         sh install.sh && nexuscode installui $UI_KINDS"
fi

fetchout() {
  if [ "$DOWNLOADER" = "curl" ]; then curl -fsSL --retry 3 "$1"
  else wget -qO- "$1"; fi
}

TMP="$(mktemp -d 2>/dev/null)" || fail "mktemp is unavailable — run the base install manually instead."
trap 'rm -rf "$TMP"' EXIT INT TERM

info "downloading the base installer"
fetchout "$BASE/install.sh" > "$TMP/install.sh" 2>/dev/null || fail "could not download $BASE/install.sh
       Check your network, or run the base install manually first:
         sh install.sh && nexuscode installui $UI_KINDS"

info "running the base installer (prerequisite checks + binary install)"
sh "$TMP/install.sh" || fail "the base installer failed — fix the issue above and re-run."

# resolve the freshly installed binary (PATH may not be refreshed in this shell)
BIN="$(command -v nexuscode || true)"
if [ -z "$BIN" ]; then
  for cand in "${NEXUSCODE_INSTALL_DIR:-}/nexuscode" "$HOME/.local/bin/nexuscode"; do
    if [ -x "$cand" ]; then BIN="$cand"; break; fi
  done
fi
[ -n "$BIN" ] || fail "the base installer finished but the nexuscode binary was not found.
       Open a new shell (so PATH refreshes) and run:
         nexuscode installui $UI_KINDS"

for kind in $UI_KINDS; do
  info "installing the $kind UI"
  "$BIN" installui "$kind" || fail "installui $kind failed — see the message above."
done

info "done — launch:"
for kind in $UI_KINDS; do
  case "$kind" in
    web) printf "    %s web     dashboard on a local port, opens your browser\n" "nexuscode" ;;
    gui) printf "    %s gui     native app window (needs a Chromium-family browser: Chrome, Edge, Chromium, Brave or Vivaldi)\n" "nexuscode" ;;
  esac
done
printf "  remove anytime with: %s\n" "nexuscode uninstallui $UI_KINDS"
