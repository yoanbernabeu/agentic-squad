# Acceptance tests for #36: topics that wait for other topics (`Depends on #n`, factory:blocked).
# Sourced by tests/test.sh after tests/forge_helper.sh. Uses KIT, TMP, check/ok/ko, the example
# rendered in $TMP/out, the #24 stubs and helpers (sa_home, sa_sh, sa_c, sa_rc, $SA_ROLES) and
# the #33 ones ($FG/bin/gh, fg_pre, fg_log_is, $FG_R, $FG_SUP, $FG_AUTOS).
# Spec: specs/36-topic-dependencies.md. No network. Every check name starts with "#36 ACn".

echo "Topics that wait for other topics (#36)"
TD="$TMP/td"; mkdir -p "$TD"
TD_DEPS="$KIT/squad/deps.py"
TD_OUT="$TMP/out"
TD_R="$FG_R"

# --- AC1: the render ships deps.py ----------------------------------------------------------
# issue-deps itself (AC1-AC9, the AC16 table on its output) is in the Go tests since #59 step 1b:
# the issue-deps contract table and TestRuleDependsOnCountsOnlyTrustedLines (internal/cli).
check "#36 AC1 — the example render ships deps.py next to comments.py, identical, mode 0755" \
  "[ -f '$TD_DEPS' ] && cmp -s '$TD_DEPS' '$TD_OUT/deps.py' && [ \"\$(stat -c %a '$TD_OUT/deps.py')\" = 755 ]"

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

# --- AC16: the rendered decision branches ---------------------------------------------------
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
