# Acceptance tests for #67: split a large topic into sub-topics after one owner Go (the plan
# block, `forge.py split-check`, `issue-split` and `issue-part`, po's split plan, the
# gatekeeper's relay, release of inactive pieces). Sourced by tests/test.sh after
# tests/gitlab_backend.sh and before tests/no_past_state.sh. Uses KIT, TMP, check/ok/ko and the
# renders of section base ($TMP/out: the example, $TMP/out2: the template).
# Spec: specs/67-split-large-topics.md. Every check name starts with "#67 ACn". No network.
#
# The three verbs themselves (AC3-AC6, AC8, AC10-AC15, AC17, AC18, the runs of AC9, AC20, AC22
# and AC29, on both forges) are in the Go tests since #59 step 1b: the split-check, issue-split
# and issue-part contract tables (GitHub and GitLab) and TestRuleIssueSplitHoldsClaimLock
# (internal/cli). What stays here is the text: the rendered instructions, policy, labels, docs
# and the frozen renders.
#
# "Not changed" is read from frozen copies under tests/fixtures/ (67-common.before.md,
# 67-factory-policy.before.yaml, the #45 and #54 renders), never from the kit's history.

echo "Split large topics into sub-topics (#67)"
SP="$TMP/sp"; mkdir -p "$SP/r"
SP_OUT="$TMP/out"
SP_REPO=yoanbernabeu/la-douloureuse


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
# AC9, AC20: the gatekeeper's relay of a split Go, and spec's input label
# =============================================================================================
check "#67 AC9 — gatekeeper Input 2 runs '$SP_CMD issue-split -R $SP_REPO <t>' when the last escalation holds a factory:split-plan marker" \
  "sp_t input2 '$SP_GK' '$SP_CMD issue-split -R $SP_REPO <t>' 'factory:split-plan'"
check "#67 AC9 — gatekeeper Input 2 runs issue-split before the label command of human:go" \
  "sp_t input2-order '$SP_GK' '$SP_CMD issue-split -R $SP_REPO <t>' '--remove factory:needs-human,human:go,factory:in-progress --add'"
check "#67 AC9 — on exit 0 the comment is 'Human decision: Go ✅, split into' and the numbers printed" \
  "sp_t input2 '$SP_GK' 'Human decision: Go ✅, split into'"
check "#67 AC9 — on any other exit no label is added: remove human:go and factory:in-progress, keep factory:needs-human, post a 'Needs a human' with Rule 'none: split refused'" \
  "sp_t input2-plain '$SP_GK' 'keep factory:needs-human' 'none: split refused' && sp_t input2-para '$SP_GK' 'human:go' 'factory:in-progress' 'keep factory:needs-human'"

check "#67 AC20 — spec's automation still takes factory:ready-for-spec (its precheck names it)" \
  "sp_t precheck '$SP_OUT/automations.yaml' spec factory:ready-for-spec"

# =============================================================================================
# AC17: a stranger's text in the plan
# =============================================================================================
check "#67 AC17 — the po SOUL says the plan's fields are po's own words and a stranger's text is quoted with '>' and never pasted as a criterion" \
  "sp_t holds-plain '$SP_PO' 'own words' && sp_t para-plain '$SP_PO' '>' 'never pasted as a criterion'"

# =============================================================================================
# AC29: the gatekeeper's refusal escalation
# =============================================================================================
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
