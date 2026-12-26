package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// issue-taken asked with another list of labels than the one a topic was taken under (#126): what
// the contract table (issue-taken.json, its cases AC1 to AC5) cannot say. Criteria 6 to 8 are in
// internal/render.
//
// Criteria 1 to 5 do not say in which order several records, or several numbers of one record, are
// read, nor whether the reads stop at the first live topic: these tests hold for any order.

const (
	wlLock    = "factory:in-progress"
	wlWithout = "factory:blocked,factory:human-owned,factory:needs-human"
	wlAsked   = "factory:ready-to-release,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:gate"
	wlSorted  = "factory:gate,factory:in-review,factory:ready-for-dev,factory:ready-for-tests,factory:ready-to-release"
	wlRelease = "factory:ready-to-release"
)

// wlIssue is an issue of the fake forge; an unreadable one answers with an error.
type wlIssue struct {
	labels             []string
	closed, unreadable bool
}

// wlLive is an open and locked issue with these labels.
func wlLive(labels ...string) wlIssue { return wlIssue{labels: append(labels, wlLock)} }

// wlHome is a squad's home whose taken.json holds queue ("": no file), last changed long ago, and
// the forge with these issues.
func wlHome(t *testing.T, k forgeKit, queue string, issues map[int]wlIssue) *forgetest.Env {
	t.Helper()
	env := forgetest.NewEnv(t, k.config)
	if queue != "" {
		q := env.Home + "/taken.json"
		must(t, os.WriteFile(q, []byte(queue), 0o600))
		old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		must(t, os.Chtimes(q, old, old))
	}
	for n, is := range issues {
		k.state(env.Fake, n, !is.closed, is.labels...)
		if is.unreadable {
			for key := range env.Fake.Answers {
				if m := wlRead.FindStringSubmatch(key); m != nil && m[1]+m[2] == fmt.Sprint(n) {
					env.Fake.On(key, forgetest.Answer{RC: 1})
				}
			}
		}
	}
	k.edit(env.Fake)
	return env
}

var wlRead = regexp.MustCompile(`^(?:gh issue view (\d+) -R \S+ --json state,labels|glab api --hostname \S+ \S+/issues/(\d+))$`)

// wlReads are the issues read, sorted, each once. Any call that neither reads one issue nor removes
// the lock of one (see forgeKit.edits) fails the test: no other label change, no comment.
func wlReads(t *testing.T, k forgeKit, env *forgetest.Env) string {
	t.Helper()
	seen := map[string]bool{}
	others := 0
	for _, l := range env.Fake.Lines() {
		if m := wlRead.FindStringSubmatch(l); m != nil {
			seen[m[1]+m[2]] = true
		} else {
			others++
		}
	}
	edits := k.edits(env.Fake)
	for _, e := range edits {
		if !strings.HasSuffix(e, " -"+wlLock) {
			t.Errorf("a label change other than releasing the lock: %s", e)
		}
	}
	if others != len(edits) {
		t.Errorf("calls other than an issue read or a lock released: %q", env.Fake.Lines())
	}
	var out []string
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// wlArgs is the command issue-taken; no --without when without is "".
func wlArgs(k forgeKit, any, without, lock string) []string {
	args := []string{"issue-taken", "-R", k.repo, "--any", any}
	if without != "" {
		args = append(args, "--without", without)
	}
	return append(args, "--lock", lock)
}

// wlRun runs issue-taken anew: what an earlier run printed and called is forgotten.
func wlRun(env *forgetest.Env, args []string) int {
	env.Out.Reset()
	env.ErrBuf.Reset()
	env.Fake.Calls = nil
	return run(env, args...)
}

// wlRefused is criterion 2's stderr: asked is the sorted list, keys the records in order.
func wlRefused(k forgeKit, home, asked, without, lock string, keys ...string) string {
	s := fmt.Sprintf("forge: issue-taken: a topic was taken under another list than %q: claim nothing, run issue-taken again with your own input labels only\n", asked)
	if without != "" {
		without = " --without " + without
	}
	for _, key := range keys {
		s += fmt.Sprintf("forge: issue-taken: only if your input labels are %s: %s/bin/squad forge issue-taken -R %s --any %s%s --lock %s\n", key, home, k.repo, key, without, lock)
	}
	return s
}

func wlNothing(asked string) string { return "forge: issue-taken: nothing taken for " + asked + "\n" }

func wlCannot(home, n, key string) string {
	return fmt.Sprintf("forge: issue-taken: cannot read #%s; it stays in %s/taken.json under %q\n", n, home, key)
}

// wlQueue compares taken.json with want: the same numbers in the same order.
func wlQueue(t *testing.T, env *forgetest.Env, want string) {
	t.Helper()
	var got, exp map[string][]int
	must(t, json.Unmarshal([]byte(readFile(t, env.Home+"/taken.json")), &got))
	must(t, json.Unmarshal([]byte(want), &exp))
	if g, w := fmt.Sprint(got), fmt.Sprint(exp); g != w {
		t.Errorf("taken.json holds %s, want %s", g, w)
	}
}

// wlUntouched runs f, which must not write taken.json: same file, same bytes, same time.
func wlUntouched(t *testing.T, env *forgetest.Env, f func()) {
	t.Helper()
	q := env.Home + "/taken.json"
	text := readFile(t, q)
	before, err := os.Stat(q)
	must(t, err)
	f()
	after, err := os.Stat(q)
	must(t, err)
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) || readFile(t, q) != text {
		t.Errorf("taken.json was rewritten: %s", readFile(t, q))
	}
}

// Criterion 1, the case of #122: release asks with the list of release-queue's --steps, then runs
// the command it is given.
func TestIssueTakenRefusesAnotherList(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		t.Run("AC1 — the two lines, then the printed command gives the topic", func(t *testing.T) {
			env := wlHome(t, k, `{"factory:ready-to-release": [122]}`, map[int]wlIssue{122: wlLive(wlRelease)})
			rc := wlRun(env, wlArgs(k, wlAsked, wlWithout, wlLock))
			expect(t, env, rc, 5, "", wlRefused(k, env.Home, wlSorted, wlWithout, wlLock, wlRelease))
			lines := splitLines(env.ErrBuf.String())
			if len(lines) != 2 {
				t.Fatalf("%d lines on stderr, want 2", len(lines))
			}
			at := env.Home + "/bin/squad forge "
			i := strings.Index(lines[1], at)
			if i < 0 {
				t.Fatalf("no command in %q", lines[1])
			}
			rc = wlRun(env, strings.Fields(lines[1][i+len(at):]))
			expect(t, env, rc, 0, "#122 factory:ready-to-release\n", "")
			wlQueue(t, env, `{"factory:ready-to-release": []}`)
			wlReads(t, k, env)
			same(t, k.edits(env.Fake))
		})
	})
}

func TestIssueTakenNamesEveryOtherList(t *testing.T) {
	const three = `{"factory:ready-to-release": [122], "factory:ready-for-tests": [131], "factory:gate": [140]}`
	both(t, func(t *testing.T, k forgeKit) {
		refused := func(t *testing.T, queue string, issues map[int]wlIssue, asked, sorted string, keys ...string) {
			t.Helper()
			env := wlHome(t, k, queue, issues)
			rc := wlRun(env, wlArgs(k, asked, wlWithout, wlLock))
			expect(t, env, rc, 5, "", wlRefused(k, env.Home, sorted, wlWithout, wlLock, keys...))
			text := strings.ReplaceAll(env.ErrBuf.String(), env.Home, "")
			for n, is := range issues {
				if !is.closed && strings.Contains(text, fmt.Sprint(n)) {
					t.Errorf("stderr gives the live topic %d", n)
				}
			}
			wlReads(t, k, env)
			same(t, k.edits(env.Fake))
		}
		t.Run("AC2 — a line per record with a live topic, in the order of their keys", func(t *testing.T) {
			refused(t, three, map[int]wlIssue{122: wlLive(wlRelease), 131: wlLive("factory:ready-for-tests"), 140: wlLive("factory:gate")},
				wlAsked, wlSorted, "factory:gate", "factory:ready-for-tests", "factory:ready-to-release")
		})
		t.Run("AC2 — only the one of factory:ready-for-tests is live", func(t *testing.T) {
			refused(t, three, map[int]wlIssue{122: {labels: []string{wlRelease}}, 131: wlLive("factory:ready-for-tests"), 140: {labels: []string{"factory:gate", wlLock}, closed: true}},
				wlAsked, wlSorted, "factory:ready-for-tests")
		})
		t.Run("AC2 — byte order, whatever the order of the file", func(t *testing.T) {
			refused(t, `{"b": [911], "a-b": [912], "a,z": [913], "é": [914], "Z": [915], "a": [916]}`,
				map[int]wlIssue{911: wlLive("b"), 912: wlLive("a-b"), 913: wlLive("z"), 914: wlLive("é"), 915: wlLive("Z"), 916: wlLive("a")},
				"b,é,a,a-b,Z", "Z,a,a-b,b,é", "Z", "a", "a,z", "a-b", "b", "é")
		})
		for name, queue := range map[string]string{
			"live ones only":          `{"factory:ready-to-release": [122, 133, 144]}`,
			"the live ones last":      `{"factory:ready-to-release": [155, 122, 133]}`,
			"the live ones first":     `{"factory:ready-to-release": [122, 133, 155]}`,
			"a live one in the midst": `{"factory:ready-to-release": [155, 122, 166]}`,
		} {
			t.Run("AC2 — one line for a record of several topics, "+name, func(t *testing.T) {
				issues := map[int]wlIssue{155: {labels: []string{wlRelease, wlLock}, closed: true}, 166: {labels: []string{wlRelease}}}
				for _, n := range []int{122, 133, 144} {
					issues[n] = wlLive(wlRelease)
				}
				refused(t, queue, issues, wlAsked, wlSorted, wlRelease)
			})
		}
		// The topic is locked and in the wrong hands: the right list releases its lock, as today.
		for _, label := range []string{"factory:needs-human", "factory:human-owned"} {
			t.Run("AC2 — a topic with "+label+" is live, and the rerun releases its lock", func(t *testing.T) {
				env := wlHome(t, k, `{"factory:ready-to-release": [122]}`, map[int]wlIssue{122: wlLive(wlRelease, label)})
				rc := wlRun(env, wlArgs(k, wlAsked, wlWithout, wlLock))
				expect(t, env, rc, 5, "", wlRefused(k, env.Home, wlSorted, wlWithout, wlLock, wlRelease))
				same(t, k.edits(env.Fake))
				rc = wlRun(env, wlArgs(k, wlRelease, wlWithout, wlLock))
				expect(t, env, rc, 4, "", wlNothing(wlRelease))
				same(t, k.edits(env.Fake), "122 -"+wlLock)
				wlQueue(t, env, `{"factory:ready-to-release": []}`)
			})
		}
	})
}

func TestIssueTakenOnlyReadsAnotherList(t *testing.T) {
	// The other record is not sorted, and its spacing is not issue-take's: a rewrite would show.
	const other = `"factory:ready-to-release":[129,  123,125]`
	live := func() map[int]wlIssue {
		return map[int]wlIssue{129: wlLive(wlRelease), 123: wlLive(wlRelease), 125: wlLive(wlRelease)}
	}
	with := func(issues map[int]wlIssue, n int, is wlIssue) map[int]wlIssue { issues[n] = is; return issues }
	closed := wlIssue{labels: []string{wlRelease, wlLock}, closed: true}
	both(t, func(t *testing.T, k forgeKit) {
		for _, c := range []struct {
			name, queue string
			issues      map[int]wlIssue
			rc          int
		}{
			{"exit 5, no own record", `{` + other + `}`, live(), 5},
			{"exit 5, an empty own record", `{"` + wlSorted + `":[], ` + other + `}`, live(), 5},
			{"exit 4, nothing live", `{` + other + `}`, map[int]wlIssue{129: closed, 123: {labels: []string{wlRelease}}, 125: wlLive("factory:gate")}, 4},
			{"exit 1, one unreadable", `{` + other + `}`, map[int]wlIssue{129: closed, 123: {unreadable: true}, 125: closed}, 1},
			{"exit 1, the own one unreadable", `{"` + wlSorted + `":[7], ` + other + `}`, with(live(), 7, wlIssue{unreadable: true}), 1},
		} {
			t.Run("AC3 — taken.json is not rewritten: "+c.name, func(t *testing.T) {
				env := wlHome(t, k, c.queue, c.issues)
				wlUntouched(t, env, func() {
					if rc := wlRun(env, wlArgs(k, wlAsked, wlWithout, wlLock)); rc != c.rc {
						t.Errorf("exit %d, want %d: %s", rc, c.rc, env.ErrBuf.String())
					}
				})
				wlReads(t, k, env)
				same(t, k.edits(env.Fake))
			})
		}
		for _, c := range []struct {
			name  string
			own   wlIssue
			rc    int
			edits []string
		}{
			{"exit 0, the own topic given", wlLive("factory:gate"), 0, nil},
			{"exit 5, an own leftover", wlIssue{labels: []string{"factory:gate"}}, 5, nil},
			{"exit 5, an own topic released", wlLive("factory:gate", "factory:blocked"), 5, []string{"7 -" + wlLock}},
		} {
			t.Run("AC3 — the right bot still gets its topic: "+c.name, func(t *testing.T) {
				env := wlHome(t, k, `{"`+wlSorted+`":[7], `+other+`}`, with(live(), 7, c.own))
				if rc := wlRun(env, wlArgs(k, wlAsked, wlWithout, wlLock)); rc != c.rc {
					t.Errorf("exit %d, want %d: %s", rc, c.rc, env.ErrBuf.String())
				}
				wlQueue(t, env, `{"`+wlSorted+`": [], "factory:ready-to-release": [129, 123, 125]}`)
				wlReads(t, k, env)
				same(t, k.edits(env.Fake), c.edits...)
				expect(t, env, wlRun(env, wlArgs(k, wlRelease, wlWithout, wlLock)), 0, "#125 factory:ready-to-release\n", "")
			})
		}
	})
}

func TestIssueTakenLooksAtItsOwnListFirst(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		t.Run("AC4 — the own topic is given once, with no other issue read", func(t *testing.T) {
			env := wlHome(t, k, `{"factory:ready-to-release": [122], "`+wlSorted+`": [3, 7], "factory:gate": [140]}`,
				map[int]wlIssue{3: {labels: []string{"factory:gate"}}, 7: wlLive("factory:in-review"), 122: wlLive(wlRelease), 140: wlLive("factory:gate")})
			args := wlArgs(k, wlAsked, wlWithout, wlLock)
			expect(t, env, wlRun(env, args), 0, "#7 factory:in-review\n", "")
			if got := wlReads(t, k, env); got != "7" {
				t.Errorf("issues read: %s, want 7 only", got)
			}
			same(t, k.edits(env.Fake))
			wlQueue(t, env, `{"factory:ready-to-release": [122], "`+wlSorted+`": [3], "factory:gate": [140]}`)
			// The same command again: #7 is no longer recorded, and the others are of other lists.
			expect(t, env, wlRun(env, args), 5, "", wlRefused(k, env.Home, wlSorted, wlWithout, wlLock, "factory:gate", wlRelease))
			wlQueue(t, env, `{"factory:ready-to-release": [122], "`+wlSorted+`": [], "factory:gate": [140]}`)
		})
	})
}

func TestIssueTakenAnswersTheRestAsToday(t *testing.T) {
	const own = `"` + wlSorted + `"`
	both(t, func(t *testing.T, k forgeKit) {
		for _, c := range []struct {
			name, queue        string
			issues             map[int]wlIssue
			any, without, lock string // "": wlAsked, wlWithout, wlLock; "-" for no --without
			rc                 int
			out                string
			err                func(home string) string
			after              string // the queue after the run, "" when it stays
			edits              []string
			reads              string // "*": any
		}{
			{name: "no taken.json", rc: 4, reads: ""},
			{name: "no own record and no overlapping one", queue: `{"factory:intake": [5]}`, issues: map[int]wlIssue{5: wlLive("factory:intake")}, rc: 4},
			{name: "own leftovers of the three kinds, nothing live elsewhere", queue: `{` + own + `: [1, 2, 3], "factory:gate": [140]}`,
				issues: map[int]wlIssue{1: {labels: []string{"factory:gate", wlLock}, closed: true}, 2: {labels: []string{"factory:gate"}}, 3: wlLive("factory:intake"), 140: {labels: []string{"factory:gate"}}},
				rc:     4, after: `{` + own + `: [], "factory:gate": [140]}`, reads: "1 140 2 3"},
			{name: "own leftovers of the three kinds, one live elsewhere", queue: `{` + own + `: [1, 2, 3], "factory:gate": [140]}`,
				issues: map[int]wlIssue{1: {labels: []string{"factory:gate", wlLock}, closed: true}, 2: {labels: []string{"factory:gate"}}, 3: wlLive("factory:intake"), 140: wlLive("factory:gate")},
				rc:     5, err: func(h string) string { return wlRefused(k, h, wlSorted, wlWithout, wlLock, "factory:gate") },
				after: `{` + own + `: [], "factory:gate": [140]}`, reads: "1 140 2 3"},
			{name: "own topics blocked and human-owned, one live elsewhere", queue: `{` + own + `: [1, 2], "factory:gate": [140]}`,
				issues: map[int]wlIssue{1: wlLive("factory:gate", "factory:human-owned"), 2: wlLive("factory:gate", "factory:blocked"), 140: wlLive("factory:gate")},
				rc:     5, err: func(h string) string { return wlRefused(k, h, wlSorted, wlWithout, wlLock, "factory:gate") },
				after: `{` + own + `: [], "factory:gate": [140]}`, edits: []string{"2 -" + wlLock, "1 -" + wlLock}, reads: "1 140 2"},
			{name: "elsewhere closed, no longer locked, with no label of their list", queue: `{"factory:gate": [140, 141], "factory:in-review": [142], "factory:ready-for-dev": [143]}`,
				issues: map[int]wlIssue{140: {labels: []string{"factory:gate", wlLock}, closed: true}, 141: {labels: []string{"factory:gate"}}, 142: wlLive("factory:gate"), 143: wlLive()},
				rc:     4, reads: "140 141 142 143"},
			{name: "records that share no label, but a part of a name or its case", queue: `{"factory:gate-two": [1], "Factory:Gate,gate": [2], "factory": [3]}`,
				issues: map[int]wlIssue{1: wlLive("factory:gate-two", "factory:gate"), 2: wlLive("gate", "factory:gate"), 3: wlLive("factory", "factory:gate")}, rc: 4},
			{name: "the asked list in another order: the first asked label it carries", queue: `{"a,b,c": [7], "a": [9]}`,
				issues: map[int]wlIssue{7: wlLive("a", "b"), 9: wlLive("a")}, any: "c,b,a", rc: 0, out: "#7 b\n", after: `{"a,b,c": [], "a": [9]}`, reads: "7"},
			{name: "a label asked twice", queue: `{"a": [122]}`, issues: map[int]wlIssue{122: wlLive("a")}, any: "a,a", rc: 5,
				err: func(h string) string { return wlRefused(k, h, "a,a", wlWithout, wlLock, "a") }, reads: "122"},
			{name: "another --lock", queue: `{` + own + `: [7], "factory:gate": [140]}`, issues: map[int]wlIssue{7: wlLive("factory:gate"), 140: wlLive("factory:gate")},
				lock: "factory:other", rc: 4, after: `{` + own + `: [], "factory:gate": [140]}`, reads: "140 7"},
			{name: "the --lock both carry, and not the usual one", queue: `{"factory:gate": [140]}`, issues: map[int]wlIssue{140: {labels: []string{"factory:gate", "factory:other"}}},
				lock: "factory:other", rc: 5, err: func(h string) string { return wlRefused(k, h, wlSorted, wlWithout, "factory:other", "factory:gate") }, reads: "140"},
			{name: "no --without: the own topic is given", queue: `{` + own + `: [7], "factory:gate": [140]}`, issues: map[int]wlIssue{7: wlLive("factory:gate", "factory:blocked"), 140: wlLive("factory:gate")},
				without: "-", rc: 0, out: "#7 factory:gate\n", after: `{` + own + `: [], "factory:gate": [140]}`, reads: "7"},
			{name: "another --without: the own topic is released, the other stays live", queue: `{` + own + `: [7], "factory:gate": [140]}`, issues: map[int]wlIssue{7: wlLive("factory:gate", "odd"), 140: wlLive("factory:gate", "odd")},
				without: "odd,even", rc: 5, err: func(h string) string { return wlRefused(k, h, wlSorted, "odd,even", wlLock, "factory:gate") },
				after: `{` + own + `: [], "factory:gate": [140]}`, edits: []string{"7 -" + wlLock}, reads: "140 7"},
			{name: "an own topic unreadable and none given, one live elsewhere", queue: `{` + own + `: [7], "factory:gate": [140]}`, issues: map[int]wlIssue{7: {unreadable: true}, 140: wlLive("factory:gate")},
				rc: 1, err: func(h string) string { return wlCannot(h, "7", wlSorted) }, reads: "*"},
			{name: "an own topic unreadable and another given", queue: `{` + own + `: [3, 7], "factory:gate": [140]}`, issues: map[int]wlIssue{3: wlLive("factory:gate"), 7: {unreadable: true}, 140: wlLive("factory:gate")},
				rc: 0, out: "#3 factory:gate\n", err: func(h string) string { return wlCannot(h, "7", wlSorted) }, after: `{` + own + `: [7], "factory:gate": [140]}`, reads: "3 7"},
			{name: "a topic unreadable elsewhere, none live", queue: `{"factory:gate": [140], "factory:in-review": [141]}`, issues: map[int]wlIssue{140: {unreadable: true}, 141: {labels: []string{"factory:in-review"}}},
				rc: 1, err: func(h string) string { return wlCannot(h, "140", "factory:gate") }, reads: "140 141"},
			{name: "a topic unreadable elsewhere, one live in another record", queue: `{"factory:gate": [140], "factory:in-review": [141]}`, issues: map[int]wlIssue{140: {unreadable: true}, 141: wlLive("factory:in-review")},
				rc: 5, err: func(h string) string {
					return wlCannot(h, "140", "factory:gate") + wlRefused(k, h, wlSorted, wlWithout, wlLock, "factory:in-review")
				}, reads: "140 141"},
			{name: "a topic unreadable elsewhere, one live in an earlier record", queue: `{"factory:gate": [140], "factory:in-review": [141]}`, issues: map[int]wlIssue{140: wlLive("factory:gate"), 141: {unreadable: true}},
				rc: 5, err: func(h string) string {
					return wlCannot(h, "141", "factory:in-review") + wlRefused(k, h, wlSorted, wlWithout, wlLock, "factory:gate")
				}, reads: "140 141"},
		} {
			t.Run("AC5 — "+c.name, func(t *testing.T) {
				env := wlHome(t, k, c.queue, c.issues)
				asked, without, lock := c.any, c.without, c.lock
				if asked == "" {
					asked = wlAsked
				}
				if without == "" {
					without = wlWithout
				}
				if lock == "" {
					lock = wlLock
				}
				want := ""
				if c.err != nil {
					want = c.err(env.Home)
				} else if c.rc == 4 {
					want = wlNothing(wlSorted)
				}
				runs := func() {
					expect(t, env, wlRun(env, wlArgs(k, asked, strings.TrimPrefix(without, "-"), lock)), c.rc, c.out, want)
				}
				switch {
				case c.queue == "":
					runs()
				case c.after == "":
					wlUntouched(t, env, runs)
				default:
					runs()
					wlQueue(t, env, c.after)
				}
				if got := wlReads(t, k, env); c.reads != "*" && got != c.reads {
					t.Errorf("issues read: %q, want %q", got, c.reads)
				}
				same(t, k.edits(env.Fake), c.edits...)
			})
		}

		// In one record the unreadable topic may be read before the live one or not at all.
		for _, queue := range []string{`{"factory:gate": [140, 141]}`, `{"factory:gate": [141, 140]}`} {
			t.Run("AC5 — a topic unreadable elsewhere, one live in the same record "+queue, func(t *testing.T) {
				env := wlHome(t, k, queue, map[int]wlIssue{140: {unreadable: true}, 141: wlLive("factory:gate")})
				rc := wlRun(env, wlArgs(k, wlAsked, wlWithout, wlLock))
				got := strings.TrimPrefix(env.ErrBuf.String(), wlCannot(env.Home, "140", "factory:gate"))
				if want := wlRefused(k, env.Home, wlSorted, wlWithout, wlLock, "factory:gate"); rc != 5 || env.Out.String() != "" || got != want {
					t.Errorf("exit %d, stdout %q, stderr %q, want 5, nothing and %q", rc, env.Out.String(), env.ErrBuf.String(), want)
				}
			})
		}

		for _, text := range []string{"", "not json", "[122]", `{"factory:gate": 140}`, `{"factory:gate": ["140"]}`, `{"factory:gate": [140.5]}`, `{"factory:gate": [true]}`, `{` + own + `: [7], "factory:intake": [null]}`} {
			t.Run("AC5 — not a valid queue: "+text, func(t *testing.T) {
				env := wlHome(t, k, `{}`, map[int]wlIssue{7: wlLive("factory:gate"), 140: wlLive("factory:gate")})
				must(t, os.WriteFile(env.Home+"/taken.json", []byte(text), 0o600))
				wlUntouched(t, env, func() {
					expect(t, env, wlRun(env, wlArgs(k, wlAsked, wlWithout, wlLock)), 3, "", "forge: "+env.Home+"/taken.json is not a valid queue\n")
				})
				same(t, env.Fake.Lines())
			})
		}

		t.Run("AC5 — another squad's taken.json is never read", func(t *testing.T) {
			env := wlHome(t, k, `{}`, map[int]wlIssue{122: wlLive(wlRelease)})
			parent := t.TempDir()
			t.Setenv("HOME", parent)
			for _, name := range []string{".squad", ".squad-shop"} {
				home := filepath.Join(parent, name)
				must(t, os.Mkdir(home, 0o755))
				mustWrite(t, home+"/forge.json", k.config+"\n", 0o644)
				mustWrite(t, home+"/taken.json", `{"factory:ready-to-release": [122]}`, 0o600)
			}
			env.Home = filepath.Join(parent, ".squad-mine")
			must(t, os.Mkdir(env.Home, 0o755))
			mustWrite(t, env.Home+"/forge.json", k.config+"\n", 0o644)
			mustWrite(t, env.Home+"/taken.json", `{"factory:intake": [122]}`, 0o600)
			expect(t, env, wlRun(env, wlArgs(k, wlAsked, wlWithout, wlLock)), 4, "", wlNothing(wlSorted))
			same(t, env.Fake.Lines())
		})
	})
}
