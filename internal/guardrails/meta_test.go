package guardrails

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// What mutations.sh checked about the guardrail checks themselves (#63 AC1, AC11), in Go.

// TestMain is #63 AC1 "run on its own, writes nothing in the kit": after the tests, no file of
// the kit is newer than their start (the history folder and node_modules aside).
func TestMain(m *testing.M) {
	flag.Parse()
	start := time.Now()
	code := m.Run()
	kit := *kitFlag
	if kit == "" {
		kit = "../.."
	}
	var written []string
	_ = filepath.WalkDir(kit, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if info, err := d.Info(); err == nil && !d.IsDir() && info.ModTime().After(start) {
			written = append(written, path)
		}
		return nil
	})
	if len(written) > 0 {
		fmt.Fprintf(os.Stderr, "#63 AC1: the guardrail tests wrote in the kit:\n  %s\n", strings.Join(written, "\n  "))
		code = 1
	}
	os.Exit(code)
}

// goFiles is this package's Go files.
func goFiles(t *testing.T) map[string]string {
	t.Helper()
	files, _ := filepath.Glob("*.go")
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = string(b)
	}
	if len(out) == 0 {
		t.Fatal("no Go file in internal/guardrails")
	}
	return out
}

// #63 AC1: the guardrail checks are named only here.
func TestGuardrailChecksAreNamedOnlyHere(t *testing.T) {
	kit := kitDir(t)
	named := regexp.MustCompile(`"guardrail: [a-z-]+ — `)
	shell := regexp.MustCompile(`(check|ok|ko) "guardrail: `)
	var bad []string
	_ = filepath.WalkDir(kit, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(kit, path)
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" || rel == filepath.Join("internal", "guardrails") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(path)
		if ext != ".go" && ext != ".sh" && ext != ".py" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if (ext == ".go" && named.Match(b)) || shell.Match(b) {
			bad = append(bad, rel)
		}
		return nil
	})
	if len(bad) > 0 {
		t.Errorf("guardrail checks are named outside internal/guardrails: %s", strings.Join(bad, " "))
	}
}

// #63 AC1: the guardrail checks use no network and no history (none of the three tools).
func TestGuardrailChecksUseNoNetworkAndNoGit(t *testing.T) {
	// The pattern of mutations.sh: one of the three words, then a space (as a command is written),
	// or one of them as a whole Go string (as exec.Command takes it).
	tools := regexp.MustCompile(`\b(` + "cu" + `rl|` + "wg" + `et|` + "gi" + `t) |"(` + "cu" + `rl|` + "wg" + `et|` + "gi" + `t)"`)
	for f, src := range goFiles(t) {
		for i, l := range strings.Split(src, "\n") {
			if tools.MatchString(l) {
				t.Errorf("%s:%d runs or names a network or history tool: %s", f, i+1, strings.TrimSpace(l))
			}
		}
	}
}

// pins is tests/fixtures/files.sha256: its three files, in order, and the start of each hash.
var pins = [][2]string{{"install/bootstrap.sh", "df35f38a"}, {"squad/comments.py", "a6018959"}, {"tests/squads_apart.sh", "daec9f71"}}

// #63 AC11: tests/fixtures/files.sha256 has 3 sha256sum lines, bootstrap.sh, comments.py and
// squads_apart.sh in that order, with today's hashes, and each file still has its hash.
func TestFilesSha256PinsTheThreeFiles(t *testing.T) {
	kit := kitDir(t)
	b, err := os.ReadFile(filepath.Join(kit, "tests", "fixtures", "files.sha256"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != len(pins) {
		t.Fatalf("tests/fixtures/files.sha256 has %d lines, expected %d", len(lines), len(pins))
	}
	line := regexp.MustCompile(`^([0-9a-f]{64})  (.+)$`)
	for i, l := range lines {
		m := line.FindStringSubmatch(l)
		if m == nil || m[2] != pins[i][0] || !strings.HasPrefix(m[1], pins[i][1]) {
			t.Errorf("line %d of tests/fixtures/files.sha256 is %q, expected the hash %s... of %s", i+1, l, pins[i][1], pins[i][0])
			continue
		}
		f, err := os.ReadFile(filepath.Join(kit, m[2]))
		if err != nil {
			t.Error(err)
			continue
		}
		if sum := sha256.Sum256(f); hex.EncodeToString(sum[:]) != m[1] {
			t.Errorf("%s differs from tests/fixtures/files.sha256 (read its diff in the PR; refresh by hand if intended, see tests/fixtures/SNAPSHOTS.md)", m[2])
		}
	}
}

// #63 AC11: no test holds one of the three hashes whole: they are read from the manifest.
func TestNoTestHoldsAPinnedHash(t *testing.T) {
	kit := kitDir(t)
	whole := regexp.MustCompile(`(df35f38a|a6018959|daec9f71)[0-9a-f]{56}`)
	var bad []string
	for _, pat := range []string{"tests/*.sh", "internal/*/*_test.go", "cmd/*/*_test.go"} {
		files, _ := filepath.Glob(filepath.Join(kit, pat))
		for _, f := range files {
			if b, err := os.ReadFile(f); err == nil && whole.Match(b) {
				bad = append(bad, f)
			}
		}
	}
	if len(bad) > 0 {
		t.Errorf("these tests hold a hash of tests/fixtures/files.sha256: %s", strings.Join(bad, " "))
	}
}
