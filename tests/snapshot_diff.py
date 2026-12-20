#!/usr/bin/env python3
"""Readable output for a failing snapshot check (#63, criteria 8-11). Not a guardrail check.

  dir FIXDIR OUT                  render.before-54: diff of every differing file (criterion 8)
  sha MANIFEST PROFILE SQUADDIR   render.before-38.sha256: the files whose hash differs (criterion 9)
  text NAME WANT GOT              a fixture after its known differences, against the render (criterion 10)
  fields NAME FIX GOT KEY...      automations.yaml: only KEY of each automation, in order (criterion 10)
  policy NAME FIX GOT             a template policy, without its spec-rounds item (criterion 10, S10)
  file KIT PATH                   PATH's sha256 against its line in tests/fixtures/files.sha256 (criterion 11)

Prints its lines indented 4 spaces; exits 1 when it found a difference, 0 when not.
"""
import difflib
import hashlib
import os
import sys

import yaml

MORE = "    ... ({} more diff lines)"
REFRESH = "not a guardrail check: review the diff; refresh by hand if intended, see tests/fixtures/SNAPSHOTS.md"


def read(p):
    try:
        return open(p, encoding="utf-8").read()
    except (FileNotFoundError, IsADirectoryError):
        return None


def dump(data):
    return yaml.safe_dump(data, sort_keys=False, width=1000, allow_unicode=True)


def sub(x, out):
    if isinstance(x, str):
        return x.replace(out, "@OUT@")
    if isinstance(x, list):
        return [sub(y, out) for y in x]
    if isinstance(x, dict):
        return {k: sub(y, out) for k, y in x.items()}
    return x


def diffs(pairs):
    """pairs: (name, want text or None, got text or None). Prints the unified diffs, 200 lines a
    file and 600 in all at most. Returns whether any pair differs."""
    total, any_diff = 0, False
    for name, want, got in pairs:
        if want == got:
            continue
        any_diff = True
        d = list(difflib.unified_diff((want or "").splitlines(), (got or "").splitlines(),
                                      f"a/{name}" + ("" if want is not None else " (missing)"),
                                      f"b/{name}" + ("" if got is not None else " (missing)"), lineterm=""))
        if not d:
            d = [f"--- a/{name}", f"+++ b/{name}", "@@ the files differ only in line endings or a final newline @@"]
        room = min(200, 600 - total)
        for line in d[:room]:
            print("    " + line)
        total += min(len(d), room)
        if len(d) > room:
            print(MORE.format(len(d) - room))
        if total >= 600:
            break
    return any_diff


mode, args = sys.argv[1], sys.argv[2:]
if mode == "dir":
    fix, out = args
    names = set()
    for root in (fix, out):
        if os.path.isdir(os.path.join(root, "bots")):
            names |= {os.path.join("bots", b, "SOUL.md") for b in os.listdir(os.path.join(root, "bots"))}
    pairs = []
    for rel in sorted(names) + ["labels.yaml", "automations.yaml", "FLOW.md"]:
        w, g = read(os.path.join(fix, rel)), read(os.path.join(out, rel))
        if g is not None:
            g = g.replace(out, "@OUT@")
        if rel == "automations.yaml":
            try:
                w = None if w is None else w.split("\n", 1)[0] + "\n" + dump(yaml.safe_load(w))
                g = None if g is None else g.split("\n", 1)[0] + "\n" + dump(sub(yaml.safe_load(g), out))
            except yaml.YAMLError:
                pass
        pairs.append((rel, w, g))
    if any(w != g for _, w, g in pairs):
        print(f"    snapshot: render.before-54 differs ({REFRESH})")
        diffs(pairs)
        sys.exit(1)
elif mode == "sha":
    manifest, profile, squad = args
    bad = False
    for line in open(manifest, encoding="utf-8").read().splitlines():
        h, _, path = line.partition("  ")
        if not path.startswith(profile + "/"):
            continue
        p = os.path.join(squad, path[len(profile) + 1:])
        if not os.path.isfile(p):
            print(f"    snapshot: render.before-38.sha256: {path} is missing")
            bad = True
        elif hashlib.sha256(open(p, "rb").read()).hexdigest() != h:
            print(f"    snapshot: render.before-38.sha256 differs for {path} (not a guardrail check; see the render.before-54 diff and tests/fixtures/SNAPSHOTS.md)")
            bad = True
    sys.exit(1 if bad else 0)
elif mode in ("text", "fields", "policy"):
    name, want, got = args[:3]
    w, g = read(want), read(got)
    if mode == "fields" and w is not None and g is not None:
        keys = args[3:]
        w, g = (dump([{k: a.get(k) for k in keys} for a in yaml.safe_load(x)["automations"]]) for x in (w, g))
    if mode == "policy" and w is not None and g is not None:
        def strip(x):
            d = yaml.safe_load(x)
            return dump({s: [i for i in v if not (isinstance(i, dict) and i.get("id") == "spec-rounds")]
                         if isinstance(v, list) else v for s, v in d.items()})
        w, g = strip(w), strip(g)
    if w != g:
        print(f"    snapshot: {name} differs ({REFRESH})")
        diffs([(name, w, g)])
        sys.exit(1)
elif mode == "file":
    kit, path = args
    want = [l.split("  ", 1)[0] for l in (read(os.path.join(kit, "tests/fixtures/files.sha256")) or "").splitlines()
            if l.endswith("  " + path)]
    f = os.path.join(kit, path)
    got = os.path.isfile(f) and hashlib.sha256(open(f, "rb").read()).hexdigest()
    if len(want) != 1 or got != want[0]:
        print(f"    snapshot: {path} differs from tests/fixtures/files.sha256 (read its diff in the PR; refresh by hand if intended, see tests/fixtures/SNAPSHOTS.md)")
        sys.exit(1)
else:
    sys.exit(f"snapshot_diff.py: unknown mode {mode}")
