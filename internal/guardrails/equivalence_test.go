package guardrails

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TEMPORARY (#59 step 3, first commit only): the old tests/guardrails.sh and this package run on
// the same kit copies, and their findings must be the same, line for line: on the kit, on each
// mutation of criteria 14-15 and the positive case, and on further regressions. Removed with the
// old version in the next commit.

// regressions are further breaks of a guardrail, each caught by the old checks.
var regressions = map[string]func(c string) error{
	"r1 discovery claims without the lock": edit{"squad/bots/discovery/SOUL.md",
		"--without {{support_label}}:triaged --lock factory:in-progress`", "--without {{support_label}}:triaged`"}.apply,
	"r2 factory:blocked declared twice": edit{"squad/labels.yaml", "  - { name: \"factory:human-owned\",",
		"  - { name: \"factory:blocked\", color: \"e4e669\", description: \"dup\" }\n  - { name: \"factory:human-owned\","}.apply,
	"r3 the relay no longer skips a locked topic": edit{"squad/automations.yaml",
		"--without factory:in-progress,factory:human-owned | grep", "--without factory:human-owned | grep"}.apply,
	"r4 Ship is run by the review bot": edit{"squad/automations.yaml", "  - bot: release\n    name: \"Ship\"",
		"  - bot: review\n    name: \"Ship\""}.apply,
	"r5 FLOW.md loses the lock sentence": edit{"squad/FLOW.md",
		"**One bot at a time on a topic**: the `factory:in-progress` label is the lock.", "**One bot at a time on a topic**, mostly."}.apply,
	"r6 the foreman takes any answer": edit{"squad/bots/foreman/SOUL.md",
		"Only {{owner}}'s answer in Orca counts: the new kit is code this server will run.", "Any answer counts."}.apply,
	"r7 release may merge without human:go": edit{"squad/bots/release/SOUL.md",
		"**What I don't do:** merge without `human:go`, change code", "**What I don't do:** change code"}.apply,
	"r8 the foreman bot is gone": func(c string) error { return os.RemoveAll(filepath.Join(c, "squad/bots/foreman")) },
	"r9 tests may change more than the tests folder": edit{"squad/bots/tests/SOUL.md",
		"**change only `{{tests}}`**", "**change mostly `{{tests}}`**"}.apply,
	"r10 a never item moves out of the never-list": func(c string) error {
		line := "- Edit `{{squad_home}}/`, the policy, the CI workflows or these protected paths: {{protected}}.\n"
		if err := (edit{common, line, ""}).apply(c); err != nil {
			return err
		}
		return edit{common, "**Comments: trusted authors only**", "**Comments: trusted authors only**\n\n" + strings.TrimSuffix(line, "\n")}.apply(c)
	},
	"r11 the gatekeeper's relay claim loses its lock": edit{"squad/bots/gatekeeper/SOUL.md",
		"--any human:go,human:no-go --lock factory:in-progress", "--any human:go,human:no-go"}.apply,
	"r12 comments.py writes an untrusted review on stderr": edit{"squad/comments.py", "import json\n",
		"import json\nimport atexit\natexit.register(lambda: sys.stderr.write('GRMARK-review-03-END\\n'))\n"}.apply,
	"r13 factory:needs-human is no longer a label": func(c string) error {
		b, err := os.ReadFile(filepath.Join(c, "squad/labels.yaml"))
		if err != nil {
			return err
		}
		for _, l := range strings.Split(string(b), "\n") {
			if strings.Contains(l, `"factory:needs-human"`) {
				return edit{"squad/labels.yaml", l + "\n", ""}.apply(c)
			}
		}
		return fmt.Errorf("no factory:needs-human line")
	},
	"r14 automations.yaml no longer parses once rendered": edit{"squad/automations.yaml", "    name: \"Ship\"",
		"    name: \"Ship\n   bad: ["}.apply,
}

var colours = regexp.MustCompile("\x1b\\[[0-9;]*m")

// oldFindings runs the old tests/guardrails.sh of the kit on the copy, from /, as mutations.sh
// did: its plain output without the heading.
func oldFindings(t *testing.T, kit, c string) string {
	t.Helper()
	for _, f := range []string{"tests/guardrails.sh", "tests/guardrails"} {
		if err := copyTree(filepath.Join(kit, f), filepath.Join(c, f)); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", filepath.Join(c, "tests/guardrails.sh"))
	cmd.Dir = "/"
	cmd.Env = append(envWithout("SQUAD_RENDER_PYTHON", "PYTHONDONTWRITEBYTECODE"), "SQUAD_RENDER_PYTHON=1", "PYTHONDONTWRITEBYTECODE=1")
	out, _ := cmd.CombinedOutput()
	s := colours.ReplaceAllString(string(out), "")
	return strings.TrimPrefix(s, "Guardrail checks (#63)\n")
}

func TestOldAndNewGuardrailsFindTheSame(t *testing.T) {
	need(t, "python3", "bash", "sha256sum")
	kit := kitDir(t)
	cases := map[string]func(c string) error{"clean kit": func(string) error { return nil },
		"positive": func(c string) error { return applyAll(c, positive) }}
	for k := 0; k <= 15; k++ {
		cases[fmt.Sprintf("mutation-%d", k)] = mutations[k].apply
	}
	for name, f := range regressions {
		cases[name] = f
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := kitCopy(t, kit)
			if err := change(c); err != nil {
				t.Fatal(err)
			}
			refresh(t, c)
			old := oldFindings(t, kit, c)
			if !strings.Contains(old, "checks") {
				t.Fatalf("the old guardrails did not run:\n%s", old)
			}
			fail := 0
			for _, renderer := range renderers {
				results := kitResults(t, c, renderer)
				fail = len(failing(results))
				if got := plain(results); got != old {
					t.Errorf("%s: the findings differ from tests/guardrails.sh\nold:\n%s\nnew:\n%s", renderer, old, got)
				}
				if name != "clean kit" && name != "positive" && name != "mutation-0" && len(failing(results)) == 0 {
					t.Errorf("%s: %s is caught by no check", renderer, name)
				}
			}
			t.Logf("%s: old and new (render.py and go) agree, line for line: %d of 302 checks fail", name, fail)
		})
	}
}
