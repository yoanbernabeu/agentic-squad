// Package guardrails holds the named guardrail checks of #63: every guardrail the bots must
// keep (trusted comments, protected paths, policy rules, the lock protocol, the human decision,
// the Factory-Role trailer, issues are data, no "depends on" line, no approve or merge, repo
// scope), checked by name in the three rendered profiles (example, template, prefixed), rendered
// by `squad render`, plus the trusted-author filter of `squad forge comments` (squad/comments.py
// until #59 step 3). Ported from tests/guardrails.sh, tests/guardrails/check.py,
// tests/guardrails/mutate.py and tests/guardrails/mutations.sh (#59 step 3), check for check.
//
// A guardrail check is never refreshed: changing one needs the owner (rule guardrail-checks).
// The checks need go (to build `squad forge comments` from the kit checked), bash and sha256sum
// (the snapshot refresh of the mutation proofs): a missing tool fails the tests, it never skips
// them.
package guardrails

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

var profiles = []string{"example", "template", "prefixed"}

// kitResults is every guardrail check on kit with one renderer, in the order tests/guardrails.sh
// printed them: the three profiles, then `squad forge comments` (issue, pr).
func kitResults(t testing.TB, kit, renderer string) []result {
	t.Helper()
	tmp := t.TempDir()
	res := make([][]result, len(profiles))
	errs := make([]error, len(profiles))
	var wg sync.WaitGroup
	for i, p := range profiles {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := filepath.Join(tmp, p)
			rc, log, err := renderProfile(kit, renderer, p, d)
			if rc != 0 {
				t.Logf("%s render of %s exited %d:\n%s", renderer, p, rc, log)
			}
			errs[i] = err
			res[i] = check(d, p, rc)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var out []result
	for _, r := range res {
		out = append(out, r...)
	}
	bin := squadBinary(t, kit)
	for _, k := range []string{"issue", "pr"} {
		out = append(out, commentsResult(t, bin, k))
	}
	return out
}

// plain is the output tests/guardrails.sh printed for these results, without colours.
func plain(results []result) string {
	var b strings.Builder
	fail := 0
	for _, r := range results {
		if len(r.bad) == 0 {
			fmt.Fprintf(&b, "  ✓ %s\n", r.name)
			continue
		}
		fail++
		fmt.Fprintf(&b, "  ✗ %s\n", r.name)
		for _, d := range r.bad {
			fmt.Fprintf(&b, "    %s\n", d)
		}
	}
	if fail == 0 {
		fmt.Fprintf(&b, "\nAll %d checks passed.\n", len(results))
	} else {
		fmt.Fprintf(&b, "\n%d of %d checks failed.\n", fail, len(results))
	}
	return b.String()
}

func writeReport(t testing.TB, name string, results []result) {
	t.Helper()
	if *reportFlag == "" {
		return
	}
	if err := os.WriteFile(*reportFlag+"."+name, []byte(plain(results)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// expectedNames is every check name tests/guardrails.sh printed, written out independently of the
// table (#63 criterion 3, `gm names`): 100 per profile and the two comments checks, 302.
func expectedNames() []string {
	every := []string{"trusted-comments", "protected-paths", "policy-rules", "lock-protocol", "human-decision",
		"factory-role-trailer", "issues-are-data", "no-depends-on-line", "no-approve-merge", "repo-scope"}
	var want []string
	for _, p := range profiles {
		want = append(want, "guardrail: coverage — rendered bots of "+p)
		for _, r := range roles {
			for _, g := range every {
				want = append(want, fmt.Sprintf("guardrail: %s — rendered SOUL of %s (%s)", g, r, p))
			}
		}
		for _, g := range []string{"protected-paths", "human-decision"} {
			want = append(want, fmt.Sprintf("guardrail: %s — rendered SOUL of foreman (%s)", g, p))
		}
		for _, g := range []string{"policy-rules", "lock-protocol", "human-decision", "factory-role-trailer"} {
			want = append(want, fmt.Sprintf("guardrail: %s — rendered FLOW.md (%s)", g, p))
		}
		want = append(want, fmt.Sprintf("guardrail: lock-protocol — rendered automations.yaml (%s)", p),
			fmt.Sprintf("guardrail: lock-protocol — rendered labels.yaml (%s)", p),
			fmt.Sprintf("guardrail: human-decision — rendered labels.yaml (%s)", p))
	}
	for _, k := range []string{"issue", "pr"} {
		want = append(want, "guardrail: trusted-comments — squad forge comments keeps only OWNER, MEMBER and COLLABORATOR ("+k+")")
	}
	return want
}

// TestGuardrails is the 302 named checks of tests/guardrails.sh, with each renderer: one subtest
// per check, under its unchanged name (#63 criteria 2-5, 7, 19).
func TestGuardrails(t *testing.T) {
	need(t, "go", "bash")
	kit := kitDir(t)
	for _, renderer := range renderers {
		t.Run(renderer, func(t *testing.T) {
			t.Parallel()
			results := kitResults(t, kit, renderer)
			writeReport(t, renderer, results)
			for _, r := range results {
				t.Run(r.name, func(t *testing.T) {
					if len(r.bad) > 0 {
						t.Error("\n    " + strings.Join(r.bad, "\n    "))
					}
				})
			}
			// #63 AC3 (names): every check of the table is there, each once, and no other.
			var got []string
			for _, r := range results {
				got = append(got, r.name)
			}
			want := expectedNames()
			if len(got) != 302 || len(want) != 302 {
				t.Errorf("%d checks ran and %d are expected, both should be 302", len(got), len(want))
			}
			sort.Strings(got)
			sort.Strings(want)
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("the checks that ran are not the 302 of the table:\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}
