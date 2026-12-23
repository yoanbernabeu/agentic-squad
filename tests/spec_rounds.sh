# Acceptance tests for #53: spec asks the owner about spec rounds only when spec-review stops
# converging or the policy's ceiling is passed; every round/attempt threshold is read from the
# squad's policy.yaml, never written in a SOUL. Sourced by tests/test.sh after "Render the blank
# template" (uses KIT, TMP, $TMP/tpl and check/ok/ko). Spec: specs/53-spec-rounds-convergence.md.
# AC numbers are the spec's criteria. No network, no git history: the template policy as it was
# before #53 is frozen in tests/fixtures/policy.template.before-53.yaml.

echo "Spec rounds converge before the squad asks (#53)"
SR="$TMP/sr"; mkdir -p "$SR"
SR_FX="$KIT/tests/fixtures/policy.template.before-53.yaml"
SR_TPL_POLICY="$KIT/templates/.factory/policy.yaml"
SR_BOTS="$KIT/squad/bots"
SR_LINE='spec-review stops converging (a point raised in an earlier round comes back, or a round asks for more changes than the previous one), or more than 5 round trips between spec and spec-review'

# The five patterns of AC4, searched case-insensitively.
SR_PATTERNS=(
  '(first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth) (round|attempt)'
  '[0-9]+(st|nd|rd|th) (round|attempt)'
  '\b[0-9]+ (serious )?(attempts?|rounds?|round trips?)\b'
  '\b(one|two|three|four|five|six|seven|eight|nine|ten) (serious )?(attempts?|rounds?|round trips?)\b'
  'more than [0-9]+ (serious )?(attempts?|rounds?|round trips?)'
)
# sr_no_count <file>...: no line of the files matches any AC4 pattern.
sr_no_count() {
  local p
  for p in "${SR_PATTERNS[@]}"; do
    if grep -inE "$p" "$@"; then return 1; fi
  done
  return 0
}

cat > "$SR/sr.py" <<'PY'
import re, sys, yaml

what = sys.argv[1]

def text(p):
    return open(p, encoding="utf-8").read()

def part(src, start, stop):
    """Text from the first line starting with `start` up to (not incl.) the next line starting with `stop`."""
    out, on = [], False
    for l in text(src).split("\n"):
        if not on and l.startswith(start):
            on = True
        elif on and stop and l.startswith(stop):
            break
        if on:
            out.append(l)
    assert out, f"no part starting with {start!r} in {src}"
    return "\n".join(out)

def item(src, start):
    """A markdown list item (or paragraph) starting with `start`, its wrapped lines joined by spaces."""
    lines = text(src).split("\n")
    for i, l in enumerate(lines):
        if l.lstrip().startswith(start):
            got = [l.strip()]
            for m in lines[i + 1:]:
                if not m.strip() or m.lstrip().startswith("- ") or m.startswith("#"):
                    break
                got.append(m.strip())
            return " ".join(got)
    raise AssertionError(f"no item starting with {start!r} in {src}")

def has(t, *needles):
    for n in needles:
        assert n in t, f"missing {n!r}"

def hasnt(t, *needles):
    for n in needles:
        assert n not in t, f"unexpected {n!r}"

if what == "ac1":
    d = yaml.safe_load(text(sys.argv[2]))
    proc = d["process"]
    items = [i for i in proc if i.get("id") == "spec-rounds"]
    assert len(items) == 1, f"{len(items)} spec-rounds items in process"
    assert proc[0].get("id") == "spec-rounds", "spec-rounds is not first in process"
    assert set(proc[0]) == {"id", "when"}, f"keys {sorted(proc[0])}"
    assert proc[0]["when"] == sys.argv[3], f"when is {proc[0]['when']!r}"
    for sec, lst in d.items():
        if sec != "process" and isinstance(lst, list):
            assert not any(i.get("id") == "spec-rounds" for i in lst), f"spec-rounds in {sec}"

elif what == "ac2-exact":
    d = yaml.safe_load(text(sys.argv[2]))
    w = {i["id"]: i.get("when") for i in d["process"]}
    # dev-attempts: 5 attempts since the cheaper-defaults change (was 3).
    assert w["dev-attempts"] == "dev cannot make the tests pass after 5 attempts", w["dev-attempts"]
    assert w["review-rounds"] == "more than 2 round trips between review and dev", w["review-rounds"]

elif what == "ac2-rest":
    # Every item other than spec-rounds is unchanged: same sections, ids, keys, when/why, order.
    old, new = yaml.safe_load(text(sys.argv[2])), yaml.safe_load(text(sys.argv[3]))
    assert list(old) == list(new), f"sections {list(new)} vs {list(old)}"
    for sec in old:
        o, n = old[sec], new[sec]
        if not isinstance(o, list):
            assert o == n, sec
            continue
        assert [i.get("id") for i in o] == [i.get("id") for i in n], f"ids of {sec}"
        # Known later differences (the cheaper-defaults change): dev-attempts allows 5 attempts,
        # large-diff leaves the tests folder out.
        known = {"dev-attempts": ("after 3 attempts", "after 5 attempts"),
                 "large-diff": ("lines, excluding generated", "lines, excluding {{tests}} (its fixtures included), generated")}
        for a, b in zip(o, n):
            if a.get("id") in known:
                a = dict(a, when=a["when"].replace(*known[a["id"]]))
            if a.get("id") != "spec-rounds":
                assert a == b, f"{sec}/{a.get('id')} changed"

elif what == "part-has":
    # part-has <file> <start> <stop> <needle>...
    t = part(sys.argv[2], sys.argv[3], sys.argv[4])
    has(t, *sys.argv[5:])

elif what == "part-has-ci":
    t = part(sys.argv[2], sys.argv[3], sys.argv[4]).lower()
    has(t, *[n.lower() for n in sys.argv[5:]])

elif what == "item-has":
    # item-has <file> <start> <needle>...
    t = item(sys.argv[2], sys.argv[3])
    has(t, *sys.argv[4:])

elif what == "item-hasnt":
    t = item(sys.argv[2], sys.argv[3])
    hasnt(t, *sys.argv[4:])

elif what == "line-has":
    # line-has <file> <needle>...: one single line holds every needle.
    needles = sys.argv[3:]
    assert any(all(n in l for n in needles) for l in text(sys.argv[2]).split("\n")), f"no line with {needles}"

elif what == "lines-with":
    # lines-with <file> <needle>...: print the lines that hold every needle.
    needles = sys.argv[3:]
    for l in text(sys.argv[2]).split("\n"):
        if all(n in l for n in needles):
            print(l)

elif what == "policy-edit":
    # The template policy with the three numbers changed, line by line (AC6).
    src, dst = sys.argv[2], sys.argv[3]
    out = []
    for l in text(src).split("\n"):
        if "between spec and spec-review" in l:
            l = l.replace("more than 5", "more than 7")
        elif "between review and dev" in l:
            l = l.replace("more than 2", "more than 4")
        elif "dev cannot make the tests pass" in l:
            l = l.replace("after 5 attempts", "after 6 attempts")
        out.append(l)
    open(dst, "w", encoding="utf-8").write("\n".join(out))

elif what == "same-but-home":
    # same-but-home <fileA> <homeA> <fileB> <homeB>: identical once each --out path is a token.
    a = text(sys.argv[2]).replace(sys.argv[3], "@SQUAD_HOME@")
    b = text(sys.argv[4]).replace(sys.argv[5], "@SQUAD_HOME@")
    assert a == b, "files differ"

else:
    raise SystemExit(f"unknown {what}")
PY
sr() { python3 "$SR/sr.py" "$@"; }

# --- The template policy -----------------------------------------------------------------------
check "#53 AC1 — template policy: one spec-rounds item, first in process, only id and when, with the new wording and ceiling 5" \
  "sr ac1 '$SR_TPL_POLICY' '$SR_LINE'"
check "#53 AC2 — template policy: dev-attempts (5 attempts) and review-rounds keep their exact wording" \
  "sr ac2-exact '$SR_TPL_POLICY'"
# #63: a failing snapshot check prints its diff just after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }
f0=$fail
check "#53 AC2 — template policy: every other item unchanged (same sections, ids, when, why, order)" \
  "sr ac2-rest '$SR_FX' '$SR_TPL_POLICY'"
snap_after "$f0" python3 "$SNAP" policy policy.template.before-53.yaml "$SR_FX" "$SR_TPL_POLICY"

mkdir -p "$SR/t3"; cp -R "$TMP/tpl/.factory" "$SR/t3/"
check "#53 AC3 — the template still renders" \
  "python3 '$KIT/squad/render.py' --project '$SR/t3' --out '$SR/out3'"
check "#53 AC3 — the rendered policy.yaml holds the new spec-rounds line" \
  "grep -qF '$SR_LINE' '$SR/out3/policy.yaml'"

# --- No threshold in a SOUL --------------------------------------------------------------------
check "#53 AC4 — no fixed round or attempt count in any squad/bots/*/SOUL.md nor COMMON.md" \
  "sr_no_count '$SR_BOTS'/*/SOUL.md '$SR_BOTS/COMMON.md'"
for b in spec review dev; do
  check "#53 AC4 — no fixed round or attempt count in the $b SOUL" "sr_no_count '$SR_BOTS/$b/SOUL.md'"
done

check "#53 AC5 — the spec SOUL has a line naming \`spec-rounds\` and {{squad_home}}/policy.yaml" \
  "sr line-has '$SR_BOTS/spec/SOUL.md' '\`spec-rounds\`' '{{squad_home}}/policy.yaml'"
check "#53 AC5 — the review SOUL has a line naming \`review-rounds\` and {{squad_home}}/policy.yaml" \
  "sr line-has '$SR_BOTS/review/SOUL.md' '\`review-rounds\`' '{{squad_home}}/policy.yaml'"
check "#53 AC5 — the dev SOUL has a line naming \`dev-attempts\` and {{squad_home}}/policy.yaml" \
  "sr line-has '$SR_BOTS/dev/SOUL.md' '\`dev-attempts\`' '{{squad_home}}/policy.yaml'"
# After a render, the same lines name the --out path, and still hold no fixed count.
sr_rendered_rule() { # <bot> <rule>
  local f="$SR/out3/bots/$1/SOUL.md"
  sr lines-with "$f" "\`$2\`" "$SR/out3/policy.yaml" > "$SR/rule-$1.txt" || return 1
  [ -s "$SR/rule-$1.txt" ] && sr_no_count "$SR/rule-$1.txt"
}
for br in spec:spec-rounds review:review-rounds dev:dev-attempts; do
  check "#53 AC5 — rendered ${br%%:*} SOUL: the \`${br#*:}\` line names <out>/policy.yaml and holds no fixed count" \
    "sr_rendered_rule '${br%%:*}' '${br#*:}'"
done

# --- Changing a number in the policy changes only the policy (AC6) -----------------------------
mkdir -p "$SR/t7" "$SR/t5"
cp -R "$TMP/tpl/.factory" "$SR/t7/"; cp -R "$TMP/tpl/.factory" "$SR/t5/"
sr policy-edit "$TMP/tpl/.factory/policy.yaml" "$SR/t7/.factory/policy.yaml"
sr_r() { python3 "$KIT/squad/render.py" --project "$1" --out "$2" --clone /srv/squad-clone --kit /srv/squad-kit; }
check "#53 AC6 — both renders succeed (more than 7 / 4, after 6; and the template)" \
  "sr_r '$SR/t7' '$SR/out7' && sr_r '$SR/t5' '$SR/out5'"
check "#53 AC6 — <out7>/policy.yaml holds 'more than 7 round trips between spec and spec-review'" \
  "grep -qF 'more than 7 round trips between spec and spec-review' '$SR/out7/policy.yaml'"
check "#53 AC6 — <out7>/policy.yaml holds 'more than 4 round trips between review and dev'" \
  "grep -qF 'more than 4 round trips between review and dev' '$SR/out7/policy.yaml'"
check "#53 AC6 — <out7>/policy.yaml holds 'after 6 attempts'" \
  "grep -qF 'after 6 attempts' '$SR/out7/policy.yaml'"
for b in spec review dev spec-review; do
  check "#53 AC6 — bots/$b/SOUL.md is the same with policy 7 and policy 5 (the --out path aside)" \
    "sr same-but-home '$SR/out7/bots/$b/SOUL.md' '$SR/out7' '$SR/out5/bots/$b/SOUL.md' '$SR/out5'"
done
check "#53 AC6 — of the files compared, policy.yaml differs" \
  "! sr same-but-home '$SR/out7/policy.yaml' '$SR/out7' '$SR/out5/policy.yaml' '$SR/out5'"

# --- The tags (spec-review writes them) --------------------------------------------------------
SRV="$SR_BOTS/spec-review/SOUL.md"
check "#53 AC7 — spec-review's Verdict names the heading '### ✏️ spec-review — Changes requested'" \
  "sr part-has '$SRV' '**Verdict**' '**What I don' '### ✏️ spec-review — Changes requested'"
check "#53 AC7 — spec-review's Verdict gives both tags: [new] and [recurring] (round <r>, point <p>)" \
  "sr part-has '$SRV' '**Verdict**' '**What I don' '[new]' '[recurring] (round <r>, point <p>)'"
check "#53 AC7 — the ✅ Spec approved verdict is unchanged, with no tag" \
  "grep -qxF -- '- ✅ **Spec approved**: a short list of what you checked. Hand the issue over to \`factory:gate\`.' '$SRV'"

check "#53 AC8 — spec-review's Fresh context still reads neither the PO/spec exchanges nor the PR history" \
  "sr part-has '$SRV' '**Fresh context' 'I check' '**neither**' 'PR history'"
check "#53 AC8 — spec-review's Fresh context excepts 'my own earlier verdicts', read with forge.py comments ... pr <n>" \
  "sr part-has '$SRV' '**Fresh context' 'I check' 'my own earlier verdicts' 'python3 {{squad_home}}/forge.py comments -R {{repo}} pr <n>'"
check "#53 AC8 — spec-review's Fresh context uses those verdicts only to tag points" \
  "sr part-has-ci '$SRV' '**Fresh context' 'I check' 'only to tag'"
check "#53 AC8 — spec-review reads comments no other way (no gh pr/issue/api command in its SOUL)" \
  "! grep -nE 'gh (pr|issue|api) ' '$SRV'"

SPC="$SR_BOTS/spec/SOUL.md"
check "#53 AC9 — spec's Spec to fix names 'Changes requested', [new] and [recurring] (round <r>, point <p>)" \
  "sr part-has '$SPC' '**Spec to fix**' '**What I don' 'Changes requested' '[new]' '[recurring] (round <r>, point <p>)'"
check "#53 AC9 — spec's Spec to fix reads the PR's comments with forge.py comments -R {{repo}} pr <pr>" \
  "sr part-has '$SPC' '**Spec to fix**' '**What I don' 'python3 {{squad_home}}/forge.py comments -R {{repo}} pr <pr>'"
check "#53 AC9 — spec's Spec to fix: a round is a verdict at a comment's first line, points are numbered lines, a quoted verdict is no verdict" \
  "sr part-has-ci '$SPC' '**Spec to fix**' '**What I don' 'round' 'first line' 'numbered' 'quote'"

# --- The decision (spec, at every "Spec to fix") ----------------------------------------------
check "#53 AC10 — spec's Spec to fix reads the rule from {{squad_home}}/policy.yaml and knows the new wording 'stops converging'" \
  "sr part-has '$SPC' '**Spec to fix**' '**What I don' '{{squad_home}}/policy.yaml' '\`spec-rounds\`' 'stops converging' 'more than '"
check "#53 AC10 — spec's Spec to fix names the five signals in backticks" \
  "sr part-has '$SPC' '**Spec to fix**' '**What I don' '\`ceiling\`' '\`recurring\`' '\`growing\`' '\`unmarked\`' '\`unreadable\`'"
check "#53 AC10 — spec's escalation Context starts with 'Signal: ', links the verdict and keeps factory:next=factory:spec-changes" \
  "sr part-has '$SPC' '**Spec to fix**' '**What I don' 'Signal: ' 'issuecomment-' 'factory:next=factory:spec-changes'"
# Other squads' policies keep working: an old-wording policy renders as before, and the bots
# get the same SOULs as with the template (the rule's text is read from the policy at run time).
mkdir -p "$SR/told"; cp -R "$TMP/tpl/.factory" "$SR/told/"; cp "$SR_FX" "$SR/told/.factory/policy.yaml"
check "#53 AC10 — a policy without the new wording still renders and keeps its own spec-rounds number" \
  "sr_r '$SR/told' '$SR/outold' && grep -qF 'more than 2 round trips between spec and spec-review' '$SR/outold/policy.yaml' && ! grep -qi 'stops converging' '$SR/outold/policy.yaml'"
check "#53 AC10 — with a policy without the new wording, the spec SOUL is the same as with the template" \
  "sr same-but-home '$SR/outold/bots/spec/SOUL.md' '$SR/outold' '$SR/out5/bots/spec/SOUL.md' '$SR/out5'"

check "#53 AC11 — spec's Spec to fix: a 'Human decision: Go' after a spec-rounds escalation covers that one verdict" \
  "sr part-has '$SPC' '**Spec to fix**' '**What I don' 'Human decision: Go'"

# AC12 (worked examples) define the decision the SOUL text states: not mechanically checkable.

# --- review and dev: threshold from the policy, no convergence logic (AC13) -------------------
check "#53 AC13 — review's Fixes needed line escalates by rule \`review-rounds\` in {{squad_home}}/policy.yaml" \
  "sr line-has '$SR_BOTS/review/SOUL.md' 'Fixes needed' '\`review-rounds\`' '{{squad_home}}/policy.yaml'"
check "#53 AC13 — dev's step 3 escalates by rule \`dev-attempts\` in {{squad_home}}/policy.yaml" \
  "grep -E '^3\\. ' '$SR_BOTS/dev/SOUL.md' | grep -F '\`dev-attempts\`' | grep -qF '{{squad_home}}/policy.yaml'"
for b in review dev; do
  check "#53 AC13 — the $b SOUL has no convergence logic ([new], [recurring], stops converging, Signal: )" \
    "! grep -nF -e '[new]' -e '[recurring]' -e 'stops converging' -e 'Signal: ' '$SR_BOTS/$b/SOUL.md'"
done

# --- Docs (AC14) -------------------------------------------------------------------------------
D="$KIT/docs/bots"
check "#53 AC14 — docs/bots/spec.md Asks you: rule spec-rounds, stops converging, ceiling, default 'more than 5 round trips'" \
  "sr item-has '$D/spec.md' '- **Asks you:**' 'spec-rounds' 'stops converging' 'ceiling' 'more than 5 round trips'"
check "#53 AC14 — docs/bots/spec.md no longer says 'third round'" "! grep -qi 'third round' '$D/spec.md'"
check "#53 AC14 — docs/bots/review.md Asks you: rule review-rounds in .factory/policy.yaml, default 'more than 2 round trips'" \
  "sr item-has '$D/review.md' '- **Asks you:**' 'review-rounds' '.factory/policy.yaml' 'more than 2 round trips'"
check "#53 AC14 — docs/bots/review.md no longer says 'third round'" "! grep -qi 'third round' '$D/review.md'"
check "#53 AC14 — docs/bots/dev.md Asks you: rule dev-attempts in .factory/policy.yaml, default '5 attempts'" \
  "sr item-has '$D/dev.md' '- **Asks you:**' 'dev-attempts' '.factory/policy.yaml' '5 attempts'"
check "#53 AC14 — docs/bots/spec-review.md Reads: its own earlier verdicts on the PR, only to tag points" \
  "sr item-has '$D/spec-review.md' '- **Reads:**' 'its own earlier verdicts' 'tag'"
check "#53 AC14 — docs/bots/spec-review.md Reads no longer ends with 'Nothing else.'" \
  "sr item-hasnt '$D/spec-review.md' '- **Reads:**' 'Nothing else.'"
check "#53 AC14 — docs/bots/spec-review.md fresh-context sentence adds its own earlier verdicts" \
  "sr item-has '$D/spec-review.md' 'It starts from a fresh context' 'its own earlier verdicts'"
check "#53 AC14 — docs/bots/spec-review.md verdict paragraph: points tagged [new] or [recurring] (round <r>, point <p>)" \
  "sr item-has '$D/spec-review.md' 'Its verdict goes on the PR' '[new]' '[recurring] (round <r>, point <p>)'"

# AC15 (no regression) is the whole of tests/test.sh passing.
