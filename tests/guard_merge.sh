# Acceptance tests for #48: the guard checks merge commits on what their author changed on top
# of git's own merge. Sourced by tests/test.sh after tests/trailer_placement.sh, which provides
# KIT, TMP, check/ok/ko and $TMP/checks.txt (the result of every check run so far).
#
# Each case builds its own branches in a throwaway repo: a "base" branch that moved on (its tip
# is set as the remote-tracking ref of BASE_REF, as the existing catch-up check does, so its
# commits are skipped) and a squad branch that merges it. Nothing reads the kit's git history.

echo "factory-guard: merge commits (#48)"
GM="$TMP/gm"; mkdir -p "$GM"
GM_TPL="$KIT/templates/.github/workflows/factory-guard.yml"
GM_HINT='Factory-Role line found but not parsed as a trailer: move it into the final trailer block'
GM_BR=main   # BASE_REF of every run; its remote-tracking ref is set per case
# The guard keeps the base profile in /tmp/project.yaml: give it a private path, as
# tests/trailer_placement.sh does, so runs on the same machine never share it.
yq '.jobs.guard.steps[1].run' "$GM_TPL" > "$GM/guard.orig.sh"
sed "s#/tmp/project.yaml#$GM/project.yaml#g" "$GM/guard.orig.sh" > "$GM/guard.sh"
sed -n '1,/^name:/p' "$GM_TPL" > "$GM/header.txt"

# --- The throwaway repo ------------------------------------------------------------------------
R="$GM/repo"; git init -q -b trunk "$R"
git -C "$R" config user.email t@t; git -C "$R" config user.name t
git -C "$R" config merge.conflictstyle merge
mkdir -p "$R/.factory" "$R/.github/workflows" "$R/docs/specs" "$R/src" "$R/tests"
printf 'paths:\n  specs: docs/specs/\n  tests: tests/\n  protected: [.github/, .factory/]\n' > "$R/.factory/project.yaml"
echo init > "$R/src/a.js"; echo init > "$R/tests/a.test.js"; echo init > "$R/docs/specs/1-a.md"
echo init > "$R/.github/workflows/ci.yml"
git -C "$R" add -A; git -C "$R" commit -qm init; GM_INIT=$(git -C "$R" rev-parse HEAD)
GM_REAL_GIT=$(command -v git)

gm_n=0
# gm_branch NAME_VAR: a fresh branch from the initial commit, its name stored in NAME_VAR.
gm_branch() { gm_n=$((gm_n + 1)); printf -v "$1" 'gm%s-%s' "$1" "$gm_n"; git -C "$R" checkout -q -B "${!1}" "$GM_INIT"; }
# gm_set FILE TEXT: the file holds one line, TEXT (staged).
gm_set() { mkdir -p "$R/$(dirname "$1")"; printf '%s\n' "$2" > "$R/$1"; git -C "$R" add -A; }
# gm_commit SUBJECT [ROLE]: commit what is staged, with a final-block Factory-Role trailer.
gm_commit() { git -C "$R" commit -q -m "$1" ${2:+-m "Factory-Role: $2"}; }
# gm_change FILE TEXT [ROLE]: one commit setting FILE to TEXT.
gm_change() { gm_set "$1" "$2"; gm_commit "change $1" "${3:-}"; }
# gm_base: a fresh base branch from the initial commit (GM_UP), set as the remote-tracking
# branch of BASE_REF. Then commit to it, then gm_squad.
gm_base() { gm_branch GM_UP; }
# gm_squad: a fresh squad branch from the initial commit (GM_SQ); records the base tip.
gm_squad() {
  GM_UP_TIP=$(git -C "$R" rev-parse "$GM_UP")
  git -C "$R" update-ref "refs/remotes/origin/$GM_BR" "$GM_UP_TIP"
  gm_branch GM_SQ
}
# gm_merge_start BRANCH...: merge without committing; every conflicted file is resolved to the
# line "resolved". Then add extra changes, then gm_merge_commit.
gm_merge_start() {
  git -C "$R" merge -q --no-ff --no-commit "$@" >/dev/null 2>&1 || true
  local f
  for f in $(git -C "$R" diff --name-only --diff-filter=U); do gm_set "$f" resolved; done
  git -C "$R" add -A
}
# gm_merge_commit [ROLE]: commit the merge; with a role, subject "merge the base branch" and a
# final-block trailer; without one, the message git prepared (what `git merge --no-edit` writes).
gm_merge_commit() {
  if [ -n "${1:-}" ]; then gm_commit "merge the base branch" "$1"
  else git -C "$R" commit -q --no-edit; fi
  gm_sha
}
# gm_sha: GM_SHA7 / GM_SUBJ of HEAD.
gm_sha() { GM_SHA7=$(git -C "$R" rev-parse --short=7 HEAD); GM_SUBJ=$(git -C "$R" log -1 --format=%s); }
# gm_run REF [PATH_PREFIX]: run the guard on HEAD; output in $GM/out, exit code in $GM/out.rc.
gm_run() {
  if (cd "$R" && PATH="${2:+$2:}$PATH" BASE="$GM_INIT" HEAD="$(git rev-parse HEAD)" REF="$1" BASE_REF="$GM_BR" \
        bash "$GM/guard.sh") > "$GM/out" 2>&1
  then echo 0 > "$GM/out.rc"; else echo $? > "$GM/out.rc"; fi
}
F=factory/1-a
rc0()    { [ "$(cat "$GM/out.rc")" = 0 ]; }
rc1()    { [ "$(cat "$GM/out.rc")" = 1 ]; }
has()    { grep -qxF -- "$1" "$GM/out"; }
files()  { grep '^  - ' "$GM/out" || true; }          # every file line of the run
only_files() { [ "$(files)" = "$(printf '  - %s\n' "$@")" ]; }
leaves() { has "::error::Commit $GM_SHA7 ($1) \"$GM_SUBJ\" leaves its lane:"; }
passed() { has "✅ $GM_SHA7 ($1) \"$GM_SUBJ\""; }
octopus(){ has "::error::Commit $GM_SHA7 ($1) \"$GM_SUBJ\" is an octopus merge ($2 parents): the guard cannot check it, merge one branch at a time"; }
too_old(){ has "::error::Commit $GM_SHA7 ($1) \"$GM_SUBJ\" is a merge commit and git $2 is too old to check it: git 2.36 or later is needed"; }
line_of(){ grep -nxF -- "$1" "$GM/out" | head -1 | cut -d: -f1; }

# A stub git, first in PATH: answers `git version` (and --version) with the given text, passes
# every other call to the real git.
gm_stub() { # DIR VERSION_TEXT
  mkdir -p "$1"
  cat > "$1/git" <<EOF
#!/usr/bin/env bash
case "\${1:-}" in version|--version) echo "git version $2"; exit 0 ;; esac
exec "$GM_REAL_GIT" "\$@"
EOF
  chmod +x "$1/git"
}
gm_stub "$GM/git-2.35.1" "2.35.1"
gm_stub "$GM/git-unknown" "unknown"
gm_stub "$GM/git-apple" "2.39.3 (Apple Git-146)"
gm_stub "$GM/git-2.36.0" "2.36.0"

# Scenarios used by several criteria ----------------------------------------------------------
# sc_conflict FILE SQUAD_ROLE MERGE_ROLE: the squad branch (a SQUAD_ROLE commit) and the base
# branch both change FILE; the base branch also adds tests/b.test.js, src/m.js and a protected
# file, which the merge brings in. The merge, with MERGE_ROLE (empty: no role), resolves FILE.
sc_conflict() { sc_conflict_start "$1" "$2"; gm_merge_commit "${3:-}"; }
sc_conflict_start() { # FILE SQUAD_ROLE: the same, merge not committed yet
  gm_base; gm_change "$1" base; gm_change tests/b.test.js base; gm_change src/m.js base
  gm_change .github/workflows/base.yml base
  gm_squad; gm_change "$1" squad "$2"
  gm_merge_start "$GM_UP"
}
# sc_clean SQUAD_ROLE SQUAD_FILE: the squad branch has a SQUAD_ROLE commit to SQUAD_FILE; the
# base branch changes tests/, .github/ and src/m.js; the merge starts with no conflict.
sc_clean() {
  gm_base; gm_change tests/yours.test.js base; gm_change .github/workflows/x.yml base; gm_change src/m.js base
  gm_squad; gm_change "$2" squad "$1"
  gm_merge_start "$GM_UP"
}

# --- AC1 ----------------------------------------------------------------------------------------
check "#48 AC1 — the guard lists a merge's files with git show --remerge-diff --no-renames --format= --name-only" \
  "grep -E 'git show ' '$GM/guard.orig.sh' | grep -F -- '--remerge-diff' | grep -F -- '--no-renames' | grep -F -- '--format=' | grep -qF -- '--name-only'"
sc_conflict tests/a.test.js tests dev; gm_run "$F"
check "#48 AC1 — only the files the merge's author changed are checked, never those brought in from the base branch" \
  "rc1 && only_files tests/a.test.js"

# --- AC2 ----------------------------------------------------------------------------------------
sc_clean dev src/b.js; gm_merge_commit dev; gm_run "$F"
check "#48 AC2 — a clean dev merge of a base branch that changed tests/ and .github/ passes" "rc0"
check "#48 AC2 — the clean merge gets its ✅ (dev) line" "passed dev"

# --- AC3 ----------------------------------------------------------------------------------------
sc_conflict tests/a.test.js tests tests; gm_run "$F"
check "#48 AC3 — a tests merge resolving a conflict in tests/a.test.js passes" "rc0 && passed tests"
sc_conflict src/a.js dev dev; gm_run "$F"
check "#48 AC3 — a dev merge resolving a conflict in src/a.js passes" "rc0 && passed dev"

# --- AC4 ----------------------------------------------------------------------------------------
sc_conflict tests/a.test.js tests dev; gm_run "$F"
check "#48 AC4 — an out-of-lane conflict resolution fails (exit 1)" "rc1"
check "#48 AC4 — an out-of-lane conflict resolution fails with the usual error" "leaves dev && has '  - tests/a.test.js'"
check "#48 AC4 — no other file of the merge is listed" "only_files tests/a.test.js"
gm_run fix/typo
check "#48 AC4 — a dev merge is checked off a squad branch too (it has a role)" "rc1 && leaves dev && only_files tests/a.test.js"

# --- AC5 ----------------------------------------------------------------------------------------
sc_clean dev src/b.js; gm_set tests/extra.test.js extra; gm_merge_commit dev; gm_run "$F"
check "#48 AC5 — an extra tests/ file in a clean dev merge fails with the usual error" "rc1 && leaves dev"
check "#48 AC5 — the extra tests/ file is the only file listed" "only_files tests/extra.test.js"
sc_clean dev src/b.js; gm_set docs/specs/1-a.md extra; gm_merge_commit dev; gm_run "$F"
check "#48 AC5 — an extra docs/specs/1-a.md change in a clean dev merge fails, listing only it" \
  "rc1 && leaves dev && only_files docs/specs/1-a.md"
sc_clean tests tests/t.test.js; gm_set src/x.js extra; gm_merge_commit tests; gm_run "$F"
check "#48 AC5 — an extra src/x.js in a clean tests merge fails, listing only it" \
  "rc1 && leaves tests && only_files src/x.js"

# --- AC6 ----------------------------------------------------------------------------------------
sc_clean dev src/b.js; git -C "$R" mv tests/a.test.js src/a.test.js; gm_merge_commit dev; gm_run "$F"
check "#48 AC6 — moving tests/a.test.js to src/ in a dev merge fails" "rc1 && leaves dev"
check "#48 AC6 — the error lists the old path tests/a.test.js (renames not folded)" "has '  - tests/a.test.js'"

# --- AC7 ----------------------------------------------------------------------------------------
# The squad-side commit is roleless off a squad branch, so only the merge is checked.
sc_conflict .github/workflows/ci.yml "" dev; gm_run fix/ci
check "#48 AC7 — a dev merge resolving a conflict in .github/workflows/ci.yml fails, listing only it" \
  "rc1 && leaves dev && only_files .github/workflows/ci.yml"
sc_clean dev src/b.js; gm_set .github/workflows/new.yml extra; gm_merge_commit dev; gm_run "$F"
check "#48 AC7 — a protected file added to a clean dev merge fails, listing only it" \
  "rc1 && leaves dev && only_files .github/workflows/new.yml"

# --- AC8 ----------------------------------------------------------------------------------------
sc_conflict tests/a.test.js tests ""; gm_run "$F"
check "#48 AC8 — a roleless merge resolving tests/a.test.js on a squad branch fails as (no role)" \
  "rc1 && leaves 'no role' && only_files tests/a.test.js"
check "#48 AC8 — the roleless merge carries the message git merge --no-edit writes" "grep -q '^Merge branch ' <<<\"\$GM_SUBJ\""
gm_run fix/typo
check "#48 AC8 — the same roleless merge off a squad branch is not checked and passes" "rc0 && ! grep -q '::error::' '$GM/out'"
sc_conflict src/a.js dev ""; gm_run "$F"
check "#48 AC8 — a roleless merge resolving src/a.js on a squad branch passes" "rc0 && passed 'no role'"
check "#48 AC8 — the existing check 'ignores base-branch commits merged into a squad branch' is still in tests/test.sh" \
  "grep -qxF 'check \"ignores base-branch commits merged into a squad branch\" \"REF=factory/1-a BASE_REF=main guard\"' '$KIT/tests/test.sh'"
check "#48 AC8 — the existing check 'ignores base-branch commits merged into a squad branch' passed" \
  "grep -qxF '  ✓ ignores base-branch commits merged into a squad branch' '$TMP/checks.txt'"

# --- AC9 ----------------------------------------------------------------------------------------
# sc_octopus ROLE N FILE...: a squad branch (a dev commit to src/b.js) merges N-1 branches, each
# changing one of FILE...; the merge has ROLE (empty: the message git writes).
sc_octopus() {
  local role=$1 n=$2 f bs=(); shift 2
  for f in "$@"; do gm_branch GM_OCT; gm_change "$f" side "$(case $f in tests/*) echo tests ;; *) echo dev ;; esac)"; bs+=("$GM_OCT"); done
  gm_base; gm_squad; gm_change src/b.js squad dev
  if [ -n "$role" ]; then
    printf 'merge %s branches\n\nFactory-Role: %s\n' "$n" "$role" > "$GM/msg"
    git -C "$R" merge -q --no-ff -F "$GM/msg" "${bs[@]}" >/dev/null 2>&1 || true
  else git -C "$R" merge -q --no-ff --no-edit "${bs[@]}" >/dev/null 2>&1 || true; fi
  gm_sha
}
sc_octopus dev 3 src/o1.js src/o2.js; gm_run "$F"
check "#48 AC9 — an in-lane dev octopus merge (3 parents) fails with the octopus error" "rc1 && octopus dev 3"
sc_octopus tests 3 tests/o1.test.js tests/o2.test.js; gm_run "$F"
check "#48 AC9 — a tests octopus merge fails with the octopus error" "rc1 && octopus tests 3"
check "#48 AC9 — git's 'diff: warning:' line is never read as a file name" \
  "rc1 && ! grep -q '^  - .*diff: warning' '$GM/out' && ! grep -q '^  - .*Skipping remerge-diff' '$GM/out' && ! leaves tests"
sc_octopus dev 4 src/o1.js src/o2.js src/o3.js; gm_run "$F"
check "#48 AC9 — a 4-parent octopus merge names its 4 parents" "rc1 && octopus dev 4"
sc_octopus "" 3 src/o1.js src/o2.js; gm_run "$F"
check "#48 AC9 — a roleless octopus merge on a squad branch fails as (no role)" "rc1 && octopus 'no role' 3"
gm_run fix/typo
check "#48 AC9 — a roleless octopus merge off a squad branch is not checked and passes" "rc0 && ! grep -q 'octopus' '$GM/out'"

# --- AC10 ---------------------------------------------------------------------------------------
sc_clean dev src/b.js; gm_merge_commit dev; gm_run "$F" "$GM/git-2.35.1"
check "#48 AC10 — git 2.35.1: an in-lane dev merge fails with the too-old error" "rc1 && too_old dev 2.35.1"
sc_conflict tests/a.test.js tests dev; gm_run "$F" "$GM/git-2.35.1"
check "#48 AC10 — git 2.35.1: an out-of-lane merge gets the too-old error, never another diff" \
  "rc1 && too_old dev 2.35.1 && ! leaves dev && [ -z \"\$(files)\" ]"
sc_conflict tests/a.test.js tests ""; gm_run "$F" "$GM/git-2.35.1"
check "#48 AC10 — git 2.35.1: a roleless merge on a squad branch gets the too-old error as (no role)" "rc1 && too_old 'no role' 2.35.1"
sc_clean dev src/b.js; gm_merge_commit dev; gm_run "$F" "$GM/git-unknown"
check "#48 AC10 — an unreadable git version (unknown) fails, the message names unknown" \
  "rc1 && grep -E '^::error::Commit $GM_SHA7 \\(dev\\) \"$GM_SUBJ\" is a merge commit and git .*unknown.* is too old to check it: git 2\\.36 or later is needed\$' '$GM/out' >/dev/null"
# A PR with no merge: same output and exit code with the stub as with the real git.
gm_base; gm_squad; gm_change src/b.js squad dev; gm_change tests/a.test.js squad dev; gm_change src/c.js squad
gm_run "$F"; cp "$GM/out" "$GM/real.out"; cp "$GM/out.rc" "$GM/real.rc"
gm_run "$F" "$GM/git-2.35.1"
check "#48 AC10 — git 2.35.1, a PR with no merge commit: same output and exit code as the real git" \
  "cmp -s '$GM/out' '$GM/real.out' && cmp -s '$GM/out.rc' '$GM/real.rc' && rc1"
for v in apple 2.36.0; do
  label=$v; [ "$v" = apple ] && label='2.39.3 (Apple Git-146)'
  sc_conflict tests/a.test.js tests dev; gm_run "$F" "$GM/git-$v"
  check "#48 AC10 — git $label stub: an out-of-lane merge is checked normally" \
    "rc1 && leaves dev && only_files tests/a.test.js && ! grep -q 'too old' '$GM/out'"
  sc_clean dev src/b.js; gm_merge_commit dev; gm_run "$F" "$GM/git-$v"
  check "#48 AC10 — git $label stub: an in-lane merge passes" "rc0 && passed dev"
done

# --- AC11 ---------------------------------------------------------------------------------------
# gm_after: an in-lane dev commit after the merge; LATER is its ✅ line, MERGE_LINE the merge's.
gm_after() { gm_change src/later.js later dev; LATER="✅ $(git -C "$R" rev-parse --short=7 HEAD) (dev) \"$(git -C "$R" log -1 --format=%s)\""; }
later_after() { local a b; a=$(line_of "$1"); b=$(line_of "$LATER"); [ -n "$a" ] && [ -n "$b" ] && [ "$b" -gt "$a" ]; }
sc_conflict tests/a.test.js tests dev; M="::error::Commit $GM_SHA7 (dev) \"$GM_SUBJ\" leaves its lane:"; gm_after; gm_run "$F"
check "#48 AC11 — an out-of-lane merge then an in-lane commit: a line for the later commit, exit 1" "rc1 && later_after '$M'"
sc_octopus dev 3 src/o1.js src/o2.js
M="::error::Commit $GM_SHA7 (dev) \"$GM_SUBJ\" is an octopus merge (3 parents): the guard cannot check it, merge one branch at a time"
gm_after; gm_run "$F"
check "#48 AC11 — an octopus merge then a commit: a line for the later commit, exit 1" "rc1 && later_after \"\$M\""
sc_clean dev src/b.js; gm_merge_commit dev
M="::error::Commit $GM_SHA7 (dev) \"$GM_SUBJ\" is a merge commit and git 2.35.1 is too old to check it: git 2.36 or later is needed"
gm_after; gm_run "$F" "$GM/git-2.35.1"
check "#48 AC11 — an old-git failure then a commit: a line for the later commit, exit 1" "rc1 && later_after \"\$M\""

# --- AC12 ---------------------------------------------------------------------------------------
check "#48 AC12 — ordinary commits still list their files with git diff-tree" \
  "grep -qF 'git diff-tree --no-commit-id --name-only -r -z \"\$sha\"' '$GM/guard.orig.sh'"
gm_base; gm_squad; gm_change tests/a.test.js squad dev; gm_sha; gm_run "$F"
check "#48 AC12 — an ordinary out-of-lane commit still fails with the usual error" "rc1 && leaves dev && only_files tests/a.test.js"
# Every factory-guard check of tests/test.sh ran and passed.
awk '/^echo "factory-guard"$/{on=1} on && /^cd "\$KIT"$/{on=0} on' "$KIT/tests/test.sh" \
  | sed -n 's/^check "\([^"]*\)".*/\1/p' > "$GM/fg-names.txt"
check "#48 AC12 — every factory-guard check of tests/test.sh passed" \
  "[ -s '$GM/fg-names.txt' ] && [ -z \"\$(while IFS= read -r n; do grep -qxF \"  ✓ \$n\" '$TMP/checks.txt' || echo \"\$n\"; done < '$GM/fg-names.txt')\" ]"
check "#48 AC12 — every guard check of tests/trailer_placement.sh on the template passed" \
  "grep -qF 'templates/.github/workflows/factory-guard.yml' '$TMP/checks.txt' && ! grep -F 'templates/.github/workflows/factory-guard.yml' '$TMP/checks.txt' | grep -q '^  ✗'"
# The unparsed-trailer hint on merge commits.
printf 'merge the base branch\n\nFactory-Role: dev\n\nCo-Authored-By: A <a@example.com>\n' > "$GM/msg"
sc_conflict_start tests/a.test.js tests; git -C "$R" commit -q -F "$GM/msg"; gm_sha; gm_run "$F"
check "#48 AC12 — an out-of-lane merge with a misplaced Factory-Role line: (no role) error, then the ::error:: hint" \
  "rc1 && leaves 'no role' && only_files tests/a.test.js && has '::error::$GM_HINT'"
sc_conflict_start src/a.js dev; git -C "$R" commit -q -F "$GM/msg"; gm_sha; gm_run "$F"
check "#48 AC12 — an in-lane merge with a misplaced Factory-Role line passes with the ::warning:: hint" \
  "rc0 && passed 'no role' && has '::warning::$GM_HINT'"

# --- AC13 ---------------------------------------------------------------------------------------
grep -E '^#' "$GM/header.txt" > "$GM/header-comment.txt" || true
check "#48 AC13 — the template header says a merge commit is checked on what its author changed on top of git's merge" \
  "grep -qi 'merge commit' '$GM/header-comment.txt' && grep -qiE 'automatic merge|git.s (own )?merge' '$GM/header-comment.txt'"
check "#48 AC13 — the template header says an octopus merge fails" "grep -qi 'octopus' '$GM/header-comment.txt'"
check "#48 AC13 — the template header says git 2.36 or later is needed" "grep -qF '2.36' '$GM/header-comment.txt'"
awk '/^## The guard/{on=1; print; next} on && /^## /{on=0} on' "$KIT/docs/configuration.md" > "$GM/guard-doc.md"
check "#48 AC13 — docs 'The guard' says merge commits are checked on what their author changed" \
  "grep -qi 'merge commit' '$GM/guard-doc.md' && grep -qiE 'automatic merge|git.s (own )?merge|on top of' '$GM/guard-doc.md'"
check "#48 AC13 — docs 'The guard' says an octopus merge fails and git 2.36 or later is needed" \
  "grep -qi 'octopus' '$GM/guard-doc.md' && grep -qF '2.36' '$GM/guard-doc.md'"
check "#48 AC13 — docs 'The guard': whoever merges the base branch puts the right Factory-Role on the merge commit when resolving a conflict" \
  "awk -v RS= 'tolower(\$0) ~ /merge commit/ && tolower(\$0) ~ /conflict/ && /Factory-Role/' '$GM/guard-doc.md' | grep -q ."
# Unreleased or any released version: a release moves the entry out of Unreleased.
awk '/^## /{on=1; next} on' "$KIT/CHANGELOG.md" > "$GM/unreleased.md"
# Each entry ("- ..." plus its continuation lines), on one line.
awk '/^- /{if (e) print e; e=$0; next} /^  /{if (e) e=e " " $0; next} {if (e) print e; e=""} END{if (e) print e}' \
  "$GM/unreleased.md" > "$GM/entries.txt"
check "#48 AC13 — CHANGELOG (Unreleased or a release) has an entry linking #48" \
  "grep -qF '(https://github.com/yoanbernabeu/agentic-squad/issues/48)' '$GM/entries.txt'"
check "#48 AC13 — CHANGELOG (Unreleased or a release): the #48 entry tells owners to copy the template into .github/workflows/" \
  "grep -F 'issues/48' '$GM/entries.txt' | grep -i 'cop' | grep -i 'template' | grep -qF '.github/workflows'"

git -C "$R" update-ref -d "refs/remotes/origin/$GM_BR"
cd "$KIT"
