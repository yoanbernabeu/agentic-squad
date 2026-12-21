# Acceptance tests for #36: topics that wait for other topics (`Depends on #n`, factory:blocked).
# Sourced by tests/test.sh after tests/forge_helper.sh. Uses KIT, TMP, check/ok/ko, the example
# rendered in $TMP/out, the #16 helpers ($C/noshell.py), the #24 stubs and helpers (sa_home, sa_sh,
# sa_c, sa_rc, $SA_ROLES) and the #33 ones ($FG/bin/gh, fg_pre, $FG_R, $FG_SUP, $FG_AUTOS).
# Spec: specs/36-topic-dependencies.md. No network. Every check name starts with "#36 ACn".

echo "Topics that wait for other topics (#36)"
TD="$TMP/td"; mkdir -p "$TD/bin" "$TD/run" "$TD/fx"
TD_DEPS="$KIT/squad/deps.py"
TD_OUT="$TMP/out"
TD_R="$FG_R"

# --- The fake gh ------------------------------------------------------------------------------
# Logs its argv in $TD_LOG (one argument per line, then `---END---`). The fixture is chosen by the
# endpoint (the last argument, `/` turned into `_`) in $TD_FX: it prints <f> on stdout, <f>.err on
# stderr, and exits with <f>.exit (0 by default). No fixture: exit 97 (a test bug, never a 404).
cat > "$TD/bin/gh" <<'STUB'
#!/usr/bin/env bash
{ for a in "$@"; do printf '%s\n' "$a"; done; printf -- '---END---\n'; } >> "${TD_LOG:-/dev/null}"
f="${TD_FX:-/nonexistent}/$(printf '%s' "${!#}" | tr / _)"
[ -f "$f" ] || { echo "stub gh: no fixture for ${!#}" >&2; exit 97; }
cat "$f"
if [ -f "$f.err" ]; then cat "$f.err" >&2; fi
if [ -f "$f.exit" ]; then exit "$(cat "$f.exit")"; fi
exit 0
STUB
chmod +x "$TD/bin/gh"

# td_home <dir>: copies of forge.py, comments.py and deps.py (when it exists) and a GitHub forge.json.
td_home() {
  rm -rf "$1"; mkdir -p "$1"
  cp "$KIT/squad/forge.py" "$1/forge.py"; cp "$KIT/squad/comments.py" "$1/comments.py"
  if [ -f "$TD_DEPS" ]; then cp "$TD_DEPS" "$1/deps.py"; chmod 755 "$1/deps.py"; fi
  chmod 755 "$1/forge.py" "$1/comments.py"
  printf '%s\n' '{"type": "github", "url": "https://github.com"}' > "$1/forge.json"
}
td_home "$TD/home"

# --- Fixtures ---------------------------------------------------------------------------------
# td_mk <case> <json>: writes the fake gh's fixtures for one case, from a JSON description:
#   n (topic number, 12), assoc (the body's author_association; "-" leaves the key out), body,
#   topic: ok|fail|404|list|notjson, comments: [[assoc, body], ...]|fail|object|badutf8:<body>,
#   deps: {"<m>": open|completed|null|absent|not_planned|duplicate|pr|404|410|fail|list|notjson}.
cat > "$TD/mk.py" <<'PY'
import json, os, sys
d, spec = sys.argv[1], json.loads(sys.argv[2])
os.makedirs(d, exist_ok=True)
n = spec.get("n", 12)
def put(endpoint, out, err=None, code=None):
    f = os.path.join(d, endpoint.replace("/", "_"))
    open(f, "wb").write(out if isinstance(out, bytes) else out.encode())
    if err is not None:
        open(f + ".err", "w").write(err)
    if code is not None:
        open(f + ".exit", "w").write(str(code))
def kind(endpoint, k, obj):
    if k == "ok":
        put(endpoint, json.dumps(obj))
    elif k in ("404", "410"):
        put(endpoint, json.dumps({"message": "Not Found", "status": k}),
            f"gh: Not Found (HTTP {k})\n", 1)
    elif k == "fail":
        put(endpoint, "", "gh: Server Error (HTTP 502)\n", 1)
    elif k == "list":
        put(endpoint, "[]")
    elif k == "notjson":
        put(endpoint, "this is not json")
    else:
        raise SystemExit(f"mk.py: unknown kind {k}")
topic = {"number": n, "state": "open", "title": "t", "body": spec.get("body", ""),
         "labels": [{"name": "factory:intake"}, {"name": "factory:blocked"}],
         "user": {"login": "someone"}}
if spec.get("assoc", "OWNER") != "-":
    topic["author_association"] = spec.get("assoc", "OWNER")
kind(f"repos/o/r/issues/{n}", spec.get("topic", "ok"), topic)
c = spec.get("comments", [])
ce = f"repos/o/r/issues/{n}/comments"
if c == "fail":
    put(ce, "", "gh: Server Error (HTTP 500)\n", 1)
elif c == "object":
    put(ce, json.dumps({"message": "not a list"}))
elif isinstance(c, str) and c.startswith("badutf8:"):
    put(ce, b'[{"id": 1, "user": {"login": "a"}, "author_association": "OWNER", "created_at": "2026-01-01T00:00:00Z", "body": "'
        + c[8:].encode() + b' \xff\xfe bad"}]')
else:
    items = []
    for i, (a, b) in enumerate(c, 1):
        it = {"id": 1000 + i, "user": {"login": f"u{i}"}, "created_at": "2026-01-01T10:00:00Z",
              "updated_at": "2026-01-02T10:00:00Z" if i % 2 else "2026-01-01T10:00:00Z",
              "html_url": f"https://x/{i}", "body": b}
        if a != "-":
            it["author_association"] = a
        items.append(it)
    put(ce, json.dumps(items))
for m, k in spec.get("deps", {}).items():
    m = int(m)
    base = {"number": m, "title": f"dep {m}", "body": "", "labels": []}
    ep = f"repos/o/r/issues/{m}"
    if k == "open":
        kind(ep, "ok", {**base, "state": "open", "state_reason": None})
    elif k == "completed":
        kind(ep, "ok", {**base, "state": "closed", "state_reason": "completed"})
    elif k == "null":
        kind(ep, "ok", {**base, "state": "closed", "state_reason": None})
    elif k == "absent":
        kind(ep, "ok", {**base, "state": "closed"})
    elif k == "not_planned":
        kind(ep, "ok", {**base, "state": "closed", "state_reason": "not_planned"})
    elif k == "duplicate":
        kind(ep, "ok", {**base, "state": "closed", "state_reason": "duplicate"})
    elif k == "pr":
        kind(ep, "ok", {**base, "state": "open", "state_reason": None,
                        "pull_request": {"url": f"https://api.github.com/repos/o/r/pulls/{m}"}})
    else:
        kind(ep, k, base)
PY
td_mk() { rm -rf "$TD/fx/$1"; python3 "$TD/mk.py" "$TD/fx/$1" "$2"; }

# td <case> [args...]: runs `python3 <home>/forge.py issue-deps -R o/r 12` (or the args given) with
# the fake gh first in PATH and the case's fixtures. Writes $TD/run/<case>.{out,err,rc,log}.
td() {
  local n="$1" rc=0; shift
  local -a a=("$@"); [ ${#a[@]} -gt 0 ] || a=(issue-deps -R o/r 12)
  : > "$TD/run/$n.log"
  TD_LOG="$TD/run/$n.log" TD_FX="$TD/fx/$n" PATH="$TD/bin:$PATH" python3 "$TD/home/forge.py" "${a[@]}" \
    > "$TD/run/$n.out" 2> "$TD/run/$n.err" < /dev/null || rc=$?
  echo "$rc" > "$TD/run/$n.rc"
}
# td_direct <case> <out-name>: the same fixtures, deps.py run directly (`deps.py -R o/r 12`).
td_direct() {
  local n="$1" o="$2" rc=0
  : > "$TD/run/$o.log"
  TD_LOG="$TD/run/$o.log" TD_FX="$TD/fx/$n" PATH="$TD/bin:$PATH" python3 "$TD/home/deps.py" -R o/r 12 \
    > "$TD/run/$o.out" 2> "$TD/run/$o.err" < /dev/null || rc=$?
  echo "$rc" > "$TD/run/$o.rc"
}
td_rc()  { [ "$(cat "$TD/run/$1.rc")" = "$2" ]; }
td_empty() { [ ! -s "$TD/run/$1.$2" ]; }
# td_out <case> <line>...: stdout is exactly these lines (none: empty).
td_out() { local n="$1"; shift; if [ $# -eq 0 ]; then td_empty "$n" out; else cmp -s "$TD/run/$n.out" <(printf '%s\n' "$@"); fi; }
# td_calls <case> <call>...: the gh log is exactly these calls, in order. A call is `t` (the topic
# 12), `c` (its comments) or a number m (the issue m).
td_want() {
  local x; for x in "$@"; do
    case "$x" in
      t) printf 'api\nrepos/o/r/issues/12\n---END---\n' ;;
      c) printf 'api\n--paginate\nrepos/o/r/issues/12/comments\n---END---\n' ;;
      *) printf 'api\nrepos/o/r/issues/%s\n---END---\n' "$x" ;;
    esac
  done
}
td_calls() { local n="$1"; shift; cmp -s "$TD/run/$n.log" <(td_want "$@"); }
# td_prefix <case> <call>...: the gh log is a prefix (possibly empty) of these calls.
td_prefix() { local n="$1"; shift; local w; w="$(td_want "$@")"; local l; l="$(cat "$TD/run/$n.log")"; [ "${w#"$l"}" != "$w" ] || [ -z "$l" ]; }
# td_fail <case>: exit 1, empty stdout, exactly one stderr line, starting with `deps.py:`.
td_fail() { td_rc "$1" 1 && td_empty "$1" out && [ "$(wc -l < "$TD/run/$1.err")" = 1 ] && grep -q '^deps.py:' "$TD/run/$1.err"; }
td_ok() { td_rc "$1" 0 && td_empty "$1" err; }

# --- AC1: verb and calls ----------------------------------------------------------------------
td_mk ac1 '{"body": "Depends on #9, #3\nDepends on #5", "deps": {"3": "open", "5": "open", "9": "open"}}'
td ac1
check "#36 AC1 — forge.py issue-deps -R o/r 12: exit 0, calls exactly topic, --paginate comments, then each dependency in ascending order" \
  "td_ok ac1 && td_calls ac1 t c 3 5 9 && td_out ac1 '#3 open' '#5 open' '#9 open'"
td_direct ac1 ac1d
check "#36 AC1 — forge.py issue-deps gives the same stdout, stderr, exit code and gh calls as deps.py -R o/r 12" \
  "[ -f '$TD/home/deps.py' ] && for x in out err rc log; do cmp -s '$TD/run/ac1.'\$x '$TD/run/ac1d.'\$x || exit 1; done"
# The helper's own subprocess call, seen from inside: one argv list [python, <home>/deps.py, -R, o/r, 12].
cat > "$TD/spy.py" <<'PY'
import os, runpy, subprocess, sys
log = open(os.environ["SPY_LOG"], "a")
orig = subprocess.Popen.__init__
def init(self, args, *a, **k):
    shell = k.get("shell") or isinstance(args, (str, bytes)) or os.path.basename(str(list(args)[0])) in ("sh", "bash", "dash", "zsh", "ksh", "busybox")
    log.write(("SHELL " if shell else "ARGV ") + repr(args if isinstance(args, (str, bytes)) else [str(x) for x in args]) + "\n"); log.flush()
    return orig(self, args, *a, **k)
subprocess.Popen.__init__ = init
def nope(name):
    def f(*a, **k):
        log.write("SHELL " + name + "\n"); log.flush(); raise OSError(name)
    return f
os.system, os.popen = nope("os.system"), nope("os.popen")
sys.argv = sys.argv[1:]
runpy.run_path(sys.argv[0], run_name="__main__")
PY
: > "$TD/run/spy1.argv"; : > "$TD/run/spy1.log"
SPY_LOG="$TD/run/spy1.argv" TD_LOG="$TD/run/spy1.log" TD_FX="$TD/fx/ac1" PATH="$TD/bin:$PATH" \
  python3 "$TD/spy.py" "$TD/home/forge.py" issue-deps -R o/r 12 > "$TD/run/spy1.out" 2>/dev/null < /dev/null || true
check "#36 AC1 — forge.py runs [python3, <home>/deps.py, -R, o/r, 12] as an argv list, no shell" \
  "! grep -q '^SHELL' '$TD/run/spy1.argv' && [ \"\$(grep -c '^ARGV' '$TD/run/spy1.argv')\" = 1 ] && python3 -c 'import ast,sys,os; a=ast.literal_eval(open(sys.argv[1]).read().split(\" \",1)[1]); assert os.path.basename(a[0]).startswith(\"python\") and a[1:]==[sys.argv[2],\"-R\",\"o/r\",\"12\"], a' '$TD/run/spy1.argv' '$TD/home/deps.py'"
check "#36 AC1 — the usage header of forge.py lists 'issue-deps -R <repo> <n>'" \
  "grep -Eq '^ +issue-deps +-R <repo> <n>' '$KIT/squad/forge.py'"
check "#36 AC1 — squad/deps.py exists, starts with #!/usr/bin/env python3 and is executable" \
  "[ -x '$TD_DEPS' ] && head -n1 '$TD_DEPS' | grep -qx '#!/usr/bin/env python3'"
check "#36 AC1 — the example render ships deps.py next to comments.py, identical, mode 0755" \
  "[ -f '$TD_DEPS' ] && cmp -s '$TD_DEPS' '$TD_OUT/deps.py' && [ \"\$(stat -c %a '$TD_OUT/deps.py')\" = 755 ]"
k=0
td_bad() { # label, args...: exit 2, nothing on stdout, a 'forge: ' line, no gh call
  local label="$1"; shift; k=$((k + 1)); td_mk "u$k" '{}'; td "u$k" "$@"
  check "#36 AC1 — usage error ($label): exit 2, empty stdout, no gh call" \
    "td_rc u$k 2 && td_empty u$k out && td_empty u$k log && grep -q '^forge: ' '$TD/run/u$k.err' && ! grep -q 'unknown verb' '$TD/run/u$k.err'"
}
td_bad "bad repo o" issue-deps -R o 12
td_bad "bad repo ../r" issue-deps -R ../r 12
td_bad "number 012" issue-deps -R o/r 012
td_bad "number 0" issue-deps -R o/r 0
td_bad "number x" issue-deps -R o/r x
td_bad "no number" issue-deps -R o/r
td_bad "an extra argument" issue-deps -R o/r 12 13
td_bad "-R not right after the verb" issue-deps 12 -R o/r
# deps.py itself refuses the same way.
if [ -f "$TD/home/deps.py" ]; then
  for bad in "-R o 12" "-R o/r 012" "-R o/r" "o/r 12"; do
    k=$((k + 1)); : > "$TD/run/d$k.log"; rc=0
    # shellcheck disable=SC2086
    TD_LOG="$TD/run/d$k.log" PATH="$TD/bin:$PATH" python3 "$TD/home/deps.py" $bad > "$TD/run/d$k.out" 2>/dev/null < /dev/null || rc=$?
    check "#36 AC1 — deps.py $bad: exit 2, no gh call" "[ $rc = 2 ] && td_empty d$k out && td_empty d$k log"
  done
else
  ko "#36 AC1 — deps.py with a bad repo or number: exit 2, no gh call (squad/deps.py is missing)"
fi

# --- AC2: output ------------------------------------------------------------------------------
td_mk ac2 '{"body": "Depends on #13, #11, #9, #7, #5, #3", "deps": {"3": "open", "5": "completed", "7": "not_planned", "9": "duplicate", "11": "404", "13": "pr"}}'
td ac2
check "#36 AC2 — open/completed/not planned/duplicate/404/pull request: exit 0, exactly '#3 open' … '#13 not-found', ascending" \
  "td_rc ac2 0 && td_out ac2 '#3 open' '#5 completed' '#7 not-planned' '#9 not-planned' '#11 not-found' '#13 not-found' && td_calls ac2 t c 3 5 7 9 11 13"
td_mk ac2b '{"body": "Depends on #3, #4, #5", "deps": {"3": "null", "4": "absent", "5": "410"}}'
td ac2b
check "#36 AC2 — closed with state_reason null or absent → completed; HTTP 410 → not-found" \
  "td_rc ac2b 0 && td_out ac2b '#3 completed' '#4 completed' '#5 not-found'"
td_mk ac2c '{"body": "Nothing to wait for.", "comments": [["OWNER", "Looks good"]]}'
td ac2c
check "#36 AC2 — a topic with no trusted dependency prints nothing and exits 0 (after the topic and comments calls)" \
  "td_ok ac2c && td_out ac2c && td_calls ac2c t c"

# --- AC3: syntax accepted ---------------------------------------------------------------------
k=0
td_syn() { # label, body (printf %b), numbers read (space-separated, may be empty)
  k=$((k + 1)); local body; body="$(printf '%b' "$2")"
  local spec; spec="$(python3 -c 'import json,sys; print(json.dumps({"body": sys.argv[1], "deps": {m: "open" for m in ("33","34","35")}}))' "$body")"
  td_mk "s$k" "$spec"; td "s$k"
  local -a want=() lines=(); local m
  for m in $3; do want+=("$m"); lines+=("'#$m open'"); done
  check "#36 AC3 — $1 → ${3:-nothing}" "td_ok s$k && td_out s$k ${lines[*]} && td_calls s$k t c ${want[*]}"
}
td_syn '"Depends on #33"' 'Depends on #33' 33
td_syn '"depends on #33" (lower case)' 'depends on #33' 33
td_syn '"DEPENDS ON #33" (upper case)' 'DEPENDS ON #33' 33
td_syn '"Depends on: #33"' 'Depends on: #33' 33
td_syn '" Depends on #33" (1 leading space)' ' Depends on #33' 33
td_syn '"   Depends on #33" (3 leading spaces)' '   Depends on #33' 33
td_syn '"    Depends on #33" (4 leading spaces: an indented code block)' 'Text.\n\n    Depends on #33' ''
td_syn '"<TAB>Depends on #33" (a leading tab)' 'Text.\n\n\tDepends on #33' ''
td_syn '"- Depends on #33"' '- Depends on #33' 33
td_syn '"* Depends on #33"' '* Depends on #33' 33
td_syn '"Depends on #33, #34"' 'Depends on #33, #34' '33 34'
td_syn '"Depends on #33 and #34"' 'Depends on #33 and #34' '33 34'
td_syn '"Depends on #33, #34 and #35."' 'Depends on #33, #34 and #35.' '33 34 35'
td_syn '"Depends on #33 #34"' 'Depends on #33 #34' '33 34'
td_syn '"Depends on #33 (the forge helper)" (the list stops at the first non-reference)' 'Depends on #33 (the forge helper)' 33
td_syn '"Depends on #33 and the docs of #12"' 'Depends on #33 and the docs of #12' 33
td_syn '"Depends on #33 and the docs of #34" (stops at "the")' 'Depends on #33 and the docs of #34' 33
td_syn '"This depends on #33" (the line must start with it)' 'This depends on #33' ''
td_syn '"Depends on o/r#33" (another repo)' 'Depends on o/r#33' ''
td_syn '"Depends on other/repo#33" (another repo)' 'Depends on other/repo#33' ''
td_syn '"Depends on https://github.com/o/r/issues/33" (only #n is read)' 'Depends on https://github.com/o/r/issues/33' ''
td_syn '"Depends on #033"' 'Depends on #033' ''
td_syn '"Depends on #0"' 'Depends on #0' ''
td_syn '"Depends on #33a"' 'Depends on #33a' ''
td_syn '"Depends on #33_"' 'Depends on #33_' ''
td_syn '"> Depends on #33" (a quote)' '> Depends on #33' ''
td_syn '"Depends on #33" inside a ``` fenced code block' 'Before.\n```\nDepends on #33\n```\nAfter.' ''
td_syn '"Depends on #33" inside a ~~~ fenced code block' 'Before.\n~~~\nDepends on #33\n~~~\nAfter.' ''
td_syn '"Depends on #34" after a closed fence is read again' '```\nDepends on #33\n```\nDepends on #34' 34
td_syn '"<!-- Depends on #33 -->" (a one-line HTML comment)' '<!-- Depends on #33 -->' ''
td_syn '"Depends on #33" between "<!--" and "-->" (a multi-line HTML comment)' 'Text.\n<!--\nDepends on #33\n-->\nMore.' ''
td_syn '"Depends on #34" after a multi-line HTML comment is read again' '<!-- note\nDepends on #33\nend -->\nDepends on #34' 34
td_syn 'several lines add up, a number given twice is listed once' 'Depends on #34\nSome text.\nDepends on #33, #34' '33 34'
td_syn 'CRLF line ends' 'Intro\r\nDepends on #33\r\n' 33

# --- AC4: self-reference ----------------------------------------------------------------------
td_mk ac4 '{"body": "Depends on #12, #3", "deps": {"3": "open"}}'
td ac4
check "#36 AC4 — 'Depends on #12, #3' on #12: only '#3 open', and repos/o/r/issues/12 is called once" \
  "td_ok ac4 && td_out ac4 '#3 open' && td_calls ac4 t c 3"

# --- AC5: trusted body ------------------------------------------------------------------------
for a in OWNER MEMBER COLLABORATOR; do
  td_mk "ac5$a" "{\"assoc\": \"$a\", \"body\": \"Depends on #3\", \"deps\": {\"3\": \"open\"}}"; td "ac5$a"
  check "#36 AC5 — body by $a: '#3 open'" "td_ok ac5$a && td_out ac5$a '#3 open' && td_calls ac5$a t c 3"
done
for a in CONTRIBUTOR FIRST_TIME_CONTRIBUTOR FIRST_TIMER NONE owner; do
  td_mk "ac5$a" "{\"assoc\": \"$a\", \"body\": \"Depends on #3\", \"deps\": {\"3\": \"open\"}}"; td "ac5$a"
  check "#36 AC5 — body by $a: empty output, exit 0, #3 never fetched" "td_ok ac5$a && td_out ac5$a && td_calls ac5$a t c"
done
td_mk ac5absent '{"assoc": "-", "body": "Depends on #3", "deps": {"3": "open"}}'; td ac5absent
check "#36 AC5 — body with no author_association: empty output, exit 0, #3 never fetched" "td_ok ac5absent && td_out ac5absent && td_calls ac5absent t c"
td_mk ac5null '{"assoc": null, "body": "Depends on #3", "deps": {"3": "open"}}'; td ac5null
check "#36 AC5 — body with author_association null: empty output, exit 0, #3 never fetched" "td_ok ac5null && td_out ac5null && td_calls ac5null t c"

# --- AC6: trusted comments --------------------------------------------------------------------
TD6='{"assoc": "NONE", "body": "Depends on #7", "comments": [["OWNER", "Depends on #3"], ["NONE", "Depends on #4"], ["CONTRIBUTOR", "Depends on #5"], ["MEMBER", "Depends on #6"]], "deps": {"3": "open", "4": "open", "5": "open", "6": "open", "7": "open"}}'
td_mk ac6 "$TD6"; td ac6
check "#36 AC6 — untrusted body, comments by OWNER/NONE/CONTRIBUTOR/MEMBER: lists #3 and #6 only, #4 and #5 never fetched" \
  "td_ok ac6 && td_out ac6 '#3 open' '#6 open' && td_calls ac6 t c 3 6"
td_mk ac6c '{"assoc": "NONE", "body": "", "comments": [["COLLABORATOR", "Depends on #8"], ["-", "Depends on #9"]], "deps": {"8": "open", "9": "open"}}'; td ac6c
check "#36 AC6 — a COLLABORATOR comment counts, a comment with no author_association does not" \
  "td_ok ac6c && td_out ac6c '#8 open' && td_calls ac6c t c 8"
cat > "$TD/imports.py" <<'PY'
import ast, sys
tree = ast.parse(open(sys.argv[1], encoding="utf-8").read())
names = set()
for node in ast.walk(tree):
    if isinstance(node, ast.ImportFrom) and node.module == "comments":
        names |= {a.name for a in node.names}
    if isinstance(node, ast.Import):
        names |= {"*" for a in node.names if a.name == "comments"}
    if isinstance(node, (ast.Assign, ast.AnnAssign)):
        for t in (node.targets if isinstance(node, ast.Assign) else [node.target]):
            assert not (isinstance(t, ast.Name) and t.id == "TRUSTED"), "TRUSTED is defined in deps.py"
    if isinstance(node, ast.Constant) and node.value in ("OWNER", "MEMBER", "COLLABORATOR"):
        raise AssertionError(f"deps.py spells {node.value!r}: the trust list is copied")
assert names & {"TRUSTED", "trusted", "*"}, f"TRUSTED/trusted not imported from comments: {names}"
assert names & {"fetch", "*"}, f"fetch not imported from comments: {names}"
PY
check "#36 AC6 — deps.py imports TRUSTED/trusted and fetch from comments.py and does not copy the trust list" \
  "[ -f '$TD_DEPS' ] && python3 '$TD/imports.py' '$TD_DEPS'"
# Run time: in a home whose comments.py also trusts CONTRIBUTOR, the CONTRIBUTOR comment counts.
td_home "$TD/home6"; sed -i 's/^TRUSTED = frozenset({"OWNER", "MEMBER", "COLLABORATOR"})$/TRUSTED = frozenset({"OWNER", "MEMBER", "COLLABORATOR", "CONTRIBUTOR"})/' "$TD/home6/comments.py"
rc=0; : > "$TD/run/ac6m.log"
TD_LOG="$TD/run/ac6m.log" TD_FX="$TD/fx/ac6" PATH="$TD/bin:$PATH" python3 "$TD/home6/forge.py" issue-deps -R o/r 12 > "$TD/run/ac6m.out" 2>/dev/null < /dev/null || rc=$?
echo $rc > "$TD/run/ac6m.rc"
check "#36 AC6 — control: the trust test is comments.py's own (widening TRUSTED there makes the CONTRIBUTOR comment count)" \
  "grep -q CONTRIBUTOR '$TD/home6/comments.py' && td_rc ac6m 0 && td_out ac6m '#3 open' '#5 open' '#6 open'"

# --- AC7: comments as well as body ------------------------------------------------------------
td_mk ac7 '{"body": "Depends on #3", "comments": [["OWNER", "Depends on #4 (edited: was #5)"]], "deps": {"3": "open", "4": "completed"}}'; td ac7
check "#36 AC7 — trusted body 'Depends on #3' and trusted (edited) comment 'Depends on #4': both listed, as the comment reads now" \
  "td_ok ac7 && td_out ac7 '#3 open' '#4 completed' && td_calls ac7 t c 3 4"

# --- AC8: failure, nothing printed ------------------------------------------------------------
td_f() { # label, spec: exit 1, nothing on stdout, one 'deps.py:' line on stderr
  k=$((k + 1)); td_mk "f$k" "$2"; td "f$k"
  check "#36 AC8 — $1: exit 1, empty stdout, one stderr line starting 'deps.py:'" "td_fail f$k"
}
td_f "gh fails on the topic (HTTP 502)" '{"topic": "fail", "body": "Depends on #3", "deps": {"3": "open"}}'
td_f "gh fails on the comments" '{"body": "Depends on #3", "comments": "fail", "deps": {"3": "open"}}'
td_f "gh fails on one dependency" '{"body": "Depends on #3, #4", "deps": {"3": "open", "4": "fail"}}'
td_f "topic JSON of the wrong shape (an array)" '{"topic": "list", "deps": {}}'
td_f "topic output is not JSON" '{"topic": "notjson", "deps": {}}'
td_f "comments JSON of the wrong shape (an object)" '{"body": "Depends on #3", "comments": "object", "deps": {"3": "open"}}'
td_f "dependency JSON of the wrong shape (an array)" '{"body": "Depends on #3, #4", "deps": {"3": "open", "4": "list"}}'
td_f "dependency output is not JSON" '{"body": "Depends on #3", "deps": {"3": "notjson"}}'
td_f "a 404 on the topic itself is a failure, not an empty list" '{"topic": "404", "deps": {}}'
td_f "a 410 on the topic itself is a failure" '{"topic": "410", "deps": {}}'

# --- AC9: no text reaches a command -----------------------------------------------------------
TD_PWN="$TD/pwned"
TD9_BODY="$(printf 'Depends on #3; rm -rf ~\nDepends on $(touch %s)\nDepends on `touch %s`\n%s\n' "$TD_PWN" "$TD_PWN" "$(head -c 10000 /dev/zero | tr '\0' x)")"
td_mk ac9 "$(python3 -c 'import json,sys; print(json.dumps({"body": sys.argv[1], "deps": {"3": "open"}}))' "$TD9_BODY")"
: > "$TD/run/spy9.argv"; : > "$TD/run/ac9.log"; rc=0
SPY_LOG="$TD/run/spy9.argv" TD_LOG="$TD/run/ac9.log" TD_FX="$TD/fx/ac9" PATH="$TD/bin:$PATH" \
  python3 "$TD/spy.py" "$TD/home/deps.py" -R o/r 12 > "$TD/run/ac9.out" 2> "$TD/run/ac9.err" < /dev/null || rc=$?
echo $rc > "$TD/run/ac9.rc"
check "#36 AC9 — hostile body (;, \$(…), backticks, a 10 000-character line): exit 0, '#3 open', the gh calls of AC1 only, no shell, nothing created" \
  "[ -f '$TD/home/deps.py' ] && td_rc ac9 0 && td_out ac9 '#3 open' && td_calls ac9 t c 3 && ! grep -q '^SHELL' '$TD/run/spy9.argv' && [ ! -e '$TD_PWN' ] && ! grep -q Traceback '$TD/run/ac9.err'"
td_mk ac9u "$(python3 -c 'import json,sys; print(json.dumps({"body": sys.argv[1], "comments": "badutf8:Depends on #4", "deps": {"3": "open", "4": "open"}}))' "$TD9_BODY")"
: > "$TD/run/spy9u.argv"; : > "$TD/run/ac9u.log"; rc=0
SPY_LOG="$TD/run/spy9u.argv" TD_LOG="$TD/run/ac9u.log" TD_FX="$TD/fx/ac9u" PATH="$TD/bin:$PATH" \
  python3 "$TD/spy.py" "$TD/home/deps.py" -R o/r 12 > "$TD/run/ac9u.out" 2> "$TD/run/ac9u.err" < /dev/null || rc=$?
echo $rc > "$TD/run/ac9u.rc"
check "#36 AC9 — invalid UTF-8 in a comment: exit 0 or 1, never a traceback, no shell, only AC1 calls" \
  "[ -f '$TD/home/deps.py' ] && { td_rc ac9u 0 || td_rc ac9u 1; } && ! grep -q Traceback '$TD/run/ac9u.err' && ! grep -q '^SHELL' '$TD/run/spy9u.argv' && td_prefix ac9u t c 3 && [ ! -e '$TD_PWN' ]"
sed 's/^bad = sorted(m for m in mods if m not in sys.stdlib_module_names)$/bad = sorted(m for m in mods if m not in sys.stdlib_module_names and m != "comments")/' "$C/noshell.py" > "$TD/noshell.py"
check "#36 AC9 — deps.py passes the no-shell scan of #16 AC14 (standard library and comments.py only)" \
  "[ -f '$TD_DEPS' ] && grep -q 'm != \"comments\"' '$TD/noshell.py' && python3 '$TD/noshell.py' '$TD_DEPS'"

# --- AC10: the label --------------------------------------------------------------------------
check "#36 AC10 — the rendered labels.yaml holds factory:blocked, colour e4e669, with the spec's description" \
  "python3 -c 'import yaml,sys; l=yaml.safe_load(open(sys.argv[1]))[\"labels\"]; assert {\"name\": \"factory:blocked\", \"color\": \"e4e669\", \"description\": \"Waits for another topic to ship (Depends on #n)\"} in l' '$TD_OUT/labels.yaml'"
H36="$(sa_home)"; sa_sh td10r "$H36" render.sh "$(sa_c plain)"
for r in $SA_ROLES; do mkdir -p "$H36.bots/$r"; done
: > "$H36.log"; sa_sh td10 "$H36" apply.sh
check "#36 AC10 — apply.sh creates it through forge.py label-create: 'gh label create factory:blocked -R o/plain --color e4e669 --description … --force'" \
  "[ \$(sa_rc td10r) = 0 ] && [ \$(sa_rc td10) = 0 ] && grep -qxF \"\$(printf 'gh\tlabel\tcreate\tfactory:blocked\t-R\to/plain\t--color\te4e669\t--description\tWaits for another topic to ship (Depends on #n)\t--force')\" '$H36.log'"

# --- AC11: every work precheck skips a blocked topic ------------------------------------------
td_searches=("label:$FG_SUP -label:$FG_SUP:triaged,factory:blocked,factory:human-owned" "label:factory:intake -label:factory:in-progress,factory:blocked"
  "label:factory:ready-for-spec,factory:spec-changes -label:factory:in-progress,factory:blocked" "label:factory:spec-review -label:factory:in-progress,factory:blocked"
  "label:factory:gate -label:factory:in-progress,factory:blocked" "-"
  "label:factory:ready-for-tests -label:factory:in-progress,factory:blocked" "label:factory:ready-for-dev -label:factory:in-progress,factory:blocked"
  "label:factory:in-review -label:factory:in-progress,factory:blocked" "label:factory:ready-to-release -label:factory:in-progress,factory:blocked")
for i in $(seq 0 9); do
  name="${FG_AUTOS[$i]#*|}"
  [ "$i" = 5 ] && continue
  fg_pre "td${i}" "$i" $'12\n' 0
  if [ "$i" = 0 ]; then
    # #71 AC2 appends factory:human-owned: the list must name factory:blocked, wherever it sits.
    check "#36 AC11 — $name: the precheck's --without list names factory:blocked" \
      "grep -qE -- '--without (\\S+,)?factory:blocked(,\\S+)? \\|' '$FG/run/td${i}.pre'"
    check "#36 AC11 — $name: one gh call, the #33 AC10 argv with '${td_searches[$i]#* }' in the search" \
      "fg_log_is td${i} issue list -R $FG_R --state open --search '${td_searches[$i]}' --json number -q .[0].number"
  else
    # #41 AC21: the precheck is issue-take, which skips factory:blocked with its --without list
    # (and factory:in-progress as its --lock); a blocked issue is never taken (#41 AC4, AC21).
    check "#36 AC11 — $name: the precheck skips factory:blocked (#41's issue-take … --without <a list naming factory:blocked> --lock factory:in-progress)" \
      "grep -qF -- ' issue-take -R $FG_R --any ' '$FG/run/td${i}.pre' && grep -qE -- '--without (\\S+,)?factory:blocked(,\\S+)? --lock factory:in-progress\$' '$FG/run/td${i}.pre'"
  fi
done
# The Relay precheck must keep picking up a blocked topic's answer: it may skip only the issues
# locked by factory:in-progress (#40), never factory:blocked ones.
td_relay_ok() { # td_relay_ok PRECHECK OUT: the #33 Relay precheck, with ' --without factory:in-progress' (#40) or ' --without factory:in-progress,factory:human-owned' (#71), or without
  local base="python3 $2/forge.py issue-count -R $FG_R --with factory:needs-human --any human:go,human:no-go"
  [ "$1" = "$base | grep -qv '^0\$'" ] || [ "$1" = "$base --without factory:in-progress | grep -qv '^0\$'" ] || [ "$1" = "$base --without factory:in-progress,factory:human-owned | grep -qv '^0\$'" ]
}
td_relay_without() { # td_relay_without PRECHECK: no --without, or one whose labels are factory:in-progress (#40) and factory:human-owned (#71) only
  python3 - "$1" <<'PY'
import re, sys
w = re.findall(r"--without(?:=|\s+)(\S*)", sys.argv[1])
assert len(w) <= 1, w
names = w[0].split(",") if w else []
assert "factory:blocked" not in names and set(names) <= {"factory:in-progress", "factory:human-owned"}, w
PY
}
check "#36 AC11 — Relay human decisions: the precheck is the #33 one byte for byte, or the same with ' --without factory:in-progress' (#40) or ' --without factory:in-progress,factory:human-owned' (#71) before '| grep'" \
  "td_relay_ok \"\$(yq -r '.automations[5].precheck' '$TD_OUT/automations.yaml')\" '$TD_OUT'"
check "#36 AC11 — exactly nine prechecks name factory:blocked" \
  "[ \"\$(yq -r '.automations[].precheck' '$TD_OUT/automations.yaml' | grep -c 'factory:blocked')\" = 9 ]"

# --- AC12-16: the rendered SOULs --------------------------------------------------------------
cat > "$TD/soul.py" <<'PY'
import pathlib, re, sys
out, repo, what = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
F = f"python3 {out}/forge.py "
SHARED = "## Rules shared by the whole squad"
def norm(s): return " ".join(s.split())
def soul(bot): return (out / "bots" / bot / "SOUL.md").read_text(encoding="utf-8")
def own(bot): return soul(bot).split(SHARED, 1)[0]
def shared(bot):
    t = soul(bot); assert SHARED in t, f"{bot}: no shared rules"; return t.split(SHARED, 1)[1]
ROLES = sorted(p.parent.name for p in out.glob("bots/*/SOUL.md") if p.parent.name != "foreman")
assert len(ROLES) == 9 and "discovery" in ROLES, ROLES
# #36 AC12: step 1 reads "the oldest one with your input label and **without** `factory:in-progress` **or** `factory:blocked`".
STEP1 = "the oldest one with your input label and **without** `factory:in-progress` **or** `factory:blocked`"
RULE = ("A topic labelled `factory:blocked` is never taken from an input label (protocol step 1). "
        "Only these actions touch it: the gatekeeper relays a human decision on it; po finishes the intake "
        "that blocked it (the re-check, then the brief and handover if no dependency is open any more); "
        "release and the gatekeeper run the waiting-topics scan on it (comment, ask for a human, remove the "
        "label); discovery links a feedback issue that duplicates it (the comment on it and the one-line body "
        "link `#<s>`, discovery step 5). These actions are not work on the topic: do them.")

def items(text):
    """List items (with their continuation lines), whitespace collapsed."""
    return [norm(x) for x in re.split(r"\n(?=\s*(?:[-*]|\d+\.) )", text)]

def find(text, s, start=0):
    i = text.find(s, start)
    assert i >= 0, f"missing (after {start}) {s!r}"
    return i

def scan_block(bot):
    """The waiting-topics scan: from the issue-list call just before the first `issue-deps ... <b>`
    to the end of the line holding `issue-labels ... <b> --remove factory:blocked`."""
    t = own(bot)
    d = find(t, F + f"issue-deps -R {repo} <b>")
    s = t.rfind(F + f"issue-list -R {repo}", 0, d)
    assert s >= 0, f"{bot}: no issue-list before the scan's issue-deps"
    e = find(t, F + f"issue-labels -R {repo} <b> --remove factory:blocked", d)
    e = t.find("\n", e); e = len(t) if e < 0 else e
    return s, t[s:e]

def flat(block):
    lines = [re.sub(r"^\s*(?:[-*]|\d+\.)\s+", "", l).strip() for l in block.split("\n")]
    s = norm(" ".join(lines))
    return s.replace("### 🚀 release — Unblocked", "### X — Unblocked").replace("### 🛡️ gatekeeper — Unblocked", "### X — Unblocked")

if what == "step1":
    for b in ROLES: assert STEP1 in norm(shared(b)), f"{b}: step 1"
elif what == "rule":
    # #35 AC24 adds one item to the rule's list (the gatekeeper's stale-lock scan), before "These
    # actions are not work on the topic": the rule is compared with that item taken out, the
    # whitespace, `.` and `;` aside.
    STALE = re.compile(re.escape(
        'the gatekeeper\'s stale-lock scan brings a stale lock on it to {{owner}} (a "Needs a human", '
        'or a "Stale lock" notice when an earlier question waits) and acts on {{owner}}\'s decision (Go '
        'releases the lock, No-go keeps it, a Go in Orca after a "Stale lock" notice releases the lock '
        'only, and only if it is still the lock the notice named), never removing `factory:blocked`;'
    ).replace(re.escape("{{owner}}"), r"[^()]+?"))
    squash = lambda s: re.sub(r"[\s.;]", "", s)
    for b in ROLES:
        s = norm(shared(b)); found = STALE.findall(s)
        assert len(found) <= 1, f"{b}: the stale-lock item more than once"
        if found:
            s = s.replace(found[0], "")
        assert squash(RULE) in squash(s), f"{b}: blocked rule"
elif what == "nowords":
    for b in ROLES:
        for x in re.split(r"(?<=[.!?:;])\s+|\n", soul(b)):
            x = x.lower()
            assert not ("blocked" in x and ("never worked on" in x or "one exception" in x)), f"{b}: {x!r}"
elif what == "nodepline":
    for b in ROLES:
        paras = [p for p in re.split(r"\n\s*\n", shared(b)) if "case ignored" in p and "depends on" in p.lower()]
        assert len(paras) == 1, f"{b}: {len(paras)} paragraphs hold the no-'depends on' rule"
        p = norm(paras[0])
        for w in ("issue bodies", "PR bodies", "3 spaces", "case ignored", "`>`"):
            assert w in p, f"{b}: rule lacks {w!r}: {p}"
        assert re.search(r"`-\s?`", p) and re.search(r"`\*\s?`", p), f"{b}: rule lacks `- ` / `* `"
        assert re.search(r"depends on", p, re.I) and "discovery" in p, f"{b}: rule lacks 'depends on' or discovery's body"
elif what == "depsrule":
    for b in ROLES:
        sh = shared(b)
        assert F + f"issue-deps -R {repo} <n>" in sh, f"{b}: no issue-deps command in the shared rules"
elif what == "discovery5":
    t = own("discovery")
    m = re.search(r"^5\. .*?(?=^\S|\Z)", t, re.M | re.S)
    assert m, "no step 5"
    s = m.group(0)
    for w in ("#<t>", "#<s>", F + f"issue-view -R {repo} <t>", F + f"issue-body -R {repo} <t> --body-file <file>",
              "comment there", "append one line with the link `#<s>`"):
        assert w in s, f"step 5 lacks {w!r}"
    assert "blocked" not in s.lower(), "step 5 has an exception for a blocked topic"
elif what == "po":
    t = own("po")
    deps = F + f"issue-deps -R {repo} <n>"
    i1 = find(t, deps)
    assert i1 < find(t, "restate"), "issue-deps does not come before step 1 (reading and restating)"
    i2 = find(t, F + f"issue-labels -R {repo} <n> --add factory:blocked", i1)
    i3 = find(t, deps, i2 + 1)
    i4 = find(t, "### 🧭 po — Waiting", i3)
    find(t, F + f"issue-labels -R {repo} <n> --remove factory:in-progress`", i4)
elif what == "po-handover":
    assert F + f"issue-labels -R {repo} <n> --remove factory:intake,factory:in-progress,factory:blocked --add factory:needs-human" in own("po")
elif what == "po-evidence":
    assert any(all(w in i for w in ("**Evidence**", "not-planned", "not-found")) for i in items(own("po"))), "no item naming not-planned/not-found in the Evidence"
elif what == "po-stay":
    its = items(own("po"))
    assert any("### 🧭 po — Waiting" in i and "by itself" in i and "no brief" in i for i in its), "Waiting item: no 'by itself' or 'no brief'"
    assert any("`factory:intake`" in i and "`factory:blocked`" in i and "stay" in i for i in its), "intake and blocked do not stay"
elif what == "po-fail":
    its = items(own("po"))
    assert any("fails" in i and "no brief" in i and "no `factory:blocked`" in i and "escalate" in i.lower() for i in its), "no 'issue-deps fails: no brief, no factory:blocked, escalate' item"
    assert any("second call fails" in i and "remove `factory:blocked`" in i for i in its), "no 'the second call fails: remove factory:blocked again' item"
elif what.startswith("scan:"):
    b = what.split(":")[1]
    s, blk = scan_block(b)
    n = norm(blk)
    if b == "release":
        assert s > find(own(b), "**Close the loop**"), "the scan is not after Close the loop"
        head = "### 🚀 release — Unblocked"
    else:
        t = own(b)
        assert s > find(t, "`human:no-go`") and s > find(t, F + f"issue-close -R {repo} <s> --reason not-planned"), "the scan is not after the no-go feedback issues"
        head = "### 🛡️ gatekeeper — Unblocked"
    for w in ("factory:blocked", F + f"issue-deps -R {repo} <b>", "prints nothing", "no comment",
              "**Rule:** `none: dependency closed as not planned`",
              "which this topic depends on, was closed as not planned: should this topic go on without it?",
              "it loses `factory:blocked` and resumes at `<step>`", "it is closed as not planned",
              "<!-- factory:next=<step> -->", "<!-- factory:unblock -->", "`factory:intake`",
              F + f"issue-labels -R {repo} <b> --add factory:needs-human", "Orca",
              "already carries `factory:needs-human`", head,
              F + f"issue-labels -R {repo} <b> --remove factory:blocked"):
        assert w in n, f"{b}: the scan lacks {w!r}"
elif what == "same":
    a, b = flat(scan_block("release")[1]), flat(scan_block("gatekeeper")[1])
    assert a == b, f"the scans differ:\n{a}\n---\n{b}"
elif what.startswith("order:"):
    b = what.split(":")[1]
    n = norm(scan_block(b)[1])
    pos = 0
    for w in ("prints nothing", "` open`", "` not-planned`", "already carries `factory:needs-human`", "Unblocked"):
        i = n.find(w, pos)
        assert i >= 0, f"{b}: {w!r} missing or out of order"
        pos = i + len(w)
elif what == "relay":
    t = own("gatekeeper")
    sec = t[find(t, "**Input 2"):find(t, "**My escalations**")]
    n = norm(sec)
    assert "<!-- factory:unblock -->" in n, "Input 2 lacks the unblock marker"
    # The unblock command removes factory:needs-human, human:go and factory:blocked, and may also
    # remove the factory:in-progress lock (#40); nothing else, each once.
    UNBLOCK = ({"factory:needs-human", "human:go", "factory:blocked"},
               {"factory:needs-human", "human:go", "factory:blocked", "factory:in-progress"})
    rems = [m.group(1).split(",") for m in re.finditer(re.escape(F + f"issue-labels -R {repo} <") + r"[a-z]+" + r"> --remove (\S+) --add <next>", n)]
    assert any(len(r) == len(set(r)) and set(r) in UNBLOCK for r in rems), "Input 2 lacks the one issue-labels command"
    sents = re.split(r"(?<=[.!?])\s+", n)
    assert any("never" in s and "factory:blocked" in s and "marker" in s for s in sents), "no 'without the marker, factory:blocked is never removed'"
else:
    raise SystemExit(f"unknown check {what}")
PY
ts() { python3 "$TD/soul.py" "$TD_OUT" "$TD_R" "$1"; }

check "#36 AC12 — every SOUL but the foreman's (discovery included): protocol step 1 reads 'without factory:in-progress or factory:blocked'" "ts step1"
check "#36 AC12 — every SOUL but the foreman's: the blocked rule, word for word (whitespace collapsed)" "ts rule"
check "#36 AC12 — no rendered SOUL says a blocked topic is 'never worked on' or has 'one exception'" "ts nowords && ts rule"
check "#36 AC12 — every SOUL but the foreman's: one rule, no 'depends on' line in issue bodies, PR bodies… (3 spaces, - , * , case ignored), untrusted text quoted with '>'" "ts nodepline"
check "#36 AC12 — every SOUL but the foreman's: dependencies are read only with forge.py issue-deps -R <repo> <n>" "ts depsrule"
check "#36 AC12 — the rendered discovery SOUL keeps step 5 (comment on #<t>, issue-body link line #<s>) with no exception for a blocked topic" "ts discovery5"
check "#36 AC12 — the foreman's SOUL has no shared rules" "! grep -q 'Rules shared by the whole squad' '$TD_OUT/bots/foreman/SOUL.md'"

check "#36 AC13 — po: issue-deps before step 1, then --add factory:blocked, the second issue-deps, the 'Waiting' comment and the release of factory:in-progress, in this order" "ts po"
check "#36 AC13 — po: the Waiting branch writes no brief, says it moves on by itself, keeps factory:intake and factory:blocked" "ts po-stay"
check "#36 AC13 — po: the re-check branch hands over with --remove factory:intake,factory:in-progress,factory:blocked --add factory:needs-human" "ts po-handover"
check "#36 AC13 — po: a not-planned or not-found dependency is named in the brief's Evidence" "ts po-evidence"
check "#36 AC13 — po: issue-deps fails → no brief, no factory:blocked, escalate; the second call fails → remove factory:blocked again" "ts po-fail"
check "#36 AC13 — docs/bots/po.md says po blocks a topic (factory:blocked, Depends on, Waiting)" \
  "grep -q 'factory:blocked' '$KIT/docs/bots/po.md' && grep -q 'Depends on' '$KIT/docs/bots/po.md' && grep -q 'Waiting' '$KIT/docs/bots/po.md'"

check "#36 AC14 — release: the waiting-topics scan, after 'Close the loop', with every branch of the spec" "ts scan:release"
check "#36 AC14 — gatekeeper: the waiting-topics scan, after the no-go's feedback issues, with every branch of the spec" "ts scan:gatekeeper"
check "#36 AC14 — release and gatekeeper describe the scan in the same words (but the Unblocked heading)" "ts same"

check "#36 AC15 — gatekeeper Input 2: with <!-- factory:unblock -->, one issue-labels --remove factory:needs-human,human:go,factory:blocked (and maybe factory:in-progress) --add <next>; never otherwise" "ts relay"
check "#36 AC15 — the relay precheck still picks up a blocked topic's answer (no --without, or one naming only factory:in-progress and factory:human-owned; never factory:blocked)" \
  "td_relay_without \"\$(yq -r '.automations[5].precheck' '$TD_OUT/automations.yaml')\""

# --- AC16: the decision table, end to end -----------------------------------------------------
# decide <case> <needs-human yes|no>: criterion 14's rules on issue-deps' output and exit code.
decide() {
  local o="$TD/run/$1.out"
  if ! td_rc "$1" 0 || [ ! -s "$o" ]; then echo leave; return; fi
  if grep -q ' open$' "$o"; then echo leave; return; fi
  if grep -q ' not-planned$' "$o"; then if [ "$2" = yes ]; then echo nothing; else echo ask; fi; return; fi
  echo unblock
}
k=0
td_dec() { # label, #3 kind, #4 kind, needs-human, expected decision, expected issue-deps lines…
  k=$((k + 1)); local label="$1" a="$2" b="$3" nh="$4" want="$5"; shift 5
  local -a lines=(); local l; for l in "$@"; do lines+=("'$l'"); done
  td_mk "dec$k" "{\"body\": \"Depends on #3, #4\", \"deps\": {\"3\": \"$a\", \"4\": \"$b\"}}"; td "dec$k"
  check "#36 AC16 — $label → $want" "td_ok dec$k && td_out dec$k ${lines[*]} && [ \"\$(decide dec$k $nh)\" = $want ]"
}
td_dec "#3 open, #4 open" open open no leave '#3 open' '#4 open'
td_dec "#3 completed (just shipped), #4 open (only some shipped)" completed open no leave '#3 completed' '#4 open'
td_dec "#3 completed, #4 completed" completed completed no unblock '#3 completed' '#4 completed'
td_dec "#3 completed, #4 closed with state_reason null" completed null no unblock '#3 completed' '#4 completed'
td_dec "#3 not planned, #4 open" not_planned open no leave '#3 not-planned' '#4 open'
td_dec "#3 not planned, #4 completed" not_planned completed no ask '#3 not-planned' '#4 completed'
td_dec "#3 not planned, #4 completed, the topic already carries factory:needs-human" not_planned completed yes nothing '#3 not-planned' '#4 completed'
td_dec "#3 404, #4 completed" 404 completed no unblock '#3 not-found' '#4 completed'
td_mk decfail '{"body": "Depends on #3, #4", "comments": "fail", "deps": {"3": "completed", "4": "completed"}}'; td decfail
check "#36 AC16 — the comments call fails → leave (issue-deps exits 1, prints nothing)" "td_fail decfail && [ \"\$(decide decfail no)\" = leave ]"
td_mk decnone '{"assoc": "NONE", "body": "Depends on #3, #4", "deps": {"3": "completed", "4": "completed"}}'; td decnone
check "#36 AC16 — the same body by a NONE author, #3 and #4 completed → leave (empty output: neither blocks nor unblocks)" \
  "td_ok decnone && td_out decnone && td_calls decnone t c && [ \"\$(decide decnone no)\" = leave ]"
check "#36 AC16 — the rendered release SOUL holds the five branches in order (fails/nothing, open, not-planned, already asked, unblocked)" "ts order:release"
check "#36 AC16 — the rendered gatekeeper SOUL holds the five branches in order" "ts order:gatekeeper"

# --- AC17: docs -------------------------------------------------------------------------------
cat > "$TD/docs.py" <<'PY'
import pathlib, re, sys
kit = pathlib.Path(sys.argv[1])
hiw = kit / "docs" / "how-it-works.md"
pages = [hiw] + [(hiw.parent / m).resolve() for m in re.findall(r"\]\(([\w./-]+\.md)(?:#[\w-]*)?\)", hiw.read_text())]
sec = None
for p in pages:
    if not p.is_file():
        continue
    t = p.read_text(encoding="utf-8")
    for m in re.finditer(r"^(#{2,4}) .*depend.*$", t, re.M | re.I):
        lvl = len(m.group(1))
        nxt = re.search(r"^#{2,%d} " % lvl, t[m.end():], re.M)
        sec = t[m.start(): m.end() + (nxt.start() if nxt else len(t))]
        break
    if sec:
        break
assert sec, "no section on dependent topics in docs/how-it-works.md or a page it links"
n = " ".join(sec.split())
checks = {
    "Depends on #n": r"Depends on #",
    "an example with several numbers": r"Depends on #\d+(?:,? #\d+|,? and #\d+)+",
    "on its own line": r"own line",
    "trusted authors (owner or member)": r"OWNER|owner|trusted|member",
    "anyone else is ignored": r"ignored",
    "factory:blocked": r"factory:blocked",
    "po adds it": r"\bpo\b",
    "release lifts it by itself": r"release[^.]*(?:by itself|on its own|automatically)|(?:by itself|on its own|automatically)[^.]*release",
    "discovery still links a duplicate feedback issue": r"discovery",
    "a dependency closed as not planned is asked at the next release or no-go": r"not planned[^.]*(?:next release|no-go)",
    "a dependency added after intake is not seen": r"after (?:po's |the )?intake",
    "add factory:blocked by hand": r"by hand",
}
miss = [k for k, rx in checks.items() if not re.search(rx, n)]
assert not miss, f"missing: {miss}"
PY
check "#36 AC17 — docs/how-it-works.md (or a page it links) has a section on dependent topics saying all the spec asks" "python3 '$TD/docs.py' '$KIT'"
check "#36 AC17 — docs/bots/release.md mentions the waiting-topics scan (factory:blocked)" "grep -q 'factory:blocked' '$KIT/docs/bots/release.md'"
check "#36 AC17 — docs/bots/gatekeeper.md mentions the waiting-topics scan (factory:blocked)" "grep -q 'factory:blocked' '$KIT/docs/bots/gatekeeper.md'"
check "#36 AC17 — CHANGELOG.md has an entry for #36" "grep -q 'agentic-squad/issues/36' '$KIT/CHANGELOG.md'"
