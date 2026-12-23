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

// The five scripts of squad/ are shims: each runs <kit>/bin/squad <command> --kit <kit> -- with
// its own arguments, and its output and exit code are the binary's. Without a binary that runs
// (none, not executable, built for another platform): one message, exit 1, nothing else runs.
func TestShimsHandOverToTheBinary(t *testing.T) {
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

	cases := []struct {
		script, cmd string
		args        []string
		rc          int
		out         string
	}{
		{"render.sh", "render", []string{home + "/no-clone"}, 1, "render.sh: give the path of the repo clone\n"},
		{"apply.sh", "apply", []string{"x"}, 1, "apply.sh: nothing rendered in " + home + "/none, run render.sh first\n"},
		{"agents.sh", "agents", []string{"--help"}, 2, "usage: agents.sh check|drift\n"},
		{"update.sh", "update", []string{"bogus", "a b"}, 1, "usage: update.sh check|apply\n"},
		{"board-web.sh", "board-web", []string{"status"}, 1, "board-web.sh: no squad rendered in " + home + "/none, run render.sh first\n"},
	}
	for _, c := range cases {
		script := filepath.Join(kit, "squad", c.script)
		rc, out := sh(t, env, script, c.args...)
		if rc != c.rc || out != c.out {
			t.Errorf("%s: rc %d, output %q", c.script, rc, out)
		}
		if got, want := logged(), "version\n"+c.cmd+" --kit "+kit+" -- "+strings.Join(c.args, " ")+"\n"; got != want {
			t.Errorf("%s ran the binary with %q, want %q", c.script, got, want)
		}
	}
	for _, broken := range []struct{ name, body string }{
		{"no binary", ""},
		{"not executable", "#!/bin/sh\nexit 0\n"},
		{"another platform", "\x7fELF\x02\x01\x01 not for this machine"},
		{"no version", "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + logf + "'\nexit 2\n"},
	} {
		_ = os.Remove(kit + "/bin/squad")
		switch broken.name {
		case "no binary":
		case "not executable":
			mustWrite(t, kit+"/bin/squad", broken.body, 0o644)
		default:
			mustWrite(t, kit+"/bin/squad", broken.body, 0o755)
		}
		for _, c := range cases {
			rc, out := sh(t, env, filepath.Join(kit, "squad", c.script), c.args...)
			want := c.script + ": no working squad binary in " + kit + "/bin (the kit needs it): run bash " + kit + "/install/squad-binary.sh, then run this again\n"
			if rc != 1 || out != want {
				t.Errorf("%s, %s: rc %d, output %q", c.script, broken.name, rc, out)
			}
			if got := logged(); got != "" && got != "version\n" {
				t.Errorf("%s, %s: the binary ran beyond its version: %q", c.script, broken.name, got)
			}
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
// This kit (its update.sh, a shim, and its binary) to a later one. The updates from the released
// kits to this one are in internal/upgrade.
func TestUpdatesAcrossKits(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("squad-binary.sh: linux and darwin")
	}
	if _, err := exec.LookPath("sha256sum"); err != nil {
		t.Fatal("sha256sum is needed")
	}
	root := t.TempDir()
	home := t.TempDir()
	env := func(from, version, rel string) []string {
		return []string{"HOME=" + home, "SQUAD_HOME=", "KIT_FROM=" + from, "KIT_VERSION=" + version, "SQUAD_BIN_FROM=" + rel}
	}
	kit := copyKit(t, root+"/kit")
	mustMkdir(t, kit+"/bin")
	b, err := os.ReadFile(buildSquad(t, "v9.0.0"))
	must(t, err)
	mustWrite(t, kit+"/bin/squad", string(b), 0o755)
	writeFile(t, kit+"/.kit-version", "v9.0.0\n")
	later := copyKit(t, root+"/later")
	writeFile(t, later+"/squad/bots/dev/SOUL.md", readFile(t, later+"/squad/bots/dev/SOUL.md")+"\nA later kit.\n")
	running := inode(t, kit+"/bin/squad")
	rc, out := sh(t, env(later, "v9.1.0", release(t, "v9.1.0")), kit+"/squad/update.sh", "apply")
	if rc != 0 || !strings.Contains(out, "changed squad/bots/dev/SOUL.md") || !strings.Contains(out, "UPDATED to v9.1.0.") {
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
	// The next update runs the later kit's binary: up to date.
	rc, out = sh(t, env(later, "v9.1.0", t.TempDir()), kit+"/squad/update.sh", "check")
	if rc != 0 || !strings.Contains(out, "installed: v9.1.0") || !strings.Contains(out, "UP TO DATE") {
		t.Errorf("after the update: rc %d\n%s", rc, out)
	}
}
