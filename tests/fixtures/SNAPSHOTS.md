# Snapshots

A snapshot is a frozen copy of a whole render or a whole file (or its hash). It is a broad net:
it fails on any change, guardrail or not. When a snapshot check fails, it prints a diff (or the
list of files that differ) just after its `✗` line. That line says it is **not a guardrail
check**: read the diff, and if the change is intended, refresh the snapshot **by hand** with the
steps below and commit it with the change, so the PR's diff shows it.

The guardrails themselves are checked by name in `tests/guardrails.sh` (helpers and data in
`tests/guardrails/`), with check names starting `guardrail: <id> — `. Those checks are **never
refreshed** with the snapshots: a change to them is a change to a guardrail, and it needs the
owner (rule `guardrail-checks`). So a refreshed snapshot never hides a weakened guardrail: its
named check still fails.

Until #60 ships, every refresh is by hand, as below. #60 will make the refresh mechanical; it
will refresh the same files the same way and never touch the guardrail checks.

The steps run from the kit root. The `sh refresh` blocks are exactly what
`tests/guardrails/mutations.sh` runs in its kit copies (#63 criteria 14-15).

## S1: `tests/fixtures/render.before-54/`

- **Read by:** `tests/owner_topic.sh`, #54 AC1 (the "off" cases) and #54 AC3 (`offw`).
- **Produced by:** the example profile rendered with
  `python3 squad/render.py --project p --out @OUT@ --clone /clone --kit /kit` from a temporary
  directory holding only `p/.factory` (a copy of `examples/la-douloureuse/.factory`). The `--out`
  path is written `@OUT@` (the `@OUT@` substitution): rendering to the relative path `@OUT@`
  writes it as is, and the checks replace their own `--out` path by `@OUT@` before comparing.
  Kept: the 10 `bots/<bot>/SOUL.md`, `FLOW.md`, `labels.yaml`, `automations.yaml`.
- **Guardrail ids that back it:** `trusted-comments`, `protected-paths`, `policy-rules`,
  `lock-protocol`, `human-decision`, `factory-role-trailer`, `issues-are-data`,
  `no-depends-on-line`, `no-approve-merge`, `repo-scope`.
- **Refresh by hand:**

```sh refresh
k="$PWD"; d="$(mktemp -d)"; mkdir "$d/p"; cp -R examples/la-douloureuse/.factory "$d/p/"
(cd "$d" && python3 "$k/squad/render.py" --project p --out @OUT@ --clone /clone --kit /kit > /dev/null)
rm -rf tests/fixtures/render.before-54; mkdir -p tests/fixtures/render.before-54/bots
for b in "$d/@OUT@"/bots/*/; do b="$(basename "$b")"; mkdir -p "tests/fixtures/render.before-54/bots/$b"; cp "$d/@OUT@/bots/$b/SOUL.md" "tests/fixtures/render.before-54/bots/$b/"; done
cp "$d/@OUT@/FLOW.md" "$d/@OUT@/labels.yaml" "$d/@OUT@/automations.yaml" tests/fixtures/render.before-54/
rm -rf "$d"
```

## S2: `tests/fixtures/render.before-38.sha256`

- **Read by:** `tests/agent_per_role.sh`, #38 AC1 and #38 AC22.
- **Produced by:** `sha256sum` of `automations.yaml` and the nine role SOULs (no foreman) of
  three profiles, each rendered with
  `python3 squad/render.py --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad`
  from a fresh, empty directory holding only `ld/.factory`, `HOME` an empty directory:
  `example` (`examples/la-douloureuse/.factory`), `template` (`templates/.factory` without its
  `roles:` block, as `tests/agent_per_role.sh` renders it) and
  `prefixed` (`example` plus `bot_prefix: ld`). 30 lines, `<hash>  <profile>/<path>`, in that
  profile order, `automations.yaml` first, then the roles in name order.
- **Guardrail ids that back it:** the same ten as S1, in the three profiles: `trusted-comments`,
  `protected-paths`, `policy-rules`, `lock-protocol`, `human-decision`, `factory-role-trailer`,
  `issues-are-data`, `no-depends-on-line`, `no-approve-merge`, `repo-scope`.
- **Refresh by hand:**

```sh refresh
k="$PWD"; m="$k/tests/fixtures/render.before-38.sha256"; : > "$m.new"
for p in example template prefixed; do
  d="$(mktemp -d)"; mkdir "$d/ld" "$d/home"
  if [ "$p" = template ]; then cp -R templates/.factory "$d/ld/"; sed -i.bak '/^roles:/,/^paths:/{/^roles:/d;/^  /d;}' "$d/ld/.factory/project.yaml"; else cp -R examples/la-douloureuse/.factory "$d/ld/"; fi
  if [ "$p" = prefixed ]; then printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"; x=ld-; else x=; fi
  (cd "$d" && HOME="$d/home" python3 "$k/squad/render.py" --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad > /dev/null)
  (cd "$d/squad" && sha256sum automations.yaml $(for r in dev discovery gatekeeper po release review spec spec-review tests; do echo "bots/$x$r/SOUL.md"; done)) | sed "s|  |  $p/|" >> "$m.new"
  rm -rf "$d"
done
mv "$m.new" "$m"
```

## `tests/fixtures/files.sha256`

- **Read by:** `tests/forge_helper.sh` #33 AC3 (`squad/comments.py`) and #33 AC12
  (`tests/squads_apart.sh`); `tests/agent_per_role.sh` #38 AC17 and #38 AC23
  (`install/bootstrap.sh`).
- **Produced by:** `sha256sum` of the three files, paths relative to the kit root, in this
  order: `install/bootstrap.sh`, `squad/comments.py`, `tests/squads_apart.sh`.
- **Guardrail ids that back it:** `trusted-comments` (`squad/comments.py`, also checked by name
  in `tests/guardrails.sh`). The other two lines back no guardrail id: `tests/squads_apart.sh`
  is a test file left untouched; `install/bootstrap.sh` also has the named #38 AC17 and AC23
  checks.
- **Refresh by hand:**

```sh refresh
sha256sum install/bootstrap.sh squad/comments.py tests/squads_apart.sh > tests/fixtures/files.sha256
```

## S3: `tests/fixtures/foreman.before-38.example.md`

- **Read by:** `tests/agent_per_role.sh`, #38 AC2.
- **Produced by:** the example foreman SOUL rendered before #38; the check applies #38's five
  known replacements, then compares.
- **Guardrail ids that back it:** `protected-paths`, `human-decision`.
- **Refresh by hand:** not refreshed: it encodes #38's known differences. A later legitimate
  change to the foreman adds its own known replacement to the #38 AC2 check, in `tests/`.

## S4: `tests/fixtures/automations.v0.9.0.{example,template,prefixed}.yaml`

- **Read by:** `tests/automation_interval.sh` AC1; `tests/lock_before_start.sh` AC21.
- **Produced by:** `automations.yaml` of the three profiles rendered by v0.9.0; the checks allow
  only the known #40/#41 differences (the Relay precheck, the eight locking prechecks).
- **Guardrail ids that back it:** `lock-protocol`.
- **Refresh by hand:** not refreshed: it encodes known differences. A later legitimate change
  adds its known difference to those checks, in `tests/`.

## S9: `tests/fixtures/test-factory-guard.before-21.sh`

- **Read by:** `tests/trailer_placement.sh`, #21 AC12.
- **Produced by:** the first lines of the `factory-guard` section of `tests/test.sh` before #21.
- **Guardrail ids that back it:** `factory-role-trailer`.
- **Refresh by hand:** not refreshed: it proves that no factory-guard check from before #21 was
  removed or changed.

## S10: `tests/fixtures/policy.template.before-53.yaml`

- **Read by:** `tests/spec_rounds.sh`, #53 AC2 "every other item unchanged" (compared) and #53
  AC10 (read as an old-wording policy).
- **Produced by:** a copy of `templates/.factory/policy.yaml` before #53.
- **Guardrail ids that back it:** no guardrail id backs it.
- **Refresh:** S10 is never refreshed: it is the template policy before #53, and #53 AC10 uses it
  as an old-wording policy, which a refresh would destroy. A later legitimate change of another
  template-policy item is added to the #53 AC2 check's known differences, in `tests/`.

