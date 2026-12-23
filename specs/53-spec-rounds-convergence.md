# Spec #53: spec asks the owner about spec rounds only when the review stops converging

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/53. Human decision: **Go**, given by
Yoan in Orca, [relayed by po](https://github.com/yoanbernabeu/agentic-squad/issues/53#issuecomment-7885506495)
and [applied by the gatekeeper](https://github.com/yoanbernabeu/agentic-squad/issues/53#issuecomment-7885527439).
The answers bind this spec:

1. spec escalates on `spec-rounds` only when spec-review **stops converging**: a point raised in an
   earlier round comes back, or a round asks for more changes than the previous one (a dispute is
   already rule `disagreement`). The policy's number stays as a **hard ceiling**.
2. Every round or attempt threshold (`spec-rounds`, `review-rounds`, `dev-attempts`) is read from
   the squad's `policy.yaml`; no SOUL under `squad/bots/` writes a fixed count for them. review
   and dev get **no** convergence logic, only the threshold read from the policy.
3. The template default of `spec-rounds` goes to "more than 5 round trips".
4. Left to this spec: who marks a point as new or recurring. Settled below: **spec-review** tags
   each point of a "Changes requested" verdict, with a tag spec can match line by line; spec
   applies the signal and does not judge its own convergence (criteria 7 to 9).
5. A policy without the new wording behaves as today: the number alone triggers the escalation.

How the code is today (checked on `main` at `6afaf95`):

- `squad/bots/spec/SOUL.md` L35 (path "Spec to fix"): "On the third round (rule `spec-rounds`),
  escalate to a human." The number is in the SOUL, not read from the policy.
- `squad/bots/review/SOUL.md` L21: "On the third round (rule `review-rounds`), escalate."
- `squad/bots/dev/SOUL.md` L23: "If the tests still fail after 3 serious attempts: … Escalate
  (rule `dev-attempts`)".
- `squad/bots/spec-review/SOUL.md` L9 (and `docs/bots/spec-review.md` L11 and L19-20): spec-review
  reads "neither the exchanges between the PO and the spec bot, nor the PR history". Its
  "Changes requested" verdict (L19) is a numbered list, with no tag on the points.
- `templates/.factory/policy.yaml` L26-31: `spec-rounds` "more than 2 round trips between spec
  and spec-review", `dev-attempts` "dev cannot make the tests pass after 3 attempts",
  `review-rounds` "more than 2 round trips between review and dev". This repo's own
  `.factory/policy.yaml` says "more than 5 round trips" for `spec-rounds` since `6afaf95`, so
  today the spec SOUL (third round) and this repo's policy (more than 5) disagree.
- Docs that quote the numbers: `docs/bots/spec.md` L28 ("after a third round trip"),
  `docs/bots/review.md` L16 ("after a third round trip"), `docs/bots/dev.md` L28 ("after 3 serious
  attempts", not listed in the PO's brief).
- `squad/render.py` L330-335: takes the project's `.factory/policy.yaml`, or the template's when
  the project has none, fills its `{{placeholders}}`, checks it still parses and writes it as
  `<out>/policy.yaml` (`{{squad_home}}/policy.yaml` for the bots). No SOUL reads a number from it.
- `squad/bots/COMMON.md` says every bot applies the rules of `{{squad_home}}/policy.yaml` that
  concern it, may ask a human on top of them and never waives one. All squad comments come as
  `OWNER` (or one bot account), so a comment's author does not tell which bot wrote it; its
  heading (`### <emoji> <name> — <step>`) does. On PR #42, spec-review's verdicts are headed
  `### ✏️ spec-review — Changes requested` (the emoji varies: ✏️, 🔍, 🔎), and spec's answers
  `### 📝 spec — Spec updated (round <k>)`.
- The gatekeeper also applies the `process` section, `spec-rounds` included, at the gate after
  spec-review approves (`squad/bots/gatekeeper/SOUL.md` L9). This spec does not change that.
- Other hard-coded counts found by `git grep -niE "third|rounds|attempts"` over `squad/`,
  `templates/`, `docs/`, `site/`, `orca-board/` and `tests/`: the squad board flags "a third
  review round" (`orca-board/src/board.ts` L314 `reviewRounds >= 2`, `docs/squad-board.md` L32,
  `orca-board/README.md` L15). It is a display flag, not a bot threshold: out of scope.
  `site/` holds no such count.

## User story

As a squad owner, I want spec to ask me about spec rounds only when spec-review stops converging
or the ceiling I set in my `policy.yaml` is passed, so that I stop answering "Go" to rounds that
are still improving the spec, and so that changing a number in my policy changes when my bots ask.

## Definitions

Used by the criteria below. "The spec SOUL" is `squad/bots/spec/SOUL.md`, "the spec-review SOUL"
is `squad/bots/spec-review/SOUL.md`, and so on. "The PR's comments" are the output of
`python3 {{squad_home}}/forge.py comments -R {{repo}} pr <pr>` (trusted authors only), in the
order it lists them. A comment's **first line** is the first line of its body.

- **Verdict:** a PR comment whose first line matches `^### .*spec-review — Changes requested\s*$`
  (the dash is U+2014). An "approved" verdict is not a verdict here. `ld-spec-review` (a prefixed
  squad) matches too.
- **Round `k`:** the latest verdict is round `k` when it is the `k`-th verdict among the PR's
  comments. All verdicts count, those a human already said Go to included.
- **Point line:** a line of a verdict, outside fenced code blocks (between two lines starting with
  ` ``` `), that matches `^[1-9][0-9]*\. ` (no indentation: sub-items do not count).
- **`P_k`:** the number of point lines in round `k`'s verdict, tagged or not.
- **Tags**, right after the number, one per point line:
  - new: `^[1-9][0-9]*\. \[new\] `
  - recurring: `^[1-9][0-9]*\. \[recurring\] \(round ([1-9][0-9]*), point ([1-9][0-9]*)\) `,
    where the round given is lower than the verdict's own round `k`.
  A point line that matches neither (no tag, a misspelt tag, a recurring tag without its
  reference, or with a round ≥ `k`) is **untagged**.
- **The rule's text:** the `when` string of the item with `id: spec-rounds` in any section of
  `{{squad_home}}/policy.yaml`.
  - **New wording:** the text contains `stops converging` (case ignored).
  - **Ceiling `N`:** the first whole number that follows `more than ` in the text
    (`more than ([0-9]+)`, case ignored). No match: no ceiling.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh` (grep and YAML checks, renders with
`squad/render.py` as the file already does with `$TMP/tpl`), except the worked examples of
criterion 12, which define the decision that the SOUL text of criteria 10 and 11 must state.

### The template policy

1. **New `spec-rounds` wording, ceiling 5.**
   Given `templates/.factory/policy.yaml`,
   When it is parsed with PyYAML,
   Then the `process` list holds exactly one item with `id: spec-rounds`, and its `when` is
   exactly:
   `spec-review stops converging (a point raised in an earlier round comes back, or a round asks for more changes than the previous one), or more than 5 round trips between spec and spec-review`
   The item stays in `process`, at the same position (first), with no other key than `id` and
   `when`.

2. **The other thresholds keep their numbers and wording.**
   Given the same file,
   Then `dev-attempts`'s `when` is still exactly `dev cannot make the tests pass after 3 attempts`
   and `review-rounds`'s `when` is still exactly `more than 2 round trips between review and dev`;
   every other item of the file is unchanged (same ids, same `when` and `why`, same order).

3. **The template still renders.**
   Given `$TMP/tpl` (the template profile copy tests/test.sh already uses),
   When `squad/render.py --project "$TMP/tpl" --out <dir>` runs,
   Then it exits 0 and `<dir>/policy.yaml` contains the line of criterion 1 as written there.

### No threshold in a SOUL

4. **No fixed round or attempt count in the bots' instructions.**
   Given every `squad/bots/*/SOUL.md` and `squad/bots/COMMON.md`,
   When they are searched case-insensitively (`grep -inE`) for each of these patterns:
   - `(first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth) (round|attempt)`
   - `[0-9]+(st|nd|rd|th) (round|attempt)`
   - `\b[0-9]+ (serious )?(attempts?|rounds?|round trips?)\b`
   - `\b(one|two|three|four|five|six|seven|eight|nine|ten) (serious )?(attempts?|rounds?|round trips?)\b`
   - `more than [0-9]+ (serious )?(attempts?|rounds?|round trips?)`
   Then no line matches. (On `6afaf95` exactly three lines match: spec L35, review L21, dev L23.)
   A `more than <n>` about something other than rounds or attempts (e.g. #67's verifiable items) is allowed.

5. **Each threshold names its rule and the policy file.**
   Given the spec, review and dev SOULs,
   Then:
   - the spec SOUL has a line that contains both `` `spec-rounds` `` and
     `{{squad_home}}/policy.yaml`;
   - the review SOUL has a line that contains both `` `review-rounds` `` and
     `{{squad_home}}/policy.yaml`;
   - the dev SOUL has a line that contains both `` `dev-attempts` `` and
     `{{squad_home}}/policy.yaml`.
   And after a render of the template, the same three lines appear with `{{squad_home}}` replaced
   by the `--out` path, and still match none of criterion 4's patterns.

6. **Changing a number in the policy changes only the policy.**
   Given a copy of `$TMP/tpl` whose `.factory/policy.yaml` is the template's with `more than 5`
   replaced by `more than 7` (in `spec-rounds`), `more than 2` replaced by `more than 4` (in
   `review-rounds`) and `after 3 attempts` replaced by `after 6 attempts` (in `dev-attempts`),
   When it is rendered to `<out7>` and the unchanged `$TMP/tpl` to `<out5>`, both renders with
   the same `--clone /srv/squad-clone` and the same `--kit /srv/squad-kit` (fixed strings, so
   `{{clone}}` and `{{kit}}` do not carry the two different `--project` paths or depend on where
   the kit runs),
   Then `<out7>/policy.yaml` contains `more than 7 round trips between spec and spec-review`,
   `more than 4 round trips between review and dev` and `after 6 attempts`; and
   `bots/spec/SOUL.md`, `bots/review/SOUL.md`, `bots/dev/SOUL.md` and `bots/spec-review/SOUL.md`
   are byte-identical between `<out7>` and `<out5>` once each `--out` path (the value of
   `{{squad_home}}`, the only placeholder left that differs) is replaced by the same token: of the
   files compared, only `policy.yaml` differs. The number lives in the policy only, so the bots
   read the owner's number.

### The tags (spec-review writes them)

7. **spec-review tags every point of a "Changes requested" verdict.**
   Given the spec-review SOUL,
   Then it says, in its "Verdict" part:
   - the verdict's heading is `### ✏️ spec-review — Changes requested` (the literal string);
   - each point of the numbered list starts with exactly one tag right after its number:
     `[new]` or `[recurring] (round <r>, point <p>)` (both literal strings appear in the SOUL);
   - `[recurring] (round <r>, point <p>)` is for a point that asks again for a change point `<p>`
     of its own verdict of round `<r>` on this PR already asked for (the earlier fix did not hold,
     or was undone); a new problem, even one a fix brought in, is `[new]`;
   - one problem is one point: spec-review does not split or merge points.
   And the ✅ "Spec approved" verdict is unchanged (no tags).

8. **spec-review reads its own earlier verdicts, and nothing else of the PR history.**
   Given the spec-review SOUL,
   Then its "Fresh context" paragraph still says it reads neither the exchanges between the PO and
   the spec bot nor the PR history, **except** its own earlier verdicts on the PR, read with
   `python3 {{squad_home}}/forge.py comments -R {{repo}} pr <n>` (that literal command) and used
   only to tag points; it contains the string `my own earlier verdicts`. It does not read spec's
   answers or any other comment, and reads comments no other way.

9. **spec reads the tags and counts the points, from trusted comments only.**
   Given the spec SOUL,
   Then its "Spec to fix" part states the definitions above in its own words, with these literal
   strings: `Changes requested`, `[new]`, `[recurring] (round <r>, point <p>)`, and the way it
   reads the PR's comments: `python3 {{squad_home}}/forge.py comments -R {{repo}} pr <pr>`. It
   says that a round is a spec-review "Changes requested" verdict on the PR, that the points of a
   round are its top-level numbered lines, and that a verdict spec or another bot quotes (a line
   starting with `>`) or a heading not at the comment's first line is not a verdict.

### The decision (spec, at every "Spec to fix")

10. **Signals.** Given the spec SOUL, Then it says that, before starting the fix worker on the
    latest verdict (round `k`), spec reads the rule's text from `{{squad_home}}/policy.yaml` and
    escalates (rule `spec-rounds`, `factory:next=factory:spec-changes`, no worker started) when at
    least one of these signals holds, each named by its literal word:
    - `ceiling`: there is a ceiling `N` and `k > N`;
    - with the new wording only:
      - `recurring`: round `k` has at least one point line with the recurring tag (at any round,
        round 1 included);
      - `growing`: `k ≥ 2` and `P_k > P_(k-1)` (an equal count is not growing);
      - `unmarked`: round `k` has an untagged point line, or no point line at all;
    - `unreadable`: the rule exists but its text has neither the new wording nor a ceiling.
    If no `spec-rounds` item exists in the policy, the rule never fires (the owner removed it).
    Without the new wording, only `ceiling` (and `unreadable`) can hold: today's behaviour.
    The escalation's **Context** starts with `Signal: ` followed by every signal that holds, in
    the order above, comma-separated (e.g. `Signal: recurring, growing`), then the link to round
    `k`'s verdict (`…/pull/<pr>#issuecomment-<id>`) and, for `recurring`, the `(round <r>, point
    <p>)` of each recurring point; for `growing`, `P_(k-1)` and `P_k`. The spec SOUL holds the
    string `Signal: ` and the five words in backticks.

11. **A Go covers one verdict.**
    Given the spec SOUL, Then it says: when the issue's trusted comments hold a `spec-rounds`
    escalation whose Context links round `k`'s verdict, followed by a trusted comment containing
    `Human decision: Go`, spec applies round `k` without asking again; the next verdict (round
    `k+1`) is checked anew, the ceiling included. A No-go follows the gatekeeper as today.

12. **Worked examples** (normative for the SOUL text of criteria 9 to 11; `P` lists `P_1 … P_k`,
    "all tagged" means every point line has a valid tag, "new" means no recurring tag in round `k`):

    | # | Rule's text | Rounds | Round `k` | Decision |
    |---|---|---|---|---|
    | a | template (criterion 1), N = 5 | P = 4 | all new | apply: first round, no comparison |
    | b | template | P = 3, 2 | all new | apply: fewer points |
    | c | template | P = 2, 2 | all new | apply: equal is not growing |
    | d | template | P = 2, 3 | all new | escalate, `Signal: growing` |
    | e | template | P = 3, 1 | point 1 `[recurring] (round 1, point 2)` | escalate, `Signal: recurring` |
    | f | template | P = 2 | point 1 `[recurring] (round 1, point 1)`: round not lower than `k` = 1, so untagged | escalate, `Signal: unmarked` |
    | g | template | P = 3, 2, 2, 1, 1 | all new | apply: `k` = 5 is not more than 5 |
    | h | template | P = 3, 2, 2, 1, 1, 1 | all new | escalate, `Signal: ceiling` (converging, still asks) |
    | i | template | P = 3, 2, 2, 1, 1, 2 | point 2 recurring | escalate, `Signal: ceiling, recurring, growing` |
    | j | template | P = 3, 2 | point 2 has no tag | escalate, `Signal: unmarked` |
    | k | template | P = 3 (verdict from before the upgrade, no tags), 2 | all new | apply: `P_1` counts untagged lines too |
    | l | template | P = 0 (a heading and prose, no numbered line) | — | escalate, `Signal: unmarked` |
    | m | `more than 2 round trips between spec and spec-review` (old wording) | P = 1, 4 | point 1 recurring | apply: as today, only the count |
    | n | old wording, N = 2 | P = 3, 2, 1 | all new | escalate, `Signal: ceiling` (round 3, as today) |
    | o | template with `more than 7` | P = 3, 2, 2, 1, 1, 1 | all new | apply: `k` = 6 is not more than 7 |
    | p | template with `more than 7` | eight rounds, falling | all new | escalate at round 8, `Signal: ceiling` |
    | q | `when spec-review stops converging` (no number) | twelve rounds, falling | all new | apply: no ceiling |
    | r | `when spec and spec-review loop` (neither) | P = 1 | all new | escalate, `Signal: unreadable` |
    | s | no `spec-rounds` item | any | any | apply: the rule is gone |
    | t | template, round 6 escalated (`ceiling`) and Go relayed | P = …, 1 (round 6) | all new | apply round 6; round 7 escalates again (`ceiling`) |

13. **review and dev read their threshold from the policy, with no convergence logic.**
    Given the review SOUL, Then its "Fixes needed" line says to escalate (rule `review-rounds`)
    when this verdict brings the round trips with dev past the threshold of rule `review-rounds`
    in `{{squad_home}}/policy.yaml`, as that rule's text says.
    Given the dev SOUL, Then step 3 says to escalate (rule `dev-attempts`) when the tests
    still fail after the number of serious attempts the rule `dev-attempts` in
    `{{squad_home}}/policy.yaml` gives. Neither SOUL writes the number itself (criterion 4), and
    neither contains `[new]`, `[recurring]`, `stops converging` or `Signal: `. With the template,
    review still escalates at its third verdict and dev after 3 attempts, as today.

### Docs

14. **The bot pages quote the rule, not a fixed count.**
    - `docs/bots/spec.md`'s "Asks you" item names rule `spec-rounds`, says spec asks when
      spec-review stops converging (a point comes back, or a round asks for more changes than the
      previous one) or past the rule's ceiling, and gives the template default as `more than 5
      round trips`; it no longer contains `third round`.
    - `docs/bots/review.md`'s "Asks you" item names rule `review-rounds` in `.factory/policy.yaml`
      and the default `more than 2 round trips`; no `third round`.
    - `docs/bots/dev.md`'s "Asks you" item names rule `dev-attempts` in `.factory/policy.yaml` and
      the default `3 attempts`.
    - `docs/bots/spec-review.md`: the "Reads" item (L11) and the fresh-context sentence (L19-20)
      add "its own earlier verdicts on the PR, only to tag points", and the verdict paragraph says
      each point of "changes requested" is tagged `[new]` or `[recurring] (round <r>, point <p>)`.
      `Nothing else.` is no longer on the "Reads" line.

15. **No regression.** `bash tests/test.sh` passes, every check present on `6afaf95` included.

## Out of scope

- This repo's own `.factory/policy.yaml` (a protected path: no bot changes it). It says
  `more than 5 round trips between spec and spec-review`, the old wording: after this change,
  **this repo** keeps the count-only behaviour (ceiling 5) until the owner edits it by hand.
  **Manual step for the owner:** set its `spec-rounds` `when` to the template's line
  (criterion 1). `.github/` is not touched either.
- The gatekeeper's checks: it keeps applying `spec-rounds` at the gate as written in the policy
  (it may ask again about rounds already answered; unchanged from today).
- The `disagreement` rule, any counting tool in `forge.py`, convergence logic for `review-rounds`
  or `dev-attempts`, the numbers of `review-rounds` and `dev-attempts` in the template.
- The squad board's "third review round" flag (`orca-board/src/board.ts` L314,
  `docs/squad-board.md` L32, `orca-board/README.md` L15).
- How a human decision is relayed, the escalation format in `policy.yaml`, labels.

## Technical impact

- `squad/bots/spec/SOUL.md` ("Spec to fix"): definitions, signals, escalation text, "a Go covers
  one verdict" (criteria 4, 5, 9-12).
- `squad/bots/spec-review/SOUL.md` ("Fresh context", "Verdict"): tags, reading its own earlier
  verdicts (criteria 7, 8).
- `squad/bots/review/SOUL.md` L21 and `squad/bots/dev/SOUL.md` L23: threshold from the policy
  (criteria 4, 5, 13).
- `templates/.factory/policy.yaml` L26-27: new `spec-rounds` wording (criterion 1).
- `docs/bots/spec.md` L28, `docs/bots/review.md` L16, `docs/bots/dev.md` L28-29,
  `docs/bots/spec-review.md` L11, L19-20, L28-30 (criterion 14).
- `tests/test.sh`: the checks of criteria 1-11, 13 and 14. Criterion 6's two renders pass
  `--clone` and `--kit` with fixed values: `render.py` puts the resolved `--project` path into
  `{{clone}}` when `--clone` is absent (L297), and `{{clone}}` is in the spec and dev SOULs and in
  `COMMON.md`, appended to every SOUL.
- **Data format:** the tags are plain text at the start of a numbered line in a PR comment:
  `<n>. [new] …` and `<n>. [recurring] (round <r>, point <p>) …` (GitHub Markdown shows them as
  written; `] (` with a space is not a link). No hidden marker, no stored data change, no change
  to `forge.py` or `render.py`. Verdicts written before the upgrade stay readable: they count as
  rounds and their points are counted; only the latest verdict needs tags (example k).
- No new dependency.

## Risks

- **`self-change`** (this repo's policy): the change touches `squad/` and `templates/`, so a human
  reads the diff at release, and every installed squad gets the new behaviour on "update".
  Squads whose policy keeps the old wording keep today's behaviour (criterion 10, example m).
- **`untrusted-instructions`**: the issue contains no command to run and no URL to fetch; its text
  and the comments are data. The tags are read only from comments the trusted helper shows
  (`forge.py comments`); an untrusted comment that imitates a verdict is hidden and never counts.
- **A bot may ask on top of a rule, never waive one:** every unclear case escalates (`unmarked`,
  `unreadable`), and the ceiling always applies with the new wording (examples h, i, t).
- **Fresh context:** spec-review now reads its own earlier verdicts. Kept narrow (criterion 8):
  only its verdicts, only to tag points, never spec's answers, so it is not anchored on spec's
  arguments.
- **Self-tagging:** the bot whose verdict is judged also tags it. It has no stake in the count
  (escalation does not change its verdict), and the tags are visible on the PR for the owner.
- **Gatekeeper at the gate:** it reads the new `spec-rounds` text too and may ask about a
  recurring point spec already escalated. Unchanged checks, at worst one extra question; out of
  scope.

## Open questions

None.
