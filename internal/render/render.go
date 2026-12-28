package render

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/arbitration"
	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// Kit is the kit the squad is rendered from: its squad/ and templates/ folders.
type Kit struct{ Dir string }

func (k *Kit) path(parts ...string) string {
	return filepath.Join(append([]string{k.Dir}, parts...)...)
}

func (k *Kit) read(parts ...string) (string, error) {
	b, err := os.ReadFile(k.path(parts...))
	if err != nil {
		return "", failf("%s", err)
	}
	return string(b), nil
}

// Bots is the kit's bots: the folder names of squad/bots/, sorted (the foreman included).
func (k *Kit) Bots() ([]string, error) {
	entries, err := os.ReadDir(k.path("squad", "bots"))
	if err != nil {
		return nil, failf("%s is not a kit (no squad/bots/): %s", k.Dir, err)
	}
	var out []string
	for _, e := range entries {
		info, err := os.Stat(k.path("squad", "bots", e.Name()))
		if err == nil && info.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// Roles is the bots except the foreman, which is created by hand and starts no workers.
func (k *Kit) Roles() ([]string, error) {
	bots, err := k.Bots()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, b := range bots {
		if b != "foreman" {
			out = append(out, b)
		}
	}
	return out, nil
}

// Values is the placeholders and what fills them.
type Values map[string]any

func (v Values) with(extra Values) Values {
	out := Values{}
	for k, x := range v {
		out[k] = x
	}
	for k, x := range extra {
		out[k] = x
	}
	return out
}

// Fill replaces every {{placeholder}} of text; an unknown one is refused, where naming the file.
func Fill(text string, v Values, where string) (string, error) {
	var err error
	out := placeholder.ReplaceAllStringFunc(text, func(m string) string {
		key := placeholder.FindStringSubmatch(m)[1]
		x, ok := v[key]
		if !ok {
			if err == nil {
				err = failf("%s: unknown placeholder {{%s}}", where, key)
			}
			return m
		}
		return pyyaml.Str(x)
	})
	return out, err
}

func cronOf(n int64) string {
	switch n {
	case 1:
		return "* * * * *"
	case 60:
		return "0 * * * *"
	}
	return fmt.Sprintf("*/%d * * * *", n)
}

func (p *Profile) triggers() Values {
	n, _ := everyMinutesOf("project.yaml", p.Data)
	out := Values{"trigger_default": "*/3 * * * *", "trigger_relay": "*/2 * * * *", "trigger_triage": "*/10 * * * *"}
	if n != 0 {
		for k := range out {
			out[k] = cronOf(n)
		}
	}
	out["trigger_stale"] = cronOf(max(n, triggerStaleMin))
	out["trigger_waiting"] = cronOf(max(n, triggerWaitingMin))
	return out
}

func (p *Profile) forgeValues() Values {
	f, repo := p.Forge(), p.Repo()
	if f.Type == "gitlab" {
		return Values{
			"forge_name":      "GitLab",
			"forge_cli":       "glab",
			"issue_url":       f.URL + "/" + repo + "/-/issues/",
			"trusted_authors": "`DEVELOPER`, `MAINTAINER` or `OWNER` on the project (the Developer role or above, given directly or inherited from a group)",
			"squad_authors":   "`OWNER` or `MAINTAINER` (owner's token) or as `DEVELOPER` or above (a dedicated bot account, a member of the project)",
			"forge_terms":     " This repo is a GitLab project: a PR is a merge request, and an issue or PR number (`<n>`, `#<n>`) is its iid, the number GitLab shows in the project, never its global id.",
		}
	}
	return Values{
		"forge_name":      "GitHub",
		"forge_cli":       "gh",
		"issue_url":       "https://github.com/" + repo + "/issues/",
		"trusted_authors": "`OWNER`, `MEMBER` or `COLLABORATOR` on the repo",
		"squad_authors":   "`OWNER` (owner's token) or as `COLLABORATOR`/`MEMBER` (a dedicated bot account)",
		"forge_terms":     "",
	}
}

// botAgents is the foreman's step-3 sentence: which agent each bot is created with.
func (p *Profile) botAgents() (string, error) {
	roles, err := p.Kit.Roles()
	if err != nil {
		return "", err
	}
	def := p.get("agent")
	var items []string
	for _, r := range roles {
		a, _, _, _ := p.Setup(r)
		if !pyyaml.Equal(a, def) {
			items = append(items, fmt.Sprintf("`%s` for `%s`", pyyaml.Str(a), p.BotName(r)))
		}
	}
	if len(items) == 0 {
		return fmt.Sprintf("`%s` for every bot", pyyaml.Str(def)), nil
	}
	return strings.Join(items, ", ") + fmt.Sprintf(", and `%s` for every other bot", pyyaml.Str(def)), nil
}

func mapOf(v any) *pyyaml.Map {
	if m, ok := pyyaml.Or(v, pyyaml.NewMap()).(*pyyaml.Map); ok {
		return m
	}
	return pyyaml.NewMap()
}

// orStr is `value or default`, as text.
func orStr(v any, def string) any { return pyyaml.Or(v, def) }

// Variables is variables(): every placeholder of the kit's files.
func (p *Profile) Variables(clone, squadHome, kit string) (Values, error) {
	paths, cmds, release := mapOf(p.get("paths")), mapOf(p.get("commands")), mapOf(p.get("release"))
	protected := pyyaml.Or(paths.Get("protected"), []any{".github/", ".factory/"})
	var prot []string
	if list, ok := protected.([]any); ok {
		for _, x := range list {
			prot = append(prot, "`"+pyyaml.Str(x)+"`")
		}
	} else {
		for _, c := range pyyaml.Str(protected) {
			prot = append(prot, "`"+string(c)+"`")
		}
	}
	lang, owner, toOwner := pyyaml.Str(p.get("language")), pyyaml.Str(p.get("owner")), pyyaml.Str(p.OwnerLanguage())
	fv := p.forgeValues()
	on := fv["forge_name"].(string)
	var languageRule, ownerLanguageRule string
	if p.isSplit() {
		languageRule = fmt.Sprintf("You write **in %s**: issues, comments, PR descriptions and release notes. "+
			"You write to %s **in %s** in Orca. When you relay %s's answer on %s, "+
			"quote it word for word, in the language it was given; the rest of the comment is in %s.",
			lang, owner, toOwner, owner, on, lang)
		ownerLanguageRule = fmt.Sprintf("I write to %s in %s, in Orca. Anything I write on %s is in %s.", owner, toOwner, on, lang)
	} else {
		languageRule = fmt.Sprintf("You write **in %s**: issues, comments, PR descriptions, release notes and messages in Orca.", lang)
		ownerLanguageRule = fmt.Sprintf("I write to %s in %s.", owner, lang)
	}
	var steps []string
	for _, k := range []string{"install", "check", "test", "build"} {
		if s := pyyaml.Str(pyyaml.Or(cmds.Get(k), "")); pyjson.Strip(s) != "" {
			steps = append(steps, s)
		}
	}
	strip := func(v any) string { return pyjson.Strip(pyyaml.Str(pyyaml.Or(v, ""))) }
	context := strip(p.get("context"))
	if context == "" {
		context = pyyaml.Str(p.get("product")) + " (no context given in .factory/project.yaml)."
	}
	deploy := strip(release.Get("deploy"))
	if deploy == "" {
		deploy = "Releases do not deploy anything."
	}
	repo := p.Repo()
	if !pyyaml.Truthy(cmds.Get("test")) {
		return nil, failf("commands.test is required: the squad works test-first")
	}
	botAgents, err := p.botAgents()
	if err != nil {
		return nil, err
	}
	lines, ok := p.Data.Lookup("large_diff_lines")
	if !ok {
		lines = int64(1000)
	}
	hours, _ := lockTimeoutHoursOf("project.yaml", p.Data)
	namePrefix := ""
	if pyyaml.Truthy(p.get("bot_prefix")) {
		namePrefix = pyyaml.Str(p.get("bot_prefix")) + "-"
	}
	v := Values{
		"repo":                repo,
		"repo_name":           repo[strings.LastIndex(repo, "/")+1:],
		"product":             p.get("product"),
		"context":             context,
		"owner":               p.get("owner"),
		"language":            p.get("language"),
		"language_rule":       languageRule,
		"owner_language_rule": ownerLanguageRule,
		"timezone":            orStr(p.get("timezone"), "UTC"),
		"agent":               p.get("agent"),
		"model":               p.get("model"),
		"specs":               orStr(paths.Get("specs"), "specs/"),
		"protected":           strings.Join(prot, ", "),
		"cmd_install":         orStr(cmds.Get("install"), "(none)"),
		"cmd_check":           orStr(cmds.Get("check"), "(none)"),
		"cmd_test":            cmds.Get("test"),
		"cmd_build":           orStr(cmds.Get("build"), "(none)"),
		"cmd_all":             strings.Join(steps, " && "),
		"test_framework":      orStr(p.get("test_framework"), "the project's test framework"),
		"release_branch":      orStr(release.Get("branch"), "main"),
		"merge":               orStr(release.Get("merge"), "rebase"),
		"deploy":              deploy,
		"release_url":         orStr(release.Get("url"), "the product"),
		"support_label":       orStr(p.get("support_label"), "support"),
		"clone":               clone,
		"squad_home":          squadHome,
		"kit":                 kit,
		"bot_prefix":          orStr(p.get("bot_prefix"), ""),
		"foreman":             p.BotName("foreman"),
		"bot_agents":          botAgents,
		"large_diff_lines":    lines,
		"lock_timeout_hours":  hours,
		"bot_name_prefix":     namePrefix,
	}
	for k, x := range testsValues(paths) {
		v[k] = x
	}
	for k, x := range p.triggers() {
		v[k] = x
	}
	for k, x := range fv {
		v[k] = x
	}
	return v, nil
}

// productGoOption is the rules a key of the policy is on for, among those that may carry it
// (skip_for_owner_topics, decide_on_spec and owner_may_skip_tests on product-go-no-go, planned_protected_changes on
// guard-violation, arbitrate on disagreement and dev-attempts), in their order, refusing a value or
// a place it cannot take. The key is looked for on every mapping item of every top-level list.
func productGoOption(data any, key string, allowed ...string) ([]string, error) {
	where := "policy.yaml: " + key
	found := map[string]map[bool]bool{}
	if m, ok := data.(*pyyaml.Map); ok {
		for _, section := range m.Keys {
			items, ok := m.Get(section).([]any)
			if !ok {
				continue
			}
			for _, item := range items {
				im, ok := item.(*pyyaml.Map)
				if !ok || !im.Has(key) {
					continue
				}
				rule, _ := im.Get("id").(string)
				if !contains(allowed, rule) {
					rules := "rule "
					if len(allowed) > 1 {
						rules = "rules "
					}
					return nil, failf("%s is only allowed on the %s, found on %s in %s", where, rules+strings.Join(allowed, " and "), pyyaml.Repr(im.Get("id")), pyyaml.Repr(section))
				}
				value := im.Get(key)
				if _, ok := value.(bool); value != nil && !ok {
					return nil, failf("%s must be true or false, got %s", where, pyyaml.Repr(value))
				}
				if found[rule] == nil {
					found[rule] = map[bool]bool{}
				}
				found[rule][pyyaml.Truthy(value)] = true
			}
		}
	}
	var on []string
	for _, rule := range allowed {
		if len(found[rule]) > 1 {
			return nil, failf("%s is set both on and off on two %s rules: keep one", where, rule)
		}
		if found[rule][true] {
			on = append(on, rule)
		}
	}
	return on, nil
}

// policy is a policy.yaml once filled, and the options it turns on.
type policy struct {
	text            string
	skipOwnerTopics bool     // skip_for_owner_topics
	decideOnSpec    bool     // decide_on_spec
	plannedChanges  bool     // planned_protected_changes
	ownerMaySkip    bool     // owner_may_skip_tests
	arbitrated      []string // the rules arbitrate is on for
}

// loadPolicy reads and checks the policy. Nothing is written.
func (k *Kit) loadPolicy(project string, v Values) (*policy, error) {
	path := filepath.Join(project, ".factory", "policy.yaml")
	if _, err := os.Stat(path); err != nil {
		path = k.path("templates", ".factory", "policy.yaml")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, failf("%s", err)
	}
	p := &policy{}
	if p.text, err = Fill(string(raw), v, "policy.yaml"); err != nil {
		return nil, err
	}
	data, err := pyyaml.Load(p.text)
	if err != nil {
		return nil, failf("policy.yaml does not parse once filled: %s", pyjson.OneLine(err.Error()))
	}
	for _, o := range []struct {
		key, rule string
		on        *bool
	}{{ownerTopicsKey, productGoRule, &p.skipOwnerTopics}, {decideOnSpecKey, productGoRule, &p.decideOnSpec}, {plannedChangesKey, guardRule, &p.plannedChanges}, {ownerMaySkipKey, productGoRule, &p.ownerMaySkip}} {
		rules, err := productGoOption(data, o.key, o.rule)
		if err != nil {
			return nil, err
		}
		*o.on = len(rules) > 0
	}
	if p.arbitrated, err = productGoOption(data, arbitrateKey, arbitration.Disagreement, arbitration.DevAttempts); err != nil {
		return nil, err
	}
	return p, nil
}

// decideOff is the placeholders of decide_on_spec, and today's text, when the option is off.
var decideOff = Values{
	"decide_untrusted":   "",
	"decide_intake":      "",
	"decide_large_step":  "go on with step 5",
	"decide_large_end":   "The owner's-topic path above never applies to a large topic: its decision is always asked.",
	"decide_owner_topic": "",
	"decide_flow_rule":   "",
	"gate_after_spec":    "No rule applies → `factory:ready-for-tests`. At least one → escalate",
	"gate_pieces":        "",
	"gate_section":       "",
	"gate_relay":         "",
}

const decideFlowRule = "\n11. **The owner decides at the spec gate** (`decide_on_spec: true` in the policy): after spec-review, " +
	"the gatekeeper always asks {{owner}} for the product Go, with the reviewed spec, and that Go holds for that exact spec only. " +
	"po sends a topic {{owner}} opened to spec without a question when nothing else needs an answer; every other topic is also asked at intake."

// decideOn is the same placeholders when the option is on: the texts of the two
// DECIDE_ON_SPEC.md, each one after a line `=== <placeholder>`.
func (k *Kit) decideOn(v Values) (Values, error) {
	texts := map[string]string{"decide_flow_rule": decideFlowRule}
	return k.optionTexts(decideOff, v, texts, "DECIDE_ON_SPEC.md", "po/", "gatekeeper/")
}

// plannedOff is the placeholders of planned_protected_changes, and today's text, when the option
// is off.
var plannedOff = Values{
	"planned_flow_rule":       "",
	"planned_spec_section":    "",
	"planned_spec_review":     "",
	"planned_gate":            "",
	"planned_gate_section":    "",
	"planned_spec_go":         "",
	"planned_relay":           "",
	"planned_go_checks":       "",
	"planned_go_rules":        "",
	"planned_go_never":        "",
	"planned_dev_step":        "",
	"planned_dev_section":     "",
	"planned_update_guard":    "a red guard escalates under `guard-violation`, as today",
	"planned_review":          "",
	"planned_release_ci":      "",
	"planned_release_never":   "",
	"planned_release_merged":  "",
	"planned_release_refused": "",
}

// plannedOn is the same placeholders when the option is on: the texts of PLANNED_CHANGES.md.
// rule is the number of its rule in FLOW.md, guard the name of the guard's check.
func (k *Kit) plannedOn(v Values, rule int, guard string) (Values, error) {
	v = v.with(Values{"planned_rule_number": int64(rule), "guard_check": guard})
	return k.optionTexts(plannedOff, v, map[string]string{}, "PLANNED_CHANGES.md", "")
}

// arbitrateOff is the placeholders of arbitrate, and today's text, when the option is off.
var arbitrateOff = Values{
	"arbitrate_flow_rule":    "",
	"arbitrate_start":        "",
	"arbitrate_disputes":     "",
	"arbitrate_gate":         "",
	"arbitrate_gate_section": "",
	"arbitrate_go_checks":    "",
	"arbitrate_go_reason":    "",
	"arbitrate_release":      "",
	"arbitrate_judge":        "",
}

// arbitrateOn is the same placeholders when the option is on for these rules: the texts of
// ARBITRATION.md. number is the number of its rule in FLOW.md.
func (k *Kit) arbitrateOn(v Values, rules []string, number int) (Values, error) {
	v = v.with(Values{"arbitrate_rule_number": int64(number), "arbitrated_rules": "`" + strings.Join(rules, "`, `") + "`"})
	return k.optionTexts(arbitrateOff, v, map[string]string{}, "ARBITRATION.md", "")
}

// skipOff is the placeholders of owner_may_skip_tests, and today's text, when the option is off.
var skipOff = Values{
	"skip_flow_rule":      "",
	"skip_spec_section":   "",
	"skip_spec_fix":       "",
	"skip_spec_review":    "",
	"skip_gate":           "",
	"skip_gate_section":   "",
	"skip_spec_go":        "",
	"skip_relay":          "",
	"skip_dev_start":      "",
	"skip_dev_step":       "",
	"skip_dev_section":    "",
	"skip_review":         "",
	"skip_review_section": "",
	"skip_checks":         "", // shared by dev and review: it goes on with the comment their section starts
	"skip_tests":          "",
}

// skipOn is the same placeholders when the option is on: the texts of SKIP_TESTS.md. number is the
// number of its rule in FLOW.md.
func (k *Kit) skipOn(v Values, number int) (Values, error) {
	return k.optionTexts(skipOff, v.with(Values{"skip_rule_number": int64(number)}), map[string]string{}, "SKIP_TESTS.md", "")
}

// optionTexts is the placeholders of off, filled with the texts of an option: those given, and
// those of squad/bots/<dir><file>, each one after a line `=== <placeholder>`.
func (k *Kit) optionTexts(off, v Values, texts map[string]string, file string, dirs ...string) (Values, error) {
	out := Values{}
	for _, dir := range dirs {
		raw, err := k.read("squad", "bots", dir+file)
		if err != nil {
			return nil, err
		}
		for _, part := range strings.Split("\n"+raw, "\n=== ")[1:] {
			name, text, _ := strings.Cut(part, "\n")
			texts[name] = strings.TrimRight(text, "\n")
		}
	}
	for name := range off {
		text, ok := texts[name]
		if !ok {
			return nil, failf("%s: no text for %s", file, name)
		}
		filled, err := Fill(text, v, file+": "+name)
		if err != nil {
			return nil, err
		}
		out[name] = filled
	}
	return out, nil
}

// recordSince keeps <home>/decide-on-spec-since: when the option was turned on. An issue opened
// later by a bot carries the helper's mark, so the time is recorded only once the helper is in
// place (a kit without its binary records none: po then asks about every topic).
func recordSince(home string, on, helper bool) error {
	path := filepath.Join(home, forge.SinceFile)
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return failf("%s", err)
		}
		return nil
	}
	raw, err := os.ReadFile(path)
	if err == nil {
		if _, ok := forge.ParseSince(string(raw)); ok {
			return nil
		}
	}
	if !helper {
		return nil
	}
	return writeFile(path, forge.SinceText(time.Now()))
}

// Options is render.py's arguments for a render into Out.
type Options struct {
	Project string // the repo clone
	Out     string // the squad's home
	Kit     string // the kit path, as the bots will see it
	Clone   string // the clone path, as the bots will see it (default: Project, resolved)
	HomeAs  string // the home, as the bots will see it (default: Out; tests render elsewhere)
}

func writeFile(path, text string) error {
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		return failf("%s", err)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return failf("%s", err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return failf("%s", err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return failf("%s", err)
	}
	if err := out.Close(); err != nil {
		return failf("%s", err)
	}
	if mode != 0 {
		if err := os.Chmod(dst, mode); err != nil {
			return failf("%s", err)
		}
	}
	return nil
}

// Helpers is the kit's helper files a home gets, copied as they are (0755): forge.py, which
// hands the old command (python3 <home>/forge.py ...) of a bot rendered before #59 over to
// <home>/bin/squad forge. Helpers of older kits left in a home (comments.py, deps.py, owner.py,
// forge_gitlab.py, split.py) are not removed: a run of an older forge.py may still be reading
// them during the sync.
var Helpers = []string{"forge.py"}

// Render writes the squad into o.Out: the summary line render.py prints.
func (k *Kit) Render(p *Profile, o Options) (string, error) {
	clone := o.Clone
	if clone == "" {
		clone = Resolve(o.Project)
	}
	out := PurePath(o.Out)
	homeAs := out
	if o.HomeAs != "" {
		homeAs = o.HomeAs
	}
	v, err := p.Variables(clone, homeAs, o.Kit)
	if err != nil {
		return "", err
	}
	pol, err := k.loadPolicy(o.Project, v)
	if err != nil {
		return "", err
	}
	skip := skipOff
	if pol.ownerMaySkip {
		number := 11
		for _, on := range []bool{pol.decideOnSpec, pol.plannedChanges, len(pol.arbitrated) > 0} {
			if on {
				number++
			}
		}
		if skip, err = k.skipOn(v, number); err != nil {
			return "", err
		}
	}
	v = v.with(skip)
	planned := plannedOff
	if pol.plannedChanges {
		rule := 11
		if pol.decideOnSpec {
			rule++
		}
		guard := "guard" // the check's name, as cr-protected prints it
		if p.Forge().Type == "gitlab" {
			guard = "factory-guard"
		}
		if planned, err = k.plannedOn(v, rule, guard); err != nil {
			return "", err
		}
	}
	v = v.with(planned)
	decide := decideOff
	if pol.decideOnSpec {
		if decide, err = k.decideOn(v); err != nil {
			return "", err
		}
	}
	v = v.with(decide)
	arbitrate := arbitrateOff
	if len(pol.arbitrated) > 0 {
		number := 11
		for _, on := range []bool{pol.decideOnSpec, pol.plannedChanges} {
			if on {
				number++
			}
		}
		if arbitrate, err = k.arbitrateOn(v, pol.arbitrated, number); err != nil {
			return "", err
		}
	}
	v = v.with(arbitrate)
	v["owner_topic_rule"] = ""
	if pol.skipOwnerTopics {
		section, err := k.read("squad", "bots", "po", "OWNER_TOPICS.md")
		if err != nil {
			return "", err
		}
		filled, err := Fill(strings.TrimRight(section, "\n"), v, "bots/po/OWNER_TOPICS.md")
		if err != nil {
			return "", err
		}
		v["owner_topic_rule"] = filled
	}
	question, err := k.read("squad", "bots", "OWNER_QUESTION.md")
	if err != nil {
		return "", err
	}
	if v["owner_question"], err = Fill(strings.TrimRight(question, "\n"), v, "OWNER_QUESTION.md"); err != nil {
		return "", err
	}
	if _, err := Guard(out, p, false); err != nil {
		return "", err
	}
	bots := filepath.Join(out, "bots")
	if _, err := os.Lstat(bots); err == nil {
		if err := os.RemoveAll(bots); err != nil {
			return "", failf("%s", err)
		}
	}
	if err := os.MkdirAll(bots, 0o777); err != nil {
		return "", failf("%s", err)
	}
	roles, err := k.Bots()
	if err != nil {
		return "", err
	}
	for _, role := range roles {
		// A role's SOUL and its COMMON part give its workers' agent and model; the foreman's, the defaults.
		rv := v
		if role != "foreman" {
			_, _, wa, wm := p.Setup(role)
			rv = v.with(Values{"agent": wa, "model": wm})
		}
		raw, err := k.read("squad", "bots", role, "SOUL.md")
		if err != nil {
			return "", err
		}
		soul, err := Fill(raw, rv, "bots/"+role+"/SOUL.md")
		if err != nil {
			return "", err
		}
		if role != "foreman" {
			common, err := k.read("squad", "bots", "COMMON.md")
			if err != nil {
				return "", err
			}
			filled, err := Fill(common, rv, "COMMON.md")
			if err != nil {
				return "", err
			}
			soul = strings.TrimRightFunc(soul, pyjson.IsSpace) + "\n\n" + filled
		}
		dir := filepath.Join(bots, p.BotName(role))
		if err := os.Mkdir(dir, 0o777); err != nil {
			return "", failf("%s", err)
		}
		if err := writeFile(filepath.Join(dir, "SOUL.md"), soul); err != nil {
			return "", err
		}
	}

	for _, name := range []string{"labels.yaml", "automations.yaml", "FLOW.md"} {
		raw, err := k.read("squad", name)
		if err != nil {
			return "", err
		}
		text, err := Fill(raw, v, name)
		if err != nil {
			return "", err
		}
		if name == "labels.yaml" && pol.skipOwnerTopics {
			text = strings.TrimRight(text, "\n") + "\n" + ownerTopicsLabel
		}
		if strings.HasSuffix(name, ".yaml") {
			data, err := pyyaml.Load(text) // must still parse once filled
			if err != nil {
				return "", failf("%s does not parse once filled: %s", name, pyjson.OneLine(err.Error()))
			}
			if name == "automations.yaml" {
				if text, err = p.automations(text, data, roles); err != nil {
					return "", err
				}
			}
		}
		if err := writeFile(filepath.Join(out, name), text); err != nil {
			return "", err
		}
	}

	if err := writeFile(filepath.Join(out, "policy.yaml"), pol.text); err != nil {
		return "", err
	}
	if err := copyFile(p.Path, filepath.Join(out, "project.yaml"), 0); err != nil {
		return "", err
	}
	for _, h := range Helpers {
		if err := copyFile(k.path("squad", h), filepath.Join(out, h), 0o755); err != nil {
			return "", err
		}
	}
	f := pyjson.NewObject().Set("type", p.Forge().Type).Set("url", p.Forge().URL)
	if err := writeFile(filepath.Join(out, "forge.json"), pyjson.DumpASCII(f)+"\n"); err != nil {
		return "", err
	}
	// The binary of this kit's release (install/squad-binary.sh): the forge helper the bots call,
	// <home>/bin/squad forge; without one, none of an earlier kit stays.
	binary := k.path("bin", "squad")
	home := filepath.Join(out, "bin", "squad")
	info, err := os.Stat(binary)
	helper := err == nil && info.Mode().IsRegular()
	if helper {
		if err := os.MkdirAll(filepath.Join(out, "bin"), 0o777); err != nil {
			return "", failf("%s", err)
		}
		if err := copyFile(binary, home+".new", 0o755); err != nil {
			return "", err
		}
		if err := os.Rename(home+".new", home); err != nil {
			return "", failf("%s", err)
		}
	} else if _, err := os.Stat(home); err == nil {
		if err := os.Remove(home); err != nil {
			return "", failf("%s", err)
		}
	}
	if err := recordSince(out, pol.decideOnSpec, helper); err != nil {
		return "", err
	}

	toOwner := ""
	if p.isSplit() {
		toOwner = fmt.Sprintf(", to %s in %s", pyyaml.Str(p.get("owner")), pyyaml.Str(p.OwnerLanguage()))
	}
	return fmt.Sprintf("Rendered %d bots for %s into %s (bots write in %s%s, model %s, foreman: %s).",
		len(roles), p.Repo(), out, pyyaml.Str(p.get("language")), toOwner, pyyaml.Str(p.get("model")), v["foreman"]), nil
}

// automations is the rendered automations.yaml: each bot named, its model when its role has
// its own, its name prefixed for a prefixed squad, under the kit's head comment.
func (p *Profile) automations(text string, data any, roles []string) (string, error) {
	m, ok := data.(*pyyaml.Map)
	if !ok {
		return "", failf("automations.yaml: no automations")
	}
	list, ok := m.Get("automations").([]any)
	if !ok {
		return "", failf("automations.yaml: no automations")
	}
	for _, a := range list {
		auto, ok := a.(*pyyaml.Map)
		if !ok {
			return "", failf("automations.yaml: an automation is not a mapping: %s", pyyaml.Repr(a))
		}
		bot, _ := auto.Get("bot").(string)
		if !contains(roles, bot) {
			return "", failf("automations.yaml: unknown bot %s", pyyaml.Repr(auto.Get("bot")))
		}
		_, model, _, _ := p.Setup(bot)
		if !pyyaml.Equal(model, p.get("model")) {
			auto.Set("model", model)
		}
		auto.Set("bot", p.BotName(bot))
		if prefix := p.Prefix(); prefix != "" {
			auto.Set("name", prefix+": "+pyyaml.Str(auto.Get("name")))
		}
	}
	header := "# Rendered by squad render for " + p.Repo() + ". Edit the kit, not this file.\n"
	// Keep the kit's head comment (what a precheck does), which a dump drops.
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "#") {
			break
		}
		header += line + "\n"
	}
	body, err := pyyaml.Dump(data)
	if err != nil {
		return "", failf("automations.yaml: %s", err)
	}
	return header + body, nil
}

// PurePath is str(pathlib.Path(p)): repeated and trailing slashes and "." parts dropped
// (never ".." ones, nor symlinks).
func PurePath(p string) string {
	if p == "" {
		return "."
	}
	lead := ""
	switch {
	case strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///"):
		lead = "//"
	case strings.HasPrefix(p, "/"):
		lead = "/"
	}
	var parts []string
	for _, x := range strings.Split(p, "/") {
		if x != "" && x != "." {
			parts = append(parts, x)
		}
	}
	out := lead + strings.Join(parts, "/")
	if out == "" {
		return "."
	}
	return out
}

// Resolve is str(pathlib.Path(p).resolve()): absolute, symlinks resolved as far as they exist.
func Resolve(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	// Resolve the part that exists, keep the rest.
	dir, rest := abs, ""
	for {
		parent := filepath.Dir(dir)
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = parent
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(real, rest)
		}
		if parent == "/" || parent == "." {
			return abs
		}
	}
}

// isDirNonEmpty says whether path is a folder holding anything.
func isDirNonEmpty(path string) bool {
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) > 0
}

var errNoProject = errors.New("no project.yaml")

// identity is the (repo, bot_prefix) of <out>/project.yaml: errNoProject when there is none,
// ("?", "?") when it cannot be read or has no repo.
func identity(out string) ([2]string, error) {
	f := filepath.Join(out, "project.yaml")
	if _, err := os.Stat(f); errors.Is(err, fs.ErrNotExist) {
		return [2]string{}, errNoProject
	}
	raw, err := os.ReadFile(f)
	if err != nil {
		return [2]string{"?", "?"}, nil
	}
	data, err := pyyaml.Load(string(raw))
	m, ok := data.(*pyyaml.Map)
	if err != nil || !ok || pyjson.Strip(pyyaml.Str(pyyaml.Or(m.Get("repo"), ""))) == "" {
		return [2]string{"?", "?"}, nil
	}
	return [2]string{pyyaml.Str(m.Get("repo")), pyyaml.Str(pyyaml.Or(m.Get("bot_prefix"), ""))}, nil
}

func refuse(out string, theirs [2]string, p *Profile) error {
	show := func(repo, prefix string) string {
		if prefix == "" {
			prefix = "none"
		}
		return "repo " + repo + ", bot_prefix " + prefix
	}
	return failf("%s holds another squad (%s; this profile: %s): nothing written", out, show(theirs[0], theirs[1]), show(p.Repo(), p.Prefix()))
}

// Guard refuses a home that holds another squad: "absent", "none" or "same". strict: files with
// no project.yaml are refused too.
func Guard(out string, p *Profile, strict bool) (string, error) {
	found, err := identity(out)
	if err == errNoProject {
		if strict && isDirNonEmpty(out) {
			return "", refuse(out, [2]string{"?", "?"}, p)
		}
		if !isDirNonEmpty(out) {
			return "absent", nil
		}
		return "none", nil
	}
	if found != [2]string{p.Repo(), p.Prefix()} {
		return "", refuse(out, found, p)
	}
	return "same", nil
}

// Home is the squad's own home: $HOME/.squad, or $HOME/.squad-<bot_prefix> for a prefixed squad.
func Home(p *Profile) (string, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return "", failf("HOME is not set")
	}
	name := ".squad"
	if prefix := p.Prefix(); prefix != "" {
		name += "-" + prefix
	}
	return PurePath(home + "/" + name), nil
}

// Agents is --print-agents: one line per bot, then per role's workers.
func (k *Kit) Agents(p *Profile) (string, error) {
	bots, err := k.Bots()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, bot := range bots {
		a, _, _, _ := p.Setup(bot)
		fmt.Fprintf(&b, "bot\t%s\t%s\n", p.BotName(bot), pyyaml.Str(a))
	}
	for _, bot := range bots {
		if bot != "foreman" {
			_, _, wa, _ := p.Setup(bot)
			fmt.Fprintf(&b, "worker\t%s\t%s\n", p.BotName(bot), pyyaml.Str(wa))
		}
	}
	return b.String(), nil
}
