package main

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What the contract tables cannot see, since they replay gh through a fake Runner: a
// pass-through verb starts the real gh with the binary's own stdin and stdout (tests/forge_helper.sh
// #33 AC6 before #59 step 1b). The built binary runs here against a fake gh script.

// fakeGH builds the binary and a GitHub home, and puts a fake gh first in PATH: it copies its
// stdin to $FG_STDIN when set; with $FG_WAIT set it prints "first", waits (5 s at most) for that
// file to exist, then prints "second".
func fakeGH(t *testing.T) (bin, home string, env []string) {
	t.Helper()
	if testing.Short() {
		t.Skip("builds the binary")
	}
	dir := t.TempDir()
	bin = filepath.Join(dir, "squad")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	home = filepath.Join(dir, "home")
	pathDir := filepath.Join(dir, "bin")
	for _, d := range []string{home, pathDir} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "forge.json"), []byte(`{"type": "github", "url": "https://github.com"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gh := `#!/usr/bin/env bash
if [ -n "${FG_STDIN:-}" ]; then cat > "$FG_STDIN"; fi
if [ -n "${FG_WAIT:-}" ]; then
  echo first
  for _ in $(seq 50); do [ -e "$FG_WAIT" ] && break; sleep 0.1; done
  echo second
fi
exit 0
`
	if err := os.WriteFile(filepath.Join(pathDir, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	env = append(os.Environ(), "SQUAD_HOME="+home, "PATH="+pathDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return bin, home, env
}

func TestGhInheritsTheBinarysStdin(t *testing.T) {
	bin, home, env := fakeGH(t)
	in := filepath.Join(home, "stdin.txt")
	got := filepath.Join(home, "stdin.got")
	if err := os.WriteFile(in, []byte("from stdin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cmd := exec.Command(bin, "forge", "cr-checks", "-R", "o/r", "9", "--watch")
	cmd.Env, cmd.Stdin = append(env, "FG_STDIN="+got), f
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("squad forge cr-checks: %v\n%s", err, out)
	}
	if b, err := os.ReadFile(got); err != nil || string(b) != "from stdin\n" {
		t.Fatalf("gh read %q, %v from its stdin; want \"from stdin\\n\"", b, err)
	}
}

func TestWatchVerbsStreamGhsOutput(t *testing.T) {
	bin, home, env := fakeGH(t)
	for _, argv := range [][]string{{"cr-checks", "-R", "o/r", "9", "--watch"}, {"run-watch", "-R", "o/r", "4242"}} {
		t.Run(argv[0], func(t *testing.T) {
			wait := filepath.Join(home, argv[0]+".go")
			cmd := exec.Command(bin, append([]string{"forge"}, argv...)...)
			cmd.Env = append(env, "FG_WAIT="+wait)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			r := bufio.NewReader(out)
			first := make(chan string, 1)
			go func() { l, _ := r.ReadString('\n'); first <- l }()
			// gh waits for the file before it ends: "first" arrives before that only if its
			// stdout is the binary's own, not captured until gh exits.
			select {
			case l := <-first:
				if l != "first\n" {
					t.Errorf("first line %q, want \"first\\n\"", l)
				}
			case <-time.After(4 * time.Second):
				t.Error("gh's first line did not arrive while gh was still running: its output is not streamed")
				if err := os.WriteFile(wait, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				<-first
			}
			if err := os.WriteFile(wait, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			rest, _ := io.ReadAll(r)
			if err := cmd.Wait(); err != nil {
				t.Fatalf("squad forge %s: %v", argv[0], err)
			}
			if !strings.Contains(string(rest), "second\n") {
				t.Errorf("rest of the output %q, want \"second\\n\"", rest)
			}
		})
	}
}

// The bots and the prechecks call <home>/bin/squad forge, with no SQUAD_HOME or with another
// squad's: the binary of a home serves that home (its forge.json, claim.lock and taken.json), as
// <home>/forge.py served its own folder.
func TestAHomesBinaryServesItsHome(t *testing.T) {
	bin, home, env := fakeGH(t)
	if err := os.Mkdir(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(home, "bin", "squad")
	if err := os.WriteFile(own, b, 0o755); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir() // another squad's home, with a forge.json the helper must not read
	if err := os.WriteFile(filepath.Join(other, "forge.json"), []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, sh := range []string{"", other} {
		var e []string
		for _, kv := range env {
			if !strings.HasPrefix(kv, "SQUAD_HOME=") {
				e = append(e, kv)
			}
		}
		if sh != "" {
			e = append(e, "SQUAD_HOME="+sh)
		}
		cmd := exec.Command(own, "forge", "issue-claim", "-R", "o/r", "7", "--with", "factory:ready", "--lock", "factory:in-progress")
		cmd.Env = e
		out, _ := cmd.CombinedOutput()
		if strings.Contains(string(out), "forge.json") {
			t.Errorf("SQUAD_HOME=%q: <home>/bin/squad did not read <home>/forge.json: %s", sh, out)
		}
		if _, err := os.Stat(filepath.Join(home, "claim.lock")); err != nil {
			t.Errorf("SQUAD_HOME=%q: no claim.lock in the binary's home: the helper ran elsewhere (%s)", sh, out)
		}
		if _, err := os.Stat(filepath.Join(other, "claim.lock")); err == nil {
			t.Errorf("SQUAD_HOME=%q: the helper took the lock of another squad", sh)
		}
		os.Remove(filepath.Join(home, "claim.lock"))
	}
}
