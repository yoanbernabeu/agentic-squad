// Package split splits a large topic into sub-topics: the forge-neutral part of split-check,
// issue-split and issue-part (the Go port of squad/split.py). The plan format, its checks and
// the markers are described in that file's head.
package split

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/deps"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

const (
	openBlock  = "```factory-split"
	closeBlock = "```"
	minSubs    = 3
	maxSubs    = 5
	ready      = "factory:ready-for-spec"
	blocked    = "factory:blocked"
)

var (
	keys    = []string{"title", "problem", "criteria", "after", "inactive", "activates"}
	partOfR = regexp.MustCompile(`^(?i) {0,3}(?:[-*] )?part of`)
	pinR    = regexp.MustCompile(`^<!-- factory:split-plan=([1-9][0-9]*) sha256=([0-9a-f]{64}) -->$`)
	partR   = regexp.MustCompile(`^<!-- factory:part parent=([1-9][0-9]*) piece=([1-5]) of=([3-5]) plan=([1-9][0-9]*) sha256=([0-9a-f]{64}) -->$`)
	goLbls  = []string{"factory:needs-human", "human:go", "factory:in-progress"}
	notWith = []string{"human:no-go", "factory:split"}
)

// Refused: the verb refuses (exit 5, nothing written).
type Refused struct{ Msg string }

func (e *Refused) Error() string { return e.Msg }

// Fail: a forge call failed (exit 1).
type Fail struct{ Msg string }

func (e *Fail) Error() string { return e.Msg }

// NotFound: a forge read answered 404 (or 410).
type NotFound struct{}

func (NotFound) Error() string { return "" }

func refused(format string, a ...any) error { return &Refused{fmt.Sprintf(format, a...)} }

// Comment is a comment as an adapter gives it.
type Comment struct {
	ID        any // an int
	Issue     any // the issue it belongs to (nil when it is not the parent's)
	Trusted   bool
	Body      string
	CreatedAt any
	UpdatedAt any
	System    bool
}

// Issue is an issue as an adapter gives it.
type Issue struct {
	Number    int64
	Open      bool
	Labels    []string
	Body      string
	CreatedAt any
	PR        bool
	Trusted   bool // GitHub: author_association
	Author    any  // GitLab: the author object
}

// Adapter is what a forge gives the split verbs. Each method returns *Fail when a call fails
// and NotFound on a 404.
type Adapter interface {
	Comment(parent, cid int64) (Comment, error)
	Comments(n int64) ([]Comment, error)
	Issue(n int64) (Issue, error)
	BodyTrusted(it Issue) (bool, error)
	IssuesSince(since string) ([]Issue, error)
	PlanURL(parent, cid int64) string
	CreateIssue(title, body string) (int64, error)
	AddLabels(n int64, names []string) error
	CreateComment(n int64, body string) error
}

// LinesOf splits a text into lines, a trailing \r dropped from each.
func LinesOf(text string) []string {
	ls := strings.Split(text, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimRight(l, "\r")
	}
	return ls
}

func rstrip(s string) string { return strings.TrimRightFunc(s, pyjson.IsSpace) }

func blockOf(body string) (string, error) {
	ls := LinesOf(body)
	var opens []int
	for i, l := range ls {
		if rstrip(l) == openBlock {
			opens = append(opens, i)
		}
	}
	if len(opens) == 0 {
		return "", refused("no factory-split block")
	}
	if len(opens) > 1 {
		return "", refused("%d factory-split blocks, expected one", len(opens))
	}
	start := opens[0] + 1
	for j := start; j < len(ls); j++ {
		if rstrip(ls[j]) == closeBlock {
			return strings.Join(ls[start:j], "\n"), nil
		}
	}
	return "", refused("the factory-split block is not closed by a ``` line")
}

func laundered(line string) string {
	if len(deps.Numbers(line)) > 0 || len(deps.Numbers("- "+line)) > 0 {
		return "a line that reads as a dependency (Depends on #n)"
	}
	if partOfR.MatchString(line) {
		return "a line that starts with 'part of'"
	}
	if strings.Contains(line, "<!--") || strings.Contains(line, "-->") {
		return "an HTML comment marker (<!-- or -->)"
	}
	if _, _, ok := deps.Fence(line); ok {
		return "a line that opens a code fence"
	}
	return ""
}

func textField(where string, v any, longest int, oneLine bool) error {
	s, ok := v.(string)
	if !ok {
		return refused("%s: not a string", where)
	}
	if n := utf8.RuneCountInString(s); n < 1 || n > longest {
		return refused("%s: %d characters, expected 1 to %d", where, n, longest)
	}
	if oneLine && strings.ContainsAny(s, "\n\r") {
		return refused("%s: more than one line", where)
	}
	for _, line := range LinesOf(s) {
		if why := laundered(line); why != "" {
			return refused("%s: %s", where, why)
		}
	}
	return nil
}

func validate(v any) error {
	o, ok := v.(*pyjson.Object)
	if !ok {
		return refused("the block is not one JSON object")
	}
	for _, k := range o.Keys {
		if k != "version" && k != "subtopics" {
			return refused("unknown key %s", k)
		}
	}
	for _, k := range []string{"version", "subtopics"} {
		if !o.Has(k) {
			return refused("missing key %s", k)
		}
	}
	if ver, ok := o.Get("version").(int64); !ok || ver != 1 {
		return refused("version: must be the integer 1")
	}
	subs, ok := o.Get("subtopics").([]any)
	if !ok {
		return refused("subtopics: not a list")
	}
	n := len(subs)
	if n < minSubs || n > maxSubs {
		return refused("subtopics: %d sub-topics, expected %d to %d", n, minSubs, maxSubs)
	}
	for i, xv := range subs {
		k := i + 1
		at := fmt.Sprintf("subtopics[%d]", k)
		x, ok := xv.(*pyjson.Object)
		if !ok {
			return refused("%s: not an object", at)
		}
		for _, key := range x.Keys {
			if !contains(keys, key) {
				return refused("%s: unknown key %s", at, key)
			}
		}
		if k < n && x.Has("activates") {
			return refused("%s.activates: only the last sub-topic has activates", at)
		}
		if k == n && x.Has("inactive") {
			return refused("%s.inactive: the last sub-topic has activates, not inactive", at)
		}
		last := "inactive"
		if k == n {
			last = "activates"
		}
		for _, key := range []string{"title", "problem", "criteria", "after", last} {
			if !x.Has(key) {
				return refused("%s: missing key %s", at, key)
			}
		}
		if err := textField(at+".title", x.Get("title"), 100, true); err != nil {
			return err
		}
		if err := textField(at+".problem", x.Get("problem"), 2000, false); err != nil {
			return err
		}
		crit, ok := x.Get("criteria").([]any)
		if !ok || len(crit) < 1 || len(crit) > 10 {
			return refused("%s.criteria: expected a list of 1 to 10 strings", at)
		}
		for i, c := range crit {
			if err := textField(fmt.Sprintf("%s.criteria[%d]", at, i+1), c, 300, true); err != nil {
				return err
			}
		}
		after, ok := x.Get("after").([]any)
		if !ok {
			return refused("%s.after: not a list", at)
		}
		seen := map[int64]bool{}
		for _, av := range after {
			if !pyjson.IsInt(av) {
				return refused("%s.after: %s is not an integer", at, pyjson.DumpASCII(av))
			}
			a, small := av.(int64)
			if !small { // a BigInt: far past any index
				return refused("%s.after: %s is not before %d", at, pyjson.PyStr(av), k)
			}
			if a < 1 {
				return refused("%s.after: %d is not a sub-topic index", at, a)
			}
			if a >= int64(k) {
				return refused("%s.after: %d is not before %d", at, a, k)
			}
			if seen[a] {
				return refused("%s.after: %d is named twice", at, a)
			}
			seen[a] = true
		}
		if k == n {
			for a := int64(1); a < int64(n); a++ {
				if !seen[a] {
					return refused("%s.after: misses %d (the last sub-topic comes after every other)", at, a)
				}
			}
			if err := textField(at+".activates", x.Get("activates"), 300, true); err != nil {
				return err
			}
		} else if err := textField(at+".inactive", x.Get("inactive"), 300, true); err != nil {
			return err
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Digest is the plan's hash: SHA-256 of its canonical JSON (sorted keys, compact, UTF-8).
func Digest(v any) string {
	sum := sha256.Sum256([]byte(pyjson.Dumps(v, pyjson.DumpOptions{SortKeys: true, Compact: true})))
	return hex.EncodeToString(sum[:])
}

// plan is a checked plan.
type plan struct{ subs []*pyjson.Object }

func (p plan) title(k int) string         { return p.subs[k-1].Get("title").(string) }
func (p plan) str(k int, f string) string { return p.subs[k-1].Get(f).(string) }
func (p plan) after(k int) []int {
	var out []int
	for _, a := range p.subs[k-1].Get("after").([]any) {
		out = append(out, int(a.(int64)))
	}
	return out
}

// Check reads and checks the plan of a comment's body: the plan and its hash.
func Check(body string) (plan, string, error) {
	text, err := blockOf(body)
	if err != nil {
		return plan{}, "", err
	}
	v, err := pyjson.LoadsOpt(text, pyjson.Options{NoDupKeys: true, RejectConstant: true})
	if err != nil {
		return plan{}, "", refused("the block is not valid JSON (%s)", pyjson.OneLine(err.Error()))
	}
	if err := validate(v); err != nil {
		return plan{}, "", err
	}
	var p plan
	for _, s := range v.(*pyjson.Object).Get("subtopics").([]any) {
		p.subs = append(p.subs, s.(*pyjson.Object))
	}
	return p, Digest(v), nil
}

func marker(parent int64, k, n int, planID int64, hexd string) string {
	return fmt.Sprintf("<!-- factory:part parent=%d piece=%d of=%d plan=%d sha256=%s -->", parent, k, n, planID, hexd)
}

func doneLine(planID int64, hexd string) string {
	return fmt.Sprintf("<!-- factory:split-done plan=%d sha256=%s -->", planID, hexd)
}

func titleOf(p plan, k int, parent int64) string {
	return fmt.Sprintf("%s (%d/%d of #%d)", p.title(k), k, len(p.subs), parent)
}

func bodyOf(p plan, k int, nums map[int]int64, parent, planID int64, hexd, url string) string {
	n := len(p.subs)
	var crit []string
	for _, c := range p.subs[k-1].Get("criteria").([]any) {
		crit = append(crit, "- "+c.(string))
	}
	if k < n {
		crit = append(crit, "- Inactive: "+p.str(k, "inactive"))
	} else {
		crit = append(crit, "- Activates: "+p.str(k, "activates"))
	}
	parts := []string{fmt.Sprintf("Part of #%d", parent), p.str(k, "problem"), "## Acceptance criteria", strings.Join(crit, "\n")}
	if after := p.after(k); len(after) > 0 {
		var refs []string
		for _, a := range after {
			refs = append(refs, fmt.Sprintf("#%d", nums[a]))
		}
		parts = append(parts, "Depends on "+strings.Join(refs, ", "))
	}
	parts = append(parts, fmt.Sprintf("Piece %d of %d of #%d, created by the forge helper from the split plan "+
		"%s approved by the owner.\n", k, n, parent, url)+marker(parent, k, n, planID, hexd))
	return strings.Join(parts, "\n\n")
}

func doneOf(p plan, nums map[int]int64, planID int64, hexd string) string {
	n := len(p.subs)
	var items []string
	for k := 1; k <= n; k++ {
		items = append(items, fmt.Sprintf("- #%d %s (piece %d of %d)", nums[k], p.title(k), k, n))
	}
	return "### 🧩 Split into sub-topics\n\n" + strings.Join(items, "\n") + "\n\n" + doneLine(planID, hexd) + "\n"
}

// Part is a body's one factory:part marker.
type Part struct {
	Parent int64
	Piece  int
	Of     int
	Plan   int64
	Hash   string
}

// PartOf reads the one factory:part marker line of a body.
func PartOf(body string) (Part, bool) {
	var found [][]string
	for _, line := range LinesOf(body) {
		if m := partR.FindStringSubmatch(line); m != nil {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		return Part{}, false
	}
	m := found[0]
	p, err1 := strconv.ParseInt(m[1], 10, 64)
	k, _ := strconv.Atoi(m[2])
	n, _ := strconv.Atoi(m[3])
	id, err2 := strconv.ParseInt(m[4], 10, 64)
	if k > n || err1 != nil || err2 != nil {
		return Part{}, false
	}
	return Part{p, k, n, id, m[5]}, true
}

var isoRe = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})(?:[T ]([0-9]{2})(?::([0-9]{2})(?::([0-9]{2})(?:[.,]([0-9]+))?)?)?)?(?:([+-])([0-9]{2}):?([0-9]{2})(?::?([0-9]{2}))?)?$`)

// When reads an ISO 8601 time of the forge (Z or an offset, with or without fractions), as
// datetime.fromisoformat does; a time with no zone is UTC.
func When(v any) (time.Time, error) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, &Fail{"unexpected answer: a time is not a string"}
	}
	bad := &Fail{fmt.Sprintf("unexpected answer: %s is not a time", pyjson.Repr(s))}
	m := isoRe.FindStringSubmatch(strings.ReplaceAll(s, "Z", "+00:00"))
	if m == nil {
		return time.Time{}, bad
	}
	atoi := func(x string) int { n, _ := strconv.Atoi(x); return n }
	y, mo, d, h, mi, se := atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), atoi(m[5]), atoi(m[6])
	frac := m[7]
	if len(frac) > 9 {
		frac = frac[:9]
	}
	ns := 0
	if frac != "" {
		ns = atoi(frac + strings.Repeat("0", 9-len(frac)))
		ns = ns / 1000 * 1000 // microseconds, as Python keeps them
	}
	loc := time.UTC
	if m[8] != "" {
		off := atoi(m[9])*3600 + atoi(m[10])*60 + atoi(m[11])
		if atoi(m[9]) > 23 || atoi(m[10]) > 59 {
			return time.Time{}, bad
		}
		if m[8] == "-" {
			off = -off
		}
		loc = time.FixedZone("", off)
	}
	t := time.Date(y, time.Month(mo), d, h, mi, se, ns, loc)
	if y < 1 || t.Month() != time.Month(mo) || t.Day() != d || t.Hour() != h || t.Minute() != mi || t.Second() != se {
		return time.Time{}, bad
	}
	return t, nil
}

// SplitCheck is split-check: the line to print.
func SplitCheck(fx Adapter, parent, cid int64) (string, error) {
	c, err := fx.Comment(parent, cid)
	if _, nf := err.(NotFound); nf {
		return "", refused("comment %d not found on #%d", cid, parent)
	}
	if err != nil {
		return "", err
	}
	if !pyjson.Equal(c.Issue, parent) {
		return "", refused("comment %d not found on #%d", cid, parent)
	}
	if !c.Trusted {
		return "", refused("comment %d is not by a trusted author", cid)
	}
	_, hexd, err := Check(c.Body)
	if err != nil {
		return "", err
	}
	return "sha256=" + hexd + "\n", nil
}

// IssuePart is issue-part: the line to print (NotFound counts as a failure).
func IssuePart(fx Adapter, n int64) (string, error) {
	item, err := fx.Issue(n)
	if _, nf := err.(NotFound); nf {
		return "", &Fail{fmt.Sprintf("#%d not found", n)}
	}
	if err != nil {
		return "", err
	}
	if item.PR {
		return "none\n", nil
	}
	ok, err := fx.BodyTrusted(item)
	if err != nil {
		return "", err
	}
	if !ok {
		return "none\n", nil
	}
	part, ok := PartOf(item.Body)
	if !ok {
		return "none\n", nil
	}
	return fmt.Sprintf("part of #%d piece %d of %d\n", part.Parent, part.Piece, part.Of), nil
}

// IssueSplit creates the sub-topics of a parent from its pinned plan: the lines to print.
func IssueSplit(fx Adapter, parent int64) (string, error) {
	top, err := fx.Issue(parent)
	if _, nf := err.(NotFound); nf {
		return "", refused("#%d not found", parent)
	}
	if err != nil {
		return "", err
	}
	if top.PR {
		return "", refused("#%d is not an issue", parent)
	}
	if !top.Open {
		return "", refused("#%d is not open", parent)
	}
	for _, name := range goLbls {
		if !contains(top.Labels, name) {
			return "", refused("#%d does not carry %s", parent, name)
		}
	}
	for _, name := range notWith {
		if contains(top.Labels, name) {
			return "", refused("#%d carries %s", parent, name)
		}
	}
	bt, err := fx.BodyTrusted(top)
	if err != nil {
		return "", err
	}
	if _, isPart := PartOf(top.Body); bt && isPart {
		return "", refused("#%d is itself a piece of a split topic (no nested split)", parent)
	}

	every, err := fx.Comments(parent)
	if err != nil {
		return "", err
	}
	var comments []Comment
	for _, c := range every {
		if c.Trusted {
			comments = append(comments, c)
		}
	}
	var esc *Comment
	var planID int64
	var pinHash string
	for i := range comments {
		for _, line := range LinesOf(comments[i].Body) {
			if m := pinR.FindStringSubmatch(line); m != nil {
				id, err := strconv.ParseInt(m[1], 10, 64)
				if err != nil {
					continue
				}
				esc, planID, pinHash = &comments[i], id, m[2]
			}
		}
	}
	if esc == nil {
		return "", refused("no trusted comment of #%d holds a factory:split-plan line", parent)
	}
	upd, err := When(esc.UpdatedAt)
	if err != nil {
		return "", err
	}
	escAt, err := When(esc.CreatedAt)
	if err != nil {
		return "", err
	}
	if !upd.Equal(escAt) {
		return "", refused("the escalation holding the pin (comment %s) was edited", pyjson.PyStr(esc.ID))
	}
	var planC *Comment
	for i := range every {
		if pyjson.Equal(every[i].ID, planID) {
			planC = &every[i]
			break
		}
	}
	if planC == nil {
		return "", refused("plan comment not found")
	}
	if !planC.Trusted {
		return "", refused("plan comment not trusted")
	}
	planAt, err := When(planC.CreatedAt)
	if err != nil {
		return "", err
	}
	if planAt.After(escAt) {
		return "", refused("the plan comment was created after the question")
	}
	p, hexd, err := Check(planC.Body)
	if err != nil {
		if _, isRef := err.(*Refused); isRef {
			return "", refused("plan changed since the question")
		}
		return "", err
	}
	if hexd != pinHash {
		return "", refused("plan changed since the question")
	}

	n := len(p.subs)
	since := planC.CreatedAt.(string)
	items, err := fx.IssuesSince(since)
	if err != nil {
		return "", err
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Number < items[j].Number })
	found := map[int]Issue{}
	for _, item := range items {
		if item.PR {
			continue
		}
		at, err := When(item.CreatedAt)
		if err != nil {
			return "", err
		}
		if at.Before(planAt) {
			continue
		}
		part, ok := PartOf(item.Body)
		if !ok || part.Parent != parent || part.Of != n || part.Plan != planID || part.Hash != hexd {
			continue
		}
		bt, err := fx.BodyTrusted(item)
		if err != nil {
			return "", err
		}
		if !bt {
			continue
		}
		k := part.Piece
		if prev, dup := found[k]; dup && prev.Number != item.Number {
			return "", refused("#%d and #%d both hold the marker of piece %d", prev.Number, item.Number, k)
		}
		found[k] = item
	}
	dl := doneLine(planID, hexd)
	done := false
	for _, c := range comments {
		if contains(LinesOf(c.Body), dl) {
			done = true
		}
	}

	nums, states := map[int]int64{}, map[int]bool{}
	type outLine struct {
		k    int
		text string
	}
	var out []outLine
	for k := 1; k <= n; k++ {
		if it, ok := found[k]; ok {
			nums[k], states[k] = it.Number, it.Open
			out = append(out, outLine{k, fmt.Sprintf("#%d %d/%d existing\n", nums[k], k, n)})
		}
	}
	for k := 1; k <= n; k++ {
		if _, ok := found[k]; ok {
			continue
		}
		body := bodyOf(p, k, nums, parent, planID, hexd, fx.PlanURL(parent, planID))
		num, err := fx.CreateIssue(titleOf(p, k, parent), body)
		if err != nil {
			return "", err
		}
		nums[k], states[k] = num, true
		out = append(out, outLine{k, fmt.Sprintf("#%d %d/%d created\n", num, k, n)})
	}
	for k := 1; k <= n; k++ {
		if it, ok := found[k]; ok {
			labelled := false
			for _, x := range it.Labels {
				if strings.HasPrefix(x, "factory:") {
					labelled = true
				}
			}
			if labelled {
				continue
			}
		}
		add := []string{ready}
		for _, a := range p.after(k) {
			if states[a] {
				add = append(add, blocked)
				break
			}
		}
		if err := fx.AddLabels(nums[k], add); err != nil {
			return "", err
		}
	}
	if !done {
		if err := fx.CreateComment(parent, doneOf(p, nums, planID, hexd)); err != nil {
			return "", err
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].k < out[j].k })
	var b strings.Builder
	for _, l := range out {
		b.WriteString(l.text)
	}
	return b.String(), nil
}
