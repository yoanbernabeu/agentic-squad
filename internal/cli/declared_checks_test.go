package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// owner_may_skip_tests (#123), the forge helper's side: the verb cr-declared-checks, which reads what
// a spec declares under "No new automated test" (criterion 3) and says whether the owner approved this
// exact text (criterion 4), on GitHub and GitLab. The option, the instructions and the documents are
// in internal/render.
//
// The repos, the fake forge and its answers are those of cr-protected (cr_protected_test.go).

const (
	dcVerb  = "cr-declared-checks"
	dcHead  = "forge: " + dcVerb + ": "
	dcTitle = "## No new automated test"
	dcOver  = "<!-- factory:no-tests-over -->"
	dcOther = "0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a" // the blob of no spec
	// dcBlock is criterion 8's command block: how dev and review run a declared command.
	dcBlock = `c=$(git cat-file blob <B> | sed -n '<a>,<b>p') && [ -n "$c" ] && bash -euo pipefail -c "$c" </dev/null`
)

func dcGo(blob string) string { return "<!-- factory:no-tests-go blob=" + blob + " -->" }

// dcTopic is topic #7 on PR #3, whose spec may declare that it needs no new test.
type dcTopic struct{ *cpTopic }

func dcNew(t *testing.T, f cpForge, main ...func(c *cpTopic)) dcTopic {
	t.Helper()
	c := cpNew(t, f, main...)
	c.checks = []cpCheck{{f.guard, "factory-guard", "pass"}, {"site", "ci", "pass"}}
	return dcTopic{c}
}

const (
	dcCriteria = "1. The first criterion.\n   - Given x, then y.\n2. The second one.\n\n3. **The third.**\n"
	dcReason   = "Reason: a patched version of a build tool, no code of ours changes."
	dcSite     = "- Criterion 1: CI check `site`"
)

// dcExample is criterion 2's own example.
var dcExample = []string{dcReason, "", dcSite, "- Criterion 2: command, reaches the network", cpFence, "pnpm --dir site audit", cpFence,
	"- Criterion 3: command", cpFence, `test "$(grep -c domutils site/package.json)" -eq 1`, cpFence}

// dcSpec is a spec with these criteria, this "Existing checks changed" section ("": no section), and
// these lines under "No new automated test" (nil: no section).
func dcSpec(criteria, existing string, section []string) string {
	s := "# Spec #7: a\n\n## Context\n\nText.\n\n## Acceptance criteria\n\n" + criteria + "\n## Out of scope\n\n1. Nothing.\n9. Nothing either.\n\n"
	if existing != "" {
		s += "## Existing checks changed\n\n" + existing + "\n\n"
	}
	if section != nil {
		s += dcTitle + "\n\n" + strings.Join(section, "\n") + "\n\n"
	}
	return s + "## Technical impact\n\n- Criterion 9: command\n"
}

// dcUsual is dcSpec with three criteria and no existing check changed.
func dcUsual(section ...string) string { return dcSpec(dcCriteria, "None", section) }

// dcLine is the number of the first line of text that is l.
func dcLine(t *testing.T, text, l string) int {
	t.Helper()
	for i, x := range strings.Split(text, "\n") {
		if x == l {
			return i + 1
		}
	}
	t.Fatalf("no line %q in the spec", l)
	return 0
}

// put commits the spec and pushes: its blob.
func (c dcTopic) put(text string) string {
	c.t.Helper()
	c.write(cpSpec, text)
	c.commit("docs: add spec for #7", "spec")
	c.push()
	return c.git("rev-parse", "HEAD:"+cpSpec)
}

type dcResult struct{ cpResult }

// verb runs cr-declared-checks, and checks that it only read on the forge and fetched in the clone.
func (c dcTopic) verb(what string) dcResult {
	c.t.Helper()
	env := forgetest.NewEnv(c.t, c.f.config)
	r := &cpRunner{Fake: env.Fake, noGit: c.noGit}
	env.Run = r
	head := c.head
	if head == "" {
		head = c.tip()
	}
	r.On(c.pullCall(), forgetest.Answer{Out: c.pull(head, head)}).On(c.commentsCall(), c.commentsAnswer(c.comments)).
		On(c.checksCall(), c.checksAnswer(c.checks)).
		On(gl(P+"/pipelines/500/bridges")+"?*", forgetest.Answer{Out: "[]"}).
		On(gl(P+"/members/all")+"?*", forgetest.Answer{Out: `[{"id": 11, "access_level": 50}, {"id": 12, "access_level": 20}]`}).
		On("gh api repos/o/r/issues/7", forgetest.Answer{Out: cpJSON(obj{"number": 7, "body": "The idea", "author_association": "OWNER"})})
	if c.answers != nil {
		c.answers(r)
	}
	before := c.facts()
	rc := run(env, dcVerb, "-R", c.f.repo, "3", "--issue", c.number, "--clone", c.clone)
	what = c.f.name + ": " + what
	if after := c.facts(); after != before {
		c.t.Errorf("%s: the run changed origin, or the clone's branches or files:\n%s\nwas:\n%s", what, after, before)
	}
	c.lastForge, c.lastGit = env.Fake.Lines(), r.git
	for _, l := range c.lastForge {
		if !cpReads.MatchString(l) || cpWrites.MatchString(l) {
			c.t.Errorf("%s: a call that is not a read: %q", what, l)
		}
	}
	for _, l := range r.git {
		if m := cpGitVerb.FindStringSubmatch(l); m != nil && (m[1] == "push" || m[1] == "commit") {
			c.t.Errorf("%s: git %s", what, l)
		}
	}
	return dcResult{cpResult{c.t, what, rc, env.Out.String(), env.ErrBuf.String()}}
}

// refused says the run exits 5 with nothing on stdout and exactly these reasons, in any order.
func (r dcResult) refused(reasons ...string) {
	r.t.Helper()
	var want []string
	for _, x := range reasons {
		want = append(want, dcHead+"refused: "+x)
	}
	got := splitLines(r.err)
	sort.Strings(want)
	sort.Strings(got)
	if r.rc != 5 || r.out != "" || !strings.HasSuffix(r.err, "\n") || strings.Join(got, "\n") != strings.Join(want, "\n") {
		r.t.Errorf("%s: exit %d, stdout %q, stderr:\n%s\nwant exit 5, nothing on stdout, and on stderr:\n%s", r.what, r.rc, r.out, r.err, strings.Join(want, "\n"))
	}
}

// refusedWith says the run exits 5 with nothing on stdout, only refusals on stderr, and this reason
// among them ("": any), for a text whose other problems the spec does not settle.
func (r dcResult) refusedWith(reason string) {
	r.t.Helper()
	ok := r.rc == 5 && r.out == ""
	for _, l := range splitLines(r.err) {
		ok = ok && strings.HasPrefix(l, dcHead+"refused: ")
	}
	if !ok || reason != "" && !strings.Contains(r.err, dcHead+"refused: "+reason+"\n") {
		r.t.Errorf("%s: exit %d, stdout %q, stderr:\n%s\nwant exit 5, nothing on stdout, and the reason %q", r.what, r.rc, r.out, r.err, reason)
	}
}

// cannotRead says the section is refused at one line of the spec file, from one to another. A broken
// entry may also count as no entry.
func (r dcResult) cannotRead(from, to int) {
	r.t.Helper()
	line := regexp.MustCompile(`^` + dcHead + `refused: the "No new automated test" section cannot be read at line ([1-9][0-9]*)$`)
	missing := regexp.MustCompile(`^` + dcHead + `refused: criterion [1-9][0-9]*: no check$`)
	n, found, ok := 0, 0, true
	for _, l := range splitLines(r.err) {
		if m := line.FindStringSubmatch(l); m != nil {
			fmt.Sscan(m[1], &n)
			found++
		} else {
			ok = ok && missing.MatchString(l)
		}
	}
	if r.rc != 5 || r.out != "" || !ok || found != 1 || n < from || n > to {
		r.t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 5 at a line from %d to %d", r.what, r.rc, r.out, r.err, from, to)
	}
}

// failed says the run exits 1 with nothing on stdout and the verb's message on stderr.
func (r dcResult) failed() {
	r.t.Helper()
	if r.rc != 1 || r.out != "" || !regexp.MustCompile(`(?m)^`+dcHead+`\S`).MatchString(r.err) || strings.Contains(r.err, "refused:") {
		r.t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 1, nothing on stdout and a line %q", r.what, r.rc, r.out, r.err, dcHead+"<what>")
	}
}

// dcCommands is a valid section whose three entries are commands: no CI check is named.
func dcCommands(second ...string) []string {
	s := []string{"Reason: x", "", "- Criterion 1: command", cpFence, "one", cpFence, "- Criterion 2: command", cpFence}
	return append(append(s, second...), cpFence, "- Criterion 3: command", cpFence, "three", cpFence)
}

// --- Criterion 3 ----------------------------------------------------------------------------

func TestCrDeclaredChecksReadsTheDeclaration(t *testing.T) {
	for _, f := range cpForges {
		t.Run("AC3 — "+f.name+": no section, or None, is none", func(t *testing.T) {
			t.Parallel()
			c := dcNew(t, f)
			texts := map[string]string{"no section": dcSpec(dcCriteria, "None", nil), "None": dcUsual("None"), "None after blank lines": dcUsual("", "", "None", ""),
				"no section, and existing checks that change": dcSpec("no number", "- `a_test.go`", nil)}
			for _, title := range []string{"## No new automated tests", "### No new automated test", "# No new automated test", "## no new automated test", "## No New Automated Test",
				"##  No new automated test", "## No new automated test ", "## No new automated test:", " ## No new automated test", "**No new automated test**", "## 8. No new automated test"} {
				texts["the title "+title] = strings.Replace(dcUsual(dcExample...), dcTitle+"\n", title+"\n", 1)
			}
			for name, text := range texts {
				if blob := c.put(text); name == "None" {
					c.comment(dcGo(blob), true, "10:00:00")
				}
				c.verb(name).prints("none")
			}
		})

		t.Run("AC3 — "+f.name+": only an open PR of this repo on a factory/<n>- branch", func(t *testing.T) {
			t.Parallel()
			const reason = "not an open PR of this repo on a factory/7- branch"
			c := dcNew(t, f)
			c.put(dcUsual(dcExample...))
			c.git("push", "-q", "origin", "HEAD:refs/heads/factory/77-a", "HEAD:refs/heads/fix/7-a")
			c.state = "closed"
			c.verb("closed").refused(reason)
			c.state = "merged"
			c.verb("merged").refused(reason)
			c.state, c.owner = "open", "eve/r"
			c.verb("a fork").refused(reason)
			c.owner = ""
			for _, b := range []string{"factory/77-a", "fix/7-a"} {
				c.branch = b
				c.verb("the branch " + b).refused(reason)
			}
			c.branch, c.number = cpBranch, "8"
			c.verb("the PR of another topic").refused("not an open PR of this repo on a factory/8- branch")
		})

		t.Run("AC3 — "+f.name+": what cannot be read is exit 1", func(t *testing.T) {
			t.Parallel()
			c := dcNew(t, f)
			c.put(dcUsual(dcExample...))
			bad := map[string]forgetest.Answer{"the call fails": {Err: "HTTP 500\n", RC: 1}, "no JSON": {Out: "<html>"}, "an object": {Out: "{}"}}
			for name, a := range bad {
				for what, call := range map[string]string{"the PR": c.pullCall(), "the comments": c.commentsCall(), "the checks": c.checksCall()} {
					c.answers = func(r *cpRunner) { r.On(call, a) }
					c.verb(what + ": " + name).failed()
				}
			}
			c.answers = func(r *cpRunner) { r.Missing = []string{"gh", "glab"} }
			c.verb("gh or glab is not installed").failed()
			c.answers = nil
			c.noGit = true
			c.verb("git is not installed").failed()
			c.noGit = false
			c.head = strings.Repeat("ab", 20)
			c.verb("a head that is not in the repo").failed()
			c.head = ""
			was := c.clone
			c.clone = c.work + "-none"
			c.verb("a clone that does not exist").failed()
			c.clone = was
			c.write("specs/7-b.md", "# Another\n")
			c.commit("docs: two specs", "spec")
			c.push()
			c.verb("two specs").failed()
			c.git("rm", "-q", "specs/7-b.md", cpSpec)
			c.commit("docs: no spec", "spec")
			c.push()
			c.verb("no spec").failed()
		})

		t.Run("AC3 — "+f.name+": a CI check that is not among the checks", func(t *testing.T) {
			t.Parallel()
			c := dcNew(t, f)
			c.put(dcUsual(dcExample...))
			k := func(name, state string) cpCheck { return cpCheck{name, "ci", state} }
			const missing = "criterion 1: no CI check named `site`"
			for name, checks := range map[string][]cpCheck{"all over": {k("lint", "pass"), k("doc", "fail"), k("e2e", "cancel"), k("old", "skip")},
				"names that only look like it": {k("Site", "pass"), k("site-2", "pass"), k("site ", "pass"), k("a site", "pass")}} {
				c.checks = checks
				c.verb(name).refused(missing)
			}
			c.checks = []cpCheck{k("lint", "pass"), k("doc", "pending")}
			c.verb("another check is not over").failed()
			c.checks = []cpCheck{k("lint", "fail"), k("doc", "pending")}
			c.verb("another check is not over, one failed").failed()
			c.checks = nil
			c.verb("no check at all").failed()
			// Two entries, two names: each one is told.
			c.put(dcUsual("Reason: x", dcSite, "- Criterion 2: CI check `lint`", "- Criterion 3: CI check `doc (18)`"))
			c.checks = []cpCheck{k("lint", "pass")}
			c.verb("two of three").refused(missing, "criterion 3: no CI check named `doc (18)`")
		})

		t.Run("AC3 — "+f.name+": the checks are read only when an entry names one", func(t *testing.T) {
			t.Parallel()
			c := dcNew(t, f)
			c.put(dcUsual(dcCommands("two")...))
			c.answers = func(r *cpRunner) { r.On(c.checksCall(), forgetest.Answer{Err: "HTTP 500\n", RC: 1}) }
			c.verb("three commands").first()
			for _, l := range c.lastForge {
				if strings.Contains(l, "pr checks") || strings.Contains(l, "/pipelines/") {
					t.Errorf("%s: the checks are read: %s", f.name, l)
				}
			}
		})
	}

	gh := cpForges[0]
	t.Run("AC3 — a section that cannot be read names its line", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		put := func(section ...string) (string, int) {
			text := dcUsual(section...)
			c.put(text)
			return text, dcLine(t, text, dcTitle) + 2 // the line of the section's first line
		}
		good := dcCommands("two")
		n := len(good)
		for _, x := range []struct {
			name     string
			from, to int // the lines of the section that may be named, from 0
			section  []string
		}{
			{"two sections", n + 1, n + 1, append(append([]string{}, good...), "", dcTitle, "", "None")},
			{"two sections, another one between", n + 3, n + 3, append(append([]string{}, good...), "", "## Risks", "x", dcTitle, "", "None")},
			{"None, then a declaration", 0, 1, append([]string{"None"}, good...)},
			{"a declaration, then None", n, n, append(append([]string{}, good...), "None")},
			{"None twice", 0, 1, []string{"None", "None"}},
			{"a sentence after the entries", n, n, append(append([]string{}, good...), "That is all.")},
			{"a sentence after the reason", 1, 1, append([]string{"Reason: y", "It is small."}, good[1:]...)},
			{"an indented line", n, n, append(append([]string{}, good...), "  - Criterion 3: command")},
			{"another bullet", 1, 1, append([]string{"Reason: y", "* Criterion 1: CI check `site`"}, good[1:]...)},
			{"a title of a lower level", 1, 1, append([]string{"Reason: y", "### Commands"}, good[1:]...)},
			{"a fence with no entry", n, n + 2, append(append([]string{}, good...), cpFence, "x", cpFence)},
			{"an entry with more text", 1, 1, append([]string{"Reason: y", dcSite + ", as today"}, good[6:]...)},
			{"a check with no backticks", 1, 1, append([]string{"Reason: y", "- Criterion 1: CI check site"}, good[6:]...)},
			{"a test, which is no form", 1, 1, append([]string{"Reason: y", "- Criterion 1: test `TestA`"}, good[6:]...)},
			{"a network note in other words", 1, 3, append([]string{"Reason: y", "- Criterion 1: command, uses the network", cpFence, "one", cpFence}, good[6:]...)},
			{"a criterion with no number", 1, 1, append([]string{"Reason: y", "- Criterion: CI check `site`"}, good[6:]...)},
			{"a blank command", 1, 4, append([]string{"Reason: y", "- Criterion 1: command", cpFence, "", "  ", cpFence}, good[6:]...)},
			{"a command with no line", 1, 3, append([]string{"Reason: y", "- Criterion 1: command", cpFence, cpFence}, good[6:]...)},
			{"a fence that says a language", 1, 2, append([]string{"Reason: y", "- Criterion 1: command", "```sh", "one", cpFence}, good[6:]...)},
		} {
			_, at := put(x.section...)
			c.verb(x.name).cannotRead(at+x.from, at+x.to)
		}
		// An entry that announces a command, with none after it.
		_, at := put(append([]string{}, good[:n-3]...)...)
		c.verb("a command that is not there").cannotRead(at+n-4, at+n)
		// Unclosed: the command runs to the end of the file, past the next title.
		for name, last := range map[string][]string{"unclosed": {cpFence, "three"}, "a longer closing fence": {cpFence, "three", "````"}, "a shorter closing fence": {"````", "three", cpFence}} {
			text, at := put(append(append([]string{}, good[:n-3]...), last...)...)
			c.verb(name).cannotRead(at+n-4, strings.Count(text, "\n")+1)
		}
	})

	t.Run("AC3 — titles, criteria and entries in a fenced block do not count", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		want := func(text string) []string {
			a, b := dcLine(t, text, "pnpm --dir site audit"), dcLine(t, text, dcExample[9])
			return []string{"ask " + c.put(text), dcReason, dcSite + " (passed)",
				fmt.Sprintf("- Criterion 2: command, reaches the network (lines %d to %d of the spec)", a, a), cpFence, dcExample[5], cpFence,
				fmt.Sprintf("- Criterion 3: command (lines %d to %d of the spec)", b, b), cpFence, dcExample[9], cpFence}
		}
		usual := dcUsual(dcExample...)
		in := func(fence string) string {
			return fence + "\n" + dcTitle + "\n\nNone\n\n## Acceptance criteria\n\n1. x\n7. y\n" + strings.TrimRight(fence, "sh") + "\n\n"
		}
		for name, text := range map[string]string{
			"in the context":                      strings.Replace(usual, "Text.\n\n", "Text.\n\n"+in(cpFence), 1),
			"in a block that names its language":  strings.Replace(usual, "Text.\n\n", "Text.\n\n"+in("```sh"), 1),
			"in the criteria":                     strings.Replace(usual, "3. **The third.**\n", "3. **The third.**\n\n"+cpFence+"\n4. x\n## Risks\n"+cpFence+"\n", 1),
			"in a longer fence, with a short one": strings.Replace(usual, "Text.\n\n", "Text.\n\n````\n```\n"+dcTitle+"\n````\n\n", 1),
			"after the section":                   usual + "\n" + in(cpFence),
		} {
			if text == usual {
				t.Fatalf("%s: the spec did not change", name)
			}
			lines := want(text)
			c.verb(name).prints(lines...)
		}
		for name, text := range map[string]string{
			"the only title is in a block":   strings.Replace(dcSpec(dcCriteria, "None", nil), "Text.\n", "Text.\n\n````\n"+dcTitle+"\n\n"+strings.Join(dcExample, "\n")+"\n````\n", 1),
			"the only title is in an indent": strings.Replace(dcSpec(dcCriteria, "None", nil), "Text.\n", "Text.\n\n   "+dcTitle+"\n   Reason: x\n", 1),
		} {
			c.put(text)
			c.verb(name).prints("none")
		}
		// The command holds a title and a shorter fence: it ends at its own fence.
		text := dcSpec("1. One.\n", "None", []string{"Reason: x", "- Criterion 1: command", "````", "## Risks", cpFence, dcTitle, "- Criterion 2: command", "````"})
		blob, a := c.put(text), dcLine(t, text, "````")+1
		c.verb("a command that holds titles and fences").prints("ask "+blob, "Reason: x", fmt.Sprintf("- Criterion 1: command (lines %d to %d of the spec)", a, a+3),
			"````", "## Risks", cpFence, dcTitle, "- Criterion 2: command", "````")
		// The section ends at the next title: what follows is not in it.
		c.put(strings.Replace(usual, "- Criterion 9: command\n", "None\n\nReason: y\n- Criterion 1: command\n", 1))
		if first := c.verb("lines like the section's, in the next one").first(); !strings.HasPrefix(first, "ask ") {
			t.Errorf("lines of the next section: %q, want ask", first)
		}
	})

	t.Run("AC3 — no reason given", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		rest := dcCommands("two")[1:]
		for name, section := range map[string][]string{"no line": rest, "a line with no text": append([]string{"Reason: "}, rest...), "a line with spaces": append([]string{"Reason:    "}, rest...)} {
			c.put(dcUsual(section...))
			c.verb(name).refused("no reason given")
		}
		c.put(dcUsual(append(append([]string{}, rest...), "Reason: x")...))
		c.verb("a reason after the entries").refusedWith("no reason given")
		c.put(dcUsual(append([]string{"Reason:"}, rest...)...))
		c.verb("a reason with not even a space").refusedWith("")
		c.put(dcUsual(append([]string{"Reason: x", "Reason: y"}, rest...)...))
		c.verb("two reasons").refusedWith("")
	})

	t.Run("AC3 — the criteria are numbered from 1", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		const reason = "the criteria are not numbered from 1"
		for name, x := range map[string]struct {
			criteria string
			entries  []int
		}{"a gap": {"1. a\n3. b\n", []int{1, 3}}, "from 2": {"2. a\n3. b\n", []int{2, 3}}, "from 0": {"0. a\n1. b\n", []int{1}}, "one number twice": {"1. a\n1. b\n", []int{1}}, "another order": {"2. a\n1. b\n", []int{1, 2}}} {
			section := []string{"Reason: x"}
			for _, k := range x.entries {
				section = append(section, fmt.Sprintf("- Criterion %d: CI check `site`", k))
			}
			c.put(dcSpec(x.criteria, "None", section))
			c.verb(name).refusedWith(reason)
		}
		c.put(dcSpec("- a\n", "None", []string{"Reason: x", dcSite}))
		c.verb("no criterion at all").refusedWith("")
		// Two digits, and what only looks like a criterion.
		criteria, section, want := "", []string{"Reason: x"}, []string{"Reason: x"}
		for k := 1; k <= 12; k++ {
			criteria += fmt.Sprintf("%d. a\n   %d. a step\n- %d. a bullet\n", k, k+20, k+30)
			section = append(section, fmt.Sprintf("- Criterion %d: CI check `site`", k))
			want = append(want, section[k]+" (passed)")
		}
		blob := c.put(dcSpec(criteria, "None", section))
		c.verb("twelve criteria").prints(append([]string{"ask " + blob}, want...)...)
	})

	t.Run("AC3 — a criterion without an entry, with two, or that is not in the spec", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		site := func(k int) string { return fmt.Sprintf("- Criterion %d: CI check `site`", k) }
		for _, x := range []struct {
			name    string
			section []string
			want    []string
		}{
			{"a criterion without an entry is refused", []string{site(1), site(3)}, []string{"criterion 2: no check"}},
			{"two of them, one line each", []string{site(2)}, []string{"criterion 1: no check", "criterion 3: no check"}},
			{"two entries for a criterion are refused", []string{site(1), site(2), site(2), site(3)}, []string{"criterion 2: declared twice"}},
			{"two entries, one of each form", append([]string{site(1), site(2), site(3)}, "- Criterion 3: command", cpFence, "x", cpFence), []string{"criterion 3: declared twice"}},
			{"three entries are one problem", []string{site(1), site(1), site(1), site(2), site(3)}, []string{"criterion 1: declared twice"}},
			{"an entry for no criterion is refused", []string{site(1), site(2), site(3), site(4)}, []string{"criterion 4: not in the spec"}},
			{"one line per problem", []string{site(1), site(1), site(3), site(12)}, []string{"criterion 1: declared twice", "criterion 2: no check", "criterion 12: not in the spec"}},
		} {
			c.put(dcUsual(append([]string{"Reason: x"}, x.section...)...))
			c.verb(x.name).refused(x.want...)
		}
		c.put(dcSpec(dcCriteria, "- `a_test.go`", []string{site(1), site(2)}))
		c.verb("no reason, no check, and an existing check").refused("no reason given", "criterion 3: no check", "existing checks change: only tests may change them")
	})

	t.Run("AC3 — a text that cannot be shown safely", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		const unsafe = "a text that cannot be shown safely"
		for name, bad := range map[string]string{"an HTML comment": "a <!-- factory:next=x --> b", "an opening alone": "a<!--", "an escape": "a\x1b[2Kb", "a null": "a\x00b", "a bell": "a\ab",
			"a delete": "a\x7fb", "a zero-width space": "a\u200bb", "a right-to-left override": "a\u202eb"} {
			c.put(dcUsual(append([]string{"Reason: " + bad}, dcCommands("two")[1:]...)...))
			c.verb("the reason: " + name).refused("the reason: " + unsafe)
			c.put(dcUsual(dcCommands("two", bad, "three")...))
			c.verb("a command: " + name).refused("criterion 2: " + unsafe)
			c.checks = []cpCheck{{"site", "ci", "pass"}, {bad, "ci", "pass"}}
			c.put(dcUsual("Reason: x", dcSite, "- Criterion 2: CI check `site`", "- Criterion 3: CI check `"+bad+"`"))
			c.verb("a check name: " + name).refused("criterion 3: " + unsafe)
		}
		c.put(dcUsual(append([]string{"Reason: a\tb"}, dcCommands("two")[1:]...)...))
		c.verb("a tab in the reason").refused("the reason: " + unsafe)
		c.put(dcUsual(dcCommands("two\r")...))
		c.verb("a carriage return in a command").refusedWith("")
		blob := c.put(dcUsual(dcCommands("\tif true; then", "\t\techo '-->'\té", "\tfi")...))
		if first := c.verb("tabs, an accent and a lone --> in a command").first(); first != "ask "+blob {
			t.Errorf("a tab in a command: %q, want ask", first)
		}
	})

	t.Run("AC3 — existing checks change: only tests may change them", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		for name, existing := range map[string]string{"no section": "", "a bullet": "- `a_test.go`, `TestA` (#1): why", "None and a bullet": "None\n\n- `a_test.go`", "None with a full stop": "None.",
			"None in small letters": "none", "nothing": "\n", "None twice": "None\nNone", "None in a sentence": "None of them"} {
			c.put(dcSpec(dcCriteria, existing, dcExample))
			c.verb(name).refused("existing checks change: only tests may change them")
		}
		text := dcSpec(dcCriteria, "", dcExample)
		c.put(strings.Replace(text, "Text.\n", "Text.\n\n```\n## Existing checks changed\n\nNone\n```\n", 1))
		c.verb("the only section is in a block").refused("existing checks change: only tests may change them")
		c.put(dcSpec(dcCriteria, "\nNone\n", dcExample))
		if first := c.verb("None between blank lines").first(); !strings.HasPrefix(first, "ask ") {
			t.Errorf("None between blank lines: %q, want ask", first)
		}
	})

	t.Run("AC3 — the spec's folder is the base's, and only the PR's branch and its base are fetched", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh, func(c *cpTopic) { c.write(".factory/project.yaml", "paths:\n  specs: docs/specs/\n") })
		c.write(".factory/project.yaml", "paths:\n  specs: specs/\n")
		c.write("docs/specs/7-a.md", dcUsual(dcExample...))
		c.put(dcSpec(dcCriteria, "None", nil))
		blob := c.git("rev-parse", "HEAD:docs/specs/7-a.md")
		c.git("checkout", "-q", "-b", "other", "main")
		c.write("other.txt", "x\n")
		other := c.commit("another topic", "dev")
		c.git("push", "-q", "origin", "other")
		if first := c.verb("docs/specs/").first(); first != "ask "+blob {
			t.Errorf("%q, want ask and the blob of docs/specs/7-a.md", first)
		}
		if _, err := cpGitErr(c.clone, "cat-file", "-e", other); err == nil {
			t.Errorf("the run fetched a branch that is neither the PR's nor its base: %q", c.lastGit)
		}
		if len(c.lastGit) == 0 {
			t.Errorf("git did not run through the Runner")
		}
	})

	t.Run("AC3 — the arguments", func(t *testing.T) {
		for args, want := range map[string]string{
			"3 --clone /c":                       dcVerb + ": --issue is required",
			"3 --issue 7":                        dcVerb + ": --clone is required",
			"--issue 7 --clone /c":               dcVerb + ": missing <n>",
			"3 --issue 07 --clone /c":            "",
			"3 --issue 7 --clone /c --declared":  dcVerb + ": unexpected argument '--declared'",
			"3 --issue 7 --clone /c --clone /d":  dcVerb + ": --clone given twice",
			"3 --issue 7 --clone /c something/d": dcVerb + ": unexpected argument 'something/d'",
		} {
			env := forgetest.NewEnv(t, forgetest.GitHubJSON)
			rc := run(env, append([]string{dcVerb, "-R", "o/r"}, strings.Fields(args)...)...)
			errs := env.ErrBuf.String()
			if rc != 2 || env.Out.String() != "" || len(env.Fake.Calls) != 0 || strings.Contains(errs, "unknown verb") || !strings.HasPrefix(errs, "forge: "+want) {
				t.Errorf("%s: exit %d, stdout %q, stderr %q, calls %q, want the usage error %q", args, rc, env.Out, errs, env.Fake.Lines(), want)
			}
		}
	})
}

// --- Criterion 4 ----------------------------------------------------------------------------

func TestCrDeclaredChecksSaysWhetherTheOwnerApproved(t *testing.T) {
	const wentBack = "this topic went back to tests: its spec can no longer skip them"
	for _, f := range cpForges {
		t.Run("AC4 — "+f.name+": go, tests, ask or a refusal", func(t *testing.T) {
			t.Parallel()
			c := dcNew(t, f)
			blob := c.put(dcUsual(dcExample...))
			first := func(name, word string, comments ...cpComment) {
				t.Helper()
				c.comments = comments
				if got := c.verb(name).first(); got != word+" "+blob {
					t.Errorf("%s: %s: %q, want %q", f.name, name, got, word+" "+blob)
				}
			}
			at := func(body, hour string) cpComment { return cpComment{body, true, hour + ":00:00"} }
			good, bad := dcGo(blob), dcGo(dcOther)

			first("no comment", "ask")
			first("the marker alone", "go", at(good, "10"))
			first("the last line of a relay, next to the other options' markers", "go", at("Go ✅\n\n<!-- factory:spec-go blob="+dcOther+" -->\n<!-- factory:protected-go blob="+dcOther+" -->\n"+good, "10"))
			first("CRLF", "go", at("Go ✅\r\n\r\n"+good+"\r\n", "10"))
			first("an earlier one on another blob", "go", at(bad, "10"), at(good, "11"))
			first("a later one on another blob", "ask", at(good, "10"), at(bad, "11"))
			first("a later one on another blob, listed first", "ask", at(bad, "11"), at(good, "10"))
			first("a later comment with no marker", "go", at(good, "10"), at("thanks", "11"))
			first("another blob", "ask", at(bad, "10"))

			first("over, after the Go", "tests", at(good, "10"), at("### 🛠️ dev — Back to tests\n\n"+dcOver, "11"))
			first("over, before the Go", "tests", at(dcOver, "10"), at(good, "11"))
			first("over, in the same comment", "tests", at(good+"\n"+dcOver, "10"))
			for name, comments := range map[string][]cpComment{"over, with no Go": {at(dcOver, "10")}, "over, with another Go": {at(bad, "10"), at(dcOver, "11")},
				"over, with a later Go on another blob": {at(good, "10"), at(dcOver, "11"), at(bad, "12")}} {
				c.comments = comments
				c.verb(name).refused(wentBack)
			}

			for name, body := range map[string]string{"the spec's Go": "<!-- factory:spec-go blob=" + blob + " -->", "the question": "<!-- factory:no-tests-ask blob=" + blob + " -->",
				"a quote": "> " + good + "\n\nas said", "in a sentence": "The line is " + good, "text after it": good + " ok", "in backticks": "`" + good + "`", "two on one line": good + good,
				"a short blob": dcGo(blob[:7]), "no blob": "<!-- factory:no-tests-go -->", "words": "Go, no new test, " + blob} {
				first(name, "ask", at(body, "10"))
			}
			first("a later quote of another Go", "go", at(good, "10"), at("> "+bad, "11"))
			for name, body := range map[string]string{"a quoted over": "> " + dcOver, "over in a sentence": "It says " + dcOver, "over in backticks": "`" + dcOver + "`", "another word": "<!-- factory:no-tests-overs -->"} {
				first(name, "go", at(good, "10"), at(body, "11"))
			}
			stranger := func(body, hour string) cpComment { return cpComment{body, false, hour + ":00:00"} }
			first("an untrusted Go", "ask", stranger(good, "10"))
			first("an untrusted Go on another blob, later", "go", at(good, "10"), stranger(bad, "11"))
			first("an untrusted over", "go", at(good, "10"), stranger(dcOver, "11"))
		})

		t.Run("AC4 — "+f.name+": a marker in a body, in the PR or in a commit never counts", func(t *testing.T) {
			t.Parallel()
			c := dcNew(t, f)
			blob := c.put(dcUsual(dcExample...))
			c.commit("chore: x\n\n"+dcGo(blob)+"\n"+dcOver, "dev")
			c.push()
			everywhere := func(mark string) {
				c.answers = func(r *cpRunner) {
					given := c.commentsAnswer([]cpComment{{mark, true, "12:00:00"}})
					r.On("gh api repos/o/r/issues/7", forgetest.Answer{Out: cpJSON(obj{"number": 7, "body": mark, "author_association": "OWNER"})}).
						On(gl(P+"/issues/7"), forgetest.Answer{Out: cpJSON(obj{"iid": 7, "description": mark, "author": obj{"id": 11}})}).
						On("gh api --paginate repos/o/r/issues/3/comments", given).On("gh api --paginate repos/o/r/pulls/3/comments", given).
						On("gh api --paginate repos/o/r/pulls/3/reviews", given).On(gl(P+"/merge_requests/3/notes")+"?*", given).
						On(c.pullCall(), forgetest.Answer{Out: strings.Replace(c.pull(c.tip(), c.tip()), `"Closes #7"`, cpJSON("Closes #7\n\n"+mark), 1)})
				}
			}
			everywhere(dcGo(blob))
			if first := c.verb("a Go everywhere but in a comment of the issue").first(); first != "ask "+blob {
				t.Errorf("%s: %q, want ask", f.name, first)
			}
			everywhere(dcOver)
			c.comment(dcGo(blob), true, "10:00:00")
			if first := c.verb("over everywhere but in a comment of the issue").first(); first != "go "+blob {
				t.Errorf("%s: %q, want go", f.name, first)
			}
		})

		t.Run("AC4 — "+f.name+": the state of a CI check", func(t *testing.T) {
			t.Parallel()
			c := dcNew(t, f)
			blob := c.put(dcSpec("1. One.\n", "None", []string{"Reason: x", dcSite}))
			c.comment(dcGo(blob), true, "10:00:00")
			odd := "neutral?"
			if f.name == "GitLab" {
				odd = "waiting_for_resource"
			}
			for states, want := range map[string]string{"pass": "passed", "fail": "failed", "cancel": "failed", "pending": "waiting", odd: "waiting", "skip": "skipped",
				"pass pass": "passed", "pass fail": "failed", "cancel pass": "failed", "pending fail": "failed", "cancel pending": "failed", "skip pending": "waiting", "pass pending": "waiting",
				"pass skip": "skipped", "skip fail": "failed", "skip pass pending cancel": "failed"} {
				c.checks = []cpCheck{{"lint", "ci", "fail"}}
				for i, s := range strings.Fields(states) {
					c.checks = append(c.checks, cpCheck{"site", fmt.Sprint("ci", i), s})
				}
				c.verb("site is "+states).prints("go "+blob, "Reason: x", dcSite+" ("+want+")")
			}
			c.checks = []cpCheck{{"site", "ci", "pass"}, {"lint", "ci", "pending"}}
			c.verb("another check is not over").prints("go "+blob, "Reason: x", dcSite+" (passed)")
		})
	}

	gh := cpForges[0]
	t.Run("AC4 — the spec's example: the reason, the entries and the lines of each command", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		// The second command sits on lines 40 and 41 of the spec, the third one on line 45.
		text := dcSpec(dcCriteria, "None", append([]string{dcReason, "", dcSite, "- Criterion 2: command, reaches the network", cpFence, "pnpm --dir site audit", "pnpm --dir site build"}, dcExample[6:]...))
		text = strings.Replace(text, "Text.\n", "Text.\n"+strings.Repeat("More.\n", 40-dcLine(t, text, "pnpm --dir site audit")), 1)
		blob := c.put(text)
		lines := []string{dcReason, "- Criterion 1: CI check `site` (passed)", "- Criterion 2: command, reaches the network (lines 40 to 41 of the spec)", "```", "pnpm --dir site audit", "pnpm --dir site build", "```",
			"- Criterion 3: command (lines 45 to 45 of the spec)", "```", `test "$(grep -c domutils site/package.json)" -eq 1`, "```"}
		c.verb("ask").prints(append([]string{"ask " + blob}, lines...)...)
		c.comment(dcGo(blob), true, "10:00:00")
		c.verb("go").prints(append([]string{"go " + blob}, lines...)...)
		c.comment(dcOver, true, "11:00:00")
		c.verb("tests").prints(append([]string{"tests " + blob}, lines...)...)
	})

	t.Run("AC4 — a command is printed byte for byte, and those lines are what criterion 8's block runs", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		command := []string{"", `  x="  a  \n %s $HOME 'q'"  `, "\tprintf '%s|' \"$x\" é 日本 \\", "\t  '`id`' ; pwd >out.txt", "", cpFence, "true", "'''; echo \\\\", cpFence, "", "# the end  ", "", ""}
		section := append([]string{"Reason: x", "- Criterion 1: command", "````"}, append(append([]string{}, command...), "````")...)
		text := dcSpec("1. One.\n", "None", section)
		blob, a := c.put(text), dcLine(t, text, "````")+1
		b := a + len(command) - 1
		c.verb("the bytes").prints(append(append([]string{"ask " + blob, "Reason: x", fmt.Sprintf("- Criterion 1: command (lines %d to %d of the spec)", a, b), "````"}, command...), "````")...)

		text = dcSpec("1. One.\n", "None", []string{"Reason: x", "- Criterion 1: command", cpFence, "", `n="$(cat specs/7-a.md | wc -c)"`, `printf '%s\n' "a  b" >out.txt`, "exit 7", cpFence})
		blob = c.put(text)
		r := c.verb("a command to run")
		r.first()
		m := regexp.MustCompile(`\(lines ([0-9]+) to ([0-9]+) of the spec\)`).FindStringSubmatch(r.out)
		if m == nil {
			t.Fatalf("no line numbers in:\n%s", r.out)
		}
		dir := filepath.Join(t.TempDir(), "run")
		cpGit(t, c.clone, "worktree", "add", "-q", "--detach", dir, c.tip()) // the run fetched the branch
		cmd := exec.Command("bash", "-c", strings.NewReplacer("<B>", blob, "<a>", m[1], "<b>", m[2]).Replace(dcBlock))
		cmd.Dir, cmd.Env = dir, cpEnv()
		out, err := cmd.CombinedOutput()
		if e, ok := err.(*exec.ExitError); !ok || e.ExitCode() != 7 || readFile(t, filepath.Join(dir, "out.txt")) != "a  b\n" {
			t.Errorf("the block on lines %s to %s: %v, want exit 7\n%s", m[1], m[2], err, out)
		}
	})

	t.Run("AC4 — entries written in another order are all there, once", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		blob := c.put(dcUsual("Reason: x", "- Criterion 3: CI check `lint`", dcSite, "- Criterion 2: CI check `site`"))
		c.checks = append(c.checks, cpCheck{"lint", "ci", "skip"})
		r := c.verb("3, 1, 2")
		got := splitLines(r.out)
		if r.first() != "ask "+blob || got[1] != "Reason: x" {
			t.Fatalf("the first lines are %q", got)
		}
		sort.Strings(got[2:])
		if want := []string{dcSite + " (passed)", "- Criterion 2: CI check `site` (passed)", "- Criterion 3: CI check `lint` (skipped)"}; strings.Join(got[2:], "\n") != strings.Join(want, "\n") {
			t.Errorf("the entries are %q, want %q", got[2:], want)
		}
	})

	t.Run("AC4 — a spec that changes by one character turns go into ask, main merged without it does not", func(t *testing.T) {
		t.Parallel()
		c := dcNew(t, gh)
		text := dcUsual(dcExample...)
		blob := c.put(text)
		c.comment(dcGo(blob), true, "10:00:00")
		is := func(name, word, blob string) {
			t.Helper()
			if got := c.verb(name).first(); got != word+" "+blob {
				t.Errorf("%s: %q, want %q", name, got, word+" "+blob)
			}
		}
		is("the text the Go was given on", "go", blob)
		c.write("src/a.go", "code\n")
		c.commit("feat: code", "dev")
		c.push()
		is("a commit of code", "go", blob)

		c.git("checkout", "-q", "main")
		c.write("src/b.go", "main moves\n")
		c.commit("main moves", "")
		c.git("push", "-q", "origin", "main")
		c.git("checkout", "-q", c.branch)
		c.git("merge", "-q", "--no-ff", "-m", "merge: bring main", "main")
		c.push()
		is("main merged, the spec as it was", "go", blob)

		// The change is outside the section: the whole text counts.
		changed := c.put(strings.Replace(text, "Text.", "Text!", 1))
		is("one character", "ask", changed)
		c.put(text)
		is("the same text again", "go", blob)

		c.git("checkout", "-q", "main")
		c.write(cpSpec, strings.Replace(text, "Text.", "Text;", 1))
		c.commit("main changes the spec", "")
		c.git("push", "-q", "origin", "main")
		c.git("checkout", "-q", c.branch)
		if _, err := cpGitErr(c.work, "merge", "-q", "--no-commit", "main"); err == nil {
			t.Fatal("the merge has no conflict")
		}
		c.git("checkout", "--theirs", "--", cpSpec)
		c.commit("merge: bring main", "spec")
		c.push()
		is("a merge that changes the spec", "ask", c.git("rev-parse", "HEAD:"+cpSpec))
	})
}
