# Spec #60: bringing a topic branch up to date with main is a routine bot step

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/60. Human decision: **Go**, given by
Yoan in Orca, [relayed by po](https://github.com/yoanbernabeu/agentic-squad/issues/60#issuecomment-7888752205)
and applied by the gatekeeper. His answers bind this spec:

- **Go**: bringing a topic branch up to date with `main` becomes a routine bot step, not an owner
  escalation.
- When one update from `main` conflicts in both code and `tests/`, **dev and tests hand the topic
  to each other on their own, and escalate after 2 such hand-offs on one update**.
- The PR note on re-frozen fixtures is **not enough on its own**: the review role also confirms
  that **every change in each re-frozen fixture comes from a named `main` commit** before it says
  Ready.

How the code works today (checked on `origin/main` at `acaf052`, v0.16.0):

- The role instructions are `squad/bots/<role>/SOUL.md`; the flow is `squad/FLOW.md`. Both are
  rendered by `squad/render.py` into each squad (`{{tests}}`, `{{specs}}`, `{{protected}}`,
  `{{release_branch}}`, … are substituted). `templates/` holds only `.factory/` and `.github/`
  files: there is no SOUL or FLOW template there.
- `squad/bots/tests/SOUL.md` and `squad/bots/dev/SOUL.md` have no step for updating a branch with
  `main`. Tests' step 2 forbids tests that depend on `origin/main` and points to frozen copies in
  `{{tests}}fixtures/` (#37). Dev's step 3 escalates under `dev-attempts` after 3 attempts.
- `squad/bots/review/SOUL.md` has four numbered checks (Spec compliance, Test integrity, Security,
  Quality); `tests/no_past_state.sh` checks their titles and order and the text of check 2.
- `.github/workflows/factory-guard.yml` and `templates/.github/workflows/factory-guard.yml` are
  identical. Since #48, a two-parent merge commit is checked on
  `git show --remerge-diff --no-renames --format= --name-only <sha>`: only what its author changed
  on top of git's automatic merge. Commits reachable from `origin/<base>` are skipped.
- Tried in a throwaway repo (git 2.43.0): a merge in which **both** a `tests/` file and a code file
  conflict lists both files in `--remerge-diff`, whoever resolves them and however (leaving the
  conflict markers in also lists the file, because the markers' labels differ). So **no single
  merge commit with both kinds of conflict can pass the guard**, under any role. What does pass:
  dev commits the resolved code files on the topic branch (`P`) and the same files on top of
  `main` (`D`), then tests merges `D` instead of `main`. The code files are then identical on
  both sides, so they merge cleanly, and `--remerge-diff` of tests' merge lists only `tests/`
  files. `P` and `D` each change only code. This is the "both" procedure below.
- Frozen fixtures today: `tests/fixtures/render.before-38.sha256` (30 sha256 lines of rendered
  SOULs and `automations.yaml`, three profiles), `tests/fixtures/render.before-54/` (the example
  profile's render: `bots/`, `labels.yaml`, `automations.yaml`, `FLOW.md`),
  `tests/fixtures/factory-guard.before-21.sh`, `tests/fixtures/test-factory-guard.before-21.sh`,
  `tests/fixtures/foreman.before-38.example.md`, the three `automations.v0.9.0.*.yaml` and
  `tests/fixtures/lock-before-start/gh.py`. Their producers are described only in comments of the
  test files that read them (for example `tests/owner_topic.sh` L7-9).
- Merging `main` into a topic branch is already the practice: 16 merge commits on
  `origin/factory/*` that are not on `main` (for example `0f35b59` "merge: bring main into #54",
  `Factory-Role: dev`; `7b2b5b1` "test: merge main into #45 tests", `Factory-Role: tests`). No
  topic branch has been rebased onto `main`. So this spec says **merge**, never rebase.

## User story

As the owner of a squad whose `main` moves while topics are in tests or dev, I want the tests and
dev bots to merge `main` into the topic branch, resolve the conflicts in their own lane, hand the
topic to each other when both lanes conflict, and re-freeze only the fixtures that `main` moved,
with a note that review checks, so that a topic reaches review without asking me for anything
that is only a merge or a stale fixture.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`: greps on the source instructions and on their
render (the example profile, as earlier topics do), and scripted git scenarios in a throwaway repo
that run the factory-guard `run:` script extracted from
`templates/.github/workflows/factory-guard.yml` as the "factory-guard" section does today (lanes
`specs/`, `tests/`, protected `.github/` and `.factory/`, `REF=factory/1-a`, `BASE_REF=main`,
`origin/main` set to the moved `main`). No check reads the kit's own history or `origin/main`
(#37). "Passes" means the guard script exits 0. Where a criterion below says a scenario runs a
git command or a check greps for a text that matches the #37 AC4 scan pattern (for example
`git merge-base --is-ancestor …`, `origin/main`), that is what the scenario does or what the
check looks for, not a line the test file holds literally: criterion 19 says how such strings
are built.

Words used below:

- **The update**: merging one commit of `main`, **`M`**, into a topic branch. **`U0`** is the
  topic branch head before the update's first commit. `M` and `U0` are full 40-character SHAs.
- **Lane of a conflicted file**: `tests` if its path starts with `{{tests}}`; `human` if it starts
  with `{{specs}}` or a protected path; `code` otherwise. Conflicted files are those listed by
  `git diff --name-only --diff-filter=U` during the merge (every path of a rename or
  modify/delete conflict counts).
- **A hand-off**: one of the two roles gives the topic to the other because it cannot finish the
  update in its own lane: dev to tests with `factory:ready-for-tests`, tests to dev with
  `factory:ready-for-dev`, always with the marker comment of criterion 8. Giving the topic to its
  normal next step once the update is finished is not a hand-off and carries no marker.
- **The update is finished** when `M` is an ancestor of the branch head and every re-freeze it
  needs (criterion 11) is pushed.

1. **A section in both SOULs.** Given `squad/bots/tests/SOUL.md` and `squad/bots/dev/SOUL.md`,
   when they are read, then each has a section headed `## Update from main` placed after
   `## My work` (the existing numbered steps keep their numbers, so the #21 and #37 checks keep
   passing). Each section holds the literal texts `git fetch origin {{release_branch}}`,
   `git merge-base --is-ancestor origin/{{release_branch}} HEAD`, `git merge --no-ff`,
   `git diff --name-only --diff-filter=U`, `never rebase` and `never force-push`. Rendered with
   the example profile, both SOULs hold `git merge-base --is-ancestor origin/main HEAD` and
   `tests/fixtures/`, and no `{{`.

2. **When it runs.** Given the tests SOUL, then its section says the update runs after its tests
   are committed and before it hands over to `factory:ready-for-dev`; given the dev SOUL, then its
   section says the update runs before dev waits for CI in step 2, and both say it also runs first
   when the role takes a topic whose latest trusted update marker (criterion 8) names an `M` that
   is not yet an ancestor of the branch head. The update is needed when
   `git merge-base --is-ancestor origin/{{release_branch}} HEAD` fails after the fetch. `M` is
   `origin/{{release_branch}}` at that moment, or, when such an open marker exists, the `main=` of
   that marker even if `main` moved since. Step 3 of tests ("Comment on the PR … Hand the issue
   over to `factory:ready-for-dev`") and step 4 of dev name the section.

3. **One two-parent merge, with the merging role's trailer.** Given both SOULs, then they say the
   update is a merge of one commit (`M`, or `D` in criterion 6) with `git merge --no-ff`, never a
   rebase, a squash, an octopus merge or a force-push, and each gives this fenced example with its
   own role (`Factory-Role: tests` in the tests SOUL, `Factory-Role: dev` in the dev SOUL; never a
   placeholder there), the `Factory-Role:` line in the final trailer block (the #21 rule:
   `tests/trailer_placement.sh` AC3 requires a SOUL's fenced example to hold
   `Factory-Role: <that role>` followed by `Co-Authored-By:`):
   ```
   merge: bring main <M7> into #<n>

   Refs #<n>

   Factory-Role: tests
   Co-Authored-By: A. Person <a.person@example.com>
   ```
   where `<M7>` is the first 7 characters of `M`. The merge commit always carries the role of the
   bot that makes it. Scenario: a clean merge of a moved `main` (with commits changing `tests/` and `src/`)
   with this message passes with `Factory-Role: tests` and with `Factory-Role: dev`, and
   `git log -1 --format='%(trailers:key=Factory-Role,valueonly)'` prints the role.

4. **Conflicts only in `tests/`.** Given conflicted files all in the `tests` lane, when tests holds
   the topic, then tests resolves them in the merge commit (`Factory-Role: tests`) with no
   hand-off. When dev holds it, then dev runs `git merge --abort`, pushes nothing for the update,
   and makes hand-off 1 to tests, which merges `M` and resolves. Scenario: topic and `main` change
   the same line of `tests/a.sh`; the merge resolved and committed with `Factory-Role: tests`
   passes; the same merge committed with `Factory-Role: dev` fails and lists `  - tests/a.sh`.

5. **Conflicts only in code.** Given conflicted files all in the `code` lane, when dev holds the
   topic, then dev resolves them in the merge commit (`Factory-Role: dev`) with no hand-off. When
   tests holds it, then tests runs `git merge --abort` and makes hand-off 1 to dev, which merges
   `M` and resolves. Scenario: topic and `main` change the same line of `src/a.sh`; the merge
   committed with `Factory-Role: dev` passes; with `Factory-Role: tests` it fails and lists
   `  - src/a.sh`.

6. **Conflicts in both `tests/` and code: dev prepares, tests merges.** Given conflicted files in
   both lanes (and none in the `human` lane), then the SOULs give this procedure:
   1. dev (after `git merge --abort`) commits on the topic branch, with `Factory-Role: dev`, each
      conflicted code file set to its resolved content, a file resolved by deleting it removed
      (`P`, subject `fix: resolve main's changes in code before merging main`, committed with
      `git commit --allow-empty`: it changes nothing when the topic already holds every
      resolution);
   2. dev creates `D`: a commit on top of `M` with exactly the content of `P` for those files
      (`git checkout -b update/<n>-<M7> <M>`, then, for each conflicted code file,
      `git checkout <P> -- <file>` when the file exists in `P`, and
      `git rm -q --ignore-unmatch -- <file>` when it does not, that is when dev resolved it by
      deleting it; the file may already be absent from `M`), committed with
      `git commit --allow-empty` (it changes nothing when every such file is already as in `P` on
      `M`) and `Factory-Role: dev`, and pushes it to the branch `update/<n>-<M7>`;
   3. tests merges `D` (not `M`) into the topic branch, resolves only the `tests` lane conflicts,
      commits with `Factory-Role: tests` and the message of criterion 3, pushes, then deletes the
      branch `update/<n>-<M7>`. It then re-freezes what needs it (criterion 11), which
      finishes the update; when dev held the topic, tests gives it back with
      `factory:ready-for-dev` and no marker.

   When dev holds the topic, this takes 1 hand-off (dev → tests after step 2). When tests holds
   it, 2 (tests → dev before step 1, dev → tests after step 2). Scenario: topic and `main` change
   the same line of `tests/a.sh` and of `src/a.sh`, and `main` also changes `src/b.sh`; after
   `P`, `D` and tests' merge of `D`: the guard passes on the PR range (it checks `P`, `D` and the
   merge); `git show --remerge-diff --no-renames --format= --name-only` of the merge prints only
   `tests/a.sh`; `M` is an ancestor of the head; the head's `src/a.sh` is `P`'s, `src/b.sh` is
   `main`'s, `tests/a.sh` is tests' resolution; no file holds a `<<<<<<<` line. Controls: a
   single merge of `M` that resolves both files fails with `Factory-Role: tests` (lists
   `  - src/a.sh`) and with `Factory-Role: dev` (lists `  - tests/a.sh`).

   Variant scenario ("deleted by main"): topic and `main` change the same line of `tests/a.sh`,
   `main` deletes `src/c.sh` and the topic changes it (a modify/delete conflict), and dev resolves
   it by deleting `src/c.sh`. Then `P` deletes `src/c.sh` and changes nothing else; step 2 runs
   `git rm -q --ignore-unmatch -- src/c.sh` and exits 0 (`git checkout <P> -- src/c.sh` would
   fail); `D` changes no file (`git diff-tree --no-commit-id --name-only -r <D>` prints nothing)
   and its tree is `M`'s (`git rev-parse <D>^{tree}` equals `git rev-parse <M>^{tree}`). After
   tests' merge of `D`: the guard passes on the PR range; the merge's `--remerge-diff` prints only
   `tests/a.sh`; `M` is an ancestor of the head; the head has no `src/c.sh`. A second variant,
   where `main` changes the same line of `src/c.sh` that the topic deletes and dev resolves by
   deleting it, gives a `P` that changes no file (the topic already deleted `src/c.sh`), a `D`
   that lists only `src/c.sh` (deleted) and the same guard result.

7. **Conflicts in `specs/` or a protected path go to a human.** Given at least one conflicted file
   in the `human` lane, whatever the others, when either role meets it, then it runs
   `git merge --abort`, pushes nothing for the update, makes no hand-off, and posts a "Needs a
   human" in the policy's format with **Rule:**
   `none: conflict with main in specs or a protected path` (a bot may ask for a human on top of
   the rules), the conflicted files listed, these three lines, where `<M7>` is the first 7
   characters of `M`, `<files>` the conflicted files of the `human` lane in backticks, and
   `<next>` the `factory:next` label:
   - **Question:** "`main` at `<M7>` conflicts with this topic in <files>, which no bot may
     resolve: will you bring the branch up to date with `main` yourself?"
   - **If `human:go`:** "{{owner}} has merged `<M>` into the topic branch, so that `<M>` is an
     ancestor of its head (a commit without `Factory-Role` is held to the dev lane: a conflict
     in both `{{tests}}` and code takes `Factory-Role: dev` commits for the code and a
     `Factory-Role: tests` merge, as in the Update from main section), and the topic resumes at
     `<next>`, which first checks that `<M>` is an ancestor of the head and asks again if it is
     not"
   - **If `human:no-go`:** "the topic and its PR are closed as not planned"

   then `<!-- factory:update-escalated main=<M> -->` and `<!-- factory:next=<the input label it
   took the topic with> -->`; then `factory:needs-human` and the lock removed in one
   `issue-labels` command, and the owner asked in Orca. Both SOULs hold that rule text. The
   No-go is the gatekeeper's existing `human:no-go` (close the issue and its PR as not planned),
   unchanged: this spec gives it no other meaning, since the gatekeeper is out of scope and the
   owner who wants the topic kept resolves the conflict and answers Go.

8. **The hand-off marker and the counter.** Given both SOULs, then each hand-off is an issue
   comment headed `### <emoji> <role> — Update from main, hand-off <k>`, saying what is done and
   what the other role must do, ending with the line
   `<!-- factory:update main=<M> from=<U0> handoff=<k> -->`, followed by
   `issue-labels --remove <its label>,factory:in-progress --add <the other role's input label>`.
   `<k>` is 1 plus the number of trusted issue comments (read with `forge.py comments`) holding a
   marker with the same `main=<M>`. The counter is per `M`: a later update, with another `M`,
   starts again at 1; markers with another `main=` are not counted. No new label is used: only
   `factory:ready-for-tests` and `factory:ready-for-dev`. Both SOULs hold the marker text
   `<!-- factory:update main=` and `handoff=`.

9. **Escalation after 2 hand-offs.** Given 2 trusted markers with `main=<M>` on the issue, when the
   role holding the topic cannot finish the update for `M` in its own lane (it would need hand-off
   3), then it makes no hand-off and posts a "Needs a human" with **Rule:**
   `none: update from main not finished after 2 hand-offs`, what is left, the two hand-off
   comments linked, these three lines (`<M7>`, `<next>` as in criterion 7, `<left>` what is left
   in a few words, for example "`tests/a.sh` still conflicts"):
   - **Question:** "the update from `main` at `<M7>` is not finished after 2 hand-offs (<left>):
     will you finish it yourself?"
   - **If `human:go`:** the same text as in criterion 7.
   - **If `human:no-go`:** the same text as in criterion 7.

   then `<!-- factory:update-escalated main=<M> -->` and `<!-- factory:next=<the label it would
   have handed over to> -->`, then `factory:needs-human` and the lock removed, and asks the owner
   in Orca. With 0 or 1 marker for `M` it hands off instead of escalating. Both SOULs hold that
   rule text and the number 2 in the same sentence as "hand-off".

10. **A re-freezable fixture.** Given the tests SOUL, then it defines a re-freezable fixture as a
    file or folder `F` under `{{tests}}fixtures/` for which all of these hold, and only these:
    (a) a check that reads `F` passes at `U0` and fails once the update's merge commit `G` is
    made; (b) a **producer** exists: one shell command, run from the root of a worktree, that
    writes `F`'s content at the path in `$OUT`; (c) the producer run on `U0` gives `F` as
    committed at `U0`, byte for byte (`cmp` for a file, `diff -r` for a folder); (d) the
    producer run on `U0` after `git checkout <G> -- <files>`, where `<files>` are the files
    changed by the named `main` commits (criterion 12; a file absent from `G` is removed), gives
    the same bytes as the producer run on `G`. A fixture for which (b), (c) or (d) fails, or that
    no `main` commit moved, is **not** re-frozen: tests escalates under rule `disagreement`, as
    for any change to a check's logic or expected meaning. The SOUL holds the words `producer`,
    `$OUT`, `cmp` and `disagreement` in that definition.

11. **Re-freezing, in its own commit, by tests only.** Given a re-freezable fixture, then tests
    writes the producer's output on `G` to `F` in a commit separate from the merge, subject
    `test: re-freeze fixtures after merging main`, `Factory-Role: tests`, changing only files
    under `{{tests}}fixtures/`, all listed in the note of criterion 12. A fixture that conflicts
    in tests' merge is resolved there with the topic's version (`git checkout --ours`) and
    re-frozen in that commit. No other file of `{{tests}}` changes in it. Scenario ("stale fixture,
    no conflict"): `main` changes `src/b.sh`, which the topic's fixture `tests/fixtures/f.txt`
    (producer `cat src/a.sh src/b.sh > "$OUT"`) records; a clean merge with `Factory-Role: dev`
    followed by the re-freeze commit with `Factory-Role: tests` passes; the same re-freeze commit
    with `Factory-Role: dev` fails and lists `  - tests/fixtures/f.txt`. When dev holds the topic
    and the merge needs a re-freeze, dev pushes its merge and makes hand-off 1 to tests; tests
    re-freezes, which finishes the update, and gives the topic back with `factory:ready-for-dev`
    and no marker.

12. **The PR note.** Given a re-freeze commit `Z`, then tests posts on the PR (with `gh`, as for
    other comments) one comment per update:
    ```
    ### 🧪 tests — Re-frozen fixtures
    **Update:** `main` at `<M>`, from `<U0>`, merge `<G>`, re-freeze `<Z>`.

    | Fixture | Producer | Moved by | Diff |
    |---|---|---|---|
    | `<F>` | `<producer>` | `<sha7>` <subject>, … | <`git diff --shortstat <U0> <Z> -- <F>`> |

    <!-- factory:refreeze main=<M> from=<U0> merge=<G> commit=<Z> -->
    ```
    with one row per re-frozen fixture, and in "Moved by" every `main` commit (in
    `git rev-list <U0>..<M>`) that changes a file the producer reads. The tests SOUL holds the
    heading, the table header line and `<!-- factory:refreeze main=`.

13. **Review confirms every change before Ready.** Given `squad/bots/review/SOUL.md`, then check 2
    (**Test integrity**) holds a paragraph starting `**Re-frozen fixtures:**` (the four checks
    keep their titles and order) that says: for each trusted `factory:refreeze` note on the PR,
    in an Orca worker on the topic's branch that changes and pushes nothing, review confirms
    (i) every "Moved by" commit is in `git rev-list <U0>..<M>` and `M` is an ancestor of
    `origin/{{release_branch}}`; (ii) `Z` has `Factory-Role: tests` and changes only the
    fixtures in the note; (iii) the producer on `U0` gives `F` at `U0`; (iv) the producer on
    `U0` after `git checkout <G> -- <files of the named commits>` gives `F` at `Z`, byte for byte;
    and (v) every commit on the PR whose subject is `test: re-freeze fixtures after merging main`
    has a note. If any point fails, review does not say Ready: it escalates under rule
    `disagreement`, naming the fixture and the point. Scenario, in a throwaway repo with the
    producer `cat src/a.sh src/b.sh > "$OUT"`, running (i)-(iv) as written: an honest re-freeze
    passes all four; a note that omits the `main` commit that changed `src/b.sh` fails (iv); a
    re-frozen fixture with one extra hand-written line fails (iv); a fixture that was hand-written
    at `U0` (not the producer's output) fails (iii); a "Moved by" commit that is a topic commit
    (not in `U0..M`) fails (i).

14. **Routine, not an escalation.** Given both SOULs, then the update section says that work on an
    update is not an attempt under `dev-attempts` and is never by itself a reason for
    `disagreement`; the only escalations of the update are criteria 7, 9, 10 and 13, plus
    `guard-violation` as today. After pushing update commits, the role checks the PR's
    `factory-guard` with `forge.py cr-checks`; dev step 3's `dev-attempts` sentence stays as is.

15. **FLOW and docs.** Given `squad/FLOW.md`, then "The rules of the game" has a rule 7 saying
    that tests and dev bring a topic branch up to date with `{{release_branch}}` by a merge,
    each in its own lane, hand the topic to each other at most twice per update, and that only a
    fixture `main` moved is re-frozen, with a PR note that review checks. Given
    `docs/bots/tests.md`, `docs/bots/dev.md` and `docs/bots/review.md`, then each says the same
    for its role in "What it does", and the "Asks you" line of tests and dev adds the two new
    reasons (a conflict in specs or a protected path; an update not finished after 2 hand-offs).
    Rendered with the example profile, `FLOW.md` holds the rule with `main`, and no `{{`.

16. **What does not change.** Hand-offs use no new label (criterion 8); `squad/labels.yaml` gains
    no label; `squad/forge.py` gains no verb; no new dependency. The guard workflow, the
    policies and every other protected path are not touched (factory-guard enforces it). Every
    existing check in `tests/` keeps passing, with the fixtures of the technical impact below
    refreshed. No #37 check changes: `tests/no_past_state.sh`, its scan pattern and its
    exemptions stay as they are (criterion 19).

17. **After a Go on an update escalation.** Given both SOULs, then each holds, as literal texts
    with the placeholders as written, the **Question** of criterion 7, the **Question** of
    criterion 9, the **If `human:go`** text and the **If `human:no-go`** text of criterion 7
    (`{{owner}}` and `{{tests}}` unrendered in the source; rendered with the example profile,
    no `{{` is left; texts are compared with runs of whitespace collapsed to one space, so a
    SOUL may wrap them), and `<!-- factory:update-escalated main=`. And each says: when the role
    takes a topic that does not carry `factory:needs-human` (criterion 18) and the issue holds a
    trusted `factory:update-escalated` marker, before anything else (its normal work and the
    check of criterion 2), it fetches the branch and runs
    `git merge-base --is-ancestor <M> HEAD` with the `main=` of the latest such marker (both
    SOULs hold that literal text). Exit 0: that update's merge is done; the role goes on with the
    update section from the re-freeze (criteria 10-12) when one is needed, else with its normal
    work. Non-zero: it makes no merge and no hand-off, and posts the same escalation again (same
    **Rule:**, **Question:**, **If** lines and markers, `<next>` the label it took the topic
    with), then `factory:needs-human` and the lock removed, and asks the owner in Orca.
    Scenarios: (a) the owner's way out of criterion 6's scenario, criterion 6's `P` and `D` made
    by hand with `Factory-Role: dev` then the merge of `D` resolving `tests/a.sh` with
    `Factory-Role: tests`, passes the guard and `git merge-base --is-ancestor <M> HEAD` exits 0;
    (b) the same single merge of `M` resolving both files with no `Factory-Role` fails and lists
    `  - tests/a.sh` (held to the dev lane); (c) on the topic branch before any merge,
    `git merge-base --is-ancestor <M> HEAD` exits 1.

18. **A topic waiting for a human is left alone.** On `main`, the tests and dev prechecks
    (`issue-take --any factory:ready-for-tests` / `factory:ready-for-dev`
    `--without factory:blocked`) do not exclude `factory:needs-human`, and an escalation under
    criterion 7 or 9 keeps the input label (COMMON step 5) and names it in `factory:next`, so
    the same role takes and locks the topic again at its next run, before the owner answers.
    Given both SOULs, then each holds, in its `## Update from main` section and before the first
    `git merge-base --is-ancestor <M> HEAD`, this literal text (whitespace collapsed as in
    criterion 17): "When the topic you took carries `factory:needs-human`, neither the check of
    an update escalation nor any other step of this section runs: remove only the lock with
    `python3 {{squad_home}}/forge.py issue-labels -R {{repo}} <n> --remove factory:in-progress`
    and end the run, with no comment, no merge, no Orca question and no other label change."
    The role reads the topic's labels with `forge.py issue-view` when it takes it. So the check
    of criterion 17 and the whole section run only on a topic without `factory:needs-human`;
    after the owner's answer the gatekeeper's relay removes that label, as today. Checks: the
    text is in both source SOULs (`{{squad_home}}` and `{{repo}}` unrendered) and in both
    SOULs rendered with the example profile (no `{{`), and in each it comes before the first
    `git merge-base --is-ancestor <M> HEAD`. Scenario, with a fake `gh` that records its calls
    and keeps the issue's state (as `tests/lock_before_start.sh` does): an issue carrying
    `factory:ready-for-tests`, `factory:in-progress` and `factory:needs-human`, with a trusted
    comment ending `<!-- factory:update-escalated main=<M> -->` where `<M>` is not an ancestor
    of the branch head; running the command of that text, extracted from the rendered tests
    SOUL (and from the dev SOUL with `factory:ready-for-dev`), with `<n>` replaced by the issue
    number, makes exactly one call that changes the issue, which removes `factory:in-progress`
    and adds nothing, and no comment call; the issue keeps `factory:needs-human`, its input
    label and its comments. Excluding `factory:needs-human` in the prechecks themselves is #61,
    out of scope here.

19. **The new test file passes the #37 scan as it is.** On `main`, `tests/no_past_state.sh`
    check "#37 AC4 — scan of tests/ finds no past-state read" runs
    `grep -rnE 'merge-base|origin/main|HEAD~|git diff .*main|rev-parse.*main'` (its `NPS_PAT`)
    over `tests/` and fails on any hit that is a code line, unless it is under `tests/fixtures/`,
    in `tests/no_past_state.sh`, or a `git update-ref` line of the factory-guard section of
    `tests/test.sh`; check "#37 AC6" also fails on any code line of `tests/*.sh` that runs
    `git -C "$KIT"` (or `cd "$KIT"` then `git`) with a history subcommand. Given
    `tests/update_from_main.sh` and any other new file under `tests/` outside `tests/fixtures/`
    that this topic adds, then no code line (a line whose first non-blank character is not `#`)
    matches that pattern: every string the checks need that would match (the SOUL texts of
    criteria 1, 2, 17 and 18, the scenarios' `git merge-base --is-ancestor <M> HEAD`, the
    `origin/main` ref the scenarios set, any `HEAD~`) is built from split pieces
    (`"merge""-base"`, `"origin""/main"`), held in a variable built that way, or read from the
    rendered SOUL, as `tests/no_past_state.sh` already builds `"origin""/main"`; and no line runs
    git on the kit (scenarios run in throwaway repos under `$TMP`). Checks: running
    `grep -nE` with `NPS_PAT` over each such file finds no line that does not start (after
    blanks) with `#`; "#37 AC4", "#37 AC5" and "#37 AC6" pass; `tests/no_past_state.sh` and
    `tests/test.sh`'s factory-guard section are unchanged by this topic (so no exemption is
    added).

## Out of scope

- Changing the tests and dev prechecks or `issue-take` so that they skip `factory:needs-human`
  topics: that is #61 (criterion 18 only makes the roles leave such a topic alone).
- Any change to `factory-guard` (root or template), the protected paths (`.github/`, `.factory/`)
  or the policy rules; no new policy rule (the escalations above use `none: …`, as the gatekeeper
  already does).
- Editing a check's logic or expected meaning: still rule `disagreement`.
- Resolving conflicts in `specs/` or a protected path: still a human.
- Merging the PR, auto-merge, the release's merge method.
- How fixtures are frozen in the first place (#37), and refreshing a fixture that the topic's own
  change moves (not a `main` commit).
- Rebasing, force-pushing, squashing a topic branch.
- New tools, scripts, labels, forge verbs or dependencies.
- The spec, spec-review, gatekeeper and release roles.

## Technical impact

- `squad/bots/tests/SOUL.md`, `squad/bots/dev/SOUL.md`: a new `## Update from main` section
  (criteria 1-12, 14, 17, 18); one clause in tests step 3 and dev step 4 naming it.
- `squad/bots/review/SOUL.md`: the `**Re-frozen fixtures:**` paragraph in check 2 (criterion 13).
- `squad/FLOW.md`: rule 7 (criterion 15).
- `docs/bots/tests.md`, `docs/bots/dev.md`, `docs/bots/review.md` (criterion 15).
- `tests/`: a new `tests/update_from_main.sh` sourced by `tests/test.sh`, check names starting
  with `#60 ACn`, scenarios in `$TMP` only. It holds no code line matching the #37 AC4 scan
  pattern: strings such as `merge-base` and `origin/main` are built from split pieces or read
  from the rendered SOULs (criterion 19). No #37 check, pattern or exemption changes.
- The SOUL and FLOW changes move `tests/fixtures/render.before-54/` (it holds `bots/` and
  `FLOW.md`) and `tests/fixtures/render.before-38.sha256` (it holds the tests, dev and review
  SOULs' sha256). The tests role refreshes them once, as produced by this topic's
  `squad/render.py`, as #41 did for `render.before-38.sha256`; this is the topic's own change, not
  an update re-freeze.
- Data formats: the three issue/PR comment markers `<!-- factory:update main=… from=… handoff=… -->`,
  `<!-- factory:update-escalated main=… -->` (it does not start with `factory:update main=`, so the
  hand-off counter of criterion 8 never counts it) and
  `<!-- factory:refreeze main=… from=… merge=… commit=… -->`. A short-lived branch
  `update/<n>-<M7>`, deleted after use. No stored user data changes. No dependency.

## Risks

- **self-change**: the PR changes `squad/`, which every squad picks up with "update"; a human reads
  the diff before release.
- **guard-violation**: a bot that resolves a file outside its lane in a merge, or re-freezes as dev,
  turns `factory-guard` red, which escalates as today. Criteria 3-6 and 11 show the commit
  sequences that pass; the guard is the backstop.
- **disagreement**: now also used when a stale fixture is not re-freezable (criterion 10) and when
  review cannot confirm a re-freeze (criterion 13). A producer that is not deterministic (dates,
  absolute paths) fails (c) and escalates instead of being re-frozen: safe, but noisy until such
  fixtures have a stable producer.
- **dev-attempts**: update work is not an attempt (criterion 14), so the rule keeps counting only
  attempts at making the tests pass.
- **disagreement** (tests): the new checks need git commands and SOUL texts that match the #37
  scan pattern. Adding an exemption to that scan would change a check's logic; criterion 19
  avoids it by building those strings from pieces. The cost is test code that is slightly less
  direct to read; a literal slip turns "#37 AC4" red in `bash tests/test.sh`, before review.
- **review-rounds**: unchanged; a review → dev return is not a hand-off.
- A topic held by tests with conflicts in both lanes needs both hand-offs before any surprise;
  anything more (for example a second conflict found while finishing) escalates at once
  (criterion 9). Yoan chose that cap.
- After a Go on criterion 7 or 9, a topic whose branch the owner did not bring up to date goes
  straight back to `factory:needs-human` (criterion 17): no dead end. While the topic carries
  `factory:needs-human`, the role that takes it again (the prechecks do not exclude that label
  until #61) only removes its lock and posts nothing (criterion 18), so the escalation is posted
  and asked in Orca once per owner answer, never once per run: no loop of comments, Orca
  questions or bot attempts. Until #61, such a topic still costs one short run per automation
  interval. A
  resolution the owner makes in a protected path turns `factory-guard` red whatever the trailer;
  the gatekeeper then escalates under `guard-violation` as today, and the owner decides.
- `main` moving during an update: the update keeps its `M` (criterion 2); a newer `main` is a new
  update with its own counter, so a very busy `main` can cause repeated updates, each bounded.
- `.factory/project.yaml` says `release.merge: rebase`; topic branches with merge commits have
  already been merged (PR #56 held `0f35b59` and landed as the single commit `714ed3b`). This spec
  does not change the merge method.

## Open questions

None.
