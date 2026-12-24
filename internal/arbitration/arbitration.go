// Package arbitration reads the arbitrations of a topic from its trusted comments, and says
// whether a new one is allowed (the policy's `arbitrate`). A dispute between two of tests, dev and
// review is a request, then the gatekeeper's decision; whatever is doubtful is Unreadable, which
// allows nothing. Pure functions: the comments are read by the verb issue-arbitrations.
package arbitration

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The policy rules that may be arbitrated.
const (
	Disagreement = "disagreement"
	DevAttempts  = "dev-attempts"
)

// The statuses of a line.
const (
	Pending    = "pending"    // a request within the limits, no decision yet
	Refused    = "refused"    // a request beyond them, no decision yet
	Settled    = "settled"    // the arbiter decided
	Owner      = "owner"      // the arbiter passed it to the owner
	Unreadable = "unreadable" // a record that is not valid, or that is not where it should be
)

// maxPerTopic is how many arbitrations a topic may have, whatever their outcome.
const maxPerTopic = 2

// Comment is a trusted comment of the topic.
type Comment struct{ URL, Body string }

// Line is one arbitration. The fields of an Unreadable one are empty, but Shown and the URLs.
type Line struct {
	Status, Rule, By, Against string
	Criteria                  []int
	Next                      string // the label of a Settled one
	Shown                     bool   // a release Go was given since
	Request, Decision         string // the URLs of its comments ("": none)
}

func (l Line) String() string {
	shown := "new"
	if l.Shown {
		shown = "shown"
	}
	f := []string{l.Status, l.Rule, l.By, l.Against, list(l.Criteria), l.Next, shown, l.Request, l.Decision}
	for i, x := range f {
		if x == "" {
			f[i] = "-"
		}
	}
	return strings.Join(f, " ")
}

const marker = "<!-- factory:arbitration"

var (
	markRe    = regexp.MustCompile("(?:^|[^`])" + marker) // not right after a backtick
	askRe     = regexp.MustCompile(`^<!-- factory:arbitration-ask rule=(disagreement|dev-attempts) by=(tests|dev|review) against=(tests|dev|review) criteria=([0-9,]+) -->$`)
	settledRe = regexp.MustCompile(`^<!-- factory:arbitration outcome=settled next=(factory:ready-for-tests|factory:ready-for-dev|factory:in-review) -->$`)
	ownerMark = marker + " outcome=owner -->"
	headingRe = regexp.MustCompile(`^### .*— Arbitration( request)?\s*$`)
	quoteRe   = regexp.MustCompile("^(?: {0,3}>| {4})")
	fenceRe   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	// The texts that stand for a human's Go: never in a record.
	humanRe = regexp.MustCompile(`(?i)human decision:|factory:(?:release-go|release-holds|spec-go)`)
	goRe    = regexp.MustCompile(`^<!-- factory:release-go head=[0-9a-f]{40} -->$`)
	numRe   = regexp.MustCompile(`^[1-9][0-9]{0,2}$`)
)

// Criteria reads a list of criteria: whole numbers from 1 to 999, strictly increasing, separated
// by a comma alone.
func Criteria(s string) ([]int, bool) {
	var out []int
	for _, x := range strings.Split(s, ",") {
		n, _ := strconv.Atoi(x)
		if !numRe.MatchString(x) || len(out) > 0 && n <= out[len(out)-1] {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func list(criteria []int) string {
	var out []string
	for _, c := range criteria {
		out = append(out, strconv.Itoa(c))
	}
	return strings.Join(out, ",")
}

// CanArbitrate says whether the gatekeeper is neutral between two roles under a rule.
func CanArbitrate(rule, by, against string) bool {
	if rule == DevAttempts {
		return by == "dev" && against == "tests"
	}
	party := map[string]bool{"tests": true, "dev": true, "review": true}
	return rule == Disagreement && party[by] && party[against] && by != against
}

// Mark is the marker line of a request.
func Mark(rule, by, against string, criteria []int) string {
	return fmt.Sprintf("%s-ask rule=%s by=%s against=%s criteria=%s -->", marker, rule, by, against, list(criteria))
}

// record is a comment that is part of an arbitration, or looks like it.
type record struct {
	at       int    // its comment
	request  *Line  // a valid request
	decision string // a valid decision: Settled or Owner
	next     string // the label of a Settled one
}

func lines(body string) []string {
	return strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(body), "\n")
}

// fenced is the lines inside a closed code fence. A fence that is never closed hides nothing.
func fenced(ls []string) map[int]bool {
	in := map[int]bool{}
	for i := 0; i < len(ls); i++ {
		open := fenceRe.FindStringSubmatch(ls[i])
		if open == nil || open[1][0] == '`' && strings.Contains(open[2], "`") {
			continue
		}
		for j := i + 1; j < len(ls); j++ {
			if m := fenceRe.FindStringSubmatch(ls[j]); m != nil && strings.HasPrefix(m[1], open[1]) && strings.TrimSpace(m[2]) == "" {
				for k := i + 1; k < j; k++ {
					in[k] = true
				}
				i = j
				break
			}
		}
	}
	return in
}

// read is the record a comment holds, or nil.
func read(at int, body string) *record {
	ls := lines(body)
	hidden := fenced(ls)
	marks, mark, last := 0, 0, 0
	for i, l := range ls {
		if l != "" {
			last = i
		}
		if !hidden[i] && !quoteRe.MatchString(l) && markRe.MatchString(l) {
			marks, mark = marks+1, i
		}
	}
	if marks == 0 && !headingRe.MatchString(ls[0]) {
		return nil
	}
	r := &record{at: at}
	if marks != 1 || mark != last || humanRe.MatchString(body) {
		return r
	}
	if m := settledRe.FindStringSubmatch(ls[mark]); m != nil {
		r.decision, r.next = Settled, m[1]
	} else if ls[mark] == ownerMark {
		r.decision = Owner
	} else if m := askRe.FindStringSubmatch(ls[mark]); m != nil && CanArbitrate(m[1], m[2], m[3]) {
		if c, ok := Criteria(m[4]); ok {
			r.request = &Line{Rule: m[1], By: m[2], Against: m[3], Criteria: c}
		}
	}
	return r
}

// Lines is the topic's arbitrations, oldest first, from its trusted comments, oldest first.
func Lines(comments []Comment) []Line {
	var records []*record
	lastGo := -1
	for i, c := range comments {
		if r := read(i, c.Body); r != nil {
			records = append(records, r)
		}
		for _, l := range lines(c.Body) {
			if goRe.MatchString(l) {
				lastGo = i
			}
		}
	}
	var out []Line
	for i := 0; i < len(records); i++ {
		r := records[i]
		l, last := Line{Status: Unreadable}, r
		if r.request != nil {
			beyond := limit(out, 0, r.request.Criteria) != ""
			switch {
			case i+1 == len(records):
				l = *r.request
				l.Status = Pending
				if beyond {
					l.Status = Refused
				}
			case records[i+1].decision != "":
				i++
				last = records[i]
				if last.decision == Owner || !beyond {
					l = *r.request
					l.Status, l.Next = last.decision, last.next
				}
				l.Decision = comments[last.at].URL
			}
		}
		l.Request, l.Shown = comments[r.at].URL, lastGo > last.at
		out = append(out, l)
	}
	return out
}

// limit is why no arbitration on these criteria may follow these lines of #n, or "".
func limit(before []Line, n int64, criteria []int) string {
	for _, l := range before {
		if l.Status == Unreadable {
			return "an arbitration record cannot be read: " + l.Request
		}
	}
	for _, l := range before {
		if l.Status == Pending || l.Status == Refused {
			return "an arbitration is not finished: " + l.Request
		}
	}
	if len(before) >= maxPerTopic {
		return fmt.Sprintf("%d arbitrations already on #%d: %s, %s", maxPerTopic, n, before[0].Request, before[1].Request)
	}
	for _, c := range criteria {
		for _, l := range before {
			for _, x := range l.Criteria {
				if x == c {
					return fmt.Sprintf("criterion %d was already arbitrated: %s", c, l.Request)
				}
			}
		}
	}
	return ""
}

// Refusal is why the owner must be asked instead of a new arbitration on #n, or "" when it is
// allowed. The pair is checked first, with CanArbitrate.
func Refusal(comments []Comment, n int64, criteria []int) string {
	return limit(Lines(comments), n, criteria)
}
