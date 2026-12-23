package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
	"github.com/yoanbernabeu/agentic-squad/internal/render"
)

// The factory protocol: the rules that keep the squad safe, one test per rule, on both forges
// where the rule is forge-neutral. Each forge is driven through recorded answers.

type forgeKit struct {
	name   string
	config string
	repo   string
	// state answers one issue read (open, labels); list answers a list of issues for a label.
	state func(f *forgetest.Fake, n int, open bool, labels ...string)
	list  func(f *forgetest.Fake, label string, issues map[int][]string)
	// edit answers every label edit; edits lists the edits made, as "n +label" or "n -label".
	edit  func(f *forgetest.Fake)
	edits func(f *forgetest.Fake) []string
}

func quoted(labels []string) string {
	var q []string
	for _, l := range labels {
		q = append(q, fmt.Sprintf("%q", l))
	}
	return strings.Join(q, ", ")
}

var onGitHub = forgeKit{
	name: "github", config: forgetest.GitHubJSON, repo: "o/r",
	state: func(f *forgetest.Fake, n int, open bool, labels ...string) {
		st := "CLOSED"
		if open {
			st = "OPEN"
		}
		var objs []string
		for _, l := range labels {
			objs = append(objs, fmt.Sprintf(`{"name": %q}`, l))
		}
		f.On(fmt.Sprintf("gh issue view %d -R o/r --json state,labels", n),
			forgetest.Answer{Out: fmt.Sprintf(`{"state": %q, "labels": [%s]}`, st, strings.Join(objs, ", "))})
	},
	list: func(f *forgetest.Fake, label string, issues map[int][]string) {
		var items []string
		for n, labels := range issues {
			var objs []string
			for _, l := range labels {
				objs = append(objs, fmt.Sprintf(`{"name": %q}`, l))
			}
			items = append(items, fmt.Sprintf(`{"number": %d, "labels": [%s]}`, n, strings.Join(objs, ", ")))
		}
		f.On("gh issue list -R o/r --state open --label "+label+" --limit 1000 --json number,labels",
			forgetest.Answer{Out: "[" + strings.Join(items, ", ") + "]"})
	},
	edit: func(f *forgetest.Fake) { f.On("gh issue edit", forgetest.Answer{}) },
	edits: func(f *forgetest.Fake) []string {
		var out []string
		for _, c := range f.Calls {
			if len(c.Argv) == 8 && c.Argv[1] == "issue" && c.Argv[2] == "edit" {
				sign := "+"
				if c.Argv[6] == "--remove-label" {
					sign = "-"
				}
				out = append(out, c.Argv[3]+" "+sign+c.Argv[7])
			}
		}
		return out
	},
}

var onGitLab = forgeKit{
	name: "gitlab", config: forgetest.GitLabJSON, repo: "grp/sub/proj",
	state: func(f *forgetest.Fake, n int, open bool, labels ...string) {
		st := "closed"
		if open {
			st = "opened"
		}
		f.On(gl(fmt.Sprintf("%s/issues/%d", P, n)), forgetest.Answer{Out: fmt.Sprintf(`{"state": %q, "labels": [%s]}`, st, quoted(labels))})
	},
	list: func(f *forgetest.Fake, label string, issues map[int][]string) {
		var items []string
		for n, labels := range issues {
			items = append(items, fmt.Sprintf(`{"iid": %d, "labels": [%s]}`, n, quoted(labels)))
		}
		f.On(gl(P+"/issues?state=opened&labels="+label+"&per_page=100&page=1"), forgetest.Answer{Out: "[" + strings.Join(items, ", ") + "]"})
	},
	edit: func(f *forgetest.Fake) { f.On(glHost+"--method PUT", forgetest.Answer{Out: `{"web_url": "w"}`}) },
	edits: func(f *forgetest.Fake) []string {
		var out []string
		for _, c := range f.Calls {
			if c.Input == "" {
				continue
			}
			url := c.Argv[len(c.Argv)-1]
			n := url[strings.LastIndex(url, "/")+1:]
			in := strings.NewReplacer(`{"add_labels": "`, "+", `{"remove_labels": "`, "-", `"}`, "").Replace(c.Input)
			out = append(out, n+" "+in)
		}
		return out
	},
}

func both(t *testing.T, test func(t *testing.T, k forgeKit)) {
	for _, k := range []forgeKit{onGitHub, onGitLab} {
		t.Run(k.name, func(t *testing.T) { test(t, k) })
	}
}

func same(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestClaimTakesAFreeIssue(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		k.state(env.Fake, 7, true, "factory:ready")
		k.edit(env.Fake)
		expect(t, env, run(env, "issue-claim", "-R", k.repo, "7", "--with", "factory:ready", "--lock", "factory:in-progress"), 0, "claimed #7\n", "")
		same(t, k.edits(env.Fake), "7 +factory:in-progress")
		if st, err := os.Stat(env.Home + "/claim.lock"); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("claim.lock: %v %v", st, err)
		}
	})
}

func TestClaimRefusesAnIssueThatIsNotFree(t *testing.T) {
	cases := []struct {
		open   bool
		labels []string
		reason string
	}{
		{false, []string{"factory:ready"}, "closed"},
		{true, []string{"factory:ready", "factory:human-owned"}, "has factory:human-owned"},
		{true, nil, "missing factory:ready"},
		{true, []string{"factory:ready", "factory:blocked"}, "has factory:blocked"},
		{true, []string{"factory:ready", "factory:in-progress"}, "locked by factory:in-progress"},
	}
	both(t, func(t *testing.T, k forgeKit) {
		for _, c := range cases {
			env := forgetest.NewEnv(t, k.config)
			k.state(env.Fake, 7, c.open, c.labels...)
			k.edit(env.Fake)
			expect(t, env, run(env, "issue-claim", "-R", k.repo, "7", "--with", "factory:ready", "--without", "factory:blocked", "--lock", "factory:in-progress"),
				4, "", "forge: issue-claim: #7 is not free ("+c.reason+")\n")
			same(t, k.edits(env.Fake))
		}
	})
}

func TestTakeLocksTheOldestFreeIssueAndQueuesIt(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		k.list(env.Fake, "factory:ready", map[int][]string{5: {"factory:ready", "factory:human-owned"}, 6: {"factory:ready"}, 9: {"factory:ready"}})
		k.list(env.Fake, "factory:fix", map[int][]string{8: {"factory:fix"}})
		k.state(env.Fake, 5, true, "factory:ready", "factory:human-owned")
		k.state(env.Fake, 6, false, "factory:ready") // closed since the list
		k.state(env.Fake, 8, true, "factory:fix")
		k.edit(env.Fake)
		os.WriteFile(env.Home+"/taken.json", []byte(`{"factory:fix,factory:ready": [8, 3], "x": [8]}`), 0o600)
		expect(t, env, run(env, "issue-take", "-R", k.repo, "--any", "factory:ready,factory:fix", "--lock", "factory:in-progress"), 0, "claimed #8\n", "")
		same(t, k.edits(env.Fake), "8 +factory:in-progress")
		raw, _ := os.ReadFile(env.Home + "/taken.json")
		if string(raw) != `{"factory:fix,factory:ready": [3, 8], "x": []}`+"\n" {
			t.Errorf("taken.json: %s", raw)
		}
	})
}

func TestTakeSaysWhenNothingIsFree(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		k.list(env.Fake, "factory:ready", map[int][]string{4: {"factory:ready", "factory:in-progress"}})
		expect(t, env, run(env, "issue-take", "-R", k.repo, "--any", "factory:ready", "--lock", "factory:in-progress"), 4, "",
			"forge: issue-take: no free issue with factory:ready\n")
	})
}

func TestTakeRefusesABadQueue(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	os.WriteFile(env.Home+"/taken.json", []byte(`{"a": [true]}`), 0o600)
	expect(t, env, run(env, "issue-take", "-R", "o/r", "--any", "a", "--lock", "l"), 3, "", "forge: "+env.Home+"/taken.json is not a valid queue\n")
}

func TestTakenGivesTheBotItsOwnTopicAndReleasesHumanOwned(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		os.WriteFile(env.Home+"/taken.json", []byte(`{"factory:ready": [4, 6, 7]}`), 0o600)
		k.state(env.Fake, 7, true, "factory:ready", "factory:in-progress", "factory:human-owned")
		k.state(env.Fake, 6, true, "factory:ready", "factory:in-progress")
		k.edit(env.Fake)
		expect(t, env, run(env, "issue-taken", "-R", k.repo, "--any", "factory:ready", "--lock", "factory:in-progress"), 0, "#6 factory:ready\n", "")
		same(t, k.edits(env.Fake), "7 -factory:in-progress")
		raw, _ := os.ReadFile(env.Home + "/taken.json")
		if string(raw) != `{"factory:ready": [4]}`+"\n" {
			t.Errorf("taken.json: %s", raw)
		}
	})
}

func TestTakenKeepsAnUnreadableNumber(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	os.WriteFile(env.Home+"/taken.json", []byte(`{"a": [4, 6]}`), 0o600)
	onGitHub.state(env.Fake, 4, true, "a")
	rc := run(env, "issue-taken", "-R", "o/r", "--any", "a", "--lock", "l")
	if rc != 1 || !strings.Contains(env.ErrBuf.String(), `cannot read #6; it stays in `+env.Home+`/taken.json under "a"`) {
		t.Errorf("exit %d, stderr %q", rc, env.ErrBuf.String())
	}
	raw, _ := os.ReadFile(env.Home + "/taken.json")
	if string(raw) != `{"a": [6]}`+"\n" {
		t.Errorf("taken.json: %s", raw)
	}
}

func TestStaleLockEscalatesAndSkipsHumanOwned(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	onGitHub.list(env.Fake, "factory:in-progress", map[int][]string{
		3: {"factory:in-progress", "factory:ready-for-dev"},
		4: {"factory:in-progress", "Factory:Human-Owned"},
		5: {"factory:in-progress"}})
	ev := func(at string) string {
		return `[{"event": "labeled", "label": {"name": "factory:in-progress"}, "created_at": "` + at + `"}]`
	}
	env.Fake.On("gh api --paginate repos/o/r/issues/3/events", forgetest.Answer{Out: ev("2026-12-23T08:00:00Z")}).
		On("gh api --paginate repos/o/r/issues/5/events", forgetest.Answer{Out: ev("2026-12-23T11:30:00Z")}).
		On("gh api --paginate repos/o/r/issues/3/comments", forgetest.Answer{Out: "[]"})
	expect(t, env, run(env, "issue-stale", "-R", "o/r", "--lock", "factory:in-progress", "--hours", "2", "--inputs", "factory:ready-for-dev",
		"--asked", "factory:needs-human", "--go", "human:go", "--no-go", "human:no-go"), 0, "#3 escalate 2026-12-23T08:00:00Z 240 factory:ready-for-dev\n", "")
	for _, l := range env.Fake.Lines() {
		if strings.Contains(l, "issues/4/") {
			t.Errorf("a human-owned topic was read: %s", l)
		}
	}
}

func TestReleaseQueueOrdersByGoAndTrustsOnlyTrustedComments(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	head := strings.Repeat("a", 40)
	env.Fake.On("gh issue list -R o/r --state open --limit 1000 --json number,labels,body", forgetest.Answer{Out: `[
		{"number": 2, "labels": [{"name": "factory:ready-to-release"}]},
		{"number": 3, "labels": [{"name": "factory:review"}, {"name": "factory:ready-to-release"}]},
		{"number": 4, "labels": [{"name": "factory:ready-to-release"}, {"name": "factory:human-owned"}]},
		{"number": 5, "labels": [{"name": "factory:ready-to-release"}]}]`}).
		On("gh api --paginate repos/o/r/issues/2/comments", forgetest.Answer{Out: "[" + ghComment(1, "o", "OWNER", "2026-12-02T10:00:00.5+02:00", "<!-- factory:release-go head="+head+" -->") + "]"}).
		On("gh api --paginate repos/o/r/issues/3/comments", forgetest.Answer{Out: "[" + ghComment(2, "o", "OWNER", "2026-12-01T10:00:00Z", " <!-- factory:release-go head="+head+" --> ") + "]"}).
		On("gh api --paginate repos/o/r/issues/5/comments", forgetest.Answer{Out: "[" + ghComment(3, "eve", "NONE", "2026-12-01T10:00:00Z", "<!-- factory:release-go head="+head+" -->") + "]"})
	expect(t, env, run(env, "release-queue", "-R", "o/r", "--steps", "factory:ready-to-release,factory:review", "--without", "factory:blocked"), 0,
		"#3 2026-12-01T10:00:00Z "+head+" factory:ready-to-release\n#2 2026-12-02T08:00:00Z "+head+" factory:ready-to-release\n", "")
}

func TestSplitCheckRefusesAnUntrustedPlan(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api repos/o/r/issues/comments/9", forgetest.Answer{Out: `{"id": 9, "issue_url": "https://api/repos/o/r/issues/7", "author_association": "CONTRIBUTOR", "body": "x"}`})
	expect(t, env, run(env, "split-check", "-R", "o/r", "7", "9"), 5, "", "forge: split-check: refused: comment 9 is not by a trusted author\n")
	env = forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api repos/o/r/issues/comments/9", forgetest.Answer{Err: "gh: Not Found (HTTP 404)\n", RC: 1})
	expect(t, env, run(env, "split-check", "-R", "o/r", "7", "9"), 5, "", "forge: split-check: refused: comment 9 not found on #7\n")
}

func TestIssuePartReadsOnlyTrustedBodies(t *testing.T) {
	marker := "<!-- factory:part parent=7 piece=2 of=3 plan=99 sha256=" + strings.Repeat("b", 64) + " -->"
	for assoc, want := range map[string]string{"MEMBER": "part of #7 piece 2 of 3\n", "NONE": "none\n"} {
		env := forgetest.NewEnv(t, forgetest.GitHubJSON)
		env.Fake.On("gh api repos/o/r/issues/12", forgetest.Answer{Out: fmt.Sprintf(`{"number": 12, "labels": [], "author_association": %q, "body": %q}`, assoc, marker)})
		expect(t, env, run(env, "issue-part", "-R", "o/r", "12"), 0, want, "")
	}
}

// Release queue (#77 AC6): release works on the head of the queue only. With the commands of the
// rendered "One release at a time": the topic taken for release (#78) now waits for a human, so
// release gives its lock back and claims the head of the queue (#80), the oldest Go; a topic on
// its way back through the gate (#81) waits its turn.
func TestRuleReleaseTakesTheHeadOfTheQueue(t *testing.T) {
	kit := &render.Kit{Dir: kitRoot(t)}
	proj := filepath.Join(kitRoot(t), "templates")
	p, err := render.Load(filepath.Join(proj, ".factory", "project.yaml"), kit)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "home")
	if _, err := kit.Render(p, render.Options{Project: proj, Out: out, Kit: "/kit", Clone: "/clone", HomeAs: "/h"}); err != nil {
		t.Fatal(err)
	}
	soul := readFile(t, out+"/bots/release/SOUL.md")
	one := soul[strings.Index(soul, "## One release at a time"):]
	var cmds [][]string
	for _, re := range []string{"release-queue [^`]*", `issue-labels -R \S+ <t> --remove factory:in-progress`, "issue-claim -R \\S+ <h> [^`]*"} {
		m := regexp.MustCompile("`python3 /h/forge.py (" + re + ")`").FindStringSubmatch(one)
		if m == nil {
			t.Fatalf("One release at a time has no `%s`", re)
		}
		c := strings.NewReplacer("your-org/your-repo", "o/r", "<t>", "78", "<h>", "80").Replace(m[1])
		cmds = append(cmds, strings.Fields(c))
	}
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	head := strings.Repeat("a", 40)
	env.Fake.On("gh issue list -R o/r --state open --limit 1000 --json number,labels,body", forgetest.Answer{Out: `[
		{"number": 78, "labels": [{"name": "factory:ready-to-release"}, {"name": "factory:needs-human"}, {"name": "factory:in-progress"}]},
		{"number": 80, "labels": [{"name": "factory:ready-to-release"}]},
		{"number": 81, "labels": [{"name": "factory:gate"}]}]`})
	for n, at := range map[int]string{78: "2026-12-01T09:00:00Z", 80: "2026-12-01T10:00:00Z", 81: "2026-12-01T11:00:00Z"} {
		env.Fake.On(fmt.Sprintf("gh api --paginate repos/o/r/issues/%d/comments", n),
			forgetest.Answer{Out: "[" + ghComment(n, "o", "OWNER", at, "<!-- factory:release-go head="+head+" -->") + "]"})
	}
	onGitHub.state(env.Fake, 80, true, "factory:ready-to-release")
	onGitHub.edit(env.Fake)
	expect(t, env, run(env, cmds[0]...), 0, "#80 2026-12-01T10:00:00Z "+head+" factory:ready-to-release\n#81 2026-12-01T11:00:00Z "+head+" factory:gate\n", "")
	for _, c := range cmds[1:] {
		if rc := run(env, c...); rc != 0 {
			t.Errorf("%q: exit %d, %s", c, rc, env.ErrBuf.String())
		}
	}
	same(t, onGitHub.edits(env.Fake), "78 -factory:in-progress", "80 +factory:in-progress")
}
