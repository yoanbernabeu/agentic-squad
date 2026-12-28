package forge

import (
	"strings"
	"testing"
)

func TestParseRefuses(t *testing.T) {
	cases := []struct{ argv, want string }{
		{"", "no verb given"},
		{"issue-fly -R o/r", "unknown verb 'issue-fly'"},
		{"issue-view 7 -R o/r", "-R <owner>/<name> must come right after the verb"},
		{"issue-view -R o/../r 7", "the repo must look like owner/name, got 'o/../r'"},
		{"issue-view -R onlyname 7", "the repo must look like owner/name, got 'onlyname'"},
		{"issue-view -R o/r", "issue-view: missing <n>"},
		{"issue-view -R o/r 07", "the number must be a positive whole number without leading zeros, got '07'"},
		{"issue-view -R o/r 7 --json x", "issue-view: unexpected argument '--json'"},
		{"issue-next -R o/r --with a --with b --without c", "issue-next: --with given twice"},
		{"issue-next -R o/r --with a --without", "issue-next: --without needs a value"},
		{"issue-next -R o/r --with a --without -x", "issue-next: the value of --without must not start with '-', got '-x'"},
		{"issue-next -R o/r --with a", "issue-next: --without is required"},
		{"issue-next -R o/r --with a,,b --without c", `labels must be comma-separated names, each non-empty, with no whitespace, '"' or ',': got 'a,,b'`},
		{"issue-labels -R o/r 7", "issue-labels: give --add, --remove or both"},
		{"issue-labels -R o/r 7 --add Owner:Topic", "issue-labels: the label 'Owner:Topic' (owner:topic) is reserved for the owner, who adds it by hand"},
		{"issue-labels -R o/r 7 --remove factory:HUMAN-owned", "issue-labels: the label 'factory:HUMAN-owned' (factory:human-owned) is reserved for the owner, who adds and removes it by hand"},
		{"issue-claim -R o/r 7 --with a --lock owner:topic", "issue-claim: the label 'owner:topic' (owner:topic) is reserved for the owner, who adds it by hand"},
		{"issue-take -R o/r --any a,b --lock b", "issue-take: the --lock label b must not be in --any"},
		{"issue-taken -R o/r --any a --without b --lock factory:human-owned", "issue-taken: the label 'factory:human-owned' (factory:human-owned) is reserved for the owner, who adds and removes it by hand"},
		{"issue-stale -R o/r --lock l --hours 169 --inputs a --asked b --go c --no-go d", "--hours must be a whole number from 0 to 168 without leading zeros, got '169'"},
		{"issue-stale -R o/r --lock l --hours 1 --inputs a,l --asked b --go c --no-go d", "issue-stale: the --lock label l must not be in --inputs"},
		{"issue-stale -R o/r --lock l --hours 1 --inputs a --asked b --go l --no-go d", "issue-stale: the --lock label l must not be the --go label"},
		{"release-create -R o/r 1.2.3 --notes-file n", "the tag must look like vX.Y.Z, got '1.2.3'"},
		{"label-create -R o/r x --color 12345g --description d", "the colour must be 6 hexadecimal digits, got '12345g'"},
		{"issue-close -R o/r 7 --reason later", "expected one of not-planned, completed, got 'later'"},
		{"issue-search -R o/r --label a --search ''", "an option value must not be empty"},
		// release-queue (#77): no positional, --steps and --without both required label lists.
		{"release-queue -R o/r 7 --steps a --without b", "release-queue: unexpected argument '7'"},
		{"release-queue -R o/r --without b", "release-queue: --steps is required"},
		{"release-queue -R o/r --steps a", "release-queue: --without is required"},
		{"release-queue -R o/r --steps a,,b --without c", `labels must be comma-separated names, each non-empty, with no whitespace, '"' or ',': got 'a,,b'`},
	}
	for _, c := range cases {
		argv := strings.Fields(c.argv)
		for i, a := range argv {
			if a == "''" {
				argv[i] = ""
			}
		}
		_, _, _, err := Parse(argv)
		if err == nil || err.Error() != c.want {
			t.Errorf("Parse(%q) = %v, want %q", c.argv, err, c.want)
		}
	}
}

func TestParseAccepts(t *testing.T) {
	verb, repo, a, err := Parse([]string{"issue-claim", "-R", "grp/sub/proj", "12", "--lock", "factory:in-progress", "--with", "x,y", "--any", "z"})
	if err != nil || verb != "issue-claim" || repo != "grp/sub/proj" || a.S("n") != "12" || len(a.L("--with")) != 2 || a.S("--lock") != "factory:in-progress" {
		t.Fatalf("Parse = %v %v %v %v", verb, repo, a, err)
	}
	_, _, a, err = Parse([]string{"label-create", "-R", "o/r", "x", "--color", "aBc123", "--description", ""})
	if err != nil || a.S("--description") != "" {
		t.Fatalf("an empty --description is allowed: %v", err)
	}
}

// issue-waiting (#108 AC6): no positional, and three required options of one label name each.
func TestParseIssueWaiting(t *testing.T) {
	const cmd = "issue-waiting -R o/r --blocked factory:blocked --asked factory:needs-human --lock factory:in-progress"
	t.Run("AC6 — the three options are read, one label name each", func(t *testing.T) {
		verb, repo, a, err := Parse(strings.Fields(cmd))
		if err != nil || verb != "issue-waiting" || repo != "o/r" || a.S("--blocked") != "factory:blocked" ||
			a.S("--asked") != "factory:needs-human" || a.S("--lock") != "factory:in-progress" {
			t.Errorf("Parse(%q) = %v %v %v %v", cmd, verb, repo, a, err)
		}
	})
	for _, c := range []struct{ argv, want string }{
		{"issue-waiting -R o/r --asked b --lock c", "issue-waiting: --blocked is required"},
		{"issue-waiting -R o/r --blocked a --lock c", "issue-waiting: --asked is required"},
		{"issue-waiting -R o/r --blocked a --asked b", "issue-waiting: --lock is required"},
		{"issue-waiting -R o/r --blocked a,b --asked b --lock c", `a label name must be non-empty, with no whitespace, '"' or ',': got 'a,b'`},
		{"issue-waiting -R o/r 7 --blocked a --asked b --lock c", "issue-waiting: unexpected argument '7'"},
	} {
		t.Run("AC6 — refused: "+c.argv, func(t *testing.T) {
			if _, _, _, err := Parse(strings.Fields(c.argv)); err == nil || err.Error() != c.want {
				t.Errorf("Parse(%q) = %v, want %q", c.argv, err, c.want)
			}
		})
	}
}

func TestEveryVerbIsListed(t *testing.T) {
	if len(Verbs) != 39 {
		t.Errorf("%d verbs, want 39: forge.py's 33, issue-waiting (#108), issue-opened-by-owner (#114), cr-protected (#116), issue-arbitrations (#115), cr-declared-checks (#123) and cr-update (#134)", len(Verbs))
	}
}
