# Read the lanes from the base branch: a PR cannot widen its own lane.
# The PR that adds the profile has none on its base: fall back to the defaults.
git show "$BASE:.factory/project.yaml" > /tmp/project.yaml 2>/dev/null || echo '{}' > /tmp/project.yaml
specs=$(yq '.paths.specs // "specs/"' /tmp/project.yaml)
tests=$(yq '.paths.tests // "tests/"' /tmp/project.yaml)
protected=$(yq '(.paths.protected // [".github/", ".factory/"]) | join("|")' /tmp/project.yaml)
esc() { printf '%s' "$1" | sed 's/[.[\*^$()+?{}]/\\&/g'; }
s=$(esc "$specs"); t=$(esc "$tests"); p=$(esc "$protected"); p=${p//\\|/|}
echo "Lanes: specs=$specs tests=$tests protected=$protected"

squad=false; case "${REF:-}" in factory/*) squad=true ;; esac
echo "Squad branch: $squad"

# Commits already on the base branch (brought in by a merge or a rebase) are not the PR's.
tip=$(git rev-parse -q --verify "origin/${BASE_REF:-}^{commit}" 2>/dev/null || true)

status=0
for sha in $(git rev-list --reverse "$BASE..$HEAD" ${tip:+--not "$tip"}); do
  role=$(git log -1 --format='%(trailers:key=Factory-Role,valueonly)' "$sha" | head -n1 | tr -d '[:space:]')
  case "$role" in
    spec|tests|dev) lane=$role; who=$role ;;
    *)
      [ -n "$role" ] && echo "::warning::Unknown role '$role' on ${sha:0:7}"
      [ "$squad" = true ] || continue
      lane=dev; who="${role:-no role}" ;;
  esac
  subject=$(git log -1 --format='%s' "$sha")
  files=$(git diff-tree --no-commit-id --name-only -r "$sha")
  case "$lane" in
    spec)  bad=$(echo "$files" | grep -Ev "^$s" || true) ;;
    tests) bad=$(echo "$files" | grep -Ev "^$t" || true) ;;
    dev)   bad=$(echo "$files" | grep -E "^($s|$t|$p)" || true) ;;
  esac
  if [ -n "$bad" ]; then
    echo "::error::Commit ${sha:0:7} ($who) \"$subject\" leaves its lane:"
    echo "$bad" | sed 's/^/  - /'
    status=1
  else
    echo "✅ ${sha:0:7} ($who) \"$subject\""
  fi
done
exit $status

