package render

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// planned_protected_changes (#116), the render's side: the option (criterion 1), the instructions
// it changes (2, 4, 9 and 10) and the documents (11). The verb cr-protected (3, 5, 7 and 8) is in
// internal/cli, its lane rules (6) in internal/guard.
//
// The exact commands, markers, lines and comments are the spec's; for the rest, says and mentions
// look for what a text must state, not for its wording.

const (
	ppOn     = "planned_protected_changes: true"
	ppRuleID = "  - id: guard-violation\n"
	ppAsk    = "<!-- factory:protected-ask blob=<B> -->"
	ppGo     = "<!-- factory:protected-go blob=<A> -->"
	ppFiles  = "**Protected files you will push:**"
)

// ppCombos are the two other options, off and on: the lines they add on product-go-no-go.
var ppCombos = []struct {
	name  string
	lines []string
}{{"none", nil}, {"skip", []string{skipOn}}, {"decide", []string{dsOn}}, {"both", []string{dsOn, skipOn}}}

// ppAdd adds a line on the policy's guard-violation rule ("": none).
func ppAdd(t *testing.T, policy, line string) string {
	t.Helper()
	if strings.Count(policy, ppRuleID) != 1 {
		t.Fatal("the policy has no guard-violation rule, or two")
	}
	if line == "" {
		return policy
	}
	return strings.Replace(policy, ppRuleID, ppRuleID+"    "+line+"\n", 1)
}

func ppHome(t *testing.T, name, policy string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "home")
	if err := dsRenderInto(t, dsKit(t), name, policy, out, goldenClone); err != nil {
		t.Fatal(err)
	}
	return out
}

func ppRender(t *testing.T, name, line string, others ...string) string {
	t.Helper()
	return ppHome(t, name, ppAdd(t, dsPolicy(t, others...), line))
}

// ppFrozen is the file f of the default profile as it was before #116, with the others options on:
// testdata/golden-options/<options> holds the files each option changes, and the golden files the
// rest. `go test ./internal/render -update` rewrites them, as it does the golden files.
func ppFrozen(t *testing.T, combo, f string) string {
	t.Helper()
	chain := map[string][]string{"none": nil, "skip": {"skip"}, "decide": {"decide"}, "both": {"both", "decide", "skip"}}[combo]
	for _, d := range chain {
		if b, err := os.ReadFile(filepath.Join("testdata", "golden-options", d, filepath.FromSlash(f))); err == nil {
			return string(b)
		}
	}
	return read(t, "testdata", "golden", "default", filepath.FromSlash(f))
}

func TestPlannedChangesIsReadAsDecideOnSpec(t *testing.T) {
	if *update {
		if err := os.RemoveAll(filepath.Join("testdata", "golden-options")); err != nil {
			t.Fatal(err)
		}
		for _, c := range ppCombos[1:] {
			for f, text := range dsFiles(t, ppRender(t, "default", "", c.lines...)) {
				if text != ppFrozen(t, c.name, f) {
					dsWrite(t, filepath.Join("testdata", "golden-options", c.name, filepath.FromSlash(f)), text)
				}
			}
		}
	}

	t.Run("AC1 — off is today's render, whatever the two other options are", func(t *testing.T) {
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
				}
			}
			for _, line := range []string{"", "planned_protected_changes: false", "planned_protected_changes: null", "planned_protected_changes:", "planned_protected_changes: off"} {
				same("the line "+line, ppRender(t, "default", line, c.lines...))
			}
			noRule := "always:\n" + dsRuleID
			for _, l := range c.lines {
				noRule += "    " + l + "\n"
			}
			same("no guard-violation rule", ppHome(t, "default", noRule))
		}
		// The template as it is: the key is in a comment.
		out, _ := renderInto(t, project(t, "default"))
		for f, got := range dsFiles(t, out) {
			if want := ppFrozen(t, "none", f); got != want {
				t.Errorf("the template: %s is not today's\n%s", f, firstDiff(want, got))
			}
		}
		// The other profiles: false is no key.
		for _, name := range []string{"gitlab", "prefixed", "roles"} {
			for _, c := range ppCombos {
				if d := dsDiffer(t, ppRender(t, name, "", c.lines...), ppRender(t, name, "planned_protected_changes: false", c.lines...)); len(d) != 0 {
					t.Errorf("%s, %s: false differs from no key in %v", name, c.name, d)
				}
			}
		}
	})

	t.Run("AC1 — true, yes, and two rules both true are on", func(t *testing.T) {
		on := ppRender(t, "default", ppOn)
		if len(dsDiffer(t, ppRender(t, "default", ""), on)) == 0 {
			t.Fatal("planned_protected_changes: true changes no file")
		}
		if d := dsDiffer(t, on, ppRender(t, "default", "planned_protected_changes: yes")); len(d) != 0 {
			t.Errorf("yes (YAML 1.1 true) differs from true in %v", d)
		}
		if d := dsDiffer(t, on, ppHome(t, "default", ppAdd(t, dsPolicy(t), ppOn)+"\nmore:\n"+ppRuleID+"    "+ppOn+"\n")); len(d) != 0 {
			t.Errorf("two rules both true differ from one in %v", d)
		}
	})

	t.Run("AC1 — a bad value or place stops the render before it writes anything", func(t *testing.T) {
		second := func(line string) string { return "\nmore:\n" + ppRuleID + line }
		onRule := func(rule, line string) string {
			return strings.Replace(dsPolicy(t), "  - id: "+rule+"\n", "  - id: "+rule+"\n    "+line+"\n", 1)
		}
		const both = "render: policy.yaml: planned_protected_changes is set both on and off on two guard-violation rules: keep one"
		only := func(rule string) string {
			return "render: policy.yaml: planned_protected_changes is only allowed on the rule guard-violation, found on '" + rule + "' in 'always'"
		}
		value := func(v string) string {
			return "render: policy.yaml: planned_protected_changes must be true or false, got " + v
		}
		earlier := ppRender(t, "default", "")
		before := tree(t, earlier)
		for _, c := range []struct{ name, policy, want string }{
			{"'yes'", ppAdd(t, dsPolicy(t), "planned_protected_changes: 'yes'"), value("'yes'")},
			{"1", ppAdd(t, dsPolicy(t), "planned_protected_changes: 1"), value("1")},
			{"[true]", ppAdd(t, dsPolicy(t), "planned_protected_changes: [true]"), value("[True]")},
			{"'yes', the two other keys on", ppAdd(t, dsPolicy(t, dsOn, skipOn), "planned_protected_changes: 'yes'"), value("'yes'")},
			{"true on release", onRule("release", ppOn), only("release")},
			{"false on release", onRule("release", "planned_protected_changes: false"), only("release")},
			{"true on product-go-no-go", onRule("product-go-no-go", ppOn), only("product-go-no-go")},
			{"on release and on the rule", ppAdd(t, onRule("release", ppOn), ppOn), only("release")},
			{"true and false", ppAdd(t, dsPolicy(t), ppOn) + second("    planned_protected_changes: false\n"), both},
			{"true and null", ppAdd(t, dsPolicy(t), ppOn) + second("    planned_protected_changes:\n"), both},
			{"false and true", ppAdd(t, dsPolicy(t), "planned_protected_changes: false") + second("    "+ppOn+"\n"), both},
			// The other keys keep their own rule and their messages.
			{"decide_on_spec on guard-violation", ppAdd(t, dsPolicy(t), dsOn), "render: policy.yaml: decide_on_spec is only allowed on the rule product-go-no-go, found on 'guard-violation' in 'process'"},
			{"skip_for_owner_topics 'yes', this one on", ppAdd(t, dsPolicy(t, "skip_for_owner_topics: 'yes'"), ppOn), "render: policy.yaml: skip_for_owner_topics must be true or false, got 'yes'"},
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
				before = tree(t, earlier)
			}
		}
	})

	t.Run("AC1 — the template names the key in a comment under the rule, off", func(t *testing.T) {
		tpl := read(t, kitDir(t), "templates", ".factory", "policy.yaml")
		rule := block(tpl, strings.TrimSuffix(ppRuleID, "\n"), "  - id: ") + "\n"
		if !strings.Contains(rule, "\n    # "+ppOn+"\n") || strings.Count(tpl, ppOn) != 1 {
			t.Fatalf("no line `    # %s` under the rule:\n%s", ppOn, rule)
		}
		if d := dsDiffer(t, ppHome(t, "default", strings.Replace(tpl, "# "+ppOn, ppOn, 1)), ppRender(t, "default", ppOn)); len(d) != 0 {
			t.Errorf("the template's line without its # differs from the key on in %v", d)
		}
	})

	t.Run("AC1 — on, only FLOW.md and seven bots change, and every placeholder is filled", func(t *testing.T) {
		for _, name := range []string{"default", "gitlab", "prefixed"} {
			prefix := ""
			if name == "prefixed" {
				prefix = "shop-"
			}
			want := []string{"FLOW.md"}
			for _, b := range []string{"dev", "gatekeeper", "release", "review", "spec", "spec-review", "tests"} {
				want = append(want, "bots/"+prefix+b+"/SOUL.md")
			}
			for _, c := range ppCombos {
				off, on := ppRender(t, name, "", c.lines...), ppRender(t, name, ppOn, c.lines...)
				got := dsDiffer(t, off, on)
				if !reflect.DeepEqual(sortedCopy(got), sortedCopy(want)) {
					t.Errorf("%s, %s: on changes %v, want %v", name, c.name, got, want)
				}
				for f, text := range tree(t, on) {
					if strings.Contains(text, "{{") {
						t.Errorf("%s, %s: %s holds {{", name, c.name, f)
					}
				}
			}
		}
	})

	t.Run("AC1 — FLOW.md gains one numbered rule that names the option", func(t *testing.T) {
		for _, c := range ppCombos {
			off, on := strings.Split(read(t, ppRender(t, "default", "", c.lines...), "FLOW.md"), "\n"), strings.Split(read(t, ppRender(t, "default", ppOn, c.lines...), "FLOW.md"), "\n")
			var added []string
			i := 0
			for _, l := range on {
				if i < len(off) && l == off[i] {
					i++
				} else if strings.TrimSpace(l) != "" {
					added = append(added, l)
				}
			}
			if i != len(off) {
				t.Fatalf("%s: FLOW.md lost or changed the line %q", c.name, off[i])
			}
			rules := 0
			for _, l := range added {
				if regexp.MustCompile(`^[0-9]+\. `).MatchString(l) {
					rules++
				}
			}
			if rules != 1 || !regexp.MustCompile(`^[0-9]+\. `).MatchString(added[0]) {
				t.Fatalf("%s: FLOW.md gains %d rules, want one: %q", c.name, rules, added)
			}
			mentions(t, c.name+": the new rule", strings.Join(added, "\n"), "`planned_protected_changes")
		}
	})
}

func sortedCopy(list []string) []string {
	out := append([]string{}, list...)
	sort.Strings(out)
	return out
}

// ppSquad is a reference profile rendered with the option off and on, decide_on_spec off or on:
// each bot's SOUL, and what the option adds to it.
type ppSquad struct {
	rendered
	where        string
	decide       bool
	off, on, add map[string]string
}

func ppSquads(t *testing.T) []ppSquad {
	t.Helper()
	var all []ppSquad
	for _, r := range renderAll(t) {
		for _, decide := range []bool{false, true} {
			s := ppSquad{rendered: r, where: r.name, decide: decide, off: map[string]string{}, on: map[string]string{}, add: map[string]string{}}
			var others []string
			if decide {
				s.where, others = r.name+", decide_on_spec on", []string{dsOn}
			}
			off, on := ppRender(t, r.name, "", others...), ppRender(t, r.name, ppOn, others...)
			for _, b := range r.roles() {
				s.off[b], s.on[b] = read(t, off, "bots", b, "SOUL.md"), read(t, on, "bots", b, "SOUL.md")
				s.add[b] = dsAdded(s.off[b], s.on[b])
			}
			all = append(all, s)
		}
	}
	return all
}

// verb is the command of cr-protected as a SOUL gives it.
func (s ppSquad) verb(declared bool) string {
	c := s.cmd("cr-protected", "<pr> --issue <n> --clone "+goldenClone)
	if declared {
		c += " --declared"
	}
	return "`" + c + "`"
}

// The verb is always called whole: the same arguments in every bot (<t> is the topic in the
// gatekeeper's human decisions and in release's queue).
func TestPlannedChangesTheCommandIsWhole(t *testing.T) {
	t.Run("AC2, AC4, AC9, AC10 — every cr-protected command has its arguments", func(t *testing.T) {
		n := 0
		for _, s := range ppSquads(t) {
			whole := regexp.MustCompile("^" + regexp.QuoteMeta(s.cmd("cr-protected", "<pr> --issue ")) + "<[nt]>" + regexp.QuoteMeta(" --clone "+goldenClone) + "( --declared)?$")
			for b, soul := range s.on {
				for _, c := range s.commands(soul) {
					if strings.HasPrefix(c, s.forge()+"cr-protected") {
						n++
						if !whole.MatchString(c) {
							t.Errorf("%s: %s runs %q", s.where, b, c)
						}
					}
				}
			}
			for b, soul := range s.off {
				if strings.Contains(soul, "cr-protected") {
					t.Errorf("%s: off, %s names cr-protected", s.where, b)
				}
			}
		}
		if n == 0 {
			t.Error("no bot runs cr-protected")
		}
	})
}

func TestPlannedChangesTheSpecDeclaresItsFiles(t *testing.T) {
	squads := ppSquads(t)
	t.Run("AC2 — the section, right after Existing checks changed", func(t *testing.T) {
		for _, s := range squads {
			soul, add := s.on["spec"], s.add["spec"]
			hasAll(t, s.where+": spec", add, "## Protected files", "` is a copy of `", "` has exactly this content:", "`None`")
			mentions(t, s.where+": spec's new text", add, `\balways\b`, "\\bbackticks?\\b|```")
			var items []string
			for _, m := range regexp.MustCompile("(?m)^\\s+- [*`# ]*(Existing checks changed|Protected files|Technical impact)\\b").FindAllStringSubmatch(soul, -1) {
				items = append(items, m[1])
			}
			if want := []string{"Existing checks changed", "Protected files", "Technical impact"}; !reflect.DeepEqual(items, want) {
				t.Errorf("%s: the sections of the spec are listed as %v, want %v", s.where, items, want)
			}
		}
	})
	t.Run("AC2 — spec-review runs the verb and requests changes", func(t *testing.T) {
		for _, s := range squads {
			add := s.add["spec-review"]
			hasAll(t, s.where+": spec-review", add, s.verb(true))
			mentions(t, s.where+": spec-review's new text", add, `\bProtected files\b`, `\bChanges requested\b|\brequests? changes\b`, `\bmissing\b`, `\bexit(s|ed)?( code)? 5\b`, `\b(not|never) declared?\b|\bundeclared\b`)
		}
	})
}

// cutAt is the part of a SOUL from the line starting with start to the one starting with end.
func cutAt(t *testing.T, where, soul, start, end string) string {
	t.Helper()
	b := block(soul, start, end)
	if b == "" {
		t.Fatalf("%s: no line starts with %q", where, start)
	}
	return b
}

func TestPlannedChangesTheSpecGateAsks(t *testing.T) {
	squads := ppSquads(t)
	const gate, relay, release, locks = "**Input 1", "**Input 2", "**The release Go, after review.**", "**Input 3"
	t.Run("AC4 — the verb is run at the gate, and a declaration is always asked", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": the gatekeeper's Input 1"
			add := dsAdded(s.off["gatekeeper"], cutAt(t, where, s.on["gatekeeper"], gate, relay))
			hasAll(t, where, add, s.verb(true), ppFiles, ppAsk)
			mentions(t, where, add, "`none`", "`declared <B>`", "`guard-violation`", `\balways\b`)
			says(t, where, add, "that the files come after Context", regexp.QuoteMeta(ppFiles), `\*\*Context`)
			says(t, where, add, "that the marker comes after factory:next", regexp.QuoteMeta(ppAsk), `\bfactory:next\b`)
		}
	})
	t.Run("AC4 — the one exception is a Go on the same blob, with no later No-go", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": the gatekeeper's Input 1"
			add := dsAdded(s.off["gatekeeper"], cutAt(t, where, s.on["gatekeeper"], gate, relay))
			mentions(t, where, add, "\\blatest\\b.{0,40}factory:protected-go", "\\btrusted\\b", "\\bblob=<B>", `\bno later\b.{0,60}\bNo-go\b`)
			if s.decide {
				says(t, where, add, "that Spec Go holds needs this too", `\bSpec Go holds\b`, `\b(protected|declared|declaration)\b`)
			} else if strings.Contains(s.on["gatekeeper"], "factory:spec-ask") {
				t.Errorf("%s: the option turns decide_on_spec on", where)
			}
		}
	})
	t.Run("AC4 — a declaration that cannot be read is asked without the marker", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": the gatekeeper's Input 1"
			add := dsAdded(s.off["gatekeeper"], cutAt(t, where, s.on["gatekeeper"], gate, relay))
			says(t, where, add, "that exit 1 or 5 is asked without the marker, quoting the message in Context", `\b1 or 5\b|\b5 or 1\b`, "\\bwithout\\b.{0,40}(\\bmarker\\b|factory:protected-ask)", `\bContext\b`)
		}
	})
	t.Run("AC4 — the relay runs the verb again and records the Go on that blob only", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": the gatekeeper's Input 2"
			add := dsAdded(s.off["gatekeeper"], cutAt(t, where, s.on["gatekeeper"], relay, release))
			hasAll(t, where, add, ppGo)
			mentions(t, where, add, "`human:go`", "blob=<A>", `\bagain\b`)
			says(t, where, add, "that `declared <A>` gives the line", "`declared <A>`", regexp.QuoteMeta(ppGo))
			mentions(t, where, add, `\bany other case\b|\botherwise\b|\banything else\b`, "\\bno (such line|`(<!-- )?factory:protected-go)", `\bwhy\b|\breason\b`)
			says(t, where, add, "that a question whose next was factory:ready-for-tests goes back to the gate", "`factory:gate`", "`factory:ready-for-tests`")
			if at := strings.Index(s.on["gatekeeper"], ppGo); at >= 0 && at < strings.Index(s.on["gatekeeper"], relay) {
				t.Errorf("%s: the line is written before a human decided", where)
			}
		}
	})
	t.Run("AC4 — the rest of the gatekeeper's decisions and its locks do not change", func(t *testing.T) {
		for _, s := range squads {
			for _, x := range [][2]string{{"- `human:no-go`: comment the decision", "- **The `split refused`"}, {locks, "**Input 4"}, {"**Input 4", "**My escalations"}} {
				a, b := block(s.off["gatekeeper"], x[0], x[1]), block(s.on["gatekeeper"], x[0], x[1])
				if a == "" || a != b {
					t.Errorf("%s: %q changed\n%s", s.where, x[0], firstDiff(a, b))
				}
			}
		}
	})
}

func TestPlannedChangesDevAsksForThePush(t *testing.T) {
	squads := ppSquads(t)
	t.Run("AC9 — step 4 names the verb before cr-ready", func(t *testing.T) {
		for _, s := range squads {
			step := collapse(cutAt(t, s.where+": dev", s.on["dev"], "4. ", "**What I don't do"))
			verb, ready := strings.Index(step, "cr-protected"), strings.Index(step, "forge cr-ready ")
			if verb < 0 || ready < 0 || verb > ready {
				t.Errorf("%s: dev's step 4 names cr-protected at %d and runs cr-ready at %d, want the first before the second", s.where, verb, ready)
			}
			hasAll(t, s.where+": dev", s.add["dev"], s.verb(false))
		}
	})
	t.Run("AC9 — each first line has its action", func(t *testing.T) {
		for _, s := range squads {
			mentions(t, s.where+": dev's new text", s.add["dev"], "`none`", "`green\\b", "`planned\\b", "`waiting\\b", "`red\\b", "`push\\b")
			says(t, s.where+": dev's new text", s.add["dev"], "that waiting is run again", "`waiting\\b", `\bagain\b`)
		}
	})
	t.Run("AC9 — the comment is the spec's", func(t *testing.T) {
		for _, s := range squads {
			hasLines(t, s.where+": dev", s.on["dev"],
				"### 🛡️ Needs a human",
				"**Rule:** guard-violation  ·  **Question:** Will you push the planned protected file(s) of #<n>: <paths>?",
				"**Context:** Your Go on the spec covers them (<link to the relay with the `factory:protected-go` line>), and no bot may change them. The guard then turns red for them only, as planned. <when asked again: what is different since>",
				"<the printed command, in a code block>",
				"**If `human:go`:** you have pushed; dev checks the commit and goes on  ·  **If `human:no-go`:** the topic and its PR are closed as not planned",
				"<!-- factory:next=factory:ready-for-dev -->")
			mentions(t, s.where+": dev's new text", s.add["dev"], "`factory:needs-human`", `\bOrca\b`)
		}
	})
	t.Run("AC9 — what a refusal needs", func(t *testing.T) {
		for _, s := range squads {
			where, add := s.where+": dev's new text", s.add["dev"]
			hasAll(t, where, add, "no Go on the declared files of this spec", "not a file of the branch yet", ppFiles, "factory:protected-ask", s.verb(true))
			mentions(t, where, add, `\bexit(s|ed)?( code)? 5\b`, `\bexit(s|ed)?( code)? 1\b`, `\btwice\b`, `\bquot(e|es|ing)\b`)
			says(t, where, add, "that the owner takes a commit with other files out of the branch, and no bot rewrites history", `\bcommit\b`, `\bout of the branch\b`, `\bhistory\b`)
		}
	})
	t.Run("AC9 — a Go alone is not enough, and a missing file is no attempt", func(t *testing.T) {
		for _, s := range squads {
			where, add := s.where+": dev's new text", s.add["dev"]
			mentions(t, where, add, `\bGo\b[^.]{0,60}\b(alone|by itself|not enough|never)\b`, `\bfirst\b`)
			says(t, where, add, "that a check that fails for a file not in the branch yet is no dev-attempts attempt", "`dev-attempts`", `\b(not|never|no)\b`, `\b(declared|planned|protected)\b`)
		}
	})
	t.Run("AC9 — in Update from main, dev and tests run the verb on a red guard", func(t *testing.T) {
		for _, s := range squads {
			for _, b := range []string{"dev", "tests"} {
				where := s.where + ": " + b + "'s Update from main"
				add := dsAdded(s.off[b], cutAt(t, where, s.on[b], "## Update from main", "## "))
				hasAll(t, where, add, s.verb(false))
				mentions(t, where, add, "`guard-violation`", "`none`", "`red\\b", `\bexit(s|ed)?( code)? 0\b`)
				for _, u := range units(s.on[b]) {
					if strings.Contains(u, "a red guard escalates under") && !regexp.MustCompile(`(?i)cr-protected|\bplanned\b`).MatchString(u) {
						t.Errorf("%s: it still says, with no exception: %s", where, u)
					}
				}
			}
		}
	})
}

func TestPlannedChangesTheReleaseGoIsEnough(t *testing.T) {
	squads := ppSquads(t)
	t.Run("AC10 — review: a planned red is not a finding, and the Release Go check does not change", func(t *testing.T) {
		for _, s := range squads {
			where, add := s.where+": review's new text", s.add["review"]
			hasAll(t, where, add, s.verb(false))
			says(t, where, add, "that with `planned <H>` the red guard is not a finding", "`planned <H>`", `\b(not|never|no) (a )?finding\b`)
			a, b := block(s.off["review"], "**Release Go check:**", "**Noise rule:**"), block(s.on["review"], "**Release Go check:**", "**Noise rule:**")
			if a == "" || a != b {
				t.Errorf("%s: the Release Go check changed\n%s", s.where, firstDiff(a, b))
			}
		}
	})
	t.Run("AC10 — the gatekeeper names the planned red in the release question", func(t *testing.T) {
		for _, s := range squads {
			where, add := s.where+": the gatekeeper's new text", s.add["gatekeeper"]
			hasAll(t, where, add, s.verb(false), "`release, guard-violation`",
				"**Planned red:** <the printed lines>, as the spec you approved plans (<link to the `factory:protected-go` comment>). No other check is red. Your Go is enough to merge, unless your repo requires the guard's check: then only you can merge.")
			mentions(t, where, add, "`planned <H>`", `\bafter\b.{0,20}\*\*Commit:\*\*`)
		}
	})
	t.Run("AC10 — a file still to push, or a refusal, sends the topic back to dev", func(t *testing.T) {
		for _, s := range squads {
			where, add := s.where+": the gatekeeper's new text", s.add["gatekeeper"]
			back := "`" + s.cmd("issue-labels", "<n> --remove factory:gate,factory:in-progress --add factory:ready-for-dev") + "`"
			hasAll(t, where, add, back)
			says(t, where, add, "that push or exit 5 asks nothing and goes back to dev, quoting the output", "`push\\b", `\bexit(s|ed)?( code)? 5\b`, regexp.QuoteMeta(back), `\bquot(e|es|ing)\b`)
		}
	})
	t.Run("AC10 — the release Go holds with the planned red", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": the gatekeeper's release Go"
			b := cutAt(t, where, s.on["gatekeeper"], "**The release Go, after review.**", "**Input 3")
			says(t, where, b, "that the Go holds with `planned <H>`, on review's result=same", "`planned <H>`", "`result=same`", `\bcr-checks\b`)
			mentions(t, where, dsAdded(s.off["gatekeeper"], b), "`guard-violation`")
			for _, u := range units(b) {
				if regexp.MustCompile(`(?i)never keep a Go on a CI that is not green`).MatchString(u) && !regexp.MustCompile(`(?i)\bplanned\b`).MatchString(u) {
					t.Errorf("%s: it still says, with no exception: %s", where, u)
				}
			}
		}
	})
	t.Run("AC10 — release merges on planned, and only on planned", func(t *testing.T) {
		for _, s := range squads {
			where, add := s.where+": release's new text", s.add["release"]
			hasAll(t, where, add, s.verb(false))
			says(t, where, add, "that the verb runs when cr-checks does not exit 0", `\bcr-checks\b`, `\bcr-protected\b`)
			mentions(t, where, add, "`planned <H>`", "`none: CI not green`", `\bquot(e|es|ing)\b`, `\bplanned red\b`)
			says(t, where, add, "that the planned red may be why the forge refuses the merge", "`none: PR not mergeable`", `\bplanned red\b`)
			if a, b := mergeCommands(s, s.off["release"]), mergeCommands(s, s.on["release"]); len(a) == 0 || !reflect.DeepEqual(uniq(a), uniq(b)) {
				t.Errorf("%s: release merges with %q, today with %q", s.where, b, a)
			}
			for _, u := range units(s.on["release"]) {
				if regexp.MustCompile(`(?i)never merge on a CI that is not green`).MatchString(u) && !regexp.MustCompile(`(?i)\bplanned\b`).MatchString(u) {
					t.Errorf("%s: it still says, with no exception: %s", s.where, u)
				}
			}
		}
	})
}

func mergeCommands(s ppSquad, soul string) []string {
	var out []string
	for _, c := range s.commands(soul) {
		if strings.HasPrefix(c, s.forge()+"cr-merge ") {
			out = append(out, c)
		}
	}
	return out
}

func uniq(list []string) map[string]bool {
	out := map[string]bool{}
	for _, x := range list {
		out[x] = true
	}
	return out
}

func TestTheDocumentsTellPlannedChanges(t *testing.T) {
	kit := kitDir(t)
	doc := func(path ...string) string { return read(t, append([]string{kit, "docs"}, path...)...) }
	const option = "`planned_protected_changes"
	t.Run("AC11 — docs/configuration.md describes the option next to the two others", func(t *testing.T) {
		policy := block(doc("configuration.md"), "## The policy", "## ")
		if !strings.Contains(policy, "`decide_on_spec") || !strings.Contains(policy, option) {
			t.Fatalf("The policy does not name %s next to the two others", option)
		}
		const where = "docs/configuration.md, The policy"
		mentions(t, where, policy, "`guard-violation` rule|rule `guard-violation`", "\\bProtected files\\b", "` is a copy of `", "` has exactly this content:", `\byou push\b`, `\bspec gate\b`)
		says(t, where, policy, "what no spec may declare", "`\\.factory/policy\\.yaml`", "`\\.factory/project\\.yaml`", `\bnever\b|\bno spec\b|\bcannot\b`)
		mentions(t, where, policy, `\brequired check\b|\brequires?\b.{0,40}\bcheck\b`, `\bonly you\b|\byou merge\b|\bmerge (it )?yourself\b`)
	})
	t.Run("AC11 — how-it-works and the four bots' pages name the option", func(t *testing.T) {
		for _, p := range [][]string{{"how-it-works.md"}, {"bots", "spec.md"}, {"bots", "gatekeeper.md"}, {"bots", "dev.md"}, {"bots", "release.md"}} {
			if !strings.Contains(doc(p...), option) {
				t.Errorf("docs/%s does not name %s`", strings.Join(p, "/"), option)
			}
		}
	})
	// A release moves the entry under its version: the section that links #116 is the one read.
	t.Run("AC11 — CHANGELOG.md has an entry", func(t *testing.T) {
		for _, sec := range strings.Split(read(t, kit, "CHANGELOG.md"), "\n## ") {
			if strings.Contains(sec, "/issues/116)") {
				says(t, "the changelog section of #116", sec, "the option", option)
				return
			}
		}
		t.Errorf("no section of CHANGELOG.md links #116")
	})
}
