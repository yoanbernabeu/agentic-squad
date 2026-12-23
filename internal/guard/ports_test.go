package guard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// The factory-guard behaviours tests/test.sh (factory-guard), tests/trailer_placement.sh (#21),
// tests/guard_merge.sh (#48) and tests/gitlab_guard.sh (#46) checked, ported in #59 step 3: each
// rule on the real script of the template workflow (and of the GitLab job), in throwaway repos.

const hint = "Factory-Role line found but not parsed as a trailer: move it into the final trailer block"
const cab = "Co-Authored-By: A. Person <a.person@example.com>"

// commitMsg appends a line to path and commits it with msg as the whole message (git commit -F).
func (r *topicRepo) commitMsg(path, msg string) string {
	r.t.Helper()
	p := filepath.Join(r.dir, path)
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		r.t.Fatal(err)
	}
	fmt.Fprintf(f, "x%d\n", r.n)
	r.n++
	f.Close()
	m := filepath.Join(filepath.Dir(r.dir), "msg")
	if err := os.WriteFile(m, []byte(msg), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", "-A")
	r.git("commit", "-q", "-F", m)
	return r.git("rev-parse", "HEAD")
}

// runWith runs the guard as run does, with REF set to ref (empty: unset) and PATH starting with
// path (when set), from base.
func (r *topicRepo) runWith(ref, base, path string) (int, string) {
	r.t.Helper()
	cmd := exec.Command("bash", "-e", "-c", r.guard)
	cmd.Dir = r.dir
	env := append(os.Environ(), "BASE="+base, "HEAD="+r.git("rev-parse", "HEAD"), "BASE_REF=main",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C.UTF-8")
	if ref != "" {
		env = append(env, "REF="+ref)
	}
	if path != "" {
		env = append(env, "PATH="+path+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode(), string(out)
	} else if err != nil {
		r.t.Fatal(err)
	}
	return 0, string(out)
}

func lines(out string) []string { return strings.Split(strings.TrimRight(out, "\n"), "\n") }

func hasLine(out, line string) bool {
	for _, l := range lines(out) {
		if l == line {
			return true
		}
	}
	return false
}

// listed is the files the guard lists, in order.
func listed(out string) []string {
	var f []string
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "  - ") {
			f = append(f, l[4:])
		}
	}
	return f
}

// The PR that adds the profile has none on its base: the guard falls back to the default lanes
// (tests/, specs/, protected .github/ and .factory/), it never opens them (tests/test.sh,
// factory-guard).
func TestRuleMergeGuardFallsBackToTheDefaultLanes(t *testing.T) {
	t.Parallel()
	r := newRepoWith(t, "qa/", "src/a.js")
	r.git("rm", "-q", "-r", ".factory")
	base := r.commit("no profile", "")
	r.change("src/x.js", "topic", "dev")
	r.write(".factory/project.yaml", "paths: {}\n")
	r.commit("add profile", "")
	if rc, out := r.runWith("", base, ""); rc != 0 || !hasLine(out, "Lanes: specs=specs/ tests=tests/ protected=.github/|.factory/") {
		t.Errorf("the PR adding the profile: rc %d\n%s", rc, out)
	}
	sha := r.change("tests/x.test.js", "topic", "dev")
	if rc, out := r.runWith("", base, ""); rc != 1 || strings.Join(listed(out), "|") != "tests/x.test.js" || !strings.Contains(out, sha[:7]) {
		t.Errorf("dev in the default tests lane: rc %d\n%s", rc, out)
	}
}

// Off a squad branch (factory/*) a commit with no role is the owner's own: not checked. On a
// squad branch it is held to the dev lane, and so is an unknown role, which is also warned
// about (tests/test.sh, factory-guard; #46 AC11).
func TestRuleMergeGuardHoldsRolelessCommitsOnSquadBranchesOnly(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		role, path, ref string
		ok              bool
	}{
		{"", "tests/a.sh", "fix/typo", true}, {"", "tests/a.sh", "factory/1-a", false},
		{"", "specs/1-a.md", "factory/1-a", false}, {"", ".github/workflows/ci.yml", "factory/1-a", false},
		{"", "src/a.sh", "factory/1-a", true},
		{"qa", "tests/a.sh", "factory/1-a", false}, {"qa", "tests/a.sh", "fix/typo", true},
		{"dev", "tests/a.sh", "fix/typo", false}, // a role is checked on any branch
	} {
		r := newRepo(t)
		r.git("checkout", "-q", "factory/1-a")
		sha := r.change(c.path, "topic", c.role)
		rc, out := r.runWith(c.ref, r.base, "")
		if (rc == 0) != c.ok {
			t.Errorf("%q on %s, %s: rc %d\n%s", c.role, c.ref, c.path, rc, out)
		}
		if c.role == "qa" && !hasLine(out, "::warning::Unknown role 'qa' on "+sha[:7]) {
			t.Errorf("unknown role on %s: no warning\n%s", c.ref, out)
		}
		if c.role == "" && !c.ok && !strings.Contains(out, sha[:7]+" (no role) ") {
			t.Errorf("a roleless commit on a squad branch is not named (no role):\n%s", out)
		}
	}
}

// Commits the base branch already has (merged into the squad branch) are not the PR's: even from a
// stale BASE (main moved on since), the guard skips what origin/main holds, and still checks the squad's own commits after the catch-up
// (tests/test.sh, factory-guard).
func TestRuleMergeGuardSkipsTheBaseBranchsCommits(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.change("tests/yours.sh", "owner", "")
	m := r.moved()
	r.git("checkout", "-q", "factory/1-a")
	a := r.change("src/a.sh", "topic", "dev")
	r.git("merge", "-q", "--no-edit", m)
	if rc, out := r.runWith("factory/1-a", r.base, ""); rc != 0 || !strings.Contains(out, "✅ "+a[:7]) || strings.Contains(out, "change tests/yours.sh") {
		t.Errorf("after catching up: rc %d\n%s", rc, out)
	}
	r.change("tests/a.sh", "topic", "dev")
	if rc, out := r.runWith("factory/1-a", r.base, ""); rc != 1 || strings.Join(listed(out), "|") != "tests/a.sh" {
		t.Errorf("dev touching tests after catching up: rc %d\n%s", rc, out)
	}
}

// #21: git reads Factory-Role only in the final trailer block. A Factory-Role line elsewhere is
// never a role: the commit is held to the dev lane as (no role), and the guard names the line,
// as an ::error:: after the file list when the commit fails, as a ::warning:: when it passes.
func TestRuleMergeGuardHintsAMisplacedTrailer(t *testing.T) {
	t.Parallel()
	subject := "test: add acceptance tests for #18"
	for _, c := range []struct {
		name, path, msg, ref string
		rc                   int
		who                  string // the commit's line: (who)
		hint                 string // "error", "warning" or ""
	}{
		{"#18 shape", "tests/a.sh", subject + "\n\nFactory-Role: tests\n\n" + cab + "\n", "factory/1-a", 1, "no role", "error"},
		{"#18 shape, spec", "specs/1-a.md", subject + "\n\nFactory-Role: spec\n\n" + cab + "\n", "factory/1-a", 1, "no role", "error"},
		{"indented line", "tests/a.sh", subject + "\n\n  Factory-Role: tests\n\n" + cab + "\n", "factory/1-a", 1, "no role", ""},
		{"right shape", "tests/a.sh", subject + "\n\nFactory-Role: tests\n" + cab + "\n", "factory/1-a", 0, "tests", ""},
		{"lower case", "tests/a.sh", subject + "\n\nfactory-role: tests\n" + cab + "\n", "factory/1-a", 0, "tests", ""},
		{"no line", "tests/a.sh", "test: change the tests\n\nNo role here.\n\n" + cab + "\n", "factory/1-a", 1, "no role", ""},
		{"misplaced dev, dev lane", "src/a.sh", "feat: a change\n\nFactory-Role: dev\n\n" + cab + "\n", "factory/1-a", 0, "no role", "warning"},
		{"misplaced tests, dev lane", "src/a.sh", "feat: a change\n\nFactory-Role: tests\n\n" + cab + "\n", "factory/1-a", 0, "no role", "warning"},
		{"off a squad branch", "tests/a.sh", subject + "\n\nFactory-Role: tests\n\n" + cab + "\n", "fix/typo", 0, "", ""},
		{"a real trailer wins", "tests/a.sh", subject + "\n\nFactory-Role: dev\n\nFactory-Role: tests\n" + cab + "\n", "factory/1-a", 0, "tests", ""},
	} {
		r := newRepo(t)
		r.git("checkout", "-q", "factory/1-a")
		sha := r.commitMsg(c.path, c.msg)
		rc, out := r.runWith(c.ref, r.base, "")
		subj := strings.SplitN(c.msg, "\n", 2)[0]
		bad := rc != c.rc
		if c.who != "" {
			line := "✅ " + sha[:7] + " (" + c.who + ") \"" + subj + "\""
			if c.rc != 0 {
				line = "::error::Commit " + sha[:7] + " (" + c.who + ") \"" + subj + "\" leaves its lane:"
			}
			bad = bad || !hasLine(out, line)
		}
		var hints []string
		for _, l := range lines(out) {
			if strings.Contains(l, hint) {
				hints = append(hints, l)
			}
		}
		switch c.hint {
		case "":
			bad = bad || len(hints) != 0
		default:
			bad = bad || len(hints) != 1 || hints[0] != "::"+c.hint+"::"+hint
		}
		if c.hint == "error" {
			ls := lines(out)
			bad = bad || ls[len(ls)-1] != "::error::"+hint || ls[len(ls)-2] != "  - "+c.path
		}
		if bad {
			t.Errorf("%s: rc %d, want %d, hint %q:\n%s", c.name, rc, c.rc, c.hint, out)
		}
	}
	// The unknown role keeps its own warning, and no hint.
	r := newRepo(t)
	r.git("checkout", "-q", "factory/1-a")
	sha := r.commitMsg("tests/a.sh", subject+"\n\nFactory-Role: qa\n"+cab+"\n")
	if _, out := r.runWith("factory/1-a", r.base, ""); !hasLine(out, "::warning::Unknown role 'qa' on "+sha[:7]) || strings.Contains(out, hint) {
		t.Errorf("unknown role:\n%s", out)
	}
}

// gitStub is a folder holding a git that says it is version v, and otherwise runs the real git.
func gitStub(t *testing.T, v string) string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stub := fmt.Sprintf("#!/usr/bin/env bash\nif [ \"$1\" = version ]; then %s; fi\nexec %q \"$@\"\n", v, real)
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// #48: a merge commit is checked on what its author changed on top of git's own merge, with the
// role of its own trailer; an octopus merge and a git older than 2.36 fail it; a failing merge
// never stops the commits after it from being checked.
func TestRuleMergeGuardChecksMergesWholly(t *testing.T) {
	t.Parallel()
	// cleanMerge: main changed src/b.sh and tests/m.sh; the topic merges it cleanly, then extra
	// files are added to the merge (before it is committed), under role.
	cleanMerge := func(t *testing.T, role string, extra ...string) (*topicRepo, string) {
		r := newRepo(t)
		r.change("tests/m.sh", "main", "")
		r.change(".github/workflows/m.yml", "main", "")
		m := r.moved()
		r.git("checkout", "-q", "factory/1-a")
		r.change("src/t.sh", "topic", "dev")
		if c := r.merge(m); c != nil {
			t.Fatalf("conflicts: %v", c)
		}
		for _, f := range extra {
			r.write(f, "extra\n")
		}
		return r, r.mergeCommit(m, role)
	}
	t.Run("an extra file in a clean merge is the merge author's", func(t *testing.T) {
		for _, c := range []struct{ role, file string }{{"dev", "tests/x.sh"}, {"dev", "specs/2-b.md"}, {"tests", "src/x.sh"}, {"dev", ".github/x.yml"}} {
			r, _ := cleanMerge(t, c.role, c.file)
			r.fails(c.file)
		}
		r, g := cleanMerge(t, "dev")
		r.passes(g) // what main brought in (tests/, .github/) is never the merge's
	})
	t.Run("a rename out of a refused folder lists the old path, never folded", func(t *testing.T) {
		r, _ := cleanMerge(t, "dev")
		r.git("reset", "-q", "--hard", "HEAD^")
		m := r.git("rev-parse", "main")
		r.merge(m)
		r.git("mv", "tests/a.sh", "src/moved.sh")
		r.mergeCommit(m, "dev")
		r.fails("tests/a.sh")
	})
	t.Run("a dev merge is checked off a squad branch too", func(t *testing.T) {
		r, _ := cleanMerge(t, "dev", "tests/x.sh")
		if rc, out := r.runWith("fix/typo", r.base, ""); rc != 1 || strings.Join(listed(out), "|") != "tests/x.sh" {
			t.Errorf("rc %d\n%s", rc, out)
		}
	})
	t.Run("a roleless merge is held to the dev lane on a squad branch only", func(t *testing.T) {
		r := newRepo(t)
		r.change("tests/a.sh", "main", "")
		m := r.moved()
		r.git("checkout", "-q", "factory/1-a")
		r.change("tests/a.sh", "topic", "tests")
		same(t, r.merge(m), "tests/a.sh")
		r.write("tests/a.sh", "resolved\n")
		r.git("add", "-A")
		r.git("commit", "-q", "--no-edit")
		if rc, out := r.runWith("factory/1-a", r.base, ""); rc != 1 || !strings.Contains(out, "(no role) \"Merge commit '"+m+"' into factory/1-a\" leaves its lane:") ||
			strings.Join(listed(out), "|") != "tests/a.sh" {
			t.Errorf("on a squad branch: rc %d\n%s", rc, out)
		}
		if rc, out := r.runWith("fix/typo", r.base, ""); rc != 0 {
			t.Errorf("off a squad branch: rc %d\n%s", rc, out)
		}
	})
	octopus := func(t *testing.T, role string, branches int) (*topicRepo, string) {
		r := newRepo(t)
		var heads []string
		for i := 0; i < branches; i++ {
			b := fmt.Sprintf("b%d", i)
			r.git("checkout", "-q", "-b", b, r.base)
			heads = append(heads, r.change(fmt.Sprintf("src/o%d.sh", i), b, ""))
		}
		r.git("checkout", "-q", "factory/1-a")
		args := append([]string{"merge", "-q", "--no-ff", "-m", "merge: octopus\n\n" + map[bool]string{true: "Factory-Role: " + role + "\n", false: ""}[role != ""] + cab}, heads...)
		r.git(args...)
		return r, r.git("rev-parse", "HEAD")
	}
	t.Run("an octopus merge fails, naming its parents", func(t *testing.T) {
		for _, c := range []struct {
			role     string
			branches int
		}{{"dev", 2}, {"tests", 2}, {"dev", 3}, {"", 2}} {
			r, g := octopus(t, c.role, c.branches)
			who := c.role
			if who == "" {
				who = "no role"
			}
			rc, out := r.runWith("factory/1-a", r.base, "")
			want := fmt.Sprintf("::error::Commit %s (%s) \"merge: octopus\" is an octopus merge (%d parents): the guard cannot check it, merge one branch at a time", g[:7], who, c.branches+1)
			if rc != 1 || !hasLine(out, want) || strings.Contains(out, "warning:") {
				t.Errorf("%q, %d parents: rc %d\n%s", c.role, c.branches+1, rc, out)
			}
		}
		r, _ := octopus(t, "", 2)
		if rc, out := r.runWith("fix/typo", r.base, ""); rc != 0 {
			t.Errorf("a roleless octopus off a squad branch: rc %d\n%s", rc, out)
		}
	})
	t.Run("a merge needs git 2.36 or later", func(t *testing.T) {
		for _, c := range []struct {
			version string
			ok      bool
		}{
			{"echo 'git version 2.35.1'", false}, {"echo 'git version 2.36.0'", true},
			{"echo 'git version 2.39.3 (Apple Git-146)'", true}, {"echo 'nonsense'", false},
		} {
			r, g := cleanMerge(t, "dev")
			rc, out := r.runWith("factory/1-a", r.base, gitStub(t, c.version+"; exit 0"))
			v := strings.Fields(strings.Trim(c.version[5:], "'"))
			name := "unknown"
			if len(v) >= 3 {
				name = v[2]
			}
			tooOld := fmt.Sprintf("::error::Commit %s (dev) \"merge: bring main %s into #1\" is a merge commit and git %s is too old to check it: git 2.36 or later is needed", g[:7], r.git("rev-parse", "--short=7", "main"), name)
			if c.ok && rc != 0 || !c.ok && (rc != 1 || !hasLine(out, tooOld)) {
				t.Errorf("%s: rc %d\n%s", c.version, rc, out)
			}
		}
		// Without a merge commit, an old git changes nothing.
		r := newRepo(t)
		r.git("checkout", "-q", "factory/1-a")
		sha := r.change("src/x.sh", "topic", "dev")
		if rc, out := r.runWith("factory/1-a", r.base, gitStub(t, "echo 'git version 2.35.1'; exit 0")); rc != 0 || !strings.Contains(out, "✅ "+sha[:7]) {
			t.Errorf("no merge, old git: rc %d\n%s", rc, out)
		}
	})
	t.Run("the commits after a failing merge are still checked", func(t *testing.T) {
		r, _ := cleanMerge(t, "dev", "tests/x.sh")
		after := r.change("src/after.sh", "topic", "dev")
		if rc, out := r.runWith("factory/1-a", r.base, ""); rc != 1 || !strings.Contains(out, "✅ "+after[:7]) {
			t.Errorf("after an out-of-lane merge: rc %d\n%s", rc, out)
		}
		r2, _ := octopus(t, "dev", 2)
		after = r2.change("src/after.sh", "topic", "dev")
		if rc, out := r2.runWith("factory/1-a", r2.base, ""); rc != 1 || !strings.Contains(out, "✅ "+after[:7]) {
			t.Errorf("after an octopus: rc %d\n%s", rc, out)
		}
	})
	t.Run("a merge with a misplaced Factory-Role line gets the hint", func(t *testing.T) {
		for _, c := range []struct {
			extra string
			rc    int
			kind  string
		}{{"tests/x.sh", 1, "error"}, {"src/x.sh", 0, "warning"}} {
			r := newRepo(t)
			r.change("tests/m.sh", "main", "")
			m := r.moved()
			r.git("checkout", "-q", "factory/1-a")
			r.merge(m)
			r.write(c.extra, "extra\n")
			r.git("add", "-A")
			msg := filepath.Join(filepath.Dir(r.dir), "msg")
			os.WriteFile(msg, []byte("merge: bring main into #1\n\nFactory-Role: dev\n\n"+cab+"\n"), 0o644)
			r.git("commit", "-q", "-F", msg)
			rc, out := r.runWith("factory/1-a", r.base, "")
			if rc != c.rc || !hasLine(out, "::"+c.kind+"::"+hint) || !strings.Contains(out, "(no role)") {
				t.Errorf("%s: rc %d\n%s", c.extra, rc, out)
			}
		}
	})
}

// gitlabJob is the GitLab job: the template, parsed.
func gitlabJob(t *testing.T) *pyyaml.Map {
	t.Helper()
	data, err := pyyaml.Load(kitFile(t, "templates/.gitlab/factory-guard.gitlab-ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return data.(*pyyaml.Map)
}

// #46: the GitLab job is the GitHub guard's script, behind a first item that maps a merge
// request pipeline to BASE, HEAD, REF and BASE_REF; it runs only on merge requests, on a full
// clone.
func TestRuleGitLabGuardIsTheGitHubScript(t *testing.T) {
	doc := gitlabJob(t)
	if keys := doc.Keys; !reflect.DeepEqual(keys, []any{"factory-guard"}) {
		t.Errorf("top-level keys: %v, want only factory-guard", keys)
	}
	job := doc.Get("factory-guard").(*pyyaml.Map)
	want := map[string]string{
		"image":         "'bash:5.3-alpine3.25'",
		"stage":         "'test'",
		"rules":         `[{'if': '$CI_PIPELINE_SOURCE == "merge_request_event"'}]`,
		"variables":     "{'GIT_DEPTH': '0', 'GIT_STRATEGY': 'clone'}",
		"before_script": "['apk add --no-cache git yq-go']",
	}
	for k, v := range want {
		if got := pyyaml.Repr(job.Get(k)); got != v {
			t.Errorf("%s is %s, want %s", k, got, v)
		}
	}
	for _, k := range []string{"only", "except", "when", "allow_failure", "trigger"} {
		if _, ok := job.Lookup(k); ok {
			t.Errorf("the job has %s", k)
		}
	}
	items, _ := job.Get("script").([]any)
	if len(items) != 2 {
		t.Fatalf("script has %d items, want 2", len(items))
	}
	data, _ := pyyaml.Load(kitFile(t, "templates/.github/workflows/factory-guard.yml"))
	run := data.(*pyyaml.Map).Get("jobs").(*pyyaml.Map).Get("guard").(*pyyaml.Map).Get("steps").([]any)[1].(*pyyaml.Map).Get("run")
	if items[1] != run {
		t.Error("script item 1 is not the GitHub workflow's script, byte for byte")
	}
	first, _ := items[0].(string)
	if !hasLine(first, "set +o pipefail") || strings.Contains(first, "/tmp/project.yaml") {
		t.Error("script item 0 must set +o pipefail and never write /tmp/project.yaml")
	}
}

// glRepo is a GitLab job run: origin holds main (the target) and the topic branch; the job runs
// in a full clone with the target branch's remote-tracking ref deleted, as a runner's clone.
type glRepo struct {
	*topicRepo
	origin string
}

// runJob runs the job as a runner does: `set -eo pipefail`, then each script item in one bash,
// in a fresh clone of origin (depth: 0 for full), with env.
func (g *glRepo) runJob(t *testing.T, depth int, env ...string) (int, string, string) {
	t.Helper()
	doc := gitlabJob(t)
	items := doc.Get("factory-guard").(*pyyaml.Map).Get("script").([]any)
	clone := filepath.Join(t.TempDir(), "clone")
	args := []string{"clone", "-q", "--no-local"}
	if depth > 0 {
		args = append(args, "--depth", fmt.Sprint(depth))
	}
	if out, err := exec.Command("git", append(args, "file://"+g.origin, clone)...).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	exec.Command("git", "-C", clone, "update-ref", "-d", "refs/remotes/origin/main").Run()
	var script strings.Builder
	script.WriteString("set -eo pipefail\n")
	for _, it := range items {
		script.WriteString(strings.ReplaceAll(it.(string), "/tmp/project.yaml", filepath.Join(filepath.Dir(clone), "project.yaml")) + "\n")
	}
	cmd := exec.Command("bash", "-c", script.String())
	cmd.Dir = clone
	var base []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CI_") {
			base = append(base, kv)
		}
	}
	cmd.Env = append(append(base, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C.UTF-8"), env...)
	out, err := cmd.CombinedOutput()
	rc := 0
	if e, ok := err.(*exec.ExitError); ok {
		rc = e.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return rc, string(out), clone
}

func newGlRepo(t *testing.T) *glRepo {
	t.Helper()
	r := newRepo(t)
	r.git("checkout", "-q", "factory/1-a")
	return &glRepo{topicRepo: r, origin: r.dir}
}

func mrEnv(head string) []string {
	return []string{"CI_MERGE_REQUEST_TARGET_BRANCH_NAME=main", "CI_MERGE_REQUEST_SOURCE_BRANCH_NAME=factory/1-a", "CI_COMMIT_SHA=" + head}
}

// #46 AC5, AC7-AC10: the job's first item, in a runner's clone.
func TestRuleGitLabGuardMapsTheMergeRequest(t *testing.T) {
	t.Parallel()
	g := newGlRepo(t)
	in := g.change("src/x.sh", "topic", "dev")
	rc, out, clone := g.runJob(t, 0, mrEnv(in)...)
	if rc != 0 || !strings.HasPrefix(out, "Lanes: ") || !strings.Contains(out, "✅ "+in[:7]) {
		t.Errorf("an in-lane MR: rc %d\n%s", rc, out)
	}
	if err := exec.Command("git", "-C", clone, "rev-parse", "-q", "--verify", "refs/remotes/origin/main").Run(); err != nil {
		t.Error("the job did not fetch the target branch")
	}
	bad := g.change("tests/a.sh", "topic", "dev")
	if rc, out, _ := g.runJob(t, 0, append(mrEnv(in), "CI_MERGE_REQUEST_SOURCE_BRANCH_SHA="+bad)...); rc != 1 || strings.Join(listed(out), "|") != "tests/a.sh" {
		t.Errorf("the source branch SHA wins over CI_COMMIT_SHA: rc %d\n%s", rc, out)
	}
	if rc, out, _ := g.runJob(t, 0, append(mrEnv(in), "CI_MERGE_REQUEST_SOURCE_BRANCH_SHA=")...); rc != 0 {
		t.Errorf("an empty source branch SHA falls back to CI_COMMIT_SHA: rc %d\n%s", rc, out)
	}
	for _, c := range []struct {
		name string
		env  []string
		want string
	}{
		{"target unset", []string{"CI_MERGE_REQUEST_SOURCE_BRANCH_NAME=factory/1-a", "CI_COMMIT_SHA=" + in}, "::error::factory-guard runs only in merge request pipelines: CI_MERGE_REQUEST_TARGET_BRANCH_NAME is not set"},
		{"target empty", append(mrEnv(in), "CI_MERGE_REQUEST_TARGET_BRANCH_NAME="), "::error::factory-guard runs only in merge request pipelines: CI_MERGE_REQUEST_TARGET_BRANCH_NAME is not set"},
		{"source unset", []string{"CI_MERGE_REQUEST_TARGET_BRANCH_NAME=main", "CI_COMMIT_SHA=" + in}, "::error::factory-guard runs only in merge request pipelines: CI_MERGE_REQUEST_SOURCE_BRANCH_NAME is not set"},
		{"sha unset", []string{"CI_MERGE_REQUEST_TARGET_BRANCH_NAME=main", "CI_MERGE_REQUEST_SOURCE_BRANCH_NAME=factory/1-a"}, "::error::factory-guard runs only in merge request pipelines: CI_COMMIT_SHA is not set"},
		{"all unset", nil, "::error::factory-guard runs only in merge request pipelines: CI_MERGE_REQUEST_TARGET_BRANCH_NAME is not set"},
		{"target gone", append(mrEnv(in), "CI_MERGE_REQUEST_TARGET_BRANCH_NAME=gone"), "::error::Cannot fetch the target branch 'gone' from origin: factory-guard cannot read the lanes"},
		{"head not a commit", mrEnv("0123456789abcdef0123456789abcdef01234567"), "::error::The merge request head 0123456789abcdef0123456789abcdef01234567 is not a commit of the clone"},
	} {
		if rc, out, _ := g.runJob(t, 0, c.env...); rc != 1 || strings.TrimRight(out, "\n") != c.want {
			t.Errorf("%s: rc %d, output %q, want %q", c.name, rc, out, c.want)
		}
	}
	rc, out, clone = g.runJob(t, 1, mrEnv(bad)...)
	shallow, _ := exec.Command("git", "-C", clone, "rev-parse", "--is-shallow-repository").Output()
	if rc != 1 || strings.TrimRight(out, "\n") != `::error::The clone is shallow: factory-guard needs the full history (GIT_DEPTH: "0")` || strings.TrimSpace(string(shallow)) != "true" {
		t.Errorf("a shallow clone: rc %d, %q, still shallow: %s", rc, out, shallow)
	}
}

// #46 AC11-AC14: on the same commits, the GitLab job and the GitHub step give the same output and
// exit code.
func TestRuleGitLabAndGitHubGuardsAgree(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		build func(r *topicRepo)
	}{
		{"each role in its lane", func(r *topicRepo) {
			r.change("specs/2-b.md", "x", "spec")
			r.change("tests/b.sh", "x", "tests")
			r.change("src/x.sh", "x", "dev")
		}},
		{"dev touching tests", func(r *topicRepo) { r.change("tests/a.sh", "x", "dev") }},
		{"roleless tests on a squad branch", func(r *topicRepo) { r.change("tests/a.sh", "x", "") }},
		{"unknown role", func(r *topicRepo) { r.change("tests/a.sh", "x", "qa") }},
		{"misplaced trailer", func(r *topicRepo) {
			r.commitMsg("tests/a.sh", "test: x\n\nFactory-Role: tests\n\n"+cab+"\n")
		}},
		{"dev touching .gitlab-ci.yml (protected)", func(r *topicRepo) {
			r.git("checkout", "-q", "main")
			r.write(".factory/project.yaml", "paths:\n  specs: specs/\n  tests: tests/\n  protected: [.github/, .factory/, .gitlab/, .gitlab-ci.yml]\n")
			r.base = r.commit("protect .gitlab", "")
			r.git("checkout", "-q", "-B", "factory/1-a", r.base)
			r.change(".gitlab-ci.yml", "x", "dev")
			r.change(".gitlab/factory-guard.gitlab-ci.yml", "x", "dev")
		}},
		{"an out-of-lane conflict resolution", func(r *topicRepo) {
			r.git("checkout", "-q", "main")
			r.change("tests/a.sh", "main", "")
			m := r.git("rev-parse", "HEAD")
			r.git("checkout", "-q", "factory/1-a")
			r.change("tests/a.sh", "topic", "tests")
			r.merge(m)
			r.write("tests/a.sh", "resolved\n")
			r.mergeCommit(m, "dev")
		}},
		{"an octopus", func(r *topicRepo) {
			var heads []string
			for _, b := range []string{"o1", "o2"} {
				r.git("checkout", "-q", "-b", b, r.base)
				heads = append(heads, r.change("src/"+b+".sh", b, ""))
			}
			r.git("checkout", "-q", "factory/1-a")
			r.git(append([]string{"merge", "-q", "--no-ff", "-m", "merge: octopus\n\nFactory-Role: dev"}, heads...)...)
		}},
	} {
		g := newGlRepo(t)
		c.build(g.topicRepo)
		g.git("checkout", "-q", "factory/1-a")
		ghRC, ghOut := g.runWith("factory/1-a", g.git("rev-parse", "main"), "") // GitLab's BASE: the target's tip
		head := g.git("rev-parse", "HEAD")
		glRC, glOut, _ := g.runJob(t, 0, mrEnv(head)...)
		if ghRC != glRC || ghOut != glOut {
			t.Errorf("%s: GitHub rc %d:\n%s\nGitLab rc %d:\n%s", c.name, ghRC, ghOut, glRC, glOut)
		}
	}
}
