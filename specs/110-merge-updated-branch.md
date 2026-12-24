# Spec #110: release merges a branch that was updated from `main`

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/110, size L, not split
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/110#issuecomment-8037692232)).
Yoan's answer is a plain Go, with no change of scope.

How it works today (checked on `origin/main` at `eaad326`, v0.34.0):

- `squad/FLOW.md:54` updates a topic branch by a merge, never a rebase. `release` step 2
  (`squad/bots/release/SOUL.md:22`) always runs `cr-merge --method <release.merge>`, and the default
  is `rebase`. GitHub refuses to rebase a branch that holds such a merge.
- Seen three times: PR #105, PR #107 and PR #109. The messages differ for one cause: "This branch
  can't be rebased" (#105, #109), "Base branch was modified" while `main` had not moved (#107).
- `cr-merge` takes only a method. On GitHub it runs `gh pr merge --<method> --delete-branch`; on
  GitLab, `crMerge` (`internal/forge/gitlab/gitlab.go:1240`) calls `/rebase`, waits, then `/merge`.
  Neither tells the forge which commit is expected.
- `cr-merge` can exit 0 with nothing merged by it: `gh pr merge` on a pull request already merged, at
  any commit, and GitLab's answer whose `state` is still `opened` (contract case "not merged").

What GitLab does (official documentation and GitLab's public source, read on 2026-12-24):

- [Rebase a merge request](https://docs.gitlab.com/api/merge_requests/#rebase-a-merge-request)
  rebases the **source branch** itself, asynchronously, and
  [a rebase rewrites the history](https://docs.gitlab.com/topics/git/git_rebase/). The documentation
  does not say what happens to a merge commit in the branch.
- The source says it
  ([`localrepo/rebase.go`](https://gitlab.com/gitlab-org/gitaly/-/blob/master/internal/git/localrepo/rebase.go)):
  when the target is already in the branch, the rebase returns the branch's head unchanged, merge
  commits or not. Otherwise it writes new commits and leaves the merge commits out, with the
  conflict resolutions they hold: the approved commit is replaced, even in a branch with no merge
  commit.
- [Merge a merge request](https://docs.gitlab.com/api/merge_requests/#merge-a-merge-request) takes a
  `sha` that "must match the HEAD of the source branch", else HTTP 409.
- Whether a merge commit is made is the project's own setting
  ([merge methods](https://docs.gitlab.com/user/project/merge_requests/methods/)): "Merge commit",
  "Merge commit with semi-linear history" or "Fast-forward merge". The last two need a branch that
  holds the latest target.

**Not verified:** nothing here was run against a live GitLab. The source above is GitLab's current
one; an older self-hosted instance may differ. The design below calls no rebase on GitLab, so it
does not rely on that part.

### Decisions

- **The decision lives in the helper**, `squad forge cr-merge`: there, recorded answers can test it.
  Release keeps the owner's side: the comment and the question.
- **The approved commit is a required option, `--match-head <sha>`**, passed to the forge, which
  checks it at the merge itself. Optional, a forgotten one would merge any head, silently. Release is
  the only caller.
- **GitHub: a merge commit is a commit of the pull request with two parents or more**, read from the
  [pull request's commits](https://docs.github.com/en/rest/pulls/pulls#list-commits-on-a-pull-request)
  (in the head and not in the base). The API lists 250 at most, so the list is checked against the
  pull request's own count. When the answer is not certain, nothing is merged.
- **GitLab: no rebase at all.** Release only merges a branch that holds the latest `main`, and there a
  rebase changes nothing. If `main` moves in between, a rebase would replace the approved commit.
  The merge call with `sha` is the same for all branches, so nothing needs to be detected.
- **The real reason comes from the forge's state, read after a refusal**, never from the message
  alone. What the state does not explain is reported as unexplained.
- **`templates/.factory/project.yaml` does not change**: its comment lists the values, which stay the
  same, and its checksum is pinned.

## User story

As the owner of a squad with `release.merge: rebase`, I want release to merge a topic that was updated
from `main`, at the exact commit I approved, so that my release Go is carried out without a second
question.

## Acceptance criteria

`H` is a commit of 40 lowercase hexadecimal characters. Criteria 1 to 7 are about
`squad forge cr-merge -R <repo> <n> --method <method> --match-head <H>`, tested with recorded `gh` and
`glab` answers. "Merge call" is `gh pr merge ...` or GitLab's `PUT .../merge`.

1. **The expected commit is required.**
   Given both forges,
   When `cr-merge` runs without `--match-head`, or with a value that is not an `H` (`e272a22`, `main`,
   capital letters),
   Then it exits 2, calls nothing, and prints `cr-merge: --match-head is required`, or
   `--match-head must be 40 lowercase hexadecimal characters, got '<value>'`, before the usage line.

2. **GitHub: only `H` is merged.**
   Given an answer to `gh api repos/<repo>/pulls/<n>`, always the first call,
   When `cr-merge` runs with any method,
   Then:
   - `head.sha` is `H` and `merged` is false: the merge call is
     `gh pr merge <n> -R <repo> --<method> --delete-branch --match-head-commit <H>`, where
     `<method>` is the one given, except in criterion 3;
   - `head.sha` is not `H` and `merged` is false: no merge call, exit 5, and stderr holds
     `forge: cr-merge: the head of #<n> is <head.sha>, not <H>: nothing merged`;
   - `merged` is true: no merge call. With `head.sha` equal to `H`, exit 0 and stdout is
     `merged <H> already-merged`; otherwise exit 1, and stderr names the two commits;
   - the answer cannot be read, or lacks one of these fields: no merge call, exit 1.

3. **GitHub, `rebase`: a branch that holds a merge commit is merged with a merge commit.**
   Given `--method rebase` and `head.sha` equal to `H`,
   When `gh api --paginate repos/<repo>/pulls/<n>/commits?per_page=100`, called before the merge call,
   answers:
   - at least one commit with two `parents` or more, on any page: the merge call has `--merge`, and
     the last line of stdout is
     `merged <H> merge-instead-of-rebase: the branch holds the merge commit <first 7 characters of the first one>`;
   - no such commit, as many commits as the pull request's `commits` field, and `H` among them: the
     merge call has `--rebase`, and the last line is `merged <H> rebase`;
   - anything else (a failed call, a missing `sha` or `parents`, a count that differs, `H` absent):
     no merge call, exit 1, and stderr holds
     `forge: cr-merge: could not tell whether #<n> holds a merge commit: nothing merged`.

   With `squash` or `merge`, this list is not read, and the last line is `merged <H> squash` or
   `merged <H> merge`. In every case gh's own output comes before that line.

4. **GitHub: a refused merge is explained by the state, not by the message.**
   Given a merge call, with the method `m`, that exits with a code other than 0,
   When `cr-merge` reads `gh api repos/<repo>/pulls/<n>` again,
   Then gh's message stays on stderr and the first case that applies is:
   1. `merged` is true and `head.sha` is `H`: exit 0, with the last line of criterion 3;
   2. `head.sha` is not `H`: exit 5, as in criterion 2;
   3. the repo does not allow `m`: exit 6, and stderr holds
      `forge: cr-merge: a retry cannot fix this: <reason>: nothing merged`. This is so when
      `base.repo.allow_merge_commit`, `allow_squash_merge` or `allow_rebase_merge` (the one of `m`)
      is false, with the reason `the repo does not allow <m> merges`; or when
      `gh api --paginate repos/<repo>/rules/branches/<base.ref>` (`base.ref` URL-encoded) holds a
      `pull_request` rule whose `allowed_merge_methods` lacks `m`, or, for `merge`, a
      `required_linear_history` rule, with the reason `a rule of <base.ref> does not allow <m> merges`;
   4. `m` is `rebase`, `mergeable` is true and `rebaseable` is false: exit 6, with the reason
      `GitHub cannot rebase this branch`;
   5. otherwise, or when one of these reads fails: exit 1, and stderr holds
      `forge: cr-merge: the forge refused the merge and its state does not say why`.

   With `m` = `merge` after criterion 3 and `allow_merge_commit` false, "Base branch was modified" as
   gh's message therefore gives exit 6 and the setting as the reason.

5. **GitLab: one merge call, pinned to `H`, and no rebase.**
   Given any of the three methods,
   When `cr-merge` runs,
   Then its first call is `PUT .../merge_requests/<n>/merge` with the body
   `{"should_remove_source_branch": true, "sha": "<H>"}`, followed by `"squash": true` for `squash`
   only, and `/rebase` is never called.
   When the answer's `state` is `merged`, it exits 0 and prints the `web_url` line, as today, then:
   - `merged <H> squash` for `squash`;
   - for the two others, `merged <H> fast-forward` when `merge_commit_sha` is null or absent;
     otherwise `merged <H> merge` for `merge`, and for `rebase`
     `merged <H> merge-instead-of-rebase: the GitLab project's merge method makes a merge commit`.

6. **GitLab: exit 0 means merged, and a refusal is explained by the state.**
   Given a merge call that fails, or whose answer has a `state` other than `merged`,
   When `cr-merge` reads `GET .../merge_requests/<n>`,
   Then glab's message stays on stderr and the first case that applies is:
   1. `state` is `merged` and `sha` is `H`: exit 0, with the lines of criterion 5;
   2. `sha` is not `H`: exit 5, with the message of criterion 2;
   3. otherwise: exit 1, and stderr holds
      `forge: cr-merge: GitLab did not merge #<n>: <detailed_merge_status>`, then `: <merge_error>`
      when it is not null. When the read fails, exit 1 with the message of criterion 4, case 5.

   Exit 6 is not used on GitLab: its merge call names no method that a project could forbid.

7. **Nothing else changes in the helper.**
   Given the other verbs, and `cr-merge` with a method outside `merge`, `rebase` and `squash`,
   When their existing contract cases run,
   Then they pass unchanged.

8. **Release passes the covered commit and acts on the result.**
   Given release's SOUL rendered on both forges,
   When step 2 is read,
   Then the command is `cr-merge -R <repo> <pr> --method <release.merge> --match-head <H>`, with the
   `H` that step 1 found covered, up to date and green, and it says:
   - exit 0: when the last line of stdout says `merge-instead-of-rebase`, the comment that announces
     the merge on the topic ("Shipped in vX.Y.Z", or "Merged, inactive" for a piece) also says that
     it was merged with a merge commit instead of a rebase, and quotes the reason after the colon.
     The owner is not asked;
   - exit 5 or exit 1: nothing is asked yet. Start step 1 again, from `git fetch`, then step 2, once
     per run. A head that is no longer covered, or a `main` that moved, then goes back to dev by step
     1's own rule;
   - exit 6, or a second exit other than 0 in the same run, or any other code: escalate with
     **Rule:** `none: PR not mergeable`, quoting the `forge: cr-merge:` line as the reason. After exit
     1 the question says that the reason is not known.

9. **"Retry" is never an answer to a refused merge.**
   Given the same step 2,
   When its escalation is read,
   Then it says never to offer "Retry"; that after exit 6 **If `human:go`** names the repo setting to
   change first, then release goes on (`factory:next=factory:ready-to-release`); that the owner is
   asked once per refusal; and that release never changes the setting itself. Step 1's text does not
   change: draft, coverage of the Go, latest `main` and green CI are the conditions of today.

10. **The documents describe the case.**
    Given the files below,
    When they are read,
    Then:
    - `docs/configuration.md`, row `release`: with `rebase`, a branch that was updated from `main` is
      merged with a merge commit, so `main` gets one for those topics; the repo must allow merge
      commits for that; on GitLab, the project's merge method decides whether a merge commit is made,
      and nothing is rebased;
    - `docs/bots/release.md`, step 2 of "What it does" and "Asks you": the same case, that only the
      approved commit is merged, and that a refusal comes to the owner with its reason;
    - `CHANGELOG.md`, under Unreleased, has an entry that links `/issues/110`.

Red phase: today every criterion but 7 is red.

## Out of scope

- Updating branches by a rebase or a force-push.
- A new value or a new default for `release.merge`.
- The rules on when a Go holds.
- Merging a draft PR, or on a red CI.
- Changing the repo's or the project's merge settings, and checking them at install.
- GitHub's merge queue and auto-merge; GitLab's merge trains and auto-merge.
- Naming classic branch protection ("Require linear history") as the reason: reading it needs admin
  rights. Such a refusal gives exit 1, with the forge's message quoted and no "Retry".
- A pull request of more than 250 commits with no merge commit in the 250 listed: `rebase` stops with
  exit 1 and the owner is asked.
- A `main` that moves between step 1 and the merge call: on GitHub it is not checked again, as today.

## Existing checks changed

- `internal/forge/forgetest/testdata/contract/cr-merge.json`, replayed by `TestContract` in
  `internal/forge/github/` and `internal/forge/gitlab/` (all recorded in #59). The unchanged ones are
  the six `usage-*` cases, refused before the new option is looked for. The others gain
  `--match-head` in their arguments, and:
  - GitHub `happy`, its six `happy/call-1-*`, `passes gh through`, `merge`, `rebase`: the pull request
    is read first, the merge call is pinned, and the `merged` line is printed (criteria 2 to 4). The
    `call-1-*` failures now hit that read, so they exit 1; not found, permission denied and the
    others are still failures;
  - GitLab `squash`, its six `squash/call-1-*`, `merge`: the body gains `sha`, the `merged` line is
    printed, and a failure is followed by one read (criteria 5 and 6);
  - GitLab `rebase`, `rebase fails with merge_error`: `/rebase` is no longer called (criterion 5). The
    second case has no object any more and is removed;
  - GitLab `not merged`: it wanted exit 0 for a merge request that is still open; it becomes exit 1
    (criterion 6);
  - the three `config-*` cases of each forge: only their arguments change.
- `internal/cli/contract_test.go`, `TestGitHubPassThroughVerbs` (#59): its `cr-merge` row goes, since
  the verb now makes several calls (criterion 2). The other rows do not change.
- `internal/render/testdata/golden/default/bots/release/SOUL.md` and
  `internal/render/testdata/golden/gitlab/bots/release/SOUL.md`, read by
  `TestRenderMatchesTheGoldenFiles` (#59): rewritten with `-update` for step 2 (criteria 8 and 9). No
  other golden changes: `FLOW.md` stays as it is.

No other check changes. `_usage.json` keeps its `method fast` cases: the method is refused before the
missing option is noticed. `TestEveryVerbIsListed` keeps 34 verbs. `TestRuleReleaseShipsInTheOrderOfTheGo`
still finds the CI check before the merge. `internal/guard/testdata/pinned.sha256` pins no file changed
here.

## Technical impact

- `internal/forge/args.go` (dev): the required `--match-head` and its check.
- `internal/forge/github/` (dev): `cr-merge` leaves the pass-through verbs for a function of its own,
  built on the existing `gh api` readers.
- `internal/forge/gitlab/gitlab.go` (dev): `crMerge` loses the rebase and its wait, and gains `sha`,
  the state check and the read after a refusal.
- `squad/bots/release/SOUL.md` (dev): step 2 only.
- `docs/configuration.md`, `docs/bots/release.md`, `CHANGELOG.md` (dev): criterion 10.
- The contract table, the goldens and the new tests (tests).
- Stored data: none. New dependencies: none; `gh pr merge` has `--match-head-commit`.
- Exit codes 5 and 6 are new and used by `cr-merge` only. gh documents 0, 1, 2 and 4.
- Squads already installed: "update" brings the new binary, then renders the SOULs. Between the two,
  an old release instruction calls `cr-merge` without `--match-head`: exit 2, nothing is merged.
- Estimated size outside the tests lane: about 270 lines added, 50 removed.

## Risks

- **self-change**: applies, `squad/` changes. A human reads the diff.
- **release**: applies as usual, and this topic changes how a release merges. The commit is checked by
  the forge itself, and every doubt ends with nothing merged.
- **guard-violation**: the contract table and the goldens are in the tests lane, so tests changes
  them, never dev.
- A project that chose `rebase` for a linear history gets merge commits on `main` for the updated
  topics. The brief accepts this; the manual merges already do it.
- On GitLab, a project whose branch is up to date gets the same history as with today's rebase. A
  project with "automatic rebase before merge" on could still rebase at the merge, only if `main`
  moved after step 1. Not verified, and the squad cannot prevent it from the merge call.
- `allow_merge_commit` is visible only to an account that can write to the repo. The squad's account
  can, since it merges; when the field is absent, the refusal is reported as unexplained.
- This topic's own release still runs with the installed version. If its branch is updated from `main`
  first, the owner merges it by hand one last time.
- No other rule applies: **open-questions** (none), **user-data** (no stored format), **new-dependency**
  (none), **security** (no new permission or secret), **large-diff** (about 320 lines),
  **untrusted-instructions** (the issue is the owner's and gives agents no order).

## Open questions

None.
