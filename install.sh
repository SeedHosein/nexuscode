#!/bin/sh
# nexuscode installer (Linux / macOS / FreeBSD / OpenBSD)
#
# Checks prerequisites, downloads the latest release binary for your
# platform from GitHub Releases, verifies its SHA-256 checksum and installs
# it into a directory on your PATH.
#
# Usage:
#   sh install.sh                     install the latest release
#   sh install.sh --version v1.6.0    pin a release tag
#   sh install.sh --dir /usr/local/bin
#   sh install.sh --yes               allow updating an existing install without a prompt
#   sh install.sh --force             reinstall even when the same version is installed
#
# If a previous nexuscode is found, its version is reported and an update
# happens only after you confirm (works with any old release, 1.6 included).
#
# Environment overrides:
#   NEXUSCODE_VERSION       release tag to install (default: latest)
#   NEXUSCODE_INSTALL_DIR   install directory        (default: ~/.local/bin)
#   NEXUSCODE_REPO          GitHub slug              (default: SeedHosein/nexuscode)
#   NEXUSCODE_ASSET         override the asset name entirely (advanced)
#   NEXUSCODE_ASSUME_YES    1 = allow updating without the confirmation prompt
#   NEXUSCODE_FORCE         1 = reinstall even when the same version is installed
set -eu

REPO="${NEXUSCODE_REPO:-SeedHosein/nexuscode}"
INSTALL_DIR="${NEXUSCODE_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${NEXUSCODE_VERSION:-}"
ASSET_OVERRIDE="${NEXUSCODE_ASSET:-}"
ASSUME_YES="${NEXUSCODE_ASSUME_YES:-}"
FORCE="${NEXUSCODE_FORCE:-}"

# --- output helpers (plain when not a tty or NO_COLOR) -------------------
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  C_OK="\033[1;32m"; C_ERR="\033[1;31m"; C_WARN="\033[1;33m"; C_0="\033[0m"
else
  C_OK=""; C_ERR=""; C_WARN=""; C_0=""
fi
info() { printf "${C_OK}==>${C_0} %s\n" "$1"; }
warn() { printf "${C_WARN}warning:${C_0} %s\n" "$1" >&2; }
fail() { printf "${C_ERR}error:${C_0} %s\n" "$1" >&2; exit 1; }

# --- arguments ------------------------------------------------------------
while [ $# -gt 0 ]; do
  case "$1" in
    --version) [ $# -ge 2 ] || fail "--version needs a value (e.g. --version v1.6.0)"; VERSION="$2"; shift 2 ;;
    --dir)     [ $# -ge 2 ] || fail "--dir needs a value (e.g. --dir /usr/local/bin)";  INSTALL_DIR="$2"; shift 2 ;;
    --yes|-y)  ASSUME_YES=1; shift ;;
    --force)   FORCE=1; shift ;;
    --help|-h) sed -n '2,24p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) fail "unknown argument '$1'. Try: sh install.sh --help" ;;
  esac
done

# --- prerequisites --------------------------------------------------------
info "checking prerequisites"
command -v uname >/dev/null 2>&1 || fail "uname not found. This installer needs a POSIX shell (sh, bash, zsh or dash)."
command -v chmod >/dev/null 2>&1 || fail "chmod not found. This installer needs coreutils."

DOWNLOADER=""
if command -v curl >/dev/null 2>&1; then
  DOWNLOADER="curl"
elif command -v wget >/dev/null 2>&1; then
  DOWNLOADER="wget"
else
  fail "curl or wget is required to download the release, and neither was found.
       Install one and re-run:
         Debian/Ubuntu:  sudo apt-get install curl
         Fedora/RHEL:    sudo dnf install curl
         Alpine:         apk add curl
         macOS:          curl ships with the system
       (or download the release manually: https://github.com/$REPO/releases)"
fi

SHA_TOOL=""
if command -v sha256sum >/dev/null 2>&1; then
  SHA_TOOL="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
  SHA_TOOL="shasum -a 256"
else
  warn "no sha256sum/shasum found — the checksum check will be skipped."
fi

# --- platform detection ----------------------------------------------------
case "$(uname -s)" in
  Linux)  GOOS="linux" ;;
  Darwin) GOOS="darwin" ;;
  FreeBSD) GOOS="freebsd" ;;
  OpenBSD) GOOS="openbsd" ;;
  *) fail "unsupported operating system '$(uname -s)'.
       This script supports linux, darwin, freebsd and openbsd.
       On Windows use install.cmd (or WSL for this script)." ;;
esac
case "$(uname -m)" in
  x86_64|amd64)   ARCHPART="amd64" ;;
  aarch64|arm64)  ARCHPART="arm64" ;;
  armv7l|armv6l)  [ "$GOOS" = "linux" ] || fail "32-bit ARM builds are only published for linux."; ARCHPART="arm7" ;;
  i386|i686)      [ "$GOOS" = "linux" ] || fail "32-bit x86 builds are only published for linux."; ARCHPART="386" ;;
  riscv64)        [ "$GOOS" = "linux" ] || fail "riscv64 builds are only published for linux."; ARCHPART="riscv64" ;;
  *) fail "unsupported CPU architecture '$(uname -m)'.
       Supported: x86_64/amd64, aarch64/arm64, armv7 (linux), i386 (linux), riscv64 (linux)." ;;
esac

# --- resolve the release version --------------------------------------------
fetchout() {
  # fetchout <url> — stream a URL to stdout
  if [ "$DOWNLOADER" = "curl" ]; then
    curl -fsSL --retry 3 "$1"
  else
    wget -qO- "$1"
  fi
}
if [ -z "$VERSION" ]; then
  info "resolving the latest release from GitHub"
  API_JSON="$(fetchout "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null || true)"
  VERSION="$(printf '%s' "$API_JSON" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
fi
if [ -z "$VERSION" ]; then
  # API rate-limited or blocked? the releases/latest redirect tells the tag too
  if [ "$DOWNLOADER" = "curl" ]; then
    LOC="$(curl -fsSI -o /dev/null -w '%{redirect_url}' "https://github.com/$REPO/releases/latest" 2>/dev/null || true)"
  else
    LOC="$(wget -S --max-redirect=0 -q -O /dev/null "https://github.com/$REPO/releases/latest" 2>&1 | sed -n 's/.*[Ll]ocation: .*\/tag\///p' | head -n 1 || true)"
  fi
  VERSION="$(printf '%s' "$LOC" | sed -n 's|.*/tag/||p' | head -n 1)"
fi
if [ -z "$VERSION" ]; then
  fail "could not resolve the latest release from https://api.github.com/repos/$REPO/releases/latest
       Possible causes: no network/proxy blocks GitHub, or the API rate limit was hit.
       Fix: pin a version explicitly:
         sh install.sh --version v1.6.0
         (or: NEXUSCODE_VERSION=v1.6.0 sh install.sh)"
fi

# --- existing installation check (confirm before updating) -----------------
# Works with any previously installed release — 1.6 included: the version is
# read from the binary's own `version` output, so old builds that lack any
# newer plumbing still report their version and can be updated safely.
vercmp() {
  # vercmp A B -> exit 0 equal, 1 A<B, 2 A>B  (numeric dot components)
  awk 'BEGIN {
    na = split(ARGV[1], a, "."); nb = split(ARGV[2], b, ".")
    for (i = 1; i <= (na > nb ? na : nb); i++) {
      x = a[i] + 0; y = b[i] + 0
      if (x < y) exit 1
      if (x > y) exit 2
    }
    exit 0
  }' "$1" "$2"
}

EXISTING_BIN=""
if [ -x "$INSTALL_DIR/nexuscode" ]; then
  EXISTING_BIN="$INSTALL_DIR/nexuscode"
elif command -v nexuscode >/dev/null 2>&1; then
  EXISTING_BIN="$(command -v nexuscode)"
fi

WAS_UPDATE=""
if [ -n "$EXISTING_BIN" ]; then
  INSTALLED="$("$EXISTING_BIN" version 2>/dev/null | head -n 1 | sed -n 's/.*nexuscode \([0-9][0-9.]*\).*/\1/p' || true)"
  [ -n "$INSTALLED" ] || INSTALLED="unknown"
  TARGET="${VERSION#v}"
  printf "${C_OK}==>${C_0} existing install found: nexuscode %s (%s)\n" "$INSTALLED" "$EXISTING_BIN"
  if [ "$INSTALLED" != "unknown" ]; then
    CMP=0
    vercmp "$INSTALLED" "$TARGET" || CMP=$?  # vercmp's verdict travels via exit code
  else
    CMP=1
  fi
  if [ "$CMP" -eq 0 ] && [ -z "$FORCE" ]; then
    info "nexuscode $INSTALLED is already installed — up to date, nothing to do"
    info "(to reinstall anyway: sh install.sh --force, or update in place: nexuscode update)"
    exit 0
  fi
  if [ "$CMP" -eq 2 ] && [ -z "$FORCE" ]; then
    warn "installed nexuscode $INSTALLED is NEWER than the requested release $TARGET — leaving it untouched"
    info "(to downgrade anyway: sh install.sh --force)"
    exit 0
  fi
  if [ -n "$ASSUME_YES" ]; then
    printf "${C_OK}==>${C_0} updating nexuscode %s -> %s (assumed yes)\n" "$INSTALLED" "$TARGET"
  elif [ -t 0 ]; then
    printf "update nexuscode %s -> %s? [y/N] " "$INSTALLED" "$TARGET"
    read -r ANSWER
    case "$ANSWER" in y|Y|yes|YES|Yes) ;; *) info "update skipped — nexuscode $INSTALLED stays installed"; exit 0 ;; esac
  elif [ -r /dev/tty ] && { printf "update nexuscode %s -> %s? [y/N] " "$INSTALLED" "$TARGET" >&2 && read -r ANSWER < /dev/tty; }; then
    case "$ANSWER" in y|Y|yes|YES|Yes) ;; *) info "update skipped — nexuscode $INSTALLED stays installed"; exit 0 ;; esac
  else
    warn "nexuscode $INSTALLED is installed; to update from a non-interactive shell pass --yes (or NEXUSCODE_ASSUME_YES=1)"
    info "update skipped — nexuscode $INSTALLED stays installed"
    exit 0
  fi
  WAS_UPDATE=1
fi

# --- download ----------------------------------------------------------------
if [ -n "$ASSET_OVERRIDE" ]; then
  ASSET="$ASSET_OVERRIDE"
else
  ASSET="nexuscode-$VERSION-$GOOS-$ARCHPART"
fi
URL="https://github.com/$REPO/releases/download/$VERSION/$ASSET"
TMP="$(mktemp -d 2>/dev/null)" || fail "mktemp is unavailable — install manually from https://github.com/$REPO/releases"
trap 'rm -rf "$TMP"' EXIT INT TERM

info "downloading $ASSET"
fetch() {
  # fetch <url> <dest>
  if [ "$DOWNLOADER" = "curl" ]; then
    curl -fsSL --retry 3 -o "$2" "$1"
  else
    wget -q -O "$2" "$1"
  fi
}
fetch "$URL" "$TMP/nexuscode" || fail "download failed: $URL
       Does this release exist? See https://github.com/$REPO/releases
       (on macOS also check that the tag has a darwin-$ARCHPART asset)"

SUMS_URL="https://github.com/$REPO/releases/download/$VERSION/SHA256SUMS"
if fetch "$SUMS_URL" "$TMP/SHA256SUMS" 2>/dev/null; then
  if [ -n "$SHA_TOOL" ]; then
    EXPECTED="$(while read -r hash name; do if [ "$name" = "$ASSET" ]; then printf '%s' "$hash"; break; fi; done < "$TMP/SHA256SUMS" || true)"
    ACTUAL="$($SHA_TOOL < "$TMP/nexuscode" | while read -r hash _rest; do printf '%s' "$hash"; break; done)"
    if [ "$EXPECTED" != "$ACTUAL" ]; then
      fail "SHA-256 checksum mismatch for $ASSET
       expected: $EXPECTED
       actual:   $ACTUAL
       The download is corrupted or tampered with — aborting."
    fi
    info "checksum verified ($ACTUAL)"
  else
    warn "skipping checksum verification (no sha256 tool)"
  fi
else
  warn "could not download SHA256SUMS — skipping checksum verification"
fi

# --- install -------------------------------------------------------------------
chmod +x "$TMP/nexuscode"
if ! mkdir -p "$INSTALL_DIR" 2>/dev/null; then
  fail "cannot create the install directory $INSTALL_DIR
       Check permissions, or choose another location:
         sh install.sh --dir /usr/local/bin
         (or: NEXUSCODE_INSTALL_DIR=~/bin sh install.sh)"
fi
if ! mv "$TMP/nexuscode" "$INSTALL_DIR/nexuscode" 2>/dev/null; then
  fail "cannot write to $INSTALL_DIR
       Check permissions (sudo is never recommended), or choose another location:
         sh install.sh --dir \$HOME/bin"
fi

# --- verify the binary actually runs on this machine ---------------------------
if ! "$INSTALL_DIR/nexuscode" version >/dev/null 2>&1; then
  fail "$INSTALL_DIR/nexuscode does not run on this machine.
       The asset may not match your CPU — try the matching one explicitly:
         NEXUSCODE_ASSET=nexuscode-$VERSION-$GOOS-<arch> sh install.sh
       All assets: https://github.com/$REPO/releases/tag/$VERSION"
fi

# --- after an update: refresh installed UI surfaces and hub plugins -------------
# The web/GUI dashboards are assets embedded in the binary, so a binary update
# should re-write them; origin-registered hub plugins get the same treatment.
if [ -n "$WAS_UPDATE" ]; then
  UIS=""
  ST="$("$INSTALL_DIR/nexuscode" ui status 2>/dev/null || true)"
  if printf '%s\n' "$ST" | grep -qE '^  web[[:space:]]+installed'; then UIS="$UIS web"; fi
  if printf '%s\n' "$ST" | grep -qE '^  gui[[:space:]]+installed'; then UIS="$UIS gui"; fi
  for k in $UIS; do
    if "$INSTALL_DIR/nexuscode" installui "$k" >/dev/null 2>&1; then
      info "refreshed the installed $k UI assets for the new version"
    fi
  done
  OUT="$("$INSTALL_DIR/nexuscode" plugin outdated 2>/dev/null || true)"
  if [ -n "$OUT" ] && ! printf '%s\n' "$OUT" | grep -q 'all plugins up to date'; then
    if "$INSTALL_DIR/nexuscode" plugin update >/dev/null 2>&1; then
      info "updated outdated hub plugins"
    fi
  fi
fi

# --- PATH check -----------------------------------------------------------------
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    warn "$INSTALL_DIR is not on your PATH.
        Add it, then open a new shell:
          echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> ~/.bashrc   # bash
          echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> ~/.zshrc   # zsh" >&2
    ;;
esac

BUILT="$("$INSTALL_DIR/nexuscode" version | head -n 1)"
printf "${C_OK}installed:${C_0} %s -> %s\n" "$BUILT" "$INSTALL_DIR/nexuscode"
info "next steps:"
printf "    %s                      interactive TUI (built-in default)\n" "nexuscode"
printf "    %s tui --fullscreen     fullscreen TUI (built-in default)\n" "nexuscode"
printf "    %s installui web        enable the web UI   (then: nexuscode web)\n" "nexuscode"
printf "    %s installui gui        enable the GUI      (then: nexuscode gui)\n" "nexuscode"
