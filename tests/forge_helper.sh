# Acceptance tests for #33: one forge helper (squad/forge.py) for every GitHub call of the squad.
# Sourced by tests/test.sh after tests/squads_apart.sh. Uses KIT, TMP, check/ok/ko, the example
# rendered in $TMP/out, the template rendered in $TMP/out2, the #16 helpers ($C, fx, $C/bin/gh,
# $C/noshell.py, $C/spy.py, $C/scan.py, scan_out) and the #24 stubs and helpers ($SA, sa_home,
# sa_sh, sa_c, sa_rc, sa_out, sa_err). Spec: specs/33-forge-helper.md. No network.
# AC numbers below are the spec's criteria; every check name starts with "#33".

echo "One forge helper (#33)"
FG="$TMP/fg"; mkdir -p "$FG/bin" "$FG/run" "$FG/nogh"
FH="$KIT/squad/forge.py"
FG_R=yoanbernabeu/la-douloureuse
FG_JSON='{"type": "github", "url": "https://github.com"}'

# --- The fake gh ------------------------------------------------------------------------------
# One record per call in $FG_LOG: each argument on its own line, then `---END---`. Prints the file
# $FG_STDOUT on stdout and $FG_STDERR on stderr (when set), exits with $FG_RC (0 by default).
# FG_STDIN=<file>: copies its stdin there. FG_WAIT=<file>: prints "first", waits (5 s at most) for
# <file> to exist, then prints "second" (to see whether its output streams through the helper).
cat > "$FG/bin/gh" <<'STUB'
#!/usr/bin/env bash
{ for a in "$@"; do printf '%s\n' "$a"; done; printf -- '---END---\n'; } >> "${FG_LOG:-/dev/null}"
if [ -n "${FG_STDIN:-}" ]; then cat > "$FG_STDIN"; fi
if [ -n "${FG_WAIT:-}" ]; then
  echo first
  for _ in $(seq 50); do [ -e "$FG_WAIT" ] && break; sleep 0.1; done
  echo second
fi
if [ -n "${FG_STDOUT:-}" ]; then cat "$FG_STDOUT"; fi
if [ -n "${FG_STDERR:-}" ]; then cat "$FG_STDERR" >&2; fi
exit "${FG_RC:-0}"
STUB
chmod +x "$FG/bin/gh"
ln -sf "$(command -v python3)" "$FG/nogh/python3"   # a PATH with python3 and no gh

# fg_home <dir> [forge.json content|-]: a folder holding a copy of the helper (when it exists) and
# of squad/comments.py, and a forge.json (a GitHub home by default; - for none).
fg_home() {
  rm -rf "$1"; mkdir -p "$1"
  if [ -f "$FH" ]; then cp "$FH" "$1/forge.py"; chmod 755 "$1/forge.py"; fi
  cp "$KIT/squad/comments.py" "$1/comments.py"; chmod 755 "$1/comments.py"
  case "${2-$FG_JSON}" in -) ;; *) printf '%s\n' "${2-$FG_JSON}" > "$1/forge.json" ;; esac
}
fg_home "$FG/gh-home"

# fg <case> <home> <args...>: runs `python3 <home>/forge.py <args>` with the fake gh first in PATH.
# FG_STDOUT, FG_STDERR, FG_RC reach the fake gh. Writes $FG/run/<case>.{out,err,rc,log}.
fg() {
  local n="$1" h="$2" rc=0; shift 2
  : > "$FG/run/$n.log"
  FG_LOG="$FG/run/$n.log" PATH="$FG/bin:$PATH" python3 "$h/forge.py" "$@" \
    > "$FG/run/$n.out" 2> "$FG/run/$n.err" < /dev/null || rc=$?
  echo "$rc" > "$FG/run/$n.rc"
}
fg_rc()    { [ "$(cat "$FG/run/$1.rc")" = "$2" ]; }
fg_empty() { [ ! -s "$FG/run/$1.$2" ]; }
# fg_log_is <case> <arg>...: the log holds exactly one call, with exactly these arguments.
fg_log_is() { local n="$1"; shift; cmp -s "$FG/run/$n.log" <(printf '%s\n' "$@"; printf -- '---END---\n'); }

# --- AC2: each verb makes exactly the gh call of today ----------------------------------------
# Fixture bytes, printed unchanged: tabs, quotes, unicode, a blank line, no final newline.
printf 'line one\t"quoted"\n\nunicode: é → ✓\nlast line, no newline' > "$FG/fx.out"
printf 'gh warning: something\nsecond line\n' > "$FG/fx.err"
row=0
# fg_row "<label>" <helper args...> -- <gh argv...>: one table row; exit codes 0, 1, 8 in turn.
fg_row() {
  local label="$1"; shift
  local -a h=() g=()
  while [ "$1" != -- ]; do h+=("$1"); shift; done; shift; g=("$@")
  row=$((row + 1)); local codes=(0 1 8) code
  code=${codes[$((row % 3))]}
  printf '%s\n' "${g[@]}" > "$FG/run/r$row.want"; printf -- '---END---\n' >> "$FG/run/r$row.want"
  FG_STDOUT="$FG/fx.out" FG_STDERR="$FG/fx.err" FG_RC=$code fg "r$row" "$FG/gh-home" "${h[@]}"
  check "#33 AC2 — $label: one gh call with today's argv; stdout, stderr and exit $code passed through" \
    "cmp -s '$FG/run/r$row.want' '$FG/run/r$row.log' && cmp -s '$FG/fx.out' '$FG/run/r$row.out' && cmp -s '$FG/fx.err' '$FG/run/r$row.err' && fg_rc r$row $code"
}
JQ='[.[] | select(any(.labels[]; .name == "human:go" or .name == "human:no-go"))] | length'
fg_row "issue-next with one --with label" \
  issue-next -R o/r --with factory:intake --without factory:in-progress -- \
  issue list -R o/r --state open --search "label:factory:intake -label:factory:in-progress" --json number -q .[0].number
fg_row "issue-next with two --with labels" \
  issue-next -R o/r --with factory:ready-for-spec,factory:spec-changes --without factory:in-progress -- \
  issue list -R o/r --state open --search "label:factory:ready-for-spec,factory:spec-changes -label:factory:in-progress" --json number -q .[0].number
fg_row "issue-count --with factory:needs-human --any human:go,human:no-go" \
  issue-count -R o/r --with factory:needs-human --any human:go,human:no-go -- \
  issue list -R o/r --state open --label factory:needs-human --json labels -q "$JQ"
fg_row "issue-list" \
  issue-list -R o/r -- \
  issue list -R o/r --state open --limit 1000 --json number,labels,body
fg_row "issue-search --label support --search \"export csv\"" \
  issue-search -R o/r --label support --search "export csv" -- \
  issue list -R o/r --label support --search "export csv"
fg_row "issue-search --label support (no --search)" \
  issue-search -R o/r --label support -- \
  issue list -R o/r --label support
fg_row "issue-view" \
  issue-view -R o/r 7 -- \
  issue view 7 -R o/r --json number,title,body,author,labels,state
fg_row "issue-labels --add" \
  issue-labels -R o/r 7 --add factory:in-progress -- \
  issue edit 7 -R o/r --add-label factory:in-progress
fg_row "issue-labels --remove two labels --add one" \
  issue-labels -R o/r 7 --remove factory:spec-review,factory:in-progress --add factory:gate -- \
  issue edit 7 -R o/r --remove-label factory:spec-review,factory:in-progress --add-label factory:gate
fg_row "issue-labels --remove" \
  issue-labels -R o/r 7 --remove human:go -- \
  issue edit 7 -R o/r --remove-label human:go
fg_row "issue-body --body-file" \
  issue-body -R o/r 7 --body-file /tmp/b.md -- \
  issue edit 7 -R o/r --body-file /tmp/b.md
fg_row "issue-close --reason not-planned" \
  issue-close -R o/r 7 --reason not-planned -- \
  issue close 7 -R o/r --reason "not planned"
fg_row "issue-close --reason completed" \
  issue-close -R o/r 7 --reason completed -- \
  issue close 7 -R o/r --reason completed
fg_row "cr-view" \
  cr-view -R o/r 9 -- \
  pr view 9 -R o/r --json number,title,body,author,labels,state,headRefName,isDraft
fg_row "cr-diff" \
  cr-diff -R o/r 9 -- \
  pr diff 9 -R o/r
fg_row "cr-checks" \
  cr-checks -R o/r 9 -- \
  pr checks 9 -R o/r
fg_row "cr-checks --watch" \
  cr-checks -R o/r 9 --watch -- \
  pr checks 9 -R o/r --watch
fg_row "cr-ready" \
  cr-ready -R o/r 9 -- \
  pr ready 9 -R o/r
fg_row "cr-merge --method rebase" \
  cr-merge -R o/r 9 --method rebase -- \
  pr merge 9 -R o/r --rebase --delete-branch
fg_row "cr-create --draft" \
  cr-create -R o/r --base main --head factory/33-forge-helper --title "docs: add spec for #33" --body-file /tmp/pr.md --draft -- \
  pr create -R o/r --base main --head factory/33-forge-helper --title "docs: add spec for #33" --body-file /tmp/pr.md --draft
fg_row "cr-create without --draft" \
  cr-create -R o/r --base main --head factory/33-x --title T --body-file /tmp/pr.md -- \
  pr create -R o/r --base main --head factory/33-x --title T --body-file /tmp/pr.md
fg_row "release-create" \
  release-create -R o/r v1.2.3 --notes-file /tmp/n.md -- \
  release create v1.2.3 -R o/r --notes-file /tmp/n.md
fg_row "run-watch" \
  run-watch -R o/r 4242 -- \
  run watch 4242 -R o/r
fg_row "label-create" \
  label-create -R o/r factory:gate --color 5319e7 --description "Checkpoint: the gatekeeper applies the policy" -- \
  label create factory:gate -R o/r --color 5319e7 --description "Checkpoint: the gatekeeper applies the policy" --force
# The "Also" sentence of criterion 2.
fg_row "issue-next with three --with labels joins them with ','" \
  issue-next -R o/r --with a,b,c --without factory:in-progress -- \
  issue list -R o/r --state open --search "label:a,b,c -label:factory:in-progress" --json number -q .[0].number
fg_row "issue-count with one --any label" \
  issue-count -R o/r --with factory:needs-human --any human:go -- \
  issue list -R o/r --state open --label factory:needs-human --json labels -q '[.[] | select(any(.labels[]; .name == "human:go"))] | length'
fg_row "issue-count with three --any labels, in the order given" \
  issue-count -R o/r --with x --any c,a,b -- \
  issue list -R o/r --state open --label x --json labels -q '[.[] | select(any(.labels[]; .name == "c" or .name == "a" or .name == "b"))] | length'
fg_row "cr-merge --method merge" \
  cr-merge -R o/r 9 --method merge -- \
  pr merge 9 -R o/r --merge --delete-branch
fg_row "cr-merge --method squash" \
  cr-merge -R o/r 9 --method squash -- \
  pr merge 9 -R o/r --squash --delete-branch
fg_row "label-create --description \"\" passes an empty description" \
  label-create -R o/r x --color 00ff00 --description "" -- \
  label create x -R o/r --color 00ff00 --description "" --force

# --- AC3: trusted comments go through the helper, same trust rule ------------------------------
# fg_cm <case> <kind> <n>: in $C/<case>/fx (the #16 stub gh's fixtures), runs comments.py, then
# forge.py comments, from the same GitHub home; both outputs land in $FG/run/<case>.{cm,fg}.*.
fg_cm() {
  local cs="$1" d="$C/$1" w rc; shift
  local -a cmd
  for w in cm fg; do
    : > "$FG/run/$cs.$w.log"; rc=0
    if [ $w = cm ]; then cmd=("$FG/gh-home/comments.py" -R o/r "$@"); else cmd=("$FG/gh-home/forge.py" comments -R o/r "$@"); fi
    GH_LOG="$FG/run/$cs.$w.log" GH_FIXTURES="$d/fx" PATH="$C/bin:$PATH" python3 "${cmd[@]}" \
      > "$FG/run/$cs.$w.out" 2> "$FG/run/$cs.$w.err" || rc=$?
    echo "$rc" > "$FG/run/$cs.$w.rc"
  done
}
fg_same_cm() {
  local x; for x in out err rc log; do cmp -s "$FG/run/$1.cm.$x" "$FG/run/$1.fg.$x" || return 1; done
  [ -f "$FH" ]
}
# fg_fx <case> <kind> <n> <from case> <from n>: copy #16 fixtures, renumbered.
fg_fx() {
  mkdir -p "$C/$1/fx"
  local f; for f in "$C/$4/fx/"*; do
    case "$f" in *"_$5_"*|*"_$5") cp "$f" "$C/$1/fx/$(basename "$f" | sed "s/_$5_/_$3_/; s/_$5\$/_$3/")" ;; esac
  done
}
# Mix of trusted and untrusted authors.
fg_fx fgmixi issue 7 ac2 7;  fg_cm fgmixi issue 7
fg_fx fgmixp pr 7 ac6 9;     fg_cm fgmixp pr 7
# No trusted comment.
fg_fx fgnonei issue 7 ac3 7; fg_cm fgnonei issue 7
fg_fx fgnonep pr 7 ac11 9;   fg_cm fgnonep pr 7
# gh fails (exit 1).
fg_fx fgfaili issue 7 ac2 7; echo 1 > "$C/fgfaili/fx/repos_o_r_issues_7_comments.exit"; fg_cm fgfaili issue 7
fg_fx fgfailp pr 7 ac6 9;    echo 1 > "$C/fgfailp/fx/repos_o_r_pulls_7_reviews.exit"; fg_cm fgfailp pr 7
# An invalid JSON page.
fg_fx fgbadi issue 7 ac2 7;  printf '[{"body": "x"' > "$C/fgbadi/fx/repos_o_r_issues_7_comments"; fg_cm fgbadi issue 7
fg_fx fgbadp pr 7 ac6 9;     printf '[{"body": "x"' > "$C/fgbadp/fx/repos_o_r_pulls_7_comments"; fg_cm fgbadp pr 7
for cs in fgmixi:"issue, trusted and untrusted authors" fgmixp:"pr, trusted and untrusted authors" \
          fgnonei:"issue, no trusted comment" fgnonep:"pr, no trusted comment" \
          fgfaili:"issue, gh fails (exit 1)" fgfailp:"pr, gh fails (exit 1)" \
          fgbadi:"issue, invalid JSON page" fgbadp:"pr, invalid JSON page"; do
  check "#33 AC3 — forge.py comments = comments.py (${cs#*:}): same stdout, stderr, exit code and gh log" "fg_same_cm ${cs%%:*}"
done
check "#33 AC3 — control: the parity cases are not all alike (mix prints comments, failure exits 1)" \
  "[ -s '$FG/run/fgmixi.cm.out' ] && [ -s '$FG/run/fgmixp.cm.out' ] && [ \"\$(cat '$FG/run/fgfaili.cm.rc')\" = 1 ] && [ \"\$(cat '$FG/run/fgbadp.cm.rc')\" = 1 ] && grep -qx 'No comments from trusted authors.' '$FG/run/fgnonei.cm.out'"
# #63: a failing snapshot check prints its diff just after its ✗ line (tests/snapshot_diff.py).
SNAP="$KIT/tests/snapshot_diff.py"
snap_after() { [ "$fail" = "$1" ] || { shift; "$@" || true; }; }
f0=$fail
check "#33 AC3 — squad/comments.py is byte-identical to main at 2d6397d" \
  "python3 '$SNAP' file '$KIT' squad/comments.py"
snap_after "$f0" python3 "$SNAP" file "$KIT" squad/comments.py

# --- AC4: usage errors call nothing -----------------------------------------------------------
u=0
fg_usage() { # label, args... (in a GitHub home, then in a home with a broken forge.json)
  u=$((u + 1)); local label="$1"; shift
  fg "u$u" "$FG/gh-home" "$@"
  check "#33 AC4 — usage error ($label): exit 2, empty stdout, 'forge: ' then 'usage: forge.py' on stderr, no gh call" \
    "fg_rc u$u 2 && fg_empty u$u out && fg_empty u$u log && [ \"\$(sed -n 1p '$FG/run/u$u.err' | cut -c1-7)\" = 'forge: ' ] && sed -n 2p '$FG/run/u$u.err' | grep -q '^usage: forge.py'"
}
fg_usage "no argument"
fg_usage "unknown verb issue-delete" issue-delete -R o/r 7
fg_usage "no -R" cr-diff 9
fg_usage "-R not right after the verb" cr-diff 9 -R o/r
fg_usage "bad repo o" cr-diff -R o 9
fg_usage "bad repo o/r/x" cr-diff -R o/r/x 9
fg_usage "bad repo ../r" cr-diff -R ../r 9
for n in 0 07 -1 x; do fg_usage "bad number $n" issue-view -R o/r "$n"; done
fg_usage "bad run id 0" run-watch -R o/r 0
fg_usage "issue-body without --body-file" issue-body -R o/r 7
fg_usage "cr-create without --base" cr-create -R o/r --head factory/1-x --title T --body-file /tmp/pr.md
fg_usage "unknown option cr-diff --color" cr-diff -R o/r 9 --color
fg_usage "option value starting with - (--title -x)" cr-create -R o/r --base main --head factory/1-x --title -x --body-file /tmp/pr.md
fg_usage "option value starting with - (--description -x, criterion 1)" label-create -R o/r x --color 00ff00 --description -x
fg_usage "bad label --add \"a b\"" issue-labels -R o/r 7 --add "a b"
fg_usage "bad label --add 'a\"b'" issue-labels -R o/r 7 --add 'a"b'
fg_usage "bad label --with \"\"" issue-next -R o/r --with "" --without factory:in-progress
fg_usage "issue-labels with neither --add nor --remove" issue-labels -R o/r 7
fg_usage "--reason later" issue-close -R o/r 7 --reason later
fg_usage "--method fast" cr-merge -R o/r 9 --method fast
fg_usage "tag 1.2.3" release-create -R o/r 1.2.3 --notes-file /tmp/n.md
fg_usage "tag v1.2" release-create -R o/r v1.2 --notes-file /tmp/n.md
fg_usage "colour ff00" label-create -R o/r x --color ff00 --description d
fg_usage "colour #5319e7" label-create -R o/r x --color '#5319e7' --description d
fg_usage "an extra argument" cr-diff -R o/r 9 10

# --- AC1: grammar (what AC2 and AC4 do not already cover) -------------------------------------
fg_ok1() { # label, gh argv (space-free words), helper args...: accepted, passed through unchanged
  local label="$1" want="$2"; shift 2
  u=$((u + 1)); fg "g$u" "$FG/gh-home" "$@"
  check "#33 AC1 — $label: accepted, one gh call with the value unchanged" "fg_rc g$u 0 && fg_log_is g$u $want"
}
fg_bad1() { # label, helper args...: refused like a usage error, no gh call
  local label="$1"; shift
  u=$((u + 1)); fg "g$u" "$FG/gh-home" "$@"
  check "#33 AC1 — $label: refused, exit 2, empty stdout, 'forge: ' then 'usage: forge.py' on stderr, no gh call" \
    "fg_rc g$u 2 && fg_empty g$u out && fg_empty g$u log && [ \"\$(sed -n 1p '$FG/run/g$u.err' | cut -c1-7)\" = 'forge: ' ] && sed -n 2p '$FG/run/g$u.err' | grep -q '^usage: forge.py'"
}
fg_ok1 "repo with dots, dashes and underscores (o.x-y_z/r.e-p)" "pr diff 9 -R o.x-y_z/r.e-p" cr-diff -R o.x-y_z/r.e-p 9
fg_ok1 "number 1" "issue view 1 -R o/r --json number,title,body,author,labels,state" issue-view -R o/r 1
fg_ok1 "number 10" "issue view 10 -R o/r --json number,title,body,author,labels,state" issue-view -R o/r 10
fg_ok1 "run id 10" "run watch 10 -R o/r" run-watch -R o/r 10
fg_bad1 "repo part . (./r)" cr-diff -R ./r 9
fg_bad1 "repo part .. (o/..)" cr-diff -R o/.. 9
fg_bad1 "repo part . (o/.)" cr-diff -R o/. 9
fg_bad1 "label list with an empty element (--add a,,b)" issue-labels -R o/r 7 --add a,,b
fg_bad1 "label list with a trailing comma (--remove a,)" issue-labels -R o/r 7 --remove a,
fg_bad1 "comma-only label value (--with ,)" issue-next -R o/r --with , --without factory:in-progress
fg_bad1 "label with a tab (--any 'a<TAB>b')" issue-count -R o/r --with x --any $'a\tb'
fg_bad1 "the verb must come first (-R o/r cr-diff 9)" -R o/r cr-diff 9
fg_bad1 "an option without its value (--method last)" cr-merge -R o/r 9 --method

# --- AC5: the forge comes from the config, never guessed --------------------------------------
fg_home "$FG/badcfg" '{"type": "gitlab", "url": "https://gitlab.com"}'
fg ac5usage "$FG/badcfg" cr-diff -R o 9
check "#33 AC5 — a usage error with a bad forge.json exits 2 (arguments are checked first), no gh call" \
  "fg_rc ac5usage 2 && fg_empty ac5usage log && sed -n 1p '$FG/run/ac5usage.err' | grep -q '^forge: '"
k=0
fg_cfg() { # label, forge.json content (- for none), [type to name]
  k=$((k + 1)); local h="$FG/cfg$k"; fg_home "$h" "$2"
  fg "c$k" "$h" cr-diff -R o/r 9
  local more=""
  if [ $# -ge 3 ]; then more=" && grep -qF -- '$3' '$FG/run/c$k.err' && grep -qw github '$FG/run/c$k.err'"; fi
  check "#33 AC5 — forge.json $1: exit 3, empty stdout, one 'forge: ' line naming the forge.json path${3:+, the type and github}, no gh call" \
    "fg_rc c$k 3 && fg_empty c$k out && fg_empty c$k log && [ \"\$(wc -l < '$FG/run/c$k.err')\" = 1 ] && grep -q '^forge: ' '$FG/run/c$k.err' && { grep -qF '$h/forge.json' '$FG/run/c$k.err' || grep -qF \"\$(realpath '$h')/forge.json\" '$FG/run/c$k.err'; }$more"
}
fg_cfg "missing" -
fg_cfg "not valid JSON" '{"type": "github",'
fg_cfg "not an object" '["github", "https://github.com"]'
fg_cfg "with no type" '{"url": "https://github.com"}'
# #45 (criterion 23) changes this check: gitlab is a supported type now. This home has no
# forge_gitlab.py, so #45 AC24 applies: exit 3, one 'forge: ' line naming it, no gh call.
fg_home "$FG/cfg-gitlab" '{"type": "gitlab", "url": "https://gitlab.com"}'
fg cgitlab "$FG/cfg-gitlab" cr-diff -R o/r 9
check "#33 AC5 — forge.json type gitlab in a home without forge_gitlab.py (#45 AC24): exit 3, empty stdout, one 'forge: ' line naming forge_gitlab.py, no gh call" \
  "fg_rc cgitlab 3 && fg_empty cgitlab out && fg_empty cgitlab log && [ \"\$(wc -l < '$FG/run/cgitlab.err')\" = 1 ] && grep -q '^forge: .*forge_gitlab\.py' '$FG/run/cgitlab.err'"
fg_cfg "type forgejo" '{"type": "forgejo", "url": "https://github.com"}' forgejo
fg_cfg "type GitHub" '{"type": "GitHub", "url": "https://github.com"}' GitHub
fg_cfg "type \"\"" '{"type": "", "url": "https://github.com"}' 'github'
fg_cfg "github with url https://github.example.com" '{"type": "github", "url": "https://github.example.com"}'
fg_cfg "github with url http://github.com" '{"type": "github", "url": "http://github.com"}'
fg_cfg "github with url https://github.com/" '{"type": "github", "url": "https://github.com/"}'

# --- AC6: the helper is safe to run -----------------------------------------------------------
check "#33 AC6 — squad/forge.py starts with #!/usr/bin/env python3 and is executable" "[ -x '$FH' ] && head -n1 '$FH' | grep -qx '#!/usr/bin/env python3'"
check "#33 AC6 — forge.py passes the no-shell scan of #16 AC14 and imports only the standard library" "[ -f '$FH' ] && python3 '$C/noshell.py' '$FH'"
: > "$FG/run/spy.shell"; : > "$FG/run/spy.log"
check "#33 AC6 — at run time, gh is started with an argv list, without a shell (#16 AC14 run-time check)" \
  "[ -f '$FH' ] && SHELL_LOG='$FG/run/spy.shell' FG_LOG='$FG/run/spy.log' PATH='$FG/bin:$PATH' python3 '$C/spy.py' '$FG/gh-home/forge.py' cr-diff -R o/r 9 && [ ! -s '$FG/run/spy.shell' ] && fg_log_is spy pr diff 9 -R o/r"
printf 'from stdin\n' > "$FG/stdin.txt"; : > "$FG/run/stdin.log"; rm -f "$FG/run/stdin.got"
FG_LOG="$FG/run/stdin.log" FG_STDIN="$FG/run/stdin.got" PATH="$FG/bin:$PATH" python3 "$FG/gh-home/forge.py" cr-checks -R o/r 9 --watch < "$FG/stdin.txt" > /dev/null 2>&1 || true
check "#33 AC6 — gh inherits the helper's stdin" "[ -f '$FH' ] && cmp -s '$FG/stdin.txt' '$FG/run/stdin.got'"
# Streaming: the fake gh prints "first", then waits for a file that is created only once "first"
# has reached the helper's stdout. Captured output would reach it only after gh exits.
fg_stream() { # verb args...
  local o="$FG/run/stream.out" go="$FG/run/stream.go" seen=no pid
  rm -f "$o" "$go"; : > "$FG/run/stream.log"
  FG_LOG="$FG/run/stream.log" FG_WAIT="$go" PATH="$FG/bin:$PATH" python3 "$FG/gh-home/forge.py" "$@" > "$o" 2>&1 < /dev/null &
  pid=$!
  for _ in $(seq 40); do if grep -qx first "$o" 2>/dev/null; then seen=yes; break; fi; sleep 0.1; done
  touch "$go"; wait "$pid" || true
  [ "$seen" = yes ] && grep -qx second "$o"
}
check "#33 AC6 — cr-checks --watch streams gh's output (stdout inherited)" "[ -f '$FH' ] && fg_stream cr-checks -R o/r 9 --watch"
check "#33 AC6 — run-watch streams gh's output (stdout inherited)" "[ -f '$FH' ] && fg_stream run-watch -R o/r 4242"
rc=0; PATH="$FG/nogh" "$FG/nogh/python3" "$FG/gh-home/forge.py" cr-diff -R o/r 9 > "$FG/run/nogh.out" 2> "$FG/run/nogh.err" || rc=$?; echo $rc > "$FG/run/nogh.rc"
check "#33 AC6 — gh not on PATH: exit 1, a 'forge: ' line on stderr, empty stdout" "fg_rc nogh 1 && fg_empty nogh out && grep -q '^forge: ' '$FG/run/nogh.err'"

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
check "#33 AC10 — the 10 automations keep their bots and names, in order" \
  "[ \"\$(yq -r '.automations[] | .bot + \"|\" + .name' '$TMP/out/automations.yaml')\" = \"\$(printf '%s\n' \"\${FG_AUTOS[@]}\")\" ]"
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
FG_PFX="python3 $TMP/out/forge.py "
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
    # their gh calls and verdicts are checked against #41's stateful fake gh (lock_before_start.sh).
    # #61 AC1: the --without list is exactly factory:blocked,factory:needs-human.
    check "#33 AC10 — $name: the precheck is #41's 'issue-take -R $FG_R --any ${fg_takes[$i]} --without factory:blocked,factory:needs-human --lock factory:in-progress' (#61), no pipe" \
      "[ \"\$(cat '$FG/run/p${i}yes.pre')\" = \"\${FG_PFX}issue-take -R $FG_R --any ${fg_takes[$i]} --without factory:blocked,factory:needs-human --lock factory:in-progress\" ]"
    # #71 AC2: the --without list is exactly factory:blocked,factory:human-owned.
    check "#33 AC10 — $name: the precheck is #41's 'issue-take -R $FG_R --any ${fg_takes[$i]} --without factory:blocked,factory:human-owned --lock factory:in-progress' (#71), no pipe" \
      "[ \"\$(cat '$FG/run/p${i}yes.pre')\" = \"\${FG_PFX}issue-take -R $FG_R --any ${fg_takes[$i]} --without factory:blocked,factory:human-owned --lock factory:in-progress\" ]"
  fi
done

# --- AC11: the instructions name the helper's calls -------------------------------------------
cat > "$FG/soul.py" <<'PY'
import pathlib, re, sys
out, repo, what = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
F = f"python3 {out}/forge.py "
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
check "#33 AC11 — the #16 AC18 scan still passes on every rendered SOUL" "python3 '$C/scan.py' '$TMP'/out/bots/*/SOUL.md"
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
  "python3 -c 'import sys; t=open(sys.argv[1]).read(); assert sys.argv[2] in t' '$FG_O2/bots/release/SOUL.md' 'python3 $FG_O2/forge.py cr-merge -R $FG_R <pr> --method squash' && fs2 'no:release:--method rebase'"
check "#33 AC11 — support_label feedback: po gives issue-search --label feedback --search <words>, and no '--label support '" "fs2 po:feedback && fs2 'no:po:--label support '"

# --- AC12: apply.sh creates the labels through the helper -------------------------------------
H12="$(sa_home)"; sa_sh fg12r "$H12" render.sh "$(sa_c plain)"
for r in $SA_ROLES; do mkdir -p "$H12.bots/$r"; done
: > "$H12.log"; sa_sh fg12 "$H12" apply.sh
python3 - "$H12/.squad" "$FG/run/fg12.wantlog" "$FG/run/fg12.wantout" <<'PY' 2>/dev/null || true
import os, sys, yaml
home, log, out = sys.argv[1:]
repo = yaml.safe_load(open(os.path.join(home, "project.yaml")))["repo"]
labels = yaml.safe_load(open(os.path.join(home, "labels.yaml")))["labels"]
with open(log, "w") as f:
    for l in labels:
        f.write("\t".join(["gh", "label", "create", l["name"], "-R", repo, "--color", l["color"],
                           "--description", l["description"], "--force"]) + "\n")
with open(out, "w") as f:
    for n in sorted(os.listdir(os.path.join(home, "bots"))):
        f.write(f"✅ SOUL installed: {n}\n")
    for l in labels:
        f.write(f"🏷️  label: {l['name']}\n")
    f.write(f"Squad applied to {repo}.\n")
PY
check "#33 AC12 — apply.sh: the gh log holds one 'gh label create <name> -R <repo> --color --description --force' per label, in order, nothing else" \
  "[ \$(sa_rc fg12r) = 0 ] && [ -s '$FG/run/fg12.wantlog' ] && cmp -s '$FG/run/fg12.wantlog' <(grep '^gh' '$H12.log')"
check "#33 AC12 — apply.sh prints and exits as today" "[ \$(sa_rc fg12) = 0 ] && cmp -s '$(sa_out fg12)' '$FG/run/fg12.wantout'"
H12b="$(sa_home)"; sa_sh fg12br "$H12b" render.sh "$(sa_c plain)"
for r in $SA_ROLES; do mkdir -p "$H12b.bots/$r"; done
rm -f "$H12b/.squad/forge.py"; : > "$H12b.log"; sa_sh fg12b "$H12b" apply.sh
check "#33 AC12 — forge.py removed: apply.sh exits 1, installs no SOUL.md, makes no gh call" \
  "[ \$(sa_rc fg12br) = 0 ] && [ \$(sa_rc fg12b) = 1 ] && [ -z \"\$(find '$H12b.bots' -name SOUL.md)\" ] && ! grep -q '^gh' '$H12b.log'"
check "#33 AC12 — forge.py removed: an 'apply.sh: ' line on stderr names forge.py and render.sh" \
  "grep '^apply.sh: ' '$(sa_err fg12b)' | grep 'forge.py' | grep -q 'render.sh'"
f0=$fail
check "#33 AC12 — tests/squads_apart.sh is unchanged" \
  "python3 '$SNAP' file '$KIT' tests/squads_apart.sh"
snap_after "$f0" python3 "$SNAP" file "$KIT" tests/squads_apart.sh

# --- AC13: everything else passes -------------------------------------------------------------
none_failed "#33 AC13 — every check of tests/test.sh before this one passes"
