# Acceptance tests for #35: a lock older than `lock_timeout_hours` is brought to the owner once by
# the gatekeeper's "Stale locks" automation (`forge.py issue-stale`, `forge.py issue-locked-at`).
# Sourced by tests/test.sh after tests/agent_per_role.sh, before tests/no_past_state.sh. Uses KIT,
# TMP and check/ok/ko from tests/test.sh. Spec: specs/35-stale-lock-escalation.md. Needs python3
# with PyYAML, yq v4 and jq. No network: a stateful fake `gh` (tests/fixtures/stale-lock/gh.py)
# and a fake `glab` come first in PATH and log every call. Every check name starts with "#35 ACn",
# or "#35 review-2" for the owner-taken topics of the second review (no criterion in the spec).
#
# "The reference" of criteria 3, 4 and 24 is a frozen copy of the render before this change,
# committed under tests/fixtures/render.before-35/ (as #30 does), not the merge base the spec
# names: no test reads the kit's history (#37 AC7 runs the suite with no history and no
# origin/main). It was rendered once by squad/render.py before #35, from a working directory
# holding the profile as ld/, with exactly
#   python3 <kit>/squad/render.py --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad
# for the example (every file of --out), the template and the prefixed example (bot_prefix: ld;
# automations.yaml and bots/ only), from main 5c6b27c, #35 aside. Its files match the
# render.before-38.sha256 of 5c6b27c (that manifest now holds #35's render, refreshed by hand).
# It is refreshed by hand as tests/fixtures/SNAPSHOTS.md S11 says (#63).

echo "Stale locks (#35)"
SL="$TMP/sl"; mkdir -p "$SL/bin" "$SL/c" "$SL/r" "$SL/run" "$SL/home"
SL_FX="$KIT/tests/fixtures/stale-lock"
SL_REF="$KIT/tests/fixtures/render.before-35"
SL_R=yoanbernabeu/la-douloureuse
SL_CLONE=/home/orca/projects/la-douloureuse
SL_KITP=/home/orca/agentic-squad
SL_OWNER=Yoan
IP=factory:in-progress; NH=factory:needs-human; HG=human:go; HN=human:no-go
RFD=factory:ready-for-dev; RFT=factory:ready-for-tests; INR=factory:in-review
SL_INPUTS="factory:intake,factory:ready-for-spec,factory:spec-changes,factory:spec-review,factory:gate,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:ready-to-release"
SL_SENT_RAW='the gatekeeper'"'"'s stale-lock scan brings a stale lock on it to {{owner}} (a "Needs a human", or a "Stale lock" notice when an earlier question waits) and acts on {{owner}}'"'"'s decision (Go releases the lock, No-go keeps it, a Go in Orca after a "Stale lock" notice releases the lock only, and only if it is still the lock the notice named), never removing `factory:blocked`;'
SL_SENT="${SL_SENT_RAW//\{\{owner\}\}/Yoan}"
SL_ROLES="dev discovery gatekeeper po release review spec spec-review tests"
H=squad   # the home as the rendered text names it (--out squad, from the case's directory)
SL_PRE="python3 $H/forge.py issue-stale -R $SL_R --lock $IP --hours 6 --inputs $SL_INPUTS,support --asked $NH --go $HG --no-go $HN"
SL_PROMPT='Locks older than the limit wait for the owner, or the owner decided on one. Apply your SOUL.md.'

# --- Fakes and the home -----------------------------------------------------------------------
cat > "$SL/bin/gh" <<STUB
#!/bin/sh
exec python3 "$SL_FX/gh.py" "\$@"
STUB
cat > "$SL/bin/glab" <<'STUB'
#!/bin/sh
printf 'glab %s\n' "$*" >> "${SL_DIR:-/dev/null}/log"
echo "glab: no network in tests" >&2
exit 1
STUB
chmod +x "$SL/bin/gh" "$SL/bin/glab"
for f in "$KIT"/squad/*.py; do cp "$f" "$SL/home/"; done
printf '{"type": "github", "url": "https://github.com"}\n' > "$SL/home/forge.json"

# sl_case <case>: a fresh state folder for the fake gh.
sl_case() { rm -rf "$SL/c/$1"; mkdir -p "$SL/c/$1"; : > "$SL/c/$1/log"; }
st() { local c="$1"; shift; python3 "$SL_FX/st.py" "$SL/c/$c" "$@"; }
# sl <case> <tag> <forge.py args...>: runs the home's forge.py with the fake gh; writes
# <tag>.out, <tag>.err, <tag>.rc and <tag>.log (the calls of this run only) in the case folder.
sl() {
  local c="$1" t="$2" d="$SL/c/$1" rc=0 before; shift 2
  before=$(wc -l < "$d/log")
  (cd "$d" && SL_DIR="$d" PATH="$SL/bin:$PATH" python3 "${SL_HOME:-$SL/home}/forge.py" "$@") \
    > "$d/$t.out" 2> "$d/$t.err" < /dev/null || rc=$?
  echo "$rc" > "$d/$t.rc"
  tail -n +$((before + 1)) "$d/log" > "$d/$t.log"
}
# sls <case> <tag> [hours] [inputs]: issue-stale with the automation's arguments.
sls() { sl "$1" "$2" issue-stale -R "$SL_R" --lock "$IP" --hours "${3:-6}" --inputs "${4:-$SL_INPUTS,support}" --asked "$NH" --go "$HG" --no-go "$HN"; }
sla() { sl "$1" "$2" issue-locked-at -R "$SL_R" "$3" --lock "$IP"; }
sl_rc() { [ "$(cat "$SL/c/$1/$2.rc")" = "$3" ]; }
sl_noout() { [ ! -s "$SL/c/$1/$2.out" ]; }
sl_err() { [ "$(cat "$SL/c/$1/$2.err")" = "$3" ]; }
sl_calls() { grep -c "${3:-.}" "$SL/c/$1/$2.log" || true; }
sl_nocall() { [ ! -s "$SL/c/$1/$2.log" ]; }
sl_noedit() { ! grep -q '^issue edit' "$SL/c/$1/$2.log"; }
sl_events_call() { grep -qx "api --paginate repos/$SL_R/issues/$3/events" "$SL/c/$1/$2.log"; }
sl_comments_call() { grep -qx "api --paginate repos/$SL_R/issues/$3/comments" "$SL/c/$1/$2.log"; }
sl_labels() { python3 -c 'import json,sys; print(",".join(json.load(open(sys.argv[1]))[sys.argv[2]]["labels"]))' "$SL/c/$1/issues.json" "$2"; }
sl_list_call="issue list -R $SL_R --state open --label $IP --limit 1000 --json number,labels"

# sl_out <case> <tag> <line>...: stdout is exactly these lines, an age N matching N-1, N or N+1.
cat > "$SL/lines.py" <<'PY'
import sys
got = open(sys.argv[1], encoding="utf-8").read()
want = sys.argv[2:]
assert got.endswith("\n") or not want, "no newline at the end"
g = got.split("\n")[:-1] if got else []
assert len(g) == len(want), f"{len(g)} lines: {g!r}, want {want!r}"
for x, y in zip(g, want):
    xs, ys = x.split(" "), y.split(" ")
    assert len(xs) == len(ys) == 5, f"{x!r} is not 5 fields"
    for i, (a, b) in enumerate(zip(xs, ys)):
        if i == 3 and b != "-":
            assert a.isdigit() and abs(int(a) - int(b)) <= 1, f"age {a!r}, want {b}"
        else:
            assert a == b, f"{x!r} != {y!r}"
PY
sl_out() { local c="$1" t="$2"; shift 2; python3 "$SL/lines.py" "$SL/c/$c/$t.out" "$@"; }

# Comment bodies, as the SOULs post them (criteria 15, 17, 20, and an ordinary escalation).
sl_esc() { # role bot set age label
  printf '### 🛡️ Needs a human\n**Rule:** none: stale lock  ·  **Question:** %s (`%s`) has held `factory:in-progress` on this issue since %s (%s): release the lock?\n**Context:** No bot removes a lock it did not set, so this issue waits for you. Last trusted comment: none. Before you say Go, check in Orca that no `%s` run is still working on it.\n**If `human:go`:** the lock is removed and the issue goes back to `%s`, where %s takes it again  ·  **If `human:no-go`:** the lock stays and nothing else changes; this lock is not raised again\n<!-- factory:next=%s -->\n<!-- factory:stale-lock=%s -->\n' \
    "$1" "$2" "$3" "$4" "$2" "$5" "$1" "$5" "$3"
}
sl_marker() { # set [next]: a comment holding only the markers
  [ -n "${2:-}" ] && printf 'Some text.\n<!-- factory:next=%s -->\n' "$2"
  printf '<!-- factory:stale-lock=%s -->\n' "$1"
}
sl_decided() { printf '### 🛡️ gatekeeper — Decision relayed\nHuman decision: No-go, the lock stays; it will not be raised again\n<!-- factory:stale-decided=%s -->\n' "$1"; }
sl_relay() { printf '### 🛡️ gatekeeper — Stale lock\n`factory:in-progress` has been held since %s (7 h 00 min) while an earlier question waits.\n<!-- factory:stale-relay=%s -->\n' "$1" "$1"; }
sl_question() { printf '### 🛡️ Needs a human\n**Rule:** `review-rounds`  ·  **Question:** go on?\n<!-- factory:next=%s -->\n' "$1"; }
slc() { local c="$1" n="$2" a="$3"; shift 3; "$@" | st "$c" comment "$n" "$a" > /dev/null; }

# --- Renders ----------------------------------------------------------------------------------
# sl_render <case> <base: example|template|prefixed> [extra project.yaml text]: $SL/r/<case>/ld
# holds the profile; from $SL/r/<case>, exactly the reference's command (--out squad). Writes
# $SL/run/<case>.{rc,out,err}.
sl_render() {
  local n="$1" base="$2" extra="${3:-}" d="$SL/r/$1" rc=0
  rm -rf "$d"; mkdir -p "$d/ld" "$d/home"
  case "$base" in
    template) cp -R "$KIT/templates/.factory" "$d/ld/" ;;
    *) cp -R "$KIT/examples/la-douloureuse/.factory" "$d/ld/" ;;
  esac
  [ "$base" = prefixed ] && printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"
  [ -n "$extra" ] && printf '%s\n' "$extra" >> "$d/ld/.factory/project.yaml"
  (cd "$d" && HOME="$d/home" python3 "$KIT/squad/render.py" --project ld --out squad \
      --clone "$SL_CLONE" --kit "$SL_KITP") > "$SL/run/$n.out" 2> "$SL/run/$n.err" < /dev/null || rc=$?
  echo "$rc" > "$SL/run/$n.rc"
}
sl_rok() { [ "$(cat "$SL/run/$1.rc")" = 0 ] && [ -f "$SL/r/$1/squad/automations.yaml" ] && ! grep -q Traceback "$SL/run/$1.err"; }

cat > "$SL/cmp.py" <<'PY'
import ast, os, re, sys, yaml
mode = sys.argv[1]

def read(p):
    return open(p, encoding="utf-8").read()

def autos(p):
    return yaml.safe_load(read(p))["automations"]

def blocked_norm(line):
    return re.sub(r"[\s.;]", "", line)

def blocked_same(ref, new, sent):
    """new is ref but the "Blocked topics" line, which holds sent once more, the rest of that
    line being ref's (whitespace, `.` and `;` aside)."""
    r, n = read(ref).split("\n"), read(new).split("\n")
    assert len(r) == len(n), f"{len(n)} lines, the reference has {len(r)}"
    diff = [i for i in range(len(r)) if r[i] != n[i]]
    assert len(diff) == 1, f"lines that differ: {[i + 1 for i in diff]}"
    i = diff[0]
    assert r[i].startswith("A topic labelled `factory:blocked`"), f"line {i + 1} is not the Blocked topics paragraph"
    assert n[i].count(sent) == 1 and r[i].count(sent) == 0, "the sentence is not added once"
    assert blocked_norm(n[i].replace(sent, "")) == blocked_norm(r[i]), "the rest of the paragraph changed"
    k = n[i].index(sent)
    assert k > n[i].index("Only these actions touch it:"), "not in the list"
    assert n[i].index("These actions are not work on the topic: do them.") > k, "not before 'These actions are not work'"

def files(top):
    out = []
    for d, _, fs in os.walk(top):
        for f in fs:
            if "__pycache__" not in d:
                out.append(os.path.relpath(os.path.join(d, f), top))
    return sorted(out)

if mode == "ref-files":
    # ref-files REF NEW: same file list; every file but the ones #35 changes is byte for byte
    ref, new = sys.argv[2:4]
    assert files(ref) == files(new), f"files differ: {sorted(set(files(ref)) ^ set(files(new)))}"
    skip = {"automations.yaml", "FLOW.md", "forge.py"} | {f"bots/{r}/SOUL.md" for r in sys.argv[4].split()}
    for f in files(ref):
        if f not in skip:
            assert open(os.path.join(ref, f), "rb").read() == open(os.path.join(new, f), "rb").read(), f"{f} differs"
elif mode == "blocked":
    blocked_same(*sys.argv[2:5])
elif mode == "blocked-line":
    # blocked-line REF NEW SENT: the Blocked topics line alone is the reference's plus SENT
    ref, new, sent = sys.argv[2:5]
    pick = lambda p: [l for l in read(p).split("\n") if l.startswith("A topic labelled `factory:blocked`")]
    r, n = pick(ref), pick(new)
    assert len(r) == len(n) == 1, (len(r), len(n))
    assert n[0].count(sent) == 1, "the sentence is not there once"
    assert blocked_norm(n[0].replace(sent, "")) == blocked_norm(r[0]), "the rest of the paragraph changed"
elif mode == "first-ten":
    # first-ten REF NEW: the first ten automations are the reference's ten, each key unchanged
    a, b = autos(sys.argv[2]), autos(sys.argv[3])
    assert len(a) == 10 and len(b) == 11, (len(a), len(b))
    for x, y in zip(a, b[:10]):
        assert x == y, f"{x.get('name')} differs: {y}"
elif mode == "eleventh":
    # eleventh FILE bot name precheck prompt [model|-]
    d = autos(sys.argv[2])
    assert len(d) == 11, f"{len(d)} automations"
    e = d[10]
    bot, name, pre, prompt = sys.argv[3:7]
    model = sys.argv[7] if len(sys.argv) > 7 else "-"
    assert e.get("bot") == bot, e.get("bot")
    assert e.get("name") == name, e.get("name")
    assert e.get("precheck") == pre, e.get("precheck")
    assert e.get("prompt") == prompt, e.get("prompt")
    if model == "-":
        assert "model" not in e, e.get("model")
    else:
        assert e.get("model") == model, e.get("model")
    assert set(e) <= {"bot", "name", "trigger", "precheck", "prompt", "model"}, sorted(e)
elif mode == "field":
    # field FILE index key: prints the key of an automation
    print(autos(sys.argv[2])[int(sys.argv[3])][sys.argv[4]])
elif mode == "triggers":
    d = autos(sys.argv[2])
    got = [a["trigger"] for a in d]
    assert got == sys.argv[3].split(","), got
elif mode == "docstring":
    # docstring FORGE VERB: the docstring lists the verb in its usage lines, and a paragraph
    # names it with what it prints and its exit codes
    doc = ast.get_docstring(ast.parse(read(sys.argv[2])))
    verb = sys.argv[3]
    assert re.search(rf"^\s+{re.escape(verb)}\s+-R <repo>", doc, re.M), "not in the verb list"
    paras = [p for p in re.split(r"\n\s*\n", doc) if verb in p and not re.search(rf"^\s+{re.escape(verb)}\s+-R", p, re.M)]
    text = " ".join(" ".join(paras).split())
    assert paras, "no paragraph about the verb"
    for code in sys.argv[4:]:
        assert re.search(rf"\b{code}\b", text), f"exit code {code} not named"
    assert re.search(r"print", text, re.I), "does not say what it prints"
elif mode == "dependson":
    # dependson FILE...: no line starts with "depends on" after up to 3 spaces and "- " or "* "
    for p in sys.argv[2:]:
        for i, l in enumerate(read(p).split("\n"), 1):
            assert not re.match(r"^ {0,3}(?:[-*] )?depends on", l, re.I), f"{p}:{i}: {l!r}"
else:
    raise SystemExit(f"cmp.py: unknown mode {mode}")
PY
slp() { python3 "$SL/cmp.py" "$@"; }

# The rendered SOUL text: Input 2 and Input 3 of the gatekeeper's "My work".
cat > "$SL/soul.py" <<'PY'
import re, sys
mode, path, which = sys.argv[1], sys.argv[2], sys.argv[3]
lines = open(path, encoding="utf-8").read().split("\n")
START = {"2": r"^(\*\*|#+ )Input 2\b", "3": r"^(\*\*|#+ )Input 3\b.*[Ss]tale lock"}[which]
END = r"^(\*\*Input \d|#+ |\*\*My escalations\*\*|\*\*What I don't do)"
s = next((i for i, l in enumerate(lines) if re.search(START, l)), None)
assert s is not None, f"no Input {which} section"
e = next((i for i in range(s + 1, len(lines)) if re.search(END, lines[i])), len(lines))
sec = lines[s:e]
text = "\n".join(sec)
def norm(t):
    return " ".join(t.replace("**", "").split())
args = sys.argv[4:]
if mode == "has":            # raw substring of the section, each argument
    for a in args:
        assert a in text, f"missing {a!r}"
elif mode == "hasn":         # substring once whitespace is collapsed and ** removed, case kept
    for a in args:
        assert norm(a) in norm(text), f"missing {a!r}"
elif mode == "hasi":         # same, case ignored
    for a in args:
        assert norm(a).lower() in norm(text).lower(), f"missing {a!r}"
elif mode == "line":         # a line of the section, leading whitespace aside, is exactly the argument
    for a in args:
        assert any(l.strip() == a.strip() for l in sec), f"no line {a!r}"
elif mode == "order":        # the arguments appear in this order in the section
    pos = -1
    for a in args:
        k = text.find(a, pos + 1)
        assert k > pos, f"{a!r} not after the previous one"
        pos = k
elif mode == "row":          # a line holds the label (in backticks) and the role as a word
    label, role = args
    assert any(f"`{label}`" in l and re.search(rf"(?<![\w-]){re.escape(role)}(?![\w-])", l) for l in sec), f"no line maps {label} to {role}"
elif mode == "para":         # one line (a paragraph or a bullet) holds every argument (norm)
    assert any(all(norm(a).lower() in norm(l).lower() for a in args) for l in sec), f"no line holds {args!r}"
elif mode == "sent":         # one sentence (or bullet line) holds every regex, case ignored
    sents = [x for l in sec for x in re.split(r"(?<=[.!?])\s+", l.replace("**", ""))]
    assert any(all(re.search(a, x, re.I) for a in args) for x in sents), f"no sentence with {args!r}"
elif mode == "lacks":        # raw substring absent from the section, each argument
    for a in args:
        assert a not in text, f"holds {a!r}"
elif mode == "first-then":   # one line says to post the comment first, then holds the command after it
    cmd = args[0]
    assert any(cmd in l and re.search(r"\bfirst\b", l, re.I) and re.search(r"comment", l[:l.index(cmd)], re.I) for l in sec), f"no line: first a comment, then {cmd!r}"
elif mode == "cmd":          # the exact command, with no other label or option after it
    for a in args:
        ok = False
        for m in re.finditer(re.escape(a), text):
            rest = text[m.end():]
            if not re.match(r"[\w,:-]| --", rest):
                ok = True
        assert ok, f"no exact {a!r}"
else:
    raise SystemExit(f"soul.py: unknown mode {mode}")
PY
sls_t() { python3 "$SL/soul.py" "$@"; }

# --- AC1-AC3: the field lock_timeout_hours ----------------------------------------------------
sl_render ref example
SL_EX="$SL/r/ref/squad"
sl_hours() { [ "$(slp field "$SL/r/$1/squad/automations.yaml" 10 precheck)" = "${SL_PRE/--hours 6/--hours $2}" ]; }
sl_render ac1-24 example "lock_timeout_hours: 24"
check "#35 AC1 — lock_timeout_hours: 24 (a top-level key of project.yaml) renders, and the eleventh precheck holds --hours 24" "sl_rok ac1-24 && sl_hours ac1-24 24"
sl_render ac1-2 example "lock_timeout_hours: 2"
check "#35 AC1 — lock_timeout_hours: 2 renders, --hours 2" "sl_rok ac1-2 && sl_hours ac1-2 2"
SL_MSG='lock_timeout_hours must be a whole number of hours from 1 to 168, or 0 to turn the check off, got'
# sl_fails <case> <repr>: non-zero, nothing in --out, stderr exactly one line with the message.
sl_fails() {
  local n="$1" r="$2" e="$SL/run/$1.err"
  [ "$(cat "$SL/run/$n.rc")" != 0 ] && [ ! -e "$SL/r/$n/squad" ] && [ "$(wc -l < "$e")" = 1 ] &&
    { grep -qxF "render: ld/.factory/project.yaml: $SL_MSG $r" "$e" || grep -qxF "render: $SL/r/$n/ld/.factory/project.yaml: $SL_MSG $r" "$e"; }
}
SL_BAD=("-1|-1" "169|169" "1.5|1.5" "\"6\"|'6'" "6h|'6h'" "true|True" "false|False" "[6]|[6]" "{h: 6}|{'h': 6}")
k=0
for pair in "${SL_BAD[@]}"; do
  k=$((k + 1)); v="${pair%%|*}"; r="${pair#*|}"
  sl_render "ac2-$k" example "lock_timeout_hours: $v"
  check "#35 AC2 — lock_timeout_hours: $v → render exits non-zero, writes nothing into --out, stderr exactly 'render: <path>: $SL_MSG $r'" "sl_fails ac2-$k \"\$r\""
done
mkdir -p "$SL/r/ac2m/ld" "$SL/r/ac2m/home" "$SL/r/ac2m/claimed"
cp -R "$KIT/examples/la-douloureuse/.factory" "$SL/r/ac2m/ld/"
printf 'lock_timeout_hours: 169\n' >> "$SL/r/ac2m/ld/.factory/project.yaml"
sl_mode() { # print-home|claim|print-agents: fails with the same one line
  local rc=0 e="$SL/run/ac2m-$1.err"
  case "$1" in
    print-home) (cd "$SL/r/ac2m" && HOME="$SL/r/ac2m/home" python3 "$KIT/squad/render.py" --project ld --print-home) > /dev/null 2> "$e" < /dev/null || rc=$? ;;
    claim) (cd "$SL/r/ac2m" && HOME="$SL/r/ac2m/home" python3 "$KIT/squad/render.py" --project ld --claim "$SL/r/ac2m/claimed") > /dev/null 2> "$e" < /dev/null || rc=$? ;;
    print-agents) (cd "$SL/r/ac2m" && HOME="$SL/r/ac2m/home" python3 "$KIT/squad/render.py" --project ld --print-agents) > /dev/null 2> "$e" < /dev/null || rc=$? ;;
  esac
  [ "$rc" != 0 ] && [ "$(wc -l < "$e")" = 1 ] &&
    { grep -qxF "render: ld/.factory/project.yaml: $SL_MSG 169" "$e" || grep -qxF "render: $SL/r/ac2m/ld/.factory/project.yaml: $SL_MSG 169" "$e"; }
}
for m in print-home claim print-agents; do
  check "#35 AC2 — render.py --$m fails on lock_timeout_hours: 169 with the same one line" "sl_mode $m"
done

SL_OK=("absent||6" "null|lock_timeout_hours: null|6" "0|lock_timeout_hours: 0|0" "1|lock_timeout_hours: 1|1" "6|lock_timeout_hours: 6|6" "168|lock_timeout_hours: 168|168")
for t in "${SL_OK[@]}"; do
  IFS='|' read -r label extra want <<< "$t"
  sl_render "ac3-$label" example "$extra"
  check "#35 AC3 — lock_timeout_hours $label: the render succeeds and the eleventh precheck holds --hours $want" "sl_rok ac3-$label && sl_hours ac3-$label $want"
done
check "#35 AC3 — the reference render is committed under tests/fixtures/render.before-35 (example, template, prefixed)" \
  "[ -s '$SL_REF/example/automations.yaml' ] && [ -s '$SL_REF/example/forge.py' ] && [ -s '$SL_REF/template/automations.yaml' ] && [ -s '$SL_REF/prefixed/automations.yaml' ] && [ \$(ls -d '$SL_REF'/example/bots/*/ | wc -l) -eq 10 ]"
check "#35 AC3 — key absent: every file of --out but automations.yaml, FLOW.md, the nine role SOULs and forge.py is byte for byte the reference's (same file list)" \
  "sl_rok ref && slp ref-files '$SL_REF/example' '$SL_EX' '$SL_ROLES'"
check "#35 AC3 — forge.py is copied as is (squad/forge.py) and gains issue-stale and issue-locked-at" \
  "sl_rok ref && cmp -s '$KIT/squad/forge.py' '$SL_EX/forge.py' && grep -q 'issue-stale' '$SL_EX/forge.py' && grep -q 'issue-locked-at' '$SL_EX/forge.py'"
for r in $SL_ROLES; do
  [ "$r" = gatekeeper ] && continue
  check "#35 AC3 — key absent: bots/$r/SOUL.md differs from the reference's only in the Blocked topics paragraph (the criterion 24 sentence)" \
    "sl_rok ref && slp blocked '$SL_REF/example/bots/$r/SOUL.md' '$SL_EX/bots/$r/SOUL.md' \"\$SL_SENT\""
done
check "#35 AC3 — key absent: the foreman's SOUL is the reference's, byte for byte" \
  "sl_rok ref && cmp -s '$SL_REF/example/bots/foreman/SOUL.md' '$SL_EX/bots/foreman/SOUL.md'"

# --- AC4: the eleventh automation -------------------------------------------------------------
check "#35 AC4 — eleven automations; the first ten are the reference's ten, every key unchanged" \
  "sl_rok ref && slp first-ten '$SL_REF/example/automations.yaml' '$SL_EX/automations.yaml'"
check "#35 AC4 — the eleventh is gatekeeper's 'Stale locks': exactly the precheck and prompt of criterion 4, no model" \
  "sl_rok ref && slp eleventh '$SL_EX/automations.yaml' gatekeeper 'Stale locks' \"\$SL_PRE\" \"\$SL_PROMPT\""
sl_render ac4-pre prefixed
check "#35 AC4 — bot_prefix: ld: the first ten are the prefixed reference's, the eleventh is ld-gatekeeper's 'ld: Stale locks'" \
  "sl_rok ac4-pre && slp first-ten '$SL_REF/prefixed/automations.yaml' '$SL/r/ac4-pre/squad/automations.yaml' && slp eleventh '$SL/r/ac4-pre/squad/automations.yaml' ld-gatekeeper 'ld: Stale locks' \"\$SL_PRE\" \"\$SL_PROMPT\""
sl_render ac4-tpl template
SL_PRE_TPL="python3 $H/forge.py issue-stale -R your-org/your-repo --lock $IP --hours 6 --inputs $SL_INPUTS,$(yq -r '.support_label' "$KIT/templates/.factory/project.yaml") --asked $NH --go $HG --no-go $HN"
# The template sets roles.gatekeeper.model (a model per role by default): the eleventh carries it, as Checkpoints.
SL_TPL_GK="$(yq -r '.roles.gatekeeper.model // "-"' "$KIT/templates/.factory/project.yaml")"
check "#35 AC4 — template: the first ten are the template reference's, the eleventh precheck has the template's repo and support label, and its gatekeeper model" \
  "sl_rok ac4-tpl && slp first-ten '$SL_REF/template/automations.yaml' '$SL/r/ac4-tpl/squad/automations.yaml' && slp eleventh '$SL/r/ac4-tpl/squad/automations.yaml' gatekeeper 'Stale locks' \"\$SL_PRE_TPL\" \"\$SL_PROMPT\" '$SL_TPL_GK'"
sl_render ac4-model example "roles: {gatekeeper: {model: claude-sonnet-5-5}}"
check "#35 AC4 — roles.gatekeeper.model: claude-sonnet-5-5 (not the profile's model): the eleventh has model claude-sonnet-5-5, as Checkpoints" \
  "sl_rok ac4-model && slp eleventh '$SL/r/ac4-model/squad/automations.yaml' gatekeeper 'Stale locks' \"\$SL_PRE\" \"\$SL_PROMPT\" claude-sonnet-5-5 && [ \"\$(slp field '$SL/r/ac4-model/squad/automations.yaml' 4 model)\" = claude-sonnet-5-5 ]"
sl_render ac4-same example "roles: {gatekeeper: {model: claude-opus-5-5}}"
check "#35 AC4 — roles.gatekeeper.model equal to the profile's model: the eleventh has no model" \
  "sl_rok ac4-same && slp eleventh '$SL/r/ac4-same/squad/automations.yaml' gatekeeper 'Stale locks' \"\$SL_PRE\" \"\$SL_PROMPT\""

# --- AC5: off means no scan -------------------------------------------------------------------
sl_case ac5
sl_pre_run() { # render case, state case: runs the eleventh precheck with bash -c from the render's folder
  local r="$1" c="$2" d="$SL/c/$2" rc=0 pre
  pre="$(slp field "$SL/r/$r/squad/automations.yaml" 10 precheck)" || return 1
  (cd "$SL/r/$r" && SL_DIR="$d" PATH="$SL/bin:$PATH" bash -c "$pre") > "$d/pre.out" 2> "$d/pre.err" < /dev/null || rc=$?
  echo "$rc" > "$d/pre.rc"; cp "$d/log" "$d/pre.log"
}
st ac5 issue 3 OPEN "$RFD,$IP"; st ac5 event 3 labeled "$IP" 30000 > /dev/null
sl_pre_run ac3-0 ac5 || true
check "#35 AC5 — lock_timeout_hours: 0: the eleventh automation is still rendered, with --hours 0" "sl_rok ac3-0 && sl_hours ac3-0 0"
check "#35 AC5 — its precheck (bash -c) exits 4, nothing on stdout, stderr 'forge: issue-stale: the check is off (--hours 0)'" \
  "sl_rc ac5 pre 4 && sl_noout ac5 pre && sl_err ac5 pre 'forge: issue-stale: the check is off (--hours 0)'"
check "#35 AC5 — the fake gh logged no call (a stale lock was there)" "sl_nocall ac5 pre"

# --- AC6: how often ---------------------------------------------------------------------------
AI_V09_10="*/10 * * * *,*/3 * * * *,*/3 * * * *,*/3 * * * *,*/3 * * * *,*/2 * * * *,*/3 * * * *,*/3 * * * *,*/3 * * * *,*/3 * * * *"
check "#35 AC6 — every_minutes absent: the ten triggers are #40's defaults, the eleventh '*/10 * * * *'" \
  "sl_rok ref && slp triggers '$SL_EX/automations.yaml' '$AI_V09_10,*/10 * * * *'"
for n in 1 2 3 4 5 6 10 12 15 20 30 60; do
  case $n in 1) cron='* * * * *' ;; 60) cron='0 * * * *' ;; *) cron="*/$n * * * *" ;; esac
  if [ "$n" -le 10 ]; then c11='*/10 * * * *'; else c11="$cron"; fi
  sl_render "ac6-$n" example "schedule: {every_minutes: $n}"
  ten="$cron,$cron,$cron,$cron,$cron,$cron,$cron,$cron,$cron,$cron"
  check "#35 AC6 — every_minutes: $n → the ten triggers '$cron' (#40), the eleventh '$c11'" \
    "sl_rok ac6-$n && slp triggers '$SL/r/ac6-$n/squad/automations.yaml' \"\$ten,\$c11\""
done

# --- AC7-AC12, AC18, AC21-AC23, AC30-AC32: the verbs issue-stale and issue-locked-at ----------
# Their grammar, calls, times, cases, failures, the worked example, the multi-run scenarios (state
# by state), GitLab's exit 3 and the human-owned skip (review 2) are in the Go tests since #59
# step 1b: the issue-stale and issue-locked-at contract tables and TestRuleStaleAndLockedAtOnlyRead
# (internal/cli). What stays: forge.py's docstring and the rendered text.
check "#35 AC7 — forge.py's docstring lists issue-stale, says what it prints and names its exit codes 0, 4, 1 and 3" \
  "slp docstring '$KIT/squad/forge.py' issue-stale 0 4 1 3"
check "#35 AC7 — forge.py's docstring says issue-stale exits 3 on a GitLab forge.json" \
  "python3 -c 'import ast,sys,re; d=ast.get_docstring(ast.parse(open(sys.argv[1]).read())); p=[x for x in re.split(r\"\n\s*\n\", d) if \"issue-stale\" in x]; assert any(\"GitLab\" in x for x in p)' '$KIT/squad/forge.py'"
sl_render ac23 example "support_label: feedback"
SL_PRE_FB="${SL_PRE/,support /,feedback }"
check "#35 AC23 — support_label: feedback: the eleventh precheck's --inputs ends with ',feedback'" \
  "sl_rok ac23 && [ \"\$(slp field '$SL/r/ac23/squad/automations.yaml' 10 precheck)\" = \"\$SL_PRE_FB\" ]"

# --- AC13-AC17, AC19, AC20, AC22, AC24, AC32: the gatekeeper's SOUL -------------------------
GK="$SL_EX/bots/gatekeeper/SOUL.md"
GKP="$SL/r/ac4-pre/squad/bots/ld-gatekeeper/SOUL.md"
SLI="python3 $H/forge.py issue-labels -R $SL_R <n>"
check "#35 AC13 — the rendered gatekeeper SOUL has an 'Input 3: stale locks' section" "sls_t has '$GK' 3"
check "#35 AC13 — Input 3 holds the automation's command, --hours 6 filled" "sls_t has '$GK' 3 \"\$SL_PRE\""
check "#35 AC13 — Input 3: exit 4 ends the run with no comment and no label change" "sls_t sent '$GK' 3 'exit(s)? 4' 'no comment' 'no label change'"
check "#35 AC13 — Input 3: exit 1 is said, quoting the forge's message, and no line is acted on" "sls_t sent '$GK' 3 'exit(s)? 1' 'quot'"
check "#35 AC13 — Input 3: before acting on a line, the command is run again and the line acted on only if still printed" "sls_t sent '$GK' 3 'again' 'still printed'"
check "#35 AC13 — Input 3: the scan takes no lock and never runs issue-claim or issue-take" "sls_t sent '$GK' 3 'never' 'issue-claim' 'issue-take'"
for row in "factory:intake|po" "factory:ready-for-spec|spec" "factory:spec-changes|spec" "factory:spec-review|spec-review" \
    "factory:gate|gatekeeper" "factory:ready-for-tests|tests" "factory:ready-for-dev|dev" "factory:in-review|review" \
    "factory:ready-to-release|release" "support|discovery"; do
  check "#35 AC14 — Input 3's table: \`${row%%|*}\` → ${row#*|}" "sls_t row '$GK' 3 '${row%%|*}' '${row#*|}'"
done
check "#35 AC14 — Input 3's table: '-' → 'a role I cannot tell'" "sls_t hasi '$GK' 3 'a role I cannot tell'"
check "#35 AC14 — bot_prefix: ld: the bot names shown in Input 3 carry the prefix (ld-)" "sls_t has '$GKP' 3 'ld-'"
check "#35 AC15 — escalate: the comment first, then exactly '$SLI --add factory:needs-human'" \
  "sls_t cmd '$GK' 3 '$SLI --add factory:needs-human' && sls_t first-then '$GK' 3 '$SLI --add factory:needs-human'"
SL_T1='### 🛡️ Needs a human'
SL_T2='**Rule:** none: stale lock  ·  **Question:** <role> (`<bot name>`) has held `factory:in-progress` on this issue since <set> (<age>): release the lock?'
SL_T3='**Context:** No bot removes a lock it did not set, so this issue waits for you. Last trusted comment: <link>. Before you say Go, check in Orca that no `<bot name>` run is still working on it.'
SL_T4='**If `human:go`:** the lock is removed and the issue goes back to `<label>`, where <role> takes it again  ·  **If `human:no-go`:** the lock stays and nothing else changes; this lock is not raised again'
SL_T5='<!-- factory:next=<label> -->'
SL_T6='<!-- factory:stale-lock=<set> -->'
check "#35 AC15 — the comment template of Input 3 is exactly criterion 15's six lines" \
  "sls_t line '$GK' 3 \"\$SL_T1\" \"\$SL_T2\" \"\$SL_T3\" \"\$SL_T4\" \"\$SL_T5\" \"\$SL_T6\" && sls_t order '$GK' 3 \"\$SL_T2\" \"\$SL_T3\" \"\$SL_T4\" \"\$SL_T5\" \"\$SL_T6\""
check "#35 AC15 — no --remove with the escalate label change (the lock, the input label and factory:blocked stay)" \
  "sls_t has '$GK' 3 'stale' && sls_t lacks '$GK' 3 '$SLI --add factory:needs-human --remove' '$SLI --remove factory:in-progress --add factory:needs-human'"
check "#35 AC15 — ask: no comment, the same issue-labels command, the owner asked in Orca with the question of the comment that holds <M>" \
  "sls_t sent '$GK' 3 '\`ask\`' 'no comment' && sls_t hasi '$GK' 3 'Orca'"
check "#35 AC15 — <age> is hours and minutes (420 → 7 h 00 min)" "sls_t hasn '$GK' 3 '7 h 00 min'"
check "#35 AC15 — <set> unknown → 'since an unknown time'" "sls_t hasn '$GK' 3 'since an unknown time'"
check "#35 AC15 — <link>: the last trusted comment from 'python3 $H/forge.py comments -R $SL_R issue <n>', or none" \
  "sls_t has '$GK' 3 'python3 $H/forge.py comments -R $SL_R issue <n>'"
check "#35 AC15 — <label> '-': no factory:next line, and the Go part says 'the lock is removed; no label is added'" \
  "sls_t hasn '$GK' 3 'the lock is removed; no label is added'"
check "#35 AC15 — the comment quotes no issue or comment text: only labels, times, the role and a link" \
  "sls_t sent '$GK' 3 'quotes? no' 'issue or comment text'"
check "#35 AC16 — go: exactly '$SLI --remove factory:needs-human,human:go,factory:in-progress --add <label>'" \
  "sls_t has '$GK' 3 '$SLI --remove factory:needs-human,human:go,factory:in-progress --add <label>'"
check "#35 AC16 — go: the Decision relayed comment 'Human decision: Go ✅, the lock is released, back to \`<label>\`'" \
  "sls_t has '$GK' 3 '### 🛡️ gatekeeper — Decision relayed' && sls_t hasn '$GK' 3 'Human decision: Go ✅, the lock is released, back to \`<label>\`'"
check "#35 AC16 — go: factory:blocked is never removed" "sls_t sent '$GK' 3 'factory:blocked' 'never removed'"
check "#35 AC17 — no-go: '$SLI --remove factory:needs-human,human:no-go', the lock stays" \
  "sls_t has '$GK' 3 '$SLI --remove factory:needs-human,human:no-go'"
check "#35 AC17 — no-go: 'Human decision: No-go, the lock stays; it will not be raised again' with <!-- factory:stale-decided=<set> -->" \
  "sls_t hasn '$GK' 3 'Human decision: No-go, the lock stays; it will not be raised again' && sls_t has '$GK' 3 '<!-- factory:stale-decided=<set> -->'"
check "#35 AC17 — no-go: the issue is not closed and the waiting-topics scan is not run" "sls_t sent '$GK' 3 'not' 'closed' && sls_t sent '$GK' 3 'waiting-topics scan' 'not'"
check "#35 AC19 — Input 2: a last escalation holding <!-- factory:stale-lock=... --> is recognised" "sls_t has '$GK' 2 '<!-- factory:stale-lock='"
check "#35 AC19 — Input 2: exactly 'python3 $H/forge.py issue-labels -R $SL_R <t> --remove factory:needs-human,<human label>,factory:in-progress'" \
  "sls_t has '$GK' 2 'python3 $H/forge.py issue-labels -R $SL_R <t> --remove factory:needs-human,<human label>,factory:in-progress'"
check "#35 AC19 — Input 2: the comment says the lock was already released" "sls_t has '$GK' 2 '### 🛡️ gatekeeper — Decision relayed' && sls_t sent '$GK' 2 'lock' 'already released'"
check "#35 AC19 — Input 2 keeps the reference's human:go command (the rest of Input 2 is unchanged)" \
  "grep -qF 'python3 $H/forge.py issue-labels -R $SL_R <t> --remove factory:needs-human,human:go,factory:in-progress --add <next>' '$GK'"
check "#35 AC20 — escalate-relay: the '### 🛡️ gatekeeper — Stale lock' notice with <!-- factory:stale-relay=<set> -->, not a Needs a human" \
  "sls_t has '$GK' 3 '### 🛡️ gatekeeper — Stale lock' '<!-- factory:stale-relay=<set> -->'"
check "#35 AC20 — the notice says a later human:go/human:no-go 'answers the earlier question, not the lock'" "sls_t hasn '$GK' 3 'answers the earlier question, not the lock'"
check "#35 AC20 — the notice names the gatekeeper's relay as a possible holder (\`gatekeeper\`), and 'a role I cannot tell' for '-'" \
  "sls_t has '$GK' 3 '\`gatekeeper\`' && sls_t hasi '$GK' 3 'a role I cannot tell'"
check "#35 AC20 — bot_prefix: ld: the relay holder is named \`ld-gatekeeper\`" "sls_t has '$GKP' 3 '\`ld-gatekeeper\`'"
check "#35 AC20 — a Go in Orca: first exactly 'python3 $H/forge.py issue-locked-at -R $SL_R <n> --lock factory:in-progress'" \
  "sls_t has '$GK' 3 'python3 $H/forge.py issue-locked-at -R $SL_R <n> --lock factory:in-progress'"
check "#35 AC20 — Same lock: exactly '$SLI --remove factory:in-progress' (nothing after the lock)" "sls_t cmd '$GK' 3 '$SLI --remove factory:in-progress'"
check "#35 AC20 — the three outcomes are named: Same lock, Not the same lock, Check failed" "sls_t hasn '$GK' 3 'Same lock' 'Not the same lock' 'Check failed'"
check "#35 AC20 — unknown <set>: the lock is removed only by hand, once no run is alive" "sls_t sent '$GK' 3 'unknown' 'by hand'"
check "#35 AC22 — Input 3 holds the fixed string 'answers the earlier question, not the lock' and the Stale lock template" \
  "sls_t hasn '$GK' 3 'answers the earlier question, not the lock' && sls_t has '$GK' 3 '### 🛡️ gatekeeper — Stale lock'"
check "#35 AC24 — Input 3: the scan never removes factory:in-progress except on the owner's Go" "sls_t sent '$GK' 3 'never' 'factory:in-progress' 'Go'"
SL_RULE='only `issue-claim` and the precheck'"'"'s `issue-take` add `factory:in-progress`'
for r in $SL_ROLES; do
  check "#35 AC24 — bots/$r/SOUL.md holds the criterion 24 sentence once, with the owner $SL_OWNER" \
    "[ \"\$(grep -cF \"\$SL_SENT\" '$SL_EX/bots/$r/SOUL.md')\" = 1 ] && [ \"\$(grep -oF \"\$SL_SENT\" '$SL_EX/bots/$r/SOUL.md' | wc -l)\" = 1 ]"
done
check "#35 AC24 — the gatekeeper's Blocked topics paragraph is the reference's plus the sentence" \
  "slp blocked-line '$SL_REF/example/bots/gatekeeper/SOUL.md' '$GK' \"\$SL_SENT\""
check "#35 AC24 — the foreman's SOUL does not hold it" "! grep -qF 'stale-lock scan' '$SL_EX/bots/foreman/SOUL.md'"
check "#35 AC24 — COMMON.md's rule '$SL_RULE' is unchanged" \
  "[ \"\$(grep -F \"\$SL_RULE\" '$SL_EX/bots/dev/SOUL.md')\" = \"\$(grep -F \"\$SL_RULE\" '$SL_REF/example/bots/dev/SOUL.md')\" ] && [ -n \"\$(grep -F \"\$SL_RULE\" '$SL_EX/bots/dev/SOUL.md')\" ]"
check "#35 AC24 — squad/bots/COMMON.md holds the sentence with {{owner}} (not filled)" \
  "grep -qF \"\$SL_SENT_RAW\" '$KIT/squad/bots/COMMON.md'"
check "#35 AC32 — Input 3 holds the issue-locked-at command, 'Not the same lock' and 'no label change' in that paragraph" \
  "sls_t has '$GK' 3 'python3 $H/forge.py issue-locked-at -R $SL_R <n> --lock factory:in-progress' && sls_t para '$GK' 3 'Not the same lock' 'no label change'"

# --- AC25-AC29: FLOW, docs, template, skill ---------------------------------------------------
cat > "$SL/docs.py" <<'PY'
import re, sys
what, path = sys.argv[1], sys.argv[2]
text = open(path, encoding="utf-8").read()
def norm(s):
    return " ".join(s.replace("**", "").split())
def need(t, *ws):
    for w in ws:
        assert re.search(w, t, re.I), f"missing {w!r}"
if what == "flow-rule5":
    paras = re.split(r"\n\s*\n|\n(?=\d+\. )", text)
    p = [x for x in paras if re.match(r"\s*5\. ", x)]
    assert p, "no rule 5"
    need(norm(p[0]), r"lock_timeout_hours", r"\b6\b", r"Stale locks", r"\bonce\b", r"\bGo\b", r"gatekeeper", r"owner|Yoan")
elif what == "flow-row":
    row = [l for l in text.split("\n") if l.startswith("|") and "gatekeeper" in l.lower()]
    assert row, "no gatekeeper row"
    need(norm(row[0]), r"stale lock")
elif what == "config-row":
    row = next((l for l in text.split("\n") if l.startswith("| `lock_timeout_hours` |")), None)
    assert row, "no lock_timeout_hours row"
    need(norm(row), r"optional", r"\b6\b", r"\b1\b", r"\b168\b", r"\b0\b", r"off", r"Stale locks", r"skipped",
         r"stops the render", r"next (\*\*)?sync", r"once", r"Needs a human", r"\bGo\b")
elif what == "config-every":
    row = next((l for l in text.split("\n") if l.startswith("| `schedule.every_minutes` |")), None)
    assert row, "no schedule.every_minutes row"
    r = norm(row)
    need(r, r"ten work automations", r"Stale locks", r"10 minutes", r"larger")
    assert "forge: issue-stale: GitLab is not supported, the check runs on GitHub only" in r, "no GitLab message"
    need(r, r"GitHub only", r"troubleshooting")
elif what == "trouble":
    m = re.search(r"^## A topic keeps `factory:in-progress` and no bot works on it\n(.*?)(?=^## )", text, re.M | re.S)
    assert m, "no entry"
    e = norm(m.group(1))
    assert "an automatic cleanup is #35" not in e, "still says an automatic cleanup is #35"
    need(e, r"lock_timeout_hours", r"once", r"Needs a human", r"\brole\b", r"since", r"last comment", r"\bGo\b",
         r"input label", r"No-go", r"Stale lock", r"earlier question", r"Orca", r"still the lock", r"human:go",
         r"\(`?0`?\)|\b0\b", r"GitLab", r"manual fix|by hand")
    frozen = norm(open(sys.argv[3], encoding="utf-8").read())
    assert frozen in e, "the taken.json part changed"
elif what == "template":
    lines = text.split("\n")
    k = [i for i, l in enumerate(lines) if re.match(r"^lock_timeout_hours: 6(\s|$)", l)]
    assert len(k) == 1, "no single 'lock_timeout_hours: 6' line"
    i = k[0]
    s = i
    while s > 0 and lines[s - 1].lstrip().startswith("#"):
        s -= 1
    block = norm("\n".join(lines[s:i + 1]))
    assert "#" in block, "no comment"
    need(block, r"hours", r"\b0\b", r"off")
    t = norm(text)
    if re.search(r"all ten automations", t, re.I):
        assert "Stale locks" in t, "says all ten automations without naming Stale locks"
elif what == "skill":
    t = norm(text)
    assert not re.search(r"\b10 automations\b", t), "still says 10 automations"
    assert re.search(r"\b11 automations\b", t), "does not say 11 automations"
else:
    raise SystemExit(f"docs.py: unknown {what}")
PY
sld() { python3 "$SL/docs.py" "$@"; }
check "#35 AC25 — the rendered FLOW.md rule 5: a lock older than lock_timeout_hours (6) is brought to the owner once by 'Stale locks', released only on the owner's Go" "sld flow-rule5 '$SL_EX/FLOW.md'"
check "#35 AC25 — the rendered FLOW.md team table: the gatekeeper row lists stale locks" "sld flow-row '$SL_EX/FLOW.md'"
check "#35 AC26 — docs/configuration.md has a lock_timeout_hours row (optional, 6, 1-168, 0 off and skipped, stops the render, next sync, Needs a human, Go)" "sld config-row '$KIT/docs/configuration.md'"
check "#35 AC26 — the schedule.every_minutes row: ten work automations, Stale locks every 10 minutes or every_minutes when larger, GitHub only with the exact GitLab message" "sld config-every '$KIT/docs/configuration.md'"
check "#35 AC27 — docs/troubleshooting.md's entry: no '#35' cleanup line, the escalation, the Stale lock notice, the manual fix when off, on GitLab or before the limit; the taken.json part unchanged" \
  "sld trouble '$KIT/docs/troubleshooting.md' '$KIT/tests/fixtures/troubleshooting.before-35.taken.md'"
check "#35 AC28 — templates/.factory/project.yaml: a commented 'lock_timeout_hours: 6' line (hours, 0 turns it off); no 'all ten automations' without Stale locks" "sld template '$KIT/templates/.factory/project.yaml'"
check "#35 AC28 — the template still renders, with --hours 6" "sl_rok ac4-tpl && [ \"\$(slp field '$SL/r/ac4-tpl/squad/automations.yaml' 10 precheck)\" = \"\$SL_PRE_TPL\" ]"
check "#35 AC28 — .claude/skills/install-squad/SKILL.md says 11 automations, not 10" "sld skill '$KIT/.claude/skills/install-squad/SKILL.md'"
SL_DEP_FILES="$KIT/squad/bots/COMMON.md $KIT/squad/bots/gatekeeper/SOUL.md $KIT/squad/FLOW.md $KIT/docs/configuration.md $KIT/docs/troubleshooting.md $KIT/templates/.factory/project.yaml $KIT/specs/35-stale-lock-escalation.md $KIT/.claude/skills/install-squad/SKILL.md $SL_EX/FLOW.md"
for r in $SL_ROLES; do SL_DEP_FILES="$SL_DEP_FILES $SL_EX/bots/$r/SOUL.md"; done
check "#35 AC29 — no file this change adds or edits (SOULs, COMMON.md, FLOW, docs, template, spec, skill) holds a line starting with 'depends on'" "slp dependson $SL_DEP_FILES"
check "#35 AC29 — control: the scan catches ' - Depends on #3'" "printf 'x\n - Depends on #3\n' > '$SL/dep.md' && ! slp dependson '$SL/dep.md'"
check "#35 AC29 — the comment templates of Input 3 and Input 2 hold no 'depends on' line" \
  "sls_t has '$GK' 3 'stale' && ! grep -qiE '^ {0,3}([-*] )?depends on' '$GK'"

check "#35 AC31 — forge.py's docstring lists issue-locked-at, says what it prints and names its exit codes 0, 4, 1 and 3" \
  "slp docstring '$KIT/squad/forge.py' issue-locked-at 0 4 1 3"

# --- review 2: a topic the owner took is never acted on -----------------------------------------
# COMMON.md: a topic carrying factory:human-owned (case ignored) is the owner's; no bot acts on it.
# issue-stale prints no line for one, whatever its state, and the gatekeeper's Input 3 says so.
HO=factory:human-owned
SL_HO_LINE='- The scan never acts on a topic that carries `factory:human-owned`: `issue-stale` prints no line for it, and I comment on it, label it and relay nothing for it.'
cat > "$SL/ho.py" <<'PY'
import re, sys
path, want = sys.argv[1], sys.argv[2]
lines = open(path, encoding="utf-8").read().split("\n")
hits = [i for i, l in enumerate(lines) if l == want]
assert len(hits) == 1, f"{len(hits)} lines are exactly the sentence"
i = hits[0]
assert lines[i - 1].startswith("- The scan takes no lock on the issues it handles"), f"line {i}: {lines[i - 1][:60]!r} is not the 'The scan takes no lock' bullet"
assert lines[i + 1] == "", "not followed by the blank line"
s = max(k for k in range(i) if re.search(r"^(\*\*|#+ )Input \d", lines[k]) or re.search(r"^#+ |^\*\*My escalations\*\*|^\*\*What I don't do", lines[k]))
assert re.search(r"^(\*\*|#+ )Input 3\b.*[Ss]tale lock", lines[s]), f"in {lines[s][:60]!r}, not Input 3"
PY
check "#35 review-2 — squad/bots/gatekeeper/SOUL.md: Input 3 holds the owner-taken sentence exactly once, directly after the 'The scan takes no lock' bullet" \
  "python3 '$SL/ho.py' '$KIT/squad/bots/gatekeeper/SOUL.md' \"\$SL_HO_LINE\""
check "#35 review-2 — the rendered gatekeeper SOUL (example): Input 3 holds the sentence exactly once, directly after the 'The scan takes no lock' bullet" \
  "python3 '$SL/ho.py' '$GK' \"\$SL_HO_LINE\""
check "#35 review-2 — the rendered gatekeeper SOUL (bot_prefix: ld): the same" \
  "python3 '$SL/ho.py' '$GKP' \"\$SL_HO_LINE\""
