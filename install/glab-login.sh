#!/usr/bin/env bash
# Sign glab in (as the orca user) to a GitLab instance with a token typed at the keyboard, never
# displayed: a project access token, or the personal access token of a bot account that is a
# Developer member of the project (see docs/manual-setup.md#on-gitlab).
# Usage: glab-login.sh <group/project> [<url>]
#   <group/project>  used in the prompt, and to check the token can push there
#   <url>            the instance, https://<host>[:<port>][/<path>] (default https://gitlab.com)
# The token goes to glab on its stdin only: never in a command line, the environment, the output
# or a file of a repo. glab keeps it in its own config (mode 0600, folder 0700).
set -euo pipefail

project="${1:-}"
given="${2:-}"
[ -n "$given" ] || given="https://gitlab.com"
url="${given%"${given##*[!/]}"}"   # trailing / removed, nothing else rewritten

# The same rule as the forge helper's (squad forge, GitLabURLOK): https://<host>[:<port>][/<path>], port 1-65535.
url_ok() {
  local LC_ALL=C
  [[ "$1" =~ ^https://[A-Za-z0-9.-]+(:([1-9][0-9]{0,4}))?(/[A-Za-z0-9._~-]+)*$ ]] || return 1
  [ -z "${BASH_REMATCH[2]}" ] || [ "${BASH_REMATCH[2]}" -le 65535 ]
}
if ! url_ok "$url"; then
  case "$url" in
    http://*) echo "Invalid GitLab url: $given (only https; expected https://<host>[:<port>][/<path>])" >&2 ;;
    *) echo "Invalid GitLab url: $given (expected https://<host>[:<port>][/<path>])" >&2 ;;
  esac
  exit 2
fi
rest="${url#https://}"
host="${rest%%/*}"
echo "GitLab: $url (host $host)"

# A project path the checks can use: group/project, subgroups allowed, no . or .. part.
project_ok() {
  local LC_ALL=C part
  [[ "$1" =~ ^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+$ ]] && [[ "$1" != -* ]] || return 1
  IFS=/ read -ra parts <<< "$1"
  for part in "${parts[@]}"; do
    [ "$part" != . ] && [ "$part" != .. ] || return 1
  done
}
label="your project"
if project_ok "$project"; then label="$project"; else project=""; fi

token=""
read -rsp "Paste the GitLab token for $label (a project access token, or your bot account's), then Enter: " token || true
echo
if [ -z "$token" ]; then
  unset token
  echo "No token given: nothing was signed in." >&2
  exit 1
fi
if ! printf '%s' "$token" | glab auth login --hostname "$host" --stdin --git-protocol https --api-protocol https; then
  unset token
  echo "❌ glab could not sign in to $host." >&2
  exit 1
fi
unset token

# Pushes over https use glab's stored token, never a file of the repo.
git config --global --replace-all "credential.https://$host.helper" ''
git config --global --add "credential.https://$host.helper" '!glab auth git-credential'
git config --global user.name  >/dev/null || git config --global user.name  "agentic-squad"
git config --global user.email >/dev/null || git config --global user.email "agentic-squad@users.noreply.${host%%:*}"

# glab's config holds the token: readable by the orca user only.
conf="${XDG_CONFIG_HOME:-$HOME/.config}/glab-cli"
if [ -d "$conf" ]; then
  chmod 700 "$conf"
  if [ -f "$conf/config.yml" ]; then chmod 600 "$conf/config.yml"; fi
fi

# Advice only, never stops the script: the token's scopes, and whether it can push to the project.
tok_json="$(glab api --hostname "$host" "$url/api/v4/personal_access_tokens/self" 2>/dev/null)" || tok_json=""
printf '%s' "$tok_json" | python3 -c '
import json, sys
try:
    scopes = json.loads(sys.stdin.read()).get("scopes")
except Exception:
    scopes = None
if not isinstance(scopes, list) or not all(isinstance(s, str) for s in scopes):
    print("⚠️  Could not read this token\x27s scopes: check by hand that it has api and write_repository only.")
    sys.exit(0)
missing = [s for s in ("api", "write_repository") if s not in scopes]
extra = [s for s in scopes if s not in ("api", "read_api", "read_repository", "write_repository")]
if missing:
    print("⚠️  This token lacks " + ", ".join(missing) + ": the bots need api and write_repository. Make a new token with both, then run this script again.")
if extra:
    print("⚠️  This token has scopes the squad does not need: " + ", ".join(extra) + ". Make a new token with api and write_repository only, then run this script again.")
' || echo "⚠️  Could not read this token's scopes: check by hand that it has api and write_repository only."

if [ -n "$project" ]; then
  level=""
  if proj_json="$(glab api --hostname "$host" "$url/api/v4/projects/${project//\//%2F}" 2>/dev/null)"; then
    level="$(printf '%s' "$proj_json" | python3 -c '
import json, sys
try:
    p = json.loads(sys.stdin.read()).get("permissions") or {}
    levels = [a.get("access_level") for a in (p.get("project_access"), p.get("group_access")) if isinstance(a, dict)]
    levels = [n for n in levels if isinstance(n, int) and not isinstance(n, bool)]
    print(max(levels) if levels else "")
except Exception:
    print("")
' 2>/dev/null)" || level=""
  fi
  if [ -z "$level" ] || [ "$level" -lt 30 ]; then
    echo "⚠️  This token cannot push to $project, or the check failed: it needs the Developer role on the project (or higher). Give the project access token or the bot account that role, then run this script again. See docs/manual-setup.md#on-gitlab."
  fi
fi

echo "✅ GitLab signed in: $host."
