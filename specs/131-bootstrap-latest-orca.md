# Spec #131: the bootstrap installs the latest Orca and never downgrades it

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/131, size M. Yoan gave the Go on the
[opportunity brief](https://github.com/yoanbernabeu/agentic-squad/issues/131#issuecomment-8117452616),
[relayed on the issue](https://github.com/yoanbernabeu/agentic-squad/issues/131#issuecomment-8117508902).
It includes two accepted risks: the digest is read from GitHub, and the latest Orca is not tried with the kit.

How `install/bootstrap.sh` works today (`origin/main` at `4882811`):

- Step 5 replaces `/opt/orca-server` when its `.version` is not the pin, 1.4.308. Step 8 always installs
  the service with `--command /opt/orca-server/bin/orca-ide`. The `/usr/local/bin/orca-ide` link and the
  `PATH` of `as_orca` also name `/opt`. No other file of the kit assumes that folder.
- Step 5 deletes the old build before it extracts the new one: a failure there leaves no Orca.
- Step 8 waits until any server answers, and never reads which version it runs.

What was checked about Orca, on 2026-12-27, read-only:

- **Releases.** GitHub's `releases/latest` is the most recent release that is neither a prerelease nor a
  draft (GitHub's REST docs). It gives v1.4.324. The `android-*` and `mobile-ios-*` releases of the same
  repo are prereleases. All `v1.4.*` releases among the last 60 (1.4.281 to 1.4.324) publish a `sha256:`
  digest for both `orca-server-linux-x64.tar.gz` and `orca-server-linux-arm64.tar.gz`. For 1.4.308 they
  equal the script's two pins, and both 1.4.324 archives, downloaded, match theirs.
- **Remote update of a root-owned build.** Read in the code of 1.4.323 (1.4.324 has the same x64 and write
  access checks; the rest was not read there): Orca does not replace the installed build. It puts the new one
  in `.orca-remote`, in the `orca` user's Orca data folder, and the supervised service, whose path does not
  change, starts the newer of the two. It needs write access to the data folder only, so `/opt/orca-server`
  can stay root-owned. It exists on **x64 only**, and 1.4.308 has none of it. **Not checked:** a real remote
  update of a build in `/opt`.
- **So two versions exist.** `<command> --version` is the installed build's; `.result.runtime.appVersion`
  of `<command> status --json` is the running one's, which can be newer. 1.4.308's command reads it from a
  1.4.323 server. With no server running, `status --json` still exits 0, without that field (1.4.323).
- **`ORCA_VERSION` is also Orca's.** Orca sets it in its own terminals to another number (seen:
  `0.1.0+da14a0df2b42`), so a bootstrap started there with its environment kept would receive it.

## User story

As the owner of a squad server, I want the bootstrap to install the latest Orca on a new server and to leave
an installed Orca alone, so that I can run it again without taking my server back to an older version.

## Decisions

- **A new install goes to `/opt/orca-server`, owned by root, as today.** Remote updates work without write
  access there, so making it writable by `orca` would only let the bots modify it. The protection is partial:
  they can already modify what a remote update puts in the data folder, and the user service's file.
- **An older `ORCA_VERSION` is refused**, with no option to force it: Orca's data may already be in the newer
  format, and an updated build in the data folder would be started anyway.
- **`ORCA_VERSION` with an install outside `/opt`** puts the new build in `/opt/orca-server` and points the
  service there. The other folder is not touched: root must not write in a folder the bots control. This is
  the only case where the service's path changes, and the owner asked for that version.
- **A service whose command is missing stops the script** unless `ORCA_VERSION` is given: the version that
  ran is unknown, so the choice is the owner's.
- **`.version` is no longer read or written.** The build's own `--version` replaces it.

## Acceptance criteria

**Shape the tests rely on.** The logic is in two functions, `install_orca` (step 5 and the link) and
`serve_orca` (step 8), each from a line `<name>() {` to the next line `}`, called bare at top level under
`set -e`. They use `ORCA_VERSION`, `ORCA_DIR` (`/opt/orca-server`), `ORCA_UNIT`
(`/home/orca/.config/systemd/user/orca-serve.service`), `ORCA_LINK` (`/usr/local/bin/orca-ide`), `ORCA_PORT`
and `ts_ip`. `install_orca` sets `ORCA_CMD`, the full path of the command in use, for `serve_orca`. A helper
they call is a function of the same shape whose name starts with `orca_`.

The tests run these functions as those of `install_yq` do, without network or root: paths in a temporary
folder, stubs of `uname`, `curl` and `sleep` first in `PATH`, an `as_orca` that marks its environment and
runs its argument, and a fake `orca-ide` that prints a version and a status and logs its calls. "Stops"
means a non-zero exit with the message on stderr. "Nothing changes" means that `ORCA_DIR`, the folder of the
command in use, `ORCA_UNIT` and `ORCA_LINK` keep their bytes, and that neither `ORCA_DIR.new` nor a temporary
folder is left.

1. **No Orca: the latest stable release.**
   Given no `ORCA_UNIT`, no executable `ORCA_DIR/bin/orca-ide` (`ORCA_DIR` absent, or a partial folder
   without that command) and `ORCA_VERSION` unset or empty,
   When `install_orca` runs with `uname -m` printing `x86_64`, then `aarch64`,
   Then it reads `https://api.github.com/repos/stablyai/orca/releases/latest`, downloads
   `https://github.com/stablyai/orca/releases/download/v<latest>/orca-server-linux-<x64|arm64>.tar.gz`,
   checks it against that asset's digest, and `ORCA_DIR` holds exactly the archive's content without its top
   folder. `ORCA_CMD` is `ORCA_DIR/bin/orca-ide` and `ORCA_LINK` points to it.
   Any other architecture stops with `Unsupported architecture: <name>`, and nothing is downloaded.

2. **Orca installed: left alone.**
   Given `ORCA_VERSION` unset or empty, and an executable command in use, which is the one `ExecStart` of
   `ORCA_UNIT` starts with or, with no `ORCA_UNIT`, `ORCA_DIR/bin/orca-ide`,
   When `install_orca` then `serve_orca` run,
   Then `curl` is never called, the build keeps its bytes, `ORCA_CMD` is that command, `ORCA_LINK` points to
   it (left as is when it is itself that command), and every `orca-ide` call, `serve service install`
   included, uses it and passes `--command <ORCA_CMD>`. One test each for: a service in `ORCA_DIR`; a service
   elsewhere with an older build in `ORCA_DIR`, which stays too; no service; a build whose `--version` fails.

3. **`ORCA_VERSION` newer, or nothing installed.**
   Given `ORCA_VERSION=<V>`, and either no Orca, or an installed version (the higher of the command's
   `--version` and the running version, when a server answers) lower than `<V>`, in number order
   (1.4.9 < 1.4.10),
   When `install_orca` runs,
   Then it reads `.../releases/tags/v<V>`, never `latest`, and installs `<V>` in `ORCA_DIR` as in
   criterion 1. When the command in use was outside `ORCA_DIR`, its folder keeps its bytes.

4. **`ORCA_VERSION` equal, older or malformed.**
   Given Orca installed,
   When `install_orca` runs with `ORCA_VERSION`,
   Then:
   - equal to the installed version of criterion 3: same result as criterion 2;
   - older, also when only the running version is higher: it stops with
     `Orca <installed> is installed and ORCA_VERSION=<V> is older. Orca was not changed.`;
   - not three numbers separated by dots (`v1.4.324`, `1.4`, `latest`, `1.4.324-rc.1`, `../x`,
     `0.1.0+da14a0df2b42`), also with no Orca installed: it stops with a message that quotes the value, asks
     for `x.y.z`, and says to unset the variable in an Orca terminal, which sets its own;
   - when the command's `--version` fails or does not print `x.y.z`: it stops with
     `Cannot read the version of <command>. Orca was not changed.`

   When it stops, nothing changes and `curl` is never called.

5. **A service that cannot be used.**
   Given an `ORCA_UNIT`,
   When its command is missing or not executable,
   Then without `ORCA_VERSION` it stops with a message that names `ORCA_UNIT` and the command and says to put
   it back or to give `ORCA_VERSION=x.y.z`, not older than the version that ran. With `ORCA_VERSION`, that
   version is installed as in criterion 3, and a line on stderr says that the version that ran is unknown.
   When the unit has no `ExecStart`, several, or one that does not start with an absolute path made only of
   `A-Za-z0-9._/+@-`, it stops with `Cannot read which Orca <ORCA_UNIT> runs. Orca was not changed.`, with or
   without `ORCA_VERSION`. When it stops, nothing changes and `curl` is never called.

6. **A release that cannot be checked changes nothing.**
   Given an install that criterion 3 would replace, and also no install (criterion 1),
   When one of these happens, one test each,
   Then it stops with a message that names the version (or "latest release" when it is not known yet) and the
   reason, and nothing changes:
   - the release cannot be read: `curl` fails, or the answer is not JSON, is a draft, has a tag that is not
     `v` and `x.y.z` or, with `ORCA_VERSION`, is not `v<V>`; for `latest`, it is a prerelease;
   - the asset is missing, or its digest is missing, `null` or not `sha256:` and 64 hexadecimal digits;
   - the download fails, or the archive's sha256 is not the digest;
   - the archive does not extract, or its `orca-ide --version` is not the version expected.

7. **The replacement is last.**
   Given an install in `ORCA_DIR` that criterion 3 replaces,
   When the new build has passed every check of criterion 6 in `ORCA_DIR.new`,
   Then only then is `ORCA_DIR` renamed to `ORCA_DIR.old`, the new build renamed to `ORCA_DIR`, and
   `ORCA_DIR.old` removed. When the second rename fails (a stub of `mv`), the old build is back in `ORCA_DIR`
   with its bytes, and it stops. Leftover `.new` and `.old` folders of an earlier run do not prevent an
   install.

8. **The version asked for ends up running.**
   Given `ORCA_VERSION=<V>` and `install_orca` done,
   When `serve_orca` runs,
   Then it calls `serve service install --port <ORCA_PORT> --bind <ts_ip> --pairing-address <ts_ip> --command
   <ORCA_CMD>` once, then reads the running version until it is `<V>`, at most 30 times, 2 seconds apart. If
   it never is, it stops with `Orca <running version, or "does not answer">, expected <V>.`
   Without `ORCA_VERSION`, it waits the same way for any running version, and goes on after 30 tries.

9. **The bots' files never run as root, and `/opt` is named once.**
   Given criteria 1 to 8 and `install/bootstrap.sh`,
   When the calls are logged and the script is read,
   Then every `orca-ide` call was made through `as_orca`; outside comments, `/opt/orca-server` appears only
   in `ORCA_DIR="/opt/orca-server"`; and the script holds no Orca version or checksum.

10. **The script's header, the docs and the skill.**
    Given the header of `install/bootstrap.sh`, section 3 of `docs/manual-setup.md` and step 3 of
    `.claude/skills/install-squad/SKILL.md`,
    When the test reads them,
    Then each says that a new server gets the latest stable Orca, that running the script again never changes
    an installed Orca, and that `ORCA_VERSION=x.y.z` installs that exact version and refuses an older one.
    The manual and the skill also say:
    - later updates: on x64, from the Orca app paired with the server; on arm64, which has no remote update,
      with `ORCA_VERSION`;
    - Orca 1.4.308 has no remote update either: upgrade it once with
      `ORCA_VERSION=x.y.z bash bootstrap.sh`, with the other options of the first run, while no bot is working
      (the service restarts).

    Step 1.2 of the manual and step 1 of the skill recommend the latest Orca app, not older than the server's
    Orca, and no longer mention a version pinned in the script.

11. **Owners are told.**
    Given `CHANGELOG.md`,
    When the test reads the section that links `https://github.com/yoanbernabeu/agentic-squad/issues/131`,
    Then it says that the bootstrap installs the latest stable Orca, never changes an installed one without
    `ORCA_VERSION`, and that a server on 1.4.308 needs one manual upgrade.

## Out of scope

- The `yq` pin, updating Orca from the squad or the foreman, and how the kit is updated.
- Moving an existing install, and removing one that is no longer used.
- Going back to an older Orca, and restoring its data.
- The restart of the service on every run, and the unit written again with the script's own options: as today.
- Orca profiles other than the default one, and systemd drop-in files of the service.
- `internal/cli/update.go`: its "safe to run again" becomes true, so the text and its tests stay.
- The placeholder "Orca 1.4.308" of `.github/ISSUE_TEMPLATE/bug.yml`: an example, in a protected folder.

## Existing checks changed

- `internal/guardrails/meta_test.go`, `TestFilesSha256PinsBootstrap` and `TestFilesSha256Controls` (pin from
  #38, manifest and controls from #63, moved to Go by #59), with `tests/fixtures/files.sha256`: the script
  changes on purpose, so its hash and the prefix `f5c96722` do too.
- `internal/guardrails/meta_test.go`, `TestNoTestHoldsAPinnedHash` (#63, moved to Go by #59): its pattern
  names the old prefix; it takes the new one.

## Protected files

None

## Technical impact

- **`install/bootstrap.sh`** (dev): criteria 1 to 10. Constraints the tests see only in part:
  - the unit is a file the bots can write: it is read as data, and never sourced or evaluated;
  - one API call per install gives the version and the digest. The download URL is built from the checked
    version, never taken from the answer;
  - extract with `--no-same-owner`, in a folder of mode 755, so that no file of `/opt` can belong to `orca`;
  - `/opt/orca-server/bin` leaves the `PATH` of `as_orca`: the functions use `ORCA_CMD`, and `ORCA_LINK`
    serves the commands the docs give.
- **`docs/manual-setup.md`, `.claude/skills/install-squad/SKILL.md`, `CHANGELOG.md`** (dev): criteria 10, 11.
- **Stored data:** no format changes. `/opt/orca-server/.version` is no longer written; nothing else in the
  kit reads it.
- **Dependencies:** no package. `curl`, `jq`, `tar` and `sha256sum` are there after step 1. One more host is
  read during an install, `api.github.com`, without a token (60 requests an hour per IP address).
- **Order of steps.** The script's final bytes are not fixed here, so its hash is known only after dev:
  1. **tests** writes the tests of criteria 1 to 11 and leaves the pin alone: its checks still pass.
  2. **dev** changes the script and the docs. `TestFilesSha256PinsBootstrap` is then the only red check, and
     is expected: it is not a failed attempt. Dev does not touch it, says so on the issue, and gives the topic
     back to tests (`factory:ready-for-tests`).
  3. **tests** runs the refresh of `tests/fixtures/SNAPSHOTS.md` and puts the new 8-character prefix in the
     three places of `internal/guardrails/meta_test.go` that hold `f5c96722`, in one commit that changes only
     these two files. It gives the topic back to dev (`factory:ready-for-dev`), which waits for a green CI
     and hands over to review.
  4. Any later change of the script, after review or from `main`, repeats 2 and 3.

  `factory-guard` checks each commit by its role, and accepts this: `tests/` and `**/*_test.go` are the tests
  lane, `install/`, `docs/`, `.claude/` and `CHANGELOG.md` are dev's.
- **Estimated size** outside the tests lane: about 450 changed lines, this file (about 250) included: 150 in
  the script and 55 in the docs, the skill and the changelog.

## Risks

- **self-change**: applies, `install/` and `.claude/skills/` change. A human reads the diff.
- **security**: applies. Root installs a build whose digest comes from the same place as the build: this
  catches a damaged download, not a compromised release. Yoan accepted it with the Go. With an install outside
  `/opt`, `/usr/local/bin/orca-ide` points to a file the bots can modify: the docs only run it as `orca`, and
  root must not run it.
- **user-data**: does not apply. The kit's data does not change, and the script never writes in Orca's. A newer
  Orca may convert its own data, only when the owner asks for that version.
- **new-dependency**: does not apply, no package is added. A server whose IP address used up GitHub's
  unauthenticated limit cannot install Orca until the next hour, and the script says that it cannot read the
  release.
- **large-diff**: does not apply, about 450 lines for a limit of 1000.
- **guard-violation**: avoided by the order of steps. The bots' instructions describe a hand-off from dev to
  tests only for an update from `main`, so dev and tests must follow the steps above.
- Remote update of a build in `/opt` was read in Orca's code, not tried. If it failed, `ORCA_VERSION` would
  still update the server.

## Open questions

None.
