package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// boardWorld is a server for `squad board-web`, in temp dirs only: a HOME with two squads
// (~/.squad of acme/shop, ~/.squad-ld of acme/ld), and fake node, npx, systemctl and tailscale
// that log their calls. PATH holds the fakes and a few real tools, never the real systemctl,
// node or tailscale; XDG_RUNTIME_DIR is a temp dir, so no call can reach a real systemd.
type boardWorld struct {
	t                  *testing.T
	home, kit, log     string
	stubs              string
	stdout, stderr     bytes.Buffer
	sys                *Sys
	tailscaleIPv4      string
	units, shop, ldDir string
}

func newBoardWorld(t *testing.T) *boardWorld {
	t.Helper()
	b := &boardWorld{t: t, home: t.TempDir(), kit: kitRoot(t), stubs: t.TempDir(), tailscaleIPv4: "100.101.102.103"}
	b.log = filepath.Join(t.TempDir(), "calls.log")
	tools := t.TempDir()
	for _, name := range []string{"bash", "env", "mkdir", "dirname"} {
		p, err := exec.LookPath(name)
		must(t, err)
		must(t, os.Symlink(p, filepath.Join(tools, name)))
	}
	stub := func(name, body string) {
		mustWrite(t, filepath.Join(b.stubs, name), "#!/usr/bin/env bash\necho \""+name+" $*\" >> \"$BW_LOG\"\n"+body, 0o755)
	}
	stub("node", `case "$*" in *process.versions*) echo "${BW_NODE:-24}" ;; --version) echo "v${BW_NODE:-24}.0.0" ;; esac`+"\n")
	stub("npx", `echo "npx in $PWD" >> "$BW_LOG"
[ -n "${BW_BUILD_FAIL:-}" ] && exit 1
for a in "$@"; do case "$a" in --outfile=*) f="${a#--outfile=}"; mkdir -p "$(dirname "$f")"; echo "// built" > "$f" ;; esac; done
`)
	stub("systemctl", `case "$*" in
  *is-active*) [ -n "${BW_INACTIVE:-}" ] && { echo inactive; exit 3; }; echo active ;;
  *restart*) exit "${BW_RESTART_RC:-0}" ;;
esac
[ -n "${BW_SHOW_XDG:-}" ] && echo "XDG_RUNTIME_DIR=$XDG_RUNTIME_DIR" >> "$BW_LOG"
exit 0
`)
	stub("tailscale", `[ -n "${BW_NO_TAILSCALE:-}" ] && exit 1
printf '%s\n' 100.101.102.103 fd7a:115c:a1e0::1
`)
	t.Setenv("PATH", b.stubs+":"+tools)
	t.Setenv("HOME", b.home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("BW_LOG", b.log)
	for _, k := range []string{"SQUAD_HOME", "BOARD_HOST", "BOARD_PORT", "BW_NODE", "BW_BUILD_FAIL", "BW_INACTIVE", "BW_RESTART_RC", "BW_NO_TAILSCALE", "BW_SHOW_XDG"} {
		t.Setenv(k, "")
	}
	b.shop = filepath.Join(b.home, ".squad")
	b.ldDir = filepath.Join(b.home, ".squad-ld")
	writeFile(t, filepath.Join(b.shop, "project.yaml"), "repo: acme/shop\n")
	writeFile(t, filepath.Join(b.ldDir, "project.yaml"), "repo: acme/ld\nbot_prefix: ld\n")
	b.units = filepath.Join(b.home, ".config", "systemd", "user")
	b.sys = OS(&b.stdout, &b.stderr)
	return b
}

// run is `board-web.sh ARGS` with SQUAD_HOME=home and env set: its exit code; the calls log,
// stdout and stderr start empty.
func (b *boardWorld) run(home string, env map[string]string, args ...string) int {
	b.t.Helper()
	_ = os.Remove(b.log)
	b.stdout.Reset()
	b.stderr.Reset()
	b.t.Setenv("SQUAD_HOME", home)
	for k, v := range env {
		b.t.Setenv(k, v)
	}
	defer func() {
		for k := range env {
			b.t.Setenv(k, "")
		}
	}()
	return BoardWeb(b.sys, b.kit, args)
}

func (b *boardWorld) calls() []string {
	data, _ := os.ReadFile(b.log)
	return splitLines(string(data))
}

func (b *boardWorld) unit(name string) string {
	data, err := os.ReadFile(filepath.Join(b.units, name+".service"))
	if err != nil {
		return ""
	}
	return string(data)
}

// The board is bound to this server's Tailscale IPv4 and nothing else: the service gets that
// address (never a wildcard), a server without one is refused with nothing written, and a sync
// never moves it. The server it runs answers the tailnet only, and only GET (read-only).
func TestBoardWebListensOnTheTailnetAddressOnly(t *testing.T) {
	b := newBoardWorld(t)
	if rc := b.run(b.shop, nil, "install"); rc != 0 {
		t.Fatalf("install: rc %d, stderr %q", rc, b.stderr.String())
	}
	if got, want := b.stdout.String(), "🌐 web board of acme/shop: http://100.101.102.103:8787/board/ (tailnet only, service squad-board-web)\n"; got != want {
		t.Errorf("stdout %q, want %q", got, want)
	}
	web := filepath.Join(b.shop, "board-web")
	want := `[Unit]
Description=Squad board of acme/shop (web, read-only, tailnet only)
After=network-online.target

[Service]
Environment=BOARD_REPO=acme/shop
Environment=BOARD_HOST=100.101.102.103
Environment=BOARD_PORT=8787
Environment=BOARD_ROOT=` + web + `
WorkingDirectory=` + web + `
ExecStart=` + b.stubs + `/node ` + web + `/server.mjs
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
`
	if got := b.unit("squad-board-web"); got != want {
		t.Errorf("unit:\n%s\nwant:\n%s", got, want)
	}
	// The address is a tailnet one (100.64.0.0/10), never every address of the server.
	if m := regexp.MustCompile(`(?m)^Environment=BOARD_HOST=100\.(\d+)\.\d+\.\d+$`).FindStringSubmatch(b.unit("squad-board-web")); m == nil {
		t.Errorf("BOARD_HOST is not a Tailscale IPv4")
	} else if n, _ := strconv.Atoi(m[1]); n < 64 || n > 127 {
		t.Errorf("BOARD_HOST is outside 100.64.0.0/10")
	}
	if readFile(t, web+"/host") != "100.101.102.103\n" || readFile(t, web+"/port") != "8787\n" {
		t.Errorf("host/port files: %q %q", readFile(t, web+"/host"), readFile(t, web+"/port"))
	}

	// A sync keeps its address, whatever BOARD_HOST and BOARD_PORT say now.
	if rc := b.run(b.shop, map[string]string{"BOARD_HOST": "0.0.0.0", "BOARD_PORT": "80"}, "refresh"); rc != 0 ||
		!strings.Contains(b.stdout.String(), "http://100.101.102.103:8787/board/") || !strings.Contains(b.unit("squad-board-web"), "BOARD_HOST=100.101.102.103\n") {
		t.Errorf("refresh moved the board: rc %d, %q", rc, b.stdout.String())
	}

	// No Tailscale IPv4 and no BOARD_HOST: refused, nothing built, nothing started.
	if rc := b.run(b.ldDir, map[string]string{"BW_NO_TAILSCALE": "1"}, "install"); rc != 3 ||
		b.stderr.String() != "board-web.sh: no Tailscale IPv4 on this server (tailscale ip -4); set BOARD_HOST\n" {
		t.Errorf("no Tailscale: rc %d, stderr %q", rc, b.stderr.String())
	}
	if exists(filepath.Join(b.ldDir, "board-web")) || exists(filepath.Join(b.ldDir, "board-web.new")) || b.unit("squad-board-web-ld") != "" {
		t.Errorf("a board was written without a Tailscale address")
	}
	for _, c := range b.calls() {
		if strings.HasPrefix(c, "systemctl") || strings.HasPrefix(c, "npx") {
			t.Errorf("without a Tailscale address it ran %q", c)
		}
	}
	// The owner's BOARD_HOST, the first time only.
	if rc := b.run(b.ldDir, map[string]string{"BW_NO_TAILSCALE": "1", "BOARD_HOST": "100.64.0.9"}, "install"); rc != 0 ||
		!strings.Contains(b.unit("squad-board-web-ld"), "Environment=BOARD_HOST=100.64.0.9\n") {
		t.Errorf("BOARD_HOST: rc %d, unit %q", rc, b.unit("squad-board-web-ld"))
	}

	// What the service runs: the kit's web/server.ts, which drops anything that is not from the
	// tailnet before reading the request, answers GET only, and listens on BOARD_HOST.
	server := readFile(t, filepath.Join(b.kit, "orca-board", "web", "server.ts"))
	handler := regexp.MustCompile(`createServer\(\(req, res\) => \{\n  (.*)\n(?:.*\n){0,3}?  if \(req\.method !== 'GET'\) \{ res\.writeHead\(405\)\.end\(\); return \}`).FindStringSubmatch(server)
	if handler == nil || handler[1] != "if (!fromTailnet(req.socket.remoteAddress)) { res.writeHead(403).end('Tailnet only'); req.socket.destroy(); return }" {
		t.Errorf("server.ts: the request handler does not start with the tailnet check, then GET only")
	}
	if !strings.Contains(server, "const host = process.env.BOARD_HOST ?? '127.0.0.1'") || !strings.Contains(server, ".listen(port, host, ") {
		t.Errorf("server.ts does not listen on BOARD_HOST")
	}
	tailnet := readFile(t, filepath.Join(b.kit, "orca-board", "web", "tailnet.ts"))
	for _, s := range []string{`/^100\.(\d+)\.\d+\.\d+$/`, `Number(m[1]) >= 64 && Number(m[1]) <= 127`, `startsWith('fd7a:115c:a1e0:')`} {
		if !strings.Contains(tailnet, s) {
			t.Errorf("tailnet.ts lost %s", s)
		}
	}
}

// install builds the board into a fresh folder in the kit's orca-board/ (esbuild through npx),
// puts the page, its style and the bots' faces next to it, then starts its user service.
func TestBoardWebInstallBuildsAndStartsTheService(t *testing.T) {
	b := newBoardWorld(t)
	if rc := b.run(b.shop, nil, "install"); rc != 0 {
		t.Fatalf("rc %d, stderr %q", rc, b.stderr.String())
	}
	web := filepath.Join(b.shop, "board-web")
	for _, f := range []string{"server.mjs", "board/client.js", "board/index.html", "board/app.webmanifest", "board/panel.css", "assets/bots/po.png"} {
		if !isFile(filepath.Join(web, f)) {
			t.Errorf("%s is missing", f)
		}
	}
	if exists(web + ".new") {
		t.Errorf("board-web.new left behind")
	}
	src := filepath.Join(b.kit, "orca-board")
	want := []string{
		"node -p process.versions.node.split(\".\")[0]",
		"tailscale ip -4",
		"npx --yes esbuild@0.25.0 web/server.ts --bundle --platform=node --format=esm --tsconfig-raw={} --outfile=" + web + ".new/server.mjs --log-level=warning",
		"npx in " + src,
		"npx --yes esbuild@0.25.0 web/client.ts --bundle --platform=browser --format=esm --tsconfig-raw={} --outfile=" + web + ".new/board/client.js --log-level=warning",
		"npx in " + src,
		"systemctl --user daemon-reload",
		"systemctl --user enable squad-board-web",
		"systemctl --user restart squad-board-web",
	}
	if got := b.calls(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// status: where it is, and the service's state as systemctl gives it.
	if rc := b.run(b.shop, nil, "status"); rc != 0 || b.stdout.String() != "Installed: http://100.101.102.103:8787/board/ (service squad-board-web, active)\n" {
		t.Errorf("status: rc %d, %q", rc, b.stdout.String())
	}
	if rc := b.run(b.shop, map[string]string{"BW_INACTIVE": "1"}); rc != 0 || b.stdout.String() != "Installed: http://100.101.102.103:8787/board/ (service squad-board-web, inactive\nunknown)\n" {
		t.Errorf("status (the default) of a stopped service: rc %d, %q", rc, b.stdout.String())
	}
	// A failing systemctl stops it with its own exit code.
	if rc := b.run(b.shop, map[string]string{"BW_RESTART_RC": "5"}, "install"); rc != 5 || strings.Contains(b.stdout.String(), "🌐") {
		t.Errorf("a failing restart: rc %d, %q", rc, b.stdout.String())
	}
}

// Each squad of the server gets its own board: the next free port from 8787, its own service.
func TestBoardWebPortsApart(t *testing.T) {
	b := newBoardWorld(t)
	writeFile(t, filepath.Join(b.home, ".squad-zz", "board-web", "port"), "8787\n")
	if rc := b.run(b.shop, nil, "install"); rc != 0 || !strings.Contains(b.stdout.String(), ":8788/board/") {
		t.Errorf("shop: rc %d, %q", rc, b.stdout.String())
	}
	if rc := b.run(b.ldDir, nil, "install"); rc != 0 || b.stdout.String() != "🌐 web board of acme/ld: http://100.101.102.103:8789/board/ (tailnet only, service squad-board-web-ld)\n" {
		t.Errorf("ld: rc %d, %q", rc, b.stdout.String())
	}
	if !strings.Contains(b.unit("squad-board-web-ld"), "BOARD_PORT=8789\n") || !strings.Contains(b.unit("squad-board-web"), "BOARD_PORT=8788\n") {
		t.Errorf("units: %q %q", b.unit("squad-board-web"), b.unit("squad-board-web-ld"))
	}
	// BOARD_PORT, the first time, as it is.
	other := filepath.Join(b.home, ".squad-o")
	writeFile(t, filepath.Join(other, "project.yaml"), "repo: acme/o\nbot_prefix: o\n")
	if rc := b.run(other, map[string]string{"BOARD_PORT": "8787"}, "install"); rc != 0 || !strings.Contains(b.stdout.String(), ":8787/board/") {
		t.Errorf("BOARD_PORT: rc %d, %q", rc, b.stdout.String())
	}
}

// refresh (every sync) does nothing until the owner installs the board; status says how.
func TestBoardWebRefreshesOnlyAnInstalledBoard(t *testing.T) {
	b := newBoardWorld(t)
	if rc := b.run(b.shop, nil, "refresh"); rc != 0 || b.stdout.Len()+b.stderr.Len() != 0 || len(b.calls()) != 1 || b.calls()[0] != "" || exists(filepath.Join(b.shop, "board-web")) {
		t.Errorf("refresh: rc %d, %q, calls %q", rc, b.stdout.String(), b.calls())
	}
	if rc := b.run(b.shop, nil, "status"); rc != 0 || b.stdout.String() != "Not installed. Install it with: SQUAD_HOME="+b.shop+" "+b.kit+"/squad/board-web.sh install\n" {
		t.Errorf("status: rc %d, %q", rc, b.stdout.String())
	}
}

// A failed build leaves the board in place, as it was, and no half-built folder.
func TestBoardWebAFailedBuildKeepsTheBoard(t *testing.T) {
	b := newBoardWorld(t)
	if rc := b.run(b.shop, nil, "install"); rc != 0 {
		t.Fatal(rc)
	}
	web := filepath.Join(b.shop, "board-web")
	writeFile(t, web+"/server.mjs", "// running\n")
	if rc := b.run(b.shop, map[string]string{"BW_BUILD_FAIL": "1"}, "refresh"); rc != 4 ||
		b.stderr.String() != "board-web.sh: the build failed; the board in place, if any, is unchanged\n" {
		t.Errorf("rc %d, stderr %q", rc, b.stderr.String())
	}
	if readFile(t, web+"/server.mjs") != "// running\n" || exists(web+".new") {
		t.Errorf("the board in place changed")
	}
	for _, c := range b.calls() {
		if strings.HasPrefix(c, "systemctl") {
			t.Errorf("after a failed build it ran %q", c)
		}
	}
}

// Node.js 18 or later, with npx, is needed: exit 3, nothing built.
func TestBoardWebNeedsNode18(t *testing.T) {
	b := newBoardWorld(t)
	if rc := b.run(b.shop, map[string]string{"BW_NODE": "16"}, "install"); rc != 3 || b.stderr.String() != "board-web.sh: Node.js 18 or later is needed, found v16.0.0\n" {
		t.Errorf("node 16: rc %d, %q", rc, b.stderr.String())
	}
	if rc := b.run(b.shop, map[string]string{"BW_NODE": "18"}, "install"); rc != 0 {
		t.Errorf("node 18: rc %d, %q", rc, b.stderr.String())
	}
	must(t, os.Remove(filepath.Join(b.stubs, "npx")))
	if rc := b.run(b.shop, nil, "refresh"); rc != 3 || b.stderr.String() != "board-web.sh: Node.js and npx are needed on the server (run bootstrap.sh with NODE_MAJOR=24)\n" {
		t.Errorf("no npx: rc %d, %q", rc, b.stderr.String())
	}
}

// remove stops the service and deletes it and the board; the other squads' boards stay.
func TestBoardWebRemove(t *testing.T) {
	b := newBoardWorld(t)
	for _, h := range []string{b.shop, b.ldDir} {
		if rc := b.run(h, nil, "install"); rc != 0 {
			t.Fatal(rc)
		}
	}
	if rc := b.run(b.ldDir, nil, "remove"); rc != 0 || b.stdout.String() != "Removed the web board of acme/ld.\n" {
		t.Errorf("rc %d, %q", rc, b.stdout.String())
	}
	if exists(filepath.Join(b.ldDir, "board-web")) || b.unit("squad-board-web-ld") != "" {
		t.Errorf("the board or its unit stayed")
	}
	if got := b.calls(); strings.Join(got, "\n") != "systemctl --user disable --now squad-board-web-ld\nsystemctl --user daemon-reload" {
		t.Errorf("calls %q", got)
	}
	if !isFile(filepath.Join(b.shop, "board-web", "port")) || b.unit("squad-board-web") == "" {
		t.Errorf("the other squad's board went too")
	}
}

// Usage, and a home with no squad rendered: exit 1, nothing run.
func TestBoardWebUsageAndNoSquad(t *testing.T) {
	b := newBoardWorld(t)
	if rc := b.run(b.shop, nil, "start"); rc != 1 || b.stderr.String() != "usage: board-web.sh install|refresh|status|remove\n" {
		t.Errorf("usage: rc %d, %q", rc, b.stderr.String())
	}
	none := filepath.Join(b.home, "none")
	if rc := b.run(none, nil, "install"); rc != 1 || b.stderr.String() != "board-web.sh: no squad rendered in "+none+", run render.sh first\n" {
		t.Errorf("no squad: rc %d, %q", rc, b.stderr.String())
	}
	if c := b.calls(); len(c) != 1 || c[0] != "" {
		t.Errorf("calls %q", c)
	}
	// XDG_RUNTIME_DIR, which `sudo -iu orca` leaves unset, is the user's own for systemctl.
	if rc := b.run(b.shop, map[string]string{"XDG_RUNTIME_DIR": "", "BW_SHOW_XDG": "1"}, "remove"); rc != 0 || b.calls()[1] != "XDG_RUNTIME_DIR=/run/user/"+strconv.Itoa(os.Getuid()) {
		t.Errorf("XDG_RUNTIME_DIR: rc %d, calls %q", rc, b.calls())
	}
}
