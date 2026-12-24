# Spec #116: a planned change in a protected path (opt-in)

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/116, size M
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/116#issuecomment-8040824569)).
Yoan's answer is a [Go with option A](https://github.com/yoanbernabeu/agentic-squad/issues/116#issuecomment-8041356352):
the owner pushes the planned file, the squad checks it, and the release Go is then enough to merge when
that file is the only red. The issue has the foreman push it: the decision wins.

How it works today (checked on `origin/main` at `4bbe212`, v0.36.0):

- `factory-guard` holds a commit without `Factory-Role` on a `factory/*` branch to the dev lane, so the
  owner's commit in a protected path keeps the check red for the whole life of the branch.
- Release merges only when `cr-checks` exits 0, and escalates `none: CI not green` otherwise. The
  gatekeeper keeps a release Go across an update from `main` on the same condition.
- On [#102](https://github.com/yoanbernabeu/agentic-squad/issues/102#issuecomment-8032963380) the
  release question already named the one planned red file, and release still
  [asked who merges](https://github.com/yoanbernabeu/agentic-squad/issues/102#issuecomment-8033201606).
- `squad forge` has no verb that reads git, and only the guard's script applies the
  lane rules.

### Decisions

- **The option is `planned_protected_changes: true`, on the rule `guard-violation`**, read by the code
  that reads `decide_on_spec` (#114), with the same checks. It fits: that rule is the one a planned red
  raises.
- **One forge verb holds the whole check**, `cr-protected`. The bots act on its first line. They never
  compare files or read the guard's log themselves.
- **The Go is tied to the spec file's git blob**, the hash of its exact text, as in #114. The
  declaration is part of that text. The marker is a new one: a Go given while this option was off did
  not name the files.
- **A copy is compared with its source in the same commit**, the branch head being checked, every time.
  The owner sees the source's final content when pushing. If the source changes later, the copy no
  longer matches and the owner is asked again.
- **The planned red is proven from the commits, not from the log.** The verb applies the guard's own
  lane rules to every commit of the branch. A log can be cut or expire, and its wording changes
  with the guard's version.
- **dev asks for the push and checks it**, after its code is pushed and before review: the source exists
  by then, and only dev can fix it. The gatekeeper and release run the same verb again.

## User story

As the owner of a squad, I want a protected file that my approved spec plans to be pushed once and
merged on my release Go, so that I am not stopped again for something I already decided.

## Acceptance criteria

`forge` stands for `<home>/bin/squad forge`. "On" and "off" are the state of the option. `<n>` is the
topic, `<H>` the PR's head, `<T>` the tip of the PR's base branch, `<c7>` the first 7 characters of a
commit. Criteria on instructions are checked on the rendered files.

1. **The option is read like `decide_on_spec`, and off changes nothing.**
   - Given a policy whose `guard-violation` rule has `planned_protected_changes` absent, `false` or null,
     or a policy without that rule, when the squad is rendered, then every `bots/*/SOUL.md`, `FLOW.md`,
     `labels.yaml`, `automations.yaml` and `forge.json` is byte for byte the one of today, whatever the
     two other options are.
   - Given one of these, when the squad is rendered, then it stops before writing anything, with:
     - `'yes'`: `render: policy.yaml: planned_protected_changes must be true or false, got 'yes'`
     - the key on `release`: `render: policy.yaml: planned_protected_changes is only allowed on the rule
       guard-violation, found on 'release' in 'always'` (one line)
     - `true` on one `guard-violation` rule and `false` or null on another: `render: policy.yaml:
       planned_protected_changes is set both on and off on two guard-violation rules: keep one` (one line)
   - The template policy names the key in a comment, `# planned_protected_changes: true`, under that
     rule. A squad rendered from the template has it off.
   - Given it on, then only `FLOW.md` and the `SOUL.md` of spec, spec-review, gatekeeper, tests, dev,
     review and release differ from off, and no rendered file keeps an unfilled placeholder. `FLOW.md`
     gains one numbered rule that names the option.

2. **On, a spec declares its protected files.** The spec bot's instructions add the section
   `## Protected files`, always present, right after "Existing checks changed". It holds `None`, or one
   entry per file, in one of these two forms:

   ````
   - `.github/workflows/a.yml` is a copy of `templates/a.yml`
   - `.github/CODEOWNERS` has exactly this content:
   ```
   * @owner
   ```
   ````

   - The content is the lines between the two fences, each ended by a newline. A fence is a line of 3 or
     more backticks and nothing else; the closing one is identical to the opening one.
   - The section starts at the line `## Protected files` and ends at the next line starting with `## `,
     both outside a fence. Blank lines between entries are ignored.
   - spec-review runs `forge cr-protected -R <repo> <pr> --issue <n> --clone <clone> --declared`
     (criterion 3). It requests changes when the section is missing, when the verb exits 5, or when the
     spec needs a protected file that the section does not declare.

3. **`cr-protected --declared` reads the declaration.** The verb is
   `forge cr-protected -R <repo> <pr> --issue <n> --clone <dir> [--declared]`. It writes nothing on the
   forge and pushes nothing; in the clone it only fetches the PR's branch and its base branch.
   - It first reads the PR. Unless the PR is open, comes from the same repo (not a fork) and has a
     branch that starts with `factory/<n>-`, it exits 5 with the reason
     `not an open PR of this repo on a factory/<n>- branch`.
   - The spec is the only regular file of `<H>` directly in `paths.specs` whose name matches `<n>-*.md`.
     `paths.specs`, `paths.tests` and `paths.protected` are read from `.factory/project.yaml` at `<T>`,
     with the guard's defaults, never from the branch.
   - Given a section that is `None` or absent, then it prints `none` and exits 0. Given valid entries, it
     prints `declared <B>`, `<B>` being the spec file's blob, then one line per entry in the spec's
     order, and exits 0:
     - ``- `<path>`: copy of `<source>` ``
     - ``- `<path>`: the content written in the spec (<k> lines)``
   - Given one of the following, it exits 5, prints nothing on stdout, and one line per problem on
     stderr, `forge: cr-protected: refused: <reason>`:

     | Problem | `<reason>` |
     |---|---|
     | two sections, `None` with an entry, any other line, an unclosed or empty content, a carriage return | `the "Protected files" section cannot be read at line <l>` (`<l>`: line of the spec file) |
     | a path or source that is empty, absolute, ends with `/`, has an empty, `.`, `..` or `.git` part (any case), starts with `-`, or holds anything but `A-Z a-z 0-9 . _ / @ + -` (so no glob, space or quote) | `<path>: not a plain file path` |
     | `.factory/policy.yaml` or `.factory/project.yaml` as a path | `<path>: the owner changes this file, no spec may declare it` |
     | a path that starts with no item of `paths.protected` | `<path>: not a protected path` |
     | a path declared twice, or a source that is also a declared path | `<path>: declared twice` or `<source>: a source cannot be a declared file` |

   - Given anything it cannot read (the forge, git, the profile, no spec file or several), it exits 1
     with `forge: cr-protected: <what>` and prints nothing on stdout. This holds in both modes.

4. **On, the spec gate always asks, and the Go is tied to the declaration.** Given an approved spec at
   the gate, the gatekeeper runs criterion 3's command.
   - `none`: the gate works as without the option.
   - `declared <B>`: the rule `guard-violation` applies, so the gatekeeper always asks, in the one
     question of the gate. After **Context** it adds the line `**Protected files you will push:**`,
     followed by the printed lines, and after `factory:next` the marker
     `<!-- factory:protected-ask blob=<B> -->`.
   - The one exception: a topic back at the gate whose latest trusted `factory:protected-go` line has
     `blob=<B>`, with no later trusted comment that relays a No-go. The declaration is then not asked
     again; another rule may still ask. With `decide_on_spec` on, "Spec Go holds" also needs this.
   - exit 1 or 5: it asks too, without that marker, quoting the message in **Context**.
   - Given a `human:go` on a question that holds `blob=<A>`, when the gatekeeper relays it, then it runs
     the command again. When it prints `declared <A>`, the relay comment ends with the line
     `<!-- factory:protected-go blob=<A> -->` (next to `factory:spec-go` when both options are on). In
     any other case, the comment has no such line and says why, and the topic goes to `factory:gate`
     when the question's `factory:next` was `factory:ready-for-tests`, or to that `factory:next` otherwise.

5. **Without `--declared`, only a trusted Go on this exact spec counts.** Given a valid declaration that
   is not `None`, when the verb runs, then it reads the issue's comments as `forge comments` does (trusted
   authors only) and takes the latest line that is, alone, `<!-- factory:protected-go blob=<X> -->`.
   - `<X>` is not `<B>`, or there is no such line: exit 5, `no Go on the declared files of this spec`.
   - A marker in an untrusted comment, in a quote (`> `), in the issue's body, in the PR's body or
     comments, or in a commit message never counts. So a changed spec, by a PR, a commit or a merge,
     voids the Go.

6. **Every commit of the branch must be in its lane or be a planned one.** Given the commits of
   `git rev-list <T>..<H>`, when the verb checks them, then it lists each commit's files and reads its
   role as the guard does (merges with `--remerge-diff`, no renames), and:
   - a **planned commit** has one parent, an empty `Factory-Role`, and changes only declared paths (at least
     one). There may be several: a correction, or a second push after the source changed;
   - any other commit follows the guard's lanes. One file out of its lane is exit 5, one line per file:
     `commit <c7> changes <path>, which is not planned`;
   - in a commit without a role that changes a declared path, every undeclared file is also refused with
     that message, even one dev may change;
   - an octopus merge is exit 5: `commit <c7> is an octopus merge`;
   - a merge of `main` whose resolution changes a declared path, a commit with a role that changes one,
     a rename from or to an undeclared path: all out of lane, by these rules;
   - for each branch of a test table run through both (roles, no role, merges, folders and patterns in
     `paths.tests`), the files the template guard's script lists are exactly the planned commits' files
     and the refused ones, leaving out what the "even one dev may change" rule adds.

7. **The content is compared at `<H>`, and `push` gives the exact command.** Given criteria 5 and 6 hold,
   when each declared path is compared at `<H>`, then it matches when it is a regular file whose blob is the
   declared content's, or the source's blob at `<H>`, and whose mode is the expected one: the file's mode
   at `<T>` when it exists there, else the source's mode, else `100644`.
   - A declared path that is a symlink, a folder or a submodule at `<H>` or `<T>`, or a parent folder of
     it that is not a folder, is exit 5: `<path>: not a regular file`. A source that is not a regular file at
     `<H>` is exit 5: `<source>: not a file of the branch yet`.
   - Given one that does not match (missing, deleted, other content, other mode), then the verb prints
     `push <H>`, then one command that writes every declared file in one commit, and exits 0. For
     example, with a copy, a content on lines 41 to 42 of the spec, and the topic 7:

     ```
     git fetch origin refs/heads/factory/7-a && git switch --detach <H> && \
     mkdir -p .github/workflows && git show <H>:templates/a.yml > .github/workflows/a.yml && chmod 644 .github/workflows/a.yml && \
     mkdir -p .github && git show <H>:specs/7-a.md | sed -n '41,42p' > .github/CODEOWNERS && chmod 644 .github/CODEOWNERS && \
     git add -- .github/workflows/a.yml .github/CODEOWNERS && \
     git commit -m "chore: push the planned protected files of #7" -- .github/workflows/a.yml .github/CODEOWNERS && \
     git push origin HEAD:refs/heads/factory/7-a
     ```

     A file at the root has no `mkdir`. A branch or spec path that breaks criterion 3's path rule is
     exit 5 with its reason. Given this command run in a clone of the branch, even with other changes
     staged, then the verb no longer prints `push`; and it refuses to push when the branch moved since.

8. **The checks are read for `<H>` only, on both forges, and any doubt is not a planned red.** Given every
   declared path matches, when the verb reads the checks, then its first line is one of these, exit 0:

   | First line | When |
   |---|---|
   | `red <H>` | a check other than the guard failed or was cancelled, or the guard is red without a planned commit in the branch, or was cancelled. Then one line per such check, ``- `<name>` `` |
   | `waiting <H>` | not `red`, and a check is in any state other than passed, failed, cancelled or skipped |
   | `planned <H>` | not `red` or `waiting`, the guard failed, and the branch has a planned commit. Then, for each declared path a planned commit changed, ``- `<guard>` is red for `<path>` (commit `<c7>`)``, several commits separated by `, ` |
   | `green <H>` | every check passed or was skipped |

   - GitHub: the checks are the array of
     `gh pr checks <pr> -R <repo> --json name,workflow,bucket`, whatever its exit code. The guard is the
     check named `guard` of the workflow `factory-guard`. The head is read before and after with
     `gh api repos/<repo>/pulls/<pr>`; two different heads are exit 1.
   - GitLab: the checks are the jobs and bridges of the merge request's `head_pipeline`, as `cr-checks`
     reads them. The guard is the job `factory-guard`, and only its status `failed` is a guard failure
     (`canceled` is cancelled). A `head_pipeline` whose `sha` is not the merge request's `sha` is exit 1.
   - No check, an empty or unexpected answer, or a call that fails, is exit 1. A check of another name or
     workflow is never the guard.

9. **On, dev asks for the push once, then checks it.** Given dev's code pushed and its update from `main`
   finished, when dev reaches step 4 of its work (on every pass, before `cr-ready`), then it runs
   `cr-protected` and acts on the output:
   - `none` or `green`: step 4 as today. `planned`: the same, the guard's red standing for a green CI.
   - `waiting`: wait for CI, then run it again. `red`: work on these checks as today.
   - `push`: post this comment, hand over to `factory:needs-human` and ask the same thing in Orca:

     ```
     ### 🛡️ Needs a human
     **Rule:** guard-violation  ·  **Question:** Will you push the planned protected file(s) of #<n>: <paths>?
     **Context:** Your Go on the spec covers them (<link to the relay with the `factory:protected-go` line>), and no bot may change them. The guard then turns red for them only, as planned. <when asked again: what is different since>
     <the printed command, in a code block>
     **If `human:go`:** you have pushed; dev checks the commit and goes on  ·  **If `human:no-go`:** the topic and its PR are closed as not planned
     <!-- factory:next=factory:ready-for-dev -->
     ```

   - exit 5 with `no Go on the declared files of this spec`: ask for a Go on the declaration as it is now,
     with criterion 4's line and marker (from `--declared`), and `factory:next=factory:ready-for-dev`.
   - exit 5 with only a missing source: dev writes it. Any other exit 5, or exit 1 twice: a "Needs a human" under
     `guard-violation` that quotes the lines, with the same `factory:next`. For a commit that changed
     other files, it says that the owner must take that commit out of the branch: no bot rewrites history.
   - The owner's Go alone never lets the topic go on: dev, back on the topic, runs the verb first, so a
     file not pushed, or pushed with a difference, is asked about again.
   - A test or check that fails only because a declared file is not in the branch yet does not hold the
     question back and is not a `dev-attempts` attempt; **Context** names it.
   - In "Update from main", dev and tests run the verb on a red guard. The red is planned, and not a
     `guard-violation`, when the verb exits 0, its first line is not `none`, and it prints no
     ``- `<guard>` `` line of `red`.

10. **On, the release Go is enough when the planned red is the only one.**
    - review runs the verb. Given `planned <H>`, the red guard is not a finding. Any other output changes
      nothing in what review does today.
    - Given the gate after review, the gatekeeper runs the verb, `<H>` being the commit of its question.
      `planned <H>`: it asks under `release, guard-violation` (and any other rule), and adds after the
      **Commit:** line:

      ```
      **Planned red:** <the printed lines>, as the spec you approved plans (<link to the `factory:protected-go` comment>). No other check is red. Your Go is enough to merge, unless your repo requires the guard's check: then only you can merge.
      ```

      `push` or exit 5: no question, the topic goes back with
      `--remove factory:gate,factory:in-progress --add factory:ready-for-dev` and a comment that quotes the
      output. Anything else: as today.
    - "The release Go holds" also accepts `planned <H>` where it asks that `cr-checks` exits 0, and
      `guard-violation` does not then count as a rule that applies. Every other condition stays: review's
      `result=same` on that `<H>` in particular.
    - release, on a head covered and up to date (its step 1, unchanged), runs the verb when `cr-checks` does
      not exit 0. `planned <H>` with that same `<H>`: it merges with today's
      `cr-merge --match-head <H>`, without a question, and its comment on the issue names the planned red.
      Any other output or exit code: it does not merge and escalates `none: CI not green` as today, quoting
      the output.
    - `cr-merge` does not change. When the forge refuses because the guard is a required check, release
      escalates `none: PR not mergeable` as today, and says that the planned red may be the reason.

11. **The docs say how.** `docs/configuration.md` describes the option next to the two others: the section's two
    forms, what the owner pushes and when, what the Go covers, what is never covered, and the case of a
    required check. `docs/how-it-works.md` and the pages of spec, gatekeeper, dev and release in `docs/bots/`
    name it where they describe the step it changes. `CHANGELOG.md` has an entry under `[Unreleased]`.

## Out of scope

- The foreman or any bot making or pushing the commit (option B), and any wider token.
- Bypassing branch protection. Where the guard is a required check, the owner still merges.
- Turning the option on in this repo, or any change to its root `.github/` or `.factory/`.
- Any change to `factory-guard`, in the templates or here.
- Declaring a deletion, a rename, a folder, a symlink, a mode change alone, a file without a final newline
  (use a copy), or a path with other characters than criterion 3's.
- Planned changes in specs or in the tests lane, and a conflict with `main` in a declared file: as today.
- GitLab merged results pipelines (Premium): their `sha` is not the head's, so the verb exits 1 and the
  release stops as today.
- Sending the topic back to tests after dev, for example to refresh a pinned hash, as #102 needed.

## Existing checks changed

- `internal/forge/args_test.go`, `TestEveryVerbIsListed` (#59, last changed by #114): 35 verbs become 36.
- `internal/guard/testdata/pinned.sha256`, the `templates/.factory/policy.yaml` line, read by
  `TestRuleMergeGuardAndThePoliciesArePinned` (#77): the template gains the commented key (criterion 1).
  The other lines do not change.

No other check changes: the goldens, `before-108`, `before-110`, `before-111`, the contract tables and #114's
checks all describe the option off, or verbs that stay as they are.

## Technical impact

- `internal/forge/` (dev): one new file for `cr-protected` (the declaration, the lanes, the git facts, the
  command, the verdict), its line in `args.go`, and in each adapter the read of the PR and of its checks.
  git runs through the same `Runner` as `gh` and `glab`. `internal/cli/forge.go`: the call, and the read of
  the latest marker shared with `release-queue`. git 2.36 or later, as the guard needs.
- `internal/render/render.go`, `profile.go` (dev): `productGoOption` takes the rule's name; the texts of the
  option, read from one new file, `squad/bots/PLANNED_CHANGES.md`, as `DECIDE_ON_SPEC.md` is.
- `squad/bots/{spec,spec-review,gatekeeper,tests,dev,review,release}/SOUL.md`, `squad/FLOW.md` (dev):
  placeholders that render today's text when off. No two braces in a row in the new texts, except
  placeholders. Review's "Release Go check" block does not change.
- `templates/.factory/policy.yaml`, `docs/`, `CHANGELOG.md` (dev).
- Stored data: two comment markers, `factory:protected-ask` and `factory:protected-go`. No dependency.
- Installed squads: nothing changes until the owner adds the key and syncs. A topic whose spec has no
  "Protected files" section reads as `none`: today's behaviour.
- Estimated size outside the tests lane: about 540 lines added, 20 removed (Go about 400, instructions and
  docs about 140). This is above the brief's 300 to 400: the lane rules have to exist in Go to prove the
  red. No smaller piece is useful alone, since the instructions rest on the verb.

## Risks

- **guard-violation**: not waived. It is asked at the spec gate and again with the release, naming the
  files. Every other violation stops the topic as today.
- **self-change**: applies, `squad/` and `templates/` change. A human reads the diff.
- **security**: applies, this lets release merge with a red guard in one case. Every doubt is exit 1 or 5,
  or another first line than `planned`, and none of them merges.
- **release**: applies as usual. The Go stays tied to one commit, and `cr-merge` merges that one or nothing.
- **Who pushed cannot be proven.** Bots and owner may share a token, and a commit's author is free text. A
  bot that broke its instructions, left out its role and could push there would pass, but only with the
  declared content on the declared path, and the release question shows the commit.
- **Trusted authors** are those of today: a collaborator's comment can hold a marker, as it can for
  `factory:release-go`.
- **Two copies of the lane rules**, the guard's and the verb's, could drift apart. Criterion 6's table
  runs both. A repo that keeps an older guard is held to today's rules by the verb.
- **A planned file can change the guard or the CI itself**, as on #102. The new file then already runs on
  the PR. The owner has read it in the spec or in the source, and pushed it.
- **A `.gitattributes` filter or a commit hook** in the owner's clone may alter the file: the verb sees a
  difference and dev asks again.
- **#115** (an arbiter between bots) changes the gatekeeper, dev, `FLOW.md` and the policy too: whichever
  comes second merges the other's text. Its issue keeps `guard-violation` for the owner, as here.
- The bots' side is an instruction to a model: the tests check the rendered text and the verb, not a live run.
- **large-diff** (under 1000 lines without the tests), **open-questions**, **user-data**, **new-dependency**
  and **untrusted-instructions** do not apply.

## Open questions

None.
