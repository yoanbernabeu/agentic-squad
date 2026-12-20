# Spec #35: a stale lock is brought to the owner

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/35. Human decision: **Go**, given by
Yoan in Orca and [relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/35#issuecomment-7887749975)
(gatekeeper relay: [comment](https://github.com/yoanbernabeu/agentic-squad/issues/35#issuecomment-7887761216)).
The answers bind this spec:

- **Default limit: 6 hours.** The limit is a field of `.factory/project.yaml`; it can be changed
  or turned off, and an invalid value stops the render, as `schedule.every_minutes` does.
- **Who releases the lock: the owner.** After the escalation, the owner's relayed `human:go`
  releases it: the gatekeeper relays it, removes `factory:in-progress`, and the topic goes back
  to its input label (the `<!-- factory:next=... -->` marker). **The squad never releases a lock
  on its own.**
- **Feedback issues locked by discovery** (`support` issues) are in scope, not only topics.

How the code works today (checked on `main` at `ca2ce77`, v0.15.0, with #41 merged):

- `squad/automations.yaml`: ten automations. Eight prechecks (po, spec, spec-review, gatekeeper
  "Checkpoints", tests, dev, review, release) run `forge.py issue-take … --without
  factory:blocked --lock factory:in-progress`: the lock is taken **before** the bot starts (#41),
  so a run that never starts leaves a lock too. "Triage feedback" (discovery) uses `issue-next`
  and takes no lock in its precheck; discovery locks each feedback issue itself with
  `issue-claim … --with <support_label> --without <support_label>:triaged --lock
  factory:in-progress` (`squad/bots/discovery/SOUL.md` step 1). "Relay human decisions"
  (gatekeeper) counts `--with factory:needs-human --any human:go,human:no-go --without
  factory:in-progress`, then the bot locks each issue with `issue-claim … --with
  factory:needs-human --any human:go,human:no-go --lock factory:in-progress`
  (`squad/bots/gatekeeper/SOUL.md`, Input 2). So nine roles can leave a lock behind, the brief's
  count is right.
- **Consequence for this spec:** the relay precheck leaves out every issue that carries
  `factory:in-progress`, and `issue-claim` refuses an issue already locked. A topic escalated
  **with its stale lock still on** is therefore never seen by "Relay human decisions". The go of a
  stale lock cannot go through Input 2 as it is: it goes through the new scan (criteria 15-17),
  and Input 2 learns to recognise a stale-lock escalation whose lock is already gone
  (criterion 19).
- `squad/bots/COMMON.md`, "The issue protocol": a bot removes only the lock it holds (step 4
  hand-over, step 5 escalation, both in one `issue-labels` command). No instruction removes a lock
  another run set. Only discovery cleans up, and only its own claims after a forge error.
- `squad/forge.py`: verbs `issue-take`, `issue-taken` (with `taken.json`), `issue-claim`,
  `issue-labels`, `comments` (through `comments.py`, trusted authors only). `take_list(repo,
  label)` lists the open issues carrying a label (`gh issue list -R <repo> --state open --label
  <l> --limit 1000 --json number,labels`). No verb reads an issue's events today. `comments.py`
  reads `gh api --paginate <endpoint>` and parses the concatenated JSON pages (`parse_pages`); it
  prints each trusted comment as `--- comment <id> by @<login> (<ASSOC>) at <time>` then its URL,
  then its body.
- `squad/render.py`: `every_minutes_of()` validates `schedule.every_minutes` (absent or null →
  absent; bool, non-int or a value outside the list → `fail("<path>: schedule.every_minutes must
  be one of …, got <value>")`), called from `load_project()`; `triggers()` gives the three
  trigger placeholders. `large_diff_lines` is validated inline in `load_project()`.
- `squad/bots/foreman/SOUL.md` step 5 and "sync": the foreman creates or edits the automations of
  `automations.yaml` and **never removes** one unless the owner asks. An automation that
  disappears from the file would keep running on servers already synced: turning the check off
  must therefore keep the automation and make its precheck skip every run (criterion 5).
- `docs/troubleshooting.md` "A topic keeps `factory:in-progress` and no bot works on it" gives the
  manual fix and says "an automatic cleanup is #35".
- The precedent for a periodic scan is the gatekeeper's and release's **waiting-topics scan**
  (#36): a list, one read per candidate, one comment per finding, a `factory:needs-human`
  escalation with **Rule:** `none: dependency closed as not planned` and the markers
  `<!-- factory:next=<step> -->` and `<!-- factory:unblock -->`. This spec follows its shape.
- `docs/configuration.md`, `templates/.factory/project.yaml`, `squad/FLOW.md` rule 5 and
  `.claude/skills/install-squad/SKILL.md` ("creates the 10 automations") describe ten
  automations.

### How a live run is told apart from a dead one: it is not, and it need not be

GitHub records when the lock was set (the issue's `labeled` event) and nothing about which run
holds it. Orca gives no cheap, reliable signal either: a run is a conversation of a bot, the
precheck that took the lock is not linked to it, and a scheduled run's state is not readable from
the forge helper. Checking runs would mean a new Orca dependency in `forge.py` and a guess.

The limit plus the owner is enough, because **nothing is released without the owner**:

- the scan only adds `factory:needs-human` and comments; the lock and every other label stay, so
  a live run past the limit goes on and hands over as usual (criterion 18 covers the hand-over
  after an escalation);
- the escalation asks the owner to check that no run is still working on the topic (the bot is
  named) before saying Go.

## User story

As a squad owner whose squad runs headless, I want a lock older than a limit I choose to be
brought to me once, with the role, the time it was set and the last comment, so that a dead run
costs me at most the limit plus one scan instead of a topic that waits forever in silence, and a
live run is never interrupted.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, with no network. "The fake `gh`" is first on
`PATH`, logs every call (its argv) and answers from a state file of issues (number, state, label
names), as #41's fake does, plus:

- `issue list -R <repo> --state open --label <l> --limit 1000 --json number,labels` (#41's
  `take_list`);
- `api --paginate repos/<repo>/issues/<n>/events`: the issue's events from a fixture, as GitHub's
  JSON (objects with `event`, `label.name`, `created_at`), possibly split into several pages
  printed one after the other;
- `api --paginate repos/<repo>/issues/<n>/comments`: the issue's comments from a fixture, with
  `author_association`, as #16's tests feed `comments.py`.

A test may make any of these calls exit 1. Times in the fixtures are written relative to the
moment the test runs (for example "now minus 6 h"), in GitHub's format `YYYY-MM-DDTHH:MM:SSZ`.
"The home" is a folder holding copies of `forge.py` and `comments.py` and a GitHub `forge.json`,
as #33 and #41 build it. "The example" is `examples/la-douloureuse` rendered as `tests/test.sh`
renders it.

### The field `lock_timeout_hours`

1. **Name and format.** `.factory/project.yaml` takes an optional top-level key
   `lock_timeout_hours`: a whole number of hours, from **1 to 168**, or **0** to turn the check
   off. Absent or `null`: **6**. The name says the unit, as `large_diff_lines` and
   `schedule.every_minutes` do; hours fit a limit that must exceed a slow but healthy run with its
   CI round trips.
2. **Invalid values stop the render.** Given the example with `lock_timeout_hours` set to each of
   `-1`, `169`, `1.5`, `"6"`, `6h`, `true`, `false`, `[6]` and `{h: 6}`, when it is rendered,
   then `render.py` exits non-zero, writes nothing into `--out`, and stderr holds exactly one
   line `render: <path>: lock_timeout_hours must be a whole number of hours from 1 to 168, or 0 to
   turn the check off, got <repr>`, where `<path>` is the profile's path and `<repr>` is Python's
   `repr()` of the value read by `yaml.safe_load` (as `every_minutes_of()` does). `--print-home`,
   `--claim` and `--print-agents` fail the same way (the check is in `load_project()`).
3. **Valid values render.** Given the example with the key absent, `null`, `0`, `1`, `6` and
   `168`, the render succeeds, and the eleventh automation's precheck (criterion 4) holds
   `--hours 6`, `--hours 6`, `--hours 0`, `--hours 1`, `--hours 6` and `--hours 168` respectively.
   With the key absent, every file of `--out` except `automations.yaml`, `FLOW.md`,
   `bots/<gatekeeper>/SOUL.md` and `forge.py` (copied as is, and it gains `issue-stale`) is byte
   for byte what `main` at `ca2ce77` renders. Both renders are given the same `--out`, `--clone`
   and `--kit` values (the rendered text holds them: `{{squad_home}}`, `{{clone}}` and
   `{{kit}}`), so the comparison does not depend on the checkout either render runs from.

### The automation

4. **An eleventh automation, last.** Given the example rendered (key absent), then
   `automations.yaml` holds **eleven** automations; the first ten are, in order, the ten of
   `main` at `ca2ce77` (rendered with the same `--out`, `--clone` and `--kit` values, as in
   criterion 3), each key unchanged (bot, name, trigger, precheck, prompt, model when set); the
   eleventh is exactly:
   - `bot`: the gatekeeper's bot name (`gatekeeper`, or `<prefix>-gatekeeper`);
   - `name`: `Stale locks` (`<prefix>: Stale locks` with a `bot_prefix`, as #24 names the others);
   - `trigger`: criterion 6;
   - `precheck`, after the YAML folding, exactly (with `<home>`, `<repo>`, `<hours>` and
     `<support>` filled):
     `python3 <home>/forge.py issue-stale -R <repo> --lock factory:in-progress --hours <hours> --inputs factory:intake,factory:ready-for-spec,factory:spec-changes,factory:spec-review,factory:gate,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:ready-to-release,<support> --asked factory:needs-human --go human:go --no-go human:no-go`;
   - `prompt`: `Locks older than the limit wait for the owner, or the owner decided on one. Apply your SOUL.md.`;
   - `model`: the gatekeeper role's model when `roles.gatekeeper.model` differs from `model`
     (as #38 does for the other two gatekeeper automations), else none.
5. **Off means no scan.** Given `lock_timeout_hours: 0`, the eleventh automation is still
   rendered (the foreman never removes an automation, see Context), with `--hours 0`. When that
   precheck runs (`bash -c "<precheck>"`) in the home, it exits **4**, prints nothing on stdout,
   prints `forge: issue-stale: the check is off (--hours 0)` on stderr, and the fake `gh` logged
   **no** call. The run is therefore skipped, and no comment or label change can come from it.
6. **How often.** The eleventh trigger is `*/10 * * * *` when `schedule.every_minutes` is absent
   or at most 10; with `every_minutes` 12, 15, 20, 30 or 60 it is that value's cron
   (`*/12 * * * *`, `*/15 * * * *`, `*/20 * * * *`, `*/30 * * * *`, `0 * * * *`). The other ten triggers are
   exactly as #40 renders them. (A scan every 10 minutes costs one list call plus one events call
   per locked issue; a decision on a stale lock is acted on within 10 minutes.)

### The verb `issue-stale`

7. **Syntax.** `forge.py issue-stale -R <repo> --lock <label> --hours <n> --inputs <labels>
   --asked <label> --go <label> --no-go <label>`, every option required. `<n>` is a whole number
   0 to 168 without leading zeros (`0` alone is allowed); anything else is a usage error. A
   `--lock` value that is also in `--inputs`, or equal to `--asked`, `--go` or `--no-go`, is a
   usage error. Usage errors exit 2 and config errors exit 3, with no `gh` call, as for every
   verb. The docstring at the head of `forge.py` lists the verb, says what it prints and gives its
   exit codes (0: at least one line printed; 4: nothing to do, or the check is off; 1: a forge
   failure and nothing printed).
8. **What it reads.** With `--hours` ≥ 1, the verb runs, in this order: the list
   `gh issue list -R <repo> --state open --label <lock> --limit 1000 --json number,labels`; then,
   for each listed issue carrying `<lock>`, in ascending number order, `gh api --paginate
   repos/<repo>/issues/<n>/events`; then, **only for an issue whose lock is stale** (criterion 9),
   its trusted comments, through `comments.py` exactly as the `comments` verb runs it. A fresh
   lock costs no comments call. Closed issues are never read (the list is of open issues). No
   call changes anything on the forge: the verb only reads, and it takes no file lock and writes
   no file (`taken.json` is not touched).
9. **The lock's age.** The lock was set at the `created_at` of the **latest** event whose `event`
   is `labeled` and whose `label.name` is `<lock>`, across every page. Other events (an
   `unlabeled`, another label, a comment) do not count. The age is `now − set`; the lock is
   **stale** when the age is **≥** `<hours>` × 3600 seconds.
   - Given a lock set exactly `<hours>` hours before the test starts: stale (the boundary is
     inclusive). Given one set `<hours>` hours minus 60 s before: fresh, nothing printed for it,
     no comments call for it.
   - **Relabeled:** given events `labeled` 10 h ago, `unlabeled` 9 h ago, `labeled` 1 h ago (the
     lock removed by hand, then taken again), with `--hours 6`: fresh; the time is the 1 h one.
     Given the same with the latest `labeled` 7 h ago: stale, set 7 h ago.
   - **Event missing:** given an issue carrying `<lock>` with no such event in its events (an
     unexpected gap in GitHub's data): the lock is treated as stale, its set time is the word
     `unknown` and its age `-`. It is never silently skipped.
   - The age printed is the whole number of minutes, rounded down.
10. **What it prints.** For each stale lock, in ascending number order, at most one line
    `#<n> <action> <set> <age> <label>` (one space between fields, a newline after), from the
    first case that applies. `<M>` is a trusted comment that holds, on a line of its own
    (surrounding whitespace ignored), `<!-- factory:stale-lock=<set> -->` with this lock's
    `<set>`; when several do, the latest one. `<R>` is the same for
    `<!-- factory:stale-relay=<set> -->`.
    1. `<R>` exists → nothing (the relay notice is given, criterion 20).
    2. `<M>` exists, and the issue carries `--asked` and `--no-go` (with or without `--go`) →
       action `no-go`, `<label>` the value of `<M>`'s `<!-- factory:next=<label> -->` line, or
       `-` when it has none.
    3. `<M>` exists, and the issue carries `--asked` and `--go` → action `go`, `<label>` as in 2.
    4. `<M>` exists otherwise → nothing (the owner was asked once for this lock; it waits for
       them, or they answered No-go).
    5. No `<M>`, and the issue carries `--asked` and `--go` or `--no-go` → action
       `escalate-relay`, `<label>` the first label of `--inputs`, in the order given, that the
       issue carries, or `-` when it carries none, as in 6 (the owner already decided on the
       topic, and a run holding the lock died: a gatekeeper relay run after its claim, or the
       input label's bot, which `COMMON.md` step 5 leaves next to `factory:needs-human` and whose
       `issue-take` does not leave out `factory:needs-human`; criterion 20).
    6. Otherwise → action `escalate`, `<label>` the first label of `--inputs`, in the order
       given, that the issue carries, or `-` when it carries none. This holds whether or not the
       issue carries `--asked` or `factory:blocked`.
    A marker for **another** set time (an earlier lock of the same issue) does not count: a later
    lock is escalated again, once. Only trusted comments count: given the marker in a comment by
    an author with `author_association` `NONE` or `CONTRIBUTOR`, the lock is escalated
    (action `escalate`).
11. **Exit codes.** At least one line printed → exit 0. None, and every read succeeded → exit 4,
    nothing on stdout, `forge: issue-stale: no stale lock to act on` on stderr. A failed list (non
    zero, or not the expected JSON) → exit 1 with `forge: issue-stale: could not list the issues
    with <lock>` and no other call. A failed events or comments read for one issue → `forge:
    issue-stale: could not read #<n>` on stderr, that issue skipped, the others still read; then
    exit 0 if a line was printed, else 1. The forge's own exit code is never passed through.
12. **Worked example.** Given `--hours 6`, the support label `support`, and:
    - #3 locked 7 h ago, with `factory:ready-for-dev`, no marker;
    - #4 locked 1 h ago, with `factory:in-review`;
    - #5 locked 8 h ago, with `support`, no marker;
    - #6 locked 9 h ago, with `factory:ready-for-tests`, `factory:needs-human`, and a trusted
      comment holding `<!-- factory:stale-lock=<#6's set> -->` and
      `<!-- factory:next=factory:ready-for-tests -->`;
    - #7 locked 10 h ago, with `factory:ready-for-tests`, `factory:needs-human`, `human:go`, and
      a trusted comment holding its own `<!-- factory:stale-lock=<#7's set> -->` and
      `<!-- factory:next=factory:ready-for-tests -->`;
    - #8 locked 10 h ago, with `factory:ready-for-dev`, `factory:needs-human` and
      `human:no-go`, no marker;
    - #9 locked 12 h ago, with `factory:intake` and `factory:blocked`, and a trusted marker for a
      set time 30 h ago (an earlier lock);
    then stdout is exactly, in this order:
    `#3 escalate <set3> 420 factory:ready-for-dev`, `#5 escalate <set5> 480 support`,
    `#7 go <set7> 600 factory:ready-for-tests`, `#8 escalate-relay <set8> 600 factory:ready-for-dev`,
    `#9 escalate <set9> 720 factory:intake`; exit 0; #4 got no comments call; #6 printed nothing
    (case 4).
    (Ages allow ±1 minute for the time the test takes.)

### The gatekeeper's scan (Input 3 of its SOUL)

The rendered gatekeeper SOUL holds an **Input 3: stale locks** section; the criteria below check
its text in the rendered `bots/<gatekeeper>/SOUL.md` (fixed strings, the commands with the
example's home, repo and support label filled).

13. **The run.** Input 3 says to run the automation's command (criterion 4, the same text with
    `--hours {{lock_timeout_hours}}` filled) and to act on each printed line; exit 4 → end the run
    with no comment and no label change; exit 1 → say so, quoting the forge's message, and act on
    no line. Before acting on a line, run the command again and act only if that line is still
    printed (another run may have acted meanwhile). The scan takes **no** lock on the issues it
    handles (they already carry one) and never runs `issue-claim` or `issue-take` for them.
14. **The roles.** Input 3 holds the table of the input label to the role that holds the lock:
    `factory:intake` → po; `factory:ready-for-spec` and `factory:spec-changes` → spec;
    `factory:spec-review` → spec-review; `factory:gate` → gatekeeper; `factory:ready-for-tests` →
    tests; `factory:ready-for-dev` → dev; `factory:in-review` → review;
    `factory:ready-to-release` → release; the support label → discovery; `-` → "a role I cannot
    tell". The bot name shown to the owner carries the `bot_prefix`, as everywhere.
15. **`escalate`.** Input 3 says: first add `factory:needs-human` with exactly `python3
    <home>/forge.py issue-labels -R <repo> <n> --add factory:needs-human` (no `--remove`: the
    lock, the input label and `factory:blocked` stay), then post a comment in the policy's format,
    then ask the owner in Orca, as for every escalation. The label goes **before** the comment: a
    run that dies between the two leaves no marker, so the next scan escalates the lock again
    (criterion 10, case 6 applies whether or not the issue carries `--asked`) and the issue gets
    exactly one comment; the reverse order would leave a marker with no label and no question,
    which no later scan acts on. The comment template in the SOUL is:
    ```
    ### 🛡️ Needs a human
    **Rule:** none: stale lock  ·  **Question:** <role> (`<bot name>`) has held `factory:in-progress` on this issue since <set> (<age>): release the lock?
    **Context:** No bot removes a lock it did not set, so this issue waits for you. Last trusted comment: <link>. Before you say Go, check in Orca that no `<bot name>` run is still working on it.
    **If `human:go`:** the lock is removed and the issue goes back to `<label>`, where <role> takes it again  ·  **If `human:no-go`:** the lock stays and nothing else changes; this lock is not raised again
    <!-- factory:next=<label> -->
    <!-- factory:stale-lock=<set> -->
    ```
    `<age>` is written as hours and minutes from the printed minutes (`420` → `7 h 00 min`);
    `<set>` is the printed value as is (`unknown` → the text says "since an unknown time" and
    `<age>` is left out, the marker keeps `unknown`); `<link>` is the URL of the last comment the
    trusted helper prints for the issue (`python3 <home>/forge.py comments -R <repo> issue <n>`),
    or "none". With `<label>` `-`, the `factory:next` line is left out and the **If `human:go`**
    part says "the lock is removed; no label is added". The SOUL says the comment quotes no issue
    or comment text: only labels, times, the role and a link.
16. **`go`.** Input 3 says: in one command, remove the question, the decision and the lock, and
    put the issue back to its input label: exactly `python3 <home>/forge.py issue-labels -R
    <repo> <n> --remove factory:needs-human,human:go,factory:in-progress --add <label>` (without
    `--add <label>` when the label is `-`); `factory:blocked` is never removed. Then comment
    `### 🛡️ gatekeeper — Decision relayed`: "Human decision: Go ✅, the lock is released, back to
    `<label>`", quoting any comment the owner left (trusted authors only).
17. **`no-go`.** Input 3 says: remove the question and the decision, nothing else: exactly
    `python3 <home>/forge.py issue-labels -R <repo> <n> --remove factory:needs-human,<the human
    labels it carries>` (`human:no-go`, and `human:go` too when both are there). The lock, the
    input label and `factory:blocked` stay; the issue is **not** closed, no PR or feedback issue is
    closed, and the waiting-topics scan is not run (unlike Input 2's no-go). Then comment
    `### 🛡️ gatekeeper — Decision relayed`: "Human decision: No-go, the lock stays; it will not be
    raised again". The verb then prints nothing more for this lock (criterion 10, case 4).
18. **A live run that finishes after the escalation.** Nothing in this spec changes the hand-over
    (`COMMON.md` steps 4 and 5): a run that is in fact alive removes its own lock as usual. Then
    the stale lock is gone, the issue is no longer listed by `issue-stale`, and its
    `factory:needs-human` (with any later `human:*`) is handled by Input 2 (criterion 19). Given
    the worked example's #3 after its escalation, then its labels changed by a hand-over
    (`factory:ready-for-dev` and the lock removed, `factory:in-review` added): `issue-stale`
    prints nothing for #3.
19. **Input 2 and a stale-lock escalation.** Input 2 (human decisions) says: when the last
    escalation holds `<!-- factory:stale-lock=... -->`, the lock it asked about is already gone
    (Input 2 only sees issues without a lock), so on `human:go` **or** `human:no-go`: remove
    `factory:needs-human`, the human label and the relay's own lock in one command, exactly
    `python3 <home>/forge.py issue-labels -R <repo> <t> --remove factory:needs-human,<human
    label>,factory:in-progress`; add **no** `next` label; close nothing; comment
    `### 🛡️ gatekeeper — Decision relayed` saying the lock was already released (its run
    finished, or by hand) and nothing else changes. The rest of Input 2 is unchanged.
20. **`escalate-relay`: a dead run on a decided topic.** Input 3 says: post a comment
    `### 🛡️ gatekeeper — Stale lock` (not a "Needs a human", so Input 2's "last escalation" and
    its `factory:next` stay those of the owner's earlier question) that says `factory:in-progress`
    has been held since `<set>` (`<age>`) while the owner's decision waits; that the lock is held
    either by <role> (`<bot name>`), from the printed `<label>` through the criterion 14 table, or
    by the gatekeeper's relay of the decision (`<gatekeeper bot name>`); that the decision label
    stays; that the owner should check in Orca that no run of **either** bot is still working on
    the issue before saying Go; and that the decision will be relayed once the lock is gone: by
    the owner's Go in Orca, or by removing `factory:in-progress` by hand once neither run is
    alive; with the last trusted comment's link and the line
    `<!-- factory:stale-relay=<set> -->`. With `<label>` `-`, the first holder is "a role I
    cannot tell", and the gatekeeper relay is still named. No label change.
    Then ask the owner in Orca. On a Go **in Orca**, the gatekeeper relays it (a `### 🛡️
    gatekeeper — Decision relayed` comment quoting the answer) and removes the lock only:
    exactly `python3 <home>/forge.py issue-labels -R <repo> <n> --remove factory:in-progress`;
    then "Relay human decisions" relays the earlier decision as usual. On a No-go: the relayed
    comment, no label change.
21. **Exactly once, end to end.** With the fake `gh` and comments that the test appends as the
    SOUL would post them (the comment of criterion 15, by an `OWNER` author): given #3 of the
    worked example, a first `issue-stale` prints `#3 escalate …`; after `factory:needs-human`
    and then the comment are added, a second and a third run print nothing for #3 (exit 4 when
    alone). After `human:go` is added: `#3 go … factory:ready-for-dev`. After the criterion 16
    command: #3 is no longer listed (no lock). After a new lock 7 h later (a new `labeled` event):
    `#3 escalate <new set> …` again, once. Given `factory:needs-human` added but the comment not
    posted (a run that died in between): the next run prints `#3 escalate …` once more (case 6:
    no marker, whatever `--asked`), and after the comment is added, nothing; #3 ends with exactly
    one comment.
22. **Feedback issues.** Given an open issue with `support` and the lock, set 7 h ago, and the
    `escalate` → `factory:needs-human` → comment → `human:go` sequence of criterion 21, then the
    `go` line's label is `support`, and the criterion 16 command is `--remove
    factory:needs-human,human:go,factory:in-progress --add support` (the issue keeps `support`,
    without `support:triaged`, so discovery triages it again). With a custom `support_label:
    feedback`, the precheck's `--inputs` ends with `,feedback` and the line's label is `feedback`.

### Shared rules, flow and docs

23. **The squad never releases a lock on its own.** The rendered gatekeeper SOUL's Input 3 says
    the scan never removes `factory:in-progress` except on the owner's Go (criterion 16) or a Go
    in Orca (criterion 20). `COMMON.md`'s rule "only `issue-claim` and the precheck's
    `issue-take` add `factory:in-progress`" is unchanged.
24. **FLOW.md.** The rendered `FLOW.md` rule 5 adds that a lock older than `lock_timeout_hours`
    (6 by default) is brought to the owner once by the gatekeeper's "Stale locks" automation, and
    is released only on the owner's Go. The team table's gatekeeper row lists stale locks among
    what it watches.
25. **`docs/configuration.md`** has a `lock_timeout_hours` row: optional, 6 by default; whole
    hours from 1 to 168; 0 turns the check off (the "Stale locks" automation stays and is
    skipped); any other value stops the render; takes effect on the next sync; a lock older than
    the limit is brought to you once as a "Needs a human", and Go releases it. The
    `schedule.every_minutes` row says it sets the ten work automations, and that "Stale locks"
    runs every 10 minutes, or every `every_minutes` when that is larger.
26. **`docs/troubleshooting.md`**, "A topic keeps `factory:in-progress` and no bot works on it":
    no longer says "an automatic cleanup is #35"; says that with the check on, the gatekeeper
    brings a lock older than `lock_timeout_hours` to you once (a "Needs a human" naming the role,
    since when and the last comment), Go releases it and the topic goes back to its input label,
    No-go keeps it; and that with the check off (`0`), or before the limit, the manual fix stays.
    The rest of the entry (`taken.json`) is unchanged.
27. **Template and skill.** `templates/.factory/project.yaml` has a `lock_timeout_hours: 6` line
    with a comment (whole hours, 0 turns it off), and its `schedule` comment no longer says "all
    ten automations" without naming "Stale locks". `.claude/skills/install-squad/SKILL.md` says
    11 automations where it said 10. The template still renders (criterion 3).
28. **No forbidden line.** No file this change adds or edits (the SOULs, FLOW, docs, template,
    this spec) holds a line that, after up to 3 spaces and an optional `- ` or `* `, starts with
    the words "depends on" (case ignored); the comment templates of criteria 15, 16, 17, 19 and 20
    hold none either.

## Out of scope

- Releasing a lock without the owner, after any delay.
- Telling a live run from a dead one: killing, probing or reading Orca runs (see Context).
- Cleaning up `taken.json`: `issue-taken` already drops a number that is no longer its own.
- GitLab or any other forge: the verb has a GitHub backend only, like the others.
- Changes to `.github/` or `.factory/` in this repo (its own profile keeps the default 6 h).
- The fact that `COMMON.md` step 5 leaves a bot's input label next to `factory:needs-human`.
- A guard against two "Stale locks" runs acting on the same line at the same moment, beyond the
  re-check of criterion 13 (see Risks).

## Technical impact

- `squad/render.py`: `lock_timeout_hours_of(path, data)` next to `every_minutes_of()` (same
  style: absent or `null` → 6; `bool`, non-`int`, or outside 0-168 → `fail(...)`), called from
  `load_project()`; placeholders `{{lock_timeout_hours}}` and `{{trigger_stale}}` in
  `variables()` (`triggers()` gives the fourth trigger).
- `squad/automations.yaml`: the eleventh automation, "Stale locks", last; the head comment
  mentions it.
- `squad/forge.py`: the verb `issue-stale` (docstring, `VERBS`, `parse()` checks, a function
  like `take()`), and two backend methods: `stale_events(repo, n)` → `["gh", "api",
  "--paginate", f"repos/{repo}/issues/{n}/events"]` and the reuse of `take_list(repo, lock)`.
  The pages are parsed as `comments.py`'s `parse_pages` does (one JSON array per page). Comments
  are read by running `comments.py`, as the `comments` verb does. No new runtime dependency (the
  standard library and `gh`, already used).
- `squad/bots/gatekeeper/SOUL.md`: Input 3 (criteria 13-17, 20, 23); one paragraph in Input 2
  (criterion 19).
- `squad/FLOW.md` (rule 5, table), `docs/configuration.md`, `docs/troubleshooting.md`,
  `templates/.factory/project.yaml`, `.claude/skills/install-squad/SKILL.md`.
- Tests: a new `tests/stale_lock.sh` sourced by `tests/test.sh`. The checks of earlier specs that
  count **ten** automations or triggers (`tests/test.sh` "automations parse", #33 AC10, #40 AC1,
  AC2 and AC6, #41 AC21, and any other) are rewritten to check the first ten as before and the
  eleventh as criterion 4 says; the frozen v0.9.0 fixtures stay as they are.
- **Stored data:** no new file; `taken.json`, `claim.lock` and every existing file format are
  unchanged. The only new data is on GitHub: the comment markers `<!-- factory:stale-lock=<set>
  -->` and `<!-- factory:stale-relay=<set> -->`, `<set>` being GitHub's `created_at` of the
  lock's `labeled` event (`YYYY-MM-DDTHH:MM:SSZ`) or `unknown`.
- Cost: one list call per scan, plus one events call per locked issue, plus one comments call
  per stale lock; every 10 minutes by default (about 6 × (1 + locked issues) calls per hour).

## Risks

- **`self-change` (applies):** the PR changes `squad/` (render, the forge helper, the
  automations, the gatekeeper's SOUL, FLOW), `templates/` and `.claude/skills/`. A human reads the
  diff.
- **`security`:** comments are read only through the trusted helper (`comments.py`, via the
  verb or `forge.py comments`); a marker in an untrusted comment does not count (criterion 10),
  so nobody outside the repo can stop an escalation or fake a decision. The escalation quotes no
  issue or comment text (criterion 15); if a later change quotes untrusted text, it is quoted
  with `>`. No text written holds a line starting with "depends on" (criterion 28), so the scan
  never creates a dependency.
- **`user-data`:** no stored file format changes (Technical impact).
- **`new-dependency`:** none.
- **A live run past the limit (accepted):** it gets a needless "Needs a human". Nothing stops it:
  the lock stays until the owner says Go, and the escalation tells the owner which bot to check
  first. An owner with long healthy runs raises the limit.
- **Go while a run is in fact alive (accepted, owner's call):** the owner was told to check; if
  they say Go anyway, two runs may work on the topic. This is the same as today's manual fix.
- **Two "Stale locks" runs at once:** Orca can start a run while the previous one goes on (#40).
  The re-check before acting (criterion 13) narrows the window; a double comment is the worst
  outcome, never a released lock without a decision.
- **GitHub's events:** the lock time comes from the issue events API. A missing event is
  treated as stale (criterion 9), so a gap leads to an early question, never to silence.
- **`large-diff` (watch):** the verb, its tests and fixtures, and the rewrite of the "ten
  automations" checks; the gatekeeper checks the size at the checkpoint.

## Open questions

None.
