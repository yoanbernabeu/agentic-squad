# Acceptance tests for #86: every script of install/ and squad/ is executable in the git index,
# the mode a release ships. Sourced by tests/test.sh, which provides KIT, TMP and check.
# Spec: specs/86-squad-binary-executable.md

echo "The kit's scripts are executable (#86)"
XM="$TMP/xm"; mkdir -p "$XM"

# xm_here COMMAND...: without the variables that point git at another repository or index (a hook
# sets them), so that git reads and writes only the repository it is given.
xm_here() { env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_PREFIX -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY "$@"; }

# xm_modes REPO: the scripts are the tracked files directly in install/ and squad/ ending in .sh.
# Prints the path of each one whose index mode is not 100755, one per line, and a folder that has
# no script. Exit 0 when it prints nothing, else 1.
xm_modes() {
  local e p f bad=0 found=" "
  while IFS= read -r -d '' e; do
    p="${e#*$'\t'}"
    case "$p" in
      install/*/* | squad/*/*) continue ;;
      install/*.sh | squad/*.sh) found="$found${p%%/*} " ;;
      *) continue ;;
    esac
    case "$e" in "100755 "*) ;; *) printf '%s\n' "$p"; bad=1 ;; esac
  done < <(xm_here git -C "$1" ls-files -s -z)
  for f in install squad; do
    case "$found" in *" $f "*) ;; *) echo "no script found in $f/"; bad=1 ;; esac
  done
  return "$bad"
}
# xm_fails LINE: xm_modes fails on the throwaway repository and prints LINE, nothing else.
xm_fails() { local out; ! out="$(xm_modes "$XM/kit")" && [ "$out" = "$1" ]; }

# --- AC1 --------------------------------------------------------------------------------------
xm_modes "$KIT" > "$XM/ac1.out" 2>&1 || sed 's/^/    git index, not 100755 or missing: /' "$XM/ac1.out"
check "#86 AC1 — every script directly in install/ and squad/ is 100755 in the kit's git index, at least one in each" \
  "xm_modes '$KIT'"

# --- AC2 --------------------------------------------------------------------------------------
# The throwaway repository: the kit's files and two scripts added later, tracked in its index (no
# commit, so no identity). It reads no user or system git config, runs no hook, and
# core.fileMode=false makes `git add` ignore the working tree's modes.
xm_git() {
  xm_here env -u GIT_CONFIG_PARAMETERS -u GIT_CONFIG_COUNT GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null \
    git -C "$XM/kit" -c core.fileMode=false -c core.hooksPath=/dev/null -c core.excludesFile=/dev/null \
    -c core.attributesFile=/dev/null "$@"
}
mkdir -p "$XM/kit"
(cd "$KIT" && xm_here git ls-files -z -co --exclude-standard | xargs -0 tar -cf -) | tar -xf - -C "$XM/kit"
for f in install squad; do printf '#!/usr/bin/env bash\necho new\n' > "$XM/kit/$f/new-script.sh"; done
xm_git init -q --template= && xm_git add -A
XM_ALL=()
for f in "$XM/kit"/install/*.sh "$XM/kit"/squad/*.sh; do XM_ALL+=("${f#"$XM/kit/"}"); done
chmod +x "${XM_ALL[@]/#/$XM/kit/}"
xm_git update-index --chmod=+x -- "${XM_ALL[@]}"
check "#86 AC2 — on a throwaway copy of the kit with every script at 100755, the check of AC1 passes" "xm_modes '$XM/kit'"
# xm_lost PATH: PATH loses the bit in the index only, the check names it, then passes once restored.
xm_lost() {
  local rc=0
  xm_git update-index --chmod=-x -- "$1"
  { [ -x "$XM/kit/$1" ] && xm_fails "$1"; } || rc=1
  xm_git update-index --chmod=+x -- "$1"
  xm_modes "$XM/kit" && return "$rc"
}
for f in "${XM_ALL[@]}"; do
  check "#86 AC2 — $f at 100644 in the index, still executable on disk: the check fails and names it, then passes once restored" \
    "xm_lost '$f'"
done
# A script that is only on disk (untracked), or in a subfolder, is not one of the folder's scripts.
for f in install squad; do
  cp "$XM/kit/.git/index" "$XM/index"
  mkdir -p "$XM/kit/$f/sub"; echo '#!/usr/bin/env bash' > "$XM/kit/$f/sub/nested.sh"
  xm_git add -- "$f/sub/nested.sh"
  check "#86 AC2 — a script in a subfolder of $f/ is not read, whatever its mode" "xm_modes '$XM/kit'"
  xm_git rm -q --cached -- ":(glob)$f/*.sh"
  check "#86 AC2 — no script tracked directly in $f/: the check fails and says so" "xm_fails 'no script found in $f/'"
  cp "$XM/index" "$XM/kit/.git/index"
done

# --- AC3 --------------------------------------------------------------------------------------
# xm.py FILE: an entry under a `## ` heading holds the four items of criterion 3. An entry is one
# top-level `- ` bullet with its continuation lines, whitespace normalised.
cat > "$XM/xm.py" <<'PY'
import re, sys

entries, cur, on, blank = [], None, False, False
for l in open(sys.argv[1], encoding="utf-8").read().split("\n"):
    if l.startswith("#"):
        on, cur = on or l.startswith("## "), None
    elif on and l.startswith("- "):
        cur = [l]
        entries.append(cur)
    elif cur is not None and l.strip():
        if blank and not l[0].isspace():
            cur = None  # a new paragraph, outside the bullet
        else:
            cur.append(l)
    blank = not l.strip()
entries = [" ".join(" ".join(e).split()) for e in entries]

LINK = r"https://github\.com/yoanbernabeu/agentic-squad/issues/86(?!\d)"
WANT = {"Permission denied": r"Permission denied",
        "~/agentic-squad/install/squad-binary.sh": r"~/agentic-squad/install/squad-binary\.sh\b",
        "again": r"\bagain\b"}
linked = [e for e in entries if re.search(LINK, e)]
if not linked:
    sys.exit("no entry links issues/86")
missing = [[n for n, rx in WANT.items() if not re.search(rx, e)] for e in linked]
if all(missing):
    sys.exit(f"the entry that links issues/86 lacks: {missing[0]}")
PY
python3 "$XM/xm.py" "$KIT/CHANGELOG.md" 2> "$XM/ac3.out" || sed 's/^/    CHANGELOG.md: /' "$XM/ac3.out"
check "#86 AC3 — one CHANGELOG.md entry links issues/86 and tells owners who got 'Permission denied' to run ~/agentic-squad/install/squad-binary.sh again" \
  "python3 '$XM/xm.py' '$KIT/CHANGELOG.md'"

# Controls on samples: xm_log HEADING LINE...: a changelog with these lines under HEADING.
xm_log() { printf '# Changelog\n\n%s\n\n### Fixed\n' "$1" > "$XM/log.md"; printf '%s\n' "${@:2}" >> "$XM/log.md"; python3 "$XM/xm.py" "$XM/log.md"; }
XM_L='([#86](https://github.com/yoanbernabeu/agentic-squad/issues/86))'
XM_T1='- The script runs. If you got `Permission'; XM_T2='  denied`, run `~/agentic-squad/install/squad-binary.sh`'
check "#86 AC3 — control: an entry wrapped over several lines passes, under [Unreleased] or a release" \
  "xm_log '## [Unreleased]' \"\$XM_T1\" \"\$XM_T2\" '  again.' \"  \$XM_L\" && xm_log '## [9.9.9] - 2030-01-01' \"\$XM_T1\" \"\$XM_T2\" '  again.' \"  \$XM_L\""
check "#86 AC3 — control: issues/860, the items split over two entries, or 'against' for 'again' do not pass" \
  "! xm_log '## [Unreleased]' \"\$XM_T1\" \"\$XM_T2\" '  again.' \"  \${XM_L/86))/860))}\" && ! xm_log '## [Unreleased]' \"\$XM_T1\" \"\$XM_T2\" '  again.' \"- Another. \$XM_L\" && ! xm_log '## [Unreleased]' \"\$XM_T1\" \"\$XM_T2\" '  against.' \"  \$XM_L\""
