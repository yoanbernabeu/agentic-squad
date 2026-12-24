package github

import (
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/split"
)

// Split is the GitHub adapter of the split verbs: `gh api` reads, and the write forms of
// issue-create, issue-labels and comment-create.
type Split struct {
	e    *forge.Env
	repo string
}

// SplitAdapter returns the split adapter of a repo.
func (g *GitHub) SplitAdapter(e *forge.Env, repo string) split.Adapter { return &Split{e, repo} }

var (
	issueURL   = regexp.MustCompile(`/issues/([1-9][0-9]*)$`)
	createdURL = regexp.MustCompile(`/issues/([1-9][0-9]*)\s*$`)
)

// gh is gh's stdout: NotFound on HTTP 404/410, *Fail otherwise.
func (s *Split) gh(argv []string) ([]byte, error) {
	var errb strings.Builder
	out, rc, err := s.e.Output(append([]string{"gh"}, argv...), nil, &errb)
	if err != nil {
		return nil, &split.Fail{Msg: "could not run gh: " + forge.Strerror(err)}
	}
	if rc != 0 {
		msg := errb.String()
		if strings.Contains(msg, "(HTTP 404)") || strings.Contains(msg, "(HTTP 410)") {
			return nil, split.NotFound{}
		}
		s.e.Errf("%s", msg)
		return nil, &split.Fail{Msg: "gh exited with code " + itoa(rc) + " on " + argv[len(argv)-1]}
	}
	return out, nil
}

func (s *Split) json(argv []string) (any, error) {
	out, err := s.gh(argv)
	if err != nil {
		return nil, err
	}
	v, perr, ok := pyjson.LoadsBytes(out)
	if !ok || perr != nil {
		return nil, &split.Fail{Msg: "unexpected answer: not JSON from " + argv[len(argv)-1]}
	}
	return v, nil
}

func (s *Split) pages(endpoint string) ([]*pyjson.Object, error) {
	out, err := s.gh([]string{"api", "--paginate", endpoint})
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(out) {
		return nil, &split.Fail{Msg: "unexpected answer from " + endpoint + ": 'utf-8' codec can't decode the answer"}
	}
	items, perr := pyjson.Pages(string(out))
	if perr != nil {
		return nil, &split.Fail{Msg: "unexpected answer from " + endpoint + ": " + perr.Error()}
	}
	return items, nil
}

func trustedAny(v any) bool {
	s, ok := v.(string)
	return ok && forge.Contains(trustedAssoc, s)
}

func or(a, b any) any {
	if pyjson.Truthy(a) {
		return a
	}
	return b
}

func (s *Split) shapeComment(v any) (split.Comment, error) {
	c, ok := v.(*pyjson.Object)
	if !ok || !pyjson.IsInt(c.Get("id")) {
		return split.Comment{}, &split.Fail{Msg: "unexpected answer: a comment has no id"}
	}
	url := ""
	if x := c.Get("issue_url"); pyjson.Truthy(x) {
		url = pyjson.PyStr(x)
	}
	var issue any
	if m := issueURL.FindStringSubmatch(strings.TrimSuffix(url, "\n")); m != nil {
		issue, _ = pyjson.Loads(m[1])
	}
	body := ""
	if x := c.Get("body"); pyjson.Truthy(x) {
		body = pyjson.PyStr(x)
	}
	return split.Comment{ID: c.Get("id"), Issue: issue, Trusted: trustedAny(c.Get("author_association")),
		Body: body, CreatedAt: c.Get("created_at"), UpdatedAt: or(c.Get("updated_at"), c.Get("created_at"))}, nil
}

func (s *Split) shapeIssue(v any) (split.Issue, error) {
	i, ok := v.(*pyjson.Object)
	if !ok {
		return split.Issue{}, &split.Fail{Msg: "unexpected answer: not an issue"}
	}
	n, isInt := i.Get("number").(int64)
	labels, isList := i.Get("labels").([]any)
	if !isInt || !isList {
		return split.Issue{}, &split.Fail{Msg: "unexpected answer: not an issue"}
	}
	body := ""
	if x := i.Get("body"); pyjson.Truthy(x) {
		body = pyjson.PyStr(x)
	}
	return split.Issue{Number: n, Open: pyjson.Equal(i.Get("state"), "open"), Labels: names(labels), Body: body,
		CreatedAt: i.Get("created_at"), PR: i.Has("pull_request"), Trusted: trustedAny(i.Get("author_association"))}, nil
}

// Comment implements split.Adapter.
func (s *Split) Comment(parent, cid int64) (split.Comment, error) {
	v, err := s.json([]string{"api", "repos/" + s.repo + "/issues/comments/" + i64(cid)})
	if err != nil {
		return split.Comment{}, err
	}
	return s.shapeComment(v)
}

// Comments implements split.Adapter.
func (s *Split) Comments(n int64) ([]split.Comment, error) {
	items, err := s.pages("repos/" + s.repo + "/issues/" + i64(n) + "/comments")
	if err != nil {
		return nil, err
	}
	out := []split.Comment{}
	for _, it := range items {
		c, err := s.shapeComment(it)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// Issue implements split.Adapter.
func (s *Split) Issue(n int64) (split.Issue, error) {
	v, err := s.json([]string{"api", "repos/" + s.repo + "/issues/" + i64(n)})
	if err != nil {
		return split.Issue{}, err
	}
	return s.shapeIssue(v)
}

// BodyTrusted implements split.Adapter.
func (s *Split) BodyTrusted(it split.Issue) (bool, error) { return it.Trusted, nil }

// IssuesSince implements split.Adapter.
func (s *Split) IssuesSince(since string) ([]split.Issue, error) {
	items, err := s.pages("repos/" + s.repo + "/issues?state=all&since=" + since + "&per_page=100")
	if err != nil {
		return nil, err
	}
	out := []split.Issue{}
	for _, it := range items {
		x, err := s.shapeIssue(it)
		if err != nil {
			return nil, err
		}
		if !x.PR {
			out = append(out, x)
		}
	}
	return out, nil
}

// PlanURL implements split.Adapter.
func (s *Split) PlanURL(parent, cid int64) string {
	return "https://github.com/" + s.repo + "/issues/" + i64(parent) + "#issuecomment-" + i64(cid)
}

// bodyFile writes a body to a temporary file, which the caller removes.
func bodyFile(body string) (string, error) {
	f, err := os.CreateTemp("", "forge-split-*.md")
	if err != nil {
		return "", &ghError{"cannot write a body file: " + forge.Strerror(err)}
	}
	_, err = f.WriteString(body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", &ghError{"cannot write a body file: " + forge.Strerror(err)}
	}
	return f.Name(), nil
}

func (s *Split) write(verb string, a forge.Args, body *string) (string, error) {
	if body != nil {
		tmp, err := bodyFile(*body)
		if err != nil {
			return "", &split.Fail{Msg: err.Error()}
		}
		defer os.Remove(tmp)
		a["--body-file"] = tmp
	}
	out, err := s.gh(Command(verb, s.repo, a)[1:])
	if _, nf := err.(split.NotFound); nf {
		return "", &split.Fail{Msg: verb + ": not found"}
	}
	if err != nil {
		return "", err
	}
	return strings.ToValidUTF8(string(out), "\uFFFD"), nil
}

// CreateIssue implements split.Adapter.
func (s *Split) CreateIssue(title, body string) (int64, error) {
	out, err := s.write("issue-create", forge.Args{"--title": title}, &body)
	if err != nil {
		return 0, err
	}
	m := createdURL.FindStringSubmatch(out)
	if m == nil {
		return 0, &split.Fail{Msg: "unexpected answer: gh issue create printed no issue URL"}
	}
	v, _ := pyjson.Loads(m[1])
	n, _ := v.(int64)
	return n, nil
}

// AddLabels implements split.Adapter.
func (s *Split) AddLabels(n int64, labels []string) error {
	_, err := s.write("issue-labels", forge.Args{"n": i64(n), "--add": labels}, nil)
	return err
}

// CreateComment implements split.Adapter.
func (s *Split) CreateComment(n int64, body string) error {
	_, err := s.write("comment-create", forge.Args{"kind": "issue", "n": i64(n)}, &body)
	return err
}

func i64(n int64) string { return pyjson.PyStr(n) }
