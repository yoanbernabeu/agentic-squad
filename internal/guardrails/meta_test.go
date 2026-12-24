package guardrails

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// What mutations.sh checked about the guardrail checks themselves (#63 AC1, AC11), in Go.

// TestMain is #63 AC1 "run on its own, writes nothing in the kit". The guardrail tests check a
// private copy of the kit (of -kit, or of this repo), made before they start; afterwards, no file
// of that copy may be new, changed or gone. Only the guardrail code can reach the copy: the other
// packages, which `go test ./...` runs at the same time on the source tree, can never trip it.
func TestMain(m *testing.M) {
	flag.Parse()
	src := *kitFlag
	if src == "" {
		src = "../.."
	}
	tmp, err := os.MkdirTemp("", "guardrails-kit-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	kit := filepath.Join(tmp, "kit")
	if err := copyKit(src, kit); err != nil {
		fmt.Fprintf(os.Stderr, "#63 AC1: cannot copy the kit %s: %v\n", src, err)
		os.RemoveAll(tmp)
		os.Exit(1)
	}
	*kitFlag = kit
	before, err := kitState(kit)
	code := m.Run()
	if err == nil {
		var after map[string]string
		if after, err = kitState(kit); err == nil {
			if written := kitWrites(before, after); len(written) > 0 {
				fmt.Fprintf(os.Stderr, "#63 AC1: the guardrail tests wrote in the kit:\n  %s\n", strings.Join(written, "\n  "))
				code = 1
			}
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "#63 AC1: cannot read the kit copy: %v\n", err)
		code = 1
	}
	os.RemoveAll(tmp)
	os.Exit(code)
}

// copyKit copies the kit at src to dst, without its history, node_modules and Python caches.
func copyKit(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != src && (d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == "__pycache__") {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(src, path)
		to := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			l, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(l, to)
		case d.IsDir():
			return os.MkdirAll(to, 0o755)
		case !info.Mode().IsRegular():
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, info.Mode().Perm())
	})
}

// kitState is every file, link and folder of kit: its kind, mode, size, time and, for a file,
// its sha256.
func kitState(kit string) (map[string]string, error) {
	state := map[string]string{}
	err := filepath.WalkDir(kit, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(kit, path)
		v := fmt.Sprintf("%s %d %d", info.Mode(), info.Size(), info.ModTime().UnixNano())
		if info.Mode().IsRegular() {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(b)
			v += " " + hex.EncodeToString(sum[:])
		}
		state[rel] = v
		return nil
	})
	return state, err
}

// kitWrites is what changed from before to after, sorted: "written: <path>" for a new or changed
// entry, "removed: <path>" for one that is gone.
func kitWrites(before, after map[string]string) []string {
	var out []string
	for p, v := range after {
		if before[p] != v {
			out = append(out, "written: "+p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			out = append(out, "removed: "+p)
		}
	}
	sort.Strings(out)
	return out
}

// onPurpose makes TestWritesInTheKitOnPurpose write, in a run of this package's test binary
// started by TestAWriteInTheKitFailsTheRun.
const onPurpose = "GUARDRAILS_WRITE_IN_THE_KIT_ON_PURPOSE"

// #63 AC1, shown red: a guardrail test that writes in its kit fails the whole run, naming each
// file it added, changed or removed. This test binary is run again with only
// TestWritesInTheKitOnPurpose, which does all three in its kit copy.
func TestAWriteInTheKitFailsTheRun(t *testing.T) {
	if os.Getenv(onPurpose) != "" {
		t.Skip("in the run that writes on purpose")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWritesInTheKitOnPurpose$")
	cmd.Env = append(os.Environ(), onPurpose+"=1")
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 1 {
		t.Fatalf("a run that writes in the kit did not fail (%v):\n%s", err, out)
	}
	want := "#63 AC1: the guardrail tests wrote in the kit:\n  removed: squad/labels.yaml\n  written: squad\n  written: squad/FLOW.md\n  written: squad/written-on-purpose\n"
	if !strings.Contains(string(out), want) {
		t.Errorf("the failed run does not name what was written; it printed:\n%s\nexpected:\n%s", out, want)
	}
}

func TestWritesInTheKitOnPurpose(t *testing.T) {
	if os.Getenv(onPurpose) == "" {
		t.Skip("run by TestAWriteInTheKitFailsTheRun only")
	}
	kit := kitDir(t)
	if err := os.WriteFile(filepath.Join(kit, "squad", "written-on-purpose"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(kit, "squad", "FLOW.md"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("x\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(kit, "squad", "labels.yaml")); err != nil {
		t.Fatal(err)
	}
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

// pins is tests/fixtures/files.sha256: its files, in order, and the start of each hash. Since #59
// step 3 it pins install/bootstrap.sh alone: squad/comments.py and tests/squads_apart.sh went,
// and their lines with them (the trusted-comments filter is checked by name below, on
// `squad forge comments`).
var pins = [][2]string{{"install/bootstrap.sh", "f5c96722"}}

// pinFindings is what does not hold in kit's tests/fixtures/files.sha256: one sha256sum line per
// pin, in order, with today's hashes, and each file still has its hash.
func pinFindings(kit string) []string {
	b, err := os.ReadFile(filepath.Join(kit, "tests", "fixtures", "files.sha256"))
	if err != nil {
		return []string{fmt.Sprintf("tests/fixtures/files.sha256 cannot be read: %v", err)}
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != len(pins) {
		return []string{fmt.Sprintf("tests/fixtures/files.sha256 has %d lines, expected %d", len(lines), len(pins))}
	}
	var bad []string
	line := regexp.MustCompile(`^([0-9a-f]{64})  (.+)$`)
	for i, l := range lines {
		m := line.FindStringSubmatch(l)
		if m == nil || m[2] != pins[i][0] || !strings.HasPrefix(m[1], pins[i][1]) {
			bad = append(bad, fmt.Sprintf("line %d of tests/fixtures/files.sha256 is %q, expected the hash %s... of %s", i+1, l, pins[i][1], pins[i][0]))
			continue
		}
		f, err := os.ReadFile(filepath.Join(kit, m[2]))
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		if sum := sha256.Sum256(f); hex.EncodeToString(sum[:]) != m[1] {
			bad = append(bad, fmt.Sprintf("snapshot: %s differs from tests/fixtures/files.sha256 (read its diff in the PR; refresh by hand if intended, see tests/fixtures/SNAPSHOTS.md)", m[2]))
		}
	}
	return bad
}

// #63 AC11: tests/fixtures/files.sha256 pins install/bootstrap.sh (the entry point of the
// install) with today's hash.
func TestFilesSha256PinsBootstrap(t *testing.T) {
	if bad := pinFindings(kitDir(t)); len(bad) > 0 {
		t.Error(strings.Join(bad, "\n"))
	}
}

// #63 AC11: a changed pinned file is named with the refresh message; a missing line or a missing
// manifest fails too.
func TestFilesSha256Controls(t *testing.T) {
	need(t, "bash", "sha256sum")
	c := kitCopy(t, kitDir(t))
	f := filepath.Join(c, "install", "bootstrap.sh")
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, append(b, "# x\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "snapshot: install/bootstrap.sh differs from tests/fixtures/files.sha256 (read its diff in the PR; refresh by hand if intended, see tests/fixtures/SNAPSHOTS.md)"
	if bad := pinFindings(c); len(bad) != 1 || bad[0] != want {
		t.Errorf("a changed bootstrap.sh gives %q, expected %q", bad, want)
	}
	refresh(t, c) // the refresh puts the pin back in step
	if bad := pinFindings(c); len(bad) != 1 || !strings.Contains(bad[0], "expected the hash f5c96722... of install/bootstrap.sh") {
		t.Errorf("after a refresh, the changed hash of bootstrap.sh is not named: %q", bad)
	}
	m := filepath.Join(c, "tests", "fixtures", "files.sha256")
	b, _ = os.ReadFile(m)
	var keep []string
	for _, l := range strings.Split(string(b), "\n") {
		if !strings.Contains(l, "bootstrap.sh") {
			keep = append(keep, l)
		}
	}
	if err := os.WriteFile(m, []byte(strings.Join(keep, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(pinFindings(c)) == 0 {
		t.Error("a manifest without the bootstrap.sh line passes")
	}
	if err := os.Remove(m); err != nil {
		t.Fatal(err)
	}
	if len(pinFindings(c)) == 0 {
		t.Error("a missing manifest passes")
	}
}

// #63 AC11: no test holds a pinned hash whole (nor the two of the files that went): they are read
// from the manifest.
func TestNoTestHoldsAPinnedHash(t *testing.T) {
	kit := kitDir(t)
	whole := regexp.MustCompile(`(f5c96722|a6018959|daec9f71)[0-9a-f]{56}`)
	var bad []string
	for _, pat := range []string{"tests/*.sh", "internal/*/*_test.go", "internal/*/*/*_test.go", "cmd/*/*_test.go"} {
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
