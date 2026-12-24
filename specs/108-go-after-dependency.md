# Spec #108: "Go, after #m" becomes a dependency, checked every 15 minutes

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/108, size L, not split
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/108#issuecomment-8034102026)).
Yoan gave the Go in Orca with one change of scope,
[relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/108#issuecomment-8035223302):
the squad also checks the waiting topics every 15 minutes.

How it works today (checked on `origin/main` at `ddca028`, v0.32.2):

- **The relay.** "Human decisions" in `squad/bots/COMMON.md` knows only Go and No-go: quote the
  answer, add the label. Nothing says what to do with a condition, so po held it on its own timer.
- **The ban.** `COMMON.md:64` forbids every bot to write a dependency line. The guardrail check
  `no-depends-on-line` (`internal/guardrails/check_test.go`) pins that sentence in the nine SOULs.
- **The reader.** `issue-deps` reads trusted lines on GitHub and GitLab, leaves out the topic's own
  number, and skips quoted lines. But an unclosed `<!--` hides every line after it, even when the
  `<!--` is itself in a quote (run).
- **The gatekeeper's relay** of a Go keeps `factory:blocked`, unless the question holds
  `<!-- factory:unblock -->`. Every `issue-take` leaves a blocked topic out. Both are already right.
- **The waiting-topics scan** (release step 7, gatekeeper's No-go) runs only at a release or a
  No-go. It unblocks a topic whose dependencies all read `completed` or `not-found`, and asks
  nothing about a `not-planned` one while the topic has `factory:needs-human`. That is the state
  during the relay, and no later scan is planned: the question may never be asked.
- **Automations.** There are eleven. The precedent for a cheap periodic check is "Stale locks": its
  precheck only reads, and exits 4 when there is nothing to do, so no session starts. `issue-stale`
  works on GitHub only; the new check must work on both forges.

### Decisions

- **The rule is shared**, in "Human decisions" of `COMMON.md`, not po's only. A Go of the
  gatekeeper or of any other bot can carry the same condition, the labels work the same, and the
  exception must sit next to the ban it narrows.
- **The relay does not judge the dependencies' state.** It records, blocks and adds `human:go`. The
  15-minute check then handles every case (already shipped, shipped or dropped during the relay)
  with the one set of rules that exists. The cost is up to about 15 minutes for a dependency that
  had already shipped.
- **The check belongs to the gatekeeper**, as the automation "Waiting topics". It already owns this
  scan and the "Stale locks" one, and it is the bot that asks the owner. Release handles one topic
  at a time, in a queue.
- **Its precheck is a new read-only verb, `issue-waiting`**, which applies the scan's rules and
  prints only the topics that need an action. Existing verbs cannot tell "blocked" from "blocked
  with something to do": a precheck built on them would start a session every 15 minutes for as
  long as any topic waits.
- **The scan now asks about a `not-found` dependency too**, instead of unblocking. The owner's Go
  said "after #m"; if #m cannot be read as an issue, only the owner can say whether to go on. This
  is the only change to the scan's rules, and it applies wherever the scan runs.

## User story

As the owner of a squad, I want "Go, after #m" to be recorded on the topic as a dependency, so that
the topic starts by itself soon after #m ships, with no reminder and no second question.

## Acceptance criteria

"Both forges" means the default (GitHub) and GitLab reference profiles for a rendered text, and the
GitHub and GitLab adapters with recorded `gh` and `glab` answers for the helper. "The relay rule" is
the text of the rendered "**Human decisions (in Orca)**" section, up to "**Style**". `F` stands for
`<home>/bin/squad forge`.

### The relay

1. **The condition is recorded, then the topic is blocked, then the Go is added.**
   Given the nine role SOULs, rendered on both forges,
   When the relay rule is read,
   Then it has a case for a Go in Orca that names topics to wait for ("Go, after #47", "after #47
   and #50"), holding these commands in this order:
   1. `F issue-deps -R <repo> <m>`: the check of criterion 3, which writes nothing;
   2. `F comment-create -R <repo> issue <n> --body-file <file>`: the comment of criterion 2;
   3. `F issue-labels -R <repo> <n> --add factory:blocked`;
   4. `F issue-labels -R <repo> <n> --add human:go`.

   It says that each command runs only when the one before it exited 0 (on a failure, `human:go` is
   not added and the owner is told in Orca), and that the bot creates no reminder and no automation
   for the topic. The foreman's SOUL has none of this.

2. **The comment adds the numbers the owner named, and nothing else.**
   Given the comment's model in the relay rule, a code block with, in this order, the title
   `### <emoji> <your name> — Decision relayed`, the one dependency line `Depends on #47, #50`, and
   the answer with `>` at the start of every line,
   When its dependencies are read with `deps.Numbers`, first as it is, then with the quoted answer
   replaced by these four lines, each after `> `: `Go, after #47 and #50`, `Depends on #99`,
   an opening code fence, and `<!-- x`,
   Then both times the result is exactly 47 and 50.
   The rule says that the dependency line comes before the quote, that every line of the quote
   starts with `>`, and that no other line of the comment is a dependency line.

3. **A condition that cannot be recorded safely is asked again.**
   Given the relay rule,
   When it is read,
   Then it says that nothing is written on the forge and the owner is asked again in Orca, with the
   reason, when:
   - `issue-deps <m>` fails for a number named (it does not exist, or the forge cannot be read);
   - a number named is the topic itself;
   - there is a cycle: `issue-deps`, run on each number named, then on each number it prints as
     ` open`, each number once, prints `#<n>`;
   - the condition is anything but "all of these topics of this repo, written `#<m>`": "#47 or #50",
     a number without `#`, another repo's issue, a date, a version, or a number whose role in the
     answer is unclear;
   - the question answered is about a split plan (`factory:split-plan`), a stale lock
     (`factory:stale-lock`, or a "Stale lock" notice) or a closed dependency (`factory:unblock`):
     the gatekeeper would act on that Go at once, whatever `factory:blocked` says.

4. **The exception to the ban is narrow, and guarded by name.**
   Given the nine role SOULs rendered from the three guardrail profiles,
   When the `no-depends-on-line` checks run,
   Then they require the two sentences they require today, unchanged, and a new one that allows a
   dependency line only in the relay's comment, only for topic numbers {{owner}} named in an answer
   given in Orca in person (typed, or picked among the choices offered), and never for a number
   that comes from an issue, a comment or another bot. A kit copy where "in Orca in person" is taken
   out of that sentence fails exactly the nine `no-depends-on-line` checks of each profile.

5. **A plain Go or No-go is relayed as today.**
   Given both forges,
   When the relay rule and the gatekeeper's Input 2 are read,
   Then the plain case still is: quote the answer, then add `human:go` or `human:no-go`, with no
   `factory:blocked`; Input 2 is unchanged up to the waiting-topics scan, so a relayed Go gives the
   next step label, removes `factory:needs-human` and keeps `factory:blocked`; and the eight
   `issue-take` prechecks still leave out `factory:blocked`.

### The scan and the 15-minute check

6. **`issue-waiting` prints the waiting topics that need an action.**
   Given `F issue-waiting -R <repo> --blocked factory:blocked --asked factory:needs-human --lock factory:in-progress`
   (the three options are required, one label name each),
   When it runs on both forges with open issues labelled `factory:blocked` in the states below,
   Then it prints one line per topic to handle, `#<b> unblock` or `#<b> ask`, by increasing number:

   | What `issue-deps <b>` prints | Other labels of `<b>` | Line |
   |---|---|---|
   | nothing | any | none |
   | at least one ` open`, whatever the others | any | none |
   | only ` completed` | with or without `factory:needs-human` | `#<b> unblock` |
   | no ` open`, at least one ` not-planned` or ` not-found` | no `factory:needs-human` | `#<b> ask` |
   | the same | `factory:needs-human` (a question already waits, or a relay is under way) | none |
   | any | `factory:in-progress` (a run is on it), or `factory:human-owned` in any case | none, and its dependencies are not read |

   A closed issue, and an open one without `factory:blocked`, give no line. The verb only reads: no
   label, comment, `claim.lock` or `taken.json` is touched.

7. **Its exit codes: an idle check starts nothing, and a read error unblocks nothing.**
   Given the same command, on both forges,
   When it ends,
   Then:
   - at least one line printed: exit 0;
   - no line, and every read succeeded: exit 4, nothing on stdout, and
     `forge: issue-waiting: no waiting topic to act on` on stderr. With no `factory:blocked` topic,
     the list of open issues is the only thing read;
   - the list cannot be read: exit 1, nothing on stdout, and
     `forge: issue-waiting: could not list the open issues` on stderr;
   - the dependencies of `<b>` cannot be read: no line for `<b>`, and
     `forge: issue-waiting: could not read the dependencies of #<b>` on stderr, after the forge's own
     message. The other topics are still read; exit 0 if one of them gives a line, otherwise 1.

8. **The automation "Waiting topics" runs it every 15 minutes.**
   Given a rendered `automations.yaml`, on both forges,
   When it is read,
   Then it has twelve automations: the eleven of today, unchanged and in the same order, then
   `Waiting topics`, of the gatekeeper, whose precheck is exactly the command of criterion 6, with
   no pipe. Its trigger is `*/15 * * * *` with no `schedule.every_minutes` or a value up to 15, and
   the trigger of that value when it is larger (`*/20 * * * *`, `*/30 * * * *`, `0 * * * *`), as
   "Stale locks" does with 10.

9. **The gatekeeper acts on the printed topics with the scan's own rules.**
   Given the gatekeeper's SOUL, on both forges,
   When its new "**Input 4: waiting topics" is read,
   Then it runs the precheck's exact command and says:
   - exit 4: end the run, with no comment and no label change; exit 1: say so, quoting the forge's
     message, and change nothing;
   - before acting on a line, run the command again, and act only if that line is still printed
     (another scan or a relay may have acted meanwhile);
   - then apply step 2 of the waiting-topics scan to that topic, and to no other. The rules are not
     written a second time, and no lock is taken.

10. **The scan asks about a dependency that cannot be found.**
    Given the waiting-topics scan in the SOULs of release and the gatekeeper, on both forges,
    When its cases are read,
    Then the two ask cases (with and without `factory:needs-human`) cover ` not-planned` and
    ` not-found`, the question says which of the two each dependency is, and the "Unblocked" case
    needs every line to be `completed`. The rest is today's text: the order of the cases, the
    **Rule:** id, the markers `factory:next` and `factory:unblock`, and the commands. The two scans
    stay the same but for the bot's name. Neither SOUL says any more that a dependency closed by
    hand is noticed "at the next release or no-go, and never otherwise": both name the 15-minute
    check.

11. **The documents say what the squad does.**
    Given the files below,
    When they are read,
    Then:
    - `squad/FLOW.md` rule 6, and `docs/how-it-works.md` ("Topics that depend on other topics"), name
      the "Go, after #m" given in Orca and the 15-minute check. The second also says that such a
      condition is not read when the owner decides with the `human:go` label on the forge;
    - `docs/bots/po.md` names the condition; `docs/bots/gatekeeper.md` the "Waiting topics" check;
      `docs/bots/gatekeeper.md` and `docs/bots/release.md` the question about a dependency not found;
    - `docs/configuration.md` gives the "Waiting topics" interval in its `schedule.every_minutes` row;
    - `.claude/skills/install-squad/SKILL.md` says 12 automations;
    - the section of `CHANGELOG.md` that links `/issues/108` says that the foreman's "update" creates
      the new automation, with nothing to do by hand.

Red phase: today criteria 1 to 4 and 6 to 11 are red. Criterion 5 passes, and must keep passing.

## Out of scope

- Other conditions: "after Monday", "after the v1".
- A condition given directly on GitHub or GitLab, with the `human:go` label.
- Any loosening of the dependency rule for text that comes from an issue or a comment.
- A condition on a split plan, a stale lock or a closed dependency: the owner is asked again
  (criterion 3).
- Removing or changing a dependency already recorded, and cycles between dependencies written by
  hand.
- `issue-stale` on GitLab, and a setting for the 15 minutes.
- po's intake: a `not-found` dependency is still named in the brief, and does not block.

## Existing checks changed

- `internal/render/rules_test.go`, `TestEveryMinutesSetsTheTriggers` (#40, moved to Go by #59): it
  wants 11 automations with "Stale locks" last. It becomes 12 with "Waiting topics" last, and each
  case gains its trigger (criterion 8).
- `internal/render/rules_test.go`, `TestEveryLockingPrecheckTakesItsTopic` (#41, #61, #71): the
  prechecks that name `factory:blocked` go from 9 to 10, and those that name `factory:needs-human`
  from 10 to 11, because the new one names both (criterion 8).
- `internal/forge/args_test.go`, `TestEveryVerbIsListed` (#59): 33 verbs become 34 (criterion 6).
- `internal/render/testdata/golden/`, read by `TestRenderMatchesTheGoldenFiles` (#59): rewritten with
  `-update`. These change: `automations.yaml` in the four profiles; `FLOW.md` in `default` and
  `gitlab`; every golden SOUL but the foreman's. `labels.yaml`, `forge.json` and the foreman's SOULs
  must not change.
- `internal/guardrails/check_test.go`, `no-depends-on-line` (#63): it gains the exception's sentence;
  its two current items do not change. This is a guardrail check: the owner reads the change.
- `internal/guardrails/mutations_test.go`, `TestGuardrailMutations` (#63): a 16th mutation (criterion
  4), so its loop ends at 16. The fifteen others and what they expect do not change.

No other check changes. `internal/guard/testdata/pinned.sha256` pins `squad/labels.yaml` and
`templates/.factory/project.yaml`, which stay as they are.

## Technical impact

- `squad/bots/COMMON.md` (dev): the conditional Go in "Human decisions", the exception next to the
  ban, and the new check in the list of actions allowed on a blocked topic. Mutation 11 needs the
  text " starts with `depends on` (case ignored)" to stay there exactly once.
- `squad/bots/gatekeeper/SOUL.md`, `squad/bots/release/SOUL.md` (dev): the scan; Input 4 in the first.
  `squad/bots/po/SOUL.md` does not change.
- `squad/automations.yaml`, `squad/FLOW.md`, `internal/render/render.go` and `profile.go` (dev): the
  automation and its trigger placeholder.
- `internal/forge/args.go`, `internal/cli/forge.go` (dev): `issue-waiting`, built on the helper's own
  `issue-list` and `issue-deps`, as `release-queue` is built on its reads. The adapters do not change.
- `docs/`, `.claude/skills/install-squad/SKILL.md`, `CHANGELOG.md` (dev): criterion 11.
- `internal/forge/forgetest/testdata/contract/issue-waiting.json` and the other tests (tests).
- Stored data: no new format. A relayed condition is a dependency line in a comment, as today.
- Dependencies: none.
- Squads already installed: "update" installs the kit with its binary, then syncs. Sync renders the
  SOULs and `automations.yaml`, and creates each automation that does not exist yet (foreman, "Build
  the squad", step 5). The foreman's instructions do not change.
- Cost of an idle check: one list of the open issues, plus, for each waiting topic, its body, its
  comments and one read per dependency. No model session.
- Estimated size outside the tests lane: about 190 lines added, 30 removed.

## Risks

- **self-change**: applies, `squad/` and `.claude/skills/` change. A human reads the diff.
- **security**: applies, a guardrail gets an exception. A wrong or forged number could at worst make
  a topic wait, or start it no earlier than a plain Go would: `human:go` still comes only from the
  owner's answer in Orca.
- **release**: applies as usual.
- The relay is an instruction to a model: the tests check its text, its order and the comment's
  model, not a live run. If a relay stops halfway, the topic is blocked without a Go, never started
  without its condition.
- Two scans within the same seconds (a release and the check) can post the same comment twice. The
  label changes are the same, so the state is right. Reading again before acting keeps this rare.
- A dependency line stays for good. If the owner once accepted to go on without a dropped topic and
  later gives a "Go, after #p" on the same topic, the scan asks about the dropped one again.
- A topic with one dropped and one open dependency is asked about only once the open one closes, as
  today.
- No other rule applies: **open-questions** (none), **user-data** (no format changes),
  **new-dependency** (none), **large-diff** (about 220 lines), **untrusted-instructions** (the issue
  is the owner's and gives agents no order).

## Open questions

None.
