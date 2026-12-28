package main

import (
	"bytes"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
)

// Criterion 6 of specs/133-docs-match-v0-41.md, the binary's side: `squad forge --help` lists every
// verb, and every usage error leads to it. The documents' side is in internal/cli.

const forgeUsage = "usage: squad forge <verb> -R <owner>/<name> [args] (squad forge --help lists every verb)"

// verbLines are the help's lines of the verbs of #133. A verb added later needs no line here: the
// test then checks the form of its line only.
var verbLines = strings.Split(strings.Trim(`
  comment-create <kind> <n> --body-file <value>
  comments <kind> <n>
  cr-checks <n> [--watch]
  cr-close <n>
  cr-create --base <value> --head <value> --title <value> --body-file <value> [--draft]
  cr-declared-checks <n> --issue <value> --clone <value>
  cr-diff <n>
  cr-merge <n> --method <value> --match-head <value>
  cr-protected <n> --issue <value> --clone <value> [--declared]
  cr-ready <n>
  cr-view <n>
  issue-arbitrations <n> [--rule <value>] [--by <value>] [--against <value>] [--criteria <value>]
  issue-body <n> --body-file <value>
  issue-claim <n> --with <value> [--any <value>] [--without <value>] --lock <value>
  issue-close <n> --reason <value>
  issue-count --with <value> --any <value> [--without <value>]
  issue-create --title <value> --body-file <value> [--label <value>]
  issue-deps <n>
  issue-labels <n> [--remove <value>] [--add <value>]
  issue-list
  issue-locked-at <n> --lock <value>
  issue-next --with <value> --without <value>
  issue-opened-by-owner <n>
  issue-owner-topic <n>
  issue-part <n>
  issue-search --label <value> [--search <value>]
  issue-split <parent>
  issue-stale --lock <value> --hours <value> --inputs <value> --asked <value> --go <value> --no-go <value>
  issue-take --any <value> [--without <value>] --lock <value>
  issue-taken --any <value> [--without <value>] --lock <value>
  issue-view <n>
  issue-waiting --blocked <value> --asked <value> --lock <value>
  label-create <name> --color <value> --description <value>
  release-create <tag> --notes-file <value>
  release-queue --steps <value> --without <value>
  run-list [--branch <value>]
  run-watch <run_id>
  split-check <parent> <comment_id>
`, "\n"), "\n")

// forgeAlone runs `squad forge <args>` in a home with no forge.json, with no program to call.
func forgeAlone(t *testing.T, args ...string) (rc int, stdout, stderr string) {
	t.Helper()
	t.Setenv("SQUAD_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	var out, errb bytes.Buffer
	rc = run(append([]string{"forge"}, args...), nil, &out, &errb)
	return rc, out.String(), errb.String()
}

func TestForgeHelpListsEveryVerb(t *testing.T) {
	known := map[string]string{}
	for _, l := range verbLines {
		known[strings.Fields(l)[0]] = l
	}
	for _, arg := range []string{"--help", "-h"} {
		t.Run("AC6 — squad forge "+arg+" lists every verb", func(t *testing.T) {
			rc, out, errb := forgeAlone(t, arg)
			if rc != 0 || errb != "" {
				t.Fatalf("rc %d, stdout %q, stderr %q; want 0 and nothing on stderr", rc, out, errb)
			}
			printed := map[string]string{}
			for _, l := range strings.Split(out, "\n") {
				if f := strings.Fields(l); len(f) > 0 {
					printed[f[0]] = l
				}
			}
			var names []string
			for v := range forge.Verbs {
				names = append(names, v)
			}
			sort.Strings(names)
			form := regexp.MustCompile(`^  [a-z-]+( <[a-z_]+>)*( --[a-z-]+( <value>)?| \[--[a-z-]+( <value>)?\])*$`)
			want := "usage: squad forge <verb> -R <owner>/<name> [args]\n\nVerbs:\n"
			for _, v := range names {
				line, ok := known[v]
				if !ok {
					if line = printed[v]; !form.MatchString(line) {
						t.Errorf("the line of %s is %q", v, line)
					}
				}
				want += line + "\n"
			}
			if out != want {
				t.Errorf("stdout:\n%s\nwant:\n%s", out, want)
			}
		})
	}
}

func TestForgeUsageErrorsLeadToTheHelp(t *testing.T) {
	for _, c := range []struct {
		name  string
		args  []string
		first string
	}{
		{"no argument", nil, "forge: no verb given"},
		{"help", []string{"help"}, "forge: unknown verb 'help'"},
		{"issue-delete", []string{"issue-delete"}, "forge: unknown verb 'issue-delete'"},
		{"issue-view --help", []string{"issue-view", "--help"}, "forge: -R <owner>/<name> must come right after the verb"},
		{"--help after a whole command", []string{"issue-view", "-R", "o/r", "7", "--help"}, "forge: issue-view: unexpected argument '--help'"},
		{"--help is not alone", []string{"--help", "issue-view"}, "forge: unknown verb '--help'"},
		{"-h is not alone", []string{"-h", "issue-view"}, "forge: unknown verb '-h'"},
		{"a missing option", []string{"issue-next", "-R", "o/r", "--with", "a"}, "forge: issue-next: --without is required"},
	} {
		t.Run("AC6 — a usage error ends with the way to the list: "+c.name, func(t *testing.T) {
			rc, out, errb := forgeAlone(t, c.args...)
			if want := c.first + "\n" + forgeUsage + "\n"; rc != 2 || out != "" || errb != want {
				t.Errorf("squad forge %q: rc %d, stdout %q, stderr %q; want 2, nothing and %q", c.args, rc, out, errb, want)
			}
		})
	}
}
