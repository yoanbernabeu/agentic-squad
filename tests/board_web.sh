# The web board (squad/board-web.sh): install, refresh on sync, ports apart, remove.
# Sourced by tests/test.sh. Uses KIT, TMP, check. Stubs node, npx, systemctl and tailscale: no
# network, no systemd. The build itself (esbuild) is not run here.

echo "Web board"
BW="$TMP/bw"; mkdir -p "$BW/bin" "$BW/home"
cat > "$BW/bin/node" <<'STUB'
#!/usr/bin/env bash
case "$*" in *process.versions*) echo "${BW_NODE:-24}" ;; --version) echo "v${BW_NODE:-24}.0.0" ;; esac
STUB
cat > "$BW/bin/npx" <<'STUB'
#!/usr/bin/env bash
[ -n "${BW_BUILD_FAIL:-}" ] && exit 1
for a in "$@"; do case "$a" in --outfile=*) f="${a#--outfile=}"; mkdir -p "$(dirname "$f")"; echo "// built" > "$f" ;; esac; done
STUB
cat > "$BW/bin/systemctl" <<'STUB'
#!/usr/bin/env bash
echo "$*" >> "$BW_LOG"; [ "$*" = "--user is-active ${@: -1}" ] && echo active; exit 0
STUB
printf '#!/usr/bin/env bash\necho 100.101.102.103\n' > "$BW/bin/tailscale"
chmod +x "$BW/bin/"*
export BW_LOG="$BW/systemctl.log"
bw_squad() { # <home> [prefix]
  mkdir -p "$1"; printf 'repo: acme/shop\n%s' "${2:+bot_prefix: $2
}" > "$1/project.yaml"
}
bw() { (unset XDG_CONFIG_HOME; export HOME="$BW/home" XDG_RUNTIME_DIR="$BW/run"; PATH="$BW/bin:$PATH" bash "$KIT/squad/board-web.sh" "$@"); }
bw_squad "$BW/home/.squad"
bw_squad "$BW/home/.squad-ld" ld

check "refresh does nothing while it is not installed" "SQUAD_HOME='$BW/home/.squad' bw refresh && [ ! -e '$BW/home/.squad/board-web' ] && [ ! -s '$BW_LOG' ]"
check "status says how to install it" "SQUAD_HOME='$BW/home/.squad' bw status | grep -q 'Not installed'"
check "install builds it and prints its tailnet address" "SQUAD_HOME='$BW/home/.squad' bw install | grep -q 'http://100.101.102.103:8787/board/'"
U="$BW/home/.config/systemd/user/squad-board-web.service"
check "the service serves the squad's repo on the Tailscale IP only" "grep -q 'BOARD_REPO=acme/shop' '$U' && grep -q 'BOARD_HOST=100.101.102.103' '$U' && grep -q 'BOARD_PORT=8787' '$U' && grep -q 'BOARD_ROOT=$BW/home/.squad/board-web' '$U'"
check "the page, its style and the bots' faces are in place" "[ -f '$BW/home/.squad/board-web/server.mjs' ] && [ -f '$BW/home/.squad/board-web/board/client.js' ] && [ -f '$BW/home/.squad/board-web/board/index.html' ] && [ -f '$BW/home/.squad/board-web/board/panel.css' ] && [ -f '$BW/home/.squad/board-web/assets/bots/po.png' ]"
check "the service is enabled and restarted" "grep -q -- '--user enable squad-board-web' '$BW_LOG' && grep -q -- '--user restart squad-board-web' '$BW_LOG'"
check "another squad's board gets the next port and its own service" "SQUAD_HOME='$BW/home/.squad-ld' bw install | grep -q ':8788/board/' && [ -f '$BW/home/.config/systemd/user/squad-board-web-ld.service' ]"
check "a sync keeps its address" "SQUAD_HOME='$BW/home/.squad' BOARD_PORT=9999 BOARD_HOST=1.2.3.4 bw refresh | grep -q 'http://100.101.102.103:8787/board/'"
check "a failed build leaves the board in place" "! SQUAD_HOME='$BW/home/.squad' BW_BUILD_FAIL=1 bw refresh && [ -f '$BW/home/.squad/board-web/server.mjs' ] && [ ! -e '$BW/home/.squad/board-web.new' ]"
check "it refuses an old Node.js" "! SQUAD_HOME='$BW/home/.squad' BW_NODE=16 bw refresh"
check "apply.sh refreshes it on every sync" "grep -q 'board-web.sh\" refresh' '$KIT/squad/apply.sh'"
check "remove stops it and deletes it" "SQUAD_HOME='$BW/home/.squad-ld' bw remove && [ ! -e '$BW/home/.squad-ld/board-web' ] && [ ! -e '$BW/home/.config/systemd/user/squad-board-web-ld.service' ] && grep -q -- '--user disable --now squad-board-web-ld' '$BW_LOG'"
check "the server answers the tailnet only" "grep -q 'fromTailnet(req.socket.remoteAddress)' '$KIT/orca-board/web/server.ts' && grep -q '100\\\\.(\\\\d+)' '$KIT/orca-board/web/tailnet.ts'"
mkdir -p "$BW/ld" "$BW/rendered/board-web"; cp -R "$KIT/examples/la-douloureuse/.factory" "$BW/ld/"
echo 8790 > "$BW/rendered/board-web/port"
check "a new render of the squad keeps its web board" "python3 '$KIT/squad/render.py' --project '$BW/ld' --out '$BW/rendered' && python3 '$KIT/squad/render.py' --project '$BW/ld' --out '$BW/rendered' && grep -qx 8790 '$BW/rendered/board-web/port'"
