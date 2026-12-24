package guard

import (
	"fmt"
	"strings"
	"testing"
)

// goLanes is the tests lane of a Go repository whose tests live next to the code (#59): the tests
// folder, and every _test.go file wherever it is.
const goLanes = `[tests/, "**/*_test.go"]`

var goFiles = []string{"tests/a.sh", "main_test.go", "internal/a/a.go", "internal/a/a_test.go", "internal/a/b.go", "specs/1-a.md", ".github/workflows/ci.yml"}

// lane is one commit on the topic branch: what it does and the guard's verdict.
type lane struct {
	name, role string
	do         func(r *topicRepo)
	bad        []string // nil: the guard passes; else the files it lists
}

func edit(path string) func(*topicRepo) {
	return func(r *topicRepo) { r.write(path, "topic\n") }
}

func remove(path string) func(*topicRepo) {
	return func(r *topicRepo) { r.git("rm", "-q", "--", path) }
}

func rename(from, to string) func(*topicRepo) {
	return func(r *topicRepo) { r.git("mv", "--", from, to) }
}

// check runs each case in its own repo: the profile's paths.tests, the files at the first commit.
func check(t *testing.T, tests string, files []string, cases []lane) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepoWith(t, tests, files...)
			r.git("checkout", "-q", "factory/1-a")
			c.do(r)
			sha := r.commit(c.name, c.role)
			if c.bad == nil {
				r.passes(sha)
			} else {
				r.fails(c.bad...)
			}
		})
	}
}

// With a list, a _test.go file is in the tests lane wherever it lives: dev cannot edit, add,
// delete or rename one; a commit with no role on factory/* is held to the dev lane; tests may
// change one, never the code.
func TestRuleMergeGuardKeepsGoTestsInTheTestsLane(t *testing.T) {
	t.Parallel()
	check(t, goLanes, goFiles, []lane{
		{"dev edits a test", "dev", edit("internal/a/a_test.go"), []string{"internal/a/a_test.go"}},
		{"dev edits a test at the root", "dev", edit("main_test.go"), []string{"main_test.go"}},
		{"dev adds a test", "dev", edit("internal/b/new_test.go"), []string{"internal/b/new_test.go"}},
		{"dev deletes a test", "dev", remove("internal/a/a_test.go"), []string{"internal/a/a_test.go"}},
		{"dev renames a test", "dev", rename("internal/a/a_test.go", "internal/a/c_test.go"), []string{"internal/a/a_test.go", "internal/a/c_test.go"}},
		{"dev renames a test away", "dev", rename("internal/a/a_test.go", "internal/a/a_test.go.off"), []string{"internal/a/a_test.go"}},
		{"dev renames code into a test", "dev", rename("internal/a/b.go", "internal/a/b_test.go"), []string{"internal/a/b_test.go"}},
		{"dev edits the tests folder", "dev", edit("tests/a.sh"), []string{"tests/a.sh"}},
		{"dev edits the code", "dev", edit("internal/a/a.go"), nil},
		{"no role edits a test", "", edit("internal/a/a_test.go"), []string{"internal/a/a_test.go"}},
		{"an unknown role edits a test", "qa", edit("internal/a/a_test.go"), []string{"internal/a/a_test.go"}},
		{"no role edits the code", "", edit("internal/a/a.go"), nil},
		{"tests edits a test", "tests", edit("internal/a/a_test.go"), nil},
		{"tests adds tests in both forms", "tests", func(r *topicRepo) {
			r.write("internal/b/b_test.go", "t\n")
			r.write("x_test.go", "t\n")
			r.write("tests/fixtures/f.txt", "t\n")
		}, nil},
		{"tests edits the code", "tests", edit("internal/a/a.go"), []string{"internal/a/a.go"}},
		{"tests edits a test and the code", "tests", func(r *topicRepo) {
			r.write("internal/a/a_test.go", "t\n")
			r.write("internal/a/a.go", "t\n")
		}, []string{"internal/a/a.go"}},
		{"spec edits a test", "spec", edit("internal/a/a_test.go"), []string{"internal/a/a_test.go"}},
	})
}

// A merge commit is checked on its resolution: a test file is the tests lane's to resolve.
func TestRuleMergeGuardKeepsGoTestsInTheTestsLaneOnAMerge(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"tests", "dev", ""} {
		t.Run("resolved by "+role, func(t *testing.T) {
			t.Parallel()
			r := newRepoWith(t, goLanes, goFiles...)
			r.change("internal/a/a_test.go", "main", "")
			m := r.moved()
			r.git("checkout", "-q", "factory/1-a")
			r.change("internal/a/a_test.go", "topic", "tests")
			same(t, r.merge(m), "internal/a/a_test.go")
			r.write("internal/a/a_test.go", "resolved\n")
			g := r.mergeCommit(m, role)
			if role == "tests" {
				r.passes(g)
			} else {
				r.fails("internal/a/a_test.go")
			}
		})
	}
}

// A list mixes folders and globs; each is matched on the whole path.
func TestRuleMergeGuardReadsAMixedList(t *testing.T) {
	t.Parallel()
	mixed := `[qa/, "**/testdata/", "web/*.spec.ts", "**/*_test.go", "cmd/??_check.sh"]`
	files := []string{"src/a.go", "web/app.ts"}
	var cases []lane
	for _, f := range []string{"qa/a.sh", "qa/deep/b/c.txt", "testdata/g.txt", "internal/x/testdata/deep/g.txt", "web/a.spec.ts",
		"z_test.go", "a/b/c/z_test.go", "cmd/ab_check.sh"} {
		cases = append(cases, lane{"dev " + f, "dev", edit(f), []string{f}}, lane{"tests " + f, "tests", edit(f), nil})
	}
	for _, f := range []string{"qa", "qax/a.sh", "src/qa/a.sh", "testdata", "internal/testdatax/g.txt", "web/sub/a.spec.ts",
		"web/a.spec.tsx", "xweb/a.spec.ts", "cmd/abc_check.sh", "cmd/a_check.sh", "cmd/x/ab_check.sh", "z_test.gox", "web/app.ts"} {
		cases = append(cases, lane{"dev " + f, "dev", edit(f), nil}, lane{"tests " + f, "tests", edit(f), []string{f}})
	}
	check(t, mixed, files, cases)
}

// Names that look like tests, and names git quotes (spaces, quotes, tabs, newlines, non-ASCII,
// invalid UTF-8): a glob matches the real path, never git's quoted form, so none is a way around
// the guard, the folder form of paths.tests included.
func TestRuleMergeGuardMatchesTheRealPath(t *testing.T) {
	t.Parallel()
	notTests := []string{"internal/a/foo_test.go.txt", "internal/a/x_testago", "internal/a/x_test.go/y.go", "internal/a/_test.gox"}
	odd := []string{"internal/a/x y_test.go", "internal/a/café_test.go", "internal/é/a_test.go", "internal/a/\xe9_test.go",
		"internal/a/\"q\"_test.go", "internal/a/back\\slash_test.go", "internal/a/tab\t_test.go", "internal/a/new\nline_test.go",
		"internal/a/ \u00a0_test.go"}
	var cases []lane
	for _, f := range notTests {
		cases = append(cases, lane{"dev " + f, "dev", edit(f), nil}, lane{"tests " + f, "tests", edit(f), []string{f}})
	}
	shown := func(f string) string { return strings.ReplaceAll(f, "\n", `\n`) }
	for _, f := range odd {
		cases = append(cases, lane{"dev " + f, "dev", edit(f), []string{shown(f)}}, lane{"tests " + f, "tests", edit(f), nil},
			lane{"no role " + f, "", edit(f), []string{shown(f)}})
	}
	check(t, goLanes, goFiles, cases)

	// The folder form, as every profile writes it today.
	cases = nil
	for _, f := range []string{"tests/café.sh", "tests/x y.sh", "tests/\xe9.sh", "tests/\"q\".sh", "tests/new\nline.sh", "tests/é/a.sh"} {
		cases = append(cases, lane{"dev " + f, "dev", edit(f), []string{shown(f)}}, lane{"tests " + f, "tests", edit(f), nil})
	}
	cases = append(cases, lane{"tests src/café.sh", "tests", edit("src/café.sh"), []string{"src/café.sh"}},
		lane{"dev src/café.sh", "dev", edit("src/café.sh"), nil})
	check(t, "tests/", []string{"tests/a.sh", "src/a.sh"}, cases)
}

// A paths.tests the guard cannot read whole fails every PR: no lane is opened by a typo.
func TestRuleMergeGuardRefusesAMalformedTestsList(t *testing.T) {
	t.Parallel()
	for i, v := range []string{"[]", `[""]`, "[5]", "[[tests/]]", "[{a: b}]", "[tests/, null]", `["/tests/"]`, `["**"]`, `["*"]`,
		`["**/"]`, `["**/*"]`, `["*/?"]`, `["a/**b"]`, `["a**/b"]`, `["a//b"]`, `["a//"]`, `["[ab]_test.go"]`, `["{a,b}_test.go"]`,
		`["a\\_test.go"]`, `["a\tb"]`, `["a\nb"]`, "\n    - |\n      a\n      b", "{a: b}", "[tests/, \"**/*_test.go\"", "[tests/\n  bad: ["} {
		// t.TempDir is named after the test, and the guard's script holds its path: no shell syntax.
		t.Run(fmt.Sprint("malformed ", i), func(t *testing.T) {
			t.Parallel()
			r := newRepoWith(t, v, "src/a.sh", "tests/a.sh")
			r.git("checkout", "-q", "factory/1-a")
			r.change("src/a.sh", "topic", "dev")
			r.change("tests/a.sh", "topic", "tests")
			rc, out := r.run()
			if rc != 1 || !strings.Contains(out, "::error::") || strings.Contains(out, "✅") || strings.Contains(out, "Lanes:") {
				t.Errorf("paths.tests: %s: exit %d, want 1 with an error before any lane:\n%s", v, rc, out)
			}
		})
	}
	// The forms a valid list may take.
	for _, v := range []string{`["tests/"]`, "\n    - tests/\n    - \"**/*_test.go\"", `[tests/, "a b/", "é/*_test.go"]`} {
		t.Run(v, func(t *testing.T) {
			t.Parallel()
			r := newRepoWith(t, v, "src/a.sh", "tests/a.sh")
			r.git("checkout", "-q", "factory/1-a")
			r.passes(r.change("src/a.sh", "topic", "dev"), r.change("tests/a.sh", "topic", "tests"))
		})
	}
	// A string keeps today's reading; an empty one is the default folder, never every path.
	for _, v := range []string{`""`, "null", "false", "tests/"} {
		t.Run("string "+v, func(t *testing.T) {
			t.Parallel()
			r := newRepoWith(t, v, "src/a.sh", "tests/a.sh")
			r.git("checkout", "-q", "factory/1-a")
			r.change("src/a.sh", "topic", "tests")
			r.fails("src/a.sh")
		})
	}
}

// Each rule above goes red when the guard's script loses it: the script is changed in one place,
// and a case the rule decides gets the other verdict.
func TestRuleMergeGuardLaneRulesGoRedWhenBroken(t *testing.T) {
	t.Parallel()
	for _, m := range []struct {
		name, old, new string
		tests          string
		do             func(*topicRepo)
		role           string
		bad            []string // the verdict of the unbroken script
	}{
		{"dev not checked against the list", `if [[ $f =~ ^($s|$p) ]] || [[ $f =~ $t ]]; then`, `if [[ $f =~ ^($s|$p) ]]; then`,
			goLanes, edit("internal/a/a_test.go"), "dev", []string{"internal/a/a_test.go"}},
		{"globs not anchored at the end", `printf '^%s$' "$out"`, `printf '^%s' "$out"`,
			goLanes, edit("internal/a/foo_test.go.txt"), "dev", nil},
		{"globs not anchored at the start", `printf '^%s$' "$out"`, `printf '%s$' "$out"`,
			`["internal/*_test.go"]`, edit("x/internal/a_test.go"), "dev", nil},
		{"dots not escaped", `'.'|'^'`, `'^'`, goLanes, edit("internal/a/x_testago"), "dev", nil},
		{"* crosses folders", `'*') out+='[^/]*' ;;`, `'*') out+='.*' ;;`, `["internal/*_test.go"]`, edit("internal/a/b_test.go"), "dev", nil},
		{"git's quoted paths", `git diff-tree --no-commit-id --name-only -r -z "$sha"`, `git -c core.quotePath=true diff-tree --no-commit-id --name-only -r "$sha"`,
			goLanes, edit("internal/a/café_test.go"), "dev", []string{"internal/a/café_test.go"}},
		{"the folder form on git's quoted paths", `git diff-tree --no-commit-id --name-only -r -z "$sha"`, `git -c core.quotePath=true diff-tree --no-commit-id --name-only -r "$sha"`,
			"tests/", edit("tests/café.sh"), "dev", []string{"tests/café.sh"}},
		{"the runner's locale", "\nLC_ALL=C\n", "\n", goLanes, edit("internal/a/\xe9_test.go"), "dev", []string{"internal/a/\xe9_test.go"}},
		{"an empty list accepted", `if ! [ "$n" -gt 0 ] 2>/dev/null || `, `if `, "[]", edit("src/a.go"), "tests", []string{"error"}},
		{"a refused pattern accepted", `[[ $g == *[!*?/]* ]] || return 1`, `:`, `["**"]`, edit("src/a.go"), "tests", []string{"error"}},
		{"an empty folder as every path", `[ -n "$tests" ] || tests=tests/`, `:`, `""`, edit("src/a.go"), "tests", []string{"src/a.go"}},
		{"no role not held to the dev lane", `lane=dev; who="${role:-no role}"`, `lane=tests; who="${role:-no role}"`,
			goLanes, edit("internal/a/a_test.go"), "", []string{"internal/a/a_test.go"}},
		{"a merge read as a plain commit", `git show --remerge-diff --no-renames --format= --name-only -z "$sha"`, `git diff-tree --no-commit-id --name-only -r -z "$sha"`,
			goLanes, nil, "dev", []string{"internal/a/a_test.go"}},
	} {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			verdicts := map[bool]bool{}
			for _, broken := range []bool{false, true} {
				r := newRepoWith(t, m.tests, goFiles...)
				if broken {
					if strings.Count(r.guard, m.old) != 1 {
						t.Fatalf("the script does not hold %q once", m.old)
					}
					r.guard = strings.Replace(r.guard, m.old, m.new, 1)
				}
				var sha string
				if m.do == nil { // a merge whose resolution changes a test
					r.change("internal/a/a_test.go", "main", "")
					mm := r.moved()
					r.git("checkout", "-q", "factory/1-a")
					r.change("internal/a/a_test.go", "topic", "tests")
					r.merge(mm)
					r.write("internal/a/a_test.go", "resolved\n")
					sha = r.mergeCommit(mm, m.role)
				} else {
					r.git("checkout", "-q", "factory/1-a")
					m.do(r)
					sha = r.commit(m.name, m.role)
				}
				rc, out := r.run()
				verdicts[broken] = rc == 0
				if !broken {
					switch {
					case m.bad == nil && (rc != 0 || !strings.Contains(out, "✅ "+sha[:7])):
						t.Errorf("unbroken: the guard fails:\n%s", out)
					case m.bad != nil && m.bad[0] == "error" && (rc != 1 || !strings.Contains(out, "::error::paths.tests")):
						t.Errorf("unbroken: no error on paths.tests:\n%s", out)
					case m.bad != nil && m.bad[0] != "error" && (rc != 1 || !strings.Contains(out, "  - "+m.bad[0]+"\n")):
						t.Errorf("unbroken: %q not refused:\n%s", m.bad, out)
					}
				}
			}
			if verdicts[false] == verdicts[true] {
				t.Errorf("broken the same way, the guard still says pass=%v", verdicts[true])
			}
		})
	}
}
