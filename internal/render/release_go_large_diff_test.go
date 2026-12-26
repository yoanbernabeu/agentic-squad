package render

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A release Go that covered large-diff holds when only main came in (#127). Criteria 1 to 5 are read
// in the rendered SOUL of the gatekeeper, each in the paragraph and in the case the spec names, for
// every profile and option of criterion 6; criterion 7 is the documents.
//
// Exact text only for what the spec quotes (the line of the two comments, the two new reasons) and
// for the markers and the sentences of today that must stay; for the rest, rlSays looks for what a
// text must state, not for its wording.

const (
	rlAsk     = "`<!-- factory:release-ask head=<A> -->`"
	rlHolds   = "`<!-- factory:release-holds approved=<A> head=<H> -->`"
	rlToday   = "\"The Go given on `<A>` holds for `<H>`: only `main` came in (<link to review's check>).\""
	rlCounts  = "`large-diff`: <a> lines on `<A7>`, <h> lines on `<H7>`; your Go covered it (<link to the Go's question>)."
	rlCheck   = "the PR has a trusted `factory:release-check` marker of review with `approved=<A>`, `head=<H>` and `result=same`"
	rlNever   = "nor on a head that no `result=same` check of review names."
	rlNoCover = "\"`large-diff` applies and that Go did not cover it\""
	rlNoRead  = "\"`large-diff`: <the question that Go answered | its count on `<A7>` | its count now> cannot be read\""

	rlID    = "`large-diff`"
	rlA     = "(?-i:`<A>`)"
	rlNot   = `\b(not|never|no)\b`
	rlOther = "`(process|size)` or `(process|size)` rule"
)

// The options of criterion 6: all off, each on alone, all on.
var rlCombos = []stCombo{stNone, {"decide", []string{dsOn}, false, false}, {"skip-tests", []string{stOn}, false, false},
	{"planned", nil, true, false}, {"arbitrate", nil, false, true}, {"all", []string{dsOn, stOn}, true, true}}

// rlSoul is a rendered SOUL of the gatekeeper, cut into the parts the criteria name.
type rlSoul struct {
	where   string
	combo   stCombo
	one     string // the paragraph "One question per checkpoint"
	section string // "The release Go, after review", whole
	first   string // its case with no factory:release-go marker
	holds   string // its case where the Go holds
	other   string // its case "Otherwise"
}

func rlSouls(t *testing.T) []rlSoul {
	t.Helper()
	var all []rlSoul
	for _, p := range []struct{ name, bot string }{{"default", "gatekeeper"}, {"gitlab", "gatekeeper"}, {"prefixed", "shop-gatekeeper"}} {
		for _, c := range rlCombos {
			s := rlSoul{where: p.name + ", options " + c.name, combo: c}
			soul := read(t, stHome(t, p.name, c, ""), "bots", p.bot, "SOUL.md")
			s.one = strings.SplitN(cutAt(t, s.where, soul, "**One question per checkpoint.**", "**Input 2"), "\n\n", 2)[0]
			s.section = cutAt(t, s.where, soul, "**The release Go, after review.**", "**Input 3")
			// The cases are the first list of the section; what is indented under one belongs to it.
			var cases []string
			for _, l := range strings.Split(s.section, "\n")[1:] {
				if strings.HasPrefix(l, "- ") {
					cases = append(cases, l)
				} else if len(cases) > 0 && (l == "" || strings.HasPrefix(l, "  ")) {
					cases[len(cases)-1] += "\n" + l
					if l == "" {
						break
					}
				} else {
					break
				}
			}
			if len(cases) != 3 || !strings.HasPrefix(cases[0], "- The issue holds no trusted `factory:release-go` marker") ||
				!strings.HasPrefix(cases[1], "- It holds one (`A` is the `head=` of the latest), and all of these hold: ") || !strings.HasPrefix(cases[2], "- Otherwise") {
				t.Fatalf("%s: the release Go no longer has its three cases (no marker, the Go holds, Otherwise): %q", s.where, cases)
			}
			s.first, s.holds, s.other = cases[0], cases[1], cases[2]
			all = append(all, s)
		}
	}
	return all
}

// eachRl runs test on every profile and option. A rule is missing in all of them or in none, most of
// the time: the renders after the first one that fails are not read.
func eachRl(t *testing.T, souls []rlSoul, test func(t *testing.T, s rlSoul)) {
	t.Helper()
	for _, s := range souls {
		if t.Failed() {
			return
		}
		test(t, s)
	}
}

var rlEnd = regexp.MustCompile(`([.?!]["')]*) `)

// rlSays fails when no sentence of the text, nor two that follow each other in one paragraph or list
// item, match every pattern (case ignored).
func rlSays(t *testing.T, where, text, missing string, patterns ...string) {
	t.Helper()
	for _, u := range units(text) {
		s := strings.Split(rlEnd.ReplaceAllString(u, "$1\n"), "\n")
		for i := range s {
			window := s[i]
			if i+1 < len(s) {
				window += " " + s[i+1]
			}
			if !slices.ContainsFunc(patterns, func(p string) bool { return !regexp.MustCompile("(?i)" + p).MatchString(window) }) {
				return
			}
		}
	}
	t.Errorf("%s does not say %s (no sentence, nor two in a row, match all of %q)", where, missing, patterns)
}

// --- Criterion 1 ----------------------------------------------------------------------------

func TestReleaseGoThatCoveredLargeDiffHolds(t *testing.T) {
	souls := rlSouls(t)
	t.Run("AC1 — a large-diff that the Go covered does not stop it", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			where := s.where + ": the case where the Go holds"
			rlSays(t, where, s.holds, "that large-diff does not stop a Go that covered it", rlID, `\bcovered\b`,
				`\b(except|unless|other than|apart from|does not (stop|count|prevent)|never stops)\b`)
			hasAll(t, where, s.holds, rlCheck, "Then **the Go holds**: no escalation.")
			mentions(t, where, s.holds, `\bcr-checks\b[^;]*\bexits 0\b`)
		})
	})
	t.Run("AC1 — whether the count went up, went down or did not move", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			rlSays(t, s.where+": the case where the Go holds", s.holds, "that the count may go up, go down or not move", rlID, `\bcount\b|\blines\b`,
				`\b(up|higher|more|rose|grew|bigger)\b`, `\b(down|lower|fewer|less|fell|smaller)\b`, `\b(not (move|change)d?|unchanged|equal|the same)\b`)
		})
	})
	t.Run("AC1 — the comments change only when large-diff applies at the head", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			rlSays(t, s.where+": the case where the Go holds", s.holds, "that the counts are added when large-diff applies at <H>",
				"\\b(when|if|where)\\b[^.;]{0,20}"+rlID+" applies\\b", regexp.QuoteMeta(rlCounts))
		})
	})
}

// --- Criterion 2 ----------------------------------------------------------------------------

func TestReleaseGoHowTheGatekeeperReadsTheCounts(t *testing.T) {
	souls := rlSouls(t)
	for _, c := range []struct {
		name, missing string
		patterns      []string
	}{
		{"when the question is read", "that this is for a large-diff that applies at <H>, or whose count there cannot be read",
			[]string{rlID + " applies at `<H>`[^.]{0,20}\\bor\\b[^.]{0,60}\\b(cannot be read|unreadable)\\b"}},
		{"the Go's question", "which comment is the Go's question",
			[]string{regexp.QuoteMeta(rlAsk), `\blatest\b`, `\btrusted\b`, `\bbefore\b`, "`factory:release-go`"}},
		{"covered only by the Rule line", "that only the **Rule:** line tells that the Go covered large-diff",
			[]string{rlID, `\bcover(s|ed)?\b[^.]*\bonly (when|if)\b[^.]*\*\*Rule:\*\*[^.]*\b(lists?|names?|holds?)\b`}},
		{"a mention elsewhere does not count", "that a mention elsewhere, in **Context** for instance, is not enough",
			[]string{`\bmention|\belsewhere\b|\banywhere else\b`, `\*\*Context\*\*`, `\b(does not|never|do not) (count|cover)\b|\bnot enough\b`}},
		{"the first count", "that the first count is the one the question gives, on a **Size:** line or in **Context**",
			[]string{`\bfirst count\b[^.]*\bquestion\b[^.]*\bgives?\b`, `\*\*Size:\*\*`, `\*\*Context\*\*`}},
		{"added and removed lines", "that the count is the sum of the added and the removed lines when only these are given",
			[]string{`\bonly\b`, `\badded\b`, `\bremoved\b`, `\bsum\b|\btotal\b|\badded up\b|\btogether\b`}},
		{"never again from the approved commit", "that the first count is never computed again from <A>",
			[]string{`\bnever\b[^.]*\b(comput|count|calculat|recount|recomput|measur)[^.]*` + rlA}},
		{"the current count", "that the current count is the one made now, at <H>, to apply the rule",
			[]string{`\b(current|second) count\b[^.]*\bnow\b[^.]*` + "(?-i:`<H>`)" + `[^.]*\brule\b`}},
		{"in doubt, it asks", "that the Go does not hold when the question, its **Rule:** line or a count cannot be read, or when not sure",
			[]string{`\bquestion\b[^.]*\*\*Rule:\*\*[^.]*\bcounts?\b[^.]*\b(cannot be read|unreadable)\b`, `\b(not sure|unsure|in doubt)\b`, `\bdoes not hold\b`, `\basks?\b|\bescalate\b`}},
	} {
		t.Run("AC2 — "+c.name, func(t *testing.T) {
			eachRl(t, souls, func(t *testing.T, s rlSoul) {
				rlSays(t, s.where+": the release Go", s.section, c.missing, c.patterns...)
			})
		})
	}
}

// --- Criterion 3 ----------------------------------------------------------------------------

func TestReleaseGoTheCommentsGiveBothCounts(t *testing.T) {
	souls := rlSouls(t)
	t.Run("AC3 — both comments give the two counts after today's sentence, also when they are equal", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			where := s.where + ": the case where the Go holds"
			hasAll(t, where, s.holds, "`### 🛡️ gatekeeper — Release Go holds`", rlToday, "\""+rlCounts+"\"")
			if i, j := strings.Index(s.holds, rlToday), strings.Index(s.holds, rlCounts); j >= 0 && j < i {
				t.Errorf("%s: the counts come before today's sentence", where)
			}
			rlSays(t, where, s.holds, "that both comments have them, also when the counts are equal", regexp.QuoteMeta(rlCounts),
				`\b(both|each|the two) comments?\b|\bon the PR and on the issue\b`, `\balso\b[^."]*\b(equal|the same)\b|\beven\b[^."]*\b(equal|the same)\b`)
		})
	})
	// Passes before #127, and must keep passing.
	t.Run("AC3 — the marker that ends the issue comment does not change", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			mentions(t, s.where+": the case where the Go holds", s.holds, `\bthe issue comment (still )?ends with `+regexp.QuoteMeta(rlHolds))
			if n := strings.Count(s.section, "factory:release-holds"); n != 1 {
				t.Errorf("%s: the section names factory:release-holds %d times, want once", s.where, n)
			}
		})
	})
	t.Run("AC3 — a Go that holds is not a new Go", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			where := s.where + ": the release Go"
			rlSays(t, where, s.section, "that a Go that holds is not a new Go", `\bholds\b[^.]*\b(not|never) a new Go\b`)
			rlSays(t, where, s.section, "that <A> and the first count stay those of the Go's question when main comes in again",
				"`main`[^.]*\\bagain\\b", rlA+"[^.]*(\\bfirst count\\b|(?-i:`?<a>`?))[^.]*\\b(stay|remain|keep|are still)\\b[^.]*\\bquestion\\b", `\b(never|not)\b[^.]*\bRelease Go holds\b`)
			rlSays(t, where, s.section, "that only a new Go changes them", `\bonly a new Go\b`)
		})
	})
}

// --- Criterion 4 ----------------------------------------------------------------------------

func TestReleaseGoTheOwnerIsStillAsked(t *testing.T) {
	souls := rlSouls(t)
	asks := func(t *testing.T, s rlSoul) {
		t.Helper()
		hasAll(t, s.where+": Otherwise", s.other, "- Otherwise: escalate under `release` (and any other rule that applies)",
			"\"Release Go for #<n>? The Go given on `<A7>` does not hold for `<H7>`: <reason>.\"")
	}
	// reason is a value of <reason>, looked for in the list of the values.
	reason := func(t *testing.T, s rlSoul, want string) {
		t.Helper()
		_, list, ok := strings.Cut(s.other, "where `<reason>` is ")
		list, _, end := strings.Cut(list, "**Context** links review's check")
		if !ok || !end || !strings.Contains(list, want) {
			t.Errorf("%s: Otherwise: %s is not a value of `<reason>`", s.where, want)
		}
	}

	// The next three pass before #127, and must keep passing: covering large-diff opens no other door.
	t.Run("AC4 — review's check says differs, even with a lower count", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			asks(t, s)
			hasAll(t, s.where+": the case where the Go holds", s.holds, rlCheck)
			reason(t, s, "\"the topic's own changes differ in <files>\"")
			if strings.Contains(s.holds, "differs") {
				t.Errorf("%s: the case where the Go holds names `differs`", s.where)
			}
		})
	})
	t.Run("AC4 — no check of review names the head", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			asks(t, s)
			hasAll(t, s.where+": the case where the Go holds", s.holds, rlCheck)
			hasAll(t, s.where+": the release Go", s.section, rlNever)
			reason(t, s, "\"no release Go check names this commit\"")
		})
	})
	t.Run("AC4 — another process or size rule applies", func(t *testing.T) {
		ids := regexp.MustCompile(`(?m)^  - id: (\S+)`).FindAllStringSubmatch(dsPolicy(t), -1)
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			asks(t, s)
			where := s.where + ": the case where the Go holds"
			conditions, _, _ := strings.Cut(s.holds, "Then **the Go holds**")
			mentions(t, where, conditions, `\bno (other )?`+rlOther+`[^;.]{0,40}\bapplies\b`)
			// No other rule is excepted, but the guard's with planned_protected_changes.
			for _, id := range ids {
				if id[1] != "large-diff" && !(id[1] == "guard-violation" && s.combo.planned) && strings.Contains(s.holds, "`"+id[1]+"`") {
					t.Errorf("%s names the rule `%s`: only large-diff may be excepted", where, id[1])
				}
			}
		})
	})

	t.Run("AC4 — large-diff applies and the Go did not cover it, even if the check says same", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			asks(t, s)
			conditions, _, _ := strings.Cut(s.holds, "Then **the Go holds**")
			rlSays(t, s.where+": the conditions of the Go that holds", conditions, "that large-diff is excepted only when the Go covered it", rlID+`[^;.]*\bcovered\b|\bcovered\b[^;.]*`+rlID)
			reason(t, s, rlNoCover)
		})
	})
	t.Run("AC4 — something the counts need cannot be read", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			asks(t, s)
			rlSays(t, s.where+": the release Go", s.section, "that the Go does not hold when something cannot be read", `\bcannot be read\b[^.]*\bdoes not hold\b|\bdoes not hold\b[^.]*\bcannot be read\b`, `\*\*Rule:\*\*`)
			reason(t, s, rlNoRead)
		})
	})

	t.Run("AC4 — two reasons more, and today's do not change", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			for _, r := range []string{"\"the topic's own changes differ in <files>\" (from review's check, files in backticks)", "\"no release Go check names this commit\"",
				"\"the approved commit is not in the branch history\"", "\"CI is not green\"", rlNoCover, rlNoRead} {
				reason(t, s, r)
			}
		})
	})
	t.Run("AC4 — the question lists large-diff on its Rule line and gives its count in Context", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			rlSays(t, s.where+": Otherwise", s.other, "that the **Rule:** line lists large-diff and **Context** gives its count, never only as already decided",
				"\\b(when|if)\\b[^.]*"+rlID+" applies at `<H>`", `\*\*Rule:\*\*[^.]*\b(lists?|names?|holds?)\b`, `\*\*Context\*\*[^.]*\bgives?\b[^.]*\bcount\b`, `\b(never|not) (only|just)\b[^.]*\balready decided\b`)
		})
	})
	// Passes before #127, and must keep passing: the first question is out of scope.
	t.Run("AC4 — the case with no Go does not change", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			const want = "- The issue holds no trusted `factory:release-go` marker: escalate under `release` as \"After review\" says, with the **Commit:** line and the `factory:release-ask` marker."
			if s.first != want {
				t.Errorf("%s: the first case is\n%s\nwant\n%s", s.where, s.first, want)
			}
		})
	})
}

// --- Criterion 5 ----------------------------------------------------------------------------

func TestReleaseGoTheTwoParagraphsAgree(t *testing.T) {
	souls := rlSouls(t)
	t.Run("AC5 — after a release Go, the other paragraph alone decides for large-diff", func(t *testing.T) {
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			where := s.where + ": One question per checkpoint"
			rlSays(t, where, s.one, "that \"The release Go, after review\" alone decides for large-diff after a release Go",
				`\bafter a release Go\b`, `"The release Go, after review"`, `\b(alone|only)\b`, `\bdecides\b`, rlID)
			rlSays(t, where, s.one, "that another count is not a bigger diff when review's check says same",
				`\bcount\b[^.]*\b(not|never) a bigger diff\b`, "\\bcheck\\b[^.]*`(result=)?same`")
		})
	})
	// Passes before #127, and must keep passing.
	t.Run("AC5 — the rest of the paragraph does not change", func(t *testing.T) {
		today := []string{
			"**One question per checkpoint.** At a checkpoint, every rule that applies goes into **one** \"Needs a human\": **Rule:** lists their ids, comma-separated (for instance `release, large-diff`), the **Question:** asks for one Go that covers them all, and **Context** gives one line per rule.",
			"After review, the `process` and `size` rules that apply join the `release` escalation (its **Commit:** line and `factory:release-ask` marker included), never a question of their own before it.",
			"A rule that a human Go already covered on this topic (a trusted relayed decision quoting it, for instance `security` at the spec checkpoint) is not asked again at a later checkpoint unless what it is about changed since (a new risk, a new dependency, a bigger diff): name it in **Context** as already decided, with a link.",
			"This never waives a rule: when in doubt, ask.",
		}
		eachRl(t, souls, func(t *testing.T, s rlSoul) {
			rest := s.one
			for _, want := range today {
				_, after, ok := strings.Cut(rest, want)
				if !ok {
					t.Errorf("%s: One question per checkpoint lost, changed or moved: %s", s.where, want)
					continue
				}
				rest = after
			}
		})
	})
}

// --- Criterion 6 ----------------------------------------------------------------------------

// Criteria 1 to 5 are read in every render above. Here, what the options add to the release Go: it
// is there before #127 too, and must stay.
func TestReleaseGoKeepsWhatEachOptionAdds(t *testing.T) {
	const (
		planned   = "(with `planned <H>`, `guard-violation` does not count as one)"
		ci        = "or `cr-protected` printed `planned <H>` for that same `<H>` (\"The planned red, after review\")"
		exception = "I never keep a Go on a CI that is not green (the red of `planned <H>` is the one exception), "
		shown     = "every line of `issue-arbitrations` is `shown`, or it prints none"
		since     = ", or \"an arbitration was made since\" (a line of `issue-arbitrations` is `new`)"
		listed    = "**The arbitrations, in the release question.** "
	)
	for _, s := range rlSouls(t) {
		t.Run("AC6 — "+s.where, func(t *testing.T) {
			conditions, _, _ := strings.Cut(s.holds, "Then **the Go holds**")
			for _, c := range []struct {
				where, text, want string
				on                bool
			}{
				{"the conditions of the Go that holds", conditions, planned, s.combo.planned},
				{"the conditions of the Go that holds", conditions, ci, s.combo.planned},
				{"the release Go", s.section, exception, s.combo.planned},
				{"the conditions of the Go that holds", conditions, shown, s.combo.arbitrate},
				{"Otherwise", s.other, since, s.combo.arbitrate},
				{"the release Go", s.section, listed, s.combo.arbitrate},
			} {
				if strings.Contains(c.text, c.want) != c.on {
					t.Errorf("%s: %q there: %v, want %v", c.where, c.want, !c.on, c.on)
				}
			}
			if s.combo.planned {
				mentions(t, "the conditions of the Go that holds", conditions, rlOther+`[^;.(]*`+regexp.QuoteMeta(planned))
			}
		})
	}
}

// --- Criterion 7 ----------------------------------------------------------------------------

func TestTheDocumentsTellAGoThatCoveredLargeDiff(t *testing.T) {
	kit := kitDir(t)
	const where = "docs/bots/gatekeeper.md, What it does"
	page := block(read(t, kit, "docs", "bots", "gatekeeper.md"), "## What it does", "## ")
	t.Run("AC7 — the gatekeeper's page: such a Go also holds", func(t *testing.T) {
		rlSays(t, where, page, "that a Go that covered large-diff also holds when only main came in", rlID+`[^.]*\bholds?\b`, `\bGo\b[^.]*\bcovered\b`, "\\bonly `main` (came|comes) in\\b")
	})
	t.Run("AC7 — the gatekeeper's page: the comment gives both counts", func(t *testing.T) {
		rlSays(t, where, page, "that the comment gives both counts", `\bcomments?\b[^.]*\b(both|two)\b[^.]*\bcounts\b`)
	})
	t.Run("AC7 — the gatekeeper's page: still asked when the Go did not cover it", func(t *testing.T) {
		rlSays(t, where, page, "that you are still asked when that Go did not cover large-diff", `\basks?(ed)?\b[^.]*\bdid not cover `+rlID+`|\bdid not cover `+rlID+`[^.]*\basks?(ed)?\b`)
	})
	// A release moves the entry under its version: the section that links #127 is the one read. It is
	// never one of a version released before this topic.
	t.Run("AC7 — CHANGELOG.md has an entry, under no version released before", func(t *testing.T) {
		found := false
		for _, sec := range strings.Split(read(t, filepath.Join(kit, "CHANGELOG.md")), "\n## ")[1:] {
			if !strings.Contains(sec, "/issues/127)") {
				continue
			}
			found = true
			head, _, _ := strings.Cut(sec, "\n")
			if m := regexp.MustCompile(`^\[(\d+)\.(\d+)\.(\d+)\]`).FindStringSubmatch(head); m != nil {
				var v []int
				for _, n := range m[1:] {
					i, _ := strconv.Atoi(n)
					v = append(v, i)
				}
				if slices.Compare(v, []int{0, 39, 1}) <= 0 {
					t.Errorf("the entry of #127 is under %s, released before it", head)
				}
			} else if head != "[Unreleased]" {
				t.Errorf("the entry of #127 is under %q", head)
			}
			says(t, "the changelog section of #127", sec, "that the release Go on a large diff holds even if the line count moved",
				`/issues/127\)`, `\bGo\b`, `\b(holds?|kept|keeps?|stands?)\b`, "\\blarge.diff\\b|\\bbig diff\\b", `\b(line count|number of (changed )?lines|count of (changed )?lines)\b[^.]*\b(mov|chang|differ|went|goes)`)
		}
		if !found {
			t.Errorf("no section of CHANGELOG.md links #127")
		}
	})
}
