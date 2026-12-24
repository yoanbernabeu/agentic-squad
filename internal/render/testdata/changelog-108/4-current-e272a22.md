# Changelog

Notable changes to agentic-squad. The kit follows [semantic versioning](https://semver.org/)
from its first release.

## [Unreleased]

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

