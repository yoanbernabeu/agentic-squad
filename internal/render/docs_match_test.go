package render

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Criteria 8 and 11 of specs/133-docs-match-v0-41.md, the render's side: the header of a rendered
// automations.yaml, and the numbers of FLOW.md's rules. The documents' side is in internal/cli.

func goldenNames() []string {
	var names []string
	for name := range goldens {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func TestTheRenderedAutomationsNameSquadRender(t *testing.T) {
	for _, name := range goldenNames() {
		t.Run("AC8 — automations.yaml of the profile "+name, func(t *testing.T) {
			p, err := Load(filepath.Join(project(t, name), ".factory", "project.yaml"), &Kit{Dir: kitDir(t)})
			if err != nil {
				t.Fatal(err)
			}
			out, _ := renderInto(t, project(t, name))
			text := read(t, out, "automations.yaml")
			first, _, _ := strings.Cut(text, "\n")
			if want := "# Rendered by squad render for " + p.Repo() + ". Edit the kit, not this file."; first != want {
				t.Errorf("first line %q, want %q", first, want)
			}
			for _, old := range []string{"forge.py", "render.py"} {
				if strings.Contains(text, old) {
					t.Errorf("it holds %s", old)
				}
			}
		})
	}
}

func TestTheRulesOfFlowAreNumberedInOrder(t *testing.T) {
	fixed := map[int]string{
		7:  "**The owner may take a topic out of the squad**",
		8:  "**A topic branch follows",
		9:  "**A topic waits for the owner's decision**",
		10: "**Release ships one topic at a time",
	}
	options := []string{"decide_on_spec", "planned_protected_changes", "arbitrate", "owner_may_skip_tests"} // in the order of their rules
	number := regexp.MustCompile(`^([0-9]+)\. (.*)$`)
	for _, name := range goldenNames() {
		for bits := 0; bits < 1<<len(options); bits++ {
			var on, lines, disputes []string
			for i, o := range options {
				if bits&(1<<i) != 0 {
					on = append(on, o)
				}
			}
			has := func(o string) bool { return strings.Contains(" "+strings.Join(on, " ")+" ", " "+o+" ") }
			if has("decide_on_spec") {
				lines = append(lines, dsOn)
			}
			if has("owner_may_skip_tests") {
				lines = append(lines, stOn)
			}
			if has("arbitrate") {
				disputes = arBoth
			}
			policy := arPolicy(t, disputes, lines...)
			if has("planned_protected_changes") {
				policy = ppAdd(t, policy, ppOn)
			}
			t.Run(fmt.Sprintf("AC11 — profile %s, options %v", name, on), func(t *testing.T) {
				flow := read(t, arHome(t, name, policy), "FLOW.md")
				rules := block(flow, "## The rules of the game", "#")
				if rules == "" {
					t.Fatal("FLOW.md has no section The rules of the game")
				}
				var got, want []string
				var texts []string
				for _, l := range strings.Split(rules, "\n") {
					if m := number.FindStringSubmatch(l); m != nil {
						got, texts = append(got, m[1]), append(texts, m[2])
					}
				}
				for i := 1; i <= 10+len(on); i++ {
					want = append(want, fmt.Sprint(i))
				}
				if strings.Join(got, " ") != strings.Join(want, " ") {
					t.Fatalf("the rules are numbered %v, want %v", got, want)
				}
				for i, start := range fixed {
					if !strings.HasPrefix(texts[i-1], start) {
						t.Errorf("rule %d starts with %.60q, want %q", i, texts[i-1], start)
					}
				}
				for i, o := range on {
					if !strings.Contains(texts[10+i], "`"+o+": true`") {
						t.Errorf("rule %d is %.80q, want the rule of %s", 11+i, texts[10+i], o)
					}
				}
			})
		}
	}
}
