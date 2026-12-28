# Contributing

Thank you for wanting to help. agentic-squad is maintained by one person, so contributions
work a little differently from most projects: **everything starts with an issue, and pull
requests come from the maintainer only.**

## How to contribute

- **Found a bug?** [Open a bug report](https://github.com/yoanbernabeu/agentic-squad/issues/new?template=bug.yml).
  Say what you ran, what you expected, what happened, and your versions (Orca, Ubuntu, the kit's
  release). Never paste a token, a pairing link or a login in an issue.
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
go test -p 3 ./...                                     # the kit's tests
go test -tags upgrade ./internal/upgrade               # the upgrade proofs (downloads the released kits)
python3 docs/img/diagrams.py                           # the docs' diagrams
cd site && pnpm install && pnpm dev                    # the website
cd site && uv run --no-project --with pillow --with fonttools --with brotli python3 scripts/og.py
                                                       # the share images
```

The tests need bash, git (2.36 or later), tar, sha256sum, jq, yq v4 and python3 (with PyYAML for the
upgrade proofs, which run the released kits' Python). A missing tool fails the tests that need
it; only `internal/guard` skips without yq, and only outside CI. In CI, the `kit` job installs
them all and runs both commands above, then fails if a test wrote in the checkout.

### The `squad` binary (#59)

The kit's tooling is one Go binary, `squad` (Go 1.24 or later, with two direct dependencies,
`github.com/spf13/cobra` for the commands and `go.yaml.in/yaml/v3` for YAML):
`squad forge <verb> ...` (the bots' forge helper), `squad render`, `squad apply`,
`squad agents check|drift`, `squad update [check|apply]` and `squad board-web
install|refresh|status|remove`.

```sh
go build -o bin/squad ./cmd/squad     # the binary (not ./squad: that is the kit's folder)
```

`squad forge` reads `forge.json` and keeps `claim.lock` and `taken.json` in its home: the folder
above the binary when the binary is `<home>/bin/squad` next to a `forge.json` (how the bots call
it), else `SQUAD_HOME`, else the folder of the binary. The adapters run `gh` and `glab`, so their
sign-in stays the credential.

The forge contract is one table per verb in `internal/forge/forgetest/testdata/contract/`: for
each case, the arguments and the recorded `gh` or `glab` answers, and what the forge helper did
with them (exit code, stdout, stderr, every call with its request body, `taken.json`), recorded
from the Python helper before it went. Both adapters replay it (`internal/forge/github` and
`internal/forge/gitlab`). A change of behaviour is a change to these tables, by hand, in the PR
that makes it.

`squad render` (`internal/render`, `internal/pyyaml` for PyYAML's YAML 1.1 types and its
`safe_dump` output) has table-driven checks of every invalid profile, named tests for each rule,
and golden files of a few reference profiles in `internal/render/testdata/golden`. After a change
to a SOUL, `automations.yaml` or `labels.yaml`, write them again and review the diff:

```sh
go test ./internal/render -update
```

`squad/{render,apply,agents,update,board-web}.sh` are shims: each runs `<kit>/bin/squad
<command> --kit <kit> -- <its arguments>`, or prints one message and exits 1 when the kit has no
working binary. `squad/forge.py` is copied into each home and hands the bots' old command
(`python3 <home>/forge.py ...`) to `<home>/bin/squad forge`, for the sessions that still hold it.
`squad/render.py` exists for older kits: every `update.sh` since v0.1.0 checks a new kit with
`python3 <new kit>/squad/render.py`, which installs the new kit's binary (`install/squad-binary.sh`)
and hands it the same arguments. A later kit must keep `squad/render.py`, `squad/forge.py` and
`install/squad-binary.sh`. The running binary is never written: the installed kit, binary
included, is moved aside whole as the backup. Their tests run on fakes (Orca, the forge, the
release, GitHub's HTTP, Node.js, systemd, Tailscale): `internal/cli`, with `handover_test.go` for
the shims; `internal/upgrade` (build tag `upgrade`) updates the real released kits (v0.20.0 to
v0.29.0) to this one in temporary folders. The web board stays bound to the Tailscale address and
read-only: `TestBoardWebListensOnTheTailnetAddressOnly` holds the unit, the address and the
server's gate.

What a rendered home says (prechecks, labels, SOULs) is checked in Go, in `internal/render`: the
golden files, and rules tests such as `TestEveryLockingPrecheckTakesItsTopic`. Each protocol rule
of the squad (claim and lock, needs-human / blocked / human-owned, the relay of Go and No-go,
trusted authors, `Depends on`, stale locks, the release queue) has a test named `TestRule...`
there or in `internal/cli`. The merge guard (the `factory-guard` workflow and the GitLab job, run
in throwaway repos) is tested in `internal/guard`, with the files it pins in
`internal/guard/testdata/pinned.sha256`. The shell the kit keeps (`install/*.sh`) is run with
fakes in `internal/install`.

A pushed `vX.Y.Z` tag runs `.github/workflows/release.yml`: `scripts/release-build.sh` builds
`squad_<vX.Y.Z>_<os>_<arch>.tar.gz` for linux and darwin, amd64 and arm64 (CGO off, the version
embedded: `squad version`), and `SHA256SUMS`; the workflow waits for the GitHub Release the
release role creates after its tag (`squad forge release-create`), or creates one with a
placeholder note after 10 minutes, and attaches the files, never touching the notes. A run that
finds `SHA256SUMS` already attached does nothing. On the servers, `install/squad-binary.sh` (no
Go needed) fetches the archive of the kit's version, checks it, and installs it in
`<kit>/bin/squad`; `squad update` runs it for the new kit, and stops with nothing changed when it
installs nothing (a mismatch, a release without binaries yet).

```sh
scripts/release-build.sh v0.0.0 dist   # the release files, locally
```

Commits follow `type: subject` (feat, fix, docs, refactor, test, chore), in English, in the
imperative, and reference the issue they close.

## Guardrail checks and snapshots

The kit's guardrails (trusted comments, protected paths, the lock protocol, the human decision
and the others) each have a named check in `internal/guardrails` (`go test ./internal/guardrails`),
run on the three rendered profiles, plus `squad forge comments`' trusted-author filter. A
guardrail check is never refreshed: changing one needs the owner (rule `guardrail-checks`), and a
change to a guardrail fails the check that names it: `TestGuardrailMutations` applies 16 such
changes to kit copies and requires each to fail exactly the checks of its guardrail. These tests
need go, bash and sha256sum, and fail without them: a guardrail is never skipped.

The other frozen outputs are snapshots, listed in `tests/fixtures/SNAPSHOTS.md` with their
checks and how to refresh each one. A failing snapshot check says so: if the
change is intended, refresh the snapshot by hand as that file says (until #60 adds a refresh
mechanism).
