// Package forgetest is a fake forge for the tests: a forge.Runner that answers gh and glab calls
// from recorded answers, and logs every call.
package forgetest

import (
	"bytes"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
)

// Answer is what one call prints and exits with. An Out starting with base64: is given in base64
// (bytes that are not UTF-8).
type Answer struct {
	Out string `json:"out,omitempty"`
	Err string `json:"err,omitempty"`
	RC  int    `json:"rc,omitempty"`
}

// Call is one logged call: its argv, and the content of its request file (see Line).
type Call struct {
	Argv  []string
	Input string
}

// Line is a call's argv joined with spaces, the path of a temporary request file written
// <input>: a glab --input file, or a --body-file the split verbs write (forge-split-*.md). They
// are named anew on every run.
func Line(argv []string) string {
	norm := append([]string(nil), argv...)
	for i := range norm {
		if i+1 < len(norm) && isRequestFile(norm[i], norm[i+1]) {
			norm[i+1] = "<input>"
		}
	}
	return strings.Join(norm, " ")
}

func isRequestFile(option, path string) bool {
	return option == "--input" || option == "--body-file" && strings.HasPrefix(filepath.Base(path), "forge-split-")
}

// Fake answers calls by the start of their Line: the longest matching key
// wins. A key may hold several answers, served in turn (the last one repeats). A call with no
// answer exits 1 with "fake: no answer" on stderr.
type Fake struct {
	mu      sync.Mutex
	Answers map[string][]Answer
	served  map[string]int
	Calls   []Call
	// Missing lists the tools that cannot be started (as if not installed).
	Missing []string
}

// New returns a fake with no answers.
func New() *Fake { return &Fake{Answers: map[string][]Answer{}, served: map[string]int{}} }

// On records the answers of a call.
func (f *Fake) On(key string, answers ...Answer) *Fake {
	f.Answers[key] = answers
	return f
}

// Run implements forge.Runner.
func (f *Fake) Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.Missing {
		if argv[0] == m {
			return 0, os.ErrNotExist
		}
	}
	c := Call{Argv: append([]string(nil), argv...)}
	for i, a := range argv {
		if i+1 < len(argv) && isRequestFile(a, argv[i+1]) {
			raw, _ := os.ReadFile(argv[i+1])
			c.Input = string(raw)
		}
	}
	f.Calls = append(f.Calls, c)
	line := Line(argv)
	best, found := Match(f.Answers, line)
	if !found {
		if stderr != nil {
			io.WriteString(stderr, "fake: no answer for "+line+"\n")
		}
		return 1, nil
	}
	list := f.Answers[best]
	i := f.served[best]
	if i >= len(list) {
		i = len(list) - 1
	}
	f.served[best]++
	a := list[i]
	if stdout != nil {
		if strings.HasPrefix(a.Out, "base64:") {
			raw, _ := base64.StdEncoding.DecodeString(a.Out[len("base64:"):])
			stdout.Write(raw)
		} else {
			io.WriteString(stdout, a.Out)
		}
	}
	if stderr != nil {
		io.WriteString(stderr, a.Err)
	}
	return a.RC, nil
}

// Lines returns every logged call, its argv joined with spaces.
func (f *Fake) Lines() []string {
	var out []string
	for _, c := range f.Calls {
		out = append(out, strings.Join(c.Argv, " "))
	}
	return out
}

// Env is a run of the helper against a fake, in a temporary home holding forge.json.
type Env struct {
	*forge.Env
	Fake   *Fake
	Out    *bytes.Buffer
	ErrBuf *bytes.Buffer
}

// GitHubJSON and GitLabJSON are forge.json for each forge.
const (
	GitHubJSON = `{"type": "github", "url": "https://github.com"}`
	GitLabJSON = `{"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}`
	GitLabAPI  = "https://git.example.com:8443/gitlab/api/v4/"
)

// NewEnv returns an env whose home holds forge.json (none when config is "").
func NewEnv(t *testing.T, config string) *Env {
	t.Helper()
	home := t.TempDir()
	if config != "" {
		if err := os.WriteFile(home+"/forge.json", []byte(config+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fake := New()
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	return &Env{
		Env: &forge.Env{Home: home, Stdout: out, Stderr: errb, Run: fake,
			Now:   func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) },
			Sleep: func(time.Duration) {}},
		Fake: fake, Out: out, ErrBuf: errb,
	}
}

// Match returns the longest key that starts line (the whole line, or up to a space). A key
// ending with * matches any line that starts with the rest (every page of one read, say).
func Match(answers map[string][]Answer, line string) (string, bool) {
	best, found := "", false
	for k := range answers {
		hit := line == k || strings.HasPrefix(line, k+" ")
		if strings.HasSuffix(k, "*") {
			hit = strings.HasPrefix(line, k[:len(k)-1])
		}
		if hit && (!found || len(k) > len(best)) {
			best, found = k, true
		}
	}
	return best, found
}

// Count is the number of calls so far (safe while a run is going on).
func (f *Fake) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.Calls)
}
