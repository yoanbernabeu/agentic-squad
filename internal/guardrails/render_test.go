package guardrails

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/render"
)

// -kit checks another copy of the kit (default: this repo). -report writes, per renderer, the
// plain output tests/guardrails.sh printed (✓/✗ lines and what does not hold), to compare runs.
var (
	kitFlag    = flag.String("kit", "", "the kit to check (default: this repo)")
	reportFlag = flag.String("report", "", "write each renderer's findings to <report>.<renderer>")
)

func kitDir(t testing.TB) string {
	t.Helper()
	dir := *kitFlag
	if dir == "" {
		dir = "../.."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// need fails the test when a tool the guardrails run is missing: a guardrail is never skipped.
func need(t testing.TB, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is needed to run the guardrail checks (they are never skipped): %v", tool, err)
		}
	}
}

// The renderers a squad can be rendered with: the Go `squad render` alone since #59 step 3
// (squad/render.py was the other one). The subtests keep its name: TestGuardrails/go/<check>.
var renderers = []string{"go"}

// renderProfile renders a profile of kit as tests/guardrails.sh did: a fresh working directory d
// holding only the profile's clone ld/, rendered into d/squad as the home "squad". The render's
// exit code and output; an error when it could not be run at all.
func renderProfile(kit, renderer, name, d string) (int, string, error) {
	if err := os.MkdirAll(filepath.Join(d, "ld"), 0o755); err != nil {
		return 0, "", err
	}
	home := d + ".home"
	if err := os.MkdirAll(home, 0o755); err != nil {
		return 0, "", err
	}
	src := filepath.Join(kit, "examples", "la-douloureuse", ".factory")
	if name == "template" {
		src = filepath.Join(kit, "templates", ".factory")
	}
	if err := copyTree(src, filepath.Join(d, "ld", ".factory")); err != nil {
		return 0, "", err
	}
	if name == "prefixed" {
		f, err := os.OpenFile(filepath.Join(d, "ld", ".factory", "project.yaml"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return 0, "", err
		}
		_, err = f.WriteString("bot_prefix: ld\n")
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return 0, "", err
		}
	}
	const clone, kitAs = "/home/orca/projects/la-douloureuse", "/home/orca/agentic-squad"
	if renderer != "go" {
		return 0, "", fmt.Errorf("no renderer %q", renderer)
	}
	k := &render.Kit{Dir: kit}
	p, err := render.Load(filepath.Join(d, "ld", ".factory", "project.yaml"), k)
	if err == nil {
		_, err = k.Render(p, render.Options{Project: filepath.Join(d, "ld"), Out: filepath.Join(d, "squad"),
			Kit: kitAs, Clone: clone, HomeAs: "squad"})
	}
	if err != nil {
		return 1, err.Error(), nil
	}
	return 0, "", nil
}

// squadBinary is `squad` built from kit's own Go source (a kit copy's, with its mutations), into
// a temporary folder: nothing is written in kit. Built with -trimpath, so that copies with the
// same source share Go's build cache.
func squadBinary(t testing.TB, kit string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "squad")
	cmd := exec.Command("go", "build", "-trimpath", "-o", bin, "./cmd/squad")
	cmd.Dir = kit
	cmd.Env = append(envWithout("CGO_ENABLED"), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build of %s: %v\n%s", kit, err, out)
	}
	return bin
}

func envWithout(names ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !contains(names, strings.SplitN(kv, "=", 2)[0]) {
			env = append(env, kv)
		}
	}
	return env
}

// copyTree copies a folder (files, folders and links), keeping the file modes.
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		to := filepath.Join(dst, rel)
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			l, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(l, to)
		case info.IsDir():
			return os.MkdirAll(to, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, info.Mode().Perm())
	})
}
