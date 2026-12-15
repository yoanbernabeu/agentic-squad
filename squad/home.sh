# Which folder holds the squad? Sourced by render.sh, apply.sh and update.sh.
# Each squad has its own: ~/.squad, or ~/.squad-<bot_prefix> when its profile sets a prefix.

# The folders of the squads rendered on this server, one per line.
squad_homes() {
  local d
  for d in "$HOME/.squad" "$HOME"/.squad-*; do
    if [ -f "$d/clone" ]; then echo "$d"; fi
  done
}

# SQUAD_HOME if set, else the only squad of this server. With several, never guess.
squad_home() {
  local homes
  if [ -n "${SQUAD_HOME:-}" ]; then echo "$SQUAD_HOME"; return 0; fi
  homes="$(squad_homes)"
  if [ "$(printf '%s\n' "$homes" | wc -l)" -gt 1 ]; then
    { echo "Several squads on this server: set SQUAD_HOME to the folder of yours."; echo "$homes"; } >&2
    return 1
  fi
  echo "${homes:-$HOME/.squad}"
}
