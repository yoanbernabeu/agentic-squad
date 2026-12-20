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

How the code works today (checked on `main` at `e46dd43`, v0.8.0):

- `squad/bots/COMMON.md` L31-36, "The issue protocol": step 1 takes the oldest issue with the
  bot's input label and without `factory:in-progress`; step 2 adds the lock with
  `forge.py issue-labels … --add factory:in-progress`. Both happen inside the agent's run, after
  it has started and read its instructions.
- `squad/automations.yaml` L1-4: a precheck exits 0 → the run happens; anything else → the run
  is skipped. Eight of the ten prechecks (all but "Triage feedback" and "Relay human
  decisions", L20-90) are `forge.py issue-next … --without factory:in-progress | grep -q .`: they only
  read. Nothing in Orca or in the kit stops a precheck from changing labels: it is a shell
  command run by Orca as the `orca` user, with the same `gh` login the bots use.
- `orca automations create --help` (this server, 2026-12-20): "Run now in Orca and orca
  automations run intentionally bypass the precheck"; the default precheck timeout is 60 s, and a
  timeout skips the run.
- `squad/forge.py` L235-238: `issue-next` runs `gh issue list --search "label:<with>
  -label:<without>" --json number -q .[0].number`, i.e. GitHub's search index, which lags a few
  seconds behind a label change; `label:a,b` in a search matches either label. No sort key is
  passed, so `.[0]` is whatever order the search returns, not "the oldest".
- `squad/render.py` L266-268 removes and rewrites only `<out>/bots/` in the squad's home; other
  files of the home stay.
- `spec` is the only bot with two input labels (`factory:ready-for-spec`,
  `factory:spec-changes`, `squad/bots/spec/SOUL.md` L7), and they share one automation.

### Depends on #40 (spec in PR #42, not merged)

The spec of #40 adds `forge.py issue-claim` (criterion 7 there): it holds an exclusive `flock`
on `claim.lock` next to `forge.py`, re-reads the issue with `gh issue view` (not the search),
adds the lock only when the issue is free, and exits **4** when it is not. It also makes step 2 of
the issue protocol "claim it with `issue-claim`". This spec builds on that: the two new verbs
below take the **same** `claim.lock`, use the same re-read and exit code 4, and `issue-claim`
stays the way a bot locks a topic itself. Without this spec, a bot whose topic was locked by its
precheck and that then ran `issue-claim` would be refused with `locked by factory:in-progress`;
so here the bot first asks which topic was taken **for it** and runs `issue-claim` only when none
was (a run started by hand). #41 is implemented after #40 is merged.

## User story

As a squad owner, I want each automation to lock its topic before the bot's agent starts, so
that a second tick (or a second run) never finds that topic free and two bots never work on the
same topic, even when the squad looks for work every minute.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, with no network: a fake `gh` first on `PATH`,
as the #16, #33 and #40 tests do. "The fake `gh`" below keeps a state file of issues (number,
`OPEN`/`CLOSED`, label names) and logs every call (argv); it answers:

- `issue list -R <repo> --state open --label <l> --limit 1000 --json number,labels`: the open
  issues carrying `<l>`, as JSON, **newest first** (highest number first), read from a second
  file, the "list view", which a test may leave stale to play the search-index lag;
- `issue view <n> -R <repo> --json state,labels`: the issue from the state file, after an
  optional delay (`FAKE_VIEW_SLEEP`, seconds);
- `issue edit <n> -R <repo> --add-label <l>`: adds `<l>` to the issue in the state file.

"The home" is a folder holding a copy of `forge.py` and a GitHub `forge.json`, as the #33 tests
build it. "The queue" is the file `taken.json` in the home.

### The original bug

1. **Two ticks, one topic, one run.** Given one open issue #7 with `factory:ready-for-dev` and no
   lock, when the rendered "Implement" precheck runs twice in a row (`bash -c "<precheck>"`),
   then the first exits 0 and the second exits non-zero, and the fake `gh` logged exactly one
   `issue edit` (`issue edit 7 -R <repo> --add-label factory:in-progress`). The same holds when
   the list view is left stale (it still shows #7 without the lock after the first run): the
   second precheck re-reads #7, finds the lock, and exits non-zero with no `issue edit`.

### Verb `issue-take` (used by the prechecks)

2. **Syntax.** `forge.py issue-take -R <repo> --any <labels> --lock <label>`, both options
   required, `<labels>` and `<label>` validated as today's verbs do. A `--lock` value that is also
   in `--any` is a usage error. Usage errors exit 2 and config errors exit 3, with no `gh` call,
   as for every verb. The docstring at the head of `forge.py` lists the verb, and says exit 4
   means "no free issue".
3. **Oldest first, whatever the list order.** Given open issues #12, #9 and #7, each with
   `factory:ready-for-dev` and no lock, listed newest first, when
   `issue-take -R o/r --any factory:ready-for-dev --lock factory:in-progress` runs, then the fake
   `gh` logged exactly, in this order:
   `issue list -R o/r --state open --label factory:ready-for-dev --limit 1000 --json number,labels`,
   `issue view 7 -R o/r --json state,labels`, `issue edit 7 -R o/r --add-label factory:in-progress`;
   stdout is exactly `7` and a newline; the exit code is 0. "Oldest" is the lowest issue number.
   No `--search` appears in any logged call.
4. **Candidates.** The candidates are the listed issues carrying at least one `--any` label and
   not carrying the `--lock` label (per the list), in ascending number order, each once. A listed
   issue with the lock is never viewed. Given #3 (`factory:ready-for-dev`,
   `factory:in-progress`) and #5 (`factory:ready-for-dev`), the verb views and locks #5 only.
5. **Two input labels: one order across both.** Given #20 with `factory:spec-changes`, #15 and
   #30 with `factory:ready-for-spec`, none locked, when
   `issue-take -R o/r --any factory:spec-changes,factory:ready-for-spec --lock factory:in-progress`
   runs, then it lists each label once (two `issue list` calls, in the `--any` order), views and
   locks #15, and prints `15`. With #15 locked as well, it locks #20. An issue carrying both
   labels is one candidate, viewed at most once.
6. **The lock check is a re-read, not the list.** Under the exclusive `flock` on `claim.lock`
   next to `forge.py` (the file and the lock of #40's `issue-claim`; created if missing, mode
   0600), for each candidate in order, the verb views the issue; it is **free** when the view
   says `OPEN`, it carries at least one `--any` label and not the `--lock` label. Free: it runs
   the `issue edit`, then writes the queue (criterion 9), prints the number and exits 0, without
   viewing further candidates. Not free: no `issue edit` for it; the next candidate is viewed.
   Given a stale list showing #7 and #9 free while the state file has #7 locked: views 7 and 9,
   edits 9 only, prints `9`. Given the state file has #7 closed, or #7 without any `--any` label
   (its label moved on), the same: #7 is skipped. The list is read **before** the `flock` is
   taken; the `flock` is held from the first `issue view` until the verb ends.
7. **No free topic.** Given no listed candidate (an empty list, or only locked issues), or every
   candidate found not free on re-read, the verb exits **4**, prints nothing on stdout and
   `forge: issue-take: no free issue with <labels>` on stderr (`<labels>` as given to `--any`),
   runs no `issue edit`, and leaves the queue as it was (no file created when there was none).
8. **Failures.** When an `issue list` exits non-zero, the verb exits with that code and runs no
   `issue view` or `issue edit`. When an `issue view` exits non-zero, the verb exits with that
   code, runs no `issue edit` and leaves the queue unchanged. When the `issue edit` exits
   non-zero, the verb exits with that code and leaves the queue unchanged. When `gh` prints
   output that is not the expected JSON, the verb exits 1 with `forge: issue-take: cannot read
   gh's answer` on stderr and runs no `issue edit` after it.
9. **The queue.** `taken.json`, next to `forge.py`, mode 0600, is a JSON object: each key is the
   `--any` labels **sorted and joined with `,`** (so `factory:spec-changes,factory:ready-for-spec`
   and `factory:ready-for-spec,factory:spec-changes` give the same key
   `factory:ready-for-spec,factory:spec-changes`), each value the list of issue numbers (JSON
   integers) taken for that key, oldest take first. A successful `issue-take` appends its number
   to its key's list, other keys untouched. The file is replaced atomically (written to a
   temporary file in the same folder, then renamed), only while the `flock` is held. An absent
   file is an empty queue. A file that is not such an object makes `issue-take` and
   `issue-taken` exit 3 with `forge: <path> is not a valid queue` on stderr and no `gh` call.
10. **Two takes at once.** Given `FAKE_VIEW_SLEEP=1` and one free issue #7, when two
    `issue-take -R o/r --any factory:ready-for-dev --lock factory:in-progress` start at the same
    time from the same home, then exactly one exits 0 (prints `7`), the other exits 4, the fake
    `gh` logged exactly one `issue edit`, and the queue is `{"factory:ready-for-dev": [7]}`.
    Given two free issues #7 and #9 (the list view not updated between the runs), the two runs
    print `7` and `9` (one each), two `issue edit` are logged, and the queue's list holds both
    numbers, in the order the edits were logged. Given one free issue #7, an `issue-take` and
    #40's `issue-claim -R o/r 7 --with factory:ready-for-dev --lock factory:in-progress` started
    at the same time: exactly one of them exits 0, one `issue edit` is logged.

### Verb `issue-taken` (used by the bot)

11. **Syntax.** `forge.py issue-taken -R <repo> --any <labels> --lock <label>`, validated as
    `issue-take` (criterion 2). The docstring lists it.
12. **The bot gets the topic taken for it.** Under the same `flock`, the verb takes the first
    number of its key's list (key as in criterion 9) and views that issue
    (`issue view <n> -R <repo> --json state,labels`). The issue is **its own** when it is `OPEN`,
    carries the `--lock` label and at least one `--any` label. Own: the number is removed from
    the queue, stdout is exactly `<n> <label>` and a newline, where `<label>` is the first label
    of `--any`, in the order given, that the issue carries; exit 0; no `issue edit`. Not own: the
    number is removed from the queue and the next number of the list is tried. Given the queue
    `{"factory:ready-for-dev": [7, 9]}` and both issues locked with `factory:ready-for-dev`, the
    first call prints `7 factory:ready-for-dev` and leaves `[9]`, the second prints
    `9 factory:ready-for-dev` and leaves `[]`.
13. **Nothing taken for the bot.** Given no list for the key, or an empty one, or only numbers
    found not own (closed, lock removed, no `--any` label left), the verb exits **4**, prints
    nothing on stdout and `forge: issue-taken: nothing taken for <key>` on stderr, and runs no
    `issue edit`; the numbers found not own are no longer in the queue. Other keys are never
    changed.
14. **View failure keeps the entry.** When the `issue view` exits non-zero, the verb exits with
    that code, and the number stays first in the queue.
15. **Two runs, two topics.** Given `FAKE_VIEW_SLEEP=1` and the queue
    `{"factory:ready-for-dev": [7, 9]}` (both issues locked), when two `issue-taken` with
    `--any factory:ready-for-dev` start at the same time, one prints `7 factory:ready-for-dev`,
    the other `9 factory:ready-for-dev`; a third call then exits 4.
16. **Spec: which label.** Given #15 carrying `factory:ready-for-spec`, `factory:spec-changes`
    and the lock, and the queue `{"factory:ready-for-spec,factory:spec-changes": [15]}`,
    `issue-taken -R o/r --any factory:spec-changes,factory:ready-for-spec --lock factory:in-progress`
    prints `15 factory:spec-changes` (a spec to fix wins: a spec PR already exists). With only
    `factory:ready-for-spec` on #15, it prints `15 factory:ready-for-spec`.

### The automations

17. **Every locking precheck takes the topic.** In the rendered `automations.yaml` (example
    profile), the precheck of these eight automations is exactly
    `python3 <home>/forge.py issue-take -R <repo> --any <labels> --lock factory:in-progress`
    (no pipe), with `<labels>`:
    "Qualify new topics" `factory:intake`; "Write or fix specs"
    `factory:spec-changes,factory:ready-for-spec`; "Review specs" `factory:spec-review`;
    "Checkpoints" `factory:gate`; "Write acceptance tests" `factory:ready-for-tests`;
    "Implement" `factory:ready-for-dev`; "Code review" `factory:in-review`; "Ship"
    `factory:ready-to-release`. "Triage feedback" and "Relay human decisions" keep the precheck
    they have on `main` after #40. The ten automations keep their bots, names, prompts, triggers
    and order. Run with `bash -c` and the fake `gh`, each of the eight exits 0 when an issue with
    its label is free (and locks the oldest), non-zero when none is, and non-zero when `gh`
    fails.
18. **The header says it.** The comment at the head of `squad/automations.yaml` (and of the
    rendered file) says that a precheck of a bot that locks also takes the oldest free topic and
    locks it before the run starts, and that "Run now" skips the precheck.

### The bots

19. **Step 1 asks for the topic taken for you.** In every rendered role SOUL (COMMON appended),
    "The issue protocol" step 1 reads: find the topic taken for you with
    `python3 <home>/forge.py issue-taken -R <repo> --any <your input labels> --lock factory:in-progress`
    (all your input labels, as your automation's precheck gives them);
    - exit 0: the issue printed is yours and already locked: do **not** claim it; work on it
      with the label printed (it is `<your-label>` of the hand-over), and go to step 3;
    - exit 4: no topic was taken for you (a run started by hand with "Run now" or `orca
      automations run`, or the precheck's topic was taken by an earlier run): take one yourself
      with step 2 (#40's `issue-claim`), and run `issue-claim` only in this case;
    - any other exit code: end the run with no comment and no label change.
    Steps 2 (claim), 4 (hand-over) and 5 (escalation) keep #40's text, and no rendered SOUL,
    `FLOW.md` or `automations.yaml` has an `issue-labels` command with `factory:in-progress` in
    its `--add` list (#40 criterion 12 still holds).
20. **Each locking bot names its own labels.** The rendered SOUL of each bot of criterion 17
    holds the exact `issue-taken` command with the `--any` list of its automation's precheck:
    `po` `factory:intake`, `spec` `factory:spec-changes,factory:ready-for-spec`, `spec-review`
    `factory:spec-review`, `gatekeeper` `factory:gate` (in "Input 1: checkpoints" only),
    `tests` `factory:ready-for-tests`, `dev` `factory:ready-for-dev`, `review`
    `factory:in-review`, `release` `factory:ready-to-release`. The rendered spec SOUL says:
    printed label `factory:ready-for-spec` → "New spec", `factory:spec-changes` → "Spec to fix".
21. **FLOW says it.** Rule 5 of the rendered `FLOW.md` says the `factory:in-progress` lock is
    taken by the automation's precheck (`forge.py issue-take`) before the bot starts, or by the
    bot itself (`forge.py issue-claim`) when the run was started without a precheck.

### Home, docs

22. **A sync keeps the queue.** Given a home holding `taken.json` and `claim.lock`, when the
    example profile is rendered again into the same `--out`, both files are byte-identical
    afterwards.
23. **Docs.** `docs/how-it-works.md` ("Each bot has a scheduled automation…") and
    `docs/squad.md` ("One issue at a time") say that the automation's precheck takes the oldest
    free issue with the bot's label and locks it before the bot starts, and that the bot works on
    that issue. `docs/troubleshooting.md` has an entry "A topic keeps `factory:in-progress` and
    no bot works on it": a run whose precheck locked the topic did not start or stopped early;
    remove `factory:in-progress` by hand (an automatic cleanup is #35).

## Out of scope

- A guard against two prechecks (or two runs) locking in the same second, or any
  compare-and-set on the forge. Within one squad the `flock` of #40 already serialises the
  verbs; nothing more is specified here.
- A lock (or a queue entry) left behind by a run that fails to start, times out or crashes:
  detection, expiry and cleanup belong to #35.
- The schedule and its value (#40).
- "Relay human decisions" (gatekeeper Input 2) beyond what #40 specifies: its precheck and its
  claim stay as #40 writes them.
- Discovery's support triage ("Triage feedback"): its precheck and its way of taking issues stay
  as on `main` after #40.
- Changing `issue-next`, `issue-count` or `issue-claim`: they keep their behaviour (`issue-next`
  is still used by "Triage feedback").
- Asking Orca for a "no overlapping runs" option.

## Technical impact

- **Dependency:** #40, as specified in PR #42 (`issue-claim`, `claim.lock`, exit code 4, step 2
  of the issue protocol, `--without` on `issue-count`). #41 is implemented on a `main` that holds
  #40's implementation; its tests reuse #40's fake `gh` where they can.
- `squad/forge.py`: verbs `issue-take` and `issue-taken` (criteria 2-16); docstring. Standard
  library only (`fcntl`, `json`, `os`, `tempfile`). Unlike the other verbs, both read `gh`'s
  output (captured, not streamed). `gh` calls per take: one `issue list` per `--any` label, one
  `issue view` per candidate tried, one `issue edit`.
- New runtime file in the squad's home: `taken.json` (criterion 9), e.g.
  ```json
  {"factory:ready-for-dev": [7, 9], "factory:ready-for-spec,factory:spec-changes": [15]}
  ```
  Next to #40's `claim.lock`. Not rendered, not copied by `update.sh`; `render.py` leaves it
  (criterion 22).
- `squad/automations.yaml`: header comment; eight prechecks (criterion 17).
- `squad/bots/COMMON.md`: step 1 of the issue protocol (criterion 19).
- `squad/bots/*/SOUL.md` of po, spec, spec-review, gatekeeper, tests, dev, review, release: the
  exact `issue-taken` command (criterion 20); spec: which label means which mode.
- `squad/FLOW.md`: rule 5.
- `docs/how-it-works.md`, `docs/squad.md`, `docs/troubleshooting.md`.
- `tests/`: new acceptance tests. The #33 checks in `tests/forge_helper.sh` that assert today's
  `issue-next` argv for these eight prechecks ("AC10", `fg_searches`) no longer hold for them and
  are updated by the tests role (they keep holding for "Triage feedback" and "Relay human
  decisions").
- No new label, no change to stored user data, no new dependency. Existing squads get the change
  with "update" + "sync" (the foreman re-creates the prechecks from the rendered file).

## Risks

- **`self-change` (applies):** the change touches `squad/` (forge helper, automations, shared
  rules, eight SOULs, FLOW), which every installed squad receives with the next kit update. A
  precheck now **writes** a label on GitHub (before: read-only), on every squad. A human reads
  the diff.
- **Orphan locks more often (#35):** a topic locked by a precheck whose run then fails to
  start, or a precheck killed by Orca's 60 s timeout between its `issue edit` and its queue
  write, keeps `factory:in-progress`. When the queue entry was written, the next run of the
  same bot picks it up (criterion 12); otherwise a human removes the label (criterion 23) until
  #35 lands.
- **`security` (watch):** no new permission: the precheck uses the `gh` login the bots already
  use, and the verb only adds the `--lock` label given in `automations.yaml`, which a bot cannot
  edit (`squad_home` is protected by COMMON).
- **`user-data` (does not apply):** `taken.json` is squad runtime state, not user data; no
  existing file changes format.
- **`new-dependency` (does not apply):** standard library only.
- **`untrusted-instructions` (does not apply):** the issue quotes the squad's own commands as
  evidence; nothing in it is run or fetched.
- **API budget:** a precheck makes one `issue list` per input label (two for spec) instead of
  one search, plus a view and an edit only when there is work. It moves the prechecks off the
  search API and its tighter rate limit.
- **Flock contention:** all locking prechecks of one squad and its claims serialise on
  `claim.lock`; the list is read outside the lock (criterion 6) to keep each hold short (a few
  `gh` calls), well under the 60 s precheck timeout.
- **`large-diff` (watch):** two verbs with many tests; the gatekeeper checks the size at the
  checkpoint.

## Open questions

None.
