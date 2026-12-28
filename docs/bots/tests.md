# tests

<img src="../../squad/bots/tests/avatar.png" width="220" align="right" alt="The tests robot: a red and white striped hard hat with a bulb on top, and a glowing test block in its hands">

The tester. Tests writes the acceptance tests from the spec, before any code exists, and proves
that they fail for the right reason.

## At a glance

- **Wakes up on:** `factory:ready-for-tests`. Checked every 3 minutes by default (see [`schedule.every_minutes`](../configuration.md)).
- **Works in:** an Orca worker, on the topic's branch.
- **May change:** the tests only: what `paths.tests` names in your profile, `tests/` by default, or a
  list of folders and patterns for
  [tests next to the code](../configuration.md#tests-next-to-the-code).
- **Commits as:** `Factory-Role: tests`.
  Put it in the final trailer block of the message, with `Co-Authored-By:` and any other
  trailer, no blank line between them (git ignores a `Factory-Role:` line anywhere else):

  ```
  test: add acceptance tests for #12

  Refs #12

  Factory-Role: tests
  Co-Authored-By: A. Person <a.person@example.com>
  ```

- **Hands over to:** [dev](dev.md), with `factory:ready-for-dev`.
- **Asks you:** when a criterion of the spec cannot be tested, or when it would need to change
  an existing check not listed in the spec's "Existing checks changed" (rule `disagreement`), when
  `factory-guard` fails (rule `guard-violation`), when merging `main` conflicts in the spec or a
  protected path, or when an update from `main` is not finished after 2 hand-offs with dev.

## What it does

1. Finds the PR and the topic's branch.
2. Starts an Orca worker that:
   - writes at least one test per acceptance criterion, named after it (for example
     `AC2 — splitting 10.00 between 3 people adds up to 10.00`);
   - runs your install and test commands, and checks that the new tests fail because the
     behaviour is missing or wrong, not because of a syntax or import error. This is the *Red*
     phase. A test that already passes is reported: either the criterion is already covered, or
     the test is wrong;
   - changes an existing check only when the spec lists it under "Existing checks changed":
     exactly the listed checks and what follows directly from them (their fixtures, a frozen
     copy). Any other existing check it would need to change, it asks you (rule `disagreement`);
   - commits and pushes.
3. Comments on the PR with a "criterion → test" table and an excerpt of the failures, and lists
   every existing check it changed, next to the line of "Existing checks changed" that allows it.

Before it hands over, it brings the topic's branch up to date with `main` by a merge (never a
rebase), and resolves the conflicts in the tests (`paths.tests`). A conflict in the code goes to dev with a
hand-off on the issue; when both the code and the tests conflict, dev prepares the code and tests
makes the merge. The two bots hand the topic to each other at most twice per update. When a frozen
copy in `tests/fixtures/` is stale only because of a `main` commit, and its producer gives it back
byte for byte, tests re-freezes it in its own commit and posts a note on the PR naming the `main`
commits that moved it.

With [`arbitrate`](../configuration.md#settling-disputes-between-bots) on, a dispute with dev or review on a
criterion goes to the [gatekeeper](gatekeeper.md) before you. When an arbitration asks tests to act, it
does that step only and leaves the rest of its suite as it is. A criterion it cannot test still comes to
you: that is about the spec.

With [`owner_may_skip_tests`](../configuration.md#skipping-new-tests) on, a topic you approved without new
tests skips this step. When dev or review finds a behaviour a test can cover, the topic comes back here:
tests covers the criteria they name and any other it can, and the rest keep their declared check. An
update from `main` handed over by dev on such a topic is only the update.

## What it never does

- Write the code that makes its tests pass.
- Weaken a criterion of the spec. If a criterion cannot be tested, it asks instead of
  interpreting it.
- Make a test depend on the code before this change: a merge-base, a previous commit,
  `origin/main` or a diff against main. Such a test passes on its own branch, then blocks every
  later topic that changes the same files on purpose. A repository the test creates itself in a
  temporary folder is fine. To prove that a behaviour did not change, it compares with a frozen
  copy kept in `tests/fixtures/`, as
  [#30](https://github.com/yoanbernabeu/agentic-squad/issues/30) does.

## Why it works this way

Tests written first, from the spec, say what "done" means before anyone is tempted to adjust it.
Proving they fail first shows they actually test something. And since the dev may never touch
them, the code has to meet the tests, not the other way round.

## Its instructions

[`squad/bots/tests/SOUL.md`](../../squad/bots/tests/SOUL.md), plus the
[rules shared by the whole squad](../../squad/bots/COMMON.md).
