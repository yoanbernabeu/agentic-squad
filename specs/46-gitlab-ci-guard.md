# Spec #46: factory-guard as GitLab CI, and a test that both guards agree

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/46. Human decision: **Go**, given by
Yoan in Orca, [relayed by po](https://github.com/yoanbernabeu/agentic-squad/issues/46#issuecomment-7891016612)
and applied by the gatekeeper. His answers bind this spec:

- **Split in two, guard first.** This topic covers only the GitLab CI version of `factory-guard`
  (a file a project includes from its `.gitlab-ci.yml`, same rules as the GitHub workflow) and a
  test proving both guards agree on the same commits, with no change to the GitHub guard. The
  install, `glab` sign-in, tokens, issue templates and docs are a second topic, opened by the
  owner after this one.
- The token answer (a personal access token of a bot account that is a Developer member) and the
  end-to-end test on a real GitLab project (done by Yoan at his Go before merge) concern the second
  topic and the merge, not this spec.

Since v0.18.0 (#45, [spec](45-gitlab-backend.md)) the forge helper talks to GitLab, but a squad on
GitLab would run with no guard. #45 lists "the GitLab CI guard" as this topic's work.

How the guard works today (checked on `main` at `12f1f7e`, v0.18.0):

- `templates/.github/workflows/factory-guard.yml` runs on `pull_request` only, checks out with
  `fetch-depth: 0` and runs one bash script, the `run:` of `.jobs.guard.steps[1]`, with four
  environment variables: `BASE` (`github.event.pull_request.base.sha`, the base branch tip),
  `HEAD` (the PR head), `REF` (`github.head_ref`, the PR branch name) and `BASE_REF`
  (`github.base_ref`, the base branch name). No `shell:` is set, so Actions runs it as
  `bash -e {0}` (errexit, no pipefail).
- The script reads the lanes from `$BASE:.factory/project.yaml` (defaults `specs/`, `tests/`,
  `[.github/, .factory/]` when the base has no profile) with `yq`, writing the profile to
  `/tmp/project.yaml`; checks every commit of `rev-list --reverse "$BASE..$HEAD"`, minus commits
  reachable from `origin/$BASE_REF`; reads the role from the final trailer block; holds roleless
  and unknown-role commits to the dev lane on `factory/*` branches and skips them elsewhere; checks
  two-parent merges with `git show --remerge-diff --no-renames` (git ≥ 2.36, else fails); fails
  octopus merges; names a misplaced `Factory-Role` line; prints `Lanes: …`, `Squad branch: …`,
  `::error::…`, `::warning::…`, `✅ …` and `  - <file>` lines; exits 0 or 1.
- The template is **byte-identical** to the repo's own `.github/workflows/factory-guard.yml`
  (sha256 `acc3a9a0a496a0e6a4e90ae00307f52ee28b3f7301e5af8f8060714f6195a8be` for both), and
  `tests/trailer_placement.sh:109` (#21 AC11) checks it with `cmp`. The root copy is a protected
  path the squad never changes. **So the GitHub template's bytes cannot change in this topic
  without turning that check red until the owner copies it**: this spec keeps the GitHub file
  byte-for-byte unchanged and makes its `run:` script the single source of the guard.
- Tests extract the script with `yq '.jobs.guard.steps[1].run'` and run it with plain `bash` in
  throwaway repos, after replacing `/tmp/project.yaml` with a private path (`tests/test.sh:242-244`,
  `tests/trailer_placement.sh:95-97,139-144`, `tests/guard_merge.sh:16-17`).
- Templates reach a project by hand: the owner copies `templates/.github/` into the repo
  (`docs/manual-setup.md` step 2.2; `squad/update.sh:53` lists changed `templates/.github/` files
  under "Your repo: copy these by hand"). `squad/render.py` and `squad/apply.sh` never copy
  `templates/` (render reads only `templates/.factory/policy.yaml`).

What GitLab gives a merge request pipeline (GitLab Free, `CI_PIPELINE_SOURCE` =
`merge_request_event`): `CI_MERGE_REQUEST_TARGET_BRANCH_NAME`, `CI_MERGE_REQUEST_SOURCE_BRANCH_NAME`,
`CI_COMMIT_SHA` (the source branch head), `CI_MERGE_REQUEST_DIFF_BASE_SHA` (the merge-base, not
the target tip), and `CI_MERGE_REQUEST_SOURCE_BRANCH_SHA` (set only in merged results pipelines,
a Premium feature). The runner clones shallow by default (`GIT_DEPTH`, 20 on new projects; `0`
disables it) and fetches the MR's own ref, not the target branch. Its `origin` remote is the
project, reachable with the job token. With a bash image, the runner runs all `script:` items in
one bash process started with `set -eo pipefail`; with an image without bash it uses `sh`.

Alpine 3.25 ships `git` 2.56.1 and `yq-go` 4.54.1 (mikefarah yq v4, binary `yq`); the official
`bash:5.3-alpine3.25` image has bash at `/usr/local/bin/bash` and runs as root, so `apk add` works.

## User story

As the owner of a GitLab project (gitlab.com or self-hosted, GitLab Free) that runs the squad, I
want to include one file from my `.gitlab-ci.yml` that runs the very same `factory-guard` checks
as the GitHub workflow on every merge request, so that each bot stays in its lane on GitLab
exactly as on GitHub, and a GitHub squad sees no change at all.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, in a new section file `tests/gitlab_guard.sh`
(heading `factory-guard on GitLab CI (#46)`, check names starting `#46 AC<n> — `), with no network,
no GitLab and no runner. Words used below:

- **The GitLab file**: `templates/.gitlab/factory-guard.gitlab-ci.yml`.
- **The GitHub script**: `yq '.jobs.guard.steps[1].run' templates/.github/workflows/factory-guard.yml`.
- **The job script**: the text the test builds as a GitLab runner would: the line
  `set -eo pipefail`, then each item of `.["factory-guard"].script` of the GitLab file in order,
  each read with `yq` and followed by a newline. **Running the job** means running the job script
  with `bash`, in the job clone (below), with only these variables set from the case:
  `CI_PIPELINE_SOURCE=merge_request_event`, `CI_MERGE_REQUEST_TARGET_BRANCH_NAME`,
  `CI_MERGE_REQUEST_SOURCE_BRANCH_NAME`, `CI_COMMIT_SHA`, and `CI_MERGE_REQUEST_SOURCE_BRANCH_SHA`
  only where a criterion says so.
- **The job clone**: `git clone -q --no-local <throwaway repo> <dir>` (its `origin` is a local
  path), then `git checkout -q --detach <head>`, then `git update-ref -d refs/remotes/origin/<target>`,
  so the target branch is present only if the job fetches it, as on a runner.
- **Running the GitHub guard** means running the GitHub script with `bash -e` (as Actions does) in
  the throwaway repo, with `BASE` = the target branch tip, `HEAD`, `REF` = the source branch name,
  `BASE_REF` = the target branch name, and `refs/remotes/origin/<target>` set to the target tip.
- In both scripts, before running, the test replaces `/tmp/project.yaml` with the same private
  path under `$TMP` (as the existing guard tests do), and nothing else.
- **The verdict** of a run is its exit code and its whole output (stdout and stderr together).
  **Both guards agree** when the two verdicts are byte-identical.

**The GitLab file**

1. **One job, nothing else.** Given the GitLab file, when it is parsed with `yq`, then it is valid
   YAML whose only top-level key is `factory-guard` (no `include`, `stages`, `workflow`,
   `default`, `variables` or other global key, so including it never changes the project's other
   jobs or pipelines).

2. **Merge request pipelines only.** Given the job, then `.["factory-guard"].rules` is exactly one
   item, `{if: '$CI_PIPELINE_SOURCE == "merge_request_event"'}`, with no `when`, `changes` or
   `exists` key; the job has no `only`, `except`, `when`, `allow_failure` or `trigger` key. (So the
   job exists in merge request pipelines and in no branch, tag, schedule, web or API pipeline, and
   its failure fails the pipeline, as the GitHub workflow runs on `pull_request` only.)

3. **Job image, stage and history.** Given the job, then `image` is `bash:5.3-alpine3.25`, `stage`
   is `test`, `variables` is exactly `{GIT_DEPTH: "0", GIT_STRATEGY: clone}` (`GIT_DEPTH` the
   string `"0"`), and `before_script` is exactly one item, `apk add --no-cache git yq-go`.

4. **The guard script is shared, byte for byte.** Given the GitLab file and the GitHub workflow,
   when the test reads `.["factory-guard"].script` and the GitHub script, then `script` has exactly
   two items, and item 1 (the second), read with `yq`, is byte-identical to the GitHub script. Any
   later change to one copy without the other fails this check.

5. **The adapter (item 0) and what it sets.** Given item 0 of `script`, then it contains the line
   `set +o pipefail` (the guard then runs with errexit and no pipefail, as `bash -e` on GitHub) and
   never writes `/tmp/project.yaml`. When the job runs a passing case, it prints nothing before the
   guard's own `Lanes:` line, and the guard sees `BASE` = the commit of
   `refs/remotes/origin/<CI_MERGE_REQUEST_TARGET_BRANCH_NAME>` after fetching it,
   `HEAD` = `CI_MERGE_REQUEST_SOURCE_BRANCH_SHA` when set and non-empty, else `CI_COMMIT_SHA`,
   `REF` = `CI_MERGE_REQUEST_SOURCE_BRANCH_NAME`, `BASE_REF` = `CI_MERGE_REQUEST_TARGET_BRANCH_NAME`.
   The test proves the mapping by behaviour: with a job clone where the target branch was deleted
   locally (as defined above), a passing in-lane case passes and `refs/remotes/origin/<target>` exists
   afterwards; with `CI_MERGE_REQUEST_SOURCE_BRANCH_SHA` set to an out-of-lane commit and
   `CI_COMMIT_SHA` to an in-lane one, the job fails and lists the out-of-lane file.

6. **The header comment.** Given the comment lines at the top of the GitLab file (before the first
   non-comment line), then they say, each checked by a fixed phrase: that this is `factory-guard`
   for GitLab CI with the same rules as `templates/.github/workflows/factory-guard.yml`; where to
   copy it (`.gitlab/factory-guard.gitlab-ci.yml`) and the exact include to add to
   `.gitlab-ci.yml`, as the two lines `include:` and `  - local: .gitlab/factory-guard.gitlab-ci.yml`
   (each prefixed by `# `); that it runs in merge request pipelines only and works on GitLab Free;
   that the `test` stage must exist (it does unless the project redefines `stages:`); and that the
   default protected paths are `.github/` and `.factory/`, so a GitLab project should add `.gitlab/`
   and `.gitlab-ci.yml` to `paths.protected` in `.factory/project.yaml`. The comment also says that
   the second `script` item must stay identical to the GitHub workflow's script (criterion 4).

**The adapter fails closed (GitLab only, the GitHub guard has no equivalent input)**

In every case below the job exits 1, prints exactly the one line given (and, for git commands, no
other output: the adapter runs git quietly), and prints no `Lanes:` line, so the guard never runs.

7. **Not a merge request pipeline.** Given the job run with `CI_MERGE_REQUEST_TARGET_BRANCH_NAME`
   unset (or empty), then it prints
   `::error::factory-guard runs only in merge request pipelines: CI_MERGE_REQUEST_TARGET_BRANCH_NAME is not set`.
   The same with `CI_MERGE_REQUEST_SOURCE_BRANCH_NAME`, then with `CI_COMMIT_SHA` (each alone
   missing), the message naming that variable. Variables are checked in that order.

8. **Shallow history.** Given a job clone made with `git clone -q --depth 1 file://<repo>` (then the
   same checkout), when the job runs, then it prints
   `::error::The clone is shallow: factory-guard needs the full history (GIT_DEPTH: "0")`.
   It never runs `git fetch --unshallow`.

9. **Missing target branch.** Given `CI_MERGE_REQUEST_TARGET_BRANCH_NAME=gone`, a branch that
   does not exist on `origin`, when the job runs, then it prints
   `::error::Cannot fetch the target branch 'gone' from origin: factory-guard cannot read the lanes`.

10. **Missing head commit.** Given `CI_COMMIT_SHA` set to 40 hex digits that are no commit of the
    clone, when the job runs, then it prints
    `::error::The merge request head <value> is not a commit of the clone` with `<value>` the
    value used for `HEAD` (criterion 5).

**Both guards agree (the cases the GitHub guard handles)**

11. **Agreement on every case.** For every case of the table below, built in a throwaway repo with
    the profile `paths: {specs: docs/specs/, tests: tests/, protected: [.github/, .factory/]}` on the
    target branch `main` (unless the case says otherwise), when the test runs the GitHub guard and
    runs the job on the same commits, then both guards agree, and the exit code is the one in the
    table. Each row is one check named `#46 AC11 — <case>`.

    | Case | Source branch (`REF`) | Commits on the source branch | Exit |
    |---|---|---|---|
    | each role in its lane | `factory/1-a` | `spec` → `docs/specs/1-a.md`, `tests` → `tests/a.test.js`, `dev` → `src/a.js` | 0 |
    | each role in its lane, own branch | `fix/typo` | the same three | 0 |
    | dev touching tests | `factory/1-a` | `dev` → `tests/a.test.js` | 1 |
    | dev touching specs (custom folder) | `factory/1-a` | `dev` → `docs/specs/1-a.md` | 1 |
    | dev touching a protected path | `factory/1-a` | `dev` → `.github/workflows/ci.yml` | 1 |
    | tests touching code | `factory/1-a` | `tests` → `src/a.js` | 1 |
    | spec outside its folder | `factory/1-a` | `spec` → `specs/1-a.md` | 1 |
    | roleless code, squad branch | `factory/1-a` | no trailer → `src/b.js` | 0 |
    | roleless tests, own branch | `fix/typo` | no trailer → `tests/a.test.js` | 0 |
    | roleless tests, squad branch | `factory/1-a` | no trailer → `tests/a.test.js` | 1 |
    | roleless spec, squad branch | `factory/1-a` | no trailer → `docs/specs/1-a.md` | 1 |
    | roleless protected, squad branch | `factory/1-a` | no trailer → `.github/workflows/ci.yml` | 1 |
    | unknown role, squad branch | `factory/1-a` | `Factory-Role: qa` → `tests/a.test.js` | 1 |
    | unknown role, own branch | `fix/typo` | `Factory-Role: qa` → `tests/a.test.js` | 0 |
    | misplaced trailer, out of lane | `factory/1-a` | `Factory-Role: tests` in its own paragraph before `Co-Authored-By:` → `tests/a.test.js` | 1 |
    | misplaced trailer, in the dev lane | `factory/1-a` | the same message shape → `src/a.js` | 0 |
    | misplaced trailer, own branch | `fix/typo` | the same message shape → `tests/a.test.js` | 0 |
    | lower-case trailer | `factory/1-a` | `factory-role: tests` in the final block → `tests/a.test.js` | 0 |
    | stray line and real trailer | `factory/1-a` | `Factory-Role: dev` paragraph, then final block `Factory-Role: tests` → `tests/a.test.js` | 0 |
    | no profile on the target | `factory/1-a` | target tip has no `.factory/`; `dev` → `src/x.js` | 0 |
    | no profile, default lanes | `factory/1-a` | target tip has no `.factory/`; `dev` → `tests/x.test.js` | 1 |
    | catch-up merge of the target | `factory/1-a` | target moved on with a roleless commit to `tests/yours.test.js`; source has `dev` → `src/a.js`, then a roleless `git merge --no-edit` of the target | 0 |
    | dev touching tests after catching up | `factory/1-a` | the previous case, then `dev` → `tests/a.test.js` | 1 |
    | clean merge with a role | `factory/1-a` | target moved on (`tests/`, `.github/`); `dev` merge commit, no conflict | 0 |
    | in-lane conflict resolution | `factory/1-a` | conflict in `tests/a.test.js` resolved by a `tests` merge commit | 0 |
    | out-of-lane conflict resolution | `factory/1-a` | the same conflict resolved by a `dev` merge commit | 1 |
    | extra file in a clean merge | `factory/1-a` | `dev` merge commit adding `tests/extra.test.js` | 1 |
    | move out of a refused folder | `factory/1-a` | `dev` merge commit with `git mv tests/a.test.js src/a.test.js` | 1 |
    | protected path in a merge | `factory/1-a` | conflict in `.github/workflows/ci.yml` resolved by a `dev` merge commit | 1 |
    | roleless merge, tests conflict | `factory/1-a` | roleless merge resolving a conflict in `tests/a.test.js` | 1 |
    | roleless merge, code conflict | `factory/1-a` | roleless merge resolving a conflict in `src/a.js` | 0 |
    | roleless merge, own branch | `fix/typo` | roleless merge resolving a conflict in `tests/a.test.js` | 0 |
    | octopus merge with a role | `factory/1-a` | `dev` merge commit with three parents | 1 |
    | roleless octopus, own branch | `fix/typo` | roleless merge commit with three parents | 0 |
    | several commits, one bad | `factory/1-a` | `dev` → `tests/a.test.js`, then `dev` → `src/a.js` | 1 |

    In the "catch-up" and merge rows, the target branch is the moved branch (its tip is `BASE` on
    GitHub, and the branch the job fetches), so commits already on it are skipped by both guards.

12. **Agreement with an old git.** Given a stub `git` first in `PATH` that answers `git version`
    with `git version 2.35.1` and passes every other call to the real git (as in
    `tests/guard_merge.sh`), when both guards run the "clean merge with a role" case, then they
    agree and exit 1 with the line
    `::error::Commit <sha7> (dev) "<subject>" is a merge commit and git 2.35.1 is too old to check it: git 2.36 or later is needed`.
    With the same stub, the "each role in its lane" case gives the same verdict on both guards as
    with the real git (exit 0). With a stub answering `git version 2.36.0`, the "clean merge with a
    role" case passes on both.

13. **Agreement with GitLab's own paths protected.** Given a target-branch profile with
    `protected: [.github/, .factory/, .gitlab/, .gitlab-ci.yml]`, when a `dev` commit on
    `factory/1-a` changes `.gitlab-ci.yml`, and in another case `.gitlab/factory-guard.gitlab-ci.yml`,
    then both guards agree and exit 1, listing that file. With the default profile (the first
    table's), the same `dev` commit to `.gitlab-ci.yml` passes on both (exit 0): the rules are the
    same, so GitLab's CI paths are protected only when the profile lists them (criterion 6).

14. **The same output, line for line.** For every case of criteria 11-13, the check compares the
    whole outputs with `cmp`, not only the exit codes: the `Lanes:` and `Squad branch:` lines, every
    `✅`, `::error::` and `::warning::` line (the GitHub annotation syntax is printed as is on
    GitLab) and every `  - <file>` line are the same.

**GitHub unchanged**

15. **The GitHub workflow keeps its bytes.** Given `templates/.github/workflows/factory-guard.yml`,
    then its sha256 is `acc3a9a0a496a0e6a4e90ae00307f52ee28b3f7301e5af8f8060714f6195a8be` (a
    constant in `tests/gitlab_guard.sh`), and the existing check
    `AC11 — the two guard copies are byte-identical` (`tests/trailer_placement.sh`) keeps passing.

16. **Existing guard checks unchanged.** Every check of the "factory-guard" section of
    `tests/test.sh`, of `tests/trailer_placement.sh` and of `tests/guard_merge.sh` passes, and none
    of those three files changes, except `tests/test.sh` outside the "factory-guard" section (the
    lines between `echo "factory-guard"` and `cd "$KIT"` stay as they are), for criterion 17.
    The frozen GitHub render checks (`tests/fixtures/45-github-render.*`, #45 criterion 23) keep
    passing: `squad/` and `templates/.factory/` are not changed.

17. **The suite runs the new section.** Given `tests/test.sh`, then `T_SECTIONS` lists
    `gitlab_guard` after `gitlab_backend`, and `T_GROUPS` has a group that runs it; a run with the
    default `TEST_JOBS` and one with `TEST_JOBS=1` both print the `factory-guard on GitLab CI (#46)`
    heading and its checks. `tests/gitlab_guard.sh` builds its repos under `$TMP` only and never
    reads the kit's git history (#37); the checks `#37 AC4 — scan of tests/ finds no past-state
    read` and `#37 AC6` keep passing (name the target branch through a variable, as
    `tests/guard_merge.sh` does with `GM_BR`, so no line reads `origin/main` or `rev-parse … main`
    literally); `bash -n tests/gitlab_guard.sh` passes (the "Shell scripts" loop).

18. **Changelog.** `CHANGELOG.md` has, under `## [Unreleased]` (or a released version, as the
    other changelog checks read it), an entry under `### Added` that names `factory-guard`,
    `GitLab CI`, the file `templates/.gitlab/factory-guard.gitlab-ci.yml`, and links
    [#46](https://github.com/yoanbernabeu/agentic-squad/issues/46).

## Out of scope

All of these go to the second topic (install and docs) or stay where they are:

- Choosing the forge and the instance URL at install (`install/bootstrap.sh`, the install skill).
- Installing or pinning `glab`, signing it in, tokens and their scopes (the PAT of a Developer bot
  member, Yoan's answer, applies there).
- GitLab issue templates (`.gitlab/issue_templates/`).
- `README.md`, `docs/` (install, manual setup, configuration's "The guard" section, quick start),
  the install skill: the GitLab file's header comment (criterion 6) is the only user-facing text
  this topic adds, besides the changelog.
- The `templates/.factory/project.yaml` comment and default `paths.protected`, `FLOW.md` and
  `policy.yaml` wording.
- `squad/update.sh`: its report lists changed `templates/.github/` files under "Your repo"; it does
  not list `templates/.gitlab/` (they fall in no section). Telling a GitLab owner to copy the new
  file on update is the second topic's.
- The squad board on GitLab (#47); replacing Python or yq (#59); a GitLab version of
  `close-external-prs`.
- Merge requests from forks (their pipeline runs the fork's CI configuration, which the fork's
  author controls), merged results pipelines and merge trains (Premium) beyond the `HEAD` choice of
  criterion 5, and GitLab "required" checks or the "Pipelines must succeed" setting.
- Any change to the guard's rules, messages or to the GitHub workflow, the root `.github/` or
  `.factory/` (protected).

## Technical impact

- **New** `templates/.gitlab/factory-guard.gitlab-ci.yml`: a header comment (criterion 6) and one
  job, `factory-guard`:
  - `image: bash:5.3-alpine3.25` (bash present at start, so the runner uses bash, needed by
    `[[ =~ ]]`, `BASH_REMATCH` and `<<<` in the guard; an `alpine` image would run it with `sh`);
  - `stage: test` (not `.pre`: a pipeline with only `.pre` jobs does not run, which would silently
    skip the guard when the project's other jobs run in branch pipelines only);
  - `rules`, `variables: {GIT_DEPTH: "0", GIT_STRATEGY: clone}` (full history for `rev-list` and
    `--remerge-diff`; `clone` so a cached shallow working copy is never reused);
  - `before_script: apk add --no-cache git yq-go` (git 2.56.1 ≥ 2.36; `yq-go` is mikefarah yq v4,
    which the guard's expressions need, as on `ubuntu-latest`);
  - `script`: item 0, the adapter (about ten lines: `set +o pipefail`, the checks of criteria 7-10
    in that order, `git fetch -q --no-tags origin "+refs/heads/$T:refs/remotes/origin/$T"`, then
    `export BASE HEAD REF BASE_REF`); item 1, the GitHub script, copied byte for byte.
  The adapter must check each step's result itself (`export X=$(…)` does not stop on failure).
- **Why a copy and a test rather than one shared file**: the GitHub workflow must keep its bytes
  (criterion 15: the root copy is protected and compared with `cmp`), and a GitLab project has no
  `.github/` to read the script from. The script's single source is the GitHub workflow's `run:`;
  criterion 4 fails the suite on any drift, and criteria 11-14 prove the verdicts agree.
- **New** `tests/gitlab_guard.sh` (criteria 1-18), sourced by `tests/test.sh`; `tests/test.sh`
  changes only in `T_SECTIONS` / `T_GROUPS`.
- `CHANGELOG.md`: one `### Added` entry.
- The GitLab file must not match the bot-account patterns of `tests/bot_account.sh` (AC9 scans
  all of `templates/`): no `@me`, `--author`, `.owner.login` and the like.
- No stored data format changes. No new runtime dependency of the kit: the image and the two
  Alpine packages run in the GitLab project's CI, not on the squad's server. No change on GitHub:
  the GitHub workflow, the root `.github/`, `squad/`, `install/` and the render are untouched.

## Risks

- **self-change**: the PR adds a file under `templates/` that GitLab squads will copy into their
  project; a human reads the diff.
- **security**: the guard is the squad's lane enforcement, and **a merge request can switch off
  its own guard on GitLab**. An MR pipeline runs the MR's own CI configuration: a commit that
  removes the include leaves the pipeline with no `factory-guard` job, so nothing fails; a commit
  that rewrites the job (for example the script of `.gitlab/factory-guard.gitlab-ci.yml`) runs the
  rewritten job, which can pass. On GitLab Free no per-job required check catches a missing job.
  **Protecting `.gitlab-ci.yml` and `.gitlab/` does not stop this**: it only catches commits that
  touch those paths and leave the guard as it is (criterion 13), which is why the header comment
  still tells the owner to add them (criterion 6) and the second topic puts that in the install
  and docs. What is left to catch a disabled or rewritten guard: the human who reads the MR's diff
  before merge (a change to `.gitlab-ci.yml` or `.gitlab/` in a squad MR is the signal), and the
  review bot. A stronger mitigation is a follow-up for the second topic, not a requirement here:
  for example, the project setting that reads the CI configuration file from another project,
  which the MR cannot change (to check on GitLab Free, with what it costs the project's own
  pipelines). GitHub has the same caveat: `factory-guard.yml` runs on `pull_request`, so the
  workflow file comes from the PR, and a PR that rewrites it runs the rewritten guard; a PR that
  deletes it reports no `guard` check, which blocks the merge only if the owner made that check
  required in branch protection or a ruleset, which the kit does not set up today. The rules stay
  the same as on GitHub (Yoan's decision). Fork MRs are not guarded in any useful way (out of
  scope).
- **new-dependency**: GitLab projects' CI pulls `bash:5.3-alpine3.25` and the Alpine packages
  `git` and `yq-go`: a pinned image tag, but packages follow Alpine 3.25's repository (a yq-go
  minor bump is possible). Self-hosted runners without access to Docker Hub or the Alpine mirror
  cannot run the job; it then fails (closed), never passes.
- **guard-violation**: a GitLab squad whose owner includes the file gets red pipelines on
  out-of-lane commits, which escalate to a human, as on GitHub.
- **untrusted-instructions**: none in the issue; the inputs used are the trusted comments.
- The agreement test simulates the runner (`set -eo pipefail`, items concatenated, a local
  `origin`); it cannot prove a real runner's behaviour. Yoan's end-to-end test on a real GitLab
  project before merge covers that.
- The GitLab output keeps GitHub's `::error::` / `::warning::` prefixes, shown as plain text in
  GitLab's job log (no annotations). Kept on purpose: one script, the same output.

## Open questions

None.
