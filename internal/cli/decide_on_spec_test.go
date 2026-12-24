package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// decide_on_spec (#114), the forge helper's side: the mark of the issues a bot opens (criteria 3
// and 4) and issue-opened-by-owner (criterion 5), on GitHub and GitLab. The verbs' failures of
// the forge's calls are in the contract tables (issue-create.json, issue-body.json,
// issue-opened-by-owner.json); the option and the instructions are in internal/render.

const (
	openedMark = "<!-- factory:opened-by-bot -->"
	partMark   = "<!-- factory:part parent=7 piece=2 of=3 plan=99 sha256=bb -->"
)

// decideForge is one forge as these tests see it.
type decideForge struct {
	name, config, repo string
}

var decideForges = []decideForge{
	{"GitHub", forgetest.GitHubJSON, "o/r"},
	{"GitLab", forgetest.GitLabJSON, "grp/sub/proj"},
}

// decideEnv is an env with its own folder for temporary files, and the path of a body file
// holding text.
func decideEnv(t *testing.T, f decideForge, text string) (env *forgetest.Env, body, tmp string) {
	t.Helper()
	env, tmp = forgetest.NewEnv(t, f.config), t.TempDir()
	t.Setenv("TMPDIR", tmp)
	body = filepath.Join(env.Home, "body.md")
	mustWrite(t, body, text, 0o600)
	return env, body, tmp
}

// clean fails when the caller's file changed or a temporary file stayed.
func clean(t *testing.T, body, text, tmp string) {
	t.Helper()
	if got := readFile(t, body); got != text {
		t.Errorf("the caller's file changed: %q, was %q", got, text)
	}
	if left := forgetest.Leftovers(tmp); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

// sentBody is the body a write call sent: GitHub's --body-file (body is the caller's file, which
// the fake does not read), GitLab's description.
func (f decideForge) sentBody(t *testing.T, c forgetest.Call, body string) string {
	t.Helper()
	if f.name == "GitHub" {
		if c.Argv[len(c.Argv)-1] == body {
			return readFile(t, body)
		}
		return c.Input
	}
	var in struct{ Description *string }
	if err := json.Unmarshal([]byte(c.Input), &in); err != nil || in.Description == nil {
		t.Fatalf("no description in %q (%v)", c.Input, err)
	}
	return *in.Description
}

func TestIssueCreateMarksWhatABotOpens(t *testing.T) {
	for _, f := range decideForges {
		create := func(env *forgetest.Env, body string) int {
			return run(env, "issue-create", "-R", f.repo, "--title", "T", "--body-file", body)
		}
		answer := func(env *forgetest.Env, a forgetest.Answer) {
			env.Fake.On("gh issue create", a).On(glHost+"--method POST", a)
		}
		for _, c := range []struct{ name, text, want string }{
			{"one newline at the end", "Problem\n", "Problem\n\n" + openedMark + "\n"},
			{"no newline at the end", "Problem", "Problem\n\n" + openedMark + "\n"},
			{"several newlines at the end", "Problem\n\n\n\n", "Problem\n\n" + openedMark + "\n"},
			{"newlines and CRLF inside stay", "\nA\r\n\r\nB  \n\nC\n", "\nA\r\n\r\nB  \n\nC\n\n" + openedMark + "\n"},
			{"an empty file", "", openedMark + "\n"},
			{"text close to a mark", "factory:opened-by, <!-- factory:part of=3 -->, factory:part parent=7\n",
				"factory:opened-by, <!-- factory:part of=3 -->, factory:part parent=7\n\n" + openedMark + "\n"},
			{"marked", "Problem\n\n" + openedMark + "\n", "="},
			{"marked, no newline at the end", "Problem\n\n" + openedMark, "="},
			{"marked, CRLF", "Problem\r\n\r\n" + openedMark + "\r\n", "="},
			{"marked in a quote", "> " + openedMark + "\n\nProblem\n\n\n", "="},
			{"marked in a code block", "```\n" + openedMark + "\n```\n", "="},
			{"the mark's name in a sentence", "it says `factory:opened-by-bot` there", "="},
			{"a piece of a split topic", "Piece\n\n" + partMark + "\n", "="},
			{"a quoted piece, CRLF", "> " + partMark + "\r\n", "="},
		} {
			t.Run("AC3 — "+f.name+": "+c.name, func(t *testing.T) {
				env, body, tmp := decideEnv(t, f, c.text)
				answer(env, forgetest.Answer{Out: `{"web_url": "https://w/1"}`})
				if rc := create(env, body); rc != 0 || len(env.Fake.Calls) != 1 {
					t.Fatalf("exit %d, calls %q, stderr %q", rc, env.Fake.Lines(), env.ErrBuf)
				}
				want := c.want
				if want == "=" {
					want = c.text
				}
				call := env.Fake.Calls[0]
				if got := f.sentBody(t, call, body); got != want {
					t.Errorf("sent %q\nwant %q", got, want)
				}
				if line := forgetest.Line(call.Argv); f.name == "GitHub" && line != "gh issue create -R o/r --title T --body-file <input>" {
					t.Errorf("the call is %q, want a forge-split-*.md temporary file", line)
				}
				clean(t, body, c.text, tmp)
			})
		}
		t.Run("AC3 — "+f.name+": the temporary file goes when the forge fails or cannot start", func(t *testing.T) {
			env, body, tmp := decideEnv(t, f, "Problem\n")
			answer(env, forgetest.Answer{Err: "boom\n", RC: 1})
			if rc := create(env, body); rc != 1 || env.Out.String() != "" || len(env.Fake.Calls) != 1 ||
				f.sentBody(t, env.Fake.Calls[0], body) != "Problem\n\n"+openedMark+"\n" {
				t.Errorf("exit %d, stdout %q, calls %q", rc, env.Out, env.Fake.Lines())
			}
			clean(t, body, "Problem\n", tmp)
			env, body, tmp = decideEnv(t, f, "Problem\n")
			env.Fake.Missing = []string{"gh", "glab"}
			if rc := create(env, body); rc != 1 || env.Out.String() != "" || env.ErrBuf.String() == "" {
				t.Errorf("not installed: exit %d, stdout %q, stderr %q", rc, env.Out, env.ErrBuf)
			}
			clean(t, body, "Problem\n", tmp)
		})
		for verb, args := range map[string][]string{"AC3 — ": {"issue-create", "-R", f.repo, "--title", "T"}, "AC4 — ": {"issue-body", "-R", f.repo, "7"}} {
			t.Run(verb+f.name+": a body file that cannot be read stops "+args[0]+" before any call", func(t *testing.T) {
				env, _, tmp := decideEnv(t, f, "")
				for path, reason := range map[string]string{env.Home + "/none.md": "No such file or directory", env.Home: "Is a directory"} {
					env.Out.Reset()
					env.ErrBuf.Reset()
					expect(t, env, run(env, append(args, "--body-file", path)...), 1, "", "forge: "+args[0]+": cannot read "+path+": "+reason+"\n")
				}
				if len(env.Fake.Calls) != 0 || len(forgetest.Leftovers(tmp)) != 0 {
					t.Errorf("calls %q, temporary files %v", env.Fake.Lines(), forgetest.Leftovers(tmp))
				}
			})
		}
	}
}

func TestIssueBodyKeepsTheMark(t *testing.T) {
	for _, f := range decideForges {
		read, key := "gh issue view 7 -R o/r --json body", "body"
		if f.name == "GitLab" {
			read, key = gl(P+"/issues/7"), "description"
		}
		writes := func(env *forgetest.Env) []forgetest.Call {
			var out []forgetest.Call
			for _, c := range env.Fake.Calls {
				if l := forgetest.Line(c.Argv); l != read {
					out = append(out, c)
				}
			}
			return out
		}
		for _, c := range []struct {
			name      string
			current   any
			text      string
			markAdded bool
		}{
			{"the mark is added again", "Old\n\n" + openedMark + "\n", "New\n", true},
			{"marked with CRLF", "Old\r\n\r\n" + openedMark + "\r\n", "New", true},
			{"marked in a quote", "> " + openedMark, "New\n\n", true},
			{"marked in a code block", "```\n" + openedMark + "\n```\n", "New\n", true},
			{"a piece of a split topic", "Old\n\n" + partMark + "\n", "New\n", true},
			{"marked, an empty new text", openedMark, "", true},
			{"both marked", openedMark, "New\r\n" + openedMark + "\r\n\r\n", false},
			{"the new text is a piece's", openedMark, "New\n" + partMark, false},
			{"the owner's topic", "Old\n", "New\n\n\n", false},
			{"the owner's topic, no body", nil, "New\n", false},
			{"the owner's topic, an empty body", "", "New\n", false},
			{"the new text alone is marked", "Old\n", "New\n" + openedMark, false},
			{"text close to a mark", "factory:part parent=7, factory:opened-by", "New\n", false},
		} {
			t.Run("AC4 — "+f.name+": "+c.name, func(t *testing.T) {
				env, body, tmp := decideEnv(t, f, c.text)
				cur, _ := json.Marshal(map[string]any{key: c.current})
				env.Fake.On(read, forgetest.Answer{Out: string(cur)}).On("gh issue edit", forgetest.Answer{}).
					On(glHost+"--method PUT", forgetest.Answer{Out: `{"web_url": "https://w/7"}`})
				if rc := run(env, "issue-body", "-R", f.repo, "7", "--body-file", body); rc != 0 {
					t.Fatalf("exit %d, stderr %q", rc, env.ErrBuf)
				}
				w := writes(env)
				if len(env.Fake.Calls) != 2 || len(w) != 1 || forgetest.Line(env.Fake.Calls[0].Argv) != read {
					t.Fatalf("calls %q, want the read of the current body, then one write", env.Fake.Lines())
				}
				want := c.text
				if c.markAdded {
					if want = strings.TrimRight(c.text, "\n"); want != "" {
						want += "\n\n"
					}
					want += openedMark + "\n"
				}
				if got := f.sentBody(t, w[0], body); got != want {
					t.Errorf("sent %q\nwant %q", got, want)
				}
				clean(t, body, c.text, tmp)
			})
		}
		t.Run("AC4 — "+f.name+": a current body that cannot be read writes nothing", func(t *testing.T) {
			for name, a := range map[string]forgetest.Answer{
				"the call fails": {Err: "HTTP 500\n", RC: 1}, "no JSON": {Out: "<html>"}, "no answer": {}, "a list": {Out: "[]"},
				"no body": {Out: `{"title": "T"}`}, "a number": {Out: `{"` + key + `": 7}`}, "an object": {Out: `{"` + key + `": {}}`},
			} {
				env, body, tmp := decideEnv(t, f, "New\n")
				env.Fake.On(read, a).On("gh issue edit", forgetest.Answer{}).On(glHost+"--method PUT", forgetest.Answer{Out: `{"web_url": "https://w/7"}`})
				rc := run(env, "issue-body", "-R", f.repo, "7", "--body-file", body)
				if rc != 1 || env.Out.String() != "" || !strings.Contains("\n"+env.ErrBuf.String(), "\nforge: issue-body: ") || len(writes(env)) != 0 {
					t.Errorf("%s: exit %d, stdout %q, stderr %q, calls %q", name, rc, env.Out, env.ErrBuf, env.Fake.Lines())
				}
				clean(t, body, "New\n", tmp)
			}
		})
		t.Run("AC4 — "+f.name+": the temporary file goes when the write fails", func(t *testing.T) {
			env, body, tmp := decideEnv(t, f, "New\n")
			env.Fake.On(read, forgetest.Answer{Out: `{"` + key + `": "` + openedMark + `"}`}).
				On("gh issue edit", forgetest.Answer{Err: "boom\n", RC: 1}).On(glHost+"--method PUT", forgetest.Answer{Err: "boom\n", RC: 1})
			rc := run(env, "issue-body", "-R", f.repo, "7", "--body-file", body)
			if w := writes(env); rc != 1 || env.Out.String() != "" || len(w) != 1 || f.sentBody(t, w[0], body) != "New\n\n"+openedMark+"\n" {
				t.Errorf("exit %d, stdout %q, calls %q", rc, env.Out, env.Fake.Lines())
			}
			clean(t, body, "New\n", tmp)
		})
	}
}

// --- issue-opened-by-owner ------------------------------------------------------------------

const decideSince = "2026-12-20T10:00:00Z"

type obj = map[string]any

// ownersTopic is the forge's answers for an open topic the owner opened after decideSince.
func (f decideForge) ownersTopic() (repo, issue obj) {
	if f.name == "GitHub" {
		return obj{"owner": obj{"login": "alice", "type": "User"}},
			obj{"number": 12, "state": "open", "user": obj{"login": "alice", "type": "User"}, "body": "My idea", "created_at": "2026-12-21T09:00:00Z",
				"labels": []any{obj{"name": "factory:intake"}}}
	}
	return obj{"id": 1, "namespace": obj{"kind": "user"}, "owner": obj{"id": 11, "username": "alice"}},
		obj{"iid": 12, "state": "opened", "author": obj{"id": 11, "username": "alice"}, "description": "My idea",
			"created_at": "2026-12-21T09:00:00.000Z", "labels": []any{"factory:intake"}}
}

func (f decideForge) reads() (repo, issue string) {
	if f.name == "GitHub" {
		return "gh api repos/o/r", "gh api repos/o/r/issues/12"
	}
	return gl(P), gl(P + "/issues/12")
}

// openedByOwner runs the verb on the topic as change leaves it; every call must be one of the two
// reads: nothing is written, and no label or event is asked for.
func (f decideForge) openedByOwner(t *testing.T, since string, change func(repo, issue obj)) (int, string, string) {
	t.Helper()
	env := forgetest.NewEnv(t, f.config)
	mustWrite(t, filepath.Join(env.Home, "decide-on-spec-since"), since, 0o644)
	repo, issue := f.ownersTopic()
	change(repo, issue)
	r, i := f.reads()
	rj, _ := json.Marshal(repo)
	ij, _ := json.Marshal(issue)
	env.Fake.On(r, forgetest.Answer{Out: string(rj)}).On(i, forgetest.Answer{Out: string(ij)})
	rc := run(env, "issue-opened-by-owner", "-R", f.repo, "12")
	for _, l := range env.Fake.Lines() {
		if l != r && l != i {
			t.Errorf("another call than the two reads: %q", l)
		}
	}
	return rc, env.Out.String(), env.ErrBuf.String()
}

type topicChange struct {
	name   string
	change func(repo, issue obj)
}

// setIssue is a change of one field of the issue; without removes it.
func setIssue(name, key string, v any) topicChange {
	return topicChange{name, func(_, i obj) { i[key] = v }}
}
func without(name, key string) topicChange {
	return topicChange{name, func(_, i obj) { delete(i, key) }}
}

func TestIssueOpenedByOwner(t *testing.T) {
	yes, no, bad := map[string][]topicChange{}, map[string][]topicChange{}, map[string][]topicChange{}
	yes["GitHub"] = []topicChange{
		{"the owner's topic", func(_, _ obj) {}},
		setIssue("a null body", "body", nil),
		setIssue("an empty body", "body", ""),
		setIssue("performed_via_github_app is null", "performed_via_github_app", nil),
		setIssue("one second after the option", "created_at", "2026-12-20T10:00:01Z"),
		setIssue("owner:topic changes nothing", "labels", []any{obj{"name": "owner:topic"}}),
		without("no labels in the answer", "labels"),
		setIssue("labels of another shape", "labels", "x"),
	}
	no["GitHub"] = []topicChange{
		{"an organisation's repo", func(r, _ obj) { r["owner"] = obj{"login": "acme", "type": "Organization"} }},
		{"an organisation with the author's login", func(r, _ obj) { r["owner"].(obj)["type"] = "Organization" }},
		setIssue("a closed issue", "state", "closed"),
		setIssue("a pull request", "pull_request", obj{"url": "https://x"}),
		setIssue("a member or a stranger", "user", obj{"login": "bob", "type": "User"}),
		setIssue("a dedicated bot account", "user", obj{"login": "alice-bot", "type": "User"}),
		setIssue("logins are compared exactly", "user", obj{"login": "Alice", "type": "User"}),
		setIssue("an author of type Bot", "user", obj{"login": "alice", "type": "Bot"}),
		setIssue("created by an app", "performed_via_github_app", obj{"id": 1, "slug": "x"}),
		setIssue("at the very time of the option", "created_at", decideSince),
		setIssue("before the option", "created_at", "2026-12-20T09:59:59Z"),
		{"another person's topic labelled owner:topic", func(_, i obj) {
			i["user"], i["labels"] = obj{"login": "bob", "type": "User"}, []any{obj{"name": "owner:topic"}}
		}},
	}
	bad["GitHub"] = []topicChange{
		{"no owner", func(r, _ obj) { delete(r, "owner") }},
		{"no owner.login", func(r, _ obj) { delete(r["owner"].(obj), "login") }},
		{"no owner.type", func(r, _ obj) { delete(r["owner"].(obj), "type") }},
		setIssue("a null user", "user", nil),
		setIssue("no user.login", "user", obj{"type": "User"}),
		setIssue("no user.type", "user", obj{"login": "alice"}),
		without("no body", "body"),
		setIssue("a body that is a number", "body", 7),
	}
	yes["GitLab"] = []topicChange{
		{"the owner's topic", func(_, _ obj) {}},
		setIssue("a null description", "description", nil),
		setIssue("an empty description", "description", ""),
		setIssue("no fraction", "created_at", "2026-12-20T10:00:01Z"),
		setIssue("a fraction of a second after", "created_at", "2026-12-20T10:00:00.001Z"),
		setIssue("later, east of UTC", "created_at", "2026-12-20T12:00:00.500+02:00"),
		setIssue("later, west of UTC, on an earlier wall clock", "created_at", "2026-12-20T05:30:00.000-05:00"),
		setIssue("owner:topic changes nothing", "labels", []any{"owner:topic"}),
		without("no labels in the answer", "labels"),
		setIssue("labels of another shape", "labels", "x"),
	}
	no["GitLab"] = []topicChange{
		{"a group's repo", func(r, _ obj) {
			r["namespace"].(obj)["kind"] = "group"
			delete(r, "owner")
		}},
		setIssue("a closed issue", "state", "closed"),
		setIssue("a member or a stranger", "author", obj{"id": 12, "username": "bob"}),
		setIssue("a dedicated bot account", "author", obj{"id": 13, "username": "alice-bot"}),
		setIssue("the same username, another id", "author", obj{"id": 12, "username": "alice"}),
		setIssue("the same id, another username", "author", obj{"id": 11, "username": "Alice"}),
		setIssue("at the very time of the option", "created_at", "2026-12-20T10:00:00.000Z"),
		setIssue("at the very time of the option, with an offset", "created_at", "2026-12-20T12:00:00.000+02:00"),
		setIssue("a fraction of a second before", "created_at", "2026-12-20T09:59:59.999Z"),
		setIssue("before, on a later wall clock", "created_at", "2026-12-20T11:59:59.999+02:00"),
	}
	bad["GitLab"] = []topicChange{
		{"no namespace", func(r, _ obj) { delete(r, "namespace") }},
		{"no namespace.kind", func(r, _ obj) { delete(r["namespace"].(obj), "kind") }},
		{"no owner", func(r, _ obj) { delete(r, "owner") }},
		{"no owner id", func(r, _ obj) { delete(r["owner"].(obj), "id") }},
		{"no owner username", func(r, _ obj) { delete(r["owner"].(obj), "username") }},
		setIssue("a null author", "author", nil),
		setIssue("no author id", "author", obj{"username": "alice"}),
		setIssue("no author username", "author", obj{"id": 11}),
		without("no description", "description"),
		setIssue("a description that is a number", "description", 7),
	}
	for _, f := range decideForges {
		key := map[string]string{"GitHub": "body", "GitLab": "description"}[f.name]
		for name, body := range map[string]string{
			"a bot's issue": "Opportunity\n\n" + openedMark + "\n", "a mark with CRLF": "A\r\n\r\n" + openedMark + "\r\nB", "a quoted mark": "> " + openedMark,
			"a mark in a code block": "```\n" + openedMark + "\n```", "the mark's name in a sentence": "about factory:opened-by-bot",
			"a piece of a split topic": "Piece\n\n" + partMark + "\n", "a quoted piece": "> " + partMark,
		} {
			no[f.name] = append(no[f.name], setIssue(name, key, body))
		}
		bad[f.name] = append(bad[f.name], without("no state", "state"), without("no created_at", "created_at"), setIssue("a null created_at", "created_at", nil),
			setIssue("a created_at that is no time", "created_at", "yesterday"), setIssue("a created_at that is a number", "created_at", 1797843600))

		for _, c := range yes[f.name] {
			t.Run("AC5 — "+f.name+": yes: "+c.name, func(t *testing.T) {
				if rc, out, errs := f.openedByOwner(t, decideSince+"\n", c.change); rc != 0 || out != "yes\n" {
					t.Errorf("exit %d, stdout %q, stderr %q, want yes", rc, out, errs)
				}
			})
		}
		for _, c := range no[f.name] {
			t.Run("AC5 — "+f.name+": no: "+c.name, func(t *testing.T) {
				if rc, out, errs := f.openedByOwner(t, decideSince+"\n", c.change); rc != 0 || out != "no\n" || strings.TrimSpace(errs) == "" {
					t.Errorf("exit %d, stdout %q, stderr %q, want no and its reason on stderr", rc, out, errs)
				}
			})
		}
		failed := func(t *testing.T, name string, rc int, out, errs string) {
			t.Helper()
			if rc != 1 || out != "" || strings.TrimSpace(errs) == "" {
				t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 1, nothing on stdout and a reason", name, rc, out, errs)
			}
		}
		for _, c := range bad[f.name] {
			t.Run("AC5 — "+f.name+": exit 1: "+c.name, func(t *testing.T) {
				rc, out, errs := f.openedByOwner(t, decideSince+"\n", c.change)
				failed(t, c.name, rc, out, errs)
			})
		}
		t.Run("AC5 — "+f.name+": exit 1: a read that fails or is no JSON object", func(t *testing.T) {
			r, i := f.reads()
			for name, a := range map[string]forgetest.Answer{"fails": {Err: "HTTP 404\n", RC: 1}, "no sign-in": {Err: "auth\n", RC: 4}, "no JSON": {Out: "<html>"}, "empty": {}, "a list": {Out: "[]"}} {
				for _, broken := range []string{r, i} {
					env := forgetest.NewEnv(t, f.config)
					mustWrite(t, filepath.Join(env.Home, "decide-on-spec-since"), decideSince+"\n", 0o644)
					repo, issue := f.ownersTopic()
					rj, _ := json.Marshal(repo)
					ij, _ := json.Marshal(issue)
					env.Fake.On(r, forgetest.Answer{Out: string(rj)}).On(i, forgetest.Answer{Out: string(ij)}).On(broken, a)
					rc := run(env, "issue-opened-by-owner", "-R", f.repo, "12")
					failed(t, name+" on "+broken, rc, env.Out.String(), env.ErrBuf.String())
				}
			}
			env := forgetest.NewEnv(t, f.config)
			mustWrite(t, filepath.Join(env.Home, "decide-on-spec-since"), decideSince+"\n", 0o644)
			env.Fake.Missing = []string{"gh", "glab"}
			rc := run(env, "issue-opened-by-owner", "-R", f.repo, "12")
			failed(t, "not installed", rc, env.Out.String(), env.ErrBuf.String())
		})
		t.Run("AC5 — "+f.name+": decide-on-spec-since missing or malformed, no call", func(t *testing.T) {
			for name, text := range map[string]string{"missing": "-", "empty": "", "a word": "yesterday\n", "a date": "2026-12-20\n", "a space for the T": "2026-12-20 10:00:00Z\n",
				"an offset": "2026-12-20T10:00:00+00:00\n", "a fraction": "2026-12-20T10:00:00.5Z\n", "no such date": "2026-13-40T10:00:00Z\n",
				"two lines": decideSince + "\n" + decideSince + "\n", "text before": "since " + decideSince + "\n"} {
				env := forgetest.NewEnv(t, f.config)
				path := env.Home + "/decide-on-spec-since"
				if text != "-" {
					mustWrite(t, path, text, 0o644)
				}
				rc := run(env, "issue-opened-by-owner", "-R", f.repo, "12")
				want := "forge: issue-opened-by-owner: " + path + " cannot be read: render the squad again (render.sh)\n"
				if rc != 1 || env.Out.String() != "" || env.ErrBuf.String() != want || len(env.Fake.Calls) != 0 {
					t.Errorf("%s: exit %d, stdout %q, stderr %q, calls %q\nwant exit 1, %q", name, rc, env.Out, env.ErrBuf, env.Fake.Lines(), want)
				}
			}
		})
	}
}

// What the render writes is what the helper reads: a home rendered with the option on answers
// yes for the owner's next topic, and no for one opened before.
func TestTheRenderedHomeSaysWhoOpenedATopic(t *testing.T) {
	t.Run("AC6 — the recorded time is the one issue-opened-by-owner compares with", func(t *testing.T) {
		kit := t.TempDir()
		for _, d := range []string{"squad", "templates"} {
			must(t, os.Symlink(filepath.Join(kitRoot(t), d), filepath.Join(kit, d)))
		}
		mustWrite(t, filepath.Join(kit, "bin", "squad"), "binary", 0o755)
		cl := profileClone(t, profile)
		writeFile(t, filepath.Join(cl, ".factory", "policy.yaml"), "always:\n  - id: product-go-no-go\n    decide_on_spec: true\n")
		home := filepath.Join(t.TempDir(), "home")
		var out, errb bytes.Buffer
		if rc := Render(RenderArgs{Project: cl, Out: home, Source: kit}, &out, &errb); rc != 0 {
			t.Fatalf("render: exit %d, %s", rc, errb.String())
		}
		since := filepath.Join(home, "decide-on-spec-since")
		if !exists(since) {
			t.Fatal("the render wrote no decide-on-spec-since")
		}
		for at, want := range map[time.Duration]string{time.Hour: "yes\n", -time.Hour: "no\n"} {
			created := time.Now().UTC().Add(at).Format("2006-01-02T15:04:05Z")
			rc, got, errs := decideForges[0].openedByOwner(t, readFile(t, since), func(_, i obj) { i["created_at"] = created })
			if rc != 0 || got != want {
				t.Errorf("created %v from now: exit %d, stdout %q, stderr %q, want %q", at, rc, got, errs, want)
			}
		}
	})
}
