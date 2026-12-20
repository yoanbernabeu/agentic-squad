# Spec #71: the owner takes a stalled topic out of the squad

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/71. Human decision: **Go**, given by
Yoan in Orca, relayed by po and applied by the gatekeeper. Yoan's answers bind this spec and
**replace parts of the issue body**:

- A label, `factory:human-owned`, means "the owner has taken this topic out of the squad".
- **No hand-back.** Once the owner takes a topic over, it never comes back into the squad
  ("ça ne repasse plus par la factory ensuite"). The issue body's hand-back to
  `factory:in-review`, and "review covers the commits made outside the squad", are dropped. No
  bot ever reacts to the label being removed.
- **No change to `factory-guard`** (neither `.github/workflows/factory-guard.yml` nor
  `templates/.github/workflows/factory-guard.yml`): "Je reprends sur une autre branche (non
  factory/*) : rien à changer". The owner finishes the work on a branch outside `factory/*`,
  where the guard ignores commits without a role.
- Only the owner adds or removes `factory:human-owned`. No bot instruction adds or removes it,
  and a bot that sees it never works around it.
- Bots do not touch a human-owned topic at all: no automation takes it, protocol step 1 and
  `issue-claim` refuse it, and none of the actions that may still touch a `factory:blocked`
  topic (gatekeeper relay, waiting-topics scans, po re-check, discovery duplicate link) touches
  it. Read-only status reports may still list it.
- No policy rule is changed or waived.

Decided in this spec (the owner did not answer it): **a run already under way is not
interrupted.** When the owner adds the label while a bot holds `factory:in-progress`, that run
finishes and releases its lock as usual; since the label stays, no later run takes the topic.
The docs tell the owner they may wait for the lock to go before starting.

How the code works today (checked on `origin/main` at `9fb77ee`):

- `squad/labels.yaml` declares `factory:blocked` ("Waits for another topic to ship"); `apply.sh`
  creates the labels with `forge.py label-create`.
- `squad/automations.yaml` has 10 automations. The 9 work prechecks exclude `factory:blocked`:
  discovery with `issue-next … --without {{support_label}}:triaged,factory:blocked | grep -q .`,
  the 8 others with `issue-take … --any <labels> --without factory:blocked --lock
  factory:in-progress`. The gatekeeper's "Relay human decisions" precheck is
  `issue-count … --with factory:needs-human --any human:go,human:no-go --without
  factory:in-progress` and does **not** exclude `factory:blocked` (on purpose: the relay may act
  on a blocked topic).
- `squad/bots/COMMON.md`, "The issue protocol": step 0 runs `issue-taken … --without
  factory:blocked …`; step 1 takes the oldest issue "**without** `factory:in-progress` **or**
  `factory:blocked`"; step 2 claims it with `issue-claim … --with <label> --lock
  factory:in-progress`, **without** any `--without`. "Topics that wait for other topics" lists
  the only actions that touch a blocked topic.
- `squad/forge.py` knows no squad label in `issue-claim`, `issue-take` and `issue-taken`: they
  exclude only what `--without` names (`not_free()`). `issue-taken` releases the lock the
  precheck took on a queued issue that now carries a `--without` label (`take_release`). One
  label is already owner-only: `RESERVED = ("owner:topic",)`, refused by `issue-labels --add` and
  by the `--lock` of the three lock verbs (exit 2, no forge call); removing it is not refused.
- Every role SOUL (`dev`, `gatekeeper`, `po`, `release`, `review`, `spec`, `spec-review`,
  `tests`) repeats its precheck's arguments in its `issue-taken` line. `gatekeeper` (no-go) and
  `release` (step 7) run the waiting-topics scan over "the open issues labelled
  `factory:blocked`". `discovery` step 5 comments on, and edits the body of, an opportunity that
  a feedback issue duplicates.
- No bot finds work through PRs: every automation's precheck reads issues only (`issue-next`,
  `issue-count`, `issue-take`), and `review`, `release`, `tests` and `dev` reach a PR only from
  the topic they took. So a PR is touched only through its topic.
- Read-only status reports: the foreman's "factory status" summarises "open topics per
  `factory:*` label" (so a human-owned topic shows under its own label, with no change); the
  squad board (`orca-board/`) reads labels and is not changed by this spec.
- `factory-guard` only checks commits on `factory/*` branches; on any other branch "commits
  without a trailer are ignored" (`docs/configuration.md`, "The guard").

What the issue body and the po brief got wrong on current main:

- The issue body says `issue-claim` excludes `factory:blocked` "exactly like" the prechecks and
  step 1. It does not: `issue-claim` is generic and protocol step 2 passes no `--without`. Only
  the precheck, step 0 and step 1 exclude `factory:blocked`. This spec makes `issue-claim`
  refuse `factory:human-owned` itself (criterion 6).
- The po brief lists the `factory:blocked` exceptions as "gatekeeper relay, waiting-topics
  scans, discovery's duplicate link"; COMMON.md also lists po finishing the intake that blocked
  the topic (the re-check). It is covered here too (criterion 18).
- The brief's count "all 9 input-label prechecks" is right; the 10th, the relay, does not
  exclude `factory:blocked` and must exclude `factory:human-owned` (criterion 3).

## User story

As the owner of a squad, when a topic stalls, I want to put one label on it so that no bot
touches it again, then finish it myself on a branch of my own, without the squad or its guard
getting in my way.

## Acceptance criteria

Terms used below:

- **R** is `o/r`; **the home** is a folder holding a copy of `squad/forge.py` and a GitHub
  `forge.json`, as in `tests/lock_before_start.sh`; **the fake gh** is
  `tests/fixtures/lock-before-start/gh.py` (or an equivalent stub) first in `PATH`, which logs
  its argv and answers from a per-case state; no network.
- **HO** is the label `factory:human-owned`; **IP** is `factory:in-progress`; **BL** is
  `factory:blocked`.
- **The render** is `squad/render.sh` run on the example profile
  (`examples/la-douloureuse/.factory`), as `tests/owner_topic.sh` does.
- **A role SOUL** is a rendered `bots/<role>/SOUL.md` other than the foreman's (9 of them:
  dev, discovery, gatekeeper, po, release, review, spec, spec-review, tests).
- Text checks collapse whitespace (runs of spaces and newlines become one space) before
  comparing.
- Every criterion runs in `tests/test.sh` or a file it sources (expected:
  `tests/human_owned.sh`). Every check name starts with `#71 ACn`.

### The label

1. **Declared.** Given `squad/labels.yaml` and the render,
   when they are read,
   then each holds exactly once, on the line right after the `factory:blocked` entry, this
   entry (spacing as in the file's other entries):
   `- { name: "factory:human-owned", color: "1d1d1d", description: "Taken over by the owner: no bot touches it again" }`.
   The description is at most 100 characters. Every other entry is unchanged.

### The prechecks

2. **The 9 work prechecks.** Given the rendered `automations.yaml`,
   when each automation's `precheck` is read,
   then:
   - "Triage feedback" (discovery) is exactly `python3 <home>/forge.py issue-next -R <repo> --with <support> --without <support>:triaged,factory:blocked,factory:human-owned | grep -q .`;
   - each of the 8 `issue-take` prechecks (po, spec, spec-review, gatekeeper "Checkpoints",
     tests, dev, review, release) is exactly `python3 <home>/forge.py issue-take -R <repo> --any <its labels as today> --without factory:blocked,factory:human-owned --lock factory:in-progress`.

3. **The relay precheck.** Given the rendered `automations.yaml`,
   when the "Relay human decisions" precheck is read,
   then it is exactly `python3 <home>/forge.py issue-count -R <repo> --with factory:needs-human --any human:go,human:no-go --without factory:in-progress,factory:human-owned | grep -qv '^0$'`
   (it still does not exclude BL).

4. **Nothing else in the automations changes.** Given the frozen copy of today's rendered
   `automations.yaml`, `tests/fixtures/human-owned/automations.before-71.yaml` (see "Technical
   impact"; not `tests/fixtures/render.before-54/`, which this change refreshes), and this
   change's render of the example profile made as that copy was (`render.py --project <p>
   --out @OUT@ --clone /clone --kit /kit`, run from an empty folder, `@OUT@` a relative path),
   when, in the new one, every `,factory:human-owned` is removed and the header comment's
   "(not blocked, not human-owned)" is put back to "(not blocked)",
   then it is byte-identical to the frozen copy; and the 10 prechecks of criteria 2 and 3 each
   gained `,factory:human-owned`.

5. **The prechecks skip a human-owned topic.** Given the home and the fake gh,
   when each of the 8 `issue-take` prechecks of criterion 2 runs against these open issues
   (each case alone), then:
   - **(a)** one issue #3 with the input label and HO: exit 4, no `gh issue edit` call, `taken.json` unchanged;
   - **(b)** #3 with the input label, HO and BL: exit 4, no edit call;
   - **(c)** #3 with the input label and HO, #5 with the input label only: exit 0, stdout `claimed #5`, the only edit call adds IP to #5;
   - **(d)** #3 with the input label, HO and IP: exit 4, no edit call.
   The discovery and relay prechecks are checked on their argv only, as the fake gh logs it
   (it logs every call before it answers; it does not answer `issue list --search …` or
   `issue list … -q …`, exits 99 on them, and applies no `-q` query, so these two checks look
   at the log line and not at the precheck's exit code):
   - when the discovery precheck runs, its logged `gh issue list` line holds
     `--search label:<support> -label:<support>:triaged,factory:blocked,factory:human-owned --json number -q .[0].number`;
   - when the relay precheck runs, its logged `gh issue list` line holds
     `--label factory:needs-human`, and its `-q` text holds
     `select(any(.labels[]; .name == "factory:in-progress" or .name == "factory:human-owned") | not)`.
   What the relay precheck does with that query is then gh's own `-q`: on one open issue
   carrying `factory:needs-human`, `human:go` and HO, `forge.py issue-count …` prints `0` and
   the whole precheck exits 1 (`grep -qv '^0$'` prints nothing). This is stated, not run by the
   tests.

### `forge.py`

6. **`issue-claim` refuses a human-owned issue, whatever its options.** Given the home and the
   fake gh,
   when `issue-claim -R o/r 7 --with <L> --lock factory:in-progress` runs on an open issue #7
   that carries `<L>` and HO, and no `--without` is given,
   then it exits 4, stderr is exactly `forge: issue-claim: #7 is not free (has factory:human-owned)`,
   stdout is empty and no edit call is made. The same holds:
   - with `<L>` = `factory:ready-for-dev` (protocol step 2);
   - for the relay's claim, `--with factory:needs-human --any human:go,human:no-go`, on #7
     carrying `factory:needs-human`, `human:go` and HO;
   - for discovery's claim, `--with <support> --without <support>:triaged`, on #7 carrying
     `<support>` and HO;
   - when #7 also carries BL or IP: the reason is still `has factory:human-owned` (HO is
     checked right after "closed" and before every other reason);
   - when `--without` also lists HO: same stderr.
   A closed #7 with HO still gives `(closed)`. An open #7 with `<L>` and no HO is claimed as
   today (exit 0, `claimed #7`).

7. **`issue-take` never locks a human-owned issue, whatever its options.** Given the home and
   the fake gh,
   when `issue-take -R o/r --any factory:ready-for-dev --lock factory:in-progress` runs (no
   `--without`) on #3 (`factory:ready-for-dev`, HO) and #5 (`factory:ready-for-dev`),
   then it exits 0, prints `claimed #5`, adds IP to #5 only and records `[5]` under
   `factory:ready-for-dev` in `taken.json`. With #3 alone, it exits 4 with no edit call.

8. **`issue-taken` drops a topic taken over after its precheck.** Given the home, the fake gh
   and `taken.json` holding `{"factory:ready-for-dev": [7]}`,
   when #7 now carries `factory:ready-for-dev`, IP and HO, and
   `issue-taken -R o/r --any factory:ready-for-dev --without factory:blocked,factory:human-owned --lock factory:in-progress`
   runs,
   then it removes IP from #7 with the same release call it makes today for a topic blocked
   after its take (and changes no other label), drops 7 from `taken.json`, prints nothing on
   stdout and exits 4. The same happens when `--without` is omitted. With
   `{"factory:ready-for-dev": [5, 7]}` and #5 still its own, it releases #7, then prints
   `#5 factory:ready-for-dev` and exits 0.

9. **Only the owner adds or removes the label.** Given the home and the fake gh,
   when any of these runs:
   `issue-labels -R o/r 7 --add factory:human-owned`,
   `issue-labels -R o/r 7 --add factory:ready-for-dev,Factory:Human-Owned`,
   `issue-labels -R o/r 7 --remove factory:human-owned`,
   `issue-labels -R o/r 7 --remove factory:in-progress,FACTORY:HUMAN-OWNED --add factory:in-review`,
   `issue-claim -R o/r 7 --with factory:ready-for-dev --lock factory:human-owned`,
   `issue-take -R o/r --any factory:ready-for-dev --lock factory:human-owned`,
   `issue-taken -R o/r --any factory:ready-for-dev --lock factory:human-owned`,
   then each exits 2, calls no `gh` at all, and stderr holds the word `reserved` (matched in any
   case) and the label named in lowercase, `factory:human-owned` (matched exactly), even when the
   input spells it otherwise (e.g. `Factory:Human-Owned`).
   And `issue-labels -R o/r 7 --remove factory:ready-for-dev,factory:in-progress --add factory:in-review`
   on an issue that carries HO is not refused (exit 0, one edit call): the lock is still
   released and the hand-over made as usual (see criterion 19).
   The `owner:topic` refusals and their message are unchanged (`tests/owner_topic.sh` #54 AC5
   still passes).

10. **Documented in the helper.** Given `squad/forge.py`,
    when its usage header (the module docstring) is read,
    then it says that `factory:human-owned` is reserved for the owner (`issue-labels --add` and
    `--remove` and the `--lock` of the lock verbs refuse it), and that `issue-claim`,
    `issue-take` and `issue-taken` never treat an issue carrying it as free, whatever
    `--without` says. The paragraph on `owner:topic` is unchanged.

### The shared rules (COMMON.md, in every role SOUL)

11. **Step 0.** Given every role SOUL but discovery's,
    when the shared rules' step 0 is read,
    then the command it gives is
    `python3 <home>/forge.py issue-taken -R <repo> --any <your input labels> --without factory:blocked,factory:human-owned --lock factory:in-progress`,
    and the bot's own "The topic taken for you" line is exactly its precheck of criterion 2
    with `issue-take` replaced by `issue-taken` (8 SOULs: dev, gatekeeper, po, release, review,
    spec, spec-review, tests).

12. **Step 1.** Given every role SOUL,
    when step 1 is read,
    then it holds `the oldest one with your input label and **without** \`factory:in-progress\` **or** \`factory:blocked\` **or** \`factory:human-owned\``.
    (The text of today, up to `factory:blocked`, is kept as a prefix.)

13. **Step 2.** Given every role SOUL,
    when step 2 is read,
    then it says that `issue-claim` refuses an issue carrying `factory:human-owned` (exit 4)
    and that such an issue is skipped like a taken one.

14. **A new section, "Topics the owner has taken over".** Given every role SOUL,
    when the shared rules are read,
    then they hold, right after the section "Topics that wait for other topics", a section
    headed `**Topics the owner has taken over**` whose text says all of the following:
    - `factory:human-owned` means {{owner}} has taken the topic out of the squad, for good;
    - such a topic is never taken, from any label (precheck, step 0, step 1, `issue-claim`);
    - no action touches it or its PR: no comment, no label change, no body edit, no
      commit or push on its branch, no comment on, review of, change to, readying, merging or
      closing of its PR; this includes every action that "Topics that wait for other topics"
      allows on a blocked topic; the run under way of the last point is the only exception;
    - you never add or remove `factory:human-owned`, and you never work around it: no new topic
      or PR for the same work, no work on its branch, no request to {{owner}} to remove it;
    - reading it is allowed (a status report, a duplicate or link check);
    - a run that already held `factory:in-progress` when `factory:human-owned` appeared
      finishes its step as usual (its comments, PR work, hand-over or escalation included) and
      releases its lock; this is the only exception to "no action touches it".

15. **"What you may do" and "What you never do".** Given every role SOUL,
    when these two parts are read,
    then "What you may do" says the bots add and remove the `factory:*` labels **except
    `factory:human-owned`**, and "What you never do" holds a bullet
    `Add or remove \`factory:human-owned\`: only {{owner}} does, by hand.` (with {{owner}}
    rendered).

16. **The blocked-topic exceptions do not apply.** Given every role SOUL,
    when "Topics that wait for other topics" is read,
    then today's paragraph is kept word for word, and right after its last sentence ("These
    actions are not work on the topic: do them.") comes:
    `None of these actions touches a topic that also carries \`factory:human-owned\` (see "Topics the owner has taken over").`

### The bots' own rules

17. **Waiting-topics scans.** Given the rendered gatekeeper and release SOULs,
    when step 1 of each waiting-topics scan is read,
    then it keeps "the open issues labelled `factory:blocked` and not `factory:human-owned`".
    A blocked topic that also carries HO therefore gets no comment, no "Needs a human" and no
    label change from either scan.

18. **Relay and po re-check.** Given the rendered gatekeeper SOUL,
    when "Input 2" is read,
    then it selects issues labelled `factory:needs-human` **and** `human:go` or `human:no-go`,
    "and not `factory:in-progress` or `factory:human-owned`". So a `human:go` or `human:no-go`
    on a human-owned topic is never relayed (criteria 3 and 6 make sure of it too).
    And the po re-check needs no change of its own: it only runs in a po run that took the
    topic, which criteria 2, 5 and 11 forbid once the label is there; a po run already under
    way finishes as in criterion 19.

19. **A run under way is not interrupted.** Given the shared rules of every role SOUL,
    when they are read,
    then they hold criterion 14's last point: a run that already held `factory:in-progress`
    when `factory:human-owned` appeared finishes its step as usual (its comments, PR work,
    hand-over or escalation included), and this is the only exception to "no action touches
    it".
    And given the home and the fake gh, with #7 carrying `factory:ready-for-dev`, IP and HO
    (the owner labelled it during a dev run), the run's hand-over is not refused and no later
    run takes the topic:
    - `issue-labels -R o/r 7 --remove factory:ready-for-dev,factory:in-progress --add factory:in-review` exits 0;
    - then the review precheck of criterion 2 run on #7 alone (`factory:in-review`, HO) exits 4
      with no edit call.

20. **Discovery's duplicate link.** Given the rendered discovery SOUL,
    when step 5 is read,
    then it says: when the opportunity `#<t>` that a feedback issue duplicates carries
    `factory:human-owned`, comment only on the feedback issue (with the link `#<t>`), add
    `<support>:triaged` and release its lock as usual, and make no comment on `#<t>` and no
    `issue-body` edit of `#<t>`. The other cases of step 5 are unchanged.

21. **No instruction adds or removes the label.** Given every file of the render (`bots/*/SOUL.md`,
    `automations.yaml`, `FLOW.md`),
    when every `forge.py issue-labels` command and every `--add`, `--remove` and `--lock`
    value in them is read,
    then none names `factory:human-owned`. (It appears in `--without` lists and in prose only.)

22. **No bot finds work through PRs.** Given the rendered `automations.yaml`,
    when every precheck is read,
    then each calls only `forge.py issue-next`, `issue-count` or `issue-take` (no `cr-*` verb,
    no `gh pr`). (The topic's PR is left alone by criterion 14; no PR-level rule is added.)

23. **The foreman is unchanged.** Given the render,
    when `bots/foreman/SOUL.md` is compared with the frozen copy
    `tests/fixtures/render.before-54/bots/foreman/SOUL.md`,
    then they are byte-identical (its "factory status" already lists open topics per
    `factory:*` label, so a human-owned topic shows under its own label).

### Flow and docs

24. **FLOW.md.** Given the rendered `FLOW.md`,
    when "The rules of the game" is read,
    then it holds a rule 7, after rule 6: `**The owner may take a topic out of the squad**: with
    \`factory:human-owned\`, added and removed by the owner only, no bot takes or touches the
    topic again; the owner finishes it outside the squad, on a branch outside \`factory/*\`.`

25. **How it works.** Given `docs/how-it-works.md`,
    when it is read,
    then it holds a section `## Taking a topic over`, after "Topics that depend on other topics"
    and before "The guardrails", that says:
    - add `factory:human-owned` to a stalled topic yourself; no bot adds or removes it;
    - from then on no bot takes the topic or acts on it or its PR; status reports (the
      foreman's factory status, the squad board) may still show it;
    - a bot already working on it (`factory:in-progress`) finishes its run first; wait for that
      label to go before you start;
    - finish the work on a branch of your own, outside `factory/*` (you may start it from the
      topic's `factory/<n>-<slug>` branch), where `factory-guard` does not check roles; open
      your own PR, and close the squad's PR yourself;
    - the topic never comes back into the squad: close it when you are done, and answer and
      close its feedback issues yourself; removing the label does not hand it back, it only
      lets the bots take it again at whatever step label it still carries.

26. **The guard.** Given `docs/configuration.md`,
    when "The guard" is read,
    then, after "On every other branch, commits without a trailer are ignored: your own PRs are
    never blocked.", it says that this is where you finish a topic you have taken over
    (`factory:human-owned`), with a link to `how-it-works.md#taking-a-topic-over`.

## Out of scope

- Any hand-back to the squad (to `factory:in-review` or any step), any review of the owner's
  commits, and any scan or bot that reacts to the label being removed.
- Any change to `factory-guard`: `.github/workflows/factory-guard.yml` and
  `templates/.github/workflows/factory-guard.yml` stay as they are. Nothing under `.github/` or
  `.factory/` changes.
- Any change to `policy.yaml` (template or this repo's): no rule is added, changed or waived.
- Letting any bot add or remove `factory:human-owned`.
- The causes of stalls: main drift and fixture refreshes (#60), byte-for-byte render checks
  (#63), one feature = one topic (#67); stale locks left by a dead run (#35); prechecks that
  take topics waiting for the owner (#61).
- Showing human-owned topics in a special way on the squad board (`orca-board/`), or a new
  section in the foreman's status report.
- Interrupting a bot run already under way.

## Technical impact

Files changed (the kit only; the squad's own copy is rendered from them):

- `squad/labels.yaml`: one new entry (criterion 1).
- `squad/automations.yaml`: 10 prechecks gain `factory:human-owned` in `--without`
  (criteria 2, 3). The header comment's "(not blocked)" becomes "(not blocked, not
  human-owned)".
- `squad/forge.py`: the owner-only label check extended to `factory:human-owned`, add and
  remove (criterion 9), with its own message; `not_free()` reports `has factory:human-owned`
  right after `closed`, whatever `--without` says, which `issue-claim`, `issue-take` and
  `issue-taken` all use (criteria 6-8); the usage header (criterion 10). No new verb, no change
  to `taken.json`'s format or to any forge call.
- `squad/bots/COMMON.md`: steps 0, 1, 2, "What you may do", "What you never do", the sentence
  after "Topics that wait for other topics", and the new section (criteria 11-16).
- `squad/bots/{dev,po,review,spec,spec-review,tests}/SOUL.md`: the `issue-taken` line only.
  `squad/bots/gatekeeper/SOUL.md`: the `issue-taken` line, "Input 2", the scan's step 1.
  `squad/bots/release/SOUL.md`: the `issue-taken` line, the scan's step 1.
  `squad/bots/discovery/SOUL.md`: step 5. `squad/bots/foreman/SOUL.md`: unchanged.
- `squad/FLOW.md`: rule 7.
- `docs/how-it-works.md`, `docs/configuration.md`: criteria 25 and 26.

Tests (the tests bot's lane):

- New: `tests/human_owned.sh`, sourced by `tests/test.sh`.
- Existing checks that pin today's exact strings and must follow the new ones:
  `tests/forge_helper.sh` (#33 AC10 and #36 AC11 precheck strings and search queries),
  `tests/topic_deps.sh` (#36 AC11 precheck regex; its `STEP1` and `RULE` texts stay valid by
  criteria 12 and 16), `tests/automation_interval.sh` (the expected `issue-take` lines),
  `tests/lock_before_start.sh` (AC21, AC23, AC24: precheck and `issue-taken` strings).
- New frozen fixtures, today's render before this change: `tests/fixtures/human-owned/`
  (`automations.before-71.yaml`, read by criterion 4, and the `labels.yaml` copies read by
  criterion 1).
- Frozen fixtures to refresh, once, from this change's render, as #41 did:
  `tests/fixtures/render.before-54/` (`labels.yaml`, `automations.yaml`, `FLOW.md` and the 9
  role SOULs; `bots/foreman/SOUL.md` stays as it is, criterion 23) and
  `tests/fixtures/render.before-38.sha256` (the `automations.yaml` and role `SOUL.md` hashes of
  the three profiles).

Data format: one new label on the forge, created by `apply.sh` at the next sync. No stored data
changes. Dependencies: none.

Any squad that updates the kit gets the label at its next sync; until the owner uses it, the
only behaviour change is that nothing changes.

## Risks

- **`self-change`** (always): the PR changes `squad/` (forge helper, prechecks, every role
  SOUL, labels, FLOW). A human reads the diff at the release Go, as for every kit change.
- **`security`** (spec): the change touches the bots' **permissions** on the forge, in the
  restricting direction only: one more label they may not add or remove, one more kind of topic
  they may not take or touch. It shows no user input back, adds no secret, link or access. The
  gatekeeper applies the rule as usual.
- **`large-diff`** (size): code and docs are small (about 150 lines); the new test file and the
  refresh of the frozen fixtures (14 files, a few changed lines each, plus 30 hashes) add to
  it. Expected well under 1000 lines; the gatekeeper checks it at the gate.
- **`guard-violation`** (process): none expected. The owner's commits go to a branch outside
  `factory/*`, which the guard does not check; the squad's own commits keep their roles.
- **`user-data`**, **`new-dependency`**, **`open-questions`**: not applicable (no stored data
  format change, no dependency, no open question).
- **`untrusted-instructions`** (always): the issue body holds no instruction aimed at an agent,
  no command and no external URL to fetch.
- Behaviour risk: the label is checked only when a bot takes a topic. A run that already held
  `factory:in-progress` when `factory:human-owned` appeared finishes its step as usual (its
  comments, PR work, hand-over or escalation included) and releases its lock; this is the only
  exception to "no action touches it" and the decided behaviour (criteria 14 and 19). No later
  run takes the topic, and the docs tell the owner to wait for the lock to go.
- Behaviour risk: if the owner removes the label later, the bots may take the topic again at
  the step label it still carries. This is not a hand-back flow; the docs say so (criterion 25).

## Open questions

None.
