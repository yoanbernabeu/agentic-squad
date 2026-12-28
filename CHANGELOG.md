# Changelog

Notable changes to agentic-squad. The kit follows [semantic versioning](https://semver.org/)
from its first release.

## [Unreleased]

### Added
- `squad forge --help` lists every verb of the forge helper with its arguments, and each usage error points
  to it. ([#133](https://github.com/yoanbernabeu/agentic-squad/issues/133))

### Fixed
- The docs, the policy template and the messages say what the kit does today. A stuck topic can be unlocked
  by hand on GitLab too, with the command given, and GitLab is named wherever it is supported. Also explained:
  the settings read only at install, updating from a fork or a given version, the web board's address, and
  the risk of `owner_may_skip_tests`. The rules of `FLOW.md` are numbered in order.
  ([#133](https://github.com/yoanbernabeu/agentic-squad/issues/133))

## [0.42.0] - 2026-12-27

### Changed
- A question in Orca now holds what you need to decide, without opening the forge. All ten bots ask in the
  same eight parts: the question, the problem, what changes, the risk, what was checked, the
  recommendation, the effect of each choice, and the links. When your Go approves commands, the question
  holds them all, word for word. A bot that cannot explain a change does not recommend Go. The comments on
  the forge do not change. Ask the foreman to "update", then "sync".
  See [where you come in](docs/how-it-works.md#where-you-come-in).
  ([#135](https://github.com/yoanbernabeu/agentic-squad/issues/135))

## [0.41.0] - 2026-12-27

### Changed
- The bootstrap installs the latest stable Orca on a new server, checked against the digest GitHub
  publishes, instead of a version fixed in the script. Running it again never changes an Orca that is
  already installed, wherever its service runs it from: only `ORCA_VERSION=x.y.z` does. It installs that
  exact version, and refuses an older one. A failed download or check leaves the installed Orca as it was.
  ([#131](https://github.com/yoanbernabeu/agentic-squad/issues/131))

### Notes
- **To do once:** a server on Orca 1.4.308 needs one manual upgrade, because that version cannot be
  updated from the Orca app. While no bot is working, run `ORCA_VERSION=x.y.z bash bootstrap.sh` with the
  other options of the first run. See [the manual](docs/manual-setup.md#which-orca-the-server-runs).
  ([#131](https://github.com/yoanbernabeu/agentic-squad/issues/131))

## [0.40.0] - 2026-12-26

### Fixed
- You are no longer asked twice to release the same large diff. When your release Go covered `large-diff`
  and only `main` came in since, that Go now holds even if the line count moved, and the gatekeeper's
  comment gives both counts. It still asks you when the topic's own changes differ, or when your Go did
  not cover `large-diff`. ([#127](https://github.com/yoanbernabeu/agentic-squad/issues/127))

## [0.39.1] - 2026-12-25

### Fixed
- A bot that asks for its topic with the wrong labels is now told so, instead of hearing that nothing was
  taken and leaving the topic locked for hours. `squad forge issue-taken` exits 5 and gives the command
  to run for each list a topic was taken under, on GitHub and GitLab. The bots' instructions say to ask
  again once with their own labels, and never to claim another topic instead.
  ([#126](https://github.com/yoanbernabeu/agentic-squad/issues/126))

## [0.39.0] - 2026-12-25

### Added
- A topic with nothing to test can go straight to dev. With `owner_may_skip_tests: true` on the policy's
  `product-go-no-go` rule, a spec may declare the CI check or the command that checks each criterion
  instead of a new test. The gatekeeper always asks you first, with the whole list, and your Go holds for
  that exact text. Dev, then review, run every check, and a change that needs a test after all goes back
  to tests. Off by default. See [the policy](docs/configuration.md#skipping-new-tests).
  ([#123](https://github.com/yoanbernabeu/agentic-squad/issues/123))
- `squad forge cr-declared-checks` reads these checks, your Go and the state of the CI checks, on GitHub
  and GitLab. ([#123](https://github.com/yoanbernabeu/agentic-squad/issues/123))

## [0.38.1] - 2026-12-25

### Fixed
- The website build no longer uses `domutils` 3.2.2, which had 6 known vulnerabilities (2 high, 4 moderate).
  The built website is unchanged. ([#122](https://github.com/yoanbernabeu/agentic-squad/issues/122))

## [0.38.0] - 2026-12-24

### Added
- A dispute between bots no longer always waits for you. With `arbitrate: true` on the policy's
  `disagreement` or `dev-attempts` rule, the gatekeeper settles a dispute among tests, dev and review
  once, within the spec you approved, or passes it to you when the spec does not hold the answer.
  At most two per topic, never twice on the same criterion, and never on security, user data, a new
  dependency or the other rules that stay yours. The release question lists every decision. Off by
  default. See [the policy](docs/configuration.md#settling-disputes-between-bots).
  ([#115](https://github.com/yoanbernabeu/agentic-squad/issues/115))
- `squad forge issue-arbitrations` lists a topic's arbitrations and says whether a new one is allowed,
  on GitHub and GitLab. ([#115](https://github.com/yoanbernabeu/agentic-squad/issues/115))

## [0.37.0] - 2026-12-24

### Added
- A protected file that your approved spec plans, such as a CI workflow, no longer stops the topic
  several times. With `planned_protected_changes: true` on the policy's `guard-violation` rule, the spec
  declares the file, you say Go to it at the spec gate, dev gives you the command that pushes it once,
  and your release Go is then enough to merge when that file is the only red. Every other red guard
  still stops the topic, and where your repo requires the guard's check, you still merge. Off by
  default. See [the policy](docs/configuration.md#a-planned-change-in-a-protected-path).
  ([#116](https://github.com/yoanbernabeu/agentic-squad/issues/116))
- `squad forge cr-protected` checks the protected files a topic's spec declares: their content, every
  commit of the branch, and the checks, on GitHub and GitLab.
  ([#116](https://github.com/yoanbernabeu/agentic-squad/issues/116))

## [0.36.0] - 2026-12-24

### Added
- You can decide on the reviewed spec instead of the brief. With `decide_on_spec: true` on the
  policy's `product-go-no-go` rule, the PO sends the topics you opened yourself to spec without asking,
  and the gatekeeper always asks you at the spec gate, before any test or code is written. Your Go
  holds for the exact spec you were shown. Off by default; topics opened before you turn it on are
  still asked about at intake. See
  [the policy](docs/configuration.md#deciding-on-the-spec).
  ([#114](https://github.com/yoanbernabeu/agentic-squad/issues/114))
- `squad forge issue-opened-by-owner` says whether the owner opened a topic in person, on GitHub and
  GitLab. ([#114](https://github.com/yoanbernabeu/agentic-squad/issues/114))

### Changed
- Every issue the bots open carries a hidden line in its body, `<!-- factory:opened-by-bot -->`, with
  the option on or off, and an edit of the body by a bot keeps it. On GitHub, a body file that cannot
  be read, or is not UTF-8, now stops `issue-create` and `issue-body` before any call, as on GitLab.
  ([#114](https://github.com/yoanbernabeu/agentic-squad/issues/114))

## [0.35.0] - 2026-12-24

### Changed
- Your release Go holds when the topic's changelog entry is unchanged and only its surroundings
  moved, for example because another topic shipped first: you are no longer asked again for it. It
  works for a `CHANGELOG.md` at the root of the repo with `## [Unreleased]` and `## [x.y.z]`
  headings; any other changelog is compared as before. You are asked again when the entry changed,
  or when it landed under a version already released. See [review](docs/bots/review.md#what-it-does).
  ([#111](https://github.com/yoanbernabeu/agentic-squad/issues/111))

## [0.34.1] - 2026-12-24

### Fixed
- With `release.merge: rebase`, release merges a topic whose branch was updated from `main`. GitHub
  cannot rebase such a branch, so release asked you to merge it by hand. It now merges it with a
  merge commit, and the comment on the topic says so. The repo must allow merge commits.
  ([#110](https://github.com/yoanbernabeu/agentic-squad/issues/110))

### Changed
- Release merges the commit you approved and nothing else, on GitHub and GitLab: if the branch
  moved, the forge merges nothing.
  ([#110](https://github.com/yoanbernabeu/agentic-squad/issues/110))
- When the forge refuses a merge, release tells you the reason read from the forge (a repo setting,
  for example), or says that it is not known. It no longer offers to retry.
  ([#110](https://github.com/yoanbernabeu/agentic-squad/issues/110))
- On GitLab, release no longer rebases the branch before the merge, which could replace the approved
  commit. The project's own merge method decides whether a merge commit is made.
  ([#110](https://github.com/yoanbernabeu/agentic-squad/issues/110))

### Notes
- The foreman's "update" brings both parts of this change: the `squad` binary and release's
  instructions. A release that runs between the two merges nothing and asks you: run "update" again
  if it stopped halfway, then answer Go.

## [0.34.0] - 2026-12-24

### Added
- "Go, after #47" (or "after #47 and #50"), answered to a bot in Orca, is recorded on the topic as
  a dependency: your Go is relayed at once, and the topic starts by itself after they ship. Any
  other condition is asked again. See
  [Topics that depend on other topics](docs/how-it-works.md#topics-that-depend-on-other-topics).
  ([#108](https://github.com/yoanbernabeu/agentic-squad/issues/108))
- The gatekeeper's new automation, "Waiting topics", looks every 15 minutes for blocked topics that
  can move on, on GitHub and GitLab. No session starts when there is nothing to do.
  ([#108](https://github.com/yoanbernabeu/agentic-squad/issues/108))

### Changed
- A blocked topic with a dependency that cannot be found is no longer unblocked by itself: the
  squad asks you whether it should go on without it, as for one closed as not planned.
  ([#108](https://github.com/yoanbernabeu/agentic-squad/issues/108))

### Upgrading
- The foreman's "update" creates the "Waiting topics" automation: there is nothing to do by hand.

## [0.33.0] - 2026-12-24

### Added
- The Orca panel (`orca-board`, Orca's right sidebar) works for a squad whose project is on GitLab,
  on gitlab.com or on a self-hosted instance: paste the project's address in the panel. It reads the
  project through the owner's own `glab`, signed in on your computer, and shows it when the `forge`
  key of `.factory/project.yaml` names the same instance. The status bar, the notifications and the
  bring-in buttons work too. Nothing changes for a GitHub squad. Update the plugin with
  `orca plugin update local.squad-board` (0.4.0). The panel is still experimental. It has not yet
  been run on a real GitLab project with a real `glab` inside Orca, so check it by hand before the
  next release. See [Squad board, On GitLab](docs/squad-board.md#on-gitlab).
  ([#104](https://github.com/yoanbernabeu/agentic-squad/issues/104),
  [PR #107](https://github.com/yoanbernabeu/agentic-squad/pull/107))

## [0.32.2] - 2026-12-24

### Security
- `factory-guard` reads an empty `paths.specs` (`specs: ""`) as the default `specs/`, as render
  always did. Before, it put every path in the spec lane: the spec bot could change any file, and
  the dev bot none. `update` does not change the guard already in your repo: copy
  `templates/.github/workflows/factory-guard.yml` into its `.github/workflows/` (on GitLab,
  `templates/.gitlab/factory-guard.gitlab-ci.yml` into `.gitlab/`).
  ([#102](https://github.com/yoanbernabeu/agentic-squad/issues/102))

## [0.32.1] - 2026-12-24

### Changed
- The install needs no Python: new servers no longer get `python3` and `python3-yaml` from the
  bootstrap. If your project needs Python (native Node.js modules built by `node-gyp`, for
  example), run the bootstrap with `EXTRA_APT="python3"`. `glab-login.sh` checks the token with
  `jq`, with the same advice as before.
  ([#103](https://github.com/yoanbernabeu/agentic-squad/issues/103))
- The bootstrap's default model is the profile template's, `claude-opus-5-6` (it was
  `claude-opus-5-5`).
  ([#103](https://github.com/yoanbernabeu/agentic-squad/issues/103))

### Fixed
- The install skill and the manual setup fetch the `squad` binary before the render, and stop
  before anything is shipped when the kit is not on a release: only a release has a binary for the
  server.
  ([#103](https://github.com/yoanbernabeu/agentic-squad/issues/103))
- The hand edit of `taken.json` in the
  [troubleshooting guide](docs/troubleshooting.md) works without Python, and leaves the file as it
  was when anything goes wrong.
  ([#103](https://github.com/yoanbernabeu/agentic-squad/issues/103))

### Upgrading
- Python stays on servers already installed: nothing removes it.
- On a GitLab squad, run `glab-install.sh` again, as root, from the updated kit: it puts the new
  `glab-login.sh` in place in the `orca` user's home.
- Running the bootstrap again without `SQUAD_MODEL` sets the server's default model to
  `claude-opus-5-6`. Pass `SQUAD_MODEL=<model>` to keep another one.

## [0.32.0] - 2026-12-24

### Added
- The squad's web board works on GitLab, on gitlab.com or on a self-hosted instance: the same
  `squad/board-web.sh install`, read-only, with the server's `glab` and the squad's `forge.json`,
  and nothing more to set. The Orca panel still reads GitHub only. Nothing changes for a GitHub
  squad, except that `board-web.sh` now stops on a `forge.json` it cannot use, and leaves the
  installed board as it was. See [On GitLab](docs/squad-board.md#on-gitlab).
  ([#47](https://github.com/yoanbernabeu/agentic-squad/issues/47))

## [0.31.0] - 2026-12-24

### Added
- `squad/update.sh check` prints the link to the new version's release notes when an update is
  available. There is no link when the new kit has no release version (`vX.Y.Z`) or `KIT_SOURCE`
  is not a GitHub `owner/repo`.
  ([#99](https://github.com/yoanbernabeu/agentic-squad/issues/99))

## [0.30.0] - 2026-12-24

### Added
- `paths.tests` takes a list of folders and patterns, for tests that live next to the code, such
  as Go's `_test.go` files: `[tests/, "**/*_test.go"]`. An item ending in `/` is a folder; any
  other item is matched on the whole path, `*` and `?` within one folder name, a `**` folder
  spanning any number of folders. The tests bot may change only what the list takes, the dev bot
  none of it, and `factory-guard` holds both to it. A string reads as before, and a profile with
  one renders byte for byte as before. A list that is empty, holds anything but text, or a pattern
  the guard cannot use stops the render and fails every PR's guard check: a mistake never opens a
  lane. See [Tests next to the code](docs/configuration.md#tests-next-to-the-code).
  ([#59](https://github.com/yoanbernabeu/agentic-squad/issues/59))

### Changed
- The `squad` binary is the kit's only implementation: step 3, the last, of the Go port.
  ([#59](https://github.com/yoanbernabeu/agentic-squad/issues/59))
  - The bots call `<home>/bin/squad forge <verb>`, by its path (no `PATH` needed), instead of
    `python3 <home>/forge.py <verb>`: same verbs, outputs and exit codes.
  - `squad/render.sh`, `apply.sh`, `agents.sh`, `update.sh` and `board-web.sh` are shims over
    `<kit>/bin/squad`, kept for the paths the docs, the foreman and older kits call. Without a
    working binary they print one message and exit 1: there is no Python or shell fallback any
    more.
  - `update` fetches the new kit's binary (checked against its release's `SHA256SUMS`) before its
    check, and checks with it. It refuses a new kit it cannot get a binary for, with nothing
    changed: a release whose binaries are not attached yet, an unsupported platform, a failed
    download, an archive that does not match, or a `KIT_FROM` folder with no release version.
  - `install/squad-binary.sh` exits 1 when it installs nothing (it used to exit 0 and leave the
    kit on Python), and never removes a binary already there.

### Removed
- `squad/forge_gitlab.py`, `comments.py`, `deps.py`, `owner.py` and `split.py`, the Python code of
  `forge.py` and `render.py` (now small shims), the shell code of the scripts above, and the
  switches `SQUAD_FORGE_PYTHON`, `SQUAD_RENDER_PYTHON`, `SQUAD_APPLY_SHELL`, `SQUAD_AGENTS_SHELL`,
  `SQUAD_UPDATE_SHELL` and `SQUAD_BOARD_WEB_SHELL`.
- The bash test suite (`tests/test.sh` and its sections) and `scripts/forge-parity.sh`: the kit's
  tests are Go, `go test ./...`.

### Security
- `factory-guard` matches each path as git stores it, not as git quotes it for display. Before, a
  file whose name has an accented letter, a quote or a newline (`tests/café.sh`) did not start
  with the tests folder once quoted: the dev bot could change it, and the tests bot could not.
- `factory-guard` reads an empty `paths.tests` (`tests: ""`) as the default `tests/`, as render
  always did. Before, it put every path in the tests lane, so the tests bot could change the code.
- `factory-guard` fails when the base branch's `.factory/project.yaml` does not parse, or when
  `paths.tests` is a mapping, instead of reading the lanes from what it got.

### Upgrading
- **Copy the new `templates/.github/workflows/factory-guard.yml` into your repo's
  `.github/workflows/` (on GitLab, `templates/.gitlab/factory-guard.gitlab-ci.yml` into
  `.gitlab/`), in its own PR, merged before you turn `paths.tests` into a list.** The guard runs
  from your repo, not from the kit: "update" does not change it. A guard from before this release
  reads a list as one folder with a strange name that no path starts with, so the tests bot can
  change nothing and the dev bot may change every test. With a list written as `- item` lines it
  is worse: the old guard's check of the dev bot breaks and lets it change anything, the specs and
  the protected paths included. A repo that keeps a string needs nothing, but the new guard closes
  the holes above.
- A server must run this release before a profile with a list is synced: v0.29.0 renders a list as
  Python's text of the list (`['tests/', '**/*_test.go']`) in every bot's instructions, and its own
  check does not refuse it.
- **Update as usual: `update.sh check`, then `update.sh apply`, then ask each squad's foreman to
  "sync".** Your kit's own `update.sh` runs this release's `squad/render.py`, which installs this
  release's binary (checked) and checks your squads with it, so one update is enough. Tested from
  v0.20.0, v0.27.0, v0.28.0, v0.28.1 and v0.29.0. Kits older than v0.20.0 make the same call, but
  are not tested: if `update.sh` stops there, nothing changed; install this release as in
  [Manual setup](docs/manual-setup.md), step 6, then sync. A kit that has no squad yet gets no
  binary from `update.sh check`: run `~/agentic-squad/install/squad-binary.sh` after `apply`.
- Right after the release is tagged, its binaries take a few minutes to be attached: until then
  `update` refuses it with nothing changed. Run it again later.
- Between the update and the sync, the bots still run the old instructions and the old Python
  helper of their home: nothing changes for them. The sync renders the new instructions, copies
  the binary into each home, and turns `<home>/forge.py` into a shim over `<home>/bin/squad forge`,
  so a live session that still holds the old command keeps working. The old helper files of a
  home (`comments.py`, `deps.py`, `forge_gitlab.py`, `owner.py`, `split.py`) stay; they are no
  longer used, and you may delete them after the sync.
- **Python.** The kit no longer needs PyYAML on the server, and no longer needs Python for a
  GitHub squad once no live bot session holds the old command (restart the bots after the sync,
  or wait for their sessions to end). `python3` still runs `<home>/forge.py` for such sessions,
  `squad/render.py` when an older kit updates to this one, and `install/glab-login.sh` (it reads
  the GitLab token's scopes): keep it on GitLab servers. The hand edit of `taken.json` in
  [troubleshooting](docs/troubleshooting.md) uses it too. `install/bootstrap.sh` is unchanged and
  still installs `python3` and `python3-yaml`.
- **Your repo's own files.** A script, CI job or doc of your repo that calls `forge.py`,
  `comments.py`, `deps.py`, `owner.py`, `split.py` or `render.py`, or sets one of the removed
  switches, must change: `<home>/bin/squad forge <verb>` takes the same arguments as
  `forge.py <verb>` (and `squad forge comments` those of `comments.py`), and
  `<kit>/bin/squad render --project <clone> --out <dir>` replaces `render.py`. This removal changes
  nothing in `factory-guard`.
- `KIT_FROM=<folder>` updates need `KIT_VERSION=<vX.Y.Z>`, the release that folder holds: the new
  binary comes from that release.

## [0.29.0] - 2026-12-23

### Added
- The `squad` binary now runs the squad's own commands, not only the forge helper: step 2 of the
  Go port. ([#59](https://github.com/yoanbernabeu/agentic-squad/issues/59))
  - `squad render` does what `render.sh` and `render.py` do. A comparison with `render.py` on 93
    profiles, valid and invalid, gave the same output files, byte for byte, and the same messages.
    ([#90](https://github.com/yoanbernabeu/agentic-squad/pull/90))
  - `squad apply`, `squad agents check|drift` and `squad update [check|apply]` do what `apply.sh`,
    `agents.sh` and `update.sh` do (87 of 87 cases identical against the scripts).
    ([#91](https://github.com/yoanbernabeu/agentic-squad/pull/91))
  - `squad board-web install|refresh|status|remove` does what `board-web.sh` does. The board stays
    read-only and listens on the server's Tailscale address only.
    ([#92](https://github.com/yoanbernabeu/agentic-squad/pull/92))
- Each script hands over to the binary: `render.sh`, `render.py`, `apply.sh`, `agents.sh`,
  `update.sh` and `board-web.sh`, as `forge.py` already did. Your commands do not change.

### Changed
- `squad update apply` replaces the kit and its binary while that binary runs: the installed kit
  is moved whole to `<kit>.bak-<date>` and the new one put in its place, so the running binary is
  never written over. It downloads the release with its own HTTP client instead of `curl`, and
  refuses an archive member that would land outside the new kit.
  ([#91](https://github.com/yoanbernabeu/agentic-squad/pull/91))
- The kit's own tests: the bash checks that the Go tests now cover, the frozen copies of past
  renders and the two full replays of the suite are gone, so CI is much faster.
  Nothing changes for your squad.
  ([#89](https://github.com/yoanbernabeu/agentic-squad/pull/89),
  [#90](https://github.com/yoanbernabeu/agentic-squad/pull/90),
  [#91](https://github.com/yoanbernabeu/agentic-squad/pull/91),
  [#92](https://github.com/yoanbernabeu/agentic-squad/pull/92),
  [#93](https://github.com/yoanbernabeu/agentic-squad/pull/93))
- This repo's own squad runs its po on the default model, so it writes to the owner in
  `owner_language`. The templates are unchanged: new squads keep po on `claude-haiku-5-5`.
  ([#88](https://github.com/yoanbernabeu/agentic-squad/pull/88))

### Notes
- #88 to #91 were already in v0.28.1, whose notes only named #86: they are announced here.
- Upgrading from v0.28.x: run "update" then "sync", nothing else to do. Its `update.sh` fetches
  the new binary.
- Upgrading from v0.27.0 or older: run "update", then once
  `~/agentic-squad/install/squad-binary.sh` as the server user, then sync.
- Every script hands over to the binary when it is there and has the command, and runs its own
  code when the binary is missing or too old (from a release that does not have that command).
  To force the old code, set any of `SQUAD_FORGE_PYTHON=1`, `SQUAD_RENDER_PYTHON=1`,
  `SQUAD_APPLY_SHELL=1`, `SQUAD_AGENTS_SHELL=1`, `SQUAD_UPDATE_SHELL=1` or
  `SQUAD_BOARD_WEB_SHELL=1`.
- Small differences, on purpose:
  - A `project.yaml` that does not parse at all gives a one-line error,
    `render: <file> does not parse: <reason>`, instead of a Python traceback (exit 1 both).
  - `update` lists the files of each section in byte order. `update.sh` sorted them in the
    server's locale; under `C` / `C.UTF-8` (Ubuntu's server default) that is the same order. Only
    the order of lines inside a section can change, never which lines are listed.
  - `board-web` words a few errors differently: a one-line message instead of a Python
    traceback when `project.yaml` is not a mapping, its own line instead of bash's when
    `systemctl` or `orca-board/` is missing, and no bash `integer expression expected` line when
    Node.js prints no version number. Exit codes and files are the same.
- The old code (`forge.py`, `render.py` and the scripts' own code) goes in a later release.

## [0.28.1] - 2026-12-23

### Fixed
- `install/squad-binary.sh` is executable, so the documented command runs as written. If you got
  `Permission denied` from it after updating to v0.28.0, update the kit, run
  `~/agentic-squad/install/squad-binary.sh` again as the server user, then sync.
  ([#86](https://github.com/yoanbernabeu/agentic-squad/issues/86))

## [0.28.0] - 2026-12-23

### Added
- A `squad` binary, the first step of the Go port: `squad forge <verb>` does what `forge.py`
  does, with the same 33 verbs, flags, outputs and exit codes, on GitHub and GitLab. It still
  runs `gh` and `glab`, so the server's sign-in stays the credential. A contract recorded from
  `forge.py` (1764 cases, both forges) holds it to the same output byte for byte.
  ([#59](https://github.com/yoanbernabeu/agentic-squad/issues/59),
  [#81](https://github.com/yoanbernabeu/agentic-squad/pull/81),
  [#82](https://github.com/yoanbernabeu/agentic-squad/pull/82))
- Each release now ships the binary for Linux and macOS, amd64 and arm64
  (`squad_<version>_<os>_<arch>.tar.gz`, with `SHA256SUMS`). `install/squad-binary.sh` fetches the
  one for your server, checks it against `SHA256SUMS` and installs it in the kit's `bin/`; sync
  copies it into the squad's home. `squad version` prints its version.
  ([#83](https://github.com/yoanbernabeu/agentic-squad/pull/83))
- `forge.py` hands over to the binary when it is there: the bots' commands do not change. It
  falls back to Python when the binary is missing or cannot start, or when `SQUAD_FORGE_PYTHON=1`
  is set.

### Changed
- Cheaper, faster squads by default (for new installs, through the templates).
  ([#84](https://github.com/yoanbernabeu/agentic-squad/pull/84))
  - **A model per role.** The template's `project.yaml` sets `roles`: spec, tests and dev keep
    `model` (Opus); spec-review and review run `claude-sonnet-5-5`; the gatekeeper, po, discovery
    and release run `claude-haiku-5-5`. Delete the `roles:` block (or one entry) to keep one
    model.
  - **Test discipline.** Bots run the project's test command in full once per hand-off, never a
    second time in a fresh clone, run only the affected part while iterating, and keep a
    parallel-jobs limit set in `commands.test` (for example `TEST_JOBS=3`).
  - **Fewer escalations, same safety.** In the default policy, `large-diff` no longer counts the
    tests folder, `dev-attempts` allows 5 attempts, and several rules at one checkpoint make one
    question. A rule you already approved on a topic is not asked again unless what it covers
    changed. The release Go and the guard, security and data rules are unchanged.
  - **Topic state.** Each role leaves a short "Topic state" comment at hand-over; the next one
    reads it, and what follows it, instead of the whole thread.
  - **Small topics.** po treats a change of clearly more than about 500 lines outside the tests
    as a large topic, to be split, and spec keeps each topic to the smallest piece that ships.
- The template's default model is `claude-opus-5-6`.
  ([#85](https://github.com/yoanbernabeu/agentic-squad/pull/85))

### Notes
- Upgrading: run "update" then "sync" as usual. On a server updated from v0.27.0 or older, the
  update runs the old `update.sh`, which does not fetch the binary: once, after the update, run
  `~/agentic-squad/install/squad-binary.sh` as the server user, then sync. Later updates fetch
  it themselves. Without the binary, everything keeps running on Python.
- To force Python, set `SQUAD_FORGE_PYTHON=1`.
- The new defaults apply to new installs (the templates). Your `.factory/` is yours: to adopt
  them, copy the `roles:` block of `templates/.factory/project.yaml` and the changes you want
  from `templates/.factory/policy.yaml` into your own `.factory/`, then sync. The role
  instructions (test discipline, topic state, small topics) come with the update.
- `install/bootstrap.sh` still defaults `SQUAD_MODEL` to `claude-opus-5-5`.

## [0.27.0] - 2026-12-23

### Added
- Several release Go at once no longer make every other PR conflict and come back to you. When
  you give a release Go, the gatekeeper records the commit you approved, on the issue and on the
  PR ("Release Go recorded"). Release then ships one topic at a time, in the order of your Go,
  and starts the next only once the previous one is merged and released. A topic whose turn has
  not come says which topic it is waiting for. A topic waiting for you (`factory:needs-human`)
  leaves the queue and comes back at its earlier Go time once you answer.
  ([#77](https://github.com/yoanbernabeu/agentic-squad/issues/77))
- A topic behind `main`, or whose head is no longer the commit you approved, goes back to dev
  for the update from main (the same update as during development) instead of to you. It then
  goes through CI, review and the gate again.
- Your Go holds when only `main` came in. Review runs a mechanical comparison of the topic's own
  diff, before and after the update, file by file, and posts it on the PR ("Release Go check").
  When every file of the topic is the same and CI is green, the gatekeeper keeps your Go
  ("Release Go holds", on the PR and the issue) and the topic goes back to release on its own.
  Otherwise you are asked for a new Go, naming what differs: the files that changed, a commit
  no check names, an approved commit no longer in the branch, or CI not green. A conflict
  resolved in the topic's code, a code fix, or a fixture re-frozen during the update counts as
  a change and needs a new Go.
- New forge helper verb `release-queue`: lists the topics with a recorded release Go, in the
  order of the Go. Works the same on GitHub and GitLab.

### Notes
- Nothing is merged while CI is not green, and what needs you does not change: a conflict in a
  spec or a protected path, a changed check, the 2 hand-off limit of the update, and every rule
  of your policy still come to you.
- A release Go given before this version is released as before, outside the queue.
- Upgrading: run "update" as usual. No new label, and nothing to change in `.factory/`.

## [0.26.0] - 2026-12-23

### Added
- Large topics are split. When a topic is a whole feature (size L: more than 5 success items, 3
  or more independent parts, or the instructions of 4 or more bots), the PO proposes a split
  into 3 to 5 ordered sub-topics and asks you **one** Go for all of them. On your Go, the forge
  helper creates the sub-topics from exactly the plan you saw, with their order, and each one
  goes through spec, tests, dev, review and every rule of your policy on its own, without a Go
  of its own. Every piece but the last is merged inactive and released without a version; the
  last piece ships the whole feature in one release. Works the same on GitHub and GitLab: the
  links between the topics are plain text, no sub-issue or linked-item feature is used. See
  docs/bots/po.md. ([#67](https://github.com/yoanbernabeu/agentic-squad/issues/67))
- New forge helper verbs `split-check` (checks a split plan and prints its hash), `issue-split`
  (creates the sub-topics of an approved plan; a re-run completes a split and never creates a
  sub-topic twice) and `issue-part` (says whether an issue is a piece of a split topic), and a
  new label `factory:split` for the topic that was split.

### Notes
- Upgrading: run "update" then "sync" as usual (sync creates the `factory:split` label). Your
  `.factory/policy.yaml` is yours: copy the new comment of `templates/.factory/policy.yaml`, the
  line right after the `why` of `product-go-no-go`, into your `.factory/policy.yaml`. It
  documents that a sub-topic created from a split plan you approved needs no Go of its own; it
  changes no rule.

## [0.25.0] - 2026-12-21

### Added
- You can now install a squad on a GitLab project, on gitlab.com or on a self-hosted instance
  (`https://<host>[:<port>][/<path>]`). The install skill asks **GitHub or GitLab**; for GitLab it
  asks the instance URL and writes `forge: {type: gitlab, url: ...}` to your profile.
  ([#76](https://github.com/yoanbernabeu/agentic-squad/issues/76))
- On GitLab, the server gets a pinned `glab` (`install/glab-install.sh`, checked by sha256) and
  signs it in for your instance (`install/glab-login.sh`). The token is typed on the server and
  read from standard input only, never shown or stored in the repo; the glab config is kept 0600.
- The bots log in with the smallest token that works: a project access token where the instance
  offers one (self-managed GitLab, gitlab.com Premium or Ultimate), or on gitlab.com Free the
  personal access token of a bot account that is a Developer member of the project only. Either
  way: role Developer, scopes `api` and `write_repository`, an expiry date.
- GitLab issue templates (`templates/.gitlab/issue_templates/`), and the install tells you how to
  add the guard: `.gitlab/factory-guard.gitlab-ci.yml`, its include in `.gitlab-ci.yml`, and the
  protected paths `.github/`, `.factory/`, `.gitlab/` and `.gitlab-ci.yml`.
- The README, docs/quick-start.md, docs/manual-setup.md ("On GitLab") and docs/configuration.md
  cover the GitLab setup, self-hosted included, and what differs from GitHub.

### Notes
- Nothing changes on GitHub: answer "GitHub" and the install is the same as before.
- On GitLab, the squad board is not available yet.
- Upgrading: run "update" as usual. Its report now lists changed `templates/.gitlab/` files in a
  section for GitLab projects.

## [0.24.0] - 2026-12-21

### Fixed
- Topics waiting for the owner (`factory:needs-human`) are no longer taken by the bots'
  automations. An escalated topic keeps its input label, so its automation used to take it again
  every minute and start an agent for nothing; every input-label precheck, and the claim of a run
  started by hand, now skips it until the gatekeeper relays your decision. If you answer by
  putting an input label back by hand, also remove `factory:needs-human`.
  ([#61](https://github.com/yoanbernabeu/agentic-squad/issues/61))

### Notes
- Upgrading: run "update" then "sync" as usual, so every automation gets its new precheck.

## [0.23.0] - 2026-12-21

### Added
- A topic no longer stays locked forever when a bot's run dies halfway. The gatekeeper has a new
  "Stale locks" automation: a topic or feedback issue that keeps `factory:in-progress` longer than
  `lock_timeout_hours` (in `.factory/project.yaml`, 6 hours by default) is brought to you once, as
  a "Needs a human" naming the role that holds the lock, since when, and the last comment. Go
  releases the lock and the issue goes back to its input label; No-go keeps it, and that lock is
  not raised again. No lock is ever released without you. A topic you have taken over
  (`factory:human-owned`) is skipped. ([#35](https://github.com/yoanbernabeu/agentic-squad/issues/35))
- `lock_timeout_hours` takes whole hours from 1 to 168; `0` turns the check off. See
  docs/configuration.md and docs/troubleshooting.md.

### Notes
- Upgrading: run "update" as usual. The check runs on GitHub only: on a GitLab forge the
  "Stale locks" precheck fails and nothing is scanned; remove a stale lock by hand as before.

## [0.22.0] - 2026-12-20

### Added
- A spec now declares the existing checks it changes on purpose. Every spec has an "Existing
  checks changed" section: each existing check under the tests folder (a suite or one of its
  fixtures) that the new acceptance criteria contradict, with the file, the check's name, the
  issue that added it and why it changes. It says `None` when nothing changes.
  ([#62](https://github.com/yoanbernabeu/agentic-squad/issues/62))
- spec-review reads the tests folder and asks for changes when a contradicted check is not listed,
  or when the section is missing.
- When the gatekeeper asks you about a spec, the question shows that section when it is not `None`,
  so you decide on changing an existing check once, with the spec. The section alone never makes
  it ask you.
- The tests role changes exactly the listed checks (and their fixtures) without asking you again,
  and names each one next to the line that allows it. Changing a check that is not listed still
  goes to you (rule `disagreement`).

### Notes
- Upgrading: run "update" as usual.

## [0.21.1] - 2026-12-20

### Changed
- Guardrails are checked by name. `tests/guardrails.sh` holds one named check per guardrail
  (trusted comments, protected paths, the lock protocol, the human decision and the others), so
  a change to a guardrail fails a check that says which one, even after a snapshot is refreshed.
  A failing snapshot check now prints a diff to review instead of only a hash mismatch;
  `tests/fixtures/SNAPSHOTS.md` lists each snapshot, its checks and how to refresh it by hand.
  See CONTRIBUTING.md. ([#63](https://github.com/yoanbernabeu/agentic-squad/issues/63))

## [0.21.0] - 2026-12-20

### Added
- factory-guard on GitLab CI: `templates/.gitlab/factory-guard.gitlab-ci.yml` runs the same lane
  checks as the GitHub workflow in merge request pipelines (GitLab Free). Copy it into your project
  as `.gitlab/factory-guard.gitlab-ci.yml`, include it from `.gitlab-ci.yml`, and add `.gitlab/` and
  `.gitlab-ci.yml` to `paths.protected`. Nothing changes for a GitHub squad.
  ([#46](https://github.com/yoanbernabeu/agentic-squad/issues/46))
- A test runs the GitHub guard and the GitLab guard on the same commits and checks that they
  agree. The GitHub workflow is unchanged, byte for byte.

### Notes
- This release covers the guard only. Installing a squad on GitLab (the install question, the bot
  sign-in and the GitLab setup docs) comes in a later release.
- A GitLab merge request pipeline runs the merge request's own CI configuration: protecting
  `.gitlab/` and `.gitlab-ci.yml` fails a squad commit that touches them, but it cannot stop a
  merge request from switching its own guard off. Read every change to those files in a squad
  merge request before merging.

## [0.20.0] - 2026-12-20

### Added
- Keeping a topic branch up to date with `main` is now a routine squad step, not an owner
  escalation. Before handing over, tests and dev merge `main` into the topic branch (never a
  rebase) and each resolves the conflicts of its own lane: tests in the tests folder, dev in the
  code. ([#60](https://github.com/yoanbernabeu/agentic-squad/issues/60))
- When both the code and the tests conflict, dev commits its code resolution and hands the topic
  to tests, which makes the merge. The two bots hand the topic to each other at most twice per
  update before asking you. Work on an update no longer counts as a `dev-attempts` attempt.
- A frozen copy in `tests/fixtures/` that is stale only because of a `main` commit is re-frozen
  by tests, in its own commit, with a note on the PR naming the `main` commits that moved it.
  Review checks that note itself (it re-runs the fixture's producer) before it says Ready.

### Notes
- A conflict in the spec or in a protected path (`.github/`, `.factory/`) still goes to you, and
  changing what a check means still goes through the `disagreement` rule. `factory-guard` and the
  policy rules are unchanged.
- Upgrading: run "update" as usual; the new rule 7 is in the squad's FLOW.md.

## [0.19.0] - 2026-12-20

### Added
- You can now take a stalled topic out of the squad: add the `factory:human-owned` label to it
  by hand. From then on no bot takes the topic or acts on it or its PR (no comment, no label
  change, no commit, no review); status reports may still show it. A bot already holding the
  topic's `factory:in-progress` lock finishes its run first.
  ([#71](https://github.com/yoanbernabeu/agentic-squad/issues/71))
- Finish the work on a branch of your own, outside `factory/*` (you may start it from the topic's
  branch): `factory-guard` does not check roles there. Open your own PR, close the squad's PR and
  the topic yourself. See "Taking a topic over" in docs/how-it-works.md.
- The label is reserved to you: the forge helper refuses to add or remove it, and every
  automation's precheck skips topics that carry it.

### Notes
- Removing the label does not hand the topic back to review: the bots simply take it again at
  whatever step label it still carries.
- Upgrading: run "update" then "sync" as usual, so the new `factory:human-owned` label is created
  on your repo.

## [0.18.0] - 2026-12-20

### Added
- The squad can now work on a GitLab project, on gitlab.com or on your own GitLab instance. Set
  `forge: {type: gitlab, url: https://<your-gitlab>}` in the squad's profile: the forge helper
  then runs every verb through `glab api`, always against that instance URL, and the same bot
  instructions apply (a PR is a merge request, issue numbers are iids). Works on GitLab Free.
  ([#45](https://github.com/yoanbernabeu/agentic-squad/issues/45))
- On GitLab, a comment or a `Depends on` line counts only when its author is a member of the
  project with the Developer role or above (given directly or through a group). Everyone else is
  ignored, as on GitHub.
- New forge helper verbs `comment-create`, `issue-create`, `cr-close` and `run-list`: the bots
  now do every forge action through the helper and never call `gh` or `glab` directly.

### Notes
- Nothing changes for a GitHub squad: its rendered instructions do the same thing as before.
- Not covered yet: installing and signing in `glab`, a GitLab CI guard and the GitLab docs
  (next topic). The GitLab backend is tested against faked `glab` answers, not yet against a
  real GitLab instance.

## [0.17.0] - 2026-12-20

### Changed
- Spec rounds no longer stop a spec that keeps getting better. Spec now asks you only when
  spec-review stops converging: a point raised in an earlier round comes back (spec-review tags
  each point `[new]` or `[recurring]`), or a round asks for more changes than the previous one.
  The number in rule `spec-rounds` stays as a hard ceiling. The template's default becomes
  "stops converging, or more than 5 round trips". See docs/bots/spec.md.
  ([#53](https://github.com/yoanbernabeu/agentic-squad/issues/53))
- The thresholds of `spec-rounds` and `review-rounds` are now read from your
  `.factory/policy.yaml`, no longer written as a number in the bots' instructions: changing the
  number in your policy now changes when spec, spec-review, dev and review ask you.
- Upgrading: run "update" then "sync" as usual. Your `.factory/policy.yaml` is yours: a rule with
  only a number keeps counting rounds as before. To get the new behaviour, copy the `spec-rounds`
  wording from `templates/.factory/policy.yaml`.

## [0.16.0] - 2026-12-20

### Added
- Your own topics can skip the Go. Add `skip_for_owner_topics: true` to the `product-go-no-go`
  rule of `.factory/policy.yaml` (off by default), then label a topic you opened `owner:topic`,
  by hand: when its brief is size S or M, a Go, with no question and no other rule, the PO sends
  it straight to spec and says why in the brief. The check is a new read-only forge helper verb,
  `issue-owner-topic`, that fails closed; `forge.py` refuses to add `owner:topic`. See
  docs/bots/po.md. ([#54](https://github.com/yoanbernabeu/agentic-squad/issues/54))
- Upgrading: run "update" then "sync" as usual. Nothing changes unless you turn the key on.

## [0.15.0] - 2026-12-20

### Fixed
- Two bot runs can no longer take the same topic. The `factory:in-progress` lock is now taken by
  the automation's precheck, before the bot's agent starts (`forge.py issue-take`), instead of by
  the bot once it is running; the bot then works on the topic its precheck locked
  (`forge.py issue-taken`). A run started by hand ("Run now") still takes the lock itself with
  `forge.py issue-claim`. Both re-read the issue under the same file lock and refuse an issue
  already taken, so this holds even when the automations run every minute.
  ([#41](https://github.com/yoanbernabeu/agentic-squad/issues/41))
- A run that locked a topic but did not start, or stopped early, can leave `factory:in-progress`
  behind: docs/troubleshooting.md says how to check and remove it by hand.
- Upgrading: run "update" then "sync" as usual, so every automation gets its new precheck.

## [0.14.0] - 2026-12-20

### Added
- An agent and a model per role. `.factory/project.yaml` takes an optional `roles` key: each role
  (dev, discovery, gatekeeper, po, release, review, spec, spec-review, tests; never the foreman)
  can set its own `agent` and `model`, and `workers.agent` / `workers.model` for the workers it
  starts. What you leave out falls back to the top-level `agent` and `model`, so a profile without
  `roles` renders exactly as before. Examples in docs/configuration.md (a review on another model,
  a lighter gatekeeper). ([#38](https://github.com/yoanbernabeu/agentic-squad/issues/38))
- `squad/agents.sh check`: the install and the foreman's "build the squad" check that every agent
  the profile names is installed and signed in, and say which one is not. The kit installs only
  Claude: any other agent is yours to install and sign in.
- Sync warns about a bot whose agent changed in `roles` (`squad/agents.sh drift`): the bot keeps
  its old agent and is never re-created; to switch, remove it in Orca, then sync.
- Upgrading: run "update" then "sync" as usual. Nothing changes until you add `roles` to your
  profile.

## [0.13.0] - 2026-12-20

### Fixed
- The guard now checks merge commits. A merge is checked on what its author changed on top of
  git's automatic merge (conflict resolutions and extra changes), against the author's lane; a
  roleless merge on a squad branch is held to the dev's lane, an octopus merge fails, and git 2.36
  or later is needed. Owners: copy the template into your repo's `.github/workflows/`
  (`cp templates/.github/workflows/factory-guard.yml .github/workflows/factory-guard.yml`).
  ([#48](https://github.com/yoanbernabeu/agentic-squad/issues/48))
- Upgrading: run "update" then "sync" as usual, then copy the guard template into your repo's
  `.github/workflows/` (the command above) so the `guard` check uses the new version.

## [0.12.0] - 2026-12-20

### Added
- The squad board on your phone: the server can serve the board as a web page, read-only, to your
  tailnet only (`squad/board-web.sh install`, needs Node.js on the server). The install and the
  foreman's "update" offer it; every sync rebuilds it. See docs/squad-board.md.
- Squad board: topics that wait for another topic (`factory:blocked`) have their own section,
  each with what it waits for and where that topic stands; they are never flagged as stuck.
- Upgrading: run "update" then "sync" as usual; then ask the foreman for the "web board" if you
  want it.

## [0.11.0] - 2026-12-20

### Added
- You can choose how often the squad looks for work. Set `schedule.every_minutes` in
  `.factory/project.yaml` (1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60) and it applies to all ten
  automations on the next sync, so a manual change in Orca is no longer undone by "sync". Without
  it, nothing changes: every 3 minutes, Relay human decisions every 2 and Triage feedback every 10.
  At 1 minute the prechecks make about 600 GitHub API calls per hour, shared by every squad using
  the same token. ([#40](https://github.com/yoanbernabeu/agentic-squad/issues/40))

### Changed
- Two runs can no longer take the same topic at once. Bots now take the `factory:in-progress`
  lock with a new forge helper verb, `issue-claim`, which re-reads the issue under a local lock
  and only claims it if it is still free; a run that finds it taken moves on to the next one.
  Relay human decisions also skips a topic that is already locked.
  ([#40](https://github.com/yoanbernabeu/agentic-squad/issues/40))
- Upgrading: run "update" then "sync" as usual.

## [0.10.0] - 2026-12-20

### Changed
- Tests never compare with the code before their change. The tests bot no longer writes a test
  that reads a merge-base, a previous commit, `origin/main` or a diff against main, which held on
  its own topic's branch and then blocked every later topic that changed the same files; to prove
  that a behaviour did not change, it compares with a frozen copy kept in the tests folder's
  `fixtures/`. Review checks this under test integrity.
  ([#37](https://github.com/yoanbernabeu/agentic-squad/issues/37))

## [0.9.0] - 2026-12-20

### Added
- Topics can wait for other topics. Write `Depends on #n` (or `Depends on #12, #14 and #15`) on
  its own line in a topic's body or a comment, as the owner or a trusted member: po adds the new
  `factory:blocked` label while a dependency is still open, and no bot takes the topic up until
  it ships. `release` lifts the block by itself; a dependency closed as not planned is asked
  about at the next release or no-go. A `Depends on` from anyone else is ignored. The forge
  helper gains a read-only verb, `issue-deps`, backed by a new `deps.py` rendered next to
  `comments.py`.
  ([#36](https://github.com/yoanbernabeu/agentic-squad/issues/36))
- Upgrading: run "update" then "sync" as usual; `apply.sh` creates the `factory:blocked` label.

## [0.8.0] - 2026-12-19

### Changed
- Every forge call of the squad now goes through one helper, `forge.py`, rendered into the
  squad's home next to `comments.py`. The prechecks, the shared rules, the bots' instructions and
  `apply.sh` call it by its full path instead of writing `gh` commands by hand. Only GitHub is
  behind it, and nothing changes on GitHub: the helper makes exactly the same `gh` calls as
  before, with the same guardrails, and the comment trust rule is unchanged. This prepares the
  ground for other forges (GitLab first). A few forge actions with no verb yet (posting comments,
  opening issues, closing a pull request, listing runs) still use `gh` directly.
  ([#33](https://github.com/yoanbernabeu/agentic-squad/issues/33))

### Added
- Optional `forge` key in `.factory/project.yaml` (`type` and `url`). The default, and the only
  supported value for now, is `github` with `https://github.com`; any other value stops the
  render, and the squad never falls back to GitHub silently. You don't need to add it.
- Upgrading: run "update" then "sync" as usual; the render writes `forge.py` and `forge.json`,
  and `apply.sh` now stops with a clear message if `forge.py` is missing.

## [0.7.0] - 2026-12-19

### Added
- Feedback issues no longer stay open forever. When the owner says No-go on a topic, the
  gatekeeper now also closes each feedback (`support`) issue linked to it as "not planned", with a
  short, friendly comment that says the topic will not be done and why. When discovery cannot
  confirm a reported problem, it closes the issue as "not planned" right after its comment, which
  invites the user to open a new issue with more details (steps, version, what they expected).
  ([#31](https://github.com/yoanbernabeu/agentic-squad/issues/31))

### Changed
- A feedback issue linked by several topics is closed only when no other open topic still links
  it, both on a No-go and when a topic ships; until then its comment points to the topic still in
  progress.
- Note: a No-go on any escalation (not only a product one) closes the topic and, now, its linked
  feedback issues too.

## [0.6.0] - 2026-12-19

### Fixed
- Several squads on one server now stay apart, as the README promised. A squad with a
  `bot_prefix` is rendered into its own folder (`~/.squad-<prefix>`) instead of the shared
  `~/.squad`, and its automations are named `<prefix>: <name>` (for example `shop: Implement`),
  so a second squad no longer overwrites the first one's bots, profile and clone, or takes over
  its automations. `render.sh` also refuses to write into a folder that holds another squad.
  Single-squad installs without a prefix are unchanged (`~/.squad`, same automation names).
  ([#24](https://github.com/yoanbernabeu/agentic-squad/issues/24), reported in
  [#10](https://github.com/yoanbernabeu/agentic-squad/issues/10) and
  [#11](https://github.com/yoanbernabeu/agentic-squad/issues/11))
- Upgrading: a prefixed squad that an older kit rendered into `~/.squad` moves to its own folder
  by itself on its next "update" + "sync"; its automations are renamed, and `~/.squad` becomes a
  link to the new folder. Nothing is deleted: a folder already in the way is kept as
  `~/.squad.bak-<timestamp>`. If two prefixed squads already overwrote each other, see
  [Troubleshooting](https://github.com/yoanbernabeu/agentic-squad/blob/main/docs/troubleshooting.md)
  to bring back the lost one.

## [0.5.0] - 2026-12-19

### Added
- Optional dedicated bot account: you can now sign your squad in to GitHub with its own account
  (invited as a collaborator with the **Write** role) instead of your own, so on a public repo
  readers can tell your words from your bots'. The docs (manual setup, quick start, how it works,
  README) and the install skill explain how to create it and which token to use. Your current
  owner-token setup keeps working unchanged. `install/gh-login.sh` now names both kinds of token
  and warns, without stopping, when the signed-in account cannot push to the repo (for example,
  an invitation not yet accepted). ([#26](https://github.com/yoanbernabeu/agentic-squad/issues/26))

### Fixed
- Squad board: failing checks at the Tests and Dev stations are expected (the tests come before
  the code), so they no longer show the topic in red; they read "tests fail, as planned". From
  Review on, failing checks are still flagged.
- Website: a push that changes only the docs or the bot avatars now redeploys the site.

## [0.4.0] - 2026-12-19

### Added
- Squad board (experimental Orca plugin, `orca-board/`): readable when many topics move at once.
  Topics waiting for you stay lit at their station, a summary of the stations, filters and search,
  red marks for stuck or failing topics, what moved since your last look, a status-bar count and a
  desktop notification when a topic starts waiting. It also lists open issues no bot picks up, with
  buttons to send them to the squad. **New access:** `notifications:show`, so `orca plugin update`
  asks for a new approval; it needs Orca `>=1.4.248`.
  ([#23](https://github.com/yoanbernabeu/agentic-squad/pull/23))

### Fixed
- `Factory-Role` placement: the bots' instructions and the docs now say where the trailer goes
  (in the final trailer block, no blank line before `Co-Authored-By:`), and the guard names a
  misplaced `Factory-Role` line that git did not parse as a trailer.
  ([#21](https://github.com/yoanbernabeu/agentic-squad/issues/21))

## [0.3.0] - 2026-12-19

### Security
- Trusted comments: bots read issue and PR comments and reviews only through
  `squad/comments.py`, which hides every comment whose author is not `OWNER`, `MEMBER` or
  `COLLABORATOR` on the repo (`CONTRIBUTOR` included). A stranger's comment on a public repo can
  no longer reach your bots. Your own comments, and the squad's, work as before. If the helper
  cannot read the comments, it shows none.
  ([#16](https://github.com/yoanbernabeu/agentic-squad/issues/16))

## [0.2.0] - 2026-12-19

### Added
- `owner_language` in `.factory/project.yaml` (optional): your bots talk to you in Orca in this
  language, while issues, comments, PR descriptions and release notes stay in `language`. Leave
  it empty or absent and nothing changes. It accepts letters, spaces, apostrophes and dashes,
  40 characters at most, because it is written into every bot's instructions.
  ([#17](https://github.com/yoanbernabeu/agentic-squad/issues/17))

## [0.1.0] - 2026-12-19

### Added
- The kit: ten bots (foreman, discovery, po, spec, spec-review, gatekeeper, tests, dev, review,
  release), their scheduled automations and labels, rendered for any repo from a
  `.factory/project.yaml` profile and a `.factory/policy.yaml` policy.
- The `install-squad` skill: the whole install from Orca, with the user only signing in.
- `install/bootstrap.sh`: an Ubuntu 24.04 server running Orca headless behind Tailscale.
- The `factory-guard` CI check: each bot stays in its lane. On a squad branch, a commit without
  a `Factory-Role` trailer is held to the dev's lane.
- Updates: ask the foreman to "update". `squad/update.sh` compares the installed kit with the
  latest version, and installs it after your Go, keeping the old one as a backup.
- Very experimental: `orca-board/`, an Orca panel that shows at a glance what waits for you and
  why, and every topic the squad has in hand: the face of the bot at work, a small track of the
  steps, and only what is stuck or failing. With what moved since your last look, the issues no
  bot picks up and a button that brings them in, the topics shipped this week, a status bar
  count and a notification when a topic starts waiting. Not part of the install.
- Bot name prefixes, for several squads on one server (`bot_prefix`).
- A configurable size above which a PR waits for a human (`large_diff_lines`, 1000 by default).
- The website and docs, at https://agentic-squad.yoandev.co.
- An avatar for each bot (`squad/bots/<bot>/avatar.png`), to use as its picture in Orca.
- A docs page for each bot: what wakes it up, what it may change, who it hands over to and
  when it asks for you.

### Fixed
- `install/bootstrap.sh` now always installs yq v4 (mikefarah, v4.55.1, pinned and sha256-checked
  for amd64 and arm64), so test commands that need yq work on a fresh server. The docs warn
  against `EXTRA_APT=yq`, which installs Ubuntu's unrelated kislyuk/yq.
  ([#15](https://github.com/yoanbernabeu/agentic-squad/issues/15))
