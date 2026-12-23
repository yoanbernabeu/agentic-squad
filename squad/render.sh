#!/usr/bin/env bash
# Refresh the reference clone and render the squad into its home (run on the server, as orca).
# Usage: render.sh [<repo-clone>]   (default: the clone named in <home>/clone)
#
# The home: SQUAD_HOME when set, else the profile's own home: ~/.squad for an unprefixed squad,
# ~/.squad-<bot_prefix> for a prefixed one, so several squads on one server never mix.
# A prefixed squad still rendered into ~/.squad by an older kit is moved to its own home, and
# ~/.squad becomes a link to it (the old foreman's commands reach the new home through it).
# render.py refuses a home that holds another squad; then nothing is written.
#
# When <kit>/bin/squad is there and has `render` (the Go port, #59), this whole script is handed
# over to it: `squad render --kit <kit> [<repo-clone>]` does the same work, with the same outputs
# and exit codes. The code below runs when there is no binary, when it cannot be started or
# predates `render`, and when SQUAD_RENDER_PYTHON=1 is set.
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$KIT/bin/squad"
if [ "${SQUAD_RENDER_PYTHON:-}" != 1 ] && [ -f "$BIN" ] && "$BIN" render --help >/dev/null 2>&1; then
  exec "$BIN" render --kit "$KIT" -- "$@"
fi
RENDER=(python3 "$KIT/squad/render.py")

if [ -n "${SQUAD_HOME:-}" ]; then
  OUT="$SQUAD_HOME"
  CLONE="${1:-$(cat "$OUT/clone" 2>/dev/null || true)}"
else
  OUT=""
  CLONE="${1:-$(cat "$HOME/.squad/clone" 2>/dev/null || true)}"
fi
[ -n "$CLONE" ] && [ -d "$CLONE/.git" ] || { echo "render.sh: give the path of the repo clone" >&2; exit 1; }
git -C "$CLONE" pull --ff-only --quiet

if [ -z "$OUT" ]; then
  # The profile is checked by render.py before any path is built, created or moved.
  OUT="$("${RENDER[@]}" --project "$CLONE" --print-home)" || exit 1
  # Built like render.py builds OUT (pathlib), so a HOME with a trailing slash compares equal.
  OLD="$(python3 -c 'import os, pathlib; print(pathlib.Path(os.environ["HOME"]) / ".squad")')"
  # Never migrate a folder onto itself (OUT may not exist yet: realpath resolves what does).
  same_folder() { python3 -c 'import os, sys; sys.exit(os.path.realpath(sys.argv[1]) != os.path.realpath(sys.argv[2]))' "$1" "$2"; }
  if [ "$OUT" = "$OLD" ]; then
    # An unprefixed squad needs the folder itself: a link left by a migration goes (never its target).
    if [ -L "$OLD" ]; then rm "$OLD"; fi
  elif [ -d "$OLD" ] && [ ! -L "$OLD" ] && ! same_folder "$OUT" "$OLD" \
      && [ "$("${RENDER[@]}" --project "$CLONE" --claim "$OLD" 2>/dev/null || true)" = same ]; then
    # This prefixed squad still lives in ~/.squad: move it to its own home.
    target="$("${RENDER[@]}" --project "$CLONE" --claim "$OUT")" || exit 1
    if [ "$target" = absent ]; then
      if [ -d "$OUT" ]; then rmdir "$OUT"; fi
      mv "$OLD" "$OUT"
      ln -s "$OUT" "$OLD"
      echo "Moved $OLD to $OUT (this squad's own home)."
    else
      backup="$OLD.bak-$(date +%Y%m%d-%H%M%S)"
      mv "$OLD" "$backup"
      ln -s "$OUT" "$OLD"
      echo "Moved $OLD to $backup: this squad's own home $OUT already exists."
    fi
  fi
fi

"${RENDER[@]}" --project "$CLONE" --out "$OUT" --kit "$KIT"
echo "$CLONE" > "$OUT/clone"
echo "Next: SQUAD_HOME=$OUT $KIT/squad/apply.sh"
