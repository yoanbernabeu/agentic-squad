#!/usr/bin/env bash
# Refresh the reference clone and render the squad into its folder (run on the server, as orca):
# ~/.squad, or ~/.squad-<bot_prefix> when the profile sets a prefix. SQUAD_HOME overrides it.
# Usage: render.sh [<repo-clone>]   (default: the clone this squad was last rendered from)
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
. "$KIT/squad/home.sh"
CLONE="${1:-}"
if [ -z "$CLONE" ]; then
  current="$(squad_home)"
  CLONE="$(cat "$current/clone" 2>/dev/null || true)"
fi
[ -n "$CLONE" ] && [ -d "$CLONE/.git" ] || { echo "render.sh: give the path of the repo clone" >&2; exit 1; }
CLONE="$(cd "$CLONE" && pwd)"
git -C "$CLONE" pull --ff-only --quiet

if [ -n "${SQUAD_HOME:-}" ]; then
  OUT="$SQUAD_HOME"
else
  prefix="$(python3 "$KIT/squad/render.py" --project "$CLONE" --print-prefix)"
  OUT="$HOME/.squad${prefix:+-$prefix}"
  # A prefixed squad installed before each squad had its own folder lives in ~/.squad: move it.
  if [ -n "$prefix" ] && [ ! -e "$OUT" ] && [ "$(cat "$HOME/.squad/clone" 2>/dev/null || true)" = "$CLONE" ]; then
    mv "$HOME/.squad" "$OUT"
    echo "Moved this squad's folder from $HOME/.squad to $OUT."
  fi
fi

# Never render over another squad.
other="$(cat "$OUT/clone" 2>/dev/null || true)"
if [ -n "$other" ] && [ -d "$other" ] && [ "$(cd "$other" && pwd)" != "$CLONE" ]; then
  echo "render.sh: $OUT already holds the squad of $other. Give this repo its own bot_prefix in .factory/project.yaml." >&2
  exit 1
fi

mkdir -p "$OUT"
echo "$CLONE" > "$OUT/clone"
python3 "$KIT/squad/render.py" --project "$CLONE" --out "$OUT" --kit "$KIT"
