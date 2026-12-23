package forgetest

import (
	"fmt"
	"strings"
)

// The protocol's lock verbs: issue-claim, issue-take, issue-taken (claim.lock and taken.json),
// issue-stale and issue-locked-at.

const (
	ready = "factory:ready-for-dev"
	lock  = "factory:in-progress"
	ho    = "factory:human-owned"
	nh    = "factory:needs-human"
	blk   = "factory:blocked"
)

// kit answers one forge's lock reads and writes.
type kit struct {
	forge, repo string
	state       func(n int, open bool, labels ...string) KeyAnswer
	stateFails  func(n int, a Answer) KeyAnswer
	list        func(label string, issues ...string) KeyAnswer
	item        func(n int, labels ...string) string
	edit        func(n int) KeyAnswer
}

var kits = []kit{
	{
		forge: "github", repo: ghR,
		state: func(n int, open bool, labels ...string) KeyAnswer {
			st := "CLOSED"
			if open {
				st = "OPEN"
			}
			return on(fmt.Sprintf("gh issue view %d -R o/r --json state,labels", n), ok(fmt.Sprintf(`{"state": %q, "labels": %s}`, st, ghLabels(labels...))))
		},
		stateFails: func(n int, a Answer) KeyAnswer {
			return on(fmt.Sprintf("gh issue view %d -R o/r --json state,labels", n), a)
		},
		list: func(label string, issues ...string) KeyAnswer {
			return on("gh issue list -R o/r --state open --label "+label+" --limit 1000 --json number,labels", ok(page(issues...)))
		},
		item: func(n int, labels ...string) string {
			return fmt.Sprintf(`{"number": %d, "labels": %s}`, n, ghLabels(labels...))
		},
		edit: func(n int) KeyAnswer { return on(fmt.Sprintf("gh issue edit %d -R o/r", n), ok("")) },
	},
	{
		forge: "gitlab", repo: glR,
		state: func(n int, open bool, labels ...string) KeyAnswer {
			st := "closed"
			if open {
				st = "opened"
			}
			return on(glGet(fmt.Sprintf("/issues/%d", n), ""), ok(glIssue(n, st, "", labels...)))
		},
		stateFails: func(n int, a Answer) KeyAnswer { return on(glGet(fmt.Sprintf("/issues/%d", n), ""), a) },
		list: func(label string, issues ...string) KeyAnswer {
			return on(glPage("/issues", "state=opened&labels="+label, 1), ok(glList(issues...)))
		},
		item: func(n int, labels ...string) string {
			return fmt.Sprintf(`{"iid": %d, "labels": %s}`, n, labelsJSON(labels...))
		},
		edit: func(n int) KeyAnswer {
			return on(glWrite("PUT", fmt.Sprintf("/issues/%d", n)), ok(fmt.Sprintf(`{"iid": %d, "web_url": "https://x/%d"}`, n, n)))
		},
	},
}

func lockSpecs() []Spec {
	var out []Spec
	for _, k := range kits {
		claim := func(name string, derive bool, with []string, answers ...KeyAnswer) Spec {
			return spec("issue-claim", name, k.forge, append(a("issue-claim", "-R", k.repo, "7"), with...), derive, answers...)
		}
		std := a("--with", ready, "--without", blk, "--lock", lock)
		out = append(out,
			claim("happy: a free issue is locked", true, std, k.state(7, true, ready), k.edit(7)),
			claim("closed", false, std, k.state(7, false, ready), k.edit(7)),
			claim("missing the --with label", false, std, k.state(7, true, "other"), k.edit(7)),
			claim("locked", false, std, k.state(7, true, ready, lock), k.edit(7)),
			claim("a --without label", false, std, k.state(7, true, ready, blk), k.edit(7)),
			claim("human-owned, whatever --without says", false, a("--with", ready, "--lock", lock), k.state(7, true, ready, ho), k.edit(7)),
			claim("Factory:Human-Owned (another case) does not count: claimed", false, a("--with", ready, "--lock", lock), k.state(7, true, ready, "Factory:Human-Owned"), k.edit(7)),
			claim("human-owned and closed: closed first", false, std, k.state(7, false, ready, ho), k.edit(7)),
			claim("needs-human through --without", false, a("--with", ready, "--without", blk+","+ho+","+nh, "--lock", lock), k.state(7, true, ready, nh), k.edit(7)),
			claim("--any: none of them", false, a("--with", nh, "--any", "human:go,human:no-go", "--lock", lock), k.state(7, true, nh), k.edit(7)),
			claim("--any: one of them", false, a("--with", nh, "--any", "human:go,human:no-go", "--lock", lock), k.state(7, true, nh, "human:no-go"), k.edit(7)),
			claim("support: already triaged", false, a("--with", "support", "--without", "support:triaged", "--lock", lock), k.state(7, true, "support", "support:triaged"), k.edit(7)),
			claim("the read exits 4: exit 1, never 4", false, std, k.stateFails(7, Answer{Err: "auth\n", RC: 4}), k.edit(7)),
			claim("the edit exits 4: exit 1, never 4", false, std, k.state(7, true, ready), on(k.edit(7).Key, Answer{Err: "auth\n", RC: 4})),
		)

		take := func(name string, derive bool, args []string, files map[string]string, answers ...KeyAnswer) Spec {
			return withFiles(spec("issue-take", name, k.forge, append(a("issue-take", "-R", k.repo), args...), derive, answers...), files)
		}
		any2 := a("--any", "factory:spec-changes,factory:ready-for-spec", "--without", blk+","+ho+","+nh, "--lock", lock)
		one := a("--any", ready, "--without", blk, "--lock", lock)
		out = append(out,
			take("happy: the oldest free issue", true, one, nil,
				k.list(ready, k.item(12, ready), k.item(9, ready), k.item(7, ready)), k.state(7, true, ready), k.edit(7)),
			take("locked and blocked skipped without a read", false, one, nil,
				k.list(ready, k.item(3, ready, lock), k.item(4, ready, blk), k.item(5, ready)), k.state(5, true, ready), k.edit(5)),
			take("without --without, blocked is taken", false, a("--any", ready, "--lock", lock), nil,
				k.list(ready, k.item(3, ready, lock), k.item(4, ready, blk)), k.state(4, true, ready, blk), k.edit(4)),
			take("one list per --any label, in order; one candidate seen once", false, any2, nil,
				k.list("factory:spec-changes", k.item(20, "factory:spec-changes"), k.item(8, "factory:spec-changes", "factory:ready-for-spec")),
				k.list("factory:ready-for-spec", k.item(15, "factory:ready-for-spec"), k.item(8, "factory:spec-changes", "factory:ready-for-spec")),
				k.state(8, true, "factory:spec-changes", lock), k.state(15, true, "factory:ready-for-spec"), k.edit(15)),
			take("a stale list: re-read before the lock", false, one, nil,
				k.list(ready, k.item(7, ready), k.item(9, ready), k.item(11, ready), k.item(13, ready)),
				k.state(7, true, ready, lock), k.state(9, false, ready), k.state(11, true, "factory:in-review"), k.state(13, true, ready), k.edit(13)),
			take("human-owned skipped, needs-human skipped", false, a("--any", ready, "--without", blk+","+nh, "--lock", lock), nil,
				k.list(ready, k.item(3, ready, ho), k.item(4, ready, nh), k.item(5, ready)), k.state(3, true, ready, ho), k.state(5, true, ready), k.edit(5)),
			take("human-owned only: nothing free", false, one, nil, k.list(ready, k.item(3, ready, ho)), k.state(3, true, ready, ho)),
			take("an empty list: exit 4, no queue written", false, one, nil, k.list(ready)),
			take("every candidate taken on re-read: exit 4, queue untouched", false, one, map[string]string{"taken.json": `{"x": [1]}` + "\n"},
				k.list(ready, k.item(7, ready)), k.state(7, true, ready, lock)),
			take("the message names the --any labels as given", false, a("--any", "b,a", "--lock", lock), nil, k.list("b"), k.list("a")),
			take("the list exits 4: exit 1", false, one, nil, on(k.list(ready).Key, Answer{Err: "auth\n", RC: 4})),
			take("the second label's list fails", false, any2, nil,
				k.list("factory:spec-changes", k.item(20, "factory:spec-changes")), on(k.list("factory:ready-for-spec").Key, Answer{Err: "x\n", RC: 1})),
			take("the view fails: no further call", false, one, nil, k.list(ready, k.item(7, ready), k.item(9, ready)), k.stateFails(7, Answer{Err: "x\n", RC: 1})),
			take("the edit exits 4: exit 1, queue untouched", false, one, map[string]string{"taken.json": `{"x": [1]}` + "\n"},
				k.list(ready, k.item(7, ready)), k.state(7, true, ready), on(k.edit(7).Key, Answer{Err: "x\n", RC: 4})),
			take("queue: the key is the sorted labels, the number appended, the newest take last", false, any2,
				map[string]string{"taken.json": `{"factory:ready-for-spec,factory:spec-changes": [15, 3], "other": [15, 4]}` + "\n"},
				k.list("factory:spec-changes"), k.list("factory:ready-for-spec", k.item(15, "factory:ready-for-spec")), k.state(15, true, "factory:ready-for-spec"), k.edit(15)),
			take("a bad queue: exit 3, no call", false, one, map[string]string{"taken.json": `{"a": [true]}`}),
			take("a queue that is not JSON: exit 3", false, one, map[string]string{"taken.json": "{"}),
			take("a queue holding a list: exit 3", false, one, map[string]string{"taken.json": "[]"}),
			take("a queue holding 0 is accepted", false, one, map[string]string{"taken.json": `{"a": [0]}`}),
		)

		taken := func(name string, derive bool, queue string, answers ...KeyAnswer) Spec {
			s := spec("issue-taken", name, k.forge, a("issue-taken", "-R", k.repo, "--any", ready, "--without", blk+","+ho, "--lock", lock), derive, answers...)
			if queue != "" {
				s.Case.Files = map[string]string{"taken.json": queue}
			}
			return s
		}
		out = append(out,
			taken("happy: the newest take first", true, `{"factory:ready-for-dev": [7, 9], "x": [3]}`, k.state(9, true, ready, lock)),
			taken("the label printed is the first --any label the issue carries", false, "", k.state(15, true, ready, lock)),
			taken("closed, lock gone, label moved: dropped with no edit", false, `{"factory:ready-for-dev": [2, 3, 4, 9]}`,
				k.state(9, false, ready, lock), k.state(4, true, ready), k.state(3, true, "factory:in-review", lock), k.state(2, true, ready, lock)),
			taken("blocked since: the lock is released, the next one given", false, `{"factory:ready-for-dev": [9, 4]}`,
				k.state(4, true, ready, lock, blk), k.edit(4), k.state(9, true, ready, lock)),
			taken("human-owned since: released", false, `{"factory:ready-for-dev": [5, 7]}`,
				k.state(7, true, ready, lock, ho), k.edit(7), k.state(5, true, ready, lock)),
			taken("no queue at all", false, ""),
			taken("no list for the key", false, `{"other": [3]}`),
			taken("an empty list", false, `{"factory:ready-for-dev": []}`),
			taken("only numbers not its own: exit 4, they leave the queue", false, `{"factory:ready-for-dev": [3, 4], "x": [4]}`,
				k.state(4, false, ready, lock), k.state(3, true, "factory:in-review")),
			taken("an unreadable number stays, at the front", false, `{"factory:ready-for-dev": [2, 9, 7]}`,
				k.stateFails(7, Answer{Err: "x\n", RC: 1}), k.state(9, true, ready, lock)),
			taken("an unreadable number alone: exit 1, queue unchanged", false, `{"factory:ready-for-dev": [7]}`+"\n", k.stateFails(7, Answer{Err: "x\n", RC: 1})),
			taken("an unexpected answer is unreadable", false, `{"factory:ready-for-dev": [9, 7]}`, k.stateFails(7, ok(`{"x": 1}`)), k.state(9, true, ready, lock)),
			taken("every number unreadable", false, `{"factory:ready-for-dev": [5, 7]}`, k.stateFails(7, Answer{RC: 1}), k.stateFails(5, Answer{RC: 1})),
			taken("one unreadable, the other closed: exit 1", false, `{"factory:ready-for-dev": [3, 7]}`, k.stateFails(7, Answer{RC: 1}), k.state(3, false, ready)),
			taken("the release edit fails: kept at the front", false, `{"factory:ready-for-dev": [9, 4]}`,
				k.state(4, true, ready, lock, blk), on(k.edit(4).Key, Answer{Err: "x\n", RC: 1}), k.state(9, true, ready, lock)),
			taken("needs-human, not in --without: still its own", false, `{"factory:ready-for-dev": [7]}`, k.state(7, true, ready, lock, nh)),
			taken("a bad queue: exit 3", false, `{"factory:ready-for-dev": "7"}`),
		)
	}
	// The label printed by issue-taken follows the --any order.
	for _, order := range []string{"factory:spec-changes,factory:ready-for-spec", "factory:ready-for-spec,factory:spec-changes"} {
		out = append(out, withFiles(spec("issue-taken", "the printed label follows --any "+order, "github",
			a("issue-taken", "-R", ghR, "--any", order, "--lock", lock), false,
			kits[0].state(15, true, "factory:ready-for-spec", "factory:spec-changes", lock)),
			map[string]string{"taken.json": `{"factory:ready-for-spec,factory:spec-changes": [15]}`}))
	}
	// Fix the queue of the "first --any label" case above (it needs a queue).
	for i := range out {
		if out[i].Case.Name == "the label printed is the first --any label the issue carries" {
			out[i].Case.Files = map[string]string{"taken.json": `{"factory:ready-for-dev": [15]}`}
		}
	}

	out = append(out, staleSpecs()...)
	return out
}

// --- issue-stale and issue-locked-at (GitHub only).

var staleArgs = a("--lock", lock, "--hours", "6", "--inputs", "factory:ready-for-dev,factory:ready-for-spec", "--asked", nh, "--go", "human:go", "--no-go", "human:no-go")

func labeled(label, at string) string {
	return fmt.Sprintf(`{"event": "labeled", "label": {"name": %q}, "created_at": %q, "actor": {"login": "squad-bot"}}`, label, at)
}

func unlabeled(label, at string) string {
	return fmt.Sprintf(`{"event": "unlabeled", "label": {"name": %q}, "created_at": %q, "actor": {"login": "squad-bot"}}`, label, at)
}

func events(n int, pages ...string) KeyAnswer {
	return on(fmt.Sprintf("gh api --paginate repos/o/r/issues/%d/events", n), ok(strings.Join(pages, "\n")))
}

func comments(n int, items ...string) KeyAnswer {
	return on(fmt.Sprintf("gh api --paginate repos/o/r/issues/%d/comments", n), ok(page(items...)))
}

func staleSpecs() []Spec {
	gh := kits[0]
	set := "2026-12-23T05:00:00Z" // 7 h before the contract's time: 420 minutes
	ev := events(3, page(labeled(lock, set)))
	stale := func(name string, derive bool, labels []string, bodies []string, extra ...KeyAnswer) Spec {
		var cs []string
		for i, b := range bodies {
			cs = append(cs, ghComment(100+i, "squad-bot", "MEMBER", "2026-12-23T06:00:00Z", b))
		}
		answers := append([]KeyAnswer{gh.list(lock, gh.item(3, labels...)), ev, comments(3, cs...)}, extra...)
		return spec("issue-stale", name, "github", append(a("issue-stale", "-R", ghR), staleArgs...), derive, answers...)
	}
	M := "<!-- factory:stale-lock=" + set + " -->"
	D := "<!-- factory:stale-decided=" + set + " -->"
	R := "<!-- factory:stale-relay=" + set + " -->"
	next := "<!-- factory:next=factory:ready-for-spec -->"
	in := "factory:ready-for-dev"
	out := []Spec{
		stale("happy: case 7, escalate", true, a(lock, in), nil),
		stale("case 1: a relay notice: nothing", false, a(lock, in, nh, "human:go"), a(R)),
		stale("case 2: no-go", false, a(lock, in, nh, "human:no-go"), a(M+"\n"+next)),
		stale("case 2: no-go wins over go", false, a(lock, in, nh, "human:no-go", "human:go"), a(M+"\n"+next)),
		stale("case 2: no factory:next line", false, a(lock, in, nh, "human:no-go"), a(M)),
		stale("case 3: go", false, a(lock, in, nh, "human:go"), a(M+"\n"+next)),
		stale("several markers: the latest gives the label", false, a(lock, in, nh, "human:go"), a(M+"\n<!-- factory:next=factory:ready-for-dev -->", M+"\n<!-- factory:next=factory:in-review -->")),
		stale("case 4: ask", false, a(lock, in), a(M+"\n"+next)),
		stale("case 4: a decision for another set time does not count", false, a(lock, in), a(M+"\n"+next, "<!-- factory:stale-decided=2026-12-22T05:00:00Z -->")),
		stale("case 5: decided", false, a(lock, in), a(M+"\n"+next, D)),
		stale("case 5: asked, no human label", false, a(lock, in, nh), a(M)),
		stale("case 5: go without asked", false, a(lock, in, "human:go"), a(M)),
		stale("case 6: an earlier question: escalate-relay", false, a(lock, in, nh), nil),
		stale("case 6: and go (a relay run died)", false, a(lock, in, nh, "human:go"), nil),
		stale("case 6: no input label", false, a(lock, nh), nil),
		stale("case 7: blocked", false, a(lock, in, blk), nil),
		stale("case 7: go without asked", false, a(lock, in, "human:go"), nil),
		stale("case 7: no input label", false, a(lock), nil),
		stale("the label is the first of --inputs that the issue carries", false, a(lock, "factory:ready-for-spec", in), nil),
		stale("a marker for another set time", false, a(lock, in), a("<!-- factory:stale-lock=2026-12-22T05:00:00Z -->")),
		stale("a marker not on a line of its own", false, a(lock, in), a("see "+M)),
		stale("a marker with whitespace around", false, a(lock, in), a("  "+M+"\t")),
		stale("a relay notice for another set time", false, a(lock, in, nh), a("<!-- factory:stale-relay=2026-12-22T05:00:00Z -->")),
		spec("issue-stale", "a marker by an untrusted author", "github", append(a("issue-stale", "-R", ghR), staleArgs...), false,
			gh.list(lock, gh.item(3, lock, in)), ev, comments(3, ghComment(1, "eve", "NONE", "2026-12-23T06:00:00Z", M+"\n"+next))),
	}
	at := func(name string, labels []string, evs ...string) Spec {
		return spec("issue-stale", name, "github", append(a("issue-stale", "-R", ghR), staleArgs...), false,
			gh.list(lock, gh.item(3, labels...)), events(3, evs...), comments(3))
	}
	out = append(out,
		at("exactly 6 h: stale (inclusive)", a(lock, in), page(labeled(lock, "2026-12-23T06:00:00Z"))),
		at("6 h minus 60 s: fresh, no comments read", a(lock, in), page(labeled(lock, "2026-12-23T06:01:00Z"))),
		at("relabeled 1 h ago: fresh", a(lock, in), page(labeled(lock, "2026-12-23T02:00:00Z"), unlabeled(lock, "2026-12-23T03:00:00Z"), labeled(lock, "2026-12-23T11:00:00Z"))),
		at("relabeled 7 h ago: stale", a(lock, in), page(labeled(lock, "2026-12-23T02:00:00Z"), unlabeled(lock, "2026-12-23T03:00:00Z"), labeled(lock, set))),
		at("the latest labeled on page 3: fresh", a(lock, in), page(labeled(lock, "2026-12-23T01:00:00Z")), page(labeled(in, "2026-12-23T02:00:00Z")), page(labeled(lock, "2026-12-23T11:00:00Z"))),
		at("other labels and unlabeled do not count", a(lock, in), page(labeled(lock, set), labeled(in, "2026-12-23T11:00:00Z"), unlabeled(lock, "2026-12-23T11:30:00Z"))),
		at("no labeled event: unknown", a(lock, in), page(labeled(in, "2026-12-23T11:00:00Z"))),
		at("no event at all: unknown", a(lock, in), "[]"),
		at("the age is rounded down", a(lock, in), page(labeled(lock, "2026-12-23T04:59:20Z"))),
		at("a time with a zone that is not Z: unreadable", a(lock, in), page(labeled(lock, "2026-12-23T07:00:00+02:00"))),
		at("a time that is not a time: unreadable", a(lock, in), page(labeled(lock, "yesterday"))),
		at("human-owned (any case) is skipped", a(lock, in, "FACTORY:HUMAN-OWNED"), page(labeled(lock, set))),
	)
	all := append(a("issue-stale", "-R", ghR), staleArgs...)
	two := gh.list(lock, gh.item(5, lock, in), gh.item(3, lock, in), gh.item(4, in), gh.item(2, lock))
	ev5 := events(5, page(labeled(lock, set)))
	ev2 := events(2, page(labeled(lock, "2026-12-23T11:00:00Z")))
	out = append(out,
		spec("issue-stale", "the calls: list, events ascending, comments of the stale only", "github", all, false, two, ev2, ev, ev5, comments(3), comments(5)),
		spec("issue-stale", "the list exits 4: exit 1", "github", all, false, on(gh.list(lock).Key, Answer{RC: 4})),
		spec("issue-stale", "the list is not JSON", "github", all, false, on(gh.list(lock).Key, ok("nope"))),
		spec("issue-stale", "the events of one fail: the other printed", "github", all, false, two, ev2, on(events(3).Key, Answer{RC: 1}), ev5, comments(5)),
		spec("issue-stale", "the events are not JSON", "github", all, false, two, ev2, on(events(3).Key, ok("{")), ev5, comments(5)),
		spec("issue-stale", "the comments of one fail", "github", all, false, two, ev2, ev, ev5, on(comments(3).Key, Answer{RC: 1}), comments(5)),
		spec("issue-stale", "the only lock unreadable: exit 1", "github", all, false, gh.list(lock, gh.item(3, lock)), on(events(3).Key, Answer{RC: 1})),
		spec("issue-stale", "one unreadable, the other fresh: exit 1", "github", all, false, gh.list(lock, gh.item(3, lock), gh.item(2, lock)), ev2, on(events(3).Key, Answer{RC: 1})),
		spec("issue-stale", "no locked issue", "github", all, false, gh.list(lock)),
		spec("issue-stale", "a listed issue without the lock is not read", "github", all, false, gh.list(lock, gh.item(3, in))),
		spec("issue-stale", "--hours 0: off, no call", "github", a("issue-stale", "-R", ghR, "--lock", lock, "--hours", "0", "--inputs", in, "--asked", nh, "--go", "human:go", "--no-go", "human:no-go"), false),
		spec("issue-stale", "--hours 168 accepted", "github", a("issue-stale", "-R", ghR, "--lock", lock, "--hours", "168", "--inputs", in, "--asked", nh, "--go", "human:go", "--no-go", "human:no-go"), false,
			gh.list(lock, gh.item(3, lock)), ev),
		spec("issue-stale", "GitLab: exit 3, no call", "gitlab", append(a("issue-stale", "-R", glR), staleArgs...), false),
	)
	locked := func(name string, derive bool, answers ...KeyAnswer) Spec {
		return spec("issue-locked-at", name, "github", a("issue-locked-at", "-R", ghR, "3", "--lock", lock), derive, answers...)
	}
	out = append(out,
		locked("happy: the set time", true, gh.list(lock, gh.item(3, lock)), events(3, page(labeled(lock, "2026-12-23T01:00:00Z")), page(labeled(lock, set)))),
		locked("no labeled event: unknown", false, gh.list(lock, gh.item(3, lock)), events(3, "[]")),
		locked("not listed: exit 4, no events read", false, gh.list(lock, gh.item(4, lock))),
		locked("listed without the lock: exit 4", false, gh.list(lock, gh.item(3, in))),
		locked("human-owned still answers", false, gh.list(lock, gh.item(3, lock, ho)), ev),
		locked("the events fail: exit 1", false, gh.list(lock, gh.item(3, lock)), on(events(3).Key, Answer{Err: "x\n", RC: 1})),
		locked("the list fails: exit 1", false, on(gh.list(lock).Key, Answer{Err: "x\n", RC: 1})),
		spec("issue-locked-at", "GitLab: exit 3, no call", "gitlab", a("issue-locked-at", "-R", glR, "3", "--lock", lock), false),
	)
	return out
}
