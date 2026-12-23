# Acceptance tests for #45: a GitLab backend for the forge helper (squad/forge_gitlab.py).
# Sourced by tests/test.sh after tests/board_web.sh and before tests/no_past_state.sh (which
# stays last). Uses KIT, TMP, check/ok/ko and the example rendered in $TMP/out. Spec:
# specs/45-gitlab-backend.md. No network.
# AC numbers below are the spec's criteria; every check name starts with "#45".
#
# Criterion 23 compares the render with the frozen copies tests/fixtures/45-github-render.example
# and tests/fixtures/45-github-render.template, made from the code before this change (the #30
# pattern, https://github.com/yoanbernabeu/agentic-squad/issues/30), never with git history.

echo "GitLab backend for the forge helper (#45)"
GL="$TMP/gl"; mkdir -p "$GL/run"
GL_FH="$KIT/squad/forge.py"
GL_MOD="$KIT/squad/forge_gitlab.py"
GL_URL=https://git.example.com:8443/gitlab
GL_JSON='{"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}'
GL_GHJSON='{"type": "github", "url": "https://github.com"}'
GL_R=grp/sub/proj

# =============================================================================================
# AC1-AC3, AC5-AC20, AC24: the GitLab adapter itself
# =============================================================================================
# forge.json, the host and project paths, iids, pagination, every verb, GitLab trust, writes,
# failures and the 4 newer verbs are in the Go tests since #59 step 1b: the GitLab rows of the
# contract tables (internal/forge/forgetest, replayed by internal/forge/gitlab). What stays here:
# the render (AC4), the instructions (AC21, AC22) and the frozen GitHub render (AC23).
# =============================================================================================
# AC4: render
# =============================================================================================
# gl_profile <dir> <python editing d, the example's project.yaml>
gl_profile() {
  rm -rf "$1"; mkdir -p "$1"; cp -R "$KIT/examples/la-douloureuse/.factory" "$1/"
  python3 - "$1/.factory/project.yaml" "$2" <<'PY'
import sys, yaml
f = sys.argv[1]; d = yaml.safe_load(open(f, encoding="utf-8"))
exec(sys.argv[2])
open(f, "w", encoding="utf-8").write(yaml.safe_dump(d, sort_keys=False, allow_unicode=True, width=200))
PY
}
gl_profile "$GL/p4" 'd["repo"] = "grp/sub/proj"; d["forge"] = {"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}'
gl_r4=0; python3 "$KIT/squad/render.py" --project "$GL/p4" --out "$GL/o4" > "$GL/run/r4.out" 2> "$GL/run/r4.err" || gl_r4=$?
printf '{"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}\n' > "$GL/forge.json.gitlab"
check "#45 AC4 — render of forge {type: gitlab, url: https://git.example.com:8443/gitlab} with repo grp/sub/proj succeeds" "[ $gl_r4 = 0 ]"
check "#45 AC4 — the GitLab render's forge.json is exactly {\"type\": \"gitlab\", \"url\": \"<url>\"} plus a newline" "cmp -s '$GL/forge.json.gitlab' '$GL/o4/forge.json'"
check "#45 AC4 — the GitLab render ships forge_gitlab.py, a byte copy of squad/forge_gitlab.py with mode 0755" \
  "[ -f '$GL_MOD' ] && cmp -s '$GL_MOD' '$GL/o4/forge_gitlab.py' && [ \"\$(stat -c %a '$GL/o4/forge_gitlab.py')\" = 755 ]"
check "#45 AC4 — every GitHub render ships forge_gitlab.py too (example and template), mode 0755" \
  "[ -f '$GL_MOD' ] && cmp -s '$GL_MOD' '$TMP/out/forge_gitlab.py' && cmp -s '$GL_MOD' '$TMP/out2/forge_gitlab.py' && [ \"\$(stat -c %a '$TMP/out/forge_gitlab.py')\" = 755 ]"
printf '%s\n' "$GL_GHJSON" > "$GL/forge.json.github"
check "#45 AC4 — a profile without forge renders today's GitHub forge.json" "cmp -s '$GL/forge.json.github' '$TMP/out/forge.json'"
gl_r=0
gl_badrender() { # label, python for d
  gl_r=$((gl_r + 1)); local rc=0
  gl_profile "$GL/p4b$gl_r" "$2"
  python3 "$KIT/squad/render.py" --project "$GL/p4b$gl_r" --out "$GL/o4b$gl_r/out" > "$GL/run/r4b$gl_r.out" 2> "$GL/run/r4b$gl_r.err" || rc=$?
  check "#45 AC4 — render with $1 fails: exit 1, one 'render: ' line naming forge.url, nothing written" \
    "[ $rc = 1 ] && [ \"\$(wc -l < '$GL/run/r4b$gl_r.err')\" = 1 ] && grep -q '^render: .*forge\\.url' '$GL/run/r4b$gl_r.err' && [ ! -e '$GL/o4b$gl_r/out' ]"
}
gl_badrender "forge {type: gitlab} (no url)" 'd["forge"] = {"type": "gitlab"}'
gl_badrender "forge {type: gitlab, url: \"\"}" 'd["forge"] = {"type": "gitlab", "url": ""}'
gl_badrender "forge {type: gitlab, url: null}" 'd["forge"] = {"type": "gitlab", "url": None}'
for u in http://gitlab.example.com https://gitlab.example.com/ https://u@gitlab.example.com https://gitlab.example.com:65536 gitlab.example.com; do
  gl_badrender "forge {type: gitlab, url: $u}" "d['forge'] = {'type': 'gitlab', 'url': '$u'}"
done
gl_badrender "forge {type: gitlab, url: 8443} (a number)" 'd["forge"] = {"type": "gitlab", "url": 8443}'

# =============================================================================================
# AC18: forge.py's docstring names the 4 newer verbs
# =============================================================================================
python3 - "$GL_FH" > "$GL/doc.txt" 2>/dev/null <<'PY' || true
import ast, sys
print(ast.get_docstring(ast.parse(open(sys.argv[1], encoding="utf-8").read())))
PY
check "#45 AC18 — the docstring lists comment-create, issue-create, cr-close and run-list with their arguments" \
  "grep -qE '^ +comment-create +-R <repo> issue\\|pr <n> --body-file <file>' '$GL/doc.txt' && grep -qE '^ +issue-create +-R <repo> --title <title> --body-file <file> \\[--label <labels>\\]' '$GL/doc.txt' && grep -qE '^ +cr-close +-R <repo> <n>' '$GL/doc.txt' && grep -qE '^ +run-list +-R <repo> \\[--branch <name>\\]' '$GL/doc.txt'"
check "#45 AC18 — the docstring no longer says 'Only GitHub is supported'" "[ -s '$GL/doc.txt' ] && ! grep -q 'Only GitHub is supported' '$GL/doc.txt'"

# =============================================================================================
# AC21: the instructions use the verbs; no direct gh nor glab
# =============================================================================================
cat > "$GL/soul.py" <<'PY'
import pathlib, re, sys
out, what = pathlib.Path(sys.argv[1]), sys.argv[2]
SHARED = "## Rules shared by the whole squad"
VERBS = ("comment-create", "issue-create", "cr-close", "run-list")
def soul(bot):
    return (out / "bots" / bot / "SOUL.md").read_text(encoding="utf-8")
def item(text, start, stop):
    """From the line starting `start` up to (not including) the next line starting `stop`."""
    lines = text.split("\n")
    a = next(i for i, l in enumerate(lines) if l.startswith(start))
    b = next((i for i in range(a + 1, len(lines)) if lines[i].startswith(stop)), len(lines))
    return "\n".join(lines[a:b])
def bullet(text, phrase):
    """The bullet line holding phrase, with its more indented continuation lines."""
    lines = text.split("\n")
    a = next(i for i, l in enumerate(lines) if phrase in l)
    ind = len(lines[a]) - len(lines[a].lstrip())
    b = a + 1
    while b < len(lines) and lines[b].strip() and len(lines[b]) - len(lines[b].lstrip()) > ind:
        b += 1
    return "\n".join(lines[a:b])
bots = sorted(p.parent.name for p in out.glob("bots/*/SOUL.md"))
assert len(bots) == 10, bots
cli = sys.argv[3] if len(sys.argv) > 3 else "gh"
if what == "tools":
    for bot in bots:
        if bot == "foreman":
            continue
        sh = soul(bot).split(SHARED, 1)[1]
        t = [l for l in sh.split("\n") if l.startswith("- Tools:")]
        assert len(t) == 1, (bot, t)
        t = t[0]
        for v in VERBS:
            assert v in t, (bot, v)
        assert re.search(r"\bnever\b", t, re.I), (bot, "never")
        assert re.search(rf"(?<![\w-]){cli}(?![\w-])", t) and "API" in t, (bot, cli)
        assert "still use `gh` directly" not in t and "still use" not in t, bot
elif what == "discovery":
    assert "issue-create" in item(soul("discovery"), "4. ", "5. ")
elif what == "gatekeeper":
    b = bullet(soul("gatekeeper"), "`human:no-go`:")
    assert "comment-create" in b and "cr-close" in b, b
elif what == "release":
    assert "run-list" in item(soul("release"), "5. ", "6. ")
else:
    raise SystemExit(what)
PY
check "#45 AC21 — every rendered SOUL but the foreman's: the Tools line names the 4 verbs, says never gh or the API directly, no 'still use \`gh\` directly'" "python3 '$GL/soul.py' '$TMP/out' tools"
check "#45 AC21 — discovery's step 4 names issue-create" "python3 '$GL/soul.py' '$TMP/out' discovery"
check "#45 AC21 — gatekeeper's human:no-go item (close the linked PR) names comment-create and cr-close" "python3 '$GL/soul.py' '$TMP/out' gatekeeper"
check "#45 AC21 — release's step 5 names run-list to find the run id" "python3 '$GL/soul.py' '$TMP/out' release"
check "#45 AC21 — rendered for GitLab: the Tools line names the 4 verbs and never \`glab\` or the API directly" "python3 '$GL/soul.py' '$GL/o4' tools glab"
cat > "$GL/scan.py" <<'PY'
import re, sys
cli = sys.argv[1]
PAT = re.compile(rf"""(?<![\w.-]){cli} [a-z]|"{cli}"|'{cli}'""")
hits = [f"{p}:{n}: {l.rstrip()}" for p in sys.argv[2:]
        for n, l in enumerate(open(p, encoding="utf-8"), 1) if PAT.search(l)]
print("\n".join(hits))
sys.exit(1 if hits else 0)
PY
gl_scan_files() { # the #33 AC9 file list, without forge_gitlab.py, and the GitHub and GitLab renders
  find "$KIT/squad" -type f \( -name '*.md' -o -name '*.yaml' -o -name '*.sh' -o -name '*.py' \) ! -path "$KIT/squad/forge_gitlab.py" | sort
  for o in "$TMP/out" "$GL/o4"; do
    printf '%s\n' "$o"/bots/*/SOUL.md "$o/automations.yaml" "$o/labels.yaml" "$o/FLOW.md"
  done
}
gl_scan() { local -a f; mapfile -t f < <(gl_scan_files); python3 "$GL/scan.py" "$1" "${f[@]}"; }
gl_scan_gh() { local -a f; mapfile -t f < <(gl_scan_files | grep -vE '/squad/(forge|comments|deps|owner)\.py$'); python3 "$GL/scan.py" gh "${f[@]}"; }
check "#45 AC21 — no direct glab in squad/ (but forge_gitlab.py) nor in the GitHub and GitLab renders" "[ -d '$GL/o4/bots' ] && gl_scan glab"
check "#45 AC21 — #33 AC9 also holds for the GitLab render: no direct gh" "[ -d '$GL/o4/bots' ] && gl_scan_gh"
printf 'Then run glab api projects.\n' > "$GL/scan-bad.md"; printf '%s\n' 'never `glab` or the API directly' > "$GL/scan-ok.md"
check "#45 AC21 — control: the glab scan fails on 'Then run glab api projects.' and passes on 'never \`glab\`'" "! python3 '$GL/scan.py' glab '$GL/scan-bad.md' && python3 '$GL/scan.py' glab '$GL/scan-ok.md'"

# =============================================================================================
# AC22: forge-neutral wording, rendered for GitLab
# =============================================================================================
GL_BOARD="It reads GitHub with this server's \`gh\`, the squad's own account."
# The example's own free text (release.deploy says "publishes the site on GitHub Pages") is the
# user's data and reaches the release SOUL through {{deploy}}: it is set to neutral text here, so
# the "GitHub" check below covers the kit's wording only. A check makes sure no user value left
# in the profile names GitHub.
gl_profile "$GL/p22" 'd["repo"] = "grp/sub/proj"; d["forge"] = {"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}; d["owner_language"] = "German"; d["release"]["deploy"] = "Pushing a vX.Y.Z tag runs the deploy pipeline, which publishes the site.\n"'
gl_r22=0; python3 "$KIT/squad/render.py" --project "$GL/p22" --out "$GL/o22" > /dev/null 2> "$GL/run/r22.err" || gl_r22=$?
cat > "$GL/neutral.py" <<'PY'
import pathlib, sys
out, what, board = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
souls = sorted(out.glob("bots/*/SOUL.md"))
assert len(souls) == 10, souls
txt = {p.parent.name: p.read_text(encoding="utf-8") for p in souls}
SHARED = "## Rules shared by the whole squad"
if what == "github":
    bad = [(b, l) for b, t in txt.items() for l in t.split("\n") if "GitHub" in l and board not in l]
    assert not bad, bad[:3]
    assert board in txt["foreman"], "the foreman's web board line is gone"
elif what == "repo-url":
    assert not any("github.com/grp/sub/proj" in t for t in txt.values())
elif what == "assoc":
    assert not any("COLLABORATOR" in t for t in txt.values())
elif what == "roles":
    for b, t in txt.items():
        if b == "foreman":
            continue
        sh = t.split(SHARED, 1)[1]
        assert "DEVELOPER" in sh and "MAINTAINER" in sh and "OWNER" in sh, b
        assert "group" in sh, (b, "inherited from a group")
elif what == "terms":
    for b, t in txt.items():
        if b == "foreman":
            continue
        assert "merge request" in t and "iid" in t, b
elif what == "issue-url":
    for b in ("release", "gatekeeper"):
        assert "https://git.example.com:8443/gitlab/grp/sub/proj/-/issues/" in txt[b], b
elif what == "language":
    assert any("on GitLab" in t for t in txt.values()), "language_rule / owner_language_rule"
elif what == "placeholders":
    assert not any("{{" in t for t in txt.values())
else:
    raise SystemExit(what)
PY
gl_n() { [ "$gl_r22" = 0 ] && python3 "$GL/neutral.py" "$GL/o22" "$1" "$GL_BOARD"; }
check "#45 AC22 — GitLab render (owner_language set apart): render succeeds, no placeholder left" "gl_n placeholders"
check "#45 AC22 — the GitLab test profile holds no user text naming GitHub (release.deploy set to neutral text)" "! grep -q GitHub '$GL/p22/.factory/project.yaml'"
check "#45 AC22 — GitLab render: no SOUL line contains GitHub but the foreman's web board line, which stays" "gl_n github"
check "#45 AC22 — GitLab render: no SOUL contains github.com/<repo>" "gl_n repo-url"
check "#45 AC22 — GitLab render: no SOUL names COLLABORATOR" "gl_n assoc"
check "#45 AC22 — GitLab render: the trust sentence names DEVELOPER, MAINTAINER and OWNER, direct or inherited from a group" "gl_n roles"
check "#45 AC22 — GitLab render: forge_terms says a PR is a merge request and an issue number is its iid" "gl_n terms"
check "#45 AC22 — GitLab render: release and gatekeeper link topics as <url>/<repo>/-/issues/" "gl_n issue-url"
check "#45 AC22 — GitLab render: language_rule and owner_language_rule say GitLab" "gl_n language"
check "#45 AC22 — control: the GitHub render fails the GitLab wording check" "! python3 '$GL/neutral.py' '$TMP/out' github '$GL_BOARD' || ! python3 '$GL/neutral.py' '$TMP/out' assoc '$GL_BOARD'"

# =============================================================================================
# AC23: GitHub byte-identical to the frozen render (tests/fixtures/45-github-render.*)
# =============================================================================================
# #67 (specs/67-split-large-topics.md, criterion 27) changes this block on purpose: labels.yaml
# and policy.yaml of both frozen trees are refreshed from the #67 render (the factory:split label,
# the criterion 19 policy comment), so the "bytes" check stays byte for byte; the "files" check
# allows split.py (a byte copy of squad/split.py, mode 0755) next to forge_gitlab.py; and the
# po, gatekeeper and release SOUL checks also allow #67's own lines, listed in
# tests/fixtures/67-soul-delta.<base>/<bot>.added and <bot>.removed (one SOUL line per line,
# made from the diff between the #45 frozen SOUL and the #67 render). The frozen SOULs of #45
# are not refreshed.
GL_FX="$KIT/tests/fixtures"
gl_render() { # case, example|template: as ai_render in tests/automation_interval.sh
  local d="$GL/r23/$1"; rm -rf "$d"; mkdir -p "$d/ld"
  case "$2" in template) cp -R "$KIT/templates/.factory" "$d/ld/" ;; *) cp -R "$KIT/examples/la-douloureuse/.factory" "$d/ld/" ;; esac
  (cd "$d" && HOME="$d/home" python3 "$KIT/squad/render.py" --project ld --out squad \
      --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad) > /dev/null 2>&1
}
cat > "$GL/cmp23.py" <<'PY'
import difflib, os, sys
frozen, new, what = sys.argv[1], sys.argv[2], sys.argv[3]
delta = sys.argv[4] if len(sys.argv) > 4 else None   # tests/fixtures/67-soul-delta.<base> (#67)
VERBS = ("comment-create", "issue-create", "cr-close", "run-list")
def delta_lines(bot, ext):
    t = open(os.path.join(delta, f"{bot}.{ext}"), encoding="utf-8").read()
    if t.endswith("\n"):
        t = t[:-1]
    return t.split("\n") if t else []
def tree(root):
    r = set()
    for d, _, fs in os.walk(root):
        for f in fs:
            r.add(os.path.relpath(os.path.join(d, f), root))
    return r
F, N = tree(frozen), tree(new) - {"project.yaml"}
def lines(p):
    return open(p, encoding="utf-8").read().split("\n")
def expected(bot, flines):
    """The frozen lines criterion 21 replaces, found by their text."""
    rules = [lambda l: l.startswith("- Tools: the squad's forge helper,") and "actions it has no verb for, such as posting a comment, opening an issue, closing a PR or listing runs, still use `gh` directly, as today" in l]
    if bot == "discovery":
        rules.append(lambda l: l.startswith("4. For each confirmed group, open") and "opportunity issue labelled" in l)
    if bot == "gatekeeper":
        rules.append(lambda l: "comment the decision, remove" in l and "Close the linked PR too, with a comment." in l)
    if bot == "release":
        rules.append(lambda l: l.startswith("   If a deploy workflow runs, follow it") and "run-watch -R" in l and "then check that" in l)
    want = []
    for rule in rules:
        m = [l for l in flines if rule(l)]
        assert len(m) == 1, (bot, "the frozen SOUL must hold the line once", len(m))
        want.append(m[0])
    return sorted(want)
if what == "files":
    assert not F - N, ("missing from the render", sorted(F - N))
    assert N - F <= {"forge_gitlab.py", "split.py"}, ("not in the frozen tree", sorted(N - F))
    assert "forge_gitlab.py" in N
elif what == "bytes":
    for f in sorted(F):
        if f == "forge.py" or (f.startswith("bots/") and f.endswith("/SOUL.md")):
            continue
        assert open(os.path.join(frozen, f), "rb").read() == open(os.path.join(new, f), "rb").read(), f
    for f in sorted(N):
        if f.endswith(".py"):
            assert oct(os.stat(os.path.join(new, f)).st_mode & 0o777) == "0o755", f
elif what == "foreman":
    assert open(os.path.join(frozen, "bots/foreman/SOUL.md"), "rb").read() == open(os.path.join(new, "bots/foreman/SOUL.md"), "rb").read()
elif what.startswith("soul:"):
    bot = what.split(":", 1)[1]
    fl, nl = lines(os.path.join(frozen, f"bots/{bot}/SOUL.md")), lines(os.path.join(new, f"bots/{bot}/SOUL.md"))
    removed, added = [], []
    for op, a1, a2, b1, b2 in difflib.SequenceMatcher(None, fl, nl, autojunk=False).get_opcodes():
        if op in ("replace", "delete"):
            removed += fl[a1:a2]
        if op in ("replace", "insert"):
            added += nl[b1:b2]
    if bot in ("po", "gatekeeper", "release"):   # #67 criterion 27 (c)
        add67, rem67 = delta_lines(bot, "added"), delta_lines(bot, "removed")
        assert sorted(removed) == sorted(expected(bot, fl) + rem67), ("removed", removed)
        bad = [l for l in added if not any(v in l for v in VERBS) and l not in add67]
        assert not bad, ("added lines naming none of the 4 verbs and not in the #67 delta", bad)
        stale = [l for l in add67 if l not in added]
        assert not stale, ("stale #67 .added lines", stale)
    else:
        assert sorted(removed) == expected(bot, fl), ("removed", removed)
        bad = [l for l in added if not any(v in l for v in VERBS)]
        assert not bad, ("added lines naming none of the 4 verbs", bad)
else:
    raise SystemExit(what)
PY
check "#45 AC23 — the frozen GitHub renders are committed under tests/fixtures (example and template, no project.yaml)" \
  "[ -f '$GL_FX/45-github-render.example/bots/dev/SOUL.md' ] && [ -f '$GL_FX/45-github-render.template/forge.json' ] && [ ! -e '$GL_FX/45-github-render.example/project.yaml' ]"
for base in example template; do
  gl_render "$base" "$base"
  fz="$GL_FX/45-github-render.$base"; nw="$GL/r23/$base/squad"
  check "#45 AC23 — $base render: the same files as the frozen render, plus forge_gitlab.py and (#67) split.py only" "python3 '$GL/cmp23.py' '$fz' '$nw' files"
  check "#67 AC27 — #45 AC23, $base render: split.py is a byte copy of squad/split.py, mode 0755" \
    "cmp -s '$KIT/squad/split.py' '$nw/split.py' && [ \"\$(stat -c %a '$nw/split.py')\" = 755 ]"
  check "#45 AC23 — $base render: every file but forge.py and the SOULs is byte-identical; the .py files have mode 0755" "python3 '$GL/cmp23.py' '$fz' '$nw' bytes"
  check "#45 AC23 — $base render: the foreman's SOUL (no COMMON.md) does not differ" "python3 '$GL/cmp23.py' '$fz' '$nw' foreman"
  for bot in dev discovery gatekeeper po release review spec spec-review tests; do
    case "$bot" in
      po | gatekeeper | release)
        check "#45 AC23 — $base render, $bot SOUL: only the criterion 21 lines and #67's .removed lines removed, every added line names a new verb or is a #67 .added line, no stale .added line" \
          "python3 '$GL/cmp23.py' '$fz' '$nw' soul:$bot '$GL_FX/67-soul-delta.$base'" ;;
      *) check "#45 AC23 — $base render, $bot SOUL: only the criterion 21 lines removed, every added line names a new verb" "python3 '$GL/cmp23.py' '$fz' '$nw' soul:$bot" ;;
    esac
  done
done
check "#45 AC23 — squad/comments.py and squad/deps.py are byte-identical to the frozen copies" \
  "cmp -s '$KIT/squad/comments.py' '$GL_FX/45-github-render.example/comments.py' && cmp -s '$KIT/squad/deps.py' '$GL_FX/45-github-render.example/deps.py'"
