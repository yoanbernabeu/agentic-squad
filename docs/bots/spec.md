# spec

<img src="../../squad/bots/spec/avatar.png" width="220" align="right" alt="The spec robot: a green draftsman visor, a pencil behind its head and a little reading lamp on its antenna">

The writer. Spec turns an approved topic into a testable spec, versioned on the topic's branch
and opened as a draft PR. Every test and every line of code that follows is checked against it.

## At a glance

- **Wakes up on:** `factory:ready-for-spec` (a new spec) or `factory:spec-changes` (a spec to
  fix). Checked every 3 minutes by default (see [`schedule.every_minutes`](../configuration.md)).
- **Works in:** an Orca worker, on the branch `factory/<n>-<slug>`.
- **May change:** the specs folder only (`specs/` by default).
- **Commits as:** `Factory-Role: spec`.
  Put it in the final trailer block of the message, with `Co-Authored-By:` and any other
  trailer, no blank line between them (git ignores a `Factory-Role:` line anywhere else):

  ```
  docs: add spec for #12

  Refs #12

  Factory-Role: spec
  Co-Authored-By: A. Person <a.person@example.com>
  ```

- **Hands over to:** [spec-review](spec-review.md), with `factory:spec-review`.
- **Asks you:** when spec-review stops converging (a point comes back, or a round asks for more
  changes than the previous one), or past the ceiling of rule `spec-rounds` in
  `.factory/policy.yaml`. The template default is "spec-review stops converging …, or
  more than 5 round trips"; a policy with only a number keeps the count alone.

## What it does

For a new spec:

1. Reads the topic, the PO's brief and your decision, comments included (only those from trusted authors).
2. Starts an Orca worker that creates the topic's branch and writes `specs/<n>-<slug>.md`:
   - **Context**, with a link to the issue;
   - **User story**: "As a…, I want…, so that…";
   - **Acceptance criteria**, numbered, in *Given / When / Then* form, each one checkable by an
     automated test and precise about values and edge cases;
   - **Out of scope**;
   - **Existing checks changed**: every existing check of the tests (`paths.tests`, `tests/` by
     default: a test suite or one of its fixtures) that the new criteria contradict on
     purpose, with the file, the check's name, the issue that added it and why it changes. The section is always there: it says `None` when
     the spec changes no existing check;
   - **Protected files**, only with
     [`planned_protected_changes`](../configuration.md#a-planned-change-in-a-protected-path) on: the files
     in a protected path that you will push yourself, each a copy of another file or with its exact
     content, or `None`;
   - **No new automated test**, only with
     [`owner_may_skip_tests`](../configuration.md#skipping-new-tests) on, and only when no
     criterion can be covered by a test: the reason, and the CI check or command that checks each one;
   - **Technical impact**: files involved, stored data format, dependencies, and the estimated
     size of the code change outside the tests;
   - **Risks**, referring to the rules of your policy;
   - **Open questions**, empty if there are none.
3. Commits, pushes and opens a draft PR that closes the issue.
4. Comments on the issue with the PR link and a summary of the criteria.

For a spec to fix, it reads spec-review's verdicts on the PR, then checks rule `spec-rounds`:
a point spec-review tagged `[recurring]`, a round with more points than the previous one, an
untagged point, or a round past the ceiling makes it ask you, with the signal named. Otherwise it
applies the fixes on the same branch and answers point by point. Your Go covers one verdict: the
next one is checked again. When you said Go to correct a declared check that cannot be run, it does only
that, and this is not a round.

## What it never does

- Write tests or code. It only changes the specs folder, and the
  [`factory-guard`](../how-it-works.md#the-guardrails) check makes sure of it.

## Why it works this way

The acceptance criteria are the contract of the whole line: [tests](tests.md) writes one test
per criterion, [dev](dev.md) makes them pass, [review](review.md) checks each one is really
done. A vague criterion would let every later step interpret it.

## Its instructions

[`squad/bots/spec/SOUL.md`](../../squad/bots/spec/SOUL.md), plus the
[rules shared by the whole squad](../../squad/bots/COMMON.md).
