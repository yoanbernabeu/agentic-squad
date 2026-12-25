package forge

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// cr-declared-checks (#123): what a spec declares under "No new automated test", whether the owner
// approved this exact text, and the state of the CI checks it names. It reads the PR, the spec and
// the profile as cr-protected does, and writes nothing. The bots run the commands it prints, by the
// blob and the line numbers of its answer: a text the owner could not see as it is is refused.

const (
	declaredTitle = "## No new automated test"
	criteriaTitle = "## Acceptance criteria"
	existingTitle = "## Existing checks changed"
)

var (
	// blockRe is the line that opens or closes a fenced block of Markdown: up to 3 spaces, the
	// fence, and the language when it opens one.
	blockRe     = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})([^`]*)$")
	criterionRe = regexp.MustCompile(`^([0-9]+)\. `)
	ciRe        = regexp.MustCompile("^(- Criterion (0|[1-9][0-9]*): CI check `([^`]+)`)$")
	commandRe   = regexp.MustCompile(`^(- Criterion (0|[1-9][0-9]*): command(?:, reaches the network)?)$`)
)

// closes says whether l ends the fenced block that fence opened.
func closes(l, fence string) bool {
	m := blockRe.FindStringSubmatch(l)
	return m != nil && strings.HasPrefix(m[1], fence) && strings.Trim(m[2], " \t") == ""
}

// declaredCheck is one entry: a CI check, or a command, the lines first to last of the spec.
type declaredCheck struct {
	line, criterion string // the entry as written, and its number
	ci              string // "" for a command
	fence           string
	command         []string
	first, last     int
}

// declaration is what cr-declared-checks reads of a spec.
type declaration struct {
	at       int  // the line of the section's title, 0 without one
	none     bool // it holds the line None
	reason   string
	checks   []declaredCheck
	criteria []string // their numbers
	existing []string // the lines of "Existing checks changed"
}

// readDeclaredChecks reads a spec: its declaration, or the line of the section that cannot be read.
func readDeclaredChecks(text string) (d declaration, badLine int) {
	lines := strings.Split(text, "\n")
	title, fence, reasons := "", "", 0
	for i := 0; i < len(lines); i++ {
		l, at := lines[i], i+1
		if fence != "" { // in a block of another section
			if closes(l, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(l, "## ") {
			if title = l; title == declaredTitle {
				if d.at > 0 {
					return d, at
				}
				d.at = at
			}
			continue
		}
		if title != declaredTitle {
			if m := blockRe.FindStringSubmatch(l); m != nil {
				fence = m[1]
			}
			if m := criterionRe.FindStringSubmatch(l); m != nil && title == criteriaTitle {
				d.criteria = append(d.criteria, m[1])
			}
			if title == existingTitle && strings.Trim(l, " \t") != "" {
				d.existing = append(d.existing, l)
			}
			continue
		}
		ci, command := ciRe.FindStringSubmatch(l), commandRe.FindStringSubmatch(l)
		switch {
		case strings.Trim(l, " \t") == "":
		case d.none:
			return d, at
		case l == "None":
			if reasons > 0 || len(d.checks) > 0 {
				return d, at
			}
			d.none = true
		case strings.HasPrefix(l, "Reason: "):
			if reasons++; reasons > 1 {
				return d, at
			}
			if len(d.checks) == 0 { // after the entries, it is no reason
				d.reason = strings.TrimPrefix(l, "Reason: ")
			}
		case ci != nil:
			d.checks = append(d.checks, declaredCheck{line: ci[1], criterion: ci[2], ci: ci[3]})
		case command != nil:
			if i++; i == len(lines) || !fenceRe.MatchString(lines[i]) {
				return d, at
			}
			end := i + 1
			for end < len(lines) && lines[end] != lines[i] {
				end++
			}
			if end == len(lines) || strings.Trim(strings.Join(lines[i+1:end], ""), " \t") == "" {
				return d, at
			}
			d.checks = append(d.checks, declaredCheck{line: command[1], criterion: command[2], fence: lines[i], command: lines[i+1 : end], first: i + 2, last: end})
			i = end
		default:
			return d, at
		}
	}
	return d, 0
}

// showable says whether a line can be shown as it is: no HTML comment, no character that does not print.
func showable(l string) bool {
	return !strings.Contains(l, "<!--") && strings.IndexFunc(l, func(c rune) bool { return c == utf8.RuneError || !unicode.IsPrint(c) }) < 0
}

// showable says whether the owner sees the whole entry: a tab is fine in a command, a line that ends
// its block early for a reader of Markdown is not.
func (c declaredCheck) showable() bool {
	ok := showable(c.ci)
	for _, l := range c.command {
		ok = ok && showable(strings.ReplaceAll(l, "\t", " ")) && !closes(l, c.fence)
	}
	return ok
}

// problems is what is wrong with a declaration, the CI checks aside.
func (d declaration) problems() refusal {
	var bad refusal
	if strings.TrimSpace(d.reason) == "" {
		bad.add("no reason given")
	} else if !showable(d.reason) {
		bad.add("the reason: a text that cannot be shown safely")
	}
	numbered, known, count := len(d.criteria) > 0, map[string]bool{}, map[string]int{}
	for i, k := range d.criteria {
		numbered = numbered && k == strconv.Itoa(i+1)
		known[k] = true
	}
	for _, c := range d.checks {
		count[c.criterion]++
		if !c.showable() {
			bad.add("criterion %s: a text that cannot be shown safely", c.criterion)
		}
	}
	if !numbered {
		bad.add("the criteria are not numbered from 1")
	} else {
		for _, k := range d.criteria {
			if count[k] == 0 {
				bad.add("criterion %s: no check", k)
			} else if count[k] > 1 {
				bad.add("criterion %s: declared twice", k)
			}
		}
		for _, c := range d.checks {
			if !known[c.criterion] {
				bad.add("criterion %s: not in the spec", c.criterion)
			}
		}
	}
	if len(d.existing) != 1 || d.existing[0] != "None" {
		bad.add("existing checks change: only tests may change them")
	}
	return bad
}

// stateOf is the state of the CI checks of one name ("": there is none), and whether every check is over.
func stateOf(checks []Check, name string) (state string, over bool) {
	has := map[string]bool{}
	over = true
	for _, c := range checks {
		s := c.State
		switch s {
		case CheckPassed, CheckFailed, CheckSkipped:
		case CheckCancelled:
			s = CheckFailed
		default:
			s, over = "waiting", false
		}
		has[s] = has[s] || c.Name == name
	}
	for _, s := range []string{CheckFailed, "waiting", CheckSkipped, CheckPassed} {
		if has[s] {
			return s, over
		}
	}
	return "", over
}

// DeclaredChecks is the cr-declared-checks verb. given reads the trusted comments of the issue: the
// blob of the latest factory:no-tests-go line ("": none), and whether one has factory:no-tests-over.
func DeclaredChecks(e *Env, f ProtectedForge, repo string, a Args, given func() (blob string, over bool, err error)) int {
	out, err := declaredChecks(e, f, repo, a, given)
	return answer(e, "cr-declared-checks", out, err)
}

func declaredChecks(e *Env, f ProtectedForge, repo string, a Args, given func() (string, bool, error)) (string, error) {
	t, err := readTopic(e, f, repo, a)
	if err != nil {
		return "", err
	}
	d, badLine := readDeclaredChecks(t.text)
	if badLine > 0 {
		return "", refusal{fmt.Sprintf(`the "No new automated test" section cannot be read at line %d`, badLine)}
	}
	if d.at == 0 || d.none {
		return "none\n", nil
	}
	bad := d.problems()
	entries, unread := map[string]string{}, error(nil)
	var checks []Check
	for _, c := range d.checks {
		if c.ci == "" {
			entries[c.criterion] = fmt.Sprintf("%s (lines %d to %d of the spec)\n%s\n%s\n%s\n", c.line, c.first, c.last, c.fence, strings.Join(c.command, "\n"), c.fence)
			continue
		}
		if checks == nil && unread == nil {
			if checks, err = f.ChangeChecks(e, repo, a.S("n"), t.pr); err != nil {
				unread = fmt.Errorf("could not read the checks of #%s: %w", a.S("n"), err)
			} else if len(checks) == 0 {
				unread = fmt.Errorf("no check on #%s", a.S("n"))
			}
		}
		if unread != nil || !c.showable() {
			continue
		}
		state, over := stateOf(checks, c.ci)
		if state == "" && over {
			bad.add("criterion %s: no CI check named `%s`", c.criterion, c.ci)
		} else if state == "" {
			unread = fmt.Errorf("criterion %s: no CI check named `%s` yet, and another check is not over", c.criterion, c.ci)
		}
		entries[c.criterion] = c.line + " (" + state + ")\n"
	}
	if len(bad) > 0 {
		return "", bad
	}
	if unread != nil {
		return "", unread
	}
	blob, over, err := given()
	if err != nil {
		return "", err
	}
	word := "ask"
	switch {
	case over && blob != t.blob:
		return "", refusal{"this topic went back to tests: its spec can no longer skip them"}
	case over:
		word = "tests"
	case blob == t.blob:
		word = "go"
	}
	out := word + " " + t.blob + "\nReason: " + d.reason + "\n"
	for _, k := range d.criteria {
		out += entries[k]
	}
	return out, nil
}
