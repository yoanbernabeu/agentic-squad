package github

import (
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

// GitHubOnly is the config error of the stale-lock verbs on GitLab.
const GitHubOnly = "GitLab is not supported, the check runs on GitHub only"

const stamp = "2006-01-02T15:04:05Z"

var (
	commentHead = regexp.MustCompile(`^--- comment \S+ by @\S+ \((?:OWNER|MEMBER|COLLABORATOR)\) at \S+(?:, edited \S+)?$`)
	strptime    = regexp.MustCompile(`^([0-9]{4})-([0-9]{1,2})-([0-9]{1,2})T([0-9]{1,2}):([0-9]{1,2}):([0-9]{1,2})Z$`)
	nextRe      = regexp.MustCompile(`^<!-- factory:next=(\S+) -->$`)
)

// parseStamp is datetime.strptime(value, "%Y-%m-%dT%H:%M:%SZ") in UTC.
func parseStamp(s string) (time.Time, bool) {
	m := strptime.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	v := make([]int, 6)
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	t := time.Date(v[0], time.Month(v[1]), v[2], v[3], v[4], v[5], 0, time.UTC)
	if v[0] < 1 || t.Year() != v[0] || int(t.Month()) != v[1] || t.Day() != v[2] || t.Hour() != v[3] ||
		t.Minute() != v[4] || t.Second() != v[5] {
		return time.Time{}, false // out of range: strptime refuses it
	}
	return t, true
}

// lockSetAt is the created_at of the latest `labeled` event of the lock, or nil.
func lockSetAt(events []*pyjson.Object, lock string) (*time.Time, bool) {
	var latest *time.Time
	for _, ev := range events {
		label, isObj := ev.Get("label").(*pyjson.Object)
		if !pyjson.Equal(ev.Get("event"), "labeled") || !isObj || !pyjson.Equal(label.Get("name"), lock) {
			continue
		}
		t, ok := parseStamp(pyjson.PyStr(ev.Get("created_at")))
		if !ok {
			return nil, false
		}
		if latest == nil || !t.Before(*latest) {
			latest = &t
		}
	}
	return latest, true
}

func stderrOf(e *forge.Env, quiet bool) io.Writer {
	if quiet {
		return nil
	}
	return e.Stderr
}

// readLockTime reads the time the lock was set from the issue's events: ok false on a failure.
func readLockTime(e *forge.Env, repo string, n int, lock string, quiet bool) (*time.Time, bool) {
	argv := []string{"gh", "api", "--paginate", "repos/" + repo + "/issues/" + itoa(n) + "/events"}
	out, rc, err := e.Output(argv, e.Stdin, stderrOf(e, quiet))
	if err != nil || rc != 0 || !utf8.Valid(out) {
		return nil, false
	}
	events, perr := pyjson.Pages(string(out))
	if perr != nil {
		return nil, false
	}
	return lockSetAt(events, lock)
}

// listLocked is the ascending numbers of the open issues carrying the lock, with their labels.
func listLocked(e *forge.Env, repo, lock string, quiet bool) ([]forge.Issue, bool) {
	out, rc, err := e.Output(takeList(repo, lock), e.Stdin, stderrOf(e, quiet))
	if err != nil || rc != 0 {
		return nil, false
	}
	issues, ok := TakeIssues(out)
	if !ok {
		return nil, false
	}
	seen := map[int][]string{}
	for _, it := range issues {
		if _, dup := seen[it.N]; forge.Contains(it.Names, lock) && !dup {
			seen[it.N] = it.Names
		}
	}
	nums := make([]int, 0, len(seen))
	for k := range seen {
		nums = append(nums, k)
	}
	sort.Ints(nums)
	res := make([]forge.Issue, len(nums))
	for i, k := range nums {
		res[i] = forge.Issue{N: k, Names: seen[k]}
	}
	return res, true
}

// trustedBodies are the bodies of the issue's trusted comments, oldest first (each a list of
// lines), read from the comments verb's output.
func trustedBodies(e *forge.Env, repo string, n int) ([][]string, bool) {
	out, ok := CommentsText(e, repo, "issue", itoa(n))
	if !ok {
		return nil, false
	}
	lines := strings.Split(out, "\n")
	var bodies [][]string
	cur := -1
	for i := 0; i < len(lines); {
		if commentHead.MatchString(lines[i]) && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "http") {
			bodies = append(bodies, []string{})
			cur = len(bodies) - 1
			i += 2
			continue
		}
		if cur >= 0 {
			bodies[cur] = append(bodies[cur], lines[i])
		}
		i++
	}
	return bodies, true
}

func markerLine(body []string, name, value string) bool {
	want := "<!-- factory:" + name + "=" + value + " -->"
	for _, line := range body {
		if pyjson.Strip(line) == want {
			return true
		}
	}
	return false
}

func nextLabel(body []string) string {
	for _, line := range body {
		if m := nextRe.FindStringSubmatch(pyjson.Strip(line)); m != nil {
			return m[1]
		}
	}
	return "-"
}

// staleAction is the action and label for a stale lock, or ok false when there is nothing to do.
func staleAction(a forge.Args, names []string, bodies [][]string, set string) (string, string, bool) {
	asked, gō, noGo := forge.Contains(names, a.S("--asked")), forge.Contains(names, a.S("--go")), forge.Contains(names, a.S("--no-go"))
	for _, b := range bodies {
		if markerLine(b, "stale-relay", set) {
			return "", "", false
		}
	}
	var marked [][]string
	for _, b := range bodies {
		if markerLine(b, "stale-lock", set) {
			marked = append(marked, b)
		}
	}
	if len(marked) > 0 {
		label := nextLabel(marked[len(marked)-1])
		if asked && noGo {
			return "no-go", label, true
		}
		if asked && gō {
			return "go", label, true
		}
		decided := false
		for _, b := range bodies {
			if markerLine(b, "stale-decided", set) {
				decided = true
			}
		}
		if !asked && !gō && !noGo && !decided {
			return "ask", label, true
		}
		return "", "", false
	}
	first := "-"
	for _, x := range a.L("--inputs") {
		if forge.Contains(names, x) {
			first = x
			break
		}
	}
	if asked {
		return "escalate-relay", first, true
	}
	return "escalate", first, true
}

func humanOwned(names []string) bool {
	for _, x := range names {
		if forge.Casefold(x) == forge.HumanOwned {
			return true
		}
	}
	return false
}

// Stale is issue-stale: 0 at least one line printed, 4 nothing to do or off, 1 a forge failure.
func Stale(e *forge.Env, repo string, a forge.Args) int {
	verb, lock, limit := "issue-stale", a.S("--lock"), a["--hours"].(int)
	if limit == 0 {
		e.Errf("forge: %s: the check is off (--hours 0)\n", verb)
		return 4
	}
	issues, ok := listLocked(e, repo, lock, false)
	if !ok {
		e.Errf("forge: %s: could not list the issues with %s\n", verb, lock)
		return 1
	}
	now := e.Now().UTC()
	printed, failed := 0, 0
	for _, it := range issues {
		if humanOwned(it.Names) {
			continue
		}
		when, ok := readLockTime(e, repo, it.N, lock, false)
		if !ok {
			e.Errf("forge: %s: could not read #%d\n", verb, it.N)
			failed++
			continue
		}
		set, age := "unknown", "-"
		if when != nil {
			seconds := now.Sub(*when).Seconds()
			if seconds < float64(limit)*3600 {
				continue
			}
			set = when.Format(stamp)
			age = strconv.FormatInt(int64(seconds/60), 10)
		}
		bodies, ok := trustedBodies(e, repo, it.N)
		if !ok {
			e.Errf("forge: %s: could not read #%d\n", verb, it.N)
			failed++
			continue
		}
		if action, label, ok := staleAction(a, it.Names, bodies, set); ok {
			e.Outf("#%d %s %s %s %s\n", it.N, action, set, age, label)
			printed++
		}
	}
	if printed > 0 {
		return 0
	}
	if failed > 0 {
		return 1
	}
	e.Errf("forge: %s: no stale lock to act on\n", verb)
	return 4
}

// LockedAt is issue-locked-at: 0 the set time printed, 4 the issue does not carry the lock, 1 a
// forge failure.
func LockedAt(e *forge.Env, repo string, a forge.Args) int {
	verb, lock, n := "issue-locked-at", a.S("--lock"), a.N()
	issues, ok := listLocked(e, repo, lock, true)
	if !ok {
		e.Errf("forge: %s: could not read #%d\n", verb, n)
		return 1
	}
	carries := false
	for _, it := range issues {
		if it.N == n {
			carries = true
		}
	}
	if !carries {
		e.Errf("forge: %s: #%d does not carry %s\n", verb, n, lock)
		return 4
	}
	when, ok := readLockTime(e, repo, n, lock, true)
	if !ok {
		e.Errf("forge: %s: could not read #%d\n", verb, n)
		return 1
	}
	if when == nil {
		e.Outf("unknown\n")
	} else {
		e.Outf("%s\n", when.Format(stamp))
	}
	return 0
}
