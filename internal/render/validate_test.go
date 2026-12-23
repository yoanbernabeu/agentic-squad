package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// minimal is a valid profile with only the required keys and commands.test. A case appends its
// own lines: a key given again replaces the first one (PyYAML keeps the last).
const minimal = `repo: acme/shop
product: Shop
owner: Alex
language: English
agent: claude
model: claude-opus-5-6
commands:
  test: npm test
`

// writeProfile writes a project folder holding .factory/project.yaml: the folder.
func writeProfile(t *testing.T, text string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(dir, ".factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".factory", "project.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Every invalid profile is refused before anything is written, with render.py's message.
func TestInvalidProfilesAreRefusedWithTheirMessage(t *testing.T) {
	const name = "must be a name of letters, digits and . _ : / @ + - that starts with a letter or digit"
	roles := "dev, discovery, gatekeeper, po, release, review, spec, spec-review, tests"
	for _, c := range []struct{ name, extra, msg string }{
		{"no field", "", ""}, // replaced below: the whole profile is empty
		{"blank and falsy required fields", "product: ''\nowner: 0\nlanguage: no\nagent: []\n", "missing product, owner, language, agent"},
		{"repo not owner/name", "repo: shop", "repo must look like owner/name, got 'shop'"},
		{"repo a number", "repo: 12", "repo must look like owner/name, got 12"},
		{"nested repo on GitHub", "repo: a/b/c", "repo must look like owner/name, got 'a/b/c'"},
		{"GitLab repo with ..", "repo: a/../b\nforge: {type: gitlab, url: 'https://gitlab.com'}", "repo must look like group/project or group/subgroup/.../project, got 'a/../b'"},
		{"bot_prefix uppercase", "bot_prefix: Shop", "bot_prefix must be lowercase letters, digits and dashes, got 'Shop'"},
		{"bot_prefix yes (a boolean)", "bot_prefix: yes", "bot_prefix must be lowercase letters, digits and dashes, got 'True'"},
		{"bot_prefix leading dash", "bot_prefix: -x", "bot_prefix must be lowercase letters, digits and dashes, got '-x'"},
		{"large_diff_lines 0", "large_diff_lines: 0", "large_diff_lines must be a positive whole number, got 0"},
		{"large_diff_lines on", "large_diff_lines: on", "large_diff_lines must be a positive whole number, got True"},
		{"large_diff_lines text", "large_diff_lines: '1000'", "large_diff_lines must be a positive whole number, got '1000'"},
		{"large_diff_lines null", "large_diff_lines: null", "large_diff_lines must be a positive whole number, got None"},
		{"large_diff_lines float", "large_diff_lines: 10.5", "large_diff_lines must be a positive whole number, got 10.5"},
		{"schedule a list", "schedule: [1]", "schedule must be a mapping with every_minutes, got [1]"},
		{"schedule a number", "schedule: 3", "schedule must be a mapping with every_minutes, got 3"},
		{"schedule unknown keys", "schedule: {every_minutes: 3, zeta: 1, alpha: 2}", "schedule has an unknown key 'alpha' (only every_minutes)"},
		{"every_minutes 7", "schedule: {every_minutes: 7}", "schedule.every_minutes must be one of 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60, got 7"},
		{"every_minutes true", "schedule: {every_minutes: true}", "schedule.every_minutes must be one of 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60, got True"},
		{"every_minutes text", "schedule: {every_minutes: '5'}", "schedule.every_minutes must be one of 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60, got '5'"},
		{"every_minutes float", "schedule: {every_minutes: 5.0}", "schedule.every_minutes must be one of 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60, got 5.0"},
		{"lock_timeout_hours 169", "lock_timeout_hours: 169", "lock_timeout_hours must be a whole number of hours from 1 to 168, or 0 to turn the check off, got 169"},
		{"lock_timeout_hours -1", "lock_timeout_hours: -1", "lock_timeout_hours must be a whole number of hours from 1 to 168, or 0 to turn the check off, got -1"},
		{"lock_timeout_hours off", "lock_timeout_hours: off", "lock_timeout_hours must be a whole number of hours from 1 to 168, or 0 to turn the check off, got False"},
		{"owner_language with a digit", "owner_language: French2", "owner_language must be a language name (letters, spaces, apostrophes and dashes, 40 characters at most), got 'French2'"},
		{"owner_language too long", "owner_language: " + strings.Repeat("a", 41), "owner_language must be a language name (letters, spaces, apostrophes and dashes, 40 characters at most), got '" + strings.Repeat("a", 41) + "'"},
		{"owner_language a number", "owner_language: 12", "owner_language must be a language name (letters, spaces, apostrophes and dashes, 40 characters at most), got 12"},
		{"owner_language two dashes", "owner_language: fr--be", "owner_language must be a language name (letters, spaces, apostrophes and dashes, 40 characters at most), got 'fr--be'"},
		{"forge a string", "forge: gitlab", "forge must be a mapping with type and url, got 'gitlab'"},
		{"forge unknown keys", "forge: {type: github, token: x, api: y}", "forge has an unknown key 'api' (only type and url)"},
		{"forge type unknown", "forge: {type: bitbucket}", "forge.type 'bitbucket' is not supported (supported: github, gitlab)"},
		{"forge type a number", "forge: {type: 3}", "forge.type 3 is not supported (supported: github, gitlab)"},
		{"GitLab without url", "forge: {type: gitlab}", "forge.url is required for gitlab: https://<host>[:<port>][/<path>]"},
		{"GitLab url over http with a slash", "forge: {type: gitlab, url: 'http://gitlab.com/'}", "forge.url 'http://gitlab.com/' is not supported for gitlab (expected https://<host>[:<port>][/<path>], with no trailing /, user, query or fragment)"},
		{"GitLab port out of range", "forge: {type: gitlab, url: 'https://gitlab.com:70000'}", "forge.url 'https://gitlab.com:70000' is not supported for gitlab (expected https://<host>[:<port>][/<path>], with no trailing /, user, query or fragment)"},
		{"GitHub on another url", "forge: {type: github, url: 'https://github.example.com'}", "forge.url 'https://github.example.com' is not supported for github (supported: https://github.com)"},
		{"roles a list", "roles: [dev]", "roles must be a mapping of role names, got ['dev']"},
		{"roles.foreman", "roles: {foreman: {model: x}}", "roles.foreman cannot be set: the foreman is created by hand in Orca and starts no workers"},
		{"unknown role", "roles: {qa: {model: x}}", "roles has an unknown role 'qa' (roles: " + roles + ")"},
		{"role a number", "roles: {1: {model: x}}", "roles has an unknown role 1 (roles: " + roles + ")"},
		{"role a string", "roles: {dev: opus}", "roles.dev must be a mapping with agent, model or workers, got 'opus'"},
		{"role unknown key", "roles: {dev: {model: x, effort: high}}", "roles.dev has an unknown key 'effort' (only agent, model and workers)"},
		{"role model with a space", "roles: {dev: {model: 'x y'}}", "roles.dev.model " + name + ", got 'x y'"},
		{"role agent a number", "roles: {dev: {agent: 5}}", "roles.dev.agent " + name + ", got 5"},
		{"role agent null", "roles: {dev: {agent: }}", "roles.dev.agent " + name + ", got None"},
		{"workers a string", "roles: {dev: {workers: codex}}", "roles.dev.workers must be a mapping with agent or model, got 'codex'"},
		{"workers unknown key", "roles: {dev: {workers: {effort: x}}}", "roles.dev.workers has an unknown key 'effort' (only agent and model)"},
		{"paths.tests a mapping", "paths: {tests: {go: x}}", "paths.tests must be a folder or a list of patterns, got {'go': 'x'}"},
		{"paths.tests an empty list", "paths: {tests: []}", "paths.tests is an empty list: list at least one folder or pattern"},
		{"paths.tests a number in the list", "paths: {tests: [tests/, 5]}", "paths.tests has a pattern factory-guard cannot use, 5: it is not text"},
		{"paths.tests a list in the list", "paths: {tests: [[tests/]]}", "paths.tests has a pattern factory-guard cannot use, ['tests/']: it is not text"},
		{"paths.tests null in the list", "paths: {tests: [tests/, null]}", "paths.tests has a pattern factory-guard cannot use, None: it is not text"},
		{"paths.tests an empty pattern", "paths: {tests: ['']}", "paths.tests has a pattern factory-guard cannot use, '': it is empty"},
		{"paths.tests an absolute pattern", "paths: {tests: [/tests/]}", "paths.tests has a pattern factory-guard cannot use, '/tests/': it starts with /"},
		{"paths.tests a tab", `paths: {tests: ["a\tb"]}`, "paths.tests has a pattern factory-guard cannot use, 'a\\tb': it holds a control character"},
		{"paths.tests two lines", "paths:\n  tests:\n    - |\n      a\n      b", "paths.tests has a pattern factory-guard cannot use, 'a\\nb\\n': it holds a control character"},
		{"paths.tests a class", "paths: {tests: ['[ab]_test.go']}", "paths.tests has a pattern factory-guard cannot use, '[ab]_test.go': it holds [ ] { } or \\ (only * ? and ** are special)"},
		{"paths.tests braces", "paths: {tests: ['{a,b}_test.go']}", "paths.tests has a pattern factory-guard cannot use, '{a,b}_test.go': it holds [ ] { } or \\ (only * ? and ** are special)"},
		{"paths.tests a backslash", `paths: {tests: ['a\_test.go']}`, "paths.tests has a pattern factory-guard cannot use, 'a\\\\_test.go': it holds [ ] { } or \\ (only * ? and ** are special)"},
		{"paths.tests every path", "paths: {tests: [tests/, '**']}", "paths.tests has a pattern factory-guard cannot use, '**': it matches every path: it needs a character other than * ? and /"},
		{"paths.tests every file", "paths: {tests: ['**/*']}", "paths.tests has a pattern factory-guard cannot use, '**/*': it matches every path: it needs a character other than * ? and /"},
		{"paths.tests an empty folder name", "paths: {tests: ['a//b']}", "paths.tests has a pattern factory-guard cannot use, 'a//b': it has an empty folder name (//)"},
		{"paths.tests two slashes at the end", "paths: {tests: ['a//']}", "paths.tests has a pattern factory-guard cannot use, 'a//': it has an empty folder name (//)"},
		{"paths.tests ** in a name", "paths: {tests: ['a/**_test.go']}", "paths.tests has a pattern factory-guard cannot use, 'a/**_test.go': ** must be a whole folder name, as in **/x or x/**"},
		{"workers model with a leading dash", "roles: {dev: {workers: {model: '-x'}}}", "roles.dev.workers.model " + name + ", got '-x'"},
	} {
		t.Run(c.name, func(t *testing.T) {
			text, msg := minimal+c.extra+"\n", c.msg
			if c.name == "no field" {
				text, msg = "{}\n", "missing repo, product, owner, language, agent, model"
			}
			dir := writeProfile(t, text)
			file := filepath.Join(dir, ".factory", "project.yaml")
			_, err := Load(file, &Kit{Dir: kitDir(t)})
			want := "render: " + file + ": " + msg
			if err == nil || err.Error() != want {
				t.Errorf("got  %v\nwant %s", err, want)
			}
		})
	}
}

func TestAMissingProfileSaysWhatToCopy(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".factory", "project.yaml")
	_, err := Load(file, &Kit{Dir: kitDir(t)})
	want := "render: " + file + " not found. Copy templates/.factory/project.yaml into the repo and fill it in."
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

// commands.test is checked when rendering (render.py's variables()), not by --print-home.
func TestCommandsTestIsRequiredToRender(t *testing.T) {
	dir := writeProfile(t, strings.Replace(minimal, "  test: npm test\n", "  test: ''\n", 1))
	kit := &Kit{Dir: kitDir(t)}
	p, err := Load(filepath.Join(dir, ".factory", "project.yaml"), kit)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "home")
	_, err = kit.Render(p, Options{Project: dir, Out: out, Kit: "/k"})
	if err == nil || err.Error() != "render: commands.test is required: the squad works test-first" {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("the home was created")
	}
}

// A role folder added to squad/bots/ is a role: roles accepts it, its message lists it.
func TestRolesAreTheKitsBotFolders(t *testing.T) {
	kit := t.TempDir()
	for _, b := range []string{"foreman", "dev", "qa"} {
		if err := os.MkdirAll(filepath.Join(kit, "squad", "bots", b), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dir := writeProfile(t, minimal+"roles: {qa: {model: x}}\n")
	if _, err := Load(filepath.Join(dir, ".factory", "project.yaml"), &Kit{Dir: kit}); err != nil {
		t.Errorf("roles.qa refused: %v", err)
	}
	dir = writeProfile(t, minimal+"roles: {po: {model: x}}\n")
	_, err := Load(filepath.Join(dir, ".factory", "project.yaml"), &Kit{Dir: kit})
	if err == nil || !strings.HasSuffix(err.Error(), "roles has an unknown role 'po' (roles: dev, qa)") {
		t.Errorf("got %v", err)
	}
}

// Policy checks: skip_for_owner_topics only on product-go-no-go, only a boolean, never both ways.
func TestPolicyOwnerTopicsIsChecked(t *testing.T) {
	tpl, err := os.ReadFile(filepath.Join(kitDir(t), "templates", ".factory", "policy.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	policy := string(tpl)
	on := strings.Replace(policy, "# skip_for_owner_topics: true", "skip_for_owner_topics: true", 1)
	for _, c := range []struct{ name, policy, msg string }{
		{"on another rule", strings.Replace(policy, "  - id: release\n", "  - id: release\n    skip_for_owner_topics: true\n", 1),
			"policy.yaml: skip_for_owner_topics is only allowed on the rule product-go-no-go, found on 'release' in 'always'"},
		{"not a boolean", strings.Replace(policy, "# skip_for_owner_topics: true", "skip_for_owner_topics: 'yes'", 1),
			"policy.yaml: skip_for_owner_topics must be true or false, got 'yes'"},
		{"on and off", on + "\nmore:\n  - id: product-go-no-go\n    skip_for_owner_topics: false\n",
			"policy.yaml: skip_for_owner_topics is set both on and off on two product-go-no-go rules: keep one"},
		{"an unknown placeholder", policy + "\nnote: {{nope}}\n", "policy.yaml: unknown placeholder {{nope}}"},
		{"no longer parses once filled", policy + "\nnote: [{{repo}}\n", "policy.yaml does not parse once filled: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := writeProfile(t, minimal)
			if err := os.WriteFile(filepath.Join(dir, ".factory", "policy.yaml"), []byte(c.policy), 0o644); err != nil {
				t.Fatal(err)
			}
			kit := &Kit{Dir: kitDir(t)}
			p, err := Load(filepath.Join(dir, ".factory", "project.yaml"), kit)
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "home")
			_, err = kit.Render(p, Options{Project: dir, Out: out, Kit: "/k"})
			if err == nil || !strings.HasPrefix(err.Error(), "render: "+c.msg) {
				t.Errorf("got  %v\nwant render: %s", err, c.msg)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("the home was created")
			}
		})
	}
}
