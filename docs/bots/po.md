# po

<img src="../../squad/bots/po/avatar.png" width="220" align="right" alt="The po robot: a small bowler hat, a paper compass on its chest and a long kraft coat">

The product owner. The PO qualifies every new topic, whether discovery or a human opened it,
and brings it to you with a reasoned recommendation. Nothing is built before your Go.

## At a glance

- **Wakes up on:** `factory:intake`. Checked every 3 minutes by default (see [`schedule.every_minutes`](../configuration.md)).
- **May change:** issues only, by commenting. It reads the code, it never changes it.
- **Hands over to:** you, with `factory:needs-human`. After your Go, the
  [gatekeeper](gatekeeper.md) sends the topic to [spec](spec.md).
- **Asks you:** always, for every topic (rule `product-go-no-go`), with two exceptions, both off by
  default. With `decide_on_spec`, it does not ask about the topics you opened: you decide at the
  spec gate (see [deciding on the spec](#deciding-on-the-spec)). The other: you turned
  `skip_for_owner_topics` on and the topic carries `owner:topic` added by you: then, when the
  size is S or M, the recommendation is Go, the brief has no question and no other rule applies,
  it sends the topic straight to spec (see [your own topics](#your-own-topics)). For a large
  topic, it asks you once for the whole split (see [large topics](#large-topics)).

## What it does

Before anything else, it reads the topics this one waits for (trusted `Depends on #n` lines,
see [how it works](../how-it-works.md#topics-that-depend-on-other-topics)). If one is still open,
it adds `factory:blocked`, checks once more, then posts a short "Waiting" comment that lists
them, writes no brief and lets go of the topic: it moves on by itself when they ship. A
dependency closed as not planned or not found is named in the brief's evidence.

1. Reads the topic. If a human opened it, it restates it as a problem, not a solution.
2. Enriches it: related feedback, the current state of the code, related topics already shipped
   or in progress.
3. Posts an opportunity brief as a comment:
   - **Problem:** who, when, and what it costs them.
   - **Evidence:** links and numbers.
   - **Hypothesis:** "if we do X, then Y".
   - **Success criterion:** how we will know it is solved, in a way anyone can check.
   - **Scope:** what is in, what is out.
   - **Size** (S, M or L) and **its recommendation**, Go or No-go, with its reason in one
     sentence.
4. Asks at most three questions, when something is missing that only you can tell.
5. Asks for your decision, in Orca under "Needs you" and on the issue.

You can answer "Go, after #47" in Orca: the PO records #47 as a dependency, blocks the topic and
relays your Go, and the topic starts by itself soon after #47 ships (see
[how it works](../how-it-works.md#topics-that-depend-on-other-topics)).

If you answer its questions and put `factory:intake` back, it updates the brief and asks again.

## Your own topics

By default the PO asks you for a Go on every topic, even one you opened yourself and already
want. You can let it skip that question on topics you mark as yours. It is off by default.

**Opt in.** In `.factory/policy.yaml`, add the key to the `product-go-no-go` rule, then run the
squad's update (ask the foreman for "update", then "sync") so the bots are rendered again; until
then the PO keeps asking:

```yaml
always:
  - id: product-go-no-go
    when: "a new topic leaves intake (the PO's opportunity brief)"
    why: "Prioritising is a product decision, not an agent's."
    skip_for_owner_topics: true
```

Only `true` or `false` are accepted, and only on that rule: anything else stops the render.

**Mark a topic.** On an issue you opened, add the label `owner:topic` by hand, as yourself (on
the forge's web page or with your own `gh`). The PO still posts its brief. It then runs
`squad forge issue-owner-topic`, which reads the forge's own record: the topic counts only when the
repo belongs to your personal account, the issue is open, you opened it, and the last time
`owner:topic` was added, it was by you, in person (not through an app). Issues opened by the
bots (discovery's opportunities included), by members or by collaborators never count, nor does
the label when a bot, a member or a collaborator added it. On an organisation-owned repo the
check always says `no`: there is no single owner account. Any error also counts as `no`.

When the topic counts **and** the brief's size is S or M, its recommendation is Go, it asks you
no question and no other rule of your policy applies at intake (for example
`untrusted-instructions`), the PO moves the topic to `factory:ready-for-spec` with no "Needs a
human" and no "Needs you". Its brief ends with a `**Decision:** skipped` line that says why. In
every other case it asks you, as usual, and says which condition kept the decision with you.

**Say No-go afterwards.** Until the spec is approved, add both `factory:needs-human` and
`human:no-go` to the issue: the gatekeeper closes it as not planned, with its PR, as for any
No-go. `human:no-go` alone is not picked up on a topic that is past intake.

**How sure the check is.** The bots are never told to add `owner:topic`, and the forge helper refuses
to add it, in any letter case. With a dedicated bot account (#26), a label a bot adds shows the
bot's login, so the check tells your act apart from a bot's for certain: if you turn the key on,
use one. With your own token, the forge records you as the author of whatever the bots do, so
the check relies on the bots not adding the label outside the forge helper.

## Deciding on the spec

With `decide_on_spec: true` on the `product-go-no-go` rule, you take the product decision once, with
the reviewed spec in front of you. The PO still posts its brief. It then runs
`squad forge issue-opened-by-owner`, which says whether you opened the topic: the repo belongs to your
personal account, the issue is open, you are its author, its body carries no mark of a bot, and it was
opened after you turned the option on.

When the answer is `yes` **and** the size is S, M or `L, not split`, the recommendation is Go, the
brief has no question, no other rule applies and the PO has not already asked you about this topic, it
moves the topic to `factory:ready-for-spec` without asking. Its brief ends with a
`**Decision:** asked with the spec` line. In every other case it asks you at intake, as usual, and says
which condition kept the question there. If your policy has the rule `untrusted-instructions`, it is
judged first: when it applies, no spec is written before your Go.

To say No-go before the spec gate, add both `factory:needs-human` and `human:no-go` to the issue. With
`skip_for_owner_topics` on too, the PO checks who opened the topic first, then the `owner:topic` label.
See [the policy](../configuration.md#deciding-on-the-spec) for the details and the limits.

## Large topics

A topic that is a whole feature would live for hours against a moving `main`. So the PO sizes
every topic, and calls it **large** (size L) when at least one of these holds:

- its success criterion lists **more than 5** verifiable items;
- it has **3 or more independent parts**, each shippable and testable on its own;
- it changes the instructions of **4 or more** bots (`squad/bots/<role>/SOUL.md`) or
  `squad/bots/COMMON.md`.
- its code change would clearly exceed about **500 changed lines** outside the tests folder
  (tests and fixtures do not count).

The PO aims at small topics: when a smaller first step solves the problem, it recommends that
step and leaves the rest out of scope.

For a large topic, the PO posts a **split plan** in place of the brief: the brief's fields, plus
one fenced block opened by ```` ```factory-split ````. The block is one JSON object with the keys
`version` (always `1`) and `subtopics`, a list of 3 to 5 sub-topics in the order they ship. Each
sub-topic has exactly `title` (one line, up to 100 characters), `problem` (up to 2000
characters), `criteria` (1 to 10 verifiable items), `after` (the earlier sub-topics it waits
for; the last one waits for all of them), `inactive` (every sub-topic but the last) and
`activates` (the last one only). The forge helper checks the plan (`squad forge split-check`): it
refuses a plan that breaks these rules, or whose text holds a `Depends on`, `Part of`, HTML
comment or code fence line, since only the helper writes those.

You then get **one** question: a Go on the split. Your Go covers every sub-topic: the
[gatekeeper](gatekeeper.md) runs `squad forge issue-split`, which creates the sub-topics from
exactly the plan you saw (the question pins the plan's hash, so a plan edited afterwards is
refused) and sends them to spec without a Go of their own. Every other rule of your policy still
applies to each of them. A No-go closes the topic as not planned. When the PO cannot find 3
shippable pieces, it writes the brief as usual and says why in the size line
(`L, not split: <reason>`). A piece is never split again.

**Released once, at the end.** Every piece but the last is merged **inactive**: no user entry
point reaches it and no user documentation mentions it (nothing a user runs, opens or reads
calls or names it; helper code that no bot calls may exist). Each piece's `inactive` criterion
says how its spec and tests check that. The [release](release.md) bot merges such a piece with
no version, tag, notes or changelog entry; the last piece turns the feature on, documents it and
ships the whole feature in one release, which also closes the original topic.

## What it never does

- Write the spec, or pick the technical solution.
- Decide in your place.

## Why it works this way

This is the most important stop of the line: you only spend agents' time and your attention on
topics you chose. The brief is written so you can decide in 30 seconds, from your phone. With
`decide_on_spec`, the stop moves to the spec gate for the topics you opened: a No-go there costs a
spec, never code.

## Its instructions

[`squad/bots/po/SOUL.md`](../../squad/bots/po/SOUL.md), plus the
[rules shared by the whole squad](../../squad/bots/COMMON.md).
