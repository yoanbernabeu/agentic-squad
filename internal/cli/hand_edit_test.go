package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// Criterion 4 of #103 (specs/103-install-without-python.md): the hand edit of taken.json that
// docs/troubleshooting.md gives works without Python and never damages the file.

// compactJSON is raw, one JSON value, without its blanks: values and key order, not the spacing.
func compactJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		t.Fatalf("not one JSON value: %v: %q", err, raw)
	}
	return b.String()
}

// noPython is a folder of links to the tools a shell command may use, without python nor jq;
// then jq: a script, or a link to the real one when jqScript is "real", or none when it is "".
func noPython(t *testing.T, jqScript string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "tools")
	must(t, os.MkdirAll(bin, 0o755))
	tools := []string{"bash", "cat", "chmod", "chown", "cmp", "cp", "cut", "dirname", "env", "flock", "grep", "head", "ln", "ls", "mkdir", "mktemp", "mv", "rm", "sed", "sh", "stat", "tail", "tee", "tr", "wc"}
	if jqScript == "real" {
		tools = append(tools, "jq")
	} else if jqScript != "" {
		mustWrite(t, filepath.Join(bin, "jq"), jqScript, 0o755)
	}
	for _, tool := range tools {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatalf("%s is needed by this test: %v", tool, err)
		}
		must(t, os.Symlink(p, filepath.Join(bin, tool)))
	}
	return bin
}

// queueHome is a squad home holding taken.json with text and mode.
func queueHome(t *testing.T, text string, mode os.FileMode) (*forgetest.Env, string) {
	t.Helper()
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	q := filepath.Join(env.Home, "taken.json")
	must(t, os.WriteFile(q, []byte(text), 0o600))
	must(t, os.Chmod(q, mode))
	return env, q
}

// editWith is the documented hand edit of 7 in home, with bin alone on PATH.
func editWith(t *testing.T, home, bin string) *exec.Cmd {
	t.Helper()
	cmd := handEdit(t, home, "7")
	cmd.Env = []string{"PATH=" + bin, "HOME=" + t.TempDir(), "TMPDIR=" + t.TempDir(), "LC_ALL=C.UTF-8"}
	return cmd
}

func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	st, err := os.Stat(path)
	must(t, err)
	return st.Mode().Perm()
}

// onlyTheQueue checks that home holds forge.json, taken.json (when queue) and at most claim.lock.
func onlyTheQueue(t *testing.T, home string, queue bool) {
	t.Helper()
	want := "forge.json"
	if queue {
		want += " taken.json"
	}
	if got := strings.Join(forgetest.Leftovers(home), " "); strings.TrimPrefix(got, "claim.lock ") != want {
		t.Errorf("the home holds %q, want %q and at most claim.lock", got, want)
	}
}

const (
	queueBefore = `{"b": [7, 9, 7, 3], "a": [7], "c": []}`
	queueAfter  = `{"b":[9,3],"a":[],"c":[]}`
)

func TestTheHandEditOfTheQueueNeedsNoPython(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o640} {
		t.Run(fmt.Sprintf("AC4 — 7 is taken out, mode %04o kept", mode), func(t *testing.T) {
			env, q := queueHome(t, queueBefore, mode)
			if out, err := editWith(t, env.Home, noPython(t, "real")).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if got := compactJSON(t, []byte(readFile(t, q))); got != queueAfter {
				t.Errorf("taken.json is %s, want %s", got, queueAfter)
			}
			if got := modeOf(t, q); got != mode {
				t.Errorf("taken.json has mode %04o, want %04o", got, mode)
			}
			onlyTheQueue(t, env.Home, true)
			onGitHub.state(env.Fake, 9, true, "b", "factory:in-progress")
			onGitHub.state(env.Fake, 3, true, "b", "factory:in-progress")
			expect(t, env, run(env, "issue-taken", "-R", "o/r", "--any", "b", "--lock", "factory:in-progress"), 0, "#3 b\n", "")
		})
		t.Run(fmt.Sprintf("AC4 — 7 absent, mode %04o kept", mode), func(t *testing.T) {
			env, q := queueHome(t, `{"b": [9, 3], "a": [], "c": [70, 17]}`, mode)
			if out, err := editWith(t, env.Home, noPython(t, "real")).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if got, want := compactJSON(t, []byte(readFile(t, q))), `{"b":[9,3],"a":[],"c":[70,17]}`; got != want {
				t.Errorf("taken.json is %s, want %s", got, want)
			}
			if got := modeOf(t, q); got != mode {
				t.Errorf("taken.json has mode %04o, want %04o", got, mode)
			}
			onlyTheQueue(t, env.Home, true)
		})
	}

	t.Run("AC4 — waits while another process holds claim.lock", func(t *testing.T) {
		env, q := queueHome(t, queueBefore, 0o640)
		release := holdClaimLock(t, env.Home)
		cmd := editWith(t, env.Home, noPython(t, "real"))
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		must(t, cmd.Start())
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			release()
			t.Fatalf("the hand edit ended while another process held claim.lock: %v: %s", err, out.String())
		case <-time.After(300 * time.Millisecond):
		}
		if got := readFile(t, q); got != queueBefore || modeOf(t, q) != 0o640 {
			t.Errorf("taken.json changed under the lock: %s, mode %04o", got, modeOf(t, q))
		}
		onlyTheQueue(t, env.Home, true)
		release()
		if err := <-done; err != nil {
			t.Fatalf("once the lock is free: %v: %s", err, out.String())
		}
		if got := compactJSON(t, []byte(readFile(t, q))); got != queueAfter {
			t.Errorf("taken.json after the lock is %s, want %s", got, queueAfter)
		}
		onlyTheQueue(t, env.Home, true)
	})
}

func TestTheHandEditOfTheQueueNeverDamagesIt(t *testing.T) {
	// works fails the test when the hand edit does not work on a good queue without Python: a
	// command that always fails would pass every refusal below.
	works := func(t *testing.T) {
		t.Helper()
		env, q := queueHome(t, queueBefore, 0o600)
		out, err := editWith(t, env.Home, noPython(t, "real")).CombinedOutput()
		if err != nil {
			t.Fatalf("the hand edit fails on a good queue, so its refusals prove nothing: %v: %s", err, out)
		}
		if got := compactJSON(t, []byte(readFile(t, q))); got != queueAfter {
			t.Fatalf("the hand edit does not take 7 out of a good queue: %s", got)
		}
	}
	// refused runs the hand edit with bin on a queue holding text: it exits non-zero, and the
	// file keeps its bytes and mode.
	refused := func(t *testing.T, text string, mode os.FileMode, bin string) {
		t.Helper()
		works(t)
		env, q := queueHome(t, text, mode)
		if out, err := editWith(t, env.Home, bin).CombinedOutput(); err == nil {
			t.Errorf("exit 0, want non-zero: %s", out)
		}
		if got := modeOf(t, q); got != mode {
			t.Errorf("taken.json has mode %04o, want %04o", got, mode)
		}
		must(t, os.Chmod(q, 0o600))
		if got := readFile(t, q); got != text {
			t.Errorf("taken.json is now %q, want %q", got, text)
		}
		onlyTheQueue(t, env.Home, true)
	}
	for _, c := range []struct{ name, text string }{
		{"empty", ""},
		{"not json", "not json"},
		{"null", "null"},
		{"[[7]]", "[[7]]"},
		{"a number for a list", `{"a": 7}`},
		{"a string for a list", `{"a": "7"}`},
		{"two objects in a row", `{"a": [7]}` + "\n" + `{"b": [7, 9]}` + "\n"},
	} {
		t.Run("AC4 — refuses a file that is "+c.name, func(t *testing.T) { refused(t, c.text, 0o640, noPython(t, "real")) })
	}
	t.Run("AC4 — refuses a file it cannot read", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a file of mode 000")
		}
		refused(t, queueBefore, 0, noPython(t, "real"))
	})
	t.Run("AC4 — a missing file is not created", func(t *testing.T) {
		works(t)
		env := forgetest.NewEnv(t, forgetest.GitHubJSON)
		if out, err := editWith(t, env.Home, noPython(t, "real")).CombinedOutput(); err == nil {
			t.Errorf("exit 0, want non-zero: %s", out)
		}
		onlyTheQueue(t, env.Home, false)
	})
	t.Run("AC4 — jq is missing", func(t *testing.T) { refused(t, queueBefore, 0o640, noPython(t, "")) })
	t.Run("AC4 — jq writes half its output then exits 5", func(t *testing.T) {
		real, err := exec.LookPath("jq")
		must(t, err)
		called := filepath.Join(t.TempDir(), "called")
		refused(t, queueBefore, 0o640, noPython(t, fmt.Sprintf("#!/usr/bin/env bash\nout=$(%q \"$@\")\nprintf '%%s' \"${out:0:${#out}/2}\"\nprintf '%%s' \"${#out}\" > %q\nexit 5\n", real, called)))
		if n := readFile(t, called); n == "" || n == "0" {
			t.Errorf("the stub jq had no output to cut in half (%q)", n)
		}
	})
}
