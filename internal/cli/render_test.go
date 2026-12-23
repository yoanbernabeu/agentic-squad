package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func kitRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// clone is a clone of a repo holding .factory/project.yaml (the profile given): its path.
func clone(t *testing.T, profile string) string {
	t.Helper()
	root := t.TempDir()
	origin, work := filepath.Join(root, "origin.git"), filepath.Join(root, "clone")
	git(t, root, "init", "-q", "--bare", origin)
	git(t, root, "clone", "-q", origin, work)
	if err := os.MkdirAll(filepath.Join(work, ".factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".factory", "project.yaml"), []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, work, "add", ".")
	git(t, work, "commit", "-q", "-m", "profile")
	git(t, work, "push", "-q", "origin", "HEAD")
	return work
}

const profile = "repo: acme/shop\nproduct: Shop\nowner: Alex\nlanguage: English\nagent: claude\nmodel: m\ncommands: {test: t}\n"

func renderSh(t *testing.T, a RenderArgs) (int, string, string) {
	t.Helper()
	a.Source = kitRoot(t)
	if a.Kit == "" {
		a.Kit = "/kit"
	}
	a.Now = func() time.Time { return time.Date(2026, 12, 23, 10, 11, 12, 0, time.UTC) }
	var out, errb bytes.Buffer
	rc := Render(a, &out, &errb)
	return rc, out.String(), errb.String()
}

// No SQUAD_HOME: an unprefixed squad goes to ~/.squad, a prefixed one to ~/.squad-<prefix>; the
// clone is written in the home, and the last line says how to apply.
func TestRenderShPicksTheProfilesHome(t *testing.T) {
	for _, c := range []struct{ extra, home string }{{"", ".squad"}, {"bot_prefix: ld\n", ".squad-ld"}} {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("SQUAD_HOME", "")
		cl := clone(t, profile+c.extra)
		rc, out, errb := renderSh(t, RenderArgs{Clone: cl})
		want := filepath.Join(home, c.home)
		if rc != 0 || errb != "" || !strings.HasSuffix(out, "Next: SQUAD_HOME="+want+" /kit/squad/apply.sh\n") {
			t.Fatalf("rc %d, stdout %q, stderr %q", rc, out, errb)
		}
		if got, _ := os.ReadFile(filepath.Join(want, "clone")); string(got) != cl+"\n" {
			t.Errorf("clone file: %q", got)
		}
		entries, _ := os.ReadDir(home)
		if len(entries) != 1 {
			t.Errorf("HOME holds %d entries, want only %s", len(entries), c.home)
		}
		// Again, with no argument: the clone named in ~/.squad/clone (only for an unprefixed squad).
		if c.extra == "" {
			if rc, _, errb := renderSh(t, RenderArgs{}); rc != 0 {
				t.Errorf("no argument: rc %d, %s", rc, errb)
			}
		}
	}
}

func TestRenderShWithSquadHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sq := filepath.Join(t.TempDir(), "sq")
	t.Setenv("SQUAD_HOME", sq)
	cl := clone(t, profile+"bot_prefix: ld\n")
	if rc, out, errb := renderSh(t, RenderArgs{Clone: cl}); rc != 0 || !strings.HasSuffix(out, "Next: SQUAD_HOME="+sq+" /kit/squad/apply.sh\n") {
		t.Fatalf("rc %d, %q, %q", rc, out, errb)
	}
	// No argument: the clone named in $SQUAD_HOME/clone.
	if rc, _, errb := renderSh(t, RenderArgs{}); rc != 0 {
		t.Fatalf("rc %d, %q", rc, errb)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Errorf("HOME got %d entries", len(entries))
	}
}

func TestRenderShNeedsAClone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SQUAD_HOME", "")
	for _, c := range []string{"", t.TempDir()} {
		rc, out, errb := renderSh(t, RenderArgs{Clone: c})
		if rc != 1 || out != "" || errb != "render.sh: give the path of the repo clone\n" {
			t.Errorf("%q: rc %d, %q, %q", c, rc, out, errb)
		}
	}
}

// A prefixed squad an older kit rendered into ~/.squad moves to its own home, and ~/.squad
// becomes a link to it; a second render moves nothing.
func TestRenderShMovesAPrefixedSquadToItsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SQUAD_HOME", "")
	cl := clone(t, profile+"bot_prefix: ld\n")
	old, own := filepath.Join(home, ".squad"), filepath.Join(home, ".squad-ld")
	if rc, _, errb := renderSh(t, RenderArgs{Clone: cl, Out: ""}); rc != 0 {
		t.Fatal(errb)
	}
	// Make it look like an older kit's: the home in ~/.squad, with a file of the owner's.
	if err := os.Rename(own, old); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(old, "mine"), []byte("x"), 0o644)
	rc, out, errb := renderSh(t, RenderArgs{Clone: cl})
	if rc != 0 || !strings.HasPrefix(out, "Moved "+old+" to "+own+" (this squad's own home).\n") {
		t.Fatalf("rc %d, %q, %q", rc, out, errb)
	}
	if target, err := os.Readlink(old); err != nil || target != own {
		t.Errorf("~/.squad: %s, %v", target, err)
	}
	if _, err := os.Stat(filepath.Join(own, "mine")); err != nil {
		t.Errorf("the owner's file did not move")
	}
	if rc, out, _ := renderSh(t, RenderArgs{Clone: cl}); rc != 0 || strings.Contains(out, "Moved") {
		t.Errorf("second render: rc %d, %q", rc, out)
	}
	// Its own home already there: ~/.squad goes to a dated backup.
	_ = os.Remove(old)
	if err := os.Mkdir(old, 0o755); err != nil {
		t.Fatal(err)
	}
	src, _ := os.ReadFile(filepath.Join(own, "project.yaml"))
	_ = os.WriteFile(filepath.Join(old, "project.yaml"), src, 0o644)
	rc, out, errb = renderSh(t, RenderArgs{Clone: cl})
	backup := old + ".bak-20261223-101112"
	if rc != 0 || !strings.HasPrefix(out, "Moved "+old+" to "+backup+": this squad's own home "+own+" already exists.\n") {
		t.Fatalf("rc %d, %q, %q", rc, out, errb)
	}
}

// An unprefixed squad needs ~/.squad itself: a link left by a migration goes, never its target.
func TestRenderShRemovesALinkForAnUnprefixedSquad(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SQUAD_HOME", "")
	other := filepath.Join(home, ".squad-x")
	_ = os.Mkdir(other, 0o755)
	_ = os.WriteFile(filepath.Join(other, "keep"), nil, 0o644)
	_ = os.Symlink(other, filepath.Join(home, ".squad"))
	if rc, _, errb := renderSh(t, RenderArgs{Clone: clone(t, profile)}); rc != 0 {
		t.Fatal(errb)
	}
	if info, err := os.Lstat(filepath.Join(home, ".squad")); err != nil || !info.IsDir() {
		t.Errorf("~/.squad is not a folder")
	}
	if _, err := os.Stat(filepath.Join(other, "keep")); err != nil {
		t.Errorf("the link's target changed")
	}
}

// Another squad's home: refused with render.py's message, nothing written, the clone file kept.
func TestRenderShRefusesAnotherSquadsHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sq := filepath.Join(t.TempDir(), "sq")
	t.Setenv("SQUAD_HOME", sq)
	if rc, _, errb := renderSh(t, RenderArgs{Clone: clone(t, profile)}); rc != 0 {
		t.Fatal(errb)
	}
	before, _ := os.ReadFile(filepath.Join(sq, "clone"))
	rc, out, errb := renderSh(t, RenderArgs{Clone: clone(t, strings.Replace(profile, "acme/shop", "acme/other", 1))})
	if rc != 1 || strings.Contains(out, "Rendered") || !strings.HasPrefix(errb, "render: "+sq+" holds another squad (repo acme/shop, bot_prefix none; this profile: repo acme/other, bot_prefix none): nothing written") {
		t.Errorf("rc %d, %q, %q", rc, out, errb)
	}
	if after, _ := os.ReadFile(filepath.Join(sq, "clone")); !bytes.Equal(before, after) {
		t.Errorf("the clone file changed")
	}
}

// render.sh and render.py hand over to <kit>/bin/squad: render.sh is a shim; render.py (kept for
// the updates of kits v0.28.0 to v0.29.x, which check a new kit with it) runs the kit's binary
// on the kit's own templates (--source), the update's arguments after.
func TestRenderShAndRenderPyHandOverToTheBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	kit := t.TempDir()
	src := kitRoot(t)
	// A copy, not links: render.py finds the kit from its own resolved path.
	for _, d := range []string{"squad", "templates", "install"} {
		if out, err := exec.Command("cp", "-R", filepath.Join(src, d), filepath.Join(kit, d)).CombinedOutput(); err != nil {
			t.Fatalf("cp: %v\n%s", err, out)
		}
	}
	_ = os.Mkdir(filepath.Join(kit, "bin"), 0o755)
	real := filepath.Join(kit, "bin", "squad.real") // in the kit's bin/: the binary finds its kit from its own path
	build := exec.Command("go", "build", "-ldflags", "-X main.version=v9.9.9", "-o", real, "./cmd/squad")
	build.Dir = src
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	logf := filepath.Join(t.TempDir(), "log")
	// The kit's binary logs its arguments, then runs the real one from this kit.
	wrapper := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> '" + logf + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(kit, "bin", "squad"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	cl := clone(t, profile)
	run := func(env []string, name string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), append([]string{"HOME=" + home, "SQUAD_HOME="}, env...)...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	logged := func() string { b, _ := os.ReadFile(logf); _ = os.Remove(logf); return string(b) }

	out, err := run(nil, "bash", filepath.Join(kit, "squad", "render.sh"), cl)
	if err != nil || !strings.Contains(out, "Rendered 10 bots for acme/shop") {
		t.Fatalf("render.sh: %v\n%s", err, out)
	}
	if got := logged(); got != "version\nrender --kit "+kit+" -- "+cl+"\n" {
		t.Errorf("render.sh ran the binary with:\n%s", got)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatal("python3 is needed: the updates of kits v0.28.0 to v0.29.x run render.py")
	}
	py := filepath.Join(kit, "squad", "render.py")
	outDir := filepath.Join(t.TempDir(), "out")
	// KIT_VERSION names the release the kit's binary already is: squad-binary.sh fetches nothing.
	release := []string{"KIT_VERSION=v9.9.9", "SQUAD_BIN_FROM=" + t.TempDir()}
	out, err = run(release, "python3", py, "--project", cl, "--out", outDir, "--kit", "/installed/kit")
	if err != nil || !strings.Contains(out, "Rendered 10 bots for acme/shop") || !exists(filepath.Join(outDir, "bots", "dev", "SOUL.md")) {
		t.Errorf("render.py --out: %v, %q", err, out)
	}
	if got := logged(); got != "version\nrender --source "+kit+" --project "+cl+" --out "+outDir+" --kit /installed/kit\n" {
		t.Errorf("render.py ran the binary with:\n%s", got)
	}
	// A refusal is the binary's: its message and exit code.
	writeFile(t, filepath.Join(cl, ".factory", "project.yaml"), "repo: [1\n")
	out, err = run(release, "python3", py, "--project", cl, "--out", outDir, "--kit", "/installed/kit")
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 || !strings.Contains(out, "\nrender: ") {
		t.Errorf("render.py on a broken profile: %v, %q", err, out)
	}
	// Another release, with no binary to fetch: one message, exit 1, no render.
	logged()
	out, err = run([]string{"KIT_VERSION=v9.9.8", "SQUAD_BIN_FROM=" + t.TempDir()}, "python3", py, "--project", cl, "--out", outDir, "--kit", "/installed/kit")
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 ||
		!strings.HasSuffix(out, "render: no squad binary for the new kit (install/squad-binary.sh v9.9.8 exited 1): it cannot be checked, nothing changed\n") {
		t.Errorf("render.py without a binary: %v, %q", err, out)
	}
	if got := logged(); strings.Contains(got, "render") {
		t.Errorf("render.py rendered without the binary of its release: %q", got)
	}
}
