#!/usr/bin/env bash
# Parity of `squad forge` with squad/forge.py (#59, step 1): runs the kit's bash suite with every
# forge.py call going to the Go binary instead.
#
#   scripts/forge-parity.sh                 the whole suite (tests/test.sh), TEST_JOBS=3 by default
#   scripts/forge-parity.sh <group>...      only these sections, as test.sh's T_GROUPS writes them
#                                           (e.g. "-base forge_helper"), for a quick loop
#
# It builds the binary, copies the kit into a temporary folder, and replaces the main block of the
# copy's squad/forge.py (`handover(...)`, then `main(...)`) with a run of
# `squad forge` (an argv list, its exit code passed through), its home being the folder of that
# forge.py: every call goes to the binary, whether a home has bin/squad or not. Everything else
# in forge.py stays: its docstring and the names render.py imports. Needs go, and what
# tests/test.sh needs.
#
# Since #59 step 1b the suite no longer checks forge.py's own behaviour (the Go contract and rules
# tests do): parity now runs, through the binary, what still calls forge.py end to end: every
# rendered precheck, apply.sh's label creation and the multi-bot scenarios. The few checks the
# binary cannot pass by design (the handover to a fake bin/squad, and the checks derived from
# them) are listed, by exact name, in scripts/forge-parity.expected. The whole suite passes
# parity when the checks that fail are exactly those: a new failure, or a listed one that passes,
# fails the run.
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d)"; trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/bin" "$WORK/kit"
(cd "$KIT" && go build -o "$WORK/bin/squad" ./cmd/squad)
cp -a "$KIT/." "$WORK/kit/"
python3 - "$WORK/kit/squad/forge.py" "$WORK/bin/squad" <<'PY'
import sys
path, binary = sys.argv[1], sys.argv[2]
text = open(path, encoding="utf-8").read()
tail = ('if __name__ == "__main__":\n    rc = handover(sys.argv[1:])\n'
        '    sys.exit(main(sys.argv[1:]) if rc is None else rc)\n')
if not text.endswith(tail):
    sys.exit("forge-parity: squad/forge.py does not end with the expected main call")
shim = ('if __name__ == "__main__":\n'
        '    os.environ["SQUAD_HOME"] = HERE\n'
        f'    rc = subprocess.run([{binary!r}, "forge", *sys.argv[1:]], check=False).returncode\n'
        '    sys.exit(128 - rc if rc < 0 else rc)\n')
open(path, "w", encoding="utf-8").write(text[:-len(tail)] + shim)
PY
export TEST_JOBS="${TEST_JOBS:-3}"
if [ "$#" -eq 0 ]; then
  bash "$WORK/kit/tests/test.sh" 2>&1 | tee "$WORK/suite.out" || true
  sed 's/\x1b\[[0-9;]*m//g' "$WORK/suite.out" | sed -n 's/^  ✗ //p' | sort -u > "$WORK/failed"
  grep -v '^#\( \|$\)' "$KIT/scripts/forge-parity.expected" | grep . | sort -u > "$WORK/expected"
  grep -q '^All [0-9]* checks passed\.$\|^[0-9]* of [0-9]* checks failed\.$' "$WORK/suite.out" ||
    { echo "forge-parity: the suite did not run to its end" >&2; exit 1; }
  echo
  status=0
  if comm -23 "$WORK/failed" "$WORK/expected" | grep -q .; then
    echo "forge-parity: these checks fail with the binary and pass with forge.py:" >&2
    comm -23 "$WORK/failed" "$WORK/expected" | sed 's/^/  /' >&2
    status=1
  fi
  if comm -13 "$WORK/failed" "$WORK/expected" | grep -q .; then
    echo "forge-parity: these checks are listed in scripts/forge-parity.expected but pass: remove them from the list" >&2
    comm -13 "$WORK/failed" "$WORK/expected" | sed 's/^/  /' >&2
    status=1
  fi
  [ "$status" = 1 ] || echo "forge-parity: parity holds: the only failures are the $(wc -l < "$WORK/expected") checks of scripts/forge-parity.expected"
  exit "$status"
fi
# Only some groups: each runs as test.sh runs one group, then its checks are printed.
status=0
for group in "$@"; do
  run="$WORK/run.$RANDOM"; mkdir "$run"
  TEST_GROUP="$group" TEST_GROUP_RUN="$run" bash "$WORK/kit/tests/test.sh" < /dev/null || status=1
  for s in $group; do
    case "$s" in -*) continue ;; esac
    [ -f "$run/$s.done" ] || { echo "forge-parity: $s did not finish" >&2; status=1; }
    tr '\036' '\n' < "$run/$s.out" | sed -n 's/^P/  ✓ /p; s/^F/  ✗ /p'
    if tr '\036' '\n' < "$run/$s.out" | grep -q '^F'; then status=1; fi
  done
done
exit "$status"
