# Acceptance tests for #77: several release Go ship one after the other, in the order of the Go,
# and the Go holds when only main came in. Sourced by tests/test.sh (section release_queue, after
# tests/stale_lock.sh, before tests/guardrails.sh). Uses KIT, TMP, check/ok/ko and the example
# rendered in $TMP/out (by section_base). Spec: specs/77-release-go-holds-after-update.md; every
# check name starts with "#77 ACn", n being the spec's criterion. Needs python3 with PyYAML, yq v4.
#
# No network: a stateful fake `gh` and a fake `glab` (tests/fixtures/77-release-queue/gh.py and
# glab.py, on the state written by st.py there) come first in PATH and log every call. Git
# scenarios run in throwaway repos under $TMP, where the moved main is the remote-tracking ref
# that RQ_OM names. No line runs git on the kit, and no test compares with the code before this
# change: what must not change is compared with frozen copies in tests/fixtures/77-release-queue/
# (the #30 pattern). #37 AC4 (criterion 22): every string matching its scan pattern is built from
# pieces (RQ_MB, RQ_OM) or read from the rendered SOULs.

echo "Release Go in order, and the Go holds when only main came in (#77)"
RQ="$TMP/rq"; mkdir -p "$RQ/bin" "$RQ/c" "$RQ/home" "$RQ/glhome" "$RQ/g" "$RQ/x"
RQ_FX="$KIT/tests/fixtures/77-release-queue"
RQ_OUT="$TMP/out"
RQ_MB="merge""-base"; RQ_OM="origin""/main"; RQ_M="ma""in"
RQ_R=o/r
RTR=factory:ready-to-release; NH=factory:needs-human; IP=factory:in-progress
RQ_STEPS="factory:ready-to-release,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:gate"
RQ_WITHOUT="factory:needs-human,factory:blocked"
RQ_DAY=2026-12-21

# The texts of the spec, as the SOULs hold them (compared with runs of whitespace collapsed).
RQ_QCMD='python3 {{squad_home}}/forge.py release-queue -R {{repo}} --steps factory:ready-to-release,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:gate --without factory:needs-human,factory:blocked'
RQ_CLAIM='python3 {{squad_home}}/forge.py issue-claim -R {{repo}} <h> --with factory:ready-to-release --without factory:blocked,factory:needs-human --lock factory:in-progress'
RQ_UNLOCK='python3 {{squad_home}}/forge.py issue-labels -R {{repo}} <t> --remove factory:in-progress'
RQ_BACK='python3 {{squad_home}}/forge.py issue-labels -R {{repo}} <n> --remove factory:ready-to-release,factory:in-progress --add factory:ready-for-dev'
RQ_HOLDCMD='python3 {{squad_home}}/forge.py issue-labels -R {{repo}} <n> --remove factory:gate,factory:in-progress --add factory:ready-to-release'
RQ_ISA_SRC="git $RQ_MB --is-ancestor origin/{{release_branch}} <H>"
RQ_ISA_OUT="git $RQ_MB --is-ancestor $RQ_OM <H>"
RQ_RECORDED='{{owner}}'"'"'s release Go was given on commit `<A>` (<link to the relay comment>). Release merges this commit, or a later one only when review'"'"'s "Release Go check" shows that only `main` came in.'
RQ_RECORDED_OUT="${RQ_RECORDED//\{\{owner\}\}/Yoan}"
RQ_UPD_H='### 🚀 release — Update from main before release'
RQ_HOLDS_SENT='The Go given on `<A>` holds for `<H>`: only `main` came in'
RQ_QUESTION='Release Go for #<n>? The Go given on `<A7>` does not hold for `<H7>`: <reason>.'
RQ_ALWAYS='then **always** the `release` rule → escalate'
RQ_ISSUE_TAKEN_LINE="$(cat "$RQ_FX/release.issue-taken.md")"

# rq_sub TEXT: TEXT rendered with the example profile, {{squad_home}} being $RQ_OUT.
rq_sub() {
  local s="$1"
  s="${s//\{\{squad_home\}\}/$RQ_OUT}"; s="${s//\{\{repo\}\}/yoanbernabeu/la-douloureuse}"
  s="${s//\{\{release_branch\}\}/main}"; s="${s//\{\{owner\}\}/Yoan}"
  printf '%s' "$s"
}

# --- Helpers ----------------------------------------------------------------------------------
cat > "$RQ/rq.py" <<'PY'
import os, re, subprocess, sys

def text(p):
    try:
        return open(p, encoding="utf-8").read()
    except (FileNotFoundError, IsADirectoryError):
        return ""

def collapse(s):
    return " ".join(s.split())

def section(t, title):
    lines = t.split("\n")
    try:
        a = lines.index(title)
    except ValueError:
        return ""
    b = next((i for i in range(a + 1, len(lines)) if lines[i].startswith("## ")), len(lines))
    return "\n".join(lines[a:b])

def sentences(t):
    return re.split(r"(?<=[.!?])\s+(?=[A-Z*`(\"])", collapse(t))

def paragraphs(t):
    return [p for p in re.split(r"\n\s*\n", t) if p.strip()]

def blocks(t, lang="sh"):
    """The fenced blocks of language lang, each dedented."""
    out = []
    for m in re.finditer(r"^([ \t]*)```" + lang + r"[ \t]*\n(.*?)^[ \t]*```[ \t]*$", t, re.M | re.S):
        ind = len(m.group(1))
        out.append("\n".join(l[ind:] if l[:ind].strip() == "" else l for l in m.group(2).rstrip("\n").split("\n")))
    return out

def m(r, s):
    return collapse(r[1:]) in s if r.startswith("=") else re.search(r, s, re.I)

op, a = sys.argv[1], sys.argv[2:]

if op == "has":
    # has FILE PHRASE...: every phrase is in the file (whitespace collapsed).
    t = collapse(text(a[0]))
    sys.exit(0 if t and all(collapse(p) in t for p in a[1:]) else 1)
elif op == "hasi":
    t = collapse(text(a[0])).lower()
    sys.exit(0 if t and all(collapse(p).lower() in t for p in a[1:]) else 1)
elif op == "lacks":
    t = collapse(text(a[0]))
    sys.exit(0 if t and not any(collapse(p) in t for p in a[1:]) else 1)
elif op == "sec":
    sys.stdout.write(section(text(a[0]), a[1]))
elif op == "headings":
    # headings FILE: the ## headings, one per line.
    print("\n".join(l for l in text(a[0]).split("\n") if l.startswith("## ")))
elif op == "sent":
    # sent FILE REGEX...: one sentence matches every regex (case ignored); =text is a literal.
    sys.exit(0 if any(all(m(r, s) for r in a[1:]) for s in sentences(text(a[0]))) else 1)
elif op == "para":
    # para FILE LITERAL: the paragraphs (blank-line separated) that hold LITERAL.
    print("\n\n".join(p for p in paragraphs(text(a[0])) if collapse(a[1]) in collapse(p)))
elif op == "after":
    # after FILE A REGEX: the line holding A goes on, after A, with text matching REGEX (case ignored).
    for l in text(a[0]).split("\n"):
        c = collapse(l)
        i = c.find(collapse(a[1]))
        if i >= 0:
            sys.exit(0 if re.search(a[2], c[i + len(collapse(a[1])):], re.I) else 1)
    sys.exit(1)
elif op == "items":
    # items FILE KEY...: the list items of FILE (a line starting "N." or "-", at any indent, with
    # its more indented lines that start no item), in order; each KEY (a regex, or =literal; "&&"
    # joins several) is held by an item later than the one holding the previous key.
    items, ind = [], 0
    for l in text(a[0]).split("\n"):
        if re.match(r"^\s*(\d+\.|-)\s", l):
            items.append(l); ind = len(l) - len(l.lstrip())
        elif items and l.strip() and len(l) - len(l.lstrip()) > ind:
            items[-1] += "\n" + l
    items = [collapse(x) for x in items]
    k = -1
    for key in a[1:]:
        parts = key.split("&&")
        nxt = next((j for j in range(k + 1, len(items)) if all(m(p, items[j]) for p in parts)), None)
        if nxt is None:
            sys.stderr.write(f"no item after {k} holds {key!r}\n")
            sys.exit(1)
        k = nxt
    sys.exit(0)
elif op == "fpblock":
    # fpblock FILE: the sh block holding "fp() {" (dedented), or nothing.
    b = [x for x in blocks(text(a[0])) if "fp() {" in x]
    sys.stdout.write(b[0] + "\n" if b else "")
elif op == "grab":
    # grab FILE REGEX: the first match.
    mm = re.search(a[1], text(a[0]))
    if not mm:
        sys.exit(1)
    sys.stdout.write(mm.group(0))
elif op == "rules":
    # rules FILE: the numbered rules of "## The rules of the game", one per line.
    s = section(text(a[0]), "## The rules of the game")
    print("\n".join(l for l in s.split("\n") if re.match(r"^\d+\. ", l)))
elif op == "lastrule":
    s = section(text(a[0]), "## The rules of the game")
    r = [l for l in s.split("\n") if re.match(r"^\d+\. ", l)]
    sys.stdout.write(r[-1] if r else "")
elif op == "line":
    # line FILE START: the first line (stripped) starting with START.
    l = next((l.strip() for l in text(a[0]).split("\n") if l.strip().startswith(a[1])), None)
    if l is None:
        sys.exit(1)
    print(l)
elif op == "codecmd":
    # codecmd FILE...: no code span or sh block line is a git command that rebases, squashes or
    # force-pushes. Prints the offending ones.
    bad = []
    for p in a:
        t = text(p)
        cands = re.findall(r"`([^`\n]+)`", t)
        for b in blocks(t):
            cands += b.split("\n")
        for c in cands:
            if re.search(r"\bgit\b", c) and re.search(r"\brebase\b|--force\b|--force-with-lease|\bpush\b[^|;]*\s-f\b|\bpush\b[^|;]*\s\+|--squash", c):
                bad.append(f"{p}: {c}")
    print("\n".join(bad))
    sys.exit(1 if bad else 0)
elif op == "fpres":
    # fpres OUT ANC: the result of the check of criterion 11 from the block's output OUT and the
    # exit code ANC of `is-ancestor <A> <H>`: "same", or "differs <files...>"; "bad" when OUT is
    # empty or holds a line that is not "<fp|-> <fp|-> <path>".
    lines = [l for l in text(a[0]).split("\n") if l]
    if not lines:
        print("bad"); sys.exit(0)
    diff = []
    for l in lines:
        mm = re.fullmatch(r"([0-9a-f]{64}|-) ([0-9a-f]{64}|-) (.+)", l)
        if not mm:
            print("bad"); sys.exit(0)
        if mm.group(1) != mm.group(2):
            diff.append(mm.group(3))
    if a[1] != "0" or diff:
        print("differs " + " | ".join(diff))
    else:
        print("same")
elif op == "fpline":
    # fpline OUT PATH: the line of PATH: "<eq|ne> <a-present> <h-present>", or nothing; exit 1 when
    # PATH has not exactly one line.
    got = [l for l in text(a[0]).split("\n") if l and l.split(" ", 2)[2:] == [a[1]]]
    if len(got) != 1:
        sys.exit(1)
    x, y, _ = got[0].split(" ", 2)
    print(("eq" if x == y else "ne") + (" a" if x != "-" else " -") + (" h" if y != "-" else " -"))
else:
    sys.exit(2)
PY
rq() { python3 "$RQ/rq.py" "$@"; }

# --- Renders ----------------------------------------------------------------------------------
# The example is $TMP/out (section_base). A GitLab profile, as tests/gitlab_backend.sh makes one.
mkdir -p "$RQ/glp"; cp -R "$KIT/examples/la-douloureuse/.factory" "$RQ/glp/"
python3 - "$RQ/glp/.factory/project.yaml" <<'PY'
import sys, yaml
f = sys.argv[1]; d = yaml.safe_load(open(f, encoding="utf-8"))
d["repo"] = "grp/sub/proj"; d["forge"] = {"type": "gitlab", "url": "https://git.example.com:8443/gitlab"}
open(f, "w", encoding="utf-8").write(yaml.safe_dump(d, sort_keys=False, allow_unicode=True, width=200))
PY
RQ_GL="$RQ/glout"
python3 "$KIT/squad/render.py" --project "$RQ/glp" --out "$RQ_GL" > "$RQ/glrender.out" 2>&1 || true

SRC_REL="$KIT/squad/bots/release/SOUL.md"; SRC_GK="$KIT/squad/bots/gatekeeper/SOUL.md"
SRC_REV="$KIT/squad/bots/review/SOUL.md"; SRC_DEV="$KIT/squad/bots/dev/SOUL.md"
SRC_TST="$KIT/squad/bots/tests/SOUL.md"
OUT_REL="$RQ_OUT/bots/release/SOUL.md"; OUT_GK="$RQ_OUT/bots/gatekeeper/SOUL.md"
OUT_REV="$RQ_OUT/bots/review/SOUL.md"; OUT_DEV="$RQ_OUT/bots/dev/SOUL.md"
rq sec "$SRC_REL" '## One release at a time' > "$RQ/one.src.md"
rq sec "$OUT_REL" '## One release at a time' > "$RQ/one.out.md"
nocurly() { [ -s "$1" ] && ! grep -qF '{{' "$1"; }

# --- Fakes and the homes ----------------------------------------------------------------------
cat > "$RQ/bin/gh" <<STUB
#!/bin/sh
exec python3 "$RQ_FX/gh.py" "\$@"
STUB
cat > "$RQ/bin/glab" <<STUB
#!/bin/sh
exec python3 "$RQ_FX/glab.py" "\$@"
STUB
# On GitLab, gh must never be called: a fake that logs and fails.
mkdir -p "$RQ/glbin"; cp "$RQ/bin/glab" "$RQ/glbin/glab"
cat > "$RQ/glbin/gh" <<'STUB'
#!/bin/sh
printf 'gh %s\n' "$*" >> "$RQ_DIR/log"
exit 1
STUB
chmod +x "$RQ/bin/gh" "$RQ/bin/glab" "$RQ/glbin/gh" "$RQ/glbin/glab"
for f in "$KIT"/squad/*.py; do cp "$f" "$RQ/home/"; cp "$f" "$RQ/glhome/"; done
printf '{"type": "github", "url": "https://github.com"}\n' > "$RQ/home/forge.json"
printf '{"type": "gitlab", "url": "https://git.example.com"}\n' > "$RQ/glhome/forge.json"
mkdir -p "$RQ/nocfg"; for f in "$KIT"/squad/*.py; do cp "$f" "$RQ/nocfg/"; done

st() { python3 "$RQ_FX/st.py" "$@"; }
hd() { st head "$1"; }
# rq_case CASE OP: a fresh state folder written by st.py OP.
rq_case() { rm -rf "$RQ/c/$1"; mkdir -p "$RQ/c/$1"; : > "$RQ/c/$1/log"; st "$RQ/c/$1" "$2"; }
# rq_run CASE TAG HOME BIN ARGS...: forge.py of HOME with the fakes of BIN; writes TAG.out,
# TAG.err, TAG.rc and TAG.log (the calls of this run) in the case folder.
rq_run() {
  local c="$1" t="$2" h="$3" b="$4" d="$RQ/c/$1" rc=0 before; shift 4
  before=$(wc -l < "$d/log")
  (cd "$d" && RQ_DIR="$d" PATH="$b:$PATH" python3 "$h/forge.py" "$@") > "$d/$t.out" 2> "$d/$t.err" < /dev/null || rc=$?
  echo "$rc" > "$d/$t.rc"
  tail -n +$((before + 1)) "$d/log" > "$d/$t.log"
}
rq_q()  { rq_run "$1" "$2" "$RQ/home" "$RQ/bin" release-queue -R "$RQ_R" --steps "$RQ_STEPS" --without "$RQ_WITHOUT"; }
rq_gq() { rq_run "$1" "$2" "$RQ/glhome" "$RQ/glbin" release-queue -R "$RQ_R" --steps "$RQ_STEPS" --without "$RQ_WITHOUT"; }
rc_is() { [ "$(cat "$RQ/c/$1/$2.rc" 2>/dev/null)" = "$3" ]; }
noout() { [ -f "$RQ/c/$1/$2.out" ] && [ ! -s "$RQ/c/$1/$2.out" ]; }
nocall() { [ -f "$RQ/c/$1/$2.log" ] && [ ! -s "$RQ/c/$1/$2.log" ]; }
# Every call of the run is a read: issue list, issue view, or a gh api read (no method, no field).
reads_only() {
  [ -s "$RQ/c/$1/$2.log" ] && ! grep -vE '^(issue (list|view)( |$)|api (--paginate )?repos/[^ ]+$)' "$RQ/c/$1/$2.log" | grep -q .
}
gl_reads_only() {
  [ -s "$RQ/c/$1/$2.log" ] && ! grep -v '^glab api --hostname git\.example\.com https://git\.example\.com/api/v4/' "$RQ/c/$1/$2.log" | grep -q . &&
    ! grep -q -- '--method' "$RQ/c/$1/$2.log"
}
# out_is CASE TAG LINE...: stdout is exactly these lines.
out_is() { local c="$1" t="$2"; shift 2; [ "$(cat "$RQ/c/$c/$t.out")" = "$(printf '%s\n' "$@")" ] && [ "$(tail -c1 "$RQ/c/$c/$t.out" | od -An -c | tr -d ' ')" = '\n' ]; }
L() { printf '#%s %sT%s %s %s' "$1" "$RQ_DAY" "$2" "$(hd "$3")" "$4"; }
L80="$(L 80 10:00:00Z 80 $RTR)"; L78="$(L 78 10:05:00Z 78 $RTR)"
L81="$(L 81 10:05:00Z 81 factory:ready-for-dev)"; L87="$(L 87 10:20:00Z 87 $RTR)"

# --- Git scenarios ----------------------------------------------------------------------------
# rgit: git with a fixed identity and no user or system config (nothing exported: the later
# sections of a serial run keep their own environment).
rgit() {
  env GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com \
    GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null \
    git -c commit.gpgsign=false -c core.fileMode=true -c init.defaultBranch="$RQ_M" "$@"
}
rg() { rgit -C "$G" "$@"; }
setl() { sed -i "$2s/.*/$3/" "$G/$1"; }
# rq_repo NAME: a repo $G whose main holds the base files, a topic branch "topic" checked out.
rq_repo() {
  G="$RQ/g/$1"; rm -rf "$G"; mkdir -p "$G"; rg init -q
  seq -f 'line %g' 1 30 > "$G/a.txt"; echo b > "$G/b.txt"; seq -f 'c%g' 1 6 > "$G/c.txt"
  echo d > "$G/d.txt"; seq -f 'r%g' 1 10 > "$G/r.txt"
  mkdir -p "$G/src" "$G/tests/fixtures"; echo 'echo a' > "$G/src/a.sh"; printf 'echo b\nexit 0\n' > "$G/src/b.sh"
  rg add -A; rg commit -q -m base
  rg update-ref "refs/remotes/$RQ_OM" HEAD
  rg checkout -q -b topic
}
commit() { rg add -A; rg commit -q -m "$1"; }
head_of() { rg rev-parse "$1"; }
# main_move CMDS: on main, run CMDS (in $G), commit, set the moved main ref, back to topic.
main_move() { rg checkout -q "$RQ_M"; (cd "$G" && eval "$1"); commit main; rg update-ref "refs/remotes/$RQ_OM" HEAD; rg checkout -q topic; }
merge_main() { rg merge -q --no-ff --no-edit "$RQ_M" > /dev/null 2>&1; }
topic1() { setl a.txt 15 topic15; setl c.txt 3 topicC; commit T1; }
# The block of criterion 11, from the rendered review SOUL.
rq fpblock "$OUT_REV" > "$RQ/fp.sh"
# fp NAME A H: runs the block in $G with <A> and <H>; writes $RQ/x/NAME.fp and NAME.res.
fp() {
  local n="$1" A="$2" H="$3" anc=0
  if [ -s "$RQ/fp.sh" ]; then
    sed -e "s/<A>/$A/g" -e "s/<H>/$H/g" "$RQ/fp.sh" > "$RQ/x/$n.sh"
    (cd "$G" && bash "$RQ/x/$n.sh") > "$RQ/x/$n.fp" 2> "$RQ/x/$n.err" || true
  else
    : > "$RQ/x/$n.fp"
  fi
  rg "$RQ_MB" --is-ancestor "$A" "$H" || anc=$?
  rq fpres "$RQ/x/$n.fp" "$anc" > "$RQ/x/$n.res"
}
res_is() { [ "$(cat "$RQ/x/$1.res")" = "$2" ]; }
fl() { [ "$(rq fpline "$RQ/x/$1.fp" "$2")" = "$3" ]; }

# =============================================================================================
# AC1: the ask records the commit
# =============================================================================================
check "#77 AC1 — gatekeeper SOUL: reads H with ls-remote origin refs/heads/<branch>, a **Commit:** line and the factory:release-ask marker" \
  "rq has '$SRC_GK' 'ls-remote origin refs/heads/<branch>' '**Commit:**' '<!-- factory:release-ask head='"
check "#77 AC1 — gatekeeper SOUL: the ls-remote read runs in the reference clone, git -C {{clone}}" \
  "rq has '$SRC_GK' 'git -C {{clone}} ls-remote origin refs/heads/<branch>'"
check "#77 AC1 — gatekeeper SOUL: when the commit cannot be read, escalate under release without the line and marker, saying so in **Context**" \
  "rq sent '$SRC_GK' 'could not be read' 'commit'"
check "#77 AC1 — rendered gatekeeper SOUL holds the read, **Commit:** and the marker, no {{" \
  "rq has '$OUT_GK' 'ls-remote origin refs/heads/<branch>' '**Commit:**' '<!-- factory:release-ask head=' && nocurly '$OUT_GK'"
# Scenario: the command from the rendered SOUL, {{clone}} being a throwaway clone.
RQ_H1=none
{ G="$RQ/g/ac1-origin"; rm -rf "$G"; mkdir -p "$G"; rg init -q --bare
  rq_repo ac1-src; echo x > "$G/x.txt"; commit topic-x
  rg push -q "$RQ/g/ac1-origin" "topic:refs/heads/factory/1-a" 2>/dev/null
  RQ_H1="$(head_of topic)"
  rgit clone -q "$RQ/g/ac1-origin" "$RQ/g/ac1-clone" 2>/dev/null; } || true
rq grab "$OUT_GK" 'git -C [^\s`]+ ls-remote origin refs/heads/<branch>' > "$RQ/ac1.cmd" || true
if [ -s "$RQ/ac1.cmd" ]; then
  sed -e "s#git -C [^ ]* ls-remote#git -C '$RQ/g/ac1-clone' ls-remote#" -e 's#<branch>#factory/1-a#' "$RQ/ac1.cmd" > "$RQ/ac1.sh"
  bash "$RQ/ac1.sh" > "$RQ/ac1.out" 2> /dev/null || true
else
  : > "$RQ/ac1.out"
fi
check "#77 AC1 — scenario: the rendered ls-remote command prints one line whose first field is the branch's head SHA" \
  "[ \"\$(wc -l < '$RQ/ac1.out')\" = 1 ] && [ \"\$(cut -f1 '$RQ/ac1.out' | cut -d' ' -f1)\" = '$RQ_H1' ]"

# =============================================================================================
# AC2: the Go records the commit
# =============================================================================================
check "#77 AC2 — gatekeeper SOUL: the relay of a release Go ends with <!-- factory:release-go head= and the PR comment 'Release Go recorded'" \
  "rq has '$SRC_GK' '<!-- factory:release-go head=' '### 🛡️ gatekeeper — Release Go recorded'"
check "#77 AC2 — gatekeeper SOUL: the 'Release Go recorded' sentence with {{owner}}, word for word" \
  "rq has '$SRC_GK' \"\$RQ_RECORDED\""
check "#77 AC2 — gatekeeper SOUL: the PR comment is posted with forge.py comment-create ... pr <pr> --body-file <file>" \
  "rq has '$SRC_GK' 'python3 {{squad_home}}/forge.py comment-create -R {{repo}} pr <pr> --body-file <file>' 'Release Go recorded'"
check "#77 AC2 — gatekeeper SOUL: with no factory:release-ask marker in the last escalation, no release-go marker and no PR comment" \
  "rq sent '$SRC_GK' 'factory:release-ask' '\\bno\\b' 'factory:release-go'"
check "#77 AC2 — rendered gatekeeper SOUL: the sentence names Yoan, no {{" \
  "rq has '$OUT_GK' \"\$RQ_RECORDED_OUT\" && nocurly '$OUT_GK'"

# =============================================================================================
# AC3: the verb release-queue
# =============================================================================================
python3 - "$KIT/squad/forge.py" > "$RQ/verb.txt" 2>&1 <<'PY' || true
import ast, re, sys
t = open(sys.argv[1], encoding="utf-8").read()
mod = ast.parse(t)
doc = ast.get_docstring(mod) or ""
print("usage" if re.search(r"^\s+release-queue\s+-R <repo> --steps <labels> --without <labels>\s*$", doc, re.M) else "no-usage")
print("described" if doc.count("release-queue") >= 2 else "not-described")
for n in mod.body:
    if isinstance(n, ast.Assign) and getattr(n.targets[0], "id", "") == "VERBS":
        for k, v in zip(n.value.keys, n.value.values):
            if getattr(k, "value", None) == "release-queue":
                pos, opts = v.elts
                ok = (not pos.elts and sorted(getattr(x, "value", "") for x in opts.keys) == ["--steps", "--without"]
                      and all(isinstance(o, ast.Tuple) and getattr(o.elts[0], "id", "") == "labels"
                              and getattr(o.elts[1], "value", None) is True for o in opts.values))
                print("table" if ok else "table-wrong")
PY
check "#77 AC3 — forge.py usage header lists 'release-queue  -R <repo> --steps <labels> --without <labels>' and describes it" \
  "grep -qx usage '$RQ/verb.txt' && grep -qx described '$RQ/verb.txt'"
check "#77 AC3 — forge.py verb table: release-queue, no positional, --steps and --without required <labels>" \
  "grep -qx table '$RQ/verb.txt'"
rq_case ac3 base
rq_run ac3 nosteps "$RQ/home" "$RQ/bin" release-queue -R "$RQ_R" --without "$RQ_WITHOUT"
rq_run ac3 nowithout "$RQ/home" "$RQ/bin" release-queue -R "$RQ_R" --steps "$RQ_STEPS"
rq_run ac3 extra "$RQ/home" "$RQ/bin" release-queue -R "$RQ_R" 80 --steps "$RQ_STEPS" --without "$RQ_WITHOUT"
rq_run ac3 dash "$RQ/home" "$RQ/bin" release-queue -R "$RQ_R" --steps -x --without "$RQ_WITHOUT"
rq_run ac3 badlab "$RQ/home" "$RQ/bin" release-queue -R "$RQ_R" --steps 'a b' --without "$RQ_WITHOUT"
for t in nosteps nowithout extra dash badlab; do
  check "#77 AC3 — release-queue usage error ($t): exit 2, no forge call (the verb is known)" \
    "rc_is ac3 $t 2 && nocall ac3 $t && noout ac3 $t && ! grep -q 'unknown verb' '$RQ/c/ac3/$t.err'"
done
rq_run ac3 nocfg "$RQ/nocfg" "$RQ/bin" release-queue -R "$RQ_R" --steps "$RQ_STEPS" --without "$RQ_WITHOUT"
check "#77 AC3 — release-queue with no forge.json: exit 3, no forge call" "rc_is ac3 nocfg 3 && nocall ac3 nocfg && noout ac3 nocfg"
rq_case ac3x extra; rq_q ac3x q
check "#77 AC3 — never an issue carrying factory:human-owned in any letter case (#89 Factory:Human-Owned), nor one with no --steps label (#79)" \
  "rc_is ac3x q 0 && ! grep -qE '^#(79|83|89) ' '$RQ/c/ac3x/q.out'"
check "#77 AC3 — <label> is the first --steps label, in --steps order, the issue carries (#90: factory:ready-for-tests before factory:gate)" \
  "grep -qx \"\$(L 90 10:40:00Z 90 factory:ready-for-tests)\" '$RQ/c/ac3x/q.out'"
check "#77 AC3 — release-queue only reads" "reads_only ac3x q"
rq_case ac3f base; : > "$RQ/c/ac3f/listfail"; rq_q ac3f q
check "#77 AC3 — the list read fails: exit 1, nothing on stdout" "rc_is ac3f q 1 && noout ac3f q"

# =============================================================================================
# AC4: release-queue on GitHub
# =============================================================================================
rq_case ac4 base; rq_q ac4 q
check "#77 AC4 — GitHub: exit 0, exactly #80, #78, #81, #87 (Go order, tie by number, latest marker, the others left out)" \
  "rc_is ac4 q 0 && out_is ac4 q \"\$L80\" \"\$L78\" \"\$L81\" \"\$L87\""
check "#77 AC4 — GitHub: the latest marker of #87 counts (not the earlier head)" \
  "rc_is ac4 q 0 && ! grep -qF \"\$(hd 87-early)\" '$RQ/c/ac4/q.out' && grep -qF \"\$(hd 87)\" '$RQ/c/ac4/q.out'"
check "#77 AC4 — GitHub: #82 (--without), #83 (human-owned), #84, #85 (untrusted), #86 (39 characters), #88 (marker in a longer line) are left out" \
  "rc_is ac4 q 0 && ! grep -qE '^#(82|83|84|85|86|88) ' '$RQ/c/ac4/q.out'"
check "#77 AC4 — GitHub: the fake gh records no call that writes" "reads_only ac4 q"
rq_case ac4n nomarker; rq_q ac4n q
check "#77 AC4 — GitHub: no issue holding a marker: exit 4, nothing printed" "rc_is ac4n q 4 && noout ac4n q"
rq_case ac4f base; echo 87 > "$RQ/c/ac4f/commentsfail"; rq_q ac4f q
check "#77 AC4 — GitHub: the comments of one issue cannot be read: exit 1, nothing on stdout" "rc_is ac4f q 1 && noout ac4f q"

# =============================================================================================
# AC5: release-queue on GitLab
# =============================================================================================
rq_case ac5 base; st "$RQ/c/ac5" system 84 08:10:00 84; rq_gq ac5 q
check "#77 AC5 — GitLab: the same four lines, byte for byte, as on GitHub (notes with milliseconds)" \
  "rc_is ac5 q 0 && rc_is ac4 q 0 && cmp -s '$RQ/c/ac5/q.out' '$RQ/c/ac4/q.out' && out_is ac5 q \"\$L80\" \"\$L78\" \"\$L81\" \"\$L87\""
check "#77 AC5 — GitLab: only glab api calls, never gh, no write" "gl_reads_only ac5 q && ! grep -q '^gh ' '$RQ/c/ac5/q.log'"
check "#77 AC5 — GitLab: a system note holding a marker is never read as one (#84 left out)" "rc_is ac5 q 0 && ! grep -q '^#84 ' '$RQ/c/ac5/q.out'"
rq_case ac5n nomarker; rq_gq ac5n q
check "#77 AC5 — GitLab: no issue holding a marker: exit 4, nothing printed" "rc_is ac5n q 4 && noout ac5n q && ! grep -q '^gh ' '$RQ/c/ac5n/q.log'"
rq_case ac5f base; echo 87 > "$RQ/c/ac5f/commentsfail"; rq_gq ac5f q
check "#77 AC5 — GitLab: the notes of one issue cannot be read: exit 1, nothing on stdout" "rc_is ac5f q 1 && noout ac5f q"

# =============================================================================================
# AC6: release works on the head of the queue only
# =============================================================================================
check "#77 AC6 — release SOUL: a section '## One release at a time' right after '## My work'" \
  "rq headings '$SRC_REL' | grep -A1 -x '## My work' | tail -1 | grep -qx '## One release at a time'"
check "#77 AC6 — the section holds the release-queue command, word for word" "rq has '$RQ/one.src.md' \"\$RQ_QCMD\""
check "#77 AC6 — the section holds the issue-claim command of case 5, word for word" "rq has '$RQ/one.src.md' \"\$RQ_CLAIM\""
check "#77 AC6 — the section runs before step 1, for the topic <t> issue-taken gave" "rq sent '$RQ/one.src.md' 'before step 1|step 1' '<t>'"
check "#77 AC6 — rendered: the section, its command and its claim command, no {{" \
  "rq has '$RQ/one.out.md' \"\$(rq_sub \"\$RQ_QCMD\")\" \"\$(rq_sub \"\$RQ_CLAIM\")\" && nocurly '$RQ/one.out.md'"
check "#77 AC6 — the six cases, in order: needs-human, exit 1, exit 4 or no marker, #<t> first, #<h> ready-to-release claimed, otherwise wait" \
  "rq items '$RQ/one.src.md' '=factory:needs-human&&=--remove factory:in-progress' '\\bexit 1\\b' '\\bexit 4\\b&&=factory:release-go' '=#<t>' '=issue-claim&&=<h>' '=### 🚀 release — Waiting for #<h>&&=<!-- factory:release-wait behind=<h> -->'"
check "#77 AC6 — case 1 removes only the lock of <t>, with issue-labels <t> --remove factory:in-progress" "rq has '$RQ/one.src.md' \"\$RQ_UNLOCK\""
check "#77 AC6 — case 6 posts 'Waiting for #<h>' at most once per <h> (factory:release-wait marker)" \
  "rq has '$RQ/one.src.md' '### 🚀 release — Waiting for #<h>' '<!-- factory:release-wait behind=<h> -->'"
check "#77 AC6 — the release SOUL's issue-taken line is unchanged (frozen copy)" "grep -qxF \"\$RQ_ISSUE_TAKEN_LINE\" '$SRC_REL'"
# Scenario: the first line is #80 although the precheck would take #78 (the lowest number).
rq_case ac6 base; rq_q ac6 q
cp -R "$RQ/home" "$RQ/home6"; rm -f "$RQ/home6/taken.json"
rq_run ac6 take "$RQ/home6" "$RQ/bin" issue-take -R "$RQ_R" --any "$RTR" --without factory:blocked,factory:human-owned,$NH --lock "$IP"
check "#77 AC6 — scenario: the queue's first line is #80, while the precheck takes #78" \
  "rc_is ac6 q 0 && [ \"\$(head -1 '$RQ/c/ac6/q.out' | cut -d' ' -f1)\" = '#80' ] && grep -qx 'claimed #78' '$RQ/c/ac6/take.out'"
# Scenario (case 1): <t> = #78 with factory:needs-human, head #80: release removes #78's lock and
# claims #80, with the commands of the rendered section.
rq_case ac6b base; st "$RQ/c/ac6b" label 78 add "$NH"; st "$RQ/c/ac6b" label 78 add "$IP"
rq_cmd() { # rq_cmd REGEX SUBST...: the first command of the rendered section matching REGEX, forge.py from $RQ/home
  local c; c="$(rq grab "$RQ/one.out.md" "$1")" || return 1
  c="${c//$RQ_OUT\/forge.py/$RQ/home/forge.py}"; shift
  while [ $# -gt 0 ]; do c="${c//$1/$2}"; shift 2; done
  printf '%s\n' "$c"
}
{ rq_cmd 'python3 \S+/forge\.py release-queue [^`]*' 'yoanbernabeu/la-douloureuse' "$RQ_R"
  rq_cmd 'python3 \S+/forge\.py issue-labels -R \S+ <t> --remove factory:in-progress(?=`)' '<t>' 78 'yoanbernabeu/la-douloureuse' "$RQ_R"
  rq_cmd 'python3 \S+/forge\.py issue-claim -R \S+ <h> [^`]*' '<h>' 80 'yoanbernabeu/la-douloureuse' "$RQ_R"
} > "$RQ/ac6b.cmds" 2> /dev/null || true
: > "$RQ/c/ac6b/log"
if [ "$(wc -l < "$RQ/ac6b.cmds")" = 3 ]; then
  (cd "$RQ/c/ac6b" && export RQ_DIR="$RQ/c/ac6b" PATH="$RQ/bin:$PATH"; while IFS= read -r l; do if bash -c "$l" < /dev/null; then echo rc=0; else echo "rc=$?"; fi; done < "$RQ/ac6b.cmds") > "$RQ/ac6b.out" 2>&1 || true
else
  : > "$RQ/ac6b.out"
fi
check "#77 AC6 — scenario (case 1): the queue's first line is #80, #78's lock is removed, #80 is claimed with case 5's issue-claim (the fake gh records it)" \
  "head -1 '$RQ/ac6b.out' | grep -q '^#80 ' && grep -qx 'issue edit 78 -R $RQ_R --remove-label $IP' '$RQ/c/ac6b/log' && grep -qx 'issue edit 80 -R $RQ_R --add-label $IP' '$RQ/c/ac6b/log' && [ \"\$(st '$RQ/c/ac6b' labels 78)\" = '$RTR,$NH' ] && st '$RQ/c/ac6b' labels 80 | grep -q '$IP'"

# =============================================================================================
# AC7: back to the update instead of the owner
# =============================================================================================
check "#77 AC7 — release SOUL: the 'Update from main before release' comment and its factory:release-update marker" \
  "rq has '$SRC_REL' \"\$RQ_UPD_H\" '<!-- factory:release-update main=<M> head=<H> -->'"
check "#77 AC7 — release SOUL: the comment says back to dev for the update, then CI, review and the gate, and the Go is kept if only main comes in" \
  "rq has '$SRC_REL' 'back to dev for the update from main, then CI, review and the gate' 'Your Go is kept if only \`main\` comes in.'"
check "#77 AC7 — release SOUL: the issue-labels command back to factory:ready-for-dev, word for word" "rq has '$SRC_REL' \"\$RQ_BACK\""
check "#77 AC7 — release SOUL: the is-ancestor test of origin/{{release_branch}} on <H>" "rq has '$SRC_REL' \"\$RQ_ISA_SRC\""
check "#77 AC7 — release SOUL: H and M are read with git rev-parse in a worker that changes and pushes nothing, after git fetch origin" \
  "rq has '$SRC_REL' 'git rev-parse origin/<branch>' 'git rev-parse origin/{{release_branch}}' 'git fetch origin'"
check "#77 AC7 — release SOUL no longer holds 'CI is green and it is mergeable. Otherwise, escalate without merging anything.'" \
  "rq lacks '$SRC_REL' 'CI is green and it is mergeable. Otherwise, escalate without merging anything.' && rq has '$SRC_REL' \"\$RQ_UPD_H\""
check "#77 AC7 — rendered release SOUL: the is-ancestor test with the release branch, no {{" "rq has '$OUT_REL' \"\$RQ_ISA_OUT\" && nocurly '$OUT_REL'"
# Scenario: the is-ancestor test from the rendered SOUL.
rq grab "$OUT_REL" "git $RQ_MB --is-ancestor \\S+ <H>" > "$RQ/ac7.cmd" 2> /dev/null || true
isa() { # isa H: exit code of the rendered test in $G
  [ -s "$RQ/ac7.cmd" ] || { echo none; return; }
  local rc=0; (cd "$G" && bash -c "$(sed "s/<H>/$1/" "$RQ/ac7.cmd")") > /dev/null 2>&1 || rc=$?; echo "$rc"
}
ac7_behind=x; ac7_merged=x; ac7_conf=x
{ rq_repo ac7; topic1; main_move 'echo b2 > b.txt'
  ac7_behind="$(isa "$(head_of topic)")"; merge_main; ac7_merged="$(isa "$(head_of topic)")"; } || true
{ rq_repo ac7c; topic1; main_move "sed -i '15s/.*/main15/' a.txt"
  ac7_conf="$(isa "$(head_of topic)")"; } || true
check "#77 AC7 — scenario: the rendered is-ancestor test exits 1 on a head behind main (no conflict) and 0 once main is merged" \
  "[ '$ac7_behind' = 1 ] && [ '$ac7_merged' = 0 ]"
check "#77 AC7 — scenario: the rendered is-ancestor test exits 1 on a head behind main with a conflicting change" "[ '$ac7_conf' = 1 ]"

# =============================================================================================
# AC8: merging: covered, up to date, CI green
# =============================================================================================
check "#77 AC8 — release SOUL: CI must be green, read with cr-checks <pr>; red or pending escalates as 'none: CI not green'" \
  "rq has '$SRC_REL' 'python3 {{squad_home}}/forge.py cr-checks -R {{repo}} <pr>' 'none: CI not green'"
check "#77 AC8 — release SOUL: cr-merge as today, and a refused cr-merge escalates with 'none: PR not mergeable'" \
  "rq has '$SRC_REL' 'python3 {{squad_home}}/forge.py cr-merge -R {{repo}} <pr> --method {{merge}}' 'none: PR not mergeable'"
check "#77 AC8 — release SOUL: release never merges a head that is not covered" "rq sent '$SRC_REL' '\\bnever\\b' 'merge' 'covered'"
check "#77 AC8 — release SOUL: release never merges on a CI that is not green" "rq sent '$SRC_REL' '\\bnever\\b' 'merge' 'CI' 'not green'"
check "#77 AC8 — release SOUL still holds '**What I don't do:** merge without \`human:go\`'" "rq has '$SRC_REL' '**What I don'\"'\"'t do:** merge without \`human:go\`'"
check "#77 AC8 — rendered release SOUL: cr-checks, none: CI not green, none: PR not mergeable, no {{" \
  "rq has '$OUT_REL' \"\$(rq_sub 'python3 {{squad_home}}/forge.py cr-checks -R {{repo}} <pr>')\" 'none: CI not green' 'none: PR not mergeable' && nocurly '$OUT_REL'"

# =============================================================================================
# AC9: the release marker is not a hand-off
# =============================================================================================
rq grab "$SRC_REL" '<!-- factory:release-update main=[^\n]*?-->' > "$RQ/ac9.marker" 2> /dev/null || true
check "#77 AC9 — the release SOUL's <!-- factory:release-update main= marker never starts with <!-- factory:update main=" \
  "[ -s '$RQ/ac9.marker' ] && case \"\$(cat '$RQ/ac9.marker')\" in '<!-- factory:update main='*) false ;; *) true ;; esac"
for r in dev tests; do
  f="$KIT/squad/bots/$r/SOUL.md"
  check "#77 AC9 — $r SOUL still holds <!-- factory:update main= with handoff= and the limit of 2 hand-offs" \
    "rq has '$f' '<!-- factory:update main=<M> from=<U0> handoff=<k> -->' 'When 2 trusted markers with \`main=<M>\` are already on the issue' 'make no hand-off 3'"
done

# =============================================================================================
# AC10: dev's entry from release
# =============================================================================================
rq para "$SRC_DEV" "$RQ_UPD_H" > "$RQ/ac10.md"
check "#77 AC10 — dev SOUL: a paragraph names '### 🚀 release — Update from main before release' and goes on with factory:in-review" \
  "rq has '$RQ/ac10.md' \"\$RQ_UPD_H\" 'factory:in-review'"
check "#77 AC10 — dev SOUL: in that paragraph, no review fixes, step 2's update runs, code changes only if a test fails" \
  "rq hasi '$RQ/ac10.md' 'no review fixes' 'step 2' && rq sent '$RQ/ac10.md' 'test' 'fail'"

# =============================================================================================
# AC11: the mechanical comparison
# =============================================================================================
cat > "$RQ/fp.expected" <<'SH'
fp() { git diff --no-ext-diff --no-textconv --no-color --no-renames --binary --full-index -U3 "$1" "$2" -- ":(literal)$3" | sed -E -e '/^index /d' -e 's/^@@ -[0-9]+(,[0-9]+)? \+[0-9]+(,[0-9]+)? @@.*$/@@/' | sha256sum | cut -c1-64; }
B=$(git @MB@ <A> origin/{{release_branch}}); N=$(git @MB@ <H> origin/{{release_branch}})
{ git diff --name-only --no-renames "$B" <A>; git diff --name-only --no-renames "$N" <H>; } | LC_ALL=C sort -u | while IFS= read -r f; do
  a=-; git diff --quiet --no-renames "$B" <A> -- ":(literal)$f" || a=$(fp "$B" <A> "$f")
  h=-; git diff --quiet --no-renames "$N" <H> -- ":(literal)$f" || h=$(fp "$N" <H> "$f")
  printf '%s %s %s\n' "$a" "$h" "$f"
done
SH
sed -i "s/@MB@/$RQ_MB/g" "$RQ/fp.expected"
rq fpblock "$SRC_REV" > "$RQ/fp.src"
check "#77 AC11 — review SOUL holds the sh block of criterion 11, line for line" "cmp -s '$RQ/fp.src' '$RQ/fp.expected'"
check "#77 AC11 — rendered review SOUL: the block with the release branch, no {{" \
  "[ -s '$RQ/fp.sh' ] && grep -qF '<H> $RQ_OM)' '$RQ/fp.sh' && nocurly '$OUT_REV'"
check "#77 AC11 — review SOUL: the block runs in a worker on the topic's branch after git fetch origin, changing and pushing nothing" \
  "rq sent '$SRC_REV' 'worker' 'git fetch origin' && rq hasi '$SRC_REV' 'Release Go check'"
# (a) main changes lines far from the topic's, shifts them, changes other files
{ rq_repo a; topic1; A="$(head_of topic)"
  main_move "sed -i -e '5s/.*/main5/' -e '28s/.*/main28/' a.txt && sed -i '1i top1\\ntop2' a.txt && echo b2 > b.txt"
  merge_main; fp a "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (a) main changes lines more than 3 away, shifts the topic's, changes other files: every line equal" \
  "res_is a same && fl a a.txt 'eq a h' && fl a c.txt 'eq a h'"
# (b) the same line changed by main and the topic, resolved in the merge
{ rq_repo b; topic1; A="$(head_of topic)"
  main_move "sed -i '15s/.*/main15/' a.txt"
  merge_main || { rg show HEAD:a.txt > "$G/a.txt"; setl a.txt 15 topic15main15; rg add -A; rg commit -q --no-edit; }
  fp b "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (b) main and the topic change the same line, resolved in the merge: that file differs, the others equal" \
  "res_is b 'differs a.txt' && fl b c.txt 'eq a h'"
# (c) one more topic commit after the update
{ rq_repo c; topic1; A="$(head_of topic)"; main_move 'echo b2 > b.txt'; merge_main
  setl c.txt 5 later; commit later; fp c "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (c) one more topic commit after the update changes a file: that file differs" "res_is c 'differs c.txt' && fl c a.txt 'eq a h'"
# (d) whitespace-only change to a topic line
{ rq_repo d; topic1; A="$(head_of topic)"; setl a.txt 15 'topic15 '; commit ws; fp d "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (d) a whitespace-only change to a topic line: differs" "res_is d 'differs a.txt'"
# (e) a mode change after the Go
{ rq_repo e; topic1; A="$(head_of topic)"; chmod +x "$G/c.txt"; commit mode; fp e "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (e) a mode change (chmod +x) the topic adds after the Go: differs" "res_is e 'differs c.txt'"
# (f) a file the topic deletes, untouched by main
{ rq_repo f; setl a.txt 15 topic15; rm "$G/d.txt"; commit T1; A="$(head_of topic)"; main_move 'echo b2 > b.txt'; merge_main
  fp f "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (f) a file the topic deletes, untouched by main: equal" "res_is f same && fl f d.txt 'eq a h'"
# (g) a binary file the topic adds, untouched by main
{ rq_repo g; topic1; printf '\000\001\002bin\377' > "$G/bin.dat"; commit bin; A="$(head_of topic)"; main_move 'echo b2 > b.txt'; merge_main
  fp g "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (g) a binary file the topic adds, untouched by main: equal" "res_is g same && fl g bin.dat 'eq a h'"
# (h) a path with a space and a *: one line, read literally
{ rq_repo h; topic1; echo star > "$G/x *y.txt"; echo zy > "$G/x zy.txt"; commit paths; A="$(head_of topic)"
  main_move 'echo b2 > b.txt'; merge_main; echo zy2 > "$G/x zy.txt"; commit zy; fp h "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (h) a path with a space and a *: one line, read literally (equal), the file its glob would match differs" \
  "fl h 'x *y.txt' 'eq a h' && fl h 'x zy.txt' 'ne a h' && res_is h 'differs x zy.txt'"
# (i) H equal to A, main unmoved
{ rq_repo i; topic1; A="$(head_of topic)"; fp i "$A" "$A"; } || true
check "#77 AC11 — (i) <H> equal to <A> with main unmoved: every line equal" "res_is i same && fl i a.txt 'eq a h'"
# (j) a rename by the topic
{ rq_repo j; topic1; rg mv r.txt r2.txt; commit rename; A="$(head_of topic)"; main_move 'echo b2 > b.txt'; merge_main
  fp j "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (j) a rename by the topic is two lines (deleted, added), equal when only main came in" \
  "res_is j same && fl j r.txt 'eq a h' && fl j r2.txt 'eq a h'"
# (k) A not an ancestor of H
{ rq_repo k; topic1; A="$(head_of topic)"
  K="$(rg commit-tree "$(rg rev-parse "$A^{tree}")" -p "$(rg rev-parse "$A^")" -m 'same tree, another commit')"
  fp k "$A" "$K"; } || true
check "#77 AC11 — (k) <A> not an ancestor of <H>: differs, whatever the lines say" \
  "[ -s '$RQ/x/k.fp' ] && ! grep -qv '^\\([0-9a-f]*\\) \\1 ' '$RQ/x/k.fp' && grep -q '^differs' '$RQ/x/k.res'"
# (l) the same added line moved elsewhere in the same file by a later topic commit
{ rq_repo l; sed -i '10a NEW' "$G/a.txt"; commit add-new; A="$(head_of topic)"
  sed -i '11d' "$G/a.txt"; sed -i '22a NEW' "$G/a.txt"; commit move-new; fp l "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (l) the same added line moved elsewhere in the same file by a later topic commit: that file differs" "res_is l 'differs a.txt'"
# (m) main changes a line within 3 lines of a topic line
{ rq_repo m; topic1; A="$(head_of topic)"; main_move "sed -i '17s/.*/main17/' a.txt"; merge_main
  fp m "$A" "$(head_of topic)"; } || true
check "#77 AC11 — (m) main changes a line within 3 lines of a topic line: that file differs" \
  "rg $RQ_MB --is-ancestor $RQ_M topic && res_is m 'differs a.txt' && fl m c.txt 'eq a h'"

# =============================================================================================
# AC12: review records the check on the PR
# =============================================================================================
rq para "$SRC_REV" '**Release Go check:**' > "$RQ/ac12.md"
check "#77 AC12 — review SOUL: the four numbered checks keep their titles and order" \
  "grep -nE '^[1-4]\\. \\*\\*' '$SRC_REV' | cut -d: -f2- | cut -d'*' -f3 | tr '\\n' '|' | grep -qx 'Spec compliance|Test integrity|Security|Quality|'"
check "#77 AC12 — review SOUL: a paragraph starting '**Release Go check:**' after the four numbered checks" \
  "a=\$(grep -n '^4\\. \\*\\*Quality\\*\\*' '$SRC_REV' | cut -d: -f1) && b=\$(grep -n '^\\*\\*Release Go check:\\*\\*' '$SRC_REV' | head -1 | cut -d: -f1) && [ -n \"\$b\" ] && [ \"\$b\" -gt \"\$a\" ]"
check "#77 AC12 — review SOUL: the PR comment heading, its table header and the factory:release-check marker" \
  "rq has '$SRC_REV' '### 🔍 review — Release Go check' '| File | Approved | Now | Same |' '<!-- factory:release-check approved=<A> base=<B> head=<H> main=<N> result=<same|differs> -->'"
check "#77 AC12 — review SOUL: the **Approved:**/**Now:** and **Result:** lines of the comment" \
  "rq has '$SRC_REV' '**Approved:** \`<A>\` (on \`main\` at \`<B>\`)' '**Now:** \`<H>\` (on \`main\` at \`<N>\`)' '**Result:** only \`main\` came in'"
check "#77 AC12 — review SOUL: the check never changes the verdict, and is posted before it" \
  "rq sent '$SRC_REV' 'never' 'verdict' && rq hasi '$RQ/ac12.md' 'before'"
check "#77 AC12 — review check 2 still names the frozen-copy rule and issue #30 (#37 checks)" \
  "rq has '$SRC_REV' 'It must compare with a frozen copy kept in \`{{tests}}fixtures/\` instead, as https://github.com/yoanbernabeu/agentic-squad/issues/30 does.'"

# =============================================================================================
# AC13: the gatekeeper keeps the Go only on a proof for the current head
# =============================================================================================
check "#77 AC13 — gatekeeper SOUL still holds 'then **always** the \`release\` rule → escalate', word for word" "rq has '$SRC_GK' \"\$RQ_ALWAYS\""
check "#77 AC13 — gatekeeper SOUL: right after it, the 'Go holds' exception" "rq after '$SRC_GK' \"\$RQ_ALWAYS\" 'Go holds'"
check "#77 AC13 — gatekeeper SOUL: no trusted factory:release-go marker → escalate under release as today" \
  "rq sent '$SRC_GK' '=factory:release-go' 'no trusted|holds no'"
check "#77 AC13 — gatekeeper SOUL: the Go holds on a factory:release-check with approved=<A>, head=<H>, result=same, and cr-checks exit 0" \
  "rq has '$SRC_GK' 'approved=<A>' 'head=<H>' 'result=same' && rq sent '$SRC_GK' 'cr-checks' 'exits? 0'"
check "#77 AC13 — gatekeeper SOUL: 'Release Go holds' comment, its sentence, the factory:release-holds marker and the issue-labels command" \
  "rq has '$SRC_GK' '### 🛡️ gatekeeper — Release Go holds' \"\$RQ_HOLDS_SENT\" '<!-- factory:release-holds approved=<A> head=<H> -->' \"\$RQ_HOLDCMD\""
check "#77 AC13 — gatekeeper SOUL: otherwise the Question with its placeholders" "rq has '$SRC_GK' \"\$RQ_QUESTION\""
check "#77 AC13 — gatekeeper SOUL: the four reasons" \
  "rq has '$SRC_GK' 'the topic'\"'\"'s own changes differ in <files>' 'no release Go check names this commit' 'the approved commit is not in the branch history' 'CI is not green'"
check "#77 AC13 — gatekeeper SOUL: the If human:go and If human:no-go texts" \
  "rq has '$SRC_GK' 'the Go is recorded on \`<H>\` and the topic goes to release' 'the topic and its PR are closed as not planned'"
check "#77 AC13 — rendered gatekeeper SOUL: the holds command and the Question, no {{" \
  "rq has '$OUT_GK' \"\$(rq_sub \"\$RQ_HOLDCMD\")\" \"\$RQ_QUESTION\" && nocurly '$OUT_GK'"

# =============================================================================================
# AC14: a re-frozen fixture alone needs a new Go
# =============================================================================================
check "#77 AC14 — review SOUL: the Release Go check paragraph says a re-frozen fixture is part of the topic's own diff (a new Go)" \
  "rq hasi '$RQ/ac12.md' 're-frozen' 'fixture' && rq hasi '$RQ/ac12.md' 'Go'"
{ rq_repo r14; cp "$G/src/b.sh" "$G/tests/fixtures/f.txt"; echo 'echo a2' > "$G/src/a.sh"; commit topic; A="$(head_of topic)"
  main_move "printf 'echo b\\necho b2\\nexit 0\\n' > src/b.sh"; merge_main
  cp "$G/src/b.sh" "$G/tests/fixtures/f.txt"; commit refreeze; fp r14 "$A" "$(head_of topic)"; } || true
check "#77 AC14 — scenario: a fixture re-frozen after the merge of main differs, every other file equal" \
  "res_is r14 'differs tests/fixtures/f.txt' && fl r14 src/a.sh 'eq a h' && ! rq fpline '$RQ/x/r14.fp' src/b.sh"

# =============================================================================================
# AC15: a new Go re-records the commit and takes its turn
# =============================================================================================
rq_case ac15 base; st "$RQ/c/ac15" go 80 10:30:00 80b; rq_q ac15 q
check "#77 AC15 — a second marker on #80 at 10:30:00Z: the queue prints #78, #81, #87, then #80 with its new head" \
  "rc_is ac15 q 0 && out_is ac15 q \"\$L78\" \"\$L81\" \"\$L87\" \"\$(L 80 10:30:00Z 80b $RTR)\""
check "#77 AC15 — gatekeeper SOUL: on a Go to a criterion-13 escalation, the relay records a new factory:release-go head=<H>" \
  "rq has '$SRC_GK' 'the Go is recorded on \`<H>\`' '<!-- factory:release-go head='"

# =============================================================================================
# AC16: a topic waiting for a human leaves the queue and comes back at its Go time
# =============================================================================================
rq_case ac16 base; st "$RQ/c/ac16" label 80 add "$NH"; rq_q ac16 nh
st "$RQ/c/ac16" label 80 remove "$NH"; rq_q ac16 back
check "#77 AC16 — #80 with factory:needs-human: the first line is #78" "rc_is ac16 nh 0 && head -1 '$RQ/c/ac16/nh.out' | grep -qxF \"\$L78\""
check "#77 AC16 — the label removed, no new marker: #80 first again, with its earlier Go time" \
  "rc_is ac16 back 0 && head -1 '$RQ/c/ac16/back.out' | grep -qxF \"\$L80\""
check "#77 AC16 — the release SOUL's queue command leaves out factory:needs-human (--without)" \
  "rq has '$RQ/one.src.md' '--without factory:needs-human,factory:blocked'"

# =============================================================================================
# AC17: a topic whose update fails twice
# =============================================================================================
for r in dev tests; do
  check "#77 AC17 — $r SOUL: the 'After 2 hand-offs' paragraph of #60 is unchanged (frozen copy)" \
    "awk '/^\\*\\*After 2 hand-offs\\.\\*\\*/{on=1} on && /^\\*\\*Conflicts in specs or a protected path\\.\\*\\*/{exit} on' '$KIT/squad/bots/$r/SOUL.md' | cmp -s - '$RQ_FX/$r.after-2-hand-offs.md'"
done
check "#77 AC17 — dev and tests SOULs keep the rule 'none: update from main not finished after 2 hand-offs'" \
  "rq has '$SRC_DEV' 'none: update from main not finished after 2 hand-offs' && rq has '$SRC_TST' 'none: update from main not finished after 2 hand-offs'"

# =============================================================================================
# AC18: red CI after the update
# =============================================================================================
check "#77 AC18 — release SOUL says it never merges on a CI that is not green" "rq sent '$SRC_REL' '\\bnever\\b' 'merge' 'not green'"
check "#77 AC18 — gatekeeper SOUL says it never keeps the Go on a CI that is not green" "rq sent '$SRC_GK' '\\bnever\\b' 'Go' 'not green'"
check "#77 AC18 — dev SOUL: step 3 (dev-attempts) applies as today" "rq has '$SRC_DEV' 'Escalate (rule \`dev-attempts\`)'"

# =============================================================================================
# AC19: the same on GitHub and GitLab
# =============================================================================================
check "#77 AC19 — the GitLab render succeeds" "[ -f '$RQ_GL/bots/release/SOUL.md' ]"
for r in release gatekeeper review dev; do
  check "#77 AC19 — $r SOUL: no line calls gh, glab or the forge API directly" \
    "! grep -nE '(^|[[:space:]\`(;|&])(gh|glab) (api|issue|pr|release|run|label|repo|auth)\\b|api\\.github\\.com|/api/v4/' '$KIT/squad/bots/$r/SOUL.md'"
  check "#77 AC19 — GitLab render of $r SOUL: 'merge request' in the forge terms, no {{" \
    "rq has '$RQ_GL/bots/$r/SOUL.md' 'merge request' && nocurly '$RQ_GL/bots/$r/SOUL.md'"
done
RQ_GLH="$RQ_GL"
glsub() { local s="$1"; s="${s//\{\{squad_home\}\}/$RQ_GLH}"; s="${s//\{\{repo\}\}/grp/sub/proj}"; s="${s//\{\{release_branch\}\}/main}"; printf '%s' "$s"; }
check "#77 AC19 — GitLab render: release holds the queue command, the claim command and the update-back command" \
  "rq has '$RQ_GL/bots/release/SOUL.md' \"\$(glsub \"\$RQ_QCMD\")\" \"\$(glsub \"\$RQ_CLAIM\")\" \"\$(glsub \"\$RQ_BACK\")\""
check "#77 AC19 — GitLab render: gatekeeper holds the ls-remote read and the holds command" \
  "rq has '$RQ_GL/bots/gatekeeper/SOUL.md' 'ls-remote origin refs/heads/<branch>' \"\$(glsub \"\$RQ_HOLDCMD\")\""
check "#77 AC19 — GitLab render: review holds the block and the Release Go check comment" \
  "[ \"\$(rq fpblock '$RQ_GL/bots/review/SOUL.md')\" = \"\$(cat '$RQ/fp.sh')\" ] && [ -s '$RQ/fp.sh' ] && rq has '$RQ_GL/bots/review/SOUL.md' '### 🔍 review — Release Go check'"
check "#77 AC19 — GitLab render: dev holds the entry from release" "rq has '$RQ_GL/bots/dev/SOUL.md' \"\$RQ_UPD_H\""

# =============================================================================================
# AC20: FLOW and docs
# =============================================================================================
rq lastrule "$KIT/squad/FLOW.md" > "$RQ/rule8.md"; rq lastrule "$RQ_OUT/FLOW.md" > "$RQ/rule8.out.md"
check "#77 AC20 — FLOW 'The rules of the game' ends with a rule numbered 8" "grep -q '^8\\. ' '$RQ/rule8.md'"
check "#77 AC20 — rule 8: one topic at a time in the order of the owner's Go" "rq sent '$RQ/rule8.md' 'one' 'order' 'Go'"
check "#77 AC20 — rule 8: a topic behind {{release_branch}} goes back to dev for the update instead of to the owner" \
  "rq hasi '$RQ/rule8.md' '{{release_branch}}' && rq sent '$RQ/rule8.md' 'behind' 'dev'"
check "#77 AC20 — rule 8: the Go holds only on review's recorded check and green CI, otherwise the owner is asked again, naming what differs" \
  "rq sent '$RQ/rule8.md' 'Go' 'review' && rq hasi '$RQ/rule8.md' 'CI' 'green' 'differ'"
check "#77 AC20 — rendered FLOW: rule 8 with main, no {{" "grep -q '^8\\. ' '$RQ/rule8.out.md' && grep -q 'main' '$RQ/rule8.out.md' && ! grep -qF '{{' '$RQ_OUT/FLOW.md'"
for d in release gatekeeper review dev; do rq sec "$KIT/docs/bots/$d.md" '## What it does' > "$RQ/doc.$d.md"; done
check "#77 AC20 — docs/bots/release.md 'What it does': one release at a time in the order of the Go, a branch behind main goes back to dev" \
  "rq hasi '$RQ/doc.release.md' 'order' 'Go' 'main' 'dev'"
check "#77 AC20 — docs/bots/gatekeeper.md 'What it does': records the Go, keeps it only when review's check shows only main came in" \
  "rq hasi '$RQ/doc.gatekeeper.md' 'Go' 'review' 'main' 'holds'"
check "#77 AC20 — docs/bots/review.md 'What it does': the Release Go check" "rq hasi '$RQ/doc.review.md' 'Release Go check'"
check "#77 AC20 — docs/bots/dev.md 'What it does': the update from main asked by release" "rq hasi '$RQ/doc.dev.md' 'release' 'main'"
rq line "$KIT/docs/bots/release.md" '- **Asks you:**' > "$RQ/asks.release.md" 2>/dev/null || true
check "#77 AC20 — docs/bots/release.md 'Asks you' no longer says 'when the PR is not ready to merge' for a branch only behind main" \
  "[ -s '$RQ/asks.release.md' ] && rq lacks '$RQ/asks.release.md' 'when the PR is not ready to merge,'"
rq line "$KIT/docs/bots/gatekeeper.md" '- **Asks you:**' > "$RQ/asks.gatekeeper.md" 2>/dev/null || true
check "#77 AC20 — docs/bots/gatekeeper.md 'Asks you': 'before a release, and again when the topic's own changes differ from the ones you approved'" \
  "rq has '$RQ/asks.gatekeeper.md' 'before a release, and again when the topic'\"'\"'s own changes differ from the ones you approved' && rq lacks '$RQ/asks.gatekeeper.md' 'always before a release'"
check "#77 AC20 — docs/bots/dev.md keeps the #60 AC15 phrases (merges main in its lane, hands the topic to tests)" \
  "rq hasi '$RQ/doc.dev.md' main merge hand tests"

# =============================================================================================
# AC21: what does not change
# =============================================================================================
check "#77 AC21 — squad/labels.yaml gains no label: the rendered labels.yaml is the frozen one of render.before-54" \
  "cmp -s '$RQ_OUT/labels.yaml' '$KIT/tests/fixtures/render.before-54/labels.yaml'"
# The two templates/.factory/ lines of untouched.sha256 were refreshed by a later change (a model per
# role and fewer escalations by default), and so were templates/.factory/project.yaml and the two
# .factory/ lines (default model claude-opus-5-6, this repo on the new defaults): #77 itself still
# changes none of these files.
check "#77 AC21 — the policies, .github/, .factory/, templates/.factory/ and factory-guard are untouched (frozen hashes)" \
  "(cd '$KIT' && sha256sum --quiet -c '$RQ_FX/untouched.sha256')"
check "#77 AC21 — the guard workflow and its template are still identical" "cmp -s '$KIT/.github/workflows/factory-guard.yml' '$KIT/templates/.github/workflows/factory-guard.yml'"
check "#77 AC21 — no git command of the release, gatekeeper, review and dev SOULs or FLOW rebases, squashes or force-pushes" \
  "rq codecmd '$SRC_REL' '$SRC_GK' '$SRC_REV' '$SRC_DEV' '$KIT/squad/FLOW.md'"
bash "$KIT/tests/guardrails.sh" > "$RQ/guardrails.out" 2>&1 && echo 0 > "$RQ/guardrails.rc" || echo $? > "$RQ/guardrails.rc"
check "#77 AC21 — tests/guardrails.sh passes, unchanged" "[ \"\$(cat '$RQ/guardrails.rc')\" = 0 ]"

# =============================================================================================
# AC22: the new tests pass the #37 scan as it is
# =============================================================================================
RQ_PAT="$(sed -n "s/^NPS_PAT='\\(.*\\)'\$/\\1/p" "$KIT/tests/no_past_state.sh")"
RQ_SELF="$KIT/tests/release_queue.sh"
check "#77 AC22 — tests/release_queue.sh: no code line matches the #37 scan pattern" \
  "[ -n \"\$RQ_PAT\" ] && ! grep -vE '^[[:space:]]*#' '$RQ_SELF' | grep -qE -- \"\$RQ_PAT\""
RQ_K='$KIT'; RQ_KD="git -C \"$RQ_K\""; RQ_KS="git -C '$RQ_K'"; RQ_KB="git -C $RQ_K"
check "#77 AC22 — tests/release_queue.sh: no line runs git on the kit" \
  "! grep -vE '^[[:space:]]*#' '$RQ_SELF' | grep -qF -e \"\$RQ_KD\" -e \"\$RQ_KS\" -e \"\$RQ_KB\""
check "#77 AC22 — tests/no_past_state.sh is unchanged (frozen hash)" "(cd '$KIT' && grep ' tests/no_past_state.sh\$' '$RQ_FX/untouched.sha256' | sha256sum --quiet -c -)"
