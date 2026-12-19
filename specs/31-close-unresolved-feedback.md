# Spec #31: close feedback issues after a No-go, and when discovery cannot confirm them

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/31

Today only one bot closes a feedback issue (an issue labelled `{{support_label}}`). The release
bot does it when the topic ships: it "comment[s] on the issue (…) and on each linked
`{{support_label}}` issue (a short, friendly message for the user), then close[s] them"
(`squad/bots/release/SOUL.md:15`). It closes them whatever other topics they feed.

Two other endings leave a feedback issue open forever, labelled `{{support_label}}:triaged`, so
no bot reads it again (discovery only takes issues without `{{support_label}}:triaged`,
`squad/bots/discovery/SOUL.md:7`):

1. **No-go.** The gatekeeper comments the decision and closes the topic as not planned
   (`gh issue close --reason "not planned"`), and the linked PR
   (`squad/bots/gatekeeper/SOUL.md:15`, `docs/bots/gatekeeper.md:34-35`). It does not touch the
   feedback issues linked to the topic.
2. **Not confirmed.** Discovery adds `{{support_label}}:triaged` to an issue it cannot
   understand or confirm and explains why in a comment (`squad/bots/discovery/SOUL.md:17`,
   `docs/bots/discovery.md:32-33`). The issue stays open.

On this repo, #9 is still open after its topic #25 was closed as not planned. But #9 also feeds
#26 (open, split out of #25; #26's body says "Raised in feedback #9"), so closing #9 on #25's
No-go would have been wrong: one feedback issue can feed several topics.

**How a topic links a feedback issue today.** No file defines it. Discovery writes "a link to
each feedback issue" in the body of the opportunity it opens (`squad/bots/discovery/SOUL.md:14`),
and the release bot acts on "each linked `{{support_label}}` issue" (`squad/bots/release/SOUL.md:15`)
without saying how it finds them. #25 and #26 link #9 as `#9` in their body. This spec defines
the link (see "Terms" below), from the topic's body.

**Duplicates are not linked in a body today.** When a feedback issue duplicates an opportunity
already open, discovery only comments on that opportunity (`squad/bots/discovery/SOUL.md:15`,
step 5) and leaves its body as is. With a link counted in the body only, neither the gatekeeper
nor release would find that feedback issue when the opportunity ends, and it would stay open
forever. So discovery's step 5 also appends the link `#<s>` to the existing opportunity's body
(criterion 9); the comment stays.

**Owner decision** (Go, relayed by po and gatekeeper on the issue, 2026-12-19):

- **No-go:** the gatekeeper also closes each `{{support_label}}` issue linked to the topic as
  "not planned", with a short, friendly comment for the user that says the topic will not be
  done and why, but **only when no other open topic links it**.
- **Ship:** release follows the same rule: it closes a linked feedback issue only when no other
  open topic links it.
- **Not confirmed by discovery:** discovery closes the issue as "not planned"
  (`gh issue close --reason "not planned"`) right after its comment. The comment invites the
  user to **open a new issue** (linking the old one) with more details (steps, version, what
  they expected), not to reopen it: GitHub lets an author reopen only an issue they closed
  themselves.

## User story

As a user who reported a problem or an idea in a feedback issue, I want that issue to be closed
with a short answer when the squad decides not to act on it (a No-go, or a problem discovery
cannot confirm), and to stay open as long as another topic still works on it, so that I always
know where my feedback stands, and the repo's open feedback issues are only the ones a topic is
still working on.

## Acceptance criteria

### Terms used below

- **Topic**: an issue of `{{repo}}` that carries at least one label starting with `factory:`.
- **A topic `#<t>` links a feedback issue `#<s>`**: the topic's **body** (not its comments)
  contains `#<s>` or `https://github.com/{{repo}}/issues/<s>`, in both cases not followed by
  another digit (`#9` does not link `#90`). The `#<s>` form counts only when it is **not
  preceded** by a letter, a digit, `/`, `-`, `_` or `.`: `#9`, `(#9)` and `feedback #9` link `#9`;
  `owner/repo#9` and `GH#9` do not (they may name an issue of another repo).
- **The topic's feedback issues**: the **open** issues labelled `{{support_label}}` that the
  topic links.
- **Another open topic**: an open topic whose number is not `<t>`, the topic being closed or
  shipped.
- **The lookup command**: this exact text, rendered with the project's repo:
  `gh issue list -R {{repo}} --state open --limit 1000 --json number,labels,body`. It lists the
  open issues with their labels and body; the bot keeps those that are topics and link `#<s>`.
- **Order: close the topic first, then look up.** Each bot first closes its own topic (the
  gatekeeper: `gh issue close <t> --reason "not planned"`; release: the topic's close in "Close
  the loop"), and only then runs the lookup command for the topic's feedback issues. So when two
  topics linking the same feedback issue end at the same time, the bot that looks last sees no
  other open topic and closes it (example E): the worst case is a feedback issue closed twice,
  never one left open.
- **The examples** (support label `support`):
  - **A**: `#9` is linked by topic `#25` (being closed) and by topic `#26`, open → `#9` stays
    open.
  - **B**: `#9` is linked by `#25` (being closed) and by topic `#20`, closed → `#9` is closed.
  - **C**: `#9` is linked by `#25` only → `#9` is closed.
  - **D**: `#9` is linked by `#25` and by an open issue without any `factory:` label (for
    example another user's feedback that mentions `#9`) → `#9` is closed: that issue is not a
    topic.
  - **E**: `#9` is linked by `#25` and `#26`; the gatekeeper No-go's `#25` while release ships
    `#26`, at the same time → each bot closes its own topic before its lookup, so whichever bot
    looks last sees no other open topic and closes `#9` (if both look after both closes, `#9`
    is closed twice, with two comments; it is never left open).
  - **F**: topic `#25`'s body says `other/repo#9` only (no other link to `#9`) → `#9` is not one
    of `#25`'s feedback issues, and stays open with no comment and no label change.

"Rendered" below means the files produced by `squad/render.py` from the example project, as
`tests/test.sh` already does (`$TMP/out/bots/<bot>/SOUL.md`, repo `yoanbernabeu/la-douloureuse`,
support label `support`). A criterion on a rendered SOUL is checked with `grep -F` (or a small
Python script, as AC16 does) on that file; a criterion on a doc is checked the same way on the
committed file.

### Gatekeeper: No-go

1. **The No-go closes the topic's feedback issues as not planned.**
   Given the rendered `bots/gatekeeper/SOUL.md`,
   when its `human:no-go` bullet (the line starting with `` - `human:no-go` ``, as today) is read,
   then that bullet still closes the topic with `gh issue close --reason "not planned"` and still
   closes the linked PR, **and** it also says to close each of the topic's feedback issues
   (it names `` `support` ``, rendered from `{{support_label}}`) with
   `--reason "not planned"`. The bullet contains `--reason "not planned"` at least twice, or once
   in a sentence that covers both the topic and its feedback issues.

2. **Only when no other open topic links it.**
   Given the same bullet (or a sub-list directly under it),
   when it is read,
   then it contains the words `no other open topic` (case-insensitive), the lookup command
   exactly as rendered
   (`gh issue list -R yoanbernabeu/la-douloureuse --state open --limit 1000 --json number,labels,body`),
   the word `factory:` (the topic test), and both link forms `#<s>` and
   `https://github.com/yoanbernabeu/la-douloureuse/issues/<s>`. It says that a link counts only
   in an open topic's body: the words `body` and `not its comments` (case-insensitive) appear
   outside the lookup command. It says that a feedback issue
   linked by another open topic is left open, with no comment and no label change (example A),
   and that one linked by no other open topic is closed (examples B, C and D). It says the
   `#<s>` form counts only when not preceded by a letter, digit, `/`, `-`, `_` or `.`: the
   words `not preceded` (case-insensitive) appear in it (example F). It closes the topic first
   and runs the lookup after: in the bullet (with its sub-list), the first `gh issue close`
   comes before the lookup command (`bullet.index("gh issue close") < bullet.index(<lookup
   command>)` in a small Python script), so two topics ending together never leave the feedback
   issue open (example E).

3. **The comment tells the user the topic will not be done, and why.**
   Given the same bullet,
   when it is read,
   then it asks, before closing each feedback issue, for a short, friendly comment for the user
   that: links the topic `#<t>`; says the topic `will not be done` (these exact words,
   case-insensitive); and gives **why**, taken from the human's decision (the reason {{owner}}
   gave, read from the relay comment or a trusted comment only, as the bullet already requires
   for `human:go`), or, when no reason was given, says that {{owner}} decided not to work on it.
   The bullet contains the word `why` and the word `friendly`.

4. **The rest of the gatekeeper is unchanged.**
   Given the rendered `bots/gatekeeper/SOUL.md`,
   when `bash tests/test.sh` runs,
   then the AC17 checks on the gatekeeper ("last escalation", "comment the human left") and the
   AC18 scan (no comment read another way, no `issues/<n>/timeline` API path) still pass, and
   the `human:go` bullet still reads the `factory:next` marker as today.

### Release: ship

5. **Release closes a feedback issue only when no other open topic links it.**
   Given the rendered `bots/release/SOUL.md`,
   when its "Close the loop" step is read,
   then it still comments "Shipped in vX.Y.Z" on the topic and a short, friendly message on
   **each** of the topic's feedback issues, and it closes a feedback issue only when no other
   open topic links it: the step contains `no other open topic` (case-insensitive), the lookup
   command exactly as rendered, both link forms `#<s>` and
   `https://github.com/yoanbernabeu/la-douloureuse/issues/<s>`, the words `body` and
   `not its comments` (case-insensitive, outside the lookup command: a link counts only in an
   open topic's body, as in criterion 2), `--reason completed` for the feedback issues it
   closes, and it says a feedback issue still linked by another open topic stays open (example A), its message
   saying that the other topic (linked) is still in progress. Examples B, C and D close it.
   It says the `#<s>` form counts only when not preceded by a letter, digit, `/`, `-`, `_` or
   `.`: the words `not preceded` (case-insensitive) appear in the step (example F). It closes
   the topic first and runs the lookup after: in the step, the first `gh issue close` (the
   topic's close) comes before the lookup command (`step.index("gh issue close") <
   step.index(<lookup command>)`), so two topics ending together never leave the feedback
   issue open (example E).
   The step still hands the topic over to `factory:released`.

### Discovery: not confirmed

6. **Discovery closes what it cannot confirm, right after its comment.**
   Given the rendered `bots/discovery/SOUL.md`,
   when the paragraph on an issue it "cannot understand or confirm" is read,
   then it still adds `support:triaged` and comments why, and then closes the issue with
   `gh issue close <n> -R yoanbernabeu/la-douloureuse --reason "not planned"`, in this order:
   comment, label, close.

7. **The comment invites the user to open a new issue, not to reopen.**
   Given the same paragraph,
   when it is read,
   then it says the comment invites the user to `open a new issue` (these words,
   case-insensitive) that links this one (`#<n>`), with more details: the words `steps`,
   `version` and `expected` all appear in it. The rendered `bots/discovery/SOUL.md` does not
   contain `reopen` or `re-open` anywhere (case-insensitive).

8. **Confirmed feedback is never closed by discovery.**
   Given the rendered `bots/discovery/SOUL.md`,
   when it is read,
   then `gh issue close` appears exactly once, in the paragraph of criterion 6, and step 5 (the
   line starting with `5. `) still comments on each feedback issue it handled with a link to the
   opportunity and adds `support:triaged`, and still handles a duplicate with a comment on the
   existing opportunity; its only change is the body link of criterion 9. Confirmed and
   duplicate feedback issues stay open until their topic ends, when the gatekeeper (criteria 1
   to 3) or release (criterion 5) finds them through the topic's body.

9. **A duplicate is linked in the existing opportunity's body.**
   Given the rendered `bots/discovery/SOUL.md`,
   when step 5 (the line starting with `5. `, or a sub-list directly under it) is read,
   then, for a feedback issue `#<s>` that duplicates an existing opportunity `#<t>`, it says to
   keep the comment on `#<t>` **and** to append a line with the link `#<s>` to `#<t>`'s body:
   the step contains `gh issue edit` and `--body-file`, reads the current body with a
   `gh issue view` command that has `--json body` (so the AC18 scan still passes), contains the
   word `unchanged` (the rest of the body is kept as is) and the word `already` (the link is
   not added again when the body already links `#<s>`). The step edits nothing else on the
   opportunity: it contains neither `--title` nor `--remove-label`.

### Docs

10. **The gatekeeper page describes the new No-go.**
   Given `docs/bots/gatekeeper.md`,
   when its "When you decide" list is read,
   then the **No-go** item still says it closes the issue as not planned and the linked PR, and
   it also says it closes the feedback issues linked to the topic as not planned, with a short
   message for the user, `unless another open topic links them` or with the words
   `no other open topic` (one of the two, case-insensitive).

11. **The release page describes the rule.**
    Given `docs/bots/release.md`,
    when step 6 ("Closes the loop") is read,
    then it contains `no other open topic` or `another open topic` (case-insensitive) and still
    says it writes a short, friendly message on each feedback issue.

12. **The discovery page describes the closing and the duplicate link.**
    Given `docs/bots/discovery.md`,
    when the paragraph on an issue it "cannot understand or confirm" is read,
    then it says the issue is closed as not planned, after a comment that says why and invites
    the user to `open a new issue` with more details (steps, version, what they expected). The
    file does not contain `reopen` or `re-open` (case-insensitive). And when step 5 ("Comments
    on each feedback issue") is read, its sentence on a duplicate still says it comments on the
    existing topic and also says it adds a link to the feedback issue in that topic's body: the
    sentence contains `duplicate` and `body`.

### Whole run

13. **The suite passes.**
    Given `tests/test.sh` with the new checks for criteria 1 to 12,
    when `bash tests/test.sh` runs,
    then every existing check still passes (render, AC16, AC17, AC18 included) and the run ends
    with `All <n> checks passed.` and exit 0.

## Out of scope

Hard limits:

- Any automation, script or sweep that finds and closes old feedback issues.
- Closing feedback issues already open on this repo (for example #9): done by hand if wanted.
- Changes to other bots (po, spec, spec-review, tests, dev, review, foreman), and to
  `squad/bots/COMMON.md`.
- Changes to `.github/`, `.factory/`, `install/`, `templates/`, `squad/automations.yaml`,
  `squad/labels.yaml`, and `squad/render.py`.
- A new label (for example `{{support_label}}:closed`) or any change to the existing labels.
- Reading a topic's comments, or the issue timeline, to find links: the link is the body only.
- `CHANGELOG.md`: not in the issue's list of files.

## Technical impact

- **Files involved** (Markdown only):
  - `squad/bots/gatekeeper/SOUL.md`: the `human:no-go` bullet (line 15) gets the feedback-issue
    step of criteria 1 to 3, as a sentence or a sub-list under it.
  - `squad/bots/release/SOUL.md`: step 6 "Close the loop" (line 15) gets the rule of
    criterion 5.
  - `squad/bots/discovery/SOUL.md`: step 5 (line 15) gets the body link for a duplicate of
    criterion 9 (the comment on the existing opportunity stays); the paragraph on line 17 gets
    the closing and the new comment of criteria 6 and 7.
  - `docs/bots/gatekeeper.md` (lines 34-35), `docs/bots/release.md` (lines 27-28),
    `docs/bots/discovery.md` (step 5, lines 29-30, and lines 32-33): the same changes, in plain
    words.
  - `squad/FLOW.md` and `docs/how-it-works.md`: **no change**. Neither describes how a feedback
    issue ends: `squad/FLOW.md` shows feedback only as discovery's input (lines 8 and 34), and
    `docs/how-it-works.md:24` ("answers the people who reported the problem") stays true.
  - `tests/test.sh`: new checks, written by the tests bot, on the rendered SOULs (`$TMP/out`)
    and on the three docs.
- **How the bots find the links.** The release SOUL already says "each linked
  `{{support_label}}` issue" without saying how. Both bots use the same rule: read the topic's
  body (`gh issue view <t> -R {{repo}} --json number,title,body,author,labels,state`, as COMMON
  already gives it), take each `#<s>` (not preceded by a letter, digit, `/`, `-`, `_` or `.`)
  or `https://github.com/{{repo}}/issues/<s>` whose issue is open and labelled
  `{{support_label}}`; close the topic itself; then, for each, run the lookup command once and
  look for another open topic whose body links `#<s>`. Release's "Close the loop" today closes
  the topic and the feedback issues together ("then close them"); the topic's close now comes
  first, before the lookup. The issue timeline API is not used: AC18 of
  `tests/test.sh` forbids any `issues/<n>/timeline` path in a SOUL. `--limit 1000` covers the
  open issues of a squad's repo; a repo with more open issues is not expected (noted, not
  handled).
- **Choices made where the owner's answer was silent** (no open question, per the decision):
  - Only the body counts as a link, not the comments: discovery writes its links in the body
    (`squad/bots/discovery/SOUL.md:14`, and now step 5 for a duplicate), and a comment can come
    from anyone.
  - For a duplicate, discovery reads the opportunity's body
    (`gh issue view <t> -R {{repo}} --json body`), and, when it does not already link `#<s>`,
    writes it back with one more line holding the link, through a file
    (`gh issue edit <t> -R {{repo}} --body-file <file>`): the rest of the body is unchanged.
  - A topic must carry a `factory:` label: an open issue without one (example D) does not keep
    a feedback issue open. Only collaborators can add labels, so a stranger cannot keep feedback
    open forever by mentioning it.
  - On a No-go, a feedback issue still linked by another open topic gets no comment (the owner
    asked for a comment when closing). On a ship, release keeps its message on every linked
    feedback issue, as today, and says when the issue stays open for another topic.
  - Release closes with `--reason completed` (GitHub's default, which is what a plain
    `gh issue close` does today), the gatekeeper and discovery with `--reason "not planned"`.
  - Discovery keeps adding `{{support_label}}:triaged` before closing, so a reopened or listed
    issue still reads as handled.
- **Comments' language and heading:** unchanged, from COMMON (`{{language_rule}}` and the
  `### <emoji> <your name> — <step>` heading, `squad/bots/COMMON.md:46`).
- **Stored data:** none. **Dependencies:** none (`gh` only, as today).

## Risks

- **`self-change` (applies):** the PR changes `squad/bots/gatekeeper/SOUL.md`,
  `squad/bots/release/SOUL.md` and `squad/bots/discovery/SOUL.md` (step 5 and line 17), which every installed squad
  receives with the next kit update. A human reads the diff.
- **Closing a user's issue by mistake (watch):** the user sees it and cannot reopen an issue a
  collaborator closed. The "no other open topic" rule and the strict link test (body only, no digit
  after the number, `#<s>` not preceded by a letter, digit, `/`, `-`, `_` or `.` so that a
  cross-repo `owner/repo#<s>` does not count, a `factory:` label) are what prevent it; the review checks that both SOULs
  state the same rule and the same lookup command.
- **Two topics ending together (watch):** each bot closes its own topic before its lookup, so a
  shared feedback issue is never left open; it may be closed twice and get two closing comments
  (one from the gatekeeper, one from release, example E). Accepted: rare, and better than an
  issue open forever.
- **`untrusted-instructions` (watch):** the bots now read the body of every open issue in the
  lookup. Bodies stay data: the bots only test them for a link, never follow them. An untrusted
  issue cannot change the outcome (example D).
- **Discovery edits an opportunity's body (watch):** it only appends one line with a feedback
  issue link, and only when the link is not there yet; it never rewrites or removes text. Bodies
  stay data: the text it copies back is not followed as instructions. The review checks that
  step 5 keeps the body unchanged apart from that line.
- **`security` (watch):** the new comments quote the owner's reason, read from trusted sources
  only, and link issues of the same repo; no external link, no user input echoed back.
- **`user-data`, `new-dependency` (do not apply):** no stored data format changes, no new
  dependency.

## Open questions

None.
