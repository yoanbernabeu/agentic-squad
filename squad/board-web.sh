#!/usr/bin/env bash
# The squad's web board, read-only, tailnet only (run on the server, as orca).
# Usage: board-web.sh install|refresh|status|remove
#
# Kept so that the foreman's SOUL, the docs and older kits can call it by path: the work is the
# kit's own binary, `squad board-web` (#59), run with the same arguments; its output and exit code are
# this script's. No binary (squad-binary.sh could not install one): one message, exit 1.
KIT="$(cd "$(dirname "$0")/.." && pwd)" || exit 1
"$KIT/bin/squad" version >/dev/null 2>&1 || {
  echo "board-web.sh: no working squad binary in $KIT/bin (the kit needs it): run bash $KIT/install/squad-binary.sh, then run this again" >&2
  exit 1
}
exec "$KIT/bin/squad" board-web --kit "$KIT" -- "$@"
