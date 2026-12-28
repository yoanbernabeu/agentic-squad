//go:build upgrade

package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

const source = "yoanbernabeu/agentic-squad"

// newVersion is the release this kit plays in the tests: its binary, built from this repo, is
// served by a fake release (SQUAD_BIN_FROM), checked against its SHA256SUMS as a real one.
const newVersion = "v9.9.9"

// The released kits proven to update to this one in one step (update.sh check, then apply, then
// a sync). v0.28.0 is the oldest whose update fetches the new kit's binary itself; v0.27.0 and
// v0.20.0 are from before the binary: their update copies the new kit with the binary that the
// new kit's render.py fetched for its check. (Every update.sh since v0.1.0 checks a new kit with
// that same render.py call; kits older than v0.20.0 are not run here.)
var released = []string{"v0.29.0", "v0.28.1", "v0.28.0", "v0.27.0", "v0.20.0"}

var cache struct {
	sync.Mutex
	dir  string
	kits map[string]string
}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "upgrade-cache-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cache.dir, cache.kits = dir, map[string]string{}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func need(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"python3", "bash", "git", "tar", "sha256sum", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is needed (the upgrade proofs are never skipped): %v", tool, err)
		}
	}
	if out, err := exec.Command("python3", "-c", "import yaml").CombinedOutput(); err != nil {
		t.Fatalf("python3 with PyYAML is needed (the released kits run it): %v\n%s", err, out)
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Fatalf("the kit's binaries are built for linux and darwin, not %s", runtime.GOOS)
	}
}

func get(t *testing.T, url string) []byte {
	t.Helper()
	var last error
	for i := 0; i < 3; i++ {
		resp, err := http.Get(url)
		if err == nil {
			b, rerr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if rerr == nil && resp.StatusCode == http.StatusOK {
				return b
			}
			err = fmt.Errorf("%s: HTTP %d %v", url, resp.StatusCode, rerr)
		}
		last = err
		time.Sleep(time.Duration(i+1) * 2 * time.Second)
	}
	t.Fatalf("download: %v", last)
	return nil
}

// releasedKit is the kit of a release, as GitHub serves it to update.sh: a folder, extracted
// once and shared (read only: copy it).
func releasedKit(t *testing.T, tag string) string {
	t.Helper()
	cache.Lock()
	defer cache.Unlock()
	if dir, ok := cache.kits[tag]; ok {
		return dir
	}
	dir := filepath.Join(cache.dir, tag)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(cache.dir, tag+".tar.gz")
	if err := os.WriteFile(archive, get(t, "https://codeload.github.com/"+source+"/tar.gz/"+tag), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("tar", "-xzf", archive, "-C", dir, "--strip-components=1").CombinedOutput(); err != nil {
		t.Fatalf("tar: %v\n%s", err, out)
	}
	cache.kits[tag] = dir
	return dir
}

func cp(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cp", "-R", src, dst).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v\n%s", err, out)
	}
}

// thisKit is this repo as GitHub would serve it: its files, without bin/.
func thisKit(t *testing.T, dst string) string {
	t.Helper()
	root := repoRoot(t)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"squad", "templates", "install", "docs", "examples", "README.md"} {
		cp(t, filepath.Join(root, d), filepath.Join(dst, d))
	}
	return dst
}

// fakeRelease is the release newVersion of this kit: its binary built from this repo, archived
// as release-build.sh does for this platform, with its SHA256SUMS (tampered: the archive no
// longer matches).
func fakeRelease(t *testing.T, tampered bool) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(t.TempDir(), "squad")
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-X main.version="+newVersion, "-o", bin, "./cmd/squad")
	build.Dir = repoRoot(t)
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "squad", Mode: 0o755, Size: int64(len(b)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write(b)
	_ = tw.Close()
	_ = gz.Close()
	name := fmt.Sprintf("squad_%s_%s_%s.tar.gz", newVersion, runtime.GOOS, runtime.GOARCH)
	sum := sha256.Sum256(buf.Bytes())
	if tampered {
		buf.WriteString("tampered")
	}
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(fmt.Sprintf("%x  %s\n", sum, name)), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The fake forge: gh logs each call (one line per argument, then ---END---) in $GH_LOG and
// answers an issue view with an open issue, anything else with an empty list. orca-ide answers
// with no bots and no automations (an unprefixed squad never calls it).
const fakeGh = `#!/usr/bin/env bash
{ for a in "$@"; do printf '%s\n' "$a"; done; echo ---END---; } >> "$GH_LOG"
case "$1 $2" in
  "issue view") echo '{"number": 3, "title": "A topic", "body": "Body.", "state": "OPEN", "labels": [{"name": "factory:intake"}], "comments": []}' ;;
  "label create") ;;
  *) echo '[]' ;;
esac
`

const fakeOrca = `#!/usr/bin/env bash
echo '{"result": {"bots": [], "automations": []}}'
`

// server is one machine: HOME with the kit in ~/agentic-squad, the repo's clone, the Orca bots
// of the squad (folders), fake gh and orca-ide first in PATH.
type server struct {
	t                       *testing.T
	home, kit, clone, ghLog string
	env                     []string
}

var bots = []string{"foreman", "discovery", "po", "spec", "spec-review", "gatekeeper", "tests", "dev", "review", "release"}

func newServer(t *testing.T, tag, newKit, release string) *server {
	t.Helper()
	root := t.TempDir()
	s := &server{t: t, home: filepath.Join(root, "home"), ghLog: filepath.Join(root, "gh.log")}
	s.kit = filepath.Join(s.home, "agentic-squad")
	fake := filepath.Join(root, "fake")
	for _, d := range []string{s.home, fake} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"gh": fakeGh, "orca-ide": fakeOrca} {
		if err := os.WriteFile(filepath.Join(fake, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, b := range bots {
		if err := os.MkdirAll(filepath.Join(s.home, ".orca", "bots", b), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var env []string
	for _, kv := range os.Environ() {
		switch strings.SplitN(kv, "=", 2)[0] {
		case "HOME", "PATH", "SQUAD_HOME", "KIT_FROM", "KIT_VERSION", "KIT_SOURCE", "SQUAD_BIN_FROM", "GH_LOG", "ORCA_BOTS_DIR":
		default:
			env = append(env, kv)
		}
	}
	s.env = append(env, "HOME="+s.home, "PATH="+fake+string(os.PathListSeparator)+os.Getenv("PATH"), "GH_LOG="+s.ghLog,
		"KIT_FROM="+newKit, "KIT_VERSION="+newVersion, "SQUAD_BIN_FROM="+release, "PYTHONDONTWRITEBYTECODE=1")

	// The released kit, installed as the install skill does (its binary, from its release).
	cp(t, releasedKit(t, tag), s.kit)
	if err := os.WriteFile(filepath.Join(s.kit, ".kit-version"), []byte(tag+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.kit, "install", "squad-binary.sh")); err == nil {
		// The released binary itself, from GitHub (no SQUAD_BIN_FROM): checked against its SHA256SUMS.
		rc, out := s.runEnv([]string{"SQUAD_BIN_FROM="}, "bash", filepath.Join(s.kit, "install", "squad-binary.sh"), tag)
		if rc != 0 || s.version(s.kit) != tag {
			t.Fatalf("%s's binary: rc %d\n%s", tag, rc, out)
		}
	}

	// The repo: a bare origin and its clone, with the released kit's own template profile.
	origin := filepath.Join(root, "origin.git")
	s.clone = filepath.Join(s.home, "projects", "shop")
	s.git(root, "init", "-q", "--bare", "-b", "main", origin)
	s.git(root, "clone", "-q", origin, s.clone)
	cp(t, filepath.Join(s.kit, "templates", ".factory"), filepath.Join(s.clone, ".factory"))
	profile := filepath.Join(s.clone, ".factory", "project.yaml")
	b, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(b), "repo: your-org/your-repo", "repo: acme/shop", 1)
	if text == string(b) {
		t.Fatalf("%s's template profile has no 'repo: your-org/your-repo'", tag)
	}
	if err := os.WriteFile(profile, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	s.git(s.clone, "add", "-A")
	s.git(s.clone, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "profile")
	s.git(s.clone, "push", "-q", "-u", "origin", "main")
	return s
}

func (s *server) git(dir string, args ...string) {
	s.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(s.envOr(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		s.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func (s *server) envOr() []string {
	if s.env == nil {
		return os.Environ()
	}
	return s.env
}

// run runs a command on the server: its exit code and output (stdout then stderr, merged).
func (s *server) run(name string, args ...string) (int, string) {
	s.t.Helper()
	return s.runEnv(nil, name, args...)
}

func (s *server) runEnv(extra []string, name string, args ...string) (int, string) {
	s.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = s.home
	cmd.Env = append(append([]string{}, s.env...), extra...)
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0, string(out)
	case errors.As(err, &ee):
		return ee.ExitCode(), string(out)
	}
	s.t.Fatalf("%s: %v", name, err)
	return 0, ""
}

func (s *server) version(kit string) string {
	out, err := exec.Command(filepath.Join(kit, "bin", "squad"), "version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// calls is what gh was called with since the last call of calls.
func (s *server) calls() string {
	b, _ := os.ReadFile(s.ghLog)
	_ = os.Remove(s.ghLog)
	return string(b)
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (s *server) squadHome() string { return filepath.Join(s.home, ".squad") }

// precheck is the precheck of the rendered automation name in the squad's home.
func (s *server) precheck(name string) string {
	s.t.Helper()
	b, err := os.ReadFile(filepath.Join(s.squadHome(), "automations.yaml"))
	if err != nil {
		s.t.Fatal(err)
	}
	var doc struct {
		Automations []struct{ Name, Precheck string }
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		s.t.Fatal(err)
	}
	for _, a := range doc.Automations {
		if a.Name == name {
			return a.Precheck
		}
	}
	s.t.Fatalf("no automation %q in the squad's home", name)
	return ""
}

// tree is every file of dir with its mode and sha256, sorted: to compare.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		b, _ := os.ReadFile(p)
		lines = append(lines, fmt.Sprintf("%s %s %x", rel, info.Mode(), sha256.Sum256(b)))
		return nil
	})
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

// A bot's forge calls, as its SOUL or its precheck writes them: their exit codes and what gh
// was called with. Each is run once, in order.
type botCalls struct {
	rc    []int
	calls []string
}

func (s *server) botCalls(cmds ...[]string) botCalls {
	s.t.Helper()
	var c botCalls
	s.calls()
	for _, cmd := range cmds {
		rc, out := s.run(cmd[0], cmd[1:]...)
		if strings.Contains(out, "No such file") || strings.Contains(out, "not found") {
			s.t.Errorf("%s: %s", strings.Join(cmd, " "), out)
		}
		c.rc = append(c.rc, rc)
		c.calls = append(c.calls, s.calls())
	}
	return c
}

// TestReleasedKitsUpdateToThisOne: from each released kit with a squad rendered and applied,
// `update.sh check` then `update.sh apply` (the released kit's own update.sh, which reaches this
// kit through its squad/render.py and install/squad-binary.sh), then a sync with this kit's
// render.sh and apply.sh. All along, the bots' forge calls keep working and keep calling gh the
// same way: the old SOUL's `python3 <home>/forge.py` between the update and the sync, and after
// the sync both the new command and the old one a live session may still hold. This kit has no
// CHANGELOG.md (#134 AC15): neither command prints a "What's new".
func TestReleasedKitsUpdateToThisOne(t *testing.T) {
	need(t)
	release := fakeRelease(t, false)
	for _, tag := range released {
		t.Run(tag, func(t *testing.T) {
			t.Parallel()
			newKit := thisKit(t, filepath.Join(t.TempDir(), "new"))
			s := newServer(t, tag, newKit, release)
			home := s.squadHome()

			// 1. The squad, rendered and applied by the released kit.
			if rc, out := s.run("bash", filepath.Join(s.kit, "squad", "render.sh"), s.clone); rc != 0 {
				t.Fatalf("%s render.sh: rc %d\n%s", tag, rc, out)
			}
			if rc, out := s.runEnv([]string{"SQUAD_HOME=" + home}, "bash", filepath.Join(s.kit, "squad", "apply.sh")); rc != 0 || !strings.Contains(out, "Squad applied to acme/shop.") {
				t.Fatalf("%s apply.sh: rc %d\n%s", tag, rc, out)
			}
			soul, _ := os.ReadFile(filepath.Join(s.home, ".orca", "bots", "dev", "SOUL.md"))
			if !strings.Contains(string(soul), "python3 "+home+"/forge.py ") {
				t.Fatalf("%s: the installed dev SOUL does not call python3 <home>/forge.py", tag)
			}
			oldPre := s.precheck("Qualify new topics")
			oldCmds := [][]string{
				{"python3", home + "/forge.py", "issue-view", "-R", "acme/shop", "3"},
				{"python3", home + "/forge.py", "comments", "-R", "acme/shop", "issue", "3"},
				{"bash", "-c", oldPre},
			}
			before := s.botCalls(oldCmds...)
			if before.rc[0] != 0 || before.rc[1] != 0 || !strings.Contains(before.calls[0], "issue\nview\n3\n") {
				t.Fatalf("%s: the released kit's own forge calls do not work: %v\n%v", tag, before.rc, before.calls)
			}

			// 2. update.sh check: reports, changes nothing in the installed kit.
			installed := tree(t, s.kit)
			rc, out := s.run("bash", filepath.Join(s.kit, "squad", "update.sh"), "check")
			if rc != 0 || !strings.Contains(out, "UPDATE AVAILABLE") {
				t.Fatalf("%s update.sh check: rc %d\n%s", tag, rc, out)
			}
			if strings.Contains(out, "What's new") {
				t.Errorf("#134 AC15: %s update.sh check prints a What's new:\n%s", tag, out)
			}
			if tree(t, s.kit) != installed {
				t.Fatalf("%s: update.sh check changed the installed kit", tag)
			}

			// 3. update.sh apply: this kit installed, with its binary; the old one kept aside.
			rc, out = s.run("bash", filepath.Join(s.kit, "squad", "update.sh"), "apply")
			named := newVersion
			if tag == "v0.27.0" || tag == "v0.20.0" {
				named = "local" // their KIT_FROM never names a release; a download names the latest tag
			}
			if rc != 0 || !strings.Contains(out, "UPDATED to "+named+".") {
				t.Fatalf("%s update.sh apply: rc %d\n%s", tag, rc, out)
			}
			if strings.Contains(out, "What's new") {
				t.Errorf("#134 AC15: %s update.sh apply prints a What's new:\n%s", tag, out)
			}
			if v := s.version(s.kit); v != newVersion {
				t.Fatalf("%s: after the update the kit's binary is %q, not %s", tag, v, newVersion)
			}
			if backups, _ := filepath.Glob(s.kit + ".bak-*"); len(backups) != 1 || tree(t, backups[0]) != installed {
				t.Fatalf("%s: the released kit is not kept whole next to the new one (%v)", tag, backups)
			}

			// 4. Between the update and the sync: the installed bots still run the old SOULs and the
			// old prechecks, on the home the released kit rendered. Nothing changed for them.
			between := s.botCalls(oldCmds...)
			if fmt.Sprint(between) != fmt.Sprint(before) {
				t.Errorf("%s: between the update and the sync, the old forge calls changed:\nbefore %v\nafter  %v", tag, before, between)
			}

			// 5. The sync, as the foreman runs it: this kit's render.sh and apply.sh, by path.
			if rc, out := s.run("bash", filepath.Join(s.kit, "squad", "render.sh")); rc != 0 || !strings.Contains(out, "Rendered 10 bots for acme/shop") {
				t.Fatalf("%s sync, render.sh: rc %d\n%s", tag, rc, out)
			}
			if rc, out := s.runEnv([]string{"SQUAD_HOME=" + home}, "bash", filepath.Join(s.kit, "squad", "apply.sh")); rc != 0 || !strings.Contains(out, "Squad applied to acme/shop.") {
				t.Fatalf("%s sync, apply.sh: rc %d\n%s", tag, rc, out)
			}
			soul, _ = os.ReadFile(filepath.Join(s.home, ".orca", "bots", "dev", "SOUL.md"))
			if !strings.Contains(string(soul), home+"/bin/squad forge ") || strings.Contains(string(soul), "forge.py") {
				t.Errorf("%s: after the sync the dev SOUL does not call <home>/bin/squad forge only", tag)
			}
			if v := s.version(home); v != newVersion {
				t.Errorf("%s: the squad's home has binary %q, not %s", tag, v, newVersion)
			}
			// The home's forge.py is now this kit's: it hands the old command to <home>/bin/squad.
			if shim, _ := os.ReadFile(filepath.Join(newKit, "squad", "forge.py")); tree(t, home) == "" ||
				string(mustRead(t, filepath.Join(home, "forge.py"))) != string(shim) {
				t.Errorf("%s: after the sync the home's forge.py is not this kit's hand-over to the binary", tag)
			}

			// 6. After the sync: the new commands, and the old one a live session may still hold,
			// call gh as the released kit did.
			newPre := s.precheck("Qualify new topics")
			if !strings.HasPrefix(newPre, home+"/bin/squad forge issue-take ") {
				t.Errorf("%s: the new precheck is %q", tag, newPre)
			}
			after := s.botCalls(
				[]string{home + "/bin/squad", "forge", "issue-view", "-R", "acme/shop", "3"},
				[]string{home + "/bin/squad", "forge", "comments", "-R", "acme/shop", "issue", "3"},
				[]string{"bash", "-c", newPre},
			)
			live := s.botCalls(oldCmds[:2]...)
			for i := 0; i < 2; i++ {
				if after.rc[i] != before.rc[i] || after.calls[i] != before.calls[i] {
					t.Errorf("%s: %s after the sync: rc %d, gh calls\n%s\nbefore: rc %d\n%s", tag, oldCmds[i][2], after.rc[i], after.calls[i], before.rc[i], before.calls[i])
				}
				if live.rc[i] != before.rc[i] || live.calls[i] != before.calls[i] {
					t.Errorf("%s: the old command %s after the sync: rc %d, gh calls\n%s", tag, oldCmds[i][2], live.rc[i], live.calls[i])
				}
			}
			if after.rc[2] != before.rc[2] {
				t.Errorf("%s: the Qualify precheck exits %d after the sync, %d before (gh: %s)", tag, after.rc[2], before.rc[2], after.calls[2])
			}

			// 7. The scripts the foreman's SOUL and the docs call by path: each hands over to the
			// binary, which answers as it does when called directly.
			for _, c := range [][]string{{"update.sh", "update", "check"}, {"agents.sh", "agents", "bogus"}, {"board-web.sh", "board-web", "status"}} {
				rc, out := s.runEnv([]string{"SQUAD_HOME=" + home}, "bash", filepath.Join(s.kit, "squad", c[0]), c[2])
				wrc, want := s.runEnv([]string{"SQUAD_HOME=" + home}, filepath.Join(s.kit, "bin", "squad"), c[1], "--kit", s.kit, "--", c[2])
				if rc != wrc || out != want || strings.Contains(out, "no working squad binary") {
					t.Errorf("%s: squad/%s %s: rc %d %q; the binary: rc %d %q", tag, c[0], c[2], rc, out, wrc, want)
				}
			}
			if rc, out := s.run("bash", filepath.Join(s.kit, "squad", "update.sh"), "check"); rc != 0 || !strings.Contains(out, "UP TO DATE") {
				t.Errorf("%s: update.sh check after the update: rc %d\n%s", tag, rc, out)
			}
		})
	}
}

// TestAFailedUpdateChangesNothing: a released kit updating to this one, with a release whose
// archive does not match its SHA256SUMS, or with no binary at all for this platform: check or
// apply stops, the installed kit and the squad stay as they were, and the bots keep working.
func TestAFailedUpdateChangesNothing(t *testing.T) {
	need(t)
	for _, c := range []struct{ name, tag string }{
		{"tampered", "v0.29.0"}, {"tampered", "v0.28.0"}, {"no binary", "v0.29.0"}, {"no binary", "v0.27.0"},
	} {
		t.Run(c.tag+" "+c.name, func(t *testing.T) {
			t.Parallel()
			release := t.TempDir() // no binary: an empty release
			if c.name == "tampered" {
				release = fakeRelease(t, true)
			}
			newKit := thisKit(t, filepath.Join(t.TempDir(), "new"))
			s := newServer(t, c.tag, newKit, release)
			home := s.squadHome()
			if rc, out := s.run("bash", filepath.Join(s.kit, "squad", "render.sh"), s.clone); rc != 0 {
				t.Fatalf("render.sh: rc %d\n%s", rc, out)
			}
			kit, squad := tree(t, s.kit), tree(t, home)
			for _, mode := range []string{"check", "apply"} {
				rc, out := s.run("bash", filepath.Join(s.kit, "squad", "update.sh"), mode)
				if rc == 0 || strings.Contains(out, "UPDATED") || strings.Contains(out, "UPDATE AVAILABLE") {
					t.Errorf("%s: rc %d\n%s", mode, rc, out)
				}
				if !strings.Contains(out, "SHA256SUMS") && !strings.Contains(out, "no squad binary") {
					t.Errorf("%s: the reason is not said:\n%s", mode, out)
				}
				if tree(t, s.kit) != kit || tree(t, home) != squad {
					t.Errorf("%s: a failed update changed the kit or the squad", mode)
				}
				if backups, _ := filepath.Glob(s.kit + ".*"); len(backups) != 0 {
					t.Errorf("%s: left %v", mode, backups)
				}
			}
			if rc, out := s.run("python3", home+"/forge.py", "issue-view", "-R", "acme/shop", "3"); rc != 0 {
				t.Errorf("the bots' forge calls broke: rc %d\n%s", rc, out)
			}
		})
	}
}
