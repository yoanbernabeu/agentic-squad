# Acceptance tests for #53: spec asks the owner about spec rounds only when spec-review stops
# converging or the policy's ceiling is passed; every round/attempt threshold is read from the
# squad's policy.yaml, never written in a SOUL. Sourced by tests/test.sh after "Render the blank
# template" (uses KIT, TMP, $TMP/tpl and check/ok/ko). Spec: specs/53-spec-rounds-convergence.md.
# AC numbers are the spec's criteria. No network, no git history: the template policy as it was
# before #53 is frozen in tests/fixtures/policy.template.before-53.yaml.
#
# The rest is in the Go tests since #59 step 2: no threshold in a SOUL and a policy that changes
# only policy.yaml (AC4-AC6) in internal/render TestPolicyThresholdsAreReadFromThePolicy; the SOUL
# texts (AC5, AC7-AC11, AC13) in the golden files. What stays reads the frozen policy (S10 of
# tests/fixtures/SNAPSHOTS.md, which #63 checks): AC2 and AC10's old-wording render.

echo "Spec rounds converge before the squad asks (#53)"
SR="$TMP/sr"; mkdir -p "$SR"
SR_FX="$KIT/tests/fixtures/policy.template.before-53.yaml"
SR_TPL_POLICY="$KIT/templates/.factory/policy.yaml"

cat > "$SR/sr.py" <<'PY'
import re, sys, yaml

what = sys.argv[1]

def text(p):
    return open(p, encoding="utf-8").read()

if what == "ac2-exact":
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
check "#53 AC2 — template policy: dev-attempts (5 attempts) and review-rounds keep their exact wording" \
  "sr ac2-exact '$SR_TPL_POLICY'"
# #63: a failing snapshot check prints its diff just after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }
f0=$fail
check "#53 AC2 — template policy: every other item unchanged (same sections, ids, when, why, order)" \
  "sr ac2-rest '$SR_FX' '$SR_TPL_POLICY'"
snap_after "$f0" python3 "$SNAP" policy policy.template.before-53.yaml "$SR_FX" "$SR_TPL_POLICY"

# --- Other squads' policies keep working (AC10) ------------------------------------------------
# An old-wording policy renders as before, and the bots get the same SOULs as with the template
# (the rule's text is read from the policy at run time).
sr_r() { python3 "$KIT/squad/render.py" --project "$1" --out "$2" --clone /srv/squad-clone --kit /srv/squad-kit; }
mkdir -p "$SR/t5" "$SR/told"; cp -R "$TMP/tpl/.factory" "$SR/t5/"
cp -R "$TMP/tpl/.factory" "$SR/told/"; cp "$SR_FX" "$SR/told/.factory/policy.yaml"
sr_r "$SR/t5" "$SR/out5" > /dev/null 2>&1 || true
check "#53 AC10 — a policy without the new wording still renders and keeps its own spec-rounds number" \
  "sr_r '$SR/told' '$SR/outold' && grep -qF 'more than 2 round trips between spec and spec-review' '$SR/outold/policy.yaml' && ! grep -qi 'stops converging' '$SR/outold/policy.yaml'"
check "#53 AC10 — with a policy without the new wording, the spec SOUL is the same as with the template" \
  "sr same-but-home '$SR/outold/bots/spec/SOUL.md' '$SR/outold' '$SR/out5/bots/spec/SOUL.md' '$SR/out5'"
