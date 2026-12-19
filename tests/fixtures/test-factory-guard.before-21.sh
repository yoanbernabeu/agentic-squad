echo "factory-guard"
yq '.jobs.guard.steps[1].run' "$KIT/templates/.github/workflows/factory-guard.yml" > "$TMP/guard.sh"
G="$TMP/repo"; git init -q -b main "$G"; cd "$G"
git config user.email t@t; git config user.name t
mkdir -p .factory docs/specs src tests
printf 'paths:\n  specs: docs/specs/\n  tests: tests/\n  protected: [.github/, .factory/]\n' > .factory/project.yaml
git add -A; git commit -qm init; BASE=$(git rev-parse HEAD)
commit() { # role, file
  mkdir -p "$(dirname "$2")"; echo x >> "$2"; git add -A
  git commit -qm "change $2" -m "Factory-Role: $1"
}
guard() { BASE="$BASE" HEAD="$(git rev-parse HEAD)" bash "$TMP/guard.sh"; }
branch() { git checkout -q "$BASE" 2>/dev/null; git checkout -q -B "t$RANDOM"; }

# The PR that adds the profile has none on its base: the guard falls back to the defaults.
git checkout -q -b noprofile "$BASE"; git rm -rq .factory; git commit -qm "no profile"; NOPROF=$(git rev-parse HEAD)
commit dev src/x.js; mkdir -p .factory; printf 'paths: {}\n' > .factory/project.yaml; git add -A; git commit -qm "add profile"
check "PR adding the profile passes" "BASE=$NOPROF HEAD=\$(git rev-parse HEAD) bash '$TMP/guard.sh'"
commit dev tests/x.test.js
check "default lanes apply without a base profile" "! BASE=$NOPROF HEAD=\$(git rev-parse HEAD) bash '$TMP/guard.sh'"

branch; commit spec docs/specs/1-a.md; commit tests tests/a.test.js; commit dev src/a.js
check "allows each role in its lane" "guard"
branch; commit dev tests/a.test.js
check "blocks dev touching tests" "! guard"
branch; commit dev docs/specs/1-a.md
check "blocks dev touching specs (custom folder)" "! guard"
branch; commit dev .github/workflows/ci.yml
check "blocks dev touching a protected path" "! guard"
branch; commit tests src/a.js
check "blocks tests touching code" "! guard"
branch; commit spec specs/1-a.md
check "blocks spec outside the configured folder" "! guard"
branch; mkdir -p src; echo y >> src/b.js; git add -A; git commit -qm "human change"
check "ignores commits without a role" "guard"
check "allows a roleless code commit on a squad branch" "REF=factory/1-a guard"
plain() { mkdir -p "$(dirname "$1")"; echo y >> "$1"; git add -A; git commit -qm "change $1" ${2:+-m "Factory-Role: $2"}; }
branch; plain tests/a.test.js
check "ignores a roleless tests commit on your own branch" "REF=fix/typo guard"
check "blocks a roleless tests commit on a squad branch" "! REF=factory/1-a guard"
branch; plain docs/specs/1-a.md
check "blocks a roleless spec commit on a squad branch" "! REF=factory/1-a guard"
branch; plain .github/workflows/ci.yml
check "blocks a roleless protected commit on a squad branch" "! REF=factory/1-a guard"
branch; plain tests/a.test.js qa
check "blocks an unknown role touching tests on a squad branch" "! REF=factory/1-a guard"
branch; commit spec docs/specs/1-a.md; commit tests tests/a.test.js; commit dev src/a.js
check "allows each role in its lane on a squad branch" "REF=factory/1-a guard"
# The base branch moved on (your own commit to the tests), and the squad branch caught up with it.
git checkout -q -B moved "$BASE"; plain tests/yours.test.js; MOVED=$(git rev-parse HEAD)
git update-ref refs/remotes/origin/main "$MOVED"
branch; commit dev src/a.js; git merge -q --no-edit "$MOVED"
check "ignores base-branch commits merged into a squad branch" "REF=factory/1-a BASE_REF=main guard"
commit dev tests/a.test.js
check "still blocks dev touching tests after catching up" "! REF=factory/1-a BASE_REF=main guard"
git update-ref -d refs/remotes/origin/main
