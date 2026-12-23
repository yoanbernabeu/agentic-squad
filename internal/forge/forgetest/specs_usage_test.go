package forgetest

// Usage and config errors: exit 2 and 3, no gh or glab call, on both forges.

func usageSpecs() []Spec {
	lockVerbs := []struct {
		verb string
		pre  []string
	}{{"issue-claim", a("7", "--with", "factory:ready")}, {"issue-take", a("--any", "factory:ready")}, {"issue-taken", a("--any", "factory:ready")}}
	rows := []struct {
		name string
		args []string
	}{
		{"no argument", nil},
		{"unknown verb", a("issue-delete", "-R", "o/r", "7")},
		{"no -R", a("cr-diff", "9")},
		{"-R not right after the verb", a("cr-diff", "9", "-R", "o/r")},
		{"-R without its value", a("cr-diff", "-R")},
		{"repo o", a("cr-diff", "-R", "o", "9")},
		{"repo ../r", a("cr-diff", "-R", "../r", "9")},
		{"repo ./r", a("cr-diff", "-R", "./r", "9")},
		{"repo o/..", a("cr-diff", "-R", "o/..", "9")},
		{"repo o/.", a("cr-diff", "-R", "o/.", "9")},
		{"repo o//r", a("cr-diff", "-R", "o//r", "9")},
		{"repo with a space", a("cr-diff", "-R", "o/r x", "9")},
		{"number 0", a("issue-view", "-R", "o/r", "0")},
		{"number 07", a("issue-view", "-R", "o/r", "07")},
		{"number -1", a("issue-view", "-R", "o/r", "-1")},
		{"number x", a("issue-view", "-R", "o/r", "x")},
		{"number missing", a("issue-view", "-R", "o/r")},
		{"run id 0", a("run-watch", "-R", "o/r", "0")},
		{"issue-body without --body-file", a("issue-body", "-R", "o/r", "7")},
		{"cr-create without --base", a("cr-create", "-R", "o/r", "--head", "f", "--title", "T", "--body-file", "b.md")},
		{"unknown option", a("cr-diff", "-R", "o/r", "9", "--color")},
		{"option given twice", a("issue-close", "-R", "o/r", "7", "--reason", "completed", "--reason", "completed")},
		{"option without its value", a("issue-close", "-R", "o/r", "7", "--reason")},
		{"--title -x", a("cr-create", "-R", "o/r", "--base", "main", "--head", "f", "--title", "-x", "--body-file", "b.md")},
		{"--description -x", a("label-create", "-R", "o/r", "x", "--color", "00ff00", "--description", "-x")},
		{"label a b", a("issue-labels", "-R", "o/r", "7", "--add", "a b")},
		{`label a"b`, a("issue-labels", "-R", "o/r", "7", "--add", `a"b`)},
		{"label empty", a("issue-next", "-R", "o/r", "--with", "", "--without", "c")},
		{"label a,,b", a("issue-labels", "-R", "o/r", "7", "--add", "a,,b")},
		{"label a,", a("issue-labels", "-R", "o/r", "7", "--add", "a,")},
		{"label ,", a("issue-labels", "-R", "o/r", "7", "--add", ",")},
		{"label with a tab", a("issue-labels", "-R", "o/r", "7", "--add", "a\tb")},
		{"label with a newline", a("issue-labels", "-R", "o/r", "7", "--add", "a\nb")},
		{"issue-labels with neither --add nor --remove", a("issue-labels", "-R", "o/r", "7")},
		{"reason later", a("issue-close", "-R", "o/r", "7", "--reason", "later")},
		{"method fast", a("cr-merge", "-R", "o/r", "9", "--method", "fast")},
		{"tag 1.2.3", a("release-create", "-R", "o/r", "1.2.3", "--notes-file", "n.md")},
		{"tag v1.2", a("release-create", "-R", "o/r", "v1.2", "--notes-file", "n.md")},
		{"colour ff00", a("label-create", "-R", "o/r", "x", "--color", "ff00", "--description", "d")},
		{"colour #5319e7", a("label-create", "-R", "o/r", "x", "--color", "#5319e7", "--description", "d")},
		{"an extra argument", a("cr-diff", "-R", "o/r", "9", "10")},
		{"comments kind mr", a("comments", "-R", "o/r", "mr", "7")},
		{"comment-create kind mr", a("comment-create", "-R", "o/r", "mr", "7", "--body-file", "b.md")},
		{"issue-create without --title", a("issue-create", "-R", "o/r", "--body-file", "b.md")},
		{"issue-create label a b", a("issue-create", "-R", "o/r", "--title", "T", "--body-file", "b.md", "--label", "a b")},
		{"cr-close no number", a("cr-close", "-R", "o/r")},
		{"run-list --branch without value", a("run-list", "-R", "o/r", "--branch")},
		{"run-list positional", a("run-list", "-R", "o/r", "7")},
		// The reserved labels: owner:topic and factory:human-owned.
		{"issue-labels --add owner:topic", a("issue-labels", "-R", "o/r", "7", "--add", "owner:topic")},
		{"accepted: issue-labels --remove Owner:Topic (only --add is refused)", a("issue-labels", "-R", "o/r", "7", "--remove", "Owner:Topic")},
		{"accepted: issue-create --label owner:topic", a("issue-create", "-R", "o/r", "--title", "T", "--body-file", "b.md", "--label", "a,owner:topic")},
		{"accepted: label-create OWNER:TOPIC", a("label-create", "-R", "o/r", "OWNER:TOPIC", "--color", "0052cc", "--description", "d")},
		{"issue-labels --add factory:human-owned", a("issue-labels", "-R", "o/r", "7", "--add", "factory:human-owned")},
		{"issue-labels --add Factory:Human-Owned among others", a("issue-labels", "-R", "o/r", "7", "--add", "factory:ready-for-dev,Factory:Human-Owned")},
		{"issue-labels --remove FACTORY:HUMAN-OWNED", a("issue-labels", "-R", "o/r", "7", "--remove", "factory:in-progress,FACTORY:HUMAN-OWNED", "--add", "factory:in-review")},
		{"issue-claim --lock factory:human-owned", a("issue-claim", "-R", "o/r", "7", "--with", "factory:ready-for-dev", "--lock", "factory:human-owned")},
		{"issue-take --lock factory:human-owned", a("issue-take", "-R", "o/r", "--any", "factory:ready-for-dev", "--lock", "factory:human-owned")},
		{"issue-taken --lock factory:human-owned", a("issue-taken", "-R", "o/r", "--any", "factory:ready-for-dev", "--lock", "factory:human-owned")},
		// issue-stale and issue-locked-at.
		{"issue-stale without --hours", a("issue-stale", "-R", "o/r", "--lock", "l", "--inputs", "i", "--asked", "a", "--go", "g", "--no-go", "n")},
		{"issue-stale --hours 169", a("issue-stale", "-R", "o/r", "--lock", "l", "--hours", "169", "--inputs", "i", "--asked", "a", "--go", "g", "--no-go", "n")},
		{"issue-stale --hours -1", a("issue-stale", "-R", "o/r", "--lock", "l", "--hours", "-1", "--inputs", "i", "--asked", "a", "--go", "g", "--no-go", "n")},
		{"issue-stale --hours 06", a("issue-stale", "-R", "o/r", "--lock", "l", "--hours", "06", "--inputs", "i", "--asked", "a", "--go", "g", "--no-go", "n")},
		{"issue-stale --hours 1.5", a("issue-stale", "-R", "o/r", "--lock", "l", "--hours", "1.5", "--inputs", "i", "--asked", "a", "--go", "g", "--no-go", "n")},
		{"issue-stale --lock in --inputs", a("issue-stale", "-R", "o/r", "--lock", "l", "--hours", "6", "--inputs", "i,l", "--asked", "a", "--go", "g", "--no-go", "n")},
		{"issue-stale --lock equal to --asked", a("issue-stale", "-R", "o/r", "--lock", "l", "--hours", "6", "--inputs", "i", "--asked", "l", "--go", "g", "--no-go", "n")},
		{"issue-stale --lock equal to --go", a("issue-stale", "-R", "o/r", "--lock", "l", "--hours", "6", "--inputs", "i", "--asked", "a", "--go", "l", "--no-go", "n")},
		{"issue-stale --lock equal to --no-go", a("issue-stale", "-R", "o/r", "--lock", "l", "--hours", "6", "--inputs", "i", "--asked", "a", "--go", "g", "--no-go", "l")},
		{"issue-locked-at without --lock", a("issue-locked-at", "-R", "o/r", "10")},
		{"issue-locked-at 010", a("issue-locked-at", "-R", "o/r", "010", "--lock", "l")},
		// release-queue and the split verbs.
		{"release-queue without --without", a("release-queue", "-R", "o/r", "--steps", "factory:ready-to-release")},
		{"release-queue a positional", a("release-queue", "-R", "o/r", "7", "--steps", "s", "--without", "w")},
		{"release-queue --steps a b", a("release-queue", "-R", "o/r", "--steps", "a b", "--without", "w")},
		{"split-check one number", a("split-check", "-R", "o/r", "10")},
		{"split-check comment 0", a("split-check", "-R", "o/r", "10", "0")},
		{"issue-split no number", a("issue-split", "-R", "o/r")},
		{"issue-part 07", a("issue-part", "-R", "o/r", "07")},
		{"issue-deps no number", a("issue-deps", "-R", "o/r")},
		{"issue-owner-topic x", a("issue-owner-topic", "-R", "o/r", "x")},
	}
	for _, lv := range lockVerbs {
		for _, r := range []struct {
			name string
			tail []string
		}{
			{"--lock missing", nil},
			{"--lock a,b", a("--lock", "a,b")},
			{"--lock also in --without", a("--without", "factory:in-progress", "--lock", "factory:in-progress")},
			{"a --without label with a space", a("--without", "a b", "--lock", "l")},
			{"an unknown option", a("--lock", "l", "--bogus", "1")},
		} {
			rows = append(rows, struct {
				name string
				args []string
			}{lv.verb + " " + r.name, append(append(a(lv.verb, "-R", "o/r"), lv.pre...), r.tail...)})
		}
	}
	rows = append(rows,
		struct {
			name string
			args []string
		}{"issue-claim --any ,", a("issue-claim", "-R", "o/r", "7", "--with", "w", "--any", ",", "--lock", "l")},
		struct {
			name string
			args []string
		}{"issue-claim without --with", a("issue-claim", "-R", "o/r", "7", "--lock", "l")},
		struct {
			name string
			args []string
		}{"issue-take --lock also in --any", a("issue-take", "-R", "o/r", "--any", "a,l", "--lock", "l")},
		struct {
			name string
			args []string
		}{"issue-take a number", a("issue-take", "-R", "o/r", "7", "--any", "a", "--lock", "l")},
		struct {
			name string
			args []string
		}{"issue-take --any twice", a("issue-take", "-R", "o/r", "--any", "a", "--any", "b", "--lock", "l")},
		struct {
			name string
			args []string
		}{"issue-count --without a b", a("issue-count", "-R", "o/r", "--with", "w", "--any", "a", "--without", "a b")},
	)
	var out []Spec
	for _, r := range rows {
		for _, forge := range []string{"github", "gitlab"} {
			out = append(out, spec("", "usage: "+r.name, forge, r.args, false))
		}
		// A usage error comes before a config error.
		out = append(out, withConfig(spec("", "usage before config: "+r.name, "github", r.args, false), "-"))
	}

	// Accepted arguments (the forge's answer passes through).
	for _, r := range []struct {
		name string
		args []string
		key  string
	}{
		{"repo o.x-y_z/r.e-p", a("cr-diff", "-R", "o.x-y_z/r.e-p", "9"), "gh pr diff 9 -R o.x-y_z/r.e-p"},
		{"number 1", a("issue-view", "-R", "o/r", "1"), "gh issue view 1"},
		{"number 10", a("issue-view", "-R", "o/r", "10"), "gh issue view 10"},
		{"run id 10", a("run-watch", "-R", "o/r", "10"), "gh run watch 10"},
		{"tag v1.2.3", a("release-create", "-R", "o/r", "v1.2.3", "--notes-file", "n.md"), "gh release create v1.2.3"},
		{"label with a colon and a dot", a("issue-labels", "-R", "o/r", "7", "--add", "factory:ready-for-dev,v1.2"), "gh issue edit 7"},
		{"owner:topic in issue-next is a read", a("issue-next", "-R", "o/r", "--with", "owner:topic", "--without", "x"), "gh issue list"},
		{"--description empty", a("label-create", "-R", "o/r", "x", "--color", "00ff00", "--description", ""), "gh label create"},
	} {
		out = append(out, spec("", "accepted: "+r.name, "github", r.args, false, on(r.key, ok("ok\n"))))
	}

	// Config errors: exit 3, one line, no call.
	view := a("issue-view", "-R", "o/r", "7")
	nested := a("issue-view", "-R", "grp/sub/proj", "7")
	for _, c := range []struct {
		name, config string
		args         []string
	}{
		{"missing", "-", view},
		{"invalid JSON", "{\"type\": \"github\",\n", view},
		{"not an object", "[]\n", view},
		{"no type", `{"url": "https://github.com"}`, view},
		{"type forgejo", `{"type": "forgejo", "url": "https://codeberg.org"}`, view},
		{"type GitHub", `{"type": "GitHub", "url": "https://github.com"}`, view},
		{"type empty", `{"type": "", "url": "https://github.com"}`, view},
		{"type not a string", `{"type": 1, "url": "https://github.com"}`, view},
		{"github url http", `{"type": "github", "url": "http://github.com"}`, view},
		{"github url enterprise", `{"type": "github", "url": "https://github.example.com"}`, view},
		{"unknown key", `{"type": "github", "url": "https://github.com", "token": "x"}`, view},
		{"empty file", "", view},
		{"gitlab url absent", `{"type": "gitlab"}`, view},
		{"gitlab url null", `{"type": "gitlab", "url": null}`, view},
		{"gitlab url empty", `{"type": "gitlab", "url": ""}`, view},
		{"accepted: gitlab url 443", `{"type": "gitlab", "url": "https://gitlab.com:443"}`, view},
		{"gitlab url http", `{"type": "gitlab", "url": "http://gitlab.com"}`, view},
		{"gitlab url no scheme", `{"type": "gitlab", "url": "gitlab.com"}`, view},
		{"gitlab url trailing slash", `{"type": "gitlab", "url": "https://gitlab.com/"}`, view},
		{"gitlab url user", `{"type": "gitlab", "url": "https://user@gitlab.com"}`, view},
		{"gitlab url query", `{"type": "gitlab", "url": "https://gitlab.com?x=1"}`, view},
		{"gitlab url fragment", `{"type": "gitlab", "url": "https://gitlab.com#x"}`, view},
		{"gitlab url port 0", `{"type": "gitlab", "url": "https://gitlab.com:0"}`, view},
		{"gitlab url port 65536", `{"type": "gitlab", "url": "https://gitlab.com:65536"}`, view},
		{"gitlab url port 08443", `{"type": "gitlab", "url": "https://gitlab.com:08443"}`, view},
		{"gitlab url no host", `{"type": "gitlab", "url": "https://:8443"}`, view},
		{"gitlab url space", `{"type": "gitlab", "url": "https://git lab.com"}`, view},
		{"gitlab url double slash", `{"type": "gitlab", "url": "https://gitlab.com//x"}`, view},
		{"gitlab unknown key", `{"type": "gitlab", "url": "https://gitlab.com", "token": "x"}`, view},
		{"nested repo on github", "github", nested},
		{"nested repo, config missing", "-", nested},
		{"nested repo, config broken", "{", nested},
		{"nested repo, gitlab url refused", `{"type": "gitlab", "url": "http://gitlab.com"}`, nested},
		{"nested repo with ..", "gitlab", a("issue-view", "-R", "grp/../proj", "7")},
		{"nested repo with an empty part", "gitlab", a("issue-view", "-R", "grp//proj", "7")},
	} {
		out = append(out, withConfig(spec("", "config: "+c.name, "github", c.args, false), c.config))
	}
	// Accepted GitLab urls and nested repos: the call goes to the right host and project.
	for _, c := range []struct{ name, config, repo, key string }{
		{"gitlab.com", `{"type": "gitlab", "url": "https://gitlab.com"}`, "o/r", "glab api --hostname gitlab.com https://gitlab.com/api/v4/projects/o%2Fr/issues/7"},
		{"an IP and a port", `{"type": "gitlab", "url": "https://10.0.0.5:8443"}`, "o/r", "glab api --hostname 10.0.0.5:8443 https://10.0.0.5:8443/api/v4/projects/o%2Fr/issues/7"},
		{"four levels", "gitlab", "a/b/c/d/proj", glA + GitLabAPI + "projects/a%2Fb%2Fc%2Fd%2Fproj/issues/7"},
		{"dots", "gitlab", "my.group/my.proj", glA + GitLabAPI + "projects/my.group%2Fmy.proj/issues/7"},
	} {
		out = append(out, withConfig(spec("", "gitlab target: "+c.name, "gitlab", a("issue-view", "-R", c.repo, "7"), false,
			on(c.key, ok(glIssue(7, "opened", "b", "x")))), c.config))
	}
	// gh or glab not installed.
	out = append(out,
		withMissing(spec("", "gh not installed", "github", view, false), "gh"),
		withMissing(spec("", "glab not installed", "gitlab", a("issue-view", "-R", glR, "7"), false), "glab"),
		withMissing(spec("", "a GitLab home never runs gh", "gitlab", a("issue-view", "-R", glR, "7"), false,
			on(glGet("/issues/7", ""), ok(glIssue(7, "opened", "b", "x")))), "gh"),
	)
	return out
}
