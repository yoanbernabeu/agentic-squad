package github

import (
	"io"
	"math/big"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/deps"
	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

// The trusted authors: `author_association` exactly OWNER, MEMBER or COLLABORATOR.
var trustedAssoc = []string{"OWNER", "MEMBER", "COLLABORATOR"}

type ghError struct{ msg string }

func (e *ghError) Error() string { return e.msg }

func trusted(item *pyjson.Object) bool {
	s, ok := item.Get("author_association").(string)
	return ok && forge.Contains(trustedAssoc, s)
}

// text is comments.py's text(): "" for None, else str(value).
func text(v any) string {
	if v == nil {
		return ""
	}
	return pyjson.PyStr(v)
}

// fetch is comments.py's fetch: every item of `gh api --paginate <endpoint>` (gh's stderr dropped).
func fetch(e *forge.Env, endpoint string) ([]*pyjson.Object, error) {
	out, rc, err := e.Output([]string{"gh", "api", "--paginate", endpoint}, e.Stdin, nil)
	if err != nil {
		return nil, &ghError{"could not run gh"}
	}
	if rc != 0 {
		return nil, &ghError{"gh exited with code " + itoa(rc)}
	}
	if !utf8.Valid(out) {
		return nil, &ghError{"invalid JSON: output is not UTF-8"}
	}
	items, perr := pyjson.Pages(string(out))
	if perr != nil {
		return nil, &ghError{perr.Error()}
	}
	return items, nil
}

var kindOrder = map[string]int{"comment": 0, "review": 1, "inline": 2}

type block struct {
	time  string
	order int
	idInt *big.Int // nil: the id is not an int, idStr sorts it after every int
	idStr string
	text  string
}

func less(a, b block) bool {
	if a.time != b.time {
		return a.time < b.time
	}
	if a.order != b.order {
		return a.order < b.order
	}
	if (a.idInt == nil) != (b.idInt == nil) {
		return a.idInt != nil
	}
	if a.idInt != nil {
		return a.idInt.Cmp(b.idInt) < 0
	}
	return a.idStr < b.idStr
}

func edited(item *pyjson.Object) string {
	created, updated := item.Get("created_at"), item.Get("updated_at")
	if pyjson.Truthy(updated) && !pyjson.Equal(updated, created) {
		return ", edited " + pyjson.PyStr(updated)
	}
	return ""
}

func makeBlock(kind string, item *pyjson.Object) (block, bool) {
	login := "ghost"
	if user, ok := item.Get("user").(*pyjson.Object); ok && user.Get("login") != nil {
		login = text(user.Get("login"))
	}
	var when any
	extra := ""
	if kind == "review" {
		when = item.Get("submitted_at")
		if !pyjson.Truthy(when) {
			return block{}, false // a pending review is not submitted yet
		}
		extra = " [" + text(item.Get("state")) + "]"
	} else {
		when = item.Get("created_at")
		if kind == "inline" {
			line := item.Get("line")
			if line == nil {
				line = item.Get("original_line")
			}
			at := "?"
			if line != nil {
				at = pyjson.PyStr(line)
			}
			extra = " on " + text(item.Get("path")) + ":" + at
		}
		extra += edited(item)
	}
	t := text(when)
	body := strings.ReplaceAll(text(item.Get("body")), "\r\n", "\n")
	header := "--- " + kind + " " + text(item.Get("id")) + " by @" + login + " (" + item.Get("author_association").(string) +
		") at " + t + extra
	b := block{time: t, order: kindOrder[kind], text: header + "\n" + text(item.Get("html_url")) + "\n" + body + "\n\n"}
	switch id := item.Get("id").(type) {
	case int64:
		b.idInt = big.NewInt(id)
	case pyjson.BigInt:
		b.idInt, _ = new(big.Int).SetString(string(id), 10)
	default:
		b.idStr = text(id)
	}
	return b, true
}

// CommentsText is comments.py's output: the trusted comments of an issue or a PR (for a PR,
// review bodies and inline review comments too), oldest first. On a failure it says so on
// stderr (one `comments.py:` line) and ok is false.
func CommentsText(e *forge.Env, repo, kind, n string) (string, bool) {
	type call struct{ kind, endpoint string }
	calls := []call{{"comment", "repos/" + repo + "/issues/" + n + "/comments"}}
	if kind == "pr" {
		calls = append(calls, call{"review", "repos/" + repo + "/pulls/" + n + "/reviews"},
			call{"inline", "repos/" + repo + "/pulls/" + n + "/comments"})
	}
	var blocks []block
	for _, c := range calls {
		items, err := fetch(e, c.endpoint)
		if err != nil {
			e.Errf("comments.py: %s: %s\n", c.endpoint, err)
			return "", false
		}
		for _, item := range items {
			if trusted(item) {
				if b, ok := makeBlock(c.kind, item); ok {
					blocks = append(blocks, b)
				}
			}
		}
	}
	sort.SliceStable(blocks, func(i, j int) bool { return less(blocks[i], blocks[j]) })
	var out strings.Builder
	for _, b := range blocks {
		out.WriteString(b.text)
	}
	if out.Len() == 0 {
		return "No comments from trusted authors.\n", true
	}
	return out.String(), true
}

// Comments is the comments verb: 0, or 1 when a gh call fails (nothing on stdout).
func Comments(e *forge.Env, repo, kind, n string) int {
	out, ok := CommentsText(e, repo, kind, n)
	if !ok {
		return 1
	}
	e.Outf("%s", out)
	return 0
}

// --- issue-deps: deps.py's GitHub part ------------------------------------------------------

type notFound struct{}

func (notFound) Error() string { return "not found" }

// getObject is one JSON object from `gh api <endpoint>`: notFound on HTTP 404/410.
func getObject(e *forge.Env, endpoint string) (*pyjson.Object, error) {
	var errb strings.Builder
	out, rc, err := e.Output([]string{"gh", "api", endpoint}, e.Stdin, &errb)
	if err != nil {
		return nil, &ghError{"could not run gh"}
	}
	if rc != 0 {
		s := errb.String()
		if strings.Contains(s, "(HTTP 404)") || strings.Contains(s, "(HTTP 410)") {
			return nil, notFound{}
		}
		return nil, &ghError{"gh exited with code " + itoa(rc)}
	}
	v, perr, ok := pyjson.LoadsBytes(out)
	if !ok || perr != nil {
		return nil, &ghError{"invalid JSON"}
	}
	o, isObj := v.(*pyjson.Object)
	if !isObj {
		return nil, &ghError{"wrong shape: expected a JSON object"}
	}
	return o, nil
}

func textOf(v any, what string) (string, error) {
	if v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", &ghError{"wrong shape: " + what + " is not a string"}
	}
	return s, nil
}

func depState(issue *pyjson.Object) (string, error) {
	if issue.Has("pull_request") {
		return "not-found", nil
	}
	switch s := issue.Get("state"); {
	case pyjson.Equal(s, "open"):
		return "open", nil
	case pyjson.Equal(s, "closed"):
		r := issue.Get("state_reason")
		if pyjson.Equal(r, "not_planned") || pyjson.Equal(r, "duplicate") {
			return "not-planned", nil
		}
		return "completed", nil
	}
	return "", &ghError{"wrong shape: no open or closed state"}
}

func depsRun(e *forge.Env, repo, number string) (string, error) {
	endpoint := "repos/" + repo + "/issues/" + number
	topic, err := getObject(e, endpoint)
	if err != nil {
		if _, nf := err.(notFound); nf {
			return "", &ghError{endpoint + ": not found"}
		}
		return "", &ghError{endpoint + ": " + err.Error()}
	}
	body, err := textOf(topic.Get("body"), "the body")
	if err != nil {
		return "", err
	}
	ce := endpoint + "/comments"
	items, err := fetch(e, ce)
	if err != nil {
		return "", &ghError{ce + ": " + err.Error()}
	}
	var texts []string
	for _, item := range items {
		if trusted(item) {
			t, err := textOf(item.Get("body"), "a comment body")
			if err != nil {
				return "", err
			}
			texts = append(texts, t)
		}
	}
	var lines strings.Builder
	for _, m := range deps.Parse(body, trusted(topic), texts) {
		if itoa(m) == number {
			continue
		}
		dep := "repos/" + repo + "/issues/" + itoa(m)
		o, err := getObject(e, dep)
		if err != nil {
			if _, nf := err.(notFound); nf {
				lines.WriteString("#" + itoa(m) + " not-found\n")
				continue
			}
			return "", &ghError{dep + ": " + err.Error()}
		}
		st, err := depState(o)
		if err != nil {
			return "", &ghError{dep + ": " + err.Error()}
		}
		lines.WriteString("#" + itoa(m) + " " + st + "\n")
	}
	return lines.String(), nil
}

// Deps is issue-deps: the trusted `Depends on #n` lines and their state (deps.py's output).
func Deps(e *forge.Env, repo, number string) int {
	out, err := depsRun(e, repo, number)
	if err != nil {
		e.Errf("deps.py: %s\n", err)
		return 1
	}
	e.Outf("%s", out)
	return 0
}

// --- issue-owner-topic: owner.py ------------------------------------------------------------

const ownerLabel = "owner:topic"

type no struct{ msg string }

func (n *no) Error() string { return n.msg }

// ghAPI is the output of `gh api <args>`. stderr gets gh's own (nil: dropped).
func ghAPI(e *forge.Env, stderr io.Writer, args ...string) (string, error) {
	out, rc, err := e.Output(append([]string{"gh", "api"}, args...), e.Stdin, stderr)
	if err != nil {
		return "", &ghError{"could not run gh"}
	}
	if rc != 0 {
		return "", &ghError{"gh exited with code " + itoa(rc)}
	}
	if !utf8.Valid(out) {
		return "", &ghError{"invalid JSON: output is not UTF-8"}
	}
	return string(out), nil
}

func apiObject(e *forge.Env, stderr io.Writer, endpoint string) (*pyjson.Object, error) {
	s, err := ghAPI(e, stderr, endpoint)
	if err != nil {
		return nil, err
	}
	v, perr := pyjson.Loads(s)
	if perr != nil {
		return nil, &ghError{"invalid JSON"}
	}
	o, ok := v.(*pyjson.Object)
	if !ok {
		return nil, &ghError{"wrong shape: expected a JSON object"}
	}
	return o, nil
}

func apiPages(e *forge.Env, stderr io.Writer, endpoint string) ([]*pyjson.Object, error) {
	s, err := ghAPI(e, stderr, "--paginate", endpoint)
	if err != nil {
		return nil, err
	}
	items, perr := pyjson.Pages(s)
	if perr != nil {
		if perr.Error() == "invalid JSON: empty output" || perr.Error() == "invalid JSON" {
			return nil, &ghError{perr.Error()}
		}
		return nil, &ghError{"wrong shape: expected a JSON array of objects"}
	}
	return items, nil
}

func field(o *pyjson.Object, key, what string) (string, error) {
	s, ok := o.Get(key).(string)
	if !ok {
		return "", &ghError{"wrong shape: " + what + " is missing or not a string"}
	}
	return s, nil
}

func mapping(o *pyjson.Object, key, what string) (*pyjson.Object, error) {
	m, ok := o.Get(key).(*pyjson.Object)
	if !ok {
		return nil, &ghError{"wrong shape: " + what + " is missing or not an object"}
	}
	return m, nil
}

func wrap(endpoint string, err error) error {
	if g, ok := err.(*ghError); ok {
		return &ghError{endpoint + ": " + g.msg}
	}
	return err
}

// repoOwner is the login of the person the repo belongs to; a *no when it is not a person's.
func repoOwner(e *forge.Env, repo string) (string, error) {
	endpoint := "repos/" + repo
	var login, kind string
	err := func() error {
		repoObj, err := apiObject(e, nil, endpoint)
		if err != nil {
			return err
		}
		owner, err := mapping(repoObj, "owner", "owner")
		if err != nil {
			return err
		}
		if login, err = field(owner, "login", "owner.login"); err != nil {
			return err
		}
		kind, err = field(owner, "type", "owner.type")
		return err
	}()
	if err != nil {
		return "", wrap(endpoint, err)
	}
	if kind != "User" {
		return "", &no{"the repo's owner " + login + " is not a person's account (type " + kind + ")"}
	}
	return login, nil
}

// ownersIssue reads an issue, and what else a check needs of it with more: a *no when it is a
// pull request, is not open or has another author than login.
func ownersIssue(e *forge.Env, repo, number, login string, more func(*pyjson.Object) error) error {
	endpoint := "repos/" + repo + "/issues/" + number
	var issue *pyjson.Object
	var author, authorType, state string
	err := func() error {
		var err error
		if issue, err = apiObject(e, nil, endpoint); err != nil {
			return err
		}
		user, err := mapping(issue, "user", "user")
		if err != nil {
			return err
		}
		if author, err = field(user, "login", "user.login"); err != nil {
			return err
		}
		if authorType, err = field(user, "type", "user.type"); err != nil {
			return err
		}
		if state, err = field(issue, "state", "state"); err != nil {
			return err
		}
		return more(issue)
	}()
	if err != nil {
		return wrap(endpoint, err)
	}
	if issue.Has("pull_request") {
		return &no{"#" + number + " is a pull request"}
	}
	if state != "open" {
		return &no{"#" + number + " is not open (state " + state + ")"}
	}
	if author != login || authorType != "User" {
		return &no{"#" + number + " was not opened by the owner " + login + " (author " + author + ", type " + authorType + ")"}
	}
	return nil
}

func decide(e *forge.Env, repo, number string) error {
	login, err := repoOwner(e, repo)
	if err != nil {
		return err
	}
	var labelNames []string
	err = ownersIssue(e, repo, number, login, func(issue *pyjson.Object) error {
		labels, ok := issue.Get("labels").([]any)
		if !ok {
			return &ghError{"wrong shape: labels is missing or not a list"}
		}
		for _, x := range labels {
			o, ok := x.(*pyjson.Object)
			if !ok {
				o = pyjson.NewObject()
			}
			name, err := field(o, "name", "labels[].name")
			if err != nil {
				return err
			}
			labelNames = append(labelNames, name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !forge.Contains(labelNames, ownerLabel) {
		return &no{"#" + number + " does not carry " + ownerLabel}
	}

	endpoint := "repos/" + repo + "/issues/" + number + "/events"
	var last *pyjson.Object
	var actorLogin, actorType string
	err = func() error {
		events, err := apiPages(e, nil, endpoint)
		if err != nil {
			return err
		}
		for _, ev := range events {
			if pyjson.Equal(ev.Get("event"), "labeled") {
				if l, ok := ev.Get("label").(*pyjson.Object); ok && pyjson.Equal(l.Get("name"), ownerLabel) {
					last = ev
				}
			}
		}
		if last == nil {
			return &no{"no labeled event for " + ownerLabel + " on #" + number}
		}
		actor, err := mapping(last, "actor", "actor")
		if err != nil {
			return err
		}
		if actorLogin, err = field(actor, "login", "actor.login"); err != nil {
			return err
		}
		actorType, err = field(actor, "type", "actor.type")
		return err
	}()
	if err != nil {
		return wrap(endpoint, err)
	}
	if actorLogin != login || actorType != "User" {
		return &no{ownerLabel + " was last added by " + actorLogin + " (type " + actorType + "), not by the owner " + login}
	}
	if last.Get("performed_via_github_app") != nil {
		return &no{ownerLabel + " was last added through an app, not by the owner in person"}
	}
	return nil
}

// OwnerTopic is issue-owner-topic: `yes` or `no` (exit 0), failing closed; exit 1 when anything
// cannot be read.
func OwnerTopic(e *forge.Env, repo, number string) int {
	return answer(e, "owner.py", decide(e, repo, number))
}

// answer prints `yes`, or `no` for a *no (exit 0); any other error is exit 1 with no answer.
func answer(e *forge.Env, who string, err error) int {
	out := "yes"
	if err != nil {
		e.Errf("%s: %s\n", who, pyjson.OneLine(err.Error()))
		if _, isNo := err.(*no); !isNo {
			return 1
		}
		out = "no"
	}
	e.Outf("%s\n", out)
	return 0
}

// --- issue-opened-by-owner ------------------------------------------------------------------

func openedByOwner(e *forge.Env, repo, number string) error {
	since, err := e.Since()
	if err != nil {
		return err
	}
	login, err := repoOwner(e, repo)
	if err != nil {
		return err
	}
	var body string
	var app any
	var created time.Time
	err = ownersIssue(e, repo, number, login, func(issue *pyjson.Object) error {
		if !issue.Has("body") {
			return &ghError{"wrong shape: body is missing"}
		}
		var err error
		if body, err = textOf(issue.Get("body"), "the body"); err != nil {
			return err
		}
		at, err := field(issue, "created_at", "created_at")
		if err != nil {
			return err
		}
		var ok bool
		if created, ok = forge.ParseCreated(at); !ok {
			return &ghError{"wrong shape: created_at is not a time"}
		}
		app = issue.Get("performed_via_github_app")
		return nil
	})
	if err != nil {
		return err
	}
	if app != nil {
		return &no{"#" + number + " was opened through an app, not by the owner in person"}
	}
	if reason := forge.NotOwnersOwn(number, body, created, since); reason != "" {
		return &no{reason}
	}
	return nil
}

// OpenedByOwner is issue-opened-by-owner: `yes` or `no` (exit 0), exit 1 when anything cannot be
// read.
func OpenedByOwner(e *forge.Env, repo, number string) int {
	return answer(e, "forge: issue-opened-by-owner", openedByOwner(e, repo, number))
}

// --- cr-protected: the PR and its checks ------------------------------------------------------

// GuardName implements forge.ProtectedForge: the job of the workflow factory-guard.
func (*GitHub) GuardName() string { return "guard" }

// Change implements forge.ProtectedForge.
func (*GitHub) Change(e *forge.Env, repo, n string) (forge.Change, error) {
	var c forge.Change
	pr, err := apiObject(e, e.Stderr, "repos/"+repo+"/pulls/"+n)
	if err != nil {
		return c, err
	}
	state, err := field(pr, "state", "state")
	if err != nil {
		return c, err
	}
	if state != "open" && state != "closed" {
		return c, &ghError{"wrong shape: no open or closed state"}
	}
	c.Open = state == "open"
	repos := map[string]string{}
	for side, ref := range map[string]*string{"head": &c.Branch, "base": &c.Base} {
		o, err := mapping(pr, side, side)
		if err != nil {
			return c, err
		}
		if *ref, err = field(o, "ref", side+".ref"); err != nil {
			return c, err
		}
		if side == "head" {
			if c.Head, err = field(o, "sha", "head.sha"); err != nil {
				return c, err
			}
			if o.Has("repo") && o.Get("repo") == nil {
				continue // a fork that was deleted
			}
		}
		of, err := mapping(o, "repo", side+".repo")
		if err != nil {
			return c, err
		}
		if repos[side], err = field(of, "full_name", side+".repo.full_name"); err != nil {
			return c, err
		}
	}
	if !forge.IsCommit(c.Head) {
		return c, &ghError{"wrong shape: head.sha is not a commit"}
	}
	c.SameRepo = repos["head"] != "" && repos["head"] == repos["base"]
	return c, nil
}

var bucketStates = map[string]string{"pass": forge.CheckPassed, "fail": forge.CheckFailed, "cancel": forge.CheckCancelled, "skipping": forge.CheckSkipped}

// ChangeChecks implements forge.ProtectedForge. gh's exit code tells the checks' result, not
// whether they could be read: only the list does. The PR is read again after it, so that the
// checks are those of the head read before.
func (g *GitHub) ChangeChecks(e *forge.Env, repo, n string, was forge.Change) ([]forge.Check, error) {
	out, _, err := e.Output([]string{"gh", "pr", "checks", n, "-R", repo, "--json", "name,workflow,bucket"}, nil, e.Stderr)
	if err != nil {
		return nil, &ghError{"could not run gh"}
	}
	v, perr, ok := pyjson.LoadsBytes(out)
	list, isList := v.([]any)
	if !ok || perr != nil || !isList || len(list) == 0 {
		return nil, &ghError{"no list of checks"}
	}
	var checks []forge.Check
	for _, x := range list {
		o, ok := x.(*pyjson.Object)
		if !ok {
			return nil, &ghError{"wrong shape: a check is not an object"}
		}
		name, err := field(o, "name", "the name of a check")
		if err != nil {
			return nil, err
		}
		workflow, err := field(o, "workflow", "the workflow of a check")
		if err != nil {
			return nil, err
		}
		bucket, err := field(o, "bucket", "the bucket of a check")
		if err != nil {
			return nil, err
		}
		checks = append(checks, forge.Check{Name: name, State: bucketStates[bucket], Guard: name == g.GuardName() && workflow == "factory-guard"})
	}
	now, err := g.Change(e, repo, n)
	if err != nil {
		return nil, err
	}
	if now != was {
		return nil, &ghError{"the pull request changed while its checks were read"}
	}
	return checks, nil
}
