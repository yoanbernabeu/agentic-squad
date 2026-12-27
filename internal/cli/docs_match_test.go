package cli

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// The criteria of specs/133-docs-match-v0-41.md on the texts: the docs, the templates, the site and
// the drawings say what v0.41.0 does. The strings are the spec's, compared with the whitespace
// collapsed; the wording around them is free. `squad forge --help` (criterion 6) is tested in
// cmd/squad, the rendered files (8 and 11) in internal/render.

// flat is a text on one line; in a YAML file, without the # that starts a comment line.
func flat(path, text string) string {
	if strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml") {
		text = regexp.MustCompile(`(?m)^[ \t]*#`).ReplaceAllString(text, "")
	}
	return strings.Join(strings.Fields(text), " ")
}

func flatFile(t *testing.T, path string) string { t.Helper(); return flat(path, kitText(t, path)) }

// part is a section of a Markdown file, on one line.
func part(t *testing.T, path, heading string) string {
	t.Helper()
	return flat(path, section(t, path, heading))
}

func holds(t *testing.T, where, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("%s does not hold %q", where, w)
		}
	}
}

func lacks(t *testing.T, where, text string, old ...string) {
	t.Helper()
	for _, w := range old {
		if strings.Contains(text, w) {
			t.Errorf("%s still holds %q", where, w)
		}
	}
}

// row is the line of a Markdown table that starts with these cells.
func row(t *testing.T, path, start string) string {
	t.Helper()
	for _, l := range strings.Split(kitText(t, path), "\n") {
		if strings.HasPrefix(l, start) {
			return flat(path, l)
		}
	}
	t.Fatalf("%s has no row %q", path, start)
	return ""
}

// docBlocks are the paragraphs and the top-level bullets of a Markdown text, each on one line.
func docBlocks(text string) []string {
	var out []string
	for _, p := range regexp.MustCompile(`\n[ \t]*\n|\n- `).Split("\n"+text, -1) {
		if p = flat("", p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// near tells whether a block that holds what, read with the `before` blocks before it, matches re.
func near(text, what string, before int, re string) bool {
	b := docBlocks(text)
	for i := range b {
		if strings.Contains(b[i], what) && regexp.MustCompile(re).MatchString(strings.Join(b[max(0, i-before):i+1], " ")) {
			return true
		}
	}
	return false
}

const (
	troubleshooting = "docs/troubleshooting.md"
	manualSetup     = "docs/manual-setup.md"
	installSkill    = ".claude/skills/install-squad/SKILL.md"
	homePage        = "site/src/pages/index.astro"
	templateProfile = "templates/.factory/project.yaml"
	templatePolicy  = "templates/.factory/policy.yaml"
	examplePolicy   = "examples/la-douloureuse/.factory/policy.yaml"
)

func TestAStuckTopicCanBeUnlockedOnBothForges(t *testing.T) {
	const (
		stuck   = "## A topic keeps `factory:in-progress` and no bot works on it"
		unread  = "## A bot stops with `forge: issue-taken: cannot read #<n>`"
		silent  = "## An automation never runs, and nothing says why"
		byGh    = "gh issue edit <n> -R <repo> --remove-label factory:in-progress"
		either  = "`gh`, or `glab` on GitLab"
		unlocks = "issue-labels -R <repo> <n> --remove factory:in-progress"
	)
	t.Run("AC1 — the section of a stuck topic gives the command of both forges", func(t *testing.T) {
		text := part(t, troubleshooting, stuck)
		holds(t, "the section", text, "<home>/bin/squad forge "+unlocks, "GitLab", "the `orca` user", "~/.squad-<bot_prefix>", byGh)
		if !near(section(t, troubleshooting, stuck), byGh, 1, `\bGitHub\b`) {
			t.Errorf("%q is not given for GitHub", byGh)
		}
	})
	t.Run("AC1 — the section of an unreadable issue reads it with squad forge", func(t *testing.T) {
		text := part(t, troubleshooting, unread)
		holds(t, "the section", text, "<home>/bin/squad forge issue-view -R <repo> <n>", either)
		lacks(t, "the section", text, "gh issue view")
	})
	t.Run("AC1 — the section of a silent automation names gh and glab", func(t *testing.T) {
		holds(t, "the section", part(t, troubleshooting, silent), either)
	})
	for _, c := range []struct{ forge, config, repo, call, input string }{
		{"GitHub", forgetest.GitHubJSON, "o/r", "gh issue edit 7 -R o/r --remove-label factory:in-progress", ""},
		{"GitLab", forgetest.GitLabJSON, "grp/sub/proj", "glab api", `{"remove_labels": "factory:in-progress"}`},
	} {
		t.Run("AC1 — the unlock command removes the lock and adds nothing, on "+c.forge, func(t *testing.T) {
			env := forgetest.NewEnv(t, c.config)
			env.Fake.On(c.call, forgetest.Answer{Out: `{"iid": 7, "web_url": "https://x/7"}`})
			args := strings.Fields(strings.NewReplacer("<repo>", c.repo, "<n>", "7").Replace(unlocks))
			if rc := run(env, args...); rc != 0 {
				t.Fatalf("exit %d, stderr %q", rc, env.ErrBuf.String())
			}
			if len(env.Fake.Calls) != 1 {
				t.Fatalf("calls %q, want one", env.Fake.Lines())
			}
			call := env.Fake.Calls[0]
			if c.input == "" {
				if got := strings.Join(call.Argv, " "); got != c.call {
					t.Errorf("call %q, want %q", got, c.call)
				}
				return
			}
			line := forgetest.Line(call.Argv)
			if !strings.Contains(line, "PUT") || !strings.Contains(line, P+"/issues/7") || flat("", call.Input) != c.input {
				t.Errorf("call %q with %q, want a PUT of issue 7 with %s", line, call.Input, c.input)
			}
		})
	}
}

func TestOneServerVersionAndSize(t *testing.T) {
	for _, path := range []string{homePage, "README.md", "docs/quick-start.md", installSkill} {
		t.Run("AC2 — "+path, func(t *testing.T) {
			text := flat(path, strings.ReplaceAll(kitText(t, path), "&nbsp;", " "))
			holds(t, path, text, "Ubuntu 24.04", "4 vCPU", "8 GB")
			if path == homePage {
				lacks(t, path, text, "4 GB", "Any Ubuntu")
			}
		})
	}
}

func TestSettingsReadOnlyAtInstall(t *testing.T) {
	const doc = "docs/configuration.md"
	t.Run("AC3 — configuration.md has the section", func(t *testing.T) {
		holds(t, "the section", part(t, doc, "### Settings read only at install"),
			"toolchain.node", "NODE_MAJOR", "SQUAD_MODEL", "install/bootstrap.sh", "sync", "claude-opus-5-6",
			"all the other options of the first run", "while no bot is working",
			"TS_HOSTNAME=<name> NODE_MAJOR=<major> SQUAD_MODEL=<model> bash bootstrap.sh")
	})
	for _, start := range []string{"| `toolchain.node` |", "| `agent`, `model` |"} {
		t.Run("AC3 — the row "+start+" links the section", func(t *testing.T) {
			holds(t, "the row", row(t, doc, start), "#settings-read-only-at-install")
		})
	}
	t.Run("AC3 — configuration.md no longer says that a sync changes them", func(t *testing.T) {
		lacks(t, doc, flatFile(t, doc), "Installs this Node.js major version on the server", "stays `model`")
	})
	t.Run("AC3 — the manual gives SQUAD_MODEL to the bootstrap", func(t *testing.T) {
		holds(t, "row 3.2", row(t, manualSetup, "| 3.2 |"), "NODE_MAJOR=24 SQUAD_MODEL=<model> bash bootstrap.sh")
		holds(t, "section 3", part(t, manualSetup, "## 3. The server"), "`TS_HOSTNAME`, `NODE_MAJOR`, `SQUAD_MODEL`")
	})
	t.Run("AC3 — the template says it on the node line", func(t *testing.T) {
		m := regexp.MustCompile(`(?m)^  node:.*$`).FindAllString(kitText(t, templateProfile), -1)
		if len(m) != 1 {
			t.Fatalf("%d node lines, want one", len(m))
		}
		holds(t, "the node line", m[0], "read only at install")
	})
}

func TestTheTrustedAuthorsOfBothForges(t *testing.T) {
	for _, c := range []struct{ name, text string }{
		{"docs/how-it-works.md, Topics that depend on other topics", section(t, "docs/how-it-works.md", "## Topics that depend on other topics")},
		{"docs/squad.md", kitText(t, "docs/squad.md")},
	} {
		t.Run("AC4 — "+c.name, func(t *testing.T) {
			holds(t, c.name, flat("", c.text), "OWNER", "MEMBER", "COLLABORATOR",
				"on GitLab, the Developer role or higher in the project, direct or inherited from a group")
			if !near(c.text, "OWNER", 0, `\bGitHub\b.*\bMEMBER\b.*\bCOLLABORATOR\b|\bMEMBER\b.*\bCOLLABORATOR\b.*\bGitHub\b`) {
				t.Errorf("%s does not give OWNER, MEMBER and COLLABORATOR for GitHub", c.name)
			}
		})
	}
}

func TestUpdatingFromAnotherKitAndTheBoardsAddress(t *testing.T) {
	t.Run("AC5 — the manual tells how to update from a fork or a given version", func(t *testing.T) {
		const heading = "## Updating from a fork or a given version"
		text := part(t, manualSetup, heading)
		holds(t, "the section", text, "KIT_SOURCE", "KIT_FROM", "KIT_VERSION", "yoanbernabeu/agentic-squad", "SHA256SUMS",
			"KIT_SOURCE=<owner>/<repo> ~/agentic-squad/squad/update.sh check",
			"KIT_FROM=~/kit-vX.Y.Z KIT_VERSION=vX.Y.Z ~/agentic-squad/squad/update.sh check")
		if !regexp.MustCompile(`\bapply\b`).MatchString(text) {
			t.Errorf("the section does not name apply")
		}
		if !near(section(t, manualSetup, heading), "Only with `KIT_FROM`", 1, `\bKIT_VERSION\b`) {
			t.Errorf("the section does not say that KIT_VERSION works \"Only with `KIT_FROM`\"")
		}
	})
	t.Run("AC5 — the web board's address and port", func(t *testing.T) {
		const doc, heading = "docs/squad-board.md", "## On your phone: the web board"
		holds(t, "the section", part(t, doc, heading), "BOARD_HOST", "BOARD_PORT", "8787", "board-web.sh remove", "never `0.0.0.0`")
		if !near(section(t, doc, heading), "board-web.sh remove", 0, `(?i)\b(BOARD_HOST|BOARD_PORT|address|port|kept|keeps?)\b`) {
			t.Errorf("the section does not say that a kept address changes only after board-web.sh remove")
		}
	})
}

func TestTheDocsLeadToTheVerbList(t *testing.T) {
	t.Run("AC6 — configuration.md, row forge", func(t *testing.T) {
		holds(t, "the row", row(t, "docs/configuration.md", "| `forge` |"), "<home>/bin/squad forge --help")
	})
	t.Run("AC6 — squad/bots/COMMON.md", func(t *testing.T) {
		text := flatFile(t, "squad/bots/COMMON.md")
		holds(t, "COMMON.md", text, "{{squad_home}}/bin/squad forge --help")
		lacks(t, "COMMON.md", text, "at the head of the file")
	})
}

// commentsAbove are the comment lines just above each line `# <option>` of a policy, back to the
// option or the key before, on one line.
func commentsAbove(policy, option string) []string {
	another := regexp.MustCompile(`^\s*# [a-z_]+: \S+$`)
	lines := strings.Split(policy, "\n")
	var out []string
	for i, l := range lines {
		if strings.TrimSpace(l) != "# "+option {
			continue
		}
		from := i
		for from > 0 && strings.HasPrefix(strings.TrimSpace(lines[from-1]), "#") && !another.MatchString(lines[from-1]) {
			from--
		}
		out = append(out, flat(".yaml", strings.Join(lines[from:i], "\n")))
	}
	return out
}

func TestThePoliciesExplainThemselves(t *testing.T) {
	t.Run("AC7 — the comment of owner_may_skip_tests", func(t *testing.T) {
		above := commentsAbove(kitText(t, templatePolicy), "owner_may_skip_tests: true")
		if len(above) != 1 {
			t.Fatalf("the option is there %d times, want once", len(above))
		}
		holds(t, "the comment", above[0],
			"dev, then review, run the spec's commands on the squad's server, with the bots' rights and no sandbox",
			"read each command before your Go", `docs/configuration.md, "Skipping new tests"`, "Off when absent")
	})
	t.Run("AC7 — the comments of arbitrate", func(t *testing.T) {
		above := commentsAbove(kitText(t, templatePolicy), "arbitrate: true")
		if len(above) != 2 {
			t.Fatalf("the option is there %d times, want twice", len(above))
		}
		for _, c := range above {
			holds(t, "the comment", c, `docs/configuration.md, "Settling disputes between bots"`, "Off when absent")
		}
	})
	t.Run("AC7 — every option of the template stays off", func(t *testing.T) {
		data, err := pyyaml.Load(kitText(t, templatePolicy))
		must(t, err)
		rules := 0
		for _, moment := range []string{"always", "spec", "process", "size"} {
			list, _ := data.(*pyyaml.Map).Get(moment).([]any)
			for _, r := range list {
				rules++
				for _, k := range []string{"skip_for_owner_topics", "decide_on_spec", "owner_may_skip_tests", "arbitrate", "planned_protected_changes"} {
					if m := r.(*pyyaml.Map); m.Has(k) {
						t.Errorf("the rule %v has the key %s", m.Get("id"), k)
					}
				}
			}
		}
		if rules == 0 {
			t.Fatal("the template has no rule")
		}
	})
	t.Run("AC7 — the example says what its policy changes", func(t *testing.T) {
		const readme = "examples/la-douloureuse/README.md"
		text := flatFile(t, readme)
		holds(t, readme, text, "2 round trips", "3 attempts")
		lacks(t, readme, text, "the default policy")
		lacks(t, examplePolicy, flatFile(t, examplePolicy), "the kit's defaults")
	})
}

func TestNoTextSendsToAnOldName(t *testing.T) {
	// release.yml is a protected file: only the owner pushes it, after dev.
	for _, path := range []string{templateProfile, templatePolicy, examplePolicy, "squad/labels.yaml", ".github/workflows/release.yml"} {
		t.Run("AC8 — no old helper in "+path, func(t *testing.T) {
			lacks(t, path, flatFile(t, path), "forge.py", "render.py")
		})
	}
	for _, path := range []string{"docs/configuration.md", templateProfile} {
		t.Run("AC8 — the example of a test command in "+path, func(t *testing.T) {
			text := flatFile(t, path)
			holds(t, path, text, "test: go test -p 3 ./...")
			lacks(t, path, text, "bash tests/test.sh")
		})
	}
}

func TestWhatTheKitIsMadeOf(t *testing.T) {
	t.Run("AC9 — the site's languages", func(t *testing.T) {
		holds(t, homePage, flatFile(t, homePage), "programmingLanguage: ['Go', 'Shell']")
	})
	t.Run("AC9 — CONTRIBUTING.md", func(t *testing.T) {
		text := flatFile(t, "CONTRIBUTING.md")
		holds(t, "CONTRIBUTING.md", text, "github.com/spf13/cobra", "go.yaml.in/yaml/v3", "the kit's release")
		lacks(t, "CONTRIBUTING.md", text, "standard library only", "the kit's commit")
	})
	t.Run("AC9 — README.md", func(t *testing.T) {
		lacks(t, "README.md", flatFile(t, "README.md"), "Go, no dependency")
	})
	// A protected file: only the owner pushes it, after dev.
	t.Run("AC9 — .github/ISSUE_TEMPLATE/bug.yml asks for the kit's release", func(t *testing.T) {
		data, err := pyyaml.Load(kitText(t, ".github/ISSUE_TEMPLATE/bug.yml"))
		must(t, err)
		body, _ := data.(*pyyaml.Map).Get("body").([]any)
		for _, f := range body {
			field := f.(*pyyaml.Map)
			if field.Get("id") != "versions" {
				continue
			}
			a := field.Get("attributes").(*pyyaml.Map)
			if got, want := a.Get("placeholder"), "Orca x.y.z, Ubuntu 24.04, kit vX.Y.Z"; got != want {
				t.Errorf("placeholder %q, want %q", got, want)
			}
			about, _ := a.Get("description").(string)
			holds(t, "the description", flat("", about), "cat ~/agentic-squad/.kit-version")
			lacks(t, "the description", flat("", about), "git rev-parse")
			return
		}
		t.Fatal("the form has no field versions")
	})
}

func TestTheInstallHasNineSteps(t *testing.T) {
	const doc, drawing, script = "docs/quick-start.md", "docs/img/install.svg", "docs/img/diagrams.py"
	const title = "The install, in nine steps:"
	t.Run("AC10 — no text says eight steps", func(t *testing.T) {
		for _, path := range []string{doc, drawing, script} {
			lacks(t, path, flatFile(t, path), "eight steps")
		}
	})
	t.Run("AC10 — the quick start and the picture's title", func(t *testing.T) {
		holds(t, doc, flatFile(t, doc), "goes through nine steps")
		alt := regexp.MustCompile(`!\[([^\]]*)\]\(img/install\.svg\)`).FindStringSubmatch(flatFile(t, doc))
		if alt == nil || !strings.HasPrefix(alt[1], title) {
			t.Errorf("the picture's text in the quick start is %q, want it to start with %q", alt, title)
		}
		in := regexp.MustCompile(`<title>([^<]*)</title>`).FindStringSubmatch(flatFile(t, drawing))
		if in == nil || !strings.HasPrefix(in[1], title) {
			t.Errorf("the picture's title is %q, want it to start with %q", in, title)
		}
	})
	t.Run("AC10 — the picture has the nine steps", func(t *testing.T) {
		steps := []string{"Questions", "Profile", "Server", "Pairing", "Accounts", "The kit", "The squad", "Web board", "First topic"}
		numbers := strings.Fields("1 2 3 4 5 6 7 8 9")
		count, names := map[string]int{}, []string{}
		for _, m := range regexp.MustCompile(`<text[^>]*>([^<]*)</text>`).FindAllStringSubmatch(kitText(t, drawing), -1) {
			count[m[1]]++
			for _, s := range steps {
				if m[1] == s {
					names = append(names, s)
				}
			}
		}
		for _, n := range numbers {
			if count[n] != 1 {
				t.Errorf("the text %s is there %d times, want once", n, count[n])
			}
		}
		if strings.Join(names, ", ") != strings.Join(steps, ", ") {
			t.Errorf("the steps are %q, want %q", names, steps)
		}
	})
	t.Run("AC10 — the skill keeps its nine steps", func(t *testing.T) {
		text := kitText(t, installSkill)
		holds(t, "the skill", flat("", text), "the 9 steps below")
		var got []string
		for _, m := range regexp.MustCompile(`(?m)^## ([0-9]+)\.`).FindAllStringSubmatch(text, -1) {
			got = append(got, m[1])
		}
		if strings.Join(got, " ") != "1 2 3 4 5 6 7 8 9" {
			t.Errorf("the skill's steps are %v, want 1 to 9", got)
		}
	})
}

func TestTheBotsPagesMatchTheBots(t *testing.T) {
	t.Run("AC12 — gatekeeper.md: every bot applies the rules that concern it", func(t *testing.T) {
		text := flatFile(t, "docs/bots/gatekeeper.md")
		holds(t, "gatekeeper.md", text, "the other bots apply the rules that concern them")
		lacks(t, "gatekeeper.md", text, "the only bot that reads it")
	})
	for _, b := range []string{"tests", "spec-review", "spec"} {
		t.Run("AC12 — "+b+".md names paths.tests", func(t *testing.T) {
			text := flatFile(t, "docs/bots/"+b+".md")
			holds(t, b+".md", text, "paths.tests")
			if b == "tests" {
				holds(t, "tests.md", text, "](../configuration.md#tests-next-to-the-code)")
				lacks(t, "tests.md", text, "tests folder")
			}
		})
	}
	t.Run("AC12 — how-it-works.md: the prechecks that lock nothing", func(t *testing.T) {
		b := docBlocks(section(t, "docs/how-it-works.md", "## The flow"))
		found := false
		for i := range b {
			if !strings.Contains(b[i], "lock nothing") {
				continue
			}
			some := strings.Join(b[i:min(i+5, len(b))], " ") // the names may be a list under the sentence
			all := regexp.MustCompile(`(?i)\bdiscovery\b`).MatchString(some)
			for _, n := range []string{"Relay human decisions", "Stale locks", "Waiting topics"} {
				all = all && strings.Contains(some, n)
			}
			found = found || all
		}
		if !found {
			t.Errorf("The flow does not say that the prechecks of discovery, Relay human decisions, Stale locks and Waiting topics \"lock nothing\"")
		}
	})
	t.Run("AC12 — squad.md: the bots that do not lock", func(t *testing.T) {
		for _, b := range docBlocks(kitText(t, "docs/squad.md")) {
			if strings.HasPrefix(strings.TrimPrefix(b, "- "), "**One issue at a time.**") {
				holds(t, "One issue at a time", b, "except for discovery and the relay of your decisions")
				return
			}
		}
		t.Fatal("docs/squad.md has no bullet One issue at a time")
	})
}

// jsString is the value of an exported constant of site.mjs: its literals, joined.
func jsString(t *testing.T, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)export const ` + name + ` =(.*?);\n`).FindStringSubmatch(kitText(t, "site/src/data/site.mjs"))
	if m == nil {
		t.Fatalf("site.mjs has no %s", name)
	}
	value := ""
	for _, l := range regexp.MustCompile("'((?:[^'\\\\]|\\\\.)*)'|\"((?:[^\"\\\\]|\\\\.)*)\"|`([^`]*)`").FindAllStringSubmatch(m[1], -1) {
		value += regexp.MustCompile(`\\(.)`).ReplaceAllString(l[1]+l[2]+l[3], "$1")
	}
	return value
}

func TestGitLabIsNamedWhereItIsSupported(t *testing.T) {
	for _, c := range []struct {
		path string
		want []string
	}{
		{"README.md", []string{"turns a GitHub or GitLab repo into", "GitHub or GitLab holds the record"}},
		{homePage, []string{"turns your GitHub or GitLab repo into"}},
		{"docs/quick-start.md", []string{"The GitHub or GitLab repo"}},
		{"docs/how-it-works.md", []string{"working on one GitHub or GitLab repo", "On GitLab: a project access token"}},
		{"SECURITY.md", []string{"a GitHub or GitLab token", "install/glab-login.sh"}},
	} {
		t.Run("AC13 — "+c.path, func(t *testing.T) { holds(t, c.path, flatFile(t, c.path), c.want...) })
	}
	t.Run("AC13 — the site's descriptions", func(t *testing.T) {
		for _, name := range []string{"DESCRIPTION", "SUMMARY"} {
			holds(t, name, jsString(t, name), "GitHub or GitLab repo")
		}
		if n := utf8.RuneCountInString(jsString(t, "SUMMARY")); n > 160 {
			t.Errorf("SUMMARY is %d characters, want 160 at most", n)
		}
	})
	t.Run("AC13 — the skill's description", func(t *testing.T) {
		parts := strings.SplitN(kitText(t, installSkill), "---\n", 3)
		if len(parts) != 3 || parts[0] != "" {
			t.Fatal("the skill has no front matter")
		}
		head, err := pyyaml.Load(parts[1])
		must(t, err)
		about, _ := head.(*pyyaml.Map).Get("description").(string)
		holds(t, "the description", flat("", about), "one GitHub or GitLab repo")
	})
	t.Run("AC13 — docs/bots/release.md", func(t *testing.T) {
		if n := strings.Count(flatFile(t, "docs/bots/release.md"), "a release on GitHub or GitLab"); n < 2 {
			t.Errorf("release.md holds \"a release on GitHub or GitLab\" %d times, want twice", n)
		}
	})
	t.Run("AC13 — docs/squad-board.md", func(t *testing.T) {
		const doc = "docs/squad-board.md"
		lacks(t, doc, flatFile(t, doc), "labels on the topic, on GitHub")
		for _, heading := range []string{"## Install it", "## On your phone: the web board"} {
			if !regexp.MustCompile(`\bglab\b([^-\w]|$)`).MatchString(part(t, doc, heading)) {
				t.Errorf("%q does not name glab", heading)
			}
		}
	})
	t.Run("AC13 — docs/img/where.svg", func(t *testing.T) {
		m := regexp.MustCompile(`<title>([^<]*)</title>`).FindStringSubmatch(flatFile(t, "docs/img/where.svg"))
		if m == nil {
			t.Fatal("the drawing has no title")
		}
		holds(t, "the title", m[1], "GitHub or GitLab repo")
	})
}

func TestASecondManualInstallLeavesNoStaleFile(t *testing.T) {
	for _, c := range []struct{ name, text string }{
		{"row 6.1 of the manual", row(t, manualSetup, "| 6.1 |")},
		{"step 6 of the skill", part(t, installSkill, "## 6. The kit and the repo on the server")},
	} {
		t.Run("AC14 — "+c.name, func(t *testing.T) {
			// What the server runs: the quoted command after git archive ... | ssh.
			m := regexp.MustCompile(`git archive [^'"]*['"]([^'"]*)['"]`).FindAllStringSubmatch(c.text, -1)
			if len(m) == 0 {
				t.Fatal("no git archive command")
			}
			for _, one := range m {
				holds(t, "the command", one[1], "rm -rf /home/orca/agentic-squad && mkdir -p /home/orca/agentic-squad && tar -x")
			}
		})
	}
}

func TestTheChangelogTellsOwnersOf133(t *testing.T) {
	t.Run("AC15 — the section that links #133", func(t *testing.T) {
		// Found by its link: a release puts it under a version.
		link := regexp.MustCompile(`https://github\.com/yoanbernabeu/agentic-squad/issues/133\b`)
		found := ""
		for _, s := range strings.Split(kitText(t, "CHANGELOG.md"), "\n## ") {
			if link.MatchString(s) {
				found += flat("", s) + " "
			}
		}
		if found == "" {
			t.Fatal("no section of CHANGELOG.md links issue #133")
		}
		holds(t, "the section", found, "squad forge --help", "GitLab")
	})
}
