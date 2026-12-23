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
# #67, as produced.

echo "Agent and model per role (#38)"
AP="$TMP/ap"; mkdir -p "$AP/r" "$AP/run" "$AP/sum"
AP_FX="$KIT/tests/fixtures"
AP_CLONE=/home/orca/projects/la-douloureuse
AP_KITP=/home/orca/agentic-squad
AP_BOTS="dev discovery foreman gatekeeper po release review spec spec-review tests"
# The base stdout lines (render.py of the base commit, Render arguments), as produced.
AP_BASE_OUT_example='Rendered 10 bots for yoanbernabeu/la-douloureuse into squad (bots write in French, model claude-opus-5-5, foreman: foreman).'
AP_BASE_OUT_template='Rendered 10 bots for your-org/your-repo into squad (bots write in English, model claude-opus-5-6, foreman: foreman).'
AP_BASE_OUT_prefixed='Rendered 10 bots for yoanbernabeu/la-douloureuse into squad (bots write in French, model claude-opus-5-5, foreman: ld-foreman).'
# The sha256 of install/bootstrap.sh on the base commit, as produced, is its line in
# tests/fixtures/files.sha256 (#63). A failing snapshot check prints its diff or file list just
# after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }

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

# AC3-AC10 (the render of roles overrides, their validation, --print-agents, and update.sh
# check's BLOCKED on them) are checked in Go: internal/render and internal/cli (#59 step 2).
# AC11-AC16, AC18 and AC19 (what agents.sh check and drift do) are checked in Go:
# internal/cli agents_test.go (#59 step 2). AC17 stays: the install and the foreman run it.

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
