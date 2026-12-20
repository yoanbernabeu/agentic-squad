# Acceptance tests for #37: no test decides its result from the code before its change (the
# merge-base, a previous commit, origin/main, a diff against main). Sourced by tests/test.sh
# last, just before the summary, which provides KIT, TMP, check/ok/ko, $TMP/checks.txt and the
# rendered example project in $TMP/out.
#
# These checks never read the kit's git history themselves. The nested run of AC7 runs the
# suite in a copy with one commit and no remote; NPS_INNER=1 stops it from recursing.
#
# A parallel run of tests/test.sh starts that nested run first (NPS_EARLY=1, then this file is
# sourced and returns at once), so that it goes along with the outer one; AC7 waits for it, and
# still compares with every check of the outer run. With TEST_JOBS=1, AC7 runs it itself.

# nps_copy: the kit's files in $TMP/nps/kit, with one commit and no remote; N is its path.
nps_copy() {
  N="$TMP/nps/kit"; mkdir -p "$N"
  (cd "$KIT" && git ls-files -z -co --exclude-standard | xargs -0 tar -cf -) | tar -xf - -C "$N"
  (cd "$N" && git init -q -b main && git add -A && git -c user.name=t -c user.email=t@t commit -qm snapshot)
  N="$(cd "$N" && pwd)"
}
if [ -n "${NPS_EARLY:-}" ]; then
  nps_copy
  (cd "$N" && NPS_INNER=1 bash tests/test.sh > "$TMP/nps/inner.raw" 2>&1; echo $? > "$TMP/nps/inner.rc") &
  NPS_PID=$!
  return 0
fi

echo "Tests never compare with the code before their change (#37)"
NPS="$TMP/nps"; mkdir -p "$NPS"
NPS_PAT='merge-base|origin/main|HEAD~|git diff .*main|rev-parse.*main'
NPS_TP="$KIT/tests/trailer_placement.sh"
NPS_URL30='https://github.com/yoanbernabeu/agentic-squad/issues/30'
NPS_URL37='https://github.com/yoanbernabeu/agentic-squad/issues/37'
# The kit-path spellings, built so that this file never holds them literally.
NPS_K='$KIT'
NPS_KD="git -C \"$NPS_K\""; NPS_KS="git -C '$NPS_K'"

# --- Helpers ----------------------------------------------------------------------------------
cat > "$NPS/nps.py" <<'PY'
import re, sys

def text(p):
    return open(p, encoding="utf-8").read()

def collapse(s):
    return " ".join(s.split())

def code(l):
    return not l.lstrip().startswith("#")

mode = sys.argv[1]

if mode == "scan":
    # scan ROOT GREP_OUT: every hit of the scan pattern (grep -rnE, paths relative to ROOT) must
    # be in tests/fixtures/, in tests/no_past_state.sh, a comment, or a `git update-ref` line of
    # the factory-guard section of tests/test.sh. Prints the hits that are none of these.
    root, hits = sys.argv[2], sys.argv[3]
    fg = set()
    try:
        on = False
        for i, l in enumerate(text(root + "/tests/test.sh").split("\n"), 1):
            if l == 'echo "factory-guard"':
                on = True
            elif on and l == 'cd "$KIT"':
                on = False
            elif on and l.startswith("git update-ref"):
                fg.add(i)
    except FileNotFoundError:
        pass
    bad = []
    for h in text(hits).splitlines():
        path, n, line = h.split(":", 2)
        if path.startswith("tests/fixtures/") or path == "tests/no_past_state.sh":
            continue
        if not code(line):
            continue
        if path == "tests/test.sh" and int(n) in fg:
            continue
        bad.append(h)
    for h in bad:
        print(h)
    sys.exit(1 if bad else 0)

if mode == "kit-history":
    # kit-history FILE...: no code line reads the kit's history (git -C "$KIT"... or cd "$KIT"
    # then git, with a history subcommand on the same line).
    sub = r"\b(log|show|diff|merge-base|rev-parse|rev-list|describe|cat-file)\b"
    kit = r"""git -C ["']\$KIT\b"""
    cd = r"""cd ["']\$KIT["'/].*\bgit\b"""
    bad = []
    for p in sys.argv[2:]:
        for i, l in enumerate(text(p).split("\n"), 1):
            if not code(l):
                continue
            for m in re.finditer(kit, l):
                if re.search(sub, l[m.end():]):
                    bad.append(f"{p}:{i}:{l}")
                    break
            else:
                m = re.search(cd, l)
                if m and re.search(sub, l[m.end():]):
                    bad.append(f"{p}:{i}:{l}")
    for b in bad:
        print(b)
    sys.exit(1 if bad else 0)

if mode == "noncomment-match":
    # noncomment-match REGEX FILE: some code line matches REGEX (exit 0), none (exit 1).
    rx = re.compile(sys.argv[2])
    sys.exit(0 if any(code(l) and rx.search(l) for l in text(sys.argv[3]).split("\n")) else 1)

if mode == "tests-soul":
    # tests-soul FILE PHRASE...: a bullet of step 2's list holds every phrase (whitespace collapsed).
    lines = text(sys.argv[2]).split("\n")
    try:
        a = next(i for i, l in enumerate(lines) if l.startswith("2. "))
        b = next(i for i in range(a + 1, len(lines)) if lines[i].startswith("3. "))
    except StopIteration:
        sys.exit(1)
    bullets, cur = [], None
    for l in lines[a + 1:b]:
        if re.match(r"^\s+- ", l):
            if cur is not None:
                bullets.append(cur)
            cur = l
        elif cur is not None:
            cur += "\n" + l
    if cur is not None:
        bullets.append(cur)
    sys.exit(0 if any(all(w in collapse(x) for w in sys.argv[3:]) for x in bullets) else 1)

if mode == "item":
    # item FILE START PHRASE...: the text from the line starting START up to the next line
    # starting `3. ` holds every phrase (whitespace collapsed).
    lines = text(sys.argv[2]).split("\n")
    start = sys.argv[3]
    try:
        a = next(i for i, l in enumerate(lines) if l.startswith(start))
    except StopIteration:
        sys.exit(1)
    b = next((i for i in range(a + 1, len(lines)) if lines[i].startswith("3. ")), len(lines))
    item = collapse("\n".join(lines[a:b]))
    sys.exit(0 if all(w in item for w in sys.argv[4:]) else 1)

if mode == "review-order":
    # review-order FILE: the four checks keep their titles and their order.
    lines = text(sys.argv[2]).split("\n")
    want = ["**Spec compliance**", "**Test integrity**", "**Security**", "**Quality**"]
    got = []
    for l in lines:
        m = re.match(r"^([1-4])\. (\*\*[^*]+\*\*)", l)
        if m:
            got.append((m.group(1), m.group(2)))
    sys.exit(0 if got == [(str(i + 1), w) for i, w in enumerate(want)] else 1)

if mode == "doc-section":
    # doc-section FILE PHRASE...: "What it does" or "What it never does" holds every phrase.
    lines = text(sys.argv[2]).split("\n")
    for title in ("## What it does", "## What it never does"):
        try:
            a = lines.index(title)
        except ValueError:
            continue
        b = next((i for i in range(a + 1, len(lines)) if lines[i].startswith("## ")), len(lines))
        if all(w in collapse("\n".join(lines[a:b])) for w in sys.argv[3:]):
            sys.exit(0)
    sys.exit(1)

if mode == "changelog":
    # changelog FILE URL: an entry under a `## ` heading (Unreleased or a release) links URL.
    lines = text(sys.argv[2]).split("\n")
    on = False
    for l in lines:
        if l.startswith("## "):
            on = True
        elif on and "(" + sys.argv[3] + ")" in l:
            sys.exit(0)
    sys.exit(1)

if mode == "norm":
    # norm KIT FILE: check lines only (two spaces then ✓ or ✗), ANSI colour removed, KIT -> <KIT>,
    # any mktemp -d path -> <TMP>, sorted.
    kit = sys.argv[2]
    out = []
    for l in text(sys.argv[3]).split("\n"):
        l = re.sub(r"\x1b\[[0-9;]*m", "", l)
        if not re.match(r"^  [✓✗] ", l):
            continue
        l = l.replace(kit, "<KIT>")
        l = re.sub(r"(/[^/\s'\"]+)*/tmp\.[A-Za-z0-9]{6,}", "<TMP>", l)
        out.append(l)
    print("\n".join(sorted(out)))
    sys.exit(0)

sys.exit(2)
PY
nps() { python3 "$NPS/nps.py" "$@"; }
# nps_scan ROOT: the scan of criterion 4 on ROOT/tests; prints the hits it does not allow.
nps_scan() {
  (cd "$1" && grep -rnE -- "$NPS_PAT" tests/ || true) > "$NPS/hits.txt"
  nps scan "$1" "$NPS/hits.txt"
}

# --- AC1 --------------------------------------------------------------------------------------
check "#37 AC1 — tests/trailer_placement.sh: no code line matches the scan pattern" \
  "! nps noncomment-match '$NPS_PAT' '$NPS_TP'"
check "#37 AC1 — tests/trailer_placement.sh: no line runs git -C on the kit" \
  "! grep -qF -e \"\$NPS_KD\" -e \"\$NPS_KS\" '$NPS_TP'"
check "#37 AC1 — tests/trailer_placement.sh: the function tp_main is gone" \
  "! grep -qE '(^|[^A-Za-z0-9_])tp_main([^A-Za-z0-9_]|\$)' '$NPS_TP'"
check "#37 AC1 — tests/trailer_placement.sh: the 'origin/main not available' skip message is gone" \
  "! grep -qF 'skipped (origin/main not available)' '$NPS_TP'"

# --- AC2 --------------------------------------------------------------------------------------
# The two AC3 checks that stay, exactly as #21 wrote them (with the literal $r and $f).
NPS_AC3A='  check "AC3 — squad/bots/$r/SOUL.md still asks for '"'"'Factory-Role: $r'"'"'" "grep -qF '"'"'Factory-Role: $r'"'"' '"'"'$f'"'"'"'
NPS_AC3B='  check "AC3 — squad/bots/$r/SOUL.md has no example with a blank line after Factory-Role:" "tp_no_bad_example '"'"'$f'"'"'"'
NPS_AC3C='check "AC3 — squad/bots/$r/SOUL.md: its fenced Factory-Role example, if any, follows the rule"'
NPS_OLD="unchanged vs origin""/main, or its example follows the rule"
# The AC3 loop: from `for r in dev spec tests; do` holding the first AC3 check to its `done`.
awk '/^for r in dev spec tests; do$/{buf=$0 "\n"; on=1; next} on{buf=buf $0 "\n"} on && /^done$/{if (buf ~ /AC3 — /) printf "%s", buf; on=0}' \
  "$NPS_TP" > "$NPS/ac3-loop.sh"
check "#37 AC2 — the AC3 loop runs for r in dev spec tests" "[ -s '$NPS/ac3-loop.sh' ]"
check "#37 AC2 — AC3 'still asks for Factory-Role: \$r' is unchanged" "grep -qxF -- \"\$NPS_AC3A\" '$NPS/ac3-loop.sh'"
check "#37 AC2 — AC3 'no example with a blank line after Factory-Role:' is unchanged" "grep -qxF -- \"\$NPS_AC3B\" '$NPS/ac3-loop.sh'"
check "#37 AC2 — AC3 'its fenced Factory-Role example, if any, follows the rule' calls tp_soul_example" \
  "grep -F -- \"\$NPS_AC3C\" '$NPS/ac3-loop.sh' | grep -qE 'tp_soul_example +.\\\$f. +.\\\$r.'"
check "#37 AC2 — tests/trailer_placement.sh defines tp_soul_example" \
  "grep -qE '^tp_soul_example\\(\\) *\\{' '$NPS_TP'"
check "#37 AC2 — the old AC3 name is nowhere in tests/ outside tests/fixtures/" \
  "! grep -rlF --exclude-dir=fixtures -- \"\$NPS_OLD\" '$KIT/tests'"

# --- AC3 --------------------------------------------------------------------------------------
S="$NPS/samples"; mkdir -p "$S"
printf '# A SOUL\n\nNo code block here.\nFactory-Role: tests\n' > "$S/none.md"
printf '# A SOUL\n\n```\ngit push\n```\n\nFactory-Role: tests\n' > "$S/norole.md"
printf '# A SOUL\n\n```\ntest: add acceptance tests for #1\n\nFactory-Role: tests\nCo-Authored-By: A <a@b.c>\n```\n' > "$S/good.md"
printf '# A SOUL\n\n```\ntest: add acceptance tests for #1\n\nFactory-Role: tests\n\nCo-Authored-By: A <a@b.c>\n```\n' > "$S/bad.md"
printf '# A SOUL\n\n```\nfeat: a change\n\nFactory-Role: dev\nCo-Authored-By: A <a@b.c>\n```\n' > "$S/dev.md"
check "#37 AC3 — tp_soul_example is defined once tests/trailer_placement.sh is sourced" "declare -F tp_soul_example"
check "#37 AC3 — tp_soul_example: no fenced block, exit 0" "tp_soul_example '$S/none.md' tests"
check "#37 AC3 — tp_soul_example: a fenced block with no Factory-Role: line, exit 0" "tp_soul_example '$S/norole.md' tests"
check "#37 AC3 — tp_soul_example: blank, Factory-Role: tests, Co-Authored-By:, exit 0" "tp_soul_example '$S/good.md' tests"
check "#37 AC3 — tp_soul_example: a blank line after Factory-Role: tests, non-zero" \
  "declare -F tp_soul_example && ! tp_soul_example '$S/bad.md' tests"
check "#37 AC3 — tp_soul_example: Factory-Role: dev checked with role tests, non-zero" \
  "declare -F tp_soul_example && ! tp_soul_example '$S/dev.md' tests"
for r in dev spec tests; do
  check "#37 AC3 — tp_soul_example: squad/bots/$r/SOUL.md with role $r, exit 0" \
    "tp_soul_example '$KIT/squad/bots/$r/SOUL.md' $r"
done
check "#37 AC3 — the body of tp_soul_example has no word git, origin or main" \
  "declare -f tp_soul_example > '$NPS/fn.txt' && ! grep -qwE 'git|origin|main' '$NPS/fn.txt'"

# --- AC4 --------------------------------------------------------------------------------------
check "#37 AC4 — scan of tests/ finds no past-state read" "nps_scan '$KIT'"

# --- AC5 --------------------------------------------------------------------------------------
# nps_control LINE: a copy of tests/ with LINE appended to trailer_placement.sh; the scan must
# fail on it and show that very line.
nps_control() {
  rm -rf "$NPS/ctl"; mkdir -p "$NPS/ctl"; cp -R "$KIT/tests" "$NPS/ctl/"
  printf '%s\n' "$1" >> "$NPS/ctl/tests/trailer_placement.sh"
  ! nps_scan "$NPS/ctl" > "$NPS/ctl.out" && grep -qF -- "$1" "$NPS/ctl.out"
}
NPS_L1="x=\$($NPS_KD merge-base HEAD origin/main)"
NPS_L2="$NPS_KD show origin/main:README.md"
check "#37 AC5 — the scan fails on a copy with a merge-base of the kit's origin/main" "nps_control \"\$NPS_L1\""
check "#37 AC5 — the scan fails on a copy with a show of the kit's origin/main:README.md" "nps_control \"\$NPS_L2\""

# --- AC6 --------------------------------------------------------------------------------------
check "#37 AC6 — no tests/*.sh reads the kit's history (git -C on the kit, cd to the kit then git)" \
  "nps kit-history '$KIT'/tests/*.sh"
# Control: the check above sees each spelling and each subcommand.
NPS_CTL6="$NPS/ctl6.sh"; nps_ctl6=0; nps_ctl6_ok=1
for sp in "git -C \"$NPS_K\" " "git -C '$NPS_K' " "git -C \"$NPS_K/sub\" " "git -C '$NPS_K/sub' " "cd \"$NPS_K\" && git "; do
  for sc in log show diff merge-base rev-parse rev-list describe cat-file; do
    printf '%s%s HEAD\n' "$sp" "$sc" > "$NPS_CTL6"; nps_ctl6=$((nps_ctl6 + 1))
    nps kit-history "$NPS_CTL6" > /dev/null && nps_ctl6_ok=0
  done
done
printf '(cd "%s" && git ls-files -z -co --exclude-standard)\n# git -C "%s" log\n' "$NPS_K" "$NPS_K" > "$NPS_CTL6"
check "#37 AC6 — control: all $nps_ctl6 history reads of the kit are caught, git ls-files and comments are not" \
  "[ $nps_ctl6_ok = 1 ] && nps kit-history '$NPS_CTL6'"

# --- The rule in the instructions (AC8-AC12) --------------------------------------------------
NPS_W=("the code before this change" "merge-base" "previous commit" "diff against main")
T_SOUL="$KIT/squad/bots/tests/SOUL.md"; R_SOUL="$KIT/squad/bots/review/SOUL.md"
check "#37 AC8 — squad/bots/tests/SOUL.md step 2 has a bullet with the rule, the frozen copy in {{tests}}fixtures/ and #30" \
  "nps tests-soul '$T_SOUL' \"\${NPS_W[@]}\" 'frozen copy' '{{tests}}fixtures/' '$NPS_URL30' temporary"
check "#37 AC8 — squad/bots/tests/SOUL.md still holds 'Factory-Role: tests' and 'test: add acceptance tests for #<n>'" \
  "grep -qF 'Factory-Role: tests' '$T_SOUL' && grep -qF 'test: add acceptance tests for #<n>' '$T_SOUL'"
check "#37 AC9 — rendered bots/tests/SOUL.md names tests/fixtures/ and #30, no {{" \
  "grep -qF 'tests/fixtures/' '$TMP/out/bots/tests/SOUL.md' && grep -qF '$NPS_URL30' '$TMP/out/bots/tests/SOUL.md' && ! grep -qF '{{' '$TMP/out/bots/tests/SOUL.md'"
check "#37 AC10 — squad/bots/review/SOUL.md Test integrity asks about the code before this change, {{tests}}fixtures/ and #30" \
  "nps item '$R_SOUL' '2. **Test integrity**' \"\${NPS_W[@]}\" '{{tests}}fixtures/' '$NPS_URL30'"
check "#37 AC10 — squad/bots/review/SOUL.md keeps its four checks, titles and order" "nps review-order '$R_SOUL'"
check "#37 AC10 — rendered bots/review/SOUL.md names tests/fixtures/, no {{" \
  "grep -qF 'tests/fixtures/' '$TMP/out/bots/review/SOUL.md' && ! grep -qF '{{' '$TMP/out/bots/review/SOUL.md'"
check "#37 AC11 — docs/bots/tests.md states the rule with tests/fixtures/ and #30" \
  "nps doc-section '$KIT/docs/bots/tests.md' \"\${NPS_W[@]}\" 'tests/fixtures/' '$NPS_URL30'"
check "#37 AC11 — docs/bots/review.md Test integrity asks about the code before this change and tests/fixtures/" \
  "nps item '$KIT/docs/bots/review.md' '2. **Test integrity:**' \"\${NPS_W[@]}\" 'tests/fixtures/'"
check "#37 AC12 — CHANGELOG.md has an entry that links #37" "nps changelog '$KIT/CHANGELOG.md' '$NPS_URL37'"

# --- AC7: last, so the outer list holds every other check -------------------------------------
check "#37 AC7 — tests/test.sh sources tests/no_past_state.sh last, just before the summary" \
  "[ \"\$(grep -E '^source ' '$KIT/tests/test.sh' | tail -1)\" = 'source \"\$KIT/tests/no_past_state.sh\"' ] && awk '/^source \"\\\$KIT\\/tests\\/no_past_state.sh\"\$/{s=NR} /^echo\$/{if (s) e=NR} END{exit !(s && e && e == s + 2)}' '$KIT/tests/test.sh'"
if [ -z "${NPS_INNER:-}" ]; then
  nps_outer_fail=$fail
  cp "$TMP/checks.txt" "$NPS/outer.raw"
  if [ -n "${NPS_PID:-}" ]; then
    wait "$NPS_PID" || true; nps_rc="$(cat "$NPS/inner.rc" 2> /dev/null || echo 1)"
  else
    nps_copy
    if (cd "$N" && NPS_INNER=1 bash tests/test.sh) > "$NPS/inner.raw" 2>&1; then nps_rc=0; else nps_rc=$?; fi
  fi
  nps norm "$KIT" "$NPS/outer.raw" > "$NPS/outer.txt"
  nps norm "$N" "$NPS/inner.raw" > "$NPS/inner.txt"
  nps_same_rc() { if [ "$nps_outer_fail" = 0 ]; then [ "$nps_rc" = 0 ]; else [ "$nps_rc" != 0 ]; fi; }
  nps_no_skip() { ! grep 'skipped' "$NPS/inner.raw" | grep -q 'origin/main'; }
  nps_same_list() { cmp -s "$NPS/outer.txt" "$NPS/inner.txt"; }
  if ! nps_same_rc || ! nps_no_skip || ! nps_same_list; then
    echo "    nested run: exit $nps_rc, outer fail=$nps_outer_fail; check lines that differ (< outer, > inner):"
    diff "$NPS/outer.txt" "$NPS/inner.txt" | grep '^[<>]' | head -20 | sed 's/^/    /' || true
    grep 'skipped' "$NPS/inner.raw" | grep 'origin/main' | head -5 | sed 's/^/    /' || true
  fi
  check "#37 AC7 — bash tests/test.sh gives the same checks and result with no history and no origin/main" \
    "nps_same_rc && nps_no_skip && nps_same_list"
fi

cd "$KIT"
