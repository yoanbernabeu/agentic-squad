# Acceptance tests for #31: close feedback issues after a No-go, and when discovery cannot
# confirm them. Sourced by tests/test.sh, which provides KIT, TMP, check/ok/ko, the rendered
# example in $TMP/out, and (from the AC17/AC18 section of #25) points() and $C/scan.py.
# Spec: specs/31-close-unresolved-feedback.md.

echo "Close unresolved feedback (#31)"
CF="$TMP/cf"; mkdir -p "$CF"
CF_OUT="$TMP/out"
CF_REPO=yoanbernabeu/la-douloureuse

# cf.py <check> <file>: one assertion per check name, on a rendered SOUL or a committed doc.
# Every extracted block (bullet, step, paragraph) has its whitespace collapsed to one space, so a
# sentence wrapped over several lines reads as one line.
cat > "$CF/cf.py" <<'PY'
import re, sys
what, path, H = sys.argv[1], sys.argv[2], sys.argv[3]
REPO = "yoanbernabeu/la-douloureuse"
F = f"python3 {H}/forge.py "
LOOKUP = f"{F}issue-list -R {REPO}"
CLOSE_T = f"{F}issue-close -R {REPO} <t> --reason "
URL = f"https://github.com/{REPO}/issues/<s>"
text = open(path, encoding="utf-8").read()
lines = text.split("\n")

def norm(s):
    return " ".join(s.split())

def item(pred):
    """A list item: the first line matching pred, plus every following line that is indented
    (its continuation and any sub-list directly under it)."""
    for i, l in enumerate(lines):
        if pred(l):
            out = [l]
            for m in lines[i + 1:]:
                if m.strip() and m[0] in " \t":
                    out.append(m)
                else:
                    break
            return norm("\n".join(out))
    raise AssertionError("item not found")

def para(phrase):
    """The paragraph (block of non-blank lines) that contains phrase."""
    for p in re.split(r"\n\s*\n", text):
        if phrase in norm(p):
            return norm(p)
    raise AssertionError(f"paragraph with {phrase!r} not found")

def has(block, *words, ci=False):
    b = block.lower() if ci else block
    for w in words:
        assert (w.lower() if ci else w) in b, f"missing {w!r} in: {block}"

def no_go():
    return item(lambda l: l.startswith("- `human:no-go`"))

def ship():
    return item(lambda l: re.match(r"^\d+\. \*\*Close the loop\*\*", l))

def link_rule(b):
    # Criteria 2 and 5: the shared link rule, the lookup command and the order close → lookup.
    has(b, "no other open topic", "not preceded", ci=True)
    has(b, LOOKUP, "factory:", "#<s>", URL)
    rest = b.replace(LOOKUP, " ")
    has(rest, "body", "not its comments", ci=True)
    assert CLOSE_T in b, "no topic close"
    assert b.index(CLOSE_T) < b.index(LOOKUP), "lookup before the topic's close"

NP = "--reason not-planned"

if what == "ac1":
    b = no_go()
    assert CLOSE_T + "not-planned" in b, "topic close gone"
    has(b, "PR")
    assert re.search(r"close[^.]*linked PR|linked PR[^.]*close", b, re.I), "linked PR not closed"
    has(b, "`support`")
    n = b.count(NP)
    if n < 2:
        assert n == 1, "no --reason not-planned"
        sent = [s for s in re.split(r"(?<=[.!?])\s+", b) if NP in s][0]
        assert "`support`" in sent or "feedback" in sent.lower(), "not planned not applied to feedback issues"
elif what == "ac2":
    b = no_go()
    link_rule(b)
    has(b, "no comment", "no label change", ci=True)
elif what == "ac2-order":
    b = no_go()
    assert LOOKUP in b and CLOSE_T in b
    assert b.index(CLOSE_T) < b.index(LOOKUP), "lookup before the topic's close"
elif what == "ac3":
    b = no_go()
    has(b, "#<t>", "why", "friendly", "Yoan")
    has(b, "will not be done", "trusted", ci=True)
elif what == "ac4-go":
    b = item(lambda l: l.startswith("- `human:go`"))
    has(b, "<!-- factory:next=... -->", "last escalation")
elif what == "ac5":
    b = ship()
    has(b, "Shipped in vX.Y.Z", "friendly", "each", "`support`", "--reason completed", "factory:released")
    link_rule(b)
    has(b, "in progress", ci=True)
elif what == "ac5-order":
    b = ship()
    assert LOOKUP in b and CLOSE_T in b
    assert b.index(CLOSE_T) < b.index(LOOKUP), "lookup before the topic's close"
elif what == "ac6":
    p = para("cannot understand or confirm")
    close = f"{F}issue-close -R {REPO} <n> {NP}"
    has(p, "support:triaged", close)
    c = p.lower().index("comment")
    assert c < p.index("support:triaged") < p.index(close), "order is not comment, label, close"
elif what == "ac7":
    p = para("cannot understand or confirm")
    has(p, "open a new issue", ci=True)
    has(p, "#<n>", "steps", "version", "expected")
    low = text.lower()
    assert "reopen" not in low and "re-open" not in low, "says reopen"
elif what == "ac8":
    CL = f"{F}issue-close"
    assert text.count(CL) == 1, f"issue-close appears {text.count(CL)} times"
    assert CL in para("cannot understand or confirm"), "the close is not in the not-confirmed paragraph"
    b = item(lambda l: l.startswith("5. "))
    has(b, "a link to the opportunity", "support:triaged", "duplicates an existing opportunity", "comment")
elif what == "ac9":
    b = item(lambda l: l.startswith("5. "))
    has(b, f"{F}issue-body -R {REPO} <t> --body-file <file>", "--body-file", "unchanged", "already", "#<s>", "#<t>")
    assert f"{F}issue-view -R {REPO} <t>" in b, "no issue-view <t>"
    assert "--title" not in b and "--remove-label" not in b, "edits more than the body"
elif what == "ac10":
    b = item(lambda l: l.startswith("- **No-go:**"))
    has(b, "not planned", "linked PR", "feedback", "message")
    low = b.lower()
    assert "unless another open topic links them" in low or "no other open topic" in low, "no open-topic rule"
elif what == "ac11":
    b = item(lambda l: l.startswith("6. "))
    has(b, "Closes the loop", "short, friendly message", "each feedback issue")
    low = b.lower()
    assert "no other open topic" in low or "another open topic" in low, "no open-topic rule"
elif what == "ac12":
    p = para("cannot understand or confirm")
    has(p, "not planned", "why", "steps", "version", "expected")
    has(p, "open a new issue", ci=True)
    low = text.lower()
    assert "reopen" not in low and "re-open" not in low, "says reopen"
elif what == "ac12-dup":
    b = item(lambda l: l.startswith("5. "))
    has(b, "Comments on each feedback issue")
    sent = [s for s in re.split(r"(?<=[.!?])\s+", b) if "duplicate" in s]
    assert sent, "no duplicate sentence"
    has(sent[0], "duplicate", "body", "comment", "existing topic")
else:
    raise SystemExit(f"unknown check {what}")
PY
cf() { python3 "$CF/cf.py" "$1" "$2" "$CF_OUT"; }
GK="$CF_OUT/bots/gatekeeper/SOUL.md"
RL="$CF_OUT/bots/release/SOUL.md"
DS="$CF_OUT/bots/discovery/SOUL.md"

# --- Gatekeeper: No-go -------------------------------------------------------------------------
check "#31 AC1 — gatekeeper No-go still closes the topic and its PR, and closes the topic's support issues with --reason not-planned (#33 AC11)" "cf ac1 '$GK'"
check "#31 AC2 — gatekeeper No-go: no other open topic, lookup command, factory:, both link forms, body not its comments, not preceded, no comment and no label change" "cf ac2 '$GK'"
check "#31 AC2 — gatekeeper closes the topic before looking up other open topics" "cf ac2-order '$GK'"
check "#31 AC3 — gatekeeper No-go comment: friendly, links #<t>, will not be done, why, from trusted comments, else Yoan decided" "cf ac3 '$GK'"

# --- AC4: no regression on the gatekeeper (AC17, AC18 of #25 and the human:go marker) ----------
check "#31 AC4 — gatekeeper still points to the rule for the last escalation marker (AC17)" "points gatekeeper 'last escalation'"
check "#31 AC4 — gatekeeper still points to the rule for any comment the human left (AC17)" "points gatekeeper 'comment the human left'"
check "#31 AC4 — the AC18 scan still passes on every rendered SOUL, FLOW.md and automations.yaml" "scan_out"
check "#31 AC4 — no rendered SOUL holds an issues/<n>/timeline API path" "! grep -En 'issues/[^ ]*/timeline' '$CF_OUT'/bots/*/SOUL.md"
check "#31 AC4 — gatekeeper human:go bullet still reads the factory:next marker of the last escalation" "cf ac4-go '$GK'"

# --- Release: ship -----------------------------------------------------------------------------
check "#31 AC5 — release Close the loop: Shipped, friendly message on each, --reason completed, factory:released, in progress, the link rule" "cf ac5 '$RL'"
check "#31 AC5 — release closes the topic before looking up other open topics" "cf ac5-order '$RL'"

# --- Discovery: not confirmed ------------------------------------------------------------------
check "#31 AC6 — discovery closes what it cannot confirm: comment, support:triaged, then forge.py issue-close -R ... <n> --reason not-planned (#33 AC11)" "cf ac6 '$DS'"
check "#31 AC7 — discovery's comment invites to open a new issue linking #<n> (steps, version, expected), never reopen" "cf ac7 '$DS'"
check "#31 AC8 — discovery has forge.py issue-close exactly once, in the not-confirmed paragraph; step 5 still comments and labels (#33 AC11)" "cf ac8 '$DS'"
check "#31 AC9 — discovery step 5 appends #<s> to a duplicate opportunity's body (issue-view, issue-body --body-file, unchanged, already) (#33 AC11)" "cf ac9 '$DS'"
check "#31 AC9 — the AC18 scan still passes on the rendered discovery SOUL" "python3 '$C/scan.py' '$DS'"

# --- Docs --------------------------------------------------------------------------------------
check "#31 AC10 — docs/bots/gatekeeper.md No-go closes the feedback issues as not planned unless another open topic links them" "cf ac10 '$KIT/docs/bots/gatekeeper.md'"
check "#31 AC11 — docs/bots/release.md step 6 states the open-topic rule and keeps the friendly message" "cf ac11 '$KIT/docs/bots/release.md'"
check "#31 AC12 — docs/bots/discovery.md: not confirmed is closed as not planned, invites to open a new issue, never reopen" "cf ac12 '$KIT/docs/bots/discovery.md'"
check "#31 AC12 — docs/bots/discovery.md step 5: a duplicate's link goes in the existing topic's body" "cf ac12-dup '$KIT/docs/bots/discovery.md'"

# --- Controls: the checks catch a wrong text ---------------------------------------------------
# cf_bad <check> <file> <python replace expression>: a copy of the file, changed, must fail.
cf_bad() {
  python3 - "$2" "$CF/bad.md" "$3" <<'PY'
import sys
src, dst, expr = sys.argv[1], sys.argv[2], sys.argv[3]
t = open(src, encoding="utf-8").read()
old, new = expr.split("=>", 1)
assert old in t, f"control: {old!r} not in {src}"
open(dst, "w", encoding="utf-8").write(t.replace(old, new))
PY
  [ $? -eq 0 ] && ! python3 "$CF/cf.py" "$1" "$CF/bad.md" "$CF_OUT"
}
check "#31 control — the link rule fails when a cross-repo link is not excluded (no 'not preceded')" "cf_bad ac2 '$GK' 'not preceded=>preceded'"
printf -- '- `human:no-go`: for each `support` issue, run `python3 %s/forge.py issue-list -R %s`, then close the topic (`python3 %s/forge.py issue-close -R %s <t> --reason not-planned`).\n' "$CF_OUT" "$CF_REPO" "$CF_OUT" "$CF_REPO" > "$CF/order.md"
check "#31 control — the order check fails when the bullet looks up before closing the topic" "! cf ac2-order '$CF/order.md'"
check "#31 control — the reopen check fails on a discovery SOUL that says reopen" "cf_bad ac7 '$DS' 'open a new issue=>reopen this issue or open a new issue'"
check "#31 control — the duplicate-edit check fails when step 5 also edits the title" "cf_bad ac9 '$DS' '--body-file=>--title x --body-file'"

# --- AC13: the whole run -----------------------------------------------------------------------
check "#31 AC13 — every check before this one passes" "[ $fail -eq 0 ]"
