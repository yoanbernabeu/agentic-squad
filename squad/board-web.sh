#!/usr/bin/env bash
# The squad board on the web (orca-board/web/): the board of the Orca plugin, served read-only by
# the squad's server to the tailnet only, so the owner can follow the squad from a phone.
# Run on the server, as orca, with the squad's SQUAD_HOME (as apply.sh). Optional, and idempotent.
#   board-web.sh install   build it from the kit and (re)start it; prints its address
#   board-web.sh refresh   the same, only when it is installed (apply.sh runs it on every sync)
#   board-web.sh status    says whether it is installed, and where
#   board-web.sh remove    stop it and delete it
# Needs Node.js 18 or later with npx on the server (bootstrap.sh: NODE_MAJOR), the `gh` signed in
# for the squad, Tailscale, and systemd's user services (bootstrap.sh enables lingering for orca).
#
# BOARD_PORT  the port to listen on, the first time (default: the first free one from 8787,
#             skipping the ports of the other squads' boards on this server). Kept afterwards.
# BOARD_HOST  the address to listen on (default: this server's Tailscale IPv4, `tailscale ip -4`).
#
# When <kit>/bin/squad is there and has `board-web` (the Go port, #59), this whole script is
# handed over to it: `squad board-web --kit <kit> <mode>` does the same work, with the same
# outputs, files and exit codes. The code below runs when there is no binary, when it cannot be
# started or predates `board-web`, and when SQUAD_BOARD_WEB_SHELL=1 is set.
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$KIT/bin/squad"
if [ "${SQUAD_BOARD_WEB_SHELL:-}" != 1 ] && [ -f "$BIN" ] && "$BIN" board-web --help >/dev/null 2>&1; then
  exec "$BIN" board-web --kit "$KIT" -- "$@"
fi
OUT="${SQUAD_HOME:-$HOME/.squad}"
WEB="$OUT/board-web"
UNITS="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
# `sudo -iu orca` does not set it, and systemctl --user needs it.
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
ESBUILD="esbuild@0.25.0"
mode="${1:-status}"
case "$mode" in install|refresh|status|remove) ;; *) echo "usage: board-web.sh install|refresh|status|remove" >&2; exit 1 ;; esac
[ -f "$OUT/project.yaml" ] || { echo "board-web.sh: no squad rendered in $OUT, run render.sh first" >&2; exit 1; }
profile() { python3 -c 'import sys,yaml; print(str(yaml.safe_load(open(sys.argv[1])).get(sys.argv[2]) or ""))' "$OUT/project.yaml" "$1"; }
repo="$(profile repo)"
prefix="$(profile bot_prefix)"
unit="squad-board-web${prefix:+-$prefix}"
installed() { [ -f "$WEB/port" ]; }

case "$mode" in
  status)
    if installed; then
      echo "Installed: http://$(cat "$WEB/host"):$(cat "$WEB/port")/board/ (service $unit, $(systemctl --user is-active "$unit" 2>/dev/null || echo unknown))"
    else
      echo "Not installed. Install it with: SQUAD_HOME=$OUT $KIT/squad/board-web.sh install"
    fi
    exit 0 ;;
  remove)
    systemctl --user disable --now "$unit" >/dev/null 2>&1 || true
    rm -f "$UNITS/$unit.service"
    systemctl --user daemon-reload 2>/dev/null || true
    rm -rf "$WEB"
    echo "Removed the web board of $repo."
    exit 0 ;;
  refresh)
    installed || exit 0 ;;
esac

command -v node >/dev/null && command -v npx >/dev/null \
  || { echo "board-web.sh: Node.js and npx are needed on the server (run bootstrap.sh with NODE_MAJOR=24)" >&2; exit 3; }
[ "$(node -p 'process.versions.node.split(".")[0]')" -ge 18 ] \
  || { echo "board-web.sh: Node.js 18 or later is needed, found $(node --version)" >&2; exit 3; }

# Where it listens: kept from the first install, so its address never changes on a sync.
host="$(cat "$WEB/host" 2>/dev/null || true)"
host="${host:-${BOARD_HOST:-$(tailscale ip -4 2>/dev/null | head -n1 || true)}}"
[ -n "$host" ] || { echo "board-web.sh: no Tailscale IPv4 on this server (tailscale ip -4); set BOARD_HOST" >&2; exit 3; }
port="$(cat "$WEB/port" 2>/dev/null || true)"
if [ -z "$port" ]; then
  taken=" $(cat "$HOME"/.squad*/board-web/port 2>/dev/null | tr '\n' ' ' || true) "
  port="${BOARD_PORT:-8787}"
  if [ -z "${BOARD_PORT:-}" ]; then
    while [[ "$taken" == *" $port "* ]]; do port=$((port + 1)); done
  fi
fi

# Build into a fresh folder, then swap: a failed build leaves the running board as it was.
NEW="$WEB.new"; rm -rf "$NEW"; mkdir -p "$NEW/board" "$NEW/assets"
SRC="$KIT/orca-board"
(cd "$SRC" && npx --yes "$ESBUILD" web/server.ts --bundle --platform=node --format=esm \
    --tsconfig-raw={} --outfile="$NEW/server.mjs" --log-level=warning \
  && npx --yes "$ESBUILD" web/client.ts --bundle --platform=browser --format=esm \
    --tsconfig-raw={} --outfile="$NEW/board/client.js" --log-level=warning) \
  || { rm -rf "$NEW"; echo "board-web.sh: the build failed; the board in place, if any, is unchanged" >&2; exit 4; }
cp "$SRC/web/index.html" "$SRC/web/app.webmanifest" "$SRC/src/panel.css" "$NEW/board/"
cp -R "$SRC/assets/bots" "$NEW/assets/"
printf '%s\n' "$host" > "$NEW/host"; printf '%s\n' "$port" > "$NEW/port"
rm -rf "$WEB.old"; [ -d "$WEB" ] && mv "$WEB" "$WEB.old"
mv "$NEW" "$WEB"; rm -rf "$WEB.old"

mkdir -p "$UNITS"
cat > "$UNITS/$unit.service" <<EOF
[Unit]
Description=Squad board of $repo (web, read-only, tailnet only)
After=network-online.target

[Service]
Environment=BOARD_REPO=$repo
Environment=BOARD_HOST=$host
Environment=BOARD_PORT=$port
Environment=BOARD_ROOT=$WEB
WorkingDirectory=$WEB
ExecStart=$(command -v node) $WEB/server.mjs
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
EOF
systemctl --user daemon-reload
systemctl --user enable "$unit" >/dev/null 2>&1
systemctl --user restart "$unit"
echo "🌐 web board of $repo: http://$host:$port/board/ (tailnet only, service $unit)"
