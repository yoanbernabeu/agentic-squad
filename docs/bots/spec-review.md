# spec-review

<img src="../../squad/bots/spec-review/avatar.png" width="220" align="right" alt="The spec-review robot: dark brown cardboard, large round spectacles, a monocle on a chain and a magnifying glass">

The proofreader. Spec-review reads every spec with fresh eyes, before a single test is written.
It is the cheapest place to catch a mistake.

## At a glance

- **Wakes up on:** `factory:spec-review`. Checked every 3 minutes by default (see [`schedule.every_minutes`](../configuration.md)).
- **Reads:** the original issue, the spec in the PR and the current code, plus its own earlier
  verdicts on the PR, only to tag points.
- **May change:** nothing. It comments.
- **Hands over to:** the [gatekeeper](gatekeeper.md) with `factory:gate` when the spec is
  approved, or back to [spec](spec.md) with `factory:spec-changes`.
- **Asks you:** never directly. A dispute with another bot goes to you (rule `disagreement`).

## What it does

It starts from a fresh context on purpose: it reads neither the exchanges between the PO and
spec, nor the PR history, except its own earlier verdicts on the PR, only to tag points. Then it
checks:

1. **Fidelity to the problem:** does the spec answer the issue, no more, no less?
2. **Testability:** can each criterion be checked by an automated test, with precise values?
3. **Edge cases:** empty, zero, negative, very large, existing stored data, concurrent use.
4. **Consistency with the code:** does the spec change an existing behaviour without saying so?
5. **Risks:** does the spec flag every rule of your policy that applies?
6. **Existing checks:** it reads the tests (`paths.tests`, `tests/` by default) and looks for every
   existing check the new criteria contradict. Each one must be listed under "Existing checks changed", with why it changes; a
   check not listed, or a missing section, means changes requested.

With [`owner_may_skip_tests`](../configuration.md#skipping-new-tests) on, a spec may declare how each
criterion is checked instead of by a new test. Spec-review refuses the declaration when a test could cover
a criterion, when a check does not prove its criterion, or when a command is not safe to run.

Its verdict goes on the PR and is summarised on the issue: **spec approved**, with what it
checked, or **changes requested**, as a numbered list where each point is precise and
actionable. Each point of "changes requested" is tagged `[new]` or
`[recurring] (round <r>, point <p>)` when it asks again for a change one of its earlier verdicts
already asked for: that is how [spec](spec.md) sees whether the rounds still converge.

## What it never does

- Edit the spec itself.
- Ask for changes of style or taste. If it doubts a point is a real problem, it leaves it out.

## Why it works this way

Whoever writes never checks. A reviewer that read the whole conversation would be swayed by it;
a fresh one reads the spec as the tests bot and the dev will.

## Its instructions

[`squad/bots/spec-review/SOUL.md`](../../squad/bots/spec-review/SOUL.md), plus the
[rules shared by the whole squad](../../squad/bots/COMMON.md).
