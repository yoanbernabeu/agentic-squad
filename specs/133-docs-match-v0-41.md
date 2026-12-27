# Spec #133: the docs, help and messages say what v0.41.0 does

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/133
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/133#issuecomment-8126143886)).
Yoan's **Go** was
[relayed by po](https://github.com/yoanbernabeu/agentic-squad/issues/133#issuecomment-8126183386) and
[applied by the gatekeeper](https://github.com/yoanbernabeu/agentic-squad/issues/133#issuecomment-8126201215).

An audit found 20 places where a text no longer matches the code. Each one was checked again on
`origin/main` at `2f053bf` (v0.41.0): **all 20 are kept, none is dropped.** "Also" is the same mistake
found elsewhere, or a correction to the item.

| Item | Verdict | Criterion | Checked against, and what the check added |
|---|---|---|---|
| 1. Unlock on GitLab | kept | 1 | `squad forge issue-labels` works on both forges. Also: two other `gh`-only passages of the file. |
| 2. Server size | kept | 2 | README, quick start and skill already agree. |
| 3. Settings read at install | kept | 3 | `install/bootstrap.sh:31-32`; no Go code reads `toolchain.node`. Also: the bootstrap run again without `SQUAD_MODEL` sets the model back to its default. |
| 4. Trusted authors | kept | 4 | `internal/forge/gitlab/gitlab.go:36`: level 30 (Developer) or more, direct or inherited. |
| 5. `KIT_*`, `BOARD_*` | kept | 5 | `internal/cli/update.go:59-70`, `internal/cli/boardweb.go:142-156`. Corrected: `KIT_VERSION` counts only with `KIT_FROM`. |
| 6. Verb list | kept | 6 | `internal/forge/args.go:18`. Also: `squad/bots/COMMON.md:9` sends the bots to "the head of the file", now a binary. |
| 7. Two unexplained options | kept | 7 | `arbitrate` is there twice (`dev-attempts`, `disagreement`). |
| 8. Old helper names | kept | 8 | `squad/forge.py` and `squad/render.py` still exist as shims: their own texts stay. |
| 9. JSON-LD languages | kept | 9 | `site/src/pages/index.astro:16`. |
| 10. Standard library only | kept | 9 | `go.mod`: cobra and yaml. Also: README, "Go, no dependency". |
| 11. Bug form | kept | 9 | Also: `CONTRIBUTING.md` asks for the kit's commit. |
| 12. Eight steps | kept | 10 | The skill's steps 7 to 9 are the squad, the web board and the first run, so the drawing changes too. |
| 13. FLOW numbers | kept | 11 | The options' rules are numbered from 9 in `internal/render/render.go`. No bot text or doc cites a rule by number; one test does. |
| 14. Who reads the policy | kept | 12 | `docs/bots/gatekeeper.md:109`. |
| 15. Example's policy | kept | 7 | It also has tighter limits than the template. Also: its header says "the kit's defaults". |
| 16. `paths.tests` as a list | kept | 12 | Also: `docs/bots/spec.md:44`. |
| 17. `TEST_JOBS` example | kept | 8 | `COMMON.md` names `TEST_JOBS` as an example of a limit, not as the kit's command: it stays. |
| 18. Prechecks that lock | kept | 12 | `squad/automations.yaml`: "Stale locks" and "Waiting topics" lock nothing either. Also: `docs/squad.md`. |
| 19. GitHub-only wording | kept | 13 | In `docs/squad-board.md`, four sentences are right for GitHub and pinned by #47: they stay, with GitLab added next to them. |
| 20. Kit unpacked over itself | kept | 14 | The skill's step 6 has the `rm -rf`. |

## User story

As the owner of a squad, on GitHub or on GitLab, I want the docs, the help and the messages to say what
the installed version does, so that I can unlock a topic, size a server and change a setting without
reading the code.

## Acceptance criteria

Every text is compared with its **whitespace collapsed** (runs of spaces and line breaks become one
space; in YAML files, the `#` that starts a comment line is dropped first), case-sensitive. "Holds" and
"no longer holds" are about the named file only, never `specs/` or `CHANGELOG.md`. `<...>` is literal.

1. **A stuck topic can be unlocked by hand on both forges.**
   Given `docs/troubleshooting.md`,
   When its sections are read,
   Then "A topic keeps `factory:in-progress` and no bot works on it" holds
   `<home>/bin/squad forge issue-labels -R <repo> <n> --remove factory:in-progress`, `GitLab`, "the
   `orca` user" and `~/.squad-<bot_prefix>`, and still holds
   `gh issue edit <n> -R <repo> --remove-label factory:in-progress`, given for GitHub;
   and "A bot stops with `forge: issue-taken: cannot read #<n>`" holds
   `<home>/bin/squad forge issue-view -R <repo> <n>` and no longer `gh issue view`;
   and that section and "An automation never runs, and nothing says why" each hold
   "`gh`, or `glab` on GitLab";
   and on a fake forge, for GitHub and for GitLab, the unlock command with a repo and a number exits 0
   and asks the forge to remove `factory:in-progress` and to add nothing.

2. **One server version and size everywhere.**
   Given `site/src/pages/index.astro`, `README.md`, `docs/quick-start.md` and
   `.claude/skills/install-squad/SKILL.md`, with `&nbsp;` read as a space,
   When the server's description is read,
   Then each holds `Ubuntu 24.04`, `4 vCPU` and `8 GB`, and `index.astro` no longer holds `4 GB` nor
   `Any Ubuntu`.

3. **The settings read only at install say so, and how to change them.**
   Given `docs/configuration.md`, `docs/manual-setup.md` and `templates/.factory/project.yaml`,
   When they are read,
   Then `configuration.md` has a section `### Settings read only at install` that holds
   `toolchain.node`, `NODE_MAJOR`, `SQUAD_MODEL`, `install/bootstrap.sh`, `sync`, `claude-opus-5-6`,
   "all the other options of the first run", "while no bot is working" and
   `TS_HOSTNAME=<name> NODE_MAJOR=<major> SQUAD_MODEL=<model> bash bootstrap.sh`;
   its table rows `toolchain.node` and `agent`, `model` link `#settings-read-only-at-install`; it no
   longer holds "Installs this Node.js major version on the server" nor "stays `model`";
   the manual's row 3.2 holds `NODE_MAJOR=24 SQUAD_MODEL=<model> bash bootstrap.sh`, and its section 3
   holds "`TS_HOSTNAME`, `NODE_MAJOR`, `SQUAD_MODEL`";
   the template's `node:` line holds "read only at install".

4. **The trusted authors of both forges are named.**
   Given "Topics that depend on other topics" in `docs/how-it-works.md`, and `docs/squad.md`,
   When they are read,
   Then each holds `OWNER`, `MEMBER` and `COLLABORATOR` for GitHub, and "on GitLab, the Developer role
   or higher in the project, direct or inherited from a group".

5. **Updating from another kit, and the web board's address, are documented.**
   Given `docs/manual-setup.md` and `docs/squad-board.md`,
   When they are read,
   Then the manual has a section `## Updating from a fork or a given version` that holds `KIT_SOURCE`,
   `KIT_FROM`, `KIT_VERSION`, `yoanbernabeu/agentic-squad`, `SHA256SUMS`,
   `KIT_SOURCE=<owner>/<repo> ~/agentic-squad/squad/update.sh check`,
   `KIT_FROM=~/kit-vX.Y.Z KIT_VERSION=vX.Y.Z ~/agentic-squad/squad/update.sh check` and `apply`, and
   says that `KIT_VERSION` works "Only with `KIT_FROM`";
   and "On your phone: the web board" holds `BOARD_HOST`, `BOARD_PORT`, `8787`, `board-web.sh remove`
   (a kept address changes only after it) and "never `0.0.0.0`".

6. **`squad forge` leads to its verb list.**
   Given the `squad` binary, with no `forge.json` and with neither `gh` nor `glab`,
   When `squad forge --help` or `squad forge -h` runs, as the only argument,
   Then it exits 0, stderr is empty, and stdout is exactly: the line
   `usage: squad forge <verb> -R <owner>/<name> [args]`, an empty line, the line `Verbs:`, then one line
   per verb of `forge.Verbs`, sorted by name, ending with a line break. A verb's line is two spaces, the
   verb, then its positionals as `<name>`, then its options in their order in `forge.Verbs`: `--x <value>`,
   or `--x` for a flag, in `[...]` when optional. For example:

   ```
     cr-checks <n> [--watch]
     issue-labels <n> [--remove <value>] [--add <value>]
     issue-list
     split-check <parent> <comment_id>
   ```

   And every usage error keeps its exit code 2, its empty stdout and its first line, and its last line is
   exactly
   `usage: squad forge <verb> -R <owner>/<name> [args] (squad forge --help lists every verb)`: this
   includes no argument, `help` and `issue-delete` (`unknown verb`), and `issue-view --help`;
   and `docs/configuration.md` (row `forge`) holds `<home>/bin/squad forge --help`, and
   `squad/bots/COMMON.md` holds `{{squad_home}}/bin/squad forge --help` and no longer "at the head of the
   file".

7. **The policies explain themselves.**
   Given `templates/.factory/policy.yaml`,
   When the comment lines just above each option are read,
   Then those of `# owner_may_skip_tests: true` hold "dev, then review, run the spec's commands on the
   squad's server, with the bots' rights and no sandbox", "read each command before your Go",
   `docs/configuration.md, "Skipping new tests"` and "Off when absent"; and those of each of the two
   `# arbitrate: true` hold `docs/configuration.md, "Settling disputes between bots"` and "Off when absent";
   read as YAML, no rule of the template has the key `skip_for_owner_topics`, `decide_on_spec`,
   `owner_may_skip_tests`, `arbitrate` or `planned_protected_changes`;
   and `examples/la-douloureuse/README.md` no longer holds "the default policy" and holds "2 round trips"
   and "3 attempts", and the example's `policy.yaml` no longer holds "the kit's defaults".

8. **No text sends the reader to an old name.**
   Given `templates/.factory/project.yaml`, `templates/.factory/policy.yaml`,
   `examples/la-douloureuse/.factory/policy.yaml`, `squad/labels.yaml`, `.github/workflows/release.yml`
   and every rendered `automations.yaml`,
   When they are read,
   Then none holds `forge.py` nor `render.py`; the first line of a rendered `automations.yaml` is
   `# Rendered by squad render for <repo>. Edit the kit, not this file.`, with the profile's repo;
   and neither `docs/configuration.md` nor `templates/.factory/project.yaml` holds
   `bash tests/test.sh`: both hold `test: go test -p 3 ./...`.

9. **The kit says what it is made of, and a bug report names a release.**
   Given `site/src/pages/index.astro`, `CONTRIBUTING.md`, `README.md` and
   `.github/ISSUE_TEMPLATE/bug.yml`,
   When they are read,
   Then `index.astro` holds `programmingLanguage: ['Go', 'Shell']`; `CONTRIBUTING.md` holds
   `github.com/spf13/cobra`, `go.yaml.in/yaml/v3` and "the kit's release", and no longer "standard
   library only" nor "the kit's commit"; `README.md` no longer holds "Go, no dependency"; the `versions`
   field of `bug.yml` has the placeholder `Orca x.y.z, Ubuntu 24.04, kit vX.Y.Z` and a description that
   holds `cat ~/agentic-squad/.kit-version` and no longer `git rev-parse`.

10. **The install has nine steps everywhere.**
    Given `docs/quick-start.md`, `docs/img/install.svg` and `docs/img/diagrams.py`,
    When they are read,
    Then none holds "eight steps"; the quick start says "goes through nine steps" and the picture's title
    and its text in the quick start start with "The install, in nine steps:"; the SVG has the texts `1`
    to `9` once each, with, in this order, `Questions`, `Profile`, `Server`, `Pairing`, `Accounts`,
    `The kit`, `The squad`, `Web board` and `First topic`; and the skill still says "the 9 steps below" and
    has the headings `## 1.` to `## 9.`.

11. **The rules of FLOW.md are numbered without a gap or a repeat.**
    Given a rendered `FLOW.md`, for every reference profile and every combination of `decide_on_spec`,
    `planned_protected_changes`, `arbitrate` and `owner_may_skip_tests`,
    When the numbers at the start of the lines under "The rules of the game" are read,
    Then they are 1, 2, 3... up to the last rule: 1 to 10 with no option, 14 with the four. Rule 7 starts
    with "**The owner may take a topic out of the squad**", 8 "**A topic branch follows", 9 "**A topic
    waits for the owner's decision**", 10 "**Release ships one topic at a time", then the options' rules
    in today's order.

12. **The bots' pages match the bots.**
    Given the files of `docs/bots/`, `docs/how-it-works.md` and `docs/squad.md`,
    When they are read,
    Then `gatekeeper.md` no longer holds "the only bot that reads it" and holds "the other bots apply the
    rules that concern them"; `tests.md`, `spec-review.md` and `spec.md` hold `paths.tests`, `tests.md`
    links `../configuration.md#tests-next-to-the-code` and no longer holds "tests folder";
    `how-it-works.md` ("The flow") names discovery, "Relay human decisions", "Stale locks" and "Waiting
    topics" as the prechecks that "lock nothing", and `squad.md` ("One issue at a time") says "except for
    discovery and the relay of your decisions".

13. **GitLab is named wherever the kit supports it.**
    Given the files below,
    When they are read,
    Then each holds its text: `README.md` "turns a GitHub or GitLab repo into" and "GitHub or GitLab holds
    the record"; `site/src/data/site.mjs` `GitHub or GitLab repo` in both `DESCRIPTION` and `SUMMARY`,
    `SUMMARY` being 160 characters at most; `index.astro` "turns your GitHub or GitLab repo into"; the
    skill's `description` "one GitHub or GitLab repo"; `docs/quick-start.md` "The GitHub or GitLab repo";
    `docs/how-it-works.md` "working on one GitHub or GitLab repo" and "On GitLab: a project access token";
    `docs/bots/release.md` "a release on GitHub or GitLab", twice; `SECURITY.md` "a GitHub or GitLab
    token" and `install/glab-login.sh`;
    `docs/squad-board.md` no longer holds "labels on the topic, on GitHub", and names `glab` in "Install
    it" and in "On your phone: the web board";
    and `docs/img/where.svg` holds "GitHub or GitLab repo" in its title.

14. **A second manual install leaves no stale file.**
    Given row 6.1 of `docs/manual-setup.md` and step 6 of the skill,
    When their `git archive` commands are read,
    Then both hold `rm -rf /home/orca/agentic-squad && mkdir -p /home/orca/agentic-squad && tar -x`.

15. **Owners read about it in the changelog.**
    Given `CHANGELOG.md`,
    When the section that links `https://github.com/yoanbernabeu/agentic-squad/issues/133` is read,
    Then it holds `squad forge --help` and `GitLab`.

## Out of scope

- **Dropped items: none.** All 20 hold on `2f053bf`.
- Any change to what a bot does, to a label, an automation, a precheck, a verb, an exit code of a verb or
  a default value.
- `squad forge <verb> --help`, `squad forge help`, and a description of each verb.
- "The port of squad/forge.py" and the like in code comments and in `squad --help`; the texts of
  `squad/forge.py` and `squad/render.py`; `apply.sh: no forge.py in ...`, which names a real file.
- Other mentions of GitHub in files that item 19 does not list, the share images (`site/public/og/`,
  drawn from `site/scripts/og.py`) included. "GitHub Pages refuses to deploy" in the
  troubleshooting page is about GitHub only and stays.
- `specs/`, past changelog entries, the Orca commands quoted in the docs, GitHub token permissions, and
  tests on a real GitLab.

## Existing checks changed

- `internal/forge/forgetest/testdata/contract/*.json`, replayed by `TestContract` of
  `internal/forge/github` and `internal/forge/gitlab` (added by #59; `issue-arbitrations.json`,
  `issue-waiting.json` and `issue-opened-by-owner.json` by their own topics): in 37 files, the usage line
  in `want.stderr` (629 times, with `<` written `<` in two files and `\u003c` in the others) becomes that
  of criterion 6. Nothing else changes in a case: not `rc`, `stdout`, `calls` nor `taken`.
- `internal/cli/contract_test.go`, `TestConfigErrors` (#59): the same usage line (criterion 6).
- `cmd/squad/main_test.go`, `TestForgeArgumentsAreForgePys` (#59): it expects `usage: forge.py`, now
  `usage: squad forge`, and lists `forge --help` among the usage errors: that case leaves the list for
  criterion 6. The other cases stay, with exit code 2.
- `internal/render/testdata/golden/`, `TestRenderMatchesTheGoldenFiles` (#59), also read by
  `TestArbitrateIsAKeyOfTwoRules` (#115), `TestPlannedChangesIsReadAsDecideOnSpec` (#116) and
  `TestOwnerMaySkipTestsIsReadAsDecideOnSpec` (#123): `FLOW.md` (criterion 11), the first line of
  `automations.yaml` and of `labels.yaml` (criterion 8), and the "Tools" line of every `SOUL.md` but the
  foreman's (criterion 6). No other line changes.
- `internal/render/testdata/golden-options/` (`both`, `decide`, `skip`; #116), read by the
  same tests: the same lines, and the option's rule number in `decide/FLOW.md`.
- `internal/render/testdata/before-123.sha256` (#123), read by
  `TestOwnerMaySkipTestsIsReadAsDecideOnSpec`: 48 of its 56 hashes, for the same lines. The foreman's
  and `forge.json`'s stay.
- `internal/render/release_changelog_test.go`, `TestTheDocumentsTellWhenAGoHolds`, "AC9 — squad/FLOW.md,
  rule 8" (#111): it finds the release rule by its number, now 10 (criterion 11).
- `internal/guard/testdata/pinned.sha256`, `TestRuleMergeGuardAndThePoliciesArePinned` (#59, for #77):
  five hashes, given in "Technical impact" (criteria 7, 8 and 9).

Checked and unchanged: `tests/fixtures/files.sha256` (pins only `install/bootstrap.sh`), `internal/guardrails`,
`TestBoardGitLabDocs` (#47: its GitHub sentences of `docs/squad-board.md` stay as they are),
`internal/install` and `internal/render/testdata/before-108/`. With the changes tried in a worktree and
the refreshes above, the packages under `internal/` listed here and `cmd/squad` passed.

## Protected files

- `.github/ISSUE_TEMPLATE/bug.yml` has exactly this content:
```
name: Bug report
description: Something in the kit does not work as the docs say.
labels: [bug]
body:
  - type: markdown
    attributes:
      value: |
        Thanks for the report. **Never paste a token, a pairing link (`orca://pair?...`) or a login.**
        A security problem? Do not open an issue: follow SECURITY.md.
  - type: textarea
    id: what
    attributes:
      label: What happened
      description: What you did, what you expected, and what happened instead.
    validations:
      required: true
  - type: textarea
    id: steps
    attributes:
      label: How to reproduce
      description: The step of the install or of the flow, the commands, and the output or the error.
      render: text
    validations:
      required: true
  - type: input
    id: versions
    attributes:
      label: Versions
      description: Orca (`orca --version`), the server's OS, and the kit's release (`cat ~/agentic-squad/.kit-version` on the server, as `orca`).
      placeholder: Orca x.y.z, Ubuntu 24.04, kit vX.Y.Z
    validations:
      required: true
  - type: dropdown
    id: where
    attributes:
      label: Where
      options:
        - The install (install-squad skill or bootstrap)
        - A bot or the flow
        - The factory-guard check
        - The docs or the website
        - Something else
    validations:
      required: true
```
- `.github/workflows/release.yml` has exactly this content:
```
# The `squad` binary of a kit release (#59): on a pushed vX.Y.Z tag, build it for every platform
# the kit supports and attach the archives and SHA256SUMS to the GitHub Release of that tag, which
# install/squad-binary.sh fetches on the servers.
#
# The release role pushes the tag first, then creates the Release with its notes
# (`squad forge release-create`): this workflow waits for that Release (up to 10 minutes) and only
# adds files to it, never touching its title or notes. When none appears, it creates one with a
# short placeholder note, to edit by hand. A Release created first (by hand, from a new tag)
# starts it too. A run finding SHA256SUMS already attached does nothing: SHA256SUMS goes last, so
# its presence means every archive is there.
name: release

on:
  push:
    tags: ["v*"]
  release:
    types: [published]

permissions:
  contents: write

concurrency:
  group: release-${{ github.event.release.tag_name || github.ref_name }}
  cancel-in-progress: false

jobs:
  binaries:
    runs-on: ubuntu-24.04
    env:
      TAG: ${{ github.event.release.tag_name || github.ref_name }}
      REPO: ${{ github.repository }}
      GH_TOKEN: ${{ github.token }}
    steps:
      - name: Release tag and state
        id: state
        run: |
          if ! [[ "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
            echo "::notice::$TAG is not a vX.Y.Z tag: no binary"
            echo "skip=true" >> "$GITHUB_OUTPUT"; exit 0
          fi
          if gh release view "$TAG" -R "$REPO" --json assets --jq '.assets[].name' 2>/dev/null | grep -qx SHA256SUMS; then
            echo "::notice::The Release $TAG already has its binaries"
            echo "skip=true" >> "$GITHUB_OUTPUT"; exit 0
          fi
          echo "skip=false" >> "$GITHUB_OUTPUT"
      - uses: actions/checkout@v7
        if: steps.state.outputs.skip == 'false'
        with:
          ref: refs/tags/${{ env.TAG }}
      - uses: actions/setup-go@v7
        if: steps.state.outputs.skip == 'false'
        with:
          go-version-file: go.mod
          cache: false
      - name: Build
        if: steps.state.outputs.skip == 'false'
        run: scripts/release-build.sh "$TAG" dist
      - name: Attach to the Release
        if: steps.state.outputs.skip == 'false'
        run: |
          for _ in $(seq 1 20); do
            gh release view "$TAG" -R "$REPO" --json tagName >/dev/null 2>&1 && break
            echo "Waiting for the Release $TAG (the release role creates it after the tag)..."
            sleep 30
          done
          if ! gh release view "$TAG" -R "$REPO" --json tagName >/dev/null 2>&1; then
            # Created at the same moment by someone else: theirs stays, with its notes.
            gh release create "$TAG" -R "$REPO" --verify-tag --title "$TAG" \
              --notes "The \`squad\` binary of $TAG. Release notes to come." \
              || gh release view "$TAG" -R "$REPO" --json tagName >/dev/null
          fi
          gh release upload "$TAG" -R "$REPO" --clobber dist/squad_"$TAG"_*.tar.gz
          gh release upload "$TAG" -R "$REPO" --clobber dist/SHA256SUMS
```

## Technical impact

- **Code**: `internal/forge/args.go` (the usage constant, and the help text built from `forge.Verbs`, so
  that the list cannot differ from the verbs), `internal/cli/forge.go` (the two arguments, before
  anything else is read), `internal/render/render.go` (the header; the first number of the options' rules,
  11 instead of 9, in four places). No new dependency, no stored data.
- **Texts**: the files named in the criteria, and `CHANGELOG.md` (one entry under `## [Unreleased]`).
- **Drawings**: `docs/img/*.svg` are written by `python3 docs/img/diagrams.py`: change the script, never the
  SVG. `install` gets five steps on the first row and four on the second; `where` says "Your repo" and
  `sync` "labels on your repo" instead of "GitHub".
- **Size**: about 390 changed lines outside the tests lane, measured on a full try, a quarter of them in
  `install.svg`.

**Why `--help` is not a change for the squad.** Today `squad forge --help` exits 2 with `unknown verb`. No
bot text, precheck, script or shim of the kit calls `forge --help` or `forge -h`, or reads the usage line.
An unknown verb keeps its exit code, and `--help` is still refused after a verb. The new pointer in
`COMMON.md` replaces one that leads nowhere since #59 and gives the bots no new step.

**Fixed lines of the pinned files.** The tests lane pins these files, so their new lines are exactly those
below, indentation of the replaced line kept, and nothing else changes in them.

In `templates/.factory/policy.yaml` and `examples/la-douloureuse/.factory/policy.yaml`, `forge.py issue-split`
becomes `squad forge issue-split`. In the template, these comments go just above
`# owner_may_skip_tests: true`, then above each of the two `# arbitrate: true`:

```
    # Opt-in: an approved spec may say that a topic needs no new test, and check each criterion with a CI
    # check or a command instead. The risk: dev, then review, run the spec's commands on the squad's
    # server, with the bots' rights and no sandbox. You are always asked at the spec gate: read each
    # command before your Go (see docs/configuration.md, "Skipping new tests"). Off when absent.
```

```
    # Opt-in: the gatekeeper may settle it once, within the approved spec, before you are asked (see
    # docs/configuration.md, "Settling disputes between bots"). Off when absent.
```

The first line of the example's policy:

```
# La Douloureuse's policy: the kit's rules, adapted to the project (its own data rule, tighter limits).
```

In `templates/.factory/project.yaml`, three lines (the last one starts with "(forge.py" today):

```
  # for example `test: go test -p 3 ./...`, or `test: npx vitest run --maxWorkers=3`.
  node: 24                        # Node.js major version on the server, read only at install; remove the line if you don't need Node
# (squad forge, copied into the squad's home). GitHub when absent. One of the two forms:
```

The first line of `squad/labels.yaml`:

```
# The labels of the squad. Created or updated on the repo by apply.sh (`squad forge label-create`).
```

In `squad/bots/COMMON.md`, `(its usage is at the head of the file)` becomes:

```
(`{{squad_home}}/bin/squad forge --help` lists its verbs)
```

In `squad/FLOW.md`, only the numbers of the last three rules change, to 8, 9 and 10. The hashes that follow:

```
395cf6c5710b82bccfd6b83b4ac57b220be1f38c73fab56c256fb20b9c88c386  examples/la-douloureuse/.factory/policy.yaml
fbd8f9a4f0d616e29584d75bcb84b58b901fb82b9b8bb7c8746705171782a2d7  .github/ISSUE_TEMPLATE/bug.yml
478b9d6a7ce5ff834b1331accc594ec7ae7bbdd6ad23d4d9f8246da685485d72  squad/labels.yaml
77885129e9a883a73aeceb76bc1f8eb70f399815ce07b1bdbab6f9a26b724d7b  templates/.factory/policy.yaml
0b95f6b1f9ad3e65967a62b97c5685a23af56e6cf51ff74e1ad4607a133324a8  templates/.factory/project.yaml
```

**Order of work.**

1. **tests** writes the checks, the usage lines and the five hashes above. For the goldens and
   `before-123.sha256`, it applies the fixed lines (`FLOW.md`, `COMMON.md`, `labels.yaml`, and the header and
   numbers of `render.go`) in its worktree, runs `go test ./internal/render -update` twice (the first run
   still compares some files), reads the diff, then discards those source edits: it commits the tests lane
   only.
2. **dev** changes the code, the texts and the drawings. Until step 3, two checks stay red because of the
   protected files: the `bug.yml` line of `TestRuleMergeGuardAndThePoliciesArePinned`, and the parts of
   criteria 8 and 9 about `release.yml` and `bug.yml`.
3. **The owner** pushes the two protected files, exactly as declared above. No second tests step is needed.

**Commands not run live.** The unlock command was not run on a real GitLab: it is the call the bots make,
replayed for GitLab by the contract table `issue-labels.json`. The spec adds no `glab` command. The
`KIT_FROM` update was tried with `check` on a throwaway kit (v0.40.0 to v0.41.0, and refused without
`KIT_VERSION`); `KIT_SOURCE` with a fork, `BOARD_HOST`, `BOARD_PORT` and the bootstrap were only read in the
code.

## Risks

- **self-change**: applies (`squad/`, `templates/`, `.claude/skills/`). The bots' rendered instructions change
  by one parenthesis in `COMMON.md`, and by the rule numbers in `FLOW.md`; the golden files show it all.
- **guard-violation**: the two protected files are planned, see "Protected files"; the guard is red for
  them once the owner has pushed.
- **security**: the texts tell more about running commands from a spec and choosing the board's address, and
  weaken no limit. `KIT_SOURCE` makes the server run another repo's code: the section must say that the kit
  and its binary come from there. The `rm -rf` of criterion 14 is the skill's, on the kit's own folder,
  whose binary step 6.1b installs again.
- **release**: applies as usual.
- A squad whose session is older than its next sync still reads the old numbers of `FLOW.md`: nothing
  refers to them.
- **large-diff** does not apply by this estimate; **new-dependency**, **user-data** and **open-questions**
  do not apply.

## Open questions

None.
