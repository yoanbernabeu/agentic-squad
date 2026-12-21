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
- **A Go in Orca arrives later than the notice.** After a "Stale lock" notice (criterion 20) the
  owner's Go reaches the gatekeeper in a later turn, possibly hours later. By then the lock the
  notice named may be gone (its run was alive and handed over, or the owner removed it by hand)
  and, since `issue-take` does not leave out `factory:needs-human`, a new run may hold a **new**
  lock. Unlike the `go` line, which needs `<M>` for the current set time and is re-checked
  (criterion 13), that Go names no lock: the gatekeeper therefore checks, with the verb
  `issue-locked-at` (criterion 31), that the lock it removes is the one the notice was about.
- `squad/bots/COMMON.md`, "The issue protocol": a bot removes only the lock it holds (step 4
  hand-over, step 5 escalation, both in one `issue-labels` command). No instruction removes a lock
  another run set. Only discovery cleans up, and only its own claims after a forge error.
- **A question can be pending under a stale lock.** Step 5 (and the gatekeeper's Input 1, which
  escalates through it) posts the "Needs a human", then removes the lock and adds
  `factory:needs-human`: the input label stays. Every `issue-take` precheck leaves out only
  `factory:blocked` and the lock, not `factory:needs-human`. So a topic waiting for the owner's
  answer to an ordinary question is locked again by its input bot's precheck, and if that run
  dies, the stale lock sits on top of a pending question. The scan must then not post a second
  "Needs a human": the owner's next `human:go`/`human:no-go` must keep its meaning for the
  earlier question (Input 2's `factory:next`, or the close on no-go). That case gets a "Stale
  lock" notice instead (criterion 10 case 6, criteria 20 and 22).
- `squad/bots/COMMON.md`, "Blocked topics": "A topic labelled `factory:blocked` … Only these
  actions touch it: …" lists the gatekeeper's relay, po's intake, the waiting-topics scan and
  discovery's duplicate link. COMMON.md is appended to every role's rendered SOUL except the
  foreman's (`render.py`), so a change to it changes those nine files.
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
   With the key absent, every file of `--out` except `automations.yaml`, `FLOW.md`, the
   `bots/<role>/SOUL.md` of the nine roles other than the foreman, and `forge.py` (copied as is,
   and it gains `issue-stale` and `issue-locked-at`) is byte for byte what **the reference** renders; each of those
   eight role SOULs other than the gatekeeper's differs from the reference's only in the COMMON.md
   "Blocked topics" paragraph (criterion 24). **The reference** is the kit at the merge base of
   the implementation branch and `main` (`git merge-base HEAD origin/main`, checked out in a
   temporary worktree), not a fixed commit, so the specs merged meanwhile (#45, #53, #54, …) are
   in both renders. Both renders are given the same `--out`, `--clone` and `--kit` values (the
   rendered text holds them: `{{squad_home}}`, `{{clone}}` and `{{kit}}`), so the comparison does
   not depend on the checkout either render runs from.

### The automation

4. **An eleventh automation, last.** Given the example rendered (key absent), then
   `automations.yaml` holds **eleven** automations; the first ten are, in order, the ten of the
   reference of criterion 3 (the merge base with `main`, rendered with the same `--out`,
   `--clone` and `--kit` values), each key unchanged (bot, name, trigger, precheck, prompt, model when set); the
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
   failure and nothing printed; 3: a config error, a GitLab `forge.json` included, criterion 30).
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
    `<!-- factory:stale-relay=<set> -->`, and `<D>` for `<!-- factory:stale-decided=<set> -->`
    (the no-go relay of criterion 17). "Carries a human label" means it carries `--go` or
    `--no-go`.
    1. `<R>` exists → nothing (the "Stale lock" notice is given, criterion 20).
    2. `<M>` exists, and the issue carries `--asked` and `--no-go` (with or without `--go`) →
       action `no-go`, `<label>` the value of `<M>`'s `<!-- factory:next=<label> -->` line, or
       `-` when it has none.
    3. `<M>` exists, and the issue carries `--asked` and `--go` → action `go`, `<label>` as in 2.
    4. `<M>` exists, the issue carries neither `--asked` nor a human label, and no `<D>` exists →
       action `ask`, `<label>` as in 2 (a scan posted the escalation comment and died before
       adding `--asked`, criterion 15).
    5. `<M>` exists otherwise → nothing (the owner was asked once for this lock; it waits for
       them, or they answered No-go).
    6. No `<M>`, and the issue carries `--asked` (with or without a human label) → action
       `escalate-relay`, `<label>` the first label of `--inputs`, in the order given, that the
       issue carries, or `-` when it carries none, as in 7. The issue carries an **earlier**
       question that is not this lock's (no `<M>`: the scan always posts its comment before it
       adds `--asked`, criterion 15), and a run holding the lock died: a gatekeeper relay run
       after its claim (a human label is there), or the input label's bot, which `COMMON.md`
       step 5 leaves next to `factory:needs-human` and whose `issue-take` does not leave out
       `factory:needs-human` (see Context). No second "Needs a human" is posted (criterion 20).
    7. Otherwise → action `escalate`, `<label>` the first label of `--inputs`, in the order
       given, that the issue carries, or `-` when it carries none. The issue carries no
       `--asked` here; this holds whether or not it carries `factory:blocked` or a human label.
    A marker for **another** set time (an earlier lock of the same issue) does not count: a later
    lock is escalated again, once. Only trusted comments count: given the marker in a comment by
    an author with `author_association` `NONE` or `CONTRIBUTOR` on an issue without `--asked`,
    the lock is escalated (action `escalate`).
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
    - #10 locked 8 h ago, with `factory:ready-for-dev` and `factory:needs-human`, no human label,
      and a trusted earlier "Needs a human" holding `<!-- factory:next=factory:in-review -->` and
      no stale marker (an ordinary question, then a lock taken again by dev's precheck);
    - #11 locked 9 h ago, with `factory:ready-for-tests`, no `factory:needs-human`, no human
      label, and a trusted comment holding `<!-- factory:stale-lock=<#11's set> -->` and
      `<!-- factory:next=factory:ready-for-tests -->` (a scan that died after its comment);
    then stdout is exactly, in this order:
    `#3 escalate <set3> 420 factory:ready-for-dev`, `#5 escalate <set5> 480 support`,
    `#7 go <set7> 600 factory:ready-for-tests`, `#8 escalate-relay <set8> 600 factory:ready-for-dev`,
    `#9 escalate <set9> 720 factory:intake`, `#10 escalate-relay <set10> 480 factory:ready-for-dev`,
    `#11 ask <set11> 540 factory:ready-for-tests`; exit 0; #4 got no comments call; #6 printed
    nothing (case 5).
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
15. **`escalate` and `ask`.** For `escalate`, Input 3 says: first post a comment in the policy's
    format (template below), then add `factory:needs-human` with exactly `python3
    <home>/forge.py issue-labels -R <repo> <n> --add factory:needs-human` (no `--remove`: the
    lock, the input label and `factory:blocked` stay), then ask the owner in Orca, as for every
    escalation. The comment goes **before** the label: a run that dies between the two leaves
    `<M>` with no `factory:needs-human`, which the next scan prints as `ask` (criterion 10 case
    4), and an issue that carries `factory:needs-human` without `<M>` can then only hold an
    earlier question (case 6). For `ask`, Input 3 says: post **no** comment, run exactly the same
    `issue-labels … --add factory:needs-human` command, then ask the owner in Orca with the
    question of the comment that holds `<M>` (linked). Either way the issue ends with exactly one
    escalation comment for this lock. The comment template in the SOUL is:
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
    raised again", with the line `<!-- factory:stale-decided=<set> -->` (`<set>` as printed).
    The verb then prints nothing more for this lock (criterion 10, case 5: `<M>` and `<D>` exist).
    A run that dies between the label change and this comment leaves `<M>` with no `--asked`, no
    human label and no `<D>`: the next scan prints `ask` and the owner is asked again, without a
    second comment (see Risks).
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
20. **`escalate-relay`: a dead run on a topic with an earlier question.** Input 3 says: post a
    comment `### 🛡️ gatekeeper — Stale lock` (not a "Needs a human", so Input 2's "last
    escalation" and its `factory:next` stay those of the earlier question) that says
    `factory:in-progress` has been held since `<set>` (`<age>`) while an earlier question to the
    owner waits (linked: the last trusted "Needs a human"), answered or not; that the lock is held
    either by <role> (`<bot name>`), from the printed `<label>` through the criterion 14 table, or,
    when the issue carries a human label, by the gatekeeper's relay of the decision (`<gatekeeper
    bot name>`); that `factory:needs-human` and any human label stay; that the owner should check
    in Orca that no run of the bot(s) named is still working on the issue before saying Go; and
    that once the lock is gone (by the owner's Go in Orca, or by removing `factory:in-progress` by
    hand once no such run is alive) the earlier question is handled as usual: a decision already
    given is relayed, and a `human:go`/`human:no-go` added later "answers the earlier question,
    not the lock" (Input 2: its `factory:next` on Go, the close on No-go); with the last trusted
    comment's link and the line `<!-- factory:stale-relay=<set> -->`. With `<label>` `-`, the
    first holder is "a role I cannot tell". No label change, and the owner is not asked to add
    a label for the lock.
    Then ask the owner in Orca, saying the lock is released only by a Go given there. On a Go
    **in Orca**, which may come in a later turn, the gatekeeper first checks that the lock is
    still the one the notice was about: it runs exactly `python3 <home>/forge.py issue-locked-at
    -R <repo> <n> --lock factory:in-progress` (criterion 31) and compares its output with the
    `<set>` of the notice's `<!-- factory:stale-relay=<set> -->` line.
    - **Same lock** (exit 0 and stdout is exactly that `<set>`, which is never `unknown`): it
      removes the lock only, exactly `python3 <home>/forge.py issue-labels -R <repo> <n> --remove
      factory:in-progress`, then relays the answer (a `### 🛡️ gatekeeper — Decision relayed`
      comment quoting it, saying the lock is released); then "Relay human decisions" relays the
      earlier question's decision as usual, now or when the owner gives it.
    - **Not the same lock** (exit 4: the issue no longer carries the lock; or exit 0 with another
      time, or with `unknown`: the lock was taken again, or its time cannot be told): **no label
      change**. It relays the answer (the same heading, quoting it) saying that the lock the notice
      was about is already gone, or that the lock now on the issue is not the one the notice named
      and stays; a new lock that goes stale gets its own notice from the scan. When the notice's
      `<set>` was `unknown`, it says instead that the lock is removed only by hand, once no run is
      alive.
    - **Check failed** (exit 1, or any other exit): no comment, no label change; it tells the owner
      in Orca, quoting the forge's message, that the Go is acted on when given again.
    On a No-go in Orca: the relayed comment, no label change.
21. **Exactly once, end to end.** With the fake `gh` and comments that the test appends as the
    SOUL would post them (the comment of criterion 15, by an `OWNER` author): given #3 of the
    worked example, a first `issue-stale` prints `#3 escalate …`; after the comment and then
    `factory:needs-human` are added, a second and a third run print nothing for #3 (exit 4 when
    alone). After `human:go` is added: `#3 go … factory:ready-for-dev`. After the criterion 16
    command: #3 is no longer listed (no lock). After a new lock 7 h later (a new `labeled` event):
    `#3 escalate <new set> …` again, once. Given the comment posted but `factory:needs-human` not
    added (a run that died in between): the next run prints `#3 ask <set> <age>
    factory:ready-for-dev` (case 4), a second run prints the same line (nothing changed), and
    after `factory:needs-human` is added, nothing; #3 ends with exactly one comment holding
    `factory:stale-lock`. After a no-go relay whose labels were removed but whose comment was not
    posted: `#3 ask …`; once the comment with `<!-- factory:stale-decided=<set> -->` is added:
    nothing.
22. **An earlier question is not swallowed.** With the fake `gh` and comments appended as the
    SOULs would post them (by an `OWNER` author): given #10 of the worked example (an ordinary
    "Needs a human" with `<!-- factory:next=factory:in-review -->`, then a lock taken 7 h ago),
    a first `issue-stale` prints `#10 escalate-relay <set> 420 factory:ready-for-dev`; after the
    criterion 20 comment (with `<!-- factory:stale-relay=<set> -->`, no "Needs a human" heading)
    is added, a second run prints nothing for #10 (exit 4 when alone), and so does a run after
    `human:go` or `human:no-go` is then added. The issue holds exactly one comment whose first
    line is `### 🛡️ Needs a human`, and it holds no `factory:stale-lock` marker, so the last
    escalation Input 2 reads still names `factory:in-review`. After the criterion 20 Go command
    (`--remove factory:in-progress`, the check of criterion 31 having printed `<set>`): #10 is not listed by `issue-stale`, and with `human:go` or
    `human:no-go` on it the "Relay human decisions" precheck (`issue-count --with
    factory:needs-human --any human:go,human:no-go --without factory:in-progress`) prints `1`.
    The rendered gatekeeper SOUL's Input 3 holds the fixed string `answers the earlier question,
    not the lock` (criterion 20), and the `### 🛡️ gatekeeper — Stale lock` template.
23. **Feedback issues.** Given an open issue with `support` and the lock, set 7 h ago, and the
    `escalate` → comment → `factory:needs-human` → `human:go` sequence of criterion 21, then the
    `go` line's label is `support`, and the criterion 16 command is `--remove
    factory:needs-human,human:go,factory:in-progress --add support` (the issue keeps `support`,
    without `support:triaged`, so discovery triages it again). With a custom `support_label:
    feedback`, the precheck's `--inputs` ends with `,feedback` and the line's label is `feedback`.

### Shared rules, flow and docs

24. **The squad never releases a lock on its own; COMMON.md names the scan.** The rendered
    gatekeeper SOUL's Input 3 says the scan never removes `factory:in-progress` except on the
    owner's Go (criterion 16) or a Go in Orca (criterion 20). `COMMON.md`'s rule "only
    `issue-claim` and the precheck's `issue-take` add `factory:in-progress`" is unchanged. In
    `COMMON.md`'s "Blocked topics" paragraph, the list after "Only these actions touch it:" gains,
    before "These actions are not work on the topic: do them.", exactly: `the gatekeeper's
    stale-lock scan brings a stale lock on it to {{owner}} (a "Needs a human", or a "Stale lock"
    notice when an earlier question waits) and acts on {{owner}}'s decision (Go releases the lock,
    No-go keeps it, a Go in Orca after a "Stale lock" notice releases the lock only, and only if it
    is still the lock the notice named), never
    removing factory:blocked;` (with `factory:blocked` in backticks, and `{{owner}}` filled). Given
    the example rendered, each of the nine rendered `bots/<role>/SOUL.md` other than the
    foreman's holds that sentence once, with the example's owner, and the rest of the paragraph
    is the reference's (criterion 3).
25. **FLOW.md.** The rendered `FLOW.md` rule 5 adds that a lock older than `lock_timeout_hours`
    (6 by default) is brought to the owner once by the gatekeeper's "Stale locks" automation, and
    is released only on the owner's Go. The team table's gatekeeper row lists stale locks among
    what it watches.
26. **`docs/configuration.md`** has a `lock_timeout_hours` row: optional, 6 by default; whole
    hours from 1 to 168; 0 turns the check off (the "Stale locks" automation stays and is
    skipped); any other value stops the render; takes effect on the next sync; a lock older than
    the limit is brought to you once as a "Needs a human", and Go releases it. The
    `schedule.every_minutes` row says it sets the ten work automations, and that "Stale locks"
    runs every 10 minutes, or every `every_minutes` when that is larger. It also says the check
    runs on GitHub only: on a GitLab forge, the "Stale locks" precheck fails on every run with
    `forge: issue-stale: GitLab is not supported, the check runs on GitHub only` and nothing is
    scanned (criterion 30); the manual fix of `docs/troubleshooting.md` applies.
27. **`docs/troubleshooting.md`**, "A topic keeps `factory:in-progress` and no bot works on it":
    no longer says "an automatic cleanup is #35"; says that with the check on, the gatekeeper
    brings a lock older than `lock_timeout_hours` to you once (a "Needs a human" naming the role,
    since when and the last comment), Go releases it and the topic goes back to its input label,
    No-go keeps it; that when the topic already waits for your answer to an earlier question,
    you get a "Stale lock" notice instead, the lock is released by your Go in Orca (only if it is
    still the lock the notice named), and your
    `human:go`/`human:no-go` still answers the earlier question; and that with the check off
    (`0`), on a GitLab forge, or before the limit, the manual fix stays.
    The rest of the entry (`taken.json`) is unchanged.
28. **Template and skill.** `templates/.factory/project.yaml` has a `lock_timeout_hours: 6` line
    with a comment (whole hours, 0 turns it off), and its `schedule` comment no longer says "all
    ten automations" without naming "Stale locks". `.claude/skills/install-squad/SKILL.md` says
    11 automations where it said 10. The template still renders (criterion 3).
29. **No forbidden line.** No file this change adds or edits (the SOULs, COMMON.md, FLOW, docs, template,
    this spec) holds a line that, after up to 3 spaces and an optional `- ` or `* `, starts with
    the words "depends on" (case ignored); the comment templates of criteria 15, 16, 17, 19 and 20
    hold none either.
30. **A GitLab home.** Given a home whose `forge.json` is `{"type": "gitlab", "url":
    "https://gitlab.com"}` (the home also holds a copy of `forge_gitlab.py` when the kit has one,
    #45), when `forge.py issue-stale` runs with the arguments of criterion 4 and `--hours 6`, and
    again with `--hours 0`, then each time it exits **3**, prints nothing on stdout, prints
    exactly one line on stderr, and no `gh` or `glab` call is logged (a fake `glab`, first on
    `PATH`, logs its calls). When the kit's `forge.py` accepts a GitLab `forge.json` (#45 merged:
    `forge.py issue-list -R group/project` on the same home does not fail with `unknown forge
    type`), the line is exactly `forge: issue-stale: GitLab is not supported, the check runs on
    GitHub only`: the verb checks the forge type after the usage checks of criterion 7 and the
    reading of `forge.json`, and before the `--hours 0` check and any call, so `--hours 0` gives
    the same exit. Otherwise (#45 not merged), the line is
    `load_config()`'s own `forge: <home>/forge.json: unknown forge type "gitlab"; supported:
    github`. The test holds both branches, so it passes whichever of #35 and #45 merges first.
    A non-zero exit skips the run and leaves the failure visible in the automation's precheck;
    it is never silent and never exit 4.

### The check before a Go in Orca: `issue-locked-at`

31. **The verb.** `forge.py issue-locked-at -R <repo> <n> --lock <label>`, every argument
    required; `<n>` a whole number ≥ 1 without leading zeros, anything else a usage error (exit 2,
    no `gh` call). It runs, in this order, `take_list` (`gh issue list -R <repo> --state open
    --label <lock> --limit 1000 --json number,labels`), then, only when `#<n>` is listed and
    carries `<lock>`, `gh api --paginate repos/<repo>/issues/<n>/events`; it changes nothing on the
    forge and writes no file.
    - The issue carries the lock → exit 0, stdout exactly one line: the lock's current set time,
      read as criterion 9 reads it (the `created_at` of the latest `labeled` event for `<lock>`,
      across every page), or `unknown` when there is no such event. Nothing on stderr.
    - The issue is not listed (it does not carry the lock, or it is closed) → exit 4, nothing on
      stdout, `forge: issue-locked-at: #<n> does not carry <lock>` on stderr, and no events call.
    - A failed list or events read (non zero, or not the expected JSON) → exit 1, nothing on
      stdout, `forge: issue-locked-at: could not read #<n>` on stderr. The forge's own exit code is
      never passed through.
    - A GitLab `forge.json`: exit 3, as `issue-stale` does in criterion 30, with the same two
      branches (`forge: issue-locked-at: GitLab is not supported, the check runs on GitHub only`
      once #45 is merged, `load_config()`'s own line otherwise), no `gh` or `glab` call.
    The docstring at the head of `forge.py` lists the verb, what it prints and its exit codes.
32. **A Go in Orca never releases another lock.** With the fake `gh` and comments appended as the
    SOULs would post them (by an `OWNER` author): given #10 of the worked example with its
    criterion 20 notice holding `<!-- factory:stale-relay=S -->` (S its set time 7 h ago):
    - unchanged: `issue-locked-at -R <repo> 10 --lock factory:in-progress` prints exactly `S` and
      exits 0 (remove);
    - then the lock removed (an `unlabeled` event, the label gone) and taken again (a new
      `labeled` event 1 min ago, the label back): it prints the new time, not `S`, and exits 0;
      `issue-stale` prints nothing for #10 (the new lock is fresh); the comparison says "do not
      remove";
    - then the lock removed and not taken again: it exits 4 with `forge: issue-locked-at: #10 does
      not carry factory:in-progress`, nothing on stdout, and no events call is logged;
    - given an events read that exits 1: it exits 1, nothing on stdout.
    In the last three cases the fake `gh` logs no `issue edit` call and the issue's labels are
    unchanged (the check only reads). The rendered gatekeeper SOUL's Input 3 holds the exact
    `issue-locked-at` command of criterion 20, the fixed string `Not the same lock` and the fixed
    string `no label change` in that paragraph.

## Out of scope

- Releasing a lock without the owner, after any delay.
- Telling a live run from a dead one: killing, probing or reading Orca runs (see Context).
- Cleaning up `taken.json`: `issue-taken` already drops a number that is no longer its own.
- A GitLab backend for `issue-stale` and `issue-locked-at` (they would read the issue's label
  events): on a GitLab home each verb exits 3 with a clear message (criteria 30 and 31); no other
  forge.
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
  are read by running `comments.py`, as the `comments` verb does. On a forge other than GitHub
  (a GitLab `forge.json`, once #45 is merged) the verb stops with exit 3 before any call
  (criterion 30); no GitLab backend method is added. No new runtime dependency (the standard
  library and `gh`, already used).
- `squad/forge.py` also gains the verb `issue-locked-at` (criterion 31): the same `take_list`
  and `stale_events` calls and the same reading of the latest `labeled` event as `issue-stale`
  (one shared helper), no comments call; exit 3 on a GitLab `forge.json`, as `issue-stale`.
- `squad/bots/gatekeeper/SOUL.md`: Input 3 (criteria 13-17, 20, 22, 24, 32); one paragraph in Input 2
  (criterion 19).
- `squad/bots/COMMON.md`: one item added to the "Blocked topics" list (criterion 24); nothing
  else in it changes.
- `squad/FLOW.md` (rule 5, table), `docs/configuration.md`, `docs/troubleshooting.md`,
  `templates/.factory/project.yaml`, `.claude/skills/install-squad/SKILL.md`.
- Tests: a new `tests/stale_lock.sh` sourced by `tests/test.sh`. The checks of earlier specs that
  count **ten** automations or triggers (`tests/test.sh` "automations parse", #33 AC10, #40 AC1,
  AC2 and AC6, #41 AC21, and any other) are rewritten to check the first ten as before and the
  eleventh as criterion 4 says; the frozen v0.9.0 fixtures stay as they are. Criteria 3 and 4
  render the reference from a temporary `git worktree` at `git merge-base HEAD origin/main`
  (removed after the test); no rendered copy of it is committed. Checks of earlier specs that
  compare rendered SOULs byte for byte with a frozen copy take the criterion 24 sentence into
  account the same way.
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
  with `>`. No text written holds a line starting with "depends on" (criterion 29), so the scan
  never creates a dependency.
- **`user-data`:** no stored file format changes (Technical impact).
- **`new-dependency`:** none.
- **A live run past the limit (accepted):** it gets a needless "Needs a human". Nothing stops it:
  the lock stays until the owner says Go, and the escalation tells the owner which bot to check
  first. An owner with long healthy runs raises the limit.
- **Go while a run is in fact alive (accepted, owner's call):** the owner was told to check; if
  they say Go anyway, two runs may work on the topic. This is the same as today's manual fix.
- **A late Go in Orca after a "Stale lock" notice:** the gatekeeper removes the lock only when
  `issue-locked-at` prints the notice's `<set>` (criterion 20), so a lock taken after the notice by
  a live run is never removed by it (criterion 32). A hand-over and a new lock in the seconds
  between that check and the `issue-labels` command remain possible (accepted: the same window as
  criterion 13's re-check).
- **Two "Stale locks" runs at once:** Orca can start a run while the previous one goes on (#40).
  The re-check before acting (criterion 13) narrows the window; a double comment is the worst
  outcome, never a released lock without a decision.
- **A run that dies in the middle of an action (accepted):** every action is two steps at most,
  ordered so that a crash leaves a state the next scan finishes: after an `escalate` comment
  without its label, `ask` adds the label (criterion 15); after a no-go relay's label change
  without its comment, `ask` asks the owner again for this lock, without a second comment
  (criterion 17), and the owner answers No-go again. Never a released lock without a decision.
- **An earlier question under a stale lock:** the scan never posts a second "Needs a human" on a
  topic that already carries `factory:needs-human` without this lock's marker (criterion 10 case
  6), so the owner's `human:go`/`human:no-go` keeps the meaning of the question it answers
  (criterion 22).
- **GitHub's events:** the lock time comes from the issue events API. A missing event is
  treated as stale (criterion 9), so a gap leads to an early question, never to silence.
- **`large-diff` (watch):** the verb, its tests and fixtures, and the rewrite of the "ten
  automations" checks; the gatekeeper checks the size at the checkpoint.

## Open questions

None.
