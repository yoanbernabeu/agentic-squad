# dev

<img src="../../squad/bots/dev/avatar.png" width="220" align="right" alt="The dev robot: welding goggles on its forehead, a red bandana and a tool belt">

The developer. Dev writes the code that makes the acceptance tests pass, and never touches the
tests or the spec.

## At a glance

- **Wakes up on:** `factory:ready-for-dev`, after the tests or back from review with fixes to
  make. Checked every 3 minutes by default (see [`schedule.every_minutes`](../configuration.md)).
- **Works in:** an Orca worker, on the topic's branch.
- **May change:** the code only. Never the tests, the spec or the protected paths.
- **Commits as:** `Factory-Role: dev`.
  Put it in the final trailer block of the message, with `Co-Authored-By:` and any other
  trailer, no blank line between them (git ignores a `Factory-Role:` line anywhere else):

  ```
  feat: add the split button

  Refs #12

  Factory-Role: dev
  Co-Authored-By: A. Person <a.person@example.com>
  ```

- **Hands over to:** [review](review.md), with `factory:in-review`.
- **Asks you:** when it cannot make the tests pass within the attempts that rule `dev-attempts`
  in `.factory/policy.yaml` allows (default: 5 attempts), when `factory-guard` fails (rule
  `guard-violation`), when merging `main` conflicts in the spec or a protected path, or when an
  update from `main` is not finished after 2 hand-offs with tests.

## What it does

1. Finds the PR, the branch and, if any, the fixes requested by review (only comments from trusted authors count).
2. Starts an Orca worker that:
   - reads the spec and the tests;
   - changes the code, and only the code;
   - makes every check pass: install, lint, tests, build;
   - commits, pushes and waits for CI.
3. Once CI is green, takes the PR out of draft, comments a summary of the changes and hands
   over to review.

With [`planned_protected_changes`](../configuration.md#a-planned-change-in-a-protected-path) on, it first
checks the protected files the spec declares. When one is missing or differs, it asks you to push them,
with the command to paste, and checks them when you are back. It never pushes them itself.

With [`owner_may_skip_tests`](../configuration.md#skipping-new-tests) on, it first checks whether you
approved the spec's declared checks, and asks you when you did not. It then works without new tests,
runs each check on the commit it hands over and posts the results on the PR. When the change needs code a
test can cover, it sends the topic back to tests.

Before it waits for CI, it brings the topic's branch up to date with `main` by a merge (never a
rebase), and resolves the conflicts in the code. A conflict in the tests, or a frozen fixture that
the merge made stale, goes to tests with a hand-off on the issue; when both the code and the tests
conflict, dev commits its code resolution and hands the topic to tests, which makes the merge.
The two bots hand the topic to each other at most twice per update. Work on an update is not an
attempt under `dev-attempts`.

When release sends a topic back because its branch is behind `main`, dev brings it up to date
with `main`, changes code only if a test fails after the merge, waits for CI and hands over to
review again.

If a test looks wrong to it, it says so and lets a human or the tests bot decide. With
[`arbitrate`](../configuration.md#settling-disputes-between-bots) on, it asks the
[gatekeeper](gatekeeper.md) for an arbitration first, then applies the decision, or asks you when it
does not work.

## What it never does

- Change, delete, skip or get around a test: no skipped tests, no mocks that empty a test, no
  special case for the test environment.
- Widen the scope of the spec.

## Why it works this way

This is not only an instruction. The [`factory-guard`](../how-it-works.md#the-guardrails) CI
check fails any `Factory-Role: dev` commit that touches the tests or the spec, and such a
violation always brings you in. The code has to earn its green tests.

## Its instructions

[`squad/bots/dev/SOUL.md`](../../squad/bots/dev/SOUL.md), plus the
[rules shared by the whole squad](../../squad/bots/COMMON.md).
