package guard

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/cli"
	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// planned_protected_changes (#116), criterion 6: cr-protected holds every commit of the branch to
// the guard's lanes, but for the planned ones. One table runs through both, the guard's own script
// and the verb, so that the two copies of the lane rules cannot drift apart. The verb's other
// criteria are in internal/cli.

const (
	plannedFile = ".github/CODEOWNERS"         // declared: the content "* @owner"
	plannedCopy = ".github/workflows/copy.yml" // declared: a copy of templates/copy.yml, already right on main
	plannedText = "* @owner\n"
	plannedSpec = "# Spec #1: a\n\n## Protected files\n\n- `" + plannedFile + "` has exactly this content:\n```\n* @owner\n```\n- `" + plannedCopy + "` is a copy of `templates/copy.yml`\n"
)

// plannedRunner runs git for real, with nothing of the machine's configuration; gh is the fake's.
type plannedRunner struct{ *forgetest.Fake }

func (r plannedRunner) Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if argv[0] != "git" {
		return r.Fake.Run(argv, stdin, stdout, stderr)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode(), nil
	}
	return 0, err
}

// verb runs cr-protected on the topic's branch as it is: PR #3 of issue #1, the Go given on the
// spec, the guard red and every other check green.
func (r *topicRepo) verb() (int, string, string) {
	r.t.Helper()
	root := r.t.TempDir()
	origin, clone := filepath.Join(root, "origin.git"), filepath.Join(root, "clone")
	r.git("branch", "-q", "-f", "main", "refs/remotes/origin/main")
	r.git("clone", "-q", "--bare", r.dir, origin)
	r.git("clone", "-q", "-b", "main", origin, clone)
	head, blob := r.git("rev-parse", "HEAD"), r.git("rev-parse", "HEAD:specs/1-a.md")
	text := func(v any) forgetest.Answer { b, _ := json.Marshal(v); return forgetest.Answer{Out: string(b)} }
	type o = map[string]any
	env := forgetest.NewEnv(r.t, forgetest.GitHubJSON)
	env.Fake.On("gh api repos/o/r/pulls/3", text(o{"number": 3, "state": "open", "merged": false, "draft": true, "commits": 1,
		"head": o{"ref": "factory/1-a", "sha": head, "repo": o{"full_name": "o/r"}}, "base": o{"ref": "main", "sha": r.base, "repo": o{"full_name": "o/r"}}})).
		On("gh api --paginate repos/o/r/issues/1/comments", text([]any{o{"id": 1, "user": o{"login": "alice"}, "author_association": "OWNER", "created_at": "2026-12-20T10:00:00Z",
			"updated_at": "2026-12-20T10:00:00Z", "html_url": "https://x/1", "body": "Go\n\n<!-- factory:protected-go blob=" + blob + " -->"}})).
		On("gh pr checks 3 -R o/r --json name,workflow,bucket", forgetest.Answer{RC: 1,
			Out: `[{"name": "guard", "workflow": "factory-guard", "bucket": "fail"}, {"name": "tests", "workflow": "ci", "bucket": "pass"}]`})
	var fe forge.Env = *env.Env
	fe.Run = plannedRunner{env.Fake}
	rc := cli.Forge(&fe, []string{"cr-protected", "-R", "o/r", "3", "--issue", "1", "--clone", clone})
	return rc, env.Out.String(), env.ErrBuf.String()
}

// plannedRow is a branch: the steps return the commits, and pairs "<index>:<file>" say what is
// planned, refused by the guard's lanes, and refused only because the commit is the owner's push.
type plannedRow struct {
	name, tests string // tests: paths.tests ("": tests/)
	main        func(r *topicRepo)
	topic       func(r *topicRepo) []string
	planned     []string
	refused     []string
	extra       []string
}

// newPlanned is a repo whose main holds the declared copy and its source, one file in each lane,
// and the topic branch, checked out, holding the spec that declares the two files.
func newPlanned(t *testing.T, tests, paths string, main func(r *topicRepo)) *topicRepo {
	t.Helper()
	if tests == "" {
		tests = "tests/"
	}
	r := newRepoWith(t, tests, "tests/a.sh", "src/a.sh", "src/b.sh", "internal/a/a_test.go", ".github/dependabot.yml", ".github/workflows/ci.yml", "templates/copy.yml", plannedCopy)
	if paths != "" {
		r.write(".factory/project.yaml", paths)
		r.base = r.commit("the profile", "")
		r.git("branch", "-q", "-f", "factory/1-a")
	}
	r.git("update-ref", "refs/remotes/origin/main", "main")
	r.git("checkout", "-q", "factory/1-a")
	r.write("specs/1-a.md", plannedSpec)
	r.commit("docs: add spec for #1", "spec")
	if main != nil {
		r.git("checkout", "-q", "main")
		main(r)
		r.moved()
		r.git("checkout", "-q", "factory/1-a")
	}
	return r
}

// owner is the owner's push of the declared content; does is a commit with a role.
func owner(r *topicRepo) string { return does(r, "", plannedFile, plannedText) }

func does(r *topicRepo, role string, files ...string) string {
	for i := 0; i < len(files); i += 2 {
		r.write(files[i], files[i+1])
	}
	return r.commit("a change", role)
}

// brings merges main; the files are the resolution (or what the merge adds).
func brings(r *topicRepo, role string, files ...string) string {
	m := r.git("rev-parse", "main")
	r.merge(m)
	for i := 0; i < len(files); i += 2 {
		r.write(files[i], files[i+1])
	}
	return r.mergeCommit(m, role)
}

func moves(r *topicRepo, role, from, to string) string {
	os.MkdirAll(filepath.Dir(filepath.Join(r.dir, to)), 0o755)
	r.git("mv", "-f", "--", from, to)
	return r.commit("a rename", role)
}

var guardCommit = regexp.MustCompile(`^::error::Commit ([0-9a-f]{7}) .* leaves its lane:$`)

// guardLists is what the guard's script lists: "<c7> <file>", sorted.
func guardLists(out string) []string {
	var all []string
	at := ""
	for _, l := range strings.Split(out, "\n") {
		if m := guardCommit.FindStringSubmatch(l); m != nil {
			at = m[1]
		} else if strings.HasPrefix(l, "  - ") {
			all = append(all, at+" "+l[4:])
		}
	}
	sort.Strings(all)
	return all
}

const refusedLine = "forge: cr-protected: refused: commit "

// holdBoth runs the guard's script and the verb on the branch, and compares both with the row.
func (x plannedRow) holdBoth(t *testing.T, r *topicRepo) {
	t.Helper()
	shas := x.topic(r)
	pairs := func(sets ...[]string) []string {
		all := []string{}
		for _, set := range sets {
			for _, p := range set {
				i, f, _ := strings.Cut(p, ":")
				all = append(all, shas[int(i[0]-'0')][:7]+" "+f)
			}
		}
		sort.Strings(all)
		return all
	}
	rc, out := r.run()
	want := pairs(x.planned, x.refused)
	if got := guardLists(out); strings.Join(got, "\n") != strings.Join(want, "\n") || (rc != 0) != (len(want) > 0) {
		t.Errorf("the guard: exit %d, lists %q, want %q:\n%s", rc, got, want, out)
	}

	vrc, vout, verr := r.verb()
	bad := pairs(x.refused, x.extra)
	if len(bad) > 0 {
		lines := []string{}
		for _, p := range bad {
			lines = append(lines, refusedLine+p[:7]+" changes "+p[8:]+", which is not planned")
		}
		got := strings.Split(strings.TrimSuffix(verr, "\n"), "\n")
		sort.Strings(got)
		sort.Strings(lines)
		if vrc != 5 || vout != "" || strings.Join(got, "\n") != strings.Join(lines, "\n") {
			t.Errorf("the verb: exit %d, stdout %q, stderr:\n%s\nwant exit 5 and:\n%s", vrc, vout, verr, strings.Join(lines, "\n"))
		}
		return
	}
	// Nothing out of its lane: the verb goes on to the contents, and names the planned commits when
	// they are right.
	first, rest, _ := strings.Cut(strings.TrimSuffix(vout, "\n"), "\n")
	head := r.git("rev-parse", "HEAD")
	if vrc != 0 || first != "planned "+head && first != "push "+head {
		t.Fatalf("the verb: exit %d, stdout %q, stderr %q, want exit 0 and planned or push", vrc, vout, verr)
	}
	right := false
	if text, err := r.gitErr("show", "HEAD:"+plannedFile); err == nil {
		right = text+"\n" == plannedText
	}
	if (first == "planned "+head) != right {
		t.Errorf("the verb: %q, with the declared content in place: %v", first, right)
	}
	if right {
		got := []string{}
		for _, l := range strings.Split(rest, "\n") {
			m := regexp.MustCompile("^- `guard` is red for `([^`]+)` \\(commit (.*)\\)$").FindStringSubmatch(l)
			if m == nil {
				t.Fatalf("the verb: the line %q", l)
			}
			for _, c := range strings.Split(m[2], ", ") {
				got = append(got, strings.Trim(c, "`")+" "+m[1])
			}
		}
		sort.Strings(got)
		if want := pairs(x.planned); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("the verb: planned %q, want %q", got, want)
		}
	}
}

func TestCrProtectedHoldsTheGuardsLanes(t *testing.T) {
	t.Parallel()
	one := func(role string, files ...string) func(*topicRepo) []string {
		return func(r *topicRepo) []string { return []string{owner(r), does(r, role, files...)} }
	}
	mainToo := func(files ...string) func(*topicRepo) { return func(r *topicRepo) { does(r, "", files...) } }
	merged := func(role string, files ...string) func(*topicRepo) []string {
		return func(r *topicRepo) []string { return []string{owner(r), brings(r, role, files...)} }
	}
	const goTest, mixed = "internal/a/a_test.go", `[qa/, "**/testdata/", "web/*.spec.ts", "cmd/??_check.sh"]`
	p := []string{"0:" + plannedFile}
	for _, x := range []plannedRow{
		// The owner's push.
		{name: "the owner's push", topic: func(r *topicRepo) []string { return []string{owner(r)} }, planned: p},
		{name: "nothing pushed yet", topic: func(r *topicRepo) []string { return []string{does(r, "dev", "src/a.sh", "x\n")} }},
		{name: "a wrong push, then a right one", topic: func(r *topicRepo) []string {
			return []string{does(r, "", plannedFile, "wrong\n"), owner(r)}
		}, planned: []string{"0:" + plannedFile, "1:" + plannedFile}},
		{name: "a push of the two files, over a change of the copy", topic: func(r *topicRepo) []string {
			return []string{does(r, "", plannedCopy, "wrong\n"), does(r, "", plannedFile, plannedText, plannedCopy, "init\n")}
		}, planned: []string{"0:" + plannedCopy, "1:" + plannedFile, "1:" + plannedCopy}},
		{name: "a declared file deleted", topic: func(r *topicRepo) []string {
			a := owner(r)
			r.git("rm", "-q", plannedFile)
			return []string{a, r.commit("remove", "")}
		}, planned: []string{"0:" + plannedFile, "1:" + plannedFile}},
		{name: "a Factory-Role line outside the trailers gives no role", topic: func(r *topicRepo) []string {
			r.write(plannedFile, plannedText)
			r.git("add", "-A")
			r.git("commit", "-q", "-m", "a push\n\nFactory-Role: dev\n\nnot a trailer block")
			return []string{r.git("rev-parse", "HEAD")}
		}, planned: p},
		// Too much in the owner's push.
		{name: "code in the push", topic: func(r *topicRepo) []string {
			return []string{does(r, "", plannedFile, plannedText, "src/a.sh", "x\n")}
		}, refused: p, extra: []string{"0:src/a.sh"}},
		{name: "another protected file and a test in the push", topic: func(r *topicRepo) []string {
			return []string{does(r, "", plannedFile, plannedText, ".github/dependabot.yml", "x\n", "tests/a.sh", "x\n")}
		}, refused: []string{"0:" + plannedFile, "0:.github/dependabot.yml", "0:tests/a.sh"}},
		{name: "the spec in the push", topic: func(r *topicRepo) []string {
			return []string{does(r, "", plannedFile, plannedText, "specs/other.md", "x\n")}
		}, refused: []string{"0:" + plannedFile, "0:specs/other.md"}},
		{name: "a right push does not hide a commit with too much", topic: func(r *topicRepo) []string {
			return []string{owner(r), does(r, "", plannedFile, "x\n", "src/a.sh", "x\n"), owner(r)}
		}, planned: []string{"0:" + plannedFile, "2:" + plannedFile}, refused: []string{"1:" + plannedFile}, extra: []string{"1:src/a.sh"}},
		// Roles.
		{name: "dev changes a declared file", topic: func(r *topicRepo) []string { return []string{does(r, "dev", plannedFile, plannedText)} }, refused: p},
		{name: "tests changes a declared file", topic: func(r *topicRepo) []string { return []string{does(r, "tests", plannedFile, plannedText)} }, refused: p},
		{name: "spec changes a declared file", topic: func(r *topicRepo) []string { return []string{does(r, "spec", plannedFile, plannedText)} }, refused: p},
		{name: "an unknown role changes a declared file", topic: func(r *topicRepo) []string { return []string{does(r, "owner", plannedFile, plannedText)} }, refused: p},
		{name: "dev changes a declared file and code", topic: func(r *topicRepo) []string {
			return []string{does(r, "dev", plannedFile, plannedText, "src/a.sh", "x\n")}
		}, refused: p},
		{name: "each role in its lane", topic: func(r *topicRepo) []string {
			return []string{owner(r), does(r, "dev", "src/a.sh", "x\n", "é.txt", "x\n"), does(r, "tests", "tests/a.sh", "x\n"), does(r, "spec", "specs/2.md", "x\n"), does(r, "", "src/b.sh", "x\n")}
		}, planned: p},
		{name: "dev changes a test", topic: one("dev", "tests/a.sh", "x\n"), planned: p, refused: []string{"1:tests/a.sh"}},
		{name: "dev changes the spec's folder and a protected path", topic: one("dev", "specs/2.md", "x\n", ".factory/x", "x\n"), planned: p, refused: []string{"1:specs/2.md", "1:.factory/x"}},
		{name: "tests changes code", topic: one("tests", "src/a.sh", "x\n", "tests/a.sh", "x\n"), planned: p, refused: []string{"1:src/a.sh"}},
		{name: "spec changes a test", topic: one("spec", "tests/a.sh", "x\n"), planned: p, refused: []string{"1:tests/a.sh"}},
		{name: "no role changes a test", topic: one("", "tests/a.sh", "x\n"), planned: p, refused: []string{"1:tests/a.sh"}},
		{name: "no role changes another protected file", topic: one("", ".github/dependabot.yml", "x\n"), planned: p, refused: []string{"1:.github/dependabot.yml"}},
		{name: "an unknown role changes a test and code", topic: one("qa", "tests/a.sh", "x\n", "src/a.sh", "x\n"), planned: p, refused: []string{"1:tests/a.sh"}},
		{name: "the first of two roles counts", topic: func(r *topicRepo) []string {
			r.write("tests/a.sh", "x\n")
			r.git("add", "-A")
			r.git("commit", "-q", "-m", "two\n\nFactory-Role: tests\nFactory-Role: dev")
			return []string{owner(r), r.git("rev-parse", "HEAD~1")}
		}, planned: p},
		{name: "names git quotes", topic: one("dev", "tests/café x.sh", "x\n", "src/é y.sh", "x\n"), planned: p, refused: []string{"1:tests/café x.sh"}},
		// Renames are never followed.
		{name: "a declared file renamed to another one", topic: func(r *topicRepo) []string {
			return []string{owner(r), moves(r, "", plannedFile, ".github/OWNERS")}
		}, planned: p, refused: []string{"1:" + plannedFile, "1:.github/OWNERS"}},
		{name: "a protected file renamed to a declared one", topic: func(r *topicRepo) []string {
			return []string{moves(r, "", ".github/dependabot.yml", plannedFile)}
		}, refused: []string{"0:.github/dependabot.yml", "0:" + plannedFile}},
		{name: "code renamed to a declared file", topic: func(r *topicRepo) []string {
			return []string{moves(r, "", "src/b.sh", plannedFile)}
		}, refused: p, extra: []string{"0:src/b.sh"}},
		{name: "a declared file renamed to the other one", topic: func(r *topicRepo) []string {
			return []string{moves(r, "", plannedCopy, plannedFile)}
		}, planned: []string{"0:" + plannedCopy, "0:" + plannedFile}},
		{name: "dev renames a test away", topic: func(r *topicRepo) []string {
			return []string{owner(r), moves(r, "dev", "tests/a.sh", "src/c.sh")}
		}, planned: p, refused: []string{"1:tests/a.sh"}},
		// Merges: only what the author changed on top of git's own merge.
		{name: "a clean merge of main, which changes every lane", main: mainToo("tests/m.sh", "m\n", ".github/m.yml", "m\n", "src/m.sh", "m\n"), topic: merged("dev"), planned: p},
		{name: "main changes the declared copy and its source", main: mainToo(plannedCopy, "m\n", "templates/copy.yml", "m\n"), topic: merged(""), planned: p},
		{name: "a merge resolves a declared file, as dev", main: mainToo(plannedFile, "m\n"), topic: merged("dev", plannedFile, plannedText), planned: p, refused: []string{"1:" + plannedFile}},
		{name: "a merge resolves a declared file, with no role", main: mainToo(plannedFile, "m\n"), topic: merged("", plannedFile, plannedText), planned: p, refused: []string{"1:" + plannedFile}},
		{name: "a merge adds a declared file", main: mainToo("src/m.sh", "m\n"), topic: func(r *topicRepo) []string {
			return []string{brings(r, "", plannedFile, plannedText)}
		}, refused: p},
		{name: "a merge resolves a test, as tests", main: mainToo("tests/m.sh", "m\n"), topic: func(r *topicRepo) []string {
			return []string{owner(r), does(r, "tests", "tests/m.sh", "t\n"), brings(r, "tests", "tests/m.sh", "both\n")}
		}, planned: p},
		{name: "a merge resolves a test, as dev", main: mainToo("tests/m.sh", "m\n"), topic: func(r *topicRepo) []string {
			return []string{owner(r), does(r, "tests", "tests/m.sh", "t\n"), brings(r, "dev", "tests/m.sh", "both\n")}
		}, planned: p, refused: []string{"2:tests/m.sh"}},
		{name: "a merge resolves code, with no role", main: mainToo("src/m.sh", "m\n"), topic: func(r *topicRepo) []string {
			return []string{owner(r), does(r, "dev", "src/m.sh", "t\n"), brings(r, "", "src/m.sh", "both\n")}
		}, planned: p},
		{name: "a merge adds another protected file", main: mainToo("src/m.sh", "m\n"), topic: merged("dev", ".github/dependabot.yml", "x\n"), planned: p, refused: []string{"1:.github/dependabot.yml"}},
		{name: "a merged side branch: each of its commits is checked", topic: func(r *topicRepo) []string {
			a := owner(r)
			r.git("checkout", "-q", "-b", "side")
			b := does(r, "dev", "tests/a.sh", "x\n")
			c := does(r, "", ".github/dependabot.yml", "x\n")
			r.git("checkout", "-q", "factory/1-a")
			d := does(r, "dev", "src/a.sh", "x\n")
			r.git("merge", "-q", "--no-ff", "-m", "merge: the side branch", "side")
			return []string{a, b, c, d}
		}, planned: p, refused: []string{"1:tests/a.sh", "2:.github/dependabot.yml"}},
		// Folders and patterns in paths.tests.
		{name: "a list: dev changes a test next to the code", tests: goLanes, topic: one("dev", goTest, "x\n", "internal/a/a.go", "x\n", "tests/a.sh", "x\n"), planned: p, refused: []string{"1:" + goTest, "1:tests/a.sh"}},
		{name: "a list: tests changes both forms", tests: goLanes, topic: one("tests", goTest, "x\n", "x_test.go", "x\n", "tests/deep/a.txt", "x\n"), planned: p},
		{name: "a list: tests changes code", tests: goLanes, topic: one("tests", goTest, "x\n", "internal/a/a.go", "x\n", "internal/a/a_test.go.txt", "x\n", "internal/a/a_testago", "x\n"),
			planned: p, refused: []string{"1:internal/a/a.go", "1:internal/a/a_test.go.txt", "1:internal/a/a_testago"}},
		{name: "a list: no role changes a test", tests: goLanes, topic: one("", goTest, "x\n", "internal/a/a.go", "x\n"), planned: p, refused: []string{"1:" + goTest}},
		{name: "a list: a test in the push", tests: goLanes, topic: func(r *topicRepo) []string {
			return []string{does(r, "", plannedFile, plannedText, goTest, "x\n", "internal/a/a.go", "x\n")}
		}, refused: []string{"0:" + plannedFile, "0:" + goTest}, extra: []string{"0:internal/a/a.go"}},
		{name: "a list: a merge resolves a test, as dev", tests: goLanes, main: mainToo(goTest, "m\n"), topic: func(r *topicRepo) []string {
			return []string{owner(r), does(r, "tests", goTest, "t\n"), brings(r, "dev", goTest, "both\n")}
		}, planned: p, refused: []string{"2:" + goTest}},
		{name: "patterns: dev", tests: mixed, topic: one("dev", "qa/x/a", "x\n", "testdata/a", "x\n", "b/testdata/c/d", "x\n", "web/a.spec.ts", "x\n", "cmd/ab_check.sh", "x\n",
			"qax/a", "x\n", "testdatax/a", "x\n", "web/b/a.spec.ts", "x\n", "cmd/abc_check.sh", "x\n", "tests/a.sh", "x\n"),
			planned: p, refused: []string{"1:qa/x/a", "1:testdata/a", "1:b/testdata/c/d", "1:web/a.spec.ts", "1:cmd/ab_check.sh"}},
		{name: "patterns: tests", tests: mixed, topic: one("tests", "qa/x/a", "x\n", "testdata/a", "x\n", "b/testdata/c/d", "x\n", "web/a.spec.ts", "x\n", "cmd/ab_check.sh", "x\n",
			"qax/a", "x\n", "testdatax/a", "x\n", "web/b/a.spec.ts", "x\n", "cmd/abc_check.sh", "x\n", "tests/a.sh", "x\n"),
			planned: p, refused: []string{"1:qax/a", "1:testdatax/a", "1:web/b/a.spec.ts", "1:cmd/abc_check.sh", "1:tests/a.sh"}},
		{name: "a folder with no slash is a prefix", tests: "test", topic: one("dev", "testing.go", "x\n", "src/test", "x\n"), planned: p, refused: []string{"1:testing.go"}},
		{name: "a folder with a dot is no pattern", tests: "t.st/", topic: one("dev", "test/a", "x\n", "t.st/a", "x\n"), planned: p, refused: []string{"1:t.st/a"}},
		{name: "an empty folder is the default", tests: `""`, topic: one("dev", "tests/a.sh", "x\n", "src/a.sh", "x\n"), planned: p, refused: []string{"1:tests/a.sh"}},
	} {
		t.Run("AC6 — "+x.name, func(t *testing.T) {
			t.Parallel()
			x.holdBoth(t, newPlanned(t, x.tests, "", x.main))
		})
	}

	// The other two lanes, as the profile writes them.
	for _, x := range []struct {
		name, profile string
		row           plannedRow
	}{
		{"the defaults", "product: x\n", plannedRow{topic: one("dev", "tests/a.sh", "x\n", ".factory/x", "x\n", "specs/2.md", "x\n", "src/a.sh", "x\n"), planned: p,
			refused: []string{"1:tests/a.sh", "1:.factory/x", "1:specs/2.md"}}},
		{"other protected paths", "paths:\n  protected: [.github/, .gitlab-ci.yml, a+b/]\n", plannedRow{
			topic:   one("dev", ".gitlab-ci.yml", "x\n", "xgitlab-ci.yml", "x\n", "a+b/c", "x\n", "aab/c", "x\n", ".factory/x", "x\n"),
			planned: p, refused: []string{"1:.gitlab-ci.yml", "1:a+b/c"}}},
	} {
		t.Run("AC6 — the profile: "+x.name, func(t *testing.T) {
			t.Parallel()
			x.row.holdBoth(t, newPlanned(t, "", x.profile, nil))
		})
	}

	t.Run("AC6 — an octopus merge is refused", func(t *testing.T) {
		t.Parallel()
		r := newPlanned(t, "", "", nil)
		owner(r)
		for _, b := range []string{"x", "y"} {
			r.git("checkout", "-q", "-b", b, "factory/1-a")
			does(r, "dev", "src/"+b+".sh", b+"\n")
		}
		r.git("checkout", "-q", "factory/1-a")
		does(r, "dev", "src/z.sh", "z\n")
		r.git("merge", "-q", "-m", "octopus", "x", "y")
		o := r.git("rev-parse", "HEAD")
		if n := len(strings.Fields(r.git("rev-list", "--parents", "-n1", o))); n != 4 {
			t.Fatalf("the merge has %d parents", n-1)
		}
		if rc, out := r.run(); rc != 1 || !strings.Contains(out, "is an octopus merge") {
			t.Errorf("the guard: exit %d\n%s", rc, out)
		}
		rc, out, errs := r.verb()
		if want := refusedLine + o[:7] + " is an octopus merge\n"; rc != 5 || out != "" || errs != want {
			t.Errorf("the verb: exit %d, stdout %q, stderr %q, want exit 5 and %q", rc, out, errs, want)
		}
	})

	t.Run("AC6 — the commits main already holds are not the branch's", func(t *testing.T) {
		t.Parallel()
		r := newPlanned(t, "", "", func(r *topicRepo) {
			does(r, "dev", "tests/a.sh", "a commit no lane allows, on main\n")
			does(r, "", ".github/dependabot.yml", "m\n")
		})
		plannedRow{topic: func(r *topicRepo) []string {
			r.git("merge", "-q", "--no-edit", "main")
			return []string{owner(r)}
		}, planned: p}.holdBoth(t, r)
	})
}
