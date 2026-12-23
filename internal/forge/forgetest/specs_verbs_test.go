package forgetest

import "fmt"

// The verbs that are one gh command on GitHub (its output and exit code pass through), and their
// GitLab reads and writes.

var bodyFile = map[string]string{"b.md": "Body line 1\nUnicode é ✓ \"quoted\"\n"}

func passSpecs() []Spec {
	rows := []struct {
		verb string
		args []string
		key  string
		out  string
	}{
		{"issue-next", a("--with", "factory:ready", "--without", "factory:in-progress"), `gh issue list -R o/r --state open --search label:factory:ready -label:factory:in-progress --json number -q .[0].number`, "7\n"},
		{"issue-count", a("--with", "factory:needs-human", "--any", "human:go,human:no-go", "--without", "factory:in-progress"), "gh issue list -R o/r --state open --label factory:needs-human --json labels -q", "2\n"},
		{"issue-list", nil, "gh issue list -R o/r --state open --limit 1000 --json number,labels,body", `[{"number": 7, "labels": [], "body": "b"}]` + "\n"},
		{"issue-search", a("--label", "support", "--search", "crash on start"), "gh issue list -R o/r --label support --search crash on start", "7\tOPEN\tCrash\tsupport\t2026-12-01\n"},
		{"issue-view", a("7"), "gh issue view 7 -R o/r --json number,title,body,author,labels,state", `{"number": 7}` + "\n"},
		{"issue-labels", a("7", "--remove", "factory:in-progress", "--add", "factory:in-review"), "gh issue edit 7 -R o/r --remove-label factory:in-progress --add-label factory:in-review", "https://github.com/o/r/issues/7\n"},
		{"issue-body", a("7", "--body-file", "{home}/b.md"), "gh issue edit 7 -R o/r --body-file {home}/b.md", "https://github.com/o/r/issues/7\n"},
		{"issue-close", a("7", "--reason", "not-planned"), "gh issue close 7 -R o/r --reason not planned", ""},
		{"cr-view", a("3"), "gh pr view 3 -R o/r --json number,title,body,author,labels,state,headRefName,isDraft", `{"number": 3}` + "\n"},
		{"cr-diff", a("3"), "gh pr diff 3 -R o/r", "diff --git a/x b/x\n"},
		{"cr-checks", a("3"), "gh pr checks 3 -R o/r", "ci\tpass\t1m\thttps://x\n"},
		{"cr-ready", a("3"), "gh pr ready 3 -R o/r", ""},
		{"cr-merge", a("3", "--method", "squash"), "gh pr merge 3 -R o/r --squash --delete-branch", ""},
		{"cr-create", a("--base", "main", "--head", "factory/7-x", "--title", "Fix #7", "--body-file", "{home}/b.md", "--draft"), "gh pr create -R o/r --base main --head factory/7-x --title Fix #7 --body-file {home}/b.md --draft", "https://github.com/o/r/pull/3\n"},
		{"release-create", a("v1.2.3", "--notes-file", "{home}/b.md"), "gh release create v1.2.3 -R o/r --notes-file {home}/b.md", "https://github.com/o/r/releases/tag/v1.2.3\n"},
		{"run-watch", a("10"), "gh run watch 10 -R o/r", "✓ main CI · 10\n"},
		{"label-create", a("factory:blocked", "--color", "e4e669", "--description", "Waits for another topic"), "gh label create factory:blocked -R o/r --color e4e669 --description Waits for another topic --force", ""},
		{"comment-create", a("pr", "3", "--body-file", "{home}/b.md"), "gh pr comment 3 -R o/r --body-file {home}/b.md", "https://github.com/o/r/pull/3#issuecomment-1\n"},
		{"issue-create", a("--title", "New topic", "--body-file", "{home}/b.md", "--label", "factory:intake,support"), "gh issue create -R o/r --title New topic --body-file {home}/b.md --label factory:intake,support", "https://github.com/o/r/issues/8\n"},
		{"cr-close", a("3"), "gh pr close 3 -R o/r", ""},
		{"run-list", a("--branch", "main"), "gh run list -R o/r --limit 20 --json databaseId,workflowName,headBranch,status,conclusion,createdAt,url --branch main", "[]\n"},
	}
	var out []Spec
	for _, r := range rows {
		args := append(a(r.verb, "-R", ghR), r.args...)
		out = append(out, withFiles(spec(r.verb, "happy", "github", args, true, on(r.key, ok(r.out))), bodyFile))
		// stdout, stderr and the exit code pass through as they are.
		out = append(out, withFiles(spec(r.verb, "passes gh through", "github", args, false,
			on(r.key, Answer{Out: "out\ttabs \"é\"\n\nno newline", Err: "gh says\n", RC: 3})), bodyFile))
	}
	// Variants of the gh argv.
	more := []struct {
		verb, name string
		args       []string
		key        string
		ans        Answer
	}{
		{"issue-next", "several labels", a("--with", "a,b", "--without", "c,d"), "gh issue list -R o/r --state open --search label:a,b -label:c,d --json number -q .[0].number", ok("")},
		{"issue-count", "no --without", a("--with", "w", "--any", "a,b"), "gh issue list -R o/r --state open --label w --json labels -q", ok("0\n")},
		{"issue-search", "no --search", a("--label", "a,b"), "gh issue list -R o/r --label a,b", ok("")},
		{"issue-labels", "add only", a("7", "--add", "x"), "gh issue edit 7 -R o/r --add-label x", ok("")},
		{"issue-labels", "remove only", a("7", "--remove", "x,y"), "gh issue edit 7 -R o/r --remove-label x,y", ok("")},
		{"issue-close", "completed", a("7", "--reason", "completed"), "gh issue close 7 -R o/r --reason completed", ok("")},
		{"cr-merge", "merge", a("3", "--method", "merge"), "gh pr merge 3 -R o/r --merge --delete-branch", ok("")},
		{"cr-merge", "rebase", a("3", "--method", "rebase"), "gh pr merge 3 -R o/r --rebase --delete-branch", ok("")},
		{"cr-create", "not a draft", a("--base", "main", "--head", "f", "--title", "T", "--body-file", "b.md"), "gh pr create -R o/r --base main --head f --title T --body-file b.md", ok("")},
		{"cr-checks", "pending exits 8", a("3"), "gh pr checks 3 -R o/r", Answer{Out: "ci\tpending\t0\thttps://x\n", RC: 8}},
		{"cr-checks", "a failure exits 1", a("3"), "gh pr checks 3 -R o/r", Answer{Out: "ci\tfail\t1m\thttps://x\n", RC: 1}},
		{"cr-checks", "--watch streams", a("3", "--watch"), "gh pr checks 3 -R o/r --watch", Answer{Out: "Refreshing checks status every 10 seconds\nci\tpass\n"}},
		{"issue-create", "no --label", a("--title", "T", "--body-file", "b.md"), "gh issue create -R o/r --title T --body-file b.md", ok("")},
		{"comment-create", "on an issue", a("issue", "7", "--body-file", "b.md"), "gh issue comment 7 -R o/r --body-file b.md", ok("")},
		{"run-list", "no --branch", nil, "gh run list -R o/r --limit 20 --json databaseId,workflowName,headBranch,status,conclusion,createdAt,url", ok("[]\n")},
		{"run-watch", "a failed run", a("10"), "gh run watch 10 -R o/r", Answer{Out: "X main CI · 10\n", RC: 1}},
	}
	for _, m := range more {
		out = append(out, spec(m.verb, m.name, "github", append(a(m.verb, "-R", ghR), m.args...), false, on(m.key, m.ans)))
	}
	return out
}

func issuesQ(extra string) string {
	q := "state=opened&order_by=created_at&sort=desc"
	if extra != "" {
		q = "state=opened&" + extra
	}
	return q
}

func readSpecs() []Spec {
	open := issuesQ("")
	var out []Spec
	list3 := glList(glIssue(9, "opened", "nine", "factory:ready", "factory:in-progress"), glIssue(8, "opened", "eight", "factory:ready"), glIssue(5, "opened", "", "other"))
	// issue-next: the newest open issue with a --with label and no --without label.
	out = append(out,
		spec("issue-next", "happy", "gitlab", a("issue-next", "-R", glR, "--with", "factory:ready,factory:fix", "--without", "factory:in-progress"), true,
			on(glPage("/issues", open, 1), ok(list3))),
		spec("issue-next", "none prints nothing", "gitlab", a("issue-next", "-R", glR, "--with", "nope", "--without", "x"), false,
			on(glPage("/issues", open, 1), ok(list3))),
		spec("issue-next", "pagination: a match on page 3", "gitlab", a("issue-next", "-R", glR, "--with", "late", "--without", "x"), false,
			on(glPage("/issues", open, 1), ok(manyIssues(300, 100, "a"))), on(glPage("/issues", open, 2), ok(manyIssues(200, 100, "a"))),
			on(glPage("/issues", open, 3), ok(glList(glIssue(100, "opened", "", "a"), glIssue(99, "opened", "", "late"), glIssue(98, "opened", "", "a"))))),
		spec("issue-next", "pagination: exactly 100 reads an empty page 2", "gitlab", a("issue-next", "-R", glR, "--with", "nope", "--without", "x"), false,
			on(glPage("/issues", open, 1), ok(manyIssues(300, 100, "a"))), on(glPage("/issues", open, 2), ok("[]"))),
		spec("issue-next", "pagination: page 2 fails, no page 3", "gitlab", a("issue-next", "-R", glR, "--with", "nope", "--without", "x"), false,
			on(glPage("/issues", open, 1), ok(manyIssues(300, 100, "a"))), on(glPage("/issues", open, 2), Answer{Err: "glab: 500\n", RC: 1}),
			on(glPage("/issues", open, 3), ok("[]"))),
		spec("issue-next", "pagination: more than 100 pages fails", "gitlab", a("issue-next", "-R", glR, "--with", "nope", "--without", "x"), false,
			on(glGet("/issues", open+"&per_page=100&page=*"), ok(manyIssues(300, 100, "a")))),
		spec("issue-next", "an issue with an id but no iid", "gitlab", a("issue-next", "-R", glR, "--with", "a", "--without", "x"), false,
			on(glPage("/issues", open, 1), ok(`[{"id": 1007, "labels": ["a"]}]`))),
		spec("issue-next", "labels not a list", "gitlab", a("issue-next", "-R", glR, "--with", "a", "--without", "x"), false,
			on(glPage("/issues", open, 1), ok(`[{"iid": 7, "labels": "a"}]`))),
	)
	// issue-count.
	countList := glList(glIssue(9, "opened", "", "factory:needs-human", "human:go"), glIssue(8, "opened", "", "factory:needs-human", "human:no-go", "factory:in-progress"),
		glIssue(7, "opened", "", "factory:needs-human"), glIssue(6, "opened", "", "human:go"))
	nh := issuesQ("labels=factory:needs-human")
	out = append(out,
		spec("issue-count", "happy", "gitlab", a("issue-count", "-R", glR, "--with", "factory:needs-human", "--any", "human:go,human:no-go", "--without", "factory:in-progress"), true,
			on(glPage("/issues", nh, 1), ok(countList)), on(glPage("/issues", open, 1), ok(countList))),
		spec("issue-count", "no --without", "gitlab", a("issue-count", "-R", glR, "--with", "factory:needs-human", "--any", "human:go,human:no-go"), false,
			on(glPage("/issues", nh, 1), ok(countList)), on(glPage("/issues", open, 1), ok(countList))),
		spec("issue-count", "pagination 100+100+3", "gitlab", a("issue-count", "-R", glR, "--with", "a", "--any", "a"), false,
			on(glPage("/issues", issuesQ("labels=a"), 1), ok(manyIssues(300, 100, "a"))), on(glPage("/issues", issuesQ("labels=a"), 2), ok(manyIssues(200, 100, "a"))),
			on(glPage("/issues", issuesQ("labels=a"), 3), ok(manyIssues(100, 3, "a"))),
			on(glPage("/issues", open, 1), ok(manyIssues(300, 100, "a"))), on(glPage("/issues", open, 2), ok(manyIssues(200, 100, "a"))),
			on(glPage("/issues", open, 3), ok(manyIssues(100, 3, "a")))),
	)
	// issue-list.
	out = append(out,
		spec("issue-list", "happy", "gitlab", a("issue-list", "-R", glR), true, on(glPage("/issues", open, 1), ok(list3))),
		spec("issue-list", "a null description", "gitlab", a("issue-list", "-R", glR), false,
			on(glPage("/issues", open, 1), ok(`[{"iid": 7, "labels": [], "description": null}]`))),
		spec("issue-list", "pagination 100+100+3", "gitlab", a("issue-list", "-R", glR), false,
			on(glPage("/issues", open, 1), ok(manyIssues(300, 100, "a"))), on(glPage("/issues", open, 2), ok(manyIssues(200, 100, "a"))),
			on(glPage("/issues", open, 3), ok(manyIssues(100, 3, "a")))),
	)
	// issue-search.
	search := "state=opened&labels=support,bug&search=crash%20on%20%22start%22&order_by=created_at&sort=desc&per_page=30&page=1"
	out = append(out,
		spec("issue-search", "happy", "gitlab", a("issue-search", "-R", glR, "--label", "support,bug", "--search", `crash on "start"`), true,
			on(glGet("/issues", search), ok(list3))),
		spec("issue-search", "no --search", "gitlab", a("issue-search", "-R", glR, "--label", "support"), false,
			on(glGet("/issues", "state=opened&labels=support&order_by=created_at&sort=desc&per_page=30&page=1"), ok("[]"))),
	)
	// issue-view and cr-view: the gh JSON shape.
	out = append(out,
		spec("issue-view", "happy", "gitlab", a("issue-view", "-R", glR, "7"), true, on(glGet("/issues/7", ""), ok(glIssue(7, "opened", "Body é", "a", "b")))),
		spec("issue-view", "closed, null description", "gitlab", a("issue-view", "-R", glR, "7"), false,
			on(glGet("/issues/7", ""), ok(`{"iid": 7, "title": "T", "description": null, "state": "closed", "labels": [], "author": {"username": "a", "name": null}}`))),
		spec("issue-view", "an unknown state", "gitlab", a("issue-view", "-R", glR, "7"), false,
			on(glGet("/issues/7", ""), ok(`{"iid": 7, "title": "T", "description": "", "state": "locked", "labels": [], "author": {"username": "a", "name": "A"}}`))),
		spec("issue-view", "no author", "gitlab", a("issue-view", "-R", glR, "7"), false,
			on(glGet("/issues/7", ""), ok(`{"iid": 7, "title": "T", "description": "", "state": "opened", "labels": []}`))),
	)
	for _, st := range []string{"opened", "merged", "closed", "locked"} {
		out = append(out, spec("cr-view", "state "+st, "gitlab", a("cr-view", "-R", glR, "3"), st == "opened",
			on(glGet("/merge_requests/3", ""), ok(glMR(3, st, "Draft: Fix #7", st == "opened", "null")))))
	}
	// cr-diff.
	diffs := `[{"old_path": "a.txt", "new_path": "a.txt", "diff": "@@ -1 +1 @@\n-a\n+b\n", "new_file": false, "renamed_file": false, "deleted_file": false},` +
		` {"old_path": "n.txt", "new_path": "n.txt", "diff": "@@ -0,0 +1 @@\n+n\n", "new_file": true, "renamed_file": false, "deleted_file": false},` +
		` {"old_path": "d.txt", "new_path": "d.txt", "diff": "@@ -1 +0,0 @@\n-d\n", "new_file": false, "renamed_file": false, "deleted_file": true},` +
		` {"old_path": "o.txt", "new_path": "r.txt", "diff": "", "new_file": false, "renamed_file": true, "deleted_file": false}]`
	out = append(out,
		spec("cr-diff", "happy", "gitlab", a("cr-diff", "-R", glR, "3"), true, on(glPage("/merge_requests/3/diffs", "", 1), ok(diffs))),
		spec("cr-diff", "too large fails closed", "gitlab", a("cr-diff", "-R", glR, "3"), false,
			on(glPage("/merge_requests/3/diffs", "", 1), ok(`[{"old_path": "big.bin", "new_path": "big.bin", "diff": "", "too_large": true}]`))),
		spec("cr-diff", "collapsed fails closed", "gitlab", a("cr-diff", "-R", glR, "3"), false,
			on(glPage("/merge_requests/3/diffs", "", 1), ok(`[{"old_path": "x", "new_path": "x", "diff": "", "collapsed": true}]`))),
	)
	// cr-checks: jobs and bridges of the head pipeline.
	job := func(name, status string, dur any) string {
		return fmt.Sprintf(`{"id": 1, "name": %q, "status": %q, "duration": %v, "web_url": "https://git.example.com:8443/gitlab/grp/sub/proj/-/jobs/1"}`, name, status, dur)
	}
	checks := func(name string, derive bool, mr string, jobs, bridges string, args ...string) Spec {
		return spec("cr-checks", name, "gitlab", append(a("cr-checks", "-R", glR, "3"), args...), derive,
			on(glGet("/merge_requests/3", ""), ok(mr)),
			on(glPage("/pipelines/50/jobs", "", 1), ok(jobs)), on(glPage("/pipelines/50/bridges", "", 1), ok(bridges)))
	}
	withPipe := glMR(3, "opened", "Fix", false, `{"id": 50, "status": "running"}`)
	out = append(out,
		checks("happy", true, withPipe, "["+job("test", "success", 61.4)+", "+job("lint", "skipped", "null")+"]", "[]"),
		checks("a failed bridge exits 1", false, withPipe, "["+job("test", "success", 3)+"]", "["+job("downstream", "failed", 9)+"]"),
		checks("pending exits 8", false, withPipe, "["+job("test", "running", "null")+", "+job("e2e", "created", "null")+", "+job("deploy", "waiting_for_resource", "null")+"]", "[]"),
		checks("fail beats pending", false, withPipe, "["+job("test", "running", "null")+", "+job("lint", "failed", 2)+"]", "[]"),
		checks("canceled and manual", false, withPipe, "["+job("test", "canceled", 1)+", "+job("deploy", "manual", "null")+"]", "[]"),
		checks("a duration that is not a number", false, withPipe, "["+job("test", "success", `"1s"`)+"]", "[]"),
		spec("cr-checks", "no head pipeline", "gitlab", a("cr-checks", "-R", glR, "3"), false, on(glGet("/merge_requests/3", ""), ok(glMR(3, "opened", "Fix", false, "null")))),
		spec("cr-checks", "--watch waits while pending", "gitlab", a("cr-checks", "-R", glR, "3", "--watch"), false,
			on(glGet("/merge_requests/3", ""), ok(withPipe)),
			on(glPage("/pipelines/50/jobs", "", 1), ok("["+job("test", "running", "null")+"]"), ok("["+job("test", "success", 5)+"]")),
			on(glPage("/pipelines/50/bridges", "", 1), ok("[]"))),
		spec("cr-checks", "a failed read exits 1, not 8", "gitlab", a("cr-checks", "-R", glR, "3"), false,
			on(glGet("/merge_requests/3", ""), ok(withPipe)), on(glPage("/pipelines/50/jobs", "", 1), ok("["+job("test", "running", "null")+"]")),
			on(glPage("/pipelines/50/bridges", "", 1), Answer{Err: "glab: 500\n", RC: 1})),
	)
	// run-list and run-watch: pipelines.
	pipes := `[{"id": 51, "status": "success", "ref": "main", "sha": "abc", "created_at": "2026-12-20T10:00:00.000Z", "web_url": "https://x/51", "source": "push"},` +
		` {"id": 50, "status": "failed", "ref": "feat/x", "sha": "def", "created_at": "2026-12-19T10:00:00.000Z", "web_url": "https://x/50", "source": "merge_request_event"},` +
		` {"id": 49, "status": "running", "ref": "main", "sha": "123", "created_at": "2026-12-18T10:00:00.000Z", "web_url": "https://x/49", "source": "push"}]`
	out = append(out,
		spec("run-list", "happy", "gitlab", a("run-list", "-R", glR, "--branch", "main"), true,
			on(glGet("/pipelines", "order_by=id&sort=desc&per_page=20&page=1&ref=main"), ok(pipes))),
		spec("run-list", "no --branch", "gitlab", a("run-list", "-R", glR), false,
			on(glGet("/pipelines", "order_by=id&sort=desc&per_page=20&page=1"), ok(pipes))),
	)
	pipe := func(status string) string {
		return fmt.Sprintf(`{"id": 50, "status": %q, "ref": "main", "web_url": "https://x/50"}`, status)
	}
	out = append(out,
		spec("run-watch", "happy", "gitlab", a("run-watch", "-R", glR, "50"), true, on(glGet("/pipelines/50", ""), ok(pipe("running")), ok(pipe("success")))),
		spec("run-watch", "a failed run still exits 0", "gitlab", a("run-watch", "-R", glR, "50"), false, on(glGet("/pipelines/50", ""), ok(pipe("failed")))),
		spec("run-watch", "canceled", "gitlab", a("run-watch", "-R", glR, "50"), false, on(glGet("/pipelines/50", ""), ok(pipe("canceled")))),
	)
	return out
}

func writeSpecs() []Spec {
	web := func(kind string, n int) string {
		return fmt.Sprintf(`{"iid": %d, "web_url": "https://git.example.com:8443/gitlab/grp/sub/proj/-/%s/%d"}`, n, kind, n)
	}
	var out []Spec
	out = append(out,
		spec("issue-labels", "happy", "gitlab", a("issue-labels", "-R", glR, "7", "--remove", "factory:in-progress", "--add", "factory:in-review,é"), true,
			on(glWrite("PUT", "/issues/7"), ok(web("issues", 7)))),
		spec("issue-labels", "add only", "gitlab", a("issue-labels", "-R", glR, "7", "--add", "x"), false, on(glWrite("PUT", "/issues/7"), ok(web("issues", 7)))),
		spec("issue-labels", "no web_url", "gitlab", a("issue-labels", "-R", glR, "7", "--add", "x"), false, on(glWrite("PUT", "/issues/7"), ok(`{"iid": 7}`))),
		withFiles(spec("issue-body", "happy", "gitlab", a("issue-body", "-R", glR, "7", "--body-file", "{home}/b.md"), true,
			on(glWrite("PUT", "/issues/7"), ok(web("issues", 7)))), bodyFile),
		spec("issue-body", "the body file is missing", "gitlab", a("issue-body", "-R", glR, "7", "--body-file", "{home}/none.md"), false),
		withFiles(spec("issue-body", "the body file is not UTF-8", "gitlab", a("issue-body", "-R", glR, "7", "--body-file", "{home}/bad.md"), false),
			map[string]string{"bad.md": "base64:Y2Fm6Qo="}),
		spec("issue-close", "happy", "gitlab", a("issue-close", "-R", glR, "7", "--reason", "not-planned"), true, on(glWrite("PUT", "/issues/7"), ok(web("issues", 7)))),
		spec("issue-close", "completed", "gitlab", a("issue-close", "-R", glR, "7", "--reason", "completed"), false, on(glWrite("PUT", "/issues/7"), ok(web("issues", 7)))),
		withFiles(spec("comment-create", "happy", "gitlab", a("comment-create", "-R", glR, "issue", "7", "--body-file", "{home}/b.md"), true,
			on(glWrite("POST", "/issues/7/notes"), ok(`{"id": 99, "body": "x"}`)), on(glGet("/issues/7", ""), ok(web("issues", 7)))), bodyFile),
		withFiles(spec("comment-create", "on a merge request", "gitlab", a("comment-create", "-R", glR, "pr", "3", "--body-file", "{home}/b.md"), false,
			on(glWrite("POST", "/merge_requests/3/notes"), ok(`{"id": 99, "body": "x"}`)), on(glGet("/merge_requests/3", ""), ok(web("merge_requests", 3)))), bodyFile),
		withFiles(spec("issue-create", "happy", "gitlab", a("issue-create", "-R", glR, "--title", "New topic", "--body-file", "{home}/b.md", "--label", "factory:intake,support"), true,
			on(glWrite("POST", "/issues"), ok(web("issues", 8)))), bodyFile),
		withFiles(spec("issue-create", "no --label", "gitlab", a("issue-create", "-R", glR, "--title", "T", "--body-file", "{home}/b.md"), false,
			on(glWrite("POST", "/issues"), ok(web("issues", 8)))), bodyFile),
		spec("cr-close", "happy", "gitlab", a("cr-close", "-R", glR, "3"), true, on(glWrite("PUT", "/merge_requests/3"), ok(web("merge_requests", 3)))),
		withFiles(spec("cr-create", "happy", "gitlab", a("cr-create", "-R", glR, "--base", "main", "--head", "factory/7-x", "--title", "Fix #7", "--body-file", "{home}/b.md", "--draft"), true,
			on(glWrite("POST", "/merge_requests"), ok(web("merge_requests", 3)))), bodyFile),
		withFiles(spec("cr-create", "not a draft", "gitlab", a("cr-create", "-R", glR, "--base", "main", "--head", "f", "--title", "Draft: T", "--body-file", "{home}/b.md"), false,
			on(glWrite("POST", "/merge_requests"), ok(web("merge_requests", 3)))), bodyFile),
		spec("cr-ready", "happy", "gitlab", a("cr-ready", "-R", glR, "3"), true,
			on(glGet("/merge_requests/3", ""), ok(glMR(3, "opened", "Draft: Fix #7", true, "null"))), on(glWrite("PUT", "/merge_requests/3"), ok(web("merge_requests", 3)))),
		spec("cr-ready", "already ready", "gitlab", a("cr-ready", "-R", glR, "3"), false,
			on(glGet("/merge_requests/3", ""), ok(glMR(3, "opened", "Fix #7", false, "null"))), on(glWrite("PUT", "/merge_requests/3"), ok(web("merge_requests", 3)))),
		spec("cr-ready", "[Draft] and (Draft) prefixes", "gitlab", a("cr-ready", "-R", glR, "3"), false,
			on(glGet("/merge_requests/3", ""), ok(glMR(3, "opened", "[Draft] Fix #7", true, "null"))), on(glWrite("PUT", "/merge_requests/3"), ok(web("merge_requests", 3)))),
	)
	merged := `{"iid": 3, "state": "merged", "web_url": "https://git.example.com:8443/gitlab/grp/sub/proj/-/merge_requests/3", "merge_error": null}`
	for _, m := range []string{"squash", "merge", "rebase"} {
		out = append(out, spec("cr-merge", m, "gitlab", a("cr-merge", "-R", glR, "3", "--method", m), m == "squash",
			on(glWrite("PUT", "/merge_requests/3/rebase"), ok(`{"rebase_in_progress": true}`)),
			on(glGet("/merge_requests/3", "include_rebase_in_progress=true"), ok(`{"rebase_in_progress": true}`), ok(`{"rebase_in_progress": false, "merge_error": null}`)),
			on(glWrite("PUT", "/merge_requests/3/merge"), ok(merged))))
	}
	out = append(out,
		spec("cr-merge", "rebase fails with merge_error", "gitlab", a("cr-merge", "-R", glR, "3", "--method", "rebase"), false,
			on(glWrite("PUT", "/merge_requests/3/rebase"), ok(`{"rebase_in_progress": true}`)),
			on(glGet("/merge_requests/3", "include_rebase_in_progress=true"), ok(`{"rebase_in_progress": false, "merge_error": "Rebase failed: conflict"}`)),
			on(glWrite("PUT", "/merge_requests/3/merge"), ok(merged))),
		spec("cr-merge", "not merged", "gitlab", a("cr-merge", "-R", glR, "3", "--method", "merge"), false,
			on(glWrite("PUT", "/merge_requests/3/merge"), ok(`{"iid": 3, "state": "opened", "web_url": "https://x/3", "merge_error": "Branch cannot be merged"}`))),
		withFiles(spec("release-create", "happy", "gitlab", a("release-create", "-R", glR, "v1.2.3", "--notes-file", "{home}/b.md"), true,
			on(glWrite("POST", "/releases"), ok(`{"tag_name": "v1.2.3", "_links": {"self": "https://git.example.com:8443/gitlab/grp/sub/proj/-/releases/v1.2.3"}}`))), bodyFile),
	)
	labels := func(names ...string) string {
		var items []string
		for i, n := range names {
			items = append(items, fmt.Sprintf(`{"id": %d, "name": %q, "color": "#ededed", "description": ""}`, 300+i, n))
		}
		return glList(items...)
	}
	lq := "search=factory:blocked&include_ancestor_groups=false"
	out = append(out,
		spec("label-create", "happy: a new label is posted", "gitlab", a("label-create", "-R", glR, "factory:blocked", "--color", "e4e669", "--description", "Waits"), true,
			on(glPage("/labels", lq, 1), ok(labels("factory:blocked-x"))), on(glWrite("POST", "/labels"), ok(`{"id": 1, "name": "factory:blocked"}`))),
		spec("label-create", "an existing label is updated", "gitlab", a("label-create", "-R", glR, "factory:blocked", "--color", "e4e669", "--description", "Waits"), false,
			on(glPage("/labels", lq, 1), ok(labels("factory:blocked-x", "factory:blocked"))), on(glWrite("PUT", "/labels/301"), ok(`{"id": 301, "name": "factory:blocked"}`))),
		spec("label-create", "found on page 3", "gitlab", a("label-create", "-R", glR, "factory:blocked", "--color", "e4e669", "--description", ""), false,
			on(glPage("/labels", lq, 1), ok(labels(manyNames(100)...))), on(glPage("/labels", lq, 2), ok(labels(manyNames(100)...))),
			on(glPage("/labels", lq, 3), ok(labels("factory:blocked"))), on(glWrite("PUT", "/labels/300"), ok(`{"id": 300}`))),
	)
	return out
}

func manyNames(n int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, fmt.Sprintf("factory:blocked-%d", i))
	}
	return out
}
