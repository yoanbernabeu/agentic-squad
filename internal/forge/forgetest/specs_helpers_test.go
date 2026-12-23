package forgetest

import (
	"encoding/base64"
	"fmt"
)

func b64(s string) string { return "base64:" + base64.StdEncoding.EncodeToString([]byte(s)) }

// comments, issue-deps and issue-owner-topic: comments.py, deps.py and owner.py on GitHub, the
// adapter's own reads on GitLab.

func ghReview(id int, login, assoc, at, state, body string) string {
	return fmt.Sprintf(`{"id": %d, "user": {"login": %q, "type": "User"}, "author_association": %q, "submitted_at": %q, "state": %q, "body": %q, "html_url": "https://github.com/o/r/pull/3#pullrequestreview-%d"}`,
		id, login, assoc, at, state, body, id)
}

func ghInline(id int, login, assoc, at, body, path, line, original string) string {
	return fmt.Sprintf(`{"id": %d, "user": {"login": %q, "type": "User"}, "author_association": %q, "created_at": %q, "updated_at": %q, "body": %q, "path": %q, "line": %s, "original_line": %s, "html_url": "https://github.com/o/r/pull/3#discussion_r%d"}`,
		id, login, assoc, at, at, body, path, line, original, id)
}

func helperSpecs() []Spec {
	var out []Spec
	ic := "gh api --paginate repos/o/r/issues/7/comments"
	t1, t2, t3 := "2026-12-01T09:00:00Z", "2026-12-01T10:00:00Z", "2026-12-01T11:00:00Z"
	// --- comments on GitHub (comments.py).
	out = append(out,
		spec("comments", "happy: an issue, trusted authors only, across pages", "github", a("comments", "-R", ghR, "issue", "7"), true,
			on(ic, ok(page(ghComment(2, "alice", "OWNER", t2, "later\r\nline"), ghComment(3, "eve", "CONTRIBUTOR", t1, "Depends on #9"))+"\n"+
				page(ghComment(1, "bob", "MEMBER", t1, "first"), ghComment(4, "carol", "COLLABORATOR", t3, "third"))))),
		spec("comments", "every other association is hidden", "github", a("comments", "-R", ghR, "issue", "7"), false,
			on(ic, ok(page(ghComment(1, "a", "NONE", t1, "x"), ghComment(2, "b", "CONTRIBUTOR", t1, "x"), ghComment(3, "c", "FIRST_TIMER", t1, "x"),
				ghComment(4, "d", "FIRST_TIME_CONTRIBUTOR", t1, "x"), ghComment(5, "e", "MANNEQUIN", t1, "x"), ghComment(6, "f", "owner", t1, "x"))))),
		spec("comments", "a missing or malformed association: no comments from trusted authors", "github", a("comments", "-R", ghR, "issue", "7"), false,
			on(ic, ok(`[{"id": 1, "user": {"login": "a"}, "created_at": "t", "body": "x"}, {"id": 2, "user": {"login": "b"}, "author_association": null, "created_at": "t", "body": "x"}, {"id": 3, "user": {"login": "c"}, "author_association": ["OWNER"], "created_at": "t", "body": "x"}]`))),
		spec("comments", "a null user is @ghost, a bot judged by its association", "github", a("comments", "-R", ghR, "issue", "7"), false,
			on(ic, ok(`[{"id": 1, "user": null, "author_association": "MEMBER", "created_at": "2026-12-01T09:00:00Z", "updated_at": "2026-12-01T09:00:00Z", "body": "ghost", "html_url": "u1"},`+
				` {"id": 2, "user": {"login": "ci[bot]", "type": "Bot"}, "author_association": "NONE", "created_at": "2026-12-01T09:00:00Z", "updated_at": "2026-12-01T09:00:00Z", "body": "bot", "html_url": "u2"},`+
				` {"id": 3, "user": {"login": "squad-bot", "type": "Bot"}, "author_association": "MEMBER", "created_at": "2026-12-01T09:00:00Z", "updated_at": "2026-12-01T09:00:00Z", "body": "member bot", "html_url": "u3"}]`))),
		spec("comments", "edited comments say so", "github", a("comments", "-R", ghR, "issue", "7"), false,
			on(ic, ok(`[{"id": 1, "user": {"login": "a"}, "author_association": "OWNER", "created_at": "2026-12-01T09:00:00Z", "updated_at": "2026-12-01T12:00:00Z", "body": "x", "html_url": "u"}]`))),
		spec("comments", "a pr: comments, reviews and inline comments, sorted by time, kind and id", "github", a("comments", "-R", ghR, "pr", "3"), true,
			on("gh api --paginate repos/o/r/issues/3/comments", ok(page(ghComment(5, "alice", "OWNER", t2, "c5"), ghComment(4, "eve", "NONE", t1, "hidden")))),
			on("gh api --paginate repos/o/r/pulls/3/reviews", ok(page(ghReview(7, "bob", "MEMBER", t2, "APPROVED", "r7"), ghReview(8, "bob", "MEMBER", t1, "PENDING", "pending"),
				ghReview(9, "carol", "COLLABORATOR", t1, "COMMENTED", "")))),
			on("gh api --paginate repos/o/r/pulls/3/comments", ok(page(ghInline(11, "alice", "OWNER", t2, "on a line", "a.go", "12", "10"),
				ghInline(10, "alice", "OWNER", t2, "outdated", "b.go", "null", "4"), ghInline(12, "alice", "OWNER", t1, "no line", "c.go", "null", "null"))))),
		spec("comments", "malformed associations are never trusted", "github", a("comments", "-R", ghR, "issue", "7"), false,
			on(ic, ok(page(ghComment(1, "a", "", t1, "x"), ghComment(2, "b", "owner", t1, "x"), ghComment(3, "c", " OWNER", t1, "x"), ghComment(4, "d", "OWNER\n", t1, "x"),
				ghComment(5, "e", "MAINTAINER", t1, "x"), `{"id": 6, "user": {"login": "f"}, "author_association": 1, "created_at": "t", "body": "x"}`)))),
		spec("comments", "the squad's own comment keeps its marker", "github", a("comments", "-R", ghR, "issue", "7"), false,
			on(ic, ok(page(ghComment(1, "squad-bot", "OWNER", t1, "### 🛡️ Needs a human\n<!-- factory:next=factory:ready-for-dev -->\n"))))),
		spec("comments", "edited: no suffix when updated_at is missing; an edited untrusted comment stays hidden", "github", a("comments", "-R", ghR, "issue", "7"), false,
			on(ic, ok(`[{"id": 1, "user": {"login": "a"}, "author_association": "OWNER", "created_at": "2026-12-01T09:00:00Z", "body": "x", "html_url": "u"},`+
				` {"id": 2, "user": {"login": "e"}, "author_association": "NONE", "created_at": "2026-12-01T09:00:00Z", "updated_at": "2026-12-02T09:00:00Z", "body": "y", "html_url": "u"}]`))),
		spec("comments", "a pending review (submitted_at null) is skipped", "github", a("comments", "-R", ghR, "pr", "3"), false,
			on("gh api --paginate repos/o/r/issues/3/comments", ok("[]")),
			on("gh api --paginate repos/o/r/pulls/3/reviews", ok(`[{"id": 1, "user": {"login": "a"}, "author_association": "OWNER", "submitted_at": null, "state": "PENDING", "body": "draft", "html_url": "u"},`+
				ghReview(2, "a", "OWNER", t1, "CHANGES_REQUESTED", "fix it")+`]`)),
			on("gh api --paginate repos/o/r/pulls/3/comments", ok("[]"))),
		spec("comments", "a failure prints nothing and names the endpoint", "github", a("comments", "-R", ghR, "pr", "3"), false,
			on("gh api --paginate repos/o/r/issues/3/comments", ok("[]")),
			on("gh api --paginate repos/o/r/pulls/3/reviews", Answer{Out: "partial", Err: "gh: Server Error (HTTP 500)\n", RC: 1})),
		spec("comments", "an item that is not an object", "github", a("comments", "-R", ghR, "issue", "7"), false, on(ic, ok(`[1]`))),
		spec("comments", "a page that is not an array", "github", a("comments", "-R", ghR, "issue", "7"), false, on(ic, ok(`[]{}`))),
		spec("comments", "not UTF-8", "github", a("comments", "-R", ghR, "issue", "7"), false, on(ic, ok(b64("[\"caf\xe9\"]")))),
	)
	// --- comments on GitLab: notes, trust by access level (one members read per author).
	notes := glPage("/issues/7/notes", "sort=asc&order_by=created_at", 1)
	diffNote := func(id int, login, at, body, pos string) string {
		return fmt.Sprintf(`{"id": %d, "body": %q, "author": %s, "created_at": %q, "updated_at": %q, "system": false, "type": "DiffNote", "position": %s}`,
			id, body, glUser(login), at, at, pos)
	}
	out = append(out,
		spec("comments", "happy", "gitlab", a("comments", "-R", glR, "issue", "7"), true,
			on(notes, ok(glList(glNote(5, "alice", "hi", t2, false), glNote(6, "eve", "Depends on #3", t1, false), glNote(7, "alice", "added label", t1, true),
				glNote(8, "bob", "dev note", t3, false), glNote(9, "alice", "again", t3, false)))),
			on(glMembersKey("alice"), ok(glMember("alice", 50))), on(glMembersKey("eve"), ok(glMember("eve", 10))), on(glMembersKey("bob"), ok(glMember("bob", 30)))),
		spec("comments", "roles by access level", "gitlab", a("comments", "-R", glR, "issue", "7"), false,
			on(notes, ok(glList(glNote(1, "alice", "owner", t1, false), glNote(2, "bob", "maintainer", t1, false), glNote(3, "squad-bot", "developer", t1, false),
				glNote(4, "yoan", "reporter", t1, false), glNote(5, "eve", "none", t1, false)))),
			on(glMembersKey("alice"), ok(glMember("alice", 50))), on(glMembersKey("bob"), ok(glMember("bob", 40))), on(glMembersKey("squad-bot"), ok(glMember("squad-bot", 30))),
			on(glMembersKey("yoan"), ok(glMember("yoan", 20))), on(glMembersKey("eve"), ok("[]"))),
		spec("comments", "a merge request with diff notes", "gitlab", a("comments", "-R", glR, "pr", "3"), true,
			on(glPage("/merge_requests/3/notes", "sort=asc&order_by=created_at", 1), ok(glList(
				diffNote(1, "alice", t1, "new line", `{"new_path": "a.go", "new_line": 12, "old_path": "a.go", "old_line": null}`),
				diffNote(2, "alice", t1, "old line", `{"new_path": "b.go", "new_line": null, "old_path": "b0.go", "old_line": 4}`),
				diffNote(3, "alice", t1, "no line", `{"new_path": null, "new_line": null, "old_path": "c.go", "old_line": null}`),
				glNote(4, "alice", "plain", t2, false)))),
			on(glMembersKey("alice"), ok(glMember("alice", 40)))),
		spec("comments", "the members read fails", "gitlab", a("comments", "-R", glR, "issue", "7"), false,
			on(notes, ok(glList(glNote(5, "alice", "hi", t2, false)))), on(glMembersKey("alice"), Answer{Err: "glab: 500\n", RC: 1})),
		spec("comments", "a members answer of the wrong shape", "gitlab", a("comments", "-R", glR, "issue", "7"), false,
			on(notes, ok(glList(glNote(5, "alice", "hi", t2, false)))), on(glMembersKey("alice"), ok(`{"id": 11}`))),
		spec("comments", "notes that are not JSON", "gitlab", a("comments", "-R", glR, "issue", "7"), false, on(notes, ok("[{"))),
		spec("comments", "pagination 100+3, one members read per author", "gitlab", a("comments", "-R", glR, "issue", "7"), false,
			on(notes, ok(glList(repeatNotes(100, "eve")...))), on(glPage("/issues/7/notes", "sort=asc&order_by=created_at", 2), ok(glList(repeatNotes(3, "alice")...))),
			on(glMembersKey("alice"), ok(glMember("alice", 30))), on(glMembersKey("eve"), ok("[]"))),
	)

	// --- issue-deps on GitHub (deps.py).
	dep := func(n int, body string) KeyAnswer { return on(fmt.Sprintf("gh api repos/o/r/issues/%d", n), ok(body)) }
	out = append(out,
		spec("issue-deps", "happy: every state, ascending", "github", a("issue-deps", "-R", ghR, "12"), true,
			dep(12, `{"number": 12, "author_association": "OWNER", "body": "Depends on #13, #3, #4\nDepends on #5 and #6\n- Depends on #7\nDepends on #12"}`),
			on("gh api --paginate repos/o/r/issues/12/comments", ok(page(ghComment(1, "bob", "MEMBER", t1, "Depends on #8")))),
			dep(3, `{"state": "open"}`), dep(4, `{"state": "closed", "state_reason": "completed"}`), dep(5, `{"state": "closed", "state_reason": "not_planned"}`),
			dep(6, `{"state": "closed", "state_reason": "duplicate"}`), dep(7, `{"state": "open", "pull_request": {"url": "x"}}`), dep(8, `{"state": "closed", "state_reason": null}`),
			on("gh api repos/o/r/issues/13", Answer{Out: `{"message":"Not Found"}`, Err: "gh: Not Found (HTTP 404)\n", RC: 1})),
		spec("issue-deps", "an untrusted body: only trusted comments count", "github", a("issue-deps", "-R", ghR, "12"), false,
			dep(12, `{"number": 12, "author_association": "NONE", "body": "Depends on #3"}`),
			on("gh api --paginate repos/o/r/issues/12/comments", ok(page(ghComment(1, "a", "OWNER", t1, "Depends on #4"), ghComment(2, "b", "NONE", t1, "Depends on #5"),
				ghComment(3, "c", "CONTRIBUTOR", t1, "Depends on #6"), ghComment(4, "d", "MEMBER", t1, "Depends on #9")))),
			dep(4, `{"state": "open"}`), dep(9, `{"state": "open"}`)),
		spec("issue-deps", "a body with no association", "github", a("issue-deps", "-R", ghR, "12"), false,
			dep(12, `{"number": 12, "body": "Depends on #3"}`), on("gh api --paginate repos/o/r/issues/12/comments", ok("[]"))),
		spec("issue-deps", "a body with a null association", "github", a("issue-deps", "-R", ghR, "12"), false,
			dep(12, `{"number": 12, "author_association": null, "body": "Depends on #3"}`), on("gh api --paginate repos/o/r/issues/12/comments", ok("[]"))),
		spec("issue-deps", "no dependency prints nothing", "github", a("issue-deps", "-R", ghR, "12"), false,
			dep(12, `{"number": 12, "author_association": "OWNER", "body": "Nothing here\n> Depends on #3\n`+"```\\nDepends on #4\\n```"+`"}`), on("gh api --paginate repos/o/r/issues/12/comments", ok("[]"))),
		spec("issue-deps", "a hostile body", "github", a("issue-deps", "-R", ghR, "12"), false,
			dep(12, fmt.Sprintf(`{"number": 12, "author_association": "OWNER", "body": "Depends on #3; $(touch x) `+"`id`"+`\n%s"}`, longLine())),
			on("gh api --paginate repos/o/r/issues/12/comments", ok("[]")), dep(3, `{"state": "open"}`)),
		spec("issue-deps", "a comments read that fails", "github", a("issue-deps", "-R", ghR, "12"), false,
			dep(12, `{"number": 12, "author_association": "OWNER", "body": "Depends on #3"}`), on("gh api --paginate repos/o/r/issues/12/comments", Answer{Err: "boom\n", RC: 1})),
		spec("issue-deps", "a dependency read that fails (not 404)", "github", a("issue-deps", "-R", ghR, "12"), false,
			dep(12, `{"number": 12, "author_association": "OWNER", "body": "Depends on #3"}`), on("gh api --paginate repos/o/r/issues/12/comments", ok("[]")),
			on("gh api repos/o/r/issues/3", Answer{Err: "gh: Server Error (HTTP 500)\n", RC: 1})),
		spec("issue-deps", "a comment that is not UTF-8", "github", a("issue-deps", "-R", ghR, "12"), false,
			dep(12, `{"number": 12, "author_association": "OWNER", "body": "Depends on #3"}`), on("gh api --paginate repos/o/r/issues/12/comments", ok(b64("[{\"body\": \"\xff\"}]")))),
	)
	// --- issue-deps on GitLab: the description's editor must be trusted too.
	iids := func(n int) string { return glGet("/issues", fmt.Sprintf("iids[]=%d", n)) }
	topic := func(desc, author string) string {
		return fmt.Sprintf(`[{"iid": 12, "description": %q, "author": %s, "state": "opened", "labels": []}]`, desc, glUser(author))
	}
	depState := func(n int, state string) KeyAnswer {
		return on(iids(n), ok(fmt.Sprintf(`[{"iid": %d, "state": %q, "labels": []}]`, n, state)))
	}
	dnotes := glPage("/issues/12/notes", "sort=asc&order_by=created_at", 1)
	out = append(out,
		spec("issue-deps", "happy", "gitlab", a("issue-deps", "-R", glR, "12"), true,
			on(iids(12), ok(topic("Depends on #3\nDepends on #4 and #13", "alice"))),
			on(dnotes, ok(glList(glNote(1, "bob", "Depends on #5", t1, false), glNote(2, "eve", "Depends on #6", t1, false)))),
			on(glMembersKey("alice"), ok(glMember("alice", 40))), on(glMembersKey("bob"), ok(glMember("bob", 30))), on(glMembersKey("eve"), ok("[]")),
			depState(3, "opened"), depState(4, "closed"), depState(5, "opened"), on(iids(13), ok("[]"))),
		spec("issue-deps", "an untrusted author", "gitlab", a("issue-deps", "-R", glR, "12"), false,
			on(iids(12), ok(topic("Depends on #3", "eve"))), on(dnotes, ok("[]")), on(glMembersKey("eve"), ok(glMember("eve", 20)))),
		spec("issue-deps", "the description edited by an untrusted user", "gitlab", a("issue-deps", "-R", glR, "12"), false,
			on(iids(12), ok(topic("Depends on #3", "alice"))),
			on(dnotes, ok(glList(glNote(1, "eve", "changed the description", t2, true)))),
			on(glMembersKey("alice"), ok(glMember("alice", 40))), on(glMembersKey("eve"), ok("[]")), depState(3, "opened")),
		spec("issue-deps", "an edit note on page 2", "gitlab", a("issue-deps", "-R", glR, "12"), false,
			on(iids(12), ok(topic("Depends on #3", "alice"))),
			on(dnotes, ok(glList(repeatNotes(100, "bob")...))), on(glPage("/issues/12/notes", "sort=asc&order_by=created_at", 2), ok(glList(glNote(200, "eve", "changed the description", t3, true)))),
			on(glMembersKey("alice"), ok(glMember("alice", 40))), on(glMembersKey("bob"), ok(glMember("bob", 30))), on(glMembersKey("eve"), ok("[]")), depState(3, "opened")),
		spec("issue-deps", "the topic is not found", "gitlab", a("issue-deps", "-R", glR, "12"), false, on(iids(12), ok("[]"))),
		spec("issue-deps", "the members read fails", "gitlab", a("issue-deps", "-R", glR, "12"), false,
			on(iids(12), ok(topic("Depends on #3", "alice"))), on(dnotes, ok("[]")), on(glMembersKey("alice"), Answer{Err: "x\n", RC: 1})),
	)

	// --- issue-owner-topic on GitHub (owner.py).
	owner := func(name, ownerType, issueBy, labels, events string, derive bool) Spec {
		return spec("issue-owner-topic", name, "github", a("issue-owner-topic", "-R", ghR, "12"), derive,
			on("gh api repos/o/r", ok(fmt.Sprintf(`{"owner": {"login": "alice", "type": %q}}`, ownerType))),
			on("gh api repos/o/r/issues/12", ok(fmt.Sprintf(`{"number": 12, "state": "open", "user": {"login": %q, "type": "User"}, "labels": %s}`, issueBy, labels))),
			on("gh api --paginate repos/o/r/issues/12/events", ok(events)))
	}
	ev := func(action, label, actor, at string) string {
		return fmt.Sprintf(`{"event": %q, "label": {"name": %q}, "actor": {"login": %q, "type": "User"}, "performed_via_github_app": null, "created_at": %q}`, action, label, actor, at)
	}
	ot := ghLabels("owner:topic", "factory:intake")
	out = append(out,
		owner("happy: yes", "User", "alice", ot, page(ev("labeled", "owner:topic", "alice", t1)), true),
		owner("the last labeled event is a bot's", "User", "alice", ot, page(ev("labeled", "owner:topic", "alice", t1))+page(ev("labeled", "owner:topic", "squad-bot", t2)), false),
		owner("an organization owns the repo", "Organization", "alice", ot, page(ev("labeled", "owner:topic", "alice", t1)), false),
		owner("another author", "User", "bob", ot, page(ev("labeled", "owner:topic", "alice", t1)), false),
		owner("logins compared exactly", "User", "Alice", ot, page(ev("labeled", "owner:topic", "alice", t1)), false),
		owner("no owner:topic label", "User", "alice", ghLabels("Owner:Topic", "owner:topics"), page(ev("labeled", "owner:topic", "alice", t1)), false),
		owner("no labeled event", "User", "alice", ot, page(ev("labeled", "factory:intake", "alice", t1)), false),
		owner("a later Owner:Topic event does not count", "User", "alice", ot, page(ev("labeled", "owner:topic", "bob", t1), ev("labeled", "Owner:Topic", "alice", t2)), false),
		owner("events that are not a list", "User", "alice", ot, `{"x": 1}`, false),
	)
	// --- issue-owner-topic on GitLab.
	project := func(kind string) string {
		return fmt.Sprintf(`{"id": 1, "namespace": {"kind": %q, "path": "alice"}, "owner": %s}`, kind, glUser("alice"))
	}
	glEv := func(id int, action, label, by string) string {
		return fmt.Sprintf(`{"id": %d, "action": %q, "label": {"id": 1, "name": %q}, "user": %s, "created_at": "2026-12-01T09:00:00Z"}`, id, action, label, glUser(by))
	}
	glOwner := func(name, kind, issue, events string, derive bool) Spec {
		return spec("issue-owner-topic", name, "gitlab", a("issue-owner-topic", "-R", glR, "12"), derive,
			on(glGet("", ""), ok(project(kind))), on(glGet("/issues/12", ""), ok(issue)),
			on(glPage("/issues/12/resource_label_events", "", 1), ok(events)))
	}
	byAlice := glIssue(12, "opened", "", "owner:topic")
	out = append(out,
		glOwner("happy: yes", "user", byAlice, glList(glEv(1, "add", "owner:topic", "alice")), true),
		glOwner("a group namespace", "group", byAlice, glList(glEv(1, "add", "owner:topic", "alice")), false),
		glOwner("the latest add is someone else's", "user", byAlice, glList(glEv(2, "add", "owner:topic", "bob"), glEv(1, "add", "owner:topic", "alice")), false),
		glOwner("removed then added by the owner", "user", byAlice, glList(glEv(1, "add", "owner:topic", "bob"), glEv(2, "remove", "owner:topic", "bob"), glEv(3, "add", "owner:topic", "alice")), false),
		glOwner("no add event", "user", byAlice, "[]", false),
		glOwner("a closed issue", "user", glIssue(12, "closed", "", "owner:topic"), glList(glEv(1, "add", "owner:topic", "alice")), false),
		glOwner("no owner:topic label", "user", glIssue(12, "opened", "", "Owner:Topic"), glList(glEv(1, "add", "owner:topic", "alice")), false),
	)
	return out
}

func repeatNotes(n int, login string) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, glNote(100+i, login, "note", "2026-12-01T09:00:00Z", false))
	}
	return out
}

func longLine() string {
	b := make([]byte, 10000)
	for i := range b {
		b[i] = 'x'
	}
	return string(b)
}
