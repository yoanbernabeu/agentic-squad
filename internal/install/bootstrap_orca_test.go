package install

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// Criteria 1 to 9 of specs/131-bootstrap-latest-orca.md: install_orca and serve_orca of
// install/bootstrap.sh, run as install_yq is, in a temporary folder. PATH holds only the stubs and
// links to plain tools, so nothing here reaches the network, root, or the Orca of this machine.

// --- the sandbox -----------------------------------------------------------------------------

const (
	orcaPort = "6768"
	orcaIP   = "100.64.0.7"
	orcaAPI  = "https://api.github.com/repos/stablyai/orca/releases/"
	orcaDown = "https://github.com/stablyai/orca/releases/download/"
	newest   = "1.4.324"
	older    = "1.4.308"
)

type orcaBox struct {
	dir, opt, orcaDir, away, unit, link string
	arch                                string
	version                             *string // ORCA_VERSION, unset when nil
	drop                                string  // a variable the harness does not set
}

func quoted(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func newOrcaBox(t *testing.T) *orcaBox {
	t.Helper()
	// Not t.TempDir(): it holds the test's name, whose commas the path of a command may not have.
	d, err := os.MkdirTemp("", "orca-131-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	if d, err = filepath.EvalSymlinks(d); err != nil {
		t.Fatal(err)
	}
	b := &orcaBox{dir: d, arch: "x86_64",
		opt: filepath.Join(d, "opt"), orcaDir: filepath.Join(d, "opt", "orca-server"),
		away: filepath.Join(d, "home", "orca", "orca-server"),
		unit: filepath.Join(d, "home", "orca", ".config", "systemd", "user", "orca-serve.service"),
		link: filepath.Join(d, "usr", "local", "bin", "orca-ide")}
	for _, p := range []string{b.opt, filepath.Dir(b.unit), filepath.Dir(b.link), filepath.Join(d, "tmp"), filepath.Join(d, "web"), filepath.Join(d, "bin"), filepath.Join(d, "tools")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real := map[string]string{}
	for _, tool := range strings.Fields("awk basename bash cat chmod cmp cp cut date diff dirname env expr find grep gzip head id install jq ln ls mkdir mktemp mv od readlink realpath rm rmdir sed seq sh sha256sum sort stat tail tar tee test timeout touch tr true uname uniq wc xargs") {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatalf("%s is needed by this test: %v", tool, err)
		}
		real[tool] = p
		if err := os.Symlink(p, filepath.Join(d, "tools", tool)); err != nil {
			t.Fatal(err)
		}
	}
	stub := func(name, body string) {
		writeFile(t, filepath.Join(d, "bin", name), "#!"+real["bash"]+"\nB="+quoted(d)+"\n"+body, 0o755)
	}
	// What must never be called.
	for _, name := range strings.Fields("sudo su runuser systemctl loginctl orca-ide orca tailscale apt-get wget ssh gh nc") {
		stub(name, `echo "`+name+` $*" >> "$B/forbidden"; exit 97`+"\n")
	}
	stub("chown", "exit 0\n")
	stub("uname", `if [ "$*" = -m ]; then cat "$B/arch"; else exec `+real["uname"]+` "$@"; fi`+"\n")
	// The runaway guard: a loop without a limit is killed instead of never ending.
	stub("sleep", `echo "sleep|$*" >> "$B/events"
echo x >> "$B/sleeps"; n=0; while read -r _; do n=$((n+1)); done < "$B/sleeps"
[ "$n" -lt 200 ] || kill -9 "$PPID"
`)
	// Every known URL is a file of web/; its .rc says how curl fails: "http" is an HTTP error (exit
	// 22 with --fail, else GitHub's JSON error and exit 0), a number is that exit code after the body.
	stub("curl", `out=; url=; fail=
while [ $# -gt 0 ]; do
  case "$1" in
    https://*|http://*) url="$url${url:+ }$1" ;;
    --url=*) url="$url${url:+ }${1#--url=}" ;;
    --output=*) out="${1#--output=}" ;;
    --output) out="$2"; shift ;;
    --fail|--fail-with-body) fail=1 ;;
    --*) ;;
    -*) case "$1" in -*f*) fail=1 ;; esac
        case "$1" in -*o) out="$2"; shift ;; esac ;;
  esac
  shift
done
echo "curl|$url" >> "$B/events"
f="$B/web/${url//[^a-zA-Z0-9.]/_}"
[ -z "$out" ] || exec > "$out"
if [ -f "$f.rc" ]; then
  rc="$(cat "$f.rc")"
  if [ "$rc" = http ]; then
    [ -n "$fail" ] || { echo '{"message":"Not Found","status":"404"}'; exit 0; }
    echo "curl: (22) The requested URL returned error: 404" >&2; exit 22
  fi
  [ ! -f "$f" ] || cat "$f"
  echo "curl: ($rc) failed" >&2; exit "$rc"
fi
if [ ! -f "$f" ]; then echo "curl of an unexpected URL: $url" >> "$B/forbidden"; echo "curl: (6) no such host" >&2; exit 6; fi
cat "$f"
`)
	stub("tar", `echo "tar|$*" >> "$B/events"; exec `+real["tar"]+` "$@"`+"\n")
	// mv logs each rename, keeps a copy of both builds at the first rename of ORCA_DIR, and fails the
	// rename of the new build when mv.fail exists.
	stub("mv", `a=(); for x in "$@"; do case "$x" in -*) ;; *) a+=("${x%/}") ;; esac; done
D="$B/opt/orca-server"
echo "mv|${a[*]}" >> "$B/events"
if [ "${a[0]}" = "$D" ] && [ ! -e "$B/at-mv" ]; then
  mkdir "$B/at-mv"; cp -a "$D" "$B/at-mv/old"; [ ! -e "$D.new" ] || cp -a "$D.new" "$B/at-mv/new"
fi
if [ -e "$B/mv.fail" ] && [ "${a[0]}" = "$D.new" ] && [ "${a[1]:-}" = "$D" ]; then echo "mv: stub failure" >&2; exit 1; fi
exec `+real["mv"]+` "$@"
`)
	b.running(t, "-")
	b.after(t, newest)
	return b
}

func (b *orcaBox) path(elem ...string) string {
	return filepath.Join(append([]string{b.dir}, elem...)...)
}

func (b *orcaBox) cmdIn() string   { return filepath.Join(b.orcaDir, "bin", "orca-ide") }
func (b *orcaBox) cmdAway() string { return filepath.Join(b.away, "bin", "orca-ide") }

func (b *orcaBox) ask(v string) *orcaBox { b.version = &v; return b }

// running is what `status --json` says before the service is installed: a version, "-" when no
// server runs (exit 0, no appVersion) or "!" when the command fails.
func (b *orcaBox) running(t *testing.T, v string) { writeFile(t, b.path("run.before"), v+"\n", 0o644) }

// after is what it says, read after read, once the service is installed; the last one stays.
func (b *orcaBox) after(t *testing.T, v ...string) {
	writeFile(t, b.path("run.after"), strings.Join(v, "\n")+"\n", 0o644)
}

// says is the shell line that prints a version.
func printsV(v string) string { return "echo " + quoted(v) }

// build is the files of an Orca build: path to content; a content "-> x" is a link, a path that
// ends with / an empty folder. version is the shell run for --version.
func (b *orcaBox) build(name, version string) map[string]string {
	return map[string]string{
		"bin/orca-ide": "#!/bin/bash\n# " + name + "\nB=" + quoted(b.dir) + `
echo "orca|${AS_ORCA:-direct}|$0|$*" >> "$B/events"
case "$*" in
  --version) ` + version + ` ;;
  "serve service install "*) : > "$B/served" ;;
  "serve service status") echo running ;;
  status|"status --json")
    if [ -e "$B/served" ]; then
      mapfile -t L < "$B/run.after"; n=0; [ ! -f "$B/reads" ] || n="$(<"$B/reads")"
      [ "$n" -lt "${#L[@]}" ] || n=$(( ${#L[@]} - 1 ))
      v="${L[n]}"; [ "$#" = 1 ] || echo "$((n+1))" > "$B/reads"
    else v="$(<"$B/run.before")"; fi
    case "$v" in
      '!') echo "cannot reach the runtime" >&2; exit 1 ;;
      -) r='{"state":"stopped"}' ;;
      *) r="{\"state\":\"ready\",\"appVersion\":\"$v\"}" ;;
    esac
    echo "{\"id\":\"1\",\"ok\":true,\"result\":{\"app\":{\"version\":\"9.9.9\"},\"runtime\":$r},\"_meta\":{}}" ;;
  *) echo "orca-ide $*" >> "$B/forbidden"; exit 96 ;;
esac
`,
		"bin/orca":          "-> orca-ide",
		"lib/deep/file.txt": name + "\n",
		".hidden":           "hidden " + name + "\n",
		"README":            "readme " + name + "\n",
		"empty/":            "",
	}
}

// place writes an installed build at dir. Its .version lies: nothing may read it.
func (b *orcaBox) place(t *testing.T, dir, version string) {
	t.Helper()
	tree := b.build("installed in "+filepath.Base(filepath.Dir(dir)), version)
	tree[".version"] = "9.9.9\n"
	for p, body := range tree {
		at := filepath.Join(dir, p)
		if strings.HasSuffix(p, "/") {
			os.MkdirAll(at, 0o755)
		} else if l, ok := strings.CutPrefix(body, "-> "); ok {
			os.MkdirAll(filepath.Dir(at), 0o755)
			if err := os.Symlink(l, at); err != nil {
				t.Fatal(err)
			}
		} else {
			writeFile(t, at, body, buildMode(p))
		}
	}
}

func buildMode(p string) os.FileMode {
	if p == "bin/orca-ide" {
		return 0o755
	}
	return 0o644
}

// service writes a unit that runs cmd; its other lines must not be taken for its ExecStart.
func (b *orcaBox) service(t *testing.T, cmd string) {
	b.unitWith(t, "ExecStartPre=/bin/true\n#ExecStart=/commented/orca-ide serve\nExecStart="+cmd+" serve --supervise --no-pairing --port 6768 --bind 100.64.0.9 --pairing-address 100.64.0.9\nExecStartPost=/bin/true\n")
}

func (b *orcaBox) unitWith(t *testing.T, exec string) {
	writeFile(t, b.unit, "[Unit]\nDescription=Orca\n\n[Service]\nType=simple\n"+exec+"Restart=always\n\n[Install]\nWantedBy=default.target\n", 0o644)
}

func archive(t *testing.T, top string, tree map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	put := func(h tar.Header, body string) {
		h.Uid, h.Gid = 1001, 1001
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	put(tar.Header{Name: top + "/", Typeflag: tar.TypeDir, Mode: 0o755}, "")
	var paths []string
	for p := range tree {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if strings.HasSuffix(p, "/") {
			put(tar.Header{Name: top + "/" + p, Typeflag: tar.TypeDir, Mode: 0o755}, "")
		} else if l, ok := strings.CutPrefix(tree[p], "-> "); ok {
			put(tar.Header{Name: top + "/" + p, Typeflag: tar.TypeSymlink, Linkname: l, Mode: 0o777}, "")
		} else {
			put(tar.Header{Name: top + "/" + p, Mode: int64(buildMode(p)), Size: int64(len(tree[p]))}, tree[p])
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// pub is a release as GitHub serves it. edit changes its JSON, files its archives, before the
// digests are taken unless digest is set.
type pub struct {
	version string
	api     string // "latest" or "tags/v<version>"
	runs    string // the shell its orca-ide runs for --version
	json    func(rel map[string]any, asset map[string]any)
	raw     *string // the whole answer instead
	file    func(good []byte) []byte
	served  func(good []byte) []byte // what is downloaded, when it is not what was published
	noOrca  bool
}

func (b *orcaBox) web(t *testing.T, url string, body []byte) string {
	f := b.path("web", regexp.MustCompile(`[^a-zA-Z0-9.]`).ReplaceAllString(url, "_"))
	writeFile(t, f, string(body), 0o644)
	return f
}

func (b *orcaBox) archName() string {
	if b.arch == "aarch64" {
		return "arm64"
	}
	return "x64"
}

func assetURL(v, arch string) string {
	return orcaDown + "v" + v + "/orca-server-linux-" + arch + ".tar.gz"
}

func (b *orcaBox) tree(v, arch, runs string) map[string]string {
	return b.build("release "+v+" "+arch, runs)
}

func (b *orcaBox) publish(t *testing.T, p pub) {
	t.Helper()
	if p.runs == "" {
		p.runs = printsV(p.version)
	}
	rel := map[string]any{"tag_name": "v" + p.version, "name": "Orca " + p.version, "draft": false, "prerelease": false}
	assets := []any{map[string]any{"name": "orca-linux.AppImage", "digest": "sha256:" + strings.Repeat("a", 64), "browser_download_url": "https://elsewhere.invalid/app"}}
	var mine map[string]any
	for _, arch := range []string{"arm64", "x64"} {
		tree := b.tree(p.version, arch, p.runs)
		if p.noOrca {
			delete(tree, "bin/orca-ide")
		}
		data := archive(t, "orca-server-linux-"+arch, tree)
		if p.file != nil {
			data = p.file(data)
		}
		name := "orca-server-linux-" + arch + ".tar.gz"
		// The URL is built from the version, never taken from the answer.
		a := map[string]any{"name": name, "digest": "sha256:" + sum(data), "browser_download_url": "https://elsewhere.invalid/" + name}
		if p.served != nil {
			data = p.served(data)
		}
		b.web(t, assetURL(p.version, arch), data)
		assets = append(assets, a, map[string]any{"name": name + ".sig", "digest": "sha256:" + strings.Repeat("b", 64)})
		if arch == b.archName() {
			mine = a
		}
	}
	rel["assets"] = assets
	if p.json != nil {
		p.json(rel, mine)
	}
	j, err := json.Marshal(rel)
	if err != nil {
		t.Fatal(err)
	}
	if p.raw != nil {
		j = []byte(*p.raw)
	}
	b.web(t, orcaAPI+p.api, j)
}

// fails makes curl fail on url, "http" for an HTTP error, else its exit code.
func (b *orcaBox) fails(t *testing.T, url, how string) {
	writeFile(t, b.path("web", regexp.MustCompile(`[^a-zA-Z0-9.]`).ReplaceAllString(url, "_")+".rc"), how, 0o644)
}

// state is every entry under path: its kind, whether it can be run, its bytes or its target.
func state(t *testing.T, path string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == path {
			return nil
		}
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(path, p)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			l, _ := os.Readlink(p)
			m[rel] = "link " + l
		case d.IsDir():
			m[rel] = "folder"
		default:
			c, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			m[rel] = fmt.Sprintf("file x=%v %q", info.Mode()&0o111 != 0, c)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func differs(before, after map[string]string) string {
	var out []string
	for p := range before {
		if _, ok := after[p]; !ok {
			out = append(out, "gone: "+p)
		} else if before[p] != after[p] {
			out = append(out, "changed: "+p)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			out = append(out, "new: "+p)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

// kept is what "nothing changes" covers: /opt whole (so .new and .old too), the other folder, the
// unit and the link.
func (b *orcaBox) kept(t *testing.T) map[string]string {
	m := map[string]string{}
	for name, p := range map[string]string{"opt": b.opt, "home": b.path("home"), "link": filepath.Dir(b.link)} {
		for k, v := range state(t, p) {
			m[name+"/"+k] = v
		}
	}
	return m
}

// --- running the functions -------------------------------------------------------------------

func code(text string) string {
	return regexp.MustCompile(`(?m)^[ \t]*#.*$`).ReplaceAllString(text, "")
}

// orcaFunctions is install_orca, serve_orca and the orca_* helpers of the bootstrap. Safety first:
// a function that names a real folder, or gives a path a default, is never run.
func orcaFunctions(t *testing.T) string {
	t.Helper()
	bs := read(t, "install/bootstrap.sh")
	out := fn(t, bs, "install_orca") + "\n" + fn(t, bs, "serve_orca") + "\n"
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^(orca_\w+)\(\) \{$`).FindAllStringSubmatch(bs, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out += fn(t, bs, m[1]) + "\n"
		}
	}
	for _, re := range []string{
		`(?:^|[\s=:(<>,;|&` + "`" + `-])["']?/(?:opt|usr|home|run|etc|s?bin|root|var|lib|srv|tmp|proc|sys)\b[^\s]*`,
		`/dev/(?:tcp|udp)`,
		`\$\{(?:ORCA_DIR|ORCA_UNIT|ORCA_LINK|ORCA_CMD|ORCA_PORT|ts_ip):?[-=][^}]+\}`,
	} {
		if m := regexp.MustCompile(`(?m)` + re).FindString(code(out)); m != "" {
			t.Fatalf("not run: these functions could reach the real system, they hold %q (paths come from ORCA_DIR, ORCA_UNIT and ORCA_LINK, without a default)", strings.TrimSpace(m))
		}
	}
	return out
}

type orcaRun struct {
	result
	cmd    string // ORCA_CMD after install_orca
	events []string
}

// of is the events of a kind, without it.
func (r orcaRun) of(kind string) []string {
	var out []string
	for _, e := range r.events {
		if rest, ok := strings.CutPrefix(e, kind+"|"); ok {
			out = append(out, rest)
		}
	}
	return out
}

// orcaCalls is the arguments of each call of orca-ide, with the path it was called by.
func (r orcaRun) orcaCalls() (paths, args []string) {
	for _, e := range r.of("orca") {
		f := strings.SplitN(e, "|", 3)
		paths, args = append(paths, f[1]), append(args, f[2])
	}
	return
}

// run runs the functions named, bare, under set -e, and checks what holds for every run: only the
// stubs were reached, orca-ide only through as_orca, and no temporary folder or .new is left.
func (b *orcaBox) run(t *testing.T, names ...string) orcaRun {
	t.Helper()
	functions := orcaFunctions(t)
	writeFile(t, b.path("arch"), b.arch+"\n", 0o644)
	for _, f := range []string{"events", "sleeps", "served", "reads", "orca_cmd"} {
		os.Remove(b.path(f))
	}
	path := b.path("bin") + ":" + b.path("tools")
	s := "set -euo pipefail\numask 022\nlog() { printf '\\n==> %s\\n' \"$*\"; }\n" +
		"as_orca() { ( cd " + quoted(b.path("home")) + " && env -i AS_ORCA=as_orca PATH=" + quoted(path) + " HOME=" + quoted(b.path("home")) + " TMPDIR=" + quoted(b.path("tmp")) + " bash -c \"$1\" ); }\n"
	for _, v := range [][2]string{{"ORCA_DIR", b.orcaDir}, {"ORCA_UNIT", b.unit}, {"ORCA_LINK", b.link}, {"ORCA_PORT", orcaPort}, {"ts_ip", orcaIP}} {
		if v[0] != b.drop {
			s += v[0] + "=" + quoted(v[1]) + "\n"
		}
	}
	s += functions
	for _, n := range names {
		s += n + "\n"
		if n == "install_orca" {
			s += "printf '%s' \"$ORCA_CMD\" > " + quoted(b.path("orca_cmd")) + "\n"
		}
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	c := exec.CommandContext(ctx, bash, "-c", s)
	c.WaitDelay = time.Second
	c.Dir = b.path("home")
	c.Env = []string{"PATH=" + path, "HOME=" + b.path("home"), "TMPDIR=" + b.path("tmp"), "LC_ALL=C.UTF-8"}
	if b.version != nil {
		c.Env = append(c.Env, "ORCA_VERSION="+*b.version)
	}
	var o, e bytes.Buffer
	c.Stdout, c.Stderr = &o, &e
	err = c.Run()
	if ctx.Err() != nil {
		t.Fatalf("%v did not end in a minute", names)
	}
	r := orcaRun{result: result{out: o.String(), errOut: e.String()}}
	var x *exec.ExitError
	if errors.As(err, &x) {
		r.rc = x.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	get := func(f string) string { c, _ := os.ReadFile(b.path(f)); return string(c) }
	r.cmd = get("orca_cmd")
	if ev := strings.TrimSpace(get("events")); ev != "" {
		r.events = strings.Split(ev, "\n")
	}

	if f := get("forbidden"); f != "" {
		t.Errorf("calls that must not happen:\n%s", f)
	}
	for _, e := range r.of("orca") {
		if !strings.HasPrefix(e, "as_orca|") {
			t.Errorf("orca-ide was not run through as_orca: %s", e)
		}
	}
	for _, e := range r.of("tar") {
		if regexp.MustCompile(`(^| )(-?[a-zA-Z]*x|--extract)`).MatchString(e) && !strings.Contains(e, "--no-same-owner") {
			t.Errorf("tar extracts without --no-same-owner: tar %s", e)
		}
	}
	if left, _ := os.ReadDir(b.path("tmp")); len(left) > 0 {
		t.Errorf("a temporary folder is left: %s", left[0].Name())
	}
	if exists(b.orcaDir + ".new") {
		t.Error("ORCA_DIR.new is left")
	}
	return r
}

func (r orcaRun) ok(t *testing.T) {
	t.Helper()
	if r.rc != 0 {
		t.Fatalf("exit %d, want 0\nstdout: %s\nstderr: %s\nevents: %s", r.rc, r.out, r.errOut, strings.Join(r.events, "\n  "))
	}
}

// ownLines is stderr without what the tools themselves print.
func (r orcaRun) ownLines() string {
	var out []string
	for _, l := range strings.Split(r.errOut, "\n") {
		if !regexp.MustCompile(`^(curl|tar|gzip|jq|mv|sha256sum|parse error)\b`).MatchString(l) {
			out = append(out, l)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// stops runs install_orca and checks that it stops, on stderr, and that nothing changes.
func (b *orcaBox) stops(t *testing.T) orcaRun {
	t.Helper()
	before := b.kept(t)
	r := b.run(t, "install_orca")
	if r.rc == 0 {
		t.Errorf("exit 0, want a stop\nstdout: %s\nstderr: %s", r.out, r.errOut)
	}
	if r.ownLines() == "" {
		t.Errorf("it stops without a message of its own on stderr: %q", r.errOut)
	}
	if d := differs(before, b.kept(t)); d != "" {
		t.Errorf("it stopped but something changed: %s", d)
	}
	return r
}

// stopsEarly is stops, without any curl.
func (b *orcaBox) stopsEarly(t *testing.T) orcaRun {
	t.Helper()
	r := b.stops(t)
	if c := r.of("curl"); len(c) > 0 {
		t.Errorf("curl was called: %q", c)
	}
	return r
}

func (r orcaRun) line(t *testing.T, want string) {
	t.Helper()
	for _, l := range strings.Split(r.errOut, "\n") {
		if l == want {
			return
		}
	}
	t.Errorf("stderr has no line\n  %s\nit is:\n%s", want, r.errOut)
}

func (r orcaRun) matches(t *testing.T, patterns ...string) {
	t.Helper()
	for _, p := range patterns {
		if !regexp.MustCompile(`(?is)` + p).MatchString(r.ownLines()) {
			t.Errorf("the message does not match %s:\n%s", p, r.ownLines())
		}
	}
}

func (b *orcaBox) linksTo(t *testing.T, cmd string) {
	t.Helper()
	if l, err := os.Readlink(b.link); err != nil || l != cmd {
		t.Errorf("ORCA_LINK points to %q (%v), want %s", l, err, cmd)
	}
}

// installs runs install_orca and checks that it installs v in ORCA_DIR, from the api URL given.
func (b *orcaBox) installs(t *testing.T, v, api string) orcaRun {
	t.Helper()
	r := b.run(t, "install_orca")
	r.ok(t)
	if got, want := strings.Join(r.of("curl"), "\n"), orcaAPI+api+"\n"+assetURL(v, b.archName()); got != want {
		t.Errorf("curl was called for\n%s\nwant\n%s", got, want)
	}
	b.holds(t, v)
	if r.cmd != b.cmdIn() {
		t.Errorf("ORCA_CMD is %s, want %s", r.cmd, b.cmdIn())
	}
	b.linksTo(t, b.cmdIn())
	return r
}

// holds checks that ORCA_DIR is exactly the archive of v, mode 755, alone in its folder.
func (b *orcaBox) holds(t *testing.T, v string) {
	t.Helper()
	want := map[string]string{".": "folder"}
	for p, body := range b.tree(v, b.archName(), printsV(v)) {
		for d := filepath.Dir(p); d != "." && !strings.HasSuffix(p, "/"); d = filepath.Dir(d) {
			want[d] = "folder"
		}
		if l, ok := strings.CutPrefix(body, "-> "); ok {
			want[p] = "link " + l
		} else if strings.HasSuffix(p, "/") {
			want[strings.TrimSuffix(p, "/")] = "folder"
		} else {
			want[p] = fmt.Sprintf("file x=%v %q", buildMode(p)&0o111 != 0, body)
		}
	}
	if d := differs(want, state(t, b.orcaDir)); d != "" {
		t.Errorf("ORCA_DIR is not exactly the archive of %s %s: %s", v, b.archName(), d)
	}
	if st, err := os.Stat(b.orcaDir); err == nil && st.Mode().Perm() != 0o755 {
		t.Errorf("ORCA_DIR has mode %o, want 755", st.Mode().Perm())
	}
	if ents, _ := os.ReadDir(b.opt); len(ents) != 1 {
		t.Errorf("ORCA_DIR is not alone in its folder: %v", ents)
	}
}

// leavesAlone runs both functions and checks criterion 2: cmd stays the command in use.
func (b *orcaBox) leavesAlone(t *testing.T, cmd string) orcaRun {
	t.Helper()
	opt, home := state(t, b.opt), state(t, b.path("home"))
	linkBefore := state(t, b.link)
	r := b.run(t, "install_orca", "serve_orca")
	r.ok(t)
	if c := r.of("curl"); len(c) > 0 {
		t.Errorf("curl was called: %q", c)
	}
	if d := differs(opt, state(t, b.opt)); d != "" {
		t.Errorf("the folder of ORCA_DIR changed: %s", d)
	}
	if d := differs(home, state(t, b.path("home"))); d != "" {
		t.Errorf("the other build or the unit changed: %s", d)
	}
	if r.cmd != cmd {
		t.Errorf("ORCA_CMD is %q, want %q", r.cmd, cmd)
	}
	if cmd == b.link {
		if d := differs(linkBefore, state(t, b.link)); d != "" {
			t.Errorf("ORCA_LINK is the command in use and changed: %s", d)
		}
	} else {
		b.linksTo(t, cmd)
	}
	r.serves(t, cmd)
	return r
}

// serves checks the one service install, and that only cmd was called from there on.
func (r orcaRun) serves(t *testing.T, cmd string) {
	t.Helper()
	paths, args := r.orcaCalls()
	want := "serve service install --port " + orcaPort + " --bind " + orcaIP + " --pairing-address " + orcaIP + " --command " + cmd
	n, from := 0, len(args)
	for i, a := range args {
		if strings.HasPrefix(a, "serve service install") {
			if n++; a != want {
				t.Errorf("the service is installed with\n  %s\nwant\n  %s", a, want)
			}
			from = min(from, i)
		}
	}
	if n != 1 {
		t.Errorf("serve service install was called %d times, want 1", n)
	}
	for i, p := range paths {
		if (i >= from || len(r.of("curl")) == 0) && p != cmd {
			t.Errorf("a call uses %s %s, not ORCA_CMD %s", p, args[i], cmd)
		}
	}
}

// reads is how many times the running version was read after the service was installed.
func (r orcaRun) reads() int {
	_, args := r.orcaCalls()
	n, served := 0, false
	for _, a := range args {
		if strings.HasPrefix(a, "serve service install") {
			served = true
		} else if served && a == "status --json" {
			n++
		}
	}
	return n
}

// --- criterion 1 -----------------------------------------------------------------------------

func TestBootstrapInstallsTheLatestOrca(t *testing.T) {
	partial := func(t *testing.T, b *orcaBox) {
		writeFile(t, filepath.Join(b.orcaDir, "lib", "left.txt"), "left by a failed run\n", 0o644)
	}
	for _, c := range []struct {
		name, arch string
		version    *string
		setup      func(*testing.T, *orcaBox)
	}{
		{"x86_64, ORCA_VERSION unset", "x86_64", nil, nil},
		{"aarch64, ORCA_VERSION unset", "aarch64", nil, nil},
		{"ORCA_VERSION empty", "x86_64", new(string), nil},
		{"a partial ORCA_DIR", "x86_64", nil, partial},
		{"a partial ORCA_DIR on aarch64", "aarch64", nil, partial},
		{"an orca-ide in ORCA_DIR that cannot be run", "x86_64", nil, func(t *testing.T, b *orcaBox) {
			b.place(t, b.orcaDir, printsV(older))
			os.Chmod(b.cmdIn(), 0o644)
		}},
		{"a link to nothing in ORCA_LINK", "x86_64", nil, func(t *testing.T, b *orcaBox) { os.Symlink("/nonexistent/orca-ide", b.link) }},
	} {
		t.Run("AC1 - "+c.name, func(t *testing.T) {
			b := newOrcaBox(t)
			b.arch, b.version = c.arch, c.version
			if c.setup != nil {
				c.setup(t, b)
			}
			b.publish(t, pub{version: newest, api: "latest"})
			b.installs(t, newest, "latest")
		})
	}
	for _, arch := range []string{"riscv64", "armv7l", "i686"} {
		t.Run("AC1 - unsupported architecture "+arch, func(t *testing.T) {
			b := newOrcaBox(t)
			b.arch = arch
			b.publish(t, pub{version: newest, api: "latest"})
			b.stopsEarly(t).line(t, "Unsupported architecture: "+arch)
		})
	}
}

// --- criterion 2 -----------------------------------------------------------------------------

func TestBootstrapLeavesAnInstalledOrcaAlone(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*testing.T, *orcaBox) string // the command in use
	}{
		{"a service in ORCA_DIR", func(t *testing.T, b *orcaBox) string {
			b.place(t, b.orcaDir, printsV(older))
			b.service(t, b.cmdIn())
			return b.cmdIn()
		}},
		{"a service elsewhere, an older build in ORCA_DIR", func(t *testing.T, b *orcaBox) string {
			b.place(t, b.orcaDir, printsV(older))
			b.place(t, b.away, printsV("1.4.323"))
			b.service(t, b.cmdAway())
			os.Symlink(b.cmdIn(), b.link)
			return b.cmdAway()
		}},
		{"no service", func(t *testing.T, b *orcaBox) string {
			b.place(t, b.orcaDir, printsV(older))
			return b.cmdIn()
		}},
		{"a build whose --version fails", func(t *testing.T, b *orcaBox) string {
			b.place(t, b.orcaDir, "echo broken >&2; exit 1")
			b.service(t, b.cmdIn())
			return b.cmdIn()
		}},
		{"ORCA_LINK, a file, is the command in use", func(t *testing.T, b *orcaBox) string {
			b.place(t, b.away, printsV(older))
			if err := os.Rename(b.cmdAway(), b.link); err != nil {
				t.Fatal(err)
			}
			b.service(t, b.link)
			return b.link
		}},
		{"ORCA_LINK, a link, is the command in use", func(t *testing.T, b *orcaBox) string {
			b.place(t, b.away, printsV(older))
			os.Symlink(b.cmdAway(), b.link)
			b.service(t, b.link)
			return b.link
		}},
	}
	for _, c := range cases {
		for name, v := range map[string]*string{"unset": nil, "empty": new(string)} {
			t.Run("AC2 - "+c.name+", ORCA_VERSION "+name, func(t *testing.T) {
				b := newOrcaBox(t)
				b.version = v
				cmd := c.setup(t, b)
				b.after(t, older)
				b.leavesAlone(t, cmd)
			})
		}
	}
}

// --- criterion 3 -----------------------------------------------------------------------------

func TestBootstrapInstallsTheOrcaAskedFor(t *testing.T) {
	t.Run("AC3 - nothing installed", func(t *testing.T) {
		for _, arch := range []string{"x86_64", "aarch64"} {
			b := newOrcaBox(t).ask("1.4.310")
			b.arch = arch
			b.publish(t, pub{version: "1.4.310", api: "tags/v1.4.310"})
			b.installs(t, "1.4.310", "tags/v1.4.310")
		}
	})
	for _, c := range []struct{ has, running, want string }{
		{"1.4.308", "-", "1.4.324"},
		{"1.4.9", "-", "1.4.10"},
		{"1.9.9", "-", "1.10.0"},
		{"1.99.99", "-", "2.0.0"},
		{"1.4.308", "1.4.308", "1.4.324"},
		{"1.4.308", "1.4.323", "1.4.324"},
		{"1.4.8", "1.4.9", "1.4.10"},
		{"1.4.308", "!", "1.4.324"},
	} {
		t.Run(fmt.Sprintf("AC3 - %s installed, %s running, %s asked", c.has, c.running, c.want), func(t *testing.T) {
			b := newOrcaBox(t).ask(c.want)
			b.place(t, b.orcaDir, printsV(c.has))
			b.service(t, b.cmdIn())
			b.running(t, c.running)
			b.publish(t, pub{version: c.want, api: "tags/v" + c.want})
			b.installs(t, c.want, "tags/v"+c.want)
		})
	}
	t.Run("AC3 - an install without a service", func(t *testing.T) {
		b := newOrcaBox(t).ask(newest)
		b.place(t, b.orcaDir, printsV(older))
		b.publish(t, pub{version: newest, api: "tags/v" + newest})
		b.installs(t, newest, "tags/v"+newest)
	})
	// Criterion 6 refuses a prerelease for latest only.
	t.Run("AC3 - the version asked for is a prerelease", func(t *testing.T) {
		b := newOrcaBox(t).ask(newest)
		b.publish(t, pub{version: newest, api: "tags/v" + newest, json: func(rel, _ map[string]any) { rel["prerelease"] = true }})
		b.installs(t, newest, "tags/v"+newest)
	})
	for _, both := range []bool{false, true} {
		t.Run(fmt.Sprintf("AC3 - a service outside ORCA_DIR, a build in ORCA_DIR %v", both), func(t *testing.T) {
			b := newOrcaBox(t).ask(newest)
			b.place(t, b.away, printsV("1.4.323"))
			if both {
				b.place(t, b.orcaDir, printsV(older))
			}
			b.service(t, b.cmdAway())
			os.Symlink(b.cmdAway(), b.link)
			b.publish(t, pub{version: newest, api: "tags/v" + newest})
			before := state(t, b.path("home"))
			b.installs(t, newest, "tags/v"+newest)
			if d := differs(before, state(t, b.path("home"))); d != "" {
				t.Errorf("the folder of the old command or the unit changed: %s", d)
			}
		})
	}
}

// --- criterion 4 -----------------------------------------------------------------------------

func TestBootstrapNeverDowngradesOrca(t *testing.T) {
	for _, c := range []struct{ name, has, running, want string }{
		{"no server", newest, "-", newest},
		{"a server of that version", newest, newest, newest},
		{"only the running version is equal", older, newest, newest},
		{"an older server", newest, older, newest},
	} {
		t.Run("AC4 - equal, "+c.name, func(t *testing.T) {
			b := newOrcaBox(t).ask(c.want)
			b.place(t, b.away, printsV(c.has))
			b.place(t, b.orcaDir, printsV("1.4.281"))
			b.service(t, b.cmdAway())
			b.running(t, c.running)
			b.leavesAlone(t, b.cmdAway())
		})
	}
	for _, c := range []struct{ has, running, want, installed string }{
		{"1.4.324", "-", "1.4.308", "1.4.324"},
		{"1.4.308", "1.4.324", "1.4.320", "1.4.324"},
		{"1.4.324", "1.4.308", "1.4.320", "1.4.324"},
		{"1.4.10", "-", "1.4.9", "1.4.10"},
		{"1.4.9", "1.4.11", "1.4.10", "1.4.11"},
		{"1.4.10", "1.4.9", "1.4.8", "1.4.10"},
		{"2.0.0", "-", "1.99.99", "2.0.0"},
	} {
		t.Run(fmt.Sprintf("AC4 - older, %s installed, %s running, %s asked", c.has, c.running, c.want), func(t *testing.T) {
			b := newOrcaBox(t).ask(c.want)
			b.place(t, b.orcaDir, printsV(c.has))
			b.service(t, b.cmdIn())
			b.running(t, c.running)
			b.stopsEarly(t).line(t, "Orca "+c.installed+" is installed and ORCA_VERSION="+c.want+" is older. Orca was not changed.")
		})
	}
	for _, v := range []string{"v1.4.324", "1.4", "latest", "1.4.324-rc.1", "../x", "0.1.0+da14a0df2b42", "1.4.324.1", "1..324", " 1.4.324", "1.4.324\nx"} {
		for _, installed := range []bool{true, false} {
			t.Run(fmt.Sprintf("AC4 - malformed %q, Orca installed %v", v, installed), func(t *testing.T) {
				b := newOrcaBox(t).ask(v)
				if installed {
					b.place(t, b.orcaDir, printsV(older))
					b.service(t, b.cmdIn())
				}
				b.stopsEarly(t).matches(t, regexp.QuoteMeta(v), `x\.y\.z`, `\bunset\b`, `\bterminal`)
			})
		}
	}
	for _, c := range []struct{ name, runs string }{
		{"fails", "echo broken >&2; exit 1"},
		{"prints a version and fails", printsV(older) + "; exit 1"},
		{"prints nothing", "true"},
		{"prints another word", "echo development"},
		{"prints two numbers", "echo 1.4"},
		{"prints a release candidate", "echo 1.4.308-rc.1"},
	} {
		t.Run("AC4 - --version "+c.name, func(t *testing.T) {
			b := newOrcaBox(t).ask(newest)
			b.place(t, b.away, c.runs)
			b.service(t, b.cmdAway())
			b.running(t, older)
			b.stopsEarly(t).line(t, "Cannot read the version of "+b.cmdAway()+". Orca was not changed.")
		})
	}
}

// --- criterion 5 -----------------------------------------------------------------------------

func TestBootstrapStopsOnAServiceItCannotUse(t *testing.T) {
	broken := map[string]func(*testing.T, *orcaBox) string{
		"missing, in ORCA_DIR": func(t *testing.T, b *orcaBox) string {
			writeFile(t, filepath.Join(b.orcaDir, "lib", "left.txt"), "left\n", 0o644)
			return b.cmdIn()
		},
		"missing, elsewhere": func(t *testing.T, b *orcaBox) string { return b.cmdAway() },
		"not executable": func(t *testing.T, b *orcaBox) string {
			b.place(t, b.away, printsV(older))
			os.Chmod(b.cmdAway(), 0o644)
			return b.cmdAway()
		},
	}
	for name, setup := range broken {
		t.Run("AC5 - command "+name+", without ORCA_VERSION", func(t *testing.T) {
			b := newOrcaBox(t)
			cmd := setup(t, b)
			b.service(t, cmd)
			b.stopsEarly(t).matches(t, regexp.QuoteMeta(b.unit), regexp.QuoteMeta(cmd),
				`\bback\b|\brestor|\breinstall|\brepair`, `ORCA_VERSION=x\.y\.z`, `\b(not|never|n't)\b.*\bolder\b|\bor (newer|later|higher)\b|\bat least\b`)
		})
		t.Run("AC5 - command "+name+", with ORCA_VERSION", func(t *testing.T) {
			b := newOrcaBox(t).ask(newest)
			b.service(t, setup(t, b))
			b.publish(t, pub{version: newest, api: "tags/v" + newest})
			before := state(t, b.path("home"))
			r := b.installs(t, newest, "tags/v"+newest)
			r.matches(t, `\b(unknown|not known|cannot (tell|know|read|say))\b`)
			if d := differs(before, state(t, b.path("home"))); d != "" {
				t.Errorf("the folder of the old command or the unit changed: %s", d)
			}
		})
	}
	good := func(b *orcaBox) string { return b.cmdIn() }
	for _, c := range []struct {
		name string
		unit func(b *orcaBox) string
	}{
		{"no ExecStart", func(b *orcaBox) string { return "ExecStartPre=" + good(b) + "\n#ExecStart=" + good(b) + " serve\n" }},
		{"several ExecStart", func(b *orcaBox) string {
			return "ExecStart=" + good(b) + " serve\nExecStart=" + good(b) + " serve\n"
		}},
		{"an empty ExecStart", func(b *orcaBox) string { return "ExecStart=\n" }},
		{"an empty ExecStart, then one", func(b *orcaBox) string { return "ExecStart=\nExecStart=" + good(b) + " serve\n" }},
		{"a relative path", func(b *orcaBox) string { return "ExecStart=bin/orca-ide serve\n" }},
		{"a prefix", func(b *orcaBox) string { return "ExecStart=-" + good(b) + " serve\n" }},
		{"a quoted path", func(b *orcaBox) string { return `ExecStart="` + good(b) + "\" serve\n" }},
		{"a command substitution", func(b *orcaBox) string {
			return "ExecStart=" + b.opt + "/$(touch${IFS}" + b.path("pwned") + ")/orca-ide serve\n"
		}},
		{"backquotes", func(b *orcaBox) string { return "ExecStart=/`touch " + b.path("pwned") + "`\n" }},
		{"a semicolon", func(b *orcaBox) string { return "ExecStart=" + good(b) + ";touch " + b.path("pwned") + "\n" }},
		{"a systemd specifier", func(b *orcaBox) string { return "ExecStart=%h/orca-server/bin/orca-ide serve\n" }},
		{"a specifier inside the path", func(b *orcaBox) string { return "ExecStart=" + b.opt + "/%u/orca-ide serve\n" }},
	} {
		for _, asked := range []bool{false, true} {
			t.Run(fmt.Sprintf("AC5 - unit with %s, with ORCA_VERSION %v", c.name, asked), func(t *testing.T) {
				b := newOrcaBox(t)
				if asked {
					b.ask(newest)
				}
				b.place(t, b.orcaDir, printsV(older))
				b.unitWith(t, c.unit(b))
				b.stopsEarly(t).line(t, "Cannot read which Orca "+b.unit+" runs. Orca was not changed.")
				if exists(b.path("pwned")) {
					t.Error("the unit was evaluated")
				}
			})
		}
	}
}

// --- criterion 6 -----------------------------------------------------------------------------

func TestBootstrapChecksTheReleaseBeforeItChangesOrca(t *testing.T) {
	const (
		unread  = `\b(read|fetch|reach|get|find|found|query|download|fail|answer|JSON|draft|tag|pre-?release|stable|valid|invalid|unexpected|match|usable)`
		asset   = `asset|archive|digest|checksum|sha-?256|orca-server-linux`
		getting = `download|fetch`
		sums    = `digest|checksum|sha-?256|match`
		opening = `extract|unpack|archive|\bopen`
		wrong   = `version|expected|prints|reports|instead`
	)
	raw := func(s string) func(*pub) { return func(p *pub) { p.raw = &s } }
	field := func(k string, v any) func(*pub) {
		return func(p *pub) { p.json = func(rel, _ map[string]any) { rel[k] = v } }
	}
	digest := func(change func(good string) any) func(*pub) {
		return func(p *pub) {
			p.json = func(_, a map[string]any) {
				if a["digest"] = change(strings.TrimPrefix(a["digest"].(string), "sha256:")); a["digest"] == "missing" {
					delete(a, "digest")
				}
			}
		}
	}
	runs := func(s string) func(*pub) { return func(p *pub) { p.runs = s } }
	type failure struct {
		name, reason string
		early        bool // the version may not be known yet
		only         string
		change       func(*pub)
		api, file    string // how curl fails, for the release and for the archive
	}
	cases := []failure{
		{name: "the release: HTTP error", reason: unread, early: true, api: "http"},
		{name: "the release: no network", reason: unread, early: true, api: "6"},
		{name: "the release: cut after the answer", reason: unread, early: true, api: "56"},
		{name: "the release: not JSON", reason: unread, early: true, change: raw("<html>rate limited</html>")},
		{name: "the release: empty answer", reason: unread, early: true, change: raw("")},
		{name: "the release: not an object", reason: unread, early: true, change: raw("[]")},
		{name: "the release: a draft", reason: unread, early: true, change: field("draft", true)},
		{name: "the release: a prerelease", reason: unread, early: true, only: "latest", change: field("prerelease", true)},
		{name: "the release: another version", reason: unread, early: true, only: "tags", change: field("tag_name", "v1.4.325")},
		{name: "the asset is missing", reason: asset, change: func(p *pub) { p.json = func(_, a map[string]any) { a["name"] = "orca-server-linux-other.tar.gz" } }},
		{name: "no asset at all", reason: asset, change: field("assets", []any{})},
		{name: "the digest is missing", reason: asset, change: digest(func(string) any { return "missing" })},
		{name: "the digest is null", reason: asset, change: digest(func(string) any { return nil })},
		{name: "the digest is empty", reason: asset, change: digest(func(string) any { return "" })},
		{name: "the digest has no sha256:", reason: asset, change: digest(func(g string) any { return g })},
		{name: "the digest is of another kind", reason: asset, change: digest(func(g string) any { return "sha512:" + g })},
		{name: "the digest is too short", reason: asset, change: digest(func(g string) any { return "sha256:" + g[:63] })},
		{name: "the digest is too long", reason: asset, change: digest(func(g string) any { return "sha256:" + g + "0" })},
		{name: "the digest is not hexadecimal", reason: asset, change: digest(func(g string) any { return "sha256:" + g[:63] + "g" })},
		{name: "the download: HTTP error", reason: getting, file: "http"},
		{name: "the download: cut", reason: getting, file: "18", change: func(p *pub) { p.served = func(g []byte) []byte { return g[:len(g)/2] } }},
		{name: "the archive is not the digest's", reason: sums, change: func(p *pub) {
			p.served = func(g []byte) []byte { return append(append([]byte{}, g...), "tampered"...) }
		}},
		{name: "the archive is not an archive", reason: opening, change: func(p *pub) { p.file = func([]byte) []byte { return []byte("not a tar.gz") } }},
		{name: "the archive is cut", reason: opening, change: func(p *pub) { p.file = func(g []byte) []byte { return g[:len(g)-40] } }},
		{name: "the build is another version", reason: wrong, change: runs("echo 1.4.323")},
		{name: "the build's version only starts with it", reason: wrong, change: runs("echo " + newest + "0")},
		{name: "the build does not run", reason: wrong, change: runs("exit 1")},
		{name: "the build has no orca-ide", reason: wrong + "|orca-ide", change: func(p *pub) { p.noOrca = true }},
	}
	for _, tag := range []any{newest, "v1.4", "v" + newest + "-rc.1", "android-v" + newest, "v1.4/../" + newest, "v" + newest + "\nx", "", nil} {
		cases = append(cases, failure{name: fmt.Sprintf("the release: tag %q", fmt.Sprint(tag)), reason: unread, early: true, change: field("tag_name", tag)})
	}
	for _, from := range []struct {
		name, api string
		setup     func(*testing.T, *orcaBox)
	}{
		{"an install to replace", "tags/v" + newest, func(t *testing.T, b *orcaBox) {
			b.ask(newest).place(t, b.orcaDir, printsV(older))
			b.service(t, b.cmdIn())
			os.Symlink(b.cmdIn(), b.link)
		}},
		{"no install, latest", "latest", func(*testing.T, *orcaBox) {}},
		{"no install, ORCA_VERSION", "tags/v" + newest, func(_ *testing.T, b *orcaBox) { b.ask(newest) }},
	} {
		for _, c := range cases {
			if c.only != "" && !strings.HasPrefix(from.api, c.only) {
				continue
			}
			t.Run("AC6 - "+from.name+" - "+c.name, func(t *testing.T) {
				b := newOrcaBox(t)
				from.setup(t, b)
				p := pub{version: newest, api: from.api}
				if c.change != nil {
					c.change(&p)
				}
				b.publish(t, p)
				if c.api != "" {
					b.fails(t, orcaAPI+from.api, c.api)
				}
				if c.file != "" {
					b.fails(t, assetURL(newest, "x64"), c.file)
				}
				names := regexp.QuoteMeta(newest)
				if c.early && from.api == "latest" {
					names += "|latest release"
				}
				b.stops(t).matches(t, names, c.reason)
			})
		}
	}
	t.Run("AC6 - a partial ORCA_DIR stays as it was", func(t *testing.T) {
		b := newOrcaBox(t)
		writeFile(t, filepath.Join(b.orcaDir, "lib", "left.txt"), "left\n", 0o644)
		b.publish(t, pub{version: newest, api: "latest", runs: "exit 1"})
		b.stops(t).matches(t, regexp.QuoteMeta(newest), wrong)
	})
}

// --- criterion 7 -----------------------------------------------------------------------------

func TestBootstrapReplacesOrcaLast(t *testing.T) {
	setup := func(t *testing.T) *orcaBox {
		b := newOrcaBox(t).ask(newest)
		b.place(t, b.orcaDir, printsV(older))
		b.service(t, b.cmdIn())
		os.Symlink(b.cmdIn(), b.link)
		b.publish(t, pub{version: newest, api: "tags/v" + newest})
		return b
	}
	t.Run("AC7 - the renames come after every check", func(t *testing.T) {
		b := setup(t)
		old := state(t, b.orcaDir)
		r := b.installs(t, newest, "tags/v"+newest)
		var steps []string
		for _, e := range r.events {
			if strings.HasPrefix(e, "mv|"+b.orcaDir) || strings.HasSuffix(e, "|"+b.orcaDir+".new/bin/orca-ide|--version") {
				steps = append(steps, e)
			}
		}
		want := []string{
			"orca|as_orca|" + b.orcaDir + ".new/bin/orca-ide|--version",
			"mv|" + b.orcaDir + " " + b.orcaDir + ".old",
			"mv|" + b.orcaDir + ".new " + b.orcaDir,
		}
		if strings.Join(steps, "\n") != strings.Join(want, "\n") {
			t.Errorf("the last steps are\n%s\nwant\n%s", strings.Join(steps, "\n"), strings.Join(want, "\n"))
		}
		if d := differs(old, state(t, b.path("at-mv", "old"))); d != "" {
			t.Errorf("the old build had changed before it was renamed: %s", d)
		}
		if d := differs(state(t, b.path("at-mv", "new")), state(t, b.orcaDir)); d != "" {
			t.Errorf("the new build was not complete in ORCA_DIR.new before the renames: %s", d)
		}
	})
	t.Run("AC7 - the second rename fails", func(t *testing.T) {
		b := setup(t)
		writeFile(t, b.path("mv.fail"), "", 0o644)
		r := b.stops(t)
		if n := strings.Count(strings.Join(r.of("mv"), "\n"), b.orcaDir+".new "+b.orcaDir); n == 0 {
			t.Errorf("the new build was never renamed to ORCA_DIR: %q", r.of("mv"))
		}
	})
	leftovers := func(t *testing.T, b *orcaBox) {
		for _, s := range []string{".new", ".old"} {
			writeFile(t, b.orcaDir+s+"/lib/stale.txt", "stale\n", 0o644)
			writeFile(t, b.orcaDir+s+"/bin/orca-ide", "#!/bin/sh\nexit 9\n", 0o755)
		}
	}
	t.Run("AC7 - leftover .new and .old, an install to replace", func(t *testing.T) {
		b := setup(t)
		leftovers(t, b)
		b.installs(t, newest, "tags/v"+newest)
	})
	t.Run("AC7 - leftover .new and .old, the second rename fails", func(t *testing.T) {
		b := setup(t)
		leftovers(t, b)
		writeFile(t, b.path("mv.fail"), "", 0o644)
		old := state(t, b.orcaDir)
		if r := b.run(t, "install_orca"); r.rc == 0 {
			t.Error("exit 0, want a stop")
		}
		if d := differs(old, state(t, b.orcaDir)); d != "" {
			t.Errorf("the old build is not back in ORCA_DIR: %s", d)
		}
	})
	t.Run("AC7 - leftover .new and .old, no install", func(t *testing.T) {
		b := newOrcaBox(t)
		leftovers(t, b)
		b.publish(t, pub{version: newest, api: "latest"})
		b.installs(t, newest, "latest")
	})
}

// --- criterion 8 -----------------------------------------------------------------------------

func TestBootstrapWaitsForTheOrcaAskedFor(t *testing.T) {
	many := func(n int, v string, then ...string) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, v)
		}
		return append(out, then...)
	}
	for _, c := range []struct {
		name  string
		asked string
		has   string // the build in ORCA_DIR before
		after []string
		reads int
		stop  string // the message, when it stops
	}{
		{"at once", newest, older, []string{newest}, 1, ""},
		{"after a few tries", newest, older, []string{"!", "-", older, older, newest}, 5, ""},
		{"at the 30th try", newest, older, many(29, older, newest), 30, ""},
		{"at the 31st try", newest, older, many(30, older, newest), 30, "Orca " + older + ", expected " + newest + "."},
		{"never, an older one runs", newest, older, []string{older}, 30, "Orca " + older + ", expected " + newest + "."},
		{"never, a newer one runs", newest, older, []string{"1.4.330"}, 30, "Orca 1.4.330, expected " + newest + "."},
		{"never, its number only holds the one asked", newest, older, []string{"1.4.3240"}, 30, "Orca 1.4.3240, expected " + newest + "."},
		{"never, no server", newest, older, []string{"-"}, 30, "Orca does not answer, expected " + newest + "."},
		{"never, status fails", newest, older, []string{"!"}, 30, "Orca does not answer, expected " + newest + "."},
		{"already installed, then running", newest, newest, []string{"-", newest}, 2, ""},
		{"already installed, never running", newest, newest, []string{"-"}, 30, "Orca does not answer, expected " + newest + "."},
		{"without ORCA_VERSION, at once", "", older, []string{older}, 1, ""},
		{"without ORCA_VERSION, after a few tries", "", older, []string{"-", "!", older}, 3, ""},
		{"without ORCA_VERSION, never", "", older, []string{"-"}, 30, ""},
		{"without ORCA_VERSION, status always fails", "", older, []string{"!"}, 30, ""},
	} {
		t.Run("AC8 - "+c.name, func(t *testing.T) {
			b := newOrcaBox(t)
			b.place(t, b.orcaDir, printsV(c.has))
			b.service(t, b.cmdIn())
			b.after(t, c.after...)
			if c.asked != "" {
				b.ask(c.asked)
				b.publish(t, pub{version: c.asked, api: "tags/v" + c.asked})
			}
			r := b.run(t, "install_orca", "serve_orca")
			if c.stop == "" {
				r.ok(t)
			} else if r.line(t, c.stop); r.rc == 0 {
				t.Error("exit 0, want a stop")
			}
			r.serves(t, b.cmdIn())
			if n := r.reads(); n != c.reads {
				t.Errorf("the running version was read %d times, want %d", n, c.reads)
			}
			sleeps := r.of("sleep")
			if n := len(sleeps); n != c.reads-1 && !(c.reads == 30 && n == 30) {
				t.Errorf("%d sleeps for %d reads", n, c.reads)
			}
			for _, s := range sleeps {
				if s != "2" && s != "2s" {
					t.Errorf("sleep %s, want 2 seconds", s)
				}
			}
		})
	}
	t.Run("AC8 - an install outside ORCA_DIR, the service moves to ORCA_DIR", func(t *testing.T) {
		b := newOrcaBox(t).ask(newest)
		b.place(t, b.away, printsV(older))
		b.service(t, b.cmdAway())
		b.publish(t, pub{version: newest, api: "tags/v" + newest})
		r := b.run(t, "install_orca", "serve_orca")
		r.ok(t)
		r.serves(t, b.cmdIn())
	})
}

// --- criterion 9 -----------------------------------------------------------------------------

func TestBootstrapRunsOrcaOnlyAsOrcaAndNamesOptOnce(t *testing.T) {
	bs := read(t, "install/bootstrap.sh")
	t.Run("AC9 - every orca-ide call goes through as_orca", func(t *testing.T) {
		b := newOrcaBox(t).ask(newest)
		b.place(t, b.away, printsV(older))
		b.service(t, b.cmdAway())
		b.running(t, older)
		b.publish(t, pub{version: newest, api: "tags/v" + newest})
		r := b.run(t, "install_orca", "serve_orca") // run checks each call
		r.ok(t)
		// Not a vacuous pass: the old command, the new one before and after it is in place.
		called := map[string]bool{}
		paths, _ := r.orcaCalls()
		for _, p := range paths {
			called[p] = true
		}
		for _, p := range []string{b.cmdAway(), b.orcaDir + ".new/bin/orca-ide", b.cmdIn()} {
			if !called[p] {
				t.Errorf("%s was never called: %q", p, paths)
			}
		}
	})
	t.Run("AC9 - /opt/orca-server is named once", func(t *testing.T) {
		var lines []string
		for _, l := range strings.Split(code(bs), "\n") {
			if strings.Contains(l, "/opt/orca-server") {
				lines = append(lines, l)
			}
		}
		if len(lines) != 1 || !regexp.MustCompile(`^ORCA_DIR="/opt/orca-server"([ \t]+#.*)?$`).MatchString(lines[0]) {
			t.Errorf("/opt/orca-server is in\n  %s\nwant only ORCA_DIR=\"/opt/orca-server\"", strings.Join(lines, "\n  "))
		}
	})
	t.Run("AC9 - no Orca version and no Orca checksum", func(t *testing.T) {
		for i, l := range strings.Split(bs, "\n") {
			if strings.HasPrefix(l, "YQ_") {
				continue
			}
			if m := regexp.MustCompile(`\b\d+\.\d+\.\d+\b|\b[0-9a-fA-F]{64}\b`).FindString(l); m != "" {
				t.Errorf("install/bootstrap.sh:%d holds %s: %s", i+1, m, l)
			}
		}
	})
	t.Run("AC9 - the paths and the bare calls", func(t *testing.T) {
		for _, re := range []string{
			`ORCA_UNIT="?/home/(orca|\$ORCA_USER|\$\{ORCA_USER\})/\.config/systemd/user/orca-serve\.service"?([ \t]+#.*)?`,
			`ORCA_LINK="?/usr/local/bin/orca-ide"?([ \t]+#.*)?`,
			`ORCA_PORT="6768"`,
			`set -euo pipefail`,
		} {
			if !regexp.MustCompile(`(?m)^` + re + `$`).MatchString(bs) {
				t.Errorf("no line %s", re)
			}
		}
		at := -1
		for _, re := range []string{`^as_orca\(\) \{$`, `^install_orca([ \t]+#.*)?$`, `^[ \t]*ts_ip=`, `^serve_orca([ \t]+#.*)?$`} {
			m := regexp.MustCompile(`(?m)`+re).FindAllStringIndex(bs, -1)
			if len(m) == 0 {
				t.Errorf("no line %s", re)
				continue
			}
			if m[len(m)-1][0] < at {
				t.Errorf("%s comes too early", re)
			}
			at = m[len(m)-1][0]
		}
	})
	// No fallback: a variable that is not set stops the function (set -u) before it changes anything;
	// orcaFunctions refuses a default written in the functions.
	for _, name := range []string{"ORCA_DIR", "ORCA_UNIT", "ORCA_LINK"} {
		t.Run("AC9 - install_orca without "+name, func(t *testing.T) {
			b := newOrcaBox(t).ask(newest)
			b.drop = name
			b.place(t, b.orcaDir, printsV(older))
			b.service(t, b.cmdIn())
			b.publish(t, pub{version: newest, api: "tags/v" + newest})
			if r := b.run(t, "install_orca"); r.rc == 0 || !strings.Contains(r.errOut, name) {
				t.Errorf("exit %d, want a stop on %s: %s", r.rc, name, r.errOut)
			}
		})
	}
	for _, name := range []string{"ORCA_PORT", "ts_ip"} {
		t.Run("AC9 - serve_orca without "+name, func(t *testing.T) {
			b := newOrcaBox(t)
			b.drop = name
			b.place(t, b.orcaDir, printsV(older))
			r := b.run(t, "install_orca", "serve_orca")
			if _, args := r.orcaCalls(); r.rc == 0 || strings.Contains(strings.Join(args, "\n"), "serve service install") {
				t.Errorf("exit %d and calls %q, want a stop before the service", r.rc, args)
			}
		})
	}
}
