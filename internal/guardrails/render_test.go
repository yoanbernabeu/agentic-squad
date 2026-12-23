package guardrails

import (
	"bytes"
	"errors"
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
	if contains(tools, "python3") {
		if out, err := exec.Command("python3", "-c", "import yaml").CombinedOutput(); err != nil {
			t.Fatalf("python3 with PyYAML is needed to run squad/render.py (the guardrails are never skipped): %v\n%s", err, out)
		}
	}
}

// The renderers a squad can be rendered with: squad/render.py (the fallback when there is no
// binary, and what update.sh runs on a new kit) and the Go `squad render`. Every guardrail check
// runs on both.
var renderers = []string{"render.py", "go"}

// renderProfile renders a profile of kit as tests/guardrails.sh did: a fresh working directory d
// holding only the profile's clone ld/, then --project ld --out squad, HOME empty. The render's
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
	if renderer == "go" {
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
	cmd := exec.Command("python3", filepath.Join(kit, "squad", "render.py"), "--project", "ld", "--out", "squad",
		"--clone", clone, "--kit", kitAs)
	cmd.Dir = d
	// No __pycache__ in the kit: the guardrails write nothing there (#63 AC1).
	cmd.Env = append(envWithout("HOME", "SQUAD_RENDER_PYTHON", "SQUAD_HOME", "PYTHONDONTWRITEBYTECODE"),
		"HOME="+home, "SQUAD_RENDER_PYTHON=1", "PYTHONDONTWRITEBYTECODE=1")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String(), nil
	case errors.As(err, &ee):
		return ee.ExitCode(), out.String(), nil
	}
	return 0, "", fmt.Errorf("render.py of %s: %w", name, err)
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
