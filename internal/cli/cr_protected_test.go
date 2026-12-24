package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// planned_protected_changes (#116), the forge helper's side: the verb cr-protected (criteria 3, 5,
// 7 and 8). Its lane rules (criterion 6) run next to the guard's own script, in internal/guard;
// the option and the instructions are in internal/render.
//
// gh and glab are the fake; git is the real one, in repos each test creates: a bare origin, a work
// repo that pushes to it, and the clone --clone names, made before the topic's branch exists.

const (
	cpHead   = "forge: cr-protected: "
	cpBranch = "factory/7-a"
	cpSpec   = "specs/7-a.md"
	cpCopied = ".github/workflows/a.yml"
	cpSource = "templates/a.yml"
	cpOwners = ".github/CODEOWNERS"
	cpFence  = "```"
)

// cpEnv is git's environment: a fixed identity, and nothing of the machine's configuration.
func cpEnv() []string {
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			env = append(env, v)
		}
	}
	return append(env, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
}

// cpRunner is the verb's Runner: git runs for real, gh and glab are the fake's.
type cpRunner struct {
	*forgetest.Fake
	git     []string          // every git call, its arguments joined with spaces
	noGit   bool              // git is not installed
	onForge func(line string) // called before each gh or glab call
}

func (r *cpRunner) Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if argv[0] != "git" {
		if r.onForge != nil {
			r.onForge(forgetest.Line(argv))
		}
		return r.Fake.Run(argv, stdin, stdout, stderr)
	}
	if r.noGit {
		return 0, exec.ErrNotFound
	}
	r.git = append(r.git, strings.Join(argv[1:], " "))
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = cpEnv()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode(), nil
	}
	return 0, err
}

// cpForge is one forge as these tests see it: guard is the name of the guard's check.
type cpForge struct{ name, config, repo, guard string }

var cpForges = []cpForge{
	{"GitHub", forgetest.GitHubJSON, "o/r", "guard"},
	{"GitLab", forgetest.GitLabJSON, "grp/sub/proj", "factory-guard"},
}

// cpCheck is one check: its state is pass, fail, cancel, skip or pending, or the forge's own word.
type cpCheck struct{ name, workflow, state string }

type cpComment struct {
	body    string
	trusted bool
	at      string // the time of 2026-12-20
}

// cpTopic is topic #7, on PR #3: its repos, and what the forge says.
type cpTopic struct {
	t                          *testing.T
	f                          cpForge
	origin, work, clone        string
	number                     string
	branch, base, state, owner string // owner: the repo the PR comes from ("": this one)
	head                       string // the PR's head ("": the branch's tip in origin)
	pipeline                   string // GitLab: the commit of head_pipeline ("": the head)
	comments                   []cpComment
	checks                     []cpCheck
	answers                    func(r *cpRunner) // the last word on the forge's answers
	noGit                      bool
	lastGit, lastForge         []string
}

func cpGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := cpGitErr(dir, args...)
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(out)
}

func cpGitErr(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "core.fileMode=true"}, args...)...)
	cmd.Dir, cmd.Env = dir, cpEnv()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const cpProfile = "paths:\n  specs: specs/\n  tests: tests/\n  protected: [.github/, .factory/]\n"

// cpNew is a topic whose main holds a profile and a few files; main edits it before the clone.
func cpNew(t *testing.T, f cpForge, main ...func(c *cpTopic)) *cpTopic {
	t.Helper()
	root := t.TempDir()
	c := &cpTopic{t: t, f: f, origin: filepath.Join(root, "origin.git"), work: filepath.Join(root, "work"), clone: filepath.Join(root, "clone"),
		number: "7", branch: cpBranch, base: "main", state: "open", checks: []cpCheck{{f.guard, "factory-guard", "fail"}, {"tests", "ci", "pass"}}}
	cpGit(t, root, "init", "-q", "--bare", "-b", "main", c.origin)
	cpGit(t, root, "init", "-q", "-b", "main", c.work)
	c.git("remote", "add", "origin", c.origin)
	c.write(".factory/project.yaml", cpProfile)
	c.write(".github/workflows/ci.yml", "ci\n")
	c.write("src/a.go", "a\n")
	c.commit("start", "")
	c.git("push", "-q", "origin", "main")
	cpGit(t, root, "clone", "-q", c.origin, c.clone)
	// What main gets next is not in the clone: the verb has to fetch it.
	for _, m := range main {
		m(c)
	}
	c.commit("main moves", "")
	c.git("push", "-q", "origin", "main")
	c.git("checkout", "-q", "-b", c.branch)
	return c
}

func (c *cpTopic) git(args ...string) string { c.t.Helper(); return cpGit(c.t, c.work, args...) }

func (c *cpTopic) write(path, text string) {
	c.t.Helper()
	mustWrite(c.t, filepath.Join(c.work, path), text, 0o644)
}

func (c *cpTopic) chmod(path string, mode os.FileMode) {
	c.t.Helper()
	must(c.t, os.Chmod(filepath.Join(c.work, path), mode))
}

func (c *cpTopic) link(path, to string) {
	c.t.Helper()
	p := filepath.Join(c.work, path)
	must(c.t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(c.t, os.RemoveAll(p))
	must(c.t, os.Symlink(to, p))
}

// submodule makes path a submodule entry of the index, committed next.
func (c *cpTopic) submodule(path string) {
	c.t.Helper()
	must(c.t, os.MkdirAll(filepath.Join(c.work, path), 0o755)) // an empty folder, or the next add -A drops the entry
	c.git("update-index", "--add", "--cacheinfo", "160000,"+c.git("rev-parse", "HEAD")+","+path)
	c.git("commit", "-q", "-m", "a submodule")
}

// commit commits everything, with a Factory-Role trailer when role is set: the commit.
func (c *cpTopic) commit(subject, role string) string {
	c.t.Helper()
	c.git("add", "-A")
	args := []string{"commit", "-q", "--allow-empty", "-m", subject}
	if role != "" {
		args = append(args, "-m", "Refs #7", "-m", "Factory-Role: "+role)
	}
	c.git(args...)
	return c.git("rev-parse", "HEAD")
}

// push pushes the topic's branch: its tip.
func (c *cpTopic) push() string {
	c.t.Helper()
	c.git("push", "-q", "-f", "origin", "HEAD:refs/heads/"+c.branch)
	return c.git("rev-parse", "HEAD")
}

// cpText is a spec whose "Protected files" section holds these lines (nil: no section), and the
// line of the file its first line is on.
func cpText(section []string) (string, int) {
	head := "# Spec #7: a\n\n## Existing checks changed\n\nNone.\n\n"
	tail := "\n## Technical impact\n\n- `src/a.go` is a copy of nothing\n"
	if section == nil {
		return head + tail, 0
	}
	return head + "## Protected files\n\n" + strings.Join(section, "\n") + "\n" + tail, strings.Count(head, "\n") + 3
}

// declare commits the spec with that section, as the spec bot does: its blob, and the line of the
// spec file the section's first line is on.
func (c *cpTopic) declare(section ...string) (blob string, line int) {
	c.t.Helper()
	text, line := cpText(section)
	c.write(cpSpec, text)
	c.commit("docs: add spec for #7", "spec")
	return c.git("rev-parse", "HEAD:"+cpSpec), line
}

var cpDefault = []string{"- `" + cpCopied + "` is a copy of `" + cpSource + "`", "- `" + cpOwners + "` has exactly this content:", cpFence, "* @owner", "/docs/ @writer", cpFence}

const cpOwnersText = "* @owner\n/docs/ @writer\n"

func cpMark(blob string) string { return "<!-- factory:protected-go blob=" + blob + " -->" }

// comment adds a comment on the issue.
func (c *cpTopic) comment(body string, trusted bool, at string) {
	c.comments = append(c.comments, cpComment{body, trusted, at})
}

// goOn is the owner's Go on that blob, as the gatekeeper relays it.
func (c *cpTopic) goOn(blob string) {
	c.comment("### 🛡️ gatekeeper — Decision relayed\nHuman decision: Go ✅, starting tests\n\n"+cpMark(blob), true, "10:00:00")
}

// pushFiles writes the default declaration's two files, as the owner pushes them: the commit.
func (c *cpTopic) pushFiles() string {
	c.t.Helper()
	c.write(cpCopied, readFile(c.t, filepath.Join(c.work, cpSource)))
	c.write(cpOwners, cpOwnersText)
	return c.commit("chore: push the planned protected files of #7", "")
}

// cpReady is a topic whose spec declares the two default files, with the owner's Go and dev's code
// (the source) pushed; planned, also with the owner's commit, p.
func cpReady(t *testing.T, f cpForge, planned bool) (c *cpTopic, p string) {
	t.Helper()
	c = cpNew(t, f)
	blob, _ := c.declare(cpDefault...)
	c.write(cpSource, "on: push\n")
	c.commit("feat: add the source", "dev")
	c.goOn(blob)
	if planned {
		p = c.pushFiles()
	}
	c.push()
	return c, p
}

func cpJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

const cpStale = "0123456789012345678901234567890123456789"

// pull is the forge's answer for the PR whose head is the commit head.
func (c *cpTopic) pull(head, pipeline string) string {
	if c.f.name == "GitHub" {
		state, merged := c.state, false
		if state == "merged" {
			state, merged = "closed", true
		}
		own := obj{"full_name": c.f.repo, "fork": false, "name": "r", "owner": obj{"login": "o"}}
		from := any(own)
		switch c.owner {
		case "":
		case "deleted":
			from = nil
		default:
			from = obj{"full_name": c.owner, "fork": true, "name": "r", "owner": obj{"login": strings.Split(c.owner, "/")[0]}}
		}
		// The API's base.sha is the base branch when the PR was last pushed, not its tip.
		return cpJSON(obj{"number": 3, "state": state, "merged": merged, "draft": true, "title": "T", "body": "Closes #7", "commits": 3,
			"user": obj{"login": "alice"}, "author_association": "OWNER", "html_url": "https://x/3",
			"head": obj{"ref": c.branch, "sha": head, "label": "o:" + c.branch, "repo": from},
			"base": obj{"ref": c.base, "sha": cpStale, "label": "o:" + c.base, "repo": own}})
	}
	state := map[string]string{"open": "opened"}[c.state]
	if state == "" {
		state = c.state
	}
	source := 1
	if c.owner != "" {
		source = 2
	}
	mr := obj{"iid": 3, "id": 1003, "project_id": 1, "source_project_id": source, "target_project_id": 1, "state": state, "draft": true, "title": "T",
		"description": "Closes #7", "source_branch": c.branch, "target_branch": c.base, "sha": head, "web_url": "https://w/3",
		"labels": []any{}, "author": obj{"id": 11, "username": "alice", "name": "Alice"},
		"diff_refs": obj{"base_sha": cpStale, "head_sha": head, "start_sha": cpStale}, "head_pipeline": nil}
	if pipeline != "" {
		mr["head_pipeline"] = obj{"id": 500, "iid": 9, "sha": pipeline, "ref": c.branch, "status": "failed", "source": "push"}
	}
	return cpJSON(mr)
}

func (c *cpTopic) pullCall() string {
	if c.f.name == "GitHub" {
		return "gh api repos/o/r/pulls/3"
	}
	return gl(P + "/merge_requests/3")
}

func (c *cpTopic) checksCall() string {
	if c.f.name == "GitHub" {
		return "gh pr checks 3 -R o/r --json name,workflow,bucket"
	}
	return gl(P+"/pipelines/500/jobs") + "?*"
}

// checksAnswer is the forge's answer for these checks.
func (c *cpTopic) checksAnswer(checks []cpCheck) forgetest.Answer {
	list, rc := []any{}, 0
	for _, k := range checks {
		if c.f.name == "GitLab" {
			word := map[string]string{"pass": "success", "fail": "failed", "cancel": "canceled", "skip": "skipped", "pending": "running"}[k.state]
			if word == "" {
				word = k.state
			}
			list = append(list, obj{"id": 1, "name": k.name, "stage": k.workflow, "status": word, "allow_failure": false, "duration": 3, "web_url": "https://w/j"})
			continue
		}
		word := map[string]string{"skip": "skipping"}[k.state]
		if word == "" {
			word = k.state
		}
		// gh exits 1 when a check failed, and 8 when one is pending.
		if word == "fail" || word == "cancel" {
			rc = 1
		} else if word == "pending" && rc == 0 {
			rc = 8
		}
		list = append(list, obj{"name": k.name, "workflow": k.workflow, "bucket": word})
	}
	return forgetest.Answer{Out: cpJSON(list), RC: rc}
}

func (c *cpTopic) commentsCall() string {
	if c.f.name == "GitHub" {
		return "gh api --paginate repos/o/r/issues/7/comments"
	}
	return gl(P+"/issues/7/notes") + "?*"
}

func (c *cpTopic) commentsAnswer(comments []cpComment) forgetest.Answer {
	list := []any{}
	for i, m := range comments {
		at := "2026-12-20T" + m.at + "Z"
		if c.f.name == "GitHub" {
			login, assoc := "alice", "OWNER"
			if !m.trusted {
				login, assoc = "eve", "CONTRIBUTOR"
			}
			list = append(list, obj{"id": 100 + i, "user": obj{"login": login}, "author_association": assoc, "created_at": at, "updated_at": at,
				"html_url": fmt.Sprintf("https://x/%d", 100+i), "body": m.body})
			continue
		}
		author := obj{"id": 11, "username": "alice", "name": "Alice"}
		if !m.trusted {
			author = obj{"id": 12, "username": "eve", "name": "Eve"}
		}
		list = append(list, obj{"id": 100 + i, "type": nil, "system": false, "author": author, "created_at": at, "updated_at": at, "body": m.body})
	}
	return forgetest.Answer{Out: cpJSON(list)}
}

// cpResult is one run of the verb.
type cpResult struct {
	t        *testing.T
	what     string
	rc       int
	out, err string
}

// cpFacts is what a run must leave as it was: origin's refs, and the clone's own branches, HEAD
// and files.
func (c *cpTopic) facts() string {
	refs, err := cpGitErr(c.origin, "for-each-ref")
	own, err2 := cpGitErr(c.clone, "for-each-ref", "refs/heads")
	head, err3 := cpGitErr(c.clone, "rev-parse", "--symbolic-full-name", "HEAD")
	files, err4 := cpGitErr(c.clone, "status", "--porcelain")
	return fmt.Sprint(refs, err, own, err2, head, err3, files, err4)
}

var (
	cpReads   = regexp.MustCompile(`^(gh api |gh pr (view|checks) |gh issue view |glab api )`)
	cpWrites  = regexp.MustCompile(` (-X|-f|-F|--method|--field|--raw-field|--input)( |=|$)`)
	cpGitVerb = regexp.MustCompile(`^(?:(?:-C|-c|--git-dir|--work-tree) \S+ |--\S+ )*(\S+)`)
)

// run runs the verb with these options after --clone, and checks that it only read.
func (c *cpTopic) run(what string, more ...string) cpResult {
	c.t.Helper()
	env := forgetest.NewEnv(c.t, c.f.config)
	r := &cpRunner{Fake: env.Fake, noGit: c.noGit}
	env.Run = r
	head := c.head
	if head == "" {
		head = cpGit(c.t, c.origin, "rev-parse", "refs/heads/"+c.branch)
	}
	pipeline := c.pipeline
	if pipeline == "" {
		pipeline = head
	}
	r.On(c.pullCall(), forgetest.Answer{Out: c.pull(head, pipeline)}).On(c.commentsCall(), c.commentsAnswer(c.comments)).
		On(c.checksCall(), c.checksAnswer(c.checks)).
		On(gl(P+"/pipelines/500/bridges")+"?*", forgetest.Answer{Out: "[]"}).
		On(gl(P+"/members/all")+"?*", forgetest.Answer{Out: `[{"id": 11, "access_level": 50}, {"id": 12, "access_level": 20}]`}).
		On("gh api repos/o/r/issues/7", forgetest.Answer{Out: cpJSON(obj{"number": 7, "body": "The idea", "author_association": "OWNER"})})
	if c.answers != nil {
		c.answers(r)
	}
	before := c.facts()
	rc := run(env, append([]string{"cr-protected", "-R", c.f.repo, "3", "--issue", c.number, "--clone", c.clone}, more...)...)
	what = c.f.name + ": " + what
	if after := c.facts(); after != before {
		c.t.Errorf("%s: the run changed origin, or the clone's branches or files:\n%s\nwas:\n%s", what, after, before)
	}
	c.lastForge, c.lastGit = env.Fake.Lines(), r.git
	for _, l := range c.lastForge {
		if !cpReads.MatchString(l) || cpWrites.MatchString(l) {
			c.t.Errorf("%s: a call that is not a read: %q", what, l)
		}
	}
	for _, l := range r.git {
		if m := cpGitVerb.FindStringSubmatch(l); m != nil && (m[1] == "push" || m[1] == "commit") {
			c.t.Errorf("%s: git %s", what, l)
		}
	}
	return cpResult{c.t, what, rc, env.Out.String(), env.ErrBuf.String()}
}

// prints says the run exits 0 with exactly these lines.
func (r cpResult) prints(lines ...string) {
	r.t.Helper()
	if want := strings.Join(lines, "\n") + "\n"; r.rc != 0 || r.out != want {
		r.t.Errorf("%s: exit %d, stderr %q, stdout:\n%s\nwant exit 0 and:\n%s", r.what, r.rc, r.err, r.out, want)
	}
}

// refused says the run exits 5 with nothing on stdout and exactly these reasons on stderr, in any
// order.
func (r cpResult) refused(reasons ...string) {
	r.t.Helper()
	want := []string{}
	for _, x := range reasons {
		want = append(want, cpHead+"refused: "+x)
	}
	got := splitLines(r.err)
	sort.Strings(want)
	sort.Strings(got)
	if r.rc != 5 || r.out != "" || !strings.HasSuffix(r.err, "\n") || strings.Join(got, "\n") != strings.Join(want, "\n") {
		r.t.Errorf("%s: exit %d, stdout %q, stderr:\n%s\nwant exit 5, nothing on stdout, and on stderr:\n%s", r.what, r.rc, r.out, r.err, strings.Join(want, "\n"))
	}
}

// failed says the run exits 1 with nothing on stdout and the verb's message on stderr.
func (r cpResult) failed() {
	r.t.Helper()
	if r.rc != 1 || r.out != "" || !regexp.MustCompile(`(?m)^`+cpHead+`\S`).MatchString(r.err) || strings.Contains(r.err, "refused:") {
		r.t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 1, nothing on stdout and a line %q", r.what, r.rc, r.out, r.err, cpHead+"<what>")
	}
}

// first is the first line of a run that exits 0.
func (r cpResult) first() string {
	r.t.Helper()
	if r.rc != 0 {
		r.t.Fatalf("%s: exit %d, stdout %q, stderr %q, want exit 0", r.what, r.rc, r.out, r.err)
	}
	return splitLines(r.out)[0]
}

func c7(sha string) string { return sha[:7] }

// --- Criterion 3 ----------------------------------------------------------------------------

func TestCrProtectedReadsTheDeclaration(t *testing.T) {
	for _, f := range cpForges {
		t.Run("AC3 — "+f.name+": the entries in the spec's order, or none", func(t *testing.T) {
			t.Parallel()
			c := cpNew(t, f)
			blob, _ := c.declare(cpDefault...)
			c.push()
			// The source is not there yet, no Go was given and no check is read: --declared only reads.
			c.run("two entries", "--declared").prints("declared "+blob, "- `"+cpCopied+"`: copy of `"+cpSource+"`", "- `"+cpOwners+"`: the content written in the spec (2 lines)")

			blob, _ = c.declare(cpFence, "x", cpFence)
			c.push()
			blob, _ = c.declare("- `.github/b` has exactly this content:", cpFence, "one", cpFence, "", "", "- `.github/a` is a copy of `src/a.go`")
			c.push()
			c.run("the other order, a blank line between the entries, a content of one line", "--declared").
				prints("declared "+blob, "- `.github/b`: the content written in the spec (1 lines)", "- `.github/a`: copy of `src/a.go`")

			for name, section := range map[string][]string{"None": {"None"}, "no section": nil} {
				c.declare(section...)
				c.write(".github/other.yml", name)
				c.commit("a commit the guard refuses", "dev")
				c.push()
				c.run(name, "--declared").prints("none")
				c.run(name + ", without --declared").prints("none")
			}
		})

		t.Run("AC3 — "+f.name+": only an open PR of this repo on a factory/<n>- branch", func(t *testing.T) {
			t.Parallel()
			const reason = "not an open PR of this repo on a factory/7- branch"
			c := cpNew(t, f)
			c.declare(cpDefault...)
			c.push()
			c.git("push", "-q", "origin", "HEAD:refs/heads/factory/77-a", "HEAD:refs/heads/factory/7", "HEAD:refs/heads/fix/7-a", "HEAD:refs/heads/x/factory/7-a")
			for _, mode := range [][]string{nil, {"--declared"}} {
				c.state, c.owner, c.branch = "closed", "", cpBranch
				c.run("closed", mode...).refused(reason)
				c.state = "merged"
				c.run("merged", mode...).refused(reason)
				c.state, c.owner = "open", "eve/r"
				c.run("a fork", mode...).refused(reason)
				if f.name == "GitHub" {
					c.owner = "deleted"
					c.run("a fork that was deleted", mode...).refused(reason)
				}
				c.owner = ""
				for _, b := range []string{"factory/77-a", "factory/7", "fix/7-a", "x/factory/7-a"} {
					c.branch = b
					c.run("the branch "+b, mode...).refused(reason)
				}
				c.branch, c.number = cpBranch, "8"
				c.run("the PR of another topic", mode...).refused("not an open PR of this repo on a factory/8- branch")
				c.number = "7"
			}
		})

		t.Run("AC3 — "+f.name+": what cannot be read is exit 1, in both modes", func(t *testing.T) {
			t.Parallel()
			c := cpNew(t, f)
			blob, _ := c.declare(cpDefault...)
			c.goOn(blob)
			tip := c.push()
			for _, mode := range [][]string{nil, {"--declared"}} {
				for name, a := range map[string]forgetest.Answer{"the call fails": {Err: "HTTP 500\n", RC: 1}, "no JSON": {Out: "<html>"}, "no answer": {}, "a list": {Out: "[]"}, "an empty object": {Out: "{}"}} {
					c.answers = func(r *cpRunner) { r.On(c.pullCall(), a) }
					c.run("the PR: "+name, mode...).failed()
				}
				c.answers = func(r *cpRunner) { r.Missing = []string{"gh", "glab"} }
				c.run("gh or glab is not installed", mode...).failed()
				c.answers = nil
				c.noGit = true
				c.run("git is not installed", mode...).failed()
				c.noGit = false
				c.head = strings.Repeat("ab", 20)
				c.run("a head that is not in the repo", mode...).failed()
				c.head = ""
				for name, dir := range map[string]string{"a clone that does not exist": c.work + "-none", "a clone that is no git repo": t.TempDir()} {
					was := c.clone
					c.clone = dir
					c.run(name, mode...).failed()
					c.clone = was
				}
				c.head, c.branch = tip, "factory/7-gone"
				c.run("a branch that is gone", mode...).failed()
				c.head, c.branch, c.base = "", cpBranch, "gone"
				c.run("a base branch that is gone", mode...).failed()
				c.base = "main"
			}
			c.answers = func(r *cpRunner) { r.On(c.commentsCall(), forgetest.Answer{Err: "HTTP 500\n", RC: 1}) }
			c.run("the comments").failed()
		})
	}

	gh := cpForges[0]
	// Each problem, alone: the section, and the reasons (%d is the line of the spec file).
	t.Run("AC3 — a section that cannot be read names its line", func(t *testing.T) {
		t.Parallel()
		c := cpNew(t, gh)
		entry, open := "- `.github/a` is a copy of `src/a.go`", "- `.github/b` has exactly this content:"
		for _, x := range []struct {
			name     string
			from, to int // the lines of the section that may be named, from 0
			section  []string
		}{
			{"two sections", 2, 2, []string{entry, "", "## Protected files", "", "None"}},
			{"two sections, another one between", 5, 5, []string{entry, "", "## Risks", "x", "", "## Protected files", "", entry}},
			{"None, then an entry", 1, 1, []string{"None", entry}},
			{"an entry, then None", 2, 2, []string{entry, "", "None"}},
			{"a sentence", 0, 0, []string{"This topic changes `.github/a`."}},
			{"a sentence after an entry", 2, 2, []string{entry, "", "It is needed."}},
			{"None with a full stop", 0, 0, []string{"None."}},
			{"an entry with more text", 0, 0, []string{entry + ", as it is"}},
			{"an entry with no backticks", 0, 0, []string{"- .github/a is a copy of src/a.go"}},
			{"an indented entry", 0, 0, []string{"  " + entry}},
			{"another bullet", 0, 0, []string{"* `.github/a` is a copy of `src/a.go`"}},
			{"a fence with no entry", 0, 2, []string{cpFence, "x", cpFence}},
			{"an entry with no content after it", 0, 1, []string{open, entry}},
			{"a fence that is not one", 0, 1, []string{open, "```text", "x", "```"}},
			{"an empty content", 0, 2, []string{open, cpFence, cpFence}},
			{"a carriage return in an entry", 0, 0, []string{entry + "\r"}},
			{"a carriage return in a content", 2, 2, []string{open, cpFence, "x\r", cpFence}},
		} {
			_, at := c.declare(x.section...)
			c.push()
			c.cannotRead(x.name, at+x.from, at+x.to)
		}
		// Unclosed: the content runs to the end of the file, past the next title.
		for name, section := range map[string][]string{"an unclosed content": {open, cpFence, "x"}, "a longer closing fence": {open, cpFence, "x", "````"},
			"a shorter closing fence": {open, "````", "x", cpFence}} {
			text, at := cpText(section)
			c.declare(section...)
			c.push()
			c.cannotRead(name, at, strings.Count(text, "\n")+1)
		}
	})

	t.Run("AC3 — the section and the contents end at their own fences", func(t *testing.T) {
		t.Parallel()
		c := cpNew(t, gh)
		blob, _ := c.declare("- `.github/a` has exactly this content:", "````", "## Technical impact", "", cpFence, "- `x` is a copy of `y`", cpFence, "## Protected files", "````",
			"- `.github/b` is a copy of `src/a.go`")
		c.push()
		c.run("titles and shorter fences in a content", "--declared").
			prints("declared "+blob, "- `.github/a`: the content written in the spec (6 lines)", "- `.github/b`: copy of `src/a.go`")
		// A title in a fence elsewhere in the spec opens no section.
		text, _ := cpText([]string{"- `.github/b` is a copy of `src/a.go`"})
		c.write(cpSpec, strings.Replace(text, "## Existing checks changed\n", "## Example\n\n````\n## Protected files\n\n- `x` has exactly this content:\n```\n````\n\n## Existing checks changed\n", 1))
		c.commit("an example", "spec")
		blob = c.git("rev-parse", "HEAD:"+cpSpec)
		c.push()
		c.run("a title in a fence elsewhere", "--declared").prints("declared "+blob, "- `.github/b`: copy of `src/a.go`")
	})

	t.Run("AC3 — a path or a source that is not a plain file path is refused", func(t *testing.T) {
		t.Parallel()
		// Every bad path starts with a protected item, so that only its form is wrong.
		c := cpNew(t, gh, func(c *cpTopic) {
			c.write(".factory/project.yaml", strings.Replace(cpProfile, "[.github/, ", `[.github/, "/", "-p/", `, 1))
		})
		bad := []string{"/.github/a", "/", ".github/", ".github//a", ".github/./a", ".github/../src/a.go", ".github/..", ".github/.git/hooks/a", ".github/.GIT", ".github/.Git/a", "-p/a",
			".github/a b", ".github/*.yml", ".github/a?", ".github/[a]", ".github/a'b", `.github/a"b`, ".github/a$b", ".github/a;b", `.github/a\b`, ".github/a:b", ".github/a~", ".github/é", ".github/a,b"}
		for _, p := range bad {
			c.declare("- `" + p + "` is a copy of `src/a.go`")
			c.push()
			c.run("the path "+p, "--declared").refused(p + ": not a plain file path")
			c.declare("- `.github/a` is a copy of `" + p + "`")
			c.push()
			c.run("the source "+p, "--declared").refused(p + ": not a plain file path")
		}
		c.declare("- `.github/a` is a copy of ``")
		c.push()
		c.run("an empty source", "--declared").refused(": not a plain file path")
		c.declare("- `` is a copy of `src/a.go`")
		c.push()
		if r := c.run("an empty path", "--declared"); r.rc != 5 || r.out != "" || !strings.Contains("\n"+r.err, "\n"+cpHead+"refused: : not a plain file path\n") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want `: not a plain file path`", r.what, r.rc, r.out, r.err)
		}
		c.declare("- `.github/a b` has exactly this content:", cpFence, "x", cpFence)
		c.push()
		c.run("the path of a content", "--declared").refused(".github/a b: not a plain file path")

		blob, _ := c.declare("- `.github/A-z_0.9/@x/a+b..c` is a copy of `src/.gitignore/...`")
		c.push()
		c.run("every character allowed", "--declared").prints("declared "+blob, "- `.github/A-z_0.9/@x/a+b..c`: copy of `src/.gitignore/...`")
	})

	const ownerOnly = ": the owner changes this file, no spec may declare it"
	for _, p := range []string{".factory/policy.yaml", ".factory/project.yaml"} {
		t.Run("AC3 — a declared "+p+" is refused", func(t *testing.T) {
			t.Parallel()
			c := cpNew(t, gh)
			c.declare("- `" + p + "` is a copy of `src/a.go`")
			c.push()
			c.run("a copy", "--declared").refused(p + ownerOnly)
			c.run("a copy, without --declared").refused(p + ownerOnly)
			c.declare("- `"+p+"` has exactly this content:", cpFence, "x: 1", cpFence)
			c.push()
			c.run("a content", "--declared").refused(p + ownerOnly)
			blob, _ := c.declare("- `.github/a` is a copy of `" + p + "`")
			c.push()
			c.run("as a source", "--declared").prints("declared "+blob, "- `.github/a`: copy of `"+p+"`")
		})
	}

	t.Run("AC3 — a path that is not protected, or declared twice, is refused", func(t *testing.T) {
		t.Parallel()
		c := cpNew(t, gh)
		copyOf := func(p, s string) string { return "- `" + p + "` is a copy of `" + s + "`" }
		for _, x := range []struct {
			name    string
			section []string
			want    []string
		}{
			{"code", []string{copyOf("src/b.go", "src/a.go")}, []string{"src/b.go: not a protected path"}},
			{"a name that only looks protected", []string{copyOf(".githubx/a", "src/a.go")}, []string{".githubx/a: not a protected path"}},
			{"a protected folder further down", []string{copyOf("x/.github/a", "src/a.go")}, []string{"x/.github/a: not a protected path"}},
			{"twice, in the two forms", []string{copyOf(".github/a", "src/a.go"), "- `.github/a` has exactly this content:", cpFence, "x", cpFence}, []string{".github/a: declared twice"}},
			{"twice, the same", []string{copyOf(".github/a", "src/a.go"), copyOf(".github/a", "src/a.go")}, []string{".github/a: declared twice"}},
			{"a chain", []string{copyOf(".github/a", ".github/b"), copyOf(".github/b", "src/a.go")}, []string{".github/b: a source cannot be a declared file"}},
			{"a chain, the other way", []string{copyOf(".github/b", "src/a.go"), copyOf(".github/a", ".github/b")}, []string{".github/b: a source cannot be a declared file"}},
			{"a file that is its own source", []string{copyOf(".github/a", ".github/a")}, []string{".github/a: a source cannot be a declared file"}},
			{"one line per problem", []string{copyOf("src/b.go", "src/a.go"), copyOf(".factory/policy.yaml", "src/a.go"), copyOf(".github/a", "src/x y"), copyOf(".github/ok", "src/a.go")},
				[]string{"src/b.go: not a protected path", ".factory/policy.yaml" + ownerOnly, "src/x y: not a plain file path"}},
		} {
			c.declare(x.section...)
			c.push()
			c.run(x.name, "--declared").refused(x.want...)
		}
		c.run("the last one, without --declared").refused("src/b.go: not a protected path", ".factory/policy.yaml"+ownerOnly, "src/x y: not a plain file path")
	})

	t.Run("AC3 — the spec is the only regular file of its name, in the folder of the base's profile", func(t *testing.T) {
		t.Parallel()
		text, _ := cpText([]string{"- `.github/a` is a copy of `src/a.go`"})
		c := cpNew(t, gh)
		put := func(path string) { c.write(path, text); c.commit("docs: a spec", "spec"); c.push() }
		c.push()
		c.run("no spec", "--declared").failed()
		put("specs/77-a.md")
		put("specs/7.md")
		put("specs/7-a.txt")
		put("specs/old/7-a.md")
		put("7-a.md")
		c.run("no spec of this topic", "--declared").failed()
		c.run("no spec of this topic, without --declared").failed()
		c.link("specs/7-link.md", "77-a.md")
		c.commit("a symlink", "spec")
		c.push()
		c.run("a symlink", "--declared").failed()
		put("specs/7-a.md")
		blob := c.git("rev-parse", "HEAD:"+cpSpec)
		c.run("one regular file", "--declared").prints("declared "+blob, "- `.github/a`: copy of `src/a.go`")
		put("specs/7-b.md")
		c.run("two", "--declared").failed()
		c.run("two, without --declared").failed()
	})

	t.Run("AC3 — the paths are read at the tip of the base branch, with the guard's defaults", func(t *testing.T) {
		t.Parallel()
		text, _ := cpText([]string{"- `ops/deploy.sh` is a copy of `src/a.go`"})
		c := cpNew(t, gh, func(c *cpTopic) {
			c.write(".factory/project.yaml", "paths:\n  specs: docs/specs/\n  protected: [ops/]\n")
		})
		// The branch says otherwise: it cannot widen its own lane.
		c.write(".factory/project.yaml", "paths:\n  specs: elsewhere/\n  protected: [src/]\n")
		c.write("docs/specs/7-a.md", text)
		c.commit("docs: add spec for #7", "spec")
		blob := c.git("rev-parse", "HEAD:docs/specs/7-a.md")
		c.push()
		c.run("the base's folders", "--declared").prints("declared "+blob, "- `ops/deploy.sh`: copy of `src/a.go`")

		// The PR's base is another branch than main.
		c.git("push", "-q", "origin", "origin/main:refs/heads/release")
		c.git("checkout", "-q", "main")
		c.write(".factory/project.yaml", cpProfile)
		c.commit("main again", "")
		c.git("push", "-q", "origin", "main")
		c.base = "release"
		c.run("the base is not main", "--declared").prints("declared "+blob, "- `ops/deploy.sh`: copy of `src/a.go`")

		for name, profile := range map[string]string{"no paths": "product: x\n", "empty paths": "paths:\n  specs: ''\n  tests: ''\n", "no profile": "-"} {
			c := cpNew(t, gh, func(c *cpTopic) {
				if profile == "-" {
					c.git("rm", "-q", ".factory/project.yaml")
				} else {
					c.write(".factory/project.yaml", profile)
				}
			})
			blob, _ := c.declare(cpDefault...)
			c.push()
			c.run(name, "--declared").prints("declared "+blob, "- `"+cpCopied+"`: copy of `"+cpSource+"`", "- `"+cpOwners+"`: the content written in the spec (2 lines)")
		}
		for name, profile := range map[string]string{"YAML that does not parse": "paths: [\n", "a tests list the guard refuses": "paths:\n  tests: ['**']\n",
			"an empty tests list": "paths:\n  tests: []\n", "a tests list that holds a number": "paths:\n  tests: [tests/, 3]\n", "a tests mapping": "paths:\n  tests: {a: b}\n"} {
			c := cpNew(t, gh, func(c *cpTopic) { c.write(".factory/project.yaml", profile) })
			blob, _ := c.declare(cpDefault...)
			c.goOn(blob)
			c.push()
			c.run(name).failed()
			if strings.HasPrefix(name, "YAML") {
				c.run(name, "--declared").failed()
			}
		}
	})

	t.Run("AC3 — in the clone, it fetches the PR's branch and its base only", func(t *testing.T) {
		t.Parallel()
		c := cpNew(t, gh)
		blob, _ := c.declare(cpDefault...)
		c.push()
		c.git("checkout", "-q", "-b", "other", "main")
		c.write("other.txt", "x\n")
		other := c.commit("another topic", "dev")
		c.git("push", "-q", "origin", "other")
		c.run("the declaration", "--declared").prints("declared "+blob, "- `"+cpCopied+"`: copy of `"+cpSource+"`", "- `"+cpOwners+"`: the content written in the spec (2 lines)")
		if _, err := cpGitErr(c.clone, "cat-file", "-e", other); err == nil {
			t.Errorf("the run fetched a branch that is neither the PR's nor its base: %q", c.lastGit)
		}
		if len(c.lastGit) == 0 {
			t.Errorf("git did not run through the Runner")
		}
	})

	t.Run("AC3 — the arguments", func(t *testing.T) {
		for args, want := range map[string]string{
			"3 --clone /c":              "cr-protected: --issue is required",
			"3 --issue 7":               "cr-protected: --clone is required",
			"--issue 7 --clone /c":      "",
			"03 --issue 7 --clone /c":   "",
			"3 --issue 07 --clone /c":   "",
			"3 --issue x --clone /c":    "",
			"3 --issue 7 --clone /c -x": "cr-protected: unexpected argument '-x'",
		} {
			env := forgetest.NewEnv(t, forgetest.GitHubJSON)
			rc := run(env, append([]string{"cr-protected", "-R", "o/r"}, strings.Fields(args)...)...)
			errs := env.ErrBuf.String()
			if rc != 2 || env.Out.String() != "" || len(env.Fake.Calls) != 0 || strings.Contains(errs, "unknown verb") || !strings.HasPrefix(errs, "forge: "+want) {
				t.Errorf("%s: exit %d, stdout %q, stderr %q, calls %q, want the usage error %q", args, rc, env.Out, errs, env.Fake.Lines(), want)
			}
		}
	})
}

// cannotRead says --declared refuses the section at a line of the spec file, from one to another.
func (c *cpTopic) cannotRead(name string, from, to int) {
	c.t.Helper()
	r := c.run(name, "--declared")
	n := 0
	m := regexp.MustCompile(`^` + cpHead + `refused: the "Protected files" section cannot be read at line ([1-9][0-9]*)\n`).FindStringSubmatch(r.err)
	if m != nil {
		fmt.Sscan(m[1], &n)
	}
	if r.rc != 5 || r.out != "" || n < from || n > to {
		c.t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 5 at a line from %d to %d", r.what, r.rc, r.out, r.err, from, to)
	}
}

// --- Criterion 5 ----------------------------------------------------------------------------

func TestCrProtectedNeedsTheGoOnThisSpec(t *testing.T) {
	const noGo = "no Go on the declared files of this spec"
	for _, f := range cpForges {
		t.Run("AC5 — "+f.name+": only the latest trusted marker on this blob counts", func(t *testing.T) {
			t.Parallel()
			c, p := cpReady(t, f, true)
			blob, other := c.git("rev-parse", "HEAD:"+cpSpec), strings.Repeat("0a", 20)
			h := c.git("rev-parse", "HEAD")
			holds := func(name string, comments ...cpComment) {
				t.Helper()
				c.comments = comments
				c.run(name).prints("planned "+h, "- `"+f.guard+"` is red for `"+cpCopied+"` (commit `"+c7(p)+"`)", "- `"+f.guard+"` is red for `"+cpOwners+"` (commit `"+c7(p)+"`)")
			}
			void := func(name string, comments ...cpComment) {
				t.Helper()
				c.comments = comments
				c.run(name).refused(noGo)
			}
			good, bad := cpMark(blob), cpMark(other)
			void("no comment")
			void("a comment with no marker", cpComment{"Go, " + blob, true, "10:00:00"})
			holds("the marker alone", cpComment{good, true, "10:00:00"})
			holds("the marker on the last line of a relay, next to the spec's Go", cpComment{"Go ✅\n\n<!-- factory:spec-go blob=" + other + " -->\n" + good, true, "10:00:00"})
			holds("CRLF", cpComment{"Go ✅\r\n\r\n" + good + "\r\n", true, "10:00:00"})
			void("another blob", cpComment{bad, true, "10:00:00"})
			void("the spec's Go", cpComment{"<!-- factory:spec-go blob=" + blob + " -->", true, "10:00:00"})
			void("the question", cpComment{"<!-- factory:protected-ask blob=" + blob + " -->", true, "10:00:00"})
			void("a later one on another blob", cpComment{good, true, "10:00:00"}, cpComment{bad, true, "11:00:00"})
			void("a later one on another blob, listed first", cpComment{bad, true, "11:00:00"}, cpComment{good, true, "10:00:00"})
			holds("an earlier one on another blob", cpComment{bad, true, "10:00:00"}, cpComment{good, true, "11:00:00"})
			holds("a later comment with no marker", cpComment{good, true, "10:00:00"}, cpComment{"thanks", true, "11:00:00"})
			void("an untrusted comment", cpComment{good, false, "10:00:00"})
			holds("an untrusted one, later, on another blob", cpComment{good, true, "10:00:00"}, cpComment{bad, false, "11:00:00"})
			void("a quote", cpComment{"> " + good + "\n\nas said", true, "10:00:00"})
			holds("a later quote of another one", cpComment{good, true, "10:00:00"}, cpComment{"> " + bad, true, "11:00:00"})
			void("in a sentence", cpComment{"The line is " + good, true, "10:00:00"})
			void("with text after it", cpComment{good + " ok", true, "10:00:00"})
			void("a short blob", cpComment{cpMark(blob[:7]), true, "10:00:00"})
			void("two on one line", cpComment{good + good, true, "10:00:00"})
		})

		t.Run("AC5 — "+f.name+": a marker in a body, in the PR or in a commit never counts", func(t *testing.T) {
			t.Parallel()
			c := cpNew(t, f)
			blob, _ := c.declare(cpDefault...)
			c.write(cpSource, "on: push\n")
			c.commit("feat: add the source\n\n"+cpMark(blob), "dev")
			c.push()
			mark := cpMark(blob)
			c.answers = func(r *cpRunner) {
				given := c.commentsAnswer([]cpComment{{mark, true, "10:00:00"}})
				r.On("gh api repos/o/r/issues/7", forgetest.Answer{Out: cpJSON(obj{"number": 7, "body": mark, "author_association": "OWNER"})}).
					On(gl(P+"/issues/7"), forgetest.Answer{Out: cpJSON(obj{"iid": 7, "description": mark, "author": obj{"id": 11}})}).
					On("gh api --paginate repos/o/r/issues/3/comments", given).On("gh api --paginate repos/o/r/pulls/3/comments", given).
					On("gh api --paginate repos/o/r/pulls/3/reviews", given).On(gl(P+"/merge_requests/3/notes")+"?*", given).
					On(c.pullCall(), forgetest.Answer{Out: strings.Replace(c.pull(c.git("rev-parse", "HEAD"), ""), `"Closes #7"`, cpJSON("Closes #7\n\n"+mark), 1)})
			}
			c.run("everywhere but in a comment of the issue").refused(noGo)
		})
	}

	t.Run("AC5 — a spec that changes voids the Go, by a commit or by a merge", func(t *testing.T) {
		t.Parallel()
		c, _ := cpReady(t, cpForges[0], true)
		if first := c.run("before").first(); !strings.HasPrefix(first, "planned ") {
			t.Fatalf("before the change: %q, want planned", first)
		}
		text := readFile(t, filepath.Join(c.work, cpSpec))
		c.write(cpSpec, text+"\n")
		c.commit("docs: one more newline", "spec")
		c.push()
		c.run("one more newline at the end").refused(noGo)

		c.write(cpSpec, text)
		c.commit("docs: the text the Go was given on", "spec")
		c.push()
		if first := c.run("the same text again").first(); !strings.HasPrefix(first, "planned ") {
			t.Errorf("the same text again: %q, want planned", first)
		}

		c.git("checkout", "-q", "main")
		c.write(cpSpec, text+"changed on main\n")
		c.commit("main changes the spec", "")
		c.git("push", "-q", "origin", "main")
		c.git("checkout", "-q", c.branch)
		if _, err := cpGitErr(c.work, "merge", "-q", "--no-commit", "main"); err == nil {
			t.Fatal("the merge has no conflict")
		}
		c.git("checkout", "--theirs", "--", cpSpec)
		c.commit("merge: bring main", "spec")
		c.push()
		c.run("a merge").refused(noGo)
	})
}

// --- Criterion 7 ----------------------------------------------------------------------------

// cpFile is one declared file as the command writes it: from a copy (from is a path), or from
// lines a,b of the spec (from is "a,b").
type cpFile struct{ path, from, mode string }

// cpPush is what the verb prints when the owner has files to push.
func cpPush(h, branch, spec string, files ...cpFile) []string {
	out := []string{"push " + h, "git fetch origin refs/heads/" + branch + " && git switch --detach " + h + ` && \`}
	var all []string
	for _, f := range files {
		all = append(all, f.path)
		l := ""
		if d := filepath.Dir(f.path); d != "." {
			l = "mkdir -p " + d + " && "
		}
		if regexp.MustCompile(`^[0-9]+,[0-9]+$`).MatchString(f.from) {
			l += "git show " + h + ":" + spec + " | sed -n '" + f.from + "p' > " + f.path
		} else {
			l += "git show " + h + ":" + f.from + " > " + f.path
		}
		out = append(out, l+" && chmod "+f.mode+" "+f.path+` && \`)
	}
	paths := strings.Join(all, " ")
	return append(out, "git add -- "+paths+` && \`, `git commit -m "chore: push the planned protected files of #7" -- `+paths+` && \`,
		"git push origin HEAD:refs/heads/"+branch)
}

// defaultPush is cpPush for the default declaration of the topic at its tip.
func (c *cpTopic) defaultPush() []string {
	_, at := cpText(cpDefault)
	return cpPush(c.git("rev-parse", "HEAD"), c.branch, cpSpec, cpFile{cpCopied, cpSource, "644"}, cpFile{cpOwners, fmt.Sprintf("%d,%d", at+3, at+4), "644"})
}

// runCommand runs what the verb printed after `push <H>`, in dir: its output and exit code.
func (c *cpTopic) runCommand(dir, printed string) (string, int) {
	c.t.Helper()
	_, command, _ := strings.Cut(printed, "\n")
	cmd := exec.Command("bash", "-c", command)
	cmd.Dir, cmd.Env = dir, cpEnv()
	out, err := cmd.CombinedOutput()
	if e, ok := err.(*exec.ExitError); ok {
		return string(out), e.ExitCode()
	}
	must(c.t, err)
	return string(out), 0
}

// cloneBranch is a clone of the topic's branch, as the owner has it.
func (c *cpTopic) cloneBranch() string {
	c.t.Helper()
	dir := filepath.Join(c.t.TempDir(), "owner")
	cpGit(c.t, filepath.Dir(dir), "clone", "-q", "-b", c.branch, c.origin, dir)
	return dir
}

func (c *cpTopic) tip() string {
	c.t.Helper()
	return cpGit(c.t, c.origin, "rev-parse", "refs/heads/"+c.branch)
}

func TestCrProtectedComparesTheContentAndGivesTheCommand(t *testing.T) {
	gh := cpForges[0]
	t.Run("AC7 — the spec's example, word for word", func(t *testing.T) {
		t.Parallel()
		c := cpNew(t, gh)
		// The content sits on lines 41 and 42 of the spec.
		before := strings.Repeat("text\n", 34) + "\n## Protected files\n\n- `.github/workflows/a.yml` is a copy of `templates/a.yml`\n- `.github/CODEOWNERS` has exactly this content:\n```\n"
		if n := strings.Count(before, "\n"); n != 40 {
			t.Fatalf("%d lines before the content", n)
		}
		c.write(cpSpec, before+"* @owner\n* @other\n```\n")
		c.commit("docs: add spec for #7", "spec")
		c.goOn(c.git("rev-parse", "HEAD:"+cpSpec))
		c.write(cpSource, "on: push\n")
		c.commit("feat: the source", "dev")
		h := c.push()
		c.run("the example").prints(strings.ReplaceAll("push <H>\n"+
			"git fetch origin refs/heads/factory/7-a && git switch --detach <H> && \\\n"+
			"mkdir -p .github/workflows && git show <H>:templates/a.yml > .github/workflows/a.yml && chmod 644 .github/workflows/a.yml && \\\n"+
			"mkdir -p .github && git show <H>:specs/7-a.md | sed -n '41,42p' > .github/CODEOWNERS && chmod 644 .github/CODEOWNERS && \\\n"+
			"git add -- .github/workflows/a.yml .github/CODEOWNERS && \\\n"+
			"git commit -m \"chore: push the planned protected files of #7\" -- .github/workflows/a.yml .github/CODEOWNERS && \\\n"+
			"git push origin HEAD:refs/heads/factory/7-a", "<H>", h))
	})

	for _, f := range cpForges {
		t.Run("AC7 — "+f.name+": push when a file is missing, deleted, or has another content or mode", func(t *testing.T) {
			t.Parallel()
			c, _ := cpReady(t, f, false)
			c.run("missing").prints(c.defaultPush()...)
			c.pushFiles()
			c.push()
			if first := c.run("the two files pushed").first(); first != "planned "+c.tip() {
				t.Errorf("%s: the two files pushed: %q, want planned", f.name, first)
			}
			step := func(name string, change func()) {
				t.Helper()
				change()
				c.commit(name, "")
				c.push()
				c.run(name).prints(c.defaultPush()...)
				c.pushFiles()
				c.chmod(cpCopied, 0o644)
				c.commit("right again", "")
			}
			step("one missing: the command still writes every declared file", func() { c.git("rm", "-q", cpOwners) })
			step("another content in the copy", func() { c.write(cpCopied, "on: pull_request\n") })
			step("no newline at the end", func() { c.write(cpOwners, strings.TrimSuffix(cpOwnersText, "\n")) })
			step("another mode", func() { c.chmod(cpCopied, 0o755) })
			c.write(cpSource, "on: tag\n")
			c.commit("fix: the source changes", "dev")
			c.push()
			c.run("the source changed after the push").prints(c.defaultPush()...)
		})
	}

	t.Run("AC7 — a file at the root has no mkdir", func(t *testing.T) {
		t.Parallel()
		c := cpNew(t, gh, func(c *cpTopic) {
			c.write(".factory/project.yaml", strings.Replace(cpProfile, "[.github/", "[.gitlab-ci.yml, .github/", 1))
			c.write(".gitlab-ci.yml", "old\n")
		})
		blob, _ := c.declare("- `.gitlab-ci.yml` is a copy of `src/a.go`")
		c.goOn(blob)
		h := c.push()
		c.run("a root file").prints(cpPush(h, c.branch, cpSpec, cpFile{".gitlab-ci.yml", "src/a.go", "644"})...)
	})

	t.Run("AC7 — the expected mode: main's, else the source's, else 100644", func(t *testing.T) {
		t.Parallel()
		c := cpNew(t, gh, func(c *cpTopic) {
			for _, p := range []string{".github/exec", ".github/plain", ".github/exec-text"} {
				c.write(p, "old\n")
			}
			c.chmod(".github/exec", 0o755)
			c.chmod(".github/exec-text", 0o755)
		})
		blob, at := c.declare("- `.github/exec` is a copy of `src/plain`", "- `.github/plain` is a copy of `src/exec`", "- `.github/new-exec` is a copy of `src/exec`",
			"- `.github/new-plain` is a copy of `src/plain`", "- `.github/exec-text` has exactly this content:", cpFence, "x", cpFence, "- `.github/new-text` has exactly this content:", cpFence, "y", cpFence)
		c.goOn(blob)
		c.write("src/plain", "plain\n")
		c.write("src/exec", "exec\n")
		c.chmod("src/exec", 0o755)
		c.commit("feat: the sources", "dev")
		h := c.push()
		line := func(n int) string { return fmt.Sprintf("%d,%d", at+n, at+n) }
		r := c.run("the modes")
		r.prints(cpPush(h, c.branch, cpSpec, cpFile{".github/exec", "src/plain", "755"}, cpFile{".github/plain", "src/exec", "644"}, cpFile{".github/new-exec", "src/exec", "755"},
			cpFile{".github/new-plain", "src/plain", "644"}, cpFile{".github/exec-text", line(6), "755"}, cpFile{".github/new-text", line(10), "644"})...)
		if out, rc := c.runCommand(c.cloneBranch(), r.out); rc != 0 {
			t.Fatalf("the command: exit %d\n%s", rc, out)
		}
		if first := c.run("the modes, pushed").first(); first != "planned "+c.tip() {
			t.Errorf("after the command: %q, want planned", first)
		}
	})

	t.Run("AC7 — a file that is already right on main needs no push", func(t *testing.T) {
		t.Parallel()
		c := cpNew(t, gh, func(c *cpTopic) { c.write(".github/a", "a\n") })
		blob, _ := c.declare("- `.github/a` is a copy of `src/a.go`")
		c.goOn(blob)
		c.checks = []cpCheck{{"guard", "factory-guard", "pass"}}
		c.run2("already there", "green")
	})

	t.Run("AC7 — what is not a regular file is refused, at the head or on main", func(t *testing.T) {
		t.Parallel()
		one := func(name, reason string, main, topic func(c *cpTopic)) {
			t.Helper()
			var first []func(*cpTopic)
			if main != nil {
				first = append(first, main)
			}
			c := cpNew(t, gh, first...)
			blob, _ := c.declare("- `.github/d/a` is a copy of `src/s`")
			c.goOn(blob)
			c.write("src/s", "s\n")
			c.commit("feat: the source", "dev")
			if topic != nil {
				topic(c)
			}
			c.push()
			c.run(name).refused(reason)
		}
		const file, source = ".github/d/a: not a regular file", "src/s: not a file of the branch yet"
		one("a symlink at the head", file, nil, func(c *cpTopic) { c.link(".github/d/a", "../../src/s"); c.commit("a link", "") })
		one("a submodule at the head", file, nil, func(c *cpTopic) { c.submodule(".github/d/a") })
		one("a symlink on main", file, func(c *cpTopic) { c.link(".github/d/a", "x") }, nil)
		one("a symlink on main, a file at the head", file, func(c *cpTopic) { c.link(".github/d/a", "x") },
			func(c *cpTopic) {
				c.git("rm", "-q", ".github/d/a")
				c.write(".github/d/a", "s\n")
				c.commit("a file", "")
			})
		one("a folder on main", file, func(c *cpTopic) { c.write(".github/d/a/b", "x\n") }, nil)
		one("a submodule on main", file, func(c *cpTopic) { c.submodule(".github/d/a") }, nil)
		one("a parent that is a file", file, func(c *cpTopic) { c.write(".github/d", "x\n") }, nil)
		one("a parent that is a symlink", file, func(c *cpTopic) { c.link(".github/d", "../src") }, nil)
		one("no source yet", source, nil, func(c *cpTopic) { c.git("rm", "-q", "src/s"); c.commit("no source", "dev") })
		one("a source that is a symlink", source, nil, func(c *cpTopic) { c.link("src/s", "a.go"); c.commit("a link", "dev") })
		one("a source that is a folder", source, nil, func(c *cpTopic) {
			c.git("rm", "-q", "src/s")
			c.write("src/s/x", "x\n")
			c.commit("a folder", "dev")
		})
	})

	t.Run("AC7 — a branch or a spec whose name is not a plain path is refused", func(t *testing.T) {
		t.Parallel()
		c, _ := cpReady(t, gh, false)
		c.branch = "factory/7-a$(id)"
		c.push()
		c.run("the branch").refused("factory/7-a$(id): not a plain file path")
		c.branch = cpBranch
		c.git("mv", cpSpec, "specs/7-a b.md")
		c.commit("docs: another name", "spec")
		c.push()
		c.run("the spec").refused("specs/7-a b.md: not a plain file path")
	})

	t.Run("AC7 — the command, run for real, writes the declared bytes and nothing else", func(t *testing.T) {
		t.Parallel()
		for _, staged := range []bool{false, true} {
			c := cpNew(t, gh)
			content := []string{"  $HOME `id` \\n 'q' \"d\"\t", "", "## Technical impact", cpFence, "é & %s", "", "last"}
			section := append([]string{"- `" + cpCopied + "` is a copy of `" + cpSource + "`", "- `" + cpOwners + "` has exactly this content:", "````"}, content...)
			blob, _ := c.declare(append(section, "````")...)
			c.goOn(blob)
			c.write(cpSource, "on: push\nname: no newline at the end")
			c.commit("feat: the source", "dev")
			h := c.push()
			r := c.run("before the push")
			if first := r.first(); first != "push "+h {
				t.Fatalf("staged %v: %q, want push", staged, first)
			}
			dir := c.cloneBranch()
			if staged {
				mustWrite(t, filepath.Join(dir, "src/a.go"), "mine\n", 0o644)
				mustWrite(t, filepath.Join(dir, "src/new.go"), "mine\n", 0o644)
				cpGit(t, dir, "add", "-A")
			}
			if out, rc := c.runCommand(dir, r.out); rc != 0 {
				t.Fatalf("staged %v: the command: exit %d\n%s", staged, rc, out)
			}
			p := c.tip()
			if parent := cpGit(t, c.origin, "rev-parse", p+"^"); parent != h {
				t.Errorf("staged %v: the parent of the pushed commit is %s, want %s", staged, parent, h)
			}
			if files := cpGit(t, c.origin, "diff-tree", "-r", "--no-commit-id", "--name-only", p); files != cpOwners+"\n"+cpCopied {
				t.Errorf("staged %v: the commit changes %q", staged, files)
			}
			if msg := cpGit(t, c.origin, "log", "-1", "--format=%B", p); msg != "chore: push the planned protected files of #7" {
				t.Errorf("staged %v: the message is %q", staged, msg)
			}
			if got, err := cpGitErr(c.origin, "cat-file", "blob", p+":"+cpOwners); err != nil || got != strings.Join(content, "\n")+"\n" {
				t.Errorf("staged %v: %s holds %q", staged, cpOwners, got)
			}
			if a, b := cpGit(t, c.origin, "rev-parse", p+":"+cpCopied), cpGit(t, c.origin, "rev-parse", p+":"+cpSource); a != b {
				t.Errorf("staged %v: the copy is not its source", staged)
			}
			if staged {
				if left := cpGit(t, dir, "diff", "--cached", "--name-only"); left != "src/a.go\nsrc/new.go" {
					t.Errorf("the changes staged before the command are now %q", left)
				}
			}
			c.run("after the push").prints("planned "+p, "- `guard` is red for `"+cpCopied+"` (commit `"+c7(p)+"`)", "- `guard` is red for `"+cpOwners+"` (commit `"+c7(p)+"`)")
		}
	})

	t.Run("AC7 — the command refuses to push when the branch moved since", func(t *testing.T) {
		t.Parallel()
		c, _ := cpReady(t, gh, false)
		r := c.run("before")
		if first := r.first(); !strings.HasPrefix(first, "push ") {
			t.Fatalf("%q, want push", first)
		}
		dir := c.cloneBranch()
		c.write("src/b.go", "b\n")
		c.commit("feat: more code", "dev")
		moved := c.push()
		if out, rc := c.runCommand(dir, r.out); rc == 0 || c.tip() != moved {
			t.Errorf("exit %d, the branch is at %s, want a refused push and %s\n%s", rc, c.tip(), moved, out)
		}
	})
}

// run2 pushes, runs, and compares the first line: `<word> <H>`.
func (c *cpTopic) run2(name, word string) {
	c.t.Helper()
	h := c.push()
	if first := c.run(name).first(); first != word+" "+h {
		c.t.Errorf("%s: %q, want %q", name, first, word+" "+h)
	}
}

// --- Criterion 8 ----------------------------------------------------------------------------

func TestCrProtectedReadsTheChecks(t *testing.T) {
	for _, f := range cpForges {
		g := func(state string) cpCheck { return cpCheck{f.guard, "factory-guard", state} }
		k := func(name, state string) cpCheck { return cpCheck{name, "ci", state} }
		one := func(names ...string) []string {
			for i, n := range names {
				names[i] = "- `" + n + "`"
			}
			return names
		}
		type row struct {
			name   string
			checks []cpCheck
			first  string
			lines  []string // nil for planned: the two files
		}
		// sorted compares the first line, then the other ones in any order.
		sorted := func(t *testing.T, c *cpTopic, x row, lines []string) {
			t.Helper()
			c.checks = x.checks
			r := c.run(x.name)
			h, got, want := c.tip(), splitLines(r.out), append([]string{}, lines...)
			sort.Strings(got[1:])
			sort.Strings(want)
			if want = append([]string{x.first + " " + h}, want...); r.rc != 0 || strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("%s: exit %d, stderr %q, stdout:\n%s\nwant:\n%s", r.what, r.rc, r.err, r.out, strings.Join(want, "\n"))
			}
		}

		t.Run("AC8 — "+f.name+": the first line, and which one wins", func(t *testing.T) {
			t.Parallel()
			c, p := cpReady(t, f, true)
			files := []string{"- `" + f.guard + "` is red for `" + cpCopied + "` (commit `" + c7(p) + "`)", "- `" + f.guard + "` is red for `" + cpOwners + "` (commit `" + c7(p) + "`)"}
			odd := "neutral?"
			if f.name == "GitLab" {
				odd = "waiting_for_resource"
			}
			for _, x := range []row{
				{"only the guard is red", []cpCheck{g("fail"), k("tests", "pass"), k("lint", "skip")}, "planned", nil},
				{"the guard alone", []cpCheck{g("fail")}, "planned", nil},
				{"another check failed", []cpCheck{g("fail"), k("tests", "fail")}, "red", one("tests")},
				{"another check was cancelled", []cpCheck{k("tests", "cancel"), g("fail")}, "red", one("tests")},
				{"two other checks", []cpCheck{k("tests", "cancel"), g("fail"), k("lint", "fail"), k("doc", "pass")}, "red", one("tests", "lint")},
				{"red wins over waiting", []cpCheck{g("fail"), k("tests", "pending"), k("lint", "fail")}, "red", one("lint")},
				{"the guard was cancelled", []cpCheck{g("cancel"), k("tests", "pass")}, "red", one(f.guard)},
				{"the guard was cancelled, another failed", []cpCheck{g("cancel"), k("tests", "fail")}, "red", one(f.guard, "tests")},
				{"another check runs", []cpCheck{g("fail"), k("tests", "pending")}, "waiting", []string{}},
				{"the guard runs", []cpCheck{g("pending"), k("tests", "pass")}, "waiting", []string{}},
				{"a state nobody knows", []cpCheck{g("fail"), k("tests", odd)}, "waiting", []string{}},
				{"the guard passed", []cpCheck{g("pass"), k("tests", "pass"), k("lint", "skip")}, "green", []string{}},
				{"the guard was skipped", []cpCheck{g("skip")}, "green", []string{}},
				{"there is no guard", []cpCheck{k("tests", "pass")}, "green", []string{}},
				{"a check with a longer name", []cpCheck{k(f.guard+"-2", "fail"), g("fail")}, "red", one(f.guard + "-2")},
				{"a check with another case", []cpCheck{k("Guard", "fail"), k("Factory-Guard", "fail"), g("fail")}, "red", one("Guard", "Factory-Guard")},
			} {
				lines := x.lines
				if lines == nil {
					lines = files
				}
				sorted(t, c, x, lines)
			}
			if f.name == "GitHub" {
				for _, x := range []row{
					{"a check named guard in another workflow", []cpCheck{{"guard", "ci", "fail"}, {"tests", "ci", "pass"}}, "red", one("guard")},
					{"the two of them", []cpCheck{{"guard", "ci", "fail"}, g("fail")}, "red", one("guard")},
					{"another check of the workflow factory-guard", []cpCheck{{"other", "factory-guard", "fail"}, g("fail")}, "red", one("other")},
					{"a check named factory-guard", []cpCheck{{"factory-guard", "ci", "fail"}, g("pass")}, "red", one("factory-guard")},
					{"a check with no workflow", []cpCheck{{"guard", "", "fail"}, g("fail")}, "red", one("guard")},
				} {
					sorted(t, c, x, x.lines)
				}
			} else {
				sorted(t, c, row{name: "a job named guard", checks: []cpCheck{k("guard", "fail"), g("fail")}, first: "red"}, one("guard"))
				sorted(t, c, row{name: "a job that waits for a click", checks: []cpCheck{k("deploy", "manual"), g("fail")}, first: "planned"}, files)
				for _, s := range []string{"created", "pending", "preparing", "scheduled", "canceling"} {
					sorted(t, c, row{name: "a job " + s, checks: []cpCheck{k("tests", s), g("fail")}, first: "waiting"}, nil)
				}
				c.answers = func(r *cpRunner) {
					r.On(gl(P+"/pipelines/500/bridges")+"?*", c.checksAnswer([]cpCheck{k("child", "fail")}))
				}
				sorted(t, c, row{name: "a bridge failed", checks: []cpCheck{g("fail")}, first: "red"}, one("child"))
				c.answers = func(r *cpRunner) {
					r.On(gl(P+"/pipelines/500/bridges")+"?*", forgetest.Answer{Out: `[{"name": "child", "status": "failed", "allow_failure": true}]`})
				}
				sorted(t, c, row{name: "a job allowed to fail, which cr-checks counts as passed", checks: []cpCheck{g("fail")}, first: "planned"}, files)
			}
		})

		t.Run("AC8 — "+f.name+": a red guard with no planned commit is red", func(t *testing.T) {
			t.Parallel()
			c := cpNew(t, f, func(c *cpTopic) { c.write(".github/a", "a\n") })
			blob, _ := c.declare("- `.github/a` is a copy of `src/a.go`")
			c.goOn(blob)
			c.push()
			sorted(t, c, row{name: "the file is main's", checks: []cpCheck{g("fail"), k("tests", "pass")}, first: "red"}, one(f.guard))
			sorted(t, c, row{name: "the file is main's, another failed", checks: []cpCheck{g("fail"), k("tests", "fail")}, first: "red"}, one(f.guard, "tests"))
			sorted(t, c, row{name: "the file is main's, another runs", checks: []cpCheck{g("fail"), k("tests", "pending")}, first: "red"}, one(f.guard))
		})

		t.Run("AC8 — "+f.name+": planned names each file a planned commit changed, with its commits", func(t *testing.T) {
			t.Parallel()
			c := cpNew(t, f, func(c *cpTopic) { c.write(".github/same", "a\n") })
			blob, _ := c.declare(append([]string{"- `.github/same` is a copy of `src/a.go`"}, cpDefault...)...)
			c.goOn(blob)
			c.write(cpSource, "on: push\n")
			c.commit("feat: the source", "dev")
			a := c.pushFiles()
			c.write(cpSource, "on: tag\n")
			c.commit("fix: the source", "dev")
			b := c.pushFiles()
			h := c.push()
			c.checks = []cpCheck{g("fail"), k("tests", "pass")}
			r := c.run("a second push after the source changed")
			line := func(x, y string) string {
				return "planned " + h + "\n- `" + f.guard + "` is red for `" + cpCopied + "` (commit `" + c7(x) + "`, `" + c7(y) + "`)\n- `" + f.guard + "` is red for `" + cpOwners + "` (commit `" + c7(a) + "`)\n"
			}
			if r.rc != 0 || r.out != line(a, b) && r.out != line(b, a) {
				t.Errorf("%s: exit %d, stderr %q, stdout:\n%s\nwant:\n%s", r.what, r.rc, r.err, r.out, line(a, b))
			}
		})

		t.Run("AC8 — "+f.name+": checks that cannot be read are exit 1", func(t *testing.T) {
			t.Parallel()
			c, _ := cpReady(t, f, true)
			answers := map[string]forgetest.Answer{"the call fails": {Err: "HTTP 500\n", RC: 1}, "no check, as gh says it": {Err: "no checks reported on the 'factory/7-a' branch\n", RC: 1},
				"no check": {Out: "[]"}, "no JSON": {Out: "<html>"}, "nothing, exit 0": {}, "an object": {Out: "{}"}, "a list of strings": {Out: `["guard"]`}, "null": {Out: "null"},
				"no name": {Out: `[{"workflow": "ci", "bucket": "pass", "status": "success"}]`}}
			if f.name == "GitHub" { // cr-checks reads any other status of a GitLab job as pending
				answers["no bucket"] = forgetest.Answer{Out: `[{"workflow": "ci", "name": "tests"}]`}
				answers["a bucket that is a number"] = forgetest.Answer{Out: `[{"workflow": "ci", "name": "tests", "bucket": 1}]`}
			}
			for name, a := range answers {
				c.answers = func(r *cpRunner) { r.On(c.checksCall(), a) }
				c.run(name).failed()
			}
			c.answers = nil
			if first := c.run("they can be read").first(); !strings.HasPrefix(first, "planned ") {
				t.Errorf("%s: %q, want planned", f.name, first)
			}
		})

		t.Run("AC8 — "+f.name+": a head that moves while the verb runs never passes for the old one", func(t *testing.T) {
			t.Parallel()
			c, _ := cpReady(t, f, true)
			h := c.tip()
			c.write("src/b.go", "b\n")
			c.commit("feat: more code", "dev")
			c.push()
			moved := c.tip()
			c.head = h
			if f.name == "GitHub" {
				green := c.checksAnswer([]cpCheck{g("fail"), k("tests", "pass")})
				c.answers = func(r *cpRunner) {
					r.On(c.checksCall(), green)
					r.onForge = func(line string) {
						if line == c.checksCall() {
							r.On(c.pullCall(), forgetest.Answer{Out: c.pull(moved, "")})
						}
					}
				}
				c.run("the head moves while the checks are read").failed()
				c.answers = func(r *cpRunner) {
					r.onForge = func(line string) {
						if line == c.checksCall() {
							r.On(c.pullCall(), forgetest.Answer{Err: "HTTP 500\n", RC: 1})
						}
					}
				}
				c.run("the head cannot be read again").failed()
			}
			// The head moves after the first read of the PR; the new one's checks are all green.
			c.answers = func(r *cpRunner) {
				reads := 0
				r.On(c.checksCall(), c.checksAnswer([]cpCheck{g("pass"), k("tests", "pass")}))
				r.onForge = func(line string) {
					if line == c.pullCall() {
						if reads++; reads == 2 {
							r.On(c.pullCall(), forgetest.Answer{Out: c.pull(moved, moved)})
						}
					}
				}
			}
			reads := 0
			r := c.run("the head moves after the first read")
			for _, l := range c.lastForge {
				if l == c.pullCall() {
					reads++
				}
			}
			if reads > 1 || r.rc != 0 {
				r.failed()
			}
		})
	}

	t.Run("AC8 — GitHub: the exit code of gh does not matter, and the head is read before and after", func(t *testing.T) {
		t.Parallel()
		c, _ := cpReady(t, cpForges[0], true)
		for _, rc := range []int{0, 1, 8} {
			c.answers = func(r *cpRunner) {
				a := c.checksAnswer(c.checks)
				a.RC = rc
				r.On(c.checksCall(), a)
			}
			if first := c.run(fmt.Sprint("gh exits ", rc)).first(); !strings.HasPrefix(first, "planned ") {
				t.Errorf("gh exits %d: %q, want planned", rc, first)
			}
		}
		at := -1
		var before, after int
		for i, l := range c.lastForge {
			if l == c.checksCall() {
				at = i
			}
		}
		for i, l := range c.lastForge {
			if l == c.pullCall() && i < at {
				before++
			} else if l == c.pullCall() {
				after++
			}
		}
		if at < 0 || before == 0 || after == 0 {
			t.Errorf("calls %q, want the head read before and after the checks", c.lastForge)
		}
	})

	t.Run("AC8 — GitLab: a pipeline that is not the head's is exit 1", func(t *testing.T) {
		t.Parallel()
		c, _ := cpReady(t, cpForges[1], true)
		c.pipeline = c.git("rev-parse", "HEAD~1")
		c.run("the pipeline of the commit before").failed()
		c.pipeline = ""
		h := c.tip()
		for name, text := range map[string]string{"no pipeline": c.pull(h, ""), "a pipeline with no sha": strings.Replace(c.pull(h, h), `"id":500,"iid":9,"ref":"factory/7-a","sha":"`+h+`"`, `"id":500`, 1)} {
			if text == c.pull(h, h) {
				t.Fatalf("%s: the answer did not change", name)
			}
			c.answers = func(r *cpRunner) { r.On(c.pullCall(), forgetest.Answer{Out: text}) }
			c.run(name).failed()
		}
		c.answers = func(r *cpRunner) {
			r.On(gl(P+"/pipelines/500/bridges")+"?*", forgetest.Answer{Err: "HTTP 500\n", RC: 1})
		}
		c.run("the bridges cannot be read").failed()
	})

	t.Run("AC8 — a file to push comes before the checks", func(t *testing.T) {
		t.Parallel()
		for _, f := range cpForges {
			c, _ := cpReady(t, f, false)
			c.checks = []cpCheck{{"tests", "ci", "fail"}}
			c.run("a red check and nothing pushed").prints(c.defaultPush()...)
			c.answers = func(r *cpRunner) { r.On(c.checksCall(), forgetest.Answer{RC: 1}) }
			c.run("no check and nothing pushed").prints(c.defaultPush()...)
		}
	})
}
