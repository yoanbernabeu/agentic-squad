#!/usr/bin/env bash
# The kit's own tests. Needs: bash, git, python3 with PyYAML, yq (mikefarah v4).
#   uv run --no-project --with pyyaml bash tests/test.sh
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
pass=0; fail=0
ok()  { pass=$((pass + 1)); printf '  \033[32m✓\033[0m %s\n' "$1"; }
ko()  { fail=$((fail + 1)); printf '  \033[31m✗\033[0m %s\n' "$1"; }
check() { if eval "$2" >/dev/null 2>&1; then ok "$1"; else ko "$1"; fi; }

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
check "automations parse" "python3 -c 'import yaml,sys; d=yaml.safe_load(open(sys.argv[1])); assert len(d[\"automations\"])==10' '$TMP/out/automations.yaml'"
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

source "$KIT/tests/owner_language.sh"
source "$KIT/tests/bot_account.sh"

echo "Update the kit"
U="$TMP/upd"; mkdir -p "$U/home/.squad"
(cd "$KIT" && git ls-files -z -co --exclude-standard | xargs -0 tar -cf - ) | { mkdir -p "$U/kit" && tar -xf - -C "$U/kit"; }
cp -R "$U/kit" "$U/new"
echo "$TMP/ld" > "$U/home/.squad/clone"
upd() { SQUAD_HOME="$U/home/.squad" KIT_FROM="$U/new" bash "$U/kit/squad/update.sh" "$@"; }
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
{ SQUAD_HOME="$U/home/.squad" KIT_FROM="$U/broken" bash "$U/kit/squad/update.sh" apply || true; } > "$U/blocked.txt" 2>&1
check "blocks a kit that cannot render the profile" "grep -q 'BLOCKED' '$U/blocked.txt' && grep -q 'a_new_field' '$U/blocked.txt'"
check "a blocked update changes nothing" "! grep -q '# changed' '$U/kit/squad/bots/dev/SOUL.md'"
check "apply installs the new kit" "upd apply | grep -q UPDATED && grep -q '# changed' '$U/kit/squad/bots/dev/SOUL.md'"
check "apply keeps a backup" "ls -d '$U'/kit.bak-* && ! grep -q '# changed' '$U'/kit.bak-*/squad/bots/dev/SOUL.md"
check "up to date after apply" "upd check | grep -q 'UP TO DATE'"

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

echo
if [ "$fail" -eq 0 ]; then echo "All $pass checks passed."; else echo "$fail of $((pass + fail)) checks failed."; exit 1; fi
