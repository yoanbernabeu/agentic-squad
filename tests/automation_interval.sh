# Acceptance tests for #40: owners choose how often the squad looks for work, and two runs never
# take the same issue (forge.py issue-claim). Sourced by tests/test.sh after tests/forge_helper.sh.
# Uses KIT, TMP and check/ok/ko from tests/test.sh. Spec: specs/40-automation-interval.md.
# Needs python3 with PyYAML, yq v4 and jq (the fake gh applies `-q` with jq, as gh does). No
# network: every forge call goes to a fake `gh` first in PATH. AC numbers are the spec's criteria.

echo "Automation interval and issue claim (#40)"
AI="$TMP/ai"; mkdir -p "$AI/bin" "$AI/run" "$AI/r"
AI_FX="$KIT/tests/fixtures"
AI_CLONE=/home/orca/projects/la-douloureuse
AI_KITP=/home/orca/agentic-squad
AI_R=yoanbernabeu/la-douloureuse
AI_ALLOWED="1 2 3 4 5 6 10 12 15 20 30 60"

# --- Rendering --------------------------------------------------------------------------------
# ai_render <case> <base: example|template|prefixed> [extra project.yaml text]: a fresh, empty
# working directory $AI/r/<case> holding only the profile's clone ld/, then exactly
#   python3 <kit>/squad/render.py --project ld --out squad --clone <clone> --kit <kit>
# from there. Writes $AI/r/<case>/{rc,stdout,stderr} next to ld/ and squad/.
ai_render() {
  local n="$1" base="$2" extra="${3:-}" d="$AI/r/$1" rc=0
  rm -rf "$d"; mkdir -p "$d/ld"
  case "$base" in
    # The template's roles block (a model per role, checked in tests/agent_per_role.sh) is taken
    # out: v0.9.0's template had none, and AC1 compares with its render.
    template) cp -R "$KIT/templates/.factory" "$d/ld/"
      sed -i.bak '/^roles:/,/^paths:/{/^roles:/d;/^  /d;}' "$d/ld/.factory/project.yaml"
      # Its default model too (claude-opus-5-6 since): v0.9.0's was claude-opus-5-5.
      sed -i.bak 's/^model: claude-opus-5-6 /model: claude-opus-5-5 /' "$d/ld/.factory/project.yaml" ;;
    *) cp -R "$KIT/examples/la-douloureuse/.factory" "$d/ld/" ;;
  esac
  [ "$base" = prefixed ] && printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"
  [ -n "$extra" ] && printf '%s\n' "$extra" >> "$d/ld/.factory/project.yaml"
  mkdir -p "$AI/run/$n"
  (cd "$d" && HOME="$d/home" python3 "$KIT/squad/render.py" --project ld --out squad \
      --clone "$AI_CLONE" --kit "$AI_KITP") > "$AI/run/$n/stdout" 2> "$AI/run/$n/stderr" || rc=$?
  echo "$rc" > "$AI/run/$n/rc"
}
ai_ok() { [ "$(cat "$AI/run/$1/rc")" = 0 ] && [ -f "$AI/r/$1/squad/automations.yaml" ]; }

# ai_fails <case> <message after "render: <path>: ">: render failed with exactly that message on
# stderr (one line, the path being the profile's path) and wrote nothing into --out.
ai_fails() {
  local n="$1" msg="$2"
  [ "$(cat "$AI/run/$n/rc")" != 0 ] || return 1
  [ ! -e "$AI/r/$n/squad" ] || return 1
  grep -qxF "render: ld/.factory/project.yaml: $msg" "$AI/run/$n/stderr" ||
    grep -qxF "render: $AI/r/$n/ld/.factory/project.yaml: $msg" "$AI/run/$n/stderr"
}

cat > "$AI/cmp.py" <<'PY'
import os, sys, yaml
what = sys.argv[1]
SUFFIX = " | grep -qv '^0$'"
LOCK = " --without factory:in-progress,factory:human-owned"   # #40, then #71 AC3

def lines(p):
    return open(p, encoding="utf-8").read().split("\n")

if what == "v090":
    # fixture, rendered, expected full Relay precheck line
    fx, got, want = lines(sys.argv[2]), lines(sys.argv[3]), sys.argv[4]
    # #41 AC22: the head comment of the rendered file may grow; its first line stays, and the
    # comparison starts after the head comment of each file.
    def body(ls):
        k = 0
        while k < len(ls) and ls[k].startswith("#"):
            k += 1
        return ls[k:]
    first, gfirst, ghead = fx[0], got[0], got[1:len(got) - len(body(got))]
    fx, got = body(fx), body(got)
    # #35 AC4: an eleventh automation, "Stale locks", comes last: the comparison stops where it
    # starts (its "- bot: " line), and the eleventh is checked by the "eleventh" mode.
    starts = [i for i, l in enumerate(got) if l.startswith("- bot: ")]
    assert len(starts) == 11, f"{len(starts)} automations, want 11"
    got = got[:starts[10]]
    while fx and fx[-1] == "":
        fx = fx[:-1]
    while got and got[-1] == "":
        got = got[:-1]
    def pre(name):
        names = [i for i, l in enumerate(fx) if l.startswith("  name: ") and name in l]
        assert len(names) == 1, f"no single {name} name line in the fixture"
        return next(i for i in range(names[0] + 1, len(fx)) if fx[i].startswith("  precheck: "))
    j = pre("Relay human decisions")
    # #41 AC21: the eight locking prechecks become issue-take, each the fixture's
    # 'python3 <home>/forge.py ' and '-R <repo>' with its --any labels.
    TAKERS = {"Qualify new topics": "factory:intake", "Write or fix specs": "factory:spec-changes,factory:ready-for-spec",
              "Review specs": "factory:spec-review", "Checkpoints": "factory:gate",
              "Write acceptance tests": "factory:ready-for-tests", "Implement": "factory:ready-for-dev",
              "Code review": "factory:in-review", "Ship": "factory:ready-to-release"}
    takes = {}
    for name, labs in TAKERS.items():
        k = pre(name)
        head = fx[k].split(" issue-next -R ", 1)
        assert len(head) == 2, f"fixture precheck shape of {name}"
        repo = head[1].split(" ", 1)[0]
        # AI_WO: the --without list the check expects (#61 AC1/AC3 and #71 AC2, combined by the
        # decision on #61: factory:blocked,factory:human-owned,factory:needs-human).
        takes[k] = f"{head[0]} issue-take -R {repo} --any {labs} --without {os.environ['AI_WO']} --lock factory:in-progress"
    # #71 AC2: the Triage precheck's --without list also names factory:human-owned.
    k = pre("Triage feedback")
    assert fx[k].endswith(",factory:blocked | grep -q ."), "fixture Triage precheck shape"
    takes[k] = fx[k][: -len(" | grep -q .")] + ",factory:human-owned | grep -q ."
    if len(sys.argv) > 5:
        # #63: the expected text (fixture body with its known differences), for the diff.
        exp = list(fx)
        for k, line in takes.items():
            exp[k] = line
        exp[j] = fx[j][: -len(SUFFIX)] + LOCK + SUFFIX
        open(sys.argv[5], "w", encoding="utf-8").write("\n".join([first] + ghead + exp))
    assert gfirst == first, f"first line is {gfirst!r}"
    assert len(fx) == len(got), f"{len(got)} lines before the eleventh automation, the fixture has {len(fx)}"
    diff = [i for i in range(len(fx)) if fx[i] != got[i]]
    assert diff == sorted([j] + list(takes)), f"lines that differ: {[i + 1 for i in diff]} (expected {sorted(i + 1 for i in [j] + list(takes))})"
    for k, line in takes.items():
        assert got[k] == line, f"line {k + 1} is {got[k]!r}, want {line!r}"
    assert fx[j].endswith(SUFFIX), "fixture precheck shape"
    assert got[j] == fx[j][: -len(SUFFIX)] + LOCK + SUFFIX, f"Relay precheck is {got[j]!r}"
    assert got[j] == want, f"Relay precheck is {got[j]!r}"
elif what == "eleventh":
    # #35 AC4: rendered, bot name: the eleventh automation is the bot's "Stale locks"
    d = yaml.safe_load(open(sys.argv[2], encoding="utf-8"))["automations"]
    assert len(d) == 11, f"{len(d)} automations"
    name = "Stale locks" if sys.argv[3] == "gatekeeper" else sys.argv[3].split("-")[0] + ": Stale locks"
    assert d[10]["bot"] == sys.argv[3] and d[10]["name"] == name, d[10]
elif what == "triggers":
    # rendered, expected triggers in order (comma-separated)
    d = yaml.safe_load(open(sys.argv[2], encoding="utf-8"))
    got = [a["trigger"] for a in d["automations"]]
    assert got == sys.argv[3].split(","), f"triggers are {got}"
elif what == "every":
    # reference, rendered, cron, eleventh cron: same lines but the trigger lines, the first ten
    # each the expected cron, the eleventh ("Stale locks", #35 AC6) its own cron
    ref, got, cron, cron11 = lines(sys.argv[2]), lines(sys.argv[3]), sys.argv[4], sys.argv[5]
    want = "  " + yaml.safe_dump({"trigger": cron}, width=200).strip()
    want11 = "  " + yaml.safe_dump({"trigger": cron11}, width=200).strip()
    assert len(ref) == len(got), f"{len(got)} lines, the reference has {len(ref)}"
    trig = [i for i, l in enumerate(ref) if l.startswith("  trigger: ")]
    assert len(trig) == 11, "reference has not eleven trigger lines"
    for i in range(len(ref)):
        if i in trig[:10]:
            assert got[i] == want, f"line {i + 1} is {got[i]!r}, want {want!r}"
        elif i == trig[10]:
            assert got[i] == want11, f"line {i + 1} is {got[i]!r}, want {want11!r}"
        else:
            assert got[i] == ref[i], f"line {i + 1} differs: {got[i]!r}"
    d = yaml.safe_load("\n".join(got))
    assert [a["trigger"] for a in d["automations"]] == [cron] * 10 + [cron11]
else:
    raise SystemExit(f"unknown {what}")
PY

# --- AC1: absent key, v0.9.0 triggers, one known difference ----------------------------------
AI_V09_TRIG="*/10 * * * *,*/3 * * * *,*/3 * * * *,*/3 * * * *,*/3 * * * *,*/2 * * * *,*/3 * * * *,*/3 * * * *,*/3 * * * *,*/3 * * * *"
AI_RELAY_LD="  precheck: python3 squad/forge.py issue-count -R yoanbernabeu/la-douloureuse --with factory:needs-human --any human:go,human:no-go --without factory:in-progress,factory:human-owned | grep -qv '^0\$'"
AI_RELAY_TPL="${AI_RELAY_LD/yoanbernabeu\/la-douloureuse/your-org/your-repo}"
check "AC1 — the three v0.9.0 fixtures are committed under tests/fixtures" \
  "[ -s '$AI_FX/automations.v0.9.0.example.yaml' ] && [ -s '$AI_FX/automations.v0.9.0.template.yaml' ] && [ -s '$AI_FX/automations.v0.9.0.prefixed.yaml' ]"
check "AC1 — the fixtures hold v0.9.0's ten triggers (*/10 Triage, */2 Relay, */3 the others)" \
  "for b in example template prefixed; do python3 '$AI/cmp.py' triggers '$AI_FX/automations.v0.9.0.'\$b'.yaml' '$AI_V09_TRIG' || exit 1; done"
# #63: a failing snapshot check prints its diff just after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }
AI_FORMS=("absent|" "schedule: (null)|schedule:" "schedule: {}|schedule: {}" "schedule: {every_minutes: null}|schedule: {every_minutes: null}")
for base in example template prefixed; do
  if [ $base = template ]; then want="$AI_RELAY_TPL"; else want="$AI_RELAY_LD"; fi
  k=0
  for form in "${AI_FORMS[@]}"; do
    k=$((k + 1)); label="${form%%|*}"; extra="${form#*|}"
    ai_render "ac1-$base-$k" "$base" "$extra"
    if [ $base = prefixed ]; then gk=ld-gatekeeper; else gk=gatekeeper; fi
    f0=$fail
    check "AC1 — $base, key $label: automations.yaml equals the v0.9.0 render but the Relay precheck, which gains --without factory:in-progress,factory:human-owned (#40, #71), the Triage precheck, whose --without gains factory:human-owned (#71), and the eight locking prechecks, which become issue-take (#41) with --without factory:blocked,factory:human-owned,factory:needs-human (#61 AC1, AC3, #71 AC2), up to the eleventh automation (#35)" \
      "ai_ok ac1-$base-$k && AI_WO=factory:blocked,factory:human-owned,factory:needs-human python3 '$AI/cmp.py' v090 '$AI_FX/automations.v0.9.0.$base.yaml' '$AI/r/ac1-$base-$k/squad/automations.yaml' \"\$want\""
    snap_after "$f0" eval "AI_WO=factory:blocked,factory:human-owned,factory:needs-human python3 '$AI/cmp.py' v090 '$AI_FX/automations.v0.9.0.$base.yaml' '$AI/r/ac1-$base-$k/squad/automations.yaml' \"\$want\" '$AI/v090.want' >/dev/null 2>&1; python3 '$SNAP' text automations.v0.9.0.$base.yaml '$AI/v090.want' '$AI/r/ac1-$base-$k/squad/automations.yaml'"
    check "AC1 — $base, key $label: the eleventh automation is $gk's Stale locks (#35)" \
      "ai_ok ac1-$base-$k && python3 '$AI/cmp.py' eleventh '$AI/r/ac1-$base-$k/squad/automations.yaml' $gk"
    check "AC1 — $base, key $label: the first ten triggers are v0.9.0's, the eleventh */10 (#35)" \
      "ai_ok ac1-$base-$k && python3 '$AI/cmp.py' triggers '$AI/r/ac1-$base-$k/squad/automations.yaml' '$AI_V09_TRIG,*/10 * * * *'"
  done
done

# --- AC2: set key, one trigger for all ten ----------------------------------------------------
ai_render ac2-ref example
for n in $AI_ALLOWED; do
  case $n in 1) cron='* * * * *' ;; 60) cron='0 * * * *' ;; *) cron="*/$n * * * *" ;; esac
  # #35 AC6: the eleventh ("Stale locks") runs every 10 minutes, or every every_minutes when larger.
  if [ "$n" -le 10 ]; then cron11='*/10 * * * *'; else cron11="$cron"; fi
  ai_render "ac2-$n" example "schedule: {every_minutes: $n}"
  check "AC2 — every_minutes: $n → the ten work triggers are '$cron', the eleventh '$cron11' (#35), every other line as with the key absent" \
    "ai_ok ac2-ref && ai_ok ac2-$n && python3 '$AI/cmp.py' every '$AI/r/ac2-ref/squad/automations.yaml' '$AI/r/ac2-$n/squad/automations.yaml' '$cron' '$cron11'"
done

# --- AC3: allowed values ----------------------------------------------------------------------
AI_ONEOF="schedule.every_minutes must be one of 1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30 or 60, got"
AI_BAD=("0|0" "-3|-3" "7|7" "45|45" "90|90" "2.5|2.5" "3.0|3.0" "\"3\"|'3'" "\"every 3\"|'every 3'" "true|True" "[3]|[3]")
k=0
for pair in "${AI_BAD[@]}"; do
  k=$((k + 1)); v="${pair%%|*}"; r="${pair#*|}"
  ai_render "ac3-$k" example "schedule:
  every_minutes: $v"
  check "AC3 — every_minutes: $v → render fails with 'must be one of …, got $r' and writes nothing" \
    "ai_fails ac3-$k \"\$AI_ONEOF $r\""
done

# --- AC4: shape of the key --------------------------------------------------------------------
AI_SHAPE="schedule must be a mapping with every_minutes, got"
ai_render ac4-int example "schedule: 3"
ai_render ac4-str example "schedule: \"every 3\""
ai_render ac4-list example "schedule: [3]"
ai_render ac4-extra example "schedule: {every_minutes: 3, relay: 1}"
check "AC4 — schedule: 3 → render fails, 'schedule must be a mapping with every_minutes, got 3'" "ai_fails ac4-int \"\$AI_SHAPE 3\""
check "AC4 — schedule: \"every 3\" (a string) → render fails, 'got 'every 3''" "ai_fails ac4-str \"\$AI_SHAPE 'every 3'\""
check "AC4 — schedule: [3] (a list) → render fails, 'got [3]'" "ai_fails ac4-list \"\$AI_SHAPE [3]\""
check "AC4 — schedule: {every_minutes: 3, relay: 1} → render fails, unknown key 'relay' (only every_minutes)" \
  "ai_fails ac4-extra \"schedule has an unknown key 'relay' (only every_minutes)\""

# --- AC5: same check for --print-home and --claim ---------------------------------------------
mkdir -p "$AI/r/ac5/ld" "$AI/r/ac5/home" "$AI/r/ac5/claimed"
cp -R "$KIT/examples/la-douloureuse/.factory" "$AI/r/ac5/ld/"
printf 'schedule:\n  every_minutes: 7\n' >> "$AI/r/ac5/ld/.factory/project.yaml"
ai_mode() { # print-home|claim → $AI/run/ac5-<mode>.{rc,err}
  local rc=0
  if [ "$1" = print-home ]; then
    (cd "$AI/r/ac5" && HOME="$AI/r/ac5/home" python3 "$KIT/squad/render.py" --project ld --print-home) > /dev/null 2> "$AI/run/ac5-$1.err" || rc=$?
  else
    (cd "$AI/r/ac5" && HOME="$AI/r/ac5/home" python3 "$KIT/squad/render.py" --project ld --claim "$AI/r/ac5/claimed") > /dev/null 2> "$AI/run/ac5-$1.err" || rc=$?
  fi
  [ "$rc" != 0 ] && { grep -qxF "render: ld/.factory/project.yaml: $AI_ONEOF 7" "$AI/run/ac5-$1.err" ||
    grep -qxF "render: $AI/r/ac5/ld/.factory/project.yaml: $AI_ONEOF 7" "$AI/run/ac5-$1.err"; }
}
check "AC5 — render.py --print-home fails on every_minutes: 7 with the same message" "ai_mode print-home"
check "AC5 — render.py --claim <dir> fails on every_minutes: 7 with the same message" "ai_mode claim"

# --- AC6: a sync keeps the value --------------------------------------------------------------
AI_EVERY1="* * * * *,* * * * *,* * * * *,* * * * *,* * * * *,* * * * *,* * * * *,* * * * *,* * * * *,* * * * *,*/10 * * * *"
step5() { grep -m1 '^5\. Create the automations of `automations.yaml`' "$1"; }
check "AC6 — every_minutes: 1: the ten work triggers of automations.yaml are '* * * * *', the eleventh '*/10 * * * *' (#35)" \
  "ai_ok ac2-1 && python3 '$AI/cmp.py' triggers '$AI/r/ac2-1/squad/automations.yaml' '$AI_EVERY1'"
check "AC6 — every_minutes: 1: the foreman's step 5 still passes --trigger \"<trigger>\" from automations.yaml, unchanged" \
  "ai_ok ac2-1 && ai_ok ac2-ref && step5 '$AI/r/ac2-1/squad/bots/foreman/SOUL.md' | grep -qF -- '--trigger \"<trigger>\"' && [ \"\$(step5 '$AI/r/ac2-1/squad/bots/foreman/SOUL.md')\" = \"\$(step5 '$AI/r/ac2-ref/squad/bots/foreman/SOUL.md')\" ]"
check "AC6 — squad/apply.sh passes no --trigger" "! grep -q -- '--trigger' '$KIT/squad/apply.sh'"

# --- The fake gh of the claim -----------------------------------------------------------------
# State in $CL_STATE: first line OPEN or CLOSED, then one label per line. Every call is logged
# in $CL_LOG, one line per call (its arguments joined by spaces).
# `issue view`: sleeps $CL_SLEEP (0 by default), then exits $CL_VIEW_RC when set, else prints the
#   issue as gh does ({"labels": [{...,"name": ...}], "state": ...}).
# `issue edit ... --add-label <l>`: exits $CL_EDIT_RC when set, else appends <l> to the state.
# `issue list ... --json labels -q <jq>`: prints $CL_LIST (a JSON array) through `jq -r <jq>`.
cat > "$AI/bin/gh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${CL_LOG:-/dev/null}"
if [ "$1 $2" = "issue view" ]; then
  sleep "${CL_SLEEP:-0}"
  [ -n "${CL_VIEW_RC:-}" ] && { echo "gh: authentication required" >&2; exit "$CL_VIEW_RC"; }
  python3 - "$CL_STATE" <<'PY'
import json, sys
rows = [l.strip() for l in open(sys.argv[1]) if l.strip()]
print(json.dumps({"labels": [{"id": f"L{i}", "name": n, "description": "", "color": "ededed"}
                             for i, n in enumerate(rows[1:])], "state": rows[0]}))
PY
  exit 0
fi
if [ "$1 $2" = "issue edit" ]; then
  [ -n "${CL_EDIT_RC:-}" ] && { echo "gh: edit failed" >&2; exit "$CL_EDIT_RC"; }
  while [ $# -gt 0 ]; do
    if [ "$1" = --add-label ]; then printf '%s\n' "$2" | tr , '\n' >> "$CL_STATE"; shift; fi
    shift
  done
  echo "https://github.com/o/r/issues/7"
  exit 0
fi
if [ "$1 $2" = "issue list" ]; then
  q=""; while [ $# -gt 0 ]; do if [ "$1" = -q ]; then q="$2"; shift; fi; shift; done
  printf '%s' "$CL_LIST" | jq -r "$q"
  exit $?
fi
echo "fake gh: unexpected call: $*" >&2
exit 99
STUB
chmod +x "$AI/bin/gh"

# cl_home <dir>: a squad home with forge.py (when it exists) and a GitHub forge.json, no claim.lock.
cl_home() {
  rm -rf "$1"; mkdir -p "$1"
  [ -f "$KIT/squad/forge.py" ] && cp "$KIT/squad/forge.py" "$1/forge.py"
  cp "$KIT/squad/comments.py" "$1/comments.py"
  printf '{"type": "github", "url": "https://github.com"}\n' > "$1/forge.json"
}
CLH="$AI/home"; cl_home "$CLH"
# cl_state <case> <OPEN|CLOSED> [labels...]: a fresh state file and an empty log for the case.
cl_state() { local n="$1" s="$2"; shift 2; { echo "$s"; printf '%s\n' "$@"; } > "$AI/run/$n.state"; : > "$AI/run/$n.log"; }
# cl <case> <forge.py args...>: one claim (or any verb) with the fake gh; CL_* reach it.
cl() {
  local n="$1" rc=0; shift
  CL_STATE="$AI/run/$n.state" CL_LOG="$AI/run/$n.log" PATH="$AI/bin:$PATH" \
    python3 "${CL_HOME:-$CLH}/forge.py" "$@" > "$AI/run/$n.out" 2> "$AI/run/$n.err" < /dev/null || rc=$?
  echo "$rc" > "$AI/run/$n.rc"
}
cl_rc()     { [ "$(cat "$AI/run/$1.rc")" = "$2" ]; }
cl_edits()  { grep -c '^issue edit' "$AI/run/$1.log" || true; }
cl_calls()  { grep -c . "$AI/run/$1.log" || true; }
cl_noedit() { [ "$(cl_edits "$1")" = 0 ]; }
cl_taken()  { cl_rc "$1" 4 && cl_noedit "$1" && [ ! -s "$AI/run/$1.out" ] && grep -qxF "forge: issue-claim: #7 is not free ($2)" "$AI/run/$1.err"; }
cl_won()    { cl_rc "$1" 0 && grep -qxF 'claimed #7' "$AI/run/$1.out" && [ "$(cl_edits "$1")" = 1 ]; }
CLAIM_DEV=(issue-claim -R o/r 7 --with factory:ready-for-dev --lock factory:in-progress)

# --- AC7: the verb issue-claim ----------------------------------------------------------------
cl_state c7a OPEN factory:ready-for-dev
cl c7a "${CLAIM_DEV[@]}"
check "AC7 — free issue: issue-claim prints 'claimed #7' and exits 0" "cl_rc c7a 0 && grep -qxF 'claimed #7' '$AI/run/c7a.out'"
check "AC7 — free issue: it reads with 'gh issue view 7 -R o/r --json state,labels', then runs 'gh issue edit 7 -R o/r --add-label factory:in-progress', nothing else" \
  "cmp -s '$AI/run/c7a.log' <(printf '%s\n' 'issue view 7 -R o/r --json state,labels' 'issue edit 7 -R o/r --add-label factory:in-progress')"
check "AC7 — the lock file claim.lock is created next to forge.py, mode 0600" \
  "[ -f '$CLH/claim.lock' ] && [ \"\$(stat -c %a '$CLH/claim.lock')\" = 600 ]"
# Another process holds an exclusive flock on claim.lock for 2 s: the claim waits for it.
cl_state c7w OPEN factory:ready-for-dev
cl_wait() {
  rm -f "$AI/run/c7w.ready"
  python3 -c 'import fcntl, os, sys, time
f = open(sys.argv[1], "a"); fcntl.flock(f, fcntl.LOCK_EX); open(sys.argv[2], "w").close(); time.sleep(2)' \
    "$CLH/claim.lock" "$AI/run/c7w.ready" &
  local holder=$! i
  for i in $(seq 50); do [ -e "$AI/run/c7w.ready" ] && break; sleep 0.1; done
  local t0 t1; t0=$(date +%s%N); cl c7w "${CLAIM_DEV[@]}"; t1=$(date +%s%N)
  wait "$holder"
  echo $(( (t1 - t0) / 1000000 )) > "$AI/run/c7w.ms"
}
cl_wait
check "AC7 — the claim waits for an exclusive fcntl.flock on claim.lock held by another process" \
  "cl_rc c7w 0 && [ \$(cat '$AI/run/c7w.ms') -ge 1500 ]"
# Not free: the first reason that applies, exit 4, no edit, nothing on stdout.
cl_state c7closed CLOSED factory:ready-for-dev
cl c7closed "${CLAIM_DEV[@]}"
check "AC7 — closed issue: exit 4, 'forge: issue-claim: #7 is not free (closed)', only the read" "cl_taken c7closed closed && [ \"\$(cl_calls c7closed)\" = 1 ]"
cl_state c7closed2 CLOSED factory:in-progress
cl c7closed2 "${CLAIM_DEV[@]}"
check "AC7 — closed comes first: a closed, locked issue without the --with label is 'closed'" "cl_taken c7closed2 closed"
cl_state c7miss OPEN factory:intake
cl c7miss "${CLAIM_DEV[@]}"
check "AC7 — missing --with label: exit 4, '(missing factory:ready-for-dev)'" "cl_taken c7miss 'missing factory:ready-for-dev'"
cl_state c7miss2 OPEN a
cl c7miss2 issue-claim -R o/r 7 --with a,b,c --lock factory:in-progress
check "AC7 — --with requires every label: with a,b,c on an issue with a only, '(missing b)'" "cl_taken c7miss2 'missing b'"
cl_state c7any OPEN factory:needs-human factory:in-progress
cl c7any issue-claim -R o/r 7 --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress
check "AC7 — no --any label: '(none of human:go,human:no-go)', before the lock" "cl_taken c7any 'none of human:go,human:no-go'"
cl_state c7has OPEN x a b factory:in-progress
cl c7has issue-claim -R o/r 7 --with x --without b,a --lock factory:in-progress
check "AC7 — --without: the first label present in the order given, '(has b)', before the lock" "cl_taken c7has 'has b'"
cl_state c7lock OPEN factory:ready-for-dev factory:in-progress
cl c7lock "${CLAIM_DEV[@]}"
check "AC7 — locked issue: exit 4, '(locked by factory:in-progress)'" "cl_taken c7lock 'locked by factory:in-progress'"
cl_state c7lock2 OPEN x mine
cl c7lock2 issue-claim -R o/r 7 --with x --lock mine
check "AC7 — the lock label is the --lock value: '(locked by mine)'" "cl_taken c7lock2 'locked by mine'"
cl_state c7free OPEN x human:no-go
cl c7free issue-claim -R o/r 7 --with x --any human:go,human:no-go --without y,z --lock l
check "AC7 — free with --any and --without satisfied: exit 0, one edit adding the --lock label" \
  "cl_won c7free && grep -qxF 'issue edit 7 -R o/r --add-label l' '$AI/run/c7free.log'"
# Forge failures: exit 1 whatever gh returned.
for code in 1 4 8; do
  cl_state "c7rd$code" OPEN factory:ready-for-dev
  CL_VIEW_RC=$code cl "c7rd$code" "${CLAIM_DEV[@]}"
  check "AC7 — the read fails with gh exit $code: exit 1, no gh issue edit" "cl_rc c7rd$code 1 && cl_noedit c7rd$code"
  cl_state "c7ed$code" OPEN factory:ready-for-dev
  CL_EDIT_RC=$code cl "c7ed$code" "${CLAIM_DEV[@]}"
  check "AC7 — the edit fails with gh exit $code: exit 1, no 'claimed #7'" "cl_rc c7ed$code 1 && ! grep -q 'claimed' '$AI/run/c7ed$code.out'"
done
# Usage and config errors: 2 and 3, no gh call.
cl_usage() { local n="$1"; shift; cl_state "$n" OPEN factory:ready-for-dev; cl "$n" "$@"; }
cl_usage c7u1 issue-claim -R o/r 7 --with factory:ready-for-dev
cl_usage c7u2 issue-claim -R o/r 07 --with factory:ready-for-dev --lock factory:in-progress
cl_usage c7u3 issue-claim -R o/r 7 --with 'bad label' --lock factory:in-progress
cl_usage c7u4 issue-claim -R o/r 7 --with factory:ready-for-dev --lock a,b
cl_usage c7u5 issue-claim -R o/r 7 --with factory:ready-for-dev --without 'x y' --lock factory:in-progress
cl_usage c7u6 issue-claim -R o/r 7 --lock factory:in-progress
cl_usage c7u7 issue-claim -R o/r 7 --with factory:ready-for-dev --lock factory:in-progress --bogus x
cl_usage c7u8 issue-claim -R o/r --with factory:ready-for-dev --lock factory:in-progress
cl_usage c7u9 issue-claim -R o/r 7 --with factory:ready-for-dev --any , --lock factory:in-progress
cl_usage2() { cl_rc "$1" 2 && [ "$(cl_calls "$1")" = 0 ] && grep -q '^forge: ' "$AI/run/$1.err" && ! grep -q 'unknown verb' "$AI/run/$1.err" && ! grep -q 'unexpected argument .--without' "$AI/run/$1.err"; }
check "AC7 — usage: --lock missing → exit 2, no gh call" "cl_usage2 c7u1"
check "AC7 — usage: <n> '07' → exit 2, no gh call" "cl_usage2 c7u2"
check "AC7 — usage: a --with label with a space → exit 2, no gh call" "cl_usage2 c7u3"
check "AC7 — usage: --lock is one label, 'a,b' → exit 2, no gh call" "cl_usage2 c7u4"
check "AC7 — usage: a --without label with a space → exit 2, no gh call" "cl_usage2 c7u5"
check "AC7 — usage: --with missing → exit 2, no gh call" "cl_usage2 c7u6"
check "AC7 — usage: an unknown option → exit 2, no gh call" "cl_usage2 c7u7"
check "AC7 — usage: <n> missing → exit 2, no gh call" "cl_usage2 c7u8"
check "AC7 — usage: --any ',' → exit 2, no gh call" "cl_usage2 c7u9"
cl_home "$AI/nocfg"; rm -f "$AI/nocfg/forge.json"
cl_state c7cfg OPEN factory:ready-for-dev
CL_HOME="$AI/nocfg" cl c7cfg "${CLAIM_DEV[@]}"
check "AC7 — config: no forge.json → exit 3, no gh call" "cl_rc c7cfg 3 && [ \"\$(cl_calls c7cfg)\" = 0 ]"
cat > "$AI/doc.py" <<'PY'
import ast, re, sys
doc = " ".join(ast.get_docstring(ast.parse(open(sys.argv[1], encoding="utf-8").read())).split())
sents = re.split(r"(?<=[.!?])\s+", doc)
def sent(*words):
    for s in sents:
        if all(re.search(w, s, re.I) for w in words):
            return s
    raise AssertionError(f"no sentence of the docstring with {words}")
what = sys.argv[2]
if what == "verb":
    assert "issue-claim -R <repo> <n> --with <labels> [--any <labels>] [--without <labels>] --lock <label>" in doc
elif what == "every":
    sent(r"issue-claim", r"\bevery\b", r"issue-next", r"\bany\b")
elif what == "four":
    sent(r"\b4\b", r"not free")
elif what == "one":
    sent(r"issue-claim", r"never pass", r"\b1\b")
PY
check "AC7 — docstring lists 'issue-claim -R <repo> <n> --with <labels> [--any <labels>] [--without <labels>] --lock <label>'" "python3 '$AI/doc.py' '$KIT/squad/forge.py' verb"
check "AC7 — docstring: issue-claim --with requires every label, unlike issue-next whose search matches any" "python3 '$AI/doc.py' '$KIT/squad/forge.py' every"
check "AC7 — docstring: exit 4 means 'not free'" "python3 '$AI/doc.py' '$KIT/squad/forge.py' four"
check "AC7 — docstring: issue-claim never passes the forge's exit code through, a failed read or edit exits 1" "python3 '$AI/doc.py' '$KIT/squad/forge.py' one"

# --- AC8: two runs, one issue: exactly one wins -----------------------------------------------
# cl_race <case> <args...>: two claims started at the same time from the same home, against one
# state file and one log (issue view sleeps 1 s). Results in <case>-a and <case>-b.
cl_race() {
  local n="$1"; shift
  local st="$AI/run/$n.state" lg="$AI/run/$n.log" p1 p2 r1=0 r2=0
  CL_SLEEP=1 CL_STATE="$st" CL_LOG="$lg" PATH="$AI/bin:$PATH" python3 "$CLH/forge.py" "$@" \
    > "$AI/run/$n-a.out" 2> "$AI/run/$n-a.err" < /dev/null & p1=$!
  CL_SLEEP=1 CL_STATE="$st" CL_LOG="$lg" PATH="$AI/bin:$PATH" python3 "$CLH/forge.py" "$@" \
    > "$AI/run/$n-b.out" 2> "$AI/run/$n-b.err" < /dev/null & p2=$!
  wait "$p1" || r1=$?; wait "$p2" || r2=$?
  echo "$r1" > "$AI/run/$n-a.rc"; echo "$r2" > "$AI/run/$n-b.rc"
}
# cl_one_wins <case> [reason of the loser]: one exits 0 with 'claimed #7', the other 4 (with the
# reason when given), and the log holds exactly one issue edit.
cl_one_wins() {
  local n="$1" a b
  a=$(cat "$AI/run/$n-a.rc"); b=$(cat "$AI/run/$n-b.rc")
  [ "$(cl_edits "$n")" = 1 ] || return 1
  if [ "$a" = 0 ] && [ "$b" = 4 ]; then w=a; l=b; elif [ "$a" = 4 ] && [ "$b" = 0 ]; then w=b; l=a; else return 1; fi
  grep -qxF 'claimed #7' "$AI/run/$n-$w.out" || return 1
  [ -z "${2:-}" ] || grep -qxF "forge: issue-claim: #7 is not free ($2)" "$AI/run/$n-$l.err"
}
cl_state c8 OPEN factory:ready-for-dev
cl_race c8 "${CLAIM_DEV[@]}"
check "AC8 — two concurrent claims of a free issue: one exits 0, the other 4 'locked by factory:in-progress', one gh issue edit" \
  "cl_one_wins c8 'locked by factory:in-progress'"
cl_state c8b OPEN factory:ready-for-dev factory:in-progress
CL_SLEEP=1 cl c8b "${CLAIM_DEV[@]}"
check "AC8 — an issue already locked: the claim exits 4 and logs no edit" "cl_taken c8b 'locked by factory:in-progress'"

# --- AC9: a forge failure is never "taken" ----------------------------------------------------
cl_state c9a OPEN factory:ready-for-dev
CL_VIEW_RC=4 cl c9a "${CLAIM_DEV[@]}"
check "AC9 — gh exits 4 on issue view (auth required): the claim exits 1, not 4, no edit, no 'claimed #7'" \
  "cl_rc c9a 1 && cl_noedit c9a && ! grep -q 'claimed #7' '$AI/run/c9a.out'"
cl_state c9b OPEN factory:ready-for-dev
CL_EDIT_RC=4 cl c9b "${CLAIM_DEV[@]}"
check "AC9 — free issue, gh exits 4 on issue edit: the claim exits 1, not 4, no 'claimed #7'" \
  "cl_rc c9b 1 && [ \"\$(cl_edits c9b)\" = 1 ] && ! grep -q 'claimed #7' '$AI/run/c9b.out'"

# --- AC10: relay is guarded the same way ------------------------------------------------------
CLAIM_RELAY=(issue-claim -R o/r 7 --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress)
cl_state c10 OPEN factory:needs-human human:go
cl_race c10 "${CLAIM_RELAY[@]}"
check "AC10 — needs-human + human:go, two concurrent relay claims: one exits 0, the other 4, one edit" "cl_one_wins c10"
cl_state c10b OPEN factory:needs-human
cl c10b "${CLAIM_RELAY[@]}"
check "AC10 — needs-human only: exit 4 '(none of human:go,human:no-go)', no edit" "cl_taken c10b 'none of human:go,human:no-go'"
cl_state c10c OPEN factory:needs-human human:no-go factory:in-progress
cl c10c "${CLAIM_RELAY[@]}"
check "AC10 — needs-human + human:no-go + in-progress: exit 4, no edit" "cl_taken c10c 'locked by factory:in-progress'"
cl_state c10d CLOSED factory:needs-human human:go
cl c10d "${CLAIM_RELAY[@]}"
check "AC10 — a closed issue: exit 4 '(closed)', no edit" "cl_taken c10d closed"

# --- AC11: a triaged feedback issue is not free -----------------------------------------------
CLAIM_FB=(issue-claim -R o/r 7 --with support --without support:triaged --lock factory:in-progress)
cl_state c11a OPEN support support:triaged
cl c11a "${CLAIM_FB[@]}"
check "AC11 — support + support:triaged: exit 4 '(has support:triaged)', no edit" "cl_taken c11a 'has support:triaged'"
cl_state c11b OPEN support
cl c11b "${CLAIM_FB[@]}"
check "AC11 — support only: exit 0, one edit" "cl_won c11b"

# --- AC12: relay's precheck skips a locked issue ----------------------------------------------
AI_TWO_ONE='[{"labels":[{"name":"factory:needs-human"},{"name":"human:go"},{"name":"factory:in-progress"}]},{"labels":[{"name":"factory:needs-human"},{"name":"human:go"}]}]'
AI_TWO_LOCK='[{"labels":[{"name":"factory:needs-human"},{"name":"human:go"},{"name":"factory:in-progress"}]},{"labels":[{"name":"factory:in-progress"},{"name":"factory:needs-human"},{"name":"human:go"}]}]'
COUNT_RELAY=(issue-count -R o/r --with factory:needs-human --any human:go,human:no-go)
cl_state c12a OPEN; CL_LIST="$AI_TWO_ONE" cl c12a "${COUNT_RELAY[@]}" --without factory:in-progress
cl_state c12b OPEN; CL_LIST="$AI_TWO_LOCK" cl c12b "${COUNT_RELAY[@]}" --without factory:in-progress
cl_state c12c OPEN; CL_LIST="$AI_TWO_ONE" cl c12c "${COUNT_RELAY[@]}"
check "AC12 — issue-count --without factory:in-progress: one of two needs-human + human:go issues locked → prints 1" \
  "cl_rc c12a 0 && [ \"\$(cat '$AI/run/c12a.out')\" = 1 ]"
check "AC12 — issue-count --without factory:in-progress: both locked → prints 0" "cl_rc c12b 0 && [ \"\$(cat '$AI/run/c12b.out')\" = 0 ]"
check "AC12 — issue-count --without: one gh issue list --label call, no --search" \
  "grep -q '^issue list -R o/r --state open --label factory:needs-human --json labels -q ' '$AI/run/c12a.log' && [ \"\$(cl_calls c12a)\" = 1 ] && ! grep -q -- '--search' '$AI/run/c12a.log'"
check "AC12 — issue-count without --without: argv unchanged, counts 2" \
  "cmp -s '$AI/run/c12c.log' <(printf '%s\n' 'issue list -R o/r --state open --label factory:needs-human --json labels -q [.[] | select(any(.labels[]; .name == \"human:go\" or .name == \"human:no-go\"))] | length') && [ \"\$(cat '$AI/run/c12c.out')\" = 2 ]"
cl_state c12u OPEN; cl c12u "${COUNT_RELAY[@]}" --without 'a b'
check "AC12 — issue-count --without 'a b' → exit 2, no gh call" "cl_usage2 c12u"
check "AC12 — the rendered Relay precheck is 'python3 <home>/forge.py issue-count … --without factory:in-progress,factory:human-owned | grep -qv '^0\$'' (#71 AC3)" \
  "[ \"\$(yq -r '.automations[] | select(.name == \"Relay human decisions\") | .precheck' '$TMP/out/automations.yaml')\" = \"python3 $TMP/out/forge.py issue-count -R $AI_R --with factory:needs-human --any human:go,human:no-go --without factory:in-progress,factory:human-owned | grep -qv '^0\$'\" ]"

# --- AC13-AC17: the rendered instructions -----------------------------------------------------
# The example with support_label: feedback, rendered to an absolute --out (the SOULs name its forge.py).
mkdir -p "$AI/r/fb/ld"; cp -R "$KIT/examples/la-douloureuse/.factory" "$AI/r/fb/ld/"
sed -i 's/^support_label: .*/support_label: feedback/' "$AI/r/fb/ld/.factory/project.yaml"
python3 "$KIT/squad/render.py" --project "$AI/r/fb/ld" --out "$AI/r/fb/squad" --clone "$AI_CLONE" --kit "$AI_KITP" > /dev/null 2>&1 || true
cat > "$AI/soul.py" <<'PY'
import pathlib, re, sys
out, repo, what = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
F = f"python3 {out}/forge.py "
SHARED = "## Rules shared by the whole squad"

def norm(s):
    return " ".join(s.split())

def soul(bot):
    return (out / "bots" / bot / "SOUL.md").read_text(encoding="utf-8")

def own(bot):
    return soul(bot).split(SHARED, 1)[0]

def item(text, start):
    """The list item whose first line matches the regex start, with its indented continuation."""
    lines = text.split("\n")
    for i, l in enumerate(lines):
        if re.match(start, l):
            got = [l]
            for m in lines[i + 1:]:
                if m.strip() and m[0] in " \t":
                    got.append(m)
                else:
                    break
            return norm("\n".join(got))
    raise AssertionError(f"no item {start!r}")

def para(text, phrase):
    for p in re.split(r"\n\s*\n", text):
        if phrase in norm(p):
            return norm(p)
    raise AssertionError(f"no paragraph with {phrase!r}")

def between(text, a, b):
    i = text.index(a)
    j = text.index(b, i)
    return norm(text[i:j])

def label_cmds(t):
    """Every issue-labels command: (remove list, add list)."""
    cmds = []
    for m in re.finditer(r"issue-labels -R \S+ \S+((?: --(?:remove|add) [^\s`'\"]+)+)", t):
        opts = dict(re.findall(r"--(remove|add) ([^\s`'\"]+)", m.group(1)))
        cmds.append((opts.get("remove", "").split(","), opts.get("add", "").split(",")))
    return cmds

ROLES = sorted(p.parent.name for p in out.glob("bots/*/SOUL.md") if p.parent.name != "foreman")
CLAIM = re.compile(re.escape(F + f"issue-claim -R {repo} <n> --with ") + r"<[^>,]+>" + re.escape(" --without factory:blocked,factory:needs-human --lock factory:in-progress"))

if what == "step2":
    # #41 AC23 adds a first step (issue-taken) before the protocol's step 1: the claim step is
    # the numbered step holding issue-claim, and it sends back to the step that takes the oldest.
    for bot in ROLES:
        sh = soul(bot).split(SHARED, 1)[1]
        proto = sh[sh.index("**The issue protocol**"):sh.index("Every label change")]
        steps = {int(m.group(1)): item(proto, rf"{m.group(1)}\. ") for m in re.finditer(r"(?m)^(\d+)\. ", proto)}
        claim = [k for k, v in steps.items() if CLAIM.search(v)]
        assert claim, f"{bot}: no protocol step claims with issue-claim and one input label"
        s = steps[claim[0]]
        oldest = [k for k, v in steps.items() if "the oldest one with your input label" in v]
        assert oldest and oldest[0] == claim[0] - 1, f"{bot}: the claim step does not follow the step that takes the oldest"
        assert re.search(r"exits? (with )?(code )?4", s), f"{bot}: no exit 4 in the claim step"
        assert re.search(rf"step {oldest[0]}\b", s, re.I) and re.search(r"no comment", s, re.I) and re.search(r"no label change", s, re.I), \
            f"{bot}: the claim step does not send back to step {oldest[0]} or end with no comment and no label change"
elif what == "noadd":
    files = [out / "FLOW.md", out / "automations.yaml"] + sorted(out.glob("bots/*/SOUL.md"))
    for f in files:
        for rem, add in label_cmds(f.read_text(encoding="utf-8")):
            assert "factory:in-progress" not in add, f"{f}: issue-labels --add factory:in-progress"
elif what == "noadd-control":
    t = "Lock it: `python3 h/forge.py issue-labels -R o/r <n> --add factory:in-progress`."
    assert any("factory:in-progress" in add for _, add in label_cmds(t))
elif what == "gk-claim":
    s = between(own("gatekeeper"), "**Input 2", "**My escalations**")
    m = re.search(re.escape(F + f"issue-claim -R {repo} ") + r"<\w+>" + re.escape(" --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress"), s)
    assert m, "no relay claim in Input 2"
    assert m.start() < s.index("factory:next="), "the claim does not come before the marker is read"
    assert re.search(r"exits? (with )?(code )?4", s) and re.search(r"skip", s, re.I), "exit 4 → skip not said"
elif what == "gk-go":
    b = item(own("gatekeeper"), r"- `human:go`")
    cmds = [c for c in label_cmds(b) if "factory:needs-human" in c[0]]
    # One lock-release command, plus at most one #36 unblock command (it also removes
    # factory:blocked, and maybe factory:in-progress); no other.
    UNBLOCK = ({"factory:needs-human", "human:go", "factory:blocked"},
               {"factory:needs-human", "human:go", "factory:blocked", "factory:in-progress"})
    go = [c for c in cmds if c[0] == ["factory:needs-human", "human:go", "factory:in-progress"]]
    unblock = [c for c in cmds if len(c[0]) == len(set(c[0])) and set(c[0]) in UNBLOCK]
    assert len(go) == 1, f"{len(go)} issue-labels --remove factory:needs-human,human:go,factory:in-progress on go: {cmds}"
    assert len(unblock) <= 1, f"{len(unblock)} unblock commands on go: {cmds}"
    assert len(cmds) == len(go) + len(unblock), f"other issue-labels commands on go: {cmds}"
    for rem, add in cmds:
        assert add != [""], f"no --add of the next label: {rem}"
elif what == "gk-nogo":
    b = item(own("gatekeeper"), r"- `human:no-go`")
    want = f"issue-labels -R {repo} "
    cmds = [c for c in label_cmds(b) if c[0] == ["factory:needs-human", "human:no-go", "factory:in-progress"]]
    assert cmds, "no --remove factory:needs-human,human:no-go,factory:in-progress"
    i = b.index("--remove factory:needs-human,human:no-go,factory:in-progress")
    assert i < b.index(F + f"issue-close -R {repo} <t>"), "the lock is removed after the close"
elif what.startswith("disc-claim:"):
    sup = what.split(":", 1)[1]
    o = own("discovery")
    claim = F + f"issue-claim -R {repo} <n> --with {sup} --without {sup}:triaged --lock factory:in-progress"
    assert claim in norm(o), "no discovery claim"
    head = norm(o.split("2. **Group**", 1)[0])
    assert claim in head, "the claim does not come before the feedback issues are grouped"
    i = head.index(claim)
    assert re.search(r"exits? (with )?(code )?4", head) and re.search(r"skip", head, re.I), "exit 4 → skip not said"
elif what.startswith("disc-release:"):
    sup = what.split(":", 1)[1]
    o = own("discovery")
    def releases(t):
        return any("factory:in-progress" in r and f"{sup}:triaged" in a for r, a in label_cmds(t))
    assert releases(item(o, r"5\. ")), "step 5: no issue-labels removing the lock and adding triaged"
    p = para(o, "cannot understand or confirm")
    assert releases(p), "cannot-understand path: no issue-labels removing the lock and adding triaged"
    m = re.search(r"issue-labels[^`]*--remove[^`]*factory:in-progress[^`]*|issue-labels[^`]*--add[^`]*triaged[^`]*--remove[^`]*factory:in-progress[^`]*", p)
    assert m and m.start() < p.index("issue-close"), "the lock is not removed before issue-close"
elif what == "disc-step1":
    s = item(own("discovery"), r"1\. ")
    assert re.search(r"`factory:`[^.]*without the `feedback` label", s), f"step 1: {s}"
    assert "support" not in s, "step 1 names support"
elif what == "disc-step5":
    s = item(own("discovery"), r"5\. ")
    assert re.search(r"(without|never|not)[^.]{0,120}`feedback`(?!:)", s), f"step 5: {s}"
    assert "support" not in s, "step 5 names support"
elif what.startswith("topic:"):
    bot = what.split(":", 1)[1]
    t = norm(own(bot))
    want = "A topic is an issue with at least one `factory:` label and without the `feedback` label"
    assert want in t, f"{bot}: topic definition"
    sent = t[t.index(want):].split(". ", 1)[0]
    assert "support" not in sent
elif what == "flow":
    r5 = item((out / "FLOW.md").read_text(encoding="utf-8"), r"5\. ")
    assert "forge.py issue-claim" in r5 and "factory:in-progress" in r5, r5
else:
    raise SystemExit(f"unknown {what}")
PY
ai_soul() { python3 "$AI/soul.py" "$1" "$AI_R" "$2"; }
AI_OUT="$TMP/out"; AI_FB="$AI/r/fb/squad"
check "AC13 — every rendered role SOUL: the claim step (step 2, or the next one after #41's first step) claims with 'forge.py issue-claim -R <repo> <n> --with <one input label> --without factory:blocked,factory:needs-human --lock factory:in-progress'; exit 4 → back to the step that takes the oldest, else end with no comment and no label change" "ai_soul '$AI_OUT' step2"
check "AC13 — no issue-labels command in a rendered SOUL, FLOW.md or automations.yaml adds factory:in-progress" "ai_soul '$AI_OUT' noadd"
check "AC13 — control: the scan catches 'issue-labels … --add factory:in-progress'" "ai_soul '$AI_OUT' noadd-control"
check "AC14 — gatekeeper Input 2 claims with 'issue-claim … --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress' before reading the marker; exit 4 → skip" "ai_soul '$AI_OUT' gk-claim"
check "AC14 — gatekeeper human:go: one issue-labels removes factory:needs-human,human:go,factory:in-progress and adds the next label; the only other one allowed is #36's unblock (… factory:blocked, maybe factory:in-progress, --add)" "ai_soul '$AI_OUT' gk-go"
check "AC14 — gatekeeper human:no-go: removes factory:needs-human,human:no-go,factory:in-progress before issue-close" "ai_soul '$AI_OUT' gk-nogo"
check "AC15 — discovery claims each feedback issue with 'issue-claim … --with support --without support:triaged --lock factory:in-progress' before reading; exit 4 → skip" "ai_soul '$AI_OUT' disc-claim:support"
check "AC15 — discovery removes factory:in-progress in the issue-labels that adds support:triaged (step 5 and 'cannot understand', before issue-close)" "ai_soul '$AI_OUT' disc-release:support"
check "AC15 — support_label: feedback: the discovery claim uses --with feedback --without feedback:triaged" "ai_soul '$AI_FB' disc-claim:feedback && ai_soul '$AI_FB' disc-release:feedback"
check "AC16 — support_label: feedback: discovery step 1, open opportunities have a factory: label and not the feedback label (no 'support')" "ai_soul '$AI_FB' disc-step1"
check "AC16 — support_label: feedback: discovery step 5 handles a duplicate only against an issue without the feedback label (no 'support')" "ai_soul '$AI_FB' disc-step5"
check "AC16 — support_label: feedback: gatekeeper, 'A topic is an issue with at least one \`factory:\` label and without the \`feedback\` label'" "ai_soul '$AI_FB' topic:gatekeeper"
check "AC16 — support_label: feedback: release step 6, the same topic definition" "ai_soul '$AI_FB' topic:release"
check "AC17 — rule 5 of the rendered FLOW.md names forge.py issue-claim as the way to take the factory:in-progress lock" "ai_soul '$AI_OUT' flow"

# --- AC18-AC20: docs and template -------------------------------------------------------------
cat > "$AI/docs.py" <<'PY'
import re, sys
what, path = sys.argv[1], sys.argv[2]
text = open(path, encoding="utf-8").read()
def norm(s):
    return " ".join(s.split())
VALUES = "1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30"
if what == "template":
    lines = text.split("\n")
    i = next(i for i, l in enumerate(lines) if re.fullmatch(r"#\s*schedule:.*", l) and l.startswith("# schedule:"))
    assert re.match(r"#   every_minutes: 3\b", lines[i + 1]), lines[i + 1]
    s, e = i, i + 1
    while s > 0 and lines[s - 1].lstrip().startswith("#"):
        s -= 1
    while e + 1 < len(lines) and lines[e + 1].lstrip().startswith("#"):
        e += 1
    block = norm("\n".join(lines[s:e + 1]))
    assert VALUES in block and "60" in block, "allowed values"
    assert re.search(r"relay[^.]*\b2\b", block, re.I), "Relay default 2"
    assert re.search(r"triage[^.]*\b10\b", block, re.I), "Triage default 10"
    assert re.search(r"absent|default", block, re.I), "defaults when absent"
elif what == "config":
    row = next((l for l in text.split("\n") if l.startswith("| `schedule.every_minutes` |")), None)
    assert row, "no schedule.every_minutes row"
    r = norm(row)
    for w in (r"optional", r"absent", r"\b3\b", r"Relay human decisions", r"\b2\b", r"Triage feedback", r"\b10\b",
              r"(all|every) ten", r"stops the render", r"next (\*\*)?sync", r"600", r"\bgh\b", r"token", r"shared|share"):
        assert re.search(w, r, re.I), f"missing {w!r}"
    assert VALUES in r and "60" in r, "allowed values"
elif what == "bots":
    sents = re.split(r"(?<=[.!?])\s+", norm(text))
    found = [s for s in sents if re.search(r"[Cc]hecked every \d+ minutes", s)]
    assert found, "no 'checked every N minutes'"
    for s in found:
        assert "by default" in s and re.search(r"\]\([^)]*configuration\.md", s), f"sentence: {s}"
elif what == "squad":
    m = re.search(r"^- \*\*One issue at a time\.\*\*.*?(?=^- |^\s*$|\Z)", text, re.M | re.S)
    assert m, "bullet not found"
    b = norm(m.group(0))
    assert "forge.py issue-claim" in b and re.search(r"refuse", b, re.I) and re.search(r"already taken", b, re.I), b
PY
check "AC18 — template: a commented '# schedule:' / '#   every_minutes: 3' block with the allowed values and the defaults (3, Relay 2, Triage 10)" \
  "python3 '$AI/docs.py' template '$KIT/templates/.factory/project.yaml'"
check "AC18 — template: the key stays commented, so the template renders with the key absent" \
  "[ \"\$(yq -r '.schedule' '$KIT/templates/.factory/project.yaml')\" = null ] && ai_ok ac1-template-1"
check "AC19 — docs/configuration.md: a schedule.every_minutes row (optional, defaults 3/2/10, all ten, values, stops the render, next sync, ~600 calls/h, shared gh token)" \
  "python3 '$AI/docs.py' config '$KIT/docs/configuration.md'"
for f in "$KIT"/docs/bots/*.md; do
  if grep -qi 'checked every [0-9]* minutes' "$f"; then
    check "AC20 — docs/bots/$(basename "$f"): every 'checked every N minutes' says 'by default' and links configuration.md" "python3 '$AI/docs.py' bots '$f'"
  fi
done
check "AC20 — docs/bots: the nine bot pages that had a 'checked every N minutes' still have one" \
  "[ \"\$(grep -li 'checked every [0-9]* minutes' '$KIT'/docs/bots/*.md | wc -l)\" -ge 9 ]"
check "AC20 — docs/squad.md 'One issue at a time': the lock is taken with forge.py issue-claim, which refuses an issue already taken" \
  "python3 '$AI/docs.py' squad '$KIT/docs/squad.md'"
