# Acceptance tests for #33: one forge helper (squad/forge.py) for every GitHub call of the squad.
# Sourced by tests/test.sh after tests/squads_apart.sh. Uses KIT, TMP, check/ok/ko, the example
# rendered in $TMP/out, the template rendered in $TMP/out2, and the
# #24 stubs and helpers ($SA, sa_home, sa_sh, sa_c, sa_rc, sa_out, sa_err).
# Spec: specs/33-forge-helper.md. No network. Every check name starts with "#33".
# The helper's own behaviour (AC1-AC6: grammar, gh argv, comments, usage, config, gh not found,
# stdin and streaming) is in the Go tests since #59 step 1b: the contract tables of
# internal/forge/forgetest and cmd/squad/passthrough_test.go. What stays is the render, the
# instructions, the prechecks (AC7-AC13; what apply.sh does is in internal/cli since #59 step 2),
# and the comments.py snapshot.

echo "One forge helper (#33)"
FG="$TMP/fg"; mkdir -p "$FG/bin" "$FG/run"
FH="$KIT/squad/forge.py"
FG_R=yoanbernabeu/la-douloureuse
FG_JSON='{"type": "github", "url": "https://github.com"}'

# --- The fake gh (the AC10 prechecks) ---------------------------------------------------------
# One record per call in $FG_LOG: each argument on its own line, then `---END---`. Prints the file
# $FG_STDOUT on stdout (when set), exits with $FG_RC (0 by default).
cat > "$FG/bin/gh" <<'STUB'
#!/usr/bin/env bash
{ for a in "$@"; do printf '%s\n' "$a"; done; printf -- '---END---\n'; } >> "${FG_LOG:-/dev/null}"
if [ -n "${FG_STDOUT:-}" ]; then cat "$FG_STDOUT"; fi
exit "${FG_RC:-0}"
STUB
chmod +x "$FG/bin/gh"
fg_rc()    { [ "$(cat "$FG/run/$1.rc")" = "$2" ]; }
# fg_log_is <case> <arg>...: the log holds exactly one call, with exactly these arguments.
fg_log_is() { local n="$1"; shift; cmp -s "$FG/run/$n.log" <(printf '%s\n' "$@"; printf -- '---END---\n'); }

# #63: a failing snapshot check prints its diff just after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }
f0=$fail
check "#33 AC3 — squad/comments.py is byte-identical to main at 2d6397d" \
  "python3 '$SNAP' file '$KIT' squad/comments.py"
snap_after "$f0" python3 "$SNAP" file "$KIT" squad/comments.py

# --- AC7: one config key, GitHub by default ---------------------------------------------------
printf '%s\n' "$FG_JSON" > "$FG/forge.json.want"
fg_rendered() { # out dir: forge.json, forge.py (0755) and comments.py as the spec says
  cmp -s "$FG/forge.json.want" "$1/forge.json" && [ -f "$FH" ] && cmp -s "$FH" "$1/forge.py" \
    && [ "$(stat -c %a "$1/forge.py")" = 755 ] && cmp -s "$KIT/squad/comments.py" "$1/comments.py" && [ -x "$1/comments.py" ]
}
check "#33 AC7 — example render (no forge key): forge.json exact, forge.py identical with mode 0755, comments.py shipped" "fg_rendered '$TMP/out'"
check "#33 AC7 — template render: the same forge.json" "cmp -s '$FG/forge.json.want' '$TMP/out2/forge.json'"
fg_profile() { # dir, yaml text appended to the example's project.yaml
  rm -rf "$1"; mkdir -p "$1"; cp -R "$KIT/examples/la-douloureuse/.factory" "$1/"
  printf '%s\n' "$2" >> "$1/.factory/project.yaml"
}
fg_profile "$FG/p7" 'forge: {type: github, url: https://github.com}'
check "#33 AC7 — forge: {type: github, url: https://github.com} renders the same forge.json, forge.py and comments.py" \
  "python3 '$KIT/squad/render.py' --project '$FG/p7' --out '$FG/o7' && fg_rendered '$FG/o7'"
fg_profile "$FG/p7b" 'forge: {type: "", url: null}'
check "#33 AC7 — blank type and null url take the defaults" \
  "python3 '$KIT/squad/render.py' --project '$FG/p7b' --out '$FG/o7b' && cmp -s '$FG/forge.json.want' '$FG/o7b/forge.json'"
fg_profile "$FG/p7c" 'forge: {}'
check "#33 AC7 — an empty forge mapping takes the defaults" \
  "python3 '$KIT/squad/render.py' --project '$FG/p7c' --out '$FG/o7c' && cmp -s '$FG/forge.json.want' '$FG/o7c/forge.json'"

# --- AC8: a wrong forge stops the render ------------------------------------------------------
k8=0
fg_badrender() { # label, forge value (yaml), [type to name]
  k8=$((k8 + 1)); local p="$FG/p8_$k8" o="$FG/o8_$k8/out" rc=0
  fg_profile "$p" "forge: $2"
  python3 "$KIT/squad/render.py" --project "$p" --out "$o" > "$FG/run/r8_$k8.out" 2> "$FG/run/r8_$k8.err" || rc=$?
  local more=""
  if [ $# -ge 3 ]; then more=" && grep -qF -- '$3' '$FG/run/r8_$k8.err' && grep -qw github '$FG/run/r8_$k8.err'"; fi
  check "#33 AC8 — forge $1: render exits 1, one 'render: ' line naming forge${3:+, the type and github}, nothing written" \
    "[ $rc = 1 ] && [ \"\$(wc -l < '$FG/run/r8_$k8.err')\" = 1 ] && grep -q '^render: .*forge' '$FG/run/r8_$k8.err' && [ ! -e '$o' ]$more"
}
# #45 (criterion 23, AC4) changes this check: {type: gitlab} without a url fails on forge.url.
fg_badrender "{type: gitlab} (no url, #45 AC4)" '{type: gitlab}'
fg_badrender "{type: GitHub}" '{type: GitHub}' GitHub
fg_badrender "{type: github, url: https://gitlab.example.com}" '{type: github, url: https://gitlab.example.com}'
fg_badrender "{type: github, url: http://github.com}" '{type: github, url: http://github.com}'
fg_badrender "{type: github, url: \"https://github.com/\"}" '{type: github, url: "https://github.com/"}'
fg_badrender "{type: github, extra: 1}" '{type: github, extra: 1}'
fg_badrender "the string github" 'github'
fg_badrender "a list" '[github, "https://github.com"]'

# --- AC9: no direct gh left in squad/ ---------------------------------------------------------
cat > "$FG/scan.py" <<'PY'
import re, sys
PAT = re.compile(r"""(?<![\w.-])gh [a-z]|"gh"|'gh'""")
hits = [f"{p}:{n}: {l.rstrip()}" for p in sys.argv[1:]
        for n, l in enumerate(open(p, encoding="utf-8"), 1) if PAT.search(l)]
print("\n".join(hits))
sys.exit(1 if hits else 0)
PY
fg_scan_files() {
  find "$KIT/squad" -type f \( -name '*.md' -o -name '*.yaml' -o -name '*.sh' -o -name '*.py' \) \
    ! -path "$KIT/squad/forge.py" ! -path "$KIT/squad/comments.py" ! -path "$KIT/squad/deps.py" \
    ! -path "$KIT/squad/owner.py" | sort
  printf '%s\n' "$TMP"/out/bots/*/SOUL.md "$TMP/out/automations.yaml" "$TMP/out/labels.yaml" "$TMP/out/FLOW.md"
}
fg_scan_all() { local -a f; mapfile -t f < <(fg_scan_files); python3 "$FG/scan.py" "${f[@]}"; }
check "#33 AC9 — no file under squad/ (but forge.py, comments.py, deps.py, #36, and owner.py, #54) nor rendered SOUL, automations.yaml, labels.yaml, FLOW.md calls gh directly" "fg_scan_all"
fg_scan_files > "$FG/scan-files.txt"
check "#33 AC9 — the scan covers render.sh, update.sh, apply.sh and every rendered SOUL" \
  "grep -qx '$KIT/squad/render.sh' '$FG/scan-files.txt' && grep -qx '$KIT/squad/update.sh' '$FG/scan-files.txt' && grep -qx '$KIT/squad/apply.sh' '$FG/scan-files.txt' && [ \"\$(grep -c '/out/bots/.*/SOUL.md\$' '$FG/scan-files.txt')\" = 10 ]"
cp "$TMP/out/bots/dev/SOUL.md" "$FG/scan-dev.md"; printf 'Then run gh pr merge 3.\n' >> "$FG/scan-dev.md"
cp "$KIT/squad/apply.sh" "$FG/scan-apply.sh"; printf 'subprocess.run(["gh", "api"])\n' >> "$FG/scan-apply.sh"
printf '%s\n' 'Never read comments another way (another `gh` command, the API, the web page).' > "$FG/scan-ok.md"
check "#33 AC9 — control: the scan fails on the rendered dev SOUL with 'Then run gh pr merge 3.' appended" "! python3 '$FG/scan.py' '$FG/scan-dev.md'"
check "#33 AC9 — control: the scan fails on apply.sh with subprocess.run([\"gh\", \"api\"]) appended" "! python3 '$FG/scan.py' '$FG/scan-apply.sh'"
check "#33 AC9 — control: the scan passes on 'another \`gh\` command'" "python3 '$FG/scan.py' '$FG/scan-ok.md'"

# --- AC10: prechecks, same gh call, same verdict ----------------------------------------------
FG_AUTOS=("discovery|Triage feedback" "po|Qualify new topics" "spec|Write or fix specs"
  "spec-review|Review specs" "gatekeeper|Checkpoints" "gatekeeper|Relay human decisions"
  "tests|Write acceptance tests" "dev|Implement" "review|Code review" "release|Ship")
# #35 AC4: an eleventh automation, gatekeeper's "Stale locks", comes last.
check "#33 AC10 — the first 10 automations keep their bots and names, in order, and the eleventh is gatekeeper|Stale locks (#35)" \
  "[ \"\$(yq -r '.automations[] | .bot + \"|\" + .name' '$TMP/out/automations.yaml')\" = \"\$(printf '%s\n' \"\${FG_AUTOS[@]}\" 'gatekeeper|Stale locks')\" ]"
FG_SUP="$(yq -r '.support_label' "$KIT/examples/la-douloureuse/.factory/project.yaml")"
# #36 AC11: the nine work prechecks also skip factory:blocked; #71 AC2: and factory:human-owned.
fg_searches=("label:$FG_SUP -label:$FG_SUP:triaged,factory:blocked,factory:human-owned" "label:factory:intake -label:factory:in-progress,factory:blocked"
  "label:factory:ready-for-spec,factory:spec-changes -label:factory:in-progress,factory:blocked" "label:factory:spec-review -label:factory:in-progress,factory:blocked"
  "label:factory:gate -label:factory:in-progress,factory:blocked" "-"
  "label:factory:ready-for-tests -label:factory:in-progress,factory:blocked" "label:factory:ready-for-dev -label:factory:in-progress,factory:blocked"
  "label:factory:in-review -label:factory:in-progress,factory:blocked" "label:factory:ready-to-release -label:factory:in-progress,factory:blocked")
# #41 AC21: the --any labels of the eight locking prechecks (issue-take), by index.
fg_takes=("-" "factory:intake" "factory:spec-changes,factory:ready-for-spec" "factory:spec-review" "factory:gate" "-"
  "factory:ready-for-tests" "factory:ready-for-dev" "factory:in-review" "factory:ready-to-release")
fg_pre() { # case, index, stdout text, gh exit code: runs the precheck with bash -c
  local n="$1" i="$2" rc=0
  printf '%s' "$3" > "$FG/run/$n.fx"; : > "$FG/run/$n.log"
  yq -r ".automations[$i].precheck" "$TMP/out/automations.yaml" > "$FG/run/$n.pre"
  FG_LOG="$FG/run/$n.log" FG_STDOUT="$FG/run/$n.fx" FG_RC="$4" PATH="$FG/bin:$PATH" \
    bash -c "$(cat "$FG/run/$n.pre")" > /dev/null 2>&1 < /dev/null || rc=$?
  echo "$rc" > "$FG/run/$n.rc"
}
FG_PFX="$TMP/out/bin/squad forge "
# Without a squad binary in the kit (the kit job builds none), the home's bin/squad is a stand-in
# that runs the home's forge.py: the precheck's argv is the rendered one either way.
if [ ! -e "$TMP/out/bin/squad" ]; then
  mkdir -p "$TMP/out/bin"; printf '#!/bin/sh\nshift\nexec python3 "$(dirname "$0")/../forge.py" "$@"\n' > "$TMP/out/bin/squad"; chmod +x "$TMP/out/bin/squad"
fi
for i in $(seq 0 9); do
  name="${FG_AUTOS[$i]#*|}"
  fg_pre "p${i}yes" "$i" $'12\n' 0
  check "#33 AC10 — $name: the precheck starts with 'python3 <out>/forge.py ' and holds '-R $FG_R '" \
    "[ \"\$(head -c \${#FG_PFX} '$FG/run/p${i}yes.pre')\" = \"\$FG_PFX\" ] && grep -qF -- '-R $FG_R ' '$FG/run/p${i}yes.pre'"
  if [ "$i" = 5 ]; then
    # #40 AC12: the Relay precheck gains --without factory:in-progress, so its jq filter also
    # leaves out locked issues; the rest of the argv is today's.
    check "#33 AC10 — $name: exactly one gh call, with today's argv but a jq filter that also skips factory:in-progress (#40)" \
      "[ \"\$(sed -n '1,11p' '$FG/run/p${i}yes.log')\" = \"\$(printf '%s\n' issue list -R $FG_R --state open --label factory:needs-human --json labels -q)\" ] && [ \"\$(wc -l < '$FG/run/p${i}yes.log')\" = 13 ] && sed -n 12p '$FG/run/p${i}yes.log' | grep -q 'factory:in-progress' && [ \"\$(sed -n 13p '$FG/run/p${i}yes.log')\" = ---END--- ]"
    fg_pre "p${i}two" "$i" $'2\n' 0; fg_pre "p${i}zero" "$i" $'0\n' 0; fg_pre "p${i}fail" "$i" '' 1
    check "#33 AC10 — $name: exit 0 on '2', non-zero on '0', non-zero on nothing with gh exit 1" \
      "fg_rc p${i}two 0 && ! fg_rc p${i}zero 0 && ! fg_rc p${i}fail 0"
  elif [ "$i" = 0 ]; then
    check "#33 AC10 — $name: exactly one gh call, with today's argv" \
      "fg_log_is p${i}yes issue list -R $FG_R --state open --search '${fg_searches[$i]}' --json number -q .[0].number"
    fg_pre "p${i}none" "$i" '' 0; fg_pre "p${i}fail" "$i" '' 1
    check "#33 AC10 — $name: exit 0 on '12', non-zero on nothing (gh exit 0), non-zero on nothing (gh exit 1)" \
      "fg_rc p${i}yes 0 && ! fg_rc p${i}none 0 && ! fg_rc p${i}fail 0"
  else
    # #41 AC21: the eight locking prechecks take the topic with issue-take (no search, no pipe);
    # their calls and verdicts are in Go (the issue-take contract table, TestEveryLockingPrecheckTakesItsTopic).
    # #61 AC1 and #71 AC2, combined (decision on #61): the --without list is exactly
    # factory:blocked,factory:human-owned,factory:needs-human.
    check "#33 AC10 — $name: the precheck is #41's 'issue-take -R $FG_R --any ${fg_takes[$i]} --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress' (#61, #71), no pipe" \
      "[ \"\$(cat '$FG/run/p${i}yes.pre')\" = \"\${FG_PFX}issue-take -R $FG_R --any ${fg_takes[$i]} --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress\" ]"
  fi
done

# --- AC11: the instructions name the helper's calls -------------------------------------------
cat > "$FG/soul.py" <<'PY'
import pathlib, re, sys
out, repo, what = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
F = f"{out}/bin/squad forge "
SHARED = "## Rules shared by the whole squad"

def norm(s):
    return " ".join(s.split())

def soul(bot):
    return (out / "bots" / bot / "SOUL.md").read_text(encoding="utf-8")

def own(bot):
    """The role's own part: before the shared rules."""
    return soul(bot).split(SHARED, 1)[0]

def has(text, *calls):
    for c in calls:
        assert F + c in text, f"missing {F + c!r}"

def lacks(text, *s):
    for x in s:
        assert x not in text, f"still holds {x!r}"

def item_with(text, phrase):
    """The list item (with its continuation lines) holding phrase, whitespace collapsed."""
    lines = text.split("\n")
    item = re.compile(r"^(\s*)(?:[-*]|\d+\.) ")
    for i, l in enumerate(lines):
        if phrase not in l:
            continue
        s = i
        while s > 0 and not item.match(lines[s]):
            s -= 1
        m = item.match(lines[s])
        ind = len(m.group(1)) if m else -1
        out_ = [lines[s]]
        for nxt in lines[s + 1:]:
            mm = item.match(nxt)
            if not nxt.strip() or (mm and len(mm.group(1)) <= ind):
                break
            out_.append(nxt)
        return norm("\n".join(out_))
    raise AssertionError(f"no line with {phrase!r}")

ROLES = sorted(p.parent.name for p in out.glob("bots/*/SOUL.md"))
if what == "shared":
    for bot in ROLES:
        if bot == "foreman":
            continue
        t = soul(bot)
        assert t.count(SHARED) == 1, f"{bot}: shared rules"
        sh = t.split(SHARED, 1)[1]
        # #40 AC13: the lock is taken with issue-claim, no longer with issue-labels --add.
        has(sh, f"issue-view -R {repo} <n>", f"cr-view -R {repo} <n>",
            f"issue-labels -R {repo} <n> --remove <your-label>,factory:in-progress --add <next-label>",
            f"issue-labels -R {repo} <n> --remove factory:in-progress --add factory:needs-human")
elif what == "comments":
    H = "**Comments: trusted authors only**"
    for bot in ROLES:
        if bot == "foreman":
            continue
        sec = soul(bot).split(H, 1)[1]
        m = re.search(r"^(\*\*[^*\n]+\*\*\s*$|#)", sec, re.M)
        sec = sec[: m.start()] if m else sec
        has(sec, f"comments -R {repo} issue <n>", f"comments -R {repo} pr <n>")
        lacks(sec, "comments.py -R")
elif what == "sentence":
    for bot in ROLES:
        if bot == "foreman":
            continue
        sh = norm(soul(bot).split(SHARED, 1)[1])
        sents = re.split(r"(?<=[.!?])\s+", sh)
        assert any("issue-labels" in s and re.search(r"\bevery\b", s, re.I) and re.search(r"label change", s, re.I)
                   for s in sents), f"{bot}: no sentence 'every label change ... issue-labels'"
elif what == "dev":
    has(own("dev"), f"cr-checks -R {repo} <pr> --watch", f"cr-ready -R {repo} <pr>")
elif what == "discovery":
    has(own("discovery"), f"issue-view -R {repo} <t>", f"issue-body -R {repo} <t> --body-file <file>",
        f"issue-close -R {repo} <n> --reason not-planned")
elif what == "foreman":
    has(soul("foreman"), "label-create")
elif what == "gatekeeper":
    has(own("gatekeeper"), f"issue-close -R {repo} <t> --reason not-planned", f"issue-view -R {repo} <t>",
        f"issue-list -R {repo}", f"issue-close -R {repo} <s> --reason not-planned")
elif what.startswith("po:"):
    label = what.split(":", 1)[1]
    has(own("po"), f"issue-search -R {repo} --label {label} --search <words>")
elif what.startswith("release:"):
    method = what.split(":", 1)[1]
    has(own("release"), f"cr-merge -R {repo} <pr> --method {method}", f"release-create -R {repo} vX.Y.Z --notes-file <file>",
        f"run-watch -R {repo} <run-id>", f"issue-close -R {repo} <t> --reason completed", f"issue-view -R {repo} <t>",
        f"issue-list -R {repo}", f"issue-close -R {repo} <s> --reason completed")
elif what == "review":
    has(own("review"), f"cr-diff -R {repo} <pr>", f"cr-checks -R {repo} <pr>")
elif what == "spec-review":
    has(own("spec-review"), f"cr-diff -R {repo} <n>", f"cr-view -R {repo} <n>")
elif what.startswith("spec:"):
    base = what.split(":", 1)[1]
    b = item_with(own("spec"), "Closes #<n>")
    assert "draft PR" in b, f"not the draft PR step: {b}"
    has(b, f"cr-create -R {repo} --base {base} --head factory/<n>-<slug> --title <title> --body-file <file> --draft")
elif what.startswith("no:"):
    _, bot, s = what.split(":", 2)
    lacks(soul(bot), s)
else:
    raise SystemExit(f"unknown check {what}")
PY
fs() { python3 "$FG/soul.py" "$TMP/out" "$FG_R" "$1"; }
check "#33 AC11 — every SOUL but the foreman's: Comments section gives forge.py comments issue/pr, no comments.py call" "fs comments"
check "#33 AC11 — every SOUL but the foreman's: shared rules give issue-view, cr-view, the hand-over and the escalation through forge.py (the lock: #40 issue-claim)" "fs shared"
check "#33 AC11 — every SOUL but the foreman's: a sentence says every label change on an issue goes through issue-labels" "fs sentence"
check "#33 AC11 — dev: cr-checks <pr> --watch and cr-ready <pr>" "fs dev"
check "#33 AC11 — discovery: issue-view <t>, issue-body <t> --body-file <file>, issue-close <n> --reason not-planned" "fs discovery"
check "#33 AC11 — foreman: python3 H/forge.py label-create" "fs foreman"
check "#33 AC11 — gatekeeper: issue-close <t>/<s> --reason not-planned, issue-view <t>, issue-list" "fs gatekeeper"
check "#33 AC11 — po: issue-search --label support --search <words>" "fs po:$FG_SUP"
check "#33 AC11 — release: cr-merge --method rebase, release-create, run-watch, issue-close --reason completed, issue-view, issue-list" "fs release:rebase"
check "#33 AC11 — review: cr-diff <pr> and cr-checks <pr>" "fs review"
check "#33 AC11 — spec-review: cr-diff <n> and cr-view <n>" "fs spec-review"
check "#33 AC11 — spec: the draft PR step (Closes #<n>) gives cr-create --base main ... --draft" "fs spec:main"
# The #16 AC18 scan (no rendered instruction reads comments another way) is in Go since #59 step 2:
# internal/render TestRuleOnlyTrustedAuthorsAreReadInTheInstructions.
# Another release branch, merge method and support label.
FG_O2="$FG/out2"
mkdir -p "$FG/p11"; cp -R "$KIT/examples/la-douloureuse/.factory" "$FG/p11/"
python3 - "$FG/p11/.factory/project.yaml" <<'PY'
import sys, yaml
f = sys.argv[1]; d = yaml.safe_load(open(f))
d["release"] = {**(d.get("release") or {}), "branch": "develop", "merge": "squash"}
d["support_label"] = "feedback"
open(f, "w").write(yaml.safe_dump(d, sort_keys=False, allow_unicode=True, width=200))
PY
python3 "$KIT/squad/render.py" --project "$FG/p11" --out "$FG_O2" > /dev/null 2>&1 || true
fs2() { python3 "$FG/soul.py" "$FG_O2" "$FG_R" "$1"; }
check "#33 AC11 — release.branch develop: spec gives cr-create --base develop, and no --base main" "fs2 spec:develop && fs2 'no:spec:--base main'"
check "#33 AC11 — release.merge squash: release gives cr-merge --method squash, and no --method rebase" \
  "python3 -c 'import sys; t=open(sys.argv[1]).read(); assert sys.argv[2] in t' '$FG_O2/bots/release/SOUL.md' '$FG_O2/bin/squad forge cr-merge -R $FG_R <pr> --method squash' && fs2 'no:release:--method rebase'"
check "#33 AC11 — support_label feedback: po gives issue-search --label feedback --search <words>, and no '--label support '" "fs2 po:feedback && fs2 'no:po:--label support '"

# --- AC12: apply.sh creates the labels through the helper -------------------------------------
# What apply does (one label-create per label, in order, through the home's forge helper; exit 1
# with no forge.py) is checked in Go: internal/cli apply_test.go (#59 step 2).
f0=$fail
check "#33 AC12 — tests/squads_apart.sh is unchanged" \
  "python3 '$SNAP' file '$KIT' tests/squads_apart.sh"
snap_after "$f0" python3 "$SNAP" file "$KIT" tests/squads_apart.sh

# --- forge.py's usage header -----------------------------------------------------------------
# The checks of the other topics on forge.py's docstring, gathered here when their suites moved to
# Go (#59 step 2), names unchanged. `squad forge` has its own usage (TestEveryVerbIsListed); these
# go with forge.py itself, in step 3.
cat > "$FG/doc.py" <<'PY'
import ast, re, sys
src = open(sys.argv[1], encoding="utf-8").read()
mod = ast.parse(src)
doc = ast.get_docstring(mod) or ""
flat = " ".join(doc.split())
paras = re.split(r"\n\s*\n", doc)
sents = re.split(r"(?<=[.!?])\s+", flat)
HO = "factory:human-owned"
what, a = sys.argv[2], sys.argv[3:]
def sent(*words):
    assert any(all(re.search(w, s, re.I) for w in words) for s in sents), f"no sentence with {words}"
if what == "verb":
    # verb VERB CODE...: listed in the usage lines; a paragraph names what it prints and its exit codes (#35)
    verb = a[0]
    assert re.search(rf"^\s+{re.escape(verb)}\s+-R <repo>", doc, re.M), "not in the verb list"
    ps = [x for x in paras if verb in x and not re.search(rf"^\s+{re.escape(verb)}\s+-R", x, re.M)]
    text = " ".join(" ".join(ps).split())
    assert ps, "no paragraph about the verb"
    for code in a[1:]:
        assert re.search(rf"\b{code}\b", text), f"exit code {code} not named"
    assert re.search(r"print", text, re.I), "does not say what it prints"
elif what == "stale-gitlab":
    assert any("GitLab" in x for x in paras if "issue-stale" in x)
elif what == "take-verb":
    assert "issue-take -R <repo> --any <labels> [--without <labels>] --lock <label>" in flat
elif what == "take-does":
    sent(r"issue-take\b(?!n)", r"oldest", r"\block")
elif what == "take-four":
    sent(r"issue-take\b(?!n)", r"\b4\b", r"no free issue")
elif what == "taken-verb":
    assert "issue-taken -R <repo> --any <labels> [--without <labels>] --lock <label>" in flat
elif what == "ho-reserved":
    ps = [" ".join(x.split()) for x in paras if HO in x]
    assert ps, f"the docstring never names {HO}"
    p = " ".join(ps)
    for w in (r"(?i)reserved", r"(?i)owner", r"issue-labels", r"--add", r"--remove", r"--lock"):
        assert re.search(w, p), w
elif what == "ho-free":
    assert [s for s in sents if HO in s and "issue-claim" in s and re.search(r"issue-take\b(?!n)", s) and "issue-taken" in s
            and re.search(r"(?i)\bnever\b|\bnot\b", s) and re.search(r"(?i)\bfree\b", s) and "--without" in s]
elif what == "ho-owner-topic":
    assert ("The label `owner:topic` is reserved for the owner, who adds it by hand: issue-labels --add and "
            "issue-claim --lock refuse it, in any letter case (a usage error). Removing it is not refused.") in flat
elif what == "owner-usage":
    d = src.split('"""')[1]
    assert re.search(r"^ +issue-owner-topic +-R <repo> <n>", d, re.M) and re.search(r"owner:topic", d) and re.search(r"reserved", d, re.I)
elif what == "lines":
    for r in a:
        assert re.search(r, doc, re.M), f"no line matches {r!r}"
elif what == "release-queue":
    assert re.search(r"^\s+release-queue\s+-R <repo> --steps <labels> --without <labels>\s*$", doc, re.M), "no usage line"
    assert doc.count("release-queue") >= 2, "not described"
else:
    raise SystemExit(f"unknown {what}")
PY
fd() { python3 "$FG/doc.py" "$FH" "$@"; }
check "AC2 — docstring lists 'issue-take -R <repo> --any <labels> [--without <labels>] --lock <label>'" "fd take-verb"
check "AC2 — docstring says what issue-take does (takes the oldest free issue and locks it)" "fd take-does"
check "AC2 — docstring: for issue-take, exit 4 means 'no free issue'" "fd take-four"
check "AC12 — docstring lists 'issue-taken -R <repo> --any <labels> [--without <labels>] --lock <label>'" "fd taken-verb"
check "#35 AC7 — forge.py's docstring lists issue-stale, says what it prints and names its exit codes 0, 4, 1 and 3" "fd verb issue-stale 0 4 1 3"
check "#35 AC7 — forge.py's docstring says issue-stale exits 3 on a GitLab forge.json" "fd stale-gitlab"
check "#35 AC31 — forge.py's docstring lists issue-locked-at, says what it prints and names its exit codes 0, 4, 1 and 3" "fd verb issue-locked-at 0 4 1 3"
check "#54 AC15 — the usage header of squad/forge.py lists 'issue-owner-topic -R <repo> <n>' and says owner:topic is reserved" "fd owner-usage"
check "#67 AC26 — the forge.py docstring lists split-check, issue-split and issue-part with their arguments" \
  "fd lines '^ +split-check +-R <repo> <parent> <comment-id>' '^ +issue-split +-R <repo> <parent>' '^ +issue-part +-R <repo> <n>'"
check "#71 AC10 — forge.py's usage header: factory:human-owned is reserved for the owner; issue-labels --add and --remove and the --lock of the lock verbs refuse it" "fd ho-reserved"
check "#71 AC10 — forge.py's usage header: issue-claim, issue-take and issue-taken never treat an issue carrying factory:human-owned as free, whatever --without says" "fd ho-free"
check "#71 AC10 — forge.py's usage header: the owner:topic paragraph is unchanged" "fd ho-owner-topic"
check "#77 AC3 — forge.py usage header lists 'release-queue  -R <repo> --steps <labels> --without <labels>' and describes it" "fd release-queue"
# #45 AC18, moved from tests/gitlab_backend.sh (#59 step 3): forge.py's docstring names the 4 newer verbs.
python3 - "$KIT/squad/forge.py" > "$FG/gl-doc.txt" 2>/dev/null <<'PY' || true
import ast, sys
print(ast.get_docstring(ast.parse(open(sys.argv[1], encoding="utf-8").read())))
PY
check "#45 AC18 — the docstring lists comment-create, issue-create, cr-close and run-list with their arguments" \
  "grep -qE '^ +comment-create +-R <repo> issue\\|pr <n> --body-file <file>' '$FG/gl-doc.txt' && grep -qE '^ +issue-create +-R <repo> --title <title> --body-file <file> \\[--label <labels>\\]' '$FG/gl-doc.txt' && grep -qE '^ +cr-close +-R <repo> <n>' '$FG/gl-doc.txt' && grep -qE '^ +run-list +-R <repo> \\[--branch <name>\\]' '$FG/gl-doc.txt'"
check "#45 AC18 — the docstring no longer says 'Only GitHub is supported'" "[ -s '$FG/gl-doc.txt' ] && ! grep -q 'Only GitHub is supported' '$FG/gl-doc.txt'"

# --- AC13: everything else passes -------------------------------------------------------------
none_failed "#33 AC13 — every check of tests/test.sh before this one passes"
