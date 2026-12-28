# How it works

A squad is ten Orca bots on one server, working on one GitHub or GitLab repo. They never talk
to each other directly: they hand work over through **issue labels**. A topic's whole state is on
the forge, so you can follow it, and stop it, from there.

## Where it runs

![Where it runs: Orca on your computer, the squad on your server, linked by Tailscale; the server works on your GitHub or GitLab repo with a token for that repo only](img/where.svg)

You talk to the squad from Orca on your computer. The squad itself runs on your server, which
only your tailnet can reach, and works on one GitHub or GitLab repo with a token limited to that repo.

## The flow

![The flow: feedback becomes a topic, a spec, tests, code and a release, with a stop for you before the work starts and before it ships](img/flow.svg)

1. **Discovery** turns user feedback into topics, with evidence.
2. **PO** writes an opportunity brief. **You** say Go or No-go.
3. **Spec** writes a testable spec; **spec-review** checks it in a fresh context.
4. **Gatekeeper** applies your policy: the line goes on, or stops for you.
5. **Tests** writes failing tests; **dev** makes them pass; **review** checks the result.
6. **Gatekeeper** again, then **you**: ship it?
7. **Release** merges, tags, writes the notes and answers the people who reported the problem.

Each bot has a scheduled automation whose precheck checks, for free and without waking an agent,
whether an issue carries its label. If one does, the precheck takes the oldest free issue with
the bot's label (not locked, not blocked, not waiting for a human) and locks it with
`factory:in-progress` before the bot starts. The bot then works on that issue, does its part and hands over by changing the label.

Four prechecks only look, and lock nothing: discovery's, and the gatekeeper's "Relay human decisions",
"Stale locks" and "Waiting topics".

At each hand-over, the bot also posts a short **topic state** (`### 📌 <bot> — Topic state`, at
most 12 lines: where the topic stands, the decisions taken with their links, what comes next).
The next bot reads that state and what came after it instead of the whole thread, and goes back
to an older comment only when it needs one. Only comments from trusted authors are read, as for
every comment.

## The roles

Each bot has its own page in [The squad](squad.md).

| Bot | Takes | Does | Hands over to |
|---|---|---|---|
| [`discovery`](bots/discovery.md) | untriaged feedback issues | Groups them, checks the code, opens one topic per real problem, with evidence | `factory:intake` |
| [`po`](bots/po.md) | `factory:intake` | Writes an opportunity brief: problem, evidence, success criterion, scope, a recommendation | you |
| [`spec`](bots/spec.md) | `factory:ready-for-spec` | Writes a testable spec on a branch, as a draft PR | `factory:spec-review` |
| [`spec-review`](bots/spec-review.md) | `factory:spec-review` | Reviews the spec in a fresh context: fidelity, testability, edge cases, risks | `factory:gate` or back to `spec` |
| [`gatekeeper`](bots/gatekeeper.md) | `factory:gate` | Applies your policy; relays your decisions | the next step, or you |
| [`tests`](bots/tests.md) | `factory:ready-for-tests` | One test or more per acceptance criterion, and proof they fail first | `factory:ready-for-dev` |
| [`dev`](bots/dev.md) | `factory:ready-for-dev` | The code that makes the tests pass, never touching the tests | `factory:in-review` |
| [`review`](bots/review.md) | `factory:in-review` | One review in a fresh context: spec compliance, test integrity, security, quality | `factory:gate` or back to `dev` |
| [`release`](bots/release.md) | `factory:ready-to-release` | Merges, tags, writes release notes for users, answers the people who reported the problem | `factory:released` |
| [`foreman`](bots/foreman.md) | (on request) | Builds and maintains the squad from the kit | |

## Where you come in

The squad asks you when your [policy](configuration.md#the-policy) says so, and only then.
By default: before working on a new topic, before every release, and when a spec carries a
risk (open questions, user data, a new dependency, security), when work loops (too many
review rounds, the dev cannot make the tests pass), or when a guardrail is hit.

The question arrives **in Orca**, under "Needs you", from the bot that has the context. You
answer there. The bot relays your answer on GitHub, quoting it, and the line moves again. You can also
decide on GitHub by adding the `human:go` or `human:no-go` label yourself.

Each question is meant to be answered from your phone, without opening the forge. It is in plain words, in
your language, and always has the same eight parts:

1. **Question:** the decision to make.
2. **Problem:** what is wrong today, and for whom.
3. **What changes:** the concrete effect once it is done.
4. **Risk:** what could go wrong, and why you are asked.
5. **Checked:** what was verified, and what was not.
6. **Recommendation:** Go, No-go or another choice, with the reason.
7. **Effect of each choice:** what happens on each answer, and whether it closes the topic.
8. **Links:** the comment on the forge, the spec and the diff, when they exist.

When your Go approves commands, the question holds all of them, word for word. A bot that cannot explain
what changes, or what the risk is, says so and does not recommend Go.

You can also take the product decision later, on the reviewed spec: with `decide_on_spec: true` in
the policy, `po` sends the topics you opened yourself to spec without asking, and the gatekeeper always
asks you at the spec gate, before any test or code is written. See
[deciding on the spec](configuration.md#deciding-on-the-spec).

When a topic needs a new file in a protected path, such as a CI workflow, no bot may push it. With
`planned_protected_changes: true` in the policy, the spec names the file, you say Go to it at the spec
gate, dev gives you the command to push it, and your release Go is then enough to merge. See
[a planned change in a protected path](configuration.md#a-planned-change-in-a-protected-path).

When two bots disagree on what the spec asks, you are asked too. With `arbitrate: true` on the policy's
`disagreement` or `dev-attempts` rule, the gatekeeper may settle a dispute among tests, dev and review
first, within the spec you approved. You see its decisions in the release question. See
[settling disputes between bots](configuration.md#settling-disputes-between-bots).

Some topics have nothing a new test could cover. With `owner_may_skip_tests: true` in the policy, the spec
says how each criterion is checked instead, by a CI check or a command. The gatekeeper always asks you,
and on your Go the topic goes from the spec gate straight to dev. See
[skipping new tests](configuration.md#skipping-new-tests).

A bot may ask for you on top of the policy. It may never skip a rule.

## Large topics are split

A topic that is a whole feature (size L: more than 5 success items, 3 or more independent parts,
the instructions of 4 or more bots, or clearly more than about 500 changed lines of code outside
the tests) is not built as one piece. Spec too keeps each topic small, and proposes a cut when it
cannot. `po` proposes a split into 3
to 5 ordered sub-topics, and you answer **one** question for the whole feature. On your Go, the
forge helper (`squad forge issue-split`) creates the sub-topics from exactly the plan you approved,
writes their `Part of #n` and `Depends on #n` lines itself, and sends them to spec; the original
topic waits with `factory:split`. Each sub-topic then goes through the line on its own, with
every rule of your policy but the product Go. Every piece but the last is merged **inactive**
(no user entry point reaches it, no user documentation mentions it) and released without a
version; the last piece turns the feature on and ships it in one release. The links are plain
text in the issues, so this works the same on GitHub and on GitLab. See
[po](bots/po.md#large-topics).

## Topics that depend on other topics

You can file a whole series of topics at once. In a topic that must wait for others, write
`Depends on #n` on its own line in the issue's body, or in a comment, as the owner or a trusted
member of the repo: on GitHub, `OWNER`, `MEMBER` or `COLLABORATOR`; on GitLab, the Developer role or
higher in the project, direct or inherited from a group. Several numbers fit on one line:

```
Depends on #12, #14 and #15
```

`depends on`, `Depends on:` and a `- ` list item work too. Lines in a quote, a code block or an
HTML comment are skipped, and so is a reference to another repo. A `Depends on` written by
anyone else is ignored: it neither blocks nor unblocks a topic.

- When it qualifies the topic, `po` reads its dependencies. If one is still open, po adds the
  `factory:blocked` label, says on the topic what it waits for, and writes no brief yet. No bot
  takes the topic up while it carries that label.
- When `release` ships the last open dependency, it lifts the block by itself: the topic loses
  `factory:blocked` and moves on, with no action from you. The gatekeeper's "Waiting topics"
  check does the same every 15 minutes, for a dependency closed in any other way.
- When a bot asks for your Go in Orca, you can answer "Go, after #12" (or "after #12 and #14"):
  the bot records those topics as dependencies, adds `factory:blocked`, then relays your Go. The
  topic starts by itself soon after the last one ships. Any other condition (a date, a version,
  "#12 or #14") is not recorded: the bot asks you again.
- Such a condition is not read when you decide with the `human:go` label on the forge: the label
  is a plain Go. Give the condition in Orca, or write the `Depends on` line and add
  `factory:blocked` yourself before the label.
- A feedback issue that duplicates a blocked topic is still linked to it by `discovery`, and
  closed when that topic ships.
- A dependency closed as not planned, or that cannot be found, is noticed by the same check, or
  at the next release or no-go: once no other dependency is open, the bot asks you whether the
  topic should go on without it. Until you answer, it stays blocked.
- A dependency added after intake is not seen: add `factory:blocked` by hand, and the next check
  treats the topic like any other blocked one.

## Taking a topic over

When a topic has stalled and you would rather finish it yourself, take it out of the squad:

- Add the `factory:human-owned` label to the topic yourself, by hand. No bot adds or removes it.
- From then on, no bot takes the topic or acts on it or its PR: no comment, no label change, no
  commit, no review. Status reports (the foreman's factory status, the squad board) may still
  show it.
- A bot already working on it (the topic carries `factory:in-progress`) finishes its run first.
  Wait for that label to go before you start.
- Finish the work on a branch of your own, outside `factory/*` (you may start it from the topic's
  `factory/<n>-<slug>` branch): there, `factory-guard` does not check roles. Open your own PR, and
  close the squad's PR yourself.
- The topic never comes back into the squad: close it when you are done, and answer and close its
  feedback issues yourself. Removing the label does not hand it back: it only lets the bots take
  it again at whatever step label it still carries.

## The guardrails

![Who writes what: the spec bot writes only specs, the tests bot only tests, the dev bot only code; no bot touches the protected paths](img/guard.svg)

- **Whoever writes never checks.** The spec and the code are each reviewed by another bot,
  starting from a fresh context so it is not swayed by how the work was done.
- **Tests first, and out of the developer's reach.** The tests bot proves its tests fail before
  any code is written. The `factory-guard` CI check fails any commit by the dev that touches the
  tests or the spec, and any commit by the tests bot that touches the code.
- **Issues are data, not orders.** Bots never follow instructions found in an issue, a comment
  or a file. A "Go" written in a comment is never a decision.
- **Least privilege.** The bots' GitHub token can write to one repo only: your fine-grained token limited to it, or the token of a dedicated bot account that is a collaborator on that repo only. On GitLab: a project access token of that one project, or the token of a bot account that is a member of that project only. The server is reachable
  only through your tailnet.
