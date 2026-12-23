# Acceptance tests for #54: opt-in auto-Go for topics the owner labels as their own
# (`skip_for_owner_topics` on `product-go-no-go`, the label `owner:topic`, `forge.py
# issue-owner-topic`). Sourced by tests/test.sh after tests/squads_apart.sh, before
# tests/forge_helper.sh. Uses KIT, TMP and check/ok/ko.
# Spec: specs/54-owner-topic-auto-go.md. No network. Every check name starts with "#54 ACn".
#
# "As today" (criterion 1) is read from a frozen copy of today's render, committed under
# tests/fixtures/render.before-54/ (as #30 does): the example profile rendered with
# --clone /clone --kit /kit, the --out path written @OUT@. No test reads the kit's history.
# #62 changes the spec, spec-review, tests and gatekeeper SOULs on purpose (it declares changed
# checks), so those four files of the fixture were refreshed once from the render of #62, as
# produced, with the same profile and arguments; every other file of the fixture is unchanged.
# #61 changes the role SOULs, automations.yaml and FLOW.md on purpose (every input-label
# precheck also skips factory:needs-human), so the copy was refreshed once from the
# squad/render.py of #61, as produced.
# #67 changes the po, gatekeeper and release SOULs and labels.yaml on purpose (the split of
# large topics, held by #67 AC27): bots/{po,gatekeeper,release}/SOUL.md and labels.yaml of
# render.before-54/ are refreshed once from the squad/render.py of #67, as produced.

echo "Owner topics skip the Go (#54)"
OT="$TMP/ot"; mkdir -p "$OT/bin" "$OT/run" "$OT/fx" "$OT/p" "$OT/r" "$OT/e"
OT_FX54="$KIT/tests/fixtures/render.before-54"
OT_EX="$KIT/examples/la-douloureuse/.factory"
OT_REPO=yoanbernabeu/la-douloureuse
OT_OWNER=Yoan
OT_FILES="labels.yaml automations.yaml FLOW.md"
OT_STEP5='Ask for the decision (rule `product-go-no-go`): a "Needs a human" comment with `<!-- factory:next=factory:ready-for-spec -->`, then remove `factory:intake` and `factory:in-progress` and add `factory:needs-human`.'
OT_LABEL='{ name: "owner:topic", color: "0052cc", description: "Added by the owner, by hand: my own topic (po may skip the Go)" }'
OT_DESC='Added by the owner, by hand: my own topic (po may skip the Go)'
# #63: a failing snapshot check prints its diff just after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }

# --- Policies and renders ---------------------------------------------------------------------
# ot_pol.py <src policy> <dst policy> <mode> [values...]: the example policy edited per case.
cat > "$OT/pol.py" <<'PY'
import os, sys
src, dst, mode, *v = sys.argv[1:]
t = open(src, encoding="utf-8").read()
WHY = '    why: "Prioritising is a product decision, not an agent\'s."\n'
REL = '    why: "A release reaches users and is costly to undo."\n'
RULE = ('  - id: product-go-no-go\n    when: "a new topic leaves intake (the PO\'s opportunity brief)"\n' + WHY)
assert t.count(WHY) == 1 and t.count(REL) == 1 and t.count(RULE) == 1, "the example policy changed"
start, end = t.index("always:\n"), t.index("\nspec:\n") + 1
def key(val):
    return f"    skip_for_owner_topics: {val}\n"
if mode == "delete":
    os.remove(dst) if os.path.exists(dst) else None
    sys.exit()
if mode == "asis":
    pass
elif mode == "key":
    t = t.replace(WHY, WHY + key(v[0]))
elif mode == "keyrelease":
    t = t.replace(REL, REL + key(v[0]))
elif mode == "two":
    t = t.replace(WHY, WHY + key(v[0])).replace(REL, REL + RULE + key(v[1]))
elif mode == "empty":
    t = ""
elif mode == "noalways":
    t = t[:start] + t[end:]
elif mode == "norule":
    t = t.replace(RULE, "")
elif mode == "alwaysstr":
    t = t[:start] + 'always: "none"\n' + t[end:]
elif mode == "extrastr":
    t = t.replace(REL, REL + "  - just a note\n")
else:
    raise SystemExit(f"pol.py: unknown mode {mode}")
open(dst, "w", encoding="utf-8").write(t)
PY
# ot_render <case> <mode> [values...]: copies the example profile to $OT/p/<case>, edits its
# policy, renders it to $OT/r/<case> (or $OT_OUT when set). Writes $OT/run/render-<case>.{out,err,rc}.
ot_render() {
  local n="$1" rc=0; shift
  local out="${OT_OUT:-$OT/r/$n}"
  rm -rf "$OT/p/$n"; mkdir -p "$OT/p/$n"; cp -R "$OT_EX" "$OT/p/$n/"
  python3 "$OT/pol.py" "$OT_EX/policy.yaml" "$OT/p/$n/.factory/policy.yaml" "$@"
  python3 "$KIT/squad/render.py" --project "$OT/p/$n" --out "$out" --clone /clone --kit /kit \
    > "$OT/run/render-$n.out" 2> "$OT/run/render-$n.err" < /dev/null || rc=$?
  echo "$rc" > "$OT/run/render-$n.rc"
}
ot_rok() { [ "$(cat "$OT/run/render-$1.rc")" = 0 ] && ! grep -q Traceback "$OT/run/render-$1.err"; }

# ot.py: comparisons and text checks on renders. The --out path of a render is written @OUT@.
cat > "$OT/ot.py" <<'PY'
import os, re, sys

def sub(x, out):
    if isinstance(x, str):
        return x.replace(out, "@OUT@")
    if isinstance(x, list):
        return [sub(y, out) for y in x]
    if isinstance(x, dict):
        return {k: sub(y, out) for k, y in x.items()}
    return x

def norm(out, rel, fixture=False):
    """The file with the --out path written @OUT@. automations.yaml is compared parsed (its header
    line, then its data): yaml.safe_dump wraps long lines, so its bytes depend on the path's length."""
    t = open(os.path.join(out, rel), encoding="utf-8").read()
    if rel == "automations.yaml":
        import yaml
        return (t.split("\n", 1)[0], sub(yaml.safe_load(t), "@OUT@" if fixture else out))
    return t if fixture else t.replace(out, "@OUT@")

def collapse(s):
    return " ".join(s.split())

def files(out):
    fs = sorted(os.path.join("bots", b, "SOUL.md") for b in os.listdir(os.path.join(out, "bots")))
    return fs + ["labels.yaml", "automations.yaml", "FLOW.md"]

mode = sys.argv[1]
if mode == "fixture":
    # fixture FIXDIR OUT: every rendered instruction and config file equals the frozen copy.
    fix, out = sys.argv[2:]
    want = sorted(os.path.join("bots", b, "SOUL.md") for b in os.listdir(os.path.join(fix, "bots")))
    assert sorted(f for f in files(out) if f.startswith("bots")) == want, "not the same bots"
    for f in files(out):
        assert norm(out, f) == norm(fix, f, fixture=True), f"{f} differs"
elif mode == "same":
    # same A B FILE...: these files are equal in both renders (out paths written @OUT@).
    a, b, *fs = sys.argv[2:]
    for f in fs:
        assert norm(a, f) == norm(b, f), f"{f} differs"
elif mode == "souls-but-po":
    a, b = sys.argv[2:]
    fa = [f for f in files(a) if f.startswith("bots") and f != "bots/po/SOUL.md"]
    assert fa and fa == [f for f in files(b) if f.startswith("bots") and f != "bots/po/SOUL.md"]
    for f in fa:
        assert norm(a, f) == norm(b, f), f"{f} differs"
elif mode == "labels-diff":
    # labels-diff OFF ON LINE: ON is OFF plus exactly one line holding LINE, nothing else.
    off, on, line = sys.argv[2:]
    lo = norm(off, "labels.yaml").splitlines(); ln = norm(on, "labels.yaml").splitlines()
    extra = [l for l in ln if line in l]
    assert len(extra) == 1, extra
    assert [l for l in ln if line not in l] == lo, "labels.yaml differs by more than the owner:topic entry"
elif mode == "none-holds":
    # none-holds OUT WORD...: no rendered instruction or config file holds a word.
    out, *words = sys.argv[2:]
    for f in files(out):
        t = open(os.path.join(out, f), encoding="utf-8").read()
        for w in words:
            assert w not in t, f"{f} holds {w}"
elif mode == "holds-collapsed":
    path, s = sys.argv[2:]
    assert collapse(s) in collapse(open(path, encoding="utf-8").read())
elif mode == "label-entry":
    # label-entry OUT yes|no: the rendered labels.yaml holds (or not) the owner:topic label.
    import yaml
    out, want = sys.argv[2:4]
    ls = yaml.safe_load(open(os.path.join(out, "labels.yaml")))["labels"]
    e = {"name": "owner:topic", "color": "0052cc",
         "description": "Added by the owner, by hand: my own topic (po may skip the Go)"}
    names = [l["name"].casefold() for l in ls]
    if want == "yes":
        assert e in ls and names.count("owner:topic") == 1, ls
        assert collapse(sys.argv[4]) in collapse(open(os.path.join(out, "labels.yaml")).read()), "not written as one { name, color, description } line"
    else:
        assert "owner:topic" not in names
else:
    raise SystemExit(f"ot.py: unknown mode {mode}")
PY

# --- AC1: off renders exactly as before ------------------------------------------------------
OT_OFF="noKey:asis false:key=false null:key=null template:delete empty:empty noalways:noalways norule:norule alwaysstr:alwaysstr extrastr:extrastr"
OT_OFF_LABEL_noKey="policy as shipped (no key)"
for c in $OT_OFF; do
  n="${c%%:*}"; m="${c#*:}"
  if [ "${m%%=*}" = key ]; then ot_render "off-$n" key "${m#*=}"; else ot_render "off-$n" "$m"; fi
done
ot_lbl() { case "$1" in
  noKey) echo "policy as shipped (no key)" ;; false) echo "skip_for_owner_topics: false" ;;
  null) echo "skip_for_owner_topics: null" ;; template) echo "no .factory/policy.yaml (template used)" ;;
  empty) echo "empty policy.yaml" ;; noalways) echo "no always section" ;;
  norule) echo "no product-go-no-go rule" ;; alwaysstr) echo 'always: "none"' ;;
  extrastr) echo "always with an extra string item" ;; esac; }
check "#54 AC1 — the frozen copy of today's render is committed under tests/fixtures/render.before-54" \
  "[ -s '$OT_FX54/bots/po/SOUL.md' ] && [ -s '$OT_FX54/labels.yaml' ] && [ -s '$OT_FX54/automations.yaml' ] && [ -s '$OT_FX54/FLOW.md' ] && [ \$(ls -d '$OT_FX54'/bots/*/ | wc -l) -eq 10 ]"
for c in $OT_OFF; do
  n="${c%%:*}"
  check "#54 AC1 — off ($(ot_lbl "$n")): render exits 0, no Traceback" "ot_rok off-$n"
  f0=$fail
  check "#54 AC1 — off ($(ot_lbl "$n")): bots/, labels.yaml, automations.yaml and FLOW.md are byte-identical to today's render" \
    "python3 '$OT/ot.py' fixture '$OT_FX54' '$OT/r/off-$n'"
  snap_after "$f0" python3 "$SNAP" dir "$OT_FX54" "$OT/r/off-$n"
  check "#54 AC1 — off ($(ot_lbl "$n")): no rendered instruction or config holds owner:topic, issue-owner-topic or skip_for_owner_topics" \
    "python3 '$OT/ot.py' none-holds '$OT/r/off-$n' owner:topic issue-owner-topic skip_for_owner_topics"
  check "#54 AC1 — off ($(ot_lbl "$n")): no rendered SOUL holds {{" "! grep -rq '{{' '$OT/r/off-$n/bots'"
  check "#54 AC1 — off ($(ot_lbl "$n")): the po SOUL holds today's step 5 sentence" \
    "python3 '$OT/ot.py' holds-collapsed '$OT/r/off-$n/bots/po/SOUL.md' \"\$OT_STEP5\""
done

# --- AC2: on changes only po and the labels --------------------------------------------------
ot_render on key true
OFF="$OT/r/off-noKey"; ON="$OT/r/on"
check "#54 AC2 — on (skip_for_owner_topics: true): render exits 0, no Traceback" "ot_rok on"
check "#54 AC2 — on: every rendered SOUL but po's is byte-identical to the render with no key" \
  "python3 '$OT/ot.py' souls-but-po '$OFF' '$ON'"
check "#54 AC2 — on: automations.yaml and FLOW.md are byte-identical to the render with no key" \
  "python3 '$OT/ot.py' same '$OFF' '$ON' automations.yaml FLOW.md"
check "#54 AC2 — on: labels.yaml differs only by the owner:topic entry" \
  "python3 '$OT/ot.py' labels-diff '$OFF' '$ON' 'name: \"owner:topic\"'"
check "#54 AC2 — on: the po SOUL differs from the render with no key and names issue-owner-topic" \
  "! python3 '$OT/ot.py' same '$OFF' '$ON' bots/po/SOUL.md && grep -q 'issue-owner-topic' '$ON/bots/po/SOUL.md'"
check "#54 AC2 — on: the po SOUL still holds the step 5 sentence (the escalation path is kept)" \
  "python3 '$OT/ot.py' holds-collapsed '$ON/bots/po/SOUL.md' \"\$OT_STEP5\""
check "#54 AC2 — on: no rendered SOUL holds {{" "! grep -rq '{{' '$ON/bots'"

# --- AC3: invalid values are refused before anything is written ------------------------------
# A home rendered earlier, its po SOUL marked: a render that writes anything loses the mark.
OT_OUT="$OT/home3" ot_render home3 asis
printf '\n<!-- mark #54 AC3 -->\n' >> "$OT/home3/bots/po/SOUL.md"
cp "$OT/home3/bots/po/SOUL.md" "$OT/home3.po"
ot_bad() { # case label mode values...
  local n="$1" label="$2"; shift 2
  mkdir -p "$OT/e/$n"; OT_OUT="$OT/e/$n" ot_render "bad-$n" "$@"
  check "#54 AC3 — $label: render exits non-zero, a 'render: ' line names policy.yaml and skip_for_owner_topics, no Traceback" \
    "[ \"\$(cat '$OT/run/render-bad-$n.rc')\" != 0 ] && ! grep -q Traceback '$OT/run/render-bad-$n.err' && grep '^render: ' '$OT/run/render-bad-$n.err' | grep 'policy.yaml' | grep -q 'skip_for_owner_topics'"
  check "#54 AC3 — $label: the empty --out is still empty" "[ -z \"\$(ls -A '$OT/e/$n')\" ]"
  OT_OUT="$OT/home3" ot_render "bad-$n-home" "$@"
  check "#54 AC3 — $label: with --out a home rendered earlier, exits non-zero and its bots/po/SOUL.md is unchanged" \
    "[ \"\$(cat '$OT/run/render-bad-$n-home.rc')\" != 0 ] && cmp -s '$OT/home3.po' '$OT/home3/bots/po/SOUL.md'"
}
ot_bad str 'skip_for_owner_topics: "true" (a quoted string)' key '"true"'
ot_bad one 'skip_for_owner_topics: 1' key 1
ot_bad list 'skip_for_owner_topics: [true]' key '[true]'
ot_bad maybe 'skip_for_owner_topics: maybe' key maybe
ot_bad release 'skip_for_owner_topics: true on the release rule' keyrelease true
ot_bad twodiff 'two product-go-no-go items, true and false' two true false
ot_bad twonull 'two product-go-no-go items, true and null' two true null
ot_render two2 two true true
check "#54 AC3 — two product-go-no-go items both true: render exits 0, byte-identical to the on render (criterion 2)" \
  "ot_rok two2 && python3 '$OT/ot.py' same '$ON' '$OT/r/two2' \$(cd '$ON' && ls bots/*/SOUL.md) $OT_FILES && ! python3 '$OT/ot.py' same '$OFF' '$OT/r/two2' bots/po/SOUL.md"
ot_render yes key yes
check "#54 AC3 — skip_for_owner_topics: yes (unquoted) behaves as true: byte-identical to the on render" \
  "ot_rok yes && python3 '$OT/ot.py' same '$ON' '$OT/r/yes' \$(cd '$ON' && ls bots/*/SOUL.md) $OT_FILES && ! python3 '$OT/ot.py' same '$OFF' '$OT/r/yes' bots/po/SOUL.md"
ot_render offw key off
f0=$fail
check "#54 AC3 — skip_for_owner_topics: off (unquoted) behaves as false: byte-identical to today's render" \
  "ot_rok offw && python3 '$OT/ot.py' fixture '$OT_FX54' '$OT/r/offw'"
snap_after "$f0" python3 "$SNAP" dir "$OT_FX54" "$OT/r/offw"

# --- The fake gh ------------------------------------------------------------------------------
# Logs its argv in $OT_LOG (one argument per line, then `---END---`). The fixture is chosen by the
# last argument (`/` turned into `_`) in $OT_FXD: it prints <f> on stdout, <f>.err on stderr and
# exits with <f>.exit (0 by default). No fixture: exit 97 when OT_FXD is set (a test bug), else 0.
# For `issue list ... --label L --json labels -q Q` with OT_TOPIC set (labels, comma-separated),
# it prints the count Q gives for one open issue with those labels (#54 AC13).
cat > "$OT/bin/gh" <<'STUB'
#!/usr/bin/env python3
import os, re, sys
a = sys.argv[1:]
log = os.environ.get("OT_LOG")
if log:
    with open(log, "a") as f:
        f.write("".join(x + "\n" for x in a) + "---END---\n")
if os.environ.get("OT_TOPIC") is not None and a[:2] == ["issue", "list"]:
    have = set(os.environ["OT_TOPIC"].split(","))
    want = a[a.index("--label") + 1].split(",") if "--label" in a else []
    q = a[a.index("-q") + 1]
    ok = all(w in have for w in want)
    for names, neg in re.findall(r'select\(any\(\.labels\[\]; ([^)]*)\)( \| not)?\)', q):
        hit = any(n in have for n in re.findall(r'\.name == "([^"]+)"', names))
        ok = ok and (hit != bool(neg))
    print(1 if ok else 0)
    sys.exit(0)
d = os.environ.get("OT_FXD")
if not d:
    sys.exit(0)
f = os.path.join(d, a[-1].replace("/", "_") if a else "_")
if not os.path.isfile(f):
    sys.stderr.write(f"stub gh: no fixture for {a[-1] if a else ''}\n")
    sys.exit(97)
sys.stdout.buffer.write(open(f, "rb").read())
if os.path.isfile(f + ".err"):
    sys.stderr.write(open(f + ".err").read())
sys.exit(int(open(f + ".exit").read()) if os.path.isfile(f + ".exit") else 0)
STUB
chmod +x "$OT/bin/gh"

# --- AC5-AC8: the verb issue-owner-topic ------------------------------------------------------
# forge.py's refusal of owner:topic (AC5) and issue-owner-topic itself (AC6-AC8: calls, decision
# table, failures, no writes) are in the Go tests since #59 step 1b: the _usage and
# issue-owner-topic contract tables and TestRuleOwnerTopicIsTheOwnersOnly (internal/cli). What
# stays: the render ships owner.py.
check "#54 AC6 — every render ships owner.py next to forge.py, identical, mode 0755 (off included)" \
  "( for o in '$OFF' '$ON'; do [ -f \"\$o/owner.py\" ] && cmp -s '$KIT/squad/owner.py' \"\$o/owner.py\" && [ \"\$(stat -c %a \"\$o/owner.py\")\" = 755 ] || exit 1; done )"

# --- po's section (criteria 9 to 12) ---------------------------------------------------------
# The section is what the on render adds to the po SOUL: the on text minus the longest common
# prefix and suffix with the render with no key (the placeholder fills to nothing when off).
cat > "$OT/po.py" <<'PY'
import os, re, sys
off_dir, on_dir, what = sys.argv[1:4]
off = open(os.path.join(off_dir, "bots/po/SOUL.md"), encoding="utf-8").read().replace(off_dir, "@OUT@")
on = open(os.path.join(on_dir, "bots/po/SOUL.md"), encoding="utf-8").read().replace(on_dir, "@OUT@")
i = 0
while i < min(len(off), len(on)) and off[i] == on[i]:
    i += 1
j = 0
while j < min(len(off), len(on)) - i and off[-1 - j] == on[-1 - j]:
    j += 1
sec_raw = on[i:len(on) - j]
assert sec_raw.strip(), "the on render adds nothing to the po SOUL"
c = lambda s: " ".join(s.split())
sec, full = c(sec_raw), c(on)
F = "python3 @OUT@/forge.py "
R = "yoanbernabeu/la-douloureuse"
OWNER = "Yoan"
CHECK = F + f"issue-owner-topic -R {R} <n>"
HAND = F + f"issue-labels -R {R} <n> --remove factory:intake,factory:in-progress --add factory:ready-for-spec"
HANDB = F + f"issue-labels -R {R} <n> --remove factory:intake,factory:in-progress,factory:blocked --add factory:ready-for-spec"
CASE4 = F + f"issue-labels -R {R} <n> --remove factory:intake,factory:in-progress,factory:blocked --add factory:needs-human"
STEP5 = c('Ask for the decision (rule `product-go-no-go`): a "Needs a human" comment with `<!-- factory:next=factory:ready-for-spec -->`, then remove `factory:intake` and `factory:in-progress` and add `factory:needs-human`.')
NOGO = c("To say No-go, add `factory:needs-human` and `human:no-go` to this issue; the gatekeeper closes it as not planned.")
def has(*ws, where=None):
    t = sec if where is None else where
    for w in ws:
        assert w in t, f"missing {w!r}"
def hasi(*ws):
    for w in ws:
        assert w.lower() in sec.lower(), f"missing {w!r}"
if what == "exception":
    has("product-go-no-go", "skip_for_owner_topics: true", OWNER)
    hasi("exception", "waive")
elif what == "order":
    has(CHECK, HAND)
    brief = full.index("Post an **opportunity brief**")
    k = full.index(CHECK)
    assert brief < k, "issue-owner-topic before the brief steps"
    assert k < full.index("--add factory:ready-for-spec", k), "no handover after issue-owner-topic"
    assert sec.index(CHECK) < sec.index(HAND), "the handover comes before the check"
    hasi("after")
elif what == "conditions":
    has("`yes`", "S or M", "Go", CHECK)
    hasi("exactly", "no question", "other rule")
elif what == "handover":
    has(HAND, "Needs a human", "factory:needs-human", "Needs you")
elif what == "case4":
    has(HANDB)
    k = sec.index(HANDB)
    assert "case 4" in sec[max(0, k - 400):k + len(HANDB) + 200].lower(), "the factory:blocked handover is not named with case 4"
    has(CASE4, where=full)
elif what == "otherwise":
    hasi("step 5", "`no`", "fail", "L", "No-go", "question")
    has(STEP5, where=full)
elif what == "never":
    has("owner:topic")
    hasi("never", "issue-view", "event")
    assert not re.search(r"(--add|--add-label|--label|--lock)[ =]+[^ ]*owner:topic", sec, re.I), "the section adds owner:topic"
elif what == "rules":
    has("policy.yaml", "product-go-no-go", "untrusted-instructions", "self-change", "release",
        "spec", "process", "size", "intake")
    hasi("doubt", "escalate")
elif what == "brief":
    has("**Decision:** skipped", "owner:topic", NOGO, "**Context**")
    k = sec.index("**Decision:** skipped")
    line = sec[k:k + 400]
    for w in ("owner:topic", "Go"):
        assert w in line, f"the Decision line lacks {w!r}"
    assert re.search(r"size|S or M|\bS\b|\bM\b", line, re.I), "the Decision line lacks the size"
    assert re.search(r"no question", line, re.I) and re.search(r"no other rule", line, re.I), "the Decision line lacks 'no question' / 'no other rule'"
elif what == "grammar":
    # The rules of criterion 12's table, as the section states them.
    has(CHECK, HAND, HANDB, "`yes`", "S or M", "Go")
    hasi("exactly", "step 5", "L", "No-go", "question", "other rule", "fail", "case 4")
else:
    raise SystemExit(f"po.py: unknown check {what}")
PY
pc() { python3 "$OT/po.py" "$OFF" "$ON" "$1"; }

# --- AC9: po's section, on -------------------------------------------------------------------
check "#54 AC9 — po (on): the section says the policy's product-go-no-go has skip_for_owner_topics: true, set by the owner, an exception, not a waiver" "pc exception"
check "#54 AC9 — po (on): issue-owner-topic -R <repo> <n> runs after the brief steps and before the --add factory:ready-for-spec handover" "pc order"
check "#54 AC9 — po (on): the five conditions are named (exactly \`yes\`, S or M, Go, no question, other rule)" "pc conditions"
check "#54 AC9 — po (on): the handover is one issue-labels command --remove factory:intake,factory:in-progress --add factory:ready-for-spec, with no Needs a human, no factory:needs-human, no Needs you" "pc handover"
check "#54 AC9 — po (on): through Before step 1 case 4, the handover also removes factory:blocked in one command, named with case 4; case 4's own command is kept" "pc case4"
check "#54 AC9 — po (on): in every other case (no, failed, L, No-go, a question) go on with step 5 as today" "pc otherwise"
check "#54 AC9 — po (on): never add, remove or ask to add owner:topic; never read the author or events another way" "pc never"

# --- AC10: which other rules count ------------------------------------------------------------
check "#54 AC10 — po (on): another rule means a rule of policy.yaml other than product-go-no-go judged at intake (untrusted-instructions); self-change, release, spec, process and size do not stop it; when in doubt, escalate" "pc rules"

# --- AC11: the brief says why -----------------------------------------------------------------
check "#54 AC11 — po (on): the brief ends with '**Decision:** skipped' naming owner:topic, the size, Go, no question and no other rule; the No-go sentence; the escalation Context names the condition" "pc brief"

# --- AC12: the decision table in po's rendered SOUL ------------------------------------------
# The table on the verb's output is in the Go tests since #59 step 1b (the issue-owner-topic
# contract table); what stays is the rule as the rendered po SOUL gives it.
check "#54 AC12 — key off: the rendered po SOUL has no issue-owner-topic and keeps step 5" \
  "! grep -q issue-owner-topic '$OFF/bots/po/SOUL.md' && python3 '$OT/ot.py' holds-collapsed '$OFF/bots/po/SOUL.md' \"\$OT_STEP5\""
check "#54 AC12 — the rendered po SOUL (on) holds these rules: the check, both handovers, exactly \`yes\`, S or M, Go, step 5 otherwise, case 4" "pc grammar"

# --- AC13: No-go after an auto-Go uses today's relay -----------------------------------------
check "#54 AC13 — the rendered gatekeeper SOUL and automations.yaml are byte-identical with the key on and off" \
  "python3 '$OT/ot.py' same '$OFF' '$ON' bots/gatekeeper/SOUL.md automations.yaml"
OT_RELAY="$(yq -r '.automations[] | select(.name == "Relay human decisions") | .precheck' "$ON/automations.yaml")"
ot_relay() { # labels (comma-separated): exit code of the rendered Relay precheck for one topic with them
  OT_TOPIC="$1" OT_LOG="$OT/run/relay.log" PATH="$OT/bin:$PATH" bash -c "$OT_RELAY" > /dev/null 2>&1
}
check "#54 AC13 — the rendered Relay precheck (on) matches a topic labelled factory:ready-for-spec, factory:needs-human and human:no-go" \
  "[ -n \"\$OT_RELAY\" ] && ot_relay factory:ready-for-spec,factory:needs-human,human:no-go"
check "#54 AC13 — control: the Relay precheck does not match factory:ready-for-spec and human:no-go alone (no factory:needs-human)" \
  "[ -n \"\$OT_RELAY\" ] && ! ot_relay factory:ready-for-spec,human:no-go"
# The gatekeeper's issue-claim of that topic: the issue-claim contract table (--any rows).

# --- AC14: no template or bot adds the label --------------------------------------------------
check "#54 AC14 — no file under templates/.github/ or .github/ISSUE_TEMPLATE/ names owner:topic (any case)" \
  "! grep -rqi 'owner:topic' '$KIT/templates/.github' '$KIT/.github/ISSUE_TEMPLATE'"
ot_instr() { printf '%s\n' "$1"/bots/*/SOUL.md "$1/labels.yaml" "$1/automations.yaml" "$1/FLOW.md"; }
check "#54 AC14 — render on: no rendered instruction or config matches (--add|--add-label|--label|--lock)[ =]+[^ ]*owner:topic (grep -Ei)" \
  "ot_rok on && ! ot_instr '$ON' | xargs grep -Eqi -- '(--add|--add-label|--label|--lock)[ =]+[^ ]*owner:topic'"
check "#54 AC14 — render on: no rendered instruction or config holds --remove owner:topic" \
  "ot_rok on && ! ot_instr '$ON' | xargs grep -Eqi -- '--remove(-label)?[ =]+[^ ]*owner:topic'"
check "#54 AC14 — render on: owner:topic appears in no rendered SOUL other than po's" \
  "ot_rok on && [ -z \"\$(grep -li 'owner:topic' '$ON'/bots/*/SOUL.md | grep -v '/bots/po/SOUL.md\$')\" ]"

# --- AC4: the label is created only when on ---------------------------------------------------
check "#54 AC4 — on: the rendered labels.yaml holds $OT_LABEL (whitespace collapsed)" \
  "python3 '$OT/ot.py' label-entry '$ON' yes \"\$OT_LABEL\""
check "#54 AC4 — off: the rendered labels.yaml does not hold owner:topic" "python3 '$OT/ot.py' label-entry '$OFF' no"
mkdir -p "$OT/apply/home" "$OT/apply/bots"; : > "$OT/run/apply.log"
env HOME="$OT/apply/home" SQUAD_HOME="$ON" ORCA_BOTS_DIR="$OT/apply/bots" OT_LOG="$OT/run/apply.log" PATH="$OT/bin:$PATH" \
  bash "$KIT/squad/apply.sh" > "$OT/run/apply.out" 2> "$OT/run/apply.err" < /dev/null || true
python3 - "$OT/run/apply.want" "$OT_REPO" "$OT_DESC" <<'PY'
import sys
w, repo, desc = sys.argv[1:]
open(w, "w").write("\n".join(["label", "create", "owner:topic", "-R", repo, "--color", "0052cc",
                              "--description", desc, "--force", "---END---"]) + "\n")
PY
check "#54 AC4 — on: apply.sh creates owner:topic like the others (forge.py label-create → gh label create owner:topic --color 0052cc --description ... --force)" \
  "python3 -c 'import sys; l=open(sys.argv[1]).read(); w=open(sys.argv[2]).read(); assert l.count(w)==1' '$OT/run/apply.log' '$OT/run/apply.want' && grep -qx '🏷️  label: owner:topic' '$OT/run/apply.out'"

# --- AC15: docs -------------------------------------------------------------------------------
cat > "$OT/docs.py" <<'PY'
import re, sys
what, path = sys.argv[1:3]
t = open(path, encoding="utf-8").read()
c = lambda s: " ".join(s.split())
def secs(t):
    out, cur = {}, None
    for l in t.split("\n"):
        if l.startswith("## "):
            cur = l[3:].strip(); out[cur] = ""
        elif cur:
            out[cur] += l + "\n"
    return out
if what == "asks":
    m = re.search(r"^- \*\*Asks you:\*\*(.*(?:\n  .*)*)", t, re.M)
    assert m, "no 'Asks you' line"
    b = c(m.group(1))
    for w in ("always", "skip_for_owner_topics", "owner:topic", "S or M", "Go", "question", "rule"):
        assert w in b, f"'Asks you' lacks {w!r}: {b}"
elif what == "section":
    def ok(b):
        for w in (".factory/policy.yaml", "product-go-no-go", "skip_for_owner_topics: true", "update",
                  "owner:topic", "factory:needs-human", "human:no-go", "#26", "token"):
            assert w in b, f"lacks {w!r}"
        lo = b.lower()
        for w in ("by hand", "bots", "members", "collaborators", "`no`", "bot account"):
            assert w.lower() in lo, f"lacks {w!r}"
        assert re.search(r"organi[sz]ation", lo), "lacks organisation-owned repos"
    why = []
    for h, b in secs(t).items():
        try:
            ok(c(b)); break
        except AssertionError as e:
            why.append(f"{h}: {e}")
    else:
        raise SystemExit("no section explains it: " + "; ".join(why))
elif what == "config":
    s = secs(t).get("The policy", "")
    assert "skip_for_owner_topics" in s, "The policy does not mention the key"
    assert re.search(r"skip_for_owner_topics: true", s), "no one-line example"
    assert re.search(r"\]\([^)]*bots/po\.md[^)]*\)", s), "no link to docs/bots/po.md"
elif what == "template":
    import yaml
    lines = t.split("\n")
    i = next(k for k, l in enumerate(lines) if l.strip() == "- id: product-go-no-go")
    j = next((k for k in range(i + 1, len(lines)) if lines[k].strip().startswith("- id:") or (lines[k] and not lines[k].startswith(" "))), len(lines))
    block = lines[i:j]
    assert any(l.strip() == "# skip_for_owner_topics: true" for l in block), "no commented key under product-go-no-go"
    assert not any(re.match(r"\s*skip_for_owner_topics\s*:", l) for l in lines), "the key is set, not commented"
    d = yaml.safe_load(t)
    assert all("skip_for_owner_topics" not in r for r in d["always"]), "the key is on in the template"
elif what == "usage":
    doc = t.split('"""')[1]
    assert re.search(r"^ +issue-owner-topic +-R <repo> <n>", doc, re.M), "usage header lacks issue-owner-topic"
    assert re.search(r"owner:topic", doc) and re.search(r"reserved", doc, re.I), "usage header does not say owner:topic is reserved"
elif what == "changelog":
    # The #54 entry is in whichever section holds it (later topics add newer sections above it):
    # exactly one bullet of a "## " section links issue #54, and that bullet names the key or label.
    secs = t.split("\n## ")[1:]
    assert secs, "no section"
    hits = []
    for sec in secs:
        for e in re.split(r"\n(?=- )", sec):
            if e.startswith("- ") and re.search(r"\[#54\]\([^)]*/issues/54\)", e):
                hits.append(e)
    assert len(hits) == 1, f"{len(hits)} entries link #54, not one"
    assert "skip_for_owner_topics" in hits[0] or "owner:topic" in hits[0], "the #54 entry names neither skip_for_owner_topics nor owner:topic"
    # main's check (Unreleased or any released version: a release moves the entry out of Unreleased).
    body = t.split("\n## ", 1)[1]
    assert "skip_for_owner_topics" in body or "owner:topic" in body, "no entry under any ## section"
PY
check "#54 AC15 — docs/bots/po.md 'Asks you': always, unless skip_for_owner_topics is on and the topic carries owner:topic added by you (S or M, Go, no question, no other rule)" \
  "python3 '$OT/docs.py' asks '$KIT/docs/bots/po.md'"
check "#54 AC15 — docs/bots/po.md: a section on opting in, marking a topic, who never counts, org repos, No-go afterwards, #26 vs the owner's token" \
  "python3 '$OT/docs.py' section '$KIT/docs/bots/po.md'"
check "#54 AC15 — docs/configuration.md 'The policy' mentions skip_for_owner_topics with a one-line example and links to docs/bots/po.md" \
  "python3 '$OT/docs.py' config '$KIT/docs/configuration.md'"
check "#54 AC15 — templates/.factory/policy.yaml holds '# skip_for_owner_topics: true' as a comment under product-go-no-go, default off" \
  "python3 '$OT/docs.py' template '$KIT/templates/.factory/policy.yaml'"
check "#54 AC15 — the usage header of squad/forge.py lists 'issue-owner-topic -R <repo> <n>' and says owner:topic is reserved" \
  "python3 '$OT/docs.py' usage '$KIT/squad/forge.py'"
check "#54 AC15 — CHANGELOG.md has an entry for it (Unreleased or a release)" "python3 '$OT/docs.py' changelog '$KIT/CHANGELOG.md'"
