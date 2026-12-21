# Acceptance tests for #24 (several squads on one server stay apart), sourced by tests/test.sh.
# Uses KIT, TMP, check, ok and ko from tests/test.sh. Spec: specs/24-squads-apart.md.
# Every scenario runs with HOME set to its own temporary folder, a local bare repo for each test
# clone, and stubs first in PATH for orca-ide, orca and gh (they log their calls). No network,
# no Orca server, never the real ~/.squad.

echo "Several squads on one server (#24)"
SA="$TMP/sa"; mkdir -p "$SA/bin" "$SA/clones" "$SA/run"
SA_BASES=("Triage feedback" "Qualify new topics" "Write or fix specs" "Review specs" "Checkpoints"
  "Relay human decisions" "Write acceptance tests" "Implement" "Code review" "Ship"
  "Stale locks")  # #35 AC4: an eleventh automation, the gatekeeper's "Stale locks", last
SA_ROLES="dev discovery foreman gatekeeper po release review spec spec-review tests"
SA_GIT() { git -c user.email=t@t -c user.name=t -c init.defaultBranch=main -c advice.detachedHead=false "$@"; }

# --- Stubs ------------------------------------------------------------------------------------
# orca-ide: logs every call (tab-separated) to $SA_LOG; answers `bot list` and `automations list`
# from $SA_ORCA/bots.json and $SA_ORCA/autos.json; `automations edit|remove` change autos.json and
# record, in $SA_ORCA/order.log, how many SOUL.md were installed in ORCA_BOTS_DIR at that moment.
# SA_ORCA_MODE=fail exits 1; SA_ORCA_MODE=badjson prints JSON that cannot be read.
cat > "$SA/bin/orca-ide" <<'STUB'
#!/usr/bin/env bash
{ printf 'orca-ide'; for a in "$@"; do printf '\t%s' "$a"; done; printf '\n'; } >> "${SA_LOG:-/dev/null}"
case "${SA_ORCA_MODE:-}" in
  fail) echo "orca-ide: cannot reach the Orca server" >&2; exit 1 ;;
  badjson) echo '{"ok": true, "result": {"bots": [ not json'; exit 0 ;;
esac
d="${SA_ORCA:-/nonexistent}"
case "${1:-} ${2:-}" in
  "bot list") cat "$d/bots.json" ;;
  "automations list") cat "$d/autos.json" ;;
  "automations edit"|"automations remove")
    n=$(find "${ORCA_BOTS_DIR:-/nonexistent}" -name SOUL.md 2>/dev/null | wc -l)
    echo "$2 ${3:-} souls=$n" >> "$d/order.log"
    python3 - "$d/autos.json" "$@" <<'PY'
import json, sys
f, args = sys.argv[1], sys.argv[2:]
doc = json.load(open(f))
autos = doc["result"]["automations"]
if args[1] == "remove":
    autos[:] = [a for a in autos if a["id"] != args[2]]
else:
    name = args[args.index("--name") + 1]
    for a in autos:
        if a["id"] == args[2]:
            a["name"] = name
json.dump(doc, open(f, "w"))
PY
    echo '{"ok": true, "result": {}}' ;;
  *) echo '{"ok": true, "result": {}}' ;;
esac
STUB
cat > "$SA/bin/orca" <<'STUB'
#!/usr/bin/env bash
{ printf 'orca'; for a in "$@"; do printf '\t%s' "$a"; done; printf '\n'; } >> "${SA_LOG:-/dev/null}"
exit 0
STUB
cat > "$SA/bin/gh" <<'STUB'
#!/usr/bin/env bash
{ printf 'gh'; for a in "$@"; do printf '\t%s' "$a"; done; printf '\n'; } >> "${SA_LOG:-/dev/null}"
exit 0
STUB
chmod +x "$SA/bin/orca-ide" "$SA/bin/orca" "$SA/bin/gh"

# --- Fixtures ---------------------------------------------------------------------------------
# sa_clone <name> <repo|-> <bot_prefix line|-> [raw project.yaml content|-] [rm]
# A test clone in $SA/clones/<name>/clone: the example's .factory/ with that repo and bot_prefix
# line, committed in a local bare repo and cloned from it (git pull --ff-only works offline).
sa_clone() {
  local d="$SA/clones/$1"
  rm -rf "$d"; mkdir -p "$d/seed"
  cp -R "$KIT/examples/la-douloureuse/.factory" "$d/seed/"
  if [ "$2" != - ]; then sed -i "s|^repo: .*|repo: $2|" "$d/seed/.factory/project.yaml"; fi
  if [ "$3" != - ]; then printf '%s\n' "$3" >> "$d/seed/.factory/project.yaml"; fi
  if [ "${4:--}" != - ]; then printf '%s\n' "$4" > "$d/seed/.factory/project.yaml"; fi
  if [ "${5:-}" = rm ]; then rm -f "$d/seed/.factory/project.yaml"; fi
  SA_GIT -C "$d/seed" init -q
  SA_GIT -C "$d/seed" add -A
  SA_GIT -C "$d/seed" commit -qm "profile" --allow-empty
  SA_GIT clone -q --bare "$d/seed" "$d/bare.git"
  SA_GIT clone -q "$d/bare.git" "$d/clone"
}
sa_c() { echo "$SA/clones/$1/clone"; }
# sa_push <name> <sed expression>: change the profile upstream (the next git pull brings it).
sa_push() {
  local d="$SA/clones/$1"
  sed -i "$2" "$d/seed/.factory/project.yaml"
  SA_GIT -C "$d/seed" commit -qam "change profile"
  SA_GIT -C "$d/seed" push -q "$d/bare.git" HEAD:main 2>/dev/null || SA_GIT -C "$d/seed" push -q "$d/bare.git" HEAD:master
}

sa_clone plain o/plain -                                  # an unprefixed squad
sa_clone alpha o/alpha "bot_prefix: alpha"
sa_clone beta  o/beta  "bot_prefix: beta"
sa_clone gamma o/gamma "bot_prefix: gamma"
sa_clone ld    o/ld    "bot_prefix: ld"                   # test clone C of criteria 14-19
sa_clone otherld o/other "bot_prefix: ld"                 # same prefix, another repo
sa_clone zeta  o/alpha "bot_prefix: zeta"                 # same repo as alpha, another prefix
sa_clone otheralpha o/other "bot_prefix: alpha"           # same prefix as alpha, another repo

# A fresh empty HOME. Its siblings <home>.bots (ORCA_BOTS_DIR), <home>.log (stub calls) and
# <home>.orca (Orca fixture) live outside it, so they never count as folders of $HOME.
sa_home() { local h; h="$(mktemp -d "$SA/home.XXXXXX")"; mkdir -p "$h.bots" "$h.orca"; : > "$h.log"; echo "$h"; }

# sa_sh <run name> <home> <script> [args...]: run a kit script (render.sh, apply.sh, or an absolute
# path) with HOME=<home>, the stubs first in PATH and SQUAD_HOME unset, or set to $SA_SQ when
# SA_SQ is set (even empty). SA_KIT_FROM sets KIT_FROM; SA_ORCA_MODE reaches the orca-ide stub.
# Output in $SA/run/<name>.out / .err / .rc.
sa_sh() {
  local n="$1" h="$2" s="$3"; shift 3
  case "$s" in /*) ;; *) s="$KIT/squad/$s" ;; esac
  local -a e=(-u SQUAD_HOME -u KIT_FROM)
  if [ -n "${SA_SQ+x}" ]; then e+=(SQUAD_HOME="$SA_SQ"); fi
  if [ -n "${SA_KIT_FROM:-}" ]; then e+=(KIT_FROM="$SA_KIT_FROM"); fi
  if env "${e[@]}" HOME="$h" PATH="$SA/bin:$PATH" ORCA_BOTS_DIR="$h.bots" SA_LOG="$h.log" \
      SA_ORCA="$h.orca" SA_ORCA_MODE="${SA_ORCA_MODE:-}" GIT_TERMINAL_PROMPT=0 \
      bash "$s" "$@" > "$SA/run/$n.out" 2> "$SA/run/$n.err"; then
    echo 0 > "$SA/run/$n.rc"
  else
    echo $? > "$SA/run/$n.rc"
  fi
}
sa_rc() { cat "$SA/run/$1.rc"; }
sa_out() { echo "$SA/run/$1.out"; }
sa_err() { echo "$SA/run/$1.err"; }
sa_both() { cat "$SA/run/$1.out" "$SA/run/$1.err"; }
sa_last() { tail -n 1 "$SA/run/$1.out"; }

# sa_snap <path>: the list of files under it with their type and bytes (sha256), links with
# their target; "LINK <target>" when the path itself is a link, "ABSENT" when missing.
sa_snap() {
  python3 - "$1" <<'PY'
import hashlib, os, sys
root = sys.argv[1]
if os.path.islink(root):
    print("LINK", os.readlink(root)); sys.exit()
if not os.path.exists(root):
    print("ABSENT"); sys.exit()
print("DIR" if os.path.isdir(root) else "FILE")
for dp, dns, fns in os.walk(root):
    dns.sort()
    for n in sorted(dns + fns):
        p = os.path.join(dp, n); r = os.path.relpath(p, root)
        if os.path.islink(p): print("L", r, os.readlink(p))
        elif os.path.isdir(p): print("D", r)
        else: print("F", r, hashlib.sha256(open(p, "rb").read()).hexdigest())
PY
}
sa_files() { sa_snap "$1" | awk '{print $1, $2}'; }
same_snap() { [ "$(sa_snap "$1")" = "$(cat "$2")" ]; }
realdir() { [ -d "$1" ] && [ ! -L "$1" ]; }

# sa_names <automations.yaml>: its name values, one per line. sa_bots: its bot values.
sa_names() { python3 -c 'import sys,yaml; [print(a["name"]) for a in yaml.safe_load(open(sys.argv[1]))["automations"]]' "$1"; }
sa_autobots() { python3 -c 'import sys,yaml; [print(a["bot"]) for a in yaml.safe_load(open(sys.argv[1]))["automations"]]' "$1"; }
sa_expect_names() { local b; for b in "${SA_BASES[@]}"; do echo "${1:+$1: }$b"; done; }
# sa_set_names <automations.yaml> <prefix|"">: names written "<prefix>: <base>" (or the base).
sa_set_names() {
  python3 - "$1" "$2" <<'PY'
import re, sys, yaml
f, p = sys.argv[1], sys.argv[2]
text = open(f).read()
head = "".join(l for l in text.splitlines(True) if l.startswith("#"))
d = yaml.safe_load(text)
for a in d["automations"]:
    base = re.sub(r"^[a-z0-9-]+: ", "", a["name"])
    a["name"] = f"{p}: {base}" if p else base
open(f, "w").write(head + yaml.safe_dump(d, sort_keys=False, allow_unicode=True, width=200))
PY
}
# sa_put <clone name> <home dir> [prefix to name the automations]: render a squad into a home
# with render.py, as the kit before this change left it (base automation names by default).
sa_put() {
  python3 "$KIT/squad/render.py" --project "$(sa_c "$1")" --out "$2" --kit "$KIT" > /dev/null
  echo "$(sa_c "$1")" > "$2/clone"
  sa_set_names "$2/automations.yaml" "${3:-}"
}
# The state of criterion 14: $HOME/.squad a real folder of squad ld (clone C), with base
# automation names and a file the owner added.
sa_state14() { sa_put ld "$1/.squad"; echo "owner note" > "$1/.squad/notes.txt"; }
# The state after criterion 14, built by hand: $HOME/.squad-ld rendered with "ld: " names, and
# $HOME/.squad a link to it.
sa_migrated() { sa_put ld "$1/.squad-ld" ld; ln -s "$1/.squad-ld" "$1/.squad"; }

# Orca fixture. sa_orca_bots <home> <bot>...: bots.json, bot ids "id-<name>", and a folder in
# ORCA_BOTS_DIR for each. sa_orca_autos <home> <id|name|bot|createdAt>...: autos.json.
sa_orca_bots() {
  local h="$1"; shift
  local b; for b in "$@"; do mkdir -p "$h.bots/$b"; done
  python3 - "$h.orca/bots.json" "$@" <<'PY'
import json, sys
bots = [{"id": "id-" + n, "name": n, "agent": "claude"} for n in sys.argv[2:]]
json.dump({"ok": True, "result": {"bots": bots}}, open(sys.argv[1], "w"))
PY
}
sa_orca_autos() {
  local h="$1"; shift
  python3 - "$h.orca/autos.json" "$@" <<'PY'
import json, sys
autos = []
for spec in sys.argv[2:]:
    i, name, bot, created = spec.split("|")
    autos.append({"id": i, "name": name, "createdAt": created, "enabled": True,
                  "trigger": "*/3 * * * *", "bot": {"botId": "id-" + bot, "name": bot}})
json.dump({"ok": True, "result": {"automations": autos}}, open(sys.argv[1], "w"))
PY
}
sa_prefixed() { local r; for r in $SA_ROLES; do printf '%s ' "$1-$r"; done; }
# Calls the stub logged, one per line with tab-separated arguments.
sa_log_has() { grep -qxF -- "$2" "$1.log"; }
sa_count() { grep -c -- "$2" "$1.log" || true; }
T=$'\t'

# --- Criterion 1 ------------------------------------------------------------------------------
P1="$SA/p1"; mkdir -p "$P1"; cp -R "$KIT/examples/la-douloureuse/.factory" "$P1/"
printf 'bot_prefix: ld\n' >> "$P1/.factory/project.yaml"
python3 "$KIT/squad/render.py" --project "$P1" --out "$SA/o1" --kit "$KIT" > /dev/null 2>&1 || true
check "AC1 — prefixed automation names are 'ld: <base name>', in the kit's order" "[ \"\$(sa_names '$SA/o1/automations.yaml')\" = \"\$(sa_expect_names ld)\" ]"
check "AC1 — every automation's bot is ld-<role> as today" "[ \"\$(sa_autobots '$SA/o1/automations.yaml' | grep -vc '^ld-')\" = 0 ] && [ \"\$(sa_autobots '$SA/o1/automations.yaml' | wc -l)\" = 11 ]"
check "AC1 — no two automations share a name" "[ \"\$(sa_names '$SA/o1/automations.yaml' | sort | uniq -d | wc -l)\" = 0 ] && [ \"\$(sa_names '$SA/o1/automations.yaml' | wc -l)\" = 11 ]"

# --- Criterion 2 ------------------------------------------------------------------------------
P2="$SA/p2"; mkdir -p "$P2"; cp -R "$KIT/examples/la-douloureuse/.factory" "$P2/"
python3 "$KIT/squad/render.py" --project "$P2" --out "$SA/o2" --kit "$KIT" > /dev/null 2>&1 || true
check "AC2 — unprefixed automation names are the base names, unchanged" "[ \"\$(sa_names '$SA/o2/automations.yaml')\" = \"\$(sa_expect_names)\" ]"
check "AC2 — unprefixed bot folders are the 10 role names" "[ \"\$(ls '$SA/o2/bots' | tr '\n' ' ')\" = '$SA_ROLES ' ]"
H2="$(sa_home)"; sa_sh ac2 "$H2" render.sh "$(sa_c plain)"
check "AC2 — render.sh <unprefixed clone> writes \$HOME/.squad with every rendered file" "[ \$(sa_rc ac2) = 0 ] && for f in clone bots automations.yaml policy.yaml FLOW.md labels.yaml project.yaml comments.py; do [ -e '$H2/.squad/'\$f ] || exit 1; done && [ \"\$(cat '$H2/.squad/clone')\" = '$(sa_c plain)' ]"
check "AC2 — render.sh <unprefixed clone> creates no other folder in \$HOME" "[ \$(sa_rc ac2) = 0 ] && [ \"\$(ls -A '$H2')\" = .squad ] && realdir '$H2/.squad'"

# --- Criterion 3 ------------------------------------------------------------------------------
H3="$(sa_home)"
sa_sh ac3a "$H3" render.sh "$(sa_c alpha)"; sa_snap "$H3/.squad-alpha" > "$SA/run/ac3.alpha1"
sa_sh ac3b "$H3" render.sh "$(sa_c beta)"
sa_holds() { # home clone-name prefix: the home holds that squad (clone, only <p>-* bots, its project.yaml)
  realdir "$1" && [ "$(cat "$1/clone")" = "$(sa_c "$2")" ] \
    && [ "$(ls "$1/bots" | grep -vc "^$3-")" = 0 ] && [ "$(ls "$1/bots" | wc -l)" = 10 ] \
    && cmp -s "$1/project.yaml" "$(sa_c "$2")/.factory/project.yaml"
}
sa_holds_plain() { # home clone-name: the home holds that unprefixed squad
  realdir "$1" && [ "$(cat "$1/clone")" = "$(sa_c "$2")" ] \
    && [ "$(ls "$1/bots" | tr '\n' ' ')" = "$SA_ROLES " ] && cmp -s "$1/project.yaml" "$(sa_c "$2")/.factory/project.yaml"
}
check "AC3 — two prefixed squads: \$HOME/.squad-alpha holds A" "[ \$(sa_rc ac3a) = 0 ] && [ \$(sa_rc ac3b) = 0 ] && sa_holds '$H3/.squad-alpha' alpha alpha"
check "AC3 — two prefixed squads: \$HOME/.squad-alpha unchanged by the second render" "[ \"\$(head -1 '$SA/run/ac3.alpha1')\" = DIR ] && same_snap '$H3/.squad-alpha' '$SA/run/ac3.alpha1'"
check "AC3 — two prefixed squads: \$HOME/.squad-beta holds B" "sa_holds '$H3/.squad-beta' beta beta"
check "AC3 — two prefixed squads: \$HOME/.squad does not exist" "[ \$(sa_rc ac3b) = 0 ] && [ ! -e '$H3/.squad' ] && [ ! -L '$H3/.squad' ]"
H3b="$(sa_home)"
sa_sh ac3c "$H3b" render.sh "$(sa_c plain)"; sa_snap "$H3b/.squad" > "$SA/run/ac3.plain1"
sa_sh ac3d "$H3b" render.sh "$(sa_c alpha)"
check "AC3 — unprefixed then prefixed: each in its own home, the first unchanged" "[ \$(sa_rc ac3c) = 0 ] && [ \$(sa_rc ac3d) = 0 ] && sa_holds_plain '$H3b/.squad' plain && same_snap '$H3b/.squad' '$SA/run/ac3.plain1' && sa_holds '$H3b/.squad-alpha' alpha alpha"
H3c="$(sa_home)"
sa_sh ac3e "$H3c" render.sh "$(sa_c alpha)"; sa_snap "$H3c/.squad-alpha" > "$SA/run/ac3.alpha2"
sa_sh ac3f "$H3c" render.sh "$(sa_c plain)"
check "AC3 — prefixed then unprefixed: each in its own home, the first unchanged" "[ \$(sa_rc ac3e) = 0 ] && [ \$(sa_rc ac3f) = 0 ] && sa_holds '$H3c/.squad-alpha' alpha alpha && same_snap '$H3c/.squad-alpha' '$SA/run/ac3.alpha2' && sa_holds_plain '$H3c/.squad' plain"

# --- Criterion 4 ------------------------------------------------------------------------------
sa_next() { # run, home: last stdout line is the Next line, after render.py's summary line
  [ "$(sa_rc "$1")" = 0 ] && [ "$(sa_last "$1")" = "Next: SQUAD_HOME=$2 $KIT/squad/apply.sh" ] \
    && tail -n 2 "$(sa_out "$1")" | head -n 1 | grep -q '^Rendered '
}
check "AC4 — prefixed render.sh ends with 'Next: SQUAD_HOME=<home> <kit>/squad/apply.sh'" "sa_next ac3a '$H3/.squad-alpha'"
check "AC4 — unprefixed render.sh ends with the Next line for \$HOME/.squad" "sa_next ac2 '$H2/.squad'"
H4="$(sa_home)"; SA_SQ="$H4/custom" sa_sh ac4 "$H4" render.sh "$(sa_c alpha)"
check "AC4 — with SQUAD_HOME set, the Next line names that home" "sa_next ac4 '$H4/custom'"

# --- Criterion 5 ------------------------------------------------------------------------------
# sa_guard <run> <out> <profile clone> [more words the line must contain...]
sa_guard_line() { # run out: stderr is exactly one line: render: <out> holds another squad (...: nothing written
  [ "$(wc -l < "$(sa_err "$1")")" = 1 ] && python3 - "$(sa_err "$1")" "$2" <<'PY'
import sys
line = open(sys.argv[1]).read().rstrip("\n")
sys.exit(0 if line.startswith(f"render: {sys.argv[2]} holds another squad (") and line.endswith(": nothing written") else 1)
PY
}
sa_render_py() { # run project out
  if python3 "$KIT/squad/render.py" --project "$2" --out "$3" --kit "$KIT" > "$SA/run/$1.out" 2> "$SA/run/$1.err"; then echo 0 > "$SA/run/$1.rc"; else echo $? > "$SA/run/$1.rc"; fi
}
sa_ac5() { # label, how to spoil the out's project.yaml (shell), words the line names
  local n="ac5$1" o="$SA/o5-$1"
  rm -rf "$o"; sa_put "$2" "$o"; eval "$3"; sa_snap "$o" > "$SA/run/$n.snap"
  sa_render_py "$n" "$(sa_c alpha)" "$o"
}
sa_ac5 repo otheralpha ":"                          # another repo (o/other), same prefix alpha
check "AC5 — another repo: exit 1, one line 'render: <out> holds another squad (...: nothing written'" "[ \$(sa_rc ac5repo) = 1 ] && sa_guard_line ac5repo '$SA/o5-repo'"
check "AC5 — another repo: the line names both repos and prefixes" "grep -q 'o/other' '$(sa_err ac5repo)' && grep -q 'o/alpha' '$(sa_err ac5repo)' && grep -q alpha '$(sa_err ac5repo)'"
check "AC5 — another repo: every file under --out unchanged" "[ \$(sa_rc ac5repo) = 1 ] && same_snap '$SA/o5-repo' '$SA/run/ac5repo.snap'"
sa_ac5 prefix zeta ":"                               # same repo o/alpha, another prefix zeta
check "AC5 — another bot_prefix: exit 1 with the message, naming both prefixes" "[ \$(sa_rc ac5prefix) = 1 ] && sa_guard_line ac5prefix '$SA/o5-prefix' && grep -q zeta '$(sa_err ac5prefix)' && grep -q alpha '$(sa_err ac5prefix)'"
check "AC5 — another bot_prefix: every file under --out unchanged" "[ \$(sa_rc ac5prefix) = 1 ] && same_snap '$SA/o5-prefix' '$SA/run/ac5prefix.snap'"
sa_ac5 noprefix plain "sed -i 's|^repo: .*|repo: o/alpha|' \"\$o/project.yaml\""   # same repo, no prefix
check "AC5 — an unprefixed home of the same repo is another squad: refused, unchanged" "[ \$(sa_rc ac5noprefix) = 1 ] && sa_guard_line ac5noprefix '$SA/o5-noprefix' && same_snap '$SA/o5-noprefix' '$SA/run/ac5noprefix.snap'"
sa_ac5 badyaml alpha "printf 'repo: [o/alpha\n' > \"\$o/project.yaml\""
check "AC5 — unparseable project.yaml (unknown identity): refused with '?', unchanged" "[ \$(sa_rc ac5badyaml) = 1 ] && sa_guard_line ac5badyaml '$SA/o5-badyaml' && grep -qF '?' '$(sa_err ac5badyaml)' && same_snap '$SA/o5-badyaml' '$SA/run/ac5badyaml.snap'"
sa_ac5 norepo alpha "printf 'product: X\nbot_prefix: alpha\n' > \"\$o/project.yaml\""
check "AC5 — project.yaml with no repo (unknown identity): refused with '?', unchanged" "[ \$(sa_rc ac5norepo) = 1 ] && sa_guard_line ac5norepo '$SA/o5-norepo' && grep -qF '?' '$(sa_err ac5norepo)' && same_snap '$SA/o5-norepo' '$SA/run/ac5norepo.snap'"
sa_ac5 match alpha "echo extra > \"\$o/notes.txt\""
check "AC5 — a home whose identity matches renders as today" "[ \$(sa_rc ac5match) = 0 ] && grep -q '^Rendered ' '$(sa_out ac5match)' && [ -f '$SA/o5-match/notes.txt' ]"
sa_ac5 empty plain "printf 'repo: o/plain\nbot_prefix: \"\"\n' >> \"\$o/project.yaml\"; sa_render_py ac5emptyp '$(sa_c plain)' \"\$o\"; :"
check "AC5 — bot_prefix \"\" and no bot_prefix are the same identity" "[ \$(sa_rc ac5emptyp) = 0 ]"
mkdir -p "$SA/o5-none"; echo keep > "$SA/o5-none/notes.txt"; sa_render_py ac5none "$(sa_c alpha)" "$SA/o5-none"
check "AC5 — an --out with no project.yaml renders as today" "[ \$(sa_rc ac5none) = 0 ] && [ -f '$SA/o5-none/bots/alpha-foreman/SOUL.md' ]"

# --- Criterion 6 ------------------------------------------------------------------------------
H6="$(sa_home)"; SA_SQ="$H6/.squad-alpha" sa_sh ac6pre "$H6" render.sh "$(sa_c alpha)"
sa_snap "$H6/.squad-alpha" > "$SA/run/ac6.snap"
SA_SQ="$H6/.squad-alpha" sa_sh ac6 "$H6" render.sh "$(sa_c beta)"
check "AC6 — render.sh into another squad's home exits 1 with the message of criterion 5" "[ \$(sa_rc ac6pre) = 0 ] && [ \$(sa_rc ac6) = 1 ] && grep -q '^render: $H6/.squad-alpha holds another squad (.*: nothing written\$' '$(sa_err ac6)'"
check "AC6 — render.sh into another squad's home changes no file, clone included" "[ \$(sa_rc ac6pre) = 0 ] && same_snap '$H6/.squad-alpha' '$SA/run/ac6.snap' && [ \"\$(cat '$H6/.squad-alpha/clone')\" = '$(sa_c alpha)' ]"

# --- Criterion 7 ------------------------------------------------------------------------------
H7="$(sa_home)"; SA_SQ="" sa_sh ac7empty "$H7" render.sh "$(sa_c alpha)"
check "AC7 — SQUAD_HOME empty counts as unset: home from the profile" "[ \$(sa_rc ac7empty) = 0 ] && sa_holds '$H7/.squad-alpha' alpha alpha && [ ! -e '$H7/.squad' ]"
sa_push alpha 's/^bot_prefix: alpha/bot_prefix: delta/'
sa_sh ac7pull "$H7" render.sh "$(sa_c alpha)"
check "AC7 — the home is picked after the git pull (prefix changed upstream)" "[ \$(sa_rc ac7pull) = 0 ] && [ -d '$H7/.squad-delta/bots/delta-foreman' ]"
sa_push alpha 's/^bot_prefix: delta/bot_prefix: alpha/'
H7b="$(sa_home)"; sa_put plain "$H7b/.squad"; sa_snap "$H7b/.squad" > /dev/null
sa_sh ac7noarg "$H7b" render.sh
check "AC7 — no argument: the clone is the one named in \$HOME/.squad/clone" "[ \$(sa_rc ac7noarg) = 0 ] && sa_holds_plain '$H7b/.squad' plain && [ \"\$(ls -A '$H7b')\" = .squad ]"
H7c="$(sa_home)"; SA_SQ="$H7c/custom" sa_sh ac7set "$H7c" render.sh "$(sa_c alpha)"
check "AC7 — SQUAD_HOME set: the home is SQUAD_HOME, no other folder" "[ \$(sa_rc ac7set) = 0 ] && sa_holds '$H7c/custom' alpha alpha && [ \"\$(ls -A '$H7c')\" = custom ]"
SA_SQ="$H7c/custom" sa_sh ac7set2 "$H7c" render.sh
check "AC7 — SQUAD_HOME set, no argument: the clone is \$SQUAD_HOME/clone" "[ \$(sa_rc ac7set2) = 0 ] && sa_holds '$H7c/custom' alpha alpha && [ \"\$(ls -A '$H7c')\" = custom ]"
H7d="$(sa_home)"; sa_state14 "$H7d"; SA_SQ="$H7d/.squad" sa_sh ac7nomig "$H7d" render.sh
check "AC7 — SQUAD_HOME set: no migration (\$HOME/.squad stays a real folder, no .squad-ld)" "[ \$(sa_rc ac7nomig) = 0 ] && realdir '$H7d/.squad' && [ ! -e '$H7d/.squad-ld' ] && [ -d '$H7d/.squad/bots/ld-foreman' ]"
H7e="$(sa_home)"; sa_put plain "$H7e/.squad"; sa_orca_bots "$H7e" $SA_ROLES; sa_orca_autos "$H7e"
sa_sh ac7apply "$H7e" apply.sh
check "AC7 — apply.sh with no SQUAD_HOME uses \$HOME/.squad" "[ \$(sa_rc ac7apply) = 0 ] && cmp -s '$H7e/.squad/bots/dev/SOUL.md' '$H7e.bots/dev/SOUL.md'"
for spec in "2024|bot_prefix: 2024|.squad-2024|2024-foreman" "false|bot_prefix: false|.squad|foreman" \
            "zero|bot_prefix: 0|.squad|foreman" "empty|bot_prefix: \"\"|.squad|foreman"; do
  IFS='|' read -r tag line home fm <<< "$spec"
  sa_clone "p7$tag" "o/p7$tag" "$line"
  h="$(sa_home)"; sa_sh "ac7$tag" "$h" render.sh "$(sa_c "p7$tag")"
  check "AC7 — '$line' gives the home \$HOME/$home and the foreman $fm" "[ \$(sa_rc ac7$tag) = 0 ] && [ \"\$(ls -A '$h')\" = '$home' ] && realdir '$h/$home' && [ -d '$h/$home/bots/$fm' ]"
done

# --- Criterion 8 ------------------------------------------------------------------------------
sa_foreman_cmds() { # SOUL out kit clone: the four commands, and no other use of the scripts
  python3 - "$@" <<'PY'
import sys
soul, out, kit, clone = sys.argv[1:]
t = open(soul).read()
render = f"SQUAD_HOME={out} {kit}/squad/render.sh {clone}"
apply_ = f"SQUAD_HOME={out} {kit}/squad/apply.sh"
check = f"SQUAD_HOME={out} {kit}/squad/update.sh check"
upd = f"SQUAD_HOME={out} {kit}/squad/update.sh apply"
ok = all(c in t for c in (render, apply_, check, upd))
ok = ok and t.count("/squad/render.sh") == t.count(render)
ok = ok and t.count("/squad/apply.sh") == t.count(apply_)
ok = ok and t.count("/squad/update.sh") == t.count(check) + t.count(upd)
sys.exit(0 if ok else 1)
PY
}
python3 "$KIT/squad/render.py" --project "$(sa_c gamma)" --out "$SA/o8p" --kit /srv/kit8 --clone /srv/clone8 > /dev/null 2>&1 || true
python3 "$KIT/squad/render.py" --project "$(sa_c plain)" --out "$SA/o8u" --kit /srv/kit8 --clone /srv/clone8u > /dev/null 2>&1 || true
check "AC8 — prefixed foreman: every script call is 'SQUAD_HOME=<out> <kit>/squad/...'" "sa_foreman_cmds '$SA/o8p/bots/gamma-foreman/SOUL.md' '$SA/o8p' /srv/kit8 /srv/clone8"
check "AC8 — unprefixed foreman: every script call is 'SQUAD_HOME=<out> <kit>/squad/...'" "sa_foreman_cmds '$SA/o8u/bots/foreman/SOUL.md' '$SA/o8u' /srv/kit8 /srv/clone8u"

# --- Criterion 9 ------------------------------------------------------------------------------
# sa_part <file> <kind> : "step" = the numbered item that contains "Create the automations",
# "sync" / "update" = the "## " section whose heading has ("sync") / ("update").
sa_part() {
  python3 - "$1" "$2" <<'PY'
import re, sys
lines = open(sys.argv[1]).read().splitlines()
kind = sys.argv[2]
out, on = [], False
for l in lines:
    if kind == "step":
        if re.match(r"\s*\d+\. ", l) or l.startswith("#"):
            on = "Create the automations" in l and not l.startswith("#")
    else:
        if l.startswith("## "):
            on = f'("{kind}")' in l
            continue
    if on: out.append(l)
print("\n".join(out))
PY
}
OWN9="Only automations whose bot is one of this squad's bots (the folders of \`$SA/o8p/bots/\`) are yours: never edit or remove any other automation, even one with the same name."
sa_part "$SA/o8p/bots/gamma-foreman/SOUL.md" step > "$SA/run/ac9.step" 2>/dev/null || true
sa_part "$SA/o8p/bots/gamma-foreman/SOUL.md" sync > "$SA/run/ac9.sync" 2>/dev/null || true
check "AC9 — 'Create the automations' step has the exact ownership sentence" "grep -qF -- \"\$OWN9\" '$SA/run/ac9.step'"
check "AC9 — the step edits an automation only when same name and same bot" "grep -q 'automations edit' '$SA/run/ac9.step' && tr -d '*' < '$SA/run/ac9.step' | grep -qi 'same name and the same bot'"
check "AC9 — the sync section reports orphan automations among this squad's bots only" "grep -qi orphan '$SA/run/ac9.sync' && grep -qiE \"this squad's (own )?bots\" '$SA/run/ac9.sync'"

# --- Criterion 10 -----------------------------------------------------------------------------
sa_clone bad-missing o/x "bot_prefix: x" - rm
sa_clone bad-yaml - - 'repo: [o/x
product: X'
sa_clone bad-norepo - - 'product: X
owner: A
language: English
agent: claude
model: m
commands: {test: t}'
sa_clone bad-shop o/x "bot_prefix: Shop"
sa_clone bad-slash o/x "bot_prefix: a/b"
sa_clone bad-dots o/x "bot_prefix: x/../../y"
sa_err10() { # run kind: stderr has render.py's error for that kind of profile
  local e; e="$(sa_err "$1")"
  case "$2" in
    missing) grep -qF "render: $(sa_c bad-missing)/.factory/project.yaml not found. Copy templates/.factory/project.yaml into the repo and fill it in." "$e" ;;
    yaml)    grep -qE '^yaml\.[a-z]+\.[A-Za-z]+Error' "$e" ;;
    norepo)  grep -qF "render: $(sa_c bad-norepo)/.factory/project.yaml: missing repo" "$e" ;;
    shop)    grep -qF "bot_prefix must be lowercase letters, digits and dashes, got 'Shop'" "$e" ;;
    slash)   grep -qF "bot_prefix must be lowercase letters, digits and dashes, got 'a/b'" "$e" ;;
    dots)    grep -qF "bot_prefix must be lowercase letters, digits and dashes, got 'x/../../y'" "$e" ;;
  esac
}
for kind in missing yaml norepo shop slash dots; do
  h="$(sa_home)"; sa_sh "ac10e$kind" "$h" render.sh "$(sa_c "bad-$kind")"
  check "AC10 — $kind profile, empty \$HOME: exit 1, render.py's error, nothing created in \$HOME" "[ \$(sa_rc ac10e$kind) = 1 ] && sa_err10 ac10e$kind $kind && [ -z \"\$(ls -A '$h')\" ]"
  h="$(sa_home)"; sa_state14 "$h"; echo "$(sa_c "bad-$kind")" > "$h/.squad/clone"; sa_snap "$h/.squad" > "$h.snap"
  sa_sh "ac10s$kind" "$h" render.sh "$(sa_c "bad-$kind")"
  check "AC10 — $kind profile, \$HOME/.squad of criterion 14, render.sh <clone>: exit 1, nothing moved or written" "[ \$(sa_rc ac10s$kind) = 1 ] && sa_err10 ac10s$kind $kind && [ \"\$(ls -A '$h')\" = .squad ] && realdir '$h/.squad' && same_snap '$h/.squad' '$h.snap'"
  sa_sh "ac10n$kind" "$h" render.sh
  check "AC10 — $kind profile, \$HOME/.squad of criterion 14, render.sh with no argument: exit 1, nothing moved or written" "[ \$(sa_rc ac10n$kind) = 1 ] && sa_err10 ac10n$kind $kind && [ \"\$(ls -A '$h')\" = .squad ] && realdir '$h/.squad' && same_snap '$h/.squad' '$h.snap'"
done

# --- Criteria 11, 12, 13: update.sh -----------------------------------------------------------
SA_KIT0="$SA/kit0"; mkdir -p "$SA_KIT0"
(cd "$KIT" && git ls-files -z -co --exclude-standard | xargs -0 tar -cf - ) | tar -xf - -C "$SA_KIT0"
# sa_kits <dir> <renders-beta: yes|no>: an installed kit <dir>/kit and a new one <dir>/new.
sa_kits() {
  rm -rf "$1"; mkdir -p "$1"; cp -R "$SA_KIT0" "$1/kit"; cp -R "$SA_KIT0" "$1/new"
  echo "# changed" >> "$1/new/squad/bots/dev/SOUL.md"
  if [ "$2" = no ]; then # the new kit accepts no bot_prefix but "alpha" or "gamma": it cannot render beta
    sed -i 's/^PREFIX = re\.compile(.*/PREFIX = re.compile(r"alpha|gamma")/' "$1/new/squad/render.py"
  fi
}
sa_upd() { # run home dir mode
  SA_KIT_FROM="$3/new" sa_sh "$1" "$2" "$3/kit/squad/update.sh" "$4"
}
sa_kit_unchanged() { [ -z "$(ls -d "$1"/kit.bak-* 2>/dev/null)" ] && ! grep -q '# changed' "$1/kit/squad/bots/dev/SOUL.md"; }
BLK11="BLOCKED: the new kit cannot render the squad in %s/.squad-beta (o/beta). Fix its .factory/ first:"
sa_blocked() { # run home: the BLOCKED line for beta, render.py's error after it, exit 3
  [ "$(sa_rc "$1")" = 3 ] && python3 - "$(sa_out "$1")" "$(printf "$BLK11" "$2")" <<'PY'
import sys
lines = open(sys.argv[1]).read().splitlines()
hits = [i for i, l in enumerate(lines) if l.startswith(sys.argv[2])]
sys.exit(0 if len(hits) == 1 and any("bot_prefix must be" in l for l in lines[hits[0]:]) else 1)
PY
}
H11="$(sa_home)"; sa_put plain "$H11/.squad"; sa_put beta "$H11/.squad-beta"
D="$SA/u11a"; sa_kits "$D" no
sa_upd ac11c "$H11" "$D" check
check "AC11 — check, no SQUAD_HOME: BLOCKED on the squad of \$HOME/.squad-beta, exit 3" "sa_blocked ac11c '$H11'"
sa_upd ac11a "$H11" "$D" apply
check "AC11 — apply, no SQUAD_HOME: BLOCKED, exit 3, installed kit unchanged" "sa_blocked ac11a '$H11' && sa_kit_unchanged '$D'"
SA_SQ="$H11/.squad" sa_upd ac11sc "$H11" "$D" check
SA_SQ="$H11/.squad" sa_upd ac11sa "$H11" "$D" apply
check "AC11 — check and apply with SQUAD_HOME=\$HOME/.squad: BLOCKED on beta, kit unchanged" "sa_blocked ac11sc '$H11' && sa_blocked ac11sa '$H11' && sa_kit_unchanged '$D'"
SA_SQ="$H11/.squad-beta" sa_upd ac11bc "$H11" "$D" check
check "AC11 — check with SQUAD_HOME=\$HOME/.squad-beta: the same BLOCKED line" "sa_blocked ac11bc '$H11'"
D="$SA/u11b"; sa_kits "$D" yes
sa_upd ac11ok "$H11" "$D" check
check "AC11 — a new kit that renders both: UPDATE AVAILABLE as today" "[ \$(sa_rc ac11ok) = 0 ] && grep -q '^UPDATE AVAILABLE' '$(sa_out ac11ok)' && ! grep -q BLOCKED '$(sa_out ac11ok)'"
H11b="$(sa_home)"; sa_put plain "$H11b/.squad"; sa_put beta "$H11b/.squad-beta"
for junk in .squad-beta.old .squad.bak-20250101-000000 .squad-Shop; do
  mkdir -p "$H11b/$junk"; echo "$SA/no/such/clone" > "$H11b/$junk/clone"
done
D="$SA/u11c"; sa_kits "$D" yes
sa_upd ac11jc "$H11b" "$D" check
check "AC11 — .squad-beta.old, .squad.bak-*, .squad-Shop are not squads: UPDATE AVAILABLE, never named" "[ \$(sa_rc ac11jc) = 0 ] && grep -q '^UPDATE AVAILABLE' '$(sa_out ac11jc)' && ! grep -qE 'squad-beta\\.old|squad\\.bak-|squad-Shop' '$(sa_out ac11jc)' '$(sa_err ac11jc)'"
sa_upd ac11ja "$H11b" "$D" apply
check "AC11 — with those folders, apply ends naming beta-foreman once" "[ \$(sa_rc ac11ja) = 0 ] && [ \"\$(sa_last ac11ja | grep -o 'beta-foreman' | wc -l)\" = 1 ] && sa_last ac11ja | grep -q 'Next: sync every squad on this server: foreman, beta-foreman\\.\$'"

sa_updated() { # run dir names: the last line of apply, exactly
  [ "$(sa_rc "$1")" = 0 ] && [ "$(sa_last "$1")" = "UPDATED to local. Previous kit kept in $(ls -d "$2"/kit.bak-* | head -1). Next: sync every squad on this server: $3." ]
}
D="$SA/u12a"; sa_kits "$D" yes; sa_upd ac12 "$H11" "$D" apply
check "AC12 — apply names every squad to sync: foreman, beta-foreman" "sa_updated ac12 '$D' 'foreman, beta-foreman'"
H12="$(sa_home)"; sa_put plain "$H12/.squad"
D="$SA/u12b"; sa_kits "$D" yes; sa_upd ac12one "$H12" "$D" apply
check "AC12 — one unprefixed squad: '... Next: sync every squad on this server: foreman.'" "sa_updated ac12one '$D' foreman"
H12b="$(sa_home)"; sa_put beta "$H12b/.squad-beta"; ln -s "$H12b/.squad-beta" "$H12b/.squad"
D="$SA/u12c"; sa_kits "$D" yes; sa_upd ac12link "$H12b" "$D" apply
check "AC12 — a \$HOME/.squad link is not a squad: only beta-foreman" "sa_updated ac12link '$D' beta-foreman"
H12c="$(sa_home)"; sa_put plain "$H12c/.squad"; sa_put beta "$H12c/.squad-beta"; sa_put gamma "$H12c/custom"
D="$SA/u12d"; sa_kits "$D" yes; SA_SQ="$H12c/custom" sa_upd ac12sq "$H12c" "$D" apply
check "AC12 — SQUAD_HOME outside the list comes last: foreman, beta-foreman, gamma-foreman" "sa_updated ac12sq '$D' 'foreman, beta-foreman, gamma-foreman'"
D="$SA/u12e"; sa_kits "$D" yes; SA_SQ="$H12c/.squad-beta" sa_upd ac12dup "$H12c" "$D" apply
check "AC12 — SQUAD_HOME already in the list is named once" "sa_updated ac12dup '$D' 'foreman, beta-foreman'"

H13="$(sa_home)"; mkdir -p "$H13/.squad"; echo "$TMP/ld" > "$H13/.squad/clone"
D="$SA/u13"; sa_kits "$D" yes; cp -R "$SA_KIT0" "$D/same"
SA_SQ="$H13/.squad" SA_KIT_FROM="$D/same" sa_sh ac13same "$H13" "$D/kit/squad/update.sh" check
SA_SQ="$H13/.squad" sa_upd ac13 "$H13" "$D" check
check "AC13 — update.sh with HOME set to a temporary home and no network: UP TO DATE, then UPDATE AVAILABLE" "grep -q 'UP TO DATE' '$(sa_out ac13same)' && [ \$(sa_rc ac13) = 0 ] && grep -q '^UPDATE AVAILABLE' '$(sa_out ac13)'"

# --- Criterion 14 -----------------------------------------------------------------------------
H14="$(sa_home)"; sa_state14 "$H14"; INO14="$(stat -c %i "$H14/.squad")"
sa_sh ac14 "$H14" render.sh
check "AC14 — \$HOME/.squad is moved (same folder, renamed) to \$HOME/.squad-ld" "[ \$(sa_rc ac14) = 0 ] && realdir '$H14/.squad-ld' && [ \"\$(stat -c %i '$H14/.squad-ld')\" = '$INO14' ]"
check "AC14 — \$HOME/.squad is then a link to \$HOME/.squad-ld" "[ -L '$H14/.squad' ] && [ \"\$(readlink -f '$H14/.squad')\" = \"\$(readlink -f '$H14/.squad-ld')\" ]"
check "AC14 — the squad is rendered into \$HOME/.squad-ld" "sa_holds '$H14/.squad-ld' ld ld && [ \"\$(sa_names '$H14/.squad-ld/automations.yaml')\" = \"\$(sa_expect_names ld)\" ]"
check "AC14 — it prints 'Moved <HOME>/.squad to <HOME>/.squad-ld (this squad's own home).'" "sa_both ac14 | grep -qxF \"Moved $H14/.squad to $H14/.squad-ld (this squad's own home).\""
check "AC14 — a file the owner added is kept in \$HOME/.squad-ld" "[ \"\$(cat '$H14/.squad-ld/notes.txt' 2>/dev/null)\" = 'owner note' ]"
check "AC14 — the rendered foreman names \$HOME/.squad-ld" "grep -qF 'SQUAD_HOME=$H14/.squad-ld $KIT/squad/apply.sh' '$H14/.squad-ld/bots/ld-foreman/SOUL.md'"
check "AC14 — through the link, \$HOME/.squad/automations.yaml is the new home's" "[ -L '$H14/.squad' ] && cmp -s '$H14/.squad/automations.yaml' '$H14/.squad-ld/automations.yaml'"
check "AC14 — nothing else created in \$HOME" "[ \"\$(ls -A '$H14' | tr '\n' ' ')\" = '.squad .squad-ld ' ]"

# --- Criterion 15 -----------------------------------------------------------------------------
# The squad ld's bots, an unprefixed squad's bots and two bots of another prefixed squad zz.
sa_fix15() { # home: the main fixture of criterion 15
  local h="$1" i=0 role autos=()
  sa_migrated "$h"
  # shellcheck disable=SC2046
  sa_orca_bots "$h" $(sa_prefixed ld) $SA_ROLES zz-dev zz-po
  while IFS= read -r role; do
    i=$((i + 1))
    autos+=("a$i|${SA_BASES[$((i - 1))]}|ld-$role|2026-01-01T00:00:$(printf %02d $i).000Z")
    autos+=("u$i|${SA_BASES[$((i - 1))]}|$role|2026-01-01T00:01:$(printf %02d $i).000Z")
  done < <(sa_autobots "$KIT/squad/automations.yaml")
  autos+=("z1|Implement|zz-dev|2026-01-01T00:02:00.000Z" "z2|ld: Implement|zz-dev|2026-01-01T00:02:01.000Z"
          "z3|ld: Qualify new topics|zz-po|2026-01-01T00:02:02.000Z" "u-x|ld: Ship|release|2026-01-01T00:02:03.000Z")
  sa_orca_autos "$h" "${autos[@]}"
}
sa_renamed_all() { # home run: one edit per entry, on a<i>, and the message, and nothing else
  local h="$1" i=0 role b
  [ "$(sa_count "$h" "^orca-ide${T}automations${T}edit")" = 11 ] || return 1
  [ "$(sa_count "$h" "^orca-ide${T}automations${T}remove")" = 0 ] || return 1
  while IFS= read -r role; do
    i=$((i + 1)); b="${SA_BASES[$((i - 1))]}"
    sa_log_has "$h" "orca-ide${T}automations${T}edit${T}a$i${T}--name${T}ld: $b" || return 1
    grep -qxF "🔁 automation renamed: ld-$role \"$b\" → \"ld: $b\"" "$(sa_out "$2")" || return 1
  done < <(sa_autobots "$KIT/squad/automations.yaml")
}
sa_before_install() { # home: every edit/remove happened with no SOUL.md installed and before any gh call
  [ -s "$1.orca/order.log" ] && ! grep -qv ' souls=0$' "$1.orca/order.log" \
    && awk -F'\t' -v ok=1 '$1=="gh"{g=1} $1=="orca-ide" && ($3=="edit"||$3=="remove") && g {ok=0} END{exit !ok}' "$1.log"
}
sa_others_untouched() { ! grep -qE "^orca-ide${T}automations${T}(edit|remove)${T}(u|z)" "$1.log"; }
sa_as_today() { # home run: SOULs installed, labels created, last line as today
  cmp -s "$1/.squad-ld/bots/ld-dev/SOUL.md" "$1.bots/ld-dev/SOUL.md" && grep -q "^gh${T}label${T}create" "$1.log" \
    && [ "$(sa_last "$2")" = "Squad applied to o/ld." ]
}
H15="$(sa_home)"; sa_fix15 "$H15"; sa_sh ac15 "$H15" apply.sh
check "AC15 — apply.sh through the link renames each automation once: edit <id> --name 'ld: <base>'" "sa_renamed_all '$H15' ac15"
check "AC15 — renames happen before any SOUL.md or label is installed" "sa_before_install '$H15'"
check "AC15 — another squad's automations (same names, or 'ld: N') are never edited or removed" "[ -s '$H15.log' ] && grep -q \"^orca-ide${T}automations${T}list\" '$H15.log' && sa_others_untouched '$H15'"
check "AC15 — then apply.sh works as today (SOULs, labels, 'Squad applied to')" "[ \$(sa_rc ac15) = 0 ] && sa_as_today '$H15' ac15"
H15b="$(sa_home)"; sa_fix15 "$H15b"; SA_SQ="$H15b/.squad-ld" sa_sh ac15b "$H15b" apply.sh
check "AC15 — with SQUAD_HOME=\$HOME/.squad-ld: the same renames, others untouched" "sa_renamed_all '$H15b' ac15b && sa_others_untouched '$H15b' && [ \$(sa_rc ac15b) = 0 ]"
check "AC15 — after apply, the Orca fixture has each 'ld: N' once and no base name on ld bots" "python3 -c '
import json,sys
a=json.load(open(sys.argv[1]))[\"result\"][\"automations\"]
ld=[x[\"name\"] for x in a if x[\"bot\"][\"name\"].startswith(\"ld-\")]
sys.exit(0 if len(ld)==11 and len(set(ld))==11 and all(n.startswith(\"ld: \") for n in ld) else 1)' '$H15.orca/autos.json'"

# The rules, one entry each (bot b, new name ld: N, among the automations of b):
H15r="$(sa_home)"; sa_migrated "$H15r"
# ld-spec-review is not in Orca; the other ld bots, and the unprefixed po, are.
# shellcheck disable=SC2046
sa_orca_bots "$H15r" $(sa_prefixed ld | sed 's/ld-spec-review //') po
sa_orca_autos "$H15r" \
  "d-new|Triage feedback|ld-discovery|2026-03-01T00:00:00.000Z" \
  "d-old|Triage feedback|ld-discovery|2026-01-01T00:00:00.000Z" \
  "d-mid|Triage feedback|ld-discovery|2026-02-01T00:00:00.000Z" \
  "p-d1|Qualify new topics|ld-po|2026-01-01T00:00:00.000Z" \
  "p-ok|ld: Qualify new topics|ld-po|2026-02-01T00:00:00.000Z" \
  "p-d2|Qualify new topics|ld-po|2026-03-01T00:00:00.000Z" \
  "u-po|Qualify new topics|po|2026-01-01T00:00:00.000Z" \
  "s-ok|ld: Write or fix specs|ld-spec|2026-01-01T00:00:00.000Z" \
  "r-1|Review specs|ld-spec-review|2026-01-01T00:00:00.000Z"
sa_sh ac15r "$H15r" apply.sh
sa_rule_edits() { grep -E "^orca-ide${T}automations${T}edit" "$H15r.log" || true; }
sa_rule_removes() { grep -E "^orca-ide${T}automations${T}remove" "$H15r.log" | cut -f4 | sort | tr '\n' ' ' || true; }
check "AC15 — several named N, none 'ld: N': the oldest is renamed, the others removed" "[ \"\$(sa_rule_edits)\" = \"orca-ide${T}automations${T}edit${T}d-old${T}--name${T}ld: Triage feedback\" ] && sa_rule_removes | grep -q 'd-mid d-new '"
check "AC15 — one 'ld: N' and several N: those named N are removed, no edit" "sa_rule_removes | grep -q 'p-d1 p-d2 ' && ! sa_rule_edits | grep -q 'p-'"
check "AC15 — the removals are exactly d-mid, d-new, p-d1, p-d2" "[ \"\$(sa_rule_removes)\" = 'd-mid d-new p-d1 p-d2 ' ]"
check "AC15 — none named N: nothing done; a bot not in Orca: nothing done, listed as today" "grep -q \"^orca-ide${T}automations${T}list\" '$H15r.log' && ! grep -qE \"^orca-ide${T}automations${T}(edit|remove)${T}(s-ok|r-1|u-po)\" '$H15r.log' && [ \$(sa_rc ac15r) = 2 ] && grep -q '^⏳ bots to create first: .*ld-spec-review' '$(sa_out ac15r)'"

# --- Criterion 16 -----------------------------------------------------------------------------
H16="$(sa_home)"; sa_state14 "$H16"
sa_orca_bots "$H16" $(sa_prefixed ld)
i=0; autos16=()
while IFS= read -r role; do
  i=$((i + 1)); autos16+=("a$i|${SA_BASES[$((i - 1))]}|ld-$role|2026-01-01T00:00:$(printf %02d $i).000Z")
done < <(sa_autobots "$KIT/squad/automations.yaml")
sa_orca_autos "$H16" "${autos16[@]}"
sa_sh ac16r1 "$H16" render.sh; sa_sh ac16a1 "$H16" apply.sh
LINK16="$(readlink "$H16/.squad" 2>/dev/null || echo none)"; INO16="$(stat -c %i "$H16/.squad-ld" 2>/dev/null || echo none)"
sa_files "$H16/.squad-ld" > "$SA/run/ac16.files"; cp "$H16.log" "$SA/run/ac16.log1"
sa_sh ac16r2 "$H16" render.sh; sa_sh ac16a2 "$H16" apply.sh
check "AC16 — first pass migrated and renamed (state after 14 and 15)" "[ -L '$H16/.squad' ] && [ \$(sa_rc ac16r1) = 0 ] && [ \$(sa_rc ac16a1) = 0 ] && [ \"\$(grep -c \"^orca-ide${T}automations${T}edit\" '$SA/run/ac16.log1')\" = 11 ]"
check "AC16 — the second render moves nothing: same link, same folder, no .squad.bak-*" "[ \$(sa_rc ac16r2) = 0 ] && [ -L '$H16/.squad' ] && [ \"\$(readlink '$H16/.squad')\" = '$LINK16' ] && [ \"\$(stat -c %i '$H16/.squad-ld')\" = '$INO16' ] && [ -z \"\$(ls -d '$H16'/.squad.bak-* 2>/dev/null)\" ] && ! sa_both ac16r2 | grep -q '^Moved '"
check "AC16 — the home holds the same files" "[ -L '$H16/.squad' ] && [ \"\$(sa_files '$H16/.squad-ld')\" = \"\$(cat '$SA/run/ac16.files')\" ]"
check "AC16 — the second apply.sh runs no automations edit and no remove" "[ \$(sa_rc ac16a2) = 0 ] && [ \"\$(grep -c \"^orca-ide${T}automations${T}list\" '$H16.log')\" -ge 2 ] && [ \"\$(grep -cE \"^orca-ide${T}automations${T}(edit|remove)\" '$H16.log')\" = \"\$(grep -cE \"^orca-ide${T}automations${T}(edit|remove)\" '$SA/run/ac16.log1')\" ]"

# --- Criterion 17 -----------------------------------------------------------------------------
H17="$(sa_home)"; sa_state14 "$H17"; INO17="$(stat -c %i "$H17/.squad")"; sa_put ld "$H17/.squad-ld" ld
sa_sh ac17 "$H17" render.sh
BAK17="$(ls -d "$H17"/.squad.bak-* 2>/dev/null | head -1 || true)"
check "AC17 — target of the same squad: \$HOME/.squad moved to .squad.bak-<YYYYmmdd-HHMMSS>" "[ \$(sa_rc ac17) = 0 ] && [ \"\$(ls -d '$H17'/.squad.bak-* | wc -l)\" = 1 ] && basename '$BAK17' | grep -qE '^\\.squad\\.bak-[0-9]{8}-[0-9]{6}\$' && [ \"\$(stat -c %i '$BAK17')\" = '$INO17' ] && [ -f '$BAK17/notes.txt' ]"
check "AC17 — target of the same squad: link created, squad rendered into \$HOME/.squad-ld" "[ -L '$H17/.squad' ] && [ \"\$(readlink -f '$H17/.squad')\" = \"\$(readlink -f '$H17/.squad-ld')\" ] && sa_holds '$H17/.squad-ld' ld ld"
check "AC17 — target of the same squad: the message names the backup" "[ -n '$BAK17' ] && sa_both ac17 | grep -qF '$BAK17'"
sa_ac17refuse() { # tag, label, how to fill $HOME/.squad-ld (shell, h is the home)
  local h; h="$(sa_home)"; sa_state14 "$h"; mkdir -p "$h/.squad-ld"; eval "$3"
  sa_snap "$h/.squad" > "$h.snap1"; sa_snap "$h/.squad-ld" > "$h.snap2"
  sa_sh "ac17$1" "$h" render.sh
  check "AC17 — target with $2: exit 1, criterion 5's message for \$HOME/.squad-ld, nothing changed" "[ \$(sa_rc ac17$1) = 1 ] && grep -q '^render: $h/.squad-ld holds another squad (.*: nothing written\$' '$(sa_err "ac17$1")' && realdir '$h/.squad' && same_snap '$h/.squad' '$h.snap1' && same_snap '$h/.squad-ld' '$h.snap2' && [ \"\$(ls -A '$h' | tr '\n' ' ')\" = '.squad .squad-ld ' ]"
}
sa_ac17refuse other "another identity" 'sa_put otherld "$h/.squad-ld" ld'
sa_ac17refuse unknown "an unknown identity" 'sa_put ld "$h/.squad-ld" ld; printf "repo: [o/ld\n" > "$h/.squad-ld/project.yaml"'
sa_ac17refuse noyaml "files but no project.yaml" 'echo stuff > "$h/.squad-ld/stuff.txt"'
H17e="$(sa_home)"; sa_state14 "$H17e"; mkdir -p "$H17e/.squad-ld"
sa_sh ac17empty "$H17e" render.sh
check "AC17 — an empty \$HOME/.squad-ld counts as absent: moved, linked, no backup" "[ \$(sa_rc ac17empty) = 0 ] && [ -L '$H17e/.squad' ] && [ -f '$H17e/.squad-ld/notes.txt' ] && sa_holds '$H17e/.squad-ld' ld ld && [ -z \"\$(ls -d '$H17e'/.squad.bak-* 2>/dev/null)\" ]"

# --- Criterion 18 -----------------------------------------------------------------------------
for spec in "an unprefixed squad|plain" "a prefixed squad with another repo|otheralpha" "a prefixed squad with another prefix|zeta"; do
  IFS='|' read -r what who <<< "$spec"
  h="$(sa_home)"; sa_put "$who" "$h/.squad"; sa_snap "$h/.squad" > "$h.snap"
  sa_sh "ac18$who" "$h" render.sh "$(sa_c alpha)"
  check "AC18 — \$HOME/.squad holds $what: left byte-identical, alpha rendered into \$HOME/.squad-alpha" "[ \$(sa_rc ac18$who) = 0 ] && realdir '$h/.squad' && same_snap '$h/.squad' '$h.snap' && sa_holds '$h/.squad-alpha' alpha alpha"
done

# --- Criterion 19 -----------------------------------------------------------------------------
H19="$(sa_home)"; sa_migrated "$H19"; sa_snap "$H19/.squad-ld" > "$H19.snap"
sa_sh ac19 "$H19" render.sh "$(sa_c plain)"
check "AC19 — the link is replaced by a real \$HOME/.squad holding the unprefixed squad" "[ \$(sa_rc ac19) = 0 ] && sa_holds_plain '$H19/.squad' plain"
check "AC19 — the link's target \$HOME/.squad-ld stays byte-identical" "[ \$(sa_rc ac19) = 0 ] && same_snap '$H19/.squad-ld' '$H19.snap'"

# --- Criterion 20 -----------------------------------------------------------------------------
H20="$(sa_home)"; sa_put plain "$H20/.squad"; sa_orca_bots "$H20" $SA_ROLES; sa_orca_autos "$H20"
: > "$H20.log"; for r in $SA_ROLES; do mkdir -p "$H20.bots/$r"; done
sa_sh ac20 "$H20" apply.sh
python3 - "$H20/.squad" > "$SA/run/ac20.expected" <<'PY'
import os, sys, yaml
home = sys.argv[1]
for n in sorted(os.listdir(os.path.join(home, "bots"))):
    print(f"✅ SOUL installed: {n}")
for l in yaml.safe_load(open(os.path.join(home, "labels.yaml")))["labels"]:
    print(f"🏷️  label: {l['name']}")
print(f"Squad applied to {yaml.safe_load(open(os.path.join(home, 'project.yaml')))['repo']}.")
PY
check "AC20 — an unprefixed squad: apply.sh never calls orca-ide" "[ \$(sa_rc ac20) = 0 ] && ! grep -q '^orca-ide' '$H20.log'"
check "AC20 — an unprefixed squad: apply.sh output as today" "[ \$(sa_rc ac20) = 0 ] && cmp -s '$(sa_out ac20)' '$SA/run/ac20.expected'"
for mode in fail badjson; do
  h="$(sa_home)"; sa_fix15 "$h"
  SA_ORCA_MODE=$mode sa_sh "ac20$mode" "$h" apply.sh
  check "AC20 — orca-ide $mode: exit 4, 'apply.sh: cannot read the bots or automations from Orca' on stderr" "[ \$(sa_rc ac20$mode) = 4 ] && grep -q '^apply.sh: cannot read the bots or automations from Orca' '$(sa_err "ac20$mode")'"
  check "AC20 — orca-ide $mode: no SOUL.md installed, no label, nothing renamed or removed" "[ \$(sa_rc ac20$mode) = 4 ] && [ -z \"\$(find '$h.bots' -name SOUL.md)\" ] && ! grep -q '^gh' '$h.log' && ! grep -qE \"^orca-ide${T}automations${T}(edit|remove)\" '$h.log'"
done

# --- Criterion 21 -----------------------------------------------------------------------------
sa_doc() { # file, python expression on `t` (the file) and `secs` (its "## " sections)
  python3 - "$1" "$2" <<'PY'
import re, sys
t = open(sys.argv[1]).read()
secs = re.split(r"(?m)^(?=## )", t)
paras = re.split(r"\n\s*\n", t)
def order(s, *needles):
    pos = 0
    for n in needles:
        i = s.find(n, pos)
        if i < 0: return False
        pos = i + len(n)
    return True
sys.exit(0 if eval(sys.argv[2]) else 1)
PY
}
check "AC21 — README bot_prefix paragraph: own folder and automations, ~/.squad-shop, 'shop: Triage feedback'" "sa_doc '$KIT/README.md' 'any(\"bot_prefix\" in p and \"~/.squad-shop\" in p and \"shop: Triage feedback\" in p and \"folder\" in p and \"automation\" in p for p in paras)'"
check "AC21 — configuration.md bot_prefix row: ~/.squad-shop, 'shop: Triage feedback', unprefixed stays in ~/.squad" "sa_doc '$KIT/docs/configuration.md' 'any(l.startswith(\"| \`bot_prefix\`\") and \"~/.squad-shop\" in l and \"shop: Triage feedback\" in l and re.search(r\"~/\\.squad(?!-)\", l) for l in t.splitlines())'"
check "AC21 — manual-setup 6.3: rendered into ~/.squad/ or ~/.squad-<bot_prefix>/" "sa_doc '$KIT/docs/manual-setup.md' 'any(l.startswith(\"| 6.3 \") and \"~/.squad/\" in l and \"~/.squad-<bot_prefix>/\" in l for l in t.splitlines())'"
check "AC21 — manual-setup 7.2: apply.sh with the SQUAD_HOME render.sh printed" "sa_doc '$KIT/docs/manual-setup.md' 'any(l.startswith(\"| 7.2 \") and re.search(r\"SQUAD_HOME=\\S+\\s+\\S*squad/apply\\.sh\", l) for l in t.splitlines())'"
check "AC21 — install-squad skill: apply.sh run with SQUAD_HOME, everywhere" "sa_doc '$KIT/.claude/skills/install-squad/SKILL.md' '[l for l in t.splitlines() if \"squad/apply.sh\" in l] and all(re.search(r\"SQUAD_HOME=\\S+\\s+\\S*squad/apply\\.sh\", l) for l in t.splitlines() if \"squad/apply.sh\" in l)'"
check "AC21 — troubleshooting: recovery of overwritten squads, render then apply with SQUAD_HOME then sync" "sa_doc '$KIT/docs/troubleshooting.md' 'any(order(s, \"SQUAD_HOME=~/.squad-<prefix> <kit>/squad/render.sh\", \"SQUAD_HOME=~/.squad-<prefix> <kit>/squad/apply.sh\", \"sync\") for s in secs)'"
check "AC21 — troubleshooting: says why the foreman cannot do it (the ~/.squad link)" "sa_doc '$KIT/docs/troubleshooting.md' 'any(\"SQUAD_HOME=~/.squad-<prefix> <kit>/squad/apply.sh\" in s and \"link\" in s for s in secs)'"
check "AC21 — troubleshooting: 'holds another squad' section, move aside, render with SQUAD_HOME, then sync" "sa_doc '$KIT/docs/troubleshooting.md' 'any(\"holds another squad\" in s and order(s, \"mv \", \".old\", \"SQUAD_HOME=<home> <kit>/squad/render.sh <clone>\", \"sync\") for s in secs)'"

# --- Criterion 22 -----------------------------------------------------------------------------
SYNC22='After `update.sh apply`, the kit is new for every squad on this server: in your report, name every foreman of its last line (`Next: sync every squad on this server: ...`) other than yourself, and ask the owner to tell each of them "sync".'
sa_part "$SA/o8p/bots/gamma-foreman/SOUL.md" update > "$SA/run/ac22p" 2>/dev/null || true
sa_part "$SA/o8u/bots/foreman/SOUL.md" update > "$SA/run/ac22u" 2>/dev/null || true
check "AC22 — prefixed foreman: the update section asks for every other squad to be synced" "grep -qF -- \"\$SYNC22\" '$SA/run/ac22p'"
check "AC22 — unprefixed foreman: the update section asks for every other squad to be synced" "grep -qF -- \"\$SYNC22\" '$SA/run/ac22u'"
