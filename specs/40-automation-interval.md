# Spec #40: owners choose how often the squad looks for work

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/40. Human decision: **Go**, given by
Yoan in Orca and [relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/40#issuecomment-7882546907)
(gatekeeper relay: [comment](https://github.com/yoanbernabeu/agentic-squad/issues/40#issuecomment-7882552849)).
The answers bind this spec:

- **One value for all ten automations.** When the key is set, "Relay human decisions" and
  "Triage feedback" use it too, with no special case. When it is absent, today's triggers stay
  unchanged.
- **The spec must require a guard against two runs taking the same issue**, "Relay human
  decisions" included (it has no lock today).
- Which values are allowed was left to this spec: settled below (criterion 3), no open question.

How the code works today (checked on `main` at `e46dd43`, v0.8.0):

- `squad/automations.yaml` L14-86: ten literal triggers, `"*/10 * * * *"` (Triage feedback, L14),
  `"*/2 * * * *"` (Relay human decisions, L54) and `"*/3 * * * *"` for the eight others. No
  placeholder in any `trigger:`.
- `squad/render.py` fills `{{placeholders}}` in `automations.yaml` (L279-291), then re-writes it
  with `yaml.safe_dump` under a one-line header (L290-291). `load_project()` (L103-120) checks the
  profile before anything is written; `large_diff_lines` is refused with
  `render: <path>: large_diff_lines must be a positive whole number, got <value>` (L115-117).
  `variables()` (L177-226) has nothing for the schedule.
- `templates/.factory/project.yaml` L18 and `docs/configuration.md` L24: only `timezone` is "for
  the automation schedules". `docs/bots/*.md` say "Checked every 3 minutes" (every 2 and 10 for
  the gatekeeper's relay and discovery).
- Foreman SOUL, "sync" (L27) replays steps 1, 4 and 5; step 5 (L22) creates or edits each
  automation with `--trigger "<trigger>"` taken from the rendered `automations.yaml`. So a hand
  edit of a trigger in Orca is put back by the next sync. (Correction to the issue: the sync's gap
  report lists bots too many or missing and orphan automations; it does not list trigger
  differences. The hand edit is reverted silently.)
- The lock: `squad/bots/COMMON.md` L32-33, step 1 takes the oldest issue with the bot's input
  label and without `factory:in-progress`, step 2 adds `factory:in-progress` with
  `forge.py issue-labels`. The gatekeeper's Input 2 (`squad/bots/gatekeeper/SOUL.md` L12-15,
  "Relay human decisions") takes no lock, and its precheck (`issue-count --with
  factory:needs-human --any human:go,human:no-go`) ignores `factory:in-progress`. Discovery
  (`squad/bots/discovery/SOUL.md`) takes no lock either.
- `squad/forge.py`: `issue-next` (L235-238) runs a GitHub **search** (`gh issue list --search`);
  `--with a,b` becomes `label:a,b` (L236), which GitHub reads as any of the labels (the spec
  bot's precheck relies on this);
  `issue-count` (L239-243) lists by `--label` and filters with jq. Exit codes 1, 2, 3 are taken
  (docstring L33-35); otherwise the helper passes the forge command's exit code through (`main`,
  L311), and `gh` itself exits 4 when authentication is required. A claim must not pass that
  through, or an expired token would read as "taken" (criterion 9).
- Feedback issues and `factory:` labels: discovery's step 1 (`squad/bots/discovery/SOUL.md` L9)
  reads "the opportunities already open (`factory:*`)", and its step 5 (L15-17) comments on and
  appends to the opportunity a feedback issue duplicates. The gatekeeper's no-go path
  (`squad/bots/gatekeeper/SOUL.md` L16) defines a topic as "an issue with at least one `factory:`
  label", and the release bot's step 6 (`squad/bots/release/SOUL.md` L16) defines it the same way
  ("A topic is an issue with at least one `factory:` label") to decide whether another open topic
  still links a feedback issue before closing it. Today no feedback issue carries a `factory:`
  label; once discovery claims one, it does (criterion 16).

### Does Orca start a run while the previous one is still going? Yes.

Facts, gathered on this server on 2026-12-20:

- `orca automations create --help` and `orca automations edit --help` offer no "no overlap",
  "skip if running" or concurrency option. The only gate before a scheduled run is `--precheck`
  ("exit code 0 continues, any other exit … skips the run"). `orca skills get orca-cli
  --reference bots` says nothing more on overlapping runs.
- `orca automations runs --json` (997 runs kept) shows only the statuses `skipped_precheck`,
  `completed` and `dispatched`; there is no status for a tick skipped because a run is alive.
  `completed` marks the launch of the run's chat, not the end of its work.
- "Write or fix specs" run 306 started at 07:23:17 UTC; its chat (`77bef195…`) was still active
  at 07:24:45. Run 307 of the same automation passed its precheck and started at 07:24:17. Two
  runs of one automation were alive at the same time.
- The lock comes late: run 306 added `factory:in-progress` to #36 at 07:23:39 (22 s after its
  start), run 307 to #40 at 07:24:26 (9 s). During that window the precheck of the next tick still
  sees the issue as free. At a 1-minute interval, a run whose agent takes more than 60 s to lock
  (busy host, slow boot) lets the next tick take the same issue.
- The search index the prechecks use lags: at about 07:28 UTC, `--search "label:factory:in-progress"`
  and `--search "-label:factory:in-progress"` both returned #36. A guard cannot rely on the
  search; it must re-read the issue itself.

So the guard below is required, and it does not depend on any Orca option.

## User story

As a squad owner, I set once, in `.factory/project.yaml`, how many minutes the squad waits
between two looks for work, so that every sync keeps my choice, and two bots never work on the
same issue even when the squad looks every minute.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, with no network (a fake `gh` on `PATH`, as the
#16 and #33 tests do). "The example" is `examples/la-douloureuse/.factory`, "the template" is
`templates/.factory`. "Render fails" means: `render.py` exits non-zero, prints the message given
on stderr, and writes nothing into `--out` (the folder does not exist afterwards when it did not
exist before).

### The key

1. **Absent key: v0.9.0 triggers, one known difference.** Three base profiles: the example, the
   template, and the example with `bot_prefix: ld`. Each is rendered with exactly these arguments,
   from a fresh, empty working directory that holds only the profile's clone `ld/`:
   `python3 <kit>/squad/render.py --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad`
   (`--out` is the relative path `squad`, so every rendered precheck reads `python3 squad/forge.py …`
   in both the fixture and the test, whatever `$TMP` is; `--clone` and `--kit` are the values
   tests/test.sh already uses). The fixtures are three files under `tests/fixtures/`
   (`automations.v0.9.0.example.yaml`, `automations.v0.9.0.template.yaml`,
   `automations.v0.9.0.prefixed.yaml`), each the `squad/automations.yaml` produced by the
   `squad/render.py` of tag `v0.9.0` (`58342de`) run with those same arguments on the same base
   profile; they are committed as produced and the test never rewrites them. For each base
   profile and each of four forms of the key (absent, `schedule:` (null), `schedule: {}`,
   `schedule: {every_minutes: null}`), the test renders with those arguments and compares
   `squad/automations.yaml` with that profile's fixture line by line (no other normalisation or
   substitution on either side). In all 12 renders:
   - both files have the same number of lines, and every line is byte-identical except exactly
     one: the "Relay human decisions" `precheck:` line (the one after `name: Relay human
     decisions`), which criterion 12 changes;
   - that line is exactly the fixture's line with ` --without factory:in-progress` inserted
     before ` | grep -qv '^0$'`. For the example and the prefixed example it is, in full:
     `  precheck: python3 squad/forge.py issue-count -R yoanbernabeu/la-douloureuse --with factory:needs-human --any human:go,human:no-go --without factory:in-progress | grep -qv '^0$'`
     and for the template the same line with `your-org/your-repo` in place of
     `yoanbernabeu/la-douloureuse`;
   - so the ten `trigger:` lines equal the fixture's: `'*/10 * * * *'` (Triage feedback),
     `'*/2 * * * *'` (Relay human decisions) and `'*/3 * * * *'` for the eight others.
   Null and empty mean absent. Criterion 1 covers only `automations.yaml`: the other rendered
   files (SOULs, `FLOW.md`, `forge.py`) change versus v0.9.0 as criteria 7 and 12-17 say and are
   not compared with v0.9.0.
2. **Set key: one trigger for all ten.** Given the example with `schedule: {every_minutes: n}`,
   when it is rendered, then all ten automations' `trigger` is exactly:
   - `* * * * *` for `n = 1`;
   - `*/n * * * *` for `n` in 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 (e.g. `*/5 * * * *`);
   - `0 * * * *` for `n = 60`.
   "Triage feedback" and "Relay human decisions" included. The reference is the example rendered
   by the same (new) kit with the key absent, with the arguments of criterion 1 (not the v0.9.0
   fixture): rendered with those arguments, `squad/automations.yaml` has the same number of lines
   as that reference, and every line is byte-identical except the ten `trigger:` lines, each of
   which is `  trigger: ` followed by the YAML form `yaml.safe_dump` gives the expected cron
   (`'* * * * *'`, `'*/5 * * * *'`, `0 * * * *`, …). Checked for every one of the 12 values.
3. **Allowed values.** Only the whole numbers 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 and 60 are
   accepted (the divisors of 60 up to 30, so every tick is evenly spaced across the hour, plus 60
   as hourly). Given `schedule.every_minutes` set to each of `0`, `-3`, `7`, `45`, `90`, `2.5`,
   `3.0`, `"3"`, `"every 3"`, `true`, `[3]`, when the profile is rendered, then render fails with
   exactly:
   `render: <path>: schedule.every_minutes must be one of 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60, got <value>`
   where `<path>` is the profile's path and `<value>` is Python's `repr` of the value read
   (`0`, `-3`, `7`, `45`, `90`, `2.5`, `3.0`, `'3'`, `'every 3'`, `True`, `[3]`).
4. **Shape of the key.** Given `schedule: 3` (or a string, or a list), render fails with
   `render: <path>: schedule must be a mapping with every_minutes, got <value>`. Given a
   `schedule` mapping with any other key (e.g. `schedule: {every_minutes: 3, relay: 1}`), render
   fails with `render: <path>: schedule has an unknown key 'relay' (only every_minutes)`: no
   per-automation override.
5. **Same check everywhere.** Given an invalid value from criterion 3, `render.py --print-home`
   and `render.py --claim <dir>` fail too, with the same message (the check is in
   `load_project()`).
6. **A sync keeps the value: no gap.** Given the example with `schedule: {every_minutes: 1}`
   rendered, then every `trigger` of `<out>/automations.yaml` is `* * * * *`, the rendered foreman
   SOUL's step 5 still passes `--trigger "<trigger>"` read from that file (unchanged text), and
   `squad/apply.sh` passes no `--trigger` (it never changes a schedule). So a sync's step 5 sets
   the configured value and leaves no difference between `automations.yaml` and Orca to report
   or revert.

### The guard against a double pick-up

7. **New verb `issue-claim`.** `forge.py issue-claim -R <repo> <n> --with <labels> [--any <labels>] [--without <labels>] --lock <label>`
   (`<labels>` and `<label>` validated as today's verbs do, `--without` comma-separated like
   `--any`; `<n>` as `number`). It:
   1. takes an exclusive lock (`fcntl.flock`, `LOCK_EX`) on the file `claim.lock` next to
      `forge.py` (created if missing, mode 0600), held until the verb ends;
   2. reads the issue with `gh issue view <n> -R <repo> --json state,labels` (not the search);
   3. the issue is **free** when it is open, carries every `--with` label, carries at least one
      `--any` label (when `--any` is given), carries none of the `--without` labels (when
      `--without` is given), and does not carry the `--lock` label;
   4. free: runs `gh issue edit <n> -R <repo> --add-label <lock>`; on success prints
      `claimed #<n>` on stdout and exits 0; if the edit fails, exits **1** whatever `gh`
      returned;
   5. not free: runs no other `gh` command, prints
      `forge: issue-claim: #<n> is not free (<reason>)` on stderr, where `<reason>` is the first
      that applies of `closed`, `missing <label>` (first missing `--with` label), `none of <labels>`
      (the `--any` list, comma-separated), `has <label>` (first `--without` label present, in the
      order given), `locked by <lock>`, and exits **4**;
   6. if the read fails, exits **1** whatever `gh` returned, and runs no `gh issue edit`.
   Usage and config errors exit 2 and 3 with no `gh` call, as for every verb. Exit 4 always
   means "not free" and nothing else: `issue-claim` never passes the forge command's exit code
   through (unlike the other verbs). The docstring lists the verb, says that `issue-claim --with`
   requires every label listed, unlike `issue-next` (whose search matches any of them), says that
   exit 4 means "not free", and says that `issue-claim` never passes the forge's exit code
   through: a failed read or edit exits 1.
8. **Two runs, one issue: exactly one wins.** Given a fake `gh` whose `issue view` reads the
   issue's labels from a state file and sleeps 1 s before answering, and whose `issue edit
   --add-label` appends to that file, and an issue with `factory:ready-for-dev` and no lock,
   when two `issue-claim -R o/r 7 --with factory:ready-for-dev --lock factory:in-progress` start
   at the same time from the same home, then exactly one exits 0, the other exits 4 with
   `locked by factory:in-progress`, and the fake `gh` logged exactly one `issue edit`.
   Given the issue already carries `factory:in-progress`, one claim exits 4 and logs no edit.
9. **A forge failure is never "taken".** Given a fake `gh` that exits 4 on `issue view` (as `gh`
   does when authentication is required), when
   `issue-claim -R o/r 7 --with factory:ready-for-dev --lock factory:in-progress` runs, then it
   exits 1 (not 4) and the fake `gh` logged no `issue edit`. Given a fake `gh` whose `issue view`
   returns an open issue with `factory:ready-for-dev` and no lock, and that exits 4 on `issue
   edit`, the same claim exits 1 (not 4). In both cases stdout has no `claimed #7`.
10. **Relay is guarded the same way.** Given the fake `gh` of criterion 8:
    - an issue with `factory:needs-human` and `human:go`, two concurrent
      `issue-claim -R o/r 7 --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress`:
      exactly one exits 0, the other exits 4, one `issue edit` logged;
    - an issue with `factory:needs-human` only: exit 4 (`none of human:go,human:no-go`), no edit;
    - an issue with `factory:needs-human`, `human:no-go` and `factory:in-progress`: exit 4, no edit;
    - a closed issue: exit 4 (`closed`), no edit.
11. **A triaged feedback issue is not free.** Given the fake `gh` of criterion 8 and an issue with
    `support` and `support:triaged` and no lock, when
    `issue-claim -R o/r 7 --with support --without support:triaged --lock factory:in-progress`
    runs, then it exits 4 with `has support:triaged` and the fake `gh` logged no `issue edit`.
    Given an issue with `support` only, the same claim exits 0 and logs one `issue edit`.
12. **Relay's precheck skips a locked issue.** `issue-count` takes an optional `--without
    <labels>`: an issue is counted only when it has none of them (jq filter, no search; without
    the option the argv is unchanged, so the #33 parity checks still hold). The rendered "Relay
    human decisions" precheck is
    `python3 <home>/forge.py issue-count -R <repo> --with factory:needs-human --any human:go,human:no-go --without factory:in-progress | grep -qv '^0$'`.
    With a fake `gh` returning two `needs-human` issues, one with `human:go` and
    `factory:in-progress`, the other with `human:go` only, the verb prints `1`; with the lock on
    both, it prints `0`.
13. **The bots claim before they work.** In every rendered role SOUL (COMMON appended):
    - step 2 of the issue protocol reads: claim it with
      `python3 <home>/forge.py issue-claim -R <repo> <n> --with <the input label the issue carries> --lock factory:in-progress`
      (`--with` names that one label, never a list: a bot with several input labels passes the
      one issue `<n>` carries, since `issue-claim` requires every label listed); if it exits 4, the issue is taken: go back to step 1 for the next oldest one, and when there
      is none, end the run with no comment and no label change;
    - no `issue-labels` command in a rendered SOUL, FLOW.md or automations.yaml has
      `factory:in-progress` in its `--add` list (the claim is the only way to take the lock;
      `--remove factory:in-progress` stays).
14. **Relay claims, and releases in its hand-over.** The rendered gatekeeper SOUL's Input 2
    claims each issue with `issue-claim … --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress`
    before reading its marker; on exit 4 it skips that issue. On `human:go`, one `issue-labels`
    command removes `factory:needs-human,human:go,factory:in-progress` and adds the `next` label;
    beside it sits at most one #36 unblock command (`--remove factory:needs-human,human:go,factory:blocked`,
    maybe with `factory:in-progress`, each label once, `--add` the next label), and no other
    `issue-labels` command. On `human:no-go`, it removes `factory:needs-human,human:no-go,factory:in-progress`
    before `issue-close`.
15. **Discovery claims each feedback issue.** The rendered discovery SOUL claims each untriaged
    feedback issue with
    `issue-claim … --with <support_label> --without <support_label>:triaged --lock factory:in-progress`
    before reading it, skips those that exit 4 (taken, or already triaged by an earlier run that
    the lagging search still shows as untriaged), and removes `factory:in-progress` in the same
    `issue-labels` command that adds `<support_label>:triaged` (both on the handled path and on
    the "cannot understand" path, before `issue-close`).
16. **A claimed feedback issue is neither an opportunity nor a topic.** Given the example with
    `support_label: feedback` instead of `support` (a non-default value), when it is rendered,
    then:
    - the rendered discovery SOUL's step 1 defines the opportunities already open as the issues
      with a `factory:` label and without the `feedback` label, and its step 5 handles a duplicate
      only against such an opportunity (never against an issue carrying `feedback`);
    - the rendered gatekeeper SOUL's topic definition reads: a topic is an issue with at least one
      `factory:` label and without the `feedback` label;
    - the rendered release SOUL's topic definition (step 6) reads the same: a topic is an issue
      with at least one `factory:` label and without the `feedback` label;
    - none of these sentences names `support` (the placeholder is filled, not hard-coded).
    So a feedback issue that holds `factory:in-progress` during its triage is never read as an
    open opportunity, never gets a duplicate comment or body line, and never counts as a topic
    that links a feedback issue (so the release bot never keeps a feedback issue open because of
    it).
17. **FLOW says it.** Rule 5 of the rendered `FLOW.md` names `forge.py issue-claim` as the way to
    take the `factory:in-progress` lock.

### Docs and template

18. `templates/.factory/project.yaml` documents the key as a commented block (`# schedule:` /
    `#   every_minutes: 3`) with the allowed values and the defaults when absent (3, Relay 2,
    Triage 10); the template still renders (criterion 1).
19. `docs/configuration.md` has a `schedule.every_minutes` row: optional; absent keeps every 3
    minutes, Relay human decisions every 2 and Triage feedback every 10; set, it applies to all
    ten automations; the allowed values; any other value stops the render; takes effect on the
    next sync; about 600 GitHub API calls per hour at 1 minute (10 prechecks), shared by every
    squad that uses the same `gh` token.
20. In `docs/bots/*.md`, every "Checked every N minutes" (and "checked every N minutes") says
    "by default" and links `configuration.md`; `docs/squad.md` ("One issue at a time") says the
    lock is taken with `forge.py issue-claim`, which refuses an issue already taken.

## Out of scope

- Per-automation intervals or overrides, and any other new key in `.factory/project.yaml`.
- Changing the default intervals (3, 2, 10 minutes).
- Changing Orca's scheduler, asking Orca for a no-overlap option, webhooks or event triggers.
- Stale locks left by a crashed run (unchanged: a human removes `factory:in-progress`).
- Changing `issue-next` or the other prechecks (they keep the search; the claim re-reads).
- Applying the new value to running automations by any path other than the existing sync.

## Technical impact

- `squad/render.py`: `load_project()` checks `schedule` (criteria 3-5); `variables()` gives three
  trigger values (e.g. `trigger_default`, `trigger_relay`, `trigger_triage`), equal to today's
  strings when the key is absent and all equal to the configured cron when set.
- `squad/automations.yaml`: the ten `trigger:` lines use those placeholders; the Relay precheck
  gains `--without factory:in-progress`.
- `squad/forge.py`: verb `issue-claim` (two `gh` calls under a file lock, exit 4 when not free
  and only then, exit 1 when the read or the edit fails whatever `gh` returned; optional
  `--without`, used by discovery's claim),
  optional `--without` on `issue-count`; docstring updated. `fcntl` is in the standard library
  (Linux server, as today).
- `squad/bots/COMMON.md`, `squad/bots/gatekeeper/SOUL.md`, `squad/bots/discovery/SOUL.md`,
  `squad/FLOW.md`: the claim (criteria 13-15, 17). Discovery's step 1 and step 5 and the
  gatekeeper's topic definition leave out any issue carrying `{{support_label}}` (criterion 16).
- `squad/bots/release/SOUL.md`: the topic definition of step 6 (L16) leaves out any issue
  carrying `{{support_label}}` (criterion 16).
- `templates/.factory/project.yaml`, `docs/configuration.md`, `docs/bots/*.md`, `docs/squad.md`.
- `tests/`: new acceptance tests and the three v0.9.0 render fixtures (criterion 1).
- `project.yaml` format, optional:
  ```yaml
  schedule:
    every_minutes: 1      # 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60
  ```
- No new dependency. No new label. No change to stored user data. Existing squads: no trigger
  changes until they set the key; the claim and the Relay precheck's `--without
  factory:in-progress` (criteria 1, 12-17) apply to every squad after "update" + "sync".

## Risks

- **`self-change` (applies):** the PR changes `squad/` (render, forge helper, the shared rules,
  three SOULs, FLOW, the automations) and `templates/`, which every installed squad receives with
  the next kit update. A human reads the diff.
- **Shared API budget:** at 1 minute, 10 prechecks make about 600 `gh` calls per hour per squad,
  plus 2 per claim. Several squads on one server share the same `gh` token and its 5,000 calls
  per hour; the docs say so (criterion 19). An owner with many squads picks a larger value.
- **The claim serialises per home only.** Two squads with different homes on the same repo would
  not share `claim.lock`; they already conflict on labels today (out of scope). Within one squad
  every run uses the same `forge.py`, so the lock covers every automation of that squad.
- **Read after write:** the claim relies on `gh issue view` seeing a label added a moment before
  by `gh issue edit`. This read is not the search index (which lags, see Context), and it runs
  after the previous claim has finished its edit.
- **Feedback issues under the lock (handled, not accepted):** a claimed feedback issue carries
  `factory:in-progress` while it is triaged. Criterion 16 leaves any issue carrying
  `<support_label>` out of discovery's open opportunities and the gatekeeper's and release bot's
  topics, so the lock
  does not turn it into one.
- **Forge errors during a claim (handled):** an expired token makes `gh` exit 4; the claim exits 1
  instead (criterion 9), so the bot sees an error, not an issue taken by another run.
- **Wasted runs:** a precheck still wakes a run while another run holds the issue (the search
  lags); that run's claim fails and it ends without changes. It costs an agent start, not a
  double pick-up.
- **`large-diff` (watch):** criteria 1-3, 8-12 and 16 bring tests and fixtures; the gatekeeper
  checks the size at the checkpoint.

## Open questions

None.
