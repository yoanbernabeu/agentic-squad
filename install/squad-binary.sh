#!/usr/bin/env bash
# Fetch the `squad` binary of this kit's release into <kit>/bin/squad (run on the server, as orca).
#   squad-binary.sh [<vX.Y.Z>]   (default: the version in <kit>/.kit-version)
#
# The binary (#59) is the Go port of the forge helper: forge.py hands every call over to it when
# it is there, and runs its own Python code otherwise. render.py copies it into each squad's
# home on the next render (a sync). No Go toolchain is needed: it comes, already built, from the
# GitHub Release of the kit's version, the archive for this server's OS and architecture
# (squad_<vX.Y.Z>_<linux|darwin>_<amd64|arm64>.tar.gz), checked against the release's SHA256SUMS.
#
# Exit 0: installed, already there, or no binary to install (a kit with no release version, a
#         release without binaries, an older one, an unsupported platform, the download failing):
#         then the kit keeps working on Python, and a binary of another version is removed.
# Exit 1: the archive does not match SHA256SUMS, or a usage error: nothing is installed.
#
# KIT_SOURCE       the kit's GitHub repo (default yoanbernabeu/agentic-squad)
# SQUAD_BIN_FROM   a folder holding the release's files, instead of downloading them (tests)
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="${KIT_SOURCE:-yoanbernabeu/agentic-squad}"
BIN="$KIT/bin/squad"
say() { echo "squad-binary.sh: $*"; }

version="${1:-$(cat "$KIT/.kit-version" 2>/dev/null || true)}"
version="$(printf '%s' "$version" | tr -d '[:space:]')"

# Without a binary for this version, one of another version must not stay: forge.py would use it.
no_binary() {
  say "$1: the forge helper stays on Python."
  if [ -e "$BIN" ] && [ "$("$BIN" version 2>/dev/null || true)" != "$version" ]; then
    rm -f "$BIN"; say "removed $BIN, built for another version."
  fi
  exit 0
}

[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || no_binary "no release version for this kit (${version:-none})"
if [ -x "$BIN" ] && [ "$("$BIN" version 2>/dev/null || true)" = "$version" ]; then
  say "squad $version already installed in $BIN."; exit 0
fi

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) no_binary "no squad binary for $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) no_binary "no squad binary for $(uname -m)" ;;
esac
archive="squad_${version}_${os}_${arch}.tar.gz"

TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
# fetch NAME: the release file NAME into $TMP/NAME. 0 fetched, 2 not in the release, 1 failed.
fetch() {
  if [ -n "${SQUAD_BIN_FROM:-}" ]; then
    [ -f "$SQUAD_BIN_FROM/$1" ] || return 2
    cp "$SQUAD_BIN_FROM/$1" "$TMP/$1"; return 0
  fi
  local code
  code=$(curl -sSL --retry 2 -o "$TMP/$1" -w '%{http_code}' \
    "https://github.com/$SRC/releases/download/$version/$1" 2>/dev/null) || return 1
  case "$code" in 200) return 0 ;; 404) return 2 ;; *) return 1 ;; esac
}
sha256() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

rc=0; fetch SHA256SUMS || rc=$?
case "$rc" in
  0) ;;
  2) no_binary "the release $version has no squad binary (SHA256SUMS)" ;;
  *) no_binary "could not download SHA256SUMS of $SRC $version" ;;
esac
want="$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$TMP/SHA256SUMS")"
[ -n "$want" ] || no_binary "the release $version has no squad binary for $os/$arch"
rc=0; fetch "$archive" || rc=$?
[ "$rc" = 0 ] || no_binary "could not download $archive"
got="$(sha256 "$TMP/$archive")"
if [ "$got" != "$want" ]; then
  echo "squad-binary.sh: $archive does not match SHA256SUMS (sha256 $got, expected $want): refused, nothing installed." >&2
  exit 1
fi

mkdir "$TMP/x"
tar -xzf "$TMP/$archive" -C "$TMP/x" squad 2>/dev/null || no_binary "$archive holds no squad binary"
[ "$("$TMP/x/squad" version 2>/dev/null || true)" = "$version" ] \
  || no_binary "the squad binary of $archive does not run here, or is not $version"
mkdir -p "$KIT/bin"
install -m 0755 "$TMP/x/squad" "$BIN.new"
mv -f "$BIN.new" "$BIN"
say "installed squad $version ($os/$arch) in $BIN. It reaches each squad's home on its next sync."
