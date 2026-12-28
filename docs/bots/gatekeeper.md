# gatekeeper

<img src="../../squad/bots/gatekeeper/avatar.png" width="220" align="right" alt="The gatekeeper robot: a navy body, a railway signalman cap, a red flag and a green flag">

The signalman. The gatekeeper applies your policy at each checkpoint: the line goes on, or it
stops and waits for you. It also relays your decisions, so the line starts again exactly where
it stopped.

## At a glance

- **Wakes up on:** `factory:gate`, checked every 3 minutes by default (see [`schedule.every_minutes`](../configuration.md)), and on `factory:needs-human` issues
  that carry `human:go` or `human:no-go`, checked every 2 minutes by default (see [`schedule.every_minutes`](../configuration.md)).
  Its "Waiting topics" check looks every 15 minutes for `factory:blocked` topics that can move on.
- **Reads:** your policy, `.factory/policy.yaml`.
- **May change:** labels and comments. It never touches the code or the spec.
- **Hands over to:** the next step, or to you with `factory:needs-human`.
- **Asks you:** whenever a rule of your policy applies, and before a release, and again when the topic's own changes differ from the ones you approved.

## What it does

At a checkpoint, it looks at where the topic stands:

- **After spec-review**, the spec approved and no code yet: it applies the `spec`, `process` and
  `size` rules of your policy. No rule applies: the topic goes to [tests](tests.md). At least
  one: it asks you, and shows the spec's "Existing checks changed" section when it is not
  `None`. The section alone never makes it ask you. With `decide_on_spec` on, it **always** asks
  you here (see [the spec gate](#the-spec-gate-with-decide_on_spec)). With
  [`planned_protected_changes`](../configuration.md#a-planned-change-in-a-protected-path) on, it also
  asks when the spec declares protected files, and lists the ones you will push. With
  [`owner_may_skip_tests`](../configuration.md#skipping-new-tests) on, it always asks when the spec
  declares no new test, and shows how each criterion is checked instead. On your Go, it checks that the
  spec did not change, then sends the topic straight to [dev](dev.md).
- **After review**, the code approved: it checks the `process` and `size` rules (diff size, CI,
  review rounds, `factory-guard`), then always the `release` rule. It asks you whether to ship,
  and records the commit you approve. After an update from `main`, your Go holds without a new
  question when review's "Release Go check" shows that only `main` came in and CI is green;
  otherwise it asks you again, naming what differs. With CI green, your Go also holds when the
  topic's entry in `CHANGELOG.md` is unchanged, still under `## [Unreleased]`, and only its
  surroundings moved. A Go that covered `large-diff` also holds when only `main` came in, even if the
  line count moved: the comment that says so gives both counts, the one you approved and the one now.
  It still asks you when that Go did not cover `large-diff`, or when one of the counts cannot be read.
  With `planned_protected_changes` on, a guard that is red only for the files you
  pushed as planned counts as green: the question names them.

When it asks, it names the rule that applies and the decision expected. In Orca, the question holds
[what you need to decide](../how-it-works.md#where-you-come-in): what changes, the risk, what was
checked and what each answer does.

When you decide:

- **Go:** it removes `factory:needs-human`, adds the label of the next step and comments the
  decision, quoting what you wrote.
- **Go on a split plan:** when the question was the [PO's split plan](po.md#large-topics), it
  first runs `squad forge issue-split`, which creates the sub-topics from the plan you approved,
  then labels the topic `factory:split` and comments the numbers. The helper refuses (and
  creates nothing) when the plan was edited after the question, when the question itself was
  edited, or when the topic does not carry your Go. On a refusal, or when a forge call fails
  midway, the gatekeeper asks you again whether to run it on the same plan: a new run completes
  the sub-topics already created and never creates one twice; a No-go closes the topic.
- **No-go:** it comments the decision and closes the issue as not planned, and the linked PR
  too. Then it closes the feedback issues linked to the topic as not planned, with a short
  message for the user that says the topic will not be done and why, unless another open topic
  links them.
  Then it runs the same waiting-topics scan as [release](release.md): each topic labelled
  `factory:blocked` whose dependencies are all closed is unblocked, and you are asked about a
  dependency closed as not planned or not found. When you say Go to that question, the topic loses
  `factory:blocked` and resumes where it stopped.
- **No-go on a split topic:** its open sub-topics are closed as not planned too. A No-go on one
  sub-topic is noted on the original topic; on the last one, the original topic is closed.

Every 15 minutes, the "Waiting topics" check applies the same scan rules to the topics that wait
for others: one whose dependencies all shipped is unblocked, and you are asked, once, about a
dependency closed as not planned or not found. When there is nothing to do, no session starts.

A sub-topic goes through every other rule of your policy (spec, process, size, `self-change`,
`security`, `release`) exactly as any topic: only its product Go is covered by your Go on the
split. A sub-topic written by hand, by discovery or by a bot gets its own Go, as any topic.

## The spec gate with `decide_on_spec`

With [`decide_on_spec: true`](../configuration.md#deciding-on-the-spec) in your policy, the
gatekeeper always asks you after spec-review, in one question that covers the product Go and any other
rule that applies: what changes, what is out of scope, the size, and a link to the spec. It asks even
when you gave a Go at intake, when the topic is a piece of a split you approved, when it carries
`owner:topic`, or when it never went through intake.

- **Go:** the tests are written from this spec. The gatekeeper records the exact version of the spec
  you were shown. If the spec changed between the question and your answer, it asks you again.
- **No-go:** the topic and its PR are closed as not planned.
- **The topic comes back to the gate:** your Go holds, without a new question, only when the spec's
  text is the same and every rule that applies now was in the question you answered. Otherwise it asks
  again and says what changed.

## Disputes between bots with `arbitrate`

With [`arbitrate`](../configuration.md#settling-disputes-between-bots) on, tests, dev and review
bring it their disputes at `factory:gate`, before you are asked. It decides once, within the spec you
approved, and sends the topic to the bot that must act; or it passes the question to you, with both
positions. It never changes the code, the tests or the spec for it. When it asks you for the release Go,
the question lists the topic's arbitrations; one made after your Go makes it ask again.

## What it never does

- Judge the quality of the work. That is what [spec-review](spec-review.md) and
  [review](review.md) are for. The one exception is the disputed point of an arbitration.
- Waive a rule because the change "looks safe". When in doubt, it asks you.

## Why it works this way

Where the line stops is your call, written once in your [policy](../configuration.md#the-policy),
not a bot's mood. The gatekeeper applies it at every checkpoint, and the other bots
apply the rules that concern them, so the same rules hold all along the line.

## Its instructions

[`squad/bots/gatekeeper/SOUL.md`](../../squad/bots/gatekeeper/SOUL.md), plus the
[rules shared by the whole squad](../../squad/bots/COMMON.md).
