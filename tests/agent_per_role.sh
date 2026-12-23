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
import os, sys, yaml

def text(p):
    return open(p, encoding="utf-8").read()

def lines(p):
    return text(p).split("\n")

def tree(root):
    out = {}
    for d, _, fs in os.walk(root):
        for f in fs:
            p = os.path.join(d, f)
            out[os.path.relpath(p, root)] = open(p, "rb").read()
    return out

mode = sys.argv[1]
if mode == "only":
    # only REF NEW [path...]: same files; every file but the listed ones byte-identical;
    # each listed file differs. project.yaml is the profile's verbatim copy (criterion 1: "not
    # compared"): it holds the roles key itself, so it is left out.
    ref, new, allowed = tree(sys.argv[2]), tree(sys.argv[3]), set(sys.argv[4:])
    ref.pop("project.yaml", None); new.pop("project.yaml", None)
    assert set(ref) == set(new), f"files differ: {sorted(set(ref) ^ set(new))}"
    diff = sorted(k for k in ref if ref[k] != new[k])
    assert set(diff) == allowed, f"files that differ: {diff}, expected {sorted(allowed)}"
elif mode == "sub":
    # sub REF NEW OLD NEW_TEXT COUNT: NEW equals REF with OLD (COUNT times in REF) replaced.
    ref, got, old, rep, count = text(sys.argv[2]), text(sys.argv[3]), sys.argv[4], sys.argv[5], int(sys.argv[6])
    assert ref.count(old) == count, f"{old!r} occurs {ref.count(old)} times in the reference"
    assert got == ref.replace(old, rep), "file is not the reference with the replacement"
elif mode == "autos":
    # autos REF NEW [bot=model...]: NEW equals REF with one line "  model: <m>" added at the end
    # of each entry whose bot is listed, and nothing else changed.
    ref, got = lines(sys.argv[2]), lines(sys.argv[3])
    want_model = dict(a.split("=", 1) for a in sys.argv[4:])
    out, cur = [], None
    def close():
        if cur in want_model:
            out.append("  " + yaml.safe_dump({"model": want_model[cur]}, width=200).strip())
    body_end = len(ref)
    while body_end > 0 and ref[body_end - 1] == "":
        body_end -= 1
    for i, l in enumerate(ref):
        if i == body_end:
            close(); cur = None
        if l.startswith("- bot: "):
            close(); cur = l[len("- bot: "):]
        out.append(l)
    if body_end == len(ref):
        close()
    assert got == out, "automations.yaml is not the reference with the expected model lines: " + \
        str([(i + 1, a, b) for i, (a, b) in enumerate(zip(out, got)) if a != b][:3] or (len(out), len(got)))
    d = yaml.safe_load("\n".join(got))
    for a in d["automations"]:
        if a["bot"] in want_model:
            assert list(a)[-1] == "model" and a["model"] == want_model[a["bot"]], a["name"]
        else:
            assert "model" not in a, a["name"]
elif mode == "models":
    # models FILE default [bot=model...]: defaults.model, and the model key of each entry
    # (last key, only for the listed bots).
    d = yaml.safe_load(text(sys.argv[2]))
    assert d["defaults"]["model"] == sys.argv[3], d["defaults"]["model"]
    want_model = dict(a.split("=", 1) for a in sys.argv[4:])
    for a in d["automations"]:
        if a["bot"] in want_model:
            assert list(a)[-1] == "model" and a["model"] == want_model[a["bot"]], f"{a['name']}: {a}"
        else:
            assert "model" not in a, f"{a['name']} has a model key"
elif mode == "step3":
    # step3 REF NEW ENDING: NEW equals REF but the step-3 line, whose sentence ends with ENDING
    # instead of ", where `<agent>` is `claude` for every bot."
    ref, got, ending = lines(sys.argv[2]), lines(sys.argv[3]), sys.argv[4]
    base = ", where `<agent>` is `claude` for every bot."
    idx = [i for i, l in enumerate(ref) if l.startswith("3. For each folder `bots/<name>/`")]
    assert len(idx) == 1, "no single step-3 line in the reference"
    j = idx[0]
    assert ref[j].count(base) == 1, f"reference step 3 is {ref[j]!r}"
    assert len(ref) == len(got), "line count differs"
    diff = [i for i in range(len(ref)) if ref[i] != got[i]]
    assert diff in ([j], []) and got[j] == ref[j].replace(base, ending), f"step 3 is {got[j]!r}; lines that differ: {diff}"
elif mode == "foreman":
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
elif mode == "yamlblocks":
    # yamlblocks SECTION_FILE OUTDIR: writes each ```yaml block of the section to OUTDIR/<n>.yaml,
    # prints how many there are.
    ls, outdir = lines(sys.argv[2]), sys.argv[3]
    blocks, cur, fence = [], None, False
    for l in ls:
        s = l.strip()
        if cur is None and s == "```yaml":
            cur = []
        elif cur is not None and s == "```":
            blocks.append("\n".join(cur) + "\n"); cur = None
        elif cur is not None:
            cur.append(l)
    other = [l for l in ls if l.strip().startswith("```") and l.strip() not in ("```yaml", "```")]
    for k, b in enumerate(blocks, 1):
        open(os.path.join(outdir, f"{k}.yaml"), "w").write(b)
    prose, on = [], False
    for l in ls:
        if l.strip().startswith("```"):
            on = not on
        elif not on:
            prose.append(l)
    open(os.path.join(outdir, "prose.txt"), "w").write("\n".join(prose) + "\n")
    print(len(blocks) if not other else -1)
elif mode == "rolesblock":
    # rolesblock FILE ROLE: FILE is one complete `roles:` mapping that sets a model for ROLE.
    d = yaml.safe_load(text(sys.argv[2]))
    assert isinstance(d, dict) and list(d) == ["roles"], d
    r = d["roles"][sys.argv[3]]
    assert isinstance(r.get("model"), str) and r["model"] != "claude-opus-5-5", r
    print(r["model"])
elif mode == "roleof":
    # roleof FILE: prints the one role whose model the roles block sets.
    d = yaml.safe_load(text(sys.argv[2]))
    rs = [k for k, v in (d.get("roles") or {}).items() if isinstance(v, dict) and "model" in v]
    assert len(rs) == 1, rs
    print(rs[0])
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

# --- AC3: one role's agent and model ----------------------------------------------------------
ap_render ref example
ap_render ref-pre prefixed
AP_COMMON_DEF='- Agent and model: when you start a worker, always pass `--agent claude --model claude-opus-5-5`.'
ap_render ac3 example "roles: {review: {agent: codex, model: gpt-5.5}}"
check "#38 AC3 — review agent+model: only bots/review/SOUL.md, automations.yaml and bots/foreman/SOUL.md differ" \
  "ap_ok ref && ap_ok ac3 && ap_py only '$AP/r/ref/squad' '$AP/r/ac3/squad' bots/review/SOUL.md automations.yaml bots/foreman/SOUL.md"
check "#38 AC3 — review SOUL: the COMMON line passes --agent codex --model gpt-5.5, no other line differs" \
  "ap_ok ac3 && grep -qxF -- '- Agent and model: when you start a worker, always pass \`--agent codex --model gpt-5.5\`.' '$(ap_f ac3 bots/review/SOUL.md)' && ap_py sub '$(ap_f ref bots/review/SOUL.md)' '$(ap_f ac3 bots/review/SOUL.md)' \"\$AP_COMMON_DEF\" '- Agent and model: when you start a worker, always pass \`--agent codex --model gpt-5.5\`.' 1"
check "#38 AC3 — automations.yaml: \"Code review\" gains a last key model: gpt-5.5, no other line differs" \
  "ap_ok ac3 && ap_py autos '$(ap_f ref automations.yaml)' '$(ap_f ac3 automations.yaml)' review=gpt-5.5 && ap_py models '$(ap_f ac3 automations.yaml)' claude-opus-5-5 review=gpt-5.5"
check "#38 AC3 — foreman step 3: codex for review, claude for every other bot; no other line differs" \
  "ap_ok ac3 && ap_py step3 '$(ap_f ref bots/foreman/SOUL.md)' '$(ap_f ac3 bots/foreman/SOUL.md)' ', where \`<agent>\` is \`codex\` for \`review\`, and \`claude\` for every other bot.'"

# --- AC4: a role's workers only ---------------------------------------------------------------
ap_render ac4 example "roles: {dev: {workers: {agent: codex, model: gpt-5.5}}}"
check "#38 AC4 — dev workers override: only bots/dev/SOUL.md differs" \
  "ap_ok ref && ap_ok ac4 && ap_py only '$AP/r/ref/squad' '$AP/r/ac4/squad' bots/dev/SOUL.md"
check "#38 AC4 — dev SOUL: the worker step passes --agent codex --model gpt-5.5 --worktree new-child --repo <clone>" \
  "ap_ok ac4 && grep -qF '(\`--agent codex --model gpt-5.5 --worktree new-child --repo /home/orca/projects/la-douloureuse\`, ' '$(ap_f ac4 bots/dev/SOUL.md)'"
check "#38 AC4 — dev SOUL: the COMMON line passes --agent codex --model gpt-5.5, nothing else changes" \
  "ap_ok ac4 && grep -qxF -- '- Agent and model: when you start a worker, always pass \`--agent codex --model gpt-5.5\`.' '$(ap_f ac4 bots/dev/SOUL.md)' && ap_py sub '$(ap_f ref bots/dev/SOUL.md)' '$(ap_f ac4 bots/dev/SOUL.md)' '--agent claude --model claude-opus-5-5' '--agent codex --model gpt-5.5' 2"
check "#38 AC4 — dev workers override: automations.yaml (no model on Implement) and the foreman equal the reference" \
  "ap_ok ac4 && cmp -s '$(ap_f ref automations.yaml)' '$(ap_f ac4 automations.yaml)' && cmp -s '$(ap_f ref bots/foreman/SOUL.md)' '$(ap_f ac4 bots/foreman/SOUL.md)'"

# --- AC5: partial overrides fall back to the defaults -----------------------------------------
AP_EVERY=', where `<agent>` is `claude` for every bot.'
AP_A2=', where `<agent>` is `a2` for `dev`, and `claude` for every other bot.'
AP_AC5=("{dev: {model: m2}}|--agent claude --model m2|m2|$AP_EVERY"
  "{dev: {agent: a2}}|--agent a2 --model claude-opus-5-5||$AP_A2"
  "{dev: {model: m2, workers: {agent: a3}}}|--agent a3 --model m2|m2|$AP_EVERY"
  "{dev: {agent: a2, workers: {model: m3}}}|--agent a2 --model m3||$AP_A2")
k=0
for row in "${AP_AC5[@]}"; do
  k=$((k + 1))
  IFS='|' read -r val flags imodel ending <<< "$row"
  ap_render "ac5-$k" example "roles: $val"
  if [ -n "$imodel" ]; then mod="dev=$imodel"; mdesc="model: $imodel"; else mod=""; mdesc="no model key"; fi
  check "#38 AC5 — roles: $val → dev's worker flags are '$flags' in both places" \
    "ap_ok ac5-$k && ap_py sub '$(ap_f ref bots/dev/SOUL.md)' '$(ap_f ac5-$k bots/dev/SOUL.md)' '--agent claude --model claude-opus-5-5' '$flags' 2"
  check "#38 AC5 — roles: $val → \"Implement\" has $mdesc, no other entry changes" \
    "ap_ok ac5-$k && ap_py autos '$(ap_f ref automations.yaml)' '$(ap_f ac5-$k automations.yaml)' $mod"
  check "#38 AC5 — roles: $val → the foreman's step 3 ends with: $ending" \
    "ap_ok ac5-$k && ap_py step3 '$(ap_f ref bots/foreman/SOUL.md)' '$(ap_f ac5-$k bots/foreman/SOUL.md)' '$ending'"
  check "#38 AC5 — roles: $val → every other file equals the reference's" \
    "ap_ok ac5-$k && ap_py only '$AP/r/ref/squad' '$AP/r/ac5-$k/squad' bots/dev/SOUL.md \$(cmp -s '$(ap_f ref automations.yaml)' '$(ap_f ac5-$k automations.yaml)' || echo automations.yaml) \$(cmp -s '$(ap_f ref bots/foreman/SOUL.md)' '$(ap_f ac5-$k bots/foreman/SOUL.md)' || echo bots/foreman/SOUL.md)"
done

# --- AC6: a role with several automations -----------------------------------------------------
ap_render ac6 example "roles: {gatekeeper: {model: claude-haiku-5-5}}"
# #35 AC4: the eleventh automation, "Stale locks", is the gatekeeper's too and takes its model.
check "#38 AC6 — gatekeeper model: \"Checkpoints\", \"Relay human decisions\" and \"Stale locks\" (#35) end with model: claude-haiku-5-5, no other entry has one" \
  "ap_ok ac6 && ap_py models '$(ap_f ac6 automations.yaml)' claude-opus-5-5 gatekeeper=claude-haiku-5-5 && [ \$(grep -c '^  model: claude-haiku-5-5\$' '$(ap_f ac6 automations.yaml)') -eq 3 ]"
check "#38 AC6 — gatekeeper model: the two entries are the reference's plus the model line, nothing else" \
  "ap_ok ac6 && ap_py autos '$(ap_f ref automations.yaml)' '$(ap_f ac6 automations.yaml)' gatekeeper=claude-haiku-5-5"

# --- AC7: the {{bot_agents}} sentence, and when a model key is added --------------------------
ap_render ac7 prefixed "roles: {review: {agent: codex}, spec-review: {agent: codex}}"
check "#38 AC7 — prefixed, review and spec-review on codex: ld-foreman's step 3 names ld-review then ld-spec-review" \
  "ap_ok ref-pre && ap_ok ac7 && ap_py step3 '$(ap_f ref-pre bots/ld-foreman/SOUL.md)' '$(ap_f ac7 bots/ld-foreman/SOUL.md)' ', where \`<agent>\` is \`codex\` for \`ld-review\`, \`codex\` for \`ld-spec-review\`, and \`claude\` for every other bot.'"
check "#38 AC7 — bot agents changed, bot models not: no automation gets a model key" \
  "ap_ok ac7 && ap_py models '$(ap_f ac7 automations.yaml)' claude-opus-5-5"
ap_render ac7-same example "roles: {review: {agent: claude}}"
check "#38 AC7 — a role's agent equal to the default: the foreman says claude for every bot (equals the reference)" \
  "ap_ok ac7-same && cmp -s '$(ap_f ref bots/foreman/SOUL.md)' '$(ap_f ac7-same bots/foreman/SOUL.md)' && grep -qF \"\$AP_EVERY\" '$(ap_f ac7-same bots/foreman/SOUL.md)'"
ap_render ac7-wm example "roles: {review: {model: claude-opus-5-5, workers: {model: gpt-5.5}}}"
check "#38 AC7 — a role's bot model equal to the default (workers on another): no automation gets a model key" \
  "ap_ok ac7-wm && cmp -s '$(ap_f ref automations.yaml)' '$(ap_f ac7-wm automations.yaml)'"

# --- AC8: validation --------------------------------------------------------------------------
AP_NAME="must be a name of letters, digits and . _ : / @ + - that starts with a letter or digit, got"
AP_UNK="(roles: $AP_ROLES_TXT)"
AP_AC8=(
  "3|roles must be a mapping of role names, got 3"
  "\"dev\"|roles must be a mapping of role names, got 'dev'"
  "[dev]|roles must be a mapping of role names, got ['dev']"
  "{reviewer: {model: m}}|roles has an unknown role 'reviewer' $AP_UNK"
  "{yes: {model: m}}|roles has an unknown role True $AP_UNK"
  "{1: {model: m}}|roles has an unknown role 1 $AP_UNK"
  "{foreman: {model: m}}|roles.foreman cannot be set: the foreman is created by hand in Orca and starts no workers"
  "{dev: null}|roles.dev must be a mapping with agent, model or workers, got None"
  "{dev: m}|roles.dev must be a mapping with agent, model or workers, got 'm'"
  "{dev: [m]}|roles.dev must be a mapping with agent, model or workers, got ['m']"
  "{dev: {modle: m}}|roles.dev has an unknown key 'modle' (only agent, model and workers)"
  "{dev: {modle: m, agnet: a}}|roles.dev has an unknown key 'agnet' (only agent, model and workers)"
  "{dev: {on: m}}|roles.dev has an unknown key True (only agent, model and workers)"
  "{dev: {1: m}}|roles.dev has an unknown key 1 (only agent, model and workers)"
  "{dev: {workers: null}}|roles.dev.workers must be a mapping with agent or model, got None"
  "{dev: {workers: m}}|roles.dev.workers must be a mapping with agent or model, got 'm'"
  "{dev: {workers: {model: m, agnet: a}}}|roles.dev.workers has an unknown key 'agnet' (only agent and model)"
  "{dev: {workers: {true: m}}}|roles.dev.workers has an unknown key True (only agent and model)"
  "{dev: {workers: {1: m}}}|roles.dev.workers has an unknown key 1 (only agent and model)"
  "{dev: {model: \"\"}}|roles.dev.model $AP_NAME ''"
  "{dev: {model: \"  \"}}|roles.dev.model $AP_NAME '  '"
  "{dev: {model: null}}|roles.dev.model $AP_NAME None"
  "{dev: {model: 5}}|roles.dev.model $AP_NAME 5"
  "{dev: {model: true}}|roles.dev.model $AP_NAME True"
  "{dev: {model: [m]}}|roles.dev.model $AP_NAME ['m']"
  "{dev: {model: \"a b\"}}|roles.dev.model $AP_NAME 'a b'"
  "{dev: {model: \"m'x\"}}|roles.dev.model $AP_NAME \"m'x\""
  "{dev: {model: \"m\`x\"}}|roles.dev.model $AP_NAME 'm\`x'"
  "{dev: {model: \"m;x\"}}|roles.dev.model $AP_NAME 'm;x'"
  "{dev: {model: \"m|x\"}}|roles.dev.model $AP_NAME 'm|x'"
  "{dev: {model: \"m&x\"}}|roles.dev.model $AP_NAME 'm&x'"
  "{dev: {agent: \"\"}}|roles.dev.agent $AP_NAME ''"
  "{dev: {workers: {agent: \"\"}}}|roles.dev.workers.agent $AP_NAME ''"
  # The order: roles sorted (key=str), each fully, the first error wins.
  "{tests: {modle: m}, dev: {agent: \"\"}}|roles.dev.agent $AP_NAME ''"
  "{review: {modle: m}, dev: {workers: {agent: \"\"}}}|roles.dev.workers.agent $AP_NAME ''"
)
k=0
for row in "${AP_AC8[@]}"; do
  k=$((k + 1))
  # The value is before the first "|" that is followed by "roles": values may hold "|" themselves.
  val="${row%%|roles*}"; msg="${row:${#val}+1}"
  ap_render "ac8-$k" example "roles: $val"
  printf '%s' "$msg" > "$AP/run/ac8-$k/want"
  check "#38 AC8 — roles: $val → render fails with '$msg' and writes nothing" \
    "ap_fails ac8-$k \"\$(cat '$AP/run/ac8-$k/want')\""
done
ap_render ac8-pm example "roles: {dev: {model: provider/model}}"
check "#38 AC8 — roles: {dev: {model: provider/model}} renders; dev's worker flags read --agent claude --model provider/model" \
  "ap_ok ac8-pm && ap_py sub '$(ap_f ref bots/dev/SOUL.md)' '$(ap_f ac8-pm bots/dev/SOUL.md)' '--agent claude --model claude-opus-5-5' '--agent claude --model provider/model' 2"
ap_render ac8-valid example "roles: {review: {agent: codex, model: gpt-5.5}, dev: {model: claude-opus-5-5, workers: {agent: a.b_c:d/e@f+g-h, model: gpt-5.5}}}"
check "#38 AC8 — claude-opus-5-5, gpt-5.5 and a name with every allowed sign are valid" "ap_ok ac8-valid"
# A role added to squad/bots/ is accepted with no other change (the roles are read from the folders).
mkdir -p "$AP/kit2"; cp -R "$KIT/squad" "$KIT/templates" "$AP/kit2/"
mkdir -p "$AP/kit2/squad/bots/qa"; printf '# QA\n\nQA bot of {{product}}: it checks things.\n' > "$AP/kit2/squad/bots/qa/SOUL.md"
ap_render ac8-qa example "roles: {qa: {agent: codex}}" "$AP/kit2"
check "#38 AC8 — a role folder added to squad/bots/ is accepted in roles with no other change" \
  "ap_ok ac8-qa && grep -qF ', where \`<agent>\` is \`codex\` for \`qa\`, and \`claude\` for every other bot.' '$(ap_f ac8-qa bots/foreman/SOUL.md)'"
ap_render ac8-qa2 example "roles: {reviewer: {model: m}}" "$AP/kit2"
check "#38 AC8 — the unknown-role message lists the roles read from the folders (qa included)" \
  "ap_fails ac8-qa2 \"roles has an unknown role 'reviewer' (roles: dev, discovery, gatekeeper, po, qa, release, review, spec, spec-review, tests)\""

# --- AC9: same check everywhere ---------------------------------------------------------------
AP_BADMSG="roles has an unknown role 'reviewer' $AP_UNK"
ap_render ac9 example "roles: {reviewer: {model: m}}"
ap_mode() { # ap_mode <name> <args...>: render.py from $AP/r/ac9 with the given mode, HOME empty.
  local n="$1" rc=0; shift
  rm -rf "$AP/r/ac9/home"; mkdir -p "$AP/run/ac9-$n" "$AP/r/ac9/home"
  (cd "$AP/r/ac9" && HOME="$AP/r/ac9/home" python3 "$KIT/squad/render.py" --project ld "$@") \
    > "$AP/run/ac9-$n/stdout" 2> "$AP/run/ac9-$n/stderr" || rc=$?
  echo "$rc" > "$AP/run/ac9-$n/rc"
}
ap_mode_fails() { [ "$(cat "$AP/run/ac9-$1/rc")" != 0 ] && grep -qxF "render: ld/.factory/project.yaml: $AP_BADMSG" "$AP/run/ac9-$1/stderr"; }
ap_mode home --print-home
ap_mode claim --claim "$AP/r/ac9/claimed"
ap_mode agents --print-agents
check "#38 AC9 — invalid roles: render.py --print-home fails with the same message" "ap_mode_fails home"
check "#38 AC9 — invalid roles: render.py --claim <dir> fails with the same message" "ap_mode_fails claim"
check "#38 AC9 — invalid roles: render.py --print-agents fails with the same message" "ap_mode_fails agents"
# update.sh check, with KIT_FROM a kit holding this change (this one) and an older installed kit.
U9="$AP/upd"; mkdir -p "$U9/home/.squad" "$U9/old/squad"
mkdir -p "$U9/new"; cp -R "$KIT/squad" "$KIT/templates" "$U9/new/"
cp "$KIT/squad/update.sh" "$U9/old/squad/update.sh"
echo "$AP/r/ac9/ld" > "$U9/home/.squad/clone"
rc9=0; HOME="$U9/home" SQUAD_HOME="$U9/home/.squad" KIT_FROM="$U9/new" PATH="$AP/bin:$PATH" \
  bash "$U9/old/squad/update.sh" check > "$U9/out" 2>&1 || rc9=$?
check "#38 AC9 — invalid roles: update.sh check prints BLOCKED for that squad and exits 3" \
  "[ $rc9 = 3 ] && grep -q '^BLOCKED: the new kit cannot render the squad in $U9/home/.squad' '$U9/out' && grep -qF \"\$AP_BADMSG\" '$U9/out'"

# --- AC10: render.py --print-agents -----------------------------------------------------------
mkdir -p "$AP/r/ac10/ld" "$AP/r/ac10/home" "$AP/run/ac10"
cp -R "$KIT/examples/la-douloureuse/.factory" "$AP/r/ac10/ld/"
printf 'bot_prefix: ld\nroles: {review: {agent: codex}, dev: {workers: {agent: a3}}}\n' >> "$AP/r/ac10/ld/.factory/project.yaml"
(cd "$AP/r/ac10" && find . | LC_ALL=C sort) > "$AP/run/ac10/before"
rc10=0; (cd "$AP/r/ac10" && HOME="$AP/r/ac10/home" python3 "$KIT/squad/render.py" --project ld --print-agents) \
  > "$AP/run/ac10/stdout" 2> "$AP/run/ac10/stderr" || rc10=$?
{
  for b in $AP_BOTS; do a=claude; [ $b = review ] && a=codex; printf 'bot\tld-%s\t%s\n' "$b" "$a"; done
  for b in $AP_BOTS; do
    [ $b = foreman ] && continue
    a=claude; [ $b = review ] && a=codex; [ $b = dev ] && a=a3
    printf 'worker\tld-%s\t%s\n' "$b" "$a"
  done
} > "$AP/run/ac10/want"
check "#38 AC10 — --print-agents exits 0 and prints exactly 19 lines" \
  "[ $rc10 = 0 ] && [ \$(wc -l < '$AP/run/ac10/stdout') -eq 19 ]"
for l in "bot	ld-review	codex" "bot	ld-foreman	claude" "worker	ld-review	codex" "worker	ld-dev	a3" "worker	ld-spec	claude"; do
  check "#38 AC10 — --print-agents prints '${l//	/<TAB>}'" "grep -qxF '$l' '$AP/run/ac10/stdout'"
done
check "#38 AC10 — --print-agents: the ten bot lines in render order, then the nine worker lines" \
  "cmp -s '$AP/run/ac10/want' '$AP/run/ac10/stdout'"
check "#38 AC10 — --print-agents writes nothing (working directory and HOME untouched)" \
  "[ \"\$(cd '$AP/r/ac10' && find . | LC_ALL=C sort)\" = \"\$(cat '$AP/run/ac10/before')\" ]"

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

# --- AC20: "update" warns through "sync" ------------------------------------------------------
check "#38 AC20 — the rendered foreman's sync runs agents.sh drift and copies its lines into the report" \
  "ap_ok ac1-example-1 && grep -qF 'Then run \`SQUAD_HOME=squad /home/orca/agentic-squad/squad/agents.sh drift\` and copy every line it prints into your report' '$(ap_f ac1-example-1 bots/foreman/SOUL.md)'"
check "#38 AC20 — the rendered foreman's update step 3 names agents.sh drift" \
  "ap_ok ac1-example-1 && grep -qF 'then **sync** (steps 1, 4 and 5 above, then \`agents.sh drift\`)' '$(ap_f ac1-example-1 bots/foreman/SOUL.md)'"
check "#38 AC20 — docs/bots/foreman.md, Sync: warns about a bot whose agent changed and never re-creates it" \
  "awk '/^\*\*Sync\.\*\*/{on=1} on&&/^\$/{exit} on' '$KIT/docs/bots/foreman.md' | tr '\n' ' ' | grep -iE 'agent' | grep -qiE 're-?creat'"

# --- AC21: docs/configuration.md --------------------------------------------------------------
AP_CONF="$KIT/docs/configuration.md"
check "#38 AC21 — the agent, model row says they are the default for every role and its workers, overrides under roles" \
  "grep -E '^\| \`agent\`, \`model\` \|' '$AP_CONF' | grep -i 'default' | grep -qF '\`roles\`'"
check "#38 AC21 — a roles row: optional, the roles but the foreman, agent/model, workers.agent/workers.model" \
  "grep -E '^\| \`roles\` \|' '$AP_CONF' | grep -i 'optional' | grep -i 'foreman' | grep -F 'workers.agent' | grep -qF 'workers.model'"
check "#38 AC21 — the roles row: a changed agent is only warned about at the next sync; the install checks every agent" \
  "grep -E '^\| \`roles\` \|' '$AP_CONF' | grep -i 'sync' | grep -i 'warn' | grep -qi 'install'"
check "#38 AC21 — the roles row: a role whose agent changes needs a model that agent runs (not checked by render)" \
  "grep -E '^\| \`roles\` \|' '$AP_CONF' | grep -qiE 'model (that|the) agent (runs|can run|supports)'"
ap_py section "$AP_CONF" "## Agent and model per role" > "$AP/conf-sec.md" 2>/dev/null || : > "$AP/conf-sec.md"
mkdir -p "$AP/conf-blocks"
ap_py yamlblocks "$AP/conf-sec.md" "$AP/conf-blocks" > "$AP/conf-nblocks" 2>/dev/null || echo 0 > "$AP/conf-nblocks"
check "#38 AC21 — a section '## Agent and model per role' holds exactly two fenced yaml blocks" \
  "[ -s '$AP/conf-sec.md' ] && [ \"\$(cat '$AP/conf-nblocks')\" = 2 ]"
check "#38 AC21 — the section says neither example is the default" \
  "[ -s '$AP/conf-sec.md' ] && grep -qi 'default' '$AP/conf-blocks/prose.txt'"
AP_SEEN_ROLES=""
for k in 1 2; do
  if [ -s "$AP/conf-blocks/$k.yaml" ] && role=$(ap_py roleof "$AP/conf-blocks/$k.yaml" 2>/dev/null); then :; else role="?"; fi
  AP_SEEN_ROLES="$AP_SEEN_ROLES $role"
  ap_render "ac21-$k" example "$(cat "$AP/conf-blocks/$k.yaml" 2>/dev/null)"
  check "#38 AC21 — yaml block $k: a complete roles mapping; appended to the example it renders and $role's automations carry its model (not claude-opus-5-5)" \
    "m=\$(ap_py rolesblock '$AP/conf-blocks/$k.yaml' '$role') && ap_ok ac21-$k && ap_py models '$(ap_f ac21-$k automations.yaml)' claude-opus-5-5 '$role='\"\$m\""
done
check "#38 AC21 — one block sets a model for review, the other for gatekeeper" \
  "[ \"\$(echo $AP_SEEN_ROLES | tr ' ' '\n' | LC_ALL=C sort | tr '\n' ' ')\" = 'gatekeeper review ' ]"

# --- AC22: the template -----------------------------------------------------------------------
AP_TPL="$KIT/templates/.factory/project.yaml"
ap_py section "$AP_TPL" "# --- The agents" > "$AP/tpl-agents.txt" 2>/dev/null || : > "$AP/tpl-agents.txt"
check "#38 AC22 — template, The agents: agent and model are the default for every role" \
  "grep -E '^(agent|model):' '$AP/tpl-agents.txt' | grep -qi 'default'"
check "#38 AC22 — template, The agents: a roles block, the workers key documented in a comment, and how to go back to one model" \
  "grep -qE '^roles:' '$AP/tpl-agents.txt' && grep -qE '^#.*workers:' '$AP/tpl-agents.txt' && grep -qE '^#[[:space:]]+(agent|model):' '$AP/tpl-agents.txt' && grep -qi 'the whole .roles:. block' '$AP/tpl-agents.txt'"
check "#38 AC22 — template: roles sets claude-sonnet-5-5 for spec-review and review, claude-haiku-5-5 for gatekeeper, po, discovery and release, nothing for spec, tests and dev (they keep model)" \
  "python3 -c 'import sys,yaml; d=yaml.safe_load(open(sys.argv[1])); assert d[\"model\"]==\"claude-opus-5-6\"; assert d[\"roles\"]=={\"spec-review\":{\"model\":\"claude-sonnet-5-5\"},\"review\":{\"model\":\"claude-sonnet-5-5\"},\"gatekeeper\":{\"model\":\"claude-haiku-5-5\"},\"po\":{\"model\":\"claude-haiku-5-5\"},\"discovery\":{\"model\":\"claude-haiku-5-5\"},\"release\":{\"model\":\"claude-haiku-5-5\"}}, d[\"roles\"]' '$AP_TPL'"
ap_render ac22-roles template "$(sed -n '/^roles:/,/^paths:/{/^paths:/d;/^#/d;p;}' "$AP_TPL")"
check "#38 AC22 — the template with its roles block renders, and each automation carries its role's model" \
  "ap_ok ac22-roles && ap_py models '$(ap_f ac22-roles automations.yaml)' claude-opus-5-6 spec-review=claude-sonnet-5-5 review=claude-sonnet-5-5 gatekeeper=claude-haiku-5-5 po=claude-haiku-5-5 discovery=claude-haiku-5-5 release=claude-haiku-5-5"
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
