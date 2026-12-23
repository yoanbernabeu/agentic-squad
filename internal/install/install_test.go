package install

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// kit is the kit's root, this repo.
var kit, _ = filepath.Abs(filepath.Join("..", ".."))

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(kit, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeFile(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func fileSum(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sum(b)
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

// result is a script's run: exit code, stdout, stderr.
type result struct {
	rc          int
	out, errOut string
}

// run runs bash args in dir with env (on top of a clean PATH-carrying environment) and stdin.
func run(t *testing.T, dir, stdin string, env []string, args ...string) result {
	t.Helper()
	cmd := exec.Command("bash", args...)
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C.UTF-8", "GIT_CONFIG_NOSYSTEM=1"}, env...)
	cmd.Stdin = strings.NewReader(stdin)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	r := result{out: o.String(), errOut: e.String()}
	if x, ok := err.(*exec.ExitError); ok {
		r.rc = x.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return r
}

// fn is the shell function name of script, from the line `name() {` to the next line `}`.
func fn(t *testing.T, script, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?ms)^` + name + `\(\) \{$.*?^\}$`).FindString(script)
	if m == "" {
		t.Fatalf("no function %s() { ... }", name)
	}
	return m
}

// --- install/squad-binary.sh -----------------------------------------------------------------

// release is a fake release of version v in a new folder: its archive for this platform holds a
// squad that prints printed for `version`, SHA256SUMS lists it and another platform's.
func release(t *testing.T, v, printed string) string {
	t.Helper()
	d := t.TempDir()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("#!/usr/bin/env bash\nif [ \"$1\" = version ]; then echo " + printed + "; exit 0; fi\nexit 7\n")
	tw.WriteHeader(&tar.Header{Name: "squad", Mode: 0o755, Size: int64(len(body))})
	tw.Write(body)
	tw.Close()
	gz.Close()
	a := fmt.Sprintf("squad_%s_%s_%s.tar.gz", v, runtime.GOOS, runtime.GOARCH)
	writeFile(t, filepath.Join(d, a), buf.String(), 0o644)
	writeFile(t, filepath.Join(d, "SHA256SUMS"), sum(buf.Bytes())+"  "+a+"\n"+strings.Repeat("0", 64)+"  squad_"+v+"_plan9_386.tar.gz\n", 0o644)
	return d
}

// binKit is a kit holding only install/squad-binary.sh.
func binKit(t *testing.T) string {
	t.Helper()
	k := t.TempDir()
	writeFile(t, filepath.Join(k, "install", "squad-binary.sh"), read(t, "install/squad-binary.sh"), 0o755)
	return k
}

func squadBinary(t *testing.T, k, from string, args ...string) result {
	t.Helper()
	return run(t, k, "", []string{"SQUAD_BIN_FROM=" + from}, append([]string{filepath.Join(k, "install", "squad-binary.sh")}, args...)...)
}

const seeDocs = ": no squad binary installed. The kit cannot run without it: see docs/troubleshooting.md.\n"

// squad-binary.sh installs the binary of the version asked, for this platform, checked against
// SHA256SUMS; anything else installs nothing, exits 1, and leaves a binary already there as it
// was (update relies on both, #59).
func TestRuleSquadBinaryInstallsOnlyACheckedBinary(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the kit's servers are Linux or macOS")
	}
	k := binKit(t)
	bin := filepath.Join(k, "bin", "squad")
	r := squadBinary(t, k, release(t, "v1.2.3", "v1.2.3"), "v1.2.3")
	if r.rc != 0 || !strings.Contains(r.out, "installed squad v1.2.3") {
		t.Fatalf("install: %+v", r)
	}
	if out, err := exec.Command(bin, "version").Output(); err != nil || string(out) != "v1.2.3\n" {
		t.Errorf("the installed binary: %q %v", out, err)
	}
	if r := squadBinary(t, k, "/nonexistent", "v1.2.3"); r.rc != 0 || !strings.Contains(r.out, "already installed") {
		t.Errorf("a second run downloads again: %+v", r)
	}
	writeFile(t, filepath.Join(k, ".kit-version"), "v1.2.3\n", 0o644)
	if r := squadBinary(t, k, "/nonexistent"); r.rc != 0 || !strings.Contains(r.out, "already installed") {
		t.Errorf("the version does not default to .kit-version: %+v", r)
	}

	tampered := release(t, "v2.0.0", "v2.0.0")
	a := filepath.Join(tampered, fmt.Sprintf("squad_v2.0.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH))
	f, _ := os.OpenFile(a, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("tampered")
	f.Close()
	noPlatform := release(t, "v2.0.0", "v2.0.0")
	writeFile(t, filepath.Join(noPlatform, "SHA256SUMS"), strings.Repeat("0", 64)+"  squad_v2.0.0_plan9_386.tar.gz\n", 0o644)
	noSquad := release(t, "v2.0.0", "v2.0.0")
	{
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: "README", Mode: 0o644, Size: 2})
		tw.Write([]byte("hi"))
		tw.Close()
		gz.Close()
		name := fmt.Sprintf("squad_v2.0.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
		writeFile(t, filepath.Join(noSquad, name), buf.String(), 0o644)
		writeFile(t, filepath.Join(noSquad, "SHA256SUMS"), sum(buf.Bytes())+"  "+name+"\n", 0o644)
	}
	for _, c := range []struct {
		name, from, version, stderr string
	}{
		{"an archive that does not match SHA256SUMS", tampered, "v2.0.0", "does not match SHA256SUMS"},
		{"a release without binaries", t.TempDir(), "v2.0.0", "squad-binary.sh: the release v2.0.0 has no squad binary (SHA256SUMS)" + seeDocs},
		{"no archive for this platform", noPlatform, "v2.0.0", fmt.Sprintf("squad-binary.sh: the release v2.0.0 has no squad binary for %s/%s", runtime.GOOS, runtime.GOARCH) + seeDocs},
		{"an archive with no squad in it", noSquad, "v2.0.0", "holds no squad binary" + seeDocs},
		{"a binary that is not the version asked", release(t, "v2.0.0", "v9.9.9"), "v2.0.0", "does not run here, or is not v2.0.0" + seeDocs},
		{"no release version", "/nonexistent", "main", "squad-binary.sh: no release version for this kit (main)" + seeDocs},
	} {
		before := fileSum(t, bin)
		r := squadBinary(t, k, c.from, c.version)
		if r.rc != 1 || !strings.Contains(r.errOut, c.stderr) || fileSum(t, bin) != before {
			t.Errorf("%s, a binary already there: %+v", c.name, r)
		}
		k2 := binKit(t)
		if r := squadBinary(t, k2, c.from, c.version); r.rc != 1 || exists(filepath.Join(k2, "bin", "squad")) {
			t.Errorf("%s, no binary: %+v, installed %v", c.name, r, exists(filepath.Join(k2, "bin", "squad")))
		}
	}
	if ents, _ := os.ReadDir(filepath.Join(k, "bin")); len(ents) != 1 {
		t.Errorf("bin/ holds %d files, want only squad", len(ents))
	}
}

// --- install/bootstrap.sh: the pinned yq (#15) -------------------------------------------------

const (
	yqAMD = "6e92be74575f4a03255b0aff9f7fcba37071a26c955387d4f62ca21ed4e190e9"
	yqARM = "69d0349df0e6b6bcedc7261d4672c09169505fbbbce277e4a20dcec8ee7580e9"
)

// box is a sandbox for a download step: uname -m says $STUB_ARCH, curl logs its calls and writes
// the fixture (or fails with $STUB_CURL_FAIL), a yq 3.1.0 first in PATH, an empty TMPDIR.
type box struct {
	dir, fixture, target string
}

func newBox(t *testing.T, fixture []byte) *box {
	t.Helper()
	b := &box{dir: t.TempDir()}
	b.fixture = filepath.Join(b.dir, "fixture")
	writeFile(t, b.fixture, string(fixture), 0o644)
	uname, _ := exec.LookPath("uname")
	writeFile(t, filepath.Join(b.dir, "bin", "uname"), "#!/bin/sh\nif [ \"$1\" = -m ]; then echo \"$STUB_ARCH\"; else exec "+uname+" \"$@\"; fi\n", 0o755)
	writeFile(t, filepath.Join(b.dir, "bin", "curl"), "#!/bin/sh\n{ echo CALL; for a in \"$@\"; do echo \"$a\"; done; } >> \""+b.dir+"/curl.log\"\n"+
		"[ -n \"$STUB_CURL_FAIL\" ] && exit 22\nout=\"\"; while [ $# -gt 0 ]; do if [ \"$1\" = -o ]; then out=\"$2\"; shift; fi; shift; done\ncp \""+b.fixture+"\" \"$out\"\n", 0o755)
	for _, tool := range []string{"yq", "glab"} {
		writeFile(t, filepath.Join(b.dir, "bin", tool), "#!/bin/sh\necho called >> \""+b.dir+"/path-"+tool+".log\"\necho 3.1.0\n", 0o755)
	}
	os.MkdirAll(filepath.Join(b.dir, "tmp"), 0o755)
	return b
}

func (b *box) env(arch string, extra ...string) []string {
	return append([]string{"PATH=" + filepath.Join(b.dir, "bin") + ":" + os.Getenv("PATH"), "TMPDIR=" + filepath.Join(b.dir, "tmp"), "STUB_ARCH=" + arch}, extra...)
}

func (b *box) curls() []string {
	log, _ := os.ReadFile(filepath.Join(b.dir, "curl.log"))
	var calls []string
	for _, c := range strings.Split(string(log), "CALL\n")[1:] {
		calls = append(calls, strings.ReplaceAll(strings.TrimSpace(c), "\n", " "))
	}
	return calls
}

func (b *box) tmpEmpty() bool { e, _ := os.ReadDir(filepath.Join(b.dir, "tmp")); return len(e) == 0 }

// installYq runs bootstrap.sh's install_yq, with its pins, the hashes given and YQ_BIN in the box.
func installYq(t *testing.T, b *box, arch, amd, arm string, extra ...string) result {
	t.Helper()
	b.target = filepath.Join(b.dir, "usr", "local", "bin", "yq")
	os.MkdirAll(filepath.Dir(b.target), 0o755)
	f := fn(t, read(t, "install/bootstrap.sh"), "install_yq")
	script := fmt.Sprintf("set -euo pipefail\nYQ_VERSION=\"4.55.1\"; YQ_SHA256_AMD64=%q; YQ_SHA256_ARM64=%q; YQ_BIN=%q\n%s\ninstall_yq\n", amd, arm, b.target, f)
	return run(t, b.dir, "", b.env(arch, extra...), "-c", script)
}

// The bootstrap pins yq v4.55.1 by its two sha256, at /usr/local/bin/yq, with no way around it
// from the environment, and installs it after step 1's packages, at top level, under set -e.
func TestRuleBootstrapPinsYq(t *testing.T) {
	bs := read(t, "install/bootstrap.sh")
	for _, l := range []string{`YQ_VERSION="4.55.1"`, `YQ_SHA256_AMD64="` + yqAMD + `"`, `YQ_SHA256_ARM64="` + yqARM + `"`, `YQ_BIN="/usr/local/bin/yq"`, "set -euo pipefail", "install_yq"} {
		if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(l) + `$`).MatchString(bs) {
			t.Errorf("no line %s", l)
		}
	}
	if regexp.MustCompile(`\$\{YQ_[A-Z0-9_]*:?[-=]`).MatchString(bs) {
		t.Error("a yq value can be set from the environment")
	}
	if regexp.MustCompile(`(?m)^install_yq[ \t]*(\|\||;|&)`).MatchString(bs) {
		t.Error("a failing install_yq does not stop the bootstrap")
	}
	apt := regexp.MustCompile(`(?m)^apt-get install.*$`).FindStringIndex(bs)
	call := regexp.MustCompile(`(?m)^install_yq$`).FindStringIndex(bs)
	if apt == nil || call == nil || call[0] < apt[0] || regexp.MustCompile(`\byq\b`).MatchString(bs[apt[0]:apt[1]]) {
		t.Error("install_yq must run after step 1's apt-get install, which installs no yq")
	}
}

// install_yq: the architecture's binary, checked by sha256 before it is installed; on any failure
// nothing is installed and an earlier yq stays; a run with the pinned yq in place downloads
// nothing, a different yq (even an apt yq 3 first in PATH) is replaced.
func TestRuleBootstrapInstallsOnlyThePinnedYq(t *testing.T) {
	fixture := []byte("fake mikefarah yq v4.55.1 binary\n")
	fx := sum(fixture)
	url := "https://github.com/mikefarah/yq/releases/download/v4.55.1/yq_linux_"
	installed := func(b *box) bool {
		got, err := os.ReadFile(b.target)
		st, _ := os.Stat(b.target)
		return err == nil && bytes.Equal(got, fixture) && st.Mode().Perm() == 0o755
	}
	for _, c := range []struct{ arch, amd, arm, url string }{{"x86_64", fx, yqARM, url + "amd64"}, {"aarch64", yqAMD, fx, url + "arm64"}} {
		b := newBox(t, fixture)
		r := installYq(t, b, c.arch, c.amd, c.arm)
		if calls := b.curls(); r.rc != 0 || len(calls) != 1 || !strings.HasPrefix(calls[0], "-fsSL ") || !strings.HasSuffix(calls[0], " "+c.url) || !installed(b) || !b.tmpEmpty() {
			t.Errorf("%s: %+v, curl %q", c.arch, r, calls)
		}
		if r := installYq(t, b, c.arch, c.amd, c.arm); r.rc != 0 || len(b.curls()) != 1 || exists(filepath.Join(b.dir, "path-yq.log")) {
			t.Errorf("%s, the pinned yq in place: downloads again or runs yq: %+v", c.arch, r)
		}
	}
	b := newBox(t, fixture)
	if r := installYq(t, b, "aarch64", fx, yqARM); r.rc == 0 || !strings.Contains(r.errOut, "yq v4.55.1: checksum mismatch") || exists(b.target) || !b.tmpEmpty() {
		t.Errorf("arm64 checked against the amd64 hash: %+v", r)
	}
	for _, arch := range []string{"riscv64", "armv7l", "i686"} {
		b := newBox(t, fixture)
		if r := installYq(t, b, arch, fx, fx); r.rc == 0 || r.errOut != "Unsupported architecture: "+arch+"\n" || len(b.curls()) != 0 || exists(b.target) {
			t.Errorf("%s: %+v", arch, r)
		}
	}
	for _, c := range []struct {
		name, msg string
		env       []string
		hash      string
	}{{"a checksum mismatch", "checksum mismatch", nil, yqAMD}, {"a failed download", "download failed", []string{"STUB_CURL_FAIL=1"}, fx}} {
		b := newBox(t, fixture)
		if r := installYq(t, b, "x86_64", c.hash, yqARM, c.env...); r.rc == 0 || !strings.Contains(r.errOut, c.msg) || exists(b.target) || !b.tmpEmpty() {
			t.Errorf("%s: %+v", c.name, r)
		}
		writeFile(t, b.target, "an older yq\n", 0o755)
		if r := installYq(t, b, "x86_64", c.hash, yqARM, c.env...); r.rc == 0 || fileSum(t, b.target) != sum([]byte("an older yq\n")) || !b.tmpEmpty() {
			t.Errorf("%s, an earlier yq: %+v", c.name, r)
		}
	}
	b = newBox(t, fixture)
	os.MkdirAll(filepath.Join(b.dir, "usr", "local", "bin"), 0o755)
	writeFile(t, filepath.Join(b.dir, "usr", "local", "bin", "yq"), "an older yq\n", 0o755)
	if r := installYq(t, b, "x86_64", fx, yqARM); r.rc != 0 || len(b.curls()) != 1 || !installed(b) || exists(filepath.Join(b.dir, "path-yq.log")) {
		t.Errorf("a different yq is not replaced: %+v", r)
	}
}

// --- install/gh-login.sh (#26) ---------------------------------------------------------------

const ghWarn = "⚠️  This token cannot push to %s, or the check failed. For a bot account: invite it as a collaborator with the Write role, accept the invitation while signed in as that account, then run this script again. See docs/manual-setup.md, step 5.3."

// ghLogin runs gh-login.sh with args, the token typed on stdin, a fake gh and a fresh HOME: the
// result, gh's calls, what auth login read, and the git identity it left.
func ghLogin(t *testing.T, env []string, args ...string) (result, []string, string, string) {
	t.Helper()
	d := t.TempDir()
	writeFile(t, filepath.Join(d, "bin", "gh"), `#!/usr/bin/env bash
printf '%s\n' "$*" >> "$D/gh.log"
case "$1 $2" in
  "auth login") cat > "$D/stdin"; exit "${STUB_LOGIN_RC:-0}" ;;
  "api repos/"*) echo "$STUB_PUSH"; exit "${STUB_API_RC:-0}" ;;
esac
exit 0
`, 0o755)
	os.MkdirAll(filepath.Join(d, "home"), 0o755)
	env = append([]string{"PATH=" + filepath.Join(d, "bin") + ":" + os.Getenv("PATH"), "D=" + d, "HOME=" + filepath.Join(d, "home")}, env...)
	r := run(t, d, "tok_SECRET\n", env, append([]string{filepath.Join(kit, "install", "gh-login.sh")}, args...)...)
	log, _ := os.ReadFile(filepath.Join(d, "gh.log"))
	stdin, _ := os.ReadFile(filepath.Join(d, "stdin"))
	id, _ := exec.Command("git", "config", "--file", filepath.Join(d, "home", ".gitconfig"), "--get-regexp", "^user\\.").Output()
	return r, strings.Split(strings.TrimRight(string(log), "\n"), "\n"), string(stdin), string(id)
}

// gh-login.sh signs gh in with the typed token (on gh's stdin only), sets up git over https with
// the agentic-squad identity, and only advises when the account cannot push: it never stops on it.
func TestRuleGhLoginSignsInAndOnlyAdvises(t *testing.T) {
	signIn := []string{"auth login --hostname github.com --with-token", "auth setup-git", "config set git_protocol https", "auth status"}
	r, calls, stdin, id := ghLogin(t, []string{"STUB_PUSH=true"}, "owner/repo")
	if r.rc != 0 || strings.Join(calls, "|") != strings.Join(append(signIn, "api repos/owner/repo --jq .permissions.push"), "|") ||
		stdin != "tok_SECRET" || id != "user.name agentic-squad\nuser.email agentic-squad@users.noreply.github.com\n" ||
		!strings.HasSuffix(r.out, "✅ GitHub signed in.\n") || strings.Contains(r.out, "⚠️") || strings.Contains(r.out+r.errOut, "tok_SECRET") {
		t.Errorf("owner path: %+v\ncalls %q\nstdin %q\nidentity %q", r, calls, stdin, id)
	}
	if r, calls, _, _ := ghLogin(t, nil); r.rc != 0 || strings.Join(calls, "|") != strings.Join(signIn, "|") || !strings.HasSuffix(r.out, "✅ GitHub signed in.\n") {
		t.Errorf("no repo: %+v %q", r, calls)
	}
	if r, calls, _, _ := ghLogin(t, []string{"STUB_LOGIN_RC=1"}, "owner/repo"); r.rc == 0 || strings.Contains(r.out, "✅") || len(calls) != 1 {
		t.Errorf("a failed sign-in goes on: %+v %q", r, calls)
	}
	for _, c := range [][]string{{"STUB_PUSH=false"}, {"STUB_PUSH=", "STUB_API_RC=1"}, {"STUB_PUSH=null"}} {
		r, calls, _, _ := ghLogin(t, c, "owner/repo")
		if r.rc != 0 || calls[len(calls)-1] != "api repos/owner/repo --jq .permissions.push" || !strings.HasSuffix(r.out, fmt.Sprintf(ghWarn, "owner/repo")+"\n✅ GitHub signed in.\n") {
			t.Errorf("cannot push (%q): %+v", c, r)
		}
	}
	for _, repo := range []string{"owner", "-x/repo", "a/b/c", "o/r;id", "./r", "../r", "o/.", "o/..", "o r/x"} {
		if r, calls, _, _ := ghLogin(t, []string{"STUB_PUSH=false"}, repo); r.rc != 0 || len(calls) != len(signIn) || strings.Contains(r.out, "⚠️") {
			t.Errorf("malformed repo %q is checked: %+v %q", repo, r, calls)
		}
	}
	if _, calls, _, _ := ghLogin(t, []string{"STUB_PUSH=true"}, "my.org_1/re-po.x"); len(calls) != len(signIn)+1 {
		t.Errorf("a well-formed repo is not checked: %q", calls)
	}
	// An identity already set is kept.
	d := t.TempDir()
	writeFile(t, filepath.Join(d, ".gitconfig"), "[user]\n\tname = Me\n\temail = me@example.com\n", 0o644)
	r, _, _, _ = ghLogin(t, []string{"HOME=" + d})
	if got := gitConfig(d); r.rc != 0 || got != "user.name=Me\nuser.email=me@example.com\n" {
		t.Errorf("the identity is not kept:\n%s", got)
	}
}

// --- install/glab-install.sh (#76) -----------------------------------------------------------

func glabArchive(t *testing.T, glab string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{"bin/glab": glab, "README.md": "readme\n"} {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// installGlab runs glab-install.sh's install_glab with its pin, the hashes given, and GLAB_BIN
// and GLAB_STAMP in the box (the stamp's folder absent).
func installGlab(t *testing.T, b *box, arch, amd, arm string, extra ...string) (result, string) {
	t.Helper()
	b.target = filepath.Join(b.dir, "usr", "local", "bin", "glab")
	os.MkdirAll(filepath.Dir(b.target), 0o755)
	stamp := filepath.Join(b.dir, "usr", "local", "share", "agentic-squad", "glab.version")
	src := read(t, "install/glab-install.sh")
	v := regexp.MustCompile(`(?m)^GLAB_VERSION="([0-9.]+)"$`).FindStringSubmatch(src)
	if v == nil {
		t.Fatal("no GLAB_VERSION pin")
	}
	script := fmt.Sprintf("set -euo pipefail\nGLAB_VERSION=%q; GLAB_SHA256_AMD64=%q; GLAB_SHA256_ARM64=%q; GLAB_BIN=%q; GLAB_STAMP=%q\n%s\ninstall_glab\n",
		v[1], amd, arm, b.target, stamp, fn(t, src, "install_glab"))
	return run(t, b.dir, "", b.env(arch, extra...), "-c", script), stamp
}

// glab-install.sh installs the pinned glab (checked before it is extracted), stamps what it
// installed, downloads nothing when the stamp and the binary say it is there, and changes
// nothing on any failure; it runs only as root, at top level, under set -e.
func TestRuleGlabInstallInstallsOnlyThePinnedGlab(t *testing.T) {
	src := read(t, "install/glab-install.sh")
	v := regexp.MustCompile(`(?m)^GLAB_VERSION="([0-9]+\.[0-9]+\.[0-9]+)"$`).FindStringSubmatch(src)
	pins := regexp.MustCompile(`(?m)^GLAB_SHA256_(AMD|ARM)64="([0-9a-f]{64})"$`).FindAllStringSubmatch(src, -1)
	if v == nil || len(pins) != 2 || pins[0][2] == pins[1][2] || !strings.Contains(src, "\nset -euo pipefail\n") ||
		!regexp.MustCompile(`(?m)^install_glab$`).MatchString(src) || !regexp.MustCompile(`(?m)^GLAB_BIN="/usr/local/bin/glab"$`).MatchString(src) {
		t.Fatal("glab-install.sh: the pins, set -euo pipefail or the top-level install_glab call is missing")
	}
	glab := "#!/bin/sh\necho glab " + v[1] + "\n"
	arch := glabArchive(t, glab)
	as := sum(arch)
	url := "https://gitlab.com/gitlab-org/cli/-/releases/v" + v[1] + "/downloads/glab_" + v[1] + "_linux_"
	installed := func(b *box, stamp, hash string) bool {
		got, err := os.ReadFile(b.target)
		st, _ := os.Stat(b.target)
		s, _ := os.ReadFile(stamp)
		return err == nil && string(got) == glab && st.Mode().Perm() == 0o755 && string(s) == v[1]+" "+hash+"\n"
	}
	for _, c := range []struct{ arch, amd, arm, url string }{{"x86_64", as, pins[1][2], url + "amd64.tar.gz"}, {"aarch64", pins[0][2], as, url + "arm64.tar.gz"}} {
		b := newBox(t, arch)
		r, stamp := installGlab(t, b, c.arch, c.amd, c.arm)
		if calls := b.curls(); r.rc != 0 || len(calls) != 1 || !strings.HasPrefix(calls[0], "-fsSL ") || !strings.HasSuffix(calls[0], " "+c.url) || !installed(b, stamp, as) || !b.tmpEmpty() {
			t.Errorf("%s: %+v, curl %q", c.arch, r, calls)
		}
		if r, _ := installGlab(t, b, c.arch, c.amd, c.arm); r.rc != 0 || r.out != "" || len(b.curls()) != 1 || exists(filepath.Join(b.dir, "path-glab.log")) {
			t.Errorf("%s re-run: %+v", c.arch, r)
		}
		for name, change := range map[string]func(){
			"another version in the stamp": func() { writeFile(t, stamp, "0.0.1 "+as+"\n", 0o644) },
			"another sha256 in the stamp":  func() { writeFile(t, stamp, v[1]+" "+strings.Repeat("a", 64)+"\n", 0o644) },
			"no binary":                    func() { os.Remove(b.target) },
		} {
			change()
			n := len(b.curls())
			if r, _ := installGlab(t, b, c.arch, c.amd, c.arm); r.rc != 0 || len(b.curls()) != n+1 || !installed(b, stamp, as) {
				t.Errorf("%s, %s: not installed again: %+v", c.arch, name, r)
			}
		}
	}
	b := newBox(t, arch)
	if r, stamp := installGlab(t, b, "aarch64", as, pins[1][2]); r.rc == 0 || !strings.Contains(r.errOut, "checksum mismatch") || exists(b.target) || exists(stamp) {
		t.Errorf("arm64 checked against the amd64 hash: %+v", r)
	}
	b = newBox(t, arch)
	if r, stamp := installGlab(t, b, "riscv64", as, as); r.rc == 0 || r.errOut != "Unsupported architecture: riscv64\n" || len(b.curls()) != 0 || exists(b.target) || exists(stamp) {
		t.Errorf("riscv64: %+v", r)
	}
	noGlab := glabArchive(t, "")
	{
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: "README.md", Mode: 0o644, Size: 1})
		tw.Write([]byte("x"))
		tw.Close()
		gz.Close()
		noGlab = buf.Bytes()
	}
	for _, c := range []struct {
		name, msg string
		fixture   []byte
		hash      string
		env       []string
	}{
		{"checksum mismatch", "checksum mismatch", arch, pins[0][2], nil},
		{"download failed", "download failed", arch, as, []string{"STUB_CURL_FAIL=1"}},
		{"no bin/glab", "no bin/glab in the archive", noGlab, sum(noGlab), nil},
	} {
		b := newBox(t, c.fixture)
		r, stamp := installGlab(t, b, "x86_64", c.hash, pins[1][2], c.env...)
		if r.rc == 0 || !strings.Contains(r.errOut, "glab v"+v[1]+": "+c.msg) || exists(b.target) || exists(stamp) || !b.tmpEmpty() {
			t.Errorf("%s: %+v", c.name, r)
		}
		writeFile(t, b.target, "old glab\n", 0o755)
		writeFile(t, stamp, "0.0.1 old\n", 0o644)
		r, _ = installGlab(t, b, "x86_64", c.hash, pins[1][2], c.env...)
		if s, _ := os.ReadFile(stamp); r.rc == 0 || fileSum(t, b.target) != sum([]byte("old glab\n")) || string(s) != "0.0.1 old\n" || !b.tmpEmpty() {
			t.Errorf("%s, an earlier glab: %+v", c.name, r)
		}
	}
	// Not root: one line, nothing downloaded.
	b = newBox(t, arch)
	writeFile(t, filepath.Join(b.dir, "bin", "id"), "#!/bin/sh\necho 1000\n", 0o755)
	if r := run(t, b.dir, "", b.env("x86_64"), filepath.Join(kit, "install", "glab-install.sh")); r.rc != 1 || r.errOut != "Run me as root.\n" || len(b.curls()) != 0 {
		t.Errorf("not root: %+v", r)
	}
	if !regexp.MustCompile(`(?m)^\[ "\$\(id -u\)" -eq 0 \] \|\| \{ echo "Run me as root\." >&2; exit 1; \}$`).MatchString(src) ||
		strings.Index(src, `"$(id -u)"`) > strings.Index(src, "\ninstall_glab\n") {
		t.Error("the root check must run at top level, before install_glab")
	}
}

// --- install/glab-login.sh (#76) -------------------------------------------------------------

// glabLogin runs glab-login.sh with args, token typed on stdin, a fake glab answering the token
// and project calls from STUB_TOK / STUB_PROJ (exit STUB_TOK_RC / STUB_PROJ_RC), and a fresh
// HOME: the result, glab's calls, what auth login read, the HOME.
func glabLogin(t *testing.T, token string, env []string, args ...string) (result, []string, string, string) {
	t.Helper()
	d := t.TempDir()
	writeFile(t, filepath.Join(d, "bin", "glab"), `#!/usr/bin/env bash
printf '%s\n' "$*" >> "$D/glab.log"
env >> "$D/glab.env"
case "$1 $2" in
  "auth login") cat > "$D/stdin"; mkdir -p "${XDG_CONFIG_HOME:-$HOME/.config}/glab-cli"; touch "${XDG_CONFIG_HOME:-$HOME/.config}/glab-cli/config.yml"; exit "${STUB_LOGIN_RC:-0}" ;;
esac
case "$*" in
  *personal_access_tokens/self) printf '%s' "$STUB_TOK"; exit "${STUB_TOK_RC:-0}" ;;
  *api/v4/projects/*) printf '%s' "$STUB_PROJ"; exit "${STUB_PROJ_RC:-0}" ;;
esac
exit 0
`, 0o755)
	home := filepath.Join(d, "home")
	os.MkdirAll(home, 0o755)
	env = append([]string{"PATH=" + filepath.Join(d, "bin") + ":" + os.Getenv("PATH"), "D=" + d, "HOME=" + home,
		`STUB_TOK={"scopes": ["api", "write_repository"]}`, `STUB_PROJ={"permissions": {"project_access": {"access_level": 30}}}`}, env...)
	r := run(t, d, token, env, append([]string{filepath.Join(kit, "install", "glab-login.sh")}, args...)...)
	log, _ := os.ReadFile(filepath.Join(d, "glab.log"))
	stdin, _ := os.ReadFile(filepath.Join(d, "stdin"))
	if e, _ := os.ReadFile(filepath.Join(d, "glab.env")); strings.Contains(string(e)+string(log), "tok_SECRET") {
		t.Errorf("the token is in glab's argv or env")
	}
	if strings.Contains(r.out+r.errOut, "tok_SECRET") {
		t.Errorf("the token is in the output")
	}
	var calls []string
	if len(log) > 0 {
		calls = strings.Split(strings.TrimRight(string(log), "\n"), "\n")
	}
	return r, calls, string(stdin), home
}

func gitConfig(home string) string {
	out, _ := exec.Command("git", "config", "--file", filepath.Join(home, ".gitconfig"), "--list").Output()
	return string(out)
}

// glab-login.sh signs glab in to the instance named by a checked https url, the token on glab's
// stdin only; git pushes through glab's credential helper with the agentic-squad identity; the
// token's scopes and its push access are advice, never a stop.
func TestRuleGlabLoginSignsInAndOnlyAdvises(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatal("glab-login.sh reads the token's scopes with python3")
	}
	login := "auth login --hostname %s --stdin --git-protocol https --api-protocol https"
	r, calls, stdin, home := glabLogin(t, "tok_SECRET\n", nil, "grp/sub/proj", "https://gitlab.example.com:8443/gl/")
	want := []string{fmt.Sprintf(login, "gitlab.example.com:8443"),
		"api --hostname gitlab.example.com:8443 https://gitlab.example.com:8443/gl/api/v4/personal_access_tokens/self",
		"api --hostname gitlab.example.com:8443 https://gitlab.example.com:8443/gl/api/v4/projects/grp%2Fsub%2Fproj"}
	if r.rc != 0 || strings.Join(calls, "|") != strings.Join(want, "|") || stdin != "tok_SECRET" ||
		!strings.HasPrefix(r.out, "GitLab: https://gitlab.example.com:8443/gl (host gitlab.example.com:8443)\n") ||
		!strings.HasSuffix(r.out, "✅ GitLab signed in: gitlab.example.com:8443.\n") || strings.Contains(r.out, "⚠️") {
		t.Errorf("a self-hosted instance: %+v\n%q\n%q", r, calls, stdin)
	}
	if got := gitConfig(home); got != "credential.https://gitlab.example.com:8443.helper=\ncredential.https://gitlab.example.com:8443.helper=!glab auth git-credential\n"+
		"user.name=agentic-squad\nuser.email=agentic-squad@users.noreply.gitlab.example.com\n" {
		t.Errorf("git config:\n%s", got)
	}
	for p, mode := range map[string]os.FileMode{".config/glab-cli": 0o700, ".config/glab-cli/config.yml": 0o600} {
		if st, err := os.Stat(filepath.Join(home, p)); err != nil || st.Mode().Perm() != mode {
			t.Errorf("%s: not %o", p, mode)
		}
	}
	for _, url := range []string{"", "https://gitlab.com", "https://gitlab.com/"} {
		args := []string{"grp/proj"}
		if url != "" {
			args = append(args, url)
		}
		if r, calls, _, _ := glabLogin(t, "tok_SECRET\n", nil, args...); r.rc != 0 || len(calls) == 0 || calls[0] != fmt.Sprintf(login, "gitlab.com") {
			t.Errorf("url %q: %+v %q", url, r, calls)
		}
	}
	for _, url := range []string{"http://gitlab.com", "gitlab.com", "https://gitlab.com:0", "https://gitlab.com:65536", "https://gitlab.com/a b", "https://user@gitlab.com", "https://gitlab.com/?x"} {
		r, calls, _, _ := glabLogin(t, "tok_SECRET\n", nil, "grp/proj", url)
		if r.rc != 2 || !strings.Contains(r.errOut, "Invalid GitLab url: "+url+" (") || len(calls) != 0 {
			t.Errorf("url %q: %+v %q", url, r, calls)
		}
	}
	if r, calls, _, home := glabLogin(t, "\n", nil, "grp/proj"); r.rc != 1 || r.errOut != "No token given: nothing was signed in.\n" || len(calls) != 0 || gitConfig(home) != "" {
		t.Errorf("an empty token: %+v %q", r, calls)
	}
	if r, calls, _, home := glabLogin(t, "tok_SECRET\n", []string{"STUB_LOGIN_RC=1"}, "grp/proj", "https://gitlab.example.com"); r.rc != 1 ||
		r.errOut != "❌ glab could not sign in to gitlab.example.com.\n" || len(calls) != 1 || gitConfig(home) != "" {
		t.Errorf("a failed sign-in: %+v %q", r, calls)
	}
	warn := func(env ...string) string {
		r, _, _, _ := glabLogin(t, "tok_SECRET\n", env, "grp/sub/proj")
		if r.rc != 0 || !strings.HasSuffix(r.out, "✅ GitLab signed in: gitlab.com.\n") {
			t.Errorf("%q: %+v", env, r)
		}
		var w []string
		for _, l := range strings.Split(r.out, "\n") {
			if strings.HasPrefix(l, "⚠️") {
				w = append(w, strings.SplitN(l, ":", 2)[0])
			}
		}
		return strings.Join(w, "|")
	}
	cannot := "⚠️  This token cannot push to grp/sub/proj, or the check failed"
	for _, c := range []struct {
		env  []string
		want string
	}{
		{[]string{`STUB_TOK={"scopes": ["read_api"]}`}, "⚠️  This token lacks api, write_repository"},
		{[]string{`STUB_TOK={"scopes": ["api"]}`}, "⚠️  This token lacks write_repository"},
		{[]string{`STUB_TOK={"scopes": ["api", "write_repository", "sudo", "read_user"]}`}, "⚠️  This token has scopes the squad does not need"},
		{[]string{"STUB_TOK_RC=1"}, "⚠️  Could not read this token's scopes"},
		{[]string{`STUB_TOK={"id": 1}`}, "⚠️  Could not read this token's scopes"},
		{[]string{"STUB_PROJ_RC=1"}, cannot},
		{[]string{`STUB_PROJ={"permissions": {"project_access": {"access_level": 20}}}`}, cannot},
		{[]string{`STUB_PROJ={"permissions": {}}`}, cannot},
		{[]string{`STUB_PROJ={"permissions": {"project_access": null, "group_access": {"access_level": 40}}}`}, ""},
		{[]string{`STUB_PROJ={"permissions": {"project_access": {"access_level": 20}, "group_access": {"access_level": 30}}}`}, ""},
	} {
		if got := warn(c.env...); got != c.want {
			t.Errorf("%q: warnings %q, want %q", c.env, got, c.want)
		}
	}
	// A project path the checks cannot use: no project call, the token call still runs.
	for _, p := range []string{"", "proj", "-x/proj", "grp/../proj", "grp/proj;id"} {
		r, calls, _, _ := glabLogin(t, "tok_SECRET\n", nil, p)
		if r.rc != 0 || len(calls) != 2 || strings.Contains(r.out, "⚠️  This token cannot push") {
			t.Errorf("project %q: %+v %q", p, r, calls)
		}
	}
	// An identity already set is kept.
	d := t.TempDir()
	writeFile(t, filepath.Join(d, ".gitconfig"), "[user]\n\tname = Me\n\temail = me@example.com\n", 0o644)
	r, _, _, _ = glabLogin(t, "tok_SECRET\n", []string{"HOME=" + d}, "grp/proj")
	if got := gitConfig(d); r.rc != 0 || !strings.Contains(got, "user.name=Me\nuser.email=me@example.com\n") || strings.Contains(got, "agentic-squad") {
		t.Errorf("the identity is not kept:\n%s", got)
	}
}

// --- every script ----------------------------------------------------------------------------

// scripts is every tracked *.sh directly in install/, squad/ and scripts/, with its index mode.
func scripts(t *testing.T) map[string]string {
	t.Helper()
	out, err := exec.Command("git", "-C", kit, "ls-files", "-s", "--", "install", "squad", "scripts").Output()
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.SplitN(l, "\t", 2)
		if len(f) == 2 && strings.HasSuffix(f[1], ".sh") && strings.Count(f[1], "/") == 1 {
			m[f[1]] = strings.Fields(f[0])[0]
		}
	}
	return m
}

// #86: every script of install/, squad/ and scripts/ is 100755 in the git index, the mode a
// release ships (a Permission denied otherwise), starts with #!/usr/bin/env bash, and parses.
func TestRuleEveryScriptIsExecutableBash(t *testing.T) {
	s := scripts(t)
	for _, dir := range []string{"install/", "squad/", "scripts/"} {
		n := 0
		for p := range s {
			if strings.HasPrefix(p, dir) {
				n++
			}
		}
		if n == 0 {
			t.Errorf("no script tracked in %s", dir)
		}
	}
	for p, mode := range s {
		if mode != "100755" {
			t.Errorf("%s is %s in the git index, not 100755", p, mode)
		}
		if !strings.HasPrefix(read(t, p), "#!/usr/bin/env bash\n") {
			t.Errorf("%s does not start with #!/usr/bin/env bash", p)
		}
		if out, err := exec.Command("bash", "-n", filepath.Join(kit, p)).CombinedOutput(); err != nil {
			t.Errorf("bash -n %s: %v\n%s", p, err, out)
		}
	}
}
