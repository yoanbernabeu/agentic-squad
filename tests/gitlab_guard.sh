# Acceptance tests for #46: factory-guard as GitLab CI, and both guards agree on the same commits.
# Sourced by tests/test.sh after tests/guard_merge.sh in the same group (criteria 15 and 16 read
# $TMP/checks.txt, the result of the factory-guard, #21 and #48 checks run before it). Uses KIT,
# TMP and check/ok/ko. Spec: specs/46-gitlab-ci-guard.md. No network, no GitLab, no runner.
#
# The job is simulated as a runner would run it: `set -eo pipefail`, then each item of
# .["factory-guard"].script, read with yq and followed by a newline, in one bash process, in a
# `git clone --no-local` of a throwaway repo whose target branch ref was deleted. Every repo is
# built under $TMP; nothing reads the kit's git history (#37). The target branch is named through
# GG_BR, as tests/guard_merge.sh does.

echo "factory-guard on GitLab CI (#46)"
GG="$TMP/gg"; mkdir -p "$GG"
GG_GL="$KIT/templates/.gitlab/factory-guard.gitlab-ci.yml"
GG_GH="$KIT/templates/.github/workflows/factory-guard.yml"
GG_GH_SHA=acc3a9a0a496a0e6a4e90ae00307f52ee28b3f7301e5af8f8060714f6195a8be   # criterion 15
GG_BR=main
GG_F=factory/1-a
GG_REAL_GIT=$(command -v git)
GG_CAB='Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>'
GG_CIVARS=(CI_PIPELINE_SOURCE CI_MERGE_REQUEST_TARGET_BRANCH_NAME CI_MERGE_REQUEST_SOURCE_BRANCH_NAME
  CI_COMMIT_SHA CI_MERGE_REQUEST_SOURCE_BRANCH_SHA)

# --- The two scripts --------------------------------------------------------------------------
# The guard keeps the base profile in /tmp/project.yaml: both scripts get the same private path.
yq '.jobs.guard.steps[1].run' "$GG_GH" > "$GG/gh.orig.sh"
sed "s#/tmp/project.yaml#$GG/project.yaml#g" "$GG/gh.orig.sh" > "$GG/gh.sh"
gg_have=0; gg_items=0
if [ -f "$GG_GL" ] && yq '.["factory-guard"].script | length' "$GG_GL" > "$GG/n" 2>/dev/null; then
  gg_items=$(cat "$GG/n")
  case "$gg_items" in ''|*[!0-9]*) gg_items=0 ;; esac
fi
if [ "$gg_items" -ge 1 ]; then
  { echo 'set -eo pipefail'; gg_i=0
    while [ "$gg_i" -lt "$gg_items" ]; do yq ".[\"factory-guard\"].script[$gg_i]" "$GG_GL"; echo; gg_i=$((gg_i + 1)); done
  } > "$GG/job.orig.sh" 2>/dev/null && gg_have=1
  yq '.["factory-guard"].script[0]' "$GG_GL" > "$GG/item0.sh" 2>/dev/null || : > "$GG/item0.sh"
  yq '.["factory-guard"].script[1]' "$GG_GL" > "$GG/item1.sh" 2>/dev/null || : > "$GG/item1.sh"
fi
if [ "$gg_have" = 1 ]; then
  sed "s#/tmp/project.yaml#$GG/project.yaml#g" "$GG/job.orig.sh" > "$GG/job.sh"
else
  # No GitLab file yet: every job run fails cleanly, with this line.
  printf 'echo "missing: templates/.gitlab/factory-guard.gitlab-ci.yml"; exit 99\n' > "$GG/job.sh"
  : > "$GG/item0.sh"; : > "$GG/item1.sh"
fi
# The header comment: the lines before the first non-comment line.
if [ -f "$GG_GL" ]; then awk '!/^#/{exit} {print}' "$GG_GL" > "$GG/header.txt"; else : > "$GG/header.txt"; fi

# Structural checks of the GitLab file (criteria 1-4), with PyYAML.
cat > "$GG/gl.py" <<'PY'
import sys, yaml
mode, path = sys.argv[1], sys.argv[2]
try:
    d = yaml.safe_load(open(path, encoding="utf-8"))
except Exception:
    sys.exit(1)
if not isinstance(d, dict):
    sys.exit(1)
j = d.get("factory-guard")
if mode == "ac1":
    sys.exit(0 if list(d.keys()) == ["factory-guard"] and isinstance(j, dict) else 1)
if not isinstance(j, dict):
    sys.exit(1)
if mode == "rules":
    sys.exit(0 if j.get("rules") == [{"if": '$CI_PIPELINE_SOURCE == "merge_request_event"'}] else 1)
if mode == "nokeys":
    sys.exit(0 if not any(k in j for k in ("only", "except", "when", "allow_failure", "trigger")) else 1)
if mode == "image":
    sys.exit(0 if j.get("image") == "bash:5.3-alpine3.25" else 1)
if mode == "stage":
    sys.exit(0 if j.get("stage") == "test" else 1)
if mode == "variables":
    v = j.get("variables")
    sys.exit(0 if v == {"GIT_DEPTH": "0", "GIT_STRATEGY": "clone"} and isinstance(v["GIT_DEPTH"], str) else 1)
if mode == "before":
    sys.exit(0 if j.get("before_script") == ["apk add --no-cache git yq-go"] else 1)
if mode == "two":
    s = j.get("script")
    sys.exit(0 if isinstance(s, list) and len(s) == 2 and all(isinstance(x, str) for x in s) else 1)
sys.exit(2)
PY
gg_gl() { python3 "$GG/gl.py" "$1" "$GG_GL"; }

# --- Throwaway repos --------------------------------------------------------------------------
gg_n=0
g() { git -C "$GG_R" "$@"; }
# gg_start [PROTECTED]: a fresh repo GG_R on GG_BR with the profile and one init commit (GG_INIT).
gg_start() {
  gg_n=$((gg_n + 1)); GG_R="$GG/r$gg_n"; git init -q -b "$GG_BR" "$GG_R"
  g config user.email t@t; g config user.name t; g config merge.conflictstyle merge
  mkdir -p "$GG_R/.factory" "$GG_R/.github/workflows" "$GG_R/docs/specs" "$GG_R/src" "$GG_R/tests"
  printf 'paths:\n  specs: docs/specs/\n  tests: tests/\n  protected: [%s]\n' "${1:-.github/, .factory/}" > "$GG_R/.factory/project.yaml"
  echo init > "$GG_R/src/a.js"; echo init > "$GG_R/tests/a.test.js"; echo init > "$GG_R/docs/specs/1-a.md"
  echo init > "$GG_R/.github/workflows/ci.yml"
  g add -A; g commit -qm init; GG_INIT=$(g rev-parse HEAD)
}
# gg_on NAME [START]: a source branch NAME from START (default: the target branch tip).
gg_on() { g checkout -q -B "$1" "${2:-$GG_BR}"; }
gg_target() { g checkout -q "$GG_BR"; }
gg_set() { mkdir -p "$GG_R/$(dirname "$1")"; printf '%s\n' "$2" > "$GG_R/$1"; g add -A; }
# gg_change FILE TEXT [ROLE]: one commit setting FILE, with a final-block trailer if ROLE.
gg_change() { gg_set "$1" "$2"; g commit -q -m "change $1" ${3:+-m "Factory-Role: $3"}; }
# gg_msg FILE MESSAGE: one commit changing FILE, message written with -F.
gg_msg() { mkdir -p "$GG_R/$(dirname "$1")"; echo x >> "$GG_R/$1"; g add -A; printf '%s' "$2" > "$GG/msg"; g commit -q -F "$GG/msg"; }
# gg_merge_start BRANCH...: merge without committing, every conflicted file resolved to "resolved".
gg_merge_start() {
  g merge -q --no-ff --no-commit "$@" > /dev/null 2>&1 || true
  local f
  for f in $(g diff --name-only --diff-filter=U); do gg_set "$f" resolved; done
  g add -A
}
# gg_merge_commit [ROLE]: with a role, "merge the base branch" and a final-block trailer;
# without, the message git prepared (what git merge --no-edit writes).
gg_merge_commit() { if [ -n "${1:-}" ]; then g commit -q -m "merge the base branch" -m "Factory-Role: $1"; else g commit -q --no-edit; fi; }

# --- Running both guards ----------------------------------------------------------------------
# gg_end: GG_REF (the source branch), GG_HEAD, GG_TIP (the target tip) from the repo's state.
gg_end() { GG_REF=$(g symbolic-ref --short HEAD); GG_HEAD=$(g rev-parse HEAD); GG_TIP=$(g rev-parse "refs/heads/$GG_BR"); }
# gg_clone [shallow]: the job clone GG_C, detached on GG_HEAD, target branch ref deleted.
gg_clone() {
  GG_C="$GG/c$gg_n"; rm -rf "$GG_C"
  if [ "${1:-}" = shallow ]; then git clone -q --depth 1 "file://$GG_R" "$GG_C" > /dev/null 2>&1 || true
  else git clone -q --no-local "$GG_R" "$GG_C" > /dev/null 2>&1 || true; fi
  git -C "$GG_C" checkout -q --detach "$GG_HEAD" > /dev/null 2>&1 || true
  git -C "$GG_C" update-ref -d "refs/remotes/origin/$GG_BR" > /dev/null 2>&1 || true
}
# gg_job OUT PATH_PREFIX [VAR=VALUE...]: run the job in GG_C with only the given CI variables.
gg_job() {
  local o=$1 pp=$2 v un=(-u BASE -u HEAD -u REF -u BASE_REF); shift 2
  for v in "${GG_CIVARS[@]}"; do un+=(-u "$v"); done
  if (cd "$GG_C" && env "${un[@]}" PATH="${pp:+$pp:}$PATH" "$@" bash "$GG/job.sh") > "$o" 2>&1
  then echo 0 > "$o.rc"; else echo $? > "$o.rc"; fi
}
# gg_jobd OUT PATH_PREFIX [VAR=VALUE...]: the same with the case's four variables first.
gg_jobd() {
  local o=$1 pp=$2; shift 2
  gg_job "$o" "$pp" CI_PIPELINE_SOURCE=merge_request_event CI_MERGE_REQUEST_TARGET_BRANCH_NAME="$GG_BR" \
    CI_MERGE_REQUEST_SOURCE_BRANCH_NAME="$GG_REF" CI_COMMIT_SHA="$GG_HEAD" "$@"
}
# gg_gh OUT PATH_PREFIX: the GitHub guard in GG_R, as Actions runs it (bash -e).
gg_gh() {
  local o=$1 pp=$2
  g update-ref "refs/remotes/origin/$GG_BR" "$GG_TIP"
  if (cd "$GG_R" && PATH="${pp:+$pp:}$PATH" BASE="$GG_TIP" HEAD="$GG_HEAD" REF="$GG_REF" BASE_REF="$GG_BR" \
        bash -e "$GG/gh.sh") > "$o" 2>&1
  then echo 0 > "$o.rc"; else echo $? > "$o.rc"; fi
  g update-ref -d "refs/remotes/origin/$GG_BR"
}
# gg_both [PATH_PREFIX] [SUFFIX]: both guards on the case; $GG/job$SUFFIX.out and $GG/gh$SUFFIX.out.
gg_both() { gg_end; gg_clone; gg_jobd "$GG/job${2:-}.out" "${1:-}"; gg_gh "$GG/gh${2:-}.out" "${1:-}"; }
# gg_agree RC [SUFFIX]: byte-identical verdicts (exit code and whole output), exit code RC.
gg_agree() {
  local s=${2:-}
  cmp -s "$GG/gh$s.out" "$GG/job$s.out" && cmp -s "$GG/gh$s.out.rc" "$GG/job$s.out.rc" && [ "$(cat "$GG/gh$s.out.rc")" = "$1" ]
}
# For criterion 14: every compared case, with what its outputs hold.
: > "$GG/ac14.txt"
gg_record() { # NAME
  local r=ko; cmp -s "$GG/gh.out" "$GG/job.out" && r=ok
  printf '%s %s\n' "$r" "$1" >> "$GG/ac14.txt"
  cat "$GG/gh.out" >> "$GG/ac14-gh.all"
}
gg_case() { gg_both; gg_record "$1"; check "#46 AC11 — $1" "gg_agree $2"; }
gg_has() { grep -qxF -- "$2" "$GG/$1.out"; }   # OUT LINE
gg_rc()  { [ "$(cat "$GG/$2.out.rc")" = "$1" ]; }   # RC OUT
gg_only(){ printf '%s\n' "$2" | cmp -s - "$GG/$1.out" && gg_rc 1 "$1"; }   # OUT LINE: exactly that line, exit 1
gg_nolanes(){ ! grep -q '^Lanes:' "$GG/$1.out"; }

# Case builders used by several criteria.
gg_c_lanes() { gg_start; gg_on "$1"; gg_change docs/specs/1-a.md s spec; gg_change tests/a.test.js t tests; gg_change src/a.js d dev; }
gg_c_clean() { # the target moved on (tests/, .github/, src/m.js); a dev commit, then a dev merge, no conflict
  gg_start; gg_target; gg_change tests/yours.test.js base; gg_change .github/workflows/x.yml base; gg_change src/m.js base
  gg_on "$GG_F" "$GG_INIT"; gg_change src/b.js squad dev; gg_merge_start "$GG_BR"
}
gg_c_conflict() { # FILE SQUAD_ROLE REF: target and source both change FILE; the merge starts
  gg_start; gg_target; gg_change "$1" base; gg_change tests/b.test.js base; gg_change src/m.js base
  gg_on "$3" "$GG_INIT"; gg_change "$1" squad "$2"; gg_merge_start "$GG_BR"
}
gg_c_octopus() { # ROLE REF: two side branches (dev commits to src/o1.js, src/o2.js) merged at once
  gg_start
  gg_on side1 "$GG_INIT"; gg_change src/o1.js side dev
  gg_on side2 "$GG_INIT"; gg_change src/o2.js side dev
  gg_on "$2" "$GG_INIT"; gg_change src/b.js squad dev
  if [ -n "$1" ]; then printf 'merge 3 branches\n\nFactory-Role: %s\n' "$1" > "$GG/msg"; g merge -q --no-ff -F "$GG/msg" side1 side2 > /dev/null 2>&1 || true
  else g merge -q --no-ff --no-edit side1 side2 > /dev/null 2>&1 || true; fi
}

# --- AC1-AC4: the GitLab file -----------------------------------------------------------------
check "#46 AC1 — templates/.gitlab/factory-guard.gitlab-ci.yml exists and yq parses it" "[ -f '$GG_GL' ] && yq '.' '$GG_GL'"
check "#46 AC1 — its only top-level key is factory-guard (no include, stages, workflow, default, variables)" "gg_gl ac1"
check "#46 AC2 — rules is exactly one item, {if: '\$CI_PIPELINE_SOURCE == \"merge_request_event\"'}, no when/changes/exists" "gg_gl rules"
check "#46 AC2 — the job has no only, except, when, allow_failure or trigger key" "gg_gl rules && gg_gl nokeys"
check "#46 AC3 — image is bash:5.3-alpine3.25" "gg_gl image"
check "#46 AC3 — stage is test" "gg_gl stage"
check "#46 AC3 — variables is exactly {GIT_DEPTH: \"0\", GIT_STRATEGY: clone} (GIT_DEPTH a string)" "gg_gl variables"
check "#46 AC3 — before_script is exactly one item, apk add --no-cache git yq-go" "gg_gl before"
check "#46 AC4 — script has exactly two items" "gg_gl two"
check "#46 AC4 — script item 1, read with yq, is byte-identical to the GitHub workflow's script" \
  "[ '$gg_have' = 1 ] && [ -s '$GG/item1.sh' ] && cmp -s '$GG/item1.sh' '$GG/gh.orig.sh'"
# Control: the comparison sees a one-byte drift.
{ cat "$GG/gh.orig.sh"; echo '#'; } > "$GG/drift.sh"
check "#46 AC4 — control: a one-line drift of the script is caught by the comparison" "! cmp -s '$GG/drift.sh' '$GG/gh.orig.sh'"

# --- AC5: the adapter ----------------------------------------------------------------------------
check "#46 AC5 — script item 0 contains the line 'set +o pipefail'" "grep -qxE '[[:space:]]*set \\+o pipefail[[:space:]]*' '$GG/item0.sh'"
check "#46 AC5 — script item 0 never writes /tmp/project.yaml" "[ -s '$GG/item0.sh' ] && ! grep -qF '/tmp/project.yaml' '$GG/item0.sh'"
gg_c_lanes "$GG_F"; gg_end; gg_clone
gg_jobd "$GG/job.out" ""
check "#46 AC5 — target branch deleted in the job clone: a passing in-lane case passes" "gg_rc 0 job && grep -q '^✅ ' '$GG/job.out'"
check "#46 AC5 — the job prints nothing before the guard's own Lanes: line" "head -n1 '$GG/job.out' | grep -q '^Lanes: '"
check "#46 AC5 — refs/remotes/origin/<target> exists in the job clone afterwards (the job fetched it)" \
  "git -C '$GG_C' show-ref --verify -q 'refs/remotes/origin/$GG_BR'"
# HEAD: CI_MERGE_REQUEST_SOURCE_BRANCH_SHA when set and non-empty, else CI_COMMIT_SHA.
gg_start; gg_on "$GG_F"; gg_change src/a.js d dev; GG_IN=$(g rev-parse HEAD); gg_change tests/a.test.js t dev; GG_OUT=$(g rev-parse HEAD)
gg_end; gg_clone
gg_job "$GG/job.out" "" CI_PIPELINE_SOURCE=merge_request_event CI_MERGE_REQUEST_TARGET_BRANCH_NAME="$GG_BR" \
  CI_MERGE_REQUEST_SOURCE_BRANCH_NAME="$GG_F" CI_COMMIT_SHA="$GG_IN" CI_MERGE_REQUEST_SOURCE_BRANCH_SHA="$GG_OUT"
check "#46 AC5 — CI_MERGE_REQUEST_SOURCE_BRANCH_SHA (out of lane) wins over CI_COMMIT_SHA (in lane): the job fails, listing the file" \
  "gg_rc 1 job && gg_has job '  - tests/a.test.js'"
gg_job "$GG/job.out" "" CI_PIPELINE_SOURCE=merge_request_event CI_MERGE_REQUEST_TARGET_BRANCH_NAME="$GG_BR" \
  CI_MERGE_REQUEST_SOURCE_BRANCH_NAME="$GG_F" CI_COMMIT_SHA="$GG_IN" CI_MERGE_REQUEST_SOURCE_BRANCH_SHA=
check "#46 AC5 — an empty CI_MERGE_REQUEST_SOURCE_BRANCH_SHA falls back to CI_COMMIT_SHA (in lane): the job passes" \
  "gg_rc 0 job && head -n1 '$GG/job.out' | grep -q '^Lanes: '"

# --- AC6: the header comment -------------------------------------------------------------------
gg_hdr()  { grep -qiF -- "$1" "$GG/header.txt"; }
gg_hdrx() { grep -qxF -- "$1" "$GG/header.txt"; }
check "#46 AC6 — header: factory-guard for GitLab CI" "gg_hdr factory-guard && gg_hdr 'GitLab CI'"
check "#46 AC6 — header: the same rules as templates/.github/workflows/factory-guard.yml" \
  "gg_hdr 'same rules' && gg_hdr 'templates/.github/workflows/factory-guard.yml'"
check "#46 AC6 — header: copy it to .gitlab/factory-guard.gitlab-ci.yml" "gg_hdr 'cop' && gg_hdr '.gitlab/factory-guard.gitlab-ci.yml'"
check "#46 AC6 — header: the include, as '# include:' then '#   - local: .gitlab/factory-guard.gitlab-ci.yml'" \
  "gg_hdrx '# include:' && gg_hdrx '#   - local: .gitlab/factory-guard.gitlab-ci.yml' && gg_hdr '.gitlab-ci.yml'"
check "#46 AC6 — header: merge request pipelines only, works on GitLab Free" "gg_hdr 'merge request pipeline' && gg_hdr 'GitLab Free'"
check "#46 AC6 — header: the test stage must exist (unless the project redefines stages:)" \
  "grep -qiE 'test.{0,3} stage' '$GG/header.txt' && gg_hdr 'stages:'"
check "#46 AC6 — header: default protected paths are .github/ and .factory/; add .gitlab/ and .gitlab-ci.yml to paths.protected in .factory/project.yaml" \
  "gg_hdr '.github/' && gg_hdr '.factory/' && gg_hdr 'paths.protected' && gg_hdr '.factory/project.yaml' && grep -F '.gitlab/' '$GG/header.txt' | grep -qF '.gitlab-ci.yml'"
check "#46 AC6 — header: the second script item must stay identical to the GitHub workflow's script" \
  "grep -iE 'identical|byte for byte' '$GG/header.txt' | grep -qi 'script'"

# --- AC7-AC10: the adapter fails closed ---------------------------------------------------------
gg_c_lanes "$GG_F"; gg_end; gg_clone
GG_MSG7='::error::factory-guard runs only in merge request pipelines:'
gg_job "$GG/job.out" "" CI_PIPELINE_SOURCE=merge_request_event CI_MERGE_REQUEST_SOURCE_BRANCH_NAME="$GG_F" CI_COMMIT_SHA="$GG_HEAD"
check "#46 AC7 — CI_MERGE_REQUEST_TARGET_BRANCH_NAME unset: exit 1, only the line naming it, no Lanes:" \
  "gg_only job '$GG_MSG7 CI_MERGE_REQUEST_TARGET_BRANCH_NAME is not set' && gg_nolanes job"
gg_job "$GG/job.out" "" CI_PIPELINE_SOURCE=merge_request_event CI_MERGE_REQUEST_TARGET_BRANCH_NAME= CI_MERGE_REQUEST_SOURCE_BRANCH_NAME="$GG_F" CI_COMMIT_SHA="$GG_HEAD"
check "#46 AC7 — CI_MERGE_REQUEST_TARGET_BRANCH_NAME empty: exit 1, only the line naming it" \
  "gg_only job '$GG_MSG7 CI_MERGE_REQUEST_TARGET_BRANCH_NAME is not set'"
gg_job "$GG/job.out" "" CI_PIPELINE_SOURCE=merge_request_event CI_MERGE_REQUEST_TARGET_BRANCH_NAME="$GG_BR" CI_COMMIT_SHA="$GG_HEAD"
check "#46 AC7 — CI_MERGE_REQUEST_SOURCE_BRANCH_NAME unset: exit 1, only the line naming it, no Lanes:" \
  "gg_only job '$GG_MSG7 CI_MERGE_REQUEST_SOURCE_BRANCH_NAME is not set' && gg_nolanes job"
gg_job "$GG/job.out" "" CI_PIPELINE_SOURCE=merge_request_event CI_MERGE_REQUEST_TARGET_BRANCH_NAME="$GG_BR" CI_MERGE_REQUEST_SOURCE_BRANCH_NAME="$GG_F"
check "#46 AC7 — CI_COMMIT_SHA unset: exit 1, only the line naming it, no Lanes:" \
  "gg_only job '$GG_MSG7 CI_COMMIT_SHA is not set' && gg_nolanes job"
gg_job "$GG/job.out" "" CI_PIPELINE_SOURCE=merge_request_event
check "#46 AC7 — all three unset: checked in order, only the CI_MERGE_REQUEST_TARGET_BRANCH_NAME line" \
  "gg_only job '$GG_MSG7 CI_MERGE_REQUEST_TARGET_BRANCH_NAME is not set'"

gg_clone shallow; gg_jobd "$GG/job.out" ""
check "#46 AC8 — a shallow clone (--depth 1): exit 1, only the shallow line, no Lanes:" \
  "gg_only job '::error::The clone is shallow: factory-guard needs the full history (GIT_DEPTH: \"0\")' && gg_nolanes job"
check "#46 AC8 — the job never unshallows: the clone is still shallow, item 0 has no --unshallow" \
  "[ -f '$GG_C/.git/shallow' ] && [ -s '$GG/item0.sh' ] && ! grep -qF -- '--unshallow' '$GG/item0.sh'"

gg_clone; gg_job "$GG/job.out" "" CI_PIPELINE_SOURCE=merge_request_event CI_MERGE_REQUEST_TARGET_BRANCH_NAME=gone \
  CI_MERGE_REQUEST_SOURCE_BRANCH_NAME="$GG_F" CI_COMMIT_SHA="$GG_HEAD"
check "#46 AC9 — target branch 'gone' not on origin: exit 1, only the fetch line, no Lanes:" \
  "gg_only job \"::error::Cannot fetch the target branch 'gone' from origin: factory-guard cannot read the lanes\" && gg_nolanes job"

GG_NOSHA=0123456789abcdef0123456789abcdef01234567
gg_clone; gg_jobd "$GG/job.out" "" CI_COMMIT_SHA="$GG_NOSHA"
check "#46 AC10 — CI_COMMIT_SHA not a commit of the clone: exit 1, only the head line with its value, no Lanes:" \
  "gg_only job '::error::The merge request head $GG_NOSHA is not a commit of the clone' && gg_nolanes job"
gg_clone; gg_jobd "$GG/job.out" "" CI_MERGE_REQUEST_SOURCE_BRANCH_SHA="$GG_NOSHA"
check "#46 AC10 — CI_MERGE_REQUEST_SOURCE_BRANCH_SHA not a commit: the line names that value (the HEAD of criterion 5)" \
  "gg_only job '::error::The merge request head $GG_NOSHA is not a commit of the clone'"

# --- AC11: both guards agree on every case ------------------------------------------------------
: > "$GG/ac14-gh.all"
gg_c_lanes "$GG_F"; gg_case "each role in its lane" 0
gg_c_lanes fix/typo; gg_case "each role in its lane, own branch" 0
gg_start; gg_on "$GG_F"; gg_change tests/a.test.js t dev; gg_case "dev touching tests" 1
gg_start; gg_on "$GG_F"; gg_change docs/specs/1-a.md s dev; gg_case "dev touching specs (custom folder)" 1
gg_start; gg_on "$GG_F"; gg_change .github/workflows/ci.yml c dev; gg_case "dev touching a protected path" 1
gg_start; gg_on "$GG_F"; gg_change src/a.js t tests; gg_case "tests touching code" 1
gg_start; gg_on "$GG_F"; gg_change specs/1-a.md s spec; gg_case "spec outside its folder" 1
gg_start; gg_on "$GG_F"; gg_change src/b.js y; gg_case "roleless code, squad branch" 0
gg_start; gg_on fix/typo; gg_change tests/a.test.js y; gg_case "roleless tests, own branch" 0
gg_start; gg_on "$GG_F"; gg_change tests/a.test.js y; gg_case "roleless tests, squad branch" 1
gg_start; gg_on "$GG_F"; gg_change docs/specs/1-a.md y; gg_case "roleless spec, squad branch" 1
gg_start; gg_on "$GG_F"; gg_change .github/workflows/ci.yml y; gg_case "roleless protected, squad branch" 1
gg_start; gg_on "$GG_F"; gg_change tests/a.test.js y qa; gg_case "unknown role, squad branch" 1
gg_start; gg_on fix/typo; gg_change tests/a.test.js y qa; gg_case "unknown role, own branch" 0
GG_MISPLACED=$(printf 'test: add acceptance tests for #1\n\nFactory-Role: tests\n\n%s\n' "$GG_CAB")
gg_start; gg_on "$GG_F"; gg_msg tests/a.test.js "$GG_MISPLACED"; gg_case "misplaced trailer, out of lane" 1
gg_start; gg_on "$GG_F"; gg_msg src/a.js "$GG_MISPLACED"; gg_case "misplaced trailer, in the dev lane" 0
gg_start; gg_on fix/typo; gg_msg tests/a.test.js "$GG_MISPLACED"; gg_case "misplaced trailer, own branch" 0
gg_start; gg_on "$GG_F"; gg_msg tests/a.test.js "$(printf 'test: add acceptance tests for #1\n\nfactory-role: tests\n%s\n' "$GG_CAB")"
gg_case "lower-case trailer" 0
gg_start; gg_on "$GG_F"; gg_msg tests/a.test.js "$(printf 'test: add acceptance tests for #1\n\nFactory-Role: dev\n\nFactory-Role: tests\n%s\n' "$GG_CAB")"
gg_case "stray line and real trailer" 0
gg_start; gg_target; g rm -rq .factory; g commit -qm "no profile"; gg_on "$GG_F"; gg_change src/x.js x dev
gg_case "no profile on the target" 0
gg_start; gg_target; g rm -rq .factory; g commit -qm "no profile"; gg_on "$GG_F"; gg_change tests/x.test.js x dev
gg_case "no profile, default lanes" 1
gg_c_catchup() { gg_start; gg_target; gg_change tests/yours.test.js yours; gg_on "$GG_F" "$GG_INIT"; gg_change src/a.js d dev; g merge -q --no-edit "$GG_BR" > /dev/null 2>&1 || true; }
gg_c_catchup; gg_case "catch-up merge of the target" 0
gg_c_catchup; gg_change tests/a.test.js t dev; gg_case "dev touching tests after catching up" 1
gg_c_clean; gg_merge_commit dev; gg_case "clean merge with a role" 0
gg_c_conflict tests/a.test.js tests "$GG_F"; gg_merge_commit tests; gg_case "in-lane conflict resolution" 0
gg_c_conflict tests/a.test.js tests "$GG_F"; gg_merge_commit dev; gg_case "out-of-lane conflict resolution" 1
gg_c_clean; gg_set tests/extra.test.js extra; gg_merge_commit dev; gg_case "extra file in a clean merge" 1
gg_c_clean; g mv tests/a.test.js src/a.test.js; gg_merge_commit dev; gg_case "move out of a refused folder" 1
gg_c_conflict .github/workflows/ci.yml "" "$GG_F"; gg_merge_commit dev; gg_case "protected path in a merge" 1
gg_c_conflict tests/a.test.js tests "$GG_F"; gg_merge_commit; gg_case "roleless merge, tests conflict" 1
gg_c_conflict src/a.js dev "$GG_F"; gg_merge_commit; gg_case "roleless merge, code conflict" 0
gg_c_conflict tests/a.test.js tests fix/typo; gg_merge_commit; gg_case "roleless merge, own branch" 0
gg_c_octopus dev "$GG_F"; gg_case "octopus merge with a role" 1
gg_c_octopus "" fix/typo; gg_case "roleless octopus, own branch" 0
gg_start; gg_on "$GG_F"; gg_change tests/a.test.js t dev; gg_change src/a.js d dev; gg_case "several commits, one bad" 1

# --- AC12: an old git ---------------------------------------------------------------------------
gg_stub() { # DIR VERSION
  mkdir -p "$1"
  cat > "$1/git" <<EOF
#!/usr/bin/env bash
case "\${1:-}" in version|--version) echo "git version $2"; exit 0 ;; esac
exec "$GG_REAL_GIT" "\$@"
EOF
  chmod +x "$1/git"
}
gg_stub "$GG/git-2.35.1" 2.35.1
gg_stub "$GG/git-2.36.0" 2.36.0
gg_c_clean; gg_merge_commit dev
GG_SHA7=$(g rev-parse --short=7 HEAD); GG_SUBJ=$(g log -1 --format=%s)
GG_OLD="::error::Commit $GG_SHA7 (dev) \"$GG_SUBJ\" is a merge commit and git 2.35.1 is too old to check it: git 2.36 or later is needed"
gg_both "$GG/git-2.35.1"; gg_record "clean merge with a role, git 2.35.1"
check "#46 AC12 — git 2.35.1 stub, clean merge with a role: both guards agree, exit 1" "gg_agree 1"
check "#46 AC12 — git 2.35.1 stub: both print the too-old line for the merge" "gg_has gh '$GG_OLD' && gg_has job '$GG_OLD'"
gg_both "$GG/git-2.36.0"; gg_record "clean merge with a role, git 2.36.0"
check "#46 AC12 — git 2.36.0 stub, clean merge with a role: both guards agree and pass" "gg_agree 0"
gg_c_lanes "$GG_F"; gg_both "" .real; gg_both "$GG/git-2.35.1"; gg_record "each role in its lane, git 2.35.1"
check "#46 AC12 — git 2.35.1 stub, each role in its lane: both agree, exit 0, the same verdict as with the real git" \
  "gg_agree 0 && gg_agree 0 .real && cmp -s '$GG/gh.out' '$GG/gh.real.out' && cmp -s '$GG/job.out' '$GG/job.real.out'"

# --- AC13: GitLab's own paths protected ---------------------------------------------------------
GG_GLPROT='.github/, .factory/, .gitlab/, .gitlab-ci.yml'
gg_start "$GG_GLPROT"; gg_on "$GG_F"; gg_change .gitlab-ci.yml c dev; gg_both; gg_record "GitLab paths protected, .gitlab-ci.yml"
check "#46 AC13 — .gitlab-ci.yml protected: a dev commit to it, both agree, exit 1, listing it" \
  "gg_agree 1 && gg_has gh '  - .gitlab-ci.yml' && gg_has job '  - .gitlab-ci.yml'"
gg_start "$GG_GLPROT"; gg_on "$GG_F"; gg_change .gitlab/factory-guard.gitlab-ci.yml c dev; gg_both; gg_record "GitLab paths protected, .gitlab/"
check "#46 AC13 — .gitlab/ protected: a dev commit to .gitlab/factory-guard.gitlab-ci.yml, both agree, exit 1, listing it" \
  "gg_agree 1 && gg_has gh '  - .gitlab/factory-guard.gitlab-ci.yml' && gg_has job '  - .gitlab/factory-guard.gitlab-ci.yml'"
gg_start; gg_on "$GG_F"; gg_change .gitlab-ci.yml c dev; gg_both; gg_record "default profile, .gitlab-ci.yml"
check "#46 AC13 — default profile: the same dev commit to .gitlab-ci.yml passes on both" "gg_agree 0"

# --- AC14: the same output, line for line --------------------------------------------------------
check "#46 AC14 — every case of criteria 11-13 ($(wc -l < "$GG/ac14.txt") runs) has the same whole output on both guards (cmp)" \
  "[ \"\$(wc -l < '$GG/ac14.txt')\" -ge 41 ] && ! grep -q '^ko ' '$GG/ac14.txt'"
check "#46 AC14 — the outputs compared hold Lanes:, Squad branch:, ✅, ::error::, ::warning:: and '  - <file>' lines" \
  "grep -q '^Lanes: ' '$GG/ac14-gh.all' && grep -q '^Squad branch: ' '$GG/ac14-gh.all' && grep -q '^✅ ' '$GG/ac14-gh.all' && grep -q '^::error::' '$GG/ac14-gh.all' && grep -q '^::warning::' '$GG/ac14-gh.all' && grep -q '^  - ' '$GG/ac14-gh.all'"

# --- AC15-AC17: GitHub unchanged, the suite runs the section -------------------------------------
check "#46 AC15 — templates/.github/workflows/factory-guard.yml keeps its bytes (sha256 $GG_GH_SHA)" \
  "[ \"\$(sha256sum '$GG_GH' | cut -d' ' -f1)\" = '$GG_GH_SHA' ]"
check "#46 AC15 — the check 'AC11 — the two guard copies are byte-identical' passed" \
  "grep -qxF '  ✓ AC11 — the two guard copies are byte-identical' '$TMP/checks.txt'"
awk '/^echo "factory-guard"$/{on=1} on && /^cd "\$KIT"$/{on=0} on' "$KIT/tests/test.sh" > "$GG/fg.now"
sed -n 's/^check "\([^"]*\)".*/\1/p' "$GG/fg.now" > "$GG/fg-names.txt"
check "#46 AC16 — every check of the factory-guard section of tests/test.sh passed" \
  "[ -s '$GG/fg-names.txt' ] && [ -z \"\$(while IFS= read -r n; do grep -qxF \"  ✓ \$n\" '$TMP/checks.txt' || echo \"\$n\"; done < '$GG/fg-names.txt')\" ]"
check "#46 AC16 — the factory-guard section of tests/test.sh is unchanged (frozen in tests/fixtures/46-test-factory-guard-section.sh)" \
  "cmp -s '$GG/fg.now' '$KIT/tests/fixtures/46-test-factory-guard-section.sh'"
check "#46 AC16 — every check of tests/trailer_placement.sh (AC<n> — ) and tests/guard_merge.sh (#48) ran and passed" \
  "grep -q '^  ✓ AC5 — ' '$TMP/checks.txt' && grep -q '^  ✓ #48 AC' '$TMP/checks.txt' && ! grep -qE '^  ✗ (AC[0-9]+ — |#48 AC)' '$TMP/checks.txt'"
sed -n '/^T_SECTIONS="/,/"$/p' "$KIT/tests/test.sh" | tr -d '"' | sed 's/^T_SECTIONS=//' | tr -s ' \n' '  ' > "$GG/sections.txt"
sed -n '/^T_GROUPS=(/,/^)/p' "$KIT/tests/test.sh" > "$GG/groups.txt"
check "#46 AC17 — T_SECTIONS lists gitlab_guard right after gitlab_backend" "grep -qE '(^| )gitlab_backend gitlab_guard( |\$)' '$GG/sections.txt'"
check "#46 AC17 — a T_GROUPS group runs gitlab_guard (not muted)" "grep -qE '[\" ]gitlab_guard[\" ]' '$GG/groups.txt'"
check "#46 AC17 — tests/gitlab_guard.sh prints the heading 'factory-guard on GitLab CI (#46)'" \
  "grep -qxF 'echo \"factory-guard on GitLab CI (#46)\"' '$KIT/tests/gitlab_guard.sh'"

# --- AC18: changelog ----------------------------------------------------------------------------
# Unreleased or any released version; each entry under ### Added, on one line.
awk '/^## /{on=1; next} on' "$KIT/CHANGELOG.md" > "$GG/released.md"
awk '/^## /{if (e) print e; e=""; h=""; next} /^### /{if (e) print e; e=""; h=$0; next} /^- /{if (e) print e; e=(h ~ /^### Added$/) ? $0 : ""; next} /^  /{if (e) e=e " " $0; next} {if (e) print e; e=""} END{if (e) print e}' \
  "$GG/released.md" > "$GG/added.txt"
check "#46 AC18 — CHANGELOG: an entry under ### Added names factory-guard, GitLab CI, templates/.gitlab/factory-guard.gitlab-ci.yml and links #46" \
  "grep -F '(https://github.com/yoanbernabeu/agentic-squad/issues/46)' '$GG/added.txt' | grep -F 'factory-guard' | grep -F 'GitLab CI' | grep -qF 'templates/.gitlab/factory-guard.gitlab-ci.yml'"

cd "$KIT"
