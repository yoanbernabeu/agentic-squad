package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	instBoth      = `{"ok": true, "result": {"agents": [{"id": "claude", "name": "Claude Code"}, {"id": "codex", "name": "Codex"}]}}`
	instClaude    = `{"ok": true, "result": {"agents": [{"id": "claude"}]}}`
	accOK         = `{"ok": true, "result": {"claude": {"accounts": [{"id": "c"}], "activeAccountId": "c"}, "codex": {"accounts": [{"id": "x"}], "activeAccountId": "x", "systemDefault": {"hasAuth": false}}, "rateLimits": {}}}`
	reviewOnCodex = "roles: {review: {agent: codex}}\n"

	okClaude   = "✅ agent claude: installed and signed in"
	okCodex    = "✅ agent codex: installed and signed in"
	missCodex  = "❌ agent codex: not installed on this server (orca-ide agent installed does not list it)"
	missClaude = "❌ agent claude: not installed on this server (orca-ide agent installed does not list it)"
	offCodex   = "❌ agent codex: installed but not signed in (orca-ide account add --agent codex, then orca-ide account select --agent codex)"
	unsure     = "⚠️  agent codex: installed; Orca cannot tell whether it is signed in: check it by hand"
	sameAgents = "✅ every bot runs the agent the profile gives it"
)

// agentsWorld is a squad home ~/.squad whose clone holds the profile, Orca answering.
func agentsWorld(t *testing.T, extra, installed, accounts, bots string) *world {
	t.Helper()
	w := newWorld(t)
	cl := profileClone(t, profile+extra)
	writeFile(t, filepath.Join(w.home(), ".squad", "clone"), cl+"\n")
	w.setenv("SQUAD_HOME", filepath.Join(w.home(), ".squad"))
	w.answer("orca-ide agent installed --json", installed)
	w.answer("orca-ide account list --json", accounts)
	w.answer("orca-ide bot list --json", bots)
	return w
}

func runAgents(t *testing.T, w *world, args ...string) int {
	t.Helper()
	return Agents(w.sys(), kitRoot(t), args)
}

// check: one line per agent the profile names (sorted, each once); exit 1 and the agents named
// on stderr when one is missing or signed out; Orca is only read.
func TestAgentsCheck(t *testing.T) {
	cases := []struct {
		name, extra, installed, accounts string
		rc                               int
		out                              []string
		stderr                           string
	}{
		{"every agent there", reviewOnCodex, instBoth, accOK, 0, []string{okClaude, okCodex}, ""},
		{"one agent", "", instClaude, accOK, 0, []string{okClaude}, ""},
		{"codex not installed", reviewOnCodex, instClaude, accOK, 1, []string{okClaude, missCodex}, "agents.sh: missing or signed out: codex\n"},
		{"none installed (ids not strings)", reviewOnCodex, `{"result": {"agents": [{"id": 1}, "claude", null]}}`, accOK, 1, []string{missClaude, missCodex}, "agents.sh: missing or signed out: claude, codex\n"},
		{"codex signed out", reviewOnCodex, instBoth, `{"result": {"claude": {"accounts": [], "activeAccountId": "c"}, "codex": {"accounts": [], "activeAccountId": null, "systemDefault": {"hasAuth": false}}}}`, 1, []string{okClaude, offCodex}, "agents.sh: missing or signed out: codex\n"},
		{"systemDefault.hasAuth true is signed in", reviewOnCodex, instBoth, `{"result": {"claude": {"accounts": [], "activeAccountId": "c"}, "codex": {"accounts": [], "activeAccountId": null, "systemDefault": {"hasAuth": true}}}}`, 0, []string{okClaude, okCodex}, ""},
		{"hasAuth 1 is not true", reviewOnCodex, instBoth, `{"result": {"claude": {"accounts": [], "activeAccountId": "c"}, "codex": {"accounts": [], "systemDefault": {"hasAuth": 1}}}}`, 1, []string{okClaude, offCodex}, "agents.sh: missing or signed out: codex\n"},
		{"an empty activeAccountId is not signed in", reviewOnCodex, instBoth, `{"result": {"claude": {"accounts": [], "activeAccountId": "c"}, "codex": {"accounts": [], "activeAccountId": ""}}}`, 1, []string{okClaude, offCodex}, "agents.sh: missing or signed out: codex\n"},
		{"unknown to account list", reviewOnCodex, instBoth, `{"result": {"claude": {"accounts": [], "activeAccountId": "c"}}}`, 0, []string{okClaude, unsure}, ""},
		{"accounts not a list", reviewOnCodex, instBoth, `{"result": {"claude": {"accounts": [], "activeAccountId": "c"}, "codex": {"accounts": "x"}}}`, 0, []string{okClaude, unsure}, ""},
		{"missing wins over signed out", reviewOnCodex, instClaude, `{"result": {"claude": {"accounts": [], "activeAccountId": "c"}, "codex": {"accounts": []}}}`, 1, []string{okClaude, missCodex}, "agents.sh: missing or signed out: codex\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := agentsWorld(t, c.extra, c.installed, c.accounts, "{}")
			rc := runAgents(t, w, "check")
			if rc != c.rc || strings.Join(w.lines(), "\n") != strings.Join(c.out, "\n") || w.stderr.String() != c.stderr {
				t.Errorf("rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
			}
			if got := strings.Join(w.run.calls, "\n"); got != "orca-ide agent installed --json\norca-ide account list --json" {
				t.Errorf("calls: %s", got)
			}
		})
	}
}

// Orca that cannot be read: exit 4, nothing checked (no line on stdout), the error cut at 300
// bytes with newlines as spaces.
func TestAgentsFailsClosedWhenOrcaCannotBeRead(t *testing.T) {
	long := "line one\n" + strings.Repeat("y", 400)
	cut := strings.ReplaceAll(long[:300], "\n", " ")
	msg := func(cmd, why string) string {
		return "agents.sh: cannot read the agents or accounts from Orca (orca-ide " + cmd + ": " + why + "). Nothing was checked.\n"
	}
	cases := []struct {
		name, installed, accounts string
		failing                   string
		stderr                    string
	}{
		{"agent installed fails", "", accOK, "orca-ide agent installed --json", msg("agent installed", cut)},
		{"account list fails", instBoth, "", "orca-ide account list --json", msg("account list", cut)},
		{"agent installed not JSON", "not json", accOK, "", msg("agent installed", "unexpected JSON")},
		{"agent installed no agents", `{"result": {}}`, accOK, "", msg("agent installed", "unexpected JSON")},
		{"agents not a list", `{"result": {"agents": {}}}`, accOK, "", msg("agent installed", "unexpected JSON")},
		{"account list not JSON", instBoth, "not json", "", msg("account list", "unexpected JSON")},
		{"account list no result", instBoth, `{"ok": true}`, "", msg("account list", "unexpected JSON")},
		{"account list result a list", instBoth, `{"result": []}`, "", msg("account list", "unexpected JSON")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := agentsWorld(t, reviewOnCodex, c.installed, c.accounts, "{}")
			if c.failing != "" {
				w.fail(c.failing, long, 1)
			}
			rc := runAgents(t, w, "check")
			if rc != 4 || w.stdout.Len() != 0 || w.stderr.String() != c.stderr {
				t.Errorf("rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
			}
		})
	}
}

// drift: a role bot on another agent than the profile's gets one ⚠️ line (it keeps its agent);
// the foreman is never looked at; Orca is only read (bot list).
func TestAgentsDrift(t *testing.T) {
	line := func(bot, now, want string) string {
		return "⚠️  bot " + bot + " runs " + now + ", the profile says " + want + ": it keeps " + now + ". The kit never re-creates a bot (its conversation history would be lost); to switch, remove it in Orca, then sync."
	}
	cases := []struct {
		name, extra, bots string
		out               []string
	}{
		{"one bot on another agent", "bot_prefix: ld\n" + reviewOnCodex,
			`{"result": {"bots": [{"name": "ld-review", "agent": "claude"}, {"name": "ld-dev", "agent": "claude"}, {"name": "review", "agent": "claude"}]}}`,
			[]string{line("ld-review", "claude", "codex")}},
		{"nothing changed", "bot_prefix: ld\n" + reviewOnCodex,
			`{"result": {"bots": [{"name": "ld-review", "agent": "codex"}, {"name": "ld-dev", "agent": "claude"}]}}`,
			[]string{sameAgents}},
		{"the foreman ignored, values printed as Python", "agent: codex\n",
			`{"result": {"bots": [{"name": "foreman", "agent": "claude"}, {"name": "dev"}, {"name": "po", "agent": 3}, {"name": "spec", "agent": "codex"}, "junk", {"agent": "x"}]}}`,
			[]string{line("dev", "None", "codex"), line("po", "3", "codex")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := agentsWorld(t, c.extra, instBoth, accOK, c.bots) // a key given twice: the last wins
			rc := runAgents(t, w, "drift")
			if rc != 0 || strings.Join(w.lines(), "\n") != strings.Join(c.out, "\n") || w.stderr.Len() != 0 {
				t.Errorf("rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
			}
			if got := strings.Join(w.run.calls, "\n"); got != "orca-ide bot list --json" {
				t.Errorf("calls: %s", got)
			}
		})
	}
	for _, shape := range []string{"not json", `{"ok": true}`, `{"result": {"bots": {}}}`, `{"result": {"bots": [{"name": {"a": 1}}]}}`} {
		w := agentsWorld(t, "bot_prefix: ld\n", instBoth, accOK, shape)
		rc := runAgents(t, w, "drift")
		if rc != 4 || w.stdout.Len() != 0 || w.stderr.String() != "agents.sh: cannot read the bots from Orca (orca-ide bot list: unexpected JSON). Nothing was checked.\n" {
			t.Errorf("%s: rc %d, stdout %q, stderr %q", shape, rc, w.stdout.String(), w.stderr.String())
		}
	}
	w := agentsWorld(t, "", instBoth, accOK, "")
	w.fail("orca-ide bot list --json", "gone", 1)
	if rc := runAgents(t, w, "drift"); rc != 4 || w.stderr.String() != "agents.sh: cannot read the bots from Orca (orca-ide bot list: gone). Nothing was checked.\n" {
		t.Errorf("bot list fails: rc %d, stderr %q", rc, w.stderr.String())
	}
}

// Usage: exactly one argument, check or drift (exit 2, no Orca call); a home with no clone
// file or a profile --print-agents refuses: exit 1; no SQUAD_HOME: ~/.squad.
func TestAgentsArgumentsAndProfile(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"check", "drift"}, {"--help"}} {
		w := agentsWorld(t, "", instBoth, accOK, "{}")
		if rc := runAgents(t, w, args...); rc != 2 || w.stderr.String() != "usage: agents.sh check|drift\n" || len(w.run.calls) != 0 {
			t.Errorf("%q: rc %d, stderr %q", args, rc, w.stderr.String())
		}
	}
	w := agentsWorld(t, "", instBoth, accOK, "{}")
	must(t, os.Remove(filepath.Join(w.home(), ".squad", "clone")))
	if rc := runAgents(t, w, "check"); rc != 1 || w.stderr.String() != "agents.sh: no "+w.env["SQUAD_HOME"]+"/clone: render the squad first (render.sh)\n" {
		t.Errorf("no clone: rc %d, stderr %q", rc, w.stderr.String())
	}
	w = agentsWorld(t, "roles: {review: {agent: 'bad agent'}}\n", instBoth, accOK, "{}")
	if rc := runAgents(t, w, "check"); rc != 1 || !strings.HasPrefix(w.stderr.String(), "render: ") || len(w.run.calls) != 0 {
		t.Errorf("bad profile: rc %d, stderr %q", rc, w.stderr.String())
	}
	w = agentsWorld(t, reviewOnCodex, instBoth, accOK, "{}")
	delete(w.env, "SQUAD_HOME")
	if rc := runAgents(t, w, "check"); rc != 0 || strings.Join(w.lines(), "\n") != okClaude+"\n"+okCodex {
		t.Errorf("~/.squad: rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
	}
}
