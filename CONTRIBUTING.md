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

Commits follow `type: subject` (feat, fix, docs, refactor, test, chore), in English, in the
imperative, and reference the issue they close.

## Guardrail checks and snapshots

The kit's guardrails (trusted comments, protected paths, the lock protocol, the human decision
and the others) each have a named check in `tests/guardrails.sh`, with its data under
`tests/guardrails/`. A guardrail check is never refreshed: changing one needs the owner (rule
`guardrail-checks`), and a change to a guardrail fails the check that names it.

The other frozen outputs are snapshots, listed in `tests/fixtures/SNAPSHOTS.md` with their
checks and how to refresh each one. A failing snapshot check prints a diff to review: if the
change is intended, refresh the snapshot by hand as that file says (until #60 adds a refresh
mechanism).
