# The web board (squad/board-web.sh). Sourced by tests/test.sh. Uses KIT, TMP, check. Stubs
# node, npx, systemctl and tailscale: no network, no systemd. The build itself is not run here.
# `squad board-web` (the Go port, #59) is tested in internal/cli/boardweb_test.go: install,
# refresh, status, remove, ports apart, a failed build, Node.js, the tailnet address and the
# server's tailnet-only, read-only gate. What stays here runs board-web.sh's own code
# (SQUAD_BOARD_WEB_SHELL=1, set by tests/test.sh): the tailnet-only rule of its service.

echo "Web board"
BW="$TMP/bw"; mkdir -p "$BW/bin" "$BW/home"
printf '#!/usr/bin/env bash\ncase "$*" in *process.versions*) echo 24 ;; esac\n' > "$BW/bin/node"
cat > "$BW/bin/npx" <<'STUB'
#!/usr/bin/env bash
for a in "$@"; do case "$a" in --outfile=*) f="${a#--outfile=}"; mkdir -p "$(dirname "$f")"; echo "// built" > "$f" ;; esac; done
STUB
printf '#!/usr/bin/env bash\nexit 0\n' > "$BW/bin/systemctl"
printf '#!/usr/bin/env bash\necho 100.101.102.103\n' > "$BW/bin/tailscale"
chmod +x "$BW/bin/"*
mkdir -p "$BW/home/.squad"; printf 'repo: acme/shop\n' > "$BW/home/.squad/project.yaml"
bw() { (unset XDG_CONFIG_HOME; export HOME="$BW/home" XDG_RUNTIME_DIR="$BW/run"; PATH="$BW/bin:$PATH" bash "$KIT/squad/board-web.sh" "$@"); }

U="$BW/home/.config/systemd/user/squad-board-web.service"
check "the service serves the squad's repo on the Tailscale IP only" "SQUAD_HOME='$BW/home/.squad' bw install > /dev/null && grep -qx 'Environment=BOARD_REPO=acme/shop' '$U' && grep -qx 'Environment=BOARD_HOST=100.101.102.103' '$U' && grep -qx 'Environment=BOARD_PORT=8787' '$U'"
check "apply.sh refreshes it on every sync" "grep -q 'board-web.sh\" refresh' '$KIT/squad/apply.sh'"
