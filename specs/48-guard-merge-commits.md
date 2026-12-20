# Spec #48: the guard checks merge commits

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/48. Human decision: **Go**, given by
Yoan in Orca and [relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/48#issuecomment-7884977429).
His answers bind this spec:

- **A merge commit without `Factory-Role` on a squad branch is held to the dev lane**, like any
  roleless commit. There is no separate rule for roleless merges.
- **If git is too old for `--remerge-diff` (< 2.36), the guard fails** (fail closed). There is no
  fallback to a first-parent diff.

How the guard works today (checked on `main` at `6012201`, v0.11.0):

- `templates/.github/workflows/factory-guard.yml` is identical to the root
  `.github/workflows/factory-guard.yml`. The step's `run:` script picks commits with
  `git rev-list --reverse "$BASE..$HEAD" ${tip:+--not "$tip"}` (L54), where `tip` is
  `origin/$BASE_REF` (L51). Commits already on the base branch are skipped; merge commits made on
  the PR branch are listed like any other commit.
- The role comes from the final trailer block (L55). `spec|tests|dev` sets the lane; anything else
  (no role or an unknown one) is skipped off squad branches and held to the dev lane on `factory/*`
  (L56-62).
- The files of a commit come from `git diff-tree --no-commit-id --name-only -r "$sha"` (**L64**).
  For a merge commit this prints nothing, so every merge passes, whatever its author changed.
- A violation prints `::error::Commit <sha7> (<who>) "<subject>" leaves its lane:` then one
  `  - <file>` line per file, and the script exits 1 (L78-82). A clean commit prints
  `✅ <sha7> (<who>) "<subject>"` (L84).
- `tests/test.sh` L214-269 extracts the step's `run:` script with yq and runs it in a throwaway
  repo. L262-268 cover a clean merge of the base branch into a squad branch ("ignores base-branch
  commits merged into a squad branch", a roleless merge made by `git merge --no-edit`) and a later
  dev commit to tests. No case has a merge commit with changes of its own.

What `git show --remerge-diff --format= --name-only <merge>` prints (git 2.43.0, this server;
tried in a throwaway repo):

| Merge | Output |
|---|---|
| Clean merge of main, main changed `squad/` | nothing, exit 0 |
| Conflict in `tests/t.sh`, resolved by hand | `tests/t.sh` |
| Clean merge plus an extra new file `tests/other.sh` (evil merge) | `tests/other.sh` |
| Clean merge plus a deleted `src/a.js` | `src/a.js` |
| Modify/delete conflict on `src/a.js`, resolved by deleting | `src/a.js` |
| Clean merge plus `git mv tests/big.sh src/big.sh` | `src/big.sh` only; **with `--no-renames`**: `src/big.sh` and `tests/big.sh` |
| Octopus merge (3 parents), with or without extra changes | `diff: warning: Skipping remerge-diff for octopus merges.` **on stdout**, exit 0 |
| Unknown option (what git < 2.36 does with `--remerge-diff`) | exit 128 |

Two consequences for the design: rename detection must be off (`--no-renames`), or a merge can move
a test into the code folder and only the new path is checked; and an octopus merge cannot be checked
this way at all (the warning would even be read as a file name).

Run with `--no-renames` on the 9 merge commits on `origin/factory/*` today: 8 have no
out-of-lane file (`90d2f51`, `d558cef` dev → `CHANGELOG.md`; `e77a6c2`, `a663d89` tests →
`tests/…`; `b3f249e`, `9f95b88`, `c165973`, `bf93d14` → nothing), and `a3e3f17` (no role,
`factory/40-automation-interval`) lists `tests/test.sh`, which the dev lane refuses. All 9 have two
parents.

`git version` prints `git version 2.43.0` here; on macOS it prints e.g.
`git version 2.39.3 (Apple Git-146)`. The version is the third space-separated field; its first two
dot-separated numbers are the major and minor.

## User story

As the owner of a repo that uses the squad, I want the guard to check what a merge commit's author
changed on top of git's own merge, against the author's lane, so that no role can leave its lane
through a conflict resolution or an extra change in a merge, while a plain catch-up merge of the base
branch keeps passing.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, in the "factory-guard" section, by running the
`run:` script extracted from `templates/.github/workflows/factory-guard.yml` (as today) in a
throwaway repo with the existing lanes (`specs: docs/specs/`, `tests: tests/`,
`protected: [.github/, .factory/]`). "Fails" means the script exits 1; "passes" means it exits 0.
A merge commit is a commit with two or more parents (`git rev-list --parents -n1`).

1. **Files of a two-parent merge.** Given a checked commit (it has a role, or it is on a squad
   branch) with exactly two parents, when the guard lists its files, then it uses
   `git show --remerge-diff --no-renames --format= --name-only <sha>`, so the files checked against
   the lane are exactly those where the commit differs from git's own automatic merge of its two
   parents (conflict resolutions and extra changes), never the files the merge brings in from either
   side. The workflow file contains `--remerge-diff` and `--no-renames` on that line.

2. **A clean merge of main passes, even when main changed files outside the lane.** Given a squad
   branch (`REF=factory/1-a`) with a dev commit to `src/`, and a base branch that moved on with a
   commit to `tests/` and one to `.github/`, when the branch merges it with a `Factory-Role: dev`
   merge commit and no conflict (with `BASE_REF=main` and `origin/main` set to the moved base
   branch, as in the existing catch-up check, so the base-branch commits themselves are skipped), then the guard passes and prints a `✅ <sha7> (dev) "<subject>"` line for the
   merge.

3. **An in-lane conflict resolution passes.** Given a squad branch where a `Factory-Role: tests`
   commit and a base-branch commit both change the same lines of `tests/a.test.js`, when a merge
   commit with `Factory-Role: tests` resolves the conflict, then the guard passes. Same for a
   `Factory-Role: dev` merge resolving a conflict in `src/a.js`.

4. **An out-of-lane conflict resolution fails, with the usual error.** Given a conflict in
   `tests/a.test.js` resolved by a merge commit with `Factory-Role: dev`, when the guard runs, then it
   fails and prints `::error::Commit <sha7> (dev) "<subject>" leaves its lane:` followed by the line
   `  - tests/a.test.js`, the same format as for an ordinary commit. No other file of the merge is
   listed.

5. **An extra out-of-lane change in an otherwise clean merge fails.** Given a merge of the base
   branch with no conflict, committed with `Factory-Role: dev`, to which the author added a new file
   `tests/extra.test.js` (merge with `--no-commit`, add the file, commit), when the guard runs, then it
   fails with the criterion 4 error listing `  - tests/extra.test.js` and nothing else. Same with a
   change to `docs/specs/1-a.md` (dev lane), and with a `Factory-Role: tests` merge adding `src/x.js`
   (tests lane).

6. **A move out of a refused folder is caught.** Given a clean merge, committed with
   `Factory-Role: dev`, in which the author ran `git mv tests/a.test.js src/a.test.js`, when the guard
   runs, then it fails and the error lists `  - tests/a.test.js` (the old path; renames are not
   folded).

7. **A protected path in a merge resolution is caught.** Given a conflict in
   `.github/workflows/ci.yml` (protected), resolved by a merge commit with `Factory-Role: dev`, when
   the guard runs, then it fails with the criterion 4 error listing `  - .github/workflows/ci.yml`.
   Same with a protected file added as an extra change in a clean merge.

8. **A roleless merge on a squad branch is held to the dev lane.** Given `REF=factory/1-a` and a
   merge commit with no `Factory-Role` trailer (the message `git merge --no-edit` writes) that
   resolves a conflict in `tests/a.test.js`, when the guard runs, then it fails and prints
   `::error::Commit <sha7> (no role) "<subject>" leaves its lane:` with `  - tests/a.test.js`. The
   same roleless merge resolving a conflict in `src/a.js` passes. On a branch that is not a squad
   branch (`REF=fix/typo`), the roleless merge touching `tests/` is not checked and passes, as for
   any roleless commit today. The existing check "ignores base-branch commits merged into a squad
   branch" keeps passing unchanged.

9. **An octopus merge fails closed.** Given a checked commit (it has a role, or it is roleless on a
   squad branch) with three or more parents, when the guard runs, then it fails, whatever the merge
   changed, and prints
   `::error::Commit <sha7> (<who>) "<subject>" is an octopus merge (<n> parents): the guard cannot check it, merge one branch at a time`
   with `<n>` the number of parents. The `diff: warning:` line from git is never read as a file
   name. A roleless octopus merge on a branch that is not a squad branch is not checked and passes.

10. **git older than 2.36 fails closed.** Given a `git` whose `git version` prints a version below
    2.36 (the test puts first in `PATH` a stub `git` that answers `git version` with
    `git version 2.35.1` and passes every other call to the real git), when the guard meets a checked
    two-parent merge commit, then it fails and prints
    `::error::Commit <sha7> (<who>) "<subject>" is a merge commit and git 2.35.1 is too old to check it: git 2.36 or later is needed`
    and never falls back to another diff. The same happens when the version cannot be read (stub
    answering `git version unknown`, message with `unknown`). With the same stub, a PR whose checked
    commits are all non-merge commits gives the same result as with the real git (the version is
    only checked when a merge must be checked). With a stub answering
    `git version 2.39.3 (Apple Git-146)` or `git version 2.36.0`, the merge is checked normally.

11. **The status covers every commit.** Given a PR with an out-of-lane merge followed by an in-lane
    ordinary commit (or an octopus merge, or an old-git failure, followed by other commits), when the
    guard runs, then it still prints a line for every later commit and exits 1 at the end, as it does
    today for ordinary violations.

12. **Ordinary commits are unchanged.** For commits with one parent (or none), files still come from
    `git diff-tree --no-commit-id --name-only -r "$sha"`. Every existing "factory-guard" check in
    `tests/test.sh` (L228-268 on `main` at `6012201`) and in `tests/trailer_placement.sh` passes
    unchanged, without editing those checks. The unparsed-trailer hint (`Factory-Role line found but
    not parsed as a trailer`) applies to merge commits exactly as to other commits.

13. **The header and the docs say it.** The comment block at the top of
    `templates/.github/workflows/factory-guard.yml` says that a merge commit is checked on what its
    author changed on top of git's automatic merge, that an octopus merge fails, and that git 2.36 or
    later is needed. `docs/configuration.md` ("The guard") says the same in one or two sentences,
    including that a bot or a human merging the base branch into a squad branch must put the right
    `Factory-Role` on the merge commit when it resolves a conflict outside the code. `CHANGELOG.md`
    has an entry under `## [Unreleased]` linking
    [#48](https://github.com/yoanbernabeu/agentic-squad/issues/48) that tells owners to copy the
    template into their repo's `.github/workflows/`.

## Out of scope

- The lanes themselves (`spec`, `tests`, `dev`, protected paths) and how they are read from
  `.factory/project.yaml`.
- The rebase or merge policy of the squad, and how bots resolve conflicts (whether they do it on their
  own is a separate topic).
- Rewriting the history of open branches, or re-running the guard on merged PRs.
- A separate rule for roleless merges (settled by Yoan: dev lane).
- A fallback for git < 2.36 (settled by Yoan: fail).
- Any change to how ordinary (non-merge) commits are checked, to how commits are picked
  (`BASE..HEAD`, excluding the base branch tip), or to the error format.
- The root `.github/workflows/factory-guard.yml`: protected, copied by the owner (see below).

## Technical impact

- `templates/.github/workflows/factory-guard.yml`: in the per-commit loop, count the parents; for a
  two-parent merge, check the git version once (only when the first checked merge is met) and list
  the files with `git show --remerge-diff --no-renames --format= --name-only`; for three or more
  parents, fail with the octopus error; otherwise keep `git diff-tree` (L64). Header comment updated.
- `tests/test.sh`: new checks in the "factory-guard" section for criteria 1-13 (the stub `git` of
  criterion 10 lives under `$TMP`).
- `docs/configuration.md` ("The guard") and `CHANGELOG.md` (`[Unreleased]`).
- The root `.github/workflows/factory-guard.yml` is a protected path: the squad does **not** change
  it. After merge, the owner copies the template over it, as for #21 / PR #29.
- No change to any stored data format. No new dependency: `--remerge-diff` ships with git ≥ 2.36,
  and the `ubuntu-latest` runner has a newer git.

## Risks

- **self-change**: the PR changes `templates/`, which every squad copies into its repo; a human
  reads the diff.
- **guard-violation**: once the template is copied into `.github/`, a squad branch carrying a merge
  that resolves a conflict outside its author's lane (or a roleless merge touching tests, specs or a
  protected path) turns the guard red, which escalates to a human. This is intended. The only such
  merge found today is `a3e3f17` (roleless, `tests/test.sh`) on `factory/40-automation-interval`;
  that branch's PR #42 is already merged (squashed into `main` as `1a84b8f`), so it will not go red
  unless the guard is re-run on it.
- Bots that merge the base branch into a squad branch (the tests and dev bots today) must put their
  `Factory-Role` on the merge commit, or a conflict they resolve in `tests/` is refused as roleless.
  Their prompts are not changed by this spec (out of scope); the docs line of criterion 13 says it.
- The repo's own guard stays blind to merges until the owner copies the template.

## Open questions

None.
