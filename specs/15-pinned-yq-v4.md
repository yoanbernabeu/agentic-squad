# Spec #15: the bootstrap installs a pinned, checked yq v4

## Context

Issue: https://github.com/yoanbernabeu/agentic-squad/issues/15

A server set up by `install/bootstrap.sh` has no yq. Projects whose test command needs yq v4 fail
their test step on it, starting with this kit: `tests/test.sh` calls `yq` once (line 90, to pull
the guard script out of `templates/.github/workflows/factory-guard.yml`), and its header says it
needs "yq (mikefarah v4)". The obvious workaround, `EXTRA_APT=yq`, installs Ubuntu 24.04's apt
package, which is kislyuk/yq 3.1.0, a different tool. It fails with the misleading
`jq: Unknown option -o=json`.

Yoan decided (relayed on the issue):

- The bootstrap **always** installs a pinned yq v4 (mikefarah) with a checked sha256, for x64
  (amd64) and arm64, the same way it installs Orca. There is no opt-in option.
- `tests/test.sh` keeps using yq.
- The docs say the bootstrap installs yq v4, and warn against `EXTRA_APT=yq`.

Today the bootstrap is tested only by `bash -n`. **No test covers the Orca checksum path**,
although the brief says one does. So this spec sets a testable shape for the yq step: one shell
function that a test can pull out of `install/bootstrap.sh` and run without root or network,
using stub `uname` and `curl` commands. Adding a test for Orca's own checksum is not part of
this spec.

## User story

As someone running a squad on a server set up by `install/bootstrap.sh`, I want the bootstrap to
install a pinned and checksum-checked mikefarah yq v4, so that a test command that needs yq v4
(this kit's `bash tests/test.sh` among them) works on a fresh server with no manual fix and
without the broken apt `yq`.

## Acceptance criteria

### Shape the tests rely on

`install/bootstrap.sh` defines these values as plain top-level assignments. They are fixed in
the script and cannot be overridden from the environment, the same as `ORCA_VERSION`:

| Variable | Value |
|---|---|
| `YQ_VERSION` | `4.55.1` |
| `YQ_SHA256_AMD64` | `6e92be74575f4a03255b0aff9f7fcba37071a26c955387d4f62ca21ed4e190e9` |
| `YQ_SHA256_ARM64` | `69d0349df0e6b6bcedc7261d4672c09169505fbbbce277e4a20dcec8ee7580e9` |
| `YQ_BIN` | `/usr/local/bin/yq` |

The hashes are the SHA-256 of the `yq_linux_amd64` and `yq_linux_arm64` assets of the
mikefarah/yq `v4.55.1` GitHub release. They are taken from the release's `checksums` file (the
`SHA-256` column, as `checksums_hashes_order` gives it), match its `checksums-bsd` file, and
match `sha256sum` of the two downloaded assets. All three were checked when this spec was
written.

The yq step is one function, `install_yq`. It starts on a line that is exactly `install_yq() {`
and ends at the next line that is exactly `}`. It reads only `YQ_VERSION`, `YQ_SHA256_AMD64`,
`YQ_SHA256_ARM64` and `YQ_BIN`. It uses `uname -m` for the architecture, `curl` for the download
and `mktemp -d` for its temporary directory. A test can therefore extract it with `sed`, set the
four variables itself (with `YQ_BIN` under `$TMP`), put stub `uname` and `curl` first in `PATH`,
set `TMPDIR` to an empty directory, and run it in `bash -euo pipefail` with no root and no
network. The stub `curl` writes a fixture file to the path given after `-o` and logs its
arguments. A test that expects a successful install sets the matching `YQ_SHA256_*` to
`sha256sum` of that fixture.

### Criteria

1. **Pinned values in the script.**
   Given `install/bootstrap.sh`,
   when it is read,
   then it contains exactly `YQ_VERSION="4.55.1"`,
   `YQ_SHA256_AMD64="6e92be74575f4a03255b0aff9f7fcba37071a26c955387d4f62ca21ed4e190e9"`,
   `YQ_SHA256_ARM64="69d0349df0e6b6bcedc7261d4672c09169505fbbbce277e4a20dcec8ee7580e9"` and
   `YQ_BIN="/usr/local/bin/yq"`, each at the start of a line and not inside `${...:-...}`. Both
   hashes are 64 lowercase hexadecimal characters, and they are different from each other.

2. **Always installed, no opt-in.**
   Given `install/bootstrap.sh`,
   when it is read,
   then it has a top-level line that is exactly `install_yq`, not indented and not inside an
   `if`. That line comes after the `apt-get install` line of step 1, so `curl` is present. The
   header's "Options" block lists no yq option, and the script reads no `YQ` environment
   variable to skip the step.

3. **amd64 download and install.**
   Given `uname -m` prints `x86_64`, `YQ_BIN` does not exist, and `YQ_SHA256_AMD64` is the
   fixture's hash,
   when `install_yq` runs,
   then it exits 0, and `curl` was called once with `-fsSL` and the URL exactly
   `https://github.com/mikefarah/yq/releases/download/v4.55.1/yq_linux_amd64`. `YQ_BIN` exists,
   is byte-identical to the fixture, and has mode `755`. `TMPDIR` is empty again afterwards.

4. **arm64 download and install, with the arm64 hash.**
   Given `uname -m` prints `aarch64`, `YQ_BIN` does not exist, `YQ_SHA256_ARM64` is the
   fixture's hash and `YQ_SHA256_AMD64` is a different valid hash,
   when `install_yq` runs,
   then it exits 0, `curl` was called with the URL exactly
   `https://github.com/mikefarah/yq/releases/download/v4.55.1/yq_linux_arm64`, and `YQ_BIN` is
   byte-identical to the fixture with mode `755`. With the two hashes swapped, the same run fails
   as in criterion 6. This shows each architecture is checked against its own hash.

5. **Unsupported architecture.**
   Given `uname -m` prints something other than `x86_64` or `aarch64` (tested with `riscv64`, and
   with `armv7l`),
   when `install_yq` runs,
   then it exits non-zero and stderr contains `Unsupported architecture: riscv64` (or
   `armv7l`). `curl` was never called and `YQ_BIN` was not created.

6. **Checksum mismatch stops the bootstrap and installs nothing.**
   Given `uname -m` prints `x86_64` and `YQ_SHA256_AMD64` is not the fixture's hash,
   when `install_yq` runs,
   then it exits non-zero and stderr contains `checksum mismatch`. If `YQ_BIN` did not exist, it
   still does not exist. If `YQ_BIN` held an earlier file, that file is unchanged, byte for byte.
   `TMPDIR` is empty again afterwards. In `install/bootstrap.sh` this failure ends the script
   (`set -e` is on and the call is not followed by `|| true` or similar), so no later step runs.

7. **A failed download stops the bootstrap and installs nothing.**
   Given the stub `curl` exits non-zero without writing a file,
   when `install_yq` runs,
   then it exits non-zero, `YQ_BIN` is not created, and `TMPDIR` is empty again afterwards.

8. **Idempotent re-run.**
   Given `uname -m` prints `x86_64` and `YQ_BIN` already holds a file whose sha256 equals
   `YQ_SHA256_AMD64`,
   when `install_yq` runs,
   then it exits 0, `curl` was never called, and `YQ_BIN` is unchanged (same content, mode and
   modification time). The check is on the file's sha256, not on running `yq --version`. The
   same holds for `aarch64` with `YQ_SHA256_ARM64`.

9. **A different yq at `YQ_BIN` is replaced.**
   Given `uname -m` prints `x86_64` and `YQ_BIN` holds a file whose sha256 is not
   `YQ_SHA256_AMD64` (for example an older yq),
   when `install_yq` runs with `YQ_SHA256_AMD64` set to the fixture's hash,
   then `curl` was called once, it exits 0, and `YQ_BIN` is now byte-identical to the fixture
   with mode `755`.

10. **apt's kislyuk yq on the server does not win.**
    The bootstrap does not remove an apt `yq` package that is already installed, and it does not
    install one. What it guarantees is that `yq` resolves to `/usr/local/bin/yq`, the pinned
    binary:
    - Given `install/bootstrap.sh`, its step 1 `apt-get install` line does not contain `yq` as a
      package name, and the script has no `apt-get remove` or `apt-get purge` of `yq`.
    - Given the `PATH` that `as_orca` sets in `install/bootstrap.sh`, `/usr/local/bin` comes
      before `/usr/bin` in it.
    - Given another `yq` earlier in `PATH` (a stub that prints `yq 3.1.0`) and `YQ_BIN` not
      existing, when `install_yq` runs with `uname -m` printing `x86_64` and `YQ_SHA256_AMD64`
      set to the fixture's hash, then it still downloads and installs `YQ_BIN`. The function
      never asks `command -v yq` or the `yq` in `PATH` whether a yq is installed.

11. **Bootstrap header mentions yq.**
    Given `install/bootstrap.sh`,
    when its header comment (the lines before `set -euo pipefail`) is read,
    then it contains `yq v4`.

12. **Manual setup names yq v4 and warns against `EXTRA_APT=yq`.**
    Given `docs/manual-setup.md`,
    when it is read,
    then it contains `yq v4`, saying the bootstrap installs it, and it contains `EXTRA_APT=yq`
    in a sentence saying not to use it because apt's `yq` is a different tool (kislyuk/yq)
    that fails with `jq: Unknown option -o=json`. Both sit in section "3. The server".

13. **Shell syntax.**
    Given the changed `install/bootstrap.sh`,
    when `bash -n` runs on it (the existing "Shell scripts" check in `tests/test.sh`),
    then it passes.

## Out of scope

- A yq option (opt-in or opt-out): yq v4 is always installed.
- Removing yq from the kit's own tests (`tests/test.sh` keeps its `yq` call and its header).
- A generic mechanism for pinned binaries or other tools.
- Any change under `.github/` or `.factory/`, `factory-guard.yml` included (yq v4 is already
  there in GitHub Actions).
- Servers other than Ubuntu 24.04, and architectures other than x86_64 and aarch64.
- Removing, or warning at run time about, an apt `yq` package already on the server.
- A test for Orca's own checksum path.

## Technical impact

- **Files involved:**
  - `install/bootstrap.sh`: the four `YQ_*` values next to the Orca ones, the `install_yq`
    function, its unconditional call after step 1, and a header line.
  - `docs/manual-setup.md`: step 3.2 (or a note next to it) about yq v4 and `EXTRA_APT=yq`.
  - `tests/test.sh`: a new section for the criteria above, written by the tests bot. Its `yq`
    call at line 90 and its header stay as they are.
  - `CHANGELOG.md`: a line in the release notes when the version is tagged, as usual.
- **Stored data:** none. No format of stored user data changes. The bootstrap writes one more
  file, `/usr/local/bin/yq`.
- **Dependencies:** every server set up or re-bootstrapped by the kit now gets a third-party
  binary, mikefarah/yq v4.55.1, from `https://github.com/mikefarah/yq/releases/download/`. The
  kit's own runtime code (`squad/render.py`, `squad/*.sh`) does not use yq, and the kit's tests
  already needed it. Still, users' servers get a new external download and a new executable on
  `PATH` that they did not have before. This spec treats that as a new runtime dependency (see
  Risks).
- **Updating yq later** means changing `YQ_VERSION` and both hashes together, taken from the new
  release's `checksums` file, as is done for Orca.

## Risks

- **`self-change` (applies):** the PR changes `install/bootstrap.sh`, which every squad's server
  runs. A human reads the diff.
- **`security` (applies):** the bootstrap downloads and installs an external executable as root.
  Mitigations: the version is pinned. The URL points at the `github.com/mikefarah/yq` release
  assets only, over HTTPS, and nothing in the URL comes from the environment. The sha256 is
  checked against a value fixed in the script before the binary is installed. On a mismatch or
  a failed download, nothing is installed and the bootstrap stops. The download goes to a
  temporary directory, and only a checked file is moved to `/usr/local/bin/yq`. Remaining risk:
  the hashes are only as trustworthy as the release they were read from when they were pinned.
- **`new-dependency` (applies):** yq is not a dependency of the kit's own code, but the bootstrap
  now always installs it on users' servers. It is flagged here so a human decides with that in
  mind.
- **`user-data` (does not apply):** no stored user data changes format or is erased.
  `/usr/local/bin/yq` is replaced only when its sha256 differs from the pinned one.

## Open questions

None.
