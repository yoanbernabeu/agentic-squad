package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// applyWorld is a server with the profile rendered into ~/.squad and the given bots in Orca.
func applyWorld(t *testing.T, extra string, bots ...string) *world {
	t.Helper()
	w := newWorld(t)
	out := filepath.Join(w.home(), ".squad")
	renderedHome(t, profile+extra, out)
	w.setenv("SQUAD_HOME", out)
	w.setenv("ORCA_BOTS_DIR", filepath.Join(w.home(), "bots"))
	for _, b := range bots {
		writeFile(t, filepath.Join(w.home(), "bots", b, "SOUL.md"), "old\n")
	}
	return w
}

func labelsOf(t *testing.T, home string) [][3]string {
	t.Helper()
	l, err := readLabels(filepath.Join(home, "labels.yaml"))
	must(t, err)
	return l
}

var allRoles = []string{"dev", "discovery", "gatekeeper", "po", "release", "review", "spec", "spec-review", "tests"}

// Every existing bot gets its SOUL.md, in bots/* order; every label is created through the
// forge helper (gh label create ... --force), in labels.yaml's order; the board is refreshed.
func TestApplyInstallsTheSoulsAndTheLabels(t *testing.T) {
	w := applyWorld(t, "", append([]string{"foreman"}, allRoles...)...)
	home := w.env["SQUAD_HOME"]
	rc := Apply(w.sys(), "/kit")
	if rc != 0 || w.stderr.Len() != 0 {
		t.Fatalf("rc %d, stderr %q", rc, w.stderr.String())
	}
	var want []string
	for _, b := range []string{"dev", "discovery", "foreman", "gatekeeper", "po", "release", "review", "spec", "spec-review", "tests"} {
		want = append(want, "✅ SOUL installed: "+b)
		if got, soul := readFile(t, filepath.Join(w.home(), "bots", b, "SOUL.md")), readFile(t, filepath.Join(home, "bots", b, "SOUL.md")); got != soul {
			t.Errorf("%s: SOUL.md not installed", b)
		}
	}
	var gh []string
	for _, l := range labelsOf(t, home) {
		want = append(want, "🏷️  label: "+l[0])
		gh = append(gh, fmt.Sprintf("gh label create %s -R acme/shop --color %s --description %s --force", l[0], l[1], l[2]))
	}
	want = append(want, "Squad applied to acme/shop.")
	if got := w.lines(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("stdout:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := w.run.called("gh "); strings.Join(got, "\n") != strings.Join(gh, "\n") {
		t.Errorf("gh calls:\n%s", strings.Join(got, "\n"))
	}
	if got := w.run.called("/kit/squad/board-web.sh"); len(got) != 1 || got[0] != "/kit/squad/board-web.sh refresh" {
		t.Errorf("board-web calls: %q", got)
	}
	if got := w.run.called("orca-ide"); len(got) != 0 {
		t.Errorf("an unprefixed squad called Orca: %q", got)
	}
}

// Bots that do not exist yet are listed, exit 2: the rest is applied.
func TestApplyListsTheBotsToCreate(t *testing.T) {
	w := applyWorld(t, "", "dev", "po")
	rc := Apply(w.sys(), "/kit")
	lines := w.lines()
	if rc != 2 || lines[0] != "✅ SOUL installed: dev" || lines[1] != "✅ SOUL installed: po" {
		t.Fatalf("rc %d, stdout %q", rc, lines)
	}
	if last := lines[len(lines)-1]; last != "⏳ bots to create first: discovery foreman gatekeeper release review spec spec-review tests" {
		t.Errorf("last line %q", last)
	}
	if len(w.run.called("gh label create")) == 0 {
		t.Error("labels not created")
	}
}

// The home defaults to ~/.squad and the bots to ~/.orca/bots.
func TestApplyDefaults(t *testing.T) {
	w := newWorld(t)
	renderedHome(t, profile, filepath.Join(w.home(), ".squad"))
	writeFile(t, filepath.Join(w.home(), ".orca", "bots", "dev", "SOUL.md"), "old\n")
	rc := Apply(w.sys(), "/kit")
	if rc != 2 || w.lines()[0] != "✅ SOUL installed: dev" {
		t.Fatalf("rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
	}
}

// Nothing rendered, or no forge helper: exit 1, nothing installed, no forge call.
func TestApplyNeedsARender(t *testing.T) {
	w := newWorld(t)
	w.setenv("SQUAD_HOME", filepath.Join(w.home(), "none"))
	if rc := Apply(w.sys(), "/kit"); rc != 1 || w.stderr.String() != "apply.sh: nothing rendered in "+w.env["SQUAD_HOME"]+", run render.sh first\n" {
		t.Errorf("rc %d, stderr %q", rc, w.stderr.String())
	}
	w = applyWorld(t, "", "dev")
	must(t, os.Remove(filepath.Join(w.env["SQUAD_HOME"], "forge.py")))
	rc := Apply(w.sys(), "/kit")
	if rc != 1 || w.stderr.String() != "apply.sh: no forge.py in "+w.env["SQUAD_HOME"]+" (the forge helper), run render.sh first\n" {
		t.Errorf("rc %d, stderr %q", rc, w.stderr.String())
	}
	if readFile(t, filepath.Join(w.home(), "bots", "dev", "SOUL.md")) != "old\n" || len(w.run.calls) != 0 {
		t.Errorf("something was done: %q", w.run.calls)
	}
}

// A label the forge refuses stops the apply with the forge helper's exit code: no board refresh,
// no "applied" line.
func TestApplyStopsOnALabelTheForgeRefuses(t *testing.T) {
	w := applyWorld(t, "", "dev")
	w.fail("gh label create", "HTTP 403\n", 1)
	rc := Apply(w.sys(), "/kit")
	if rc == 0 || len(w.run.called("gh label create")) != 1 || len(w.run.called("/kit/squad/board-web.sh")) != 0 {
		t.Fatalf("rc %d, calls %q", rc, w.run.calls)
	}
	if strings.Contains(w.stdout.String(), "label:") || strings.Contains(w.stdout.String(), "Squad applied") {
		t.Errorf("stdout %q", w.stdout.String())
	}
}

// A web board that cannot be refreshed is a warning, not a failure.
func TestApplyWarnsWhenTheBoardIsNotRefreshed(t *testing.T) {
	w := applyWorld(t, "", append([]string{"foreman"}, allRoles...)...)
	w.fail("/kit/squad/board-web.sh refresh", "board broke\n", 3)
	rc := Apply(w.sys(), "/kit")
	lines := w.lines()
	if rc != 0 || lines[len(lines)-2] != "⚠️  the web board was not refreshed (see above); the squad itself is applied" {
		t.Errorf("rc %d, stdout %q", rc, lines)
	}
}

// On GitLab the labels go through glab, the home's forge.json saying so.
func TestApplyCreatesTheLabelsOnTheSquadsForge(t *testing.T) {
	w := applyWorld(t, "forge: {type: gitlab, url: https://gitlab.example.com}\n", "dev")
	Apply(w.sys(), "/kit")
	if len(w.run.called("gh ")) != 0 || len(w.run.called("glab ")) == 0 {
		t.Errorf("calls %q", w.run.calls)
	}
}

const applyBots = `{"ok": true, "result": {"bots": [{"name": "ld-dev", "id": "b1"}, {"name": "ld-po", "id": "b2"}, {"name": "other-dev", "id": "b9"}]}}`

// baseName is the base name (without "ld: ") of the first rendered automation of a bot.
func baseName(t *testing.T, w *world, bot string) string {
	t.Helper()
	v, err := loadYAML(filepath.Join(w.env["SQUAD_HOME"], "automations.yaml"))
	must(t, err)
	for _, e := range v.(*pyyaml.Map).Get("automations").([]any) {
		a := e.(*pyyaml.Map)
		if a.Get("bot") == bot {
			return strings.TrimPrefix(a.Get("name").(string), "ld: ")
		}
	}
	t.Fatalf("no automation for %s", bot)
	return ""
}

// A prefixed squad's automations still under a base name are renamed (the oldest: numbers
// first, then the others by their text), the other same-bot copies removed; when the prefixed
// name is already there, every base-name copy is removed. Other squads' bots are not touched.
func TestApplyRenamesAPrefixedSquadsAutomations(t *testing.T) {
	w := applyWorld(t, "bot_prefix: ld\n", "ld-dev", "ld-po")
	dev, po := baseName(t, w, "ld-dev"), baseName(t, w, "ld-po")
	autos := fmt.Sprintf(`{"result": {"automations": [
		{"id": "a1", "name": %q, "createdAt": 30, "bot": {"botId": "b1"}},
		{"id": "a2", "name": %q, "createdAt": "2026-01-01", "bot": {"botId": "b1"}},
		{"id": "a3", "name": %q, "createdAt": 10, "bot": {"botId": "b1"}},
		{"id": "a4", "name": %q, "bot": {"botId": "b2"}},
		{"id": "a5", "name": %q, "createdAt": 1, "bot": {"botId": "b2"}},
		{"id": "a6", "name": %q, "createdAt": 1, "bot": {"botId": "b9"}}]}}`, dev, dev, dev, po, "ld: "+po, dev)
	w.answer("orca-ide bot list --json", applyBots)
	w.answer("orca-ide automations list --json", autos)
	rc := Apply(w.sys(), "/kit")
	if rc != 2 {
		t.Fatalf("rc %d, stderr %q", rc, w.stderr.String())
	}
	// In automations.yaml's order: the po's automation comes first.
	want := []string{
		"orca-ide automations remove a4",
		"orca-ide automations edit a3 --name ld: " + dev,
		"orca-ide automations remove a1",
		"orca-ide automations remove a2",
	}
	var got []string
	for _, c := range w.run.called("orca-ide automations ") {
		if c != "orca-ide automations list --json" {
			got = append(got, c)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Orca calls:\n%s", strings.Join(got, "\n"))
	}
	lines := w.lines()
	wantOut := []string{
		fmt.Sprintf("🗑️  duplicate automation removed: ld-po %q (a4)", po),
		fmt.Sprintf("🔁 automation renamed: ld-dev %q → %q", dev, "ld: "+dev),
		fmt.Sprintf("🗑️  duplicate automation removed: ld-dev %q (a1)", dev),
		fmt.Sprintf("🗑️  duplicate automation removed: ld-dev %q (a2)", dev),
	}
	if strings.Join(lines[:4], "\n") != strings.Join(wantOut, "\n") || lines[4] != "✅ SOUL installed: ld-dev" {
		t.Errorf("stdout:\n%s", strings.Join(lines, "\n"))
	}
}

// Orca that cannot be read, or answers what it should not: exit 4, nothing changed (no SOUL, no
// label, no rename).
func TestApplyFailsClosedWhenOrcaCannotBeRead(t *testing.T) {
	long := "line one\n" + strings.Repeat("x", 400)
	cases := []struct {
		name, bots, autos string
		botsRC, autosRC   int
		why               string
	}{
		{"bot list fails", "", applyBots, 1, 0, "orca-ide bot list: " + strings.ReplaceAll(long[:300], "\n", " ")},
		{"automations list fails", applyBots, "", 0, 2, "orca-ide automations list: boom"},
		{"bot list not JSON", "not json", "{}", 0, 0, "unexpected JSON"},
		{"no bots key", `{"ok": true}`, "{}", 0, 0, "unexpected JSON"},
		{"bots a non-empty object", `{"result": {"bots": {"a": 1}}}`, "{}", 0, 0, "unexpected JSON"},
		{"bots a number", `{"result": {"bots": 3}}`, "{}", 0, 0, "unexpected JSON"},
		{"a bot without name", `{"result": {"bots": [{"id": "b1"}]}}`, "{}", 0, 0, "unexpected JSON"},
		{"automations a non-empty string", applyBots, `{"result": {"automations": "x"}}`, 0, 0, "unexpected JSON"},
		{"an automation without bot", applyBots, `{"result": {"automations": [{"id": "a", "name": "n"}]}}`, 0, 0, "unexpected JSON"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := applyWorld(t, "bot_prefix: ld\n", "ld-dev")
			if c.botsRC != 0 {
				w.fail("orca-ide bot list --json", long, c.botsRC)
			} else {
				w.answer("orca-ide bot list --json", c.bots)
			}
			if c.autosRC != 0 {
				w.fail("orca-ide automations list --json", "boom", c.autosRC)
			} else {
				w.answer("orca-ide automations list --json", c.autos)
			}
			rc := Apply(w.sys(), "/kit")
			want := "apply.sh: cannot read the bots or automations from Orca (" + c.why + "). Nothing was changed.\n"
			if rc != 4 || w.stderr.String() != want || w.stdout.Len() != 0 {
				t.Errorf("rc %d, stderr %q, stdout %q", rc, w.stderr.String(), w.stdout.String())
			}
			if readFile(t, filepath.Join(w.home(), "bots", "ld-dev", "SOUL.md")) != "old\n" || len(w.run.called("gh")) != 0 || len(w.run.called("orca-ide automations edit")) != 0 {
				t.Error("something was changed")
			}
		})
	}
}

// Python's loops over Orca's lists: an empty object or string is no automation (the apply goes
// on), as it was for apply.sh.
func TestApplyTakesAnEmptyObjectForNoAutomation(t *testing.T) {
	for _, c := range [][2]string{{`{"result": {"bots": {}}}`, `{"result": {"automations": []}}`}, {applyBots, `{"result": {"automations": {}}}`}, {applyBots, `{"result": {"automations": ""}}`}} {
		w := applyWorld(t, "bot_prefix: ld\n", "ld-dev")
		w.answer("orca-ide bot list --json", c[0])
		w.answer("orca-ide automations list --json", c[1])
		if rc := Apply(w.sys(), "/kit"); rc != 2 || w.lines()[0] != "✅ SOUL installed: ld-dev" {
			t.Errorf("%s / %s: rc %d, stderr %q", c[0], c[1], rc, w.stderr.String())
		}
	}
}

// An automation id that is not a string, where the plan needs it: unexpected JSON, nothing done.
// Bot ids compare as Python does (1 == 1.0 == true).
func TestApplyPlanReadsOrcasJSONAsPythonDid(t *testing.T) {
	w := applyWorld(t, "bot_prefix: ld\n", "ld-dev")
	dev := baseName(t, w, "ld-dev")
	w.answer("orca-ide bot list --json", `{"result": {"bots": [{"name": "ld-dev", "id": 1}]}}`)
	w.answer("orca-ide automations list --json", fmt.Sprintf(`{"result": {"automations": [{"id": 7, "name": %q, "bot": {"botId": 1}}]}}`, dev))
	if rc := Apply(w.sys(), "/kit"); rc != 4 {
		t.Errorf("a numeric id to rename: rc %d", rc)
	}
	w.answer("orca-ide automations list --json", fmt.Sprintf(`{"result": {"automations": [{"id": "a1", "name": %q, "bot": {"botId": 1.0}}, {"id": "a2", "name": %q, "bot": {"botId": true}}]}}`, dev, dev))
	if rc := Apply(w.sys(), "/kit"); rc != 2 || len(w.run.called("orca-ide automations edit a1")) != 1 || len(w.run.called("orca-ide automations remove a2")) != 1 {
		t.Errorf("rc %d, calls %q", rc, w.run.calls)
	}
}

// An edit Orca refuses stops the apply with orca-ide's exit code.
func TestApplyStopsOnARenameOrcaRefuses(t *testing.T) {
	w := applyWorld(t, "bot_prefix: ld\n", "ld-dev")
	dev := baseName(t, w, "ld-dev")
	w.answer("orca-ide bot list --json", applyBots)
	w.answer("orca-ide automations list --json", fmt.Sprintf(`{"result": {"automations": [{"id": "a1", "name": %q, "bot": {"botId": "b1"}}]}}`, dev))
	w.fail("orca-ide automations edit", "cannot edit\n", 5)
	if rc := Apply(w.sys(), "/kit"); rc != 5 || w.stderr.String() != "cannot edit\n" || len(w.run.called("gh")) != 0 {
		t.Errorf("rc %d, stderr %q, calls %q", rc, w.stderr.String(), w.run.calls)
	}
}
