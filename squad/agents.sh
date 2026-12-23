#!/usr/bin/env bash
# Check the agents the squad's profile names (run on the server, as orca).
# Usage: agents.sh check   every agent the profile gives a bot or a worker is installed and signed in
#        agents.sh drift   every existing bot of the squad runs the agent the profile gives it
#
# The squad: SQUAD_HOME when set, else ~/.squad; its profile is the clone named in <home>/clone,
# read with `render.py --print-agents`. Exit codes: 0 fine, 1 an agent missing or signed out (or
# no profile), 2 usage, 4 Orca could not be read (nothing was checked). It only reads: it never
# creates, removes or edits a bot (`drift` warns, a bot is never re-created), and never calls gh.
#
# When <kit>/bin/squad is there and has `agents` (the Go port, #59), this whole script is handed
# over to it: `squad agents --kit <kit> check|drift` does the same work, with the same outputs
# and exit codes. The code below runs when there is no binary, when it cannot be started or
# predates `agents`, and when SQUAD_AGENTS_SHELL=1 is set.
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$KIT/bin/squad"
if [ "${SQUAD_AGENTS_SHELL:-}" != 1 ] && [ -f "$BIN" ] && "$BIN" agents --help >/dev/null 2>&1; then
  exec "$BIN" agents --kit "$KIT" -- "$@"
fi

case "${1:-}" in
  check|drift) MODE="$1" ;;
  *) echo "usage: agents.sh check|drift" >&2; exit 2 ;;
esac
[ "$#" -eq 1 ] || { echo "usage: agents.sh check|drift" >&2; exit 2; }

OUT="${SQUAD_HOME:-$HOME/.squad}"
[ -f "$OUT/clone" ] || { echo "agents.sh: no $OUT/clone: render the squad first (render.sh)" >&2; exit 1; }
CLONE="$(cat "$OUT/clone")"
TMPD="$(mktemp -d)"; trap 'rm -rf "$TMPD"' EXIT
python3 "$KIT/squad/render.py" --project "$CLONE" --print-agents > "$TMPD/agents" || exit 1

# orca_read <file> <what> <args...>: runs orca-ide <args> into <file>, or fails with exit 4.
orca_read() {
  local file="$1" what="$2"; shift 2
  orca-ide "$@" > "$file" 2> "$TMPD/err" && return 0
  echo "agents.sh: cannot read the $what from Orca (orca-ide $1 $2: $(head -c 300 "$TMPD/err" | tr '\n' ' ')). Nothing was checked." >&2
  exit 4
}

if [ "$MODE" = check ]; then
  orca_read "$TMPD/installed.json" "agents or accounts" agent installed --json
  orca_read "$TMPD/accounts.json" "agents or accounts" account list --json
  python3 - "$TMPD/agents" "$TMPD/installed.json" "$TMPD/accounts.json" <<'PY'
import json, sys
agents_file, installed_file, accounts_file = sys.argv[1:]

def unreadable(command):
    sys.stderr.write(f"agents.sh: cannot read the agents or accounts from Orca (orca-ide {command}: unexpected JSON). Nothing was checked.\n")
    sys.exit(4)

try:
    found = json.load(open(installed_file))["result"]["agents"]
    assert isinstance(found, list)
    installed = {a.get("id") for a in found if isinstance(a, dict)}
except Exception:
    unreadable("agent installed")
try:
    accounts = json.load(open(accounts_file))["result"]
    assert isinstance(accounts, dict)
except Exception:
    unreadable("account list")

agents = sorted({line.rstrip("\n").split("\t")[2] for line in open(agents_file) if line.strip()})
bad = []
for a in agents:
    entry = accounts.get(a)
    if a not in installed:
        print(f"❌ agent {a}: not installed on this server (orca-ide agent installed does not list it)")
        bad.append(a)
    elif isinstance(entry, dict) and isinstance(entry.get("accounts"), list):
        active = entry.get("activeAccountId")
        system = entry.get("systemDefault")
        if (isinstance(active, str) and active) or (isinstance(system, dict) and system.get("hasAuth") is True):
            print(f"✅ agent {a}: installed and signed in")
        else:
            print(f"❌ agent {a}: installed but not signed in (orca-ide account add --agent {a}, then orca-ide account select --agent {a})")
            bad.append(a)
    else:
        print(f"⚠️  agent {a}: installed; Orca cannot tell whether it is signed in: check it by hand")
if bad:
    sys.stdout.flush()
    sys.stderr.write(f"agents.sh: missing or signed out: {', '.join(bad)}\n")
    sys.exit(1)
PY
else
  orca_read "$TMPD/bots.json" "bots" bot list --json
  python3 - "$TMPD/agents" "$TMPD/bots.json" <<'PY'
import json, sys
agents_file, bots_file = sys.argv[1:]
try:
    found = json.load(open(bots_file))["result"]["bots"]
    assert isinstance(found, list)
    running = {b["name"]: b.get("agent") for b in found if isinstance(b, dict) and "name" in b}
except Exception:
    sys.stderr.write("agents.sh: cannot read the bots from Orca (orca-ide bot list: unexpected JSON). Nothing was checked.\n")
    sys.exit(4)

lines = [line.rstrip("\n").split("\t") for line in open(agents_file) if line.strip()]
# Only the role bots (those that start workers): the foreman is created by hand, never by a sync.
roles = {name for kind, name, _ in lines if kind == "worker"}
drift = []
for kind, name, agent in lines:
    if kind != "bot" or name not in roles or name not in running or running[name] == agent:
        continue
    now = running[name]
    drift.append(f"⚠️  bot {name} runs {now}, the profile says {agent}: it keeps {now}. The kit never re-creates "
                 f"a bot (its conversation history would be lost); to switch, remove it in Orca, then sync.")
print("\n".join(drift) if drift else "✅ every bot runs the agent the profile gives it")
PY
fi
