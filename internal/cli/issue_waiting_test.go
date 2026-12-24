package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// issue-waiting (#108 AC6, AC7): the waiting topics that need an action. One test per row of
// AC6's table and per exit code, on both forges; the contract table (issue-waiting.json) holds
// the exact calls of the same cases, and the usage errors.

const (
	noWaiting = "forge: issue-waiting: no waiting topic to act on\n"
	noList    = "forge: issue-waiting: could not list the open issues\n"
)

func noDeps(n int) string {
	return fmt.Sprintf("forge: issue-waiting: could not read the dependencies of #%d\n", n)
}

// waitingArgs is the command of AC6.
func waitingArgs(repo string) []string {
	return []string{"issue-waiting", "-R", repo, "--blocked", "factory:blocked", "--asked", "factory:needs-human", "--lock", "factory:in-progress"}
}

// waitingTopic is an open issue: its labels, and the state of each dependency its body names.
type waitingTopic struct {
	n      int
	labels []string
	deps   []string
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type object = map[string]any

// Each state has its own dependency number, as issue-deps prints it.
var depNumber = map[string]int{"open": 11, "completed": 12, "not-planned": 14, "not-found": 15}

// waitingForge answers the reads of issue-list and of each topic's issue-deps. The list comes in
// the order of topics.
func waitingForge(t *testing.T, k forgeKit, topics ...waitingTopic) *forgetest.Env {
	t.Helper()
	env := forgetest.NewEnv(t, k.config)
	list := []object{}
	for _, tp := range topics {
		var lines []string
		for _, st := range tp.deps {
			lines = append(lines, fmt.Sprintf("Depends on #%d", depNumber[st]))
		}
		body := strings.Join(lines, "\n")
		if k.name == "github" {
			names := []object{}
			for _, l := range tp.labels {
				names = append(names, object{"name": l})
			}
			list = append(list, object{"number": tp.n, "labels": names, "body": body})
			env.Fake.On(fmt.Sprintf("gh api repos/o/r/issues/%d", tp.n), forgetest.Answer{Out: jsonText(t, object{"author_association": "OWNER", "body": body})}).
				On(fmt.Sprintf("gh api --paginate repos/o/r/issues/%d/comments", tp.n), forgetest.Answer{Out: "[]"})
			continue
		}
		labels := append([]string{}, tp.labels...)
		list = append(list, object{"iid": tp.n, "labels": labels, "description": body, "state": "opened"})
		env.Fake.On(gl(fmt.Sprintf("%s/issues?iids[]=%d", P, tp.n)), forgetest.Answer{Out: jsonText(t, []object{{"iid": tp.n, "description": body, "author": object{"id": 1, "username": "u"}}})}).
			On(gl(fmt.Sprintf("%s/issues/%d/notes?sort=asc&order_by=created_at&per_page=100&page=1", P, tp.n)), forgetest.Answer{Out: "[]"})
	}
	if k.name == "github" {
		env.Fake.On(waitingList(k), forgetest.Answer{Out: jsonText(t, list)}).
			On("gh api repos/o/r/issues/11", forgetest.Answer{Out: `{"state": "open"}`}).
			On("gh api repos/o/r/issues/12", forgetest.Answer{Out: `{"state": "closed", "state_reason": "completed"}`}).
			On("gh api repos/o/r/issues/14", forgetest.Answer{Out: `{"state": "closed", "state_reason": "not_planned"}`}).
			On("gh api repos/o/r/issues/15", forgetest.Answer{Err: "gh: Not Found (HTTP 404)\n", RC: 1})
		return env
	}
	env.Fake.On(waitingList(k), forgetest.Answer{Out: jsonText(t, list)}).
		On(gl(P+"/members/all?user_ids[]=1"), forgetest.Answer{Out: `[{"id": 1, "access_level": 40}]`}).
		On(gl(P+"/issues?iids[]=11"), forgetest.Answer{Out: `[{"iid": 11, "state": "opened", "labels": []}]`}).
		On(gl(P+"/issues?iids[]=12"), forgetest.Answer{Out: `[{"iid": 12, "state": "closed", "labels": []}]`}).
		On(gl(P+"/issues?iids[]=14"), forgetest.Answer{Out: `[{"iid": 14, "state": "closed", "labels": ["factory:not-planned"]}]`}).
		On(gl(P+"/issues?iids[]=15"), forgetest.Answer{Out: "[]"})
	return env
}

// waitingList is the one read of the open issues, issue-list's.
func waitingList(k forgeKit) string {
	if k.name == "github" {
		return "gh issue list -R o/r --state open --limit 1000 --json number,labels,body"
	}
	return gl(P + "/issues?state=opened&order_by=created_at&sort=desc&per_page=100&page=1")
}

// failComments makes the read of n's comments fail; the forge's own message.
func failComments(k forgeKit, env *forgetest.Env, n int) string {
	if k.name == "github" {
		env.Fake.On(fmt.Sprintf("gh api --paginate repos/o/r/issues/%d/comments", n), forgetest.Answer{Err: "gh: HTTP 502\n", RC: 1})
		return fmt.Sprintf("deps.py: repos/o/r/issues/%d/comments: gh exited with code 1\n", n)
	}
	url := fmt.Sprintf("%s/issues/%d/notes?sort=asc&order_by=created_at&per_page=100&page=1", P, n)
	env.Fake.On(gl(url), forgetest.Answer{Err: "glab: HTTP 502\n", RC: 1})
	return "glab: HTTP 502\nforge: issue-deps: glab exited with code 1 on " + forgetest.GitLabAPI + url + "\n"
}

const (
	blockedL = "factory:blocked"
	askedL   = "factory:needs-human"
	lockL    = "factory:in-progress"
)

func TestIssueWaitingPrintsTheTopicsThatNeedAnAction(t *testing.T) {
	for _, c := range []struct {
		name   string
		labels []string
		deps   []string
		line   string
		unread bool // the dependencies are not read
	}{
		{"nothing printed", []string{blockedL}, nil, "", false},
		{"nothing printed, a question waits", []string{blockedL, askedL}, nil, "", false},
		{"one open", []string{blockedL}, []string{"open"}, "", false},
		{"open and completed", []string{blockedL}, []string{"open", "completed"}, "", false},
		{"open, not-planned and not-found", []string{blockedL}, []string{"open", "not-planned", "not-found"}, "", false},
		{"open, a question waits", []string{blockedL, askedL}, []string{"open", "completed"}, "", false},
		{"only completed", []string{"factory:ready-for-spec", blockedL}, []string{"completed"}, "#7 unblock\n", false},
		{"only completed, a question waits", []string{blockedL, askedL}, []string{"completed"}, "#7 unblock\n", false},
		{"not-planned", []string{blockedL}, []string{"not-planned"}, "#7 ask\n", false},
		{"not-found", []string{blockedL}, []string{"not-found"}, "#7 ask\n", false},
		{"completed and not-planned", []string{blockedL}, []string{"completed", "not-planned"}, "#7 ask\n", false},
		{"completed and not-found", []string{blockedL}, []string{"completed", "not-found"}, "#7 ask\n", false},
		{"not-planned, a question waits", []string{blockedL, askedL}, []string{"completed", "not-planned"}, "", false},
		{"not-found, a relay is under way", []string{blockedL, askedL, "human:go"}, []string{"not-found"}, "", false},
		{"a run is on it", []string{blockedL, lockL}, []string{"completed"}, "", true},
		{"a run is on it, not-planned", []string{blockedL, lockL}, []string{"not-planned"}, "", true},
		{"human-owned", []string{blockedL, "factory:human-owned"}, []string{"completed"}, "", true},
		{"human-owned in any case", []string{blockedL, "Factory:HUMAN-Owned"}, []string{"not-found"}, "", true},
		{"open without factory:blocked", []string{"factory:ready-for-spec"}, []string{"completed"}, "", true},
	} {
		t.Run("AC6 — "+c.name, func(t *testing.T) {
			both(t, func(t *testing.T, k forgeKit) {
				env := waitingForge(t, k, waitingTopic{7, c.labels, c.deps})
				rc, stderr := 0, ""
				if c.line == "" {
					rc, stderr = 4, noWaiting
				}
				expect(t, env, run(env, waitingArgs(k.repo)...), rc, c.line, stderr)
				if n := len(env.Fake.Calls); c.unread && n != 1 {
					t.Errorf("calls %q, want the list of open issues only", env.Fake.Lines())
				} else if !c.unread && n < 3 {
					t.Errorf("calls %q: the topic's dependencies were not read", env.Fake.Lines())
				}
			})
		})
	}
	t.Run("AC6 — by increasing number, whatever the list's order", func(t *testing.T) {
		both(t, func(t *testing.T, k forgeKit) {
			env := waitingForge(t, k, waitingTopic{100, []string{blockedL}, []string{"completed"}}, waitingTopic{9, []string{blockedL}, []string{"not-found"}},
				waitingTopic{30, []string{blockedL}, []string{"open"}}, waitingTopic{20, []string{blockedL}, []string{"completed"}})
			expect(t, env, run(env, waitingArgs(k.repo)...), 0, "#9 ask\n#20 unblock\n#100 unblock\n", "")
		})
	})
}

func TestIssueWaitingOnlyReads(t *testing.T) {
	t.Run("AC6 — the verb only reads: no label, comment, claim.lock or taken.json is touched", func(t *testing.T) {
		both(t, func(t *testing.T, k forgeKit) {
			topics := []waitingTopic{{7, []string{blockedL}, []string{"completed"}}, {8, []string{blockedL}, []string{"not-planned"}}}
			env := waitingForge(t, k, topics...)
			expect(t, env, run(env, waitingArgs(k.repo)...), 0, "#7 unblock\n#8 ask\n", "")
			if left := forgetest.Leftovers(env.Home); strings.Join(left, " ") != "forge.json" {
				t.Errorf("home holds %q (no claim.lock, no taken.json)", left)
			}
			for _, c := range env.Fake.Calls {
				line := strings.Join(c.Argv, " ")
				if !(strings.HasPrefix(line, "gh issue list ") || strings.HasPrefix(line, "gh api ") || strings.HasPrefix(line, glHost+forgetest.GitLabAPI)) ||
					c.Input != "" || strings.Contains(line, "--method") || strings.Contains(line, " -X ") || strings.Contains(line, " -f ") {
					t.Errorf("a call that is not a read: %s", line)
				}
			}
			// The files a claim leaves in the home stay as they are.
			env = waitingForge(t, k, topics...)
			files := map[string]string{"claim.lock": "", "taken.json": `{"factory:ready-for-dev": [7]}` + "\n"}
			for f, text := range files {
				if err := os.WriteFile(env.Home+"/"+f, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			expect(t, env, run(env, waitingArgs(k.repo)...), 0, "#7 unblock\n#8 ask\n", "")
			for f, text := range files {
				if raw, err := os.ReadFile(env.Home + "/" + f); err != nil || string(raw) != text {
					t.Errorf("%s changed: %q, %v", f, raw, err)
				}
			}
		})
	})
}

func TestIssueWaitingExitCodes(t *testing.T) {
	done, held := waitingTopic{7, []string{blockedL}, []string{"completed"}}, waitingTopic{8, []string{blockedL}, []string{"open"}}
	t.Run("AC7 — at least one line: exit 0", func(t *testing.T) {
		both(t, func(t *testing.T, k forgeKit) {
			env := waitingForge(t, k, held, done)
			expect(t, env, run(env, waitingArgs(k.repo)...), 0, "#7 unblock\n", "")
		})
	})
	t.Run("AC7 — no line, every read succeeded: exit 4", func(t *testing.T) {
		both(t, func(t *testing.T, k forgeKit) {
			env := waitingForge(t, k, held)
			expect(t, env, run(env, waitingArgs(k.repo)...), 4, "", noWaiting)
		})
	})
	t.Run("AC7 — no factory:blocked topic: the list of open issues is the only thing read", func(t *testing.T) {
		both(t, func(t *testing.T, k forgeKit) {
			env := waitingForge(t, k, waitingTopic{7, []string{"factory:ready-for-dev"}, []string{"completed"}})
			expect(t, env, run(env, waitingArgs(k.repo)...), 4, "", noWaiting)
			same(t, env.Fake.Lines(), waitingList(k))
		})
	})
	t.Run("AC7 — the list cannot be read: exit 1", func(t *testing.T) {
		both(t, func(t *testing.T, k forgeKit) {
			// Exit 4 is gh's "not signed in": it must not read as "nothing to do".
			for _, a := range []forgetest.Answer{{Err: "rate limit\n", RC: 1}, {Err: "sign in\n", RC: 4}, {Out: "<html>"}, {Out: `{"a": 1}`}} {
				env := waitingForge(t, k, done)
				env.Fake.On(waitingList(k), a)
				expect(t, env, run(env, waitingArgs(k.repo)...), 1, "", "*")
				if got := env.ErrBuf.String(); !strings.HasPrefix(got, a.Err) || !strings.HasSuffix(got, noList) || strings.Contains(got, noWaiting) {
					t.Errorf("list answer %+v: stderr %q, want the forge's message, then %q", a, got, noList)
				}
			}
		})
	})
	t.Run("AC7 — one topic's dependencies cannot be read, another gives a line: exit 0", func(t *testing.T) {
		both(t, func(t *testing.T, k forgeKit) {
			// The unread topic is first, so the others are read after the failure.
			env := waitingForge(t, k, waitingTopic{5, []string{blockedL}, []string{"completed"}}, done, held)
			own := failComments(k, env, 5)
			expect(t, env, run(env, waitingArgs(k.repo)...), 0, "#7 unblock\n", own+noDeps(5))
		})
	})
	t.Run("AC7 — one topic's dependencies cannot be read, no line: exit 1", func(t *testing.T) {
		both(t, func(t *testing.T, k forgeKit) {
			env := waitingForge(t, k, waitingTopic{5, []string{blockedL}, []string{"completed"}}, held)
			own := failComments(k, env, 5)
			expect(t, env, run(env, waitingArgs(k.repo)...), 1, "", own+noDeps(5))
		})
	})
}
