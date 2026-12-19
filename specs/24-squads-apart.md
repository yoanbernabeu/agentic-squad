# Spec #24: several squads on one server stay apart

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/24. Human decision: **Go**, given by
Yoan in Orca and relayed on the issue, with two more answers that bind this spec:

- PR #12 is **not** the basis of this work: the fix goes through the normal flow. This spec is
  written from the code on `main`, not from that PR.
- Moving an already-running prefixed squad out of `~/.squad` is **in scope and automatic**: an
  existing prefixed squad upgrades with "update" + "sync", with no manual step, and ends with no
  duplicated and no orphaned automation.

The README promises that several squads can share one server if each profile sets a
`bot_prefix`. They cannot: every squad renders into the same `~/.squad`, and the automations of
two squads have the same names. Feedback #10 and #11 (one outside reporter, a real install with
two squads) describe it; their content was read as data only.

How the code works today (checked on `main` at `24711e1`, v0.3.0):

- `README.md` L77-78: "Several projects on one server? Give each profile a `bot_prefix`: the
  bots become `shop-foreman`, `shop-po`, `shop-dev`… and the squads never mix."
- `docs/configuration.md` L25: the `bot_prefix` row says the same, with no word on folders or
  automations.
- `squad/render.sh` L6: `OUT="${SQUAD_HOME:-$HOME/.squad}"`. L7: the clone is the first
  argument, else the content of `$OUT/clone`. L9 pulls the clone, L10-11 create `$OUT` and write
  `$OUT/clone` **before** rendering, L12 runs `render.py --out "$OUT"`.
- `squad/apply.sh` L6 and `squad/update.sh` L12: the same `OUT="${SQUAD_HOME:-$HOME/.squad}"`.
  `update.sh` L65-71 checks that the new kit renders one profile only: the clone named in
  `$OUT/clone`. `apply.sh` copies every `$OUT/bots/<name>/SOUL.md` into
  `${ORCA_BOTS_DIR:-$HOME/.orca/bots}/<name>/` and creates the labels with `gh`; it never
  touches automations.
- `squad/render.py` L171-174: `<out>/bots` is deleted (`shutil.rmtree`, L172-173) and recreated
  on every render, whatever squad it held. L189-193: in `automations.yaml`, only `bot` gets the
  prefix (`bot_name`, L89-92); `name` is kept as written in the kit. L169: `{{squad_home}}` is
  the `--out` path as given. L28: `PREFIX = re.compile(r"[a-z0-9]+(-[a-z0-9]+)*")`, the pattern a
  `bot_prefix` must fully match (L80). L205-206: `comments.py` is copied into `<out>`.
- `squad/automations.yaml`: 10 automations, named `Triage feedback`, `Qualify new topics`,
  `Write or fix specs`, `Review specs`, `Checkpoints`, `Relay human decisions`,
  `Write acceptance tests`, `Implement`, `Code review`, `Ship`.
- `squad/bots/foreman/SOUL.md` L18, L21, L33, L38: the foreman runs `{{kit}}/squad/render.sh`
  (no argument), `{{kit}}/squad/apply.sh` and `{{kit}}/squad/update.sh check|apply`, never with
  `SQUAD_HOME`, so always on `~/.squad`. L22: an automation "that already exists under the same
  name is updated with `automations edit`", with no condition on its bot.
- Automations live in Orca, not in files. The foreman creates them with `orca-ide automations`.
  `orca-ide automations list --json` gives, per automation, `id`, `name` and `bot.botId`;
  `orca-ide bot list --json` gives, per bot, `id` and `name`; `orca-ide automations edit <id>
  --name <name>` renames one (its run history stays); `orca-ide automations remove <id>` removes
  one.
- `docs/manual-setup.md` L59 and L66, and `.claude/skills/install-squad/SKILL.md` L125 and L136,
  run `render.sh <clone>` then `apply.sh` with no `SQUAD_HOME`.
- `tests/test.sh` renders with `render.py` into temporary folders and tests `update.sh` with
  `SQUAD_HOME` and `KIT_FROM` (L68-89). `render.sh` and `apply.sh` have no test today. The yq
  tests (L91-211, stubs L110-128) show the pattern used to stub commands (`uname`, `curl`) first in `PATH`.

What the brief got right and wrong: every file and line it cites was true on `4ec5e33`
(`render.py:172` was the `rmtree` line); on `24711e1` `render.py` has moved by one line and the
`rmtree` is at L172-173. One thing it does not say, and that
shapes the migration: during "update", the foreman that runs the sync is the **old** foreman, with
the instructions of the old kit already in its conversation. It runs `render.sh` with no argument
and `apply.sh` with no `SQUAD_HOME`, then creates the automations itself, matching them by name.
So the migration cannot depend on new foreman instructions: `render.sh` and `apply.sh` must do it.

## User story

As an owner who runs several squads on one server, each with its own `bot_prefix` and repo, I
want each squad to keep its own definitions and its own automations, and my running squads to
move to that layout on their next "update" + "sync" by themselves, so that a second squad never
erases, drives or steals the first one's.

## Acceptance criteria

Terms used below:

- **a prefixed squad `p`**: a profile with `bot_prefix: p` (a valid prefix: it fully matches
  `[a-z0-9]+(-[a-z0-9]+)*`, the `PREFIX` pattern of `render.py` L28).
  **An unprefixed squad**: a profile with no `bot_prefix`, or one that reads as empty
  (criterion 7).
- **the home of a squad**: `$HOME/.squad` for an unprefixed squad, `$HOME/.squad-<p>` for a
  prefixed squad `p` (for example `$HOME/.squad-shop` for `bot_prefix: shop`). `$HOME` is the
  environment variable, read at run time.
- **the identity of a home**: the `repo` and `bot_prefix` (absent and empty are the same) of
  `<home>/project.yaml`. A home whose `project.yaml` is missing has no identity. A home whose
  `project.yaml` cannot be parsed, or has no `repo`, has an unknown identity, which never matches.
- **the base names**: the 10 names of `squad/automations.yaml` listed above.
- **a test clone**: a git repo holding a `.factory/` (a copy of `examples/la-douloureuse/.factory`
  with `repo` and `bot_prefix` set as the criterion says), cloned from a local bare repo, so
  `git pull --ff-only` works with no network.
- **the Orca stub**: an executable `orca-ide` first in `PATH` that answers `bot list --json` and
  `automations list --json` from fixture files (same JSON shape as the real CLI:
  `{"ok": true, "result": {"bots": [{"id", "name", …}]}}` and
  `{"ok": true, "result": {"automations": [{"id", "name", "createdAt", "bot": {"botId"}, …}]}}`),
  and logs every call with its arguments. A `gh` stub that logs and exits 0 stands for `gh`.
  `ORCA_BOTS_DIR` points to a temporary folder.

Every criterion runs in `tests/test.sh` with `HOME` set to a temporary folder, no network and no
Orca server.

### Rendered output

1. **Prefixed automation names.**
   Given the example with `bot_prefix: ld`,
   when it is rendered with `render.py`,
   then the 10 `name` values of `<out>/automations.yaml` are exactly the base names, in the same
   order, each written `ld: <base name>` (for example `ld: Triage feedback`,
   `ld: Relay human decisions`), every `bot` is `ld-<role>` as today, and no two automations of
   the file share a name.

2. **An unprefixed squad renders as today.**
   Given the example without `bot_prefix`,
   when it is rendered with `render.py`,
   then the 10 `name` values of `<out>/automations.yaml` are exactly the base names, unchanged
   (no `: ` prefix), the bot folders are the 10 role names, and every rendered file except
   `bots/foreman/SOUL.md` is byte-identical to the render of the kit before this change (checked
   in the PR review, like spec #17; `tests/test.sh` pins the names and the folder names).
   Given an unprefixed test clone and an empty `$HOME`,
   when `render.sh <clone>` runs with no `SQUAD_HOME`,
   then it writes `$HOME/.squad` (with `clone`, `bots/`, `automations.yaml`, `policy.yaml`,
   `FLOW.md`, `labels.yaml`, `project.yaml`, `comments.py`) and creates no other folder in `$HOME`.

3. **Two prefixed squads render apart.**
   Given test clone A (`repo: o/alpha`, `bot_prefix: alpha`) and test clone B
   (`repo: o/beta`, `bot_prefix: beta`) and an empty `$HOME`,
   when `render.sh <A>` then `render.sh <B>` run with no `SQUAD_HOME`,
   then `$HOME/.squad-alpha` holds A (`clone` is A's path, `bots/` holds only `alpha-*`
   folders, `project.yaml` is A's) and is byte-identical to what it was after the first render,
   `$HOME/.squad-beta` holds B the same way, and `$HOME/.squad` does not exist.
   The same holds when an unprefixed squad and a prefixed one share the server: the unprefixed
   one in `$HOME/.squad`, the other in `$HOME/.squad-<p>`.

4. **render.sh says where it rendered.**
   Given any successful `render.sh` run,
   then its last line on stdout is exactly
   `Next: SQUAD_HOME=<home> <kit>/squad/apply.sh` (`<home>` the absolute home written, `<kit>`
   the kit folder), after the summary line of `render.py`.

### Guard against another squad's home

5. **render.py refuses a home that holds another squad.**
   Given an `--out` folder whose identity differs from the profile's (another `repo`, or another
   `bot_prefix`, or an unknown identity),
   when `render.py` runs,
   then it exits with status 1 and prints on stderr exactly one line that starts with
   `render: <out> holds another squad (` and ends with `: nothing written`, naming the other
   `repo` and `bot_prefix` (`?` when unknown) and the profile's, and every file under `--out` is
   unchanged (same list of files, same bytes).
   Given an `--out` folder with no `project.yaml`, or one whose identity matches,
   then `render.py` renders as today.

6. **render.sh writes nothing either.**
   Given the case of criterion 5 reached through `render.sh` (for example
   `SQUAD_HOME=$HOME/.squad-alpha render.sh <B>`),
   when it runs,
   then it exits with status 1, prints the message of criterion 5, and `clone` and every other
   file of that home are unchanged. (`render.sh` writes `clone` only after `render.py`
   succeeds.)

### The home each script uses

7. **render.sh picks the home from the profile.**
   Given `SQUAD_HOME` unset or empty,
   when `render.sh [<clone>]` runs,
   then the clone is the argument, else the content of `$HOME/.squad/clone` (as today), and,
   after the `git pull`, the home is the home of that clone's profile (criterion 2 and 3).
   Given `SQUAD_HOME` set and not empty,
   then the home is `SQUAD_HOME`, the clone is the argument, else `$SQUAD_HOME/clone`, and no
   migration runs (criteria 14-19 apply only when `SQUAD_HOME` is unset or empty).
   `apply.sh` keeps `SQUAD_HOME`, else `$HOME/.squad`, as today.
   `render.sh` reads `bot_prefix` exactly as `render.py` does (`load_project`, L79 on `main`:
   `str(data.get("bot_prefix") or "")`), so the two never pick different homes: a YAML number
   such as `bot_prefix: 2024` gives the home `$HOME/.squad-2024` (and bots `2024-<role>`);
   `bot_prefix: false`, `bot_prefix: 0`, `bot_prefix: ""` or no `bot_prefix` give the unprefixed
   home `$HOME/.squad`.

8. **The foreman always passes its own home.**
   Given a prefixed squad `p` rendered into `<out>` with `--kit <kit>` and `--clone <clone>`,
   and then an unprefixed squad,
   when the foreman's SOUL.md is rendered,
   then it contains `SQUAD_HOME=<out> <kit>/squad/render.sh <clone>`,
   `SQUAD_HOME=<out> <kit>/squad/apply.sh`, `SQUAD_HOME=<out> <kit>/squad/update.sh check` and
   `SQUAD_HOME=<out> <kit>/squad/update.sh apply`, and every occurrence of `/squad/render.sh`,
   `/squad/apply.sh` and `/squad/update.sh` in it is part of one of these four commands.

9. **The foreman never touches another squad's automations.**
   Given the rendered foreman SOUL.md of a prefixed squad `p`,
   then its step "Create the automations" contains exactly this sentence (with `<out>` the
   rendered home):
   ``Only automations whose bot is one of this squad's bots (the folders of `<out>/bots/`) are yours: never edit or remove any other automation, even one with the same name.``
   and says that an automation is updated with `automations edit` only when one exists with the
   **same name and the same bot**; the "sync" section reports orphan automations among this
   squad's bots only.

10. **render.sh acts on no path when it cannot work out the home.**
    Given `SQUAD_HOME` unset (or empty, criterion 7) and a test clone whose `.factory/project.yaml` is, in turn:
    missing; not parseable YAML; without `repo`; with `bot_prefix: Shop`; with
    `bot_prefix: a/b`; with `bot_prefix: x/../../y`,
    and, for each, first an empty `$HOME`, then a `$HOME/.squad` in the state of criterion 14
    (a real folder of squad `ld` whose `clone` names that test clone),
    when `render.sh <clone>` runs (and, with that `$HOME/.squad`, `render.sh` with no argument),
    then it exits with status 1, prints `render.py`'s error on stderr, creates no folder and no
    link in `$HOME`, moves and renames nothing, writes no `clone` file, and `$HOME/.squad`, when
    present, stays byte-identical (same list of files, same bytes, still a real folder).
    `render.py`'s errors today (`load_project`, L70-86 on `main`), which `render.sh` prints as
    they are: `render: <file> not found. Copy templates/.factory/project.yaml into the repo and
    fill it in.`; `render: <file>: missing repo`; `render: <file>: bot_prefix must be lowercase
    letters, digits and dashes, got '<value>'` (for `Shop`, `a/b` and `x/../../y`). A file that
    is not parseable YAML has no `render:` line: `yaml.safe_load` (L73) raises, and `render.py`
    prints a Python traceback whose last lines are the `yaml` error (for example
    `yaml.parser.ParserError: while parsing a flow sequence`, with line and column), and exits
    with status 1.
    (`render.sh` validates the profile through `render.py` before it builds, creates or moves
    any path.)

### update.sh with several squads

11. **Every squad is checked against the new kit.**
    Given `$HOME/.squad` holding an unprefixed squad (clone A) and `$HOME/.squad-beta` holding
    squad `beta` (clone B), and a new kit (`KIT_FROM`) that renders A but not B,
    when `update.sh check` (then `update.sh apply`) runs, with or without `SQUAD_HOME`,
    then it prints a line that starts with
    `BLOCKED: the new kit cannot render the squad in <home of B> (o/beta). Fix its .factory/ first:`
    followed by render.py's error, exits with status 3, and (for `apply`) leaves the installed
    kit unchanged.
    The squads checked are: `$HOME/.squad` when it is a real folder (not a link) with a `clone`
    file, every real folder `$HOME/.squad-<p>` with a `clone` file whose `<p>` fully matches
    `[a-z0-9]+(-[a-z0-9]+)*` (the `PREFIX` pattern of `render.py` L28), and
    `SQUAD_HOME` when set and not already in the list (compared by resolved path), in that order,
    each once. Any other folder is not a squad and is never checked: for example
    `$HOME/.squad-shop.old` (the backup of criterion 21), `$HOME/.squad.bak-*` (criterion 17) or
    `$HOME/.squad-Shop`.
    Given the two squads above and also a real folder `$HOME/.squad-beta.old` holding a `clone`
    file that names a path that does not exist, and a new kit that renders A and B,
    then `update.sh check` prints `UPDATE AVAILABLE`, no line of its output names
    `.squad-beta.old`, and `update.sh apply` ends with the line of criterion 12, which names
    `beta-foreman` once.
    Given a new kit that renders both,
    then `update.sh check` prints `UPDATE AVAILABLE` as today.

12. **apply names every squad to sync.**
    Given the two squads of criterion 11 and a new kit that renders both,
    when `update.sh apply` runs,
    then its last line is exactly
    `UPDATED to <ref>. Previous kit kept in <backup>. Next: sync every squad on this server: foreman, beta-foreman.`
    (the foreman of each checked squad, in the order of criterion 11; a folder that criterion 11
    leaves out, such as `$HOME/.squad-beta.old`, adds no name).
    With one squad, the line ends with `Next: sync every squad on this server: <its foreman>.`

13. **The existing update tests keep passing**, with `HOME` set to the test's temporary home
    (`tests/test.sh` L68-89), and no network.

### Automatic migration of a running prefixed squad

The state the kit before this change leaves on a server with one prefixed squad `p`: `$HOME/.squad`
is a real folder whose identity is (that repo, `p`), its bots are `p-*`, and its automations in
Orca have the base names and `p-*` bots. The old foreman's "update" + "sync" then runs, with the
new kit: `render.sh` (no argument, no `SQUAD_HOME`), `apply.sh` (no `SQUAD_HOME`), then creates
or edits the automations of `$HOME/.squad/automations.yaml` by name.

14. **Definitions move to the squad's own home.**
    Given that state (squad `ld`, test clone C) and no `$HOME/.squad-ld`,
    when `render.sh` runs with no argument and no `SQUAD_HOME`,
    then `$HOME/.squad` is moved (renamed, not copied) to `$HOME/.squad-ld`, then
    `$HOME/.squad` is created as a symbolic link to `$HOME/.squad-ld`, then the squad is rendered
    into `$HOME/.squad-ld`; it prints
    `Moved <HOME>/.squad to <HOME>/.squad-ld (this squad's own home).`; every file of the old
    folder that the render does not rewrite (for example a file the owner added) is in
    `$HOME/.squad-ld`; and the rendered foreman SOUL.md names `$HOME/.squad-ld` (criterion 8).
    Through the link, the old foreman's `apply.sh` and its reading of
    `$HOME/.squad/automations.yaml` reach the new home.

15. **Automations are renamed, never duplicated.**
    Given the migrated home of criterion 14, bots `ld-*` in Orca, and, in Orca, the 10
    automations of those bots under their base names,
    when `apply.sh` runs (with no `SQUAD_HOME`, through the link, or with
    `SQUAD_HOME=$HOME/.squad-ld`),
    then, before installing any SOUL.md or label, it runs, for each entry of
    `<home>/automations.yaml`, exactly one
    `orca-ide automations edit <id> --name "ld: <base name>"` on the automation of that bot
    with that base name, prints `🔁 automation renamed: <bot> "<base name>" → "ld: <base name>"`,
    and then works as today.
    The rules, per entry (bot `b`, new name `ld: N`), among the automations whose `bot.botId` is
    the id of the bot named `b`:
    - one or more named `N` and none named `ld: N`: the oldest (smallest `createdAt`) is renamed,
      the others are removed with `orca-ide automations remove <id>`;
    - one named `ld: N` and one or more named `N`: those named `N` are removed;
    - none named `N`: nothing is done;
    - bot `b` not in Orca: nothing is done for that entry (`apply.sh` lists it as today).
    An automation whose bot is not one of the squad's bots is never edited or removed, even when
    its name is a base name or `ld: N` (checked with a fixture holding the base-named
    automations of an unprefixed squad and of another prefixed squad).
    After this, the old foreman finds each `ld: N` under its name and edits it: no automation is
    created twice and none is left behind.

16. **Idempotent.**
    Given the state after criteria 14 and 15 (the link, the new home, the renamed automations in
    the Orca fixture),
    when `render.sh` then `apply.sh` run again, the same way,
    then nothing is moved, no `$HOME/.squad.bak-*` folder is created, the link is unchanged,
    the home holds the same files, and `apply.sh` runs no `automations edit` and no
    `automations remove`.

17. **The target home already exists.**
    Given the state of criterion 14 and an existing `$HOME/.squad-ld`:
    - whose identity is (C's repo, `ld`): `$HOME/.squad` is moved to
      `$HOME/.squad.bak-<YYYYmmdd-HHMMSS>` (never deleted), the link is created, the squad is
      rendered into `$HOME/.squad-ld`, and the message names the backup;
    - with another identity, or an unknown one, or files but no `project.yaml`: `render.sh`
      exits with status 1, prints the message of criterion 5 for `$HOME/.squad-ld`, and moves,
      creates and changes nothing (`$HOME/.squad` and `$HOME/.squad-ld` stay byte-identical, no
      link). An empty `$HOME/.squad-ld` counts as absent.

18. **`$HOME/.squad` holds something else: it is left alone.**
    Given `$HOME/.squad` holding an unprefixed squad, or a prefixed squad with another repo or
    another prefix, and a prefixed squad `p` rendered with `render.sh <clone of p>` and no
    `SQUAD_HOME`,
    then `$HOME/.squad` stays byte-identical (no move, no link) and `p` is rendered into
    `$HOME/.squad-p`.

19. **The link never blocks an unprefixed squad.**
    Given `$HOME/.squad` as a link to `$HOME/.squad-ld` (after criterion 14) and an unprefixed
    test clone,
    when `render.sh <clone>` runs with no `SQUAD_HOME`,
    then it removes the link (never its target: `$HOME/.squad-ld` stays byte-identical), creates
    `$HOME/.squad` as a real folder and renders the unprefixed squad into it.

20. **An unprefixed squad does not call Orca.**
    Given an unprefixed squad,
    when `apply.sh` runs,
    then it never calls `orca-ide` (the stub logs no call) and its output is as today.
    Given a prefixed squad and an `orca-ide` that exits non-zero or prints JSON that cannot be
    read,
    when `apply.sh` runs,
    then it exits with status 4, prints on stderr a line that starts with
    `apply.sh: cannot read the bots or automations from Orca`, and installs no SOUL.md, creates
    no label, and renames or removes nothing.

### Docs

21. **The docs say where each squad lives.**
    - `README.md`, the `bot_prefix` paragraph (L77-78), says each squad then has its own folder
      and automations, and contains `~/.squad-shop` and `shop: Triage feedback`.
    - `docs/configuration.md`, the `bot_prefix` row, contains `~/.squad-shop` and
      `shop: Triage feedback`, and says that an unprefixed squad stays in `~/.squad`.
    - `docs/manual-setup.md` step 6.3 says the squad is rendered into `~/.squad/`, or
      `~/.squad-<bot_prefix>/` with a prefix; step 7.2 runs `apply.sh` with the
      `SQUAD_HOME=...` that `render.sh` prints (criterion 4).
    - `.claude/skills/install-squad/SKILL.md` runs `apply.sh` with the `SQUAD_HOME` that
      `render.sh` printed.
    - `docs/troubleshooting.md` has a section on a server where two prefixed squads already
      overwrote each other before this change (see Risks). The recovery is, in this order:
      (a) render the lost squad again with
      `SQUAD_HOME=~/.squad-<prefix> <kit>/squad/render.sh <its clone>`; (b) run
      `SQUAD_HOME=~/.squad-<prefix> <kit>/squad/apply.sh`, which installs the new SOULs that name
      `~/.squad-<prefix>` and renames that squad's automations (criterion 15); (c) only then ask
      its foreman to "sync". The section contains the exact string
      `SQUAD_HOME=~/.squad-<prefix> <kit>/squad/apply.sh`, placed after the render command and
      before "sync". It also says why the foreman cannot do (a) and (b) itself: until (b), its
      SOUL runs `render.sh` and `apply.sh` with no argument and no `SQUAD_HOME`, so a "sync"
      would reach the other squad's home through the `~/.squad` link.
    - `docs/troubleshooting.md` has a section on the message of criterion 5, which contains the
      string `holds another squad`, and gives the recovery when the home is the squad's own (for
      example after `repo` changed in `.factory/project.yaml`): move the old home aside (for
      example `mv <home> <home>.old`, never delete it; `update.sh` ignores that backup,
      criterion 11), then run
      `SQUAD_HOME=<home> <kit>/squad/render.sh <clone>`, then ask the squad's foreman to "sync".

### The foreman after an update

22. **The foreman asks for every other squad to be synced.**
    Given the rendered foreman SOUL.md of any squad (prefixed or not),
    then its "update" section contains exactly this sentence:
    ``After `update.sh apply`, the kit is new for every squad on this server: in your report, name every foreman of its last line (`Next: sync every squad on this server: ...`) other than yourself, and ask the owner to tell each of them "sync".``
    (it says `update.sh apply` with no `/squad/` before it, so criterion 8 still holds).

## Out of scope

- One kit version per squad: the kit stays shared by every squad of the server.
- Any change to the bots' roles or to the flow (`FLOW.md`, labels, policy rules).
- A UI or command to list the squads of a server.
- Softening the README line on `bot_prefix` before this change ships.
- Closing or reusing PR #12: left to Yoan.
- Renaming the bots: their names (`<bot_prefix>-<role>`) do not change.
- Rebuilding the definitions of a squad that another squad already overwrote before this
  change (they are gone from the server), and making its old foreman repair it: criterion 21
  documents the manual recovery (render with `SQUAD_HOME`, then `apply.sh` with `SQUAD_HOME`,
  then "sync").
- Removing the `~/.squad` link after a migration: it stays until an unprefixed squad needs the
  folder (criterion 19).
- `CHANGELOG.md`: written by the release bot.

## Technical impact

**Files**

- `squad/render.py`: identity guard on `--out` before anything is written (criterion 5);
  automation `name` written `<bot_prefix>: <name>` when prefixed (L189-193), unchanged
  otherwise; new placeholder only if needed for the foreman's commands (`{{clone}}` and
  `{{squad_home}}` already exist).
- `squad/render.sh`: home from the profile (criterion 7), migration (14, 16-19), `clone` written
  after a successful render (6), last line `Next: ...` (4), header comment updated. With
  `SQUAD_HOME` unset, it gets the profile's `bot_prefix` from `render.py` (the same
  `load_project`, for example a mode that validates the profile and prints the home) before it
  builds, creates or moves any path, and stops with `render.py`'s error when that fails (10).
  It never parses `project.yaml` itself.
- `squad/apply.sh`: automation renaming for prefixed squads through `orca-ide` (15, 20), before
  installing SOULs and labels; exit status 4 on an Orca read failure.
- `squad/update.sh`: check every squad of the server (11), name every foreman after `apply`
  (12).
- `squad/bots/foreman/SOUL.md`: `SQUAD_HOME={{squad_home}}` on every script call, `{{clone}}` on
  `render.sh`, the ownership sentence and the "same name and same bot" rule (8, 9), and the
  sentence asking for every other squad to be synced after an update (22).
- `README.md`, `docs/configuration.md`, `docs/manual-setup.md`, `docs/troubleshooting.md`,
  `.claude/skills/install-squad/SKILL.md` (21).
- `tests/test.sh` (and a sourced file, like `tests/owner_language.sh`): the tests bot adds the
  checks, with the local bare repo, the `orca-ide` and `gh` stubs and a temporary `HOME`.

**Stored data**

- On disk: a prefixed squad's definitions move from `~/.squad` to `~/.squad-<prefix>`, and
  `~/.squad` becomes a symbolic link to it. The files themselves keep their format.
  `<home>/automations.yaml` keeps its format; only the `name` values of a prefixed squad change.
- In Orca: the automations of a prefixed squad are renamed `<prefix>: <name>` (same id, same
  run history); duplicates are removed.
- `project.yaml` gets no new key.

**Dependencies**

No new runtime dependency. `apply.sh` now calls `orca-ide` (already installed on the server by
`install/bootstrap.sh` and already used by the foreman), only for prefixed squads, and reads its
JSON with Python's `json` (standard library). The fields it relies on are `result.bots[].id`,
`result.bots[].name`, `result.automations[].id`, `.name`, `.createdAt` and `.bot.botId`.

## Risks

- **`self-change`** (policy `always`): the PR changes `squad/` (render, apply, update, foreman
  SOUL) and `.claude/skills/`, so a human reads the diff before merge. Every squad that runs
  "update" gets it. Unprefixed squads keep their folder and automation names (criterion 2) and
  do not call Orca from `apply.sh` (criterion 20).
- **`user-data`** (policy `spec`): the change moves existing user folders (`~/.squad`) and
  renames automations in Orca. Data loss is prevented by:
  - moving, never deleting: `~/.squad` is renamed, files the render does not rewrite stay
    (criterion 14); when the target already belongs to the squad, the old folder goes to a
    timestamped `~/.squad.bak-*` (17);
  - refusing before writing anything when a home belongs to another squad or cannot be
    identified (5, 6, 17);
  - leaving `~/.squad` untouched when it holds another squad (18), and removing only a link,
    never its target (19);
  - renaming automations with `automations edit` (id and run history kept); removal only for
    a same-bot duplicate of an automation that stays; never touching another squad's
    automations (15); stopping before any change when Orca cannot be read (20);
  - being idempotent (16).
- **The old foreman runs the migration.** During "update", the foreman still follows the old
  kit's instructions. The migration therefore lives in `render.sh` and `apply.sh`, and the link
  `~/.squad` → `~/.squad-<prefix>` lets the old foreman's commands reach the new home. If the
  foreman edits automations before running `apply.sh`, it would create the new names next to the
  old ones; the next `apply.sh` removes those old-named duplicates (15), so the state still
  converges.
- **Servers already hit by the bug.** When two prefixed squads already shared `~/.squad`, it
  holds only the last one rendered: that one migrates automatically. The other squad's
  definitions were already overwritten before this change, and its bots, foreman included,
  keep the old SOULs, which run `render.sh` and `apply.sh` with no argument and no `SQUAD_HOME`
  (`squad/bots/foreman/SOUL.md` L18, L21 on `main`). Asked to "sync", that foreman would
  re-sync the other squad through the `~/.squad` link and leave its own automations under their
  base names. Criterion 21 documents the recovery, run by hand in this order: render with
  `SQUAD_HOME=~/.squad-<prefix> <kit>/squad/render.sh <its clone>`, then
  `SQUAD_HOME=~/.squad-<prefix> <kit>/squad/apply.sh` (new SOULs naming its own home, automations
  renamed, criterion 15), and only then ask its foreman to "sync".
- **Orca CLI shape.** `apply.sh` depends on the JSON of `orca-ide bot list` and
  `automations list`. Tests use a stub; per the brief's success criterion, the migration is
  checked once on a live Orca server before release.
- **A repo renamed in the profile** now hits the guard (criterion 5) on its own home; the
  message says which home and which repos, and `docs/troubleshooting.md` gives the recovery:
  move the old home aside, render with `SQUAD_HOME=<home>`, then "sync" (criterion 21).
- **`untrusted-instructions`**: #10 and #11 come from an outside reporter; they were used as
  evidence only, nothing in them was followed.
- **`release`**: unchanged. **`new-dependency`** and **`security`**: no rule applies (no new
  dependency; no authentication, permissions, external links or secrets).

## Open questions

None.
