# Acceptance tests for #38: an agent and a model per role (and per role's workers), with the
# profile's top-level agent and model as the default. Sourced by tests/test.sh just before
# tests/no_past_state.sh. Uses KIT, TMP and check/ok/ko from tests/test.sh.
# Spec: specs/38-agent-model-per-role.md. Every check name starts with "#38 ACn".
#
# "Before this change" is only the frozen copies in tests/fixtures/ (render.before-38.sha256,
# foreman.before-38.example.md), produced once by the squad/render.py of the base commit, and
# the base stdout lines written below and the install/bootstrap.sh sha256 in
# tests/fixtures/files.sha256, as produced. #41
# changes every role SOUL and automations.yaml on purpose (the precheck takes the topic), so
# render.before-38.sha256 was refreshed once from the squad/render.py of #41, as produced. #45
# changes every role SOUL on purpose (the forge helper's new verbs, held by #45 AC23), so its
# role SOUL lines were refreshed once from the squad/render.py of #45, as produced. #62
# changes the spec, spec-review, tests and gatekeeper SOULs on purpose (it declares changed
# checks), so their 12 lines were refreshed once from the squad/render.py of #62, as produced. #61
# changes them again (every input-label precheck also skips factory:needs-human), so it was
# refreshed once more from the squad/render.py of #61, as produced. #67
# changes the po, gatekeeper and release SOULs on purpose (the split of large topics, held by
# #67 AC27), so their 9 lines (three profiles) are refreshed once from the squad/render.py of
# #67, as produced. No
# network: a fake `orca-ide` and a fake `gh` come first in PATH and log their calls.

echo "Agent and model per role (#38)"
AP="$TMP/ap"; mkdir -p "$AP/bin" "$AP/r" "$AP/run" "$AP/sum"
AP_FX="$KIT/tests/fixtures"
AP_CLONE=/home/orca/projects/la-douloureuse
AP_KITP=/home/orca/agentic-squad
AP_ROLES_TXT="dev, discovery, gatekeeper, po, release, review, spec, spec-review, tests"
AP_BOTS="dev discovery foreman gatekeeper po release review spec spec-review tests"
AP_GH_LOG="$AP/gh.log"; : > "$AP_GH_LOG"
# The base stdout lines (render.py of the base commit, Render arguments), as produced.
AP_BASE_OUT_example='Rendered 10 bots for yoanbernabeu/la-douloureuse into squad (bots write in French, model claude-opus-5-5, foreman: foreman).'
AP_BASE_OUT_template='Rendered 10 bots for your-org/your-repo into squad (bots write in English, model claude-opus-5-6, foreman: foreman).'
AP_BASE_OUT_prefixed='Rendered 10 bots for yoanbernabeu/la-douloureuse into squad (bots write in French, model claude-opus-5-5, foreman: ld-foreman).'
# The sha256 of install/bootstrap.sh on the base commit, as produced, is its line in
# tests/fixtures/files.sha256 (#63). A failing snapshot check prints its diff or file list just
# after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }

# --- Fakes ------------------------------------------------------------------------------------
# orca-ide: logs "$*" to $AP_LOG; answers `agent installed`, `account list` and `bot list` from
# $AP_ORCA/{installed,accounts,bots}.out; when $AP_ORCA/<that>.err exists, prints it on stderr
# and exits 1. Anything else: logged, prints nothing, exits 0.
cat > "$AP/bin/orca-ide" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${AP_LOG:-/dev/null}"
d="${AP_ORCA:-/nonexistent}"
case "${1:-} ${2:-}" in
  "agent installed") f=installed ;;
  "account list") f=accounts ;;
  "bot list") f=bots ;;
  *) exit 0 ;;
esac
if [ -f "$d/$f.err" ]; then cat "$d/$f.err" >&2; exit 1; fi
[ -f "$d/$f.out" ] && cat "$d/$f.out"
exit 0
STUB
cat > "$AP/bin/gh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${AP_GH_LOG:-/dev/null}"
echo "gh: no network in tests" >&2
exit 1
STUB
cp "$AP/bin/orca-ide" "$AP/bin/orca"
chmod +x "$AP/bin/orca-ide" "$AP/bin/orca" "$AP/bin/gh"

# --- Rendering --------------------------------------------------------------------------------
# ap_render <case> <base: example|template|prefixed> [extra project.yaml text] [kit]: a fresh,
# empty working directory $AP/r/<case> holding only the profile's clone ld/, then exactly
#   python3 <kit>/squad/render.py --project ld --out squad --clone <clone> --kit <kit-path>
# from there. Writes $AP/run/<case>/{rc,stdout,stderr}.
ap_render() {
  local n="$1" base="$2" extra="${3:-}" kit="${4:-$KIT}" d="$AP/r/$1" rc=0
  rm -rf "$d" "$AP/run/$n"; mkdir -p "$d/ld" "$AP/run/$n"
  case "$base" in
    # The template without its roles block (a model per role, checked by #38 AC22): criterion 1
    # is about a profile without roles, and the forms below add their own.
    template) cp -R "$KIT/templates/.factory" "$d/ld/"
      sed -i.bak '/^roles:/,/^paths:/{/^roles:/d;/^  /d;}' "$d/ld/.factory/project.yaml" ;;
    *) cp -R "$KIT/examples/la-douloureuse/.factory" "$d/ld/" ;;
  esac
  [ "$base" = prefixed ] && printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"
  [ -n "$extra" ] && printf '%s\n' "$extra" >> "$d/ld/.factory/project.yaml"
  (cd "$d" && HOME="$d/home" python3 "$kit/squad/render.py" --project ld --out squad \
      --clone "$AP_CLONE" --kit "$AP_KITP") > "$AP/run/$n/stdout" 2> "$AP/run/$n/stderr" || rc=$?
  echo "$rc" > "$AP/run/$n/rc"
}
ap_ok() { [ "$(cat "$AP/run/$1/rc")" = 0 ] && [ -f "$AP/r/$1/squad/automations.yaml" ]; }
# ap_fails <case> <message>: render failed with exactly "render: ld/.factory/project.yaml: <message>"
# on stderr, and squad/ does not exist.
ap_fails() {
  [ "$(cat "$AP/run/$1/rc")" != 0 ] || return 1
  [ ! -e "$AP/r/$1/squad" ] || return 1
  grep -qxF "render: ld/.factory/project.yaml: $2" "$AP/run/$1/stderr"
}
ap_f() { printf '%s' "$AP/r/$1/squad/$2"; }

cat > "$AP/cmp.py" <<'PY'
import sys

def text(p):
    return open(p, encoding="utf-8").read()

def lines(p):
    return text(p).split("\n")

mode = sys.argv[1]
if mode == "foreman":
    # foreman FIXTURE GOT KIT OWNER SQUAD_HOME: GOT equals FIXTURE after the five replacements of
    # criterion 2, each of a text that occurs once in FIXTURE.
    fx, got = text(sys.argv[2]), text(sys.argv[3])
    kit, owner, home = sys.argv[4], sys.argv[5], sys.argv[6]
    reps = [
        ("`automations.yaml` and `bots/`.",
         f"`automations.yaml` and `bots/`. Then check the agents: `SQUAD_HOME={home} {kit}/squad/agents.sh check`. If it fails, stop and tell {owner} which agent is missing or signed out, as its output says: the kit installs only Claude."),
        ('--agent claude --purpose "<first sentence of its SOUL.md>"`.',
         '--agent <agent> --purpose "<first sentence of its SOUL.md>"`, where `<agent>` is `claude` for every bot.'),
        ('--prompt "<prompt>"`. Only',
         '--prompt "<prompt>"`, where `<model>` is the entry\'s own `model` when it has one, else `defaults.model`. Only'),
        (f"without removing anything, unless {owner} asks.",
         f"without removing anything, unless {owner} asks. Then run `SQUAD_HOME={home} {kit}/squad/agents.sh drift` and copy every line it prints into your report: a bot whose agent changed in the profile keeps its old agent, and you never remove or re-create a bot for it."),
        ("then **sync** (steps 1, 4 and 5 above)",
         "then **sync** (steps 1, 4 and 5 above, then `agents.sh drift`)"),
    ]
    want = fx
    for old, new in reps:
        assert fx.count(old) == 1, f"{old!r} occurs {fx.count(old)} times in the fixture"
        want = want.replace(old, new)
    if len(sys.argv) > 7:
        open(sys.argv[7], "w", encoding="utf-8").write(want)
    if got != want:
        g, w = got.split("\n"), want.split("\n")
        bad = [(i + 1, a, b) for i, (a, b) in enumerate(zip(w, g)) if a != b]
        raise SystemExit(f"foreman differs: {bad[:2] or (len(w), len(g))}")
elif mode == "after":
    # after GOT KIT OWNER SQUAD_HOME: the five after-texts of criterion 2 each occur once.
    got, kit, owner, home = text(sys.argv[2]), sys.argv[3], sys.argv[4], sys.argv[5]
    afters = [
        f"`automations.yaml` and `bots/`. Then check the agents: `SQUAD_HOME={home} {kit}/squad/agents.sh check`. If it fails, stop and tell {owner} which agent is missing or signed out, as its output says: the kit installs only Claude.",
        '--agent <agent> --purpose "<first sentence of its SOUL.md>"`, where `<agent>` is `claude` for every bot.',
        '--prompt "<prompt>"`, where `<model>` is the entry\'s own `model` when it has one, else `defaults.model`. Only',
        f"without removing anything, unless {owner} asks. Then run `SQUAD_HOME={home} {kit}/squad/agents.sh drift` and copy every line it prints into your report: a bot whose agent changed in the profile keeps its old agent, and you never remove or re-create a bot for it.",
        "then **sync** (steps 1, 4 and 5 above, then `agents.sh drift`)",
    ]
    for a in afters:
        assert got.count(a) == 1, f"{a[:60]!r}... occurs {got.count(a)} times"
    assert "--agent claude --purpose" not in got
elif mode == "section":
    # section FILE START_PREFIX: prints the lines from the one starting with START_PREFIX up to the
    # next heading of the same level (or the next "# ---" banner for a yaml comment).
    ls, start = lines(sys.argv[2]), sys.argv[3]
    idx = [i for i, l in enumerate(ls) if l.startswith(start)]
    assert len(idx) == 1, f"{len(idx)} lines start with {start!r}"
    i = idx[0]; out = [ls[i]]
    if start.startswith("#") and not start.startswith("# ---"):
        level = len(start) - len(start.lstrip("#"))
        stop = lambda l: l.startswith("#") and len(l) - len(l.lstrip("#")) <= level and l[level:level + 1] == " "
    else:
        stop = lambda l: l.startswith("# ---")
    fenced = False
    for l in ls[i + 1:]:
        if l.strip().startswith("```"):
            fenced = not fenced
        if not fenced and stop(l):
            break
        out.append(l)
    print("\n".join(out))
else:
    raise SystemExit(f"unknown {mode}")
PY
ap_py() { python3 "$AP/cmp.py" "$@"; }

# --- AC1: no override, byte-for-byte as the base commit --------------------------------------
check "#38 AC1 — the base manifest is committed: 30 lines, sha256sum format, the three profiles" \
  "[ \$(wc -l < '$AP_FX/render.before-38.sha256') -eq 30 ] && [ \$(grep -cE '^[0-9a-f]{64}  (example|template|prefixed)/(automations\.yaml|bots/[a-z-]+/SOUL\.md)\$' '$AP_FX/render.before-38.sha256') -eq 30 ] && ! grep -q foreman '$AP_FX/render.before-38.sha256'"
# ap_manifest <case> <profile>: the case's squad/ matches the manifest's lines for that profile.
ap_manifest() {
  local c="$AP/sum/$1"; rm -rf "$c"; mkdir -p "$c"
  ln -s "$AP/r/$1/squad" "$c/$2"
  grep -E "  $2/" "$AP_FX/render.before-38.sha256" > "$c/want.sha256"
  [ "$(wc -l < "$c/want.sha256")" -eq 10 ] && (cd "$c" && sha256sum -c --strict --quiet want.sha256)
}
ap_bots() {
  local want="" b p=""; [ "$2" = prefixed ] && p="ld-"
  for b in $AP_BOTS; do want="$want$p$b "; done
  [ "$(cd "$AP/r/$1/squad/bots" && ls -d */ | tr -d / | LC_ALL=C sort | tr '\n' ' ')" = "$want" ]
}
AP_FORMS=("absent|" "roles: (null)|roles:" "roles: {}|roles: {}" "roles: {review: {}}|roles: {review: {}}"
  "roles: {review: {workers: {}}}|roles: {review: {workers: {}}}"
  "roles: {review: {agent: claude, model: claude-opus-5-5}}|roles: {review: {agent: claude, model: claude-opus-5-5}}")
for base in example template prefixed; do
  k=0
  for form in "${AP_FORMS[@]}"; do
    k=$((k + 1)); label="${form%%|*}"; extra="${form#*|}"
    # The last form names the profile's own model: the template's is claude-opus-5-6.
    [ "$base" = template ] && { label="${label//claude-opus-5-5/claude-opus-5-6}"; extra="${extra//claude-opus-5-5/claude-opus-5-6}"; }
    ap_render "ac1-$base-$k" "$base" "$extra"
    v="AP_BASE_OUT_$base"
    f0=$fail
    check "#38 AC1 — $base, $label: automations.yaml and the nine role SOULs match the base manifest" \
      "ap_ok ac1-$base-$k && ap_manifest ac1-$base-$k $base"
    snap_after "$f0" python3 "$SNAP" sha "$AP_FX/render.before-38.sha256" "$base" "$AP/r/ac1-$base-$k/squad"
    check "#38 AC1 — $base, $label: bots/ holds exactly the ten bot folders of the base commit" \
      "ap_ok ac1-$base-$k && ap_bots ac1-$base-$k $base"
    check "#38 AC1 — $base, $label: exit 0 and stdout is exactly the base stdout line" \
      "[ \"\$(cat '$AP/run/ac1-$base-$k/rc')\" = 0 ] && [ \"\$(cat '$AP/run/ac1-$base-$k/stdout')\" = \"\$$v\" ]"
  done
done

# --- AC2: the foreman's SOUL, five known changes ----------------------------------------------
check "#38 AC2 — the foreman fixture is committed" "[ -s '$AP_FX/foreman.before-38.example.md' ]"
f0=$fail
check "#38 AC2 — example, key absent: bots/foreman/SOUL.md is the fixture after exactly the five replacements" \
  "ap_ok ac1-example-1 && ap_py foreman '$AP_FX/foreman.before-38.example.md' '$(ap_f ac1-example-1 bots/foreman/SOUL.md)' '$AP_KITP' Yoan squad"
snap_after "$f0" eval "ap_py foreman '$AP_FX/foreman.before-38.example.md' '$(ap_f ac1-example-1 bots/foreman/SOUL.md)' '$AP_KITP' Yoan squad '$AP/foreman.want' >/dev/null 2>&1; python3 '$SNAP' text foreman.before-38.example.md '$AP/foreman.want' '$(ap_f ac1-example-1 bots/foreman/SOUL.md)'"
check "#38 AC2 — template, key absent: the foreman holds the five after-texts with its own values" \
  "ap_ok ac1-template-1 && ap_py after '$(ap_f ac1-template-1 bots/foreman/SOUL.md)' '$AP_KITP' Alex squad"
check "#38 AC2 — prefixed example, key absent: the foreman (ld-foreman) holds the five after-texts" \
  "ap_ok ac1-prefixed-1 && ap_py after '$(ap_f ac1-prefixed-1 bots/ld-foreman/SOUL.md)' '$AP_KITP' Yoan squad"
check "#38 AC2 — no placeholder left in the rendered foreman" \
  "ap_ok ac1-example-1 && ! grep -q '{{' '$(ap_f ac1-example-1 bots/foreman/SOUL.md)'"

# AC3-AC8 and AC10 (the render of roles overrides, their validation and --print-agents) are
# checked in Go: internal/render (#59 step 2). AC9 keeps only its update.sh check.
# --- AC9: same check everywhere ---------------------------------------------------------------
AP_UNK="(roles: $AP_ROLES_TXT)"
AP_BADMSG="roles has an unknown role 'reviewer' $AP_UNK"
ap_render ac9 example "roles: {reviewer: {model: m}}"
# update.sh check, with KIT_FROM a kit holding this change (this one) and an older installed kit.
U9="$AP/upd"; mkdir -p "$U9/home/.squad" "$U9/old/squad"
mkdir -p "$U9/new"; cp -R "$KIT/squad" "$KIT/templates" "$U9/new/"
cp "$KIT/squad/update.sh" "$U9/old/squad/update.sh"
echo "$AP/r/ac9/ld" > "$U9/home/.squad/clone"
rc9=0; HOME="$U9/home" SQUAD_HOME="$U9/home/.squad" KIT_FROM="$U9/new" PATH="$AP/bin:$PATH" \
  bash "$U9/old/squad/update.sh" check > "$U9/out" 2>&1 || rc9=$?
check "#38 AC9 — invalid roles: update.sh check prints BLOCKED for that squad and exits 3" \
  "[ $rc9 = 3 ] && grep -q '^BLOCKED: the new kit cannot render the squad in $U9/home/.squad' '$U9/out' && grep -qF \"\$AP_BADMSG\" '$U9/out'"

# --- agents.sh (AC11-AC19) --------------------------------------------------------------------
AP_INST_CC='{"ok": true, "result": {"agents": [{"id": "claude", "name": "Claude Code"}, {"id": "codex", "name": "Codex"}]}}'
AP_INST_C='{"ok": true, "result": {"agents": [{"id": "claude", "name": "Claude Code"}]}}'
AP_ACC_OK='{"ok": true, "result": {"claude": {"accounts": [{"id": "acc-c"}], "activeAccountId": "acc-c"}, "codex": {"accounts": [{"id": "acc-x"}], "activeAccountId": "acc-x", "systemDefault": {"hasAuth": false}}, "opencode": {"accounts": [], "activeAccountId": null}, "rateLimits": {"claude": {"used": 1}}}}'
AP_ACC_XOFF='{"ok": true, "result": {"claude": {"accounts": [{"id": "acc-c"}], "activeAccountId": "acc-c"}, "codex": {"accounts": [], "activeAccountId": null, "systemDefault": {"hasAuth": false}}, "rateLimits": {}}}'
AP_ACC_COFF='{"ok": true, "result": {"claude": {"accounts": [], "activeAccountId": null}, "codex": {"accounts": [{"id": "acc-x"}], "activeAccountId": "acc-x", "systemDefault": {"hasAuth": false}}}}'
AP_ACC_XSYS='{"ok": true, "result": {"claude": {"accounts": [{"id": "acc-c"}], "activeAccountId": "acc-c"}, "codex": {"accounts": [], "activeAccountId": null, "systemDefault": {"hasAuth": true}}}}'
AP_ACC_XEMPTY='{"ok": true, "result": {"claude": {"accounts": [{"id": "acc-c"}], "activeAccountId": "acc-c"}, "codex": {"accounts": [], "activeAccountId": ""}}}'
AP_OK_C='✅ agent claude: installed and signed in'
AP_OK_X='✅ agent codex: installed and signed in'
AP_MISS_X='❌ agent codex: not installed on this server (orca-ide agent installed does not list it)'
AP_MISS_C='❌ agent claude: not installed on this server (orca-ide agent installed does not list it)'
AP_OFF_X='❌ agent codex: installed but not signed in (orca-ide account add --agent codex, then orca-ide account select --agent codex)'
AP_OFF_C='❌ agent claude: installed but not signed in (orca-ide account add --agent claude, then orca-ide account select --agent claude)'

# ap_agents <case> <base> <profile extra> <installed|ERR:text> <accounts|ERR:text> <bots|ERR:text> <args...>
# Sets up the squad's home $AP/a/<case>/h/.squad (clone file → the profile's clone) and the fake's
# answers (an ERR: text is printed on stderr with no final newline, so "newlines as spaces" has
# only one reading), then runs `agents.sh <args>` with SQUAD_HOME set. Unless AP_NO_SQUAD_HOME=1: then
# HOME/.squad is the home and SQUAD_HOME is unset. Writes $AP/run/<case>/{rc,stdout,stderr,log}.
ap_agents() {
  local n="$1" base="$2" extra="$3" inst="$4" acc="$5" bots="$6" d="$AP/a/$1" rc=0 f v
  shift 6
  rm -rf "$d" "$AP/run/$n"; mkdir -p "$d/clone" "$d/h/.squad" "$d/orca" "$AP/run/$n"
  cp -R "$KIT/examples/la-douloureuse/.factory" "$d/clone/"
  [ "$base" = prefixed ] && printf 'bot_prefix: ld\n' >> "$d/clone/.factory/project.yaml"
  [ -n "$extra" ] && printf '%s\n' "$extra" >> "$d/clone/.factory/project.yaml"
  echo "$d/clone" > "$d/h/.squad/clone"
  for f in installed accounts bots; do
    case $f in installed) v="$inst" ;; accounts) v="$acc" ;; bots) v="$bots" ;; esac
    if [ "${v#ERR:}" != "$v" ]; then printf '%b' "${v#ERR:}" > "$d/orca/$f.err"
    else printf '%s\n' "$v" > "$d/orca/$f.out"; fi
  done
  : > "$AP/run/$n/log"
  if [ "${AP_NO_SQUAD_HOME:-}" = 1 ]; then
    (cd "$d" && env -u SQUAD_HOME HOME="$d/h" PATH="$AP/bin:$PATH" AP_ORCA="$d/orca" AP_LOG="$AP/run/$n/log" \
      AP_GH_LOG="$AP_GH_LOG" bash "$KIT/squad/agents.sh" "$@") > "$AP/run/$n/stdout" 2> "$AP/run/$n/stderr" || rc=$?
  else
    (cd "$d" && HOME="$d/h" SQUAD_HOME="$d/h/.squad" PATH="$AP/bin:$PATH" AP_ORCA="$d/orca" AP_LOG="$AP/run/$n/log" \
      AP_GH_LOG="$AP_GH_LOG" bash "$KIT/squad/agents.sh" "$@") > "$AP/run/$n/stdout" 2> "$AP/run/$n/stderr" || rc=$?
  fi
  echo "$rc" > "$AP/run/$n/rc"
}
ap_rc() { [ "$(cat "$AP/run/$1/rc")" = "$2" ]; }
# ap_out <case> <line>...: stdout is exactly these lines.
ap_out() { local n="$1"; shift; [ "$(cat "$AP/run/$n/stdout")" = "$(printf '%s\n' "$@")" ]; }
ap_err() { grep -qxF -- "$2" "$AP/run/$1/stderr"; }
ap_nomark() { ! grep -qE '✅|❌|⚠️' "$AP/run/$1/stdout"; }
# ap_log <case> <call>...: the fake logged exactly these calls (any order).
ap_log() { local n="$1"; shift; [ "$(LC_ALL=C sort "$AP/run/$n/log")" = "$(printf '%s\n' "$@" | LC_ALL=C sort)" ]; }
AP_REVIEW_CODEX="roles: {review: {agent: codex}}"

# agents.sh contract (section preamble, checked under AC11)
check "#38 AC11 — squad/agents.sh exists" "[ -f '$KIT/squad/agents.sh' ]"
ap_agents ac11-usage example "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_OK" '{"result": {"bots": []}}' bogus
check "#38 AC11 — agents.sh with any other argument: usage on stderr, exit 2, no Orca call" \
  "ap_rc ac11-usage 2 && [ -s '$AP/run/ac11-usage/stderr' ] && [ ! -s '$AP/run/ac11-usage/log' ]"
ap_agents ac11-noclone example "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_OK" '{"result": {"bots": []}}' check
rm -f "$AP/a/ac11-noclone/h/.squad/clone"
(cd "$AP/a/ac11-noclone" && HOME="$AP/a/ac11-noclone/h" SQUAD_HOME="$AP/a/ac11-noclone/h/.squad" PATH="$AP/bin:$PATH" \
  AP_ORCA="$AP/a/ac11-noclone/orca" AP_LOG="$AP/run/ac11-noclone/log" AP_GH_LOG="$AP_GH_LOG" \
  bash "$KIT/squad/agents.sh" check) > "$AP/run/ac11-noclone/stdout" 2> "$AP/run/ac11-noclone/stderr" && rc=0 || rc=$?
echo "$rc" > "$AP/run/ac11-noclone/rc"
check "#38 AC11 — agents.sh with no <home>/clone: a message on stderr, exit 1" \
  "ap_rc ac11-noclone 1 && [ -s '$AP/run/ac11-noclone/stderr' ] && ap_nomark ac11-noclone"
ap_agents ac11-badprof example "roles: {reviewer: {model: m}}" "$AP_INST_CC" "$AP_ACC_OK" '{"result": {"bots": []}}' check
check "#38 AC11 — agents.sh when --print-agents fails: its message on stderr, exit 1" \
  "ap_rc ac11-badprof 1 && grep -qF \"\$AP_BADMSG\" '$AP/run/ac11-badprof/stderr' && ap_nomark ac11-badprof"

# AC11: every agent present
ap_agents ac11 example "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_OK" '{"result": {"bots": []}}' check
check "#38 AC11 — check: prints exactly the claude then codex '✅ installed and signed in' lines" \
  "ap_out ac11 \"\$AP_OK_C\" \"\$AP_OK_X\""
check "#38 AC11 — check: every agent present → exit 0" "ap_rc ac11 0"
check "#38 AC11 — check: the fake logged exactly 'agent installed --json' and 'account list --json'" \
  "ap_log ac11 'agent installed --json' 'account list --json'"
AP_NO_SQUAD_HOME=1 ap_agents ac11-home example "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_OK" '{"result": {"bots": []}}' check
check "#38 AC11 — check without SQUAD_HOME reads \$HOME/.squad: same output, exit 0" \
  "ap_rc ac11-home 0 && ap_out ac11-home \"\$AP_OK_C\" \"\$AP_OK_X\""

# AC12: a missing agent
ap_agents ac12 example "$AP_REVIEW_CODEX" "$AP_INST_C" "$AP_ACC_OK" '{"result": {"bots": []}}' check
check "#38 AC12 — check, codex not installed: ✅ claude then ❌ codex not installed" \
  "ap_out ac12 \"\$AP_OK_C\" \"\$AP_MISS_X\""
check "#38 AC12 — check, codex not installed: stderr names it, exit 1" \
  "ap_rc ac12 1 && ap_err ac12 'agents.sh: missing or signed out: codex'"
ap_agents ac12-both example "$AP_REVIEW_CODEX" '{"ok": true, "result": {"agents": [{"id": "opencode"}]}}' "$AP_ACC_OK" '{"result": {"bots": []}}' check
check "#38 AC12 — check, claude and codex not installed: two ❌ lines, stderr 'claude, codex', exit 1" \
  "ap_rc ac12-both 1 && ap_out ac12-both \"\$AP_MISS_C\" \"\$AP_MISS_X\" && ap_err ac12-both 'agents.sh: missing or signed out: claude, codex'"

# AC13: a signed-out agent
ap_agents ac13 example "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_XOFF" '{"result": {"bots": []}}' check
check "#38 AC13 — check, codex signed out: ✅ claude then ❌ codex installed but not signed in" \
  "ap_out ac13 \"\$AP_OK_C\" \"\$AP_OFF_X\""
check "#38 AC13 — check, codex signed out: stderr names it, exit 1" \
  "ap_rc ac13 1 && ap_err ac13 'agents.sh: missing or signed out: codex'"
ap_agents ac13-c example "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_COFF" '{"result": {"bots": []}}' check
check "#38 AC13 — check, claude with activeAccountId null: the same ❌ line for claude, exit 1" \
  "ap_rc ac13-c 1 && ap_out ac13-c \"\$AP_OFF_C\" \"\$AP_OK_X\" && ap_err ac13-c 'agents.sh: missing or signed out: claude'"
ap_agents ac13-both example "$AP_REVIEW_CODEX" "$AP_INST_C" "$AP_ACC_XOFF" '{"result": {"bots": []}}' check
check "#38 AC13 — check, codex both missing and signed out: only the 'not installed' line" \
  "ap_rc ac13-both 1 && ap_out ac13-both \"\$AP_OK_C\" \"\$AP_MISS_X\""

# AC14: what "signed in" means
ap_agents ac14 example "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_XSYS" '{"result": {"bots": []}}' check
check "#38 AC14 — codex with activeAccountId null and systemDefault.hasAuth true is signed in" \
  "ap_rc ac14 0 && ap_out ac14 \"\$AP_OK_C\" \"\$AP_OK_X\""
ap_agents ac14-empty example "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_XEMPTY" '{"result": {"bots": []}}' check
check "#38 AC14 — an empty activeAccountId string (no systemDefault) is not signed in" \
  "ap_rc ac14-empty 1 && ap_out ac14-empty \"\$AP_OK_C\" \"\$AP_OFF_X\""

# AC15: Orca cannot be read (fail closed, exit 4, nothing checked)
AP_ERR_TXT='orca-ide: cannot reach the Orca server'
ap_ac15() { # <case> <installed> <accounts> <expected stderr line> <label>
  ap_agents "$1" example "$AP_REVIEW_CODEX" "$2" "$3" '{"result": {"bots": []}}' check
  printf '%s' "$4" > "$AP/run/$1/want"
  check "#38 AC15 — $5: exact stderr line, no ✅/❌/⚠️ line, exit 4" \
    "ap_rc $1 4 && ap_err $1 \"\$(cat '$AP/run/$1/want')\" && ap_nomark $1"
}
ap_ac15 ac15-ie "ERR:$AP_ERR_TXT" "$AP_ACC_OK" \
  "agents.sh: cannot read the agents or accounts from Orca (orca-ide agent installed: $AP_ERR_TXT). Nothing was checked." "agent installed exits 1"
ap_ac15 ac15-ae "$AP_INST_CC" "ERR:$AP_ERR_TXT" \
  "agents.sh: cannot read the agents or accounts from Orca (orca-ide account list: $AP_ERR_TXT). Nothing was checked." "account list exits 1"
ap_ac15 ac15-ij "not json" "$AP_ACC_OK" \
  "agents.sh: cannot read the agents or accounts from Orca (orca-ide agent installed: unexpected JSON). Nothing was checked." "agent installed prints 'not json'"
ap_ac15 ac15-ir '{"result": {}}' "$AP_ACC_OK" \
  "agents.sh: cannot read the agents or accounts from Orca (orca-ide agent installed: unexpected JSON). Nothing was checked." "agent installed prints {\"result\": {}}"
ap_ac15 ac15-aj "$AP_INST_CC" "not json" \
  "agents.sh: cannot read the agents or accounts from Orca (orca-ide account list: unexpected JSON). Nothing was checked." "account list prints 'not json'"
ap_ac15 ac15-ao "$AP_INST_CC" '{"ok": true}' \
  "agents.sh: cannot read the agents or accounts from Orca (orca-ide account list: unexpected JSON). Nothing was checked." "account list prints {\"ok\": true}"
ap_ac15 ac15-al "$AP_INST_CC" '{"result": []}' \
  "agents.sh: cannot read the agents or accounts from Orca (orca-ide account list: unexpected JSON). Nothing was checked." "account list prints {\"result\": []}"
# The error is cut at 300 characters, newlines as spaces.
AP_LONG_Y="$(printf 'y%.0s' $(seq 1 395))"
ap_ac15 ac15-long "ERR:line one\\n$AP_LONG_Y" "$AP_ACC_OK" \
  "agents.sh: cannot read the agents or accounts from Orca (orca-ide agent installed: line one ${AP_LONG_Y:0:291}). Nothing was checked." "a two-line 400-character error is cut at 300 characters, newline as a space"

# AC16: an agent whose sign-in Orca cannot report
ap_agents ac16 example "roles: {review: {agent: gemini}}" \
  '{"ok": true, "result": {"agents": [{"id": "claude"}, {"id": "gemini"}]}}' \
  '{"ok": true, "result": {"claude": {"accounts": [{"id": "acc-c"}], "activeAccountId": "acc-c"}, "codex": {"accounts": [], "activeAccountId": null, "systemDefault": {"hasAuth": false}}}}' \
  '{"result": {"bots": []}}' check
check "#38 AC16 — gemini listed but unknown to account list: the ⚠️ 'check it by hand' line" \
  "ap_out ac16 \"\$AP_OK_C\" '⚠️  agent gemini: installed; Orca cannot tell whether it is signed in: check it by hand'"
check "#38 AC16 — the ⚠️ line alone does not fail the check: exit 0" "ap_rc ac16 0"

# AC17: the install runs the check
ap_py section "$KIT/.claude/skills/install-squad/SKILL.md" "## 6. " > "$AP/skill6.md" 2>/dev/null || : > "$AP/skill6.md"
check "#38 AC17 — the skill's step 6 runs agents.sh check as orca with the squad's SQUAD_HOME, after the render" \
  "grep -qF 'sudo -iu orca env SQUAD_HOME=<home> /home/orca/agentic-squad/squad/agents.sh check' '$AP/skill6.md' && [ \$(grep -nF 'squad/render.sh' '$AP/skill6.md' | head -1 | cut -d: -f1) -lt \$(grep -nF 'squad/agents.sh check' '$AP/skill6.md' | head -1 | cut -d: -f1) ]"
check "#38 AC17 — the skill's step 6 says what to do on a ❌ line: the kit installs only Claude" \
  "grep -qF '❌' '$AP/skill6.md' && grep -qiE 'only Claude|Claude only' '$AP/skill6.md'"
check "#38 AC17 — docs/manual-setup.md has step 6.4 running agents.sh check" \
  "grep -E '^\| 6\.4 \|' '$KIT/docs/manual-setup.md' | grep -qF 'squad/agents.sh check'"
check "#38 AC17 — the foreman's 'build the squad' step 2 runs agents.sh check" \
  "ap_ok ac1-example-1 && grep -E '^2\. ' '$(ap_f ac1-example-1 bots/foreman/SOUL.md)' | grep -qF 'SQUAD_HOME=squad /home/orca/agentic-squad/squad/agents.sh check'"
f0=$fail
check "#38 AC17 — install/bootstrap.sh still installs only claude (byte-identical to the base commit)" \
  "python3 '$SNAP' file '$KIT' install/bootstrap.sh"
snap_after "$f0" python3 "$SNAP" file "$KIT" install/bootstrap.sh
check "#38 AC17 — install/bootstrap.sh installs Claude Code and no other agent" \
  "[ \$(grep -cF 'https://claude.ai/install.sh' '$KIT/install/bootstrap.sh') -eq 1 ] && ! grep -qiE 'codex|gemini|opencode|aider|cursor-agent|@openai/|@google/' '$KIT/install/bootstrap.sh'"

# AC18: drift, a bot whose agent changed
AP_BOTS18='{"ok": true, "result": {"bots": [{"name": "ld-review", "agent": "claude"}, {"name": "ld-dev", "agent": "claude"}, {"name": "review", "agent": "claude"}]}}'
AP_BOTS19='{"ok": true, "result": {"bots": [{"name": "ld-review", "agent": "codex"}, {"name": "ld-dev", "agent": "claude"}, {"name": "review", "agent": "claude"}]}}'
AP_DRIFT_LINE='⚠️  bot ld-review runs claude, the profile says codex: it keeps claude. The kit never re-creates a bot (its conversation history would be lost); to switch, remove it in Orca, then sync.'
AP_SAME='✅ every bot runs the agent the profile gives it'
ap_agents ac18 prefixed "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_OK" "$AP_BOTS18" drift
check "#38 AC18 — drift: prints exactly the one ⚠️ line for ld-review (claude → codex)" \
  "ap_out ac18 \"\$AP_DRIFT_LINE\""
check "#38 AC18 — drift: exit 0" "ap_rc ac18 0"
check "#38 AC18 — drift: the fake logged exactly one call, 'bot list --json' (no create, rm or automations)" \
  "ap_log ac18 'bot list --json'"

# AC19: drift, nothing changed / Orca cannot be read / the foreman ignored
ap_agents ac19 prefixed "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_OK" "$AP_BOTS19" drift
check "#38 AC19 — drift, ld-review already on codex: prints exactly the ✅ line, exit 0" \
  "ap_rc ac19 0 && ap_out ac19 \"\$AP_SAME\""
ap_agents ac19-fail prefixed "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_OK" "ERR:$AP_ERR_TXT" drift
check "#38 AC19 — drift, bot list exits 1: exact stderr line, empty stdout, exit 4" \
  "ap_rc ac19-fail 4 && ap_err ac19-fail 'agents.sh: cannot read the bots from Orca (orca-ide bot list: $AP_ERR_TXT). Nothing was checked.' && [ ! -s '$AP/run/ac19-fail/stdout' ]"
k=0
for shape in 'not json' '{"ok": true}' '{"result": {"bots": {}}}'; do
  k=$((k + 1))
  ap_agents "ac19-shape$k" prefixed "$AP_REVIEW_CODEX" "$AP_INST_CC" "$AP_ACC_OK" "$shape" drift
  check "#38 AC19 — drift, bot list prints $shape: 'unexpected JSON' on stderr, empty stdout, exit 4" \
    "ap_rc ac19-shape$k 4 && ap_err ac19-shape$k 'agents.sh: cannot read the bots from Orca (orca-ide bot list: unexpected JSON). Nothing was checked.' && [ ! -s '$AP/run/ac19-shape$k/stdout' ]"
done
AP_BOTS_F='{"ok": true, "result": {"bots": [{"name": "ld-foreman", "agent": "claude"}'
for b in dev discovery gatekeeper po release review spec spec-review tests; do AP_BOTS_F="$AP_BOTS_F, {\"name\": \"ld-$b\", \"agent\": \"codex\"}"; done
AP_BOTS_F="$AP_BOTS_F]}}"
ap_agents ac19-fore prefixed "" "$AP_INST_CC" "$AP_ACC_OK" "$AP_BOTS_F" drift
sed -i.bak 's/^agent: claude$/agent: codex/' "$AP/a/ac19-fore/clone/.factory/project.yaml"
(cd "$AP/a/ac19-fore" && HOME="$AP/a/ac19-fore/h" SQUAD_HOME="$AP/a/ac19-fore/h/.squad" PATH="$AP/bin:$PATH" \
  AP_ORCA="$AP/a/ac19-fore/orca" AP_LOG="$AP/run/ac19-fore/log" AP_GH_LOG="$AP_GH_LOG" \
  bash "$KIT/squad/agents.sh" drift) > "$AP/run/ac19-fore/stdout" 2> "$AP/run/ac19-fore/stderr" && rc=0 || rc=$?
echo "$rc" > "$AP/run/ac19-fore/rc"
check "#38 AC19 — drift ignores the foreman (top-level agent codex, ld-foreman on claude): ✅ line, exit 0" \
  "grep -q '^agent: codex\$' '$AP/a/ac19-fore/clone/.factory/project.yaml' && ap_rc ac19-fore 0 && ap_out ac19-fore \"\$AP_SAME\""
check "#38 AC11 — agents.sh never calls gh (check and drift)" "[ ! -s '$AP_GH_LOG' ]"

# --- AC22: the template -----------------------------------------------------------------------
f0=$fail
check "#38 AC22 — the template still renders as in criterion 1" \
  "ap_ok ac1-template-1 && ap_manifest ac1-template-1 template && [ \"\$(cat '$AP/run/ac1-template-1/stdout')\" = \"\$AP_BASE_OUT_template\" ]"
snap_after "$f0" python3 "$SNAP" sha "$AP_FX/render.before-38.sha256" template "$AP/r/ac1-template-1/squad"

# --- AC23: the server default model stays the top-level model ---------------------------------
f0=$fail
check "#38 AC23 — install/bootstrap.sh is byte-identical to the base commit's (frozen sha256)" \
  "python3 '$SNAP' file '$KIT' install/bootstrap.sh"
snap_after "$f0" python3 "$SNAP" file "$KIT" install/bootstrap.sh
check "#38 AC23 — install/bootstrap.sh sets the default model from SQUAD_MODEL" \
  "grep -qxF 'SQUAD_MODEL=\"\${SQUAD_MODEL:-claude-opus-5-5}\"' '$KIT/install/bootstrap.sh' && grep -F 'jq --arg m \"\$SQUAD_MODEL\"' '$KIT/install/bootstrap.sh' | grep -qF '.model = \\\$m'"
check "#38 AC23 — the skill's bootstrap command still passes SQUAD_MODEL=<model>, no per-role model" \
  "grep -F 'bash bootstrap.sh' '$KIT/.claude/skills/install-squad/SKILL.md' | grep -F 'SQUAD_MODEL=<model>' | grep -qvi 'role'"
check "#38 AC23 — the skill gives SQUAD_MODEL no other value" \
  "[ \$(grep -oE 'SQUAD_MODEL=[^ ]*' '$KIT/.claude/skills/install-squad/SKILL.md' | grep -vcxF 'SQUAD_MODEL=<model>') -eq 0 ] && grep -qF 'SQUAD_MODEL=<model>' '$KIT/.claude/skills/install-squad/SKILL.md'"
