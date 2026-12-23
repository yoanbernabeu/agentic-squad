# Spec #77: several release Go at once ship one after the other, and the Go holds when only main came in

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/77. Human decision: **Go**, given by
Yoan in Orca, [relayed by po](https://github.com/yoanbernabeu/agentic-squad/issues/77#issuecomment-7904114107)
and applied by the gatekeeper. The topic stays **one topic** (not split). The brief's questions
got no answer with the Go: the two about the `release` rule and re-frozen fixtures are carried
below as **Open questions**. This spec is written for the conservative answer to the second one
(any change to the topic's own diff, a re-frozen fixture included, needs a new Go) and says
which criteria change otherwise.

How the code works today (checked on `origin/main` at `d487ebe`, v0.23.0):

- `squad/bots/release/SOUL.md` takes its topic with
  `issue-taken --any factory:ready-to-release --without factory:blocked,factory:human-owned`.
  `issue-take` (the precheck) takes the **lowest issue number** that is free, so release works in
  issue order, not in the order of the Go. Step 1 says: "the linked PR is ready (not a draft), CI
  is green and it is mergeable. Otherwise, escalate without merging anything." Step 2 merges
  with `cr-merge`.
- No forge verb reports mergeability or the PR's head commit: `cr-view` prints
  `number,title,body,author,labels,state,headRefName,isDraft` on GitHub, and the same keys on
  GitLab (`forge_gitlab.py` `do_cr_view`). The forge's "not mergeable" is only seen when
  `cr-merge` fails.
- `squad/bots/gatekeeper/SOUL.md` "After review": the `process` and `size` rules, then
  **always** the `release` rule → escalate with `factory:next=factory:ready-to-release`. Input 2
  relays a `human:go` by adding the `next` label. Nothing records which commit the Go was given
  on.
- `squad/bots/review/SOUL.md` has four numbered checks; check 2 holds the
  `**Re-frozen fixtures:**` paragraph of #60. Review reads the PR with `cr-diff` and `cr-checks`
  and starts Orca workers that change and push nothing.
- The update from `main` of #60 (PR #68) is the `## Update from main` section of
  `squad/bots/tests/SOUL.md` and `squad/bots/dev/SOUL.md`, and the rule of `squad/FLOW.md` that
  starts "**A topic branch follows `{{release_branch}}` by a merge**". `squad/FLOW.md` has two
  rules numbered 7 today (the #71 `factory:human-owned` rule and this one). Dev runs the update
  in its step 2, "once your code is committed and pushed, before you wait for CI", and whenever
  `git merge-base --is-ancestor origin/{{release_branch}} HEAD` fails. The hand-off counter
  counts trusted markers starting `<!-- factory:update main=<M>`.
- `forge.py comments` prints each trusted comment as
  `--- comment <id> by @<login> (<association>) at <created_at>` then its URL, on GitHub
  (`comments.py`) and on GitLab (`do_comments`, from the note's `created_at`).
- Policy (`.factory/policy.yaml`): `release` "before any merge to the release branch followed by a
  release tag"; `self-change`; `open-questions`; `guard-violation`; `disagreement`; `dev-attempts`;
  `review-rounds`; `large-diff`.
- Evidence (trusted comments of #61 and #67, 2026-12-21): after the Go, release escalated #61
  ("PR #65 not mergeable") and #67 (**Rule:** `none: PR not mergeable after the release Go`),
  while #35 shipped first.
- Tried in a throwaway repo (git 2.43.0): the `-U3` diff of a topic against its merge-base, with
  the `index` lines dropped and every hunk header reduced to `@@`, is byte-identical before and
  after a merge of a `main` that changed a line of the same file more than 3 lines away from the
  topic's lines; it differs as soon as a later topic commit moves the topic's added line elsewhere
  in the file (the context lines show where it sits), and when `main` changes a line within 3
  lines of the topic's. That is the comparison of criterion 11.

## User story

As the owner of a squad, I want to give several release Go at once and have release ship them
one after the other, in the order of my Go, bringing each topic up to date with `main` on its
own and keeping my Go when a recorded, mechanical check shows that only `main` came in, so that
I am asked again only when what I approved changed.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, network-free: greps on the source instructions
and on their render (the example profile, and a GitLab profile where said), runs of `forge.py`
against a fake `gh` and a fake `glab` that record their calls (as `tests/forge_helper.sh` and
`tests/gitlab_backend.sh` do), and scripted git scenarios in throwaway repos under `$TMP`. No
check reads the kit's history or `origin/main` (#37; criterion 22).

Words used below:

- **`H`**: the head commit of the topic's PR branch, a full 40-character SHA.
- **The approved commit `A`**: the `head=` of the latest trusted `factory:release-go` marker on
  the topic's issue (criterion 2).
- **A Go time**: the `created_at` printed by `forge.py comments` for the comment holding that
  marker.
- **The release queue**: the lines `release-queue` prints (criterion 3), first line first. Its
  first line is **the head of the queue**.
- **Covered**: `H` is covered when `H` equals `A`, or when the issue holds a trusted
  `<!-- factory:release-holds approved=<A> head=<H> -->` posted after the comment that holds the
  latest `factory:release-go` marker.
- **Markers**: a marker is a line that is exactly the marker text, whitespace around it aside,
  in a trusted comment (read with `forge.py comments`), as `marker_line` in `squad/forge.py`
  reads markers today.

### Recording the Go

1. **The ask records the commit.** Given `squad/bots/gatekeeper/SOUL.md`, "After review", when the
   gatekeeper escalates under the `release` rule (with or without other rules), then it first
   reads `H` with `git -C {{clone}} ls-remote origin refs/heads/<branch>` (the first field of
   the one line printed; `<branch>` is the `headRefName` of `cr-view`), a read that changes
   nothing in the clone, and the escalation comment holds the line `**Commit:** \`<H>\`` after
   **Context**, and the marker `<!-- factory:release-ask head=<H> -->` after the `factory:next`
   marker. If the command does not print exactly one line whose first field is 40 lowercase hex
   characters, the gatekeeper escalates under `release` without that line and marker and says
   in **Context** that the commit could not be read. Checks: the source SOUL holds
   `ls-remote origin refs/heads/<branch>`, `**Commit:**` and `<!-- factory:release-ask head=`;
   the rendered SOUL holds them with no `{{`; scenario: the command extracted from the rendered
   SOUL (with `{{clone}}` replaced by a throwaway clone whose `origin` has a branch
   `factory/1-a`) prints one line whose first field is that branch's head SHA.

2. **The Go records the commit, on the issue and on the PR.** Given the gatekeeper SOUL,
   Input 2, `human:go`, when the last escalation holds `<!-- factory:next=factory:ready-to-release -->`
   and `<!-- factory:release-ask head=<A> -->`, then the relay comment ("Human decision: Go ✅,
   starting …") ends with the line `<!-- factory:release-go head=<A> -->`, and the gatekeeper
   posts on the PR, with `forge.py comment-create -R {{repo}} pr <pr> --body-file <file>`:
   ```
   ### 🛡️ gatekeeper — Release Go recorded
   {{owner}}'s release Go was given on commit `<A>` (<link to the relay comment>). Release merges this commit, or a later one only when review's "Release Go check" shows that only `main` came in.
   ```
   When the last escalation holds no `factory:release-ask` marker (an escalation of release
   itself, or one posted before this change), the relay adds no `factory:release-go` marker and
   posts no PR comment; an earlier `factory:release-go` marker stays the one that counts. Checks:
   the source SOUL holds `<!-- factory:release-go head=`, `### 🛡️ gatekeeper — Release Go recorded`
   and the sentence above with `{{owner}}`; rendered with the example profile, the sentence
   names the profile's owner and no `{{` is left.

### The release queue

3. **A new forge verb, `release-queue`.** Given `squad/forge.py`, then its usage header lists
   `release-queue  -R <repo> --steps <labels> --without <labels>` and describes it, and the verb
   is in its verb table: `--steps` and `--without` are required, take a `<labels>` list, and
   follow the grammar of the other verbs (a missing option, an extra argument or a value
   starting with `-` is a usage error, exit 2, with no forge call). It only reads. It lists the
   open issues (the reads of `issue-list`) that carry at least one `--steps` label and none of
   the `--without` labels, and never one carrying `factory:human-owned` (any letter case),
   whatever `--without` says. For each, in ascending number, it reads the trusted comments (the
   reads of `comments … issue <n>`) and keeps the latest comment holding a marker
   `<!-- factory:release-go head=<h> -->` where `<h>` is 40 lowercase hex characters. It prints
   one line per issue holding one, `#<n> <time> <h> <label>`: `<time>` that comment's
   `created_at` written `YYYY-MM-DDTHH:MM:SSZ` (UTC, fractions of a second dropped), `<label>`
   the first label of `--steps`, in `--steps` order, that the issue carries. Lines are sorted by
   `<time>`, then by `<n>`, ascending. Exit 0 when at least one line is printed; 4 when none; 1
   when a read fails (nothing printed on stdout); 3 on a config error.

4. **`release-queue` on GitHub, with a fake `gh`.** Given a fake `gh` answering for open issues
   #78 (`factory:ready-to-release`), #80 (`factory:ready-to-release`), #81
   (`factory:ready-for-dev`), #82 (`factory:ready-to-release`, `factory:needs-human`), #83
   (`factory:ready-to-release`, `factory:human-owned`), #84 (`factory:ready-to-release`, no
   marker), #85 (`factory:in-review`, a marker in an untrusted comment only), #86
   (`factory:gate`, a marker whose `head=` has 39 characters), #87 (`factory:ready-to-release`,
   two trusted markers, the later one at `10:20:00Z`), #88 (`factory:ready-to-release`, the
   marker inside a longer line), and Go times #80 `10:00:00Z`, #78 `10:05:00Z`, #81 `10:05:00Z`,
   #82 `09:00:00Z`, #83 `09:00:00Z`, when
   `forge.py release-queue -R o/r --steps factory:ready-to-release,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:gate --without factory:needs-human,factory:blocked`
   runs, then it exits 0 and prints exactly, in this order:
   `#80 <day>T10:00:00Z <h80> factory:ready-to-release`,
   `#78 <day>T10:05:00Z <h78> factory:ready-to-release`,
   `#81 <day>T10:05:00Z <h81> factory:ready-for-dev`,
   `#87 <day>T10:20:00Z <h87-later> factory:ready-to-release`
   (Go order over issue age; a tie broken by the lower number; the latest marker of #87 counts;
   #82 left out by `--without`, #83 always; #84, #85, #86, #88 hold no valid trusted marker).
   The fake `gh` records no call that writes. With no issue holding a marker, it exits 4 and
   prints nothing; when the comments of one issue cannot be read, it exits 1 and prints nothing
   on stdout.

5. **`release-queue` on GitLab, with a fake `glab`.** Given a GitLab `forge.json` and a fake
   `glab` answering the same issues as criterion 4 (iids, labels, and notes whose
   `created_at` carry milliseconds, for example `2026-12-21T10:00:00.123Z`), when the same
   command runs, then it prints the same four lines, byte for byte, as on GitHub, calls only
   `glab api` and never `gh`, and keeps the exit codes of criterion 4. Trusted notes are those
   `do_comments` keeps today; a system note is never read as a marker.

6. **Release works on the head of the queue only.** Given `squad/bots/release/SOUL.md`, then a
   new section `## One release at a time` sits after `## My work` and runs before step 1 for the
   topic `<t>` that `issue-taken` gave. It holds the literal command
   `python3 {{squad_home}}/forge.py release-queue -R {{repo}} --steps factory:ready-to-release,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:gate --without factory:needs-human,factory:blocked`
   and these cases, the first that applies:
   1. `<t>` carries `factory:needs-human` (read with `issue-view`): remove only the lock,
      `python3 {{squad_home}}/forge.py issue-labels -R {{repo}} <t> --remove factory:in-progress`,
      with no comment, and go on with the queue instead of ending the run: exit 1 → say so in
      Orca as in case 2 and end the run; exit 4 → end the run; otherwise the first line is
      another topic (`--without` leaves `<t>` out), handled by case 5 or 6, whose "remove the
      lock of `<t>`" is then already done.
   2. Exit 1: remove the lock of `<t>` the same way, say so in Orca quoting the forge's message,
      and end the run.
   3. Exit 4, or `<t>` holds no trusted `factory:release-go` marker: `<t>` is handled by steps
      1 to 7 as before this change, with no queue (a Go given before this change).
   4. The first line is `#<t>`: go on with step 1 for `<t>`.
   5. The first line is `#<h>` with `<h>` ≠ `<t>` and label `factory:ready-to-release`: claim it,
      `python3 {{squad_home}}/forge.py issue-claim -R {{repo}} <h> --with factory:ready-to-release --without factory:blocked,factory:needs-human --lock factory:in-progress`.
      Exit 0: remove the lock of `<t>` and go on with step 1 for `<h>`. Exit 4: remove the lock
      of `<t>` and end the run. Exit 1: as case 2.
   6. Otherwise (`<h>` is on its way back through tests, dev, review or the gate): remove the
      lock of `<t>`; when `<t>` holds no trusted `<!-- factory:release-wait behind=<h> -->`
      marker for this `<h>` after its latest `factory:release-go` marker, post on `<t>`
      `### 🚀 release — Waiting for #<h>` ("#<h> had its release Go first; this topic is
      released after it") ending with that marker; end the run.

   Checks: the section, its command and its claim command are in the source SOUL and in the
   example render (no `{{`); the six cases appear in that order; the release SOUL's
   `issue-taken` line is unchanged. Scenario with the fake `gh` of criterion 4: the first line
   printed is `#80` although release's precheck would take #78 (the lowest number). Scenario
   (case 1): `<t>` = #78 carrying `factory:needs-human`, head #80 `factory:ready-to-release`:
   release removes #78's lock and claims #80 with case 5's `issue-claim` command (the fake `gh`
   records that claim).

7. **A topic not up to date, or not covered, goes back to the update instead of the owner.**
   Given the release SOUL, then step 1 reads: the linked PR is ready (not a draft); in an Orca
   worker on the topic's branch that changes and pushes nothing, after `git fetch origin`,
   `H` is `git rev-parse origin/<branch>` and `M` is `git rev-parse origin/{{release_branch}}`.
   When `git merge-base --is-ancestor origin/{{release_branch}} <H>` fails (the branch is behind
   `main`, whether or not it conflicts), or `H` is not covered, release does not merge and does
   not escalate. It comments on the issue:
   ```
   ### 🚀 release — Update from main before release
   <`main` at `<M7>` is not in the branch | the branch head `<H7>` is not the approved commit `<A7>` and no "Release Go holds" names it>: back to dev for the update from main, then CI, review and the gate. Your Go is kept if only `main` comes in.

   <!-- factory:release-update main=<M> head=<H> -->
   ```
   then `python3 {{squad_home}}/forge.py issue-labels -R {{repo}} <n> --remove factory:ready-to-release,factory:in-progress --add factory:ready-for-dev`,
   and ends the run. `<M7>`, `<H7>`, `<A7>` are the first 7 characters. Checks: the SOUL holds
   the heading, `<!-- factory:release-update main=`, that `issue-labels` command and
   `git merge-base --is-ancestor origin/{{release_branch}} <H>`; it no longer holds "CI is green
   and it is mergeable. Otherwise, escalate without merging anything." Scenario: in a
   throwaway repo, the is-ancestor test extracted from the rendered SOUL exits 1 on a topic head
   when `main` has a commit the head lacks (with and without a conflicting change), and 0 once
   `main` is merged into the head.

8. **Merging: covered, up to date, CI green, nothing else.** Given the release SOUL, then step 1
   goes on, for a head that is up to date and covered: CI must be green
   (`python3 {{squad_home}}/forge.py cr-checks -R {{repo}} <pr>` exits 0). CI red or pending:
   no merge; escalate as today (`none: CI not green`). Step 2 merges with `cr-merge` as today;
   when `cr-merge` fails although the branch is up to date (the forge refuses it), release
   escalates with **Rule:** `none: PR not mergeable`, as today. The SOUL says release never
   merges a head that is not covered, never merges on a CI that is not green, and still holds
   "**What I don't do:** merge without `human:go`" unchanged. Checks: greps of those texts in
   the source and in the render.

9. **The release marker is not a hand-off.** Given the dev and tests SOULs and the release
   SOUL, then `<!-- factory:release-update main=` never starts with `<!-- factory:update main=`,
   so the #60 hand-off counter (criterion 8 of #60) never counts it, and the 2 hand-off limit is
   unchanged. Checks: the string test; the dev and tests SOULs still hold
   `<!-- factory:update main=` and `handoff=` and the sentence of the limit with `2`.

10. **Dev's entry from release.** Given `squad/bots/dev/SOUL.md`, then its step 1 or its
    `## Update from main` section says: when the latest trusted comment on the issue is a
    `### 🚀 release — Update from main before release`, there are no review fixes; dev runs step
    2 (the update of "Update from main" runs even with no code commit of its own, since the
    branch is behind), changes code only if a test fails after the update, waits for CI, and
    goes on with step 4 (`factory:in-review`). Conflicts and hand-offs follow #60 unchanged.
    Checks: the dev SOUL holds `### 🚀 release — Update from main before release` and
    `factory:in-review` in that paragraph.

### The proof that only main came in

11. **A mechanical comparison.** Given `squad/bots/review/SOUL.md`, then it holds this fenced
    block (a `sh` block, with `<A>` and `<H>` as written), which review runs in an Orca worker on
    the topic's branch after `git fetch origin`, changing and pushing nothing:
    ```sh
    fp() { git diff --no-ext-diff --no-textconv --no-color --no-renames --binary --full-index -U3 "$1" "$2" -- ":(literal)$3" | sed -E -e '/^index /d' -e 's/^@@ -[0-9]+(,[0-9]+)? \+[0-9]+(,[0-9]+)? @@.*$/@@/' | sha256sum | cut -c1-64; }
    B=$(git merge-base <A> origin/{{release_branch}}); N=$(git merge-base <H> origin/{{release_branch}})
    { git diff --name-only --no-renames "$B" <A>; git diff --name-only --no-renames "$N" <H>; } | LC_ALL=C sort -u | while IFS= read -r f; do
      a=-; git diff --quiet --no-renames "$B" <A> -- ":(literal)$f" || a=$(fp "$B" <A> "$f")
      h=-; git diff --quiet --no-renames "$N" <H> -- ":(literal)$f" || h=$(fp "$N" <H> "$f")
      printf '%s %s %s\n' "$a" "$h" "$f"
    done
    ```
    It prints one line per file of either topic diff: the approved fingerprint, the current
    one (`-` when the file is not in that diff), the path. The 3 context lines keep where each
    topic line sits; the hunk line numbers are dropped, so lines only shifted by `main` compare
    equal. **Only `main` came in** when `<A>` is
    an ancestor of `<H>` and every line has its two fingerprints equal; otherwise the topic's own
    changes **differ**, in the files whose two fingerprints differ. Scenarios, in a throwaway
    repo, with the block extracted from the rendered review SOUL (`origin/main` the moved `main`):
    (a) `main` changes lines of a file the topic changes, each more than 3 lines away from every
    topic line, adds lines above the topic's (shifting them), and changes other files: every
    line equal; (b) `main` and the topic change the same line, resolved in the merge: that file
    differs, the others equal; (c) one more topic commit after the update changes a file: that
    file differs; (d) a whitespace-only change to a topic line: differs; (e) a mode change
    (`chmod +x`) the topic adds after the Go: differs; (f) a file the topic deletes, untouched by
    `main`: equal; (g) a binary file the topic adds, untouched by `main`: equal; (h) a path with
    a space and a `*`: one line, read literally; (i) `<H>` equal to `<A>` with `main` unmoved:
    every line equal; (j) a rename by the topic is two lines (deleted, added), and equal when
    only `main` came in; (k) `<A>` not an ancestor of `<H>`: differs, whatever the lines say;
    (l) the same added line moved elsewhere in the same file by a later topic commit: that file
    differs; (m) `main` changes a line within 3 lines of a topic line: that file differs (stricter
    than needed; it only means a new Go).

12. **Review records the check on the PR.** Given the review SOUL, then a paragraph starting
    `**Release Go check:**` sits after the four numbered checks (their titles and order
    unchanged) and says: when the issue holds a trusted `factory:release-go` marker, review runs
    the block of criterion 11 with `<A>` the approved commit and `<H>` the PR head, and posts on
    the PR, before its verdict:
    ```
    ### 🔍 review — Release Go check
    **Approved:** `<A>` (on `main` at `<B>`)  ·  **Now:** `<H>` (on `main` at `<N>`)
    **Result:** only `main` came in | the topic's own changes differ in <k> file(s): <files> | the approved commit is not in the branch history

    | File | Approved | Now | Same |
    |---|---|---|---|
    | `<path>` | `<12 first characters, or ->` | `<12 first characters, or ->` | yes/no |

    <!-- factory:release-check approved=<A> base=<B> head=<H> main=<N> result=<same|differs> -->
    ```
    The check never changes the verdict (Ready or Fixes needed): it informs the gatekeeper. The
    issue summary of the verdict names the result. Checks: the source SOUL holds the heading,
    the table header line and `<!-- factory:release-check approved=`; the #37 checks on review
    check 2 still pass.

### The Go holds, or a new Go is asked

13. **The gatekeeper keeps the Go only on a proof for the current head.** Given the gatekeeper
    SOUL, "After review", then its sentence keeps, word for word, "then **always** the `release`
    rule → escalate" (required by the `policy-rules` row of `tests/guardrails/check.py:49`, #63,
    as ``(T, "then **always** the `release` rule → escalate")``, and mutated by target 5 of
    `tests/guardrails/mutate.py:22`, which looks for "then **always** the `release` rule"), and
    adds right after it the "Go holds" case as a stated exception. After the `process` and `size`
    rules:
    - The issue holds no trusted `factory:release-go` marker: escalate under `release` as today,
      with criterion 1.
    - It holds one (approved `A`), and all of these hold: `H` (read as in criterion 1) has a
      trusted `factory:release-check` marker on the PR with `approved=<A>`, `head=<H>` and
      `result=same`; `cr-checks` exits 0; no `process` or `size` rule applies. Then **the Go
      holds**: no escalation. The gatekeeper posts on the PR and on the issue
      `### 🛡️ gatekeeper — Release Go holds`: "The Go given on `<A>` holds for `<H>`: only
      `main` came in (<link to review's check>)."; the issue comment ends with
      `<!-- factory:release-holds approved=<A> head=<H> -->`; then
      `python3 {{squad_home}}/forge.py issue-labels -R {{repo}} <n> --remove factory:gate,factory:in-progress --add factory:ready-to-release`.
    - Otherwise: escalate under `release` (and any other rule that applies), with criterion 1's
      line and marker for `H`, and the **Question:** "Release Go for #<n>? The Go given on
      `<A7>` does not hold for `<H7>`: <reason>." where `<reason>` is "the topic's own changes
      differ in <files>" (from the check, files in backticks), "no release Go check names this
      commit", "the approved commit is not in the branch history", or "CI is not green".
      **Context** links review's check. **If `human:go`:** "the Go is recorded on `<H>` and the
      topic goes to release". **If `human:no-go`:** "the topic and its PR are closed as not
      planned". Marker `<!-- factory:next=factory:ready-to-release -->`.

    Checks: the SOUL holds the three cases, `### 🛡️ gatekeeper — Release Go holds`,
    `<!-- factory:release-holds approved=`, that `issue-labels` command, the Question with its
    placeholders, and the four reasons; the SOUL still holds "then **always** the `release` rule
    → escalate" word for word, followed by the exception, so `tests/guardrails.sh` passes
    unchanged (criterion 21).

14. **A re-frozen fixture alone needs a new Go.** Given criterion 11 and the conservative answer
    to open question 2, then a fixture re-frozen by tests during the update (#60) is a file of
    the topic's own diff like any other: when its content differs from the approved one, the
    result is `differs` and criterion 13 asks for a new Go naming the fixture. The review SOUL
    says so in the `**Release Go check:**` paragraph. Scenario (criterion 11's block): a topic
    whose fixture `tests/fixtures/f.txt` records `src/b.sh`, a file the topic does not change;
    `main` changes `src/b.sh`; tests
    re-freezes `f.txt` after the merge: `f.txt` differs, every other file equal.

15. **A new Go re-records the commit and takes its turn.** Given criteria 2 and 3, when the
    owner answers Go to an escalation of criterion 13, then the relay posts a new
    `factory:release-go head=<H>` marker (criterion 2), `<H>` becomes the approved commit, and
    the topic's Go time is that relay's time: it is released after the topics whose Go came
    before. Scenario with the fake `gh` of criterion 4: #80 gets a second marker at `10:30:00Z`
    → the queue prints #78, #81, #87, then #80.

16. **A topic waiting for a human leaves the queue and comes back at its Go time.** Given the
    `--without factory:needs-human` of criterion 6's command, when the head of the queue is
    escalated (a #60 conflict in `specs/` or a protected path, an update not finished after 2
    hand-offs, a fixture that is not re-freezable, `guard-violation`, `dev-attempts`,
    `review-rounds`, criterion 13, or a release escalation), then it leaves the queue and the
    next topic in Go order is released; when the owner's answer removes `factory:needs-human`
    and no new `factory:release-go` marker is posted, it comes back with its earlier Go time.
    Scenario with the fake `gh`: #80 with `factory:needs-human` → the first line is #78; the
    label removed → #80 first again.

17. **A topic whose update fails twice.** Given a head of the queue sent back by criterion 7
    whose update needs a third hand-off, then the #60 escalation `none: update from main not
    finished after 2 hand-offs` applies unchanged (same texts, same markers), and criterion 16
    applies. Checks: the #60 texts in the dev and tests SOULs are unchanged (the existing #60
    checks keep passing).

18. **Red CI after the update.** Given a topic sent back by criterion 7 whose CI is red after
    the merge of `main`, then dev's step 3 (`dev-attempts`) applies as today; a code change dev
    makes to turn CI green is a change to the topic's own diff, so criterion 13 asks for a new
    Go; nothing merges while CI is not green (criterion 8, and criterion 13's `cr-checks`). The
    release SOUL and the gatekeeper SOUL each say "never" merge, or keep the Go, on a CI that is
    not green. Checks: greps.

19. **The same on GitHub and GitLab.** Given the release, gatekeeper, review and dev SOULs, then
    every forge action this topic adds goes through `python3 {{squad_home}}/forge.py`
    (`release-queue`, `issue-claim`, `issue-labels`, `issue-view`, `comments`,
    `comment-create`, `cr-view`, `cr-checks`, `cr-merge`), the others are `git` commands, and no
    added line calls `gh`, `glab` or the API. Rendered with a GitLab profile (as
    `tests/gitlab_backend.sh` renders one), the four SOULs hold the same commands, with "merge
    request" where the profile's forge terms say so, and no `{{`. Criterion 5 covers the verb.

### Flow, docs and what does not change

20. **FLOW and docs.** Given `squad/FLOW.md`, then "The rules of the game" ends with a new rule,
    numbered 8, saying that release ships one topic at a time in the order of the owner's Go;
    that a topic behind `{{release_branch}}` goes back to dev for the update instead of to the
    owner; and that the Go holds only when review's recorded check shows that the topic's own
    changes are the approved ones and CI is green, otherwise the owner is asked again, naming
    what differs. Given `docs/bots/release.md`, `docs/bots/gatekeeper.md`,
    `docs/bots/review.md` and `docs/bots/dev.md`, then each says the same for its role in "What
    it does"; the release "Asks you" line no longer says "when the PR is not ready to merge" for
    a branch that is only behind `main`; the gatekeeper's "always before a release" becomes
    "before a release, and again when the topic's own changes differ from the ones you
    approved". The #60 AC15 phrases of `docs/bots/dev.md` stay. Rendered with the example
    profile, `FLOW.md` holds the rule with `main` and no `{{`.

21. **What does not change.** `squad/labels.yaml` gains no label; the policies, `.github/`,
    `.factory/` and `templates/.factory/` are not touched; `factory-guard` is not touched; the
    #60 update (lanes, the 2 hand-off limit, conflicts in `specs/` or a protected path, the
    re-freeze rules) is unchanged but for dev's entry of criterion 10; no command added by this
    topic rebases, squashes or force-pushes; the guardrail checks of `tests/guardrails.sh` pass
    unchanged (they are never refreshed). Every existing check keeps passing, with the changes
    listed in "Existing checks changed".

22. **The new tests pass the #37 scan as it is.** Given the new test file(s) under `tests/`
    outside `tests/fixtures/`, then no code line matches the #37 AC4 pattern (`NPS_PAT` of
    `tests/no_past_state.sh`): strings such as `merge-base` and `origin/main` (criteria 7 and 11)
    are built from split pieces or read from the rendered SOULs, as #60 criterion 19 does, and no
    line runs git on the kit. `tests/no_past_state.sh` is unchanged.

## Out of scope

- What needs a human: conflicts in `specs/` or a protected path, a changed check, the 2 hand-off
  limit of #60, every policy rule. All stay as they are.
- Rebases, squashes, force-pushes of a topic branch; the merge method of `cr-merge`.
- The update step of #60 itself, beyond dev's entry from release (criterion 10).
- Forge merge queues, auto-merge, branch protection settings.
- Editing `.github/`, `.factory/` (the `release` rule's wording included: see open question 1),
  `templates/.factory/`, or the squad's installed copy.
- Pinning the head commit in `cr-merge` (see Risks).
- A new label; excluding `factory:needs-human` from the prechecks (#61).

## Existing checks changed

- `tests/update_from_main.sh`, `#60 AC16 — squad/forge.py gains no verb`, added by #60: its
  `UF_VERBS` list gains `release-queue`, because criterion 3 adds that verb on purpose. The
  check's meaning for #60 (the update needs no verb) is kept by a comment saying the verb comes
  from #77.
- `tests/fixtures/render.before-54/` (SNAPSHOTS.md S1): `bots/{release,gatekeeper,review,dev}/SOUL.md`
  and `FLOW.md`, read by `#54 AC1` and `#54 AC3` in `tests/owner_topic.sh` (#54). Refreshed
  once from this topic's render, with the S1 steps; the other files stay.
- `tests/fixtures/render.before-38.sha256` (S2): the 12 lines of the release, gatekeeper,
  review and dev SOULs in the three profiles, read by `#38 AC1` and `#38 AC22` in
  `tests/agent_per_role.sh` (#38). Refreshed with the S2 steps; the file keeps its 30 lines.
- `tests/fixtures/render.before-35/` (S11): the example's
  `bots/{release,gatekeeper,review,dev}/SOUL.md`, and `FLOW.md` as far as `#35 AC3` in
  `tests/stale_lock.sh` (#35) compares it. Refreshed with the S11 steps, which keep #35's known
  differences.
- `tests/fixtures/45-github-render.{example,template}/`: `bots/{release,gatekeeper,review,dev}/SOUL.md`
  and `FLOW.md`, read by `#45 AC23` in `tests/gitlab_backend.sh` (#45) and, for the dev SOUL,
  by bot-account AC20 in `tests/bot_account.sh` (its COMMON part does not change). Refreshed
  with the SNAPSHOTS.md steps of that fixture, which keep #45's known differences; the frozen
  `forge.py` is kept (no check compares it).

No other existing check changes: the suites that read these SOULs (`tests/lock_before_start.sh`
AC21-AC24 `issue-taken` lines, `tests/no_past_state.sh` review check 2, `tests/update_from_main.sh`
#60 texts, `tests/trailer_placement.sh` AC3, `tests/close_feedback.sh`, `tests/topic_deps.sh`,
`tests/human_owned.sh`, `tests/guardrails.sh`) look for phrases this topic keeps.

## Technical impact

- `squad/bots/release/SOUL.md`: the section `## One release at a time` (criterion 6); step 1
  rewritten (criteria 7, 8); a sentence in step 2 for a failed `cr-merge` (criterion 8).
- `squad/bots/gatekeeper/SOUL.md`: "After review" (criteria 1, 13); Input 2 `human:go` (criterion 2).
- `squad/bots/review/SOUL.md`: the `**Release Go check:**` paragraph and its block (criteria
  11, 12, 14).
- `squad/bots/dev/SOUL.md`: the entry from release (criterion 10). `squad/bots/tests/SOUL.md`:
  unchanged.
- `squad/FLOW.md`: rule 8 (criterion 20). `docs/bots/{release,gatekeeper,review,dev}.md`
  (criterion 20).
- `squad/forge.py`: the verb `release-queue`, its usage text and its verb-table entry, built on
  the reads `issue-list` and `comments` already make, for GitHub; `squad/forge_gitlab.py`: the
  same verb for GitLab (`do_release_queue`), from the issues and notes it already reads
  (criteria 3-5).
- `tests/`: a new `tests/release_queue.sh` sourced by `tests/test.sh`, check names starting
  `#77 ACn`, the fake `gh` and `glab` of criteria 4-5, scenarios in `$TMP`; the fixture
  refreshes and the `UF_VERBS` change of "Existing checks changed". Changing
  `squad/bots/*/SOUL.md` and `squad/FLOW.md` moves the frozen renders
  `tests/fixtures/render.before-*` and `tests/fixtures/45-github-render.*`: these are this
  topic's own changes, refreshed once by the tests role, not an update re-freeze.
- If the merge of `main` into this topic's branch conflicts both in code and in `tests/`, it
  takes the two-step dev-then-tests procedure of #60 (dev's `P` and `D`, then tests' merge of
  `D`).
- Recorded data (comment markers, no stored user data):
  - issue: `<!-- factory:release-ask head=<H> -->` (the gatekeeper's ask),
    `<!-- factory:release-go head=<A> -->` (the relayed Go),
    `<!-- factory:release-holds approved=<A> head=<H> -->` (the Go holds),
    `<!-- factory:release-update main=<M> head=<H> -->` (release sends it back),
    `<!-- factory:release-wait behind=<h> -->` (release waits);
  - PR: `### 🛡️ gatekeeper — Release Go recorded`, `### 🔍 review — Release Go check` with
    `<!-- factory:release-check approved=<A> base=<B> head=<H> main=<N> result=<same|differs> -->`
    and its per-file table, `### 🛡️ gatekeeper — Release Go holds`.
  All SHAs are full 40-character lowercase hex.
- Dependencies: none new (`git`, `sed`, `sha256sum`, `sort` are already used by the squad's
  roles and tests).

## Risks

- **release**: with this topic, the merged commit is no longer always the one the owner saw,
  only one whose own changes are proven identical (criteria 11-13). Whether the rule's text
  covers that is open question 1; until answered, the spec keeps the Go only on the recorded
  proof, and every other case asks again.
- An identical topic diff on a new `main` can still behave differently (a `main` change the
  topic relies on). The CI re-run on the updated head is the only guard: criteria 8, 13 and 18
  keep it mandatory, and the proof does not replace it.
- **self-change**: the PR changes `squad/`; a human reads the diff before release.
- **open-questions**: this spec carries open questions, so the gate escalates it.
- **guard-violation**: unchanged; an update that touches a file out of its lane still turns
  `factory-guard` red.
- **disagreement**, **dev-attempts**, **review-rounds**: unchanged. A topic sent back by
  release adds a round through dev and review; that round is not a review → dev return, so
  `review-rounds` does not count it.
- Ordering: one topic waiting for the owner does not block the others (criterion 16); a topic
  on its way back through dev and review does block them (criterion 6, case 6), so that a merge
  does not move `main` under it again. A slow head delays every later Go; each waiting topic
  costs one short release run per automation interval, and one "Waiting for" comment per head.
- Topics with a Go given before this change carry no `factory:release-go` marker and are handled
  as today, outside the queue (criterion 6, case 3), until they are released.
- Reading `H`: the gatekeeper reads it with `git ls-remote` in the reference clone (criterion 1),
  which only reads; release and review read it in a worker. Between release's check and
  `cr-merge`, `H` could move only if someone pushes to a locked topic; `cr-merge` does not pin
  the head (out of scope), so such a push is not caught there. `main` moving in that window
  (a merge by hand) is not caught either; the queue makes it rare.
- The comparison drops the hunk line numbers, so topic lines only shifted by `main` still
  compare equal (that is the point), and keeps 3 context lines, so a topic line moved within its
  file reads `differs`. The cost: a `main` change within 3 lines of a topic line also reads
  `differs`, which only asks for a new Go. A `main` change farther away that the topic relies on
  is the case CI guards.

## Open questions

1. The `release` policy rule says a human comes "before any merge to the release branch followed
   by a release tag". With this topic, the merged commit is not the approved one, only one
   proven equivalent. Does Yoan's Go cover that as the rule is written, or will Yoan reword the
   rule in `.factory/policy.yaml` himself (no bot may)? If the Go covers it, or Yoan rewords
   it: no criterion changes. If Yoan answers that it does not, and keeps the wording: criterion
   13's "Go holds" case is dropped (the gatekeeper always asks under `release`, with review's
   check linked and the reason "only `main` came in"), and criteria 6-12 and 14-22 stay, which
   still removes the escalations of release itself ("PR not mergeable").
2. When the update re-freezes a fixture that `main` moved (allowed by #60), the topic's own diff
   changes. Does that alone need a new Go, or does the Go hold when review confirms it is only a
   re-frozen fixture? This spec takes the first answer (criterion 14). With the second: criterion
   11 counts as equal a file whose fingerprints differ when it is a fixture listed in a trusted
   `factory:refreeze` note of this update that review confirms (#60 review points i-v);
   criterion 12 adds the result `same-refrozen` (and a "Re-frozen" column); criterion 13 lets
   `same-refrozen` hold the Go like `same`, its comment naming the re-frozen fixtures; criterion
   14's scenario expects `same-refrozen`.
3. (Added by spec.) While the head of the queue waits for an answer from the owner
   (`factory:needs-human`), should the other approved topics wait for it, or be released?
   This spec releases them (criterion 16): otherwise one question to the owner blocks every
   release, which is the cost this topic removes. Justification for asking: the issue says "the
   others wait their turn", and this reads it as "while the head is being worked on by bots".
