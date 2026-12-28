package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// cr-update (#134), criteria 1 to 9: an approved branch that is only behind main is updated, proven
// and waited for. The guard's side (criterion 10) is in internal/guard, the instructions (11) and the
// documents (16) in internal/render, the release notes (12 to 14) in release_notes_test.go.
//
// The topic and its forge are cr-protected's (cr_protected_test.go): real git in repos each test
// creates, recorded forge answers. Here the forge follows the branch in origin, since the verb pushes,
// and the clock is the Env's Now and Sleep: a sleep moves Now and returns at once.

const (
	cuHead = "forge: cr-update: "
	cuTick = 30 * time.Second
)

// The states a read of the checks finds.
const (
	cuOver     = "over"     // passed and skipped
	cuRed      = "red"      // failed and cancelled
	cuPending  = "pending"  // one failed, one runs
	cuNone     = "none"     // the forge shows no check
	cuError    = "error"    // the call fails
	cuFormer   = "former"   // the forge still shows the former head, all green
	cuPipeline = "pipeline" // GitLab: the new head, with the pipeline of the former one, all green
)

// cuTopic is topic #7 with an approved commit, on PR #3.
type cuTopic struct {
	*cpTopic
	a      string                                                         // the approved commit
	option string                                                         // --base ("": the PR's base)
	state  func(push, read int) string                                    // the checks at a read of the head after that many pushes, both from 0 (nil: over)
	sleep  func(push, read int)                                           // called at each sleep, after that read
	git1   func(verb string, argv []string) (rc int, err string, do bool) // git's answer in place of git's own
	hooks  string                                                         // where the clone's hooks write
	at     *cuRun
}

// cuSeq is a state per read, the last one repeated, after every push.
func cuSeq(states ...string) func(int, int) string {
	return func(_, read int) string { return states[min(read, len(states)-1)] }
}

// cuNew is a topic whose first commit has the owner's Go; main moves only when a test says so.
func cuNew(t *testing.T, f cpForge, topic ...func(c *cuTopic)) *cuTopic {
	t.Helper()
	c := &cuTopic{cpTopic: cpNew(t, f), hooks: filepath.Join(t.TempDir(), "hooks.log")}
	// The clone has its own identity, hooks that refuse everything, and work in progress.
	cpGit(t, c.clone, "config", "user.name", "Squad")
	cpGit(t, c.clone, "config", "user.email", "squad@example.com")
	for _, h := range []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit", "pre-merge-commit", "post-merge", "pre-push", "post-checkout", "reference-transaction"} {
		rc := "1"
		if h == "reference-transaction" {
			rc = "0"
		}
		mustWrite(t, filepath.Join(c.clone, ".git", "hooks", h), "#!/bin/sh\necho "+h+" >> '"+c.hooks+"'\nexit "+rc+"\n", 0o755)
	}
	mustWrite(t, filepath.Join(c.clone, "src/a.go"), "staged\n", 0o644)
	cpGit(t, c.clone, "add", "src/a.go")
	mustWrite(t, filepath.Join(c.clone, "src/a.go"), "not staged\n", 0o644)
	mustWrite(t, filepath.Join(c.clone, "untracked"), "x\n", 0o644)
	c.write("src/topic.go", "topic\n")
	for _, x := range topic {
		x(c)
	}
	c.a = c.commit("feat: the topic", "dev")
	c.push()
	c.approve(c.a, "10:00:00")
	return c
}

func cuGo(a string) string { return "<!-- factory:release-go head=" + a + " -->" }

func cuHolds(a, head string) string {
	return "<!-- factory:release-holds approved=" + a + " head=" + head + " -->"
}

// approve is the owner's release Go on a commit, as the gatekeeper relays it.
func (c *cuTopic) approve(a, at string) {
	c.comment("### 🛡️ gatekeeper — Decision relayed\nHuman decision: Go ✅\n\n"+cuGo(a), true, at)
}

// onMain commits a change on main and pushes it, and goes back to the branch: the new head of main.
func (c *cuTopic) onMain(change func()) string {
	c.t.Helper()
	was := c.git("rev-parse", "HEAD")
	c.git("checkout", "-q", "main")
	change()
	m := c.commit("main moves on", "")
	c.git("push", "-q", "origin", "main")
	c.git("checkout", "-q", "-B", c.branch, was)
	return m
}

// mainWrites is onMain with files: a path, its text, and so on.
func (c *cuTopic) mainWrites(files ...string) string {
	c.t.Helper()
	return c.onMain(func() {
		for i := 0; i < len(files); i += 2 {
			c.write(files[i], files[i+1])
		}
	})
}

// mergeMain is git's own merge of main in the branch, made by hand: the commit. It has no conflict.
func (c *cuTopic) mergeMain() string {
	c.t.Helper()
	c.git("merge", "-q", "--no-ff", "-m", "by hand", "main")
	return c.git("rev-parse", "HEAD")
}

// mergeWith is a merge of ref in the branch whose result change has edited: the commit.
func (c *cuTopic) mergeWith(ref string, change func()) string {
	c.t.Helper()
	cpGitErr(c.work, "merge", "-q", "--no-ff", "--no-commit", ref) // it may conflict
	change()
	c.git("add", "-A")
	c.git("commit", "-q", "-m", "merge: bring main into #7", "-m", "Factory-Role: dev")
	if n := len(strings.Fields(c.git("rev-list", "--parents", "-n1", "HEAD"))); n != 3 {
		c.t.Fatalf("the merge has %d parents", n-1)
	}
	return c.git("rev-parse", "HEAD")
}

func (c *cuTopic) mainTip() string {
	c.t.Helper()
	return cpGit(c.t, c.origin, "rev-parse", "refs/heads/"+c.base)
}

// cuRunner is the verb's Runner: git for real, without an identity in the environment.
type cuRunner struct {
	*forgetest.Fake
	c   *cuTopic
	bad []string // what the verb must never do
}

func (r *cuRunner) Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if argv[0] != "git" {
		return (&cpRunner{Fake: r.Fake, onForge: r.c.follow(r.Fake)}).Run(argv, stdin, stdout, stderr)
	}
	line, verb := strings.Join(argv[1:], " "), ""
	if m := cpGitVerb.FindStringSubmatch(line); m != nil {
		verb = m[1]
	}
	if verb == "push" {
		for _, a := range argv[1:] {
			if regexp.MustCompile(`^(\+|--force|--mirror|--delete|--prune|-[a-zA-Z]*[fd])`).MatchString(a) {
				r.bad = append(r.bad, "a push that may rewrite or delete: "+line)
			}
		}
	}
	if r.c.git1 != nil {
		if rc, text, do := r.c.git1(verb, argv); do {
			io.WriteString(stderr, text)
			return rc, nil
		}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	for _, v := range cpEnv() {
		if !strings.HasPrefix(v, "GIT_AUTHOR_") && !strings.HasPrefix(v, "GIT_COMMITTER_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	if ran, _ := os.ReadFile(r.c.hooks); len(ran) > 0 {
		os.Remove(r.c.hooks)
		if verb != "fetch" { // no criterion speaks of the hooks of a fetch
			r.bad = append(r.bad, "git "+verb+" ran the hooks "+strings.Join(strings.Fields(string(ran)), ", "))
		}
	}
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode(), nil
	}
	return 0, err
}

// cuRun is where a run is: how many pushes the branch had, how many times its head's checks were
// read, and when.
type cuRun struct {
	tip, former string
	push, read  int
	reading     bool
	reads       []time.Time // the first read of each tick, on the last head
	now         time.Time
	sleeps      int
}

// follow sets the forge's answers before each call, for the branch as it is in origin.
func (c *cuTopic) follow(fake *forgetest.Fake) func(string) {
	return func(line string) {
		w := c.at
		tip, err := cpGitErr(c.origin, "rev-parse", "--verify", "-q", "refs/heads/"+c.branch)
		if tip = strings.TrimSpace(tip); err != nil {
			tip = w.tip
		}
		if c.head != "" {
			tip = c.head
		}
		if tip != w.tip {
			w.former, w.tip, w.push, w.read, w.reading, w.reads = w.tip, tip, w.push+1, 0, false, nil
		}
		state := cuOver
		if c.state != nil {
			state = c.state(w.push, w.read)
		}
		head, pipeline := tip, tip
		if w.push > 0 && (state == cuFormer || state == cuPipeline) {
			if pipeline = w.former; state == cuFormer {
				head = w.former
			}
		}
		word := map[string][2]string{cuRed: {"fail", "cancel"}, cuPending: {"fail", "pending"}}[state]
		if word[0] == "" {
			word = [2]string{"pass", "skip"}
		}
		checks := c.checksAnswer([]cpCheck{{"tests", "ci", word[0]}, {"lint", "ci", word[1]}})
		switch {
		case state == cuError:
			checks = forgetest.Answer{Err: "HTTP 500\n", RC: 1}
		case state == cuNone && c.f.name == "GitHub":
			checks = forgetest.Answer{Err: "no checks reported on the '" + c.branch + "' branch\n", RC: 1}
		case state == cuNone:
			checks = forgetest.Answer{Out: "[]"}
		}
		fake.On(c.pullCall(), forgetest.Answer{Out: c.pull(head, pipeline)}).On(c.checksCall(), checks)
		isChecks := line == c.checksCall() || strings.HasPrefix(line, strings.TrimSuffix(c.checksCall(), "*"))
		if (isChecks || line == c.pullCall() && pipeline != tip) && !w.reading {
			w.reading, w.reads = true, append(w.reads, w.now)
		}
	}
}

// cuResult is one run of the verb.
type cuResult struct {
	c             *cuTopic
	t             *testing.T
	what          string
	rc            int
	out, err      string
	before, after string // the branch's head in origin
	reads         []time.Time
	waited        time.Duration // from the first read of the last head to the end
	killed        bool
}

type cuKill struct{}

// kept is what a run must leave as it was: in the clone, everything but the remote-tracking ref of
// the branch; in origin, every ref but the branch and main.
func (c *cuTopic) kept() string {
	var b strings.Builder
	for _, l := range splitLines(cpGit(c.t, c.origin, "for-each-ref")) {
		if !strings.HasSuffix(l, "\trefs/heads/"+c.branch) && !strings.HasSuffix(l, "\trefs/heads/"+c.base) {
			b.WriteString("origin " + l + "\n")
		}
	}
	for _, l := range splitLines(cpGit(c.t, c.clone, "for-each-ref")) {
		if !strings.HasSuffix(l, "\trefs/remotes/origin/"+c.branch) {
			b.WriteString(l + "\n")
		}
	}
	for _, args := range [][]string{{"worktree", "list", "--porcelain"}, {"rev-parse", "--symbolic-full-name", "HEAD"}, {"ls-files", "-s"}, {"status", "--porcelain"}, {"diff"}} {
		b.WriteString(cpGit(c.t, c.clone, args...) + "\n")
	}
	return b.String()
}

// run runs the verb, and checks what holds for every run: the clone is as before, the push rewrites
// nothing, no hook runs, the forge is only read.
func (c *cuTopic) run(what string) (res cuResult) {
	c.t.Helper()
	what = c.f.name + ": " + what
	tip, _ := cpGitErr(c.origin, "rev-parse", "--verify", "-q", "refs/heads/"+c.branch)
	tip = strings.TrimSpace(tip)
	env := forgetest.NewEnv(c.t, c.f.config)
	r := &cuRunner{Fake: env.Fake, c: c}
	env.Run = r
	w := &cuRun{tip: tip, now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
	if c.head != "" {
		w.tip = c.head
	}
	c.at = w
	env.Now = func() time.Time { return w.now }
	env.Sleep = func(d time.Duration) {
		if w.sleeps++; w.sleeps > 2000 {
			c.t.Fatalf("%s: the run never ends", what)
		}
		w.now = w.now.Add(d)
		push, read := w.push, w.read
		if w.reading {
			w.read, w.reading = w.read+1, false
		}
		if c.sleep != nil {
			c.sleep(push, read)
		}
	}
	r.On(c.commentsCall(), c.commentsAnswer(c.comments)).
		On(gl(P+"/pipelines/500/bridges")+"?*", forgetest.Answer{Out: "[]"}).
		On(gl(P+"/members/all")+"?*", forgetest.Answer{Out: `[{"id": 11, "access_level": 50}, {"id": 12, "access_level": 20}]`}).
		On("gh api repos/o/r/issues/7", forgetest.Answer{Out: cpJSON(obj{"number": 7, "body": "The idea", "author_association": "OWNER"})})
	if c.answers != nil {
		c.answers(&cpRunner{Fake: env.Fake})
	}
	option := c.option
	if option == "" {
		option = c.base
	}
	before := c.kept()
	res = cuResult{c: c, t: c.t, what: what, before: tip}
	func() {
		defer func() {
			if x := recover(); x != nil {
				if _, ok := x.(cuKill); !ok {
					panic(x)
				}
				res.killed = true
			}
		}()
		res.rc = run(env, "cr-update", "-R", c.f.repo, "3", "--issue", c.number, "--clone", c.clone, "--base", option)
	}()
	if after := c.kept(); after != before {
		c.t.Errorf("%s: the run changed the clone, or another ref of origin:\n%s\nwas:\n%s", what, after, before)
	}
	for _, l := range env.Fake.Lines() {
		if !cpReads.MatchString(l) || cpWrites.MatchString(l) {
			c.t.Errorf("%s: a call that is not a read: %q", what, l)
		}
	}
	for _, x := range r.bad {
		c.t.Errorf("%s: %s", what, x)
	}
	after, _ := cpGitErr(c.origin, "rev-parse", "--verify", "-q", "refs/heads/"+c.branch)
	res.out, res.err, res.after, res.reads = env.Out.String(), env.ErrBuf.String(), strings.TrimSpace(after), w.reads
	if len(w.reads) > 0 {
		res.waited = w.now.Sub(w.reads[0])
	}
	return res
}

// ready says the run exits 0 with `ready <h> <m> <k>`, h being the head of the branch in origin.
func (r cuResult) ready(h, m string, k int) {
	r.t.Helper()
	if want := fmt.Sprintf("ready %s %s %d\n", h, m, k); r.rc != 0 || r.out != want {
		r.t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 0 and %q", r.what, r.rc, r.out, r.err, want)
	}
	r.at(h)
}

// back says the run exits 5 with `back <h> <m> <k>` and exactly this reason, h being the head of the
// branch in origin.
func (r cuResult) back(h, m string, k int, reason string) {
	r.t.Helper()
	want, text := fmt.Sprintf("back %s %s %d\n", h, m, k), cuHead+"refused: "+reason+"\n"
	if r.rc != 5 || r.out != want || r.err != text {
		r.t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 5, %q and %q", r.what, r.rc, r.out, r.err, want, text)
	}
	r.at(h)
}

// at says that the branch in origin is at this commit.
func (r cuResult) at(h string) {
	r.t.Helper()
	if r.after != h {
		r.t.Errorf("%s: the branch in origin is at %q, want %q (it was at %q)", r.what, r.after, h, r.before)
	}
}

// cannot says the run exits 1 with nothing on stdout, and every line of stderr is the verb's.
func (r cuResult) cannot() {
	r.t.Helper()
	if r.rc != 1 || r.out != "" || !regexp.MustCompile(`\A(`+cuHead+`\S.*\n)+\z`).MatchString(r.err) || strings.Contains(r.err, "refused: ") {
		r.t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 1, nothing on stdout, and lines %q", r.what, r.rc, r.out, r.err, cuHead+"<what>")
	}
}

// stopped says the run exits 1 and answers nothing.
func (r cuResult) stopped() {
	r.t.Helper()
	if r.rc != 1 || r.out != "" || strings.Contains(r.err, "unknown verb") {
		r.t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 1 and nothing on stdout", r.what, r.rc, r.out, r.err)
	}
}

// readTimes says that the checks of the last head were read n times, 30 seconds apart.
func (r cuResult) readTimes(n int) {
	r.t.Helper()
	if len(r.reads) != n {
		r.t.Errorf("%s: the checks were read %d times, want %d", r.what, len(r.reads), n)
	}
	for i := 1; i < len(r.reads); i++ {
		if d := r.reads[i].Sub(r.reads[i-1]); d != cuTick {
			r.t.Errorf("%s: %s between the reads %d and %d, want %s", r.what, d, i, i+1, cuTick)
			return
		}
	}
}

// isUpdate says that commit n is the merge of m (of the branch base) on h, as criterion 2 wants it.
func (c *cuTopic) isUpdate(n, h, m string) {
	c.t.Helper()
	if n == h || n == "" {
		c.t.Errorf("%s: nothing was pushed on %s", c.f.name, h)
		return
	}
	if got := cpGit(c.t, c.origin, "log", "-1", "--format=%P", n); got != h+" "+m {
		c.t.Errorf("%s: the parents of the pushed commit are %s, want %s then %s", c.f.name, got, h, m)
	}
	tree, err := cpGitErr(c.origin, "merge-tree", "--write-tree", h, m)
	if got := cpGit(c.t, c.origin, "rev-parse", n+"^{tree}"); err != nil || got != strings.TrimSpace(tree) {
		c.t.Errorf("%s: the tree of the pushed commit is %s, want git's own: %s (%v)", c.f.name, got, tree, err)
	}
	want := "merge: bring " + c.base + " " + c7(m) + " into #7\n\nRefs #7\n\nFactory-Role: dev"
	if got := cpGit(c.t, c.origin, "log", "-1", "--format=%B", n); got != want {
		c.t.Errorf("%s: the message is %q, want %q", c.f.name, got, want)
	}
}

// cuBoth runs a test on the two forges.
func cuBoth(t *testing.T, name string, test func(t *testing.T, f cpForge)) {
	for _, f := range cpForges {
		t.Run(strings.Replace(name, " — ", " — "+f.name+": ", 1), func(t *testing.T) {
			t.Parallel()
			test(t, f)
		})
	}
}

// --- The arguments --------------------------------------------------------------------------

func TestCrUpdateArguments(t *testing.T) {
	for args, want := range map[string]string{
		"--issue 7 --clone /c --base main":         "cr-update: missing <n>",
		"3 --clone /c --base main":                 "cr-update: --issue is required",
		"3 --issue 7 --base main":                  "cr-update: --clone is required",
		"3 --issue 7 --clone /c":                   "cr-update: --base is required",
		"03 --issue 7 --clone /c --base main":      "",
		"3 --issue 07 --clone /c --base main":      "",
		"3 --issue 7 --clone /c --base main --x":   "cr-update: unexpected argument '--x'",
		"3 --issue 7 --clone /c --base --declared": "",
	} {
		t.Run("AC1 — the arguments: "+args, func(t *testing.T) {
			env := forgetest.NewEnv(t, forgetest.GitHubJSON)
			rc := run(env, append([]string{"cr-update", "-R", "o/r"}, strings.Fields(args)...)...)
			errs := env.ErrBuf.String()
			if rc != 2 || env.Out.String() != "" || len(env.Fake.Calls) != 0 || strings.Contains(errs, "unknown verb") || !strings.HasPrefix(errs, "forge: "+want) {
				t.Errorf("exit %d, stdout %q, stderr %q, calls %q, want the usage error %q", rc, env.Out, errs, env.Fake.Lines(), want)
			}
		})
	}
}

// --- Criterion 1 ----------------------------------------------------------------------------

func TestCrUpdateNeverSendsAnUpToDateBranchBack(t *testing.T) {
	cuBoth(t, "AC1 — an up-to-date branch is ready and nothing is pushed", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		r := c.run("the approved commit")
		r.ready(c.a, c.mainTip(), 0)
		r.readTimes(2)
	})
	cuBoth(t, "AC1 — a head that review recorded as covered is ready", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		m := c.mainWrites("src/a.go", "main\n")
		h := c.mergeWith("main", func() { c.write("src/topic.go", "resolved\n") })
		c.push()
		c.comment(cuHolds(c.a, h), true, "11:00:00")
		c.run("the recorded commit").ready(h, m, 0)
	})
}

// --- Criterion 2 ----------------------------------------------------------------------------

func TestCrUpdatePushesACleanMerge(t *testing.T) {
	const lines = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n"
	cuBoth(t, "AC2 — a clean merge is pushed as one commit", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.onMain(func() { c.write("src/both.txt", lines) })
		c.mergeMain()
		c.write("src/both.txt", strings.Replace(lines, "12\n", "topic\n", 1))
		c.a = c.commit("feat: both", "dev")
		c.push()
		c.approve(c.a, "11:00:00")
		m := c.mainWrites("src/both.txt", strings.Replace(lines, "1\n", "main\n", 1), "tests/new.txt", "x\n", ".github/workflows/ci.yml", "main\n")
		r := c.run("behind main")
		n := c.tip()
		c.isUpdate(n, c.a, m)
		r.ready(n, m, 1)
		r.readTimes(2)
		c.run("again").ready(n, m, 1)
	})
	cuBoth(t, "AC2 — the base is the value of --base, in the message too", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.git("push", "-q", "origin", "main:refs/heads/next")
		c.base = "next"
		c.git("checkout", "-q", "-b", "next", "main")
		c.write("src/next.go", "next\n")
		m := c.commit("next moves on", "")
		c.git("push", "-q", "origin", "next")
		c.git("checkout", "-q", c.branch)
		r := c.run("behind next")
		n := c.tip()
		c.isUpdate(n, c.a, m)
		r.ready(n, m, 1)
	})
	cuBoth(t, "AC2 — a commit that review recorded as covered is updated too", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.write("src/topic.go", "resolved\n")
		h := c.commit("a commit review looked at", "dev")
		c.push()
		c.comment(cuHolds(c.a, h), true, "11:00:00")
		m := c.mainWrites("src/a.go", "main\n")
		r := c.run("the recorded commit, behind main")
		n := c.tip()
		c.isUpdate(n, h, m)
		r.ready(n, m, 1)
	})
}

// --- Criterion 3 ----------------------------------------------------------------------------

const cuConflict = "main conflicts with the branch in "

func TestCrUpdatePushesNothingOnAConflict(t *testing.T) {
	const bin = "\x00\x01\x02 binary "
	for _, x := range []struct {
		name, file  string
		topic, main func(c *cuTopic)
	}{
		{"a conflict in a test file pushes nothing", "tests/a_test.sh", func(c *cuTopic) { c.write("tests/a_test.sh", "topic\n") }, func(c *cuTopic) { c.write("tests/a_test.sh", "main\n") }},
		{"a conflict in CHANGELOG.md only pushes nothing", "CHANGELOG.md", func(c *cuTopic) { c.write("CHANGELOG.md", "topic\n") }, func(c *cuTopic) { c.write("CHANGELOG.md", "main\n") }},
		{"a modify/delete conflict pushes nothing", "src/a.go", func(c *cuTopic) { c.write("src/a.go", "topic\n") }, func(c *cuTopic) { c.git("rm", "-q", "src/a.go") }},
		{"a delete/modify conflict pushes nothing", "src/a.go", func(c *cuTopic) { c.git("rm", "-q", "src/a.go") }, func(c *cuTopic) { c.write("src/a.go", "main\n") }},
		{"a binary conflict pushes nothing", "img/a.bin", func(c *cuTopic) { c.write("img/a.bin", bin+"topic") }, func(c *cuTopic) { c.write("img/a.bin", bin+"main") }},
		{"a newline in a name is escaped", `a\nb.txt`, func(c *cuTopic) { c.write("a\nb.txt", "topic\n") }, func(c *cuTopic) { c.write("a\nb.txt", "main\n") }},
		{"an accent in a name is not escaped", "café.txt", func(c *cuTopic) { c.write("café.txt", "topic\n") }, func(c *cuTopic) { c.write("café.txt", "main\n") }},
	} {
		cuBoth(t, "AC3 — "+x.name, func(t *testing.T, f cpForge) {
			c := cuNew(t, f, x.topic)
			m := c.onMain(func() { x.main(c) })
			c.run("a conflict").back(c.a, m, 0, cuConflict+x.file)
		})
	}

	t.Run("AC3 — the files are on one line, sorted by their bytes, each a printed path", func(t *testing.T) {
		t.Parallel()
		// In the order of the bytes. Escaped first, "a\nb" would come after "aZ".
		names := []string{"B.txt", "a\tb", "a\nb", "a b", `a"b`, "aZ", `a\b`, "a\u00a0b", "a\xffb", "café.txt", "dir/z", "é"}
		put := func(c *cuTopic, text string) {
			for _, n := range names {
				c.write(n, text)
			}
		}
		c := cuNew(t, cpForges[0], func(c *cuTopic) { put(c, "topic\n") })
		m := c.onMain(func() { put(c, "main\n"); c.write("clean.txt", "x\n") })
		c.run("many conflicts").back(c.a, m, 0, cuConflict+`B.txt, a\tb, a\nb, a b, a"b, aZ, a\b, a\u00a0b, a\ufffdb, café.txt, dir/z, é`)
	})
	t.Run("AC3 — the reason names the value of --base", func(t *testing.T) {
		t.Parallel()
		c := cuNew(t, cpForges[0], func(c *cuTopic) { c.write("x", "topic\n") })
		c.git("checkout", "-q", "-b", "next", "main")
		c.write("x", "next\n")
		m := c.commit("next moves on", "")
		c.git("push", "-q", "origin", "next")
		c.git("checkout", "-q", c.branch)
		c.base = "next"
		c.run("a conflict with next").back(c.a, m, 0, "next conflicts with the branch in x")
	})
	t.Run("AC3 — a conflict after a carried merge says how many merges came in", func(t *testing.T) {
		t.Parallel()
		c := cuNew(t, cpForges[0], func(c *cuTopic) { c.write("x", "topic\n") })
		c.mainWrites("src/a.go", "main\n")
		h := c.mergeMain()
		c.push()
		m := c.mainWrites("x", "main\n")
		c.run("one merge, then a conflict").back(h, m, 1, cuConflict+"x")
	})
}

// --- Criterion 4 ----------------------------------------------------------------------------

func cuNotClean(bad, h string) string {
	return c7(bad) + " is not a clean merge of main: the Go does not cover " + c7(h)
}

func TestCrUpdateCarriesTheGoThroughCleanMergesOnly(t *testing.T) {
	cuBoth(t, "AC4 — a chain of clean merges is covered, whoever made them", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.mainWrites("src/m1.go", "1\n")
		c.mergeMain()
		// The first merge brings a commit of main that is no longer its head.
		m := c.mainWrites("src/m2.go", "2\n", "src/a.go", "main\n")
		h := c.mergeMain()
		c.push()
		c.run("two merges, up to date").ready(h, m, 2)
		m = c.mainWrites("src/m3.go", "3\n")
		r := c.run("two merges, behind")
		n := c.tip()
		c.isUpdate(n, h, m)
		r.ready(n, m, 3)
	})

	// Each case makes the branch and gives the commit to name.
	orphan := func(c *cuTopic) string {
		sha := c.git("commit-tree", "-m", "a new root", "HEAD^{tree}")
		c.git("reset", "-q", "--hard", sha)
		return sha
	}
	root := func(c *cuTopic) string { return c.git("rev-list", "--max-parents=0", "main") }
	for _, x := range []struct {
		name  string
		topic func(c *cuTopic) string
	}{
		{"an ordinary commit after the approved one", func(c *cuTopic) string {
			c.write("src/late.go", "late\n")
			return c.commit("feat: late", "dev")
		}},
		{"an empty commit after the approved one", func(c *cuTopic) string { return c.commit("empty", "dev") }},
		{"an ordinary commit under a clean merge", func(c *cuTopic) string {
			c.write("src/late.go", "late\n")
			bad := c.commit("feat: late", "dev")
			c.mainWrites("src/m1.go", "1\n")
			c.mergeMain()
			return bad
		}},
		{"a merge with one more changed file, in the dev lane", func(c *cuTopic) string {
			c.mainWrites("src/m1.go", "1\n")
			return c.mergeWith("main", func() { c.write("src/more.go", "more\n") })
		}},
		{"a merge that keeps the branch's own binary file", func(c *cuTopic) string {
			c.mainWrites("img/a.bin", "\x00main")
			return c.mergeWith("main", func() { c.git("checkout", "--ours", "--", "img/a.bin") })
		}},
		{"a merge of a branch that is not in main's history", func(c *cuTopic) string {
			c.git("checkout", "-q", "-b", "other", "main")
			c.write("src/other.go", "other\n")
			c.commit("another topic", "dev")
			c.git("checkout", "-q", c.branch)
			return c.mergeWith("other", func() {})
		}},
		{"a merge whose first parent is main", func(c *cuTopic) string {
			c.mainWrites("src/m1.go", "1\n")
			sha := c.git("commit-tree", "-m", "the other way", "-p", "main", "-p", "HEAD", c.git("merge-tree", "--write-tree", "main", "HEAD"))
			c.git("reset", "-q", "--hard", sha)
			return sha
		}},
		{"an octopus merge", func(c *cuTopic) string {
			m1 := c.mainWrites("src/m1.go", "1\n")
			c.mainWrites("src/m2.go", "2\n")
			// The parents are the branch, then two commits of main, and the tree is the clean one.
			sha := c.git("commit-tree", "-m", "octopus", "-p", "HEAD", "-p", "main", "-p", m1, c.git("merge-tree", "--write-tree", "HEAD", "main"))
			c.git("reset", "-q", "--hard", sha)
			return sha
		}},
		{"a rewritten branch whose head is an ordinary commit", func(c *cuTopic) string {
			c.git("reset", "-q", "--hard", "main")
			c.write("src/topic.go", "topic\n")
			return c.commit("feat: the topic, rewritten", "dev")
		}},
		{"a rewritten branch of clean merges down to the root", func(c *cuTopic) string {
			c.git("reset", "-q", "--hard", root(c))
			c.mergeMain()
			c.mainWrites("src/m1.go", "1\n")
			c.mergeMain()
			return root(c)
		}},
		{"a clean merge that combines two versions of a changelog", func(c *cuTopic) string {
			c.mainWrites("HISTORY.md", cuTopEdit)
			return c.mergeMain()
		}},
	} {
		start := func(t *testing.T, f cpForge) *cuTopic {
			// Main holds a changelog, and the approved commit has changed it and a binary file.
			c := cuNew(t, f)
			c.mainWrites("HISTORY.md", cuText, "img/a.bin", "\x00base")
			c.git("reset", "-q", "--hard", "main")
			c.write("src/topic.go", "topic\n")
			c.write("img/a.bin", "\x00topic")
			c.write("HISTORY.md", cuEndEdit)
			c.a = c.commit("feat: the topic", "dev")
			c.push()
			c.approve(c.a, "10:30:00")
			return c
		}
		cuBoth(t, "AC4 — not covered: "+x.name, func(t *testing.T, f cpForge) {
			c := start(t, f)
			bad := x.topic(c)
			h := c.push()
			m := c.mainWrites("src/later.go", "later\n")
			c.run("main moved since").back(h, m, 0, cuNotClean(bad, h))
		})
		cuBoth(t, "AC4 — not covered, main already in the branch: "+x.name, func(t *testing.T, f cpForge) {
			c := start(t, f)
			bad := x.topic(c)
			if _, err := cpGitErr(c.work, "merge-base", "--is-ancestor", "main", "HEAD"); err != nil {
				c.mergeMain()
			}
			h := c.push()
			c.run("main is in the branch").back(h, c.mainTip(), 0, cuNotClean(bad, h))
		})
	}
	cuBoth(t, "AC4 — not covered: a rewritten branch whose head is the root", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		h := orphan(c)
		c.push()
		c.run("main is not in the branch").back(h, c.mainTip(), 0, cuNotClean(h, h))
	})
	cuBoth(t, "AC4 — not covered, main already in the branch: a rewritten branch whose head is the root", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		h := root(c)
		c.git("push", "-q", "-f", "origin", h+":refs/heads/main")
		c.git("reset", "-q", "--hard", h)
		c.push()
		c.run("the root is main and the branch").back(h, h, 0, cuNotClean(h, h))
	})

	cuBoth(t, "AC4 — only a trusted marker on the Go's own commit covers", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.write("src/late.go", "late\n")
		h := c.commit("feat: late", "dev")
		c.push()
		m, other := c.mainTip(), strings.Repeat("0a", 20)
		given := cpComment{"Go ✅\n\n" + cuGo(c.a), true, "10:00:00"}
		for _, x := range []struct {
			name     string
			covered  bool
			comments []cpComment
		}{
			{"the Go on the head", true, []cpComment{{cuGo(h), true, "10:00:00"}}},
			{"CRLF", true, []cpComment{{"Go ✅\r\n\r\n" + cuGo(h) + "\r\n", true, "10:00:00"}}},
			{"a later Go on the head", true, []cpComment{given, {cuGo(h), true, "11:00:00"}}},
			{"an earlier Go on the head", false, []cpComment{{cuGo(h), true, "09:00:00"}, given}},
			{"a later Go on the head, untrusted", false, []cpComment{given, {cuGo(h), false, "11:00:00"}}},
			{"a later quote of a Go on the head", false, []cpComment{given, {"> " + cuGo(h), true, "11:00:00"}}},
			{"a later Go on the head, in a sentence", false, []cpComment{given, {"see " + cuGo(h) + " ok", true, "11:00:00"}}},
			{"held on the head", true, []cpComment{given, {"Release Go holds\n\n" + cuHolds(c.a, h), true, "11:00:00"}}},
			{"held on the head, in the same second as the Go", true, []cpComment{given, {cuHolds(c.a, h), true, "10:00:00"}}},
			{"held on the head, before the Go", false, []cpComment{{cuHolds(c.a, h), true, "09:59:59"}, given}},
			{"held on the head, untrusted", false, []cpComment{given, {cuHolds(c.a, h), false, "11:00:00"}}},
			{"held on the head for another Go", false, []cpComment{given, {cuHolds(other, h), true, "11:00:00"}}},
			{"held on the head, then for another Go", true, []cpComment{given, {cuHolds(c.a, h), true, "11:00:00"}, {cuHolds(other, other), true, "12:00:00"}}},
			{"held on the head, then on another commit", false, []cpComment{given, {cuHolds(c.a, h), true, "11:00:00"}, {cuHolds(c.a, other), true, "12:00:00"}}},
			{"held on another commit, then on the head", true, []cpComment{given, {cuHolds(c.a, other), true, "11:00:00"}, {cuHolds(c.a, h), true, "12:00:00"}}},
			{"held on the head, quoted", false, []cpComment{given, {"> " + cuHolds(c.a, h), true, "11:00:00"}}},
		} {
			c.comments = x.comments
			if r := c.run(x.name); x.covered {
				r.ready(h, m, 0)
			} else {
				r.back(h, m, 0, cuNotClean(h, h))
			}
		}
	})
	cuBoth(t, "AC4 — comments that cannot be read are exit 1", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.answers = func(r *cpRunner) { r.On(c.commentsCall(), forgetest.Answer{Err: "HTTP 500\n", RC: 1}) }
		r := c.run("up to date")
		r.stopped()
		r.at(c.a)
		c.mainWrites("src/a.go", "main\n")
		r = c.run("behind main")
		r.stopped()
		r.at(c.a)
	})
}

// --- Criterion 5 ----------------------------------------------------------------------------

// cuText is a file that two sides change without a conflict: its first line, its last one.
var (
	cuText    = "# Top\n\n" + strings.Repeat("a line that stays\n", 20) + "\nthe end\n"
	cuTopEdit = strings.Replace(cuText, "# Top\n", "# Top\n\n- an entry of main\n", 1)
	cuEndEdit = cuText + "- an entry of the topic\n"
)

func cuCombines(files string) string {
	return "merging main combines two versions of " + files + ": check where the entry lands"
}

func TestCrUpdateNeverCarriesACombinedChangelog(t *testing.T) {
	// changed is a topic approved with these files at cuEndEdit, that main has at cuText, then at
	// cuTopEdit: the merge has no conflict.
	changed := func(t *testing.T, f cpForge, files ...string) (*cuTopic, string) {
		t.Helper()
		put := func(c *cuTopic, text string) {
			for _, p := range files {
				c.write(p, text)
			}
		}
		c := cuNew(t, f)
		c.onMain(func() { put(c, cuText) })
		c.git("reset", "-q", "--hard", "main")
		put(c, cuEndEdit)
		c.a = c.commit("feat: the topic", "dev")
		c.push()
		c.approve(c.a, "11:00:00")
		m := c.onMain(func() { put(c, cuTopEdit) })
		if out, err := cpGitErr(c.work, "merge-tree", "--write-tree", c.a, m); err != nil {
			t.Fatalf("git has a conflict: %s", out)
		}
		return c, m
	}

	cuBoth(t, "AC5 — the changelog of #123 is not carried over", func(t *testing.T, f cpForge) {
		frozen := func(name string) string {
			return readFile(t, filepath.Join(kitRoot(t), "tests", "fixtures", "changelog-123", name+".md"))
		}
		c := cuNew(t, f)
		c.mainWrites("CHANGELOG.md", frozen("base"))
		c.git("reset", "-q", "--hard", "main")
		c.write("CHANGELOG.md", frozen("branch"))
		c.a = c.commit("feat: let an approved spec skip new automated tests", "dev")
		c.push()
		c.approve(c.a, "11:00:00")
		m := c.mainWrites("CHANGELOG.md", frozen("main"))
		if out, err := cpGitErr(c.work, "merge-tree", "--write-tree", c.a, m); err != nil {
			t.Fatalf("git has a conflict: %s", out)
		}
		c.run("#123").back(c.a, m, 0, cuCombines("CHANGELOG.md"))
	})
	for _, p := range []string{"docs/changes.md", "CHANGELOG", "a/b/History.rst", "changelog.txt"} {
		cuBoth(t, "AC5 — a combined "+p+" is not carried over", func(t *testing.T, f cpForge) {
			c, m := changed(t, f, p)
			c.run("both changed it").back(c.a, m, 0, cuCombines(p))
		})
	}
	t.Run("AC5 — several files are sorted by their bytes, each a printed path", func(t *testing.T) {
		t.Parallel()
		c, m := changed(t, cpForges[0], "docs/changes.md", "CHANGELOG.md", "aZ/CHANGELOG.md", "a\nb/CHANGELOG.md", "é/HISTORY", "src/both.txt")
		c.run("five of them").back(c.a, m, 0, cuCombines(`CHANGELOG.md, a\nb/CHANGELOG.md, aZ/CHANGELOG.md, docs/changes.md, é/HISTORY`))
	})
	t.Run("AC5 — a changelog the topic renamed and main changed is combined", func(t *testing.T) {
		t.Parallel()
		c := cuNew(t, cpForges[0])
		c.mainWrites("notes.md", cuText)
		c.git("reset", "-q", "--hard", "main")
		c.git("mv", "notes.md", "CHANGELOG.md")
		c.a = c.commit("feat: a changelog", "dev")
		c.push()
		c.approve(c.a, "11:00:00")
		m := c.mainWrites("notes.md", cuTopEdit)
		c.run("absent from main").back(c.a, m, 0, cuCombines("CHANGELOG.md"))
	})
	t.Run("AC5 — after a carried merge, the number of merges is given", func(t *testing.T) {
		t.Parallel()
		c := cuNew(t, cpForges[0])
		c.mainWrites("CHANGELOG.md", cuText)
		c.git("reset", "-q", "--hard", "main")
		c.write("CHANGELOG.md", cuEndEdit)
		c.a = c.commit("feat: the topic", "dev")
		c.approve(c.a, "11:00:00")
		c.mainWrites("src/a.go", "main\n")
		h := c.mergeMain()
		c.push()
		m := c.mainWrites("CHANGELOG.md", cuTopEdit)
		c.run("one merge, then the changelog").back(h, m, 1, cuCombines("CHANGELOG.md"))
	})

	pushed := func(t *testing.T, c *cuTopic, what, m string) {
		t.Helper()
		r := c.run(what)
		n := c.tip()
		c.isUpdate(n, c.a, m)
		r.ready(n, m, 1)
	}
	cuBoth(t, "AC5 — a changelog that only the topic changed is pushed", func(t *testing.T, f cpForge) {
		c := cuNew(t, f, func(c *cuTopic) { c.write("CHANGELOG.md", cuEndEdit) })
		pushed(t, c, "the topic only", c.mainWrites("src/a.go", "main\n"))
	})
	cuBoth(t, "AC5 — a changelog that only main changed is pushed", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.mainWrites("docs/changes.md", cuText)
		c.mergeMain()
		c.a = c.push()
		c.approve(c.a, "11:00:00")
		pushed(t, c, "main only", c.mainWrites("docs/changes.md", cuTopEdit))
	})
	t.Run("AC5 — both sides made the same change: pushed", func(t *testing.T) {
		t.Parallel()
		c := cuNew(t, cpForges[0], func(c *cuTopic) { c.write("CHANGELOG.md", cuTopEdit) })
		pushed(t, c, "the same text", c.mainWrites("CHANGELOG.md", cuTopEdit, "src/a.go", "main\n"))
	})
	t.Run("AC5 — a file under another name is no changelog: pushed", func(t *testing.T) {
		t.Parallel()
		c, m := changed(t, cpForges[0], "NEWS.md", "CHANGELOG.old.md", "MY_CHANGELOG.md", "CHANGELOG.md/notes", "docs/changelogs.md")
		pushed(t, c, "other names", m)
	})
}

// --- Criterion 6 ----------------------------------------------------------------------------

func cuTimes(n int, state string) []string {
	return strings.Split(strings.TrimSuffix(strings.Repeat(state+",", n), ","), ",")
}

func cuJoin(lists ...[]string) []string {
	var all []string
	for _, l := range lists {
		all = append(all, l...)
	}
	return all
}

func TestCrUpdateWaitsForTheChecksOfTheHead(t *testing.T) {
	over := []string{cuOver, cuOver}
	type row struct {
		name   string
		states []string // what each read finds
		pushed bool     // only after a push
		gitlab bool     // GitLab only
	}
	// each runs a row on a branch that is up to date, then on one that is behind main.
	each := func(t *testing.T, f cpForge, x row, check func(r cuResult, c *cuTopic, m string, k int)) {
		t.Helper()
		if x.gitlab && f.name != "GitLab" {
			return
		}
		c := cuNew(t, f)
		c.state = cuSeq(x.states...)
		if !x.pushed {
			check(c.run(x.name+", up to date"), c, c.mainTip(), 0)
		}
		m := c.mainWrites("src/a.go", "main\n")
		r := c.run(x.name + ", updated")
		c.isUpdate(c.tip(), c.a, m)
		check(r, c, m, 1)
	}
	cuBoth(t, "AC6 — it stops at two reads in a row that find every check over", func(t *testing.T, f cpForge) {
		for _, x := range []row{
			{name: "over at once", states: over},
			{name: "red checks do not change the exit code", states: []string{cuRed, cuRed}},
			{name: "red, then green", states: []string{cuRed, cuOver}},
			{name: "two that run", states: cuJoin(cuTimes(2, cuPending), over)},
			{name: "one more check appears", states: cuJoin([]string{cuOver, cuPending}, over)},
			{name: "an unreadable read between two", states: cuJoin([]string{cuOver, cuError}, over)},
			{name: "no check yet", states: cuJoin(cuTimes(3, cuNone), over)},
			{name: "over, then no check", states: cuJoin([]string{cuOver, cuNone}, over)},
			{name: "the former head, all green", states: cuJoin(cuTimes(4, cuFormer), []string{cuPending}, over), pushed: true},
			{name: "the former head between two", states: cuJoin([]string{cuOver, cuFormer}, over), pushed: true},
			{name: "the former head's pipeline, all green", states: cuJoin(cuTimes(4, cuPipeline), []string{cuPending}, over), pushed: true, gitlab: true},
			{name: "9 unreadable reads, twice", states: cuJoin(cuTimes(9, cuError), []string{cuPending}, cuTimes(9, cuNone), over)},
			{name: "58 minutes", states: cuJoin(cuTimes(116, cuPending), over)},
		} {
			each(t, f, x, func(r cuResult, c *cuTopic, m string, k int) {
				t.Helper()
				r.ready(c.tip(), m, k)
				r.readTimes(len(x.states))
			})
		}
	})
	cuBoth(t, "AC6 — 10 unreadable reads in a row are exit 1", func(t *testing.T, f cpForge) {
		for _, x := range []row{
			{name: "errors", states: cuTimes(10, cuError)},
			{name: "no check", states: cuTimes(10, cuNone)},
			{name: "the former head", states: cuTimes(10, cuFormer), pushed: true},
			{name: "all of them", states: cuJoin(cuTimes(4, cuFormer), cuTimes(3, cuNone), cuTimes(3, cuError)), pushed: true},
			{name: "after a readable one", states: cuJoin([]string{cuOver}, cuTimes(10, cuError))},
		} {
			states := x.states
			x.states = cuJoin(states, over) // one read more would be ready
			each(t, f, x, func(r cuResult, c *cuTopic, m string, k int) {
				t.Helper()
				r.stopped()
				r.readTimes(len(states))
			})
		}
	})
	cuBoth(t, "AC6 — 60 minutes on one commit are exit 1", func(t *testing.T, f cpForge) {
		each(t, f, row{name: "a check that never ends", states: []string{cuPending}}, func(r cuResult, c *cuTopic, m string, k int) {
			t.Helper()
			r.stopped()
			if r.waited < time.Hour || r.waited > time.Hour+time.Minute {
				t.Errorf("%s: it waited %s, want 60 minutes", r.what, r.waited)
			}
		})
	})
	cuBoth(t, "AC6 — the 60 minutes start again on a new commit", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.mainWrites("src/a.go", "main\n")
		c.state = cuSeq(cuJoin(cuTimes(90, cuPending), over)...)
		var last string
		c.sleep = func(push, read int) {
			if push == 1 && read == 10 {
				last = c.mainWrites("src/a.go", "main again\n")
			}
		}
		c.run("45 minutes, twice").ready(c.tip(), last, 2)
	})
}

// --- Criterion 7 ----------------------------------------------------------------------------

const cuThree = "main was already merged 3 times since the Go"

func TestCrUpdateFollowsMainThreeTimes(t *testing.T) {
	// moving is a topic behind main, whose main moves again at the first sleep after each of the
	// first n pushes: the heads of main.
	moving := func(t *testing.T, f cpForge, n int) (*cuTopic, *[]string) {
		c := cuNew(t, f)
		mains := &[]string{c.mainWrites("src/m.go", "0\n")}
		c.sleep = func(push, read int) {
			if push == len(*mains) && push <= n && read == 0 {
				*mains = append(*mains, c.mainWrites("src/m.go", fmt.Sprintln(push)))
			}
		}
		return c, mains
	}
	// chain checks the updates in origin, from the approved commit up.
	chain := func(c *cuTopic, mains []string) {
		c.t.Helper()
		commits := splitLines(cpGit(c.t, c.origin, "rev-list", "--first-parent", "--reverse", c.a+"..refs/heads/"+c.branch))
		if len(commits) != len(mains) {
			c.t.Errorf("%s: %d commits on the branch, want %d", c.f.name, len(commits), len(mains))
			return
		}
		was := c.a
		for i, n := range commits {
			c.isUpdate(n, was, mains[i])
			was = n
		}
	}
	cuBoth(t, "AC7 — main that moves during the wait is merged again", func(t *testing.T, f cpForge) {
		c, mains := moving(t, f, 2)
		r := c.run("it moves twice")
		r.ready(c.tip(), (*mains)[len(*mains)-1], 3)
		chain(c, *mains)
		if len(*mains) != 3 {
			t.Errorf("%s: main had %d heads, want 3", f.name, len(*mains))
		}
	})
	cuBoth(t, "AC7 — an up-to-date branch follows main too", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		var m string
		c.sleep = func(push, read int) {
			if push == 0 && read == 0 {
				m = c.mainWrites("src/m.go", "1\n")
			}
		}
		r := c.run("it moves once")
		n := c.tip()
		c.isUpdate(n, c.a, m)
		r.ready(n, m, 1)
	})
	cuBoth(t, "AC7 — a fourth update goes back", func(t *testing.T, f cpForge) {
		c, mains := moving(t, f, 3)
		r := c.run("it moves three times")
		if len(*mains) != 4 {
			t.Fatalf("%s: main had %d heads, want 4 (exit %d, stdout %q, stderr %q)", f.name, len(*mains), r.rc, r.out, r.err)
		}
		r.back(c.tip(), (*mains)[3], 3, cuThree)
		chain(c, (*mains)[:3])
	})
	cuBoth(t, "AC7 — three merges made before the run count", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		m := ""
		for i := range 3 {
			m = c.mainWrites("src/m.go", fmt.Sprintln(i))
			c.mergeMain()
		}
		h := c.push()
		c.run("main is in the branch").ready(h, m, 3)
		m = c.mainWrites("src/m.go", "4\n")
		r := c.run("main moved")
		r.back(h, m, 3, cuThree)
		r.readTimes(0)
	})
	cuBoth(t, "AC7 — a conflict in a later update keeps the first one", func(t *testing.T, f cpForge) {
		c := cuNew(t, f, func(c *cuTopic) { c.write("x", "topic\n") })
		m1, m2 := c.mainWrites("src/m.go", "1\n"), ""
		c.sleep = func(push, read int) {
			if push == 1 && read == 0 {
				m2 = c.mainWrites("x", "main\n")
			}
		}
		r := c.run("a conflict in the second one")
		n := c.tip()
		c.isUpdate(n, c.a, m1)
		r.back(n, m2, 1, cuConflict+"x")
	})
	cuBoth(t, "AC7 — a run killed during the wait, then another, push once", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		m := c.mainWrites("src/m.go", "1\n")
		c.state = cuSeq(cuPending)
		c.sleep = func(push, read int) {
			if read == 3 {
				panic(cuKill{})
			}
		}
		if r := c.run("killed"); !r.killed {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want a run that waits", f.name, r.rc, r.out, r.err)
		}
		n := c.tip()
		c.isUpdate(n, c.a, m)
		c.state, c.sleep = nil, nil
		c.run("again").ready(n, m, 1)
	})
}

// --- Criterion 8 ----------------------------------------------------------------------------

func TestCrUpdateExitsOneWhenItCannotTell(t *testing.T) {
	fails := func(which string, rc int) func(string, []string) (int, string, bool) {
		return func(verb string, _ []string) (int, string, bool) {
			return rc, "fatal: one line\nfatal: another one\n", verb == which
		}
	}
	for _, x := range []struct {
		name  string
		wreck func(c *cuTopic)
	}{
		{"the PR is closed", func(c *cuTopic) { c.cpTopic.state = "closed" }},
		{"the PR is merged", func(c *cuTopic) { c.cpTopic.state = "merged" }},
		{"the PR comes from a fork", func(c *cuTopic) { c.owner = "eve/r" }},
		{"the PR has another base than --base", func(c *cuTopic) {
			c.git("push", "-q", "origin", "main:refs/heads/next")
			c.option, c.base = "main", "next"
		}},
		{"the branch is another topic's", func(c *cuTopic) { c.branch = "factory/77-a"; c.push() }},
		{"the branch does not start with factory/<n>-", func(c *cuTopic) { c.branch = "x/factory/7-a"; c.push() }},
		{"the branch is missing on origin", func(c *cuTopic) {
			c.head = c.a
			cpGit(c.t, c.origin, "update-ref", "-d", "refs/heads/"+c.branch)
		}},
		{"main is missing on origin", func(c *cuTopic) { cpGit(c.t, c.origin, "update-ref", "-d", "refs/heads/main") }},
		{"the branch is not at the PR's head", func(c *cuTopic) { c.head = c.git("rev-parse", c.a+"^") }},
		{"a fetch fails", func(c *cuTopic) { c.git1 = fails("fetch", 128) }},
		{"git merge-tree is too old", func(c *cuTopic) { c.git1 = fails("merge-tree", 129) }},
		{"git merge-tree fails", func(c *cuTopic) { c.git1 = fails("merge-tree", 128) }},
		{"the clone has no git identity", func(c *cuTopic) {
			cpGit(c.t, c.clone, "config", "--unset", "user.name")
			cpGit(c.t, c.clone, "config", "--unset", "user.email")
			cpGit(c.t, c.clone, "config", "user.useConfigOnly", "true") // git does not make one up
		}},
		{"the push fails", func(c *cuTopic) {
			mustWrite(c.t, filepath.Join(c.origin, "hooks", "pre-receive"), "#!/bin/sh\necho 'no' >&2\necho 'really' >&2\nexit 1\n", 0o755)
		}},
	} {
		cuBoth(t, "AC8 — "+x.name+": exit 1, nothing pushed", func(t *testing.T, f cpForge) {
			c := cuNew(t, f)
			c.mainWrites("src/m.go", "1\n")
			x.wreck(c)
			r := c.run(x.name)
			r.cannot()
			r.at(r.before)
		})
	}
	cuBoth(t, "AC8 — git merge-tree fails on a merge of the branch: exit 1, never back", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.mainWrites("src/m.go", "1\n")
		c.mergeMain()
		h := c.push()
		c.git1 = fails("merge-tree", 129)
		r := c.run("main is in the branch")
		r.cannot()
		r.at(h)
	})
	cuBoth(t, "AC8 — the branch moved: the push is refused, exit 1, the other commit stays", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.mainWrites("src/m.go", "1\n")
		other := ""
		c.git1 = func(verb string, _ []string) (int, string, bool) {
			if verb == "push" && other == "" {
				c.write("src/other.go", "other\n")
				other = c.commit("feat: pushed meanwhile", "dev")
				c.push()
			}
			return 0, "", false
		}
		r := c.run("a push meanwhile")
		r.cannot()
		if r.at(other); other == "" {
			t.Errorf("%s: no push was tried", f.name)
		}
	})
	cuBoth(t, "AC8 — the second push fails: exit 1, the first commit stays", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		m := c.mainWrites("src/m.go", "1\n")
		c.sleep = func(push, read int) {
			if push == 1 && read == 0 {
				c.mainWrites("src/m.go", "2\n")
				mustWrite(t, filepath.Join(c.origin, "hooks", "pre-receive"), "#!/bin/sh\nexit 1\n", 0o755)
			}
		}
		r := c.run("the second push")
		r.cannot()
		c.isUpdate(c.tip(), c.a, m)
	})
}

// --- Criterion 9 ----------------------------------------------------------------------------

func TestCrUpdateWithoutARecordedGo(t *testing.T) {
	const noGo = "no release Go names a commit"
	cuBoth(t, "AC9 — no recorded Go, main in the branch: ready", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		for name, comments := range map[string][]cpComment{"no comment": nil, "a Go in words": {{"Go ✅", true, "10:00:00"}}, "an untrusted one": {{cuGo(c.a), false, "10:00:00"}}} {
			c.comments = comments
			r := c.run(name)
			r.ready(c.a, c.mainTip(), 0)
			r.readTimes(2)
		}
	})
	cuBoth(t, "AC9 — no recorded Go, main not in the branch: back", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		m := c.mainWrites("src/m.go", "1\n")
		for name, comments := range map[string][]cpComment{"no comment": nil, "a Go in words": {{"Go ✅", true, "10:00:00"}}, "an untrusted one": {{cuGo(c.a), false, "10:00:00"}}} {
			c.comments = comments
			c.run(name).back(c.a, m, 0, noGo)
		}
	})
	cuBoth(t, "AC9 — no recorded Go, main moves during the wait: back", func(t *testing.T, f cpForge) {
		c := cuNew(t, f)
		c.comments = nil
		m := ""
		c.sleep = func(push, read int) {
			if m == "" {
				m = c.mainWrites("src/m.go", "1\n")
			}
		}
		c.run("it moves once").back(c.a, m, 0, noGo)
	})
}
