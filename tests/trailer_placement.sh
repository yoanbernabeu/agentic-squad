# Acceptance tests for #21: where the Factory-Role trailer goes, and the guard's hint when a
# Factory-Role line is not parsed as a trailer. Sourced by tests/test.sh, which provides KIT,
# TMP, check/ok/ko, and has already rendered the blank template into $TMP/out2.

echo "Factory-Role trailer placement (#21)"
TP="$TMP/tp"; mkdir -p "$TP"
HINT='Factory-Role line found but not parsed as a trailer: move it into the final trailer block'
TPL_GUARD="$KIT/templates/.github/workflows/factory-guard.yml"
GH_GUARD="$KIT/.github/workflows/factory-guard.yml"

# --- Docs: fenced examples --------------------------------------------------------------------
# tp_example FILE ROLE_REGEX: some fenced code block has a line `Factory-Role: <role>` directly
# followed by `Co-Authored-By: `, the line before it blank, and only `Key: value` lines after.
# tp_no_bad_example FILE: no fenced block puts a blank line between `Factory-Role:` and a
# following trailer line.
cat > "$TP/examples.py" <<'PY'
import re, sys
mode, path = sys.argv[1], sys.argv[2]
role = sys.argv[3] if len(sys.argv) > 3 else r".+"
lines = open(path, encoding="utf-8").read().split("\n")
# Fenced blocks, each line with the fence's own indentation removed (a block may sit in a list).
blocks, cur, fence, ind = [], None, None, 0
for l in lines:
    s = l.strip()
    if cur is None:
        m = re.match(r"^( *)(```+|~~~+)", l)
        if m:
            cur, ind, fence = [], len(m.group(1)), m.group(2)
    elif s.startswith(fence[:3]) and s.strip("`~") == "":
        blocks.append(cur); cur = None
    else:
        cur.append("" if s == "" else (l[ind:] if l[:ind].strip() == "" else l))
trailer = re.compile(r"^[A-Za-z0-9][A-Za-z0-9-]*: .+$")
fr = re.compile(r"^Factory-Role: (" + role + r")$")
if mode == "good":
    for b in blocks:
        for i, l in enumerate(b):
            if (fr.match(l) and i > 0 and b[i - 1] == "" and i + 1 < len(b)
                    and b[i + 1].startswith("Co-Authored-By: ")
                    and all(trailer.match(x) for x in b[i + 2:] if x != "") and "" not in b[i + 2:]):
                sys.exit(0)
    sys.exit(1)
else:  # bad: a blank line between Factory-Role: and the next trailer
    for b in blocks:
        for i, l in enumerate(b):
            if re.match(r"^Factory-Role[ \t]*:", l, re.I):
                j = i + 1
                while j < len(b) and b[j] == "":
                    j += 1
                if j > i + 1 and j < len(b) and trailer.match(b[j]):
                    sys.exit(1)
    sys.exit(0)
PY
tp_example()        { python3 "$TP/examples.py" good "$1" "$2"; }
tp_no_bad_example() { python3 "$TP/examples.py" bad "$1"; }
tp_words()          { grep -qi 'final trailer block' "$1" && grep -qi 'no blank line' "$1"; }

COMMON="$KIT/squad/bots/COMMON.md"
awk '/^\*\*Style\*\*/{on=1; print; next} on && /^\*\*[^*]+\*\*$/{on=0} on' "$COMMON" > "$TP/style.md"
awk '/^## The guard/{on=1; print; next} on && /^## /{on=0} on' "$KIT/docs/configuration.md" > "$TP/guard-section.md"

check "AC1 — COMMON.md Style section still asks for 'Factory-Role: <your role>'" "grep -qF 'Factory-Role: <your role>' '$TP/style.md'"
check "AC1 — COMMON.md says 'final trailer block' and 'no blank line'" "tp_words '$COMMON'"
check "AC1 — COMMON.md has a fenced example: blank, Factory-Role:, Co-Authored-By:, trailers only" "tp_example '$COMMON' '.+'"
check "AC1 — COMMON.md has no example with a blank line after Factory-Role:" "tp_no_bad_example '$COMMON'"
check "AC1 — the blank template still renders with no placeholder left" "[ -d '$TMP/out2/bots' ] && ! grep -rn '{{' '$TMP/out2'"
for r in spec tests dev; do
  check "AC1 — rendered bots/$r/SOUL.md contains 'final trailer block'" "grep -q 'final trailer block' '$TMP/out2/bots/$r/SOUL.md'"
done

for r in dev spec tests; do
  f="$KIT/docs/bots/$r.md"
  check "AC2 — docs/bots/$r.md says 'final trailer block' and 'no blank line'" "tp_words '$f'"
  check "AC2 — docs/bots/$r.md has a correct fenced example with 'Factory-Role: $r'" "tp_example '$f' '$r'"
  check "AC2 — docs/bots/$r.md has no example with a blank line after Factory-Role:" "tp_no_bad_example '$f'"
done
check "AC2 — docs/configuration.md says 'final trailer block' and 'no blank line'" "tp_words '$KIT/docs/configuration.md'"
check "AC2 — docs/configuration.md 'The guard' has a correct fenced example (tests or spec)" "tp_example '$TP/guard-section.md' 'tests|spec'"
check "AC2 — docs/configuration.md has no example with a blank line after Factory-Role:" "tp_no_bad_example '$KIT/docs/configuration.md'"

tp_main() { git -C "$KIT" rev-parse -q --verify origin/main^{commit} >/dev/null 2>&1; }
for r in dev spec tests; do
  f="$KIT/squad/bots/$r/SOUL.md"
  check "AC3 — squad/bots/$r/SOUL.md still asks for 'Factory-Role: $r'" "grep -qF 'Factory-Role: $r' '$f'"
  check "AC3 — squad/bots/$r/SOUL.md has no example with a blank line after Factory-Role:" "tp_no_bad_example '$f'"
  if tp_main; then
    check "AC3 — squad/bots/$r/SOUL.md unchanged vs origin/main, or its example follows the rule" \
      "git -C '$KIT' show origin/main:squad/bots/$r/SOUL.md | cmp -s - '$f' || tp_example '$f' '$r'"
  else
    echo "  - AC3 — squad/bots/$r/SOUL.md vs origin/main: skipped (origin/main not available)"
  fi
done

# --- The guard: static checks, on both copies -------------------------------------------------
for gf in "$TPL_GUARD" "$GH_GUARD"; do
  n="${gf#"$KIT"/}"; key="$(echo "$n" | tr '/.' '__')"
  yq '.jobs.guard.steps[1].run' "$gf" > "$TP/$key.sh"
  sed -n '1,/^name:/p' "$gf" > "$TP/$key.header"
  check "AC4 — $n: role read with %(trailers:key=Factory-Role,valueonly)" \
    "grep -E '(^|[^A-Za-z_])role=' '$TP/$key.sh' | grep -qF '%(trailers:key=Factory-Role,valueonly)'"
  check "AC4 — $n: exactly one command assigns role" \
    "[ \"\$(grep -cE '(^|[^A-Za-z_])role=' '$TP/$key.sh')\" = 1 ]"
  check "AC4 — $n: no grep/sed/awk/%b/%B feeds role, lane or who" \
    "! grep -E '(^|[^A-Za-z_])(role|lane|who)=' '$TP/$key.sh' | grep -qE 'grep|sed|awk|%[bB]|--format=%b'"
  check "AC4 — $n: the header comment still describes the Factory-Role trailer" \
    "grep -E '^#' '$TP/$key.header' | grep -q 'Factory-Role'"
done

check "AC11 — the two guard copies are byte-identical" "cmp '$TPL_GUARD' '$GH_GUARD'"
for gf in "$TPL_GUARD" "$GH_GUARD"; do
  n="${gf#"$KIT"/}"
  check "AC11 — $n contains the hint text exactly once" "[ \"\$(grep -oF '$HINT' '$gf' | wc -l)\" = 1 ]"
  check "AC11 — $n still reads %(trailers:key=Factory-Role,valueonly)" "grep -qF '%(trailers:key=Factory-Role,valueonly)' '$gf'"
done

# --- The guard: behaviour, on both copies -----------------------------------------------------
# Today's guard, for the "output as today" comparisons: the one on origin/main.
TP_TODAY=""
if tp_main && git -C "$KIT" show origin/main:templates/.github/workflows/factory-guard.yml > "$TP/today.yml" 2>/dev/null; then
  yq '.jobs.guard.steps[1].run' "$TP/today.yml" > "$TP/today.sh" && TP_TODAY="$TP/today.sh"
fi

R="$TP/repo"; git init -q -b main "$R"
git -C "$R" config user.email t@t; git -C "$R" config user.name t
mkdir -p "$R/.factory"
printf 'paths:\n  specs: docs/specs/\n  tests: tests/\n  protected: [.github/, .factory/]\n' > "$R/.factory/project.yaml"
git -C "$R" add -A; git -C "$R" commit -qm init; TP_BASE=$(git -C "$R" rev-parse HEAD)
CAB='Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>'
# tp_commit FILE MESSAGE: one commit, from a fresh branch on BASE, message written with -F.
tp_commit() {
  git -C "$R" checkout -q -B "tp$RANDOM" "$TP_BASE"
  mkdir -p "$R/$(dirname "$1")"; echo x >> "$R/$1"; git -C "$R" add -A
  printf '%s' "$2" > "$TP/msg"; git -C "$R" commit -q -F "$TP/msg"
  TP_SHA7=$(git -C "$R" rev-parse --short=7 HEAD); TP_SUBJ=$(git -C "$R" log -1 --format=%s)
}
# tp_run SCRIPT REF OUT: run a guard script on the current commit; writes OUT and OUT.rc.
# The guard keeps the base profile in /tmp/project.yaml; other runs on the same machine write
# that file too, so each run here uses a private copy of the script with its own path.
tp_run() {
  sed "s#/tmp/project.yaml#$TP/project.yaml#g" "$1" > "$TP/run.sh"
  if (cd "$R" && BASE="$TP_BASE" HEAD="$(git rev-parse HEAD)" REF="$2" bash "$TP/run.sh") > "$3" 2>&1
  then echo 0 > "$3.rc"; else echo $? > "$3.rc"; fi
}
O="$TP/out"
rc0()      { [ "$(cat "$O.rc")" = 0 ]; }
rcfail()   { [ "$(cat "$O.rc")" != 0 ]; }
has()      { grep -qxF -- "$1" "$O"; }
no_hint()  { ! grep -qF "$HINT" "$O"; }
err_hint() { has "::error::$HINT"; }
warn_only(){ has "::warning::$HINT" && ! grep -F "$HINT" "$O" | grep -qv '^::warning::'; }
hint_after_files() { # the ::error:: hint comes after the commit's file list
  h=$(grep -nxF "::error::$HINT" "$O" | head -1 | cut -d: -f1); f=$(grep -n '^  - ' "$O" | tail -1 | cut -d: -f1)
  [ -n "$h" ] && [ -n "$f" ] && [ "$h" -gt "$f" ]; }
# as_today: the output, hint lines removed, equals today's guard on the same commit and status.
as_today() {
  [ -n "$TP_TODAY" ] || return 0
  tp_run "$TP_TODAY" "$1" "$TP/today.out"
  grep -vF "$HINT" "$O" > "$TP/stripped" || true
  cmp -s "$TP/stripped" "$TP/today.out" && [ "$(cat "$O.rc")" = "$(cat "$TP/today.out.rc")" ]
}
exactly_today() { [ -n "$TP_TODAY" ] || return 0; tp_run "$TP_TODAY" "$1" "$TP/today.out"; cmp -s "$O" "$TP/today.out" && [ "$(cat "$O.rc")" = "$(cat "$TP/today.out.rc")" ]; }
[ -n "$TP_TODAY" ] || echo "  - origin/main not available: the comparisons with today's guard are skipped"

SHAPE18=$(printf 'test: add acceptance tests for #18\n\nFactory-Role: tests\n\n%s\n' "$CAB")
GOOD=$(printf 'test: add acceptance tests for #18\n\nFactory-Role: tests\n%s\n' "$CAB")
for gf in "$TPL_GUARD" "$GH_GUARD"; do
  n="${gf#"$KIT"/}"; key="$(echo "$n" | tr '/.' '__')"; GS="$TP/$key.sh"
  F=factory/1-a

  tp_commit tests/a.test.js "$SHAPE18"; tp_run "$GS" "$F" "$O"
  check "AC5 — $n: #18-shaped commit is held to the dev lane (exits non-zero)" "rcfail"
  check "AC5 — $n: #18 shape keeps the '(no role)' ::error:: line and the file list" \
    "has '::error::Commit $TP_SHA7 (no role) \"$TP_SUBJ\" leaves its lane:' && has '  - tests/a.test.js'"
  check "AC5 — $n: #18-shaped commit gets the ::error:: hint" "err_hint"
  check "AC5 — $n: the hint comes after the commit's file list" "hint_after_files"
  check "AC5 — $n: #18 shape, output without the hint is today's" "err_hint && as_today $F"

  tp_commit tests/a.test.js "$(printf 'test: add acceptance tests for #18\n\n  Factory-Role: tests\n\n%s\n' "$CAB")"; tp_run "$GS" "$F" "$O"
  check "AC5 — $n: indented Factory-Role line is held to the dev lane, no hint" \
    "rcfail && has '::error::Commit $TP_SHA7 (no role) \"$TP_SUBJ\" leaves its lane:' && no_hint"

  tp_commit docs/specs/1-a.md "$(printf 'docs: add spec for #18\n\nFactory-Role: spec\n\n%s\n' "$CAB")"; tp_run "$GS" "$F" "$O"
  check "AC5 — $n: #18 shape with spec and a specs file: non-zero, '(no role)' error, ::error:: hint" \
    "rcfail && has '::error::Commit $TP_SHA7 (no role) \"$TP_SUBJ\" leaves its lane:' && has '  - docs/specs/1-a.md' && err_hint"

  tp_commit tests/a.test.js "$GOOD"; tp_run "$GS" "$F" "$O"
  check "AC6 — $n: correct shape passes with (tests) and no hint" \
    "rc0 && has '✅ $TP_SHA7 (tests) \"$TP_SUBJ\"' && no_hint"
  tp_commit tests/a.test.js "$(printf 'test: add acceptance tests for #18\n\nfactory-role: tests\n%s\n' "$CAB")"; tp_run "$GS" "$F" "$O"
  check "AC6 — $n: lower-case factory-role in the final block passes with (tests), no hint" \
    "rc0 && has '✅ $TP_SHA7 (tests) \"$TP_SUBJ\"' && no_hint"

  tp_commit tests/a.test.js "$(printf 'test: change the tests\n\nNo role here.\n\n%s\n' "$CAB")"; tp_run "$GS" "$F" "$O"
  check "AC7 — $n: no Factory-Role line: non-zero, '(no role)' error and file list, no hint" \
    "rcfail && has '::error::Commit $TP_SHA7 (no role) \"$TP_SUBJ\" leaves its lane:' && has '  - tests/a.test.js' && no_hint"
  check "AC7 — $n: no Factory-Role line: output exactly today's" "exactly_today $F"

  for r in dev tests; do
    tp_commit src/a.js "$(printf 'feat: a change\n\nFactory-Role: %s\n\n%s\n' "$r" "$CAB")"; tp_run "$GS" "$F" "$O"
    check "AC8 — $n: dev-lane commit with a misplaced 'Factory-Role: $r' passes as (no role)" \
      "rc0 && has '✅ $TP_SHA7 (no role) \"$TP_SUBJ\"'"
    check "AC8 — $n: misplaced 'Factory-Role: $r' on a passing commit gets the hint as ::warning:: only" "warn_only"
    check "AC8 — $n: misplaced 'Factory-Role: $r', output without the hint is today's" "warn_only && as_today $F"
  done

  tp_commit tests/a.test.js "$SHAPE18"; tp_run "$GS" fix/typo "$O"
  check "AC9 — $n: off a squad branch the #18 shape passes with no hint" "rc0 && no_hint"
  check "AC9 — $n: off a squad branch, output exactly today's" "exactly_today fix/typo"

  tp_commit tests/a.test.js "$(printf 'test: add acceptance tests for #18\n\nFactory-Role: dev\n\nFactory-Role: tests\n%s\n' "$CAB")"; tp_run "$GS" "$F" "$O"
  check "AC10 — $n: a real trailer wins over a stray line: (tests), exit 0, no hint" \
    "rc0 && has '✅ $TP_SHA7 (tests) \"$TP_SUBJ\"' && no_hint"
  tp_commit tests/a.test.js "$(printf 'test: add acceptance tests for #18\n\nFactory-Role: qa\n%s\n' "$CAB")"; tp_run "$GS" "$F" "$O"
  check "AC10 — $n: unknown role 'qa' keeps today's ::warning::Unknown role and gets no hint" \
    "has \"::warning::Unknown role 'qa' on $TP_SHA7\" && no_hint && exactly_today $F"
done

# --- Tests and changelog ----------------------------------------------------------------------
# AC12: every check of today's factory-guard section is still in tests/test.sh, unchanged.
if tp_main && git -C "$KIT" show origin/main:tests/test.sh > "$TP/test.main.sh" 2>/dev/null; then
  tp_fg() { awk '/^echo "factory-guard"$/{on=1} on && /^cd "\$KIT"$/{on=0} on' "$1"; }
  tp_fg "$TP/test.main.sh" > "$TP/fg.main"
  check "AC12 — every factory-guard line of origin/main's tests/test.sh is still there, unchanged" \
    "[ -s '$TP/fg.main' ] && tp_fg '$KIT/tests/test.sh' | cmp -s - '$TP/fg.main'"
else
  echo "  - AC12 — comparison with origin/main's factory-guard section: skipped (origin/main not available)"
fi
check "AC12 — the new #18-shape, correct-shape and cmp cases are in the suite" \
  "grep -q 'AC5 — ' '$KIT/tests/trailer_placement.sh' && grep -q 'AC6 — ' '$KIT/tests/trailer_placement.sh' && grep -q 'AC11 — the two guard copies are byte-identical' '$KIT/tests/trailer_placement.sh' && grep -q 'tests/trailer_placement.sh' '$KIT/tests/test.sh'"

awk '/^## Unreleased/{on=1; next} on && /^## /{on=0} on' "$KIT/CHANGELOG.md" > "$TP/unreleased.md"
# Each entry ("- ..." plus its continuation lines) under ### Added / Changed / Fixed, on one line.
awk '/^### /{h=$0; next} /^- /{if (e) print e; e=($0 ~ /./ && h ~ /^### (Added|Changed|Fixed)$/) ? $0 : ""; next} /^  /{if (e) e=e " " $0; next} {if (e) print e; e=""} END{if (e) print e}' \
  "$TP/unreleased.md" > "$TP/entries.txt"
check "AC13 — CHANGELOG Unreleased has a Factory-Role line: where the trailer goes, and the guard names a misplaced line" \
  "grep -F 'Factory-Role' '$TP/entries.txt' | grep -i 'misplaced' | grep -i 'guard' | grep -qiE 'where|placement|trailer block'"

cd "$KIT"
