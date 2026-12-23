# Acceptance tests for #41: the precheck locks the topic before the bot starts (forge.py
# issue-take), and the bot asks for the topic taken for it (forge.py issue-taken). Sourced by
# tests/test.sh after tests/automation_interval.sh. Uses KIT, TMP, check/ok/ko and the rendered
# example project in $TMP/out. Spec: specs/41-lock-before-start.md; AC numbers are its criteria.
# No network: every forge call goes to the stateful fake `gh` of
# tests/fixtures/lock-before-start/gh.py, first in PATH, one state folder per case.

echo "Lock the topic before the bot starts (#41)"
LB="$TMP/lb"; mkdir -p "$LB/bin" "$LB/run"
LB_FX="$KIT/tests/fixtures/lock-before-start"
LB_R=yoanbernabeu/la-douloureuse
LB_OUT="$TMP/out"
LB_F="python3 $LB_OUT/forge.py"
RFD=factory:ready-for-dev; IP=factory:in-progress; BL=factory:blocked; HOW=factory:human-owned
RS=factory:ready-for-spec; SC=factory:spec-changes; SKEY="$RS,$SC"
printf '#!/usr/bin/env bash\nexec python3 %q "$@"\n' "$LB_FX/gh.py" > "$LB/bin/gh"; chmod +x "$LB/bin/gh"

# --- Helpers ----------------------------------------------------------------------------------
cat > "$LB/lb.py" <<'PY'
import json, os, sys
op = sys.argv[1]
if op == "set":
    # set <file> <n> <OPEN|CLOSED> [labels...]: put the issue in issues.json or list.json
    f, n, state, labels = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5:]
    data = json.load(open(f))
    if f.endswith("issues.json"):
        data[n] = {"state": state, "labels": labels}
    else:
        data = [i for i in data if str(i["number"]) != n] + [{"number": int(n), "state": state, "labels": labels}]
    json.dump(data, open(f, "w"))
elif op == "sync":
    # sync <dir>: the list view becomes the state file (no lag)
    d = sys.argv[2]
    s = json.load(open(os.path.join(d, "issues.json")))
    json.dump([{"number": int(n), "state": i["state"], "labels": i["labels"]} for n, i in s.items()],
              open(os.path.join(d, "list.json"), "w"))
elif op == "qis":
    # qis <taken.json> <json>: the queue is exactly this object (JSON integers, list order)
    got = json.load(open(sys.argv[2]))
    want = json.loads(sys.argv[3])
    assert got == want, f"{got} != {want}"
    for v in got.values():
        assert all(type(x) is int for x in v), f"not JSON integers: {v}"
elif op == "labels":
    # labels <issues.json> <n> [labels...]: the issue carries exactly these labels (any order)
    got = json.load(open(sys.argv[2]))[sys.argv[3]]["labels"]
    assert sorted(got) == sorted(sys.argv[4:]), got
elif op == "doc":
    import ast, re
    doc = " ".join(ast.get_docstring(ast.parse(open(sys.argv[2], encoding="utf-8").read())).split())
    what = sys.argv[3]
    sents = re.split(r"(?<=[.!?])\s+", doc)
    def sent(*words):
        assert any(all(re.search(w, s, re.I) for w in words) for s in sents), f"no sentence with {words}"
    if what == "take-verb":
        assert "issue-take -R <repo> --any <labels> [--without <labels>] --lock <label>" in doc
    elif what == "take-does":
        sent(r"issue-take\b(?!n)", r"oldest", r"\block")
    elif what == "take-four":
        sent(r"issue-take\b(?!n)", r"\b4\b", r"no free issue")
    elif what == "taken-verb":
        assert "issue-taken -R <repo> --any <labels> [--without <labels>] --lock <label>" in doc
else:
    raise SystemExit(f"unknown {op}")
PY

# lb_case <case>: a fresh folder $LB/run/<case> with a home (forge.py when it exists, a GitHub
# forge.json), an empty state file, an empty list view and an empty log.
lb_case() {
  local d="$LB/run/$1"; rm -rf "$d"; mkdir -p "$d/home"
  [ -f "$KIT/squad/forge.py" ] && cp "$KIT/squad/forge.py" "$d/home/forge.py"
  printf '{"type": "github", "url": "https://github.com"}\n' > "$d/home/forge.json"
  echo '{}' > "$d/issues.json"; echo '[]' > "$d/list.json"; : > "$d/log"
}
lb_d() { echo "$LB/run/$1"; }
# lb_issue <case> <n> <OPEN|CLOSED> [labels...]: in the state file and in the list view.
lb_issue() { local d; d=$(lb_d "$1"); python3 "$LB/lb.py" set "$d/issues.json" "${@:2}"; python3 "$LB/lb.py" set "$d/list.json" "${@:2}"; }
lb_state() { python3 "$LB/lb.py" set "$(lb_d "$1")/issues.json" "${@:2}"; }   # state only (the list view lags)
lb_list()  { python3 "$LB/lb.py" set "$(lb_d "$1")/list.json" "${@:2}"; }     # list view only
lb_sync()  { python3 "$LB/lb.py" sync "$(lb_d "$1")"; }
lb_set()   { local d; d=$(lb_d "$1"); printf '%s\n' "${@:3}" > "$d/$2"; }      # a switch of the fake gh
lb_queue() { local q; q="$(lb_d "$1")/home/taken.json"; printf '%s\n' "$2" > "$q"; chmod 600 "$q"; }
# lb <case> <run> <forge.py args...>: one call in the case's home. Writes <run>.{out,err,rc} and
# <run>.log, the gh calls of this run only.
lb() {
  local d rc=0 n; d=$(lb_d "$1"); n=$(wc -l < "$d/log")
  LB_DIR="$d" PATH="$LB/bin:$PATH" python3 "$d/home/forge.py" "${@:3}" > "$d/$2.out" 2> "$d/$2.err" < /dev/null || rc=$?
  echo "$rc" > "$d/$2.rc"; tail -n +$((n + 1)) "$d/log" > "$d/$2.log"
}
# lb_bg <case> <run> <args...>: the same, to start in the background (no per-run log).
lb_bg() {
  local d rc=0; d=$(lb_d "$1")
  LB_DIR="$d" PATH="$LB/bin:$PATH" python3 "$d/home/forge.py" "${@:3}" > "$d/$2.out" 2> "$d/$2.err" < /dev/null || rc=$?
  echo "$rc" > "$d/$2.rc"
}
# lb_precheck <name>: the rendered precheck of that automation, as Orca would run it.
lb_precheck() { yq -r ".automations[] | select(.name == \"$1\") | .precheck" "$LB_OUT/automations.yaml"; }
# lb_pre <case> <run> <name>: that precheck with `bash -c`, the case's home in place of the
# rendered home (the precheck names {{squad_home}}/forge.py), with the fake gh.
lb_pre() {
  local d rc=0 n pre; d=$(lb_d "$1"); n=$(wc -l < "$d/log")
  pre="$(lb_precheck "$3")"; pre="${pre//"$LB_OUT/forge.py"/"$d/home/forge.py"}"
  printf '%s\n' "$pre" > "$d/$2.pre"
  LB_DIR="$d" PATH="$LB/bin:$PATH" bash -c "$pre" > "$d/$2.out" 2> "$d/$2.err" < /dev/null || rc=$?
  echo "$rc" > "$d/$2.rc"; tail -n +$((n + 1)) "$d/log" > "$d/$2.log"
}
lb_rc()     { [ "$(cat "$(lb_d "$1")/$2.rc")" = "$3" ]; }
lb_out()    { cmp -s "$(lb_d "$1")/$2.out" <(printf '%s\n' "$3"); }             # stdout is exactly this line
lb_noout()  { [ ! -s "$(lb_d "$1")/$2.out" ]; }
lb_err()    { grep -qxF -- "$3" "$(lb_d "$1")/$2.err"; }                          # stderr holds this line
lb_noerr()  { [ ! -s "$(lb_d "$1")/$2.err" ]; }
lb_log()    { local d; d=$(lb_d "$1"); cmp -s "$d/$2.log" <(printf '%s\n' "${@:3}"); }   # this run's calls, exactly
lb_nocall() { [ ! -s "$(lb_d "$1")/$2.log" ]; }
lb_edits()  { grep -c '^issue edit' "$(lb_d "$1")/${2:-log}" || true; }
lb_edits_are() { local d; d=$(lb_d "$1"); cmp -s <(grep '^issue edit' "$d/log") <(printf '%s\n' "${@:2}"); }
lb_q()      { python3 "$LB/lb.py" qis "$(lb_d "$1")/home/taken.json" "$2"; }      # the queue is exactly
lb_noq()    { [ ! -e "$(lb_d "$1")/home/taken.json" ]; }
lb_labels() { python3 "$LB/lb.py" labels "$(lb_d "$1")/issues.json" "${@:2}"; }
lb_usage()  { lb_rc "$1" "$2" 2 && lb_nocall "$1" "$2" && grep -q '^forge: ' "$(lb_d "$1")/$2.err" && ! grep -q 'unknown verb' "$(lb_d "$1")/$2.err"; }
V7="issue view 7 -R o/r --json state,labels"; V9="issue view 9 -R o/r --json state,labels"
LIST_RFD="issue list -R o/r --state open --label $RFD --limit 1000 --json number,labels"
TAKE=(issue-take -R o/r --any "$RFD" --without "$BL" --lock "$IP")
TAKEN=(issue-taken -R o/r --any "$RFD" --without "$BL" --lock "$IP")

# --- AC1-AC20: issue-take and issue-taken ----------------------------------------------------
# The verbs themselves (AC1, AC3-AC20 and the usage errors of AC2/AC12: order, re-read, failures,
# the queue, races, release, multi-tick scenarios state by state) are in the Go tests since #59
# step 1b: the issue-take and issue-taken contract tables and the rules tests of internal/cli.
# What stays: forge.py's docstring, and AC21-AC28 (the rendered prechecks, run against the fake
# gh, the instructions and the docs).
LB_FORGE="$KIT/squad/forge.py"
check "AC2 — docstring lists 'issue-take -R <repo> --any <labels> [--without <labels>] --lock <label>'" "python3 '$LB/lb.py' doc '$LB_FORGE' take-verb"
check "AC2 — docstring says what issue-take does (takes the oldest free issue and locks it)" "python3 '$LB/lb.py' doc '$LB_FORGE' take-does"
check "AC2 — docstring: for issue-take, exit 4 means 'no free issue'" "python3 '$LB/lb.py' doc '$LB_FORGE' take-four"
check "AC12 — docstring lists 'issue-taken -R <repo> --any <labels> [--without <labels>] --lock <label>'" "python3 '$LB/lb.py' doc '$LB_FORGE' taken-verb"

# --- AC21: every locking precheck takes the topic ---------------------------------------------
LB_TAKERS=("Qualify new topics|factory:intake" "Write or fix specs|$SC,$RS" "Review specs|factory:spec-review"
  "Checkpoints|factory:gate" "Write acceptance tests|factory:ready-for-tests" "Implement|$RFD"
  "Code review|factory:in-review" "Ship|factory:ready-to-release")
k=0
for t in "${LB_TAKERS[@]}"; do
  k=$((k + 1)); name="${t%%|*}"; labs="${t#*|}"; first="${labs%%,*}"; last="${labs##*,}"
  # #61 AC1 and #71 AC2, combined (decision on #61): the --without list is exactly
  # factory:blocked,factory:human-owned,factory:needs-human.
  want="$LB_F issue-take -R $LB_R --any $labs --without $BL,$HOW,factory:needs-human --lock $IP"
  check "AC21 — $name: the rendered precheck is exactly 'python3 <home>/forge.py issue-take -R <repo> --any $labs --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress' (#61, #71, no pipe)" \
    "[ \"\$(lb_precheck '$name')\" = '$want' ]"
  c="a21-$k"
  lb_case "$c-free"; lb_issue "$c-free" 6 OPEN "$first"; lb_issue "$c-free" 4 OPEN "$last"; lb_pre "$c-free" r "$name"
  check "AC21 — $name: with bash -c, exits 0 when an issue with its label is free, and locks the oldest (#4)" \
    "lb_rc $c-free r 0 && lb_edits_are $c-free 'issue edit 4 -R $LB_R --add-label $IP'"
  lb_case "$c-none"; lb_pre "$c-none" r "$name"
  lb_case "$c-busy"; lb_issue "$c-busy" 3 OPEN "$first" "$IP"; lb_issue "$c-busy" 5 OPEN "$last" "$BL"; lb_pre "$c-busy" r "$name"
  check "AC21 — $name: non-zero when no issue has its label, and when only locked or blocked ones do; no issue edit" \
    "[ -s '$(lb_d "$c-none")/r.log' ] && ! lb_rc $c-none r 0 && ! lb_rc $c-busy r 0 && [ \"\$(lb_edits $c-none)\" = 0 ] && [ \"\$(lb_edits $c-busy)\" = 0 ]"
  lb_case "$c-fail"; lb_issue "$c-fail" 4 OPEN "$last"; lb_set "$c-fail" listrc 1; lb_pre "$c-fail" r "$name"
  check "AC21 — $name: non-zero when gh fails, no issue edit" "! lb_rc $c-fail r 0 && [ \"\$(lb_edits $c-fail)\" = 0 ]"
done
LB_V09="$KIT/tests/fixtures/automations.v0.9.0.example.yaml"
# #71 AC2: the frozen v0.9.0 one, rendered home, with factory:human-owned added to its --without list.
lb_triage_want() { local p; p="$(yq -r '.automations[] | select(.name == "Triage feedback") | .precheck' "$LB_V09")"; p="${p/python3 squad\/forge.py/$LB_F}"; echo "${p/,factory:blocked | grep -q ./,factory:blocked,$HOW | grep -q .}"; }
check "AC21 — Triage feedback keeps its precheck byte for byte (the frozen v0.9.0 one, rendered home), but ',factory:human-owned' at the end of its --without list (#71)" \
  "[ -n \"\$(lb_triage_want)\" ] && [ \"\$(lb_precheck 'Triage feedback')\" = \"\$(lb_triage_want)\" ]"
check "AC21 — Relay human decisions keeps its precheck byte for byte (#40's), but ',factory:human-owned' after factory:in-progress (#71)" \
  "[ \"\$(lb_precheck 'Relay human decisions')\" = \"$LB_F issue-count -R $LB_R --with factory:needs-human --any human:go,human:no-go --without $IP,$HOW | grep -qv '^0\\\$'\" ]"
cat > "$LB/same.py" <<'PY'
import sys, yaml
a = yaml.safe_load(open(sys.argv[1]))["automations"]
b = yaml.safe_load(open(sys.argv[2]))["automations"]
# #35 AC4: an eleventh automation, "Stale locks", comes last; the first ten are checked as before.
assert len(a) == 10 and len(b) == 11, (len(a), len(b))
for x, y in zip(a, b[:10]):
    for k in ("bot", "name", "prompt", "trigger"):
        assert x[k] == y[k], (k, x[k], y[k])
assert (b[10]["bot"], b[10]["name"]) == ("gatekeeper", "Stale locks"), b[10]
PY
# #63: a failing snapshot check prints its diff just after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }
f0=$fail
check "AC21 — the first ten automations keep their bots, names, prompts, triggers and order (frozen v0.9.0 example), the eleventh is gatekeeper's Stale locks (#35)" \
  "python3 '$LB/same.py' '$LB_V09' '$LB_OUT/automations.yaml'"
snap_after "$f0" python3 "$SNAP" fields automations.v0.9.0.example.yaml "$LB_V09" "$LB_OUT/automations.yaml" bot name prompt trigger
check "AC21 — exactly nine prechecks still name factory:blocked" \
  "[ \"\$(yq -r '.automations[].precheck' '$LB_OUT/automations.yaml' | grep -c 'factory:blocked')\" = 9 ]"

# --- AC22-AC28: the text ----------------------------------------------------------------------
cat > "$LB/text.py" <<'PY'
import pathlib, re, sys
what = sys.argv[1]
def norm(s): return " ".join(s.split())
def sents(t): return re.split(r"(?<=[.!?])\s+", norm(t))
def sent(t, *words):
    for s in sents(t):
        if all(re.search(w, s) for w in words):
            return s
    raise AssertionError(f"no sentence with {words}")
TAKE = r"issue-take\b(?!n)"

if what == "header":
    # header FILE: the comment at the head of an automations.yaml
    lines = open(sys.argv[2], encoding="utf-8").read().split("\n")
    head = []
    for l in lines:
        if not l.startswith("#"):
            break
        head.append(l.lstrip("#"))
    h = "\n".join(head)
    sent(h, r"(?i)precheck", r"(?i)oldest", r"(?i)\block", r"(?i)before")
    sent(h, r"Run now", r"(?i)skip|bypass", r"(?i)precheck")
    sys.exit(0)

if what == "handfix-scan":
    # handfix-scan FILE...: no sentence says that taken.json never needs a hand edit
    bad = re.compile(r"(?i)never\s+(needs?|requires?|has to be|needs to be)\s+(a\s+|any\s+)?(hand[- ]?edit|edit(ed)?\s+by\s+hand|manual(ly)?\s+edit)|never\s+(be\s+)?edited\s+by\s+hand")
    for p in sys.argv[2:]:
        for s in sents(open(p, encoding="utf-8").read()):
            if "taken.json" in s and bad.search(s):
                raise AssertionError(f"{p}: {s}")
    sys.exit(0)

if what in ("how", "squad"):
    t = open(sys.argv[2], encoding="utf-8").read()
    if what == "how":
        p = next((x for x in re.split(r"\n\s*\n", t) if "Each bot has a scheduled automation" in norm(x)), None)
        assert p, "no 'Each bot has a scheduled automation' paragraph"
    else:
        m = re.search(r"^- \*\*One issue at a time\.\*\*.*?(?=^- |^\s*$|\Z)", t, re.M | re.S)
        assert m, "no 'One issue at a time' bullet"
        p = m.group(0)
    b = norm(p)
    for w in (r"precheck", r"oldest", r"\block", r"before", r"blocked", r"works? on (that|this|the) (issue|topic)"):
        assert re.search(w, b, re.I), f"missing {w!r}: {b}"
    if what == "squad":
        assert any("issue-claim" in s and re.search(r"(?i)by hand|Run now", s) for s in sents(b)), \
            "no sentence ties issue-claim to a run started by hand"
    sys.exit(0)

if what in ("trouble1", "trouble2"):
    t = open(sys.argv[2], encoding="utf-8").read()
    secs = re.split(r"(?m)^## ", t)
    def entry(*words):
        for s in secs:
            head = s.split("\n", 1)[0]
            if all(w in head for w in words):
                return norm(s.split("\n", 1)[1] if "\n" in s else "")
        raise AssertionError(f"no entry whose title holds {words}")
    if what == "trouble1":
        b = entry("keeps `factory:in-progress`", "no bot works on it")
        # #35 AC27: the entry no longer points to #35 for an automatic cleanup; it names the check
        # (lock_timeout_hours) instead.
        for w in (r"(?i)did not start|didn.t start|never started", r"(?i)stopped early|stops early", r"(?i)remove", r"#35|lock_timeout_hours",
                  r"taken\.json", r"Run now", r"(?i)own precheck", r"issue-taken|issue-take\b"):
            assert re.search(w, b), f"missing {w!r}"
    else:
        b = entry("`forge: issue-taken: cannot read #<n>`")
        cmd = sys.argv[3]
        assert norm(cmd) in b, "the exact hand-edit command is not in the entry"
        for w in (r"deleted", r"transferred", r"discussion", r"gh issue view <n> -R <repo>", r"\borca\b", r"(?i)wait",
                  r"taken\.json", r"(?i)by hand"):
            assert re.search(w, b), f"missing {w!r}"
    sys.exit(0)

out, repo = pathlib.Path(sys.argv[2]), sys.argv[3]
F = f"python3 {out}/forge.py "
SHARED = "## Rules shared by the whole squad"
def soul(bot): return (out / "bots" / bot / "SOUL.md").read_text(encoding="utf-8")
def own(bot): return soul(bot).split(SHARED, 1)[0]
def shared(bot):
    t = soul(bot); assert SHARED in t, f"{bot}: no shared rules"; return t.split(SHARED, 1)[1]
ROLES = sorted(p.parent.name for p in out.glob("bots/*/SOUL.md") if p.parent.name != "foreman")
assert len(ROLES) == 9, ROLES
# LB_WO: the --without list a check expects (#61 AC15 and #71 AC11, combined by the decision on
# #61: factory:blocked,factory:human-owned,factory:needs-human).
import os
WO = os.environ.get("LB_WO", "")
TAKEN_ANY = re.compile(re.escape(F + f"issue-taken -R {repo} --any ") + r"<[^>]+>" + re.escape(f" --without {WO} --lock factory:in-progress"))

def protocol(bot):
    """The numbered steps of "The issue protocol": [(number, text)], whitespace collapsed."""
    sh = shared(bot)
    i = sh.index("**The issue protocol**")
    j = sh.index("Every label change", i)
    body = sh[i + len("**The issue protocol**"):j]
    parts = re.split(r"(?m)^(\d+)\. ", body)
    return [(int(parts[k]), norm(parts[k + 1])) for k in range(1, len(parts), 2)]

def rule(bot):
    sh = shared(bot)
    i = sh.index("Every label change")
    j = sh.find("\n\n", i)
    return norm(sh[i:j if j >= 0 else len(sh)])

STEP1 = "the oldest one with your input label and **without** `factory:in-progress` **or** `factory:blocked` **or** `factory:human-owned` **or** `factory:needs-human`"
EXIT = lambda c: rf"(?i)\bexits? (with )?(code )?{c}\b|\bexit {c}\b"

if what == "first":
    for bot in ROLES:
        steps = protocol(bot)
        assert steps, f"{bot}: no steps"
        first = steps[0][1]
        assert TAKEN_ANY.search(first), f"{bot}: the first step has no issue-taken with your input labels: {first}"
        assert re.search(r"(?i)taken for you", first), f"{bot}: 'taken for you'"
        later = [n for n, s in steps[1:] if STEP1 in s]
        assert later, f"{bot}: today's step 1 is not after the new first step"
elif what == "branches":
    for bot in ROLES:
        first = protocol(bot)[0][1]
        assert re.search(EXIT(0), first) and re.search(r"(?i)already locked", first) and re.search(r"(?i)do (\*\*)?not(\*\*)? claim", first) \
            and re.search(r"Do your work", first), f"{bot}: exit 0 branch (yours, already locked, do not claim, go to Do your work)"
        assert re.search(EXIT(4), first) and re.search(r"Run now", first) and re.search(r"issue-claim", first), \
            f"{bot}: exit 4 branch (Run now, take one yourself with issue-claim)"
        assert re.search(r"(?i)only in this case", first), f"{bot}: issue-claim only in the exit-4 case"
        assert re.search(EXIT(1), first) and re.search(r"(?i)forge error", first) and re.search(r"(?i)\bstop", first) \
            and re.search(r"(?i)no label change", first) and re.search(r"(?i)quot", first), f"{bot}: exit 1 branch"
elif what == "kept":
    claim = re.compile(re.escape("Claim it, which takes the lock: `" + F + f"issue-claim -R {repo} <n> --with <the input label the issue carries> --without factory:blocked,factory:needs-human --lock factory:in-progress`. `--with` names that one label, never a list: `issue-claim` requires every label listed. If it exits 4, the issue is taken: go back to step ") + r"\d+" + re.escape(" for the next oldest one, and when there is none, end the run with no comment and no label change. Exit 1 is a forge error, not a taken issue: say so and stop."))
    hand = "Hand over **in one command**, which also removes the lock: `" + F + f"issue-labels -R {repo} <n> --remove <your-label>,factory:in-progress --add <next-label>`."
    esc = ("If you are stuck, or a rule of the policy applies: post a \"Needs a human\" comment (format in `policy.yaml`), then add "
           "`factory:needs-human` and remove the lock, in one command: `" + F + f"issue-labels -R {repo} <n> --remove factory:in-progress --add factory:needs-human`.")
    for bot in ROLES:
        steps = [s for _, s in protocol(bot)]
        assert any(claim.search(s) for s in steps), f"{bot}: the claim step lost its text"
        assert any(hand in s for s in steps), f"{bot}: the hand-over step lost its text"
        assert any(esc in s for s in steps), f"{bot}: the escalation step lost its text"
        assert any(s.startswith("Do your work") for s in steps), f"{bot}: no 'Do your work' step"
elif what == "rule":
    for bot in ROLES:
        r = rule(bot)
        assert re.search(r"\bonly\b", r) and "issue-claim" in r and re.search(TAKE, r) and "factory:in-progress" in r, f"{bot}: {r}"
        assert re.search(r"(?i)precheck", r), f"{bot}: the rule does not say the precheck's issue-take: {r}"
elif what == "noadd":
    files = [out / "FLOW.md", out / "automations.yaml"] + sorted(out.glob("bots/*/SOUL.md"))
    for f in files:
        for m in re.finditer(r"issue-labels -R \S+ \S+((?: --(?:remove|add) [^\s`'\"]+)+)", f.read_text(encoding="utf-8")):
            opts = dict(re.findall(r"--(remove|add) ([^\s`'\"]+)", m.group(1)))
            assert "factory:in-progress" not in opts.get("add", "").split(","), f"{f}: issue-labels --add factory:in-progress"
elif what.startswith("bot:"):
    _, bot, labs = what.split(":", 2)
    cmd = F + f"issue-taken -R {repo} --any {labs} --without {WO} --lock factory:in-progress"  # #61 AC14 / #71 AC11
    t = soul(bot)
    assert cmd in t, f"{bot}: no exact {cmd!r}"
    if bot == "gatekeeper":
        o = own(bot)
        i1, i2 = o.index("**Input 1"), o.index("**Input 2")
        assert cmd in o[i1:i2], "gatekeeper: the issue-taken command is not in Input 1"
        assert "issue-taken" not in o[i2:], "gatekeeper: Input 2 names issue-taken"
elif what == "gk-input2":
    o = own("gatekeeper")
    s = o[o.index("**Input 2"):]
    assert "issue-taken" not in s, "Input 2 names issue-taken"
    assert F + f"issue-claim -R {repo} " in s and "--with factory:needs-human --any human:go,human:no-go --lock factory:in-progress" in s, "Input 2 lost its issue-claim"
elif what == "discovery":
    o = own("discovery")
    assert "issue-taken" not in o, "discovery names issue-taken"
    assert F + f"issue-claim -R {repo} <n> --with " in o, "discovery lost its issue-claim"
elif what == "spec-mode":
    o = norm(own("spec"))
    def said(label, mode):
        return any(label in s and mode in s and re.search(r"(?i)print", s) for s in sents(o))
    assert said("factory:ready-for-spec", "New spec"), "printed factory:ready-for-spec → New spec not said"
    assert said("factory:spec-changes", "Spec to fix"), "printed factory:spec-changes → Spec to fix not said"
elif what == "flow":
    t = (out / "FLOW.md").read_text(encoding="utf-8")
    m = re.search(r"(?ms)^5\. (.*?)(?=^\d+\. |\Z)", t)
    assert m, "no rule 5"
    r = norm(m.group(1))
    for w in (r"factory:in-progress", r"precheck", r"forge\.py " + TAKE, r"before", r"forge\.py issue-claim", r"(?i)file lock", r"(?i)same"):
        assert re.search(w, r), f"rule 5: missing {w!r}: {r}"
else:
    raise SystemExit(f"unknown {what}")
PY
lb_t() { python3 "$LB/text.py" "$@"; }
check "AC22 — squad/automations.yaml: the head comment says a locking bot's precheck takes the oldest free topic and locks it before the run starts, and that 'Run now' skips the precheck" \
  "lb_t header '$KIT/squad/automations.yaml'"
check "AC22 — the rendered automations.yaml: the same in its head comment" "lb_t header '$LB_OUT/automations.yaml'"
check "AC23 — every rendered role SOUL: the issue protocol's first step finds the topic taken for you with 'forge.py issue-taken -R <repo> --any <your input labels> --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress' (#61, #71), before today's step 1" \
  "LB_WO=factory:blocked,factory:human-owned,factory:needs-human lb_t first '$LB_OUT' '$LB_R'"
check "AC23 — the first step: exit 0 → yours, already locked, do not claim, go to 'Do your work'; exit 4 → 'Run now', take one with issue-claim, only in this case; exit 1 → forge error, quote it, stop, no label change" \
  "lb_t branches '$LB_OUT' '$LB_R'"
check "AC23 — today's steps keep their text (claim, hand-over, escalation, 'Do your work')" "lb_t kept '$LB_OUT' '$LB_R'"
check "AC23 — the rule after the steps: only issue-claim and the precheck's issue-take add factory:in-progress" "lb_t rule '$LB_OUT' '$LB_R'"
check "AC23 — no rendered SOUL, FLOW.md or automations.yaml holds an issue-labels command adding factory:in-progress" "lb_t noadd '$LB_OUT' '$LB_R'"
for t in "po|factory:intake" "spec|$SC,$RS" "spec-review|factory:spec-review" "gatekeeper|factory:gate" \
  "tests|factory:ready-for-tests" "dev|$RFD" "review|factory:in-review" "release|factory:ready-to-release"; do
  bot="${t%%|*}"; labs="${t#*|}"
  check "AC24 — $bot: the rendered SOUL holds 'python3 <home>/forge.py issue-taken -R <repo> --any $labs --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress' (#61, #71)$([ "$bot" = gatekeeper ] && echo ' (in Input 1 only)')" \
    "LB_WO=factory:blocked,factory:human-owned,factory:needs-human lb_t 'bot:$bot:$labs' '$LB_OUT' '$LB_R'"
done
check "AC24 — spec: printed label factory:ready-for-spec → 'New spec', factory:spec-changes → 'Spec to fix'" "lb_t spec-mode '$LB_OUT' '$LB_R'"
check "AC24 — gatekeeper Input 2 keeps its issue-claim and names no issue-taken" "lb_t gk-input2 '$LB_OUT' '$LB_R'"
check "AC24 — discovery keeps its issue-claim and names no issue-taken" "lb_t discovery '$LB_OUT' '$LB_R'"
check "AC25 — FLOW.md rule 5: the lock is taken by the precheck (forge.py issue-take) before the bot starts, or by the bot (forge.py issue-claim), under the same file lock" \
  "lb_t flow '$LB_OUT' '$LB_R'"

# --- AC26: a sync keeps the queue -------------------------------------------------------------
LB26="$LB/r26"; rm -rf "$LB26"; mkdir -p "$LB26/p"; cp -R "$KIT/examples/la-douloureuse/.factory" "$LB26/p/"
lb_render26() { python3 "$KIT/squad/render.py" --project "$LB26/p" --out "$LB26/home" --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad > /dev/null 2>&1; }
lb_a26() {
  lb_render26 || return 1
  printf '{"factory:ready-for-dev": [7, 9], "%s": [15]}\n' "$SKEY" > "$LB26/home/taken.json"; chmod 600 "$LB26/home/taken.json"
  printf 'held\n' > "$LB26/home/claim.lock"; chmod 600 "$LB26/home/claim.lock"
  cp -p "$LB26/home/taken.json" "$LB26/taken0"; cp -p "$LB26/home/claim.lock" "$LB26/claim0"
  lb_render26 || return 1
  cmp -s "$LB26/taken0" "$LB26/home/taken.json" && cmp -s "$LB26/claim0" "$LB26/home/claim.lock"
}
check "AC26 — rendering the example again into the same --out keeps taken.json and claim.lock byte-identical" "lb_a26"

# --- AC27-AC28: docs --------------------------------------------------------------------------
# The hand edit of criterion 28 (docs/troubleshooting.md), as the spec gives it (AC28).
LB_HANDFIX='flock <home>/claim.lock python3 -c '"'"'import json, sys; p, n = sys.argv[1], int(sys.argv[2]); q = json.load(open(p)); json.dump({k: [x for x in v if x != n] for k, v in q.items()}, open(p, "w"))'"'"' <home>/taken.json <n>'
lb_handfix() { # case, n: the command of criterion 28, as the spec gives it
  local d c; d=$(lb_d "$1"); c="${LB_HANDFIX//<home>/$d/home}"; c="${c//<n>/$2}"; bash -c "$c"
}
check "AC27 — docs/how-it-works.md: the precheck takes the oldest free issue with the bot's label (not blocked) and locks it before the bot starts; the bot works on that issue" \
  "lb_t how '$KIT/docs/how-it-works.md'"
check "AC27 — docs/squad.md 'One issue at a time': the same, and issue-claim for a run started by hand" \
  "lb_t squad '$KIT/docs/squad.md'"
check "AC28 — docs/troubleshooting.md: 'A topic keeps \`factory:in-progress\` and no bot works on it' (run did not start or stopped early, remove by hand, #35 or lock_timeout_hours, later topics not held back, taken.json)" \
  "lb_t trouble1 '$KIT/docs/troubleshooting.md'"
check "AC28 — docs/troubleshooting.md: 'A bot stops with \`forge: issue-taken: cannot read #<n>\`', with the exact flock hand-edit command, the check with gh issue view and 'wait'" \
  "lb_t trouble2 '$KIT/docs/troubleshooting.md' \"\$LB_HANDFIX\""
check "AC28 — no sentence in the docs says that taken.json never needs a hand edit" \
  "lb_t handfix-scan \$(find '$KIT/docs' -name '*.md' | sort) '$KIT/README.md'"
printf 'You never need to worry: `taken.json` never needs a hand edit.\n' > "$LB/handfix-bad.md"
check "AC28 — control: the scan catches '\`taken.json\` never needs a hand edit'" "! lb_t handfix-scan '$LB/handfix-bad.md'"
lb_a28() {
  local d; d=$(lb_d a28)
  lb_t trouble2 "$KIT/docs/troubleshooting.md" "$LB_HANDFIX" || return 1
  lb_case a28; lb_issue a28 9 OPEN "$RFD" "$IP"
  lb_queue a28 "{\"$RFD\": [7, 9], \"$SKEY\": [7]}"
  lb_handfix a28 7 || return 1
  lb_q a28 "{\"$RFD\": [9], \"$SKEY\": []}" && [ "$(stat -c %a "$d/home/taken.json")" = 600 ] || return 1
  lb a28 r "${TAKEN[@]}"; lb_rc a28 r 0 && lb_out a28 r "#9 $RFD"
}
check "AC28 — the documented command with <n> = 7 on {\"$RFD\": [7, 9], \"$SKEY\": [7]} (0600): exit 0, exactly {\"$RFD\": [9], \"$SKEY\": []}, mode 0600, readable by issue-taken" "lb_a28"
lb_a28wait() {
  local d; d=$(lb_d a28w)
  lb_t trouble2 "$KIT/docs/troubleshooting.md" "$LB_HANDFIX" || return 1
  lb_case a28w; lb_queue a28w "{\"$RFD\": [7]}"; touch "$d/home/claim.lock"
  python3 -c 'import fcntl, sys, time
f = open(sys.argv[1], "a"); fcntl.flock(f, fcntl.LOCK_EX); open(sys.argv[2], "w").close(); time.sleep(2)' \
    "$d/home/claim.lock" "$d/ready" &
  local holder=$! i t0 t1
  for i in $(seq 50); do [ -e "$d/ready" ] && break; sleep 0.1; done
  t0=$(date +%s%N); lb_handfix a28w 7; t1=$(date +%s%N); wait "$holder"
  [ $(( (t1 - t0) / 1000000 )) -ge 1500 ] && lb_q a28w "{\"$RFD\": []}"
}
check "AC28 — while another process holds claim.lock, the documented command waits for it" "lb_a28wait"
