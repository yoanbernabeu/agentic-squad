package render

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// renderText renders a profile text (and a policy, when not empty) into a new home: the home.
func renderText(t *testing.T, profile, policy string) string {
	t.Helper()
	dir := writeProfile(t, profile)
	if policy != "" {
		if err := os.WriteFile(filepath.Join(dir, ".factory", "policy.yaml"), []byte(policy), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := renderInto(t, dir)
	return out
}

func read(t *testing.T, path ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// automationsOf is the rendered automations: name -> the automation.
func automationsOf(t *testing.T, out string) (map[string]*pyyaml.Map, []string) {
	t.Helper()
	data, err := pyyaml.Load(read(t, out, "automations.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*pyyaml.Map{}
	var names []string
	for _, a := range data.(*pyyaml.Map).Get("automations").([]any) {
		m := a.(*pyyaml.Map)
		name := m.Get("name").(string)
		byName[name] = m
		names = append(names, name)
	}
	return byName, names
}

var placeholderLeft = regexp.MustCompile(`\{\{`)

func TestEveryPlaceholderIsFilled(t *testing.T) {
	for name := range goldens {
		out, _ := renderInto(t, project(t, name))
		_ = filepath.WalkDir(out, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(path, ".py") || strings.Contains(path, "/bin/") {
				return err
			}
			if placeholderLeft.MatchString(read(t, path)) {
				t.Errorf("%s: %s keeps a {{placeholder}}", name, path)
			}
			return nil
		})
	}
}

func TestAnUnknownPlaceholderIsRefused(t *testing.T) {
	_, err := Fill("a {{ repo }} b {{nope}} {{ other }}", Values{"repo": "x"}, "bots/dev/SOUL.md")
	if err == nil || err.Error() != "render: bots/dev/SOUL.md: unknown placeholder {{nope}}" {
		t.Errorf("got %v", err)
	}
	got, err := Fill("{{repo}}/{{ repo }}/{{\trepo\u00a0}}", Values{"repo": "a/b"}, "x")
	if err != nil || got != "a/b/a/b/a/b" {
		t.Errorf("got %q, %v", got, err)
	}
}

// The home holds the files the foreman installs, the helpers executable, and forge.json.
func TestTheHomeHoldsEveryRenderedFile(t *testing.T) {
	out, line := renderInto(t, project(t, "default"))
	for _, f := range []string{"project.yaml", "policy.yaml", "FLOW.md", "labels.yaml", "automations.yaml", "forge.json"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s missing", f)
		}
	}
	for _, h := range Helpers {
		info, err := os.Stat(filepath.Join(out, h))
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("%s: %v, want a copy with mode 0755", h, err)
			continue
		}
		if read(t, out, h) != read(t, kitDir(t), "squad", h) {
			t.Errorf("%s is not the kit's, as is", h)
		}
	}
	if read(t, out, "project.yaml") != read(t, kitDir(t), "templates", ".factory", "project.yaml") {
		t.Errorf("project.yaml is not the profile, as is")
	}
	if got := read(t, out, "forge.json"); got != `{"type": "github", "url": "https://github.com"}`+"\n" {
		t.Errorf("forge.json: %q", got)
	}
	want := "Rendered 10 bots for your-org/your-repo into " + out + " (bots write in English, model claude-opus-5-6, foreman: foreman)."
	if line != want {
		t.Errorf("summary:\n got %s\nwant %s", line, want)
	}
}

// The foreman's SOUL is its own; every other role gets COMMON.md after its SOUL.
func TestCommonGoesToEveryRoleButTheForeman(t *testing.T) {
	out, _ := renderInto(t, project(t, "default"))
	bots, _ := os.ReadDir(filepath.Join(out, "bots"))
	if len(bots) != 10 {
		t.Fatalf("%d bots", len(bots))
	}
	for _, b := range bots {
		soul := read(t, out, "bots", b.Name(), "SOUL.md")
		has := strings.Contains(soul, "Rules shared by the whole squad")
		if has != (b.Name() != "foreman") {
			t.Errorf("%s: COMMON.md appended: %v", b.Name(), has)
		}
	}
}

// Without schedule, the kit's triggers; with every_minutes, one cron for the ten work
// automations; "Stale locks" every 10 minutes and "Waiting topics" (#108) every 15, or every
// every_minutes when that is larger.
func TestEveryMinutesSetsTheTriggers(t *testing.T) {
	for _, c := range []struct {
		extra                               string
		work, relay, triage, stale, waiting string
	}{
		{"", "*/3 * * * *", "*/2 * * * *", "*/10 * * * *", "*/10 * * * *", "*/15 * * * *"},
		{"schedule: {every_minutes: }", "*/3 * * * *", "*/2 * * * *", "*/10 * * * *", "*/10 * * * *", "*/15 * * * *"},
		{"schedule: {every_minutes: 1}", "* * * * *", "* * * * *", "* * * * *", "*/10 * * * *", "*/15 * * * *"},
		{"schedule: {every_minutes: 15}", "*/15 * * * *", "*/15 * * * *", "*/15 * * * *", "*/15 * * * *", "*/15 * * * *"},
		{"schedule: {every_minutes: 60}", "0 * * * *", "0 * * * *", "0 * * * *", "0 * * * *", "0 * * * *"},
	} {
		autos, names := automationsOf(t, renderText(t, minimal+c.extra+"\n", ""))
		if len(names) != 12 || names[11] != "Waiting topics" {
			t.Fatalf("%q: automations %v", c.extra, names)
		}
		for _, n := range names {
			want := c.work
			switch n {
			case "Relay human decisions":
				want = c.relay
			case "Triage feedback":
				want = c.triage
			case "Stale locks":
				want = c.stale
			case "Waiting topics":
				want = c.waiting
			}
			if got := autos[n].Get("trigger"); got != want {
				t.Errorf("%q: %s runs %v, want %s", c.extra, n, got, want)
			}
		}
	}
}

// lock_timeout_hours goes to the Stale locks precheck: 6 by default, 0 turns the check off.
func TestLockTimeoutGoesToStaleLocks(t *testing.T) {
	for extra, hours := range map[string]string{"": "6", "lock_timeout_hours: 0": "0", "lock_timeout_hours: 168": "168", "lock_timeout_hours: ~": "6"} {
		autos, _ := automationsOf(t, renderText(t, minimal+extra+"\n", ""))
		if pre := autos["Stale locks"].Get("precheck").(string); !strings.Contains(pre, " --hours "+hours+"\n") && !strings.Contains(pre, " --hours "+hours+" ") {
			t.Errorf("%q: %s", extra, pre)
		}
	}
}

// The lock is taken before the bot starts (#41, #61, #71): every locking automation's precheck
// is issue-take of its own input labels, never of a blocked, human-owned or needs-human topic,
// with no pipe (its exit code is the precheck's). Triage feedback and the relay skip the same
// topics; exactly ten prechecks name factory:blocked, eleven factory:needs-human.
func TestEveryLockingPrecheckTakesItsTopic(t *testing.T) {
	autos, names := automationsOf(t, renderText(t, minimal, ""))
	f := goldenHome + "/bin/squad forge "
	for name, labels := range map[string]string{
		"Qualify new topics": "factory:intake", "Write or fix specs": "factory:spec-changes,factory:ready-for-spec",
		"Review specs": "factory:spec-review", "Checkpoints": "factory:gate", "Write acceptance tests": "factory:ready-for-tests",
		"Implement": "factory:ready-for-dev", "Code review": "factory:in-review", "Ship": "factory:ready-to-release",
	} {
		want := f + "issue-take -R acme/shop --any " + labels + " --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress"
		if a, ok := autos[name]; !ok || a.Get("precheck") != want {
			t.Errorf("%s: precheck %v\nwant %s", name, autos[name], want)
		}
	}
	for name, want := range map[string]string{
		"Triage feedback":       f + "issue-next -R acme/shop --with support --without support:triaged,factory:blocked,factory:human-owned | grep -q .",
		"Relay human decisions": f + "issue-count -R acme/shop --with factory:needs-human --any human:go,human:no-go --without factory:in-progress,factory:human-owned | grep -qv '^0$'",
	} {
		if autos[name] == nil || autos[name].Get("precheck") != want {
			t.Errorf("%s: precheck %v\nwant %s", name, autos[name], want)
		}
	}
	// Ten prechecks name factory:blocked (the eight and Triage skip it, Waiting topics reads it,
	// #108); eleven name factory:needs-human (the eight, the relay, Stale locks and Waiting
	// topics), the relay alone after --with (#61 AC4).
	blocked, waiting := 0, 0
	for _, n := range names {
		pre := autos[n].Get("precheck").(string)
		if strings.Contains(pre, "factory:blocked") {
			blocked++
		}
		if strings.Contains(pre, "factory:needs-human") {
			waiting++
		}
		if strings.Contains(pre, "--with factory:needs-human") != (n == "Relay human decisions") {
			t.Errorf("%s: --with factory:needs-human in %s", n, pre)
		}
	}
	if blocked != 10 || waiting != 11 {
		t.Errorf("%d prechecks name factory:blocked, want 10; %d factory:needs-human, want 11", blocked, waiting)
	}
	// A precheck reads issues only (#71 AC22): issue-next, issue-count or issue-take, and
	// issue-stale for Stale locks; never a cr-* verb or gh.
	verb := regexp.MustCompile(`forge\.py (\S+)`)
	for _, n := range names {
		pre := autos[n].Get("precheck").(string)
		for _, m := range verb.FindAllStringSubmatch(pre, -1) {
			if ok := m[1] == "issue-next" || m[1] == "issue-count" || m[1] == "issue-take" || (n == "Stale locks" && m[1] == "issue-stale"); !ok {
				t.Errorf("%s: its precheck calls %s", n, m[1])
			}
		}
		if strings.Contains(pre, "gh ") || strings.Contains(pre, "glab ") {
			t.Errorf("%s: its precheck calls the forge's CLI: %s", n, pre)
		}
	}
}

// factory:human-owned (#71 AC1): declared once, right after factory:blocked, for the owner only.
func TestHumanOwnedLabelFollowsBlocked(t *testing.T) {
	data, err := pyyaml.Load(read(t, renderText(t, minimal, ""), "labels.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, l := range data.(*pyyaml.Map).Get("labels").([]any) {
		m := l.(*pyyaml.Map)
		names = append(names, m.Get("name").(string))
		if m.Get("name") == "factory:human-owned" {
			if desc := m.Get("description").(string); m.Get("color") != "1d1d1d" || desc != "Taken over by the owner: no bot touches it again" || len(desc) > 100 {
				t.Errorf("factory:human-owned: %v %q", m.Get("color"), desc)
			}
		}
	}
	at := -1
	for i, n := range names {
		if n == "factory:human-owned" {
			if at >= 0 {
				t.Errorf("factory:human-owned declared twice")
			}
			at = i
		}
	}
	if at < 1 || names[at-1] != "factory:blocked" {
		t.Errorf("factory:human-owned is not right after factory:blocked: %v", names)
	}
}

// support_label names the feedback label everywhere (#40 AC15-AC16): discovery claims and
// releases a feedback issue by it, the gatekeeper and release tell a topic from feedback by it,
// and no rendered instruction or automation still says support.
func TestSupportLabelNamesTheFeedbackLabel(t *testing.T) {
	out := renderText(t, minimal+"support_label: feedback\n", "")
	files := map[string]string{"automations.yaml": read(t, out, "automations.yaml"), "FLOW.md": read(t, out, "FLOW.md")}
	souls, _ := filepath.Glob(filepath.Join(out, "bots", "*", "SOUL.md"))
	for _, f := range souls {
		files[f] = read(t, f)
	}
	for f, text := range files {
		if strings.Contains(strings.ToLower(text), "support") {
			t.Errorf("%s still says support", f)
		}
	}
	disc := read(t, out, "bots", "discovery", "SOUL.md")
	for _, want := range []string{
		goldenHome + "/bin/squad forge issue-claim -R acme/shop <n> --with feedback --without feedback:triaged --lock factory:in-progress",
		"feedback:triaged",
	} {
		if !strings.Contains(disc, want) {
			t.Errorf("discovery lacks %q", want)
		}
	}
	for _, bot := range []string{"gatekeeper", "release"} {
		if !strings.Contains(collapse(read(t, out, "bots", bot, "SOUL.md")), "A topic is an issue with at least one `factory:` label and without the `feedback` label") {
			t.Errorf("%s: no topic definition with the feedback label", bot)
		}
	}
	autos, _ := automationsOf(t, out)
	if pre := autos["Triage feedback"].Get("precheck").(string); !strings.Contains(pre, "--with feedback --without feedback:triaged,") {
		t.Errorf("Triage feedback: %s", pre)
	}
}

// A role's own model goes to its automations (and only to them); a role's agent or its workers
// never do. Workers fall back to their role's bot, the bot to the defaults.
func TestRolesSetTheModelsAndAgents(t *testing.T) {
	out, _ := renderInto(t, project(t, "roles"))
	autos, names := automationsOf(t, out)
	own := map[string]string{"gatekeeper": "claude-haiku-5-5", "review": "gpt-5.5"}
	for _, n := range names {
		model, has := autos[n].Lookup("model")
		want, mine := own[autos[n].Get("bot").(string)]
		if has != mine || (mine && model != want) {
			t.Errorf("%s (%v): model %v, %v", n, autos[n].Get("bot"), model, has)
		}
	}
	p, err := Load(filepath.Join(project(t, "roles"), ".factory", "project.yaml"), &Kit{Dir: kitDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	for role, want := range map[string][4]string{
		"review":     {"codex", "gpt-5.5", "codex", "gpt-5.5"},
		"dev":        {"claude", "claude-opus-5-6", "codex", "gpt-5.5"},
		"gatekeeper": {"claude", "claude-haiku-5-5", "claude", "claude-haiku-5-5"},
		"spec":       {"claude", "claude-opus-5-6", "claude", "claude-opus-5-6"},
		"foreman":    {"claude", "claude-opus-5-6", "claude", "claude-opus-5-6"},
	} {
		a, m, wa, wm := p.Setup(role)
		if got := [4]string{a.(string), m.(string), wa.(string), wm.(string)}; got != want {
			t.Errorf("%s: %v, want %v", role, got, want)
		}
	}
	if soul := read(t, out, "bots", "dev", "SOUL.md"); !strings.Contains(soul, "--agent codex --model gpt-5.5") {
		t.Errorf("dev's workers are not started with codex and gpt-5.5")
	}
	if soul := read(t, out, "bots", "foreman", "SOUL.md"); !strings.Contains(soul, "`codex` for `review`, and `claude` for every other bot") {
		t.Errorf("the foreman does not create review with codex")
	}
}

func TestPrintAgentsListsBotsThenWorkers(t *testing.T) {
	kit := &Kit{Dir: kitDir(t)}
	p, err := Load(filepath.Join(project(t, "roles"), ".factory", "project.yaml"), kit)
	if err != nil {
		t.Fatal(err)
	}
	got, err := kit.Agents(p)
	if err != nil {
		t.Fatal(err)
	}
	want := "bot\tdev\tclaude\nbot\tdiscovery\tclaude\nbot\tforeman\tclaude\nbot\tgatekeeper\tclaude\nbot\tpo\tclaude\n" +
		"bot\trelease\tclaude\nbot\treview\tcodex\nbot\tspec\tclaude\nbot\tspec-review\tclaude\nbot\ttests\tclaude\n" +
		"worker\tdev\tcodex\nworker\tdiscovery\tclaude\nworker\tgatekeeper\tclaude\nworker\tpo\tclaude\n" +
		"worker\trelease\tclaude\nworker\treview\tcodex\nworker\tspec\tclaude\nworker\tspec-review\tclaude\nworker\ttests\tclaude\n"
	if got != want {
		t.Errorf("got\n%s", got)
	}
}

// A prefix names the bots <prefix>-<role> and the automations "<prefix>: <name>"; none, the roles.
func TestBotPrefixNamesBotsAndAutomations(t *testing.T) {
	out, _ := renderInto(t, project(t, "prefixed"))
	autos, names := automationsOf(t, out)
	seen := map[string]bool{}
	for _, n := range names {
		if !strings.HasPrefix(n, "shop: ") || seen[n] {
			t.Errorf("automation %q", n)
		}
		seen[n] = true
		if bot := autos[n].Get("bot").(string); !strings.HasPrefix(bot, "shop-") {
			t.Errorf("%s: bot %s", n, bot)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "bots", "shop-foreman", "SOUL.md")); err != nil {
		t.Error(err)
	}
	out, _ = renderInto(t, project(t, "default"))
	autos, names = automationsOf(t, out)
	if names[0] != "Triage feedback" || autos[names[0]].Get("bot") != "discovery" {
		t.Errorf("unprefixed: %v", names)
	}
}

// skip_for_owner_topics: true adds the PO's rule and the owner:topic label; absent or false, neither.
func TestOwnerTopicsAddsTheRuleAndTheLabel(t *testing.T) {
	out, _ := renderInto(t, project(t, "prefixed"))
	if !strings.Contains(read(t, out, "labels.yaml"), `name: "owner:topic"`) {
		t.Errorf("no owner:topic label")
	}
	first := "(`skip_for_owner_topics: true`).** In `"
	if !strings.Contains(read(t, out, "bots", "shop-po", "SOUL.md"), first) {
		t.Errorf("the PO has no owner's topics rule")
	}
	out, _ = renderInto(t, project(t, "default"))
	if strings.Contains(read(t, out, "labels.yaml"), "owner:topic") || strings.Contains(read(t, out, "bots", "po", "SOUL.md"), first) {
		t.Errorf("owner's topics on without the policy key")
	}
}

// owner_language other than language: the bots write to the owner in it in Orca, and in
// language everywhere else; the same language (any spacing) is no split.
func TestOwnerLanguageSplitsTheLanguageRule(t *testing.T) {
	out, line := renderInto(t, project(t, "prefixed"))
	if !strings.Contains(read(t, out, "bots", "shop-dev", "SOUL.md"), "You write **in English**: issues, comments, PR descriptions and release notes. You write to Alex **in Français** in Orca.") {
		t.Errorf("dev's language rule")
	}
	if !strings.Contains(read(t, out, "bots", "shop-foreman", "SOUL.md"), "I write to Alex in Français, in Orca. Anything I write on GitHub is in English.") {
		t.Errorf("the foreman's language rule")
	}
	if !strings.Contains(line, "(bots write in English, to Alex in Français, model") {
		t.Errorf("summary: %s", line)
	}
	out = renderText(t, minimal+"owner_language: '  English '\n", "")
	if !strings.Contains(read(t, out, "bots", "dev", "SOUL.md"), "You write **in English**: issues, comments, PR descriptions, release notes and messages in Orca.") {
		t.Errorf("same language is a split")
	}
}

// GitLab: the forge's names in the instructions, its issue urls, forge.json with its url.
func TestGitLabProfileNamesTheForge(t *testing.T) {
	out, _ := renderInto(t, project(t, "gitlab"))
	if got := read(t, out, "forge.json"); got != `{"type": "gitlab", "url": "https://gitlab.example.com:8443/git"}`+"\n" {
		t.Errorf("forge.json: %s", got)
	}
	soul := read(t, out, "bots", "review", "SOUL.md")
	for _, want := range []string{"GitLab", "`DEVELOPER`, `MAINTAINER` or `OWNER` on the project"} {
		if !strings.Contains(soul+read(t, out, "bots", "dev", "SOUL.md"), want) {
			t.Errorf("no %q", want)
		}
	}
}

// The trusted authors the bots read comments from are the forge's: a safety rule (#16).
func TestTrustedAuthorsAreTheForgesOwnRoles(t *testing.T) {
	out, _ := renderInto(t, project(t, "default"))
	if !strings.Contains(read(t, out, "bots", "dev", "SOUL.md"), "`OWNER`, `MEMBER` or `COLLABORATOR` on the repo") {
		t.Errorf("GitHub: trusted authors missing")
	}
}

// The project's policy wins over the kit's template; without one, the template's.
func TestTheProjectPolicyWins(t *testing.T) {
	out := renderText(t, minimal, "always:\n  - id: mine\n    when: \"{{product}} ships\"\n")
	if got := read(t, out, "policy.yaml"); got != "always:\n  - id: mine\n    when: \"Shop ships\"\n" {
		t.Errorf("policy.yaml: %q", got)
	}
	out = renderText(t, minimal, "")
	if !strings.Contains(read(t, out, "policy.yaml"), "product-go-no-go") {
		t.Errorf("the template's policy is not used")
	}
}

// cmd_all chains the commands given, in order, skipping the blank ones; context and the other
// optional fields fall back to the kit's defaults.
func TestOptionalFieldsFallBack(t *testing.T) {
	kit := &Kit{Dir: kitDir(t)}
	dir := writeProfile(t, minimal+"commands: {install: npm ci, check: ' ', test: npm test, build: ''}\ncontext: '  '\n")
	p, err := Load(filepath.Join(dir, ".factory", "project.yaml"), kit)
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Variables("/c", "/h", "/k")
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		"cmd_all": "npm ci && npm test", "cmd_check": " ", "cmd_build": "(none)",
		"context": "Shop (no context given in .factory/project.yaml).", "timezone": "UTC",
		"specs": "specs/", "tests": "tests/", "protected": "`.github/`, `.factory/`", "release_branch": "main",
		"merge": "rebase", "deploy": "Releases do not deploy anything.", "support_label": "support",
		"large_diff_lines": "1000", "lock_timeout_hours": "6", "bot_name_prefix": "", "repo_name": "shop",
		"issue_url": "https://github.com/acme/shop/issues/", "forge_terms": "",
	} {
		if got := pyyaml.Str(v[k]); got != want {
			t.Errorf("%s: %q, want %q", k, got, want)
		}
	}
}

// Another squad's home is refused, and nothing in it changes; the same squad's is rendered again.
func TestAHomeOfAnotherSquadIsRefused(t *testing.T) {
	kit := &Kit{Dir: kitDir(t)}
	out, _ := renderInto(t, project(t, "default")) // your-org/your-repo, no prefix
	before := read(t, out, "bots", "dev", "SOUL.md")
	for _, profile := range []string{
		strings.Replace(minimal, "repo: acme/shop", "repo: acme/other", 1),
		strings.Replace(minimal, "repo: acme/shop", "repo: your-org/your-repo", 1) + "bot_prefix: x\n",
	} {
		dir := writeProfile(t, profile)
		p, err := Load(filepath.Join(dir, ".factory", "project.yaml"), kit)
		if err != nil {
			t.Fatal(err)
		}
		_, err = kit.Render(p, Options{Project: dir, Out: out, Kit: "/k"})
		if err == nil || !strings.HasPrefix(err.Error(), "render: "+out+" holds another squad (repo your-org/your-repo, bot_prefix none; this profile: repo ") ||
			!strings.HasSuffix(err.Error(), "): nothing written") {
			t.Errorf("got %v", err)
		}
		if read(t, out, "bots", "dev", "SOUL.md") != before {
			t.Errorf("the home changed")
		}
	}
	// A home whose project.yaml cannot be read is another squad's ("?").
	if err := os.WriteFile(filepath.Join(out, "project.yaml"), []byte("repo: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, _ := Load(filepath.Join(project(t, "default"), ".factory", "project.yaml"), kit)
	if _, err := Guard(out, p, false); err == nil || !strings.Contains(err.Error(), "(repo ?, bot_prefix ?;") {
		t.Errorf("got %v", err)
	}
}

// --claim: "absent" for a missing or empty folder, "same" for this squad's home; a folder with
// files but no project.yaml is refused (strict), when a render would write into it.
func TestClaim(t *testing.T) {
	kit := &Kit{Dir: kitDir(t)}
	p, _ := Load(filepath.Join(project(t, "default"), ".factory", "project.yaml"), kit)
	empty := t.TempDir()
	for dir, want := range map[string]string{filepath.Join(empty, "none"): "absent", empty: "absent"} {
		if got, err := Guard(dir, p, true); err != nil || (got != want && !(got == "none" && want == "absent")) {
			t.Errorf("%s: %s, %v", dir, got, err)
		}
	}
	out, _ := renderInto(t, project(t, "default"))
	if got, err := Guard(out, p, true); got != "same" || err != nil {
		t.Errorf("own home: %s, %v", got, err)
	}
	stray := t.TempDir()
	_ = os.WriteFile(filepath.Join(stray, "notes"), nil, 0o644)
	if _, err := Guard(stray, p, true); err == nil {
		t.Errorf("a folder of files was claimed")
	}
	if got, err := Guard(stray, p, false); got != "none" || err != nil {
		t.Errorf("render into a folder of files: %s, %v", got, err)
	}
}

func TestHomeIsDotSquadOrItsPrefixedName(t *testing.T) {
	kit := &Kit{Dir: kitDir(t)}
	t.Setenv("HOME", "/home/orca/")
	for name, want := range map[string]string{"default": "/home/orca/.squad", "prefixed": "/home/orca/.squad-shop"} {
		p, _ := Load(filepath.Join(project(t, name), ".factory", "project.yaml"), kit)
		if got, err := Home(p); got != want || err != nil {
			t.Errorf("%s: %s, %v", name, got, err)
		}
	}
}

// A render replaces bots/ as a whole and keeps the home's other files (claim.lock, clone, ...).
func TestRenderReplacesBotsAndKeepsTheRest(t *testing.T) {
	kit := &Kit{Dir: kitDir(t)}
	out, _ := renderInto(t, project(t, "default"))
	_ = os.MkdirAll(filepath.Join(out, "bots", "old-bot"), 0o755)
	_ = os.WriteFile(filepath.Join(out, "claim.lock"), []byte("x"), 0o600)
	// The queue of topics taken for the bots (#41): a sync keeps it, as it is.
	_ = os.WriteFile(filepath.Join(out, "taken.json"), []byte(`{"factory:ready-for-dev": [7, 9]}`+"\n"), 0o600)
	_ = os.MkdirAll(filepath.Join(out, "board-web"), 0o755)
	_ = os.WriteFile(filepath.Join(out, "board-web", "port"), []byte("8790\n"), 0o644)
	p, _ := Load(filepath.Join(project(t, "default"), ".factory", "project.yaml"), kit)
	if _, err := kit.Render(p, Options{Project: project(t, "default"), Out: out, Kit: "/k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "bots", "old-bot")); !os.IsNotExist(err) {
		t.Errorf("an old bot folder stayed")
	}
	if read(t, out, "claim.lock") != "x" {
		t.Errorf("claim.lock changed")
	}
	if info, err := os.Stat(filepath.Join(out, "taken.json")); err != nil || info.Mode().Perm() != 0o600 || read(t, out, "taken.json") != `{"factory:ready-for-dev": [7, 9]}`+"\n" {
		t.Errorf("taken.json changed")
	}
	// The web board (squad board-web) lives in the home too: a new render keeps it.
	if read(t, out, "board-web/port") != "8790\n" {
		t.Errorf("the web board did not survive the render")
	}
}

// The kit's bin/squad goes into the home (0755); a kit without one removes an earlier copy.
func TestRenderCopiesTheKitsBinary(t *testing.T) {
	kit := t.TempDir()
	src := kitDir(t)
	for _, d := range []string{"squad", "templates"} {
		if err := os.Symlink(filepath.Join(src, d), filepath.Join(kit, d)); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(filepath.Join(kit, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(kit, "bin", "squad"), []byte("binary"), 0o644)
	k := &Kit{Dir: kit}
	p, _ := Load(filepath.Join(project(t, "default"), ".factory", "project.yaml"), k)
	out := filepath.Join(t.TempDir(), "home")
	if _, err := k.Render(p, Options{Project: project(t, "default"), Out: out, Kit: "/k"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(out, "bin", "squad"))
	if err != nil || info.Mode().Perm() != 0o755 || read(t, out, "bin", "squad") != "binary" {
		t.Fatalf("bin/squad: %v", err)
	}
	_ = os.Remove(filepath.Join(kit, "bin", "squad"))
	if _, err := k.Render(p, Options{Project: project(t, "default"), Out: out, Kit: "/k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "bin", "squad")); !os.IsNotExist(err) {
		t.Errorf("an earlier kit's binary stayed")
	}
}

func TestPurePathIsPathlibs(t *testing.T) {
	for in, want := range map[string]string{"/a//b/": "/a/b", "a/./b": "a/b", ".": ".", "": ".", "/a/../b": "/a/../b", "//x": "//x", "///x": "/x"} {
		if got := PurePath(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
