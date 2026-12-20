# Acceptance tests for #26 (an optional, dedicated bot account), sourced by tests/test.sh.
# Uses KIT, TMP, check, ok and ko from tests/test.sh. Spec: specs/26-bot-account.md.
# Every temporary file lives in a unique mktemp dir under $TMP, removed by test.sh's EXIT trap.

echo "Bot account (#26)"
BA="$(mktemp -d "$TMP/bot-account.XXXXXX")"
BA_GL="$KIT/install/gh-login.sh"
BA_OK='✅ GitHub signed in.'
BA_WARN='⚠️  This token cannot push to owner/repo, or the check failed. For a bot account: invite it as a collaborator with the Write role, accept the invitation while signed in as that account, then run this script again. See docs/manual-setup.md, step 5.3.'

# --- The stub (spec, "the stub") ---------------------------------------------
# ba_stub <bin dir> <exit code of `auth login`>: a `gh` that appends each call's arguments
# (one call per line) to $BA_LOG, saves its stdin on `auth login` to $BA_STDIN, prints nothing
# and exits 0, except `api repos/<repo> --jq .permissions.push`: prints $STUB_PUSH and a newline,
# exits $STUB_API_RC (default 0).
ba_stub() {
  mkdir -p "$1"
  cat > "$1/gh" <<STUB
#!/usr/bin/env bash
printf '%s\n' "\$*" >> "\$BA_LOG"
if [ "\${1:-}" = auth ] && [ "\${2:-}" = login ]; then cat > "\$BA_STDIN"; exit $2; fi
if [ "\$#" -eq 4 ] && [ "\$1" = api ] && [[ "\$2" == repos/* ]] && [ "\$3" = --jq ] && [ "\$4" = .permissions.push ]; then
  printf '%s\n' "\${STUB_PUSH-}"; exit "\${STUB_API_RC:-0}"
fi
exit 0
STUB
  chmod +x "$1/gh"
}
ba_stub "$BA/bin" 0
ba_stub "$BA/bin-loginfail" 1

# --- Running gh-login (spec, "running gh-login") -------------------------------
# ba_run <case> <bin dir> <STUB_PUSH> <STUB_API_RC> [<arg>]: HOME is a fresh temp dir, so
# `git config --global` writes there. Writes out, err, rc, log, stdin and home/ in $BA/<case>.
ba_run() {
  local d="$BA/$1" bin="$2" push="$3" apirc="$4"; shift 4
  mkdir -p "$d/home"; : > "$d/log"
  if ( cd "$KIT" && printf 'tok_SECRET\n' | env -u GIT_CONFIG_GLOBAL -u GIT_CONFIG_SYSTEM \
        -u GIT_AUTHOR_NAME -u GIT_AUTHOR_EMAIL -u GIT_COMMITTER_NAME -u GIT_COMMITTER_EMAIL \
        HOME="$d/home" XDG_CONFIG_HOME="$d/home/.config" GIT_CONFIG_NOSYSTEM=1 \
        BA_LOG="$d/log" BA_STDIN="$d/stdin" STUB_PUSH="$push" STUB_API_RC="$apirc" \
        PATH="$bin:$PATH" bash install/gh-login.sh "$@" ) > "$d/out" 2> "$d/err"; then
    echo 0 > "$d/rc"
  else
    echo $? > "$d/rc"
  fi
}
ba_rc()      { [ "$(cat "$BA/$1/rc")" = "$2" ]; }
ba_rc_fail() { [ "$(cat "$BA/$1/rc")" != 0 ]; }
# ba_inorder <case> <line>...: the log holds these exact lines, in this order (others may sit between).
ba_inorder() {
  local log="$BA/$1/log"; shift
  awk -v n="$#" 'BEGIN { for (i = 1; i < ARGC; i++) want[i] = ARGV[i]; ARGC = 1; k = 1 }
    k <= n && $0 == want[k] { k++ } END { exit !(k > n) }' "$@" < "$log"
}
ba_logline()   { grep -qxF -- "$2" "$BA/$1/log"; }
ba_no_api()    { ! grep -q '^api' "$BA/$1/log"; }
ba_stdin_is()  { [ -f "$BA/$1/stdin" ] && printf 'tok_SECRET' | cmp -s - "$BA/$1/stdin"; }
ba_git()       { env -u GIT_CONFIG_GLOBAL HOME="$BA/$1/home" XDG_CONFIG_HOME="$BA/$1/home/.config" git config --global "$2"; }
ba_last_ok()   { [ "$(tail -n 1 "$BA/$1/out")" = "$BA_OK" ]; }
ba_prints_ok() { grep -qxF -- "$BA_OK" "$BA/$1/out"; }
ba_no_secret() { ! grep -qF tok_SECRET "$BA/$1/out" "$BA/$1/err"; }
ba_no_warn()   { ! grep -qF -- '⚠️' "$BA/$1/out" "$BA/$1/err" && ! grep -qF -- 'cannot push' "$BA/$1/out" "$BA/$1/err"; }
# ba_warn_then_ok <case>: stdout has the exact warning line, and later the signed-in line.
ba_warn_then_ok() {
  local w o
  w="$(grep -nxF -- "$BA_WARN" "$BA/$1/out" | head -1 | cut -d: -f1)"
  o="$(grep -nxF -- "$BA_OK" "$BA/$1/out" | tail -1 | cut -d: -f1)"
  [ -n "$w" ] && [ -n "$o" ] && [ "$w" -lt "$o" ]
}

# --- Text helpers ----------------------------------------------------------------
# ba_says <file> <regex>...: one paragraph (blank-line separated) matches every regex, case ignored.
# ba_says_cs: the same, case-sensitive. ba_order <file> <string>...: the strings appear in this order.
ba_says_py='
import re, sys
flags = re.I if sys.argv[1] == "i" else 0
text = open(sys.argv[2], encoding="utf-8").read()
paras = re.split(r"\n[ \t]*\n", text)
sys.exit(0 if any(all(re.search(p, para, flags) for p in sys.argv[3:]) for para in paras) else 1)'
ba_says()    { [ -s "$1" ] && python3 -c "$ba_says_py" i "$@"; }
ba_says_cs() { [ -s "$1" ] && python3 -c "$ba_says_py" s "$@"; }
ba_order() {
  [ -s "$1" ] && python3 -c '
import sys
text = open(sys.argv[1], encoding="utf-8").read(); pos = 0
for s in sys.argv[2:]:
    i = text.find(s, pos)
    if i < 0: sys.exit(1)
    pos = i + len(s)' "$@"
}
ba_has()  { [ -s "$1" ] && grep -qF -- "$2" "$1"; }
ba_hasx() { [ -s "$1" ] && grep -qxF -- "$2" "$1"; }
ba_lacks() { [ -f "$1" ] && ! grep -qF -- "$2" "$1"; }

# =================================================================================
# 1-4. The owner-token path is unchanged
# =================================================================================
ba_run ac1 "$BA/bin" true 0 owner/repo
check "bot-account AC1 — owner path: gh-login exits 0" "ba_rc ac1 0"
check "bot-account AC1 — owner path: auth login, setup-git, git_protocol, auth status, in this order" \
  "ba_inorder ac1 'auth login --hostname github.com --with-token' 'auth setup-git' 'config set git_protocol https' 'auth status'"
check "bot-account AC1 — owner path: auth login gets exactly tok_SECRET (no newline)" "ba_stdin_is ac1"
check "bot-account AC1 — owner path: git user.name is agentic-squad" "[ \"\$(ba_git ac1 user.name)\" = agentic-squad ]"
check "bot-account AC1 — owner path: git user.email is agentic-squad@users.noreply.github.com" \
  "[ \"\$(ba_git ac1 user.email)\" = agentic-squad@users.noreply.github.com ]"
check "bot-account AC1 — owner path: stdout ends with '✅ GitHub signed in.'" "ba_last_ok ac1"
check "bot-account AC1 — owner path: the token is in neither stdout nor stderr" "ba_rc ac1 0 && ba_no_secret ac1"

check "bot-account AC2 — no warning when the account can push (STUB_PUSH=true)" "ba_rc ac1 0 && ba_logline ac1 'auth status' && ba_no_warn ac1"

ba_run ac3 "$BA/bin" '' 0
check "bot-account AC3 — no argument: exits 0 and prints '✅ GitHub signed in.'" "ba_rc ac3 0 && ba_prints_ok ac3"
check "bot-account AC3 — no argument: no api call" "ba_logline ac3 'auth status' && ba_no_api ac3"

ba_run ac4 "$BA/bin-loginfail" true 0 owner/repo
check "bot-account AC4 — failed sign-in: non-zero exit" "ba_logline ac4 'auth login --hostname github.com --with-token' && ba_rc_fail ac4"
check "bot-account AC4 — failed sign-in: '✅ GitHub signed in.' not printed" "ba_rc_fail ac4 && ! grep -qF -- '$BA_OK' '$BA/ac4/out'"
check "bot-account AC4 — failed sign-in: no auth setup-git call" "ba_logline ac4 'auth login --hostname github.com --with-token' && ! ba_logline ac4 'auth setup-git'"

# =================================================================================
# 5-8. gh-login.sh mentions the option and checks the invitation
# =================================================================================
BA_PROMPT='read -rsp "Paste the GitHub token for $repo (yours, or your bot account'"'"'s), then Enter: " token'
ba_prompt() { grep -qF -- "$BA_PROMPT" "$BA_GL"; }
check "bot-account AC5 — the read -rsp prompt names both kinds of token" "ba_prompt"
check "bot-account AC5 — the old 'Paste the GitHub fine-grained token' prompt is gone" "ba_lacks '$BA_GL' 'Paste the GitHub fine-grained token'"
check "bot-account AC5 — the token is still read with read -rsp, and only once" "[ \"\$(grep -cE '^[[:space:]]*read -rsp .* token[[:space:]]*(;|\$)' '$BA_GL')\" = 1 ] && [ \"\$(grep -cE '(^|[;&|[:space:]])read[[:space:]]' '$BA_GL')\" = 1 ]"
check "bot-account AC5 — header comment (L2) names the owner's fine-grained token and a bot account's" \
  "sed -n 2p '$BA_GL' | grep -q '^#' && sed -n 2p '$BA_GL' | grep -qF 'fine-grained' && sed -n 2p '$BA_GL' | grep -qF 'bot account'"
check "bot-account AC5 — header comment (L2) points to docs/manual-setup.md" "sed -n 2p '$BA_GL' | grep -q '^#.*docs/manual-setup\\.md'"

for ba_c in 'false|0|false' '|0|empty' 'true|1|api-exit-1'; do
  IFS='|' read -r ba_push ba_apirc ba_name <<< "$ba_c"
  ba_run "ac6-$ba_name" "$BA/bin" "$ba_push" "$ba_apirc" owner/repo
  ba_label="STUB_PUSH=$ba_push STUB_API_RC=$ba_apirc"
  check "bot-account AC6 — warning when the account cannot push ($ba_label): exits 0" "ba_rc ac6-$ba_name 0"
  check "bot-account AC6 — warning when the account cannot push ($ba_label): api call after auth status" \
    "ba_inorder ac6-$ba_name 'auth status' 'api repos/owner/repo --jq .permissions.push'"
  check "bot-account AC6 — warning when the account cannot push ($ba_label): exact warning line, then '✅ GitHub signed in.'" "ba_warn_then_ok ac6-$ba_name"
done
check "bot-account AC6 — when the account can push, the api check runs after auth status and does not warn" \
  "ba_inorder ac1 'auth status' 'api repos/owner/repo --jq .permissions.push' && ba_no_warn ac1"

ba_i=0
for ba_arg in 'your repo' 'owner' 'owner/repo/extra' '../x' 'owner/re po' '-R/x'; do
  ba_i=$((ba_i + 1))
  ba_run "ac7-$ba_i" "$BA/bin" '' 0 "$ba_arg"
  check "bot-account AC7 — malformed repo '$ba_arg': exits 0, no api call, no warning" \
    "ba_rc ac7-$ba_i 0 && ba_logline ac7-$ba_i 'auth status' && ba_no_api ac7-$ba_i && ba_no_warn ac7-$ba_i"
done
for ba_arg in './x' 'x/..' 'x/.'; do
  ba_i=$((ba_i + 1))
  ba_run "ac7-$ba_i" "$BA/bin" '' 0 "$ba_arg"
  check "bot-account AC7 — '.' or '..' as owner or name ('$ba_arg'): never checked" "ba_rc ac7-$ba_i 0 && ba_logline ac7-$ba_i 'auth status' && ba_no_api ac7-$ba_i"
done
ba_run ac7-ok "$BA/bin" true 0 'my.org_1/re-po.x'
check "bot-account AC7 — a well-formed repo (my.org_1/re-po.x) is checked" "ba_rc ac7-ok 0 && ba_logline ac7-ok 'api repos/my.org_1/re-po.x --jq .permissions.push' && ba_no_warn ac7-ok"

check "bot-account AC8 — gh-login.sh has no 'gh api user'" "ba_lacks '$BA_GL' 'gh api user'"
check "bot-account AC8 — gh-login.sh has no '@me'" "ba_lacks '$BA_GL' '@me'"
check "bot-account AC8 — gh-login.sh has no '.login'" "ba_lacks '$BA_GL' '.login'"

# =================================================================================
# 9-10. Nothing assumes the token's login is the repo owner
# =================================================================================
BA_PAT=(
  '@me'
  'repository_owner'
  'github\.actor'
  '--author[ =]'
  "author_association *(==|!=) *['\"]?OWNER['\"]?"
  'gh api user\b'
  'api /user\b'
  '\.owner\.login'
)
BA_SAMPLE=(
  'gh pr list --author @me'
  "if: github.repository_owner == 'x'"
  "if: github.actor == 'x'"
  'git log --author=x'
  "if: github.event.comment.author_association == 'OWNER'"
  'gh api user --jq .login'
  'gh api /user'
  'gh repo view --json owner --jq .owner.login'
)
ba_tree_clean() { [ -d "$KIT/squad" ] && [ -d "$KIT/install" ] && [ -d "$KIT/templates" ] && ! grep -rnIE -e "${BA_PAT[$1]}" "$KIT/squad" "$KIT/install" "$KIT/templates"; }
ba_sample_hit() { printf '%s\n' "${BA_SAMPLE[$1]}" > "$BA/sample$1"; grep -nIE -e "${BA_PAT[$1]}" "$BA/sample$1"; }
for ba_i in "${!BA_PAT[@]}"; do
  check "bot-account AC9 — no match for /${BA_PAT[$ba_i]}/ in squad/, install/, templates/" "ba_tree_clean $ba_i"
done
for ba_i in "${!BA_PAT[@]}"; do
  check "bot-account AC10 — /${BA_PAT[$ba_i]}/ matches its sample line" "ba_sample_hit $ba_i"
done
printf '%s\n' 'TRUSTED = frozenset({"OWNER", "MEMBER", "COLLABORATOR"})' 'if author_association in TRUSTED:' > "$BA/trusted-sample"
check "bot-account AC9 — a trust set including COLLABORATOR does not match the OWNER pattern" "! grep -nIE -e \"\${BA_PAT[4]}\" '$BA/trusted-sample'"

# =================================================================================
# 11-16. docs/manual-setup.md
# =================================================================================
BA_MS="$KIT/docs/manual-setup.md"
BA_HEAD='### A dedicated bot account (optional)'
BA_SEC="$BA/bot-section.md"
awk -v h="$BA_HEAD" '$0 == h { on = 1; print; next } on && /^#/ { exit } on { print }' "$BA_MS" > "$BA_SEC"
grep -E '^\| 5\.3 \|' "$BA_MS" > "$BA/row53.md" || true
BA_53='create a [fine-grained token](https://github.com/settings/personal-access-tokens/new) with access to **your repo only**, and permissions Contents, Issues, Pull requests: *Read and write*, Actions: *Read*.'
check "bot-account AC11 — step 5.3 keeps the fine-grained token recipe" "ba_has '$BA/row53.md' '$BA_53'"
check "bot-account AC11 — step 5.3 says 'Or use a dedicated bot account'" "ba_has '$BA/row53.md' 'Or use a dedicated bot account'"
check "bot-account AC11 — step 5.3 links #a-dedicated-bot-account-optional" "ba_has '$BA/row53.md' '](#a-dedicated-bot-account-optional)'"
check "bot-account AC11 — the line '### A dedicated bot account (optional)' exists" "ba_hasx '$BA_MS' '$BA_HEAD'"
ba_placed() {
  local s5 s6 h
  s5="$(grep -n '^## 5\.' "$BA_MS" | head -1 | cut -d: -f1)"; s6="$(grep -n '^## 6\.' "$BA_MS" | head -1 | cut -d: -f1)"
  h="$(grep -nxF -- "$BA_HEAD" "$BA_MS" | head -1 | cut -d: -f1)"
  [ -n "$s5" ] && [ -n "$s6" ] && [ -n "$h" ] && [ "$s5" -lt "$h" ] && [ "$h" -lt "$s6" ] &&
    sed -n "${s5},${h}p" "$BA_MS" | grep -qE '^\| 5\.4 \|' &&
    ! sed -n "${h},${s6}p" "$BA_MS" | grep -qE '^\| 5\.[0-9]+ \|'
}
check "bot-account AC11 — the bot section sits after section 5's table, before '## 6.'" "ba_placed"

check "bot-account AC12 — the bot section contains 'optional'" "ba_has '$BA_SEC' 'optional'"
check "bot-account AC12 — the bot section contains 'recommended for public repos'" "ba_has '$BA_SEC' 'recommended for public repos'"
check "bot-account AC12 — says comments, labels, branches and PRs show the bot account's login" \
  "ba_says '$BA_SEC' 'comments' 'labels' 'branches' '\\bPRs?\\b|pull requests' 'login' 'bot account'"
check "bot-account AC12 — says commits keep the agentic-squad identity either way" "ba_says '$BA_SEC' 'commits' 'agentic-squad'"

check "bot-account AC13 — contains 'machine account'" "ba_has '$BA_SEC' 'machine account'"
check "bot-account AC13 — links GitHub's terms of service" "ba_has '$BA_SEC' '](https://docs.github.com/en/site-policy/github-terms/github-terms-of-service)'"
check "bot-account AC13 — contains 'two-factor'" "ba_has '$BA_SEC' 'two-factor'"
check "bot-account AC13 — contains 'Settings → Collaborators'" "ba_has '$BA_SEC' 'Settings → Collaborators'"
check "bot-account AC13 — contains '**Write**'" "ba_has '$BA_SEC' '**Write**'"
check "bot-account AC13 — contains 'accept the invitation'" "ba_has '$BA_SEC' 'accept the invitation'"
check "bot-account AC13 — in order: machine account, two-factor, Settings → Collaborators, **Write**, accept the invitation" \
  "ba_order '$BA_SEC' 'machine account' 'two-factor' 'Settings → Collaborators' '**Write**' 'accept the invitation'"
check "bot-account AC13 — says Triage and Read cannot push, Maintain and Admin are more than needed" \
  "ba_says_cs '$BA_SEC' 'Triage' '\\bRead\\b' 'push' 'Maintain' 'Admin'"
check "bot-account AC13 — accept the invitation while signed in as the bot account" "ba_says '$BA_SEC' 'accept the invitation' 'signed in as'"

check "bot-account AC14 — contains 'classic token'" "ba_has '$BA_SEC' 'classic token'"
check "bot-account AC14 — contains the scopes \`repo\` and \`read:org\`" "ba_has '$BA_SEC' '\`repo\`' && ba_has '$BA_SEC' '\`read:org\`'"
check "bot-account AC14 — links https://github.com/settings/tokens/new" "ba_has '$BA_SEC' 'https://github.com/settings/tokens/new'"
check "bot-account AC14 — personal repo: a classic token, scopes repo and read:org" "ba_says '$BA_SEC' 'personal' 'classic' 'read:org'"
check "bot-account AC14 — personal repo: says a fine-grained token cannot reach a repo where the account is only a collaborator" \
  "ba_says '$BA_SEC' 'fine-grained' 'cannot|can.t|not' 'only' 'collaborator'"
check "bot-account AC14 — organization member: a fine-grained token, resource owner the organization" \
  "ba_says '$BA_SEC' 'member' 'organi[sz]ation' 'fine-grained' 'resource owner'"
check "bot-account AC14 — contains 'Only select repositories'" "ba_has '$BA_SEC' 'Only select repositories'"
check "bot-account AC14 — organization member: same permissions as step 5.3" "ba_says '$BA_SEC' 'fine-grained' '5\\.3|Contents, Issues, Pull requests'"
check "bot-account AC14 — organization member: an organization admin may have to approve it" "ba_says '$BA_SEC' 'admin' 'approv'"
check "bot-account AC14 — outside collaborator: a classic token" "ba_says '$BA_SEC' 'outside collaborator' 'classic'"
check "bot-account AC14 — says to set an expiry date" "ba_says '$BA_SEC' 'expir'"
check "bot-account AC14 — says not to add workflow, delete_repo or any admin: scope" \
  "ba_says '$BA_SEC' 'workflow' 'delete_repo' 'admin:' '\\bnot\\b|\\bnever\\b|\\bno\\b|don.t'"

check "bot-account AC15 — contains 'can reach every repository the bot account can reach'" "ba_has '$BA_SEC' 'can reach every repository the bot account can reach'"
check "bot-account AC15 — the bot account owns no repository and is a collaborator on this repo only" \
  "ba_says '$BA_SEC' 'owns? no repositor|owns? nothing|no repositor(y|ies) of its own|not own any repositor' 'collaborator' 'only'"
check "bot-account AC15 — any account can still comment, open issues and fork on public repos" \
  "ba_says '$BA_SEC' 'comment' 'issues' 'fork' 'public'"
check "bot-account AC15 — a fine-grained token keeps read-only access to all public repositories" \
  "ba_says '$BA_SEC' 'fine-grained' 'read-only' 'public repositor'"

check "bot-account AC16 — the bots' comments come as COLLABORATOR (or MEMBER), yours stay OWNER" "ba_says_cs '$BA_SEC' 'COLLABORATOR' 'MEMBER' 'OWNER'"
check "bot-account AC16 — contains 'branch protection'" "ba_has '$BA_SEC' 'branch protection'"
check "bot-account AC16 — admin bypass does not cover the bot account: release merge or tag push can be refused" \
  "ba_says '$BA_SEC' 'branch protection' 'bypass' 'release' 'merge|tag'"
check "bot-account AC16 — contains 'revoke'" "ba_has '$BA_SEC' 'revoke'"
check "bot-account AC16 — to switch, run step 5.4 again with the new token, then revoke the old one" "ba_says '$BA_SEC' '5\\.4' 'revoke'"
check "bot-account AC16 — to go back, do the same with your own fine-grained token" "ba_says '$BA_SEC' '\\bback\\b' 'fine-grained'"

# =================================================================================
# 17-18. Quick start, how it works, README
# =================================================================================
grep -E '^\| GitHub \|' "$KIT/docs/quick-start.md" > "$BA/qs-row.md" || true
check "bot-account AC17 — quick start GitHub row: no 'Create a token limited to your repo'" "[ -s '$BA/qs-row.md' ] && ba_lacks '$BA/qs-row.md' 'Create a token limited to your repo'"
check "bot-account AC17 — quick start GitHub row: the token is never displayed" "ba_has '$BA/qs-row.md' 'never displayed'"
check "bot-account AC17 — quick start GitHub row: contains 'limited to your repo'" "ba_has '$BA/qs-row.md' 'limited to your repo'"
check "bot-account AC17 — quick start GitHub row: contains 'collaborator on that repo only'" "ba_has '$BA/qs-row.md' 'collaborator on that repo only'"
check "bot-account AC17 — quick start GitHub row: contains 'bot account'" "ba_has '$BA/qs-row.md' 'bot account'"
check "bot-account AC17 — quick start GitHub row: links manual-setup.md#a-dedicated-bot-account-optional" "ba_has '$BA/qs-row.md' 'manual-setup.md#a-dedicated-bot-account-optional'"
check "bot-account AC17 — quick start GitHub row: contains 'recommended for public repos'" "ba_has '$BA/qs-row.md' 'recommended for public repos'"

awk '/^- \*\*Least privilege\.\*\*/ { on = 1; print; next } on && (/^- / || /^[[:space:]]*$/ || /^#/) { exit } on { print }' \
  "$KIT/docs/how-it-works.md" > "$BA/least.md"
check "bot-account AC18 — how it works: the Least privilege bullet exists" "[ -s '$BA/least.md' ]"
check "bot-account AC18 — how it works: no longer just 'The bots' GitHub token works on one repo only.'" \
  "[ -s '$BA/least.md' ] && ! tr '\\n' ' ' < '$BA/least.md' | grep -qF \"The bots' GitHub token works on one repo only.\""
check "bot-account AC18 — how it works: the bullet contains 'bot account'" "ba_has '$BA/least.md' 'bot account'"
check "bot-account AC18 — how it works: one repo for writing, fine-grained token or collaborator bot account" \
  "ba_says '$BA/least.md' 'writ' 'fine-grained' 'bot account' 'collaborator' 'only'"
awk '/^## Security model/ { on = 1; next } on && /^## / { exit } on { print }' "$KIT/README.md" > "$BA/security.md"
check "bot-account AC18 — README: no '**fine-grained and limited to one repo**'" "[ -s '$BA/security.md' ] && ba_lacks '$BA/security.md' '**fine-grained and limited to one repo**'"
check "bot-account AC18 — README: the Security model contains 'bot account'" "ba_has '$BA/security.md' 'bot account'"
check "bot-account AC18 — README: one repo for writing, fine-grained token or collaborator bot account" \
  "grep -F 'bot account' '$BA/security.md' | grep -F 'fine-grained' | grep -F 'collaborator' | grep -qiF 'writ'"

# =================================================================================
# 19. The install skill
# =================================================================================
awk '/^## 5\./ { s5 = 1 } s5 && /^\*\*GitHub\.\*\*/ { on = 1 } on && /^## / { exit } on { print }' \
  "$KIT/.claude/skills/install-squad/SKILL.md" > "$BA/skill.md"
python3 -c '
import re, sys
t = open(sys.argv[1], encoding="utf-8").read()
t = t[len("**GitHub.**"):] if t.startswith("**GitHub.**") else ""
m = re.search(r"\.(\s|$)", t)
print((t[:m.start() + 1] if m else t).replace("\n", " "))' "$BA/skill.md" > "$BA/skill-open.md"
check "bot-account AC19 — skill: still contains 'Only select repositories'" "ba_has '$BA/skill.md' 'Only select repositories'"
check "bot-account AC19 — skill: still contains the fine-grained permissions" "ba_has '$BA/skill.md' 'Contents, Issues, Pull requests: *Read and write*; Actions: *Read*'"
check "bot-account AC19 — skill: contains 'bot account', 'public' and the bot section link" \
  "ba_has '$BA/skill.md' 'bot account' && ba_has '$BA/skill.md' 'public' && ba_has '$BA/skill.md' 'docs/manual-setup.md#a-dedicated-bot-account-optional'"
check "bot-account AC19 — skill: asks own token or dedicated bot account, before the fine-grained recipe" \
  "ba_order '$BA/skill.md' 'dedicated bot account' 'Only select repositories' && ba_says '$BA/skill.md' 'own token' 'dedicated bot account' 'public'"
check "bot-account AC19 — skill: after gh-login.sh, check that no ⚠️ line was printed" "ba_says '$BA/skill.md' 'gh-login' '⚠️'"
check "bot-account AC19 — skill: the gh-login.sh <repo> command line is unchanged" \
  "ba_has '$BA/skill.md' \"ssh -t -p <port> <user@host> 'sudo -iu orca bash ~/gh-login.sh <repo>'\""
check "bot-account AC19 — skill: opening sentence no longer says 'fine-grained token limited to the one repo'" \
  "[ -s '$BA/skill-open.md' ] && ba_lacks '$BA/skill-open.md' 'fine-grained token limited to the one repo'"
check "bot-account AC19 — skill: opening sentence contains 'collaborator on that repo only'" "ba_has '$BA/skill-open.md' 'collaborator on that repo only'"

# =================================================================================
# 20. The squad's own comments: both authors
# =================================================================================
# #45 changed this check, on owner decision
# (https://github.com/yoanbernabeu/agentic-squad/issues/45#issuecomment-7886412986): COMMON.md may
# hold the trusted authors as a placeholder, so its sentence is read as rendered for GitHub (the
# dev SOUL, which appends COMMON.md), in the frozen #45 GitHub renders and in a fresh render of the
# current code made as #45 AC23 makes it. docs/squad.md is still read as the source file.
ba_render() { # case, example|template: renders into $BA/r20/<case>/squad
  local d="$BA/r20/$1"; rm -rf "$d"; mkdir -p "$d/ld"
  case "$2" in template) cp -R "$KIT/templates/.factory" "$d/ld/" ;; *) cp -R "$KIT/examples/la-douloureuse/.factory" "$d/ld/" ;; esac
  (cd "$d" && HOME="$d/home" python3 "$KIT/squad/render.py" --project ld --out squad \
      --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad) > /dev/null 2>&1 || true
}
ba_render example example; ba_render template template
ba_ac20() { # label, file
  check "bot-account AC20 — $1: the OWNER-only sentence is gone" "[ -f '$2' ] && ! grep -E 'own comments come as \`OWNER\`( and are shown)?\\.' '$2'"
  check "bot-account AC20 — $1: says 'own comments come as'" "grep -F 'own comments come as' '$2'"
  check "bot-account AC20 — $1: every such line names \`COLLABORATOR\`/\`MEMBER\`" \
    "[ -f '$2' ] && ! { grep -F 'own comments come as' '$2' | grep -vF '\`COLLABORATOR\`/\`MEMBER\`'; }"
}
for ba_b in example template; do
  ba_ac20 "squad/bots/COMMON.md as rendered for GitHub (frozen #45 $ba_b render)" "$KIT/tests/fixtures/45-github-render.$ba_b/bots/dev/SOUL.md"
  ba_ac20 "squad/bots/COMMON.md as rendered for GitHub (fresh $ba_b render)" "$BA/r20/$ba_b/squad/bots/dev/SOUL.md"
done
ba_ac20 docs/squad.md "$KIT/docs/squad.md"
