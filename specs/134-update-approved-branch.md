# Spec #134: update an approved branch from `main` without a new review

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/134, size L, not split
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/134#issuecomment-8126310763)).
Yoan's answer is a Go that also drops the changelog of this repo
([decision](https://github.com/yoanbernabeu/agentic-squad/issues/134#issuecomment-8127237122)):

> et si on vire ce changelog qui nous gonfle ? et donc go

How it works today (checked on `origin/main` at `2f053bf`, v0.41.0):

- Release sends any topic whose branch is behind `main` back to dev, then review, then the gatekeeper
  (`squad/bots/release/SOUL.md`, step 1). A model decides "behind or not"; on #47 it was wrong.
- `cr-merge --match-head` merges one exact commit or nothing (#110).
- `cr-protected` (`internal/forge/protected.go`) already reads a PR, fetches its branch and base in the
  reference clone without touching a ref, and reads the checks of one exact head, on both forges.
- `factory-guard` lists what a merge's author changed with `git show --remerge-diff` (#48).

The past cases, replayed with git 2.43 on the commits release named:

| Topic | Branch, `main` | Git's own merge |
|---|---|---|
| #47 | `92fcab3`, `2ac27c1` | nothing to merge: a false alarm |
| #86 | `bead3e2`, `d2dbd24` | conflict in `tests/test.sh` |
| #108 | `7b04be2`, `5a6342b` | conflict in `CHANGELOG.md` only |
| #123 | `27f4788`, `32ba3c2` | clean, but the entry lands under 0.38.1, already released |

### What happens to `CHANGELOG.md`

**The file is deleted from this repo, with all its content, and nothing replaces it in the repo.** Its past
content stays readable in git, at the tag `v0.41.0`, and the README links to it there. From now on the notes
of a version are its GitHub Release, which release already writes. No past entry is copied anywhere.

### Decisions

- **One new verb, `squad forge cr-update`**, does the update, the proof and the wait. Release only acts on its
  exit code.
- **No worktree at all.** The issue asks for a throwaway worktree. `git merge-tree --write-tree` computes the
  merge without one, and `git commit-tree` writes the commit: no file is checked out, no hook runs, and there
  is nothing to clean up. The pushed tree is then what git computes, by construction. This needs **git 2.38**;
  the server's Ubuntu 24.04 has 2.43.
- **The proof uses the same `merge-tree`, not the `--remerge-diff` of #48.** Tried: when an author resolves a
  modify/delete or a binary conflict by keeping their own version, `--remerge-diff --name-only` prints
  nothing, as for a clean merge. `merge-tree` exits 1. The rest (reading the PR, the fetch, the checks) is
  reused from `cr-protected`.
- **The number of updates is counted in git**: the merges between the covered commit and the head. Nothing is
  stored, so a new session finds the same number.

## User story

As the owner of a squad with several approved topics, I want an approved branch that is only behind `main` to
be updated by a command that proves nothing else came in, so that it ships without paying for a new dev,
review and gatekeeper run.

## Acceptance criteria

`cr-update` stands for `squad forge cr-update -R <repo> <pr> --issue <n> --clone <path> --base <branch>`, the
four options and arguments being required. `main` stands for the value of `--base`. Criteria 1 to 9 hold with the same
output and exit code on GitHub and GitLab. They are tested as `cr-protected` is: real git in throwaway repos,
recorded forge answers, a fake clock.

**Terms**

- **`H`** is the head of the PR's branch and **`M`** the head of `main`, both read from `origin` in this run.
- **`A`** is the approved commit: the `head=` of the latest `<!-- factory:release-go head=<A> -->` line in the
  issue's **trusted** comments, read as `release-queue` reads it.
- A **covered commit** is `A`, or the `head=` of the latest trusted
  `<!-- factory:release-holds approved=<A> head=<C> -->` line, when its comment is not older than the Go's.
- A **carried merge** is a commit for which all of this is true:
  - it has exactly two parents;
  - its second parent is `M` or an ancestor of `M`;
  - `git merge-tree --write-tree <first parent> <second parent>` exits 0 and gives the commit's own tree;
  - no changelog is **combined**: no file whose name without its last extension is `CHANGELOG`, `CHANGES` or
    `HISTORY`, in any case and any folder, has in that tree a content that differs from both parents' (a file
    absent from a parent differs from it).
- **`<k>`** is the number of commits from `H` back to the first covered commit, following first parents.
- A **printed path** is the path as git stores it (read with `-z`, so git quotes nothing and `core.quotePath` plays
  no part), passed once through `shown` of `internal/forge/protected.go`, the rule `cr-protected` already uses:
  - a character that Go's `unicode.IsPrint` accepts stays as it is: this includes a double quote, a backslash, a
    space and a printable non-ASCII character such as `é`;
  - any other character becomes its Go escape in ASCII: a newline is `\n`, a tab `\t`, a no-break space `\u00a0`;
  - a byte that is not valid UTF-8 becomes `\ufffd`;
  - no quotes are put around the path.

  So a backslash in a name looks like the start of an escape. This is accepted: a person reads the line, and no
  command reads the path back.

### The command

1. **An up-to-date branch is never sent back (#47).**
   Given `H` is a covered commit and `M` is an ancestor of `H`,
   When `cr-update` runs and the checks of `H` are over (criterion 6),
   Then it pushes nothing, prints exactly `ready <H> <M> 0` on stdout, and exits 0.

2. **A clean merge is pushed as one commit.**
   Given `H` is covered, `M` is not an ancestor of `H`, and the merge is a carried merge,
   When `cr-update` runs,
   Then one commit `N` is pushed to the branch, whose parents are `H` then `M`, whose tree is the one of
   `merge-tree`, and whose message is `merge: bring main <first 7 characters of M> into #<n>`, a blank line,
   `Refs #<n>`, a blank line, `Factory-Role: dev`. After the wait, stdout is `ready <N> <M> 1` and the exit
   code 0. The push uses no `+`, no `--force` and no `--force-with-lease`, and runs no hook.
   And in the clone, the local branches, the worktrees, the index and the files are as before, whatever the exit
   code (the remote-tracking ref of the pushed branch may move).

3. **A conflict pushes nothing (#86, #108).**
   Given a conflict in a test file, one in `CHANGELOG.md` only, a modify/delete conflict, or a binary one,
   When `cr-update` runs,
   Then nothing is pushed, it exits 5, stdout is `back <H> <M> <k>`, and stderr is
   `forge: cr-update: refused: main conflicts with the branch in <files>`, the printed paths separated by
   `, `, sorted by the bytes of the path before it is escaped. The whole message is one line. For a conflict in one
   file, named `a`, a newline, `b.txt` in the first case and `café.txt` in the second, stderr is exactly:

   ```text
   forge: cr-update: refused: main conflicts with the branch in a\nb.txt
   forge: cr-update: refused: main conflicts with the branch in café.txt
   ```

4. **The Go carries over only through carried merges.**
   Given a chain of first parents from `H` to a covered commit,
   When every commit of the chain, the covered one aside, is a carried merge, whoever made it,
   Then the command goes on, with `<k>` their number.
   Otherwise it pushes nothing, exits 5 with `back <H> <M> 0`, and stderr names the first bad commit from `H`:
   `forge: cr-update: refused: <first 7 characters> is not a clean merge of main: the Go does not cover <first
   7 characters of H>` (on one line). One test for each, also when `M` is already in the branch:
   - an ordinary commit after `A`, even an empty one;
   - a merge with one more changed file, in the dev lane, which `factory-guard` accepts;
   - a merge whose conflict was resolved by keeping the branch's own binary file;
   - a merge of a branch that is not in `main`'s history;
   - a merge whose first parent is `main` and the second the branch;
   - an octopus merge;
   - a branch rewritten so that no covered commit is in it (the three cases below).

   The walk starts at `H`, follows first parents, and stops at the first commit that is covered (the command goes on)
   or that is neither covered nor a carried merge (the bad commit). It cannot run out of commits: a root commit has no
   parent, so it is never a carried merge, and a root that is not covered is itself the bad commit. No other text is
   needed. For a rewritten branch, the result is always exit 5, `back <H> <M> 0` and the stderr line above, with this
   commit named first:

   | Rewritten branch, with no covered commit | Commit named |
   |---|---|
   | `H` is an ordinary commit | `H` |
   | every commit from `H` is a carried merge, down to the root | the root |
   | `H` is itself the root | `H`, so the line holds the same 7 characters twice |

   And a `factory:release-go` or `factory:release-holds` line in an untrusted comment, or a `release-holds` line
   with another `approved=`, covers nothing. When the trusted comments cannot be read, the exit code is 1.

5. **A combined changelog is not carried over (#123).**
   Given the topic and `main` both changed `CHANGELOG.md` since their merge base, and git merges the two
   without a conflict, as with the three versions of #123 (base, branch, `main`) kept as frozen files,
   When `cr-update` runs,
   Then it pushes nothing, exits 5 with `back <H> <M> <k>`, and stderr is
   `forge: cr-update: refused: merging main combines two versions of CHANGELOG.md: check where the entry lands`.
   The file is a printed path; several are sorted and separated as in criterion 3.
   The same holds for `docs/changes.md`. When only the topic, or only `main`, changed the file, the merge is
   pushed.

6. **It waits for the checks of the exact head.**
   Given criterion 1 or 2,
   When the command waits,
   Then it reads the checks of that commit every 30 seconds, as `cr-protected` does, and stops when two reads in a
   row find every check over (passed, failed, cancelled or skipped). A read made while the forge still shows the
   former head, or shows no check, is an unreadable one, never a green one.
   And red checks do not change its exit code: `cr-checks` tells the result.
   And after 60 minutes on one commit, or 10 unreadable reads in a row, it exits 1.

7. **`main` moves again: 3 updates at most.**
   Given the checks are over,
   When the command reads the head of `main` again and it is not in the branch,
   Then it starts again from criterion 2 on the new head. When `<k>` is already 3 and `main` is not in the branch, it pushes
   nothing, exits 5 with `back <H> <M> 3`, and stderr is
   `forge: cr-update: refused: main was already merged 3 times since the Go`.
   Two runs of the command, the first one killed during the wait, push no commit twice and count the same as
   one run. With `<k>` at 3 and `main` in the branch, it exits 0.

8. **Anything it cannot tell exits 1 and pushes nothing.**
   Given one of these, one test each: the PR is closed, comes from a fork, has another base than `--base`, or has
   a branch that does not start with `factory/<n>-`; the branch or `main` is missing on `origin`; the branch is not
   at the PR's head; a fetch fails; `git merge-tree` exits with another code than 0 or 1 (a git older than 2.38);
   the clone has no git identity; the push is refused because the branch moved, or fails,
   When `cr-update` runs,
   Then stdout is empty, stderr is one or more lines that start with `forge: cr-update: `, the exit code is 1, and the
   branch on `origin` is as it was found.
   When a push of an earlier turn of criterion 7 went through, that commit stays.

9. **A Go with no recorded commit works as today.**
   Given no trusted `factory:release-go` line on the issue,
   When `cr-update` runs,
   Then it goes on as in criterion 1, with `<k>` 0, when `M` is in the branch. Otherwise it pushes nothing, exits
   5 with `back <H> <M> 0`, and stderr is `forge: cr-update: refused: no release Go names a commit`.

10. **`factory-guard` accepts the commit, and nothing more.**
    Given both guard templates, unchanged, and a `main` that changed a test, a spec and a protected file,
    When the guard runs on a branch that ends with the commit of criterion 2,
    Then it passes. With one more change in `tests/`, `specs/` or `.github/` in that same merge, it fails and
    names the file.

### Release

11. **Release follows the command.**
    Given release's SOUL, `squad/FLOW.md` and the foreman's SOUL,
    When they are read and rendered on both forges,
    Then they hold exactly the texts of "Exact texts" below: release runs `cr-update` before any merge, checks
    CI with `cr-checks`, merges `<H>` only, through `--match-head`, sends exit 5 back to dev, and asks the owner after
    a second exit 1. A CI that is red once `main` was merged goes back to dev; with `<k>` 0 it is asked about, as today.
    No instruction tells release to compute "behind or not" itself.

### The changelog leaves this repo

12. **The file is gone, and nothing points to it.**
    Given the repo,
    When its files are listed,
    Then there is no `CHANGELOG.md` at its root, and `README.md` holds no relative link to it: it links
    `https://github.com/yoanbernabeu/agentic-squad/blob/v0.41.0/CHANGELOG.md` for the versions up to 0.41.0 and
    `https://github.com/yoanbernabeu/agentic-squad/releases` for all of them.

13. **`squad update` reads "What's new" from the GitHub Releases.**
    Given a new kit downloaded from a GitHub source, at a release `vX.Y.Z`, that differs from the installed one,
    When `check` or `apply` runs,
    Then it makes one more request, `GET <API>/repos/<source>/releases?per_page=100`, and prints, where the
    changelog was, `## What's new (release notes)`, then for each release, the newest first, a line `### <tag>`
    and its notes, with a blank line between two releases. The releases are those whose tag is a `vX.Y.Z` above the installed
    version and not above the new one, compared as numbers (`v0.9.0` is below `v0.10.0`), drafts and
    pre-releases left out. When the installed version is not a `vX.Y.Z`, only the new one is shown. CRLF
    line ends become LF, blank lines around the notes go, and empty notes are `(no notes)`.
    And the profile's section is titled `## Your profile: new or changed options, see the release notes`.
    And no file named `CHANGELOG.md` is read in either kit.

14. **Unreadable notes never stop an update.**
    Given the case of criterion 13,
    When the request fails, answers an error or something else than a list, or does not list the new version,
    Then the section holds only `The release notes could not be read: https://github.com/<source>/releases`, and
    the rest of the output and the exit code do not change.
    And with `KIT_FROM`, a source that is not `owner/name`, a new version that is not a `vX.Y.Z`, or `UP TO DATE`, there is
    no such request and no such section.

15. **An older `squad` updates to a kit without the file.**
    Given the released kits of `internal/upgrade`, and this kit without `CHANGELOG.md`,
    When their own `update.sh check` then `apply` run,
    Then both exit 0, print no "What's new", and the new kit is installed.

### The docs

16. **The docs tell it.**
    Given `docs/bots/release.md` and `docs/configuration.md`,
    When they are read,
    Then the first says that release merges `main` into an approved branch itself when the merge is clean, that your
    Go then holds with no new review, that a conflict, a changelog changed on both sides, or a fourth update goes back
    to dev, and that "May change" includes this merge commit; the second, in its `release` row, says that this
    needs git 2.38 or later on the server.

Red phase: 10 passes today and must keep passing, and so does 15 except for the missing file. The others are red.

### Exact texts

Fixed here so that tests can write the goldens before the code exists. In `squad/bots/release/SOUL.md`, step 1
becomes:

````text
1. **Check before acting**: the linked PR is ready (not a draft). Then run `{{squad_home}}/bin/squad forge cr-update -R {{repo}} <pr> --issue <n> --clone {{clone}} --base {{release_branch}}` (`<pr>` is the PR's number, `<n>` the topic's). The command decides, not me, whether the branch is behind `{{release_branch}}`. When it is, the command merges `{{release_branch}}` into it and pushes, only if the merge is clean and only merges of `{{release_branch}}` came in since {{owner}}'s Go. Then it waits until the checks are over, for up to an hour each time `{{release_branch}}` moves: I start it once and wait for its end. If my session cuts it short, I run it again, twice at most: it pushes nothing twice. It ends with one line, where `<H>` is the branch head, `<M>` the head of `{{release_branch}}` and `<k>` how many times `{{release_branch}}` was merged since the commit the Go covers. Act on the exit code:
   - **Exit 0**, `ready <H> <M> <k>`: `<H>` is up to date and **covered** by the Go. CI must be green: `{{squad_home}}/bin/squad forge cr-checks -R {{repo}} <pr>` exits 0.{{planned_release_ci}} CI not green: do not merge; when `<k>` is 0, escalate with **Rule:** `none: CI not green`; otherwise go back to dev as after exit 5, with the reason "CI is not green once `{{release_branch}}` is merged". When `<k>` is not 0, the comment that announces the merge also says that `{{release_branch}}` was merged <k> time(s) since the Go, with no new review.
   - **Exit 5**, `back <H> <M> <k>`: do not merge and do not escalate. Comment on the issue, with the reason that the `forge: cr-update: refused:` line gives:
     ```
     ### 🚀 release — Update from main before release
     <the reason>: back to dev for the update from main, then CI, review and the gate. Your Go is kept if only `main` comes in.

     <!-- factory:release-update main=<M> head=<H> -->
     ```
     then `{{squad_home}}/bin/squad forge issue-labels -R {{repo}} <n> --remove factory:ready-to-release,factory:in-progress --add factory:ready-for-dev`, and end the run.
   - **Exit 1**: run it once more. **A second exit 1, any other exit, or a third run cut short**: do not merge; escalate with **Rule:** `none: branch not updated`, quoting the `forge: cr-update:` line.
   - I never merge a head that is not covered, and I never merge on a CI that is not green.{{planned_release_never}}
````

In its step 2, the end of the bullet **Exit 5 or exit 1** becomes:

````text
Start step 1 again, from `cr-update`, then this step 2, once per run. A `{{release_branch}}` that moved is then merged in, and a head that is no longer covered goes back to dev, by step 1's own rule.
````

In rule 8 of `squad/FLOW.md`, the second sentence ("A topic whose branch is behind ...") and the first words of
the third ("The Go holds only when") become:

````text
When its branch is behind `{{release_branch}}`, release merges `{{release_branch}}` into it with `squad forge cr-update`, with no new review: the Go covers the new commit, because the command proves that only clean merges of `{{release_branch}}` came in. A conflict, or any other change, sends the topic back to dev for the update instead of to the owner. After that, the Go holds only when
````

In `squad/bots/foreman/SOUL.md`, `what's new (the changelog)` becomes `what's new (the release notes)`, and
`the new options, from the changelog,` becomes `the new options, from the release notes,`.

With these edits and no other, `sha256sum` gives:

```text
403eb6e6fabd6e09fc44d2180b6c14c3630c15d08f302edbd09af3b4ee8307ac  squad/bots/release/SOUL.md
a57ff19ea75250889b73471fe2342d0d15da97e7f592d78a42d9166416293cf4  squad/FLOW.md
586ba485888ece7c6ea154233f199e774c6e430e169ebcb98b2d91ba51464c2b  squad/bots/foreman/SOUL.md
```

## Out of scope

- Resolving any conflict, or moving a changelog entry.
- Any change to the human release Go, to review's Release Go check (#77, #111) or to the gatekeeper.
- Updating a branch that has no release Go, or a topic that is not at the head of the release queue.
- The runs that Orca starts for a topic that only waits its turn, as today.
- The changelogs of other projects: the kit still supports them, and the texts that name `CHANGELOG.md` in the
  SOULs of release and review, `squad/FLOW.md` and `docs/bots/` stay, since they serve those projects.
- A changelog under another name than those of the terms (`NEWS`, `RELEASES`): the #123 case stays possible
  there. This is a known limit.
- `factory-guard`: it needs no change (criterion 10). It does not see a conflict resolved by keeping one's own
  binary or deleted file (see Decisions): this gap exists today and is a topic of its own.
- More than 100 releases between two updates: the oldest ones are not shown.

## Existing checks changed

The changelog is deleted (criterion 12). These checks read the root file, and go or lose that part:

- `internal/cli/boardweb_gitlab_test.go`, `TestBoardGitLabChangedFiles` (#47), `TestOrcaPanelGitLabChangedFiles`
  and `TestOrcaPanelGitLabDocs`, "AC14 — the released entry of CHANGELOG.md stays" (#104): the file leaves the
  two lists, the subtest goes.
- `internal/cli/handover_test.go`, `copyKit`, used by `TestShimsHandOverToTheBinary` and
  `TestUpdatesAcrossKits` (#59): it no longer copies the file.
- `internal/upgrade/upgrade_test.go`, `thisKit` (#59): the same. `TestReleasedKitsUpdateToThisOne` then proves
  criterion 15.
- `internal/guard/specs_test.go`, `TestRuleChangelogTellsOwnersToCopyTheGuardOfTheEmptySpecsPath` (#102): goes.
- `internal/install/no_python_docs_test.go`, `TestOwnersAreToldAboutPython`, its "AC7 — the changelog says
  that ..." subtests (#103): go; those on the manual and the README stay.
- `internal/install/bootstrap_orca_docs_test.go`, `TestOwnersAreToldAboutTheLatestOrca` (#131): goes.
- `internal/render/`, the subtest on `CHANGELOG.md` of each of these goes:
  `TestTheDocumentsTellGoAfter` AC11 (#108), `TestTheDocumentsTellTheMergeOfAnUpdatedBranch` AC10 (#110),
  `TestTheDocumentsTellWhenAGoHolds` AC9 (#111), `TestTheDocumentsTellDecideOnSpec` AC11 (#114),
  `TestTheDocumentsTellArbitrate` AC12 (#115), `TestTheDocumentsTellPlannedChanges` AC11 (#116),
  `TestTheDocumentsTellOwnerMaySkipTests` AC11 (#123), `TestTheDocumentsTellAnotherList` AC8 (#126),
  `TestTheDocumentsTellAGoThatCoveredLargeDiff` AC7 (#127).

"What's new" has a new source (criteria 13 and 14):

- `internal/cli/update_test.go`, `TestUpdateCheckReportsAndChangesNothing` (#59): the profile title changes, and
  the changelog section goes, since the kit comes from `KIT_FROM`.
- `internal/cli/update_test.go`, `TestUpdateCheckReleaseNotes` (#99), AC1 (the two "latest release" cases) and
  AC2: the section is printed, and AC2's list of requests gains one.

Release has new instructions (criterion 11):

- `internal/render/release_test.go`, `TestRuleReleaseSendsABranchBehindMainBackToDev` (#77): it runs the git test
  of the old step 1, which goes; criteria 1 to 4 replace it.
- `internal/render/protocol_test.go`, `TestRuleReleaseShipsInTheOrderOfTheGo` (#77): it no longer wants
  `git merge-base --is-ancestor origin/main <H>`.
- `internal/render/merge_updated_branch_test.go`, `TestReleaseMergesTheCoveredCommit` (#110): "AC8 — exit 5 or 1"
  wants `cr-update` in place of `git fetch`; "AC9 — step 1 does not change" keeps its rule with new copies of
  `testdata/before-110/release-step-1.{default,gitlab}.md`.
- `internal/render/testdata/golden/{default,gitlab}/bots/release/SOUL.md`, `golden/{default,gitlab}/FLOW.md`,
  `golden/{default,gitlab,roles}/bots/foreman/SOUL.md`, `golden/prefixed/bots/shop-foreman/SOUL.md` (#59),
  `golden-options/decide/FLOW.md` (#116) and 12 hashes of `before-123.sha256` (#123: FLOW, release and foreman, in
  four sets), read by `TestRenderMatchesTheGoldenFiles`, `TestBoardGitLabForemanSoulOnGitHub`,
  `TestArbitrateIsAKeyOfTwoRules`, `TestPlannedChangesIsReadAsDecideOnSpec` and
  `TestOwnerMaySkipTestsIsReadAsDecideOnSpec`: rewritten.
- `internal/forge/args_test.go`, `TestEveryVerbIsListed` (#59): 39 verbs, not 38.

**One tests step is enough.** Tests makes the edits of "Exact texts" in its working tree, checks the three hashes,
runs `go test ./internal/render -update`, restores the three files of `squad/`, and commits only the tests lane. The two copies of
`before-110` are step 1 of the new goldens.

No other check changes. `internal/guard/testdata/pinned.sha256` and `tests/fixtures/files.sha256` pin no file this
topic changes; for `.factory/project.yaml`, see Risks.

## Protected files

None

## Technical impact

Lines outside the tests lane, added and removed, counted per file:

| File | Lines |
|---|---|
| `internal/forge/update.go` (new): criteria 1 to 9, on `gitClone`, `Change` and `ChangeChecks` of `protected.go` | 210 |
| `internal/forge/protected.go`, `internal/forge/args.go`, `internal/cli/forge.go`: the shared parts, the verb, the markers | 40 |
| `internal/cli/update.go`: criteria 13 and 14, `changelogNews` removed | 85 |
| `squad/bots/release/SOUL.md`, `squad/FLOW.md`, `squad/bots/foreman/SOUL.md` | 17 |
| `docs/bots/release.md`, `docs/configuration.md`, `README.md` | 35 |
| **Subtotal** | **about 390, up to 500** |
| `CHANGELOG.md`, deleted | 915 |
| **Total** | **about 1,300** |

- Stored data: none. No new marker, label or automation. The covered commits come from the two existing markers.
- Dependencies: no package. git 2.38 on the server, for this command only.
- Exit codes: 0, 1, 2 (usage), 3 (configuration) and 5 (refused), as for `cr-protected`.
- **The human Go.** The command writes no marker: `A` stays the commit you approved. If a carried topic later goes
  back through dev, review compares it with `A` and the gatekeeper decides, as today.
- Squads already installed get the new instructions with "update" then a sync. Until the sync, release works as
  today.

## Risks

- **`.factory/project.yaml`: Yoan changes it by hand, outside this topic.** Its line 75 tells release to add the
  notes to `CHANGELOG.md` before tagging.
  - **What:** delete that line in the repo and, in the same commit, set the line of `.factory/project.yaml` in
    `internal/guard/testdata/pinned.sha256` to
    `c01f89d9c8e9f7d4c25b2eb2ea0a3db6f6f896701b6fe979787dc8ba9dcc3a41`, or `TestRuleMergeGuardAndThePoliciesArePinned`
    turns red on `main`. Use a branch outside `factory/*`. Then delete the line in the server's copy,
    `/home/orca/.squad/project.yaml`, and ask the foreman for a sync, so that release's instructions change too.
  - **When:** after the Go on this spec and **before the release Go** of this topic.
  - **In between:** topics that ship meanwhile get their GitHub Release as usual, and their entries stay under
    `## [Unreleased]`: harmless. If it is done too late, release follows the old line when it ships this
    topic, and writes a new `CHANGELOG.md` on `main`.
- **self-change**: applies, `squad/` changes. A human reads the diff.
- **large-diff**: will apply, at about 1,300 lines, 915 of them the deleted file. The release question covers it.
- **release**: this topic changes what a Go covers. A commit that is not the one you approved can now ship with no
  new review, when git alone made it. Two consequences:
  - when `main` changed a line close to the topic's, and git still merges cleanly, today's check asks you again.
    The command does not: it proves where the commit comes from, not that the surroundings are the same;
  - a clean merge can still be wrong in meaning. Only CI checks the new commit; commands declared under
    "No new automated test" (#123) are not run again on it.
- **security**: no new permission or secret. The verb pushes with the account the bots already use. Branch names,
  paths and comments are data: names are checked by git first, a path is printed on one line by the rule of
  "printed path" (see Terms), and markers count only in trusted comments.
- **user-data**: does not apply, no stored format changes. The deleted text stays in git.
- **untrusted-instructions**: applies to the issue, for its link to another repo. That link was not opened, and
  nothing here comes from it. Yoan's Go covers the rule.
- **guard-violation**, **new-dependency**: do not apply.
- With `release.merge: rebase`, a branch updated this way is merged with a merge commit (#110), so the repo must
  allow them. Today's update by dev has the same effect.
- Topics in flight when this ships, with an entry in `CHANGELOG.md`, get a modify/delete conflict once: dev
  resolves it by deleting the file, and their checks on an entry have to go.
- Release's session stays open while the command waits, up to 60 minutes per update, without calling the model.
  An agent that limits the length of a command cuts it short: it is run again, twice at most.
- A `merge=union` attribute counts as a clean merge, as the project asked. `merge-tree` reads it from the files
  checked out in the reference clone.
- This topic's own release still follows the old instructions.

## Open questions

None.
