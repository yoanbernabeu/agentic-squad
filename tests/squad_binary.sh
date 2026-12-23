# The `squad` binary on the servers (#59), sourced by tests/test.sh: install/squad-binary.sh
# fetches it from a fake release (SQUAD_BIN_FROM, no network), update.sh apply fetches the new
# kit's, render.py copies it into a squad's home, and forge.py hands its calls over to it.
# Uses KIT, TMP and check from tests/test.sh. The "binary" is a shell script: `version` prints
# its version, anything else logs its SQUAD_HOME and arguments to $SB_LOG and exits 7.

echo "The squad binary: fetch, update, render, handover (#59)"
SB="$TMP/sb"; mkdir -p "$SB"
case "$(uname -s)" in Darwin) SB_OS=darwin ;; *) SB_OS=linux ;; esac
case "$(uname -m)" in aarch64 | arm64) SB_ARCH=arm64 ;; *) SB_ARCH=amd64 ;; esac
sb_sha() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

# sb_release DIR VERSION [PRINTED]: a release of VERSION in DIR, its binary printing PRINTED
# (default VERSION) for `version`, with SHA256SUMS for this platform and one other.
sb_release() {
  local d="$1" v="$2" p="${3:-$2}" a="squad_$2_${SB_OS}_${SB_ARCH}.tar.gz"
  mkdir -p "$d/b"
  printf '#!/usr/bin/env bash\nif [ "$1" = version ]; then echo %s; exit 0; fi\n{ echo "home=$SQUAD_HOME"; printf "%%s\\n" "$@"; } > "${SB_LOG:-/dev/null}"\nexit 7\n' "$p" > "$d/b/squad"
  chmod +x "$d/b/squad"
  tar -C "$d/b" -czf "$d/$a" squad
  { echo "$(sb_sha "$d/$a")  $a"; echo "0000000000000000000000000000000000000000000000000000000000000000  squad_$2_plan9_386.tar.gz"; } > "$d/SHA256SUMS"
}
# sb_kit DIR: a copy of the kit's files (as committed, no bin/).
sb_kit() { mkdir -p "$1"; (cd "$KIT" && git ls-files -z -co --exclude-standard | xargs -0 tar -cf -) | tar -xf - -C "$1"; }
sbin() { SQUAD_BIN_FROM="$1" bash "$2/install/squad-binary.sh" "${@:3}"; }

sb_kit "$SB/kit"
sb_release "$SB/r1" v1.2.3
check "fetch: installs the binary of the version asked, for this platform, into <kit>/bin/squad" \
  "sbin '$SB/r1' '$SB/kit' v1.2.3 | grep -q 'installed squad v1.2.3' && [ -x '$SB/kit/bin/squad' ] && [ \"\$('$SB/kit/bin/squad' version)\" = v1.2.3 ]"
check "fetch: a second run finds it already installed and downloads nothing" \
  "SQUAD_BIN_FROM=/nonexistent bash '$SB/kit/install/squad-binary.sh' v1.2.3 | grep -q 'already installed'"
echo v1.2.3 > "$SB/kit/.kit-version"
check "fetch: the version defaults to <kit>/.kit-version" \
  "sbin '$SB/r1' '$SB/kit' | grep -q 'already installed'"

sb_kit "$SB/k2"; sb_release "$SB/bad" v1.2.3
printf 'tampered' >> "$SB/bad/squad_v1.2.3_${SB_OS}_${SB_ARCH}.tar.gz"
sbin "$SB/bad" "$SB/k2" v1.2.3 > "$SB/bad.out" 2>&1 && echo 0 > "$SB/bad.rc" || echo $? > "$SB/bad.rc"
check "fetch: an archive that does not match SHA256SUMS is refused: exit 1, nothing installed" \
  "[ \"\$(cat '$SB/bad.rc')\" = 1 ] && grep -q 'does not match SHA256SUMS' '$SB/bad.out' && [ ! -e '$SB/k2/bin/squad' ]"

mkdir -p "$SB/empty"
check "fetch: a release without binaries (an older one) is not an error: exit 0, stays on Python" \
  "sbin '$SB/empty' '$SB/k2' v1.0.0 | grep -q 'no squad binary.*stays on Python' && [ ! -e '$SB/k2/bin/squad' ]"
sb_release "$SB/other" v1.2.3; grep -v "_${SB_OS}_${SB_ARCH}\." "$SB/other/SHA256SUMS" > "$SB/other/s" && mv "$SB/other/s" "$SB/other/SHA256SUMS"
check "fetch: a release with no archive for this platform: exit 0, stays on Python" \
  "sbin '$SB/other' '$SB/k2' v1.2.3 | grep -q 'no squad binary for $SB_OS/$SB_ARCH' && [ ! -e '$SB/k2/bin/squad' ]"
check "fetch: a kit with no release version (main, or installed from a checkout): exit 0, nothing fetched" \
  "SQUAD_BIN_FROM=/nonexistent bash '$SB/k2/install/squad-binary.sh' | grep -q 'no release version' && sbin /nonexistent '$SB/k2' main | grep -q 'stays on Python' && [ ! -e '$SB/k2/bin/squad' ]"
sb_release "$SB/liar" v1.2.3 v9.9.9
check "fetch: a binary that does not run here as the version asked is not installed" \
  "sbin '$SB/liar' '$SB/k2' v1.2.3 | grep -q 'does not run here' && [ ! -e '$SB/k2/bin/squad' ]"
mkdir -p "$SB/k2/bin"; cp "$SB/kit/bin/squad" "$SB/k2/bin/squad"
check "fetch: with no binary for the version asked, one of another version is removed" \
  "sbin '$SB/empty' '$SB/k2' v2.0.0 | grep -q 'removed' && [ ! -e '$SB/k2/bin/squad' ]"

# update.sh apply: the new kit's binary, from its release. No squad on this HOME: nothing to render.
mkdir -p "$SB/home"
sb_kit "$SB/ukit"; sb_kit "$SB/unew"; echo "# changed" >> "$SB/unew/squad/bots/dev/SOUL.md"
mkdir -p "$SB/ukit/bin"; cp "$SB/kit/bin/squad" "$SB/ukit/bin/squad"
sb_upd() { HOME="$SB/home" SQUAD_HOME= KIT_FROM="$SB/unew" KIT_VERSION="$1" SQUAD_BIN_FROM="$2" bash "$SB/ukit/squad/update.sh" "${@:3}"; }
check "update: the installed kit's bin/ is not a file of the kit (check does not list it)" \
  "! sb_upd v1.2.3 '$SB/r1' check | grep -q 'bin/squad'"
sb_upd v1.2.3 "$SB/bad" apply > "$SB/ubad.out" 2>&1 && echo 0 > "$SB/ubad.rc" || echo $? > "$SB/ubad.rc"
check "update: a binary that does not match SHA256SUMS stops the update, nothing changed" \
  "[ \"\$(cat '$SB/ubad.rc')\" = 1 ] && grep -q 'refused: nothing changed' '$SB/ubad.out' && ! grep -q '# changed' '$SB/ukit/squad/bots/dev/SOUL.md' && ! ls -d '$SB'/ukit.bak-* && [ ! -e '$SB/ukit.new' ]"
sb_release "$SB/r2" v1.3.0
check "update: apply installs the new kit with its release's binary" \
  "sb_upd v1.3.0 '$SB/r2' apply | grep -q UPDATED && grep -q '# changed' '$SB/ukit/squad/bots/dev/SOUL.md' && [ \"\$('$SB/ukit/bin/squad' version)\" = v1.3.0 ] && [ \"\$(cat '$SB/ukit/.kit-version')\" = v1.3.0 ]"
echo "# again" >> "$SB/unew/squad/bots/dev/SOUL.md"
check "update: a new kit whose release has no binary updates on Python, the old binary not kept" \
  "sb_upd v1.4.0 '$SB/empty' apply | grep -q UPDATED && grep -q '# again' '$SB/ukit/squad/bots/dev/SOUL.md' && [ ! -e '$SB/ukit/bin/squad' ]"

# render.py: the kit's binary goes into the squad's home, and goes away with it.
mkdir -p "$SB/ld"; cp -R "$KIT/examples/la-douloureuse/.factory" "$SB/ld/"
check "render: copies <kit>/bin/squad into <home>/bin/squad" \
  "python3 '$SB/kit/squad/render.py' --project '$SB/ld' --out '$SB/out' >/dev/null && cmp -s '$SB/kit/bin/squad' '$SB/out/bin/squad' && [ -x '$SB/out/bin/squad' ]"
check "render: a kit without a binary removes the one of an earlier render" \
  "python3 '$SB/k2/squad/render.py' --project '$SB/ld' --out '$SB/out' >/dev/null && [ ! -e '$SB/out/bin/squad' ] && [ -f '$SB/out/forge.py' ]"

# forge.py hands every call over to bin/squad, next to it.
H="$SB/h"; mkdir -p "$H/bin" "$SB/gh"
cp "$KIT"/squad/{forge,forge_gitlab,comments,deps,owner,split}.py "$H/"
cp "$SB/kit/bin/squad" "$H/bin/squad"
printf '#!/usr/bin/env bash\necho "gh $*" >> "%s/gh.log"\necho "{\\"number\\": 3}"\n' "$SB" > "$SB/gh/gh"; chmod +x "$SB/gh/gh"
echo '{"type": "github", "url": "https://github.com"}' > "$H/forge.json"
sb_forge() { (cd "$SB" && env -u SQUAD_FORGE_PYTHON SQUAD_HOME=/elsewhere PATH="$SB/gh:$PATH" SB_LOG="$SB/sq.log" "$@" python3 "$H/forge.py" issue-view -R o/r 3 > "$SB/f.out" 2>&1 && echo 0 > "$SB/f.rc" || echo $? > "$SB/f.rc"); }
rm -f "$SB/sq.log" "$SB/gh.log"; sb_forge
check "handover: forge.py runs 'bin/squad forge <same arguments>', its exit code passed through" \
  "[ \"\$(cat '$SB/f.rc')\" = 7 ] && [ \"\$(sed -n '2,\$p' '$SB/sq.log' | tr '\n' ' ')\" = 'forge issue-view -R o/r 3 ' ] && [ ! -e '$SB/gh.log' ]"
check "handover: the binary's home is forge.py's folder, whatever SQUAD_HOME said" \
  "[ \"\$(head -n1 '$SB/sq.log')\" = 'home=$H' ]"
echo '{"type": "gitlab", "url": "https://gitlab.example.com"}' > "$H/forge.json"
rm -f "$SB/sq.log"; sb_forge
check "handover: on GitLab too" \
  "[ \"\$(cat '$SB/f.rc')\" = 7 ] && grep -qx 'issue-view' '$SB/sq.log'"
echo '{"type": "github", "url": "https://github.com"}' > "$H/forge.json"
rm -f "$SB/sq.log" "$SB/gh.log"; sb_forge SQUAD_FORGE_PYTHON=1
check "handover: SQUAD_FORGE_PYTHON=1 runs forge.py's own code" \
  "[ \"\$(cat '$SB/f.rc')\" = 0 ] && [ ! -e '$SB/sq.log' ] && grep -q '^gh issue view 3 -R o/r' '$SB/gh.log'"
# The Python fallback on GitLab (#59 step 1b: the forge.py suites are gone, the Go contract
# tests cover the verbs; this only checks that forge_gitlab.py still runs).
printf '#!/usr/bin/env bash\necho "glab $*" >> "%s/glab.log"\necho "{}"\n' "$SB" > "$SB/gh/glab"; chmod +x "$SB/gh/glab"
echo '{"type": "gitlab", "url": "https://gitlab.example.com"}' > "$H/forge.json"
rm -f "$SB/sq.log" "$SB/glab.log"; sb_forge SQUAD_FORGE_PYTHON=1
check "handover: SQUAD_FORGE_PYTHON=1 runs forge.py's own code on GitLab too (glab api, no binary)" \
  "[ ! -e '$SB/sq.log' ] && grep -q '^glab api --hostname gitlab.example.com https://gitlab.example.com/api/v4/projects/o%2Fr/issues/3$' '$SB/glab.log'"
echo '{"type": "github", "url": "https://github.com"}' > "$H/forge.json"
chmod -x "$H/bin/squad"; rm -f "$SB/sq.log" "$SB/gh.log"; sb_forge
check "handover: a binary that cannot be run (not executable) falls back to Python" \
  "[ \"\$(cat '$SB/f.rc')\" = 0 ] && [ ! -e '$SB/sq.log' ] && grep -q '^gh issue view' '$SB/gh.log'"
printf '\x7fELF-not-for-this-machine' > "$H/bin/squad"; chmod +x "$H/bin/squad"; rm -f "$SB/gh.log"; sb_forge
check "handover: a binary built for another platform falls back to Python" \
  "[ \"\$(cat '$SB/f.rc')\" = 0 ] && grep -q '^gh issue view' '$SB/gh.log'"
rm -f "$H/bin/squad" "$SB/gh.log"; sb_forge
check "handover: no binary, forge.py's own code" \
  "[ \"\$(cat '$SB/f.rc')\" = 0 ] && grep -q '^gh issue view' '$SB/gh.log'"
cp "$SB/kit/bin/squad" "$H/bin/squad"
check "handover: importing forge.py (render.py's names) runs nothing" \
  "(cd '$SB' && env -u SQUAD_FORGE_PYTHON SB_LOG='$SB/imp.log' python3 -c 'import sys; sys.path.insert(0, sys.argv[1]); import forge; forge.GitHub; forge.gitlab_url_ok' '$H') && [ ! -e '$SB/imp.log' ]"
