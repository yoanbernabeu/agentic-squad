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

# --- AC1: two ticks, one topic, one run -------------------------------------------------------
lb_case a1; lb_issue a1 7 OPEN "$RFD"
lb_pre a1 p1 Implement; lb_sync a1; lb_pre a1 p2 Implement
check "AC1 — two ticks of the rendered 'Implement' precheck on one free issue #7: the first exits 0, the second non-zero" \
  "lb_rc a1 p1 0 && ! lb_rc a1 p2 0"
check "AC1 — … the fake gh logged exactly one issue edit: 'issue edit 7 -R <repo> --add-label factory:in-progress'" \
  "lb_edits_are a1 'issue edit 7 -R $LB_R --add-label $IP'"
lb_case a1s; lb_issue a1s 7 OPEN "$RFD"
lb_pre a1s p1 Implement; lb_pre a1s p2 Implement
check "AC1 — stale list view (still shows #7 free): the second precheck re-reads #7, finds the lock and exits non-zero with no issue edit" \
  "lb_rc a1s p1 0 && ! lb_rc a1s p2 0 && grep -qxF 'issue view 7 -R $LB_R --json state,labels' '$(lb_d a1s)/p2.log' && [ \"\$(lb_edits a1s p2.log)\" = 0 ] && lb_edits_are a1s 'issue edit 7 -R $LB_R --add-label $IP'"

# --- AC2 / AC12: syntax -----------------------------------------------------------------------
for verb in issue-take issue-taken; do
  if [ $verb = issue-take ]; then ac=AC2; else ac=AC12; fi
  u="u-$verb"; lb_case "$u"; lb_issue "$u" 7 OPEN "$RFD"
  lb "$u" noany  $verb -R o/r --without "$BL" --lock "$IP"
  lb "$u" nolock $verb -R o/r --any "$RFD" --without "$BL"
  lb "$u" lock2  $verb -R o/r --any "$RFD" --lock a,b
  lb "$u" badany $verb -R o/r --any 'bad label' --lock "$IP"
  lb "$u" badwo  $verb -R o/r --any "$RFD" --without 'x y' --lock "$IP"
  lb "$u" inany  $verb -R o/r --any "$RFD,$IP" --lock "$IP"
  lb "$u" inwo   $verb -R o/r --any "$RFD" --without "$BL,$IP" --lock "$IP"
  lb "$u" pos    $verb -R o/r 7 --any "$RFD" --lock "$IP"
  lb "$u" bogus  $verb -R o/r --any "$RFD" --lock "$IP" --bogus x
  lb "$u" twice  $verb -R o/r --any "$RFD" --any "$RFD" --lock "$IP"
  check "$ac — $verb: --any missing → exit 2, no gh call" "lb_usage $u noany"
  check "$ac — $verb: --lock missing → exit 2, no gh call" "lb_usage $u nolock"
  check "$ac — $verb: --lock is one label, 'a,b' → exit 2, no gh call" "lb_usage $u lock2"
  check "$ac — $verb: an --any label with a space → exit 2, no gh call" "lb_usage $u badany"
  check "$ac — $verb: a --without label with a space → exit 2, no gh call" "lb_usage $u badwo"
  check "$ac — $verb: the --lock value also in --any → exit 2, no gh call" "lb_usage $u inany"
  check "$ac — $verb: the --lock value also in --without → exit 2, no gh call" "lb_usage $u inwo"
  check "$ac — $verb: an issue number (no positional argument) → exit 2, no gh call" "lb_usage $u pos"
  check "$ac — $verb: an unknown option → exit 2, no gh call" "lb_usage $u bogus"
  check "$ac — $verb: --any given twice → exit 2, no gh call" "lb_usage $u twice"
  c="cfg-$verb"; lb_case "$c"; lb_issue "$c" 7 OPEN "$RFD"; rm -f "$(lb_d "$c")/home/forge.json"
  if [ $verb = issue-take ]; then lb "$c" r "${TAKE[@]}"; else lb_queue "$c" "{\"$RFD\": [7]}"; lb "$c" r "${TAKEN[@]}"; fi
  check "$ac — $verb: no forge.json → exit 3, no gh call" "lb_rc $c r 3 && lb_nocall $c r"
done
LB_FORGE="$KIT/squad/forge.py"
check "AC2 — docstring lists 'issue-take -R <repo> --any <labels> [--without <labels>] --lock <label>'" "python3 '$LB/lb.py' doc '$LB_FORGE' take-verb"
check "AC2 — docstring says what issue-take does (takes the oldest free issue and locks it)" "python3 '$LB/lb.py' doc '$LB_FORGE' take-does"
check "AC2 — docstring: for issue-take, exit 4 means 'no free issue'" "python3 '$LB/lb.py' doc '$LB_FORGE' take-four"
check "AC12 — docstring lists 'issue-taken -R <repo> --any <labels> [--without <labels>] --lock <label>'" "python3 '$LB/lb.py' doc '$LB_FORGE' taken-verb"

# --- AC3: oldest first, whatever the list order -----------------------------------------------
lb_case a3; for n in 12 9 7; do lb_issue a3 $n OPEN "$RFD"; done
lb a3 r "${TAKE[@]}"
check "AC3 — issue-take picks the oldest issue whatever the list order: #12, #9, #7 listed newest first → exit 0" "lb_rc a3 r 0"
check "AC3 — … stdout is exactly 'claimed #7' and a newline" "lb_out a3 r 'claimed #7'"
check "AC3 — … the fake gh logged exactly: issue list --label factory:ready-for-dev --limit 1000 --json number,labels, issue view 7, issue edit 7 --add-label factory:in-progress" \
  "lb_log a3 r '$LIST_RFD' '$V7' 'issue edit 7 -R o/r --add-label $IP'"
check "AC3 — … no --search in any logged call" "[ -s '$(lb_d a3)/log' ] && ! grep -q -- '--search' '$(lb_d a3)/log'"

# --- AC4: candidates skip locked and blocked topics -------------------------------------------
lb_case a4; lb_issue a4 3 OPEN "$RFD" "$IP"; lb_issue a4 4 OPEN "$RFD" "$BL"; lb_issue a4 5 OPEN "$RFD"
lb a4 r "${TAKE[@]}"
check "AC4 — #3 locked, #4 blocked, #5 free, --without factory:blocked: views and locks #5 only (#3 and #4 never viewed)" \
  "lb_rc a4 r 0 && lb_out a4 r 'claimed #5' && lb_log a4 r '$LIST_RFD' 'issue view 5 -R o/r --json state,labels' 'issue edit 5 -R o/r --add-label $IP'"
lb_case a4b; lb_issue a4b 3 OPEN "$RFD" "$IP"; lb_issue a4b 4 OPEN "$RFD" "$BL"; lb_issue a4b 5 OPEN "$RFD"
lb a4b r issue-take -R o/r --any "$RFD" --lock "$IP"
check "AC4 — the same without --without: views and locks #4 (#3, locked, never viewed)" \
  "lb_rc a4b r 0 && lb_out a4b r 'claimed #4' && lb_log a4b r '$LIST_RFD' 'issue view 4 -R o/r --json state,labels' 'issue edit 4 -R o/r --add-label $IP'"

# --- AC5: two input labels, one order across both ---------------------------------------------
SPEC_ANY=(issue-take -R o/r --any "$SC,$RS" --without "$BL" --lock "$IP")
LIST_SC="issue list -R o/r --state open --label $SC --limit 1000 --json number,labels"
LIST_RS="issue list -R o/r --state open --label $RS --limit 1000 --json number,labels"
lb_case a5; lb_issue a5 20 OPEN "$SC"; lb_issue a5 15 OPEN "$RS"; lb_issue a5 30 OPEN "$RS"
lb a5 r "${SPEC_ANY[@]}"
check "AC5 — #20 spec-changes, #15 and #30 ready-for-spec: one issue list per label in the --any order, then views and locks #15, prints 'claimed #15'" \
  "lb_rc a5 r 0 && lb_out a5 r 'claimed #15' && lb_log a5 r '$LIST_SC' '$LIST_RS' 'issue view 15 -R o/r --json state,labels' 'issue edit 15 -R o/r --add-label $IP'"
lb_case a5b; lb_issue a5b 20 OPEN "$SC"; lb_issue a5b 15 OPEN "$RS" "$IP"; lb_issue a5b 30 OPEN "$RS"
lb a5b r "${SPEC_ANY[@]}"
check "AC5 — with #15 locked as well: locks #20" \
  "lb_rc a5b r 0 && lb_out a5b r 'claimed #20' && lb_log a5b r '$LIST_SC' '$LIST_RS' 'issue view 20 -R o/r --json state,labels' 'issue edit 20 -R o/r --add-label $IP'"
lb_case a5c; lb_issue a5c 8 OPEN "$RS" "$SC"; lb_state a5c 8 OPEN "$RS" "$SC" "$IP"; lb_issue a5c 9 OPEN "$SC"
lb a5c r "${SPEC_ANY[@]}"
check "AC5 — an issue carrying both labels is one candidate, viewed at most once (#8 found locked on re-read, then #9 locked)" \
  "lb_rc a5c r 0 && lb_out a5c r 'claimed #9' && [ \"\$(grep -c '^issue view 8 ' '$(lb_d a5c)/r.log')\" = 1 ] && lb_log a5c r '$LIST_SC' '$LIST_RS' 'issue view 8 -R o/r --json state,labels' '$V9' 'issue edit 9 -R o/r --add-label $IP'"

# --- AC6: the lock check is a re-read, not the list -------------------------------------------
lb_a6() { # case, then the state labels of #7 (and its state): stale list shows #7 and #9 free
  local n="$1" s="$2"; shift 2
  lb_case "$n"; lb_issue "$n" 7 OPEN "$RFD"; lb_issue "$n" 9 OPEN "$RFD"; lb_state "$n" 7 "$s" "$@"
  lb "$n" r "${TAKE[@]}"
}
lb_a6ok() { lb_rc "$1" r 0 && lb_out "$1" r 'claimed #9' && lb_log "$1" r "$LIST_RFD" "$V7" "$V9" "issue edit 9 -R o/r --add-label $IP"; }
lb_a6 a6lock OPEN "$RFD" "$IP"
check "AC6 — stale list shows #7 and #9 free, the state has #7 locked: views 7 and 9, edits 9 only, prints 'claimed #9'" "lb_a6ok a6lock"
lb_a6 a6closed CLOSED "$RFD"
check "AC6 — the same with #7 closed: #7 skipped" "lb_a6ok a6closed"
lb_a6 a6blocked OPEN "$RFD" "$BL"
check "AC6 — the same with #7 carrying factory:blocked: #7 skipped" "lb_a6ok a6blocked"
lb_a6 a6moved OPEN factory:in-review
check "AC6 — the same with #7 without any --any label (its label moved on): #7 skipped" "lb_a6ok a6moved"
# Another process holds claim.lock for 2 s: the list is read at once, the first issue view waits.
lb_case a6w; lb_issue a6w 7 OPEN "$RFD"; touch "$(lb_d a6w)/home/claim.lock"
lb_a6wait() {
  local d; d=$(lb_d a6w); rm -f "$d/ready"
  python3 -c 'import fcntl, sys, time
f = open(sys.argv[1], "a"); fcntl.flock(f, fcntl.LOCK_EX); open(sys.argv[2], "w").close(); time.sleep(2)' \
    "$d/home/claim.lock" "$d/ready" &
  local holder=$! i
  for i in $(seq 50); do [ -e "$d/ready" ] && break; sleep 0.1; done
  lb_bg a6w r "${TAKE[@]}" & local p=$!
  # Look once the list is logged (not after a fixed time, which a loaded machine can overrun),
  # while the holder still has the lock.
  for i in $(seq 200); do grep -qxF "$LIST_RFD" "$d/log" 2> /dev/null && break; kill -0 "$holder" 2> /dev/null || break; sleep 0.01; done
  cp "$d/log" "$d/log-held"; ls "$d/home" > "$d/home-held"
  wait "$p"; wait "$holder"
}
lb_a6wait
check "AC6 — the list is read before the lock: while another process holds claim.lock, the issue list is already logged and no issue view yet" \
  "[ \"\$(cat '$(lb_d a6w)/log-held')\" = '$LIST_RFD' ]"
check "AC6 — the view, the edit and the queue wait for the exclusive flock on claim.lock, then the take succeeds" \
  "! grep -qx taken.json '$(lb_d a6w)/home-held' && lb_rc a6w r 0 && lb_out a6w r 'claimed #7' && [ \"\$(lb_edits a6w)\" = 1 ]"

# --- AC7: no free topic -----------------------------------------------------------------------
NOFREE="forge: issue-take: no free issue with $RFD"
lb_case a7e; lb a7e r "${TAKE[@]}"
check "AC7 — empty list: exit 4, nothing on stdout, '$NOFREE' on stderr, no issue edit, no taken.json created" \
  "lb_rc a7e r 4 && lb_noout a7e r && lb_err a7e r '$NOFREE' && [ \"\$(lb_edits a7e)\" = 0 ] && lb_noq a7e"
lb_case a7l; lb_issue a7l 3 OPEN "$RFD" "$IP"; lb_issue a7l 4 OPEN "$RFD" "$BL"; lb a7l r "${TAKE[@]}"
check "AC7 — only locked or blocked issues listed: exit 4, the message, no issue view, no edit, no taken.json" \
  "lb_rc a7l r 4 && lb_noout a7l r && lb_err a7l r '$NOFREE' && ! grep -q '^issue view' '$(lb_d a7l)/log' && [ \"\$(lb_edits a7l)\" = 0 ] && lb_noq a7l"
lb_case a7r; lb_issue a7r 7 OPEN "$RFD"; lb_state a7r 7 OPEN "$RFD" "$IP"; lb_queue a7r '{"factory:ready-for-dev": [3]}'
cp "$(lb_d a7r)/home/taken.json" "$(lb_d a7r)/q0"; lb a7r r "${TAKE[@]}"
check "AC7 — every candidate not free on re-read: exit 4, the message, no edit, the queue byte-identical" \
  "lb_rc a7r r 4 && lb_noout a7r r && lb_err a7r r '$NOFREE' && [ \"\$(lb_edits a7r)\" = 0 ] && cmp -s '$(lb_d a7r)/q0' '$(lb_d a7r)/home/taken.json'"
lb_case a7s; lb a7s r "${SPEC_ANY[@]}"
check "AC7 — the message names the labels as given to --any: 'no free issue with $SC,$RS'" \
  "lb_rc a7s r 4 && lb_err a7s r 'forge: issue-take: no free issue with $SC,$RS'"

# --- AC8: failures exit 1, as issue-claim -----------------------------------------------------
lb_a8() { # case, switch, value...: one free issue #7 and #9, a queue, the switch set
  local n="$1"; lb_case "$n"; lb_issue "$n" 7 OPEN "$RFD"; lb_issue "$n" 9 OPEN "$RFD"
  lb_queue "$n" '{"factory:ready-for-dev": [3]}'; cp "$(lb_d "$n")/home/taken.json" "$(lb_d "$n")/q0"
  lb_set "$n" "${@:2}"; lb "$n" r "${TAKE[@]}"
}
lb_a8ok() { lb_rc "$1" r 1 && lb_noout "$1" r && grep -q '^forge: issue-take: ' "$(lb_d "$1")/r.err" && cmp -s "$(lb_d "$1")/q0" "$(lb_d "$1")/home/taken.json"; }
lb_a8 a8l1 listrc 1
check "AC8 — issue list exits 1: exit 1, 'forge: issue-take: …' on stderr, no issue view or edit, queue unchanged" "lb_a8ok a8l1 && lb_log a8l1 r '$LIST_RFD'"
lb_a8 a8l4 listrc 4
check "AC8 — issue list exits 4: exit 1 (never the forge's own exit code), only the list call" "lb_a8ok a8l4 && lb_log a8l4 r '$LIST_RFD'"
lb_a8 a8lb listbad yes
check "AC8 — issue list prints text that is not JSON: exit 1, only the list call, queue unchanged" "lb_a8ok a8lb && lb_log a8lb r '$LIST_RFD'"
lb_case a8l2; lb_issue a8l2 15 OPEN "$RS"; lb_set a8l2 listfail "$RS"; lb a8l2 r "${SPEC_ANY[@]}"
check "AC8 — the second label's issue list fails: exit 1, no issue view or edit" \
  "lb_rc a8l2 r 1 && grep -q '^forge: issue-take: ' '$(lb_d a8l2)/r.err' && lb_log a8l2 r '$LIST_SC' '$LIST_RS' && lb_noq a8l2"
lb_a8 a8v viewfail 7
check "AC8 — issue view exits 1: exit 1, no further gh call (no view of #9, no edit), queue unchanged" "lb_a8ok a8v && lb_log a8v r '$LIST_RFD' '$V7'"
lb_a8 a8vb viewbad 7
check "AC8 — issue view prints an unexpected answer: exit 1, no further gh call, queue unchanged" "lb_a8ok a8vb && lb_log a8vb r '$LIST_RFD' '$V7'"
lb_a8 a8e editrc 4
check "AC8 — issue edit exits 4: exit 1, no 'claimed', no further gh call, queue unchanged" \
  "lb_a8ok a8e && lb_log a8e r '$LIST_RFD' '$V7' 'issue edit 7 -R o/r --add-label $IP'"

# --- AC9: the queue ---------------------------------------------------------------------------
lb_case a9; lb_issue a9 7 OPEN "$RFD"; lb a9 r "${TAKE[@]}"
check "AC9 — a take on a fresh home writes taken.json next to forge.py, mode 0600, exactly {\"factory:ready-for-dev\": [7]} (JSON integers)" \
  "lb_rc a9 r 0 && [ \"\$(stat -c %a '$(lb_d a9)/home/taken.json')\" = 600 ] && lb_q a9 '{\"$RFD\": [7]}'"
check "AC9 — no temporary file left in the home after the take" \
  "[ \"\$(ls -A '$(lb_d a9)/home' | sort | tr '\n' ' ')\" = 'claim.lock forge.json forge.py taken.json ' ]"
lb_case a9k; lb_issue a9k 15 OPEN "$RS"; lb_issue a9k 20 OPEN "$SC"
lb a9k r1 issue-take -R o/r --any "$SC,$RS" --without "$BL" --lock "$IP"
lb a9k r2 issue-take -R o/r --any "$RS,$SC" --without "$BL" --lock "$IP"
check "AC9 — the key is the --any labels sorted and joined with ',': both orders fill one key '$SKEY', oldest take first" \
  "lb_rc a9k r1 0 && lb_rc a9k r2 0 && lb_q a9k '{\"$SKEY\": [15, 20]}'"
lb_case a9o; lb_issue a9o 7 OPEN "$RFD"; lb_queue a9o '{"a": [1, 2], "factory:ready-for-dev": [3]}'
ls -i "$(lb_d a9o)/home/taken.json" | cut -d' ' -f1 > "$(lb_d a9o)/ino0"; lb a9o r "${TAKE[@]}"
check "AC9 — the number is appended to the end of its key's list; other keys and numbers untouched" \
  "lb_rc a9o r 0 && lb_q a9o '{\"a\": [1, 2], \"$RFD\": [3, 7]}'"
check "AC9 — the file is replaced (written to a new file, then renamed), mode 0600" \
  "[ \"\$(ls -i '$(lb_d a9o)/home/taken.json' | cut -d' ' -f1)\" != \"\$(cat '$(lb_d a9o)/ino0')\" ] && [ \"\$(stat -c %a '$(lb_d a9o)/home/taken.json')\" = 600 ]"
k=0
for bad in 'not json' '[7]' '{"factory:ready-for-dev": 7}' '{"factory:ready-for-dev": ["7"]}'; do
  k=$((k + 1))
  for verb in issue-take issue-taken; do
    n="a9b$k-$verb"; lb_case "$n"; lb_issue "$n" 7 OPEN "$RFD" "$IP"; lb_queue "$n" "$bad"
    cp "$(lb_d "$n")/home/taken.json" "$(lb_d "$n")/q0"
    if [ $verb = issue-take ]; then lb "$n" r "${TAKE[@]}"; else lb "$n" r "${TAKEN[@]}"; fi
    check "AC9 — taken.json holding '$bad': $verb exits 3, 'forge: <path> is not a valid queue', no gh call, file unchanged" \
      "lb_rc $n r 3 && lb_err $n r 'forge: $(lb_d "$n")/home/taken.json is not a valid queue' && lb_nocall $n r && cmp -s '$(lb_d "$n")/q0' '$(lb_d "$n")/home/taken.json'"
  done
done

# --- AC10: no number twice in the queue -------------------------------------------------------
lb_a10() { lb_case "$1"; lb_issue "$1" 7 OPEN "$RFD"; lb_queue "$1" "$2"; lb "$1" r "${TAKE[@]}"; }
lb_a10 a10a '{"factory:ready-for-dev": [7]}'
check "AC10 — queue [7] and #7 free again: 'claimed #7', exit 0, the queue exactly {\"factory:ready-for-dev\": [7]}, not [7, 7]" \
  "lb_rc a10a r 0 && lb_out a10a r 'claimed #7' && lb_q a10a '{\"$RFD\": [7]}'"
lb_a10 a10b '{"factory:ready-for-dev": [7, 9]}'
check "AC10 — queue [7, 9] and #7 free: the queue becomes exactly [9, 7] (#7 is the newest take)" \
  "lb_rc a10b r 0 && lb_q a10b '{\"$RFD\": [9, 7]}'"
lb_a10 a10c "{\"$SKEY\": [15, 7]}"
check "AC10 — across keys: {\"$SKEY\": [15, 7]} → exactly {\"$SKEY\": [15], \"$RFD\": [7]}" \
  "lb_rc a10c r 0 && lb_q a10c '{\"$SKEY\": [15], \"$RFD\": [7]}'"
lb_a10 a10d "{\"$SKEY\": [7]}"
check "AC10 — across keys: {\"$SKEY\": [7]} → exactly {\"$SKEY\": [], \"$RFD\": [7]} (an emptied key stays)" \
  "lb_rc a10d r 0 && lb_q a10d '{\"$SKEY\": [], \"$RFD\": [7]}'"

# --- AC11: two takes at once ------------------------------------------------------------------
lb_race() { # case, then the two calls' args separated by '--'
  local n="$1" i a=() b=(); shift
  for i in "$@"; do if [ "$i" = -- ]; then a=("${b[@]}"); b=(); else b+=("$i"); fi; done
  lb_bg "$n" a "${a[@]}" & local p1=$!
  lb_bg "$n" b "${b[@]}" & local p2=$!
  wait "$p1"; wait "$p2"
}
lb_rcs() { echo "$(cat "$(lb_d "$1")/a.rc") $(cat "$(lb_d "$1")/b.rc")" | tr ' ' '\n' | sort | tr '\n' ' '; }
lb_case a11; lb_issue a11 7 OPEN "$RFD"; lb_set a11 sleep 1
lb_race a11 "${TAKE[@]}" -- "${TAKE[@]}"
check "AC11 — two takes at once of one free issue #7: one exits 0 'claimed #7', the other 4, one issue edit, queue {\"factory:ready-for-dev\": [7]}" \
  "[ \"\$(lb_rcs a11)\" = '0 4 ' ] && cat '$(lb_d a11)'/a.out '$(lb_d a11)'/b.out | cmp -s - <(echo 'claimed #7') && [ \"\$(lb_edits a11)\" = 1 ] && lb_q a11 '{\"$RFD\": [7]}'"
lb_case a11b; lb_issue a11b 7 OPEN "$RFD"; lb_issue a11b 9 OPEN "$RFD"; lb_set a11b sleep 1
lb_race a11b "${TAKE[@]}" -- "${TAKE[@]}"
lb_a11b() {
  local d; d=$(lb_d a11b)
  [ "$(lb_rcs a11b)" = '0 0 ' ] || return 1
  [ "$(cat "$d/a.out" "$d/b.out" | sort | tr '\n' ' ')" = 'claimed #7 claimed #9 ' ] || return 1
  [ "$(lb_edits a11b)" = 2 ] || return 1
  local order; order=$(grep '^issue edit' "$d/log" | cut -d' ' -f3 | tr '\n' ',' | sed 's/,$//')
  lb_q a11b "{\"$RFD\": [$order]}"
}
check "AC11 — two takes at once, free #7 and #9 (stale list): 'claimed #7' and 'claimed #9' one each, two edits, the queue holds both in the order the edits were logged" "lb_a11b"
lb_case a11c; lb_issue a11c 7 OPEN "$RFD"; lb_set a11c sleep 1
lb_race a11c "${TAKE[@]}" -- issue-claim -R o/r 7 --with "$RFD" --lock "$IP"
check "AC11 — an issue-take and an issue-claim of #7 at once: exactly one exits 0, one issue edit" \
  "[ \"\$(lb_rcs a11c)\" = '0 4 ' ] && [ \"\$(lb_edits a11c)\" = 1 ]"

# --- AC13: the bot gets the topic taken for it ------------------------------------------------
lb_case a13; lb_issue a13 7 OPEN "$RFD" "$IP"; lb_issue a13 9 OPEN "$RFD" "$IP"; lb_queue a13 '{"factory:ready-for-dev": [7, 9]}'
lb a13 r1 "${TAKEN[@]}"
check "AC13 — queue [7, 9], both locked: the first issue-taken views only #9 (newest take first), prints exactly '#9 factory:ready-for-dev', exit 0, leaves [7]" \
  "lb_rc a13 r1 0 && lb_out a13 r1 '#9 $RFD' && lb_log a13 r1 '$V9' && lb_q a13 '{\"$RFD\": [7]}'"
lb a13 r2 "${TAKEN[@]}"
check "AC13 — the second prints '#7 factory:ready-for-dev', exit 0, leaves [] (the key stays)" \
  "lb_rc a13 r2 0 && lb_out a13 r2 '#7 $RFD' && lb_log a13 r2 '$V7' && lb_q a13 '{\"$RFD\": []}'"
check "AC13 — issue-taken runs no issue edit on its own topic" "lb_rc a13 r1 0 && lb_rc a13 r2 0 && [ \"\$(lb_edits a13)\" = 0 ]"
lb_case a13o; lb_issue a13o 7 OPEN "$RFD" "$IP"; lb_queue a13o '{"a": [5], "factory:ready-for-dev": [7]}'
lb a13o r "${TAKEN[@]}"
check "AC13 — other keys are left as they were" "lb_rc a13o r 0 && lb_q a13o '{\"a\": [5], \"$RFD\": []}'"

# --- AC14: not its own: dropped, next one -----------------------------------------------------
lb_case a14; lb_issue a14 4 OPEN "$RFD" "$BL" "$IP"; lb_issue a14 9 OPEN "$RFD" "$IP"; lb_queue a14 '{"factory:ready-for-dev": [9, 4]}'
lb a14 r "${TAKEN[@]}"
check "AC14 — #4 (newest take) blocked after its precheck: logs view 4, 'issue edit 4 -R o/r --remove-label factory:in-progress', view 9; prints '#9 factory:ready-for-dev', leaves []" \
  "lb_rc a14 r 0 && lb_out a14 r '#9 $RFD' && lb_log a14 r 'issue view 4 -R o/r --json state,labels' 'issue edit 4 -R o/r --remove-label $IP' '$V9' && lb_q a14 '{\"$RFD\": []}'"
check "AC14 — … the lock is released: #4 keeps factory:ready-for-dev and factory:blocked only" "lb_labels a14 4 '$RFD' '$BL'"
lb_a14() { # case, labels of #4 (state OPEN unless the first is CLOSED)
  local n="$1" s=OPEN; shift; [ "$1" = CLOSED ] && { s=CLOSED; shift; }
  lb_case "$n"; lb_issue "$n" 4 "$s" "$@"; lb_issue "$n" 9 OPEN "$RFD" "$IP"; lb_queue "$n" '{"factory:ready-for-dev": [9, 4]}'
  lb "$n" r "${TAKEN[@]}"
}
lb_a14ok() { lb_rc "$1" r 0 && lb_out "$1" r "#9 $RFD" && lb_log "$1" r 'issue view 4 -R o/r --json state,labels' "$V9" && lb_q "$1" "{\"$RFD\": []}"; }
lb_a14 a14c CLOSED "$RFD" "$IP"
check "AC14 — #4 closed: dropped with no issue edit, then #9" "lb_a14ok a14c"
lb_a14 a14g "$RFD"
check "AC14 — #4 lock gone: dropped with no issue edit, then #9" "lb_a14ok a14g"
lb_a14 a14n factory:in-review "$IP"
check "AC14 — #4 with no --any label left: dropped with no issue edit, then #9" "lb_a14ok a14n"

# --- AC15: nothing taken for the bot ----------------------------------------------------------
NOTHING="forge: issue-taken: nothing taken for $RFD"
lb_case a15n; lb a15n r "${TAKEN[@]}"
check "AC15 — no queue at all: exit 4, nothing on stdout, '$NOTHING' on stderr, no gh call" \
  "lb_rc a15n r 4 && lb_noout a15n r && lb_err a15n r '$NOTHING' && lb_nocall a15n r"
lb_case a15k; lb_queue a15k '{"a": [5]}'; lb a15k r "${TAKEN[@]}"
check "AC15 — no list for the key: exit 4, the message, other keys unchanged" \
  "lb_rc a15k r 4 && lb_noout a15k r && lb_err a15k r '$NOTHING' && lb_nocall a15k r && lb_q a15k '{\"a\": [5]}'"
lb_case a15e; lb_queue a15e '{"factory:ready-for-dev": []}'; lb a15e r "${TAKEN[@]}"
check "AC15 — an empty list: exit 4, the message, no gh call" "lb_rc a15e r 4 && lb_noout a15e r && lb_err a15e r '$NOTHING' && lb_nocall a15e r"
lb_case a15o; lb_issue a15o 3 CLOSED "$RFD" "$IP"; lb_issue a15o 5 OPEN "$RFD"; lb_queue a15o '{"factory:ready-for-dev": [3, 5], "other": [8]}'
lb a15o r "${TAKEN[@]}"
check "AC15 — only numbers found not its own: exit 4, the message, they are no longer queued, other keys never changed" \
  "lb_rc a15o r 4 && lb_noout a15o r && lb_err a15o r '$NOTHING' && lb_q a15o '{\"$RFD\": [], \"other\": [8]}' && [ \"\$(lb_edits a15o)\" = 0 ]"
lb_case a15s; lb a15s r issue-taken -R o/r --any "$SC,$RS" --without "$BL" --lock "$IP"
check "AC15 — the message names the key (sorted labels): 'nothing taken for $SKEY'" \
  "lb_rc a15s r 4 && lb_err a15s r 'forge: issue-taken: nothing taken for $SKEY'"

# --- AC16: a number that cannot be read is kept, at the front, and skipped --------------------
lb_cant() { echo "forge: issue-taken: cannot read #$2; it stays in $(lb_d "$1")/home/taken.json under \"${3:-$RFD}\""; }
lb_case a16; lb_issue a16 9 OPEN "$RFD" "$IP"; lb_set a16 viewfail 7; lb_queue a16 '{"factory:ready-for-dev": [9, 7]}'
lb a16 r "${TAKEN[@]}"
check "AC16 — queue [9, 7], issue view 7 fails, #9 its own: logs view 7 then view 9, no edit" "lb_log a16 r '$V7' '$V9'"
check "AC16 — … stderr holds exactly the line 'forge: issue-taken: cannot read #7; it stays in <home>/taken.json under \"factory:ready-for-dev\"'" \
  "lb_err a16 r \"\$(lb_cant a16 7)\""
check "AC16 — … stdout exactly '#9 factory:ready-for-dev', exit 0, the queue exactly [7]" \
  "lb_rc a16 r 0 && lb_out a16 r '#9 $RFD' && lb_q a16 '{\"$RFD\": [7]}'"
lb_case a16x; lb_set a16x viewfail 7; lb_queue a16x '{"factory:ready-for-dev": [7]}'; cp "$(lb_d a16x)/home/taken.json" "$(lb_d a16x)/q0"
lb a16x r "${TAKEN[@]}"
check "AC16 — queue [7] and the same fake: exit 1, the same stderr line, nothing on stdout, taken.json byte-identical" \
  "lb_rc a16x r 1 && lb_err a16x r \"\$(lb_cant a16x 7)\" && lb_noout a16x r && cmp -s '$(lb_d a16x)/q0' '$(lb_d a16x)/home/taken.json'"
lb_case a16f; lb_issue a16f 9 OPEN "$RFD" "$IP"; lb_issue a16f 2 OPEN "$RFD" "$IP"; lb_set a16f viewfail 7; lb_queue a16f '{"factory:ready-for-dev": [2, 9, 7]}'
lb a16f r "${TAKEN[@]}"
check "AC16 — queue [2, 9, 7], #7 unreadable, #9 its own: #7 moves to the front, the queue is exactly [7, 2]" \
  "lb_rc a16f r 0 && lb_out a16f r '#9 $RFD' && lb_log a16f r '$V7' '$V9' && lb_q a16f '{\"$RFD\": [7, 2]}'"
lb_case a16b; lb_issue a16b 9 OPEN "$RFD" "$IP"; lb_set a16b viewbad 7; lb_queue a16b '{"factory:ready-for-dev": [9, 7]}'
lb a16b r "${TAKEN[@]}"
check "AC16 — an unexpected answer to issue view 7 is handled the same way: the line, #9, exit 0, queue [7]" \
  "lb_rc a16b r 0 && lb_err a16b r \"\$(lb_cant a16b 7)\" && lb_out a16b r '#9 $RFD' && lb_q a16b '{\"$RFD\": [7]}'"
lb_case a16m; lb_set a16m viewfail 5 7; lb_queue a16m '{"factory:ready-for-dev": [5, 7]}'
lb a16m r "${TAKEN[@]}"
check "AC16 — every number unreadable, [5, 7]: exit 1, nothing on stdout, a line for #5 and for #7, the list unchanged" \
  "lb_rc a16m r 1 && lb_noout a16m r && lb_err a16m r \"\$(lb_cant a16m 5)\" && lb_err a16m r \"\$(lb_cant a16m 7)\" && lb_q a16m '{\"$RFD\": [5, 7]}'"
lb_case a16n; lb_issue a16n 3 CLOSED "$RFD" "$IP"; lb_set a16n viewfail 7; lb_queue a16n '{"factory:ready-for-dev": [3, 7]}'
lb a16n r "${TAKEN[@]}"
check "AC16 — [3, 7], #7 unreadable, #3 closed: exit 1 (one could not be read), nothing on stdout, the queue exactly [7]" \
  "lb_rc a16n r 1 && lb_noout a16n r && lb_err a16n r \"\$(lb_cant a16n 7)\" && lb_q a16n '{\"$RFD\": [7]}'"
lb_case a16r; lb_issue a16r 4 OPEN "$RFD" "$BL" "$IP"; lb_issue a16r 9 OPEN "$RFD" "$IP"; lb_set a16r editrc 1; lb_queue a16r '{"factory:ready-for-dev": [9, 4]}'
lb a16r r "${TAKEN[@]}"
check "AC16 — the release's issue edit of #4 fails: 'cannot read #4' line, #4 kept at the front, #9 handed out, exit 0, queue [4]" \
  "lb_rc a16r r 0 && lb_err a16r r \"\$(lb_cant a16r 4)\" && lb_out a16r r '#9 $RFD' && lb_q a16r '{\"$RFD\": [4]}'"
lb_case a16s; lb_set a16s viewfail 15; lb_queue a16s "{\"$SKEY\": [15]}"
lb a16s r issue-taken -R o/r --any "$SC,$RS" --without "$BL" --lock "$IP"
check "AC16 — the line names the key: 'under \"$SKEY\"'" "lb_rc a16s r 1 && lb_err a16s r \"\$(lb_cant a16s 15 "$SKEY")\""

# --- AC17: a number that can never be read neither blocks the bot nor piles up locks ----------
LB_HANDFIX='flock <home>/claim.lock python3 -c '"'"'import json, sys; p, n = sys.argv[1], int(sys.argv[2]); q = json.load(open(p)); json.dump({k: [x for x in v if x != n] for k, v in q.items()}, open(p, "w"))'"'"' <home>/taken.json <n>'
lb_handfix() { # case, n: the command of criterion 28, as the spec gives it
  local d c; d=$(lb_d "$1"); c="${LB_HANDFIX//<home>/$d/home}"; c="${c//<n>/$2}"; bash -c "$c"
}
lb_a17() {
  local k ok=1 d; d=$(lb_d a17)
  lb_case a17; lb_set a17 viewfail 7; lb_queue a17 '{"factory:ready-for-dev": [7]}'
  for k in 9 11 13; do
    lb_state a17 $k OPEN "$RFD"; lb_sync a17
    lb_pre a17 "p$k" Implement; cp "$d/home/taken.json" "$d/q-p$k" 2>/dev/null || :
    lb a17 "t$k" "${TAKEN[@]}"; cp "$d/home/taken.json" "$d/q-t$k" 2>/dev/null || :
  done
}
lb_a17
lb_a17tick() { local d k="$1"; d=$(lb_d a17)
  lb_rc a17 "p$k" 0 && python3 "$LB/lb.py" qis "$d/q-p$k" "{\"$RFD\": [7, $k]}" &&
  lb_rc a17 "t$k" 0 && lb_out a17 "t$k" "#$k $RFD" && lb_noerr a17 "t$k" && lb_log a17 "t$k" "issue view $k -R o/r --json state,labels" &&
  python3 "$LB/lb.py" qis "$d/q-t$k" "{\"$RFD\": [7]}"; }
for k in 9 11 13; do
  check "AC17 — #7 never readable, tick #$k: the precheck exits 0, locks #$k, queue [7, $k]; issue-taken prints '#$k factory:ready-for-dev', views only #$k, no stderr, queue [7]" "lb_a17tick $k"
done
check "AC17 — no 'issue view 7' logged by any tick, exactly three issue edit (--add-label factory:in-progress on #9, #11, #13)" \
  "! grep -q '^issue view 7 ' '$(lb_d a17)/log' && lb_edits_are a17 'issue edit 9 -R $LB_R --add-label $IP' 'issue edit 11 -R $LB_R --add-label $IP' 'issue edit 13 -R $LB_R --add-label $IP'"
lb a17 now1 "${TAKEN[@]}"; lb_handfix a17 7 > /dev/null 2>&1 || :; lb a17 now2 "${TAKEN[@]}"
check "AC17 — a run with no precheck ('Run now') and that queue gets exit 1; after the command of criterion 28 removes #7, exit 4" \
  "lb_rc a17 now1 1 && lb_rc a17 now2 4"

# --- AC18: a topic whose run never started does not hold back the next ones -------------------
lb_case a18; lb_issue a18 7 OPEN "$RFD" "$IP"; lb_issue a18 9 OPEN "$RFD"; lb_queue a18 '{"factory:ready-for-dev": [7]}'
lb_pre a18 p1 Implement; cp "$(lb_d a18)/home/taken.json" "$(lb_d a18)/q-p1" 2>/dev/null || :
lb a18 t1 "${TAKEN[@]}"; cp "$(lb_d a18)/home/taken.json" "$(lb_d a18)/q-t1" 2>/dev/null || :
check "AC18 — orphan #7 queued and locked, #9 free: the precheck exits 0, logs 'issue edit 9 … --add-label factory:in-progress', queue exactly [7, 9]" \
  "lb_rc a18 p1 0 && grep -qxF 'issue edit 9 -R $LB_R --add-label $IP' '$(lb_d a18)/p1.log' && python3 '$LB/lb.py' qis '$(lb_d a18)/q-p1' '{\"$RFD\": [7, 9]}'"
check "AC18 — … issue-taken logs only 'issue view 9', prints exactly '#9 factory:ready-for-dev', exit 0, queue exactly [7]" \
  "lb_rc a18 t1 0 && lb_out a18 t1 '#9 $RFD' && lb_log a18 t1 '$V9' && python3 '$LB/lb.py' qis '$(lb_d a18)/q-t1' '{\"$RFD\": [7]}'"
lb_issue a18 11 OPEN "$RFD"; lb_sync a18
lb_pre a18 p2 Implement; cp "$(lb_d a18)/home/taken.json" "$(lb_d a18)/q-p2" 2>/dev/null || :
lb a18 t2 "${TAKEN[@]}"; cp "$(lb_d a18)/home/taken.json" "$(lb_d a18)/q-t2" 2>/dev/null || :
check "AC18 — second tick with #11 opened: the precheck locks #11, queue exactly [7, 11]; issue-taken prints exactly '#11 factory:ready-for-dev', not #7, queue exactly [7]" \
  "lb_rc a18 p2 0 && python3 '$LB/lb.py' qis '$(lb_d a18)/q-p2' '{\"$RFD\": [7, 11]}' && lb_rc a18 t2 0 && lb_out a18 t2 '#11 $RFD' && python3 '$LB/lb.py' qis '$(lb_d a18)/q-t2' '{\"$RFD\": [7]}'"
check "AC18 — exactly two issue edit in all (--add-label factory:in-progress on #9 and #11), none on #7, which keeps factory:in-progress" \
  "lb_edits_are a18 'issue edit 9 -R $LB_R --add-label $IP' 'issue edit 11 -R $LB_R --add-label $IP' && lb_labels a18 7 '$RFD' '$IP'"
lb a18 now "${TAKEN[@]}"
check "AC18 — a run with no precheck then gets '#7 factory:ready-for-dev' (exit 0) and leaves exactly {\"factory:ready-for-dev\": []}" \
  "lb_rc a18 now 0 && lb_out a18 now '#7 $RFD' && lb_q a18 '{\"$RFD\": []}'"

# --- AC19: two runs, two topics ---------------------------------------------------------------
lb_case a19; lb_issue a19 7 OPEN "$RFD" "$IP"; lb_issue a19 9 OPEN "$RFD" "$IP"; lb_set a19 sleep 1; lb_queue a19 '{"factory:ready-for-dev": [7, 9]}'
lb_race a19 "${TAKEN[@]}" -- "${TAKEN[@]}"
lb_a19() {
  local d; d=$(lb_d a19)
  [ "$(lb_rcs a19)" = '0 0 ' ] || return 1
  [ "$(cat "$d/a.out" "$d/b.out" | sort | tr '\n' ' ')" = "#7 $RFD #9 $RFD " ] || return 1
  # The one that got the flock first viewed first, and it viewed #9 (the newest take).
  [ "$(grep '^issue view' "$d/log" | cut -d' ' -f3 | tr '\n' ' ')" = '9 7 ' ]
}
check "AC19 — two issue-taken at once on queue [7, 9]: the one that gets the flock first prints '#9 factory:ready-for-dev', the other '#7 factory:ready-for-dev'" "lb_a19"
lb a19 third "${TAKEN[@]}"
check "AC19 — a third call then exits 4" "lb_rc a19 third 4"

# --- AC20: spec, which label ------------------------------------------------------------------
lb_a20() { local n="$1" any="$2"; shift 2; lb_case "$n"; lb_issue "$n" 15 OPEN "$@"; lb_queue "$n" "{\"$SKEY\": [15]}"; lb "$n" r issue-taken -R o/r --any "$any" --without "$BL" --lock "$IP"; }
lb_a20 a20a "$SC,$RS" "$RS" "$SC" "$IP"
check "AC20 — #15 with both spec labels and the lock, --any $SC,$RS: prints exactly '#15 $SC' (a spec to fix wins)" "lb_rc a20a r 0 && lb_out a20a r '#15 $SC' && lb_q a20a '{\"$SKEY\": []}'"
lb_a20 a20b "$SC,$RS" "$RS" "$IP"
check "AC20 — with only $RS on #15: prints exactly '#15 $RS'" "lb_rc a20b r 0 && lb_out a20b r '#15 $RS'"
lb_a20 a20c "$RS,$SC" "$RS" "$SC" "$IP"
check "AC20 — the printed label is the first of --any, in the order given, that the issue carries ($RS,$SC → '#15 $RS')" "lb_rc a20c r 0 && lb_out a20c r '#15 $RS'"

# --- AC21: every locking precheck takes the topic ---------------------------------------------
LB_TAKERS=("Qualify new topics|factory:intake" "Write or fix specs|$SC,$RS" "Review specs|factory:spec-review"
  "Checkpoints|factory:gate" "Write acceptance tests|factory:ready-for-tests" "Implement|$RFD"
  "Code review|factory:in-review" "Ship|factory:ready-to-release")
k=0
for t in "${LB_TAKERS[@]}"; do
  k=$((k + 1)); name="${t%%|*}"; labs="${t#*|}"; first="${labs%%,*}"; last="${labs##*,}"
  # #61 AC1: the --without list is exactly factory:blocked,factory:needs-human.
  want="$LB_F issue-take -R $LB_R --any $labs --without $BL,factory:needs-human --lock $IP"
  check "AC21 — $name: the rendered precheck is exactly 'python3 <home>/forge.py issue-take -R <repo> --any $labs --without factory:blocked,factory:needs-human --lock factory:in-progress' (#61, no pipe)" \
    "[ \"\$(lb_precheck '$name')\" = '$want' ]"
  # #71 AC2: the --without list is exactly factory:blocked,factory:human-owned.
  want="$LB_F issue-take -R $LB_R --any $labs --without $BL,$HOW --lock $IP"
  check "AC21 — $name: the rendered precheck is exactly 'python3 <home>/forge.py issue-take -R <repo> --any $labs --without factory:blocked,factory:human-owned --lock factory:in-progress' (#71, no pipe)" \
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
assert len(a) == len(b) == 10, (len(a), len(b))
for x, y in zip(a, b):
    for k in ("bot", "name", "prompt", "trigger"):
        assert x[k] == y[k], (k, x[k], y[k])
PY
# #63: a failing snapshot check prints its diff just after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }
f0=$fail
check "AC21 — the ten automations keep their bots, names, prompts, triggers and order (frozen v0.9.0 example)" \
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
        for w in (r"(?i)did not start|didn.t start|never started", r"(?i)stopped early|stops early", r"(?i)remove", r"#35",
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
# LB_WO: the --without list a check expects (#61 AC15: factory:blocked,factory:needs-human;
# #71 AC11: factory:blocked,factory:human-owned). Each spec's check passes its own.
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

STEP1 = "the oldest one with your input label and **without** `factory:in-progress`, `factory:blocked` **or** `factory:needs-human`"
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
check "AC23 — every rendered role SOUL: the issue protocol's first step finds the topic taken for you with 'forge.py issue-taken -R <repo> --any <your input labels> --without factory:blocked,factory:needs-human --lock factory:in-progress' (#61), before today's step 1" \
  "LB_WO=factory:blocked,factory:needs-human lb_t first '$LB_OUT' '$LB_R'"
check "AC23 — every rendered role SOUL: the issue protocol's first step finds the topic taken for you with 'forge.py issue-taken -R <repo> --any <your input labels> --without factory:blocked,factory:human-owned --lock factory:in-progress' (#71), before today's step 1" \
  "LB_WO=factory:blocked,factory:human-owned lb_t first '$LB_OUT' '$LB_R'"
check "AC23 — the first step: exit 0 → yours, already locked, do not claim, go to 'Do your work'; exit 4 → 'Run now', take one with issue-claim, only in this case; exit 1 → forge error, quote it, stop, no label change" \
  "lb_t branches '$LB_OUT' '$LB_R'"
check "AC23 — today's steps keep their text (claim, hand-over, escalation, 'Do your work')" "lb_t kept '$LB_OUT' '$LB_R'"
check "AC23 — the rule after the steps: only issue-claim and the precheck's issue-take add factory:in-progress" "lb_t rule '$LB_OUT' '$LB_R'"
check "AC23 — no rendered SOUL, FLOW.md or automations.yaml holds an issue-labels command adding factory:in-progress" "lb_t noadd '$LB_OUT' '$LB_R'"
for t in "po|factory:intake" "spec|$SC,$RS" "spec-review|factory:spec-review" "gatekeeper|factory:gate" \
  "tests|factory:ready-for-tests" "dev|$RFD" "review|factory:in-review" "release|factory:ready-to-release"; do
  bot="${t%%|*}"; labs="${t#*|}"
  check "AC24 — $bot: the rendered SOUL holds 'python3 <home>/forge.py issue-taken -R <repo> --any $labs --without factory:blocked,factory:needs-human --lock factory:in-progress' (#61)$([ "$bot" = gatekeeper ] && echo ' (in Input 1 only)')" \
    "LB_WO=factory:blocked,factory:needs-human lb_t 'bot:$bot:$labs' '$LB_OUT' '$LB_R'"
  check "AC24 — $bot: the rendered SOUL holds 'python3 <home>/forge.py issue-taken -R <repo> --any $labs --without factory:blocked,factory:human-owned --lock factory:in-progress' (#71)$([ "$bot" = gatekeeper ] && echo ' (in Input 1 only)')" \
    "LB_WO=factory:blocked,factory:human-owned lb_t 'bot:$bot:$labs' '$LB_OUT' '$LB_R'"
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
check "AC27 — docs/how-it-works.md: the precheck takes the oldest free issue with the bot's label (not blocked) and locks it before the bot starts; the bot works on that issue" \
  "lb_t how '$KIT/docs/how-it-works.md'"
check "AC27 — docs/squad.md 'One issue at a time': the same, and issue-claim for a run started by hand" \
  "lb_t squad '$KIT/docs/squad.md'"
check "AC28 — docs/troubleshooting.md: 'A topic keeps \`factory:in-progress\` and no bot works on it' (run did not start or stopped early, remove by hand, #35, later topics not held back, taken.json)" \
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
