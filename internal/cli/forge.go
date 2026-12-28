// Package cli is the `squad forge` command: it reads the arguments and forge.json, picks the
// adapter and runs the verb, with forge.py's outputs and exit codes.
package cli

import (
	"bytes"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/arbitration"
	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/forge/github"
	"github.com/yoanbernabeu/agentic-squad/internal/forge/gitlab"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/split"
)

// adapter is a Forge that also serves the split verbs.
type adapter interface {
	forge.Forge
	forge.ProtectedForge
	SplitAdapter(e *forge.Env, repo string) split.Adapter
}

// Forge runs `squad forge <verb> -R <repo> [args]`: the exit code. `--help` or `-h`, alone, prints
// the verbs.
func Forge(e *forge.Env, argv []string) int {
	if len(argv) == 1 && (argv[0] == "--help" || argv[0] == "-h") {
		e.Outf("%s", forge.Help())
		return 0
	}
	verb, repo, a, err := forge.Parse(argv)
	if err != nil {
		e.Errf("forge: %s\n%s\n", err, forge.Usage)
		return 2
	}
	nested := strings.Count(repo, "/") > 1
	kind, url, err := e.LoadConfig()
	if err != nil {
		if nested { // not valid on every forge: the arguments are wrong first
			e.Errf("forge: "+forge.RepoMessage+"\n%s\n", pyjson.Repr(repo), forge.Usage)
			return 2
		}
		e.Errf("forge: %s\n", err)
		return 3
	}
	if nested && kind != "gitlab" {
		e.Errf("forge: "+forge.RepoMessage+"\n%s\n", pyjson.Repr(repo), forge.Usage)
		return 2
	}
	var f adapter
	if kind == "gitlab" {
		f = gitlab.New(url)
	} else {
		f = github.New()
	}
	switch verb {
	case "issue-stale", "issue-locked-at":
		if kind != "github" {
			e.Errf("forge: %s: %s\n", verb, github.GitHubOnly)
			return 3
		}
		if verb == "issue-stale" {
			return github.Stale(e, repo, a)
		}
		return github.LockedAt(e, repo, a)
	case "release-queue":
		return releaseQueue(e, repo, a)
	case "issue-waiting":
		return issueWaiting(e, repo, a)
	case "issue-arbitrations":
		return issueArbitrations(e, f, repo, a)
	case "issue-claim":
		return forge.Claim(e, f, repo, a)
	case "issue-take":
		return forge.Take(e, f, repo, a)
	case "issue-taken":
		return forge.Taken(e, f, repo, a)
	case "split-check", "issue-split", "issue-part":
		return splitVerb(e, f, verb, repo, a)
	case "cr-protected":
		return forge.Protected(e, f, repo, a, func() (string, error) { return protectedGo(e, repo, a.S("--issue")) })
	case "cr-declared-checks":
		return forge.DeclaredChecks(e, f, repo, a, func() (string, bool, error) {
			last, err := lastMarks(e, repo, a.S("--issue"), noTestsGo, noTestsOver)
			return last[0], last[1] != "", err
		})
	case "cr-update":
		return forge.Update(e, f, repo, a, func(e *forge.Env) ([]string, error) { return coveredCommits(e, repo, a.S("--issue")) })
	}
	return f.Do(e, verb, repo, a)
}

func num(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }

func splitVerb(e *forge.Env, f adapter, verb, repo string, a forge.Args) int {
	fx := f.SplitAdapter(e, repo)
	var out string
	var err error
	switch verb {
	case "split-check":
		out, err = split.SplitCheck(fx, num(a.S("parent")), num(a.S("comment_id")))
	case "issue-part":
		out, err = split.IssuePart(fx, num(a.S("n")))
	default:
		l := e.OpenLock(verb)
		if l == nil {
			return 1
		}
		l.Hold()
		out, err = split.IssueSplit(fx, num(a.S("parent")))
		l.Close()
	}
	switch x := err.(type) {
	case nil:
	case *split.Refused:
		e.Errf("forge: %s: refused: %s\n", verb, x.Msg)
		return 5
	default:
		// forge.py writes `{e or 'not found'}`: an exception is always true, so a 404 (NotFound,
		// an empty message) gives an empty reason. Kept byte for byte (the contract records it).
		e.Errf("forge: %s: %s\n", verb, err.Error())
		return 1
	}
	e.Outf("%s", out)
	return 0
}

// --- The release queue: release-queue -------------------------------------------------------

var (
	releaseGo = regexp.MustCompile(`^<!-- factory:release-go head=([0-9a-f]{40}) -->$`)
	blobGo    = regexp.MustCompile(`^<!-- factory:protected-go blob=([0-9a-f]{40}) -->$`)
	// The Go of cr-declared-checks, and the topic that went back to tests.
	noTestsGo   = regexp.MustCompile(`^<!-- factory:no-tests-go blob=([0-9a-f]{40}) -->$`)
	noTestsOver = regexp.MustCompile(`^<!-- factory:(no-tests-over) -->$`)
	anyHead     = regexp.MustCompile(`^--- (comment|review|inline) \S+ by @\S+ \(\S+\) at (\S+?)(?:,| on |$)`)
	goTimeRe    = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})(?:\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})$`)
)

// selfRead runs a read verb of this helper (the same forge.json, so the same adapter): its
// stdout, or ok false.
func selfRead(e *forge.Env, argv ...string) (string, bool) {
	var out bytes.Buffer
	child := *e
	child.Stdin = nil
	child.Stdout = &out
	if Forge(&child, argv) != 0 || !utf8.Valid(out.Bytes()) {
		return "", false
	}
	return out.String(), true
}

// goTime is a created_at in UTC, written YYYY-MM-DDTHH:MM:SSZ, fractions dropped.
func goTime(v string) (string, bool) {
	m := goTimeRe.FindStringSubmatch(v)
	if m == nil {
		return "", false
	}
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	loc := time.UTC
	if m[7] != "Z" {
		h, mi := atoi(m[7][1:3]), atoi(m[7][4:6])
		if h > 23 || mi > 59 {
			return "", false
		}
		off := h*3600 + mi*60
		if m[7][0] == '-' {
			off = -off
		}
		loc = time.FixedZone("", off)
	}
	y, mo, d, h, mi, s := atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), atoi(m[5]), atoi(m[6])
	t := time.Date(y, time.Month(mo), d, h, mi, s, 0, loc)
	if y < 1 || int(t.Month()) != mo || t.Day() != d || t.Hour() != h || t.Minute() != mi || t.Second() != s {
		return "", false
	}
	return t.UTC().Format("2006-01-02T15:04:05Z"), true
}

// latestGo is the time and the commit or blob of the latest line that is marker, alone, in the
// trusted issue comments; ok false when a comment's time cannot be read.
func latestGo(out string, marker *regexp.Regexp) (when, id string, found, ok bool) {
	lines := strings.Split(out, "\n")
	current := ""
	have := false
	for i := 0; i < len(lines); {
		if m := anyHead.FindStringSubmatch(lines[i]); m != nil && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "http") {
			have = false
			if m[1] == "comment" {
				t, good := goTime(m[2])
				if !good {
					return "", "", false, false
				}
				current, have = t, true
			}
			i += 2
			continue
		}
		if have {
			if g := marker.FindStringSubmatch(pyjson.Strip(lines[i])); g != nil {
				when, id, found = current, g[1], true
			}
		}
		i++
	}
	return when, id, found, true
}

// protectedGo is the blob of the latest factory:protected-go line of an issue ("": none).
func protectedGo(e *forge.Env, repo, n string) (string, error) {
	last, err := lastMarks(e, repo, n, blobGo)
	return last[0], err
}

// coveredCommits is the commits the owner's release Go covers: the approved one, then the one of the
// latest factory:release-holds line on it, unless it is older than the Go. None without a Go.
func coveredCommits(e *forge.Env, repo, n string) ([]string, error) {
	out, ok := selfRead(e, "comments", "-R", repo, "issue", n)
	var given, held, a, c string
	var found, holds bool
	if ok {
		given, a, found, ok = latestGo(out, releaseGo)
	}
	if ok && found {
		held, c, holds, ok = latestGo(out, regexp.MustCompile(`^<!-- factory:release-holds approved=`+a+` head=([0-9a-f]{40}) -->$`))
	}
	switch {
	case !ok:
		return nil, errors.New("could not read the comments of #" + n)
	case !found:
		return nil, nil
	case holds && held >= given: // both in UTC, in one format
		return []string{a, c}, nil
	}
	return []string{a}, nil
}

// lastMarks is what the latest line of each marker holds in the trusted comments of an issue ("": none).
func lastMarks(e *forge.Env, repo, n string, markers ...*regexp.Regexp) ([]string, error) {
	last := make([]string, len(markers))
	out, ok := selfRead(e, "comments", "-R", repo, "issue", n)
	for i, m := range markers {
		if ok {
			_, last[i], _, ok = latestGo(out, m)
		}
	}
	if !ok {
		return last, errors.New("could not read the comments of #" + n)
	}
	return last, nil
}

// openTopics is the labels of each open issue, and their numbers in increasing order; ok false,
// with verb's message, when the list cannot be read.
func openTopics(e *forge.Env, verb, repo string) (byNum map[int][]string, nums []int, ok bool) {
	raw, ok := selfRead(e, "issue-list", "-R", repo)
	var issues []forge.Issue
	if ok {
		issues, ok = github.TakeIssues([]byte(raw))
	}
	if !ok {
		e.Errf("forge: %s: could not list the open issues\n", verb)
		return nil, nil, false
	}
	byNum = map[int][]string{}
	for _, it := range issues {
		byNum[it.N] = it.Names // dict(): the last one wins
	}
	nums = make([]int, 0, len(byNum))
	for n := range byNum {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	return byNum, nums, true
}

// humanOwned says whether the owner took the topic out of the squad (the label in any case).
func humanOwned(names []string) bool {
	for _, x := range names {
		if forge.Casefold(x) == forge.HumanOwned {
			return true
		}
	}
	return false
}

func releaseQueue(e *forge.Env, repo string, a forge.Args) int {
	verb, steps, without := "release-queue", a.L("--steps"), a.L("--without")
	byNum, nums, ok := openTopics(e, verb, repo)
	if !ok {
		return 1
	}
	type row struct {
		when  string
		n     int
		head  string
		label string
	}
	var rows []row
	for _, n := range nums {
		names := byNum[n]
		if humanOwned(names) || forge.AnyIn(without, names) {
			continue
		}
		label := ""
		for _, x := range steps {
			if forge.Contains(names, x) {
				label = x
				break
			}
		}
		if label == "" {
			continue
		}
		out, ok := selfRead(e, "comments", "-R", repo, "issue", strconv.Itoa(n))
		var when, head string
		var found bool
		if ok {
			when, head, found, ok = latestGo(out, releaseGo)
		}
		if !ok {
			e.Errf("forge: %s: could not read the comments of #%d\n", verb, n)
			return 1
		}
		if found {
			rows = append(rows, row{when, n, head, label})
		}
	}
	if len(rows) == 0 {
		e.Errf("forge: %s: no topic holds a release Go\n", verb)
		return 4
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].when != rows[j].when {
			return rows[i].when < rows[j].when
		}
		return rows[i].n < rows[j].n
	})
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("#" + strconv.Itoa(r.n) + " " + r.when + " " + r.head + " " + r.label + "\n")
	}
	e.Outf("%s", b.String())
	return 0
}

// --- The waiting topics: issue-waiting ------------------------------------------------------

var depLine = regexp.MustCompile(`^#[1-9][0-9]* (open|completed|not-planned|not-found)$`)

// waitingAction is what a waiting topic needs, from what issue-deps printed: "unblock", "ask" or
// "" (nothing); ok false when a line is not one issue-deps prints.
func waitingAction(out string, asked bool) (action string, ok bool) {
	if out == "" {
		return "", true
	}
	open, dropped := false, false
	for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		m := depLine.FindStringSubmatch(l)
		if m == nil {
			return "", false
		}
		switch m[1] {
		case "open":
			open = true
		case "not-planned", "not-found":
			dropped = true
		}
	}
	switch {
	case open, dropped && asked:
		return "", true
	case dropped:
		return "ask", true
	}
	return "unblock", true
}

// issueWaiting prints the blocked topics that need an action, with the rules of the
// waiting-topics scan (the SOULs of release and the gatekeeper). It only reads.
func issueWaiting(e *forge.Env, repo string, a forge.Args) int {
	const verb = "issue-waiting"
	byNum, nums, ok := openTopics(e, verb, repo)
	if !ok {
		return 1
	}
	var b strings.Builder
	failed := false
	for _, n := range nums {
		names := byNum[n]
		if !forge.Contains(names, a.S("--blocked")) || forge.Contains(names, a.S("--lock")) || humanOwned(names) {
			continue
		}
		action := ""
		out, ok := selfRead(e, "issue-deps", "-R", repo, strconv.Itoa(n))
		if ok {
			action, ok = waitingAction(out, forge.Contains(names, a.S("--asked")))
		}
		if !ok {
			e.Errf("forge: %s: could not read the dependencies of #%d\n", verb, n)
			failed = true
			continue
		}
		if action != "" {
			b.WriteString("#" + strconv.Itoa(n) + " " + action + "\n")
		}
	}
	switch {
	case b.Len() > 0:
		e.Outf("%s", b.String())
		return 0
	case failed:
		return 1
	}
	e.Errf("forge: %s: no waiting topic to act on\n", verb)
	return 4
}

// --- The arbitrations of a topic: issue-arbitrations ----------------------------------------

// topicComments is the trusted comments of an issue, oldest first (by creation time, then id).
func topicComments(fx split.Adapter, n int64) ([]arbitration.Comment, error) {
	all, err := fx.Comments(n)
	if err != nil {
		return nil, err
	}
	type dated struct {
		at time.Time
		id int64
		arbitration.Comment
	}
	var kept []dated
	for _, c := range all {
		id, isID := c.ID.(int64)
		created, _ := c.CreatedAt.(string)
		at, err := time.Parse(time.RFC3339, created)
		if !isID || err != nil {
			return nil, errors.New("unexpected answer: a comment has no id or no creation time")
		}
		if c.Trusted {
			kept = append(kept, dated{at, id, arbitration.Comment{URL: fx.PlanURL(n, id), Body: c.Body}})
		}
	}
	sort.Slice(kept, func(i, j int) bool {
		if !kept[i].at.Equal(kept[j].at) {
			return kept[i].at.Before(kept[j].at)
		}
		return kept[i].id < kept[j].id
	})
	var out []arbitration.Comment
	for _, c := range kept {
		out = append(out, c.Comment)
	}
	return out, nil
}

// issueArbitrations prints the topic's arbitrations or, given a dispute, the marker line of its
// request when it may be arbitrated. It only reads.
func issueArbitrations(e *forge.Env, f adapter, repo string, a forge.Args) int {
	const verb = "issue-arbitrations"
	ask := func(reason string) int {
		e.Errf("forge: %s: ask the owner: %s\n", verb, reason)
		return 4
	}
	rule, by, against := a.S("--rule"), a.S("--by"), a.S("--against")
	if rule != "" && !arbitration.CanArbitrate(rule, by, against) {
		return ask("no role can arbitrate between " + by + " and " + against)
	}
	n := num(a.S("n"))
	comments, err := topicComments(f.SplitAdapter(e, repo), n)
	if err != nil {
		e.Errf("forge: %s: could not read the comments of #%d: %s\n", verb, n, orNotFound(err))
		return 1
	}
	if rule != "" {
		criteria, _ := arbitration.Criteria(a.S("--criteria"))
		if reason := arbitration.Refusal(comments, n, criteria); reason != "" {
			return ask(reason)
		}
		e.Outf("%s\n", arbitration.Mark(rule, by, against, criteria))
		return 0
	}
	lines := arbitration.Lines(comments)
	if len(lines) == 0 {
		e.Errf("forge: %s: no arbitration on #%d\n", verb, n)
		return 4
	}
	for _, l := range lines {
		e.Outf("%s\n", l)
	}
	return 0
}

// orNotFound is an adapter's error; a 404 has no message of its own.
func orNotFound(err error) string {
	if _, ok := err.(split.NotFound); ok {
		return "not found"
	}
	return err.Error()
}
