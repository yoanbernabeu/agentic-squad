package forgetest

import (
	"fmt"
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/split"
)

// release-queue, split-check, issue-split and issue-part.

func queueSpecs() []Spec {
	head := strings.Repeat("a", 40)
	head2 := strings.Repeat("b", 40)
	goLine := func(h string) string { return "<!-- factory:release-go head=" + h + " -->" }
	rq := "release-queue"
	args := func(repo string) []string {
		return a(rq, "-R", repo, "--steps", "factory:ready-to-release,factory:in-review", "--without", blk+","+ho)
	}
	ghList := on("gh issue list -R o/r --state open --limit 1000 --json number,labels,body", ok(`[
		{"number": 78, "labels": [{"name": "factory:ready-to-release"}], "body": ""},
		{"number": 80, "labels": [{"name": "factory:in-review"}, {"name": "factory:ready-to-release"}], "body": ""},
		{"number": 81, "labels": [{"name": "factory:ready-to-release"}], "body": ""},
		{"number": 82, "labels": [{"name": "factory:ready-to-release"}, {"name": "factory:blocked"}], "body": ""},
		{"number": 83, "labels": [{"name": "factory:ready-to-release"}, {"name": "Factory:Human-Owned"}], "body": ""},
		{"number": 84, "labels": [{"name": "factory:intake"}], "body": ""},
		{"number": 87, "labels": [{"name": "factory:in-review"}], "body": ""},
		{"number": 88, "labels": [{"name": "factory:ready-to-release"}], "body": ""}]`))
	c := func(n int, items ...string) KeyAnswer { return comments(n, items...) }
	out := []Spec{
		spec(rq, "happy: Go order, tie by number, the latest marker, the others left out", "github", args(ghR), true,
			ghList,
			c(78, ghComment(1, "yoan", "OWNER", "2026-12-01T10:00:00Z", goLine(head))),
			c(80, ghComment(2, "yoan", "OWNER", "2026-12-01T09:00:00Z", goLine(head2)), ghComment(3, "yoan", "OWNER", "2026-12-01T09:30:00+01:00", " "+goLine(head)+" ")),
			c(81, ghComment(4, "yoan", "OWNER", "2026-12-01T10:00:00.250Z", "Go!\n"+goLine(head))),
			c(83, ghComment(5, "yoan", "OWNER", "2026-12-01T08:00:00Z", goLine(head))),
			c(87, ghComment(6, "bob", "MEMBER", "2026-12-01T11:00:00Z", goLine(head2))),
			c(88, ghComment(7, "eve", "NONE", "2026-12-01T07:00:00Z", goLine(head)), ghComment(8, "yoan", "OWNER", "2026-12-01T07:00:00Z", "<!-- factory:release-go head=short -->"))),
		spec(rq, "no marker: exit 4", "github", args(ghR), false, ghList, c(78), c(80), c(81), c(83), c(87), c(88)),
		spec(rq, "the comments of one issue cannot be read: exit 1", "github", args(ghR), false, ghList, c(78), on(comments(80).Key, Answer{Err: "x\n", RC: 1}), c(81), c(87), c(88)),
		spec(rq, "the list fails: exit 1", "github", args(ghR), false, on(ghList.Key, Answer{Err: "x\n", RC: 1})),
		spec(rq, "no issue with a step label: exit 4", "github", args(ghR), false, on(ghList.Key, ok("[]"))),
	}
	open := issuesQ("")
	notes := func(n int, items ...string) KeyAnswer {
		return on(glPage(fmt.Sprintf("/issues/%d/notes", n), "sort=asc&order_by=created_at", 1), ok(glList(items...)))
	}
	glIssues := on(glPage("/issues", open, 1), ok(glList(glIssue(80, "opened", "", "factory:in-review"), glIssue(78, "opened", "", "factory:ready-to-release"),
		glIssue(79, "opened", "", "factory:ready-to-release", blk), glIssue(77, "opened", "", "factory:intake"))))
	out = append(out,
		spec(rq, "happy", "gitlab", args(glR), true, glIssues,
			notes(80, glNote(1, "yoan", goLine(head), "2026-12-01T10:00:00.000Z", false)),
			notes(78, glNote(2, "yoan", goLine(head2), "2026-12-01T09:00:00.000Z", false), glNote(3, "eve", goLine(head), "2026-12-01T08:00:00.000Z", false)),
			on(glMembersKey("yoan"), ok(glMember("yoan", 50))), on(glMembersKey("eve"), ok("[]"))),
		spec(rq, "no marker: exit 4", "gitlab", args(glR), false, glIssues, notes(80), notes(78)),
		spec(rq, "the notes of one issue cannot be read: exit 1", "gitlab", args(glR), false, glIssues, notes(80),
			on(glPage("/issues/78/notes", "sort=asc&order_by=created_at", 1), Answer{Err: "x\n", RC: 1})),
	)
	return out
}

// The plan of the split cases: 4 sub-topics, 1 and 2 independent, 3 after 1, 4 after all.
const planJSON = `{"version": 1, "subtopics": [` +
	`{"title": "Parse the split block", "problem": "po needs a block the helper can check.\nIt must be strict: é → ✓.", "criteria": ["split-check accepts a valid block", "split-check refuses a cycle"], "after": [], "inactive": "No bot instruction names split-check."}, ` +
	`{"title": "Create the sub-topics", "problem": "The helper creates the pieces.\n> Depends on #9\nThe quoted line above is a stranger's.", "criteria": ["issue-split creates N issues"], "after": [], "inactive": "No bot instruction names issue-split."}, ` +
	`{"title": "Read a piece", "problem": "Release must know a piece.", "criteria": ["issue-part prints a piece", "issue-part prints none otherwise"], "after": [1], "inactive": "No bot instruction names issue-part."}, ` +
	`{"title": "Turn the split on", "problem": "po, gatekeeper and release use the verbs.", "criteria": ["po proposes a split for an L topic"], "after": [1, 2, 3], "activates": "po's SOUL asks for a split plan."}]}`

func planBody(j string) string { return "My plan:\n\n```factory-split\n" + j + "\n```\n" }

func planHash() string {
	_, h, err := split.Check(planBody(planJSON))
	if err != nil {
		panic(err)
	}
	return h
}

func splitSpecs() []Spec {
	var out []Spec
	hexd := planHash()
	body := planBody(planJSON)
	sc := "split-check"
	ghC := func(id, issue int, assoc, body string) KeyAnswer {
		return on(fmt.Sprintf("gh api repos/o/r/issues/comments/%d", id),
			ok(fmt.Sprintf(`{"id": %d, "issue_url": "https://api.github.com/repos/o/r/issues/%d", "author_association": %q, "created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z", "body": %q, "user": {"login": "squad-bot"}}`, id, issue, assoc, body)))
	}
	out = append(out,
		spec(sc, "happy: the plan's hash", "github", a(sc, "-R", ghR, "10", "1001"), true, ghC(1001, 10, "MEMBER", body)),
		spec(sc, "on another issue: refused", "github", a(sc, "-R", ghR, "10", "1001"), false, ghC(1001, 9, "MEMBER", body)),
		spec(sc, "untrusted: refused", "github", a(sc, "-R", ghR, "10", "1001"), false, ghC(1001, 10, "CONTRIBUTOR", body)),
		spec(sc, "not found: refused", "github", a(sc, "-R", ghR, "10", "1001"), false, on("gh api repos/o/r/issues/comments/1001", Answer{Out: `{"message": "Not Found"}`, Err: "gh: Not Found (HTTP 404)\n", RC: 1})),
	)
	bad := []struct{ name, body string }{
		{"no block", "no plan here"},
		{"two blocks", body + body},
		{"not JSON", planBody("{")},
		{"two sub-topics", planBody(`{"version": 1, "subtopics": [{"title": "a", "problem": "p", "criteria": ["c"], "after": [], "inactive": "i"}, {"title": "b", "problem": "p", "criteria": ["c"], "after": [1], "activates": "x"}]}`)},
		{"version 2", planBody(strings.Replace(planJSON, `"version": 1`, `"version": 2`, 1))},
		{"a cycle (after itself)", planBody(strings.Replace(planJSON, `"after": [1], "inactive"`, `"after": [3], "inactive"`, 1))},
		{"the last does not name every piece", planBody(strings.Replace(planJSON, `"after": [1, 2, 3]`, `"after": [1, 2]`, 1))},
		{"inactive on the last", planBody(strings.Replace(planJSON, `"activates": "po's SOUL asks for a split plan."`, `"inactive": "x"`, 1))},
		{"a Depends on line", planBody(strings.Replace(planJSON, `Release must know a piece.`, `Depends on #9`, 1))},
		{"a part of line", planBody(strings.Replace(planJSON, `Release must know a piece.`, `  - Part of the plan`, 1))},
		{"a marker", planBody(strings.Replace(planJSON, `Release must know a piece.`, `<!-- x -->`, 1))},
		{"a title with a newline", planBody(strings.Replace(planJSON, `"Read a piece"`, `"Read\na piece"`, 1))},
		{"an unknown key", planBody(strings.Replace(planJSON, `"title": "Read a piece"`, `"title": "Read a piece", "owner": "x"`, 1))},
		{"a title of 101 characters", planBody(strings.Replace(planJSON, `"Read a piece"`, `"`+strings.Repeat("t", 101)+`"`, 1))},
		{"no criteria", planBody(strings.Replace(planJSON, `"criteria": ["issue-split creates N issues"]`, `"criteria": []`, 1))},
		{"after is not a list of integers", planBody(strings.Replace(planJSON, `"after": [1], "inactive"`, `"after": [true], "inactive"`, 1))},
		{"a code fence in a field", planBody(strings.Replace(planJSON, `Release must know a piece.`, "```", 1))},
	}
	for _, b := range bad {
		out = append(out, spec(sc, "refused: "+b.name, "github", a(sc, "-R", ghR, "10", "1001"), false, ghC(1001, 10, "MEMBER", b.body)))
	}
	glNoteKey := glGet("/issues/10/notes/1001", "")
	glNoteOf := func(login string, issue int, body string, system bool) string {
		return fmt.Sprintf(`{"id": 1001, "body": %q, "author": %s, "created_at": "2026-12-01T10:00:00.000Z", "updated_at": "2026-12-01T10:00:00.000Z", "system": %t, "noteable_iid": %d, "noteable_type": "Issue"}`,
			body, glUser(login), system, issue)
	}
	out = append(out,
		spec(sc, "happy", "gitlab", a(sc, "-R", glR, "10", "1001"), true, on(glNoteKey, ok(glNoteOf("squad-bot", 10, body, false))), on(glMembersKey("squad-bot"), ok(glMember("squad-bot", 30)))),
		spec(sc, "untrusted: refused", "gitlab", a(sc, "-R", glR, "10", "1001"), false, on(glNoteKey, ok(glNoteOf("eve", 10, body, false))), on(glMembersKey("eve"), ok(glMember("eve", 20)))),
		spec(sc, "a system note: not found", "gitlab", a(sc, "-R", glR, "10", "1001"), false, on(glNoteKey, ok(glNoteOf("squad-bot", 10, body, true))), on(glMembersKey("squad-bot"), ok(glMember("squad-bot", 30)))),
		spec(sc, "not found: refused", "gitlab", a(sc, "-R", glR, "10", "1001"), false, on(glNoteKey, Answer{Out: `{"message":"404 Not Found"}`, Err: "glab: 404 Not Found (HTTP 404)\n", RC: 1})),
		spec(sc, "refused: a cycle", "gitlab", a(sc, "-R", glR, "10", "1001"), false, on(glNoteKey, ok(glNoteOf("squad-bot", 10, bad[5].body, false))), on(glMembersKey("squad-bot"), ok(glMember("squad-bot", 30)))),
	)

	// issue-part.
	marker := fmt.Sprintf("<!-- factory:part parent=10 piece=2 of=4 plan=1001 sha256=%s -->", hexd)
	ip := "issue-part"
	ghI := func(assoc, body string, pr bool) KeyAnswer {
		extra := ""
		if pr {
			extra = `, "pull_request": {"url": "x"}`
		}
		return on("gh api repos/o/r/issues/12", ok(fmt.Sprintf(`{"number": 12, "state": "open", "labels": [], "author_association": %q, "body": %q, "created_at": "2026-12-01T10:10:00Z"%s}`, assoc, body, extra)))
	}
	out = append(out,
		spec(ip, "happy: a piece", "github", a(ip, "-R", ghR, "12"), true, ghI("MEMBER", "Piece.\n\n"+marker+"\n", false)),
		spec(ip, "untrusted: none", "github", a(ip, "-R", ghR, "12"), false, ghI("NONE", marker, false)),
		spec(ip, "a pull request: none", "github", a(ip, "-R", ghR, "12"), false, ghI("MEMBER", marker, true)),
		spec(ip, "no marker: none", "github", a(ip, "-R", ghR, "12"), false, ghI("MEMBER", "Just a topic", false)),
		spec(ip, "a marker inside a line: none", "github", a(ip, "-R", ghR, "12"), false, ghI("MEMBER", "see "+marker, false)),
		spec(ip, "not found: exit 1", "github", a(ip, "-R", ghR, "12"), false, on("gh api repos/o/r/issues/12", Answer{Out: `{"message": "Not Found"}`, Err: "gh: Not Found (HTTP 404)\n", RC: 1})),
	)
	glI := func(author, body string) KeyAnswer {
		return on(glGet("/issues/12", ""), ok(fmt.Sprintf(`{"iid": 12, "state": "opened", "labels": [], "description": %q, "author": %s, "created_at": "2026-12-01T10:10:00.000Z"}`, body, glUser(author))))
	}
	notes12 := on(glPage("/issues/12/notes", "sort=asc&order_by=created_at", 1), ok("[]"))
	out = append(out,
		spec(ip, "happy", "gitlab", a(ip, "-R", glR, "12"), true, glI("squad-bot", marker), notes12, on(glMembersKey("squad-bot"), ok(glMember("squad-bot", 30)))),
		spec(ip, "untrusted: none", "gitlab", a(ip, "-R", glR, "12"), false, glI("eve", marker), notes12, on(glMembersKey("eve"), ok("[]"))),
		spec(ip, "edited by an untrusted user: none", "gitlab", a(ip, "-R", glR, "12"), false, glI("squad-bot", marker),
			on(glPage("/issues/12/notes", "sort=asc&order_by=created_at", 1), ok(glList(glNote(5, "eve", "changed the description", "2026-12-02T10:00:00.000Z", true)))),
			on(glMembersKey("squad-bot"), ok(glMember("squad-bot", 30))), on(glMembersKey("eve"), ok("[]"))),
	)

	// issue-split.
	out = append(out, issueSplitSpecs(hexd, body)...)
	return out
}

func issueSplitSpecs(hexd, body string) []Spec {
	var out []Spec
	is := "issue-split"
	pin := fmt.Sprintf("Needs a human.\n<!-- factory:split-plan=1001 sha256=%s -->", hexd)
	goLabels := []string{nh, "human:go", lock}
	ghTop := func(labels []string, open bool, assoc, body string) KeyAnswer {
		st := "open"
		if !open {
			st = "closed"
		}
		return on("gh api repos/o/r/issues/10", ok(fmt.Sprintf(`{"number": 10, "state": %q, "labels": %s, "author_association": %q, "body": %q, "created_at": "2026-12-01T09:00:00Z"}`,
			st, ghLabels(labels...), assoc, body)))
	}
	ghComments := func(items ...string) KeyAnswer { return comments(10, items...) }
	planC := ghComment(1001, "squad-bot", "MEMBER", "2026-12-01T10:00:00Z", body)
	escC := ghComment(1002, "squad-bot", "MEMBER", "2026-12-01T10:05:00Z", pin)
	since := on("gh api --paginate repos/o/r/issues?state=all&since=2026-12-01T10:00:00Z&per_page=100", ok("[]"))
	creates := on("gh issue create -R o/r", ok("https://github.com/o/r/issues/13\n"), ok("https://github.com/o/r/issues/14\n"), ok("https://github.com/o/r/issues/15\n"), ok("https://github.com/o/r/issues/16\n"))
	edits := []KeyAnswer{}
	for n := 13; n <= 16; n++ {
		edits = append(edits, on(fmt.Sprintf("gh issue edit %d -R o/r", n), ok("")))
	}
	comment := on("gh issue comment 10 -R o/r", ok("https://github.com/o/r/issues/10#issuecomment-2000\n"))
	ghSplit := func(name string, derive bool, top KeyAnswer, cs KeyAnswer, extra ...KeyAnswer) Spec {
		answers := append([]KeyAnswer{top, cs, since, creates, comment}, edits...)
		answers = append(answers, extra...)
		return spec(is, name, "github", a(is, "-R", ghR, "10"), derive, answers...)
	}
	top := ghTop(goLabels, true, "OWNER", "A large topic")
	out = append(out,
		ghSplit("happy: four sub-topics, labels, then the comment", true, top, ghComments(planC, escC)),
		ghSplit("refused: closed", false, ghTop(goLabels, false, "OWNER", ""), ghComments(planC, escC)),
		ghSplit("refused: no human:go", false, ghTop([]string{nh, lock}, true, "OWNER", ""), ghComments(planC, escC)),
		ghSplit("refused: human:no-go", false, ghTop(append(goLabels, "human:no-go"), true, "OWNER", ""), ghComments(planC, escC)),
		ghSplit("refused: already factory:split", false, ghTop(append(goLabels, "factory:split"), true, "OWNER", ""), ghComments(planC, escC)),
		ghSplit("refused: itself a piece", false, ghTop(goLabels, true, "MEMBER", fmt.Sprintf("<!-- factory:part parent=9 piece=1 of=3 plan=900 sha256=%s -->", hexd)), ghComments(planC, escC)),
		ghSplit("refused: no pin", false, top, ghComments(planC)),
		ghSplit("refused: a pin by an untrusted author", false, top, ghComments(planC, ghComment(1002, "eve", "NONE", "2026-12-01T10:05:00Z", pin))),
		ghSplit("refused: the escalation was edited", false, top, ghComments(planC,
			strings.Replace(escC, `"updated_at": "2026-12-01T10:05:00Z"`, `"updated_at": "2026-12-01T11:00:00Z"`, 1))),
		ghSplit("refused: the plan comment is gone", false, top, ghComments(escC)),
		ghSplit("refused: the plan is not trusted", false, top, ghComments(ghComment(1001, "eve", "CONTRIBUTOR", "2026-12-01T10:00:00Z", body), escC)),
		ghSplit("refused: the plan came after the question", false, top, ghComments(escC, ghComment(1001, "squad-bot", "MEMBER", "2026-12-01T10:06:00Z", body))),
		ghSplit("refused: the plan changed", false, top, ghComments(ghComment(1001, "squad-bot", "MEMBER", "2026-12-01T10:00:00Z", strings.Replace(body, "Read a piece", "Read one piece", 1)), escC)),
		ghSplit("refused: not found", false, on("gh api repos/o/r/issues/10", Answer{Out: `{"message": "Not Found"}`, Err: "gh: Not Found (HTTP 404)\n", RC: 1}), ghComments()),
	)
	// A rerun: pieces 1 and 3 exist (3 already labelled), the done comment is not there yet.
	piece := func(n, k int, labels ...string) string {
		return fmt.Sprintf(`{"number": %d, "state": "open", "labels": %s, "author_association": "MEMBER", "created_at": "2026-12-01T10:10:00Z", "body": %q}`,
			n, ghLabels(labels...), fmt.Sprintf("Piece.\n\n<!-- factory:part parent=10 piece=%d of=4 plan=1001 sha256=%s -->", k, hexd))
	}
	out = append(out, spec(is, "a rerun keeps the pieces already created", "github", a(is, "-R", ghR, "10"), false,
		top, ghComments(planC, escC),
		on("gh api --paginate repos/o/r/issues?state=all&since=2026-12-01T10:00:00Z&per_page=100", ok(page(piece(13, 1), piece(14, 3, "factory:ready-for-spec", blk),
			`{"number": 15, "state": "open", "labels": [], "author_association": "NONE", "created_at": "2026-12-01T10:10:00Z", "body": "<!-- factory:part parent=10 piece=2 of=4 plan=1001 sha256=`+hexd+` -->"}`))),
		on("gh issue create -R o/r", ok("https://github.com/o/r/issues/17\n"), ok("https://github.com/o/r/issues/18\n")),
		on("gh issue edit 13 -R o/r", ok("")), on("gh issue edit 17 -R o/r", ok("")), on("gh issue edit 18 -R o/r", ok("")), comment))
	out = append(out, spec(is, "a create that fails stops the split", "github", a(is, "-R", ghR, "10"), false,
		top, ghComments(planC, escC), since, on("gh issue create -R o/r", ok("https://github.com/o/r/issues/13\n"), Answer{Err: "x\n", RC: 1})))

	// GitLab.
	glTop := on(glGet("/issues/10", ""), ok(fmt.Sprintf(`{"iid": 10, "state": "opened", "labels": %s, "description": "A large topic", "author": %s, "created_at": "2026-12-01T09:00:00.000Z"}`,
		labelsJSON(goLabels...), glUser("yoan"))))
	glNotes := on(glPage("/issues/10/notes", "sort=asc&order_by=created_at", 1), ok(glList(
		glNote(1001, "squad-bot", body, "2026-12-01T10:00:00.000Z", false), glNote(1002, "squad-bot", pin, "2026-12-01T10:05:00.000Z", false))))
	glSince := on(glPage("/issues", "created_after=2026-12-01T10:00:00.000Z&scope=all&order_by=created_at&sort=asc", 1), ok("[]"))
	var glCreates []Answer
	for n := 13; n <= 16; n++ {
		glCreates = append(glCreates, ok(fmt.Sprintf(`{"iid": %d, "web_url": "https://x/%d"}`, n, n)))
	}
	glAnswers := []KeyAnswer{glTop, glNotes, glSince, on(glWrite("POST", "/issues"), glCreates...), on(glWrite("POST", "/issues/10/notes"), ok(`{"id": 2000}`)),
		on(glMembersKey("yoan"), ok(glMember("yoan", 50))), on(glMembersKey("squad-bot"), ok(glMember("squad-bot", 30)))}
	for n := 13; n <= 16; n++ {
		glAnswers = append(glAnswers, on(glWrite("PUT", fmt.Sprintf("/issues/%d", n)), ok(fmt.Sprintf(`{"iid": %d}`, n))))
	}
	out = append(out, spec(is, "happy", "gitlab", a(is, "-R", glR, "10"), true, glAnswers...))
	return out
}
