package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionPrintsTheBuildVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version"} {
		var out, errb bytes.Buffer
		if rc := run([]string{arg}, nil, &out, &errb); rc != 0 || out.String() != "dev\n" || errb.Len() != 0 {
			t.Errorf("squad %s: rc %d, stdout %q, stderr %q; want 0, \"dev\\n\", \"\"", arg, rc, out.String(), errb.String())
		}
	}
}

func TestUnknownCommandIsAUsageError(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}, {"version", "extra"}, {"render", "a", "b"}, {"render", "--nope"}} {
		var out, errb bytes.Buffer
		if rc := run(args, nil, &out, &errb); rc != 2 || out.Len() != 0 || !strings.HasPrefix(errb.String(), "squad: ") || !strings.Contains(errb.String(), "Usage:") {
			t.Errorf("squad %q: rc %d, stdout %q, stderr %q; want 2 and the usage", args, rc, out.String(), errb.String())
		}
	}
}

// `squad forge` keeps forge.py's own parsing: Cobra parses none of its arguments, so its usage
// errors (and --help, -R anywhere) are forge.py's, byte for byte.
func TestForgeArgumentsAreForgePys(t *testing.T) {
	t.Setenv("SQUAD_HOME", t.TempDir())
	for _, args := range [][]string{{"forge"}, {"forge", "--help"}, {"forge", "issue-next", "--with"}, {"forge", "-R", "a/b"}} {
		var out, errb bytes.Buffer
		if rc := run(args, nil, &out, &errb); rc != 2 || out.Len() != 0 || !strings.HasPrefix(errb.String(), "forge: ") || !strings.Contains(errb.String(), "usage: forge.py") {
			t.Errorf("squad %q: rc %d, stdout %q, stderr %q; want 2 and forge.py's usage", args, rc, out.String(), errb.String())
		}
	}
}

// The release workflow embeds the tag with -ldflags (scripts/release-build.sh): the built binary
// prints it.
func TestLdflagsSetTheVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	bin := filepath.Join(t.TempDir(), "squad")
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-X main.version=v9.8.7", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "version").Output()
	if err != nil || string(out) != "v9.8.7\n" {
		t.Fatalf("squad version: %q, %v; want \"v9.8.7\\n\"", out, err)
	}
}
