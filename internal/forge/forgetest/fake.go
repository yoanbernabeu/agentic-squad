// Package forgetest is a fake forge for the tests: a forge.Runner that answers gh and glab calls
// from recorded answers, and logs every call.
package forgetest

import (
	"bytes"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
)

// Answer is what one call prints and exits with.
type Answer struct {
	Out string
	Err string
	RC  int
}

// Call is one logged call: its argv, and the content of its --input file (a glab write).
type Call struct {
	Argv  []string
	Input string
}

// Fake answers calls by the start of their argv joined with spaces: the longest matching key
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
		if a == "--input" && i+1 < len(argv) {
			raw, _ := os.ReadFile(argv[i+1])
			c.Input = string(raw)
		}
	}
	f.Calls = append(f.Calls, c)
	line := strings.Join(argv, " ")
	best := ""
	found := false
	for k := range f.Answers {
		if (line == k || strings.HasPrefix(line, k+" ")) && (!found || len(k) > len(best)) {
			best, found = k, true
		}
	}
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
		io.WriteString(stdout, a.Out)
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
