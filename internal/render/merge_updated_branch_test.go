package render

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Release merges a branch that was updated from main (#110), on the rendered SOUL and the
// documents. Criteria 1 to 7, the helper's side, are in the forge contract (cr-merge.json) and in
// internal/cli (cr_merge_test.go).
//
// testdata/before-110 holds release's step 1, which this change must leave as it was. A later
// change that means to touch it changes the copy with it.

// mergeStep is step 2 of release's SOUL, up to "A piece of a split topic".
func mergeStep(t *testing.T, r rendered) string {
	t.Helper()
	step := block(r.souls["release"], "2. **Merge**", "**A piece of a split topic.**", "3. ")
	if step == "" {
		t.Fatalf("%s: release's SOUL has no step 2 \"**Merge**\"", r.name)
	}
	return step
}

func TestReleaseMergesTheCoveredCommit(t *testing.T) {
	each := func(t *testing.T, test func(t *testing.T, r rendered, where, step string)) {
		t.Helper()
		for _, r := range renderAll(t) {
			t.Run(r.name, func(t *testing.T) { test(t, r, r.name+"/release step 2", mergeStep(t, r)) })
		}
	}

	t.Run("AC8 — the command passes the covered commit", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, where, step string) {
			want := r.cmd("cr-merge", "<pr> --method rebase --match-head <H>") // both profiles keep release.merge: rebase
			if !contains(r.commands(step), want) {
				t.Errorf("%s lacks the command `%s`", where, want)
			}
			for _, c := range r.commands(r.souls["release"]) {
				if strings.Contains(c, " cr-merge ") && c != want {
					t.Errorf("%s: release runs another merge command: `%s`", r.name, c)
				}
			}
			says(t, where, step, "that <H> is the one step 1 found covered, up to date and green", "`<?H>?`", `\bstep 1\b`, `\bcovered\b`, `\bup to date\b`, `\bgreen\b`)
		})
	})
	t.Run("AC8 — exit 0: a merge commit instead of a rebase is told, not asked", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, where, step string) {
			says(t, where, step, "what the comment adds after a merge commit instead of a rebase", `\bexit 0\b`, `\blast line of (its )?stdout\b`, "`merge-instead-of-rebase`",
				`"Shipped in vX\.Y\.Z"`, `"Merged, inactive"`, `\bmerge commit instead of a rebase\b`, `\breason after the colon\b`)
			says(t, where, step, "that the owner is not asked after exit 0", `\bexit 0\b`, `\b(do not|don't|never) ask\b|\bis not asked\b`)
		})
	})
	t.Run("AC8 — exit 5 or 1: step 1 again, once per run", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, where, step string) {
			says(t, where, step, "to start step 1 again from git fetch, once per run, asking nothing yet", `\bexit 5\b`, `\b(exit|or) 1\b`, `\b(ask nothing|nothing is asked)\b`,
				`\bstep 1 again\b`, "`git fetch\\b", `\bstep 2\b`, `\bonce per run\b`)
			says(t, where, step, "that a head not covered or a moved main goes back to dev by step 1's rule", `\bno longer covered\b`, "`main` that moved|`main` moved", `\bback to dev\b`, `\bstep 1's own rule\b`)
		})
	})
	t.Run("AC8 — exit 6, a second failure or any other code: escalate with the reason", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, where, step string) {
			says(t, where, step, "when to escalate, and with which rule and reason", `\bexit 6\b`, `\bsecond exit other than 0\b.*\bsame run\b`, `\bany other code\b`,
				"\\*\\*Rule:\\*\\* `none: PR not mergeable`", `\bquot(e|ing)\b`, "`forge: cr-merge:` line")
			says(t, where, step, "that the reason is not known after exit 1", `\bafter exit 1\b`, `\bquestion\b`, `\breason is not known\b`)
		})
	})

	t.Run("AC9 — Retry is never offered", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, where, step string) {
			says(t, where, step, `never to offer "Retry"`, `\bnever offer "Retry"`)
			if n := strings.Count(step, "Retry"); n != 1 {
				t.Errorf("%s names \"Retry\" %d times, want once, to forbid it", where, n)
			}
		})
	})
	t.Run("AC9 — after exit 6, the Go names the setting to change first", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, where, step string) {
			says(t, where, step, "what If human:go says after exit 6", `\bafter exit 6\b`, "\\*\\*If `human:go`(:\\*\\*|\\*\\*)", `\brepo setting to change first\b`, `\brelease goes on\b`,
				"`(<!-- )?factory:next=factory:ready-to-release( -->)?`")
			says(t, where, step, "that the owner is asked once per refusal", `\bonce per refusal\b`)
			says(t, where, step, "that release never changes the setting itself", `\bnever change(s)? the setting\b`)
		})
	})
	// Green before the change too: it guards what the change must not touch.
	t.Run("AC9 — step 1 does not change", func(t *testing.T) {
		for _, r := range renderAll(t) {
			got := block(r.souls["release"], "1. **Check before acting**", "2. ") + "\n"
			if want := read(t, "testdata", "before-110", "release-step-1."+r.name+".md"); got != want {
				t.Errorf("%s: release's step 1 changed\n%s", r.name, firstDiff(want, got))
			}
		}
	})
}

func TestTheDocumentsTellTheMergeOfAnUpdatedBranch(t *testing.T) {
	kit := kitDir(t)
	const mergeCommit = `\bmerge commits?\b`

	t.Run("AC10 — docs/configuration.md, row release", func(t *testing.T) {
		const where = "docs/configuration.md, row release"
		row := block(read(t, kit, "docs", "configuration.md"), "| `release` |", "|")
		says(t, where, row, "that with rebase a branch updated from main is merged with a merge commit", "`rebase`", "\\bupdated from `?main\\b", `\bwith a merge commit\b`)
		says(t, where, row, "that main gets a merge commit for those topics", "`?main`? (then )?(gets?|receives?|has|holds?|carries)\\b|\\b(on|in|into|to|reach(es)?) `?main\\b")
		says(t, where, row, "that the repo must allow merge commits", `\brepo(sitory)?\b[^.;]*\ballow[^.;]*`+mergeCommit+`|`+mergeCommit+`[^.;]*\ballowed\b`)
		says(t, where, row, "that on GitLab the project's merge method decides whether a merge commit is made", `\bGitLab\b`, `\bproject's (own )?merge method\b[^.;]*\bdecides?\b[^.;]*`+mergeCommit)
		says(t, where, row, "that on GitLab nothing is rebased", `\bnothing is (ever )?rebased\b|\b(no|never a) rebase\b|\b(never|not) rebased?\b`)
	})
	t.Run("AC10 — docs/bots/release.md, step 2 and Asks you", func(t *testing.T) {
		const where = "docs/bots/release.md"
		doc := read(t, kit, "docs", "bots", "release.md")
		step := block(block(doc, "## What it does", "## "), "2. ", "3. ")
		asks := block(block(doc, "## At a glance", "## "), "- **Asks you:**", "- ", "#")
		if step == "" || asks == "" {
			t.Fatalf("%s has no step 2 (%q) or no \"Asks you\" (%q)", where, step, asks)
		}
		both := step + "\n\n" + asks
		says(t, where, both, "that a branch updated from main is merged with a merge commit", "\\bupdated from `?main\\b", `\bwith a merge commit\b`)
		says(t, where, both, "that only the approved commit is merged", `\bonly\b[^.;]*\b(commit you approved|approved commit)\b|\b(commit you approved|approved commit)\b[^.;]*\b(only|nothing else)\b`)
		says(t, where, both, "that a refusal comes to you with its reason", `\brefus(es|al|ed)\b`, `\breason\b`)
	})
	// The section is found by its link: a release renames "Unreleased".
	t.Run("AC10 — CHANGELOG.md has an entry that links the issue", func(t *testing.T) {
		entry := regexp.MustCompile(`\]\(https://github\.com/yoanbernabeu/agentic-squad/issues/110\)`)
		for _, sec := range strings.Split(read(t, filepath.Join(kit, "CHANGELOG.md")), "\n## [")[1:] {
			for _, u := range units(sec) {
				if strings.HasPrefix(strings.TrimSpace(u), "- ") && entry.MatchString(u) {
					return
				}
			}
		}
		t.Error("no entry of CHANGELOG.md links https://github.com/yoanbernabeu/agentic-squad/issues/110")
	})
}
