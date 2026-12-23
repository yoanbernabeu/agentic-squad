package render

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The placeholders of the tests lane, and the text each stood for when paths.tests could only be
// a folder: with a string, each renders exactly that text.
var testsPlaceholders = [][2]string{
	{"{{tests_fixtures}}", "`{{tests}}fixtures/`"},
	{"{{tests_example}}", "`{{tests}}a.sh`"},
	{"{{tests_rule}}", "its path starts with `{{tests}}`"},
	{"{{tests_lane}}", "`{{tests}}`"},
}

// copyKit copies the kit's squad/ and templates/ into a new folder: the copy.
func copyKit(t *testing.T) string {
	t.Helper()
	kit := t.TempDir()
	for _, d := range []string{"squad", "templates"} {
		if out, err := exec.Command("cp", "-R", filepath.Join(kitDir(t), d), filepath.Join(kit, d)).CombinedOutput(); err != nil {
			t.Fatalf("cp: %v\n%s", err, out)
		}
	}
	return kit
}

// renderWith renders the profile text with the kit in kitPath: the home.
func renderWith(t *testing.T, kitPath, profile string) string {
	t.Helper()
	dir := writeProfile(t, profile)
	kit := &Kit{Dir: kitPath}
	p, err := Load(filepath.Join(dir, ".factory", "project.yaml"), kit)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "home")
	if _, err := kit.Render(p, Options{Project: dir, Out: out, Kit: goldenKit, Clone: goldenClone, HomeAs: goldenHome}); err != nil {
		t.Fatal(err)
	}
	return out
}

// tree is every file under dir, by its path from dir.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		files[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func sameTrees(t *testing.T, want, got map[string]string) {
	t.Helper()
	for f, w := range want {
		if g, ok := got[f]; !ok {
			t.Errorf("%s is missing", f)
		} else if g != w {
			t.Errorf("%s differs\n%s", f, firstDiff(w, g))
		}
	}
	for f := range got {
		if _, ok := want[f]; !ok {
			t.Errorf("%s is extra", f)
		}
	}
}

// A paths.tests string renders every file byte for byte as before the list form: the kit's texts
// with each placeholder of the tests lane put back as the text it replaced render the same home,
// whatever the folder.
func TestATestsFolderRendersAsBefore(t *testing.T) {
	old := copyKit(t)
	n := 0
	err := filepath.Walk(filepath.Join(old, "squad"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		s := string(b)
		for _, p := range testsPlaceholders {
			n += strings.Count(s, p[0])
			s = strings.ReplaceAll(s, p[0], p[1])
		}
		return os.WriteFile(path, []byte(s), info.Mode())
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 20 {
		t.Fatalf("only %d placeholders of the tests lane in squad/", n)
	}
	for _, tests := range []string{"", "  tests: tests/\n", "  tests: qa/\n", "  tests: spec/e2e\n", "  tests: ''\n", "  tests: 'a b/é/'\n"} {
		t.Run(tests, func(t *testing.T) {
			profile := minimal + "paths:\n  specs: specs/\n" + tests
			sameTrees(t, tree(t, renderWith(t, old, profile)), tree(t, renderWith(t, kitDir(t), profile)))
		})
	}
}

// A list renders as the tests lane, its patterns named, in every bot that names the tests.
func TestATestsListRendersTheLane(t *testing.T) {
	soul := func(home, bot string) string {
		b, err := os.ReadFile(filepath.Join(home, "bots", bot, "SOUL.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	read := func(home, f string) string { b, _ := os.ReadFile(filepath.Join(home, f)); return string(b) }
	lane := "the tests lane (`tests/`, `**/*_test.go`)"
	home := renderWith(t, kitDir(t), minimal+"paths:\n  tests: [tests/, \"**/*_test.go\"]\n")
	for bot, want := range map[string][]string{
		"dev": {"**never** " + lane + ", `specs/` or the protected paths",
			"The lane of a conflicted file is `tests` if its path matches a pattern of the tests lane, `tests/` or `**/*_test.go` (`*` and `?` match within one folder, a `**` folder any number of folders, and a pattern ending in `/` everything under that folder), `human` if",
			"When a fixture under `tests/fixtures/` still needs", "for example \"`tests/a.sh` still conflicts\"", "a conflict in both " + lane + " and code"},
		"tests":       {"write, in " + lane + ", **at least one test", "**change only " + lane + "**", "frozen copy kept in `tests/fixtures/`", "no other file of " + lane + " changes in it"},
		"review":      {"kept in `tests/fixtures/` instead"},
		"spec":        {"every existing check under " + lane + " (a test suite or one of its fixtures, frozen copies in `tests/fixtures/` included)", "read " + lane + " to find them", "outside " + lane},
		"spec-review": {"I read " + lane + " on `main`"},
		"po":          {"outside " + lane + " (the tests and their fixtures do not count)"},
	} {
		s := soul(home, bot)
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Errorf("%s SOUL: no %q", bot, w)
			}
		}
	}
	if s := read(home, "FLOW.md"); !strings.Contains(s, "commit that changes "+lane+" or `specs/`") {
		t.Errorf("FLOW.md: %s", s)
	}
	if s := read(home, "policy.yaml"); !strings.Contains(s, "excluding tests/, **/*_test.go (its fixtures included)") {
		t.Errorf("policy.yaml names the tests lane as: %s", s)
	}
	// With no folder in the list: no fixtures folder to name, an example from the first pattern.
	home = renderWith(t, kitDir(t), minimal+"paths:\n  tests: [\"**/*_test.go\", \"**/testdata/\"]\n")
	s := soul(home, "dev")
	for _, w := range []string{"When a fixture under a `fixtures/` folder of the tests lane still needs", "for example \"`a_test.go` still conflicts\""} {
		if !strings.Contains(s, w) {
			t.Errorf("dev SOUL: no %q", w)
		}
	}
	for _, f := range []string{"FLOW.md", "policy.yaml", "bots/dev/SOUL.md", "bots/tests/SOUL.md"} {
		if strings.Contains(read(home, f), "{{") {
			t.Errorf("%s keeps a placeholder", f)
		}
	}
}

func TestExampleOf(t *testing.T) {
	for g, want := range map[string]string{"tests/": "tests/a.sh", "**/*_test.go": "a_test.go", "**/testdata/": "testdata/a.sh",
		"web/*.spec.ts": "web/a.spec.ts", "e2e/**": "e2e/a.sh", "a/**/b?_test.go": "a/ba_test.go"} {
		if got := exampleOf(g); got != want {
			t.Errorf("exampleOf(%q) = %q, want %q", g, got, want)
		}
	}
}

// render.py, still the renderer of a kit without the binary, reads paths.tests as render does:
// the same home for a folder or a list, the same refusal for a list it cannot use.
func TestRenderPyReadsTheTestsLaneAsRenderDoes(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	if err := exec.Command("python3", "-c", "import yaml").Run(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("render.py needs PyYAML")
		}
		t.Skip("no PyYAML")
	}
	for _, tests := range []string{"", "  tests: qa/\n", "  tests: ''\n", "  tests: [tests/, \"**/*_test.go\"]\n", "  tests: [\"**/*_test.go\", \"**/testdata/\"]\n",
		"  tests: [\"é/x y/*_test.go\", e2e/**]\n", "  tests: {a: b}\n", "  tests: []\n", "  tests: [tests/, 5]\n", "  tests: ['**']\n", "  tests: ['a/**b']\n",
		"  tests: ['[x]']\n", "  tests: ['a//']\n", "  tests: [/a]\n"} {
		t.Run(tests, func(t *testing.T) {
			dir := writeProfile(t, minimal+"paths:\n"+tests)
			file := filepath.Join(dir, ".factory", "project.yaml")
			kit := &Kit{Dir: kitDir(t)}
			goOut := filepath.Join(t.TempDir(), "home")
			pyOut := filepath.Join(t.TempDir(), "home")
			var goErr string
			if p, err := Load(file, kit); err != nil {
				goErr = err.Error()
			} else if _, err := kit.Render(p, Options{Project: dir, Out: goOut, Kit: "/kit", Clone: "/clone", HomeAs: pyOut}); err != nil {
				goErr = err.Error()
			}
			cmd := exec.Command("python3", filepath.Join(kitDir(t), "squad", "render.py"), "--project", dir, "--out", pyOut, "--kit", "/kit", "--clone", "/clone")
			cmd.Env = append(os.Environ(), "SQUAD_RENDER_PYTHON=1", "HOME="+t.TempDir())
			out, err := cmd.CombinedOutput()
			if goErr != "" || err != nil {
				if strings.TrimSpace(string(out)) != goErr || err == nil || goErr == "" {
					t.Errorf("render: %q\nrender.py: %v %q", goErr, err, out)
				}
				return
			}
			sameTrees(t, tree(t, pyOut), tree(t, goOut))
		})
	}
}
