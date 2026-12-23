# Acceptance tests for #61: topics that wait for the owner (factory:needs-human) are skipped by
# the input-label prechecks, and by a run started by hand. Sourced by tests/test.sh after
# tests/automation_interval.sh and tests/lock_before_start.sh, whose render helpers (ai_render,
# $AI/cmp.py, $LB_OUT, $LB_R) it reuses. Uses KIT, TMP, check/ok/ko and the rendered example
# project in $TMP/out.
# Spec: specs/61-skip-needs-human-topics.md; AC numbers are its criteria.
# "Byte-identical to v0.16.0" is checked against tests/fixtures/before-61/, frozen from the
# v0.16.0 kit (never against git history): COMMON.md is a verbatim copy of squad/bots/COMMON.md,
# v0.16.0.json holds what `sn.py snap` printed on the v0.16.0 renders (rebuild it, only on
# purpose, with SN_FREEZE=<file> bash tests/test.sh).
# #71 (factory:human-owned) shipped while #61 was open. The decision relayed on #61
# (https://github.com/yoanbernabeu/agentic-squad/issues/61#issuecomment-7897694592) combines the
# two specs' texts: the prechecks and issue-taken use --without
# factory:blocked,factory:human-owned,factory:needs-human, step 1 names both labels, the head
# comment says '(not blocked, not human-owned, not waiting for a human)', and #71's own changes
# (Relay, Triage, 'Topics that wait for other topics', labels) stay. The checks below compare
# with v0.16.0 plus exactly those #71 changes.
# #35/#58 (stale locks) shipped while #61 was open too. The decision relayed on #61
# (https://github.com/yoanbernabeu/agentic-squad/issues/61#issuecomment-7904316663) combines its
# texts the same way: the gatekeeper's "Stale locks" automation (eleventh, */10, its precheck names
# factory:needs-human with --asked) and its clause in 'Topics that wait for other topics' stay.

echo "Skip topics that wait for the owner (#61)"
SN="$TMP/sn"; mkdir -p "$SN/r"
SN_FX="$KIT/tests/fixtures/before-61"
SN_NH="--without factory:blocked,factory:human-owned,factory:needs-human"
NHL=factory:needs-human

# --- Helpers ----------------------------------------------------------------------------------
cat > "$SN/sn.py" <<'PY'
import json, pathlib, re, sys
import yaml

op = sys.argv[1]
def norm(s): return " ".join(s.split())
NH = "--without factory:blocked,factory:human-owned,factory:needs-human"   # take, taken (combined with #71)
NH_CLAIM = "--without factory:blocked,factory:needs-human"                  # step 2's issue-claim
HO = "factory:human-owned"
LOCK = "--lock factory:in-progress"
TAKERS = [("Qualify new topics", "factory:intake", "po"),
          ("Write or fix specs", "factory:spec-changes,factory:ready-for-spec", "spec"),
          ("Review specs", "factory:spec-review", "spec-review"),
          ("Checkpoints", "factory:gate", "gatekeeper"),
          ("Write acceptance tests", "factory:ready-for-tests", "tests"),
          ("Implement", "factory:ready-for-dev", "dev"),
          ("Code review", "factory:in-review", "review"),
          ("Ship", "factory:ready-to-release", "release")]
SHARED = "## Rules shared by the whole squad"
OLD_STEP1 = "the oldest one with your input label and **without** `factory:in-progress` **or** `factory:blocked`."
NEW_STEP1 = "the oldest one with your input label and **without** `factory:in-progress` **or** `factory:blocked` **or** `factory:human-owned` **or** `factory:needs-human`."
EXCEPTION = ("The gatekeeper's human decisions (Input 2) are the exception to steps 1 and 2: it takes and "
             "claims `factory:needs-human` topics exactly as its Input 2 says.")

# --- Files that need no render ---------------------------------------------------------------
if op == "changelog":
    t = open(sys.argv[2], encoding="utf-8").read().split("\n")
    url = "https://github.com/yoanbernabeu/agentic-squad/issues/61"
    entries, cur, under = [], None, False
    for l in t:
        if l.startswith("## "):
            under = True
        if not under:
            continue
        if l.startswith("- "):
            cur = [l[2:]]; entries.append(cur)
        elif cur is not None and l.startswith("  ") and l.strip():
            cur.append(l)
        else:
            cur = None
    hits = [norm(" ".join(e)) for e in entries if url in " ".join(e)]
    assert hits, "no entry under a '## ' heading links #61"
    assert any("factory:needs-human" in e and re.search(r"(?i)no longer", e) and re.search(r"(?i)\bautomations?\b", e)
               and re.search(r"(?i)\btaken\b", e) for e in hits), f"the #61 entry does not say it: {hits}"
    sys.exit(0)
if op == "squad-doc":
    t = open(sys.argv[2], encoding="utf-8").read()
    m = re.search(r"^- \*\*One issue at a time\.\*\*.*?(?=^- |^\s*$|\Z)", t, re.M | re.S)
    assert m, "no 'One issue at a time' bullet"
    b = norm(m.group(0))
    assert "(not locked, not blocked, not waiting for a human)" in b, b
    assert "(not locked, not blocked)" not in b, b
    sys.exit(0)

# The sentence #71 AC16 adds at the end of the first paragraph of "Topics that wait for other topics".
HO_SENT = f"None of these actions touches a topic that also carries `{HO}` (see \"Topics the owner has taken over\")."
def section(text, start, end):
    i = text.index(start); j = text.index(end, i); return text[i:j]
# The clause #58 (#35 AC24) adds to the same paragraph's list, after the waiting-topics scan.
STALE_SENT = ('the gatekeeper\'s stale-lock scan brings a stale lock on it to {{owner}} (a "Needs a human", '
              'or a "Stale lock" notice when an earlier question waits) and acts on {{owner}}\'s decision (Go '
              'releases the lock, No-go keeps it, a Go in Orca after a "Stale lock" notice releases the lock '
              'only, and only if it is still the lock the notice named), never removing `factory:blocked`;')
def want22(frozen_text, owner="{{owner}}"):
    s = section(frozen_text, "**Topics that wait for other topics**", "**Human decisions (in Orca)**")
    old = " These actions are not work on the topic: do them.\n"
    assert s.count(old) == 1, "frozen section shape"
    scan = "(comment, ask for a human, remove the label); "
    assert s.count(scan) == 1, "frozen section shape (waiting-topics scan)"
    s = s.replace(scan, scan + STALE_SENT.replace("{{owner}}", owner) + " ")
    return s.replace(old, old[:-1] + " " + HO_SENT + "\n")
if op == "common22":
    # common22 KIT_COMMON FROZEN_COMMON: the section, up to #71's next section, is v0.16.0's plus
    # #58's STALE_SENT and #71's HO_SENT.
    got = section(open(sys.argv[2], encoding="utf-8").read(), "**Topics that wait for other topics**", "**Topics the owner has taken over**")
    assert got == want22(open(sys.argv[3], encoding="utf-8").read()), got
    sys.exit(0)

# --- A render ---------------------------------------------------------------------------------
out, repo = pathlib.Path(sys.argv[2]), sys.argv[3]
F = f"python3 {out}/forge.py "
autos = yaml.safe_load((out / "automations.yaml").read_text(encoding="utf-8"))["automations"]
def auto(name):
    got = [a for a in autos if a["name"] == name or a["name"].endswith(": " + name)]
    assert len(got) == 1, f"no single automation {name!r}"
    return got[0]
def botdir(role):
    got = [p for p in (out / "bots").iterdir() if p.name == role or p.name.endswith("-" + role)]
    got = [p for p in got if p.name == role] or [p for p in got if p.name.split("-", 1)[1] == role]
    assert len(got) == 1, f"no single bot dir for {role}: {got}"
    return got[0]
def soul(role): return (botdir(role) / "SOUL.md").read_text(encoding="utf-8")
def own(role): return soul(role).split(SHARED, 1)[0]
def shared(role):
    t = soul(role); assert SHARED in t, f"{role}: no shared rules"; return t.split(SHARED, 1)[1]
ROLES = ["po", "spec", "spec-review", "gatekeeper", "tests", "dev", "review", "release", "discovery"]
def proto_raw(text):
    i = text.index("**The issue protocol**"); j = text.index("Every label change", i)
    return text[i + len("**The issue protocol**"):j]
def steps(text):
    parts = re.split(r"(?m)^(\d+)\. ", proto_raw(text))
    return {int(parts[k]): parts[k + 1] for k in range(1, len(parts), 2)}
def fill(t): return t.replace("{{squad_home}}", str(out)).replace("{{repo}}", repo)
def frozen_common(): return fill(open(sys.argv[4], encoding="utf-8").read())
def gk_input2(): o = own("gatekeeper"); return o[o.index("**Input 2"):]
def claims(text): return re.findall(r"`(python3 \S+/forge\.py issue-claim [^`]*)`", text)
def labels():
    d = yaml.safe_load((out / "labels.yaml").read_text(encoding="utf-8"))
    return [x["name"] for x in d["labels"]]
def homeless(s): return s.replace(str(out), "<home>").replace(repo, "<repo>")
def snap():
    return {"relay": homeless(auto("Relay human decisions")["precheck"]),
            "triage": homeless(auto("Triage feedback")["precheck"]),
            "discovery_claims": [homeless(c) for c in claims(own("discovery"))],
            "gatekeeper_input2_claims": [homeless(c) for c in claims(gk_input2())],
            "labels": labels()}
def frozen(key):
    s = json.load(open(sys.argv[4], encoding="utf-8"))[sys.argv[5]][key]
    if key == "labels":
        return s
    put = lambda x: x.replace("<home>", str(out)).replace("<repo>", repo)
    return [put(x) for x in s] if isinstance(s, list) else put(s)

if op == "snap":
    print(json.dumps(snap(), indent=1))
elif op == "ac1":
    for name, labs, _ in TAKERS:
        want = F + f"issue-take -R {repo} --any {labs} {NH} {LOCK}"
        got = auto(name)["precheck"]
        assert got == want and "|" not in got, f"{name}: {got!r}"
elif op == "ac2":
    sl = sys.argv[6]
    # v0.16.0's prechecks, with only #71's ',factory:human-owned' at the end of each --without list.
    relay = F + f"issue-count -R {repo} --with factory:needs-human --any human:go,human:no-go --without factory:in-progress,{HO} | grep -qv '^0$'"
    triage = F + f"issue-next -R {repo} --with {sl} --without {sl}:triaged,factory:blocked,{HO} | grep -q ."
    fr = frozen("relay").replace(" --without factory:in-progress |", f" --without factory:in-progress,{HO} |")
    ft = frozen("triage").replace(",factory:blocked |", f",factory:blocked,{HO} |")
    assert auto("Relay human decisions")["precheck"] == relay == fr, auto("Relay human decisions")["precheck"]
    assert auto("Triage feedback")["precheck"] == triage == ft, auto("Triage feedback")["precheck"]
elif op == "ac4":
    pre = {a["name"]: a["precheck"] for a in autos}
    bl = [n for n, p in pre.items() if "factory:blocked" in p]
    nh = [n for n, p in pre.items() if "factory:needs-human" in p]
    want_bl = sorted(auto(n)["name"] for n, _, _ in TAKERS) + [auto("Triage feedback")["name"]]
    want_nh = sorted(auto(n)["name"] for n, _, _ in TAKERS) + [auto("Relay human decisions")["name"], auto("Stale locks")["name"]]
    assert auto("Stale locks")["bot"] == botdir("gatekeeper").name, "Stale locks is not the gatekeeper's"
    assert len(bl) == 9 and sorted(bl) == sorted(want_bl), f"factory:blocked in {bl}"
    assert len(nh) == 10 and sorted(nh) == sorted(want_nh), f"factory:needs-human in {nh}"
    w = [n for n, p in pre.items() if any("factory:needs-human" in m.split(",") for m in re.findall(r"--with (\S+)", p))]
    assert w == [auto("Relay human decisions")["name"]], f"--with factory:needs-human in {w}"
elif op == "ac5":
    lines = (out / "automations.yaml").read_text(encoding="utf-8").split("\n")
    head = []
    for l in lines:
        if not l.startswith("#"):
            break
        head.append(l)
    assert head[0] == f"# Rendered by squad/render.py for {repo}. Edit the kit, not this file.", head[0]
    c = norm(" ".join(l[1:] for l in head))
    assert "takes the oldest free topic with the bot's input label (not blocked, not human-owned, not waiting for a human)" in c, c
elif op == "ac14":
    role, labs = sys.argv[4], sys.argv[5]
    cmd = F + f"issue-taken -R {repo} --any {labs} {NH} {LOCK}"
    t = soul(role)
    assert cmd in t, f"{role}: no exact {cmd!r}"
    assert not re.search(r"issue-taken [^`\n]*--without factory:blocked --lock", t), f"{role}: the old form is still there"
    if role == "gatekeeper":
        o = own(role); i1, i2 = o.index("**Input 1"), o.index("**Input 2")
        assert cmd in o[i1:i2] and cmd not in o[i2:] and cmd not in shared(role), "gatekeeper: not in Input 1 only"
        assert "issue-taken" not in o[i2:], "gatekeeper: Input 2 names issue-taken"
elif op == "ac15":
    fz = steps(frozen_common())
    for role in ROLES:
        s0 = steps(shared(role))[0]
        want = F + f"issue-taken -R {repo} --any <your input labels> {NH} {LOCK}"
        assert want in s0, f"{role}: step 0 lacks {want!r}"
        for b in ("   - Exit 0:", "   - Exit 4:", "   - Exit 1:"):
            line = next(l for l in fz[0].split("\n") if l.startswith(b))
            assert line in s0.split("\n"), f"{role}: {b.strip()} branch changed"
elif op == "ac16":
    for role in ROLES:
        s1 = norm(steps(shared(role))[1])
        assert NEW_STEP1 in s1, f"{role}: step 1 is {s1!r}"
        assert OLD_STEP1 not in s1, f"{role}: step 1 keeps the v0.16.0 sentence"
        i = s1.index(NEW_STEP1); j = s1.find(EXCEPTION)
        assert j > i, f"{role}: no exception sentence after it in step 1: {s1!r}"
    gk = F + f"issue-claim -R {repo} <t> --with factory:needs-human --any human:go,human:no-go {LOCK}"
    assert gk in gk_input2(), "gatekeeper Input 2 does not claim with the command of criterion 12"
elif op == "ac17":
    fz = steps(frozen_common())
    claim = ("Claim it, which takes the lock: `" + F + f"issue-claim -R {repo} <n> --with <the input label the issue carries> "
             f"{NH_CLAIM} {LOCK}`.")
    old2 = fz[2].split("\n")[0]
    rest = old2[old2.index("`--with` names that one label"):old2.index("say so and stop.") + len("say so and stop.")]
    for role in ROLES:
        st = steps(shared(role))
        assert claim in st[2], f"{role}: step 2 is {st[2]!r}"
        assert rest in st[2], f"{role}: the rest of step 2 changed"
        for k in (3, 4, 5):
            assert st[k] == fz[k], f"{role}: step {k} changed: {st[k]!r}"
elif op == "ac20":
    assert claims(own("discovery")) == frozen("discovery_claims"), claims(own("discovery"))
    assert claims(gk_input2()) == frozen("gatekeeper_input2_claims"), claims(gk_input2())
elif op == "ac21":
    t = (out / "FLOW.md").read_text(encoding="utf-8")
    i = t.index("## The rules of the game"); j = t.find("\n## ", i + 1)
    body = t[i:j if j >= 0 else len(t)]
    rules = [norm(r) for r in re.split(r"(?m)^\d+\. ", body)[1:]]
    S = ["**A topic waits for the owner's decision**: a topic labelled `factory:needs-human` is never taken from an input label, neither by an automation's precheck nor by a run started by hand, even when it still carries that label.",
         "Only the gatekeeper's relay (its Input 2, human decisions) acts on it, once `human:go` or `human:no-go` is added.",
         "If you answer by putting an input label back by hand, also remove `factory:needs-human`: a topic that carries both stays idle until you do."]
    assert any(all(s in r for s in S) for r in rules), "no rule holds the three sentences"
elif op == "ac22":
    a, b = "**Topics that wait for other topics**", "**Topics the owner has taken over**"
    owner = str(yaml.safe_load((out.parent / "ld" / ".factory" / "project.yaml").read_text(encoding="utf-8"))["owner"])
    want = want22(frozen_common(), owner)
    for role in ROLES:
        assert section(shared(role), a, b) == want, f"{role}: the section changed"
elif op == "ac25":
    # v0.16.0's label names, plus #67's factory:split right after factory:released and #71's
    # factory:human-owned right after factory:blocked.
    want = list(frozen("labels")); want.insert(want.index("factory:released") + 1, "factory:split")
    want.insert(want.index("factory:blocked") + 1, HO)
    assert labels() == want, labels()
elif op == "ac26":
    files = [out / "automations.yaml", out / "FLOW.md"] + sorted(out.glob("bots/*/SOUL.md"))
    for f in files:
        t = f.read_text(encoding="utf-8")
        for x in re.finditer(r"--without ([^\s`'\"]+)", t):
            m = x.group(1).rstrip(".,;:)")
            # carve-out for release-queue: owner decision on #77 (issuecomment-7924613710).
            # Only a --without in a release-queue command, and only this exact list.
            cmd = re.split(r"[`'\"\n]", t[:x.start()])[-1]
            if re.search(r"\brelease-queue -R ", cmd) and m == "factory:needs-human,factory:blocked":
                continue
            if "factory:needs-human" in m.split(","):
                assert m in (NH.split()[1], NH_CLAIM.split()[1]), f"{f}: --without {m}"
            assert m != "factory:blocked", f"{f}: --without factory:blocked alone"
        for c in re.findall(r"issue-take -R [^`'\"\n]*", t):
            assert NH in c, f"{f}: {c}"
        for c in re.findall(r"issue-taken -R [^`'\"\n]*", t):
            assert NH in c, f"{f}: {c}"
        for c in re.findall(r"issue-claim -R [^`'\"\n]*factory:needs-human[^`'\"\n]*", t):
            assert "--with factory:needs-human" in c or NH_CLAIM + " " in c, f"{f}: {c}"
    assert len(re.findall(r"issue-take -R ", (out / "automations.yaml").read_text(encoding="utf-8"))) == 8
elif op == "cmd":
    # cmd OUT REPO <taken ROLE | gk2 | step2 ROLE>: a command as the rendered SOUL gives it
    kind = sys.argv[4]
    if kind == "taken":
        c = [x for x in re.findall(r"`(python3 \S+/forge\.py issue-taken [^`]*)`", own(sys.argv[5]))]
    elif kind == "gk2":
        c = claims(gk_input2())
    else:
        c = claims(steps(shared(sys.argv[5]))[2])
    assert len(c) == 1, c
    print(c[0])
else:
    raise SystemExit(f"unknown {op}")
PY
sn() { python3 "$SN/sn.py" "$@"; }

# sn_render <base: example|template|prefixed|optin>: the profile rendered to the absolute
# $SN/r/<base>/squad, as tests/automation_interval.sh renders it (--clone, --kit, HOME apart).
sn_render() {
  local b="$1" d="$SN/r/$1"
  rm -rf "$d"; mkdir -p "$d/ld"
  if [ "$b" = template ]; then cp -R "$KIT/templates/.factory" "$d/ld/"; else cp -R "$KIT/examples/la-douloureuse/.factory" "$d/ld/"; fi
  # The template's roles block (a model per role, checked in tests/agent_per_role.sh) is taken
  # out: v0.9.0's template had none, and AC3 compares with its render.
  [ "$b" = template ] && sed -i.bak '/^roles:/,/^paths:/{/^roles:/d;/^  /d;}' "$d/ld/.factory/project.yaml"
  # Its default model too (claude-opus-5-6 since): v0.9.0's was claude-opus-5-5.
  [ "$b" = template ] && sed -i.bak 's/^model: claude-opus-5-6 /model: claude-opus-5-5 /' "$d/ld/.factory/project.yaml"
  [ "$b" = prefixed ] && printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"
  [ "$b" = optin ] && python3 -c 'import sys; p = sys.argv[1]; t = open(p).read()
w = "    why: \"Prioritising is a product decision, not an agent'"'"'s.\"\n"
assert t.count(w) == 1; open(p, "w").write(t.replace(w, w + "    skip_for_owner_topics: true\n"))' "$d/ld/.factory/policy.yaml"
  (cd "$d" && HOME="$d/home" python3 "$KIT/squad/render.py" --project ld --out "$d/squad" \
      --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad) > "$d/stdout" 2> "$d/stderr"
}
sn_out()  { echo "$SN/r/$1/squad"; }
sn_repo() { if [ "$1" = template ]; then echo your-org/your-repo; else echo yoanbernabeu/la-douloureuse; fi; }
SN_BASES="example template prefixed"
for b in $SN_BASES optin; do sn_render "$b" || true; done

if [ -n "${SN_FREEZE:-}" ]; then
  { echo '{'; k=0
    for b in $SN_BASES optin; do
      k=$((k + 1)); printf '"%s": ' "$b"; sn snap "$(sn_out $b)" "$(sn_repo $b)"; [ $k -lt 4 ] && echo ','
    done; echo '}'; } | python3 -c 'import json, sys; print(json.dumps(json.load(sys.stdin), indent=1))' > "$SN_FREEZE"
fi

# The rendered commands of a SOUL (step 2, issue-taken, the gatekeeper's Input 2 claim).
sn_soulcmd() { sn cmd "$LB_OUT" "$LB_R" "$@" 2>/dev/null; }

# --- AC1-AC5: the prechecks ---------------------------------------------------------------------
for b in $SN_BASES; do
  o="$(sn_out $b)"; r="$(sn_repo $b)"
  check "#61 AC1 — $b: the eight locking prechecks are exactly 'python3 <home>/forge.py issue-take -R <repo> --any <labels> $SN_NH --lock factory:in-progress', no pipe" \
    "sn ac1 '$o' '$r'"
  check "#61 AC2 — $b: the Relay and Triage prechecks are their v0.16.0 render plus only #71's ',factory:human-owned' at the end of the --without list (no factory:needs-human excluded)" \
    "sn ac2 '$o' '$r' '$SN_FX/v0.16.0.json' $b support"
  check "#61 AC4 — $b: nine prechecks name factory:blocked (the eight and Triage), ten name factory:needs-human (the eight, Relay and the gatekeeper's Stale locks, #35/#58), only Relay after --with" \
    "sn ac4 '$o' '$r'"
  check "#61 AC5 — $b: the head comment keeps its first line and says 'takes the oldest free topic with the bot's input label (not blocked, not human-owned, not waiting for a human)'" \
    "sn ac5 '$o' '$r'"
done
for b in $SN_BASES; do
  # #61 AC3: the Relay precheck is #41's, with #71's ',factory:human-owned' (combined texts).
  if [ $b = template ]; then want="$AI_RELAY_TPL"; else want="$AI_RELAY_LD"; fi
  ai_render "sn-ac3-$b" "$b"
  check "#61 AC3 — $b: against the v0.9.0 fixture, only the Relay and Triage prechecks (#71's ',factory:human-owned') and the eight prechecks of AC1 differ, the eight each ending in '$SN_NH --lock factory:in-progress'" \
    "ai_ok sn-ac3-$b && AI_WO=factory:blocked,factory:human-owned,factory:needs-human python3 '$AI/cmp.py' v090 '$AI_FX/automations.v0.9.0.$b.yaml' '$AI/r/sn-ac3-$b/squad/automations.yaml' \"\$want\" && grep -c -- '$SN_NH --lock factory:in-progress\$' '$AI/r/sn-ac3-$b/squad/automations.yaml' | grep -qx 8"
  check "#61 AC3 — $b: the ten triggers are unchanged, plus #35's eleventh '*/10 * * * *' for the gatekeeper's Stale locks" \
    "ai_ok sn-ac3-$b && python3 '$AI/cmp.py' triggers '$AI/r/sn-ac3-$b/squad/automations.yaml' '$AI_V09_TRIG,*/10 * * * *' && python3 -c 'import yaml,sys; a=yaml.safe_load(open(sys.argv[1]))[\"automations\"]; assert len(a)==11 and a[10][\"name\"].endswith(\"Stale locks\") and a[10][\"bot\"].endswith(\"gatekeeper\")' '$AI/r/sn-ac3-$b/squad/automations.yaml'"
done

# --- AC6-AC13, AC18, AC19: the verbs on a topic waiting for the owner -------------------------
# issue-take, issue-claim and issue-taken skipping or releasing factory:needs-human are in the Go
# tests since #59 step 1b: the contract tables and TestRuleTakeSkipsNeedsHumanBlockedAndHumanOwned
# (internal/cli). What stays here is the rendered text: the gatekeeper's Input 2 claim.
SN_GK2="$(sn_soulcmd gk2)"
check "#61 AC12 — the gatekeeper's Input 2 claim, as its rendered SOUL gives it, is 'issue-claim -R <repo> <t> --with factory:needs-human --any human:go,human:no-go --lock factory:in-progress'" \
  "[ \"\$SN_GK2\" = '$LB_F issue-claim -R $LB_R <t> --with $NHL --any human:go,human:no-go --lock $IP' ]"

# --- AC14-AC20: the bots' protocol -------------------------------------------------------------
for b in $SN_BASES; do
  o="$(sn_out $b)"; r="$(sn_repo $b)"
  for t in "po|factory:intake" "spec|$SC,$RS" "spec-review|factory:spec-review" "gatekeeper|factory:gate" \
    "tests|factory:ready-for-tests" "dev|$RFD" "review|factory:in-review" "release|factory:ready-to-release"; do
    bot="${t%%|*}"; labs="${t#*|}"
    check "#61 AC14 — $b, $bot: the rendered SOUL holds exactly 'python3 <home>/forge.py issue-taken -R <repo> --any $labs $SN_NH --lock factory:in-progress' and no old '--without factory:blocked --lock' form$([ "$bot" = gatekeeper ] && echo '; in Input 1 only, Input 2 names no issue-taken')" \
      "sn ac14 '$o' '$r' '$bot' '$labs'"
  done
  check "#61 AC15 — $b: every role SOUL's protocol step 0 holds 'python3 <home>/forge.py issue-taken -R <repo> --any <your input labels> $SN_NH --lock factory:in-progress'; its exit 0, 4 and 1 branches keep the v0.16.0 text" \
    "sn ac15 '$o' '$r' '$SN_FX/COMMON.md'"
  check "#61 AC16 — $b: every role SOUL's step 1 says '… **without** \`factory:in-progress\` **or** \`factory:blocked\` **or** \`factory:human-owned\` **or** \`factory:needs-human\`.', no longer the v0.16.0 sentence, then the gatekeeper's Input 2 exception; Input 2 still claims with the command of AC12" \
    "sn ac16 '$o' '$r'"
  check "#61 AC17 — $b: every role SOUL's step 2 claims with 'issue-claim -R <repo> <n> --with <the input label the issue carries> --without factory:blocked,factory:needs-human --lock factory:in-progress'; the rest of step 2 and steps 3, 4 and 5 keep the v0.16.0 text" \
    "sn ac17 '$o' '$r' '$SN_FX/COMMON.md'"
  check "#61 AC20 — $b: discovery's issue-claim and the gatekeeper's Input 2 issue-claim are byte-identical to v0.16.0" \
    "sn ac20 '$o' '$r' '$SN_FX/v0.16.0.json' $b"
done

# --- AC21-AC24: docs and wording ---------------------------------------------------------------
for b in $SN_BASES; do
  check "#61 AC21 — $b: a numbered rule of FLOW.md's 'The rules of the game' holds the three sentences of 'A topic waits for the owner's decision'" \
    "sn ac21 '$(sn_out $b)' '$(sn_repo $b)'"
  check "#61 AC22 — $b: the section 'Topics that wait for other topics' of every role SOUL is v0.16.0's COMMON.md one plus only #58's stale-lock clause 'the gatekeeper's stale-lock scan brings a stale lock on it to <owner> …' and #71's sentence 'None of these actions touches a topic that also carries \`factory:human-owned\` …'" \
    "sn ac22 '$(sn_out $b)' '$(sn_repo $b)' '$SN_FX/COMMON.md'"
done
check "#61 AC22 — squad/bots/COMMON.md: the section 'Topics that wait for other topics' is v0.16.0's plus only #58's stale-lock clause 'the gatekeeper's stale-lock scan brings a stale lock on it to {{owner}} …' and #71's sentence 'None of these actions touches a topic that also carries \`factory:human-owned\` …'" \
  "grep -q 'Topics that wait for other topics' '$SN_FX/COMMON.md' && python3 '$SN/sn.py' common22 '$KIT/squad/bots/COMMON.md' '$SN_FX/COMMON.md'"
check "#61 AC23 — docs/squad.md 'One issue at a time': '(not locked, not blocked, not waiting for a human)' in place of '(not locked, not blocked)'" \
  "python3 '$SN/sn.py' squad-doc '$KIT/docs/squad.md'"
check "#61 AC24 — CHANGELOG.md: an entry under a '## ' heading links issues/61 and says topics waiting for the owner (factory:needs-human) are no longer taken by the automations" \
  "python3 '$SN/sn.py' changelog '$KIT/CHANGELOG.md'"

# --- AC25-AC26: nothing else changes -----------------------------------------------------------
for b in $SN_BASES optin; do
  check "#61 AC25 — $b: the rendered labels.yaml lists exactly v0.16.0's label names, plus #67's factory:split right after factory:released and #71's factory:human-owned right after factory:blocked$([ $b = optin ] && echo ' (owner:topic, the squad opted in)')" \
    "sn ac25 '$(sn_out $b)' '$(sn_repo $b)' '$SN_FX/v0.16.0.json' $b"
done
check "#61 AC25 — owner:topic only when the squad opts in, as in v0.16.0" \
  "grep -q 'owner:topic' '$(sn_out optin)/labels.yaml' && ! grep -q 'owner:topic' '$(sn_out example)/labels.yaml'"
for b in $SN_BASES; do
  check "#61 AC26 — $b: every --without list naming factory:needs-human is exactly 'factory:blocked,factory:human-owned,factory:needs-human' (every issue-take and issue-taken carries it) or, in an issue-claim, 'factory:blocked,factory:needs-human'; no --without factory:blocked alone" \
    "sn ac26 '$(sn_out $b)' '$(sn_repo $b)'"
done
