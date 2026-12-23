# Spec #86: `install/squad-binary.sh` is executable, and stays so

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/86. Human decision: **Go**, size S,
given by Yoan in Orca,
[relayed by the gatekeeper](https://github.com/yoanbernabeu/agentic-squad/issues/86#issuecomment-7998825316).

How it works today (checked on `origin/main` at `054fd79`, v0.28.0):

- `git ls-files -s` gives `100644` for `install/squad-binary.sh`, and `100755` for the nine other
  scripts: `install/{bootstrap,gh-login,glab-install,glab-login}.sh` and
  `squad/{agents,apply,board-web,render,update}.sh`. All ten start with
  `#!/usr/bin/env bash` and are run as commands; none is only sourced, so the rule needs no
  exception.
- The kit reaches a server through `git archive` (install) or GitHub's archive of the release
  (`squad/update.sh`). Both carry the mode git records.
- Four places tell people to run the script directly, which fails with `Permission denied`: the
  v0.28.0 notes in `CHANGELOG.md`, `docs/troubleshooting.md` ("Force the forge helper onto
  Python"), and, for a **new install** from a release tag, `docs/manual-setup.md` step 6.1b and
  `.claude/skills/install-squad/SKILL.md`. So the bug is not limited to upgrades.
- `squad/update.sh apply` and the tests in `tests/squad_binary.sh` run it as `bash <path>`, which
  works without the bit. That is why no check caught it.

## User story

As the owner of a server running the kit, I want the documented command
`~/agentic-squad/install/squad-binary.sh` to run as written, so that the `squad` binary is
installed instead of the forge helper silently staying on Python.

## Acceptance criteria

The mode that counts is the one in the **git index** (`git ls-files -s`), because it is what gets
committed and shipped; the working tree's mode does not count. "The scripts" are the tracked files
directly in `install/` or `squad/` whose name ends in `.sh`. They are found by pattern at each
run, never from a fixed list.

1. **Every script is executable.**
   Given the kit's repository,
   When the test reads the mode of the scripts in its git index,
   Then every one is `100755`, `install/squad-binary.sh` included, and at least one script was
   found in each of the two folders (finding none in either is a failure, not a pass).

2. **A lost bit is caught, on a script added later too.**
   Given a throwaway git repository holding a copy of the kit's files, where criterion 1's check
   passes,
   When one script's index mode is set to `100644`, its working-tree mode left executable, in turn
   for each of the scripts and for a new tracked `install/new-script.sh` and
   `squad/new-script.sh`,
   Then the same check fails each time and its output names that script's path (for example
   `install/squad-binary.sh`), and it passes again once the mode is back to `100755`.

3. **The CHANGELOG tells owners what to do.**
   Given `CHANGELOG.md`,
   When the test reads the entries under a `## ` heading (`[Unreleased]` or a release),
   Then one entry links `https://github.com/yoanbernabeu/agentic-squad/issues/86` and tells owners
   who got `Permission denied` to run `~/agentic-squad/install/squad-binary.sh` again after
   updating. The test looks for the link, `Permission denied`, the command and the word `again`
   in that same entry, whatever the line breaks.

## Out of scope

- Any change to what `install/squad-binary.sh` does (download, checksum, install): its content
  stays byte-identical.
- Any rework of the upgrade notes beyond the CHANGELOG line of criterion 3: the v0.28.0 entry and
  the docs stay as they are.
- A git-mode guard outside `install/` and `squad/`, or on files there that are not `.sh`
  (`squad/*.py`).

## Existing checks changed

None. No check freezes the mode of these scripts, and `install/squad-binary.sh` is in neither
`tests/fixtures/files.sha256` nor `tests/fixtures/github-install.before-76.sha256`. The CHANGELOG
checks look for the entries of their own issues, which stay.

## Technical impact

- `install/squad-binary.sh`: mode `100644` → `100755`, no content change (dev).
- `CHANGELOG.md`: one entry under `### Fixed` (dev). As for #46, #54, #61, #63 and #67, whose
  specs also required an entry, dev writes it in the topic's PR under `## [Unreleased]`, a heading
  to add above `## [0.28.0]`; release later turns it into the version's heading. An entry written
  only at release could not be checked on this PR.
- `tests/`: the checks of criteria 1 to 3 (tests). `tests/test.sh` does not discover suites: a new
  `tests/<name>.sh` must be added to `T_SECTIONS` and to one group of `T_GROUPS`, or the run
  stops. An existing section can hold them instead (`section_base` already loops over
  `install/*.sh` and `squad/*.sh` for `bash -n`; `tests/squad_binary.sh` covers this script).
- Stored data: none. Dependencies: none.
- Estimated size outside `tests/`: under 10 lines, plus the mode change.

## Risks

- **self-change**: the PR changes `install/`, so a human reads the diff. A mode-only change has no
  content lines: it shows as `old mode 100644` / `new mode 100755`.
- **release**: applies as usual before the merge and the tag.
- **guard-violation**: dev's commit holds the mode and the CHANGELOG, the tests' commit only
  `tests/`.
- A clone with `core.fileMode=false` does not record a `chmod`: use
  `git update-index --chmod=+x`. Criterion 1 reads the index, so it catches the miss.
- An owner already on v0.28.0 gets the binary from the next update itself (`update.sh apply` runs
  the script through `bash`). Running the command again is then harmless: it prints
  `already installed` and exits 0.
- No other policy rule applies: no user data, no new dependency, no security surface.

## Open questions

None.
