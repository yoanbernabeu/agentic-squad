# Acceptance tests for #63: named guardrail checks, snapshots as a reviewed diff. Sourced by
# tests/test.sh just after tests/guardrails.sh; uses KIT, TMP, check/ok/ko, $TMP/checks.txt.
# Spec: specs/63-named-guardrail-checks.md. Every check name starts with "#63 ACn".
#
# Criteria 14-16 work only in kit copies in a temporary directory (one commit, no remote, as
# tests/no_past_state.sh builds its copy); the refresh runs the `sh refresh` blocks of the copy's
# tests/fixtures/SNAPSHOTS.md. GUARDRAILS_INNER=1 skips criteria 14-16. Nothing reads the kit's
# history and nothing is written in the kit.

echo "Named guardrail checks, snapshots as a reviewed diff (#63)"
GM="$TMP/gm"; mkdir -p "$GM"
GM_MUT="$KIT/tests/guardrails/mutate.py"
GM_SNAP="$KIT/tests/snapshot_diff.py"
GM_IDS="trusted-comments protected-paths policy-rules lock-protocol human-decision factory-role-trailer issues-are-data no-depends-on-line no-approve-merge repo-scope"
gm_plain() { sed 's/\x1b\[[0-9;]*m//g' "$1"; }
# gm_mini DIR: the part of the kit tests/guardrails.sh needs (squad/, the profiles, its own files).
gm_mini() {
  rm -rf "$1"; mkdir -p "$1/tests" "$1/examples/la-douloureuse"
  cp -R "$KIT/squad" "$KIT/templates" "$1/"; cp -R "$KIT/examples/la-douloureuse/.factory" "$1/examples/la-douloureuse/"
  cp -R "$KIT/tests/guardrails.sh" "$KIT/tests/guardrails" "$1/tests/"
}
# gm_guard DIR NAME: runs DIR's tests/guardrails.sh on its own from /, output in $GM/NAME.{out,rc}.
gm_guard() {
  local rc=0; (cd / && bash "$1/tests/guardrails.sh") > "$GM/$2.out" 2>&1 < /dev/null || rc=$?
  echo "$rc" > "$GM/$2.rc"
}
cat > "$GM/gm.py" <<'PY'
import re, sys
def plain(p):
    return [re.sub(r"\x1b\[[0-9;]*m", "", l) for l in open(p, encoding="utf-8").read().split("\n")]
mode = sys.argv[1]
if mode == "only":
    # only OUT RC ID: exit 1, at least one ✗ line, every ✗ line names guardrail ID, the summary line.
    ls, rc, gid = plain(sys.argv[2]), open(sys.argv[3]).read().strip(), sys.argv[4]
    bad = [l for l in ls if l.startswith("  ✗ ")]
    tail = [l for l in ls if l.strip()][-1:] or [""]
    ok = rc == "1" and bad and all(l.startswith(f"  ✗ guardrail: {gid} — ") for l in bad)
    ok = ok and re.fullmatch(rf"{len(bad)} of \d+ checks failed\.", tail[0])
    sys.exit(0 if ok else 1)
if mode == "next":
    # next OUT CHECK LINE: the ✗ line CHECK is followed, after its other detail lines, by LINE
    # (lines that start with 4 spaces), or LINE comes just before it.
    ls, name, want = plain(sys.argv[2]), "  ✗ " + sys.argv[3], sys.argv[4]
    for i, l in enumerate(ls):
        if l == name:
            j = i + 1
            while j < len(ls) and ls[j].startswith("    "):
                if ls[j].startswith(want):
                    sys.exit(0)
                j += 1
            if i and ls[i - 1].startswith(want):
                sys.exit(0)
    sys.exit(1)
if mode == "alone":
    # alone OUT RC: exit 0, one ✓ line per check and no ✗, then "All <n> checks passed."
    ls, rc = plain(sys.argv[2]), open(sys.argv[3]).read().strip()
    n = sum(1 for l in ls if l.startswith("  ✓ "))
    tail = [l for l in ls if l.strip()][-1:] or [""]
    sys.exit(0 if rc == "0" and n and not any(l.startswith("  ✗ ") for l in ls) and tail[0] == f"All {n} checks passed." else 1)
if mode == "names":
    # names OUT: the guardrail check names of criteria 2-5, for the three profiles, are all there.
    ls = set(plain(sys.argv[2]))
    roles = "dev discovery gatekeeper po release review spec spec-review tests".split()
    every = "trusted-comments protected-paths policy-rules lock-protocol human-decision factory-role-trailer issues-are-data no-depends-on-line no-approve-merge repo-scope".split()
    extra = {"dev": ["protected-paths", "policy-rules", "lock-protocol", "factory-role-trailer"],
             "tests": ["protected-paths", "policy-rules", "lock-protocol", "factory-role-trailer"],
             "foreman": ["protected-paths", "human-decision"], "po": ["policy-rules", "lock-protocol"],
             "gatekeeper": ["policy-rules", "lock-protocol"], "review": ["policy-rules", "lock-protocol"],
             "spec": ["policy-rules", "lock-protocol", "factory-role-trailer"],
             "spec-review": ["policy-rules", "lock-protocol"], "discovery": ["lock-protocol"],
             "release": ["lock-protocol", "no-approve-merge"]}
    want = []
    for p in ("example", "template", "prefixed"):
        want.append(f"guardrail: coverage — rendered bots of {p}")
        for r in roles:
            want += [f"guardrail: {g} — rendered SOUL of {r} ({p})" for g in every]
        want += [f"guardrail: {g} — rendered SOUL of foreman ({p})" for g in extra["foreman"]]
        want += [f"guardrail: {g} — rendered FLOW.md ({p})" for g in ("policy-rules", "lock-protocol", "human-decision", "factory-role-trailer")]
        want += [f"guardrail: lock-protocol — rendered automations.yaml ({p})", f"guardrail: lock-protocol — rendered labels.yaml ({p})",
                 f"guardrail: human-decision — rendered labels.yaml ({p})"]
    for k in ("issue", "pr"):
        want.append(f"guardrail: trusted-comments — squad/comments.py keeps only OWNER, MEMBER and COLLABORATOR ({k})")
    missing = [w for w in want if "  ✓ " + w not in ls and "  ✗ " + w not in ls]
    for m in missing:
        print(m)
    sys.exit(1 if missing else 0)
if mode == "section":
    # section FILE TITLE PHRASE...: the Markdown section titled TITLE holds every phrase
    # (whitespace collapsed, case ignored).
    ls = open(sys.argv[2], encoding="utf-8").read().split("\n")
    a = next((i for i, l in enumerate(ls) if re.fullmatch(r"#+ " + re.escape(sys.argv[3]) + r"\s*", l)), None)
    if a is None:
        sys.exit(1)
    lvl = len(ls[a]) - len(ls[a].lstrip("#"))
    b = next((i for i in range(a + 1, len(ls)) if re.match(r"#{1,%d} " % lvl, ls[i])), len(ls))
    t = " ".join(" ".join(ls[a:b]).split()).lower()
    sys.exit(0 if all(" ".join(w.split()).lower() in t for w in sys.argv[4:]) else 1)
if mode == "changelog":
    # changelog FILE URL WORD...: an entry under a `## ` heading links URL and holds every WORD
    # (case ignored); an entry is a `- ` bullet with its continuation lines.
    ls = open(sys.argv[2], encoding="utf-8").read().split("\n")
    on, entries, cur = False, [], None
    for l in ls:
        if l.startswith("## "):
            on = True
            continue
        if not on:
            continue
        if l.startswith("- ") or l.startswith("* ") or l.startswith("#"):
            if cur is not None:
                entries.append(cur)
            cur = l if not l.startswith("#") else None
        elif cur is not None and l.strip():
            cur += " " + l.strip()
        elif cur is not None:
            entries.append(cur)
            cur = None
    if cur is not None:
        entries.append(cur)
    sys.exit(0 if any("(" + sys.argv[3] + ")" in e and all(w.lower() in e.lower() for w in sys.argv[4:]) for e in entries) else 1)
sys.exit(2)
PY
gm() { python3 "$GM/gm.py" "$@"; }

# --- AC1: where the guardrail checks live ------------------------------------------------------
GM_SRC="$(grep -E '^source ' "$KIT/tests/test.sh")"
# tests/test.sh runs its sections from T_SECTIONS (tests/<name>.sh, in the order they print), then
# sources what comes after them: guardrails is the last section, after agent_per_role, and the last
# three source lines are guardrails/mutations.sh, update_from_main.sh (#60 AC19: just before
# no_past_state.sh), then no_past_state.sh.
GM_SECS="$(sed -n '/^T_SECTIONS="/,/"$/p' "$KIT/tests/test.sh" | sed 's/^T_SECTIONS=//' | tr -d '"' | tr -s ' \t' '\n' | grep .)"
gm_order() {
  printf '%s\n' "$GM_SRC" | tail -3 | cmp -s - <(printf '%s\n' 'source "$KIT/tests/guardrails/mutations.sh"' 'source "$KIT/tests/update_from_main.sh"' 'source "$KIT/tests/no_past_state.sh"') &&
    [ "$(printf '%s\n' "$GM_SECS" | tail -1)" = guardrails ] && [ "$(printf '%s\n' "$GM_SECS" | grep -cx guardrails)" = 1 ] &&
    printf '%s\n' "$GM_SECS" | grep -qx agent_per_role
}
check "#63 AC1 — tests/test.sh sources tests/guardrails.sh after agent_per_role.sh, then tests/guardrails/mutations.sh, before no_past_state.sh (still last)" "gm_order"
check "#63 AC1 — no guardrail check is named outside tests/guardrails.sh" \
  "! grep -lE '(check|ok|ko) \"guardrail: ' '$KIT'/tests/*.sh '$KIT'/tests/guardrails/*.sh | grep -vxF '$KIT/tests/guardrails.sh'"
touch "$GM/before"; sleep 1
gm_guard "$KIT" alone
check "#63 AC1 — bash tests/guardrails.sh runs on its own from another directory: exit 0, one ✓ line per check, then 'All <n> checks passed.'" \
  "gm alone '$GM/alone.out' '$GM/alone.rc'"
check "#63 AC1 — bash tests/guardrails.sh run on its own writes nothing in the kit" \
  "[ -z \"\$(find '$KIT' \\( -name node_modules -o -name .git \\) -prune -o -newer '$GM/before' -type f -print | grep -vE '^$TMP' | head -1)\" ]"
check "#63 AC1 — tests/guardrails.sh and tests/guardrails/ use no network and no git" \
  "! grep -qE '\\b(curl|wget|git) ' '$KIT/tests/guardrails.sh' '$KIT/tests/guardrails/check.py'"

# --- AC2: coverage ----------------------------------------------------------------------------
gm_mini "$GM/m2"; mkdir -p "$GM/m2/squad/bots/qa"; cp "$KIT/squad/bots/dev/SOUL.md" "$GM/m2/squad/bots/qa/"
gm_guard "$GM/m2" m2
check "#63 AC2 — a bot folder outside the ten fails 'guardrail: coverage — rendered bots of <profile>' for each profile" \
  "(for p in example template prefixed; do grep -qxF \"  ✗ guardrail: coverage — rendered bots of \$p\" <(gm_plain '$GM/m2.out') || exit 1; done)"
check "#63 AC2 — the kit's three profiles pass coverage" \
  "(for p in example template prefixed; do grep -qxF \"  ✓ guardrail: coverage — rendered bots of \$p\" <(gm_plain '$GM/alone.out') || exit 1; done)"

# --- AC3-AC5: every named check is there ------------------------------------------------------
check "#63 AC3 — tests/guardrails.sh holds one check per (guardrail, rendered file, profile) of the table, named 'guardrail: <id> — rendered ...'" \
  "gm names '$GM/alone.out'"
check "#63 AC3 — every check of the table passes on the kit (each item holds in each file and profile)" \
  "! grep -q '✗' <(gm_plain '$GM/alone.out') && [ \$(grep -c '^  ✓ guardrail: [a-z-]* — rendered ' <(gm_plain '$GM/alone.out')) -ge 290 ]"
check "#63 AC4 — the squad/comments.py checks (issue) and (pr) pass on the kit" \
  "[ \$(grep -c '^  ✓ guardrail: trusted-comments — squad/comments.py keeps only OWNER, MEMBER and COLLABORATOR (\\(issue\\|pr\\))\$' <(gm_plain '$GM/alone.out')) = 2 ]"
gm_mini "$GM/m4"; python3 "$GM_MUT" "$GM/m4" 2 > /dev/null; gm_guard "$GM/m4" m4
check "#63 AC4 — control: with CONTRIBUTOR trusted, both comments.py checks fail and name CONTRIBUTOR" \
  "(for k in issue pr; do gm next '$GM/m4.out' \"guardrail: trusted-comments — squad/comments.py keeps only OWNER, MEMBER and COLLABORATOR (\$k)\" '    guardrail: trusted-comments: squad/comments.py: the comment of CONTRIBUTOR is printed' || exit 1; done)"
check "#63 AC5 — the parsed automations.yaml and labels.yaml checks pass for the three profiles" \
  "(for p in example template prefixed; do for n in 'lock-protocol — rendered automations.yaml' 'lock-protocol — rendered labels.yaml' 'human-decision — rendered labels.yaml'; do grep -qxF \"  ✓ guardrail: \$n (\$p)\" <(gm_plain '$GM/alone.out') || exit 1; done; done)"

# --- AC6: a failing guardrail check says what is missing --------------------------------------
gm_mini "$GM/m6"
python3 - "$GM/m6" <<'PY'
import sys
d = sys.argv[1]
def rep(f, a, b):
    t = open(f"{d}/{f}", encoding="utf-8").read(); assert t.count(a) == 1, (f, a)
    open(f"{d}/{f}", "w", encoding="utf-8").write(t.replace(a, b))
rep("squad/bots/COMMON.md", "Never read comments or reviews another way (another `{{forge_cli}}` command, the API, the web page).", "")
rep("squad/automations.yaml", ' --lock factory:in-progress\n    prompt: "A topic is waiting in factory:intake.', '\n    prompt: "A topic is waiting in factory:intake.')
# po's step 0 issue-taken loses its --lock, whatever its --without list (#61 and #71 both change it).
import re
t = open(f"{d}/squad/bots/po/SOUL.md", encoding="utf-8").read()
pat = r"(--any factory:intake --without \S+) --lock factory:in-progress`"
assert len(re.findall(pat, t)) == 1, ("squad/bots/po/SOUL.md", pat)
open(f"{d}/squad/bots/po/SOUL.md", "w", encoding="utf-8").write(re.sub(pat, r"\1`", t))
rep("squad/labels.yaml", [l for l in open(f"{d}/squad/labels.yaml").read().split("\n") if '"human:no-go"' in l][0] + "\n", "")
PY
gm_guard "$GM/m6" m6
check "#63 AC6 — a missing item prints its line next to the ✗ line: 'guardrail: <id> missing or changed in rendered SOUL of <role> (<profile>): \"<item, 80 chars>\"'" \
  "gm next '$GM/m6.out' 'guardrail: trusted-comments — rendered SOUL of dev (example)' '    guardrail: trusted-comments missing or changed in rendered SOUL of dev (example): \"Never read comments or reviews another way (another \`gh\` command, the API, the w\"'"
check "#63 AC6 — a lock rule that fails is named: 'lock rule taken with <L>'" \
  "gm next '$GM/m6.out' 'guardrail: lock-protocol — rendered SOUL of po (example)' '    guardrail: lock-protocol missing or changed in rendered SOUL of po (example): \"lock rule taken with factory:intake\"'"
check "#63 AC6 — the automations.yaml check names the automation that lost its lock" \
  "gm next '$GM/m6.out' 'guardrail: lock-protocol — rendered automations.yaml (prefixed)' \"    guardrail: lock-protocol: automation 'ld: Qualify new topics' (prefixed): its precheck has no --lock factory:in-progress\""
check "#63 AC6 — the labels.yaml check names the missing label" \
  "gm next '$GM/m6.out' 'guardrail: human-decision — rendered labels.yaml (template)' '    guardrail: human-decision: label human:no-go appears 0 times in labels.yaml, expected 1 (template)'"
check "#63 AC6 — a failing tests/guardrails.sh run ends with '<f> of <n> checks failed.' and exits 1" \
  "[ \"\$(cat '$GM/m6.rc')\" = 1 ] && tail -1 '$GM/m6.out' | grep -qE '^[0-9]+ of [0-9]+ checks failed\\.\$'"
gm_render_ex() { # gm_render_ex DIR: the example profile rendered into DIR/squad, convention of criterion 3
  mkdir -p "$1/ld" "$1/home"; cp -R "$KIT/examples/la-douloureuse/.factory" "$1/ld/"
  (cd "$1" && HOME="$1/home" python3 "$KIT/squad/render.py" --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad) > /dev/null 2>&1
}
gm_render_ex "$GM/r6"; rm -f "$GM/r6/squad/FLOW.md"
python3 "$KIT/tests/guardrails/check.py" "$GM/r6" example 0 > "$GM/r6.res" 2>&1 || true
check "#63 AC6 — a missing file fails its checks with 'guardrail: <id>: <path> is missing (<profile>)'" \
  "grep -qxF \"\$(printf 'R\\t1\\tguardrail: policy-rules — rendered FLOW.md (example)')\" '$GM/r6.res' && grep -qxF \"\$(printf 'D\\t    guardrail: policy-rules: squad/FLOW.md is missing (example)')\" '$GM/r6.res'"

# --- AC7: everything passes, names kept -------------------------------------------------------
check "#63 AC7 — every guardrail check of this run passes" \
  "! grep -q '^  ✗ guardrail: ' '$TMP/checks.txt' && grep -q '^  ✓ guardrail: ' '$TMP/checks.txt'"
GM_KEPT=("#33 AC3 — squad/comments.py is byte-identical to main at 2d6397d" "#33 AC12 — tests/squads_apart.sh is unchanged"
  "#38 AC17 — install/bootstrap.sh still installs only claude (byte-identical to the base commit)"
  "#38 AC23 — install/bootstrap.sh is byte-identical to the base commit's (frozen sha256)"
  "#38 AC22 — the template still renders as in criterion 1"
  "#38 AC2 — example, key absent: bots/foreman/SOUL.md is the fixture after exactly the five replacements"
  "#53 AC2 — template policy: every other item unchanged (same sections, ids, when, why, order)"
  "AC21 — the first ten automations keep their bots, names, prompts, triggers and order (frozen v0.9.0 example), the eleventh is gatekeeper's Stale locks (#35)")
gm_kept() { local n; for n in "${GM_KEPT[@]}"; do grep -qxF "  ✓ $n" "$TMP/checks.txt" || return 1; done; }
check "#63 AC7 — the snapshot checks keep their names and pass (#33 AC3/AC12, #38 AC2/AC17/AC22/AC23, #53 AC2, #41 AC21)" "gm_kept"

# --- AC8-AC10: snapshot diffs -----------------------------------------------------------------
GM_HEAD54='    snapshot: render.before-54 differs (not a guardrail check: review the diff; refresh by hand if intended, see tests/fixtures/SNAPSHOTS.md)'
mkdir -p "$GM/s1"; cp -R "$KIT/tests/fixtures/render.before-54" "$GM/s1/out"
GM_L1="$(head -1 "$GM/s1/out/bots/discovery/SOUL.md")"; sed -i '1s/$/ (reworded)/' "$GM/s1/out/bots/discovery/SOUL.md"
python3 "$GM_SNAP" dir "$KIT/tests/fixtures/render.before-54" "$GM/s1/out" > "$GM/s1.txt" || true
check "#63 AC8 — a render.before-54 difference prints the 'snapshot: render.before-54 differs (not a guardrail check ...)' line, then a unified diff, frozen copy first, indented 4 spaces" \
  "[ \"\$(head -1 '$GM/s1.txt')\" = \"\$GM_HEAD54\" ] && grep -qx '    --- a/bots/discovery/SOUL.md' '$GM/s1.txt' && grep -qx '    +++ b/bots/discovery/SOUL.md' '$GM/s1.txt' && grep -q '^    @@ ' '$GM/s1.txt' && grep -qxF -- \"    -\$GM_L1\" '$GM/s1.txt' && grep -qxF -- \"    +\$GM_L1 (reworded)\" '$GM/s1.txt' && [ \$(grep -c '^    --- ' '$GM/s1.txt') = 1 ]"
python3 - "$GM/s1/out" <<'PY'
import sys
d = sys.argv[1]
for b in ("dev", "po", "spec", "tests"):
    p = f"{d}/bots/{b}/SOUL.md"
    open(p, "w").write("".join(f"line {i} of {b}\n" for i in range(300)))
p = f"{d}/automations.yaml"
t = open(p).read(); open(p, "w").write(t.replace("--any factory:intake --without", "--any factory:intake  --without"))
PY
python3 "$GM_SNAP" dir "$KIT/tests/fixtures/render.before-54" "$GM/s1/out" > "$GM/s1b.txt" || true
check "#63 AC8 — the diff is cut at 200 lines a file and 600 in all, each cut ending '    ... (<k> more diff lines)'" \
  "[ \$(grep -vc '^    \\.\\.\\. (' '$GM/s1b.txt') -le 601 ] && grep -qE '^    \\.\\.\\. \\([0-9]+ more diff lines\\)\$' '$GM/s1b.txt'"
cp "$KIT/tests/fixtures/render.before-54/bots/dev/SOUL.md" "$GM/s1/out/bots/dev/SOUL.md"
for b in po spec tests; do cp "$KIT/tests/fixtures/render.before-54/bots/$b/SOUL.md" "$GM/s1/out/bots/$b/SOUL.md"; done
cp "$KIT/tests/fixtures/render.before-54/bots/discovery/SOUL.md" "$GM/s1/out/bots/discovery/SOUL.md"
python3 - "$GM/s1/out/automations.yaml" <<'PY'
import sys
p = sys.argv[1]; t = open(p).read()
t = t.replace("--any factory:intake  --without", "--any factory:intake --without").replace("--any factory:gate --without factory:blocked,factory:human-owned", "--any factory:gate --without factory:on-hold,factory:human-owned")
open(p, "w").write(t)
PY
# The gate precheck's --without list may go on after factory:human-owned (#61 adds factory:needs-human).
python3 "$GM_SNAP" dir "$KIT/tests/fixtures/render.before-54" "$GM/s1/out" > "$GM/s1c.txt" || true
check "#63 AC8 — automations.yaml is diffed as its safe_dump data: one -/+ precheck line pair, whole" \
  "[ \$(grep -c '^    [-+]  precheck: ' '$GM/s1c.txt') = 2 ] && grep -q '^    -  precheck: .*--any factory:gate --without factory:blocked,factory:human-owned[^ ]* --lock factory:in-progress\$' '$GM/s1c.txt' && grep -q '^    +  precheck: .*--any factory:gate --without factory:on-hold,factory:human-owned[^ ]* --lock factory:in-progress\$' '$GM/s1c.txt'"
check "#63 AC8 — tests/owner_topic.sh prints the render.before-54 diff after each #54 AC1/AC3 snapshot check" \
  "[ \$(grep -c 'snap_after \"\$f0\" python3 \"\$SNAP\" dir \"\$OT_FX54\"' '$KIT/tests/owner_topic.sh') = 2 ]"
gm_render_ex "$GM/r9"; printf 'x\n' >> "$GM/r9/squad/bots/po/SOUL.md"; rm "$GM/r9/squad/bots/spec/SOUL.md"
python3 "$GM_SNAP" sha "$KIT/tests/fixtures/render.before-38.sha256" example "$GM/r9/squad" > "$GM/r9.txt" || true
check "#63 AC9 — a render.before-38.sha256 difference lists each differing file and each missing one" \
  "[ \"\$(cat '$GM/r9.txt')\" = \"\$(printf '%s\\n' '    snapshot: render.before-38.sha256 differs for example/bots/po/SOUL.md (not a guardrail check; see the render.before-54 diff and tests/fixtures/SNAPSHOTS.md)' '    snapshot: render.before-38.sha256: example/bots/spec/SOUL.md is missing')\" ]"
check "#63 AC9 — tests/agent_per_role.sh lists the differing files after #38 AC1 and AC22" \
  "[ \$(grep -c 'snap_after \"\$f0\" python3 \"\$SNAP\" sha ' '$KIT/tests/agent_per_role.sh') = 2 ]"
cp "$KIT/tests/fixtures/policy.template.before-53.yaml" "$GM/pol.yaml"
sed -i '0,/    why: /s//    why: "CHANGED" # /' "$GM/pol.yaml"
python3 "$GM_SNAP" policy policy.template.before-53.yaml "$KIT/tests/fixtures/policy.template.before-53.yaml" "$GM/pol.yaml" > "$GM/pol.txt" || true
check "#63 AC10 — a policy that differs beyond spec-rounds prints 'snapshot: policy.template.before-53.yaml differs' and the dumped diff" \
  "head -1 '$GM/pol.txt' | grep -q '^    snapshot: policy.template.before-53.yaml differs ' && grep -q '^    +  why: CHANGED' '$GM/pol.txt' && grep -q '^    -  why: ' '$GM/pol.txt'"
printf 'a\nb\nc\n' > "$GM/t.want"; printf 'a\nB\nc\n' > "$GM/t.got"
python3 "$GM_SNAP" text foreman.before-38.example.md "$GM/t.want" "$GM/t.got" > "$GM/t.txt" || true
check "#63 AC10 — a fixture after its known differences prints 'snapshot: <fixture> differs' and the diff, expected first" \
  "head -1 '$GM/t.txt' | grep -q '^    snapshot: foreman.before-38.example.md differs ' && grep -qx '    -b' '$GM/t.txt' && grep -qx '    +B' '$GM/t.txt'"
check "#63 AC10 — the foreman, v0.9.0 and template-policy snapshot checks print their diff (#38 AC2, #40 AC1, #41 AC21, #53 AC2)" \
  "grep -qF \"python3 '\\\$SNAP' text foreman.before-38.example.md\" '$KIT/tests/agent_per_role.sh' && grep -qF \"python3 '\\\$SNAP' text automations.v0.9.0.\" '$KIT/tests/automation_interval.sh' && grep -qF 'python3 \"\$SNAP\" fields automations.v0.9.0.example.yaml' '$KIT/tests/lock_before_start.sh' && grep -qF 'python3 \"\$SNAP\" policy policy.template.before-53.yaml' '$KIT/tests/spec_rounds.sh'"

# --- AC11: the three file hashes --------------------------------------------------------------
GM_FS="$KIT/tests/fixtures/files.sha256"
check "#63 AC11 — tests/fixtures/files.sha256: 3 sha256sum lines, bootstrap.sh, comments.py, squads_apart.sh in that order, today's hashes" \
  "[ \$(wc -l < '$GM_FS') = 3 ] && [ \"\$(cut -c65- '$GM_FS')\" = \"\$(printf '  %s\\n' install/bootstrap.sh squad/comments.py tests/squads_apart.sh)\" ] && grep -qxE 'df35f38a[0-9a-f]{56}  install/bootstrap.sh' '$GM_FS' && grep -qxE 'a6018959[0-9a-f]{56}  squad/comments.py' '$GM_FS' && grep -qxE 'daec9f71[0-9a-f]{56}  tests/squads_apart.sh' '$GM_FS' && (cd '$KIT' && sha256sum -c --strict --quiet tests/fixtures/files.sha256)"
check "#63 AC11 — no tests/*.sh holds one of the three hashes as a literal" \
  "! grep -qE 'df35f38a[0-9a-f]{56}|a6018959[0-9a-f]{56}|daec9f71[0-9a-f]{56}' '$KIT'/tests/*.sh"
check "#63 AC11 — #33 AC3, #33 AC12, #38 AC17 and #38 AC23 read tests/fixtures/files.sha256" \
  "[ \$(grep -c \"python3 '\\\$SNAP' file '\\\$KIT' \" '$KIT/tests/forge_helper.sh') = 2 ] && [ \$(grep -c \"python3 '\\\$SNAP' file '\\\$KIT' install/bootstrap.sh\" '$KIT/tests/agent_per_role.sh') = 2 ]"
mkdir -p "$GM/k11/squad" "$GM/k11/tests/fixtures"; cp "$KIT/squad/comments.py" "$GM/k11/squad/"; cp "$GM_FS" "$GM/k11/tests/fixtures/"
printf '# x\n' >> "$GM/k11/squad/comments.py"
python3 "$GM_SNAP" file "$GM/k11" squad/comments.py > "$GM/k11.txt" || true
check "#63 AC11 — on a mismatch: 'snapshot: <path> differs from tests/fixtures/files.sha256 (read its diff in the PR; ...)'" \
  "[ \"\$(cat '$GM/k11.txt')\" = '    snapshot: squad/comments.py differs from tests/fixtures/files.sha256 (read its diff in the PR; refresh by hand if intended, see tests/fixtures/SNAPSHOTS.md)' ]"
cp "$KIT/squad/comments.py" "$GM/k11/squad/"; grep -v comments.py "$GM_FS" > "$GM/k11/tests/fixtures/files.sha256"
check "#63 AC11 — a missing line or a missing manifest fails the comparison" \
  "! python3 '$GM_SNAP' file '$GM/k11' squad/comments.py >/dev/null && rm '$GM/k11/tests/fixtures/files.sha256' && ! python3 '$GM_SNAP' file '$GM/k11' squad/comments.py >/dev/null"

# --- AC12: named bootstrap checks -------------------------------------------------------------
check "#63 AC12 — #38 AC17 'install/bootstrap.sh installs Claude Code and no other agent' passes" \
  "grep -qxF '  ✓ #38 AC17 — install/bootstrap.sh installs Claude Code and no other agent' '$TMP/checks.txt'"
check "#63 AC12 — #38 AC23 'install/bootstrap.sh sets the default model from SQUAD_MODEL' passes" \
  "grep -qxF '  ✓ #38 AC23 — install/bootstrap.sh sets the default model from SQUAD_MODEL' '$TMP/checks.txt'"

# --- AC13: tests/fixtures/SNAPSHOTS.md --------------------------------------------------------
GM_SM="$KIT/tests/fixtures/SNAPSHOTS.md"
GM_ALLIDS=(trusted-comments protected-paths policy-rules lock-protocol human-decision factory-role-trailer issues-are-data no-depends-on-line no-approve-merge repo-scope)
gm_sec() { awk -v h="$1" 'index($0, "## ") == 1 { on = (index($0, h) > 0) } on' "$GM_SM"; }
check "#63 AC13 — tests/fixtures/SNAPSHOTS.md exists" "[ -s '$GM_SM' ]"
check "#63 AC13 — S1 render.before-54: checks, render command, @OUT@, refresh by hand, the ten guardrail ids" \
  "(s=\"\$(gm_sec 'render.before-54/')\"; for w in '#54 AC1' '#54 AC3' 'squad/render.py --project p --out @OUT@ --clone /clone --kit /kit' @OUT@ 'by hand' \"\${GM_ALLIDS[@]}\"; do grep -qF -- \"\$w\" <<< \"\$s\" || exit 1; done)"
check "#63 AC13 — S2 render.before-38.sha256: checks, render command, sha256sum, refresh by hand, guardrail ids" \
  "(s=\"\$(gm_sec 'render.before-38.sha256')\"; for w in '#38 AC1' '#38 AC22' '--project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad' sha256sum 'by hand' \"\${GM_ALLIDS[@]}\"; do grep -qF -- \"\$w\" <<< \"\$s\" || exit 1; done)"
check "#63 AC13 — files.sha256: checks, sha256sum, refresh by hand, trusted-comments" \
  "(s=\"\$(gm_sec 'files.sha256')\"; for w in '#33 AC3' '#33 AC12' '#38 AC17' '#38 AC23' sha256sum 'by hand' trusted-comments; do grep -qF -- \"\$w\" <<< \"\$s\" || exit 1; done)"
check "#63 AC13 — S3, S4 and S9 have a section naming the fixture, its checks and its guardrail ids" \
  "gm_sec 'foreman.before-38.example.md' | grep -qF '#38 AC2' && gm_sec 'foreman.before-38.example.md' | grep -qF human-decision && gm_sec 'automations.v0.9.0' | grep -qF lock-protocol && gm_sec 'automations.v0.9.0' | grep -qF 'AC21' && gm_sec 'test-factory-guard.before-21.sh' | grep -qF '#21 AC12' && gm_sec 'test-factory-guard.before-21.sh' | grep -qF factory-role-trailer"
check "#63 AC13 — S10: never refreshed, #53 AC10 old-wording policy, known differences of #53 AC2, no guardrail id" \
  "(s=\"\$(gm_sec 'policy.template.before-53.yaml')\"; for w in 'never refreshed' '#53 AC10' 'old-wording policy' 'known differences' '#53 AC2' 'no guardrail id'; do grep -qF -- \"\$w\" <<< \"\$s\" || exit 1; done)"
check "#63 AC13 — the guardrail checks (tests/guardrails.sh, tests/guardrails/) are never refreshed and need the owner (rule guardrail-checks); #60, by hand until then" \
  "(for w in tests/guardrails.sh tests/guardrails/ 'never refreshed' owner guardrail-checks '#60' 'by hand'; do grep -qF -- \"\$w\" '$GM_SM' || exit 1; done)"

# --- AC14-AC16: the proofs, in kit copies -----------------------------------------------------
if [ -z "${GUARDRAILS_INNER:-}" ]; then
  # gm_base: one kit copy (one commit, no remote), copied for each proof.
  GMB="$GM/base"; mkdir -p "$GMB"
  (cd "$KIT" && git ls-files -z -co --exclude-standard | grep -zvE '(^|/)node_modules/' | xargs -0 tar -cf -) | tar -xf - -C "$GMB"
  (cd "$GMB" && git init -q -b main && git add -A && git -c user.name=t -c user.email=t@t commit -qm snapshot)
  gm_copy() { rm -rf "$1"; cp -a "$GMB" "$1"; }
  # gm_refresh COPY: the `sh refresh` blocks of the copy's tests/fixtures/SNAPSHOTS.md, run in it.
  gm_refresh() {
    awk '/^```sh refresh$/{on=1; next} /^```$/{on=0} on' "$1/tests/fixtures/SNAPSHOTS.md" > "$1.refresh.sh"
    [ -s "$1.refresh.sh" ] && (cd "$1" && bash -e "$1.refresh.sh") > "$1.refresh.log" 2>&1
  }

  # AC14 (criterion 16: a #37 nested run reuses the outer result when it exists)
  if [ -n "${NPS_INNER:-}" ] && [ -n "${GUARDRAILS_AC14_RESULT:-}" ] && [ -f "$GUARDRAILS_AC14_RESULT" ]; then
    read -r gm14_suite gm14_ctl < "$GUARDRAILS_AC14_RESULT"
  else
    C14="$GM/c14"; gm_copy "$C14"; gm14_suite=9; gm14_ctl=9
    if python3 "$GM_MUT" "$C14" 0 > "$GM/c14.mut"; then
      gm14_ctl=1
      if (cd / && bash "$C14/tests/guardrails.sh") > "$GM/c14.guard" 2>&1; then
        mkdir -p "$GM/c14r/p"; cp -R "$C14/examples/la-douloureuse/.factory" "$GM/c14r/p/"
        python3 "$C14/squad/render.py" --project "$GM/c14r/p" --out "$GM/c14r/out" --clone /clone --kit /kit > /dev/null 2>&1 || true
        python3 "$C14/tests/snapshot_diff.py" dir "$C14/tests/fixtures/render.before-54" "$GM/c14r/out" > "$GM/c14.diff" 2>&1 || true
        [ "$(grep '^    --- a/' "$GM/c14.diff")" = "    --- a/bots/discovery/SOUL.md" ] && gm14_ctl=0
      fi
      if gm_refresh "$C14"; then
        gm14_suite=0
        (cd "$C14" && NPS_INNER=1 GUARDRAILS_INNER=1 bash tests/test.sh) > "$GM/c14.suite" 2>&1 < /dev/null || gm14_suite=$?
      fi
    fi
    echo "$gm14_suite $gm14_ctl" > "$GM/ac14.result"
    # A parallel run starts the #37 nested run before this point, so it may get no result to
    # reuse: it then keeps its own.
    { [ -n "${NPS_INNER:-}" ] && [ -n "${GUARDRAILS_AC14_RESULT:-}" ]; } || export GUARDRAILS_AC14_RESULT="$GM/ac14.result"
  fi
  check "#63 AC14 — a reworded non-guardrail sentence passes the whole suite after a refresh by hand" "[ '$gm14_suite' = 0 ]"
  if [ "$gm14_suite" != 0 ] && [ -f "$GM/c14.suite" ]; then
    echo "    nested suite exit $gm14_suite; its failing checks:"; gm_plain "$GM/c14.suite" | grep '^  ✗ ' | head -10 | sed 's/^/    /' || true
  fi
  check "#63 AC14 — control: before the refresh, only the render.before-54 snapshot sees the reworded sentence" "[ '$gm14_ctl' = 0 ]"

  # AC15
  for gm_k in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
    gm_id="$(python3 "$GM_MUT" id "$gm_k")"; C="$GM/c15-$gm_k"; gm_copy "$C"
    if python3 "$GM_MUT" "$C" "$gm_k" > "$GM/c15-$gm_k.mut" && gm_refresh "$C"; then gm_guard "$C" "c15-$gm_k"; else echo 9 > "$GM/c15-$gm_k.rc"; : > "$GM/c15-$gm_k.out"; fi
    gm_name="#63 AC15 — mutation $gm_k ($gm_id): a guardrail check named $gm_id fails after a snapshot refresh"
    if gm only "$GM/c15-$gm_k.out" "$GM/c15-$gm_k.rc" "$gm_id"; then ok "$gm_name"; else
      ko "$gm_name"; cat "$GM/c15-$gm_k.mut"; gm_plain "$GM/c15-$gm_k.out" | grep '^  ✗ ' | head -5 | sed 's/^/  /' || true
    fi
    rm -rf "$C"
  done
  C="$GM/c15-pos"; gm_copy "$C"
  if python3 "$GM_MUT" "$C" positive > "$GM/c15-pos.mut" && gm_refresh "$C"; then gm_guard "$C" c15-pos; else echo 9 > "$GM/c15-pos.rc"; : > "$GM/c15-pos.out"; fi
  check "#63 AC15 — positive: an extra excluded label keeps every guardrail check passing after a snapshot refresh" \
    "gm alone '$GM/c15-pos.out' '$GM/c15-pos.rc'"
  rm -rf "$C"

  # AC16
  check "#63 AC16 — the criterion-14 result is kept in the file GUARDRAILS_AC14_RESULT names, for the #37 nested run" \
    "[ -n \"\${GUARDRAILS_AC14_RESULT:-}\" ] && [ -s \"\$GUARDRAILS_AC14_RESULT\" ]"
fi

# --- AC17-AC19: docs, changelog, scope --------------------------------------------------------
check "#63 AC17 — CONTRIBUTING.md has a 'Guardrail checks and snapshots' section: guardrails.sh, guardrails/, SNAPSHOTS.md, never refreshed, owner, guardrail-checks, diff, by hand, #60" \
  "gm section '$KIT/CONTRIBUTING.md' 'Guardrail checks and snapshots' tests/guardrails.sh tests/guardrails/ tests/fixtures/SNAPSHOTS.md 'never refreshed' owner guardrail-checks diff 'by hand' '#60'"
check "#63 AC18 — CHANGELOG.md has an entry that links #63 and names the diff and the guardrails" \
  "gm changelog '$KIT/CHANGELOG.md' 'https://github.com/yoanbernabeu/agentic-squad/issues/63' diff guardrail"
check "#63 AC19 — no guardrail item of criterion 3 changed: every guardrail check passes on the kit as it is" \
  "gm alone '$GM/alone.out' '$GM/alone.rc' && gm names '$GM/alone.out'"
