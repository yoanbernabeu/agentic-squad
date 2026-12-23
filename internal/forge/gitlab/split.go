package gitlab

import (
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/split"
)

// Split is the GitLab adapter of the split verbs: GET reads, POST projects/<P>/issues, POST
// .../notes and PUT projects/<P>/issues/<n> {add_labels} (the calls of issue-create,
// comment-create and issue-labels).
type Split struct {
	gl   *GitLab
	repo string
	P    string
}

// SplitAdapter returns the split adapter of a repo.
func (g *GitLab) SplitAdapter(e *forge.Env, repo string) split.Adapter {
	g.e = e
	return &Split{g, repo, Project(repo)}
}

// wrap turns a GitLab failure into split's: a 404 into NotFound, any other into Fail.
func wrap(err error) error {
	if err == nil {
		return nil
	}
	if f, ok := err.(*Fail); ok {
		if strings.Contains(f.Msg, "(HTTP 404)") || strings.Contains(f.Msg, "(HTTP 410)") {
			return split.NotFound{}
		}
		return &split.Fail{Msg: f.Msg}
	}
	return err
}

// read is a read whose stderr is kept, so that a 404 is told from a failure.
func (s *Split) read(endpoint string, query ...kv) (any, error) {
	argv := []string{"api", "--hostname", s.gl.host, s.gl.full(endpoint, query)}
	var errb strings.Builder
	out, rc, err := s.gl.e.Output(append([]string{cli}, argv...), nil, &errb)
	if err != nil {
		return nil, wrap(failf("could not run glab: %s", forge.Strerror(err)))
	}
	if rc != 0 {
		msg := errb.String()
		if strings.Contains(msg, "(HTTP 404)") || strings.Contains(msg, "(HTTP 410)") || strings.Contains(msg, "404 Not Found") {
			return nil, split.NotFound{}
		}
		s.gl.e.Errf("%s", msg)
		return nil, &split.Fail{Msg: "glab exited with code " + ps(int64(rc)) + " on " + argv[len(argv)-1]}
	}
	v, perr, ok := pyjson.LoadsBytes(out)
	if !ok || perr != nil {
		return nil, &split.Fail{Msg: "unexpected answer: not JSON from " + argv[len(argv)-1]}
	}
	return v, nil
}

func or(a, b any) any {
	if pyjson.Truthy(a) {
		return a
	}
	return b
}

func (s *Split) note(n int64, v any) (split.Comment, error) {
	item, err := obj(v, "a note")
	if err != nil {
		return split.Comment{}, wrap(err)
	}
	if !pyjson.IsInt(item.Get("id")) {
		return split.Comment{}, &split.Fail{Msg: "unexpected answer: a note has no id"}
	}
	trusted, err := s.gl.trusted(s.P, item.Get("author"))
	if err != nil {
		return split.Comment{}, wrap(err)
	}
	body, err := str(item.Get("body"), "a note body", true)
	if err != nil {
		return split.Comment{}, wrap(err)
	}
	return split.Comment{ID: item.Get("id"), Issue: n, Trusted: trusted, Body: body, CreatedAt: item.Get("created_at"),
		UpdatedAt: or(item.Get("updated_at"), item.Get("created_at")), System: item.Get("system") == true}, nil
}

// Comment implements split.Adapter.
func (s *Split) Comment(parent, cid int64) (split.Comment, error) {
	v, err := s.read(s.P + "/issues/" + ps(parent) + "/notes/" + ps(cid))
	if err != nil {
		return split.Comment{}, err
	}
	c, err := s.note(parent, v)
	if err != nil {
		return c, err
	}
	if c.System {
		return c, split.NotFound{}
	}
	if iid := v.(*pyjson.Object).Get("noteable_iid"); iid != nil && !pyjson.Equal(iid, parent) {
		c.Issue = iid
	}
	return c, nil
}

func (s *Split) allNotes(n int64) ([]*pyjson.Object, error) {
	items, err := s.gl.all(s.P+"/issues/"+ps(n)+"/notes", q("sort", "asc"), q("order_by", "created_at"))
	return items, wrap(err)
}

// Comments implements split.Adapter.
func (s *Split) Comments(n int64) ([]split.Comment, error) {
	items, err := s.allNotes(n)
	if err != nil {
		return nil, err
	}
	out := []split.Comment{}
	var all []split.Comment
	for _, x := range items {
		c, err := s.note(n, x)
		if err != nil {
			return nil, err
		}
		all = append(all, c)
	}
	for _, c := range all {
		if !c.System {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Split) shape(v any) (split.Issue, error) {
	item, err := obj(v, "an issue")
	if err != nil {
		return split.Issue{}, wrap(err)
	}
	st := item.Get("state")
	if !pyjson.Equal(st, "opened") && !pyjson.Equal(st, "closed") {
		return split.Issue{}, &split.Fail{Msg: "unexpected answer: an issue has the state " + pyjson.Repr(st)}
	}
	n, err := iid(item, "an issue")
	if err != nil {
		return split.Issue{}, wrap(err)
	}
	names, err := labelNames(item, "an issue")
	if err != nil {
		return split.Issue{}, wrap(err)
	}
	body, err := str(item.Get("description"), "a description", true)
	if err != nil {
		return split.Issue{}, wrap(err)
	}
	num, _ := n.(int64)
	return split.Issue{Number: num, Open: pyjson.Equal(st, "opened"), Labels: names, Body: body,
		CreatedAt: item.Get("created_at"), Author: item.Get("author")}, nil
}

// Issue implements split.Adapter.
func (s *Split) Issue(n int64) (split.Issue, error) {
	v, err := s.read(s.P + "/issues/" + ps(n))
	if err != nil {
		return split.Issue{}, err
	}
	return s.shape(v)
}

// BodyTrusted implements split.Adapter: the author, and every editor of the description, are
// trusted (the test of issue-deps).
func (s *Split) BodyTrusted(it split.Issue) (bool, error) {
	ok, err := s.gl.trusted(s.P, it.Author)
	if err != nil || !ok {
		return false, wrap(err)
	}
	notes, err := s.allNotes(it.Number)
	if err != nil {
		return false, err
	}
	for _, note := range notes {
		body := ""
		if b := note.Get("body"); pyjson.Truthy(b) {
			body = ps(b)
		}
		if note.Get("system") == true && strings.HasPrefix(body, "changed the description") {
			ok, err := s.gl.trusted(s.P, note.Get("author"))
			if err != nil {
				return false, wrap(err)
			}
			if !ok {
				return false, nil
			}
		}
	}
	return true, nil
}

// IssuesSince implements split.Adapter.
func (s *Split) IssuesSince(since string) ([]split.Issue, error) {
	items, err := s.gl.all(s.P+"/issues", q("created_after", since), q("scope", "all"), q("order_by", "created_at"), q("sort", "asc"))
	if err != nil {
		return nil, wrap(err)
	}
	out := []split.Issue{}
	for _, i := range items {
		x, err := s.shape(i)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// PlanURL implements split.Adapter.
func (s *Split) PlanURL(parent, cid int64) string {
	return s.gl.url + "/" + s.repo + "/-/issues/" + ps(parent) + "#note_" + ps(cid)
}

// CreateIssue implements split.Adapter.
func (s *Split) CreateIssue(title, body string) (int64, error) {
	v, err := s.gl.write("POST", s.P+"/issues", pyjson.NewObject().Set("title", title).Set("description", body))
	if err != nil {
		return 0, wrap(err)
	}
	item, err := obj(v, "the issue")
	if err != nil {
		return 0, wrap(err)
	}
	n, err := iid(item, "the issue")
	if err != nil {
		return 0, wrap(err)
	}
	num, _ := n.(int64)
	return num, nil
}

// AddLabels implements split.Adapter.
func (s *Split) AddLabels(n int64, names []string) error {
	_, err := s.gl.write("PUT", s.P+"/issues/"+ps(n), pyjson.NewObject().Set("add_labels", strings.Join(names, ",")))
	return wrap(err)
}

// CreateComment implements split.Adapter.
func (s *Split) CreateComment(n int64, body string) error {
	_, err := s.gl.write("POST", s.P+"/issues/"+ps(n)+"/notes", pyjson.NewObject().Set("body", body))
	return wrap(err)
}
