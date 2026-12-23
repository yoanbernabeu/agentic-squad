package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// buildSquad builds the binary, its `version` printing version: its path.
func buildSquad(t *testing.T, version string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "squad")
	build := exec.Command("go", "build", "-ldflags", "-X main.version="+version, "-o", out, "./cmd/squad")
	build.Dir = kitRoot(t)
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	return out
}

// copyKit is a kit made of this repo's squad/, templates/, install/ and CHANGELOG.md.
func copyKit(t *testing.T, dir string) string {
	t.Helper()
	mustMkdir(t, dir)
	for _, d := range []string{"squad", "templates", "install", "CHANGELOG.md"} {
		if out, err := exec.Command("cp", "-R", filepath.Join(kitRoot(t), d), filepath.Join(dir, d)).CombinedOutput(); err != nil {
			t.Fatalf("cp: %v\n%s", err, out)
		}
	}
	_ = os.RemoveAll(filepath.Join(dir, "bin"))
	return dir
}

// sh runs bash SCRIPT ARGS with env added (HOME and the fakes' PATH first): rc, stdout+stderr.
func sh(t *testing.T, env []string, script string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), string(out)
	} else if err != nil {
		t.Fatal(err)
	}
	return 0, string(out)
}

// apply.sh, agents.sh, update.sh and board-web.sh hand their whole work over to <kit>/bin/squad
// (their own arguments after --kit <kit> --), when it has the command; they run their own code with
// SQUAD_<X>_SHELL=1, and with a binary from before the command (its --help fails).
func TestScriptsHandOverToTheBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	real := buildSquad(t, "dev")
	kit := copyKit(t, t.TempDir()+"/kit")
	logf := filepath.Join(t.TempDir(), "log")
	mustMkdir(t, kit+"/bin")
	wrapper := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> '" + logf + "'\nexec '" + real + "' \"$@\"\n"
	mustWrite(t, kit+"/bin/squad", wrapper, 0o755)
	logged := func() string { b, _ := os.ReadFile(logf); _ = os.Remove(logf); return string(b) }
	home := t.TempDir()
	env := []string{"HOME=" + home, "SQUAD_HOME=" + home + "/none", "KIT_FROM=" + kit, "ORCA_BOTS_DIR=" + home}

	for _, c := range []struct {
		script, cmd, shellVar string
		args                  []string
		rc                    int
		out                   string
	}{
		{"apply.sh", "apply", "SQUAD_APPLY_SHELL", []string{"x"}, 1, "apply.sh: nothing rendered in " + home + "/none, run render.sh first\n"},
		{"agents.sh", "agents", "SQUAD_AGENTS_SHELL", []string{"--help"}, 2, "usage: agents.sh check|drift\n"},
		{"update.sh", "update", "SQUAD_UPDATE_SHELL", []string{"check"}, 0, "Kit source: yoanbernabeu/agentic-squad · installed: unknown · latest: local\nUP TO DATE: nothing to update.\n"},
		{"board-web.sh", "board-web", "SQUAD_BOARD_WEB_SHELL", []string{"status"}, 1, "board-web.sh: no squad rendered in " + home + "/none, run render.sh first\n"},
	} {
		script := filepath.Join(kit, "squad", c.script)
		rc, out := sh(t, env, script, c.args...)
		if rc != c.rc || out != c.out {
			t.Errorf("%s: rc %d, output %q", c.script, rc, out)
		}
		if got, want := logged(), c.cmd+" --help\n"+c.cmd+" --kit "+kit+" -- "+strings.Join(c.args, " ")+"\n"; got != want {
			t.Errorf("%s ran the binary with %q, want %q", c.script, got, want)
		}
		rc, out = sh(t, append(env, c.shellVar+"=1"), script, c.args...)
		if rc != c.rc || out != c.out || logged() != "" {
			t.Errorf("%s with %s=1: rc %d, output %q (or the binary ran)", c.script, c.shellVar, rc, out)
		}
	}
	// A binary without these commands (a release from before this port): the scripts' own code.
	mustWrite(t, kit+"/bin/squad", "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> '"+logf+"'\nexit 2\n", 0o755)
	for _, s := range []string{"apply.sh", "agents.sh", "update.sh", "board-web.sh"} {
		_, _ = sh(t, env, filepath.Join(kit, "squad", s), "check")
		if got := strings.Fields(logged()); len(got) != 2 || got[1] != "--help" {
			t.Errorf("%s ran an old binary with %q", s, got)
		}
	}
}

// release is a fake GitHub release of version: the binary built for it, SHA256SUMS. Its folder.
func release(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	bin := buildSquad(t, version)
	archive := "squad_" + version + "_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	if out, err := exec.Command("tar", "-C", filepath.Dir(bin), "-czf", filepath.Join(dir, archive), "squad").CombinedOutput(); err != nil {
		t.Fatalf("tar: %v\n%s", err, out)
	}
	cmd := exec.Command("sh", "-c", "sha256sum "+archive+" > SHA256SUMS")
	cmd.Dir = dir
	must(t, cmd.Run())
	return dir
}

func inode(t *testing.T, path string) uint64 {
	t.Helper()
	info, err := os.Stat(path)
	must(t, err)
	return info.Sys().(*syscall.Stat_t).Ino
}

// An update replaces the kit and its binary while the binary runs it: the running binary is
// moved aside whole with the old kit (never written), and the next update runs the new binary.
// From an older kit (a binary without `update`: update.sh's own code) to this one, then from
// this one (the binary's update) to a later one.
func TestUpdatesAcrossKits(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("squad-binary.sh: linux and darwin")
	}
	if _, err := exec.LookPath("sha256sum"); err != nil {
		t.Skip("no sha256sum")
	}
	root := t.TempDir()
	home := t.TempDir()
	env := func(from, version, rel string) []string {
		return []string{"HOME=" + home, "SQUAD_HOME=", "KIT_FROM=" + from, "KIT_VERSION=" + version, "SQUAD_BIN_FROM=" + rel,
			"SQUAD_UPDATE_SHELL=", "SQUAD_RENDER_PYTHON="}
	}

	// 1. An older kit: its binary predates `update` (and `render`): update.sh runs its own code.
	kit := copyKit(t, root+"/kit")
	mustWrite(t, kit+"/bin/squad", "#!/usr/bin/env bash\n[ \"$1\" = version ] && { echo v0.28.0; exit 0; }\necho \"no such command: $1\" >&2; exit 2\n", 0o755)
	writeFile(t, kit+"/.kit-version", "v0.28.0\n")
	writeFile(t, kit+"/squad/older.md", "a file this kit no longer has\n")
	this := copyKit(t, root+"/this")
	rc, out := sh(t, env(this, "v9.0.0", release(t, "v9.0.0")), kit+"/squad/update.sh", "apply")
	if rc != 0 || !strings.Contains(out, "installed squad v9.0.0") || !strings.Contains(out, "UPDATED to v9.0.0.") {
		t.Fatalf("older kit → this one: rc %d\n%s", rc, out)
	}
	if v, _ := exec.Command(kit+"/bin/squad", "version").Output(); string(v) != "v9.0.0\n" || exists(kit+"/squad/older.md") {
		t.Fatalf("this kit's binary is not installed (%q)", v)
	}

	// 2. This kit to a later one, through this kit's binary. Its update.sh is cut just after the
	// handover: only the binary can do the update.
	script := readFile(t, kit+"/squad/update.sh")
	cut := strings.Index(script, "\nfi\n")
	if cut < 0 || !strings.Contains(script[:cut], `exec "$BIN" update --kit "$KIT" -- "$@"`) {
		t.Fatal("update.sh has no handover")
	}
	writeFile(t, kit+"/squad/update.sh", script[:cut]+"\nfi\necho 'the shell code ran' >&2; exit 99\n")
	later := copyKit(t, root+"/later")
	writeFile(t, later+"/squad/bots/dev/SOUL.md", readFile(t, later+"/squad/bots/dev/SOUL.md")+"\nA later kit.\n")
	running := inode(t, kit+"/bin/squad")
	rc, out = sh(t, env(later, "v9.1.0", release(t, "v9.1.0")), kit+"/squad/update.sh", "apply")
	if rc != 0 || strings.Contains(out, "shell code ran") || !strings.Contains(out, "changed squad/bots/dev/SOUL.md") || !strings.Contains(out, "UPDATED to v9.1.0.") {
		t.Fatalf("this kit → a later one: rc %d\n%s", rc, out)
	}
	backups, _ := filepath.Glob(kit + ".bak-*")
	var moved string
	for _, b := range backups {
		if exists(b+"/bin/squad") && inode(t, b+"/bin/squad") == running {
			moved = b
		}
	}
	if moved == "" {
		t.Fatal("the running binary was not kept whole in the backup")
	}
	if v, _ := exec.Command(moved+"/bin/squad", "version").Output(); string(v) != "v9.0.0\n" {
		t.Errorf("the backup's binary does not run: %q", v)
	}
	if v, _ := exec.Command(kit+"/bin/squad", "version").Output(); string(v) != "v9.1.0\n" || !strings.Contains(readFile(t, kit+"/squad/bots/dev/SOUL.md"), "A later kit.") {
		t.Errorf("the later kit is not installed (%q)", v)
	}
	// 3. The next update runs the later kit's binary: up to date.
	rc, out = sh(t, env(later, "v9.1.0", t.TempDir()), kit+"/squad/update.sh", "check")
	if rc != 0 || !strings.Contains(out, "installed: v9.1.0") || !strings.Contains(out, "UP TO DATE") {
		t.Errorf("after the update: rc %d\n%s", rc, out)
	}
}
