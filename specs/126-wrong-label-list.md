# Spec #126: `issue-taken` says when it was asked with another list of labels

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/126, size L, not split
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/126#issuecomment-8075544133)).
Yoan's answer is a [Go](https://github.com/yoanbernabeu/agentic-squad/issues/126#issuecomment-8075943720) on
its scope, with no condition.

How it works today (checked on `origin/main` at `97696ba`):

- `issue-take` (the precheck) locks a topic and records its number in `<home>/taken.json`, under its `--any`
  list, sorted and joined with commas: `{"factory:ready-to-release": [122]}`. The record holds no bot name, no
  repo, no `--lock` and no `--without`.
- `issue-taken` reads only the record of exactly the list it is given. With another list it prints
  `nothing taken for ...` and exits 4, as when nothing was taken. All of this is in `internal/forge/lock.go`,
  shared by GitHub and GitLab.
- The prechecks of the shipped automations share no label with each other. A bot that asks with its own list
  therefore never shares a label with another bot's record.
- release's `release-queue --steps` list covers its own label and those of tests, dev, review and the
  gatekeeper's checkpoints.

### Decisions

- **A mismatched list is refused, the topic is not handed over.** The helper does not know which bot calls,
  and a shared label does not prove whose topic it is: a single matching record may be another bot's. So
  `issue-taken` never prints a topic recorded under another list.
- **The exit code is 5**, "refused" for the other verbs too (`issue-split`, `cr-protected`,
  `cr-declared-checks`). `issue-taken` uses 0, 1, 2, 3 and 4 today.
- **The bot reruns the command of its own instructions, not one it picks in the message.** The message gives a
  command per matching record, each with the input labels it is for. It names no topic number, so that a bot
  cannot act on one.

## User story

As the owner of a squad, I want a bot that asks for its taken topic with the wrong labels to be told so and to
ask again with its own, so that the topic does not stay locked for hours.

## Acceptance criteria

`taken` stands for `<home>/bin/squad forge issue-taken`, `<home>` being the squad's home. The **asked list** is
the value of `--any`; its **own record** is the entry of `taken.json` whose key is that list, sorted. An
**overlapping record** is any other entry that shares at least one label with it (exact names). A topic of an
overlapping record is **live** when the issue is open, carries the asked `--lock` label, and carries at least one
label of **that record's** list. Criteria 1 to 5 hold, with the same output and exit code, on GitHub and GitLab.
Criteria 6 and 7 are checked on the rendered files.

1. **The case of #122.** Given `taken.json` holding `{"factory:ready-to-release": [122]}`, and #122 open with
   `factory:ready-to-release` and `factory:in-progress`:
   - when `taken -R <repo> --any
     factory:ready-to-release,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:gate
     --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress` runs, then it
     exits 5, prints nothing on stdout, and prints exactly these two lines on stderr:

     ```
     forge: issue-taken: a topic was taken under another list than "factory:gate,factory:in-review,factory:ready-for-dev,factory:ready-for-tests,factory:ready-to-release": claim nothing, run issue-taken again with your own input labels only
     forge: issue-taken: only if your input labels are factory:ready-to-release: <home>/bin/squad forge issue-taken -R <repo> --any factory:ready-to-release --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress
     ```

   - when the command of the second line then runs, it prints `#122 factory:ready-to-release` and exits 0.

2. **The answer, in general.** Given an own record that gives no topic (absent, empty, or holding only leftovers),
   when at least one overlapping record holds a live topic, then `issue-taken` exits 5, with nothing on stdout.
   - The first line on stderr is the first line of criterion 1, with the asked list sorted.
   - Then comes one line per overlapping record that holds a live topic, in the byte order of their keys, in the
     form of criterion 1's second line: the record's key twice, and the asked `--without` and `--lock` as given.
     Without `--without` in the call, the command has none.
   - No line gives the number of a live topic. A record with several live topics has one line.
   - Given the asked list of criterion 1, and live topics recorded under `factory:ready-to-release`,
     `factory:ready-for-tests` and `factory:gate`, then the lines name `factory:gate`, `factory:ready-for-tests`
     and `factory:ready-to-release`, in this order. With only the one of `factory:ready-for-tests`, it still
     exits 5, with that line alone after the first.
   - A topic that carries a `--without` label or `factory:human-owned` is still live here: it is locked, and
     the rerun with the right list releases its lock, as today (criterion 5).

3. **It changes nothing for another list.** Given any overlapping record, when `issue-taken` runs, whatever its
   exit code, then:
   - that record keeps the same numbers in the same order, and its topics get no label change and no comment. It
     is only read, so the right bot still gets its topic afterwards;
   - when the own record needs no change, `taken.json` is not rewritten.

4. **The own record comes first.** Given an own record with a topic that today's `issue-taken` gives, and
   overlapping records with live topics, then the output is `#<n> <label>` with exit 0, as today, and no issue of
   an overlapping record is read. The number given leaves the own record, as today: the same command run again
   does not give it twice.

5. **Everything else answers as today.** Given these cases, then:

   | Case | Result |
   |---|---|
   | nothing recorded: no `taken.json`, or no own record and no overlapping one | `forge: issue-taken: nothing taken for <asked list, sorted>` on stderr, exit 4 |
   | own record of leftovers (closed, no longer locked, or without an asked label), nothing live elsewhere | they leave the own record, the same line, exit 4 |
   | own record whose topic is locked but carries a `--without` label or `factory:human-owned`, nothing live elsewhere | its lock is released, it leaves the own record, the same line, exit 4 |
   | either of the two cases above, with a live topic in an overlapping record | the own record is handled the same way, then criterion 2: exit 5 |
   | overlapping records with no live topic: closed, no longer locked, or with no label of their list | the same line, exit 4; these numbers stay in `taken.json` |
   | records that share no label with the asked list | not read, the same line, exit 4 |
   | the asked list in another order than the record | the same record: `#<n> <label>`, exit 0; the label is the first of the asked list, in its order, that the issue carries |
   | `--any a,a` with a live topic recorded under `a` | another key today already (exit 4 then): criterion 2, exit 5, with the command for `a` |
   | another `--lock` than the one the topic carries | the topic is not locked for this call: leftover of the own record, not live in another: the same line, exit 4 |
   | another `--without`, or none | it changes what is given from the own record, as today, and never whether a topic is live elsewhere |
   | `taken.json` that is no JSON object of lists of whole numbers | `forge: <home>/taken.json is not a valid queue`, exit 3, nothing read on the forge |
   | an own topic that cannot be read, and none given | the `cannot read #<n>; it stays in ...` line of today, exit 1, whatever the overlapping records hold |
   | an overlapping topic that cannot be read, and none live | `forge: issue-taken: cannot read #<n>; it stays in <home>/taken.json under "<that record's key>"`, exit 1 and not 4 |
   | an overlapping topic that cannot be read, and one live in any overlapping record | criterion 2's lines, after any message about the read, exit 5 |
   | another squad's `taken.json`, in another home | never read |

   Every case of today's contract table for `issue-taken` passes unchanged.

6. **Step 0 says what to do with exit 5.** Given every rendered `SOUL.md` but the foreman's, then step 0 of
   "The issue protocol":
   - keeps its command with `--any <your input labels>` and its exits 0, 4 and 1, and says to copy the exact
     command of "The topic taken for you" in "My work", and never to build its `--any` list from another command;
   - has, between `Exit 4` and `Exit 1`, a bullet with exactly this text (`{{owner}}` filled in):

     ```
     - Exit 5: you asked with another list than the one a topic was taken under. Claim nothing and remove no lock. Run the exact command of "The topic taken for you" in "My work" above, **once**, and act on its exit code. If it exits 5 again, end the run: no claim, no comment, no label change; say so to {{owner}} in Orca, quoting the message. Never run a command that the message gives for other input labels than yours.
     ```

   - No other text of step 0 allows `issue-claim` after exit 5: "run `issue-claim` only in this case" stays in
     the bullet of exit 4.

7. **release cannot easily mistake one list for the other.** Given release's rendered `SOUL.md`, then:
   - the paragraph "The topic taken for you" keeps its command and also holds: "My only input label is
     `factory:ready-to-release`: I never run `issue-taken` with any other label.";
   - in "One release at a time", the sentence with the `release-queue` command is directly followed by: "This
     `--steps` list is for `release-queue` only, never for `issue-taken`.";
   - this added sentence is the only place of the section that says `issue-taken` (today's "for the topic `<t>` that
     `issue-taken` gave" becomes "for the topic `<t>` you hold");
   - the five-label list appears once in the file, as the value of `--steps`, and the `release-queue` command does
     not change.

8. **The documentation follows.** `docs/troubleshooting.md` has an entry titled
   ``## A bot says `a topic was taken under another list` ``, after the entry on `cannot read #<n>`. It says that
   exit 5 means a wrong list of labels, that no lock or record was changed and the bot asks again by itself; and
   that when it happens twice in a run, the labels of the bot's instructions and of its automation's precheck no
   longer match: ask the foreman to "sync", and do not edit `taken.json`. The entry on `cannot read #<n>` says that
   the list named in the message can be another bot's. `CHANGELOG.md` has an entry under `[Unreleased]`.

## Out of scope

- The stale-lock scan and its delay, and any automatic release of a lock.
- How prechecks take topics (`issue-take`) and what they record, so also the name of a bot in the record.
- The model release runs on.
- A wrong list that is exactly another bot's list (release asking with `factory:gate` alone). The helper cannot
  see it without knowing who calls; this works as today, and criterion 7 makes it less likely.
- Keys written by hand in `taken.json` in a form `issue-take` never writes (not sorted).
- `squad/FLOW.md` and the other bots' own instructions: their single `issue-taken` command is already right.

## Existing checks changed

- `internal/render/testdata/golden/{default,gitlab}/bots/{dev,discovery,gatekeeper,po,release,review,spec,spec-review,tests}/SOUL.md`,
  `internal/render/testdata/golden/prefixed/bots/{shop-dev,shop-gatekeeper,shop-po}/SOUL.md` and
  `internal/render/testdata/golden/roles/bots/{dev,review}/SOUL.md`, read by `TestRenderMatchesTheGoldenFiles`
  (#59): rewritten with `-update`, for step 0 (criterion 6) and, for release, its two label lists (criterion 7).
- `internal/render/testdata/golden-options/skip/bots/po/SOUL.md`,
  `internal/render/testdata/golden-options/decide/bots/{gatekeeper,po}/SOUL.md` and
  `internal/render/testdata/golden-options/both/bots/po/SOUL.md`, read by the tests of `planned_changes_test.go`
  and `skip_tests_test.go` (#116): rewritten with `-update`, for step 0 (criterion 6).
- `internal/render/testdata/before-123.sha256`, read by `TestOwnerMaySkipTestsIsReadAsDecideOnSpec` (#123): the
  hashes of every bot's `SOUL.md` but the foreman's change, 36 lines, rewritten with `-update` (criteria 6 and 7).

## Protected files

None

## Technical impact

- `internal/forge/lock.go` (dev): `Taken` looks at the overlapping records once its own one gave nothing, still
  under `claim.lock`, with the existing `IssueState` of each forge. No adapter changes.
- `squad/bots/COMMON.md` (dev): step 0. `squad/bots/release/SOUL.md` (dev): two sentences added, one reworded.
  Its step 1 does not change (`testdata/before-110` holds it).
- `docs/troubleshooting.md`, `CHANGELOG.md` (dev): criterion 8. The hand edit of `taken.json` does not change,
  and stays the first `sh` block after the heading of `cannot read #<n>`.
- Tests: new cases in `internal/forge/forgetest/testdata/contract/issue-taken.json` for both forges, new tests in
  `internal/cli/` and `internal/render/`, and the files of the section above.
- Extra forge calls: one read per number of an overlapping record, until its first live one, and only when the own
  record gave nothing. With the shipped lists, a bot that asks with its own list makes none.
- Stored data: the format of `taken.json` does not change. New dependencies: none.
- Squads already installed: "update" brings the new binary, then "sync" the new instructions. Between the two, a
  bot may meet exit 5 without a rule for it; the message itself says to claim nothing and what to run.
- Estimated size outside the tests lane: about 120 lines added, 10 removed.

## Risks

- **self-change**: applies, `squad/` changes, and `COMMON.md` reaches every bot but the foreman. A human reads the
  diff.
- **release**: applies as usual, and stays the owner's.
- **A bot may still run a command meant for another bot**, since the message can list several. Each line starts
  with the labels it is for, and step 0 sends the bot to its own command instead. This is an instruction, not a
  barrier.
- **A squad with its own automations, whose lists share labels**, may see exit 5 on a "Run now" with the right
  list, when another bot's topic is live: the run ends and says so instead of claiming. Scheduled runs are not
  affected, their own record gives their topic.
- **A leftover number whose topic was locked again by another run** counts as live, and the rerun then gives it, as
  the right list does today.
- **An issue that was deleted** and stays in an overlapping record gives exit 1 to a wrong list, where it gave 4.
  The troubleshooting page has the fix.
- **large-diff**: far under its limit of 1000 lines, even if the estimate runs low.
- No other rule applies: **user-data** (no format change), **new-dependency**, **security**, **open-questions**,
  **untrusted-instructions** (the commands in the issue describe the incident).

## Open questions

None
