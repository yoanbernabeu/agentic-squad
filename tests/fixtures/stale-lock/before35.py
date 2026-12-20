#!/usr/bin/env python3
"""Compare a render with a frozen render made before #35, allowing only #35's changes on purpose.

Used by older checks that compare rendered files byte for byte with a frozen copy (#38 AC1, #54
AC1): spec #35 ("Technical impact") asks them to take its changes into account.

    before35.py souls FROZEN NEW        every bots/<b>/SOUL.md of FROZEN against NEW's
    before35.py automations FROZEN NEW  automations.yaml: first line, defaults, first ten the same
    before35.py flow FROZEN NEW         FLOW.md

What #35 changes on purpose:
  - every role SOUL but the foreman's: the "Blocked topics" paragraph gains the criterion 24
    sentence (`{{owner}}` filled with any name), the rest of that paragraph the same (whitespace,
    `.` and `;` aside); every other line is byte for byte the same;
  - the gatekeeper's SOUL also gains Input 3 and a paragraph in Input 2: its other lines (the
    Blocked topics line as above) come in the same order in the new SOUL, nothing removed;
  - automations.yaml gains an eleventh automation, last; the head comment may grow;
  - FLOW.md: rule 5 and the gatekeeper row of the team table change; every other line of the
    frozen copy comes in the same order in the new FLOW.md.
"""
import os
import re
import sys

SENT = ('the gatekeeper\'s stale-lock scan brings a stale lock on it to {{owner}} (a "Needs a human", '
        'or a "Stale lock" notice when an earlier question waits) and acts on {{owner}}\'s decision (Go '
        'releases the lock, No-go keeps it, a Go in Orca after a "Stale lock" notice releases the lock '
        'only, and only if it is still the lock the notice named), never removing `factory:blocked`;')
SENT_RE = re.compile(re.escape(SENT).replace(re.escape("{{owner}}"), r"[^()]+?"))
BLOCKED = "A topic labelled `factory:blocked`"


def squash(line):
    return re.sub(r"[\s.;]", "", line)


def blocked_line(old, new):
    found = SENT_RE.findall(new)
    assert len(found) == 1, "the criterion 24 sentence is not in the Blocked topics paragraph once"
    assert squash(new.replace(found[0], "")) == squash(old), "the rest of the Blocked topics paragraph changed"


def subsequence(old, new, what):
    k = 0
    for i, line in enumerate(old):
        while k < len(new) and new[k] != line:
            k += 1
        assert k < len(new), f"{what}: line {i + 1} of the frozen copy is gone or moved: {line!r}"
        k += 1


def soul(old_text, new_text, name):
    old, new = old_text.split("\n"), new_text.split("\n")
    if name.endswith("foreman"):
        assert old_text == new_text, f"{name}: differs"
        return
    ob = [i for i, l in enumerate(old) if l.startswith(BLOCKED)]
    nb = [i for i, l in enumerate(new) if l.startswith(BLOCKED)]
    assert len(ob) == len(nb) == 1, f"{name}: no single Blocked topics paragraph"
    blocked_line(old[ob[0]], new[nb[0]])
    old[ob[0]] = new[nb[0]]
    if name.endswith("gatekeeper"):
        subsequence(old, new, name)
    else:
        assert old == new, f"{name}: lines other than the Blocked topics paragraph differ"


def automations(old_text, new_text):
    import yaml
    assert old_text.split("\n", 1)[0] == new_text.split("\n", 1)[0], "first line differs"
    a, b = yaml.safe_load(old_text), yaml.safe_load(new_text)
    assert set(a) == set(b), "top-level keys differ"
    for k in a:
        if k != "automations":
            assert a[k] == b[k], f"{k} differs"
    assert len(a["automations"]) == 10 and len(b["automations"]) == 11, "not ten then eleven automations"
    assert a["automations"] == b["automations"][:10], "the first ten automations differ"


def flow(old_text, new_text):
    keep = [l for l in old_text.split("\n") if not l.startswith("5. ") and not l.startswith("| `gatekeeper` |")]
    subsequence(keep, new_text.split("\n"), "FLOW.md")


def read(p):
    return open(p, encoding="utf-8").read()


if __name__ == "__main__":
    mode, frozen, new = sys.argv[1:4]
    if mode == "souls":
        bots = sorted(os.listdir(os.path.join(frozen, "bots")))
        assert bots == sorted(os.listdir(os.path.join(new, "bots"))), "not the same bots"
        for b in bots:
            soul(read(os.path.join(frozen, "bots", b, "SOUL.md")), read(os.path.join(new, "bots", b, "SOUL.md")), b)
    elif mode == "automations":
        automations(read(os.path.join(frozen, "automations.yaml")), read(os.path.join(new, "automations.yaml")))
    elif mode == "flow":
        flow(read(os.path.join(frozen, "FLOW.md")), read(os.path.join(new, "FLOW.md")))
    else:
        raise SystemExit(f"before35.py: unknown mode {mode}")
