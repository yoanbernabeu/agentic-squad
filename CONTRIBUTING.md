# Contributing

Thank you for wanting to help. agentic-squad is maintained by one person, so contributions
work a little differently from most projects: **everything starts with an issue, and pull
requests come from the maintainer only.**

## How to contribute

- **Found a bug?** [Open a bug report](https://github.com/yoanbernabeu/agentic-squad/issues/new?template=bug.yml).
  Say what you ran, what you expected, what happened, and your versions (Orca, Ubuntu, the kit's
  commit). Never paste a token, a pairing link or a login in an issue.
- **Have an idea?** [Open an idea](https://github.com/yoanbernabeu/agentic-squad/issues/new?template=idea.yml).
  Start from the problem you hit, not the solution: it helps find the right fix for everyone.
- **Found a security problem?** Do not open an issue. Follow [SECURITY.md](SECURITY.md).
- **A question about your own setup?** Read the [docs](https://agentic-squad.yoandev.co/docs/quick-start/)
  and the [troubleshooting page](docs/troubleshooting.md) first, then open a bug report if you are stuck.

## Pull requests

Pull requests from outside the project are closed automatically, with a link back here. It is
not about the quality of your work: the kit's instructions, guardrails and install steps have
to stay consistent with each other, and one maintainer can keep them so only by writing the
changes himself. A clear issue, with a reproduction or a proposal, is the most useful thing you
can send, and you will be credited in the fix.

## For the maintainer

```sh
uv run --no-project --with pyyaml bash tests/test.sh   # the kit's tests (needs yq)
python3 docs/img/diagrams.py                           # the docs' diagrams
cd site && pnpm install && pnpm dev                    # the website
cd site && uv run --no-project --with pillow --with fonttools --with brotli python3 scripts/og.py
                                                       # the share images
```

### The `squad` binary (Go port, #59)

The kit's tooling is being ported to Go, one step at a time. Step 1 is `squad forge <verb> ...`,
the same verbs, outputs and exit codes as `squad/forge.py` (which the bots still call). Go 1.24
or later, standard library only:

```sh
go build -o bin/squad ./cmd/squad     # the binary (not ./squad: that is the kit's folder)
go test ./...                         # its tests: the forge contract on both adapters, the rules
scripts/forge-parity.sh               # the bash suite with every forge.py call going to the binary
```

`squad forge` reads `forge.json` and keeps `claim.lock` and `taken.json` in its home: `SQUAD_HOME`,
or the folder of the binary. The adapters run `gh` and `glab`, so their sign-in stays the
credential.

The forge contract is one table per verb in `internal/forge/forgetest/testdata/contract/`: for
each case, the arguments and the recorded `gh` or `glab` answers, and what `squad/forge.py` did
with them (exit code, stdout, stderr, every call with its request body, `taken.json`). Both
adapters replay it (`internal/forge/github` and `internal/forge/gitlab`). The cases are written in
`internal/forge/forgetest/specs_*_test.go`; after a change to a spec or to `forge.py`, record
the tables again from `forge.py` (needs `python3`, about 5 minutes; `-verbs '<regexp>'` records
only some verbs):

```sh
go test ./internal/forge/forgetest -run TestRecordContract -record -timeout 30m
```

The forge helper's own behaviour (its verbs, usage and config errors, the claim lock, the queue,
trust, both forges) is tested in Go only: the contract tables, the rules tests of
`internal/cli` and `cmd/squad` (gh's stdin and streamed output). The bash suite keeps what runs
around it: the render, the instructions, the rendered prechecks, the docs, and one
smoke check per forge that `SQUAD_FORGE_PYTHON=1` still runs `forge.py`'s own code
(`tests/squad_binary.sh`).

#### The binary on the servers

`forge.py` hands every call over to `bin/squad` next to it (an argv list, its exit code passed
through, its home set to that folder) when that file is there and starts; otherwise, and with `SQUAD_FORGE_PYTHON=1`, it runs
its own code. render.py copies `<kit>/bin/squad` into each squad's home (and removes the home's
when the kit has none).

`squad render` is the port of `render.sh` and `render.py` (`internal/render`, `internal/pyyaml`
for PyYAML's YAML 1.1 types and its `safe_dump` output). `render.sh` hands its whole work over to
`<kit>/bin/squad render`, and `render.py` every call, when that binary has `render`; otherwise,
and with `SQUAD_RENDER_PYTHON=1`, they run their own code. Its tests: table-driven checks of every
invalid profile, named tests for each rule, and golden files of a few reference profiles in
`internal/render/testdata/golden`. After a change to a SOUL, `automations.yaml` or `labels.yaml`,
write them again and review the diff:

```sh
go test ./internal/render -update
```

`squad apply`, `squad agents check|drift`, `squad update [check|apply]` and `squad board-web
install|refresh|status|remove` are the ports of `apply.sh`, `agents.sh`, `update.sh` and
`board-web.sh` (`internal/cli`): same outputs, exit codes and files.
Each script hands its whole work over to `<kit>/bin/squad <command> --kit <kit> -- <its
arguments>` when that binary has the command; otherwise, and with `SQUAD_APPLY_SHELL=1`,
`SQUAD_AGENTS_SHELL=1`, `SQUAD_UPDATE_SHELL=1` or `SQUAD_BOARD_WEB_SHELL=1`, it runs its own
code. An update reaches the new kit only through its `squad/render.py` (the check) and `install/squad-binary.sh` (its binary),
as every older kit's `update.sh` does: a later kit must keep both. The running binary is never
written: the installed kit, binary included, is moved aside whole as the backup. Their tests run
on fakes (Orca, the forge, the release, GitHub's HTTP, Node.js, systemd, Tailscale):
`internal/cli/{apply,agents,update,boardweb}_test.go`,
and `handover_test.go` for the handover and an update from an older kit to this one, then from
this one to a later one. The web board stays bound to the Tailscale address and read-only:
`TestBoardWebListensOnTheTailnetAddressOnly` holds the unit, the address and the server's gate.

What a rendered home says (prechecks, labels, SOULs) is checked in Go, in `internal/render`: the
golden files, and rules tests such as `TestEveryLockingPrecheckTakesItsTopic`. Each protocol rule
of the squad (claim and lock, needs-human / blocked / human-owned, the relay of Go and No-go,
trusted authors, `Depends on`, stale locks, the release queue) has a test named `TestRule...`
there or in `internal/cli`; the merge guard (the `factory-guard` workflow, run in throwaway repos)
is tested in `internal/guard` (it needs yq v4, and skips without it outside CI), with the files it pins in `internal/guard/testdata/pinned.sha256`.
A new bash check in `tests/*.sh` is for what Go does not own yet: a scenario across bots, a shell
script, a doc.

`tests/test.sh` sets `SQUAD_FORGE_PYTHON=1` (and the variables above), so a binary you built in
`bin/` never takes over the suite; `tests/squad_binary.sh` checks the handover, the fetch and the
update's checksum refusal with fake release files.

A pushed `vX.Y.Z` tag runs `.github/workflows/release.yml`: `scripts/release-build.sh` builds
`squad_<vX.Y.Z>_<os>_<arch>.tar.gz` for linux and darwin, amd64 and arm64 (CGO off, the version
embedded: `squad version`), and `SHA256SUMS`; the workflow waits for the GitHub Release the
release role creates after its tag (`forge.py release-create`), or creates one with a placeholder
note after 10 minutes, and attaches the files, never touching the notes. A run that finds
`SHA256SUMS` already attached does nothing. On the servers, `install/squad-binary.sh` (no Go
needed) fetches the archive of the kit's version, checks it, and installs it in `<kit>/bin/squad`;
`squad/update.sh apply` runs it for the new kit, and a mismatch stops the update. A release
without binaries (before this) is not an error: the kit stays on Python.

```sh
scripts/release-build.sh v0.0.0 dist   # the release files, locally
```

Commits follow `type: subject` (feat, fix, docs, refactor, test, chore), in English, in the
imperative, and reference the issue they close.

## Guardrail checks and snapshots

The kit's guardrails (trusted comments, protected paths, the lock protocol, the human decision
and the others) each have a named check in `internal/guardrails` (`go test ./internal/guardrails`),
run on the three rendered profiles with both renderers (`squad/render.py` and `squad render`),
plus `squad/comments.py`'s trusted-author filter. A guardrail check is never refreshed: changing
one needs the owner (rule `guardrail-checks`), and a change to a guardrail fails the check that
names it: `TestGuardrailMutations` applies 15 such changes to kit copies and requires each to fail
exactly the checks of its guardrail. These tests need python3 with PyYAML, bash and sha256sum, and
fail without them: a guardrail is never skipped.

The other frozen outputs are snapshots, listed in `tests/fixtures/SNAPSHOTS.md` with their
checks and how to refresh each one. A failing snapshot check prints a diff to review: if the
change is intended, refresh the snapshot by hand as that file says (until #60 adds a refresh
mechanism).
