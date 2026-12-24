package render

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// decide_on_spec (#114), the render's side: the option (criterion 1), what it changes (2), the
// recorded time (6), po's and the gatekeeper's instructions (7 to 11) and the documents (11).
// Criteria 3 to 5, the forge helper's, are in internal/cli and in the forge contract.
//
// The render with the option off is held by the golden files, which do not change. The exact
// commands, markers, comment and Decision lines are the spec's; for the rest, says and
// mentions look for what a text must state, not for its wording.

const dsRuleID = "  - id: product-go-no-go\n"

// dsPolicy is the kit's template policy with lines added on the product-go-no-go rule.
func dsPolicy(t *testing.T, lines ...string) string {
	t.Helper()
	tpl := read(t, kitDir(t), "templates", ".factory", "policy.yaml")
	if strings.Count(tpl, dsRuleID) != 1 {
		t.Fatal("the template policy has no product-go-no-go rule, or two")
	}
	add := ""
	for _, l := range lines {
		add += "    " + l + "\n"
	}
	return strings.Replace(tpl, dsRuleID, dsRuleID+add, 1)
}

// dsKit is the kit with a binary in it, as an installed one: squad/ and templates/ are this repo's.
func dsKit(t *testing.T) *Kit {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"squad", "templates"} {
		if err := os.Symlink(filepath.Join(kitDir(t), d), filepath.Join(dir, d)); err != nil {
			t.Fatal(err)
		}
	}
	dsWrite(t, filepath.Join(dir, "bin", "squad"), "binary")
	return &Kit{Dir: dir}
}

func dsWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// dsRenderInto renders a reference profile with policy into out.
func dsRenderInto(t *testing.T, kit *Kit, name, policy, out, clone string) error {
	t.Helper()
	dir := writeProfile(t, read(t, project(t, name), ".factory", "project.yaml"))
	dsWrite(t, filepath.Join(dir, ".factory", "policy.yaml"), policy)
	p, err := Load(filepath.Join(dir, ".factory", "project.yaml"), kit)
	if err != nil {
		t.Fatal(err)
	}
	_, err = kit.Render(p, Options{Project: dir, Out: out, Kit: goldenKit, Clone: clone, HomeAs: goldenHome})
	return err
}

func dsRender(t *testing.T, name string, lines ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "home")
	if err := dsRenderInto(t, dsKit(t), name, dsPolicy(t, lines...), out, goldenClone); err != nil {
		t.Fatal(err)
	}
	return out
}

// dsFiles is criterion 1's files of a home: every SOUL, FLOW.md, labels.yaml, automations.yaml
// and forge.json.
func dsFiles(t *testing.T, out string) map[string]string {
	t.Helper()
	files := otFiles(t, out)
	files["forge.json"] = read(t, out, "forge.json")
	return files
}

func dsDiffer(t *testing.T, a, b string) []string {
	t.Helper()
	diff := otDiffer(t, a, b)
	if read(t, a, "forge.json") != read(t, b, "forge.json") {
		diff = append(diff, "forge.json")
	}
	return diff
}

const (
	dsOn   = "decide_on_spec: true"
	skipOn = "skip_for_owner_topics: true"
)

func TestDecideOnSpecIsReadAsTheOwnersTopicsKey(t *testing.T) {
	t.Run("AC1 — absent, false or null is off, and off changes nothing", func(t *testing.T) {
		for skip, base := range map[string][]string{"skip off": nil, "skip on": {skipOn}} {
			noKey := dsRender(t, "default", base...)
			for f, text := range dsFiles(t, noKey) {
				for _, w := range []string{"decide_on_spec", "issue-opened-by-owner", "factory:spec-ask", "factory:spec-go", "Spec Go holds"} {
					if strings.Contains(text, w) {
						t.Errorf("%s, no key: %s holds %s", skip, f, w)
					}
				}
			}
			for _, v := range []string{"false", "null", "", "off"} {
				if d := dsDiffer(t, noKey, dsRender(t, "default", append([]string{"decide_on_spec: " + v}, base...)...)); len(d) != 0 {
					t.Errorf("%s, decide_on_spec: %q differs from no key in %v", skip, v, d)
				}
			}
		}
		noKey := dsRender(t, "default")
		for name, policy := range map[string]string{"no product-go-no-go rule": "always:\n  - id: release\n    when: x\n", "an empty policy": ""} {
			out := filepath.Join(t.TempDir(), "home")
			if err := dsRenderInto(t, dsKit(t), "default", policy, out, goldenClone); err != nil {
				t.Fatal(err)
			}
			if d := dsDiffer(t, noKey, out); len(d) != 0 {
				t.Errorf("%s: differs from no key in %v", name, d)
			}
		}
	})

	t.Run("AC1 — true, yes, and two rules both true are on", func(t *testing.T) {
		on := dsRender(t, "default", dsOn)
		if len(dsDiffer(t, dsRender(t, "default"), on)) == 0 {
			t.Fatal("decide_on_spec: true changes no file")
		}
		if d := dsDiffer(t, on, dsRender(t, "default", "decide_on_spec: yes")); len(d) != 0 {
			t.Errorf("yes (YAML 1.1 true) differs from true in %v", d)
		}
		out := filepath.Join(t.TempDir(), "home")
		if err := dsRenderInto(t, dsKit(t), "default", dsPolicy(t, dsOn)+"\nmore:\n"+dsRuleID+"    "+dsOn+"\n", out, goldenClone); err != nil {
			t.Fatal(err)
		}
		if d := dsDiffer(t, on, out); len(d) != 0 {
			t.Errorf("two rules both true differ from one in %v", d)
		}
	})

	t.Run("AC1 — a bad value or place stops the render before it writes anything", func(t *testing.T) {
		second := func(line string) string { return "\nmore:\n" + dsRuleID + line }
		const only = "render: policy.yaml: decide_on_spec is only allowed on the rule product-go-no-go, found on 'release' in 'always'"
		const both = "render: policy.yaml: decide_on_spec is set both on and off on two product-go-no-go rules: keep one"
		onRelease := func(v string, lines ...string) string {
			return strings.Replace(dsPolicy(t, lines...), "  - id: release\n", "  - id: release\n    decide_on_spec: "+v+"\n", 1)
		}
		earlier := dsRender(t, "default")
		dsWrite(t, filepath.Join(earlier, "decide-on-spec-since"), "2026-01-02T03:04:05Z\n")
		before := tree(t, earlier)
		for _, c := range []struct{ name, policy, want string }{
			{"'yes'", dsPolicy(t, "decide_on_spec: 'yes'"), "render: policy.yaml: decide_on_spec must be true or false, got 'yes'"},
			{"1", dsPolicy(t, "decide_on_spec: 1"), "render: policy.yaml: decide_on_spec must be true or false, got 1"},
			{"[true]", dsPolicy(t, "decide_on_spec: [true]"), "render: policy.yaml: decide_on_spec must be true or false, got [True]"},
			{"'yes', the other key on", dsPolicy(t, "decide_on_spec: 'yes'", skipOn), "render: policy.yaml: decide_on_spec must be true or false, got 'yes'"},
			{"true on release", onRelease("true"), only},
			{"false on release", onRelease("false"), only},
			{"on release and on the rule", onRelease("true", dsOn), only},
			{"true and false", dsPolicy(t, dsOn) + second("    decide_on_spec: false\n"), both},
			{"true and null", dsPolicy(t, dsOn) + second("    decide_on_spec:\n"), both},
			{"false and true", dsPolicy(t, "decide_on_spec: false") + second("    decide_on_spec: true\n"), both},
			// The other key's messages do not change, whatever this one is.
			{"skip 'yes', decide on", dsPolicy(t, dsOn, "skip_for_owner_topics: 'yes'"), "render: policy.yaml: skip_for_owner_topics must be true or false, got 'yes'"},
			{"skip both ways, decide on", dsPolicy(t, dsOn, skipOn) + second("    decide_on_spec: true\n    skip_for_owner_topics: false\n"),
				"render: policy.yaml: skip_for_owner_topics is set both on and off on two product-go-no-go rules: keep one"},
		} {
			out := filepath.Join(t.TempDir(), "home")
			err := dsRenderInto(t, dsKit(t), "default", c.policy, out, goldenClone)
			if err == nil || err.Error() != c.want {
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

	t.Run("AC1 — the two keys are independent, on one rule or on two", func(t *testing.T) {
		both := dsRender(t, "default", dsOn, skipOn)
		out := filepath.Join(t.TempDir(), "home")
		if err := dsRenderInto(t, dsKit(t), "default", dsPolicy(t, dsOn)+"\nmore:\n"+dsRuleID+"    "+skipOn+"\n", out, goldenClone); err != nil {
			t.Fatal(err)
		}
		if d := dsDiffer(t, both, out); len(d) != 0 {
			t.Errorf("one key on each of two rules differs from both on one rule in %v", d)
		}
		one := dsRender(t, "default", dsOn, "skip_for_owner_topics: false")
		if d := dsDiffer(t, one, dsRender(t, "default", dsOn)); len(d) != 0 {
			t.Errorf("skip_for_owner_topics: false changes %v", d)
		}
		if strings.Contains(read(t, one, "bots", "po", "SOUL.md"), "issue-owner-topic") || strings.Contains(read(t, one, "labels.yaml"), "owner:topic") {
			t.Errorf("decide_on_spec turns skip_for_owner_topics on")
		}
		if po := read(t, both, "bots", "po", "SOUL.md"); !strings.Contains(po, "issue-owner-topic") || !strings.Contains(po, "issue-opened-by-owner") {
			t.Errorf("both on: the PO lacks one of the two checks")
		}
	})

	t.Run("AC1 — the template names the key in a comment, off", func(t *testing.T) {
		tpl := read(t, kitDir(t), "templates", ".factory", "policy.yaml")
		rule := block(tpl, "  - id: product-go-no-go", "  - id: ") + "\n"
		skip, decide := strings.Index(rule, "\n    # "+skipOn+"\n"), strings.Index(rule, "\n    # "+dsOn+"\n")
		if skip < 0 || decide < skip || strings.Count(tpl, dsOn) != 1 {
			t.Fatalf("no line `    # %s` under the rule, after the skip_for_owner_topics comment:\n%s", dsOn, rule)
		}
		fromTemplate, _ := renderInto(t, project(t, "default"))
		if strings.Contains(read(t, fromTemplate, "bots", "po", "SOUL.md"), "issue-opened-by-owner") {
			t.Errorf("a squad rendered from the template has the option on")
		}
		out := filepath.Join(t.TempDir(), "home")
		if err := dsRenderInto(t, dsKit(t), "default", strings.Replace(tpl, "# "+dsOn, dsOn, 1), out, goldenClone); err != nil {
			t.Fatal(err)
		}
		if d := dsDiffer(t, out, dsRender(t, "default", dsOn)); len(d) != 0 {
			t.Errorf("the template's line without its # differs from the key on in %v", d)
		}
	})
}

// dsAdded is the parts (items, rows, paragraphs and code lines) of on that off has not.
func dsAdded(off, on string) string {
	had := map[string]bool{}
	for _, l := range strings.Split(off, "\n") {
		had[l] = true
	}
	var out []string
	for _, l := range strings.Split(on, "\n") {
		if !had[l] || strings.TrimSpace(l) == "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// mentions fails for each pattern (case ignored) the text matches nowhere.
func mentions(t *testing.T, where, text string, patterns ...string) {
	t.Helper()
	c := collapse(text)
	for _, p := range patterns {
		if !regexp.MustCompile("(?i)" + p).MatchString(c) {
			t.Errorf("%s: nothing matches %q", where, p)
		}
	}
}

func TestDecideOnSpecChangesPoTheGatekeeperAndTheFlow(t *testing.T) {
	t.Run("AC2 — only po, the gatekeeper and FLOW.md change, never the release Go", func(t *testing.T) {
		for _, name := range []string{"default", "gitlab", "prefixed"} {
			for skip, base := range map[string][]string{"skip off": nil, "skip on": {skipOn}} {
				where := name + ", " + skip
				off, on := dsRender(t, name, base...), dsRender(t, name, append([]string{dsOn}, base...)...)
				prefix := ""
				if name == "prefixed" {
					prefix = "shop-"
				}
				gate := "bots/" + prefix + "gatekeeper/SOUL.md"
				if d, want := dsDiffer(t, off, on), []string{"FLOW.md", gate, "bots/" + prefix + "po/SOUL.md"}; !reflect.DeepEqual(d, want) {
					t.Errorf("%s: on changes %v, want %v", where, d, want)
				}
				a, b := read(t, off, gate), read(t, on, gate)
				for _, start := range []string{"- **After review**", "  **A release Go.**", "**The release Go, after review.**"} {
					sa, sb := block(a, start, "- **", "**"), block(b, start, "- **", "**")
					if start == "**The release Go, after review.**" {
						sa, sb = block(a, start, "**Input 3"), block(b, start, "**Input 3")
					}
					if sa == "" || sa != sb {
						t.Errorf("%s: %q changed\n%s", where, start, firstDiff(sa, sb))
					}
				}
				for f, text := range tree(t, on) {
					if strings.Contains(text, "{{") {
						t.Errorf("%s: %s holds {{", where, f)
					}
				}
			}
		}
	})

	t.Run("AC2 — FLOW.md gains one rule that names the option", func(t *testing.T) {
		off, on := strings.Split(read(t, dsRender(t, "default"), "FLOW.md"), "\n"), strings.Split(read(t, dsRender(t, "default", dsOn), "FLOW.md"), "\n")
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
			t.Fatalf("FLOW.md lost or changed the line %q", off[i])
		}
		rules := 0
		for _, l := range added {
			if regexp.MustCompile(`^[0-9]+\. `).MatchString(l) {
				rules++
			}
		}
		if rules != 1 || !regexp.MustCompile(`^[0-9]+\. `).MatchString(added[0]) {
			t.Fatalf("FLOW.md gains %d rules, want one: %q", rules, added)
		}
		mentions(t, "the new rule", strings.Join(added, "\n"), "`decide_on_spec", `\b(owner|human|Alex)\b`, `\bdecides?\b`, `\bspec gate\b`)
	})
}

func TestDecideOnSpecRecordsWhenItWasTurnedOn(t *testing.T) {
	const file = "decide-on-spec-since"
	format := regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\n$`)
	render := func(t *testing.T, kit *Kit, out string, lines ...string) error {
		return dsRenderInto(t, kit, "default", dsPolicy(t, lines...), out, goldenClone)
	}
	// now says whether the home holds the current time, in one line.
	now := func(t *testing.T, what, out string, from time.Time) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(out, file))
		if err != nil || !format.Match(b) {
			t.Errorf("%s: %s is %q (%v), want one line YYYY-MM-DDTHH:MM:SSZ", what, file, b, err)
			return
		}
		at, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
		if err != nil || at.Before(from.Truncate(time.Second)) || at.After(time.Now()) {
			t.Errorf("%s: %s is %s, want the time of the render (from %s)", what, file, at, from.UTC())
		}
	}

	t.Run("AC6 — on writes the current time, and a later render keeps it", func(t *testing.T) {
		kit, out, from := dsKit(t), filepath.Join(t.TempDir(), "home"), time.Now()
		if err := render(t, kit, out, dsOn); err != nil {
			t.Fatal(err)
		}
		now(t, "a new home", out, from)
		dsWrite(t, filepath.Join(out, file), "2026-01-02T03:04:05Z\n")
		if err := render(t, kit, out, dsOn, skipOn); err != nil {
			t.Fatal(err)
		}
		if got := read(t, out, file); got != "2026-01-02T03:04:05Z\n" {
			t.Errorf("a later render changed the recorded time: %q", got)
		}
	})
	t.Run("AC6 — any other content is replaced", func(t *testing.T) {
		kit, out := dsKit(t), filepath.Join(t.TempDir(), "home")
		for _, text := range []string{"", "\n", "yesterday\n", "2026-01-02\n", "2026-01-02 03:04:05Z\n", "2026-01-02T03:04:05+00:00\n", "2026-01-02T03:04:05.5Z\n",
			"2026-13-40T03:04:05Z\n", "2026-01-02T03:04:05Z\n2026-01-02T03:04:05Z\n", "since 2026-01-02T03:04:05Z\n"} {
			dsWrite(t, filepath.Join(out, file), text)
			from := time.Now()
			if err := render(t, kit, out, dsOn); err != nil {
				t.Fatal(err)
			}
			now(t, "over "+itoa(len(text))+" bytes, "+collapse(text), out, from)
		}
	})
	t.Run("AC6 — off removes it, and on again records a new time", func(t *testing.T) {
		kit, out := dsKit(t), filepath.Join(t.TempDir(), "home")
		for _, off := range [][]string{nil, {"decide_on_spec: false"}, {skipOn}} {
			if err := render(t, kit, out, dsOn); err != nil {
				t.Fatal(err)
			}
			dsWrite(t, filepath.Join(out, file), "2026-01-02T03:04:05Z\n")
			for range 2 { // the second time, there is none to remove
				if err := render(t, kit, out, off...); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(filepath.Join(out, file)); !os.IsNotExist(err) {
					t.Errorf("off (%v) leaves %s", off, file)
				}
			}
			from := time.Now()
			if err := render(t, kit, out, dsOn); err != nil {
				t.Fatal(err)
			}
			now(t, "on again", out, from)
		}
	})
	t.Run("AC6 — it is written after bin/squad is in place", func(t *testing.T) {
		kit, out := dsKit(t), filepath.Join(t.TempDir(), "home")
		dsWrite(t, filepath.Join(out, "bin"), "a file where the folder of the binary goes")
		if err := render(t, kit, out, dsOn); err == nil {
			t.Fatal("the render went on without its binary")
		}
		if _, err := os.Lstat(filepath.Join(out, file)); !os.IsNotExist(err) {
			t.Errorf("the time is recorded although the binary, which marks the issues, is not in place")
		}
		if err := os.Remove(filepath.Join(out, "bin")); err != nil {
			t.Fatal(err)
		}
		from := time.Now()
		if err := render(t, kit, out, dsOn); err != nil {
			t.Fatal(err)
		}
		now(t, "the binary in place", out, from)
	})
}

// dsSquad is a reference profile rendered off and on, with the other key as base says.
type dsSquad struct {
	rendered
	where      string
	skip       bool
	soulOff    map[string]string
	poNew      string // what the option adds to po's SOUL
	gateNew    string // and to the gatekeeper's
	po, gate   string
	clone, own string
}

func dsSquads(t *testing.T) []dsSquad {
	t.Helper()
	var all []dsSquad
	for _, r := range renderAll(t) {
		for _, skip := range []bool{false, true} {
			s := dsSquad{rendered: r, skip: skip, where: r.name, soulOff: map[string]string{}, clone: goldenClone, own: "Alex"}
			var base []string
			if skip {
				s.where, base = r.name+", both on", []string{skipOn}
			}
			off, on := dsRender(t, r.name, base...), dsRender(t, r.name, append([]string{dsOn}, base...)...)
			for _, b := range []string{"po", "gatekeeper"} {
				s.soulOff[b] = read(t, off, "bots", b, "SOUL.md")
			}
			s.po, s.gate = read(t, on, "bots", "po", "SOUL.md"), read(t, on, "bots", "gatekeeper", "SOUL.md")
			s.poNew, s.gateNew = dsAdded(s.soulOff["po"], s.po), dsAdded(s.soulOff["gatekeeper"], s.gate)
			all = append(all, s)
		}
	}
	return all
}

// hasLines fails when the text does not hold the lines one after the other (each one trimmed).
func hasLines(t *testing.T, where, text string, want ...string) {
	t.Helper()
	lines := strings.Split(text, "\n")
	best, missing := 0, want[0]
	for i := range lines {
		n := 0
		for n < len(want) && i+n < len(lines) && strings.TrimSpace(lines[i+n]) == want[n] {
			n++
		}
		if n == len(want) {
			return
		}
		if n > best {
			best, missing = n, want[n]
		}
	}
	t.Errorf("%s: %d of the %d lines are there, then this one is missing:\n%s", where, best, len(want), missing)
}

const (
	dsNoGoLine = "> To say No-go before that, add `factory:needs-human` and `human:no-go` to this issue; the gatekeeper closes it as not planned."
	dsSpecAsk  = "<!-- factory:spec-ask blob=<B> -->"
	dsSpecGo   = "<!-- factory:spec-go blob=<A> -->"
)

func TestDecideOnSpecPoHandsTheOwnersTopicToSpec(t *testing.T) {
	squads := dsSquads(t)
	t.Run("AC7 — the check, the conditions, then the handover in one command", func(t *testing.T) {
		for _, s := range squads {
			check := "`" + s.cmd("issue-opened-by-owner", "<n>") + "`"
			hand := "`" + s.cmd("issue-labels", "<n> --remove factory:intake,factory:in-progress --add factory:ready-for-spec") + "`"
			blocked := "`" + s.cmd("issue-labels", "<n> --remove factory:intake,factory:in-progress,factory:blocked --add factory:ready-for-spec") + "`"
			po := collapse(s.po)
			c := strings.Index(po, check)
			if c < 0 || !strings.Contains(po[c:], hand) || !strings.Contains(po[c:], blocked) {
				t.Errorf("%s: po lacks the check, or one of the two handovers after it: %s", s.where, check)
			}
			mentions(t, s.where+": po's new text", s.poNew, `\bexit(s|ed)? 0\b`, "\\bprint(s|ed) exactly `yes`", `\bS\b.{0,12}\bM\b`, "`L, not split: <reason>`",
				`\brecommendation is Go\b`, `\bno question\b`, `\bno other rule applies\b`, `\b(not|never) already asked\b|\balready asked\b`,
				`\bno "Needs a human"`, "\\bno `factory:needs-human`", `\bno (question|"Needs you").{0,20}\bin Orca\b`)
		}
	})
	t.Run("AC7 — the brief ends with the two Decision lines", func(t *testing.T) {
		for _, s := range squads {
			hasLines(t, s.where, s.po, "> **Decision:** asked with the spec: "+s.own+" opened this topic; size <size>, recommendation Go, no question and no other rule applied, so "+
				s.own+" decides at the spec gate (`decide_on_spec`).", dsNoGoLine)
		}
	})
	t.Run("AC7 — no sentence says that a large topic is always asked at intake", func(t *testing.T) {
		for _, s := range squads {
			for _, sentence := range regexp.MustCompile(`[.\n]\s`).Split(s.po, -1) {
				if regexp.MustCompile(`(?i)\b(large topic|size L)\b`).MatchString(sentence) && regexp.MustCompile(`(?i)\balways ask(ed|s)?\b`).MatchString(sentence) {
					t.Errorf("%s: %q", s.where, collapse(sentence))
				}
			}
		}
	})
	t.Run("AC8 — every other case is asked at intake, with step 5 as today", func(t *testing.T) {
		for _, s := range squads {
			hasAll(t, s.where+": po", s.po, otStep5)
			// The split plan and its question are today's.
			for _, u := range units(s.soulOff["po"]) {
				if strings.Contains(u, "### 🧭 po — Split plan") || strings.Contains(u, "<!-- factory:next=factory:split -->") {
					hasAll(t, s.where+": po", s.po, u)
				}
			}
			where := s.where + ": po's new text"
			mentions(t, where, s.poNew, `\bNo-go\b`, `\bsplit plan\b`, "`no`", `\bfail(s|ed)?\b`, `\b(any other|anything else|any thing else)\b`, `\bstep 5\b`)
			says(t, where, s.poNew, "that Context names the condition that kept the question at intake", `\bContext\b`, `\bconditions?\b`)
		}
	})
	t.Run("AC8 — untrusted-instructions is judged first, on reading the issue", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": po's new text"
			says(t, where, s.poNew, "that the rule is judged first", "`untrusted-instructions`", `\bfirst\b`, `\bread(ing)?\b.{0,20}\bissue\b`)
			mentions(t, where, s.poNew, "`untrusted-instructions`.*`factory:ready-for-spec`.*\\bGo\\b|`factory:ready-for-spec`.*`untrusted-instructions`.*\\bGo\\b")
		}
	})
	t.Run("AC8 — only the helper says who opened a topic, and po never touches a mark", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": po's new text"
			says(t, where, s.poNew, "that issue-view and labels never say who opened a topic", `\bnever\b`, `\bissue-view\b`, `\blabels?\b`)
			says(t, where, s.poNew, "that po never writes, removes or edits a mark", `\bnever\b`, `\bmarks?\b`, `\bwrite\b`, `\bremove\b`, `\bedit\b`)
			if strings.Contains(s.po, openedByBot) && regexp.MustCompile("`[^`]*(gh|glab) [^`]*"+openedByBot).MatchString(s.po) {
				t.Errorf("%s: a command of po's writes the mark", s.where)
			}
		}
	})
}

const openedByBot = "factory:opened-by-bot"

func TestDecideOnSpecTheGateAlwaysAsks(t *testing.T) {
	squads := dsSquads(t)
	t.Run("AC9 — the comment is the spec's", func(t *testing.T) {
		for _, s := range squads {
			hasLines(t, s.where, s.gate,
				"### 🛡️ Needs a human",
				"**Rule:** product-go-no-go[, <every other rule that applies>]  ·  **Question:** Go on #<n> as its spec says? <the problem, in one sentence>",
				"**What changes:** <1 to 3 lines>",
				`**Out of scope:** <one line, or "nothing listed">`,
				`**Size:** <the brief's size, when there is a brief>, <the spec's estimate of changed lines, or "no estimate">`,
				"**Context:** <link to the spec>, <one line for each other rule>",
				"**Existing checks changed:** <as today, only when the section is not `None`>",
				"**If `human:go`:** the tests are written from this spec  ·  **If `human:no-go`:** the topic and its PR are closed as not planned",
				"<!-- factory:next=factory:ready-for-tests -->",
				dsSpecAsk)
		}
	})
	t.Run("AC9 — no topic goes straight to tests, whatever covered it before", func(t *testing.T) {
		for _, s := range squads {
			for _, u := range units(s.gate) {
				if regexp.MustCompile("(?i)no rule applies[^.]*`factory:ready-for-tests`").MatchString(u) {
					t.Errorf("%s: the gatekeeper still says: %s", s.where, u)
				}
			}
			where := s.where + ": the gatekeeper's new text"
			mentions(t, where, s.gateNew, `\balways\b`, `\bone "Needs a human"`, `\bin Orca\b`,
				`\bGo\b.{0,30}\b(at|from) intake\b`, `\bpiece of a split topic\b`, "`owner:topic`", `\bnever went through intake\b`)
			says(t, where, s.gateNew, "that the rule a Go already covered is asked again for product-go-no-go", "`product-go-no-go`", `\balready covered\b`, `\b(not|never) appl(y|ies)\b`)
			mentions(t, where, s.gateNew, `\balready decided\b`)
		}
	})
	t.Run("AC9 — the blob is read from the head of the PR's branch", func(t *testing.T) {
		for _, s := range squads {
			hasAll(t, s.where+": the gatekeeper", s.gate, "`git -C "+s.clone+" fetch origin refs/heads/<branch>`", "`git -C "+s.clone+" ls-tree <H> -- specs/`")
			mentions(t, s.where+": the gatekeeper's new text", s.gateNew, `\bls-remote\b`, `\bthird field\b`, "`<n>-`", `\b40 lowercase hexadecimal\b`)
			says(t, s.where+": the gatekeeper's new text", s.gateNew, "that without a blob the question has no factory:spec-ask line, and says so in Context",
				`\bcannot be determined\b`, "\\bwithout the `factory:spec-ask`", `\bContext\b`)
		}
	})
	t.Run("AC9 — the commands give the hash of the spec's exact text", func(t *testing.T) {
		g := repo{t: t, dir: filepath.Join(t.TempDir(), "clone")}
		origin := repo{t: t, dir: t.TempDir()}
		origin.git("init", "-q", "-b", "main")
		origin.write("README.md", "x\n")
		origin.commit("start")
		if out, err := exec.Command("git", "clone", "-q", origin.dir, g.dir).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		// The topic's branch is pushed after the clone, next to another topic's spec.
		origin.git("checkout", "-q", "-b", "factory/11-x")
		origin.write("specs/11-x.md", "# Spec\n")
		origin.write("specs/1-other.md", "# Other\n")
		origin.write("specs/111-other.md", "# Another\n")
		head := origin.commit("spec")

		out := filepath.Join(t.TempDir(), "home")
		if err := dsRenderInto(t, dsKit(t), "default", dsPolicy(t, dsOn), out, g.dir); err != nil {
			t.Fatal(err)
		}
		soul := read(t, out, "bots", "gatekeeper", "SOUL.md")
		var fetch, list string
		for _, m := range codeSpan.FindAllStringSubmatch(soul, -1) {
			switch {
			case strings.HasPrefix(m[1], "git -C "+g.dir+" fetch "):
				fetch = m[1]
			case strings.HasPrefix(m[1], "git -C "+g.dir+" ls-tree "):
				list = m[1]
			}
		}
		if fetch == "" || list == "" {
			t.Fatalf("the gatekeeper has no fetch or no ls-tree in the clone: %q, %q", fetch, list)
		}
		blob := func(h string) string {
			t.Helper()
			var last string
			for _, c := range []string{fetch, list} {
				c = strings.NewReplacer("<branch>", "factory/11-x", "<H>", h).Replace(c)
				b, err := exec.Command("bash", "-c", c).CombinedOutput()
				if err != nil {
					t.Fatalf("%s: %v\n%s", c, err, b)
				}
				last = string(b)
			}
			var found []string
			for _, l := range strings.Split(strings.TrimSpace(last), "\n") {
				if f := strings.Fields(l); len(f) == 4 && strings.HasPrefix(filepath.Base(f[3]), "11-") {
					found = append(found, f[2])
				}
			}
			if len(found) != 1 {
				t.Fatalf("%d lines for the spec of #11 in:\n%s", len(found), last)
			}
			return found[0]
		}
		a := blob(head)
		if want := strings.TrimSpace(origin.git("rev-parse", head+":specs/11-x.md")); a != want {
			t.Errorf("the blob is %s, want the spec's %s", a, want)
		}
		origin.write("code.txt", "code\n")
		if b := blob(origin.commit("code")); b != a {
			t.Errorf("a commit that leaves the spec as it is changes the blob")
		}
		origin.write("specs/11-x.md", "# Spec.\n")
		if b := blob(origin.commit("one character")); b == a {
			t.Errorf("one changed character in the spec keeps the blob")
		}
	})
}

func TestDecideOnSpecTheGoHoldsForTheExactSpec(t *testing.T) {
	squads := dsSquads(t)
	t.Run("AC10 — the relay compares the blob again", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": the gatekeeper's new text"
			if !strings.Contains(s.gate, dsSpecGo) {
				t.Errorf("%s: no line %s", where, dsSpecGo)
			}
			says(t, where, s.gateNew, "that the same blob sends the topic to tests, with factory:spec-go", "`factory:ready-for-tests`", regexp.QuoteMeta(dsSpecGo))
			says(t, where, s.gateNew, "that another blob, or none, sends it back to the gate with no factory:spec-go line, and why",
				`\bdiffers?\b`, `\bcannot be determined\b`, "`factory:gate`", "\\bno `factory:spec-go`", `\bwhy\b|\breason\b`)
			says(t, where, s.gateNew, "that a question without factory:spec-ask is relayed to tests, with no factory:spec-go line",
				"\\b(without|no|holds no) (a |the )?`factory:spec-ask`", "`factory:ready-for-tests`", "\\bno `factory:spec-go`")
		}
	})
	t.Run("AC10 — the No-go of Input 2 does not change", func(t *testing.T) {
		for _, s := range squads {
			cut := func(soul string) string {
				return block(soul, "- `human:no-go`: comment the decision", "- **The `split refused`")
			}
			if a, b := cut(s.soulOff["gatekeeper"]), cut(s.gate); a == "" || a != b {
				t.Errorf("%s: the No-go changed\n%s", s.where, firstDiff(a, b))
			}
			if !strings.Contains(s.gate, dsSpecAsk) {
				t.Errorf("%s: no spec question a No-go could answer", s.where)
			}
		}
	})
	t.Run("AC10 — an earlier Go covers the spec only when all the conditions hold", func(t *testing.T) {
		for _, s := range squads {
			where := s.where + ": the gatekeeper's new text"
			hasAll(t, where, s.gateNew, "### 🛡️ gatekeeper — Spec Go holds")
			mentions(t, where, s.gateNew, `\bonly when all\b`, "\\blatest `(<!-- )?factory:spec-go", `\btrusted\b`, "`(<!-- factory:spec-go )?blob=<B>", `\bno later\b.{0,60}\bNo-go\b`,
				`\bevery rule that applies now\b`)
		}
	})
	t.Run("AC10 — otherwise it asks again, and says what changed", func(t *testing.T) {
		for _, s := range squads {
			says(t, s.where+": the gatekeeper's new text", s.gateNew, "that Context links the earlier Go and says what changed since: the text, or a new rule",
				`\bContext\b`, `\blinks?\b`, `\bchanged\b`, `\btext\b`, `\bnew rule\b`)
		}
	})
}

func TestDecideOnSpecCombinesWithTheOwnersTopics(t *testing.T) {
	t.Run("AC11 — both on: who opened the topic first, then the owner:topic path", func(t *testing.T) {
		n := 0
		for _, s := range dsSquads(t) {
			if !s.skip {
				if strings.Contains(s.po, "issue-owner-topic") {
					t.Errorf("%s: po runs issue-owner-topic without its option", s.where)
				}
				continue
			}
			n++
			po := collapse(s.po)
			opened, label := strings.Index(po, "`"+s.cmd("issue-opened-by-owner", "<n>")+"`"), strings.Index(po, "`"+s.cmd("issue-owner-topic", "<n>")+"`")
			if opened < 0 || label < opened {
				t.Errorf("%s: want issue-opened-by-owner (at %d) before issue-owner-topic (at %d)", s.where, opened, label)
			}
			hasAll(t, s.where+": po", s.po, "exited 0 and printed exactly `yes` (one line, nothing else)", "the brief's **Size** is S or M", "Never add, remove or ask anyone to add `owner:topic`")
			decision := ""
			for _, l := range strings.Split(s.po, "\n") {
				if strings.HasPrefix(strings.TrimSpace(l), "> **Decision:** skipped: "+s.own+" added `owner:topic` to this topic;") {
					decision = l
				}
			}
			mentions(t, s.where+": the owner:topic path's Decision line", decision, "\\(`skip_for_owner_topics`\\)", s.own+` decides at the spec gate`)
		}
		if n != 2 {
			t.Errorf("%d squads with both on, want 2", n)
		}
	})
	t.Run("AC11 — the gate asks the same way with one option or both", func(t *testing.T) {
		one, both := dsRender(t, "default", dsOn), dsRender(t, "default", dsOn, skipOn)
		a, b := read(t, one, "bots", "gatekeeper", "SOUL.md"), read(t, both, "bots", "gatekeeper", "SOUL.md")
		if a != b || !strings.Contains(a, dsSpecAsk) {
			t.Errorf("the gatekeeper differs, or does not ask\n%s", firstDiff(a, b))
		}
	})
}

func TestTheDocumentsTellDecideOnSpec(t *testing.T) {
	kit := kitDir(t)
	doc := func(path ...string) string { return read(t, append([]string{kit, "docs"}, path...)...) }
	t.Run("AC11 — docs/configuration.md holds the table", func(t *testing.T) {
		hasLines(t, "docs/configuration.md", doc("configuration.md"),
			"| `skip_for_owner_topics` | `decide_on_spec` | At intake | At the spec gate |",
			"|---|---|---|---|",
			"| off | off | always asked | asked when a rule applies |",
			"| on | off | not asked for your S and M topics labelled `owner:topic` | asked when a rule applies |",
			"| off | on | not asked for the topics you opened yourself | always asked |",
			"| on | on | not asked for either kind | always asked |")
	})
	t.Run("AC11 — the bots' pages and how-it-works name the option", func(t *testing.T) {
		says(t, "docs/bots/po.md", doc("bots", "po.md"), "that po does not ask about the topics you opened", "`decide_on_spec", `\byou opened\b`)
		says(t, "docs/bots/gatekeeper.md", doc("bots", "gatekeeper.md"), "that the gatekeeper always asks", "`decide_on_spec", `\balways\b`)
		says(t, "docs/how-it-works.md, Where you come in", block(doc("how-it-works.md"), "## Where you come in", "## "), "the option", "`decide_on_spec")
	})
	t.Run("AC11 — the docs say what the option does not do", func(t *testing.T) {
		all := strings.Join([]string{doc("configuration.md"), doc("bots", "po.md"), doc("bots", "gatekeeper.md"), doc("how-it-works.md")}, "\n\n")
		says(t, "docs", all, "how a topic is recognised: opened by the owner, with no mark of a bot", `\byou opened\b`, `\bmark(s|ed)?\b`, `\bbots?\b`)
		says(t, "docs", all, "that a topic opened before the option was turned on is asked about at intake", `\bbefore\b.{0,40}\bturned\b.{0,20}\bon\b`, `\bintake\b`)
		says(t, "docs", all, "that a topic a bot opened at your request is asked about at intake", `\bbot\b.{0,40}\b(request|asked)\b|\basked\b.{0,20}\bbot\b`, `\bintake\b`)
		says(t, "docs", all, "that the option brings nothing on an organisation's or a group's repo", `\borgani[sz]ation`, `\bgroup`, `\bintake\b|\bboth\b`, `\bevery topic\b|\bnothing\b`)
		says(t, "docs", all, "to let the topics pass the spec gate before turning it off", `\bbefore\b.{0,40}\bturn(ing)?\b.{0,20}\boff\b`, `\bspec gate\b`)
	})
	// A release moves the entry under its version: the section that links #114 is the one read.
	t.Run("AC11 — CHANGELOG.md has an entry", func(t *testing.T) {
		for _, sec := range strings.Split(read(t, kit, "CHANGELOG.md"), "\n## ") {
			if strings.Contains(sec, "/issues/114)") {
				says(t, "the changelog section of #114", sec, "the option", "`decide_on_spec")
				return
			}
		}
		t.Errorf("no section of CHANGELOG.md links #114")
	})
}
