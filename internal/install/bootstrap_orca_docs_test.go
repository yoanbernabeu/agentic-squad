package install

import (
	"regexp"
	"strings"
	"testing"
)

// Criteria 10 and 11 of specs/131-bootstrap-latest-orca.md: what the bootstrap's header, the manual,
// the install skill and the changelog tell. The checks hold the facts, not one wording of them.

// tells tells whether at most n sentences of text in a row match every pattern (case ignored).
func tells(text string, n int, patterns ...string) bool {
	s := sentences(text)
	for i := range s {
		some, all := strings.Join(s[i:min(i+n, len(s))], " "), true
		for _, p := range patterns {
			all = all && regexp.MustCompile("(?i)"+p).MatchString(some)
		}
		if all {
			return true
		}
	}
	return false
}

type orcaFact struct {
	name     string
	n        int // in how many sentences in a row
	patterns []string
}

const (
	latestStable = `\blatest\b.*\bstable\b|\bstable\b.*\blatest\b`
	unchanged    = `\b(never|not|no|nothing|without)\b.*\b(chang|updat|upgrad|replac|touch|downgrad|modif|reinstall)|n't (change|update|upgrade|replace|touch|downgrade|modify|reinstall)|\bleaves?\b.*\b(alone|as (it )?is|untouched|unchanged)|\bleft\b.*\b(alone|as (it )?is|untouched|unchanged)|\bkeeps?\b|\b(stays?|untouched|unchanged)\b`
	refusesOlder = `\brefus.*\b(older|lower|earlier|downgrad)|\b(older|lower|earlier|downgrad\w*)\b.*\b(refus|reject|stops?\b|never|not\b|fails?\b)|\b(never|not|rejects?|stops?|fails?)\b.*\b(older|lower|earlier|downgrad)`
	manualUpdate = `ORCA_VERSION=x\.y\.z\b[^` + "`" + `]*\bbash bootstrap\.sh`
)

func TestOwnersReadWhichOrcaTheBootstrapInstalls(t *testing.T) {
	const manualPath, skillPath = "docs/manual-setup.md", ".claude/skills/install-squad/SKILL.md"
	manual, skill := read(t, manualPath), read(t, skillPath)

	header := ""
	for _, l := range strings.Split(read(t, "install/bootstrap.sh"), "\n")[1:] {
		if !strings.HasPrefix(l, "#") {
			break
		}
		header += strings.TrimPrefix(l, "#") + "\n"
	}
	three := section(t, manualPath, manual, "## 3. ")
	step3 := section(t, skillPath, skill, "## 3. ")

	everywhere := []orcaFact{
		{"a new server gets the latest stable Orca", 2, []string{`\bOrca\b`, latestStable, `\bnew\b|\bfirst\b|\bfresh\b|\bno Orca\b|\bwithout (an )?Orca\b`}},
		{"running it again never changes an installed Orca", 2, []string{`\bOrca\b`, `\bagain\b|\bre-?run|\bmore than once\b|\b(every|each|later|next|second|other) runs?\b|\bas many times\b`, `\b(install|already|existing)`, unchanged}},
		{"ORCA_VERSION=x.y.z installs that exact version", 2, []string{`\bORCA_VERSION=x\.y\.z\b`, `\binstall|\bgets?\b`, `\b(exact|exactly|that|this|given|chosen|specific)\b`}},
		{"ORCA_VERSION refuses an older version", 3, []string{`\bORCA_VERSION\b`, refusesOlder}},
	}
	docs := []orcaFact{
		{"on x64, later updates come from the paired Orca app", 3, []string{`\b(x64|x86[-_]64|amd64)\b`, `\bupdat|\bupgrad`, `\bOrca app\b|\bapp\b`, `\bpair|\bconnected\b`}},
		{"arm64 has no remote update and uses ORCA_VERSION", 3, []string{`\b(arm64|aarch64)\b`, `\b(no|not|without|never|cannot|only|lacks?)\b|n't\b`, `\bORCA_VERSION\b`, `\bupdat|\bupgrad`}},
		{"Orca 1.4.308 has no remote update", 2, []string{`\b1\.4\.308\b`, `\b(no|not|without|never|cannot|neither|lacks?)\b|n't\b`, `\bremote(ly)?\b|\bfrom the (Orca )?app\b`}},
		{"1.4.308 is upgraded once with ORCA_VERSION=x.y.z bash bootstrap.sh", 4, []string{`\b1\.4\.308\b`, `\bonce\b|\bone (manual|time)\b`, manualUpdate}},
		{"this upgrade takes the other options of the first run", 4, []string{`\bORCA_VERSION\b`, `\boptions?\b|\bvariables?\b`, `\bfirst\b|\bsame\b|\bother\b`}},
		{"this upgrade is done while no bot works", 4, []string{`\bORCA_VERSION\b`, `\bno (bot|agent)s?\b|\b(bot|agent)s?\b.*\b(idle|not (work|runn)|n't (work|runn))|\bnothing (is )?runn`, `\brestart`}},
	}
	for _, p := range []struct {
		name, text string
		facts      []orcaFact
	}{
		{"the header of install/bootstrap.sh", header, everywhere},
		{"section 3 of the manual", three, append(append([]orcaFact{}, everywhere...), docs...)},
		{"step 3 of the skill", step3, append(append([]orcaFact{}, everywhere...), docs...)},
	} {
		for _, f := range p.facts {
			t.Run("AC10 - "+p.name+": "+f.name, func(t *testing.T) {
				if !tells(p.text, f.n, f.patterns...) {
					t.Errorf("%s does not say that %s (no %d sentences in a row match all of %q)", p.name, f.name, f.n, f.patterns)
				}
			})
		}
	}

	row := regexp.MustCompile(`(?m)^\| *1\.2 *\|.*$`).FindString(manual)
	for _, p := range [][2]string{{"step 1.2 of the manual", row}, {"step 1 of the skill", section(t, skillPath, skill, "## 1. ")}} {
		t.Run("AC10 - "+p[0]+" recommends the latest Orca app, not older than the server's", func(t *testing.T) {
			if !tells(p[1], 3, `\bOrca\b`, `\blatest\b`, `\b(not|never|no|n't)\b.*\bolder\b|\bat least\b|\bor (newer|later)\b|\bas recent as\b`, `\bserver`) {
				t.Errorf("%s does not recommend the latest Orca app, not older than the server's Orca:\n%s", p[0], p[1])
			}
		})
		t.Run("AC10 - "+p[0]+" mentions no pinned version", func(t *testing.T) {
			if p[1] == "" {
				t.Fatalf("%s is not found", p[0])
			}
			for _, s := range sentences(p[1]) {
				if regexp.MustCompile(`(?i)\bpin(s|ned)?\b`).MatchString(s) {
					t.Errorf("%s still mentions a pinned version: %s", p[0], s)
				}
			}
		})
	}
}

func TestOwnersAreToldAboutTheLatestOrca(t *testing.T) {
	const link = "https://github.com/yoanbernabeu/agentic-squad/issues/131"
	facts := []orcaFact{
		{"the bootstrap installs the latest stable Orca", 2, []string{`\bbootstrap`, `\bOrca\b`, latestStable, `\binstall|\bgets?\b`}},
		{"an installed Orca never changes without ORCA_VERSION", 3, []string{`\bOrca\b`, `\b(install|already|existing)`, unchanged, `\bORCA_VERSION\b`}},
		{"a server on 1.4.308 needs one manual upgrade", 3, []string{`\b1\.4\.308\b`, `\bonce\b|\bone\b|\bsingle\b`, `\bmanual|\bby hand\b|\byourself\b|\bORCA_VERSION=`, `\bupgrad|\bupdat`}},
	}
	// The sections that link #131, whatever their heading: [Unreleased], then a version once released.
	var entries []string
	for _, s := range regexp.MustCompile(`(?m)^## `).Split(read(t, "CHANGELOG.md"), -1)[1:] {
		if regexp.MustCompile(regexp.QuoteMeta(link) + `\b`).MatchString(s) {
			entries = append(entries, s)
		}
	}
	for _, f := range facts {
		t.Run("AC11 - the changelog says that "+f.name, func(t *testing.T) {
			if len(entries) == 0 {
				t.Fatalf("no section of CHANGELOG.md links %s", link)
			}
			for _, s := range entries {
				if tells(s, f.n, f.patterns...) {
					return
				}
			}
			t.Errorf("no changelog section that links #131 says that %s (no %d sentences in a row match all of %q)", f.name, f.n, f.patterns)
		})
	}
}
