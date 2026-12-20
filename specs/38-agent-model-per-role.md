# Spec #38: agent and model per role

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/38. Human decision: **Go**, given by
Yoan in Orca and [relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/38#issuecomment-7885010620).
The answers bind this spec:

- **Q1, install: check only.** The install checks that every agent the profile names is
  installed and signed in on the server, and names each one that is missing or signed out. It
  installs nothing beyond what it installs today (Claude Code, `install/bootstrap.sh` step 6).
- **Q2, an agent changed after install: warn only.** The kit never re-creates a bot (that would
  lose its conversation history). It names the bot, its current agent and the profile's agent.
- **Q3, the server's default model: it stays the profile's top-level `model`.** Answered by Yoan
  on 2026-12-20, [relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/38#issuecomment-7885161545):
  `SQUAD_MODEL` (`install/bootstrap.sh` L27, L137, merged into the orca user's
  `~/.claude/settings.json`) stays the top-level `model`; the overrides apply only per automation
  (`--model` of each automation) and per worker (`--model` of each worker). It is the model of what
  no automation or worker sets (a bot's chat when the owner writes to it). Criterion 23 states it.

How the code works today (checked on `main` at `6012201`, tag `v0.11.0`):

- `templates/.factory/project.yaml` L29-30: one `agent` (`claude`) and one `model`
  (`claude-opus-5-5`, "one model for the whole squad"). `examples/la-douloureuse/.factory/project.yaml`
  L13-14: the same values.
- `squad/render.py`: L35 `REQUIRED` lists `agent` and `model`; `load_project()` (L137-155) checks the
  profile before anything is written, and `--print-home` and `--claim` go through it too;
  `variables()` (L212-262) gives `agent` and `model` once, for every file (L239-240). `main()`
  fills `COMMON.md` **once** (L306) and appends the same text to every role SOUL (L307-313); the
  list of roles is the folders of `squad/bots/` (L307), so it is not hard-coded. The stdout line
  (L346) prints `model <model>`.
- The setting is read in these places, and nowhere else in `squad/`, `install/`, `templates/`:
  - `squad/automations.yaml` L8: `defaults.model: "{{model}}"`, the model of all ten automations.
    No entry has its own `model` key. The ten `trigger:` lines are now placeholders (#40, L14-86).
  - `squad/bots/foreman/SOUL.md` L20 (step 3): `orca-ide bot create --offer --name <name> --agent {{agent}}`,
    the agent of every bot. L22 (step 5): `--model <model>`, read from `automations.yaml`.
  - `squad/bots/COMMON.md` L10: "when you start a worker, always pass `--agent {{agent}} --model {{model}}`",
    appended to the nine role SOULs (not the foreman's).
  - `squad/bots/dev/SOUL.md` L10, `squad/bots/spec/SOUL.md` L11, `squad/bots/tests/SOUL.md` L10:
    `--agent {{agent}} --model {{model}} --worktree new-child ...` in the worker step.
  - `install/bootstrap.sh` L12, L27, L134-137: `SQUAD_MODEL` (default `claude-opus-5-5`) merged as
    `.model` into the orca user's `~/.claude/settings.json`. `.claude/skills/install-squad/SKILL.md`
    L81 passes `SQUAD_MODEL=<model>` (the profile's `model`) to the bootstrap.
- `install/bootstrap.sh` L129-133 installs `claude` when `command -v claude` fails; no other agent is
  installed or checked. Signing in is manual: skill step 5 and `docs/manual-setup.md` 5.1-5.2
  (`orca-ide account add --agent claude`, then `account select`; without it bots fail with
  "Claude isn't signed in").
- `squad/apply.sh` never calls `orca-ide` for an unprefixed squad (`tests/squads_apart.sh` AC20
  checks it), so the agent checks below go in a new script, not in `apply.sh`.
- `docs/configuration.md` L28: "`agent`, `model`: the agent CLI and the model every bot and worker runs".
- Tests: `tests/owner_language.sh` L65-88 check the stdout line `... model claude-opus-5-5, foreman: foreman).`;
  `tests/automation_interval.sh` compares `automations.yaml` with the v0.9.0 fixtures of #40.

What Orca offers on the server (Orca `1.4.308`, the version `install/bootstrap.sh` pins; on Linux
the CLI is `orca-ide`, same commands as `orca`):

- `orca-ide agent installed --json`: `{"ok": true, "result": {"agents": [{"id": "claude", ...}, ...]}}`,
  the agent CLIs Orca detects on the host; `id` is what `--agent` takes.
- `orca-ide account list --json`: `result.<provider>` for each provider Orca manages accounts for
  (today `claude`, `codex`, `opencode`, `devin`, `antigravity`), each with `accounts` (a list) and
  `activeAccountId` (a string, or null); `codex` also has `systemDefault.hasAuth` (a boolean). The
  same `result` holds other keys (e.g. `rateLimits`) that are not providers. For `claude` there is
  no `systemDefault`: Orca does not report whether the provider's own sign-in (`system`) is valid.
  `account list` runs only on the host itself (it refuses `--environment`).
- `orca-ide bot list --json`: `result.bots[]`, each with `name` and `agent` (the agent the bot was
  created with).

So "signed in" can be checked for the providers Orca manages accounts for, and only for them
(criterion 14 says how; criterion 16 what happens for any other agent).

## User story

As a squad owner, I want to choose the agent and the model of each role, and of the workers each
role starts, in `.factory/project.yaml`, with today's `agent` and `model` as the default for
everything I leave out, so that I can give the review to another model and the mechanical roles
to a cheaper one, while a squad that sets nothing keeps running exactly as it does today.

## Acceptance criteria

All criteria are checked by `bash tests/test.sh`, with no network: fake `orca-ide` (and `gh` where
needed) first on `PATH`, logging their calls, as `tests/squads_apart.sh` does. Expected: a new
`tests/agent_per_role.sh`, sourced by `tests/test.sh` before `tests/no_past_state.sh`; every check
name starts with `#38 ACn`.

Terms:

- **The example** is `examples/la-douloureuse/.factory`, **the template** is `templates/.factory`,
  **the prefixed example** is the example with `bot_prefix: ld` appended.
- **Render** means, from a fresh, empty working directory that holds only the profile's clone `ld/`:
  `python3 <kit>/squad/render.py --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad`
  (the arguments of #40 criterion 1). "Render fails" means: `render.py` exits non-zero, prints
  the message given on stderr, and `squad/` does not exist afterwards.
- **The roles** are the folder names of `squad/bots/` in the kit, except `foreman`, sorted: today
  `dev, discovery, gatekeeper, po, release, review, spec, spec-review, tests`. `render.py` reads
  them from the folders (as it does at L307); it never lists them in its code. A role added to
  `squad/bots/` later is accepted with no other change.
- **The defaults** are the profile's top-level `agent` and `model`.
- For a role `r`: its **bot agent** is `roles.r.agent`, else the default agent; its **bot model**
  (the model of its automations) is `roles.r.model`, else the default model; its **worker agent**
  is `roles.r.workers.agent`, else its bot agent; its **worker model** is `roles.r.workers.model`,
  else its bot model. The foreman's bot agent is always the default agent.
- **The base commit** is the commit the tests branch of this topic starts from: the `main` before
  this change (today `v0.11.0`, `6012201`, given only as today's example). PRs #49, #41 and #45 touch
  the same files (`squad/render.py`, the foreman's SOUL, `automations.yaml`, the profile
  template), so whichever lands first changes what "before" means; the fixtures are never pinned
  to a tag.
- **The base manifest** is a new file `tests/fixtures/render.before-38.sha256`, produced once by
  the `squad/render.py` of the base commit with the Render arguments, for the example, the template
  and the prefixed example, and committed as produced. Each line is
  `<sha256>  <profile>/<path>` (`sha256sum` format), `<profile>` being `example`, `template` or
  `prefixed`, `<path>` being `automations.yaml` or `bots/<bot>/SOUL.md` for each of the nine role
  bots (the foreman is left out: criterion 2). The test never rewrites it.
- **The foreman fixture** is a new file `tests/fixtures/foreman.before-38.example.md`: the
  `bots/foreman/SOUL.md` the `squad/render.py` of the base commit renders for the example with the
  Render arguments, committed as produced.
- **The base stdout line** is the line `render.py` of the base commit prints on stdout for each of
  the three profiles with the Render arguments, written into the test as produced.

### No override: nothing changes

1. **Byte-for-byte as the base commit.** For each of the three profiles and each of these forms of the key:
   absent, `roles:` (null), `roles: {}`, `roles: {review: {}}`,
   `roles: {review: {workers: {}}}`, and `roles: {review: {agent: claude, model: claude-opus-5-5}}`
   (values equal to the defaults), the profile is rendered; then `automations.yaml` and the nine
   role SOULs match the base manifest for that profile (`sha256sum -c --strict`, every line
   OK), `bots/` holds exactly the bot folders the base commit renders (ten today), `render.py`
   exits 0, and its stdout is exactly the base stdout line, today for the example
   `Rendered 10 bots for yoanbernabeu/la-douloureuse into squad (bots write in French, model claude-opus-5-5, foreman: foreman).`
   (18 renders.) `project.yaml`, `forge.py`, `comments.py` and `deps.py` are verbatim copies and
   are not compared; `labels.yaml`, `policy.yaml`, `FLOW.md` and `forge.json` use neither
   placeholder and this topic does not change their templates.
2. **The foreman's SOUL: five known changes, the same for every profile.** Given the example
   rendered with the key absent, then its `bots/foreman/SOUL.md` equals the foreman fixture after
   exactly these five replacements, each of a text that occurs once in the fixture (with the
   example's values: `squad_home` = `squad`, `kit` = `/home/orca/agentic-squad`, `owner` = `Yoan`).
   The five before-texts are those of the base commit's `squad/bots/foreman/SOUL.md` (each occurs
   exactly once there on `6012201`); if one of them no longer occurs exactly once in the base
   commit's foreman SOUL, the spec comes back to rewrite this criterion before tests are written:
   1. step 2: `` `automations.yaml` and `bots/`. `` becomes
      `` `automations.yaml` and `bots/`. Then check the agents: `SQUAD_HOME=squad /home/orca/agentic-squad/squad/agents.sh check`. If it fails, stop and tell Yoan which agent is missing or signed out, as its output says: the kit installs only Claude. ``
   2. step 3: `` --agent claude --purpose "<first sentence of its SOUL.md>"`. `` becomes
      `` --agent <agent> --purpose "<first sentence of its SOUL.md>"`, where `<agent>` is `claude` for every bot. ``
   3. step 5: `` --prompt "<prompt>"`. Only `` becomes
      `` --prompt "<prompt>"`, where `<model>` is the entry's own `model` when it has one, else `defaults.model`. Only ``
   4. "sync": `` without removing anything, unless Yoan asks. `` becomes
      `` without removing anything, unless Yoan asks. Then run `SQUAD_HOME=squad /home/orca/agentic-squad/squad/agents.sh drift` and copy every line it prints into your report: a bot whose agent changed in the profile keeps its old agent, and you never remove or re-create a bot for it. ``
   and "update" step 3: `then **sync** (steps 1, 4 and 5 above)` becomes
   ``then **sync** (steps 1, 4 and 5 above, then `agents.sh drift`)`` (the fifth replacement).
   Step 3's sentence comes from a new placeholder `{{bot_agents}}` (criterion 7). The template and
   the prefixed example give the same text with their own values.

### One role overridden: only that role changes

"The reference" below is the same profile rendered by the same (new) kit with the key absent.
"Only X differs" means: every file under `squad/` other than X is byte-identical to the
reference's, and no file is added or missing.

3. **A role's agent and model.** Given the example with
   `roles: {review: {agent: codex, model: gpt-5.5}}`, when it is rendered, then only
   `bots/review/SOUL.md`, `automations.yaml` and `bots/foreman/SOUL.md` differ, and:
   - `bots/review/SOUL.md`: the COMMON line reads
     ``- Agent and model: when you start a worker, always pass `--agent codex --model gpt-5.5`.``;
     no other line differs from the reference's;
   - `automations.yaml`: the "Code review" entry has one more key, last, `model: gpt-5.5`; no other
     line differs (`defaults.model` stays `claude-opus-5-5`, the nine other entries have no
     `model` key);
   - `bots/foreman/SOUL.md`: step 3 ends with
     ``, where `<agent>` is `codex` for `review`, and `claude` for every other bot.``; no other line
     differs.
4. **A role's workers only.** Given the example with
   `roles: {dev: {workers: {agent: codex, model: gpt-5.5}}}`, when it is rendered, then only
   `bots/dev/SOUL.md` differs: its worker step reads `` (`--agent codex --model gpt-5.5 --worktree new-child --repo /home/orca/projects/la-douloureuse`, ``
   and its COMMON line passes `--agent codex --model gpt-5.5`. `automations.yaml` (no `model` on
   "Implement") and the foreman's SOUL (step 3: `claude` for every bot) equal the reference's.
5. **Partial overrides fall back to the defaults.** With the example (defaults `claude` /
   `claude-opus-5-5`), rendered, for each profile below the dev SOUL's worker flags, the
   "Implement" entry's `model` key and the foreman's step 3 sentence are exactly:

   | `roles:` | worker flags in dev's SOUL (both places) | "Implement" `model` | foreman step 3 |
   |---|---|---|---|
   | `{dev: {model: m2}}` | `--agent claude --model m2` | `m2` | `claude` for every bot |
   | `{dev: {agent: a2}}` | `--agent a2 --model claude-opus-5-5` | none | `a2` for `dev`, and `claude` for every other bot |
   | `{dev: {model: m2, workers: {agent: a3}}}` | `--agent a3 --model m2` | `m2` | `claude` for every bot |
   | `{dev: {agent: a2, workers: {model: m3}}}` | `--agent a2 --model m3` | none | `a2` for `dev`, and `claude` for every other bot |

   And in each case every file other than `bots/dev/SOUL.md`, `automations.yaml` and
   `bots/foreman/SOUL.md` equals the reference's.
6. **A role with several automations.** Given the example with
   `roles: {gatekeeper: {model: claude-haiku-5-5}}`, when it is rendered, then both gatekeeper
   entries ("Checkpoints" and "Relay human decisions") end with `model: claude-haiku-5-5`, and no
   other entry has a `model` key.
7. **The `{{bot_agents}}` sentence.** It is `` `<default agent>` for every bot `` when every
   role's bot agent equals the default agent; otherwise
   `` `<a>` for `<bot>`, `<a>` for `<bot>`, and `<default agent>` for every other bot ``, one item
   per role whose bot agent differs from the default, in the order of the roles, with the bot's
   name (prefixed when `bot_prefix` is set), the items joined by `, `. Given the prefixed example
   with `roles: {review: {agent: codex}, spec-review: {agent: codex}}`, the foreman's
   (`bots/ld-foreman/SOUL.md`) step 3 ends with
   ``, where `<agent>` is `codex` for `ld-review`, `codex` for `ld-spec-review`, and `claude` for every other bot.``
   An automation's `model` key is added when, and only when, its role's bot model differs from the
   default model (criterion 1's last form adds none).

### Validation

8. **Errors.** Given the example with each `roles` value below, render fails with exactly
   `render: <path>: <message>`, `<path>` being the profile's path and `<value>` Python's `repr`
   of the value read. The keys of `roles` are checked one by one in sorted order, each fully, and
   the first error is reported. Keys are ordered with `sorted(..., key=str)` at both levels (the
   keys of `roles`, then the keys within a role and within its `workers`), so for
   `{dev: {modle: m, agnet: a}}` the first reported is `agnet`. A key that is not a `str` (PyYAML
   reads `on:`, `yes:`, `true:` as `True` and `1:` as `1`) is an unknown role or key, reported
   with its `repr`.

   | `roles` value | message |
   |---|---|
   | `3`, `"dev"`, `[dev]` | `roles must be a mapping of role names, got 3` (resp. `'dev'`, `['dev']`) |
   | `{reviewer: {model: m}}` | `roles has an unknown role 'reviewer' (roles: dev, discovery, gatekeeper, po, release, review, spec, spec-review, tests)` |
   | `{yes: {model: m}}` | `roles has an unknown role True (roles: dev, discovery, gatekeeper, po, release, review, spec, spec-review, tests)` |
   | `{1: {model: m}}` | `roles has an unknown role 1 (roles: dev, discovery, gatekeeper, po, release, review, spec, spec-review, tests)` |
   | `{foreman: {model: m}}` | `roles.foreman cannot be set: the foreman is created by hand in Orca and starts no workers` |
   | `{dev: null}`, `{dev: m}`, `{dev: [m]}` | `roles.dev must be a mapping with agent, model or workers, got None` (resp. `'m'`, `['m']`) |
   | `{dev: {modle: m}}` | `roles.dev has an unknown key 'modle' (only agent, model and workers)` |
   | `{dev: {modle: m, agnet: a}}` | `roles.dev has an unknown key 'agnet' (only agent, model and workers)` |
   | `{dev: {on: m}}` | `roles.dev has an unknown key True (only agent, model and workers)` |
   | `{dev: {1: m}}` | `roles.dev has an unknown key 1 (only agent, model and workers)` |
   | `{dev: {workers: null}}`, `{dev: {workers: m}}` | `roles.dev.workers must be a mapping with agent or model, got None` (resp. `'m'`) |
   | `{dev: {workers: {model: m, agnet: a}}}` | `roles.dev.workers has an unknown key 'agnet' (only agent and model)` |
   | `{dev: {workers: {true: m}}}` | `roles.dev.workers has an unknown key True (only agent and model)` |
   | `{dev: {workers: {1: m}}}` | `roles.dev.workers has an unknown key 1 (only agent and model)` |
   | `{dev: {model: ""}}`, `{dev: {model: "  "}}`, `{dev: {model: null}}`, `{dev: {model: 5}}`, `{dev: {model: true}}`, `{dev: {model: [m]}}`, `{dev: {model: "a b"}}`, `{dev: {model: "m'x"}}`, ``{dev: {model: "m`x"}}``, `{dev: {model: "m;x"}}`, `{dev: {model: "m|x"}}`, `{dev: {model: "m&x"}}` | `roles.dev.model must be a name of letters, digits and . _ : / @ + - that starts with a letter or digit, got ''` (resp. `'  '`, `None`, `5`, `True`, `['m']`, `'a b'`, `"m'x"`, `` 'm`x' ``, `'m;x'`, `'m\|x'`, `'m&x'`) |
   | `{dev: {agent: ""}}` | `roles.dev.agent must be a name of letters, digits and . _ : / @ + - that starts with a letter or digit, got ''` |
   | `{dev: {workers: {agent: ""}}}` | `roles.dev.workers.agent must be a name of letters, digits and . _ : / @ + - that starts with a letter or digit, got ''` |

   A name is valid when it is a `str` matching the regex `[A-Za-z0-9][A-Za-z0-9._:/@+-]*` in full
   (`re.fullmatch`). Given the example with `roles: {dev: {model: provider/model}}`, render
   succeeds and dev's worker flags read `--agent claude --model provider/model`; `claude-opus-5-5`
   and `gpt-5.5` are valid too. Only the top-level
   `roles` may be null (it then means absent); inside it, a key present with an empty value is an
   error. The top-level `agent` and `model` are checked as today (no new rule).
9. **Same check everywhere.** Given an invalid `roles` from criterion 8, `render.py --print-home`,
   `render.py --claim <dir>` and `render.py --print-agents` fail with the same message (the check
   is in `load_project()`), and `squad/update.sh check` with `KIT_FROM` a kit holding this change
   prints `BLOCKED` for that squad and exits 3, as for any profile the new kit cannot render.
10. **`render.py --print-agents`.** `render.py --project <clone> --print-agents` checks the
    profile, writes nothing, and prints one line per bot, then one line per role, tab-separated:
    `bot	<bot name>	<bot agent>` for the ten bots in the order `render.py` renders them
    (sorted folder names: `dev, discovery, foreman, gatekeeper, po, release, review, spec, spec-review, tests`),
    then `worker	<bot name>	<worker agent>` for the nine roles in the same order. Given the
    prefixed example with `roles: {review: {agent: codex}, dev: {workers: {agent: a3}}}`, the
    output is exactly 19 lines, among them `bot	ld-review	codex`, `bot	ld-foreman	claude`,
    `worker	ld-review	codex`, `worker	ld-dev	a3` and `worker	ld-spec	claude`.

### The install checks the agents

`squad/agents.sh` is a new script (run on the server as orca): `agents.sh check` or
`agents.sh drift`. Its squad is `SQUAD_HOME` when set, else `$HOME/.squad`; its profile is the
clone named in `<home>/clone`, read with `python3 <kit>/squad/render.py --project <clone> --print-agents`
(the kit is the script's own, as in `render.sh`). Any other argument: usage on stderr, exit 2. No
`<home>/clone`, or `--print-agents` failing: its message on stderr, exit 1. It never calls `gh`.

11. **`check`: every agent present.** "The agents" are the distinct third fields of
    `--print-agents`, sorted. Given a fake `orca-ide` whose `agent installed --json` lists
    `claude` and `codex`, and whose `account list --json` gives `claude` and `codex` an
    `activeAccountId` string, and the example with `roles: {review: {agent: codex}}`, when
    `agents.sh check` runs, then it prints exactly
    `✅ agent claude: installed and signed in` and `✅ agent codex: installed and signed in`, in
    that order, exits 0, and the fake logged exactly two calls: `agent installed --json` and
    `account list --json`.
12. **`check`: a missing agent.** Same, but `agent installed --json` lists only `claude`: it
    prints `✅ agent claude: installed and signed in` and
    `❌ agent codex: not installed on this server (orca-ide agent installed does not list it)`, and
    on stderr `agents.sh: missing or signed out: codex`; it exits 1. With both `claude` and `codex`
    absent from the list: two `❌` lines and `agents.sh: missing or signed out: claude, codex`.
13. **`check`: a signed-out agent.** Same as criterion 11, but `codex` has `activeAccountId: null`
    and `systemDefault.hasAuth: false`: it prints
    `❌ agent codex: installed but not signed in (orca-ide account add --agent codex, then orca-ide account select --agent codex)`,
    stderr `agents.sh: missing or signed out: codex`, exit 1. A `claude` entry with
    `activeAccountId: null` gives the same line for `claude`. An agent both missing and signed out
    gets only the "not installed" line.
14. **What "signed in" means.** For an agent `a`, Orca manages its accounts when `result.a` of
    `account list --json` is an object holding an `accounts` list. Then `a` is signed in when
    `result.a.activeAccountId` is a non-empty string, or `result.a.systemDefault.hasAuth` is
    `true`. Given `codex` with `activeAccountId: null` and `systemDefault.hasAuth: true`, `check`
    prints `✅ agent codex: installed and signed in`. For `claude`, Orca reports no
    `systemDefault`, so a squad that relies on the `system` sign-in fails the check; the kit's
    install always selects a managed account (skill step 5, `docs/manual-setup.md` 5.2).
15. **Orca cannot be read.** `<command>` is `orca-ide agent installed` or
    `orca-ide account list`. Given a fake `orca-ide` that exits 1 on `agent installed` (or on
    `account list`): `check` prints on stderr
    `agents.sh: cannot read the agents or accounts from Orca (<command>: <first 300 characters of its error, newlines as spaces>). Nothing was checked.`,
    prints no `✅`/`❌`/`⚠️` line, and exits 4. The same happens, with exactly these messages, when
    a command exits 0 but its output has an unexpected shape:
    - `agent installed --json` output that is not JSON (e.g. `not json`), or JSON without
      `result.agents`: `agents.sh: cannot read the agents or accounts from Orca (orca-ide agent installed: unexpected JSON). Nothing was checked.`
    - `account list --json` output that is not JSON (e.g. `not json`), or JSON whose `result` is
      missing or not an object (e.g. `{"ok": true}`, or `{"result": []}`):
      `agents.sh: cannot read the agents or accounts from Orca (orca-ide account list: unexpected JSON). Nothing was checked.`

    One test per case, each with a fake `orca-ide` whose other command answers as in criterion 11:
    `agent installed` exits 1; `account list` exits 1; `agent installed` prints `not json`;
    `agent installed` prints `{"result": {}}`; `account list` prints `not json`; `account list`
    prints `{"ok": true}`. Each asserts the exact stderr line, no `✅`/`❌`/`⚠️` on stdout, and
    exit 4.
16. **An agent whose sign-in Orca cannot report.** Given `--print-agents` naming `gemini`, listed
    by `agent installed`, and an `account list --json` whose `result` is an object (criterion 15)
    with no `gemini` entry: `check` prints
    `⚠️  agent gemini: installed; Orca cannot tell whether it is signed in: check it by hand`, and
    this line alone does not make it fail (exit 0 when every other agent passes).
17. **The install runs the check.** `.claude/skills/install-squad/SKILL.md` step 6, after the
    render, runs `ssh ... "sudo -iu orca env SQUAD_HOME=<home> /home/orca/agentic-squad/squad/agents.sh check"`
    and goes to step 7 only on exit 0; on exit 1 it tells the user each agent named on a `❌` line
    and says the kit installs only Claude, so any other agent is theirs to install and sign in.
    `docs/manual-setup.md` gets the same step as 6.4. The foreman's "build the squad" step 2 runs it
    (criterion 2). `install/bootstrap.sh` is unchanged: it still installs only `claude`.

### `update`: warn, never re-create

18. **`drift`: a bot whose agent changed.** Given the prefixed example with
    `roles: {review: {agent: codex}}`, and a fake `orca-ide` whose `bot list --json` returns
    `ld-review` with `agent: claude`, `ld-dev` with `agent: claude`, `review` (another squad's) with
    `agent: claude`, and no `ld-spec`, when `agents.sh drift` runs, then it prints exactly one line,
    `⚠️  bot ld-review runs claude, the profile says codex: it keeps claude. The kit never re-creates a bot (its conversation history would be lost); to switch, remove it in Orca, then sync.`,
    exits 0, and the fake logged exactly one call, `bot list --json` (no `bot create`, `bot rm`,
    `automations` or any other call). `drift` compares only the nine role bots (the `bot` lines of
    `--print-agents` except the foreman's): the foreman, created by hand with Claude
    (`docs/manual-setup.md` 7.1) and never created by a sync, is ignored even though
    `--print-agents` lists it (criterion 10). Bots absent from Orca and bots not in
    `--print-agents` are ignored. Only bot agents are compared (workers start with the new agent on
    their own).
19. **`drift`: nothing changed.** Given the same fake with `ld-review` at `agent: codex`, `drift`
    prints exactly `✅ every bot runs the agent the profile gives it` and exits 0. Given the fake
    failing on `bot list`, it prints on stderr
    `agents.sh: cannot read the bots from Orca (orca-ide bot list: <error>). Nothing was checked.`
    and exits 4. The same happens when
    `bot list --json` exits 0 but its output is not JSON, or has no `result.bots` list: `drift`
    prints on stderr exactly
    `agents.sh: cannot read the bots from Orca (orca-ide bot list: unexpected JSON). Nothing was checked.`,
    nothing on stdout (no `✅`/`❌`/`⚠️` line), and exits 4. One test per shape of `bot list`
    output: `not json`, `{"ok": true}`, `{"result": {"bots": {}}}`; each asserts that exact stderr
    line, an empty stdout and exit 4.

    The foreman is ignored (criterion 18): given the prefixed example with top-level
    `agent: codex` and no `roles`, and a fake whose `bot list --json` returns `ld-foreman` with
    `agent: claude` and each of the nine role bots (`ld-dev`, `ld-discovery`, `ld-gatekeeper`,
    `ld-po`, `ld-release`, `ld-review`, `ld-spec`, `ld-spec-review`, `ld-tests`) with
    `agent: codex`, `drift` prints exactly `✅ every bot runs the agent the profile gives it` and
    exits 0.
20. **"update" warns through "sync".** An existing bot's agent changes only when the owner edits
    the profile and the squad syncs; the foreman's "update" ends with a sync. The rendered
    foreman's "sync" runs `agents.sh drift` and copies its lines into the report, and "update"
    step 3 names it (criterion 2, replacements 4 and 5). `docs/bots/foreman.md` ("Sync") says the
    sync warns about a bot whose agent changed and never re-creates it.

### Docs, template and the server default

21. **`docs/configuration.md`.** The `agent`, `model` row says they are the default for every
    role and its workers, and that the role overrides go under `roles`. A new `roles` row says:
    optional; the roles (the squad's bots except the foreman); `agent` and `model` per role (its
    bot and its automations), `workers.agent` and `workers.model` (the workers it starts); what is
    left out falls back as defined above; a changed agent of an existing bot is only warned about
    at the next sync (criterion 18); the install checks every agent (criterion 17); and a role
    whose agent changes needs a model that agent runs (render does not check that pairing). A
    section `## Agent and model per role` holds exactly two fenced `yaml` blocks, each a complete
    `roles:` mapping: one sets a `model` for `review`, the other a `model` for `gatekeeper`. The
    test appends each block to the example and renders: it succeeds, and the
    role's automations carry the block's model, which differs from the template's `model`
    (`claude-opus-5-5`). The text says neither example is the default.
22. **The template.** `templates/.factory/project.yaml`, in "The agents", says `agent` and `model`
    are the default for every role and documents `roles` as a commented block (every line starts
    with `#`), with its keys. The template still renders as in criterion 1.
23. **The server default model stays the top-level `model`** (decided, Q3).
    `install/bootstrap.sh` is byte-identical to the base commit's (its sha256, computed on the
    base commit and written into the test as produced, is frozen in the test), and the
    skill's bootstrap command still passes `SQUAD_MODEL=<model>`, with no other `SQUAD_MODEL`
    value and no per-role model in it.

## Out of scope

- Choosing a model automatically (by cost or anything else), and a model per individual run.
- Installing any agent other than Claude, or signing in for the owner. The install only checks.
- Re-creating, removing or editing a bot when its agent changes; `update`/sync only warn.
- A model or agent for the foreman (`roles.foreman` is refused).
- Checking that a model exists for its agent (`orca-ide agent models`), at render or at install.
- Running the agent check at every sync (only "build the squad" and the install run `check`).
- Any change to `.github/`, to `.factory/` at the repo root, or to `/home/orca/.squad/`.
- Any per-automation or per-run override other than the role's `model` above.

## Technical impact

- `squad/render.py`:
  - `load_project()` checks `roles` (criterion 8), reading the roles from the folders of its own
    `squad/bots/` (`pathlib.Path(__file__).parent / "bots"`), as `main()` already does.
  - A helper gives, for a role, its bot agent, bot model, worker agent and worker model.
  - `main()` fills `COMMON.md` and each role SOUL with that role's worker agent and model as
    `{{agent}}` and `{{model}}` (so the text of `COMMON.md`, `dev`, `spec` and `tests` SOULs does
    not change); the foreman SOUL, `automations.yaml`, `FLOW.md`, labels and policy are filled
    with the defaults, as today.
  - After filling `automations.yaml`, each entry whose role's bot model differs from the default
    gets a last key `model`.
  - New variable `bot_agents` (criterion 7); new mode `--print-agents` (criterion 10). The stdout
    line is unchanged.
- `squad/agents.sh` (new): `check` and `drift` (criteria 11-19). Plain bash plus `python3` for the
  JSON, as `apply.sh` does; no new dependency.
- `squad/bots/foreman/SOUL.md`: the five replacements of criterion 2.
- `templates/.factory/project.yaml`, `docs/configuration.md`, `docs/manual-setup.md` (6.4),
  `docs/bots/foreman.md`, `.claude/skills/install-squad/SKILL.md` (step 6).
- `tests/agent_per_role.sh` (new), `tests/test.sh` (sources it),
  `tests/fixtures/render.before-38.sha256` and `tests/fixtures/foreman.before-38.example.md`
  (new, produced from the base commit).
- Unchanged: `squad/automations.yaml`, `squad/bots/COMMON.md`, every role SOUL, `squad/apply.sh`,
  `squad/update.sh`, `squad/render.sh`, `install/bootstrap.sh`.
- `project.yaml` format, optional:
  ```yaml
  agent: claude                 # the default for every role and its workers
  model: claude-opus-5-5
  roles:
    review:                     # its bot, its automation and its workers
      model: claude-fable-5-2
    gatekeeper:
      model: claude-haiku-5-5   # both gatekeeper automations
    dev:
      workers:                  # only the workers dev starts; the dev bot keeps the defaults
        agent: codex
        model: gpt-5.5
  ```
- Existing squads: nothing changes until they set `roles`, except the foreman's SOUL (criterion 2),
  after "update" + "sync". No stored user data changes. No new label.

## Risks

- **`self-change` (applies):** the PR changes `squad/` (render, a new script, the foreman's SOUL),
  `templates/`, and `.claude/skills/`, which every installed squad receives with the next kit
  update. A human reads the diff.
- **`open-questions` (does not apply):** Q1, Q2 and Q3 are answered (see Context).
- **`large-diff` (watch):** two fixtures (a sha256 manifest of 30 lines and a 50-line SOUL) plus
  tests; the gatekeeper checks the size at the checkpoint.
- **`security` (watch):** agent and model names end up in shell commands the bots run (`--agent`,
  `--model`) and in the foreman's `bot create`. Criterion 8 accepts only letters, digits and
  `. _ : / @ + -`, starting with a letter or digit: no space, quote, backtick, `$`, `\`, `;`, `|`,
  `&`, redirection, glob or leading `-`, so a `roles` value cannot add a word, an option or a
  command. The top-level `agent` and `model` keep today's check (non-empty), unchanged by this
  topic. The profile is a protected path.
- **A mismatched pair:** `roles.review.agent: codex` alone keeps the default model
  (`claude-opus-5-5`), which codex does not run; the render cannot tell (no network, no model
  catalog). The docs say so (criterion 21); the automation or the worker then fails at its start.
- **A later agent change is not checked:** "sync" does not run `agents.sh check` (decision: the
  install checks). A worker agent added later that is not installed fails when the bot starts its
  worker; a bot agent change is warned about by `drift`.
- **Fixtures that age:** the base manifest and foreman fixture prove "nothing changes"; a later
  topic that changes a role SOUL, `automations.yaml` or the foreman's SOUL on purpose must refresh
  them (as #40's v0.9.0 fixtures), never compare with git history (#37).
- **Merge conflicts with #45** (GitLab backend, spec in progress): it also touches
  `squad/render.py` (`load_project()`, `variables()`) and the profile template. Not a dependency;
  whichever lands second rebases.

## Open questions

None.
