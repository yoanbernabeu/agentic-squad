package render

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The release queue's git steps (#77), run as the rendered SOULs give them, in throwaway repos
// whose moved main is the remote-tracking ref origin/main. Needs bash and git.

// repo is a throwaway git repo with a fixed identity and no user or system config.
type repo struct {
	t   *testing.T
	dir string
}

func (g repo) git(args ...string) string {
	g.t.Helper()
	out, err := g.gitErr(args...)
	if err != nil {
		g.t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(out)
}

func (g repo) gitErr(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "core.fileMode=true", "-c", "init.defaultBranch=main",
		"-c", "merge.conflictstyle=merge"}, args...)...)
	cmd.Dir = g.dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (g repo) write(path, text string) {
	g.t.Helper()
	p := filepath.Join(g.dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		g.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		g.t.Fatal(err)
	}
}

func (g repo) read(path string) string {
	b, _ := os.ReadFile(filepath.Join(g.dir, path))
	return string(b)
}

// setLine sets line n (from 1) of path to text.
func (g repo) setLine(path string, n int, text string) {
	lines := strings.Split(g.read(path), "\n")
	lines[n-1] = text
	g.write(path, strings.Join(lines, "\n"))
}

func (g repo) commit(msg string) string {
	g.git("add", "-A")
	g.git("commit", "-q", "--allow-empty", "-m", msg)
	return g.git("rev-parse", "HEAD")
}

func numbered(format string, n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(strings.Replace(format, "%d", strconv.Itoa(i), 1) + "\n")
	}
	return b.String()
}

// releaseRepo is a repo whose main holds the base files, with origin/main at main and the
// branch "topic" checked out.
func releaseRepo(t *testing.T) repo {
	t.Helper()
	g := repo{t, t.TempDir()}
	g.git("init", "-q")
	g.write("a.txt", numbered("line %d", 30))
	g.write("b.txt", "b\n")
	g.write("c.txt", numbered("c%d", 6))
	g.write("d.txt", "d\n")
	g.write("r.txt", numbered("r%d", 10))
	g.write("src/a.sh", "echo a\n")
	g.write("src/b.sh", "echo b\nexit 0\n")
	g.commit("base")
	g.git("update-ref", "refs/remotes/origin/main", "HEAD")
	g.git("checkout", "-q", "-b", "topic")
	return g
}

// topic1 is the topic's first commit: a.txt line 15 and c.txt line 3.
func (g repo) topic1() string {
	g.setLine("a.txt", 15, "topic15")
	g.setLine("c.txt", 3, "topicC")
	return g.commit("T1")
}

// mainMove commits change on main, moves origin/main there, and goes back to the topic.
func (g repo) mainMove(change func()) {
	g.git("checkout", "-q", "main")
	change()
	g.commit("main")
	g.git("update-ref", "refs/remotes/origin/main", "HEAD")
	g.git("checkout", "-q", "topic")
}

func (g repo) mergeMain() error {
	_, err := g.gitErr("merge", "-q", "--no-ff", "--no-edit", "main")
	return err
}

// releaseCheck is the sh block of review's "Release Go check" (#77 AC11), as rendered.
func releaseCheck(t *testing.T) string {
	t.Helper()
	out, _ := renderInto(t, project(t, "default"))
	for _, b := range shBlocks(read(t, out, "bots", "review", "SOUL.md")) {
		if strings.Contains(b, "fp() {") {
			return b
		}
	}
	t.Fatal("review's SOUL has no Release Go check block")
	return ""
}

var fpLine = regexp.MustCompile(`^([0-9a-f]{64}|-) ([0-9a-f]{64}|-) (.+)$`)

// check runs the block with <A> and <H> and gives its result as review records it: "same", or
// "differs <files>" (also when <A> is not an ancestor of <H>), and the lines by path.
func (g repo) check(block, a, h string) (string, map[string][2]string) {
	g.t.Helper()
	script := strings.NewReplacer("<A>", a, "<H>", h).Replace(block)
	cmd := exec.Command("bash", "-c", script)
	cmd.Dir = g.dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.Output()
	if err != nil {
		g.t.Fatalf("the block fails: %v", err)
	}
	lines := map[string][2]string{}
	var differ []string
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		m := fpLine.FindStringSubmatch(l)
		if m == nil {
			g.t.Fatalf("not a check line: %q in\n%s", l, out)
		}
		if _, dup := lines[m[3]]; dup {
			g.t.Fatalf("two lines for %s", m[3])
		}
		lines[m[3]] = [2]string{m[1], m[2]}
		if m[1] != m[2] {
			differ = append(differ, m[3])
		}
	}
	if _, err := g.gitErr("merge-base", "--is-ancestor", a, h); err != nil || len(differ) > 0 {
		return "differs " + strings.Join(differ, " | "), lines
	}
	return "same", lines
}

// equal says the path has one line, the same on both sides, present on both.
func equal(lines map[string][2]string, path string) bool {
	l, ok := lines[path]
	return ok && l[0] == l[1] && l[0] != "-"
}

// Release queue (#77 AC11, AC14): review's check says "same" exactly when only main came in
// since the owner's Go, whatever main changed, and "differs" for any change of the topic's own.
func TestRuleReleaseGoHoldsOnlyWhenOnlyMainCameIn(t *testing.T) {
	block := releaseCheck(t)
	for _, c := range []struct {
		name, want string
		run        func(g repo) (a, h string)
		lines      func(l map[string][2]string) bool
	}{
		{"main changes lines far from the topic's, shifts them, changes other files", "same", func(g repo) (string, string) {
			a := g.topic1()
			g.mainMove(func() {
				g.setLine("a.txt", 5, "main5")
				g.setLine("a.txt", 28, "main28")
				g.write("a.txt", "top1\ntop2\n"+g.read("a.txt"))
				g.write("b.txt", "b2\n")
			})
			g.mergeMain()
			return a, g.git("rev-parse", "HEAD")
		}, func(l map[string][2]string) bool { return equal(l, "a.txt") && equal(l, "c.txt") }},
		{"main and the topic change the same line, resolved in the merge", "differs a.txt", func(g repo) (string, string) {
			a := g.topic1()
			g.mainMove(func() { g.setLine("a.txt", 15, "main15") })
			if g.mergeMain() != nil {
				g.write("a.txt", g.git("show", "HEAD:a.txt")+"\n")
				g.setLine("a.txt", 15, "topic15main15")
				g.git("add", "-A")
				g.git("commit", "-q", "--no-edit")
			}
			return a, g.git("rev-parse", "HEAD")
		}, func(l map[string][2]string) bool { return equal(l, "c.txt") }},
		{"one more topic commit after the update", "differs c.txt", func(g repo) (string, string) {
			a := g.topic1()
			g.mainMove(func() { g.write("b.txt", "b2\n") })
			g.mergeMain()
			g.setLine("c.txt", 5, "later")
			return a, g.commit("later")
		}, func(l map[string][2]string) bool { return equal(l, "a.txt") }},
		{"a whitespace-only change to a topic line", "differs a.txt", func(g repo) (string, string) {
			a := g.topic1()
			g.setLine("a.txt", 15, "topic15 ")
			return a, g.commit("ws")
		}, nil},
		{"a mode change after the Go", "differs c.txt", func(g repo) (string, string) {
			a := g.topic1()
			os.Chmod(filepath.Join(g.dir, "c.txt"), 0o755)
			return a, g.commit("mode")
		}, nil},
		{"a file the topic deletes, untouched by main", "same", func(g repo) (string, string) {
			g.setLine("a.txt", 15, "topic15")
			os.Remove(filepath.Join(g.dir, "d.txt"))
			a := g.commit("T1")
			g.mainMove(func() { g.write("b.txt", "b2\n") })
			g.mergeMain()
			return a, g.git("rev-parse", "HEAD")
		}, func(l map[string][2]string) bool { return equal(l, "d.txt") }},
		{"a binary file the topic adds, untouched by main", "same", func(g repo) (string, string) {
			g.topic1()
			g.write("bin.dat", "\x00\x01\x02bin\xff")
			a := g.commit("bin")
			g.mainMove(func() { g.write("b.txt", "b2\n") })
			g.mergeMain()
			return a, g.git("rev-parse", "HEAD")
		}, func(l map[string][2]string) bool { return equal(l, "bin.dat") }},
		{"a path with a space and a *, read literally", "differs x zy.txt", func(g repo) (string, string) {
			g.topic1()
			g.write("x *y.txt", "star\n")
			g.write("x zy.txt", "zy\n")
			a := g.commit("paths")
			g.mainMove(func() { g.write("b.txt", "b2\n") })
			g.mergeMain()
			g.write("x zy.txt", "zy2\n")
			return a, g.commit("zy")
		}, func(l map[string][2]string) bool { return equal(l, "x *y.txt") }},
		{"<H> is <A>, main unmoved", "same", func(g repo) (string, string) {
			a := g.topic1()
			return a, a
		}, func(l map[string][2]string) bool { return equal(l, "a.txt") }},
		{"a rename by the topic is two lines", "same", func(g repo) (string, string) {
			g.topic1()
			g.git("mv", "r.txt", "r2.txt")
			a := g.commit("rename")
			g.mainMove(func() { g.write("b.txt", "b2\n") })
			g.mergeMain()
			return a, g.git("rev-parse", "HEAD")
		}, func(l map[string][2]string) bool { return equal(l, "r2.txt") && equal(l, "r.txt") }},
		{"<A> is not an ancestor of <H>", "differs ", func(g repo) (string, string) {
			a := g.topic1()
			k := g.git("commit-tree", g.git("rev-parse", a+"^{tree}"), "-p", g.git("rev-parse", a+"^"), "-m", "same tree, another commit")
			return a, k
		}, nil},
		{"the same added line moved by a later topic commit", "differs a.txt", func(g repo) (string, string) {
			lines := strings.Split(g.read("a.txt"), "\n")
			g.write("a.txt", strings.Join(append(append(append([]string{}, lines[:10]...), "NEW"), lines[10:]...), "\n"))
			a := g.commit("add-new")
			lines = strings.Split(g.read("a.txt"), "\n")
			lines = append(lines[:10], lines[11:]...)
			g.write("a.txt", strings.Join(append(append(append([]string{}, lines[:22]...), "NEW"), lines[22:]...), "\n"))
			return a, g.commit("move-new")
		}, nil},
		{"main changes a line within 3 lines of a topic line", "differs a.txt", func(g repo) (string, string) {
			a := g.topic1()
			g.mainMove(func() { g.setLine("a.txt", 17, "main17") })
			g.mergeMain()
			return a, g.git("rev-parse", "HEAD")
		}, func(l map[string][2]string) bool { return equal(l, "c.txt") }},
		{"a fixture re-frozen after the merge of main", "differs tests/fixtures/f.txt", func(g repo) (string, string) {
			g.write("tests/fixtures/f.txt", g.read("src/b.sh"))
			g.write("src/a.sh", "echo a2\n")
			a := g.commit("topic")
			g.mainMove(func() { g.write("src/b.sh", "echo b\necho b2\nexit 0\n") })
			g.mergeMain()
			g.write("tests/fixtures/f.txt", g.read("src/b.sh"))
			return a, g.commit("refreeze")
		}, func(l map[string][2]string) bool { _, b := l["src/b.sh"]; return equal(l, "src/a.sh") && !b }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			g := releaseRepo(t)
			a, h := c.run(g)
			got, lines := g.check(block, a, h)
			if got != c.want && !(c.want == "differs " && strings.HasPrefix(got, "differs")) {
				t.Errorf("result %q, want %q; lines %v", got, c.want, lines)
			}
			if c.lines != nil && !c.lines(lines) {
				t.Errorf("lines %v", lines)
			}
		})
	}
}

// Release queue (#77 AC7): release sends a branch behind main back to dev, whether it conflicts
// or not, and goes on once main is merged; the test is the rendered one.
func TestRuleReleaseSendsABranchBehindMainBackToDev(t *testing.T) {
	out, _ := renderInto(t, project(t, "default"))
	test := regexp.MustCompile(`git merge-base --is-ancestor \S+ <H>`).FindString(read(t, out, "bots", "release", "SOUL.md"))
	if test == "" {
		t.Fatal("release's SOUL has no is-ancestor test")
	}
	isa := func(g repo) int {
		cmd := exec.Command("bash", "-c", strings.Replace(test, "<H>", g.git("rev-parse", "topic"), 1))
		cmd.Dir = g.dir
		if err := cmd.Run(); err != nil {
			if e, ok := err.(*exec.ExitError); ok {
				return e.ExitCode()
			}
			t.Fatal(err)
		}
		return 0
	}
	g := releaseRepo(t)
	g.topic1()
	g.mainMove(func() { g.write("b.txt", "b2\n") })
	if rc := isa(g); rc != 1 {
		t.Errorf("behind main: exit %d, want 1", rc)
	}
	g.mergeMain()
	if rc := isa(g); rc != 0 {
		t.Errorf("main merged: exit %d, want 0", rc)
	}
	g = releaseRepo(t)
	g.topic1()
	g.mainMove(func() { g.setLine("a.txt", 15, "main15") })
	if rc := isa(g); rc != 1 {
		t.Errorf("behind main with a conflict: exit %d, want 1", rc)
	}
}

// Release queue (#77 AC1): the gatekeeper's ask records the branch head, read in the reference
// clone with the rendered command.
func TestRuleReleaseAskRecordsTheBranchHead(t *testing.T) {
	out, _ := renderInto(t, project(t, "default"))
	cmd := regexp.MustCompile("git -C [^\\s`]+ ls-remote origin refs/heads/<branch>").FindString(read(t, out, "bots", "gatekeeper", "SOUL.md"))
	if cmd == "" || !strings.HasPrefix(cmd, "git -C "+goldenClone+" ") {
		t.Fatalf("the gatekeeper's ls-remote: %q", cmd)
	}
	origin := repo{t, t.TempDir()}
	origin.git("init", "-q", "--bare")
	g := releaseRepo(t)
	g.write("x.txt", "x\n")
	head := g.commit("topic-x")
	g.git("push", "-q", origin.dir, "topic:refs/heads/factory/1-a")
	clone := filepath.Join(t.TempDir(), "clone")
	g.git("clone", "-q", origin.dir, clone)
	run := exec.Command("bash", "-c", strings.NewReplacer(goldenClone, clone, "<branch>", "factory/1-a").Replace(cmd))
	got, err := run.Output()
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimRight(string(got), "\n"), "\n"); len(lines) != 1 || strings.Fields(lines[0])[0] != head {
		t.Errorf("ls-remote printed %q, want one line for %s", got, head)
	}
}
