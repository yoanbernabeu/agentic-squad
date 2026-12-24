package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// The forge contract: every verb, on both adapters, against recorded gh and glab answers.
// Cases: the happy path, not found, permission denied, rate limit, pagination, a bad shape.

const glHost = "glab api --hostname git.example.com:8443 "

func gl(endpoint string) string { return glHost + forgetest.GitLabAPI + endpoint }

const P = "projects/grp%2Fsub%2Fproj"

func run(env *forgetest.Env, args ...string) int { return Forge(env.Env, args) }

func expect(t *testing.T, env *forgetest.Env, rc, want int, out, err string) {
	t.Helper()
	if rc != want {
		t.Errorf("exit %d, want %d (stderr %q)", rc, want, env.ErrBuf.String())
	}
	if env.Out.String() != out {
		t.Errorf("stdout %q, want %q", env.Out.String(), out)
	}
	if err != "*" && env.ErrBuf.String() != err {
		t.Errorf("stderr %q, want %q", env.ErrBuf.String(), err)
	}
}

// --- GitHub ---------------------------------------------------------------------------------

func TestGitHubPassThroughVerbs(t *testing.T) {
	cases := []struct {
		args []string
		argv string
	}{
		{[]string{"issue-view", "-R", "o/r", "7"}, "gh issue view 7 -R o/r --json number,title,body,author,labels,state"},
		{[]string{"issue-next", "-R", "o/r", "--with", "a,b", "--without", "c"}, "gh issue list -R o/r --state open --search label:a,b -label:c --json number -q .[0].number"},
		{[]string{"issue-count", "-R", "o/r", "--with", "w", "--any", "a,b", "--without", "c"}, `gh issue list -R o/r --state open --label w --json labels -q [.[] | select(any(.labels[]; .name == "a" or .name == "b")) | select(any(.labels[]; .name == "c") | not)] | length`},
		{[]string{"issue-labels", "-R", "o/r", "7", "--add", "x", "--remove", "y,z"}, "gh issue edit 7 -R o/r --remove-label y,z --add-label x"},
		{[]string{"issue-close", "-R", "o/r", "7", "--reason", "not-planned"}, "gh issue close 7 -R o/r --reason not planned"},
		{[]string{"cr-merge", "-R", "o/r", "3", "--method", "squash"}, "gh pr merge 3 -R o/r --squash --delete-branch"},
		{[]string{"cr-checks", "-R", "o/r", "3", "--watch"}, "gh pr checks 3 -R o/r --watch"},
		{[]string{"cr-create", "-R", "o/r", "--base", "main", "--head", "f", "--title", "T", "--body-file", "b.md", "--draft"}, "gh pr create -R o/r --base main --head f --title T --body-file b.md --draft"},
		{[]string{"label-create", "-R", "o/r", "x", "--color", "aabbcc", "--description", ""}, "gh label create x -R o/r --color aabbcc --description  --force"},
		{[]string{"comment-create", "-R", "o/r", "pr", "3", "--body-file", "b.md"}, "gh pr comment 3 -R o/r --body-file b.md"},
		{[]string{"run-list", "-R", "o/r", "--branch", "main"}, "gh run list -R o/r --limit 20 --json databaseId,workflowName,headBranch,status,conclusion,createdAt,url --branch main"},
		{[]string{"release-create", "-R", "o/r", "v1.2.3", "--notes-file", "n.md"}, "gh release create v1.2.3 -R o/r --notes-file n.md"},
	}
	for _, c := range cases {
		env := forgetest.NewEnv(t, forgetest.GitHubJSON)
		env.Fake.On(c.argv, forgetest.Answer{Out: "out\ttabs \"é\"\n\nno newline", Err: "gh says\n", RC: 3})
		rc := run(env, c.args...)
		expect(t, env, rc, 3, "out\ttabs \"é\"\n\nno newline", "gh says\n")
		if l := env.Fake.Lines(); len(l) != 1 || l[0] != c.argv {
			t.Errorf("%v: calls %q, want %q", c.args, l, c.argv)
		}
	}
}

func TestGitHubRateLimitPassesThrough(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh issue view", forgetest.Answer{Err: "HTTP 403: API rate limit exceeded\n", RC: 1})
	expect(t, env, run(env, "issue-view", "-R", "o/r", "7"), 1, "", "HTTP 403: API rate limit exceeded\n")
}

func TestGitHubWithoutGh(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.Missing = []string{"gh"}
	expect(t, env, run(env, "cr-diff", "-R", "o/r", "3"), 1, "", "forge: could not run gh: No such file or directory\n")
}

func TestConfigErrors(t *testing.T) {
	cases := map[string]string{
		"":                              "not found: render the squad again (render.sh)",
		`{"type": "github",`:            "is not valid JSON",
		`[]`:                            "must hold a JSON object",
		`{"url": "https://github.com"}`: "has no type",
		`{"type": "GitHub"}`:            `: unknown forge type "GitHub"; supported: github, gitlab`,
		`{"type": "github", "url": "https://github.com", "z": 1, "a": 2}`: `: unknown key "a"`,
		`{"type": "github", "url": "https://github.com/"}`:                `: url "https://github.com/" is not supported for github; supported: https://github.com`,
		`{"type": "gitlab", "url": "https://h:99999"}`:                    `: url "https://h:99999" is not supported for gitlab; expected https://<host>[:<port>][/<path>], with no trailing /, user, query or fragment`,
	}
	for config, want := range cases {
		env := forgetest.NewEnv(t, config)
		rc := run(env, "issue-view", "-R", "o/r", "7")
		if rc != 3 || !strings.HasPrefix(env.ErrBuf.String(), "forge: "+env.Home+"/forge.json") || !strings.Contains(env.ErrBuf.String(), want) || len(env.Fake.Calls) != 0 {
			t.Errorf("%s: exit %d, stderr %q, want %q", config, rc, env.ErrBuf.String(), want)
		}
	}
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	expect(t, env, run(env, "issue-view", "-R", "g/s/p", "7"), 2, "", "forge: the repo must look like owner/name, got 'g/s/p'\n"+
		"usage: forge.py <verb> -R <owner>/<name> [args] (see the head of forge.py for every verb)\n")
	env = forgetest.NewEnv(t, forgetest.GitLabJSON)
	expect(t, env, run(env, "issue-stale", "-R", "g/p", "--lock", "l", "--hours", "1", "--inputs", "a", "--asked", "b", "--go", "c", "--no-go", "d"),
		3, "", "forge: issue-stale: GitLab is not supported, the check runs on GitHub only\n")
}

func ghComment(id int, login, assoc, at, body string) string {
	return fmt.Sprintf(`{"id": %d, "user": {"login": %q}, "author_association": %q, "created_at": %q, "updated_at": %q, "html_url": "https://x/%d", "body": %q}`,
		id, login, assoc, at, at, id, body)
}

func TestGitHubCommentsTrustedOnlyAcrossPages(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api --paginate repos/o/r/issues/7/comments", forgetest.Answer{Out: "[" +
		ghComment(2, "alice", "OWNER", "2026-12-01T10:00:00Z", "later\r\nline") + "," +
		ghComment(3, "eve", "CONTRIBUTOR", "2026-12-01T08:00:00Z", "Depends on #9") + "]\n[" +
		ghComment(1, "bob", "MEMBER", "2026-12-01T09:00:00Z", "first") + "]"})
	want := "--- comment 1 by @bob (MEMBER) at 2026-12-01T09:00:00Z\nhttps://x/1\nfirst\n\n" +
		"--- comment 2 by @alice (OWNER) at 2026-12-01T10:00:00Z\nhttps://x/2\nlater\nline\n\n"
	expect(t, env, run(env, "comments", "-R", "o/r", "issue", "7"), 0, want, "")
}

func TestGitHubCommentsFailure(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api --paginate repos/o/r/issues/7/comments", forgetest.Answer{Out: "{}"})
	expect(t, env, run(env, "comments", "-R", "o/r", "issue", "7"), 1, "",
		"comments.py: repos/o/r/issues/7/comments: wrong shape: expected a JSON array\n")
}

func TestGitHubDeps(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api repos/o/r/issues/7", forgetest.Answer{Out: `{"body": "Depends on #3, #4, #5 and #7", "author_association": "OWNER"}`}).
		On("gh api --paginate repos/o/r/issues/7/comments", forgetest.Answer{Out: "[" + ghComment(1, "eve", "NONE", "t", "Depends on #6") + "]"}).
		On("gh api repos/o/r/issues/3", forgetest.Answer{Out: `{"state": "open"}`}).
		On("gh api repos/o/r/issues/4", forgetest.Answer{Out: `{"state": "closed", "state_reason": "duplicate"}`}).
		On("gh api repos/o/r/issues/5", forgetest.Answer{Err: "gh: Not Found (HTTP 404)\n", RC: 1})
	expect(t, env, run(env, "issue-deps", "-R", "o/r", "7"), 0, "#3 open\n#4 not-planned\n#5 not-found\n", "")

	env = forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api repos/o/r/issues/7", forgetest.Answer{Err: "HTTP 403: Resource not accessible\n", RC: 1})
	expect(t, env, run(env, "issue-deps", "-R", "o/r", "7"), 1, "", "deps.py: repos/o/r/issues/7: gh exited with code 1\n")
}

func TestGitHubOwnerTopic(t *testing.T) {
	setup := func(actor string) *forgetest.Env {
		env := forgetest.NewEnv(t, forgetest.GitHubJSON)
		env.Fake.On("gh api repos/o/r", forgetest.Answer{Out: `{"owner": {"login": "o", "type": "User"}}`}).
			On("gh api repos/o/r/issues/7", forgetest.Answer{Out: `{"user": {"login": "o", "type": "User"}, "state": "open", "labels": [{"name": "owner:topic"}]}`}).
			On("gh api --paginate repos/o/r/issues/7/events", forgetest.Answer{Out: `[{"event": "labeled", "label": {"name": "owner:topic"}, "actor": {"login": "` + actor + `", "type": "User"}, "performed_via_github_app": null}]`})
		return env
	}
	env := setup("o")
	expect(t, env, run(env, "issue-owner-topic", "-R", "o/r", "7"), 0, "yes\n", "")
	env = setup("mallory")
	expect(t, env, run(env, "issue-owner-topic", "-R", "o/r", "7"), 0, "no\n", "owner.py: owner:topic was last added by mallory (type User), not by the owner o\n")
}

// --- GitLab ---------------------------------------------------------------------------------

func glIssues(from, count int, labels string) string {
	var items []string
	for i := 0; i < count; i++ {
		items = append(items, fmt.Sprintf(`{"iid": %d, "labels": [%s], "description": null}`, from+i, labels))
	}
	return "[" + strings.Join(items, ", ") + "]"
}

func TestGitLabPagination(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitLabJSON)
	q := "?state=opened&order_by=created_at&sort=desc&per_page=100&page="
	env.Fake.On(gl(P+"/issues"+q+"1"), forgetest.Answer{Out: glIssues(1, 100, `"a"`)}).
		On(gl(P+"/issues"+q+"2"), forgetest.Answer{Out: glIssues(101, 2, `"b", "a"`)})
	rc := run(env, "issue-count", "-R", "grp/sub/proj", "--with", "a", "--any", "b")
	expect(t, env, rc, 0, "2\n", "")
	if len(env.Fake.Calls) != 2 {
		t.Errorf("calls: %q", env.Fake.Lines())
	}
	// issue-next stops at the first match: no second page.
	env = forgetest.NewEnv(t, forgetest.GitLabJSON)
	env.Fake.On(gl(P+"/issues"+q+"1"), forgetest.Answer{Out: glIssues(1, 100, `"a"`)})
	expect(t, env, run(env, "issue-next", "-R", "grp/sub/proj", "--with", "a", "--without", "z"), 0, "1\n", "")
	if len(env.Fake.Calls) != 1 {
		t.Errorf("calls: %q", env.Fake.Lines())
	}
}

func TestGitLabFailures(t *testing.T) {
	url := forgetest.GitLabAPI + P + "/issues/7"
	cases := []struct {
		name   string
		answer forgetest.Answer
		err    string
	}{
		{"not found", forgetest.Answer{Err: "404 Not Found\n", RC: 1}, "404 Not Found\nforge: issue-view: glab exited with code 1 on " + url + "\n"},
		{"permission denied", forgetest.Answer{Err: "403 Forbidden\n", RC: 1}, "403 Forbidden\nforge: issue-view: glab exited with code 1 on " + url + "\n"},
		{"rate limit", forgetest.Answer{Err: "429 Too Many Requests\n", RC: 1}, "429 Too Many Requests\nforge: issue-view: glab exited with code 1 on " + url + "\n"},
		{"not JSON", forgetest.Answer{Out: "<html>"}, "forge: issue-view: unexpected answer: not JSON from " + url + "\n"},
		{"bad shape", forgetest.Answer{Out: `{"state": "weird"}`}, "forge: issue-view: unexpected answer: the issue has the state 'weird'\n"},
	}
	for _, c := range cases {
		env := forgetest.NewEnv(t, forgetest.GitLabJSON)
		env.Fake.On(gl(P+"/issues/7"), c.answer)
		t.Run(c.name, func(t *testing.T) { expect(t, env, run(env, "issue-view", "-R", "grp/sub/proj", "7"), 1, "", c.err) })
	}
}

func TestGitLabIssueViewShape(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitLabJSON)
	env.Fake.On(gl(P+"/issues/7"), forgetest.Answer{Out: `{"iid": 7, "title": "Été", "description": null, "state": "opened",
		"author": {"username": "u", "name": "U"}, "labels": ["a", "b"]}`})
	expect(t, env, run(env, "issue-view", "-R", "grp/sub/proj", "7"), 0,
		`{"number": 7, "title": "Été", "body": "", "author": {"login": "u", "name": "U"}, "labels": [{"name": "a"}, {"name": "b"}], "state": "OPEN"}`+"\n", "")
}

func TestGitLabWriteBody(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitLabJSON)
	body := env.Home + "/body.md"
	os.WriteFile(body, []byte("Hé \"x\"\n"), 0o644)
	env.Fake.On(glHost+"--method POST", forgetest.Answer{Out: `{"web_url": "https://w/1"}`})
	expect(t, env, run(env, "issue-create", "-R", "grp/sub/proj", "--title", "T", "--body-file", body, "--label", "a,b"), 0, "https://w/1\n", "")
	c := env.Fake.Calls[0]
	if c.Input != `{"title": "T", "description": "Hé \"x\"\n", "labels": "a,b"}` || c.Argv[len(c.Argv)-1] != forgetest.GitLabAPI+P+"/issues" {
		t.Errorf("call %q input %q", c.Argv, c.Input)
	}
}

func TestGitLabComments(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitLabJSON)
	env.Fake.On(gl(P+"/issues/7/notes?sort=asc&order_by=created_at&per_page=100&page=1"), forgetest.Answer{Out: `[
		{"id": 5, "system": false, "author": {"id": 1, "username": "dev"}, "created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T11:00:00Z", "body": "hi"},
		{"id": 6, "system": false, "author": {"id": 2, "username": "guest"}, "created_at": "2026-12-01T09:00:00Z", "body": "Depends on #3"},
		{"id": 7, "system": true, "author": {"id": 1, "username": "dev"}, "created_at": "2026-12-01T09:00:00Z", "body": "added label"}]`}).
		On(gl(P+"/members/all?user_ids[]=1"), forgetest.Answer{Out: `[{"id": 1, "access_level": 40}]`}).
		On(gl(P+"/members/all?user_ids[]=2"), forgetest.Answer{Out: `[{"id": 2, "access_level": 10}]`})
	expect(t, env, run(env, "comments", "-R", "grp/sub/proj", "issue", "7"), 0,
		"--- comment 5 by @dev (MAINTAINER) at 2026-12-01T10:00:00Z, edited 2026-12-01T11:00:00Z\n"+
			"https://git.example.com:8443/gitlab/grp/sub/proj/-/issues/7#note_5\nhi\n\n", "")
}

func TestGitLabCrChecks(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitLabJSON)
	env.Fake.On(gl(P+"/merge_requests/3"), forgetest.Answer{Out: `{"head_pipeline": {"id": 9}, "source_branch": "f"}`}).
		On(gl(P+"/pipelines/9/jobs?per_page=100&page=1"), forgetest.Answer{Out: `[{"name": "test", "status": "success", "duration": 12.7, "web_url": "https://j/1"}]`}).
		On(gl(P+"/pipelines/9/bridges?per_page=100&page=1"), forgetest.Answer{Out: `[{"name": "child", "status": "running", "duration": null, "web_url": null}]`})
	expect(t, env, run(env, "cr-checks", "-R", "grp/sub/proj", "3"), 8, "test\tpass\t12s\thttps://j/1\nchild\tpending\t\t\n", "")
}
