# Spec #41: the precheck locks the topic before the bot starts

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/41. Human decision: **Go**, given by
Yoan in Orca and [relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/41#issuecomment-7882696025)
(gatekeeper relay: [comment](https://github.com/yoanbernabeu/agentic-squad/issues/41#issuecomment-7882707222)).
The answers bind this spec:

- **Close the start-up window**: the topic is locked deterministically before the agent starts,
  and the bot then works on the topic that carries its input label **and** the lock.
- **No guard against two prechecks in the same second** (no compare-and-set): out of scope.
- **A lock left behind by a run that fails to start or crashes** belongs to #35: out of scope.

How the code works today (checked on `main` at `6012201`, v0.11.0, with #36, #37 and #40
merged):

- `squad/bots/COMMON.md` L31-38, "The issue protocol": step 1 (L32) takes the oldest issue with
  the bot's input label and without `factory:in-progress` or `factory:blocked`; step 2 (L33)
  claims it with `forge.py issue-claim -R <repo> <n> --with <the input label the issue carries>
  --lock factory:in-progress` (exit 4: taken, back to step 1; exit 1: forge error, stop); L38:
  "only `issue-claim` adds `factory:in-progress`". Both steps run inside the agent's run, after
  it has started and read its instructions: the window this issue is about.
- `squad/forge.py` (#40): `issue-claim -R <repo> <n> --with <labels> [--any <labels>]
  [--without <labels>] --lock <label>` (docstring L10, L38-50; `claim()` L355-393). It takes an
  exclusive `fcntl.flock` on `claim.lock` next to `forge.py` (`CLAIM_LOCK`, L61, created mode
  0600), re-reads the issue with `gh issue view <n> -R <repo> --json state,labels`
  (`claim_read`, L314-317), adds the lock with `gh issue edit <n> -R <repo> --add-label <lock>`
  (`claim_edit`, L319-322), prints `claimed #<n>`, and exits 0; 4 when not free (`not_free()`,
  L338-352, reasons `closed`, `missing <l>`, `none of <ls>`, `has <l>`, `locked by <lock>`); 1 on
  any forge failure (never the forge's own exit code); 2 and 3 on usage and config errors.
- `squad/automations.yaml` L1-4: a precheck exits 0 → the run happens; anything else → skipped.
  Eight prechecks (L23-25, L31-33, L39-41, L47-49, L63-65, L71-73, L79-81, L87-89) are
  `python3 {{squad_home}}/forge.py issue-next -R {{repo}} --with <labels> --without
  factory:in-progress,factory:blocked | grep -q .` (`factory:blocked` added by #36): they only
  read. "Triage feedback" (L15-17, `issue-next … --without
  {{support_label}}:triaged,factory:blocked`) and "Relay human decisions" (L55-57, `issue-count
  … --without factory:in-progress`, #40) take no topic in their precheck. Nothing in Orca or in
  the kit stops a precheck from changing labels: it is a shell command run by Orca as the `orca`
  user, with the same `gh` login the bots use.
- `squad/forge.py` L257-260: `issue-next` runs `gh issue list --search "label:<with>
  -label:<without>" --json number -q .[0].number`, i.e. GitHub's search index, which lags a few
  seconds behind a label change; `label:a,b` in a search matches either label. No sort key is
  passed, so `.[0]` is whatever order the search returns, not "the oldest".
- `orca automations create --help` (this server, 2026-12-20): "Run now in Orca and orca
  automations run intentionally bypass the precheck"; the default precheck timeout is 60 s, and a
  timeout skips the run.
- `squad/render.py` L302-304 removes and rewrites only `<out>/bots/` in the squad's home; other
  files of the home (`claim.lock` included) stay.
- `spec` is the only bot with two input labels (`factory:ready-for-spec`,
  `factory:spec-changes`, `squad/bots/spec/SOUL.md` L7), and they share one automation. No two
  automations watch the same label: the race is between two ticks (or a tick and a "Run now") of
  the same automation.
- `squad/FLOW.md` L51, rule 5: "A bot takes it only with `forge.py issue-claim`".

### Builds on #40

This spec builds on #40's `issue-claim`: the two new verbs below take the **same** `claim.lock`,
use the same re-read (`claim_read`, `claim_edit`, `claim_state`), the same exit codes (4: nothing
for you, 1: forge failure) and the same free test, and `issue-claim` stays the way a bot locks a
topic itself. Without this spec's step 1, a bot whose topic was locked by its precheck and that
then ran `issue-claim` would be refused with `locked by factory:in-progress`; so the bot first
asks which topic was taken **for it**, and runs `issue-claim` only when none was (a run started
by hand).

## User story

As a squad owner, I want each automation to lock its topic before the bot's agent starts, so
that a second tick (or a second run) never finds that topic free and two bots never work on the
same topic, even when the squad looks for work every minute.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, with no network: a fake `gh` first on `PATH`.
"The fake `gh`" below extends #40's claim fake (`tests/automation_interval.sh` L171-200) to
several issues: it keeps a state file of issues (number, `OPEN`/`CLOSED`, label names), logs
every call (argv), and answers:

- `issue list -R <repo> --state open --label <l> --limit 1000 --json number,labels`: the open
  issues carrying `<l>`, as gh's JSON, **newest first** (highest number first), read from a
  second file, the "list view", which a test may leave stale to play the search-index lag;
- `issue view <n> -R <repo> --json state,labels`: the issue from the state file, after an
  optional delay (as `CL_SLEEP`); a test may list issue numbers whose `issue view` always exits 1
  with nothing on stdout (an issue deleted, transferred or converted to a discussion);
- `issue edit <n> -R <repo> --add-label <l>` / `--remove-label <l>`: changes the state file.

"The home" is a folder holding a copy of `forge.py` and a GitHub `forge.json`, as the #33 and
#40 tests build it. "The queue" is the file `taken.json` in the home.

### The original bug

1. **Two ticks, one topic, one run.** Given one open issue #7 with `factory:ready-for-dev` and no
   lock, when the rendered "Implement" precheck runs twice in a row (`bash -c "<precheck>"`),
   then the first exits 0 and the second exits non-zero, and the fake `gh` logged exactly one
   `issue edit` (`issue edit 7 -R <repo> --add-label factory:in-progress`). The same holds when
   the list view is left stale (it still shows #7 without the lock after the first run): the
   second precheck re-reads #7, finds the lock, and exits non-zero with no `issue edit`.

### Verb `issue-take` (used by the prechecks)

2. **Syntax.** `forge.py issue-take -R <repo> --any <labels> [--without <labels>] --lock <label>`,
   `--any` and `--lock` required, values validated as `issue-claim`'s. A `--lock` value that is
   also in `--any` or in `--without` is a usage error. Usage errors exit 2 and config errors exit
   3, with no `gh` call, as for every verb. The docstring at the head of `forge.py` lists the
   verb, says what it does, and says exit 4 means "no free issue".
3. **Oldest first, whatever the list order.** Given open issues #12, #9 and #7, each with
   `factory:ready-for-dev` and no lock, listed newest first, when
   `issue-take -R o/r --any factory:ready-for-dev --without factory:blocked --lock factory:in-progress`
   runs, then the fake `gh` logged exactly, in this order:
   `issue list -R o/r --state open --label factory:ready-for-dev --limit 1000 --json number,labels`,
   `issue view 7 -R o/r --json state,labels`, `issue edit 7 -R o/r --add-label factory:in-progress`;
   stdout is exactly `claimed #7` and a newline; the exit code is 0. "Oldest" is the lowest issue
   number. No `--search` appears in any logged call.
4. **Candidates skip locked and blocked topics.** The candidates are the listed issues carrying
   at least one `--any` label, none of the `--without` labels and not the `--lock` label (per the
   list), in ascending number order, each once. Such an issue excluded by the list is never
   viewed. Given #3 (`factory:ready-for-dev`, `factory:in-progress`), #4
   (`factory:ready-for-dev`, `factory:blocked`) and #5 (`factory:ready-for-dev`), the verb with
   `--without factory:blocked` views and locks #5 only. Without `--without`, it views and locks
   #4.
5. **Two input labels: one order across both.** Given #20 with `factory:spec-changes`, #15 and
   #30 with `factory:ready-for-spec`, none locked or blocked, when
   `issue-take -R o/r --any factory:spec-changes,factory:ready-for-spec --without factory:blocked --lock factory:in-progress`
   runs, then it lists each label once (two `issue list` calls, in the `--any` order), views and
   locks #15, and prints `claimed #15`. With #15 locked as well, it locks #20. An issue carrying
   both labels is one candidate, viewed at most once.
6. **The lock check is a re-read, not the list.** The list is read **before** the lock; then,
   under the exclusive `flock` on `claim.lock` (#40's file and lock), held from the first
   `issue view` until the verb ends, each candidate in order is viewed and tested with
   `issue-claim`'s free test, with "at least one `--any` label" in place of `--with`: open, at
   least one `--any` label, none of the `--without` labels, not the `--lock` label. Free: the verb
   runs the `issue edit`, then writes the queue (criterion 9), prints `claimed #<n>` and exits 0,
   without viewing further candidates. Not free: no `issue edit` for it; the next candidate is
   viewed. Given a stale list showing #7 and #9 free while the state file has #7 locked: views 7
   and 9, edits 9 only, prints `claimed #9`. The same when the state file has #7 closed, #7
   carrying `factory:blocked`, or #7 without any `--any` label (its label moved on): #7 is
   skipped.
7. **No free topic.** Given no listed candidate (an empty list, or only locked or blocked
   issues), or every candidate found not free on re-read, the verb exits **4**, prints nothing on
   stdout and `forge: issue-take: no free issue with <labels>` on stderr (`<labels>` as given to
   `--any`), runs no `issue edit`, and leaves the queue as it was (no file created when there was
   none).
8. **Failures exit 1, as `issue-claim`.** When an `issue list` or an `issue view` exits non-zero,
   or prints output that is not the expected JSON, or when the `issue edit` exits non-zero, the
   verb exits **1** (never the forge's own exit code), with a `forge: issue-take: …` message on
   stderr, runs no further `gh` call, and leaves the queue unchanged. A failed `issue list` runs
   no `issue view` or `issue edit`.
9. **The queue.** `taken.json`, next to `forge.py`, mode 0600, is a JSON object: each key is the
   `--any` labels **sorted and joined with `,`** (so `factory:spec-changes,factory:ready-for-spec`
   and `factory:ready-for-spec,factory:spec-changes` give the same key
   `factory:ready-for-spec,factory:spec-changes`), each value the list of issue numbers (JSON
   integers) taken for that key, oldest take first. A number is in the queue at most once, across
   all keys (one issue is one topic): a successful `issue-take` of `#n` first removes every
   occurrence of `n` from **every** key's list, then appends `n` to the end of its own key's
   list (so a number taken again becomes the newest take of its key, criterion 13); other
   numbers and their order are untouched, and a key whose list becomes empty stays, as `[]`.
   Both happen in the same atomic write, under the same `flock`. The file is replaced atomically
   (written to a temporary file in the same folder, then renamed), only while the `flock` is
   held. An absent file is an empty queue. A file that is not such an object makes `issue-take`
   and `issue-taken` exit 3 with `forge: <path> is not a valid queue` on stderr and no `gh` call.
10. **No number twice in the queue.** Given the queue `{"factory:ready-for-dev": [7]}` (left by
    a run whose precheck took #7 but that did not start, then a manual unlock) and #7 open with
    `factory:ready-for-dev`, without `factory:in-progress`, when
    `issue-take -R o/r --any factory:ready-for-dev --without factory:blocked --lock factory:in-progress`
    runs, then it prints `claimed #7`, exits 0, and the queue is exactly
    `{"factory:ready-for-dev": [7]}`, not `[7, 7]`. Given `{"factory:ready-for-dev": [7, 9]}`
    and #7 free as above, the queue afterwards is exactly `{"factory:ready-for-dev": [9, 7]}`
    (#7 is now the newest take).
    Across keys: given `{"factory:ready-for-spec,factory:spec-changes": [15, 7]}` and #7 free
    with `factory:ready-for-dev` (its label changed since), the same take leaves exactly
    `{"factory:ready-for-spec,factory:spec-changes": [15], "factory:ready-for-dev": [7]}`; given
    `{"factory:ready-for-spec,factory:spec-changes": [7]}`, it leaves
    `{"factory:ready-for-spec,factory:spec-changes": [], "factory:ready-for-dev": [7]}`.
11. **Two takes at once.** Given a 1 s `issue view` delay and one free issue #7, when two
    `issue-take -R o/r --any factory:ready-for-dev --without factory:blocked --lock factory:in-progress`
    start at the same time from the same home, then exactly one exits 0 (`claimed #7`), the other
    exits 4, the fake `gh` logged exactly one `issue edit`, and the queue is
    `{"factory:ready-for-dev": [7]}`. Given two free issues #7 and #9 (the list view not updated
    between the runs), the two runs print `claimed #7` and `claimed #9` (one each), two
    `issue edit` are logged, and the queue's list holds both numbers, in the order the edits were
    logged. Given one free issue #7, an `issue-take` and
    `issue-claim -R o/r 7 --with factory:ready-for-dev --lock factory:in-progress` started at the
    same time: exactly one of them exits 0, one `issue edit` is logged.

### Verb `issue-taken` (used by the bot)

12. **Syntax.** `forge.py issue-taken -R <repo> --any <labels> [--without <labels>] --lock <label>`,
    validated as `issue-take` (criterion 2). The docstring lists it.
13. **The bot gets the topic taken for it.** Under the same `flock`, the verb goes through its
    key's list (key as in criterion 9) **newest take first**: from the end of the list to its
    start, the last number appended tried first, each number of the list as it was when the verb
    started at most once. So in the normal case a run gets the topic its own precheck just took,
    and an older number is tried only when no newer one is its own. It views each issue
    (`issue view <n> -R <repo> --json state,labels`) until one is its own. The issue is **its own** when it is open, carries the `--lock` label, at
    least one `--any` label and none of the `--without` labels.
    Own: the number is removed from the queue; stdout is exactly `#<n> <label>` and a newline,
    where `<label>` is the first label of `--any`, in the order given, that the issue carries;
    exit 0; no `issue edit`. Given the queue `{"factory:ready-for-dev": [7, 9]}` and both issues
    locked with `factory:ready-for-dev`, the first call views only #9, prints
    `#9 factory:ready-for-dev` and leaves `[7]`; the second prints `#7 factory:ready-for-dev` and
    leaves `[]`.
14. **Not its own: dropped, next one.** A number whose issue is not its own is removed from the
    queue and the next number (the next older take) is tried. When that issue is open, carries the
    `--lock` label and at least one `--any` label but also a `--without` label (it was blocked
    after its precheck took it, so no bot may work on it), the verb first releases the lock the
    precheck took: `issue edit <n> -R <repo> --remove-label <lock>` (exactly one such call), then
    drops it. In every other case (closed, lock gone, no `--any` label left) it runs no
    `issue edit`. Given the queue `[9, 4]` (#4 the newest take) with #4 carrying
    `factory:ready-for-dev`, `factory:blocked` and the lock, and #9 its own: logs
    `issue edit 4 -R o/r --remove-label factory:in-progress`, prints `#9 factory:ready-for-dev`, leaves `[]`.
15. **Nothing taken for the bot.** Given no list for the key, an empty one, or only numbers found
    not its own (none that could not be read, criterion 16), the verb exits **4**, prints nothing
    on stdout and `forge: issue-taken: nothing taken for <key>` on stderr; the numbers found not
    its own are no longer in the queue. Other keys are never changed.
16. **A number that cannot be read is kept, at the front, and skipped.** When the `issue view` of
    a number (or the release's `issue edit`, criterion 14) exits non-zero or prints an unexpected
    answer, the verb does not stop there: it moves that number to the **front** of its key's list
    (the oldest position, so it is tried last and never ahead of a fresh take; in the same atomic
    write as the call's other queue changes, criterion 9), writes exactly the
    line `forge: issue-taken: cannot read #<n>; it stays in <path> under "<key>"` on stderr
    (`<path>` the absolute path of `taken.json`), and tries the next number. The queue format is
    unchanged (no counter, no new field). Exit code: **0** when a number tried after it is its
    own (criterion 13); otherwise **1** when at least one number could not be read, with nothing
    on stdout; otherwise 4 (criterion 15). On exit 1 the `cannot read` lines name every such number
    and the queue keeps all of them; when every number of the list failed, the list is unchanged
    (each was moved to the front in turn). Given the queue `{"factory:ready-for-dev": [9, 7]}`
    (#7 the newest take), the fake `gh` failing `issue view 7`, and #9 locked with
    `factory:ready-for-dev`: logs
    `issue view 7 -R o/r --json state,labels` then `issue view 9 -R o/r --json state,labels`, no
    `issue edit`; stderr holds
    `forge: issue-taken: cannot read #7; it stays in <home>/taken.json under "factory:ready-for-dev"`;
    stdout is exactly `#9 factory:ready-for-dev`; exit 0; the queue is exactly
    `{"factory:ready-for-dev": [7]}` (#7 moved to the front, then #9 removed). Given
    `{"factory:ready-for-dev": [7]}` and the same fake: exit 1, the same stderr line, nothing on stdout, `taken.json` byte-identical.
17. **A number that can never be read neither blocks the bot nor piles up locks.** Given the
    queue `{"factory:ready-for-dev": [7]}`, the fake `gh` failing every `issue view 7`, and free
    issues #9, #11 and #13 with `factory:ready-for-dev`, each added to the list view just before
    its tick, when three ticks run in a row, each tick being the rendered "Implement" precheck
    (`bash -c "<precheck>"`) then
    `issue-taken -R o/r --any factory:ready-for-dev --without factory:blocked --lock factory:in-progress`:
    each precheck exits 0 and locks #9, #11, #13 in turn, leaving the queue exactly
    `{"factory:ready-for-dev": [7, 9]}`, `[7, 11]`, `[7, 13]` in turn; each `issue-taken` exits 0
    and prints `#9 factory:ready-for-dev`, `#11 factory:ready-for-dev`, `#13 factory:ready-for-dev`
    in turn, views only the number its precheck just took (no `issue view 7` is logged by any
    tick) and writes nothing on stderr; exactly three `issue edit` are logged (the three
    `--add-label factory:in-progress`); after each tick the queue is exactly
    `{"factory:ready-for-dev": [7]}`. Every topic a precheck locked is handed to a run, and the
    queue never holds more than the one unreadable number. A run with no precheck ("Run now")
    and that queue gets exit 1 (criterion 16) until #7 is removed by hand with the command of
    criterion 28; after that command the same call exits 4 (and the bot falls back to
    `issue-claim`, criterion 23).
18. **A topic whose run never started does not hold back the next ones.** Given the queue
    `{"factory:ready-for-dev": [7]}`, #7 open and carrying `factory:ready-for-dev` and
    `factory:in-progress` (its precheck took it, its run never started), and #9 open with
    `factory:ready-for-dev` and no lock, when a tick runs (the rendered "Implement" precheck,
    `bash -c "<precheck>"`, then
    `issue-taken -R o/r --any factory:ready-for-dev --without factory:blocked --lock factory:in-progress`):
    the precheck exits 0, logs `issue edit 9 -R o/r --add-label factory:in-progress` and leaves
    the queue exactly `{"factory:ready-for-dev": [7, 9]}`; `issue-taken` logs only
    `issue view 9 -R o/r --json state,labels`, prints exactly `#9 factory:ready-for-dev`, exits 0
    and leaves exactly `{"factory:ready-for-dev": [7]}`. #7 keeps `factory:in-progress` (a plain
    orphan lock, #35, criterion 28). Then #11 is opened with `factory:ready-for-dev` and no lock
    (added to the list view) and a second tick runs the same way: the precheck locks #11 and leaves
    exactly `{"factory:ready-for-dev": [7, 11]}`; `issue-taken` prints exactly
    `#11 factory:ready-for-dev`, not #7, and leaves exactly `{"factory:ready-for-dev": [7]}`.
    Exactly two `issue edit` are logged in all (`--add-label factory:in-progress` on #9 and #11),
    none on #7. A run with no precheck ("Run now") then gets
    `#7 factory:ready-for-dev` (exit 0) and leaves exactly `{"factory:ready-for-dev": []}`.
19. **Two runs, two topics.** Given a 1 s `issue view` delay and the queue
    `{"factory:ready-for-dev": [7, 9]}` (both issues locked), when two `issue-taken` with
    `--any factory:ready-for-dev` start at the same time, the one that gets the `flock` first
    prints `#9 factory:ready-for-dev` (the newest take), the other `#7 factory:ready-for-dev`; a
    third call then exits 4.
20. **Spec: which label.** Given #15 carrying `factory:ready-for-spec`, `factory:spec-changes`
    and the lock, and the queue `{"factory:ready-for-spec,factory:spec-changes": [15]}`,
    `issue-taken -R o/r --any factory:spec-changes,factory:ready-for-spec --without factory:blocked --lock factory:in-progress`
    prints `#15 factory:spec-changes` (a spec to fix wins: a spec PR already exists). With only
    `factory:ready-for-spec` on #15, it prints `#15 factory:ready-for-spec`.

### The automations

21. **Every locking precheck takes the topic.** In the rendered `automations.yaml` (example
    profile), the precheck of these eight automations is exactly
    `python3 <home>/forge.py issue-take -R <repo> --any <labels> --without factory:blocked --lock factory:in-progress`
    (no pipe), with `<labels>`:
    "Qualify new topics" `factory:intake`; "Write or fix specs"
    `factory:spec-changes,factory:ready-for-spec`; "Review specs" `factory:spec-review`;
    "Checkpoints" `factory:gate`; "Write acceptance tests" `factory:ready-for-tests`;
    "Implement" `factory:ready-for-dev`; "Code review" `factory:in-review`; "Ship"
    `factory:ready-to-release`. "Triage feedback" and "Relay human decisions" keep their precheck
    byte for byte. The ten automations keep their bots, names, prompts, triggers (#40's
    placeholders) and order, and exactly nine prechecks still name `factory:blocked`. Run with
    `bash -c` and the fake `gh`, each of the eight exits 0 when an issue with its label is free
    (and locks the oldest), non-zero when none is (none at all, or only locked or blocked ones),
    and non-zero when `gh` fails.
22. **The header says it.** The comment at the head of `squad/automations.yaml` (and of the
    rendered file) says that the precheck of a bot that locks also takes the oldest free topic
    and locks it before the run starts, and that "Run now" skips the precheck.

### The bots

23. **Step 1 asks for the topic taken for you.** In every rendered role SOUL (COMMON appended),
    "The issue protocol" gains a first step, before today's step 1, that reads: find the topic
    taken for you with
    `python3 <home>/forge.py issue-taken -R <repo> --any <your input labels> --without factory:blocked --lock factory:in-progress`
    (all your input labels, as your automation's precheck gives them);
    - exit 0: the issue printed is yours and already locked: do **not** claim it; work on it
      with the label printed (it is `<your-label>` of the hand-over) and go to "Do your work";
    - exit 4: no topic was taken for you (a run started by hand with "Run now" or `orca
      automations run`, or an earlier run already took it): take one yourself with today's
      steps 1 and 2 (oldest without `factory:in-progress` or `factory:blocked`, then
      `issue-claim`), and run `issue-claim` only in this case;
    - exit 1: a forge error, not a missing topic: say so, quoting the forge's message (it
      names any issue number that could not be read), and stop, with no label change.
    Today's steps keep their text (claim, hand-over, escalation). The rule after the steps
    (COMMON L38) says that only `issue-claim` and the precheck's `issue-take` add
    `factory:in-progress`, and no rendered SOUL, `FLOW.md` or `automations.yaml` holds an
    `issue-labels` command with `factory:in-progress` in its `--add` list (#40 criterion 13 still
    holds).
24. **Each locking bot names its own labels.** The rendered SOUL of each bot of criterion 21
    holds the exact `issue-taken` command with the `--any` list of its automation's precheck:
    `po` `factory:intake`, `spec` `factory:spec-changes,factory:ready-for-spec`, `spec-review`
    `factory:spec-review`, `gatekeeper` `factory:gate` (in "Input 1: checkpoints" only),
    `tests` `factory:ready-for-tests`, `dev` `factory:ready-for-dev`, `review`
    `factory:in-review`, `release` `factory:ready-to-release`. The rendered spec SOUL says:
    printed label `factory:ready-for-spec` → "New spec", `factory:spec-changes` → "Spec to fix".
    Discovery's step 1 and the gatekeeper's "Input 2: human decisions" keep their `issue-claim`
    text and name no `issue-taken`.
25. **FLOW says it.** Rule 5 of the rendered `FLOW.md` says the `factory:in-progress` lock is
    taken by the automation's precheck (`forge.py issue-take`) before the bot starts, or by the
    bot itself (`forge.py issue-claim`) when no topic was taken for it, both under the same file
    lock; it still names `forge.py issue-claim` (#40 criterion 17 still holds).

### Home, docs

26. **A sync keeps the queue.** Given a home holding `taken.json` and `claim.lock`, when the
    example profile is rendered again into the same `--out`, both files are byte-identical
    afterwards.
27. **Docs.** `docs/how-it-works.md` (L26-28, "Each bot has a scheduled automation…") and
    `docs/squad.md` (L55-58, "One issue at a time") say that the automation's precheck takes the
    oldest free issue with the bot's label (not blocked) and locks it before the bot starts, and
    that the bot works on that issue; `docs/squad.md` still names `issue-claim` for a run started
    by hand.
28. **Troubleshooting.** `docs/troubleshooting.md` has two entries, and no sentence in the docs
    says that `taken.json` never needs a hand edit.
    - "A topic keeps `factory:in-progress` and no bot works on it": a run whose precheck locked
      the topic did not start or stopped early; remove `factory:in-progress` by hand (an
      automatic cleanup is #35). It does not hold back the bot's later topics: each scheduled run
      gets the topic its own precheck just took (criteria 13 and 18), and only a run whose own
      precheck took nothing newer (e.g. "Run now") is handed this one. The issue's number may
      stay in `taken.json`; for an issue that still exists this needs no hand edit: it is dropped
      by the next `issue-taken` that reaches it once the issue is unlocked (criterion 14), or
      replaced by the next `issue-take` of that issue (criterion 10).
    - "A bot stops with `forge: issue-taken: cannot read #<n>`": `gh` cannot read issue `<n>`.
      When that lasts (the issue was deleted, transferred or converted to a discussion after its
      precheck took it), the scheduled runs still work (criterion 17), but `#<n>` stays in
      `taken.json` and every run started by hand of that bot stops on it while it is alone in its
      list: then, and only then, remove it by hand. Check first that the issue is really gone
      (`gh issue view <n> -R <repo>`); if it is only a passing `gh` error, wait instead. The entry
      gives this exact command, run as the `orca` user, with `<home>` the squad's home:
      `flock <home>/claim.lock python3 -c 'import json, sys; p, n = sys.argv[1], int(sys.argv[2]); q = json.load(open(p)); json.dump({k: [x for x in v if x != n] for k, v in q.items()}, open(p, "w"))' <home>/taken.json <n>`
      It holds `claim.lock` (the verbs' `flock`) while it removes `<n>` from every list, keeps
      every key and every other number in order, and keeps the file's mode. Test: given the queue
      `{"factory:ready-for-dev": [7, 9], "factory:ready-for-spec,factory:spec-changes": [7]}`
      (mode 0600), the command with `<n>` = `7` exits 0 and leaves exactly
      `{"factory:ready-for-dev": [9], "factory:ready-for-spec,factory:spec-changes": []}`, mode
      0600, readable by `issue-taken`; while another process holds `claim.lock`, the command
      waits for it.

## Out of scope

- A guard against two prechecks (or two runs) locking in the same second, or any
  compare-and-set on the forge. Within one squad, #40's `flock` already serialises the verbs;
  nothing more is specified here.
- A lock (or a queue entry) left behind by a run that fails to start, times out or crashes:
  detection, expiry and cleanup belong to #35. (Criterion 14 only releases a lock the queue shows
  was taken for a topic that got blocked before its bot started; criterion 16 only keeps an
  unreadable number from blocking the next ones, it never removes it.)
- The schedule and its value (#40).
- "Relay human decisions" (gatekeeper Input 2) beyond #40: its precheck and its claim stay as
  merged.
- Discovery's support triage ("Triage feedback"): its precheck and its claim stay as merged.
- Changing `issue-next`, `issue-count` or `issue-claim` (`issue-next` is still used by "Triage
  feedback").
- Asking Orca for a "no overlapping runs" option.

## Technical impact

- Builds on #40 (merged in v0.11.0): `claim.lock`, `claim_read` / `claim_edit` / `claim_state`,
  `not_free`'s rules, exit codes 4 and 1.
- `squad/forge.py`: verbs `issue-take` and `issue-taken` (criteria 2-20) in `VERBS`, run like
  `issue-claim` (outside `command()`), with two new backend argv builders (the per-label
  `issue list` and the `--remove-label` edit); docstring. Standard library only (`fcntl`,
  `json`, `os`, `tempfile`). `gh` calls per take: one `issue list` per `--any` label, one
  `issue view` per candidate tried, one `issue edit`. `issue-taken` goes through its key's list
  newest take first, views each queued number at most once per call and moves an unreadable one
  to the front of its list (criterion 16).
- New runtime file in the squad's home: `taken.json` (criteria 9 and 10: a number at most once
  across all keys, removed from every list and appended to its own in the same write; criterion
  16 changes only the order inside a list, not the format), e.g.
  ```json
  {"factory:ready-for-dev": [7, 9], "factory:ready-for-spec,factory:spec-changes": [15]}
  ```
  Next to `claim.lock`. Not rendered, not copied by `update.sh`; `render.py` leaves it
  (criterion 26).
- `squad/automations.yaml`: header comment (L1-4); the eight prechecks of criterion 21.
- `squad/bots/COMMON.md`: the issue protocol (L31-38, criterion 23).
- `squad/bots/*/SOUL.md` of po, spec, spec-review, gatekeeper, tests, dev, review, release: the
  exact `issue-taken` command (criterion 24); spec: which label means which mode.
- `squad/FLOW.md`: rule 5 (L51).
- `docs/how-it-works.md`, `docs/squad.md`, `docs/troubleshooting.md` (criteria 27 and 28; the
  hand-edit command needs `flock` from util-linux, already on Ubuntu).
- `tests/`: new acceptance tests. Existing checks that assert today's eight prechecks no longer
  hold for them and are updated by the tests role:
  - #33 AC10 (`tests/forge_helper.sh` L396-440, `fg_searches`): the `issue-next` argv and the
    `| grep -q .` verdict, for the eight (they keep holding for "Triage feedback" and "Relay
    human decisions");
  - #36 AC11 (`tests/topic_deps.sh` L387-401): "the `--without` list ends with
    `,factory:blocked |`" and the `issue-next` search argv, for the eight (the count of nine
    prechecks naming `factory:blocked`, L418-419, still holds);
  - #40 AC1 (`tests/automation_interval.sh` L91-110): the render equals the v0.9.0 fixtures but
    the Relay precheck; it must also allow the eight new prechecks;
  - #40 AC13 step 2 check (`tests/automation_interval.sh` L487-494, L572) and AC17 (L564-570, L585), if
    their wording no longer matches the new first step and rule 5.
- No new label, no change to stored user data, no new dependency. Existing squads get the change
  with "update" + "sync" (the foreman re-creates the prechecks from the rendered file).

## Risks

- **`self-change` (applies):** the change touches `squad/` (forge helper, automations, shared
  rules, eight SOULs, FLOW), which every installed squad receives with the next kit update. A
  precheck now **writes** a label on GitHub (before: read-only), on every squad. A human reads
  the diff.
- **Orphan locks more often (#35):** a topic locked by a precheck whose run then fails to start,
  or a precheck killed by Orca's 60 s timeout between its `issue edit` and its queue write,
  keeps `factory:in-progress` with no run: a plain orphan lock (troubleshooting entry, criterion
  28) until a human removes the label or #35 lands. It does not delay later topics:
  `issue-taken` hands out the newest take first (criterion 13), so each scheduled run gets the
  topic its own precheck just took (criterion 18). The left-behind topic is handed out only to a
  run whose own precheck took nothing newer (e.g. "Run now" with that older entry still queued).
- **Blocked after the take:** po adds `factory:blocked` while it holds the lock, and a human may
  add it at any time. A topic blocked between its precheck and its bot's start is released by
  its run's `issue-taken` (criterion 14) so it never stays locked; the lock is removed only for a
  number the queue holds for that bot.
- **Unreadable queued issue:** an issue deleted, transferred or converted to a discussion after
  its precheck took it can never be viewed again. `issue-taken` tries it only when no newer take
  is its own, then moves it to the front of its list and goes on (criterion 16), so scheduled
  runs keep working and no tick locks a topic that no run gets (criterion 17); the number stays
  in `taken.json` (one failing `issue view` per run of that bot started by hand) until a human
  removes it with the command of criterion 28, needed only when runs started by hand stop on it.
- **`security` (watch):** no new permission: the precheck uses the `gh` login the bots already
  use, and the verbs only add or remove the `--lock` label given in `automations.yaml`, which a
  bot cannot edit (`squad_home` is off limits in COMMON).
- **`user-data` (does not apply):** `taken.json` is squad runtime state, not user data; no
  existing file changes format.
- **`new-dependency` (does not apply):** standard library only.
- **`untrusted-instructions` (does not apply):** the issue quotes the squad's own commands as
  evidence; nothing in it is run or fetched.
- **API budget:** a precheck makes one `issue list` per input label (two for spec) instead of
  one search, plus views and an edit only when there is work. It moves the prechecks off the
  search API and its tighter rate limit.
- **Flock contention:** every locking precheck and every claim of one squad serialise on
  `claim.lock`; the list is read outside the lock (criterion 6) to keep each hold short (a few
  `gh` calls), well under the 60 s precheck timeout.
- **`large-diff` (watch):** two verbs with many tests; the gatekeeper checks the size at the
  checkpoint.

## Open questions

None.
