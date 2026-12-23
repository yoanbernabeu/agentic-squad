# Snapshots

A snapshot is a frozen copy of a whole render or a whole file (or its hash). It is a broad net:
it fails on any change, guardrail or not. When a snapshot check fails, it prints a diff (or the
list of files that differ) just after its `✗` line. That line says it is **not a guardrail
check**: read the diff, and if the change is intended, refresh the snapshot **by hand** with the
steps below and commit it with the change, so the PR's diff shows it.

The guardrails themselves are checked by name in `internal/guardrails` (Go), with check names
starting `guardrail: <id> — `. Those checks are **never
refreshed** with the snapshots: a change to them is a change to a guardrail, and it needs the
owner (rule `guardrail-checks`). So a refreshed snapshot never hides a weakened guardrail: its
named check still fails.

Until #60 ships, every refresh is by hand, as below. #60 will make the refresh mechanical; it
will refresh the same files the same way and never touch the guardrail checks.

The steps run from the kit root. The `sh refresh` blocks are exactly what
`internal/guardrails` (`TestGuardrailMutations`) runs in its kit copies (#63 criteria 14-15).

## `tests/fixtures/files.sha256`

- **Read by:** `tests/forge_helper.sh` #33 AC3 (`squad/comments.py`) and #33 AC12
  (`tests/squads_apart.sh`); `tests/agent_per_role.sh` #38 AC17 and #38 AC23
  (`install/bootstrap.sh`); `internal/guardrails` `TestFilesSha256PinsTheThreeFiles` (#63 AC11).
- **Produced by:** `sha256sum` of the three files, paths relative to the kit root, in this
  order: `install/bootstrap.sh`, `squad/comments.py`, `tests/squads_apart.sh`.
- **Guardrail ids that back it:** `trusted-comments` (`squad/comments.py`, also checked by name
  in `internal/guardrails`). The other two lines back no guardrail id: `tests/squads_apart.sh`
  is a test file left untouched; `install/bootstrap.sh` also has the named #38 AC17 and AC23
  checks.
- **Refresh by hand:**

```sh refresh
sha256sum install/bootstrap.sh squad/comments.py tests/squads_apart.sh > tests/fixtures/files.sha256
```

## S9: `tests/fixtures/test-factory-guard.before-21.sh`

- **Read by:** `tests/trailer_placement.sh`, #21 AC12.
- **Produced by:** the first lines of the `factory-guard` section of `tests/test.sh` before #21.
- **Guardrail ids that back it:** `factory-role-trailer`.
- **Refresh by hand:** not refreshed: it proves that no factory-guard check from before #21 was
  removed or changed.

## S10: `tests/fixtures/policy.template.before-53.yaml`

- **Read by:** `internal/render` `TestAnOldWordingPolicyStillRenders` (#53 AC10, read as an
  old-wording policy). The template policy itself is pinned whole in
  `internal/guard/testdata/pinned.sha256`, which replaced #53 AC2's comparison (#59 step 3).
- **Produced by:** a copy of `templates/.factory/policy.yaml` before #53.
- **Guardrail ids that back it:** no guardrail id backs it.
- **Refresh:** S10 is never refreshed: it is the template policy before #53, and #53 AC10 uses it
  as an old-wording policy, which a refresh would destroy.

