# review

<img src="../../squad/bots/review/avatar.png" width="220" align="right" alt="The review robot: a flat inspector cap, a red tie and a clipboard">

The inspector. Review does one code review, in a fresh context, before anything ships: spec
compliance, test integrity, security and quality.

## At a glance

- **Wakes up on:** `factory:in-review`. Checked every 3 minutes by default (see [`schedule.every_minutes`](../configuration.md)).
- **Reads:** the issue, the spec, the full PR diff, the CI result and the code around the diff.
  Not the other bots' exchanges.
- **May change:** nothing. It comments.
- **Hands over to:** the [gatekeeper](gatekeeper.md) with `factory:gate` when the code is ready,
  or back to [dev](dev.md) with `factory:ready-for-dev`.
- **Asks you:** when the round trips with dev pass the threshold of rule `review-rounds` in
  `.factory/policy.yaml` (default: more than 2 round trips).

## What it does

It checks, in this order:

1. **Spec compliance:** is every acceptance criterion implemented and covered by a test? Does the
   code do anything the spec does not ask for?
2. **Test integrity:** were the tests changed after the tests bot's commit? Does the code hide
   workarounds, like special cases for tests or hard-coded values that match the expectations?
   Does a test depend on the code before this change, through a merge-base, a previous commit,
   `origin/main` or a diff against main? It should compare with a frozen copy kept in
   `tests/fixtures/` instead. When tests re-froze a fixture after merging `main`, review checks
   its PR note itself: every change in the re-frozen fixture must come from a named `main` commit,
   which it confirms by running the fixture's producer. If it cannot, it does not say ready.
3. **Security:** user input shown without escaping, injection, authentication and permissions,
   secrets, stored data.
4. **Quality:** readability, consistency with the surrounding code, forgotten edge cases.

When you already gave a release Go, it also runs the **Release Go check**: it compares, file by
file, the topic's own changes on the commit you approved with those on the current head, and
records on the PR whether only `main` came in. The check never changes its verdict; it tells
the gatekeeper whether your Go still holds.

Your Go also holds when the topic's entry in `CHANGELOG.md` is unchanged, still under
`## [Unreleased]`, and only its surroundings moved: `main` shipped a version, or another topic
added its own entry next to it. The check's line for the file then ends with `(entry moved)`. This
is only for the `CHANGELOG.md` at the root of the repo, with `## [Unreleased]` and `## [x.y.z]`
headings. Any other changelog is compared strictly, with the lines around each change, like every
other file.

Its verdict is a PR comment, summarised on the issue: **ready**, with the checks done, or
**fixes needed**, as a numbered list where each point gives the file and line, the scenario
that breaks and the expected behaviour.

With [`arbitrate`](../configuration.md#settling-disputes-between-bots) on, a dispute with tests or dev on
a criterion goes to the [gatekeeper](gatekeeper.md) before you. Review reads the topic's arbitration even
though it starts from a fresh context, and does not reopen what was settled.

With [`owner_may_skip_tests`](../configuration.md#skipping-new-tests) on and a spec you approved without new
tests, review runs every declared check again itself and posts the results. It never says ready when one
does not pass, or when dev did not post its own on the same commit. Code that a test can cover sends the
topic back to tests.

## What it never does

- Fix the code itself.
- Approve or merge the PR.
- Raise a remark it cannot back with a line and a concrete scenario. No style or taste remarks.

## Why it works this way

One careful review that only reports real problems is worth more than many noisy ones. Starting
from a fresh context, it reads the change as it is, not as dev explained it.

## Its instructions

[`squad/bots/review/SOUL.md`](../../squad/bots/review/SOUL.md), plus the
[rules shared by the whole squad](../../squad/bots/COMMON.md).
