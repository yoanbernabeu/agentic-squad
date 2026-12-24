# Spec #99: `update check` prints the link to the release notes of the new version

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/99, size S
([opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/99#issuecomment-8012708859)).
The Go was
[given by foreman on Yoan's delegation](https://github.com/yoanbernabeu/agentic-squad/issues/99#issuecomment-8012769879),
not by Yoan in person, and the gatekeeper
[did not relay it](https://github.com/yoanbernabeu/agentic-squad/issues/99#issuecomment-8012789421).

How it works today (`internal/cli/update.go`, checked on `origin/main` at `d184714`; the cases
marked "run" were observed with the v0.30.0 binary, whose `internal/cli` is the same):

- `squad/update.sh check` is a shim over `squad update`. The source and the latest version are
  both known before the comparison, and shown on the first line of the output.
- **The version** is the release's tag, unchanged. GitHub's `tag_name` already has its leading
  `v`, and so has every tag of the kit (`vX.Y.Z`). It is `main` when the latest release cannot be
  read. With a local folder (`KIT_FROM`) it is `KIT_VERSION`, or `local` when that is not set.
- **`KIT_SOURCE` is only ever a GitHub `owner/repo`** (default `yoanbernabeu/agentic-squad`, also
  when it is empty): the code puts it as is into GitHub addresses. A URL or a folder path there
  stops with `could not download` (run). The local folder is another variable, `KIT_FROM`; with
  it, `KIT_SOURCE` only says where the binary comes from.
- **`UPDATE AVAILABLE` can be reached without a release version.** The current
  `install/squad-binary.sh` refuses anything but `vX.Y.Z`, so `check` normally exits 1 first. But
  the script that runs is the *new kit's*, and that of v0.28.0 to v0.29.x exits 0 without a
  binary. With such a kit in `KIT_FROM` and no squad on the server, `check` says
  `latest: local`, then `UPDATE AVAILABLE` (run); `KIT_VERSION=0.29.0` and a URL in `KIT_SOURCE`
  get there too (run). So the new line needs its own conditions.

## User story

As the owner of a squad, I want `update check` to give me the address of the new version's release
page, so that I can read what changes on a comfortable screen before I decide on the update.

## Acceptance criteria

Definitions, both matched on the whole value, nothing trimmed or added:

- a **release version** matches `^v[0-9]+\.[0-9]+\.[0-9]+$`, the rule of
  `install/squad-binary.sh`;
- a **GitHub source** matches `^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`.

"Today's output" is what `check` prints before this change, byte for byte.

1. **The line is printed, just before `UPDATE AVAILABLE`.**
   Given an installed kit v0.1.0, a different new kit of version `v0.2.0` that `check` accepts, and
   `KIT_SOURCE` unset or empty,
   When `check` runs,
   Then it exits 0, stderr is empty, and stdout is today's output with exactly one line added, so
   that it ends with an empty line, then these two lines with no empty line between them:

   ```
   Release notes: https://github.com/yoanbernabeu/agentic-squad/releases/tag/v0.2.0
   UPDATE AVAILABLE: run 'update.sh apply' to install it.
   ```

   This holds for a local folder too (`KIT_FROM` with `KIT_VERSION=v0.2.0`): it has a release
   version. `check` does not verify that the page exists.

2. **The line follows `KIT_SOURCE`, with no new network call.**
   Given `KIT_SOURCE=o/r`, no `KIT_FROM`, and a test server in place of GitHub whose latest release
   is `v0.2.0`,
   When `check` runs,
   Then the line is `Release notes: https://github.com/o/r/releases/tag/v0.2.0`, and the server got
   exactly two requests: the latest release, then the archive of `v0.2.0`.

3. **No line without a release version.**
   Given a different new kit whose `install/squad-binary.sh` exits 0 without a binary, and no squad
   on the server,
   When `check` runs with, in turn, `KIT_FROM` and no `KIT_VERSION` (`local`); `KIT_FROM` and a
   `KIT_VERSION` of `main`, `0.2.0`, `v0.2`, `v0.2.0-rc1` or ` v0.2.0` (leading space); no
   `KIT_FROM` and a latest release that cannot be read (fallback to `main`),
   Then each time it exits 0 and stdout is today's output: `UPDATE AVAILABLE` is there,
   `Release notes:` is not.

4. **No line when `KIT_SOURCE` is not a GitHub source.**
   Given the new kit of criterion 1, from `KIT_FROM` with `KIT_VERSION=v0.2.0`,
   When `check` runs with `KIT_SOURCE` set, in turn, to `https://github.com/o/r`, `/srv/kit`, `o/r/`
   and `o`,
   Then each time it exits 0 and stdout is today's output, without `Release notes:`. The value is
   not repaired: no line is better than a broken address.

5. **No line when there is no `UPDATE AVAILABLE` line, and none from `apply`.**
   Given a new kit of version `v0.2.0`,
   When `check` runs on identical kits (`UP TO DATE`, exit 0), on a new kit that cannot render a
   squad (`BLOCKED`, exit 3) and on one whose binary is refused (exit 1), and when `apply` installs
   a different kit (exit 0),
   Then each time stdout, stderr and the exit code are today's, without `Release notes:`.

## Out of scope

- Shortening or reformatting the changelog in the terminal.
- Links to intermediate versions.
- `apply`, and the foreman's instructions (`squad/bots/foreman/SOUL.md`).
- Checking or normalising `KIT_SOURCE` and `KIT_VERSION` for anything other than this line, or
  refusing a new kit that `check` accepts today.
- Checking that the release page exists.

## Existing checks changed

- `internal/cli/update_test.go`, `TestUpdateCheckReportsAndChangesNothing` (added by #59): it
  compares the whole output of a `check` from `me/fork` at `v0.2.0`. The expected text gains
  `Release notes: https://github.com/me/fork/releases/tag/v0.2.0` before `UPDATE AVAILABLE`
  (criteria 1 and 2).
- `internal/cli/update_test.go`, `TestUpdateCheckGitHubTemplatesOnly` (added by #59): same reason;
  the expected text gains
  `Release notes: https://github.com/yoanbernabeu/agentic-squad/releases/tag/v0.2.0`
  (criterion 1).

No other check changes. The other tests of `update_test.go`, `internal/cli/handover_test.go` and
`internal/upgrade/upgrade_test.go` look for parts of the output that stay, or for outputs with no
new line. `tests/fixtures/files.sha256` only pins `install/bootstrap.sh`, and no file under
`testdata/` holds the output of `check`.

## Technical impact

- `internal/cli/update.go` (dev): the line on stdout, in the `check` branch that prints
  `UPDATE AVAILABLE`, under the two conditions above. The empty line now printed before
  `UPDATE AVAILABLE` comes before `Release notes:` when that line is there.
- `docs/bots/foreman.md` (dev): one line in its **Update** paragraph, saying that
  `squad/update.sh check` gives the link to the new version's release notes. No docs page describes
  the output of `check` today; this paragraph is the closest.
- `CHANGELOG.md` (dev): one entry under `## [Unreleased]`, `### Added`, with the link to #99.
- `internal/cli/update_test.go` (tests): the criteria, and the two expected texts above.
- `squad/update.sh`: unchanged, it passes the output on.
- Stored data: none. Dependencies: none.
- Estimated size outside the tests lane: about 15 lines.

The installed kit's binary runs `check`, so owners first see the line on the update *after* the one
that brings it.

## Risks

- **security**: applies, because the rule names external links. The risk is low: the address always
  starts with `https://github.com/`, it is printed and never fetched, and both variable parts are
  matched whole against a strict set of characters, so no space, control character or other host
  can get in. `KIT_SOURCE` is set by the server's owner, who already trusts that repo for the kit's
  code.
- **self-change**: does not apply by its paths, as nothing changes in `squad/`, `install/`,
  `templates/` or `.claude/skills/`. Its reason does hold, since `internal/cli/update.go` is the
  code behind `squad/update.sh` on every server: a human reading the diff is advised.
- **product-go-no-go**: see Context for who gave the Go.
- **release**: applies as usual before the merge and the tag.
- **guard-violation**: the two expected texts belong to the tests bot, the code, docs and changelog
  to dev.
- No other rule applies: **open-questions** (none), **user-data** (nothing stored),
  **new-dependency** (none), **large-diff** (about 15 lines), **untrusted-instructions** (the issue
  is the owner's and gives agents no order, no command to run and no address to fetch).

## Open questions

None.
