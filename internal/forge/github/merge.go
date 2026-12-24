package github

import (
	"net/url"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

// cr-merge merges a pull request at one commit, or nothing. Exit codes: 0 merged, 5 the head is
// another commit, 6 a refusal that a retry cannot fix, 1 anything else.

const notExplained = "the forge refused the merge and its state does not say why"

// pull is the state of a pull request, as `gh api repos/<repo>/pulls/<n>` gives it.
type pull struct {
	*pyjson.Object
	head   string
	merged bool
}

func readPull(e *forge.Env, repo, n string) (pull, bool) {
	o, err := apiObject(e, e.Stderr, "repos/"+repo+"/pulls/"+n)
	if err != nil {
		return pull{}, false
	}
	head, _ := pyjson.Obj(o.Get("head"))
	if head == nil {
		return pull{}, false
	}
	sha, _ := head.Get("sha").(string)
	merged, ok := o.Get("merged").(bool)
	return pull{o, sha, merged}, ok && forge.IsCommit(sha)
}

// mergeCommit looks for a commit with two parents or more in the pull request: its SHA, or ""
// when there is surely none. ok is false when the list does not tell. One complete merge commit is
// enough, whatever the rest of the list looks like; "none" needs the whole list (the API stops at
// 250 commits), with the expected head in it.
func mergeCommit(e *forge.Env, repo, n string, p pull) (sha string, ok bool) {
	items, err := apiPages(e, e.Stderr, "repos/"+repo+"/pulls/"+n+"/commits?per_page=100")
	if err != nil {
		return "", false
	}
	complete, hasHead := true, false
	for _, c := range items {
		sha, _ := c.Get("sha").(string)
		parents, isList := c.Get("parents").([]any)
		if !isList || !forge.IsCommit(sha) {
			complete = false
			continue
		}
		if len(parents) >= 2 {
			return sha, true
		}
		hasHead = hasHead || sha == p.head
	}
	count, isInt := pyjson.Int(p.Get("commits"))
	return "", complete && hasHead && isInt && count == int64(len(items))
}

// Merge is the cr-merge verb: the pull request n, by method, at the commit head only.
func Merge(e *forge.Env, repo, n, method, head string) int {
	fail := func(rc int, format string, a ...any) int {
		e.Errf("forge: cr-merge: "+format+"\n", a...)
		return rc
	}
	mergedElsewhere := func(p pull) int {
		return fail(1, "#%s is already merged at %s, not %s", n, p.head, head)
	}
	headMoved := func(p pull) int {
		return fail(5, "the head of #%s is %s, not %s: nothing merged", n, p.head, head)
	}

	p, ok := readPull(e, repo, n)
	switch {
	case !ok:
		return fail(1, "could not read #%s: nothing merged", n)
	case p.merged && p.head == head:
		e.Outf("merged %s already-merged\n", head)
		return 0
	case p.merged:
		return mergedElsewhere(p)
	case p.head != head:
		return headMoved(p)
	}

	how := method
	if method == "rebase" {
		sha, ok := mergeCommit(e, repo, n, p)
		if !ok {
			return fail(1, "could not tell whether #%s holds a merge commit: nothing merged", n)
		}
		if sha != "" { // GitHub refuses to rebase such a branch
			method = "merge"
			how = "merge-instead-of-rebase: the branch holds the merge commit " + sha[:7]
		}
	}

	argv := []string{"gh", "pr", "merge", n, "-R", repo, "--" + method, "--delete-branch", "--match-head-commit", head}
	out, rc, err := e.Output(argv, e.Stdin, e.Stderr)
	if err != nil {
		return fail(1, "could not run gh: %s: nothing merged", forge.Strerror(err))
	}
	e.Stdout.Write(out)
	if rc != 0 {
		// The state decides, never gh's message: the same cause has several messages.
		p, ok := readPull(e, repo, n)
		switch {
		case !ok:
			return fail(1, notExplained)
		case p.merged && p.head != head:
			return mergedElsewhere(p) // "nothing merged" would be untrue
		case p.head != head:
			return headMoved(p)
		case !p.merged:
			reason := refusal(e, repo, method, p)
			if reason == "" {
				return fail(1, notExplained)
			}
			return fail(6, "a retry cannot fix this: %s: nothing merged", reason)
		}
	}
	if len(out) > 0 && out[len(out)-1] != '\n' {
		e.Outf("\n")
	}
	e.Outf("merged %s %s\n", head, how)
	return 0
}

var allowField = map[string]string{"merge": "allow_merge_commit", "squash": "allow_squash_merge", "rebase": "allow_rebase_merge"}

// refusal is why GitHub cannot merge p by method, from its settings and its state: "" when they do
// not say, or cannot be read.
func refusal(e *forge.Env, repo, method string, p pull) string {
	base, ok := pyjson.Obj(p.Get("base"))
	if !ok {
		return ""
	}
	// The field is absent for an account that cannot write to the repo: that is not a "no".
	if settings, ok := pyjson.Obj(base.Get("repo")); ok && settings.Get(allowField[method]) == false {
		return "the repo does not allow " + method + " merges"
	}
	ref, _ := base.Get("ref").(string)
	if ref == "" {
		return ""
	}
	rules, err := apiPages(e, e.Stderr, "repos/"+repo+"/rules/branches/"+url.PathEscape(ref))
	if err != nil {
		return "" // a rule may be the reason: rebaseable alone does not settle it
	}
	for _, rule := range rules {
		if forbids(rule, method) {
			return "a rule of " + ref + " does not allow " + method + " merges"
		}
	}
	if method == "rebase" && p.Get("mergeable") == true && p.Get("rebaseable") == false {
		return "GitHub cannot rebase this branch"
	}
	return ""
}

func forbids(rule *pyjson.Object, method string) bool {
	switch rule.Get("type") {
	case "required_linear_history":
		return method == "merge"
	case "pull_request":
		params, _ := pyjson.Obj(rule.Get("parameters"))
		if params == nil {
			return false
		}
		allowed, isList := params.Get("allowed_merge_methods").([]any)
		if !isList {
			return false
		}
		for _, m := range allowed {
			if m == method {
				return false
			}
		}
		return true
	}
	return false
}
