# Spec #37: tests never compare with the code before their change

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/37. Human decision: **Go**, given by
Yoan in Orca, relayed by po and applied by the gatekeeper.

A test that decides its result from "the code before this change" (the merge-base, a previous
commit, `origin/main`, a diff against main) holds on its own topic's branch, then turns against
every later topic that changes the same files on purpose, once its topic is merged. The #17
checks in `tests/owner_language.sh` did this: #24 had to narrow them, #31 escalated, and they
were removed in 1e64b06 (#32). CI clones are shallow and skip such checks, so only local runs,
which the bots rely on, fail. #30 (dd8582e) shows the right way: compare with a frozen copy kept
in `tests/fixtures/` (`tests/fixtures/factory-guard.before-21.sh`,
`tests/fixtures/test-factory-guard.before-21.sh`).

How the code is today (checked on `main` at `58342de`, v0.9.0):

- `squad/bots/tests/SOUL.md` and `squad/bots/review/SOUL.md` say nothing about frozen copies or
  about comparing with the code before the change. Neither do `docs/bots/tests.md` and
  `docs/bots/review.md`. Review's check 2, **Test integrity**, asks only whether the tests changed
  after the `Factory-Role: tests` commit and whether the code hides workarounds.
- `squad/bots/tests/SOUL.md` uses `{{tests}}` for the tests folder (`tests/` in this kit and in the
  example and template profiles). Rendered for another project, a bare `#30` would point to that
  project's own issue #30, so the instructions name #30 by its full URL.
- `bash tests/test.sh` passes on `58342de` (903 checks) in a full clone with `origin/main`.

Every hit of `git grep -nE 'merge-base|origin/main|HEAD~|git diff .*main|rev-parse.*main' -- tests/`
on `58342de`, classified:

| Hit | Classification | Why |
|---|---|---|
| `tests/trailer_placement.sh:81` `tp_main() { git -C "$KIT" rev-parse -q --verify origin/main^{commit} ...` | **case to fix** | Reads the kit's own `origin/main` to choose which check runs. |
| `tests/trailer_placement.sh:87-88` AC3 "unchanged vs origin/main, or its example follows the rule" (`git -C '$KIT' show origin/main:squad/bots/$r/SOUL.md \| cmp -s - '$f' \|\| tp_example ...`) | **case to fix** | Its result depends on the kit's `origin/main`. |
| `tests/trailer_placement.sh:90` `... vs origin/main: skipped (origin/main not available)` | **case to fix** | The other half of the same branch: a shallow or remote-less clone runs a different set of checks. |
| `tests/trailer_placement.sh:118` `# ... Not origin/main: once #21 is merged, main prints the hint too.` | not a case | A comment explaining why #30 froze the guard; it runs nothing. |
| `tests/test.sh:263` `git update-ref refs/remotes/origin/main "$MOVED"` | not a case (throwaway repo) | Runs in `$TMP/repo`, the repository the factory-guard section creates itself (`git init` at `tests/test.sh:202`, `cd "$G"`); it moves that repo's ref to test the guard, never the kit's. |
| `tests/test.sh:268` `git update-ref -d refs/remotes/origin/main` | not a case (throwaway repo) | Same repository, same reason; `cd "$KIT"` follows at line 269. |
| `tests/fixtures/test-factory-guard.before-21.sh:51` and `:56` (the same two `update-ref` lines) | not a case (frozen copy) | The #30 fixture: a frozen copy of the factory-guard section of `tests/test.sh`, compared line by line (`tests/trailer_placement.sh` AC12). It is data, never run. |

So the brief is right: `tests/trailer_placement.sh` AC3 is the only case left. Two more places
were checked by hand and are not cases either: `tests/forge_helper.sh:214` ("#33 AC3 —
squad/comments.py is byte-identical to main at 2d6397d") compares with a **frozen sha256** written
in the test, not with main, which is the #30 pattern; `tests/trailer_placement.sh:132` runs
`git rev-parse`/`git log` in its own throwaway repo `$TP/repo`. `tests/test.sh:71`,
`tests/squads_apart.sh:422` (`git ls-files` in the kit) and `tests/bot_account.sh:38`
(`cd "$KIT"` to run `install/gh-login.sh` with a stub) read the working tree, not history.

**Why AC3 must change, not only in theory.** `squad/bots/tests/SOUL.md` has no fenced example
(only `dev` and `spec` have one); its AC3 check passes today only through "unchanged vs
`origin/main`". This topic changes that file, so in a full clone with `origin/main` AC3 would fail
on this very branch, while a shallow clone would skip it.

**Choice for AC3: drop the comparison, keep the "example follows the rule" check.** Freezing a
reference copy of the three SOULs in `tests/fixtures/` would keep the same trap: "unchanged vs the
frozen copy, or the example follows the rule" still fails for `tests/SOUL.md` (no example) the
first time a topic changes it on purpose, so every later topic that edits a SOUL would have to
refresh the copy, and the copy would prove nothing about trailer placement. What #21 AC3 actually
requires ("If a SOUL is changed, its example must follow the rule of criterion 1") can be checked
on the file alone: if a SOUL has a fenced example with a `Factory-Role:` line, that example
follows the rule. With the two checks AC3 already has ("still asks for `Factory-Role: <r>`", "no
example with a blank line after `Factory-Role:`"), nothing of #21 is lost. Frozen copies stay the
right tool to prove that **behaviour** did not change (as #30 does for the guard); here there is
no behaviour to keep, only a format rule.

## User story

As the owner of a squad, I want every test the squad writes to stay valid after its topic is
merged, so that a later topic is never blocked, and never escalated to me, because an earlier
topic's test compared with the code as it was before that earlier change.

## Acceptance criteria

Terms used below:

- **The scan pattern** is the extended regex `merge-base|origin/main|HEAD~|git diff .*main|rev-parse.*main`.
- **Rendered** means rendered by `squad/render.py` from the example profile
  (`examples/la-douloureuse`, `$TMP/out` in `tests/test.sh`), whose tests folder is `tests/`.
- **Whitespace collapsed**: runs of spaces and newlines replaced by one space before matching,
  so a phrase may wrap across lines.
- Every criterion runs in `tests/test.sh` or a file it sources. Expected: a new
  `tests/no_past_state.sh`, sourced by `tests/test.sh` **after** every other sourced file, just
  before the final summary line. Every check name starts with `#37 ACn`.

### No test decides its result from the kit's history

1. **`tests/trailer_placement.sh` no longer reads `origin/main`.**
   Given `tests/trailer_placement.sh`,
   when it is read,
   then no line that is not a comment (first non-blank character `#`) matches the scan pattern;
   no line contains `git -C "$KIT"` or `git -C '$KIT'`; the function `tp_main` is gone; and the
   text `skipped (origin/main not available)` appears nowhere in it.

2. **AC3 of #21 checks the file alone.**
   Given `tests/trailer_placement.sh`,
   when it is read,
   then for each `r` in `dev spec tests` it still has the two checks
   `AC3 — squad/bots/$r/SOUL.md still asks for 'Factory-Role: $r'` and
   `AC3 — squad/bots/$r/SOUL.md has no example with a blank line after Factory-Role:`
   unchanged, and the third one is now named
   `AC3 — squad/bots/$r/SOUL.md: its fenced Factory-Role example, if any, follows the rule`
   and calls a shell function `tp_soul_example FILE ROLE` defined in the same file. The old
   name `unchanged vs origin/main, or its example follows the rule` appears nowhere in `tests/`
   outside `tests/fixtures/`.

3. **`tp_soul_example` behaves the same with or without history.**
   Given `tp_soul_example` (defined once `tests/trailer_placement.sh` has been sourced) and
   sample files written under `$TMP` by `tests/no_past_state.sh`:
   - a file with no fenced code block → exit 0;
   - a file whose only fenced block holds no line starting `Factory-Role:` → exit 0;
   - a file with a fenced block: a blank line, `Factory-Role: tests`, then
     `Co-Authored-By: A <a@b.c>` → exit 0 with role `tests`;
   - a file with a fenced block: `Factory-Role: tests`, a blank line, then
     `Co-Authored-By: A <a@b.c>` → non-zero;
   - a file with a fenced block holding `Factory-Role: dev` in the good shape, checked with role
     `tests` → non-zero;
   - each of `squad/bots/dev/SOUL.md`, `squad/bots/spec/SOUL.md`, `squad/bots/tests/SOUL.md` of
     the kit with its own role → exit 0.
   And the function body contains neither `git` nor `origin` nor `main` as a word.

4. **The scan of `tests/`.**
   Given the kit's `tests/` folder,
   when the scan pattern is searched in every file under `tests/` (`grep -rnE`),
   then every hit is one of:
   - a line in a file under `tests/fixtures/`;
   - a line in `tests/no_past_state.sh` (the file that holds this scan and names the patterns);
   - a comment line (first non-blank character `#`);
   - a line of `tests/test.sh` between `echo "factory-guard"` and the next line `cd "$KIT"`
     that starts with `git update-ref` (the throwaway repository of that section).
   The check prints nothing else to decide: one hit outside these four kinds fails it, and the
   failing line is shown by a control check (criterion 5).

5. **The scan is not blind (control).**
   Given a copy of `tests/` under `$TMP` with one line
   `x=$(git -C "$KIT" merge-base HEAD origin/main)` appended to a copy of
   `tests/trailer_placement.sh`,
   when the scan of criterion 4 runs on that copy,
   then it fails; and with `git -C "$KIT" show origin/main:README.md` appended instead, it fails
   too.

6. **No test reads the kit's history at all.**
   Given every `*.sh` file directly under `tests/` (not `tests/fixtures/`),
   when it is read,
   then no line that is not a comment contains `git -C "$KIT"`, `git -C '$KIT'`,
   `git -C "$KIT/` or `git -C '$KIT/` followed on the same line by `log`, `show`, `diff`,
   `merge-base`, `rev-parse`, `rev-list`, `describe` or `cat-file`; and no line contains
   `cd "$KIT"` followed on the same line by `git` with one of those subcommands. (`git ls-files`
   in the kit, as `tests/test.sh:71` and `tests/squads_apart.sh:422` do, reads the working tree
   and stays allowed.)

7. **Same result with and without history.**
   Given the kit's working tree copied to `$TMP/nps/kit` with
   `git ls-files -z -co --exclude-standard | xargs -0 tar -cf -` (as `tests/test.sh:71` does),
   then `git init -q -b main`, one commit of everything (`git -c user.name=t -c user.email=t@t
   commit -qm snapshot`), no remote, no `origin/main` ref and no other commit (the harshest case
   of `git clone --depth 1`),
   when `NPS_INNER=1 bash tests/test.sh` runs there,
   then:
   - it exits 0 exactly when the outer run has `fail` = 0 at the moment this check runs;
   - its output holds no line containing `skipped` together with `origin/main`;
   - the list of its check lines (lines starting with two spaces then `✓` or `✗`, ANSI colour
     codes removed, each run's own kit path replaced by `<KIT>` and any `mktemp -d` path
     replaced by `<TMP>`), sorted, equals the same list from the outer run up to this check,
     sorted. The outer list comes from `ok`/`ko` in `tests/test.sh`, which also append each line,
     in the same form, to `$TMP/checks.txt`.
   With `NPS_INNER=1` set, `tests/no_past_state.sh` runs no nested run and prints no check for
   criterion 7, so the inner run does not recurse. Every other criterion runs in both.
   It is the last check `tests/no_past_state.sh` runs, so the outer list holds every other check.
   The check is named `#37 AC7 — bash tests/test.sh gives the same checks and result with no
   history and no origin/main`.

### The rule in the instructions

8. **The tests bot states the rule.**
   Given `squad/bots/tests/SOUL.md`,
   when it is read with whitespace collapsed,
   then step 2's list of what the worker does has a bullet that contains all of:
   `the code before this change`, `merge-base`, `previous commit`, `diff against main`,
   `frozen copy`, `{{tests}}fixtures/`, `https://github.com/yoanbernabeu/agentic-squad/issues/30`,
   and the word `temporary` (a repository the test creates itself in a temporary folder is not
   the code before this change). The bullet says that a test must not depend on the code before
   this change, and that to prove a behaviour did not change, the test compares with a frozen
   copy kept in `{{tests}}fixtures/`, as #30 does. The SOUL still holds the trailer
   `Factory-Role: tests` and the commit subject `test: add acceptance tests for #<n>`.

9. **Rendered, the rule names the real folder.**
   Given the rendered `bots/tests/SOUL.md` of the example project,
   then it contains `tests/fixtures/` and
   `https://github.com/yoanbernabeu/agentic-squad/issues/30`, and no `{{`.

10. **The review bot checks it.**
    Given `squad/bots/review/SOUL.md`,
    when it is read with whitespace collapsed,
    then the item that starts `2. **Test integrity**` (up to the line starting `3. `) contains
    all of: `the code before this change`, `merge-base`, `previous commit`, `diff against main`,
    `{{tests}}fixtures/` and `https://github.com/yoanbernabeu/agentic-squad/issues/30`; the four
    checks keep their titles and their order (`**Spec compliance**`, `**Test integrity**`,
    `**Security**`, `**Quality**`); and the rendered `bots/review/SOUL.md` of the example project
    contains `tests/fixtures/` and no `{{`.

11. **The docs pages match.**
    Given `docs/bots/tests.md`,
    when it is read with whitespace collapsed,
    then its "What it does" or "What it never does" section contains all of:
    `the code before this change`, `merge-base`, `previous commit`, `diff against main`,
    `tests/fixtures/` and `https://github.com/yoanbernabeu/agentic-squad/issues/30`;
    and given `docs/bots/review.md`, the item that starts `2. **Test integrity:**` contains all of
    `the code before this change`, `merge-base`, `previous commit`, `diff against main` and
    `tests/fixtures/`.

12. **Changelog.**
    Given `CHANGELOG.md`,
    then it has an entry (under Unreleased or a release) that links
    `https://github.com/yoanbernabeu/agentic-squad/issues/37`.

## Out of scope

- How CI clones (depth, `fetch-depth`); any change under `.github/` (protected).
- Rewriting tests that do not compare with a past state of the kit. `tests/forge_helper.sh:214`
  (frozen sha256) and the throwaway-repo lines of `tests/test.sh` stay as they are.
- A lint or CI job that enforces the rule by itself; criteria 4-6 check the kit's own tests in
  `tests/test.sh` only.
- Changes to other bots' instructions (dev, spec, spec-review, po, release, gatekeeper,
  discovery, foreman) or to `squad/bots/COMMON.md`.
- Adding a fenced commit example to `squad/bots/tests/SOUL.md`.
- Changing the #30 fixtures in `tests/fixtures/`.

## Technical impact

- **`squad/bots/tests/SOUL.md`**: one bullet in step 2 (criterion 8).
- **`squad/bots/review/SOUL.md`**: one more question in check 2, Test integrity (criterion 10).
- **`docs/bots/tests.md`**, **`docs/bots/review.md`**: the same rule, in the pages' words
  (criterion 11). **`CHANGELOG.md`**: one entry.
- **`tests/trailer_placement.sh`** (tests role): `tp_main` and the `origin/main` branch of AC3
  removed; new `tp_soul_example FILE ROLE`, built on the existing `examples.py`: exit 0 when no
  fenced block holds a line starting `Factory-Role:`, otherwise `tp_example FILE ROLE`.
- **`tests/test.sh`** (tests role): `ok`/`ko` also append their line to `$TMP/checks.txt`;
  `source "$KIT/tests/no_past_state.sh"` after `tests/topic_deps.sh`.
- **New `tests/no_past_state.sh`**: criteria 1-12.
- No code under `squad/` other than the two SOUL.md files; no new dependency; `render.py`
  unchanged (`{{tests}}` already exists).

## Risks

- **`self-change` (applies):** the PR changes `squad/bots/tests/SOUL.md` and
  `squad/bots/review/SOUL.md`, which change how every squad writes and reviews tests. A human
  reads the diff.
- **`untrusted-instructions` (watch):** the issue holds no instruction aimed at an agent, no
  command to run and no external URL to fetch besides links to this repo's own issues.
- **`disagreement` (watch):** the rule lets review send back a tests commit that compares with
  main; if the tests bot disputes it, the existing rule brings in a human.
- **Run time:** criterion 7 runs the suite a second time (about as long as the first run, a few
  minutes). Accepted: it is the only automated proof that a shallow or remote-less clone gets the
  same result, which is the failure this issue is about. `NPS_INNER=1` stops it from recursing.
- **Names with paths:** some check names embed a temporary path; criterion 7 normalises the kit
  path and `mktemp -d` paths. If a name embeds another per-run value, the tests bot normalises it
  too and says so in its PR comment.
- **A frozen copy still needs refreshing** when a later topic changes the frozen behaviour on
  purpose (as `tests/forge_helper.sh:214` would for `comments.py`). That is intended: the copy is
  in the tests lane, visible in the diff, and its result does not depend on the clone.

## Open questions

None.
