#!/usr/bin/env bash
# Update the kit on the server from its source repo (run on the server, as orca).
#   update.sh check   compare the installed kit with the latest version; changes nothing
#   update.sh apply   replace the installed kit with it, keeping a backup next to it
# After `apply`, the foreman of every squad on this server renders and applies it again ("sync").
# The squads: ~/.squad (a real folder), every ~/.squad-<bot_prefix>, and SQUAD_HOME when set.
#
# KIT_SOURCE  the kit's GitHub repo (default yoanbernabeu/agentic-squad): its latest release,
#             or its main branch if it has none yet.
# KIT_FROM    a folder holding the new kit, instead of downloading it (tests, forks offline).
# KIT_VERSION with KIT_FROM, the release that folder holds (default: local, no release).
#
# `apply` also fetches the new kit's `squad` binary into <kit>/bin/squad, checked against its
# release's SHA256SUMS (install/squad-binary.sh): a release without one keeps the forge helper on
# Python; an archive that does not match its checksum stops the update, nothing changed.
#
# When <kit>/bin/squad is there and has `update` (the Go port, #59), this whole script is handed
# over to it: `squad update --kit <kit> [check|apply]` does the same work, with the same outputs
# and exit codes (exec: no line of this file is read after that). The code below runs when there
# is no binary, when it cannot be started or predates `update`, and when SQUAD_UPDATE_SHELL=1 is
# set. Either way the new kit is reached only through its squad/render.py and its
# install/squad-binary.sh, as every older kit's update.sh reaches it: later kits keep both.
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$KIT/bin/squad"
if [ "${SQUAD_UPDATE_SHELL:-}" != 1 ] && [ -f "$BIN" ] && "$BIN" update --help >/dev/null 2>&1; then
  exec "$BIN" update --kit "$KIT" -- "$@"
fi
SRC="${KIT_SOURCE:-yoanbernabeu/agentic-squad}"
mode="${1:-check}"
case "$mode" in check|apply) ;; *) echo "usage: update.sh check|apply" >&2; exit 1 ;; esac
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT

# 1. Get the new kit.
if [ -n "${KIT_FROM:-}" ]; then
  NEW="$KIT_FROM"; ref="${KIT_VERSION:-local}"
else
  ref=$(curl -fsSL "https://api.github.com/repos/$SRC/releases/latest" 2>/dev/null \
    | python3 -c 'import sys,json; print(json.load(sys.stdin)["tag_name"])' 2>/dev/null || echo main)
  NEW="$TMP/new"; mkdir -p "$NEW"
  curl -fsSL "https://codeload.github.com/$SRC/tar.gz/$ref" | tar -xz -C "$NEW" --strip-components=1 \
    || { echo "update.sh: could not download $SRC@$ref" >&2; exit 1; }
fi
installed=$(cat "$KIT/.kit-version" 2>/dev/null || echo "unknown")

# 2. Compare, file by file.
# bin/ holds the fetched binary, never a file of the kit's repo, and a __pycache__ folder (at any
# depth) holds what Python compiled when the kit ran: neither is compared.
files() { (cd "$1" && find . -type f ! -path './.git/*' ! -path './bin/*' ! -path '*/__pycache__/*' ! -name .kit-version | sed 's|^\./||' | sort); }
files "$KIT" > "$TMP/old.txt"; files "$NEW" > "$TMP/new.txt"
{
  comm -13 "$TMP/old.txt" "$TMP/new.txt" | sed 's/^/added   /'
  comm -23 "$TMP/old.txt" "$TMP/new.txt" | sed 's/^/removed /'
  comm -12 "$TMP/old.txt" "$TMP/new.txt" | while IFS= read -r f; do
    cmp -s "$KIT/$f" "$NEW/$f" || echo "changed $f"
  done
} > "$TMP/diff.txt"

echo "Kit source: $SRC · installed: $installed · latest: $ref"
if [ ! -s "$TMP/diff.txt" ]; then
  echo "UP TO DATE: nothing to update."
  exit 0
fi

section() { # title, path pattern
  local lines; lines=$(grep -E "^[a-z]+ +($2)" "$TMP/diff.txt" || true)
  [ -n "$lines" ] && { echo; echo "## $1"; echo "$lines" | sed 's/^/- /'; }
  return 0
}
section "The squad (bots, labels, automations): applied by a sync" "squad/"
section "Your repo: copy these by hand, from templates/ to the root of the repo" "templates/\.github/"
section "Your repo, GitLab projects only: copy these by hand, from templates/ to the root of the project" "templates/\.gitlab/"
section "Your profile: new or changed options, see the changelog" "templates/\.factory/"
section "The server: run by hand, as root (install/bootstrap.sh is safe to run again)" "install/"
others=$(grep -cvE "^[a-z]+ +(squad/|templates/|install/)" "$TMP/diff.txt" || true)
[ "$others" -gt 0 ] && { echo; echo "## Other files (docs, website, skill): $others"; }

if [ -f "$NEW/CHANGELOG.md" ]; then
  news=$(diff "$KIT/CHANGELOG.md" "$NEW/CHANGELOG.md" 2>/dev/null | sed -n 's/^> //p' || true)
  [ -n "$news" ] && { echo; echo "## What's new (changelog)"; echo "$news"; }
fi

# 3. The new kit must render the profile of every squad on this server, or one would break on
#    its next sync. A squad: ~/.squad when it is a real folder with a clone file, every real
#    folder ~/.squad-<bot_prefix> with a clone file, then SQUAD_HOME, each once.
squads=()
seen=()
add_squad() {
  local real s; real="$(cd -P "$1" 2>/dev/null && pwd || echo "$1")"
  for s in ${seen[@]+"${seen[@]}"}; do [ "$s" = "$real" ] && return 0; done
  squads+=("$1"); seen+=("$real")
}
if [ -d "$HOME/.squad" ] && [ ! -L "$HOME/.squad" ] && [ -f "$HOME/.squad/clone" ]; then add_squad "$HOME/.squad"; fi
while IFS= read -r home; do
  [ -d "$home" ] && [ ! -L "$home" ] && [ -f "$home/clone" ] \
    && [[ "${home#"$HOME/.squad-"}" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]] && add_squad "$home"
done < <(for h in "$HOME"/.squad-*; do [ -e "$h" ] && echo "$h"; done | LC_ALL=C sort)
if [ -n "${SQUAD_HOME:-}" ]; then add_squad "$SQUAD_HOME"; fi

# The repo and foreman of a squad, from its rendered project.yaml ("?" when it cannot be read).
squad_info() {
  python3 - "$1/project.yaml" "$2" <<'PY' 2>/dev/null || { [ "$2" = repo ] && echo "?" || echo "the foreman of $1"; }
import sys, yaml
d = yaml.safe_load(open(sys.argv[1]))
prefix = str(d.get("bot_prefix") or "")
print(d["repo"] if sys.argv[2] == "repo" else (f"{prefix}-foreman" if prefix else "foreman"))
PY
}

blocked=0; i=0; foremen=""
for home in ${squads[@]+"${squads[@]}"}; do
  i=$((i + 1))
  foremen="${foremen:+$foremen, }$(squad_info "$home" foreman)"
  CLONE="$(cat "$home/clone" 2>/dev/null || true)"
  [ -n "$CLONE" ] || continue
  if ! err=$(python3 "$NEW/squad/render.py" --project "$CLONE" --out "$TMP/render-$i" --kit "$KIT" 2>&1 >/dev/null); then
    echo; echo "BLOCKED: the new kit cannot render the squad in $home ($(squad_info "$home" repo)). Fix its .factory/ first:"
    echo "$err"
    blocked=1
  fi
done
[ "$blocked" = 0 ] || exit 3

if [ "$mode" = check ]; then
  echo; echo "UPDATE AVAILABLE: run 'update.sh apply' to install it."
  exit 0
fi

# 4. Apply: the old kit is kept, so going back is one move.
backup="$KIT.bak-$(date +%Y%m%d-%H%M%S)"
rm -rf "$KIT.new"; cp -R "$NEW" "$KIT.new"; rm -rf "$KIT.new/bin"
# The new kit's binary, from its release: a mismatch with SHA256SUMS changes nothing.
if [ -f "$KIT.new/install/squad-binary.sh" ] && ! bash "$KIT.new/install/squad-binary.sh" "$ref"; then
  rm -rf "$KIT.new"
  echo "update.sh: the squad binary of $ref was refused: nothing changed." >&2
  exit 1
fi
mv "$KIT" "$backup"
mv "$KIT.new" "$KIT"
echo "$ref" > "$KIT/.kit-version"
echo; echo "UPDATED to $ref. Previous kit kept in $backup. Next: sync every squad on this server: ${foremen:-every foreman}."
