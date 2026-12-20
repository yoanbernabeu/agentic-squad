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
  in `.factory/policy.yaml` allows (default: 3 attempts), or when `factory-guard` fails (rule
  `guard-violation`).

## What it does

1. Finds the PR, the branch and, if any, the fixes requested by review (only comments from trusted authors count).
2. Starts an Orca worker that:
   - reads the spec and the tests;
   - changes the code, and only the code;
   - makes every check pass: install, lint, tests, build;
   - commits, pushes and waits for CI.
3. Once CI is green, takes the PR out of draft, comments a summary of the changes and hands
   over to review.

If a test looks wrong to it, it says so and lets a human or the tests bot decide.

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
