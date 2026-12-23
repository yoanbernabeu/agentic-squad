#!/usr/bin/env bash
# Install the rendered squad: every existing bot gets its SOUL.md, the repo gets its labels.
# Bots that don't exist yet are listed: the foreman offers them, the owner accepts the cards.
# A prefixed squad's automations get their prefixed names first ("<bot_prefix>: <name>"): those
# still under the kit's base names are renamed in Orca (same id, same runs), and same-bot
# duplicates removed. Only this squad's bots are looked at; an unprefixed squad never calls Orca.
# The web board (board-web.sh), when installed, is rebuilt too.
# Run on the server, as orca, after render.sh (with the SQUAD_HOME it prints). Idempotent.
#
# When <kit>/bin/squad is there and has `apply` (the Go port, #59), this whole script is handed
# over to it: `squad apply --kit <kit>` does the same work, with the same outputs and exit codes.
# The code below runs when there is no binary, when it cannot be started or predates `apply`,
# and when SQUAD_APPLY_SHELL=1 is set.
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$KIT/bin/squad"
if [ "${SQUAD_APPLY_SHELL:-}" != 1 ] && [ -f "$BIN" ] && "$BIN" apply --help >/dev/null 2>&1; then
  exec "$BIN" apply --kit "$KIT" -- "$@"
fi
OUT="${SQUAD_HOME:-$HOME/.squad}"
BOTS="${ORCA_BOTS_DIR:-$HOME/.orca/bots}"
[ -d "$OUT/bots" ] || { echo "apply.sh: nothing rendered in $OUT, run render.sh first" >&2; exit 1; }
[ -f "$OUT/forge.py" ] || { echo "apply.sh: no forge.py in $OUT (the forge helper), run render.sh first" >&2; exit 1; }
profile() { python3 -c 'import sys,yaml; print(str(yaml.safe_load(open(sys.argv[1])).get(sys.argv[2]) or ""))' "$OUT/project.yaml" "$1"; }
repo="$(profile repo)"
prefix="$(profile bot_prefix)"

if [ -n "$prefix" ]; then
  TMPD="$(mktemp -d)"; trap 'rm -rf "$TMPD"' EXIT
  orca_fail() { echo "apply.sh: cannot read the bots or automations from Orca ($1). Nothing was changed." >&2; exit 4; }
  orca-ide bot list --json > "$TMPD/bots.json" 2> "$TMPD/err" || orca_fail "orca-ide bot list: $(head -c 300 "$TMPD/err" | tr '\n' ' ')"
  orca-ide automations list --json > "$TMPD/autos.json" 2> "$TMPD/err" \
    || orca_fail "orca-ide automations list: $(head -c 300 "$TMPD/err" | tr '\n' ' ')"
  # The plan, one line per action: edit <id> <bot> <base name> <new name>, or remove <id> <bot> <name>.
  python3 - "$OUT/automations.yaml" "$prefix" "$TMPD/bots.json" "$TMPD/autos.json" > "$TMPD/plan" <<'PY' \
    || orca_fail "unexpected JSON"
import json, sys, yaml
rendered, prefix, bots_file, autos_file = sys.argv[1:]
try:
    bots = {b["name"]: b["id"] for b in json.load(open(bots_file))["result"]["bots"]}
    autos = [(a["id"], a["name"], a.get("createdAt"), a["bot"]["botId"])
             for a in json.load(open(autos_file))["result"]["automations"]]
except Exception:
    sys.exit(1)

def created(a):
    c = a[2]
    return (0, c, "") if isinstance(c, (int, float)) else (1, 0, str(c))

head = f"{prefix}: "
for entry in yaml.safe_load(open(rendered))["automations"]:
    bot, new = entry["bot"], entry["name"]
    if bot not in bots or not new.startswith(head):
        continue
    base = new[len(head):]
    mine = [a for a in autos if a[3] == bots[bot]]
    old = sorted((a for a in mine if a[1] == base), key=created)
    if not old:
        continue
    if not any(a[1] == new for a in mine):
        print("\t".join(("edit", old[0][0], bot, base, new)))
        old = old[1:]
    for a in old:
        print("\t".join(("remove", a[0], bot, base)))
PY
  while IFS=$'\t' read -r action id bot base new; do
    if [ "$action" = edit ]; then
      orca-ide automations edit "$id" --name "$new" >/dev/null
      echo "🔁 automation renamed: $bot \"$base\" → \"$new\""
    else
      orca-ide automations remove "$id" >/dev/null
      echo "🗑️  duplicate automation removed: $bot \"$base\" ($id)"
    fi
  done < "$TMPD/plan"
fi

missing=()
for dir in "$OUT"/bots/*; do  # not bots/*/: in the C locale it lists spec-review/ before spec/
  [ -d "$dir" ] || continue
  name="$(basename "$dir")"
  if [ -d "$BOTS/$name" ]; then
    cp "$dir/SOUL.md" "$BOTS/$name/SOUL.md"
    echo "✅ SOUL installed: $name"
  else
    missing+=("$name")
  fi
done

python3 - "$OUT/labels.yaml" <<'PY' | while IFS=$'\t' read -r name color desc; do
import sys, yaml
for l in yaml.safe_load(open(sys.argv[1]))["labels"]:
    print(f'{l["name"]}\t{l["color"]}\t{l["description"]}')
PY
  python3 "$OUT/forge.py" label-create -R "$repo" "$name" --color "$color" --description "$desc" >/dev/null
  echo "🏷️  label: $name"
done

# The web board, when the owner installed it: rebuilt from the kit, so an update reaches it too.
"$(dirname "$0")/board-web.sh" refresh || echo "⚠️  the web board was not refreshed (see above); the squad itself is applied"

if [ ${#missing[@]} -gt 0 ]; then
  echo "⏳ bots to create first: ${missing[*]}"
  exit 2
fi
echo "Squad applied to $repo."
