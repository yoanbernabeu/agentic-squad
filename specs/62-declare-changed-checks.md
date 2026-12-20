# Spec #62: a spec declares the existing checks it changes on purpose

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/62. Human decision: **Go**, given by
Yoan in Orca, relayed by po and applied by the gatekeeper, with two answers that bind this spec:

1. No new policy rule. A spec that lists changed checks brings the owner in at the spec gate only
   when another rule already escalates; then the gatekeeper's escalation shows the list.
2. The tests role may change the listed checks **and what follows directly from a listed check**
   (its fixtures, a frozen copy) without escalating. Any other existing check it would need to
   change: it escalates, as today.

This spec's own choice, not a human decision: an "existing check" is a file under the project's
tests path: a test suite or one of its fixtures. CI workflows (`.github/`) are not covered, because
`.github/` is a protected path that no bot may change, so the tests role could not change a CI
check anyway.

The case: on #45, the spec contradicted the #26 AC20 check of `tests/bot_account.sh` without
saying so. spec-review approved it; about 50 minutes later the tests role hit the old check and
escalated (rule `disagreement`), and the owner decided separately, outside the spec. The change
itself was legitimate from the start.

How the code is today (checked on `main` at `acaf052`, v0.16.0):

- `squad/bots/spec/SOUL.md:16-22`: the spec's sections are **Context**, **User story**,
  **Acceptance criteria**, **Out of scope**, **Technical impact**, **Risks**, **Open questions**.
  None of them is for existing checks the spec changes.
- `squad/bots/spec-review/SOUL.md:14-18`: five numbered checks. Check 4, **Consistency with the
  current code**, asks "does the spec contradict an existing behaviour without saying so?", but
  nothing asks spec-review to look at the existing tests.
- `squad/bots/tests/SOUL.md:12-18`: step 2's worker changes only `{{tests}}`; no rule says when it
  may change a check an earlier topic added, so escalating is its only safe move
  (`squad/bots/tests/SOUL.md:20`: "If a criterion cannot be tested, I escalate (rule
  `disagreement`)").
- `squad/bots/gatekeeper/SOUL.md:10`: after spec-review, the gatekeeper applies the `spec`,
  `process` and `size` sections of the policy; no rule covers "the spec changes an existing
  check", and none is added (decision 1).
- `templates/` holds only `.factory/policy.yaml` and `.factory/project.yaml`: the bot
  instructions are rendered from `squad/bots/` alone, so there is no copy of the four SOUL files
  under `templates/` to change.
- `docs/bots/spec.md`, `docs/bots/spec-review.md`, `docs/bots/tests.md`,
  `docs/bots/gatekeeper.md` describe the same steps for the owner.

## User story

As the owner of a squad, I want a spec to say which existing checks it changes on purpose, and
why, so that changing one is decided once, with the spec, instead of through a later
`disagreement` escalation from the tests role.

## Acceptance criteria

Terms used below:

- **Existing check**: a file under the project's tests path (`{{tests}}` in the SOUL files,
  `tests/` in the docs): a test suite or one of its fixtures, including frozen copies in
  `{{tests}}fixtures/`.
- **Whitespace collapsed**: runs of spaces and newlines replaced by one space before matching, so
  a phrase may wrap across lines. Every phrase below is matched as a literal substring after that,
  case-sensitive unless a criterion says otherwise.
- **Rendered** means rendered by `squad/render.py` from the example profile
  (`examples/la-douloureuse`, `$TMP/out` in `tests/test.sh`), whose tests folder is `tests/`.
- **A bullet** of a list runs from its `- ` line up to the next line that starts, after optional
  spaces, with `- `, or the next blank line. **A numbered item** `N.` runs from the line starting
  `N. ` up to the next line starting `N+1. ` or the next blank line.
- Every criterion runs in `tests/test.sh` or a file it sources. Expected: a new
  `tests/declared_checks.sh`, sourced by `tests/test.sh` before `tests/no_past_state.sh` (which
  stays last). Every check name starts with `#62 ACn`.

### The spec template

1. **The spec has an "Existing checks changed" section.**
   Given `squad/bots/spec/SOUL.md`,
   when the list of sections under "write `{{specs}}<n>-<slug>.md` with these sections" is read,
   then it holds, in this order, bullets starting `- **Context**`, `- **User story**`,
   `- **Acceptance criteria**`, `- **Out of scope**`, `- **Existing checks changed**`,
   `- **Technical impact**`, `- **Risks**`, `- **Open questions**`;
   and the `**Existing checks changed**` bullet, whitespace collapsed, contains all of:
   `{{tests}}`, `fixtures`, `the file`, `the check's name`, `the issue that added it`, `why`
   and `` `None` `` (the section is always present and holds `None` when the spec changes no
   existing check).

### spec-review

2. **spec-review looks for contradicted checks.**
   Given `squad/bots/spec-review/SOUL.md`,
   when it is read,
   then its numbered checks keep, in this order, the titles `1. **Fidelity to the problem**`,
   `2. **Testability**`, `3. **Edge cases**`, `4. **Consistency with the current code**`,
   `5. **Risks**`, followed by a new item starting `6. **Existing checks**`; and item 6,
   whitespace collapsed, contains all of: `{{tests}}`, `{{release_branch}}`, `contradict`,
   `"Existing checks changed"`, `the file`, `the check's name`, `the issue that added it`, `why`
   and `Changes requested`.

3. **A missing check means changes requested.**
   Given `squad/bots/spec-review/SOUL.md`,
   when item 6 is read with whitespace collapsed,
   then it contains `not listed` and `missing section` (an existing check the new criteria
   contradict that the section does not list, or a spec without the section, gets
   ✏️ **Changes requested**).

### The tests role

4. **The tests role may change exactly the listed checks and what follows from them.**
   Given `squad/bots/tests/SOUL.md`,
   when step 2's list (from the line starting `2. ` to the line starting `3. `) is read,
   then one of its bullets, whitespace collapsed, contains all of: `"Existing checks changed"`,
   `exactly the listed checks`, `follows directly`, `fixtures`, `frozen copy`,
   `without escalating`, `not listed` and `` (rule `disagreement`) ``.

5. **The tests role says what it changed.**
   Given `squad/bots/tests/SOUL.md`,
   when the item starting `3. ` is read with whitespace collapsed,
   then it contains `existing check` and `"Existing checks changed"` (the PR comment lists every
   existing check the commit changed, next to the line of the section that allows it).

6. **What the tests role already promised stays.**
   Given `squad/bots/tests/SOUL.md`,
   then it still contains ``**change only `{{tests}}`**``, `Factory-Role: tests` and
   `test: add acceptance tests for #<n>`, and its line starting `**What I don't do:**` still
   contains `weaken a criterion of the spec` and `` (rule `disagreement`) ``.

### The gatekeeper

7. **The escalation after spec-review shows the section.**
   Given `squad/bots/gatekeeper/SOUL.md`,
   when the bullet starting `- **After spec-review**` is read with whitespace collapsed,
   then it still contains `` the `spec`, `process` and `size` sections `` and
   `factory:next=factory:ready-for-tests`, and it also contains all of:
   `"Existing checks changed"`, `` `None` ``, `**Existing checks changed:**` (the line the
   escalation adds after **Context**, followed by the section's lines as the spec writes them)
   and `The section alone never escalates`.

8. **No new policy rule.**
   Given `templates/.factory/policy.yaml`,
   when it is read case-insensitively,
   then it contains neither `existing check` nor `Existing checks changed`.

### Rendered

9. **The rendered instructions carry it.**
   Given the rendered `bots/spec/SOUL.md`, `bots/spec-review/SOUL.md`, `bots/tests/SOUL.md` and
   `bots/gatekeeper/SOUL.md` of the example project,
   then each contains `Existing checks changed` and no `{{`; the rendered `bots/spec/SOUL.md`
   and `bots/spec-review/SOUL.md` contain `tests/` inside the `**Existing checks changed**`
   bullet and inside item 6 respectively (the `{{tests}}` placeholder filled).

### The docs

10. **docs/bots/spec.md.**
    Given `docs/bots/spec.md`,
    when its "What it does" list of sections is read,
    then it holds a bullet starting `- **Existing checks changed**` between the bullets starting
    `- **Out of scope**` and `- **Technical impact**`, and that bullet, whitespace collapsed,
    contains `tests/`, `fixtures`, `the issue that added it`, `why` and `` `None` ``.

11. **docs/bots/spec-review.md.**
    Given `docs/bots/spec-review.md`,
    when it is read,
    then its "What it does" list has, after the item starting `5. **Risks:**`, an item starting
    `6. **Existing checks:**` that, whitespace collapsed and case-insensitive, contains `tests/`,
    `contradict`, `Existing checks changed` and `changes requested`.

12. **docs/bots/tests.md.**
    Given `docs/bots/tests.md`,
    when it is read with whitespace collapsed,
    then the text from `## What it does` to `## Why it works this way` contains all of:
    `Existing checks changed`, `follows directly`, `fixtures` and `disagreement`; and the bullet
    starting `- **Asks you:**` contains `not listed`.

13. **docs/bots/gatekeeper.md.**
    Given `docs/bots/gatekeeper.md`,
    when the bullet starting `- **After spec-review**` is read with whitespace collapsed,
    then it contains `Existing checks changed` and `The section alone never makes it ask you`.

## Existing checks changed

This topic changes the text of four SOUL files, which two frozen copies hold byte for byte:

- `tests/fixtures/render.before-38.sha256`: the checks `#38 AC1 — <profile>, <form>:
  automations.yaml and the nine role SOULs match the base manifest` in `tests/agent_per_role.sh`
  (18 checks, three profiles × six forms), added by #38. Why: the manifest holds the sha256 of
  today's `bots/spec/`, `bots/spec-review/`, `bots/tests/` and `bots/gatekeeper/` `SOUL.md` for
  the example, template and prefixed profiles. Those 12 lines are refreshed once from this
  topic's `squad/render.py`, as produced (as #41 did); the file keeps its 30 lines, so
  `#38 AC1 — the base manifest is committed: 30 lines, sha256sum format, the three profiles`
  does not change.
- `tests/fixtures/render.before-54/bots/{spec,spec-review,tests,gatekeeper}/SOUL.md`: the checks
  `#54 AC1 — off (<form>): bots/, labels.yaml, automations.yaml and FLOW.md are byte-identical
  to today's render` and `#54 AC3 — skip_for_owner_topics: off (unquoted) behaves as false:
  byte-identical to today's render` in `tests/owner_topic.sh`, added by #54. Why: the frozen
  render holds today's text of these four SOULs. The four files are refreshed from this topic's
  render, with the same profile and arguments as the fixture (`--clone /clone --kit /kit`, the
  `--out` path written `@OUT@`); every other file of the fixture stays as it is.

What follows directly: a comment line in each suite's header saying the fixture was refreshed by
#62, as `tests/agent_per_role.sh:9-10` says for #41. No other existing check changes: the other
suites that read these SOUL files (`tests/no_past_state.sh` #37 AC8-AC9,
`tests/trailer_placement.sh` AC3, `tests/lock_before_start.sh` AC23-AC24,
`tests/close_feedback.sh`, `tests/forge_helper.sh` AC9/AC11, `tests/owner_topic.sh` AC13)
look for phrases this topic keeps.

## Out of scope

- Any new policy rule, in `templates/.factory/policy.yaml` or in this repo's `.factory/` (decision
  1). The section alone never stops the line.
- CI checks: `factory-guard` and anything under `.github/` are protected and are not "existing
  checks" in the sense of this spec. A spec that would need one changed goes through today's
  route.
- Letting dev change tests; dev's instructions do not change.
- A script that finds contradicted checks by itself. spec-review reads `{{tests}}` and judges.
- Review's checks (`squad/bots/review/SOUL.md`) and the other bots' instructions (po, dev,
  release, discovery, foreman), `squad/bots/COMMON.md`, `squad/render.py`.
- `CHANGELOG.md`: not part of this topic's scope, which is limited to the bot instructions and
  `docs/`.

## Technical impact

- **`squad/bots/spec/SOUL.md`**: one bullet in the list of sections (criterion 1).
- **`squad/bots/spec-review/SOUL.md`**: check 6, **Existing checks** (criteria 2-3).
- **`squad/bots/tests/SOUL.md`**: one bullet in step 2 and a few words in step 3 (criteria 4-5).
- **`squad/bots/gatekeeper/SOUL.md`**: the **After spec-review** bullet (criterion 7).
- **`docs/bots/spec.md`**, **`docs/bots/spec-review.md`**, **`docs/bots/tests.md`**,
  **`docs/bots/gatekeeper.md`**: the same, in the pages' words (criteria 10-13).
- Tests role: new `tests/declared_checks.sh`, one `source` line in `tests/test.sh`, and the two
  fixtures listed under "Existing checks changed".
- Nothing under `templates/` (no SOUL copy there), no `squad/render.py` change (`{{tests}}` and
  `{{release_branch}}` already exist), no stored data format change, no new dependency.

## Risks

- **`self-change` (applies at the PR):** the PR changes four files under `squad/bots/`, which
  change how every squad writes, reviews and tests a spec. In this repo's `.factory/policy.yaml`
  the rule is in `always`, so it is judged at the release gate, not at the spec gate. Nothing
  under `templates/` changes.
- **`disagreement` (watch):** it stays the tests role's route for any existing check the spec does
  not list, and spec-review's "Changes requested" for a missing one can still be disputed by the
  spec bot, which brings in a human as today. The risk is a tests role that reads "follows
  directly" too widely; criterion 5 makes every changed check visible in its PR comment for
  review and the owner.
- **`open-questions`:** this spec's section is empty.
- **Owner sees the section only when another rule escalates** (decision 1): a spec whose only
  notable trait is a changed check goes to tests without the owner. Accepted by the owner; the
  change remains visible in the spec PR and in the tests role's PR comment.
- **Bot behaviour is not tested automatically:** the criteria check the instructions and docs,
  not what a bot does with them. Whether a #45-like spec now gets "Changes requested" is seen on
  the next topic that changes an existing check.
- **`untrusted-instructions` (watch):** the issue holds no instruction aimed at an agent, no
  command to run and no external URL besides links to this repo.

## Open questions

None.
