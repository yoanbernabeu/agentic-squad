package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// esbuild is the bundler board-web runs through npx, pinned.
const esbuild = "esbuild@0.25.0"

// BoardWeb is squad/board-web.sh: the squad board of orca-board/web/, served read-only by the
// squad's server to the tailnet only. `install` builds it from the kit and (re)starts its
// systemd user service, `refresh` does the same only when it is installed (apply runs it on
// every sync), `status` says whether it is installed and where, `remove` stops and deletes it.
// The home is ${SQUAD_HOME:-~/.squad}; kit is the kit holding orca-board/.
//
// Where it listens is fixed at the first install and kept afterwards: BOARD_HOST, else the
// server's Tailscale IPv4 (`tailscale ip -4`), never a wildcard address; BOARD_PORT, else the
// first free port from 8787 that no other squad's board of this server holds.
//
// install and refresh read the forge from the home's forge.json (absent: GitHub, as before it
// existed). On GitLab the board reads with the server's glab, which must be installed.
// Exit codes: 0 done, 1 usage, no squad rendered or a refused forge.json, 3 Node.js, Tailscale or
// (on GitLab) glab missing, 4 the build failed; on 1, 3 and 4 the board in place, if any, is
// unchanged; a failing systemctl passes its code through.
func BoardWeb(s *Sys, kit string, args []string) int {
	mode := "status"
	if len(args) > 0 && args[0] != "" {
		mode = args[0]
	}
	switch mode {
	case "install", "refresh", "status", "remove":
	default:
		fmt.Fprintln(s.Stderr, "usage: board-web.sh install|refresh|status|remove")
		return 1
	}
	out := s.home()
	web := out + "/board-web"
	config := s.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = s.Getenv("HOME") + "/.config"
	}
	units := config + "/systemd/user"
	// `sudo -iu orca` does not set it, and systemctl --user needs it.
	if s.Getenv("XDG_RUNTIME_DIR") == "" && s.Setenv != nil {
		s.Setenv("XDG_RUNTIME_DIR", "/run/user/"+strconv.Itoa(os.Getuid()))
	}
	if !isFile(out + "/project.yaml") {
		fmt.Fprintf(s.Stderr, "board-web.sh: no squad rendered in %s, run render.sh first\n", out)
		return 1
	}
	project, err := loadYAML(out + "/project.yaml")
	if err != nil {
		fmt.Fprintf(s.Stderr, "board-web.sh: %s\n", err)
		return 1
	}
	m, ok := project.(*pyyaml.Map)
	if !ok {
		fmt.Fprintf(s.Stderr, "board-web.sh: %s/project.yaml is not a mapping\n", out)
		return 1
	}
	repo := pyyaml.Str(pyyaml.Or(m.Get("repo"), ""))
	prefix := pyyaml.Str(pyyaml.Or(m.Get("bot_prefix"), ""))
	unit := "squad-board-web"
	if prefix != "" {
		unit += "-" + prefix
	}
	installed := isFile(web + "/port")

	switch mode {
	case "status":
		if !installed {
			fmt.Fprintf(s.Stdout, "Not installed. Install it with: SQUAD_HOME=%s %s/squad/board-web.sh install\n", out, kit)
			return 0
		}
		host, err := os.ReadFile(web + "/host")
		if err != nil {
			fmt.Fprintf(s.Stderr, "cat: %s/host: %s\n", web, strerror(err))
		}
		port, _ := os.ReadFile(web + "/port")
		// $(systemctl --user is-active <unit> 2>/dev/null || echo unknown)
		o, _, rc, err := s.output([]string{"systemctl", "--user", "is-active", unit})
		active := string(o)
		if err != nil || rc != 0 {
			active += "unknown\n"
		}
		fmt.Fprintf(s.Stdout, "Installed: http://%s:%s/board/ (service %s, %s)\n", chomp(string(host)), chomp(string(port)), unit, chomp(active))
		return 0
	case "remove":
		_, _, _, _ = s.output([]string{"systemctl", "--user", "disable", "--now", unit})
		_ = os.Remove(units + "/" + unit + ".service")
		_, _ = s.Run.Run([]string{"systemctl", "--user", "daemon-reload"}, nil, s.Stdout, io.Discard)
		_ = os.RemoveAll(web)
		fmt.Fprintf(s.Stdout, "Removed the web board of %s.\n", repo)
		return 0
	case "refresh":
		if !installed {
			return 0
		}
	}

	forgeEnv := "" // the unit's lines about the forge: none on GitHub
	if _, err := os.Lstat(out + "/forge.json"); !os.IsNotExist(err) {
		kind, url, err := (&forge.Env{Home: out}).LoadConfig()
		if err != nil {
			fmt.Fprintf(s.Stderr, "board-web.sh: %s\n", err)
			return 1
		}
		if kind == "gitlab" {
			if s.lookPath("glab") == "" {
				fmt.Fprintln(s.Stderr, "board-web.sh: the GitLab CLI (glab) is needed on the server (install/glab-install.sh)")
				return 3
			}
			forgeEnv = "Environment=BOARD_FORGE=gitlab\nEnvironment=BOARD_FORGE_URL=" + url + "\n"
		}
	}

	prefixEnv := "" // the bots of this squad, among all those of the server's Orca
	if prefix != "" {
		prefixEnv = "Environment=BOARD_BOT_PREFIX=" + prefix + "\n"
	}

	node, npx := s.lookPath("node"), s.lookPath("npx")
	if node == "" || npx == "" {
		fmt.Fprintln(s.Stderr, "board-web.sh: Node.js and npx are needed on the server (run bootstrap.sh with NODE_MAJOR=24)")
		return 3
	}
	var major bytes.Buffer
	_, _ = s.Run.Run([]string{"node", "-p", `process.versions.node.split(".")[0]`}, nil, &major, s.Stderr)
	if n, err := strconv.Atoi(chomp(major.String())); err != nil || n < 18 {
		var v bytes.Buffer
		_, _ = s.Run.Run([]string{"node", "--version"}, nil, &v, s.Stderr)
		fmt.Fprintf(s.Stderr, "board-web.sh: Node.js 18 or later is needed, found %s\n", chomp(v.String()))
		return 3
	}

	// Where it listens: kept from the first install, so its address never changes on a sync.
	host := readChomped(web + "/host")
	if host == "" {
		host = s.Getenv("BOARD_HOST")
	}
	if host == "" {
		o, _, _, _ := s.output([]string{"tailscale", "ip", "-4"})
		host, _, _ = strings.Cut(string(o), "\n")
	}
	if host == "" {
		fmt.Fprintln(s.Stderr, "board-web.sh: no Tailscale IPv4 on this server (tailscale ip -4); set BOARD_HOST")
		return 3
	}
	port := readChomped(web + "/port")
	if port == "" {
		port = s.Getenv("BOARD_PORT")
		if port == "" {
			// The ports of the other squads' boards on this server.
			files, _ := filepath.Glob(s.Getenv("HOME") + "/.squad*/board-web/port")
			var all []byte
			for _, f := range files {
				b, _ := os.ReadFile(f)
				all = append(all, b...)
			}
			taken := " " + strings.ReplaceAll(string(all), "\n", " ") + " "
			p := 8787
			for strings.Contains(taken, " "+strconv.Itoa(p)+" ") {
				p++
			}
			port = strconv.Itoa(p)
		}
	}

	// Build into a fresh folder, then swap: a failed build leaves the running board as it was.
	nw := web + ".new"
	_ = os.RemoveAll(nw)
	for _, d := range []string{nw + "/board", nw + "/assets"} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			fmt.Fprintf(s.Stderr, "mkdir: %s\n", err)
			return 1
		}
	}
	src := kit + "/orca-board"
	built := isDir(src)
	for _, b := range [][2]string{{"web/server.ts", "--platform=node"}, {"web/client.ts", "--platform=browser"}} {
		if !built {
			break
		}
		outfile := nw + "/server.mjs"
		if b[0] == "web/client.ts" {
			outfile = nw + "/board/client.js"
		}
		rc, err := s.runIn(src, []string{"npx", "--yes", esbuild, b[0], "--bundle", b[1], "--format=esm",
			"--tsconfig-raw={}", "--outfile=" + outfile, "--log-level=warning"})
		if err != nil {
			fmt.Fprintln(s.Stderr, notStarted("npx", err))
		}
		built = err == nil && rc == 0
	}
	if !built {
		_ = os.RemoveAll(nw)
		fmt.Fprintln(s.Stderr, "board-web.sh: the build failed; the board in place, if any, is unchanged")
		return 4
	}
	for _, f := range []string{"web/index.html", "web/app.webmanifest", "src/panel.css", "src/pixel.css"} {
		if err := copyFile(src+"/"+f, nw+"/board/"+filepath.Base(f)); err != nil {
			fmt.Fprintf(s.Stderr, "cp: %s\n", err)
			return 1
		}
	}
	if _, err := os.Stat(src + "/assets/bots"); err != nil {
		fmt.Fprintf(s.Stderr, "cp: cannot stat '%s/assets/bots': %s\n", src, strerror(err))
		return 1
	}
	if err := copyTree(src+"/assets/bots", nw+"/assets/bots"); err != nil {
		fmt.Fprintf(s.Stderr, "cp: %s\n", err)
		return 1
	}
	for _, f := range [][2]string{{"host", host}, {"port", port}} {
		if err := os.WriteFile(nw+"/"+f[0], []byte(f[1]+"\n"), 0o666); err != nil {
			fmt.Fprintf(s.Stderr, "board-web.sh: %s\n", err)
			return 1
		}
	}
	_ = os.RemoveAll(web + ".old")
	if isDir(web) {
		if err := os.Rename(web, web+".old"); err != nil {
			fmt.Fprintf(s.Stderr, "mv: %s\n", err)
			return 1
		}
	}
	if err := os.Rename(nw, web); err != nil {
		fmt.Fprintf(s.Stderr, "mv: %s\n", err)
		return 1
	}
	_ = os.RemoveAll(web + ".old")

	if err := os.MkdirAll(units, 0o777); err != nil {
		fmt.Fprintf(s.Stderr, "mkdir: %s\n", err)
		return 1
	}
	service := fmt.Sprintf(`[Unit]
Description=Squad board of %[1]s (web, read-only, tailnet only)
After=network-online.target

[Service]
Environment=BOARD_REPO=%[1]s
%[6]sEnvironment=BOARD_HOST=%[2]s
Environment=BOARD_PORT=%[3]s
Environment=BOARD_ROOT=%[4]s
WorkingDirectory=%[4]s
ExecStart=%[5]s %[4]s/server.mjs
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
`, repo, host, port, web, node, forgeEnv+prefixEnv)
	if err := os.WriteFile(units+"/"+unit+".service", []byte(service), 0o666); err != nil {
		fmt.Fprintf(s.Stderr, "board-web.sh: %s\n", err)
		return 1
	}
	// As set -e does: a systemctl that fails stops here, with its exit code.
	for _, argv := range [][]string{
		{"systemctl", "--user", "daemon-reload"},
		{"systemctl", "--user", "enable", unit},
		{"systemctl", "--user", "restart", unit},
	} {
		var rc int
		var err error
		if argv[2] == "enable" {
			_, _, rc, err = s.output(argv)
		} else {
			rc, err = s.Run.Run(argv, nil, s.Stdout, s.Stderr)
		}
		if err != nil {
			fmt.Fprintf(s.Stderr, "board-web.sh: systemctl: command not found\n")
			return 127
		}
		if rc != 0 {
			return rc
		}
	}
	fmt.Fprintf(s.Stdout, "🌐 web board of %s: http://%s:%s/board/ (tailnet only, service %s)\n", repo, host, port, unit)
	return 0
}

// readChomped is $(cat FILE 2>/dev/null || true).
func readChomped(path string) string {
	b, _ := os.ReadFile(path)
	return chomp(string(b))
}

func strerror(err error) string {
	if os.IsNotExist(err) {
		return "No such file or directory"
	}
	if pe, ok := err.(*os.PathError); ok {
		return pe.Err.Error()
	}
	return err.Error()
}

// lookPath is `command -v NAME` on the PATH the command was given: the path, or "".
func (s *Sys) lookPath(name string) string {
	for _, dir := range filepath.SplitList(s.Getenv("PATH")) {
		if dir == "" {
			dir = "."
		}
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return dir + "/" + name
		}
	}
	return ""
}

// runIn runs argv in dir, its output passed through.
func (s *Sys) runIn(dir string, argv []string) (int, error) {
	if s.RunIn != nil {
		return s.RunIn(dir, argv)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = s.Stdout, s.Stderr
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), nil
	}
	return 0, err
}
