#!/usr/bin/env bash
# Refresh the reference clone and render the squad into its home (run on the server, as orca).
# Usage: render.sh [<repo-clone>]   (default: the clone named in <home>/clone)
#
# Kept so that the foreman's SOUL, the docs and older kits can call it by path: the work is the
# kit's own binary, `squad render` (#59), run with the same arguments; its output and exit code are
# this script's. No binary (squad-binary.sh could not install one): one message, exit 1.
KIT="$(cd "$(dirname "$0")/.." && pwd)" || exit 1
"$KIT/bin/squad" version >/dev/null 2>&1 || {
  echo "render.sh: no working squad binary in $KIT/bin (the kit needs it): run bash $KIT/install/squad-binary.sh, then run this again" >&2
  exit 1
}
exec "$KIT/bin/squad" render --kit "$KIT" -- "$@"
