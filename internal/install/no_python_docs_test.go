package install

import (
	"regexp"
	"strings"
	"testing"
)

// Criteria 5 and 7 of #103: what the install skill, the manual setup, the README and the changelog
// tell. The checks hold the facts and the commands the spec fixes, not one wording of them.

// section is the text of doc from the heading line that starts with head to the next heading of
// the same level.
func section(t *testing.T, name, doc, head string) string {
	t.Helper()
	i := strings.Index("\n"+doc, "\n"+head)
	if i < 0 {
		t.Fatalf("%s has no section %q", name, head)
	}
	rest := doc[i+len(head):]
	level := strings.Fields(head)[0]
	if j := strings.Index(rest, "\n"+level+" "); j >= 0 {
		rest = rest[:j]
	}
	return head + rest
}

// sentences is text cut after each full stop that ends a sentence, and at each paragraph, bullet,
// heading, table row and end of a code block; each on one line.
func sentences(text string) []string {
	text = regexp.MustCompile("(?m)^[ \t]*```.*$").ReplaceAllString(text, "\x00")
	text = regexp.MustCompile(`\n[ \t]*\n|(?m)^[ \t]*[-*] |^#+ |^\|`).ReplaceAllString(text, "\x00")
	var out []string
	for _, part := range strings.Split(text, "\x00") {
		part = strings.Join(strings.Fields(part), " ")
		part = regexp.MustCompile("([.!?][*)`]*) ").ReplaceAllString(part, "$1\x00")
		for _, s := range strings.Split(part, "\x00") {
			if s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// says tells whether one sentence of text, or two in a row, match every pattern (case ignored).
func says(text string, patterns ...string) bool {
	s := sentences(text)
	for i := range s {
		two := s[i]
		if i+1 < len(s) {
			two += " " + s[i+1]
		}
		all := true
		for _, p := range patterns {
			all = all && regexp.MustCompile("(?i)"+p).MatchString(two)
		}
		if all {
			return true
		}
	}
	return false
}

// skipsTheBinary is the sentences of text that tell the reader to skip the binary: they say to
// skip something, and they or the sentence before name the binary.
func skipsTheBinary(text string) []string {
	var bad []string
	before := ""
	for _, s := range sentences(text) {
		if regexp.MustCompile(`(?i)\bskip`).MatchString(s) && !regexp.MustCompile(`(?i)\b(never|not|cannot|don't|can't)\b[^,;:]*\bskip`).MatchString(s) &&
			regexp.MustCompile(`(?i)binar`).MatchString(before+" "+s) {
			bad = append(bad, s)
		}
		before = s
	}
	return bad
}

// Facts of criterion 5, as patterns.
const (
	exactMatch = "git describe --tags --exact-match HEAD"
	wayOut     = `git checkout "$(git describe --tags --abbrev=0)"`
	stops      = `\bstop(s|ped)?\b`
	noTag      = "\\bno `?v\\d*X|prints? (no|none|nothing|anything else|something else)|(does not|doesn't) print|\\bfails\\b|not (on |at )?(a|the) release|no (release )?tag|untagged|off a release|otherwise|\\bif not\\b"
	whyRelease = `\bonly\b.*\breleases?\b.*\b(has|have|ships?|carr(y|ies)|comes?|brings?|publish(es)?|provides?|gets?|with)\b.*\bbinar|\bbinar.*\bonly\b.*\brelease|\brelease\b.*\b(no|without a|has none)\b.*\bbinar|\b(no|without a)\b[^.]*\bbinar.*\brelease\b`
	startAgain = `\b(start|run|begin|do|take|repeat|resume|go)\b.*\b(again|over|step 6|6\.1|from the (top|start|beginning))\b|\b(restart|redo|repeat)\b`
	nonZero    = `non-?zero|(other than|but|not|isn't) (exit )?.?0\b|\bfails?\b|\bfailure\b|exits? (code |with )?.?1\b|unless it exits.*0`
	beforeShip = `\bbefore\b.*(\bship|\bsen[dt]|\bcop(y|ied)|\b6\.1\b|git archive|\banything\b)|\b(ships?|sends?|cop(y|ies)) nothing\b|\bnothing (is|was|has been|gets) (shipped|sent|copied)|\b(do not|don't|never) (ship|send|copy)`
)

// offTag checks what text must say of a kit that is off a release tag. shipping is the position
// in text of the command that ships the kit (len(text) when it comes after text).
func offTag(t *testing.T, name, text string, shipping int) {
	t.Helper()
	at := strings.Index(text, exactMatch)
	if at < 0 {
		t.Fatalf("%s does not run %s", name, exactMatch)
	}
	if !says(text, stops, noTag) {
		t.Errorf("%s does not say that the install stops when %s prints no vX.Y.Z", name, exactMatch)
	}
	early := text[:shipping]
	if !(at < shipping && says(early, stops, noTag)) && !says(text, stops, beforeShip) {
		t.Errorf("%s does not say that this stop comes before anything is shipped", name)
	}
	if !says(text, whyRelease) {
		t.Errorf("%s does not say why: only a release has a binary for the server", name)
	}
	if !strings.Contains(text, wayOut) {
		t.Errorf("%s does not give the way out: %s", name, wayOut)
	} else if !says(text, regexp.QuoteMeta(wayOut), startAgain) {
		t.Errorf("%s does not say to start the step again after %s", name, wayOut)
	}
}

func TestTheBinaryComesBeforeTheRender(t *testing.T) {
	const skillPath, manualPath = ".claude/skills/install-squad/SKILL.md", "docs/manual-setup.md"
	skill := read(t, skillPath)
	step := section(t, skillPath, skill, "## 6. ")

	// The step's sh blocks, and the one that ships the kit, fetches the binary and renders.
	blocks := regexp.MustCompile("(?ms)^[ \t]*```sh\n(.*?)^[ \t]*```").FindAllStringSubmatchIndex(step, -1)
	comment := regexp.MustCompile(`(?m)^[ \t]*#.*$`)
	render := regexp.MustCompile(`\bsquad/render\.sh\b`)
	order := []*regexp.Regexp{
		regexp.MustCompile(`git archive\b[^\n]*\bHEAD\b[^\n]*\|`),
		regexp.MustCompile(`>[ \t]*~/agentic-squad/\.kit-version\b`),
		regexp.MustCompile(`~/agentic-squad/install/squad-binary\.sh\b`),
		render,
	}
	start := -1
	for _, b := range blocks {
		text, at, ok := comment.ReplaceAllString(step[b[2]:b[3]], ""), 0, true
		if first := render.FindStringIndex(text); first != nil {
			for _, re := range order {
				m := re.FindStringIndex(text[at:])
				if ok = ok && m != nil; !ok {
					break
				}
				if re == render && at+m[0] != first[0] {
					ok = false // an earlier render in the block
				}
				at += m[1]
			}
			if ok {
				start = b[0]
				break
			}
		}
	}

	t.Run("AC5 — the skill has no Python and never skips the binary", func(t *testing.T) {
		for i, l := range strings.Split(skill, "\n") {
			if strings.Contains(strings.ToLower(l), "python") {
				t.Errorf("%s:%d names Python: %s", skillPath, i+1, l)
			}
		}
		for _, s := range skipsTheBinary(skill) {
			t.Errorf("the skill tells the reader to skip the binary: %s", s)
		}
	})
	t.Run("AC5 — one block of the skill ships, fetches the binary, then renders", func(t *testing.T) {
		if start < 0 {
			t.Fatal("no sh block of step 6 holds, in this order, the git archive command that ships the kit, the command that writes ~/agentic-squad/.kit-version and runs ~/agentic-squad/install/squad-binary.sh, and the squad/render.sh command")
		}
		if m := regexp.MustCompile(`(?m)\brender\.sh[ \t]+\S*/.*$`).FindString(step[:start]); m != "" {
			t.Errorf("a render.sh command comes earlier in step 6: %s", m)
		}
		for _, b := range blocks {
			if b[0] < start && strings.Contains(comment.ReplaceAllString(step[b[2]:b[3]], ""), "render.sh") {
				t.Errorf("an earlier block of step 6 runs render.sh:\n%s", step[b[2]:b[3]])
			}
		}
	})
	t.Run("AC5 — the skill stops off a release tag before shipping", func(t *testing.T) {
		if start < 0 {
			t.Fatal("step 6 has no block that ships the kit, fetches the binary, then renders")
		}
		if i := strings.Index(step, exactMatch); i < 0 || i > start {
			t.Errorf("%s does not come before the block that ships the kit", exactMatch)
		}
		offTag(t, "step 6 of the skill, before its block,", step[:start], start)
	})
	t.Run("AC5 — the skill stops when squad-binary.sh fails", func(t *testing.T) {
		if !says(step, stops, `\bbinar|squad-binary`, nonZero) {
			t.Error("step 6 of the skill does not say to stop when squad-binary.sh exits non-zero")
		}
	})

	manual := read(t, manualPath)
	row := func(t *testing.T, id string) (string, int) {
		t.Helper()
		m := regexp.MustCompile(`(?m)^\|[ \t]*`+regexp.QuoteMeta(id)+`[ \t]*\|.*$`).FindAllStringIndex(manual, -1)
		if len(m) != 1 {
			t.Fatalf("%s has %d rows %s, expected one", manualPath, len(m), id)
		}
		return manual[m[0][0]:m[0][1]], m[0][0]
	}
	rows := func(t *testing.T) string {
		t.Helper()
		_, from := row(t, "6.1")
		last, to := row(t, "6.3")
		if from > to {
			t.Fatal("row 6.3 comes before row 6.1")
		}
		return manual[from : to+len(last)]
	}
	t.Run("AC5 — the manual's 6.1b fetches the binary between 6.1 and 6.3", func(t *testing.T) {
		b, at := row(t, "6.1b")
		if _, ship := row(t, "6.1"); at < ship {
			t.Error("row 6.1b comes before 6.1")
		}
		r, next := row(t, "6.3")
		if at > next {
			t.Error("row 6.1b comes after 6.3")
		}
		if !strings.Contains(b, "~/agentic-squad/.kit-version") || !strings.Contains(b, "~/agentic-squad/install/squad-binary.sh") || !strings.Contains(r, "squad/render.sh") {
			t.Error("row 6.1b no longer fetches the binary, or row 6.3 no longer renders")
		}
		if strings.Contains(strings.ToLower(b), "python") {
			t.Errorf("row 6.1b names Python: %s", b)
		}
		for _, s := range skipsTheBinary(b) {
			t.Errorf("row 6.1b tells the reader to skip the binary: %s", s)
		}
	})
	t.Run("AC5 — the manual stops off a release tag before shipping", func(t *testing.T) {
		text := rows(t)
		ship := strings.Index(text, "git archive")
		if ship < 0 {
			t.Fatal("rows 6.1 to 6.3 have no git archive command")
		}
		offTag(t, "docs/manual-setup.md, rows 6.1 to 6.3,", text, ship)
	})
	t.Run("AC5 — the manual stops when squad-binary.sh fails", func(t *testing.T) {
		if !says(rows(t), stops, `\bbinar|squad-binary`, nonZero) {
			t.Error("rows 6.1 to 6.3 of the manual do not say to stop when squad-binary.sh exits non-zero")
		}
	})
}

// Facts criterion 7 wants both in the changelog and in the manual, as patterns.
var (
	pythonStays = []string{`\bpython`, `\b(stays?|keeps?|kept|remains?|left|still|untouched|(not|never|nor) (removed?|uninstall(s|ed)?))\b`, `\balready\b|\bexisting\b|\binstalled (server|before)`}
	extraPython = regexp.QuoteMeta(`EXTRA_APT="python3"`)
)

func TestOwnersAreToldAboutPython(t *testing.T) {
	facts := []struct {
		name     string
		patterns []string
	}{
		{"new servers no longer get python3 and python3-yaml from the bootstrap",
			[]string{`python3-yaml`, `python3([^-\w]|$)`, `\bbootstrap`, `\bnew\b.*\b(servers?|installs?)\b|\b(servers?|installs?)\b.*\bnew\b`, `\b(no longer|no more|not|without|neither|stops?|drops?|removed?)\b`}},
		{"Python stays on servers already installed", pythonStays},
		{`EXTRA_APT="python3" brings it for a project that needs it`, []string{extraPython, `\bprojects?\b`}},
		{"glab-install.sh, run again, puts the new glab-login.sh in place", []string{`glab-install\.sh`, `glab-login\.sh`, `\bagain\b|\bre-?run|\bonce more\b`}},
		{"a bootstrap run again without SQUAD_MODEL sets the default model to claude-opus-5-6",
			[]string{`\bbootstrap`, `\bagain\b|\bre-?run|\bonce more\b`, `SQUAD_MODEL`, `\b(without|unset|unless|no)\b|\bnot (set|given|pass)`, `claude-opus-5-6`}},
	}
	// The section that links #103 (Unreleased today, a version after the release); if several do,
	// the one that says the most.
	const link = "https://github.com/yoanbernabeu/agentic-squad/issues/103"
	entry, best := "", -1
	for _, s := range regexp.MustCompile(`(?m)^## `).Split(read(t, "CHANGELOG.md"), -1)[1:] {
		if !regexp.MustCompile(regexp.QuoteMeta(link) + `\b`).MatchString(s) {
			continue
		}
		n := 0
		for _, f := range facts {
			if says(s, f.patterns...) {
				n++
			}
		}
		if n > best {
			entry, best = s, n
		}
	}
	for _, f := range facts {
		t.Run("AC7 — the changelog says that "+f.name, func(t *testing.T) {
			if entry == "" {
				t.Fatalf("no section of CHANGELOG.md links %s", link)
			}
			if !says(entry, f.patterns...) {
				t.Errorf("the changelog section that links #103 does not say that %s", f.name)
			}
		})
	}

	manual := section(t, "docs/manual-setup.md", read(t, "docs/manual-setup.md"), "## 3. ")
	t.Run("AC7 — section 3 of the manual says the bootstrap installs no Python", func(t *testing.T) {
		if !says(manual, `\bbootstrap`, `\b(no|not|without|never|neither)\b.*\bpython`) {
			t.Error("section 3 of docs/manual-setup.md does not say that the bootstrap installs no Python")
		}
	})
	t.Run("AC7 — section 3 of the manual names EXTRA_APT for Python", func(t *testing.T) {
		if !says(manual, extraPython) {
			t.Error(`section 3 of docs/manual-setup.md does not name EXTRA_APT="python3"`)
		}
	})
	t.Run("AC7 — section 3 of the manual says an installed server keeps its Python", func(t *testing.T) {
		if !says(manual, pythonStays...) {
			t.Error("section 3 of docs/manual-setup.md does not say that a server already installed keeps its own Python")
		}
	})
	t.Run("AC7 — the README needs no Python on any squad's server", func(t *testing.T) {
		found := false
		for _, s := range sentences(read(t, "README.md")) {
			if !regexp.MustCompile(`(?i)\bno python\b.*\b(needed|required)\b|\b(needs?|requires?) no python\b|\b(not|n't) (need|require) python\b`).MatchString(s) {
				continue
			}
			found = true
			low := strings.ToLower(s)
			if strings.Contains(low, "github squad") && !strings.Contains(low, "gitlab") || regexp.MustCompile(`\b(except|unless|but not|only)\b.*\b(github|gitlab)\b`).MatchString(low) {
				t.Errorf("the README still limits it to one forge: %s", s)
			}
		}
		if !found {
			t.Error("the README no longer says that no Python is needed on the server")
		}
	})
}
