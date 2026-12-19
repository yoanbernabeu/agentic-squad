# Spec #21: say where the `Factory-Role` trailer goes, and name the cause when it is misplaced

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/21

The `factory-guard` check reads a commit's role with strict git trailer parsing:

```sh
role=$(git log -1 --format='%(trailers:key=Factory-Role,valueonly)' "$sha" | head -n1 | tr -d '[:space:]')
```

(`templates/.github/workflows/factory-guard.yml:51`, and the same line in this repo's
`.github/workflows/factory-guard.yml:51`; the two files are identical today.) Git only parses
trailers in the **last paragraph** of the message. On #18 the tests bot wrote its
`Factory-Role: tests` line as its own paragraph, then a blank line, then `Co-Authored-By:`
([run](https://github.com/yoanbernabeu/agentic-squad/actions/runs/50512770074)). Git returned
no role, so on a `factory/*` branch the guard held the commit to the dev lane and rejected a
commit that only touched `tests/`. The error said `(no role)`, which does not explain why a
commit with a visible `Factory-Role: tests` line failed. Checked with git 2.43.0 when this spec
was written: that shape gives an empty role, and `factory-role: tests` (lower case) directly
followed by `Co-Authored-By:` gives `tests`, because git matches the key without regard to case.

The kit asks for the trailer in 8 places and never says where it goes:

- `squad/bots/COMMON.md:39` ("Add the trailer `Factory-Role: <your role>` when your role commits.");
- `squad/bots/dev/SOUL.md:14`, `squad/bots/spec/SOUL.md:21`, `squad/bots/tests/SOUL.md:14`
  ("+ trailer `Factory-Role: <role>`" in each commit step);
- `docs/bots/dev.md:14`, `docs/bots/spec.md:14`, `docs/bots/tests.md:13` ("**Commits as:**");
- `docs/configuration.md:57-62` (section "The guard", which tells a human to add
  `Factory-Role: tests` or `Factory-Role: spec` to their own fix on a squad branch).

`squad/render.py:125-130` appends `COMMON.md` to every role's rendered `SOUL.md` (all but the
foreman), so a rule written in `COMMON.md` reaches the dev, spec and tests bots without
changing their SOULs.

Yoan decided (relayed on the issue): **Go**, and the scope covers the instructions **and** the
guard's error message. The guard change is made or approved by a human. On 2026-12-19 Yoan
also decided, in Orca ("Oui, même PR"), that this repo's own
`.github/workflows/factory-guard.yml` gets the same change in the same PR as the template.

## User story

As a squad bot (or the human fixing a test on a squad branch) committing with a role other than
`dev`, I want the kit to tell me exactly where the `Factory-Role` trailer goes, and the guard to
tell me when it sees a `Factory-Role:` line that git did not parse as a trailer, so that my
correct commits are not rejected and, when one still is, I can fix it from the error message
alone.

## Acceptance criteria

### Terms used below

- **Final trailer block**: the last paragraph of the commit message, the one git parses as
  trailers.
- **The hint**: this exact text, on one line:
  `Factory-Role line found but not parsed as a trailer: move it into the final trailer block`
- **A misplaced `Factory-Role` line**: the commit's body (`git log -1 --format=%b <sha>`, the
  message without its subject line) has at least one line that matches
  `^Factory-Role[[:space:]]*:`, case-insensitive (the same case rule git uses for trailer keys),
  **and** the role the guard reads with `%(trailers:key=Factory-Role,valueonly)` is empty. A line
  with leading spaces does not match.
- **The #18 shape**: this message (role `tests`, files under the tests folder only):

  ```
  test: add acceptance tests for #18

  Factory-Role: tests

  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  ```

- **The correct shape**: the same message, with no blank line between the two trailers:

  ```
  test: add acceptance tests for #18

  Factory-Role: tests
  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  ```

The guard criteria (4 to 10) apply to both copies of the guard,
`templates/.github/workflows/factory-guard.yml` and `.github/workflows/factory-guard.yml`, which
criterion 11 keeps identical. They are checked the way `tests/test.sh` already checks the guard: its
script is pulled from `templates/.github/workflows/factory-guard.yml` with
`yq '.jobs.guard.steps[1].run'` and run in the throwaway repo with `BASE`, `HEAD` and `REF`
set. The new cases commit their message with `git commit -F <file>` (so blank lines are exact)
and capture the guard's standard output and exit status.

### Instructions and docs

1. **The shared rule states the placement, with a correct example.**
   Given `squad/bots/COMMON.md`,
   when it is read,
   then the "Style" section still asks for `Factory-Role: <your role>`, and it also:
   - contains the words `final trailer block` and `no blank line` (case-insensitive), saying the
     `Factory-Role:` line goes in the final trailer block of the message, together with
     `Co-Authored-By:` and any other trailers, with no blank line between them;
   - contains an example in a fenced code block in which a line starting with `Factory-Role: `
     is **directly** followed (next line, no blank line between) by a line starting with
     `Co-Authored-By: `, the line just before `Factory-Role:` is blank, and nothing but
     trailer lines (`Key: value`) comes after them in that block.

   And the blank template still renders with no placeholder left, and the rendered
   `bots/spec/SOUL.md`, `bots/tests/SOUL.md` and `bots/dev/SOUL.md` contain `final trailer block`
   (the existing "Render the example project" checks keep passing).

2. **The docs state the same rule, with a correct example.**
   Given each of `docs/configuration.md`, `docs/bots/dev.md`, `docs/bots/spec.md` and
   `docs/bots/tests.md`,
   when it is read,
   then it contains `final trailer block` and `no blank line` (case-insensitive), and a fenced
   code block with a `Factory-Role: <role>` line directly followed by a `Co-Authored-By: ` line,
   preceded by a blank line, as in criterion 1, where `<role>` is:
   - `dev` in `docs/bots/dev.md`, `spec` in `docs/bots/spec.md`, `tests` in `docs/bots/tests.md`;
   - `tests` or `spec` in `docs/configuration.md`, in the section "The guard".

   No file names `Factory-Role` in a way that contradicts the rule (no example in these files
   puts a blank line between `Factory-Role:` and the following trailer).

3. **The SOULs are not required to change.**
   Given `squad/bots/{dev,spec,tests}/SOUL.md`,
   when they are read,
   then each still asks for its trailer (`Factory-Role: dev`, `Factory-Role: spec`,
   `Factory-Role: tests`). Criterion 1 already brings the placement rule into each rendered
   SOUL. If a SOUL is changed, its example must follow the rule of criterion 1.

### The guard

4. **The role still comes only from a real trailer.**
   Given `templates/.github/workflows/factory-guard.yml` and `.github/workflows/factory-guard.yml`,
   when it is read,
   then the role is still read with `%(trailers:key=Factory-Role,valueonly)`, and no other
   command assigns `role` (no `grep`, `sed` or `awk` on the message body feeds `role`, `lane` or
   `who`). The header comment still describes the trailer.

5. **The #18 shape is still held to the dev lane.**
   Given a `factory/*` branch (`REF=factory/1-a`) and one commit with the #18 shape that changes
   only a file under the tests folder,
   when the guard runs,
   then it exits non-zero (the commit is still treated as roleless and held to the dev lane, as
   today), its output has the `::error::Commit <sha7> (no role) "<subject>" leaves its lane:`
   line and the file list as today, **and** a line `::error::` followed by the hint. The same
   commit shape with the `Factory-Role:` line indented, or with `tests` replaced by `spec` and a
   file under the specs folder, gives the same result (for the indented case: non-zero, without
   the hint).

6. **The correct shape passes with no new message.**
   Given a `factory/*` branch and one commit with the correct shape that changes only a file
   under the tests folder,
   when the guard runs,
   then it exits 0, its output has `✅ <sha7> (tests) "<subject>"`, and the hint appears nowhere
   in the output. The same holds with `factory-role: tests` in lower case in the final trailer
   block.

7. **No `Factory-Role` line at all: the message does not change.**
   Given a `factory/*` branch and a roleless commit (no line matching `^Factory-Role` anywhere)
   that changes a file under the tests folder,
   when the guard runs,
   then it exits non-zero with exactly the output it gives today
   (`::error::Commit <sha7> (no role) "<subject>" leaves its lane:` and the file list), and the
   hint appears nowhere in the output.

8. **A dev-lane commit with a misplaced line still passes.**
   Given a `factory/*` branch and a commit whose message has a misplaced `Factory-Role: dev` (or
   `Factory-Role: tests`) line, a blank line and `Co-Authored-By:`, and that changes only a
   code file (for example `src/a.js`),
   when the guard runs,
   then it exits 0, its output has `✅ <sha7> (no role) "<subject>"`, and the hint appears only
   as a `::warning::` line (never `::error::`). The hint never changes the exit status: the
   status depends only on the lane checks, as today.

9. **Off squad branches nothing changes.**
   Given a branch that is not `factory/*` (for example `REF=fix/typo`) and a commit with the #18
   shape that changes a file under the tests folder,
   when the guard runs,
   then it exits 0 and the hint appears nowhere in the output (roleless commits are still
   skipped there, as today).

10. **A real trailer wins over a stray line.**
    Given a `factory/*` branch and a commit whose final trailer block has `Factory-Role: tests`
    and whose body also has another line `Factory-Role: dev` in an earlier paragraph, changing
    only a file under the tests folder,
    when the guard runs,
    then it exits 0 with `(tests)` and no hint (the role is not empty, so the line is not
    "misplaced"). An unknown role in a real trailer (`Factory-Role: qa`) keeps today's
    `::warning::Unknown role 'qa'` and gets no hint.

11. **Both copies of the guard carry the same change.**
    Given `templates/.github/workflows/factory-guard.yml` and `.github/workflows/factory-guard.yml`
    after the change,
    when they are compared,
    then they are byte-identical (`cmp` of the two files succeeds, as it does today), so this
    repo's guard has the same detection, the same hint text and the same `::error::` /
    `::warning::` rule as the template. Each of them contains the hint text exactly once and
    still contains `%(trailers:key=Factory-Role,valueonly)`.

### Tests and changelog

12. **The existing guard checks still pass.**
    Given `tests/test.sh`,
    when `bash tests/test.sh` runs,
    then every check of its "factory-guard" section that exists today still passes, unchanged,
    and the new cases of criteria 5 to 10 (at least the #18 shape and the correct shape), plus
    the comparison of criterion 11, are there and pass. The whole run ends with `All <n> checks passed.` and exit 0.

13. **Changelog.**
    Given `CHANGELOG.md`,
    when its `## Unreleased` section is read,
    then it has one line (under `### Added`, or a `### Changed` / `### Fixed` heading under
    `## Unreleased`) that mentions `Factory-Role` and says that the instructions now say where
    the trailer goes and that the guard names a misplaced `Factory-Role` line.

## Out of scope

Hard limits, from Yoan's decision and the brief:

- Accepting a `Factory-Role:` line anywhere in the body, or any other loosening of the guard.
  The role comes only from a real trailer; a misplaced line is still roleless.
- Rewriting commits automatically (rewording, amending, force-pushing for the author).
- A client-side `commit-msg` hook.
- Anything else not in the brief's "In" scope: no change to the lanes, to the protected paths,
  to `.factory/`, to how the guard picks the commits it checks, or to the other bots' SOULs.

## Technical impact

- **Files involved:**
  - `squad/bots/COMMON.md`: the placement rule and an example, next to line 39.
  - `docs/configuration.md` (section "The guard"), `docs/bots/dev.md`, `docs/bots/spec.md`,
    `docs/bots/tests.md`: the same rule and an example for each role.
  - `templates/.github/workflows/factory-guard.yml`: in the commit loop, when `role` is empty,
    check the body with `git log -1 --format=%b "$sha"` for a line matching
    `^Factory-Role[[:space:]]*:` (case-insensitive), and print the hint after the existing
    output for that commit: `::error::<hint>` when the commit leaves its lane, `::warning::<hint>`
    when it passes. Only for commits that are checked (on a squad branch). `status` is set only
    by the lane check, as today.
  - `.github/workflows/factory-guard.yml`: the same change, in the same PR, so the file stays
    identical to the template (decided by Yoan on 2026-12-19, "Oui, même PR"). It is a protected
    path: a human makes this change, or makes and approves it in this PR; the dev bot cannot.
  - `tests/test.sh`: new cases in the "factory-guard" section, written by the tests bot.
  - `CHANGELOG.md`: one line.
- **How the tests plug in:** the "factory-guard" section of `tests/test.sh` already pulls the
  guard script out of the template (`yq '.jobs.guard.steps[1].run' ... > "$TMP/guard.sh"`) and
  runs it with `guard()` in a throwaway repo, `BASE` set to the init commit and `REF` set per
  check. Its helpers `commit()` and `plain()` use `git commit -m ... -m "Factory-Role: <role>"`,
  which always puts the trailer in its own last paragraph, so they cannot build the #18 shape.
  The new cases add a helper that writes the message to a file and commits it with
  `git commit -F`, and capture `guard` output (for example `guard > "$TMP/guard.out"`) to grep
  for the hint and the `::error::` / `::warning::` prefix. Because the tests read the template,
  the template is the file under test. This repo's `.github/` copy is covered by criterion 11: a
  check such as `cmp "$KIT/templates/.github/workflows/factory-guard.yml"
  "$KIT/.github/workflows/factory-guard.yml"` in the same section proves it behaves the same.
  Until a human brings the `.github/` copy in line, that check fails, which is expected.
- **Commit message format:** unchanged. A `Factory-Role: <role>` trailer, in the final trailer
  block, with `Co-Authored-By:` and any other trailers, no blank line between them. This is
  what git already requires; the change makes it explicit.
- **Stored data:** none. **Dependencies:** none (the guard still uses `git`, `grep`, `sed` and
  `yq`, as today).

## Risks

- **`self-change` (applies):** the PR changes `squad/bots/COMMON.md` and
  `templates/.github/workflows/factory-guard.yml`, which every installed squad receives with the
  next kit update. A human reads the diff.
- **Protected paths (applies to `.github/`):** this repo's `.factory/project.yaml` protects
  `.github/` and `.factory/`, so the dev bot cannot change `.github/workflows/factory-guard.yml`:
  the guard rejects that commit. Per Yoan's decision of 2026-12-19, that file changes in this
  same PR, so a human makes that part (or makes and approves it); the PR cannot be ready until
  it is done. Note that on a `factory/*` branch **any** commit that touches `.github/` fails
  `factory-guard`, whatever its trailer (no lane allows protected paths, and a roleless commit
  is held to the dev lane). So once the human's commit is pushed, the PR's `guard` check is
  expected to fail on that one commit, which brings in a human under `guard-violation`. The
  human checks that the only commit flagged is their own `.github/workflows/factory-guard.yml`
  change, and that every other commit passes, before merging. Making the guard accept that
  commit is out of scope. `templates/.github/` is **not** a protected path in this repo
  (the guard anchors the protected paths at the root, so `templates/.github/...` does not match
  `.github/`). The dev bot could technically change the template, but per Yoan's decision the
  guard change is made or approved by a human: the PR waits for a human under `self-change`, and
  the guard part of the diff must be read as a security change.
- **Guardrail not weakened (applies):** the change must not make the guard more permissive.
  Criteria 4, 5 and 7 hold this: the role is read only from a real trailer, a misplaced line is
  still roleless and held to the dev lane, and the hint never turns a failure into a pass.
  Criterion 8 holds the other direction: it never turns a pass into a failure. The review must
  check that no new path sets `role`, `lane` or `status` from the body.
- **`guard-violation` (watch):** this spec PR itself only changes `specs/`, with a correctly
  placed `Factory-Role: spec` trailer.
- **`user-data`, `new-dependency`, `security` (do not apply):** no stored data, no new
  dependency. The hint is a fixed string; the guard does not echo the misplaced line's content.

## Open questions

None.
