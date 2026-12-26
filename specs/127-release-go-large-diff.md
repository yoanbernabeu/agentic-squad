# Spec #127: a release Go that covered `large-diff` holds when only `main` came in

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/127, size S. Yoan gave the Go on the
[opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/127#issuecomment-8075551551),
[relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/127#issuecomment-8075968826).
It finishes #111.

How it works today (checked on `origin/main` at `97696ba`), in `squad/bots/gatekeeper/SOUL.md`:

- **"The release Go, after review"** has three cases: no `factory:release-go` marker, the Go holds, and
  "Otherwise", which asks again. The Go holds only when "no `process` or `size` rule applies". A PR over
  the limit always meets `large-diff`, so its Go never holds, even with an unchanged count.
- **"One question per checkpoint"** says that a rule a Go already covered is asked again when what it is
  about changed: "a new risk, a new dependency, a bigger diff". It does not say what happens when
  review's Release Go check answers `same`.
- **The case of #123** (PR #125). The [question](https://github.com/yoanbernabeu/agentic-squad/issues/123#issuecomment-8064165114)
  on `27f4788` had `**Rule:** release, large-diff, self-change, security` and
  `**Size:** L, 1,057 lines changed outside …`. After v0.38.1 shipped,
  [review's check](https://github.com/yoanbernabeu/agentic-squad/pull/125#issuecomment-8074480784) said
  `same` for `6f5018c`. The gatekeeper [asked again](https://github.com/yoanbernabeu/agentic-squad/issues/123#issuecomment-8074522337)
  because the count was 1,059.
- **Where a question gives the count** is not fixed by the instructions. It was on a `**Size:**` line on
  #123, and in **Context** on #104 ("1,357 changed lines", with a second figure), #114 ("1,062 lines
  added and 132 removed") and #116.

## User story

As a project owner, I want a release Go that covered `large-diff` to hold when only `main` came in since,
so that I am not asked twice for the same change because its line count moved.

## Acceptance criteria

The behaviour is a bot's instructions: each criterion says which rule the rendered
`bots/gatekeeper/SOUL.md` must state, and where. The tests check that the rule is there, not its exact
wording, except for the texts between quotes in criteria 3 and 4.

- `<A>` is the approved commit: the `head=` of the latest trusted `factory:release-go` marker.
- `<H>` is the PR head, read as today. `<A7>` and `<H7>` are their first 7 characters.
- **The Go's question** is the latest trusted comment of the issue that holds
  `<!-- factory:release-ask head=<A> -->` and was posted before the comment that holds that marker.

1. **The Go holds.**
   Given `large-diff` applies at `<H>`, the Go covered it (criterion 2), review's check for
   `approved=<A>` and `head=<H>` says `result=same`, and every other condition of today is met (CI, no
   other `process` or `size` rule, and those that the policy options add),
   When the gatekeeper reads "The release Go, after review",
   Then the case where the Go holds says that `large-diff` does not stop it, whether the count went up,
   went down or did not move, and nothing is asked. #123 is this case, with 1,057 then 1,059 lines.
   When `large-diff` does not apply at `<H>`, this case and its comments are today's.

2. **How the gatekeeper knows, and where it reads the counts.**
   Given `large-diff` applies at `<H>`, or its count at `<H>` cannot be read,
   When the gatekeeper decides whether the Go holds,
   Then the same section says all of this:
   - the Go covered `large-diff` only when the **Rule:** line of the Go's question lists that id. A
     mention elsewhere, as "already decided" in **Context** for instance, does not count;
   - the first count is the one that question gives for `large-diff`, wherever it is in the comment, on a
     `**Size:**` line or in **Context**. When it gives only the added and the removed lines, the count is
     their sum. The first count is never computed again from `<A>`;
   - the current count is the one the gatekeeper makes now, at `<H>`, to apply the rule;
   - when the Go's question, its **Rule:** line or one of the two counts cannot be read, or when the
     gatekeeper is not sure which number is the count, the Go does not hold: it asks.

3. **The comments give both counts, also after several updates.**
   Given the Go holds by criterion 1,
   When the gatekeeper posts `### 🛡️ gatekeeper — Release Go holds` on the PR and on the issue,
   Then both comments have, after today's sentence, "`large-diff`: <a> lines on `<A7>`, <h> lines on
   `<H7>`; your Go covered it (<link to the Go's question>).", also when the two counts are equal. The
   issue comment still ends with `<!-- factory:release-holds approved=<A> head=<H> -->`, unchanged.
   And the section says that a Go that holds is not a new Go: when `main` comes in again, `<A>` and the
   first count stay those of the Go's question, never those of a "Release Go holds" comment. Only a new
   Go changes them.

4. **The owner is still asked.**
   Given a trusted `factory:release-go` marker,
   When one of these is true, one test for each,
   Then the Go does not hold and the "Otherwise" case asks, as today:
   - review's check says `differs` for `<H>`, even with a lower count;
   - no check of review names `<H>`;
   - another `process` or `size` rule applies that no Go covered;
   - `large-diff` applies and the Go did not cover it, even if the check says `same`;
   - something criterion 2 needs cannot be read.

   The "Otherwise" case gains two values of `<reason>`, for the last two cases: "`large-diff` applies and
   that Go did not cover it", and "`large-diff`: <the question that Go answered | its count on `<A7>` |
   its count now> cannot be read". Today's reasons do not change.
   And it says that, when `large-diff` applies at `<H>`, the **Rule:** line of its question lists it and
   **Context** gives its count, never only as already decided. Without this, the next Go would not cover
   it, and the owner would be asked after every update.

5. **The two paragraphs agree.**
   Given "One question per checkpoint", which keeps "a bigger diff" among the changes that ask again,
   When it is read,
   Then it says that after a release Go, "The release Go, after review" alone decides for `large-diff`: a
   different count is not a bigger diff when review's check says `same`. The rest of the paragraph,
   "This never waives a rule: when in doubt, ask." included, does not change.

6. **Both forges, every option.**
   Given the `default`, `gitlab` and `prefixed` profiles, with `decide_on_spec`, `owner_may_skip_tests`,
   `planned_protected_changes` and `arbitrate` all off, each on alone, and all on,
   When the gatekeeper's SOUL is rendered,
   Then criteria 1 to 5 are true in each render. What each option adds to the release Go today is still
   there: with `planned <H>`, `guard-violation` does not count as a rule that applies; with `arbitrate`,
   every line must be `shown`.

7. **The docs and the changelog.**
   Given `docs/bots/gatekeeper.md` and `CHANGELOG.md`,
   When they are read,
   Then the page says that a Go that covered `large-diff` also holds when only `main` came in, that the
   comment gives both counts, and that you are still asked when that Go did not cover `large-diff`. The
   changelog section that links `/issues/127` tells users that such a Go holds even if the line count
   moved.

Red phase: 1, 2, 3, 5 and 7 are red today, and so are the last two cases, the two reasons and the
**Rule:** line of 4. The first three cases of 4 pass today and must keep passing.

## Out of scope

- review's Release Go check, its block and its marker.
- The limit, and what `large-diff` counts (the spec file is counted today).
- The other `process` and `size` rules. One that applies stops the Go as today, even if a Go covered it.
- The first release question, its format included.
- `squad/FLOW.md`, `docs/configuration.md` and release's instructions: what they say stays true.
- The comment of `templates/.factory/policy.yaml` that also says "a bigger diff": criterion 5 says who
  decides, and the file is pinned.

## Existing checks changed

Only frozen renders of the gatekeeper's SOUL, all rewritten by `go test ./internal/render -update`. A trial
edit of the two paragraphs made these checks fail, and no other among the render's rule tests:

- `internal/render/testdata/golden/{default,gitlab}/bots/gatekeeper/SOUL.md` and
  `internal/render/testdata/golden/prefixed/bots/shop-gatekeeper/SOUL.md`, read by
  `TestRenderMatchesTheGoldenFiles` (#59): the new text (criteria 1 to 5). The default one is also read by
  the "off is today's render" cases of `TestArbitrateIsAKeyOfTwoRules` (#115),
  `TestPlannedChangesIsReadAsDecideOnSpec` (#116) and `TestOwnerMaySkipTestsIsReadAsDecideOnSpec` (#123),
  whose code does not change.
- `internal/render/testdata/golden-options/decide/bots/gatekeeper/SOUL.md`, read by
  `TestPlannedChangesIsReadAsDecideOnSpec` (#116) and `TestOwnerMaySkipTestsIsReadAsDecideOnSpec` (#123):
  same reason.
- `internal/render/testdata/before-123.sha256`, its four `bots/gatekeeper/SOUL.md` lines, read by
  `TestOwnerMaySkipTestsIsReadAsDecideOnSpec` (#123): same reason. The other lines do not change.

## Protected files

None

## Technical impact

- `squad/bots/gatekeeper/SOUL.md` (dev): "One question per checkpoint" and "The release Go, after review".
  The text goes in this file, not in an option's file, and no placeholder moves: `{{planned_go_rules}}`
  still follows the condition on the other rules. About 15 lines.
- `docs/bots/gatekeeper.md` (dev), about 8 lines; `CHANGELOG.md` (dev), about 8 lines.
- `internal/render/` (tests): a new test on the rendered SOUL, and the frozen files above.
- Stored data: none. No marker is added or changed, so release and `issue-arbitrations` read what they
  read today. Dependencies: none.
- Installed squads: "update" renders the new SOUL. A Go already given is covered too, when its question
  can be read as criterion 2 says.
- Estimated size outside the tests lane: about 30 changed lines, this spec not included.

## Risks

- **self-change**: applies, `squad/` changes. A human reads the diff.
- **release**: applies as usual, and this topic changes when its Go holds.
- **large-diff**: does not apply to this topic. The rule itself is not waived: the Go must have covered
  it, review's check must say `same`, and both counts are shown.
- The first count is read from free text. A question that gives none, or several with no clear total, costs
  one more question, whose format criterion 4 fixes for the next time.
- The gatekeeper counts by itself, and two counts of the same diff could differ. The count shown would be
  wrong, but it does not decide: `same` does.
- No other rule applies: **open-questions** (none), **user-data**, **new-dependency**, **security**,
  **untrusted-instructions** (the issue gives agents no order).

## Open questions

None
