package render

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// owner_may_skip_tests (#123), the render's side: the option (criterion 1), what a spec may declare
// (2), the instructions of spec-review (5), the gatekeeper (6), dev (7), review (9) and of the way
// back to tests (10), the command block (8) and the documents (11). The verb cr-declared-checks (3 and
// 4) is in internal/cli.
//
// The exact messages, commands, markers, lines and comments are the spec's; for the rest, says and
// mentions look for what a text must state, not for its wording, in what the option adds to a SOUL.
//
// The render with the option off is held by the golden files, those of golden-options, and, where
// planned_protected_changes and arbitrate are on, by the hashes of testdata/before-123.sha256: every
// file as it was before #123. `go test ./internal/render -update` rewrites them all.

const (
	stKey     = "owner_may_skip_tests"
	stOn      = stKey + ": true"
	stVerb    = "cr-declared-checks"
	stTitle   = "## No new automated test"
	stLine    = "**No new automated test:** no test will be written for this topic. Dev, then review, check each criterion like this instead:"
	stAsk     = "<!-- factory:no-tests-ask blob=<B> -->"
	stGo      = "<!-- factory:no-tests-go blob=<A> -->"
	stOver    = "<!-- factory:no-tests-over -->"
	stCannot  = "none: declared check cannot be run"
	stCommand = `c=$(git cat-file blob <B> | sed -n '<a>,<b>p') && [ -n "$c" ] && bash -euo pipefail -c "$c" </dev/null`
)

var (
	// The six bots the option changes, and the four that run the verb.
	stBots    = []string{"dev", "gatekeeper", "review", "spec", "spec-review", "tests"}
	stRunners = []string{"dev", "gatekeeper", "review", "spec-review"}
)

// stCombo is a choice of the kit's other options.
type stCombo struct {
	name               string
	lines              []string // on product-go-no-go
	planned, arbitrate bool
}

var (
	stNone   = stCombo{name: "none"}
	stAll    = stCombo{"all", []string{dsOn, skipOn}, true, true}
	stCombos = []stCombo{stNone, {"skip", []string{skipOn}, false, false}, {"decide", []string{dsOn}, false, false}, {"planned", nil, true, false}, {"arbitrate", nil, false, true}, stAll}
)

// stPolicy is the template policy with these options on, and a line of this one ("": none).
func stPolicy(t *testing.T, c stCombo, line string) string {
	t.Helper()
	lines := append([]string{}, c.lines...)
	if line != "" {
		lines = append(lines, line)
	}
	var rules []string
	if c.arbitrate {
		rules = arBoth
	}
	p := arPolicy(t, rules, lines...)
	if c.planned {
		p = ppAdd(t, p, ppOn)
	}
	return p
}

func stHome(t *testing.T, name string, c stCombo, line string) string {
	t.Helper()
	return arHome(t, name, stPolicy(t, c, line))
}

// stHashes is a line "<sha256>  <options>/<profile>/<file>" for each of criterion 1's files, with
// planned_protected_changes and arbitrate on, alone and with the two other options.
func stHashes(t *testing.T, line string) string {
	t.Helper()
	var out []string
	for _, c := range []stCombo{{"planned-arbitrate", nil, true, true}, stAll} {
		for _, name := range []string{"default", "gitlab"} {
			for f, text := range dsFiles(t, stHome(t, name, c, line)) {
				out = append(out, fmt.Sprintf("%x  %s/%s/%s", sha256.Sum256([]byte(text)), c.name, name, filepath.ToSlash(f)))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][64:] < out[j][64:] })
	return strings.Join(out, "\n") + "\n"
}

// --- Criterion 1 ----------------------------------------------------------------------------

func TestOwnerMaySkipTestsIsReadAsDecideOnSpec(t *testing.T) {
	offs := []string{"", stKey + ": false", stKey + ": null", stKey + ":", stKey + ": off"}
	hashes := filepath.Join("testdata", "before-123.sha256")
	if *update {
		dsWrite(t, hashes, stHashes(t, ""))
	}

	t.Run("AC1 — absent, false, null and no such rule are today's render, byte for byte", func(t *testing.T) {
		for _, c := range ppCombos {
			same := func(what, out string) {
				t.Helper()
				files := dsFiles(t, out)
				if len(files) != 14 {
					t.Errorf("%s, %s: %d files, want the 10 SOULs, FLOW.md, labels.yaml, automations.yaml and forge.json", c.name, what, len(files))
				}
				for f, got := range files {
					if want := ppFrozen(t, c.name, f); got != want {
						t.Errorf("%s, %s: %s is not today's\n%s", c.name, what, f, firstDiff(want, got))
					}
					for _, w := range []string{stKey, stVerb, "factory:no-tests", "No new automated test"} {
						if strings.Contains(got, w) {
							t.Errorf("%s, %s: %s holds %q", c.name, what, f, w)
						}
					}
				}
			}
			for _, off := range offs {
				same("the line "+off, stHome(t, "default", stCombo{name: c.name, lines: c.lines}, off))
			}
		}
		for what, policy := range map[string]string{"no product-go-no-go rule": "always:\n  - id: release\n    when: x\n", "an empty policy": ""} {
			for _, name := range []string{"default", "gitlab"} {
				for f, got := range dsFiles(t, arHome(t, name, policy)) {
					if want := read(t, "testdata", "golden", name, filepath.FromSlash(f)); got != want {
						t.Errorf("%s, %s: %s is not today's\n%s", name, what, f, firstDiff(want, got))
					}
				}
			}
		}
		out, _ := renderInto(t, project(t, "default"))
		for f, got := range dsFiles(t, out) {
			if want := ppFrozen(t, "none", f); got != want {
				t.Errorf("the template: %s is not today's\n%s", f, firstDiff(want, got))
			}
		}
	})

	t.Run("AC1 — off is today's render with planned_protected_changes and arbitrate on too", func(t *testing.T) {
		want := strings.Split(read(t, hashes), "\n")
		for _, off := range offs {
			got := strings.Split(stHashes(t, off), "\n")
			if len(got) != len(want) {
				t.Fatalf("%q: %d files, want %d", off, len(got), len(want))
			}
			for i := range got {
				if got[i] != want[i] {
					t.Errorf("%q: a file is not the one of before #123:\n%s, frozen as\n%s", off, got[i], want[i])
				}
			}
		}
		for _, name := range []string{"prefixed", "roles"} {
			for _, c := range stCombos {
				if d := dsDiffer(t, stHome(t, name, c, ""), stHome(t, name, c, stKey+": false")); len(d) != 0 {
					t.Errorf("%s, %s: false differs from no key in %v", name, c.name, d)
				}
			}
		}
	})

	t.Run("AC1 — true, yes, and two rules both true are on", func(t *testing.T) {
		on := stHome(t, "default", stNone, stOn)
		if len(dsDiffer(t, stHome(t, "default", stNone, ""), on)) == 0 {
			t.Fatal(stOn + " changes no file")
		}
		if d := dsDiffer(t, on, stHome(t, "default", stNone, stKey+": yes")); len(d) != 0 {
			t.Errorf("yes (YAML 1.1 true) differs from true in %v", d)
		}
		if d := dsDiffer(t, on, arHome(t, "default", stPolicy(t, stNone, stOn)+"\nmore:\n"+dsRuleID+"    "+stOn+"\n")); len(d) != 0 {
			t.Errorf("two rules both true differ from one in %v", d)
		}
		two := arHome(t, "default", stPolicy(t, stNone, stOn)+"\nmore:\n"+dsRuleID+"    "+dsOn+"\n")
		if d := dsDiffer(t, two, stHome(t, "default", stCombo{lines: []string{dsOn}}, stOn)); len(d) != 0 {
			t.Errorf("this key and decide_on_spec on two rules differ from both on one in %v", d)
		}
	})

	t.Run("AC1 — a bad value or place stops the render before it writes anything", func(t *testing.T) {
		second := func(line string) string { return "\nmore:\n" + dsRuleID + line }
		value := func(v string) string {
			return "render: policy.yaml: owner_may_skip_tests must be true or false, got " + v
		}
		const only = "render: policy.yaml: owner_may_skip_tests is only allowed on the rule product-go-no-go, found on 'release' in 'always'"
		const both = "render: policy.yaml: owner_may_skip_tests is set both on and off on two product-go-no-go rules: keep one"
		plain := stPolicy(t, stNone, "")
		earlier := stHome(t, "default", stNone, "")
		before := tree(t, earlier)
		for _, c := range []struct{ name, policy, want string }{
			{"'yes'", stPolicy(t, stNone, stKey+": 'yes'"), value("'yes'")},
			{"1", stPolicy(t, stNone, stKey+": 1"), value("1")},
			{"[true]", stPolicy(t, stNone, stKey+": [true]"), value("[True]")},
			{"'yes', the other options on", stPolicy(t, stAll, stKey+": 'yes'"), value("'yes'")},
			{"true on release", arAdd(t, plain, "release", stOn), only},
			{"false on release", arAdd(t, plain, "release", stKey+": false"), only},
			{"on release and on the rule", arAdd(t, stPolicy(t, stNone, stOn), "release", stOn), only},
			{"true on guard-violation", arAdd(t, plain, "guard-violation", stOn),
				"render: policy.yaml: owner_may_skip_tests is only allowed on the rule product-go-no-go, found on 'guard-violation' in 'process'"},
			{"true and false", stPolicy(t, stNone, stOn) + second("    "+stKey+": false\n"), both},
			{"true and null", stPolicy(t, stNone, stOn) + second("    "+stKey+":\n"), both},
			{"false and true", stPolicy(t, stNone, stKey+": false") + second("    "+stOn+"\n"), both},
			// The other keys keep their own messages.
			{"decide_on_spec 'yes', this one on", stPolicy(t, stCombo{lines: []string{"decide_on_spec: 'yes'"}}, stOn), "render: policy.yaml: decide_on_spec must be true or false, got 'yes'"},
			{"arbitrate 1, this one on", arAdd(t, stPolicy(t, stNone, stOn), arDispute, "arbitrate: 1"), "render: policy.yaml: arbitrate must be true or false, got 1"},
		} {
			out := filepath.Join(t.TempDir(), "home")
			if err := dsRenderInto(t, dsKit(t), "default", c.policy, out, goldenClone); err == nil || err.Error() != c.want {
				t.Errorf("%s: got  %v\nwant %s", c.name, err, c.want)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("%s: the home was created", c.name)
			}
			if err := dsRenderInto(t, dsKit(t), "default", c.policy, earlier, goldenClone); err == nil || !reflect.DeepEqual(tree(t, earlier), before) {
				t.Errorf("%s: a home rendered earlier changed, or no error (%v)", c.name, err)
				earlier = stHome(t, "default", stNone, "")
				before = tree(t, earlier)
			}
		}
	})

	t.Run("AC1 — the template names the key in a comment under the rule, off", func(t *testing.T) {
		tpl := read(t, kitDir(t), "templates", ".factory", "policy.yaml")
		rule := block(tpl, strings.TrimSuffix(dsRuleID, "\n"), "  - id: ") + "\n"
		if !strings.Contains(rule, "\n    # "+stOn+"\n") || strings.Count(tpl, stOn) != 1 {
			t.Fatalf("no line `    # %s` under the rule, or two:\n%s", stOn, rule)
		}
		out, _ := renderInto(t, project(t, "default"))
		if strings.Contains(read(t, out, "bots", "dev", "SOUL.md"), stVerb) {
			t.Errorf("a squad rendered from the template has the option on")
		}
		if d := dsDiffer(t, arHome(t, "default", strings.Replace(tpl, "# "+stOn, stOn, 1)), stHome(t, "default", stNone, stOn)); len(d) != 0 {
			t.Errorf("the template's line without its # differs from the key on in %v", d)
		}
	})

	t.Run("AC1 — on, only FLOW.md and six bots change, every placeholder is filled, FLOW.md gains one rule", func(t *testing.T) {
		for _, name := range []string{"default", "gitlab", "prefixed"} {
			want := []string{"FLOW.md"}
			for _, b := range stBots {
				if name == "prefixed" {
					b = "shop-" + b
				}
				want = append(want, "bots/"+b+"/SOUL.md")
			}
			for _, c := range stCombos {
				where := name + ", " + c.name
				off, on := stHome(t, name, c, ""), stHome(t, name, c, stOn)
				if got := dsDiffer(t, off, on); !reflect.DeepEqual(sortedCopy(got), sortedCopy(want)) {
					t.Errorf("%s: on changes %v, want %v", where, got, want)
				}
				for f, text := range tree(t, on) {
					if strings.Contains(text, "{{") {
						t.Errorf("%s: %s holds {{", where, f)
					}
				}
				stFlowRule(t, where, read(t, off, "FLOW.md"), read(t, on, "FLOW.md"))
			}
		}
	})
}

// stFlowRule fails unless on is off plus one numbered rule, which names the option, after every other
// one and with the number that follows the last.
func stFlowRule(t *testing.T, where, off, on string) {
	t.Helper()
	was := strings.Split(off, "\n")
	number := regexp.MustCompile(`^([0-9]+)\. `)
	var added []string
	i, last := 0, "0"
	for _, l := range strings.Split(on, "\n") {
		m := number.FindStringSubmatch(l)
		switch {
		case i < len(was) && l == was[i]:
			i++
			if m != nil {
				last = m[1]
				if len(added) > 0 {
					t.Errorf("%s: the new rule comes before the rule %.40q", where, l)
				}
			}
		case strings.TrimSpace(l) != "":
			added = append(added, l)
		}
	}
	if i != len(was) {
		t.Errorf("%s: FLOW.md lost or changed the line %q", where, was[i])
		return
	}
	rules := 0
	for _, l := range added {
		if number.MatchString(l) {
			rules++
		}
	}
	if rules != 1 || !number.MatchString(added[0]) {
		t.Errorf("%s: FLOW.md gains %d rules, want one: %q", where, rules, added)
		return
	}
	before, _ := strconv.Atoi(last)
	if got := number.FindStringSubmatch(added[0])[1]; got != strconv.Itoa(before+1) {
		t.Errorf("%s: the new rule is number %s, after rule %s", where, got, last)
	}
	mentions(t, where+": the new rule", strings.Join(added, "\n"), "`"+stKey, `\btests?\b`)
}

// --- Criteria 2 and 5 to 10 -----------------------------------------------------------------

// stSquad is a reference profile rendered with the option off and on, the other options as combo
// says: the SOUL of each of the six bots, and what the option adds to it.
type stSquad struct {
	rendered
	where        string
	combo        stCombo
	off, on, add map[string]string
}

func stSquads(t *testing.T) []stSquad {
	t.Helper()
	var all []stSquad
	for _, p := range []struct{ name, repo, prefix string }{{"default", "your-org/your-repo", ""}, {"gitlab", "acme/platform/shop", ""}, {"prefixed", "acme/shop", "shop-"}} {
		for _, c := range []stCombo{stNone, stAll} {
			s := stSquad{rendered: rendered{name: p.name, repo: p.repo, home: goldenHome}, where: p.name + ", options " + c.name, combo: c,
				off: map[string]string{}, on: map[string]string{}, add: map[string]string{}}
			off, on := stHome(t, p.name, c, ""), stHome(t, p.name, c, stOn)
			for _, b := range stBots {
				s.off[b], s.on[b] = read(t, off, "bots", p.prefix+b, "SOUL.md"), read(t, on, "bots", p.prefix+b, "SOUL.md")
				s.add[b] = stAdded(s.off[b], s.on[b])
			}
			all = append(all, s)
		}
	}
	return all
}

// stAdded is dsAdded without the long sentences off already has: what the option adds to a SOUL, also
// where it adds to a paragraph of today.
func stAdded(off, on string) string {
	end := regexp.MustCompile(`([.:;]) `)
	var out []string
	for _, l := range strings.Split(dsAdded(off, on), "\n") {
		kept := []string{}
		for _, s := range strings.Split(end.ReplaceAllString(l, "$1\n"), "\n") {
			if len(s) < 40 || !strings.Contains(off, s) {
				kept = append(kept, s)
			}
		}
		out = append(out, strings.Join(kept, " "))
	}
	return strings.Join(out, "\n")
}

// eachOf runs test on what the option adds to these bots, in every squad.
func eachOf(t *testing.T, squads []stSquad, bots []string, test func(t *testing.T, s stSquad, bot, where, add string)) {
	t.Helper()
	for _, s := range squads {
		for _, b := range bots {
			test(t, s, b, s.where+": "+b+"'s new text", s.add[b])
		}
	}
}

func (s stSquad) labels(rest string) string { return "`" + s.cmd("issue-labels", rest) + "`" }

// Patterns that several tests use.
const (
	stExit5  = `\bexit(s|ed|ing)?( code)?( with)? 5\b`
	stExit1  = `\bexit(s|ed|ing)?( code)?( with)? 1\b`
	stNot    = `\b(no|not|never|nothing|none|neither|nor|without|cannot)\b`
	stQuotes = `\bquot(e|es|ing)\b`
	stSame   = "`(ask|go) <[AB]>`"
)

func TestOwnerMaySkipTestsTheVerbIsWhole(t *testing.T) {
	squads := stSquads(t)
	t.Run("AC5, AC6, AC7, AC9 — the four bots run the verb, with all its arguments", func(t *testing.T) {
		for _, s := range squads {
			whole := regexp.MustCompile("^" + regexp.QuoteMeta(s.cmd(stVerb, "<pr> --issue ")) + "<[nt]>" + regexp.QuoteMeta(" --clone "+goldenClone) + "$")
			for _, b := range stBots {
				n := 0
				for _, c := range s.commands(s.on[b]) {
					if strings.HasPrefix(c, s.forge()+stVerb) {
						n++
						if !whole.MatchString(c) {
							t.Errorf("%s: %s runs %q", s.where, b, c)
						}
					}
				}
				if n == 0 && slices.Contains(stRunners, b) {
					t.Errorf("%s: %s never runs %s", s.where, b, stVerb)
				}
			}
		}
	})
	t.Run("AC1, AC3 — no direct forge call, no lock taken, no human label, no other forge's name, no other way to read comments", func(t *testing.T) {
		human := regexp.MustCompile("--add [^ `\n]*human:(go|no-go)")
		eachOf(t, squads, stBots, func(t *testing.T, s stSquad, bot, where, add string) {
			if strings.TrimSpace(add) == "" {
				t.Errorf("%s: it is empty", where)
			}
			for _, l := range strings.Split(add, "\n") {
				if directForgeCall.MatchString(l) || takesLock.MatchString(l) || human.MatchString(l) || s.name == "gitlab" && strings.Contains(l, "GitHub") {
					t.Errorf("%s says: %s", where, l)
				}
			}
			if hits := commentReads(add); len(hits) != 0 {
				t.Errorf("%s reads comments another way: %q", where, hits)
			}
		})
	})
	t.Run("AC8 — on exit 1, a bot runs the verb once more, then removes only its lock and says so in Orca", func(t *testing.T) {
		eachOf(t, squads, stRunners, func(t *testing.T, s stSquad, bot, where, add string) {
			mentions(t, where, add, stExit1, `\bonce more\b|\bagain\b|\bsecond (time|one)\b|\btwice\b`, `\block\b`, `\bOrca\b`, `\bends? the run\b|\bthe run ends\b|\bstop\b`)
			if !regexp.MustCompile("`" + regexp.QuoteMeta(s.cmd("issue-labels", "")) + "<[nt]> --remove factory:in-progress`").MatchString(add) {
				t.Errorf("%s: no command that removes only the lock", where)
			}
		})
	})
}

func TestOwnerMaySkipTestsTheSpecDeclares(t *testing.T) {
	squads := stSquads(t)
	each := func(t *testing.T, test func(t *testing.T, s stSquad, where, add string)) {
		eachOf(t, squads, []string{"spec"}, func(t *testing.T, s stSquad, _, where, add string) { test(t, s, where, add) })
	}
	t.Run("AC2 — the section's form, after the two others", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			var lines []string
			for _, l := range strings.Split(s.on["spec"], "\n") {
				lines = append(lines, strings.TrimSpace(l))
			}
			title := slices.Index(lines, stTitle)
			if title < 0 {
				t.Errorf("%s: no line %q", where, stTitle)
				return
			}
			for i, l := range lines {
				after := strings.HasPrefix(l, "- **Existing checks changed**") || strings.HasPrefix(l, "- **Protected files**")
				if after && i > title {
					t.Errorf("%s: %.30q comes after the new section", where, l)
				}
				if strings.HasPrefix(l, "- **Technical impact**") && i < title {
					t.Errorf("%s: the new section comes after %.30q", where, l)
				}
			}
			next := title + 1
			for _, form := range []string{`^Reason: \S`, "^- Criterion \\S+: CI check `[^`]+`$", "^- Criterion \\S+: command, reaches the network$", "^`{3,}$", "^- Criterion \\S+: command$", "^`{3,}$"} {
				i := slices.IndexFunc(lines[next:], regexp.MustCompile(form).MatchString)
				if i < 0 || i > 12 {
					t.Errorf("%s: the form of the section has no line %s after the ones before it", where, form)
					return
				}
				next += i + 1
			}
		})
	})
	t.Run("AC2 — what a command is, and its limits", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, `\b(3|three) or more backticks\b|\bat least (3|three) backticks\b`, `\bsame (line|fence)\b`, `\broot\b`, `\bworktree\b`, `\bexits? (with )?(code )?0\b`, `\breaches? the network\b`,
				`\b(no|never|not|without)\b.{0,40}\bsecrets?\b`, `\btemporary (folder|directory)\b`, `\bcaches?\b`, `\bdownloads?\b`)
		})
	})
	t.Run("AC2 — only when no criterion can be tested: a topic where only some can declares nothing", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, `\bno\b\W{0,4}criteri(on|a)\b`, "\\bsome\\b.{0,80}\\b(criteria|criterion|tested)\\b", "\\b(declares? nothing|no (such )?section|nothing is declared|without (the|this) section|leaves? (it|the section) out)\\b",
				"\\bthrough tests\\b|\\b(to|by) (the )?tests\\b|`factory:ready-for-tests`")
		})
	})
	t.Run("AC8 — on a Go to a check that cannot be run, spec corrects or removes the declaration, outside spec-rounds", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, `\bdeclared checks? cannot be run\b`, `\b(correct|fix)(s|ed)?\b`, `\bremoves?d?\b`)
			says(t, where, add, "that it is not a round of spec-rounds", "`spec-rounds`|\\brounds?\\b", stNot)
		})
	})
}

func TestOwnerMaySkipTestsSpecReviewChallenges(t *testing.T) {
	squads := stSquads(t)
	each := func(t *testing.T, test func(t *testing.T, s stSquad, where, add string)) {
		eachOf(t, squads, []string{"spec-review"}, func(t *testing.T, s stSquad, _, where, add string) { test(t, s, where, add) })
	}
	t.Run("AC5 — each output of the verb has its action", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, `\b(every|each) spec\b|\balways\b`, "`ask\\b", "`go\\b", "`tests\\b")
			says(t, where, add, "that none is today's check", "`none`", `\btestability\b|\btoday\b|\busual\b|\bpoint 2\b|\bas (it is|written|above)\b|\bnothing\b`)
			says(t, where, add, "that exit 5 is Changes requested, quoting each reason", stExit5, `\bChanges requested\b`, stQuotes)
		})
	})
	t.Run("AC5 — what makes a valid declaration not good enough", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, `\btest\b.{0,20}\b(could|can)\b.{0,20}\bcover\b|\b(could|can) be (covered|tested|checked)\b|\bcoverable\b`, `\bnam(e|es|ing)\b`, `\b(not|never) prove\b|\bproves? (nothing|its|the)\b`,
				`\bpass(es)?\b.{0,40}\bwithout\b.{0,20}\bchange\b`, `\bguard`, `\bsecrets?\b`, `\bnetwork\b`, `\bscript\b`, "`main`|\\bmain\\b")
			says(t, where, add, "that a criterion with a declared check is otherwise no testability point", `\bdeclared (check|declaration)\b|\bcheck\b.{0,20}\bdeclared\b`, stNot, `\btestability\b`)
		})
	})
}

func TestOwnerMaySkipTestsTheGate(t *testing.T) {
	squads := stSquads(t)
	const gate, relay, release = "**Input 1", "**Input 2", "**The release Go, after review.**"
	part := func(t *testing.T, s stSquad, start, end string) (where, add string) {
		t.Helper()
		where = s.where + ": the gatekeeper's " + strings.Trim(start, "*")
		return where, stAdded(s.off["gatekeeper"], cutAt(t, where, s.on["gatekeeper"], start, end))
	}
	t.Run("AC6 — the verb runs at the gate, and a declaration is always asked", func(t *testing.T) {
		for _, s := range squads {
			where, add := part(t, s, gate, relay)
			hasAll(t, where, add, "`"+s.cmd(stVerb, "<pr> --issue <n> --clone "+goldenClone)+"`", stLine, stAsk)
			mentions(t, where, add, "`none`", "`tests\\b", stExit5, stQuotes, "`ask <B>`", "`go <B>`", `\balways\b`, "`product-go-no-go`", `\bone question\b|\bsame question\b|\bone "Needs a human"`)
			says(t, where, add, "that the line comes after Context", regexp.QuoteMeta(stLine[:27]), `\bContext\b`)
			says(t, where, add, "that the marker follows factory:next=factory:ready-for-tests", regexp.QuoteMeta(stAsk), `factory:next`)
			if !strings.Contains(add, "factory:ready-for-tests") {
				t.Errorf("%s: the question's factory:next is not named", where)
			}
		}
	})
	t.Run("AC6 — the question's line is alone on its line", func(t *testing.T) {
		for _, s := range squads {
			found := false
			for _, l := range strings.Split(s.on["gatekeeper"], "\n") {
				found = found || strings.TrimSpace(l) == stLine || strings.Contains(l, "`"+stLine+"`")
			}
			if !found {
				t.Errorf("%s: the gatekeeper has no line, or code, that is exactly %s", s.where, stLine)
			}
		}
	})
	t.Run("AC6 — nothing stands in for that Go, and Spec Go holds is never posted", func(t *testing.T) {
		for _, s := range squads {
			where, add := part(t, s, gate, relay)
			mentions(t, where, add, `\bintake\b`, `\bsplit\b`, "`factory:spec-go`", stNot+`.{0,80}\bSpec Go holds\b|\bSpec Go holds\b.{0,60}`+stNot)
		}
	})
	t.Run("AC6 — If human:go says that the topic goes straight to dev without a new test", func(t *testing.T) {
		for _, s := range squads {
			where, add := part(t, s, gate, relay)
			says(t, where, add, "what a Go does", `\bIf .{0,3}human:go\b`, `\bdev\b`, `\b(no|without( a| any)?) new (automated )?tests?\b`)
		}
	})
	t.Run("AC6 — the relay runs the verb again before the label command", func(t *testing.T) {
		for _, s := range squads {
			where, add := part(t, s, relay, release)
			hasAll(t, where, add, stGo)
			if !regexp.MustCompile("`" + regexp.QuoteMeta(s.cmd(stVerb, "<pr> --issue ")) + "<[nt]>" + regexp.QuoteMeta(" --clone "+goldenClone) + "`").MatchString(add) {
				t.Errorf("%s: it does not run the verb", where)
			}
			mentions(t, where, add, "`human:go`", `factory:no-tests-ask blob=<A>`, `\bagain\b`, `\bbefore\b.{0,10}\blabel command\b`, "`ask <A>`", "`go <A>`")
			says(t, where, add, "that ready-for-dev replaces a factory:next of ready-for-tests", "`factory:ready-for-dev`", "factory:ready-for-tests", `\breplac|\binstead\b|\bnot\b`)
			mentions(t, where, add, `\b(any|every) other (output|case|answer)\b|\banything else\b|\botherwise\b`, stNot+`.{0,60}\b(such )?(line|marker)\b|`+stNot+".{0,20}`(<!-- )?factory:no-tests-go", `\bwhy\b|\breason\b`)
			says(t, where, add, "that a refused Go sends factory:ready-for-tests back to the gate", "`factory:gate`", "factory:ready-for-tests")
			mentions(t, where, add, `\bany other .{0,20}\b(next|label)\b.{0,60}\bas (written|it is)\b|\bas (written|it is)\b`)
		}
	})
	t.Run("AC6 — with the other options, one relay comment and one label command, where the gate wins", func(t *testing.T) {
		for _, s := range squads {
			if s.combo.name != stAll.name {
				continue
			}
			where, add := part(t, s, relay, release)
			mentions(t, where, add, `\bone relay comment\b`, `\bone label command\b`, `\bown check\b|\bits check\b`)
			says(t, where, add, "that factory:gate wins over factory:ready-for-dev", "`factory:gate`", `\bwins?\b|\bover\b`, "`factory:ready-for-dev`|\\bany other\\b")
		}
	})
	t.Run("AC6 — the other decisions, the release Go and the locks do not change", func(t *testing.T) {
		for _, s := range squads {
			for _, x := range [][2]string{{"- `human:no-go`: comment the decision", release}, {release, "**Input 3"}, {"**Input 3", "**Input 4"}, {"**Input 4", "**My escalations"}} {
				a, b := block(s.off["gatekeeper"], x[0], x[1]), block(s.on["gatekeeper"], x[0], x[1])
				if a == "" || a != b {
					t.Errorf("%s: %q changed\n%s", s.where, x[0], firstDiff(a, b))
				}
			}
		}
	})
}

func TestOwnerMaySkipTestsDev(t *testing.T) {
	squads := stSquads(t)
	each := func(t *testing.T, test func(t *testing.T, s stSquad, where, add string)) {
		eachOf(t, squads, []string{"dev"}, func(t *testing.T, s stSquad, _, where, add string) { test(t, s, where, add) })
	}
	t.Run("AC7 — the verb runs first, and each first line has its action", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			hasAll(t, where, add, "`"+s.cmd(stVerb, "<pr> --issue <n> --clone "+goldenClone)+"`")
			mentions(t, where, add, `\bbefore any (change|other|work)\b|\bbefore (you change|anything|step 1|you start)\b|\bfirst\b`, "`none`", "`go <B>`", "`tests <B>`", "`ask <B>`", "`factory-guard`|\\bRed\\b|\\btests commit\\b")
			says(t, where, add, "that under go there is no tests commit and no Red phase", "`go\\b|\\bRed\\b", `\btests commit\b|\bcommit of tests\b|Factory-Role: tests`, `\bRed\b`, stNot)
			mentions(t, where, add, `\bexisting tests?\b.{0,40}\bpass\b|\bpass\b.{0,40}\bexisting tests?\b`)
		})
	})
	t.Run("AC7 — ask changes nothing, runs nothing and asks the owner", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			hasAll(t, where, add, stLine, stAsk, "factory:next=factory:ready-for-dev")
			mentions(t, where, add, "`product-go-no-go`|\\*\\*Rule:\\*\\* product-go-no-go", `\bNeeds a human\b`)
			says(t, where, add, "that with ask it changes and runs nothing", "`ask <B>`", stNot)
		})
	})
	t.Run("AC7 — last, before cr-ready, the verb again and each command once on the commit handed over", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			step := collapse(cutAt(t, s.where+": dev", s.on["dev"], "4. ", "**What I don't do"))
			ready := strings.Index(step, "forge cr-ready ")
			before := regexp.MustCompile(`(?i)\bdeclared checks?\b|` + stVerb).FindStringIndex(step)
			if ready < 0 || before == nil || before[0] > ready {
				t.Errorf("%s: step 4 does not name the declared checks before cr-ready: %.300s", s.where, step)
			}
			if s.combo.planned {
				if p := strings.Index(step, "cr-protected"); p < 0 || before == nil || p > before[0] {
					t.Errorf("%s: step 4 names cr-protected at %d, want it before the declared checks", s.where, p)
				}
			}
			mentions(t, where, add, "`?cr-ready`?", `\bCI (is )?green\b|\bgreen CI\b`, "`<H>`", `\bonce\b`, `\bagain\b`, `\bnew head\b|\bhead (that )?(changes|moves|moved)\b|\bnew commit\b`, `\bnew comment\b|\bpost (it|this|the comment) again\b|\banother comment\b`)
			says(t, where, add, "that it goes on only when every check passed and every command exited 0", "`?\\bpassed\\b`?", `\bexit(s|ed)?( with)?( code)? 0\b`, `\b(only|every|each|all)\b`)
		})
	})
	t.Run("AC7 — the comment is the spec's", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			arTemplate(t, where, s.on["dev"],
				"### 🛠️ dev — Declared checks",
				"**Commit:** `<H>`  ·  **Spec:** `<B>`",
				"",
				"| Criterion | Check | Result |",
				"|---|---|---|",
				arRe(`\| .+ \| .*CI check `+"`.+`"+`.* \| .+ \|`),
				arRe(`\| .+ \| .*command.*lines .+ to .+ of the spec.* \| .*exit.* \|`))
			mentions(t, where, add, `\b(last|final) 100 lines\b|\b100 last lines\b`, `\bcut\b|\btruncated\b|\bshortened\b`, "`?<!--`?", stNot+`.{0,40}\bsecrets?\b`)
		})
	})
	t.Run("AC7 — a declared check that fails is work, and its escalation goes to the owner", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, "`dev-attempts`")
			if s.combo.arbitrate {
				says(t, where, add, "that under go the dev-attempts escalation goes to the owner without an arbitration", "`dev-attempts`", `\barbitrat`, stNot, `\bowner\b|\bAlex\b`)
			}
		})
	})
}

// stBlock is criterion 8's command in a SOUL, alone on its line in a fenced block.
func stBlock(t *testing.T, where, soul string) string {
	t.Helper()
	lines, n, found := strings.Split(soul, "\n"), 0, ""
	for i, l := range lines {
		if !strings.Contains(l, "git cat-file blob <B>") && !strings.Contains(l, "bash -euo pipefail") {
			continue
		}
		if n++; i > 0 && i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i-1]), "```") && strings.TrimSpace(lines[i+1]) == "```" {
			found = strings.TrimSpace(l)
		}
	}
	if n != 1 || found == "" {
		t.Errorf("%s: %d lines hold the command, want one, alone in a fenced block", where, n)
	}
	return found
}

func TestOwnerMaySkipTestsOnlyTheApprovedTextRuns(t *testing.T) {
	squads := stSquads(t)
	runners := []string{"dev", "review"}
	t.Run("AC8 — dev and review hold one command block, the same", func(t *testing.T) {
		for _, s := range squads {
			for _, b := range runners {
				if got := stBlock(t, s.where+": "+b, s.on[b]); got != stCommand {
					t.Errorf("%s: %s's block is\n%s\nwant\n%s", s.where, b, got, stCommand)
				}
			}
		}
	})

	// The block, as rendered, run in a repo whose spec is edited in the worktree.
	command := stBlock(t, "dev", squads[0].on["dev"])
	if command != stBlock(t, "review", squads[0].on["review"]) {
		t.Fatal("dev and review do not hold the same block")
	}
	spec := []string{"# Spec", // 1
		"echo one >>ran", "echo two >>ran", // 2, 3
		"false", "echo after >>ran", // 4, 5
		"false | true", "echo after >>ran", // 6, 7
		"cat >stdin; echo done >>ran",      // 8
		`printf '%s' "$NOT_SET_AT_ALL"`,    // 9
		"", `x="  a  \n $(echo 'b  c') *"`, // 10, 11
		`printf '%s' "$x" >ran`,                             // 12
		"exit 7",                                            // 13
		"if true; then", "\techo $((1 + 1)) $# $0 >ran; fi", // 14, 15
		"", "  "} // 16, 17
	g := repo{t, t.TempDir()}
	g.git("init", "-q")
	g.write("specs/7-a.md", strings.Join(spec, "\n")+"\n")
	g.commit("spec")
	blob := g.git("rev-parse", "HEAD:specs/7-a.md")
	g.write("specs/7-a.md", strings.Repeat("echo edited >>ran\n", 20))
	g.commit("the spec changes")
	g.write("specs/7-a.md", strings.Repeat("echo worktree >>ran\n", 20))
	exec1 := func(t *testing.T, blob string, a, b int) (int, string) {
		t.Helper()
		if command == "" {
			t.Fatal("no block to run")
		}
		os.Remove(filepath.Join(g.dir, "ran"))
		script := strings.NewReplacer("<B>", blob, "<a>", strconv.Itoa(a), "<b>", strconv.Itoa(b)).Replace(command)
		cmd := exec.Command("bash", "-c", script)
		cmd.Dir, cmd.Stdin = g.dir, strings.NewReader("typed\n")
		out, err := cmd.CombinedOutput()
		if e, ok := err.(*exec.ExitError); ok {
			return e.ExitCode(), g.read("ran")
		} else if err != nil {
			t.Fatalf("%s: %v\n%s", script, err, out)
		}
		return 0, g.read("ran")
	}
	for _, c := range []struct {
		name string
		a, b int
		rc   int // -1: anything but 0
		ran  string
	}{
		{"the lines of the approved text, and nothing else", 2, 3, 0, "one\ntwo\n"},
		{"one line", 3, 3, 0, "two\n"},
		{"its own exit code", 13, 13, 7, ""},
		{"a line that fails stops it", 4, 5, 1, ""},
		{"a command that fails in a pipe", 6, 7, 1, ""},
		{"nothing is read from the terminal", 8, 8, 0, "done\n"},
		{"a variable that is not set", 9, 9, -1, ""},
		{"quotes, spaces and stars as they are", 10, 12, 0, `  a  \n b  c *`},
		{"a command on two lines", 14, 15, 0, "2 0 bash\n"},
		{"lines the file does not have", 40, 41, -1, ""},
		{"blank lines alone", 16, 16, -1, ""},
	} {
		t.Run("AC8 — the block runs "+c.name, func(t *testing.T) {
			rc, ran := exec1(t, blob, c.a, c.b)
			if (c.rc >= 0 && rc != c.rc) || (c.rc < 0 && rc == 0) || ran != c.ran {
				t.Errorf("exit %d, ran %q, want exit %d (-1: not 0) and %q", rc, ran, c.rc, c.ran)
			}
		})
	}
	t.Run("AC8 — a blob the clone does not have runs nothing, and does not exit 0", func(t *testing.T) {
		if rc, ran := exec1(t, strings.Repeat("0a", 20), 2, 3); rc == 0 || ran != "" {
			t.Errorf("exit %d, ran %q", rc, ran)
		}
	})

	t.Run("AC8 — no other command is run, retyped or committed", func(t *testing.T) {
		eachOf(t, squads, runners, func(t *testing.T, s stSquad, bot, where, add string) {
			mentions(t, where, add, `\bissue\b.{0,60}\bcomments?\b`, `\b(PR|pull request)('s)? (body|description)\b`, stNot+`.{0,120}\bGo\b`, `\b(never|not|nor)\b.{0,60}\bretype|\bretyped?\b.{0,40}\b(never|not)\b|\b(never|not|nor)\b.{0,80}\bretyped\b`, `\bcorrect`,
				`\b(never|not|nor|nothing)\b.{0,100}\bcommit|\bcommit(ted)?\b.{0,20}\bnever\b`)
			says(t, where, add, "that a command is read before it is run", `\bread\b`, `\bbefore\b`, `\bruns?\b`)
			mentions(t, where, add, `\bsecrets?\b`, `\bsend`, `\bnetwork\b`)
		})
	})
	t.Run("AC8 — a check that cannot be run goes to the owner, then to spec", func(t *testing.T) {
		eachOf(t, squads, runners, func(t *testing.T, s stSquad, bot, where, add string) {
			hasAll(t, where, add, stCannot, "factory:next=factory:spec-changes")
			mentions(t, where, add, `\bNeeds a human\b`, "`?\\bskipped\\b`?", `\b(never|cannot|can't|can not) pass\b`)
		})
		for _, s := range squads {
			mentions(t, s.where+": dev's new text", s.add["dev"], stExit5)
		}
	})
}

func TestOwnerMaySkipTestsReview(t *testing.T) {
	squads := stSquads(t)
	each := func(t *testing.T, test func(t *testing.T, s stSquad, where, add string)) {
		eachOf(t, squads, []string{"review"}, func(t *testing.T, s stSquad, _, where, add string) { test(t, s, where, add) })
	}
	t.Run("AC9 — ask or exit 5: no verdict, back to dev", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			hasAll(t, where, add, "`"+s.cmd(stVerb, "<pr> --issue <n> --clone "+goldenClone)+"`", s.labels("<n> --remove factory:in-review,factory:in-progress --add factory:ready-for-dev"))
			mentions(t, where, add, "`none`", "`ask\\b", stExit5, `\bno verdict\b|\b(not|never|without)\b.{0,30}\bverdict\b`, stQuotes)
			says(t, where, add, "that it is not a round of review-rounds", "`review-rounds`", stNot)
		})
	})
	t.Run("AC9 — go or tests: it runs every command itself, in a worker that changes and pushes nothing", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, "`go\\b", "`tests\\b", "`<H>`", `\bworker\b.{0,80}\bchanges? and push(es)? nothing\b|\bworker\b.{0,80}\b(no|not|never|nothing|neither)\b.{0,30}\b(change|push)`)
			hasAll(t, where, s.on["review"], "### 🔍 review — Declared checks", "**Commit:** `<H>`  ·  **Spec:** `<B>`", "| Criterion | Check | Result |")
		})
	})
	t.Run("AC9 — a declared check covers its criterion, and no tests commit is no finding", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, `\bdeclared check\b.{0,60}\bcover|\bcover(s|ed)?\b.{0,60}\bdeclared check\b`, `\b(tests|test) commit\b`, `\b(no|not a|neither|never a) finding\b|\bnot findings\b|\bneither\b.{0,80}\bfinding\b`)
		})
	})
	t.Run("AC9 — never Ready without every check, and dev's comment on this commit and this spec", func(t *testing.T) {
		each(t, func(t *testing.T, s stSquad, where, add string) {
			mentions(t, where, add, `\b(never|not)\b.{0,30}\bReady\b`, "`?\\bpassed\\b`?", `\bexit(s|ed)?( with)?( code)? 0\b`, `\bFixes needed\b`, `\btrusted\b`, `\bdev — Declared checks\b`, `\bfresh context\b`)
			says(t, where, add, "that dev's comment names both the commit and the spec", `\bDeclared checks\b`, "`<H>`", "`<B>`")
		})
	})
}

func TestOwnerMaySkipTestsTheWayBack(t *testing.T) {
	squads := stSquads(t)
	both := map[string]string{"dev": "factory:ready-for-dev", "review": "factory:in-review"}
	t.Run("AC10 — the comment is the spec's, then the hand-over to tests in one command", func(t *testing.T) {
		eachOf(t, squads, []string{"dev", "review"}, func(t *testing.T, s stSquad, bot, where, add string) {
			arTemplate(t, where, s.on[bot],
				arRe(`### (<emoji>|\S+) (<name>|\S+) — Back to tests`),
				arRe(`\*\*Beyond the approved declaration:\*\* <.+>`),
				arRe(`\*\*Criteria to test:\*\* <.+>`),
				"",
				stOver)
			hand := regexp.MustCompile("`" + regexp.QuoteMeta(s.cmd("issue-labels", "<n> --remove ")) + "(<[^>]+>|" + both[bot] + "),factory:in-progress --add factory:ready-for-tests`")
			if !hand.MatchString(s.on[bot]) {
				t.Errorf("%s: no hand-over to factory:ready-for-tests in one command", where)
			}
			mentions(t, where, add, `\bbehaviours?\b.{0,40}\btests?\b`, "`go\\b", "`factory:ready-for-tests`|--add factory:ready-for-tests")
		})
	})
	t.Run("AC10 — it asks the owner nothing, and is no round of review-rounds", func(t *testing.T) {
		eachOf(t, squads, []string{"dev", "review"}, func(t *testing.T, s stSquad, bot, where, add string) {
			mentions(t, where, add, `\bask(s|ing)?\b.{0,30}\bnothing\b|\b(no|not|never|without)\b.{0,30}\b(question|ask(s|ing)?)\b|\bnothing (is )?asked\b`)
		})
		for _, s := range squads {
			says(t, s.where+": review's new text", s.add["review"], "that the way back is no round", `\brounds?\b|`+"`review-rounds`", stNot)
			mentions(t, s.where+": dev's new text", s.add["dev"], `\bbefore\b.{0,40}\bpush`)
		}
	})
	t.Run("AC10 — it happens once: under tests, a missing test is handled as today", func(t *testing.T) {
		eachOf(t, squads, []string{"dev", "review"}, func(t *testing.T, s stSquad, bot, where, add string) {
			mentions(t, where, add, "`tests\\b", `\bonce\b|\bsecond time\b|\bas (today|usual)\b|\btwice\b`)
		})
	})
	t.Run("AC10 — tests writes for the criteria listed, and the rest keep their check", func(t *testing.T) {
		eachOf(t, squads, []string{"tests"}, func(t *testing.T, s stSquad, _, where, add string) {
			mentions(t, where, add, `\bBack to tests\b|factory:no-tests-over`, `\b(each|every) criterion\b`, `\bdeclared checks?\b`)
			says(t, where, add, "that a criterion that keeps its declared check is no disagreement", "`disagreement`", stNot, `\bdeclared\b|\bchecks?\b`)
		})
	})
	t.Run("AC10 — the Red phase is proved at the merge base, in a temporary worktree", func(t *testing.T) {
		eachOf(t, squads, []string{"tests"}, func(t *testing.T, s stSquad, _, where, add string) {
			mentions(t, where, add, `\bRed\b`, `\btemporary worktree\b|\bworktree\b.{0,20}\btemporary\b`, `\bmerge[- ]base\b`, `\b(only|just|nothing but)\b.{0,30}\btest files?\b|\btest files?\b.{0,20}\b(only|alone)\b`,
				`\b(no|never|not)\b.{0,40}\btests?\b.{0,40}\b(refers?|names?|depends?|reads?|mentions?)\b|\btests?\b.{0,20}\bnever\b`)
		})
	})
	t.Run("AC10 — an update from main under go is only the update", func(t *testing.T) {
		eachOf(t, squads, []string{"tests"}, func(t *testing.T, s stSquad, _, where, add string) {
			says(t, where, add, "that a hand-off of an update gets no test and no table", "\\bupdate\\b|`factory:update`", `\b(no|not|nothing|without|only)\b`, `\btable\b`, "`factory:ready-for-dev`|\\bback to dev\\b|\\bdev\\b")
		})
	})
	t.Run("AC10 — any other topic, go and ask included, gets tests' usual work", func(t *testing.T) {
		eachOf(t, squads, []string{"tests"}, func(t *testing.T, s stSquad, _, where, add string) {
			mentions(t, where, add, "`go\\b", "`ask\\b", `\busual\b|\bas (today|always|written)\b|\bsteps? 1\b`)
		})
	})
	t.Run("AC10 — only the gatekeeper's relay posts factory:no-tests-go", func(t *testing.T) {
		never := regexp.MustCompile(`(?i)\b(never|not|no|only|nor)\b`)
		for _, s := range squads {
			posts := 0
			for _, b := range stBots {
				soul := s.on[b]
				if b == "gatekeeper" {
					relay := cutAt(t, s.where, soul, "**Input 2", "**The release Go, after review.**")
					posts += strings.Count(relay, stGo)
					soul = strings.Replace(soul, relay, "", 1)
				}
				for _, u := range units(soul) {
					if strings.Contains(u, "<!-- factory:no-tests-go") || strings.Contains(u, "factory:no-tests-go") && !never.MatchString(u) {
						t.Errorf("%s: %s may post the Go's marker: %s", s.where, b, u)
					}
				}
			}
			if posts == 0 {
				t.Errorf("%s: the relay never writes %s", s.where, stGo)
			}
		}
	})
}

// --- Criterion 11 ---------------------------------------------------------------------------

func TestTheDocumentsTellOwnerMaySkipTests(t *testing.T) {
	kit := kitDir(t)
	doc := func(path ...string) string { return read(t, append([]string{kit, "docs"}, path...)...) }
	const option = "`" + stKey
	t.Run("AC11 — docs/configuration.md describes the option next to the others", func(t *testing.T) {
		// A section is a title and its text, up to the next title outside a fenced block: the example
		// of a declaration starts with a title too.
		section, chapter, title, fence := map[string]string{}, "", "", ""
		for _, l := range strings.Split(doc("configuration.md"), "\n") {
			mark := regexp.MustCompile("^\\s*(`{3,})").FindStringSubmatch(l)
			switch {
			case mark != nil && fence == "":
				fence = mark[1]
			case mark != nil && len(mark[1]) >= len(fence) && strings.TrimSpace(l) == mark[1]:
				fence = ""
			case fence == "" && strings.HasPrefix(l, "#"):
				title = l
				if strings.HasPrefix(l, "## ") {
					chapter = l
				}
			}
			if chapter == "## The policy" {
				section[title] += l + "\n"
			}
		}
		if list := section["## The policy"]; !strings.Contains(list, "- `decide_on_spec: true`") || !strings.Contains(list, option) {
			t.Fatalf("The policy does not name %s` next to the others", option)
		}
		found := ""
		for title, text := range section {
			if strings.HasPrefix(title, "###") && strings.Contains(text, stKey) && strings.Contains(text, stTitle) {
				found = text
			}
		}
		if found == "" {
			t.Fatalf("no section of The policy names %s and shows the title %q", stKey, stTitle)
		}
		const where = "docs/configuration.md, the section on the option"
		hasAll(t, where, found, "Reason: ", ": CI check `", ": command", "reaches the network", "- Criterion ")
		mentions(t, where, found, `\b(every|each) criterion\b`, `\bGo\b`, `\basks?(ed)? (you )?again\b|\bnew Go\b`, `\bserver\b`, `\brights?\b|\bpermissions?\b`, `\balready runs?\b|\bmust run\b|\bruns? already\b`, `\bPR\b|\bpull request\b`,
			`\b(back|returns?) to tests\b|\bgoes back\b`, `\bonce\b`, `\bturn(ing|ed)?\b.{0,20}\boff\b`, `\bfinish|\bend\b|\bunder way\b|\brelease[ds]?\b`)
	})
	t.Run("AC11 — how-it-works and the six bots' pages name the option", func(t *testing.T) {
		pages := [][]string{{"how-it-works.md"}}
		for _, b := range stBots {
			pages = append(pages, []string{"bots", b + ".md"})
		}
		for _, p := range pages {
			if !strings.Contains(doc(p...), stKey) {
				t.Errorf("docs/%s does not name `%s`", strings.Join(p, "/"), stKey)
			}
		}
	})
	// A release moves the entry under its version: the section that links #123 is the one read.
	t.Run("AC11 — CHANGELOG.md has an entry", func(t *testing.T) {
		for _, sec := range strings.Split(read(t, kit, "CHANGELOG.md"), "\n## ") {
			if strings.Contains(sec, "/issues/123)") {
				says(t, "the changelog section of #123", sec, "the option", option)
				return
			}
		}
		t.Errorf("no section of CHANGELOG.md links #123")
	})
}
