# Acceptance tests for #67: split a large topic into sub-topics after one owner Go (the plan
# block, `forge.py split-check`, `issue-split` and `issue-part`, po's split plan, the
# gatekeeper's relay, release of inactive pieces). Sourced by tests/test.sh after
# tests/gitlab_backend.sh and before tests/no_past_state.sh. Uses KIT, TMP, check/ok/ko and the
# renders of section base ($TMP/out: the example, $TMP/out2: the template).
# Spec: specs/67-split-large-topics.md. Every check name starts with "#67 ACn".
#
# No network. A stateful fake forge (tests/fixtures/67-split/fake_forge.py), installed as both
# `gh` and `glab` first in PATH, answers from a JSON state file, applies the writes to it and
# logs every call. "On both backends" (the spec's acceptance criteria): each case runs twice,
# once in a squad home whose forge.json is {"type": "github", "url": "https://github.com"} and
# once with {"type": "gitlab", "url": "https://gitlab.example.com"}, from the same state, with the
# same predicate; the GitLab check also asks for the same stdout, stderr first line and exit
# code as GitHub. tests/fixtures/67-split/spl.py holds the plan of the cases, its hash and the
# sub-topic bodies criterion 11 expects.
#
# "Not changed" is read from frozen copies under tests/fixtures/ (67-common.before.md,
# 67-factory-policy.before.yaml, the #45 and #54 renders), never from the kit's history.

echo "Split large topics into sub-topics (#67)"
SP="$TMP/sp"; mkdir -p "$SP/bin" "$SP/run" "$SP/st" "$SP/pred" "$SP/home" "$SP/r"
SP_FX="$KIT/tests/fixtures/67-split"
SP_OUT="$TMP/out"
SP_REPO=yoanbernabeu/la-douloureuse
SP_GH='{"type": "github", "url": "https://github.com"}'
SP_GL='{"type": "gitlab", "url": "https://gitlab.example.com"}'
: > "$SP/runs"
cp "$SP_FX/fake_forge.py" "$SP/bin/fake_forge.py"; chmod +x "$SP/bin/fake_forge.py"
ln -sf fake_forge.py "$SP/bin/gh"; ln -sf fake_forge.py "$SP/bin/glab"

# sp_home <dir> <forge.json|->: a squad home with the helper's files (those that exist).
sp_home() {
  rm -rf "$1"; mkdir -p "$1"
  local f
  for f in forge.py forge_gitlab.py comments.py deps.py owner.py split.py; do
    if [ -f "$KIT/squad/$f" ]; then cp "$KIT/squad/$f" "$1/$f"; chmod 755 "$1/$f"; fi
  done
  case "$2" in -) ;; *) printf '%s\n' "$2" > "$1/forge.json" ;; esac
}
sp_home "$SP/home/github" "$SP_GH"
sp_home "$SP/home/gitlab" "$SP_GL"
sp_home "$SP/home/none" -

# sp_state <name> <<'PY' ... PY: Python that sets S (a state, spl.base() by default); written to
# $SP/st/<name>.json.
sp_state() {
  python3 -c '
import json, sys
sys.path.insert(0, sys.argv[1])
from spl import *
S = base()
exec(sys.stdin.read())
json.dump(S, open(sys.argv[2], "w", encoding="utf-8"), ensure_ascii=False, indent=1)
' "$SP_FX" "$SP/st/$1.json"
}

# sp_run <case> <github|gitlab|none> <state> <args...>: runs `python3 <home>/forge.py <args>`.
# <state> is a state name, or @<case>: the state another case left (its fail rules dropped).
# Writes $SP/run/<case>.<backend>/{before.json,state.json,out,err,rc,log,ms}.
sp_run() {
  local c="$1" b="$2" st="$3" rc=0 t0 t1; shift 3
  local d="$SP/run/$c.$b"; rm -rf "$d"; mkdir -p "$d/home"
  case "$st" in
    @*) python3 -c 'import json,sys; s=json.load(open(sys.argv[1])); s["fail"]=[]; s["counts"]={}; json.dump(s, open(sys.argv[2], "w"), ensure_ascii=False)' \
          "$SP/run/${st#@}.$b/state.json" "$d/before.json" 2>/dev/null || echo '{}' > "$d/before.json" ;;
    *) cp "$SP/st/$st.json" "$d/before.json" ;;
  esac
  cp "$d/before.json" "$d/state.json"; : > "$d/log"; echo "$b" > "$d/backend"
  t0=$(date +%s%N)
  SF_STATE="$d/state.json" SF_LOG="$d/log" SF_LOCK="$SP/home/$b/claim.lock" SF_HOST=https://gitlab.example.com \
    HOME="$d/home" PATH="$SP/bin:$PATH" python3 "$SP/home/$b/forge.py" "$@" > "$d/out" 2> "$d/err" < /dev/null || rc=$?
  t1=$(date +%s%N)
  echo "$rc" > "$d/rc"; echo $(( (t1 - t0) / 1000000 )) > "$d/ms"
  echo "$c.$b $1" >> "$SP/runs"
}

# The predicate of a check: Python with asserts, given out, err, err1 (stderr's first line), rc,
# backend, S0 / S1 (the state before / after), calls (the fake's log), reads, writes, created
# (the issue numbers created), ARGS (extra arguments) and everything of spl.py.
cat > "$SP/ev.py" <<'PY'
import json, os, sys
sys.path.insert(0, sys.argv[3])
from spl import *
run = sys.argv[1]
ARGS = sys.argv[5:]
def rd(n):
    try:
        return open(os.path.join(run, n), encoding="utf-8", errors="replace").read()
    except FileNotFoundError:
        return ""
out, err = rd("out"), rd("err")
err1 = (err.splitlines() or [""])[0]
rc = int(rd("rc").strip() or "-999")
backend = rd("backend").strip()
S0 = json.loads(rd("before.json") or "{}")
S1 = json.loads(rd("state.json") or "{}")
calls = [json.loads(l) for l in rd("log").splitlines() if l.strip()]
reads = [c for c in calls if c["kind"] == "read"]
writes = [c for c in calls if c["kind"] != "read"]
created = created_numbers(S0, S1) if S0 and S1 else []
def kinds(k):
    return [c for c in writes if c["kind"] == k]
def no_call():
    assert calls == [], calls
def no_write():
    assert writes == [], [(c["kind"], c.get("issue"), c["argv"][:4]) for c in writes]
    assert created == [], created
def usage():
    assert rc == 2 and out == "", (rc, out, err)
    no_call()
    assert err1.startswith("forge: "), err
def refused(verb, *words):
    assert rc == 5, (rc, out, err)
    assert out == "", out
    assert err1.startswith(f"forge: {verb}: refused: "), err
    for w in words:
        assert w in err1[len(f"forge: {verb}: refused: "):], (w, err1)
    no_write()
def comment_bodies(n, since_ids=()):
    return [c["body"] for c in S1["comments"] if c["issue"] == n and c["id"] not in since_ids]
def labels_of(n):
    return S1["issues"][str(n)]["labels"]
exec(compile(open(sys.argv[2], encoding="utf-8").read(), sys.argv[2], "exec"))
PY
# sp_same <case>: the GitLab run printed the same stdout, stderr first line and exit code.
sp_same() {
  python3 - "$SP/run/$1.github" "$SP/run/$1.gitlab" <<'PY'
import sys
def rd(d, n):
    return open(f"{d}/{n}", encoding="utf-8", errors="replace").read()
a, b = sys.argv[1:]
assert rd(a, "out") == rd(b, "out"), (rd(a, "out"), rd(b, "out"))
assert rd(a, "rc") == rd(b, "rc"), (rd(a, "rc"), rd(b, "rc"))
# Exit 1 (a forge call failed): the spec gives no stderr text, and #45 passes the tool's own stderr
# through (gh's or glab's), so its first line is not compared.
if rd(a, "rc").strip() != "1":
    assert (rd(a, "err").splitlines() or [""])[0] == (rd(b, "err").splitlines() or [""])[0], (rd(a, "err"), rd(b, "err"))
PY
}
# sp_pred: the predicate on stdin, saved; prints its path.
sp_pred() { local f; f="$(mktemp "$SP/pred/XXXXXXXX")"; cat > "$f"; echo "$f"; }
# sp_ev <case.backend> <pred> [args...]
sp_ev() { local r="$1" p="$2"; shift 2; python3 "$SP/ev.py" "$SP/run/$r" "$p" "$SP_FX" -- "$@"; }
# sp_ev2 <case> <pred>: the predicate holds on both backends' runs of the case.
sp_ev2() { sp_ev "$1.github" "$2" && sp_ev "$1.gitlab" "$2"; }
# sp_both "<name>" <case> <state> <forge.py args...> <<'PY' predicate PY: both backends, two checks.
sp_both() {
  local name="$1" c="$2" st="$3" p; shift 3
  p="$(sp_pred)"
  sp_run "$c" github "$st" "$@"
  sp_run "$c" gitlab "$st" "$@"
  check "$name — GitHub" "sp_ev '$c.github' '$p'"
  check "$name — GitLab, with the same stdout, stderr first line and exit code as GitHub" "sp_ev '$c.gitlab' '$p' && sp_same '$c'"
}
# sp_both_args: as sp_both, with predicate arguments: sp_both_args "<name>" <case> <state> <pred> <pargs> -- <args...>
sp_both_args() {
  local name="$1" c="$2" st="$3" p="$4" pa="$5"; shift 6
  sp_run "$c" github "$st" "$@"
  sp_run "$c" gitlab "$st" "$@"
  check "$name — GitHub" "sp_ev '$c.github' '$p' $pa"
  check "$name — GitLab, with the same stdout, stderr first line and exit code as GitHub" "sp_ev '$c.gitlab' '$p' $pa && sp_same '$c'"
}

# =============================================================================================
# Text checks on the rendered instructions, the policy and the docs
# =============================================================================================
cat > "$SP/txt.py" <<'PY'
import os, re, sys
def collapse(s):
    return " ".join(s.split())
def plain(s):
    return collapse(s.replace("**", "").replace("`", ""))
def text(p):
    return open(p, encoding="utf-8").read()
ITEM = re.compile(r"\s*(?:[-*+] |\d+\. |#{1,6} )")
def blocks(t):
    """Paragraphs: a line that starts a list item, a heading or follows a blank line starts a new
    one; the lines that follow it, not blank and not starting an item, belong to it."""
    out, cur = [], []
    for line in t.split("\n"):
        if not line.strip():
            if cur:
                out.append(" ".join(cur)); cur = []
            continue
        if ITEM.match(line) and cur:
            out.append(" ".join(cur)); cur = []
        cur.append(line)
    if cur:
        out.append(" ".join(cur))
    return [collapse(b) for b in out]
def section(t, start, stops):
    i = t.find(start)
    assert i >= 0, f"no {start!r}"
    j = min([k for k in (t.find(s, i + len(start)) for s in stops) if k >= 0] or [len(t)])
    return t[i:j]
mode, path, *a = sys.argv[1:]
t = text(path)
if mode == "holds":                    # holds FILE STR...: collapsed text holds every string
    for s in a:
        assert collapse(s) in collapse(t), f"missing {s!r}"
elif mode == "holds-plain":            # the same, ** and backticks dropped on both sides
    for s in a:
        assert plain(s) in plain(t), f"missing {s!r}"
elif mode == "para":                   # para FILE STR...: one paragraph holds every string
    assert any(all(collapse(s) in b for s in a) for b in blocks(t)), f"no paragraph holds all of {a!r}"
elif mode == "para-plain":
    assert any(all(plain(s) in plain(b) for s in a) for b in blocks(t)), f"no paragraph holds all of {a!r}"
elif mode == "para-ci":                # case ignored
    assert any(all(collapse(s).lower() in b.lower() for s in a) for b in blocks(t)), f"no paragraph holds all of {a!r}"
elif mode == "para-without":           # para-without FILE NEG STR...: and that paragraph lacks NEG
    neg, *want = a
    ok = [b for b in blocks(t) if all(collapse(s) in b for s in want)]
    assert ok, f"no paragraph holds all of {want!r}"
    assert any(neg not in b for b in ok), f"the paragraph holds {neg!r}"
elif mode == "input2":                 # input2 FILE STR...: the gatekeeper's Input 2 holds them
    s2 = collapse(section(t, "**Input 2", ["**My escalations", "**Input 3", "\n## "]))
    for s in a:
        assert collapse(s) in s2, f"Input 2 lacks {s!r}"
elif mode == "input2-plain":
    s2 = plain(section(t, "**Input 2", ["**My escalations", "**Input 3", "\n## "]))
    for s in a:
        assert plain(s) in s2, f"Input 2 lacks {s!r}"
elif mode == "input2-para":            # one paragraph of Input 2 holds them all (plain)
    s2 = section(t, "**Input 2", ["**My escalations", "**Input 3", "\n## "])
    assert any(all(plain(s) in plain(b) for s in a) for b in blocks(s2)), f"no paragraph of Input 2 holds all of {a!r}"
elif mode == "input2-order":           # input2-order FILE A B: A comes before B in Input 2
    s2 = collapse(section(t, "**Input 2", ["**My escalations", "**Input 3", "\n## "]))
    i, j = s2.find(collapse(a[0])), s2.find(collapse(a[1]))
    assert i >= 0 and j >= 0 and i < j, (i, j)
elif mode == "order":                  # order FILE A B: A first occurs before B
    c = collapse(t)
    i, j = c.find(collapse(a[0])), c.find(collapse(a[1]))
    assert i >= 0 and j >= 0 and i < j, (i, j)
elif mode == "after-why":              # after-why POLICY COMMENT: the comment is the line after the rule's why
    import yaml
    yaml.safe_load(t)
    ls = t.split("\n")
    i = next(k for k, l in enumerate(ls) if l.strip() == "- id: product-go-no-go")
    assert ls[i + 1].strip() == 'when: "a new topic leaves intake (the PO\'s opportunity brief)"', ls[i + 1]
    assert ls[i + 2].strip() == 'why: "Prioritising is a product decision, not an agent\'s."', ls[i + 2]
    assert ls[i + 3].strip() == a[0], ls[i + 3]
elif mode == "same-policy":            # same-policy NEW FROZEN: the same data once parsed; the rule has only id, when, why
    import yaml
    new, frozen = yaml.safe_load(t), yaml.safe_load(text(a[0]))
    assert new == frozen, "the policy's data changed"
    rule = [r for r in new["always"] if r.get("id") == "product-go-no-go"]
    assert len(rule) == 1 and set(rule[0]) == {"id", "when", "why"}, rule
elif mode == "label":                  # label LABELS NAME DESC
    import yaml
    ls = yaml.safe_load(t)["labels"]
    m = [l for l in ls if l.get("name") == a[0]]
    assert len(m) == 1 and m[0].get("description") == a[1], m
elif mode == "no-precheck":            # no-precheck AUTOMATIONS WORD: no precheck names WORD
    import yaml
    d = yaml.safe_load(t)
    assert d["automations"] and all(a[0] not in str(x.get("precheck", "")) for x in d["automations"])
elif mode == "precheck":               # precheck AUTOMATIONS BOT WORD: that bot's precheck names WORD
    import yaml
    d = yaml.safe_load(t)
    m = [x for x in d["automations"] if x.get("bot") == a[0]]
    assert m and all(a[1] in str(x.get("precheck", "")) for x in m), m
elif mode == "docstring":              # docstring FORGE REGEX...: the usage header holds lines matching each
    import ast
    doc = ast.get_docstring(ast.parse(t)) or ""
    for r in a:
        assert re.search(r, doc, re.M), f"no line matches {r!r}"
elif mode == "md-section":             # md-section FILE TITLE STR|re:REGEX...: the section titled TITLE holds them
    m = re.search(r"^(#{1,6}) " + re.escape(a[0]) + r"\s*$", t, re.M)
    assert m, f"no section {a[0]!r}"
    rest = t[m.end():]
    nxt = re.search(r"^#{1," + str(len(m.group(1))) + r"} ", rest, re.M)
    body = plain(rest[: nxt.start()] if nxt else rest)
    for s in a[1:]:
        if s.startswith("re:"):
            assert re.search(s[3:], body), f"no match for {s!r}"
        else:
            assert plain(s) in body, f"missing {s!r}"
elif mode == "changelog":              # changelog FILE STR...: the ## section linking #67 holds them
    secs = ["## " + s for s in t.split("\n## ")[1:]]
    m = [s for s in secs if "issues/67)" in s or "issues/67 " in s or "#67" in s]
    assert m, "no ## section names #67"
    for s in a:
        assert any(s.lower() in plain(x).lower() for x in m), f"the #67 section lacks {s!r}"
else:
    raise SystemExit(f"txt.py: unknown mode {mode}")
PY
sp_t() { python3 "$SP/txt.py" "$@"; }
SP_PO="$SP_OUT/bots/po/SOUL.md"; SP_GK="$SP_OUT/bots/gatekeeper/SOUL.md"; SP_RL="$SP_OUT/bots/release/SOUL.md"
SP_CMD="python3 $SP_OUT/forge.py"
SP_STEP5='Ask for the decision (rule `product-go-no-go`): a "Needs a human" comment with `<!-- factory:next=factory:ready-for-spec -->`, then remove `factory:intake` and `factory:in-progress` and add `factory:needs-human`.'
SP_C19='# A sub-topic that forge.py issue-split creates from a split plan the owner approved never enters intake: that one Go covers it. Nothing else skips this rule.'
SP_INACTIVE='no user entry point reaches it and no user documentation mentions it'

# --- AC1: size signals ------------------------------------------------------------------------
check "#67 AC1 — the po SOUL says a topic is large (L) with the thresholds 'more than 5', '3 or more independent parts' and '4 or more'" \
  "sp_t holds '$SP_PO' 'more than 5' '3 or more independent parts' '4 or more'"

# --- AC2: large means a split plan ------------------------------------------------------------
check "#67 AC2 — the po SOUL posts a comment headed '### 🧭 po — Split plan' with one fenced block opened by '\`\`\`factory-split'" \
  "sp_t holds '$SP_PO' '### 🧭 po — Split plan' '\`\`\`factory-split'"
check "#67 AC2 — the po SOUL says that without 3 shippable pieces the Size line reads 'L, not split: <reason>'" \
  "sp_t holds '$SP_PO' 'L, not split: <reason>'"
check "#67 AC2 — the po SOUL says a topic for which issue-part prints a piece is never split" \
  "sp_t para-plain '$SP_PO' 'issue-part' 'never split'"
check "#67 AC2 — the sentence of step 5 checked by #54 AC1 stays verbatim in the po SOUL" \
  "sp_t holds '$SP_PO' \"\$SP_STEP5\""

# =============================================================================================
# AC3-AC5: split-check on plan blocks (one state per case, both backends)
# =============================================================================================
# The table: one line per case, "<case>\t<accept|refuse>\t<label>\t<sha or fields;...>".
python3 - "$SP_FX" "$SP/st" > "$SP/table.tsv" <<'PY'
import copy, json, sys
sys.path.insert(0, sys.argv[1])
from spl import *
D = sys.argv[2]
def plan_n(n):
    s = []
    for k in range(1, n + 1):
        x = {"title": f"Piece {k}", "problem": f"Problem {k}.", "criteria": [f"Criterion {k}"],
             "after": list(range(1, n)) if k == n else []}
        x["activates" if k == n else "inactive"] = f"Check {k}."
        s.append(x)
    return {"version": 1, "subtopics": s}
def mod(f, p=None):
    p = copy.deepcopy(p or plan4()); f(p); return p
def put(case, kind, label, data, plan=None, block=None, raw=None):
    S = base(plan=plan if plan is not None else plan4(), block=block, plan_raw=raw)
    json.dump(S, open(f"{D}/{case}.json", "w", encoding="utf-8"), ensure_ascii=False)
    print(f"{case}\t{kind}\t{label}\t{data}")
def ok(case, label, plan, block=None):
    put(case, "accept", label, sha(plan), plan=plan, block=block)
def no(case, label, fields, plan=None, block=None, raw=None):
    put(case, "refuse", label, fields, plan=plan, block=block, raw=raw)
def st(k):
    return lambda p: p["subtopics"][k - 1]
def setk(k, key, v):
    def f(p):
        p["subtopics"][k - 1][key] = v
    return f
def delk(k, key):
    def f(p):
        del p["subtopics"][k - 1][key]
    return f
# AC3: accepted blocks
ok("a3_4", "the plan of 4 sub-topics", plan4())
ok("a3_3", "3 sub-topics", plan_n(3))
ok("a3_5", "5 sub-topics", plan_n(5))
big = plan_n(3)
big["subtopics"][0].update(title="T" * 100, problem=("p" * 99 + "\n") * 19 + "p" * 100,
                           criteria=["c" * 300] * 10, inactive="i" * 300)
big["subtopics"][2]["activates"] = "a" * 300
ok("a3_max", "every field at its maximum length (title 100, problem 2000, 10 criteria of 300, inactive and activates 300)", big)
ok("a3_min", "every field at its minimum (1 character, 1 criterion)",
   {"version": 1, "subtopics": [
       {"title": "a", "problem": "b", "criteria": ["c"], "after": [], "inactive": "d"},
       {"title": "e", "problem": "f", "criteria": ["g"], "after": [1], "inactive": "h"},
       {"title": "i", "problem": "j", "criteria": ["k"], "after": [2, 1], "activates": "l"}]})
ok("a3_utf8", "UTF-8 text (é → ✓, 漢字) in every field",
   mod(lambda p: [x.update(title="Exporter é → ✓ 漢字") for x in p["subtopics"]]))
ok("a3_reform", "the same block reformatted (compact, keys in another order): the same hash", plan4(),
   block=block_text(plan4(), "compact-reordered"))
changed = mod(lambda p: p["subtopics"][0]["criteria"].append("one more"))
assert sha(changed) != sha(plan4())
ok("a3_changed", "a block with one changed value: another hash", changed)
# AC4: refused blocks
no("r4_two", "a plan with 2 sub-topics", "subtopics", plan=plan_n(2))
no("r4_six", "a plan with 6 sub-topics", "subtopics", plan=plan_n(6))
no("r4_self", "an after naming its own index", "subtopics[2].after", plan=mod(setk(2, "after", [2])))
no("r4_later", "an after naming a later index", "subtopics[2].after", plan=mod(setk(2, "after", [3])))
no("r4_zero", "an after naming 0", "subtopics[2].after", plan=mod(setk(2, "after", [0])))
no("r4_neg", "an after naming -1", "subtopics[2].after", plan=mod(setk(2, "after", [-1])))
no("r4_dup", "an after with a duplicate", "subtopics[3].after", plan=mod(setk(3, "after", [1, 1])))
no("r4_str", "an after holding a string '1'", "subtopics[3].after", plan=mod(setk(3, "after", ["1"])))
no("r4_float", "an after holding 1.5", "subtopics[3].after", plan=mod(setk(3, "after", [1.5])))
no("r4_bool", "an after holding true", "subtopics[3].after", plan=mod(setk(3, "after", [True])))
no("r4_notlist", "an after that is not a list", "subtopics[3].after", plan=mod(setk(3, "after", 1)))
no("r4_lastmiss", "a last sub-topic whose after misses one index", "subtopics[4].after", plan=mod(setk(4, "after", [1, 2])))
no("r4_unknown", "an unknown key in a sub-topic", "subtopics[2];owner", plan=mod(setk(2, "owner", "x")))
no("r4_unknowntop", "an unknown top-level key", "extra", plan=mod(lambda p: p.update(extra=1)))
no("r4_missing", "a missing key (criteria)", "subtopics[2];criteria", plan=mod(delk(2, "criteria")))
no("r4_missafter", "a missing key (after)", "subtopics[1];after", plan=mod(delk(1, "after")))
no("r4_noversion", "no version", "version", plan=mod(lambda p: p.pop("version")))
no("r4_version2", "version 2", "version", plan=mod(lambda p: p.update(version=2)))
no("r4_versionstr", "version '1' (a string)", "version", plan=mod(lambda p: p.update(version="1")))
no("r4_nosub", "no subtopics", "subtopics", plan={"version": 1})
no("r4_subobj", "subtopics that is not a list", "subtopics", plan={"version": 1, "subtopics": {}})
no("r4_inactlast", "inactive on the last one", "subtopics[4].inactive", plan=mod(setk(4, "inactive", "x")))
no("r4_actother", "activates on another one", "subtopics[2].activates", plan=mod(setk(2, "activates", "x")))
no("r4_noinact", "no inactive on a sub-topic before the last", "subtopics[2];inactive", plan=mod(delk(2, "inactive")))
no("r4_noact", "no activates on the last one", "subtopics[4];activates", plan=mod(delk(4, "activates")))
no("r4_title101", "a title of 101 characters", "subtopics[1].title", plan=mod(setk(1, "title", "T" * 101)))
no("r4_title0", "an empty title", "subtopics[1].title", plan=mod(setk(1, "title", "")))
no("r4_title2l", "a title of two lines", "subtopics[1].title", plan=mod(setk(1, "title", "one\ntwo")))
no("r4_titlenum", "a title that is a number", "subtopics[1].title", plan=mod(setk(1, "title", 42)))
no("r4_prob2001", "a problem of 2001 characters", "subtopics[1].problem", plan=mod(setk(1, "problem", "p" * 2001)))
no("r4_prob0", "an empty problem", "subtopics[1].problem", plan=mod(setk(1, "problem", "")))
no("r4_crit0", "an empty criteria list", "subtopics[1].criteria", plan=mod(setk(1, "criteria", [])))
no("r4_crit11", "11 criteria", "subtopics[1].criteria", plan=mod(setk(1, "criteria", ["c"] * 11)))
no("r4_crit301", "a criterion of 301 characters", "subtopics[1].criteria", plan=mod(setk(1, "criteria", ["c" * 301])))
no("r4_critempty", "an empty criterion", "subtopics[1].criteria", plan=mod(setk(1, "criteria", [""])))
no("r4_crit2l", "a criterion of two lines", "subtopics[1].criteria", plan=mod(setk(1, "criteria", ["a\nb"])))
no("r4_inact301", "an inactive of 301 characters", "subtopics[1].inactive", plan=mod(setk(1, "inactive", "i" * 301)))
no("r4_inact2l", "an inactive of two lines", "subtopics[1].inactive", plan=mod(setk(1, "inactive", "a\nb")))
no("r4_act301", "an activates of 301 characters", "subtopics[4].activates", plan=mod(setk(4, "activates", "a" * 301)))
no("r4_twoblocks", "a second factory-split block", "", raw=plan_body(block_text(plan4()), fences=2))
no("r4_noblock", "no factory-split block", "", raw="### 🧭 po — Split plan\n\n- **Size**: L\n\nNo block here.\n")
no("r4_badjson", "invalid JSON", "", block='{"version": 1, "subtopics": [')
no("r4_array", "a JSON array, not an object", "", block="[1, 2, 3]")
# AC5: laundered lines in plan text
FIELDS = [("title", 1, "subtopics[1].title"), ("problem", 1, "subtopics[1].problem"),
          ("criteria", 1, "subtopics[1].criteria"), ("inactive", 1, "subtopics[1].inactive"),
          ("activates", 4, "subtopics[4].activates")]
BAD = [("dep1", "Depends on #4"), ("dep2", "- depends on: #4"), ("dep3", "   * DEPENDS ON #4 and #5"),
       ("part1", "Part of #3"), ("part2", "  - part of the big feature"), ("part3", "* PART OF #3"),
       ("com1", "<!-- hidden -->"), ("com2", "-->"), ("com3", "   <!--"),
       ("fence1", "```"), ("fence2", "~~~"), ("fence3", "```python")]
GOOD = [("quote", "> Depends on #4"), ("words", "This depends on #4 being merged first."), ("ref", "#4")]
def put_line(key, k, line):
    def f(p):
        x = p["subtopics"][k - 1]
        if key == "problem":
            x[key] = "First line.\n" + line + "\nLast line."
        elif key == "criteria":
            x[key] = [line, "A plain criterion"]
        else:
            x[key] = line
    return f
for key, k, field in FIELDS:
    for name, line in BAD:
        no(f"r5_{key}_{name}", f"a {key} holding the line {line!r}", field, plan=mod(put_line(key, k, line)))
    for name, line in GOOD:
        ok(f"a5_{key}_{name}", f"a {key} holding {line!r}", mod(put_line(key, k, line)))
PY
SP_P_ACCEPT="$(sp_pred <<'PY'
assert rc == 0, (rc, out, err)
assert out == f"sha256={ARGS[0]}\n", (out, ARGS[0])
no_write()
PY
)"
SP_P_REFUSE="$(sp_pred <<'PY'
fields = [f for f in ARGS[0].split(";") if f] if ARGS else []
refused("split-check", *fields)
PY
)"
while IFS=$'\t' read -r sp_c sp_kind sp_label sp_data; do
  case "$sp_c" in a3_*) sp_ac=AC3 ;; r4_*) sp_ac=AC4 ;; *) sp_ac=AC5 ;; esac
  if [ "$sp_kind" = accept ]; then
    sp_both_args "#67 $sp_ac — split-check accepts $sp_label: exit 0, one line sha256=<hash of the canonical JSON>" \
      "$sp_c" "$sp_c" "$SP_P_ACCEPT" "'$sp_data'" -- split-check -R o/r 10 1001
  else
    sp_both_args "#67 $sp_ac — split-check refuses $sp_label: exit 5, nothing on stdout, stderr 'forge: split-check: refused: ' naming ${sp_data:-the block}" \
      "$sp_c" "$sp_c" "$SP_P_REFUSE" "'$sp_data'" -- split-check -R o/r 10 1001
  fi
done < "$SP/table.tsv"
check "#67 AC3 — control: the case table holds 8 accepted and 43 refused blocks, and AC5's 60 laundered lines and 15 accepted ones" \
  "[ \$(grep -c \$'^a3_' '$SP/table.tsv') -eq 8 ] && [ \$(grep -c \$'^r4_' '$SP/table.tsv') -eq 43 ] && [ \$(grep -c \$'^r5_' '$SP/table.tsv') -eq 60 ] && [ \$(grep -c \$'^a5_' '$SP/table.tsv') -eq 15 ]"

# =============================================================================================
# AC6: the split-check verb
# =============================================================================================
sp_state main <<'PY'
PY
sp_both "#67 AC6 — split-check -R o/r 10 1001 on the trusted plan: exit 0, exactly 'sha256=<64 hex>' of json.dumps(sort_keys, ensure_ascii=False, separators=(',', ':')), only reads" \
  c6ok main split-check -R o/r 10 1001 <<'PY'
assert rc == 0, (rc, out, err)
assert out == f"sha256={sha(plan4())}\n", out
assert len(sha(plan4())) == 64
no_write()
assert reads, "no read"
PY
sp_both "#67 AC6 — split-check on a comment that is on another issue (#9): exit 5, nothing created, nothing on stdout" \
  c6other main split-check -R o/r 10 1003 <<'PY'
refused("split-check")
PY
sp_state c6stranger <<'PY'
S["comments"][0]["author"] = "stranger"
PY
sp_both "#67 AC6 — split-check on a plan by an untrusted author (a stranger): exit 5" \
  c6stranger c6stranger split-check -R o/r 10 1001 <<'PY'
refused("split-check")
PY
sp_state c6reporter <<'PY'
S["comments"][0]["author"] = "reporter"
PY
sp_both "#67 AC6 — split-check on a plan by an untrusted author (CONTRIBUTOR on GitHub, Reporter on GitLab): exit 5" \
  c6reporter c6reporter split-check -R o/r 10 1001 <<'PY'
refused("split-check")
PY
sp_both "#67 AC6 — split-check on a comment id that does not exist: exit 5" \
  c6none main split-check -R o/r 10 4242 <<'PY'
refused("split-check")
PY
sp_state c6fail <<'PY'
S["fail"] = [{"kind": "read"}]
PY
sp_both "#67 AC6 — split-check when a forge read fails (HTTP 500): exit 1, nothing on stdout" \
  c6fail c6fail split-check -R o/r 10 1001 <<'PY'
assert rc == 1, (rc, out, err)
assert out == ""
no_write()
PY
sp_u=0
for sp_args in "split-check -R o/r 10" "split-check -R o/r 10 abc" "split-check -R o/r 10 0" "split-check -R o/r 10 1001 7" "split-check -R o/r x 1001" "split-check 10 1001"; do
  sp_u=$((sp_u + 1)); read -r -a sp_a <<< "$sp_args"
  sp_both "#67 AC6 — usage error '$sp_args': exit 2, nothing on stdout, no call" "c6u$sp_u" main "${sp_a[@]}" <<'PY'
usage()
PY
done
sp_run c6cfg none main split-check -R o/r 10 1001
check "#67 AC6 — no forge.json: split-check exits 3, nothing on stdout, no call" \
  "sp_ev c6cfg.none '$(sp_pred <<'PY'
assert rc == 3 and out == "", (rc, out, err)
no_call()
PY
)'"

# =============================================================================================
# AC7: one Needs a human for the plan (po SOUL)
# =============================================================================================
check "#67 AC7 — the po SOUL runs split-check on its own plan comment: '$SP_CMD split-check -R $SP_REPO'" \
  "sp_t holds '$SP_PO' '$SP_CMD split-check -R $SP_REPO'"
check "#67 AC7 — the po SOUL's escalation: rule product-go-no-go, If human:go 'the forge helper creates the N sub-topics from this plan, they go to spec without a Go of their own', If human:no-go 'the topic is closed as not planned'" \
  "sp_t holds '$SP_PO' 'the forge helper creates the N sub-topics from this plan, they go to spec without a Go of their own' 'the topic is closed as not planned' 'product-go-no-go'"
check "#67 AC7 — the po SOUL's escalation holds the lines '<!-- factory:next=factory:split -->' and '<!-- factory:split-plan=<comment-id> sha256=<hex> -->'" \
  "sp_t holds '$SP_PO' '<!-- factory:next=factory:split -->' '<!-- factory:split-plan=<comment-id> sha256=<hex> -->'"
check "#67 AC7 — the po SOUL fixes a refused plan in a new comment, never an edit, at most twice" \
  "sp_t holds-plain '$SP_PO' 'new comment' 'never an edit' 'at most twice'"

# =============================================================================================
# AC11, AC20: issue-split creates the sub-topics (the main run), then AC12-AC15 from it
# =============================================================================================
SP_P_MAIN="$(sp_pred <<'PY'
p = plan4(); hexd = sha(p)
nums = {1: 13, 2: 14, 3: 15, 4: 16}
assert rc == 0, (rc, out, err)
assert out == "#13 1/4 created\n#14 2/4 created\n#15 3/4 created\n#16 4/4 created\n", out
assert created == [13, 14, 15, 16], created
cr = kinds("create")
assert [c["title"] for c in cr] == [title_of(p, k) for k in range(1, 5)], [c["title"] for c in cr]
for k, c in enumerate(cr, 1):
    want = body_of(p, k, nums, backend)
    got = S1["issues"][str(nums[k])]["body"]
    assert got in (want, want + "\n"), (k, got, want)
    assert not c.get("labels"), ("created with labels", c.get("labels"))
PY
)"
sp_both_args "#67 AC11 — issue-split -R o/r 10: creates #13-#16 in order, title '<title> (<k>/4 of #10)', the body of criterion 11 exactly, no label; stdout '#<m> <k>/4 created'" \
  split main "$SP_P_MAIN" "" -- issue-split -R o/r 10
SP_P_HAND="$(sp_pred <<'PY'
order = [c["kind"] for c in writes]
assert order == ["create"] * 4 + ["label"] * 4 + ["comment"], order
lab = [(c["issue"], sorted(c["labels"]), c.get("remove") or []) for c in kinds("label")]
assert lab == [(13, ["factory:ready-for-spec"], []), (14, ["factory:ready-for-spec"], []),
               (15, ["factory:blocked", "factory:ready-for-spec"], []),
               (16, ["factory:blocked", "factory:ready-for-spec"], [])], lab
for m in (13, 14, 15, 16):
    bad = [l for l in labels_of(m) if l in ("factory:intake", "factory:needs-human", "owner:topic") or l.startswith("human:")]
    assert not bad, (m, bad)
assert labels_of(10) == S0["issues"]["10"]["labels"], "the parent's labels changed"
PY
)"
check "#67 AC11 — hand-over: only once all 4 exist, one label call each in order 13..16: factory:ready-for-spec, plus factory:blocked for 15 and 16 (an open dependency); no intake, needs-human, human:* or owner:topic — GitHub" "sp_ev split.github '$SP_P_HAND'"
check "#67 AC11 — hand-over: only once all 4 exist, one label call each in order 13..16: factory:ready-for-spec, plus factory:blocked for 15 and 16 (an open dependency); no intake, needs-human, human:* or owner:topic — GitLab" "sp_ev split.gitlab '$SP_P_HAND'"
SP_P_DONE="$(sp_pred <<'PY'
p = plan4(); hexd = sha(p)
cm = kinds("comment")
assert len(cm) == 1 and cm[0]["issue"] == 10 and writes[-1] is cm[0], [(c["kind"], c.get("issue")) for c in writes]
b = cm[0]["body"]
ls = [l.rstrip() for l in b.split("\n")]
assert ls[0] == "### 🧩 Split into sub-topics", ls[0]
items = [l for l in ls if l.startswith("- #")]
assert items == ["- #13 Parse the split block (piece 1 of 4)", "- #14 Create the sub-topics (piece 2 of 4)",
                 "- #15 Read a piece (piece 3 of 4)", "- #16 Turn the split on (piece 4 of 4)"], items
assert f"<!-- factory:split-done plan=1001 sha256={hexd} -->" in ls, ls
PY
)"
check "#67 AC11 — last, one comment on #10: '### 🧩 Split into sub-topics', '- #<m> <title> (piece <k> of 4)' per sub-topic, '<!-- factory:split-done plan=1001 sha256=<hex> -->' — GitHub" "sp_ev split.github '$SP_P_DONE'"
check "#67 AC11 — last, one comment on #10: '### 🧩 Split into sub-topics', '- #<m> <title> (piece <k> of 4)' per sub-topic, '<!-- factory:split-done plan=1001 sha256=<hex> -->' — GitLab" "sp_ev split.gitlab '$SP_P_DONE'"
SP_P_AC20="$(sp_pred <<'PY'
first_label = next(i for i, c in enumerate(writes) if c["kind"] == "label")
assert all(c["kind"] == "create" for c in writes[:first_label]) and len(writes[:first_label]) == 4
for m in (13, 14, 15, 16):
    assert "factory:ready-for-spec" in labels_of(m), (m, labels_of(m))
PY
)"
check "#67 AC20 — the sub-topics enter at factory:ready-for-spec (spec's input label) only at the hand-over, after the 4 creates — GitHub" "sp_ev split.github '$SP_P_AC20'"
check "#67 AC20 — the sub-topics enter at factory:ready-for-spec (spec's input label) only at the hand-over, after the 4 creates — GitLab" "sp_ev split.gitlab '$SP_P_AC20'"
check "#67 AC20 — spec's automation still takes factory:ready-for-spec (its precheck names it)" \
  "sp_t precheck '$SP_OUT/automations.yaml' spec factory:ready-for-spec"

# --- AC10: the issue-split verb ---------------------------------------------------------------
SP_P_LOCK="$(sp_pred <<'PY'
assert calls and all(c["lock_held"] for c in calls), [(c["kind"], c["lock_held"]) for c in calls]
PY
)"
check "#67 AC10 — issue-split holds claim.lock (an exclusive flock) during every forge call of its run — GitHub" "sp_ev split.github '$SP_P_LOCK'"
check "#67 AC10 — issue-split holds claim.lock (an exclusive flock) during every forge call of its run — GitLab" "sp_ev split.gitlab '$SP_P_LOCK'"
sp_wait() { # backend: another process holds claim.lock for 2 s; issue-split waits for it
  local b="$1"; local r="$SP/run/lockw.$b.ready"; rm -f "$r"; : > "$SP/home/$b/claim.lock"
  python3 -c 'import fcntl, sys, time
f = open(sys.argv[1], "a"); fcntl.flock(f, fcntl.LOCK_EX); open(sys.argv[2], "w").close(); time.sleep(2)' \
    "$SP/home/$b/claim.lock" "$r" &
  local holder=$! i
  for i in $(seq 50); do [ -e "$r" ] && break; sleep 0.1; done
  sp_run "lockw" "$b" main issue-split -R o/r 10
  wait "$holder"
}
for sp_b in github gitlab; do
  sp_wait "$sp_b"
  check "#67 AC10 — issue-split waits for claim.lock held by another process, then splits ($sp_b)" \
    "[ \"\$(cat '$SP/run/lockw.$sp_b/rc')\" = 0 ] && [ \$(cat '$SP/run/lockw.$sp_b/ms') -ge 1500 ]"
done
sp_u=0
for sp_args in "issue-split -R o/r" "issue-split -R o/r 10 11" "issue-split -R o/r abc" "issue-split -R o/r 0" "issue-split -R o/r 10 --force" "issue-split 10"; do
  sp_u=$((sp_u + 1)); read -r -a sp_a <<< "$sp_args"
  sp_both "#67 AC10 — usage error '$sp_args': exit 2, nothing on stdout, no call" "c10u$sp_u" main "${sp_a[@]}" <<'PY'
usage()
PY
done
sp_run c10cfg none main issue-split -R o/r 10
check "#67 AC10 — no forge.json: issue-split exits 3, nothing on stdout, no call" \
  "sp_ev c10cfg.none '$(sp_pred <<'PY'
assert rc == 3 and out == "", (rc, out, err)
no_call()
PY
)'"

# --- AC12: idempotent -------------------------------------------------------------------------
sp_both "#67 AC12 — a re-run after a complete split (split-done for the same pin): exit 0, '#<m> <k>/4 existing' for the 4, no write call" \
  c12done @split issue-split -R o/r 10 <<'PY'
assert rc == 0, (rc, out, err)
assert out == "#13 1/4 existing\n#14 2/4 existing\n#15 3/4 existing\n#16 4/4 existing\n", out
no_write()
PY
sp_state c12fail3 <<'PY'
S["fail"] = [{"kind": "create", "nth": 3}]
PY
sp_both "#67 AC12 — issue-create fails on the 3rd call: exit 1, #13 and #14 created without any label, no label call, no split-done comment" \
  c12fail3 c12fail3 issue-split -R o/r 10 <<'PY'
assert rc == 1, (rc, out, err)
assert created == [13, 14], created
assert labels_of(13) == [] and labels_of(14) == []
assert kinds("label") == [] and kinds("comment") == [], [c["kind"] for c in writes]
PY
sp_both "#67 AC12 — the re-run after it: finds 1 and 2, creates only 3 and 4 with 'Depends on' naming the numbers found, hands over 1 to 4, posts split-done; prints existing for 1-2, created for 3-4" \
  c12re3 @c12fail3 issue-split -R o/r 10 <<'PY'
p = plan4(); nums = {1: 13, 2: 14, 3: 15, 4: 16}
assert rc == 0, (rc, out, err)
assert out == "#13 1/4 existing\n#14 2/4 existing\n#15 3/4 created\n#16 4/4 created\n", out
assert created == [15, 16], created
for k in (3, 4):
    got = S1["issues"][str(nums[k])]["body"]; want = body_of(p, k, nums, backend)
    assert got in (want, want + "\n"), (k, got, want)
assert "Depends on #13\n" in S1["issues"]["15"]["body"] and "Depends on #13, #14, #15\n" in S1["issues"]["16"]["body"]
assert [c["issue"] for c in kinds("label")] == [13, 14, 15, 16], [c["issue"] for c in kinds("label")]
assert [c["kind"] for c in writes] == ["create", "create", "label", "label", "label", "label", "comment"], [c["kind"] for c in writes]
PY
sp_state c12faillab <<'PY'
S["fail"] = [{"kind": "label", "issue": 15}]
PY
sp_both "#67 AC12 — the hand-over fails on sub-topic 3: exit 1, 1 and 2 labelled, no split-done comment" \
  c12faillab c12faillab issue-split -R o/r 10 <<'PY'
assert rc == 1, (rc, out, err)
assert created == [13, 14, 15, 16], created
assert "factory:ready-for-spec" in labels_of(13) and "factory:ready-for-spec" in labels_of(14)
assert not any(l.startswith("factory:") for l in labels_of(15) + labels_of(16))
assert kinds("comment") == []
PY
sp_both "#67 AC12 — the re-run after it makes label calls for 3 and 4 only, then posts split-done; exit 0" \
  c12relab @c12faillab issue-split -R o/r 10 <<'PY'
assert rc == 0, (rc, out, err)
assert out == "#13 1/4 existing\n#14 2/4 existing\n#15 3/4 existing\n#16 4/4 existing\n", out
assert kinds("create") == []
assert [(c["issue"], sorted(c["labels"])) for c in kinds("label")] == [
    (15, ["factory:blocked", "factory:ready-for-spec"]), (16, ["factory:blocked", "factory:ready-for-spec"])], kinds("label")
assert len(kinds("comment")) == 1 and kinds("comment")[0]["issue"] == 10
PY
sp_state c12dup <<'PY'
h = sha(plan4())
S["issues"]["13"] = issue("A (1/4 of #10)", "x\n" + marker(1, 4, PLAN_ID, h), ME, T_LATER)
S["issues"]["14"] = issue("B (1/4 of #10)", "y\n" + marker(1, 4, PLAN_ID, h), ME, "2026-12-01T10:40:00Z")
PY
sp_both "#67 AC12 — two trusted issues holding the marker of the same piece: exit 5, nothing created, no write" \
  c12dup c12dup issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
check "#67 AC12 — a re-run ignores an issue holding the marker that was created before the plan (#11) or by an untrusted author (#12)" \
  "sp_ev2 split '$(sp_pred <<'PY'
assert created == [13, 14, 15, 16] and "#11" not in out and "#12" not in out, (created, out)
PY
)'"

# --- AC13: plan edited after the question -----------------------------------------------------
sp_state c13after <<'PY'
p = plan4(); p["subtopics"][1]["after"] = [1]
S["comments"][0]["body"] = plan_body(block_text(p)); S["comments"][0]["updated_at"] = T_LATER
PY
sp_both "#67 AC13 — the plan edited after the question (sub-topic 2 gets \"after\": [1]): exit 5 'plan changed since the question', no write call" \
  c13after c13after issue-split -R o/r 10 <<'PY'
refused("issue-split", "plan changed since the question")
PY
sp_state c13crit <<'PY'
p = plan4(); p["subtopics"][0]["criteria"].append("A criterion added later")
S["comments"][0]["body"] = plan_body(block_text(p)); S["comments"][0]["updated_at"] = T_LATER
PY
sp_both "#67 AC13 — the plan edited after the question (a new criterion): exit 5 'plan changed since the question', no write call" \
  c13crit c13crit issue-split -R o/r 10 <<'PY'
refused("issue-split", "plan changed since the question")
PY
sp_state c13missing <<'PY'
S["comments"][1]["body"] = escalation_body(4242, sha(plan4()))
PY
sp_both "#67 AC13 — a pinned comment id that does not exist: exit 5 'plan comment not found', no write call" \
  c13missing c13missing issue-split -R o/r 10 <<'PY'
refused("issue-split", "plan comment not found")
PY
sp_state c13other <<'PY'
S["comments"][1]["body"] = escalation_body(OTHER_ID, sha(plan4()))
PY
sp_both "#67 AC13 — a pinned comment that is on another issue: exit 5, no write call" \
  c13other c13other issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
sp_state c13untrusted <<'PY'
S["comments"][0]["author"] = "stranger"
PY
sp_both "#67 AC13 — a pinned plan comment by an untrusted author: exit 5, no write call" \
  c13untrusted c13untrusted issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY

# --- AC8: what the pin is ---------------------------------------------------------------------
SP_P_OK4="$(sp_pred <<'PY'
assert rc == 0, (rc, out, err)
assert out == "#13 1/4 created\n#14 2/4 created\n#15 3/4 created\n#16 4/4 created\n", out
PY
)"
sp_state c8edited <<'PY'
S["comments"][1]["updated_at"] = T_LATER
PY
sp_both "#67 AC8 — the escalation holding the pin was edited (updated_at differs from created_at): exit 5, nothing created" \
  c8edited c8edited issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
sp_state c8planafter <<'PY'
S["comments"][0]["created_at"] = S["comments"][0]["updated_at"] = "2026-12-01T10:10:00Z"
PY
sp_both "#67 AC8 — the plan comment was created after the escalation: exit 5, nothing created" \
  c8planafter c8planafter issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
sp_state c8lastwins <<'PY'
S["comments"][1]["body"] = escalation_body(PLAN_ID, "f" * 64)
S["comments"].append(comment(1004, PARENT, ME, escalation_body(PLAN_ID, sha(plan4())), "2026-12-01T10:20:00Z"))
PY
sp_both_args "#67 AC8 — the last trusted comment holding a pin is used (an earlier one pins a stale hash): the split runs" \
  c8lastwins c8lastwins "$SP_P_OK4" "" -- issue-split -R o/r 10
sp_state c8lastbad <<'PY'
S["comments"].append(comment(1004, PARENT, ME, escalation_body(PLAN_ID, "f" * 64), "2026-12-01T10:20:00Z"))
PY
sp_both "#67 AC8 — the last trusted pin holds another hash than the plan's (an earlier one is right): exit 5, nothing created" \
  c8lastbad c8lastbad issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
sp_state c8stranger <<'PY'
S["comments"].append(comment(1004, PARENT, "stranger", escalation_body(PLAN_ID, "f" * 64), "2026-12-01T10:20:00Z"))
PY
sp_both_args "#67 AC8 — a later pin line written by an untrusted author is ignored: the split runs on the trusted pin" \
  c8stranger c8stranger "$SP_P_OK4" "" -- issue-split -R o/r 10
sp_state c8nopin <<'PY'
S["comments"][1]["body"] = escalation_body(PLAN_ID, sha(plan4()), pin=False)
PY
sp_both "#67 AC8 — no trusted comment holds a factory:split-plan line: exit 5, nothing created" \
  c8nopin c8nopin issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
sp_state c8badpin <<'PY'
S["comments"][1]["body"] = S["comments"][1]["body"].replace("sha256=", "sha256= ")
PY
sp_both "#67 AC8 — a pin line that does not match the regex exactly (a space after sha256=) is no pin: exit 5" \
  c8badpin c8badpin issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
sp_state c8reform <<'PY'
S["comments"][0]["body"] = plan_body(block_text(plan4(), "compact-reordered")); S["comments"][0]["updated_at"] = T_LATER
PY
sp_both_args "#67 AC8 — the plan reformatted after the question (same values, so the same hash): the split runs" \
  c8reform c8reform "$SP_P_OK4" "" -- issue-split -R o/r 10

# --- AC9: only a Go counts --------------------------------------------------------------------
sp_g=0
for sp_case in "no factory:needs-human|factory:needs-human|" "no human:go (a comment saying human:go does not count)|human:go|" \
               "no factory:in-progress|factory:in-progress|" "human:no-go as well||human:no-go" "factory:split already||factory:split"; do
  sp_g=$((sp_g + 1)); sp_label="${sp_case%%|*}"; sp_rest="${sp_case#*|}"
  SP_DROP="${sp_rest%%|*}" SP_ADD="${sp_rest#*|}" sp_state "c9l$sp_g" <<'PY'
import os
drop, add = os.environ["SP_DROP"], os.environ["SP_ADD"]
S["issues"]["10"]["labels"] = [l for l in GO_LABELS if l != drop] + ([add] if add else [])
if drop == "human:go":
    S["comments"].append(comment(1005, PARENT, "yoan", "human:go\n\nGo ✅", "2026-12-01T10:20:00Z"))
PY
  sp_both "#67 AC9 — the parent has $sp_label: issue-split exits 5 and creates nothing" "c9l$sp_g" "c9l$sp_g" issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
done
sp_state c9closed <<'PY'
S["issues"]["10"]["state"] = "closed"; S["issues"]["10"]["state_reason"] = "completed"
PY
sp_both "#67 AC9 — a closed parent: issue-split exits 5 and creates nothing" c9closed c9closed issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
sp_state c11nested <<'PY'
S["issues"]["10"]["author"] = ME
S["issues"]["10"]["body"] = "A piece.\n" + marker(2, 3, 900, "a" * 64, parent=5)
PY
sp_both "#67 AC11 — a parent for which issue-part prints a piece (no nested split): exit 5, nothing created" \
  c11nested c11nested issue-split -R o/r 10 <<'PY'
refused("issue-split")
PY
check "#67 AC9 — gatekeeper Input 2 runs '$SP_CMD issue-split -R $SP_REPO <t>' when the last escalation holds a factory:split-plan marker" \
  "sp_t input2 '$SP_GK' '$SP_CMD issue-split -R $SP_REPO <t>' 'factory:split-plan'"
check "#67 AC9 — gatekeeper Input 2 runs issue-split before the label command of human:go" \
  "sp_t input2-order '$SP_GK' '$SP_CMD issue-split -R $SP_REPO <t>' '--remove factory:needs-human,human:go,factory:in-progress --add'"
check "#67 AC9 — on exit 0 the comment is 'Human decision: Go ✅, split into' and the numbers printed" \
  "sp_t input2 '$SP_GK' 'Human decision: Go ✅, split into'"
check "#67 AC9 — on any other exit no label is added: remove human:go and factory:in-progress, keep factory:needs-human, post a 'Needs a human' with Rule 'none: split refused'" \
  "sp_t input2-plain '$SP_GK' 'keep factory:needs-human' 'none: split refused' && sp_t input2-para '$SP_GK' 'human:go' 'factory:in-progress' 'keep factory:needs-human'"

# --- AC14: the same calls on both forges ------------------------------------------------------
cat > "$SP/sweep.py" <<'PY'
import json, os, sys
root, backend = sys.argv[1], sys.argv[2]
BAD = ("sub_issue", "sub-issue", "/links", "parent_id", "relationship", "epic", "--parent")
n_writes, bad = 0, []
for l in open(os.path.join(root, "runs")):
    case, verb = l.split()[:2]
    if not case.endswith("." + backend) or verb != "issue-split":
        continue
    for line in open(os.path.join(root, "run", case, "log"), encoding="utf-8"):
        c = json.loads(line); a = c["argv"]
        blob = json.dumps([a, c.get("endpoint"), c.get("query")])
        if any(b in blob for b in BAD):
            bad.append((case, "forbidden", a)); continue
        if backend == "github":
            if a[:1] == ["api"] and c["kind"] == "read":
                continue
            n_writes += 1
            # the forms of #45 AC19 and of issue-labels:
            ok = ((len(a) == 8 and a[:4] == ["issue", "create", "-R", "o/r"] and a[4] == "--title" and a[6] == "--body-file")
                  or (len(a) == 7 and a[:2] == ["issue", "comment"] and a[2].isdigit() and a[3:5] == ["-R", "o/r"] and a[5] == "--body-file")
                  or (len(a) == 7 and a[:2] == ["issue", "edit"] and a[2].isdigit() and a[3:5] == ["-R", "o/r"] and a[5] == "--add-label"))
            if not ok:
                bad.append((case, a))
        else:
            ep, m, inp = c.get("endpoint") or "", c.get("method"), c.get("input")
            if a[:3] != ["api", "--hostname", "gitlab.example.com"]:
                bad.append((case, "host", a)); continue
            if m == "GET":
                continue
            n_writes += 1
            ok = ((m == "POST" and ep == "projects/o%2Fr/issues" and isinstance(inp, dict) and set(inp) <= {"title", "description"})
                  or (m == "POST" and ep.startswith("projects/o%2Fr/issues/") and ep.endswith("/notes") and ep.split("/")[3].isdigit() and len(ep.split("/")) == 5 and isinstance(inp, dict) and set(inp) == {"body"})
                  or (m == "PUT" and ep.startswith("projects/o%2Fr/issues/") and len(ep.split("/")) == 4 and ep.split("/")[3].isdigit() and isinstance(inp, dict) and set(inp) == {"add_labels"}))
            if not ok:
                bad.append((case, m, ep, inp))
for b in bad[:5]:
    print(b)
sys.exit(1 if bad or n_writes < 30 else 0)
PY
check "#67 AC14 — GitHub: every issue-split run calls only 'gh api' reads, 'gh issue create -R o/r --title <t> --body-file <f>', 'gh issue comment <n> -R o/r --body-file <f>' and 'gh issue edit <m> -R o/r --add-label <labels>'; no sub-issue, link, parent, relationship or epic API" \
  "python3 '$SP/sweep.py' '$SP' github"
check "#67 AC14 — GitLab: every issue-split run calls only GET reads, POST projects/<P>/issues, POST projects/<P>/issues/<n>/notes and PUT projects/<P>/issues/<m> {add_labels}; no sub-issue, link, parent, relationship or epic API" \
  "python3 '$SP/sweep.py' '$SP' gitlab"

# --- AC15, AC17: issue-deps reads the order ---------------------------------------------------
for sp_kk in "13|" "14|" "15|#13 open" "16|#13 open,#14 open,#15 open"; do
  sp_m="${sp_kk%%|*}"; sp_w="${sp_kk#*|}"
  sp_both_args "#67 AC15 — issue-deps -R o/r $sp_m on the sub-topic created by issue-split prints one '#<m> open' line per index of its after ('${sp_w:-nothing}')" \
    "c15_$sp_m" @split "$(sp_pred <<'PY'
want = "".join(x + "\n" for x in ARGS[0].split(",") if x) if ARGS and ARGS[0] else ""
assert rc == 0, (rc, out, err)
assert out == want, (out, want)
no_write()
PY
)" "'$sp_w'" -- issue-deps -R o/r "$sp_m"
done
check "#67 AC17 — split-check accepts the plan whose piece 2 problem quotes a stranger's '> Depends on #9' (the main plan)" \
  "sp_ev2 c6ok '$(sp_pred <<'PY'
assert "> Depends on #9" in plan4()["subtopics"][1]["problem"]
assert rc == 0 and out == f"sha256={sha(plan4())}\n", (rc, out, err)
PY
)'"
check "#67 AC17 — issue-deps on that created sub-topic (#14, its body quoting '> Depends on #9') does not list #9 (GitHub and GitLab)" \
  "sp_ev2 c15_14 '$(sp_pred <<'PY'
assert "> Depends on #9" in S0["issues"]["14"]["body"], "the quoted line is not in the body"
assert rc == 0 and "#9" not in out, (rc, out, err)
PY
)'"
check "#67 AC17 — the po SOUL says the plan's fields are po's own words and a stranger's text is quoted with '>' and never pasted as a criterion" \
  "sp_t holds-plain '$SP_PO' 'own words' && sp_t para-plain '$SP_PO' '>' 'never pasted as a criterion'"

# --- AC18: the issue-part verb ----------------------------------------------------------------
sp_state parts <<'PY'
h = sha(plan4()); T = "2026-12-01T11:00:00Z"
def put(n, body, author=ME, state="open"):
    S["issues"][str(n)] = issue(f"Issue {n}", body, author, T, state=state)
put(20, "Text.\n" + marker(2, 4, PLAN_ID, h))
put(21, "Text.\n" + marker(2, 4, PLAN_ID, h), author="stranger")
put(22, "No marker here.\nPart of #10")
put(23, "Two.\n" + marker(2, 4, PLAN_ID, h) + "\n" + marker(3, 4, PLAN_ID, h))
put(24, "Six.\n" + marker(6, 6, PLAN_ID, h))
put(25, "k > N.\n" + marker(5, 4, PLAN_ID, h))
put(26, "N = 2.\n" + marker(1, 2, PLAN_ID, h))
put(27, "Short hash.\n" + marker(2, 4, PLAN_ID, h[:63]))
put(28, "Closed.\n" + marker(4, 4, PLAN_ID, h), state="closed")
put(29, "Text.\n" + marker(1, 3, PLAN_ID, h), author="yoan")
put(30, "Uppercase hash.\n" + marker(2, 4, PLAN_ID, h.upper()))
put(31, "Leading zero.\n" + marker(2, 4, PLAN_ID, h).replace("parent=10", "parent=010"))
put(32, "Text.\n" + marker(2, 4, PLAN_ID, h), author="reporter")
PY
SP_P_PART="$(sp_pred <<'PY'
assert rc == 0, (rc, out, err)
assert out == ARGS[0].replace("_", " ") + "\n", (out, ARGS[0])
no_write()
PY
)"
for sp_pp in "20|part_of_#10_piece_2_of_4|a trusted body with one marker" "21|none|a body by an untrusted author (a stranger) holding the marker" \
             "32|none|a body by a CONTRIBUTOR / Reporter holding the marker" "22|none|a body without marker (a hand-written 'Part of #10')" \
             "23|none|two marker lines" "24|none|piece=6 of=6" "25|none|piece 5 of 4 (k > N)" "26|none|of=2" \
             "27|none|a 63-digit hash" "30|none|an uppercase hash" "31|none|parent=010" \
             "28|part_of_#10_piece_4_of_4|a closed issue, trusted, one marker" "29|part_of_#10_piece_1_of_3|a body by the owner, piece 1 of 3"; do
  IFS='|' read -r sp_n sp_w sp_l <<< "$sp_pp"
  sp_both_args "#67 AC18 — issue-part -R o/r $sp_n, $sp_l: prints '${sp_w//_/ }', exit 0, only reads" \
    "c18_$sp_n" parts "$SP_P_PART" "'$sp_w'" -- issue-part -R o/r "$sp_n"
done
sp_both "#67 AC18 — issue-part on an issue that does not exist: exit 1, nothing on stdout (as issue-deps)" c18_404 parts issue-part -R o/r 77 <<'PY'
assert rc == 1 and out == "", (rc, out, err)
no_write()
PY
sp_u=0
for sp_args in "issue-part -R o/r" "issue-part -R o/r abc" "issue-part -R o/r 20 21" "issue-part 20"; do
  sp_u=$((sp_u + 1)); read -r -a sp_a <<< "$sp_args"
  sp_both "#67 AC18 — usage error '$sp_args': exit 2, nothing on stdout, no call" "c18u$sp_u" parts "${sp_a[@]}" <<'PY'
usage()
PY
done
sp_run c18cfg none parts issue-part -R o/r 20
check "#67 AC18 — no forge.json: issue-part exits 3, no call" \
  "sp_ev c18cfg.none '$(sp_pred <<'PY'
assert rc == 3 and out == "", (rc, out, err)
no_call()
PY
)'"

# =============================================================================================
# AC29: the gatekeeper's refusal escalation, and issue-split again on the same pin
# =============================================================================================
sp_state c29 <<'PY'
h = sha(plan4()); nums = {1: 13, 2: 14}
refusal = ("### 🛡️ Needs a human\n**Rule:** none: split refused  ·  **Question:** the forge helper did not split #10 "
           "(forge: issue-split: a forge call failed): run it again on the same approved plan?\n"
           "<!-- factory:next=factory:split -->\n" + pin_line(PLAN_ID, h) + "\n")
S["comments"].append(comment(1004, PARENT, ME, refusal, "2026-12-01T11:30:00Z"))
S["issues"]["13"] = issue(title_of(plan4(), 1), body_of(plan4(), 1, nums, "github"), ME, "2026-12-01T11:10:00Z")
S["issues"]["14"] = issue(title_of(plan4(), 2), body_of(plan4(), 2, nums, "github"), ME, "2026-12-01T11:11:00Z")
PY
sp_both "#67 AC29 — Go on 'split refused' (the plan, its pinned escalation, a refusal repeating the pin, 1 and 2 created unlabelled): issue-split exits 0, existing for 1-2, created for 3-4, hands over 1 to 4" \
  c29 c29 issue-split -R o/r 10 <<'PY'
assert rc == 0, (rc, out, err)
assert out == "#13 1/4 existing\n#14 2/4 existing\n#15 3/4 created\n#16 4/4 created\n", out
assert created == [15, 16], created
assert [c["issue"] for c in kinds("label")] == [13, 14, 15, 16], kinds("label")
assert len(kinds("comment")) == 1
PY
sp_state c29edit <<'PY'
h = sha(plan4()); nums = {1: 13, 2: 14}
refusal = ("### 🛡️ Needs a human\n**Rule:** none: split refused\n<!-- factory:next=factory:split -->\n" + pin_line(PLAN_ID, h) + "\n")
S["comments"].append(comment(1004, PARENT, ME, refusal, "2026-12-01T11:30:00Z"))
S["issues"]["13"] = issue(title_of(plan4(), 1), body_of(plan4(), 1, nums, "github"), ME, "2026-12-01T11:10:00Z")
S["issues"]["14"] = issue(title_of(plan4(), 2), body_of(plan4(), 2, nums, "github"), ME, "2026-12-01T11:11:00Z")
p = plan4(); p["subtopics"][2]["criteria"].append("edited")
S["comments"][0]["body"] = plan_body(block_text(p)); S["comments"][0]["updated_at"] = "2026-12-01T11:20:00Z"
PY
sp_both "#67 AC29 — the same case with the plan edited after the question: exit 5, stderr first line exactly 'forge: issue-split: refused: plan changed since the question', no write call" \
  c29edit c29edit issue-split -R o/r 10 <<'PY'
refused("issue-split")
assert err1 == "forge: issue-split: refused: plan changed since the question", err1
PY
check "#67 AC29 — the gatekeeper SOUL holds 'none: split refused', 'run it again on the same approved plan?', the If human:go and If human:no-go texts and '<!-- factory:next=factory:split -->'" \
  "sp_t holds '$SP_GK' 'none: split refused' 'run it again on the same approved plan?' 'the forge helper runs again on the same pinned plan: it completes the sub-topics already created and creates none twice' 'the topic is closed as not planned, with every sub-topic already created' '<!-- factory:next=factory:split -->'"
check "#67 AC29 — the gatekeeper SOUL says the factory:split-plan line is copied byte for byte from the escalation the refused Go answered" \
  "sp_t para-plain '$SP_GK' 'factory:split-plan' 'byte for byte'"

# =============================================================================================
# AC16, AC19, AC21-AC28, AC30: instructions, policy, labels, docs
# =============================================================================================
SP_DEPRULE='No text you write on the forge (comments, issue bodies, PR bodies, discovery'"'"'s opportunity body included, at creation and at every `issue-body` edit) holds a line that, after up to 3 spaces and an optional `- ` or `* `, starts with `depends on` (case ignored): a bot never creates or launders a dependency. Untrusted text that holds such a line is quoted with `>` (the dependency reader ignores quotes) or reworded.'
check "#67 AC16 — the rule of COMMON.md 'No text you write on the forge ... starts with depends on' is unchanged in the rendered SOULs" \
  "sp_t holds '$SP_OUT/bots/dev/SOUL.md' \"\$SP_DEPRULE\" && sp_t holds '$SP_PO' \"\$SP_DEPRULE\""
# Known later differences: the cheaper-defaults change adds two paragraphs to COMMON.md
# ("Running the tests" and "The topic state"); with them taken out, the file is the frozen copy.
sp_common_67() {
  python3 - "$KIT/squad/bots/COMMON.md" "$KIT/tests/fixtures/67-common.before.md" <<'PY'
import sys
got, want = (open(p, encoding="utf-8").read() for p in sys.argv[1:3])
for head in ("**Running the tests**\n", "**The topic state: read it instead of the whole thread**\n"):
    i = got.index(head)
    j = got.index("\n\n", i) + 2
    got = got[:i] + got[j:]
assert got == want
PY
}
check "#67 AC16 — squad/bots/COMMON.md is byte-identical to its frozen copy (tests/fixtures/67-common.before.md): not changed by this spec" \
  "sp_common_67"
check "#67 AC16 — the po SOUL says the plan never holds a 'depends on' line nor a 'Part of' line (the helper writes them)" \
  "sp_t para-ci '$SP_PO' 'plan' 'depends on' 'part of' 'helper'"
check "#67 AC19 — the template's rendered policy.yaml: product-go-no-go keeps its when and why, followed by the comment of criterion 19" \
  "sp_t after-why '$TMP/out2/policy.yaml' \"\$SP_C19\""
check "#67 AC19 — the template's rendered policy.yaml has the same data as before (no skip_ or other key added; the rule keeps id, when, why)" \
  "sp_t same-policy '$TMP/out2/policy.yaml' '$KIT/tests/fixtures/45-github-render.template/policy.yaml'"
check "#67 AC19 — the gatekeeper SOUL says a sub-topic (issue-part prints a piece) goes through every spec, process, size and always rule (self-change, security, release) as any topic" \
  "sp_t para-plain '$SP_GK' 'issue-part' 'spec' 'process' 'size' 'always' 'self-change' 'security' 'release'"
check "#67 AC19 — the gatekeeper SOUL says a sub-topic written by hand, by discovery or by any bot is an ordinary topic (issue-part prints none) and gets its product Go" \
  "sp_t para-plain '$SP_GK' 'issue-part' 'none' 'by hand' 'discovery' 'product Go'"
check "#67 AC21 — squad/labels.yaml holds factory:split, 'Split into sub-topics; closed with its last piece's release'" \
  "sp_t label '$KIT/squad/labels.yaml' factory:split \"Split into sub-topics; closed with its last piece's release\""
check "#67 AC21 — the rendered labels.yaml holds factory:split with that description" \
  "sp_t label '$SP_OUT/labels.yaml' factory:split \"Split into sub-topics; closed with its last piece's release\""
check "#67 AC21 — no automation's precheck names factory:split (example and template)" \
  "sp_t no-precheck '$SP_OUT/automations.yaml' factory:split && sp_t no-precheck '$TMP/out2/automations.yaml' factory:split"
check "#67 AC22 — the po SOUL defines a merged piece as inactive when '$SP_INACTIVE'" "sp_t holds-plain '$SP_PO' '$SP_INACTIVE'"
check "#67 AC22 — the release SOUL defines inactive the same way" "sp_t holds-plain '$SP_RL' '$SP_INACTIVE'"
check "#67 AC22 — docs/bots/po.md defines inactive the same way" "sp_t holds-plain '$KIT/docs/bots/po.md' '$SP_INACTIVE'"
check "#67 AC22 — the helper copies 'inactive' as the piece's last acceptance criterion and 'activates' as the last piece's (main run bodies)" \
  "sp_ev2 split '$(sp_pred <<'PY'
for m, k in ((13, 1), (16, 4)):
    b = S1["issues"][str(m)]["body"].split("\n")
    crit = [l for l in b if l.startswith("- ")]
    want = "- Inactive: " + plan4()["subtopics"][0]["inactive"] if k == 1 else "- Activates: " + plan4()["subtopics"][3]["activates"]
    assert crit[-1] == want, (crit, want)
PY
)'"
check "#67 AC23 — the release SOUL runs '$SP_CMD issue-part -R $SP_REPO <t>' before computing the version" \
  "sp_t order '$SP_RL' '$SP_CMD issue-part -R $SP_REPO <t>' 'Compute the version'"
check "#67 AC23 — the release SOUL, piece k < N: '### 🚀 release — Merged, inactive', 'Piece <k> of <N> merged (#<t>), inactive.' on #<p>, prints 'part of #<p> piece <k> of <N>'" \
  "sp_t holds '$SP_RL' '### 🚀 release — Merged, inactive' 'Piece <k> of <N> merged (#<t>), inactive.' 'part of #<p> piece <k> of <N>'"
check "#67 AC23 — the release SOUL, k = N: 'Shipped in vX.Y.Z' on #<p>, close it, remove factory:split" \
  "sp_t para-plain '$SP_RL' '#<p>' 'Shipped in vX.Y.Z' 'factory:split'"
check "#67 AC23 — the release SOUL, piece k < N: no version, tag, Release, notes, CHANGELOG.md entry, deploy check or feedback-issue message" \
  "sp_t para-plain '$SP_RL' 'Merged, inactive' 'CHANGELOG.md'"
check "#67 AC24 — templates/.factory/policy.yaml holds the comment of criterion 19 right after the product-go-no-go why line, and parses" \
  "sp_t after-why '$KIT/templates/.factory/policy.yaml' \"\$SP_C19\""
check "#67 AC24 — examples/la-douloureuse/.factory/policy.yaml holds it right after the why line, and parses" \
  "sp_t after-why '$KIT/examples/la-douloureuse/.factory/policy.yaml' \"\$SP_C19\""
# The frozen copy was refreshed by a later change (this repo's policy on the template's new
# defaults: dev-attempts after 5, large-diff excluding the tests): #67 itself did not change it.
check "#67 AC24 — this repo's .factory/policy.yaml is not changed (byte-identical to tests/fixtures/67-factory-policy.before.yaml)" \
  "cmp -s '$KIT/.factory/policy.yaml' '$KIT/tests/fixtures/67-factory-policy.before.yaml'"
check "#67 AC24 — CHANGELOG.md's #67 entry says to copy the comment into .factory/policy.yaml" \
  "sp_t changelog '$KIT/CHANGELOG.md' '.factory/policy.yaml' 'copy'"
check "#67 AC25 — the gatekeeper SOUL, human:no-go on a piece: comments on the parent naming the dropped piece; for the last piece also closes the parent as not planned" \
  "sp_t input2-para '$SP_GK' 'issue-part' 'piece' 'parent' && sp_t input2-plain '$SP_GK' 'not-planned'"
check "#67 AC26 — docs/bots/po.md has a section 'Large topics' with the three signals and thresholds, the block's keys and the 3-5 rule" \
  "sp_t md-section '$KIT/docs/bots/po.md' 'Large topics' 'more than 5' '3 or more independent parts' '4 or more' version subtopics title problem criteria after inactive activates 're:\\b3 ?(to|-|–) ?5\\b'"
check "#67 AC26 — docs/bots/gatekeeper.md names issue-split and its refusals" \
  "grep -q 'issue-split' '$KIT/docs/bots/gatekeeper.md' && grep -qi 'refus' '$KIT/docs/bots/gatekeeper.md'"
check "#67 AC26 — docs/bots/release.md names inactive with criterion 22's meaning" \
  "sp_t holds-plain '$KIT/docs/bots/release.md' 'inactive' '$SP_INACTIVE'"
check "#67 AC26 — the forge.py docstring lists split-check, issue-split and issue-part with their arguments" \
  "sp_t docstring '$KIT/squad/forge.py' '^ +split-check +-R <repo> <parent> <comment-id>' '^ +issue-split +-R <repo> <parent>' '^ +issue-part +-R <repo> <n>'"
check "#67 AC26 — CHANGELOG.md: an entry links #67 and says it works the same on GitHub and GitLab" \
  "sp_t changelog '$KIT/CHANGELOG.md' 'issues/67' 'GitHub' 'GitLab'"
check "#67 AC28 — the po SOUL, one paragraph: 'none: split plan refused', 'should po try a new plan?', the If human:go and If human:no-go texts and '<!-- factory:next=factory:intake -->', and no factory:split-plan" \
  "sp_t para-without '$SP_PO' 'factory:split-plan' 'none: split plan refused' 'should po try a new plan?' 'po takes the topic back at intake and writes a new split plan, asked again with its own Go' 'the topic is closed as not planned' '<!-- factory:next=factory:intake -->'"
check "#67 AC28 — the gatekeeper SOUL runs issue-split only when the last escalation holds a factory:split-plan line" \
  "sp_t input2-para '$SP_GK' 'issue-split' 'factory:split-plan' 'last escalation'"
check "#67 AC30 — the gatekeeper SOUL, human:no-go for a topic issue-part prints none for: issue-list, keep bodies holding 'factory:part parent=<t> ', issue-part on each, comment 'Closed: #<t>, the topic this piece was split from, got a No-go.', close with --reason not-planned" \
  "sp_t input2 '$SP_GK' '$SP_CMD issue-list -R $SP_REPO' 'factory:part parent=<t> ' '$SP_CMD issue-part -R $SP_REPO <s>' 'part of #<t> piece' 'Closed: #<t>, the topic this piece was split from, got a No-go.' '$SP_CMD issue-close -R $SP_REPO <s> --reason not-planned'"

# =============================================================================================
# AC27: existing checks changed on purpose (the frozen renders)
# =============================================================================================
# The #38 and #54 fixtures (tests/fixtures/render.before-38.sha256, render.before-54/) and the
# #45 ones (45-github-render.{example,template}/labels.yaml and policy.yaml) are refreshed from
# the #67 render, and 67-soul-delta.{example,template}/ list the po, gatekeeper and release SOUL
# lines #67 adds and removes; the checks that read them are in tests/agent_per_role.sh,
# tests/owner_topic.sh and tests/gitlab_backend.sh. These checks say that the refresh was made
# from a render holding #67 (not from today's).
SP_FX54="$KIT/tests/fixtures/render.before-54"
check "#67 AC27 — render.before-54: bots/po, bots/gatekeeper and bots/release SOUL.md and labels.yaml are refreshed from the #67 render" \
  "grep -q 'factory-split' '$SP_FX54/bots/po/SOUL.md' && grep -q 'issue-split' '$SP_FX54/bots/gatekeeper/SOUL.md' && grep -q 'issue-part' '$SP_FX54/bots/release/SOUL.md' && grep -q 'factory:split' '$SP_FX54/labels.yaml'"
sp_r38() { # profile: the render of tests/agent_per_role.sh's ap_render, with no extra line
  local d="$SP/r/$1"; rm -rf "$d"; mkdir -p "$d/ld"
  case "$1" in template) cp -R "$KIT/templates/.factory" "$d/ld/" ;; *) cp -R "$KIT/examples/la-douloureuse/.factory" "$d/ld/" ;; esac
  # As ap_render does, the template without its roles block (see tests/agent_per_role.sh).
  [ "$1" = template ] && sed -i.bak '/^roles:/,/^paths:/{/^roles:/d;/^  /d;}' "$d/ld/.factory/project.yaml"
  [ "$1" = prefixed ] && printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"
  (cd "$d" && HOME="$d/home" python3 "$KIT/squad/render.py" --project ld --out squad \
      --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad) > /dev/null 2>&1
}
for sp_p in example template prefixed; do sp_r38 "$sp_p"; done
cat > "$SP/sum38.py" <<'PY'
import hashlib, os, sys
fx, root = sys.argv[1], sys.argv[2]
want = {}
for l in open(fx):
    h, p = l.split()
    want[p] = h
n = 0
for prof in ("example", "template", "prefixed"):
    pre = "ld-" if prof == "prefixed" else ""
    for bot in ("po", "gatekeeper", "release"):
        key = f"{prof}/bots/{pre}{bot}/SOUL.md"
        f = os.path.join(root, prof, "squad", "bots", pre + bot, "SOUL.md")
        assert key in want, key
        assert hashlib.sha256(open(f, "rb").read()).hexdigest() == want[key], key
        n += 1
    assert "factory-split" in open(os.path.join(root, prof, "squad", "bots", pre + "po", "SOUL.md"), encoding="utf-8").read()
assert n == 9
PY
check "#67 AC27 — render.before-38.sha256: the 9 lines of bots/po, bots/gatekeeper and bots/release (example, template, prefixed) are the #67 render's" \
  "python3 '$SP/sum38.py' '$KIT/tests/fixtures/render.before-38.sha256' '$SP/r'"
check "#67 AC27 — tests/owner_topic.sh and tests/agent_per_role.sh say, in a header comment, that #67 refreshed their fixtures" \
  "grep -q '^#.*#67' '$KIT/tests/owner_topic.sh' && grep -q '^#.*#67' '$KIT/tests/agent_per_role.sh'"
for sp_b in example template; do
  sp_r45="$SP/r/$sp_b/squad"
  check "#67 AC27 — 45-github-render.$sp_b: labels.yaml and policy.yaml are refreshed from the #67 render (byte for byte, with factory:split and the criterion 19 comment)" \
    "grep -q 'factory:split' '$KIT/tests/fixtures/45-github-render.$sp_b/labels.yaml' && grep -qF \"\$SP_C19\" '$KIT/tests/fixtures/45-github-render.$sp_b/policy.yaml' && cmp -s '$KIT/tests/fixtures/45-github-render.$sp_b/labels.yaml' '$sp_r45/labels.yaml' && cmp -s '$KIT/tests/fixtures/45-github-render.$sp_b/policy.yaml' '$sp_r45/policy.yaml'"
  for sp_bot in po gatekeeper release; do
    check "#67 AC27 — tests/fixtures/67-soul-delta.$sp_b/$sp_bot.added and $sp_bot.removed exist (one SOUL line per line; .added not empty)" \
      "[ -s '$KIT/tests/fixtures/67-soul-delta.$sp_b/$sp_bot.added' ] && [ -f '$KIT/tests/fixtures/67-soul-delta.$sp_b/$sp_bot.removed' ]"
  done
done
check "#67 AC27 — tests/gitlab_backend.sh's AC23 block names #67 in a header comment and allows split.py" \
  "grep -q '^#.*#67' '$KIT/tests/gitlab_backend.sh' && grep -q 'split.py' '$KIT/tests/gitlab_backend.sh'"
