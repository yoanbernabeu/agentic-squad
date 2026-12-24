// Package github is the GitHub adapter of the forge helper: every verb through the gh command
// line tool, most of them one command with gh's own output and exit code. The server's gh sign-in
// is the credential.
package github

import (
	"os"
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

const (
	issueFields = "number,title,body,author,labels,state"
	crFields    = "number,title,body,author,labels,state,headRefName,isDraft"
)

var reasons = map[string]string{"not-planned": "not planned", "completed": "completed"}

// GitHub is the adapter. It holds nothing: every call reads the forge again.
type GitHub struct{}

// New returns the adapter.
func New() *GitHub { return &GitHub{} }

// Kind implements forge.Forge.
func (*GitHub) Kind() string { return "github" }

// Command is the gh argv of a pass-through verb (a list, never a string).
func Command(verb, repo string, a forge.Args) []string {
	n := a.S("n")
	join := func(k string) string { return strings.Join(a.L(k), ",") }
	switch verb {
	case "issue-next":
		search := "label:" + join("--with") + " -label:" + join("--without")
		return []string{"gh", "issue", "list", "-R", repo, "--state", "open", "--search", search,
			"--json", "number", "-q", ".[0].number"}
	case "issue-count":
		var names, skip []string
		for _, x := range a.L("--any") {
			names = append(names, `.name == "`+x+`"`)
		}
		query := "[.[] | select(any(.labels[]; " + strings.Join(names, " or ") + "))] | length"
		if a.Has("--without") {
			for _, x := range a.L("--without") {
				skip = append(skip, `.name == "`+x+`"`)
			}
			query = "[.[] | select(any(.labels[]; " + strings.Join(names, " or ") + ")) | select(any(.labels[]; " +
				strings.Join(skip, " or ") + ") | not)] | length"
		}
		return []string{"gh", "issue", "list", "-R", repo, "--state", "open", "--label", join("--with"),
			"--json", "labels", "-q", query}
	case "issue-list":
		return []string{"gh", "issue", "list", "-R", repo, "--state", "open", "--limit", "1000",
			"--json", "number,labels,body"}
	case "issue-search":
		argv := []string{"gh", "issue", "list", "-R", repo, "--label", join("--label")}
		if a.Has("--search") {
			argv = append(argv, "--search", a.S("--search"))
		}
		return argv
	case "issue-view":
		return []string{"gh", "issue", "view", n, "-R", repo, "--json", issueFields}
	case "issue-labels":
		argv := []string{"gh", "issue", "edit", n, "-R", repo}
		if a.Has("--remove") {
			argv = append(argv, "--remove-label", join("--remove"))
		}
		if a.Has("--add") {
			argv = append(argv, "--add-label", join("--add"))
		}
		return argv
	case "issue-body":
		return []string{"gh", "issue", "edit", n, "-R", repo, "--body-file", a.S("--body-file")}
	case "issue-close":
		return []string{"gh", "issue", "close", n, "-R", repo, "--reason", reasons[a.S("--reason")]}
	case "cr-view":
		return []string{"gh", "pr", "view", n, "-R", repo, "--json", crFields}
	case "cr-diff":
		return []string{"gh", "pr", "diff", n, "-R", repo}
	case "cr-checks":
		argv := []string{"gh", "pr", "checks", n, "-R", repo}
		if a.B("--watch") {
			argv = append(argv, "--watch")
		}
		return argv
	case "cr-ready":
		return []string{"gh", "pr", "ready", n, "-R", repo}
	case "cr-create":
		argv := []string{"gh", "pr", "create", "-R", repo, "--base", a.S("--base"), "--head", a.S("--head"),
			"--title", a.S("--title"), "--body-file", a.S("--body-file")}
		if a.B("--draft") {
			argv = append(argv, "--draft")
		}
		return argv
	case "release-create":
		return []string{"gh", "release", "create", a.S("tag"), "-R", repo, "--notes-file", a.S("--notes-file")}
	case "run-watch":
		return []string{"gh", "run", "watch", a.S("run_id"), "-R", repo}
	case "label-create":
		return []string{"gh", "label", "create", a.S("name"), "-R", repo, "--color", a.S("--color"),
			"--description", a.S("--description"), "--force"}
	case "comment-create":
		return []string{"gh", a.S("kind"), "comment", n, "-R", repo, "--body-file", a.S("--body-file")}
	case "issue-create":
		argv := []string{"gh", "issue", "create", "-R", repo, "--title", a.S("--title"), "--body-file", a.S("--body-file")}
		if a.Has("--label") {
			argv = append(argv, "--label", join("--label"))
		}
		return argv
	case "cr-close":
		return []string{"gh", "pr", "close", n, "-R", repo}
	case "run-list":
		argv := []string{"gh", "run", "list", "-R", repo, "--limit", "20",
			"--json", "databaseId,workflowName,headBranch,status,conclusion,createdAt,url"}
		if a.Has("--branch") {
			argv = append(argv, "--branch", a.S("--branch"))
		}
		return argv
	}
	panic("github: no command for " + verb)
}

// Do implements forge.Forge: the helpers' verbs in process, every other verb through gh with
// the helper's own stdin, stdout and stderr.
func (g *GitHub) Do(e *forge.Env, verb, repo string, a forge.Args) int {
	switch verb {
	case "comments":
		return Comments(e, repo, a.S("kind"), a.S("n"))
	case "issue-deps":
		return Deps(e, repo, a.S("n"))
	case "issue-owner-topic":
		return OwnerTopic(e, repo, a.S("n"))
	case "issue-opened-by-owner":
		return OpenedByOwner(e, repo, a.S("n"))
	case "cr-merge":
		return Merge(e, repo, a.S("n"), a.S("--method"), a.S("--match-head"))
	}
	if verb == "issue-create" || verb == "issue-body" {
		tmp, ok := markBody(e, verb, repo, a)
		if tmp != "" {
			defer os.Remove(tmp)
		}
		if !ok {
			return 1
		}
	}
	argv := Command(verb, repo, a)
	rc, err := e.Run.Run(argv, e.Stdin, e.Stdout, e.Stderr)
	if err != nil {
		e.Errf("forge: could not run %s: %s\n", argv[0], forge.Strerror(err))
		return 1
	}
	return rc
}

// markBody makes --body-file the text to send (forge.Mark): the caller's own file, or a temporary
// one, tmp, which the caller of markBody removes. ok is false, with the reason on stderr, when
// nothing may be sent.
func markBody(e *forge.Env, verb, repo string, a forge.Args) (tmp string, ok bool) {
	path := a.S("--body-file")
	text, err := forge.ReadText(path)
	if err != nil {
		e.Errf("forge: %s: %s\n", verb, err)
		return "", false
	}
	if verb == "issue-body" {
		current, ok := currentBody(e, verb, repo, a.S("n"))
		if !ok {
			return "", false
		}
		// Only a regular file can be read again by gh: a pipe is empty by now.
		info, err := os.Stat(path)
		if !forge.Marked(current) && err == nil && info.Mode().IsRegular() {
			return "", true
		}
		if forge.Marked(current) {
			text = forge.Mark(text)
		}
	} else {
		text = forge.Mark(text)
	}
	if tmp, err = bodyFile(text); err != nil {
		e.Errf("forge: %s: %s\n", verb, err)
		return "", false
	}
	a["--body-file"] = tmp
	return tmp, true
}

// currentBody is the body of an issue as the forge holds it now; ok is false, with the reason on
// stderr, when it cannot be read.
func currentBody(e *forge.Env, verb, repo, n string) (string, bool) {
	var out []byte
	rc, ok := call(e, verb, []string{"gh", "issue", "view", n, "-R", repo, "--json", "body"}, &out)
	if !ok {
		return "", false
	}
	if rc != 0 {
		e.Errf("forge: %s: could not read #%s\n", verb, n)
		return "", false
	}
	v, err, utf8ok := pyjson.LoadsBytes(out)
	o, isObj := v.(*pyjson.Object)
	if utf8ok && err == nil && isObj && o.Has("body") {
		if body, err := textOf(o.Get("body"), "the body"); err == nil {
			return body, true
		}
	}
	e.Errf("forge: %s: could not read #%s: unexpected answer\n", verb, n)
	return "", false
}

// claimState reads gh's JSON of `issue view --json state,labels`: open, and the label names.
func claimState(raw []byte) (bool, []string, bool) {
	v, err, ok := pyjson.LoadsBytes(raw)
	if !ok || err != nil {
		return false, nil, false
	}
	o, isObj := v.(*pyjson.Object)
	if !isObj {
		return false, nil, false
	}
	labels, isList := o.Get("labels").([]any)
	if !isList {
		return false, nil, false
	}
	state := "" // str(data.get("state", ""))
	if o.Has("state") {
		state = pyjson.PyStr(o.Get("state"))
	}
	return strings.ToUpper(state) == "OPEN", names(labels), true
}

// names are the label names of a gh label list: the "name" of each object, when a string.
func names(labels []any) []string {
	out := []string{}
	for _, x := range labels {
		if o, ok := x.(*pyjson.Object); ok {
			if s, ok := o.Get("name").(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// TakeIssues reads gh's JSON list of issues with their labels. ok is false on an unexpected shape.
func TakeIssues(raw []byte) ([]forge.Issue, bool) {
	v, err, ok := pyjson.LoadsBytes(raw)
	if !ok || err != nil {
		return nil, false
	}
	list, isList := v.([]any)
	if !isList {
		return nil, false
	}
	out := []forge.Issue{}
	for _, item := range list {
		o, isObj := item.(*pyjson.Object)
		if !isObj {
			return nil, false
		}
		labels, isList := o.Get("labels").([]any)
		if !isList {
			return nil, false
		}
		n, isInt := o.Get("number").(int64)
		if !isInt || n < 1 {
			return nil, false
		}
		out = append(out, forge.Issue{N: int(n), Names: names(labels)})
	}
	return out, true
}

func claimRead(repo, n string) []string {
	return []string{"gh", "issue", "view", n, "-R", repo, "--json", "state,labels"}
}

func takeList(repo, label string) []string {
	return []string{"gh", "issue", "list", "-R", repo, "--state", "open", "--label", label,
		"--limit", "1000", "--json", "number,labels"}
}

// ClaimLocked implements forge.Forge.
func (g *GitHub) ClaimLocked(e *forge.Env, repo string, a forge.Args) int {
	n := a.S("n")
	read := claimRead(repo, n)
	out, rc, err := e.Output(read, e.Stdin, e.Stderr)
	if err != nil {
		e.Errf("forge: could not run %s: %s\n", read[0], forge.Strerror(err))
		return 1
	}
	if rc != 0 {
		e.Errf("forge: issue-claim: could not read #%s\n", n)
		return 1
	}
	open, labels, ok := claimState(out)
	if !ok {
		e.Errf("forge: issue-claim: could not read #%s: unexpected answer\n", n)
		return 1
	}
	if reason := forge.NotFree(open, labels, a); reason != "" {
		e.Errf("forge: issue-claim: #%s is not free (%s)\n", n, reason)
		return 4
	}
	edit := []string{"gh", "issue", "edit", n, "-R", repo, "--add-label", a.S("--lock")}
	rc, err = e.Run.Run(edit, e.Stdin, e.Stderr, e.Stderr)
	if err != nil {
		e.Errf("forge: could not run %s: %s\n", edit[0], forge.Strerror(err))
		return 1
	}
	if rc != 0 {
		e.Errf("forge: issue-claim: could not add %s to #%s\n", a.S("--lock"), n)
		return 1
	}
	e.Outf("claimed #%s\n", n)
	return 0
}

// call runs a forge command for the lock verbs: false (said on stderr) when it cannot start.
func call(e *forge.Env, verb string, argv []string, stdout *[]byte) (int, bool) {
	var rc int
	var err error
	if stdout != nil {
		*stdout, rc, err = e.Output(argv, e.Stdin, e.Stderr)
	} else {
		rc, err = e.Run.Run(argv, e.Stdin, e.Stderr, e.Stderr)
	}
	if err != nil {
		e.Errf("forge: %s: could not run %s: %s\n", verb, argv[0], forge.Strerror(err))
		return 0, false
	}
	return rc, true
}

// Labelled implements forge.Forge.
func (g *GitHub) Labelled(e *forge.Env, verb, repo, label string) ([]forge.Issue, bool) {
	var out []byte
	rc, ok := call(e, verb, takeList(repo, label), &out)
	if !ok {
		return nil, false
	}
	if rc != 0 {
		e.Errf("forge: %s: could not list the issues with %s\n", verb, label)
		return nil, false
	}
	issues, ok := TakeIssues(out)
	if !ok {
		e.Errf("forge: %s: could not list the issues with %s: unexpected answer\n", verb, label)
		return nil, false
	}
	return issues, true
}

// IssueState implements forge.Forge.
func (g *GitHub) IssueState(e *forge.Env, verb, repo string, n int, quiet bool) (bool, []string, bool) {
	var out []byte
	rc, ok := call(e, verb, claimRead(repo, itoa(n)), &out)
	if !ok {
		return false, nil, false
	}
	if rc != 0 {
		if !quiet {
			e.Errf("forge: %s: could not read #%d\n", verb, n)
		}
		return false, nil, false
	}
	open, labels, ok := claimState(out)
	if !ok {
		if !quiet {
			e.Errf("forge: %s: could not read #%d: unexpected answer\n", verb, n)
		}
		return false, nil, false
	}
	return open, labels, true
}

// SetLock implements forge.Forge.
func (g *GitHub) SetLock(e *forge.Env, verb, repo string, n int, lock string, add bool) bool {
	flag := "--remove-label"
	if add {
		flag = "--add-label"
	}
	rc, ok := call(e, verb, []string{"gh", "issue", "edit", itoa(n), "-R", repo, flag, lock}, nil)
	if !ok {
		return false
	}
	if rc != 0 {
		if add {
			e.Errf("forge: %s: could not add %s to #%d\n", verb, lock, n)
		}
		return false
	}
	return true
}

func itoa(n int) string { return pyjson.PyStr(int64(n)) }

var _ forge.Forge = (*GitHub)(nil)
