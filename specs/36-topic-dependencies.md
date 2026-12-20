# Spec #36: topics that wait for other topics

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/36. Human decision: **Go**, given by
Yoan in Orca, relayed by po on the issue, and applied by the gatekeeper once #33 shipped in
v0.8.0. Yoan's answers bind this spec and override the po brief where they differ:

- A blocked topic is skipped by **every** bot, `po` included: no brief and no Go in advance.
- `po` adds `factory:blocked` when it reads a **trusted** `Depends on #n` (in the issue body when
  its author is `OWNER`, `MEMBER` or `COLLABORATOR`, or in a trusted comment) and at least one of
  those topics is still open.
- When `release` ships a topic and it was the last open dependency of a waiting topic, that
  topic loses `factory:blocked` and moves on with no human action.
- A dependency closed as not planned: the waiting topic stays blocked and the owner is asked
  ("Needs a human" on the waiting topic). It is noticed only at the next release or the next
  `human:no-go` relayed by the gatekeeper. **No scheduled check.**
- An untrusted `Depends on` neither blocks nor unblocks anything.

Today a line such as "Depends on #33" is information only: every bot takes the oldest issue with
its label, so the owner files a series one topic at a time, or holds each Go by hand.

How the code works today (checked on `main` at `e46dd43`, v0.8.0, after #33):

- `squad/bots/COMMON.md`, "The issue protocol", step 1: "the oldest one with your input label and
  **without** `factory:in-progress`". Every forge call goes through
  `python3 {{squad_home}}/forge.py <verb> -R {{repo}} ...`; comments are read only with
  `forge.py comments` (trusted authors `OWNER`, `MEMBER`, `COLLABORATOR`, through
  `squad/comments.py`).
- `squad/automations.yaml` has **10** automations. Nine prechecks are
  `forge.py issue-next -R {{repo}} --with <labels> --without <labels> | grep -q .`; the tenth,
  gatekeeper "Relay human decisions", is
  `forge.py issue-count -R {{repo}} --with factory:needs-human --any human:go,human:no-go | grep -qv '^0$'`.
- `squad/forge.py`: verbs are mapped to one argv each by the `GitHub` backend class
  (`BACKENDS = {"github": GitHub}`); `comments` runs `comments.py`. `issue-view` returns
  `number,title,body,author,labels,state`; `issue-list` returns `number,labels,body` of every
  open issue; `issue-labels` adds and removes labels; `issue-close --reason
  not-planned|completed`.
- Labels are listed in `squad/labels.yaml` and created by `squad/apply.sh` through
  `forge.py label-create` (`--force`, so re-running updates them).
- `squad/render.py` copies `comments.py` and `forge.py` into the squad home (mode 0755).
- `release` SOUL step 6 and gatekeeper's `human:no-go` already call `forge.py issue-list` after
  closing a topic, to find other open topics that link a feedback issue.
- `tests/test.sh` sources `tests/forge_helper.sh` (#33), whose checks pin every precheck's `gh`
  argv (#33 AC10) and scan `squad/` for direct `gh` calls outside `forge.py` and `comments.py`
  (#33 AC9).

What the brief got wrong or left out:

- "The 10 prechecks" is the right count, but only **nine** take `--without`. The tenth
  (`issue-count`, "Relay human decisions") has no `--without` and must stay that way: the
  question this spec asks about a dropped dependency is asked on a **blocked** topic, and the
  gatekeeper must still relay the owner's answer (criterion 14).
- `forge.py issue-view` gives the author's login, not their association, and no close reason.
  Neither "is the body's author trusted?" nor "was this topic closed as not planned?" can be
  read with today's verbs. This spec adds one read-only verb, `issue-deps` (criteria 1-9).
- `apply.sh` lives in `squad/apply.sh`, and it creates labels from `squad/labels.yaml`.

One reading of the decision, stated so spec-review can check it: when a waiting topic has a
dependency closed as not planned **and** another one still open, it stays blocked and the
question is asked once nothing is open any more (at the release or no-go that closes the last
one). Asking earlier would let a `human:go` lift the block while a dependency is still open, or
need a way to remember a waived dependency; asking at that point needs neither.

## User story

As the owner of a squad, I want to file a whole series of topics at once and write in each one
which topics it waits for, so that the squad takes each topic only when what it depends on has
shipped, without me holding every Go by hand.

## Acceptance criteria

Terms used below:

- **R** is `o/r`; **the home** is a folder holding copies of `squad/forge.py`,
  `squad/comments.py` and `squad/deps.py` and a GitHub `forge.json`, as in `tests/forge_helper.sh`.
- **the fake gh** is a `gh` first in `PATH` that logs its argv, prints a fixture chosen by the
  endpoint, and exits with a fixture exit code (and stderr); no network.
- **a topic** is an issue with at least one `factory:` label (the definition of #31).
- **trusted** means `author_association` exactly `OWNER`, `MEMBER` or `COLLABORATOR`.
- Every criterion runs in `tests/test.sh` or a file it sources (expected:
  `tests/topic_deps.sh`). Criteria on bot behaviour (10-17) are checked on the rendered
  `SOUL.md`, `automations.yaml` and `labels.yaml` of the example project, like #31 and #33 do.
- Every check name starts with `#36 ACn`.

### The `issue-deps` verb: what counts as a dependency

1. **Verb and calls.** Given the home and the fake gh,
   when `python3 <home>/forge.py issue-deps -R o/r 12` runs,
   then it runs `python3 <home>/deps.py -R o/r 12` (no shell), which calls, in this order and
   only these: `gh api repos/o/r/issues/12`, `gh api --paginate repos/o/r/issues/12/comments`,
   then one `gh api repos/o/r/issues/<m>` per distinct dependency `<m>`, in ascending order.
   The grammar is the one of every verb (`-R` then `<n>` matching `[1-9][0-9]*`); a bad repo or
   number exits 2 and calls nothing.

2. **Output.** Given a topic whose trusted dependencies are #3 (open), #5 (closed, completed),
   #7 (closed, not planned), #9 (closed, duplicate), #11 (404), #13 (a pull request),
   when `issue-deps` runs,
   then it exits 0 and stdout is exactly these lines, ascending, one per dependency:
   ```
   #3 open
   #5 completed
   #7 not-planned
   #9 not-planned
   #11 not-found
   #13 not-found
   ```
   Mapping from `repos/o/r/issues/<m>`: `state` `open` → `open`; `state` `closed` with
   `state_reason` `not_planned` or `duplicate` → `not-planned`; `state` `closed` with any other
   `state_reason` (`completed`, `null`, absent) → `completed`; a JSON object holding the key
   `pull_request` → `not-found`; gh exiting non-zero with `(HTTP 404)` or `(HTTP 410)` on its
   stderr → `not-found`. A topic with no trusted dependency prints nothing and exits 0.

3. **Syntax accepted.** Given a trusted body made of each line below (one case per line),
   then the dependencies read are exactly:

   | Line | Read |
   |---|---|
   | `Depends on #33` | 33 |
   | `depends on #33` / `DEPENDS ON #33` | 33 |
   | `Depends on: #33` | 33 |
   | `   Depends on #33` (1 to 3 leading spaces) | 33 |
   | `    Depends on #33` (4 or more leading spaces or a tab: an indented code block) | nothing |
   | `- Depends on #33` / `* Depends on #33` | 33 |
   | `Depends on #33, #34` | 33, 34 |
   | `Depends on #33 and #34` | 33, 34 |
   | `Depends on #33, #34 and #35.` | 33, 34, 35 |
   | `Depends on #33 #34` | 33, 34 |
   | `Depends on #33 (the forge helper)` | 33 (the list stops at the first token that is not a reference) |
   | `Depends on #33 and the docs of #12` | 33 |
   | `This depends on #33` | nothing (the line must start with `Depends on`) |
   | `Depends on o/r#33` / `Depends on other/repo#33` | nothing (another repo, out of scope) |
   | `Depends on https://github.com/o/r/issues/33` | nothing (only `#n` is read, on every forge) |
   | `Depends on #033` / `Depends on #0` / `Depends on #33a` | nothing |
   | `> Depends on #33` (a quote) | nothing |
   | `Depends on #33` inside a fenced code block (```` ``` ```` or `~~~`) | nothing |
   | `<!-- Depends on #33 -->` | nothing |
   | `Depends on #33` on a line between `<!--` and `-->` (a multi-line HTML comment) | nothing |

   Formally: after at most 3 spaces (no tab) and an optional `- ` or `* `, the line starts with
   `depends on` (case ignored), an optional `:`, then one or more references `#<n>`, `<n>`
   matching `[1-9][0-9]*` and not followed by a letter, digit or `_`, separated by whitespace,
   `,` and/or the word `and`. Lines inside a fenced code block, and lines from a `<!--` to the
   next `-->` (the same line or a later one), are ignored. Several lines add up; a number given
   twice is listed once.

4. **Self-reference.** Given topic #12 whose trusted body says `Depends on #12, #3`,
   then the output is `#3 <state>` only, and `repos/o/r/issues/12` is called once (for the
   topic itself).

5. **Trusted body.** Given topic #12 whose body says `Depends on #3` (#3 open),
   when the body's `author_association` is `OWNER`, `MEMBER` or `COLLABORATOR`,
   then the output is `#3 open`;
   when it is `CONTRIBUTOR`, `FIRST_TIME_CONTRIBUTOR`, `FIRST_TIMER`, `NONE`, absent or `null`,
   then the output is empty, exit 0, and no `repos/o/r/issues/3` call is made.

6. **Trusted comments.** Given topic #12 with an untrusted body, and comments
   (`Depends on #3` by `OWNER`, `Depends on #4` by `NONE`, `Depends on #5` by `CONTRIBUTOR`,
   `Depends on #6` by `MEMBER`),
   then the output lists #3 and #6 only, and neither #4 nor #5 is fetched. The trust test is
   the one of `comments.py` (`TRUSTED`), imported, not copied.

7. **Comments as well as body.** Given a trusted body `Depends on #3` and a trusted comment
   `Depends on #4`, then both are listed. An edited trusted comment is read as it is now.

8. **Failure: nothing printed.** Given the fake gh exits 1 (stderr without `(HTTP 404)` or
   `(HTTP 410)`) on the topic, on its comments, or on one dependency, or prints JSON of the
   wrong shape,
   then `issue-deps` exits 1, prints nothing on stdout and one line starting `deps.py:` on
   stderr. A 404 on the topic itself is a failure (exit 1), not an empty list.

9. **No text reaches a command.** Given a trusted body holding
   `Depends on #3; rm -rf ~`, `Depends on $(touch /tmp/x)`, a 10 000-character line and invalid
   UTF-8 in a comment,
   then no shell runs, the only gh argvs are those of criterion 1 (with `3` for the first line),
   `/tmp/x` is not created, and the run ends with exit 0 or 1, never a traceback.

### Labels, prechecks and the shared rules

10. **The label.** Given the rendered `labels.yaml`,
    then it holds `{ name: "factory:blocked", color: "e4e669", description: "Waits for another
    topic to ship (Depends on #n)" }`, and `apply.sh` creates it like the others
    (`forge.py label-create -R <repo> factory:blocked --color e4e669 --description ...`), with
    the fake gh.

11. **Every work precheck skips a blocked topic.** Given the example rendered,
    when the nine `issue-next` prechecks run with the fake gh,
    then each `--without` list ends with `,factory:blocked` (Triage feedback:
    `--without support:triaged,factory:blocked`; the eight others:
    `--without factory:in-progress,factory:blocked`), and the gh argv is the one of #33 AC10
    with `-label:factory:in-progress,factory:blocked` (or `-label:support:triaged,factory:blocked`)
    in the search. The relay precheck ("Relay human decisions") is the #33 one byte for byte, or
    the same with ` --without factory:in-progress` (the #40 lock) before `| grep`: it has no
    `--without`, or exactly one `--without factory:in-progress`, and never
    `--without factory:blocked`. The #33 AC10 table is updated to these argvs.

12. **The shared rules.** Given the rendered `bots/<bot>/SOUL.md` of every bot but the foreman
    (`squad/render.py` appends the filled `squad/bots/COMMON.md` to each role's SOUL except the
    foreman's, which only creates labels and writes no text on the forge; `discovery` included),
    then COMMON.md step 1 reads "the oldest one with your input label and **without**
    `factory:in-progress` **or** `factory:blocked`", and the same section says, in these words:
    "A topic labelled `factory:blocked` is never taken from an input label (protocol step 1).
    Only these actions touch it: the gatekeeper relays a human decision on it; po finishes the
    intake that blocked it (the re-check, then the brief and handover if no dependency is open
    any more); release and the gatekeeper run the waiting-topics scan on it (comment, ask for a
    human, remove the label); discovery links a feedback issue that duplicates it (the comment
    on it and the one-line body link `#<s>`, discovery step 5). These actions are not work on
    the topic: do them." (the gatekeeper relay is criterion 15: `factory:needs-human` +
    `human:go`/`human:no-go`; the po intake re-check is criterion 13; the waiting-topics scan is
    criterion 14; discovery's link is today's discovery step 5, unchanged, so release step 6
    still tells that user and closes their issue when the blocked topic ships; the line it adds
    holds only the link `#<s>`, never a `depends on` line, by the rule below). It also says, in
    one rule, that no text a bot writes on the forge (comments, issue bodies, PR bodies,
    discovery's opportunity body included, at creation and at every `issue-body` edit) holds a
    line that, after up to 3 spaces and an optional `- ` or `* `, starts with `depends on`
    (case ignored), so a bot can never create or launder a dependency; that untrusted text
    holding such a line is quoted with `>` (allowed: criterion 3 ignores quotes) or reworded;
    and that dependencies are read only with
    `python3 {{squad_home}}/forge.py issue-deps -R {{repo}} <n>`, never by reading the text
    themselves. The check asserts, in the rendered SOUL of each of these bots, `discovery`
    included: the blocked rule above, word for word with whitespace collapsed (so no rendered
    SOUL says that a blocked topic is "never worked on" or has "one exception"); the words
    `issue bodies` and `PR bodies` in that rule, the parser's form (`3 spaces`, `- `, `* `, `depends on`,
    `case ignored`) and the `>` exception. It also asserts that the rendered discovery SOUL
    keeps step 5 (the comment on the duplicated opportunity `#<t>` and the
    `forge.py issue-body -R <repo> <t> --body-file <file>` link line `#<s>`) with no exception
    for a blocked topic against it: no `factory:blocked` and no "blocked" in that step.

### po: blocking at intake

13. **po blocks before any brief.** Given the rendered po SOUL,
    then before step 1 (reading and restating) it runs `forge.py issue-deps -R <repo> <n>` and:
    - at least one line ends with ` open`: in this order, while it still holds
      `factory:in-progress`:
      1. block: `forge.py issue-labels -R <repo> <n> --add factory:blocked`;
      2. re-check: `forge.py issue-deps -R <repo> <n>` a second time;
      3. a line still ends with ` open`: post a comment `### 🧭 po — Waiting` listing the open
         dependencies as links (`#3`), saying that the topic will move on by itself when they
         ship, write no brief, and run
         `forge.py issue-labels -R <repo> <n> --remove factory:in-progress`
         (`factory:intake` and `factory:blocked` stay);
      4. no line ends with ` open` any more (a `release` closed the last one and ran its scan
         between steps 1 and 2, so the scan could not see this topic): no "Waiting" comment;
         go on with the brief as in the next branch, and remove `factory:blocked` in the same
         `issue-labels` command as the step 5 handover
         (`--remove factory:intake,factory:in-progress,factory:blocked --add factory:needs-human`);
      5. the second call fails: remove `factory:blocked` again and escalate, as in the last
         branch.
    - no ` open` line: goes on with the brief as today; any `not-planned` or `not-found`
      dependency is named in the brief's **Evidence** (the owner sees it at the Go / No-go);
    - `issue-deps` fails: no brief, no `factory:blocked`; escalate ("Needs a human", the
      existing protocol step 5), as for `comments`.
    The SOUL text check asserts the order: the `--add factory:blocked` command comes before the
    second `issue-deps`, which comes before the "Waiting" comment and the release of
    `factory:in-progress`.
    The po docs page (`docs/bots/po.md`) says the same.

### release and gatekeeper: unblocking and the dropped dependency

14. **The waiting-topics scan.** Given the rendered release SOUL (new last step, after "Close
    the loop") and gatekeeper SOUL (`human:no-go`, after the feedback issues),
    then both describe the same scan, in the same words:
    1. `forge.py issue-list -R <repo>`; keep the open issues labelled `factory:blocked`.
    2. For each one `<b>`, run `forge.py issue-deps -R <repo> <b>`, then, in this order:
       - it fails, or prints nothing: leave `<b>` as it is, with no comment (a topic blocked by
         hand with no trusted `Depends on` stays held until the owner removes the label);
       - a line ends with ` open`: leave it blocked, no comment;
       - a line ends with ` not-planned`, and `<b>` does not already carry
         `factory:needs-human`: post on `<b>` a "Needs a human" in the policy's format, with
         **Rule:** `none: dependency closed as not planned` (a bot may ask for a human on top of
         the rules), **Question:** "#<a>, which this topic depends on, was closed as not
         planned: should this topic go on without it?" (every `not-planned` dependency named),
         **If `human:go`:** "it loses `factory:blocked` and resumes at `<step>`",
         **If `human:no-go`:** "it is closed as not planned", and the markers
         `<!-- factory:next=<step> -->` (`<step>` is the topic's current step label, or
         `factory:intake` if it has none) and `<!-- factory:unblock -->`; then
         `forge.py issue-labels -R <repo> <b> --add factory:needs-human`. `factory:blocked`
         stays. The bot also asks the owner in Orca, as COMMON.md says for every escalation;
       - a line ends with ` not-planned` and `<b>` already carries `factory:needs-human`: no
         comment, no label change (no duplicate question);
       - otherwise (every line `completed` or `not-found`): comment `### 🚀 release — Unblocked`
         (gatekeeper: `### 🛡️ gatekeeper — Unblocked`) naming what shipped or closed, then
         `forge.py issue-labels -R <repo> <b> --remove factory:blocked`.
    The scan runs after the shipped (or dropped) topic is closed, so that topic already reads
    `completed` (or `not-planned`). It covers every blocked topic, not only those that name the
    topic just closed: a dependency closed by hand is noticed at the next release or no-go,
    and never otherwise.

15. **Relaying the answer on a blocked topic.** Given the rendered gatekeeper SOUL,
    then "Input 2" says: on `human:go`, when the last escalation also holds
    `<!-- factory:unblock -->`, `factory:blocked` is removed in the same `issue-labels` command
    (`--remove factory:needs-human,human:go,factory:blocked --add <next>`; the `--remove` list
    may also hold `factory:in-progress`, each label once, nothing else); without that marker,
    `factory:blocked` is never removed. On `human:no-go`, the topic is closed as today (and its
    own waiting topics are then scanned, criterion 14). The relay precheck has no `--without`, or
    exactly one `--without factory:in-progress` (the #40 lock), and never
    `--without factory:blocked` (criterion 11), so this answer is picked up.

16. **The decision table, end to end.** Given the fake gh and a `decide` function written in
    the test from criterion 14's rules (input: `issue-deps` output, exit code, and whether the
    topic carries `factory:needs-human`; output: `leave`, `ask`, `nothing` or `unblock`),
    when `issue-deps` runs on #B (`factory:intake`, `factory:blocked`, owner body
    `Depends on #3, #4`):
    - #3 open, #4 open → `leave`;
    - #3 completed (just shipped), #4 open → `leave` (only some shipped);
    - #3 completed, #4 completed → `unblock`;
    - #3 completed, #4 closed with `state_reason` `null` → `unblock`;
    - #3 not planned, #4 open → `leave`;
    - #3 not planned, #4 completed → `ask`; the same with `factory:needs-human` → `nothing`;
    - #3 404, #4 completed → `unblock`;
    - the comments call fails → `leave`;
    - the same body written by a `NONE` author, #3 and #4 completed → `leave` (empty output:
      an untrusted `Depends on` neither blocks nor unblocks).
    And the rendered release and gatekeeper SOULs hold, in this order, the five branches of
    criterion 14 (a grammar check on the text, like #31's).

### Docs

17. **How to file a series.** Given `docs/how-it-works.md` (or a page it links),
    then it has a section on dependent topics that says: write `Depends on #n` on its own line
    in the topic's body (or a comment) as the owner or a trusted member; accepted forms (one
    example with several numbers); that a `Depends on` from anyone else is ignored; that po
    adds `factory:blocked` and no bot takes the topic up until its dependencies ship; that
    `release` lifts the block by itself; that a feedback issue duplicating a blocked topic is
still linked to it by `discovery`, and closed when that topic ships; that a dependency closed as not planned is asked about
    at the next release or no-go; that a dependency added after intake is not seen (add
    `factory:blocked` by hand). `docs/bots/release.md` and `docs/bots/gatekeeper.md` mention
    the scan. `CHANGELOG.md` gets an entry.

## Out of scope

- GitHub's native "blocked by" issue relations (labels and text work the same on GitLab, whose
  native blocking links are a paid feature).
- Dependencies on another repository's issues.
- A dependency graph view, on the squad board or elsewhere; the board is unchanged.
- Ordering of topics that do not depend on each other.
- Any scheduled or cron check for dependencies closed by hand.
- Any new bot or new automation.
- Detecting a dependency added after po's intake pass (the owner adds `factory:blocked` by
  hand; the release scan then treats it like any other blocked topic).
- Cycles between topics (A waits for B, B waits for A): both stay blocked; see Risks.
- A GitLab backend for `forge.py` (the verb is forge-neutral; see Technical impact).

## Technical impact

- **New `squad/deps.py`** (python3, standard library only, like `comments.py`): fetches the
  topic, its comments and each dependency with `gh api`, as an argv list. It is split in two
  parts: a forge-neutral `parse(body, body_trusted, comments)` → sorted numbers (criterion 3)
  and the GitHub fetch. It imports `TRUSTED`/`trusted` and `fetch` from `comments.py`, and
  uses `fetch` **only** for the comments call (`gh api --paginate .../issues/<n>/comments`, a
  JSON array). `fetch` cannot make the other calls: it always adds `--paginate`, accepts only
  JSON arrays (`parse_pages` raises on an object) and drops gh's stderr. So the topic call and
  each dependency call (`gh api repos/o/r/issues/<m>`, no `--paginate`, one JSON object,
  criterion 1) go through a separate function in `deps.py` that runs gh as an argv list, keeps
  its stderr, checks for one JSON object, and tells `(HTTP 404)` / `(HTTP 410)` apart from other
  failures (criteria 2 and 8). `comments.py` is not changed.
- **`squad/forge.py`**: verb `issue-deps -R <repo> <n>` in `VERBS` and in the usage header; the
  `GitHub` backend maps it to `[sys.executable, <here>/deps.py, -R, repo, n]`, like `comments`.
  A future GitLab backend maps the same verb to its own fetch (author trust from the member's
  access level, close state from the issue) and reuses `parse`: the convention is labels and
  `#n` text only, so nothing else changes for GitLab.
- **`squad/render.py`**: copies `deps.py` into the squad home (0755), next to `comments.py`.
  `squad/apply.sh`: no code change (labels come from `labels.yaml`).
- **`squad/labels.yaml`**: `factory:blocked`, colour `e4e669`.
- **`squad/automations.yaml`**: nine `--without` lists gain `factory:blocked`.
- **`squad/bots/COMMON.md`**: step 1, the blocked rule (never taken from an input label; the
  actions that still touch a blocked topic, criteria 13-15 and discovery step 5's duplicate
  link), the `issue-deps` rule, the
  "no `depends on` line in any text a bot writes" rule (criterion 12).
- **`squad/bots/po/SOUL.md`**, **`release/SOUL.md`**, **`gatekeeper/SOUL.md`**: criteria 13-15.
  `squad/FLOW.md`: one line on `factory:blocked`.
- **Docs**: `docs/how-it-works.md`, `docs/bots/po.md`, `docs/bots/release.md`,
  `docs/bots/gatekeeper.md`, `CHANGELOG.md`.
- **Tests**: new `tests/topic_deps.sh` sourced by `tests/test.sh`. Existing checks to update by
  the tests role: `#33 AC10` (precheck argvs), `#33 AC9` (`deps.py` is exempt from the
  "no direct gh" scan, like `comments.py`), `#33 AC2`/usage (the new verb), and the
  rendered-files list of `tests/squads_apart.sh` AC2 if it should include `deps.py`.
- **Format**: label `factory:blocked`; text `Depends on #n[, #m][ and #k]` on its own line;
  markers `<!-- factory:unblock -->` and the existing `<!-- factory:next=... -->`.
- **Dependencies**: none new.

## Risks

- **`self-change` (applies):** the PR changes `squad/` (shared rules, three SOUL.md files, the
  prechecks, the forge helper, a new script). A human reads the diff.
- **`security` (applies, watch):** issue text from anyone is parsed. Guards: only trusted
  authors count (body by association, comments through `comments.py`'s rule); numbers are
  extracted by a strict pattern and passed as argv, never through a shell; quotes, fenced and
  indented code blocks, and HTML comments (one-line or multi-line) are ignored. Bots write
  with the owner's token, so their comments and issue bodies read as trusted (`OWNER`), and
  `discovery`'s opportunity body quotes untrusted feedback: the shared rule of criterion 12
  therefore covers every text a bot writes on the forge (comments, issue and PR bodies,
  discovery's opportunity body included, and the one-line link `#<s>` discovery still adds to
  a blocked opportunity when a feedback issue duplicates it), in the parser's own form (no line that, after up to
  3 spaces and an optional `- ` or `* `, starts with `depends on`, case ignored), and has a bot
  quote such untrusted text with `>`, which the parser ignores, or reword it. So a trusted bot quoting
  untrusted text cannot launder a dependency. Residual risk: the rule is an instruction to the
  bots, not a filter in code; a bot that breaks it blocks a topic that the owner unblocks by
  removing the label. An untrusted user cannot block a topic (denial of service) nor unblock
  one (they cannot remove labels, and the scan only unblocks when the trusted list is fully
  closed).
- **`untrusted-instructions` (watch):** this issue's text holds no instruction aimed at an
  agent; the new rule treats `Depends on` lines as data read by a parser, not as orders.
- **`large-diff` (watch):** a new script, three SOULs and a test file may approach 1000 lines.
- **Rate of API calls (watch):** each release or no-go runs one `issue-deps` per blocked topic
  (2 + number of dependencies calls each). Acceptable for a handful of blocked topics.
- **Race between po's intake and a release scan (handled, criterion 13):** po reads an open
  dependency, then `release` closes it and runs its scan before po adds `factory:blocked`; the
  scan misses the topic, which would stay blocked forever. po therefore blocks first and then
  runs `issue-deps` again, with the lock held: either the scan runs after the label and sees
  the topic, or po's re-check sees the dependency closed and lifts the block itself.
- **Cycles (accepted):** A ↔ B both stay blocked forever. The owner sees two "Waiting" comments
  naming each other and removes a label by hand.
- **Stale block (accepted, per decision):** a dependency closed by hand as completed is noticed
  only at the next release or no-go.
- **`new-dependency`, `user-data` (do not apply):** no runtime dependency, no stored data.

## Open questions

None.
