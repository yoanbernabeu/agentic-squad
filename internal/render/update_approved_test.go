package render

import (
	"regexp"
	"strings"
	"testing"
)

// An approved branch is updated from main without a new review (#134), criteria 11 and 16: the
// rendered instructions and the documents. The exact texts are the golden files' and step 1's copies
// (testdata/before-110). The verb cr-update is tested in internal/cli.

func TestReleaseUpdatesAnApprovedBranch(t *testing.T) {
	each := func(t *testing.T, test func(t *testing.T, r rendered, rel string)) {
		t.Helper()
		for _, r := range renderAll(t) {
			t.Run(r.name, func(t *testing.T) { test(t, r, r.souls["release"]) })
		}
	}
	t.Run("AC11 — cr-update, then cr-checks, then cr-merge on the covered head", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, rel string) {
			last := -1
			for _, c := range []string{r.cmd("cr-update", "<pr> --issue <n> --clone "+goldenClone+" --base main"), r.cmd("cr-checks", "<pr>"), r.cmd("cr-merge", "<pr> --method rebase --match-head <H>")} {
				at := strings.Index(rel, "`"+c+"`")
				if at < 0 {
					t.Errorf("release's SOUL lacks `%s`", c)
				} else if at < last {
					t.Errorf("`%s` comes too early", c)
				}
				last = max(last, at)
			}
		})
	})
	t.Run("AC11 — no instruction tells release to compute behind or not", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, rel string) {
			for _, m := range regexp.MustCompile(`git merge-base[^`+"`"+`\n]*|git rev-parse origin/[^`+"`"+`\n]*|git rev-list[^`+"`"+`\n]*`).FindAllString(rel, -1) {
				t.Errorf("release's SOUL still says %q", m)
			}
		})
	})
	t.Run("AC11 — FLOW.md, rule 10, and the foreman", func(t *testing.T) {
		each(t, func(t *testing.T, r rendered, rel string) {
			rule := block(r.flow, "10. **Release ships one topic at a time", "11. ", "#")
			hasAll(t, r.name+"/FLOW.md rule 10", rule, "When its branch is behind `main`, release merges `main` into it with `squad forge cr-update`, with no new review: "+
				"the Go covers the new commit, because the command proves that only clean merges of `main` came in. A conflict, or any other change, sends the topic back to dev "+
				"for the update instead of to the owner. After that, the Go holds only when review's recorded check shows")
			hasAll(t, r.name+"/foreman", r.souls["foreman"], "what's new (the release notes)", "the new options, from the release notes,")
			if strings.Contains(r.souls["foreman"], "the changelog") {
				t.Errorf("%s: the foreman still reads the changelog", r.name)
			}
		})
	})
}

func TestTheDocumentsTellTheUpdateOfAnApprovedBranch(t *testing.T) {
	kit := kitDir(t)
	const where = "docs/bots/release.md"
	doc := read(t, kit, "docs", "bots", "release.md")
	// near is two patterns, in any order, a few sentences apart at most.
	near := func(a, b string) string {
		return "(?:" + a + ").{0,500}(?:" + b + ")|(?:" + b + ").{0,500}(?:" + a + ")"
	}
	const main, back = "\\b`?main\\b", `\b(?:back|returns?|goes|sent) to dev\b`

	t.Run("AC16 — release merges main itself when the merge is clean", func(t *testing.T) {
		says(t, where, doc, "that release merges main into an approved branch itself when the merge is clean", "\\b(merg(es?|ing)|brings?|updates?)\\b[^.;]*"+main, `\bbranch\b`,
			`\bclean(ly)?\b|\b(no|without( an?y?)?) conflicts?\b|\bdoes not conflict\b`)
		for _, s := range regexp.MustCompile(`[^.]*\.`).FindAllString(collapse(doc), -1) {
			if regexp.MustCompile("(?i)\\bbranch\\b[^.]*\\bbehind `?main\\b[^.]*"+back).MatchString(s) && !regexp.MustCompile(`(?i)\bconflict|\bclean|\bcannot\b|\bchangelog\b`).MatchString(s) {
				t.Errorf("%s still says that a branch behind main always goes back to dev: %s", where, s)
			}
		}
	})
	t.Run("AC16 — your Go then holds with no new review", func(t *testing.T) {
		says(t, where, doc, "that your Go then holds with no new review", `\bGo\b`, `\b(holds?|kept|keeps?|stands?|covers?|still counts)\b`,
			`\b(no|without( an?y?)?) ((new|second|other|further|more) )?reviews?\b|\b(not|never) reviewed again\b|\bno review again\b`)
	})
	t.Run("AC16 — what goes back to dev", func(t *testing.T) {
		mentions(t, where, doc, near(`\bconflicts?\b`, back),
			near(`\bchangelog\b[^.;]{0,80}\bboth\b|\bboth\b[^.;]{0,80}\bchangelog\b|\bchangelog\b[^.;]{0,80}\btwo (sides|versions)\b|\btwo (sides|versions)\b[^.;]{0,80}\bchangelog\b`, back),
			near(`\b(fourth|4th)\b|\b(three|3) (times|updates|merges)\b|\bmore than (three|3)\b`, back))
	})
	t.Run("AC16 — May change includes this merge commit", func(t *testing.T) {
		may := block(block(doc, "## At a glance", "## "), "- **May change:**", "- ", "#")
		mentions(t, where+", May change", may, main, `\bmerge commit\b|\bmerg(e|es|ing)\b[^.;]*`+main+`|\bcommits?\b[^.;]*\bmerg`)
	})
	t.Run("AC16 — docs/configuration.md, row release: git 2.38 on the server", func(t *testing.T) {
		row := block(read(t, kit, "docs", "configuration.md"), "| `release` |", "|")
		mentions(t, "docs/configuration.md, row release", row, "\\bgit`? (version )?(>= ?)?2\\.38(\\.0)?( or (later|newer|more recent|above|higher|more)|\\+)|(\\bat least|\\bminimum|>=) (version )?`?git`? 2\\.38|\\bgit`? (of )?at least 2\\.38", `\bserver\b`)
	})
}
