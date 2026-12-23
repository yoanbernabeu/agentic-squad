# Acceptance tests for #76 (install a squad on a GitLab project), sourced by tests/test.sh.
# Uses KIT, TMP, check, ok, ko and none_failed_before_section from tests/test.sh. Spec:
# specs/76-gitlab-install.md; "ACn" is its criterion n.
#
# Offline: fakes first in PATH for uname, curl, glab, git and id; HOME a fresh temporary
# directory. "Before this change" is only the frozen copies in tests/fixtures/
# (github-install.before-76.sha256, skill.before-76.md, project.template.before-76.yaml,
# update.before-76.sh), never the kit's git history. The fake token is built from two pieces, so
# that this file never holds it whole. Every temporary file lives under $TMP.

echo "Install on GitLab (#76)"
GI="$(mktemp -d "$TMP/gitlab-install.XXXXXX")"
GI_FX="$KIT/tests/fixtures"
GI_INS="$KIT/install/glab-install.sh"
GI_LGN="$KIT/install/glab-login.sh"
GI_SKILL="$KIT/.claude/skills/install-squad/SKILL.md"
GI_TPL="$KIT/templates/.factory/project.yaml"
GI_TOK="tok_""SECRET_76"
GI_REAL_GIT="$(command -v git)"
GI_REAL_UNAME="$(command -v uname)"
GI_EXPECT='expected https://<host>[:<port>][/<path>]'

# --- Helpers ----------------------------------------------------------------------------------
cat > "$GI/gi.py" <<'PY'
import json, os, re, sys

def text(p):
    try:
        return open(p, encoding="utf-8").read()
    except (FileNotFoundError, IsADirectoryError, UnicodeDecodeError):
        return ""

def paras(t):
    return re.split(r"\n[ \t]*\n", t)

mode, args = sys.argv[1], sys.argv[2:]

if mode == "sec":
    # sec FILE START: from the first line that starts with START (a markdown heading) to the
    # next heading of the same or a higher level.
    lines = text(args[0]).split("\n")
    level = len(args[1]) - len(args[1].lstrip("#"))
    out, on = [], False
    for l in lines:
        if not on:
            if l.startswith(args[1]):
                on = True
                out.append(l)
            continue
        m = re.match(r"^(#+) ", l)
        if m and len(m.group(1)) <= level:
            break
        out.append(l)
    print("\n".join(out))
    sys.exit(0 if on else 1)

if mode == "bold":
    # bold FILE START: from the line that starts with START to the next line starting with **
    # or a heading.
    out, on = [], False
    for l in text(args[0]).split("\n"):
        if not on:
            if l.startswith(args[1]):
                on = True
                out.append(l)
            continue
        if l.startswith("**") or l.startswith("#"):
            break
        out.append(l)
    print("\n".join(out))
    sys.exit(0 if on else 1)

if mode in ("para", "parai"):
    # para[i] FILE REGEX...: one paragraph (blank-line separated) matches every regex.
    # A regex written !REGEX must not match it.
    f = re.I if mode == "parai" else 0
    def ok(p):
        for r in args[1:]:
            if r.startswith("!"):
                if re.search(r[1:], p, f):
                    return False
            elif not re.search(r, p, f):
                return False
        return True
    sys.exit(0 if any(ok(p) for p in paras(text(args[0]))) else 1)

if mode in ("line", "linei"):
    # line[i] FILE SUBSTRING...: one line holds every substring.
    lo = (lambda s: s.lower()) if mode == "linei" else (lambda s: s)
    sys.exit(0 if any(all(lo(s) in lo(l) for s in args[1:]) for l in text(args[0]).split("\n")) else 1)

if mode == "start":
    # start FILE PREFIX SUBSTRING...: one line starts with PREFIX and holds every substring.
    sys.exit(0 if any(l.startswith(args[1]) and all(s in l for s in args[2:]) for l in text(args[0]).split("\n")) else 1)

if mode == "order":
    # order FILE S1 S2...: each string is found, the first finds of each in this order.
    t, pos = text(args[0]), -1
    for s in args[1:]:
        i = t.find(s, pos + 1)
        if i < 0:
            sys.exit(1)
        pos = i
    sys.exit(0)

if mode == "subseq":
    # subseq FROZEN NEW: every line of FROZEN but its front matter description: line is a line of
    # NEW, in the same order.
    fz = [l for l in text(args[0]).split("\n") if not l.startswith("description:")]
    nw = text(args[1]).split("\n")
    i = 0
    for l in nw:
        if i < len(fz) and l == fz[i]:
            i += 1
    sys.exit(0 if fz and i == len(fz) else 1)

if mode == "yamleq":
    import yaml
    a = yaml.safe_load(open(args[0], encoding="utf-8"))
    b = yaml.safe_load(open(args[1], encoding="utf-8"))
    # Known later difference: the template sets roles (a model per role by default), which
    # #76 did not change; the rest of the template is compared.
    if isinstance(b, dict) and "roles" in b and "roles" not in (a or {}):
        b = {k: v for k, v in b.items() if k != "roles"}
    # Known later difference: the template's default model became claude-opus-5-6.
    if isinstance(a, dict) and isinstance(b, dict) and a.get("model") == "claude-opus-5-5" and b.get("model") == "claude-opus-5-6":
        b = dict(b, model=a["model"])
    sys.exit(0 if a == b and isinstance(a, dict) else 1)

if mode == "urlok":
    # urlok KIT VALUE: forge.py's gitlab_url_ok accepts VALUE with its trailing / removed.
    sys.dont_write_bytecode = True
    sys.path.insert(0, os.path.join(args[0], "squad"))
    from forge import gitlab_url_ok
    sys.exit(0 if gitlab_url_ok(args[1].rstrip("/")) else 1)

if mode == "json":
    # json FILE JSON: the file holds this JSON value.
    try:
        sys.exit(0 if json.load(open(args[0])) == json.loads(args[1]) else 1)
    except Exception:
        sys.exit(1)

if mode == "pty":
    # pty OUTDIR TOKEN CWD CMD...: runs CMD on a terminal; types TOKEN and Enter once the terminal
    # stops echoing (read -s), or after 3 s. Writes OUTDIR/all (everything shown), OUTDIR/rc.
    import pty, select, signal, termios, time
    outdir, tok, cwd, cmd = args[0], args[1].encode(), args[2], args[3:]
    pid, fd = pty.fork()
    if pid == 0:
        os.chdir(cwd)
        os.execvp(cmd[0], cmd)
    buf, sent, t0 = b"", False, time.time()
    while True:
        if not sent:
            try:
                echo = termios.tcgetattr(fd)[3] & termios.ECHO
            except termios.error:
                echo = True
            if not echo or time.time() - t0 > 3:
                try:
                    os.write(fd, tok + b"\n")
                except OSError:
                    pass
                sent = True
        r, _, _ = select.select([fd], [], [], 0.02)
        if r:
            try:
                data = os.read(fd, 4096)
            except OSError:
                break
            if not data:
                break
            buf += data
        if time.time() - t0 > 20:
            os.kill(pid, signal.SIGKILL)
            break
    _, st = os.waitpid(pid, 0)
    open(os.path.join(outdir, "all"), "wb").write(buf)
    open(os.path.join(outdir, "rc"), "w").write(str(os.waitstatus_to_exitcode(st)) + "\n")
    sys.exit(0)

sys.exit(2)
PY
gi() { python3 -B "$GI/gi.py" "$@"; }

# =================================================================================
# GitHub stays as it is (AC1-AC6)
# =================================================================================
sed -n '/^T_SECTIONS="/,/"$/p' "$KIT/tests/test.sh" | tr -d '"' | sed 's/^T_SECTIONS=//' | tr -s ' \n' '  ' > "$GI/sections.txt"
sed -n '/^T_GROUPS=(/,/^)/p' "$KIT/tests/test.sh" > "$GI/groups.txt"
check "AC1 — T_SECTIONS of tests/test.sh lists gitlab_install" "grep -qE '(^| )gitlab_install( |\$)' '$GI/sections.txt'"
check "AC1 — a T_GROUPS group runs gitlab_install (not muted)" "grep -qE '[\" ]gitlab_install[\" ]' '$GI/groups.txt'"
none_failed_before_section "AC1 — every check printed before this section still passes"

GI_GH_FILES='install/bootstrap.sh
install/gh-login.sh
templates/.github/ISSUE_TEMPLATE/feedback.yml
templates/.github/ISSUE_TEMPLATE/new-topic.yml
templates/.github/workflows/factory-guard.yml'
check "AC2 — github-install.before-76.sha256 holds the five GitHub install files, in order" \
  "[ \"\$(sed -E 's/^[0-9a-f]{64}  //' '$GI_FX/github-install.before-76.sha256')\" = \"\$GI_GH_FILES\" ]"
check "AC2 — sha256sum -c --strict passes on github-install.before-76.sha256: the GitHub install files are unchanged" \
  "(cd '$KIT' && sha256sum -c --strict --quiet tests/fixtures/github-install.before-76.sha256)"

check "AC3 — install/bootstrap.sh names no glab, gitlab (any case) or install_glab" \
  "[ -s '$KIT/install/bootstrap.sh' ] && ! grep -qiE 'glab|gitlab|install_glab' '$KIT/install/bootstrap.sh'"

check "AC4 — every line of the frozen skill (but description:) is in the new skill, in the same order" \
  "gi subseq '$GI_FX/skill.before-76.md' '$GI_SKILL'"
check "AC4 — the skill still says 'Keep a checklist (a todo list) of the 9 steps'" \
  "grep -qF 'Keep a checklist (a todo list) of the 9 steps' '$GI_SKILL'"

# AC5: the renders of S1 and S2 (tests/fixtures/SNAPSHOTS.md), and forge.json.
GI_R="$GI/r5"; mkdir -p "$GI_R/s1/p" "$GI_R/s2/ld" "$GI_R/s2/home"
cp -R "$KIT/examples/la-douloureuse/.factory" "$GI_R/s1/p/"
cp -R "$KIT/templates/.factory" "$GI_R/s2/ld/"
# S2's template profile is the template without its roles block (see tests/fixtures/SNAPSHOTS.md).
sed -i.bak '/^roles:/,/^paths:/{/^roles:/d;/^  /d;}' "$GI_R/s2/ld/.factory/project.yaml"
(cd "$GI_R/s1" && python3 "$KIT/squad/render.py" --project p --out @OUT@ --clone /clone --kit /kit > /dev/null 2>&1) || true
(cd "$GI_R/s2" && HOME="$GI_R/s2/home" python3 "$KIT/squad/render.py" --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad > /dev/null 2>&1) || true
GI_GHJSON='{"type": "github", "url": "https://github.com"}'
check "AC5 — the example profile renders as before (render.before-54)" \
  "python3 '$KIT/tests/snapshot_diff.py' dir '$GI_FX/render.before-54' '$GI_R/s1/@OUT@'"
check "AC5 — the template profile renders as before (render.before-38.sha256, template)" \
  "python3 '$KIT/tests/snapshot_diff.py' sha '$GI_FX/render.before-38.sha256' template '$GI_R/s2/squad'"
check "AC5 — example: forge.json is {\"type\": \"github\", \"url\": \"https://github.com\"}" "gi json '$GI_R/s1/@OUT@/forge.json' '$GI_GHJSON'"
check "AC5 — template: forge.json is {\"type\": \"github\", \"url\": \"https://github.com\"}" "gi json '$GI_R/s2/squad/forge.json' '$GI_GHJSON'"

check "AC6 — templates/.factory/project.yaml loads (PyYAML) equal to its frozen copy: only comments change" \
  "gi yamleq '$GI_FX/project.template.before-76.yaml' '$GI_TPL'"

# =================================================================================
# Installing glab: install/glab-install.sh (AC7-AC13)
# =================================================================================
GIV="9.8.7"   # the sandbox's GLAB_VERSION
GI_URL="https://gitlab.com/gitlab-org/cli/-/releases/v$GIV/downloads/glab_${GIV}_linux"
GII="$GI/ins"; mkdir -p "$GII/arc/good/bin" "$GII/arc/nobin/bin"
sed -n '/^install_glab() {$/,/^}$/p' "$GI_INS" > "$GII/install_glab.sh" 2> /dev/null || : > "$GII/install_glab.sh"
{ echo '__main() {'; cat "$GI_INS" 2> /dev/null; printf '\n}\ndeclare -f __main\n'; } | bash > "$GII/toplevel.txt" 2> /dev/null || true
sed '/^set -euo pipefail$/,$d' "$GI_INS" > "$GII/header.txt" 2> /dev/null || : > "$GII/header.txt"
# The fixture archives: bin/glab (a small script), and one without bin/glab.
printf '#!/bin/sh\necho "fake glab %s"\n' "$GIV" > "$GII/arc/good/bin/glab"; chmod 755 "$GII/arc/good/bin/glab"
printf 'MIT\n' > "$GII/arc/good/LICENSE"
printf '#!/bin/sh\n' > "$GII/arc/nobin/bin/other"; printf 'MIT\n' > "$GII/arc/nobin/LICENSE"
(cd "$GII/arc/good" && tar -czf "$GII/good.tar.gz" bin LICENSE)
(cd "$GII/arc/nobin" && tar -czf "$GII/nobin.tar.gz" bin LICENSE)
GI_GOOD="$(sha256sum "$GII/good.tar.gz" | cut -d' ' -f1)"
GI_NOBIN="$(sha256sum "$GII/nobin.tar.gz" | cut -d' ' -f1)"
GI_OTHER="$(printf 'another archive\n' | sha256sum | cut -d' ' -f1)"
GI_OTHER2="$(printf 'a third archive\n' | sha256sum | cut -d' ' -f1)"
gi_nbox=0
# gi_ibox [nostampdir]: a fresh sandbox S with uname, curl and glab stubs first in PATH, an empty
# TMPDIR, GLAB_BIN ($GB) and GLAB_STAMP ($GS) absent (the stamp's folder too with nostampdir).
gi_ibox() {
  gi_nbox=$((gi_nbox + 1)); S="$GII/box$gi_nbox"; mkdir -p "$S/bin" "$S/tmp" "$S/usr/local/bin"
  GB="$S/usr/local/bin/glab"; GS="$S/usr/local/share/agentic-squad/glab.version"
  [ "${1:-}" = nostampdir ] || mkdir -p "$S/usr/local/share/agentic-squad"
  cat > "$S/bin/uname" <<STUB
#!/bin/sh
if [ "\$1" = -m ]; then echo "\$STUB_ARCH"; else exec "$GI_REAL_UNAME" "\$@"; fi
STUB
  cat > "$S/bin/curl" <<STUB
#!/bin/sh
{ echo CALL; for a in "\$@"; do echo "\$a"; done; } >> "$S/curl.log"
[ -n "\$STUB_CURL_FAIL" ] && exit 22
out=""; while [ \$# -gt 0 ]; do if [ "\$1" = -o ] || [ "\$1" = --output ]; then out="\$2"; shift; fi; shift; done
if [ -n "\$out" ]; then cp "\$STUB_ARCHIVE" "\$out"; else cat "\$STUB_ARCHIVE"; fi
STUB
  cat > "$S/bin/glab" <<STUB
#!/bin/sh
echo "\$*" >> "$S/pathglab.log"; echo "glab $GIV"
STUB
  chmod +x "$S/bin/uname" "$S/bin/curl" "$S/bin/glab"
}
# gi_irun ARCH SHA_AMD64 SHA_ARM64 ARCHIVE [fail]: install_glab, as tests/test.sh runs install_yq.
gi_irun() {
  if env PATH="$S/bin:$PATH" TMPDIR="$S/tmp" STUB_ARCH="$1" STUB_CURL_FAIL="${5:-}" STUB_ARCHIVE="$4" \
      A="$2" R="$3" B="$GB" ST="$GS" bash -euo pipefail -c \
      'GLAB_VERSION="'"$GIV"'"; GLAB_SHA256_AMD64="$A"; GLAB_SHA256_ARM64="$R"; GLAB_BIN="$B"; GLAB_STAMP="$ST"; . "$0"; install_glab' \
      "$GII/install_glab.sh" > "$S/out" 2> "$S/err"; then echo 0 > "$S/rc"; else echo $? > "$S/rc"; fi
}
gi_hasfn()  { grep -qx 'install_glab() {' "$GI_INS" 2> /dev/null && [ -s "$GII/install_glab.sh" ]; }
gi_rc0()    { gi_hasfn && [ "$(cat "$S/rc")" = 0 ]; }
gi_rcf()    { gi_hasfn && [ "$(cat "$S/rc")" != 0 ]; }
gi_curls()  { if [ -f "$S/curl.log" ]; then grep -cx CALL "$S/curl.log" || true; else echo 0; fi; }
gi_carg()   { grep -qxF -- "$1" "$S/curl.log"; }
gi_tmp0()   { [ -z "$(ls -A "$S/tmp")" ]; }
gi_isgood() { cmp -s "$GII/arc/good/bin/glab" "$GB" && [ "$(stat -c %a "$GB")" = 755 ]; }
gi_stamp()  { [ -f "$GS" ] && [ "$(wc -l < "$GS")" -eq 1 ] && [ "$(cat "$GS")" = "$1" ]; }
gi_noinst() { [ ! -e "$GB" ] && [ ! -e "$GS" ]; }
# gi_old: an earlier glab and stamp in place (a script that logs any run), kept to compare.
gi_old() {
  mkdir -p "$(dirname "$GS")"
  printf '#!/bin/sh\necho run >> "%s/binglab.log"\n' "$S" > "$GB"; chmod 755 "$GB"
  printf '%s\n' "${1:-1.0.0 $GI_OTHER}" > "$GS"
  touch -d '2020-01-02 03:04:05' "$GB" "$GS"
  cp -p "$GB" "$S/bin.before"; cp -p "$GS" "$S/stamp.before"
  stat -c '%a %y' "$GB" "$GS" > "$S/before.stat"
}
gi_same()   { cmp -s "$S/bin.before" "$GB" && cmp -s "$S/stamp.before" "$GS" && [ "$(stat -c '%a %y' "$GB" "$GS")" = "$(cat "$S/before.stat")" ]; }
gi_pinned() { grep -qE "^$1(\$|[[:space:]])" "$GI_INS"; }

# AC7
check "AC7 — install/glab-install.sh starts with #!/usr/bin/env bash" "[ \"\$(head -n 1 '$GI_INS')\" = '#!/usr/bin/env bash' ]"
check "AC7 — glab-install.sh has set -euo pipefail" "grep -qx 'set -euo pipefail' '$GI_INS'"
check "AC7 — GLAB_VERSION=\"X.Y.Z\" (three whole numbers) at top level" "grep -qE '^GLAB_VERSION=\"[0-9]+\\.[0-9]+\\.[0-9]+\"([[:space:]]|\$)' '$GI_INS'"
check "AC7 — GLAB_SHA256_AMD64 and GLAB_SHA256_ARM64: 64 lowercase hex each, different" \
  "[ \"\$(grep -oE '^GLAB_SHA256_(AMD|ARM)64=\"[0-9a-f]{64}\"' '$GI_INS' | cut -d'\"' -f2 | sort -u | wc -l)\" -eq 2 ] && [ \"\$(grep -cE '^GLAB_SHA256_AMD64=' '$GI_INS')\" -eq 1 ] && [ \"\$(grep -cE '^GLAB_SHA256_ARM64=' '$GI_INS')\" -eq 1 ]"
check "AC7 — GLAB_BIN=\"/usr/local/bin/glab\"" "gi_pinned 'GLAB_BIN=\"/usr/local/bin/glab\"'"
check "AC7 — GLAB_STAMP=\"/usr/local/share/agentic-squad/glab.version\"" "gi_pinned 'GLAB_STAMP=\"/usr/local/share/agentic-squad/glab.version\"'"
check "AC7 — a function from 'install_glab() {' to the next '}'" "gi_hasfn"
check "AC7 — install_glab is called once at top level, unconditionally (no || true, no ; or & after it)" \
  "gi_hasfn && [ \"\$(grep -cxE '    install_glab;?' '$GII/toplevel.txt')\" -eq 1 ] && grep -qx 'install_glab' '$GI_INS' && ! grep -qE '^[[:space:]]*install_glab[[:space:]]*(\\|\\||;|&)' '$GI_INS'"
check "AC7 — bash -n passes on install/glab-install.sh" "[ -s '$GI_INS' ] && bash -n '$GI_INS'"
check "AC7 — the header says: run as root, only for a GitLab project, after bootstrap.sh" \
  "grep -qi 'root' '$GII/header.txt' && grep -q 'GitLab' '$GII/header.txt' && grep -qi 'only' '$GII/header.txt' && grep -q 'bootstrap.sh' '$GII/header.txt'"

# AC8
gi_ibox; gi_irun x86_64 "$GI_GOOD" "$GI_OTHER" "$GII/good.tar.gz"
check "AC8 — amd64: install_glab exits 0" "gi_rc0"
check "AC8 — amd64: curl called once, with -fsSL and the amd64 release URL" \
  "gi_hasfn && [ \"\$(gi_curls)\" = 1 ] && gi_carg -fsSL && gi_carg '${GI_URL}_amd64.tar.gz'"
check "AC8 — amd64: GLAB_BIN is the archive's bin/glab, byte for byte, mode 0755" "gi_hasfn && gi_isgood"
check "AC8 — amd64: GLAB_STAMP holds exactly one line, '<version> <archive sha256>'" "gi_hasfn && gi_stamp '$GIV $GI_GOOD'"
gi_ibox nostampdir; gi_irun x86_64 "$GI_GOOD" "$GI_OTHER" "$GII/good.tar.gz"
check "AC8 — amd64: the stamp's folder is created when absent (a fresh server)" "gi_rc0 && gi_isgood && gi_stamp '$GIV $GI_GOOD'"

# AC9
gi_ibox; gi_irun aarch64 "$GI_OTHER" "$GI_GOOD" "$GII/good.tar.gz"
check "AC9 — arm64: install_glab exits 0, checked against GLAB_SHA256_ARM64" "gi_rc0 && gi_isgood && gi_stamp '$GIV $GI_GOOD'"
check "AC9 — arm64: the URL ends glab_X.Y.Z_linux_arm64.tar.gz" "gi_hasfn && [ \"\$(gi_curls)\" = 1 ] && gi_carg '${GI_URL}_arm64.tar.gz'"
gi_ibox; gi_irun aarch64 "$GI_GOOD" "$GI_OTHER" "$GII/good.tar.gz"
check "AC9 — arm64 with only the amd64 hash matching: checksum mismatch, nothing installed" "gi_rcf && grep -qF 'checksum mismatch' '$S/err' && gi_noinst"

# AC10
gi_ibox; gi_irun riscv64 "$GI_GOOD" "$GI_GOOD" "$GII/good.tar.gz"
check "AC10 — riscv64: exits non-zero, one stderr line 'Unsupported architecture: riscv64'" "gi_rcf && [ \"\$(grep -c 'Unsupported architecture: riscv64' '$S/err')\" -eq 1 ]"
check "AC10 — riscv64: no curl call, neither GLAB_BIN nor GLAB_STAMP created" "gi_rcf && [ \"\$(gi_curls)\" = 0 ] && gi_noinst"

# AC11: download failed, checksum mismatch, no bin/glab; each from nothing and over an earlier glab.
for gi_k in download checksum nobin; do
  case $gi_k in
    download) gi_msg='download failed'; gi_args=(x86_64 "$GI_GOOD" "$GI_OTHER" "$GII/good.tar.gz" fail) ;;
    checksum) gi_msg='checksum mismatch'; gi_args=(x86_64 "$GI_OTHER2" "$GI_OTHER" "$GII/good.tar.gz") ;;
    nobin) gi_msg='no bin/glab in the archive'; gi_args=(x86_64 "$GI_NOBIN" "$GI_OTHER" "$GII/nobin.tar.gz") ;;
  esac
  gi_ibox; gi_irun "${gi_args[@]}"
  check "AC11 — $gi_msg: exits non-zero, a stderr line with 'glab v$GIV:' and '$gi_msg'" "gi_rcf && [ \"\$(gi_curls)\" -ge 1 ] && gi line '$S/err' 'glab v$GIV:' '$gi_msg'"
  check "AC11 — $gi_msg: GLAB_BIN and GLAB_STAMP absent, TMPDIR left empty" "gi_rcf && gi_noinst && gi_tmp0"
  gi_ibox; gi_old; gi_irun "${gi_args[@]}"
  check "AC11 — $gi_msg: an earlier GLAB_BIN and GLAB_STAMP stay byte for byte, TMPDIR left empty" "gi_rcf && gi line '$S/err' 'glab v$GIV:' '$gi_msg' && gi_same && gi_tmp0"
done

# AC12
gi_ibox; gi_old "$GIV $GI_GOOD"; gi_irun x86_64 "$GI_GOOD" "$GI_OTHER" "$GII/good.tar.gz"
check "AC12 — re-run on amd64 with the stamp '<version> <amd64 sha256>': exit 0, no curl, no output, nothing changed" \
  "gi_rc0 && [ \"\$(gi_curls)\" = 0 ] && [ ! -s '$S/out' ] && [ ! -s '$S/err' ] && gi_same"
check "AC12 — the re-run never runs glab (not the one in PATH, not GLAB_BIN)" "gi_rc0 && [ ! -e '$S/pathglab.log' ] && [ ! -e '$S/binglab.log' ]"
gi_ibox; gi_old "$GIV $GI_OTHER2"; gi_irun aarch64 "$GI_GOOD" "$GI_OTHER2" "$GII/good.tar.gz"
check "AC12 — re-run on arm64 with the stamp '<version> <arm64 sha256>': exit 0, no curl, no output" \
  "gi_rc0 && [ \"\$(gi_curls)\" = 0 ] && [ ! -s '$S/out' ] && [ ! -s '$S/err' ] && gi_same && [ ! -e '$S/pathglab.log' ]"
gi_ibox; gi_old "9.8.6 $GI_GOOD"; gi_irun x86_64 "$GI_GOOD" "$GI_OTHER" "$GII/good.tar.gz"
check "AC12 — a stamp naming another version: downloads and installs again" "gi_rc0 && [ \"\$(gi_curls)\" = 1 ] && gi_isgood && gi_stamp '$GIV $GI_GOOD' && [ ! -e '$S/pathglab.log' ]"
gi_ibox; gi_old "$GIV $GI_OTHER2"; gi_irun x86_64 "$GI_GOOD" "$GI_OTHER" "$GII/good.tar.gz"
check "AC12 — a stamp naming another sha256: downloads and installs again" "gi_rc0 && [ \"\$(gi_curls)\" = 1 ] && gi_isgood && gi_stamp '$GIV $GI_GOOD' && [ ! -e '$S/pathglab.log' ]"
gi_ibox; mkdir -p "$(dirname "$GS")"; printf '%s\n' "$GIV $GI_GOOD" > "$GS"; gi_irun x86_64 "$GI_GOOD" "$GI_OTHER" "$GII/good.tar.gz"
check "AC12 — GLAB_BIN absent, right stamp: downloads and installs again" "gi_rc0 && [ \"\$(gi_curls)\" = 1 ] && gi_isgood && gi_stamp '$GIV $GI_GOOD' && [ ! -e '$S/pathglab.log' ]"

# AC13: run as a user that is not root (a fake id), with a curl that would fail.
gi_ibox
printf '#!/bin/sh\nif [ "$1" = -u ]; then echo 1000; else echo "uid=1000(u) gid=1000(u)"; fi\n' > "$S/bin/id"; chmod +x "$S/bin/id"
if env PATH="$S/bin:$PATH" TMPDIR="$S/tmp" STUB_ARCH=x86_64 STUB_CURL_FAIL=1 bash "$GI_INS" > "$S/out" 2> "$S/err" < /dev/null; then echo 0 > "$S/rc"; else echo $? > "$S/rc"; fi
check "AC13 — not root: exit 1, 'Run me as root.' on stderr, no download" \
  "[ -s '$GI_INS' ] && [ \"\$(cat '$S/rc')\" = 1 ] && grep -qF 'Run me as root.' '$S/err' && [ \"\$(gi_curls)\" = 0 ]"
check "AC13 — the root check (id -u) runs at top level, before install_glab" \
  "a=\$(grep -n 'id -u' '$GII/toplevel.txt' | head -1 | cut -d: -f1) && b=\$(grep -nxE '    install_glab;?' '$GII/toplevel.txt' | head -1 | cut -d: -f1) && [ -n \"\$a\" ] && [ -n \"\$b\" ] && [ \"\$a\" -lt \"\$b\" ]"
GI_OU='(orca|"?\$\{?ORCA_USER\}?"?)'
check "AC13 — after install_glab, glab-login.sh is copied to /home/orca/ with install -o orca -g orca -m 0755, when it exists" \
  "c=\$(grep -nx 'install_glab' '$GI_INS' | head -1 | cut -d: -f1) && f=\$(grep -nE '\\[ -f [^]]*glab-login\\.sh\"? \\]' '$GI_INS' | head -1 | cut -d: -f1) && i=\$(grep -nE 'install -o $GI_OU -g $GI_OU -m 0755 [^ ]*glab-login\\.sh\"? \"?/home/$GI_OU/glab-login\\.sh' '$GI_INS' | head -1 | cut -d: -f1) && [ -n \"\$c\" ] && [ -n \"\$f\" ] && [ -n \"\$i\" ] && [ \"\$c\" -lt \"\$f\" ] && [ \"\$f\" -le \"\$i\" ]"
check "AC13 — then prints a line naming 'sudo -iu orca bash ~/glab-login.sh'" \
  "i=\$(grep -nE 'install .*glab-login\\.sh' '$GI_INS' | head -1 | cut -d: -f1) && p=\$(grep -nE 'sudo -iu $GI_OU bash ~/glab-login\\.sh' '$GI_INS' | grep -vE '^[0-9]+:[[:space:]]*#' | tail -1 | cut -d: -f1) && [ -n \"\$i\" ] && [ -n \"\$p\" ] && [ \"\$p\" -gt \"\$i\" ]"

# =================================================================================
# Signing glab in: install/glab-login.sh (AC14-AC23)
# =================================================================================
GIL="$GI/login"; mkdir -p "$GIL/bin" "$GIL/api"
printf '%s\n' "$GI_TOK" > "$GIL/tok.in"; printf '\n' > "$GIL/empty.in"
# The fake glab: logs each call (argv, %q-quoted, one line in $GL_DIR/calls, shared with git),
# its env and its stdin (when not a terminal); `auth login` creates glab's config.yml (mode 0644,
# folder 0755, unless STUB_NOCONF) and exits $STUB_LOGIN_RC; `api` answers from the files the
# test names: STUB_TOK_FILE / STUB_TOK_RC for personal_access_tokens/self, STUB_PROJ_FILE /
# STUB_PROJ_RC for projects/<id>.
cat > "$GIL/bin/glab" <<'STUB'
#!/usr/bin/env bash
{ printf 'glab'; printf ' %q' "$@"; printf '\n'; } >> "$GL_DIR/calls"
n="$(mktemp "$GL_DIR/glab.XXXXXX")"; printf '%s\n' "$@" > "$n.argv"; env > "$n.env"
if [ -t 0 ]; then : > "$n.stdin"; else cat > "$n.stdin"; fi
if [ "${1:-}" = auth ] && [ "${2:-}" = login ]; then
  cp "$n.stdin" "$GL_DIR/login.stdin"
  if [ -z "${STUB_NOCONF:-}" ]; then
    c="${XDG_CONFIG_HOME:-$HOME/.config}/glab-cli"; mkdir -p "$c"; chmod 755 "$c"
    printf 'hosts: {}\n' > "$c/config.yml"; chmod 644 "$c/config.yml"
  fi
  exit "${STUB_LOGIN_RC:-0}"
fi
if [ "${1:-}" = api ]; then
  url="${*: -1}"
  case "$url" in
    */api/v4/personal_access_tokens/self) f="${STUB_TOK_FILE:-}" rc="${STUB_TOK_RC:-0}" ;;
    */api/v4/projects/*) f="${STUB_PROJ_FILE:-}" rc="${STUB_PROJ_RC:-0}" ;;
    *) f="" rc=0 ;;
  esac
  if [ "$rc" != 0 ]; then echo "glab: 404 Not Found" >&2; exit "$rc"; fi
  [ -z "$f" ] || cat "$f"
  exit 0
fi
exit 0
STUB
cat > "$GIL/bin/git" <<STUB
#!/usr/bin/env bash
{ printf 'git'; printf ' %q' "\$@"; printf '\n'; } >> "\$GL_DIR/calls"
n="\$(mktemp "\$GL_DIR/git.XXXXXX")"; printf '%s\n' "\$@" > "\$n.argv"; env > "\$n.env"
exec "$GI_REAL_GIT" "\$@"
STUB
chmod +x "$GIL/bin/glab" "$GIL/bin/git"
printf '{"id": 1, "name": "squad", "scopes": ["api", "write_repository"], "active": true}\n' > "$GIL/api/tok-ok.json"
printf '{"id": 1, "permissions": {"project_access": {"access_level": 30}, "group_access": null}}\n' > "$GIL/api/proj-30.json"
# gi_q ARG...: a call as the fakes log it.
gi_q() { printf '%s' "$1"; shift; printf ' %q' "$@"; }

# gi_lrun CASE STDIN [VAR=value...] -- ARG...: runs glab-login.sh from the kit root, HOME and the
# glab config fresh, with the fakes first in PATH. Writes out, err, rc, rest (stdin left unread)
# and log/ (calls, argv, env, stdin) in $GIL/CASE.
gi_lrun() {
  local c="$1" in="$2" d; shift 2; d="$GIL/$c"; rm -rf "$d"; mkdir -p "$d/home" "$d/log"
  if [ -f "$GIL/$c.seed/.gitconfig" ]; then cp "$GIL/$c.seed/.gitconfig" "$d/home/"; fi
  local envs=(); while [ "$1" != -- ]; do envs+=("$1"); shift; done; shift
  (
    cd "$KIT" && {
      if env -u GIT_CONFIG_GLOBAL -u GIT_CONFIG_SYSTEM -u XDG_CONFIG_HOME -u GIT_AUTHOR_NAME -u GIT_AUTHOR_EMAIL \
          -u GIT_COMMITTER_NAME -u GIT_COMMITTER_EMAIL -u GITLAB_TOKEN -u GLAB_TOKEN \
          HOME="$d/home" GIT_CONFIG_NOSYSTEM=1 GL_DIR="$d/log" PATH="$GIL/bin:$PATH" \
          STUB_TOK_FILE="$GIL/api/tok-ok.json" STUB_PROJ_FILE="$GIL/api/proj-30.json" ${envs[@]+"${envs[@]}"} \
          bash "$GI_LGN" "$@" > "$d/out" 2> "$d/err"; then echo 0 > "$d/rc"; else echo $? > "$d/rc"; fi
      cat > "$d/rest"
    } < "$in"
  )
  touch "$d/log/calls"
}
# gi_ptyrun CASE ARG...: the same on a terminal, the token typed once echo is off.
gi_ptyrun() {
  local c="$1" d; shift; d="$GIL/$c"; rm -rf "$d"; mkdir -p "$d/home" "$d/log"
  env -u GIT_CONFIG_GLOBAL -u GIT_CONFIG_SYSTEM -u XDG_CONFIG_HOME -u GITLAB_TOKEN -u GLAB_TOKEN \
    HOME="$d/home" GIT_CONFIG_NOSYSTEM=1 GL_DIR="$d/log" PATH="$GIL/bin:$PATH" \
    STUB_TOK_FILE="$GIL/api/tok-ok.json" STUB_PROJ_FILE="$GIL/api/proj-30.json" \
    python3 -B "$GI/gi.py" pty "$d" "$GI_TOK" "$KIT" bash "$GI_LGN" "$@" > /dev/null 2>&1 || true
  touch "$d/log/calls" "$d/all"; [ -f "$d/rc" ] || echo 99 > "$d/rc"
}
gi_has()    { [ -s "$GI_LGN" ]; }
gi_lrc()    { gi_has && [ "$(cat "$GIL/$1/rc")" = "$2" ]; }
gi_first()  { [ "$(grep -m1 '^glab ' "$GIL/$1/log/calls")" = "$2" ]; }
gi_call()   { grep -qxF -- "$2" "$GIL/$1/log/calls"; }
gi_nocall() { [ ! -s "$GIL/$1/log/calls" ]; }
gi_unread() { cmp -s "$GIL/$1/rest" "$GIL/tok.in"; }
gi_out()    { grep -qxF -- "$2" "$GIL/$1/out"; }
gi_warn()   { cat "$GIL/$1/out" "$GIL/$1/err" > "$GIL/$1/both"; gi start "$GIL/$1/both" "$2" "${@:3}"; }
gi_nowarn() { ! grep -qF '⚠️' "$GIL/$1/out" "$GIL/$1/err"; }
gi_last()   { [ "$(tail -n 1 "$GIL/$1/out")" = "$2" ]; }
gi_login()  { gi_q glab auth login --hostname "$1" --stdin --git-protocol https --api-protocol https; }
gi_tokcall() { gi_q glab api --hostname "$1" "$2/api/v4/personal_access_tokens/self"; }
gi_gitcfg() { env -u GIT_CONFIG_GLOBAL HOME="$GIL/$1/home" GIT_CONFIG_NOSYSTEM=1 "$GI_REAL_GIT" config --global "${@:2}"; }

# The kit before the runs: git status and the files holding the token (the spec, written with it).
gi_kitfiles() { (cd "$KIT" && { git ls-files -co --exclude-standard 2> /dev/null || find . -path ./.git -prune -o -path ./site/node_modules -prune -o -type f -print | sed 's|^\./||'; }); }
gi_kittok() { gi_kitfiles | (cd "$KIT" && while IFS= read -r f; do [ -f "$f" ] && grep -qF -- "$GI_TOK" "$f" && echo "$f"; done) | grep -vxF specs/76-gitlab-install.md || true; }
(cd "$KIT" && git status --porcelain 2>&1) > "$GIL/status.before" || true

# AC14
gi_lrun c14none "$GIL/tok.in" -- grp/proj
gi_lrun c14empty "$GIL/tok.in" -- grp/proj ""
check "AC14 — no <url>: the first glab call is 'auth login --hostname gitlab.com --stdin --git-protocol https --api-protocol https'" \
  "gi_lrc c14none 0 && gi_first c14none '$(gi_login gitlab.com)'"
check "AC14 — an empty <url>: the first glab call signs in to gitlab.com the same way" \
  "gi_lrc c14empty 0 && gi_first c14empty '$(gi_login gitlab.com)'"

# AC15
gi_n=0
while IFS='|' read -r gi_in gi_url gi_host; do
  gi_n=$((gi_n + 1)); gi_lrun "c15-$gi_n" "$GIL/tok.in" -- grp/proj "$gi_in"
  check "AC15 — <url> '$gi_in': signs in to --hostname $gi_host and uses the url $gi_url" \
    "gi_lrc c15-$gi_n 0 && gi_first c15-$gi_n '$(gi_login "$gi_host")' && gi_call c15-$gi_n '$(gi_tokcall "$gi_host" "$gi_url")'"
  check "AC15 — <url> '$gi_in': prints 'GitLab: $gi_url (host $gi_host)'" "gi_has && gi_out c15-$gi_n 'GitLab: $gi_url (host $gi_host)'"
done <<'ROWS'
https://gitlab.com|https://gitlab.com|gitlab.com
https://gitlab.example.com/|https://gitlab.example.com|gitlab.example.com
https://gitlab.example.com//|https://gitlab.example.com|gitlab.example.com
https://gitlab.example.com:8443|https://gitlab.example.com:8443|gitlab.example.com:8443
https://example.com/gitlab/|https://example.com/gitlab|example.com
ROWS
gi_ptyrun p15 grp/proj https://gitlab.example.com/
check "AC15 — on a terminal, the 'GitLab: <url> (host <hostname>)' line comes before the token prompt" \
  "gi_has && gi order '$GIL/p15/all' 'GitLab: https://gitlab.example.com (host gitlab.example.com)' 'grp/proj' && ! gi order '$GIL/p15/all' 'grp/proj' 'GitLab: https://gitlab.example.com (host gitlab.example.com)'"

# AC16
GI_BAD=('http://gitlab.example.com' 'gitlab.example.com' 'https://' 'https:///' 'https://user@gitlab.example.com'
  'https://gitlab.example.com?x=1' 'https://gitlab.example.com#x' 'https://gitlab.example.com:0'
  'https://gitlab.example.com:65536' 'https://gitlab example.com' '-https://gitlab.com')
gi_n=0
for gi_v in "${GI_BAD[@]}"; do
  gi_n=$((gi_n + 1)); gi_lrun "c16-$gi_n" "$GIL/tok.in" -- grp/proj "$gi_v"
  # The value whole, and without its trailing / (passed through variables: a value may start
  # with - or hold a space).
  gi_vq="$gi_v"; gi_sq="${gi_v%"${gi_v##*[!/]}"}"; gi_x=()
  if [ "$gi_v" = 'http://gitlab.example.com' ]; then gi_x=('only https'); fi
  check "AC16 — <url> '$gi_v': exit 2, a stderr line naming it and '$GI_EXPECT'${gi_x[*]:+ and 'only https'}" \
    "gi_lrc c16-$gi_n 2 && { gi line '$GIL/c16-$gi_n/err' \"\$gi_vq\" \"\$GI_EXPECT\" \${gi_x[@]+\"\${gi_x[@]}\"} || gi line '$GIL/c16-$gi_n/err' \"\$gi_sq\" \"\$GI_EXPECT\" \${gi_x[@]+\"\${gi_x[@]}\"}; }"
  check "AC16 — <url> '$gi_v': reads no token, calls neither glab nor git" "gi_lrc c16-$gi_n 2 && gi_unread c16-$gi_n && gi_nocall c16-$gi_n"
done
gi_agree=0
gi_n=0
for gi_row in 'https://gitlab.com' 'https://gitlab.example.com/' 'https://gitlab.example.com//' 'https://gitlab.example.com:8443' 'https://example.com/gitlab/'; do
  gi_n=$((gi_n + 1))
  if gi urlok "$KIT" "$gi_row"; then [ "$(cat "$GIL/c15-$gi_n/rc")" != 2 ] && gi_has || gi_agree=1; else [ "$(cat "$GIL/c15-$gi_n/rc")" = 2 ] || gi_agree=1; fi
done
gi_n=0
for gi_v in "${GI_BAD[@]}"; do
  gi_n=$((gi_n + 1))
  if gi urlok "$KIT" "$gi_v"; then [ "$(cat "$GIL/c16-$gi_n/rc")" != 2 ] || gi_agree=1; else [ "$(cat "$GIL/c16-$gi_n/rc")" = 2 ] && gi_has || gi_agree=1; fi
done
check "AC16 — for every <url> of criteria 15 and 16, the script accepts it exactly when forge.py's gitlab_url_ok accepts it, trailing / removed" "[ $gi_agree = 0 ]"

# AC17
gi_lrun c17 "$GIL/empty.in" -- grp/proj https://gitlab.example.com
check "AC17 — an empty token: exit 1, 'No token given: nothing was signed in.' on stderr" "gi_lrc c17 1 && grep -qxF 'No token given: nothing was signed in.' '$GIL/c17/err'"
check "AC17 — an empty token: calls neither glab nor git" "gi_lrc c17 1 && gi_nocall c17"

# AC19
gi_lrun c19 "$GIL/tok.in" STUB_LOGIN_RC=1 -- grp/proj https://gitlab.example.com
check "AC19 — auth login fails: exits non-zero, '❌ glab could not sign in to gitlab.example.com.' on stderr" \
  "gi_has && [ \"\$(cat '$GIL/c19/rc')\" != 0 ] && grep -qxF '❌ glab could not sign in to gitlab.example.com.' '$GIL/c19/err'"
check "AC19 — auth login fails: no other glab or git call" \
  "gi_has && [ \"\$(wc -l < '$GIL/c19/log/calls')\" -eq 1 ] && gi_first c19 '$(gi_login gitlab.example.com)'"

# AC20
GI_H8='gitlab.example.com:8443'; GI_U8="https://$GI_H8"
gi_lrun c20 "$GIL/tok.in" -- grp/sub/proj "$GI_U8"
GI_RA="$(gi_q git config --global --replace-all "credential.https://$GI_H8.helper" '')"
GI_ADD="$(gi_q git config --global --add "credential.https://$GI_H8.helper" '!glab auth git-credential')"
check "AC20 — the credential helper: --replace-all '' then --add '!glab auth git-credential', after the sign-in" \
  "gi_lrc c20 0 && gi order '$GIL/c20/log/calls' '$(gi_login "$GI_H8")' \"\$GI_RA\" \"\$GI_ADD\" && grep -qxF -- \"\$GI_RA\" '$GIL/c20/log/calls' && grep -qxF -- \"\$GI_ADD\" '$GIL/c20/log/calls'"
check "AC20 — git's config then holds the two helper lines for https://$GI_H8" \
  "gi_lrc c20 0 && [ \"\$(gi_gitcfg c20 --get-all 'credential.https://$GI_H8.helper')\" = \"\$(printf '\\n!glab auth git-credential')\" ]"
check "AC20 — the identity is set after the credential helper" \
  "gi_lrc c20 0 && a=\$(grep -nxF -- \"\$GI_ADD\" '$GIL/c20/log/calls' | head -1 | cut -d: -f1) && u=\$(grep -nE '^git .*user\\.(name|email)' '$GIL/c20/log/calls' | head -1 | cut -d: -f1) && [ -n \"\$a\" ] && [ -n \"\$u\" ] && [ \"\$a\" -lt \"\$u\" ]"
check "AC20 — unset identity: user.name agentic-squad, user.email agentic-squad@users.noreply.gitlab.example.com (no port)" \
  "gi_lrc c20 0 && [ \"\$(gi_gitcfg c20 user.name)\" = agentic-squad ] && [ \"\$(gi_gitcfg c20 user.email)\" = agentic-squad@users.noreply.gitlab.example.com ]"
check "AC20 — glab's config (\$HOME/.config/glab-cli, XDG_CONFIG_HOME unset): folder 0700, config.yml 0600" \
  "gi_lrc c20 0 && [ \"\$(stat -c %a '$GIL/c20/home/.config/glab-cli')\" = 700 ] && [ \"\$(stat -c %a '$GIL/c20/home/.config/glab-cli/config.yml')\" = 600 ]"
gi_seed() { mkdir -p "$GIL/$1.seed"; HOME="$GIL/$1.seed" GIT_CONFIG_NOSYSTEM=1 "$GI_REAL_GIT" config --global user.name 'Kept Name'; HOME="$GIL/$1.seed" GIT_CONFIG_NOSYSTEM=1 "$GI_REAL_GIT" config --global user.email 'kept@example.org'; }
gi_seed c20keep
gi_lrun c20keep "$GIL/tok.in" -- grp/proj https://example.com/gitlab
check "AC20 — an existing user.name and user.email are kept" \
  "gi_lrc c20keep 0 && [ \"\$(gi_gitcfg c20keep user.name)\" = 'Kept Name' ] && [ \"\$(gi_gitcfg c20keep user.email)\" = kept@example.org ]"
gi_lrun c20ex "$GIL/tok.in" -- grp/proj https://example.com/gitlab
check "AC20 — <url> https://example.com/gitlab: user.email agentic-squad@users.noreply.example.com" "gi_lrc c20ex 0 && [ \"\$(gi_gitcfg c20ex user.email)\" = agentic-squad@users.noreply.example.com ]"
GI_XDG="$GIL/c20xdg.xdg"
gi_lrun c20xdg "$GIL/tok.in" XDG_CONFIG_HOME="$GI_XDG" -- grp/proj https://gitlab.example.com
check "AC20 — glab's config under \$XDG_CONFIG_HOME/glab-cli: folder 0700, config.yml 0600" \
  "gi_lrc c20xdg 0 && [ \"\$(stat -c %a '$GI_XDG/glab-cli')\" = 700 ] && [ \"\$(stat -c %a '$GI_XDG/glab-cli/config.yml')\" = 600 ]"
gi_lrun c20noconf "$GIL/tok.in" STUB_NOCONF=1 -- grp/proj https://gitlab.example.com
check "AC20 — no glab config folder: the script still signs in (exit 0, ✅ line)" "gi_lrc c20noconf 0 && gi_last c20noconf '✅ GitLab signed in: gitlab.example.com.'"

# AC21
GI_PROJCALL="$(gi_q glab api --hostname "$GI_H8" "$GI_U8/api/v4/projects/grp%2Fsub%2Fproj")"
gi_tok() { printf '%s\n' "$2" > "$GIL/api/tok-$1.json"; }
gi_proj() { printf '%s\n' "$2" > "$GIL/api/proj-$1.json"; }
gi_tok noapi '{"id": 2, "scopes": ["read_api", "read_repository"]}'
gi_tok apionly '{"id": 3, "scopes": ["api"]}'
gi_tok extra '{"id": 4, "scopes": ["api", "write_repository", "sudo", "read_user"]}'
gi_tok admin '{"id": 5, "scopes": ["api", "write_repository", "admin_mode"]}'
gi_tok none '{"id": 6, "name": "squad"}'
gi_proj 20 '{"id": 1, "permissions": {"project_access": {"access_level": 20}, "group_access": null}}'
gi_proj nulls '{"id": 1, "permissions": {"project_access": null, "group_access": null}}'
gi_proj group40 '{"id": 1, "permissions": {"project_access": null, "group_access": {"access_level": 40}}}'
gi_proj max '{"id": 1, "permissions": {"project_access": {"access_level": 20}, "group_access": {"access_level": 30}}}'
gi_lrun c21ok "$GIL/tok.in" -- grp/sub/proj "$GI_U8"
check "AC21 — calls 'api --hostname <hostname> <url>/api/v4/personal_access_tokens/self'" "gi_lrc c21ok 0 && gi_call c21ok '$(gi_tokcall "$GI_H8" "$GI_U8")'"
check "AC21 — calls 'api --hostname <hostname> <url>/api/v4/projects/grp%2Fsub%2Fproj' (every / as %2F)" "gi_lrc c21ok 0 && gi_call c21ok \"\$GI_PROJCALL\""
check "AC21 — scopes [api, write_repository] and access level 30: no ⚠️ line, exit 0" "gi_lrc c21ok 0 && gi_nowarn c21ok"
gi_lrun c21noapi "$GIL/tok.in" STUB_TOK_FILE="$GIL/api/tok-noapi.json" -- grp/sub/proj "$GI_U8"
check "AC21 — scopes lacking api and write_repository: '⚠️  This token lacks' naming them, exit 0" \
  "gi_lrc c21noapi 0 && gi_warn c21noapi '⚠️  This token lacks' api write_repository"
gi_lrun c21apionly "$GIL/tok.in" STUB_TOK_FILE="$GIL/api/tok-apionly.json" -- grp/sub/proj "$GI_U8"
check "AC21 — scopes [api]: '⚠️  This token lacks' naming write_repository, exit 0" \
  "gi_lrc c21apionly 0 && gi_warn c21apionly '⚠️  This token lacks' write_repository"
gi_lrun c21extra "$GIL/tok.in" STUB_TOK_FILE="$GIL/api/tok-extra.json" -- grp/sub/proj "$GI_U8"
check "AC21 — extra scopes sudo, read_user: '⚠️  This token has scopes the squad does not need' naming them, exit 0" \
  "gi_lrc c21extra 0 && gi_warn c21extra '⚠️  This token has scopes the squad does not need' sudo read_user && ! gi_warn c21extra '⚠️  This token lacks'"
gi_lrun c21admin "$GIL/tok.in" STUB_TOK_FILE="$GIL/api/tok-admin.json" -- grp/sub/proj "$GI_U8"
check "AC21 — extra scope admin_mode: '⚠️  This token has scopes the squad does not need' naming it, exit 0" \
  "gi_lrc c21admin 0 && gi_warn c21admin '⚠️  This token has scopes the squad does not need' admin_mode"
gi_lrun c21tokfail "$GIL/tok.in" STUB_TOK_RC=1 -- grp/sub/proj "$GI_U8"
check "AC21 — the token call fails: '⚠️  Could not read this token's scopes', exit 0" "gi_lrc c21tokfail 0 && gi_warn c21tokfail \"⚠️  Could not read this token's scopes\""
gi_lrun c21toknone "$GIL/tok.in" STUB_TOK_FILE="$GIL/api/tok-none.json" -- grp/sub/proj "$GI_U8"
check "AC21 — the token call answers no scopes list: '⚠️  Could not read this token's scopes', exit 0" "gi_lrc c21toknone 0 && gi_warn c21toknone \"⚠️  Could not read this token's scopes\""
gi_lrun c21projfail "$GIL/tok.in" STUB_PROJ_RC=1 -- grp/sub/proj "$GI_U8"
check "AC21 — the project call fails: '⚠️  This token cannot push to grp/sub/proj' naming the Developer role, exit 0" \
  "gi_lrc c21projfail 0 && gi_warn c21projfail '⚠️  This token cannot push to grp/sub/proj' Developer"
gi_lrun c21p20 "$GIL/tok.in" STUB_PROJ_FILE="$GIL/api/proj-20.json" -- grp/sub/proj "$GI_U8"
check "AC21 — access level 20: '⚠️  This token cannot push to grp/sub/proj', exit 0" "gi_lrc c21p20 0 && gi_warn c21p20 '⚠️  This token cannot push to grp/sub/proj' Developer"
gi_lrun c21pnull "$GIL/tok.in" STUB_PROJ_FILE="$GIL/api/proj-nulls.json" -- grp/sub/proj "$GI_U8"
check "AC21 — no access level at all: '⚠️  This token cannot push to grp/sub/proj', exit 0" "gi_lrc c21pnull 0 && gi_warn c21pnull '⚠️  This token cannot push to grp/sub/proj' Developer"
gi_lrun c21g40 "$GIL/tok.in" STUB_PROJ_FILE="$GIL/api/proj-group40.json" -- grp/sub/proj "$GI_U8"
check "AC21 — group_access 40 and no project_access: no ⚠️ line, exit 0" "gi_lrc c21g40 0 && gi_call c21g40 \"\$GI_PROJCALL\" && gi_nowarn c21g40"
gi_lrun c21max "$GIL/tok.in" STUB_PROJ_FILE="$GIL/api/proj-max.json" -- grp/sub/proj "$GI_U8"
check "AC21 — the largest of project 20 and group 30 counts: no ⚠️ line, exit 0" "gi_lrc c21max 0 && gi_call c21max \"\$GI_PROJCALL\" && gi_nowarn c21max"

# AC22
gi_n=0
for gi_p in '' '-grp/proj' 'grp/./proj' 'grp/../proj' 'grp' 'grp/pro j' './proj'; do
  gi_n=$((gi_n + 1))
  if [ -z "$gi_p" ]; then gi_lrun "c22-$gi_n" "$GIL/tok.in" --; gi_ptyrun "p22-$gi_n"; gi_h=gitlab.com; gi_u=https://gitlab.com; gi_lbl='absent'
  else gi_lrun "c22-$gi_n" "$GIL/tok.in" -- "$gi_p" https://gitlab.example.com; gi_ptyrun "p22-$gi_n" "$gi_p" https://gitlab.example.com; gi_h=gitlab.example.com; gi_u=https://gitlab.example.com; gi_lbl="'$gi_p'"; fi
  check "AC22 — <group/project> $gi_lbl: no project call, the token call still runs, exit 0" \
    "gi_lrc c22-$gi_n 0 && ! grep -qF '/api/v4/projects/' '$GIL/c22-$gi_n/log/calls' && gi_call c22-$gi_n '$(gi_tokcall "$gi_h" "$gi_u")'"
  check "AC22 — <group/project> $gi_lbl: the token prompt says 'your project'" "gi_has && grep -qF 'your project' '$GIL/p22-$gi_n/all'"
done

# AC23
check "AC23 — a run with no ⚠️ line ends with '✅ GitLab signed in: <hostname>.' and exit 0" \
  "gi_lrc c21ok 0 && gi_nowarn c21ok && gi_last c21ok '✅ GitLab signed in: $GI_H8.' && gi_lrc c14none 0 && gi_last c14none '✅ GitLab signed in: gitlab.com.'"
check "AC23 — bash -n passes on install/glab-login.sh" "gi_has && bash -n '$GI_LGN'"

# AC18 (after every run of criteria 14-23)
check "AC18 — the token is read with read -rs (not shown while typed)" "gi_has && grep -qE '(^|[;&|[:space:]])read[[:space:]]+-([a-z]*r[a-z]*s|[a-z]*s[a-z]*r)[a-z]*' '$GI_LGN'"
check "AC18 — the auth login call's stdin is exactly the token, no newline" \
  "gi_lrc c14none 0 && printf '%s' \"\$GI_TOK\" | cmp -s - '$GIL/c14none/log/login.stdin'"
check "AC18 — on a terminal the token is not shown, and it is signed in" \
  "gi_has && [ -s '$GIL/p15/log/login.stdin' ] && ! grep -qF -- \"\$GI_TOK\" '$GIL/p15/all' && [ \"\$(cat '$GIL/p15/rc')\" = 0 ]"
gi_leaks() { # every case of criteria 14-23: argv, calls, env of the fakes, the script's output
  local d f
  for d in "$GIL"/c1[4-9]* "$GIL"/c2[0-3]* "$GIL"/p*; do
    [ -d "$d" ] || continue
    for f in "$d"/out "$d"/err "$d"/all "$d"/log/calls "$d"/log/*.argv "$d"/log/*.env; do
      [ -f "$f" ] && grep -qF -- "$GI_TOK" "$f" && { echo "$f"; return 0; }
    done
  done
  return 1
}
check "AC18 — the token is in no glab or git argv or env and not in the script's stdout or stderr, in every case of criteria 14-23" \
  "gi_has && [ -s '$GIL/c14none/log/calls' ] && ! gi_leaks"
(cd "$KIT" && git status --porcelain 2>&1) > "$GIL/status.after" || true
check "AC18 — the token is in no file of the kit (the spec aside), and git status is unchanged by the runs" \
  "gi_has && [ -z \"\$(gi_kittok)\" ] && cmp -s '$GIL/status.before' '$GIL/status.after'"
check "AC18 — glab-login.sh holds no set -x, xtrace or --token, and no -t argument to glab" \
  "gi_has && ! grep -qE 'set -[a-z]*x|xtrace|--token' '$GI_LGN' && ! grep -E '(^|[^a-z_-])glab[[:space:]]' '$GI_LGN' | grep -qE '[[:space:]]-t([[:space:]]|\$)'"

# =================================================================================
# Templates and the update report (AC24-AC27)
# =================================================================================
GIT_D="$KIT/templates/.gitlab/issue_templates"
GI_NT="$GIT_D/new-topic.md"; GI_FB="$GIT_D/feedback.md"
check "AC24 — templates/.gitlab/issue_templates/ holds exactly new-topic.md and feedback.md" \
  "[ \"\$(ls -A '$GIT_D' 2> /dev/null | sort | tr '\\n' ' ')\" = 'feedback.md new-topic.md ' ]"
check "AC24 — new-topic.md: '## What is the problem?' with its hint, and '## Evidence'" \
  "grep -qx '## What is the problem?' '$GI_NT' && grep -qx '## Evidence' '$GI_NT' && tr -s ' \\n' '  ' < '$GI_NT' | grep -qF 'Who has it, when, and what it costs them. Describe the problem, not a solution.'"
check "AC24 — new-topic.md ends with the line '/label ~\"factory:intake\"'" "[ \"\$(tail -n 1 '$GI_NT')\" = '/label ~\"factory:intake\"' ]"
check "AC24 — feedback.md: '## What happened?', '## What did you expect?', '## Steps to reproduce'" \
  "grep -qx '## What happened?' '$GI_FB' && grep -qx '## What did you expect?' '$GI_FB' && grep -qx '## Steps to reproduce' '$GI_FB'"
check "AC24 — feedback.md ends with the line '/label ~support'" "[ \"\$(tail -n 1 '$GI_FB')\" = '/label ~support' ]"
check "AC24 — neither issue template names owner:topic (any case)" "[ -s '$GI_NT' ] && [ -s '$GI_FB' ] && ! grep -qi 'owner:topic' '$GI_NT' '$GI_FB'"

sed -n '/^paths:/,/^commands:/p' "$GI_TPL" | grep -o '#.*' > "$GI/tpl-paths.txt" || true
sed -n '/^# --- The forge/,$p' "$GI_TPL" | sed -n '1,/^[^#]/p' > "$GI/tpl-forge.txt" || true
check "AC25 — the repo: comment names GitHub \"owner/name\" and GitLab \"group/project\"" \
  "grep -E '^repo:' '$GI_TPL' | grep -F 'GitHub \"owner/name\"' | grep -qF 'GitLab \"group/project\"'"
check "AC25 — the paths.protected comment: on GitLab, .github/, .factory/, .gitlab/ and .gitlab-ci.yml" \
  "grep -q 'GitLab' '$GI/tpl-paths.txt' && grep -qF '.gitlab/' '$GI/tpl-paths.txt' && grep -qF '.gitlab-ci.yml' '$GI/tpl-paths.txt'"
check "AC25 — the commented forge: block no longer says 'Only GitHub'" "[ -s '$GI/tpl-forge.txt' ] && grep -q 'forge:' '$GI/tpl-forge.txt' && ! grep -q 'Only GitHub' '$GI/tpl-forge.txt'"
check "AC25 — the forge: block shows type: github / url: https://github.com and type: gitlab / url: https://gitlab.com" \
  "grep -qE '^#.*type: github' '$GI/tpl-forge.txt' && grep -qE '^#.*url: https://github\\.com' '$GI/tpl-forge.txt' && grep -qE '^#.*type: gitlab' '$GI/tpl-forge.txt' && grep -qE '^#.*url: https://gitlab\\.com' '$GI/tpl-forge.txt'"
check "AC25 — criterion 6 still holds: only comments change" "gi yamleq '$GI_FX/project.template.before-76.yaml' '$GI_TPL'"

# AC26-AC27: small kits, update.sh check with KIT_FROM, a HOME with no squad.
GIU="$GI/upd"
gi_kit() { # DIR UPDATE_SH: a small installed kit
  mkdir -p "$1/squad" "$1/templates/.gitlab" "$1/templates/.github/workflows" "$1/templates/.factory" "$1/install" "$1/docs" "$GIU/home"
  cp "$2" "$1/squad/update.sh"; printf 'bots\n' > "$1/squad/x.md"
  printf 'guard: gitlab\n' > "$1/templates/.gitlab/factory-guard.gitlab-ci.yml"
  printf 'guard: github\n' > "$1/templates/.github/workflows/factory-guard.yml"
  printf 'repo: a/b\n' > "$1/templates/.factory/project.yaml"
  printf 'x\n' > "$1/install/bootstrap.sh"; printf 'doc\n' > "$1/docs/a.md"
}
gi_upd() { # CASE KIT NEW
  if HOME="$GIU/home" KIT_FROM="$3" SQUAD_HOME= bash "$2/squad/update.sh" check > "$GIU/$1.out" 2> "$GIU/$1.err"; then echo 0 > "$GIU/$1.rc"; else echo $? > "$GIU/$1.rc"; fi
}
gi_kit "$GIU/k26" "$KIT/squad/update.sh"; cp -R "$GIU/k26" "$GIU/n26"
echo "# changed" >> "$GIU/n26/templates/.gitlab/factory-guard.gitlab-ci.yml"
mkdir -p "$GIU/n26/templates/.gitlab/issue_templates"; printf '/label ~support\n' > "$GIU/n26/templates/.gitlab/issue_templates/feedback.md"
echo "# changed" >> "$GIU/n26/templates/.github/workflows/factory-guard.yml"
echo "# changed" >> "$GIU/n26/templates/.factory/project.yaml"
echo "# changed" >> "$GIU/n26/docs/a.md"
gi_upd u26 "$GIU/k26" "$GIU/n26"
GI_GLH='## Your repo, GitLab projects only: copy these by hand, from templates/ to the root of the project'
check "AC26 — update.sh check: the GitLab section lists the changed guard and the added feedback.md" \
  "grep -qxF '$GI_GLH' '$GIU/u26.out' && sed -n '/^## Your repo, GitLab projects only/,/^\$/p' '$GIU/u26.out' > '$GIU/u26.sec' && grep -qxF -- '- changed templates/.gitlab/factory-guard.gitlab-ci.yml' '$GIU/u26.sec' && grep -qxF -- '- added   templates/.gitlab/issue_templates/feedback.md' '$GIU/u26.sec'"
check "AC26 — the GitLab section comes after 'Your repo' and before 'Your profile'" \
  "r=\$(grep -n '^## Your repo: ' '$GIU/u26.out' | cut -d: -f1) && g=\$(grep -nxF '$GI_GLH' '$GIU/u26.out' | cut -d: -f1) && p=\$(grep -n '^## Your profile' '$GIU/u26.out' | cut -d: -f1) && [ -n \"\$r\" ] && [ -n \"\$g\" ] && [ -n \"\$p\" ] && [ \"\$r\" -lt \"\$g\" ] && [ \"\$g\" -lt \"\$p\" ]"
check "AC26 — the 'Other files' count does not include the templates/.gitlab/ files" \
  "grep -qxF '$GI_GLH' '$GIU/u26.out' && grep -qxF '## Other files (docs, website, skill): 1' '$GIU/u26.out'"
gi_kit "$GIU/k27" "$KIT/squad/update.sh"; cp -R "$GIU/k27" "$GIU/n27"
echo "# changed" >> "$GIU/n27/templates/.github/workflows/factory-guard.yml"
gi_upd u27 "$GIU/k27" "$GIU/n27"
gi_kit "$GIU/f27" "$GI_FX/update.before-76.sh"; cp -R "$GIU/f27" "$GIU/g27"
echo "# changed" >> "$GIU/g27/templates/.github/workflows/factory-guard.yml"
gi_upd f27 "$GIU/f27" "$GIU/g27"
check "AC27 — only templates/.github/ changed: stdout and exit code byte for byte those of update.before-76.sh" \
  "[ -s '$GIU/f27.out' ] && cmp -s '$GIU/u27.out' '$GIU/f27.out' && cmp -s '$GIU/u27.rc' '$GIU/f27.rc'"
check "AC27 — only templates/.github/ changed: no GitLab heading" "[ -s '$GIU/u27.out' ] && ! grep -q 'GitLab' '$GIU/u27.out'"

# =================================================================================
# The install skill (AC28-AC32a)
# =================================================================================
for gi_s in 1 2 3 5 6 8; do gi sec "$GI_SKILL" "## $gi_s. " > "$GI/skill$gi_s.md" || :; done
gi bold "$GI/skill5.md" '**GitLab.**' > "$GI/skill5gl.md" || : > "$GI/skill5gl.md"
gi_sk() { gi parai "$GI/skill$1.md" "${@:2}"; }

check "AC28 — step 1 asks GitHub or GitLab, GitHub by default" "gi_sk 1 'GitHub\\W+or\\W+GitLab' 'default\\W+(is\\W+)?GitHub|GitHub\\W+\\(?(by\\W+)?default'"
check "AC28 — step 1: for GitLab, the instance URL (default https://gitlab.com, self-hosted allowed)" "gi_sk 1 'GitLab' 'https://gitlab\\.com' 'default' 'self-hosted'"
check "AC28 — step 1: for GitLab, the project path group/project, subgroups allowed" "gi_sk 1 'group/project' 'subgroup'"
check "AC28 — step 1: the instance URL has its trailing / removed, nothing else rewritten" "gi_sk 1 'trailing' '/' 'nothing else'"
check "AC28 — step 1: that url is the one step 2 writes in forge.url and step 5 passes to glab-login.sh" "gi_sk 1 'forge\\.url' 'step 2' 'step 5' 'glab-login\\.sh'"

check "AC29 — step 2: write forge: with type: gitlab and the url from step 1, trailing / removed" "gi_sk 2 'forge:' 'type: gitlab' 'step 1' 'trailing'"
check "AC29 — step 2: paths.protected is .github/, .factory/, .gitlab/ and .gitlab-ci.yml on GitLab" "gi_sk 2 'paths\\.protected' '\\.github/' '\\.factory/' '\\.gitlab/' '\\.gitlab-ci\\.yml'"
check "AC29 — step 2: copy templates/.gitlab/factory-guard.gitlab-ci.yml to .gitlab/factory-guard.gitlab-ci.yml" "gi_sk 2 'templates/\\.gitlab/factory-guard\\.gitlab-ci\\.yml' '(^|[^/])\\.gitlab/factory-guard\\.gitlab-ci\\.yml'"
check "AC29 — step 2: copy templates/.gitlab/issue_templates/ to .gitlab/issue_templates/ (not the .github/ files)" "gi_sk 2 'templates/\\.gitlab/issue_templates/' '(^|[^/])\\.gitlab/issue_templates/'"
check "AC29 — step 2: support_label other than support updates the /label ~support line of .gitlab/issue_templates/feedback.md" "gi_sk 2 'support_label' '/label ~support' '\\.gitlab/issue_templates/feedback\\.md'"
check "AC29 — step 2: the include: / - local: .gitlab/factory-guard.gitlab-ci.yml block in .gitlab-ci.yml" "grep -qx '  - local: .gitlab/factory-guard.gitlab-ci.yml' '$GI/skill2.md' && grep -qx 'include:' '$GI/skill2.md'"
check "AC29 — step 2: .gitlab-ci.yml created when absent, the entry added to an existing include: otherwise" "gi_sk 2 'creat' '\\.gitlab-ci\\.yml' 'absent|missing|does not exist|no \`?\\.gitlab-ci' 'existing\\W+\`?include:'"
check "AC29 — step 2: keep a test stage when the file sets stages:" "gi_sk 2 'stages:' '\`?test\`? stage|stage \`?test\`?'"
check "AC29 — step 2: read the project with git clone, not gh" "gi_sk 2 'GitLab' 'git clone'"
check "AC29 — step 2: open a merge request after the owner says yes" "gi_sk 2 'merge request' 'ask|yes|agree'"
check "AC29 — step 2: the render.py validation line stays" "grep -qF 'python3 squad/render.py --project <clone> --out <tmp>' '$GI/skill2.md'"

check "AC30 — step 3: copies install/glab-install.sh and install/glab-login.sh next to the bootstrap files" "grep -qF 'install/glab-install.sh' '$GI/skill3.md' && grep -qF 'install/glab-login.sh' '$GI/skill3.md'"
check "AC30 — step 3: runs bash glab-install.sh as root, after the bootstrap" "gi order '$GI/skill3.md' 'bash bootstrap.sh' 'bash glab-install.sh'"
check "AC30 — step 3: says the bootstrap's 'GitHub token' line does not apply on GitLab" "gi_sk 3 'GitHub token' 'GitLab' 'not apply|does not concern|ignore|skip'"

check "AC31 — step 5: a paragraph starting **GitLab.**" "[ -s '$GI/skill5gl.md' ] && head -n 1 '$GI/skill5gl.md' | grep -q '^\\*\\*GitLab\\.\\*\\*'"
check "AC31 — step 5 GitLab: a project access token for self-managed or gitlab.com Premium/Ultimate" "gi parai '$GI/skill5gl.md' 'project access token' 'self-managed' 'Premium' 'Ultimate' || { grep -qi 'project access token' '$GI/skill5gl.md' && grep -qi 'self-managed' '$GI/skill5gl.md' && grep -q 'Premium' '$GI/skill5gl.md' && grep -q 'Ultimate' '$GI/skill5gl.md'; }"
check "AC31 — step 5 GitLab: a bot account's personal access token for gitlab.com Free" "grep -qi 'personal access token' '$GI/skill5gl.md' && grep -qi 'bot account' '$GI/skill5gl.md' && grep -q 'Free' '$GI/skill5gl.md'"
check "AC31 — step 5 GitLab: role Developer, scopes api and write_repository only, an expiry date" "grep -q 'Developer' '$GI/skill5gl.md' && grep -qF '\`api\`' '$GI/skill5gl.md' && grep -qF '\`write_repository\`' '$GI/skill5gl.md' && grep -qi 'expir' '$GI/skill5gl.md'"
check "AC31 — step 5 GitLab: the command ssh -t -p <port> <user@host> 'sudo -iu orca bash ~/glab-login.sh <project> <url>'" "grep -qF \"ssh -t -p <port> <user@host> 'sudo -iu orca bash ~/glab-login.sh <project> <url>'\" '$GI/skill5gl.md'"
check "AC31 — step 5 GitLab: the token is typed there, never shown; check that no ⚠️ line was printed" "grep -qi 'never shown' '$GI/skill5gl.md' && grep -qF '⚠️' '$GI/skill5gl.md'"
check "AC31 — step 5 GitLab: checks with sudo -iu orca glab auth status --hostname <hostname>" "grep -qF 'sudo -iu orca glab auth status --hostname <hostname>' '$GI/skill5gl.md'"

check "AC32 — step 6: the GitLab clone line git clone <url>/<project>.git ~/projects/<repo-name>" "grep -qF 'git clone <url>/<project>.git ~/projects/<repo-name>' '$GI/skill6.md'"
check "AC32 — every line naming squad/apply.sh still carries SQUAD_HOME= (#24)" \
  "[ \"\$(grep -c 'squad/apply\\.sh' '$GI_SKILL')\" -gt 0 ] && ! grep 'squad/apply\\.sh' '$GI_SKILL' | grep -qvE 'SQUAD_HOME=[^[:space:]]+[[:space:]]+[^[:space:]]*squad/apply\\.sh'"

check "AC32a — step 8: a GitLab part says the web board is not available yet on GitLab (#47)" "gi_sk 8 'GitLab' '#47' 'not available'"
check "AC32a — step 8: that GitLab part does not offer board-web.sh install" "gi_sk 8 'GitLab' '#47' 'not available' '!board-web\\.sh install'"
check "AC32a — step 8: the GitHub text still offers board-web.sh install" "grep -qF 'board-web.sh install' '$GI/skill8.md'"

# =================================================================================
# Docs (AC33-AC36)
# =================================================================================
gi sec "$KIT/README.md" '## On GitLab' > "$GI/readme-gl.md" || :
gi sec "$KIT/README.md" '## Security model' > "$GI/readme-sec.md" || :
gi sec "$KIT/docs/manual-setup.md" '## On GitLab' > "$GI/ms-gl.md" || :
gi sec "$KIT/docs/quick-start.md" '## On GitLab' > "$GI/qs-gl.md" || :
gi sec "$KIT/docs/configuration.md" '## The project' > "$GI/cf-project.md" || :
gi sec "$KIT/docs/configuration.md" '## The guard' > "$GI/cf-guard.md" || :
gi_in() { local f="$1" s; shift; [ -s "$f" ] || return 1; for s in "$@"; do grep -qiF -- "$s" "$f" || return 1; done; }

check "AC33 — README.md has a heading ## On GitLab" "grep -qx '## On GitLab' '$KIT/README.md'"
check "AC33 — README On GitLab: gitlab.com, self-hosted instances and glab" "gi_in '$GI/readme-gl.md' gitlab.com self-hosted glab"
check "AC33 — README On GitLab: the two token kinds" "gi_in '$GI/readme-gl.md' 'project access token' 'personal access token'"
check "AC33 — README On GitLab: links docs/manual-setup.md#on-gitlab" "grep -qF 'docs/manual-setup.md#on-gitlab' '$GI/readme-gl.md'"
check "AC33 — README Security model: the GitLab token is limited to one project, or to a bot account member of that project only" \
  "gi linei '$GI/readme-sec.md' GitLab 'project access token' 'bot account' member 'one project'"

check "AC34 — docs/manual-setup.md: ## On GitLab with its four subsections, in order" \
  "grep -qx '## On GitLab' '$KIT/docs/manual-setup.md' && [ \"\$(grep '^### ' '$GI/ms-gl.md' | grep -xE '### (The token on GitLab|Self-hosted GitLab|The guard on GitLab|What differs from GitHub)' | tr '\\n' '|')\" = '### The token on GitLab|### Self-hosted GitLab|### The guard on GitLab|### What differs from GitHub|' ]"
check "AC34 — manual setup On GitLab: the two token kinds and when each applies" "gi_in '$GI/ms-gl.md' 'project access token' 'personal access token' 'self-managed' Premium Free"
check "AC34 — manual setup On GitLab: Developer role, scopes api and write_repository, expiry" "gi_in '$GI/ms-gl.md' Developer '\`api\`' '\`write_repository\`' expir"
check "AC34 — manual setup On GitLab: bash glab-install.sh and sudo -iu orca bash ~/glab-login.sh <project> <url>" "gi_in '$GI/ms-gl.md' 'bash glab-install.sh' 'sudo -iu orca bash ~/glab-login.sh <project> <url>'"
check "AC34 — manual setup On GitLab: URL forms https://<host>[:<port>][/<path>], https only, no trailing /" \
  "gi_in '$GI/ms-gl.md' 'https://<host>[:<port>][/<path>]' trailing && grep -qiE 'https only|only https' '$GI/ms-gl.md'"
check "AC34 — manual setup On GitLab: the server must trust the instance's TLS certificate" "gi_in '$GI/ms-gl.md' TLS certificate trust"
check "AC34 — manual setup On GitLab: the guard copy, the include: block and the four protected paths" \
  "gi_in '$GI/ms-gl.md' '.gitlab/factory-guard.gitlab-ci.yml' 'include:' '- local: .gitlab/factory-guard.gitlab-ci.yml' '.github/' '.factory/' '.gitlab/' '.gitlab-ci.yml' paths.protected"
check "AC34 — manual setup On GitLab: an MR pipeline runs the MR's own CI configuration (#46's warning)" "gi parai '$GI/ms-gl.md' 'pipeline' 'own CI configuration'"
check "AC34 — manual setup differences: the squad board is GitHub only (#47)" "gi parai '$GI/ms-gl.md' 'board' '#47'"
check "AC34 — manual setup differences: the Stale locks automation fails on GitLab (GitHub only)" "gi parai '$GI/ms-gl.md' 'Stale locks' 'GitHub only'"
check "AC34 — manual setup differences: merge requests from forks are not supported" "gi parai '$GI/ms-gl.md' 'merge requests? from forks' 'not supported'"
check "AC34 — manual setup differences: /label applies only when the author may set labels; outsiders' feedback needs support by hand" "gi parai '$GI/ms-gl.md' '/label' 'support' 'by hand'"
check "AC34 — manual setup differences: the bootstrap still installs gh (unused)" "gi parai '$GI/ms-gl.md' 'bootstrap' '\`gh\`' 'unused'"

check "AC35 — docs/quick-start.md: ## On GitLab linking manual-setup.md#on-gitlab and naming the token step" \
  "grep -qx '## On GitLab' '$KIT/docs/quick-start.md' && grep -qF 'manual-setup.md#on-gitlab' '$GI/qs-gl.md' && grep -qi 'token' '$GI/qs-gl.md'"
check "AC35 — docs/configuration.md: the project table has rows for forge.type and forge.url" \
  "grep -qE '^\\| \`forge\\.type\` \\|' '$GI/cf-project.md' && grep -qE '^\\| \`forge\\.url\` \\|' '$GI/cf-project.md'"
check "AC35 — docs/configuration.md: ## The guard names templates/.gitlab/factory-guard.gitlab-ci.yml" "grep -qF 'templates/.gitlab/factory-guard.gitlab-ci.yml' '$GI/cf-guard.md'"

GI_GP="glp""at-"
GI_CHANGED="install/glab-install.sh install/glab-login.sh .claude/skills/install-squad/SKILL.md templates/.gitlab/issue_templates/new-topic.md templates/.gitlab/issue_templates/feedback.md templates/.factory/project.yaml squad/update.sh README.md docs/manual-setup.md docs/quick-start.md docs/configuration.md tests/gitlab_install.sh tests/test.sh"
gi_all() { local f; for f in $GI_CHANGED; do [ -f "$KIT/$f" ] || return 1; "$@" "$KIT/$f" || return 1; done; }
gi_nodep() { ! grep -qiE '^ {0,3}([-*] )?depends on' "$1"; }
gi_notok() { ! grep -qE "$GI_GP[A-Za-z0-9_-]" "$1"; }
check "AC36 — no file this change adds or edits holds a line starting with 'depends on'" "gi_all gi_nodep"
check "AC36 — no file this change adds or edits holds a GitLab token (glpat- and characters)" "gi_all gi_notok"
