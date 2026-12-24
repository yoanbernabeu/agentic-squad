package guard

import (
	"regexp"
	"strings"
	"testing"
)

// An empty paths.specs is the default folder specs/, never every path (#102), as #96 did for
// paths.tests: on the GitHub step and on the GitLab job.

// newSpecsRepo is newGlRepo with specs as the profile's whole paths.specs line on the base branch
// (empty: no such key), on the topic branch.
func newSpecsRepo(t *testing.T, specs string) *glRepo {
	t.Helper()
	g := newGlRepo(t)
	g.git("checkout", "-q", "main")
	profile := "paths:\n"
	if specs != "" {
		profile += "  " + specs + "\n"
	}
	g.write(".factory/project.yaml", profile+"  tests: tests/\n  protected: [.github/, .factory/]\n")
	g.base = g.commit("profile", "")
	g.git("checkout", "-q", "-B", "factory/1-a", g.base)
	return g
}

// result is what one guard says of the topic branch.
type result struct {
	guard string
	rc    int
	out   string
}

// both runs the GitHub step, then the GitLab job, on the same commits.
func (g *glRepo) both(t *testing.T, head string) []result {
	t.Helper()
	ghRC, ghOut := g.run()
	glRC, glOut, _ := g.runJob(t, 0, mrEnv(head)...)
	return []result{{"GitHub", ghRC, ghOut}, {"GitLab", glRC, glOut}}
}

// says checks the verdict on the commit sha: it passes when bad is empty; else it fails, listing
// exactly the file bad.
func (v result) says(t *testing.T, sha, role, bad string) {
	t.Helper()
	files := strings.Join(listed(v.out), "|")
	if bad == "" {
		if v.rc != 0 || files != "" || !strings.Contains(v.out, "✅ "+sha[:7]+" ("+role+") ") {
			t.Errorf("%s: exit %d, listed %q, want 0 and a ✅ line for %s:\n%s", v.guard, v.rc, files, sha[:7], v.out)
		}
		return
	}
	if v.rc != 1 || files != bad || !strings.Contains(v.out, "::error::Commit "+sha[:7]+" ("+role+") ") {
		t.Errorf("%s: exit %d, listed %q, want 1 and an error on %s listing %q:\n%s", v.guard, v.rc, files, sha[:7], bad, v.out)
	}
}

func (v result) lanes(t *testing.T, specs string) {
	t.Helper()
	if want := "Lanes: specs=" + specs + " tests=tests/ protected=.github/|.factory/"; !hasLine(v.out, want) {
		t.Errorf("%s: no line %q:\n%s", v.guard, want, v.out)
	}
}

// #102 AC1: an empty paths.specs holds the spec role to specs/.
func TestRuleMergeGuardHoldsSpecToTheDefaultFolderWhenSpecsIsEmpty(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ path, bad string }{
		{"src/a.sh", "src/a.sh"},
		{"tests/a.sh", "tests/a.sh"},
		{".github/workflows/ci.yml", ".github/workflows/ci.yml"},
		{".factory/project.yaml", ".factory/project.yaml"},
		{"specs/2-b.md", ""},
	} {
		t.Run("AC1 spec "+c.path, func(t *testing.T) {
			t.Parallel()
			g := newSpecsRepo(t, `specs: ""`)
			sha := g.change(c.path, "topic", "spec")
			for _, v := range g.both(t, sha) {
				v.says(t, sha, "spec", c.bad)
				v.lanes(t, "specs/")
			}
		})
	}
}

// #102 AC2: an empty paths.specs lets the dev role work, outside specs/.
func TestRuleMergeGuardLetsDevWorkWhenSpecsIsEmpty(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ path, bad string }{
		{"src/a.sh", ""},
		{"specs/1-a.md", "specs/1-a.md"},
	} {
		t.Run("AC2 dev "+c.path, func(t *testing.T) {
			t.Parallel()
			g := newSpecsRepo(t, `specs: ""`)
			sha := g.change(c.path, "topic", "dev")
			for _, v := range g.both(t, sha) {
				v.says(t, sha, "dev", c.bad)
			}
		})
	}
}

// #102 AC3: whatever the value of paths.specs, both guards read the same lane and give the same
// exit code and output on the same commits.
func TestRuleGitLabAndGitHubGuardsAgreeOnTheSpecsPath(t *testing.T) {
	t.Parallel()
	for _, p := range []struct{ name, specs, lane string }{
		{"empty", `specs: ""`, "specs/"},
		{"no key", "", "specs/"},
		{"null", "specs: null", "specs/"},
		{"specs", "specs: specs/", "specs/"},
		{"docs-specs", "specs: docs/specs/", "docs/specs/"},
	} {
		in := p.lane + "1-a.md"
		for _, c := range []struct{ name, role, path, bad string }{
			{"spec in the lane", "spec", in, ""},
			{"spec on the code", "spec", "src/a.sh", "src/a.sh"},
			{"dev on the code", "dev", "src/a.sh", ""},
			{"dev in the lane", "dev", in, in},
		} {
			t.Run("AC3 "+p.name+" "+c.name, func(t *testing.T) {
				t.Parallel()
				g := newSpecsRepo(t, p.specs)
				sha := g.change(c.path, "topic", c.role)
				vs := g.both(t, sha)
				for _, v := range vs {
					v.says(t, sha, c.role, c.bad)
					v.lanes(t, p.lane)
				}
				if vs[0].rc != vs[1].rc || vs[0].out != vs[1].out {
					t.Errorf("the guards differ: GitHub exit %d:\n%s\nGitLab exit %d:\n%s", vs[0].rc, vs[0].out, vs[1].rc, vs[1].out)
				}
			})
		}
	}
}

// #102 AC4: the changelog tells owners to copy the new guard. The section is found by its link to
// the issue: a release renames `Unreleased`. The oldest one that has it, as a later section may
// link back to the issue.
func TestRuleChangelogTellsOwnersToCopyTheGuardOfTheEmptySpecsPath(t *testing.T) {
	link := regexp.MustCompile(`/issues/102\b`)
	section := ""
	for _, s := range strings.Split("\n"+kitFile(t, "CHANGELOG.md"), "\n## [")[1:] {
		if link.MatchString(s) {
			section = strings.Join(strings.Fields(s), " ") // one line, wherever the text wraps
		}
	}
	if section == "" {
		t.Fatal("AC4: no version section of CHANGELOG.md links /issues/102")
	}
	const gh, gl = "templates/.github/workflows/factory-guard.yml", "templates/.gitlab/factory-guard.gitlab-ci.yml"
	for _, f := range []string{gh, gl} {
		if !strings.Contains(section, f) {
			t.Errorf("AC4: the section does not name %s", f)
		}
	}
	// Without the two sources, what is left must name where the copies go.
	rest := strings.NewReplacer(gh, "", gl, "").Replace(section)
	for _, w := range []struct{ what, re string }{
		{"that an empty paths.specs now means specs/", `(?i)(\bempty\b.{0,60}\bpaths\.specs\b|\bpaths\.specs\b.{0,60}\bempty\b).{0,120}[^\w/]specs/`},
		{"to copy the file", `(?i)\bcopy\b`},
		{"the GitHub destination .github/workflows/", `\.github/workflows/`},
		{"the GitLab destination .gitlab/", `\.gitlab/`},
		{"that update does not change it", `(?i)(\bupdate\b.{0,60}(\bnot\b|\bnever\b|n't\b)|(\bnot\b|\bnever\b|n't\b).{0,60}\bupdate\b)`},
	} {
		if !regexp.MustCompile(w.re).MatchString(rest) {
			t.Errorf("AC4: the section does not say %s:\n%s", w.what, section)
		}
	}
}
