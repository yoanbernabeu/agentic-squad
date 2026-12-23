#!/usr/bin/env python3
"""Readable output for a failing snapshot check (#63, criteria 10-11; the render
snapshots of criteria 8-9 went with #59 step 2, the render is checked in Go). Not a guardrail check.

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
if mode == "policy":
    name, want, got = args[:3]
    w, g = read(want), read(got)
    if w is not None and g is not None:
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
