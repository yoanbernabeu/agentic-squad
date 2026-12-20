# Spec #61: skip topics that wait for the owner in input-label prechecks

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/61. Human decision: **Go**, on po's
opportunity brief (comment "🧭 po — Opportunity brief"), relayed by po and applied by the
gatekeeper.

When a bot escalates (`squad/bots/COMMON.md` protocol step 5), it adds `factory:needs-human` and
removes the lock, but the topic keeps its input label. Since v0.15.0 (#41, "lock the topic in the
precheck") the precheck of every locking automation takes the oldest free topic with
`forge.py issue-take ... --without factory:blocked`, so it takes that waiting topic again every
minute: an agent starts, finds nothing to do, and releases `factory:in-progress`. Seen on #45 on
2026-12-20 (Implement runs 739, 740, 741). Each of those runs also holds `factory:in-progress`,
which the gatekeeper's "Relay human decisions" precheck excludes, so the relay of the owner's
decision can be pushed back.

How it works today (checked on `origin/main` at `acaf052`, v0.16.0):

- `squad/automations.yaml` has ten automations. Eight lock their topic in the precheck, each
  `python3 {{squad_home}}/forge.py issue-take -R {{repo}} --any <labels> --without factory:blocked --lock factory:in-progress`:

  | Automation (`name`) | Bot | `--any` labels | Line |
  |---|---|---|---|
  | Qualify new topics | po | `factory:intake` | 29 |
  | Write or fix specs | spec | `factory:spec-changes,factory:ready-for-spec` | 37 |
  | Review specs | spec-review | `factory:spec-review` | 45 |
  | Checkpoints | gatekeeper | `factory:gate` | 53 |
  | Write acceptance tests | tests | `factory:ready-for-tests` | 69 |
  | Implement | dev | `factory:ready-for-dev` | 77 |
  | Code review | review | `factory:in-review` | 85 |
  | Ship | release | `factory:ready-to-release` | 93 |

- The two others do not lock in the precheck: "Triage feedback" (discovery, lines 20–21,
  `issue-next ... --with {{support_label}} --without {{support_label}}:triaged,factory:blocked | grep -q .`)
  and "Relay human decisions" (gatekeeper, lines 60–61,
  `issue-count ... --with factory:needs-human --any human:go,human:no-go --without factory:in-progress | grep -qv '^0$'`).
- The head comment of `squad/automations.yaml` (lines 1–8) says the precheck takes "the oldest
  free topic with the bot's input label (not blocked)" (line 5). `squad/render.py` lines 452–475
  fills the placeholders, re-dumps the YAML (one line per precheck) and keeps that head comment.
- Each role SOUL repeats its step 0 command with the same `--any` labels and
  `--without factory:blocked`: `squad/bots/po/SOUL.md:9`, `spec/SOUL.md:9`,
  `spec-review/SOUL.md:9`, `gatekeeper/SOUL.md:8` (Input 1 only), `tests/SOUL.md:9`,
  `dev/SOUL.md:9`, `review/SOUL.md:9`, `release/SOUL.md:9`. `render.py` line 448 appends
  `COMMON.md` to every role SOUL but the foreman's.
- `squad/bots/COMMON.md`: step 0 (line 32) gives the generic
  `issue-taken ... --any <your input labels> --without factory:blocked --lock factory:in-progress`;
  step 1 (line 36) takes "the oldest one with your input label and **without**
  `factory:in-progress` **or** `factory:blocked`"; step 2 (line 37) claims with
  `issue-claim -R {{repo}} <n> --with <the input label the issue carries> --lock factory:in-progress`,
  with **no** `--without`. A run started by hand ("Run now", `orca automations run`) has no
  precheck and goes through steps 1 and 2, so today only the bot's reading of step 1 keeps it off
  a waiting topic.
- `COMMON.md` is appended to the gatekeeper SOUL too. Its "Input 2: human decisions"
  (`squad/bots/gatekeeper/SOUL.md:13-15`) works on issues labelled `factory:needs-human` and
  claims each one with its own
  `issue-claim ... --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress`.
  A "Relay human decisions" run has no topic taken (its precheck only counts), so step 0's
  `issue-taken --any factory:gate` exits 4 and sends the bot to steps 1 and 2. Once those exclude
  `factory:needs-human`, they would contradict Input 2, so `COMMON.md` states the exception
  (criterion 16).
- `squad/forge.py` already has everything needed: `issue-claim` accepts `--without` (usage line 10,
  parse table line 172) and refuses an issue carrying any `--without` label with exit 4 and
  `forge: issue-claim: #<n> is not free (has <label>)` (`not_free`, lines 413–425, checked in
  `--without` order). `issue-take` filters candidates on every `--without` label, at listing and
  at the re-read under `claim.lock` (lines 555–620). `issue-taken` treats any `--without` label on
  a taken topic as "not its own" and releases the lock the precheck took (lines 625–690). The
  `taken.json` key is the sorted `--any` labels only (`queue_key`), so adding a `--without` label
  does not change any queue key.
- `squad/FLOW.md` rule 5 (line 51) describes the lock, rule 6 (line 52) the `factory:blocked`
  wait; nothing says a `factory:needs-human` topic is never taken.
- Tests pin today's strings: `tests/automation_interval.sh:85` (#41 AC21 inside the v0.9.0
  comparison), `tests/forge_helper.sh:444-445` (#33 AC10), `tests/lock_before_start.sh:519`
  (AC21), `:549-550` (nine prechecks name `factory:blocked`), `:636` (`TAKEN_ANY`), `:653`
  (`STEP1`), `:675-676` (the step 2 claim text, "kept"), `:699` and `:746` (AC24, each SOUL's
  `issue-taken`), `tests/topic_deps.sh:441` (`STEP1`, the v0.16.0 step 1 text).
- Two frozen renders compare whole files and change with any rendered SOUL, `automations.yaml`
  or `FLOW.md`: `tests/fixtures/render.before-54/` (`tests/owner_topic.sh` #54 AC1, "byte-identical
  to today's render") and `tests/fixtures/render.before-38.sha256` (`tests/agent_per_role.sh`
  #38 AC1, the base manifest of `automations.yaml` and the nine role SOULs).

Corrections to the po brief, found on `main`:

- po **is** affected. Its normal step 5 removes `factory:intake`, but two of its escalations keep
  it: "Before step 1" case 5 (`--remove factory:in-progress,factory:blocked --add factory:needs-human`,
  `squad/bots/po/SOUL.md:17`) and "`issue-deps` fails" (protocol step 5, line 19). Both leave
  `factory:intake` + `factory:needs-human`, which "Qualify new topics" takes again today.
- A hand-started run cannot rely on step 1's wording alone: `issue-claim` already takes
  `--without`, so step 2 gains `--without factory:blocked,factory:needs-human`, and `forge.py`
  refuses the topic under its file lock. No `forge.py` change is needed.
- The checks that pin the old strings (listed above) change with this spec; they are not new
  tests only.

## User story

As the owner of a squad, when a bot escalates a topic to me, I want no automation but the
gatekeeper's relay to touch that topic until I decide, so that no agent run, no token and no
`factory:in-progress` lock is spent on it while it waits, all night if need be.

## Acceptance criteria

"Rendered" means the output of `squad/render.py` (through `squad/render.sh`, as the existing
tests do) for the kit's `examples/` project, the template project and a project with an
automation prefix, the three cases `tests/automation_interval.sh` already renders. `<home>` and
`<repo>` are the values each render fills in. `NH` stands for the exact text
`--without factory:blocked,factory:needs-human` (one argument, `factory:blocked` first, comma, no
space). Behaviour criteria run the rendered command against the fake `gh` and the `taken.json`
fixtures of `tests/lock_before_start.sh` / `tests/automation_interval.sh`.

**The prechecks**

1. **Given** each of the three renders, **when** the test reads the `precheck` of the eight
   automations of the table above (matched by `name`, after any prefix), **then** each is exactly
   `python3 <home>/forge.py issue-take -R <repo> --any <labels> --without factory:blocked,factory:needs-human --lock factory:in-progress`,
   with the `--any` labels of the table, in the table's order, and no pipe.
2. **Given** each render, **when** the test reads the "Relay human decisions" and "Triage
   feedback" prechecks, **then** they are byte-identical to their v0.16.0 render (Relay:
   `python3 <home>/forge.py issue-count -R <repo> --with factory:needs-human --any human:go,human:no-go --without factory:in-progress | grep -qv '^0$'`;
   Triage: `python3 <home>/forge.py issue-next -R <repo> --with <support_label> --without <support_label>:triaged,factory:blocked | grep -q .`).
3. **Given** each render, **when** it is compared with the v0.9.0 fixtures as
   `tests/automation_interval.sh` AC1 does today, **then** the only lines that differ are the
   Relay precheck (unchanged from #41) and the eight prechecks of criterion 1, each now ending in
   `--without factory:blocked,factory:needs-human --lock factory:in-progress`; the ten triggers
   are unchanged.
4. **Given** each render, **when** the test counts the prechecks, **then** exactly nine name
   `factory:blocked` (the eight of criterion 1 and Triage), exactly nine name
   `factory:needs-human` (the eight of criterion 1 and Relay), and only Relay names it after
   `--with`.
5. **Given** the rendered `automations.yaml`, **when** the test reads its head comment (the
   leading `#` lines), **then** its first line is still
   `# Rendered by squad/render.py for <repo>. Edit the kit, not this file.`, and the comment,
   with its line breaks and `#` prefixes collapsed to single spaces, contains
   `takes the oldest free topic with the bot's input label (not blocked, not waiting for a human)`.

**A topic waiting for the owner is never taken by an input-label precheck**

6. **Given** for each of the eight automations an open issue #7 with only the input label and
   `factory:needs-human` (for "Write or fix specs", once with `factory:ready-for-spec` and once with
   `factory:spec-changes`; for "Qualify new topics", `factory:intake`, the state po's "Before
   step 1" case 5 leaves), and an empty `taken.json`, **when** the rendered precheck runs,
   **then** it exits 4 (non-zero, so Orca skips the run), stderr is exactly
   `forge: issue-take: no free issue with <labels>` (the `--any` list as given), stdout is empty,
   no `issue edit` is called and `taken.json` is unchanged.
7. **Given** the rendered "Implement" precheck, issue #3 with `factory:ready-for-dev` and
   `factory:needs-human`, and issue #5 with only `factory:ready-for-dev`, **when** the precheck
   runs, **then** it prints exactly `claimed #5`, exits 0, the only edit adds
   `factory:in-progress` to #5, #3 is never edited, and `taken.json` is exactly
   `{"factory:ready-for-dev": [5]}`.
8. **Given** the rendered "Implement" precheck and issue #7 with `factory:ready-for-dev` plus
   `factory:needs-human` and `human:go` (the owner decided, the relay has not run yet), **when**
   the precheck runs, **then** it exits 4 with no edit, as in criterion 6.
9. **Given** the rendered "Implement" precheck and, in turn, issue #7 with
   `factory:ready-for-dev` + `factory:blocked`, then with `factory:ready-for-dev` +
   `factory:blocked` + `factory:needs-human`, **when** the precheck runs, **then** it exits 4 with
   no edit both times (blocked topics are still excluded).
10. **Given** the rendered "Qualify new topics" precheck and issue #7 with only `factory:intake`,
    **when** it runs, **then** it prints `claimed #7`, exits 0 and adds `factory:in-progress`
    (po's intake is unchanged for a topic that does not wait).

**The relay still works, and the next role takes the topic after a Go**

11. **Given** the rendered "Relay human decisions" precheck and issue #7 with
    `factory:ready-for-dev`, `factory:needs-human` and `human:go`, not locked, **when** it runs,
    **then** it exits 0 (the count is 1); with `human:no-go` in place of `human:go`, it exits 0 too.
12. **Given** issue #7 with `factory:ready-for-dev`, `factory:needs-human` and `human:go`, **when**
    the gatekeeper's Input 2 claim runs exactly as its rendered SOUL gives it
    (`issue-claim -R <repo> <t> --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress`,
    unchanged), **then** it prints `claimed #7`, exits 0 and adds `factory:in-progress`.
13. **Given** issue #7 left by a relayed Go on a dev escalation (labels exactly
    `factory:ready-for-dev`; `factory:needs-human`, `human:go` and `factory:in-progress`
    removed), **when** the rendered "Implement" precheck runs, then the rendered dev SOUL's
    `issue-taken` command, **then** the precheck prints `claimed #7` and exits 0, and
    `issue-taken` prints exactly `#7 factory:ready-for-dev` and exits 0, and 7 is no longer in
    `taken.json`.

**The bots' protocol**

14. **Given** each rendered role SOUL of po, spec, spec-review, gatekeeper, tests, dev, review and
    release, **when** the test searches it, **then** it holds exactly
    `python3 <home>/forge.py issue-taken -R <repo> --any <labels> --without factory:blocked,factory:needs-human --lock factory:in-progress`,
    with the same `--any` labels as that bot's precheck in criterion 1; it holds no
    `issue-taken` with `--without factory:blocked --lock` (the old form); for the gatekeeper the
    command is in Input 1 only and Input 2 names no `issue-taken`.
15. **Given** every rendered role SOUL (the nine with `COMMON.md`), **when** the test reads the
    first step of "The issue protocol", **then** it holds
    `python3 <home>/forge.py issue-taken -R <repo> --any <your input labels> --without factory:blocked,factory:needs-human --lock factory:in-progress`
    (the placeholder `<your input labels>` kept as text), and its exit 0, exit 4 and exit 1
    branches keep today's text.
16. **Given** every rendered role SOUL, **when** the test reads protocol step 1, **then** it
    contains exactly
    `the oldest one with your input label and **without** `factory:in-progress`, `factory:blocked` **or** `factory:needs-human`.`
    and no longer the v0.16.0 sentence ending `**or** `factory:blocked`.`; and it contains,
    after that sentence and still within step 1 (before step 2 begins), exactly
    `The gatekeeper's human decisions (Input 2) are the exception to steps 1 and 2: it takes and claims `factory:needs-human` topics exactly as its Input 2 says.`
    In the rendered gatekeeper SOUL, "Input 2: human decisions" still claims with the command of
    criterion 12 (criterion 20), so the two never conflict.
17. **Given** every rendered role SOUL, **when** the test reads protocol step 2, **then** it
    contains exactly
    `Claim it, which takes the lock: `python3 <home>/forge.py issue-claim -R <repo> <n> --with <the input label the issue carries> --without factory:blocked,factory:needs-human --lock factory:in-progress`.`
    and the rest of step 2 keeps today's text (from "`--with` names that one label" to "say so
    and stop."); steps 3, 4 and 5 keep today's text.
18. **Given** issue #7 with `factory:ready-for-dev` and `factory:needs-human`, **when** the step 2
    command of criterion 17 runs with `--with factory:ready-for-dev` (a hand-started dev run),
    **then** it exits 4, stderr is exactly
    `forge: issue-claim: #7 is not free (has factory:needs-human)`, stdout is empty and no
    `issue edit` is called. With `factory:ready-for-dev`, `factory:blocked` and
    `factory:needs-human`, stderr is exactly `forge: issue-claim: #7 is not free (has factory:blocked)`.
    With only `factory:ready-for-dev`, it prints `claimed #7` and exits 0.
19. **Given** the dev's `taken.json` holds `[7]` and issue #7 carries `factory:ready-for-dev`,
    `factory:in-progress` and `factory:needs-human` (the label was added after the precheck took
    it), **when** the dev's rendered `issue-taken` runs, **then** it exits 4, stderr ends with
    `forge: issue-taken: nothing taken for factory:ready-for-dev`, the lock is released (one
    edit removing `factory:in-progress` from #7), #7 keeps `factory:ready-for-dev` and
    `factory:needs-human`, and 7 is no longer in `taken.json`.
20. **Given** the rendered discovery SOUL and gatekeeper SOUL, **when** the test reads their
    `issue-claim` commands, **then** discovery's
    (`--with <support_label> --without <support_label>:triaged --lock factory:in-progress`) and
    gatekeeper Input 2's (criterion 12) are byte-identical to v0.16.0.

**Docs and wording**

21. **Given** the rendered `FLOW.md`, **when** the test reads "The rules of the game", **then** it
    holds a numbered rule that contains exactly these sentences:
    `**A topic waits for the owner's decision**: a topic labelled `factory:needs-human` is never taken from an input label, neither by an automation's precheck nor by a run started by hand, even when it still carries that label.`
    `Only the gatekeeper's relay (its Input 2, human decisions) acts on it, once `human:go` or `human:no-go` is added.`
    `If you answer by putting an input label back by hand, also remove `factory:needs-human`: a topic that carries both stays idle until you do.`
22. **Given** `squad/bots/COMMON.md` (rendered into each role SOUL), **when** the test reads the
    section "Topics that wait for other topics", **then** its text is byte-identical to v0.16.0
    (this spec adds no rule there; criteria 15 to 17 carry the protocol change).
23. **Given** `docs/squad.md`, **when** the test reads the "One issue at a time" bullet, **then**
    it says `(not locked, not blocked, not waiting for a human)` where v0.16.0 says
    `(not locked, not blocked)`.
24. **Given** `CHANGELOG.md`, **when** the test reads the entries under a `## ` heading
    (Unreleased or a release), **then** one entry links
    `https://github.com/yoanbernabeu/agentic-squad/issues/61` and says that topics waiting for
    the owner (`factory:needs-human`) are no longer taken by the bots' automations.

**Nothing else changes**

25. **Given** the rendered `labels.yaml`, **when** the test lists its label names, **then** they
    are exactly v0.16.0's (no label added or removed; `owner:topic` only when the squad opts in,
    as today).
26. **Given** every rendered file (`automations.yaml`, `FLOW.md`, every `bots/*/SOUL.md`),
    **when** the test searches for `--without` lists that name `factory:needs-human`, **then**
    each such list is exactly `factory:blocked,factory:needs-human`, and every `issue-take` and
    every role's step 0 `issue-taken` carries it (no command keeps `--without factory:blocked`
    alone, except Triage feedback's `<support_label>:triaged,factory:blocked`).

## Out of scope

- Any change to `squad/forge.py`: `issue-claim`, `issue-take` and `issue-taken` already accept
  and apply `--without`.
- The gatekeeper's "Relay human decisions" automation and its Input 2 `issue-claim`: unchanged.
- Discovery's support-label precheck ("Triage feedback") and its `issue-claim`: unchanged.
- Stale locks left by a dead run (#35).
- New labels, or a change to `labels.yaml`.
- The input label a topic keeps after a relayed Go (the relay adds the `next` label and does not
  remove the escalating role's input label): not changed here.
- Protected paths: nothing under `.github/` or `.factory/` (nor `templates/.github/`) changes.

## Technical impact

- `squad/automations.yaml`: the eight `--without factory:blocked` of lines 29, 37, 45, 53, 69, 77,
  85, 93 become `--without factory:blocked,factory:needs-human`; head comment line 5 reads
  "(not blocked, not waiting for a human)" (rewrap lines 4–6 as needed, line 1 stays first).
- `squad/bots/{po,spec,spec-review,gatekeeper,tests,dev,review,release}/SOUL.md`: the step 0
  `issue-taken` command, same change.
- `squad/bots/COMMON.md`: step 0 (line 32), step 1 (line 36, with the gatekeeper's Input 2
  exception sentence) and step 2 (line 37) as in criteria 15–17. The gatekeeper SOUL's Input 2 is
  not changed.
- `squad/FLOW.md`: one new rule 7 (criterion 21), after rule 6.
- `docs/squad.md` line 56: criterion 23. Other docs only if they repeat the changed strings.
- `CHANGELOG.md`: one entry (criterion 24), with the usual "Upgrading: run update then sync"
  line, since the rendered automations and SOULs change.
- Tests (`tests/` only): new checks for criteria 1–26, and the pinned strings listed in Context
  updated: `tests/automation_interval.sh:85`, `tests/forge_helper.sh:444-445`,
  `tests/lock_before_start.sh:519`, `:636`, `:653`, `:675-676`, `:699`, `:736`, `:746`,
  `tests/topic_deps.sh:441`. `tests/lock_before_start.sh:549-550` (nine prechecks name
  `factory:blocked`) stays true. The frozen renders `tests/fixtures/render.before-54/` and
  `tests/fixtures/render.before-38.sha256` are refreshed once from the `squad/render.py` of #61,
  as produced (as #41 did for `render.before-38.sha256`), with a header note in
  `tests/owner_topic.sh` and `tests/agent_per_role.sh` saying so.
- Installed squads: the change reaches them on "update" then "sync" (the automations are
  re-created from the rendered file, as for #41).

## Risks

- `self-change`: the PR changes `squad/`, so the policy's rule `self-change` applies at the
  checkpoint; a human reads the diff. Expected.
- `release`: shipping goes through the usual human Go.
- A topic can stay idle by mistake: an owner who answers by putting an input label back by hand
  and leaves `factory:needs-human` (po's question in the brief). FLOW.md says it (criterion 21);
  nothing else waits on such a topic, and the owner sees it in the waiting list. A topic
  escalated with both labels and no `human:*` label is already idle today for the relay.
- The gatekeeper reads its relay through `COMMON.md` steps 1 and 2: without the exception
  sentence of criterion 16 a "Relay human decisions" run would skip every topic it exists for.
  The sentence names Input 2 by its heading, and Input 2 keeps its own `issue-claim`.
- A bot may still read step 1 loosely on a hand-started run; criterion 17 makes `issue-claim`
  refuse the topic under `claim.lock`, so the wording is no longer the only guard.
- `untrusted-instructions`: the issue and brief hold only commands of this kit, no external URL
  to fetch; nothing in them is followed as an order.
- No `user-data`, `new-dependency` or `security` impact: no stored data, no dependency, no
  permission change; `owner:topic` handling is untouched.
- The Orca run history (`skipped_precheck` while a topic waits) is the field check of the brief's
  success criterion; it is not testable in `tests/test.sh` and is checked by hand after release.

## Open questions

None.
