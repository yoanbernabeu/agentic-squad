package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/render"
)

// answer is what a fake program prints and exits with.
type answer struct {
	out, err string
	rc       int
}

// fakeRun is the programs the commands start: each call logged, answered by the longest
// matching prefix of its arguments (joined by spaces), else by a run of the real program when
// real is set, else exit 0 and nothing printed.
type fakeRun struct {
	answers map[string]answer
	real    bool
	calls   []string
}

func (f *fakeRun) Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	line := strings.Join(argv, " ")
	f.calls = append(f.calls, line)
	best, found := "", false
	for k := range f.answers {
		if (line == k || strings.HasPrefix(line, k+" ")) && len(k) >= len(best) {
			best, found = k, true
		}
	}
	if found {
		a := f.answers[best]
		io.WriteString(stdout, a.out)
		io.WriteString(stderr, a.err)
		return a.rc, nil
	}
	if f.real {
		return forge.Exec{}.Run(argv, stdin, stdout, stderr)
	}
	return 0, nil
}

// called is the calls whose line starts with prefix.
func (f *fakeRun) called(prefix string) []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// world is a fake server: its environment, its programs, what the command printed.
type world struct {
	env    map[string]string
	run    *fakeRun
	stdout bytes.Buffer
	stderr bytes.Buffer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	home := t.TempDir()
	return &world{
		env: map[string]string{"HOME": home},
		run: &fakeRun{answers: map[string]answer{}},
	}
}

func (w *world) sys() *Sys {
	w.stdout.Reset()
	w.stderr.Reset()
	w.run.calls = nil
	return &Sys{
		Getenv: func(k string) string { return w.env[k] },
		Run:    w.run,
		Stdout: &w.stdout,
		Stderr: &w.stderr,
		Now:    func() time.Time { return time.Date(2026, 12, 23, 10, 11, 12, 0, time.Local) },
	}
}

func (w *world) answer(prefix, out string) { w.run.answers[prefix] = answer{out: out} }
func (w *world) fail(prefix, stderr string, rc int) {
	w.run.answers[prefix] = answer{err: stderr, rc: rc}
}
func (w *world) lines() []string                { return splitLines(w.stdout.String()) }
func (w *world) home() string                   { return w.env["HOME"] }
func (w *world) setenv(k, v string)             { w.env[k] = v }
func splitLines(s string) []string              { return strings.Split(strings.TrimSuffix(s, "\n"), "\n") }
func writeFile(t *testing.T, path, text string) { t.Helper(); mustWrite(t, path, text, 0o644) }
func mustMkdir(t *testing.T, path string)       { t.Helper(); must(t, os.MkdirAll(path, 0o755)) }
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	return string(b)
}
func exists(path string) bool { _, err := os.Lstat(path); return err == nil }
func mustWrite(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(text), mode))
}

// profileClone is a folder holding .factory/project.yaml (no git: render's --project modes).
func profileClone(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".factory", "project.yaml"), text)
	return dir
}

// renderedHome renders the profile into a home as render.sh leaves it (clone file included).
func renderedHome(t *testing.T, text, home string) {
	t.Helper()
	kit := &render.Kit{Dir: kitRoot(t)}
	cl := profileClone(t, text)
	p, err := render.Load(projectFile(cl), kit)
	must(t, err)
	_, err = kit.Render(p, render.Options{Project: cl, Out: home, Kit: kitRoot(t)})
	must(t, err)
	writeFile(t, filepath.Join(home, "clone"), cl+"\n")
}
