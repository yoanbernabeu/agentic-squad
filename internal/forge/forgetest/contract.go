package forgetest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
)

// The forge contract: one table of cases per verb, shared by both adapters, in
// testdata/contract/<verb>.json. A case is argv in (the forge helper's arguments, the gh or glab
// answers, the files of the home) and everything out (exit code, stdout, stderr, every gh or glab
// call with its --input body, the queue file, temporary files left behind).
//
// The tables were recorded from the reference, squad/forge.py, run against the same answers (#59
// step 1): the Go adapters must give the same result, byte for byte. forge.py and its recorder
// went in #59 step 3; the recorded results stay as they are, the contract. A new case is written
// into its table by hand, its result reviewed in the PR's diff.

// Case is one row of the contract.
type Case struct {
	Name  string   `json:"name"`
	Forge string   `json:"forge"`
	Args  []string `json:"args"`
	// Config is forge.json: "github" or "gitlab" for the usual one, "-" for none, else the text.
	Config string `json:"config"`
	// Answers are the recorded gh and glab answers, by the start of the call (see Fake).
	Answers map[string][]Answer `json:"answers,omitempty"`
	// Missing names the tools that are not installed.
	Missing []string `json:"missing,omitempty"`
	// Files are written to the home before the run; {home} in a value, a key or an argument is
	// its path. A value starting with base64: is given in base64 (bytes that are not UTF-8).
	Files map[string]string `json:"files,omitempty"`
	Want  Want              `json:"want"`
}

// Want is what the reference did.
type Want struct {
	RC     int    `json:"rc"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	// Calls are every gh or glab call, in order: its Line, and the body of a glab write.
	Calls []WantCall `json:"calls"`
	// Taken is taken.json after the run, "-" when there is none.
	Taken string `json:"taken"`
	// TmpLeft lists the temporary files left behind (always none).
	TmpLeft []string `json:"tmp_left,omitempty"`
}

// WantCall is one call of the reference.
type WantCall struct {
	Line  string `json:"line"`
	Input string `json:"input,omitempty"`
}

// Table is one verb's cases.
type Table struct {
	Verb  string `json:"verb"`
	Cases []Case `json:"cases"`
}

// ConfigText is the forge.json text of a case's Config ("" for none).
func ConfigText(config string) string {
	switch config {
	case "github":
		return GitHubJSON + "\n"
	case "gitlab":
		return GitLabJSON + "\n"
	case "-":
		return ""
	}
	return config
}

// Dir is the contract's testdata directory.
func Dir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", "contract")
}

// Tables loads every verb's table.
func Tables(t *testing.T) []Table {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(Dir(), "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no contract table in %s (%v)", Dir(), err)
	}
	var tables []Table
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var tb Table
		if err := json.Unmarshal(raw, &tb); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		tables = append(tables, tb)
	}
	return tables
}

// FileBytes is the content of a Files value.
func FileBytes(v, home string) []byte {
	if strings.HasPrefix(v, "base64:") {
		raw, err := base64.StdEncoding.DecodeString(v[len("base64:"):])
		if err != nil {
			panic(err)
		}
		return raw
	}
	return []byte(Expand(v, home))
}

// Expand puts the home's path in place of {home}.
func Expand(s, home string) string { return strings.ReplaceAll(s, "{home}", home) }

var requestFile = regexp.MustCompile(`forge-(split|gitlab)-[A-Za-z0-9_]+\.(md|json)`)

// Fold puts {home} and {tmp} back in place of the run's paths, and <random> in place of the
// random part of a temporary request file's name.
func Fold(s, home, tmp string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, home, "{home}"), tmp, "{tmp}")
	return requestFile.ReplaceAllString(s, "forge-$1-<random>.$2")
}

// Leftovers lists the files of dir.
func Leftovers(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

// Replay runs every case of the forge (github or gitlab) through dispatch, the squad's
// `forge` command, against the case's recorded answers, and compares the result with the
// reference's.
func Replay(t *testing.T, forgeName string, dispatch func(*forge.Env, []string) int) {
	n := 0
	for _, tb := range Tables(t) {
		for _, c := range tb.Cases {
			if c.Forge != forgeName {
				continue
			}
			n++
			c := c
			t.Run(tb.Verb+"/"+c.Name, func(t *testing.T) { replay(t, c, dispatch) })
		}
	}
	if n == 0 {
		t.Fatalf("no %s case in the contract", forgeName)
	}
}

func replay(t *testing.T, c Case, dispatch func(*forge.Env, []string) int) {
	home, tmp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if cfg := ConfigText(c.Config); cfg != "" {
		if err := os.WriteFile(filepath.Join(home, "forge.json"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range c.Files {
		if err := os.WriteFile(filepath.Join(home, name), FileBytes(body, home), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake := New()
	for k, v := range c.Answers {
		fake.On(Expand(k, home), v...)
	}
	fake.Missing = c.Missing
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	e := &forge.Env{Home: home, Stdin: strings.NewReader(""), Stdout: out, Stderr: errb, Run: fake,
		Now:   func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) },
		Sleep: func(time.Duration) {}}
	var args []string
	for _, a := range c.Args {
		args = append(args, Expand(a, home))
	}
	rc := dispatch(e, args)

	if rc != c.Want.RC {
		t.Errorf("exit %d, want %d", rc, c.Want.RC)
	}
	if got := Fold(out.String(), home, tmp); got != c.Want.Stdout {
		t.Errorf("stdout:\n got %q\nwant %q", got, c.Want.Stdout)
	}
	if got := Fold(errb.String(), home, tmp); got != c.Want.Stderr {
		t.Errorf("stderr:\n got %q\nwant %q", got, c.Want.Stderr)
	}
	var calls []WantCall
	for _, call := range fake.Calls {
		calls = append(calls, WantCall{Line: Fold(Line(call.Argv), home, tmp), Input: Fold(call.Input, home, tmp)})
	}
	if !equalCalls(calls, c.Want.Calls) {
		t.Errorf("calls:\n got %s\nwant %s", show(calls), show(c.Want.Calls))
	}
	taken := "-"
	if raw, err := os.ReadFile(filepath.Join(home, "taken.json")); err == nil {
		taken = string(raw)
	}
	if taken != c.Want.Taken {
		t.Errorf("taken.json %q, want %q", taken, c.Want.Taken)
	}
	if left := Leftovers(tmp); len(left) != len(c.Want.TmpLeft) {
		t.Errorf("temporary files left %v, want %v", left, c.Want.TmpLeft)
	}
	if t.Failed() {
		t.Logf("args %q", c.Args)
	}
}

func equalCalls(a, b []WantCall) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func show(calls []WantCall) string {
	var b strings.Builder
	for _, c := range calls {
		b.WriteString("\n    " + c.Line)
		if c.Input != "" {
			b.WriteString("  <<< " + c.Input)
		}
	}
	if b.Len() == 0 {
		return "(none)"
	}
	return b.String()
}
