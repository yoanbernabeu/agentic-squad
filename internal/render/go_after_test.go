package render

import (
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/deps"
	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// "Go, after #m" becomes a dependency, checked every 15 minutes (#108): one subtest per
// criterion on the rendered texts and the documents. Criterion 4 is in internal/guardrails
// (no-depends-on-line and mutation 16), criteria 6 and 7 in internal/cli (issue_waiting_test.go)
// and in the forge contract (issue-waiting.json).
//
// testdata/before-108 holds the parts this change must leave as they were: the automations, and
// the gatekeeper's Input 2 up to the waiting-topics scan. A later change that means to touch them
// changes the copy with it.

// units are the list items, table rows and paragraphs of a text, each on one line.
func units(text string) []string {
	starts := regexp.MustCompile(`^\s*([-*] |[0-9]+\. |\||#)`)
	var out []string
	cur := ""
	for _, l := range append(strings.Split(text, "\n"), "") {
		if strings.TrimSpace(l) == "" || starts.MatchString(l) {
			if cur != "" {
				out = append(out, collapse(cur))
			}
			cur = ""
		}
		cur += " " + l
		if strings.TrimSpace(l) == "" {
			cur = ""
		}
	}
	return out
}

// says fails when no unit of the text matches every pattern (case ignored): what is missing.
func says(t *testing.T, where, text, missing string, patterns ...string) {
	t.Helper()
	for _, u := range units(text) {
		all := true
		for _, p := range patterns {
			all = all && regexp.MustCompile("(?i)"+p).MatchString(u)
		}
		if all {
			return
		}
	}
	t.Errorf("%s does not say %s (no paragraph matches all of %q)", where, missing, patterns)
}

// relayRule is the "Human decisions (in Orca)" section of a SOUL, up to "Style".
func relayRule(t *testing.T, soul string) string {
	t.Helper()
	rule := block(soul, "**Human decisions (in Orca)**", "**Style**")
	if rule == "" {
		t.Fatal("no Human decisions section")
	}
	return rule
}

// eachRelayRule runs test on the relay rule of the nine roles, on both forges.
func eachRelayRule(t *testing.T, test func(t *testing.T, r rendered, rule string)) {
	t.Helper()
	for _, r := range renderAll(t) {
		if n := len(r.roles()); n != 9 {
			t.Fatalf("%s: %d roles, want 9", r.name, n)
		}
		for _, b := range r.roles() {
			t.Run(r.name+"/"+b, func(t *testing.T) { test(t, r, relayRule(t, r.souls[b])) })
		}
	}
}

// waitingCmd is the command of criterion 6, as the texts give it.
func (r rendered) waitingCmd() string {
	return r.cmd("issue-waiting", "--blocked factory:blocked --asked factory:needs-human --lock factory:in-progress")
}

func TestGoAfterIsRelayedAsADependency(t *testing.T) {
	t.Run("AC1 — the condition is recorded, then the topic is blocked, then the Go is added", func(t *testing.T) {
		eachRelayRule(t, func(t *testing.T, r rendered, rule string) {
			hasAll(t, "the relay rule", rule, `"Go, after #47"`, `"after #47 and #50"`)
			last := -1
			for _, c := range []string{
				r.cmd("issue-deps", "<m>"),
				r.cmd("comment-create", "issue <n> --body-file <file>"),
				r.cmd("issue-labels", "<n> --add factory:blocked"),
				r.cmd("issue-labels", "<n> --add human:go"),
			} {
				at := strings.Index(rule, "`"+c+"`")
				if at < 0 {
					t.Errorf("the relay rule lacks the command `%s`", c)
				} else if at < last {
					t.Errorf("`%s` comes too early: want the check, the comment, factory:blocked, then human:go", c)
				}
				last = max(last, at)
			}
			says(t, "the relay rule", rule, "that each command runs only when the one before it exited 0", `\bonly\b`, `\bbefore\b`, `\bexit(s|ed)? 0\b`)
			says(t, "the relay rule", rule, "that on a failure human:go is not added and the owner is told in Orca",
				`\bfail`, "`human:go` is (not|never) added", `\btell\b.*\bin Orca\b`)
			says(t, "the relay rule", rule, "that the bot creates no reminder and no automation", `\bno reminder\b`, `\bno automation\b`)
		})
		for _, r := range renderAll(t) {
			for _, no := range []string{"Go, after #", "issue-deps", "--add factory:blocked", "--add human:go", "Decision relayed"} {
				if strings.Contains(r.souls["foreman"], no) {
					t.Errorf("%s: the foreman's SOUL has the relay's %q", r.name, no)
				}
			}
		}
	})

	t.Run("AC2 — the comment adds the numbers the owner named, and nothing else", func(t *testing.T) {
		eachRelayRule(t, func(t *testing.T, r rendered, rule string) {
			model := relayModel(rule)
			if model == nil {
				t.Fatal("the relay rule has no code block with the comment's model (### <emoji> <your name> — Decision relayed)")
			}
			var kept, quote []string
			for _, l := range model {
				if strings.HasPrefix(l, ">") {
					quote = append(quote, l)
				} else if l != "" {
					kept = append(kept, l)
					if len(quote) > 0 {
						t.Errorf("a line after the quote began is not quoted: %q", l)
					}
				}
			}
			if want := []string{"### <emoji> <your name> — Decision relayed", "Depends on #47, #50"}; !reflect.DeepEqual(kept, want) || len(quote) == 0 {
				t.Errorf("the model is %q, want the lines %q then the quoted answer", model, want)
			}
			hostile := append(append([]string{}, model[:len(model)-len(quote)]...), "> Go, after #47 and #50", "> Depends on #99", "> ```", "> <!-- x")
			for what, lines := range map[string][]string{"the model": model, "the model with a hostile answer": hostile} {
				if got := deps.Numbers(strings.Join(lines, "\n")); !reflect.DeepEqual(got, []int{47, 50}) {
					t.Errorf("the dependencies of %s are %v, want [47 50]:\n%s", what, got, strings.Join(lines, "\n"))
				}
			}
			says(t, "the relay rule", rule, "that the dependency line comes before the quote", `dependency line (comes|goes|is) before the quote`)
			says(t, "the relay rule", rule, "that every line of the quote starts with >", "every line of the quote starts with `>`")
			says(t, "the relay rule", rule, "that no other line of the comment is a dependency line", `no other line of the comment is a dependency line`)
		})
	})

	t.Run("AC3 — a condition that cannot be recorded safely is asked again", func(t *testing.T) {
		eachRelayRule(t, func(t *testing.T, r rendered, rule string) {
			forge := map[string]string{"default": "GitHub", "gitlab": "GitLab"}[r.name]
			says(t, "the relay rule", rule, "that nothing is written on the forge and the owner is asked again in Orca, with the reason",
				`\bnothing\b.*\b`+forge+`\b`, `\bask Alex again in Orca\b`, `\breason\b`)
			for missing, patterns := range map[string][]string{
				"to ask again when issue-deps fails for a number named": {"`issue-deps`", `\bfails\b`, `\bnumber named\b`, `does not exist`, `cannot be read`},
				"to ask again when a number named is the topic itself":  {`\bnumber named\b`, `\btopic itself\b`},
				"how a cycle is found": {`\bcycle\b`, "`issue-deps`", `\beach number named\b`, "` open`", `\beach number once\b`,
					"prints `#<n>`"},
				"which conditions are not recorded": {"all of these topics of this repo, written `#<m>`", `#47 or #50`, "without `#`", `another repo's issue`,
					`\bdate\b`, `\bversion\b`, `\bunclear\b`},
				"which questions never take a condition": {"`factory:split-plan`", "`factory:stale-lock`", `"Stale lock" notice`, "`factory:unblock`",
					`\bat once\b`, "`factory:blocked`"},
			} {
				says(t, "the relay rule", rule, missing, patterns...)
			}
		})
	})

	// Green before the change too: it guards what the change must not touch.
	t.Run("AC5 — a plain Go or No-go is relayed as today", func(t *testing.T) {
		eachRelayRule(t, func(t *testing.T, r rendered, rule string) {
			forge := map[string]string{"default": "GitHub", "gitlab": "GitLab"}[r.name]
			plain := "- When Alex answers **in Orca, in person** (your chat or your \"Needs you\" request), relay the decision on " + forge +
				": a comment titled `### <emoji> <your name> — Decision relayed` that **quotes the answer**, then the matching label (`human:go` or `human:no-go`). The gatekeeper takes it from there."
			if !contains(units(rule), collapse(plain)) {
				t.Errorf("the plain relay is no longer: quote the answer, then add human:go or human:no-go (%q)", plain)
			}
		})
		for _, r := range renderAll(t) {
			in2 := block(r.souls["gatekeeper"], "**Input 2: human decisions.**", "**Input 3")
			i := strings.Index(in2, "  - **Unblock the waiting topics**")
			if i < 0 {
				t.Errorf("%s: Input 2 has no waiting-topics scan", r.name)
				continue
			}
			if want := read(t, "testdata", "before-108", "gatekeeper-input-2."+r.name+".md"); in2[:i] != want {
				t.Errorf("%s: Input 2 changed before the waiting-topics scan\n%s", r.name, firstDiff(want, in2[:i]))
			}
			n := 0
			for _, a := range automations(t, r.autos) {
				pre := a.Get("precheck").(string)
				if !strings.Contains(pre, " issue-take ") {
					continue
				}
				n++
				if !strings.Contains(pre, " --without factory:blocked,") {
					t.Errorf("%s/%s: its precheck takes a blocked topic: %s", r.name, a.Get("name"), pre)
				}
			}
			if n != 8 {
				t.Errorf("%s: %d issue-take prechecks, want 8", r.name, n)
			}
		}
	})
}

// relayModel is the lines of the code block of the relay rule that holds the comment, dedented.
func relayModel(rule string) []string {
	var cur []string
	in, indent := false, 0
	for _, l := range strings.Split(rule, "\n") {
		trimmed := strings.TrimLeft(l, " ")
		if strings.HasPrefix(trimmed, "```") {
			if in && len(cur) > 0 && strings.HasPrefix(cur[0], "### ") && strings.HasSuffix(cur[0], "— Decision relayed") {
				return cur
			}
			in, indent, cur = !in, len(l)-len(trimmed), nil
			continue
		}
		if in {
			cur = append(cur, strings.TrimPrefix(l, strings.Repeat(" ", indent)))
		}
	}
	return nil
}

func TestWaitingTopicsAreCheckedEvery15Minutes(t *testing.T) {
	t.Run("AC8 — the automation \"Waiting topics\" runs issue-waiting every 15 minutes", func(t *testing.T) {
		for _, r := range renderAll(t) {
			before, now := automations(t, read(t, "testdata", "before-108", "automations."+r.name+".yaml")), automations(t, r.autos)
			if len(before) != 11 || len(now) != 12 {
				t.Errorf("%s: %d automations, want the %d of before and Waiting topics", r.name, len(now), len(before))
			}
			for i := 0; i < len(before) && i < len(now); i++ {
				if !reflect.DeepEqual(before[i], now[i]) {
					t.Errorf("%s: automation %d (%v) changed or moved", r.name, i+1, before[i].Get("name"))
				}
			}
			var w *pyyaml.Map
			if last := now[len(now)-1]; last.Get("name") == "Waiting topics" {
				w = last
			}
			if w == nil {
				t.Errorf("%s: the last automation is %v, want Waiting topics", r.name, now[len(now)-1].Get("name"))
				continue
			}
			if w.Get("bot") != "gatekeeper" || w.Get("trigger") != "*/15 * * * *" || w.Get("precheck") != r.waitingCmd() {
				t.Errorf("%s: Waiting topics is of %v, runs %v, precheck %v\nwant gatekeeper, */15 * * * *, %s", r.name, w.Get("bot"), w.Get("trigger"), w.Get("precheck"), r.waitingCmd())
			}
		}
		for minutes, want := range map[string]string{"1": "*/15 * * * *", "10": "*/15 * * * *", "12": "*/15 * * * *", "15": "*/15 * * * *",
			"20": "*/20 * * * *", "30": "*/30 * * * *", "60": "0 * * * *"} {
			autos, _ := automationsOf(t, renderText(t, minimal+"schedule: {every_minutes: "+minutes+"}\n", ""))
			if w := autos["Waiting topics"]; w == nil {
				t.Errorf("every_minutes %s: no Waiting topics automation", minutes)
			} else if got := w.Get("trigger"); got != want {
				t.Errorf("every_minutes %s: Waiting topics runs %v, want %s", minutes, got, want)
			}
		}
	})

	t.Run("AC9 — the gatekeeper acts on the printed topics with the scan's own rules", func(t *testing.T) {
		for _, r := range renderAll(t) {
			where := r.name + "/gatekeeper Input 4"
			in4 := block(r.souls["gatekeeper"], "**Input 4: waiting topics", "**")
			if in4 == "" {
				t.Errorf("%s: no \"**Input 4: waiting topics\"", where)
				continue
			}
			// The precheck's command alone: no lock, and none of the scan's own commands.
			cmds := r.commands(in4)
			if len(cmds) == 0 {
				t.Errorf("%s does not run `%s`", where, r.waitingCmd())
			}
			for _, c := range cmds {
				if c != r.waitingCmd() {
					t.Errorf("%s runs another command than the precheck's: %s", where, c)
				}
			}
			says(t, where, in4, "that exit 4 ends the run with no comment and no label change", `\bexit 4\b`, `\bend the run\b`, `\bno comment\b`, `\bno label change\b`)
			says(t, where, in4, "that exit 1 is told, quoting the forge's message, and changes nothing", `\bexit 1\b`, `\bsay so\b`, `quoting the forge's message`, `\bchange nothing\b`)
			says(t, where, in4, "to run the command again before acting on a line, and act only if it is still printed",
				`\bbefore acting on a line\b`, `\brun the command again\b`, `\bonly if that line is still printed\b`)
			says(t, where, in4, "to apply step 2 of the waiting-topics scan to that topic and no other", `\bstep 2 of the waiting-topics scan\b`, `\bto no other\b`)
			says(t, where, in4, "that no lock is taken", `\b(take no lock|no lock is taken|takes no lock)\b`)
			for _, no := range []string{"not-planned", "not-found", "factory:unblock", "factory:next", "Needs a human"} {
				if strings.Contains(in4, no) {
					t.Errorf("%s writes the scan's rules a second time: %q", where, no)
				}
			}
		}
	})

	t.Run("AC10 — the scan asks about a dependency that cannot be found", func(t *testing.T) {
		for _, r := range renderAll(t) {
			scans := map[string]string{}
			for b, name := range map[string]string{"release": "🚀 release", "gatekeeper": "🛡️ gatekeeper"} {
				where, soul := r.name+"/"+b+"'s scan", r.souls[b]
				i := strings.Index(soul, "**Unblock the waiting topics**")
				if i < 0 {
					t.Errorf("%s is missing", where)
					continue
				}
				u := units(soul[i:])
				// The heading's paragraph, steps 1 and 2, then the five cases, in today's order.
				if len(u) < 8 {
					t.Fatalf("%s has %d parts", where, len(u))
				}
				if strings.Contains(soul, "and never otherwise") {
					t.Errorf("%s still says that a dependency closed by hand is noticed at the next release or no-go, \"and never otherwise\"", where)
				}
				if !regexp.MustCompile(`"Waiting topics"`).MatchString(u[0]) || !regexp.MustCompile(`\b15 minutes\b`).MatchString(u[0]) {
					t.Errorf("%s does not name the \"Waiting topics\" check, every 15 minutes: %s", where, u[0])
				}
				u = u[1:8]
				for i, want := range []string{
					"1. `" + r.forge() + "issue-list -R " + r.repo + "`; keep the open issues labelled `factory:blocked` and not `factory:human-owned`.",
					"2. For each one `<b>`, run `" + r.cmd("issue-deps", "<b>") + "`, then take the first case that applies, in this order:",
					"- It fails, or prints nothing: leave `<b>` as it is, with no comment (a topic blocked by hand with no trusted `Depends on` stays held until Alex removes the label).",
					"- A line ends with ` open`: leave it blocked, no comment.",
				} {
					if u[i] != collapse(want) {
						t.Errorf("%s: part %d changed\n got %s\nwant %s", where, i+1, u[i], want)
					}
				}
				ask, asked, unblocked := u[4], u[5], u[6]
				for what, c := range map[string]string{"the case that asks": ask, "the case of a question already asked": asked} {
					head := strings.SplitN(c, ":", 2)[0]
					if !strings.Contains(head, "` not-planned`") || !strings.Contains(head, "` not-found`") {
						t.Errorf("%s: %s does not cover both ` not-planned` and ` not-found`: %s", where, what, c)
					}
				}
				hasAll(t, where+", the case that asks", ask, "`<b>` does not already carry `factory:needs-human`",
					"**Rule:** `none: dependency closed as not planned`", "which this topic depends on", "should this topic go on without it?",
					"**If `human:go`:** \"it loses `factory:blocked` and resumes at `<step>`\"", "**If `human:no-go`:** \"it is closed as not planned\"",
					"`<!-- factory:next=<step> -->` (`<step>` is the topic's current step label, or `factory:intake` if it has none)", "`<!-- factory:unblock -->`",
					"Then `"+r.cmd("issue-labels", "<b> --add factory:needs-human")+"`; `factory:blocked` stays. Also ask Alex in Orca, as for every escalation.")
				if q := regexp.MustCompile(`\*\*Question:\*\*(.*?)\*\*If `).FindString(ask); !strings.Contains(q, "not planned") ||
					!regexp.MustCompile(`(cannot|could not) be found|not found`).MatchString(q) || !regexp.MustCompile(`(?i)\bwhich of the two\b`).MatchString(q) {
					t.Errorf("%s: the question does not say which of the two (closed as not planned, not found) each dependency is: %s", where, q)
				}
				hasAll(t, where+", the question already asked", asked, "`<b>` already carries `factory:needs-human`", "no comment, no label change")
				if !strings.HasPrefix(unblocked, "- Otherwise (every line `completed`): ") {
					t.Errorf("%s: the Unblocked case does not need every line to be `completed`: %s", where, unblocked)
				}
				hasAll(t, where+", the Unblocked case", unblocked, "### "+name+" — Unblocked", r.cmd("issue-labels", "<b> --remove factory:blocked"))
				scans[b] = strings.ReplaceAll(strings.Join(u, "\n"), name, "<bot>")
			}
			if scans["release"] != scans["gatekeeper"] {
				t.Errorf("%s: the two scans differ\n%s", r.name, firstDiff(scans["release"], scans["gatekeeper"]))
			}
		}
	})
}

func TestTheDocumentsTellGoAfter(t *testing.T) {
	kit := kitDir(t)
	const goAfter, check = `\bGo, after #`, `\b15 minutes\b`
	t.Run("AC11 — squad/FLOW.md, rule 6", func(t *testing.T) {
		for _, r := range renderAll(t) {
			rule := block(r.flow, "6. **A topic waits for the topics it depends on**", "7. ")
			says(t, r.name+"/FLOW.md rule 6", rule, `the "Go, after #m" given in Orca`, goAfter, `\bin Orca\b`)
			says(t, r.name+"/FLOW.md rule 6", rule, "the check every 15 minutes", check)
		}
	})
	t.Run("AC11 — docs/how-it-works.md, Topics that depend on other topics", func(t *testing.T) {
		const where = "docs/how-it-works.md"
		sec := block(read(t, kit, "docs", "how-it-works.md"), "## Topics that depend on other topics", "## ")
		says(t, where, sec, `the "Go, after #m" given in Orca`, goAfter, `\bin Orca\b`)
		says(t, where, sec, "the check every 15 minutes", check)
		says(t, where, sec, "that the condition is not read when the owner decides with the human:go label on the forge", "`human:go`", `\blabel\b`, `\b(not|never) read\b|\bignored\b`)
	})
	t.Run("AC11 — docs/bots", func(t *testing.T) {
		bot := func(name string) string { return read(t, filepath.Join(kit, "docs", "bots", name+".md")) }
		says(t, "docs/bots/po.md", bot("po"), `the condition "Go, after #m"`, goAfter)
		says(t, "docs/bots/gatekeeper.md", bot("gatekeeper"), `the "Waiting topics" check`, `\bWaiting topics\b`)
		for _, b := range []string{"gatekeeper", "release"} {
			says(t, "docs/bots/"+b+".md", bot(b), "that the owner is asked about a dependency not found", `\b(ask|asks|asked)\b`, `\bdependenc`, `\b(not (be )?|never )found\b`)
		}
	})
	t.Run("AC11 — docs/configuration.md, schedule.every_minutes", func(t *testing.T) {
		row := block(read(t, kit, "docs", "configuration.md"), "| `schedule.every_minutes` |", "|")
		says(t, "the schedule.every_minutes row", row, `the "Waiting topics" interval`, `\bWaiting topics\b[^.]*\b15 minutes\b`)
	})
	t.Run("AC11 — the install skill says 12 automations", func(t *testing.T) {
		skill := collapse(read(t, kit, ".claude", "skills", "install-squad", "SKILL.md"))
		if !strings.Contains(skill, "12 automations") || strings.Contains(skill, "11 automations") {
			t.Errorf("SKILL.md does not say 12 automations, or still says 11")
		}
	})
	t.Run("AC11 — CHANGELOG.md: update creates the automation, with nothing to do by hand", func(t *testing.T) {
		found := false
		for _, sec := range strings.Split(read(t, kit, "CHANGELOG.md"), "\n## ") {
			if !strings.Contains(sec, "/issues/108)") {
				continue
			}
			found = true
			says(t, "the changelog section of #108", sec, `that the foreman's "update" creates "Waiting topics", with nothing to do by hand`,
				`\bforeman`, `\bupdate\b`, `\bcreates?\b`, `\bWaiting topics\b`, `\bnothing\b.*\bby hand\b`)
		}
		if !found {
			t.Errorf("CHANGELOG.md has no section that links /issues/108")
		}
	})
}
