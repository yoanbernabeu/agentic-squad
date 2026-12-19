#!/usr/bin/env bash
# Sign gh in (as the orca user) with a token typed at the keyboard, never displayed: your fine-grained token, or a dedicated bot account's token (see docs/manual-setup.md).
# Usage: gh-login.sh [<owner/repo>]   (used in the prompt, and to check the account can push there)
set -euo pipefail
repo="${1:-your repo}"
read -rsp "Paste the GitHub token for $repo (yours, or your bot account's), then Enter: " token; echo
printf '%s' "$token" | gh auth login --hostname github.com --with-token
unset token
gh auth setup-git
gh config set git_protocol https
gh auth status
# Can the signed-in account (whoever it is) push to the repo? Advice only: never stops the script.
if [[ "${1:-}" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] && [[ "$1" != -* ]]; then
  r_owner="${1%%/*}" r_name="${1#*/}"
  if [ "$r_owner" != . ] && [ "$r_owner" != .. ] && [ "$r_name" != . ] && [ "$r_name" != .. ]; then
    push="" push_rc=0
    push="$(gh api "repos/$1" --jq .permissions.push 2>/dev/null)" || push_rc=$?
    if [ "$push_rc" -ne 0 ] || [ "$push" != true ]; then
      echo "⚠️  This token cannot push to $1, or the check failed. For a bot account: invite it as a collaborator with the Write role, accept the invitation while signed in as that account, then run this script again. See docs/manual-setup.md, step 5.3."
    fi
  fi
fi
git config --global user.name  >/dev/null || git config --global user.name  "agentic-squad"
git config --global user.email >/dev/null || git config --global user.email "agentic-squad@users.noreply.github.com"
echo "✅ GitHub signed in."
