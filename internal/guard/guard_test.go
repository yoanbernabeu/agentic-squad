// Package guard tests factory-guard, the merge guard every squad repo runs on its PRs: the `run:`
// script of templates/.github/workflows/factory-guard.yml, run as is in throwaway repos (#21,
// #48, #60). Needs bash, git 2.36 or later and yq v4 (the script reads the lanes with yq).
package guard

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

func kitFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// script is the guard's step, from the template workflow, reading the lanes from dir's copy of
// the base profile instead of /tmp/project.yaml.
func script(t *testing.T, dir string) string {
	t.Helper()
	if _, err := exec.LookPath("yq"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("yq v4 is needed to run factory-guard")
		}
		t.Skip("no yq: factory-guard reads the lanes with it")
	}
	data, err := pyyaml.Load(kitFile(t, "templates/.github/workflows/factory-guard.yml"))
	if err != nil {
		t.Fatal(err)
	}
	steps := data.(*pyyaml.Map).Get("jobs").(*pyyaml.Map).Get("guard").(*pyyaml.Map).Get("steps").([]any)
	run, _ := steps[1].(*pyyaml.Map).Get("run").(string)
	if !strings.Contains(run, "/tmp/project.yaml") {
		t.Fatalf("the guard's step: %q", run)
	}
	return strings.ReplaceAll(run, "/tmp/project.yaml", filepath.Join(dir, "project.yaml"))
}

// topicRepo is a throwaway repo: main and the topic branch factory/1-a at the first commit, the
// lanes specs/, tests/ and the protected .github/ and .factory/.
type topicRepo struct {
	t          *testing.T
	dir, guard string
	base       string
	n          int
}

func newRepo(t *testing.T) *topicRepo {
	t.Helper()
	return newRepoWith(t, "tests/", "tests/a.sh", "src/a.sh", "src/b.sh", "src/c.sh", "specs/1-a.md", ".github/workflows/ci.yml")
}

// newRepoWith is newRepo with tests as the YAML value of paths.tests and these files at the
// first commit.
func newRepoWith(t *testing.T, tests string, files ...string) *topicRepo {
	t.Helper()
	r := &topicRepo{t: t, dir: filepath.Join(t.TempDir(), "r")}
	r.guard = script(t, filepath.Dir(r.dir))
	os.MkdirAll(r.dir, 0o755)
	r.git("init", "-q", "-b", "main")
	r.write(".factory/project.yaml", "paths:\n  specs: specs/\n  tests: "+tests+"\n  protected: [.github/, .factory/]\n")
	for _, f := range files {
		r.write(f, "init\n")
	}
	r.base = r.commit("init", "")
	r.git("branch", "-q", "factory/1-a")
	return r
}

func (r *topicRepo) gitErr(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "merge.conflictstyle=merge"}, args...)...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (r *topicRepo) git(args ...string) string {
	r.t.Helper()
	out, err := r.gitErr(args...)
	if err != nil {
		r.t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return out
}

func (r *topicRepo) write(path, text string) {
	r.t.Helper()
	p := filepath.Join(r.dir, path)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// commit commits everything, with a Factory-Role trailer when role is set; the commit's sha.
func (r *topicRepo) commit(subject, role string) string {
	r.t.Helper()
	r.git("add", "-A")
	args := []string{"commit", "-q", "--allow-empty", "-m", subject}
	if role != "" {
		args = append(args, "-m", "Factory-Role: "+role)
	}
	r.git(args...)
	return r.git("rev-parse", "HEAD")
}

// change sets a file to text and commits it.
func (r *topicRepo) change(path, text, role string) string {
	r.write(path, text+"\n")
	return r.commit("change "+path, role)
}

// moved ends main's changes: origin/main is main's tip, as on a PR; main's sha.
func (r *topicRepo) moved() string {
	m := r.git("rev-parse", "main")
	r.git("update-ref", "refs/remotes/origin/main", m)
	return m
}

// merge starts a merge of ref, with no commit; the files in conflict.
func (r *topicRepo) merge(ref string) []string {
	r.gitErr("merge", "-q", "--no-ff", "--no-commit", ref)
	out := r.git("diff", "--name-only", "--diff-filter=U")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// mergeCommit commits the merge in progress with the message of #60 AC3; its sha.
func (r *topicRepo) mergeCommit(m, role string) string {
	msg := "merge: bring main " + m[:7] + " into #1\n\nRefs #1\n\n"
	if role != "" {
		msg += "Factory-Role: " + role + "\n"
	}
	msg += "Co-Authored-By: A. Person <a.person@example.com>\n"
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
	return r.git("rev-parse", "HEAD")
}

// run runs the guard on the topic's PR range as GitHub Actions runs a `run:` step (bash -e), in
// a UTF-8 locale: exit code and output.
func (r *topicRepo) run() (int, string) {
	r.t.Helper()
	cmd := exec.Command("bash", "-e", "-c", r.guard)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "BASE="+r.base, "HEAD="+r.git("rev-parse", "HEAD"), "REF=factory/1-a", "BASE_REF=main",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C.UTF-8")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return e.ExitCode(), string(out)
		}
		r.t.Fatal(err)
	}
	return 0, string(out)
}

// passes says the guard passes and names each commit with its ✅ line.
func (r *topicRepo) passes(shas ...string) {
	r.t.Helper()
	rc, out := r.run()
	if rc != 0 {
		r.t.Errorf("the guard fails:\n%s", out)
	}
	for _, s := range shas {
		if !strings.Contains(out, "✅ "+s[:7]+" ") {
			r.t.Errorf("no ✅ line for %s:\n%s", s[:7], out)
		}
	}
}

// fails says the guard fails and lists exactly these files.
func (r *topicRepo) fails(files ...string) string {
	r.t.Helper()
	rc, out := r.run()
	var listed []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "  - ") {
			listed = append(listed, l[4:])
		}
	}
	if rc != 1 || strings.Join(listed, "|") != strings.Join(files, "|") {
		r.t.Errorf("exit %d, listed %q, want 1 and %q:\n%s", rc, listed, files, out)
	}
	return out
}

func same(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The merge guard is one workflow: the kit's own and the template every squad copies (#60
// AC16, #77 AC21).
func TestRuleMergeGuardIsTheTemplate(t *testing.T) {
	if kitFile(t, ".github/workflows/factory-guard.yml") != kitFile(t, "templates/.github/workflows/factory-guard.yml") {
		t.Error(".github/workflows/factory-guard.yml is not the template's")
	}
}

// Merge guard (#21): each role commits in its own lane only; on a squad branch a commit with no
// role is held to the dev lane.
func TestRuleMergeGuardKeepsEachRoleInItsLane(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		role, path string
		ok         bool
	}{
		{"spec", "specs/2-b.md", true}, {"tests", "tests/b.sh", true}, {"dev", "src/x.sh", true},
		{"dev", "tests/a.sh", false}, {"dev", "specs/1-a.md", false}, {"dev", ".github/workflows/ci.yml", false},
		{"tests", "src/a.sh", false}, {"spec", "src/a.sh", false}, {"", "tests/a.sh", false}, {"qa", "tests/a.sh", false}, {"", "src/x.sh", true},
	} {
		r := newRepo(t)
		r.git("checkout", "-q", "factory/1-a")
		sha := r.change(c.path, "topic", c.role)
		if c.ok {
			r.passes(sha)
		} else {
			r.fails(c.path)
		}
	}
}

// Merge guard on merges (#48, #60 AC3-AC6, AC11, AC17): a merge commit is checked only on what
// its author resolved or added on top of git's own merge of main, never on what main brings in.
func TestRuleMergeGuardChecksOnlyWhatAMergeResolves(t *testing.T) {
	t.Parallel()
	t.Run("a clean merge of a moved main passes for tests and dev", func(t *testing.T) {
		t.Parallel()
		for _, role := range []string{"tests", "dev"} {
			r := newRepo(t)
			r.change("tests/m.sh", "main", "")
			r.change("src/m.sh", "main", "")
			m := r.moved()
			r.git("checkout", "-q", "factory/1-a")
			r.change("tests/t.sh", "topic", "tests")
			r.change("src/t.sh", "topic", "dev")
			same(t, r.merge(m))
			g := r.mergeCommit(m, role)
			r.passes(g)
			if n := len(strings.Fields(r.git("rev-list", "--parents", "-n1", g))); n != 3 {
				t.Errorf("%s: the merge has %d parents", role, n-1)
			}
		}
	})
	// conflict in one lane: the role of that lane resolves it, the other one cannot.
	for _, c := range []struct{ file, owner, other string }{{"tests/a.sh", "tests", "dev"}, {"src/a.sh", "dev", "tests"}} {
		t.Run("a conflict in "+c.file+" is resolved by "+c.owner+" only", func(t *testing.T) {
			t.Parallel()
			for _, role := range []string{c.owner, c.other} {
				r := newRepo(t)
				r.change(c.file, "main", "")
				m := r.moved()
				r.git("checkout", "-q", "factory/1-a")
				r.change(c.file, "topic", c.owner)
				same(t, r.merge(m), c.file)
				r.write(c.file, "resolved\n")
				g := r.mergeCommit(m, role)
				if role == c.owner {
					r.passes(g)
				} else {
					r.fails(c.file)
				}
			}
		})
	}
	// conflict in both lanes: one merge cannot resolve both; dev resolves the code on main (P, D),
	// then tests merges D.
	both := func(t *testing.T) (*topicRepo, string) {
		r := newRepo(t)
		r.change("tests/a.sh", "main", "")
		r.change("src/a.sh", "main", "")
		r.change("src/b.sh", "main", "")
		m := r.moved()
		r.git("checkout", "-q", "factory/1-a")
		r.change("tests/a.sh", "topic", "tests")
		r.change("src/a.sh", "topic", "dev")
		return r, m
	}
	t.Run("one merge resolving both lanes fails, whatever its role", func(t *testing.T) {
		t.Parallel()
		for role, left := range map[string]string{"tests": "src/a.sh", "dev": "tests/a.sh", "": "tests/a.sh"} {
			r, m := both(t)
			same(t, r.merge(m), "src/a.sh", "tests/a.sh")
			r.write("src/a.sh", "resolved-src\n")
			r.write("tests/a.sh", "resolved-tests\n")
			r.mergeCommit(m, role)
			out := r.fails(left)
			if role == "" && !strings.Contains(out, "(no role)") {
				t.Errorf("no role: %s", out)
			}
		}
	})
	t.Run("dev's resolution on main, then tests' merge of it, passes", func(t *testing.T) {
		t.Parallel()
		r, m := both(t)
		r.write("src/a.sh", "resolved-src\n")
		p := r.commit("fix: resolve main's changes in code before merging main", "dev")
		r.git("checkout", "-q", "-b", "update/1-"+m[:7], m)
		r.git("checkout", "-q", p, "--", "src/a.sh")
		d := r.commit("fix: bring the code resolution onto main "+m[:7], "dev")
		r.git("checkout", "-q", "factory/1-a")
		same(t, r.merge(d), "tests/a.sh")
		r.write("tests/a.sh", "resolved-tests\n")
		g := r.mergeCommit(m, "tests")
		r.git("branch", "-q", "-D", "update/1-"+m[:7])
		r.passes(p, d, g)
		if _, err := r.gitErr("merge-base", "--is-ancestor", m, "HEAD"); err != nil {
			t.Error("main is not an ancestor of the head")
		}
		if out := r.git("show", "--remerge-diff", "--no-renames", "--format=", "--name-only", g); out != "tests/a.sh" {
			t.Errorf("the merge resolves %q", out)
		}
	})
	t.Run("a file main deleted and the topic changed: dev deletes it, tests merges", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		r.change("tests/a.sh", "main", "")
		r.git("rm", "-q", "src/c.sh")
		r.commit("remove src/c.sh", "")
		m := r.moved()
		r.git("checkout", "-q", "factory/1-a")
		r.change("tests/a.sh", "topic", "tests")
		r.change("src/c.sh", "topic", "dev")
		same(t, r.merge(m), "src/c.sh", "tests/a.sh")
		r.git("merge", "--abort")
		r.git("rm", "-q", "src/c.sh")
		p := r.commit("fix: resolve main's changes in code before merging main", "dev")
		r.git("checkout", "-q", "-b", "update/1-"+m[:7], m)
		r.git("rm", "-q", "--ignore-unmatch", "--", "src/c.sh")
		d := r.commit("fix: bring the code resolution onto main "+m[:7], "dev")
		r.git("checkout", "-q", "factory/1-a")
		same(t, r.merge(d), "tests/a.sh")
		r.write("tests/a.sh", "resolved-tests\n")
		g := r.mergeCommit(m, "tests")
		r.passes(p, d, g)
	})
	t.Run("a fixture main made stale is re-frozen by tests only", func(t *testing.T) {
		t.Parallel()
		for _, role := range []string{"tests", "dev"} {
			r := newRepo(t)
			r.change("src/b.sh", "main-b", "")
			m := r.moved()
			r.git("checkout", "-q", "factory/1-a")
			r.write("tests/fixtures/f.txt", "init\ninit\n")
			r.commit("test: add the fixture", "tests")
			r.change("src/t.sh", "topic", "dev")
			same(t, r.merge(m))
			g := r.mergeCommit(m, "dev")
			r.write("tests/fixtures/f.txt", "init\nmain-b\n")
			z := r.commit("test: re-freeze fixtures after merging main", role)
			if role == "tests" {
				r.passes(g, z)
			} else {
				r.fails("tests/fixtures/f.txt")
			}
		}
	})
}

// The merge guard, the policies and the label list a squad's safety rests on are pinned (#77
// AC21): testdata/pinned.sha256 holds their sha256 (sha256sum's format, paths from the kit's
// root). A change to one of them is a decision for the owner: refresh the line by hand, in the PR
// that makes it.
func TestRuleMergeGuardAndThePoliciesArePinned(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "pinned.sha256"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	for _, want := range []string{".github/workflows/factory-guard.yml", "templates/.github/workflows/factory-guard.yml", ".factory/policy.yaml",
		"templates/.factory/policy.yaml", "squad/labels.yaml"} {
		if !strings.Contains(string(b), "  "+want+"\n") {
			t.Errorf("%s is not pinned", want)
		}
	}
	for _, l := range lines {
		sum, path, ok := strings.Cut(l, "  ")
		if !ok || len(sum) != 64 {
			t.Fatalf("not a sha256sum line: %q", l)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256([]byte(kitFile(t, path)))); got != sum {
			t.Errorf("%s changed (sha256 %s, pinned %s)", path, got, sum)
		}
	}
}

// cr-update's commit (#134 AC10): git's own merge of main, made with merge-tree and commit-tree, with
// the role dev. Both guards accept it whatever main changed, and nothing more. It passes since #48.
func TestRuleMergeGuardAcceptsTheUpdateOfAnApprovedBranch(t *testing.T) {
	t.Parallel()
	// updated is a topic branch that ends with that commit; more is one more change in the same merge.
	updated := func(t *testing.T, more string) (*glRepo, string) {
		g := newGlRepo(t)
		g.change("specs/1-a.md", "topic", "spec")
		g.change("tests/t.sh", "topic", "tests")
		h := g.change("src/a.sh", "topic", "dev")
		g.git("checkout", "-q", "main")
		for _, p := range []string{"tests/a.sh", "specs/2-b.md", ".github/workflows/ci.yml", "src/b.sh"} {
			g.write(p, "main\n")
		}
		g.commit("main moves on", "")
		m := g.moved()
		g.git("checkout", "-q", "factory/1-a")
		tree := g.git("merge-tree", "--write-tree", h, m)
		if more != "" {
			g.git("read-tree", tree)
			text := filepath.Join(t.TempDir(), "text")
			if err := os.WriteFile(text, []byte("one more change\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			blob := g.git("hash-object", "-w", text)
			g.git("update-index", "--add", "--cacheinfo", "100644,"+blob+","+more)
			tree = g.git("write-tree")
		}
		n := g.git("commit-tree", tree, "-p", h, "-p", m, "-m", "merge: bring main "+m[:7]+" into #1", "-m", "Refs #1", "-m", "Factory-Role: dev")
		g.git("reset", "-q", "--hard", n)
		return g, n
	}
	t.Run("AC10 — both guards accept the commit of cr-update", func(t *testing.T) {
		t.Parallel()
		g, n := updated(t, "")
		for _, v := range g.both(t, n) {
			v.says(t, n, "dev", "")
		}
	})
	for _, p := range []string{"tests/a.sh", "tests/new.sh", "specs/2-b.md", "specs/1-a.md", ".github/workflows/ci.yml", ".github/new.yml"} {
		t.Run("AC10 — one more change in "+p+" is refused", func(t *testing.T) {
			t.Parallel()
			g, n := updated(t, p)
			for _, v := range g.both(t, n) {
				v.says(t, n, "dev", p)
			}
		})
	}
}
