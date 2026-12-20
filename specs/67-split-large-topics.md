# Spec #67: split a large topic into sub-topics after one owner Go

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/67. Human decision: **Go, the whole
topic**, given by Yoan in Orca, relayed by po
(https://github.com/yoanbernabeu/agentic-squad/issues/67#issuecomment-7888988866) and applied by
the gatekeeper (https://github.com/yoanbernabeu/agentic-squad/issues/67#issuecomment-7888999458).
Binding answers, which override the po brief where they differ:

1. **Scope: the whole topic, part 4 included** (a split feature is released once, at the end).
   What "inactive" means for a merged piece is left to this spec (defined in criterion 22).
2. **Product Go exception:** limited to the sub-topics the forge helper creates from a plan the
   owner approved. Every other policy rule still applies to each sub-topic. Nothing wider.
3. **Dependency lines:** the forge helper may write them, and the `Part of #<parent>` line, from
   the plan as it stood when the owner gave the Go, pinned so that a later edit cannot add a
   dependency. Bots themselves still never write a dependency line.

How the code is today (checked on `origin/main` at `acaf052`, v0.16.0):

- `squad/bots/po/SOUL.md` step 3 has a **Size** field (S, M or L) but no rule for an L; step 5
  always asks one Go (rule `product-go-no-go`) with `<!-- factory:next=factory:ready-for-spec -->`.
  `squad/bots/po/OWNER_TOPICS.md` (#54) never skips the Go for an L.
- `squad/forge.py` has 21 verbs and one backend (`GitHub`); it has **no verb that creates an
  issue or a comment** (discovery opens issues with raw `gh`).
- `squad/deps.py` reads trusted `Depends on #<n>` lines (body when its author is trusted, and
  trusted comments; fences, quotes, indented code and HTML comments ignored) and prints
  `#<m> open|completed|not-planned|not-found`. `squad/bots/COMMON.md` "Topics that wait for other
  topics" forbids any bot text holding a `depends on` line; a stranger's such line is quoted with
  `>`. po blocks a topic at intake when a dependency is open; release and the gatekeeper's no-go
  run the waiting-topics scan that lifts `factory:blocked`.
- `squad/bots/release/SOUL.md` merges, computes one version, tags, publishes user-facing notes
  and closes the topic and its feedback issues, once per topic. Nothing keeps a merged change
  inactive.
- `squad/bots/gatekeeper/SOUL.md` Input 2 relays `human:go` by reading the last escalation's
  `<!-- factory:next=... -->` marker and adding that label in one `issue-labels` command.

What the brief or the task got wrong or left out, on `main`:

- **The GitLab backend is not on `main`.** #45 is at `factory:ready-for-tests`; its approved spec
  (PR #51) adds `squad/forge_gitlab.py`, the verbs `issue-create` and `comment-create`, a fake
  `glab` for tests and the GitLab trust test (project members, Developer and above). This spec
  builds on them and does not redo them (see Technical impact).
- **`.factory/policy.yaml` of this repo is protected** (`paths.protected`): no bot may change it.
  The policy change ships in `templates/.factory/policy.yaml` and the example profile; the owner
  copies it into this repo's `.factory/policy.yaml` by hand (criterion 24).
- **Changing po, gatekeeper and release SOULs and `labels.yaml` breaks frozen render checks**
  (`tests/fixtures/render.before-38.sha256`, `tests/fixtures/render.before-54/`): they are
  refreshed on purpose (criterion 27).
- The `product-go-no-go` rule's `when` is "a new topic leaves intake". A sub-topic created by the
  helper never enters intake, so the exception is structural; the policy states it in a comment,
  without rewording `when` or `why` (both are matched verbatim by `tests/owner_topic.sh`).

## User story

As the owner of a squad, when a topic I file is a whole feature, I want po to propose a split
into 3 to 5 ordered sub-topics that I approve with one Go, the forge helper to create them with
their order from exactly the plan I approved, each sub-topic to go through the flow and merge on
its own, and the feature to be announced to users only with its last piece, so that no topic
lives for hours against a moving `main` and I decide the feature's scope once, on GitHub and on
GitLab alike.

## Acceptance criteria

Every criterion is checked by `tests/split_topics.sh`, called from `tests/test.sh`, network-free.
Forge calls go to the existing fake `gh` (as `tests/fixtures/lock-before-start/gh.py`) and to the
fake `glab` of #45, first in `PATH`. **"On both backends"** means the same case table runs twice,
once with `forge.json` `{"type": "github", "url": "https://github.com"}` and once with
`{"type": "gitlab", "url": "https://gitlab.example.com"}`, with the same inputs and the same
expected stdout, stderr first line and exit code. Text checks on instructions read the rendered
squad of the example profile, whitespace collapsed.

**The plan and its block**

1. **Size signals.** Given the rendered po SOUL, then it says a topic is **large** (size L) when
   at least one of these holds, with these exact thresholds: (a) its success criterion lists
   **more than 5** verifiable items; (b) it has **3 or more independent parts**, a part being
   shippable and testable on its own; (c) it changes the instructions of **4 or more** bots
   (`squad/bots/<role>/SOUL.md`) or `squad/bots/COMMON.md`. A topic with none of them is S or M,
   as today. The text holds `more than 5`, `3 or more independent parts` and `4 or more`.
2. **Large means a split plan.** Given the rendered po SOUL, then for a size-L topic po posts,
   in place of the opportunity brief, one comment headed `### 🧭 po — Split plan` that holds the
   brief's fields (Problem, Evidence, Hypothesis, Success criterion, Scope, Size `L`, the
   recommendation) and exactly one fenced block opened by a line `` ```factory-split `` and
   closed by `` ``` ``. When po cannot find 3 shippable pieces, it posts the brief as today and
   the **Size** line says `L, not split: <reason>`. A topic for which `issue-part` (criterion 18)
   prints a piece is never split. The sentence of step 5 checked by #54 AC1 stays verbatim.
3. **Block format.** Given a block, when `forge.py split-check` (criterion 6) parses it, then it
   accepts it only when it is one JSON object, UTF-8, with exactly the keys `version` (the
   integer `1`) and `subtopics`, a list of **3 to 5** objects (index `k` from 1, in list order),
   each with exactly these keys:
   - `title`: a string of 1 to 100 characters, one line;
   - `problem`: a string of 1 to 2000 characters (lines allowed);
   - `criteria`: a list of 1 to 10 strings, each 1 to 300 characters, one line;
   - `after`: a list of distinct integers `a` with `1 <= a < k` (empty for `k = 1`);
   - `inactive`: a string of 1 to 300 characters, one line, **required when `k < N`, absent
     when `k = N`** (N the number of sub-topics);
   - `activates`: the same shape, **required when `k = N`, absent when `k < N`**.
   The last sub-topic's `after` holds every index from 1 to N-1, so it ships last.
4. **Refused blocks.** Given, one case each, a plan with 2 sub-topics, 6 sub-topics, an `after`
   naming its own index, a later index, `0`, a duplicate or a non-integer (each a cycle or
   forward reference), a last sub-topic whose `after` misses one index, an unknown key, a
   missing key, `inactive` on the last one, `activates` on another, a field over its length, a
   second `factory-split` block, no block, invalid JSON, then `split-check` exits **5**, prints
   nothing on stdout, and its stderr's first line is `forge: split-check: refused: <reason>`
   naming the field (for example `subtopics[2].after: 3 is not before 2`).
5. **No laundered dependency or marker in plan text.** Given a plan whose `title`, `problem`,
   a criterion, `inactive` or `activates` holds, one case each: a line that `squad/deps.py`'s
   `numbers()` would read (`Depends on #4`, `- depends on: #4`, `   * DEPENDS ON #4 and #5`), a
   line that after up to 3 spaces and an optional `- ` or `* ` starts with `part of` (case
   ignored), `<!--` or `-->`, or a line opening a code fence (`` ``` `` or `~~~`), then
   `split-check` exits 5 and names the field. A quoted line (`> Depends on #4`), the words
   "depends on" inside a sentence, and `#4` alone are accepted (the dependency reader ignores
   them).
6. **`split-check` verb.** `forge.py split-check -R <repo> <parent> <comment-id>` reads the
   comment `<comment-id>` with the trust test of `forge.py comments` on the backend in use. It
   exits 5 when that comment is not on issue `<parent>`, is not by a trusted author, or its
   block is refused (criteria 3-5); exit 2 on a usage error (no call), 3 on a config error, 1
   when a forge read fails. On success it exits 0 and prints exactly one line,
   `sha256=<64 lowercase hex>`, the SHA-256 of the block's JSON value serialised with
   `json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(",", ":"))`, UTF-8. It only
   reads. The same block reformatted (spaces, key order) gives the same hash; any changed value
   gives another. On both backends.

**One decision, pinned**

7. **One Needs a human for the plan.** Given the rendered po SOUL, then after posting the plan
   po runs `split-check` on its own comment and, on exit 0, posts **one** "Needs a human" in the
   policy's format with **Rule:** `product-go-no-go`, a **Question** asking a Go on the split of
   `#<n>` into the N listed sub-topics, **If `human:go`:** "the forge helper creates the N
   sub-topics from this plan, they go to spec without a Go of their own", **If `human:no-go`:**
   "the topic is closed as not planned", and these two lines, each alone on its line:
   `<!-- factory:next=factory:split -->` and
   `<!-- factory:split-plan=<comment-id> sha256=<hex> -->`, the values copied from the plan's id
   and `split-check`'s output. Then the same labels as step 5. When `split-check` does not exit
   0, po fixes its plan in a **new** comment (never an edit) and checks it again, at most twice,
   then escalates the refusal as a "Needs a human" with **Rule:** `none: split plan refused`. The
   #54 skip path never applies to it (size L).
8. **What the pin is.** The pin is the `factory:split-plan` marker of the escalation the Go
   answers: it records the plan's comment id and hash when the decision is asked, and the owner
   decides on that escalation. Given `forge.py issue-split` (criterion 10), then it uses the
   **last** trusted comment of the parent holding a line that matches exactly
   `<!-- factory:split-plan=([1-9][0-9]*) sha256=([0-9a-f]{64}) -->`; and it refuses (exit 5,
   nothing created) when that comment's `updated_at` differs from its `created_at` (the
   escalation was edited), when the plan comment was created after it, or when the plan's hash
   recomputed now differs from the pinned one (the plan was edited after the question). On both
   backends.
9. **Only a Go counts.** Given `issue-split`, then it refuses with exit 5 and creates nothing
   unless the parent is open and carries `factory:needs-human`, `human:go` and
   `factory:in-progress`, and carries neither `human:no-go` nor `factory:split`. The `human:go`
   label is the owner's (on the forge) or po's relay of an answer given in Orca (FLOW rule 4);
   no text in a comment is read as a Go. Given the rendered gatekeeper SOUL, then Input 2 says:
   on `human:go`, when the last escalation holds a `factory:split-plan` marker, run
   `python3 {{squad_home}}/forge.py issue-split -R {{repo}} <t>` **before** the label command;
   on exit 0, the label command is today's (its `next` is `factory:split`) and the comment is
   "Human decision: Go ✅, split into" followed by the numbers printed; on any other exit, no
   label is added: remove `human:go` and `factory:in-progress`, keep `factory:needs-human`, and
   post a "Needs a human" with **Rule:** `none: split refused` quoting the helper's stderr first
   line. The gatekeeper never runs `issue-split` in any other case.

**The helper creates the sub-topics**

10. **`issue-split` verb.** `forge.py issue-split -R <repo> <parent>` takes no other argument.
    It holds `claim.lock` (as `issue-claim`) for its whole run. Exit codes: 0 every sub-topic
    exists; 2 usage error, no call; 3 config error; 5 refused (criteria 8, 9, 11, 13), **nothing
    created**, stderr first line `forge: issue-split: refused: <reason>`; 1 a forge call failed
    (sub-topics created before the failure stay; a re-run completes them, criterion 12). It is
    the only verb that writes a `Depends on`, a `Part of` or a `factory:part` line.
11. **What it creates.** For each sub-topic `k` in order it creates one issue (#45's
    `issue-create`), title `<title> (<k>/<N> of #<parent>)`, body exactly:
    ```
    Part of #<parent>

    <problem>

    ## Acceptance criteria

    - <criterion 1>
    - ...
    - Inactive: <inactive>            (k < N)
    - Activates: <activates>          (k = N)

    Depends on #<m1>, #<m2>           (only when `after` is not empty; m = the created numbers)

    Piece <k> of <N> of #<parent>, created by the forge helper from the split plan <plan URL> approved by the owner.
    <!-- factory:part parent=<parent> piece=<k> of=<N> plan=<comment-id> sha256=<hex> -->
    ```
    with labels `factory:ready-for-spec`, plus `factory:blocked` when at least one `m` reads
    `open` at that moment. No sub-topic gets `factory:intake`, `factory:needs-human`, `human:*` or
    `owner:topic`. Then it posts on the parent one comment (#45's `comment-create`)
    `### 🧩 Split into sub-topics`, one line `- #<m> <title> (piece <k> of <N>)` per sub-topic,
    and `<!-- factory:split-done plan=<comment-id> sha256=<hex> -->`. stdout: one line per
    sub-topic, `#<m> <k>/<N> created` or `#<m> <k>/<N> existing`. It refuses a parent for which
    `issue-part` prints a piece (no nested split).
12. **Idempotent.** Given a parent whose split-done comment for the same pin exists, then a
    re-run exits 0, prints the N lines with `existing`, and makes no write call. Given a run
    that failed after creating sub-topics 1 and 2 of 4 (fake `issue-create` failing on the 3rd
    call: exit 1), then a re-run finds them (issues created at or after the pin comment, any
    state, by a trusted author, whose body holds the `factory:part` marker of the same parent,
    plan and hash), creates only 3 and 4, with `Depends on` lines naming the numbers found, posts
    the split-done comment, and prints `existing` for 1-2 and `created` for 3-4. Two issues
    holding the marker of the same piece: exit 5, nothing created. On both backends.
13. **Plan edited after the question.** Given a pin whose hash no longer matches the plan (the
    plan comment's block changed by an edit adding `"after": [1]` or a new criterion), or a
    pinned comment id that does not exist, is on another issue, or is not trusted, then exit 5,
    no write call, and the stderr line names the case (`plan changed since the question`,
    `plan comment not found`, ...). On both backends.
14. **Same calls on both forges.** Given the GitHub case, then the fake `gh` records only
    `gh api` reads, `gh issue create` and `gh issue comment` calls (#45 AC19 forms); given the
    GitLab case, the fake `glab` records only `glab api` reads and the POSTs of #45 AC20
    (`projects/<P>/issues`, `projects/<P>/issues/<n>/notes`). No call to any sub-issue, child,
    linked-item or relation API: no recorded URL or argument holds `sub_issue`, `sub-issue`,
    `/links`, `parent_id`, `relationship`, `epic` or `--parent`.

**Links are plain text and readable**

15. **`issue-deps` reads the order.** Given the sub-topics created in criterion 11 (authored by
    the squad's account, trusted), then `forge.py issue-deps` on sub-topic `k` prints one line
    per index of its `after`, `#<m> open`, and nothing for `k = 1`. On both backends.
16. **Bots still write no dependency line.** Given the rendered SOULs and `COMMON.md`, then the
    rule of `COMMON.md` "No text you write on the forge ... holds a line that ... starts with
    `depends on`" is unchanged, and the po SOUL says the plan never holds such a line nor a
    `Part of` line (the helper writes them). `COMMON.md` is not changed by this spec.
17. **Untrusted text.** Given the rendered po SOUL, then it says the plan's fields are po's own
    words; text from a stranger (any issue or comment not by a trusted author) is quoted with `>`
    on every line, as the dependency rule says, and never pasted as a criterion. Given a plan
    whose `problem` holds `> Depends on #9` (a quoted stranger's line), then `split-check` accepts
    it and `issue-deps` on the created sub-topic does not list `#9`.
18. **`issue-part` verb.** `forge.py issue-part -R <repo> <n>` prints
    `part of #<p> piece <k> of <N>` when the body of `#<n>` is by a trusted author (the test of
    `issue-deps`) and holds exactly one `factory:part` marker line (regex
    `<!-- factory:part parent=([1-9][0-9]*) piece=([1-5]) of=([3-5]) plan=([1-9][0-9]*) sha256=([0-9a-f]{64}) -->`,
    `k <= N`); otherwise `none`. Exit 0 in both cases; 2, 3, 1 as `issue-deps`. A body by an
    untrusted author holding the marker prints `none`. It only reads. On both backends.

**The sub-topics go through the flow**

19. **No product Go, every other rule.** Given the rendered gatekeeper SOUL and the rendered
    `policy.yaml` of the template profile, then: the `product-go-no-go` rule keeps its `when` and
    `why` verbatim and is followed by the comment
    `# A sub-topic that forge.py issue-split creates from a split plan the owner approved never enters intake: that one Go covers it. Nothing else skips this rule.`;
    the gatekeeper SOUL says that a sub-topic (`issue-part` prints a piece) goes through every
    `spec`, `process`, `size` and `always` rule (`self-change`, `security`, `release`, ...)
    exactly as any topic, and that a sub-topic written by hand, by discovery or by any bot is
    an ordinary topic (`issue-part` prints `none`) and gets its product Go. No `skip_` key or
    other policy key is added by this spec.
20. **Entry label.** Given criterion 11, then the sub-topics enter at `factory:ready-for-spec`
    (with `factory:blocked` when they wait), the input label of spec: the next spec run takes
    sub-topic 1; the others wait until release's waiting-topics scan unblocks them (unchanged).
21. **The parent.** Given `squad/labels.yaml`, then it holds
    `factory:split` with description `Split into sub-topics; closed with its last piece's release`.
    No automation's precheck names `factory:split` (no bot takes the parent). The parent stays
    open with `factory:split` until release closes it (criterion 23) or the gatekeeper closes it
    (criterion 25).

**Part 4: released once, at the end**

22. **What "inactive" means.** Given the rendered po and release SOULs and `docs/bots/po.md`,
    then they define a merged piece as **inactive** when **no user entry point reaches it and
    no user documentation mentions it**: nothing a user runs, opens or reads calls or names it.
    For this kit, that is: no rendered bot instruction (`bots/*/SOUL.md`, `COMMON.md`),
    `automations.yaml`, `labels.yaml`, `FLOW.md` or `policy.yaml` names it, and `README.md`,
    `docs/` and `site/` do not mention it; helper code (for example a new `forge.py` verb no bot
    calls) may exist. Each plan states, in `inactive`, the concrete check for that piece, and the
    helper copies it as the piece's last acceptance criterion, so the piece's spec and tests
    check it. The last piece's `activates` criterion turns the feature on and documents it.
    *Why this meaning:* "not rendered by `render.py`" would forbid the helper code a piece may
    need, and "not announced" alone would let users meet a half-built behaviour; "unreachable and
    undocumented" works for any product a squad builds, and each piece makes it testable.
23. **Release of a piece.** Given the rendered release SOUL, then before step 3 it runs
    `python3 {{squad_home}}/forge.py issue-part -R {{repo}} <t>` and:
    - prints `part of #<p> piece <k> of <N>` with `k < N`: steps 1 and 2 as today (check,
      merge); **no** version, tag, GitHub Release, notes, `CHANGELOG.md` entry, deploy check or
      feedback-issue message; comment `### 🚀 release — Merged, inactive` on `#<t>` ("piece k of
      N of #p, merged; users see it with piece N"); post on `#<p>` the internal line
      `Piece <k> of <N> merged (#<t>), inactive.`; close `#<t>` as completed and hand it to
      `factory:released`; then step 7 (the waiting-topics scan) as today.
    - `k = N`: steps 1 to 7 as today; the notes announce the whole feature, link `#<p>` and list
      the pieces; then comment "Shipped in vX.Y.Z" on `#<p>`, close it as completed, remove
      `factory:split`, and run step 6's feedback-issue handling for `#<p>`'s feedback issues too.
    - `none`, or the call fails: today's steps, unchanged (a failure is escalated as today).
    The `release` rule still gates every piece's merge (the gatekeeper's "After review" bullet is
    unchanged).
24. **Policy files.** Given `templates/.factory/policy.yaml` and
    `examples/la-douloureuse/.factory/policy.yaml`, then each holds the comment of criterion 19
    right after the `product-go-no-go` rule's `why` line, and still parses. This repo's
    `.factory/policy.yaml` is not changed (protected); `CHANGELOG.md` says to copy the comment.
25. **No-go on a piece.** Given the rendered gatekeeper SOUL, then on `human:no-go` for a topic
    whose `issue-part` prints a piece, after today's steps it comments on the parent naming the
    dropped piece; when that piece is the last one (`k = N`), it also closes the parent as not
    planned and runs today's feedback-issue handling for the parent.

**Docs and frozen checks**

26. **Docs.** Given `docs/bots/po.md`, `docs/bots/gatekeeper.md`, `docs/bots/release.md`,
    `docs/how-it-works.md` and `CHANGELOG.md`, then po.md has a section "Large topics" with the
    three signals and their thresholds, the plan block's keys and the 3-5 rule; gatekeeper.md
    names `issue-split` and refusals; release.md names "inactive" with criterion 22's meaning;
    the `forge.py` docstring lists `split-check`, `issue-split` and `issue-part`; the CHANGELOG's
    latest section links #67 and says it works the same on GitHub and GitLab.
27. **Existing checks changed on purpose.** The tests role refreshes, from the new render and
    with a header comment naming #67: the 9 lines of `tests/fixtures/render.before-38.sha256` for
    `bots/po`, `bots/gatekeeper` and `bots/release` (three profiles), and
    `tests/fixtures/render.before-54/bots/{po,gatekeeper,release}/SOUL.md` and `labels.yaml`.
    Every other existing check of `tests/` passes unchanged, the #54 step 5 sentence included.

## Out of scope

- Any forge-specific link: GitHub sub-issues, GitLab linked, child or related items, epics,
  tasks, milestones used as parents. Links are plain text in bodies, the same on every forge.
- Splitting without the owner's single Go, or from an unapproved, edited or hand-written plan.
- Any wider product-Go exception: discovery's topics, sub-topics written by hand or by a bot,
  owner topics beyond #54's rule.
- A bot writing a `Depends on` or `Part of` line; changing `COMMON.md`'s dependency rule.
- Nested splits (a piece split again), re-planning a split after the Go (the owner files a new
  topic), and merging or reordering pieces after creation.
- A feature switch mechanism in the kit (flags, settings): "inactive" is criterion 22's contract.
- Changes to spec, spec-review, tests, dev, review, discovery and foreman instructions,
  `automations.yaml` and `squad/FLOW.md`.
- The GitLab backend itself, `issue-create` and `comment-create` (#45); the board (#47).
- Edits to this repo's root `.github/` and `.factory/`.

## Technical impact

- **This topic is itself L** (four parts, po, gatekeeper, release, the policy and `forge.py`).
  It is not split (the mechanism does not exist yet); the owner chose one topic.
- **Precondition: #45 merged on `main`.** `issue-split` uses #45's `issue-create`,
  `comment-create`, its GitLab backend, its trust test and its fake `glab`. If #45 is not on
  `main` when this topic reaches tests, the tests role escalates instead of writing the GitLab
  half.
- **`squad/split.py`** (new, forge-neutral, stdlib only): parse and validate the block, refuse
  laundered lines (imports `numbers()` and `FENCE` from `squad/deps.py`, not copied), compute the
  hash, render the sub-topic body and the split-done comment, parse the `factory:part` marker.
  `squad/render.py` copies it into the squad home like `deps.py`.
- **`squad/forge.py`**: verbs `split-check`, `issue-split`, `issue-part` in `VERBS` and the
  docstring; exit 5 "refused" for the first two; backend methods to read one comment by id
  (GitHub `repos/<r>/issues/comments/<id>`; GitLab `projects/<P>/issues/<n>/notes/<id>`), to list
  issues created since a time (GitHub `repos/<r>/issues?state=all&since=<t>`, pull requests
  dropped; GitLab `projects/<P>/issues?created_after=<t>&scope=all`), every page. `squad/forge_gitlab.py`
  (#45) gets the GitLab side.
- **Instructions**: `squad/bots/po/SOUL.md` (size signals, split plan, pin, one Needs a human),
  `squad/bots/gatekeeper/SOUL.md` (Input 2 split branch, piece no-go, sub-topics and the policy),
  `squad/bots/release/SOUL.md` (piece branch before step 3). `squad/labels.yaml`: `factory:split`.
- **Policy**: `templates/.factory/policy.yaml` and the example's, one comment line each.
- **Stored data**: issue bodies and comments only (the marker formats above); no local state
  file. `taken.json` and `claim.lock` unchanged in format.
- **Tests**: `tests/split_topics.sh`, run by `tests/test.sh`; fixtures refreshed per criterion 27.
- **Docs**: `docs/bots/po.md`, `gatekeeper.md`, `release.md`, `docs/how-it-works.md`,
  `CHANGELOG.md`.
- **No new dependency**: Python stdlib (`json`, `hashlib`, `re`) and the existing `gh` / `glab`.

## Risks

- **self-change**: this topic changes `squad/` and `templates/`; its PRs are read by the owner at
  the release gate, as for any such change. Each piece of a future split that touches those
  paths escalates the same way.
- **product-go-no-go**: the exception could widen by accident. Mitigation: it is structural (only
  `issue-split` creates labelled sub-topics, only after the gatekeeper's relay of a `human:go`
  on a pinned plan), and `issue-part` trusts only a marker in a body by a trusted author, so a
  hand-written "Part of" gets no special treatment anywhere.
- **security** (untrusted text, permissions): a stranger's words could reach a sub-topic body
  through the plan, or a later plan edit could add a dependency. Mitigation: the helper refuses
  dependency, `Part of`, HTML comment and fence lines in plan fields, the pin refuses any edit
  after the question, and the escalation itself must be unedited. Residual: anyone holding the
  squad's token can edit both the plan and its escalation; the edit then shows on the forge, and
  this is the same trust model as every `human:go` today.
- **release**: every piece's merge still needs the owner's `release` Go. A release of another
  topic between pieces ships inactive code; its version counts the pieces' `feat:` commits, so a
  fix-only release may become a minor one. Accepted: semver stays monotonic and nothing visible
  changes.
- **untrusted-instructions**: unchanged; po applies it to the parent at intake, before any plan.
- **user-data**: none; no stored user data changes.
- An inactive piece that is not really inactive: caught by its own `inactive` criterion in its
  spec and tests, and by review.

## Open questions

