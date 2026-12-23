# Acceptance tests for #45: a GitLab backend for the forge helper (squad/forge_gitlab.py).
# Sourced by tests/test.sh after tests/board_web.sh and before tests/no_past_state.sh (which
# stays last). Uses KIT, TMP and check/ok/ko. Spec: specs/45-gitlab-backend.md. No network.
# AC numbers below are the spec's criteria; every check name starts with "#45".
#
# Everything else is in the Go tests (#59): the GitLab adapter in the GitLab rows of the contract
# tables (internal/forge/forgetest, step 1b); the render (AC4) in internal/render's GitLab golden
# files, TestTheHomeHoldsEveryRenderedFile and the forge.url cases of the validation table; the
# instructions in TestRuleEveryForgeActionGoesThroughTheHelper (AC21) and
# TestGitLabRenderSpeaksGitLab (AC22) (step 2). What stays is forge.py's docstring, until forge.py
# goes (step 3); the file stays where it is in T_SECTIONS, which #46 AC17 checks.

echo "GitLab backend for the forge helper (#45)"
GL="$TMP/gl"; mkdir -p "$GL"

# =============================================================================================
# AC18: forge.py's docstring names the 4 newer verbs
# =============================================================================================
python3 - "$KIT/squad/forge.py" > "$GL/doc.txt" 2>/dev/null <<'PY' || true
import ast, sys
print(ast.get_docstring(ast.parse(open(sys.argv[1], encoding="utf-8").read())))
PY
check "#45 AC18 — the docstring lists comment-create, issue-create, cr-close and run-list with their arguments" \
  "grep -qE '^ +comment-create +-R <repo> issue\\|pr <n> --body-file <file>' '$GL/doc.txt' && grep -qE '^ +issue-create +-R <repo> --title <title> --body-file <file> \\[--label <labels>\\]' '$GL/doc.txt' && grep -qE '^ +cr-close +-R <repo> <n>' '$GL/doc.txt' && grep -qE '^ +run-list +-R <repo> \\[--branch <name>\\]' '$GL/doc.txt'"
check "#45 AC18 — the docstring no longer says 'Only GitHub is supported'" "[ -s '$GL/doc.txt' ] && ! grep -q 'Only GitHub is supported' '$GL/doc.txt'"
