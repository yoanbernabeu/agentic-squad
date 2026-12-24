# Spec #102: `factory-guard` reads an empty `paths.specs` as `specs/`

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/102, size S
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/102#issuecomment-8024145351)).
Yoan gave the Go in Orca,
[relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/102#issuecomment-8024164439).

How it works today (checked on `origin/main` at `2ac27c1`, by running the script in throwaway repos):

- The guard reads `specs=$(yq '.paths.specs // "specs/"' …)`
  (`templates/.github/workflows/factory-guard.yml` line 56,
  `templates/.gitlab/factory-guard.gitlab-ci.yml` line 70). `//` replaces a missing or null value,
  not an empty string. The spec lane is then the regex `^`, which matches every path: a `spec`
  commit may change anything, and a `dev` commit is refused whatever it changes.
- `squad render` already reads an empty value as `specs/` (`internal/render/render.go` line 241).
- `paths.tests` had the same flaw. #96 fixed it in the guard with one line,
  `[ -n "$tests" ] || tests=tests/`.
- The guard exists in three files, held together by tests in `internal/guard/`:
  - `TestRuleMergeGuardIsTheTemplate`: `.github/workflows/factory-guard.yml` is the GitHub
    template, byte for byte;
  - `TestRuleGitLabGuardIsTheGitHubScript`: the GitLab job's second script item is the GitHub
    script, byte for byte;
  - `TestRuleMergeGuardAndThePoliciesArePinned`: `testdata/pinned.sha256` holds the hash of the
    GitHub template and of the `.github/` copy. The GitLab template is not pinned.

## User story

As the owner of a repo that uses the squad, I want `factory-guard` to read an empty `paths.specs` as
the default folder, so that a mistake in my profile neither opens every file to the spec bot nor
blocks the dev bot.

## Acceptance criteria

In every criterion, the profile is the one on the PR's base branch, with `tests: tests/` and
`protected: [.github/, .factory/]`. Each case is one commit on `factory/1-a`, with the
`Factory-Role` trailer named. "Passes" means exit code 0 and a `✅` line for the commit; "fails"
means exit code 1 and an error that lists exactly the file named, as `  - <file>`.

1. **An empty `paths.specs` holds the spec role to `specs/`.**
   Given `specs: ""`,
   When a `spec` commit changes one file,
   Then the guard fails for each of `src/a.sh`, `tests/a.sh`, `.github/workflows/ci.yml` and
   `.factory/project.yaml`, and passes for `specs/2-b.md`. Each time the output has the line
   `Lanes: specs=specs/ tests=tests/ protected=.github/|.factory/`.

2. **An empty `paths.specs` lets the dev role work, outside `specs/`.**
   Given `specs: ""`,
   When a `dev` commit changes one file,
   Then the guard passes for `src/a.sh` and fails for `specs/1-a.md`.

3. **Both guards agree, and every other value reads as today.**
   Given, in turn, `specs: ""`, no `specs` key, `specs: null`, `specs: specs/` (lane `specs/` for
   these four) and `specs: docs/specs/` (lane `docs/specs/`),
   When a `spec` commit changes a file of the lane, a `spec` commit changes `src/a.sh`, a `dev`
   commit changes `src/a.sh`, and a `dev` commit changes a file of the lane,
   Then the verdicts are passes, fails, passes, fails, and the GitHub step and the GitLab job give
   the same exit code and the same output on the same commits.

4. **The changelog tells owners to copy the new guard.**
   Given `CHANGELOG.md`,
   When its version section (`## […]`) that links `/issues/102` is read,
   Then it says that an empty `paths.specs` now means `specs/`, and that owners must copy
   `templates/.github/workflows/factory-guard.yml` into their repo's `.github/workflows/` (on GitLab,
   `templates/.gitlab/factory-guard.gitlab-ci.yml` into `.gitlab/`), because "update" does not
   change it. A test finds the section by the link, not by the name `Unreleased`, which the release
   renames.

Red phase: today, the four "fails" of criterion 1, the "passes" of criterion 2, the `specs: ""` case
of criterion 3 and criterion 4 are red. The other cases already pass; they keep today's behaviour.

## Out of scope

- Any other change to the lanes, and any change to `squad render`.
- Any validation of `paths.specs`: lists, patterns, odd folder names.
- Found nearby, not fixed here: an empty `paths.protected` (`[]` or `""`) makes the guard refuse
  every `dev` commit, while `squad render` reads it as the default. It blocks the dev bot and opens
  nothing.

## Existing checks changed

- `internal/guard/testdata/pinned.sha256`, read by `TestRuleMergeGuardAndThePoliciesArePinned`
  (`internal/guard/guard_test.go`, added by #77): the hashes of
  `templates/.github/workflows/factory-guard.yml` and `.github/workflows/factory-guard.yml` become
  the new template's, because both files change on purpose. The other lines and the test do not
  change.

No other check changes: none sets an empty `paths.specs`, and `TestRuleMergeGuardIsTheTemplate` and
`TestRuleGitLabGuardIsTheGitHubScript` stay as they are.

## Technical impact

- `templates/.github/workflows/factory-guard.yml` and `templates/.gitlab/factory-guard.gitlab-ci.yml`
  (dev): the default for an empty value, before the lane is built, as #96 did for `paths.tests`. The
  same lines in both.
- `.github/workflows/factory-guard.yml` (Yoan): a copy of the GitHub template.
- `CHANGELOG.md` (dev): the entry of criterion 4, under `## [Unreleased]`.
- `internal/guard/` (tests): the criteria, and the two hashes above.
- Stored data: none. Dependencies: none.
- Estimated size outside the tests lane: about 20 lines added, none removed.

### Order of work, with the protected step

No bot may change `.github/`, and only tests may change `pinned.sha256` (`**/testdata/` is in the
tests lane). The hash is only known once the template is final, so tests comes back after dev. All of
it happens on the topic branch, before the review, as Yoan's copy did for #48.

| Step | Who | What | Red afterwards |
|---|---|---|---|
| 1 | tests | The new tests. `pinned.sha256` is not touched. | the new tests (Red phase) |
| 2 | dev | The two templates and the changelog. | `TestRuleMergeGuardIsTheTemplate`; `TestRuleMergeGuardAndThePoliciesArePinned`, on the template's line |
| 3 | tests | The two lines of `pinned.sha256`, both set to the sha256 of the new template. A commit of its own, `Factory-Role: tests`. | the same two tests, the second now on the `.github/` line |
| 4 | Yoan | The copy, in one commit that changes only this file: `cp templates/.github/workflows/factory-guard.yml .github/workflows/factory-guard.yml` | no test; the `guard` check, on this commit only |
| 5 | review | The review, on the head that holds Yoan's commit. | the `guard` check, as in step 4 |

- The `kit` check is red from step 1 to step 3 and green from step 4. In steps 2 and 3 the two tests
  above must be the only failures: anything else is a real one. dev does not wait for a green `kit`,
  and must not touch the tests or `.github/` to get it.
- The `guard` check is green up to step 3. On Yoan's commit it fails, with or without a
  `Factory-Role`, because no role may change `.github/`. That is expected: the only file it may list
  is `.github/workflows/factory-guard.yml`, on that one commit. It stays red until the merge.
- After step 3, Yoan is asked for the copy with `factory:needs-human`, and the topic then goes to
  `factory:in-review`.
- If the template changes again after step 3, steps 3 and 4 are done again.

## Risks

- **self-change**: applies, `templates/` changes. A human reads the diff.
- **security**: applies, the guard enforces what each role may change. The change only narrows the
  spec lane; what it opens to dev is what dev may change with the default folder.
- **guard-violation**: triggered by Yoan's commit in step 4, as expected. Any other file or commit
  listed by the guard is a real violation.
- **release**: applies as usual.
- Repos already installed keep the flaw until their owner copies the new file: hence criterion 4.
  This repo sets `specs: specs/` and is not exposed.
- No other rule applies: **open-questions** (none), **user-data** (nothing stored),
  **new-dependency** (none), **large-diff** (about 20 lines), **untrusted-instructions** (the issue
  is the owner's and gives agents no order).

## Open questions

None.
