package forgetest

import (
	"fmt"
	"strings"
)

// The specs of the contract: per verb, the happy path on each forge (its failures derived by the
// recorder) and the cases of the verb's own rules. GitHub's repo is o/r, GitLab's grp/sub/proj.

const (
	ghR = "o/r"
	glR = "grp/sub/proj"
	glP = "projects/grp%2Fsub%2Fproj"
	glA = "glab api --hostname git.example.com:8443 "
)

// glGet is the key of a GitLab read of the project (ep starts with / or is empty).
func glGet(ep, query string) string {
	u := GitLabAPI + glP + ep
	if query != "" {
		u += "?" + query
	}
	return glA + u
}

// glPage is the key of page n of a GitLab list read.
func glPage(ep, query string, n int) string {
	if query != "" {
		query += "&"
	}
	return glGet(ep, query+fmt.Sprintf("per_page=100&page=%d", n))
}

// glWrite is the key of a GitLab write.
func glWrite(method, ep string) string {
	return glA + "--method " + method + " --header Content-Type: application/json --input <input> " + GitLabAPI + glP + ep
}

func labelsJSON(names ...string) string {
	var q []string
	for _, n := range names {
		q = append(q, fmt.Sprintf("%q", n))
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func ghLabels(names ...string) string {
	var q []string
	for _, n := range names {
		q = append(q, fmt.Sprintf(`{"name": %q}`, n))
	}
	return "[" + strings.Join(q, ", ") + "]"
}

var users = map[string]int{"alice": 11, "bob": 12, "eve": 13, "squad-bot": 15, "yoan": 17}

func glUser(login string) string {
	return fmt.Sprintf(`{"id": %d, "username": %q, "name": %q}`, users[login], login, strings.ToUpper(login[:1])+login[1:])
}

// glIssue is a GitLab issue.
func glIssue(iid int, state string, desc string, labels ...string) string {
	return fmt.Sprintf(`{"id": %d, "iid": %d, "title": "Topic %d", "description": %q, "state": %q, "labels": %s, "author": %s, `+
		`"web_url": "https://git.example.com:8443/gitlab/grp/sub/proj/-/issues/%d", "created_at": "2026-12-0%dT09:00:00.000Z", "updated_at": "2026-12-20T10:00:00.000Z"}`,
		1000+iid, iid, iid, desc, state, labelsJSON(labels...), glUser("alice"), iid, 1+iid%9)
}

func glList(items ...string) string { return "[" + strings.Join(items, ", ") + "]" }

// glMember is a members/all answer for one user at one access level.
func glMember(login string, level int) string {
	return fmt.Sprintf(`[{"id": %d, "username": %q, "access_level": %d}]`, users[login], login, level)
}

func glMembersKey(login string) string {
	return glGet("/members/all", fmt.Sprintf("user_ids[]=%d", users[login]))
}

func glNote(id int, login, body, at string, system bool) string {
	return fmt.Sprintf(`{"id": %d, "body": %q, "author": %s, "created_at": %q, "updated_at": %q, "system": %t, "type": null}`,
		id, body, glUser(login), at, at, system)
}

func glMR(iid int, state, title string, draft bool, pipeline string) string {
	return fmt.Sprintf(`{"id": %d, "iid": %d, "title": %q, "description": "MR body", "state": %q, "labels": ["factory:in-review"], `+
		`"author": %s, "source_branch": "feat/x", "target_branch": "main", "draft": %t, "head_pipeline": %s, `+
		`"web_url": "https://git.example.com:8443/gitlab/grp/sub/proj/-/merge_requests/%d"}`,
		2000+iid, iid, title, state, glUser("squad-bot"), draft, pipeline, iid)
}

func ghComment(id int, login, assoc, at, body string) string {
	return fmt.Sprintf(`{"id": %d, "user": {"login": %q, "type": "User"}, "author_association": %q, "created_at": %q, "updated_at": %q, "body": %q, "html_url": "https://github.com/o/r/issues/7#issuecomment-%d"}`,
		id, login, assoc, at, at, body, id)
}

func page(items ...string) string { return "[" + strings.Join(items, ", ") + "]" }

// pageOf returns n GitLab issues from iid first down, with the given labels.
func manyIssues(first, n int, labels ...string) string {
	var items []string
	for i := 0; i < n; i++ {
		items = append(items, fmt.Sprintf(`{"iid": %d, "labels": %s, "description": ""}`, first-i, labelsJSON(labels...)))
	}
	return glList(items...)
}

func spec(verb, name, forge string, args []string, derive bool, answers ...KeyAnswer) Spec {
	return Spec{Verb: verb, Derive: derive, Answers: answers, Case: Case{Name: name, Forge: forge, Args: args, Config: forge}}
}

func withFiles(s Spec, files map[string]string) Spec { s.Case.Files = files; return s }

func withConfig(s Spec, config string) Spec { s.Case.Config = config; return s }

func withMissing(s Spec, tools ...string) Spec { s.Case.Missing = tools; return s }

func a(args ...string) []string { return args }

// Specs is every spec of the contract.
func Specs() []Spec {
	var all []Spec
	for _, group := range [][]Spec{usageSpecs(), passSpecs(), readSpecs(), writeSpecs(), helperSpecs(), lockSpecs(), queueSpecs(), splitSpecs()} {
		all = append(all, group...)
	}
	return all
}
