# Acceptance tests for #71: the owner takes a stalled topic out of the squad (the label
# factory:human-owned). Sourced by tests/test.sh. Uses KIT, TMP and check/ok/ko only: it renders
# the example profile itself (as tests/owner_topic.sh does), so it runs alone as well.
# Spec: specs/71-owner-takes-over-topic.md. Every check name starts with "#71 ACn".
# No network: every forge call goes to the stateful fake `gh` of
# tests/fixtures/lock-before-start/gh.py, first in PATH, one state folder per case (the home
# pattern of tests/lock_before_start.sh).
#
# "Before this change" (criteria 1 and 4) is read from a frozen copy of today's render, committed
# under tests/fixtures/human-owned/ (the example profile rendered with --clone /clone --kit /kit,
# the --out path written @OUT@, as tests/fixtures/render.before-54/). No test reads the kit's history.
# #67 adds the factory:split label on purpose (#67 AC27): labels.squad.before-71.yaml and
# labels.render.before-71.yaml are refreshed once from the #67 squad/labels.yaml and render, minus
# the factory:human-owned line, as produced.

echo "The owner takes a topic over (#71)"
HO_D="$TMP/ho"; mkdir -p "$HO_D/bin" "$HO_D/run"
HO_FX="$KIT/tests/fixtures/human-owned"
HO_FX54="$KIT/tests/fixtures/render.before-54"
HO_OUT="$HO_D/out"
HO_REPO=yoanbernabeu/la-douloureuse
HO_OWNER=Yoan
HO=factory:human-owned; IP=factory:in-progress; BL=factory:blocked; RFD=factory:ready-for-dev
mkdir -p "$HO_D/p"; cp -R "$KIT/examples/la-douloureuse/.factory" "$HO_D/p/"
python3 "$KIT/squad/render.py" --project "$HO_D/p" --out "$HO_OUT" --clone /clone --kit /kit > "$HO_D/render.out" 2>&1 < /dev/null || true
# AC4's render, as the frozen copy was made: --out @OUT@, relative to its folder.
mkdir -p "$HO_D/ac4"; (cd "$HO_D/ac4" && python3 "$KIT/squad/render.py" --project "$HO_D/p" --out @OUT@ --clone /clone --kit /kit > /dev/null 2>&1 < /dev/null) || true
HO_SUP="$(yq -r '.support_label' "$KIT/examples/la-douloureuse/.factory/project.yaml")"
HO_F="python3 $HO_OUT/forge.py"
printf '#!/usr/bin/env bash\nexec python3 %q "$@"\n' "$KIT/tests/fixtures/lock-before-start/gh.py" > "$HO_D/bin/gh"; chmod +x "$HO_D/bin/gh"

# --- Helpers: the home and the fake gh (as tests/lock_before_start.sh) -------------------------
cat > "$HO_D/st.py" <<'PY'
import json, os, sys
op = sys.argv[1]
if op == "set":
    # set <file> <n> <OPEN|CLOSED> [labels...]
    f, n, state, labels = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5:]
    data = json.load(open(f))
    if f.endswith("issues.json"):
        data[n] = {"state": state, "labels": labels}
    else:
        data = [i for i in data if str(i["number"]) != n] + [{"number": int(n), "state": state, "labels": labels}]
    json.dump(data, open(f, "w"))
elif op == "sync":
    d = sys.argv[2]
    s = json.load(open(os.path.join(d, "issues.json")))
    json.dump([{"number": int(n), "state": i["state"], "labels": i["labels"]} for n, i in s.items()],
              open(os.path.join(d, "list.json"), "w"))
elif op == "qis":
    got = json.load(open(sys.argv[2]))
    assert got == json.loads(sys.argv[3]), got
elif op == "labels":
    got = json.load(open(sys.argv[2]))[sys.argv[3]]["labels"]
    assert sorted(got) == sorted(sys.argv[4:]), got
else:
    raise SystemExit(f"unknown {op}")
PY
ho_case() {
  local d="$HO_D/run/$1"; rm -rf "$d"; mkdir -p "$d/home"
  [ -f "$KIT/squad/forge.py" ] && cp "$KIT/squad/forge.py" "$d/home/forge.py"
  printf '{"type": "github", "url": "https://github.com"}\n' > "$d/home/forge.json"
  echo '{}' > "$d/issues.json"; echo '[]' > "$d/list.json"; : > "$d/log"
}
ho_d() { echo "$HO_D/run/$1"; }
ho_issue() { local d; d=$(ho_d "$1"); python3 "$HO_D/st.py" set "$d/issues.json" "${@:2}"; python3 "$HO_D/st.py" set "$d/list.json" "${@:2}"; }
ho_sync()  { python3 "$HO_D/st.py" sync "$(ho_d "$1")"; }
ho_queue() { local q; q="$(ho_d "$1")/home/taken.json"; printf '%s\n' "$2" > "$q"; chmod 600 "$q"; }
# ho <case> <run> <forge.py args...>: one call in the case's home; <run>.{out,err,rc,log}.
ho() {
  local d rc=0 n; d=$(ho_d "$1"); n=$(wc -l < "$d/log")
  LB_DIR="$d" PATH="$HO_D/bin:$PATH" python3 "$d/home/forge.py" "${@:3}" > "$d/$2.out" 2> "$d/$2.err" < /dev/null || rc=$?
  echo "$rc" > "$d/$2.rc"; tail -n +$((n + 1)) "$d/log" > "$d/$2.log"
}
ho_precheck() { yq -r ".automations[] | select(.name == \"$1\") | .precheck" "$HO_OUT/automations.yaml"; }
# ho_pre <case> <run> <name>: the rendered precheck with `bash -c`, the case's home in place of the
# rendered one, with the fake gh.
ho_pre() {
  local d rc=0 n pre; d=$(ho_d "$1"); n=$(wc -l < "$d/log")
  pre="$(ho_precheck "$3")"; pre="${pre//"$HO_OUT/forge.py"/"$d/home/forge.py"}"
  printf '%s\n' "$pre" > "$d/$2.pre"
  LB_DIR="$d" PATH="$HO_D/bin:$PATH" bash -c "$pre" > "$d/$2.out" 2> "$d/$2.err" < /dev/null || rc=$?
  echo "$rc" > "$d/$2.rc"; tail -n +$((n + 1)) "$d/log" > "$d/$2.log"
}
ho_rc()     { [ "$(cat "$(ho_d "$1")/$2.rc")" = "$3" ]; }
ho_out()    { cmp -s "$(ho_d "$1")/$2.out" <(printf '%s\n' "$3"); }
ho_noout()  { [ ! -s "$(ho_d "$1")/$2.out" ]; }
ho_errx()   { cmp -s "$(ho_d "$1")/$2.err" <(printf '%s\n' "$3"); }        # stderr is exactly this line
ho_nocall() { [ ! -s "$(ho_d "$1")/$2.log" ]; }
ho_noedit() { ! grep -q '^issue edit' "$(ho_d "$1")/$2.log"; }
ho_edits_are() { cmp -s <(grep '^issue edit' "$(ho_d "$1")/$2.log") <(printf '%s\n' "${@:3}"); }
ho_log()    { cmp -s "$(ho_d "$1")/$2.log" <(printf '%s\n' "${@:3}"); }
ho_q()      { python3 "$HO_D/st.py" qis "$(ho_d "$1")/home/taken.json" "$2"; }
ho_labels() { python3 "$HO_D/st.py" labels "$(ho_d "$1")/issues.json" "${@:2}"; }
ho_reserved() { # case run: exit 2, no gh call at all, stderr names the label and 'reserved'
  ho_rc "$1" "$2" 2 && ho_nocall "$1" "$2" && grep -qF -- "$HO" "$(ho_d "$1")/$2.err" && grep -qi reserved "$(ho_d "$1")/$2.err"
}

# --- Text checks on the render, the kit and the docs ------------------------------------------
cat > "$HO_D/t.py" <<'PY'
import ast, pathlib, re, sys
what, out, repo, owner, kit = sys.argv[1:6]
args = sys.argv[6:]
out, kit = pathlib.Path(out), pathlib.Path(kit)
F = f"python3 {out}/forge.py "
HO = "factory:human-owned"
SHARED = "## Rules shared by the whole squad"
# What #35 (stale locks, specs/35-stale-lock-escalation.md) adds on purpose to what these checks
# compare: the automations.yaml head comment paragraph, the gatekeeper's "Stale locks" automation
# (last), and the criterion 24 clause of the Blocked topics paragraph.
STALE_HEAD = ('# "Stale locks" (the gatekeeper\'s, last) only reads: `forge.py issue-stale` prints the locks older\n'
              '# than lock_timeout_hours that wait for the owner, or on which the owner decided; it exits 4 when\n'
              '# there is nothing to do, or when the check is off (lock_timeout_hours: 0).\n')
STALE_AUTO = "- bot: gatekeeper\n  name: Stale locks\n"
STALE_SENT = ('the gatekeeper\'s stale-lock scan brings a stale lock on it to {{owner}} (a "Needs a human", '
              'or a "Stale lock" notice when an earlier question waits) and acts on {{owner}}\'s decision (Go '
              'releases the lock, No-go keeps it, a Go in Orca after a "Stale lock" notice releases the lock '
              'only, and only if it is still the lock the notice named), never removing `factory:blocked`;')
def norm(s): return " ".join(s.split())
def sents(t): return re.split(r"(?<=[.!?])\s+", norm(t))
def soul(bot): return (out / "bots" / bot / "SOUL.md").read_text(encoding="utf-8")
def own(bot): return soul(bot).split(SHARED, 1)[0]
def shared(bot):
    t = soul(bot); assert SHARED in t, f"{bot}: no shared rules"; return t.split(SHARED, 1)[1]
ROLES = sorted(p.parent.name for p in out.glob("bots/*/SOUL.md") if p.parent.name != "foreman")
assert len(ROLES) == 9, ROLES
TAKERS = {"po": "factory:intake", "spec": "factory:spec-changes,factory:ready-for-spec",
          "spec-review": "factory:spec-review", "gatekeeper": "factory:gate",
          "tests": "factory:ready-for-tests", "dev": "factory:ready-for-dev",
          "review": "factory:in-review", "release": "factory:ready-to-release"}

def protocol(bot):
    """The numbered steps of "The issue protocol": {number: text}, whitespace collapsed."""
    sh = shared(bot)
    i = sh.index("**The issue protocol**")
    j = sh.index("Every label change", i)
    body = sh[i + len("**The issue protocol**"):j]
    parts = re.split(r"(?m)^(\d+)\. ", body)
    return {int(parts[k]): norm(parts[k + 1]) for k in range(1, len(parts), 2)}

def section(text, head):
    """A bold-headed section of the shared rules: from `**head**` to the next bold heading line."""
    lines = text.split("\n")
    heads = [k for k, l in enumerate(lines) if re.fullmatch(r"\*\*[^*].*\*\*\s*", l)]
    k = next((k for k in heads if lines[k].strip() == f"**{head}**"), None)
    assert k is not None, f"no section **{head}**"
    nxt = next((h for h in heads if h > k), len(lines))
    return lines[k], "\n".join(lines[k + 1:nxt]), (lines[nxt].strip() if nxt < len(lines) else None)

def owner_section(bot):
    _, body, _ = section(shared(bot), "Topics the owner has taken over")
    return norm(body)

def must(text, *pats, who=""):
    for p in pats:
        assert re.search(p, text), f"{who}: missing {p!r}: {text[:400]}"

if what == "label":
    # label FILE FROZEN: the HO entry once, right after the factory:blocked line; every other line as before.
    f, frozen = pathlib.Path(args[0]), pathlib.Path(args[1])
    want = '- { name: "factory:human-owned", color: "1d1d1d", description: "Taken over by the owner: no bot touches it again" }'
    lines = f.read_text(encoding="utf-8").split("\n")
    hits = [k for k, l in enumerate(lines) if HO in l]
    assert len(hits) == 1, f"{HO} on lines {hits}"
    assert norm(lines[hits[0]]) == want, lines[hits[0]]
    assert 'name: "factory:blocked"' in lines[hits[0] - 1], "not right after the factory:blocked entry"
    m = re.search(r'name: ("[^"]+",)(\s*)color:', lines[hits[0] - 1])
    m2 = re.search(r'name: ("[^"]+",)(\s*)color:', lines[hits[0]])
    assert m2 and len(m.group(1)) + len(m.group(2)) == len(m2.group(1)) + len(m2.group(2)), "color: not aligned as the other entries"
    assert lines[hits[0]].startswith(lines[hits[0] - 1][:len(lines[hits[0] - 1]) - len(lines[hits[0] - 1].lstrip())] + "- "), "not indented as the other entries"
    rest = lines[:hits[0]] + lines[hits[0] + 1:]
    assert rest == frozen.read_text(encoding="utf-8").split("\n"), "another entry changed"
    d = "Taken over by the owner: no bot touches it again"
    assert len(d) <= 100
elif what == "auto-same":
    # auto-same FROZEN: the rendered automations.yaml, out path written @OUT@, every
    # ',factory:human-owned' removed, the ',factory:needs-human' #61 AC1 adds to the eight locking
    # prechecks removed, and the header wording put back to '(not blocked)' (the one other change
    # Technical impact declares; '(not blocked, not human-owned, not waiting for a human)' with
    # #61 AC5, combined by the decision on #61), is identical to the frozen copy: byte for byte
    # after the head comment, word for word in the head comment (the longer wording re-wraps it);
    # and ten prechecks did gain ',factory:human-owned'.
    # The render compared is made with --out @OUT@ (relative), as the frozen copy was: render.py
    # wraps lines at 200 characters, so the bytes depend on the length of the --out path.
    import yaml
    frozen, rendered = pathlib.Path(args[0]), pathlib.Path(args[1])
    t = rendered.read_text(encoding="utf-8")
    pres = [a["precheck"] for a in yaml.safe_load(t)["automations"]]
    assert sum(p.count("," + HO) for p in pres) == 10, "ten prechecks do not each gain ,factory:human-owned"
    NH61 = "," + HO + ",factory:needs-human --lock"
    assert sum(p.count(NH61) for p in pres) == 8, "the eight locking prechecks do not each end in ,factory:human-owned,factory:needs-human (#61 AC1)"
    got = t.replace(NH61, "," + HO + " --lock").replace("," + HO, "")
    # #35 (stale locks) adds, on purpose, a head comment paragraph and an eleventh automation, last:
    # the gatekeeper's "Stale locks". Both are taken out, exactly, before comparing.
    assert got.count(STALE_HEAD) == 1, "the #35 head comment paragraph is not there once"
    got = got.replace(STALE_HEAD, "")
    k = got.find(STALE_AUTO)
    assert k > 0 and got[k:].count("\n- bot: ") == 0, "the #35 Stale locks automation is not the last one"
    got = got[:k]
    def split(s):
        ls = s.split("\n"); k = 0
        while k < len(ls) and ls[k].startswith("#"):
            k += 1
        return norm(" ".join(l.lstrip("#") for l in ls[:k])), "\n".join(ls[k:])
    gh, gb = split(got); fh, fb = split(frozen.read_text(encoding="utf-8"))
    assert gh.replace("(not blocked, not human-owned, not waiting for a human)", "(not blocked)") == fh, "the head comment differs from the frozen one by more than the declared wording"
    assert gb.encode("utf-8") == fb.encode("utf-8"), "automations.yaml differs from the frozen copy by more than the declared changes"
elif what == "auto-head":
    # auto-head FROZEN: the head comment is the frozen one with "(not blocked)" → "(not blocked, not
    # human-owned)", which #61 AC5 makes "(not blocked, not human-owned, not waiting for a human)"
    # (the combined text, decision on #61).
    frozen = pathlib.Path(args[0])
    def head(p):
        h = []
        for l in p.read_text(encoding="utf-8").split("\n"):
            if not l.startswith("#"):
                break
            h.append(l.lstrip("#"))
        return norm(" ".join(h))
    fx = head(frozen)
    assert "(not blocked)" in fx
    W = "(not blocked, not human-owned, not waiting for a human)"
    # #35 (stale locks) appends its head comment paragraph, on purpose: it is taken out, exactly.
    h = head(out / "automations.yaml")
    assert h.endswith(" " + norm(STALE_HEAD.replace("# ", ""))), h
    h = h[: -len(" " + norm(STALE_HEAD.replace("# ", "")))]
    assert h == fx.replace("(not blocked)", W), head(out / "automations.yaml")
    assert head(kit / "squad" / "automations.yaml").count(W) == 1, "squad/automations.yaml head comment"
elif what == "doc-reserved":
    doc = ast.get_docstring(ast.parse((kit / "squad" / "forge.py").read_text(encoding="utf-8")))
    paras = [norm(p) for p in re.split(r"\n\s*\n", doc) if HO in p]
    assert paras, f"the docstring never names {HO}"
    p = " ".join(paras)
    must(p, r"(?i)reserved", r"(?i)owner", r"issue-labels", r"--add", r"--remove", r"--lock", who="reserved")
elif what == "doc-free":
    doc = ast.get_docstring(ast.parse((kit / "squad" / "forge.py").read_text(encoding="utf-8")))
    ok = [s for s in sents(doc) if HO in s and "issue-claim" in s and re.search(r"issue-take\b(?!n)", s)
          and "issue-taken" in s and re.search(r"(?i)\bnever\b|\bnot\b", s) and re.search(r"(?i)\bfree\b", s) and "--without" in s]
    assert ok, "no sentence: issue-claim, issue-take and issue-taken never treat an issue carrying it as free, whatever --without says"
elif what == "doc-owner-topic":
    doc = norm(ast.get_docstring(ast.parse((kit / "squad" / "forge.py").read_text(encoding="utf-8"))))
    want = ("The label `owner:topic` is reserved for the owner, who adds it by hand: issue-labels --add and "
            "issue-claim --lock refuse it, in any letter case (a usage error). Removing it is not refused.")
    assert want in doc, "the owner:topic paragraph changed"
elif what == "step0":
    for bot in ROLES:
        if bot == "discovery":
            continue
        s0 = protocol(bot).get(0, "")
        want = F + f"issue-taken -R {repo} --any <your input labels> --without factory:blocked,{HO},factory:needs-human --lock factory:in-progress"
        assert want in s0, f"{bot}: step 0 does not give {want!r}"
elif what == "taken-line":
    # taken-line BOT PRECHECK: the bot's 'The topic taken for you' line holds its precheck as issue-taken.
    bot, pre = args
    want = pre.replace(" issue-take ", " issue-taken ", 1)
    assert " issue-taken " in want and HO in want
    lines = [l for l in own(bot).split("\n") if l.startswith("**The topic taken for you**")]
    assert len(lines) == 1, f"{bot}: {len(lines)} 'The topic taken for you' lines"
    assert f"`{want}`" in lines[0], f"{bot}: {lines[0]!r}"
elif what == "step1":
    want = f"the oldest one with your input label and **without** `factory:in-progress` **or** `factory:blocked` **or** `{HO}`"
    for bot in ROLES:
        assert want in protocol(bot).get(1, ""), f"{bot}: step 1 is {protocol(bot).get(1)!r}"
elif what == "step2":
    for bot in ROLES:
        s2 = protocol(bot).get(2, "")
        assert "issue-claim" in s2, f"{bot}: step 2 has no issue-claim"
        ss = [s for s in sents(s2) if HO in s]
        assert ss, f"{bot}: step 2 never names {HO}"
        t = " ".join(ss)
        must(t, r"(?i)refuse", r"\b4\b", r"(?i)skip", r"(?i)\btaken\b", who=bot)
elif what == "section-place":
    for bot in ROLES:
        _, _, nxt = section(shared(bot), "Topics that wait for other topics")
        assert nxt == "**Topics the owner has taken over**", f"{bot}: the section after 'Topics that wait for other topics' is {nxt!r}"
elif what.startswith("section:"):
    point = what.split(":", 1)[1]
    for bot in ROLES:
        s = owner_section(bot)
        if point == "means":
            must(s, re.escape(f"`{HO}`"), re.escape(owner), r"(?i)out of the squad", r"(?i)for good|never comes back|never come back|permanent", who=bot)
        elif point == "never-taken":
            must(s, r"(?i)never (be )?taken|never take", r"(?i)precheck", r"(?i)step 0", r"(?i)step 1", r"issue-claim", r"(?i)any label|whatever (its )?label|from any", who=bot)
        elif point == "no-action":
            must(s, r"(?i)no action|nothing|never touch|touches it", r"\bPR\b", r"(?i)comment", r"(?i)label", r"(?i)body",
                 r"(?i)commit", r"(?i)push", r"(?i)branch", r"(?i)review", r"(?i)ready", r"(?i)merg", r"(?i)clos",
                 r"Topics that wait for other topics|`factory:blocked`", who=bot)
        elif point == "no-workaround":
            must(s, r"(?i)never add or remove|never (add|remove)|not add or remove", r"(?i)work around", r"(?i)new (topic|issue)",
                 r"(?i)\bPR\b", r"(?i)branch", r"(?i)ask|request", who=bot)
        elif point == "read":
            must(s, r"(?i)read", r"(?i)status", r"(?i)duplicate|link", who=bot)
        elif point == "run-under-way":
            ss = [x for x in sents(s) if "factory:in-progress" in x]
            t = " ".join(ss)
            must(t, re.escape(HO), r"(?i)finish", r"(?i)as usual", r"(?i)comment", r"\bPR\b", r"(?i)hand-over|hand over",
                 r"(?i)escalat", r"(?i)releas", r"(?i)only exception", who=bot)
        else:
            raise SystemExit(f"unknown point {point}")
elif what == "may-do":
    for bot in ROLES:
        _, body, _ = section(shared(bot), "What you may do")
        b = norm(body)
        assert re.search(r"`factory:\*`[^.]*\bexcept\b\W*`factory:human-owned`", b), f"{bot}: {b}"
elif what == "never-do":
    want = f"- Add or remove `{HO}`: only {owner} does, by hand."
    for bot in ROLES:
        _, body, _ = section(shared(bot), "What you never do")
        assert want in body.split("\n"), f"{bot}: no bullet {want!r}"
elif what == "blocked-rule":
    today = ("A topic labelled `factory:blocked` is never taken from an input label (protocol step 1). "
             "Only these actions touch it: the gatekeeper relays a human decision on it; po finishes the intake "
             "that blocked it (the re-check, then the brief and handover if no dependency is open any more); "
             "release and the gatekeeper run the waiting-topics scan on it (comment, ask for a human, remove the "
             "label); " + STALE_SENT.replace("{{owner}}", owner) + " discovery links a feedback issue that duplicates it (the comment on it and the one-line body "
             "link `#<s>`, discovery step 5). These actions are not work on the topic: do them.")
    new = f"None of these actions touches a topic that also carries `{HO}` (see \"Topics the owner has taken over\")."
    for bot in ROLES:
        _, body, _ = section(shared(bot), "Topics that wait for other topics")
        assert today + " " + new in norm(body), f"{bot}: today's paragraph, then the new sentence, not found"
elif what == "scan":
    for bot in ("gatekeeper", "release"):
        t = norm(own(bot))
        old = "keep the open issues labelled `factory:blocked`"
        new = f"keep the open issues labelled `factory:blocked` and not `{HO}`"
        assert t.count(old) >= 1 and t.count(old) == t.count(new), f"{bot}: {t.count(old)} scans, {t.count(new)} skip {HO}"
elif what == "input2":
    o = own("gatekeeper")
    s = norm(o[o.index("**Input 2"):o.index("Before reading anything", o.index("**Input 2"))])
    want = f"Issues labelled `factory:needs-human` **and** `human:go` or `human:no-go`, and not `factory:in-progress` or `{HO}`"
    assert want in s, s
elif what == "discovery":
    o = own("discovery")
    m = re.search(r"(?ms)^5\. (.*?)(?=^\d+\. |^\S|\Z)", o)
    assert m, "no step 5"
    s = norm(m.group(1))
    must(s, re.escape(f"`{HO}`"), r"(?i)only on the feedback issue", r"#<t>", r"(?i)no comment on `#<t>`", r"(?i)no `issue-body`", r"triaged", who="discovery")
    hs = " ".join(x for x in sents(s) if HO in x)
    must(hs, r"#<t>", who="discovery (the sentence naming the label)")
elif what == "discovery-kept":
    o = norm(own("discovery"))
    F2 = F
    for w in ("On each feedback issue you handled, comment with a link to the opportunity, then add `" + args[0] + ":triaged` and remove the lock in one command: `" + F2 + f"issue-labels -R {repo} <n> --remove factory:in-progress --add " + args[0] + ":triaged`.",
              "For a feedback issue `#<s>` that duplicates the opportunity `#<t>`, read the current body (`" + F2 + f"issue-view -R {repo} <t>`).",
              "When the body already links `#<s>`, change nothing. Otherwise write it to a file, append one line with the link `#<s>`, and save it: `" + F2 + f"issue-body -R {repo} <t> --body-file <file>`."):
        assert w in o, f"step 5 lost: {w[:80]}"
elif what == "no-label-cmd":
    files = [out / "FLOW.md", out / "automations.yaml"] + sorted(out.glob("bots/*/SOUL.md"))
    for f in files:
        t = f.read_text(encoding="utf-8")
        for m in re.finditer(r"issue-labels\b[^`\n]*", t):
            assert HO.casefold() not in m.group(0).casefold(), f"{f}: {m.group(0)}"
        for m in re.finditer(r"--(add|remove|lock)[ =]([^\s`'\"]+)", t):
            assert HO.casefold() not in m.group(2).casefold(), f"{f}: --{m.group(1)} {m.group(2)}"
elif what == "issues-only":
    import yaml
    for a in yaml.safe_load((out / "automations.yaml").read_text(encoding="utf-8"))["automations"]:
        p = a["precheck"]
        verbs = re.findall(r"forge\.py (\S+)", p)
        if a["name"] == "Stale locks" and a["bot"].endswith("gatekeeper"):
            # #35 (stale locks): its gatekeeper precheck reads with issue-stale, on purpose.
            assert verbs == ["issue-stale"], (a["name"], verbs)
        else:
            assert verbs and all(v in ("issue-next", "issue-count", "issue-take") for v in verbs), (a["name"], verbs)
        assert not re.search(r"\bcr-|\bgh pr\b|\bgh\b", p.replace("forge.py", "")), (a["name"], p)
elif what == "foreman":
    fx = pathlib.Path(args[0]).read_text(encoding="utf-8")
    got = soul("foreman").replace(str(out), "@OUT@")
    assert got == fx, "the foreman's SOUL differs from the frozen copy"
elif what == "flow":
    t = (out / "FLOW.md").read_text(encoding="utf-8")
    m6 = re.search(r"(?m)^6\. ", t); m7 = re.search(r"(?ms)^7\. (.*?)(?=^\d+\. |^\s*$|^#|\Z)", t)
    assert m6 and m7 and m6.start() < m7.start(), "no rule 7 after rule 6"
    want = (f"**The owner may take a topic out of the squad**: with `{HO}`, added and removed by the owner only, "
            "no bot takes or touches the topic again; the owner finishes it outside the squad, on a branch outside `factory/*`.")
    assert norm(m7.group(1)) == want, norm(m7.group(1))
elif what.startswith("how"):
    t = (kit / "docs" / "how-it-works.md").read_text(encoding="utf-8")
    heads = re.findall(r"(?m)^## (.+)$", t)
    assert "Taking a topic over" in heads, "no '## Taking a topic over'"
    i = heads.index("Taking a topic over")
    if what == "how-place":
        assert "Topics that depend on other topics" in heads[:i] and "The guardrails" in heads[i + 1:], heads
        sys.exit(0)
    body = norm(re.split(r"(?m)^## ", t)[i + 1].split("\n", 1)[1])
    point = what.split(":", 1)[1]
    if point == "add":
        must(body, re.escape(f"`{HO}`"), r"(?i)stalled", r"(?i)yourself|by hand", r"(?i)no bot adds or removes|no bot (ever )?(adds|removes)", who=point)
    elif point == "hands-off":
        must(body, r"(?i)no bot takes", r"(?i)acts? on|touch", r"\bPR\b", r"(?i)status", r"(?i)foreman", r"(?i)board", who=point)
    elif point == "wait":
        must(body, r"`factory:in-progress`", r"(?i)finish", r"(?i)\bwait\b", who=point)
    elif point == "branch":
        must(body, r"`factory/\*`", r"(?i)branch of your own|your own branch", r"factory/<n>-<slug>", r"factory-guard",
             r"(?i)your own PR", r"(?i)close the squad's PR", who=point)
    elif point == "no-hand-back":
        must(body, r"(?i)never comes back", r"(?i)close it", r"(?i)feedback issues", r"(?i)does not hand it back",
             r"(?i)take it again", who=point)
    else:
        raise SystemExit(f"unknown point {point}")
elif what == "guard":
    t = (kit / "docs" / "configuration.md").read_text(encoding="utf-8")
    sec = re.split(r"(?m)^## ", t)
    g = next((s for s in sec if s.startswith("The guard\n")), None)
    assert g, "no '## The guard'"
    anchor = "On every other branch, commits without a trailer are ignored: your own PRs are never blocked."
    g = norm(g)
    assert anchor in g, "the anchor sentence is gone"
    after = g.split(anchor, 1)[1]
    after = after.split("A merge commit is checked", 1)[0]
    must(after, re.escape(f"`{HO}`"), r"(?i)taken over|take over", r"how-it-works\.md#taking-a-topic-over", r"(?i)finish", who="guard")
else:
    raise SystemExit(f"unknown {what}")
PY
ho_t() { python3 "$HO_D/t.py" "$1" "$HO_OUT" "$HO_REPO" "$HO_OWNER" "$KIT" "${@:2}"; }

check "#71 AC1 — the example profile renders (--clone /clone --kit /kit) with no Traceback, for the checks below" "[ -s '$HO_OUT/automations.yaml' ] && ! grep -q Traceback '$HO_D/render.out'"

# --- AC1: the label ---------------------------------------------------------------------------
check "#71 AC1 — squad/labels.yaml: factory:human-owned declared once (1d1d1d, 'Taken over by the owner: no bot touches it again'), on the line right after factory:blocked, aligned as the other entries; every other line as in the frozen copy" \
  "ho_t label '$KIT/squad/labels.yaml' '$HO_FX/labels.squad.before-71.yaml'"
check "#71 AC1 — the rendered labels.yaml: the same entry, once, right after factory:blocked; every other line as in the frozen copy of today's render" \
  "ho_t label '$HO_OUT/labels.yaml' '$HO_FX/labels.render.before-71.yaml'"
check "#71 AC1 — the rendered labels.yaml parses with the entry {name, color, description} and its description is at most 100 characters" \
  "python3 -c 'import yaml,sys; l=yaml.safe_load(open(sys.argv[1]))[\"labels\"]; e={\"name\": \"factory:human-owned\", \"color\": \"1d1d1d\", \"description\": \"Taken over by the owner: no bot touches it again\"}; assert e in l and len(e[\"description\"]) <= 100' '$HO_OUT/labels.yaml'"

# --- AC2, AC3: the prechecks ------------------------------------------------------------------
HO_TAKERS=("Qualify new topics|factory:intake" "Write or fix specs|factory:spec-changes,factory:ready-for-spec"
  "Review specs|factory:spec-review" "Checkpoints|factory:gate" "Write acceptance tests|factory:ready-for-tests"
  "Implement|$RFD" "Code review|factory:in-review" "Ship|factory:ready-to-release")
check "#71 AC2 — Triage feedback (discovery): the precheck is exactly 'python3 <home>/forge.py issue-next -R <repo> --with $HO_SUP --without $HO_SUP:triaged,factory:blocked,factory:human-owned | grep -q .'" \
  "[ \"\$(ho_precheck 'Triage feedback')\" = \"$HO_F issue-next -R $HO_REPO --with $HO_SUP --without $HO_SUP:triaged,$BL,$HO | grep -q .\" ]"
for t in "${HO_TAKERS[@]}"; do
  name="${t%%|*}"; labs="${t#*|}"
  # #71 AC2 with #61 AC1, combined (decision on #61): factory:needs-human closes the list.
  check "#71 AC2 — $name: the precheck is exactly 'python3 <home>/forge.py issue-take -R <repo> --any $labs --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress' (#61)" \
    "[ \"\$(ho_precheck '$name')\" = '$HO_F issue-take -R $HO_REPO --any $labs --without $BL,$HO,factory:needs-human --lock $IP' ]"
done
check "#71 AC3 — Relay human decisions: the precheck is exactly 'python3 <home>/forge.py issue-count -R <repo> --with factory:needs-human --any human:go,human:no-go --without factory:in-progress,factory:human-owned | grep -qv '^0\$'' (no factory:blocked)" \
  "[ \"\$(ho_precheck 'Relay human decisions')\" = \"$HO_F issue-count -R $HO_REPO --with factory:needs-human --any human:go,human:no-go --without $IP,$HO | grep -qv '^0\\\$'\" ]"

# --- AC4: nothing else in the automations changes ---------------------------------------------
check "#71 AC4 — the frozen copy of today's rendered automations.yaml is committed (tests/fixtures/human-owned/automations.before-71.yaml)" \
  "[ -s '$HO_FX/automations.before-71.yaml' ] && grep -q '@OUT@/forge.py' '$HO_FX/automations.before-71.yaml'"
check "#71 AC4 — the rendered automations.yaml: ten prechecks gain ',factory:human-owned' and the eight locking ones ',factory:needs-human' (#61); with them removed and '(not blocked, not human-owned, not waiting for a human)' put back to '(not blocked)', it is the frozen copy (the head comment word for word, the rest byte for byte)" \
  "ho_t auto-same '$HO_FX/automations.before-71.yaml' '$HO_D/ac4/@OUT@/automations.yaml'"
check "#71 AC4 — the head comment is the frozen one with '(not blocked)' become '(not blocked, not human-owned, not waiting for a human)' (Technical impact, #61 AC5), in the render and in squad/automations.yaml" \
  "ho_t auto-head '$HO_FX/automations.before-71.yaml'"

# --- AC5: the prechecks skip a human-owned topic ----------------------------------------------
k=0
for t in "${HO_TAKERS[@]}"; do
  k=$((k + 1)); name="${t%%|*}"; labs="${t#*|}"; L="${labs%%,*}"; c="a5-$k"
  ho_case "$c-a"; ho_issue "$c-a" 3 OPEN "$L" "$HO"; ho_queue "$c-a" '{"x": [1]}'; cp "$(ho_d "$c-a")/home/taken.json" "$(ho_d "$c-a")/q0"
  ho_pre "$c-a" r "$name"
  check "#71 AC5 (a) — $name: #3 with $L and factory:human-owned → exit 4, no issue edit, taken.json unchanged" \
    "ho_rc $c-a r 4 && ho_noedit $c-a r && cmp -s '$(ho_d "$c-a")/q0' '$(ho_d "$c-a")/home/taken.json'"
  ho_case "$c-b"; ho_issue "$c-b" 3 OPEN "$L" "$HO" "$BL"; ho_pre "$c-b" r "$name"
  check "#71 AC5 (b) — $name: #3 with $L, factory:human-owned and factory:blocked → exit 4, no issue edit" \
    "ho_rc $c-b r 4 && ho_noedit $c-b r"
  ho_case "$c-c"; ho_issue "$c-c" 3 OPEN "$L" "$HO"; ho_issue "$c-c" 5 OPEN "$L"; ho_pre "$c-c" r "$name"
  check "#71 AC5 (c) — $name: #3 with $L and factory:human-owned, #5 with $L only → exit 0, stdout 'claimed #5', the only edit adds factory:in-progress to #5" \
    "ho_rc $c-c r 0 && ho_out $c-c r 'claimed #5' && ho_edits_are $c-c r 'issue edit 5 -R $HO_REPO --add-label $IP'"
  ho_case "$c-d"; ho_issue "$c-d" 3 OPEN "$L" "$HO" "$IP"; ho_pre "$c-d" r "$name"
  check "#71 AC5 (d) — $name: #3 with $L, factory:human-owned and factory:in-progress → exit 4, no issue edit" \
    "ho_rc $c-d r 4 && ho_noedit $c-d r"
done
ho_case a5disc; ho_pre a5disc r 'Triage feedback'
check "#71 AC5 — Triage feedback: the logged gh issue list holds '--search label:$HO_SUP -label:$HO_SUP:triaged,factory:blocked,factory:human-owned --json number -q .[0].number'" \
  "grep '^issue list ' '$(ho_d a5disc)/r.log' | grep -qF -- '--search label:$HO_SUP -label:$HO_SUP:triaged,$BL,$HO --json number -q .[0].number'"
ho_case a5relay; ho_pre a5relay r 'Relay human decisions'
check "#71 AC5 — Relay human decisions: the logged gh issue list holds '--label factory:needs-human' and a -q text with 'select(any(.labels[]; .name == \"factory:in-progress\" or .name == \"factory:human-owned\") | not)'" \
  "grep '^issue list ' '$(ho_d a5relay)/r.log' | grep -F -- '--label factory:needs-human' | grep -qF -- 'select(any(.labels[]; .name == \"$IP\" or .name == \"$HO\") | not)'"

# --- AC6: issue-claim refuses a human-owned issue ---------------------------------------------
ho_a6() { # case, labels of #7 (open), then -- and the issue-claim options
  local c="$1"; shift
  local labels=(); while [ "$1" != -- ]; do labels+=("$1"); shift; done; shift
  ho_case "$c"; ho_issue "$c" 7 OPEN "${labels[@]}"; ho "$c" r issue-claim -R o/r 7 "$@"
}
ho_a6ok() { ho_rc "$1" r 4 && ho_errx "$1" r "forge: issue-claim: #7 is not free (has $HO)" && ho_noout "$1" r && ho_noedit "$1" r; }
HO_NOTFREE="exit 4, stderr exactly 'forge: issue-claim: #7 is not free (has factory:human-owned)', empty stdout, no edit"
ho_a6 a6gen factory:gate "$HO" -- --with factory:gate --lock "$IP"
check "#71 AC6 — issue-claim -R o/r 7 --with <L> --lock factory:in-progress, no --without, #7 with <L> (factory:gate) and factory:human-owned: $HO_NOTFREE" "ho_a6ok a6gen"
ho_a6 a6rfd "$RFD" "$HO" -- --with "$RFD" --lock "$IP"
check "#71 AC6 — the same with <L> = factory:ready-for-dev (protocol step 2): $HO_NOTFREE" "ho_a6ok a6rfd"
ho_a6 a6relay factory:needs-human human:go "$HO" -- --with factory:needs-human --any human:go,human:no-go --lock "$IP"
check "#71 AC6 — the relay's claim (--with factory:needs-human --any human:go,human:no-go) on #7 with factory:needs-human, human:go and factory:human-owned: $HO_NOTFREE" "ho_a6ok a6relay"
ho_a6 a6disc "$HO_SUP" "$HO" -- --with "$HO_SUP" --without "$HO_SUP:triaged" --lock "$IP"
check "#71 AC6 — discovery's claim (--with $HO_SUP --without $HO_SUP:triaged) on #7 with $HO_SUP and factory:human-owned: $HO_NOTFREE" "ho_a6ok a6disc"
ho_a6 a6bl "$RFD" "$HO" "$BL" -- --with "$RFD" --lock "$IP"
check "#71 AC6 — #7 also carries factory:blocked (no --without): the reason is still 'has factory:human-owned'" "ho_a6ok a6bl"
ho_a6 a6blw "$RFD" "$HO" "$BL" -- --with "$RFD" --without "$BL" --lock "$IP"
check "#71 AC6 — #7 also carries factory:blocked, --without factory:blocked: the reason is still 'has factory:human-owned' (checked before every reason but closed)" "ho_a6ok a6blw"
ho_a6 a6ip "$RFD" "$HO" "$IP" -- --with "$RFD" --lock "$IP"
check "#71 AC6 — #7 also carries factory:in-progress: the reason is still 'has factory:human-owned' (not 'locked by')" "ho_a6ok a6ip"
ho_a6 a6miss "$HO" -- --with "$RFD" --lock "$IP"
check "#71 AC6 — #7 carries factory:human-owned but not <L>: the reason is 'has factory:human-owned' (before 'missing <L>')" "ho_a6ok a6miss"
ho_a6 a6wo "$RFD" "$HO" -- --with "$RFD" --without "$BL,$HO" --lock "$IP"
check "#71 AC6 — --without also lists factory:human-owned: the same stderr" "ho_a6ok a6wo"
ho_case a6closed; ho_issue a6closed 7 CLOSED "$RFD" "$HO"; ho a6closed r issue-claim -R o/r 7 --with "$RFD" --lock "$IP"
check "#71 AC6 — a closed #7 with factory:human-owned still gives '(closed)': exit 4, no edit" \
  "ho_rc a6closed r 4 && ho_errx a6closed r 'forge: issue-claim: #7 is not free (closed)' && ho_noedit a6closed r"
ho_case a6free; ho_issue a6free 7 OPEN "$RFD"; ho a6free r issue-claim -R o/r 7 --with "$RFD" --lock "$IP"
check "#71 AC6 — an open #7 with <L> and no factory:human-owned is claimed as today: exit 0, 'claimed #7', one edit adding factory:in-progress" \
  "ho_rc a6free r 0 && ho_out a6free r 'claimed #7' && ho_edits_are a6free r 'issue edit 7 -R o/r --add-label $IP'"

# --- AC7: issue-take never locks a human-owned issue ------------------------------------------
ho_case a7; ho_issue a7 3 OPEN "$RFD" "$HO"; ho_issue a7 5 OPEN "$RFD"
ho a7 r issue-take -R o/r --any "$RFD" --lock "$IP"
check "#71 AC7 — issue-take --any factory:ready-for-dev --lock factory:in-progress (no --without), #3 human-owned and #5 free: exit 0, 'claimed #5', adds factory:in-progress to #5 only, taken.json {\"factory:ready-for-dev\": [5]}" \
  "ho_rc a7 r 0 && ho_out a7 r 'claimed #5' && ho_edits_are a7 r 'issue edit 5 -R o/r --add-label $IP' && ho_q a7 '{\"$RFD\": [5]}'"
ho_case a7b; ho_issue a7b 3 OPEN "$RFD" "$HO"; ho a7b r issue-take -R o/r --any "$RFD" --lock "$IP"
check "#71 AC7 — the same with #3 alone: exit 4, no issue edit" "ho_rc a7b r 4 && ho_noedit a7b r"

# --- AC8: issue-taken drops a topic taken over after its precheck -----------------------------
ho_a8() { # case, queue, then issue-taken's extra options
  local c="$1" q="$2"; shift 2
  ho_case "$c"; ho_issue "$c" 7 OPEN "$RFD" "$IP" "$HO"; ho_issue "$c" 5 OPEN "$RFD" "$IP"; ho_queue "$c" "$q"
  ho "$c" r issue-taken -R o/r --any "$RFD" "$@" --lock "$IP"
}
ho_a8one() { ho_rc "$1" r 4 && ho_noout "$1" r && ho_log "$1" r 'issue view 7 -R o/r --json state,labels' "issue edit 7 -R o/r --remove-label $IP" && ho_labels "$1" 7 "$RFD" "$HO" && ho_q "$1" "{\"$RFD\": []}"; }
ho_a8 a8w '{"factory:ready-for-dev": [7]}' --without "$BL,$HO"
check "#71 AC8 — taken.json [7], #7 now with factory:ready-for-dev, factory:in-progress and factory:human-owned, --without factory:blocked,factory:human-owned: releases factory:in-progress (the release call of a topic blocked after its take, no other label change), drops 7, nothing on stdout, exit 4" \
  "ho_a8one a8w"
ho_a8 a8n '{"factory:ready-for-dev": [7]}'
check "#71 AC8 — the same with --without omitted" "ho_a8one a8n"
ho_a8 a8two '{"factory:ready-for-dev": [5, 7]}' --without "$BL,$HO"
check "#71 AC8 — taken.json [5, 7], #5 still its own: releases #7, then prints '#5 factory:ready-for-dev' and exits 0" \
  "ho_rc a8two r 0 && ho_out a8two r '#5 $RFD' && ho_edits_are a8two r 'issue edit 7 -R o/r --remove-label $IP' && ho_labels a8two 7 '$RFD' '$HO' && ho_labels a8two 5 '$RFD' '$IP' && ho_q a8two '{\"$RFD\": []}'"
ho_a8 a8twon '{"factory:ready-for-dev": [5, 7]}'
check "#71 AC8 — the same with --without omitted: releases #7, prints '#5 factory:ready-for-dev', exit 0" \
  "ho_rc a8twon r 0 && ho_out a8twon r '#5 $RFD' && ho_edits_are a8twon r 'issue edit 7 -R o/r --remove-label $IP'"

# --- AC9: only the owner adds or removes the label --------------------------------------------
# Each refusal in its own case: a call that is not refused (today) must not change the next one's state.
ho_a9() { local c="a9-$1"; shift; ho_case "$c"; ho_issue "$c" 7 OPEN "$RFD" "$HO" "$IP"; ho_queue "$c" '{"factory:ready-for-dev": [7]}'; ho "$c" r "$@"; }
ho_a9 1 issue-labels -R o/r 7 --add "$HO"
ho_a9 2 issue-labels -R o/r 7 --add "$RFD,Factory:Human-Owned"
ho_a9 3 issue-labels -R o/r 7 --remove "$HO"
ho_a9 4 issue-labels -R o/r 7 --remove "$IP,FACTORY:HUMAN-OWNED" --add factory:in-review
ho_a9 5 issue-claim -R o/r 7 --with "$RFD" --lock "$HO"
ho_a9 6 issue-take -R o/r --any "$RFD" --lock "$HO"
ho_a9 7 issue-taken -R o/r --any "$RFD" --lock "$HO"
check "#71 AC9 — issue-labels -R o/r 7 --add factory:human-owned: exit 2, no gh call, stderr names factory:human-owned and 'reserved'" "ho_reserved a9-1 r"
check "#71 AC9 — issue-labels -R o/r 7 --add factory:ready-for-dev,Factory:Human-Owned: exit 2, no gh call, stderr names factory:human-owned and 'reserved'" "ho_reserved a9-2 r"
check "#71 AC9 — issue-labels -R o/r 7 --remove factory:human-owned: exit 2, no gh call, stderr names factory:human-owned and 'reserved'" "ho_reserved a9-3 r"
check "#71 AC9 — issue-labels -R o/r 7 --remove factory:in-progress,FACTORY:HUMAN-OWNED --add factory:in-review: exit 2, no gh call, stderr names factory:human-owned and 'reserved'" "ho_reserved a9-4 r"
check "#71 AC9 — issue-claim -R o/r 7 --with factory:ready-for-dev --lock factory:human-owned: exit 2, no gh call, stderr names factory:human-owned and 'reserved'" "ho_reserved a9-5 r"
check "#71 AC9 — issue-take -R o/r --any factory:ready-for-dev --lock factory:human-owned: exit 2, no gh call, stderr names factory:human-owned and 'reserved'" "ho_reserved a9-6 r"
check "#71 AC9 — issue-taken -R o/r --any factory:ready-for-dev --lock factory:human-owned: exit 2, no gh call, stderr names factory:human-owned and 'reserved'" "ho_reserved a9-7 r"
ho_case a9-8; ho_issue a9-8 7 OPEN "$RFD" "$IP" "$HO"; ho a9-8 r issue-labels -R o/r 7 --remove "$RFD,$IP" --add factory:in-review
check "#71 AC9 — issue-labels -R o/r 7 --remove factory:ready-for-dev,factory:in-progress --add factory:in-review on an issue with factory:human-owned is not refused: exit 0, one edit call" \
  "ho_rc a9-8 r 0 && ho_log a9-8 r 'issue edit 7 -R o/r --remove-label $RFD,$IP --add-label factory:in-review'"
ho_case a9ot; ho a9ot r issue-labels -R o/r 7 --add owner:topic
check "#71 AC9 — the owner:topic refusal and its message are unchanged (exit 2, no gh call, today's message)" \
  "ho_rc a9ot r 2 && ho_nocall a9ot r && grep -qxF \"forge: issue-labels: the label 'owner:topic' (owner:topic) is reserved for the owner, who adds it by hand\" '$(ho_d a9ot)/r.err'"

# --- AC10: documented in the helper -----------------------------------------------------------
check "#71 AC10 — forge.py's usage header: factory:human-owned is reserved for the owner; issue-labels --add and --remove and the --lock of the lock verbs refuse it" "ho_t doc-reserved"
check "#71 AC10 — forge.py's usage header: issue-claim, issue-take and issue-taken never treat an issue carrying factory:human-owned as free, whatever --without says" "ho_t doc-free"
check "#71 AC10 — forge.py's usage header: the owner:topic paragraph is unchanged" "ho_t doc-owner-topic"

# --- AC11-AC16: the shared rules (every role SOUL) --------------------------------------------
check "#71 AC11 — step 0 of every role SOUL but discovery's gives 'python3 <home>/forge.py issue-taken -R <repo> --any <your input labels> --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress' (#61)" "ho_t step0"
HO_BOTS=("po|Qualify new topics" "spec|Write or fix specs" "spec-review|Review specs" "gatekeeper|Checkpoints"
  "tests|Write acceptance tests" "dev|Implement" "review|Code review" "release|Ship")
for b in "${HO_BOTS[@]}"; do
  bot="${b%%|*}"; name="${b#*|}"
  check "#71 AC11 — $bot: 'The topic taken for you' line is exactly its precheck ($name) with issue-take replaced by issue-taken" \
    "ho_t taken-line '$bot' \"\$(ho_precheck '$name')\""
done
check "#71 AC12 — step 1 of every role SOUL: 'the oldest one with your input label and **without** \`factory:in-progress\` **or** \`factory:blocked\` **or** \`factory:human-owned\`'" "ho_t step1"
check "#71 AC13 — step 2 of every role SOUL: issue-claim refuses an issue carrying factory:human-owned (exit 4); such an issue is skipped like a taken one" "ho_t step2"
check "#71 AC14 — every role SOUL: the section '**Topics the owner has taken over**' comes right after 'Topics that wait for other topics'" "ho_t section-place"
check "#71 AC14 — the section: factory:human-owned means $HO_OWNER has taken the topic out of the squad, for good" "ho_t section:means"
check "#71 AC14 — the section: such a topic is never taken, from any label (precheck, step 0, step 1, issue-claim)" "ho_t section:never-taken"
check "#71 AC14 — the section: no action touches it or its PR (comment, label, body, commit, push, branch; PR comment, review, change, ready, merge, close), including the blocked-topic actions" "ho_t section:no-action"
check "#71 AC14 — the section: you never add or remove factory:human-owned and never work around it (no new topic or PR, no work on its branch, no request to $HO_OWNER to remove it)" "ho_t section:no-workaround"
check "#71 AC14 — the section: reading it is allowed (a status report, a duplicate or link check)" "ho_t section:read"
check "#71 AC14 — the section: a run that already held factory:in-progress finishes its step as usual and releases its lock, the only exception" "ho_t section:run-under-way"
check "#71 AC15 — \"What you may do\" of every role SOUL: the factory:* labels except factory:human-owned" "ho_t may-do"
check "#71 AC15 — \"What you never do\" of every role SOUL holds the bullet '- Add or remove \`factory:human-owned\`: only $HO_OWNER does, by hand.'" "ho_t never-do"
check "#71 AC16 — \"Topics that wait for other topics\": today's paragraph word for word, then 'None of these actions touches a topic that also carries \`factory:human-owned\` (see \"Topics the owner has taken over\").'" "ho_t blocked-rule"

# --- AC17-AC23: the bots' own rules -----------------------------------------------------------
check "#71 AC17 — gatekeeper and release: step 1 of each waiting-topics scan keeps 'the open issues labelled \`factory:blocked\` and not \`factory:human-owned\`'" "ho_t scan"
check "#71 AC18 — gatekeeper Input 2: 'factory:needs-human **and** human:go or human:no-go, and not factory:in-progress or factory:human-owned'" "ho_t input2"
check "#71 AC19 — every role SOUL: the shared rules let a run that already held factory:in-progress finish its step (comments, PR work, hand-over or escalation) and release its lock, the only exception" "ho_t section:run-under-way"
ho_case a19; ho_issue a19 7 OPEN "$RFD" "$IP" "$HO"
ho a19 hand issue-labels -R o/r 7 --remove "$RFD,$IP" --add factory:in-review
cp "$(ho_d a19)/issues.json" "$(ho_d a19)/after-hand.json"; ho_sync a19; ho_pre a19 next 'Code review'
check "#71 AC19 — #7 with factory:ready-for-dev, factory:in-progress and factory:human-owned: the dev run's hand-over (issue-labels --remove factory:ready-for-dev,factory:in-progress --add factory:in-review) exits 0" \
  "ho_rc a19 hand 0 && python3 '$HO_D/st.py' labels '$(ho_d a19)/after-hand.json' 7 factory:in-review '$HO'"
check "#71 AC19 — … then the Code review precheck on #7 alone (factory:in-review, factory:human-owned) exits 4 with no issue edit" \
  "ho_rc a19 next 4 && ho_noedit a19 next"
check "#71 AC20 — discovery step 5: when the duplicated opportunity #<t> carries factory:human-owned, comment only on the feedback issue (link #<t>), add triaged, no comment on #<t>, no issue-body edit of #<t>" "ho_t discovery"
check "#71 AC20 — discovery step 5: its other cases are unchanged (the hand-over, the body read and the one-line link)" "ho_t discovery-kept '$HO_SUP'"
check "#71 AC21 — no forge.py issue-labels command and no --add, --remove or --lock value in the rendered SOULs, automations.yaml and FLOW.md names factory:human-owned" "ho_t no-label-cmd"
check "#71 AC21 — control: the render names factory:human-owned somewhere (in --without lists and prose)" "grep -rqF -- '$HO' '$HO_OUT/automations.yaml' '$HO_OUT/bots'"
check "#71 AC22 — every precheck calls only forge.py issue-next, issue-count or issue-take (no cr-* verb, no gh pr)" "ho_t issues-only"
check "#71 AC23 — the rendered foreman SOUL is byte-identical to tests/fixtures/render.before-54/bots/foreman/SOUL.md" "ho_t foreman '$HO_FX54/bots/foreman/SOUL.md'"

# --- AC24-AC26: flow and docs -----------------------------------------------------------------
check "#71 AC24 — FLOW.md, 'The rules of the game': rule 7, after rule 6, 'The owner may take a topic out of the squad' with factory:human-owned, as the spec words it" "ho_t flow"
check "#71 AC25 — docs/how-it-works.md: '## Taking a topic over' after 'Topics that depend on other topics' and before 'The guardrails'" "ho_t how-place"
check "#71 AC25 — the section: add factory:human-owned to a stalled topic yourself; no bot adds or removes it" "ho_t how:add"
check "#71 AC25 — the section: no bot takes the topic or acts on it or its PR; status reports (foreman, squad board) may still show it" "ho_t how:hands-off"
check "#71 AC25 — the section: a bot already working on it (factory:in-progress) finishes first; wait for that label to go" "ho_t how:wait"
check "#71 AC25 — the section: finish on a branch of your own outside factory/* (may start from factory/<n>-<slug>), where factory-guard does not check roles; your own PR; close the squad's PR yourself" "ho_t how:branch"
check "#71 AC25 — the section: the topic never comes back; close it and its feedback issues yourself; removing the label does not hand it back, the bots may take it again" "ho_t how:no-hand-back"
check "#71 AC26 — docs/configuration.md 'The guard': after 'On every other branch, commits without a trailer are ignored…', this is where you finish a topic you have taken over (factory:human-owned), linking how-it-works.md#taking-a-topic-over" "ho_t guard"
