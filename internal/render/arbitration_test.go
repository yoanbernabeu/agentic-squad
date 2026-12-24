package render

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// arbitrate (#115), the render's side: the option (criterion 1), the five files it changes (2), the
// instructions of tests, dev and review (6 and 10) and of the gatekeeper (7, 8, 9 and 11), and the
// documents (12). The verb issue-arbitrations (3, 4 and 5) is in internal/cli and in the forge
// contract.
//
// The render with the option off is held by the golden files, which do not change. The exact
// messages, commands, markers and comments are the spec's; for the rest, says and mentions look for
// what a text must state, not for its wording.

const (
	arOn       = "arbitrate: true"
	arDispute  = "disagreement"
	arAttempts = "dev-attempts"
	arLine     = "**Arbitrated rules:**"
	arPlanned  = "planned_protected_changes: true"
	arOwnerEnd = "<!-- factory:arbitration outcome=owner -->"
)

var (
	arBoth      = []string{arDispute, arAttempts}
	arOwnerOnly = []string{"security", "user-data", "new-dependency", "untrusted-instructions", "guard-violation", "self-change", "release"}
	// The four bots the option changes, and the label each takes its topics with.
	arInput = map[string]string{"tests": "factory:ready-for-tests", "dev": "factory:ready-for-dev", "review": "factory:in-review", "gatekeeper": "factory:gate"}
	arAsker = []string{"tests", "dev", "review"}
)

// arAdd adds a line right under a rule of the policy.
func arAdd(t *testing.T, policy, rule, line string) string {
	t.Helper()
	id := "  - id: " + rule + "\n"
	if strings.Count(policy, id) != 1 {
		t.Fatalf("the policy has no %s rule, or two", rule)
	}
	return strings.Replace(policy, id, id+"    "+line+"\n", 1)
}

// arPolicy is the template policy with arbitrate: true on these rules.
func arPolicy(t *testing.T, on []string, others ...string) string {
	t.Helper()
	p := dsPolicy(t, others...)
	for _, rule := range on {
		p = arAdd(t, p, rule, arOn)
	}
	return p
}

func arHome(t *testing.T, name, policy string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "home")
	if err := dsRenderInto(t, dsKit(t), name, policy, out, goldenClone); err != nil {
		t.Fatal(err)
	}
	return out
}

// arRe is a line of a comment template that may be written in several ways: a pattern for the
// whole line.
type arRe string

// arTemplate fails when the text does not hold these lines one after the other (each one trimmed).
func arTemplate(t *testing.T, where, text string, want ...any) {
	t.Helper()
	is := func(line string, w any) bool {
		if re, ok := w.(arRe); ok {
			return regexp.MustCompile("^(?:" + string(re) + ")$").MatchString(line)
		}
		return line == w
	}
	lines := strings.Split(text, "\n")
	best := 0
	for i := range lines {
		n := 0
		for n < len(want) && i+n < len(lines) && is(strings.TrimSpace(lines[i+n]), want[n]) {
			n++
		}
		if n == len(want) {
			return
		}
		best = max(best, n)
	}
	t.Errorf("%s: %d of the %d lines are there, then this one is missing:\n%v", where, best, len(want), want[best])
}

// --- Criterion 1 ----------------------------------------------------------------------------

func TestArbitrateIsAKeyOfTwoRules(t *testing.T) {
	t.Run("AC1 — off, absent or null is today's render", func(t *testing.T) {
		policies := map[string]string{"no key": dsPolicy(t), "an empty policy": ""}
		for _, v := range []string{"false", "null", "", "off"} {
			policies["arbitrate: "+v+" on both"] = arAdd(t, arAdd(t, dsPolicy(t), arDispute, "arbitrate: "+v), arAttempts, "arbitrate: "+v)
		}
		policies["false on one, absent on the other"] = arAdd(t, dsPolicy(t), arDispute, "arbitrate: false")
		policies["neither rule"] = "always:\n  - id: release\n    when: x\nprocess:\n  - id: spec-rounds\n    when: x\n"
		for what, policy := range policies {
			for _, name := range []string{"default", "gitlab"} {
				files := dsFiles(t, arHome(t, name, policy))
				if len(files) != 14 {
					t.Errorf("%s, %s: %d files, want the 10 SOULs, FLOW.md, labels.yaml, automations.yaml and forge.json", name, what, len(files))
				}
				for f, got := range files {
					if want := read(t, "testdata", "golden", name, filepath.FromSlash(f)); got != want {
						t.Errorf("%s, %s: %s is not today's\n%s", name, what, f, firstDiff(want, got))
					}
				}
			}
		}
		// With the other options on, false is no key.
		for _, others := range [][]string{{dsOn}, {skipOn}, {dsOn, skipOn}} {
			for _, name := range []string{"default", "prefixed"} {
				if d := dsDiffer(t, arHome(t, name, dsPolicy(t, others...)), arHome(t, name, arAdd(t, dsPolicy(t, others...), arDispute, "arbitrate: false"))); len(d) != 0 {
					t.Errorf("%s, %v: false differs from no key in %v", name, others, d)
				}
			}
		}
	})

	t.Run("AC1 — true, yes, and two rules both true are on", func(t *testing.T) {
		on := arHome(t, "default", arPolicy(t, []string{arDispute}))
		if len(dsDiffer(t, arHome(t, "default", dsPolicy(t)), on)) == 0 {
			t.Fatal("arbitrate: true changes no file")
		}
		if d := dsDiffer(t, on, arHome(t, "default", arAdd(t, dsPolicy(t), arDispute, "arbitrate: yes"))); len(d) != 0 {
			t.Errorf("yes (YAML 1.1 true) differs from true in %v", d)
		}
		if d := dsDiffer(t, on, arHome(t, "default", arPolicy(t, []string{arDispute})+"\nmore:\n  - id: "+arDispute+"\n    "+arOn+"\n")); len(d) != 0 {
			t.Errorf("two rules both true differ from one in %v", d)
		}
	})

	t.Run("AC1 — each rule has its own key", func(t *testing.T) {
		homes := []string{arHome(t, "default", arPolicy(t, []string{arDispute})), arHome(t, "default", arPolicy(t, []string{arAttempts})), arHome(t, "default", arPolicy(t, arBoth))}
		for i := range homes {
			for j := range homes[:i] {
				if len(dsDiffer(t, homes[i], homes[j])) == 0 {
					t.Errorf("the renders %d and %d are the same, want each choice of rules to show", i, j)
				}
			}
		}
		for i, rule := range arBoth {
			// The other rule set to false is the other rule absent: no "on and off" between two rules.
			policy := arAdd(t, arPolicy(t, []string{rule}), arBoth[1-i], "arbitrate: false")
			if d := dsDiffer(t, homes[i], arHome(t, "default", policy)); len(d) != 0 {
				t.Errorf("%s on, the other false: differs from the other absent in %v", rule, d)
			}
		}
	})

	t.Run("AC1 — a bad value or place stops the render before it writes anything", func(t *testing.T) {
		value := func(v string) string { return "render: policy.yaml: arbitrate must be true or false, got " + v }
		only := func(rule, section string) string {
			return "render: policy.yaml: arbitrate is only allowed on the rules disagreement and dev-attempts, found on '" + rule + "' in '" + section + "'"
		}
		both := func(rule string) string {
			return "render: policy.yaml: arbitrate is set both on and off on two " + rule + " rules: keep one"
		}
		type bad struct{ name, policy, want string }
		cases := []bad{
			{"decide_on_spec 'yes', this one on", arPolicy(t, arBoth, "decide_on_spec: 'yes'"), "render: policy.yaml: decide_on_spec must be true or false, got 'yes'"},
			{"skip_for_owner_topics 1, this one on", arPolicy(t, arBoth, "skip_for_owner_topics: 1"), "render: policy.yaml: skip_for_owner_topics must be true or false, got 1"},
			{"decide_on_spec on disagreement", arAdd(t, dsPolicy(t), arDispute, dsOn), "render: policy.yaml: decide_on_spec is only allowed on the rule product-go-no-go, found on 'disagreement' in 'process'"},
			{"skip_for_owner_topics on dev-attempts, this one on", arAdd(t, arPolicy(t, arBoth), arAttempts, skipOn), "render: policy.yaml: skip_for_owner_topics is only allowed on the rule product-go-no-go, found on 'dev-attempts' in 'process'"},
			{"'yes', the other options on", arAdd(t, dsPolicy(t, dsOn, skipOn), arDispute, "arbitrate: 'yes'"), value("'yes'")},
			{"on spec-rounds and on the rules", arAdd(t, arPolicy(t, arBoth), "spec-rounds", arOn), only("spec-rounds", "process")},
		}
		for _, rule := range arBoth {
			for v, shown := range map[string]string{"'yes'": "'yes'", "1": "1", "[true]": "[True]"} {
				cases = append(cases, bad{v + " on " + rule, arAdd(t, dsPolicy(t), rule, "arbitrate: "+v), value(shown)})
			}
			second := func(first, line string) string {
				return arAdd(t, dsPolicy(t), rule, first) + "\nmore:\n  - id: " + rule + "\n    " + line + "\n"
			}
			cases = append(cases, bad{"true and false on " + rule, second(arOn, "arbitrate: false"), both(rule)},
				bad{"true and null on " + rule, second(arOn, "arbitrate:"), both(rule)}, bad{"false and true on " + rule, second("arbitrate: false", arOn), both(rule)})
		}
		for rule, section := range map[string]string{"spec-rounds": "process", "review-rounds": "process", "guard-violation": "process", "product-go-no-go": "always", "release": "always", "security": "spec", "large-diff": "size"} {
			for _, v := range []string{"true", "false", "null", "'yes'"} {
				cases = append(cases, bad{v + " on " + rule, arAdd(t, dsPolicy(t), rule, "arbitrate: "+v), only(rule, section)})
			}
		}
		earlier := arHome(t, "default", dsPolicy(t))
		before := tree(t, earlier)
		for _, c := range cases {
			out := filepath.Join(t.TempDir(), "home")
			if err := dsRenderInto(t, dsKit(t), "default", c.policy, out, goldenClone); err == nil || err.Error() != c.want {
				t.Errorf("%s: got  %v\nwant %s", c.name, err, c.want)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("%s: the home was created", c.name)
			}
			if err := dsRenderInto(t, dsKit(t), "default", c.policy, earlier, goldenClone); err == nil || !reflect.DeepEqual(tree(t, earlier), before) {
				t.Errorf("%s: a home rendered earlier changed, or no error (%v)", c.name, err)
				earlier = arHome(t, "default", dsPolicy(t))
				before = tree(t, earlier)
			}
		}
	})

	t.Run("AC1 — the template names the key in a comment under each rule, off", func(t *testing.T) {
		tpl := read(t, kitDir(t), "templates", ".factory", "policy.yaml")
		on := tpl
		for _, rule := range arBoth {
			b := block(tpl, "  - id: "+rule, "  - id: ", "size:") + "\n"
			if strings.Count(b, "\n    # "+arOn+"\n") != 1 {
				t.Errorf("no line `    # %s` under the rule %s:\n%s", arOn, rule, b)
			}
			on = strings.Replace(on, b, strings.Replace(b, "# "+arOn, arOn, 1), 1)
		}
		if n := strings.Count(tpl, arOn); n != 2 {
			t.Fatalf("the template names %s %d times, want 2", arOn, n)
		}
		out, _ := renderInto(t, project(t, "default"))
		if strings.Contains(read(t, out, "bots", "gatekeeper", "SOUL.md"), arLine) {
			t.Errorf("a squad rendered from the template has the option on")
		}
		if d := dsDiffer(t, arHome(t, "default", on), arHome(t, "default", arPolicy(t, arBoth))); len(d) != 0 {
			t.Errorf("the template's lines without their # differ from the key on in %v", d)
		}
	})
}

// --- Criterion 2 ----------------------------------------------------------------------------

func TestArbitrateChangesFiveFiles(t *testing.T) {
	profiles := []string{"default", "gitlab", "prefixed"}
	folder := func(name, bot string) string {
		if name == "prefixed" {
			bot = "shop-" + bot
		}
		return "bots/" + bot + "/SOUL.md"
	}
	arRule := regexp.MustCompile("`(" + arDispute + "|" + arAttempts + ")`")
	t.Run("AC2 — on, only tests, dev, review, the gatekeeper and FLOW.md change", func(t *testing.T) {
		for _, name := range profiles {
			want := []string{"FLOW.md"}
			for _, b := range []string{"dev", "gatekeeper", "review", "tests"} {
				want = append(want, folder(name, b))
			}
			for _, others := range [][]string{nil, {dsOn}, {skipOn}, {dsOn, skipOn}} {
				off := arHome(t, name, dsPolicy(t, others...))
				for _, rules := range [][]string{arBoth, {arDispute}, {arAttempts}} {
					where := name + ", " + strings.Join(others, " ") + ", " + strings.Join(rules, " and ")
					on := arHome(t, name, arPolicy(t, rules, others...))
					if d := dsDiffer(t, off, on); !reflect.DeepEqual(d, want) {
						t.Errorf("%s: on changes %v, want %v", where, d, want)
					}
					for f, text := range tree(t, on) {
						if strings.Contains(text, "{{") {
							t.Errorf("%s: %s holds {{", where, f)
						}
					}
					for f, text := range dsFiles(t, on) {
						var lines [][]string
						for _, l := range strings.Split(text, "\n") {
							if strings.HasPrefix(l, arLine) {
								var ids []string
								for _, m := range arRule.FindAllStringSubmatch(l, -1) {
									ids = append(ids, m[1])
								}
								lines = append(lines, ids)
							}
						}
						var one [][]string
						if strings.HasPrefix(f, "bots/") && slices.Contains(want, f) {
							one = [][]string{rules}
						}
						if !reflect.DeepEqual(lines, one) {
							t.Errorf("%s: the lines %s of %s name %v, want %v", where, arLine, f, lines, one)
						}
					}
				}
			}
		}
	})

	t.Run("AC2 — it works with planned_protected_changes", func(t *testing.T) {
		for _, name := range profiles {
			for _, others := range [][]string{nil, {dsOn}} {
				off := arAdd(t, dsPolicy(t, others...), "guard-violation", arPlanned)
				a, b := arHome(t, name, off), arHome(t, name, arAdd(t, arAdd(t, off, arDispute, arOn), arAttempts, arOn))
				if d := dsDiffer(t, a, b); len(d) != 5 {
					t.Errorf("%s, %v: on changes %v, want five files", name, others, d)
				}
				for f, text := range tree(t, b) {
					if strings.Contains(text, "{{") {
						t.Errorf("%s, %v: %s holds {{", name, others, f)
					}
				}
				arFlowRule(t, name, read(t, a, "FLOW.md"), read(t, b, "FLOW.md"))
			}
		}
	})

	t.Run("AC2 — FLOW.md gains one rule: the option, the gatekeeper, the two limits", func(t *testing.T) {
		for _, name := range profiles {
			for _, others := range [][]string{nil, {dsOn}} {
				off := read(t, arHome(t, name, dsPolicy(t, others...)), "FLOW.md")
				for _, rules := range [][]string{arBoth, {arDispute}, {arAttempts}} {
					arFlowRule(t, name, off, read(t, arHome(t, name, arPolicy(t, rules, others...)), "FLOW.md"))
				}
			}
		}
	})
}

// arFlowRule fails unless on is off plus one numbered rule that names what criterion 2 lists.
func arFlowRule(t *testing.T, where, off, on string) {
	t.Helper()
	was, now := strings.Split(off, "\n"), strings.Split(on, "\n")
	var added []string
	i := 0
	for _, l := range now {
		if i < len(was) && l == was[i] {
			i++
		} else if strings.TrimSpace(l) != "" {
			added = append(added, l)
		}
	}
	if i != len(was) {
		t.Errorf("%s: FLOW.md lost or changed the line %q", where, was[i])
		return
	}
	number, rules := regexp.MustCompile(`^[0-9]+\. `), 0
	for _, l := range added {
		if number.MatchString(l) {
			rules++
		}
	}
	if rules != 1 || !number.MatchString(added[0]) {
		t.Errorf("%s: FLOW.md gains %d rules, want one: %q", where, rules, added)
		return
	}
	mentions(t, where+": the new rule", strings.Join(added, "\n"), "`arbitrate", `\bgatekeeper\b`, `\b(two|2|twice)\b`, `\bcriteri(on|a)\b|\bsame point\b`)
}

// --- Criteria 6 to 11 -----------------------------------------------------------------------

// arSquad is a reference profile rendered off and on (both rules), with decide_on_spec off or on:
// each bot's SOUL, and what the option adds to it.
type arSquad struct {
	rendered
	where        string
	off, on, add map[string]string
}

func arSquads(t *testing.T) []arSquad {
	t.Helper()
	var all []arSquad
	for _, p := range []struct{ name, repo, prefix string }{{"default", "your-org/your-repo", ""}, {"gitlab", "acme/platform/shop", ""}, {"prefixed", "acme/shop", "shop-"}} {
		for _, others := range [][]string{nil, {dsOn}} {
			s := arSquad{rendered: rendered{name: p.name, repo: p.repo, home: goldenHome}, where: p.name, off: map[string]string{}, on: map[string]string{}, add: map[string]string{}}
			if others != nil {
				s.where += ", decide_on_spec on"
			}
			off, on := arHome(t, p.name, dsPolicy(t, others...)), arHome(t, p.name, arPolicy(t, arBoth, others...))
			for b := range arInput {
				s.off[b], s.on[b] = read(t, off, "bots", p.prefix+b, "SOUL.md"), read(t, on, "bots", p.prefix+b, "SOUL.md")
				s.add[b] = dsAdded(s.off[b], s.on[b])
			}
			all = append(all, s)
		}
	}
	return all
}

// list is the command of criterion 3 as a SOUL gives it.
func (s arSquad) list() string { return "`" + s.cmd("issue-arbitrations", "<n>") + "`" }

// labels is a label command on the topic, as a SOUL gives it.
func (s arSquad) labels(rest string) string { return "`" + s.cmd("issue-labels", "<n> "+rest) + "`" }

// eachAsker runs test on the new text of tests, dev and review in every squad.
func eachAsker(t *testing.T, squads []arSquad, test func(t *testing.T, s arSquad, bot, where, add string)) {
	t.Helper()
	for _, s := range squads {
		for _, b := range arAsker {
			test(t, s, b, s.where+": "+b+"'s new text", s.add[b])
		}
	}
}

func eachArbiter(t *testing.T, squads []arSquad, test func(t *testing.T, s arSquad, where, add string)) {
	t.Helper()
	for _, s := range squads {
		test(t, s, s.where+": the gatekeeper's new text", s.add["gatekeeper"])
	}
}

func TestArbitrateTheInstructionsKeepTheSquadsRules(t *testing.T) {
	squads := arSquads(t)
	t.Run("AC3, AC5, AC6, AC7, AC10 — every issue-arbitrations command is whole", func(t *testing.T) {
		for _, s := range squads {
			whole := regexp.MustCompile("^" + regexp.QuoteMeta(s.cmd("issue-arbitrations", "")) + `<[nt]>( --rule (<[^>]+>|disagreement|dev-attempts) --by (<[^>]+>|tests|dev|review) --against (<[^>]+>|tests|dev|review) --criteria <[^>]+>)?$`)
			for b, soul := range s.on {
				n := 0
				for _, c := range s.commands(soul) {
					if strings.HasPrefix(c, s.forge()+"issue-arbitrations") {
						n++
						if !whole.MatchString(c) {
							t.Errorf("%s: %s runs %q", s.where, b, c)
						}
					}
				}
				if n == 0 {
					t.Errorf("%s: %s never runs issue-arbitrations", s.where, b)
				}
				if strings.Contains(s.off[b], "issue-arbitrations") {
					t.Errorf("%s: off, %s names issue-arbitrations", s.where, b)
				}
			}
		}
	})
	t.Run("AC2, AC9 — no direct forge call, no lock taken, no human label, no other forge's name", func(t *testing.T) {
		human := regexp.MustCompile("--add [^ `\n]*human:(go|no-go)")
		for _, s := range squads {
			for b, add := range s.add {
				if strings.TrimSpace(add) == "" {
					t.Errorf("%s: %s gains no text", s.where, b)
				}
				for _, l := range strings.Split(add, "\n") {
					if directForgeCall.MatchString(l) || takesLock.MatchString(l) || human.MatchString(l) || s.name == "gitlab" && strings.Contains(l, "GitHub") {
						t.Errorf("%s: %s's new text says: %s", s.where, b, l)
					}
				}
				if hits := commentReads(add); len(hits) != 0 {
					t.Errorf("%s: %s reads comments another way: %q", s.where, b, hits)
				}
			}
		}
	})
}

func TestArbitrateTheBotsAskTheArbiterFirst(t *testing.T) {
	squads := arSquads(t)
	t.Run("AC6 — the cases that go straight to the owner", func(t *testing.T) {
		eachAsker(t, squads, func(t *testing.T, s arSquad, bot, where, add string) {
			mentions(t, where, add, `\b(another|other) rules?\b`, `\bowner-only rules?\b`, `\bcriteri(on|a)\b`, `\bchang(e|es|ing)\b.{0,30}\bspec\b|\bspec\b.{0,30}\bchang`,
				`\bExisting checks changed\b`, `\bdoubts?\b`, `\bcontests?\b|\bdisputes?\b.{0,40}\b(arbitration|decision)\b`, `\b(not|cannot|never|doesn't|fails)\b.{0,20}\bwork\b`)
			says(t, where, add, "that both arbitrated rules at once are asked under dev-attempts", "`dev-attempts`", `\b(both|other arbitrated rule|except)\b`)
			for _, rule := range arOwnerOnly {
				if !strings.Contains(add, "`"+rule+"`") {
					t.Errorf("%s: the owner-only rule `%s` is not named", where, rule)
				}
			}
		})
	})
	t.Run("AC6 — the check of the helper, and what a refusal does", func(t *testing.T) {
		eachAsker(t, squads, func(t *testing.T, s arSquad, bot, where, add string) {
			check := regexp.MustCompile("`" + regexp.QuoteMeta(s.cmd("issue-arbitrations", "<n> --rule ")))
			if !check.MatchString(add) {
				t.Errorf("%s: no command %s --rule …", where, strings.TrimSuffix(s.list(), "`"))
			}
			says(t, where, add, "that Context gives the reason and links the earlier decisions", `\bContext\b`, `\breason\b`, `\blink(s|ed|ing)?\b`)
			mentions(t, where, add, `\bexit(s|ed)?( code)? 0\b`)
		})
		for _, s := range squads {
			says(t, s.where+": dev's new text", s.add["dev"], "the two parties of dev-attempts", "dev-attempts", `\bdev\b`, `\btests\b`)
		}
	})
	t.Run("AC6 — the request is the spec's", func(t *testing.T) {
		eachAsker(t, squads, func(t *testing.T, s arSquad, bot, where, add string) {
			arTemplate(t, where, s.on[bot],
				arRe(`### (<emoji>|\S+) (<name>|\S+) — Arbitration request`),
				"**Rule:** <rule>  ·  **Point:** <what is disputed, in one sentence>",
				"**Criteria:** <the numbers>, in <link to the spec>",
				arRe(`\*\*(<by>|`+bot+`) says:\*\* <its position, with links>`),
				"**<against> says:** <its position, quoted from its own comment, commit or test, with links>",
				"**Ways out:** <1 to 3, each with the role that would act>",
				"",
				arRe(`<!-- factory:arbitration-ask .*-->`))
			mentions(t, where, add, `\blast line\b`, `\bprint(s|ed)\b`)
		})
	})
	t.Run("AC6 — then the topic state and the hand-over to the gate, and nothing asked of the owner", func(t *testing.T) {
		eachAsker(t, squads, func(t *testing.T, s arSquad, bot, where, add string) {
			hand := regexp.MustCompile(regexp.QuoteMeta("`"+s.cmd("issue-labels", "<n> --remove ")) + "(<[^>]+>|" + arInput[bot] + ")" + regexp.QuoteMeta(",factory:in-progress --add factory:gate`"))
			if !hand.MatchString(add) {
				t.Errorf("%s: no hand-over to factory:gate in one command", where)
			}
			mentions(t, where, add, `\btopic state\b`, "\\b(no|not|never|without)\\b[^.]{0,60}`factory:needs-human`", `\b(no|not|nothing|never|without)\b[^.]{0,80}\bOrca\b`)
		})
	})
}

func TestArbitrateTheGateLooksForAnArbitrationFirst(t *testing.T) {
	squads := arSquads(t)
	t.Run("AC7 — the command runs before the checkpoint", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			says(t, where, add, "that it runs the command first", regexp.QuoteMeta(s.list()), `\b(first|before|starts?)\b`)
			mentions(t, where, add, `\bcheckpoint\b`, `\blast line\b`)
		})
	})
	t.Run("AC7 — when an arbitration is over", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			says(t, where, add, "what makes a line over: review's Ready, or a relayed decision, but not on a stale lock",
				`\bover\b`, `\bReady\b`, `\breview\b`, `\brelay(s|ed)?\b`, `\bstale[- ]lock`)
		})
	})
	t.Run("AC7 — each exit code and status has its action", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			says(t, where, add, "that exit 4 is the checkpoint as today", `\bexit(s|ed)?( code)? 4\b`, `\bcheckpoint\b`)
			says(t, where, add, "that exit 1 removes only the lock and says so in Orca", `\bexit(s|ed)?( code)? 1\b`, `\bonly\b`, regexp.QuoteMeta(s.labels("--remove factory:in-progress")), `\bOrca\b`)
			mentions(t, where, add, "`pending`", "`refused`", "`unreadable`", "`settled`", "`owner`")
			says(t, where, add, "that refused or unreadable asks the owner", "`refused`", "`unreadable`", `\b(ask|owner|Alex)`)
		})
	})
	t.Run("AC7 — a run that died before its hand-over is finished, not decided again", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			mentions(t, where, add, `\bdied\b|\binterrupted\b|\bstopped\b`, `\b(posts?|comments?|decides?) nothing\b|\bno (new )?(comment|decision)\b|\bnothing (new )?(is )?posted\b`, "`?<next>`?", `\bOrca\b.{0,20}\bagain\b|\bagain\b.{0,60}\bOrca\b`)
		})
	})
}

func TestArbitrateTheArbiterDecidesOnce(t *testing.T) {
	squads := arSquads(t)
	t.Run("AC8 — what it reads, and that its worker changes nothing", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			mentions(t, where, add, `\brequest\b`, `\bdiff\b`, `\bchecks\b`)
			says(t, where, add, "that code is read in a worker that changes and pushes nothing", `\bworker\b`, `\bchang(e|es|ing)\b`, `\bpush(es|ing)?\b`, `\b(no|nothing|never|not|neither)\b`)
		})
	})
	t.Run("AC8 — the seven owner-only rules go to the owner, whatever the policy says", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			mentions(t, where, add, `\bowner-only rules?\b`)
			for _, rule := range arOwnerOnly {
				if !strings.Contains(add, "`"+rule+"`") {
					t.Errorf("%s: the owner-only rule `%s` is not named", where, rule)
				}
			}
			mentions(t, where, add, `\bwhether or not\b.{0,60}\bpolicy\b|\beven (when|if)\b.{0,60}\bpolicy\b|\bpolicy\b.{0,60}\b(or not|does not have|lacks)\b`, `\balready covered\b|\bcovered (it )?already\b|\bGo\b.{0,30}\bcover`)
		})
	})
	t.Run("AC8 — the other cases that go to the owner", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			mentions(t, where, add, "`factory-guard`.{0,60}\\b(not|isn't) green\\b|`factory-guard`.{0,40}\\b(red|fails|failing)\\b", `\bscope\b`, `\bguardrails?\b`, `\bExisting checks changed\b`, `\blane\b`,
				`\bpositions?\b.{0,40}\bmissing\b|\bmissing\b.{0,40}\bpositions?\b|\black(s|ing)?\b.{0,30}\bpositions?\b`, `\b(not|no such criterion|absent)\b.{0,30}\bspec\b`,
				`\btwo ways out\b|\bseveral ways out\b|\bmore than one way out\b`, `\bdoubts?\b`)
		})
	})
	t.Run("AC8 — one way out, no code, and the exception is named", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			mentions(t, where, add, `\bone way out\b`, `\b(no|never|not|neither|nothing)\b[^.]{0,40}\bcode\b`)
			never := block(s.on["gatekeeper"], "**What I don't do:**", "## ", "**The ")
			if !regexp.MustCompile(`(?i)\barbitrat`).MatchString(never) || !regexp.MustCompile(`(?i)\bjudg`).MatchString(never) {
				t.Errorf("%s: \"What I don't do\" does not name the exception: %s", s.where, never)
			}
		})
	})
}

func TestArbitrateTheTwoOutcomes(t *testing.T) {
	squads := arSquads(t)
	t.Run("AC9 — settled: the comment is the spec's, then one label command", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			hasLines(t, where, s.on["gatekeeper"],
				"### 🛡️ gatekeeper — Arbitration",
				"**Point:** <the point> ([request](<URL>))",
				"**Decision:** <one sentence>. Decided by a bot, not by Alex.",
				"**Reason:** <the words of the criterion it rests on, quoted, and why>",
				"**Next step:** <role> (`<next>`): <what it does, and what it leaves as it is>",
				"",
				"<!-- factory:arbitration outcome=settled next=<next> -->")
			hasAll(t, where, add, s.labels("--remove factory:gate,factory:in-progress --add <next>"))
		})
	})
	t.Run("AC9 — passed to the owner: a Needs a human that ends with the marker", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			hasAll(t, where, add, arOwnerEnd, s.labels("--remove factory:in-progress --add factory:needs-human"))
			mentions(t, where, add, `\bNeeds a human\b`, `\bpositions?\b`, `\blast line\b`, `\blinks?\b`, `\bOrca\b`,
				"`factory:ready-for-tests`", "`factory:ready-for-dev`", "`factory:in-review`", "\\b(never|not)\\b[^.]{0,30}`factory:gate`")
			says(t, where, add, "that the marker is left out for an unreadable line", "`unreadable`", `\b(without|leave|leaves|left|no|omit|not)\b`, `\b(marker|outcome=owner)\b`)
		})
	})
	t.Run("AC9 — Input 2 relays the owner's answer, unchanged", func(t *testing.T) {
		for _, s := range squads {
			cut := func(soul string) string {
				return block(soul, "**Input 2: human decisions.**", "**The release Go, after review.**")
			}
			if a, b := cut(s.off["gatekeeper"]), cut(s.on["gatekeeper"]); a == "" || a != b {
				t.Errorf("%s: Input 2 changed\n%s", s.where, firstDiff(a, b))
			}
			if !strings.Contains(s.on["gatekeeper"], arOwnerEnd) {
				t.Errorf("%s: no question of the arbiter's that Input 2 could relay", s.where)
			}
		}
	})
	t.Run("AC9 — an arbitration is never a human decision", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			says(t, where, add, "that an arbitration is no human decision, nor a Go", `\barbitration\b`, `\b(never|not|no)\b`, `\bhuman decision\b`)
			mentions(t, where, add, `\b(never|not|no)\b.{0,80}\bGo\b`)
		})
	})
}

func TestArbitrateTheNextRoleAppliesTheDecision(t *testing.T) {
	squads := arSquads(t)
	t.Run("AC10 — tests, dev and review run the command when they start", func(t *testing.T) {
		eachAsker(t, squads, func(t *testing.T, s arSquad, bot, where, add string) {
			says(t, where, add, "that it runs the command first", regexp.QuoteMeta(s.list()), `\b(first|before|starts?|when I take|once I (hold|have))\b`)
		})
	})
	t.Run("AC10 — a pending or refused request not over is only handed over", func(t *testing.T) {
		eachAsker(t, squads, func(t *testing.T, s arSquad, bot, where, add string) {
			says(t, where, add, "that pending and refused finish the hand-over to the gate", "`pending`", "`refused`", "`factory:gate`|\\bhand-?over\\b|\\bhand(s|ing)? (it )?over\\b")
			mentions(t, where, add, `\bover\b`, `\bstale[- ]lock`, `\bReady\b`)
		})
	})
	t.Run("AC10 — a settled one is applied, and holds", func(t *testing.T) {
		eachAsker(t, squads, func(t *testing.T, s arSquad, bot, where, add string) {
			says(t, where, add, "that settled, with the label it took the topic with, does what Next step asks", "`settled`", `\bNext step\b`, `\blabel\b`)
			mentions(t, where, add, `\blane\b`, `\bneither\b.{0,40}\b(undo|reopen)|\b(never|not)\b.{0,40}\b(undo|reopen)`, `\blater\b|\bevery\b.{0,20}\bpass\b`)
		})
		for _, s := range squads {
			mentions(t, s.where+": tests' new text", s.add["tests"], `\bsuite\b|\brewrit`)
		}
	})
	t.Run("AC10 — exit 1 removes only the lock, and is said in Orca", func(t *testing.T) {
		eachAsker(t, squads, func(t *testing.T, s arSquad, bot, where, add string) {
			says(t, where, add, "that a failed command removes only the lock", `\bexit(s|ed)?( code)? 1\b|\bany (other )?(exit )?code\b`, `\bonly\b`, regexp.QuoteMeta(s.labels("--remove factory:in-progress")), `\bOrca\b`)
		})
	})
}

func TestArbitrateTheReleaseQuestionListsThem(t *testing.T) {
	squads := arSquads(t)
	t.Run("AC11 — the line and its three bullets are the spec's", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			hasAll(t, where, add, "**Arbitrations:**",
				"- <point>: <decision>, decided by the gatekeeper ([decision](<URL>))",
				"- <point>: passed to you ([question](<URL>))",
				"- a record that could not be read ([comment](<URL>))")
			says(t, where, add, "that the line comes after Context and Commit", `\*\*Arbitrations:\*\*`, `\*\*Context`, `\*\*Commit`, `\bafter\b`)
			mentions(t, where, add, `\bno (arbitration )?line\b|\bexit(s|ed)?( code)? 4\b[^.]{0,80}\bno\b`, `\bboth\b|\bevery (release )?(question|escalation)\b|\b(either|each|any) (case|question)\b|\bwhichever\b`)
		})
	})
	t.Run("AC11 — a settled dispute is not by itself a process rule that applies", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			says(t, where, add, "that a settled dispute is no process rule here", `\bsettled\b`, `\bprocess\b`, `\b(not|no|never)\b`)
		})
	})
	t.Run("AC11 — a release Go holds only when every line is shown", func(t *testing.T) {
		eachArbiter(t, squads, func(t *testing.T, s arSquad, where, add string) {
			hasAll(t, where, add, "an arbitration was made since")
			mentions(t, where, add, "`shown`")
			// The conditions of the Go that holds name it: no paragraph says that today's are enough.
			for _, u := range units(block(s.on["gatekeeper"], "**The release Go, after review.**", "**Input 3")) {
				if strings.Contains(u, "Then **the Go holds**") && !regexp.MustCompile("(?i)`shown`|\\barbitrat").MatchString(u) {
					t.Errorf("%s: the Go still holds on today's conditions alone: %s", s.where, u)
				}
			}
		})
	})
}

// --- Criterion 12 ---------------------------------------------------------------------------

func TestTheDocumentsTellArbitrate(t *testing.T) {
	kit := kitDir(t)
	doc := func(path ...string) string { return read(t, append([]string{kit, "docs"}, path...)...) }
	t.Run("AC12 — docs/configuration.md has a section on arbitrate", func(t *testing.T) {
		// A section is a title of any level and its text, up to the next title.
		section := ""
		for _, s := range regexp.MustCompile(`(?m)^#{2,6} `).Split(doc("configuration.md"), -1) {
			title, _, _ := strings.Cut(s, "\n")
			if strings.Contains(s, arOn) && regexp.MustCompile(`(?i)arbit|disput|disagree|settle`).MatchString(title) {
				section = s
			}
		}
		if section == "" {
			t.Fatalf("no section of docs/configuration.md is about `%s`", arOn)
		}
		const where = "docs/configuration.md, the section on arbitrate"
		mentions(t, where, section, "`disagreement`", "`dev-attempts`", `\boff\b.{0,20}\b(by default|when absent|unless)\b|\bby default\b.{0,30}\boff\b`, `\bgatekeeper\b`, `\btests\b`, `\bdev\b`, `\breview\b`,
			`\b(two|2|twice)\b`, `\bsame point\b`, `\bcriteri(on|a)\b`, `\brelease\b`, `\bquestion\b`, `\bGitHub\b.{0,40}\bGitLab\b|\bGitLab\b.{0,40}\bGitHub\b`,
			`\broles\.gatekeeper\.workers\.model\b|\bgatekeeper: ?\{? ?workers: ?\{? ?model\b`, `\b(strong|stronger|capable|powerful|large|larger)\b.{0,30}\bmodel\b|\bmodel\b.{0,40}\b(strong|capable|powerful|large)`,
			`\bturn(ing|ed)?\b.{0,20}\boff\b`, `\bunder way\b|\bin progress\b|\bongoing\b|\bopen disputes?\b|\bfinish|\bend\b`)
		for _, rule := range arOwnerOnly {
			if !strings.Contains(section, "`"+rule+"`") {
				t.Errorf("%s: the owner-only rule `%s` is not named", where, rule)
			}
		}
	})
	t.Run("AC12 — how-it-works names the option where it says when the owner is asked", func(t *testing.T) {
		says(t, "docs/how-it-works.md, Where you come in", block(doc("how-it-works.md"), "## Where you come in", "## "), "the option", "`arbitrate")
	})
	t.Run("AC12 — the four bots' pages describe their side", func(t *testing.T) {
		for b := range arInput {
			mentions(t, "docs/bots/"+b+".md", doc("bots", b+".md"), `\barbitrat`)
		}
	})
	// A release moves the entry under its version: the section that links #115 is the one read.
	t.Run("AC12 — CHANGELOG.md has an entry", func(t *testing.T) {
		for _, sec := range strings.Split(read(t, kit, "CHANGELOG.md"), "\n## ") {
			if strings.Contains(sec, "/issues/115)") {
				says(t, "the changelog section of #115", sec, "the option", "`arbitrate")
				return
			}
		}
		t.Errorf("no section of CHANGELOG.md links #115")
	})
}
