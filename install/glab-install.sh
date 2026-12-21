#!/usr/bin/env bash
# Install glab, GitLab's CLI, on the squad's server: run as root, only for a GitLab project, after
# bootstrap.sh (which stays GitHub's install and never fetches glab). Safe to run again.
# Usage: sudo bash glab-install.sh   (with glab-login.sh next to it: it goes to the orca user's home)
#
# glab is pinned: GLAB_VERSION and the sha256 of its two Linux archives, taken from the release's
# checksums.txt (https://gitlab.com/gitlab-org/cli/-/releases) and checked against a download.
# A wrong pin stops the install (checksum mismatch) rather than run an unchecked binary.
set -euo pipefail

GLAB_VERSION="1.140.0"
GLAB_SHA256_AMD64="122d79b077a23cebe169e9fc529b2fb94dcb7591babf9dfd6ece0ef32ef12b3c"
GLAB_SHA256_ARM64="1ba946e3599f9a32ffde4726c11aa9a24e7640ae80c6933a03e754e5600767b5"
GLAB_BIN="/usr/local/bin/glab"
GLAB_STAMP="/usr/local/share/agentic-squad/glab.version"
ORCA_USER="orca"

[ "$(id -u)" -eq 0 ] || { echo "Run me as root." >&2; exit 1; }
here="$(cd "$(dirname "$0")" && pwd)"

# Download the archive of this machine's architecture, check its sha256 before extracting, then
# install only bin/glab and write the stamp "<version> <archive sha256>". Nothing is installed
# when a step fails; an earlier glab stays as it was.
install_glab() {
  local arch sha tmp
  case "$(uname -m)" in
    x86_64)  arch=amd64; sha="$GLAB_SHA256_AMD64" ;;
    aarch64) arch=arm64; sha="$GLAB_SHA256_ARM64" ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; return 1 ;;
  esac
  if [ -f "$GLAB_BIN" ] && [ -f "$GLAB_STAMP" ] && [ "$(cat "$GLAB_STAMP")" = "$GLAB_VERSION $sha" ]; then
    return 0
  fi
  printf '\n==> glab v%s\n' "$GLAB_VERSION"
  tmp="$(mktemp -d)"
  if ! curl -fsSL -o "$tmp/glab.tar.gz" "https://gitlab.com/gitlab-org/cli/-/releases/v$GLAB_VERSION/downloads/glab_${GLAB_VERSION}_linux_$arch.tar.gz"; then
    rm -rf "$tmp"; echo "glab v$GLAB_VERSION: download failed" >&2; return 1
  fi
  if [ "$(sha256sum "$tmp/glab.tar.gz" | cut -d' ' -f1)" != "$sha" ]; then
    rm -rf "$tmp"; echo "glab v$GLAB_VERSION: checksum mismatch" >&2; return 1
  fi
  mkdir "$tmp/x"
  if ! tar -xzf "$tmp/glab.tar.gz" -C "$tmp/x" bin/glab 2>/dev/null || [ ! -f "$tmp/x/bin/glab" ]; then
    rm -rf "$tmp"; echo "glab v$GLAB_VERSION: no bin/glab in the archive" >&2; return 1
  fi
  mkdir -p "$(dirname "$GLAB_STAMP")"
  install -m 0755 "$tmp/x/bin/glab" "$GLAB_BIN"
  printf '%s %s\n' "$GLAB_VERSION" "$sha" > "$GLAB_STAMP"
  rm -rf "$tmp"
}

install_glab

# glab-login.sh, copied next to this script, goes to the orca user's home (run there as that user).
if [ -f "$here/glab-login.sh" ]; then
  install -o "$ORCA_USER" -g "$ORCA_USER" -m 0755 "$here/glab-login.sh" "/home/$ORCA_USER/glab-login.sh"
fi

cat <<EOF

✅ glab v$GLAB_VERSION installed ($GLAB_BIN).
Next, sign it in to your GitLab instance with the project's token (typed, never shown):
  sudo -iu $ORCA_USER bash ~/glab-login.sh <group/project> <url>
EOF
