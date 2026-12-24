package install

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The install without Python (#103), one test per acceptance criterion of
// specs/103-install-without-python.md; criterion 4 is in internal/cli.

// toolbox is a folder of links to the tools the kit's shell may use, without python: alone on
// PATH, it is a server that has no Python. without names tools to leave out.
func toolbox(t *testing.T, without ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "tools")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"awk", "bash", "cat", "chmod", "cut", "env", "git", "grep", "head", "jq", "mkdir", "mktemp", "mv", "rm", "sed", "sort", "tail", "touch", "tr", "wc"} {
		if strings.Contains(" "+strings.Join(without, " ")+" ", " "+tool+" ") {
			continue
		}
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatalf("%s is needed by this test: %v", tool, err)
		}
		if err := os.Symlink(p, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

// --- criterion 1 -----------------------------------------------------------------------------

func TestBootstrapAsksForNoPython(t *testing.T) {
	bs := strings.ReplaceAll(read(t, "install/bootstrap.sh"), "\\\n", " ")
	var installs []string
	for _, l := range strings.Split(bs, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		for _, m := range regexp.MustCompile(`\bapt(?:-get)?\b[^;&|]*?\binstall\b([^;&|>]*)`).FindAllStringSubmatch(l, -1) {
			installs = append(installs, m[1])
		}
	}
	t.Run("AC1 — no package starts with python", func(t *testing.T) {
		if len(installs) == 0 {
			t.Fatal("install/bootstrap.sh has no apt-get install line")
		}
		for _, l := range installs {
			for _, p := range strings.Fields(l) {
				if strings.HasPrefix(strings.Trim(p, `"'`), "python") {
					t.Errorf("the bootstrap installs %s (apt-get install%s)", p, l)
				}
			}
		}
	})
	t.Run("AC1 — the System packages line keeps the others", func(t *testing.T) {
		i := strings.Index(bs, `log "System packages"`)
		if i < 0 {
			t.Fatal(`install/bootstrap.sh has no log "System packages" step`)
		}
		line := regexp.MustCompile(`(?m)^apt-get install.*$`).FindString(bs[i:])
		if want := "ca-certificates curl git jq unzip gnupg build-essential $EXTRA_APT"; !strings.Contains(strings.Join(strings.Fields(line), " "), want) {
			t.Errorf("the System packages line is\n  %s\nexpected it to hold\n  %s", line, want)
		}
	})
}

// --- criteria 2 and 3 ------------------------------------------------------------------------

const (
	goodTok  = `{"scopes": ["api", "write_repository"]}`
	goodProj = `{"permissions": {"project_access": {"access_level": 30}, "group_access": null}}`

	// The advice of glab-login.sh, whole, in the words it had before #103.
	warnU     = "⚠️  Could not read this token's scopes: check by hand that it has api and write_repository only."
	warnP     = "⚠️  This token cannot push to grp/proj, or the check failed: it needs the Developer role on the project (or higher). Give the project access token or the bot account that role, then run this script again. See docs/manual-setup.md#on-gitlab."
	signedIn  = "✅ GitLab signed in: gitlab.com."
	typedTok  = "tok_SECRET"
	noPyProbe = `command -v python || command -v python3`
)

func warnL(x string) string {
	return "⚠️  This token lacks " + x + ": the bots need api and write_repository. Make a new token with both, then run this script again."
}

func warnE(x string) string {
	return "⚠️  This token has scopes the squad does not need: " + x + ". Make a new token with api and write_repository only, then run this script again."
}

// answer is what the stub glab answers to an api call: its stdout and its exit code.
type answer struct {
	out string
	rc  int
}

// login is a run of glab-login.sh without Python: its result and what the stubs of glab and jq
// recorded (arguments and environment together; what glab auth login and jq read on stdin).
type login struct {
	result
	glab, jq, loginStdin, jqStdin string
}

// loginNoPython runs glab-login.sh grp/proj with the token tok_SECRET typed, no Python on PATH,
// a stub glab that signs in and gives the two answers, and a stub jq that records its call then
// runs the real one (no jq at all when noJq). The answers are in files, so that the stubs' own
// environment never holds them.
func loginNoPython(t *testing.T, tok, proj answer, noJq bool) login {
	t.Helper()
	d := t.TempDir()
	tools := toolbox(t, "jq")
	bin := filepath.Join(d, "bin")
	writeFile(t, filepath.Join(d, "tok.out"), tok.out, 0o644)
	writeFile(t, filepath.Join(d, "proj.out"), proj.out, 0o644)
	writeFile(t, filepath.Join(bin, "glab"), fmt.Sprintf(`#!/usr/bin/env bash
{ printf '%%s\n' "$@"; env; } >> "$D/glab.rec"
case "$*" in
  "auth login "*) cat > "$D/login.stdin" ;;
  *personal_access_tokens/self) cat "$D/tok.out"; exit %d ;;
  *api/v4/projects/*) cat "$D/proj.out"; exit %d ;;
esac
`, tok.rc, proj.rc), 0o755)
	if !noJq {
		real, err := exec.LookPath("jq")
		if err != nil {
			t.Fatalf("jq is needed by this test: %v", err)
		}
		writeFile(t, filepath.Join(bin, "jq"), fmt.Sprintf(`#!/usr/bin/env bash
{ printf '%%s\n' "$@"; env; } >> "$D/jq.rec"
in="$(mktemp "$D/in.XXXXXX")"
cat > "$in"
cat "$in" >> "$D/jq.stdin"
exec %q "$@" < "$in"
`, real), 0o755)
	}
	env := []string{"PATH=" + bin + ":" + tools, "D=" + d, "HOME=" + filepath.Join(d, "home")}
	if err := os.MkdirAll(filepath.Join(d, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := run(t, d, "", env, "-c", noPyProbe); r.rc == 0 {
		t.Fatalf("this test's PATH has a Python: %s", r.out)
	}
	l := login{result: run(t, d, typedTok+"\n", env, filepath.Join(kit, "install", "glab-login.sh"), "grp/proj")}
	rec := func(name string) string { b, _ := os.ReadFile(filepath.Join(d, name)); return string(b) }
	l.glab, l.jq, l.loginStdin, l.jqStdin = rec("glab.rec"), rec("jq.rec"), rec("login.stdin"), rec("jq.stdin")
	return l
}

// expectAdvice checks that the run exits 0, prints exactly the ⚠️ lines want, in order, and ends
// with the ✅ line.
func expectAdvice(t *testing.T, l login, want ...string) {
	t.Helper()
	if l.rc != 0 {
		t.Errorf("exit %d, want 0", l.rc)
	}
	if !strings.HasSuffix(l.out, "\n"+signedIn+"\n") {
		t.Errorf("stdout does not end with the line %q:\n%s", signedIn, l.out)
	}
	var got []string
	for _, line := range strings.Split(l.out, "\n") {
		if strings.Contains(line, "⚠️") {
			got = append(got, line)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the ⚠️ lines are\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func cut(s string) string { return s[:strings.LastIndex(s, "}")] }

func TestGlabLoginGivesTheSameAdviceWithoutPython(t *testing.T) {
	type row struct {
		name string
		a    answer
		want []string
	}
	check := func(t *testing.T, about string, rows []row, one func(answer) (tok, proj answer)) {
		for _, r := range rows {
			t.Run("AC2 — "+about+" "+r.name, func(t *testing.T) {
				tok, proj := one(r.a)
				l := loginNoPython(t, tok, proj, false)
				expectAdvice(t, l, r.want...)
				if l.errOut != "" {
					t.Errorf("stderr is not empty: %q", l.errOut)
				}
			})
		}
	}

	U, P := []string{warnU}, []string{warnP}
	tok := []row{
		{"glab exits 1", answer{"", 1}, U},
		{"glab exits 1 with a good answer", answer{goodTok, 1}, U},
		{"empty", answer{"", 0}, U},
		{"blanks", answer{" \n\t ", 0}, U},
		{"not json", answer{"not json", 0}, U},
		{"cut before its last brace", answer{cut(goodTok), 0}, U},
		{"a good answer twice", answer{goodTok + goodTok, 0}, U},
		{"a good answer twice on two lines", answer{goodTok + "\n" + goodTok, 0}, U},
		{"a good answer followed by x", answer{goodTok + " x", 0}, U},
	}
	for _, v := range []string{`null`, `[]`, `"api"`, `5`, `{}`} {
		tok = append(tok, row{"is " + v, answer{v, 0}, U})
	}
	scopes := func(want []string, values ...string) {
		for _, v := range values {
			tok = append(tok, row{"scopes " + v, answer{`{"scopes": ` + v + `}`, 0}, want})
		}
	}
	scopes(U, `null`, `"api"`, `{"api": 1}`, `["api", 1]`, `["api", null]`)
	scopes([]string{warnL("api, write_repository")}, `[]`, `["read_api", "read_repository"]`)
	scopes([]string{warnL("write_repository")}, `["api"]`)
	scopes([]string{warnL("api")}, `["write_repository"]`)
	scopes(nil, `["api", "write_repository"]`, `["api", "write_repository", "read_api"]`, `["api", "write_repository", "read_repository"]`,
		`["api", "read_api", "read_repository", "write_repository"]`)
	scopes([]string{warnE("sudo, read_user, sudo")}, `["sudo", "api", "read_user", "write_repository", "sudo"]`)
	scopes([]string{warnL("api"), warnE("API")}, `["API", "write_repository"]`)
	check(t, "token", tok, func(a answer) (answer, answer) { return a, answer{goodProj, 0} })

	proj := []row{
		{"glab exits 1", answer{"", 1}, P},
		{"glab exits 1 with a good answer", answer{goodProj, 1}, P},
		{"empty", answer{"", 0}, P},
		{"not json", answer{"not json", 0}, P},
		{"cut before its last brace", answer{cut(goodProj), 0}, P},
		{"a good answer twice", answer{goodProj + goodProj, 0}, P},
		{"a good answer twice on two lines", answer{goodProj + "\n" + goodProj, 0}, P},
		{"a good answer followed by x", answer{goodProj + " x", 0}, P},
	}
	for _, v := range []string{`null`, `[]`, `"x"`, `{}`} {
		proj = append(proj, row{"is " + v, answer{v, 0}, P})
	}
	for _, v := range []string{`null`, `[]`, `[1]`, `"x"`, `{}`} {
		proj = append(proj, row{"permissions " + v, answer{`{"permissions": ` + v + `}`, 0}, P})
	}
	access := func(want []string, name, project, group string) {
		proj = append(proj, row{name, answer{`{"permissions": {"project_access": ` + project + `, "group_access": ` + group + `}}`, 0}, want})
	}
	level := func(v string) string { return `{"access_level": ` + v + `}` }
	access(P, "both accesses null", `null`, `null`)
	access(P, "access_level missing", `{"notification_level": 3}`, `null`)
	access(P, "access_level null", level(`null`), `null`)
	for _, v := range []string{`29`, `0`, `-5`, `"30"`, `true`, `30.0`, `30.5`, `3e1`} {
		access(P, "only level, of the project, "+v, level(v), `null`)
		access(P, "only level, of the group, "+v, `null`, level(v))
	}
	access(P, "project 20 and group 50.0", level(`20`), level(`50.0`))
	access(nil, "project 30", level(`30`), `null`)
	access(nil, "project 20 and group 30", level(`20`), level(`30`))
	access(nil, "project null and group 40", `null`, level(`40`))
	access(nil, `project 40 and group access "x"`, level(`40`), `"x"`)
	access(nil, `project 40 and group level "x"`, level(`40`), level(`"x"`))
	access(nil, "project access [30], a list, and group 40", `[30]`, level(`40`))
	check(t, "project", proj, func(a answer) (answer, answer) { return answer{goodTok, 0}, a })

	t.Run("AC2 — neither Python nor jq", func(t *testing.T) {
		expectAdvice(t, loginNoPython(t, answer{goodTok, 0}, answer{goodProj, 0}, true), warnU, warnP)
	})
}

func TestGlabLoginKeepsTheTokenHiddenFromJq(t *testing.T) {
	const x = `, "x": "` + typedTok + `"}`
	tok, proj := cut(goodTok)+x, cut(goodProj)+x
	lacks := `{"scopes": ["sudo"]` + x
	for _, c := range []struct {
		name, tok, proj string
		want            []string
	}{
		{"good answers", tok, proj, nil},
		{"answers that call for advice", lacks, `{"permissions": {}` + x, []string{warnL("api, write_repository"), warnE("sudo"), warnP}},
		{"answers cut before the last brace", cut(tok), cut(proj), []string{warnU, warnP}},
		{"answers cut inside the token's field", strings.TrimSuffix(tok, `"}`), strings.TrimSuffix(proj, `"}`), []string{warnU, warnP}},
		{"answers followed by x", tok + " x", proj + " x", []string{warnU, warnP}},
		{"answers twice", tok + tok, proj + proj, []string{warnU, warnP}},
		{"answers that are the token alone", typedTok, typedTok, []string{warnU, warnP}},
		{"answers that are the token as a string", `"` + typedTok + `"`, `"` + typedTok + `"`, []string{warnU, warnP}},
	} {
		t.Run("AC3 — "+c.name, func(t *testing.T) {
			l := loginNoPython(t, answer{c.tok, 0}, answer{c.proj, 0}, false)
			expectAdvice(t, l, c.want...)
			if l.loginStdin != typedTok {
				t.Errorf("glab auth login read %q on stdin, want exactly %q", l.loginStdin, typedTok)
			}
			// Not a vacuous pass: both stubs ran, and jq was handed both answers.
			if !strings.Contains(l.glab, "personal_access_tokens/self") || !strings.Contains(l.glab, "api/v4/projects/") {
				t.Errorf("the stub glab did not get both api calls; it recorded:\n%s", l.glab)
			}
			if l.jq == "" {
				t.Error("glab-login.sh never called jq")
			}
			if !strings.Contains(l.jqStdin, c.tok) || !strings.Contains(l.jqStdin, c.proj) {
				t.Errorf("jq did not read both of GitLab's answers on its stdin; it read %q", l.jqStdin)
			}
			for where, text := range map[string]string{"glab's arguments or environment": l.glab, "jq's arguments or environment": l.jq, "stdout": l.out, "stderr": l.errOut} {
				if strings.Contains(text, typedTok) {
					t.Errorf("the token is in %s", where)
				}
			}
		})
	}
}

// --- criterion 6 -----------------------------------------------------------------------------

const modelSource = "templates/.factory/project.yaml"

// modelPlaces is where the kit writes its default model; the first is the reference.
var modelPlaces = []struct {
	file, what string
	value      *regexp.Regexp // its group is the model
}{
	{modelSource, "model:", regexp.MustCompile(`(?m)^model:[ \t]*["']?([^\s"'#]+)`)},
	{"install/bootstrap.sh", "SQUAD_MODEL's default", regexp.MustCompile(`(?m)^SQUAD_MODEL="?\$\{SQUAD_MODEL:-([^}"\s]+)\}`)},
	{"install/bootstrap.sh", "the header comment's default", regexp.MustCompile(`(?m)^#[ \t]+SQUAD_MODEL\b.*\(default:[ \t]*([^)\s]+)\)`)},
	{"examples/la-douloureuse/.factory/project.yaml", "model:", regexp.MustCompile(`(?m)^model:[ \t]*["']?([^\s"'#]+)`)},
}

// modelFindings is what does not hold in the kit at root: each place gives one model, the
// template's.
func modelFindings(root string) []string {
	var bad []string
	models := make([]string, len(modelPlaces))
	for i, p := range modelPlaces {
		b, err := os.ReadFile(filepath.Join(root, p.file))
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %s cannot be read: %v", p.file, p.what, err))
			continue
		}
		m := p.value.FindAllStringSubmatch(string(b), -1)
		if len(m) != 1 {
			bad = append(bad, fmt.Sprintf("%s: %s found %d times, expected once", p.file, p.what, len(m)))
			continue
		}
		models[i] = m[0][1]
	}
	for i, p := range modelPlaces[1:] {
		if m := models[i+1]; m != "" && models[0] != "" && m != models[0] {
			bad = append(bad, fmt.Sprintf("%s: %s is %s, but %s has model: %s", p.file, p.what, m, modelSource, models[0]))
		}
	}
	return bad
}

func TestOneDefaultModel(t *testing.T) {
	t.Run("AC6 — the four are equal", func(t *testing.T) {
		if bad := modelFindings(kit); len(bad) > 0 {
			t.Error(strings.Join(bad, "\n"))
		}
	})
	// edited is a copy of the files of modelPlaces where place i has its model replaced by
	// to(line, model); it returns the copy and the model that was there.
	edited := func(t *testing.T, i int, to func(line, model string) string) (string, string) {
		t.Helper()
		root := t.TempDir()
		for _, p := range modelPlaces {
			writeFile(t, filepath.Join(root, p.file), read(t, p.file), 0o644)
		}
		if bad := modelFindings(root); len(bad) > 0 {
			t.Fatalf("the check already fails before the change:\n%s", strings.Join(bad, "\n"))
		}
		p := modelPlaces[i]
		text := read(t, p.file)
		at := p.value.FindStringSubmatchIndex(text)
		line, model := text[at[0]:at[1]], text[at[2]:at[3]]
		writeFile(t, filepath.Join(root, p.file), text[:at[0]]+to(line, model)+text[at[1]:], 0o644)
		return root, model
	}
	for i, p := range modelPlaces {
		t.Run(fmt.Sprintf("AC6 — changed in %s, %s", filepath.Dir(p.file), p.what), func(t *testing.T) {
			root, model := edited(t, i, func(line, model string) string { return strings.Replace(line, model, "claude-other-1", 1) })
			bad := modelFindings(root)
			want := 1
			if i == 0 {
				want = len(modelPlaces) - 1 // the reference changed: the three others differ from it
			}
			if len(bad) != want {
				t.Fatalf("%d findings, want %d: %q", len(bad), want, bad)
			}
			for _, b := range bad {
				if !strings.Contains(b, p.file) || !strings.Contains(b, model) || !strings.Contains(b, "claude-other-1") {
					t.Errorf("the finding does not name %s, %s and claude-other-1: %s", p.file, model, b)
				}
			}
		})
		t.Run(fmt.Sprintf("AC6 — not found in %s, %s", filepath.Dir(p.file), p.what), func(t *testing.T) {
			root, _ := edited(t, i, func(string, string) string { return "" })
			if bad := modelFindings(root); len(bad) != 1 || !strings.Contains(bad[0], p.file) || !strings.Contains(bad[0], "found 0 times") {
				t.Errorf("a value that is gone gives %q, want one finding naming %s", bad, p.file)
			}
		})
	}
}
