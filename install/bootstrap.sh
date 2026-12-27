#!/usr/bin/env bash
# Prepare an Ubuntu 24.04 server to run Orca headless for an agentic squad.
# Idempotent: run it as many times as you like.
# Always installs a pinned, checksum-checked yq v4 (mikefarah) at /usr/local/bin/yq.
# A new server gets the latest stable Orca. Running this script again never changes an installed Orca,
# unless ORCA_VERSION asks for a newer one.
#
# Usage (as root on the server):
#   bash bootstrap.sh                                  # prints a Tailscale login link, then stops
#   bash bootstrap.sh                                  # run again once the server joined your tailnet
#   TS_AUTHKEY=tskey-... bash bootstrap.sh             # or join the tailnet without the link
#
# Options (environment variables):
#   SQUAD_MODEL   default model for every agent        (default: claude-opus-5-6)
#   NODE_MAJOR    install this Node.js major version   (default: none)
#   EXTRA_APT     extra apt packages for your stack    (default: none)
#   TS_HOSTNAME   the server's name in your tailnet    (default: agentic-squad)
#   ORCA_VERSION  ORCA_VERSION=x.y.z installs exactly that Orca version, and refuses one older than the
#                 installed Orca                       (default: none)
set -euo pipefail

YQ_VERSION="4.55.1"
YQ_SHA256_AMD64="6e92be74575f4a03255b0aff9f7fcba37071a26c955387d4f62ca21ed4e190e9"
YQ_SHA256_ARM64="69d0349df0e6b6bcedc7261d4672c09169505fbbbce277e4a20dcec8ee7580e9"
YQ_BIN="/usr/local/bin/yq"
ORCA_USER="orca"
ORCA_PORT="6768"
ORCA_DIR="/opt/orca-server"             # owned by root: the bots run it, they cannot modify it
ORCA_UNIT="/home/$ORCA_USER/.config/systemd/user/orca-serve.service"
ORCA_LINK="/usr/local/bin/orca-ide"     # on Linux the CLI is orca-ide
SQUAD_MODEL="${SQUAD_MODEL:-claude-opus-5-6}"
NODE_MAJOR="${NODE_MAJOR:-}"
EXTRA_APT="${EXTRA_APT:-}"
TS_HOSTNAME="${TS_HOSTNAME:-agentic-squad}"

log() { printf '\n\033[1;36m==> %s\033[0m\n' "$*"; }

# yq v4 (mikefarah), pinned and checked. Apt's `yq` is kislyuk/yq, a different tool.
# Skips the download when YQ_BIN already has the pinned sha256; installs nothing on any failure.
install_yq() {
  local arch sha tmp
  case "$(uname -m)" in
    x86_64)  arch=amd64; sha="$YQ_SHA256_AMD64" ;;
    aarch64) arch=arm64; sha="$YQ_SHA256_ARM64" ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; return 1 ;;
  esac
  if [ -f "$YQ_BIN" ] && [ "$(sha256sum "$YQ_BIN" | cut -d' ' -f1)" = "$sha" ]; then
    return 0
  fi
  printf '\n==> yq v%s\n' "$YQ_VERSION"
  tmp="$(mktemp -d)"
  if ! curl -fsSL -o "$tmp/yq" "https://github.com/mikefarah/yq/releases/download/v$YQ_VERSION/yq_linux_$arch"; then
    rm -rf "$tmp"; echo "yq v$YQ_VERSION: download failed" >&2; return 1
  fi
  if [ "$(sha256sum "$tmp/yq" | cut -d' ' -f1)" != "$sha" ]; then
    rm -rf "$tmp"; echo "yq v$YQ_VERSION: checksum mismatch" >&2; return 1
  fi
  install -m 0755 "$tmp/yq" "$YQ_BIN"
  rm -rf "$tmp"
}

# --- Orca: install_orca (step 5) and serve_orca (step 8) ---
# The bots can write ORCA_UNIT and may own the command it runs. Root reads the unit as data, runs no
# orca-ide itself (only through as_orca), and checks every version before it compares or prints it.

orca_stop() {
  printf '%s\n' "$*" >&2
  exit 1
}

# No leading zero, which bash would read as octal, and no number too long for its arithmetic.
orca_is_version() {
  local n='(0|[1-9][0-9]{0,8})'
  [[ "$1" =~ ^$n\.$n\.$n$ ]]
}

# Is version $1 older than version $2?
orca_is_older() {
  local a b c x y z
  IFS=. read -r a b c <<< "$1"
  IFS=. read -r x y z <<< "$2"
  (( a != x ? a < x : b != y ? b < y : c < z ))
}

# Sets ORCA_CMD to the command the service runs or, with no service, to the one of ORCA_DIR.
orca_find() {
  local LC_ALL=C line="" path='^/[A-Za-z0-9._/+@-]+$'
  ORCA_CMD="$ORCA_DIR/bin/orca-ide"
  [ -e "$ORCA_UNIT" ] || [ -L "$ORCA_UNIT" ] || return 0
  if [ -f "$ORCA_UNIT" ]; then
    line="$(grep -E '^[[:space:]]*ExecStart[[:space:]]*=' "$ORCA_UNIT" || true)"
  fi
  read -r ORCA_CMD _ <<< "${line#*=}" || true
  if [[ "$line" == *$'\n'* ]] || ! [[ "$ORCA_CMD" =~ $path ]]; then
    orca_stop "Cannot read which Orca $ORCA_UNIT runs. Orca was not changed."
  fi
}

# Prints the version of the server that runs, which a remote update can make newer than ORCA_CMD.
# Prints nothing when no server answers.
orca_running() {
  local json version
  json="$(as_orca "'$ORCA_CMD' status --json" 2>/dev/null)" || return 0
  version="$(jq -r '.result.runtime.appVersion // empty' <<< "$json" 2>/dev/null)" || return 0
  [ -n "$version" ] || return 0
  orca_is_version "$version" || version="of unknown version"
  echo "$version"
}

# Prints the installed version: the higher of ORCA_CMD's own and the running one.
orca_installed() {
  local version running
  version="$(as_orca "'$ORCA_CMD' --version" 2>/dev/null)" || version=""
  running="$(orca_running)"
  if ! orca_is_version "$version" || { [ -n "$running" ] && ! orca_is_version "$running"; }; then
    orca_stop "Cannot read the version of $ORCA_CMD. Orca was not changed."
  fi
  if [ -n "$running" ] && orca_is_older "$version" "$running"; then version="$running"; fi
  echo "$version"
}

# What orca_download leaves behind, however it ends. Between the two renames, the old build goes back.
orca_clean() {
  rm -rf "$tmp" "$ORCA_DIR.new"
  if [ -n "$swapping" ] && [ ! -e "$ORCA_DIR" ] && ! mv "$ORCA_DIR.old" "$ORCA_DIR"; then
    echo "The old Orca is in $ORCA_DIR.old: move it back to $ORCA_DIR." >&2
  fi
}

# Installs version $1, or the latest stable release when $1 is empty, in ORCA_DIR. The new build passes
# every check in ORCA_DIR.new before the old one is touched. The body is a subshell, for its EXIT trap.
orca_download() {
  (
    version="$1"; name="Orca latest release"; release=latest; arch=""; swapping=""
    if [ -n "$version" ]; then name="Orca v$version"; release="tags/v$version"; fi
    case "$(uname -m)" in
      x86_64)  arch=x64 ;;
      aarch64) arch=arm64 ;;
      *) orca_stop "Unsupported architecture: $(uname -m)" ;;
    esac
    asset="orca-server-linux-$arch.tar.gz"
    tmp="$(mktemp -d)"
    trap orca_clean EXIT

    curl -fsSL -o "$tmp/release.json" "https://api.github.com/repos/stablyai/orca/releases/$release" \
      || orca_stop "$name: cannot read the release from GitHub (no such release, no network, or its hourly limit is reached). Orca was not changed."
    tag="$(jq -r --arg release "$release" 'select(.draft == false and ($release != "latest" or .prerelease == false)) | .tag_name' \
      "$tmp/release.json" 2>/dev/null)" || tag=""
    if ! orca_is_version "${tag#v}" || [ "$tag" != "v${version:-${tag#v}}" ]; then
      orca_stop "$name: GitHub's answer is not a valid stable release of that version. Orca was not changed."
    fi
    version="${tag#v}"; name="Orca v$version"
    digest="$(jq -r --arg asset "$asset" '.assets[] | select(.name == $asset) | .digest' "$tmp/release.json" 2>/dev/null)" || digest=""
    [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] \
      || orca_stop "$name: the release has no $asset with a sha256 digest. Orca was not changed."

    log "$name"
    curl -fsSL -o "$tmp/orca.tar.gz" "https://github.com/stablyai/orca/releases/download/v$version/$asset" \
      || orca_stop "$name: download failed. Orca was not changed."
    [ "sha256:$(sha256sum "$tmp/orca.tar.gz" | cut -d' ' -f1)" = "$digest" ] \
      || orca_stop "$name: checksum mismatch. Orca was not changed."
    rm -rf "$ORCA_DIR.new"
    install -d -m 0755 "$ORCA_DIR.new"
    tar -xzf "$tmp/orca.tar.gz" -C "$ORCA_DIR.new" --strip-components=1 --no-same-owner \
      || orca_stop "$name: the archive does not extract. Orca was not changed."
    [ "$(as_orca "'$ORCA_DIR.new/bin/orca-ide' --version" 2>/dev/null)" = "$version" ] \
      || orca_stop "$name: the build does not run, or is another version. Orca was not changed."

    if [ -e "$ORCA_DIR" ]; then
      rm -rf "$ORCA_DIR.old"
      swapping=1
      mv "$ORCA_DIR" "$ORCA_DIR.old" || orca_stop "$name: cannot rename $ORCA_DIR to $ORCA_DIR.old. Orca was not changed."
    fi
    mv "$ORCA_DIR.new" "$ORCA_DIR" || orca_stop "$name: cannot rename $ORCA_DIR.new to $ORCA_DIR. The new build is not installed."
    rm -rf "$ORCA_DIR.old"
  )
}

# Leaves an installed Orca alone, unless ORCA_VERSION is newer. Sets ORCA_CMD, the command in use.
install_orca() {
  local want="${ORCA_VERSION:-}" download="" installed used
  : "$ORCA_DIR" "$ORCA_UNIT" "$ORCA_LINK"   # one that is not set stops here, before any change
  if [ -n "$want" ] && ! orca_is_version "$want"; then
    orca_stop "ORCA_VERSION='$want' is not a version: give x.y.z, or unset ORCA_VERSION. A terminal of Orca sets its own: unset it there. Orca was not changed."
  fi
  orca_find
  used="$ORCA_CMD"
  if [ -f "$used" ] && [ -x "$used" ]; then
    if [ -n "$want" ]; then
      installed="$(orca_installed)"
      if orca_is_older "$want" "$installed"; then
        orca_stop "Orca $installed is installed and ORCA_VERSION=$want is older. Orca was not changed."
      fi
      [ "$want" = "$installed" ] || download=1
    fi
  else
    download=1
    if [ -e "$ORCA_UNIT" ]; then
      [ -n "$want" ] || orca_stop "$ORCA_UNIT runs $used, which is missing or not executable. Put it back, or give ORCA_VERSION=x.y.z, not older than the version that ran. Orca was not changed."
      echo "$used is missing or not executable: the version that ran is unknown. Installing Orca $want." >&2
    fi
  fi
  if [ -n "$download" ]; then
    orca_download "$want"
    ORCA_CMD="$ORCA_DIR/bin/orca-ide"
  fi

  # A service can run ORCA_LINK itself: never make it a link to itself, nor replace that build.
  if [ "$(realpath -ms "$used")" != "$ORCA_LINK" ] || { [ -n "$download" ] && { [ -L "$ORCA_LINK" ] || [ ! -e "$ORCA_LINK" ]; }; }; then
    ln -sfT "$ORCA_CMD" "$ORCA_LINK"
  elif [ -n "$download" ]; then
    echo "$ORCA_LINK is a file, left as it was: it still is the old Orca. The service now uses $ORCA_CMD." >&2
  fi
}

# Installs the service, then waits for the version asked for, or for any version without ORCA_VERSION.
serve_orca() {
  local want="${ORCA_VERSION:-}" running="" try
  log "Orca service on $ts_ip:$ORCA_PORT"
  as_orca "'$ORCA_CMD' serve service install --port $ORCA_PORT --bind $ts_ip --pairing-address $ts_ip --command '$ORCA_CMD'"
  for try in $(seq 1 30); do
    [ "$try" -eq 1 ] || sleep 2
    running="$(orca_running)"
    if [ -n "$running" ] && [ "$running" = "${want:-$running}" ]; then break; fi
  done
  if [ -n "$want" ] && [ "$running" != "$want" ]; then
    orca_stop "Orca ${running:-does not answer}, expected $want."
  fi
  as_orca "'$ORCA_CMD' serve service status; '$ORCA_CMD' status" || true
}

[ "$(id -u)" -eq 0 ] || { echo "Run me as root." >&2; exit 1; }
export DEBIAN_FRONTEND=noninteractive

# --- 1. System packages ------------------------------------------------------
log "System packages"
apt-get update -qq
# shellcheck disable=SC2086 # EXTRA_APT is a list of package names
apt-get install -y -qq ca-certificates curl git jq unzip gnupg build-essential $EXTRA_APT >/dev/null
install_yq

# --- 2. Node.js (only if the project needs it) -------------------------------
if [ -n "$NODE_MAJOR" ]; then
  if ! command -v node >/dev/null || [ "$(node -p 'process.versions.node.split(".")[0]')" != "$NODE_MAJOR" ]; then
    log "Node.js $NODE_MAJOR"
    curl -fsSL "https://deb.nodesource.com/setup_${NODE_MAJOR}.x" | bash - >/dev/null
    apt-get install -y -qq nodejs >/dev/null
  fi
  corepack enable >/dev/null 2>&1 || npm install -g corepack >/dev/null
fi

# --- 3. GitHub CLI -----------------------------------------------------------
if ! command -v gh >/dev/null; then
  log "GitHub CLI"
  install -d -m 0755 /etc/apt/keyrings
  curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg -o /etc/apt/keyrings/githubcli-archive-keyring.gpg
  chmod go+r /etc/apt/keyrings/githubcli-archive-keyring.gpg
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" \
    > /etc/apt/sources.list.d/github-cli.list
  apt-get update -qq && apt-get install -y -qq gh >/dev/null
fi

# --- 4. A dedicated user (Orca never runs as root) ---------------------------
if ! id "$ORCA_USER" >/dev/null 2>&1; then
  log "User $ORCA_USER"
  useradd --create-home --shell /bin/bash "$ORCA_USER"
fi
loginctl enable-linger "$ORCA_USER"   # the user service survives logouts
ORCA_UID="$(id -u "$ORCA_USER")"
as_orca() {
  sudo -iu "$ORCA_USER" env XDG_RUNTIME_DIR="/run/user/$ORCA_UID" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$ORCA_UID/bus" \
    PATH="/home/$ORCA_USER/.local/bin:/usr/local/bin:/usr/bin:/bin" bash -lc "$1"
}
for _ in $(seq 1 20); do [ -S "/run/user/$ORCA_UID/bus" ] && break; sleep 0.5; done

# --- 5. Orca server (the latest stable one, only when none is installed) ------
install_orca

# gh-login.sh, copied next to this script, goes to the orca user's home (run there as that user).
here="$(cd "$(dirname "$0")" && pwd)"
if [ -f "$here/gh-login.sh" ]; then
  install -o "$ORCA_USER" -g "$ORCA_USER" -m 0755 "$here/gh-login.sh" "/home/$ORCA_USER/gh-login.sh"
fi

# --- 6. Claude Code, for the orca user ---------------------------------------
if ! as_orca 'command -v claude' >/dev/null 2>&1; then
  log "Claude Code"
  as_orca 'curl -fsSL https://claude.ai/install.sh | bash' >/dev/null
fi
# Default model for every bot and worker, merged into settings.json (Orca writes its hooks there too).
# Plain `sudo -u ... bash -c` keeps the nested quotes intact.
sudo -u "$ORCA_USER" -H env SQUAD_MODEL="$SQUAD_MODEL" bash -c \
  'mkdir -p "$HOME/.claude"; f="$HOME/.claude/settings.json"; [ -f "$f" ] || echo "{}" > "$f"; tmp=$(mktemp) && jq --arg m "$SQUAD_MODEL" ".model = \$m" "$f" > "$tmp" && mv "$tmp" "$f"'

# --- 7. Tailscale ------------------------------------------------------------
if ! command -v tailscale >/dev/null; then
  log "Tailscale"
  curl -fsSL https://tailscale.com/install.sh | sh >/dev/null
fi
systemctl enable --now tailscaled >/dev/null 2>&1 || true
ts_ip="$(tailscale ip -4 2>/dev/null || true)"
if [ -z "$ts_ip" ]; then
  log "Joining your tailnet"
  if [ -n "${TS_AUTHKEY:-}" ]; then
    tailscale up --authkey="$TS_AUTHKEY" --hostname="$TS_HOSTNAME"
  else
    timeout 15 tailscale up --hostname="$TS_HOSTNAME" 2>&1 || true
    echo
    echo "👉 Open the link above to add this server to your tailnet, then run this script again."
    exit 0
  fi
  ts_ip="$(tailscale ip -4)"
fi
echo "Tailscale: $TS_HOSTNAME = $ts_ip"

# --- 8. Orca service (listens on the Tailscale IP only) ----------------------
serve_orca

log "Done"
cat <<MSG
Server ready on $ts_ip. Still to do, as the $ORCA_USER user (the install-squad skill walks you through it):
  - Claude account:  sudo -iu $ORCA_USER orca-ide account add --agent claude, then account select
  - GitHub token:    sudo -iu $ORCA_USER bash ~/gh-login.sh <owner/repo>
  - Pair your Orca:  sudo -iu $ORCA_USER orca-ide pair --address $ts_ip
MSG
