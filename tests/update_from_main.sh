# Acceptance tests for #60: bringing a topic branch up to date with main is a routine bot step.
# Sourced by tests/test.sh just before tests/no_past_state.sh (#63 AC1 checks that order). Uses
# KIT, TMP, check/ok/ko and $TMP/checks.txt. Spec: specs/60-update-branch-from-main.md; AC
# numbers are its criteria.
#
# The rest is in the Go tests since #59 step 2: the merge scenarios checked by factory-guard
# (AC3-AC6, AC11, AC17) in internal/guard TestRuleMergeGuardChecksOnlyWhatAMergeResolves, the
# guard workflow and its template (AC16) in TestRuleMergeGuardIsTheTemplate, and the SOULs'
# rules (AC1-AC9, AC14, AC17, AC18: merge in your lane, never rebase or force-push, the
# needs-human lock release) in internal/render TestRuleNoInstructionRewritesHistory,
# TestRuleWaitingAndHumanOwnedTopicsAreNeverTaken and the golden files. What stays: the result of
# every check run before this file, and the safety checks of the test layout (AC19). No line runs
# git on the kit. #37 AC4 (criterion 19): no code line matches its scan pattern.

echo "Update a topic branch from main (#60)"
UF="$TMP/uf"; mkdir -p "$UF"
UF_SELF="$KIT/tests/update_from_main.sh"
# The result of every check run before this file (criterion 16).
cp "$TMP/checks.txt" "$UF/before.txt"

# --- AC16 ---------------------------------------------------------------------------------------
check "#60 AC16 — every check run before this file passed" "[ -s '$UF/before.txt' ] && ! grep -q '^  ✗' '$UF/before.txt'"

# --- AC19 ---------------------------------------------------------------------------------------
UF_KITRX='\bg[i]t\b.*[$]KIT|[$]KIT.*\bg[i]t\b'
UF_PAT=$(sed -n "s/^NPS_PAT='\\(.*\\)'\$/\\1/p" "$KIT/tests/no_past_state.sh")
check "#60 AC19 — the #37 scan pattern is read from tests/no_past_state.sh" "[ -n \"\$UF_PAT\" ]"
check "#60 AC19 — tests/update_from_main.sh: no code line matches the #37 scan pattern" \
  "[ -n \"\$UF_PAT\" ] && [ -z \"\$(grep -nE -- \"\$UF_PAT\" '$UF_SELF' | grep -vE '^[0-9]+:[[:space:]]*#')\" ]"
check "#60 AC19 — tests/update_from_main.sh: no code line runs g""it on the kit" \
  "[ -z \"\$(grep -nE \"\$UF_KITRX\" '$UF_SELF' | grep -vE '^[0-9]+:[[:space:]]*#')\" ]"
awk '/^echo "factory-guard"$/{on=1} on{print} on && /^cd "\$KIT"$/{on=0}' "$KIT/tests/test.sh" | sed '$d' > "$UF/fg-section.sh"
check "#60 AC19 — the factory-guard section of tests/test.sh is unchanged (its frozen copy of #21)" \
  "cmp -s '$UF/fg-section.sh' '$KIT/tests/fixtures/test-factory-guard.before-21.sh'"
check "#60 AC19 — tests/test.sh sources tests/update_from_main.sh before tests/no_past_state.sh" \
  "grep -E '^source ' '$KIT/tests/test.sh' | tail -2 | head -1 | grep -qxF 'source \"\$KIT/tests/update_from_main.sh\"'"

cd "$KIT"
