#!/usr/bin/env bash
# The kit's own tests. Needs: bash, git, python3 with PyYAML, yq (mikefarah v4).
#   uv run --no-project --with pyyaml bash tests/test.sh
# The sections run in parallel groups (see "Parallel run" at the end), at most TEST_JOBS at once
# (default: nproc). The output, the check names and the total are those of a run in order.
# TEST_JOBS=1 runs every section in this shell, one after the other, to debug.
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
# The suite tests forge.py's own code: a squad binary built in bin/ (rendered into the homes)
# never takes its calls over. tests/squad_binary.sh tests the handover, and
# scripts/forge-parity.sh runs the suite on the binary.
export SQUAD_FORGE_PYTHON=1
pass=0; fail=0
# In a group's own process, TEST_GROUP_RUN is the folder of the parallel run (internal): each
# check is written as a mark, and the merge prints it. t_quiet mutes the checks of a section
# that a group runs again only for what it leaves behind.
t_run="${TEST_GROUP_RUN:-}"; t_quiet=""; t_section_fail=0; t_cwd0="$PWD"
# Each check line is also kept, without colour, in $TMP/checks.txt (#37 AC7 compares the lists).
ok()  { [ -z "$t_quiet" ] || return 0; pass=$((pass + 1)); if [ -n "$t_run" ]; then printf '\036P%s\n' "$1"; else printf '  \033[32m✓\033[0m %s\n' "$1"; fi; printf '  ✓ %s\n' "$1" >> "$TMP/checks.txt"; }
ko()  { [ -z "$t_quiet" ] || return 0; fail=$((fail + 1)); if [ -n "$t_run" ]; then printf '\036F%s\n' "$1"; else printf '  \033[31m✗\033[0m %s\n' "$1"; fi; printf '  ✗ %s\n' "$1" >> "$TMP/checks.txt"; }
check() { if eval "$2" >/dev/null 2>&1; then ok "$1"; else ko "$1"; fi; }
# none_failed NAME: NAME passes when no check before it failed. none_failed_before_section NAME:
# when no check before its section failed. A group does not know the checks of the groups
# printed before its own: it leaves a mark, and the merge decides, from every check printed.
none_failed() { t_mark A "$1" "$fail"; }
none_failed_before_section() { t_mark B "$1" "$t_section_fail"; }
t_mark() {
  if [ -n "$t_quiet" ]; then return 0; fi
  if [ -n "$t_run" ]; then printf '\036%s%s\n' "$1" "$2"; else check "$2" "[ $3 -eq 0 ]"; fi
}

# The sections written here (the others are tests/<name>.sh, see "Parallel run"). section_base
# renders the example and the template into $TMP/out and $TMP/out2, which most sections read.
section_base() {
echo "Shell scripts"
for f in "$KIT"/install/*.sh "$KIT"/squad/*.sh "$KIT"/tests/*.sh; do
  check "bash -n $(basename "$f")" "bash -n '$f'"
done

echo "Render the example project"
mkdir -p "$TMP/ld"; cp -R "$KIT/examples/la-douloureuse/.factory" "$TMP/ld/"
check "render succeeds" "python3 '$KIT/squad/render.py' --project '$TMP/ld' --out '$TMP/out' --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad"
check "10 bots rendered" "[ \$(ls -d '$TMP'/out/bots/*/ | wc -l) -eq 10 ]"
check "no placeholder left" "! grep -rn '{{' '$TMP/out'"
check "bots write in French" "grep -q 'You write \*\*in French\*\*' '$TMP/out/bots/dev/SOUL.md'"
check "COMMON appended to roles" "grep -q 'Rules shared by the whole squad' '$TMP/out/bots/review/SOUL.md'"
check "foreman has no COMMON" "! grep -q 'Rules shared by the whole squad' '$TMP/out/bots/foreman/SOUL.md'"
check "dev runs every project command" "grep -q 'pnpm install --frozen-lockfile && pnpm check && pnpm test && pnpm build' '$TMP/out/bots/dev/SOUL.md'"
check "project policy wins over the default" "grep -q localStorage '$TMP/out/policy.yaml'"
check "every precheck targets the repo" "python3 -c 'import yaml,sys; d=yaml.safe_load(open(sys.argv[1])); assert all(\"-R yoanbernabeu/la-douloureuse \" in a[\"precheck\"] for a in d[\"automations\"])' '$TMP/out/automations.yaml'"
check "automations parse (eleven, #35)" "python3 -c 'import yaml,sys; d=yaml.safe_load(open(sys.argv[1])); assert len(d[\"automations\"])==11' '$TMP/out/automations.yaml'"
check "every automation's bot exists" "python3 -c 'import yaml,sys,os; d=yaml.safe_load(open(sys.argv[1])); assert all(os.path.isdir(os.path.join(sys.argv[2],a[\"bot\"])) for a in d[\"automations\"])' '$TMP/out/automations.yaml' '$TMP/out/bots'"

echo "Render the blank template"
mkdir -p "$TMP/tpl"; cp -R "$KIT/templates/.factory" "$TMP/tpl/"
check "template renders" "python3 '$KIT/squad/render.py' --project '$TMP/tpl' --out '$TMP/out2'"
check "default policy used" "grep -q 'stored user data' '$TMP/out2/policy.yaml'"
check "optional build step skipped cleanly" "sed -i.bak 's/^  build: .*/  build: \"\"/' '$TMP/tpl/.factory/project.yaml' && python3 '$KIT/squad/render.py' --project '$TMP/tpl' --out '$TMP/out3' && grep -q 'npm ci && npm run lint && npm test\`' '$TMP/out3/bots/dev/SOUL.md'"

echo "Bot prefix"
mkdir -p "$TMP/pre"; cp -R "$KIT/examples/la-douloureuse/.factory" "$TMP/pre/"
printf 'bot_prefix: ld\n' >> "$TMP/pre/.factory/project.yaml"
check "prefixed render succeeds" "python3 '$KIT/squad/render.py' --project '$TMP/pre' --out '$TMP/outp' | grep -q 'foreman: ld-foreman'"
check "every bot is prefixed" "[ \$(ls -d '$TMP'/outp/bots/ld-*/ | wc -l) -eq 10 ]"
check "automations target prefixed bots" "python3 -c 'import yaml,sys,os; d=yaml.safe_load(open(sys.argv[1])); assert all(a[\"bot\"].startswith(\"ld-\") and os.path.isdir(os.path.join(sys.argv[2],a[\"bot\"])) for a in d[\"automations\"])' '$TMP/outp/automations.yaml' '$TMP/outp/bots'"
check "foreman skips itself by its prefixed name" "grep -q 'except \`ld-foreman\`' '$TMP/outp/bots/ld-foreman/SOUL.md'"
sed -i.bak 's/^bot_prefix: ld/bot_prefix: \"Bad Prefix\"/' "$TMP/pre/.factory/project.yaml"
check "rejects an invalid prefix" "! python3 '$KIT/squad/render.py' --project '$TMP/pre' --out '$TMP/outq'"

echo "Large diff threshold"
check "default threshold is 1000" "grep -q 'exceeds 1000 lines' '$TMP/out2/policy.yaml'"
mkdir -p "$TMP/thr"; cp -R "$KIT/examples/la-douloureuse/.factory" "$TMP/thr/"
printf 'large_diff_lines: 1500\n' >> "$TMP/thr/.factory/project.yaml"
check "custom threshold reaches the policy" "python3 '$KIT/squad/render.py' --project '$TMP/thr' --out '$TMP/outt' && grep -q 'exceeds 1500 lines' '$TMP/outt/policy.yaml'"
check "no placeholder left in the policy" "! grep -q '{{' '$TMP/outt/policy.yaml'"
sed -i.bak 's/^large_diff_lines: 1500/large_diff_lines: lots/' "$TMP/thr/.factory/project.yaml"
check "rejects a non-number threshold" "! python3 '$KIT/squad/render.py' --project '$TMP/thr' --out '$TMP/outu'"

echo "Render refuses a broken profile"
mkdir -p "$TMP/bad/.factory"
printf 'repo: not-a-repo\nproduct: X\nowner: A\nlanguage: English\nagent: claude\nmodel: m\ncommands: {test: t}\n' > "$TMP/bad/.factory/project.yaml"
check "rejects a malformed repo" "! python3 '$KIT/squad/render.py' --project '$TMP/bad' --out '$TMP/o4'"
printf 'repo: a/b\nproduct: X\nowner: A\nagent: claude\nmodel: m\ncommands: {test: t}\n' > "$TMP/bad/.factory/project.yaml"
check "rejects a missing language" "! python3 '$KIT/squad/render.py' --project '$TMP/bad' --out '$TMP/o5'"
printf 'repo: a/b\nproduct: X\nowner: A\nlanguage: English\nagent: claude\nmodel: m\n' > "$TMP/bad/.factory/project.yaml"
check "rejects a missing test command" "! python3 '$KIT/squad/render.py' --project '$TMP/bad' --out '$TMP/o6'"
check "no profile, clear error" "{ python3 '$KIT/squad/render.py' --project '$TMP/nothing' --out '$TMP/o7' 2>&1 || true; } | grep -q 'templates/.factory/project.yaml'"
}

# After tests/owner_language.sh and tests/bot_account.sh.
section_update() {
echo "Update the kit"
U="$TMP/upd"; mkdir -p "$U/home/.squad"
(cd "$KIT" && git ls-files -z -co --exclude-standard | xargs -0 tar -cf - ) | { mkdir -p "$U/kit" && tar -xf - -C "$U/kit"; }
cp -R "$U/kit" "$U/new"
echo "$TMP/ld" > "$U/home/.squad/clone"
upd() { HOME="$U/home" SQUAD_HOME="$U/home/.squad" KIT_FROM="$U/new" bash "$U/kit/squad/update.sh" "$@"; }
check "up to date when nothing changed" "upd check | grep -q 'UP TO DATE'"
echo "# changed" >> "$U/new/squad/bots/dev/SOUL.md"
echo "# changed" >> "$U/new/templates/.github/workflows/factory-guard.yml"
printf -- '- A new thing.\n' >> "$U/new/CHANGELOG.md"
upd check > "$U/report.txt" || true
check "check finds the changed bot" "grep -q 'changed squad/bots/dev/SOUL.md' '$U/report.txt'"
check "check lists the repo file to copy" "grep -A1 'Your repo' '$U/report.txt' | grep -q 'factory-guard.yml'"
check "check shows the changelog" "grep -q 'A new thing' '$U/report.txt'"
check "check changes nothing" "upd check >/dev/null && ! grep -q '# changed' '$U/kit/squad/bots/dev/SOUL.md'"
cp -R "$U/new" "$U/broken"; sed -i.bak 's/^REQUIRED = \[/REQUIRED = ["a_new_field", /' "$U/broken/squad/render.py"
{ HOME="$U/home" SQUAD_HOME="$U/home/.squad" KIT_FROM="$U/broken" bash "$U/kit/squad/update.sh" apply || true; } > "$U/blocked.txt" 2>&1
check "blocks a kit that cannot render the profile" "grep -q 'BLOCKED' '$U/blocked.txt' && grep -q 'a_new_field' '$U/blocked.txt'"
check "a blocked update changes nothing" "! grep -q '# changed' '$U/kit/squad/bots/dev/SOUL.md'"
check "apply installs the new kit" "upd apply | grep -q UPDATED && grep -q '# changed' '$U/kit/squad/bots/dev/SOUL.md'"
check "apply keeps a backup" "ls -d '$U'/kit.bak-* && ! grep -q '# changed' '$U'/kit.bak-*/squad/bots/dev/SOUL.md"
check "up to date after apply" "upd check | grep -q 'UP TO DATE'"
}

section_yq() {
echo "Pinned yq v4 in the bootstrap (#15)"
BS="$KIT/install/bootstrap.sh"
YQ_AMD="6e92be74575f4a03255b0aff9f7fcba37071a26c955387d4f62ca21ed4e190e9"
YQ_ARM="69d0349df0e6b6bcedc7261d4672c09169505fbbbce277e4a20dcec8ee7580e9"
YQ_URL="https://github.com/mikefarah/yq/releases/download/v4.55.1/yq_linux"
Y="$TMP/yq"; mkdir -p "$Y"
# The function as the spec shapes it: from the line `install_yq() {` to the next line `}`.
sed -n '/^install_yq() {$/,/^}$/p' "$BS" > "$Y/install_yq.sh"
printf 'fake mikefarah yq v4.55.1 binary\n' > "$Y/fixture"
FIXSHA="$(sha256sum "$Y/fixture" | cut -d' ' -f1)"
OLDSHA="$(printf 'an older yq\n' | sha256sum | cut -d' ' -f1)"
REAL_UNAME="$(command -v uname)"
# The script's top-level commands, as bash itself parses them (4 spaces = top level).
{ echo '__main() {'; cat "$BS"; printf '\n}\ndeclare -f __main\n'; } | bash > "$Y/toplevel.txt" 2>/dev/null || true
# The header comment: the lines before `set -euo pipefail`.
sed '/^set -euo pipefail$/,$d' "$BS" > "$Y/header.txt"
# Section "3. The server" of the manual setup.
awk '/^## 3\. The server/{on=1; print; next} on && /^## /{on=0} on' "$KIT/docs/manual-setup.md" > "$Y/server.md"
nbox=0
yq_box() { # a fresh sandbox S: stub uname, curl and yq first in PATH, an empty TMPDIR, YQ_BIN absent
  nbox=$((nbox + 1)); S="$Y/box$nbox"; mkdir -p "$S/bin" "$S/tmp" "$S/usr/local/bin"
  YQB="$S/usr/local/bin/yq"
  cat > "$S/bin/uname" <<STUB
#!/bin/sh
if [ "\$1" = -m ]; then echo "\$STUB_ARCH"; else exec "$REAL_UNAME" "\$@"; fi
STUB
  cat > "$S/bin/curl" <<STUB
#!/bin/sh
{ echo CALL; for a in "\$@"; do echo "\$a"; done; } >> "$S/curl.log"
[ -n "\$STUB_CURL_FAIL" ] && exit 22
out=""; while [ \$# -gt 0 ]; do if [ "\$1" = -o ]; then out="\$2"; shift; fi; shift; done
if [ -n "\$out" ]; then cp "$Y/fixture" "\$out"; else cat "$Y/fixture"; fi
STUB
  cat > "$S/bin/yq" <<STUB
#!/bin/sh
echo called >> "$S/pathyq.log"; echo "yq 3.1.0"
STUB
  chmod +x "$S/bin/uname" "$S/bin/curl" "$S/bin/yq"
}
yq_run() { # arch, YQ_SHA256_AMD64, YQ_SHA256_ARM64 [, curl fails]
  if env PATH="$S/bin:$PATH" TMPDIR="$S/tmp" STUB_ARCH="$1" STUB_CURL_FAIL="${4:-}" \
      A="$2" R="$3" B="$YQB" bash -euo pipefail -c \
      'YQ_VERSION="4.55.1"; YQ_SHA256_AMD64="$A"; YQ_SHA256_ARM64="$R"; YQ_BIN="$B"; . "$0"; install_yq' \
      "$Y/install_yq.sh" > "$S/out" 2> "$S/err"; then echo 0 > "$S/rc"; else echo $? > "$S/rc"; fi
}
has_fn()    { grep -qx 'install_yq() {' "$BS" && [ -s "$Y/install_yq.sh" ]; }
rc_zero()   { has_fn && [ "$(cat "$S/rc")" = 0 ]; }
rc_fail()   { has_fn && [ "$(cat "$S/rc")" != 0 ]; }
curls()     { if [ -f "$S/curl.log" ]; then grep -cx CALL "$S/curl.log" || true; else echo 0; fi; }
curl_arg()  { grep -qxF -- "$1" "$S/curl.log"; }
tmp_empty() { [ -z "$(ls -A "$S/tmp")" ]; }
is_fixture_755() { cmp -s "$Y/fixture" "$YQB" && [ "$(stat -c %a "$YQB")" = 755 ]; }
old_yq()    { printf 'an older yq\n' > "$YQB"; chmod 755 "$YQB"; touch -d '2020-01-02 03:04:05' "$YQB"; cp -p "$YQB" "$S/before"; stat -c '%a %y' "$YQB" > "$S/before.stat"; }
unchanged() { cmp -s "$S/before" "$YQB" && [ "$(stat -c '%a %y' "$YQB")" = "$(cat "$S/before.stat")" ]; }
pinned()    { grep -qE "^$1(\$|[[:space:]])" "$BS"; }
toplevel_call() { grep -qxE '    install_yq;?' "$Y/toplevel.txt"; }
step1_apt() { grep -m1 '^apt-get install' "$BS"; }

check "AC1 — YQ_VERSION is pinned to 4.55.1" "pinned 'YQ_VERSION=\"4.55.1\"'"
check "AC1 — YQ_SHA256_AMD64 is pinned" "pinned 'YQ_SHA256_AMD64=\"$YQ_AMD\"'"
check "AC1 — YQ_SHA256_ARM64 is pinned" "pinned 'YQ_SHA256_ARM64=\"$YQ_ARM\"'"
check "AC1 — YQ_BIN is pinned to /usr/local/bin/yq" "pinned 'YQ_BIN=\"/usr/local/bin/yq\"'"
check "AC1 — the yq values cannot be overridden from the environment" "grep -q '^YQ_VERSION=' '$BS' && ! grep -qE '\\\$\\{YQ_[A-Z0-9_]*:?[-=]' '$BS'"
check "AC1 — both hashes are 64 lowercase hex and differ" "[ \"\$(grep -oE '^YQ_SHA256_(AMD|ARM)64=\"[0-9a-f]{64}\"' '$BS' | cut -d'\"' -f2 | sort -u | wc -l)\" -eq 2 ]"

check "AC2 — install_yq is called at top level, unconditionally" "grep -qx 'install_yq' '$BS' && toplevel_call"
check "AC2 — install_yq runs after the step 1 apt-get install" "a=\$(grep -n -m1 '^apt-get install' '$BS' | cut -d: -f1) && c=\$(grep -nx 'install_yq' '$BS' | head -1 | cut -d: -f1) && [ -n \"\$c\" ] && [ \"\$c\" -gt \"\$a\" ]"
check "AC2 — the Options block lists no yq option" "grep -q '^# Options' '$Y/header.txt' && ! sed -n '/^# Options/,\$p' '$Y/header.txt' | grep -qiE '^#[[:space:]]+[A-Z_]*YQ'"
check "AC2 — no YQ environment variable to skip the step" "has_fn && [ -z \"\$(grep -oE '[A-Z_]*YQ[A-Z0-9_]*' '$BS' | sort -u | grep -vxE 'YQ_VERSION|YQ_SHA256_AMD64|YQ_SHA256_ARM64|YQ_BIN')\" ]"

yq_box; yq_run x86_64 "$FIXSHA" "$YQ_ARM"
check "AC3 — amd64: install_yq exits 0" "rc_zero"
check "AC3 — amd64: curl called once with -fsSL and the amd64 URL" "[ \"\$(curls)\" = 1 ] && curl_arg -fsSL && curl_arg '${YQ_URL}_amd64'"
check "AC3 — amd64: YQ_BIN is the fixture, mode 755" "has_fn && is_fixture_755"
check "AC3 — amd64: TMPDIR is empty again" "rc_zero && tmp_empty"

yq_box; yq_run aarch64 "$YQ_AMD" "$FIXSHA"
check "AC4 — arm64: install_yq exits 0" "rc_zero"
check "AC4 — arm64: curl called with the arm64 URL" "has_fn && curl_arg '${YQ_URL}_arm64'"
check "AC4 — arm64: YQ_BIN is the fixture, mode 755" "has_fn && is_fixture_755"
yq_box; yq_run aarch64 "$FIXSHA" "$YQ_AMD"
check "AC4 — arm64 with the hashes swapped fails as a checksum mismatch" "rc_fail && grep -q 'checksum mismatch' '$S/err' && [ ! -e '$YQB' ] && tmp_empty"

for arch in riscv64 armv7l; do
  yq_box; yq_run "$arch" "$FIXSHA" "$FIXSHA"
  check "AC5 — $arch: unsupported architecture, exits non-zero" "rc_fail && grep -q 'Unsupported architecture: $arch' '$S/err'"
  check "AC5 — $arch: curl never called, YQ_BIN not created" "has_fn && [ \"\$(curls)\" = 0 ] && [ ! -e '$YQB' ]"
done

yq_box; yq_run x86_64 "$OLDSHA" "$YQ_ARM"
check "AC6 — a checksum mismatch exits non-zero with 'checksum mismatch'" "rc_fail && grep -q 'checksum mismatch' '$S/err'"
check "AC6 — a checksum mismatch installs nothing and cleans TMPDIR" "rc_fail && [ \"\$(curls)\" -ge 1 ] && [ ! -e '$YQB' ] && tmp_empty"
yq_box; old_yq; yq_run x86_64 "$YQ_AMD" "$YQ_ARM"
check "AC6 — a checksum mismatch leaves an earlier YQ_BIN unchanged" "rc_fail && grep -q 'checksum mismatch' '$S/err' && unchanged && tmp_empty"
check "AC6 — a checksum mismatch stops the bootstrap (set -e, no || true)" "grep -qx 'set -euo pipefail' '$BS' && toplevel_call && ! grep -qE '^install_yq[[:space:]]*(\\|\\||;|&)' '$BS'"

yq_box; yq_run x86_64 "$FIXSHA" "$YQ_ARM" fail
check "AC7 — a failed download exits non-zero" "rc_fail && [ \"\$(curls)\" -ge 1 ]"
check "AC7 — a failed download installs nothing and cleans TMPDIR" "rc_fail && [ ! -e '$YQB' ] && tmp_empty"

yq_box; old_yq; yq_run x86_64 "$OLDSHA" "$YQ_ARM"
check "AC8 — re-run on amd64 with the pinned yq in place: no download, YQ_BIN unchanged" "rc_zero && [ \"\$(curls)\" = 0 ] && unchanged"
check "AC8 — the re-run check is the sha256, not yq --version" "rc_zero && [ ! -e '$S/pathyq.log' ] && ! grep -qE 'yq[\"}]?[[:space:]]+(--version|-V)' '$Y/install_yq.sh'"
yq_box; old_yq; yq_run aarch64 "$YQ_AMD" "$OLDSHA"
check "AC8 — re-run on arm64 with the pinned yq in place: no download, YQ_BIN unchanged" "rc_zero && [ \"\$(curls)\" = 0 ] && unchanged"

yq_box; old_yq; yq_run x86_64 "$FIXSHA" "$YQ_ARM"
check "AC9 — a different yq at YQ_BIN is replaced by the pinned one" "rc_zero && [ \"\$(curls)\" = 1 ] && is_fixture_755"

check "AC10 — step 1 apt-get install has no yq, nothing removes or purges yq" "step1_apt | grep -q 'apt-get install' && ! step1_apt | grep -qw yq && ! grep -qE 'apt-get.*(remove|purge).*yq' '$BS'"
check "AC10 — as_orca PATH puts /usr/local/bin before /usr/bin" "grep -oE 'PATH=\"[^\"]*\"' '$BS' | grep -qE '(^|:|\")/usr/local/bin:(.*:)?/usr/bin(:|\")'"
yq_box; yq_run x86_64 "$FIXSHA" "$YQ_ARM"
check "AC10 — an apt yq 3.1.0 earlier in PATH does not stop the install" "rc_zero && [ \"\$(curls)\" = 1 ] && is_fixture_755 && [ ! -e '$S/pathyq.log' ] && ! grep -qE 'command -v yq|which yq|type -P yq|hash yq' '$Y/install_yq.sh'"

check "AC11 — the bootstrap header mentions yq v4" "grep -q 'yq v4' '$Y/header.txt'"

check "AC12 — section 3 says the bootstrap installs yq v4" "awk -v RS= '/yq v4/ && /bootstrap/' '$Y/server.md' | grep -q ."
check "AC12 — section 3 warns against EXTRA_APT=yq (kislyuk/yq, jq: Unknown option -o=json)" "awk -v RS= 'index(\$0, \"EXTRA_APT=yq\") && index(\$0, \"kislyuk/yq\") && index(\$0, \"jq: Unknown option -o=json\")' '$Y/server.md' | grep -qiE \"not|n't|never|avoid\""

check "AC13 — bash -n passes on install/bootstrap.sh" "bash -n '$BS'"
}

# Then tests/trailer_placement.sh and tests/guard_merge.sh, which reads the checks of this section.
section_guard() {
# The guard keeps the base profile in /tmp/project.yaml, which other runs on the machine write
# too (the nested run of #37 AC7, another suite): the guard.sh extracted below uses
# $TMP/project.yaml, as in trailer_placement.sh and guard_merge.sh. A function, because the
# lines of this section from before #21 stay unchanged (#21 AC12).
yq() { command yq "$@" | sed "s#/tmp/project.yaml#$TMP/project.yaml#g"; }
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
cd "$KIT"
unset -f yq
}

# Then tests/close_feedback.sh, tests/squads_apart.sh, tests/owner_topic.sh, tests/forge_helper.sh,
# tests/topic_deps.sh, tests/automation_interval.sh, tests/lock_before_start.sh, tests/board_web.sh,
# tests/spec_rounds.sh, tests/agent_per_role.sh, tests/gitlab_backend.sh, tests/gitlab_guard.sh and
# tests/stale_lock.sh.
section_comments() {
echo "Trusted comments (#16)"
# The forge behaviour of comments.py (#16 AC1-AC14, AC21) is in the Go contract tests
# (internal/forge/forgetest, the comments table; #59 step 1b): what stays is the render and the
# instructions. $C/scan.py (AC18) is also read by tests/close_feedback.sh.
CM="$KIT/squad/comments.py"
C="$TMP/cm"; mkdir -p "$C"

# AC15
check "AC15 — example render ships comments.py, identical and executable" "cmp -s '$CM' '$TMP/out/comments.py' && [ -x '$TMP/out/comments.py' ]"
check "AC15 — template render ships comments.py, identical and executable" "cmp -s '$CM' '$TMP/out2/comments.py' && [ -x '$TMP/out2/comments.py' ]"

# AC16
cat > "$C/common.py" <<'EOF'
import pathlib, re, sys
out, repo, what = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
H = "**Comments: trusted authors only**"
for soul in sorted(out.glob("bots/*/SOUL.md")):
    text, bot = soul.read_text(), soul.parent.name
    if bot == "foreman":
        assert H not in text, "foreman has the heading"
        continue
    assert text.count(H) == 1, f"{bot}: heading count {text.count(H)}"
    sec = text.split(H, 1)[1]
    m = re.search(r"^(\*\*[^*\n]+\*\*\s*$|#)", sec, re.M)
    sec = sec[: m.start()] if m else sec
    if what == "heading":
        continue
    need = {
        "commands": [f"python3 {out}/forge.py comments -R {repo} issue <n>", f"python3 {out}/forge.py comments -R {repo} pr <n>"],
        "words": ["OWNER", "MEMBER", "COLLABORATOR", "hidden"],
        "views": [f"python3 {out}/forge.py issue-view -R {repo} <n>", f"python3 {out}/forge.py cr-view -R {repo} <n>"],
        "only": [],
    }[what]
    for s in need:
        assert s in sec, f"{bot}: missing {s!r}"
    if what == "only":
        sentences = re.split(r"(?<=[.!?])\s+|\n", sec)
        assert any(all(w in s.lower() for w in ("comments", "reviews", "only")) for s in sentences), f"{bot}: no 'comments and reviews only this way' sentence"
EOF
R=yoanbernabeu/la-douloureuse
check "AC16 — the Comments heading appears exactly once in every SOUL but the foreman's" "python3 '$C/common.py' '$TMP/out' $R heading"
check "AC16 — the section gives the forge.py comments issue and pr commands, rendered (#33 AC3, AC11)" "python3 '$C/common.py' '$TMP/out' $R commands"
check "AC16 — the section names OWNER, MEMBER, COLLABORATOR and says the rest is hidden" "python3 '$C/common.py' '$TMP/out' $R words"
check "AC16 — the section says comments and reviews are read only this way" "python3 '$C/common.py' '$TMP/out' $R only"
check "AC16 — the section gives the forge.py issue-view / cr-view commands (#33 AC3, AC11)" "python3 '$C/common.py' '$TMP/out' $R views"

# AC17
ptr='(trusted authors only, see "Comments" below)'
points() { grep -F -- "$ptr" "$TMP/out/bots/$1/SOUL.md" | grep -qF -- "$2"; }
check "AC17 — po points to the rule where it reads the human's answers" "points po answer"
check "AC17 — spec points to the rule for the human decision (comments included)" "points spec 'human decision (comments included)'"
check "AC17 — spec points to the rule for the spec-review verdict" "points spec 'spec-review verdict'"
check "AC17 — dev points to the rule for the requested fixes" "points dev 'requested fixes'"
check "AC17 — gatekeeper points to the rule for the last escalation marker" "points gatekeeper 'last escalation'"
check "AC17 — gatekeeper points to the rule for any comment the human left" "points gatekeeper 'comment the human left'"

# AC18
cat > "$C/scan.py" <<'EOF'
import re, sys
hits = []
for path in sys.argv[1:]:
    for no, line in enumerate(open(path, encoding="utf-8"), 1):
        why = []
        if "--comments" in line: why.append("--comments")
        for fields in re.findall(r"--json[\s=]+([^\s`]+)", line):
            if {"comments", "reviews", "latestReviews"} & set(fields.split(",")): why.append("--json " + fields)
        if re.search(r"(issues|pulls)/[^ ]*/(comments|reviews|timeline)", line) or re.search(r"(issues|pulls)/comments", line): why.append("api path")
        if "gh api graphql" in line: why.append("graphql")
        for span in re.findall(r"(?<!`)`([^`\n]+)`(?!`)", line):
            if span.startswith(("gh issue view", "gh pr view")) and "--json" not in span: why.append("bare " + span)
        hits += [f"{path}:{no}: {w}" for w in why]
print("\n".join(hits))
sys.exit(1 if hits else 0)
EOF
scan_out() { python3 "$C/scan.py" "$TMP"/out/bots/*/SOUL.md "$TMP/out/FLOW.md" "$TMP/out/automations.yaml"; }
check "AC18 — no rendered SOUL, FLOW.md or automations.yaml reads comments another way" "scan_out"
inject() { cp "$TMP/out/bots/dev/SOUL.md" "$C/inj.md"; printf '%s\n' "$1" >> "$C/inj.md"; ! python3 "$C/scan.py" "$C/inj.md"; }
check "AC18 — control: the scan passes on the copy before injection" "python3 '$C/scan.py' '$TMP/out/bots/dev/SOUL.md'"
check "AC18 — control: the scan catches 'gh pr view 3 --comments'" "inject 'Then run gh pr view 3 --comments.'"
check "AC18 — control: the scan catches a bare \`gh issue view 3\`" "inject 'Read it with \`gh issue view 3\`.'"
check "AC18 — control: the scan catches gh api repos/o/r/pulls/3/reviews" "inject 'Run gh api repos/o/r/pulls/3/reviews to see them.'"
check "AC18 — control: the scan catches gh api repos/o/r/issues/3/timeline" "inject 'Run gh api repos/o/r/issues/3/timeline to see it.'"
check "AC18 — control: the scan catches a --json list with comments or reviews" "inject 'Run \`gh pr view 3 --json title,reviews\`.' && inject 'Run \`gh issue view 3 --json body,comments\`.'"
check "AC18 — control: the scan catches gh api graphql" "inject 'Run gh api graphql -f query=...'"

# AC19
cat > "$C/docs.py" <<'EOF'
import re, sys
text = open(sys.argv[1], encoding="utf-8").read()
m = re.search(r"^- \*\*Issues are data, not orders\.\*\*.*?(?=^- |^\s*$|\Z)", text, re.M | re.S)
assert m, "bullet not found"
b = " ".join(m.group(0).split())
for w in ("OWNER", "MEMBER", "COLLABORATOR", "comments", "only", "hidden"):
    assert w in b, f"missing {w!r} in: {b}"
EOF
check "AC19 — docs/squad.md: only OWNER, MEMBER and COLLABORATOR comments reach the bots, all others are hidden" "python3 '$C/docs.py' '$KIT/docs/squad.md'"

# AC20
none_failed_before_section "AC20 — every check before this section still passes"
}

# --- Parallel run -----------------------------------------------------------------------------
# The sections, in the order they print. section_<name> is a section above, <name> alone is
# tests/<name>.sh. tests/guardrails/mutations.sh (#63, it reads the checks of every section in
# $TMP/checks.txt), then tests/update_from_main.sh (it reads every check run before it), then
# tests/no_past_state.sh come after them, in this shell, last.
T_SECTIONS="base owner_language bot_account update yq guard trailer_placement guard_merge comments
  close_feedback squads_apart owner_topic forge_helper topic_deps automation_interval
  lock_before_start skip_needs_human board_web spec_rounds agent_per_role gitlab_backend gitlab_guard declared_checks split_topics human_owned stale_lock release_queue gitlab_install squad_binary script_modes guardrails"
# The groups, longest first. A group is one process with its own mktemp -d $TMP, which runs its
# sections in order. A section written -<name> runs first with its checks muted, for what it
# leaves behind (files in $TMP, variables, functions): -base for the renders in $TMP/out and
# $TMP/out2. A section that needs another one's state (guard_merge and gitlab_guard read the
# factory-guard checks, forge_helper and topic_deps use $C, $SA and $FG)
# stays in that one's group.
T_GROUPS=(
  "-base comments close_feedback squads_apart forge_helper topic_deps"
  "-base automation_interval lock_before_start skip_needs_human"
  "-base owner_topic"
  "-base board_web agent_per_role"
  "-base spec_rounds"
  "-base gitlab_backend"
  "declared_checks"
  "-base split_topics"
  "human_owned"
  "guardrails"
  "-base stale_lock"
  "-base release_queue"
  "gitlab_install"
  "squad_binary script_modes"
  "base owner_language bot_account update yq"
  "-base guard trailer_placement guard_merge gitlab_guard"
)
# What tests/no_past_state.sh needs from the sections, run again here, muted: the renders and
# tp_soul_example (with the files of tests/trailer_placement.sh it reads).
T_LAST="-base -trailer_placement"

t_section() { if declare -F "section_$1" > /dev/null; then "section_$1"; else source "$KIT/tests/$1.sh"; fi; }
# t_cd NAME: the folder a section starts in, as in a run in order (factory-guard ends in $KIT).
t_cd() {
  case " $(echo $T_SECTIONS | sed 's/ guard .*/ guard /') " in
    *" $1 "*) cd "$t_cwd0" ;;
    *) cd "$KIT" ;;
  esac
}
# t_muted NAME: run a section with its checks and its output muted.
t_muted() { t_cd "$1"; t_quiet=1; t_section "$1" > /dev/null 2>&1; t_quiet=""; }

# t_sections_check: every tests/*.sh but test.sh, update_from_main.sh and no_past_state.sh is a section of
# T_SECTIONS, and every section is a section_<name> function or a tests/<name>.sh file. Stops
# with how to fix it, so that a new file never runs outside the groups or not at all.
t_sections_check() {
  for t_f in "$KIT"/tests/*.sh; do
    t_s="$(basename "$t_f" .sh)"
    case "$t_s" in test | update_from_main | no_past_state) continue ;; esac
    case " $(echo $T_SECTIONS) " in
      *" $t_s "*) ;;
      *) echo "tests/test.sh: tests/$t_s.sh is not a section: add $t_s to T_SECTIONS (in the order it prints) and to a group of T_GROUPS (see \"Parallel run\")" >&2; exit 2 ;;
    esac
  done
  for t_s in $T_SECTIONS; do
    if ! declare -F "section_$t_s" > /dev/null && [ ! -f "$KIT/tests/$t_s.sh" ]; then
      echo "tests/test.sh: the section $t_s in T_SECTIONS has no section_$t_s function and no tests/$t_s.sh" >&2; exit 2
    fi
  done
}

t_serial() {
  for t_s in $T_SECTIONS; do t_section_fail=$fail; t_section "$t_s"; done
}

# t_group: in a group's own process (TEST_GROUP lists its sections). Each section's output
# goes to $TEST_GROUP_RUN/<name>.out, then <name>.done says it ended.
t_group() {
  for t_s in $TEST_GROUP; do
    case "$t_s" in
      -*) t_muted "${t_s#-}" ;;
      *) t_cd "$t_s"; exec > "$t_run/$t_s.out" 2>&1; t_section "$t_s"; : > "$t_run/$t_s.done" ;;
    esac
  done
}

# t_print FILE: a section's output, each mark turned back into its check, in this shell.
t_print() {
  [ -f "$1" ] || return 0
  while IFS= read -r t_l || { [ -n "$t_l" ] && t_nonl=1; }; do
    case "$t_l" in
      *$'\036'*)
        printf '%s' "${t_l%%$'\036'*}"; t_l="${t_l#*$'\036'}"
        case "$t_l" in
          P*) ok "${t_l#P}" ;;
          F*) ko "${t_l#F}" ;;
          A*) if [ "$fail" -eq 0 ]; then ok "${t_l#A}"; else ko "${t_l#A}"; fi ;;
          B*) if [ "$t_section_fail" -eq 0 ]; then ok "${t_l#B}"; else ko "${t_l#B}"; fi ;;
        esac ;;
      *) if [ -n "${t_nonl:-}" ]; then printf '%s' "$t_l"; else printf '%s\n' "$t_l"; fi ;;
    esac
    t_l=""
  done < "$1"
  t_nonl=""
}

t_parallel() {
  t_dir="$TMP/run"; mkdir "$t_dir"
  # The nested run of tests/no_past_state.sh (#37 AC7) starts now, alongside this one.
  if [ -z "${NPS_INNER:-}" ]; then NPS_EARLY=1; source "$KIT/tests/no_past_state.sh"; NPS_EARLY=""; fi
  # Every section in exactly one group, unmuted.
  t_have="$(printf '%s\n' "${T_GROUPS[@]}" | tr ' ' '\n' | grep -v '^-' | grep . | sort)"
  if [ "$t_have" != "$(printf '%s\n' $T_SECTIONS | sort)" ]; then
    echo "tests/test.sh: T_GROUPS does not hold every section of T_SECTIONS exactly once" >&2; exit 2
  fi
  t_i=0
  for t_g in "${T_GROUPS[@]}"; do
    t_i=$((t_i + 1))
    for t_s in $t_g; do case "$t_s" in -*) ;; *) eval "t_of_$t_s=$t_i" ;; esac; done
  done
  t_i=0
  for t_g in "${T_GROUPS[@]}"; do t_i=$((t_i + 1)); printf '%s %s\n' "$t_i" "$t_g"; done |
    xargs -P "$t_jobs" -I{} bash -c 'TEST_GROUP="${1#* }" TEST_GROUP_RUN="$2" bash "$3" < /dev/null; echo $? > "$2/${1%% *}.rc"' \
      _ {} "$t_dir" "$KIT/tests/test.sh" &
  t_xargs=$!
  for t_s in $T_LAST; do t_muted "${t_s#-}"; done
  cd "$KIT"
  for t_s in $T_SECTIONS; do
    eval "t_i=\$t_of_$t_s"
    until [ -e "$t_dir/$t_s.done" ] || [ -e "$t_dir/$t_i.rc" ]; do
      kill -0 "$t_xargs" 2> /dev/null || break
      sleep 0.1
    done
    t_section_fail=$fail
    t_print "$t_dir/$t_s.out"
    if [ ! -e "$t_dir/$t_s.done" ]; then
      wait "$t_xargs" || true; [ -z "${NPS_PID:-}" ] || wait "$NPS_PID" || true
      t_rc="$(cat "$t_dir/$t_i.rc" 2> /dev/null || echo 1)"; [ "$t_rc" != 0 ] || t_rc=1
      echo "tests/test.sh: the group \"${T_GROUPS[$((t_i - 1))]}\" stopped in $t_s, exit code $t_rc" >&2
      exit "$t_rc"
    fi
  done
  wait "$t_xargs" || true
}

t_jobs="${TEST_JOBS:-$(nproc 2> /dev/null || getconf _NPROCESSORS_ONLN 2> /dev/null || echo 1)}"
case "$t_jobs" in
  '' | *[!0-9]* | 0*) echo "tests/test.sh: TEST_JOBS must be a whole number, 1 or more, not '$t_jobs'" >&2; exit 2 ;;
esac

# One block, read whole before it runs: the background groups never make bash read on.
{
if [ -n "$t_run" ]; then t_group; exit 0; fi
t_sections_check
if [ "$t_jobs" = 1 ]; then t_serial; else t_parallel; fi
source "$KIT/tests/guardrails/mutations.sh"
source "$KIT/tests/update_from_main.sh"
source "$KIT/tests/no_past_state.sh"

echo
if [ "$fail" -eq 0 ]; then echo "All $pass checks passed."; else echo "$fail of $((pass + fail)) checks failed."; exit 1; fi
exit 0
}
