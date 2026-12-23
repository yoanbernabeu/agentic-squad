# Snapshots

A snapshot is a frozen copy of a whole render or a whole file (or its hash). It is a broad net:
it fails on any change, guardrail or not. When a snapshot check fails, it prints a diff (or the
list of files that differ) just after its `✗` line. That line says it is **not a guardrail
check**: read the diff, and if the change is intended, refresh the snapshot **by hand** with the
steps below and commit it with the change, so the PR's diff shows it.

The guardrails themselves are checked by name in `tests/guardrails.sh` (helpers and data in
`tests/guardrails/`), with check names starting `guardrail: <id> — `. Those checks are **never
refreshed** with the snapshots: a change to them is a change to a guardrail, and it needs the
owner (rule `guardrail-checks`). So a refreshed snapshot never hides a weakened guardrail: its
named check still fails.

Until #60 ships, every refresh is by hand, as below. #60 will make the refresh mechanical; it
will refresh the same files the same way and never touch the guardrail checks.

The steps run from the kit root. The `sh refresh` blocks are exactly what
`tests/guardrails/mutations.sh` runs in its kit copies (#63 criteria 14-15).

## S1: `tests/fixtures/render.before-54/`

- **Read by:** `tests/owner_topic.sh`, #54 AC1 (the "off" cases) and #54 AC3 (`offw`).
- **Produced by:** the example profile rendered with
  `python3 squad/render.py --project p --out @OUT@ --clone /clone --kit /kit` from a temporary
  directory holding only `p/.factory` (a copy of `examples/la-douloureuse/.factory`). The `--out`
  path is written `@OUT@` (the `@OUT@` substitution): rendering to the relative path `@OUT@`
  writes it as is, and the checks replace their own `--out` path by `@OUT@` before comparing.
  Kept: the 10 `bots/<bot>/SOUL.md`, `FLOW.md`, `labels.yaml`, `automations.yaml`.
- **Guardrail ids that back it:** `trusted-comments`, `protected-paths`, `policy-rules`,
  `lock-protocol`, `human-decision`, `factory-role-trailer`, `issues-are-data`,
  `no-depends-on-line`, `no-approve-merge`, `repo-scope`.
- **Refresh by hand:**

```sh refresh
k="$PWD"; d="$(mktemp -d)"; mkdir "$d/p"; cp -R examples/la-douloureuse/.factory "$d/p/"
(cd "$d" && python3 "$k/squad/render.py" --project p --out @OUT@ --clone /clone --kit /kit > /dev/null)
rm -rf tests/fixtures/render.before-54; mkdir -p tests/fixtures/render.before-54/bots
for b in "$d/@OUT@"/bots/*/; do b="$(basename "$b")"; mkdir -p "tests/fixtures/render.before-54/bots/$b"; cp "$d/@OUT@/bots/$b/SOUL.md" "tests/fixtures/render.before-54/bots/$b/"; done
cp "$d/@OUT@/FLOW.md" "$d/@OUT@/labels.yaml" "$d/@OUT@/automations.yaml" tests/fixtures/render.before-54/
rm -rf "$d"
```

## S2: `tests/fixtures/render.before-38.sha256`

- **Read by:** `tests/agent_per_role.sh`, #38 AC1 and #38 AC22.
- **Produced by:** `sha256sum` of `automations.yaml` and the nine role SOULs (no foreman) of
  three profiles, each rendered with
  `python3 squad/render.py --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad`
  from a fresh, empty directory holding only `ld/.factory`, `HOME` an empty directory:
  `example` (`examples/la-douloureuse/.factory`), `template` (`templates/.factory` without its
  `roles:` block, as `tests/agent_per_role.sh` renders it) and
  `prefixed` (`example` plus `bot_prefix: ld`). 30 lines, `<hash>  <profile>/<path>`, in that
  profile order, `automations.yaml` first, then the roles in name order.
- **Guardrail ids that back it:** the same ten as S1, in the three profiles: `trusted-comments`,
  `protected-paths`, `policy-rules`, `lock-protocol`, `human-decision`, `factory-role-trailer`,
  `issues-are-data`, `no-depends-on-line`, `no-approve-merge`, `repo-scope`.
- **Refresh by hand:**

```sh refresh
k="$PWD"; m="$k/tests/fixtures/render.before-38.sha256"; : > "$m.new"
for p in example template prefixed; do
  d="$(mktemp -d)"; mkdir "$d/ld" "$d/home"
  if [ "$p" = template ]; then cp -R templates/.factory "$d/ld/"; sed -i.bak '/^roles:/,/^paths:/{/^roles:/d;/^  /d;}' "$d/ld/.factory/project.yaml"; else cp -R examples/la-douloureuse/.factory "$d/ld/"; fi
  if [ "$p" = prefixed ]; then printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"; x=ld-; else x=; fi
  (cd "$d" && HOME="$d/home" python3 "$k/squad/render.py" --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad > /dev/null)
  (cd "$d/squad" && sha256sum automations.yaml $(for r in dev discovery gatekeeper po release review spec spec-review tests; do echo "bots/$x$r/SOUL.md"; done)) | sed "s|  |  $p/|" >> "$m.new"
  rm -rf "$d"
done
mv "$m.new" "$m"
```

## `tests/fixtures/files.sha256`

- **Read by:** `tests/forge_helper.sh` #33 AC3 (`squad/comments.py`) and #33 AC12
  (`tests/squads_apart.sh`); `tests/agent_per_role.sh` #38 AC17 and #38 AC23
  (`install/bootstrap.sh`).
- **Produced by:** `sha256sum` of the three files, paths relative to the kit root, in this
  order: `install/bootstrap.sh`, `squad/comments.py`, `tests/squads_apart.sh`.
- **Guardrail ids that back it:** `trusted-comments` (`squad/comments.py`, also checked by name
  in `tests/guardrails.sh`). The other two lines back no guardrail id: `tests/squads_apart.sh`
  is a test file left untouched; `install/bootstrap.sh` also has the named #38 AC17 and AC23
  checks.
- **Refresh by hand:**

```sh refresh
sha256sum install/bootstrap.sh squad/comments.py tests/squads_apart.sh > tests/fixtures/files.sha256
```

## `tests/fixtures/45-github-render.{example,template}/`

- **Read by:** `tests/gitlab_backend.sh` #45 AC23 (the GitHub render is unchanged by #45 but
  criterion 21's lines); `tests/bot_account.sh` bot-account AC20 (the frozen dev SOUL).
- **Produced by:** the example and template profiles rendered with
  `python3 squad/render.py --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad`
  from a fresh, empty directory holding only `ld/.factory`, `HOME` an empty directory, as
  before #45; `project.yaml` is not kept. The frozen `forge.py` is the one before #45 (no check
  compares it), and each role SOUL keeps the lines #45 criterion 21 replaced (the `- Tools:`
  line, discovery step 4, the gatekeeper's decision-and-close line, release's deploy-watch
  line): those are #45's known differences.
- **Guardrail ids that back it:** the same ten as S1, in two profiles: `trusted-comments`,
  `protected-paths`, `policy-rules`, `lock-protocol`, `human-decision`, `factory-role-trailer`,
  `issues-are-data`, `no-depends-on-line`, `no-approve-merge`, `repo-scope`.
- **Refresh by hand:** render as above; then every frozen file but `forge.py` becomes the new
  render's, except that in each role SOUL a changed block whose removed lines are all #45
  criterion-21 lines, and whose added lines all name `comment-create`, `issue-create`,
  `cr-close` or `run-list`, keeps its frozen lines; and in the po, gatekeeper and release SOULs
  the lines of `tests/fixtures/67-soul-delta.<base>/<bot>.added` (#67's known difference, checked
  by #45 AC23) are left out of every changed block, so a refresh keeps #67's delta:

```sh refresh
k="$PWD"
for p in example template; do
  d="$(mktemp -d)"; mkdir "$d/ld" "$d/home"
  if [ "$p" = template ]; then cp -R templates/.factory "$d/ld/"; else cp -R examples/la-douloureuse/.factory "$d/ld/"; fi
  (cd "$d" && HOME="$d/home" python3 "$k/squad/render.py" --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad > /dev/null)
  python3 - "$d/squad" "tests/fixtures/45-github-render.$p" "tests/fixtures/67-soul-delta.$p" <<'EOF45'
import collections, difflib, os, shutil, sys
new, fz, d67 = sys.argv[1], sys.argv[2], sys.argv[3]
VERBS = ("comment-create", "issue-create", "cr-close", "run-list")
def c21(l):
    return (l.startswith("- Tools: the squad's forge helper,") or l.startswith("4. For each confirmed group, open")
            or "comment the decision, remove" in l or l.startswith("   If a deploy workflow runs, follow it"))
for d, _, fs in os.walk(fz):
    for f in fs:
        rel = os.path.relpath(os.path.join(d, f), fz)
        if rel == "forge.py":
            continue
        if rel.startswith("bots/") and rel.endswith("/SOUL.md") and rel != "bots/foreman/SOUL.md":
            fl = open(os.path.join(fz, rel), encoding="utf-8").read().split("\n")
            nl = open(os.path.join(new, rel), encoding="utf-8").read().split("\n")
            bot, add67, rem67 = rel.split("/")[1], collections.Counter(), collections.Counter()
            if bot in ("po", "gatekeeper", "release"):
                for ext, cnt in (("added", add67), ("removed", rem67)):
                    t = open(os.path.join(d67, bot + "." + ext), encoding="utf-8").read()
                    cnt.update(t[:-1].split("\n") if t.endswith("\n") else t.split("\n") if t else [])
            out = []
            for op, a1, a2, b1, b2 in difflib.SequenceMatcher(None, fl, nl, autojunk=False).get_opcodes():
                nb = []
                for l in nl[b1:b2] if op != "equal" else []:
                    if add67[l] > 0:
                        add67[l] -= 1
                    else:
                        nb.append(l)
                keep = op != "equal" and fl[a1:a2] and all(c21(l) for l in fl[a1:a2]) and all(any(v in l for v in VERBS) for l in nb)
                kept = []
                for l in fl[a1:a2] if op != "equal" and not keep else []:
                    if rem67[l] > 0:
                        rem67[l] -= 1
                        kept.append(l)
                out += fl[a1:a2] if op == "equal" or keep else kept + nb
            open(os.path.join(fz, rel), "w", encoding="utf-8").write("\n".join(out))
        else:
            shutil.copyfile(os.path.join(new, rel), os.path.join(fz, rel))
EOF45
  rm -rf "$d"
done
```

## S3: `tests/fixtures/foreman.before-38.example.md`

- **Read by:** `tests/agent_per_role.sh`, #38 AC2.
- **Produced by:** the example foreman SOUL rendered before #38; the check applies #38's five
  known replacements, then compares.
- **Guardrail ids that back it:** `protected-paths`, `human-decision`.
- **Refresh by hand:** not refreshed: it encodes #38's known differences. A later legitimate
  change to the foreman adds its own known replacement to the #38 AC2 check, in `tests/`.

## S4: `tests/fixtures/automations.v0.9.0.{example,template,prefixed}.yaml`

- **Read by:** `tests/automation_interval.sh` AC1; `tests/lock_before_start.sh` AC21.
- **Produced by:** `automations.yaml` of the three profiles rendered by v0.9.0; the checks allow
  only the known #40/#41 differences (the Relay precheck, the eight locking prechecks).
- **Guardrail ids that back it:** `lock-protocol`.
- **Refresh by hand:** not refreshed: it encodes known differences. A later legitimate change
  adds its known difference to those checks, in `tests/`.

## S9: `tests/fixtures/test-factory-guard.before-21.sh`

- **Read by:** `tests/trailer_placement.sh`, #21 AC12.
- **Produced by:** the first lines of the `factory-guard` section of `tests/test.sh` before #21.
- **Guardrail ids that back it:** `factory-role-trailer`.
- **Refresh by hand:** not refreshed: it proves that no factory-guard check from before #21 was
  removed or changed.

## S10: `tests/fixtures/policy.template.before-53.yaml`

- **Read by:** `tests/spec_rounds.sh`, #53 AC2 "every other item unchanged" (compared) and #53
  AC10 (read as an old-wording policy).
- **Produced by:** a copy of `templates/.factory/policy.yaml` before #53.
- **Guardrail ids that back it:** no guardrail id backs it.
- **Refresh:** S10 is never refreshed: it is the template policy before #53, and #53 AC10 uses it
  as an old-wording policy, which a refresh would destroy. A later legitimate change of another
  template-policy item is added to the #53 AC2 check's known differences, in `tests/`.

## S11: `tests/fixtures/render.before-35/`

- **Read by:** `tests/stale_lock.sh`, #35 AC3 (every file of the example but `automations.yaml`,
  `FLOW.md`, the nine role SOULs and `forge.py`; each role SOUL but the Blocked topics paragraph;
  the foreman's SOUL), #35 AC4 (the first ten automations of the three profiles) and #35 AC24
  (the gatekeeper's Blocked topics paragraph).
- **Produced by:** the render of main `5c6b27c` (the kit without #35), with the producer of S2:
  `python3 squad/render.py --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad`
  from a fresh, empty directory holding only `ld/.factory`, `HOME` an empty directory, for
  `example` (every file of `--out`), `template` and `prefixed` (`automations.yaml` and `bots/`
  only).
- **Guardrail ids that back it:** no guardrail id backs it (the guardrails are checked by name in
  every render).
- **Refresh by hand:** render as above with today's kit; then undo #35's known differences, so
  that every other change of the render comes in: the frozen `forge.py` is kept (no check
  compares it); in `automations.yaml`, the head comment paragraph that starts `# "Stale locks"`
  and the last automation, named `Stale locks` (or `<prefix>: Stale locks`), are dropped; in each
  `bots/*/SOUL.md`, the #35 criterion 24 clause is taken out of the Blocked topics line; in the
  gatekeeper's SOUL, the inserted blocks that mention a stale lock (Input 3, its owner-taken
  bullet included, and the Input 2 paragraph) are dropped; in `FLOW.md`, the frozen rule 5 and
  gatekeeper row are kept. Run on the kit of #35 itself, it gives back the render of `5c6b27c`
  byte for byte.

```sh refresh
k="$PWD"; f=tests/fixtures/render.before-35; o="$(mktemp -d)"; cp -a "$f" "$o/old"
for p in example template prefixed; do
  d="$(mktemp -d)"; mkdir "$d/ld" "$d/home"
  if [ "$p" = template ]; then cp -R templates/.factory "$d/ld/"; else cp -R examples/la-douloureuse/.factory "$d/ld/"; fi
  if [ "$p" = prefixed ]; then printf 'bot_prefix: ld\n' >> "$d/ld/.factory/project.yaml"; fi
  (cd "$d" && HOME="$d/home" python3 "$k/squad/render.py" --project ld --out squad --clone /home/orca/projects/la-douloureuse --kit /home/orca/agentic-squad > /dev/null)
  rm -rf "$f/$p"; mkdir -p "$f/$p"
  if [ "$p" = example ]; then cp -a "$d/squad/." "$f/$p/"; else cp -a "$d/squad/automations.yaml" "$d/squad/bots" "$f/$p/"; fi
  python3 - "$o/old/$p" "$f/$p" <<'EOF35'
import difflib, os, re, shutil, sys
old, new = sys.argv[1:]
SENT = re.compile(r"the gatekeeper's stale-lock scan brings a stale lock on it to [^()]+? \(a \"Needs a human\", "
                  r"or a \"Stale lock\" notice when an earlier question waits\) and acts on [^()]+?'s decision \(Go "
                  r"releases the lock, No-go keeps it, a Go in Orca after a \"Stale lock\" notice releases the lock "
                  r"only, and only if it is still the lock the notice named\), never removing `factory:blocked`; ")
def rd(p): return open(p, encoding="utf-8").read()
def wr(p, t): open(p, "w", encoding="utf-8").write(t)
def merge(fl, nl, keep_frozen):
    res = []
    for op, a1, a2, b1, b2 in difflib.SequenceMatcher(None, fl, nl, autojunk=False).get_opcodes():
        res += fl[a1:a2] if op != "equal" and keep_frozen(op, fl[a1:a2], nl[b1:b2]) else nl[b1:b2]
    return res
if os.path.isfile(os.path.join(old, "forge.py")) and os.path.isfile(os.path.join(new, "forge.py")):
    shutil.copyfile(os.path.join(old, "forge.py"), os.path.join(new, "forge.py"))
p = os.path.join(new, "automations.yaml"); ls = rd(p).splitlines(keepends=True); out = []; head = True; drop = False
for i, l in enumerate(ls):
    if head and not l.startswith("#"):
        head = drop = False
    if head and l.startswith('# "Stale locks"'):
        drop = True
    if not head and l.startswith("- bot: ") and i + 1 < len(ls) and re.fullmatch(r"  name: '?(\S+: )?Stale locks'?\n?", ls[i + 1]):
        break
    if not drop:
        out.append(l)
wr(p, "".join(out))
for b in sorted(os.listdir(os.path.join(new, "bots"))):
    p = os.path.join(new, "bots", b, "SOUL.md"); po = os.path.join(old, "bots", b, "SOUL.md")
    nl = [SENT.sub("", l, count=1) if l.startswith("A topic labelled `factory:blocked`") else l for l in rd(p).split("\n")]
    if b.endswith("gatekeeper") and os.path.isfile(po):
        nl = merge(rd(po).split("\n"), nl, lambda op, a, n: op == "insert" and any("stale" in l.lower() for l in n))
    wr(p, "\n".join(nl))
p = os.path.join(new, "FLOW.md"); po = os.path.join(old, "FLOW.md")
if os.path.isfile(p) and os.path.isfile(po):
    wr(p, "\n".join(merge(rd(po).split("\n"), rd(p).split("\n"), lambda op, a, n: op == "replace" and len(a) == len(n) == 1
                          and (a[0].startswith("5. ") or a[0].startswith("| `gatekeeper` |")))))
EOF35
  rm -rf "$d"
done
rm -rf "$o"
```
