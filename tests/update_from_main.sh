# Acceptance tests for #60: bringing a topic branch up to date with main is a routine bot step.
# Sourced by tests/test.sh just before tests/no_past_state.sh. Uses KIT, TMP, check/ok/ko,
# $TMP/checks.txt and the rendered example project in $TMP/out. Spec:
# specs/60-update-branch-from-main.md; AC numbers are its criteria.
#
# Text checks read the source SOULs, FLOW and docs, and their render with the example profile.
# Scenarios run in throwaway repos under $TMP: a "main" branch that moved (its tip is the
# remote-tracking ref of BASE_REF, as the factory-guard section does) and the topic branch
# factory/1-a, checked by the factory-guard `run:` script of the template. No line runs git on
# the kit. #37 AC4 (criterion 19): every string matching its scan pattern is built from pieces
# (UF_MB, UF_OM below) or read from the rendered SOULs.

echo "Update a topic branch from main (#60)"
UF="$TMP/uf"; mkdir -p "$UF"
UF_MB="merge""-base"; UF_OM="origin""/main"
UF_SELF="$KIT/tests/update_from_main.sh"
UF_TPL="$KIT/templates/.github/workflows/factory-guard.yml"
yq '.jobs.guard.steps[1].run' "$UF_TPL" | sed "s#/tmp/project.yaml#$UF/project.yaml#g" > "$UF/guard.sh"
UF_OUT="$TMP/out"
# The result of every check run before this file (criterion 16).
cp "$TMP/checks.txt" "$UF/before.txt"
UF_ROLES=(tests dev)

# The texts of the spec, as the SOULs hold them (compared with runs of whitespace collapsed).
UF_ISA_SRC="git $UF_MB --is-ancestor origin/{{release_branch}} HEAD"
UF_ISA_OUT="git $UF_MB --is-ancestor $UF_OM HEAD"
UF_ISA_M="git $UF_MB --is-ancestor <M> HEAD"
UF_RULE7='none: conflict with main in specs or a protected path'
UF_RULE9='none: update from main not finished after 2 hand-offs'
UF_Q7='`main` at `<M7>` conflicts with this topic in <files>, which no bot may resolve: will you bring the branch up to date with `main` yourself?'
UF_Q9='the update from `main` at `<M7>` is not finished after 2 hand-offs (<left>): will you finish it yourself?'
UF_GO='{{owner}} has merged `<M>` into the topic branch, so that `<M>` is an ancestor of its head (a commit without `Factory-Role` is held to the dev lane: a conflict in both `{{tests}}` and code takes `Factory-Role: dev` commits for the code and a `Factory-Role: tests` merge, as in the Update from main section), and the topic resumes at `<next>`, which first checks that `<M>` is an ancestor of the head and asks again if it is not'
UF_NOGO='the topic and its PR are closed as not planned'
UF_NH='When the topic you took carries `factory:needs-human`, neither the check of an update escalation nor any other step of this section runs: remove only the lock with `python3 {{squad_home}}/forge.py issue-labels -R {{repo}} <n> --remove factory:in-progress` and end the run, with no comment, no merge, no Orca question and no other label change.'
UF_P_SUBJ="fix: resolve main's changes in code before merging main"
UF_Z_SUBJ='test: re-freeze fixtures after merging main'
# Rendered with the example profile: {{owner}} is Yoan, {{tests}} is tests/, {{repo}} is
# yoanbernabeu/la-douloureuse and {{squad_home}} is the render folder.
UF_GO_OUT="${UF_GO//\{\{owner\}\}/Yoan}"; UF_GO_OUT="${UF_GO_OUT//\{\{tests\}\}/tests/}"
UF_NH_OUT="${UF_NH//\{\{squad_home\}\}/$UF_OUT}"; UF_NH_OUT="${UF_NH_OUT//\{\{repo\}\}/yoanbernabeu/la-douloureuse}"

# --- Helpers ----------------------------------------------------------------------------------
cat > "$UF/uf.py" <<'PY'
import re, sys

def text(p):
    try:
        return open(p, encoding="utf-8").read()
    except FileNotFoundError:
        return ""

def collapse(s):
    return " ".join(s.split())

def section(t, title):
    """The lines from the line `title` up to (not incl.) the next `## ` heading."""
    lines = t.split("\n")
    try:
        a = lines.index(title)
    except ValueError:
        return ""
    b = next((i for i in range(a + 1, len(lines)) if lines[i].startswith("## ")), len(lines))
    return "\n".join(lines[a:b])

def sentences(t):
    return re.split(r"(?<=[.!?])\s+(?=[A-Z*`(\"])", collapse(t))

op, a = sys.argv[1], sys.argv[2:]

if op == "sec":
    # sec FILE TITLE: print that section (nothing when absent).
    sys.stdout.write(section(text(a[0]), a[1]))
elif op == "has":
    # has FILE PHRASE...: the file holds every phrase (whitespace collapsed).
    t = collapse(text(a[0]))
    sys.exit(0 if t and all(collapse(p) in t for p in a[1:]) else 1)
elif op == "hasi":
    # hasi FILE PHRASE...: the same, case ignored.
    t = collapse(text(a[0])).lower()
    sys.exit(0 if t and all(collapse(p).lower() in t for p in a[1:]) else 1)
elif op == "sent":
    # sent FILE REGEX...: one sentence matches every regex (case ignored); an argument starting
    # with = is a literal text instead.
    def m(r, s):
        return collapse(r[1:]) in s if r.startswith("=") else re.search(r, s, re.I)
    ok = any(all(m(r, s) for r in a[1:]) for s in sentences(text(a[0])))
    sys.exit(0 if ok else 1)
elif op == "before":
    # before FILE A B: A and B are both there, and the first A comes before the first B.
    t = collapse(text(a[0])); i, j = t.find(collapse(a[1])), t.find(collapse(a[2]))
    sys.exit(0 if i >= 0 and j >= 0 and i < j else 1)
elif op == "after":
    # after FILE: `## Update from main` is a heading placed after `## My work`.
    lines = text(a[0]).split("\n")
    try:
        sys.exit(0 if lines.index("## Update from main") > lines.index("## My work") else 1)
    except ValueError:
        sys.exit(1)
elif op == "steps":
    # steps FILE K: the numbered steps of `## My work` are exactly 1..K.
    got = [int(m.group(1)) for l in section(text(a[0]), "## My work").split("\n")
           for m in [re.match(r"^(\d+)\. ", l)] if m]
    sys.exit(0 if got == list(range(1, int(a[1]) + 1)) else 1)
elif op == "item":
    # item FILE START: print the text from the line starting START to the next numbered step.
    lines = text(a[0]).split("\n")
    try:
        i = next(k for k, l in enumerate(lines) if l.startswith(a[1]))
    except StopIteration:
        sys.exit(1)
    j = next((k for k in range(i + 1, len(lines)) if re.match(r"^(\d+\. |## )", lines[k])), len(lines))
    sys.stdout.write("\n".join(lines[i:j]))
elif op == "fence":
    # fence FILE ROLE: a fenced block is exactly the merge example of criterion 3 with ROLE.
    want = ["merge: bring main <M7> into #<n>", "", "Refs #<n>", "",
            f"Factory-Role: {a[1]}", "Co-Authored-By: A. Person <a.person@example.com>"]
    blocks, cur = [], None
    for l in text(a[0]).split("\n"):
        if l.strip().startswith("```"):
            if cur is None:
                cur = []
            else:
                blocks.append(cur); cur = None
        elif cur is not None:
            cur.append(l.strip())
    sys.exit(0 if want in blocks else 1)
elif op == "heading":
    # heading FILE ROLE: a hand-off heading `### <emoji> ROLE — Update from main, hand-off <k>`.
    rx = r"^### \S+ " + re.escape(a[1]) + r" — Update from main, hand-off <k>\s*$"
    sys.exit(0 if any(re.match(rx, l.strip()) for l in text(a[0]).split("\n")) else 1)
elif op == "refrozen":
    # refrozen FILE: print the `**Re-frozen fixtures:**` paragraph when it sits in check 2.
    lines = text(a[0]).split("\n")
    try:
        i = next(k for k, l in enumerate(lines) if l.startswith("2. **Test integrity**"))
    except StopIteration:
        sys.exit(1)
    j = next((k for k in range(i + 1, len(lines)) if re.match(r"^(\d+\. |## )", lines[k])), len(lines))
    p = next((k for k in range(i, j) if lines[k].lstrip().startswith("**Re-frozen fixtures:**")), None)
    if p is None:
        sys.exit(1)
    q = next((k for k in range(p + 1, j) if not lines[k].strip()), j)
    sys.stdout.write("\n".join(lines[p:q]))
elif op == "asks":
    # asks FILE: print the `- **Asks you:**` bullet with its wrapped lines.
    lines = text(a[0]).split("\n")
    try:
        i = next(k for k, l in enumerate(lines) if l.startswith("- **Asks you:**"))
    except StopIteration:
        sys.exit(1)
    out = [lines[i]]
    for l in lines[i + 1:]:
        if not l.strip() or l.startswith("- ") or l.startswith("#"):
            break
        out.append(l)
    sys.stdout.write("\n".join(out))
elif op == "cmd":
    # cmd FILE: the command of criterion 18's text (the backticked python3 ... issue-labels).
    t = collapse(text(a[0]))
    m = re.search(r"When the topic you took carries `factory:needs-human`.*?remove only the lock with `(python3 [^`]*issue-labels[^`]*)`", t)
    if not m:
        sys.exit(1)
    print(m.group(1))
elif op == "verbs":
    # verbs FORGE: the verbs of forge.py's VERBS table, sorted, one per line.
    import ast
    for n in ast.parse(text(a[0])).body:
        if isinstance(n, ast.Assign) and getattr(n.targets[0], "id", "") == "VERBS":
            print("\n".join(sorted(k.value for k in n.value.keys)))
else:
    sys.exit(2)
PY
uf() { python3 "$UF/uf.py" "$@"; }

# The `## Update from main` section of each SOUL, source and render (empty when absent).
for r in "${UF_ROLES[@]}"; do
  uf sec "$KIT/squad/bots/$r/SOUL.md" '## Update from main' > "$UF/sec.$r.md"
  uf sec "$UF_OUT/bots/$r/SOUL.md" '## Update from main' > "$UF/rsec.$r.md"
done

# --- Throwaway repos ----------------------------------------------------------------------------
# uf_new: a fresh repo (UF_R): main and the topic branch factory/1-a both at the initial commit
# (UF_INIT), lanes specs/, tests/, protected .github/ and .factory/.
UF_N=0
ug() { git -C "$UF_R" "$@"; }
uf_new() {
  UF_N=$((UF_N + 1)); UF_R="$UF/r$UF_N"; git init -q -b main "$UF_R"
  ug config user.email t@t; ug config user.name t; ug config merge.conflictstyle merge
  mkdir -p "$UF_R/.factory" "$UF_R/.github/workflows" "$UF_R/specs" "$UF_R/src" "$UF_R/tests"
  printf 'paths:\n  specs: specs/\n  tests: tests/\n  protected: [.github/, .factory/]\n' > "$UF_R/.factory/project.yaml"
  local f; for f in tests/a.sh src/a.sh src/b.sh src/c.sh specs/1-a.md .github/workflows/ci.yml; do echo init > "$UF_R/$f"; done
  ug add -A; ug commit -qm init; UF_INIT=$(uf_sha HEAD)
  ug branch -q factory/1-a
}
uf_sha()    { ug log -1 --format=%H "$1"; }
uf_on()     { ug checkout -q "$@"; }
uf_set()    { mkdir -p "$UF_R/$(dirname "$1")"; printf '%s\n' "$2" > "$UF_R/$1"; ug add -A; }
uf_commit() { ug commit -q -m "$1" ${2:+-m "Factory-Role: $2"}; }   # SUBJECT [ROLE]
uf_ch()     { uf_set "$1" "$2"; uf_commit "change $1" "${3:-}"; }   # FILE TEXT [ROLE]
uf_rm()     { ug rm -q -- "$1"; uf_commit "remove $1" "${2:-}"; }   # FILE [ROLE]
# uf_moved: main is done. UF_M / UF_M7, and main's tip is the remote-tracking ref of BASE_REF.
uf_moved()  { UF_M=$(uf_sha main); UF_M7=${UF_M:0:7}; ug update-ref "refs/remotes/$UF_OM" "$UF_M"; }
# uf_u0: the topic is done: UF_U0 is its head, checked out.
uf_u0()     { uf_on factory/1-a; UF_U0=$(uf_sha HEAD); }
# uf_merge REF: start a merge of REF (no commit); the conflicted files go to $UF/conflicts.
uf_merge()  { ug merge -q --no-ff --no-commit "$1" >/dev/null 2>&1 || true; ug diff --name-only --diff-filter=U > "$UF/conflicts"; }
uf_conflicts() { [ "$(cat "$UF/conflicts")" = "$(printf '%s\n' "$@")" ]; }
# uf_msg ROLE: the merge message of criterion 3 (no Factory-Role line when ROLE is empty).
uf_msg() {
  if [ -n "$1" ]; then
    printf 'merge: bring main %s into #1\n\nRefs #1\n\nFactory-Role: %s\nCo-Authored-By: A. Person <a.person@example.com>\n' "$UF_M7" "$1"
  else
    printf 'merge: bring main %s into #1\n\nRefs #1\n\nCo-Authored-By: A. Person <a.person@example.com>\n' "$UF_M7"
  fi > "$UF/msg"
}
uf_mcommit() { uf_msg "$1"; ug commit -q -F "$UF/msg"; UF_G=$(uf_sha HEAD); }   # ROLE
# uf_guard: the guard on the topic's PR range; output in $UF/out, exit code in $UF/out.rc.
uf_guard() {
  local h rc=0; h=$(uf_sha HEAD)
  (cd "$UF_R" && BASE="$UF_INIT" HEAD="$h" REF=factory/1-a BASE_REF=main bash "$UF/guard.sh") > "$UF/out" 2>&1 || rc=$?
  echo "$rc" > "$UF/out.rc"
}
uf_rc()     { [ "$(cat "$UF/out.rc")" = "$1" ]; }
uf_files()  { grep '^  - ' "$UF/out" || true; }
uf_only()   { [ "$(uf_files)" = "$(printf '  - %s\n' "$@")" ]; }
uf_ok()     { grep -qF "✅ ${1:0:7} " "$UF/out"; }                     # SHA got its ✅ line
uf_isa()    { local rc=0; ug "$UF_MB" --is-ancestor "$1" HEAD || rc=$?; [ "$rc" = "$2" ]; }   # SHA RC
uf_remerge(){ ug show --remerge-diff --no-renames --format= --name-only "$1"; }
uf_role()   { [ "$(ug log -1 --format='%(trailers:key=Factory-Role,valueonly)' "$1" | head -n1 | tr -d '[:space:]')" = "$2" ]; }
uf_tree()   { ug diff-tree --no-commit-id --name-only -r "$1"; }
uf_blob()   { [ "$(ug show "$1:$2")" = "$3" ]; }                         # REV FILE TEXT
uf_nomark() { ! ug grep -q '^<<<<<<<' HEAD --; }

# The "both" procedure of criterion 6, from UF_U0 with the merge of UF_M conflicting in code and
# tests/. uf_both_p FILE=TEXT|FILE=-...: dev's commit P on the topic (a file set to TEXT, or
# removed with -). uf_both_d FILE...: D on top of M, each file as in P. uf_both_t TEXT ROLE:
# tests' merge of D, tests/a.sh resolved to TEXT.
uf_both_p() {
  uf_on factory/1-a; local kv f v
  for kv in "$@"; do f=${kv%%=*}; v=${kv#*=}
    if [ "$v" = - ]; then ug rm -q --ignore-unmatch -- "$f"; else uf_set "$f" "$v"; fi
  done
  ug commit -q --allow-empty -m "$UF_P_SUBJ" -m "Refs #1" -m "Factory-Role: dev"; UF_P=$(uf_sha HEAD)
}
uf_both_d() {
  local f; UF_DB="update/1-$UF_M7"; UF_DRC=0
  ug checkout -q -b "$UF_DB" "$UF_M"
  for f in "$@"; do
    if ug cat-file -e "$UF_P:$f" 2>/dev/null; then ug checkout -q "$UF_P" -- "$f" || UF_DRC=1
    else ug rm -q --ignore-unmatch -- "$f" || UF_DRC=1; fi
  done
  ug commit -q --allow-empty -m "fix: bring the code resolution onto main $UF_M7" -m "Refs #1" -m "Factory-Role: dev"
  UF_D=$(uf_sha HEAD)
}
uf_both_t() {
  uf_on factory/1-a; uf_merge "$UF_D"; cp "$UF/conflicts" "$UF/conflicts.d"
  uf_set tests/a.sh "$1"; uf_mcommit "$2"; ug branch -q -D "$UF_DB"
}
# uf_both_repo: criterion 6's scenario up to U0 (main and the topic change the same line of
# tests/a.sh and src/a.sh; main also changes src/b.sh).
uf_both_repo() {
  uf_new; uf_on main; uf_ch tests/a.sh main; uf_ch src/a.sh main; uf_ch src/b.sh main; uf_moved
  uf_on factory/1-a; uf_ch tests/a.sh topic tests; uf_ch src/a.sh topic dev; uf_u0
}

# --- AC1 ----------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  S="$KIT/squad/bots/$r/SOUL.md"
  check "#60 AC1 — squad/bots/$r/SOUL.md has a '## Update from main' section after '## My work'" "uf after '$S'"
  k=3; [ "$r" = dev ] && k=4
  check "#60 AC1 — squad/bots/$r/SOUL.md: the steps of '## My work' keep their numbers 1 to $k" "uf steps '$S' $k"
  for p in "git fetch origin {{release_branch}}" "$UF_ISA_SRC" 'git merge --no-ff' 'git diff --name-only --diff-filter=U' 'never rebase' 'never force-push'; do
    check "#60 AC1 — $r SOUL's Update from main section holds \`$p\`" "uf has '$UF/sec.$r.md' \"\$p\""
  done
  check "#60 AC1 — rendered bots/$r/SOUL.md holds \`$UF_ISA_OUT\` and tests/fixtures/, no {{" \
    "uf has '$UF_OUT/bots/$r/SOUL.md' \"\$UF_ISA_OUT\" 'tests/fixtures/' && ! grep -qF '{{' '$UF_OUT/bots/$r/SOUL.md'"
done

# --- AC2 ----------------------------------------------------------------------------------------
check "#60 AC2 — tests: the update runs after its tests are committed and before the hand-over to factory:ready-for-dev" \
  "uf sent '$UF/sec.tests.md' '\\b(after|once)\\b' 'commit' '\\bbefore\\b' 'factory:ready-for-dev'"
check "#60 AC2 — dev: the update runs before dev waits for CI in step 2" \
  "uf sent '$UF/sec.dev.md' '\\bbefore\\b' '\\bCI\\b' 'step 2'"
for r in "${UF_ROLES[@]}"; do
  check "#60 AC2 — $r: the update also runs first when the latest trusted update marker names an M not yet an ancestor" \
    "uf sent '$UF/sec.$r.md' 'first' 'marker' 'ancestor'"
  check "#60 AC2 — $r: the update is needed when the is-ancestor test of origin/{{release_branch}} fails after the fetch" \
    "uf sent '$UF/sec.$r.md' \"=\$UF_ISA_SRC\" 'fail|non-zero'"
  check "#60 AC2 — $r: M is origin/{{release_branch}}, or the main= of an open marker even if main moved" \
    "uf sent '$UF/sec.$r.md' 'origin/\\{\\{release_branch\\}\\}' 'main=' 'moved'"
done
uf item "$KIT/squad/bots/tests/SOUL.md" '3. ' > "$UF/tests-step3.md" || true
uf item "$KIT/squad/bots/dev/SOUL.md" '4. ' > "$UF/dev-step4.md" || true
check "#60 AC2 — tests step 3 (comment on the PR, hand over to factory:ready-for-dev) names the Update from main section" \
  "uf has '$UF/tests-step3.md' 'factory:ready-for-dev' 'Update from main'"
check "#60 AC2 — dev step 4 names the Update from main section" "uf has '$UF/dev-step4.md' 'factory:in-review' 'Update from main'"

# --- AC3 ----------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  check "#60 AC3 — $r SOUL gives the fenced merge example with Factory-Role: $r then Co-Authored-By:" "uf fence '$UF/sec.$r.md' $r"
  check "#60 AC3 — $r SOUL: never a rebase, a squash, an octopus merge or a force-push" \
    "uf hasi '$UF/sec.$r.md' rebase squash octopus force-push"
  check "#60 AC3 — $r SOUL: <M7> is the first 7 characters of M" "uf sent '$UF/sec.$r.md' '<M7>' '\\b(7|seven)\\b'"
done
uf_new; uf_on main; uf_ch tests/m.sh main; uf_ch src/m.sh main; uf_moved
uf_on factory/1-a; uf_ch tests/t.sh topic tests; uf_ch src/t.sh topic dev; uf_u0
for r in "${UF_ROLES[@]}"; do
  ug checkout -q -B factory/1-a "$UF_U0"; uf_merge "$UF_M"; uf_mcommit "$r"; uf_guard
  check "#60 AC3 — a clean merge of a moved main (tests/ and src/ changed) with Factory-Role: $r passes the guard" \
    "uf_rc 0 && uf_ok '$UF_G' && [ -z \"\$(cat '$UF/conflicts')\" ]"
  check "#60 AC3 — the $r merge has two parents and the trailer prints $r" \
    "[ \$(ug rev-list --parents -n1 '$UF_G' | wc -w) = 3 ] && uf_role '$UF_G' $r && [ \"\$(ug log -1 --format=%s '$UF_G')\" = \"merge: bring main \$UF_M7 into #1\" ]"
done

# --- AC4 ----------------------------------------------------------------------------------------
uf_new; uf_on main; uf_ch tests/a.sh main; uf_moved
uf_on factory/1-a; uf_ch tests/a.sh topic tests; uf_ch src/t.sh topic dev; uf_u0
uf_merge "$UF_M"
check "#60 AC4 — topic and main change the same line of tests/a.sh: only tests/a.sh conflicts" "uf_conflicts tests/a.sh"
ug merge --abort
check "#60 AC4 — git merge --abort leaves the topic at U0 with nothing to push" "[ \"\$(uf_sha HEAD)\" = '$UF_U0' ] && [ -z \"\$(ug status --porcelain)\" ]"
for r in "${UF_ROLES[@]}"; do
  ug checkout -q -B factory/1-a "$UF_U0"; uf_merge "$UF_M"; uf_set tests/a.sh resolved; uf_mcommit "$r"; uf_guard
  if [ "$r" = tests ]; then
    check "#60 AC4 — the merge resolving tests/a.sh with Factory-Role: tests passes" "uf_rc 0 && uf_ok '$UF_G'"
  else
    check "#60 AC4 — the same merge with Factory-Role: dev fails and lists '  - tests/a.sh'" "uf_rc 1 && uf_only tests/a.sh"
  fi
done
for r in "${UF_ROLES[@]}"; do
  check "#60 AC4/AC5 — $r SOUL: a conflict outside its lane is met with git merge --abort and a hand-off" \
    "uf has '$UF/sec.$r.md' 'git merge --abort' && uf hasi '$UF/sec.$r.md' 'hand-off 1'"
done

# --- AC5 ----------------------------------------------------------------------------------------
uf_new; uf_on main; uf_ch src/a.sh main; uf_moved
uf_on factory/1-a; uf_ch tests/t.sh topic tests; uf_ch src/a.sh topic dev; uf_u0
uf_merge "$UF_M"
check "#60 AC5 — topic and main change the same line of src/a.sh: only src/a.sh conflicts" "uf_conflicts src/a.sh"
ug merge --abort
for r in dev tests; do
  ug checkout -q -B factory/1-a "$UF_U0"; uf_merge "$UF_M"; uf_set src/a.sh resolved; uf_mcommit "$r"; uf_guard
  if [ "$r" = dev ]; then
    check "#60 AC5 — the merge resolving src/a.sh with Factory-Role: dev passes" "uf_rc 0 && uf_ok '$UF_G'"
  else
    check "#60 AC5 — the same merge with Factory-Role: tests fails and lists '  - src/a.sh'" "uf_rc 1 && uf_only src/a.sh"
  fi
done

# --- AC6 ----------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  check "#60 AC6 — $r SOUL gives the both-lanes procedure: P's subject, git commit --allow-empty, the update/<n>-<M7> branch" \
    "uf has '$UF/sec.$r.md' \"\$UF_P_SUBJ\" 'git commit --allow-empty' 'git checkout -b update/<n>-<M7> <M>' 'update/<n>-<M7>'"
  check "#60 AC6 — $r SOUL: D takes each code file from P, or removes it when P has none" \
    "uf has '$UF/sec.$r.md' 'git checkout <P> -- <file>' 'git rm -q --ignore-unmatch -- <file>'"
  check "#60 AC6 — $r SOUL: tests merges D (not M) and deletes the update branch" "uf sent '$UF/sec.$r.md' 'merges? .?D\\b' 'not .?M\\b'"
done
uf_both_repo; uf_merge "$UF_M"
check "#60 AC6 — the merge of M conflicts in tests/a.sh and src/a.sh (both lanes)" "uf_conflicts src/a.sh tests/a.sh"
ug merge --abort
uf_both_p src/a.sh=resolved-src; uf_both_d src/a.sh; uf_both_t resolved-tests tests; uf_guard
check "#60 AC6 — P and D change only code: P src/a.sh, D src/a.sh" \
  "[ \"\$(uf_tree '$UF_P')\" = src/a.sh ] && [ \"\$(uf_tree '$UF_D')\" = src/a.sh ] && [ \"\$(ug log -1 --format=%P '$UF_D')\" = '$UF_M' ]"
check "#60 AC6 — tests' merge of D conflicts only in tests/a.sh" "[ \"\$(cat '$UF/conflicts.d')\" = tests/a.sh ]"
check "#60 AC6 — the guard passes on the PR range and checks P, D and the merge" \
  "uf_rc 0 && uf_ok '$UF_P' && uf_ok '$UF_D' && uf_ok '$UF_G'"
check "#60 AC6 — the merge's --remerge-diff prints only tests/a.sh" "[ \"\$(uf_remerge '$UF_G')\" = tests/a.sh ]"
check "#60 AC6 — M is an ancestor of the head" "uf_isa '$UF_M' 0"
check "#60 AC6 — the head's src/a.sh is P's, src/b.sh main's, tests/a.sh tests' resolution, no <<<<<<< line" \
  "uf_blob HEAD src/a.sh resolved-src && uf_blob HEAD src/b.sh main && uf_blob HEAD tests/a.sh resolved-tests && uf_nomark"
check "#60 AC6 — the branch update/1-<M7> is deleted" "! ug show-ref -q --verify 'refs/heads/update/1-$UF_M7'"
for r in tests dev; do
  ug checkout -q -B factory/1-a "$UF_U0"; uf_merge "$UF_M"; uf_set src/a.sh resolved-src; uf_set tests/a.sh resolved-tests
  uf_mcommit "$r"; uf_guard
  o=src/a.sh; [ "$r" = dev ] && o=tests/a.sh
  check "#60 AC6 — control: a single merge of M resolving both files fails with Factory-Role: $r and lists '  - $o'" \
    "uf_rc 1 && uf_only '$o'"
done
# Variant "deleted by main": main deletes src/c.sh, the topic changes it; dev deletes it.
uf_new; uf_on main; uf_ch tests/a.sh main; uf_rm src/c.sh; uf_moved
uf_on factory/1-a; uf_ch tests/a.sh topic tests; uf_ch src/c.sh topic dev; uf_u0
uf_merge "$UF_M"
check "#60 AC6 — variant deleted by main: the merge of M conflicts in src/c.sh and tests/a.sh" "uf_conflicts src/c.sh tests/a.sh"
ug merge --abort
uf_both_p src/c.sh=-
check "#60 AC6 — variant deleted by main: P deletes src/c.sh and changes nothing else" \
  "[ \"\$(uf_tree '$UF_P')\" = src/c.sh ] && ! ug cat-file -e '$UF_P:src/c.sh' 2>/dev/null"
ug checkout -q -b uf-probe "$UF_M"
check "#60 AC6 — variant deleted by main: git checkout <P> -- src/c.sh would fail" "! ug checkout '$UF_P' -- src/c.sh"
check "#60 AC6 — variant deleted by main: git rm -q --ignore-unmatch -- src/c.sh exits 0" "ug rm -q --ignore-unmatch -- src/c.sh"
uf_on -f factory/1-a; ug branch -q -D uf-probe
uf_both_d src/c.sh
check "#60 AC6 — variant deleted by main: D changes no file and its tree is M's" \
  "[ '$UF_DRC' = 0 ] && [ -z \"\$(uf_tree '$UF_D')\" ] && [ \"\$(ug log -1 --format=%T '$UF_D')\" = \"\$(ug log -1 --format=%T '$UF_M')\" ]"
uf_both_t resolved-tests tests; uf_guard
check "#60 AC6 — variant deleted by main: after tests' merge of D the guard passes, --remerge-diff prints only tests/a.sh" \
  "uf_rc 0 && [ \"\$(uf_remerge '$UF_G')\" = tests/a.sh ]"
check "#60 AC6 — variant deleted by main: M is an ancestor of the head, which has no src/c.sh" \
  "uf_isa '$UF_M' 0 && [ ! -e '$UF_R/src/c.sh' ] && ! ug cat-file -e HEAD:src/c.sh 2>/dev/null"
# Second variant: main changes src/c.sh, the topic deletes it; dev resolves by deleting it.
uf_new; uf_on main; uf_ch tests/a.sh main; uf_ch src/c.sh main; uf_moved
uf_on factory/1-a; uf_ch tests/a.sh topic tests; uf_rm src/c.sh dev; uf_u0
uf_merge "$UF_M"; ug merge --abort
uf_both_p src/c.sh=-; uf_both_d src/c.sh
check "#60 AC6 — second variant: P changes no file, D lists only src/c.sh (deleted)" \
  "[ -z \"\$(uf_tree '$UF_P')\" ] && [ \"\$(uf_tree '$UF_D')\" = src/c.sh ] && ! ug cat-file -e '$UF_D:src/c.sh' 2>/dev/null"
uf_both_t resolved-tests tests; uf_guard
check "#60 AC6 — second variant: the guard passes and the merge's --remerge-diff prints only tests/a.sh" \
  "uf_rc 0 && [ \"\$(uf_remerge '$UF_G')\" = tests/a.sh ] && uf_isa '$UF_M' 0"

# --- AC7 ----------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  f="$UF/sec.$r.md"
  check "#60 AC7 — $r SOUL: Rule: $UF_RULE7" "uf has '$f' \"\$UF_RULE7\""
  check "#60 AC7 — $r SOUL: the Question, If human:go and If human:no-go lines of a conflict in specs or a protected path" \
    "uf has '$f' \"\$UF_Q7\" \"\$UF_GO\" \"\$UF_NOGO\""
  check "#60 AC7 — $r SOUL: the update-escalated and factory:next markers, then factory:needs-human" \
    "uf has '$f' '<!-- factory:update-escalated main=<M> -->' '<!-- factory:next=' 'factory:needs-human'"
done

# --- AC8 ----------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  f="$UF/sec.$r.md"; other=factory:ready-for-dev; [ "$r" = dev ] && other=factory:ready-for-tests
  check "#60 AC8 — $r SOUL: a hand-off comment headed '### <emoji> $r — Update from main, hand-off <k>'" "uf heading '$f' $r"
  check "#60 AC8 — $r SOUL: the hand-off marker <!-- factory:update main=<M> from=<U0> handoff=<k> -->" \
    "uf has '$f' '<!-- factory:update main=' 'handoff=' '<!-- factory:update main=<M> from=<U0> handoff=<k> -->'"
  check "#60 AC8 — $r SOUL: <k> counts the trusted markers read with forge.py comments" "uf has '$f' 'forge.py comments'"
  check "#60 AC8 — $r SOUL: the hand-off gives the topic to $other" "uf has '$f' \"--add \$other\""
done

# --- AC9 ----------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  f="$UF/sec.$r.md"
  check "#60 AC9 — $r SOUL: Rule: $UF_RULE9" "uf has '$f' \"\$UF_RULE9\""
  check "#60 AC9 — $r SOUL: the Question of an update not finished after 2 hand-offs" "uf has '$f' \"\$UF_Q9\""
  check "#60 AC9 — $r SOUL: the number 2 in the same sentence as hand-off" "uf sent '$f' '\\b2\\b' 'hand-off'"
done

# --- AC10 ---------------------------------------------------------------------------------------
check "#60 AC10 — tests SOUL defines a re-freezable fixture with producer, \$OUT, cmp and disagreement" \
  "uf hasi '$UF/sec.tests.md' 're-freezable' && uf has '$UF/sec.tests.md' 'producer' '\$OUT' 'cmp' 'disagreement' 'diff -r' '{{tests}}fixtures/'"
check "#60 AC10 — the definition's four points (a)-(d), with git checkout <G> -- <files>" \
  "uf has '$UF/sec.tests.md' '(a)' '(b)' '(c)' '(d)' 'git checkout <G> -- <files>'"

# --- AC11 ---------------------------------------------------------------------------------------
check "#60 AC11 — tests SOUL: the re-freeze commit 'test: re-freeze fixtures after merging main', Factory-Role: tests" \
  "uf has '$UF/sec.tests.md' \"\$UF_Z_SUBJ\" 'Factory-Role: tests'"
check "#60 AC11 — tests SOUL: a conflicting fixture is resolved with git checkout --ours" "uf has '$UF/sec.tests.md' 'git checkout --ours'"
check "#60 AC11 — dev SOUL: a merge that needs a re-freeze goes to tests" "uf hasi '$UF/sec.dev.md' 're-freeze'"
uf_new; uf_on main; uf_ch src/b.sh main-b; uf_moved
uf_on factory/1-a; mkdir -p "$UF_R/tests/fixtures"
(cd "$UF_R" && OUT=tests/fixtures/f.txt bash -c 'cat src/a.sh src/b.sh > "$OUT"'); ug add -A; uf_commit "test: add the fixture" tests
uf_ch src/t.sh topic dev; uf_u0
uf_merge "$UF_M"; uf_mcommit dev
check "#60 AC11 — stale fixture, no conflict: the clean dev merge leaves tests/fixtures/f.txt stale" \
  "[ -z \"\$(cat '$UF/conflicts')\" ] && ! (cd '$UF_R' && cat src/a.sh src/b.sh | cmp -s - tests/fixtures/f.txt)"
uf_refreeze() { (cd "$UF_R" && OUT=tests/fixtures/f.txt bash -c 'cat src/a.sh src/b.sh > "$OUT"'); ug add -A; uf_commit "$UF_Z_SUBJ" "$1"; UF_Z=$(uf_sha HEAD); }
uf_refreeze tests; uf_guard
check "#60 AC11 — the clean dev merge then the re-freeze commit with Factory-Role: tests pass" \
  "uf_rc 0 && uf_ok '$UF_G' && uf_ok '$UF_Z' && [ \"\$(uf_tree '$UF_Z')\" = tests/fixtures/f.txt ]"
ug reset -q --hard "$UF_G"; uf_refreeze dev; uf_guard
check "#60 AC11 — the same re-freeze commit with Factory-Role: dev fails and lists '  - tests/fixtures/f.txt'" \
  "uf_rc 1 && uf_only tests/fixtures/f.txt"

# --- AC12 ---------------------------------------------------------------------------------------
check "#60 AC12 — tests SOUL: the PR note heading, its table header and the refreeze marker" \
  "uf has '$UF/sec.tests.md' '### 🧪 tests — Re-frozen fixtures' '| Fixture | Producer | Moved by | Diff |' '<!-- factory:refreeze main='"

# --- AC13 ---------------------------------------------------------------------------------------
UF_RV="$KIT/squad/bots/review/SOUL.md"
uf refrozen "$UF_RV" > "$UF/refrozen.md" || true
uf refrozen "$UF_OUT/bots/review/SOUL.md" > "$UF/refrozen.out.md" || true
check "#60 AC13 — review check 2 (Test integrity) holds a paragraph starting **Re-frozen fixtures:**" "[ -s '$UF/refrozen.md' ]"
check "#60 AC13 — review keeps its four checks, titles and order" \
  "[ \"\$(grep -E '^[1-9]\\. \\*\\*' '$UF_RV' | sed 's/\\*\\*:.*/**/; s/\\*\\* .*/**/')\" = \"\$(printf '%s\\n' '1. **Spec compliance**' '2. **Test integrity**' '3. **Security**' '4. **Quality**')\" ]"
check "#60 AC13 — the paragraph: each trusted factory:refreeze note, in an Orca worker that changes and pushes nothing" \
  "uf has '$UF/refrozen.md' 'factory:refreeze' 'Orca worker' && uf hasi '$UF/refrozen.md' 'trusted' 'push'"
check "#60 AC13 — the paragraph: (i) Moved by commits in git rev-list <U0>..<M>, M an ancestor of origin/{{release_branch}}" \
  "uf has '$UF/refrozen.md' '(i)' 'git rev-list <U0>..<M>' 'origin/{{release_branch}}'"
check "#60 AC13 — the paragraph: (ii) Z has Factory-Role: tests and changes only the fixtures in the note" \
  "uf has '$UF/refrozen.md' '(ii)' 'Factory-Role: tests'"
check "#60 AC13 — the paragraph: (iii) and (iv) run the producer, (iv) after git checkout <G> --, byte for byte" \
  "uf has '$UF/refrozen.md' '(iii)' '(iv)' 'producer' 'git checkout <G> --' 'byte for byte'"
check "#60 AC13 — the paragraph: (v) every re-freeze commit has a note; a failure escalates under disagreement, not Ready" \
  "uf has '$UF/refrozen.md' '(v)' \"\$UF_Z_SUBJ\" 'disagreement' 'Ready'"
check "#60 AC13 — rendered bots/review/SOUL.md holds the paragraph, no {{" \
  "[ -s '$UF/refrozen.out.md' ] && ! grep -qF '{{' '$UF_OUT/bots/review/SOUL.md'"
# The scenario: (i)-(iv) as written, producer `cat src/a.sh src/b.sh > "$OUT"`.
UF_PROD='cat src/a.sh src/b.sh > "$OUT"'
# uf_review F U0 M G Z MOVED...: runs (i)-(iv) in an Orca-worker-like worktree of the throwaway
# repo; prints the points that fail, one per line (nothing when all pass).
uf_review() {
  local f=$1 u0=$2 m=$3 g=$4 z=$5 c x files=(); shift 5
  local w="$UF/wt"; rm -rf "$w"; ug worktree prune
  # (i)
  local i_ok=1
  for c in "$@"; do ug rev-list "$u0..$m" | grep -x "$c" >/dev/null || i_ok=0; done
  ug "$UF_MB" --is-ancestor "$m" "$UF_OM" || i_ok=0
  [ $i_ok = 1 ] || echo i
  # (ii)
  { uf_role "$z" tests && [ "$(uf_tree "$z")" = "$f" ]; } || echo ii
  # (iii)
  ug worktree add -q --detach "$w" "$u0" >/dev/null 2>&1
  (cd "$w" && OUT="$UF/p3" bash -c "$UF_PROD")
  ug show "$u0:$f" > "$UF/f3"; cmp -s "$UF/p3" "$UF/f3" || echo iii
  # (iv)
  for c in "$@"; do while IFS= read -r x; do files+=("$x"); done < <(uf_tree "$c"); done
  for x in "${files[@]}"; do
    if ug cat-file -e "$g:$x" 2>/dev/null; then git -C "$w" checkout -q "$g" -- "$x"
    else git -C "$w" rm -q --ignore-unmatch -- "$x"; fi
  done
  (cd "$w" && OUT="$UF/p4" bash -c "$UF_PROD")
  ug show "$z:$f" > "$UF/f4"; cmp -s "$UF/p4" "$UF/f4" || echo iv
  ug worktree remove -f "$w" >/dev/null 2>&1 || true
}
uf_fails() { [ "$(cat "$UF/review.out")" = "$*" ]; }   # the failing points, space-separated
uf_new; uf_on main
uf_ch src/b.sh main-b; UF_C1=$(uf_sha HEAD); uf_ch src/a.sh main-a; UF_C2=$(uf_sha HEAD); uf_ch README.md main; uf_moved
uf_on factory/1-a; mkdir -p "$UF_R/tests/fixtures"
(cd "$UF_R" && OUT=tests/fixtures/f.txt bash -c "$UF_PROD"); ug add -A; uf_commit "test: add the fixture" tests
uf_ch src/t.sh topic dev; UF_TC=$(uf_sha HEAD); uf_u0
uf_merge "$UF_M"; uf_mcommit dev; uf_refreeze tests
uf_review tests/fixtures/f.txt "$UF_U0" "$UF_M" "$UF_G" "$UF_Z" "$UF_C1" "$UF_C2" > "$UF/review.out" 2>&1
check "#60 AC13 — scenario: an honest re-freeze passes (i)-(iv)" "uf_fails"
uf_review tests/fixtures/f.txt "$UF_U0" "$UF_M" "$UF_G" "$UF_Z" "$UF_C2" > "$UF/review.out" 2>&1
check "#60 AC13 — control: a note that omits the main commit that changed src/b.sh fails (iv)" "uf_fails iv"
UF_ZOK=$UF_Z
ug reset -q --hard "$UF_G"; (cd "$UF_R" && OUT=tests/fixtures/f.txt bash -c "$UF_PROD" && echo extra >> tests/fixtures/f.txt)
ug add -A; uf_commit "$UF_Z_SUBJ" tests; UF_ZX=$(uf_sha HEAD)
uf_review tests/fixtures/f.txt "$UF_U0" "$UF_M" "$UF_G" "$UF_ZX" "$UF_C1" "$UF_C2" > "$UF/review.out" 2>&1
check "#60 AC13 — control: a re-frozen fixture with one extra hand-written line fails (iv)" "uf_fails iv"
uf_review tests/fixtures/f.txt "$UF_U0" "$UF_M" "$UF_G" "$UF_ZOK" "$UF_C1" "$UF_C2" "$UF_TC" > "$UF/review.out" 2>&1
check "#60 AC13 — control: a Moved by commit that is a topic commit (not in U0..M) fails (i)" "uf_fails i"
# A fixture hand-written at U0, on a second topic branch.
ug checkout -q -B factory/1-a "$UF_INIT"; mkdir -p "$UF_R/tests/fixtures"
uf_set tests/fixtures/f.txt hand-written; uf_commit "test: add the fixture" tests; uf_u0
uf_merge "$UF_M"; uf_mcommit dev; uf_refreeze tests
uf_review tests/fixtures/f.txt "$UF_U0" "$UF_M" "$UF_G" "$UF_Z" "$UF_C1" "$UF_C2" > "$UF/review.out" 2>&1
check "#60 AC13 — control: a fixture hand-written at U0 (not the producer's output) fails (iii)" "uf_fails iii"

# --- AC14 ---------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  f="$UF/sec.$r.md"
  check "#60 AC14 — $r SOUL: update work is not an attempt under dev-attempts" "uf sent '$f' 'dev-attempts' '\\b(not|never)\\b'"
  check "#60 AC14 — $r SOUL: an update is never by itself a reason for disagreement" "uf sent '$f' 'disagreement' '\\b(not|never)\\b'"
  check "#60 AC14 — $r SOUL: guard-violation as today, and the PR's factory-guard checked with forge.py cr-checks" \
    "uf has '$f' 'guard-violation' 'forge.py cr-checks' 'factory-guard'"
done
check "#60 AC14 — dev step 3's dev-attempts sentence stays as is" \
  "uf has '$KIT/squad/bots/dev/SOUL.md' '3. If the tests still fail after the number of serious attempts the rule \`dev-attempts\` in \`{{squad_home}}/policy.yaml\` gives: **don'\"'\"'t touch the tests**. Escalate (rule \`dev-attempts\`) and explain why.'"

# --- AC15 ---------------------------------------------------------------------------------------
uf sec "$KIT/squad/FLOW.md" '## The rules of the game' | grep -E '^7\. ' > "$UF/rule7.md" || true
uf sec "$UF_OUT/FLOW.md" '## The rules of the game' | grep -E '^7\. ' > "$UF/rule7.out.md" || true
check "#60 AC15 — FLOW 'The rules of the game' has a rule 7 on bringing a topic up to date with {{release_branch}} by a merge" \
  "uf has '$UF/rule7.md' '{{release_branch}}' && uf hasi '$UF/rule7.md' merge tests dev lane"
check "#60 AC15 — FLOW rule 7: at most twice per update, only a fixture main moved is re-frozen, with a PR note review checks" \
  "uf sent '$UF/rule7.md' 'twice|\\b2\\b' && uf hasi '$UF/rule7.md' 're-frozen' 'note' 'review'"
check "#60 AC15 — rendered FLOW.md holds rule 7 with main, no {{" \
  "uf has '$UF/rule7.out.md' 'main' && ! grep -qF '{{' '$UF_OUT/FLOW.md'"
for d in tests dev review; do
  uf sec "$KIT/docs/bots/$d.md" '## What it does' > "$UF/doc.$d.md"
done
check "#60 AC15 — docs/bots/tests.md 'What it does': merges main, hands the topic to dev, re-freezes with a note" \
  "uf hasi '$UF/doc.tests.md' main merge hand re-free note"
check "#60 AC15 — docs/bots/dev.md 'What it does': merges main in its lane and hands the topic to tests" \
  "uf hasi '$UF/doc.dev.md' main merge hand tests"
check "#60 AC15 — docs/bots/review.md 'What it does': checks every change of a re-frozen fixture comes from a main commit" \
  "uf hasi '$UF/doc.review.md' re-frozen main commit"
for d in tests dev; do
  uf asks "$KIT/docs/bots/$d.md" > "$UF/asks.$d.md" || true
  check "#60 AC15 — docs/bots/$d.md 'Asks you' adds a conflict in specs or a protected path, and an update not finished after 2 hand-offs" \
    "uf hasi '$UF/asks.$d.md' conflict 'protected path' 'hand-offs' && uf sent '$UF/asks.$d.md' '\\b2\\b' 'hand-off'"
done

# --- AC16 ---------------------------------------------------------------------------------------
check "#60 AC16 — every check run before this file passed" "[ -s '$UF/before.txt' ] && ! grep -q '^  ✗' '$UF/before.txt'"
check "#60 AC16 — no new label: the rendered labels.yaml is the frozen one of tests/fixtures/render.before-54" \
  "cmp -s '$UF_OUT/labels.yaml' '$KIT/tests/fixtures/render.before-54/labels.yaml'"
# release-queue comes from #77 (its criterion 3 adds it on purpose), issue-part, issue-split and split-check
# from #67: the update of #60 itself needs no verb.
UF_VERBS='comment-create comments cr-checks cr-close cr-create cr-diff cr-merge cr-ready cr-view issue-body issue-claim issue-close issue-count issue-create issue-deps issue-labels issue-list issue-locked-at issue-next issue-owner-topic issue-part issue-search issue-split issue-stale issue-take issue-taken issue-view label-create release-create release-queue run-list run-watch split-check'
check "#60 AC16 — squad/forge.py gains no verb" "[ \"\$(uf verbs '$KIT/squad/forge.py' | tr '\\n' ' ' | sed 's/ \$//')\" = \"\$UF_VERBS\" ]"
check "#60 AC16 — the guard workflow and its template are still identical" \
  "cmp -s '$KIT/.github/workflows/factory-guard.yml' '$UF_TPL'"

# --- AC17 ---------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  f="$KIT/squad/bots/$r/SOUL.md"; o="$UF_OUT/bots/$r/SOUL.md"
  check "#60 AC17 — $r SOUL holds both Questions, the If human:go and If human:no-go texts, and the update-escalated marker" \
    "uf has '$f' \"\$UF_Q7\" \"\$UF_Q9\" \"\$UF_GO\" \"\$UF_NOGO\" '<!-- factory:update-escalated main='"
  check "#60 AC17 — $r SOUL: on a topic with a trusted factory:update-escalated marker, first the is-ancestor test of <M>" \
    "uf has '$UF/sec.$r.md' \"\$UF_ISA_M\" && uf sent '$UF/sec.$r.md' 'factory:update-escalated' '\\bbefore\\b'"
  check "#60 AC17 — rendered bots/$r/SOUL.md holds the If human:go text with Yoan and tests/, no {{" \
    "uf has '$o' \"\$UF_GO_OUT\" \"\$UF_Q7\" \"\$UF_Q9\" && ! grep -qF '{{' '$o'"
done
uf_both_repo
# By hand: the owner's own name on P and D, with the Factory-Role: dev trailer.
ug config user.name Owner; uf_both_p src/a.sh=resolved-src; uf_both_d src/a.sh; ug config user.name t
uf_both_t resolved-tests tests; uf_guard
check "#60 AC17 — (a) the owner's way out: P and D by hand with Factory-Role: dev, then tests' merge of D, pass the guard" \
  "uf_rc 0 && uf_ok '$UF_P' && uf_ok '$UF_D' && uf_ok '$UF_G'"
check "#60 AC17 — (a) then the is-ancestor test of <M> exits 0" "uf_isa '$UF_M' 0"
ug checkout -q -B factory/1-a "$UF_U0"
check "#60 AC17 — (c) on the topic branch before any merge, the is-ancestor test of <M> exits 1" "uf_isa '$UF_M' 1"
uf_merge "$UF_M"; uf_set src/a.sh resolved-src; uf_set tests/a.sh resolved-tests; uf_mcommit ""; uf_guard
check "#60 AC17 — (b) a single merge of M resolving both files with no Factory-Role fails and lists '  - tests/a.sh'" \
  "uf_rc 1 && uf_only tests/a.sh && grep -qF '(no role)' '$UF/out'"

# --- AC18 ---------------------------------------------------------------------------------------
for r in "${UF_ROLES[@]}"; do
  f="$KIT/squad/bots/$r/SOUL.md"; o="$UF_OUT/bots/$r/SOUL.md"
  check "#60 AC18 — $r SOUL: its section holds the needs-human text before the first is-ancestor test of <M>" \
    "uf has '$UF/sec.$r.md' \"\$UF_NH\" && uf before '$UF/sec.$r.md' \"\$UF_NH\" \"\$UF_ISA_M\""
  check "#60 AC18 — rendered bots/$r/SOUL.md holds the needs-human text before the first is-ancestor test of <M>, no {{" \
    "uf has '$UF/rsec.$r.md' \"\$UF_NH_OUT\" && uf before '$UF/rsec.$r.md' \"\$UF_NH_OUT\" \"\$UF_ISA_M\" && ! grep -qF '{{' '$o'"
  check "#60 AC18 — $r SOUL: the topic's labels are read with forge.py issue-view" "uf has '$UF/sec.$r.md' 'forge.py issue-view'"
done
# The scenario: the stateful fake gh of #41; the issue's comments are kept in comments.txt.
mkdir -p "$UF/gh"
printf '#!/usr/bin/env bash\nexec python3 %q "$@"\n' "$KIT/tests/fixtures/lock-before-start/gh.py" > "$UF/gh/gh"; chmod +x "$UF/gh/gh"
uf_both_repo   # a topic branch whose head does not hold M
for r in "${UF_ROLES[@]}"; do
  d="$UF/nh-$r"; rm -rf "$d"; mkdir -p "$d/home"
  cp "$KIT/squad/forge.py" "$d/home/forge.py"
  printf '{"type": "github", "url": "https://github.com"}\n' > "$d/home/forge.json"
  : > "$d/log"; echo '[]' > "$d/list.json"
  in=factory:ready-for-tests; [ "$r" = dev ] && in=factory:ready-for-dev
  printf '{"7": {"state": "OPEN", "labels": ["%s", "factory:in-progress", "factory:needs-human"]}}\n' "$in" > "$d/issues.json"
  printf 'Needs a human\n<!-- factory:update-escalated main=%s -->\n' "$UF_M" > "$d/comments.txt"; cp "$d/comments.txt" "$d/comments.before"
  uf cmd "$UF_OUT/bots/$r/SOUL.md" > "$d/cmd" || true
  c="$(cat "$d/cmd")"; c="${c//"$UF_OUT/forge.py"/"$d/home/forge.py"}"; c="${c//<n>/7}"
  rc=0
  if [ -n "$c" ]; then (cd "$d" && LB_DIR="$d" PATH="$UF/gh:$PATH" bash -c "$c") > "$d/out" 2>&1 < /dev/null || rc=$?; else rc=127; fi
  echo "$rc" > "$d/rc"
  check "#60 AC18 — scenario ($r): <M> of the update-escalated marker is not an ancestor of the branch head" "uf_isa '$UF_M' 1"
  check "#60 AC18 — scenario ($r): the command of the rendered $r SOUL runs and exits 0" "[ -n \"\$(cat '$d/cmd')\" ] && [ \"\$(cat '$d/rc')\" = 0 ]"
  check "#60 AC18 — scenario ($r): exactly one call changes the issue, removing factory:in-progress and adding nothing" \
    "[ \"\$(grep -vE '^issue (view|list) ' '$d/log')\" = 'issue edit 7 -R yoanbernabeu/la-douloureuse --remove-label factory:in-progress' ]"
  check "#60 AC18 — scenario ($r): no comment call" "[ -s '$d/log' ] && ! grep -q comment '$d/log'"
  check "#60 AC18 — scenario ($r): the issue keeps factory:needs-human, $in and its comments" \
    "python3 -c 'import json,sys; l=json.load(open(sys.argv[1]))[\"7\"][\"labels\"]; assert sorted(l)==sorted([sys.argv[2],\"factory:needs-human\"]), l' '$d/issues.json' '$in' && cmp -s '$d/comments.txt' '$d/comments.before'"
done

# --- AC19 ---------------------------------------------------------------------------------------
UF_KITRX='\bg[i]t\b.*[$]KIT|[$]KIT.*\bg[i]t\b'
UF_PAT=$(sed -n "s/^NPS_PAT='\\(.*\\)'\$/\\1/p" "$KIT/tests/no_past_state.sh")
check "#60 AC19 — the #37 scan pattern is read from tests/no_past_state.sh" "[ -n \"\$UF_PAT\" ]"
check "#60 AC19 — tests/update_from_main.sh: no code line matches the #37 scan pattern" \
  "[ -n \"\$UF_PAT\" ] && [ -z \"\$(grep -nE -- \"\$UF_PAT\" '$UF_SELF' | grep -vE '^[0-9]+:[[:space:]]*#')\" ]"
check "#60 AC19 — tests/update_from_main.sh: no code line runs g""it on the kit" \
  "[ -z \"\$(grep -nE \"\$UF_KITRX\" '$UF_SELF' | grep -vE '^[0-9]+:[[:space:]]*#')\" ]"
check "#60 AC19 — tests/no_past_state.sh is unchanged (its frozen copy in tests/fixtures/no_past_state.before-60.sh)" \
  "cmp -s '$KIT/tests/no_past_state.sh' '$KIT/tests/fixtures/no_past_state.before-60.sh'"
awk '/^echo "factory-guard"$/{on=1} on{print} on && /^cd "\$KIT"$/{on=0}' "$KIT/tests/test.sh" | sed '$d' > "$UF/fg-section.sh"
check "#60 AC19 — the factory-guard section of tests/test.sh is unchanged (its frozen copy of #21)" \
  "cmp -s '$UF/fg-section.sh' '$KIT/tests/fixtures/test-factory-guard.before-21.sh'"
check "#60 AC19 — tests/test.sh sources tests/update_from_main.sh before tests/no_past_state.sh" \
  "grep -E '^source ' '$KIT/tests/test.sh' | tail -2 | head -1 | grep -qxF 'source \"\$KIT/tests/update_from_main.sh\"'"

cd "$KIT"
