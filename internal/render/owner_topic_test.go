package render

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The owner's topics (#54): `skip_for_owner_topics` on the policy's product-go-no-go rule.
// On, the render changes the PO's SOUL (issue-owner-topic, the auto-Go) and adds the
// owner:topic label, nothing else; off, in any spelling, the render is the one with no key;
// a value that is not a boolean is refused before anything is written.

const (
	otWhy  = "    why: \"Prioritising is a product decision, not an agent's.\"\n"
	otRel  = "    why: \"A release reaches users and is costly to undo.\"\n"
	otRule = "  - id: product-go-no-go\n    when: \"a new topic leaves intake (the PO's opportunity brief)\"\n" + otWhy
	// The PO's step 5, the escalation the owner's topics leave in place.
	otStep5 = "Ask for the decision (rule `product-go-no-go`): a \"Needs a human\" comment with `<!-- factory:next=factory:ready-for-spec -->`, then remove `factory:intake` and `factory:in-progress` and add `factory:needs-human`."
	otLabel = `{ name: "owner:topic", color: "0052cc", description: "Added by the owner, by hand: my own topic (po may skip the Go)" }`
)

// otPolicy is the template's policy edited: mode as tests/owner_topic.sh's pol.py had them.
func otPolicy(t *testing.T, mode string, v ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(kitDir(t), "templates", ".factory", "policy.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	p := string(b)
	if strings.Count(p, otWhy) != 1 || strings.Count(p, otRel) != 1 || strings.Count(p, otRule) != 1 {
		t.Fatal("the template policy changed: update otWhy, otRel and otRule")
	}
	key := func(val string) string { return "    skip_for_owner_topics: " + val + "\n" }
	always := p[strings.Index(p, "always:\n") : strings.Index(p, "\nspec:\n")+1]
	switch mode {
	case "asis":
	case "key":
		p = strings.Replace(p, otWhy, otWhy+key(v[0]), 1)
	case "keyrelease":
		p = strings.Replace(p, otRel, otRel+key(v[0]), 1)
	case "two":
		p = strings.Replace(strings.Replace(p, otWhy, otWhy+key(v[0]), 1), otRel, otRel+otRule+key(v[1]), 1)
	case "empty":
		p = ""
	case "noalways":
		p = strings.Replace(p, always, "", 1)
	case "norule":
		p = strings.Replace(p, otRule, "", 1)
	case "alwaysstr":
		p = strings.Replace(p, always, "always: \"none\"\n", 1)
	case "extrastr":
		p = strings.Replace(p, otRel, otRel+"  - just a note\n", 1)
	default:
		t.Fatalf("otPolicy: %s", mode)
	}
	return p
}

// otRender renders the template profile with policy (nil: no policy.yaml, the kit's template
// is used) into out: the error.
func otRender(t *testing.T, policy *string, out string) error {
	t.Helper()
	proj, err := os.ReadFile(filepath.Join(kitDir(t), "templates", ".factory", "project.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := writeProfile(t, string(proj))
	if policy != nil {
		if err := os.WriteFile(filepath.Join(dir, ".factory", "policy.yaml"), []byte(*policy), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	kit := &Kit{Dir: kitDir(t)}
	p, err := Load(filepath.Join(dir, ".factory", "project.yaml"), kit)
	if err != nil {
		return err
	}
	_, err = kit.Render(p, Options{Project: dir, Out: out, Kit: "/kit", Clone: "/clone", HomeAs: "/home/orca/.squad"})
	return err
}

func otOK(t *testing.T, policy *string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "home")
	if err := otRender(t, policy, out); err != nil {
		t.Fatal(err)
	}
	return out
}

func str(s string) *string { return &s }

// otFiles is every rendered instruction and config file: each SOUL, labels.yaml,
// automations.yaml, FLOW.md, by path.
func otFiles(t *testing.T, out string) map[string]string {
	t.Helper()
	files := map[string]string{}
	souls, _ := filepath.Glob(filepath.Join(out, "bots", "*", "SOUL.md"))
	for _, f := range souls {
		rel, _ := filepath.Rel(out, f)
		files[rel] = read(t, f)
	}
	for _, f := range []string{"labels.yaml", "automations.yaml", "FLOW.md"} {
		files[f] = read(t, out, f)
	}
	return files
}

// otDiffer is the files that differ between two renders (or exist in one only).
func otDiffer(t *testing.T, a, b string) []string {
	t.Helper()
	fa, fb := otFiles(t, a), otFiles(t, b)
	var diff []string
	for f, ta := range fa {
		if tb, ok := fb[f]; !ok || ta != tb {
			diff = append(diff, f)
		}
	}
	for f := range fb {
		if _, ok := fa[f]; !ok {
			diff = append(diff, f)
		}
	}
	sort.Strings(diff)
	return diff
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// Off, however it is written (or not written), the render is the one with no key: no
// instruction or config names owner:topic, issue-owner-topic or skip_for_owner_topics, and the
// PO escalates every topic (step 5).
func TestOwnerTopicsOffRendersAsWithoutTheKey(t *testing.T) {
	noKey := otOK(t, str(otPolicy(t, "asis")))
	for f, text := range otFiles(t, noKey) {
		for _, w := range []string{"owner:topic", "issue-owner-topic", "skip_for_owner_topics"} {
			if strings.Contains(text, w) {
				t.Errorf("no key: %s holds %s", f, w)
			}
		}
	}
	if !strings.Contains(collapse(read(t, noKey, "bots", "po", "SOUL.md")), collapse(otStep5)) {
		t.Errorf("no key: the PO's step 5 is gone")
	}
	for name, policy := range map[string]*string{
		"false":                     str(otPolicy(t, "key", "false")),
		"null":                      str(otPolicy(t, "key", "null")),
		"off (YAML 1.1 false)":      str(otPolicy(t, "key", "off")),
		"no policy.yaml (template)": nil,
		"empty policy.yaml":         str(otPolicy(t, "empty")),
		"no always section":         str(otPolicy(t, "noalways")),
		"no product-go-no-go rule":  str(otPolicy(t, "norule")),
		`always: "none"`:            str(otPolicy(t, "alwaysstr")),
		"an extra string item":      str(otPolicy(t, "extrastr")),
	} {
		if d := otDiffer(t, noKey, otOK(t, policy)); len(d) != 0 {
			t.Errorf("%s: differs from the render with no key in %v", name, d)
		}
	}
}

// On, only the PO's SOUL and labels.yaml change: the PO gets issue-owner-topic and keeps step 5
// for every other topic; labels.yaml gains exactly the owner:topic line. The gatekeeper (its
// relay precheck) and automations.yaml are those of the render with no key. No instruction
// adds or removes owner:topic: only the owner does, by hand.
func TestOwnerTopicsOnChangesOnlyThePoAndTheLabels(t *testing.T) {
	off := otOK(t, str(otPolicy(t, "asis")))
	on := otOK(t, str(otPolicy(t, "key", "true")))
	if d := otDiffer(t, off, on); strings.Join(d, " ") != "bots/po/SOUL.md labels.yaml" {
		t.Errorf("on changes %v, want the PO's SOUL and labels.yaml only", d)
	}
	po := read(t, on, "bots", "po", "SOUL.md")
	if !strings.Contains(po, "issue-owner-topic") || !strings.Contains(collapse(po), collapse(otStep5)) {
		t.Errorf("on: the PO lacks issue-owner-topic or step 5")
	}
	var extra, rest []string
	for _, l := range strings.Split(read(t, on, "labels.yaml"), "\n") {
		if strings.Contains(l, `name: "owner:topic"`) {
			extra = append(extra, l)
		} else {
			rest = append(rest, l)
		}
	}
	if len(extra) != 1 || collapse(extra[0]) != "- "+otLabel || strings.Join(rest, "\n") != read(t, off, "labels.yaml") {
		t.Errorf("labels.yaml: %q, and the rest equal: %v", extra, strings.Join(rest, "\n") == read(t, off, "labels.yaml"))
	}
	for f, text := range otFiles(t, on) {
		if regexp.MustCompile(`(?i)(--add|--add-label|--label|--lock)[ =]+[^ ]*owner:topic|--remove owner:topic`).MatchString(text) {
			t.Errorf("%s adds, removes or locks owner:topic", f)
		}
		if strings.HasPrefix(f, "bots/") && f != "bots/po/SOUL.md" && strings.Contains(text, "owner:topic") {
			t.Errorf("%s names owner:topic", f)
		}
		if strings.Contains(text, "{{") {
			t.Errorf("%s holds {{", f)
		}
	}
	// The same as on: yes (YAML 1.1 true), and two product-go-no-go rules both true.
	for name, policy := range map[string]string{"yes": otPolicy(t, "key", "yes"), "two true": otPolicy(t, "two", "true", "true")} {
		if d := otDiffer(t, on, otOK(t, &policy)); len(d) != 0 {
			t.Errorf("%s: differs from on in %v", name, d)
		}
	}
}

// A value that is not a boolean, the key on another rule, or two product-go-no-go rules that
// disagree: refused with a render: line that names policy.yaml and the key; an empty --out
// stays empty, a home rendered earlier is left as it was.
func TestOwnerTopicsBadValuesWriteNothing(t *testing.T) {
	earlier := otOK(t, str(otPolicy(t, "asis")))
	mark := filepath.Join(earlier, "bots", "po", "SOUL.md")
	if err := os.WriteFile(mark, []byte(read(t, mark)+"\n<!-- mark -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := read(t, mark)
	for name, policy := range map[string]string{
		`"true" (a string)`: otPolicy(t, "key", `"true"`),
		"1":                 otPolicy(t, "key", "1"),
		"[true]":            otPolicy(t, "key", "[true]"),
		"maybe":             otPolicy(t, "key", "maybe"),
		"on release":        otPolicy(t, "keyrelease", "true"),
		"true and false":    otPolicy(t, "two", "true", "false"),
		"true and null":     otPolicy(t, "two", "true", "null"),
	} {
		empty := t.TempDir()
		err := otRender(t, &policy, empty)
		if err == nil || !strings.HasPrefix(err.Error(), "render: ") || !strings.Contains(err.Error(), "policy.yaml") || !strings.Contains(err.Error(), "skip_for_owner_topics") {
			t.Errorf("%s: %v", name, err)
		}
		if entries, _ := os.ReadDir(empty); len(entries) != 0 {
			t.Errorf("%s: wrote into an empty --out", name)
		}
		if err := otRender(t, &policy, earlier); err == nil || read(t, mark) != before {
			t.Errorf("%s: changed a home rendered earlier", name)
		}
	}
}

// On, the PO skips the Go only on the forge's own word, after the brief: issue-owner-topic runs
// after steps 1 to 4 and before the one-command handover to spec, only an exact `yes` with S or
// M, a Go, no question and no other rule skips it, and every other case goes on with step 5
// (#54 AC9-AC12).
func TestOwnerTopicsSkipTheGoOnlyOnTheForgesWord(t *testing.T) {
	po := collapse(read(t, otOK(t, str(otPolicy(t, "key", "true"))), "bots", "po", "SOUL.md"))
	f := "python3 /home/orca/.squad/forge.py "
	check := "`" + f + "issue-owner-topic -R your-org/your-repo <n>`"
	hand := "`" + f + "issue-labels -R your-org/your-repo <n> --remove factory:intake,factory:in-progress --add factory:ready-for-spec`"
	blocked := "`" + f + "issue-labels -R your-org/your-repo <n> --remove factory:intake,factory:in-progress,factory:blocked --add factory:ready-for-spec`"
	after, c, h := strings.Index(po, "After posting the brief (steps 1 to 4, unchanged), and only then"), strings.Index(po, check), strings.Index(po, hand)
	if after < 0 || c < after || h < c || !strings.Contains(po, blocked) {
		t.Errorf("the check, then the handover, after the brief: %d %d %d", after, c, h)
	}
	for _, w := range []string{"exited 0 and printed exactly `yes` (one line, nothing else)", "**Size** is S or M", "your recommendation is Go",
		"no question for Alex", "and no other rule applies", "with no \"Needs a human\" comment, no `factory:needs-human` and no \"Needs you\" in Orca",
		"In every other case (the command printed `no`, failed, or printed anything else; size L; a No-go; any question; any other rule), go on with step 5 as today",
		"Never add, remove or ask anyone to add `owner:topic`"} {
		if !strings.Contains(po, w) {
			t.Errorf("the PO lacks %q", w)
		}
	}
}
