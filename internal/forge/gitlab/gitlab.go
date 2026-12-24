// Package gitlab is the GitLab adapter of the forge helper: every verb through `glab api`, with
// GitHub's output shapes (numbers are iids). The server's glab sign-in is the credential.
//
// Every GitLab call is one of:
//
//	glab api --hostname <host[:port]> <url>/api/v4/<endpoint>[?<query>]                (a read)
//	glab api --hostname <host[:port]> --method PUT|POST --header 'Content-Type: application/json'
//	         --input <file> <url>/api/v4/<endpoint>                                      (a write)
//
// with a full URL, so glab's default host is never used. The adapter paginates itself
// (per_page=100&page=1, 2, ... until a page holds fewer than 100 items, at most 100 pages).
//
// Trust (comments and issue-deps): a note counts only when its author is a member of the project
// with an access level of 30 (Developer) or more, direct or inherited from a group.
package gitlab

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/deps"
	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

const (
	cli          = "glab"
	perPage      = 100
	maxPages     = 100
	trustedLevel = 30
	notPlanned   = "factory:not-planned"
	ownerTopic   = "owner:topic"
)

var (
	draftRe   = regexp.MustCompile(`^(?i)(?:draft:|\[draft\]|\(draft\))\s*`)
	runActive = []string{"created", "waiting_for_resource", "preparing", "pending", "running", "scheduled", "canceling"}
	runStates = map[string][2]string{
		"running": {"in_progress", ""}, "canceling": {"in_progress", ""},
		"success": {"completed", "success"}, "failed": {"completed", "failure"},
		"canceled": {"completed", "cancelled"}, "skipped": {"completed", "skipped"},
		"manual": {"completed", "action_required"},
	}
	issueStates = map[string]string{"opened": "OPEN", "closed": "CLOSED"}
	mrStates    = map[string]string{"opened": "OPEN", "locked": "OPEN", "closed": "CLOSED", "merged": "MERGED"}
)

// Fail stops a GitLab verb: one `forge: <verb>: <message>` line, exit 1.
type Fail struct {
	Msg     string
	notSent bool // glab was not even started: nothing reached GitLab
}

func (e *Fail) Error() string { return e.Msg }

func failf(format string, a ...any) error { return &Fail{Msg: fmt.Sprintf(format, a...)} }

func notSentf(format string, a ...any) error {
	return &Fail{Msg: fmt.Sprintf(format, a...), notSent: true}
}

func obj(v any, what string) (*pyjson.Object, error) {
	o, ok := v.(*pyjson.Object)
	if !ok {
		return nil, failf("unexpected answer: %s is not a JSON object", what)
	}
	return o, nil
}

func objects(v any, what string) ([]*pyjson.Object, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, failf("unexpected answer: %s is not a JSON array of objects", what)
	}
	out := make([]*pyjson.Object, 0, len(list))
	for _, x := range list {
		o, ok := x.(*pyjson.Object)
		if !ok {
			return nil, failf("unexpected answer: %s is not a JSON array of objects", what)
		}
		out = append(out, o)
	}
	return out, nil
}

func str(v any, what string, null bool) (string, error) {
	if v == nil && null {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", failf("unexpected answer: %s is not a string", what)
	}
	return s, nil
}

func iid(item *pyjson.Object, what string) (any, error) {
	v := item.Get("iid")
	if !pyjson.IsInt(v) {
		return nil, failf("unexpected answer: %s has no iid", what)
	}
	return v, nil
}

func labelNames(item *pyjson.Object, what string) ([]string, error) {
	list, ok := item.Get("labels").([]any)
	if !ok {
		return nil, failf("unexpected answer: the labels of %s are not a list of names", what)
	}
	out := make([]string, 0, len(list))
	for _, x := range list {
		s, ok := x.(string)
		if !ok {
			return nil, failf("unexpected answer: the labels of %s are not a list of names", what)
		}
		out = append(out, s)
	}
	return out, nil
}

func readText(path string) (string, error) {
	text, err := forge.ReadText(path)
	if err != nil {
		return "", failf("%s", err)
	}
	return text, nil
}

func ps(v any) string { return pyjson.PyStr(v) }

// GitLab is one GitLab instance: https://<host>[:<port>][/<path>], already checked.
type GitLab struct {
	url     string
	host    string
	api     string
	members map[string]int64
	e       *forge.Env
}

// New returns the adapter of one instance.
func New(instance string) *GitLab {
	u, _ := url.Parse(instance)
	return &GitLab{url: instance, host: u.Host, api: instance + "/api/v4", members: map[string]int64{}}
}

// Kind implements forge.Forge.
func (*GitLab) Kind() string { return "gitlab" }

// --- Calls ----------------------------------------------------------------------------------

type kv struct{ k, v string }

func q(k string, v any) kv { return kv{k, ps(v)} }

// quote is urllib.parse.quote(s, safe).
func quote(s, safe string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || strings.IndexByte("_.-~", c) >= 0 ||
			strings.IndexByte(safe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (g *GitLab) full(endpoint string, query []kv) string {
	var parts []string
	for _, p := range query {
		parts = append(parts, quote(p.k, ",:[]")+"="+quote(p.v, ",:[]"))
	}
	if len(parts) == 0 {
		return g.api + "/" + endpoint
	}
	return g.api + "/" + endpoint + "?" + strings.Join(parts, "&")
}

func (g *GitLab) glab(argv []string) (any, error) {
	out, rc, err := g.e.Output(append([]string{cli}, argv...), nil, g.e.Stderr)
	if err != nil {
		return nil, notSentf("could not run glab: %s", forge.Strerror(err))
	}
	if rc != 0 {
		return nil, failf("glab exited with code %d on %s", rc, argv[len(argv)-1])
	}
	v, perr, ok := pyjson.LoadsBytes(out)
	if !ok || perr != nil {
		return nil, failf("unexpected answer: not JSON from %s", argv[len(argv)-1])
	}
	return v, nil
}

func (g *GitLab) get(endpoint string, query ...kv) (any, error) {
	return g.glab([]string{"api", "--hostname", g.host, g.full(endpoint, query)})
}

func (g *GitLab) write(method, endpoint string, body *pyjson.Object) (any, error) {
	f, err := os.CreateTemp("", "forge-gitlab-*.json")
	if err != nil {
		return nil, notSentf("cannot write a request file: %s", forge.Strerror(err))
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(pyjson.Dump(body))
	f.Close()
	if err != nil {
		return nil, notSentf("cannot write a request file: %s", forge.Strerror(err))
	}
	return g.glab([]string{"api", "--hostname", g.host, "--method", method,
		"--header", "Content-Type: application/json", "--input", f.Name(), g.full(endpoint, nil)})
}

// pages calls each for every item of a list read, page after page, until each says stop.
func (g *GitLab) pages(endpoint string, query []kv, each func(*pyjson.Object) (bool, error)) error {
	for page := 1; page <= maxPages+1; page++ {
		qq := append(append([]kv(nil), query...), q("per_page", perPage), q("page", page))
		v, err := g.get(endpoint, qq...)
		if err != nil {
			return err
		}
		items, err := objects(v, endpoint)
		if err != nil {
			return err
		}
		if page > maxPages && len(items) > 0 {
			return failf("too many pages")
		}
		for _, it := range items {
			stop, err := each(it)
			if err != nil || stop {
				return err
			}
		}
		if len(items) < perPage {
			return nil
		}
	}
	return nil
}

func (g *GitLab) all(endpoint string, query ...kv) ([]*pyjson.Object, error) {
	var out []*pyjson.Object
	err := g.pages(endpoint, query, func(o *pyjson.Object) (bool, error) { out = append(out, o); return false, nil })
	return out, err
}

// Project is the API path of a project: projects/<the full path, URL-encoded>.
func Project(repo string) string { return "projects/" + quote(repo, "") }

// --- Shapes ---------------------------------------------------------------------------------

func (g *GitLab) author(item *pyjson.Object, what string) (*pyjson.Object, error) {
	a, err := obj(item.Get("author"), "the author of "+what)
	if err != nil {
		return nil, err
	}
	login, err := str(a.Get("username"), "a username", false)
	if err != nil {
		return nil, err
	}
	name, err := str(a.Get("name"), "a name", true)
	if err != nil {
		return nil, err
	}
	return pyjson.NewObject().Set("login", login).Set("name", name), nil
}

func labelObjects(names []string) []any {
	out := make([]any, len(names))
	for i, n := range names {
		out[i] = pyjson.NewObject().Set("name", n)
	}
	return out
}

func (g *GitLab) issueShape(item *pyjson.Object, states map[string]string, what string) (*pyjson.Object, error) {
	st, isStr := item.Get("state").(string)
	mapped, known := states[st]
	if !isStr || !known {
		return nil, failf("unexpected answer: %s has the state %s", what, pyjson.Repr(item.Get("state")))
	}
	number, err := iid(item, what)
	if err != nil {
		return nil, err
	}
	title, err := str(item.Get("title"), "a title", false)
	if err != nil {
		return nil, err
	}
	body, err := str(item.Get("description"), "a description", true)
	if err != nil {
		return nil, err
	}
	author, err := g.author(item, what)
	if err != nil {
		return nil, err
	}
	names, err := labelNames(item, what)
	if err != nil {
		return nil, err
	}
	return pyjson.NewObject().Set("number", number).Set("title", title).Set("body", body).Set("author", author).
		Set("labels", labelObjects(names)).Set("state", mapped), nil
}

func webURL(v any, what string) (string, error) {
	o, err := obj(v, what)
	if err != nil {
		return "", err
	}
	s, err := str(o.Get("web_url"), "the web_url of "+what, false)
	if err != nil {
		return "", err
	}
	return s + "\n", nil
}

// --- Trust ----------------------------------------------------------------------------------

// level is the access level of a note's or an issue's author, 0 when not a trusted shape.
func (g *GitLab) level(P string, user any) (int64, error) {
	u, ok := user.(*pyjson.Object)
	if !ok || !pyjson.IsInt(u.Get("id")) {
		return 0, nil
	}
	uid := u.Get("id")
	key := ps(uid)
	if lv, ok := g.members[key]; ok {
		return lv, nil
	}
	v, err := g.get(P+"/members/all", q("user_ids[]", uid))
	if err != nil {
		return 0, err
	}
	answer, err := objects(v, "a members answer")
	if err != nil {
		return 0, err
	}
	var found int64
	for _, m := range answer {
		lv, isInt := m.Get("access_level").(int64)
		if pyjson.Equal(m.Get("id"), uid) && pyjson.IsInt(m.Get("id")) && isInt && lv > found {
			found = lv
		}
	}
	g.members[key] = found
	return found, nil
}

func (g *GitLab) trusted(P string, user any) (bool, error) {
	lv, err := g.level(P, user)
	return lv >= trustedLevel, err
}

func role(level int64) string {
	switch {
	case level >= 50:
		return "OWNER"
	case level >= 40:
		return "MAINTAINER"
	}
	return "DEVELOPER"
}

func (g *GitLab) notes(P, kind, n string) ([]*pyjson.Object, error) {
	ep := P + "/merge_requests/" + n + "/notes"
	if kind == "issue" {
		ep = P + "/issues/" + n + "/notes"
	}
	return g.all(ep, q("sort", "asc"), q("order_by", "created_at"))
}

// --- Verbs ----------------------------------------------------------------------------------

// Do implements forge.Forge.
func (g *GitLab) Do(e *forge.Env, verb, repo string, a forge.Args) int {
	g.e = e
	var out bytes.Buffer
	P := Project(repo)
	var rc int
	var err error
	switch verb {
	case "issue-next":
		err = g.issueNext(&out, P, a)
	case "issue-count":
		err = g.issueCount(&out, P, a)
	case "issue-list":
		err = g.issueList(&out, P)
	case "issue-search":
		err = g.issueSearch(&out, P, a)
	case "issue-view":
		err = g.issueView(&out, P, a)
	case "cr-view":
		err = g.crView(&out, P, a)
	case "issue-deps":
		err = g.issueDeps(&out, P, a)
	case "comments":
		err = g.comments(&out, repo, P, a)
	case "issue-owner-topic":
		err = g.ownerTopic(&out, P, a)
	case "issue-opened-by-owner":
		err = g.openedByOwner(&out, P, a)
	case "cr-diff":
		err = g.crDiff(&out, P, a)
	case "cr-checks":
		rc, err = g.crChecks(&out, P, a)
	case "issue-labels":
		err = g.issueLabels(&out, P, a)
	case "issue-body":
		err = g.issueBody(&out, P, a)
	case "issue-close":
		err = g.issueClose(&out, P, a)
	case "cr-create":
		err = g.crCreate(&out, P, a)
	case "cr-ready":
		err = g.crReady(&out, P, a)
	case "cr-merge":
		rc, err = g.crMerge(&out, P, a)
	case "release-create":
		err = g.releaseCreate(&out, P, a)
	case "run-watch":
		err = g.runWatch(&out, P, a)
	case "label-create":
		err = g.labelCreate(P, a)
	case "comment-create":
		err = g.commentCreate(&out, repo, P, a)
	case "issue-create":
		err = g.issueCreate(&out, P, a)
	case "cr-close":
		err = g.crClose(&out, P, a)
	case "run-list":
		err = g.runList(&out, P, a)
	default:
		panic("gitlab: no verb " + verb)
	}
	if err != nil {
		e.Errf("forge: %s: %s\n", verb, err)
		return 1
	}
	e.Stdout.Write(out.Bytes())
	return rc
}

func (g *GitLab) openIssues(P string, each func(*pyjson.Object) (bool, error)) error {
	return g.pages(P+"/issues", []kv{q("state", "opened"), q("order_by", "created_at"), q("sort", "desc")}, each)
}

func (g *GitLab) issueNext(out *bytes.Buffer, P string, a forge.Args) error {
	return g.openIssues(P, func(item *pyjson.Object) (bool, error) {
		names, err := labelNames(item, "an issue")
		if err != nil {
			return false, err
		}
		if forge.AnyIn(a.L("--with"), names) && !forge.AnyIn(a.L("--without"), names) {
			n, err := iid(item, "an issue")
			if err != nil {
				return false, err
			}
			out.WriteString(ps(n) + "\n")
			return true, nil
		}
		return false, nil
	})
}

func (g *GitLab) issueCount(out *bytes.Buffer, P string, a forge.Args) error {
	count := 0
	err := g.openIssues(P, func(item *pyjson.Object) (bool, error) {
		names, err := labelNames(item, "an issue")
		if err != nil {
			return false, err
		}
		all := true
		for _, x := range a.L("--with") {
			if !forge.Contains(names, x) {
				all = false
			}
		}
		if all && forge.AnyIn(a.L("--any"), names) && !forge.AnyIn(a.L("--without"), names) {
			count++
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%d\n", count)
	return nil
}

func (g *GitLab) issueList(out *bytes.Buffer, P string) error {
	list := []any{}
	err := g.openIssues(P, func(i *pyjson.Object) (bool, error) {
		n, err := iid(i, "an issue")
		if err != nil {
			return false, err
		}
		names, err := labelNames(i, "an issue")
		if err != nil {
			return false, err
		}
		body, err := str(i.Get("description"), "a description", true)
		if err != nil {
			return false, err
		}
		list = append(list, pyjson.NewObject().Set("number", n).Set("labels", labelObjects(names)).Set("body", body))
		return false, nil
	})
	if err != nil {
		return err
	}
	out.WriteString(pyjson.Dump(list) + "\n")
	return nil
}

func (g *GitLab) issueSearch(out *bytes.Buffer, P string, a forge.Args) error {
	query := []kv{q("state", "opened"), q("labels", strings.Join(a.L("--label"), ","))}
	if a.Has("--search") {
		query = append(query, q("search", a.S("--search")))
	}
	query = append(query, q("order_by", "created_at"), q("sort", "desc"), q("per_page", 30), q("page", 1))
	v, err := g.get(P+"/issues", query...)
	if err != nil {
		return err
	}
	items, err := objects(v, "the issues")
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, i := range items {
		n, err := iid(i, "an issue")
		if err != nil {
			return err
		}
		title, err := str(i.Get("title"), "a title", false)
		if err != nil {
			return err
		}
		names, err := labelNames(i, "an issue")
		if err != nil {
			return err
		}
		upd, err := str(i.Get("updated_at"), "updated_at", false)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s\tOPEN\t%s\t%s\t%s\n", ps(n), title, strings.Join(names, ", "), upd)
	}
	out.WriteString(b.String())
	return nil
}

func (g *GitLab) issueView(out *bytes.Buffer, P string, a forge.Args) error {
	v, err := g.get(P + "/issues/" + a.S("n"))
	if err != nil {
		return err
	}
	item, err := obj(v, "the issue")
	if err != nil {
		return err
	}
	shape, err := g.issueShape(item, issueStates, "the issue")
	if err != nil {
		return err
	}
	out.WriteString(pyjson.Dump(shape) + "\n")
	return nil
}

func (g *GitLab) crView(out *bytes.Buffer, P string, a forge.Args) error {
	v, err := g.get(P + "/merge_requests/" + a.S("n"))
	if err != nil {
		return err
	}
	item, err := obj(v, "the merge request")
	if err != nil {
		return err
	}
	shape, err := g.issueShape(item, mrStates, "the merge request")
	if err != nil {
		return err
	}
	head, err := str(item.Get("source_branch"), "source_branch", false)
	if err != nil {
		return err
	}
	shape.Set("headRefName", head)
	draft, ok := item.Get("draft").(bool)
	if !ok {
		return failf("unexpected answer: draft is not a boolean")
	}
	shape.Set("isDraft", draft)
	out.WriteString(pyjson.Dump(shape) + "\n")
	return nil
}

func (g *GitLab) issueDeps(out *bytes.Buffer, P string, a forge.Args) error {
	n := a.S("n")
	v, err := g.get(P+"/issues", q("iids[]", n))
	if err != nil {
		return err
	}
	found, err := objects(v, "the issue")
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return failf("#%s not found", n)
	}
	topic := found[0]
	body, err := str(topic.Get("description"), "a description", true)
	if err != nil {
		return err
	}
	notes, err := g.notes(P, "issue", n)
	if err != nil {
		return err
	}
	var texts []string
	bodyTrusted, err := g.trusted(P, topic.Get("author"))
	if err != nil {
		return err
	}
	for _, note := range notes {
		if note.Get("system") == true {
			nb, err := str(note.Get("body"), "a note body", true)
			if err != nil {
				return err
			}
			if strings.HasPrefix(nb, "changed the description") {
				ok, err := g.trusted(P, note.Get("author"))
				if err != nil {
					return err
				}
				if !ok {
					bodyTrusted = false
				}
			}
			continue
		}
		ok, err := g.trusted(P, note.Get("author"))
		if err != nil {
			return err
		}
		if ok {
			nb, err := str(note.Get("body"), "a note body", true)
			if err != nil {
				return err
			}
			texts = append(texts, nb)
		}
	}
	var b strings.Builder
	for _, m := range deps.Parse(body, bodyTrusted, texts) {
		ms := ps(int64(m))
		if ms == n {
			continue
		}
		v, err := g.get(P+"/issues", q("iids[]", ms))
		if err != nil {
			return err
		}
		dep, err := objects(v, "issue #"+ms)
		if err != nil {
			return err
		}
		if len(dep) == 0 {
			b.WriteString("#" + ms + " not-found\n")
			continue
		}
		switch st := dep[0].Get("state"); {
		case pyjson.Equal(st, "opened"):
			b.WriteString("#" + ms + " open\n")
		case pyjson.Equal(st, "closed"):
			names, err := labelNames(dep[0], "issue #"+ms)
			if err != nil {
				return err
			}
			done := "completed"
			if forge.Contains(names, notPlanned) {
				done = "not-planned"
			}
			b.WriteString("#" + ms + " " + done + "\n")
		default:
			return failf("unexpected answer: issue #%s has the state %s", ms, pyjson.Repr(st))
		}
	}
	out.WriteString(b.String())
	return nil
}

type noteBlock struct {
	created string
	order   int
	id      int64
	text    string
}

func (g *GitLab) comments(out *bytes.Buffer, repo, P string, a forge.Args) error {
	kind, n := a.S("kind"), a.S("n")
	path := "merge_requests"
	if kind == "issue" {
		path = "issues"
	}
	web := g.url + "/" + repo + "/-/" + path + "/" + n + "#note_"
	notes, err := g.notes(P, kind, n)
	if err != nil {
		return err
	}
	var blocks []noteBlock
	for _, note := range notes {
		if note.Get("system") == true {
			continue
		}
		level, err := g.level(P, note.Get("author"))
		if err != nil {
			return err
		}
		if level < trustedLevel {
			continue
		}
		user := note.Get("author").(*pyjson.Object)
		login, err := str(user.Get("username"), "a username", false)
		if err != nil {
			return err
		}
		created, err := str(note.Get("created_at"), "created_at", false)
		if err != nil {
			return err
		}
		edited := ""
		if upd, ok := note.Get("updated_at").(string); ok && upd != "" && upd != created {
			edited = ", edited " + upd
		}
		nid, ok := note.Get("id").(int64)
		if !ok {
			return failf("unexpected answer: a note has no id")
		}
		head, order, extra := "comment", 0, edited
		if pyjson.Equal(note.Get("type"), "DiffNote") {
			pos, ok := note.Get("position").(*pyjson.Object)
			if !ok {
				pos = pyjson.NewObject()
			}
			var where string
			switch {
			case pos.Get("new_line") != nil:
				where = ps(pos.Get("new_path")) + ":" + ps(pos.Get("new_line"))
			case pos.Get("old_line") != nil:
				where = ps(pos.Get("old_path")) + ":" + ps(pos.Get("old_line"))
			default:
				p := pos.Get("new_path")
				if !pyjson.Truthy(p) {
					p = pos.Get("old_path")
				}
				where = ps(p) + ":?"
			}
			head, order, extra = "inline", 2, " on "+where+edited
		}
		body, err := str(note.Get("body"), "a note body", true)
		if err != nil {
			return err
		}
		body = strings.ReplaceAll(body, "\r\n", "\n")
		text := fmt.Sprintf("--- %s %d by @%s (%s) at %s%s\n%s%d\n%s\n\n", head, nid, login, role(level), created, extra, web, nid, body)
		blocks = append(blocks, noteBlock{created, order, nid, text})
	}
	sort.SliceStable(blocks, func(i, j int) bool {
		x, y := blocks[i], blocks[j]
		if x.created != y.created {
			return x.created < y.created
		}
		if x.order != y.order {
			return x.order < y.order
		}
		return x.id < y.id
	})
	if len(blocks) == 0 {
		out.WriteString("No comments from trusted authors.\n")
	}
	for _, b := range blocks {
		out.WriteString(b.text)
	}
	return nil
}

// ownerNo prints `no` and says why on stderr.
func (g *GitLab) ownerNo(out *bytes.Buffer, verb, reason string) error {
	g.e.Stdout.Write(append(out.Bytes(), "no\n"...))
	out.Reset()
	g.e.Errf("forge: %s: %s\n", verb, pyjson.OneLine(reason))
	return nil
}

// ownersIssue reads the project's owner and one of its issues, and with more what else a check
// needs of the issue. reason says why the answer is no: not a person's project, or an issue that
// is not open or has another author. strict fails on a missing kind or author id, which
// issue-owner-topic takes for a no.
func (g *GitLab) ownersIssue(P, n string, strict bool, more func(issue *pyjson.Object) error) (owner *pyjson.Object, login, reason string, err error) {
	reason, err = func() (string, error) {
		v, err := g.get(P)
		if err != nil {
			return "", err
		}
		project, err := obj(v, "the project")
		if err != nil {
			return "", err
		}
		ns, err := obj(project.Get("namespace"), "the project's namespace")
		if err != nil {
			return "", err
		}
		kind := ns.Get("kind")
		if _, err := str(kind, "the kind of the project's namespace", false); err != nil && strict {
			return "", err
		}
		if !pyjson.Equal(kind, "user") {
			return "the project's namespace is not a person's account (kind " + ps(kind) + ")", nil
		}
		if owner, err = obj(project.Get("owner"), "the project's owner"); err != nil {
			return "", err
		}
		if login, err = str(owner.Get("username"), "the owner's username", false); err != nil {
			return "", err
		}
		if !pyjson.IsInt(owner.Get("id")) {
			return "", failf("unexpected answer: the project's owner has no id")
		}
		if v, err = g.get(P + "/issues/" + n); err != nil {
			return "", err
		}
		issue, err := obj(v, "the issue")
		if err != nil {
			return "", err
		}
		state, err := str(issue.Get("state"), "the issue's state", false)
		if err != nil {
			return "", err
		}
		author, err := obj(issue.Get("author"), "the author of the issue")
		if err != nil {
			return "", err
		}
		if strict && !pyjson.IsInt(author.Get("id")) {
			return "", failf("unexpected answer: the author of the issue has no id")
		}
		if err := more(issue); err != nil {
			return "", err
		}
		if state != "opened" {
			return "#" + n + " is not open (state " + state + ")", nil
		}
		if !pyjson.Equal(author.Get("id"), owner.Get("id")) || !pyjson.Equal(author.Get("username"), login) {
			who, err := str(author.Get("username"), "the author username", false)
			if err != nil {
				return "", err
			}
			return "#" + n + " was not opened by the owner " + login + " (author " + who + ")", nil
		}
		return "", nil
	}()
	return owner, login, reason, err
}

// openedByOwner is issue-opened-by-owner: who opened a topic, from the forge's record and the
// marks of the bots, never from its labels.
func (g *GitLab) openedByOwner(out *bytes.Buffer, P string, a forge.Args) error {
	n := a.S("n")
	since, err := g.e.Since()
	if err != nil {
		return err
	}
	var body string
	var created time.Time
	_, _, reason, err := g.ownersIssue(P, n, true, func(issue *pyjson.Object) error {
		if !issue.Has("description") {
			return failf("unexpected answer: the issue has no description")
		}
		var err error
		if body, err = str(issue.Get("description"), "a description", true); err != nil {
			return err
		}
		at, err := str(issue.Get("created_at"), "created_at", false)
		if err != nil {
			return err
		}
		var ok bool
		if created, ok = forge.ParseCreated(at); !ok {
			return failf("unexpected answer: created_at is not a time")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if reason == "" {
		reason = forge.NotOwnersOwn(n, body, created, since)
	}
	if reason != "" {
		return g.ownerNo(out, "issue-opened-by-owner", reason)
	}
	out.WriteString("yes\n")
	return nil
}

func (g *GitLab) ownerTopic(out *bytes.Buffer, P string, a forge.Args) error {
	const verb = "issue-owner-topic"
	n := a.S("n")
	var names []string
	owner, login, reason, err := g.ownersIssue(P, n, false, func(issue *pyjson.Object) (err error) {
		names, err = labelNames(issue, "the issue")
		return err
	})
	if err != nil {
		return err
	}
	if reason != "" {
		return g.ownerNo(out, verb, reason)
	}
	if !forge.Contains(names, ownerTopic) {
		return g.ownerNo(out, verb, "#"+n+" does not carry "+ownerTopic)
	}
	var last *pyjson.Object
	err = g.pages(P+"/issues/"+n+"/resource_label_events", nil, func(ev *pyjson.Object) (bool, error) {
		label, isObj := ev.Get("label").(*pyjson.Object)
		if pyjson.Equal(ev.Get("action"), "add") && isObj && pyjson.Equal(label.Get("name"), ownerTopic) {
			if !pyjson.IsInt(ev.Get("id")) {
				return false, failf("unexpected answer: a label event has no id")
			}
			if last == nil || greater(ev.Get("id"), last.Get("id")) {
				last = ev
			}
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	if last == nil {
		return g.ownerNo(out, verb, "no label event adding "+ownerTopic+" on #"+n)
	}
	user, err := obj(last.Get("user"), "the user of a label event")
	if err != nil {
		return err
	}
	actor, err := str(user.Get("username"), "the username of a label event", false)
	if err != nil {
		return err
	}
	if !pyjson.Equal(user.Get("id"), owner.Get("id")) || actor != login {
		return g.ownerNo(out, verb, ownerTopic+" was last added by "+actor+", not by the owner "+login)
	}
	out.WriteString("yes\n")
	return nil
}

func greater(a, b any) bool {
	x, ok1 := a.(int64)
	y, ok2 := b.(int64)
	if ok1 && ok2 {
		return x > y
	}
	return len(ps(a)) > len(ps(b)) || (len(ps(a)) == len(ps(b)) && ps(a) > ps(b))
}

func (g *GitLab) crDiff(out *bytes.Buffer, P string, a forge.Args) error {
	files, err := g.all(P + "/merge_requests/" + a.S("n") + "/diffs")
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, f := range files {
		if f.Get("too_large") == true || f.Get("collapsed") == true {
			p := f.Get("new_path")
			if !pyjson.Truthy(p) {
				p = f.Get("old_path")
			}
			return failf("the diff of %s is too large: GitLab left it out, so the diff is not complete", ps(p))
		}
		old, err := str(f.Get("old_path"), "old_path", false)
		if err != nil {
			return err
		}
		nw, err := str(f.Get("new_path"), "new_path", false)
		if err != nil {
			return err
		}
		diff, err := str(f.Get("diff"), "a diff", true)
		if err != nil {
			return err
		}
		if diff != "" && !strings.HasSuffix(diff, "\n") {
			diff += "\n"
		}
		b.WriteString("diff --git a/" + old + " b/" + nw + "\n")
		if f.Get("new_file") == true {
			b.WriteString("--- /dev/null\n")
		} else {
			b.WriteString("--- a/" + old + "\n")
		}
		if f.Get("deleted_file") == true {
			b.WriteString("+++ /dev/null\n")
		} else {
			b.WriteString("+++ b/" + nw + "\n")
		}
		b.WriteString(diff)
	}
	out.WriteString(b.String())
	return nil
}

func checkLine(job *pyjson.Object) (string, string, error) {
	status := job.Get("status")
	name, err := str(job.Get("name"), "a job name", false)
	if err != nil {
		return "", "", err
	}
	var result string
	switch {
	case pyjson.Equal(status, "success") || (pyjson.Equal(status, "failed") && job.Get("allow_failure") == true):
		result = "pass"
	case pyjson.Equal(status, "failed") || pyjson.Equal(status, "canceled"):
		result = "fail"
	case pyjson.Equal(status, "skipped") || pyjson.Equal(status, "manual"):
		result = "skipping"
	default:
		result = "pending"
	}
	seconds := ""
	switch d := job.Get("duration").(type) {
	case nil:
	case int64:
		seconds = ps(d) + "s"
	case pyjson.BigInt:
		seconds = string(d) + "s"
	case float64:
		seconds = fmt.Sprintf("%ds", int64(d))
	default:
		return "", "", failf("unexpected answer: a job duration is not a number")
	}
	url, err := str(job.Get("web_url"), "a job web_url", true)
	if err != nil {
		return "", "", err
	}
	return result, name + "\t" + result + "\t" + seconds + "\t" + url + "\n", nil
}

type check struct {
	result, line string
	kind         string         // "jobs" or "bridges"
	job          *pyjson.Object // as GitLab gives it
}

func (g *GitLab) checks(P, n string) ([]check, string, error) {
	v, err := g.get(P + "/merge_requests/" + n)
	if err != nil {
		return nil, "", err
	}
	mr, err := obj(v, "the merge request")
	if err != nil {
		return nil, "", err
	}
	return g.checksOf(P, mr)
}

// checksOf is the jobs and bridges of a merge request's head pipeline; nil and its branch when it
// has no pipeline.
func (g *GitLab) checksOf(P string, mr *pyjson.Object) ([]check, string, error) {
	pipeline := mr.Get("head_pipeline")
	if pipeline == nil {
		branch, err := str(mr.Get("source_branch"), "source_branch", false)
		return nil, branch, err
	}
	po, err := obj(pipeline, "head_pipeline")
	if err != nil {
		return nil, "", err
	}
	pid := po.Get("id")
	if !pyjson.IsInt(pid) {
		return nil, "", failf("unexpected answer: head_pipeline has no id")
	}
	lines := []check{}
	for _, kind := range []string{"jobs", "bridges"} {
		err := g.pages(P+"/pipelines/"+ps(pid)+"/"+kind, nil, func(j *pyjson.Object) (bool, error) {
			r, l, err := checkLine(j)
			lines = append(lines, check{r, l, kind, j})
			return false, err
		})
		if err != nil {
			return nil, "", err
		}
	}
	return lines, "", nil
}

// GuardName implements forge.ProtectedForge.
func (*GitLab) GuardName() string { return "factory-guard" }

func (g *GitLab) change(P, n string) (*pyjson.Object, forge.Change, error) {
	var c forge.Change
	v, err := g.get(P + "/merge_requests/" + n)
	if err != nil {
		return nil, c, err
	}
	mr, err := obj(v, "the merge request")
	if err != nil {
		return nil, c, err
	}
	state, err := str(mr.Get("state"), "the merge request's state", false)
	if err != nil {
		return nil, c, err
	}
	if mrStates[state] == "" {
		return nil, c, failf("unexpected answer: the merge request has the state %s", pyjson.Repr(state))
	}
	c.Open = state == "opened"
	for key, to := range map[string]*string{"source_branch": &c.Branch, "target_branch": &c.Base, "sha": &c.Head} {
		if *to, err = str(mr.Get(key), key, false); err != nil {
			return nil, c, err
		}
	}
	from, to := mr.Get("source_project_id"), mr.Get("target_project_id")
	deleted := mr.Has("source_project_id") && from == nil // the fork
	if !forge.IsCommit(c.Head) || !pyjson.IsInt(to) || !pyjson.IsInt(from) && !deleted {
		return nil, c, failf("unexpected answer: the merge request has no head commit or no project")
	}
	c.SameRepo = !deleted && pyjson.Equal(from, to)
	return mr, c, nil
}

// Change implements forge.ProtectedForge.
func (g *GitLab) Change(e *forge.Env, repo, n string) (forge.Change, error) {
	g.e = e
	_, c, err := g.change(Project(repo), n)
	return c, err
}

// ChangeChecks implements forge.ProtectedForge: the checks as cr-checks reads them, from a pipeline
// that ran on the head itself.
func (g *GitLab) ChangeChecks(e *forge.Env, repo, n string, was forge.Change) ([]forge.Check, error) {
	g.e = e
	mr, now, err := g.change(Project(repo), n)
	if err != nil {
		return nil, err
	}
	if now != was {
		return nil, failf("the merge request changed while it was checked")
	}
	pipeline, ok := mr.Get("head_pipeline").(*pyjson.Object)
	if !ok || !pyjson.Equal(pipeline.Get("sha"), was.Head) {
		return nil, failf("no pipeline of the head %s", was.Head)
	}
	jobs, _, err := g.checksOf(Project(repo), mr)
	if err != nil {
		return nil, err
	}
	states := map[string]string{"pass": forge.CheckPassed, "fail": forge.CheckFailed, "skipping": forge.CheckSkipped}
	var checks []forge.Check
	for _, j := range jobs {
		name, _ := j.job.Get("name").(string) // checkLine refused any other
		c := forge.Check{Name: name, State: states[j.result], Guard: j.kind == "jobs" && name == g.GuardName()}
		switch {
		case pyjson.Equal(j.job.Get("status"), "canceled"):
			c.State = forge.CheckCancelled
		case c.Guard && pyjson.Equal(j.job.Get("status"), "failed"):
			c.State = forge.CheckFailed // even when allowed to fail
		}
		checks = append(checks, c)
	}
	return checks, nil
}

func (g *GitLab) crChecks(out *bytes.Buffer, P string, a forge.Args) (int, error) {
	var lines []check
	has := func(r string) bool {
		for _, c := range lines {
			if c.result == r {
				return true
			}
		}
		return false
	}
	for {
		l, branch, err := g.checks(P, a.S("n"))
		if err != nil {
			return 0, err
		}
		if l == nil {
			g.e.Errf("no checks reported on the '%s' branch\n", branch)
			return 1, nil
		}
		lines = l
		if a.B("--watch") && has("pending") {
			g.e.Sleep(10 * time.Second)
			continue
		}
		break
	}
	for _, c := range lines {
		out.WriteString(c.line)
	}
	switch {
	case has("fail"):
		return 1, nil
	case has("pending"):
		return 8, nil
	}
	return 0, nil
}

func (g *GitLab) emitWeb(out *bytes.Buffer, v any, err error, what string) error {
	if err != nil {
		return err
	}
	s, err := webURL(v, what)
	if err != nil {
		return err
	}
	out.WriteString(s)
	return nil
}

func (g *GitLab) issueLabels(out *bytes.Buffer, P string, a forge.Args) error {
	body := pyjson.NewObject()
	if a.Has("--add") {
		body.Set("add_labels", strings.Join(a.L("--add"), ","))
	}
	if a.Has("--remove") {
		body.Set("remove_labels", strings.Join(a.L("--remove"), ","))
	}
	v, err := g.write("PUT", P+"/issues/"+a.S("n"), body)
	return g.emitWeb(out, v, err, "the issue")
}

func (g *GitLab) issueBody(out *bytes.Buffer, P string, a forge.Args) error {
	text, err := readText(a.S("--body-file"))
	if err != nil {
		return err
	}
	ep := P + "/issues/" + a.S("n")
	v, err := g.get(ep)
	if err != nil {
		return err
	}
	issue, err := obj(v, "the issue")
	if err != nil {
		return err
	}
	// A missing description is not an empty one: it could hide a mark.
	if !issue.Has("description") {
		return failf("unexpected answer: a description is not a string")
	}
	current, err := str(issue.Get("description"), "a description", true)
	if err != nil {
		return err
	}
	if forge.Marked(current) {
		text = forge.Mark(text)
	}
	v, err = g.write("PUT", ep, pyjson.NewObject().Set("description", text))
	return g.emitWeb(out, v, err, "the issue")
}

func (g *GitLab) issueClose(out *bytes.Buffer, P string, a forge.Args) error {
	key := "remove_labels"
	if a.S("--reason") == "not-planned" {
		key = "add_labels"
	}
	v, err := g.write("PUT", P+"/issues/"+a.S("n"), pyjson.NewObject().Set("state_event", "close").Set(key, notPlanned))
	return g.emitWeb(out, v, err, "the issue")
}

// ClaimLocked implements forge.Forge.
func (g *GitLab) ClaimLocked(e *forge.Env, repo string, a forge.Args) int {
	g.e = e
	P, n := Project(repo), a.S("n")
	err := func() error {
		v, err := g.get(P + "/issues/" + n)
		if err != nil {
			return err
		}
		item, err := obj(v, "the issue")
		if err != nil {
			return err
		}
		names, err := labelNames(item, "the issue")
		if err != nil {
			return err
		}
		if reason := forge.NotFree(pyjson.Equal(item.Get("state"), "opened"), names, a); reason != "" {
			return &notFree{reason}
		}
		_, err = g.write("PUT", P+"/issues/"+n, pyjson.NewObject().Set("add_labels", a.S("--lock")))
		return err
	}()
	if nf, ok := err.(*notFree); ok {
		e.Errf("forge: issue-claim: #%s is not free (%s)\n", n, nf.reason)
		return 4
	}
	if err != nil {
		e.Errf("forge: issue-claim: %s\n", err)
		return 1
	}
	e.Outf("claimed #%s\n", n)
	return 0
}

type notFree struct{ reason string }

func (n *notFree) Error() string { return n.reason }

// Labelled implements forge.Forge.
func (g *GitLab) Labelled(e *forge.Env, verb, repo, label string) ([]forge.Issue, bool) {
	g.e = e
	var out []forge.Issue
	err := g.pages(Project(repo)+"/issues", []kv{q("state", "opened"), q("labels", label)}, func(i *pyjson.Object) (bool, error) {
		n, err := iid(i, "an issue")
		if err != nil {
			return false, err
		}
		names, err := labelNames(i, "an issue")
		if err != nil {
			return false, err
		}
		nn, _ := n.(int64)
		out = append(out, forge.Issue{N: int(nn), Names: names})
		return false, nil
	})
	if err != nil {
		e.Errf("forge: %s: could not list the issues with %s: %s\n", verb, label, err)
		return nil, false
	}
	return out, true
}

// IssueState implements forge.Forge.
func (g *GitLab) IssueState(e *forge.Env, verb, repo string, n int, quiet bool) (bool, []string, bool) {
	g.e = e
	open, names, err := func() (bool, []string, error) {
		v, err := g.get(Project(repo) + "/issues/" + ps(int64(n)))
		if err != nil {
			return false, nil, err
		}
		item, err := obj(v, "the issue")
		if err != nil {
			return false, nil, err
		}
		names, err := labelNames(item, "the issue")
		return pyjson.Equal(item.Get("state"), "opened"), names, err
	}()
	if err != nil {
		if !quiet {
			e.Errf("forge: %s: could not read #%d: %s\n", verb, n, err)
		}
		return false, nil, false
	}
	return open, names, true
}

// SetLock implements forge.Forge.
func (g *GitLab) SetLock(e *forge.Env, verb, repo string, n int, lock string, add bool) bool {
	g.e = e
	key, what, dir := "remove_labels", "remove", "from"
	if add {
		key, what, dir = "add_labels", "add", "to"
	}
	if _, err := g.write("PUT", Project(repo)+"/issues/"+ps(int64(n)), pyjson.NewObject().Set(key, lock)); err != nil {
		e.Errf("forge: %s: could not %s %s %s #%d: %s\n", verb, what, lock, dir, n, err)
		return false
	}
	return true
}

func (g *GitLab) crCreate(out *bytes.Buffer, P string, a forge.Args) error {
	text, err := readText(a.S("--body-file"))
	if err != nil {
		return err
	}
	title := a.S("--title")
	if a.B("--draft") {
		title = "Draft: " + title
	}
	body := pyjson.NewObject().Set("source_branch", a.S("--head")).Set("target_branch", a.S("--base")).
		Set("title", title).Set("description", text)
	v, err := g.write("POST", P+"/merge_requests", body)
	return g.emitWeb(out, v, err, "the merge request")
}

func (g *GitLab) crReady(out *bytes.Buffer, P string, a forge.Args) error {
	ep := P + "/merge_requests/" + a.S("n")
	v, err := g.get(ep)
	if err != nil {
		return err
	}
	mr, err := obj(v, "the merge request")
	if err != nil {
		return err
	}
	title, err := str(mr.Get("title"), "a title", false)
	if err != nil {
		return err
	}
	var answer any = mr
	if m := draftRe.FindStringIndex(title); m != nil {
		answer, err = g.write("PUT", ep, pyjson.NewObject().Set("title", title[m[1]:]))
	}
	return g.emitWeb(out, answer, err, "the merge request")
}

// crMerge merges the merge request at the commit --match-head only, which GitLab checks itself. It
// never calls /rebase: that would replace the approved commit. rc is 5 when the head is another
// commit.
func (g *GitLab) crMerge(out *bytes.Buffer, P string, a forge.Args) (int, error) {
	n, head := a.S("n"), a.S("--match-head")
	ep := P + "/merge_requests/" + n
	body := pyjson.NewObject().Set("should_remove_source_branch", true).Set("sha", head)
	if a.S("--method") == "squash" {
		body.Set("squash", true)
	}
	v, err := g.write("PUT", ep+"/merge", body)
	if f, ok := err.(*Fail); ok && f.notSent {
		return 0, err
	}
	if mr, ok := pyjson.Obj(v); ok && err == nil && mr.Get("state") == "merged" {
		emitMerged(out, mr, a)
		return 0, nil
	}
	// Refused, or not merged yet: the state decides, never glab's message.
	v, err = g.get(ep)
	mr, _ := pyjson.Obj(v)
	if err != nil || mr == nil {
		return 0, failf(notExplained)
	}
	state, _ := mr.Get("state").(string)
	sha, _ := mr.Get("sha").(string)
	switch {
	case state == "" || !forge.IsCommit(sha):
		return 0, failf(notExplained)
	case state == "merged" && sha == head:
		emitMerged(out, mr, a)
		return 0, nil
	case state == "merged": // "nothing merged" would be untrue
		return 0, failf("#%s is already merged at %s, not %s", n, sha, head)
	case sha != head:
		g.e.Errf("forge: cr-merge: the head of #%s is %s, not %s: nothing merged\n", n, sha, head)
		return 5, nil
	}
	why, ok := mr.Get("detailed_merge_status").(string)
	if !ok {
		why = "no detailed_merge_status"
	}
	if e := mr.Get("merge_error"); e != nil {
		why += ": " + ps(e)
	}
	return 0, failf("GitLab did not merge #%s: %s", n, pyjson.OneLine(why))
}

const notExplained = "the forge refused the merge and its state does not say why"

// emitMerged prints the link of a merged merge request, then how it was merged. The project's
// merge method decides whether there is a merge commit, not --method.
func emitMerged(out *bytes.Buffer, mr *pyjson.Object, a forge.Args) {
	if link, err := webURL(mr, "the merge request"); err == nil {
		out.WriteString(link)
	}
	how := a.S("--method")
	switch {
	case how == "squash":
	case mr.Get("merge_commit_sha") == nil:
		how = "fast-forward"
	case how == "rebase":
		how = "merge-instead-of-rebase: the GitLab project's merge method makes a merge commit"
	}
	out.WriteString("merged " + a.S("--match-head") + " " + how + "\n")
}

func (g *GitLab) releaseCreate(out *bytes.Buffer, P string, a forge.Args) error {
	text, err := readText(a.S("--notes-file"))
	if err != nil {
		return err
	}
	v, err := g.write("POST", P+"/releases", pyjson.NewObject().Set("tag_name", a.S("tag")).Set("name", a.S("tag")).Set("description", text))
	if err != nil {
		return err
	}
	answer, err := obj(v, "the release")
	if err != nil {
		return err
	}
	links, err := obj(answer.Get("_links"), "the release's _links")
	if err != nil {
		return err
	}
	self, err := str(links.Get("self"), "the release's link", false)
	if err != nil {
		return err
	}
	out.WriteString(self + "\n")
	return nil
}

func (g *GitLab) runWatch(out *bytes.Buffer, P string, a forge.Args) error {
	id := a.S("run_id")
	for {
		v, err := g.get(P + "/pipelines/" + id)
		if err != nil {
			return err
		}
		run, err := obj(v, "the pipeline")
		if err != nil {
			return err
		}
		status, err := str(run.Get("status"), "a pipeline status", false)
		if err != nil {
			return err
		}
		if !forge.Contains(runActive, status) {
			url, err := str(run.Get("web_url"), "a pipeline web_url", false)
			if err != nil {
				return err
			}
			out.WriteString(id + " " + status + " " + url + "\n")
			return nil
		}
		g.e.Sleep(3 * time.Second)
	}
}

func (g *GitLab) labelCreate(P string, a forge.Args) error {
	name, color := a.S("name"), "#"+a.S("--color")
	var found any
	err := g.pages(P+"/labels", []kv{q("search", name), q("include_ancestor_groups", "false")}, func(l *pyjson.Object) (bool, error) {
		if pyjson.Equal(l.Get("name"), name) && pyjson.IsInt(l.Get("id")) {
			found = l.Get("id")
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	var v any
	if found != nil {
		v, err = g.write("PUT", P+"/labels/"+ps(found), pyjson.NewObject().Set("new_name", name).Set("color", color).Set("description", a.S("--description")))
	} else {
		v, err = g.write("POST", P+"/labels", pyjson.NewObject().Set("name", name).Set("color", color).Set("description", a.S("--description")))
	}
	if err != nil {
		return err
	}
	_, err = obj(v, "the label")
	return err
}

func (g *GitLab) commentCreate(out *bytes.Buffer, repo, P string, a forge.Args) error {
	text, err := readText(a.S("--body-file"))
	if err != nil {
		return err
	}
	kind := "merge_requests"
	if a.S("kind") == "issue" {
		kind = "issues"
	}
	v, err := g.write("POST", P+"/"+kind+"/"+a.S("n")+"/notes", pyjson.NewObject().Set("body", text))
	if err != nil {
		return err
	}
	note, err := obj(v, "the note")
	if err != nil {
		return err
	}
	if !pyjson.IsInt(note.Get("id")) {
		return failf("unexpected answer: the note has no id")
	}
	out.WriteString(g.url + "/" + repo + "/-/" + kind + "/" + a.S("n") + "#note_" + ps(note.Get("id")) + "\n")
	return nil
}

func (g *GitLab) issueCreate(out *bytes.Buffer, P string, a forge.Args) error {
	text, err := readText(a.S("--body-file"))
	if err != nil {
		return err
	}
	body := pyjson.NewObject().Set("title", a.S("--title")).Set("description", forge.Mark(text))
	if a.Has("--label") {
		body.Set("labels", strings.Join(a.L("--label"), ","))
	}
	v, err := g.write("POST", P+"/issues", body)
	return g.emitWeb(out, v, err, "the issue")
}

func (g *GitLab) crClose(out *bytes.Buffer, P string, a forge.Args) error {
	v, err := g.write("PUT", P+"/merge_requests/"+a.S("n"), pyjson.NewObject().Set("state_event", "close"))
	return g.emitWeb(out, v, err, "the merge request")
}

func (g *GitLab) runList(out *bytes.Buffer, P string, a forge.Args) error {
	query := []kv{q("order_by", "id"), q("sort", "desc"), q("per_page", 20), q("page", 1)}
	if a.Has("--branch") {
		query = append(query, q("ref", a.S("--branch")))
	}
	v, err := g.get(P+"/pipelines", query...)
	if err != nil {
		return err
	}
	runs, err := objects(v, "the pipelines")
	if err != nil {
		return err
	}
	list := []any{}
	for _, run := range runs {
		if !pyjson.IsInt(run.Get("id")) {
			return failf("unexpected answer: a pipeline has no id")
		}
		st := [2]string{"queued", ""}
		if s, ok := run.Get("status").(string); ok {
			if m, ok := runStates[s]; ok {
				st = m
			}
		}
		name, err := str(run.Get("name"), "a name", true)
		if err != nil {
			return err
		}
		ref, err := str(run.Get("ref"), "a ref", true)
		if err != nil {
			return err
		}
		created, err := str(run.Get("created_at"), "created_at", false)
		if err != nil {
			return err
		}
		url, err := str(run.Get("web_url"), "a web_url", false)
		if err != nil {
			return err
		}
		list = append(list, pyjson.NewObject().Set("databaseId", run.Get("id")).Set("workflowName", name).
			Set("headBranch", ref).Set("status", st[0]).Set("conclusion", st[1]).Set("createdAt", created).Set("url", url))
	}
	out.WriteString(pyjson.Dump(list) + "\n")
	return nil
}

var _ forge.Forge = (*GitLab)(nil)
