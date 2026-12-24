# Spec #103: the install needs no Python, and defaults to the template's model

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/103, size L, not split
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/103#issuecomment-8024165607)).
Human decision: **Go**, given by Yoan in Orca,
[relayed by the gatekeeper](https://github.com/yoanbernabeu/agentic-squad/issues/103#issuecomment-8025135512).

How it works today (checked on `origin/main` at `2ac27c1`, v0.31.0; "run" means observed):

- **Bootstrap.** `install/bootstrap.sh:65` installs `python3 python3-yaml`. Nothing else in it, and
  nothing later in a fresh install (shims, render, apply, update, board, the other `install/`
  scripts) runs Python, except `install/glab-login.sh`. `jq` has been on that same line since the
  kit's first commit (`6fd8a2d`), so every server that has `glab-login.sh` (#76) has `jq`.
- **`glab-login.sh`.** The token goes from the keyboard to `glab`'s stdin through the `printf`
  builtin, and is unset before the checks. Each GitLab answer then goes to `python3` on stdin. The
  checks are advice: the script exits 0 whatever they say.
- **Hand edit of `taken.json`.** The file is one JSON object, `{"<labels>": [<numbers>], ...}`.
  `squad forge` writes it (mode 0600, temporary file then rename), under an exclusive `flock` of
  `claim.lock` (`internal/forge/lock.go`), the same lock the documented `flock` command takes. The
  Python command rewrites the file in place.
- **Binary.** On a kit with no release version, `install/squad-binary.sh` prints
  `no release version for this kit (none): no squad binary installed...` and exits 1; `render.sh`
  then prints `no working squad binary in <kit>/bin` and exits 1 (run). Building from source needs
  Go, which the bootstrap does not install. From a kit at a release tag, writing `.kit-version`
  then running `install/squad-binary.sh` works (run with v0.31.0). The skill's command block
  renders before the text that fetches the binary, so it fails in the order given.
- **Model.** `claude-opus-5-5` in `install/bootstrap.sh:12` and `:27` and in
  `examples/la-douloureuse/.factory/project.yaml:14`; `claude-opus-5-6` in
  `templates/.factory/project.yaml:33`.

## User story

As the owner of a server, I want the install to work without Python, whatever kit I start from, and
to use the template's model, so that a new squad runs at the first try with the defaults I read.

## Acceptance criteria

All tests run without network and without root, in temporary folders, with stubs on `PATH`. "No
Python" means a `PATH` made only of a temporary folder of links to the tools the test needs, with no
`python` or `python3`.

1. **The bootstrap asks for no Python.**
   Given `install/bootstrap.sh`,
   When the test reads the packages of its `apt-get install` lines,
   Then none is `python3`, `python3-yaml` or any other name starting with `python`, and the "System
   packages" line still has `ca-certificates curl git jq unzip gnupg build-essential $EXTRA_APT`.

2. **`glab-login.sh` gives today's results without Python.**
   Given no Python, a stub `glab` whose sign-in works, and the project `grp/proj`,
   When `glab-login.sh` runs with each answer below (the other answer being a good one),
   Then each time it exits 0, stderr is empty, stdout ends with today's
   `✅ GitLab signed in: gitlab.com.` line, and the `⚠️` lines are exactly those of the table, whole
   and in today's words. The table is today's behaviour, run case by case:

   - **U**: `⚠️  Could not read this token's scopes: ...`
   - **L(x)**: `⚠️  This token lacks x: ...`
   - **E(x)**: `⚠️  This token has scopes the squad does not need: x. ...`
   - **P**: `⚠️  This token cannot push to grp/proj, or the check failed: ...`

   | Answer about the token | Lines |
   |---|---|
   | `glab` exits 1, even with a good answer on stdout | U |
   | empty; blanks; `not json`; cut before its last `}` | U |
   | a good answer twice; a good answer followed by ` x` | U |
   | `null`, `[]`, `"api"`, `5`, `{}` | U |
   | `scopes` is `null`, `"api"`, `{"api": 1}`, `["api", 1]` or `["api", null]` | U |
   | `scopes` is `[]`, or `["read_api", "read_repository"]` | L(`api, write_repository`) |
   | `["api"]` / `["write_repository"]` | L(`write_repository`) / L(`api`) |
   | `["api", "write_repository"]`, with or without `read_api` and `read_repository` | none |
   | `["sudo", "api", "read_user", "write_repository", "sudo"]` | E(`sudo, read_user, sudo`) |
   | `["API", "write_repository"]` | L(`api`), then E(`API`) |

   | Answer about the project | Lines |
   |---|---|
   | `glab` exits 1, even with a good answer on stdout | P |
   | empty; `not json`; cut; twice; followed by ` x` | P |
   | `null`, `[]`, `"x"`, `{}` | P |
   | `permissions` is `null`, `[]`, `[1]`, `"x"` or `{}` | P |
   | both accesses `null`; `access_level` missing or `null` | P |
   | the only level is `29`, `0`, `-5`, `"30"`, `true`, `30.0`, `30.5` or `3e1` | P |
   | project `20` and group `50.0` | P |
   | project `30`; project `20` and group `30`; project `null` and group `40` | none |
   | project `40` and group `"x"`; project access `[30]` (a list) and group `40` | none |

   And with neither Python nor `jq`, it still exits 0, with U, P and the `✅` line
   (stderr is not checked there).

3. **The token stays hidden.**
   Given the runs of criterion 2, the typed token `tok_SECRET`, both answers also carrying a field
   `"x": "tok_SECRET"`, and stubs of `glab` and `jq` that record their arguments and environment
   (the `jq` stub then runs the real one),
   When `glab-login.sh` runs, on good answers and on answers that do not parse,
   Then `tok_SECRET` is in no recorded argument or environment and in neither stdout nor stderr,
   and `glab auth login` read exactly `tok_SECRET` on its stdin.

4. **The hand edit of `taken.json` works without Python and never damages the file.**
   Given no Python, and the first command of the entry "A bot stops with `forge: issue-taken:
   cannot read #<n>`" in `docs/troubleshooting.md`, one line starting with
   `flock <home>/claim.lock `, with `<home>` a temporary squad home and `<n>` set to 7,
   When it runs,
   Then:
   - `{"b": [7, 9, 7, 3], "a": [7], "c": []}` becomes, as JSON with its keys in the same order,
     `{"b": [9, 3], "a": [], "c": []}`; exit 0; a mode of 0600 or 0640 is kept;
     `squad forge issue-taken` reads the result;
   - with 7 absent, the queue keeps the same value and mode, and it exits 0;
   - while another process holds `claim.lock`, it waits and the file does not change;
   - on a file that is missing, unreadable (mode 000, test skipped for root), empty, `not json`,
     `null`, `[[7]]`, `{"a": 7}`, `{"a": "7"}` or two JSON objects in a row, and when `jq` is
     missing or writes half its output then exits 5, it exits non-zero, a missing file is not
     created and any other keeps its bytes and mode;
   - in every case the home holds no new file other than `claim.lock`.

5. **The binary comes before the render, and a kit off a release tag stops.**
   Given step 6 of `.claude/skills/install-squad/SKILL.md`, and rows 6.1 to 6.3 of
   `docs/manual-setup.md`,
   When the test reads them,
   Then:
   - neither the skill nor row 6.1b contains `python`, in any case, or tells the reader to skip the
     binary;
   - in the skill, one `sh` block holds, in this order, the `git archive` command that ships the
     kit, the command that writes `~/agentic-squad/.kit-version` and runs
     `~/agentic-squad/install/squad-binary.sh`, and the `squad/render.sh` command; no `render.sh`
     command comes earlier in the step. In the manual, 6.1b stays between 6.1 and 6.3;
   - in the skill, `git describe --tags --exact-match HEAD` comes before that block. Both files say
     that when it prints no `vX.Y.Z`, the install **stops** before anything is shipped, because only
     a release has a binary for the server, and give the way out: check out the latest release with
     `git checkout "$(git describe --tags --abbrev=0)"`, then start the step again;
   - both say to stop when `squad-binary.sh` exits non-zero.

6. **One default model, and a check that it stays so.**
   Given `model:` in `templates/.factory/project.yaml`,
   When the check compares it with `SQUAD_MODEL`'s default in `install/bootstrap.sh`, the default
   given in that script's header comment, and `model:` in
   `examples/la-douloureuse/.factory/project.yaml`,
   Then all are equal (today `claude-opus-5-6`). On a temporary copy where one of the four is
   changed, in turn, the same check fails and names the file and both values. A value that cannot
   be found is a failure, not a pass.

7. **Owners are told.**
   Given `CHANGELOG.md`, `README.md` and `docs/manual-setup.md`,
   When the test reads them,
   Then:
   - one changelog section holds an entry linking
     `https://github.com/yoanbernabeu/agentic-squad/issues/103`, and says that new servers no longer
     get `python3` and `python3-yaml` from the bootstrap; that Python stays on servers already
     installed; that `EXTRA_APT="python3"` brings it for a project that needs it; that
     `glab-install.sh`, run again, puts the new `glab-login.sh` in place; and that a bootstrap run
     again without `SQUAD_MODEL` sets the server's default model to `claude-opus-5-6`;
   - section 3 of `docs/manual-setup.md` says the bootstrap installs no Python, names
     `EXTRA_APT="python3"`, and says a server already installed keeps its own;
   - `README.md` no longer limits "No Python is needed on the server" to a GitHub squad.

## Out of scope

- `squad/render.py` and `squad/forge.py`; removing Python from installed servers; Python in the
  tests, CI and image scripts; any change to what `glab-login.sh` checks.
- Answers GitLab does not send, where `jq` and Python may differ: a byte order mark, invalid UTF-8,
  a lone surrogate or a NUL escape in a scope, a level beyond 64 bits. The script must still exit 0.
- Building the binary from source as an install path. `docs/troubleshooting.md` ("The kit or a squad
  has no squad binary") already names it, without saying that the server has no Go.
- An earlier stop: the skill's step 2 still validates the profile of an untagged kit with the latest
  release's binary.
- `site/src/pages/index.astro:16` still gives the kit's languages as Shell and Python.
- The other `python` hits of the repo stay: `internal/` comments and packages that describe the
  Python the Go code reproduces, contributor docs, the tests' tools, and past specs and changelog
  entries.

## Existing checks changed

- `internal/guardrails/meta_test.go`, `TestFilesSha256PinsBootstrap` and `TestFilesSha256Controls`
  (pin from #38, manifest and controls from #63, moved to Go by #59), with
  `tests/fixtures/files.sha256`: the script changes on purpose (criteria 1 and 6), so its hash and
  the prefix `df35f38a` do too.
- `internal/guardrails/meta_test.go`, `TestNoTestHoldsAPinnedHash` (#63, moved to Go by #59): its
  pattern names the old prefix; it takes the new one.
- `internal/install/install_test.go`, `TestRuleGlabLoginSignsInAndOnlyAdvises` (#76, moved to Go by
  #59): it stops when `python3` is missing, because the script needed it. That becomes `jq`
  (criterion 2). Its other expectations stay.
- `internal/cli/rules_test.go`, `TestRuleTheDocumentedHandEditOfTheQueueHoldsClaimLock` (#41
  criterion 28, moved to Go by #59): it compares the file byte for byte with Python's spacing
  (`[9], "x"`). `jq` writes the same JSON without those spaces, so it compares values and key order
  (criterion 4). Its lock, mode and `issue-taken` checks stay.

No other check changes: none reads the skill, `docs/manual-setup.md`, the README or the example
profile's model.

## Technical impact

- `install/bootstrap.sh` (dev): **three lines and nothing else**: `claude-opus-5-5` becomes
  `claude-opus-5-6` on lines 12 and 27, and `python3 python3-yaml ` goes from line 65. The file's
  sha256 is then `f5c96722707684d53cfb72c8cc5b440b5fafbb98cb151882c20b14c5e67fe17e`, if the base
  is still `df35f38a...`.
- `install/glab-login.sh` (dev): `jq` in place of both `python3` calls, the answer on its stdin and
  its own errors silenced. A trial version passed every case of criterion 2 with `jq` 1.7. The traps: `jq`
  accepts empty input and several documents in a row, so the input must be read whole (`-s`) and
  counted; and a number's written form tells `30` from `30.0`.
- `docs/troubleshooting.md` (dev): the command and the sentence after it. This one passed the
  cases of criterion 4 when tried by hand, and also keeps the file's owner:

  ```sh
  flock <home>/claim.lock bash -c 't=$(mktemp "$1.XXXXXX") && jq -ces --argjson n "$2" "if length == 1 and (.[0] | type) == \"object\" and all(.[0][]; type == \"array\") then .[0] | map_values(map(select(. != \$n))) else error(\"not a valid queue\") end" "$1" > "$t" && chmod --reference="$1" "$t" && chown --reference="$1" "$t" && mv -f "$t" "$1" || { rm -f "$t"; exit 1; }' _ <home>/taken.json <n>
  ```

- `.claude/skills/install-squad/SKILL.md`, `docs/manual-setup.md`, `README.md` (dev): criteria 5
  and 7.
- `examples/la-douloureuse/.factory/project.yaml` (dev): one line.
- `CHANGELOG.md` (dev): the entry, under `## [Unreleased]`.
- `CONTRIBUTING.md` (dev): `jq` added to the tools the tests need.
- Tests: criteria 1 to 7, and the four bullets above. The model check is a Go test, so CI's
  `go test ./...` runs it. `jq` comes with the `ubuntu-24.04` runner: `ci.yml` does not change.
- Stored data: the format of `taken.json` does not change. Dependencies: none added, two system
  packages removed.
- Estimated size outside the tests lane: about 150 lines added or removed.

## Risks

- **self-change**: applies, `install/` and `.claude/skills/` change. A human reads the diff.
- **security**: applies, `glab-login.sh` handles a secret. How the token travels does not change,
  and criterion 3 holds it.
- **new-dependency**: does not apply. `jq` is already installed on every server, and the bootstrap
  already runs it.
- **user-data**: does not apply. No format changes, and criterion 4 makes the hand edit safer than
  today's in-place write.
- **guard-violation**, and the order of commits: the hash pin is in the tests lane and the script in
  dev's. As the script's new bytes are fixed above, tests can write the new hash first; the pin
  checks then fail until dev's commit, like the other new tests. If the script ends up with other
  bytes, or `main` changes it meanwhile, tests must refresh the pin after dev, with the steps of
  `tests/fixtures/SNAPSHOTS.md`. Dev never edits it.
- **release**: applies as usual before the merge and the tag.
- A project that relied on the bootstrap's Python (native Node.js modules built by `node-gyp`, for
  example) may miss it on a new, minimal server: `EXTRA_APT="python3"`, told in criterion 7.
- An owner who runs the bootstrap again without `SQUAD_MODEL` gets the new default model. The script
  already overwrote the setting; only the value changes.
- No other rule applies: **open-questions** (none), **large-diff** (about 150 lines),
  **untrusted-instructions** (the issue is the owner's and gives agents no order).

## Open questions

None.
