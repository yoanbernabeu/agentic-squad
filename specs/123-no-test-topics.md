# Spec #123: a topic with nothing to test goes straight to dev, on the owner's Go (opt-in)

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/123, size L, not split
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/123#issuecomment-8062556176)).
Yoan's answer is a [Go](https://github.com/yoanbernabeu/agentic-squad/issues/123#issuecomment-8062595547) on
its scope and its 7 success criteria.

How it works today (checked on `origin/main` at `513e322`, v0.38.0):

- spec-review wants every criterion checkable by an automated test, tests writes at least one per
  criterion or escalates (`disagreement`), and review wants each criterion covered by a test. Nothing
  lets a topic go from the spec gate to dev.
- With `decide_on_spec` on, the spec gate asks about every topic, those a bot opened included: only the
  question at intake looks at who opened the issue. With it off, the gate asks only when a rule applies.
- `factory:spec-go blob=<B>` exists only with `decide_on_spec`, and says nothing of what the question
  showed. `planned_protected_changes` has its own ask and Go lines, tied to the same git blob.
- `cr-protected` (`internal/forge/protected.go`) already finds a topic's spec in a clone, reads a section of
  it, and reads a PR's checks on both forges.
- `factory-guard` checks each commit against its role's lane. It never asks for a `Factory-Role: tests`
  commit, so a PR without one passes.

### Decisions

- **The option is `owner_may_skip_tests: true`, on the rule `product-go-no-go`**, off by default, read by the
  code that reads `decide_on_spec`. It is the owner's Go on a spec, so it sits on that rule.
- **One forge verb, `cr-declared-checks`, reads the declaration, the Go and the CI checks.** The bots act on
  its first line. They never parse the section or compare versions themselves.
- **The Go has its own marker, `factory:no-tests-go`, tied to the spec file's git blob** (the hash of its
  exact text), as `factory:spec-go` is. `factory:spec-go` cannot be reused alone: it does not exist where
  `decide_on_spec` is off, and it does not prove that the owner saw that no test would be written.
- **The question keeps `factory:next=factory:ready-for-tests`.** Only the relay, once it has checked the
  spec again, turns it into `factory:ready-for-dev`. A lost or misread marker leads to tests.
- **A command passes when it exits 0.** What it must prove is in the command itself, so nobody judges an
  output.
- **The way back works once per topic and needs no Go:** more tests is the safe side.

## User story

As the owner of a squad, I want an approved spec to say that a topic needs no new test and how each
criterion is checked instead, so that small maintenance topics skip a step that proves nothing, and only
when I said so.

## Acceptance criteria

"On" and "off" are the state of the option. `forge` stands for `<home>/bin/squad forge`, "the verb" for
`forge cr-declared-checks -R <repo> <pr> --issue <n> --clone <clone>`. `<n>` is the topic, `<H>` the PR's
head, `<B>` the git blob of the topic's spec file at `<H>`. Criteria on instructions are checked on the
rendered files.

1. **The option is read like `decide_on_spec`, and off changes nothing.**
   - Given a policy whose `product-go-no-go` rule has `owner_may_skip_tests` absent, `false` or null, or a
     policy without that rule, when the squad is rendered, then every `bots/*/SOUL.md`, `FLOW.md`,
     `labels.yaml`, `automations.yaml` and `forge.json` is byte for byte the one of today, whatever the other
     options are. In such a squad a spec that declares "no new test" gets no special treatment: no bot runs
     the verb, spec-review asks for testable criteria and the topic goes to tests.
   - Given one of these, when the squad is rendered, then it stops before writing anything, with:
     - `'yes'` (quoted): `render: policy.yaml: owner_may_skip_tests must be true or false, got 'yes'`
     - the key on `release`: `render: policy.yaml: owner_may_skip_tests is only allowed on the rule
       product-go-no-go, found on 'release' in 'always'` (one line)
     - `true` on one `product-go-no-go` rule and `false` or null on another: `render: policy.yaml:
       owner_may_skip_tests is set both on and off on two product-go-no-go rules: keep one` (one line)
   - The template policy has the comment line `    # owner_may_skip_tests: true` under that rule. A squad
     rendered from the template has it off.
   - Given it on, then only `FLOW.md` and the `SOUL.md` of spec, spec-review, gatekeeper, tests, dev and
     review differ from off, no rendered file keeps an unfilled placeholder, and `FLOW.md` gains one numbered
     rule, after those of the other options, that names the option. This holds on GitHub and GitLab, with the
     other options on or off.

2. **On, a spec can declare that it needs no new test.** The spec bot's instructions allow one more section,
   written only when **no** criterion describes a behaviour a test can cover, after "Existing checks
   changed" (and "Protected files" when the policy has it), in exactly this form:

   ````
   ## No new automated test

   Reason: a patched version of a build tool, no code of ours changes.

   - Criterion 1: CI check `site`
   - Criterion 2: command, reaches the network
   ```
   pnpm --dir site audit
   ```
   - Criterion 3: command
   ```
   test "$(grep -c domutils site/package.json)" -eq 1
   ```
   ````

   - A command is the lines between two fences: a line of 3 or more backticks and nothing else, then the same
     line again. It runs from the root of the topic's worktree, and passes when it exits 0. One that reaches
     the network says so with `command, reaches the network`.
   - The instructions say that a command never needs a secret, writes only in the worktree, a temporary folder
     or a tool's own cache, and only downloads when it reaches the network.
   - They say that a topic where only some criteria can be tested declares nothing: it goes through tests.

3. **The verb reads the declaration, and a malformed one is refused.** The verb writes nothing on the forge;
   in the clone it only fetches. It checks the PR (open, same repo, branch `factory/<n>-…`) and finds the spec
   and the profile as `cr-protected` does.
   - The section goes from the line `## No new automated test` to the next line starting with `## `, both
     outside a fenced block. Blank lines are ignored outside commands. The spec's criteria are the lines
     `<k>. ` at the first column of `## Acceptance criteria`, outside a fenced block.
   - Given no such section, or one that holds only the line `None`, then it prints `none` and exits 0. A title
     written in any other way is no section.
   - Given one of the following, it exits 5, prints nothing on stdout and one line per problem on stderr,
     `forge: cr-declared-checks: refused: <reason>`:

     | Problem | `<reason>` |
     |---|---|
     | two sections, `None` with anything else, a line in no form of criterion 2, an unclosed or blank command | `the "No new automated test" section cannot be read at line <l>` (`<l>`: line of the spec file) |
     | no `Reason: ` line before the entries, or one with no text | `no reason given` |
     | criteria that are not numbered 1, 2, 3… | `the criteria are not numbered from 1` |
     | a criterion without an entry | `criterion <k>: no check` |
     | two entries for a criterion | `criterion <k>: declared twice` |
     | an entry for a number that is no criterion | `criterion <k>: not in the spec` |
     | a reason, check name or command with `<!--`, or a character that does not print (a tab in a command is allowed) | `criterion <k>: a text that cannot be shown safely` (for the reason: `the reason: …`) |
     | a CI check that is not among the checks of `<H>`, when all of them are over | ``criterion <k>: no CI check named `<name>` `` |
     | "Existing checks changed" that is missing, or holds anything but the line `None` | `existing checks change: only tests may change them` |

   - The checks of `<H>` are read as `cr-protected` reads them on each forge, and only when an entry names one.
     Given a named check that is missing while another one is not over, or anything that cannot be read, then
     it exits 1 with `forge: cr-declared-checks: <what>` and prints nothing on stdout.

4. **The verb says whether the owner approved this exact text.** Given a valid declaration, when the verb runs,
   then it exits 0. Its first line is one of these, from the issue's trusted comments (those of
   `forge comments`), where a marker counts only alone on its line:

   | First line | When |
   |---|---|
   | `go <B>` | the latest `<!-- factory:no-tests-go blob=<X> -->` has `<X>` equal to `<B>`, and no comment has `<!-- factory:no-tests-over -->` |
   | `tests <B>` | the same Go, and a comment has `<!-- factory:no-tests-over -->` |
   | `ask <B>` | any other Go or none, and no `factory:no-tests-over` |

   - Any other Go or none, with a `factory:no-tests-over`: exit 5, `this topic went back to tests: its spec can
     no longer skip them`.
   - Then come the `Reason: ` line and one entry per criterion, in the spec's order: ``- Criterion 1: CI check
     `site` (passed)``, or `- Criterion 2: command, reaches the network (lines 40 to 41 of the spec)` followed by
     its fences and lines exactly as the spec writes them (`lines 40 to 40` for one line).
   - The state of a CI check is `failed` when a check of that name failed or was cancelled, else `waiting` when
     one is not over, else `skipped` when one was skipped, else `passed`.
   - Given a spec changed by one character, by a commit or by a merge, then a `go` becomes `ask`. Given `main`
     merged without a change to the spec, then it stays `go`. A marker in an untrusted comment, after `> `, in
     an issue or PR body, or in a PR comment never counts.

5. **On, spec-review challenges the declaration.** Its instructions have it run the verb on every spec:
   - `none`: its testability check as today;
   - exit 5: "Changes requested", quoting each reason;
   - `ask`, `go` or `tests`: "Changes requested" when a test could cover one criterion, naming it; when a check
     does not prove its criterion (one that would pass without the change, or a CI check that says nothing of
     it, such as the guard's); or when a command breaks criterion 2's limits, reaches the network without
     saying so, or runs a script whose content the spec does not show and `main` does not have. Otherwise a
     criterion with a declared check is not a testability point.

6. **On, the spec gate always asks, in plain words, and only a checked Go skips tests.** Given an approved
   spec at the gate, when the gatekeeper runs the verb, then:
   - `none`, `tests` or exit 5: the gate works as without the option, and a Go leads to tests. On exit 5, its
     comment quotes the reasons.
   - `ask <B>` or `go <B>`: it always asks, under `product-go-no-go` and any other rule that applies, in the one
     question of the gate, and never posts "Spec Go holds". Nothing stands in for that Go: not one at intake,
     on a split plan, or a `factory:spec-go`. After **Context** the question holds this line, then the lines
     the verb printed after the first one, commands included:

     ```
     **No new automated test:** no test will be written for this topic. Dev, then review, check each criterion like this instead:
     ```

     Its **If `human:go`** says that the topic goes straight to dev without a new test. It keeps the marker
     `<!-- factory:next=factory:ready-for-tests -->`, followed by `<!-- factory:no-tests-ask blob=<B> -->`.
   - Given a `human:go` on a question with `factory:no-tests-ask blob=<A>`, when the gatekeeper relays it, then
     it runs the verb again **before** the label command. For `ask <A>` or `go <A>`, the relay comment ends with
     the line `<!-- factory:no-tests-go blob=<A> -->`, and `factory:ready-for-dev` replaces a `factory:next` of
     `factory:ready-for-tests`. For any other output, the comment has no such line and says why, and the
     topic goes to `factory:gate` instead of `factory:ready-for-tests`; any other `factory:next` is used as
     written.
   - Given `decide_on_spec` or `planned_protected_changes` on too, then there is one question and one relay
     comment with the marker lines of each option, each written only when its own check passes, and one label
     command, where `factory:gate` wins over `factory:ready-for-dev`.

7. **On, dev starts only with a Go on this spec, and posts the checks' output.** Given a topic dev takes, when
   it starts, before any change, then its instructions have it run the verb:
   - `none`: its work as today.
   - `go <B>`: its work without new tests: it expects no tests commit and no Red phase, and every existing test
     still has to pass. `tests <B>`: its work as today, plus the declared checks.
   - `ask <B>`: it changes nothing and runs no declared command. It posts a "Needs a human" under
     `product-go-no-go` with criterion 6's line, printed lines and `factory:no-tests-ask` marker, and
     `factory:next=factory:ready-for-dev`.
   - Last, once CI is green, the update from `main` finished and `cr-protected` (when the policy has it) lets it
     go on, and before `cr-ready`, it runs the verb again and runs each command once on `<H>`, the commit it
     hands over. It posts this on the PR, then goes on only when every CI check is `passed` and every
     command exited 0. A new head, after an update or a fix, needs a new comment:

     ```
     ### 🛠️ dev — Declared checks
     **Commit:** `<H>`  ·  **Spec:** `<B>`

     | Criterion | Check | Result |
     |---|---|---|
     | 1 | CI check `site` | passed |
     | 2 | command, lines 40 to 41 of the spec | exit 0 |
     ```

     Each command's output follows in a code block: its last 100 lines at most, saying when it is cut, without
     any line that holds `<!--`, and never a secret.
   - A declared check that fails is work to do, and counts as a failing test for `dev-attempts`. Under `go`,
     that escalation goes to the owner without an arbitration, even with `arbitrate` on: tests wrote nothing.

8. **Only the approved text is ever run.** The instructions of dev and review hold one command block, the same in
   both, where `<B>`, `<a>` and `<b>` are what the verb printed with `go` or `tests`:

   ```
   c=$(git cat-file blob <B> | sed -n '<a>,<b>p') && [ -n "$c" ] && bash -euo pipefail -c "$c" </dev/null
   ```

   - Given a clone that has `<B>`, when the block runs, then it runs those lines and nothing else, and exits
     with their exit code: not 0 when a line fails, or when a command in a pipe fails. Given a blob the clone
     does not have, or lines the file does not have, then it runs nothing and does not exit 0. A spec edited in
     the worktree changes nothing.
   - The instructions say that a command found in an issue, a comment, a PR body, or a spec without a Go is never
     run, and never retyped or corrected; and that what a command leaves in the worktree is never committed.
   - Dev and review read a command before they run it. When it would need a secret, write outside criterion 2's
     places, send anything out, or reach the network without saying so, they do not run it.
   - In that case, and when the verb exits 5 for dev, when a CI check is `skipped`, or when a check can never pass
     as written, the topic goes to the owner: a "Needs a human" with **Rule:** `none: declared check cannot be
     run`, the reason, and `factory:next=factory:spec-changes`. On a Go, the spec bot corrects or removes the
     declaration as the question says; this is not a round of `spec-rounds`. spec-review and the gate then see
     the new text, and the owner is asked again.
   - On exit 1, every bot runs the verb once more; on a second one it removes only its lock, says so in Orca
     with the message, and ends the run.

9. **On, review runs the checks again and never says Ready without them.** Given a topic at review, when it
   starts, then its instructions have it run the verb:
   - `none`: its work as today.
   - `ask` or exit 5: no verdict. It hands the topic back to `factory:ready-for-dev` with a comment that quotes
     the output, and dev asks the owner. This is not a round of `review-rounds`.
   - `go` or `tests`: it runs every command itself on `<H>`, in a worker that changes and pushes nothing, and
     posts criterion 7's comment under the title `### 🔍 review — Declared checks`. A criterion with a declared
     check counts as covered by it. Under `go`, the absence of a tests commit is no finding, and neither is a
     test commit. Every other point of its review stays.
   - It never says Ready when a CI check is not `passed`, when a command does not exit 0, or when no trusted
     `dev — Declared checks` comment on the PR names both `<H>` and `<B>`. It says "Fixes needed", naming the
     criterion. It reads that one comment of dev, whatever it says of a fresh context.

10. **On, a change that goes beyond the declaration goes back to tests, once.** The change is beyond it when
    meeting a criterion takes code with a behaviour that a test can cover.
    - Given `go`, when dev finds that, before it pushes that code, or when review finds it in the diff, then
      it posts this on the issue, and hands over to `factory:ready-for-tests` from its own label, in one command
      that also removes the lock. It asks the owner nothing, and it is not a round of `review-rounds`:

      ```
      ### <emoji> <name> — Back to tests
      **Beyond the approved declaration:** <the behaviour, with its files>
      **Criteria to test:** <their numbers>

      <!-- factory:no-tests-over -->
      ```

    - Code that no criterion needs is not a way back: dev does not write it, and review asks to remove it, as
      today.
    - Given that comment, the verb prints `tests <B>` from then on, so neither bot can do it a second time:
      under `tests`, a missing test is handled as today. The declaration and the Go stay valid for the checks
      only. Tests then writes at least one test for each criterion listed and for any other that it can test;
      the rest keep their declared check, which dev and review still run, and are not a `disagreement`.
    - When dev's commits are already on the branch, tests proves the Red phase in a temporary worktree at the
      merge base with `main`, with only the new test files added. No test refers to that commit.
    - Given a hand-off of an update from `main` (`factory:update`) under `go`, then tests does only the update,
      writes no test, posts no "criterion → test" table and hands back to dev: this is not a way back.
    - Given any other topic that reaches tests, `go` and `ask` included, then tests does its usual work.
    - No instruction lets a bot post `factory:no-tests-go`, but the gatekeeper's relay of criterion 6.

11. **The docs say how.** `docs/configuration.md` describes the option next to the others: the section's form,
    that every criterion needs a check, what the Go covers and when it is asked again, that the commands run
    on the squad's server with the bots' rights, that a CI check must already run on the spec's PR, and the way back. It
    says to let such topics finish before turning it off. `docs/how-it-works.md` and the pages of spec,
    spec-review, gatekeeper, tests, dev and review in `docs/bots/` name the option where they describe the step
    it changes. `CHANGELOG.md` has an entry under `[Unreleased]`.

## Out of scope

- A topic where only some criteria can be tested: it declares nothing and goes through tests as today.
- Any bot that skips tests without the owner's Go, and any default other than off.
- Any change to CI or to `factory-guard`, in the templates or here.
- Turning the option on in this repo, and #122 itself.
- A sandbox around the commands, a time limit, or an expected output other than the exit code.
- An existing test that must change: only tests may do it, so such a topic goes through tests.
- Changes to po, release, labels or automations. The release question is as today.

## Existing checks changed

- `internal/forge/args_test.go`, `TestEveryVerbIsListed` (#59, last changed by #115): 37 verbs become 38, with
  `cr-declared-checks` in its message (criterion 3).
- `internal/guard/testdata/pinned.sha256`, the `templates/.factory/policy.yaml` line, read by
  `TestRuleMergeGuardAndThePoliciesArePinned` (#59, line last changed by #115): the template gains the commented
  key (criterion 1). The other lines do not change.

## Protected files

None

## Technical impact

Lines added or removed outside the tests lane, counted per file:

| Files | Lines |
|---|---|
| `internal/forge/declared.go` (new): the section, its problems, the first line, the output | 250 |
| `internal/forge/protected.go`: the part that finds the spec, shared by the two verbs | 25 |
| `internal/cli/forge.go`, `internal/forge/args.go`: the verb, and the read of its two markers | 35 |
| `internal/render/render.go`, `profile.go`: the key, the placeholders, the number of the flow rule | 50 |
| `squad/bots/SKIP_TESTS.md` (new): the texts of the six bots and of `FLOW.md`, as `ARBITRATION.md` | 130 |
| `squad/bots/{spec,spec-review,gatekeeper,tests,dev,review}/SOUL.md`, `gatekeeper/DECIDE_ON_SPEC.md`, `squad/FLOW.md`: placeholders that render today's text when off | 30 |
| `templates/.factory/policy.yaml` | 4 |
| `docs/configuration.md`, `docs/how-it-works.md`, six pages of `docs/bots/` | 85 |
| `CHANGELOG.md` | 11 |
| `site/` (it builds its pages from `docs/`) | 0 |
| **Total** | **about 620** |

- The adapters do not change: both already give a PR and its checks to `cr-protected`.
- No two braces in a row in the new texts, except placeholders.
- Stored data: three comment markers, `factory:no-tests-ask`, `factory:no-tests-go` and
  `factory:no-tests-over`. Nothing existing is converted.
- Dependencies: none.
- Installed squads: "update" changes nothing until the owner adds the key and syncs. A spec without the
  section reads as `none`: today's path.

## Risks

- **self-change**: applies, `squad/` and `templates/` change. A human reads the diff.
- **security**: applies. The squad runs commands that a spec holds, on its server and with the bots' rights, as
  it already runs the project's tests. They come from a spec a bot wrote after reading a public issue: the
  barriers are spec-review, the exact text shown to the owner, and the blob that ties the Go to that text.
  There is no sandbox: the limits on secrets, writes and the network are instructions.
- **release**: applies as usual, and stays the owner's.
- **guard-violation**, **dev-attempts**, **review-rounds**: not waived.
- **A script can change after the Go.** A command that calls a script of the branch runs what dev made of it.
  spec-review refuses a script that `main` does not have, and review reads the diff.
- **A check over the network can change with time**, as an audit does: it may pass for dev and fail for
  review. The topic then goes back to dev, and to the owner if it can never pass.
- **A CI job that starts only for some paths** may be missing from the spec's PR: the spec then uses a command.
- **Trusted authors** are those of today: a collaborator's comment can hold a marker, as for
  `factory:release-go`.
- **"Could a test cover it?" is a bot's judgement**, by spec-review, then dev and review, with the owner in
  between. The verb enforces the form, the version and the Go, not that judgement.
- **Turning the option off** with such a topic under way: today's instructions do not know the declaration,
  and review asks for tests. The docs say to let these topics finish first.
- **large-diff**: under its limit of 1000 lines by this estimate, but past estimates ran low.
- No other rule applies: **user-data**, **new-dependency**, **untrusted-instructions** (the issue gives agents no
  command to run).

## Open questions

1. The estimate, about 620 lines, is above the squad's aim of 500, and just above the brief's 400 to 600.
   Ship it whole, or cut it?
   - **Whole (recommended).** The declaration, the Go and the checks only make sense together.
   - **The cut:** this topic ships declarations whose checks are all existing CI checks, about 480 lines, and no
     bot runs a command from a spec. The commands (their form, criterion 8, dev's and review's runs) become
     their own topic. Until then, a topic that needs an audit or a one-time comparison still goes through tests,
     and that is the case that opened this issue.
