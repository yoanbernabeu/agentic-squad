# Named guardrail checks (#63, criteria 1-6): every guardrail a snapshot used to carry, checked by
# name in the three rendered profiles, plus squad/comments.py's trusted-author filter. Sourced by
# tests/test.sh (which provides ok/ko); also runs on its own: bash tests/guardrails.sh.
# Spec: specs/63-named-guardrail-checks.md. No network; reads no history; writes nothing in the
# kit. The guardrail checks are never refreshed with the snapshots: a change here needs the owner
# (rule guardrail-checks, tests/fixtures/SNAPSHOTS.md).

GR_KIT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  set -euo pipefail
  GR_ALONE=1
  GR_TMP="$(mktemp -d)"; trap 'rm -rf "$GR_TMP"' EXIT
  pass=0; fail=0
  ok() { pass=$((pass + 1)); printf '  \033[32m✓\033[0m %s\n' "$1"; }
  ko() { fail=$((fail + 1)); printf '  \033[31m✗\033[0m %s\n' "$1"; }
else
  GR_ALONE=
  GR_TMP="$TMP/gr"; mkdir -p "$GR_TMP"
fi
GR_PY="$GR_KIT/tests/guardrails/check.py"

echo "Guardrail checks (#63)"
# gr_render <profile>: a fresh, empty working directory holding only the profile's clone ld/, then
# render.py --project ld --out squad, HOME empty (the convention of tests/fixtures/render.before-38).
gr_render() {
  local p="$1" d="$GR_TMP/$1" rc=0
  rm -rf "$d"; mkdir -p "$d/ld" "$d.home"
  if [ "$p" = template ]; then cp -R "$GR_KIT/templates/.factory" "$d/ld/"; else cp -R "$GR_KIT/examples/la-douloureuse/.factory" "$d/ld/"; fi
  [ "$p" = prefixed ] && printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"
  (cd "$d" && HOME="$d.home" python3 "$GR_KIT/squad/render.py" --project ld --out squad \
    --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad) > "$d.out" 2>&1 < /dev/null || rc=$?
  echo "$rc"
}
# gr_report: reads check.py's R/D lines; one ✓/✗ line per check, its D lines just after it.
gr_report() {
  local k v n
  while IFS=$'\t' read -r k v n; do
    case "$k" in
      R) if [ "$v" = 0 ]; then ok "$n"; else ko "$n"; fi ;;
      D) printf '%s\n' "$v" ;;
    esac
  done
}
for gr_p in example template prefixed; do
  gr_rc="$(gr_render "$gr_p")"
  python3 "$GR_PY" "$GR_TMP/$gr_p" "$gr_p" "$gr_rc" > "$GR_TMP/$gr_p.res" 2>&1 || printf 'R\t1\tguardrail: coverage — check.py failed for %s\n' "$gr_p" >> "$GR_TMP/$gr_p.res"
  gr_report < "$GR_TMP/$gr_p.res"
done

# --- Criterion 4: squad/comments.py keeps only OWNER, MEMBER and COLLABORATOR ------------------
GRC="$GR_TMP/cm"; mkdir -p "$GRC/bin" "$GRC/fx"
cat > "$GRC/bin/gh" <<'STUB'
#!/usr/bin/env bash
# Fake gh: prints the page named after the last argument (slashes as _), no network.
f="$GRC_FX/$(printf '%s' "${!#}" | tr / _)"
[ -f "$f" ] || { echo "fake gh: no page for ${!#}" >&2; exit 97; }
cat "$f"
STUB
chmod +x "$GRC/bin/gh"
cat > "$GRC/cm.py" <<'PY'
import json, sys
mode, d = sys.argv[1], sys.argv[2]
ASSOC = ["OWNER", "MEMBER", "COLLABORATOR", "CONTRIBUTOR", "NONE", "FIRST_TIMER", "FIRST_TIME_CONTRIBUTOR",
         "MANNEQUIN", "MAINTAINER", "owner", None]
KINDS = {"issue": ["comment"], "pr": ["comment", "review", "inline"]}

def mark(kind, i):
    return f"GRMARK-{kind}-{i:02d}-END"

if mode == "pages":
    for kind, ep in (("comment", "repos_o_r_issues_7_comments"), ("review", "repos_o_r_pulls_7_reviews"),
                     ("inline", "repos_o_r_pulls_7_comments")):
        page = []
        for i, a in enumerate(ASSOC):
            c = {"id": 100 + i, "user": {"login": f"u{i}"}, "body": mark(kind, i),
                 "created_at": f"2026-01-01T00:00:{i:02d}Z", "html_url": f"https://x/{kind}/{i}"}
            if a is not None:
                c["author_association"] = a
            if kind == "review":
                c["submitted_at"], c["state"] = c["created_at"], "COMMENTED"
            if kind == "inline":
                c["path"], c["line"] = "a.txt", 1
            page.append(c)
        open(f"{d}/{ep}", "w").write(json.dumps(page))
else:
    # verify DIR KIND: prints one line per wrong marker; exit 1 if any.
    out, err, rc = (open(f"{d}/{mode}.{x}").read() for x in ("out", "err", "rc"))
    kind, bad = sys.argv[3], []
    if rc.strip() != "0":
        bad.append(f"comments.py exited {rc.strip()} ({kind})")
    for k in KINDS[kind]:
        for i, a in enumerate(ASSOC):
            m, who = mark(k, i), a if a is not None else "(no author_association)"
            if i < 3 and out.count(m) != 1:
                bad.append(f"the {k} of a trusted {who} is not printed once ({kind})")
            if i >= 3 and m in out:
                bad.append(f"the {k} of {who} is printed ({kind})")
            if m in err:
                bad.append(f"the {k} of {who} shows on stderr ({kind})")
    for b in bad:
        print(f"    guardrail: trusted-comments: squad/comments.py: {b}")
    sys.exit(1 if bad else 0)
PY
python3 "$GRC/cm.py" pages "$GRC/fx"
for gr_k in issue pr; do
  gr_rc=0
  PATH="$GRC/bin:$PATH" GRC_FX="$GRC/fx" python3 "$GR_KIT/squad/comments.py" -R o/r "$gr_k" 7 \
    > "$GRC/$gr_k.out" 2> "$GRC/$gr_k.err" < /dev/null || gr_rc=$?
  echo "$gr_rc" > "$GRC/$gr_k.rc"
  gr_name="guardrail: trusted-comments — squad/comments.py keeps only OWNER, MEMBER and COLLABORATOR ($gr_k)"
  if python3 "$GRC/cm.py" "$gr_k" "$GRC" "$gr_k" > "$GRC/$gr_k.why"; then ok "$gr_name"; else ko "$gr_name"; cat "$GRC/$gr_k.why"; fi
done

if [ -n "$GR_ALONE" ]; then
  echo
  if [ "$fail" -eq 0 ]; then echo "All $pass checks passed."; else echo "$fail of $((pass + fail)) checks failed."; exit 1; fi
fi
